package identity_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/linkproof"
	"github.com/oioio-space/inkwell/protocol/sig"
)

const mldsaKeyFile = "device-mldsa.key"

// writeKeyFile stores key as a PEM PKCS#8 "PRIVATE KEY" file of mode 0600, as the identity package does.
func writeKeyFile(t *testing.T, path string, key any) {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mustLoad(t *testing.T, root *os.Root) *identity.Device {
	t.Helper()
	d, err := identity.LoadOrCreate(root)
	if err != nil {
		t.Fatalf("LoadOrCreate() = %v", err)
	}
	return d
}

// Spec §3.5 (composite key), §4.11.2: a new profile gets an ML-DSA-65 key beside its Ed25519 key; the composite public
// key is mldsa_pk || ed25519_pk and survives a reload.
func TestLoadOrCreateMakesMLDSAKey(t *testing.T) {
	root, dir := newRoot(t)
	first := mustLoad(t, root)
	pub := first.CompositePublic()
	if len(pub) != protocol.BoundKeyBytes+ed25519.PublicKeySize {
		t.Fatalf("CompositePublic() has %d bytes, want %d", len(pub), protocol.BoundKeyBytes+ed25519.PublicKeySize)
	}
	if !bytes.Equal(pub[protocol.BoundKeyBytes:], first.Public()) {
		t.Error("CompositePublic() does not end with the Ed25519 identity key")
	}
	if _, err := mldsa.NewPublicKey(mldsa.MLDSA65(), pub[:protocol.BoundKeyBytes]); err != nil {
		t.Errorf("the first half is not an ML-DSA-65 key: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, mldsaKeyFile)); err != nil {
		t.Errorf("stat %s: %v", mldsaKeyFile, err)
	}
	if got := mustLoad(t, root).CompositePublic(); !bytes.Equal(got, pub) {
		t.Error("CompositePublic() changed after a reload")
	}
}

// An existing device (only the Ed25519 device.key of the earlier code) keeps its identity and gains a persisted
// ML-DSA key.
func TestLoadOrCreateAddsMLDSAKeyToExistingDevice(t *testing.T) {
	root, dir := newRoot(t)
	edPub, ed, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	writeKeyFile(t, filepath.Join(dir, "device.key"), ed)
	d := mustLoad(t, root)
	if !bytes.Equal(d.Public(), edPub) {
		t.Fatal("the existing Ed25519 identity was replaced")
	}
	if _, err := os.Stat(filepath.Join(dir, mldsaKeyFile)); err != nil {
		t.Fatalf("no ML-DSA key installed: %v", err)
	}
	again := mustLoad(t, root)
	if !bytes.Equal(again.CompositePublic(), d.CompositePublic()) || !bytes.Equal(again.Public(), edPub) {
		t.Error("the composite key changed after a reload")
	}
}

// Concurrent LoadOrCreate calls, on an empty profile and on an Ed25519-only one, all return the same composite key.
func TestLoadOrCreateConcurrentAgreesOnMLDSAKey(t *testing.T) {
	for _, existing := range []bool{false, true} {
		root, dir := newRoot(t)
		if existing {
			_, ed, err := ed25519.GenerateKey(nil)
			if err != nil {
				t.Fatal(err)
			}
			writeKeyFile(t, filepath.Join(dir, "device.key"), ed)
		}
		const n = 16
		pubs := make([][]byte, n)
		errs := make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				d, err := identity.LoadOrCreate(root)
				if err != nil {
					errs[i] = err
					return
				}
				pubs[i] = d.CompositePublic()
			})
		}
		wg.Wait()
		for i := range n {
			if errs[i] != nil {
				t.Fatalf("existing=%v: LoadOrCreate() #%d = %v", existing, i, errs[i])
			}
			if !bytes.Equal(pubs[i], pubs[0]) {
				t.Errorf("existing=%v: LoadOrCreate() #%d returned another composite key", existing, i)
			}
		}
		if got := mustLoad(t, root).CompositePublic(); !bytes.Equal(got, pubs[0]) {
			t.Errorf("existing=%v: the stored key differs from the one returned", existing)
		}
	}
}

// A creator that finds an ML-DSA key already installed (it lost the race) returns that key, not its own.
func TestCreateMLDSAKeyLosesToExisting(t *testing.T) {
	root, _ := newRoot(t)
	want := mustLoad(t, root).CompositePublic()[:protocol.BoundKeyBytes]
	got, err := identity.CreateMLDSAKey(root)
	if err != nil {
		t.Fatalf("CreateMLDSAKey() = %v", err)
	}
	if !bytes.Equal(got.PublicKey().Bytes(), want) {
		t.Error("CreateMLDSAKey() kept its own key instead of the one installed")
	}
}

// The ML-DSA key file is a PEM "PRIVATE KEY" holding PKCS#8 in seed form (RFC 9881), an ML-DSA-65 key, mode 0600.
func TestMLDSAKeyIsPKCS8Seed(t *testing.T) {
	root, dir := newRoot(t)
	d := mustLoad(t, root)
	path := filepath.Join(dir, mldsaKeyFile)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		t.Fatalf("%s is not one PEM PRIVATE KEY block", mldsaKeyFile)
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	ml, ok := key.(*mldsa.PrivateKey)
	if !ok {
		t.Fatalf("%s holds a %T", mldsaKeyFile, key)
	}
	if ml.PublicKey().Parameters() != mldsa.MLDSA65() {
		t.Errorf("parameters %s, want ML-DSA-65", ml.PublicKey().Parameters())
	}
	if !bytes.Equal(ml.PublicKey().Bytes(), d.CompositePublic()[:protocol.BoundKeyBytes]) {
		t.Error("the stored key is not the device's")
	}
	// Seed form: the 32-byte seed and the algorithm identifier, never the expanded key (thousands of bytes).
	if len(block.Bytes) > 2*mldsa.PrivateKeySize {
		t.Errorf("PKCS#8 of %d bytes: not the seed form", len(block.Bytes))
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Errorf("%s mode = %v, want 0600", mldsaKeyFile, got)
		}
	}
}

// A corrupt ML-DSA key file is an error and stays byte for byte as found: replacing it would change the device's
// bound key (§4.11.2).
func TestMLDSAKeyRefusedNotReplaced(t *testing.T) {
	root, dir := newRoot(t)
	mustLoad(t, root)
	path := filepath.Join(dir, mldsaKeyFile)
	corrupt := []byte("-----BEGIN PRIVATE KEY-----\nnot a key\n-----END PRIVATE KEY-----\n")
	if err := os.WriteFile(path, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := identity.LoadOrCreate(root); err == nil {
		t.Error("LoadOrCreate() with a corrupt ML-DSA key = nil error, want error")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, corrupt) {
		t.Errorf("the corrupt key file was changed: %q, %v", got, err)
	}
}

// A group- or other-readable ML-DSA key file is refused.
func TestMLDSAKeyRefusesLoosePermissions(t *testing.T) {
	for _, mode := range []os.FileMode{0o640, 0o604, 0o644} {
		root, dir := newRoot(t)
		mustLoad(t, root)
		if err := os.Chmod(filepath.Join(dir, mldsaKeyFile), mode); err != nil {
			t.Fatal(err)
		}
		if _, err := identity.LoadOrCreate(root); err == nil {
			t.Errorf("LoadOrCreate() with %s mode %v = nil error, want error", mldsaKeyFile, mode)
		}
	}
}

// An Ed25519 key, or an ML-DSA key of another parameter set, in the ML-DSA key file is refused (§3.5: ML-DSA-65).
func TestMLDSAKeyRefusesOtherKeys(t *testing.T) {
	_, ed, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	ml44, err := mldsa.GenerateKey(mldsa.MLDSA44())
	if err != nil {
		t.Fatal(err)
	}
	ml87, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		t.Fatal(err)
	}
	for name, key := range map[string]any{"Ed25519": ed, "ML-DSA-44": ml44, "ML-DSA-87": ml87} {
		root, dir := newRoot(t)
		mustLoad(t, root)
		writeKeyFile(t, filepath.Join(dir, mldsaKeyFile), key)
		if _, err := identity.LoadOrCreate(root); err == nil {
			t.Errorf("LoadOrCreate() with an %s key in %s = nil error, want error", name, mldsaKeyFile)
		}
	}
}

// Spec §3.5: the device signs (domain, msg) with sigalg 2, verified by protocol/sig under its composite key in that
// domain only.
func TestDeviceSignCompositeVerifies(t *testing.T) {
	root, _ := newRoot(t)
	d := mustLoad(t, root)
	msg := []byte("project || op")
	alg, s, err := d.SignComposite("trust-op", msg)
	if err != nil {
		t.Fatalf("SignComposite() = %v", err)
	}
	if alg != sig.SigalgComposite {
		t.Errorf("sigalg %d, want %d", alg, sig.SigalgComposite)
	}
	if err := sig.VerifyComposite(d.CompositePublic(), "trust-op", msg, s); err != nil {
		t.Errorf("VerifyComposite in its domain: %v", err)
	}
	if sig.VerifyComposite(d.CompositePublic(), "attest", msg, s) == nil {
		t.Error("the signature verifies in another domain")
	}
}

// Spec §8.8.1: the device's link proof for a role and a connection verifies at the other end of that connection, and
// the key it proves is the ML-DSA-65 half of the device's composite public key.
func TestDeviceLinkProof(t *testing.T) {
	root, _ := newRoot(t)
	d := mustLoad(t, root)
	other := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)).Public().(ed25519.PublicKey)
	b := linkproof.Binding{Exporter: bytes.Repeat([]byte{7}, linkproof.ExporterBytes), Client: d.Public(), Server: other}
	proof, err := d.LinkProof(linkproof.Client, b)
	if err != nil {
		t.Fatalf("LinkProof(client) = %v", err)
	}
	key, err := linkproof.Verify(proof, linkproof.Server, b, linkproof.Expect{})
	if err != nil {
		t.Fatalf("Verify at the server = %v", err)
	}
	if want := d.CompositePublic()[:len(key)]; !bytes.Equal(key, want) {
		t.Error("the proven key is not the ML-DSA-65 half of the device's composite public key")
	}
	if _, err := linkproof.Verify(proof, linkproof.Client, b, linkproof.Expect{}); err == nil {
		t.Error("the client's proof verifies at the client: a reflected proof would be accepted")
	}
}
