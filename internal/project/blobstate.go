package project

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"time"

	"lukechampine.com/blake3"

	"github.com/oioio-space/inkwell/protocol/blob"
)

// BlobState is what the file at a blob path of the tree is, for the banner of a held file (BN-8, BN-10, ED-14).
// The values cross the bridge: they are stable.
type BlobState uint8

// The states.
const (
	// BlobNone: the tree lists no blob at the path (a text, a folder, or nothing).
	BlobNone BlobState = 0
	// BlobAbsent: no file at the path; the copy is due.
	BlobAbsent BlobState = 1
	// BlobVisible: the file is Inkwell's: the node's bytes, or an earlier copy Inkwell wrote, which the arrival
	// replaces.
	BlobVisible BlobState = 2
	// BlobHeld: her file holds the path (her claimed file, or a copy she edited outside Inkwell): the arrival never
	// writes over it, she decides (BN-5, BN-10).
	BlobHeld BlobState = 3
	// BlobUnsafe: the folder cannot take the write without risking her change (§14 point 8, ErrNoSafeReplace). The
	// project never answers it: only the arrival, which tried the write, knows it.
	BlobUnsafe BlobState = 4
	// BlobEdited: her file replaces a copy Inkwell wrote, changed outside Inkwell, while the node's `content` is still
	// the base of the path (BN-11): nothing else arrived since, so nothing is to be chosen. On a device that can
	// write it is published as a replacement; the arrival never writes over it.
	BlobEdited BlobState = 5
)

// String is the name of the state, for messages.
func (s BlobState) String() string {
	switch s {
	case BlobNone:
		return "none"
	case BlobAbsent:
		return "absent"
	case BlobVisible:
		return "visible"
	case BlobHeld:
		return "held"
	case BlobUnsafe:
		return "unsafe"
	case BlobEdited:
		return "edited"
	}
	return fmt.Sprintf("BlobState(%d)", uint8(s))
}

// ErrUndoRefused is returned by [Project.UndoAside] when the file is not her publication to undo: the path has no
// blob node, her bytes are not the sum shown, another version arrived since, she edited the file again, or the file
// is held or has a claim pending.
var ErrUndoRefused = errors.New("project: the file is not the version this device published")

// ErrNotHeld is returned by [Project.ClaimBlobReplace] for a path whose file is not held: there is nothing of hers
// to keep.
var ErrNotHeld = errors.New("project: the file is not held")

// BlobState reports what the file at the blob path rel is, and the SHA-256 of its bytes (zero without a file): the
// sum « Prendre la leur » sends back to [Project.SetAside]. For [BlobEdited] it also returns the base of the path
// (BN-11: the node's `content`, which this device last wrote, adopted or published there), and a zero base
// otherwise. It is judged under p.mu from one read of the file, BLAKE3 against the node, SHA-256 against the
// record, as [Project.WriteBlob] judges it. A file whose stat has not changed since an earlier read, old enough to
// be trusted, is not read again (see [Project.blobSumLocked]); a file that has to be read is read before p.mu is
// taken, when its stat can be trusted ([Project.warmBlobSum]).
func (p *Project) BlobState(rel string) (state BlobState, sum, base [sha256.Size]byte, err error) {
	if err := ValidatePath(rel); err != nil {
		return BlobNone, sum, base, fmt.Errorf("%w: %w", ErrNotOwned, err)
	}
	p.warmBlobSum(rel)
	p.mu.Lock()
	defer p.mu.Unlock()
	state, sum, err = p.blobStateLocked(rel)
	if state == BlobEdited {
		base = p.bases[rel]
	}
	return state, sum, base, err
}

// blobStateLocked is [Project.BlobState] under p.mu.
func (p *Project) blobStateLocked(rel string) (BlobState, [sha256.Size]byte, error) {
	var sum [sha256.Size]byte
	node, ok := blobRef(p.m.Tree[rel])
	if !ok {
		delete(p.blobSums, rel)
		return BlobNone, sum, nil
	}
	current, onDisk, exists, err := p.blobSumLocked(rel)
	switch {
	case err != nil:
		return BlobNone, sum, err
	case !exists:
		return BlobAbsent, sum, nil
	}
	if _, err := hex.Decode(sum[:], []byte(current)); err != nil {
		return BlobNone, sum, fmt.Errorf("project: hash of %s: %w", rel, err)
	}
	return p.judgeBlobLocked(rel, node, onDisk, current), sum, nil
}

// judgeBlobLocked is the state of the file at the blob path rel whose node's hash is node, from the hashes of its
// bytes: onDisk (BLAKE3) against the node, current (hex SHA-256) against the record. A file that differs from both
// is hers: [BlobEdited] while the node is still the base of the path and the file is not claimed (BN-11: she changed
// the copy outside, nothing else came), [BlobHeld] otherwise (BN-5: another version came, or her claimed file). A
// file holding one of this device's own losing values of the node's `content` (BN-5a, [TreeEntry.Lost]) is held
// whatever its record: her claim may have settled, and her version may have been the node's here for a moment. The
// caller holds p.mu.
func (p *Project) judgeBlobLocked(rel string, node, onDisk [32]byte, current string) BlobState {
	if onDisk != node && p.ownLostLocked(rel, onDisk) {
		return BlobHeld // her own version, which lost to a concurrent one (BN-5a), whatever its record
	}
	if onDisk != node && (current != p.m.Files[rel] || p.claimed[rel]) {
		if base, ok := p.bases[rel]; ok && base == node && !p.claimed[rel] {
			return BlobEdited
		}
		return BlobHeld
	}
	return BlobVisible
}

// ownLostLocked reports whether onDisk, the BLAKE3 of the file at the blob path rel, is one of this device's own
// losing values of the node's `content` that the last tree listed (BN-5a). The caller holds p.mu.
func (p *Project) ownLostLocked(rel string, onDisk [32]byte) bool {
	return slices.Contains(p.lost[rel], onDisk)
}

// blobSum is what [Project.blobSumLocked] read of the file at a blob path: its stat, the time just before that stat
// was taken, and the hashes of its bytes.
type blobSum struct {
	info fs.FileInfo
	at   time.Time
	sha  string   // hex SHA-256
	b3   [32]byte // BLAKE3
}

// blobSumLocked returns the hex SHA-256 and the BLAKE3 of the file at the blob path rel, read in one pass; exists is
// false when there is no file. The hashes of the last read stand for a new one while the file is the same file
// (device and inode) with the same size, modification time and change time, that stat old enough to be trusted
// ([readStatTrusted], git's racy rule, as [Project.ClaimBlob] trusts a read): a write in the same timestamp tick,
// or a platform with no change time, reads again. The caller holds p.mu.
func (p *Project) blobSumLocked(rel string) (sha string, b3 [32]byte, exists bool, err error) {
	statTime := p.now() // before the stat: the margin is measured from it
	before, err := p.regularInfo(rel)
	if c, ok := p.blobSums[rel]; ok && err == nil && os.SameFile(c.info, before) && readStatTrusted(before, c.info, c.at) {
		return c.sha, c.b3, true, nil
	}
	delete(p.blobSums, rel)
	if before == nil || err != nil {
		return "", b3, false, err
	}
	h := blake3.New(len(b3), nil)
	if sha, exists, err = p.hashDisk(rel, h); !exists || err != nil {
		return "", b3, exists, err
	}
	h.Sum(b3[:0])
	if after, _ := p.regularInfo(rel); os.SameFile(before, after) && readStatTrusted(after, before, statTime) {
		p.blobSums[rel] = blobSum{info: before, at: statTime, sha: sha, b3: b3}
	}
	return sha, b3, true, nil
}

// warmBlobSum reads the file at the blob path rel outside p.mu, so that [Project.blobSumLocked] finds its hashes
// instead of reading it under the lock (FM1b-4d): the read depends on no project state. It reads only when the
// cached hashes no longer stand for the file and its stat can be trusted (modified before the racy margin, with a
// change time); otherwise the locked path reads it, as before. An entry it stores is used only while the stat taken
// at use still matches it, and any write, rename or relink changes the change time: an entry from a read that raced
// a write is never used, never wrong. Errors publish nothing: the locked path reports them.
func (p *Project) warmBlobSum(rel string) {
	p.mu.Lock()
	_, isBlob := blobRef(p.m.Tree[rel])
	cached, hasCached := p.blobSums[rel]
	p.mu.Unlock()
	if !isBlob {
		return
	}
	c, ok := p.readBlobSum(rel, cached, hasCached)
	if !ok {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, isBlob := blobRef(p.m.Tree[rel]); isBlob {
		p.blobSums[rel] = c
	}
}

// readBlobSum hashes the file at rel in one pass, without p.mu, when cached (if hasCached) no longer stands for it
// and its stat can be trusted; ok is false when it read nothing, or not the file it stat'ed.
func (p *Project) readBlobSum(rel string, cached blobSum, hasCached bool) (c blobSum, ok bool) {
	statTime := p.now() // before the stat: the margin is measured from it
	before, err := p.regularInfo(rel)
	switch {
	case before == nil || err != nil:
		return c, false
	case hasCached && os.SameFile(cached.info, before) && readStatTrusted(before, cached.info, cached.at):
		return c, false // the cache stands: the locked path reads nothing
	case !readStatTrusted(before, before, statTime):
		return c, false // too recent, or no change time: the locked path reads once
	}
	sha, b3 := sha256.New(), blake3.New(len(c.b3), nil)
	if same, err := hashRegular(p.root, rel, before, io.MultiWriter(sha, b3)); !same || err != nil {
		return c, false
	}
	c = blobSum{info: before, at: statTime, sha: hex.EncodeToString(sha.Sum(nil))}
	b3.Sum(c.b3[:0])
	return c, true
}

// ClaimBlobReplace is « Garder le mien » (BN-3, BN-5): her file rel holds the path of a blob node, and its bytes are
// to replace the node's `content`. It claims rel as [Project.ClaimBlob] does, under identity, the node's id with
// her `content` (`<node id>|<content>`), and marks the claim a replacement, saved with it, so that a restart
// resumes the change of `content` (FD-4). It is refused with [ErrNotHeld] unless rel is held ([BlobHeld]) or edited
// ([BlobEdited], BN-11: the publication of her replacement); a pending claim of the same identity is a resumption.
func (p *Project) ClaimBlobReplace(rel, sum, identity string, read fs.FileInfo) error {
	return p.claimBlob(rel, sum, identity, read, true, nil)
}

// ClaimBlobPublish is the publication of her file rel replaced outside Inkwell (BN-11): [Project.ClaimBlobReplace],
// with the base the webview saw the node at (base, its `content` hash). The claim keeps that base, saved with it:
// its write of `content` is only over the base, also when a restart resumes it (LostRace). The webview says it, Go
// never infers it: a version that came between its look and this claim leaves her file held, never written over.
func (p *Project) ClaimBlobPublish(rel, sum, identity string, read fs.FileInfo, base [32]byte) error {
	return p.claimBlob(rel, sum, identity, read, true, &base)
}

// judgeReplaceLocked is the state of the file at the blob path rel that a replacement claim takes (BN-5: held; BN-11:
// edited, a publication from the path), and the SHA-256 of its bytes. When the stat of the read is trusted, the bytes
// read are the file's: their SHA-256 is sum and their BLAKE3 the content of identity, judged with no read; otherwise
// the file is read ([Project.blobStateLocked]). The caller holds p.mu and has checked identity.
func (p *Project) judgeReplaceLocked(rel, sum, identity string, trusted bool) (BlobState, [sha256.Size]byte, error) {
	var shown [sha256.Size]byte
	node, isBlob := blobRef(p.m.Tree[rel])
	_, content, _ := blob.SplitClaimIdentity(identity)
	if !trusted || !isBlob || len(sum) != hex.EncodedLen(len(shown)) {
		return p.blobStateLocked(rel)
	}
	if _, err := hex.Decode(shown[:], []byte(sum)); err != nil {
		return p.blobStateLocked(rel)
	}
	return p.judgeBlobLocked(rel, node, content.Hash, sum), shown, nil
}

// setAsideBlobLocked is [Project.SetAside] on the blob path rel, whose node's hash is node (G6, BN-5): her held
// file moves aside without being decoded if its SHA-256 is still sum, the bytes Go showed held; then the path is
// the node's: Go records nothing written there and drops the claimed mark, so the copy is due. A pending « Garder le
// mien » of the path (a replacement claim) is retired in the same saved record: her last choice is theirs, and no
// resumption may write her bytes into the node's `content`. The node's own bytes, or Inkwell's earlier copy, are
// [AsideNotHers]. Her file may be held or edited (BN-11); the base of the path goes with its record. The caller holds p.mu.
func (p *Project) setAsideBlobLocked(rel, tag, first string, sum [sha256.Size]byte) (AsideOutcome, string, error) {
	switch st, shown, err := p.blobStateLocked(rel); {
	case err != nil:
		return 0, first, err
	case st == BlobAbsent:
		return 0, first, fmt.Errorf("project: %s: %w", rel, fs.ErrNotExist)
	case st != BlobHeld && st != BlobEdited:
		return AsideNotHers, first, nil
	case shown != sum:
		return AsideChanged, first, nil // changed since it was shown: it stays where it is
	}
	return p.moveHersAsideLocked(rel, tag, first)
}

// moveHersAsideLocked moves her file at the blob path rel to the first free aside name, opted out, and passes the
// path to the node: the record, the base and the claimed mark go with it (first is the name reported when none is
// free). The caller holds p.mu and judged the file hers to move.
func (p *Project) moveHersAsideLocked(rel, tag, first string) (AsideOutcome, string, error) {
	dst, moved, err := p.moveToFirstFreeAsideLocked(rel, asideNames(rel, tag))
	switch {
	case moved:
		p.m.Files[rel] = ""
		delete(p.bases, rel)
		delete(p.claimed, rel)
		delete(p.points, rel)
		if p.claims[rel].replace {
			delete(p.claims, rel)
		}
		return AsideMoved, dst, errors.Join(err, p.saveOwned(rel))
	case err != nil:
		return 0, dst, err
	}
	return AsideTaken, first, nil
}

// UndoAside is « Annuler » after a replacement found on the disk was published (BN-11): her file at the blob path
// rel moves to the first free « … (tag) » name, under the same fingerprint control as [Project.SetAside], local and
// opted out, never published, and the path passes to the node (record, base and claimed mark cleared) so that the
// webview can republish the old base, which the arrival then writes at the free path. [Project.SetAside] refuses
// these bytes, which by now are the node's own.
//
// Go cannot tell a publication from a copy it wrote itself: after any write or adoption (BN-10) the base equals the
// node's `content` too. What makes the undo safe is the sum: the caller passes the SHA-256 it captured when it
// published her file, so any other version of the file fails the check. It succeeds only when the file holds exactly
// the bytes whose SHA-256 is sum, those bytes are the node's current `content` (the file is [BlobVisible]), that
// `content` is the base of the path, and no claim of the path is pending. A file still marked claimed is accepted
// (her publication settled and the tree gave her content, the arrival has not yet adopted the file). Anything
// else is refused with [ErrUndoRefused], nothing moved.
func (p *Project) UndoAside(rel, tag string, sum [sha256.Size]byte) (AsideOutcome, string, error) {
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
	node, isBlob := blobRef(p.m.Tree[rel])
	if !isBlob {
		return 0, first, fmt.Errorf("%w: %q has no blob node", ErrUndoRefused, rel)
	}
	st, shown, err := p.blobStateLocked(rel)
	_, pending := p.claims[rel]
	switch {
	case err != nil:
		return 0, first, err
	case st != BlobVisible || pending:
		return 0, first, fmt.Errorf("%w: %q is %s with a claim pending %t, not the node's copy", ErrUndoRefused, rel, st, pending)
	case sum != shown:
		return 0, first, fmt.Errorf("%w: %q changed since it was shown", ErrUndoRefused, rel)
	case p.bases[rel] != node:
		return 0, first, fmt.Errorf("%w: %q is not what this device published", ErrUndoRefused, rel)
	}
	return p.moveHersAsideLocked(rel, tag, first)
}
