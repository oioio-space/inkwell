package project

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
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
)

// ErrNotHeld is returned by [Project.ClaimBlobReplace] for a path whose file is not held: there is nothing of hers
// to keep.
var ErrNotHeld = errors.New("project: the file is not held")

// BlobState reports what the file at the blob path rel is, and the SHA-256 of its bytes (zero without a file): the
// sum « Prendre la leur » sends back to [Project.SetAside]. It is judged under p.mu from one read of the file,
// BLAKE3 against the node, SHA-256 against the record, as [Project.WriteBlob] judges it. A file whose stat has not
// changed since an earlier read, old enough to be trusted, is not read again (see [Project.blobSumLocked]).
func (p *Project) BlobState(rel string) (BlobState, [sha256.Size]byte, error) {
	if err := ValidatePath(rel); err != nil {
		return BlobNone, [sha256.Size]byte{}, fmt.Errorf("%w: %w", ErrNotOwned, err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.blobStateLocked(rel)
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
// bytes: onDisk (BLAKE3) against the node, current (hex SHA-256) against the record. The caller holds p.mu.
func (p *Project) judgeBlobLocked(rel string, node, onDisk [32]byte, current string) BlobState {
	if onDisk != node && (current != p.m.Files[rel] || p.claimed[rel]) {
		return BlobHeld
	}
	return BlobVisible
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

// ClaimBlobReplace is « Garder le mien » (BN-3, BN-5): her file rel holds the path of a blob node, and its bytes are
// to replace the node's `content`. It claims rel as [Project.ClaimBlob] does, under identity, the node's id with
// her `content` (`<node id>|<content>`), and marks the claim a replacement, saved with it, so that a restart
// resumes the change of `content` (FD-4). It is refused with [ErrNotHeld] unless rel is held ([BlobHeld]); a
// pending claim of the same identity is a resumption.
func (p *Project) ClaimBlobReplace(rel, sum, identity string, read fs.FileInfo) error {
	return p.claimBlob(rel, sum, identity, read, true)
}

// replaceStateLocked is the state of the file at the blob path rel that a replacement claim takes (BN-5), and the
// SHA-256 of its bytes. When the stat of the read is trusted, the bytes read are the file's: their SHA-256 is sum and
// their BLAKE3 the content of identity, judged with no read; otherwise the file is read ([Project.blobStateLocked]).
// The caller holds p.mu and has checked identity.
func (p *Project) replaceStateLocked(rel, sum, identity string, trusted bool) (BlobState, [sha256.Size]byte, error) {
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
// [AsideNotHers]. The caller holds p.mu.
func (p *Project) setAsideBlobLocked(rel, tag, first string, sum [sha256.Size]byte) (AsideOutcome, string, error) {
	switch st, shown, err := p.blobStateLocked(rel); {
	case err != nil:
		return 0, first, err
	case st == BlobAbsent:
		return 0, first, fmt.Errorf("project: %s: %w", rel, fs.ErrNotExist)
	case st != BlobHeld:
		return AsideNotHers, first, nil
	case shown != sum:
		return AsideChanged, first, nil // changed since it was shown: it stays where it is
	}
	dst, moved, err := p.moveToFirstFreeAsideLocked(rel, asideNames(rel, tag))
	switch {
	case moved:
		p.m.Files[rel] = ""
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
