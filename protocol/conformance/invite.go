// SPDX-License-Identifier: MPL-2.0

package conformance

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/oioio-space/inkwell/protocol/invite"
)

func init() {
	decoderTable["lobby_decide"] = decoderSpec{check: (*referenceCase).lobbyDecide}
	decoderTable["lobby_retry"] = decoderSpec{check: (*referenceCase).lobbyRetry}
	decoderTable["invite_v2_code"] = decoderSpec{check: (*referenceCase).inviteCode}
	decoderTable["invite_v2_nameplate"] = decoderSpec{check: (*referenceCase).inviteNameplate}
	decoderTable["invite_v2_pake"] = decoderSpec{check: (*referenceCase).invitePake}
	decoderTable["invite_v2_transcript"] = decoderSpec{check: (*referenceCase).inviteTranscript}
	decoderTable["invite_v2_version"] = decoderSpec{check: (*referenceCase).inviteVersion}
	decoderTable["invite_v2_key"] = decoderSpec{check: (*referenceCase).inviteKey}
	decoderTable["invite_v2_sealed"] = decoderSpec{check: (*referenceCase).inviteSealed}
	decoderTable["invite_v2_end"] = decoderSpec{check: (*referenceCase).inviteEnd}
}

// inviteVerdict checks the verdict of an invitation v2 case (spec §8.4.8): an accepted input matches the expected
// fields; a refused one carries the expected error class (update, malformed, sealed).
func (c *referenceCase) inviteVerdict(err error, actual map[string]any) error {
	c.verdictChecked = true
	if c.vector.Verdict == "accept" {
		if err != nil {
			return fmt.Errorf("verdict accept: %w", err)
		}
		return c.matchExpect(actual)
	}
	if err == nil {
		return errors.New("expected reject, decoder accepted input")
	}
	classes := map[string]error{"update": invite.ErrNeedsUpdate, "malformed": invite.ErrMalformed, "sealed": invite.ErrSealedTicket}
	want, ok := classes[c.exp("error")]
	if !ok {
		return fmt.Errorf("unknown error class %q", c.exp("error"))
	}
	if !errors.Is(err, want) {
		return fmt.Errorf("error %w, want class %s", err, c.exp("error"))
	}
	return nil
}

func (c *referenceCase) v2Context() (map[string]string, error) {
	var ctx map[string]any
	if err := c.vector.Decode("context", &ctx); err != nil {
		return nil, fmt.Errorf("context: %w", err)
	}
	out := map[string]string{}
	for k, v := range ctx {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("context %s is not a string", k)
		}
		out[k] = s
	}
	return out, nil
}

func (c *referenceCase) inviteCode() error {
	np, b, err := invite.ParseCode(string(c.input))
	return c.inviteVerdict(err, map[string]any{"nameplate": np, "word_bytes": []int{int(b[0]), int(b[1]), int(b[2])}})
}

func (c *referenceCase) inviteNameplate() error {
	return c.inviteVerdict(invite.CheckNameplate(string(c.input)), map[string]any{"nameplate": string(c.input)})
}

func (c *referenceCase) invitePake() error {
	ctx, err := c.v2Context()
	if err != nil {
		return err
	}
	m, err := invite.DecodePakeBody(string(c.input), c.unhex(ctx["own_pake_hex"]))
	return c.inviteVerdict(err, map[string]any{"pake_hex": hex.EncodeToString(m)})
}

func (c *referenceCase) inviteTranscript() error {
	ctx, err := c.v2Context()
	if err != nil {
		return err
	}
	t := invite.Transcript(ctx["nameplate"], ctx["side_host"], ctx["side_joiner"], c.unhex(ctx["pake_host_hex"]),
		c.unhex(ctx["pake_joiner_hex"]), c.unhex(ctx["public_key_hex"]))
	return c.inviteVerdict(nil, map[string]any{"transcript_hex": hex.EncodeToString(t[:])})
}

func (c *referenceCase) inviteVersion() error {
	return c.inviteVerdict(invite.DecodeVersion(c.input), map[string]any{})
}

func (c *referenceCase) inviteKey() error {
	pk, err := invite.DecodeKeyMessage(c.input)
	return c.inviteVerdict(err, map[string]any{"public_key_hex": hex.EncodeToString(pk)})
}

func (c *referenceCase) inviteSealed() error {
	ctx, err := c.v2Context()
	if err != nil {
		return err
	}
	key, err := invite.NewJoinerKey(c.unhex(ctx["seed_hex"]))
	if err != nil {
		return err
	}
	t, err := invite.OpenSealed(c.input, key, c.unhex(ctx["transcript_hex"]), c.unhex(ctx["k_hex"]))
	return c.inviteVerdict(err, map[string]any{"ticket": t.Text()})
}

func (c *referenceCase) inviteEnd() error {
	ctx, err := c.v2Context()
	if err != nil {
		return err
	}
	if ctx["side"] != "host" && ctx["side"] != "joiner" {
		return fmt.Errorf("context side %q", ctx["side"])
	}
	r, err := invite.DecodeEnd(c.input, ctx["side"] == "host")
	names := map[invite.EndResult]string{invite.EndDone: "done", invite.EndUpdate: "update", invite.EndInvalid: "invalid"}
	return c.inviteVerdict(err, map[string]any{"result": names[r]})
}

// pickName returns the value names maps name to, or an error naming the field.
func pickName[T any](field, name string, names map[string]T) (T, error) {
	v, ok := names[name]
	if !ok {
		var zero T
		return zero, fmt.Errorf("context: %s %q", field, name)
	}
	return v, nil
}

// lobbyDecide checks the host's decision on one lobby request (spec §8.2.1-§8.2.4, rules IV-1 to IV-4).
func (c *referenceCase) lobbyDecide() error {
	var in struct {
		Kind       string `json:"kind"`
		Ticket     string `json:"ticket"`
		Waiting    string `json:"waiting"`
		End        string `json:"end"`
		Remembered string `json:"remembered"`
		Member     bool   `json:"member"`
		Visible    bool   `json:"visible"`
		SignOK     bool   `json:"sign_ok"`
		ElapsedMs  int64  `json:"elapsed_ms"`
	}
	if err := c.vector.Decode("context", &in); err != nil {
		return fmt.Errorf("context: %w", err)
	}
	s := invite.Situation{
		Member: in.Member, Visible: in.Visible, SignOK: in.SignOK,
		Elapsed: ms(in.ElapsedMs),
	}
	var err error
	if s.Stage, err = pickName("kind", in.Kind, map[string]invite.Stage{
		"hello": invite.StageHello, "ask": invite.StageAsk, "redeem": invite.StageRedeem, "answer": invite.StageAnswer,
	}); err != nil {
		return err
	}
	if s.Ticket, err = pickName("ticket", in.Ticket, map[string]bool{"outstanding": true, "none": false}); err != nil {
		return err
	}
	if s.Waiting, err = pickName("waiting", in.Waiting, map[string]invite.Waiting{
		"none": invite.WaitingNone, "same_peer": invite.WaitingSamePeer, "full": invite.WaitingFull,
	}); err != nil {
		return err
	}
	if s.End, err = pickName("end", in.End, map[string]invite.End{
		"none": invite.EndNone, "accept": invite.EndAccept, "decline": invite.EndDecline,
		"timeout": invite.EndTimeout, "window": invite.EndWindow, "stream": invite.EndStream,
	}); err != nil {
		return err
	}
	if s.Remembered, err = pickName("remembered", in.Remembered, map[string]invite.Reason{
		"none": 0, "declined": invite.ReasonDeclined, "no_answer": invite.ReasonNoAnswer,
	}); err != nil {
		return err
	}
	d := invite.Decide(s)
	if err := c.verdictIs(true); err != nil { // a decision is always accepted
		return err
	}
	answers := map[invite.Answer]string{
		invite.AnswerNone: "none", invite.AnswerHello: "hello", invite.AnswerWelcome: "welcome",
		invite.AnswerRefused: "refused", invite.AnswerWait: "wait",
	}
	if err := c.matchExpect(map[string]any{"reply": answers[d.Answer], "sign": d.Sign, "consume": d.Consume}); err != nil {
		return err
	}
	// matchExpect leaves "reason" out, a text elsewhere; here it is the registered reason of §20.7 (0: none).
	var reason int
	if err := json.Unmarshal(c.expect["reason"], &reason); err != nil {
		return fmt.Errorf("expectation reason: %w", err)
	}
	if reason != int(d.Reason) {
		return fmt.Errorf("expectation reason: got %d, want %d", d.Reason, reason)
	}
	return nil
}

// lobbyRetry checks the joiner's next step after one attempt (spec §8.2.3, rule IV-5).
func (c *referenceCase) lobbyRetry() error {
	var in struct {
		Request   string `json:"request"`
		Result    string `json:"result"`
		Reason    int    `json:"reason"`
		Attempts  int    `json:"attempts"`
		ElapsedMs int64  `json:"elapsed_ms"`
	}
	if err := c.vector.Decode("context", &in); err != nil {
		return fmt.Errorf("context: %w", err)
	}
	kind, err := pickName("request", in.Request, map[string]invite.RequestKind{"redeem": invite.KindRedeem, "ask": invite.KindAsk})
	if err != nil {
		return err
	}
	result, err := pickName("result", in.Result, map[string]invite.Result{
		"welcome": invite.ResultWelcome, "refused": invite.ResultRefused,
		"transport": invite.ResultTransport, "invalid_reply": invite.ResultInvalidReply,
	})
	if err != nil {
		return err
	}
	if (result == invite.ResultRefused) != (in.Reason != 0) {
		return fmt.Errorf("context: reason %d with result %s", in.Reason, in.Result)
	}
	n := invite.NextAttempt(kind, result, in.Attempts, ms(in.ElapsedMs))
	if err := c.verdictIs(true); err != nil {
		return err
	}
	actions := map[invite.Action]string{invite.ActionDone: "done", invite.ActionRetry: "retry", invite.ActionStop: "stop"}
	outcomes := map[invite.Outcome]string{
		invite.OutcomeNone: "", invite.OutcomeClosed: "closed", invite.OutcomeRefused: "refused",
		invite.OutcomeInvalidReply: "invalid_reply",
	}
	return c.matchExpect(map[string]any{"action": actions[n.Action], "after_ms": n.After.Milliseconds(), "outcome": outcomes[n.Outcome]})
}
