package bridge

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	iblob "github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/i18n"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/store"
	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/blob"
)

// StoreStreamName is the name of the second Wails stream, which carries the
// webview's storage requests (ADR 0020). It is separate from [StreamName] so
// a large chunk being saved never delays a network frame, and it avoids the
// base64 inflation of a bound []byte.
const StoreStreamName = "store"

// Wire format of the store stream. All integers are big-endian.
//
// Request, webview to Go:
//
//	id u32 | op u8 | nkey u8 | nkey × (len u8 | component) | data
//
// Response, Go to webview:
//
//	id u32 | status u8 | payload
//
// id is chosen by the webview (never 0) and echoed by the response. Requests
// are processed one at a time in arrival order, so a Load sent after a Save
// sees it. Go may also push a response with id 0 and [StatusExternal].
//
// The projection operations (and OpPutBlob) name a file of the project by its
// path, one key component per folder, up to [project.MaxDepth] of them; the
// others have storage keys of up to 4 components.
const (
	storeHeaderLen = 4 + 1 + 1
	respHeaderLen  = 4 + 1
	// maxStoreWire bounds a whole frame (the Wails stream frame limit).
	maxStoreWire = protocol.MaxNetEnvelopeBytes
)

// StoreOp says what a store request asks for.
type StoreOp uint8

// The operations. Key is the storage key, except for the projection
// operations where it holds the single file name.
const (
	// OpLoad returns the value of Key (StatusNotFound if absent).
	OpLoad StoreOp = iota + 1
	// OpSave stores Data under Key.
	OpSave
	// OpRemove deletes Key.
	OpRemove
	// OpLoadRange returns every value whose key starts with Key (maybe
	// empty), as a payload decoded by [DecodeRange].
	OpLoadRange
	// OpRemoveRange deletes every value whose key starts with Key.
	OpRemoveRange
	// OpWriteProjection writes Data to the project file named by Key[0].
	OpWriteProjection
	// OpReadProjection returns the project file named by Key[0].
	OpReadProjection
	// OpAcknowledge marks the external edit of the project file Key[0] as
	// seen. Its Data, if any, is the sync point to record with it; without
	// Data the file has none.
	OpAcknowledge
	// OpListFiles takes no key and returns the project's files, as a payload
	// decoded by [DecodeFileList].
	OpListFiles
	// OpFileInfo returns how the project file Key[0] is stored on disk
	// (encoding, BOM, line ending), as a payload decoded by [DecodeFileInfo].
	// OpReadProjection and OpWriteProjection always speak UTF-8 with LF.
	OpFileInfo
	// OpTree takes no key; its Data is the project tree the webview
	// materialized from the index, built by [EncodeTree]. Go projects it:
	// folders, the text files it lists, and the visible copies of the blobs.
	// The webview decodes the response payload (store/tree.ts); Go's tests decode it with DecodeTreeResult (decode_test.go).
	OpTree
	// OpReferenced takes no key; its Data lists the hashes the index, the
	// trash and the packages refer to, built by [EncodeReferenced]. Go serves
	// those blobs to the members and keeps them.
	OpReferenced
	// OpPutBlob stores the project file named by the Key in the blob store,
	// claims it as the replacement of the `content` of the node its Data names
	// (BN-3, « Garder le mien »; [EncodePutBlob], [DecodePutBlob]) and returns
	// its hash and size, as a payload decoded by [DecodeBlobInfo]. It is refused
	// ([StatusRefused], [RefusedOwned]) unless her file holds the path.
	OpPutBlob
	// OpWriteProjectionAt is OpWriteProjection that also records a sync point
	// with the hash it writes. Data is built by [EncodeWriteAt].
	OpWriteProjectionAt
	// OpReadSyncPoint returns the sync point recorded for the project file
	// Key[0] (StatusNotFound if none): the opaque bytes the webview gave to
	// OpWriteProjectionAt or OpAcknowledge.
	OpReadSyncPoint
	// OpSetSyncPoint records Data as the sync point of the project file Key[0]
	// without writing it; refused (StatusEditedOutside) if the file changed.
	OpSetSyncPoint
	// OpClaimText takes the text file Key into the project for a document of
	// its own (ED1 rule ED-3), before the document's first change is
	// published. Data is built by [EncodeClaimText]: the sync point (the
	// genesis heads) and the SHA-256 of the text the genesis holds. Refused
	// (StatusEditedOutside) if the file changed since it was read.
	OpClaimText
	// OpSetAside moves the user's text file Key aside, to the name Go picks
	// from a tag ([project.SuffixedName]), if it is still the text read (ED1 rule
	// ED-14, « Prendre la leur » on a file no document holds); Go owns neither
	// path. Data is built by [EncodeSetAside]: the tag and the SHA-256 of the
	// text. The response payload is the [project.AsideOutcome] and the aside
	// name, built by [EncodeAside].
	OpSetAside
	// OpLoadKeys returns the key of every value whose key starts with Key
	// (maybe empty), never a value, as a payload built by [EncodeKeys]: what
	// the webview stored, for its one-time purge of copies it stored for
	// nothing (OP1).
	OpLoadKeys
	// OpSetOptOut sets or lifts this device's « Ne pas synchroniser » rule for the file or folder
	// Key (FM1a FD-6). Data is one byte decoded by [DecodeSetOptOut].
	// Refused ([StatusRefused], [RefusedShared]) for a file Go owns.
	OpSetOptOut
	// OpMarkNodeWritten marks the pending claim of Key on the document in Data (a documentId, 1 to
	// 128 bytes) « node written », before the webview writes the node into G (FD-4, write-ahead).
	OpMarkNodeWritten
	// OpSettleClaim ends the pending claim of Key. Data is the outcome (u8, a
	// [project.SettleOutcome]) then the documentId of the claimed document (1 to 128 bytes).
	OpSettleClaim
	// OpWriteBack writes the text of a document back to the file Key, under ED-7's hash check
	// (FD-4, « Retour au fichier »). Data is the SHA-256 of the text the caller read from the file
	// (32 zero bytes when it read nothing), then the text to write, UTF-8 with LF. Refused
	// ([StatusEditedOutside]) when the file is no longer the text read.
	OpWriteBack
	// OpPendingClaims takes no key and returns the claims no OpSettleClaim ended, as a payload
	// decoded by [DecodePendingClaims]: what a restart resumes (FD-4).
	OpPendingClaims
	// OpAdoptInPlace is « Resynchroniser » on her file Key when the document her bytes are the
	// genesis of is already projected at a suffixed path (FD-6, ED-15): in one operation Go claims
	// Key for that document, unbinds the suffixed path and deletes the copy there under ED-7's hash
	// check. Data is decoded by [DecodeAdoptInPlace]. Refused as a claim is ([StatusRefused]);
	// [StatusEditedOutside] when her file or the copy changed since it was read.
	OpAdoptInPlace
	// OpAckDisplaced acknowledges the [StatusDisplaced] notice of the file Key: the webview's « moved »
	// banner ended (the kept file left the listing), so Go stops sending it to a new connection. Data is
	// the notice's number (u32, 4 bytes): a number Go does not keep for that path ends nothing (spec §14
	// point 8).
	OpAckDisplaced
	// OpBlobState returns what the file at the blob path Key is, for the banner of a held file (BN-5,
	// BN-10, ED-14, BN-11): a payload built by [EncodeBlobState], the [project.BlobState] byte then the SHA-256 of
	// the file (zero without one), and for [project.BlobEdited] the base of the path (BN-11). It takes no data.
	OpBlobState
	// OpUndoAside is « Annuler » after a file replaced outside Inkwell was published (BN-11): like OpSetAside it
	// moves her file Key to the name Go picks from a tag, but it acts on the bytes that are by now the node's own,
	// and only while they are the version this device published from that file ([project.Project.UndoAside]). Data
	// and response are OpSetAside's ([DecodeSetAside], [EncodeAside]); anything else is refused ([StatusRefused], [RefusedUndo]).
	OpUndoAside
	// OpReviveBlob is the first step of a return to an earlier version of a blob node (BN-13): Go confirms the
	// store holds the blob, keeps it referenced for an hour and answers its stored size (u64, big-endian), or
	// [StatusNotFound] when the store lacks it. It takes no key; Data is the 32-byte BLAKE3 hash.
	OpReviveBlob
	// OpBlobsHeld asks which of up to [MaxBlobsHeld] blobs the store holds (BN-12), for the list of versions. It
	// takes no key; Data is `count u16 | count × hash`, built by the webview; the answer is the bitmap [DecodeBlobsHeld] reads.
	OpBlobsHeld
	// OpLiftPreview is the dry run of « Resynchroniser » on the file or folder Key (FM1a5): it changes nothing.
	// Data is one byte decoded by [DecodeLiftPreview]; the response payload is built by [EncodeLiftPlan].
	OpLiftPreview
	// OpStoreBlob stores the project file Key in the blob store and claims nothing (FO-6): the first request of the
	// publication of a file found in the folder, answered as OpPutBlob is. It takes no data.
	OpStoreBlob
	// OpClaimBlob claims the project file Key for the node id the webview chose (FO-6), once OpStoreBlob stored its
	// bytes. Data is decoded by [DecodeClaimBlob]. It answers [StatusNotFound] when the store lacks the bytes,
	// [StatusEditedOutside] when the file no longer holds them, and the refusals of a claim ([StatusRefused]).
	OpClaimBlob
)

// isPathOp reports whether op names a project file by a path in its key.
func isPathOp(op StoreOp) bool {
	switch op {
	case OpWriteProjection, OpReadProjection, OpAcknowledge, OpFileInfo, OpPutBlob, OpWriteProjectionAt, OpReadSyncPoint, OpSetSyncPoint, OpClaimText, OpSetAside,
		OpSetOptOut, OpMarkNodeWritten, OpSettleClaim, OpWriteBack, OpAdoptInPlace, OpAckDisplaced, OpBlobState, OpUndoAside,
		OpLiftPreview, OpStoreBlob, OpClaimBlob:
		return true
	}
	return false
}

// StoreStatus is the outcome of a store request.
type StoreStatus uint8

// The statuses.
const (
	// StatusOK means success; the payload is the result, if any.
	StatusOK StoreStatus = iota
	// StatusNotFound means the key or file does not exist.
	StatusNotFound
	// StatusCorrupt means the value was damaged and could not be recovered.
	StatusCorrupt
	// StatusError means the request failed; the payload is a short reason.
	StatusError
	// StatusExternal is pushed with id 0: the payload is the name of a
	// project file that was edited outside Inkwell.
	StatusExternal
	// StatusBinary means the project file is not text and was not decoded.
	StatusBinary
	// StatusInvalidText means the project file is UTF-8 apart from invalid
	// bytes; the payload is the 1-based line of the first one, as a u32.
	StatusInvalidText
	// StatusEditedOutside means a write was refused because the project file
	// was edited outside Inkwell and the edit is not yet acknowledged.
	StatusEditedOutside
	// StatusTooLarge means the file is over the size limit of a blob; the
	// payload is the limit in bytes, as a u64.
	StatusTooLarge
	// StatusSuperseded is pushed with id 0 and no payload to a stream a newer page replaced, just
	// before it is closed: that page stays down (ADR 0020, RT1 rule C-1).
	StatusSuperseded
	// StatusListed is pushed with id 0 and no payload: the project folder's listing changed (a
	// listed name appeared, went or was renamed, a file Go does not own changed size or date, Go
	// stopped owning a file, or the watcher missed events), so a full listing pass is due. It names
	// no file and carries no content (FM1a FD-12). Nothing is kept for a page that is not
	// connected: a page runs a pass when it starts (FD-3).
	StatusListed
	// StatusRefused means a request was refused for a reason the webview acts on; the payload is
	// one byte, a [RefusedReason].
	StatusRefused
	// StatusDisplaced is pushed with id 0: a projection write or a settlement displaced a file of
	// hers and kept it at a visible name (spec §14 point 8). The payload is the notice's number (u32,
	// never 0, assigned by Go and never reused by this server), the path written, a 0 byte, then the
	// name her file is now at. It is kept, and sent again to every new connection, until the webview
	// acknowledges that number ([OpAckDisplaced]): a path displaced twice has two notices.
	StatusDisplaced
	// StatusStored is pushed with id 0 and no payload: the store gained a blob; whoever shows what it
	// holds asks again. It names no file and carries no content. Nothing is kept for a page that is
	// not connected: a page asks when it starts.
	StatusStored
	// StatusProgress is pushed with id 0 and no payload: the arrival of the files changed (AR-1); the webview asks
	// for its status again.
	StatusProgress
)

// maxStatus is the last status a frame may carry.
const maxStatus = StatusProgress

// RefusedReason says why a request got [StatusRefused]. The values cross the bridge: they are
// stable.
type RefusedReason uint8

// The reasons.
const (
	// RefusedOwned: a free claim of a path Go owns ([project.ErrOwned]).
	RefusedOwned RefusedReason = 1
	// RefusedOptedOut: a claim of a path this device opted out ([project.ErrOptedOut]).
	RefusedOptedOut RefusedReason = 2
	// RefusedRetired: a claim of a path Go retired, its bytes unchanged ([project.ErrRetired]).
	RefusedRetired RefusedReason = 3
	// RefusedInFlight: a claim of a path whose claim of another document is pending
	// ([project.ErrClaimInFlight]).
	RefusedInFlight RefusedReason = 4
	// RefusedShared: an opt-out of a file already shared ([project.ErrShared]).
	RefusedShared RefusedReason = 5
	// RefusedNoClaim: a mark or a settlement with no pending claim of that document
	// ([project.ErrNoClaim]).
	RefusedNoClaim RefusedReason = 6
	// RefusedQuota: a blob whose storing would take the project over its size limit
	// ([ErrProjectQuota], FM1b BN-6).
	RefusedQuota RefusedReason = 7
	// RefusedUndo: an OpUndoAside of a file that is not the version this device published
	// ([project.ErrUndoRefused], BN-11): not an I/O failure, the « Annuler » has nothing to undo.
	RefusedUndo RefusedReason = 8
)

// StoreRequest is one decoded request of the store stream.
type StoreRequest struct {
	// Key is the storage key, or the file name for projection operations.
	Key []string
	// Data is the value for OpSave and OpWriteProjection; empty otherwise.
	Data []byte
	// ID is the request number the response echoes; never 0.
	ID uint32
	// Op is the requested operation.
	Op StoreOp
}

// StoreResponse is one frame from Go on the store stream.
type StoreResponse struct {
	// Payload is the result of the request, or a reason on StatusError.
	Payload []byte
	// ID echoes the request; 0 for a push.
	ID uint32
	// Status is the outcome.
	Status StoreStatus
}

// validate checks the invariants shared by encoding and decoding a request.
func (r StoreRequest) validate() error {
	var err error
	switch r.Op {
	case OpLoad, OpSave, OpRemove, OpRemoveRange:
		err = store.ValidKey(r.Key)
	case OpLoadRange, OpLoadKeys:
		err = store.ValidPrefix(r.Key)
	case OpListFiles, OpTree, OpReferenced, OpPendingClaims, OpReviveBlob, OpBlobsHeld:
		if len(r.Key) != 0 {
			err = fmt.Errorf("%d components, want 0", len(r.Key))
		}
	default:
		err = fmt.Errorf("op %d", r.Op)
		if isPathOp(r.Op) {
			err = validPathKey(r.Key)
		}
	}
	switch {
	case err != nil:
		return fmt.Errorf("%w: %w", ErrMalformed, err)
	case r.ID == 0:
		return fmt.Errorf("%w: request id 0", ErrMalformed)
	case !r.Op.hasData() && len(r.Data) > 0:
		return fmt.Errorf("%w: data on op %d", ErrMalformed, r.Op)
	case len(r.Data) > store.MaxValue:
		return fmt.Errorf("%w: %d bytes of data", ErrMalformed, len(r.Data))
	}
	return nil
}

// hasData reports whether an operation accepts a request payload.
func (op StoreOp) hasData() bool {
	switch op {
	case OpSave, OpWriteProjection, OpWriteProjectionAt, OpSetSyncPoint, OpAcknowledge, OpTree, OpReferenced, OpClaimText, OpSetAside,
		OpSetOptOut, OpMarkNodeWritten, OpSettleClaim, OpWriteBack, OpAdoptInPlace, OpPutBlob, OpAckDisplaced, OpUndoAside,
		OpReviveBlob, OpBlobsHeld, OpLiftPreview, OpClaimBlob:
		return true
	}
	return false
}

// validPathKey checks a key that names a file of the project: one component
// per folder, and a path that [project.ValidatePath] accepts.
func validPathKey(key []string) error {
	if len(key) == 0 || len(key) > project.MaxDepth {
		return fmt.Errorf("%d components, want 1 to %d", len(key), project.MaxDepth)
	}
	return project.ValidatePath(strings.Join(key, "/"))
}

// appendKey appends nkey and the length-prefixed components; the key has
// been validated, so every length fits a byte.
func appendKey(b []byte, key []string) []byte {
	b = append(b, byte(len(key))) // #nosec G115 -- ValidPrefix bounds len(key) ≤ 4.
	for _, c := range key {
		b = append(b, byte(len(c))) // #nosec G115 -- validComponent bounds len(c) ≤ 128.
		b = append(b, c...)
	}
	return b
}

// parseKey reads nkey and the components from the front of b.
func parseKey(b []byte, maxDepth int) (key []string, rest []byte, err error) {
	if len(b) < 1 {
		return nil, nil, errors.New("truncated key")
	}
	n := int(b[0])
	if n > maxDepth {
		return nil, nil, fmt.Errorf("%d components", n)
	}
	b = b[1:]
	key = make([]string, 0, n)
	for range n {
		if len(b) < 1 || len(b) < 1+int(b[0]) {
			return nil, nil, errors.New("truncated key")
		}
		l := int(b[0])
		key = append(key, string(b[1:1+l]))
		b = b[1+l:]
	}
	return key, b, nil
}

// DecodeStoreRequest parses a frame received from the webview. The returned
// Data aliases b. It returns an error wrapping [ErrMalformed] for a truncated
// or oversized frame, an unknown op, an invalid key, id 0, or data on an op
// that takes none. The ID is still returned (with the error) when the frame
// is long enough to carry it, so the caller can answer.
func DecodeStoreRequest(b []byte) (StoreRequest, error) {
	if len(b) > maxStoreWire {
		return StoreRequest{}, fmt.Errorf("%w: %d bytes", ErrMalformed, len(b))
	}
	if len(b) < storeHeaderLen {
		return StoreRequest{}, fmt.Errorf("%w: truncated header", ErrMalformed)
	}
	r := StoreRequest{ID: binary.BigEndian.Uint32(b), Op: StoreOp(b[4])}
	maxDepth := store.MaxDepth
	if isPathOp(r.Op) {
		maxDepth = project.MaxDepth
	}
	key, rest, err := parseKey(b[5:], maxDepth)
	if err != nil {
		return StoreRequest{ID: r.ID}, fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	r.Key, r.Data = key, rest
	if err := r.validate(); err != nil {
		return StoreRequest{ID: r.ID}, err
	}
	return r, nil
}

// EncodeStoreResponse serializes r into a slice the caller may hand over.
func EncodeStoreResponse(r StoreResponse) ([]byte, error) {
	if r.Status > maxStatus || len(r.Payload) > maxStoreWire-respHeaderLen {
		return nil, fmt.Errorf("%w: response status %d, %d bytes", ErrMalformed, r.Status, len(r.Payload))
	}
	b := make([]byte, 0, respHeaderLen+len(r.Payload))
	b = binary.BigEndian.AppendUint32(b, r.ID)
	b = append(b, byte(r.Status))
	return append(b, r.Payload...), nil
}

// EncodeRange serializes entries as the payload of an OpLoadRange response:
// count u32, then per entry nkey u8 | components | len(data) u32 | data.
// It returns an error wrapping [ErrMalformed] if the result would not fit a frame.
func EncodeRange(entries []store.Entry) ([]byte, error) {
	size := 4
	for _, e := range entries {
		size += 1 + len(e.Key) + 4 + len(e.Data)
		for _, c := range e.Key {
			size += len(c)
		}
	}
	if size > maxStoreWire-respHeaderLen {
		return nil, fmt.Errorf("%w: range of %d bytes", ErrMalformed, size)
	}
	b := make([]byte, 0, size)
	b = binary.BigEndian.AppendUint32(b, uint32(len(entries))) // #nosec G115 -- size bounds the count.
	for _, e := range entries {
		b = appendKey(b, e.Key)
		b = binary.BigEndian.AppendUint32(b, uint32(len(e.Data))) // #nosec G115 -- ≤ store.MaxValue.
		b = append(b, e.Data...)
	}
	return b, nil
}

// EncodeKeys serializes keys as the payload of an OpLoadKeys response: count
// u32, then per key nkey u8 | components. It returns an error wrapping
// [ErrMalformed] if the result would not fit a frame.
func EncodeKeys(keys [][]string) ([]byte, error) {
	size := 4
	for _, k := range keys {
		size += 1 + len(k)
		for _, c := range k {
			size += len(c)
		}
	}
	if size > maxStoreWire-respHeaderLen {
		return nil, fmt.Errorf("%w: %d keys in %d bytes", ErrMalformed, len(keys), size)
	}
	b := make([]byte, 0, size)
	b = binary.BigEndian.AppendUint32(b, uint32(len(keys))) // #nosec G115 -- size bounds the count.
	for _, k := range keys {
		b = appendKey(b, k)
	}
	return b, nil
}

// KV is the key-value storage consumed by the store stream.
type KV interface {
	Load(key []string) ([]byte, error)
	Save(key []string, data []byte) error
	Remove(key []string) error
	LoadRange(prefix []string) ([]store.Entry, error)
	RemoveRange(prefix []string) error
	Keys(prefix []string) ([][]string, error)
}

// Projection is the project text and sync metadata consumed by the store stream.
type Projection interface {
	WriteProjection(rel string, data []byte) error
	// WriteProjectionAt also records point (opaque; nil for none) with the hash.
	WriteProjectionAt(rel string, data, point []byte) error
	ReadProjection(rel string) ([]byte, error)
	Acknowledge(rel string) error
	AcknowledgeAt(rel string, point []byte) error
	// SetSyncPoint records point without writing the file.
	SetSyncPoint(rel string, point []byte) error
	// SyncPoint returns the point recorded with the hash of rel, nil if none.
	SyncPoint(rel string) ([]byte, error)
	ReadText(rel string) (project.Text, error)
	// ReadProjectText reads a listed file the project does not own (see
	// [project.Project.ReadProjectText]).
	ReadProjectText(rel string) (project.Text, error)
	List() ([]project.File, error)
}

// Tree is the project tree and blob storage consumed by the store stream.
type Tree interface {
	// SetTree projects the project tree of the webview (see
	// [project.Project.ApplyTree]) and returns the entries it refused.
	SetTree(entries []project.TreeEntry) (rejected []project.Rejection, err error)
	// SetReferenced records the blobs the project refers to.
	SetReferenced(hashes [][HashSize]byte) error
	// StoreBlob stores the project file rel in the blob store and claims nothing (FO-6). It returns a
	// [*TooLargeError] for a file over the limit of a blob, an error wrapping [ErrProjectQuota] when the project would
	// go over its quota, [project.ErrOptedOut] or [project.ErrRetired].
	StoreBlob(rel string) (hash [HashSize]byte, size int64, err error)
	// ClaimStoredBlob claims rel for the blob node node with the content c (FD-4, FO-6), with the refusals of a claim
	// ([project.ErrOwned], [project.ErrOptedOut], [project.ErrRetired], [project.ErrClaimInFlight]); with
	// [blob.ErrNotFound] when the store lacks the bytes and [project.ErrExternalEdit] when the file no longer holds
	// them.
	ClaimStoredBlob(rel, node string, c blob.Content) error
	// ReplaceBlob is « Garder le mien » (BN-3, BN-5): it stores her held file rel and claims it as the replacement of
	// the `content` of the blob node node (see [project.Project.ClaimBlobReplace]); refused with
	// [project.ErrNotHeld] unless her file holds the path.
	ReplaceBlob(rel, node string) (hash [HashSize]byte, size int64, err error)
	// PublishBlob is ReplaceBlob for the publication of her file replaced outside Inkwell (BN-11): the claim's write
	// of `content` is only over base, the node's `content` hash the webview saw (see
	// [project.Project.ClaimBlobPublish]).
	PublishBlob(rel, node string, base [HashSize]byte) (hash [HashSize]byte, size int64, err error)
	// BlobState says what the file at the blob path rel is, and the SHA-256 of its bytes (see
	// [project.Project.BlobState]); the arrival also knows a path it found unsafe ([project.BlobUnsafe]).
	BlobState(rel string) (state project.BlobState, sum, base [sha256.Size]byte, err error)
	// ClaimText takes the text file rel into the project (see
	// [project.Project.ClaimText]).
	ClaimText(rel string, sum [sha256.Size]byte, point []byte, doc string, free bool) error
	// MarkNodeWritten, SettleClaim and PendingClaims keep the state of a claim (see
	// [project.Project.SettleClaim]).
	MarkNodeWritten(rel, doc string) error
	SettleClaim(rel, doc string, outcome project.SettleOutcome) error
	PendingClaims() []project.PendingClaim
	// SetOptOut and LiftOptOut keep this device's rules (see [project.Project.SetOptOut]).
	SetOptOut(rel string, folder bool) error
	LiftOptOut(rel string, folder bool) error
	// LiftPreview is LiftOptOut's dry run (see [project.Project.LiftPreview]).
	LiftPreview(rel string, folder bool) (project.LiftPlan, error)
	// WriteBack writes a document's text to her file under the hash check (see
	// [project.Project.WriteBack]).
	WriteBack(rel string, readSum [sha256.Size]byte, text []byte) error
	// AdoptInPlace claims her file for the document it is the genesis of and unbinds its suffixed
	// copy (see [project.Project.AdoptInPlace]).
	AdoptInPlace(rel string, sum [sha256.Size]byte, point []byte, doc, aside string, asideSum [sha256.Size]byte) error
	// SetAside moves the user's text file rel aside and reports what it did
	// and where (see [project.Project.SetAside]).
	SetAside(rel, tag string, sum [sha256.Size]byte) (project.AsideOutcome, string, error)
	// UndoAside is SetAside for « Annuler » after a published replacement (BN-11, see
	// [project.Project.UndoAside]): refused unless her file is the version this device published.
	UndoAside(rel, tag string, sum [sha256.Size]byte) (project.AsideOutcome, string, error)
	// ReviveBlob confirms the store holds the blob, keeps it referenced for an hour and returns its stored size
	// (BN-13); an error wrapping [blob.ErrNotFound] when it does not.
	ReviveBlob(hash [HashSize]byte) (size int64, err error)
	// BlobsHeld says, for each hash in order, whether the store holds the blob (BN-12).
	BlobsHeld(hashes [][HashSize]byte) ([]bool, error)
}

// StoreServer serves storage requests to the webview over the store stream.
// Create one with [NewStoreServer].
type StoreServer struct {
	kv         KV
	projection Projection
	tree       Tree
	log        *slog.Logger
	lim        limiter
	mu         sync.Mutex
	cur        *storeSession
	pending    map[string]struct{} // external edits the webview has not acknowledged
	blobs      map[string]struct{} // those of pending that are the arrival's notices of a blob path (NotifyBlob)
	displaced  map[uint32]notice   // displaced files the webview has not acknowledged, by number
	seq        uint32              // the number of the last displaced notice
	drain      *Drain
}

type storeSession struct {
	c    Conn
	done chan struct{}
	// turn orders the initial notices, live pushes and replies: a one-slot channel rather than a
	// mutex, so that [StoreServer.tell] can wait for it with a bound.
	turn chan struct{}
}

func (c *storeSession) lock()   { c.turn <- struct{}{} }
func (c *storeSession) unlock() { <-c.turn }

// TrySender is a [Conn] that can offer a frame without waiting, as the Wails stream's TrySend:
// the store stream uses it for the superseded notice (see [StoreServer.Serve], RT1 rule C-1).
type TrySender interface {
	TrySend(b []byte) error
}

// supersedeWait bounds how long a newer page waits for the retired one's turn to offer it the
// superseded notice (see [StoreServer.tell]).
const supersedeWait = time.Second

// NewStoreServer returns a server over the three storage consumers.
// Document bytes are never logged.
func NewStoreServer(kv KV, projection Projection, tree Tree, log *slog.Logger) *StoreServer {
	return &StoreServer{kv: kv, projection: projection, tree: tree, log: log, pending: map[string]struct{}{}, blobs: map[string]struct{}{}, displaced: map[uint32]notice{}}
}

// report logs like the router: at most one line per second per msg, whatever the page sends, with
// the count of those suppressed in between. msg is a constant; args never carry payload bytes.
func (s *StoreServer) report(level slog.Level, msg string, args ...any) {
	s.lim.log(s.log, level, msg, args...)
}

// UseDrain makes d end this server's streams before a project change (see [Drain]). It is called
// before the first [StoreServer.Serve].
func (s *StoreServer) UseDrain(d *Drain) { s.drain = d }

// NotifyExternal tells the webview that the project file rel was edited
// outside Inkwell. The notice is kept, and sent again to every new connection
// (a page reload), until the webview acknowledges it. It is safe to call from
// any goroutine and matches the callback of [project.Project.Watch].
func (s *StoreServer) NotifyExternal(rel string) { s.notify(rel, false) }

// NotifyBlob tells the webview that the arrival found the blob path rel held or unsafe (BN-8, §14 point 8), which
// it learns by reading the path's state ([OpBlobState]). The notice is sent again to every new connection, as
// [StoreServer.NotifyExternal]'s, until the webview reads a state that needs no banner: absent or visible, or none,
// the path's node gone. It matches the callback of app.Files.SetOnHeld.
func (s *StoreServer) NotifyBlob(rel string) { s.notify(rel, true) }

// notify keeps the notice of rel, an arrival's notice of a blob path when blob is true, and pushes it. An outside
// edit of a path the arrival announced (her held file, edited) leaves it the arrival's notice: the blob state ends it,
// « none » included once the node left the tree; an acknowledgement ends either.
func (s *StoreServer) notify(rel string, blob bool) {
	s.mu.Lock()
	s.pending[rel] = struct{}{}
	if blob {
		s.blobs[rel] = struct{}{}
	}
	cur := s.cur
	s.mu.Unlock()
	if cur != nil {
		s.send(cur, StoreResponse{Status: StatusExternal, Payload: []byte(rel)})
	}
}

// NotifyDisplaced tells the webview that a projection write or a settlement displaced a file of
// hers from rel and kept it at kept (spec §14 point 8), which its « moved » banner says. The notice
// is kept, and sent again to every new connection, until the webview acknowledges it
// ([OpAckDisplaced]). It is safe to call from any goroutine and matches
// [project.WatchOptions.OnDisplaced].
func (s *StoreServer) NotifyDisplaced(rel, kept string) {
	s.mu.Lock()
	if s.seq++; s.seq == 0 { // never 0, whatever the count: 0 is no number
		s.seq++
	}
	n := notice{seq: s.seq, rel: rel, kept: kept}
	s.displaced[n.seq] = n
	cur := s.cur
	s.mu.Unlock()
	if cur != nil {
		s.send(cur, n.response())
	}
}

// notice is a displaced file the webview has not acknowledged: its number, the path written and the
// name her file is kept at.
type notice struct {
	seq       uint32
	rel, kept string
}

// response is the push of the notice: its number, rel, a 0 byte, kept.
func (n notice) response() StoreResponse {
	b := binary.BigEndian.AppendUint32(make([]byte, 0, 4+len(n.rel)+1+len(n.kept)), n.seq)
	b = append(append(append(b, n.rel...), 0), n.kept...)
	return StoreResponse{Status: StatusDisplaced, Payload: b}
}

// ackDisplaced ends the notice seq of rel, if Go keeps it ([OpAckDisplaced]); any other number ends
// nothing. data is the number, 4 bytes.
func (s *StoreServer) ackDisplaced(rel string, data []byte) error {
	if len(data) != 4 {
		return fmt.Errorf("%w: acknowledgement of %d bytes", ErrMalformed, len(data))
	}
	seq := binary.BigEndian.Uint32(data)
	s.mu.Lock()
	defer s.mu.Unlock()
	if n, ok := s.displaced[seq]; ok && n.rel == rel {
		delete(s.displaced, seq)
	}
	return nil
}

// WatchOptions are the options the project's watcher needs to reach the webview through this
// server: the listing notices and the displaced files, with log. The one road of a kept name to
// the webview, for a text and for a blob alike.
func (s *StoreServer) WatchOptions(log *slog.Logger) project.WatchOptions {
	return project.WatchOptions{OnListed: s.NotifyListed, OnDisplaced: s.NotifyDisplaced, Log: log}
}

// NotifyListed tells the webview that the project folder's listing changed and a full listing
// pass is due (FD-12). Nothing is kept for a page that is not connected: a page runs a pass when it
// starts. It is safe to call from any goroutine and matches [project.WatchOptions.OnListed].
func (s *StoreServer) NotifyListed() { s.tellConnected(StatusListed) }

// NotifyStored tells the webview that the store gained a blob, so whoever shows what it holds asks
// again. Nothing is kept for a page that is not connected. It is safe to call from any goroutine and
// matches [Files.SetOnStored] of internal/app.
func (s *StoreServer) NotifyStored() { s.tellConnected(StatusStored) }

// NotifyProgress tells the webview that the arrival of the files changed (AR-1). Nothing is kept for a page that is
// not connected: a page asks for the status when it opens. It is safe to call from any goroutine and matches
// [Files.SetOnProgress] of internal/app.
func (s *StoreServer) NotifyProgress() { s.tellConnected(StatusProgress) }

// tellConnected pushes status, with no payload, to the connected page, if any.
func (s *StoreServer) tellConnected(status StoreStatus) {
	s.mu.Lock()
	cur := s.cur
	s.mu.Unlock()
	if cur != nil {
		s.send(cur, StoreResponse{Status: status})
	}
}

// send writes r to cur, logging a failure.
func (s *StoreServer) send(cur *storeSession, r StoreResponse) {
	cur.lock()
	defer cur.unlock()
	s.sendLocked(cur, r)
}

// tell pushes the superseded notice to the retired page prev before it is closed (RT1 rule C-1),
// without ever blocking on it: it waits at most [supersedeWait] for prev's turn (a reply being
// written), then offers the frame with TrySend. A page that reads nothing any more (abandoned, its
// buffer full) is closed without the notice; it would not read it.
func (s *StoreServer) tell(prev *storeSession) {
	select {
	case prev.turn <- struct{}{}:
	default: // a reply is being written: wait for it, within the bound
		timer := time.NewTimer(supersedeWait)
		defer timer.Stop()
		select {
		case prev.turn <- struct{}{}:
		case <-timer.C:
			return // a Send to prev is stuck
		}
	}
	defer prev.unlock()
	ts, ok := prev.c.(TrySender)
	if !ok || prev.c.Context().Err() != nil {
		return
	}
	b, err := EncodeStoreResponse(StoreResponse{Status: StatusSuperseded})
	if err == nil {
		err = ts.TrySend(b)
	}
	if err != nil {
		s.report(slog.LevelWarn, "store stream: superseded notice not sent", "err", err)
	}
}

func (s *StoreServer) sendLocked(cur *storeSession, r StoreResponse) {
	if cur.c.Context().Err() != nil {
		return
	}
	b, err := EncodeStoreResponse(r)
	if err != nil {
		s.report(slog.LevelError, "store stream: encode response", "status", r.Status, "err", err)
		return
	}
	if err := cur.c.Send(b); err != nil && cur.c.Context().Err() == nil {
		s.report(slog.LevelWarn, "store stream: send to webview", "status", r.Status, "err", err)
	}
}

// Serve attaches c, replacing any previous connection (a page reload), sends
// it the pending external-edit notices, then answers its requests one at a
// time until c fails or is replaced. A malformed request is logged without
// its data, answered with StatusError when it carries an id, and skipped. Once
// its [Drain] drained, a request is answered StatusError [ReasonLeaving] and a
// new stream is closed at once.
func (s *StoreServer) Serve(c Conn) {
	detach, ok := s.drain.attach(c)
	if !ok {
		return // the session is leaving: the stream is closed (rule N-16)
	}
	defer detach()
	cur := &storeSession{c: c, done: make(chan struct{}), turn: make(chan struct{}, 1)}
	s.mu.Lock()
	prev := s.cur
	s.cur = cur
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.cur == cur {
			s.cur = nil
		}
		close(cur.done)
		s.mu.Unlock()
	}()
	if prev != nil {
		// The retired page is told first, so that it stops instead of reconnecting and replacing
		// this one in turn (RT1 rule C-1). Close then wakes its Receive or Send; a frame already
		// returned by Receive still runs to completion before we serve this page.
		s.tell(prev)
		closeConn(prev.c)
		<-prev.done
	}
	// Taken only now: while this page waited for the previous one, a newer page may have replaced
	// it and must find its turn free to tell it so (RT1 review m2). A push that came meanwhile may
	// arrive twice, being pending too.
	cur.lock() // later pushes wait until the pending notices are out
	s.mu.Lock()
	notices := make([]string, 0, len(s.pending))
	for rel := range s.pending {
		notices = append(notices, rel)
	}
	displaced := make([]StoreResponse, 0, len(s.displaced))
	for _, seq := range slices.Sorted(maps.Keys(s.displaced)) {
		displaced = append(displaced, s.displaced[seq].response())
	}
	s.mu.Unlock()
	for _, rel := range notices {
		s.sendLocked(cur, StoreResponse{Status: StatusExternal, Payload: []byte(rel)})
	}
	for _, r := range displaced {
		s.sendLocked(cur, r)
	}
	cur.unlock()

	for c.Context().Err() == nil {
		b, err := c.Receive()
		if err != nil {
			return
		}
		req, err := DecodeStoreRequest(b)
		if err != nil {
			s.report(slog.LevelWarn, "store stream: dropped request", "bytes", len(b), "err", err)
			if req.ID != 0 {
				s.send(cur, StoreResponse{ID: req.ID, Status: StatusError, Payload: []byte(i18n.CodeMalformed)})
			}
			continue
		}
		if !s.drain.Begin() { // read once the session is leaving: refused, never handled (rule N-16)
			s.send(cur, StoreResponse{ID: req.ID, Status: StatusError, Payload: []byte(ReasonLeaving)})
			continue
		}
		s.send(cur, s.handle(req))
		s.drain.End() // after the reply: the drain closes the stream only once it is out
	}
}

// handle runs one request through its storage consumer.
func (s *StoreServer) handle(req StoreRequest) StoreResponse {
	var payload []byte
	var err error
	switch req.Op {
	case OpLoad, OpSave, OpRemove, OpLoadRange, OpRemoveRange, OpLoadKeys:
		payload, err = s.handleKV(req)
	case OpTree, OpReferenced, OpPutBlob, OpStoreBlob, OpClaimBlob, OpClaimText, OpSetAside, OpSetOptOut, OpMarkNodeWritten, OpSettleClaim, OpWriteBack, OpPendingClaims, OpAdoptInPlace,
		OpBlobState, OpUndoAside, OpReviveBlob, OpBlobsHeld, OpLiftPreview:
		payload, err = s.handleTree(req)
	case OpAckDisplaced:
		err = s.ackDisplaced(strings.Join(req.Key, "/"), req.Data)
	default:
		payload, err = s.handleProjection(req)
	}
	return s.respond(req, payload, err)
}

func (s *StoreServer) handleKV(req StoreRequest) ([]byte, error) {
	var payload []byte
	var err error
	switch req.Op {
	case OpLoad:
		payload, err = s.kv.Load(req.Key)
	case OpSave:
		err = s.kv.Save(req.Key, req.Data)
	case OpRemove:
		err = s.kv.Remove(req.Key)
	case OpLoadRange:
		payload, err = s.loadRange(req.Key)
	case OpRemoveRange:
		err = s.kv.RemoveRange(req.Key)
	case OpLoadKeys:
		var keys [][]string
		if keys, err = s.kv.Keys(req.Key); err == nil {
			payload, err = EncodeKeys(keys)
		}
	}
	return payload, err
}

func (s *StoreServer) handleProjection(req StoreRequest) ([]byte, error) {
	var payload []byte
	var err error
	rel := strings.Join(req.Key, "/")
	switch req.Op {
	case OpWriteProjection:
		err = s.projection.WriteProjection(rel, req.Data)
	case OpReadProjection:
		payload, err = s.projection.ReadProjection(rel)
	case OpListFiles:
		payload, err = s.listFiles()
	case OpFileInfo:
		payload, err = s.fileInfo(rel)
	case OpWriteProjectionAt:
		err = s.writeAt(rel, req.Data)
	case OpSetSyncPoint:
		err = s.projection.SetSyncPoint(rel, req.Data)
	case OpReadSyncPoint:
		if payload, err = s.projection.SyncPoint(rel); err == nil && len(payload) == 0 {
			err = fs.ErrNotExist
		}
	case OpAcknowledge:
		if len(req.Data) == 0 {
			err = s.projection.Acknowledge(rel)
		} else {
			err = s.projection.AcknowledgeAt(rel, req.Data)
		}
		if err == nil {
			s.mu.Lock()
			delete(s.pending, rel)
			delete(s.blobs, rel)
			s.mu.Unlock()
		}
	}
	return payload, err
}

// liftPreview answers [OpLiftPreview]: it decodes data, asks the tree what lifting the rules covering rel would do,
// without lifting anything, and encodes that plan.
func (s *StoreServer) liftPreview(rel string, data []byte) ([]byte, error) {
	folder, err := DecodeLiftPreview(data)
	if err != nil {
		return nil, err
	}
	plan, err := s.tree.LiftPreview(rel, folder)
	if err != nil {
		return nil, err
	}
	return EncodeLiftPlan(plan)
}

func (s *StoreServer) handleTree(req StoreRequest) ([]byte, error) {
	var payload []byte
	var err error
	rel := strings.Join(req.Key, "/")
	switch req.Op {
	case OpTree:
		payload, err = s.setTree(req.Data)
	case OpReferenced:
		err = s.setReferenced(req.Data)
	case OpClaimText:
		var c ClaimRequest
		if c, err = DecodeClaimText(req.Data); err == nil {
			err = s.tree.ClaimText(rel, c.Sum, c.Point, c.Doc, c.Free)
		}
	case OpAdoptInPlace:
		var a AdoptRequest
		if a, err = DecodeAdoptInPlace(req.Data); err == nil {
			err = s.tree.AdoptInPlace(rel, a.Sum, a.Point, a.Doc, a.Aside, a.AsideSum)
		}
	case OpMarkNodeWritten:
		var doc string
		if doc, err = DecodeClaimedDoc(req.Data); err == nil {
			err = s.tree.MarkNodeWritten(rel, doc)
		}
	case OpSettleClaim:
		var (
			outcome project.SettleOutcome
			doc     string
		)
		if outcome, doc, err = DecodeSettleClaim(req.Data); err == nil {
			err = s.tree.SettleClaim(rel, doc, outcome)
		}
	case OpLiftPreview:
		payload, err = s.liftPreview(rel, req.Data)
	case OpSetOptOut:
		var a OptOutAction
		if a, err = DecodeSetOptOut(req.Data); err == nil {
			if a.Set {
				err = s.tree.SetOptOut(rel, a.Folder)
			} else {
				err = s.tree.LiftOptOut(rel, a.Folder)
			}
		}
	case OpWriteBack:
		var (
			sum  [sha256.Size]byte
			text []byte
		)
		if sum, text, err = DecodeWriteBack(req.Data); err == nil {
			err = s.tree.WriteBack(rel, sum, text)
		}
	case OpPendingClaims:
		payload, err = EncodePendingClaims(s.tree.PendingClaims())
	case OpSetAside, OpUndoAside:
		aside := s.tree.SetAside
		if req.Op == OpUndoAside {
			aside = s.tree.UndoAside
		}
		var (
			tag     []byte
			sum     [sha256.Size]byte
			outcome project.AsideOutcome
			name    string
		)
		if tag, sum, err = DecodeSetAside(req.Data); err == nil {
			if outcome, name, err = aside(rel, string(tag), sum); err == nil {
				payload = EncodeAside(outcome, name)
			}
		}
	case OpStoreBlob:
		payload, err = s.storeBlob(rel)
	case OpClaimBlob:
		err = s.claimBlob(rel, req.Data)
	case OpPutBlob:
		payload, err = s.putBlob(rel, req.Data)
	case OpReviveBlob:
		payload, err = s.reviveBlob(req.Data)
	case OpBlobsHeld:
		payload, err = s.blobsHeld(req.Data)
	case OpBlobState:
		var (
			state     project.BlobState
			sum, base [sha256.Size]byte
		)
		if state, sum, base, err = s.tree.BlobState(rel); err == nil {
			payload = EncodeBlobState(state, sum, base)
			s.endBlobNotice(rel, state)
		}
	}
	return payload, err
}

// storeBlob runs OpStoreBlob: the payload is the hash and the size of the bytes stored.
func (s *StoreServer) storeBlob(rel string) ([]byte, error) {
	h, size, err := s.tree.StoreBlob(rel)
	if err != nil {
		return nil, err
	}
	return EncodeBlobInfo(h, size), nil
}

// claimBlob runs OpClaimBlob on the file rel.
func (s *StoreServer) claimBlob(rel string, data []byte) error {
	node, c, err := DecodeClaimBlob(data)
	if err != nil {
		return err
	}
	return s.tree.ClaimStoredBlob(rel, node, c)
}

// reviveBlob runs OpReviveBlob: data is the hash; the payload is the stored size, u64 big-endian (BN-13).
func (s *StoreServer) reviveBlob(data []byte) ([]byte, error) {
	if len(data) != HashSize {
		return nil, fmt.Errorf("%w: revive blob of %d bytes", ErrMalformed, len(data))
	}
	size, err := s.tree.ReviveBlob([HashSize]byte(data))
	if err != nil {
		return nil, err
	}
	return binary.BigEndian.AppendUint64(nil, uint64(max(size, 0))), nil // #nosec G115 -- clamped ≥ 0.
}

// blobsHeld runs OpBlobsHeld: the payload is the bitmap of the blobs the store holds (BN-12).
func (s *StoreServer) blobsHeld(data []byte) ([]byte, error) {
	hashes, err := DecodeBlobsHeld(data)
	if err != nil {
		return nil, err
	}
	held, err := s.tree.BlobsHeld(hashes)
	switch {
	case err != nil:
		return nil, err
	case len(held) != len(hashes):
		return nil, fmt.Errorf("blobs held: %d answers for %d hashes", len(held), len(hashes))
	}
	return blobsHeldBitmap(held), nil
}

// endBlobNotice ends the external notice of the blob path rel once the webview read it in a state that needs no
// banner (absent or visible: nothing of hers is there; or none for the arrival's notice, the path's node gone). The
// notice of a held, edited or unsafe path, which the arrival pushes through [StoreServer.NotifyBlob], stays for the next
// connection, so that its banner comes back after a reload; it is not an edit to acknowledge with [OpAcknowledge],
// which would record her file as Inkwell's. A text path's outside edit, which reads « none » too, is its follower's.
func (s *StoreServer) endBlobNotice(rel string, state project.BlobState) {
	if state == project.BlobHeld || state == project.BlobEdited || state == project.BlobUnsafe {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, blob := s.blobs[rel]; state == project.BlobNone && !blob {
		return
	}
	delete(s.pending, rel)
	delete(s.blobs, rel)
}

// putBlob runs OpPutBlob: the replacement of the `content` of the node data names, only over a base when data gives
// one (BN-11).
func (s *StoreServer) putBlob(rel string, data []byte) ([]byte, error) {
	node, base, err := DecodePutBlob(data)
	if err != nil {
		return nil, err
	}
	var (
		hash [HashSize]byte
		size int64
	)
	switch {
	case base != nil:
		hash, size, err = s.tree.PublishBlob(rel, node, *base)
	default:
		hash, size, err = s.tree.ReplaceBlob(rel, node)
	}
	if err != nil {
		return nil, err
	}
	return EncodeBlobInfo(hash, size), nil
}

// The flags byte of an OpPutBlob request: putBlobReplace, the claim replaces a node's `content`; putBlobIfBase, with
// it, only over a base (BN-11).
const (
	putBlobReplace = 1 << 0
	putBlobIfBase  = 1 << 1
)

// DecodePutBlob parses the Data of OpPutBlob:
//
//	flags u8 (bit 0, replace; bit 1, if base; every other bit zero) | node id (32 lower-case hex digits) |
//	if bit 1: base (32 bytes)
//
// for a replacement of that node's `content` (« Garder le mien »: bit 0 alone), or with bit 1 the publication of her
// file replaced outside Inkwell, only over base, the node's `content` hash the webview saw (BN-11). It returns the
// node id and the base (nil for none), or an error wrapping [ErrMalformed] for anything else, no data included (FO-6:
// the free claim is ClaimBlob's, after StoreBlob): the id names a node the webview read from G, a peer's word.
func DecodePutBlob(data []byte) (node string, base *[HashSize]byte, err error) {
	if len(data) == 0 {
		return "", nil, fmt.Errorf("%w: put blob without data", ErrMalformed)
	}
	ids := data[1:]
	if data[0] == putBlobReplace|putBlobIfBase && len(ids) > HashSize {
		base, ids = (*[HashSize]byte)(slices.Clone(ids[len(ids)-HashSize:])), ids[:len(ids)-HashSize]
	} else if data[0] != putBlobReplace {
		return "", nil, fmt.Errorf("%w: put blob of %d bytes, flags %#x", ErrMalformed, len(data), data[0])
	}
	if node = string(ids); !blob.ValidNodeID(node) {
		return "", nil, fmt.Errorf("%w: put blob of %d bytes, flags %#x", ErrMalformed, len(data), data[0])
	}
	return node, base, nil
}

// EncodeBlobState builds the payload of an OpBlobState response: the state byte, then the 32 bytes of
// the SHA-256 of the file, and for [project.BlobEdited] the 32 bytes of the base of the path (BN-11), which the
// webview compares with the node's `content` in the change of G that would publish her file.
func EncodeBlobState(state project.BlobState, sum, base [sha256.Size]byte) []byte {
	if state == project.BlobEdited {
		return slices.Concat([]byte{byte(state)}, sum[:], base[:])
	}
	return append([]byte{byte(state)}, sum[:]...)
}

// writeAt runs OpWriteProjectionAt.
func (s *StoreServer) writeAt(rel string, data []byte) error {
	point, text, err := DecodeWriteAt(data)
	if err != nil {
		return err
	}
	if len(point) == 0 {
		point = nil
	}
	return s.projection.WriteProjectionAt(rel, text, point)
}

// DecodeWriteAt parses the Data built by [EncodeWriteAt]; the results alias
// data. It returns an error wrapping [ErrMalformed] for a truncated one.
func DecodeWriteAt(data []byte) (point, text []byte, err error) {
	return splitPoint(data, "write")
}

// splitPoint cuts the length-prefixed (u16) sync point off the front of a frame: the point, which
// aliases the frame, and what follows it. `what` names the frame in the error, wrapping [ErrMalformed].
func splitPoint(data []byte, what string) (point, rest []byte, err error) {
	if len(data) < 2 {
		return nil, nil, fmt.Errorf("%w: truncated %s", ErrMalformed, what)
	}
	n := int(binary.BigEndian.Uint16(data))
	if len(data)-2 < n {
		return nil, nil, fmt.Errorf("%w: %s sync point of %d bytes in a frame of %d", ErrMalformed, what, n, len(data))
	}
	return data[2 : 2+n], data[2+n:], nil
}

// ClaimRequest is the Data of an OpClaimText request, decoded.
type ClaimRequest struct {
	// Point is the file's sync point, the genesis heads; it aliases the frame.
	Point []byte
	// Sum is the SHA-256 of the text the genesis holds.
	Sum [sha256.Size]byte
	// Doc is the documentId of the claimed genesis.
	Doc string
	// Free asks for a discovery's claim: Go also refuses a path it owns (FD-4).
	Free bool
}

// claimFlagFree is bit 0 of the flags byte of an OpClaimText frame.
const claimFlagFree = 1 << 0

// DecodeClaimText parses the Data of OpClaimText:
//
//	len(point) u16 | point | sum [32]byte | flags u8 | len(doc) u8 | doc
//
// flags bit 0 is Free; every other bit is zero. The sync point and the document identity (1 to
// [project.MaxClaimedDoc] bytes of UTF-8) are not empty. It returns an error wrapping
// [ErrMalformed] unless the frame holds exactly that: the bytes come from the webview, which
// relays a peer's document, so nothing is guessed.
func DecodeClaimText(data []byte) (ClaimRequest, error) {
	var c ClaimRequest
	point, rest, err := splitPoint(data, "claim")
	if err != nil {
		return c, err
	}
	if len(point) == 0 || len(rest) < sha256.Size+2 {
		return c, fmt.Errorf("%w: claim of %d bytes with a sync point of %d", ErrMalformed, len(data), len(point))
	}
	c.Point = point
	copy(c.Sum[:], rest)
	rest = rest[sha256.Size:]
	flags := rest[0]
	if flags&^claimFlagFree != 0 {
		return ClaimRequest{}, fmt.Errorf("%w: claim flags %#x", ErrMalformed, flags)
	}
	c.Free = flags&claimFlagFree != 0
	if int(rest[1]) != len(rest)-2 {
		return ClaimRequest{}, fmt.Errorf("%w: claim document of %d bytes in a frame of %d", ErrMalformed, rest[1], len(rest)-2)
	}
	doc, err := claimedDoc(rest[2:])
	if err != nil {
		return ClaimRequest{}, err
	}
	c.Doc = doc
	return c, nil
}

// AdoptRequest is the Data of an OpAdoptInPlace request, decoded.
type AdoptRequest struct {
	// Point is the sync point of the claim, the genesis heads; it aliases the frame.
	Point []byte
	// Sum is the SHA-256 of the text of her file, the genesis' text.
	Sum [sha256.Size]byte
	// AsideSum is the SHA-256 of the text of the suffixed copy the webview read and merged.
	AsideSum [sha256.Size]byte
	// Doc is the documentId of the claimed genesis.
	Doc string
	// Aside is the suffixed path where the document is projected now.
	Aside string
}

// DecodeAdoptInPlace parses the Data of OpAdoptInPlace:
//
//	len(point) u16 | point | sum [32]byte | asideSum [32]byte | len(doc) u8 | doc | aside
//
// aside is the rest of the frame, a path ([project.ValidatePath] judges it). The sync point, the
// document identity (1 to [project.MaxClaimedDoc] bytes of UTF-8) and the path are not empty. It
// returns an error wrapping [ErrMalformed] unless the frame holds exactly that.
func DecodeAdoptInPlace(data []byte) (AdoptRequest, error) {
	var a AdoptRequest
	point, rest, err := splitPoint(data, "adoption")
	if err != nil {
		return a, err
	}
	if len(point) == 0 || len(rest) < 2*sha256.Size+2 {
		return a, fmt.Errorf("%w: adoption of %d bytes with a sync point of %d", ErrMalformed, len(data), len(point))
	}
	a.Point = point
	copy(a.Sum[:], rest)
	copy(a.AsideSum[:], rest[sha256.Size:])
	rest = rest[2*sha256.Size:]
	d := int(rest[0])
	if len(rest) < 1+d+1 {
		return AdoptRequest{}, fmt.Errorf("%w: adoption document of %d bytes in a frame of %d", ErrMalformed, d, len(rest)-1)
	}
	doc, err := claimedDoc(rest[1 : 1+d])
	if err != nil {
		return AdoptRequest{}, err
	}
	aside := rest[1+d:]
	if !utf8.Valid(aside) {
		return AdoptRequest{}, fmt.Errorf("%w: adoption path is not UTF-8", ErrMalformed)
	}
	a.Doc, a.Aside = doc, string(aside)
	return a, nil
}

// claimedDoc checks the identity of a claimed document: 1 to [project.MaxClaimedDoc] bytes of UTF-8.
func claimedDoc(b []byte) (string, error) {
	if len(b) == 0 || len(b) > project.MaxClaimedDoc || !utf8.Valid(b) {
		return "", fmt.Errorf("%w: claimed document of %d bytes", ErrMalformed, len(b))
	}
	return string(b), nil
}

// DecodeClaimedDoc parses the Data of OpMarkNodeWritten: the documentId of the claimed document,
// and nothing else.
func DecodeClaimedDoc(data []byte) (string, error) { return claimedDoc(data) }

// DecodeSettleClaim parses the Data of OpSettleClaim: the outcome (u8, one of the
// [project.SettleOutcome] values) then the documentId of the claimed document.
func DecodeSettleClaim(data []byte) (project.SettleOutcome, string, error) {
	if len(data) < 1 {
		return 0, "", fmt.Errorf("%w: truncated settlement", ErrMalformed)
	}
	outcome := project.SettleOutcome(data[0])
	if outcome < project.SettleAttested || outcome > project.SettleTaken {
		return 0, "", fmt.Errorf("%w: settlement outcome %d", ErrMalformed, data[0])
	}
	doc, err := claimedDoc(data[1:])
	if err != nil {
		return 0, "", err
	}
	return outcome, doc, nil
}

// OptOutAction is the Data of an OpSetOptOut request, decoded.
type OptOutAction struct {
	// Set is true to set the rule, false to lift it.
	Set bool
	// Folder is true for the folder Key and everything under it, false for the file Key.
	Folder bool
}

// The bits of the one byte of an OpSetOptOut request.
const (
	optOutSet    = 1 << 0
	optOutFolder = 1 << 1
)

// DecodeSetOptOut parses the Data of OpSetOptOut: one byte, bit 0 set (else lift) and bit 1
// folder (else file), every other bit zero. It returns an error wrapping [ErrMalformed] for
// anything else.
func DecodeSetOptOut(data []byte) (OptOutAction, error) {
	if len(data) != 1 || data[0]&^(optOutSet|optOutFolder) != 0 {
		return OptOutAction{}, fmt.Errorf("%w: opt-out of %d bytes", ErrMalformed, len(data))
	}
	return OptOutAction{Set: data[0]&optOutSet != 0, Folder: data[0]&optOutFolder != 0}, nil
}

// DecodeLiftPreview parses the Data of OpLiftPreview, one byte: the folder bit of [DecodeSetOptOut] alone.
func DecodeLiftPreview(data []byte) (folder bool, err error) {
	if len(data) != 1 || data[0]&^optOutFolder != 0 {
		return false, fmt.Errorf("%w: lift preview of %d bytes", ErrMalformed, len(data))
	}
	return data[0] == optOutFolder, nil
}

// DecodeWriteBack parses the Data of OpWriteBack: the SHA-256 of the text read, then the text to
// write (UTF-8, checked by the project). text aliases data.
func DecodeWriteBack(data []byte) (readSum [sha256.Size]byte, text []byte, err error) {
	if len(data) < sha256.Size {
		return readSum, nil, fmt.Errorf("%w: write-back of %d bytes", ErrMalformed, len(data))
	}
	copy(readSum[:], data)
	return readSum, data[sha256.Size:], nil
}

// The flag bits of a claim in an OpPendingClaims response.
const (
	pendingWritten = 1 << 0 // the « node written » mark
	pendingReplace = 1 << 1 // a replacement of a blob node's `content`
	pendingIfBase  = 1 << 2 // the replacement writes `content` only over its base, which follows the path (BN-11)
)

// EncodePendingClaims serializes claims as the payload of an OpPendingClaims response:
//
//	count u32 | count × (flags u8 | len(doc) u8 | doc | len(path) u16 | path [| base 32 bytes])
//
// flags bit 0 is the « node written » mark ([pendingWritten]), bit 1 a replacement of a blob node's `content`
// ([pendingReplace]), bit 2 a replacement published from the path whose write of `content` is only over the base
// that follows the path ([pendingIfBase], BN-11). It returns an error wrapping [ErrMalformed] if a claim is invalid or the result would not fit a
// frame.
func EncodePendingClaims(claims []project.PendingClaim) ([]byte, error) {
	size := 4
	for _, c := range claims {
		if len(c.Doc) == 0 || len(c.Doc) > project.MaxClaimedDoc || c.Path == "" || len(c.Path) > math.MaxUint16 {
			return nil, fmt.Errorf("%w: pending claim of %q", ErrMalformed, c.Path)
		}
		size += 1 + 1 + len(c.Doc) + 2 + len(c.Path)
		if c.OnlyIfBase {
			size += len(c.Base)
		}
	}
	if size > maxStoreWire-respHeaderLen {
		return nil, fmt.Errorf("%w: %d pending claims in %d bytes", ErrMalformed, len(claims), size)
	}
	b := make([]byte, 0, size)
	b = binary.BigEndian.AppendUint32(b, uint32(len(claims))) // #nosec G115 -- size bounds the count.
	for _, c := range claims {
		var flags byte
		if c.NodeWritten {
			flags |= pendingWritten
		}
		if c.Replace {
			flags |= pendingReplace
		}
		if c.OnlyIfBase {
			flags |= pendingIfBase
		}
		b = append(b, flags, byte(len(c.Doc))) // #nosec G115 -- checked ≤ MaxClaimedDoc.
		b = append(b, c.Doc...)
		b = binary.BigEndian.AppendUint16(b, uint16(len(c.Path))) // #nosec G115 -- checked ≤ MaxUint16.
		b = append(b, c.Path...)
		if c.OnlyIfBase {
			b = append(b, c.Base[:]...)
		}
	}
	return b, nil
}

// DecodeSetAside parses the Data of OpSetAside, framed as OpClaimText's: the
// tag's length (u16), the tag, then the 32-byte SHA-256 of the text. tag
// aliases data; the project validates the name it makes.
func DecodeSetAside(data []byte) (tag []byte, sum [sha256.Size]byte, err error) {
	return decodeWithSum(data, "set aside")
}

// decodeWithSum parses a u16-length-prefixed field that is not empty followed
// by a 32-byte SHA-256, and nothing else.
func decodeWithSum(data []byte, what string) (field []byte, sum [sha256.Size]byte, err error) {
	field, rest, err := splitPoint(data, what)
	if err != nil {
		return nil, sum, err
	}
	if len(field) == 0 || len(rest) != sha256.Size {
		return nil, sum, fmt.Errorf("%w: %s of %d bytes with a field of %d", ErrMalformed, what, len(data), len(field))
	}
	copy(sum[:], rest)
	return field, sum, nil
}

// EncodeAside builds the payload of an OpSetAside response: the outcome byte,
// then the aside name.
func EncodeAside(outcome project.AsideOutcome, name string) []byte {
	return append([]byte{byte(outcome)}, name...)
}

// setTree runs OpTree.
func (s *StoreServer) setTree(data []byte) ([]byte, error) {
	entries, err := DecodeTree(data)
	if err != nil {
		return nil, err
	}
	rejected, err := s.tree.SetTree(entries)
	if err != nil {
		return nil, err
	}
	if len(rejected) > 0 {
		s.report(slog.LevelWarn, "store stream: tree entries refused", "rejected", len(rejected), "of", len(entries))
	}
	return EncodeTreeResult(rejected), nil
}

// setReferenced runs OpReferenced.
func (s *StoreServer) setReferenced(data []byte) error {
	hashes, err := DecodeReferenced(data)
	if err != nil {
		return err
	}
	return s.tree.SetReferenced(hashes)
}

// listFiles runs OpListFiles.
func (s *StoreServer) listFiles() ([]byte, error) {
	files, err := s.projection.List()
	if err != nil {
		return nil, err
	}
	return EncodeFileList(files)
}

// fileInfo runs OpFileInfo, for an owned file or any other listed file of the
// project, which it reports as not owned.
func (s *StoreServer) fileInfo(rel string) ([]byte, error) {
	t, err := s.projection.ReadText(rel)
	owned := err == nil
	if errors.Is(err, project.ErrNotOwned) {
		t, err = s.projection.ReadProjectText(rel)
	}
	if err != nil {
		return nil, err
	}
	info := InfoOf(t)
	info.Owned = owned
	return EncodeFileInfo(info), nil
}

// loadRange runs OpLoadRange. Entries that could not be recovered are left
// out and logged; the rest are returned.
func (s *StoreServer) loadRange(prefix []string) ([]byte, error) {
	entries, err := s.kv.LoadRange(prefix)
	if err != nil && !errors.Is(err, store.ErrCorrupt) {
		return nil, err
	}
	if err != nil {
		s.report(slog.LevelWarn, "store stream: unrecoverable values left out of a range", "prefix", prefix)
	}
	return EncodeRange(entries)
}

// refusedReason says which [RefusedReason] err is, or 0.
func refusedReason(err error) RefusedReason {
	switch {
	case errors.Is(err, project.ErrOwned), errors.Is(err, project.ErrNotHeld):
		return RefusedOwned
	case errors.Is(err, project.ErrOptedOut):
		return RefusedOptedOut
	case errors.Is(err, project.ErrRetired):
		return RefusedRetired
	case errors.Is(err, project.ErrClaimInFlight):
		return RefusedInFlight
	case errors.Is(err, project.ErrShared):
		return RefusedShared
	case errors.Is(err, project.ErrNoClaim):
		return RefusedNoClaim
	case errors.Is(err, ErrProjectQuota):
		return RefusedQuota
	case errors.Is(err, project.ErrUndoRefused):
		return RefusedUndo
	}
	return 0
}

// respond maps err to a status. Messages carry no document bytes.
func (s *StoreServer) respond(req StoreRequest, payload []byte, err error) StoreResponse {
	switch {
	case err == nil:
		return StoreResponse{ID: req.ID, Status: StatusOK, Payload: payload}
	case errors.Is(err, project.ErrNoSafeReplace):
		// Never an outside edit: the webview would read, merge and write again, forever. Its own code
		// raises the file's banner, and the webview does not write it again until the document changes.
		s.report(slog.LevelWarn, "store stream: the project folder cannot take a write safely",
			"op", req.Op, "key", req.Key, "err", err)
		return StoreResponse{ID: req.ID, Status: StatusError, Payload: []byte(i18n.CodeUnsafeFolder)}
	case errors.Is(err, project.ErrLeaseLost):
		// Never an outside edit either (OI3 gives it its message).
		s.report(slog.LevelError, "store stream: the project folder refused a projection write",
			"op", req.Op, "key", req.Key, "err", err)
		return StoreResponse{ID: req.ID, Status: StatusError, Payload: []byte(i18n.CodeInternal)}
	case errors.Is(err, store.ErrNotFound), errors.Is(err, fs.ErrNotExist), errors.Is(err, iblob.ErrNotFound):
		return StoreResponse{ID: req.ID, Status: StatusNotFound}
	case errors.Is(err, store.ErrCorrupt):
		s.report(slog.LevelWarn, "store stream: corrupt value", "op", req.Op, "key", req.Key)
		return StoreResponse{ID: req.ID, Status: StatusCorrupt}
	case errors.Is(err, project.ErrBinary):
		return StoreResponse{ID: req.ID, Status: StatusBinary}
	case errors.Is(err, project.ErrExternalEdit):
		return StoreResponse{ID: req.ID, Status: StatusEditedOutside}
	case errors.Is(err, ErrMalformed):
		return StoreResponse{ID: req.ID, Status: StatusError, Payload: []byte(i18n.CodeMalformed)}
	case refusedReason(err) != 0:
		return StoreResponse{ID: req.ID, Status: StatusRefused, Payload: []byte{byte(refusedReason(err))}}
	case errors.Is(err, syscall.ENOSPC):
		return StoreResponse{ID: req.ID, Status: StatusError, Payload: []byte(i18n.CodeDiskFull)}
	}
	if tl, ok := errors.AsType[*TooLargeError](err); ok {
		return StoreResponse{ID: req.ID, Status: StatusTooLarge, Payload: binary.BigEndian.AppendUint64(nil, uint64(max(tl.Limit, 0)))} // #nosec G115 -- clamped.
	}
	if bad, ok := errors.AsType[*project.InvalidUTF8Error](err); ok {
		line := binary.BigEndian.AppendUint32(nil, uint32(min(bad.Line, math.MaxUint32))) // #nosec G115 -- clamped.
		return StoreResponse{ID: req.ID, Status: StatusInvalidText, Payload: line}
	}
	// The text stays in the log: the webview gets a code and writes the reason itself (I18N1-b rule L-9).
	s.report(slog.LevelWarn, "store stream: request failed", "op", req.Op, "key", req.Key, "err", err)
	return StoreResponse{ID: req.ID, Status: StatusError, Payload: []byte(i18n.CodeInternal)}
}

// claimBlobLen is the Data of OpClaimBlob: a node id (16), a hash (32) and a size (u64).
const claimBlobLen = 16 + HashSize + 8

// DecodeClaimBlob parses the Data of OpClaimBlob (FO-6): the node id and the content it claims. Data of another length,
// or a size over 2^53 - 1, wraps [ErrMalformed].
func DecodeClaimBlob(data []byte) (node string, c blob.Content, err error) {
	if len(data) != claimBlobLen {
		return "", blob.Content{}, fmt.Errorf("%w: claim blob of %d bytes", ErrMalformed, len(data))
	}
	size := binary.BigEndian.Uint64(data[claimBlobLen-8:])
	if size > blob.MaxContentSize {
		return "", blob.Content{}, fmt.Errorf("%w: claim blob of size %d", ErrMalformed, size)
	}
	return hex.EncodeToString(data[:16]), blob.Content{Hash: blob.Hash(data[16 : 16+HashSize]), Size: int64(size)}, nil
}
