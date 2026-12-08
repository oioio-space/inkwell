// SPDX-License-Identifier: MPL-2.0

package conformance

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"

	"github.com/oioio-space/inkwell/protocol/linkproof"
)

func init() {
	decoderTable["link_scope"] = decoderSpec{check: (*referenceCase).linkScope}
}

// scopeKeys names the keys a script speaks of by their holder (S the honest device, Q the adversary that forges its
// identity); "none" is no key.
var scopeKeys = map[string][]byte{"S": []byte("key of S"), "Q": []byte("key of Q"), "": nil, "none": nil}

// scopeStep is one event of a link_scope script (spec §8.8.10): its operation, its arguments and the verdict the rule
// gives.
type scopeStep struct {
	Op     string    `json:"op"`
	Conn   string    `json:"conn"`
	End    string    `json:"end"`
	Path   string    `json:"path"`
	Stream string    `json:"stream"`
	Kind   string    `json:"kind"`
	Dir    string    `json:"dir"`
	Bound  string    `json:"bound"`
	Pin    string    `json:"pin"`
	Expect any       `json:"expect"`
	Closed *[]string `json:"expect_closed"`
}

var scopeKinds = map[string]linkproof.ScopeKind{"lobby": linkproof.ScopeLobby, "project": linkproof.ScopeProject, "probe": linkproof.ScopeProbe}

// linkScope plays a link_scope script on the reference automaton of spec §8.8.10 and checks every step's verdict.
func (c *referenceCase) linkScope() error {
	var events []scopeStep
	if err := c.vector.Decode("events", &events); err != nil {
		return fmt.Errorf("events: %w", err)
	}
	if len(events) == 0 {
		return errors.New("events: none")
	}
	m := linkproof.NewScope()
	for i, e := range events {
		if err := scopeStepOn(m, e); err != nil {
			return fmt.Errorf("step %d (%s %s): %w", i+1, e.Op, e.Conn, err)
		}
	}
	return c.verdictIs(true)
}

func scopeStepOn(m *linkproof.Scope, e scopeStep) error {
	want, _ := e.Expect.(string)
	var got string
	switch e.Op {
	case "connect":
		key, ok := scopeKeys[e.End]
		if !ok || key == nil || (e.Path != "direct" && e.Path != "circuit" && e.Path != "relay-server") {
			return fmt.Errorf("end %q, path %q", e.End, e.Path)
		}
		m.Connect(e.Conn, key, e.Path == "relay-server")
		return nil
	case "lose":
		m.Lose(e.Conn)
		return nil
	case "proof_end":
		if m.ProofEnd(e.Conn) {
			got = "proven"
		} else {
			got = "closed"
		}
		if want == "any" {
			return nil
		}
	case "change":
		x := linkproof.Expect{Key: scopeKeys[e.Bound], Member: scopeKeys[e.Bound] != nil} // a key is bound to a member
		if p := scopeKeys[e.Pin]; p != nil {
			h := sha256.Sum256(p)
			x.KeySHA256 = h[:]
		}
		closed := m.Change(x)
		if e.Closed != nil && !slices.Equal(slices.Sorted(slices.Values(*e.Closed)), closed) {
			return fmt.Errorf("closed %v, the script says %v", closed, *e.Closed)
		}
		return nil
	case "open":
		k, ok := scopeKinds[e.Kind]
		if !ok || (e.Dir != "in" && e.Dir != "out") {
			return fmt.Errorf("kind %q, dir %q", e.Kind, e.Dir)
		}
		got = m.Open(e.Conn, e.Stream, k, e.Dir == "in").String()
	case "serve":
		got = m.Serve(e.Conn, e.Stream).String()
	case "attempt":
		got = m.Attempt(e.Conn).String()
	case "dials":
		// The rule dials nothing: the connections a script has are its own events.
		if n, ok := e.Expect.(float64); !ok || n != 0 {
			return fmt.Errorf("dials %v, the rule dials none", e.Expect)
		}
		return nil
	default:
		return fmt.Errorf("unknown operation %q", e.Op)
	}
	if got != want {
		return fmt.Errorf("verdict %s, the script says %v", got, e.Expect)
	}
	return nil
}
