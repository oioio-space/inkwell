package project

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

// watchDebounce groups the bursts of events one save produces, including a
// formatter that rewrites the file many times in a row.
const watchDebounce = 200 * time.Millisecond

// MaxWatchedDirs is the most folders [Project.WatchWith] subscribes to, the owned files' and the
// listed ones together (FD-12). It is a local resource bound, not a protocol bound: it protects the
// per-user inotify budget and the one goroutine that reads the events. Past it, the folders left
// over are not subscribed and one full listing pass is asked instead, never a stop.
//
// Measured (2026-12-12, Linux 7.3, fsnotify v1.10.1, TestMaxWatchedDirsMeasure with FM1A_BENCH=1):
//   - a subscription takes 5.4 µs to add (11 ms for 2048 folders, 44 ms for 8192), and the Go side
//     holds 0.3 to 0.8 KiB of heap per folder (1.5 MiB at 2048);
//   - the kernel charges about 1 KiB of unreclaimable memory per watch (inotify(7)); the slab
//     counter moved by too little to read at 2048 and by 57 B per watch at 8192, so the man page's
//     figure is the one kept: about 2 MiB at 2048;
//   - fs.inotify.max_user_watches is 276476 on the measuring machine, but scales with the RAM from a
//     floor of 8192 (Linux 5.11, plan §9), and is shared with every program of the person's session
//     (an editor, a file manager).
//
// 2048 is a quarter of that floor: it leaves the other programs 6144 watches, costs a few
// milliseconds and a few MiB, and is eight times the 256 text nodes ED-13 admits: a project that
// reaches it is far past what is shared, and the full pass covers what the watcher does not hold.
const MaxWatchedDirs = 2048

// Watch reports the owned files that are edited outside Inkwell until ctx is
// done, then returns nil. onExternal(rel) is called from the watching
// goroutine, so it must not block for long, once per distinct new content: an
// edit that Inkwell wrote itself, or one already reported, is not reported.
//
// Edits made before Watch started (Inkwell was closed) are reported first, one
// debounce after the start. Only the owned files are looked at; the rest of the
// folder is not touched.
//
// The rules (docs/plans/2026-12-03-e2e3g-one-read.md):
//   - WR-1: whether to report a file is decided from exactly one read of it,
//     under p.mu. A save is a truncate then a write, and the state in between
//     is observable, so a second read could see another state than the first.
//   - WR-2: the empty-file hold is part of that decision: a news file found
//     empty and not held yet is held for one debounce; still empty at the next
//     decision, it is reported.
//   - WR-3: refresh only marks the fresh files dirty; every decision is made by
//     flush, after a debounce.
//   - WR-4: a content is reported once (p.notified), a deletion once until the
//     file comes back, Inkwell's own writes never, and only owned files are read.
func (p *Project) Watch(ctx context.Context, onExternal func(rel string)) error {
	return p.WatchWith(ctx, onExternal, WatchOptions{})
}

// WatchOptions are the optional parts of [Project.WatchWith].
type WatchOptions struct {
	// OnListed, when set, is called from the watching goroutine, after the same debounce as an edit,
	// when the project folder's listing changed (FD-12): a listed name appeared, went or was renamed,
	// the size or date of a listed file Go does not own changed, Go stopped owning a file it leaves
	// on disk, or the watcher missed events (an overflow, folders past [MaxWatchedDirs]). It reports
	// that a full listing pass is due, never a content: only owned files are read (WR-4). It must
	// not block for long. With it, the watcher subscribes to every listed folder, not only to those
	// of owned files.
	OnListed func()
	// OnDisk, when set, is called from the watching goroutine with the path of an owned file, for each new state of it
	// the watcher reads: other bytes than the last it read or Inkwell wrote, the recorded ones included (a change taken
	// back), no file, or a file that cannot be read. Unlike onExternal it says what the folder holds, not what is news
	// for the document (WR-4). It must not block for long.
	OnDisk func(rel string)
	// OnDisplaced, when set, receives each file of hers a projection write or a settlement
	// displaced and kept at a visible name (spec §14 point 8): rel is the path written, kept the
	// name her file is now at. It is called outside every lock of the project, so it may call back
	// into it; the reports made before WatchWith starts (the settlements of [Open]) are delivered
	// when it does.
	OnDisplaced func(rel, kept string)
	// Log records the overflow and the bound; nil discards.
	Log *slog.Logger
}

// WatchWith is [Project.Watch] with options. An overflow of the kernel's event queue
// ([fsnotify.ErrEventOverflow]) never stops it: every owned file is read again once, and with
// OnListed one full pass is asked (FD-12).
func (p *Project) WatchWith(ctx context.Context, onExternal func(rel string), opts WatchOptions) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("project: watch: %w", err)
	}
	defer func() { _ = w.Close() }()
	if opts.OnDisplaced != nil {
		p.setDisplacedSink(opts.OnDisplaced)
		defer p.setDisplacedSink(nil)
	}

	log := opts.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	state := &watcher{
		p: p, w: w, onExternal: onExternal, onListed: opts.OnListed, onDisk: opts.OnDisk, log: log,
		root:  p.root.Name(),
		dirty: map[string]bool{}, held: map[string]bool{},
		dirs: map[string]bool{}, known: map[string]bool{}, meta: map[string][2]int64{},
		timer:     time.NewTimer(watchDebounce),
		listTimer: time.NewTimer(watchDebounce),
	}
	state.timer.Stop()
	state.listTimer.Stop()
	defer state.timer.Stop()
	defer state.listTimer.Stop()
	if err := state.refresh(); err != nil {
		return err
	}
	state.subscribeAll()
	p.watchHooks.onWatching()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-p.treeChanged:
			if err := state.refresh(); err != nil {
				return err
			}
		case <-p.listingChanged:
			state.markListing("released", "")
		case ev, ok := <-w.Events:
			if !ok {
				return nil
			}
			state.onEvent(ev)
		case err, ok := <-w.Errors:
			if !ok {
				return nil
			}
			if err := state.onError(err); err != nil {
				return err
			}
		case err := <-p.watchHooks.injected():
			if err := state.onError(err); err != nil {
				return err
			}
		case <-state.timer.C:
			state.flush()
		case <-state.listTimer.C:
			state.onListed()
		}
	}
}

// watchHooks are the test-only observation points of [Project.Watch]; a nil
// *watchHooks, and any nil field, does nothing. A hook may block the watching
// goroutine until the test releases it.
type watchHooks struct {
	// watching is called once, after the first refresh.
	watching func()
	// decided is called after a decision's single read of rel, with the hash
	// that read found and whether the decision reports rel. It runs under
	// [Project.mu]: it must not call back into the Project.
	decided func(rel, hash string, report bool)
	// flushed is called at the end of each flush: consumed owned events read
	// so far, the files checked and reported by this flush, and the files
	// still pending.
	flushed func(consumed int, checked, reported []string, pending int)
	// marked is called each time the watcher marks the listing as changed, with the reason ("name",
	// "meta", "released", "overflow", "bound") and the path it concerns, if any.
	marked func(why, rel string)
	// errs injects errors as if the fsnotify watcher had reported them, which the kernel does not do
	// on demand (an overflow).
	errs <-chan error
	// maxDirs, when positive, replaces [MaxWatchedDirs].
	maxDirs int
}

func (h *watchHooks) onMarked(why, rel string) {
	if h != nil && h.marked != nil {
		h.marked(why, rel)
	}
}

func (h *watchHooks) injected() <-chan error {
	if h == nil {
		return nil
	}
	return h.errs
}

func (h *watchHooks) limit() int {
	if h != nil && h.maxDirs > 0 {
		return h.maxDirs
	}
	return MaxWatchedDirs
}

func (h *watchHooks) onWatching() {
	if h != nil && h.watching != nil {
		h.watching()
	}
}

func (h *watchHooks) onDecided(rel, hash string, report bool) {
	if h != nil && h.decided != nil {
		h.decided(rel, hash, report)
	}
}

func (h *watchHooks) onFlushed(consumed int, checked, reported []string, pending int) {
	if h != nil && h.flushed != nil {
		h.flushed(consumed, checked, reported, pending)
	}
}

// watcher keeps directory subscriptions and pending edits on the Watch goroutine.
type watcher struct {
	p                        *Project
	w                        *fsnotify.Watcher
	onExternal               func(string)
	onListed                 func() // nil: the listing is not watched
	onDisk                   func(string)
	log                      *slog.Logger
	root                     string
	dirty, held, dirs, known map[string]bool
	timer                    *time.Timer
	consumed                 int // owned events read so far
	// listTimer debounces Listed. meta is the size and date last seen of the listed files Go does
	// not own, by path: a Write that leaves them as they are is no news (FD-12).
	listTimer *time.Timer
	meta      map[string][2]int64
	// pastBound is true while a walk left folders unsubscribed: told once, not at every walk. over
	// is set by the walk in progress.
	pastBound, over bool
}

// refresh picks up newly owned files, retrying folders that were previously absent.
func (s *watcher) refresh() error {
	s.p.mu.Lock()
	owned := slices.Sorted(maps.Keys(s.p.m.Files))
	s.p.mu.Unlock()
	var fresh []string
	newDirs := map[string]bool{}
	if err := s.watchDirs(owned, newDirs); err != nil {
		return err
	}
	for _, rel := range owned {
		dir := filepath.Dir(filepath.Join(s.root, filepath.FromSlash(rel)))
		if (!s.known[rel] && s.dirs[dir]) || newDirs[dir] {
			fresh = append(fresh, rel)
		}
		s.known[rel] = s.known[rel] || s.dirs[dir]
	}
	for _, rel := range fresh {
		s.dirty[rel] = true
	}
	if len(fresh) > 0 {
		s.timer.Reset(watchDebounce)
	}
	return nil
}

// watchDirs subscribes before refresh checks content, so edits cannot fall between them.
func (s *watcher) watchDirs(owned []string, newDirs map[string]bool) error {
	for _, rel := range owned {
		dir := filepath.Dir(filepath.Join(s.root, filepath.FromSlash(rel)))
		if !s.dirs[dir] {
			switch err := s.w.Add(dir); {
			case err == nil:
				s.dirs[dir], newDirs[dir] = true, true
			case !errors.Is(err, fs.ErrNotExist):
				return fmt.Errorf("project: watch %s: %w", s.p.dir, err)
			}
		}
	}
	return nil
}

func (s *watcher) onEvent(ev fsnotify.Event) {
	if !ev.Has(fsnotify.Write) && !ev.Has(fsnotify.Create) && !ev.Has(fsnotify.Rename) && !ev.Has(fsnotify.Remove) {
		return
	}
	rel, err := filepath.Rel(s.root, ev.Name)
	if err != nil {
		return
	}
	rel = filepath.ToSlash(rel)
	if ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename) {
		s.forgetDirs(ev.Name) // the kernel dropped its watches: a folder made again is subscribed again
	}
	s.p.mu.Lock()
	_, isOwned := s.p.m.Files[rel]
	s.p.mu.Unlock()
	if isOwned {
		s.consumed++
		s.dirty[rel] = true
		s.timer.Reset(watchDebounce)
		return
	}
	if s.onListed != nil {
		s.onListing(ev, rel)
	}
}

// onError handles an error of the fsnotify watcher: an overflow is survived, any other ends the
// watch.
func (s *watcher) onError(err error) error {
	if !errors.Is(err, fsnotify.ErrEventOverflow) {
		return fmt.Errorf("project: watch %s: %w", s.p.dir, err)
	}
	s.log.Warn("project watch: the event queue overflowed, listing everything once", "project", s.p.dir)
	s.p.mu.Lock()
	owned := slices.Sorted(maps.Keys(s.p.m.Files))
	s.p.mu.Unlock()
	for _, rel := range owned { // an event of an owned file may be the one that was lost
		s.dirty[rel] = true
	}
	if len(owned) > 0 {
		s.timer.Reset(watchDebounce)
	}
	if s.onListed != nil {
		s.subscribeAll()
		s.markListing("overflow", "")
	}
	return nil
}

// markListing says the listing changed: Listed follows one debounce after the last mark.
func (s *watcher) markListing(why, rel string) {
	if s.onListed == nil {
		return
	}
	s.p.watchHooks.onMarked(why, rel)
	s.listTimer.Reset(watchDebounce)
}

// onListing decides, from the event alone and a stat, whether a listed file or folder Go does not
// own changed the listing. It never reads a content (WR-4).
func (s *watcher) onListing(ev fsnotify.Event, rel string) {
	if !listedPath(rel) {
		return // hidden, temporary, or Inkwell's own: the list never shows it
	}
	switch {
	case ev.Has(fsnotify.Create):
		info, err := s.p.root.Lstat(rel)
		if err == nil && info.IsDir() {
			s.subscribe(rel)
		} else if err == nil {
			s.meta[rel] = [2]int64{info.Size(), info.ModTime().UnixNano()}
		}
		s.markListing("name", rel)
	case ev.Has(fsnotify.Remove), ev.Has(fsnotify.Rename):
		delete(s.meta, rel)
		s.markListing("name", rel)
	case ev.Has(fsnotify.Write):
		info, err := s.p.root.Lstat(rel)
		if err != nil || !info.Mode().IsRegular() {
			return
		}
		now := [2]int64{info.Size(), info.ModTime().UnixNano()}
		if before, known := s.meta[rel]; !known || before != now {
			s.meta[rel] = now
			s.markListing("meta", rel)
		}
	}
}

// forgetDirs drops the subscriptions the kernel dropped with the folder name and what is under it.
func (s *watcher) forgetDirs(name string) {
	if !s.dirs[name] {
		return // a folder not watched holds no watched folder: the subscriptions go parent first
	}
	for dir := range s.dirs {
		if dir == name || strings.HasPrefix(dir, name+string(filepath.Separator)) {
			delete(s.dirs, dir)
		}
	}
}

// subscribeAll subscribes to every listed folder of the project, from the project folder down, up
// to [MaxWatchedDirs]; it does not mark the files it finds (they are not news).
func (s *watcher) subscribeAll() {
	if s.onListed != nil {
		s.walk(s.p.root, "", 0, false)
		s.settleBound()
	}
}

// subscribe subscribes to the new folder rel and what it holds, and marks what it finds: a file
// made there before the subscription landed has no event.
func (s *watcher) subscribe(rel string) {
	sub, err := s.p.root.OpenRoot(rel)
	if err != nil {
		return // gone again, or a link: nothing to watch
	}
	defer func() { _ = sub.Close() }()
	s.walk(sub, rel, strings.Count(rel, "/"), true)
	s.settleBound()
}

// settleBound tells, once per time it happens, that the last walk left folders unsubscribed, and
// asks the one full pass that stands for them (FD-12).
func (s *watcher) settleBound() {
	over := s.over
	s.over = false
	if over && !s.pastBound {
		s.log.Warn("project watch: more folders than MaxWatchedDirs, listing everything once instead of watching them",
			"project", s.p.dir, "MaxWatchedDirs", s.p.watchHooks.limit())
		s.markListing("bound", "")
	}
	s.pastBound = over
}

// walk subscribes to dir (the folder rel of the project) and, one level at a time, to the listed
// folders under it, subscribing before it reads each folder, so that nothing falls between the
// two. With mark, the names it finds are marked as news.
func (s *watcher) walk(dir *os.Root, rel string, depth int, mark bool) {
	abs := filepath.Join(s.root, filepath.FromSlash(rel))
	if !s.dirs[abs] {
		if len(s.dirs) >= s.p.watchHooks.limit() {
			s.over = true
			return
		}
		if err := s.w.Add(abs); err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				s.log.Warn("project watch: cannot watch a folder", "project", s.p.dir, "err", err)
			}
			return
		}
		s.dirs[abs] = true
	}
	if depth > maxListDepth {
		return
	}
	entries, err := readDirEntries(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !listedName(name) {
			continue
		}
		child := name
		if rel != "" {
			child = rel + "/" + name
		}
		if !e.IsDir() {
			if mark {
				s.markListing("name", child)
			}
			continue
		}
		sub, err := dir.OpenRoot(name)
		if err != nil {
			continue
		}
		s.walk(sub, child, depth+1, mark)
		_ = sub.Close()
	}
}

// flush decides each pending file once. A file found empty, when that would be
// news, is held for one more debounce: writers may truncate before writing.
func (s *watcher) flush() {
	var checked, reported []string
	for _, rel := range slices.Sorted(maps.Keys(s.dirty)) {
		checked = append(checked, rel)
		hold, report, changed := s.p.decide(rel, s.held[rel])
		if hold {
			s.held[rel] = true
			continue
		}
		delete(s.held, rel)
		delete(s.dirty, rel)
		if report {
			reported = append(reported, rel)
			s.onExternal(rel)
		}
		if changed && s.onDisk != nil {
			s.onDisk(rel)
		}
	}
	if len(s.dirty) > 0 {
		s.timer.Reset(watchDebounce)
	}
	s.p.watchHooks.onFlushed(s.consumed, checked, reported, len(s.dirty))
}

// goneMark stands in p.notified for "reported as deleted": no content has this
// hash form.
const goneMark = "gone"

// unreadMark stands in p.onDisk for a file that could not be read: what it then holds is not known.
const unreadMark = "unread"

// decide settles, from one read of rel on disk, whether rel is news. The file
// is news if it differs from what Inkwell last wrote and from what was already
// reported, or if it is gone: a file Inkwell wrote that is no longer there is
// reported once (the reader finds it absent). A file Inkwell never wrote is not
// missed. A news file found empty, and not held yet, is held instead of
// reported (hold); found empty again at the next decision, it is reported.
// A report is recorded in p.notified; the caller announces it. changed says, apart from news, that
// the folder holds another state of rel than the last one in p.onDisk, which takes it (AP-2); a held
// file has no state yet.
func (p *Project) decide(rel string, held bool) (hold, report, changed bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	current, exists, err := p.diskHash(rel)
	recorded := p.m.Files[rel]
	switch {
	case err != nil:
		current = unreadMark
	case exists:
		news := current != recorded && current != p.notified[rel]
		hold = news && current == emptyHash && !held
		report = news && !hold
		if !news && p.notified[rel] == goneMark {
			delete(p.notified, rel) // back: a later deletion is news again
		}
	default:
		report = recorded != "" && p.notified[rel] != goneMark
		current = goneMark
	}
	p.watchHooks.onDecided(rel, current, report)
	if report {
		p.notified[rel] = current
	}
	if !hold {
		before := cmp.Or(p.onDisk[rel], recorded, goneMark)
		changed = current != before || current == unreadMark
		if _, owned := p.m.Files[rel]; owned { // a file released while its event waited keeps no state
			p.onDisk[rel] = current
		}
	}
	return hold, report, changed
}
