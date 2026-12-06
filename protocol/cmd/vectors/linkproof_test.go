// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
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
