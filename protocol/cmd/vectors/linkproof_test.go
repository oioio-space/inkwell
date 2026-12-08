// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/oioio-space/inkwell/protocol/vectors"
)

// This file is the reference runner of vectors/linkproof.json (spec §8.8; block PQ1f, ADR 0049). It judges every case
// with code written from the spec text, independently of the encoder of linkproof.go.

// refVerifyLinkProof is §8.8.3: the size, version, sigalg and the peer's role, then the composite signature of
// role || cb || id_client || id_server under key || id_peer in domain link-proof, then the expected key, if any.
func refVerifyLinkProof(in, cb, client, server []byte, verifierRole string, expectedKey, expectedSHA []byte) error {
	if len(in) != 3+1952+3373 || in[0] != 1 || in[1] != 2 {
		return errRefused
	}
	wantRole := byte(2) // the peer of a client is the server
	if verifierRole == "server" {
		wantRole = 1
	}
	if in[2] != wantRole {
		return errRefused
	}
	signer := server // the identity of the role the proof states
	if in[2] == 1 {
		signer = client
	}
	key, s := in[3:3+1952], in[3+1952:]
	m := append([]byte{in[2]}, cb...)
	m = append(append(m, client...), server...)
	pub := append(bytes.Clone(key), signer...)
	if refVerifyComposite(pub, []byte("inkwell/link-proof/v2"), m, s) != nil {
		return errRefused
	}
	if expectedKey != nil && !bytes.Equal(key, expectedKey) {
		return errRefused
	}
	if expectedSHA != nil {
		if h := sha256.Sum256(key); !bytes.Equal(h[:], expectedSHA) {
			return errRefused
		}
	}
	return nil
}

// TestLinkProofVectors runs every case of linkproof.json through the reference runner.
func TestLinkProofVectors(t *testing.T) {
	raw, err := vectors.FS.ReadFile("linkproof.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []map[string]json.RawMessage `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Vectors) == 0 {
		t.Fatal("linkproof.json has no vector")
	}
	for _, v := range file.Vectors {
		if field[string](t, v, "decoder") != "link_proof+verify" {
			continue // the scope scripts (link_scope) have their own runner, TestLinkScopeVectors
		}
		t.Run(field[string](t, v, "id"), func(t *testing.T) {
			ctx := field[map[string]string](t, v, "context")
			var key, pin []byte
			if k, ok := ctx["expected_key_hex"]; ok {
				key = hexb(t, k)
			}
			if k, ok := ctx["expected_key_sha256"]; ok {
				pin = hexb(t, k)
			}
			got := verdictOf(refVerifyLinkProof(hexb(t, field[string](t, v, "input_hex")), hexb(t, ctx["cb_hex"]),
				hexb(t, ctx["client_hex"]), hexb(t, ctx["server_hex"]), ctx["verifier_role"], key, pin))
			if want := field[string](t, v, "verdict"); got != want {
				t.Fatalf("verdict %s, want %s", got, want)
			}
		})
	}
}

// refScope is the automaton of the proposed §8.8.10 for the connections to one peer identity, written from its text
// and independent of the generator and of protocol/linkproof: a connection is the key its real end holds, a state and
// its held streams; an expectation is the key the list binds and the key a ticket pins (a holder's name, "" for none).
// A stream of scope runs only on a proven connection whose own proven key satisfies the expectation of the moment
// (a proof is judged under the expectation it started under), a project stream also for a member; a refusal for the
// key closes the connection; a change closes the proven connections whose key it refuses, all of them on a removal;
// the others are kept and owed their opening again; a connection needing no proof carries nothing.
type refScope struct {
	bound, pin string
	conns      map[string]*refConn
}

type refConn struct {
	real, state string // state: proving, proven, noproof, closed
	atStart     [2]string
	held        map[string]string
	due         bool
}

func (s *refScope) admits(key string, e [2]string) bool {
	return key != "" && (e[0] == "" || e[0] == key) && (e[1] == "" || e[1] == key)
}

func (s *refScope) gate(c *refConn, kind string) string {
	switch {
	case c == nil || c.state != "proven":
		return "refused"
	case !s.admits(c.real, [2]string{s.bound, s.pin}):
		c.state, c.due, c.held = "closed", false, nil
		return "refused"
	case kind == "project" && s.bound == "":
		return "refused"
	}
	return "open"
}

// step plays one event and returns what the rule says of it, "" for an event that has no verdict of its own.
func (s *refScope) step(e map[string]any) (string, error) {
	str := func(k string) string {
		v, _ := e[k].(string)
		if v == "none" {
			return ""
		}
		return v
	}
	c := s.conns[str("conn")]
	switch op := str("op"); op {
	case "connect":
		n := &refConn{real: str("end"), state: "proving", atStart: [2]string{s.bound, s.pin}, held: map[string]string{}}
		if str("path") == "relay-server" {
			n.state = "noproof"
		}
		s.conns[str("conn")] = n
		return "", nil
	case "proof_end":
		if c == nil || c.state != "proving" {
			return "closed", nil
		}
		if !s.admits(c.real, c.atStart) {
			c.state, c.held = "closed", nil
			return "closed", nil
		}
		c.state, c.due = "proven", true
		return "proven", nil
	case "change":
		removal := s.bound != "" && str("bound") == ""
		s.bound, s.pin = str("bound"), str("pin")
		var closed []string
		for name, k := range s.conns {
			switch {
			case k.state == "proven" && (removal || !s.admits(k.real, [2]string{s.bound, s.pin})), k.state == "proving" && removal:
				k.state, k.due, k.held = "closed", false, nil
				closed = append(closed, name)
			case k.state == "proven":
				k.due = true
			}
		}
		slices.Sort(closed)
		if want, ok := e["expect_closed"].([]any); ok {
			var w []string
			for _, x := range want {
				w = append(w, x.(string))
			}
			slices.Sort(w)
			if !slices.Equal(w, closed) {
				return "", fmt.Errorf("closed %v, want %v", closed, w)
			}
		}
		return "", nil
	case "open":
		if c != nil && c.state == "proving" && str("dir") == "in" {
			c.held[str("stream")] = str("kind")
			return "held", nil
		}
		return s.gate(c, str("kind")), nil
	case "serve":
		if c == nil || c.held[str("stream")] == "" {
			return "refused", nil
		}
		kind := c.held[str("stream")]
		delete(c.held, str("stream"))
		return s.gate(c, kind), nil
	case "attempt":
		if c == nil || c.state != "proven" || !c.due {
			return "none", nil
		}
		c.due = false
		return s.gate(c, "project"), nil
	case "lose":
		if c != nil {
			c.state, c.due, c.held = "closed", false, nil
		}
		return "", nil
	case "dials":
		return "0", nil
	}
	return "", fmt.Errorf("unknown operation %v", e["op"])
}

// TestLinkScopeVectors plays every link_scope script (spec §8.8.10, block PQ1d2c5) on the reference automaton above:
// each step's verdict is the one the script gives, and the scripts are the ones the block names.
func TestLinkScopeVectors(t *testing.T) {
	raw, err := vectors.FS.ReadFile("linkproof.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []struct {
			ID      string           `json:"id"`
			Decoder string           `json:"decoder"`
			Verdict string           `json:"verdict"`
			Events  []map[string]any `json:"events"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, v := range file.Vectors {
		if v.Decoder != "link_scope" {
			continue
		}
		n++
		t.Run(v.ID, func(t *testing.T) {
			if v.Verdict != "accept" || len(v.Events) == 0 {
				t.Fatalf("verdict %q with %d events", v.Verdict, len(v.Events))
			}
			s := &refScope{conns: map[string]*refConn{}}
			for i, e := range v.Events {
				got, err := s.step(e)
				if err != nil {
					t.Fatalf("step %d (%v): %v", i+1, e["op"], err)
				}
				want, _ := e["expect"].(string)
				if f, ok := e["expect"].(float64); ok {
					want = fmt.Sprint(f)
				}
				if want != "" && want != "any" && got != want {
					t.Fatalf("step %d (%v %v): verdict %q, the script says %q", i+1, e["op"], e["conn"], got, want)
				}
			}
		})
	}
	if n != 20 {
		t.Fatalf("%d link_scope scripts, want 20", n)
	}
}
