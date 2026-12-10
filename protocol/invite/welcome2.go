// SPDX-License-Identifier: MPL-2.0

package invite

import (
	"bytes"
	"crypto/ed25519"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	transport "github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/trust"
)

const (
	// welcomeHeaderLen is the header of a version 2 Welcome: kind, n u16, total u32 (§8.9.1).
	welcomeHeaderLen = 7
	// opVersionV3 is the version of the hybrid ops a version 2 Welcome carries (§4.11.1).
	opVersionV3 = 3
)

// WelcomeV2 is a host's Welcome on /inkwell/lobby/2.0.0 (§8.9.1): the ops of its hybrid list in causal order, genesis
// first, sent after a header that announces their number n and the sum of their lengths total.
type WelcomeV2 struct {
	ops   []trust.Op
	total int
}

// NewWelcomeV2 takes the Welcome of the hybrid list l as it is now. Its total is known before anything is written, so
// that the host can reserve it (see [Budget]); the ops are encoded again one at a time by [WelcomeV2.Send]. It returns
// [ErrMalformed] for a list that is empty or holds an op that is not of version 3.
func NewWelcomeV2(l *trust.List) (WelcomeV2, error) {
	w := WelcomeV2{ops: l.Since(nil)}
	if len(w.ops) == 0 {
		return WelcomeV2{}, fmt.Errorf("%w: empty list", ErrMalformed)
	}
	for _, op := range w.ops {
		if op.Version != opVersionV3 {
			return WelcomeV2{}, fmt.Errorf("%w: op of version %d in a hybrid Welcome", ErrMalformed, op.Version)
		}
		// A sealed list holds at most maxWelcomeOps ops of at most MaxWelcomeV2ObjectBytes each (trust's limits): n
		// and total are within their bounds by construction.
		w.total += len(trust.Encode(op))
	}
	return w, nil
}

// Total is the sum of the lengths of the Welcome's ops: what a member's Welcome reserves (§8.9.5).
func (w WelcomeV2) Total() int { return w.total }

// Send writes the Welcome to dst: the header, then each op preceded by its length, one at a time, nothing
// materialized in advance (§8.9.5). pace, if not nil, is called once the header is written and after each whole op,
// with the announced total: the host renews its write deadline there to [WelcomeDeadline]. Send returns the bytes of
// ops written, whose unwritten rest a [Grant] refunds; the caller closes its side of the stream after it.
func (w WelcomeV2) Send(dst io.Writer, pace func(total int)) (written int, err error) {
	head := binary.BigEndian.AppendUint16([]byte{byte(ReplyWelcome)}, uint16(len(w.ops))) // #nosec G115 -- at most maxWelcomeOps.
	head = binary.BigEndian.AppendUint32(head, uint32(w.total))                           // #nosec G115 -- at most MaxWelcomeV2Bytes.
	if _, err := dst.Write(head); err != nil {
		return 0, err
	}
	if pace != nil {
		pace(w.total)
	}
	var obj []byte
	for _, op := range w.ops {
		enc := trust.Encode(op)
		obj = binary.BigEndian.AppendUint16(obj[:0], uint16(len(enc))) // #nosec G115 -- at most MaxWelcomeV2ObjectBytes.
		obj = append(obj, enc...)
		n, err := dst.Write(obj)
		written += max(n-2, 0)
		if err != nil {
			return written, err
		}
		if pace != nil {
			pace(w.total)
		}
	}
	return written, nil
}

// Joiner is what the device that joins checks a Welcome against (§8.9.3).
type Joiner struct {
	// Project is the ticket's project for a Redeem; nil for an Ask, whose project is the genesis's.
	Project *trust.ProjectID
	// Public is the joiner's Ed25519 identity.
	Public ed25519.PublicKey
	// Key is the joiner's ML-DSA-65 public key, the one its admission must carry.
	Key []byte
	// Host is the Ed25519 identity that the TLS handshake of the connection carrying the stream authenticated, for an Ask
	// (step 8, §8.9.3); nil for a Redeem, where the ticket's pin holds that part (§8.3) and step 8 does not apply.
	Host ed25519.PublicKey
	// HostKey is the ML-DSA-65 key the host proved on that connection (§8.8.3): the one whose words the person
	// verified (AV-1, §8.9.6), and the one the list must bind Host to. Used with Host.
	HostKey []byte
}

// WelcomeError is a Welcome that does not verify (§8.9.3): the request ends without a new attempt, the stream is
// reset, and the person is told the invitation is not valid.
type WelcomeError struct {
	// Err says why.
	Err error
	// Step is the step of §8.9.3 that failed, 1 to 8: 1 is the header, 2 to 5 an object, 6 to 8 the end.
	Step int
	// Object is the index, from 0, of the object where the reading stopped, for steps 2 to 5.
	Object int
}

func (e *WelcomeError) Error() string {
	switch {
	case e.Step == 1:
		return fmt.Sprintf("invite: welcome header: %v", e.Err)
	case e.Step <= 5:
		return fmt.Sprintf("invite: welcome object %d, step %d: %v", e.Object, e.Step, e.Err)
	}
	return fmt.Sprintf("invite: welcome end, step %d: %v", e.Step, e.Err)
}

func (e *WelcomeError) Unwrap() error { return e.Err }

// Errors of the steps of §8.9.3 that are not a trust error.
var (
	errStreamEnded  = fmt.Errorf("%w: the stream ended", ErrMalformed)
	errDuplicate    = errors.New("invite: op already received")
	errParentLater  = errors.New("invite: a parent of the op was not received before it")
	errOwnKey       = errors.New("invite: the list does not admit the joiner under its key")
	errHost         = errors.New("invite: the list does not make the verified host an admin under the key it proved")
	errTrailingByte = fmt.Errorf("%w: a byte after the last object", ErrMalformed)
)

// ReadWelcomeV2 reads a version 2 Welcome, from its kind byte, from src and verifies it as it arrives, in the order of
// §8.9.3, stopping at the first failure without reading a byte past the failing object. Only a list that passes the
// seven steps (eight for an Ask, whose [Joiner] names the verified host) is returned; a failure is a [*WelcomeError].
// An end of src before the bytes a step needs is a failure of that step; any other read error (a deadline, a reset
// stream, a lost connection) is returned wrapped, as a transport failure (rule IV-5). pace, if not nil, is called once
// the header has passed and as soon as each object's bytes are read, before it is verified, with the announced total:
// the joiner renews its read deadline there to [WelcomeDeadline], so the verification's time is not counted against the
// host.
func ReadWelcomeV2(src io.Reader, j Joiner, pace func(total int)) (*trust.List, error) {
	var head [welcomeHeaderLen]byte
	if err := readFull(src, head[:], 1, 0); err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint16(head[1:3]))
	total := int(binary.BigEndian.Uint32(head[3:7]))
	switch {
	case head[0] != byte(ReplyWelcome):
		return nil, stop(1, 0, fmt.Errorf("%w: reply kind %d", ErrMalformed, head[0]))
	case n < 1 || n > maxWelcomeOps || total < n || total > transport.MaxWelcomeV2Bytes:
		return nil, stop(1, 0, fmt.Errorf("%w: n %d, total %d", ErrMalformed, n, total))
	}
	if pace != nil {
		pace(total)
	}
	var l *trust.List
	var buf []byte
	sum := 0
	for i := range n {
		var lb [2]byte
		if err := readFull(src, lb[:], 2, i); err != nil {
			return nil, err
		}
		size := int(binary.BigEndian.Uint16(lb[:]))
		if size < 1 || size > transport.MaxWelcomeV2ObjectBytes || sum+size > total {
			return nil, stop(2, i, fmt.Errorf("%w: length %d after %d of %d", ErrMalformed, size, sum, total))
		}
		buf = slices.Grow(buf[:0], size)[:size]
		if err := readFull(src, buf, 2, i); err != nil {
			return nil, err
		}
		sum += size
		if pace != nil { // the next object's D_obj runs from the end of this one's bytes, not of its verification
			pace(total)
		}
		op, err := trust.Decode(buf)
		if err == nil && op.Version != opVersionV3 {
			err = fmt.Errorf("%w: op of version %d", ErrMalformed, op.Version)
		}
		if err != nil {
			return nil, stop(3, i, err)
		}
		h := op.Hash()
		if i == 0 {
			if err := checkGenesis(op, h, j.Project); err != nil {
				return nil, stop(4, i, err)
			}
			l = trust.NewV3(trust.ProjectID(h))
		}
		if err := store(l, op, h); err != nil {
			return nil, stop(5, i, err)
		}
	}
	if sum != total {
		return nil, stop(6, n, fmt.Errorf("%w: %d bytes of ops, %d announced", ErrMalformed, sum, total))
	}
	var extra [1]byte
	switch _, err := io.ReadFull(src, extra[:]); {
	case err == nil:
		return nil, stop(6, n, errTrailingByte)
	case !errors.Is(err, io.EOF):
		return nil, fmt.Errorf("invite: welcome: %w", err)
	}
	if err := checkJoiner(l, j, n); err != nil {
		return nil, err
	}
	return l, nil
}

// checkJoiner is steps 7 and 8 of §8.9.3 on the list that was read (n ops): the list admits the joiner under its key,
// and, for an Ask, makes the verified host an admin under the key whose words the person checked (AV-3).
func checkJoiner(l *trust.List, j Joiner, n int) error {
	if !bytes.Equal(l.BoundKey(j.Public), j.Key) || l.Role(j.Public) == 0 {
		return stop(7, n, errOwnKey)
	}
	if j.Host != nil && (len(j.HostKey) == 0 || l.Role(j.Host) != trust.RoleAdmin || !bytes.Equal(l.BoundKey(j.Host), j.HostKey)) {
		return stop(8, n, errHost)
	}
	return nil
}

// readFull fills b from src for step at object i: an end of src before b is full fails the step; another error is
// the transport's, returned wrapped.
func readFull(src io.Reader, b []byte, step, i int) error {
	_, err := io.ReadFull(src, b)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return stop(step, i, errStreamEnded)
	}
	return fmt.Errorf("invite: welcome: %w", err)
}

// stop is the failure of step at object i.
func stop(step, i int, err error) error { return &WelcomeError{Err: err, Step: step, Object: i} }

// checkGenesis is step 4 of §8.9.3: the first op is a genesis and, for a Redeem, its hash is the ticket's project.
func checkGenesis(op trust.Op, h trust.Hash, project *trust.ProjectID) error {
	if op.Kind != trust.OpGenesis {
		return fmt.Errorf("%w: the first op is not a genesis", ErrMalformed)
	}
	if project != nil && trust.ProjectID(h) != *project {
		return fmt.Errorf("%w: the genesis is not the ticket's project", ErrMalformed)
	}
	return nil
}

// store is step 5 of §8.9.3: op, of hash h, is stored by l (§4.1, §4.11.3) on the ops already received, never buffered
// to wait for a parent, and never received twice.
func store(l *trust.List, op trust.Op, h trust.Hash) error {
	if l.Has(h) {
		return errDuplicate
	}
	if slices.ContainsFunc(op.Prev, func(p trust.Hash) bool { return !l.Has(p) }) {
		return errParentLater
	}
	return l.Apply(op)
}

// WelcomeDeadline is when a side of a Welcome cuts its body (§8.9.5, the rules WB-1 and WB-2): D_obj after the last
// whole object (or the header, last then being header), and D_obj + ⌈1000 × total / F⌉ ms after the header, whichever
// comes first. Past it, the side resets the stream: a transport failure. The arithmetic is in int64: 1000 × 16 MiB
// overflows a 32-bit int.
func WelcomeDeadline(header, last time.Time, total int) time.Time {
	const f = transport.LobbyWelcomeFloorRate
	idle := last.Add(transport.LobbyWelcomeObjectTimeout)
	body := header.Add(transport.LobbyWelcomeObjectTimeout + time.Duration((1000*int64(total)+f-1)/f)*time.Millisecond)
	if idle.Before(body) {
		return idle
	}
	return body
}
