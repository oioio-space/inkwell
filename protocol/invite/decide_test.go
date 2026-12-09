// SPDX-License-Identifier: MPL-2.0

package invite_test

import (
	"testing"
	"time"

	"github.com/oioio-space/inkwell/protocol/conformance"
	"github.com/oioio-space/inkwell/protocol/invite"
)

// runCorpus runs the cases of decoder in vectors/invite.json through the reference (Decide, NextAttempt, by
// protocol/conformance), here as well as in protocol/conformance, so that mutation testing of this package sees them.
func runCorpus(t *testing.T, decoder string) {
	t.Helper()
	mine := func(v conformance.Vector) bool { return v.File == "invite.json" && v.Decoder == decoder }
	results, err := conformance.Run(conformance.StepFromEnv(), func(v conformance.Vector) error {
		if !mine(v) {
			return nil
		}
		return conformance.Reference(v)
	})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range results {
		if !mine(r.Vector) {
			continue
		}
		n++
		if !r.Passed {
			var desc string
			_ = r.Vector.Decode("description", &desc)
			t.Errorf("%s: %s\n%v", r.Vector.ID, desc, r.Err)
		}
	}
	if n == 0 {
		t.Fatalf("invite.json has no %s case", decoder)
	}
}

// TestDecideVectors runs every lobby_decide case of invite.json through Decide (spec §8.2.1-§8.2.4).
func TestDecideVectors(t *testing.T) { runCorpus(t, "lobby_decide") }

// TestRetryVectors runs every lobby_retry case of invite.json through NextAttempt (spec §8.2.3, rule IV-5).
func TestRetryVectors(t *testing.T) { runCorpus(t, "lobby_retry") }

// checkDecision returns the first rule s and d break: what any decision must keep (rules IV-1 to IV-4).
func checkDecision(s invite.Situation, d invite.Decision) string {
	decides := s.Stage == invite.StageRedeem || (s.Stage == invite.StageAnswer && s.End == invite.EndAccept) ||
		(s.Stage == invite.StageAsk && s.Member)
	admissible := s.SignOK && s.Elapsed < invite.DecisionTimeout && decides &&
		(s.Stage != invite.StageRedeem || s.Ticket)
	switch {
	case d.Answer != invite.AnswerWelcome && (d.Sign || d.Consume):
		return "IV-3 refusal changed state: a refusal or no answer signed or consumed"
	case (d.Answer == invite.AnswerRefused) != (d.Reason != 0):
		return "IV-3: a reason without a refusal, or a refusal without a reason"
	case s.Member && d.Sign:
		return "IV-2: a member's request signed"
	case d.Consume && (s.Stage != invite.StageRedeem || !s.Ticket || (!d.Sign && !s.Member)):
		return "IV-3: a ticket consumed without the Add of a Redeem, or a member's Welcome to it"
	case s.Stage == invite.StageRedeem && s.Ticket && d.Answer == invite.AnswerWelcome && !d.Consume:
		return "IV-1: an outstanding ticket answered by a Welcome is not consumed (an invitation works once)"
	case d.Sign && !admissible:
		return "IV-3 order: an Add signed though a step before it failed"
	case d.Answer == invite.AnswerWelcome && !decides:
		return "IV-2: a Welcome to a request that does not decide (Hello, a stranger's Ask, an Ask that ended)"
	case decides && s.Member && d.Answer != invite.AnswerWelcome:
		return "IV-3 order: a member's request is answered by its Welcome"
	case decides && !s.Member && s.Stage == invite.StageRedeem && !s.Ticket && d.Reason != invite.ReasonInvalid:
		return "IV-3 order: a stranger's Redeem without an outstanding ticket is Invalid, whatever follows"
	case decides && !s.Member && (s.Stage != invite.StageRedeem || s.Ticket) && (!s.SignOK || s.Elapsed >= invite.DecisionTimeout) &&
		d.Reason != invite.ReasonFailed:
		return "IV-3 decision deadline: a signature that fails or comes past 10 s is Failed"
	case decides && !s.Member && (s.Stage != invite.StageRedeem || s.Ticket) && s.SignOK && s.Elapsed < invite.DecisionTimeout && !d.Sign:
		return "IV-1: an admissible stranger is not admitted"
	}
	return ""
}

// TestDecideInvariants checks every decision over the whole finite domain of a Situation (rules IV-1 to IV-4).
func TestDecideInvariants(t *testing.T) {
	bools := []bool{false, true}
	n := 0
	for stage := invite.StageHello; stage <= invite.StageAnswer; stage++ {
		for waiting := invite.WaitingNone; waiting <= invite.WaitingFull; waiting++ {
			for end := invite.EndNone; end <= invite.EndStream; end++ {
				for _, elapsed := range []time.Duration{0, invite.DecisionTimeout - time.Millisecond, invite.DecisionTimeout} {
					for flags := range 1 << 4 {
						b := func(i int) bool { return bools[flags>>i&1] }
						s := invite.Situation{
							Stage: stage, Waiting: waiting, End: end, Elapsed: elapsed,
							Member: b(0), Visible: b(1), Ticket: b(2), SignOK: b(3),
						}
						if why := checkDecision(s, invite.Decide(s)); why != "" {
							t.Fatalf("%s\nDecide(%+v) = %+v", why, s, invite.Decide(s))
						}
						n++
					}
				}
			}
		}
	}
	t.Logf("%d situations", n)
}

// FuzzDecide checks the invariants of Decide and NextAttempt on arbitrary inputs, out-of-range ones included.
func FuzzDecide(f *testing.F) {
	f.Add(byte(invite.StageRedeem), byte(0), byte(0), byte(0b1100), int64(0), byte(invite.ResultTransport), 1)
	f.Add(byte(invite.StageAnswer), byte(0), byte(invite.EndAccept), byte(0b1001), int64(9999), byte(invite.ResultRefused), 4)
	f.Fuzz(func(t *testing.T, stage, waiting, end, flags byte, elapsedMs int64, result byte, attempts int) {
		b := func(i int) bool { return flags>>i&1 == 1 }
		s := invite.Situation{
			Stage: invite.Stage(stage), Waiting: invite.Waiting(waiting), End: invite.End(end),
			Elapsed: time.Duration(elapsedMs),
			Member:  b(0), Visible: b(1), Ticket: b(2), SignOK: b(3),
		}
		d := invite.Decide(s)
		if invite.Stage(stage) < invite.StageHello || invite.Stage(stage) > invite.StageAnswer {
			if d != (invite.Decision{}) {
				t.Fatalf("Decide(unknown stage %d) = %+v, want no answer", stage, d)
			}
			return
		}
		if why := checkDecision(s, d); why != "" {
			t.Fatalf("%s\nDecide(%+v) = %+v", why, s, d)
		}
		for _, kind := range []invite.RequestKind{invite.KindRedeem, invite.KindAsk} {
			n := invite.NextAttempt(kind, invite.Result(result), attempts, time.Duration(elapsedMs))
			switch {
			case n.Action == invite.ActionRetry && (invite.Result(result) != invite.ResultTransport || attempts < 1 ||
				attempts >= invite.RetryAttempts || time.Duration(elapsedMs)+n.After >= invite.Deadline(kind) ||
				n.After != invite.RetryDelay<<(attempts-1)):
				t.Fatalf("IV-5: NextAttempt(%d, %d, %d, %d) = %+v: a retry out of the schedule", kind, result, attempts, elapsedMs, n)
			case (n.Action == invite.ActionStop) != (n.Outcome != invite.OutcomeNone):
				t.Fatalf("IV-5: NextAttempt(%d, %d, %d, %d) = %+v: a stop without an outcome", kind, result, attempts, elapsedMs, n)
			case n.Action == invite.ActionDone && invite.Result(result) != invite.ResultWelcome:
				t.Fatalf("IV-5: NextAttempt(%d, %d, %d, %d) = %+v: done without a Welcome", kind, result, attempts, elapsedMs, n)
			}
		}
	})
}

// TestDecideReasonPerCause: IV-4, the reason of a Refused is the cause of the Ask's end at the host, and nothing else
// (§8.2.2, model AskReason.tla ReasonIsCause): a person's refusal is Declined; T_ask and the end of the window are
// NoAnswer; the end of the stream is no reply; an acceptance is IV-3's. A refusal signs and consumes nothing.
func TestDecideReasonPerCause(t *testing.T) {
	for _, tc := range []struct {
		end    invite.End
		answer invite.Answer
		reason invite.Reason
	}{
		{invite.EndDecline, invite.AnswerRefused, invite.ReasonDeclined},
		{invite.EndTimeout, invite.AnswerRefused, invite.ReasonNoAnswer},
		{invite.EndWindow, invite.AnswerRefused, invite.ReasonNoAnswer},
		{invite.EndStream, invite.AnswerNone, 0},
		{invite.EndNone, invite.AnswerNone, 0},
		{invite.EndAccept, invite.AnswerWelcome, 0},
	} {
		for _, member := range []bool{false, true} {
			for _, visible := range []bool{false, true} {
				s := invite.Situation{Stage: invite.StageAnswer, End: tc.end, Member: member && tc.end == invite.EndAccept, Visible: visible, SignOK: true}
				d := invite.Decide(s)
				if d.Answer != tc.answer || d.Reason != tc.reason {
					t.Errorf("Decide(%+v) = %+v, want answer %d reason %d", s, d, tc.answer, tc.reason)
				}
				if tc.answer != invite.AnswerWelcome && (d.Sign || d.Consume) {
					t.Errorf("Decide(%+v) = %+v: a refusal changed state", s, d)
				}
			}
		}
	}
}

// TestDecideRememberedReason: §8.2.2 « Mémoire des refus »: a stranger's Ask while the window is open is answered by
// the reason remembered for the device, before the count of waiting requests (Busy); outside the window there is no
// reply; a member has its Welcome first (IV-2) and never a remembered reason.
func TestDecideRememberedReason(t *testing.T) {
	for _, r := range []invite.Reason{invite.ReasonDeclined, invite.ReasonNoAnswer} {
		for _, waiting := range []invite.Waiting{invite.WaitingNone, invite.WaitingSamePeer, invite.WaitingFull} {
			s := invite.Situation{Stage: invite.StageAsk, Visible: true, Waiting: waiting, Remembered: r}
			if d := invite.Decide(s); d != (invite.Decision{Answer: invite.AnswerRefused, Reason: r}) {
				t.Errorf("Decide(%+v) = %+v, want Refused %d, nothing signed", s, d, r)
			}
			s.Visible = false
			if d := invite.Decide(s); d != (invite.Decision{}) {
				t.Errorf("Decide(%+v) = %+v, want no reply outside the window", s, d)
			}
			s.Member = true
			if d := invite.Decide(s); d != (invite.Decision{Answer: invite.AnswerWelcome, Sign: false}) {
				t.Errorf("Decide(member %+v) = %+v, want the Welcome, nothing signed", s, d)
			}
		}
	}
	none := invite.Situation{Stage: invite.StageAsk, Visible: true}
	if d := invite.Decide(none); d.Answer != invite.AnswerWait {
		t.Errorf("Decide(%+v) = %+v, want the Ask to wait for a person", none, d)
	}
}
