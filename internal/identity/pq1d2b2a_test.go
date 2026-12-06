package identity_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"slices"
	"testing"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/linkproof"
	"github.com/oioio-space/inkwell/protocol/trust"
)

var _ trust.CompositeSigner = (*identity.Device)(nil)

// Spec §3.5, §8.8.1: the device's ML-DSA-65 public key is 1952 bytes, the first half of its composite key, the same
// after a reload, and the key its link proof proves.
func TestDeviceBoundKey(t *testing.T) {
	root, _ := newRoot(t)
	d := mustLoad(t, root)
	key := d.MLDSAPublicKey()
	if len(key) != protocol.BoundKeyBytes {
		t.Fatalf("MLDSAPublicKey() is %d bytes, want %d", len(key), protocol.BoundKeyBytes)
	}
	if !bytes.Equal(key, d.CompositePublic()[:protocol.BoundKeyBytes]) {
		t.Error("MLDSAPublicKey() is not the first half of CompositePublic()")
	}
	if again := mustLoad(t, root); !bytes.Equal(again.MLDSAPublicKey(), key) {
		t.Error("MLDSAPublicKey() changed after a reload")
	}
	other := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)).Public().(ed25519.PublicKey)
	b := linkproof.Binding{Exporter: bytes.Repeat([]byte{9}, linkproof.ExporterBytes), Client: other, Server: d.Public()}
	proof, err := d.LinkProof(linkproof.Server, b)
	if err != nil {
		t.Fatalf("LinkProof(server) = %v", err)
	}
	proven, err := linkproof.Verify(proof, linkproof.Client, b, linkproof.Expect{Key: key})
	if err != nil || !bytes.Equal(proven, key) {
		t.Errorf("the link proof proves %x… (%v), want the device's ML-DSA key", proven[:min(4, len(proven))], err)
	}
}

// Spec §4.11.2: a device is the composite signer of protocol/trust: its GenesisV3, then an Add it issues, are accepted
// by a replica that receives their bytes only.
func TestDeviceIssuesV3(t *testing.T) {
	r1, _ := newRoot(t)
	r2, _ := newRoot(t)
	host, dev := mustLoad(t, r1), mustLoad(t, r2)
	g, id, err := trust.GenesisV3(host, "book", "automerge:abc")
	if err != nil {
		t.Fatalf("GenesisV3(device) = %v", err)
	}
	l := trust.NewV3(id)
	if err := l.Apply(g); err != nil {
		t.Fatalf("Apply(genesis) = %v", err)
	}
	if _, err := l.IssueWith(host, trust.Op{Kind: trust.OpAdd, Subject: dev.Public(), Role: trust.RoleWriter, Name: "dev", Key: dev.MLDSAPublicKey()}); err != nil {
		t.Fatalf("IssueWith(device, Add) = %v", err)
	}
	replica := trust.NewV3(id)
	for _, op := range l.Since(nil) {
		got, err := trust.Decode(trust.Encode(op))
		if err != nil {
			t.Fatal(err)
		}
		if err := replica.Apply(got); err != nil {
			t.Fatalf("replica Apply(kind %d) = %v", op.Kind, err)
		}
	}
	if !bytes.Equal(replica.BoundKey(host.Public()), host.MLDSAPublicKey()) || !bytes.Equal(replica.BoundKey(dev.Public()), dev.MLDSAPublicKey()) {
		t.Error("the replica does not bind each device to its own ML-DSA key")
	}
	if replica.Role(dev.Public()) != trust.RoleWriter {
		t.Errorf("replica Role(dev) = %v, want writer", replica.Role(dev.Public()))
	}
}

// Spec §8.9.6: the fingerprint v2 is four words of SHA-256("inkwell/fingerprint/v2" || id || key), the same indices in
// French and English; one bit of the id or of the key changes them; a wrong size gives the placeholders.
func TestFingerprintV2(t *testing.T) {
	id := fixedKey()
	key := bytes.Repeat([]byte{0x5a}, protocol.BoundKeyBytes)
	sum := sha256.Sum256(slices.Concat([]byte("inkwell/fingerprint/v2"), id, key))
	for _, lang := range []string{"fr", "en"} {
		got := identity.FingerprintV2(id, key, lang)
		if want := identity.FingerprintV2Words(sum[:], lang); got != want {
			t.Errorf("FingerprintV2(%s) = %q, want the words of the spec's digest %q", lang, got, want)
		}
		if got == identity.InvalidFingerprint {
			t.Errorf("FingerprintV2(%s) is the placeholder", lang)
		}
	}
	fr, en := identity.Wordlist("fr"), identity.Wordlist("en")
	gotFR, gotEN := identity.FingerprintV2(id, key, "fr"), identity.FingerprintV2(id, key, "en")
	for i := range gotFR {
		if slices.Index(fr, gotFR[i]) != slices.Index(en, gotEN[i]) {
			t.Errorf("word %d: fr %q and en %q have different indices", i, gotFR[i], gotEN[i])
		}
	}
	base := identity.FingerprintV2(id, key, "en")
	id2 := slices.Clone(id)
	id2[31] ^= 1
	key2 := slices.Clone(key)
	key2[len(key2)-1] ^= 1
	if identity.FingerprintV2(id2, key, "en") == base {
		t.Error("one bit of the id leaves the words unchanged")
	}
	if identity.FingerprintV2(id, key2, "en") == base {
		t.Error("one bit of the ML-DSA key leaves the words unchanged")
	}
	for name, c := range map[string]struct {
		id  ed25519.PublicKey
		key []byte
	}{"short id": {id[:31], key}, "short key": {id, key[:1951]}, "long key": {id, append(slices.Clone(key), 0)}, "no key": {id, nil}} {
		if got := identity.FingerprintV2(c.id, c.key, "en"); got != identity.InvalidFingerprint {
			t.Errorf("FingerprintV2(%s) = %q, want the placeholders", name, got)
		}
	}
}
