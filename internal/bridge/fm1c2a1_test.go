//go:build fm1c2a1spec

package bridge_test

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/protocol/blob"
)

type fm1c2a1Vector struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Op         string   `json:"op"`
	Status     string   `json:"status"`
	DataHex    string   `json:"dataHex"`
	PayloadHex string   `json:"payloadHex"`
	WireHex    string   `json:"wireHex"`
	Key        []string `json:"key"`
	Decoded    struct {
		Node    string                `json:"node"`
		HashHex string                `json:"hashHex"`
		Doc     string                `json:"doc"`
		Size    int64                 `json:"size"`
		Outcome project.SettleOutcome `json:"outcome"`
	} `json:"decoded"`
	ID uint32 `json:"id"`
}

func fm1c2a1Vectors(t testing.TB) []fm1c2a1Vector {
	t.Helper()
	raw, err := os.ReadFile("testdata/storestream_fm1c2a1.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Vectors []fm1c2a1Vector `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f.Vectors
}

// FO-6, FO-10 (docs/protocol/spec.md §4.10.3): the frames of StoreBlob and ClaimBlob, their answers, « changed »
// included, and the settlement of a claim whose id was taken are the bytes of testdata/storestream_fm1c2a1.json; a
// malformed frame is refused, by the frame decoder or by the decoder of the operation's data.
func TestFM1c2a1WireVectors(t *testing.T) {
	ops := map[string]bridge.StoreOp{
		"StoreBlob": bridge.OpStoreBlob, "ClaimBlob": bridge.OpClaimBlob, "PutBlob": bridge.OpPutBlob,
		"SettleClaim": bridge.OpSettleClaim,
	}
	vectors := fm1c2a1Vectors(t)
	if len(vectors) < 22 {
		t.Fatalf("%d vectors, want at least 22", len(vectors))
	}
	for _, v := range vectors {
		t.Run(v.Name, func(t *testing.T) {
			wire := mustHex(t, v.WireHex)
			switch v.Type {
			case "request":
				req := bridge.StoreRequest{ID: v.ID, Op: ops[v.Op], Key: v.Key, Data: mustHex(t, v.DataHex)}
				if got, err := bridge.EncodeStoreRequest(req); err != nil || !bytes.Equal(got, wire) {
					t.Errorf("EncodeStoreRequest = %x, %v; want %x", got, err, wire)
				}
				dec, err := bridge.DecodeStoreRequest(wire)
				if err != nil || dec.Op != req.Op || !slices.Equal(dec.Key, req.Key) || !bytes.Equal(dec.Data, req.Data) {
					t.Fatalf("DecodeStoreRequest = %+v, %v; want %+v", dec, err, req)
				}
				switch v.Op {
				case "ClaimBlob":
					node, c, err := bridge.DecodeClaimBlob(dec.Data)
					if err != nil || node != v.Decoded.Node || hex.EncodeToString(c.Hash[:]) != v.Decoded.HashHex ||
						c.Size != v.Decoded.Size {
						t.Errorf("DecodeClaimBlob = %q, %+v, %v; want %+v", node, c, err, v.Decoded)
					}
				case "SettleClaim":
					outcome, doc, err := bridge.DecodeSettleClaim(dec.Data)
					if err != nil || outcome != project.SettleTaken || outcome != v.Decoded.Outcome || doc != v.Decoded.Doc {
						t.Errorf("DecodeSettleClaim = %d, %q, %v; want %+v", outcome, doc, err, v.Decoded)
					}
				}
			case "response":
				resp := bridge.StoreResponse{ID: v.ID, Status: storeStatuses[v.Status], Payload: mustHex(t, v.PayloadHex)}
				if got, err := bridge.EncodeStoreResponse(resp); err != nil || !bytes.Equal(got, wire) {
					t.Errorf("EncodeStoreResponse = %x, %v; want %x", got, err, wire)
				}
			case "malformed":
				dec, err := bridge.DecodeStoreRequest(wire)
				if err == nil {
					switch dec.Op {
					case bridge.OpClaimBlob:
						_, _, err = bridge.DecodeClaimBlob(dec.Data)
					case bridge.OpPutBlob:
						_, _, err = bridge.DecodePutBlob(dec.Data)
					case bridge.OpSettleClaim:
						_, _, err = bridge.DecodeSettleClaim(dec.Data)
					}
				}
				if !errors.Is(err, bridge.ErrMalformed) {
					t.Errorf("%x = %v, want ErrMalformed", wire, err)
				}
			default:
				t.Fatalf("unknown vector type %q", v.Type)
			}
		})
	}
}

// FO-6: the decoder of ClaimBlob's data never panics, refuses only with ErrMalformed, and what it accepts is a node id
// and a content within BN-1's range that encode back to the same 56 bytes.
func FuzzFM1c2a1DecodeClaimBlob(f *testing.F) {
	for _, v := range fm1c2a1Vectors(f) {
		if v.Op == "ClaimBlob" && v.DataHex != "" {
			f.Add(mustHex(f, v.DataHex))
		}
	}
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		node, c, err := bridge.DecodeClaimBlob(data)
		if err != nil {
			if !errors.Is(err, bridge.ErrMalformed) {
				t.Fatalf("DecodeClaimBlob error %v does not wrap ErrMalformed", err)
			}
			return
		}
		id, err := hex.DecodeString(node)
		if err != nil || !blob.ValidNodeID(node) || c.Size < 0 || c.Size > blob.MaxContentSize {
			t.Fatalf("DecodeClaimBlob(%x) = %q, %+v", data, node, c)
		}
		back := slices.Concat(id, c.Hash[:], binary.BigEndian.AppendUint64(nil, uint64(c.Size)))
		if !bytes.Equal(back, data) {
			t.Fatalf("round trip of %x gave %x", data, back)
		}
	})
}
