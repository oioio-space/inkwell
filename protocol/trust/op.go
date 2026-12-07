// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"unicode/utf8"

	transport "github.com/oioio-space/inkwell/protocol"

	"github.com/oioio-space/inkwell/protocol/sig"
)

// Limits of the canonical encoding. Every byte that comes from a peer is
// hostile, so each field is bounded and the whole op fits MaxOpV3Size.
const (
	// MaxPrev is the largest number of parents an op may name.
	MaxPrev = transport.MaxParents
	// MaxName bounds Op.Name, in bytes.
	MaxName = 128
	// MaxRootURL bounds Op.RootURL, in bytes.
	MaxRootURL = 512

	keyLen = ed25519.PublicKeySize

	domainOp     = "trust-op"
	domainAttest = "attest"
)

// Errors returned by this package. Use [errors.Is] to test them.
var (
	// ErrMalformed marks bytes or fields that violate the canonical encoding.
	ErrMalformed = errors.New("trust: malformed")
	// ErrBadSignature marks a signature that does not verify for this project.
	ErrBadSignature = errors.New("trust: bad signature")
	// ErrWrongProject marks data that belongs to another project.
	ErrWrongProject = errors.New("trust: wrong project")
	// ErrBadLamport marks an op whose Lamport is not 1 + the maximum of its parents.
	ErrBadLamport = errors.New("trust: bad lamport")
	// ErrUnknownAuthor marks an op whose author was never granted admin in its causal past.
	ErrUnknownAuthor = errors.New("trust: unknown author")
	// ErrNotAdmin is returned when a signer without the admin role issues an op.
	ErrNotAdmin = errors.New("trust: signer is not an admin")
	// ErrLastAdmin is returned when the creator would remove or demote itself
	// while no other admin exists.
	ErrLastAdmin = errors.New("trust: would remove the last admin")
	// ErrOutranked is returned when an op targets a key senior to its signer.
	ErrOutranked = errors.New("trust: subject is senior to the signer")
	// ErrSuspended is returned when the signer of an attestation, or of an op
	// to issue, is suspended, and when a device is added to a person one of
	// whose devices is suspended.
	ErrSuspended = errors.New("trust: suspended")
	// ErrNotStanding is returned when an op to issue would be stored but would
	// not stand in the fold, for instance because the frontier is too wide to
	// name all the ops it must see.
	ErrNotStanding = errors.New("trust: the op would have no effect")
	// ErrNotWriter marks an attestation whose signer cannot write.
	ErrNotWriter = errors.New("trust: signer is not a writer")
	// ErrNoGenesis is returned when the list has not received its genesis yet.
	ErrNoGenesis = errors.New("trust: genesis not received")
	// ErrTooManyOps is returned when the list is sealed, or the buffer of ops
	// waiting for their parents is full.
	ErrTooManyOps = errors.New("trust: too many ops")
)

// Role is a member's permission level.
type Role uint8

// The roles, from least to most privileged.
const (
	// RoleReader may read and send comments and cursors.
	RoleReader Role = iota + 1
	// RoleWriter may also edit.
	RoleWriter
	// RoleAdmin may also change the member list.
	RoleAdmin
)

// Valid reports whether r is one of the roles a member can hold.
func (r Role) Valid() bool { return r >= RoleReader && r <= RoleAdmin }

// String returns the role's name, for logs.
func (r Role) String() string {
	switch r {
	case RoleReader:
		return "reader"
	case RoleWriter:
		return "writer"
	case RoleAdmin:
		return "admin"
	default:
		return "none"
	}
}

// Hash is a SHA-256 digest.
type Hash [32]byte

// String returns the hexadecimal form of h.
func (h Hash) String() string { return hex.EncodeToString(h[:]) }

// cmpHash orders hashes bytewise, the order of Prev, Heads and the frontier.
func cmpHash(a, b Hash) int { return bytes.Compare(a[:], b[:]) }

// strictlyAscending reports whether hs is sorted by [cmpHash] without duplicates.
func strictlyAscending(hs []Hash) bool {
	for i := 1; i < len(hs); i++ {
		if cmpHash(hs[i-1], hs[i]) >= 0 {
			return false
		}
	}
	return true
}

// ProjectID identifies a project: the SHA-256 of its canonical Genesis op, so
// it certifies itself.
type ProjectID Hash

// String returns the hexadecimal form of id.
func (id ProjectID) String() string { return Hash(id).String() }

// OpKind says what an [Op] does.
type OpKind uint8

// The op kinds.
const (
	// OpGenesis creates the project; its author becomes the first admin.
	OpGenesis OpKind = iota + 1
	// OpAdd admits Subject with Role.
	OpAdd
	// OpSetRole changes the role of member Subject.
	OpSetRole
	// OpRemove removes Subject.
	OpRemove
	// OpSuspend suspends Subject: its writes are refused until an OpResume.
	// It keeps its role and its rank. Author and Subject differ, and Role,
	// Person and Name are empty.
	OpSuspend
	// OpResume lets a suspended Subject back. Same fields as OpSuspend.
	OpResume
)

// suspension reports whether the op is an OpSuspend or an OpResume. These are
// not role ops: they change neither roles nor ranks.
func (o Op) suspension() bool { return o.Kind == OpSuspend || o.Kind == OpResume }

// Op is one signed entry of the member list's hash-DAG.
type Op struct {
	// Name is the member's display name (Add, SetRole when non-empty) or the
	// project title (Genesis); empty for the other kinds.
	Name string
	// RootURL is the automerge document URL of the project; Genesis only.
	RootURL string
	// Prev is the author's frontier when it wrote the op: the hashes of the
	// ops it had seen and that no other seen op follows. Strictly ascending.
	Prev []Hash
	// Subject is the key the op is about; the author for Genesis.
	Subject ed25519.PublicKey
	// Author signed the op.
	Author ed25519.PublicKey
	// Person groups the devices of one person; the zero value on an Add means
	// "a new person".
	Person Hash
	// Lamport is 0 for Genesis and 1 + the maximum parent Lamport otherwise.
	Lamport uint64
	// Seen and SeenListing are the frontiers a version 3 op carries (§4.11.1), each strictly ascending; empty for a
	// genesis.
	Seen, SeenListing []Hash
	// Key is the subject's ML-DSA-65 public key, carried by a version 3 Genesis or Add (§4.11.2); empty otherwise.
	Key []byte
	// CompositeSig is the composite signature of a version 3 op (§3.5).
	CompositeSig []byte
	// Version is 3, the only version of an op (§4.11).
	Version uint8
	// Sigalg is the signature algorithm of a version 3 op, written second in its encoding: 2 (§3.5).
	Sigalg uint8
	// Kind says what the op does.
	Kind OpKind
	// Role is the role granted by Add and SetRole; RoleAdmin for Genesis.
	Role Role
}

// Hash returns the SHA-256 of the op's canonical encoding.
func (o Op) Hash() Hash { return sha256.Sum256(Encode(o)) }

// valid checks the op's structure against the canonical rules.
func (o Op) valid() error { return o.validate(sig.ValidatePublicKey) }

// validate checks the op's structure against the canonical rules, the
// author's and subject's keys with keyOK ([sig.ValidatePublicKey], which
// [List] memoizes, the keys of a list being few).
func (o Op) validate(keyOK func([]byte) error) error {
	for _, key := range []ed25519.PublicKey{o.Author, o.Subject} {
		if err := keyOK(key); err != nil {
			return fmt.Errorf("%w: %w", ErrMalformed, err)
		}
	}
	if len(o.Name) > MaxName || !utf8.ValidString(o.Name) || len(o.RootURL) > MaxRootURL || !utf8.ValidString(o.RootURL) {
		return fmt.Errorf("%w: text", ErrMalformed)
	}
	if len(o.Prev) > MaxPrev {
		return fmt.Errorf("%w: too many parents", ErrMalformed)
	}
	if !strictlyAscending(o.Prev) {
		return fmt.Errorf("%w: parents not strictly ascending", ErrMalformed)
	}
	switch o.Kind {
	case OpGenesis:
		if !bytes.Equal(o.Author, o.Subject) || o.Role != RoleAdmin || o.Person != (Hash{}) || len(o.Prev) != 0 || o.Lamport != 0 {
			return fmt.Errorf("%w: genesis fields", ErrMalformed)
		}
		return nil
	case OpAdd:
		if !o.Role.Valid() {
			return fmt.Errorf("%w: role", ErrMalformed)
		}
	case OpSetRole:
		if !o.Role.Valid() || o.Person != (Hash{}) {
			return fmt.Errorf("%w: setrole fields", ErrMalformed)
		}
	case OpRemove:
		if o.Role != 0 || o.Person != (Hash{}) || o.Name != "" {
			return fmt.Errorf("%w: remove fields", ErrMalformed)
		}
	case OpSuspend, OpResume:
		if bytes.Equal(o.Author, o.Subject) || o.Role != 0 || o.Person != (Hash{}) || o.Name != "" {
			return fmt.Errorf("%w: suspension fields", ErrMalformed)
		}
	default:
		return fmt.Errorf("%w: kind", ErrMalformed)
	}
	if o.RootURL != "" || len(o.Prev) == 0 || o.Lamport == 0 {
		return fmt.Errorf("%w: non-genesis fields", ErrMalformed)
	}
	return nil
}

func appendKey(b, k []byte) []byte {
	var fixed [keyLen]byte
	copy(fixed[:], k)
	return append(b, fixed[:]...)
}

// Encode returns the canonical binary encoding of o. It is at most MaxOpV3Size
// bytes for a valid op.
func Encode(o Op) []byte { return append(encodeBodyV3(o), o.CompositeSig...) }

// reader is a bounds-checked cursor over hostile bytes; the first failure
// sticks and later reads return zero values.
type reader struct {
	err error
	b   []byte
}

func (r *reader) take(n int) []byte {
	if r.err != nil || n > len(r.b) {
		r.err = fmt.Errorf("%w: truncated", ErrMalformed)
		return nil
	}
	s := r.b[:n:n]
	r.b = r.b[n:]
	return s
}

func (r *reader) u8() byte {
	if s := r.take(1); s != nil {
		return s[0]
	}
	return 0
}

func (r *reader) u16() int {
	if s := r.take(2); s != nil {
		return int(binary.BigEndian.Uint16(s))
	}
	return 0
}

func (r *reader) u64() uint64 {
	if s := r.take(8); s != nil {
		return binary.BigEndian.Uint64(s)
	}
	return 0
}

func (r *reader) str(limit int) string {
	n := r.u16()
	if r.err == nil && n > limit {
		r.err = fmt.Errorf("%w: field too long", ErrMalformed)
		return ""
	}
	return string(r.take(n))
}

func (r *reader) hash() (h Hash) {
	copy(h[:], r.take(len(h)))
	return h
}

// hashes reads n hashes; it returns nil when n is 0 or the reader has failed.
func (r *reader) hashes(n int) []Hash {
	if n == 0 || r.err != nil {
		return nil
	}
	hs := make([]Hash, n)
	for i := range hs {
		hs[i] = r.hash()
	}
	return hs
}

// Decode parses the canonical encoding of an op, version 3 (§4.11.1), the only one: any other version, classical
// included, is [ErrMalformed] and nothing else is read. It is strict: any deviation from the canonical form, including
// trailing bytes, is [ErrMalformed]; an op with an unassigned sigalg is [ErrUnknownSigalg]. The signature is not
// checked; [List.Apply] does.
func Decode(b []byte) (Op, error) {
	if len(b) > MaxOpV3Size {
		return Op{}, fmt.Errorf("%w: too large", ErrMalformed)
	}
	if len(b) == 0 || b[0] != opV3Version {
		return Op{}, versionError("op", b, opV3Version)
	}
	return decodeV3(b)
}

// versionError is the error for an object whose version byte is not the one read (current): [ErrMalformed], and for a version
// above it also [ErrUnknownVersion] (§1.4.2).
func versionError(what string, b []byte, current byte) error {
	if len(b) > 0 && b[0] > current {
		return fmt.Errorf("%w: %s version %d: %w", ErrMalformed, what, b[0], ErrUnknownVersion)
	}
	return fmt.Errorf("%w: %s version", ErrMalformed, what)
}

// Sanctioned reports whether a decoding error is one for which a link drops its peer: malformed, and not merely an
// object of a higher version, which is ignored (§1.4.2).
func Sanctioned(err error) bool {
	return errors.Is(err, ErrMalformed) && !errors.Is(err, ErrUnknownVersion)
}
