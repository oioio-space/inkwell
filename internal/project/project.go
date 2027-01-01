// Package project is a project as a folder the user can see: a Typst
// projection of the document next to a private .inkwell/ directory holding
// everything Inkwell needs.
//
//	<Title>/
//	  main.typ            the projection, owned by Inkwell
//	  .inkwell/           0o700
//	    project.json      id, title, root document, owned files and their hashes
//	    repo/ ...         automerge-repo chunks (package store)
//	    backups/ quarantine/
//
// Ownership rule: Inkwell owns the files listed in project.json and no other.
// It records the SHA-256 of what it last wrote; a file whose hash differs was
// changed from outside. Inkwell reports it ([Project.Watch]) and refuses to
// overwrite it ([ErrExternalEdit]) until the change is acknowledged
// ([Project.Acknowledge]). Files it does not own are never touched.
//
// All disk access goes through [os.Root], so nothing resolves outside the
// project folder. Document text is never logged.
package project

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/oioio-space/inkwell/internal/filelock"
	"github.com/oioio-space/inkwell/internal/store"
)

const (
	// MainFile is the projection of the document, owned by every project.
	MainFile = "main.typ"
	// DefaultTitle names a project whose title is empty.
	DefaultTitle = "Sans titre"

	inkwellDir      = ".inkwell"
	manifestFile    = "project.json"
	maxManifest     = 32 << 20 // reading project.json as an older version wrote it, with its owned files
	maxFolderRunes  = 80
	maxCollisions   = 1000
	unsafeFolderRun = `/\:*?"<>|`
)

var (
	// ErrNoProject is returned by [Latest] when the base holds no project.
	ErrNoProject = errors.New("project: no project")
	// ErrNotOwned is returned for a file that project.json does not list.
	ErrNotOwned = errors.New("project: file not owned by Inkwell")
	// ErrExternalEdit is returned when writing a file that was changed from
	// outside since Inkwell last wrote it, until [Project.Acknowledge].
	ErrExternalEdit = errors.New("project: file edited outside Inkwell")
	// ErrSyncPoint is returned for a sync point that is not JSON or is over
	// [MaxSyncPoint] bytes.
	ErrSyncPoint = errors.New("project: invalid sync point")
	// ErrRootRecorded refuses [Project.SetRootURL] for another root than the recorded one: only
	// [Project.ReplaceMissingRoot] replaces a root (RT1 rule B-1).
	ErrRootRecorded = errors.New("project: another root is recorded")
	// ErrRootNotMissing refuses [Project.ReplaceMissingRoot] when the recorded root is not the one
	// named or its document is not proven absent (RT1 rule B-2).
	ErrRootNotMissing = errors.New("project: the recorded root is not proven absent")
)

// RootState says what the storage holds of a root document (RT1 rule B-3).
type RootState string

// The root states.
const (
	// RootStored means a snapshot or an incremental chunk of the document is stored.
	RootStored RootState = "stored"
	// RootAbsent means none is: the URL is empty, not a valid root, or nothing is stored under it.
	RootAbsent RootState = "absent"
	// RootUnknown means the storage could not be read (a damaged chunk, quarantined or not, an I/O error).
	RootUnknown RootState = "unknown"
)

// Meta identifies a project.
type Meta struct {
	// ID is random and never changes.
	ID string `json:"id"`
	// Title is shown to the user; the folder name derives from it.
	Title string `json:"title"`
	// RootURL is the automerge URL of the project's root document; empty
	// until the webview has created it.
	RootURL string `json:"rootUrl"`
}

// manifest is the content of project.json.
type manifest struct {
	// Files and Tree are what project.json held before the owned files had
	// records of their own (see ownedRec). They are read to migrate an old
	// project, and never written. In memory they map each owned file to the
	// hex SHA-256 of what Inkwell last wrote there (empty if it wrote nothing
	// yet), and each file of the last tree applied to what identifies its
	// content.
	Files map[string]string `json:"files,omitzero"`
	Tree  map[string]string `json:"tree,omitzero"`
	// PendingJoin is the record of a join whose root document is not stored yet; nil otherwise.
	PendingJoin *PendingJoin `json:"pendingJoin,omitzero"`
	// Previous is, once the join that made this folder completed, the name of the folder that was
	// open when its invitation was accepted (the record's previous): the way back stays (rule
	// J-9). Empty otherwise.
	Previous string `json:"previous,omitzero"`
	Meta
}

// Project is an open project folder. It embeds the [store.KV] of its
// .inkwell/ directory. Create or open one with [Create] or [Open]; methods
// are safe for concurrent use.
type Project struct {
	// snapshotMu protects immutable snapshot reuse, independently of document writes.
	snapshotMu      sync.Mutex
	snapshotEntries map[string]snapshotEntry
	snapshotObjects string
	*store.KV
	dir      string
	root     *os.Root // the project folder
	inkwell  *os.Root // its .inkwell directory
	mu       sync.Mutex
	m        manifest
	notified map[string]string // file -> hash already reported as external
	// onDisk is the state of each owned file the watcher last read or Inkwell last wrote: a hash, [goneMark] or
	// [unreadMark]. Absent, it is the recorded one. Under mu.
	onDisk map[string]string
	// treeChanged wakes [Project.Watch] when the owned files changed.
	treeChanged chan struct{}
	// owned holds one record per owned file (see ownedRec); claimed is the
	// part of them the user brought in.
	records   *store.KV
	ownedRoot *os.Root
	claimed   map[string]bool
	// points holds the sync point of the files that have one (see ownedRec).
	points map[string]json.RawMessage
	// claims holds the claims in flight, by path: published and not yet attested (FD-4, see
	// [Project.ClaimText]). retired holds the retired paths and the hash of the bytes Go kept.
	claims  map[string]claimRec
	retired map[string]string
	// retiredStats caches the stat of the retired paths whose bytes were verified (see [Project.RetiredUnchanged]).
	retiredStats map[string]retiredStat
	// bases holds, by blob path, the base of the path (BN-11): the node `content` this device last wrote, adopted or
	// published there, saved with its record (see ownedRec).
	bases map[string][32]byte
	// lost holds, by blob path of the last tree, the hashes of this device's own losing values of the node's `content`
	// (BN-5a, [TreeEntry.Lost]): a file holding one of them is hers. Memory only: each tree sends them again.
	lost map[string][][32]byte
	// blobSums caches the hashes of the files at blob paths read by [Project.BlobState], by path, with the stat they
	// stand for (see [Project.blobSumLocked]).
	blobSums map[string]blobSum
	// now is the clock the stat cache dates a check with (see [Project.rememberRetired]); tests set it.
	now func() time.Time
	// optout holds the rules of this device (FD-6); optoutKV and optoutRoot are its store.
	optout     *optOutSet
	optoutKV   *store.KV
	optoutRoot *os.Root
	// listingChanged wakes [Project.WatchWith] when Go stops owning a file it leaves on disk.
	listingChanged chan struct{}
	// watchHooks observes [Project.Watch] in tests; nil in production.
	watchHooks *watchHooks
	// lease is .inkwell/lease, locked for the project's life (see takeLease); leaseLost is set once
	// it is no longer the file at its path.
	lease     *os.File
	leaseLost bool
	// swap is .inkwell/swap, the projection writes' own folder; swaps holds the swap marks, by
	// path (spec §14 point 8).
	swap  *os.Root
	swaps map[string]swapMark
	// recordsSkipped is set when a record could not be read at open: a mark may be lost with it,
	// so no swap file is removed unnamed ([Project.settleAllLocked]).
	recordsSkipped bool
	// hooks are the test points of the projection write and of the lease; nil in production.
	hooks *projHooks
	// sys are the system calls of the projection write and of the lease, native unless a test
	// stands in for one.
	sys sysCalls
	// dispMu guards what is queued under p.mu and told outside it, with its sinks: displaced, the reports of kept files
	// not delivered yet, and onDisplaced ([WatchOptions.OnDisplaced]); changed and onWrite below.
	dispMu      sync.Mutex
	displaced   []displaced
	onDisplaced func(rel, kept string)
	// changed holds the visible paths whose files Inkwell changed, not told yet, and onWrite their sink
	// ([Project.SetOnWrite]).
	changed []string
	onWrite func(rel string)
}

// Create makes a new project folder named after title (made unique and safe
// for a file system) in base, with the private directory and project.json,
// and returns it open. An empty title becomes [DefaultTitle]. rootURL may be
// empty and set later with [Project.SetRootURL].
func Create(base *os.Root, title, rootURL string) (*Project, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		title = DefaultTitle
	}
	dir, err := makeFolder(base, folderName(title))
	if err != nil {
		return nil, err
	}
	return createIn(base, dir, title, rootURL, nil)
}

// createIn makes the project titled title in the new, empty folder dir of base; setup, if not nil,
// sets a test's hooks and system calls before anything is opened (nil in production).
func createIn(base *os.Root, dir, title, rootURL string, setup func(*Project)) (*Project, error) {
	root, err := base.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("project: open %s: %w", dir, err)
	}
	p := newProject(dir, root, setup)
	p.m = manifest{
		ID: rand.Text(), Title: title, RootURL: rootURL,
		Files: map[string]string{MainFile: ""},
		Tree:  map[string]string{},
	}
	if err := p.initInkwell(true); err != nil {
		_ = root.Close()
		return nil, err
	}
	return p, nil
}

// newProject returns a project over the folder root, with its state empty and the native system
// calls, then runs setup (a test's, nil in production).
func newProject(dir string, root *os.Root, setup func(*Project)) *Project {
	p := &Project{
		dir: dir, root: root, notified: map[string]string{}, onDisk: map[string]string{}, treeChanged: make(chan struct{}, 1),
		claimed: map[string]bool{}, points: map[string]json.RawMessage{},
		claims: map[string]claimRec{}, retired: map[string]string{}, retiredStats: map[string]retiredStat{}, blobSums: map[string]blobSum{}, bases: map[string][32]byte{}, now: time.Now,
		swaps:          map[string]swapMark{},
		optout:         &optOutSet{lines: map[string]string{}},
		listingChanged: make(chan struct{}, 1),
	}
	p.sys = sysCalls{
		exchange: p.exchangeNative, rename: p.renameNative, link: root.Link,
		replaceFile: p.replaceNative, lock: filelock.TryLock,
	}
	if setup != nil {
		setup(p)
	}
	return p
}

// Open opens the existing project in folder dir of base. It takes the folder's lease first, and
// fails with [ErrProjectBusy] while another open project holds it, or with an error wrapping
// [filelock.ErrNoLock] where the file system refuses locks, before it reads anything. Then it
// settles every swap mark a crash left (spec §14 point 8); their reports wait for
// [Project.WatchWith].
func Open(base *os.Root, dir string) (*Project, error) { return openWith(base, dir, nil) }

// openWith is [Open] with a test's setup (nil in production): see [newProject].
func openWith(base *os.Root, dir string, setup func(*Project)) (*Project, error) {
	root, err := base.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("project: open %s: %w", dir, err)
	}
	p := newProject(dir, root, setup)
	if err := p.initInkwell(false); err != nil {
		_ = root.Close()
		return nil, err
	}
	return p, nil
}

// initInkwell opens .inkwell/ (creating it, and project.json from p.m, if
// create), takes the project's lease before anything is read or written, and
// loads or writes the manifest and the store.
func (p *Project) initInkwell(create bool) error {
	if create {
		// Two creators of one folder both get here: the lease decides, before either writes.
		if err := p.root.Mkdir(inkwellDir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("project: create %s: %w", inkwellDir, err)
		}
	}
	ink, err := p.root.OpenRoot(inkwellDir)
	if err != nil {
		return fmt.Errorf("project: open %s: %w", inkwellDir, err)
	}
	p.inkwell = ink
	if p.lease, err = takeLease(ink, p.hooks, p.sys.lock); err != nil {
		_ = ink.Close()
		return err
	}
	p.hooks.run(func(h *projHooks) func() { return h.beforeLoad })
	if create {
		if _, err := ink.Lstat(manifestFile); err == nil {
			err = fmt.Errorf("project: %s: %w", manifestFile, fs.ErrExist)
			return errors.Join(err, p.closeInit())
		}
	}
	err = p.openSwap()
	var legacyFiles, legacyTree map[string]string
	switch {
	case err != nil:
	case create:
		err = p.saveLocked()
	default:
		legacyFiles, legacyTree, err = p.load()
	}
	if err == nil {
		p.KV, err = store.Open(ink)
	}
	if err == nil {
		err = p.openOwned()
	}
	if err == nil {
		err = p.openOptOut()
	}
	switch {
	case err != nil:
	case create:
		err = p.saveOwned(MainFile)
	default:
		if err = p.loadOwned(); err == nil {
			err = p.migrateLegacy(legacyFiles, legacyTree)
		}
		if err == nil {
			// A mark a rename keeps refusing stays, settled again before the next write of its path.
			_ = p.settleAllLocked()
		}
	}
	if err != nil {
		return errors.Join(err, p.closeInit())
	}
	return nil
}

// closeInit closes what [Project.initInkwell] opened, the lease last: on its failure, and from
// [Project.Close].
func (p *Project) closeInit() error {
	errs := []error{p.closeOptOut()}
	for _, r := range []*os.Root{p.ownedRoot, p.swap, p.inkwell} {
		if r != nil {
			errs = append(errs, r.Close())
		}
	}
	return errors.Join(append(errs, p.lease.Close())...)
}

// openSwap creates and opens .inkwell/swap, the projection writes' own folder.
func (p *Project) openSwap() error {
	if err := p.inkwell.Mkdir(swapDir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("project: create %s: %w", swapPath, err)
	}
	r, err := p.inkwell.OpenRoot(swapDir)
	if err != nil {
		return fmt.Errorf("project: open %s: %w", swapPath, err)
	}
	p.swap = r
	return nil
}

// load reads project.json and returns the owned files it still holds, from
// before they had records of their own.
func (p *Project) load() (files, tree map[string]string, err error) {
	data, err := readLimited(p.inkwell, manifestFile, maxManifest)
	if err != nil {
		return nil, nil, fmt.Errorf("project: read %s: %w", manifestFile, err)
	}
	if err := json.Unmarshal(data, &p.m); err != nil {
		return nil, nil, fmt.Errorf("project: decode %s: %w", manifestFile, err)
	}
	if p.m.ID == "" {
		return nil, nil, fmt.Errorf("project: %s is incomplete", manifestFile)
	}
	files, tree = p.m.Files, p.m.Tree
	p.m.Files, p.m.Tree = map[string]string{}, map[string]string{}
	return files, tree, nil
}

// saveLocked writes project.json; the caller holds p.mu or owns p exclusively.
func (p *Project) saveLocked() error {
	m := p.m
	m.Files, m.Tree = nil, nil // they have records of their own
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("project: encode %s: %w", manifestFile, err)
	}
	if err := store.WriteAtomic(p.inkwell, manifestFile, data, 0o600); err != nil {
		return fmt.Errorf("project: %w", err)
	}
	return nil
}

// Latest returns the folder name of the most recently changed project in
// base, or an error wrapping [ErrNoProject] if there is none. Folders that
// are not projects are ignored.
func Latest(base *os.Root) (string, error) {
	d, err := base.Open(".")
	if err != nil {
		return "", fmt.Errorf("project: list: %w", err)
	}
	entries, err := d.ReadDir(-1)
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("project: list: %w", err)
	}
	var best string
	var bestTime int64
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), StagingPrefix) {
			continue // a staging folder is no project yet: only its install makes it one
		}
		info, err := base.Stat(e.Name() + "/" + inkwellDir + "/" + manifestFile)
		if err != nil {
			continue
		}
		if t := info.ModTime().UnixNano(); best == "" || t > bestTime {
			best, bestTime = e.Name(), t
		}
	}
	if best == "" {
		return "", ErrNoProject
	}
	return best, nil
}

// Dir returns the project's folder name in its base.
func (p *Project) Dir() string { return p.dir }

// Path returns the project's folder as a path on disk, for a program that is
// given the folder (the Typst compiler). Read files through the project, not
// through this path, whenever the project decides what is allowed.
func (p *Project) Path() string { return p.root.Name() }

// Meta returns the project's identity.
func (p *Project) Meta() Meta {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.m.Meta
}

// SetRootURL records the automerge URL of the project's root document when none is recorded, and
// accepts the recorded one again. Another root is refused with [ErrRootRecorded], whatever the
// storage holds: only [Project.ReplaceMissingRoot] replaces a root (RT1 rule B-1). It is refused
// with [ErrPendingJoin] while the project waits for the root of a join: only
// [Project.CompleteJoin] records that one.
func (p *Project) SetRootURL(url string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.m.PendingJoin != nil {
		return ErrPendingJoin
	}
	if p.m.RootURL != "" && p.m.RootURL != url {
		return ErrRootRecorded
	}
	return p.setRootLocked(url)
}

// ReplaceMissingRoot replaces the recorded root old with url, only when old is the recorded root
// and its document is proven absent from the storage ([RootAbsent]); otherwise it is refused with
// [ErrRootNotMissing] and project.json is untouched (RT1 rule B-2). The check and the write hold
// the project's lock; the page that asks is the only writer of chunks (ADR 0020, RT1 amendment).
func (p *Project) ReplaceMissingRoot(old, url string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.m.PendingJoin != nil {
		return ErrPendingJoin
	}
	if p.m.RootURL != old || p.RootState(old) != RootAbsent {
		return ErrRootNotMissing
	}
	return p.setRootLocked(url)
}

// RootState says what the storage holds of the document url: [RootStored], [RootAbsent], or
// [RootUnknown] when it cannot be read or quarantine holds a damaged chunk of it, which is never
// taken for absent (RT1 rule B-3).
func (p *Project) RootState(url string) RootState {
	id, ok := strings.CutPrefix(url, "automerge:")
	if !ok || store.ValidPrefix([]string{id}) != nil {
		return RootAbsent // nothing can be stored under a key that is not one
	}
	for _, kind := range []string{"snapshot", "incremental"} {
		entries, err := p.LoadRange([]string{id, kind})
		if len(entries) > 0 {
			return RootStored
		}
		if err != nil {
			return RootUnknown
		}
	}
	// A chunk damaged and quarantined, by this read or an earlier one, is no proof of absence:
	// the start would replace the document otherwise (RT1 review M1).
	if damaged, err := p.Quarantined(id); damaged || err != nil {
		return RootUnknown
	}
	return RootAbsent
}

func (p *Project) setRootLocked(url string) error {
	old := p.m.RootURL
	p.m.RootURL = url
	if err := p.saveLocked(); err != nil {
		p.m.RootURL = old
		return err
	}
	return nil
}

// OpenDir opens the directory name of .inkwell/, creating it (private to the
// user) when missing, for code that keeps its own files there, such as the
// member list in "trust". The caller closes the result before [Project.Close].
func (p *Project) OpenDir(name string) (*os.Root, error) {
	if err := p.inkwell.MkdirAll(name, 0o700); err != nil {
		return nil, fmt.Errorf("project: create %s: %w", name, err)
	}
	r, err := p.inkwell.OpenRoot(name)
	if err != nil {
		return nil, fmt.Errorf("project: open %s: %w", name, err)
	}
	return r, nil
}

// Close releases the project folder, and its lease last. Stop [Project.Watch] first. It waits
// for a write in flight, and any write after it answers [ErrLeaseLost]: none runs unleased.
func (p *Project) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.leaseLost = true
	return errors.Join(p.root.Close(), p.closeInit())
}

// owned returns the recorded hash of rel, or ErrNotOwned. A path that is not
// a valid project path is refused before anything else, so that no hostile
// name ever reaches the disk.
func (p *Project) owned(rel string) (string, error) {
	if err := ValidatePath(rel); err != nil {
		return "", fmt.Errorf("%w: %w", ErrNotOwned, err)
	}
	h, ok := p.m.Files[rel]
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrNotOwned, rel)
	}
	return h, nil
}

// ReadProjection returns the text of the owned file rel as it is on disk,
// which may include edits made outside Inkwell, as the editor wants it: UTF-8
// with LF line ends and without BOM. See [Project.ReadText] for the encoding
// the file was found in. It returns [ErrBinary] or [ErrInvalidUTF8] for a file
// that is not text.
func (p *Project) ReadProjection(rel string) ([]byte, error) {
	t, err := p.ReadText(rel)
	if err != nil {
		return nil, err
	}
	return []byte(t.Body), nil
}

// ReadText decodes the owned file rel: its text, and the encoding, BOM and line
// ending [Project.WriteProjection] gives back to it.
func (p *Project) ReadText(rel string) (Text, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.owned(rel); err != nil {
		return Text{}, err
	}
	return p.readTextLocked(rel)
}

// ReadProjectText reads a listed local file without admitting it for shared writes.
func (p *Project) ReadProjectText(rel string) (Text, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ValidatePath(rel); err != nil {
		return Text{}, err
	}
	if !listedPath(rel) {
		return Text{}, fmt.Errorf("project: %s: %w", rel, fs.ErrNotExist)
	}
	return p.readTextLocked(rel)
}

func (p *Project) readTextLocked(rel string) (Text, error) {
	t, _, err := p.readTextRawLocked(rel)
	return t, err
}

// readTextRawLocked is readTextLocked that also returns the bytes the text was decoded from.
func (p *Project) readTextRawLocked(rel string) (Text, []byte, error) {
	if exists, err := p.regular(rel); err != nil {
		return Text{}, nil, err
	} else if !exists {
		return Text{}, nil, fmt.Errorf("project: %s: %w", rel, fs.ErrNotExist)
	}
	raw, err := readText(p.root, rel, store.MaxValue)
	if err != nil {
		return Text{}, nil, err
	}
	t, err := Decode(raw)
	if err != nil {
		return Text{}, nil, fmt.Errorf("project: %s: %w", rel, err)
	}
	return t, raw, nil
}

// WriteProjection atomically replaces the owned file rel with the text data
// (UTF-8, LF line ends) and records its hash. The file keeps the encoding, BOM
// and line ending it had ([Encode]); a new file is UTF-8 without BOM, with the
// line ending of the system. It returns [ErrNotOwned] for a file project.json does not list
// and [ErrExternalEdit], leaving the file as is, if it was changed since the
// last write and the change was not acknowledged. Any sync point of the file
// is forgotten: see [Project.WriteProjectionAt].
func (p *Project) WriteProjection(rel string, data []byte) error {
	return p.WriteProjectionAt(rel, data, nil)
}

// WriteProjectionAt is [Project.WriteProjection] that also records point as
// the sync point of the file, in the same record as the hash of what it wrote,
// so that the two always describe the same bytes. point is opaque to Go (the
// webview keeps the document's heads in it); nil means none. A point is
// recorded even when the file already holds the bytes. It returns
// [ErrSyncPoint] for a point that is not valid.
func (p *Project) WriteProjectionAt(rel string, data, point []byte) error {
	if err := checkSyncPoint(point); err != nil {
		return err
	}
	return p.writeEntry(rel, func() (*projectionWrite, error) {
		recorded, err := p.owned(rel) // after the settlement, which may have recorded the last write's bytes
		if err != nil {
			return nil, err
		}
		old, exists, err := p.readDisk(rel)
		if err != nil {
			return nil, err
		}
		if exists && hashOf(old) != recorded {
			return nil, fmt.Errorf("%w: %q", ErrExternalEdit, rel)
		}
		format := Text{Encoding: EncodingUTF8, EOL: SystemEOL()}
		if exists {
			if prev, err := Decode(old); err == nil {
				format = prev
			}
		}
		format.Body = string(data)
		out := Encode(format)
		if exists && hashOf(out) == recorded {
			// Already what the file holds: no rewrite, so no window to clobber a concurrent edit.
			if bytes.Equal(p.points[rel], point) {
				return nil, nil
			}
			return nil, p.record(rel, recorded, point)
		}
		return &projectionWrite{src: bytes.NewReader(out), want: wantFile{absent: !exists, sum: recorded}, point: point}, nil
	})
}

// Acknowledge records the current content of the owned file rel as seen, so
// the next [Project.WriteProjection] may replace it. Use it once the user has
// imported or ignored an external edit. The sync point of the file is
// forgotten: see [Project.AcknowledgeAt].
func (p *Project) Acknowledge(rel string) error {
	return p.AcknowledgeAt(rel, nil)
}

// AcknowledgeAt is [Project.Acknowledge] that also records point as the sync
// point of the file, with the hash, in one record. It returns [ErrSyncPoint]
// for a point that is not valid.
func (p *Project) AcknowledgeAt(rel string, point []byte) error {
	if err := checkSyncPoint(point); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.owned(rel); err != nil {
		return err
	}
	current, _, err := p.diskHash(rel)
	if err != nil {
		return err
	}
	return p.record(rel, current, point)
}

// SetSyncPoint records point as the sync point of the owned file rel without
// touching the file or its recorded hash: how a session that opens a file it
// does not write (save with Ctrl+S) says the document and the file agree. It
// returns [ErrExternalEdit] if the file is no longer what the hash records, as
// the point would then describe other bytes, and [ErrSyncPoint] for an empty
// or invalid point.
func (p *Project) SetSyncPoint(rel string, point []byte) error {
	if len(point) == 0 {
		return fmt.Errorf("%w: empty", ErrSyncPoint)
	}
	if err := checkSyncPoint(point); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	recorded, err := p.owned(rel)
	if err != nil {
		return err
	}
	current, _, err := p.diskHash(rel)
	if err != nil {
		return err
	}
	if current != recorded {
		return fmt.Errorf("%w: %q", ErrExternalEdit, rel)
	}
	if bytes.Equal(p.points[rel], point) {
		return nil
	}
	return p.record(rel, recorded, point)
}

// SyncPoint returns the point recorded with the hash of the owned file rel, or
// nil if there is none: where the document and the file last agreed.
func (p *Project) SyncPoint(rel string) ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.owned(rel); err != nil {
		return nil, err
	}
	return bytes.Clone(p.points[rel]), nil
}

// record stores hash, with point (nil: none), as the last seen content of rel
// and persists them in one record. The caller holds p.mu. A failed save is
// returned: the file is already written, so the next start reports it as an
// external edit, which is safe.
func (p *Project) record(rel, hash string, point []byte) error {
	p.m.Files[rel] = hash
	if point == nil {
		delete(p.points, rel)
	} else {
		p.points[rel] = bytes.Clone(point)
	}
	delete(p.notified, rel)
	return p.saveOwned(rel)
}

// recordWrittenLocked records the bytes of the write m as what Go wrote at rel, with the base m carries (BN-11: a
// blob copy's `content`; a write with none clears the base), in the one record write. The caller holds p.mu.
func (p *Project) recordWrittenLocked(rel string, m swapMark) error {
	if b, ok := hexHash32(m.Base); ok {
		p.bases[rel] = b
	} else {
		delete(p.bases, rel)
	}
	return p.record(rel, m.Next, m.Point)
}

// emptyHash is the hash of an empty file.
var emptyHash = hashOf(nil)

// readDisk returns the bytes of rel on disk; exists is false when the file is
// absent. The caller holds p.mu.
func (p *Project) readDisk(rel string) (data []byte, exists bool, err error) {
	if exists, err = p.regular(rel); err != nil || !exists {
		return nil, false, err
	}
	data, err = readLimited(p.root, rel, store.MaxValue)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("project: read %s: %w", rel, err)
	}
	return data, true, nil
}

func hashOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// readLimited reads the file name of r, refusing one larger than limit bytes.
func readLimited(r *os.Root, name string, limit int64) ([]byte, error) {
	f, err := openFile(r, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only handle
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("%s is %d bytes, over the limit of %d", name, info.Size(), limit)
	}
	return io.ReadAll(io.LimitReader(f, limit+1))
}

// makeFolder creates the directory name in base, or "name (2)", "name (3)"…
// if it exists, and returns the name it created.
func makeFolder(base *os.Root, name string) (string, error) {
	for n := 1; n <= maxCollisions; n++ {
		candidate := SuffixedFolderName(name, n)
		err := base.Mkdir(candidate, 0o700)
		if err == nil {
			return candidate, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("project: create folder %q: %w", candidate, err)
		}
	}
	return "", fmt.Errorf("project: no free folder name for %q", name)
}

// folderName turns a title into a name that is safe on every file system:
// path separators, reserved and control characters become "-", leading and
// trailing dots and spaces go, and the length is bounded.
func folderName(title string) string {
	var b strings.Builder
	for _, r := range title {
		if unicode.IsControl(r) || strings.ContainsRune(unsafeFolderRun, r) {
			r = '-'
		}
		b.WriteRune(r)
	}
	name := strings.Trim(b.String(), ". ")
	if runes := []rune(name); len(runes) > maxFolderRunes {
		name = strings.TrimRight(string(runes[:maxFolderRunes]), ". ")
	}
	if name == "" {
		return DefaultTitle
	}
	return name
}

// sniffLen is how much of a file is decoded first to tell text from the rest,
// whatever the file's size.
const sniffLen = 4096

// ErrTooLarge is returned when a file that may be text is over the size a
// document holds; its bytes are not read past [sniffLen].
var ErrTooLarge = errors.New("project: file too large")

// readText reads name for decoding as text. The first [sniffLen] bytes are
// decoded first: bytes that are not text give [ErrBinary] whatever the size,
// so a big binary file is never read in full to learn what it is (ADR 0027
// rule 6). A file that may be text but is over limit gives [ErrTooLarge].
func readText(r *os.Root, name string, limit int64) ([]byte, error) {
	f, err := openFile(r, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only handle
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	head := make([]byte, min(sniffLen, max(info.Size(), 0)))
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	head = head[:n]
	prefix := head
	if int64(n) < info.Size() {
		prefix = trimPartialRune(head) // a rune cut by the prefix is not a binary byte
	}
	if _, err := Decode(prefix); errors.Is(err, ErrBinary) {
		return nil, err
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("%w: %s is %d bytes, over the limit of %d", ErrTooLarge, name, info.Size(), limit)
	}
	rest, err := io.ReadAll(io.LimitReader(f, limit+1-int64(n)))
	if err != nil {
		return nil, err
	}
	return append(head, rest...), nil
}

// trimPartialRune drops a UTF-8 sequence cut at the end of b.
func trimPartialRune(b []byte) []byte {
	for i := 1; i <= min(utf8.UTFMax-1, len(b)); i++ {
		c := b[len(b)-i]
		if utf8.RuneStart(c) {
			if c >= 0x80 && !utf8.FullRune(b[len(b)-i:]) {
				return b[:len(b)-i]
			}
			break
		}
	}
	return b
}

// openHook, when set by a test, is called with the name of every file the
// project opens to read its content (folders are not counted). It lets a test
// prove that an operation reads no content; production leaves it unset. An
// atomic pointer, so a test that sets it races with no other test's reads.
var openHook atomic.Pointer[func(name string)]

// openFile opens the file name of r for reading; see [openRead].
func openFile(r *os.Root, name string) (*os.File, error) { return openRead(r, name, 0) }

// openRead opens the file name of r for reading, with flag added (oNoFollow), the
// one place a project file is opened, so openHook sees every content read. The open
// never blocks (oNonBlock): a regular file swapped for a fifo since the caller's
// Lstat would otherwise wait for a writer, with p.mu held.
func openRead(r *os.Root, name string, flag int) (*os.File, error) {
	if hook := openHook.Load(); hook != nil {
		(*hook)(name)
	}
	return r.OpenFile(name, os.O_RDONLY|oNonBlock|flag, 0)
}

// hashRegular streams into w the file name of r that info, its Lstat, describes, if
// that is a regular file with one name: opened through [openRead] without following
// a link, and checked to be that very file. same is false when it is not, with
// nothing read (a fifo is never opened, a link never followed, a file swapped since
// the Lstat never read), along with the open's error if the open failed.
func hashRegular(r *os.Root, name string, info fs.FileInfo, w io.Writer) (same bool, err error) {
	if !info.Mode().IsRegular() || hardLinks(info) > 1 {
		return false, nil
	}
	f, err := openRead(r, name, oNoFollow)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }() // read-only handle
	if got, err := f.Stat(); err != nil || !os.SameFile(got, info) {
		return false, err
	}
	_, err = io.Copy(w, f)
	return true, err
}
