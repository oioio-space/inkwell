package bridge_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/project"
)

// fm1aVector is one entry of testdata/storestream_fm1a.json.
type fm1aVector struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Op         string   `json:"op"`
	Status     string   `json:"status"`
	Key        []string `json:"key"`
	DataHex    string   `json:"dataHex"`
	PayloadHex string   `json:"payloadHex"`
	WireHex    string   `json:"wireHex"`
	ID         uint32   `json:"id"`
	Decoded    struct {
		PointHex string `json:"pointHex"`
		SumHex   string `json:"sumHex"`
		Tag      string `json:"tag"`
		BaseHex  string `json:"baseHex"`
		AsideSum string `json:"asideSumHex"`
		Aside    string `json:"aside"`
		Doc      string `json:"doc"`
		Free     bool   `json:"free"`
		Outcome  uint8  `json:"outcome"`
		Set      bool   `json:"set"`
		Folder   bool   `json:"folder"`
		Text     string `json:"text"`
		Reason   uint8  `json:"reason"`
		State    uint8  `json:"state"`
		Node     string `json:"node"`
		HashHex  string `json:"hashHex"`
		Size     uint64 `json:"size"`
		Count    int    `json:"count"`
		Held     []bool `json:"held"`
		Claims   []struct {
			Path    string `json:"path"`
			Doc     string `json:"doc"`
			Written bool   `json:"written"`
		} `json:"claims"`
	} `json:"decoded"`
}

func fm1aVectors(t testing.TB) []fm1aVector {
	t.Helper()
	raw, err := os.ReadFile("testdata/storestream_fm1a.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Vectors []fm1aVector `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f.Vectors
}

func mustHex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// refusedByName is the reason each « refused: … » vector fixes.
var refusedByName = map[string]bridge.RefusedReason{
	"refused: owned": bridge.RefusedOwned, "refused: optedOut": bridge.RefusedOptedOut, "refused: retired": bridge.RefusedRetired,
	"refused: inFlight": bridge.RefusedInFlight, "refused: shared": bridge.RefusedShared, "refused: noClaim": bridge.RefusedNoClaim,
	"refused: quota": bridge.RefusedQuota,
}

// FM1a (plan §3.4, FD-4, FD-6, FD-12; FM1b-1: a blob identity in the mark, the settlement and the pending claims, and
// the quota refusal): the frames of the claim with its document and free flag, of
// the claim's mark and settlement, of the opt-out, of the write-back and of the pending claims are
// the bytes testdata/storestream_fm1a.json fixes, and what they decode to is what the vector says.
func TestFM1aWireVectors(t *testing.T) {
	vectors := fm1aVectors(t)
	if len(vectors) < 20 {
		t.Fatalf("%d vectors, want at least 20", len(vectors))
	}
	for _, v := range vectors {
		t.Run(v.Name, func(t *testing.T) {
			wire := mustHex(t, v.WireHex)
			switch v.Type {
			case "request":
				req := bridge.StoreRequest{ID: v.ID, Op: storeOps[v.Op], Key: v.Key, Data: mustHex(t, v.DataHex)}
				if got, err := bridge.EncodeStoreRequest(req); err != nil || !bytes.Equal(got, wire) {
					t.Errorf("EncodeStoreRequest = %x, %v; want %x", got, err, wire)
				}
				dec, err := bridge.DecodeStoreRequest(wire)
				if err != nil || dec.Op != req.Op || !slices.Equal(dec.Key, req.Key) || !bytes.Equal(dec.Data, req.Data) {
					t.Fatalf("DecodeStoreRequest = %+v, %v; want %+v", dec, err, req)
				}
				checkFM1aData(t, v, dec.Data)
			case "response":
				resp := bridge.StoreResponse{ID: v.ID, Status: storeStatuses[v.Status], Payload: mustHex(t, v.PayloadHex)}
				if got, err := bridge.EncodeStoreResponse(resp); err != nil || !bytes.Equal(got, wire) {
					t.Errorf("EncodeStoreResponse = %x, %v; want %x", got, err, wire)
				}
				dec, err := bridge.DecodeStoreResponse(wire)
				if err != nil || dec.ID != resp.ID || dec.Status != resp.Status || !bytes.Equal(dec.Payload, resp.Payload) {
					t.Fatalf("DecodeStoreResponse = %+v, %v; want %+v", dec, err, resp)
				}
				if v.Status == "Refused" {
					if want, ok := refusedByName[v.Name]; !ok || len(resp.Payload) != 1 || resp.Payload[0] != byte(want) || v.Decoded.Reason != uint8(want) {
						t.Errorf("Refused vector %q: payload %x, reason %d, want reason %d", v.Name, resp.Payload, v.Decoded.Reason, want)
					}
				}
				switch {
				case v.Op == "ReviveBlob" || v.Op == "BlobsHeld": // FM1b-5: a size, a bitmap
					checkFM1b5Response(t, v, dec)
				case v.Status == "OK" && v.Op == "BlobState": // FM1b-2b: the state byte, then the SHA-256; BN-11: edited, then the base
					state, sum, base, err := bridge.DecodeBlobState(dec.Payload)
					if err != nil || uint8(state) != v.Decoded.State || hex.EncodeToString(sum[:]) != v.Decoded.SumHex {
						t.Errorf("DecodeBlobState = %d, %x, %v; want %d, %s", state, sum, err, v.Decoded.State, v.Decoded.SumHex)
					}
					if state == project.BlobEdited && hex.EncodeToString(base[:]) != v.Decoded.BaseHex {
						t.Errorf("DecodeBlobState base = %x, want %s", base, v.Decoded.BaseHex)
					}
					if got := bridge.EncodeBlobState(state, sum, base); !bytes.Equal(got, dec.Payload) {
						t.Errorf("EncodeBlobState = %x, want %x", got, dec.Payload)
					}
				case v.Status == "OK":
					got, err := bridge.DecodePendingClaims(dec.Payload)
					if err != nil || len(got) != len(v.Decoded.Claims) {
						t.Fatalf("DecodePendingClaims = %+v, %v", got, err)
					}
					for i, c := range v.Decoded.Claims {
						if got[i] != (project.PendingClaim{Path: c.Path, Doc: c.Doc, NodeWritten: c.Written}) {
							t.Errorf("pending claim %d = %+v, want %+v", i, got[i], c)
						}
					}
					enc, err := bridge.EncodePendingClaims(got)
					if err != nil || !bytes.Equal(enc, dec.Payload) {
						t.Errorf("EncodePendingClaims = %x, %v; want %x", enc, err, dec.Payload)
					}
				}
			default:
				t.Fatalf("unknown vector type %q", v.Type)
			}
		})
	}
}

// checkFM1aData decodes the Data of a request with the decoder of its op.
func checkFM1aData(t *testing.T, v fm1aVector, data []byte) {
	t.Helper()
	d := v.Decoded
	switch v.Op {
	case "ClaimText":
		c, err := bridge.DecodeClaimText(data)
		if err != nil || hex.EncodeToString(c.Point) != d.PointHex || hex.EncodeToString(c.Sum[:]) != d.SumHex || c.Doc != d.Doc || c.Free != d.Free {
			t.Errorf("DecodeClaimText = %+v, %v; want %+v", c, err, d)
		}
	case "AdoptInPlace":
		a, err := bridge.DecodeAdoptInPlace(data)
		if err != nil || hex.EncodeToString(a.Point) != d.PointHex || hex.EncodeToString(a.Sum[:]) != d.SumHex ||
			hex.EncodeToString(a.AsideSum[:]) != d.AsideSum || a.Doc != d.Doc || a.Aside != d.Aside {
			t.Errorf("DecodeAdoptInPlace = %+v, %v; want %+v", a, err, d)
		}
		if got, err := bridge.EncodeAdoptInPlace(a); err != nil || !bytes.Equal(got, data) {
			t.Errorf("EncodeAdoptInPlace = %x, %v; want %x", got, err, data)
		}
	case "MarkNodeWritten":
		if doc, err := bridge.DecodeClaimedDoc(data); err != nil || doc != d.Doc {
			t.Errorf("DecodeClaimedDoc = %q, %v; want %q", doc, err, d.Doc)
		}
	case "SettleClaim":
		outcome, doc, err := bridge.DecodeSettleClaim(data)
		if err != nil || uint8(outcome) != d.Outcome || doc != d.Doc {
			t.Errorf("DecodeSettleClaim = %d, %q, %v; want %d, %q", outcome, doc, err, d.Outcome, d.Doc)
		}
	case "SetOptOut":
		a, err := bridge.DecodeSetOptOut(data)
		if err != nil || a.Set != d.Set || a.Folder != d.Folder {
			t.Errorf("DecodeSetOptOut = %+v, %v; want %+v", a, err, d)
		}
		if got := bridge.EncodeSetOptOut(a); !bytes.Equal(got, data) {
			t.Errorf("EncodeSetOptOut = %x, want %x", got, data)
		}
	case "WriteBack":
		sum, text, err := bridge.DecodeWriteBack(data)
		if err != nil || hex.EncodeToString(sum[:]) != d.SumHex || string(text) != d.Text {
			t.Errorf("DecodeWriteBack = %x, %q, %v; want %s, %q", sum, text, err, d.SumHex, d.Text)
		}
	case "PutBlob": // FM1b-2b: the replacement of a node's `content`; FM1b-2d: only over a base (BN-11)
		node, base, err := bridge.DecodePutBlob(data)
		if err != nil || node != d.Node || (base != nil) != (d.BaseHex != "") || base != nil && hex.EncodeToString(base[:]) != d.BaseHex {
			t.Errorf("DecodePutBlob = %q, %v, %v; want %q, %q", node, base, err, d.Node, d.BaseHex)
		}
		got, err := bridge.EncodePutBlob(node)
		if base != nil {
			got = bridge.EncodePutBlobBase(node, *base)
		}
		if err != nil || !bytes.Equal(got, data) {
			t.Errorf("EncodePutBlob = %x, %v; want %x", got, err, data)
		}
	case "UndoAside": // BN-11: SetAside's data
		tag, sum, err := bridge.DecodeSetAside(data)
		if err != nil || string(tag) != d.Tag || hex.EncodeToString(sum[:]) != d.SumHex {
			t.Errorf("DecodeSetAside = %q, %x, %v; want %q, %s", tag, sum, err, d.Tag, d.SumHex)
		}
	case "ReviveBlob": // FM1b-5, BN-13: the 32-byte hash
		if hex.EncodeToString(data) != v.Decoded.HashHex || len(data) != bridge.HashSize {
			t.Errorf("ReviveBlob data = %x, want the hash %s", data, v.Decoded.HashHex)
		}
	case "BlobsHeld": // FM1b-5, BN-12
		hashes, err := bridge.DecodeBlobsHeld(data)
		if err != nil || len(hashes) != v.Decoded.Count {
			t.Fatalf("DecodeBlobsHeld = %d hashes, %v; want %d", len(hashes), err, v.Decoded.Count)
		}
		if got, err := bridge.EncodeBlobsHeld(hashes); err != nil || !bytes.Equal(got, data) {
			t.Errorf("EncodeBlobsHeld = %x, %v; want %x", got, err, data)
		}
	case "BlobState", "PendingClaims":
		if len(data) != 0 {
			t.Errorf("%s carries %d bytes of data", v.Op, len(data))
		}
	}
}

// FD-12: the Listed push is a frame with id 0, status Listed and no payload, whose bytes are fixed.
func TestListedFrameVector(t *testing.T) {
	var found bool
	for _, v := range fm1aVectors(t) {
		if v.Status != "Listed" {
			continue
		}
		found = true
		want := mustHex(t, v.WireHex)
		got, err := bridge.EncodeStoreResponse(bridge.StoreResponse{Status: bridge.StatusListed})
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("EncodeStoreResponse(Listed) = %x, %v; want %x", got, err, want)
		}
		dec, err := bridge.DecodeStoreResponse(want)
		if err != nil || dec.ID != 0 || dec.Status != bridge.StatusListed || len(dec.Payload) != 0 {
			t.Errorf("DecodeStoreResponse(Listed) = %+v, %v", dec, err)
		}
	}
	if !found {
		t.Fatal("the Listed frame has no vector")
	}
}

// FD-6: the opt-out decoder takes exactly one byte of two known bits, and what it accepts it
// encodes back to the same byte.
func FuzzDecodeSetOptOut(f *testing.F) {
	for _, v := range fm1aVectors(f) {
		if v.Op == "SetOptOut" {
			f.Add(mustHex(f, v.DataHex))
		}
	}
	f.Add([]byte{})
	f.Add([]byte{4})
	f.Add([]byte{1, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		a, err := bridge.DecodeSetOptOut(data)
		if err != nil {
			if !errors.Is(err, bridge.ErrMalformed) {
				t.Fatalf("DecodeSetOptOut error %v does not wrap ErrMalformed", err)
			}
			return
		}
		if back := bridge.EncodeSetOptOut(a); !bytes.Equal(back, data) {
			t.Fatalf("round trip = %x, want %x", back, data)
		}
	})
}

// seedVectors adds the data of the vectors of op to the corpus of f.
func seedVectors(f *testing.F, op string) {
	f.Helper()
	for _, v := range fm1aVectors(f) {
		if v.Op == op {
			f.Add(mustHex(f, v.DataHex))
		}
	}
}

// FD-4: the document of a node-written mark is 1..MaxClaimedDoc bytes of UTF-8, and what the
// decoder accepts is the frame itself.
func FuzzDecodeClaimedDoc(f *testing.F) {
	seedVectors(f, "MarkNodeWritten")
	f.Add([]byte{})
	f.Add([]byte{0xff})
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, err := bridge.DecodeClaimedDoc(data)
		if err != nil {
			if !errors.Is(err, bridge.ErrMalformed) {
				t.Fatalf("DecodeClaimedDoc error %v does not wrap ErrMalformed", err)
			}
			return
		}
		if doc != string(data) || doc == "" || len(doc) > project.MaxClaimedDoc || !utf8.ValidString(doc) {
			t.Fatalf("DecodeClaimedDoc(%x) = %q, outside the bounds", data, doc)
		}
	})
}

// FD-4: a settlement is a known outcome then a valid document; nothing else is accepted.
func FuzzDecodeSettleClaim(f *testing.F) {
	seedVectors(f, "SettleClaim")
	f.Add([]byte{})
	f.Add([]byte{0, 'd'})
	f.Add([]byte{4, 'd'})
	f.Fuzz(func(t *testing.T, data []byte) {
		outcome, doc, err := bridge.DecodeSettleClaim(data)
		if err != nil {
			if !errors.Is(err, bridge.ErrMalformed) {
				t.Fatalf("DecodeSettleClaim error %v does not wrap ErrMalformed", err)
			}
			return
		}
		if outcome < project.SettleAttested || outcome > project.SettleRetired ||
			data[0] != byte(outcome) || doc != string(data[1:]) || doc == "" || len(doc) > project.MaxClaimedDoc {
			t.Fatalf("DecodeSettleClaim(%x) = %d, %q, outside the bounds", data, outcome, doc)
		}
	})
}

// ED-7: a write-back is the sum of the text read then the text to write, and the decoder splits it
// without losing a byte.
func FuzzDecodeWriteBack(f *testing.F) {
	seedVectors(f, "WriteBack")
	f.Add([]byte{})
	f.Add(make([]byte, 31))
	f.Add(make([]byte, 32))
	f.Fuzz(func(t *testing.T, data []byte) {
		sum, text, err := bridge.DecodeWriteBack(data)
		if err != nil {
			if !errors.Is(err, bridge.ErrMalformed) {
				t.Fatalf("DecodeWriteBack error %v does not wrap ErrMalformed", err)
			}
			return
		}
		if !bytes.Equal(append(sum[:], text...), data) {
			t.Fatalf("DecodeWriteBack(%x) = %x, %x: bytes lost", data, sum, text)
		}
	})
}

// FD-6, ED-15: an adoption frame is a sync point, the two sums, the document and the suffixed path;
// the decoder splits it without losing a byte, and what it accepts it encodes back to the same bytes.
func FuzzDecodeAdoptInPlace(f *testing.F) {
	seedVectors(f, "AdoptInPlace")
	f.Add([]byte{})
	f.Add([]byte{0, 1, 'p'})
	f.Add(make([]byte, 2+1+64+2))
	f.Fuzz(func(t *testing.T, data []byte) {
		a, err := bridge.DecodeAdoptInPlace(data)
		if err != nil {
			if !errors.Is(err, bridge.ErrMalformed) {
				t.Fatalf("DecodeAdoptInPlace error %v does not wrap ErrMalformed", err)
			}
			return
		}
		if len(a.Point) == 0 || a.Doc == "" || len(a.Doc) > project.MaxClaimedDoc || a.Aside == "" || !utf8.ValidString(a.Doc+a.Aside) {
			t.Fatalf("DecodeAdoptInPlace(%x) = %+v, outside the bounds", data, a)
		}
		if got, err := bridge.EncodeAdoptInPlace(a); err != nil || !bytes.Equal(got, data) {
			t.Fatalf("EncodeAdoptInPlace(%+v) = %x, %v; want %x", a, got, err, data)
		}
	})
}

// adoptFrame is a well-formed adoption frame of document doc and suffixed path aside.
func adoptFrame(doc, aside string) []byte {
	b, _ := bridge.EncodeAdoptInPlace(bridge.AdoptRequest{Point: []byte("p"), Doc: doc, Aside: aside})
	return b
}

// The decoders of the claim's life never accept a frame the project would have to guess about.
func TestFM1aDecodersRefuse(t *testing.T) {
	long := bytes.Repeat([]byte("d"), project.MaxClaimedDoc+1)
	for name, f := range map[string]func() error{
		"mark without a document":        func() error { _, err := bridge.DecodeClaimedDoc(nil); return err },
		"mark with a document too long":  func() error { _, err := bridge.DecodeClaimedDoc(long); return err },
		"mark with a document not UTF-8": func() error { _, err := bridge.DecodeClaimedDoc([]byte{0xff}); return err },
		"settle without an outcome":      func() error { _, _, err := bridge.DecodeSettleClaim(nil); return err },
		"settle with outcome 0":          func() error { _, _, err := bridge.DecodeSettleClaim([]byte{0, 'd'}); return err },
		"settle with outcome 4":          func() error { _, _, err := bridge.DecodeSettleClaim([]byte{4, 'd'}); return err },
		"settle without a document":      func() error { _, _, err := bridge.DecodeSettleClaim([]byte{1}); return err },
		"opt-out of 2 bytes":             func() error { _, err := bridge.DecodeSetOptOut([]byte{1, 1}); return err },
		"opt-out with bit 2":             func() error { _, err := bridge.DecodeSetOptOut([]byte{4}); return err },
		"adoption without a path":        func() error { _, err := bridge.DecodeAdoptInPlace(adoptFrame("d", "")); return err },
		"adoption without a document":    func() error { _, err := bridge.DecodeAdoptInPlace(adoptFrame("", "b.md")); return err },
		"adoption with a path not UTF-8": func() error { _, err := bridge.DecodeAdoptInPlace(adoptFrame("d", "\xff")); return err },
		"adoption cut in its sums":       func() error { _, err := bridge.DecodeAdoptInPlace(adoptFrame("d", "b.md")[:40]); return err },
		"write-back under 32 bytes":      func() error { _, _, err := bridge.DecodeWriteBack(make([]byte, 31)); return err },
		"pending claim without a document": func() error {
			_, err := bridge.EncodePendingClaims([]project.PendingClaim{{Path: "a.md"}})
			return err
		},
	} {
		if err := f(); !errors.Is(err, bridge.ErrMalformed) {
			t.Errorf("%s: %v, want ErrMalformed", name, err)
		}
	}
}

// FM1a through the store stream: each op reaches the project's Tree with what the frame says, the
// refusals of the project become StatusRefused with their reason, and NotifyListed pushes Listed.
func TestStoreServesFM1aOps(t *testing.T) {
	fake, _ := newFakeStorage(t)
	fake.pendingClaims = []project.PendingClaim{{Path: "a.md", Doc: "d1", NodeWritten: true}}
	srv, c, stop := startStore(t, fake)
	t.Cleanup(stop)

	sum := sha256.Sum256([]byte("x"))
	claim, _ := bridge.EncodeClaimText(bridge.ClaimRequest{Point: []byte(`["h"]`), Sum: sum, Doc: "d1", Free: true})
	if r := c.call(bridge.OpClaimText, []string{"a.md"}, string(claim)); r.Status != bridge.StatusOK {
		t.Fatalf("claim: status %d %q", r.Status, r.Payload)
	}
	if len(fake.claims) != 1 || fake.claims[0] != (fakeClaim{rel: "a.md", doc: "d1", free: true}) {
		t.Errorf("the claim reached the project as %+v", fake.claims)
	}
	for _, step := range []struct {
		op   bridge.StoreOp
		key  []string
		data []byte
		call string
	}{
		{bridge.OpMarkNodeWritten, []string{"a.md"}, []byte("d1"), "mark a.md d1"},
		{bridge.OpAdoptInPlace, []string{"a.md"}, adoptFrame("d1", "a (Bob).md"), "adopt a.md 0000 p d1 0000 a (Bob).md"},
		{bridge.OpSettleClaim, []string{"a.md"}, bridge.EncodeSettleClaim(project.SettleRetired, "d1"), "settle a.md d1 3"},
		{bridge.OpSetOptOut, []string{"private"}, bridge.EncodeSetOptOut(bridge.OptOutAction{Set: true, Folder: true}), "optout private true"},
		{bridge.OpSetOptOut, []string{"x.md"}, bridge.EncodeSetOptOut(bridge.OptOutAction{}), "lift x.md false"},
	} {
		if r := c.call(step.op, step.key, string(step.data)); r.Status != bridge.StatusOK {
			t.Fatalf("op %d: status %d %q", step.op, r.Status, r.Payload)
		}
		if got := fake.calls[len(fake.calls)-1]; got != step.call {
			t.Errorf("op %d reached the project as %q, want %q", step.op, got, step.call)
		}
	}
	r := c.call(bridge.OpSetOptOut, []string{"shared.md"}, string(bridge.EncodeSetOptOut(bridge.OptOutAction{Set: true})))
	if r.Status != bridge.StatusRefused || !bytes.Equal(r.Payload, []byte{byte(bridge.RefusedShared)}) {
		t.Errorf("opt-out of a shared file: status %d %q, want Refused(shared)", r.Status, r.Payload)
	}
	if r := c.call(bridge.OpSetOptOut, []string{"x.md"}, string([]byte{9})); r.Status != bridge.StatusError {
		t.Errorf("malformed opt-out: status %d, want Error", r.Status)
	}
	pr := c.call(bridge.OpPendingClaims, nil, "")
	got, err := bridge.DecodePendingClaims(pr.Payload)
	if pr.Status != bridge.StatusOK || err != nil || !slices.Equal(got, fake.pendingClaims) {
		t.Errorf("pending claims: status %d, %+v, %v", pr.Status, got, err)
	}

	srv.NotifyListed()
	if push := c.recv(); push.ID != 0 || push.Status != bridge.StatusListed || len(push.Payload) != 0 {
		t.Errorf("NotifyListed pushed %+v, want the Listed frame", push)
	}
}

// Each refusal of the project is the status and reason the webview acts on.
func TestRefusedReasons(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bridge.RefusedReason
	}{
		{project.ErrOwned, bridge.RefusedOwned},
		{project.ErrOptedOut, bridge.RefusedOptedOut},
		{project.ErrRetired, bridge.RefusedRetired},
		{project.ErrClaimInFlight, bridge.RefusedInFlight},
		{project.ErrShared, bridge.RefusedShared},
		{project.ErrNoClaim, bridge.RefusedNoClaim},
		{fmt.Errorf("blob: %w", bridge.ErrProjectQuota), bridge.RefusedQuota},
		{fmt.Errorf("undo: %w", project.ErrUndoRefused), bridge.RefusedUndo},
	} {
		fake, _ := newFakeStorage(t)
		fake.claimErr = tc.err
		_, c, stop := startStore(t, fake)
		claim, _ := bridge.EncodeClaimText(bridge.ClaimRequest{Point: []byte("p"), Doc: "d"})
		r := c.call(bridge.OpClaimText, []string{"a.md"}, string(claim))
		if r.Status != bridge.StatusRefused || !bytes.Equal(r.Payload, []byte{byte(tc.want)}) {
			t.Errorf("%v: status %d %q, want Refused(%d)", tc.err, r.Status, r.Payload, tc.want)
		}
		stop()
	}
}

// BN-3, BN-6, FD-4: every refusal of OpPutBlob is the status the webview acts on: a claim's refusal and a quota are
// Refused with their reason, a file over the limit is TooLarge with the limit, an absent file NotFound.
func TestStoreServerPutBlobRefusals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status bridge.StoreStatus
		reason bridge.RefusedReason
	}{
		{"owned", project.ErrOwned, bridge.StatusRefused, bridge.RefusedOwned},
		{"opted out", fmt.Errorf("claim: %w", project.ErrOptedOut), bridge.StatusRefused, bridge.RefusedOptedOut},
		{"retired", project.ErrRetired, bridge.StatusRefused, bridge.RefusedRetired},
		{"in flight", project.ErrClaimInFlight, bridge.StatusRefused, bridge.RefusedInFlight},
		{"quota", fmt.Errorf("put: %w", bridge.ErrProjectQuota), bridge.StatusRefused, bridge.RefusedQuota},
		{"too large", &bridge.TooLargeError{Limit: 100 << 20}, bridge.StatusTooLarge, 0},
		{"absent", fs.ErrNotExist, bridge.StatusNotFound, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake, _ := newFakeStorage(t)
			fake.putErr = tc.err
			_, c, stop := startStore(t, fake)
			defer stop()
			r := c.call(bridge.OpPutBlob, []string{"refused.bin"}, "")
			if r.Status != tc.status {
				t.Fatalf("PutBlob status = %d %q, want %d", r.Status, r.Payload, tc.status)
			}
			switch tc.status {
			case bridge.StatusRefused:
				if !bytes.Equal(r.Payload, []byte{byte(tc.reason)}) {
					t.Errorf("PutBlob reason = %x, want %d", r.Payload, tc.reason)
				}
			case bridge.StatusTooLarge:
				if want := binary.BigEndian.AppendUint64(nil, 100<<20); !bytes.Equal(r.Payload, want) {
					t.Errorf("PutBlob limit = %x, want %x", r.Payload, want)
				}
			}
		})
	}
}

// checkFM1b5Response checks the decoded payload of an OpReviveBlob or OpBlobsHeld response vector.
func checkFM1b5Response(t *testing.T, v fm1aVector, dec bridge.StoreResponse) {
	t.Helper()
	switch {
	case v.Op == "ReviveBlob" && v.Status == "OK":
		if len(dec.Payload) != 8 || binary.BigEndian.Uint64(dec.Payload) != v.Decoded.Size {
			t.Errorf("ReviveBlob payload = %x, want the u64 size %d", dec.Payload, v.Decoded.Size)
		}
	case v.Op == "ReviveBlob":
		if len(dec.Payload) != 0 {
			t.Errorf("ReviveBlob %s carries %x", v.Status, dec.Payload)
		}
	default:
		if len(dec.Payload) != (len(v.Decoded.Held)+7)/8 {
			t.Fatalf("BlobsHeld payload %x for %d hashes", dec.Payload, len(v.Decoded.Held))
		}
		for i, want := range v.Decoded.Held {
			if got := dec.Payload[i>>3]&(1<<(i&7)) != 0; got != want {
				t.Errorf("BlobsHeld bit %d = %t, want %t", i, got, want)
			}
		}
	}
}
