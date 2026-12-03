package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/fsnotify/fsnotify"
)

// watchDebounce groups the bursts of events one save produces, including a
// formatter that rewrites the file many times in a row.
const watchDebounce = 200 * time.Millisecond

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
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("project: watch: %w", err)
	}
	defer func() { _ = w.Close() }()

	state := &watcher{
		p: p, w: w, onExternal: onExternal,
		root:  p.root.Name(),
		dirty: map[string]bool{}, held: map[string]bool{},
		dirs: map[string]bool{}, known: map[string]bool{},
		timer: time.NewTimer(watchDebounce),
	}
	state.timer.Stop()
	defer state.timer.Stop()
	if err := state.refresh(); err != nil {
		return err
	}
	p.watchHooks.onWatching()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-p.treeChanged:
			if err := state.refresh(); err != nil {
				return err
			}
		case ev, ok := <-w.Events:
			if !ok {
				return nil
			}
			state.onEvent(ev)
		case err, ok := <-w.Errors:
			if !ok {
				return nil
			}
			return fmt.Errorf("project: watch %s: %w", p.dir, err)
		case <-state.timer.C:
			state.flush()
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
	root                     string
	dirty, held, dirs, known map[string]bool
	timer                    *time.Timer
	consumed                 int // owned events read so far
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
	s.p.mu.Lock()
	_, isOwned := s.p.m.Files[rel]
	s.p.mu.Unlock()
	if isOwned {
		s.consumed++
		s.dirty[rel] = true
		s.timer.Reset(watchDebounce)
	}
}

// flush decides each pending file once. A file found empty, when that would be
// news, is held for one more debounce: writers may truncate before writing.
func (s *watcher) flush() {
	var checked, reported []string
	for _, rel := range slices.Sorted(maps.Keys(s.dirty)) {
		checked = append(checked, rel)
		hold, report := s.p.decide(rel, s.held[rel])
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
	}
	if len(s.dirty) > 0 {
		s.timer.Reset(watchDebounce)
	}
	s.p.watchHooks.onFlushed(s.consumed, checked, reported, len(s.dirty))
}

// goneMark stands in p.notified for "reported as deleted": no content has this
// hash form.
const goneMark = "gone"

// decide settles, from one read of rel on disk, whether rel is news. The file
// is news if it differs from what Inkwell last wrote and from what was already
// reported, or if it is gone: a file Inkwell wrote that is no longer there is
// reported once (the reader finds it absent). A file Inkwell never wrote is not
// missed. A news file found empty, and not held yet, is held instead of
// reported (hold); found empty again at the next decision, it is reported.
// A report is recorded in p.notified; the caller announces it.
func (p *Project) decide(rel string, held bool) (hold, report bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	current, exists, err := p.diskHash(rel)
	recorded := p.m.Files[rel]
	switch {
	case err != nil:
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
	return hold, report
}
