package bridge

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/oioio-space/inkwell/internal/i18n"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/store"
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
	maxStoreWire = maxWire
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
	// OpPutBlob stores the project file named by the Key in the blob store
	// and returns its hash and size, as a payload decoded by [DecodeBlobInfo]:
	// how a file added from outside, or replaced on disk, gets a hash.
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
)

// isPathOp reports whether op names a project file by a path in its key.
func isPathOp(op StoreOp) bool {
	switch op {
	case OpWriteProjection, OpReadProjection, OpAcknowledge, OpFileInfo, OpPutBlob, OpWriteProjectionAt, OpReadSyncPoint, OpSetSyncPoint, OpClaimText, OpSetAside:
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
)

// maxStatus is the last status a frame may carry.
const maxStatus = StatusSuperseded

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
	case OpListFiles, OpTree, OpReferenced:
		if len(r.Key) != 0 {
			err = fmt.Errorf("%d components, want 0", len(r.Key))
		}
	case OpWriteProjection, OpReadProjection, OpAcknowledge, OpFileInfo, OpPutBlob, OpWriteProjectionAt, OpReadSyncPoint, OpSetSyncPoint, OpClaimText, OpSetAside:
		err = validPathKey(r.Key)
	default:
		err = fmt.Errorf("op %d", r.Op)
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
	case OpSave, OpWriteProjection, OpWriteProjectionAt, OpSetSyncPoint, OpAcknowledge, OpTree, OpReferenced, OpClaimText, OpSetAside:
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
	// PutBlob stores the project file rel in the blob store. It returns a
	// [*TooLargeError] for a file over the limit of a blob.
	PutBlob(rel string) (hash [HashSize]byte, size int64, err error)
	// ClaimText takes the text file rel into the project (see
	// [project.Project.ClaimText]).
	ClaimText(rel string, sum [sha256.Size]byte, point []byte) error
	// SetAside moves the user's text file rel aside and reports what it did
	// and where (see [project.Project.SetAside]).
	SetAside(rel, tag string, sum [sha256.Size]byte) (project.AsideOutcome, string, error)
}

// StoreServer serves storage requests to the webview over the store stream.
// Create one with [NewStoreServer].
type StoreServer struct {
	kv         KV
	projection Projection
	tree       Tree
	log        *slog.Logger
	mu         sync.Mutex
	cur        *storeSession
	pending    map[string]struct{} // external edits the webview has not acknowledged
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
	return &StoreServer{kv: kv, projection: projection, tree: tree, log: log, pending: map[string]struct{}{}}
}

// UseDrain makes d end this server's streams before a project change (see [Drain]). It is called
// before the first [StoreServer.Serve].
func (s *StoreServer) UseDrain(d *Drain) { s.drain = d }

// NotifyExternal tells the webview that the project file rel was edited
// outside Inkwell. The notice is kept, and sent again to every new connection
// (a page reload), until the webview acknowledges it. It is safe to call from
// any goroutine and matches the callback of [project.Project.Watch].
func (s *StoreServer) NotifyExternal(rel string) {
	s.mu.Lock()
	s.pending[rel] = struct{}{}
	cur := s.cur
	s.mu.Unlock()
	if cur != nil {
		s.send(cur, StoreResponse{Status: StatusExternal, Payload: []byte(rel)})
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
		s.log.Warn("store stream: superseded notice not sent", "err", err)
	}
}

func (s *StoreServer) sendLocked(cur *storeSession, r StoreResponse) {
	if cur.c.Context().Err() != nil {
		return
	}
	b, err := EncodeStoreResponse(r)
	if err != nil {
		s.log.Error("store stream: encode response", "status", r.Status, "err", err)
		return
	}
	if err := cur.c.Send(b); err != nil && cur.c.Context().Err() == nil {
		s.log.Warn("store stream: send to webview", "status", r.Status, "err", err)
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
	s.mu.Unlock()
	for _, rel := range notices {
		s.sendLocked(cur, StoreResponse{Status: StatusExternal, Payload: []byte(rel)})
	}
	cur.unlock()

	for c.Context().Err() == nil {
		b, err := c.Receive()
		if err != nil {
			return
		}
		req, err := DecodeStoreRequest(b)
		if err != nil {
			s.log.Warn("store stream: dropped request", "bytes", len(b), "err", err)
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
	case OpTree, OpReferenced, OpPutBlob, OpClaimText, OpSetAside:
		payload, err = s.handleTree(req)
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
			s.mu.Unlock()
		}
	}
	return payload, err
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
		var (
			point []byte
			sum   [sha256.Size]byte
		)
		if point, sum, err = DecodeClaimText(req.Data); err == nil {
			err = s.tree.ClaimText(rel, sum, point)
		}
	case OpSetAside:
		var (
			tag     []byte
			sum     [sha256.Size]byte
			outcome project.AsideOutcome
			name    string
		)
		if tag, sum, err = DecodeSetAside(req.Data); err == nil {
			if outcome, name, err = s.tree.SetAside(rel, string(tag), sum); err == nil {
				payload = EncodeAside(outcome, name)
			}
		}
	case OpPutBlob:
		var (
			hash [HashSize]byte
			size int64
		)
		if hash, size, err = s.tree.PutBlob(rel); err == nil {
			payload = EncodeBlobInfo(hash, size)
		}
	}
	return payload, err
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
	if len(data) < 2 {
		return nil, nil, fmt.Errorf("%w: truncated write", ErrMalformed)
	}
	n := int(binary.BigEndian.Uint16(data))
	if len(data)-2 < n {
		return nil, nil, fmt.Errorf("%w: sync point of %d bytes in a frame of %d", ErrMalformed, n, len(data))
	}
	return data[2 : 2+n], data[2+n:], nil
}

// DecodeClaimText parses the Data of OpClaimText: the sync point's length
// (u16), the sync point, then the 32-byte SHA-256 of the text. point aliases
// data. It returns an error wrapping [ErrMalformed] unless the frame holds
// exactly that, with a sync point that is not empty: the bytes come from the
// webview, which relays a peer's document, so nothing is guessed.
func DecodeClaimText(data []byte) (point []byte, sum [sha256.Size]byte, err error) {
	return decodeWithSum(data, "claim")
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
	if len(data) < 2 {
		return nil, sum, fmt.Errorf("%w: truncated %s", ErrMalformed, what)
	}
	n := int(binary.BigEndian.Uint16(data))
	if n == 0 || len(data) != 2+n+sha256.Size {
		return nil, sum, fmt.Errorf("%w: %s of %d bytes with a field of %d", ErrMalformed, what, len(data), n)
	}
	copy(sum[:], data[2+n:])
	return data[2 : 2+n], sum, nil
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
		s.log.Warn("store stream: tree entries refused", "rejected", len(rejected), "of", len(entries))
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
		s.log.Warn("store stream: unrecoverable values left out of a range", "prefix", prefix)
	}
	return EncodeRange(entries)
}

// respond maps err to a status. Messages carry no document bytes.
func (s *StoreServer) respond(req StoreRequest, payload []byte, err error) StoreResponse {
	switch {
	case err == nil:
		return StoreResponse{ID: req.ID, Status: StatusOK, Payload: payload}
	case errors.Is(err, store.ErrNotFound), errors.Is(err, fs.ErrNotExist):
		return StoreResponse{ID: req.ID, Status: StatusNotFound}
	case errors.Is(err, store.ErrCorrupt):
		s.log.Warn("store stream: corrupt value", "op", req.Op, "key", req.Key)
		return StoreResponse{ID: req.ID, Status: StatusCorrupt}
	case errors.Is(err, project.ErrBinary):
		return StoreResponse{ID: req.ID, Status: StatusBinary}
	case errors.Is(err, project.ErrExternalEdit):
		return StoreResponse{ID: req.ID, Status: StatusEditedOutside}
	case errors.Is(err, ErrMalformed):
		return StoreResponse{ID: req.ID, Status: StatusError, Payload: []byte(i18n.CodeMalformed)}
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
	s.log.Warn("store stream: request failed", "op", req.Op, "key", req.Key, "err", err)
	return StoreResponse{ID: req.ID, Status: StatusError, Payload: []byte(i18n.CodeInternal)}
}
