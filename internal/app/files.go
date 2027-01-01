package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/trust"
	pblob "github.com/oioio-space/inkwell/protocol/blob"
)

const (
	// maxFetching bounds the blobs [Files] has asked the service for at once:
	// the service downloads four, and the next ones wait in line.
	maxFetching = 2 * blob.MaxTransfers
	// retryNoPeer bounds how long a blob that no peer had waits before it is
	// asked for again, unless a peer connects or leaves first (BN-8).
	retryNoPeer = 30 * time.Second
	// minHolderWait is the least wait of a blob that no peer had (BN-8).
	minHolderWait = time.Second
	// retryBroken is how long a blob that failed its checks waits.
	retryBroken = 5 * time.Minute
	// recentFor is how long a blob that was just stored here stays referenced
	// without the index saying so: the time for the index to reach the webview.
	recentFor = time.Hour
	// gcEvery is how often the unreferenced blobs are looked for.
	gcEvery = 24 * time.Hour
)

// pathState is what the arrival learnt of a blob path for the version the tree gives it (BN-8, BN-10). A path has one
// state at a time; a path with no mark is due.
type pathState uint8

const (
	// pathNone: no mark, the write failed in a way the version's retry answers; never stored in [Files.marks].
	pathNone pathState = iota
	// pathWritten: the visible copy is there, written or adopted; not written again until released (BN-10).
	pathWritten
	// pathHeld: her file is there (claimed, or edited outside Inkwell): not written until released (BN-8).
	pathHeld
	// pathUnsafe: the folder cannot take the write without risking her change (§14 point 8): until a new version
	// or path, or a restart; a read never releases it.
	pathUnsafe
	// pathOutdated: the project's tree did not give the version there (ErrBlobMoved): until the next tree.
	pathOutdated
)

// pathMark is the state of a path for the version v, always the version the tree gives the path. seq numbers the
// marks set, so that a read of the disk releases only the very mark it judged (see [Files.BlobState]).
type pathMark struct {
	v   blob.Ref
	st  pathState
	seq uint64
}

// pathStateOf is the state a write of a visible copy that returned err leaves its path in: written (or adopted) for
// nil, held for her file, unsafe for a folder that cannot take it, outdated for a version the project's tree no
// longer gives there; pathNone for any other error, which the version's retry answers.
func pathStateOf(err error) pathState {
	switch {
	case err == nil:
		return pathWritten
	case errors.Is(err, project.ErrExternalEdit):
		return pathHeld
	case errors.Is(err, project.ErrNoSafeReplace):
		return pathUnsafe
	case errors.Is(err, project.ErrBlobMoved):
		return pathOutdated
	}
	return pathNone
}

// failure says until when a blob is left alone after a failed attempt, and
// whether it failed only for lack of a peer that has it.
type failure struct {
	until  time.Time // not for unwritable, which waits for the disk (see [Files.disk])
	since  time.Time // noPeer: the first `missing` since the last peer change; unwritable: the last failed write
	noPeer bool
	// unwritable: the store or a visible copy could not be written; said until an attempt succeeds (AR-5).
	unwritable bool
}

// holderWait is how long a blob that no peer had waits, once waited is the time since its first `missing`: the
// time already waited, at least minHolderWait, at most retryNoPeer (BN-8). Once a peer holds the blob, the next ask
// comes within the time already waited: about the holder's own arrival (FM1b-4c).
func holderWait(waited time.Duration) time.Duration {
	return min(max(minHolderWait, waited), retryNoPeer)
}

// equalJitter draws a wait in [w/2, w]: the rounds of devices that wait for the same holder spread out, and none
// asks again at once.
func equalJitter(w time.Duration) time.Duration {
	return w/2 + rand.N(w-w/2+1) // #nosec G404 -- a retry's timing, not a secret.
}

// FilesOptions tunes [NewFiles]. Allowed is required.
type FilesOptions struct {
	// Allowed says whether a peer may be served and asked for blobs: an active
	// member of the project, not suspended.
	Allowed func(transport.PeerID) bool
	// Drop, if not nil, closes the connections to a peer that sent forged
	// slices three times.
	Drop func(transport.PeerID)
	// Log receives the diagnostics, never file contents. Nil discards them.
	Log *slog.Logger
	// Blob tunes the blob store: quotas, clock. Its Log defaults to Log.
	Blob blob.Options
	// Timeout bounds the wait for a peer's answer to one request; zero means
	// the blob service's default, 30 s.
	Timeout time.Duration
	// Project is the id of the open project (its trust genesis, spec §6.1). The webview derives the blob node ids from
	// it (BN-2, FO-6).
	Project trust.ProjectID
}

// Files is the multi-file side of the open project (ADR 0023): the
// storage that the store stream serves, which is the [project.Project]
// plus the blob store, and the machinery that brings the files of the project
// tree in.
//
// The webview materializes the project tree from the index and sends it with
// [Files.SetTree]; Go projects the text files and folders at once. For every
// blob of the tree it asks the connected members, over the bulk lane, for what
// is not in the store, 4 at a time, the smallest first, and writes the visible
// copy once the blob is verified: nothing appears in the folder before. It
// serves its own blobs to the members, only those the project refers to
// ([Files.SetReferenced]).
//
// Create one with [NewFiles] and run it with [Files.Run].
type Files struct {
	*project.Project
	blobs     *blob.Store
	blobsRoot *os.Root
	svc       *blob.Service
	log       *slog.Logger
	project   trust.ProjectID // the open project's id, for the identity of a blob claim (BN-2)

	// writeBlob writes a visible copy: the project's WriteBlob, replaced by tests to reach its failures.
	writeBlob func(rel string, hash [32]byte, src io.Reader) error

	// mu guards the fields below. The blobs of the tree go by version, a hash and a size: two nodes of one hash with
	// different sizes are two versions, each fetched and judged on its own, so that a forged size is the fault of its
	// version alone (BN-9).
	mu         sync.Mutex
	refs       map[blob.Hash]struct{}          // what the index refers to, trash and packages included
	wanted     map[blob.Ref][]string           // the versions of the tree, each with the paths it puts it at
	inTree     map[blob.Hash]struct{}          // the hashes of wanted: referenced while the tree names them
	authors    map[blob.Ref][]transport.PeerID // the writers of each version's nodes, asked first (BN-7)
	marks      map[string]pathMark             // what was learnt of each path for its version; none: the path is due
	trees      uint64                          // trees set so far: an ErrBlobMoved from before the last marks nothing
	marked     uint64                          // marks set so far: the seq of the last
	sizeFaults map[blob.Ref]struct{}           // versions whose size is not the blob's: never asked for again (BN-9)
	failed     map[blob.Ref]failure            // versions not to ask for yet
	// disk is the one wait of all the unwritable versions: a full disk is one cause, however many files it stops. A
	// few of them try it for all at the next tree and after a wait that grows like a holder wait, so that a person who
	// frees their disk restarts nothing; one written ends the wait.
	disk       struct{ since, until time.Time }
	refused    map[blob.Ref]struct{}   // versions of the tree over the size limit: never asked for
	flying     map[blob.Ref]struct{}   // asked for now
	paused     bool                    // the project is over its quota, waiting for the user
	recent     map[blob.Hash]time.Time // blobs stored here, referenced until the index says so
	known      bool                    // the webview has said what it refers to
	nextGC     time.Time               // when the unreferenced blobs are looked for next
	stored     map[string]storedFile   // by path, what the last StoreBlob read, for its ClaimBlob (FO-6)
	onWrite    func(rel string)        // told when a project file was written, see SetOnWrite
	onHeld     func(rel string)        // told when a path is found held or unsafe, see SetOnHeld
	onStored   func()                  // told when a fetch put a blob in the store, see SetOnStored
	onProgress func()                  // told when the status changed, see SetOnProgress
	wake       chan struct{}           // capacity 1: "something changed"
	news       chan struct{}           // capacity 1: "the status may have changed", see pushProgress
	// awaited holds, by path, the version whose visible copy is awaited (AR-2): see awaitLocked.
	awaited map[string]awaitedCopy
	// heard holds, for each version asked for, when its last verified slice arrived, or its first request left if
	// none did; zero once no peer had it. A version is waiting for someone [waitingAfter] after that time (AR-4), and
	// its entry then outlives the attempt that failed, until a verified slice or the tree drops the version.
	heard   map[blob.Ref]time.Time
	now     func() time.Time
	jitter  func(time.Duration) time.Duration // draws a holder wait (equalJitter; fixed by tests)
	onPump  func(ctx context.Context)         // tests only: told before each pump of Run
	onRead  func(rel string)                  // tests only: told between BlobState's read of the disk and its lock
	closing sync.Once
}

var (
	_ bridge.KV         = (*Files)(nil)
	_ bridge.Projection = (*Files)(nil)
	_ bridge.Tree       = (*Files)(nil)
)

// NewFiles opens the blob store of the project p, in .inkwell/blobs, and the
// pull service over bulk, the bulk lane of the network node. It consumes the
// events of bulk: nothing else may read them. Close the result after [Files.Run]
// has returned, before closing p.
func NewFiles(p *project.Project, bulk transport.Transport, o FilesOptions) (*Files, error) {
	if o.Allowed == nil {
		return nil, errors.New("app: FilesOptions.Allowed is required")
	}
	log := o.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	root, err := p.OpenDir("blobs")
	if err != nil {
		return nil, fmt.Errorf("opening blob store: %w", err)
	}
	if o.Blob.Log == nil {
		o.Blob.Log = log
	}
	store, err := blob.Open(root, o.Blob)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	f := &Files{
		Project: p, blobs: store, blobsRoot: root, log: log, project: o.Project,
		writeBlob:  p.WriteBlob,
		refs:       map[blob.Hash]struct{}{},
		recent:     map[blob.Hash]time.Time{},
		stored:     map[string]storedFile{},
		wanted:     map[blob.Ref][]string{},
		inTree:     map[blob.Hash]struct{}{},
		marks:      map[string]pathMark{},
		sizeFaults: map[blob.Ref]struct{}{},
		failed:     map[blob.Ref]failure{},
		refused:    map[blob.Ref]struct{}{},
		flying:     map[blob.Ref]struct{}{},
		wake:       make(chan struct{}, 1),
		news:       make(chan struct{}, 1),
		awaited:    map[string]awaitedCopy{},
		heard:      map[blob.Ref]time.Time{},
		now:        o.Blob.Now,
		jitter:     equalJitter,
	}
	if f.now == nil {
		f.now = time.Now
	}
	f.svc, err = blob.NewService(bulk, store, blob.ServiceOptions{
		Referenced: f.referenced,
		Allowed:    o.Allowed,
		Drop:       o.Drop,
		Log:        log,
		Timeout:    o.Timeout,
		OnAsk:      f.asking,
		OnSlice:    f.verified,
	})
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	return f, nil
}

// SetOnWrite sets fn to be called after a text file of the project was written
// from the document, with its path ("" when the whole tree changed): what the
// preview recompiles on. fn runs on the caller's goroutine and must not block.
func (f *Files) SetOnWrite(fn func(rel string)) {
	f.mu.Lock()
	f.onWrite = fn
	f.mu.Unlock()
}

// SetOnHeld sets fn to be called, once, when the arrival finds the file at a blob path hers (held: her claimed
// file, or a visible copy she edited outside Inkwell, BN-8) or the folder unable to take its write safely (unsafe,
// §14 point 8): the store stream's [bridge.StoreServer.NotifyBlob], after which the webview reads the path's
// [Files.BlobState]. fn runs on a fetch's goroutine and must not block.
func (f *Files) SetOnHeld(fn func(rel string)) {
	f.mu.Lock()
	f.onHeld = fn
	f.mu.Unlock()
}

// SetOnStored sets fn to be called when a fetch has put a blob in the store, before its visible copies are
// written: the store stream's [bridge.StoreServer.NotifyStored]. fn runs on a fetch's goroutine and must not block.
func (f *Files) SetOnStored(fn func()) {
	f.mu.Lock()
	f.onStored = fn
	f.mu.Unlock()
}

// wrote tells the listener that rel changed.
func (f *Files) wrote(rel string) {
	f.mu.Lock()
	fn := f.onWrite
	f.mu.Unlock()
	if fn != nil {
		fn(rel)
	}
}

// WriteProjection writes the project file rel from the document (see
// [project.Project.WriteProjection]) and tells the listener.
func (f *Files) WriteProjection(rel string, data []byte) error {
	err := f.Project.WriteProjection(rel, data)
	if err == nil {
		f.wrote(rel)
	}
	return err
}

// WriteProjectionAt is [Files.WriteProjection] that also records the sync
// point (see [project.Project.WriteProjectionAt]).
func (f *Files) WriteProjectionAt(rel string, data, point []byte) error {
	err := f.Project.WriteProjectionAt(rel, data, point)
	if err == nil {
		f.wrote(rel)
	}
	return err
}

// Close releases the blob store. Call it once [Files.Run] has returned.
func (f *Files) Close() error {
	var err error
	f.closing.Do(func() { err = f.blobsRoot.Close() })
	return err
}

// Blobs returns the blob store, for tests and for the shell's own use.
func (f *Files) Blobs() *blob.Store { return f.blobs }

// referenced says whether the project refers to h: the index (the trash and
// the packages with it), or the current tree.
func (f *Files) referenced(h blob.Hash) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.refs[h]; ok {
		return true
	}
	if _, ok := f.inTree[h]; ok {
		return true
	}
	until, ok := f.recent[h]
	return ok && f.now().Before(until)
}

// poke wakes the loop of [Files.Run].
func (f *Files) poke() {
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

// SetTree projects the tree of the webview (see [project.Project.ApplyTree]) and
// starts bringing in the blobs it lists. It returns the entries it refused,
// each with its reason; a refusal of a hostile name is a security event in the
// log.
func (f *Files) SetTree(entries []project.TreeEntry) ([]project.Rejection, error) {
	res, err := f.ApplyTree(entries)
	for _, rej := range res.Rejected {
		f.log.Warn("tree entry refused", "event", "security", "path", rej.Path, "why", rej.Err)
	}
	wanted := make(map[blob.Ref][]string, len(res.Blobs))
	inTree := make(map[blob.Hash]struct{}, len(res.Blobs))
	authors := map[blob.Ref][]transport.PeerID{}
	current := make(map[string]blob.Ref, len(res.Blobs))
	for _, e := range res.Blobs {
		v := blob.Ref{Hash: blob.Hash(e.Hash), Size: e.Size}
		wanted[v] = append(wanted[v], e.Path)
		inTree[v.Hash] = struct{}{}
		current[e.Path] = v
		// The writers of every node of the version are asked first (BN-7): one fetch per version.
		if a := transport.PeerID(e.Author); a != "" && !slices.Contains(authors[v], a) {
			authors[v] = append(authors[v], a)
		}
	}
	for _, ps := range wanted {
		slices.Sort(ps)
	}
	f.mu.Lock()
	// A new version or a new path releases what was learnt of the old one: its copy is due again. A path the
	// project's tree did not give its version (ErrBlobMoved) waited for this tree.
	maps.DeleteFunc(f.marks, func(rel string, m pathMark) bool {
		return current[rel] != m.v || m.st == pathOutdated
	})
	f.trees++
	// A size fault is the fault of a version: one the tree no longer names is forgotten (BN-9).
	maps.DeleteFunc(f.sizeFaults, func(v blob.Ref, _ struct{}) bool {
		_, named := wanted[v]
		return !named
	})
	f.wanted, f.inTree, f.authors = wanted, inTree, authors
	// A tree is a sign that things moved: the disk is tried again at once, its backoff kept.
	f.disk.until = time.Time{}
	f.treeArrivalLocked(current)
	f.mu.Unlock()
	f.changed()
	f.poke()
	f.wrote("")
	return res.Rejected, err
}

// SetReferenced records the hashes the project refers to: only those are served
// and kept. The first call also lets the garbage collection run, since before
// it nothing is known to be referenced.
func (f *Files) SetReferenced(hashes [][bridge.HashSize]byte) error {
	refs := make(map[blob.Hash]struct{}, len(hashes))
	for _, h := range hashes {
		refs[blob.Hash(h)] = struct{}{}
	}
	f.mu.Lock()
	f.refs, f.known = refs, true
	for h := range refs {
		delete(f.recent, h) // the index has caught up
	}
	f.mu.Unlock()
	f.poke()
	return nil
}

// ReplaceBlob is « Garder le mien » (BN-3, BN-5), and the publication of a file replaced outside Inkwell (BN-11): it
// stores her held or edited file rel as [Files.StoreBlob] does and claims it as the replacement of the `content` of
// the blob node node (see [project.Project.ClaimBlobReplace]), under the identity `<node>|<content>`, pending until
// the webview settles it. It is refused with [project.ErrNotHeld] unless the file is held or edited. The path stays
// hers until the tree gives it her bytes, which the arrival then adopts with no write. A refusal of the store (the
// bound of BN-6, the quota) leaves the file as it was, never written over.
func (f *Files) ReplaceBlob(rel, node string) ([bridge.HashSize]byte, int64, error) {
	return f.put(rel, node, nil)
}

// PublishBlob is [Files.ReplaceBlob] for the publication of her file replaced outside Inkwell (BN-11): the claim
// keeps base, the node's `content` hash the webview saw, and its write of `content` is only over it (see
// [project.Project.ClaimBlobPublish]).
func (f *Files) PublishBlob(rel, node string, base [bridge.HashSize]byte) ([bridge.HashSize]byte, int64, error) {
	return f.put(rel, node, &base)
}

// put stores the file rel and claims it as the replacement of the `content` of node, only over base when it is not
// nil.
func (f *Files) put(rel, node string, base *[bridge.HashSize]byte) ([bridge.HashSize]byte, int64, error) {
	var none [bridge.HashSize]byte
	if err := f.refuseOptedOut(rel); err != nil {
		return none, 0, err
	}
	// A replacement is for her held file (« Garder le mien ») or her edited one (BN-11) alone: anything else is
	// refused before its bytes are stored. The judge reads the file only if its stat moved since the banner's
	// BlobState read it; the claim judges again.
	if st, _, _, err := f.Project.BlobState(rel); err != nil || st != project.BlobHeld && st != project.BlobEdited {
		return none, 0, cmp.Or(err, fmt.Errorf("%w: %q", project.ErrNotHeld, rel))
	}
	r, err := f.storeFile(rel)
	if err != nil {
		return none, 0, err
	}
	identity := pblob.ClaimIdentity(node, r.content)
	switch {
	case base != nil:
		err = f.ClaimBlobPublish(rel, r.sum, identity, r.info, *base)
	default:
		err = f.ClaimBlobReplace(rel, r.sum, identity, r.info)
	}
	if err != nil {
		return none, 0, err
	}
	f.markRecent(r.content.Hash)
	return r.content.Hash, r.content.Size, nil
}

// refuseOptedOut refuses the file rel she keeps to herself (FD-6) with [project.ErrOptedOut], before it is read.
func (f *Files) refuseOptedOut(rel string) error {
	if f.OptedOut(rel) {
		return fmt.Errorf("%w: %q", project.ErrOptedOut, rel)
	}
	return nil
}

// storedFile is one reading of a file into the blob store: its content, the SHA-256 of the bytes read, and the stat
// of the file they were read from, which a claim judges them by.
type storedFile struct {
	content pblob.Content
	sum     string
	info    fs.FileInfo
}

// storeFile reads the file rel into the blob store, claiming nothing (BN-3). It refuses a retired file with no read.
func (f *Files) storeFile(rel string) (storedFile, error) {
	file, info, err := f.OpenFile(rel)
	if err != nil {
		return storedFile{}, err
	}
	defer func() { _ = file.Close() }() // read-only handle
	if f.RetiredUnchanged(rel, info) {  // refused before, and neither the size nor the time moved: no read
		return storedFile{}, fmt.Errorf("%w: %q", project.ErrRetired, rel)
	}
	sum := sha256.New()
	h, err := f.blobs.Put(io.TeeReader(file, sum), info.Size())
	switch {
	case errors.Is(err, blob.ErrTooLarge):
		limit, _ := f.blobs.Limits()
		return storedFile{}, &bridge.TooLargeError{Limit: limit}
	case errors.Is(err, blob.ErrProjectQuota):
		// A resume after a crash finds its bytes stored already: nothing is added, so the quota
		// (checked before the read, on the size alone) does not apply. Only a pending claim of rel for a file
		// of this size can be one; any other file over the quota is refused with no read, so that a pass does
		// not read it in full again.
		if !f.resumes(rel, info.Size()) {
			return storedFile{}, fmt.Errorf("%w: %w", bridge.ErrProjectQuota, err)
		}
		stored, serr := f.storedAlready(file, info.Size(), sum)
		if serr != nil {
			return storedFile{}, fmt.Errorf("%w: %w", bridge.ErrProjectQuota, err)
		}
		h = stored
	case err != nil:
		return storedFile{}, err
	}
	return storedFile{pblob.Content{Hash: h, Size: info.Size()}, hex.EncodeToString(sum.Sum(nil)), info}, nil
}

// StoreBlob is the first request that publishes a found file (FO-6): it stores the bytes of rel, which are served for
// [recentFor] from now, and claims nothing. The webview, which alone reads G, then chooses the node id. It returns a
// [*bridge.TooLargeError], [bridge.ErrProjectQuota], [project.ErrOptedOut] or [project.ErrRetired].
func (f *Files) StoreBlob(rel string) ([bridge.HashSize]byte, int64, error) {
	var none [bridge.HashSize]byte
	if err := f.refuseOptedOut(rel); err != nil {
		return none, 0, err
	}
	f.mu.Lock()
	r, known := f.stored[rel]
	f.mu.Unlock()
	// A file stored already and untouched since is answered from memory: not read again at each pass, and not served,
	// nor counted against the quota, for a further hour.
	if known && f.blobs.Has(r.content.Hash) && f.StillAsRead(rel, r.info) {
		return r.content.Hash, r.content.Size, nil
	}
	r, err := f.storeFile(rel)
	if err != nil {
		return none, 0, err
	}
	f.markRecent(r.content.Hash)
	f.mu.Lock()
	f.stored[rel] = r
	f.mu.Unlock()
	return r.content.Hash, r.content.Size, nil
}

// ClaimStoredBlob is the second request (FO-6): it claims rel under `node|content`, with the free claim (FD-4). A
// store that lost the bytes returns [blob.ErrNotFound], a file that no longer holds them [project.ErrExternalEdit];
// neither claims anything. The claim reads nothing when the stat of the reading of [Files.StoreBlob] is still
// trusted; with no such reading (a restart) it reads the file again and compares its hash.
func (f *Files) ClaimStoredBlob(rel, node string, c pblob.Content) error {
	if !pblob.ValidNodeID(node) {
		return fmt.Errorf("bad node id %q", node)
	}
	if err := f.refuseOptedOut(rel); err != nil { // before [Files.readStored] would read it
		return err
	}
	if !f.blobs.Has(c.Hash) {
		return blob.ErrNotFound
	}
	f.mu.Lock()
	r, ok := f.stored[rel]
	f.mu.Unlock()
	if !ok || r.content != c {
		var err error
		if r, err = f.readStored(rel, c); err != nil {
			return err
		}
	}
	if err := f.ClaimBlob(rel, r.sum, pblob.ClaimIdentity(node, c), r.info); err != nil {
		return err
	}
	f.markRecent(c.Hash) // a claim resumed after a restart has no [Files.StoreBlob] before it
	return nil
}

// readStored reads rel again and refuses it with [project.ErrExternalEdit] unless it holds the content c.
func (f *Files) readStored(rel string, c pblob.Content) (storedFile, error) {
	file, info, err := f.OpenFile(rel)
	if err != nil {
		return storedFile{}, err
	}
	defer func() { _ = file.Close() }() // read-only handle
	sum := sha256.New()
	h, err := blob.HashReader(io.TeeReader(file, sum), info.Size())
	if err != nil {
		return storedFile{}, err
	}
	if h != c.Hash || info.Size() != c.Size {
		return storedFile{}, project.ErrExternalEdit
	}
	return storedFile{c, hex.EncodeToString(sum.Sum(nil)), info}, nil
}

// markRecent keeps the blob h referenced for [recentFor] from now, whatever SetReferenced says meanwhile: a blob just
// put (BN-3) or revived (BN-13) whose node the webview has yet to write.
func (f *Files) markRecent(h blob.Hash) {
	f.mu.Lock()
	f.recent[h] = f.now().Add(recentFor)
	f.mu.Unlock()
}

// ReviveBlob is the first step of a return to an earlier version of a blob node (BN-13): the store must hold the
// blob h, which is then referenced for an hour as after [Files.StoreBlob], so that a collection pass cannot take it
// before the webview writes the node. It returns the size the store holds, which the `content` the webview writes
// states, never a size given by the caller or read from the history (BN-9). A blob the store lacks returns an error
// wrapping [blob.ErrNotFound], and nothing is marked.
func (f *Files) ReviveBlob(h [bridge.HashSize]byte) (int64, error) {
	size, err := f.blobs.Size(blob.Hash(h))
	if err != nil {
		return 0, fmt.Errorf("revive blob %x: %w", h[:4], err)
	}
	f.markRecent(blob.Hash(h))
	return size, nil
}

// BlobsHeld says, for each hash, in order, whether the store holds the blob (BN-12: the list of versions shows the
// ones this device can return to). It reads no blob.
func (f *Files) BlobsHeld(hashes [][bridge.HashSize]byte) ([]bool, error) {
	held := make([]bool, len(hashes))
	for i, h := range hashes {
		held[i] = f.blobs.Has(blob.Hash(h))
	}
	return held, nil
}

// resumes reports whether a claim of rel is pending for a file of size bytes: the interrupted publication of
// this very file, which a put may resume.
func (f *Files) resumes(rel string, size int64) bool {
	for _, c := range f.PendingClaims() {
		if c.Path != rel {
			continue
		}
		_, content, ok := pblob.SplitClaimIdentity(c.Doc)
		return ok && content.Size == size
	}
	return false
}

// storedAlready reads the file again, from its start, into sum and returns its hash if the store holds that
// blob. The error is the reason it does not (the file read wrong, or its blob not stored).
func (f *Files) storedAlready(file *os.File, size int64, sum hash.Hash) (blob.Hash, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return blob.Hash{}, err
	}
	sum.Reset()
	h, err := blob.HashReader(io.TeeReader(file, sum), size)
	if err != nil {
		return blob.Hash{}, err
	}
	if !f.blobs.Has(h) {
		return blob.Hash{}, blob.ErrNotFound
	}
	return h, nil
}

// SettleClaim ends the claim of rel on doc (see [project.Project.SettleClaim]). The claim of a blob that
// ends with no node (retired or released: the node was refused, or never reached G) stops serving the
// bytes it made servable: only G's Referenced keeps a blob that no node names.
func (f *Files) SettleClaim(rel, doc string, outcome project.SettleOutcome) error {
	if err := f.Project.SettleClaim(rel, doc, outcome); err != nil {
		return err
	}
	f.mu.Lock()
	delete(f.stored, rel) // the publication of rel is over
	if _, c, ok := pblob.SplitClaimIdentity(doc); ok && outcome != project.SettleAttested {
		delete(f.recent, c.Hash)
	}
	f.mu.Unlock()
	return nil
}

// SetAside is « Prendre la leur » (see [project.Project.SetAside]): once her held file is moved aside, the path
// is the node's again, released, and its visible copy is due (G6, BN-5). [project.Project.UndoAside], promoted as it
// is, needs no such bookkeeping: the node is still her content, and the base returns with a new tree, which clears
// the mark of the version it replaces. A pending « Garder le mien » of the path is
// retired with it, and her bytes it stored are no longer served.
func (f *Files) SetAside(rel, tag string, sum [sha256.Size]byte) (project.AsideOutcome, string, error) {
	var kept blob.Hash // the bytes of the pending replacement of rel (one claim per path), retired if her file moves
	replacing := false
	for _, c := range f.PendingClaims() {
		if _, content, ok := pblob.SplitClaimIdentity(c.Doc); ok && c.Path == rel && c.Replace {
			kept, replacing = content.Hash, true
		}
	}
	outcome, name, err := f.Project.SetAside(rel, tag, sum)
	if err == nil && outcome == project.AsideMoved {
		f.mu.Lock()
		if replacing {
			delete(f.recent, kept)
		}
		// BN-8: only a held or written mark is released by her file moving aside; an unsafe path stays unsafe (the
		// folder refused, not the file) and an outdated one waits for the next tree.
		if m := f.marks[rel]; m.st == pathHeld || m.st == pathWritten {
			delete(f.marks, rel) // her file, held or an edited written copy, is aside: the path is free, its copy due again
		}
		f.mu.Unlock()
		f.poke()
	}
	return outcome, name, err
}

// BlobState is [project.Project.BlobState], which it overrides: a path whose write the arrival found the folder
// unable to make safely is [project.BlobUnsafe] for its version, which the project cannot know (§14 point 8). The read
// releases a path whose file is no longer what its mark says (BN-8, BN-10), and its copy is due again: a held path
// that the project finds absent or visible has nothing of hers left (she removed her file or put the node's bytes
// back, adopted with no write, or « Prendre la leur » moved it aside as the arrival marked it); a written path found
// absent was deleted outside Inkwell. An unsafe path stays unsafe whatever its file: the folder, not the file, refused
// the write, an absent one included.
func (f *Files) BlobState(rel string) (project.BlobState, [sha256.Size]byte, [sha256.Size]byte, error) {
	f.mu.Lock()
	judged := f.marks[rel]
	f.mu.Unlock()
	st, sum, base, err := f.Project.BlobState(rel)
	if err != nil {
		return st, sum, base, err
	}
	if f.onRead != nil {
		f.onRead(rel)
	}
	f.mu.Lock()
	release := false
	mark := f.marks[rel]
	switch mark.st {
	case pathHeld:
		release = st == project.BlobAbsent || st == project.BlobVisible
	case pathWritten:
		release = st == project.BlobAbsent
	case pathUnsafe:
		st = project.BlobUnsafe
	}
	// The read judged the mark found before it: a mark set since (the copy written, her file held) postdates the read
	// and stays, or the copy would be written again without a release.
	release = release && mark == judged
	if release {
		delete(f.marks, rel)
	}
	f.mu.Unlock()
	if release {
		f.poke()
	}
	return st, sum, base, nil
}

// BlobStatus is the progress of the blobs of the project, for the sidebar:
// "12 of 40 files, 3.2 MB".
type BlobStatus struct {
	// Refused lists the paths of the blobs over the size limit, which are not
	// brought in.
	Refused []string
	// SizeFaults lists the paths of the blobs whose node gives a size that is not
	// the file's (BN-9): never brought in, until a new version.
	SizeFaults []string
	// Files is the number of blobs the tree lists: its versions, a hash and a size each.
	Files int
	// Stored is how many of them are in the store, at their size.
	Stored int
	// Bytes is their total size, and StoredBytes that of the stored ones.
	Bytes, StoredBytes int64
	// Awaited lists the paths whose visible copy is awaited (AR-2), in no order: the page keys and sorts them.
	Awaited []ArrivalFile
	// ReceivedBytes is the verified bytes of the versions of the tree that are here, stored or in an unfinished
	// download, each version once.
	ReceivedBytes int64
	// Limit is the project quota in bytes.
	Limit int64
	// NeedsConfirmation is true when bringing in the rest would take the
	// project over its quota: nothing more is downloaded until the user
	// confirms with [Files.Confirm].
	NeedsConfirmation bool
}

// Status reports the progress of the blobs of the tree.
func (f *Files) Status() BlobStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := BlobStatus{NeedsConfirmation: f.paused}
	_, st.Limit = f.blobs.Limits()
	now := f.now()
	if n := len(f.awaited); n > 0 {
		st.Awaited = make([]ArrivalFile, 0, n)
	}
	parts := f.blobs.Partials() // before any Size: see [blob.Store.Partials]
	for ref, paths := range f.wanted {
		st.Files++
		st.Bytes += ref.Size
		// Partial bytes go by hash, versions by hash and size: a node with a forged size holds no more than it says.
		held := min(parts[ref.Hash], ref.Size)
		here := f.hereLocked(ref)
		if here {
			held = ref.Size
			st.Stored++
			st.StoredBytes += ref.Size
		}
		st.ReceivedBytes += held
		_, refused := f.refused[ref]
		if refused {
			st.Refused = append(st.Refused, paths...)
		}
		_, fault := f.sizeFaults[ref]
		if fault {
			st.SizeFaults = append(st.SizeFaults, paths...)
		}
		if !refused && !fault && len(f.awaited) > 0 { // nothing awaited, the steady state: no path is looked up
			st.Awaited = f.appendAwaitedLocked(st.Awaited, ref, paths, held, here, now)
		}
	}
	slices.Sort(st.Refused)
	slices.Sort(st.SizeFaults)
	return st
}

// Confirm accepts a project over its quota, after the user agreed: the blobs
// that were waiting are brought in.
func (f *Files) Confirm() {
	f.blobs.Confirm()
	f.mu.Lock()
	f.paused = false
	f.mu.Unlock()
	f.changed()
	f.poke()
}

// Run serves the blobs to the members and brings in those the tree lists, until
// ctx is done. It returns the error that ended the service, ctx's error when ctx
// did, and waits for its fetches.
func (f *Files) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	defer wg.Wait()
	svcCtx, stop := context.WithCancel(ctx)
	defer stop()
	svcDone := make(chan error, 1)
	wg.Go(func() { f.pushProgress(svcCtx) })
	wg.Go(func() { svcDone <- f.svc.Run(svcCtx) })
	timer := time.NewTimer(retryNoPeer)
	defer timer.Stop()
	for {
		peers := f.svc.PeersChanged() // before pump, so that no arrival is missed
		if f.onPump != nil {
			f.onPump(ctx)
		}
		wait := f.pump(ctx, &wg)
		f.collect()
		timer.Reset(wait) // a wait read on f.now, kept by a real timer: one clock in production and under synctest
		select {
		case <-f.wake:
		case <-peers:
			f.retryNoPeer()
		case <-timer.C:
		case err := <-svcDone:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// retryNoPeer forgets that the blobs no peer had were not found: a peer came or
// went, and the next one may have them.
func (f *Files) retryNoPeer() {
	f.mu.Lock()
	defer f.mu.Unlock()
	maps.DeleteFunc(f.failed, func(_ blob.Ref, fl failure) bool { return fl.noPeer })
}

// pump starts the fetches that are due: blobs of the tree with a path whose
// visible copy is due, the smallest first, a few at a time. It returns how long
// Run may sleep: until the earliest wait, strictly after now, of a blob it would
// start but for that wait, and at most retryNoPeer.
func (f *Files) pump(ctx context.Context, wg *sync.WaitGroup) (wait time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	wait = retryNoPeer
	if f.paused {
		return wait
	}
	now := f.now()
	var due, unwritable []blob.Ref
	for ref := range f.wanted {
		_, refused := f.refused[ref]
		_, flying := f.flying[ref]
		if refused || flying || !f.dueLocked(ref) { // the map lookups first: dueLocked scans the version's paths
			continue
		}
		fl := f.failed[ref]
		if fl.unwritable {
			unwritable = append(unwritable, ref)
			continue
		}
		if now.Before(fl.until) {
			wait = min(wait, fl.until.Sub(now))
			continue
		}
		due = append(due, ref)
	}
	// A few of the unwritable versions try the disk for all, those tried longest ago first.
	switch {
	case len(unwritable) == 0:
	case now.Before(f.disk.until):
		wait = min(wait, f.disk.until.Sub(now))
	default:
		slices.SortFunc(unwritable, func(a, b blob.Ref) int { return f.failed[a].since.Compare(f.failed[b].since) })
		due = append(due, unwritable[:min(len(unwritable), maxFetching)]...)
	}
	slices.SortFunc(due, func(a, b blob.Ref) int {
		return cmp.Or(cmp.Compare(a.Size, b.Size), slices.Compare(a.Hash[:], b.Hash[:]))
	})
	for _, ref := range due {
		if len(f.flying) >= maxFetching {
			break
		}
		f.flying[ref] = struct{}{}
		authors := f.authors[ref]
		wg.Go(func() { f.fetch(ctx, ref, authors) })
	}
	return wait
}

// dueLocked reports whether a path of the version ref is due (see [Files.dueAtLocked]). A version whose size is a
// fault is never due (BN-9).
func (f *Files) dueLocked(ref blob.Ref) bool {
	if _, fault := f.sizeFaults[ref]; fault {
		return false
	}
	return slices.ContainsFunc(f.wanted[ref], func(rel string) bool { return f.dueAtLocked(rel, ref) })
}

// dueAtLocked reports whether the copy of the version v at the path rel is due: the path has no mark for v. A marked
// path, written, held, unsafe or outdated, is never tried again before it is released or the tree changes (BN-8,
// BN-10): the one predicate of what [Files.pump] fetches and [Files.materialize] writes. The caller holds f.mu.
func (f *Files) dueAtLocked(rel string, v blob.Ref) bool {
	m, marked := f.marks[rel]
	return !marked || m.v != v
}

// fetch brings in one blob, asking authors first, and writes its visible copies.
func (f *Files) fetch(ctx context.Context, ref blob.Ref, authors []transport.PeerID) {
	err := f.svc.Fetch(ctx, ref, authors...)
	if err == nil {
		f.mu.Lock()
		delete(f.heard, ref) // the bytes are here: the wait for someone is over, however slow the copies are (AR-4)
		onStored := f.onStored
		f.mu.Unlock()
		if onStored != nil {
			onStored()
		}
		err = f.materialize(ref)
	}
	f.mu.Lock()
	delete(f.flying, ref)
	// AR-4, « il le reste jusqu'à la prochaine tranche vérifiée »: a version waiting for someone stays so through a
	// failure of another kind (a quota refusal before any request, say), so that lifting what hid it (a pause, AR-5)
	// says « waiting » again, not « queued ». Only a success or a failure before that wait forgets the clock.
	switch at, asked := f.heard[ref]; {
	case errors.Is(err, blob.ErrNoPeer):
		f.heard[ref] = time.Time{} // waiting for someone until a verified slice (AR-4)
	case err == nil || asked && !at.IsZero() && f.now().Sub(at) < waitingAfter:
		delete(f.heard, ref)
	}
	if err != nil {
		f.awaitLocked(ref) // whatever failed, its copies still due are awaited, a stored version's too (AR-2)
	}
	switch {
	case err == nil:
		if f.failed[ref].unwritable {
			f.disk.since, f.disk.until = time.Time{}, time.Time{} // the disk takes writes again: the others go at once
		}
		delete(f.failed, ref)
	case ctx.Err() != nil: // stopped
	case errors.Is(err, blob.ErrNoPeer):
		now := f.now()
		since := now
		if old, ok := f.failed[ref]; ok && old.noPeer {
			since = old.since
		}
		f.failed[ref] = failure{until: now.Add(f.jitter(holderWait(now.Sub(since)))), since: since, noPeer: true}
	case errors.Is(err, blob.ErrProjectQuota):
		f.paused = true
	case errors.Is(err, blob.ErrSizeMismatch):
		// The node's fault, not the holders' (BN-9): its writers gave a size that is not the file's.
		f.sizeFaults[ref] = struct{}{}
		f.log.Warn("blob node with a wrong size not brought in", "event", "security", "authors", authors,
			"hash", ref.Hash, "size", ref.Size)
	case errors.Is(err, blob.ErrCorrupt):
		// A blob found damaged is fetched again: not a disk that cannot take the file (AR-5).
		f.failed[ref] = failure{until: f.now().Add(retryBroken)}
		f.log.Warn("bringing in a blob failed", "hash", ref.Hash, "err", err)
	default:
		now := f.now()
		if f.disk.since.IsZero() {
			f.disk.since = now
		}
		// Said once per wait of the disk, not once per file it stops.
		if !now.Before(f.disk.until) {
			f.log.Warn("bringing in a blob failed", "hash", ref.Hash, "err", err)
		}
		f.disk.until = now.Add(holderWait(now.Sub(f.disk.since)))
		f.failed[ref] = failure{since: now, unwritable: true}
	}
	f.mu.Unlock()
	f.changed()
	f.poke()
}

// materialize writes the visible copy of the stored version v at every path the tree gives it whose copy is due, and
// marks each path with what the write found (see [pathStateOf]). A path whose file is hers (claimed, or edited
// outside Inkwell) is left alone: held until she chooses (BN-8). A path the folder cannot write safely is left alone
// too: unsafe (§14 point 8). Neither is tried again before it is released or the tree changes, and each is announced
// once to the listener of [Files.SetOnHeld].
func (f *Files) materialize(v blob.Ref) error {
	f.mu.Lock()
	trees := f.trees
	due := slices.DeleteFunc(slices.Clone(f.wanted[v]), func(rel string) bool { return !f.dueAtLocked(rel, v) })
	f.mu.Unlock()
	type tried struct {
		rel string
		st  pathState
	}
	got := make([]tried, 0, len(due))
	var errs []error
	for _, rel := range due {
		err := f.writeCopy(rel, v.Hash)
		st := pathStateOf(err)
		switch st {
		case pathNone:
			if errors.Is(err, project.ErrBlobMismatch) {
				_ = f.blobs.Remove(v.Hash) // rotten on disk: let it be fetched again
				err = blob.ErrCorrupt
			}
			errs = append(errs, err)
			continue
		case pathHeld:
			f.log.Warn("file of hers at a blob path, not replaced", "path", rel)
		case pathUnsafe:
			f.log.Warn("the project folder cannot take the file's write safely", "path", rel, "err", err)
		}
		got = append(got, tried{rel, st})
	}
	f.mu.Lock()
	var announce []string
	for _, t := range got {
		mark := pathMark{v: v, st: t.st}
		switch {
		case !slices.Contains(f.wanted[v], t.rel): // only what still stands: the tree may have moved on meanwhile
		case t.st == pathOutdated && trees != f.trees: // a tree set since the try may give v there again: due at once
		case f.marks[t.rel].v == v && f.marks[t.rel].st == t.st: // two tries of v overlapped: announced once
		default:
			f.marked++
			mark.seq = f.marked
			f.marks[t.rel] = mark
			if t.st != pathOutdated {
				delete(f.awaited, t.rel) // written, held or unsafe: no longer awaited (AR-2)
			}
			if t.st == pathHeld || t.st == pathUnsafe {
				announce = append(announce, t.rel)
			}
		}
	}
	onHeld := f.onHeld
	f.mu.Unlock()
	if onHeld != nil {
		for _, rel := range announce {
			onHeld(rel)
		}
	}
	return errors.Join(errs...)
}

// writeCopy streams the stored blob h into the visible file rel; the project
// checks the content against h as it goes, so nothing is held in memory.
func (f *Files) writeCopy(rel string, h blob.Hash) error {
	src, _, err := f.blobs.Reader(h)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }() // read-only handle
	return f.writeBlob(rel, h, src)
}

// collect removes the blobs that nothing has referenced for 30 days, once a day,
// when the webview has said what is referenced.
func (f *Files) collect() {
	f.mu.Lock()
	now := f.now()
	if !f.known || now.Before(f.nextGC) {
		f.mu.Unlock()
		return
	}
	f.nextGC = now.Add(gcEvery)
	f.mu.Unlock()
	res, err := f.blobs.GC(f.referenced, blob.UnreferencedTTL)
	if err != nil {
		f.log.Warn("blob garbage collection", "err", err)
	}
	if res.Removed > 0 {
		f.log.Info("unreferenced blobs removed", "removed", res.Removed, "freed", res.Freed)
	}
}

// pending returns the hashes of the tree that are not stored, for tests.
func (f *Files) pending() []blob.Hash {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []blob.Hash
	for h := range f.inTree {
		if !f.blobs.Has(h) {
			out = append(out, h)
		}
	}
	slices.SortFunc(out, func(a, b blob.Hash) int { return slices.Compare(a[:], b[:]) })
	return out
}
