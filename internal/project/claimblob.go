package project

import (
	"encoding/hex"
	"fmt"
	"io/fs"
	"time"

	"github.com/oioio-space/inkwell/protocol/blob"
)

// blobIDSep separates the node id from the content in the identity of a blob claim.
const blobIDSep = blob.ClaimIdentitySep

// validBlobIdentity reports whether id is the identity of a blob claim (spec §4.10.2, BN-3):
// `<32 lower-case hex digits>|<content>`, where content is a `content` of BN-1. The node id is the identity, and
// the content only checks the bytes; the whole is at most 121 bytes, within [MaxClaimedDoc].
func validBlobIdentity(id string) bool {
	_, _, ok := blob.SplitClaimIdentity(id)
	return ok
}

// ClaimBlob takes the binary file rel into the project, for the blob node G is about to name (FD-4, BN-3, BN-6):
// the pass found it, or the person added it. sum is the hex SHA-256 of the bytes the caller has just read and
// stored, read the stat the file had when it was opened to be read (nil if unknown), identity the claim's identity, `<node id>|<content>` (see [validBlobIdentity]), which the record keeps as
// claimedDoc until [Project.SettleClaim]: the claim is pending, and an interrupted publication is resumed by the
// node id.
//
// It is a free claim, every check made under p.mu so that the opt-out check and the claim are one operation. In
// this order it fails with [ErrOptedOut] if this device opted the path out; with [ErrClaimInFlight] if the claim of
// another identity is pending (the same identity is a resumption: Go owns the path since the first attempt, and
// that is not a refusal); with [ErrOwned] if Go owns the path; with [fs.ErrNotExist] if the file is missing; with
// [ErrExternalEdit] if its bytes are not sum (it changed since it was read); and with [ErrRetired] if Go retired
// the path and the bytes are still the ones it kept. Other bytes at a retired path are a new file.
//
// When the file's size, modification time and change time are still those of read, the change time is known on this
// platform and the modification time lies more than [racyMargin] behind the time read was taken (see [StatAt]; a stat with no time is never trusted), its bytes are taken to be the ones read
// and are not read again (a write in the same timestamp tick would leave the stat as it is, and a platform with no
// change time cannot see a restored modification time: both fail closed). Any other stat, or none, hashes the file
// under the lock.
//
// The file is marked hers (claimed): a version a peer announces never replaces it (BN-5). A publication from the path
// ([Project.ClaimBlobPublish], BN-11) is not: her edit of the copy stays judged against the base (see [Project.claimBlob]).
//
// [Project.ClaimBlobReplace] takes the same steps, with [ErrNotHeld] in place of [ErrOwned]: a replacement claims a
// path Go owns, but only while her file holds it ([BlobHeld]) or replaces its copy ([BlobEdited], BN-11: both are
// hers, see [Project.judgeReplaceLocked]), judged from the bytes read when read is trusted.
func (p *Project) ClaimBlob(rel, sum, identity string, read fs.FileInfo) error {
	return p.claimBlob(rel, sum, identity, read, false, nil)
}

// claimBlob is [Project.ClaimBlob], or with replace [Project.ClaimBlobReplace], and with a base too
// [Project.ClaimBlobPublish].
func (p *Project) claimBlob(rel, sum, identity string, read fs.FileInfo, replace bool, base *[32]byte) error {
	if !validBlobIdentity(identity) {
		return fmt.Errorf("%w: %d bytes", ErrClaimDoc, len(identity))
	}
	if err := listedValid(rel); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.excluded(rel) {
		return fmt.Errorf("%w: %q", ErrOptedOut, rel)
	}
	c, pending := p.claims[rel]
	if pending && c.doc != identity {
		return fmt.Errorf("%w: %q", ErrClaimInFlight, rel)
	}
	statTime := p.now() // before the stat: the margin is measured from the stat, not from this claim
	before := p.statOf(rel)
	trusted := readStatTrusted(before, read, statTimeOf(read))
	current, exists, err := sum, true, error(nil) // the bytes read, when the file is as it was then
	if replace && !pending {
		st, shown, err := p.judgeReplaceLocked(rel, sum, identity, trusted)
		if st == BlobEdited {
			st = BlobHeld // a replacement takes her file whether another version came (BN-5) or not (BN-11)
		}
		if err != nil {
			return err
		} else if st != BlobHeld {
			return fmt.Errorf("%w: %q", ErrNotHeld, rel)
		}
		current = hex.EncodeToString(shown[:]) // what the judge saw: the bytes read, or read again
	} else if _, owned := p.m.Files[rel]; owned && !pending {
		return fmt.Errorf("%w: %q", ErrOwned, rel)
	} else if !trusted {
		current, exists, err = p.diskHash(rel)
	}
	switch {
	case err != nil:
		return err
	case !exists:
		return fmt.Errorf("project: %s: %w", rel, fs.ErrNotExist)
	case current != sum:
		return fmt.Errorf("%w: %q changed while it was read", ErrExternalEdit, rel)
	}
	if err := p.checkRetiredLocked(rel, current, before, statTime); err != nil {
		return err
	}
	if !pending {
		rec := claimRec{doc: identity, replace: replace}
		if base != nil { // its write of `content` is only over the base, also when a restart resumes it (LostRace)
			rec.onlyIfBase, rec.base = true, *base
		}
		p.claims[rel] = rec
	}
	if c := p.claims[rel]; c.onlyIfBase {
		// A publication from the path (BN-11) is her edit of the copy of the base, not a file she keeps: no claimed mark
		// and the record stays the copy's, so her file is judged against the base as any edit is, edited while the node
		// is at the base, held at another version (KeepUnwrittenAsked), and never overwritten; once the node carries her
		// version, [Project.WriteBlob] records it.
		return p.saveOwned(rel)
	}
	p.claimed[rel] = true
	return p.record(rel, current, nil)
}

// StillAsRead reports whether the stat of rel still shows the file read describes, by the rule a claim trusts a
// reading without reading again ([readStatTrusted]).
func (p *Project) StillAsRead(rel string, read fs.FileInfo) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return readStatTrusted(p.statOf(rel), read, statTimeOf(read))
}

// readStatTrusted reports whether the stat before of a file, taken under the lock, shows the file as read (the stat
// read taken as it was opened) so that the bytes read need no second read: the same size, modification time and
// change time, the change time known, and the modification time strictly older than statTime, the time just before
// read was taken (see [StatAt]), minus [racyMargin]: git's rule, so a slow read cannot make a stat look old.
func readStatTrusted(before, read fs.FileInfo, statTime time.Time) bool {
	if !sameStat(before, read) {
		return false
	}
	if _, known := changeTime(read); !known {
		return false
	}
	return read.ModTime().Before(statTime.Add(-racyMargin))
}

// sameStat reports whether a and b are both known and have the same size, modification time and, where the
// platform tells it (see [changeTime]), change time.
func sameStat(a, b fs.FileInfo) bool {
	if a == nil || b == nil || a.Size() != b.Size() || !a.ModTime().Equal(b.ModTime()) {
		return false
	}
	return sameChange(a, b)
}

// checkRetiredLocked is the check of a claim of rel, whose bytes hash to current, against the paths Go retired
// (FD-4): [ErrRetired] if rel is retired and the bytes are still the ones Go kept, which it remembers for the
// stat before, taken at statTime (see [Project.rememberRetired]); other bytes are a new file, and rel is no longer retired. The
// caller holds p.mu.
func (p *Project) checkRetiredLocked(rel, current string, before fs.FileInfo, statTime time.Time) error {
	kept, retired := p.retired[rel]
	if !retired {
		return nil
	}
	if kept == current {
		p.rememberRetired(rel, before, statTime)
		return fmt.Errorf("%w: %q", ErrRetired, rel)
	}
	p.unretireLocked(rel) // other bytes: a new file
	return nil
}
