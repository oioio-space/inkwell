// SPDX-License-Identifier: MPL-2.0

package conformance

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/oioio-space/inkwell/protocol/blob"
	"github.com/oioio-space/inkwell/protocol/bridge"
	"github.com/oioio-space/inkwell/protocol/invite"
	"github.com/oioio-space/inkwell/protocol/linkproof"
	"github.com/oioio-space/inkwell/protocol/repo"
	"github.com/oioio-space/inkwell/protocol/sig"
	"github.com/oioio-space/inkwell/protocol/trust"
)

// ErrUnsupported identifies a future case without an implementation in this release.
var ErrUnsupported = errors.New("conformance: decoder not implemented")

type decoderSpec struct {
	required []string
	hasInput bool
	check    func(*referenceCase) error
}

var decoderTable = map[string]decoderSpec{
	"bulk":                  {hasInput: true, check: (*referenceCase).bulk},
	"bridge_envelope":       {hasInput: true, check: (*referenceCase).bridge},
	"trust_op":              {hasInput: true, check: (*referenceCase).op},
	"trust_op+apply":        {hasInput: true, check: (*referenceCase).op},
	"trust_sync":            {hasInput: true, check: (*referenceCase).sync},
	"attestation":           {hasInput: true, check: (*referenceCase).attestation},
	"attestation+verify":    {hasInput: true, check: (*referenceCase).attestation},
	"lobby_request":         {hasInput: true, check: (*referenceCase).request},
	"lobby_reply":           {hasInput: true, check: (*referenceCase).reply},
	"repo_message":          {hasInput: true, check: (*referenceCase).repo},
	"ticket_text":           {required: []string{"text"}, check: (*referenceCase).ticket},
	"public_key":            {check: (*referenceCase).key},
	"composite_signature":   {hasInput: true, check: (*referenceCase).composite},
	"signature":             {required: []string{"public_hex", "signed_bytes_hex"}, check: (*referenceCase).signature},
	"signature+key":         {required: []string{"public_hex", "signature_hex"}, check: (*referenceCase).signature},
	"":                      {required: []string{"public_hex", "signature_hex", "domain", "message_hex"}, check: (*referenceCase).signature},
	"peer_id":               {required: []string{"peer_id"}, check: (*referenceCase).peer},
	"trust_fold":            {required: []string{"members"}, check: (*referenceCase).fold},
	"trust_op_v3+verify":    {hasInput: true, check: (*referenceCase).opV3},
	"trust_list":            {check: (*referenceCase).listV3},
	"attestation_v2+verify": {hasInput: true, check: (*referenceCase).attestationV2},
	"link_proof+verify":     {hasInput: true, check: (*referenceCase).linkProof},
}

func fixture() (*trust.List, trust.ProjectID, error) {
	data, err := vectorsData("trust.json")
	if err != nil {
		return nil, trust.ProjectID{}, err
	}
	var f struct {
		Vectors []struct {
			ID    string `json:"id"`
			Input string `json:"input_hex"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, trust.ProjectID{}, err
	}
	var list *trust.List
	var id trust.ProjectID
	for _, v := range f.Vectors {
		if v.ID != "op-genesis" && v.ID != "op-add-writer" {
			continue
		}
		b, err := hex.DecodeString(v.Input)
		if err != nil {
			return nil, id, err
		}
		o, err := trust.Decode(b)
		if err != nil {
			return nil, id, err
		}
		if v.ID == "op-genesis" {
			id = trust.ProjectID(o.Hash())
			list = trust.New(id)
		}
		if list == nil {
			return nil, id, errors.New("missing genesis fixture")
		}
		if err := list.Apply(o); err != nil {
			return nil, id, err
		}
	}
	if list == nil || len(list.Members()) < 2 {
		return nil, id, errors.New("missing trust fixture members")
	}
	return list, id, nil
}

// Reference checks a vector against this release's codecs, signatures and fold.
func Reference(v Vector) error {
	c, err := newReferenceCase(v)
	if err != nil {
		return err
	}
	if err := c.run(); err != nil {
		return err
	}
	return c.verify()
}

func newReferenceCase(v Vector) (*referenceCase, error) {
	list, id, err := fixture()
	if err != nil {
		return nil, err
	}
	c := &referenceCase{vector: v, list: list, project: id}
	if _, ok := v.Fields["input_hex"]; ok {
		c.input = c.unhex(c.inputHex())
	}
	if _, ok := v.Fields["expect"]; ok {
		if err := v.Decode("expect", &c.expect); err != nil {
			return nil, err
		}
		if c.expect == nil {
			return nil, errors.New("null expectations")
		}
	}
	return c, nil
}

func (c *referenceCase) run() error {
	v := c.vector
	spec, ok := decoderTable[v.Decoder]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnsupported, v.Decoder)
	}
	for _, k := range spec.required {
		if raw, ok := c.expect[k]; !ok || bytes.Equal(raw, []byte("null")) {
			return fmt.Errorf("missing expectation %s", k)
		}
	}
	if v.Decoder == "signature+key" {
		if _, signed := c.expect["signed_bytes_hex"]; !signed {
			if _, plain := c.expect["message_hex"]; !plain {
				return errors.New("missing expectation signed_bytes_hex or message_hex")
			}
		}
	}
	if v.Decoder == "public_key" {
		if _, ok := c.expect["keys_hex"]; !ok {
			if spec.hasInput && c.input == nil {
				c.input = c.unhex(c.inputHex())
			}
		}
	} else if spec.hasInput && c.input == nil {
		c.input = c.unhex(c.inputHex())
	}
	return spec.check(c)
}

func (c *referenceCase) verify() error {
	wantHash := c.exp("blake3_hex") // read first: a malformed expectation must set fieldErr
	if c.fieldErr != nil {
		return c.fieldErr
	}
	if c.verdictChecked {
		return nil
	}
	if (c.err == nil) != (c.vector.Verdict == "accept") {
		if c.err != nil {
			return fmt.Errorf("verdict %s: %w", c.vector.Verdict, c.err)
		}
		return fmt.Errorf("expected %s, decoder accepted input", c.vector.Verdict)
	}
	// Spec (ADR 0034, verdict): an accepted input of a kind with an encoder re-encodes to the same
	// bytes. A missing re-encoding is a mismatch, never a skipped check.
	if c.err == nil && c.roundTrip && !bytes.Equal(c.encoded, c.input) {
		return errors.New("binary round trip mismatch")
	}
	if c.err == nil && wantHash != "" && (len(c.input) < 33 || hex.EncodeToString(c.input[1:33]) != wantHash) {
		return errors.New("blob hash mismatch")
	}
	return nil
}

type referenceCase struct {
	vector         Vector
	input, encoded []byte
	roundTrip      bool // the decoder has an encoder: an accepted input must re-encode identically
	list           *trust.List
	project        trust.ProjectID
	err            error
	fieldErr       error
	expect         map[string]json.RawMessage
	verdictChecked bool
}

func (c *referenceCase) unhex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		c.fieldErr = err
	}
	return b
}

func (c *referenceCase) inputHex() string {
	if bytes.Equal(c.vector.Fields["input_hex"], []byte("null")) {
		c.fieldErr = errors.New("null field input_hex")
	}
	var s string
	if err := c.vector.Decode("input_hex", &s); err != nil {
		c.fieldErr = err
	}
	return s
}

func (c *referenceCase) exp(k string) string {
	var s string
	if raw, ok := c.expect[k]; ok {
		if bytes.Equal(raw, []byte("null")) {
			c.fieldErr = fmt.Errorf("null expectation %s", k)
		}
		if err := json.Unmarshal(raw, &s); err != nil {
			c.fieldErr = err
		}
	}
	return s
}

func (c *referenceCase) bulk() error {
	c.roundTrip = true
	var m blob.Message
	m, c.err = blob.Decode(c.input)
	if c.err == nil {
		c.encoded, c.err = blob.Encode(m)
	}
	return nil
}

func (c *referenceCase) bridge() error {
	c.roundTrip = true
	var e bridge.Envelope
	e, c.err = bridge.Decode(c.input)
	if c.err == nil {
		c.encoded, c.err = bridge.Encode(e)
	}
	if c.err == nil && e.Kind == bridge.Links {
		return c.linksExpect(e.Payload)
	}
	return nil
}

// linksExpect checks the figures a Links vector announces: the number of
// entries n and their peers.
func (c *referenceCase) linksExpect(payload []byte) error {
	ls, err := bridge.DecodeLinks(payload)
	if err != nil {
		return err
	}
	peers := make([]string, len(ls))
	for i, l := range ls {
		peers[i] = string(l.Peer)
	}
	return c.matchExpect(map[string]any{"n": len(ls), "peers": peers})
}

func (c *referenceCase) repo() error {
	var ctx repo.Context
	if err := c.vector.Decode("context", &ctx); err != nil {
		return err
	}
	result, err := repo.Decode(c.input, ctx)
	switch c.vector.Verdict {
	case "accept":
		if err != nil {
			return err
		}
		if result.Ignored {
			return errors.New("unknown type ignored")
		}
		if err := c.repoExpect(result.Message); err != nil {
			return err
		}
	case "reject":
		if err == nil {
			return errors.New("decoder accepted a rejected message")
		}
	case "ignore":
		if err != nil {
			return fmt.Errorf("expected ignore: %w", err)
		}
		if !result.Ignored {
			return errors.New("expected an ignored message type")
		}
	default:
		return fmt.Errorf("unknown verdict %q", c.vector.Verdict)
	}
	c.verdictChecked = true
	return nil
}

func (c *referenceCase) repoExpect(m repo.Message) error {
	actual := map[string]any{"type": m.Type, "senderId": m.SenderID, "targetId": m.TargetID}
	switch m.Type {
	case "arrive", "welcome":
		if m.ProjectURL != "" {
			actual["projectUrl"] = m.ProjectURL
		}
	case "sync", "request", "ephemeral":
		actual["documentId"] = m.DocumentID
		actual["data_len"] = len(m.Data)
	case "doc-unavailable":
		actual["documentId"] = m.DocumentID
	case "history-request":
		have := make([]string, len(m.Have))
		for i, h := range m.Have {
			have[i] = hex.EncodeToString(h)
		}
		actual["documentId"] = m.DocumentID
		actual["have"] = have
		actual["max"] = m.Max
	case "history-page":
		actual["documentId"] = m.DocumentID
		actual["changes"] = m.Changes
		actual["last"] = m.Last
	}
	if m.Type == "ephemeral" {
		actual["sessionId"] = m.SessionID
		actual["count"] = m.Count
	}
	return c.matchExpect(actual)
}

// matchExpect checks that each expectation of the vector (but its reason) equals
// the actual value of the same key, compared as JSON.
func (c *referenceCase) matchExpect(actual map[string]any) error {
	encoded, err := json.Marshal(actual)
	if err != nil {
		return err
	}
	var got map[string]any
	if err := json.Unmarshal(encoded, &got); err != nil {
		return err
	}
	for key, raw := range c.expect {
		if key == "reason" {
			continue
		}
		var want any
		if err := json.Unmarshal(raw, &want); err != nil {
			return err
		}
		if !reflect.DeepEqual(got[key], want) {
			return fmt.Errorf("expectation %s: got %v, want %v", key, got[key], want)
		}
	}
	return nil
}

func (c *referenceCase) op() error {
	c.roundTrip = true
	var o trust.Op
	o, c.err = trust.Decode(c.input)
	if c.err == nil {
		c.encoded = trust.Encode(o)
		if h := c.exp("hash_hex"); h != "" && o.Hash().String() != h {
			return fmt.Errorf("hash mismatch")
		}
		if c.vector.Decoder == "trust_op+apply" {
			c.err = c.list.Apply(o)
		}
	}
	return nil
}

func (c *referenceCase) sync() error {
	_, c.err = trust.NewSync[string](c.list).OnMessage("conformance", c.input)
	return nil
}

func (c *referenceCase) attestation() error {
	c.roundTrip = true
	var a trust.Attestation
	a, c.err = trust.DecodeAttestation(c.input)
	if c.err == nil {
		c.encoded = trust.EncodeAttestation(a)
		if c.vector.Decoder == "attestation+verify" {
			c.err = c.list.Verify(a)
		}
	}
	return nil
}

func (c *referenceCase) request() error {
	c.roundTrip = true
	var r invite.Request
	r, c.err = invite.DecodeRequest(c.input)
	if c.err == nil {
		c.encoded = r.Encode()
	}
	return nil
}

func (c *referenceCase) reply() error {
	c.roundTrip = true
	var r invite.Reply
	r, c.err = invite.DecodeReply(c.input)
	if c.err == nil {
		c.encoded = r.Encode()
	}
	return nil
}

func (c *referenceCase) ticket() error {
	var t invite.Ticket
	t, c.err = invite.ParseText(c.exp("text"))
	if c.err == nil && t.Text() != c.exp("text") {
		return errors.New("ticket round trip")
	}
	return nil
}

func (c *referenceCase) key() error {
	var keys []string
	if raw, ok := c.expect["keys_hex"]; ok {
		if err := json.Unmarshal(raw, &keys); err != nil {
			return err
		}
		if len(keys) == 0 {
			return errors.New("empty keys")
		}
	}
	if len(keys) == 0 {
		keys = []string{c.inputHex()}
	}
	for _, k := range keys {
		e := sig.ValidatePublicKey(c.unhex(k))
		if (e == nil) != (c.vector.Verdict == "accept") {
			return fmt.Errorf("public key verdict: %w", e)
		}
	}
	c.verdictChecked = true
	return nil
}

func (c *referenceCase) signature() error {
	key := c.unhex(c.exp("public_hex"))
	msg := c.unhex(c.exp("signed_bytes_hex"))
	if _, ok := c.expect["signed_bytes_hex"]; !ok {
		msg = c.unhex(c.exp("message_hex"))
	}
	signature := c.unhex(c.exp("signature_hex"))
	if _, ok := c.expect["signature_hex"]; !ok {
		signature = c.unhex(c.inputHex())
	}
	if c.vector.Decoder == "" {
		msg = append([]byte("inkwell/"+c.exp("domain")+"/v1\x00"), c.unhex(c.exp("message_hex"))...)
	}
	if len(key) != 32 || sig.Verify(key, msg, signature) != nil {
		c.err = errors.New("signature rejected")
	}
	return nil
}

// composite checks a sigalg 2 signature (spec §3.5) under the raw ctx of its context: public_hex, ctx_hex,
// message_hex.
func (c *referenceCase) composite() error {
	var ctx struct {
		Public  string `json:"public_hex"`
		Context string `json:"ctx_hex"`
		Message string `json:"message_hex"`
	}
	if err := c.vector.Decode("context", &ctx); err != nil {
		return fmt.Errorf("composite context: %w", err)
	}
	c.err = sig.VerifyCompositeContext(c.unhex(ctx.Public), c.unhex(ctx.Context), c.unhex(ctx.Message), c.input)
	return nil
}

func (c *referenceCase) peer() error {
	// Ed25519 identity multihash: 00 24 08 01 12 20 || key (base58btc).
	raw := base58(c.exp("peer_id"))
	if len(raw) != 38 || !bytes.Equal(raw[:6], []byte{0, 36, 8, 1, 18, 32}) {
		c.err = errors.New("peer ID envelope")
	} else {
		c.err = sig.ValidatePublicKey(raw[6:])
	}
	return nil
}

// hybridContext is the context of the hybrid.json and attest_v2.json cases (spec §4.11.8, §4.12).
type hybridContext struct {
	Project string   `json:"project_hex"`
	Author  string   `json:"author_key_hex"`
	List    []string `json:"list_hex"`
}

func (c *referenceCase) hybridContext() (hybridContext, trust.ProjectID, error) {
	var ctx hybridContext
	if err := c.vector.Decode("context", &ctx); err != nil {
		return ctx, trust.ProjectID{}, fmt.Errorf("hybrid context: %w", err)
	}
	return ctx, trust.ProjectID(c.unhex(ctx.Project)), nil
}

// opV3 checks an op of version 3 (spec §4.11.1-§4.11.2) under the author's bound key of its context.
func (c *referenceCase) opV3() error {
	ctx, project, err := c.hybridContext()
	if err != nil {
		return err
	}
	c.roundTrip = true
	var o trust.Op
	o, c.err = trust.Decode(c.input)
	if c.err != nil {
		return nil
	}
	c.encoded = trust.Encode(o)
	if c.err = trust.VerifyV3(o, project, c.unhex(ctx.Author)); c.err != nil {
		return nil
	}
	for k, want := range map[string]string{"hash_hex": o.Hash().String(), "project_id_hex": o.Hash().String()} {
		if got := c.exp(k); got != "" && got != want {
			return fmt.Errorf("%s mismatch", k)
		}
	}
	return nil
}

// listV3 applies the ops of a trust_list case to a hybrid list (spec §4.11.3) and checks which are stored and the
// key bound to each device named.
func (c *referenceCase) listV3() error {
	_, project, err := c.hybridContext()
	if err != nil {
		return err
	}
	var inputs []string
	if err := c.vector.Decode("inputs_hex", &inputs); err != nil {
		return err
	}
	var exp struct {
		Ops []struct {
			Stored bool `json:"stored"`
		} `json:"ops"`
		Keys []struct {
			Public string `json:"public_hex"`
			Key    string `json:"key_sha256"`
		} `json:"keys"`
	}
	raw, err := json.Marshal(c.expect)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &exp); err != nil {
		return fmt.Errorf("trust_list expectations: %w", err)
	}
	if len(exp.Ops) != len(inputs) {
		return fmt.Errorf("trust_list expectations: %d ops for %d inputs", len(exp.Ops), len(inputs))
	}
	l := trust.NewV3(project)
	for i, in := range inputs {
		stored := false
		if o, e := trust.Decode(c.unhex(in)); e == nil {
			_ = l.Apply(o) // a refusal is the verdict under test
			stored = l.Has(o.Hash())
		}
		if stored != exp.Ops[i].Stored {
			return fmt.Errorf("op %d: stored %v", i, stored)
		}
	}
	for _, k := range exp.Keys {
		got := "none"
		if b := l.BoundKey(c.unhex(k.Public)); b != nil {
			h := sha256.Sum256(b)
			got = hex.EncodeToString(h[:])
		}
		if got != k.Key {
			return fmt.Errorf("bound key of %s: %s", k.Public, got)
		}
	}
	return nil
}

// attestationV2 checks an attestation of version 2 (spec §4.12) against the list of its context.
func (c *referenceCase) attestationV2() error {
	ctx, project, err := c.hybridContext()
	if err != nil {
		return err
	}
	l := trust.NewV3(project)
	for i, in := range ctx.List {
		o, e := trust.Decode(c.unhex(in))
		if e != nil {
			return fmt.Errorf("context list op %d: %w", i, e)
		}
		if e := l.Apply(o); e != nil {
			return fmt.Errorf("context list op %d: %w", i, e)
		}
	}
	c.roundTrip = true
	var a trust.Attestation
	a, c.err = trust.DecodeAttestation(c.input)
	if c.err == nil {
		c.encoded = trust.EncodeAttestation(a)
		c.err = l.Verify(a)
	}
	return nil
}

// linkProof verifies a link proof (spec §8.8.3) as the end of its context's role sees it.
func (c *referenceCase) linkProof() error {
	var ctx map[string]string
	if err := c.vector.Decode("context", &ctx); err != nil {
		return fmt.Errorf("link proof context: %w", err)
	}
	b := linkproof.Binding{Exporter: c.unhex(ctx["cb_hex"]), Client: c.unhex(ctx["client_hex"]), Server: c.unhex(ctx["server_hex"])}
	own := linkproof.Client
	if ctx["verifier_role"] == "server" {
		own = linkproof.Server
	}
	var e linkproof.Expect
	if k, ok := ctx["expected_key_hex"]; ok {
		e.Key = c.unhex(k)
	}
	if k, ok := ctx["expected_key_sha256"]; ok {
		e.KeySHA256 = c.unhex(k)
	}
	_, c.err = linkproof.Verify(c.input, own, b, e)
	return nil
}

func (c *referenceCase) fold() error {
	var inputs []string
	if err := c.vector.Decode("inputs_hex", &inputs); err != nil {
		return err
	}
	if len(inputs) == 0 {
		return errors.New("empty fold inputs")
	}
	var wanted []struct {
		Public    string     `json:"public_hex"`
		Role      trust.Role `json:"role"`
		Suspended bool       `json:"suspended"`
	}
	if err := json.Unmarshal(c.expect["members"], &wanted); err != nil {
		return err
	}
	if len(wanted) == 0 {
		return errors.New("empty expected members")
	}
	for pass := range 2 {
		fold := trust.New(c.project)
		ops := make([]trust.Op, 0, len(inputs))
		for _, s := range inputs {
			o, e := trust.Decode(c.unhex(s))
			if e != nil {
				return e
			}
			ops = append(ops, o)
		}
		if pass == 1 {
			slices.Reverse(ops)
		}
		for range ops {
			_, _ = fold.ApplyAll(ops)
		}
		got := fold.Members()
		if len(got) == 0 || len(got) != len(wanted) {
			return errors.New("fold member count")
		}
		for i, m := range got {
			if hex.EncodeToString(m.Pub) != wanted[i].Public || m.Role != wanted[i].Role || m.Suspended != wanted[i].Suspended {
				return errors.New("fold member mismatch")
			}
		}
	}
	return nil
}
