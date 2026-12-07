package trust

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"testing"

	"github.com/oioio-space/inkwell/protocol/sig"
)

// testSigner is a test device: its Ed25519 identity and its ML-DSA-65 key, both from fixed seeds (every list is hybrid).
type testSigner struct {
	priv ed25519.PrivateKey
	ml   *mldsa.PrivateKey
}

func newSigner(seed byte) *testSigner {
	s := make([]byte, ed25519.SeedSize)
	s[0] = seed
	h := sha256.Sum256([]byte{'i', 't', seed})
	ml, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), h[:])
	if err != nil {
		panic(err)
	}
	return &testSigner{priv: ed25519.NewKeyFromSeed(s), ml: ml}
}

func (s *testSigner) Public() ed25519.PublicKey { return s.priv.Public().(ed25519.PublicKey) }

func (s *testSigner) MLDSAPublicKey() []byte { return s.ml.PublicKey().Bytes() }

func (s *testSigner) SignComposite(domain string, msg []byte) (byte, []byte, error) {
	sg, err := sig.SignComposite(s.ml, s.priv, domain, msg)
	return sig.SigalgComposite, sg, err
}

var _ CompositeSigner = (*testSigner)(nil)

// issue issues, by by, an op of kind k on subject; an Add carries the subject's ML-DSA key (spec §4.11.2).
func issue(l *List, by CompositeSigner, k OpKind, subject CompositeSigner, r Role) (Op, error) {
	tmpl := Op{Kind: k, Subject: subject.Public(), Role: r}
	if k == OpAdd {
		tmpl.Key = subject.MLDSAPublicKey()
	}
	return l.IssueWith(by, tmpl)
}

// project starts a project created by creator and returns its first replica.
func project(t testing.TB, creator CompositeSigner) *List {
	t.Helper()
	g, id, err := GenesisV3(creator, "book", "automerge:abc")
	if err != nil {
		t.Fatalf("GenesisV3() = %v", err)
	}
	l := NewV3(id)
	if err := l.Apply(g); err != nil {
		t.Fatalf("Apply(genesis) = %v", err)
	}
	return l
}

// fork returns an independent replica holding the same ops as l.
func fork(t testing.TB, l *List) *List {
	t.Helper()
	f := NewV3(l.Project())
	mustApplyAll(t, f, l.Since(nil))
	return f
}

func mustApplyAll(t testing.TB, l *List, ops []Op) {
	t.Helper()
	if _, err := l.ApplyAll(ops); err != nil {
		t.Fatalf("ApplyAll() = %v", err)
	}
}

// merge makes a and b hold the same ops.
func merge(t testing.TB, a, b *List) {
	t.Helper()
	mustApplyAll(t, a, b.Since(nil))
	mustApplyAll(t, b, a.Since(nil))
}

func mustIssue(t testing.TB, l *List, by CompositeSigner, k OpKind, subject CompositeSigner, r Role) Op {
	t.Helper()
	op, err := issue(l, by, k, subject, r)
	if err != nil {
		t.Fatalf("Issue(kind %d) = %v", k, err)
	}
	return op
}

func wantRole(t testing.TB, l *List, who CompositeSigner, want Role) {
	t.Helper()
	if got := l.Role(who.Public()); got != want {
		t.Errorf("Role(%x) = %v, want %v", who.Public()[:4], got, want)
	}
}
