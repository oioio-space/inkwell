// Package identity holds the per-machine identity: an Ed25519 device key and
// the ML-DSA-65 key bound to it, persisted under an [os.Root];
// domain-separated signatures, classical (v1) and composite (sigalg 2,
// protocol spec §3.5); and a short human-comparable fingerprint made of four
// BIP39 words.
//
// The private keys never leave this package, except the Ed25519 key through
// [Device.Libp2pKey], whose only legitimate consumer is the transport.
package identity

import (
	"cmp"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"slices"
	"strings"
	"unicode"

	"github.com/oioio-space/inkwell/protocol/linkproof"
	"github.com/oioio-space/inkwell/protocol/sig"
)

const (
	keyFile      = "device.key"
	mldsaKeyFile = "device-mldsa.key"
	pemType      = "PRIVATE KEY"

	maxMachineNameRunes = 40
	fallbackMachineName = "machine"
	maxKeyFileBytes     = 4 << 10
)

// Device is the identity of this machine. The zero value is unusable; obtain
// one with [LoadOrCreate].
type Device struct {
	priv ed25519.PrivateKey
	ml   *mldsa.PrivateKey
}

// keyKind describes one key file: how to generate its key and how to accept a
// parsed PKCS#8 key as that kind.
type keyKind[K any] struct {
	name     string
	generate func() (K, error)
	accept   func(any) (K, bool)
}

var (
	ed25519Kind = keyKind[ed25519.PrivateKey]{
		name: keyFile,
		generate: func() (ed25519.PrivateKey, error) {
			_, priv, err := ed25519.GenerateKey(rand.Reader)
			return priv, err
		},
		accept: func(k any) (ed25519.PrivateKey, bool) {
			priv, ok := k.(ed25519.PrivateKey)
			return priv, ok
		},
	}
	// mldsaKind is the device's ML-DSA-65 key (FIPS 204, category 3), stored
	// as PKCS#8 in seed form (RFC 9881).
	mldsaKind = keyKind[*mldsa.PrivateKey]{
		name:     mldsaKeyFile,
		generate: func() (*mldsa.PrivateKey, error) { return mldsa.GenerateKey(mldsa.MLDSA65()) },
		accept: func(k any) (*mldsa.PrivateKey, bool) {
			priv, ok := k.(*mldsa.PrivateKey)
			if !ok || priv.PublicKey().Parameters() != mldsa.MLDSA65() {
				return nil, false
			}
			return priv, true
		},
	}
)

// LoadOrCreate loads the device keys from "device.key" (Ed25519) and
// "device-mldsa.key" (ML-DSA-65) in dir, creating each one (PEM PKCS#8, mode
// 0o600) when absent: a device made before the ML-DSA key existed keeps its
// Ed25519 identity and gains one. It refuses a key file that does not parse
// as its kind, is readable by group or others, or escapes dir through a
// symbolic link, and never replaces a key file it refuses: the ML-DSA key is
// bound to the device in every project's member list.
func LoadOrCreate(dir *os.Root) (*Device, error) {
	priv, err := loadOrCreate(dir, ed25519Kind)
	if err != nil {
		return nil, err
	}
	ml, err := loadOrCreate(dir, mldsaKind)
	if err != nil {
		return nil, err
	}
	return &Device{priv: priv, ml: ml}, nil
}

func loadOrCreate[K any](dir *os.Root, kind keyKind[K]) (K, error) {
	k, err := load(dir, kind)
	if errors.Is(err, fs.ErrNotExist) {
		return create(dir, kind)
	}
	return k, err
}

func load[K any](dir *os.Root, kind keyKind[K]) (K, error) {
	var zero K
	name := kind.name
	f, err := dir.Open(name)
	if err != nil {
		return zero, fmt.Errorf("identity: open %s: %w", name, err)
	}
	defer func() { _ = f.Close() }() // read-only handle

	info, err := f.Stat()
	if err != nil {
		return zero, fmt.Errorf("identity: stat %s: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return zero, fmt.Errorf("identity: %s is not a regular file", name)
	}
	// Windows has no Unix permission bits: Go reports a synthetic 0o666 (or
	// 0o444) for every file, so the check would always reject a valid key.
	// There the key is protected by the profile directory's ACL instead.
	if perm := info.Mode().Perm(); runtime.GOOS != "windows" && perm&0o077 != 0 {
		return zero, fmt.Errorf("identity: %s has mode %04o, want 0600: readable by group or others", name, perm)
	}
	if info.Size() > maxKeyFileBytes {
		return zero, fmt.Errorf("identity: %s is too large", name)
	}

	buf := make([]byte, info.Size())
	if _, err := f.ReadAt(buf, 0); err != nil {
		return zero, fmt.Errorf("identity: read %s: %w", name, err)
	}
	block, _ := pem.Decode(buf)
	if block == nil || block.Type != pemType {
		return zero, fmt.Errorf("identity: %s is not a PEM %q block", name, pemType)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return zero, fmt.Errorf("identity: parse %s: %w", name, err)
	}
	k, ok := kind.accept(parsed)
	if !ok {
		return zero, fmt.Errorf("identity: %s holds a %T of the wrong kind", name, parsed)
	}
	return k, nil
}

func create[K any](dir *os.Root, kind keyKind[K]) (K, error) {
	var zero K
	k, err := kind.generate()
	if err != nil {
		return zero, fmt.Errorf("identity: generate %s: %w", kind.name, err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return zero, fmt.Errorf("identity: marshal %s: %w", kind.name, err)
	}
	data := pem.EncodeToMemory(&pem.Block{Type: pemType, Bytes: der})

	err = install(dir, kind.name, data)
	if errors.Is(err, fs.ErrExist) {
		// Another process created the key first: its key wins, ours is dropped.
		return load(dir, kind)
	}
	if err != nil {
		return zero, err
	}
	return k, nil
}

// install publishes data as name if and only if no such file exists,
// returning an error wrapping [fs.ErrExist] otherwise. The content is written
// and synced to a uniquely named temporary file first, then hard-linked to
// the final name: link(2) fails atomically when the target exists (unlike
// rename, which silently replaces it) and the key becomes visible only when
// complete, so no reader or concurrent creator ever sees a partial or
// overwritten key. The temporary name is removed in all cases.
func install(dir *os.Root, name string, data []byte) (err error) {
	tmp := name + "." + rand.Text() + ".tmp"
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("identity: create %s: %w", tmp, err)
	}
	defer func() {
		if rmErr := dir.Remove(tmp); rmErr != nil && err == nil {
			err = fmt.Errorf("identity: remove %s: %w", tmp, rmErr)
		}
	}()
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("identity: write %s: %w", tmp, err)
	}
	if err = dir.Link(tmp, name); err != nil {
		return fmt.Errorf("identity: install %s: %w", name, err)
	}
	return syncDir(dir)
}

// syncDir flushes the directory entry of the new key. Windows cannot fsync a
// directory handle, and NTFS journals metadata, so it is skipped there.
func syncDir(dir *os.Root) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := dir.Open(".")
	if err != nil {
		return fmt.Errorf("identity: open directory: %w", err)
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("identity: sync directory: %w", err)
	}
	return nil
}

// Public returns the device public key.
func (d *Device) Public() ed25519.PublicKey {
	return d.priv.Public().(ed25519.PublicKey)
}

// Sign signs msg under the domain-separated prefix "inkwell/<domain>/v1\x00",
// so a signature made for one purpose never verifies for another. Verifiers
// must apply the same prefix. domain must not contain '/' or NUL.
func (d *Device) Sign(domain string, msg []byte) []byte {
	prefix := "inkwell/" + domain + "/v1\x00"
	buf := make([]byte, 0, len(prefix)+len(msg))
	buf = append(buf, prefix...)
	buf = append(buf, msg...)
	return ed25519.Sign(d.priv, buf)
}

// CompositePublic returns the device's composite public key of protocol spec
// §3.5: its ML-DSA-65 public key, then its Ed25519 identity key.
func (d *Device) CompositePublic() []byte {
	return sig.CompositePublicKey(d.ml.PublicKey(), d.Public())
}

// MLDSAPublicKey returns the device's ML-DSA-65 public key (protocol spec §3.5): the key its admissions carry and
// its link proof proves, the first half of [Device.CompositePublic].
func (d *Device) MLDSAPublicKey() []byte {
	return d.ml.PublicKey().Bytes()
}

// SignComposite signs msg in domain with the composite ML-DSA-65 + Ed25519
// algorithm (sigalg 2, protocol spec §3.5), returning the sigalg byte to
// write before the signature. domain must not contain '/' or NUL.
func (d *Device) SignComposite(domain string, msg []byte) (sigalg byte, s []byte, err error) {
	s, err = sig.SignComposite(d.ml, d.priv, domain, msg)
	if err != nil {
		return 0, nil, fmt.Errorf("identity: %w", err)
	}
	return sig.SigalgComposite, s, nil
}

// LinkProof returns the device's link proof as the end of TLS role role of the
// connection b (protocol spec §8.8.1): its ML-DSA-65 key and the composite
// signature binding that role, the connection's channel binding and both TLS
// identities. b's identity for role must be the device's Ed25519 key.
func (d *Device) LinkProof(role linkproof.Role, b linkproof.Binding) ([]byte, error) {
	p, err := linkproof.Sign(d.ml, d.priv, role, b)
	if err != nil {
		return nil, fmt.Errorf("identity: %w", err)
	}
	return p, nil
}

// Libp2pKey returns a copy of the private key. Its only legitimate use is to
// build the transport node; never log, store or transmit it.
func (d *Device) Libp2pKey() ed25519.PrivateKey {
	return slices.Clone(d.priv)
}

// MachineName returns the host name stripped of control and unusual
// characters and truncated to 40 runes. It never returns an empty string.
func MachineName() string {
	host, _ := os.Hostname()
	return sanitizeMachineName(host)
}

func sanitizeMachineName(s string) string { return cmp.Or(CleanName(s), fallbackMachineName) }

// CleanName makes s safe to display as a name: it keeps only letters, digits
// and " -_.[]", which drops control characters, bidirectional overrides and
// isolates, zero-width and other invisible format characters; trims spaces;
// and truncates to 40 runes. The result may be empty.
func CleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" -_.[]", r) {
			return r
		}
		return -1
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > maxMachineNameRunes {
		s = strings.TrimSpace(string(r[:maxMachineNameRunes]))
	}
	return s
}
