// SPDX-License-Identifier: MPL-2.0

package invite

// The invitation by code, version 2 (spec §8.4): the messages carried inside magic-wormhole's phases, the code's
// words, the transcript and the ticket sealed under the joiner's X-Wing key by HPKE in mode_psk. No I/O: the mailbox,
// SPAKE2 and the phases' secretbox live in internal/invite.
//
// Go's crypto/hpke has no PSK mode, so X-Wing (draft-connolly-cfrg-xwing-kem-11, MLKEM768-X25519 of
// draft-ietf-hpke-pq-05) and the RFC 9180 key schedule are built here from crypto/mlkem, crypto/ecdh, crypto/sha3
// and crypto/hkdf; protocol/cmd/vectors checks them against draft-11's vectors, RFC 9180's mode_psk vector and
// crypto/hpke in mode_base.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha3"
	_ "embed" // the PGP word list
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"slices"
	"strings"
	"unicode/utf8"

	"filippo.io/edwards25519"
)

const (
	// AppIDV2 is the magic-wormhole application identifier of the invitation by code, version 2 (spec §20.9).
	AppIDV2 = "inkwell.app/invite/v2"
	// KeyMessageSize is the size of a Key message: tag and X-Wing public key.
	KeyMessageSize = 1 + xwingPublicSize
	// SealedMessageSize is the size of every Sealed message: tag, enc, padded ticket and AES-GCM tag.
	SealedMessageSize = 1 + xwingEncSize + paddedTicket + 16
	// MaxCodeLen bounds an invitation code, in characters.
	MaxCodeLen = 64

	infoLabel       = "inkwell/invite/v2"
	transcriptLabel = "inkwell/invite/v2/transcript"
	pskLabel        = "inkwell/invite/v2/psk"
	pskID           = "inkwell/invite/v2"
	xwingLabel      = "\\.//^\\"
	xwingPublicSize = mlkem.EncapsulationKeySize768 + 32
	xwingEncSize    = mlkem.CiphertextSize768 + 32
	paddedTicket    = 1024
	minTicketText   = 10
	maxVersion      = 1024
	maxPakeBody     = 256
	pakeSize        = 33
	pakeSymmetric   = 0x53
	maxJSONDepth    = 16

	kemXWing   = 0x647A
	kdfSHA256  = 0x0001
	aeadAES256 = 0x0002
	modePSK    = 0x01

	tagKey    = 0x01
	tagSealed = 0x02
	tagDone   = 0x03
	tagAbort  = 0x04
)

// Errors of the invitation by code (spec §8.4.4); [ErrMalformed] marks anything else that is not valid.
var (
	// ErrNeedsUpdate marks a peer of another version of the invitation by code.
	ErrNeedsUpdate = errors.New("invite: the other device needs another version")
	// ErrSealedTicket marks a Sealed message that does not open under this joiner's key, transcript and K.
	ErrSealedTicket = errors.New("invite: the sealed ticket does not open")
)

// AbortReason is why an exchange is abandoned (spec §8.4.2, registry §20.9).
type AbortReason byte

// The reasons of an Abort.
const (
	AbortUpdate  AbortReason = 1
	AbortInvalid AbortReason = 2
)

// EndResult is what ends an exchange: a Done, or an Abort and its reason.
type EndResult int

// The ends of an exchange.
const (
	EndUnknown EndResult = iota
	EndDone
	EndUpdate
	EndInvalid
)

//go:embed pgp-words.txt
var pgpWordsText string

// pgpWords holds, per byte, its even and its odd word (spec §8.4.1).
var pgpWords = func() (w [256][2]string) {
	for i, line := range strings.Split(strings.TrimSuffix(pgpWordsText, "\n"), "\n") {
		f := strings.Fields(line)
		if i > 255 || len(f) != 3 || f[0] != hex.EncodeToString([]byte{byte(i)}) {
			panic("invite: pgp-words.txt line " + line)
		}
		w[i] = [2]string{f[1], f[2]}
	}
	return w
}()

// wordColumn is the column of the code's i-th word: odd (1) for the first and third, even (0) for the second.
func wordColumn(i int) int { return 1 - i%2 }

// NewCode returns the code of nameplate and three bytes: the nameplate and three PGP words.
func NewCode(nameplate string, b [3]byte) string {
	parts := []string{nameplate}
	for i, x := range b {
		parts = append(parts, pgpWords[x][wordColumn(i)])
	}
	return strings.Join(parts, "-")
}

// maxNameplateLen is the longest nameplate whose every code fits MaxCodeLen: MaxCodeLen less the three hyphens and the
// longest word of each of the code's three columns, odd, even, odd (spec §8.4.1); 30 for the list the spec publishes.
var maxNameplateLen = func() int {
	n := MaxCodeLen - 3 // the three hyphens
	for i := range 3 {
		longest := 0
		for _, w := range pgpWords {
			longest = max(longest, len(w[wordColumn(i)]))
		}
		n -= longest
	}
	return n
}()

// CheckNameplate refuses, with ErrMalformed, a nameplate the rendezvous server allocated that is not 1 to
// maxNameplateLen ASCII digits: [NewCode] could make of it a code that [ParseCode], so every joiner, refuses (spec
// §8.4.1). Its error never quotes the nameplate, which is the server's.
func CheckNameplate(nameplate string) error {
	if nameplate == "" || len(nameplate) > maxNameplateLen || strings.Trim(nameplate, "0123456789") != "" {
		return fmt.Errorf("%w: nameplate is not 1 to %d ASCII digits", ErrMalformed, maxNameplateLen)
	}
	return nil
}

// ParseCode reads a code made by [NewCode]: its nameplate and the bytes of its three words.
func ParseCode(code string) (nameplate string, b [3]byte, err error) {
	parts := strings.Split(code, "-")
	if len(code) > MaxCodeLen || len(parts) != 4 || parts[0] == "" || strings.Trim(parts[0], "0123456789") != "" {
		return "", b, fmt.Errorf("%w: not a code of a nameplate and three words", ErrMalformed)
	}
	for i, w := range parts[1:] {
		k := slices.IndexFunc(pgpWords[:], func(p [2]string) bool { return p[wordColumn(i)] == w })
		if k < 0 {
			return "", b, fmt.Errorf("%w: word %d", ErrMalformed, i+1)
		}
		b[i] = byte(k) // #nosec G115 -- 0 <= k < len(pgpWords) == 256
	}
	return parts[0], b, nil
}

// PakeBody is the mailbox body of the pake phase: hex of {"pake_v1": hex(m)}.
func PakeBody(m []byte) string {
	return hex.EncodeToString([]byte(`{"pake_v1":"` + hex.EncodeToString(m) + `"}`))
}

// DecodePakeBody reads the peer's SPAKE2 message from a pake body (spec §8.4.2); own is the message this device sent.
func DecodePakeBody(body string, own []byte) ([]byte, error) {
	if len(body) > maxPakeBody {
		return nil, fmt.Errorf("%w: pake body too long", ErrMalformed)
	}
	raw, err := lowerHex(body)
	if err != nil {
		return nil, err
	}
	v, err := strictJSON(raw)
	if err != nil {
		return nil, err
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: pake is not an object", ErrMalformed)
	}
	s, ok := obj["pake_v1"].(string)
	if !ok {
		return nil, fmt.Errorf("%w: no pake_v1 string", ErrMalformed)
	}
	m, err := lowerHex(s)
	if err != nil {
		return nil, err
	}
	switch {
	case len(m) != pakeSize || m[0] != pakeSymmetric:
		return nil, fmt.Errorf("%w: not a symmetric SPAKE2 message", ErrMalformed)
	case bytes.Equal(m, own):
		return nil, fmt.Errorf("%w: our own SPAKE2 message", ErrMalformed)
	}
	if _, err := new(edwards25519.Point).SetBytes(m[1:]); err != nil {
		return nil, fmt.Errorf("%w: not a point of Ed25519", ErrMalformed)
	}
	return m, nil
}

// lowerHex decodes lowercase hexadecimal only.
func lowerHex(s string) ([]byte, error) {
	if strings.ContainsFunc(s, func(r rune) bool { return (r < '0' || r > '9') && (r < 'a' || r > 'f') }) {
		return nil, fmt.Errorf("%w: not lowercase hex", ErrMalformed)
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("%w: hex", ErrMalformed)
	}
	return b, nil
}

// Transcript is T of spec §8.4.2: the fields in role order, each with a two-byte length.
func Transcript(nameplate, sideHost, sideJoiner string, pakeHost, pakeJoiner, pk []byte) [32]byte {
	b := append([]byte(transcriptLabel), 0)
	for _, f := range [][]byte{[]byte(AppIDV2), []byte(nameplate), []byte(sideHost), []byte(sideJoiner), pakeHost, pakeJoiner, pk} {
		b = binary.BigEndian.AppendUint16(b, uint16(len(f))) // #nosec G115 -- every field is far below 64 KiB.
		b = append(b, f...)
	}
	return sha256.Sum256(b)
}

// VersionMessage is V, the plaintext of the version phase.
func VersionMessage() []byte { return []byte(`{"app_versions":{"inkwell-invite":2}}`) }

// DecodeVersion reads the peer's V (spec §8.4.2): nil for version 2, [ErrNeedsUpdate] for another version,
// [ErrMalformed] for anything that is not such an object.
func DecodeVersion(b []byte) error {
	if len(b) > maxVersion {
		return fmt.Errorf("%w: V too long", ErrMalformed)
	}
	v, err := strictJSON(b)
	if err != nil {
		return err
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: V is not an object", ErrMalformed)
	}
	av, present := obj["app_versions"]
	if !present {
		return fmt.Errorf("%w: no app_versions", ErrNeedsUpdate)
	}
	apps, ok := av.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: app_versions is not an object", ErrMalformed)
	}
	if n, ok := apps["inkwell-invite"].(json.Number); !ok || n.String() != "2" {
		return fmt.Errorf("%w: inkwell-invite is not 2", ErrNeedsUpdate)
	}
	return nil
}

// strictJSON parses one JSON value: valid UTF-8, no duplicate member name, nothing after it, numbers kept as written.
func strictJSON(b []byte) (any, error) {
	if !utf8.Valid(b) {
		return nil, fmt.Errorf("%w: not UTF-8", ErrMalformed)
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	v, err := jsonValue(d, 0)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: bytes after the JSON value", ErrMalformed)
	}
	return v, nil
}

func jsonValue(d *json.Decoder, depth int) (any, error) {
	if depth > maxJSONDepth {
		return nil, fmt.Errorf("%w: JSON too deep", ErrMalformed)
	}
	tok, err := d.Token()
	if err != nil {
		return nil, fmt.Errorf("%w: JSON", ErrMalformed)
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			obj := map[string]any{}
			for d.More() {
				k, err := d.Token()
				name, ok := k.(string)
				if err != nil || !ok {
					return nil, fmt.Errorf("%w: JSON member name", ErrMalformed)
				}
				if _, dup := obj[name]; dup {
					return nil, fmt.Errorf("%w: JSON member repeated", ErrMalformed) // the name is the peer's: never quoted
				}
				if obj[name], err = jsonValue(d, depth+1); err != nil {
					return nil, err
				}
			}
			_, err = d.Token()
			return obj, wrapJSON(err)
		case '[':
			var arr []any
			for d.More() {
				v, err := jsonValue(d, depth+1)
				if err != nil {
					return nil, err
				}
				arr = append(arr, v)
			}
			_, err = d.Token()
			return arr, wrapJSON(err)
		}
		return nil, fmt.Errorf("%w: JSON", ErrMalformed)
	default:
		return t, nil
	}
}

func wrapJSON(err error) error {
	if err != nil {
		return fmt.Errorf("%w: JSON", ErrMalformed)
	}
	return nil
}

// JoinerKey is the joiner's X-Wing key of one exchange.
type JoinerKey struct {
	dk *mlkem.DecapsulationKey768
	x  *ecdh.PrivateKey
	pk []byte
}

// GenerateJoinerKey returns a fresh X-Wing key (spec §8.4.2: a new one for every code).
func GenerateJoinerKey() (*JoinerKey, error) {
	seed := make([]byte, 32)
	if _, err := rand.Read(seed); err != nil {
		return nil, err
	}
	return NewJoinerKey(seed)
}

// NewJoinerKey expands a 32-byte X-Wing seed (draft-11 §5.2): SHAKE256(seed, 96) = ML-KEM d ‖ z ‖ X25519 secret.
func NewJoinerKey(seed []byte) (*JoinerKey, error) {
	if len(seed) != 32 {
		return nil, errors.New("invite: an X-Wing seed is 32 bytes")
	}
	expanded := make([]byte, 96)
	h := sha3.NewSHAKE256()
	_, _ = h.Write(seed)
	_, _ = h.Read(expanded)
	dk, err := mlkem.NewDecapsulationKey768(expanded[:64])
	if err != nil {
		return nil, err
	}
	x, err := ecdh.X25519().NewPrivateKey(expanded[64:])
	if err != nil {
		return nil, err
	}
	return &JoinerKey{dk: dk, x: x, pk: slices.Concat(dk.EncapsulationKey().Bytes(), x.PublicKey().Bytes())}, nil
}

// PublicKey is the serialized X-Wing public key: pk_M ‖ pk_X.
func (k *JoinerKey) PublicKey() []byte { return bytes.Clone(k.pk) }

// KeyMessage is the joiner's phase "0": tag 0x01 and its public key.
func KeyMessage(pk []byte) []byte { return append([]byte{tagKey}, pk...) }

// probe is a fixed X25519 scalar: an exchange with a low-order point gives zero, so ECDH refuses it.
var probe = func() *ecdh.PrivateKey {
	k, err := ecdh.X25519().NewPrivateKey(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		panic(err)
	}
	return k
}()

// fieldP is p = 2^255 - 19.
var fieldP = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 255), big.NewInt(19))

// DecodeKeyMessage reads the joiner's Key and checks its key (spec §8.4.2): ML-KEM's modulus check, a canonical
// X25519 point below p, and not of low order.
func DecodeKeyMessage(b []byte) ([]byte, error) {
	if len(b) != KeyMessageSize || b[0] != tagKey {
		return nil, fmt.Errorf("%w: not a Key message", ErrMalformed)
	}
	pk := b[1:]
	if _, err := mlkem.NewEncapsulationKey768(pk[:mlkem.EncapsulationKeySize768]); err != nil {
		return nil, fmt.Errorf("%w: ML-KEM key", ErrMalformed)
	}
	pkX := pk[mlkem.EncapsulationKeySize768:]
	le := slices.Clone(pkX)
	slices.Reverse(le)
	if new(big.Int).SetBytes(le).Cmp(fieldP) >= 0 {
		return nil, fmt.Errorf("%w: X25519 key not canonical", ErrMalformed)
	}
	peer, err := ecdh.X25519().NewPublicKey(pkX)
	if err == nil {
		_, err = probe.ECDH(peer)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: X25519 key of low order", ErrMalformed)
	}
	return bytes.Clone(pk), nil
}

// psk is the PSK of the seal: HKDF-SHA256(IKM = K, empty salt, info = "inkwell/invite/v2/psk", L = 32).
func psk(k []byte) ([]byte, error) { return hkdf.Key(sha256.New, k, nil, pskLabel, 32) }

// sealKey is RFC 9180 §5.1's key schedule in mode_psk for the suite (X-Wing, HKDF-SHA256, AES-256-GCM).
func sealKey(ss, transcript, k []byte) (cipher.AEAD, []byte, error) {
	p, err := psk(k)
	if err != nil {
		return nil, nil, err
	}
	suite := []byte("HPKE")
	for _, id := range []uint16{kemXWing, kdfSHA256, aeadAES256} {
		suite = binary.BigEndian.AppendUint16(suite, id)
	}
	extract := func(salt []byte, label string, ikm []byte) ([]byte, error) {
		return hkdf.Extract(sha256.New, slices.Concat([]byte("HPKE-v1"), suite, []byte(label), ikm), salt)
	}
	expand := func(prk []byte, label string, info []byte, n int) ([]byte, error) {
		in := slices.Concat(binary.BigEndian.AppendUint16(nil, uint16(n)), []byte("HPKE-v1"), suite, []byte(label), info) // #nosec G115 -- 12 or 32.
		return hkdf.Expand(sha256.New, prk, string(in), n)
	}
	pskIDHash, err := extract(nil, "psk_id_hash", []byte(pskID))
	if err != nil {
		return nil, nil, err
	}
	infoHash, err := extract(nil, "info_hash", slices.Concat([]byte(infoLabel), []byte{0}, transcript))
	if err != nil {
		return nil, nil, err
	}
	ctx := slices.Concat([]byte{modePSK}, pskIDHash, infoHash)
	secret, err := extract(ss, "secret", p)
	if err != nil {
		return nil, nil, err
	}
	key, err := expand(secret, "key", ctx, 32)
	if err != nil {
		return nil, nil, err
	}
	nonce, err := expand(secret, "base_nonce", ctx, 12)
	if err != nil {
		return nil, nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	return gcm, nonce, err
}

func xwingCombine(ssM, ssX, ctX, pkX []byte) []byte {
	h := sha3.New256()
	for _, p := range [][]byte{ssM, ssX, ctX, pkX, []byte(xwingLabel)} {
		_, _ = h.Write(p)
	}
	return h.Sum(nil)
}

// SealTicket is the host's Sealed message (spec §8.4.2): the ticket's text padded to 1024 bytes, sealed by HPKE
// mode_psk to the joiner's key pk (checked by [DecodeKeyMessage]), with T in info and the PSK of K.
func SealTicket(pk, transcript, k []byte, text string) ([]byte, error) {
	if len(text) < minTicketText || len(text) > paddedTicket || strings.IndexByte(text, 0) >= 0 {
		return nil, fmt.Errorf("%w: ticket text", ErrMalformed)
	}
	ek, err := mlkem.NewEncapsulationKey768(pk[:mlkem.EncapsulationKeySize768])
	if err != nil {
		return nil, err
	}
	ssM, ctM := ek.Encapsulate()
	pkX := pk[mlkem.EncapsulationKeySize768:]
	peer, err := ecdh.X25519().NewPublicKey(pkX)
	if err != nil {
		return nil, err
	}
	e, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	ssX, err := e.ECDH(peer)
	if err != nil {
		return nil, err
	}
	ctX := e.PublicKey().Bytes()
	aead, nonce, err := sealKey(xwingCombine(ssM, ssX, ctX, pkX), transcript, k)
	if err != nil {
		return nil, err
	}
	pt := append([]byte(text), make([]byte, paddedTicket-len(text))...)
	return slices.Concat([]byte{tagSealed}, ctM, ctX, aead.Seal(nil, nonce, pt, nil)), nil
}

// OpenSealed opens the host's Sealed message under the joiner's key, T and K, and decodes its ticket, of version 2, the
// only one (spec §8.4.2): [ErrSealedTicket] if it does not open, [ErrMalformed] for its shape, padding or ticket, an
// invitation of another version included.
func OpenSealed(msg []byte, key *JoinerKey, transcript, k []byte) (TicketV2, error) {
	text, err := openSealedText(msg, key, transcript, k)
	if err != nil {
		return TicketV2{}, err
	}
	return ParseTextV2(text)
}

// openSealedText opens the Sealed message msg and returns the ticket's text it carries, its padding checked.
func openSealedText(msg []byte, key *JoinerKey, transcript, k []byte) (string, error) {
	if len(msg) != SealedMessageSize || msg[0] != tagSealed {
		return "", fmt.Errorf("%w: not a Sealed message", ErrMalformed)
	}
	ctM, ctX, ct := msg[1:1+mlkem.CiphertextSize768], msg[1+mlkem.CiphertextSize768:1+xwingEncSize], msg[1+xwingEncSize:]
	ssM, err := key.dk.Decapsulate(ctM)
	if err != nil {
		return "", fmt.Errorf("%w: ML-KEM", ErrSealedTicket)
	}
	peer, err := ecdh.X25519().NewPublicKey(ctX)
	if err != nil {
		return "", fmt.Errorf("%w: X25519", ErrSealedTicket)
	}
	ssX, err := key.x.ECDH(peer)
	if err != nil {
		return "", fmt.Errorf("%w: X25519", ErrSealedTicket)
	}
	aead, nonce, err := sealKey(xwingCombine(ssM, ssX, ctX, key.pk[mlkem.EncapsulationKeySize768:]), transcript, k)
	if err != nil {
		return "", err
	}
	pt, err := aead.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", ErrSealedTicket
	}
	n := bytes.IndexByte(pt, 0)
	if n < 0 {
		n = len(pt)
	}
	if n < minTicketText || slices.ContainsFunc(pt[n:], func(c byte) bool { return c != 0 }) {
		return "", fmt.Errorf("%w: padding", ErrMalformed)
	}
	return string(pt[:n]), nil
}

// DoneMessage is the joiner's phase "1" after it has read the ticket.
func DoneMessage() []byte { return []byte{tagDone} }

// AbortMessage is an Abort with its reason.
func AbortMessage(r AbortReason) []byte { return []byte{tagAbort, byte(r)} }

// DecodeEnd reads a message that ends an exchange (spec §8.4.2): the host reads Done or Abort at the joiner's phase
// "1"; the joiner reads only an Abort at the host's phase "0" (host false).
func DecodeEnd(b []byte, host bool) (EndResult, error) {
	switch {
	case host && len(b) == 1 && b[0] == tagDone:
		return EndDone, nil
	case len(b) == 2 && b[0] == tagAbort && AbortReason(b[1]) == AbortUpdate:
		return EndUpdate, nil
	case len(b) == 2 && b[0] == tagAbort && AbortReason(b[1]) == AbortInvalid:
		return EndInvalid, nil
	}
	return EndUnknown, fmt.Errorf("%w: not an end message", ErrMalformed)
}

// IsAbort reports whether a decrypted phase message is an Abort (any reason, valid or not).
func IsAbort(b []byte) bool { return len(b) > 0 && b[0] == tagAbort }
