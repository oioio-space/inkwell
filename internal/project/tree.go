package project

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"lukechampine.com/blake3"

	"github.com/oioio-space/inkwell/internal/store"
)

// MaxNodes is the most entries a project tree may have (ADR 0023). The
// webview drops the ones beyond it, and Go refuses a longer list.
const MaxNodes = 10000

// NodeType says what an entry of the project tree is.
type NodeType uint8

// The node types. The numeric values are part of the store stream protocol.
const (
	// NodeDir is a folder.
	NodeDir NodeType = iota
	// NodeText is a text file, a document of its own.
	NodeText
	// NodeBlob is a binary file, named by its hash.
	NodeBlob
)

// String returns "dir", "text" or "blob".
func (t NodeType) String() string {
	switch t {
	case NodeDir:
		return "dir"
	case NodeText:
		return "text"
	case NodeBlob:
		return "blob"
	}
	return "NodeType(?)"
}

// TreeEntry is one node of the project tree, as the webview materialized it
// from the project index (ADR 0023). Go does not read the index: it takes this
// list as a claim of a peer, and checks every path before it touches the disk.
type TreeEntry struct {
	// Path is relative to the project folder, with forward slashes.
	Path string
	// URL is the automerge URL of the document of a text file.
	URL string
	// Size is the length in bytes the index gives a blob.
	Size int64
	// Hash is the BLAKE3 hash of a blob.
	Hash [32]byte
	// Type says which of URL and Hash is set.
	Type NodeType
	// Main marks the project's main document.
	Main bool
	// Author is the device (its transport.PeerID) that wrote a blob's `content`, as the webview read it from G's
	// history (BN-7): asked first for the bytes. Empty when unknown, and for a text or a folder.
	Author string
	// Lost holds the BLAKE3 hashes of this device's own values of a blob's `content` that lost to a concurrent
	// replacement and are still among the key's values (BN-5a), as the webview read them from G: a file holding one
	// of them is hers, held under the ED-14 banner. At most [MaxLost]; none for a text or a folder.
	Lost [][32]byte
}

// MaxLost bounds the lost values of one tree entry (BN-5a): a device has one losing value per concurrent write of
// its own; more is a forgery, refused whole by the decoder.
const MaxLost = 16

// ref is what identifies the content behind a file path, so that a renamed
// file is recognized: the document for a text, the hash for a blob.
func (e TreeEntry) ref() string {
	switch e.Type {
	case NodeText:
		return "text:" + e.URL
	case NodeBlob:
		return "blob:" + hex.EncodeToString(e.Hash[:])
	}
	return ""
}

// blobRef is the hash a tree ref names, if it is a blob's: the inverse of [TreeEntry.ref] on a blob.
func blobRef(ref string) (hash [32]byte, ok bool) {
	h, isBlob := strings.CutPrefix(ref, "blob:")
	if !isBlob {
		return hash, false
	}
	return hexHash32(h)
}

// Rejection says why an entry of a tree was not applied.
type Rejection struct {
	// Path is the path as given, which may be hostile: log it only quoted.
	Path string
	// Reason is the class of the refusal, the fact the webview acts on.
	Reason RejectReason
	// Err explains the refusal; it wraps [ErrInvalidName] for a bad name and
	// [ErrTreeConflict] for a collision.
	Err error
}

// RejectReason classes the refusal of a tree entry for the webview (ED1 round 4,
// rule B4: Go's results are facts). The values cross the bridge: they are
// stable.
type RejectReason uint8

// The reasons.
const (
	// RejectName is a path the tree's own rules refuse: a name that is not
	// portable, a tree too deep, a collision once case is ignored, a file where
	// a folder is needed ([checkTree]). Sending it again changes nothing.
	RejectName RejectReason = 1
	// RejectTaken is a path where a file or folder of the user is, which
	// Inkwell did not write.
	RejectTaken RejectReason = 2
	// RejectDisk is a failure of the disk for that entry.
	RejectDisk RejectReason = 3
	// RejectExcluded is a path (or its folded form) that this device's opt-out rules or IG-4's
	// built-ins cover and Go does not own (FD-6): nothing is written there, her file may be away.
	// The node is placed under another name; when every name is covered, it has no file here.
	RejectExcluded RejectReason = 4
)

// ErrTreeConflict is wrapped by the [Rejection] of an entry that collides with
// another: the same name once case and normalization are ignored, or a file
// where a folder is needed.
var ErrTreeConflict = errors.New("project: tree entries collide")

// ErrBlobMoved is returned by [Project.WriteBlob] when the tree no longer
// lists the blob at that path: the write is stale.
var ErrBlobMoved = errors.New("project: blob is not at that path of the tree")

// TreeResult is what [Project.ApplyTree] did.
type TreeResult struct {
	// Rejected lists the entries that were refused, in path order. A hostile
	// or colliding entry never stops the others.
	Rejected []Rejection
	// Blobs lists the accepted blob entries, in path order: the files whose
	// visible copy [Project.WriteBlob] writes once the blob is in the store.
	Blobs []TreeEntry
}

// checkTree validates entries and returns the accepted ones, ordered by path,
// and the refusals. A path is refused when a name is not portable (see
// [ValidatePath]), when the tree is deeper than [MaxDepth], when it collides
// with an earlier path once case and Unicode normalization are ignored (the
// path that sorts first wins), or when a file stands where a folder is needed.
func checkTree(entries []TreeEntry) (accepted []TreeEntry, rejected []Rejection) {
	sorted := slices.SortedFunc(slices.Values(entries), func(a, b TreeEntry) int { return cmp.Compare(a.Path, b.Path) })
	seats := map[string]seat{}
	for _, e := range sorted {
		if err := checkEntry(e); err != nil {
			rejected = append(rejected, Rejection{Path: e.Path, Reason: RejectName, Err: err})
			continue
		}
		if err := claim(seats, e); err != nil {
			rejected = append(rejected, Rejection{Path: e.Path, Reason: RejectName, Err: err})
			continue
		}
		accepted = append(accepted, e)
	}
	return accepted, rejected
}

// checkEntry validates one entry on its own.
func checkEntry(e TreeEntry) error {
	if err := ValidatePath(e.Path); err != nil {
		return err
	}
	if strings.Count(e.Path, "/")+1 > MaxDepth {
		return fmt.Errorf("%w: %d levels deep", ErrTreeConflict, strings.Count(e.Path, "/")+1)
	}
	switch e.Type {
	case NodeDir:
	case NodeText:
		if e.URL == "" {
			return errors.New("project: text entry without a document")
		}
	case NodeBlob:
		if e.Size < 0 {
			return errors.New("project: blob entry with a negative size")
		}
	default:
		return fmt.Errorf("project: entry of type %d", e.Type)
	}
	return nil
}

// seat is what the tree holds at one folded path.
type seat struct {
	spelled string // the path as the first entry that needed it wrote it
	typ     NodeType
}

// claim records e in seats, which maps each folded path the tree holds so far
// to what is there, or returns the conflict. The folders above a file count as
// held, spelled as the file spells them.
func claim(seats map[string]seat, e TreeEntry) error {
	parts := strings.Split(e.Path, "/")
	folded := make([]string, len(parts))
	for i, c := range parts {
		folded[i] = CollisionKey(c)
	}
	for i := range parts {
		key, spelled := strings.Join(folded[:i+1], "/"), strings.Join(parts[:i+1], "/")
		held, ok := seats[key]
		switch {
		case !ok:
		case held.spelled != spelled:
			return fmt.Errorf("%w: same name as another entry", ErrTreeConflict)
		case i < len(parts)-1 && held.typ != NodeDir:
			return fmt.Errorf("%w: a file stands where a folder is needed", ErrTreeConflict)
		case i == len(parts)-1 && (held.typ != NodeDir || e.Type != NodeDir):
			return fmt.Errorf("%w: same name as another entry", ErrTreeConflict)
		}
	}
	for i := range parts[:len(parts)-1] {
		key := strings.Join(folded[:i+1], "/")
		if _, ok := seats[key]; !ok {
			seats[key] = seat{spelled: strings.Join(parts[:i+1], "/"), typ: NodeDir}
		}
	}
	seats[strings.Join(folded, "/")] = seat{spelled: e.Path, typ: e.Type}
	return nil
}

// ApplyTree takes the project tree from the webview and projects it on disk.
// Every entry is validated first (see [checkTree]); the ones refused are
// reported and skipped. For the others:
//
//   - folders are created, with the folders above every file;
//   - a text file becomes owned by Inkwell, so that [Project.WriteProjection]
//     writes it, as main.typ always was;
//   - a blob is listed in the result: its visible copy is a plain file that
//     [Project.WriteBlob] writes once the blob is in the store;
//   - a file that moved in the tree (same document or same hash, new path) is
//     moved on disk, not written again, if Inkwell wrote it and it is
//     unchanged.
//
// A tree is a claim of a peer, so it never gets a path that exists on disk
// unless Inkwell wrote the file there: such an entry is refused with
// [ErrTreeConflict], as is one under a symbolic link. Files and folders of the
// user are never moved. A file that left the tree is not deleted, but its
// ownership is dropped if Inkwell never wrote it. It returns an error only for
// a failure of the disk, after doing as much as it could.
func (p *Project) ApplyTree(entries []TreeEntry) (TreeResult, error) {
	var res TreeResult
	if len(entries) > MaxNodes {
		return res, fmt.Errorf("project: tree of %d entries, over the limit of %d", len(entries), MaxNodes)
	}
	accepted, rejected := checkTree(entries)
	res.Rejected = rejected

	defer p.deliverChanged() // after p.mu is released: the sink may call back
	p.mu.Lock()
	defer p.mu.Unlock()
	before := p.snapshotOwned()
	next := map[string]string{} // owned file path -> ref
	for _, e := range accepted {
		if e.Type != NodeDir {
			next[e.Path] = e.ref()
		}
	}
	errs := p.moveRenamed(next)
	for _, e := range accepted {
		if err := p.apply(e); err != nil {
			reason := RejectDisk
			switch {
			case errors.Is(err, ErrOptedOut):
				reason = RejectExcluded // the person's rule covers the path: the node takes another name
			case errors.Is(err, ErrTreeConflict), errors.Is(err, ErrLink):
				reason = RejectTaken // a file, folder or link of the user's is in the way
			}
			res.Rejected = append(res.Rejected, Rejection{Path: e.Path, Reason: reason, Err: err})
			delete(next, e.Path)
			continue
		}
		if e.Type == NodeBlob {
			res.Blobs = append(res.Blobs, e)
		}
	}
	for rel, recorded := range p.m.Files { // what left the tree and was never written
		if _, listed := next[rel]; !listed && recorded == "" && rel != MainFile {
			delete(p.m.Files, rel)
			delete(p.claimed, rel)
			delete(p.bases, rel)
			delete(p.notified, rel)
			delete(p.onDisk, rel)
		}
	}
	p.m.Tree = next
	p.lost = make(map[string][][32]byte, len(res.Blobs))
	for _, e := range res.Blobs {
		if len(e.Lost) > 0 {
			p.lost[e.Path] = slices.Clone(e.Lost)
		}
	}
	errs = append(errs, p.syncOwned(before))
	select {
	case p.treeChanged <- struct{}{}: // the watcher has new files to look at
	default:
	}
	return res, errors.Join(errs...)
}

// apply makes the folder or the owned file of an accepted entry. The caller
// holds p.mu.
func (p *Project) apply(e TreeEntry) error {
	if e.Type == NodeDir {
		return p.mkdir(e.Path)
	}
	if _, owned := p.m.Files[e.Path]; !owned {
		if p.excluded(e.Path) { // her file may be away a moment: the rule holds with no file there
			return fmt.Errorf("%w: %q", ErrOptedOut, e.Path)
		}
		if _, err := p.lstatPath(e.Path); err == nil {
			return fmt.Errorf("%w: a file is there already, not written by Inkwell", ErrTreeConflict)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := p.mkdir(path.Dir(e.Path)); err != nil {
		return err
	}
	if _, owned := p.m.Files[e.Path]; !owned {
		p.m.Files[e.Path] = ""
	}
	return nil
}

// moveRenamed moves on disk the owned files that the new tree lists at another
// path: those whose content ref appears once in the old tree and once in the
// new one, at different paths, and that are safe to move: a regular file with
// one name, written by Inkwell and unchanged since (its hash is the recorded
// one) and not claimed by the user, going to a path that is free and not owned. Folders are never moved.
// The caller holds p.mu.
func (p *Project) moveRenamed(next map[string]string) []error {
	oldByRef, newByRef := map[string][]string{}, map[string][]string{}
	for pth, ref := range p.m.Tree {
		oldByRef[ref] = append(oldByRef[ref], pth)
	}
	for pth, ref := range next {
		newByRef[ref] = append(newByRef[ref], pth)
	}
	var errs []error
	for _, ref := range slices.Sorted(maps.Keys(oldByRef)) {
		from, to := oldByRef[ref], newByRef[ref]
		if len(from) != 1 || len(to) != 1 || from[0] == to[0] {
			continue
		}
		src, dst := from[0], to[0]
		if _, stillListed := next[src]; stillListed {
			continue
		}
		if _, taken := p.m.Files[dst]; taken || p.m.Files[src] == "" || p.excluded(dst) {
			continue // dst is owned or covered by an opt-out (apply refuses it), or Inkwell never wrote src
		}
		if p.claimed[src] || !p.unchanged(src) {
			continue // a claimed file is the user's: the tree's ref says nothing of its content
		}
		if _, inFlight := p.claims[src]; inFlight {
			continue // « Prendre la leur » waits until the claim settles (FD-7, SwapInFlight)
		}
		if _, err := p.lstatPath(dst); err == nil || !errors.Is(err, fs.ErrNotExist) {
			continue // something is there already, or the path is not safe: leave both
		}
		if err := p.mkdir(path.Dir(dst)); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := p.renameNoReplace(src, dst); err != nil {
			if !errors.Is(err, fs.ErrExist) {
				errs = append(errs, fmt.Errorf("project: move %q: %w", src, err))
			}
			continue
		}
		p.noteChanged(src, dst)
		p.m.Files[dst] = p.m.Files[src]
		p.claimed[dst] = p.claimed[src]
		if b, ok := p.bases[src]; ok { // the base follows the record (BN-11)
			p.bases[dst] = b
		}
		delete(p.m.Files, src)
		delete(p.claimed, src)
		delete(p.bases, src)
		delete(p.notified, src)
	}
	return errs
}

// unchanged reports whether rel is a regular file with one name whose content
// is what Inkwell last wrote there. The caller holds p.mu.
func (p *Project) unchanged(rel string) bool {
	recorded := p.m.Files[rel]
	if recorded == "" {
		return false
	}
	sum, exists, err := p.diskHash(rel)
	return err == nil && exists && sum == recorded
}

// ErrBlobMismatch is returned by [Project.WriteBlob] when the content it was
// given does not hash to the blob's hash.
var ErrBlobMismatch = errors.New("project: content does not match the blob hash")

// WriteBlob writes the visible copy of a blob: the file rel of the project
// folder, which the current tree must list as the blob with this hash. The
// copy is streamed from src through the projection write (spec §14 point 8) and
// checked against hash on the way, so a 100 MB file is never held in memory and a wrong
// content never appears in the folder. It is never linked to the blob store, so
// that an edit made outside Inkwell cannot damage the store.
//
// A file that is already there with this content is left alone. One that was
// changed outside Inkwell since the last write is not overwritten
// ([ErrExternalEdit]) until [Project.Acknowledge]. It returns [ErrBlobMoved] if
// the tree no longer lists the blob there, [ErrNotOwned] or an
// [ErrInvalidName] for a path that was never listed, [ErrBlobMismatch] for a
// wrong content, and [ErrLink] or [ErrHardLink] for a path that is not a plain
// file.
func (p *Project) WriteBlob(rel string, hash [32]byte, src io.Reader) error {
	return p.writeEntry(rel, func() (*projectionWrite, error) {
		recorded, err := p.owned(rel) // after the settlement, which may have recorded the last write's bytes
		if err != nil {
			return nil, err
		}
		if p.m.Tree[rel] != (TreeEntry{Type: NodeBlob, Hash: hash}).ref() {
			return nil, fmt.Errorf("%w: %q", ErrBlobMoved, rel)
		}
		var onDisk [32]byte
		b3Disk := blake3.New(32, nil)
		current, exists, err := p.hashDisk(rel, b3Disk)
		b3Disk.Sum(onDisk[:0])
		switch {
		case err != nil:
			return nil, err
		case exists && onDisk == hash:
			// The file is that version already: from here on it follows the tree, and the version is its base (BN-11).
			if current != recorded || p.claimed[rel] || p.bases[rel] != hash {
				delete(p.claimed, rel)
				p.bases[rel] = hash
				return nil, p.record(rel, current, nil)
			}
			return nil, nil
		case exists && p.ownLostLocked(rel, onDisk):
			// Her own version, which lost to a concurrent one (BN-5a): hers, whatever its record.
			return nil, fmt.Errorf("%w: %q", ErrExternalEdit, rel)
		case exists && (current != recorded || p.claimed[rel]):
			// Changed outside Inkwell, or brought in by the user and not the version
			// the tree lists: the user decides, a peer's file never replaces it.
			return nil, fmt.Errorf("%w: %q", ErrExternalEdit, rel)
		}
		b3 := blake3.New(32, nil)
		check := func(int64) error {
			var got [32]byte
			b3.Sum(got[:0])
			if got != hash {
				return ErrBlobMismatch
			}
			return nil
		}
		return &projectionWrite{src: io.TeeReader(src, b3), want: wantFile{absent: !exists, sum: current}, check: check, base: hex.EncodeToString(hash[:])}, nil
	})
}

// ClaimText takes the text file rel into the project, for a document of its own
// (ED1 rule ED-3, FM1a FD-4): the user changed it in Inkwell, or the pass found it, so its
// genesis is about to be published. sum is the SHA-256 of the text the genesis holds, as
// [Project.ReadProjectText] decoded it (UTF-8, LF), point the file's sync point, the genesis
// heads (required), and doc the documentId of the genesis, which the record keeps as claimedDoc
// until [Project.SettleClaim] (the claim is pending: an interrupted publication is resumed by it).
//
// The claim fails, and the file stays the user's, with [ErrExternalEdit] if the file no longer
// decodes to that text (it changed since it was read, and the webview reads it again as an outside
// edit); with [ErrOptedOut] if this device opted the path out; with [ErrRetired] if Go retired the
// path and its bytes are still the ones it kept; with [fs.ErrNotExist] if the file is missing; and
// with [ErrClaimInFlight] if another document's claim of the path is not settled. With free (a
// discovery) it also fails with [ErrOwned] for a path Go owns: every check is made under p.mu, the
// lock the projections record under, so a projected file read before its record is never published
// a second time, and the opt-out check and the claim are one operation. Unlike [Project.ClaimBlob],
// the file is not marked as the user's: from now on its content is the document's, which the tree
// names, so a tree may move it under the hash check (ED-14, « Prendre la leur »).
func (p *Project) ClaimText(rel string, sum [32]byte, point []byte, doc string, free bool) error {
	if err := checkClaimArgs(point, doc); err != nil {
		return err
	}
	if err := listedValid(rel); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.claimLocked(rel, sum, point, doc, free)
}

// checkClaimArgs checks the sync point and the document of a claim (ClaimText, AdoptInPlace).
func checkClaimArgs(point []byte, doc string) error {
	if len(point) == 0 {
		return fmt.Errorf("%w: empty", ErrSyncPoint)
	}
	if err := checkSyncPoint(point); err != nil {
		return err
	}
	if doc == "" || len(doc) > MaxClaimedDoc || !utf8.ValidString(doc) || strings.Contains(doc, blobIDSep) {
		return fmt.Errorf("%w: %d bytes", ErrClaimDoc, len(doc)) // `|` belongs to a blob claim's identity
	}
	return nil
}

// listedValid checks that rel is a valid path ([ErrNotOwned] otherwise) that the project lists
// ([fs.ErrNotExist] otherwise): the two refusals every writer of a user's file makes first.
func listedValid(rel string) error {
	if err := ValidatePath(rel); err != nil {
		return fmt.Errorf("%w: %w", ErrNotOwned, err)
	}
	if !listedPath(rel) {
		return fmt.Errorf("project: %s: %w", rel, fs.ErrNotExist)
	}
	return nil
}

// checkTextSum reads the text file rel and checks that its SHA-256 is sum, else [ErrExternalEdit]
// (ED-7: it changed since it was read). It returns the text read and the hex SHA-256 of the bytes
// it was decoded from, what a projection write may replace. The caller holds p.mu.
func (p *Project) checkTextSum(rel string, sum [32]byte) (Text, string, error) {
	t, raw, err := p.readTextRawLocked(rel)
	if err != nil {
		return Text{}, "", err
	}
	if sha256.Sum256([]byte(t.Body)) != sum {
		return Text{}, "", fmt.Errorf("%w: %q changed since it was read", ErrExternalEdit, rel)
	}
	return t, hashOf(raw), nil
}

// claimLocked is [Project.ClaimText] once its arguments are checked. The caller holds p.mu.
func (p *Project) claimLocked(rel string, sum [32]byte, point []byte, doc string, free bool) error {
	if p.excluded(rel) {
		return fmt.Errorf("%w: %q", ErrOptedOut, rel)
	}
	if _, owned := p.m.Files[rel]; owned && free {
		return fmt.Errorf("%w: %q", ErrOwned, rel)
	}
	if c, inFlight := p.claims[rel]; inFlight && c.doc != doc {
		return fmt.Errorf("%w: %q", ErrClaimInFlight, rel)
	}
	if exists, err := p.regular(rel); err != nil {
		return err
	} else if !exists {
		return fmt.Errorf("project: %s: %w", rel, fs.ErrNotExist)
	}
	statTime := p.now() // before the stat (see StatAt)
	before := p.statOf(rel)
	raw, err := readText(p.root, rel, store.MaxValue)
	if err != nil {
		return err
	}
	t, err := Decode(raw)
	if err != nil {
		return fmt.Errorf("project: %s: %w", rel, err)
	}
	if sha256.Sum256([]byte(t.Body)) != sum {
		return fmt.Errorf("%w: %q changed since it was read", ErrExternalEdit, rel)
	}
	// Inline rather than checkRetiredLocked: FM1a's mutant R1 targets this line.
	if kept, retired := p.retired[rel]; retired {
		if kept == hashOf(raw) {
			p.rememberRetired(rel, before, statTime)
			return fmt.Errorf("%w: %q", ErrRetired, rel)
		}
		p.unretireLocked(rel) // other bytes: a new file
	}
	if _, inFlight := p.claims[rel]; !inFlight {
		p.claims[rel] = claimRec{doc: doc}
	}
	return p.record(rel, hashOf(raw), point)
}

// AsideOutcome is what [Project.SetAside] did, the fact the webview acts on.
// The values cross the bridge: they are stable.
type AsideOutcome uint8

// maxAsideNames is the last n of [SuffixedName] that [Project.SetAside] tries.
const maxAsideNames = 99

// The outcomes.
const (
	// AsideChanged: the file changed since it was read; nothing moved.
	AsideChanged AsideOutcome = 0
	// AsideMoved: the file is at the aside name.
	AsideMoved AsideOutcome = 1
	// AsideTaken: none of the 99 names « stem (tag).ext », « stem (tag 2).ext » …
	// is free; nothing moved.
	AsideTaken AsideOutcome = 2
	// AsideNotHers: Go owns the file; nothing moved.
	AsideNotHers AsideOutcome = 3
)

// SetAside moves the user's text file rel to the first free of
// [SuffixedName](rel, tag, n), n = 1..99, that Go does not own (compared by
// [CollisionKey]) and that is a valid listed path, if rel still decodes to the text
// whose SHA-256 is sum (ED1 rule ED-14, « Prendre la leur » on a file of hers
// that no document holds). Go owns neither path, before or after: the file
// stays the user's, unshared, under its new name. On a path the tree lists as a
// blob, the file is her held file ([BlobHeld]), never decoded, sum is the SHA-256
// of its bytes [Project.BlobState] showed, and the path then passes to the node
// (G6, BN-5). It returns what it did and
// the name it used (the first candidate when none is free), the only facts the
// webview acts on; nothing changed unless the outcome is [AsideMoved]. It
// fails for an invalid or unlisted path or tag, an absent file, or a failure
// of the disk.
func (p *Project) SetAside(rel, tag string, sum [32]byte) (AsideOutcome, string, error) {
	first := SuffixedName(rel, tag, 1)
	if first == "" {
		return 0, "", fmt.Errorf("%w: no aside name for %d bytes", ErrNotOwned, len(rel))
	}
	for _, r := range []string{rel, first} {
		if err := listedValid(r); err != nil {
			return 0, "", err
		}
	}
	defer p.deliverChanged() // after p.mu is released: the sink may call back
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, isBlob := blobRef(p.m.Tree[rel]); isBlob {
		return p.setAsideBlobLocked(rel, tag, first, sum) // never decoded: a blob is not text (G6)
	}
	_, ownsRel := p.m.Files[rel]
	if ownsRel {
		return AsideNotHers, first, nil // Inkwell's file: the tree moves it, under the hash check
	}
	if exists, err := p.regular(rel); err != nil {
		return 0, first, err
	} else if !exists {
		return 0, first, fmt.Errorf("project: %s: %w", rel, fs.ErrNotExist)
	}
	raw, err := readText(p.root, rel, store.MaxValue)
	if err != nil {
		return 0, first, err
	}
	t, err := Decode(raw)
	if err != nil {
		return 0, first, fmt.Errorf("project: %s: %w", rel, err)
	}
	if got := sha256.Sum256([]byte(t.Body)); got != sum {
		return AsideChanged, first, nil // changed since it was read: it stays where it is
	}
	dst, moved, err := p.moveToFirstFreeAsideLocked(rel, asideNames(rel, tag))
	switch {
	case moved:
		return AsideMoved, dst, err // the file moved, whatever the rule's bookkeeping says
	case err != nil:
		return 0, dst, err
	}
	return AsideTaken, first, nil
}

// asideNames are SuffixedName(rel, tag, n) for n = 1 to [maxAsideNames], drawn lazily.
func asideNames(rel, tag string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for n := 1; n <= maxAsideNames; n++ {
			if !yield(SuffixedName(rel, tag, n)) {
				return
			}
		}
	}
}

// moveToFirstFreeAsideLocked moves the file src to the first of names that is a valid listed path,
// that Go does not own (compared by [CollisionKey]: Inkwell's file is never replaced, nor is its
// name taken) and that is free, opted out ([Project.moveAsideLocked]); an empty name is skipped, and
// so is a name whose folder is missing (deleted by her: taken, like a used name). It returns the
// name it stopped at and whether the file moved there; moved may come with an error of the rule's
// bookkeeping. The caller holds p.mu.
func (p *Project) moveToFirstFreeAsideLocked(src string, names iter.Seq[string]) (dst string, moved bool, err error) {
	gone := map[string]bool{} // folders found missing
	for dst := range names {
		if dst == "" || gone[path.Dir(dst)] || ValidatePath(dst) != nil || !listedPath(dst) || p.ownsCollisionKey(dst) {
			continue
		}
		moved, err := p.moveAsideLocked(src, dst)
		if errors.Is(err, fs.ErrNotExist) && !p.isFolder(path.Dir(dst)) {
			// moveAsideLocked gave the rule back; at worst a rule on a name that cannot exist stays.
			gone[path.Dir(dst)] = true
			continue
		}
		if moved || err != nil {
			return dst, moved, err
		}
	}
	return "", false, nil
}

// isFolder reports whether dir is a folder of the project, reached through no link.
func (p *Project) isFolder(dir string) bool {
	if dir == "." {
		return true
	}
	info, err := p.lstatPath(dir)
	return err == nil && info.IsDir()
}

// ownsCollisionKey reports whether Go owns a path [CollisionKey] makes the same as rel.
func (p *Project) ownsCollisionKey(rel string) bool {
	k := CollisionKey(rel)
	for f := range p.m.Files {
		if CollisionKey(f) == k {
			return true
		}
	}
	return false
}

// moveAsideLocked moves the file rel to dst, opted out (FD-7). The rule is stored before the move,
// so that the file never stands at its new name unprotected and a crash between the two steps
// shares nothing; a name that is taken gives the rule back (moved is false: the next name). Once
// moved, the rule moves with the file (IG-5): one on the original path no longer covers it, where
// the winning node is projected. The caller holds p.mu.
func (p *Project) moveAsideLocked(rel, dst string) (moved bool, err error) {
	line := ruleLine(dst, false)
	_, had := p.optout.lines[foldLine(line)]
	if err := p.addRuleLocked(line); err != nil {
		return false, err
	}
	err = p.renameNoReplace(rel, dst)
	if err != nil && !had {
		err = errors.Join(err, p.removeRuleLocked(line))
	}
	switch {
	case errors.Is(err, fs.ErrExist):
		return false, nil // taken, or something appeared there meanwhile
	case err != nil:
		return false, fmt.Errorf("project: move %q: %w", rel, err)
	}
	p.noteChanged(rel, dst)
	return true, p.removeRuleLocked(ruleLine(rel, false))
}

// BlobPaths returns the paths where the current tree lists the blob hash, in
// order.
func (p *Project) BlobPaths(hash [32]byte) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	ref := (TreeEntry{Type: NodeBlob, Hash: hash}).ref()
	var out []string
	for pth, r := range p.m.Tree {
		if r == ref {
			out = append(out, pth)
		}
	}
	slices.Sort(out)
	return out
}

// OpenFile opens the file rel of the project folder for reading, after
// checking the path with [ValidatePath]. The file must be a regular file with
// one name, reached through no symbolic link; the caller closes it. The stat is tagged with the time before it was taken (see [StatAt]). It is how
// a file added from outside is read to be stored as a blob.
func (p *Project) OpenFile(rel string) (*os.File, fs.FileInfo, error) {
	if err := ValidatePath(rel); err != nil {
		return nil, nil, err
	}
	if exists, err := p.regular(rel); err != nil {
		return nil, nil, err
	} else if !exists {
		return nil, nil, fmt.Errorf("project: %q: %w", rel, fs.ErrNotExist)
	}
	f, err := openFile(p.root, rel)
	if err != nil {
		return nil, nil, err
	}
	at := p.now() // before the stat: the racy margin is measured from it
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || hardLinks(info) > 1 { // swapped since the check
		_ = f.Close()
		return nil, nil, fmt.Errorf("%w: %q", ErrNotRegular, rel)
	}
	return f, StatAt(info, at), nil
}

// diskHash returns the hex SHA-256 of rel on disk without reading it into
// memory, whatever its size; exists is false (and the hash empty) when the file
// is absent. The path must be a regular file with one name, through no
// symbolic link. The caller holds p.mu.
func (p *Project) diskHash(rel string) (hash string, exists bool, err error) {
	return p.hashDisk(rel, nil)
}

// hashDisk is [Project.diskHash] that also streams the file into also, if not nil
// (a blob's BLAKE3), in the same pass.
func (p *Project) hashDisk(rel string, also io.Writer) (sum string, exists bool, err error) {
	info, err := p.regularInfo(rel)
	if info == nil || err != nil {
		return "", false, err
	}
	sha := sha256.New()
	w := io.Writer(sha)
	if also != nil {
		w = io.MultiWriter(sha, also)
	}
	same, err := hashRegular(p.root, rel, info, w)
	switch {
	case !same && errors.Is(err, fs.ErrNotExist):
		return "", false, nil
	case err != nil:
		return "", false, fmt.Errorf("project: read %s: %w", rel, err)
	case !same: // swapped since the check
		return "", false, fmt.Errorf("%w: %q", ErrNotRegular, rel)
	}
	return hex.EncodeToString(sha.Sum(nil)), true, nil
}
