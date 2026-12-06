// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
	"unicode/utf8"

	"github.com/oioio-space/inkwell/protocol/sig"
	"github.com/oioio-space/inkwell/protocol/vectors"
)

// This file is the reference runner of vectors/attest_v2.json (spec §4.12; block PQ1d2a, ADR 0048). It decodes and
// judges every case with code written from the spec text, independently of the encoder of attestv2.go; the member list
// of the context is stored by the reference list of hybrid_test.go (§4.11.3).

// refAttestV2 is an attestation v2 as §4.12 reads it.
type refAttestV2 struct {
	project, signer []byte
	body, sig       []byte
}

// refDecodeAttestV2 is §4.12's strict decoder: the total size first (§16.1), version 2, sigalg second (0 or 1:
// refused; unassigned: ignored), then the fields in order, every length bounded by the bytes left, nothing extra.
func refDecodeAttestV2(b []byte) (refAttestV2, error) {
	var a refAttestV2
	if len(b) > 8192 || len(b) < 2 || b[0] != 2 {
		return a, errRefused // a version 1 attestation included
	}
	switch {
	case b[1] == 0 || b[1] == 1:
		return a, errRefused
	case b[1] != 2:
		return a, errIgnored
	}
	r := &refReader{b: b[2:]}
	a.project, a.signer = r.take(32), r.take(32)
	r.take(8) // seq
	doc := r.take(r.u16())
	n := r.u16()
	if n > 64 {
		return a, errRefused
	}
	var prev []byte
	for range n {
		h := r.take(32)
		if r.fail || (prev != nil && bytes.Compare(prev, h) >= 0) {
			return a, errRefused
		}
		prev = h
	}
	a.sig = r.take(3373)
	if r.fail || len(r.b) != 0 || len(doc) < 1 || len(doc) > 256 || !utf8.Valid(doc) {
		return a, errRefused
	}
	if sig.ValidatePublicKey(a.signer) != nil {
		return a, errRefused
	}
	a.body = b[:len(b)-3373]
	return a, nil
}

// refMember is the role and suspension of a device after the context's list. The vectors' list is one chain by its
// creator, so the fold of §4.9 reduces to applying the ops in order.
type refMember struct {
	role      byte
	suspended bool
}

func refChainMembers(t *testing.T, l *refList, inputs []string) map[string]refMember {
	t.Helper()
	members := map[string]refMember{}
	var creator []byte
	for i, in := range inputs {
		o, stored := l.store(hexb(t, in))
		if !stored {
			t.Fatalf("context list: op %d is not stored", i)
		}
		if creator == nil {
			creator = o.author
		}
		if !bytes.Equal(o.author, creator) || (i > 0 && len(o.prev) != 1) {
			t.Fatalf("context list: op %d is not on the creator's single chain", i)
		}
		m := members[string(o.subject)]
		switch o.kind {
		case 1, 2, 3:
			m.role = o.role
		case 4:
			m = refMember{}
		case 5:
			m.suspended = true
		case 6:
			m.suspended = false
		}
		members[string(o.subject)] = m
	}
	return members
}

// refVerifyAttestV2 is §4.12's verdict against the stored list: valid under §4.3 (project of the session, signer a
// non-suspended writer or admin) and signed in domain attest under liée(liste stockée, signer) || signer.
func refVerifyAttestV2(t *testing.T, in []byte, project []byte, inputs []string) error {
	t.Helper()
	a, err := refDecodeAttestV2(in)
	if err != nil {
		return err
	}
	l := &refList{project: [32]byte(project), stored: map[[32]byte]refOp{}, past: map[[32]byte]map[[32]byte]bool{}}
	members := refChainMembers(t, l, inputs)
	if !bytes.Equal(a.project, project) {
		return errRefused
	}
	if m := members[string(a.signer)]; m.role < 2 || m.suspended {
		return errRefused
	}
	all := map[[32]byte]bool{}
	for h := range l.stored {
		all[h] = true
	}
	bound := l.boundIn(all, a.signer)
	if len(bound) != 1 {
		return errRefused
	}
	return refVerifyComposite(append(bytes.Clone(bound[0]), a.signer...), []byte("inkwell/attest/v2"), a.body, a.sig)
}

// TestAttestationV2Vectors runs every case of attest_v2.json through the reference runner.
func TestAttestationV2Vectors(t *testing.T) {
	raw, err := vectors.FS.ReadFile("attest_v2.json")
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
		t.Fatal("attest_v2.json has no vector")
	}
	for _, v := range file.Vectors {
		t.Run(field[string](t, v, "id"), func(t *testing.T) {
			ctx := field[struct {
				Project string   `json:"project_hex"`
				List    []string `json:"list_hex"`
			}](t, v, "context")
			got := verdictOf(refVerifyAttestV2(t, hexb(t, field[string](t, v, "input_hex")), hexb(t, ctx.Project), ctx.List))
			if want := field[string](t, v, "verdict"); got != want {
				t.Fatalf("verdict %s, want %s", got, want)
			}
		})
	}
}

// TestAttestationV2SizeBound pins the size the decoder reads before anything else: the 8192 bytes of §16.1.
func TestAttestationV2SizeBound(t *testing.T) {
	b := make([]byte, 8193)
	b[0], b[1] = 2, 9 // an unassigned sigalg would be ignored, but the size check comes first
	if _, err := refDecodeAttestV2(b); !errors.Is(err, errRefused) {
		t.Fatalf("an attestation of 8193 bytes: %v, want refused", err)
	}
}
