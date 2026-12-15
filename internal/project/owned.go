package project

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"unicode/utf8"

	"github.com/oioio-space/inkwell/internal/store"
)

// ownedDir is the folder of .inkwell/ that holds the record of every file
// Inkwell owns, in a store of its own. One record per file, each written
// atomically, so that writing a file costs one small write however large the
// project is; the project.json it replaced was rewritten whole every time.
const ownedDir = "owned"

// ownedPrefix is the first component of the key of every record.
const ownedPrefix = "f"

// ownedRec is the record of one owned file.
type ownedRec struct {
	// Path is the file, relative to the project folder.
	Path string `json:"path"`
	// Hash is the hex SHA-256 of what Inkwell last wrote or was told to take
	// as seen; empty if it wrote nothing yet.
	Hash string `json:"hash,omitempty"`
	// Base is the hex BLAKE3 `content` this device last wrote, adopted or published at a blob path (BN-11),
	// saved in the same write as Hash; empty when none was.
	Base string `json:"base,omitempty"`
	// Ref is what identifies the content the last tree gave the path (see
	// [TreeEntry]), to recognize a file that moved; empty if the tree no
	// longer lists it.
	Ref string `json:"ref,omitempty"`
	// Claimed is true when the user brought the file in ([Project.ClaimBlob]) and
	// no blob of the tree has been written there since: Inkwell does not
	// replace it with a version a peer announces.
	Claimed bool `json:"claimed,omitempty"`
	// ClaimedDoc is the documentId of the genesis a claim of the path published, while the claim is
	// in flight: pending until [Project.SettleClaim] clears it (FD-4). It is a field of its own,
	// never the sync point, which every projection rewrites; empty once the claim settled.
	ClaimedDoc string `json:"claimedDoc,omitempty"`
	// Replace marks a pending blob claim that replaces the `content` of the node its identity names
	// ([Project.ClaimBlobReplace], « Garder le mien »), so that a restart resumes the replacement (FD-4, BN-3).
	// Only meaningful with a blob claim's ClaimedDoc.
	Replace bool `json:"replace,omitempty"`
	// ReplaceBase is the hex BLAKE3 base a replacement published from the path replaces (BN-11, [PendingClaim.Base]):
	// the resumption writes `content` only while the node is still at it. Empty for « Garder le mien ».
	ReplaceBase string `json:"replaceBase,omitempty"`
	// NodeWritten is the write-ahead mark: the webview is about to write, or wrote, the node of the
	// claimed document into G ([Project.MarkNodeWritten]). Only meaningful with ClaimedDoc.
	NodeWritten bool `json:"nodeWritten,omitempty"`
	// Retired marks a path Go no longer owns and keeps the bytes of (FD-4): the file is hers, and
	// while it keeps the bytes Hash records, no claim takes it again. A retired record holds nothing
	// else.
	Retired bool `json:"retired,omitempty"`
	// Point is where the document and the file last agreed, as the webview
	// described it (see [Project.WriteProjectionAt]). It lives in the record
	// of the hash it goes with, so a crash cannot separate them.
	Point json.RawMessage `json:"point,omitzero"`
	// Swap is the write-ahead mark of a projection write in flight (spec §14 point 8): saved, and
	// synced, before the publication, cleared with the record of the new bytes. A record that
	// carries one is settled at open and before the next write of its path ([Project.settleSwapLocked]).
	Swap *swapMark `json:"swap,omitzero"`
	// Unowned marks a record that only holds the swap mark of a path Go does not own (a write back
	// of a file of hers, [Project.WriteBack]); it holds nothing else.
	Unowned bool `json:"unowned,omitempty"`
}

// swapMark names what a projection write has in flight: the two names it uses in .inkwell/swap/
// (the temporary holding the new bytes, and the name the displaced file takes in the fallback or
// on Windows), the hex SHA-256 of the new bytes, and their sync point.
type swapMark struct {
	// Base is the hex BLAKE3 `content` the write puts at a blob path (BN-11): the base the record takes with the new
	// bytes; empty for any other write.
	Base  string          `json:"base,omitempty"`
	Temp  string          `json:"temp"`
	Aside string          `json:"aside"`
	Next  string          `json:"next"`
	Point json.RawMessage `json:"point,omitzero"`
}

// swapNameLen is the length of a swap name: [rand.Text]'s 26 base32 characters.
const swapNameLen = 26

// validSwapName reports whether s is a name [rand.Text] gives: 26 characters of the base32
// alphabet (A to Z, 2 to 7), so that it never names a path.
func validSwapName(s string) bool {
	if len(s) != swapNameLen {
		return false
	}
	for _, c := range []byte(s) {
		if (c < 'A' || c > 'Z') && (c < '2' || c > '7') {
			return false
		}
	}
	return true
}

// valid reports whether m holds what Go writes: two distinct swap names, the hash of the new
// bytes, and a valid sync point if any.
func (m *swapMark) valid() bool {
	return validSwapName(m.Temp) && validSwapName(m.Aside) && m.Temp != m.Aside && validHash(m.Next) &&
		(m.Base == "" || validHash(m.Base)) && (len(m.Point) == 0 || checkSyncPoint(m.Point) == nil)
}

// MaxClaimedDoc is the longest identity of a claimed document, in bytes.
const MaxClaimedDoc = 128

// errOwnedRecord says a record does not hold a state Go writes.
var errOwnedRecord = errors.New("project: invalid owned record")

// decodeOwnedRec parses one record and refuses what Go never writes: a path [ValidatePath] refuses,
// a hash that is not hex SHA-256, a mark without a claim, a claimed document holding `|` that is not the identity of
// a blob claim (`<node id>|<content>`, BN-3), a retired record that holds more than its
// path, hash and swap mark, a swap mark Go never writes (names that are not two distinct swap
// names, a bad hash, a bad sync point), an unowned record that holds more than its path and mark,
// an oversized identity. A sync point that is not valid is dropped, the record kept. Every record it accepts encodes back to the
// bytes [encodeOwnedRec] gives.
func decodeOwnedRec(data []byte) (ownedRec, error) {
	var r ownedRec
	if err := json.Unmarshal(data, &r); err != nil {
		return ownedRec{}, fmt.Errorf("%w: %w", errOwnedRecord, err)
	}
	switch {
	case ValidatePath(r.Path) != nil:
		return ownedRec{}, fmt.Errorf("%w: path", errOwnedRecord)
	case r.Hash != "" && !validHash(r.Hash):
		return ownedRec{}, fmt.Errorf("%w: hash", errOwnedRecord)
	case r.Base != "" && !validHash(r.Base):
		return ownedRec{}, fmt.Errorf("%w: base", errOwnedRecord)
	case badClaim(r):
		return ownedRec{}, fmt.Errorf("%w: claim", errOwnedRecord)
	case r.Retired && (r.Hash == "" || r.Base != "" || r.Ref != "" || r.Claimed || r.ClaimedDoc != "" || len(r.Point) > 0 || r.Unowned):
		return ownedRec{}, fmt.Errorf("%w: retired", errOwnedRecord)
	case r.Swap != nil && !r.Swap.valid():
		return ownedRec{}, fmt.Errorf("%w: swap mark", errOwnedRecord)
	case r.Unowned && (r.Swap == nil || r.Hash != "" || r.Base != "" || r.Ref != "" || r.Claimed || r.ClaimedDoc != "" || len(r.Point) > 0):
		return ownedRec{}, fmt.Errorf("%w: unowned", errOwnedRecord)
	}
	if len(r.Point) > 0 && checkSyncPoint(r.Point) != nil {
		r.Point = nil // the record stays, without a point that cannot be trusted
	}
	return r, nil
}

// badClaim reports whether the claim of r is one Go never writes: an oversized or non-UTF-8 identity, a mark
// without a claim, an identity holding `|` that is not a blob claim's, a replacement that is not a blob claim.
func badClaim(r ownedRec) bool {
	return len(r.ClaimedDoc) > MaxClaimedDoc || !utf8.ValidString(r.ClaimedDoc) || (r.NodeWritten && r.ClaimedDoc == "") ||
		(strings.Contains(r.ClaimedDoc, blobIDSep) && !validBlobIdentity(r.ClaimedDoc)) ||
		(r.Replace && !validBlobIdentity(r.ClaimedDoc)) ||
		(r.ReplaceBase != "" && (!r.Replace || !validHash(r.ReplaceBase)))
}

// encodeOwnedRec is the bytes of a record.
func encodeOwnedRec(r ownedRec) ([]byte, error) {
	data, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("project: encode a record: %w", err)
	}
	return data, nil
}

// validHash reports whether h is a lower-case hex SHA-256.
func validHash(h string) bool {
	_, ok := hexHash32(h)
	return ok
}

// hexHash32 reads a 32-byte hash from its lower-case hex form, the only one Inkwell writes: ok is false for anything
// else, upper case included, and "" (none: a record or a swap mark without a base).
func hexHash32(s string) (h [32]byte, ok bool) {
	if len(s) != hex.EncodedLen(len(h)) || s != strings.ToLower(s) {
		return h, false
	}
	_, err := hex.Decode(h[:], []byte(s))
	return h, err == nil
}

// claimRec is a claim in flight (FD-4): the document it published, whether the node is marked, and whether it
// replaces the `content` of an existing blob node (BN-3, « Garder le mien »).
type claimRec struct {
	doc     string
	written bool
	replace bool
	// onlyIfBase and base: a replacement published from the path (BN-11) resumes only while the node is at base.
	onlyIfBase bool
	base       [32]byte
}

// MaxSyncPoint is the largest sync point, in bytes.
const MaxSyncPoint = 8 << 10

// checkSyncPoint accepts nil (no point) or JSON of at most [MaxSyncPoint] bytes.
func checkSyncPoint(point []byte) error {
	if point != nil && (len(point) > MaxSyncPoint || !json.Valid(point)) {
		return fmt.Errorf("%w: %d bytes", ErrSyncPoint, len(point))
	}
	return nil
}

// ownedKey returns the key of the record of rel: the path is hashed, as a path
// is not a valid key component.
func ownedKey(rel string) []string {
	sum := sha256.Sum256([]byte(rel))
	return []string{ownedPrefix, hex.EncodeToString(sum[:])}
}

// openOwned opens the store of the records under .inkwell/owned.
func (p *Project) openOwned() error {
	if err := p.inkwell.MkdirAll(ownedDir, 0o700); err != nil {
		return fmt.Errorf("project: create %s: %w", ownedDir, err)
	}
	root, err := p.inkwell.OpenRoot(ownedDir)
	if err != nil {
		return fmt.Errorf("project: open %s: %w", ownedDir, err)
	}
	kv, err := store.Open(root)
	if err != nil {
		_ = root.Close()
		return err
	}
	p.ownedRoot, p.records = root, kv
	return nil
}

// loadOwned reads every record into memory. A record that cannot be read is
// left out: its file is then not owned, which is the safe side; recordsSkipped
// says so, since its swap mark is lost with it.
func (p *Project) loadOwned() error {
	entries, err := p.records.LoadRange([]string{ownedPrefix})
	if err != nil && !errors.Is(err, store.ErrCorrupt) {
		return fmt.Errorf("project: read the owned files: %w", err)
	}
	p.recordsSkipped = err != nil
	for _, e := range entries {
		r, err := decodeOwnedRec(e.Data)
		if err != nil {
			p.recordsSkipped = true
			continue
		}
		if r.Swap != nil {
			p.swaps[r.Path] = *r.Swap // settled once every record is loaded
		}
		if r.Unowned {
			continue
		}
		if r.Retired {
			p.retired[r.Path] = r.Hash
			continue
		}
		p.m.Files[r.Path] = r.Hash
		if b, ok := hexHash32(r.Base); ok {
			p.bases[r.Path] = b
		}
		if r.ClaimedDoc != "" {
			c := claimRec{doc: r.ClaimedDoc, written: r.NodeWritten, replace: r.Replace}
			c.base, c.onlyIfBase = hexHash32(r.ReplaceBase)
			p.claims[r.Path] = c
		}
		if r.Ref != "" {
			p.m.Tree[r.Path] = r.Ref
		}
		if r.Claimed {
			p.claimed[r.Path] = true
		}
		if len(r.Point) > 0 && checkSyncPoint(r.Point) == nil {
			p.points[r.Path] = r.Point
		}
	}
	return nil
}

// saveOwned writes the record of rel from the state in memory. The caller holds
// p.mu or owns p exclusively.
func (p *Project) saveOwned(rel string) error {
	p.unretireLocked(rel) // Go owns the path again, however it came to: the record is the owned one's
	rec := ownedRec{Path: rel, Hash: p.m.Files[rel], Ref: p.m.Tree[rel], Claimed: p.claimed[rel], Point: p.points[rel]}
	if b, ok := p.bases[rel]; ok {
		rec.Base = hex.EncodeToString(b[:])
	}
	if c, ok := p.claims[rel]; ok {
		rec.ClaimedDoc, rec.NodeWritten = c.doc, c.written
		rec.Replace = c.replace
		if c.onlyIfBase {
			rec.ReplaceBase = hex.EncodeToString(c.base[:])
		}
	}
	rec.Swap = p.swapOf(rel)
	return p.saveRec(rec)
}

// saveRetired writes the record of a retired path. The caller holds p.mu.
func (p *Project) saveRetired(rel string) error {
	return p.saveRec(ownedRec{Path: rel, Hash: p.retired[rel], Retired: true, Swap: p.swapOf(rel)})
}

// swapOf is the swap mark of rel for its record, nil without one.
func (p *Project) swapOf(rel string) *swapMark {
	if m, ok := p.swaps[rel]; ok {
		return &m
	}
	return nil
}

func (p *Project) saveRec(rec ownedRec) error {
	data, err := encodeOwnedRec(rec)
	if err != nil {
		return err
	}
	if err := p.records.Save(ownedKey(rec.Path), data); err != nil {
		return fmt.Errorf("project: save a record: %w", err)
	}
	return nil
}

// forgetOwned deletes the record of rel.
func (p *Project) forgetOwned(rel string) error {
	delete(p.points, rel)
	delete(p.claims, rel)
	if _, retired := p.retired[rel]; retired {
		return nil // the record is the retired path's now
	}
	if err := p.records.Remove(ownedKey(rel)); err != nil && !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("project: remove a record: %w", err)
	}
	return nil
}

// ownedState is a copy of what the records say, to find what changed.
type ownedState struct {
	files, tree map[string]string
	claimed     map[string]bool
	bases       map[string][32]byte
}

func (p *Project) snapshotOwned() ownedState {
	return ownedState{files: maps.Clone(p.m.Files), tree: maps.Clone(p.m.Tree), claimed: maps.Clone(p.claimed), bases: maps.Clone(p.bases)}
}

// syncOwned writes the records that differ from the state before, and deletes
// those of the files that are no longer owned. The caller holds p.mu.
func (p *Project) syncOwned(before ownedState) error {
	var errs []error
	for rel, hash := range p.m.Files {
		old, was := before.files[rel]
		if was && old == hash && before.tree[rel] == p.m.Tree[rel] && before.claimed[rel] == p.claimed[rel] && before.bases[rel] == p.bases[rel] {
			continue
		}
		errs = append(errs, p.saveOwned(rel))
	}
	for rel := range before.files {
		if _, still := p.m.Files[rel]; !still {
			errs = append(errs, p.forgetOwned(rel))
		}
	}
	return errors.Join(errs...)
}

// migrateLegacy moves the owned files that project.json used to hold into
// their own records, and rewrites project.json without them.
func (p *Project) migrateLegacy(files, tree map[string]string) error {
	if len(files) == 0 && len(tree) == 0 {
		return nil
	}
	for rel, hash := range files {
		if ValidatePath(rel) != nil {
			continue
		}
		if _, known := p.m.Files[rel]; known {
			continue // a record is newer than the manifest
		}
		p.m.Files[rel] = hash
		if ref, ok := tree[rel]; ok {
			p.m.Tree[rel] = ref
		}
		if err := p.saveOwned(rel); err != nil {
			return err
		}
	}
	return p.saveLocked()
}
