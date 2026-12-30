package bridge

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/store"
)

// DecodeFileInfo parses the payload built by [EncodeFileInfo]. It returns an
// error wrapping [ErrMalformed] on an unknown version or any inconsistency.
func DecodeFileInfo(b []byte) (FileInfo, error) {
	if len(b) < 4 || b[0] != fileInfoVersion || b[1]&^(flagBOM|flagMixed|flagOwned) != 0 ||
		project.EOL(b[2]) > project.CR || len(b) != 4+int(b[3]) {
		return FileInfo{}, fmt.Errorf("%w: file info", ErrMalformed)
	}
	return FileInfo{
		Encoding: string(b[4:]), EOL: project.EOL(b[2]), BOM: b[1]&flagBOM != 0, Mixed: b[1]&flagMixed != 0,
		Owned: b[1]&flagOwned != 0,
	}, nil
}

// DecodeFileList parses the payload built by [EncodeFileList]. It returns an
// error wrapping [ErrMalformed] on an unknown version or any inconsistency.
func DecodeFileList(b []byte) ([]project.File, error) {
	if len(b) < 5 || b[0] != fileListVersion {
		return nil, fmt.Errorf("%w: file list header", ErrMalformed)
	}
	count := binary.BigEndian.Uint32(b[1:])
	b = b[5:]
	var out []project.File
	for range count {
		if len(b) < 11 {
			return nil, fmt.Errorf("%w: truncated file entry", ErrMalformed)
		}
		flags := b[0]
		size := binary.BigEndian.Uint64(b[1:])
		n := int(binary.BigEndian.Uint16(b[9:]))
		b = b[11:]
		if flags&^(flagMain|flagListOwned|flagListOptOut|flagListRetired|flagListLiftable) != 0 ||
			flags&(flagListOptOut|flagListLiftable) == flagListLiftable || size > math.MaxInt64 ||
			n == 0 || len(b) < n+2 || !utf8.Valid(b[:n]) {
			return nil, fmt.Errorf("%w: bad file entry", ErrMalformed)
		}
		rule := int(binary.BigEndian.Uint16(b[n:]))
		if rule > 0 && (rule >= n || b[rule] != '/') {
			return nil, fmt.Errorf("%w: bad file entry", ErrMalformed)
		}
		out = append(out, project.File{
			Path: string(b[:n]), Size: int64(size), Main: flags&flagMain != 0, // #nosec G115 -- checked.
			Owned: flags&flagListOwned != 0, OptOut: flags&flagListOptOut != 0, Retired: flags&flagListRetired != 0,
			Liftable: flags&flagListLiftable != 0, RuleFolder: string(b[:rule]),
		})
		b = b[n+2:]
	}
	if len(b) != 0 {
		return nil, fmt.Errorf("%w: %d trailing bytes", ErrMalformed, len(b))
	}
	return out, nil
}

// DecodeRange parses the payload built by [EncodeRange]. The returned data
// alias b. It returns an error wrapping [ErrMalformed] on any inconsistency.
func DecodeRange(b []byte) ([]store.Entry, error) {
	if len(b) < 4 {
		return nil, fmt.Errorf("%w: truncated range", ErrMalformed)
	}
	count := binary.BigEndian.Uint32(b)
	b = b[4:]
	var out []store.Entry
	for range count {
		key, rest, err := parseKey(b, store.MaxDepth)
		if err != nil || len(rest) < 4 {
			return nil, fmt.Errorf("%w: bad range entry", ErrMalformed)
		}
		n := binary.BigEndian.Uint32(rest)
		if uint64(n) > uint64(len(rest)-4) { // #nosec G115 -- len(rest) >= 4 is checked just above.
			return nil, fmt.Errorf("%w: truncated range entry", ErrMalformed)
		}
		out = append(out, store.Entry{Key: key, Data: rest[4 : 4+n]})
		b = rest[4+n:]
	}
	if len(b) != 0 {
		return nil, fmt.Errorf("%w: %d trailing bytes", ErrMalformed, len(b))
	}
	return out, nil
}

// DecodeKeys parses the payload of an OpLoadKeys response (the webview has its
// own decoder; this one serves tests).
func DecodeKeys(b []byte) ([][]string, error) {
	if len(b) < 4 {
		return nil, fmt.Errorf("%w: truncated keys", ErrMalformed)
	}
	count := binary.BigEndian.Uint32(b)
	b = b[4:]
	var out [][]string
	for range count {
		key, rest, err := parseKey(b, store.MaxDepth)
		if err != nil {
			return nil, fmt.Errorf("%w: bad key", ErrMalformed)
		}
		out = append(out, key)
		b = rest
	}
	if len(b) != 0 {
		return nil, fmt.Errorf("%w: %d trailing bytes", ErrMalformed, len(b))
	}
	return out, nil
}

// DecodeStoreResponse parses a frame from Go. The returned Payload aliases b.
// The webview has its own decoder; this one serves tests and Go clients.
func DecodeStoreResponse(b []byte) (StoreResponse, error) {
	if len(b) < respHeaderLen || len(b) > maxStoreWire {
		return StoreResponse{}, fmt.Errorf("%w: response of %d bytes", ErrMalformed, len(b))
	}
	r := StoreResponse{ID: binary.BigEndian.Uint32(b), Status: StoreStatus(b[4]), Payload: b[respHeaderLen:]}
	if r.Status > maxStatus {
		return StoreResponse{}, fmt.Errorf("%w: status %d", ErrMalformed, r.Status)
	}
	return r, nil
}

// EncodeStoreRequest serializes r. It returns an error wrapping
// [ErrMalformed] if r is not a valid request. The webview has its own
// encoder; this one serves tests and Go clients.
func EncodeStoreRequest(r StoreRequest) ([]byte, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	b := make([]byte, 0, storeHeaderLen+len(r.Data)+len(r.Key)*(1+store.MaxComponent))
	b = binary.BigEndian.AppendUint32(b, r.ID)
	b = append(b, byte(r.Op))
	b = appendKey(b, r.Key)
	return append(b, r.Data...), nil
}

// EncodeWriteAt builds the Data of an OpWriteProjectionAt request: the length
// of point as a u16, point, then text. It returns an error wrapping
// [ErrMalformed] if point does not fit a u16.
func EncodeWriteAt(point, text []byte) ([]byte, error) {
	if len(point) > math.MaxUint16 {
		return nil, fmt.Errorf("%w: sync point of %d bytes", ErrMalformed, len(point))
	}
	b := binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(point)+len(text)), uint16(len(point))) // #nosec G115 -- checked above.
	b = append(b, point...)
	return append(b, text...), nil
}

// EncodeClaimText builds the Data of an OpClaimText request (see [DecodeClaimText]). It returns an
// error wrapping [ErrMalformed] if the point or the document does not fit its field.
func EncodeClaimText(c ClaimRequest) ([]byte, error) {
	if len(c.Point) > math.MaxUint16 || len(c.Doc) > math.MaxUint8 {
		return nil, fmt.Errorf("%w: claim of %d and %d bytes", ErrMalformed, len(c.Point), len(c.Doc))
	}
	b := binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(c.Point)+sha256.Size+2+len(c.Doc)), uint16(len(c.Point))) // #nosec G115 -- checked above.
	b = append(b, c.Point...)
	b = append(b, c.Sum[:]...)
	var flags byte
	if c.Free {
		flags |= claimFlagFree
	}
	b = append(b, flags, byte(len(c.Doc))) // #nosec G115 -- checked above.
	return append(b, c.Doc...), nil
}

// EncodeAdoptInPlace builds the Data of an OpAdoptInPlace request (see [DecodeAdoptInPlace]).
func EncodeAdoptInPlace(a AdoptRequest) ([]byte, error) {
	if len(a.Point) > math.MaxUint16 || len(a.Doc) > math.MaxUint8 {
		return nil, fmt.Errorf("%w: adoption of %d and %d bytes", ErrMalformed, len(a.Point), len(a.Doc))
	}
	b := binary.BigEndian.AppendUint16(nil, uint16(len(a.Point))) // #nosec G115 -- checked above.
	b = append(b, a.Point...)
	b = append(b, a.Sum[:]...)
	b = append(b, a.AsideSum[:]...)
	b = append(b, byte(len(a.Doc))) // #nosec G115 -- checked above.
	b = append(b, a.Doc...)
	return append(b, a.Aside...), nil
}

// EncodeSetAside builds the Data of an OpSetAside request: the length of the tag as a u16, the
// tag, then the SHA-256 of the text.
func EncodeSetAside(tag string, sum [sha256.Size]byte) ([]byte, error) {
	if len(tag) > math.MaxUint16 {
		return nil, fmt.Errorf("%w: tag of %d bytes", ErrMalformed, len(tag))
	}
	b := binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(tag)+sha256.Size), uint16(len(tag))) // #nosec G115 -- checked above.
	b = append(b, tag...)
	return append(b, sum[:]...), nil
}

// EncodeSettleClaim builds the Data of an OpSettleClaim request.
func EncodeSettleClaim(outcome project.SettleOutcome, doc string) []byte {
	return append([]byte{byte(outcome)}, doc...)
}

// EncodeWriteBack builds the Data of an OpWriteBack request.
func EncodeWriteBack(readSum [sha256.Size]byte, text []byte) []byte {
	return append(readSum[:], text...)
}

// DecodePendingClaims parses the payload built by [EncodePendingClaims]. It returns an error
// wrapping [ErrMalformed] on any inconsistency.
func DecodePendingClaims(b []byte) ([]project.PendingClaim, error) {
	if len(b) < 4 {
		return nil, fmt.Errorf("%w: truncated pending claims", ErrMalformed)
	}
	count := binary.BigEndian.Uint32(b)
	b = b[4:]
	var out []project.PendingClaim
	for range count {
		if len(b) < 2 || len(b[2:]) < int(b[1])+2 || b[0]&^7 != 0 || b[1] == 0 {
			return nil, fmt.Errorf("%w: bad pending claim", ErrMalformed)
		}
		written, replace, ifBase, n := b[0]&1 != 0, b[0]&2 != 0, b[0]&4 != 0, int(b[1])
		doc := string(b[2 : 2+n])
		b = b[2+n:]
		pn := int(binary.BigEndian.Uint16(b))
		if pn == 0 || len(b) < 2+pn || !utf8.Valid(b[2:2+pn]) || !utf8.ValidString(doc) {
			return nil, fmt.Errorf("%w: bad pending claim", ErrMalformed)
		}
		c := project.PendingClaim{Path: string(b[2 : 2+pn]), Doc: doc, NodeWritten: written, Replace: replace}
		b = b[2+pn:]
		if ifBase {
			if len(b) < len(c.Base) {
				return nil, fmt.Errorf("%w: pending claim base", ErrMalformed)
			}
			c.OnlyIfBase, c.Base = true, [32]byte(b[:len(c.Base)])
			b = b[len(c.Base):]
		}
		out = append(out, c)
	}
	if len(b) != 0 {
		return nil, fmt.Errorf("%w: %d trailing bytes", ErrMalformed, len(b))
	}
	return out, nil
}

// DecodeBlobInfo parses the payload built by [EncodeBlobInfo].
func DecodeBlobInfo(b []byte) (hash [hashLen]byte, size int64, err error) {
	if len(b) != 1+hashLen+8 || b[0] != treeVersion {
		return hash, 0, fmt.Errorf("%w: blob info", ErrMalformed)
	}
	copy(hash[:], b[1:])
	n := binary.BigEndian.Uint64(b[1+hashLen:])
	if n > math.MaxInt64 {
		return hash, 0, fmt.Errorf("%w: blob size", ErrMalformed)
	}
	return hash, int64(n), nil // #nosec G115 -- checked.
}

// EncodeReferenced serializes hashes as the data of an OpReferenced request:
//
//	version u8 | count u32 | count × hash (32 bytes)
//
// The hashes are those the project index refers to, with the trash and the
// packages: what Go may serve to the members and must keep. It returns an
// error wrapping [ErrMalformed] if the list would not fit a frame.
func EncodeReferenced(hashes [][hashLen]byte) ([]byte, error) {
	if 5+len(hashes)*hashLen > store.MaxValue {
		return nil, fmt.Errorf("%w: %d referenced hashes", ErrMalformed, len(hashes))
	}
	b := make([]byte, 0, 5+len(hashes)*hashLen)
	b = append(b, treeVersion)
	b = binary.BigEndian.AppendUint32(b, uint32(len(hashes))) // #nosec G115 -- bounded by the size check.
	for _, h := range hashes {
		b = append(b, h[:]...)
	}
	return b, nil
}

// EncodeTree serializes entries as the data of an OpTree request:
//
//	version u8 | count u32 | count × (type u8 | flags u8 | size u64 | len u16 | path | rlen u8 | ref [| alen u8 | author]
//	  [| nlost u8 | nlost × hash])
//
// type is 0 for a folder, 1 for a text file and 2 for a blob; flags bit 0 is
// Main, bit 1 a blob's Author, which then follows the ref, bit 2 a blob's Lost values (BN-5a), which follow the ref
// and the writer; ref is the document URL of a text file, the 32 bytes
// of the hash of a blob, and empty for a folder. It returns an error wrapping [ErrMalformed] if
// an entry cannot be encoded or the result would not fit a frame. The webview
// has its own encoder; this one serves tests and Go clients.
func EncodeTree(entries []project.TreeEntry) ([]byte, error) {
	size := 1 + 4
	for _, e := range entries {
		if err := checkTreeEntry(e); err != nil {
			return nil, err
		}
		size += treeHead + len(e.Path) + 1 + refLen(e)
		if e.Author != "" {
			size += 1 + len(e.Author)
		}
		if len(e.Lost) > 0 {
			size += 1 + len(e.Lost)*hashLen
		}
	}
	if size > store.MaxValue {
		return nil, fmt.Errorf("%w: tree of %d bytes", ErrMalformed, size)
	}
	b := make([]byte, 0, size)
	b = append(b, treeVersion)
	b = binary.BigEndian.AppendUint32(b, uint32(len(entries))) // #nosec G115 -- bounded by the size check.
	for _, e := range entries {
		var flags byte
		if e.Main {
			flags |= flagTreeMain
		}
		if e.Author != "" {
			flags |= flagTreeAuthor
		}
		if len(e.Lost) > 0 {
			flags |= flagTreeLost
		}
		b = append(b, byte(e.Type), flags)
		b = binary.BigEndian.AppendUint64(b, uint64(e.Size))      // #nosec G115 -- checked ≥ 0.
		b = binary.BigEndian.AppendUint16(b, uint16(len(e.Path))) // #nosec G115 -- checked ≤ MaxPathLen.
		b = append(b, e.Path...)
		b = append(b, byte(refLen(e))) // #nosec G115 -- checked ≤ 255.
		switch e.Type {
		case project.NodeText:
			b = append(b, e.URL...)
		case project.NodeBlob:
			b = append(b, e.Hash[:]...)
		}
		if e.Author != "" {
			b = append(b, byte(len(e.Author))) // #nosec G115 -- checked ≤ 64.
			b = append(b, e.Author...)
		}
		if len(e.Lost) > 0 {
			b = append(b, byte(len(e.Lost))) // #nosec G115 -- checked ≤ MaxLost.
			for _, h := range e.Lost {
				b = append(b, h[:]...)
			}
		}
	}
	return b, nil
}

// EncodePutBlob builds the Data of an OpPutBlob request that replaces the `content` of the node node: the
// replacement flag, then its id. It returns an error wrapping [ErrMalformed] for an id [DecodePutBlob] refuses.
func EncodePutBlob(node string) ([]byte, error) {
	b := append([]byte{putBlobReplace}, node...)
	if got, _, err := DecodePutBlob(b); err != nil || got != node {
		return nil, fmt.Errorf("%w: put blob node id %q", ErrMalformed, node)
	}
	return b, nil
}

// EncodePutBlobBase builds the Data of an OpPutBlob request that publishes her file as the `content` of the node
// node only over base (BN-11): the replacement and base flags, its id, then the base.
func EncodePutBlobBase(node string, base [HashSize]byte) []byte {
	return slices.Concat([]byte{putBlobReplace | putBlobIfBase}, []byte(node), base[:])
}

// DecodeBlobState parses the payload built by [EncodeBlobState]: a known state, 32 bytes, and for an edited file 32
// more.
func DecodeBlobState(b []byte) (state project.BlobState, sum, base [sha256.Size]byte, err error) {
	want := 1 + sha256.Size
	if len(b) > 0 && b[0] == byte(project.BlobEdited) {
		want += sha256.Size
	}
	if len(b) != want || b[0] > byte(project.BlobEdited) {
		return 0, sum, base, fmt.Errorf("%w: blob state of %d bytes", ErrMalformed, len(b))
	}
	copy(sum[:], b[1:])
	copy(base[:], b[1+sha256.Size:])
	return project.BlobState(b[0]), sum, base, nil
}

// LinkEntryOf and LinkEntries expose the conversion of the Links notification.
var (
	LinkEntryOf = linkEntry
	LinkEntries = linkEntries
)

// SetLinksPeriod sets the period of the Links notifications, 0 turning them
// off, attach included, for tests that are not about Links. Call it before
// [Router.Serve].
func (r *Router) SetLinksPeriod(d time.Duration) { r.linksPeriod = d }

// EncodeSetOptOut is the Data of an OpSetOptOut request (the webview encodes it; tests round-trip the vectors).
func EncodeSetOptOut(a OptOutAction) []byte {
	var b byte
	if a.Set {
		b |= optOutSet
	}
	if a.Folder {
		b |= optOutFolder
	}
	return []byte{b}
}

// EncodeBlobsHeld serializes, for tests (the webview builds this request), the Data of an OpBlobsHeld:
//
//	count u16 | count × hash (32 bytes)
//
// with 1 <= count <= [MaxBlobsHeld]; anything else is [ErrMalformed].
func EncodeBlobsHeld(hashes [][hashLen]byte) ([]byte, error) {
	if len(hashes) == 0 || len(hashes) > MaxBlobsHeld {
		return nil, fmt.Errorf("%w: %d hashes, want 1 to %d", ErrMalformed, len(hashes), MaxBlobsHeld)
	}
	b := binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(hashes)*hashLen), uint16(len(hashes))) // #nosec G115 -- bounded above.
	for _, h := range hashes {
		b = append(b, h[:]...)
	}
	return b, nil
}
