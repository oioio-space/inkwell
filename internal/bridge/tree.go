package bridge

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"unicode/utf8"

	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/protocol"
)

// TooLargeError is returned by [Tree.PutBlob] for a file over the size
// limit of a blob. The store stream answers it with [StatusTooLarge].
type TooLargeError struct {
	// Limit is the largest size accepted, in bytes.
	Limit int64
}

func (e *TooLargeError) Error() string {
	return fmt.Sprintf("file over the limit of %d bytes", e.Limit)
}

// ErrProjectQuota is returned (wrapped) by [Tree.PutBlob] when storing the file would take the project
// over its size limit. The store stream answers it with [StatusRefused] and [RefusedQuota].
var ErrProjectQuota = errors.New("project over its size limit")

// Version, flags and sizes of the tree payload and of the payloads that go
// with it (referenced list, blob info).
const (
	// treeVersion is the first byte of those payloads.
	treeVersion    = 1
	flagTreeMain   = 1 << 0 // entry: the project's main document
	flagTreeAuthor = 1 << 1 // entry: a blob's writer follows its reference (BN-7)
	flagTreeLost   = 1 << 2 // entry: a blob's lost values follow its reference and writer (BN-5a)
	// treeHead is the fixed part of an entry: type, flags, size, path length.
	treeHead = 1 + 1 + 8 + 2
	// maxURL bounds the document URL of a text entry.
	maxURL = 255
)

// hashLen is the length of a blob hash in the tree and the referenced list.
const hashLen = HashSize

func refLen(e project.TreeEntry) int {
	switch e.Type {
	case project.NodeText:
		return len(e.URL)
	case project.NodeBlob:
		return hashLen
	}
	return 0
}

// checkTreeEntry checks what the wire format can carry; whether the path is a
// good one is [project.Project.ApplyTree]'s business.
func checkTreeEntry(e project.TreeEntry) error {
	switch {
	case e.Type > project.NodeBlob, e.Size < 0:
		return fmt.Errorf("%w: tree entry of type %d and size %d", ErrMalformed, e.Type, e.Size)
	case e.Path == "" || len(e.Path) > project.MaxPathLen || !utf8.ValidString(e.Path):
		return fmt.Errorf("%w: tree entry path of %d bytes", ErrMalformed, len(e.Path))
	case len(e.URL) > maxURL || !utf8.ValidString(e.URL) || (e.Type != project.NodeText && e.URL != ""):
		return fmt.Errorf("%w: tree entry URL of %d bytes", ErrMalformed, len(e.URL))
	case e.Type != project.NodeBlob && e.Hash != [hashLen]byte{}:
		return fmt.Errorf("%w: tree entry with a hash but no blob", ErrMalformed)
	case e.Author != "" && (e.Type != project.NodeBlob || !protocol.ValidPeerID(protocol.PeerID(e.Author))):
		return fmt.Errorf("%w: tree entry writer of %d bytes", ErrMalformed, len(e.Author))
	case len(e.Lost) > project.MaxLost || (len(e.Lost) > 0 && e.Type != project.NodeBlob):
		return fmt.Errorf("%w: %d lost values on a %v entry", ErrMalformed, len(e.Lost), e.Type)
	}
	return nil
}

// DecodeTree parses the data built by [EncodeTree]. It returns an error
// wrapping [ErrMalformed] on an unknown version, a list over [project.MaxNodes],
// or any inconsistency, a writer included (flags bit 1: after a blob's
// reference, a length-prefixed peer id that [protocol.ValidPeerID] accepts;
// BN-7), and lost values (flags bit 2: after the reference and the writer, a
// count u8 from 1 to [project.MaxLost], then that many 32-byte hashes; BN-5a). It checks the shape of the entries, not their names:
// a path that is not portable comes through, for [project.Project.ApplyTree] to
// refuse and report.
func DecodeTree(b []byte) ([]project.TreeEntry, error) {
	if len(b) < 5 || b[0] != treeVersion {
		return nil, fmt.Errorf("%w: tree header", ErrMalformed)
	}
	count := binary.BigEndian.Uint32(b[1:])
	if count > project.MaxNodes {
		return nil, fmt.Errorf("%w: %d tree entries", ErrMalformed, count)
	}
	b = b[5:]
	out := make([]project.TreeEntry, 0, min(int(count), len(b)/treeHead))
	for range count {
		if len(b) < treeHead {
			return nil, fmt.Errorf("%w: truncated tree entry", ErrMalformed)
		}
		e := project.TreeEntry{
			Type: project.NodeType(b[0]),
			Main: b[1]&flagTreeMain != 0,
		}
		size := binary.BigEndian.Uint64(b[2:])
		n := int(binary.BigEndian.Uint16(b[10:]))
		flags := b[1]
		b = b[treeHead:]
		if e.Type > project.NodeBlob || flags&^(flagTreeMain|flagTreeAuthor|flagTreeLost) != 0 || size > math.MaxInt64 ||
			(flags&(flagTreeAuthor|flagTreeLost) != 0 && e.Type != project.NodeBlob) || n == 0 || n > project.MaxPathLen || len(b) < n+1 || !utf8.Valid(b[:n]) {
			return nil, fmt.Errorf("%w: bad tree entry", ErrMalformed)
		}
		e.Size, e.Path = int64(size), string(b[:n]) // #nosec G115 -- checked.
		rlen := int(b[n])
		b = b[n+1:]
		if len(b) < rlen {
			return nil, fmt.Errorf("%w: truncated tree reference", ErrMalformed)
		}
		ref := b[:rlen]
		b = b[rlen:]
		switch {
		case e.Type == project.NodeText && rlen > 0 && utf8.Valid(ref):
			e.URL = string(ref)
		case e.Type == project.NodeBlob && rlen == hashLen:
			copy(e.Hash[:], ref)
		case e.Type == project.NodeDir && rlen == 0:
		default:
			return nil, fmt.Errorf("%w: tree reference of %d bytes for a %v", ErrMalformed, rlen, e.Type)
		}
		if flags&flagTreeAuthor != 0 {
			var err error
			if e.Author, b, err = decodeAuthor(b); err != nil {
				return nil, err
			}
		}
		if flags&flagTreeLost != 0 {
			var err error
			if e.Lost, b, err = decodeLost(b); err != nil {
				return nil, err
			}
		}
		out = append(out, e)
	}
	if len(b) != 0 {
		return nil, fmt.Errorf("%w: %d trailing bytes", ErrMalformed, len(b))
	}
	return out, nil
}

// decodeAuthor reads a writer from the front of b: a length (u8), then a peer id that
// [protocol.ValidPeerID] accepts.
func decodeAuthor(b []byte) (author string, rest []byte, err error) {
	if len(b) < 1 || len(b) < 1+int(b[0]) {
		return "", nil, fmt.Errorf("%w: tree entry writer", ErrMalformed)
	}
	end := 1 + int(b[0]) // an int: 1+b[0] in bytes wraps at 255
	id := protocol.PeerID(b[1:end])
	if !protocol.ValidPeerID(id) {
		return "", nil, fmt.Errorf("%w: tree entry writer of %d bytes", ErrMalformed, len(id))
	}
	return string(id), b[end:], nil
}

// decodeLost reads a blob entry's lost values from the front of b (BN-5a): a count u8 from 1 to [project.MaxLost],
// then that many 32-byte hashes.
func decodeLost(b []byte) (lost [][hashLen]byte, rest []byte, err error) {
	if len(b) < 1 || b[0] == 0 || int(b[0]) > project.MaxLost || len(b) < 1+int(b[0])*hashLen {
		return nil, nil, fmt.Errorf("%w: tree entry lost values", ErrMalformed)
	}
	lost = make([][hashLen]byte, b[0])
	for i := range lost {
		copy(lost[i][:], b[1+i*hashLen:])
	}
	return lost, b[1+len(lost)*hashLen:], nil
}

// EncodeTreeResult serializes the payload of an OpTree response:
//
//	version u8 | count u32 | count × (reason u8 | length u16 | path)
//
// one record per entry Go refused, with its [project.RejectReason]: the
// webview takes each as a fact (ED1 round 4) and never sends that entry again.
// A path longer than a u16 cannot be a refused entry's (tree paths are at most
// [project.MaxPathLen] bytes); it is cut, which the decoder never sees.
func EncodeTreeResult(rejected []project.Rejection) []byte {
	b := binary.BigEndian.AppendUint32([]byte{treeVersion}, uint32(min(len(rejected), math.MaxUint32))) // #nosec G115 -- clamped.
	for _, r := range rejected {
		pth := r.Path[:min(len(r.Path), math.MaxUint16)]
		b = append(b, byte(r.Reason))
		b = binary.BigEndian.AppendUint16(b, uint16(len(pth))) // #nosec G115 -- cut above.
		b = append(b, pth...)
	}
	return b
}

// DecodeReferenced parses the data built by [EncodeReferenced].
func DecodeReferenced(b []byte) ([][hashLen]byte, error) {
	if len(b) < 5 || b[0] != treeVersion {
		return nil, fmt.Errorf("%w: referenced header", ErrMalformed)
	}
	count := binary.BigEndian.Uint32(b[1:])
	if uint64(len(b)-5) != uint64(count)*hashLen { // #nosec G115 -- len(b) ≥ 5 was checked above.
		return nil, fmt.Errorf("%w: %d referenced hashes in %d bytes", ErrMalformed, count, len(b)-5)
	}
	out := make([][hashLen]byte, count)
	for i := range out {
		copy(out[i][:], b[5+i*hashLen:])
	}
	return out, nil
}

// EncodeBlobInfo serializes the payload of an OpPutBlob response:
//
//	version u8 | hash (32 bytes) | size u64
func EncodeBlobInfo(hash [hashLen]byte, size int64) []byte {
	b := append([]byte{treeVersion}, hash[:]...)
	return binary.BigEndian.AppendUint64(b, uint64(max(size, 0))) // #nosec G115 -- clamped ≥ 0.
}

// MaxBlobsHeld is the most hashes an OpBlobsHeld asks about: the versions the list of a blob node keeps (BN-12).
const MaxBlobsHeld = 256

// DecodeBlobsHeld parses the Data of an OpBlobsHeld (`count u16 | count × hash (32 bytes)`, built by the webview): the count must be 1 to [MaxBlobsHeld] and match the
// bytes that follow.
func DecodeBlobsHeld(b []byte) ([][hashLen]byte, error) {
	if len(b) < 2 {
		return nil, fmt.Errorf("%w: blobs held header", ErrMalformed)
	}
	count := int(binary.BigEndian.Uint16(b))
	if count == 0 || count > MaxBlobsHeld || len(b)-2 != count*hashLen {
		return nil, fmt.Errorf("%w: %d blobs held in %d bytes", ErrMalformed, count, len(b)-2)
	}
	out := make([][hashLen]byte, count)
	for i := range out {
		copy(out[i][:], b[2+i*hashLen:])
	}
	return out, nil
}

// blobsHeldBitmap is the payload of an OpBlobsHeld response: ceil(len(held) / 8) bytes, bit i (byte i >> 3, mask
// 1 << (i & 7)) set when held[i]; the spare bits are zero.
func blobsHeldBitmap(held []bool) []byte {
	b := make([]byte, (len(held)+7)/8)
	for i, h := range held {
		if h {
			b[i>>3] |= 1 << (i & 7)
		}
	}
	return b
}
