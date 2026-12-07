package invite_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/trust"
)

// TestAskAdmissionAddCarriesTheProvenKey (PQ1d2c2a, §8.9.2, §4.11.3 K-1/K-2): a stranger's Ask accepted by an admin of
// a hybrid project is admitted by a version 3 Add carrying exactly the ML-DSA key proven on its link, never another
// and never none: the joiner holds the hybrid list, bound to that key, with the role the admin gave. The Redeem path of
// the same rule is held by TestHostV2BindsProvenKey and the application's TestJoinV2HybridProject; this is the Ask
// path, the one the writers had no test for.
func TestAskAdmissionAddCarriesTheProvenKey(t *testing.T) {
	p := hybridProject(t)
	p.host.SetVisible(true)
	bob := testDevice(t)
	type result struct {
		joined *invite.Joined
		err    error
	}
	done := make(chan result, 1)
	go func() {
		joined, err := p.joiner(bob, "Bob").Ask(context.Background(), peerOf(p.admin))
		done <- result{joined, err}
	}()
	pend := waitPending(t, p.host, 1)
	if err := p.host.Answer(pend[0].ID, true, trust.RoleWriter); err != nil {
		t.Fatal(err)
	}
	res := <-done
	if res.err != nil || res.joined == nil {
		t.Fatalf("Ask() = %+v, %v; want a joined project", res.joined, res.err)
	}
	for who, l := range map[string]*trust.List{"host": p.list, "joiner": res.joined.List} {
		if !trust.Hybrid(l) || l.Role(bob.Public()) != trust.RoleWriter || !bytes.Equal(l.BoundKey(bob.Public()), bob.MLDSAPublicKey()) {
			t.Errorf("%s's list: hybrid %v, role %v, bound to the proven key %v; want hybrid, writer, the proven key",
				who, trust.Hybrid(l), l.Role(bob.Public()), bytes.Equal(l.BoundKey(bob.Public()), bob.MLDSAPublicKey()))
		}
	}
}
