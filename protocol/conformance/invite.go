// SPDX-License-Identifier: MPL-2.0

package conformance

import (
	"encoding/json"
	"fmt"

	"github.com/oioio-space/inkwell/protocol/invite"
)

func init() {
	decoderTable["lobby_decide"] = decoderSpec{check: (*referenceCase).lobbyDecide}
	decoderTable["lobby_retry"] = decoderSpec{check: (*referenceCase).lobbyRetry}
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

// lobbyDecide checks the host's decision on one lobby request (spec §8.2.1-§8.2.4, rules IV-1 to IV-4 and IV-8).
func (c *referenceCase) lobbyDecide() error {
	var in struct {
		Kind           string `json:"kind"`
		Ticket         string `json:"ticket"`
		Waiting        string `json:"waiting"`
		End            string `json:"end"`
		Member         bool   `json:"member"`
		Visible        bool   `json:"visible"`
		Fits           bool   `json:"fits"`
		FitsNow        bool   `json:"fits_now"`
		SignOK         bool   `json:"sign_ok"`
		ElapsedMs      int64  `json:"elapsed_ms"`
		SinceWelcomeMs int64  `json:"since_welcome_ms"`
	}
	if err := c.vector.Decode("context", &in); err != nil {
		return fmt.Errorf("context: %w", err)
	}
	s := invite.Situation{
		Member: in.Member, Visible: in.Visible, Fits: in.Fits, FitsNow: in.FitsNow, SignOK: in.SignOK,
		Elapsed: ms(in.ElapsedMs), SinceWelcome: ms(in.SinceWelcomeMs),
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
