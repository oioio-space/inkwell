// SPDX-License-Identifier: MPL-2.0

package conformance

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/oioio-space/inkwell/protocol/invite"
	"github.com/oioio-space/inkwell/protocol/trust"
)

// The decoders of lobby2.json (spec §8.9.8): ticket v2 (§8.3), the lobby 2.0.0 request and its bind rule (§8.9.2),
// the Welcome stream (§8.9.3), its delays and IV-8's byte budget (§8.9.5), through protocol/invite.
func init() {
	decoderTable["ticket_v2"] = decoderSpec{check: (*referenceCase).ticketV2}
	decoderTable["lobby_request_v2+bind"] = decoderSpec{hasInput: true, check: (*referenceCase).requestV2}
	decoderTable["lobby_reply_v2"] = decoderSpec{check: (*referenceCase).replyV2}
	decoderTable["lobby_welcome_v2"] = decoderSpec{hasInput: true, check: (*referenceCase).welcomeV2}
	decoderTable["lobby_ask_check"] = decoderSpec{check: (*referenceCase).askCheck}
	decoderTable["lobby_welcome_timing"] = decoderSpec{check: (*referenceCase).welcomeTiming}
	decoderTable["lobby_welcome_budget"] = decoderSpec{check: (*referenceCase).welcomeBudget}
}

// ticketV2 parses context.text as a ticket of version 2 and checks the fields it announces.
func (c *referenceCase) ticketV2() error {
	ctx, err := c.v2Context()
	if err != nil {
		return err
	}
	t, perr := invite.ParseTextV2(ctx["text"])
	if err := c.verdictIs(perr == nil); err != nil || perr != nil {
		return err // a refusal the vector expects is a pass
	}
	return c.matchExpect(map[string]any{
		"project_hex": hex.EncodeToString(t.Project[:]), "host": string(t.Host),
		"host_key_sha256": hex.EncodeToString(t.HostKeySHA256[:]), "role": int(t.Role), "naddr": len(t.Addrs),
		"person": t.Person != nil,
	})
}

// requestV2 decodes a request of version 2 and applies the bind rule to the link's proven key and, for a member, its
// bound key (context.bound_key_hex): malformed, reset or serve, with the key the Add carries.
func (c *referenceCase) requestV2() error {
	ctx, err := c.v2Context()
	if err != nil {
		return err
	}
	got := map[string]any{"result": "malformed"}
	req, err := invite.DecodeRequestV2(c.input)
	if err == nil {
		if !bytes.Equal(req.Encode(), c.input) {
			return errors.New("binary round trip mismatch")
		}
		bound, member := ctx["bound_key_hex"]
		key, err := req.Bind(c.unhex(ctx["proven_key_hex"]), member, c.unhex(bound))
		switch {
		case errors.Is(err, invite.ErrReset):
			got["result"] = "reset"
		case err != nil:
			return err
		default:
			got["result"], got["kind"] = "serve", map[invite.RequestKind]string{
				invite.KindHello: "hello", invite.KindAsk: "ask", invite.KindRedeem: "redeem",
			}[req.Kind]
			if key != nil {
				h := sha256.Sum256(key)
				got["key_sha256"] = hex.EncodeToString(h[:])
			}
		}
	}
	if err := c.verdictIs(got["result"] == "serve"); err != nil {
		return err
	}
	return c.matchExpect(got)
}

// replyV2 reads context.input_hex as a one-object reply of the lobby 2.0.0 (§8.9.1, block PQ1d2c4c): a Hello, whose
// strings are read as they are on the wire and as shown (the cleaned name, or the cleaned machine when the cleaned name
// is empty), or a Refused and its reason (§20.7). A malformed reply is a reject.
func (c *referenceCase) replyV2() error {
	ctx, err := c.v2Context()
	if err != nil {
		return err
	}
	input, ok := ctx["input_hex"]
	if !ok {
		return errors.New("context: no input_hex")
	}
	raw := c.unhex(input)
	rep, derr := invite.DecodeReply(raw)
	if err := c.verdictIs(derr == nil); err != nil || derr != nil {
		return err
	}
	if !bytes.Equal(rep.Encode(), raw) {
		return errors.New("binary round trip mismatch")
	}
	switch rep.Kind {
	case invite.ReplyHello:
		return c.matchExpect(map[string]any{
			"kind": "hello", "machine": rep.Machine, "title": rep.Title, "name": rep.Name,
			"shown": cmp.Or(invite.CleanName(rep.Name), invite.CleanName(rep.Machine)),
		})
	case invite.ReplyRefused:
		// matchExpect leaves "reason" out; here it is the registered reason of §20.7.
		var reason int
		if err := json.Unmarshal(c.expect["reason"], &reason); err != nil {
			return fmt.Errorf("expectation reason: %w", err)
		}
		if reason != int(rep.Reason) {
			return fmt.Errorf("expectation reason: got %d, want %d", rep.Reason, reason)
		}
		return c.matchExpect(map[string]any{"kind": "refused"})
	}
	return fmt.Errorf("an accepted reply of kind %d", rep.Kind)
}

// welcomeV2 reads the input as a Welcome stream for the joiner of the context: where it stops and at which step of
// §8.9.3, or the list it joins.
func (c *referenceCase) welcomeV2() error {
	ctx, err := c.v2Context()
	if err != nil {
		return err
	}
	j := invite.Joiner{Public: c.unhex(ctx["own_public_hex"]), Key: c.unhex(ctx["own_key_hex"])}
	if h, ok := ctx["host_hex"]; ok { // an Ask: the host of the connection and the key it proved (step 8, PQ1d2c6)
		j.Host, j.HostKey = c.unhex(h), c.unhex(ctx["host_key_hex"])
	}
	if p := c.unhex(ctx["project_hex"]); len(p) > 0 {
		j.Project = new(trust.ProjectID(p))
	}
	l, rerr := invite.ReadWelcomeV2(bytes.NewReader(c.input), j, nil)
	if err := c.verdictIs(rerr == nil); err != nil {
		return err
	}
	if rerr == nil {
		pid := l.Project()
		return c.matchExpect(map[string]any{"result": "joined", "ops": l.Len(), "project_id_hex": hex.EncodeToString(pid[:])})
	}
	we, ok := errors.AsType[*invite.WelcomeError](rerr)
	if !ok {
		return fmt.Errorf("not a verification failure: %w", rerr)
	}
	var at any = we.Object
	switch {
	case we.Step == 1:
		at = "header"
	case we.Step >= 6:
		at = "end"
	}
	return c.matchExpect(map[string]any{"result": "stop", "at": at, "step": we.Step})
}

// askCheck is the joiner's comparison before it writes an Ask (§8.9.6, AV-1, AV-2, block PQ1d2c6): it sends when the words
// of context.host_hex and proven_key_hex are those of context.entry, and stops otherwise, because the entry does not read
// or because the words differ.
func (c *referenceCase) askCheck() error {
	ctx, err := c.v2Context()
	if err != nil {
		return err
	}
	got := map[string]any{"result": "send"}
	switch err := invite.AskCheck(c.unhex(ctx["host_hex"]), c.unhex(ctx["proven_key_hex"]), ctx["entry"]); {
	case errors.Is(err, invite.ErrEntryIllegible):
		got["result"], got["why"] = "stop", "entry-illegible"
	case errors.Is(err, invite.ErrWordsDiffer):
		got["result"], got["why"] = "stop", "words-differ"
	case err != nil:
		return err
	}
	if err := c.verdictIs(true); err != nil {
		return err
	}
	return c.matchExpect(got)
}

// welcomeTiming says whether a Welcome body of context.total bytes is cut elapsed_ms after its header and idle_ms
// after its last whole object.
func (c *referenceCase) welcomeTiming() error {
	var in struct {
		Total     int   `json:"total"`
		ElapsedMs int64 `json:"elapsed_ms"`
		IdleMs    int64 `json:"idle_ms"`
	}
	if err := c.vector.Decode("context", &in); err != nil {
		return fmt.Errorf("context: %w", err)
	}
	var header time.Time
	now := header.Add(ms(in.ElapsedMs))
	cut := !now.Before(invite.WelcomeDeadline(header, now.Add(-ms(in.IdleMs)), in.Total))
	if err := c.verdictIs(true); err != nil {
		return err
	}
	return c.matchExpect(map[string]any{"cut": cut})
}

// welcomeBudget replays the script of one member device against an [invite.Budget]: each request is served or reset
// as it expects; an end refunds the Welcome last served.
func (c *referenceCase) welcomeBudget() error {
	var evs []struct {
		Op        string `json:"op"`
		Expect    string `json:"expect"`
		AtMs      int64  `json:"at_ms"`
		Total     int    `json:"total"`
		Written   int    `json:"written"`
		Admission bool   `json:"admission"`
	}
	if err := c.vector.Decode("events", &evs); err != nil {
		return fmt.Errorf("events: %w", err)
	}
	var b invite.Budget
	var g *invite.Grant
	var start time.Time
	for i, e := range evs {
		now := start.Add(ms(e.AtMs))
		switch e.Op {
		case "request":
			var ok bool
			g, ok = b.Reserve(now, e.Total, e.Admission)
			if got := pick(ok, "serve", "reset"); got != e.Expect {
				return fmt.Errorf("event %d (request at %d ms): %s, want %s", i, e.AtMs, got, e.Expect)
			}
		case "end":
			if g == nil {
				return fmt.Errorf("event %d: end without a served request", i)
			}
			g.End(now, e.Written)
		default:
			return fmt.Errorf("event %d: unknown op %q", i, e.Op)
		}
	}
	return c.verdictIs(true)
}
