package project

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/oioio-space/inkwell/protocol/blob"
)

// The claim of a path is a sequence the webview runs and Go keeps the state of (FD-4, ED-3):
//
//	ClaimText (pending) → MarkNodeWritten (the node is about to go to G) → SettleClaim
//
// Go cannot see G, so the webview says where the sequence ended. Until it does, the claim is pending,
// in the record of the path with the claimed document's identity, and survives a restart: the next
// pass resumes it by that identity ([Project.PendingClaims]).

var (
	// ErrOwned is returned by a free claim of a path Go owns (FD-4).
	ErrOwned = errors.New("project: path already owned by Inkwell")
	// ErrRetired is returned by a claim of a path Go retired, while the file keeps the bytes Go
	// kept (FD-4): it was published once and removed, and is not published again by itself.
	ErrRetired = errors.New("project: path retired, its bytes unchanged")
	// ErrNoClaim is returned by [Project.MarkNodeWritten] and [Project.SettleClaim] when the path has
	// no pending claim of that document.
	ErrNoClaim = errors.New("project: no pending claim of that document")
	// ErrClaimDoc is returned by a claim whose document identity is empty or too long.
	ErrClaimDoc = errors.New("project: invalid claimed document")
	// ErrClaimInFlight is returned by a claim of a path whose claim of another document is pending.
	ErrClaimInFlight = errors.New("project: another claim of the path is pending")
)

// SettleOutcome says how a claim ended. The values cross the bridge: they are stable.
type SettleOutcome uint8

// The outcomes.
const (
	// SettleAttested: the node is in G and the document is attested (ED-3, step 3). The claim ends;
	// the path stays owned.
	SettleAttested SettleOutcome = 1
	// SettleReleased: this device wrote the node, and then saw it removed from G. Go releases the
	// path as a removal does: a file unchanged since Go recorded it is deleted, a changed one stays,
	// unowned, and is published as a new file.
	SettleReleased SettleOutcome = 2
	// SettleRetired: the claim ends with no node, and this device never wrote it (the write was
	// refused because G shows the node removed, a crash came after the mark, or G forgot a
	// removal). Go retires the path: it stops owning it and keeps the bytes it recorded, and
	// deletes nothing.
	SettleRetired SettleOutcome = 3
	// SettleTaken: another file's node took the claimed identity before this device wrote its own (FO-10). Go stops
	// owning the path and keeps no retired record, so the next pass shares the same bytes at the next rank; the file is
	// untouched. A replacement claim names a node that is there: it is refused with [ErrNoClaim].
	SettleTaken SettleOutcome = 4
)

// PendingClaim is a claim that no [Project.SettleClaim] has ended.
type PendingClaim struct {
	// Path is the claimed file.
	Path string
	// Doc is the documentId of the claimed genesis.
	Doc string
	// NodeWritten is the write-ahead mark ([Project.MarkNodeWritten]): the node may be in G.
	NodeWritten bool
	// Replace marks a blob claim that replaces the `content` of the node its identity names
	// ([Project.ClaimBlobReplace]): the resumption writes that `content`, never a new node.
	Replace bool
	// OnlyIfBase marks a replacement published from the path (BN-11: her file replaced its copy outside Inkwell while
	// the node was at its base): the resumption writes `content` only while the node's `content` is still Base, else
	// it settles the claim retired and her file stays held (LostRace across a restart). « Garder le mien » has none.
	OnlyIfBase bool
	// Base is the BLAKE3 `content` that publication replaces; zero without OnlyIfBase.
	Base [32]byte
}

// PendingClaims returns the claims in flight, by path: what a restart resumes, one claimed document
// at a time (FD-4).
func (p *Project) PendingClaims() []PendingClaim {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]PendingClaim, 0, len(p.claims))
	for rel, c := range p.claims {
		out = append(out, PendingClaim{
			Path: rel, Doc: c.doc, NodeWritten: c.written, Replace: c.replace,
			OnlyIfBase: c.onlyIfBase, Base: c.base,
		})
	}
	slices.SortFunc(out, func(a, b PendingClaim) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// MarkNodeWritten records, before the webview writes the node of doc into G, that it may be there
// (write-ahead, FD-4): a crash after the mark is a node possibly written, which the resumption never
// writes again. It returns [ErrNoClaim] unless rel has a pending claim of doc.
func (p *Project) MarkNodeWritten(rel, doc string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	c, ok := p.claims[rel]
	if !ok || c.doc != doc {
		return fmt.Errorf("%w: %q", ErrNoClaim, rel)
	}
	if c.written {
		return nil
	}
	marked := c
	marked.written = true
	p.claims[rel] = marked
	if err := p.saveOwned(rel); err != nil {
		p.claims[rel] = c
		return err
	}
	return nil
}

// SettleClaim ends the claim of rel on doc, as outcome says (FD-4). It returns [ErrNoClaim] unless
// rel has a pending claim of doc. A release of a claim whose node was never marked written
// ([Project.MarkNodeWritten]) is a retirement: the file may hold the only copy of the text. A
// replacement claim (« Garder le mien », BN-5) retired while the tree still gives rel its blob node
// ends alone: the path stays the node's and her file, kept with its record and claimed mark, holds
// it, so that the arrival never writes over it until she chooses again.
func (p *Project) SettleClaim(rel, doc string, outcome SettleOutcome) error {
	defer p.deliverChanged() // after p.mu is released: the sink may call back
	p.mu.Lock()
	defer p.mu.Unlock()
	c, ok := p.claims[rel]
	if !ok || c.doc != doc {
		return fmt.Errorf("%w: %q", ErrNoClaim, rel)
	}
	switch outcome {
	case SettleAttested:
		return p.attestClaimLocked(rel, c)
	case SettleReleased:
		if c.written {
			return p.releaseLocked(rel)
		}
		fallthrough // the node may never have been written: nothing else holds the text
	case SettleRetired:
		if _, isBlob := blobRef(p.m.Tree[rel]); c.replace && isBlob {
			return p.endClaimLocked(rel, c)
		}
		return p.retireLocked(rel)
	case SettleTaken:
		if c.replace {
			return fmt.Errorf("%w: %q is a replacement", ErrNoClaim, rel)
		}
		return p.dropFileLocked(rel, false)
	}
	return fmt.Errorf("project: settle outcome %d", outcome)
}

// attestClaimLocked ends the claim c of rel, attested. A blob claim's `content` becomes the base of the path in the
// same record write (BN-11: this device published it from the path, and only now is it in G), whatever the claim's
// kind, a found file or a replacement, unless the node's `content` moved to another version meanwhile (BN-5a: her
// version lost to a concurrent one; the base stays as it was and her file stays hers); a text claim has no base. The
// caller holds p.mu.
func (p *Project) attestClaimLocked(rel string, c claimRec) error {
	_, content, ok := blob.SplitClaimIdentity(c.doc)
	if !ok || p.contentMovedLocked(rel, content.Hash) {
		return p.endClaimLocked(rel, c)
	}
	prev, had := p.bases[rel]
	p.bases[rel] = content.Hash
	if err := p.endClaimLocked(rel, c); err != nil {
		if had {
			p.bases[rel] = prev
		} else {
			delete(p.bases, rel)
		}
		return err
	}
	return nil
}

// contentMovedLocked reports whether the tree gives the blob path rel a version other than mine, the `content` a claim
// published, and other than the base that version replaced (BN-5a): another version came concurrently. A tree that has
// not yet caught up with her write (the node still at its base) or that gives no blob there has not moved. The caller
// holds p.mu.
func (p *Project) contentMovedLocked(rel string, mine [32]byte) bool {
	node, isBlob := blobRef(p.m.Tree[rel])
	base, hasBase := p.bases[rel]
	return isBlob && node != mine && (!hasBase || node != base)
}

// endClaimLocked ends the pending claim c of rel and nothing else: Go keeps owning rel, its record unchanged. The
// caller holds p.mu.
func (p *Project) endClaimLocked(rel string, c claimRec) error {
	delete(p.claims, rel)
	if err := p.saveOwned(rel); err != nil {
		p.claims[rel] = c
		return err
	}
	return nil
}

// dropOwnedLocked forgets that Go owns rel, in memory only. The caller holds p.mu.
func (p *Project) dropOwnedLocked(rel string) {
	delete(p.m.Files, rel)
	delete(p.m.Tree, rel)
	delete(p.claimed, rel)
	delete(p.bases, rel)
	delete(p.points, rel)
	delete(p.claims, rel)
	delete(p.notified, rel)
	delete(p.onDisk, rel)
}

// releaseLocked releases rel as a removal does (FD-4, « Retrait »): a file unchanged since Go
// recorded it is deleted, one she changed since stays. Either way Go stops owning it. The caller
// holds p.mu.
func (p *Project) releaseLocked(rel string) error {
	recorded := p.m.Files[rel]
	current, exists, err := p.diskHash(rel)
	if err != nil {
		return err
	}
	return p.dropFileLocked(rel, exists && recorded != "" && current == recorded)
}

// dropFileLocked stops Go owning rel, deleting the file first when remove is true (FD-4: a removal
// of a file unchanged since it was recorded; FD-6: the copy a file adopted in place replaces). The
// caller holds p.mu.
func (p *Project) dropFileLocked(rel string, remove bool) error {
	if remove {
		if err := p.root.Remove(rel); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("project: remove %s: %w", rel, err)
		}
		p.noteChanged(rel)
	}
	p.dropOwnedLocked(rel)
	p.noteListing()
	return p.forgetOwned(rel)
}

// retireLocked retires rel (FD-4): Go stops owning it and keeps the bytes it recorded (the file's own
// when it recorded none; a file that is absent has none, and nothing is retired), so that no
// claim publishes the file again while it keeps them. Nothing is deleted. The caller holds p.mu.
func (p *Project) retireLocked(rel string) error {
	kept := p.m.Files[rel]
	if kept == "" { // no bytes recorded: the file's own are what the claim read
		current, exists, err := p.diskHash(rel)
		if err != nil {
			return err
		}
		if exists {
			kept = current
		}
	}
	p.dropOwnedLocked(rel)
	p.noteListing()
	if kept == "" { // no file, so no bytes that a claim could publish again: a record without a hash is invalid
		return p.forgetOwned(rel)
	}
	p.retired[rel] = kept
	delete(p.retiredStats, rel)
	return p.saveRetired(rel)
}

// noteListing wakes the watcher: Go stopped owning a file it leaves on disk, so the listing has
// something to say (FD-12). The caller may hold p.mu.
func (p *Project) noteListing() {
	select {
	case p.listingChanged <- struct{}{}:
	default:
	}
}

// WriteBack writes the text of a document back to the file rel, for a publication that was
// abandoned or refused, an opt-out or a set-aside (FD-4, « Retour au fichier »). readSum is the
// SHA-256 of the text the caller read from the file and merged text into (a zero sum when it read
// nothing, the file being absent): ED-7's hash check. If the file is no longer that text, nothing is
// written and [ErrExternalEdit] is returned, so the caller reads, merges and writes again; writing
// without the check would erase what she saved meanwhile. The file keeps its encoding, BOM and line
// ending. When Go owns the file, its recorded bytes and hash are refreshed in the same operation.
// Excluded paths are written too: the opt-out is what sends a document back.
func (p *Project) WriteBack(rel string, readSum [32]byte, text []byte) error {
	if err := listedValid(rel); err != nil {
		return err
	}
	if !utf8.Valid(text) {
		return fmt.Errorf("project: %s: %w", rel, ErrInvalidUTF8)
	}
	return p.writeEntry(rel, func() (*projectionWrite, error) {
		exists, err := p.regular(rel)
		if err != nil {
			return nil, err
		}
		format := Text{Encoding: EncodingUTF8, EOL: SystemEOL()}
		want := wantFile{absent: true}
		switch {
		case !exists && readSum != [32]byte{}:
			return nil, fmt.Errorf("project: %s: %w", rel, fs.ErrNotExist)
		case exists:
			t, sum, err := p.checkTextSum(rel, readSum)
			if err != nil {
				return nil, err
			}
			format, want = t, wantFile{sum: sum}
		}
		format.Body = string(text)
		// The record of a file Go owns takes the new bytes in the same operation (point nil).
		return &projectionWrite{src: bytes.NewReader(Encode(format)), want: want}, nil
	})
}
