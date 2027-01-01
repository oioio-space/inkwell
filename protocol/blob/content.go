// SPDX-License-Identifier: MPL-2.0

package blob

import (
	"encoding/binary"
	"encoding/hex"
	"strconv"
	"strings"

	"lukechampine.com/blake3"
)

// MaxContentSize is the largest size a `content` may name: 2^53 - 1, the largest integer of the profile (spec
// §4.10.2, BN-1), which a TypeScript reader holds exactly.
const MaxContentSize = 1<<53 - 1

// maxSizeDigits is the length of the decimal text of [MaxContentSize] rounded up: a longer size is never valid.
const maxSizeDigits = 16

// The versioned domains of a blob node's identifier (BN-2, FO-1): rank 1 keeps the first, byte for byte; a higher
// rank writes its number before the path.
const (
	nodeIDPrefix       = "inkwell/blob-node/v1"
	nodeIDRankedPrefix = "inkwell/blob-node/v2"
)

// Reasons of the vectors `blobnode.json` (spec §4.10.2, BN-1, BN-2, BN-4, BN-9), as [ContentError.Reason] carries
// them.
const (
	ReasonContentPrefix = "#blob-content-prefix"
	ReasonContentHash   = "#blob-content-hash"
	ReasonContentSize   = "#blob-content-size"
	ReasonContentForm   = "#blob-content-form"
	ReasonContentType   = "#blob-content-type"
	ReasonForgedSize    = "#blob-content-forged-size"
	ReasonNodeIDSize    = "#blob-node-id-size"
	ReasonNodeIDPath    = "#blob-node-id-path"
	ReasonNodeIDRank    = "#blob-node-id-rank"
)

// ContentError is the refusal of a malformed `content` or of the inputs of a node identifier. Its Reason is the
// registered reason of the vectors.
type ContentError struct {
	// Reason is the reason the vectors register, such as "#blob-content-size".
	Reason string
}

// Error implements error.
func (e *ContentError) Error() string { return "blob: content: " + e.Reason }

// The refusals of [ParseContent] and [NodeID], one per reason; compare with errors.Is.
var (
	ErrContentPrefix = &ContentError{ReasonContentPrefix}
	ErrContentHash   = &ContentError{ReasonContentHash}
	ErrContentSize   = &ContentError{ReasonContentSize}
	ErrContentForm   = &ContentError{ReasonContentForm}
	ErrNodeIDSize    = &ContentError{ReasonNodeIDSize}
	ErrNodeIDPath    = &ContentError{ReasonNodeIDPath}
	ErrNodeIDRank    = &ContentError{ReasonNodeIDRank}
)

// Content is the decoded `content` of a blob node of G: the BLAKE3-256 hash of the whole file and its length in
// bytes (BN-1).
type Content struct {
	// Hash is the BLAKE3-256 hash of the file.
	Hash Hash
	// Size is the length of the file in bytes, 0 to [MaxContentSize].
	Size int64
}

// ParseContent decodes `blake3:<64 lower-case hex digits>:<decimal size>` by the grammar of BN-1 alone, byte for
// byte: no regular expression, no normalisation. A refusal is a [*ContentError] carrying its vector reason.
func ParseContent(s string) (Content, error) {
	rest, ok := strings.CutPrefix(s, HashPrefix)
	if !ok {
		return Content{}, ErrContentPrefix
	}
	digits, size, ok := strings.Cut(rest, ":")
	if !ok || strings.Contains(size, ":") {
		return Content{}, ErrContentForm
	}
	var c Content
	if len(digits) != 2*HashSize || digits != strings.ToLower(digits) {
		return Content{}, ErrContentHash
	}
	if _, err := hex.Decode(c.Hash[:], []byte(digits)); err != nil {
		return Content{}, ErrContentHash
	}
	n, ok := parseSize(size)
	if !ok {
		return Content{}, ErrContentSize
	}
	c.Size = n
	return c, nil
}

// String returns the canonical text of c; ParseContent(c.String()) gives c back for every c within range.
func (c Content) String() string {
	return c.Hash.String() + ":" + strconv.FormatInt(c.Size, 10)
}

// SizeFault reports a size that the bytes cannot have, decidable without them (BN-9, offline): the empty file is
// the only one of size 0, and its hash the only one with size 0. A well-formed but false size is a fault of the
// node, never a refusal to decode.
func (c Content) SizeFault() bool {
	return (c.Hash == emptyHash) != (c.Size == 0)
}

// emptyHash is the hash of the empty file.
var emptyHash = HashOf(nil)

// NodeID returns the identifier of the blob node of the file at path with content c in the project (BN-2):
// BLAKE3("inkwell/blob-node/v1" ‖ project ‖ hash ‖ size u64 big-endian ‖ path)[:16], in lower-case hexadecimal.
// The path is taken as UTF-8 bytes, unnormalised. A size outside 0 to [MaxContentSize] or an empty path has no
// identifier.
func NodeID(project [32]byte, c Content, path string) (string, error) {
	return NodeIDAt(project, c, path, 1)
}

// NodeIDAt is [NodeID] at the rank of a file (FO-1): rank 1 is NodeID's identifier, a higher one is
// BLAKE3("inkwell/blob-node/v2" ‖ project ‖ hash ‖ size ‖ rank u32 big-endian ‖ path)[:16]. Rank 0 has none.
func NodeIDAt(project [32]byte, c Content, path string, rank uint32) (string, error) {
	if rank == 0 {
		return "", ErrNodeIDRank
	}
	if c.Size < 0 || c.Size > MaxContentSize {
		return "", ErrNodeIDSize
	}
	if path == "" {
		return "", ErrNodeIDPath
	}
	prefix := nodeIDPrefix
	if rank > 1 {
		prefix = nodeIDRankedPrefix
	}
	h := blake3.New(NodeIDSize, nil)
	_, _ = h.Write([]byte(prefix))
	_, _ = h.Write(project[:])
	_, _ = h.Write(c.Hash[:])
	_, _ = h.Write(binary.BigEndian.AppendUint64(nil, uint64(c.Size)))
	if rank > 1 {
		_, _ = h.Write(binary.BigEndian.AppendUint32(nil, rank))
	}
	_, _ = h.Write([]byte(path))
	return hex.EncodeToString(h.Sum(nil)), nil
}

// NodeIDSize is the length of a node identifier in bytes (BN-2); its text is twice as long, in hexadecimal.
const NodeIDSize = 16

// ValidNodeID reports whether s is the text of a node identifier (BN-2): 2×[NodeIDSize] lower-case hexadecimal
// digits.
func ValidNodeID(s string) bool {
	if len(s) != 2*NodeIDSize {
		return false
	}
	for _, c := range []byte(s) {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ClaimIdentitySep separates the node id from the content in the identity of a blob claim.
const ClaimIdentitySep = "|"

// ClaimIdentity returns the identity of the claim of a blob node, `<node id>|<content>` (spec §4.10.2, BN-3): the
// node id is the identity, and the content only checks the bytes.
func ClaimIdentity(nodeID string, c Content) string {
	return nodeID + ClaimIdentitySep + c.String()
}

// SplitClaimIdentity is the inverse of [ClaimIdentity]: it reports ok only for `<lower-case hex node id of
// [NodeIDSize] bytes>|<content>` with a content [ParseContent] accepts.
func SplitClaimIdentity(s string) (nodeID string, c Content, ok bool) {
	nodeID, content, found := strings.Cut(s, ClaimIdentitySep)
	if !found || !ValidNodeID(nodeID) {
		return "", Content{}, false
	}
	c, err := ParseContent(content)
	if err != nil {
		return "", Content{}, false
	}
	return nodeID, c, true
}

// parseSize reads `"0" / (%x31-39 0*15DIGIT)` of at most [MaxContentSize].
func parseSize(s string) (int64, bool) {
	if s == "0" {
		return 0, true
	}
	if s == "" || len(s) > maxSizeDigits || s[0] == '0' {
		return 0, false
	}
	var n int64
	for i := range len(s) {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int64(c-'0')
	}
	return n, n <= MaxContentSize
}
