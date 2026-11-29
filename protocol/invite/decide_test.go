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

// checkDecision returns the first rule s and d break: what any decision must keep (rules IV-1 to IV-4, IV-8).
func checkDecision(s invite.Situation, d invite.Decision) string {
	tooSoon := s.SinceWelcome >= 0 && s.SinceWelcome < invite.WelcomeInterval
	decides := s.Stage == invite.StageRedeem || (s.Stage == invite.StageAnswer && s.End == invite.EndAccept) ||
		(s.Stage == invite.StageAsk && s.Member)
	admissible := s.Fits && s.SignOK && s.Elapsed < invite.DecisionTimeout && !tooSoon && decides &&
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
	case d.Answer == invite.AnswerWelcome && tooSoon:
		return "IV-8: a second Welcome to one peer within 2 s"
	case d.Answer == invite.AnswerWelcome && !s.FitsNow:
		return "IV-2: a Welcome over 262 144 bytes"
	case decides && s.Member && !tooSoon && d.Answer != pick(s.FitsNow, invite.AnswerWelcome, invite.AnswerRefused):
		return "IV-3 order: a member's request is answered by its Welcome, or TooLarge"
	case decides && !s.Member && s.Stage == invite.StageRedeem && !s.Ticket && d.Reason != invite.ReasonInvalid:
		return "IV-3 order: a stranger's Redeem without an outstanding ticket is Invalid, whatever follows"
	case decides && !s.Member && (s.Stage != invite.StageRedeem || s.Ticket) && !s.Fits && d.Reason != invite.ReasonTooLarge:
		return "IV-3 order: a stranger's Welcome that would not fit is TooLarge, before the signature"
	case decides && !s.Member && (s.Stage != invite.StageRedeem || s.Ticket) && s.Fits && (!s.SignOK || s.Elapsed >= invite.DecisionTimeout) &&
		d.Reason != invite.ReasonFailed:
		return "IV-3 decision deadline: a signature that fails or comes past 10 s is Failed"
	case decides && !s.Member && (s.Stage != invite.StageRedeem || s.Ticket) && s.Fits && s.SignOK && s.Elapsed < invite.DecisionTimeout &&
		!tooSoon && !d.Sign:
		return "IV-1: an admissible stranger is not admitted"
	}
	return ""
}

func pick[T any](c bool, a, b T) T {
	if c {
		return a
	}
	return b
}

// TestDecideInvariants checks every decision over the whole finite domain of a Situation (rules IV-1 to IV-4, IV-8).
func TestDecideInvariants(t *testing.T) {
	bools := []bool{false, true}
	n := 0
	for stage := invite.StageHello; stage <= invite.StageAnswer; stage++ {
		for waiting := invite.WaitingNone; waiting <= invite.WaitingFull; waiting++ {
			for end := invite.EndNone; end <= invite.EndStream; end++ {
				for _, elapsed := range []time.Duration{0, invite.DecisionTimeout - time.Millisecond, invite.DecisionTimeout} {
					for _, since := range []time.Duration{-time.Millisecond, 0, invite.WelcomeInterval - time.Millisecond, invite.WelcomeInterval} {
						for flags := range 1 << 6 {
							b := func(i int) bool { return bools[flags>>i&1] }
							s := invite.Situation{
								Stage: stage, Waiting: waiting, End: end, Elapsed: elapsed, SinceWelcome: since,
								Member: b(0), Visible: b(1), Ticket: b(2), Fits: b(3), FitsNow: b(3) || b(4), SignOK: b(5),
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
	}
	t.Logf("%d situations", n)
}

// FuzzDecide checks the invariants of Decide and NextAttempt on arbitrary inputs, out-of-range ones included.
func FuzzDecide(f *testing.F) {
	f.Add(byte(invite.StageRedeem), byte(0), byte(0), byte(0b101100), int64(0), int64(-1), byte(invite.ResultTransport), 1)
	f.Add(byte(invite.StageAnswer), byte(0), byte(invite.EndAccept), byte(0b111001), int64(9999), int64(1999), byte(invite.ResultRefused), 4)
	f.Fuzz(func(t *testing.T, stage, waiting, end, flags byte, elapsedMs, sinceMs int64, result byte, attempts int) {
		b := func(i int) bool { return flags>>i&1 == 1 }
		s := invite.Situation{
			Stage: invite.Stage(stage), Waiting: invite.Waiting(waiting), End: invite.End(end),
			Elapsed: time.Duration(elapsedMs), SinceWelcome: time.Duration(sinceMs),
			Member: b(0), Visible: b(1), Ticket: b(2), Fits: b(3), FitsNow: b(3) || b(4), SignOK: b(5),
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

// TestSizeMatters: the requests decided before any size need no measure of the list (review finding 1); the others do.
func TestSizeMatters(t *testing.T) {
	base := invite.Situation{Stage: invite.StageRedeem, SignOK: true, SinceWelcome: -1}
	for _, c := range []struct {
		name string
		s    func(*invite.Situation)
		want bool
	}{
		{"a member's request refused for its rate (IV-8)", func(s *invite.Situation) { s.Member, s.SinceWelcome = true, time.Second }, false},
		{"a stranger's Redeem without a ticket (IV-1)", func(*invite.Situation) {}, false},
		{"a Hello", func(s *invite.Situation) { s.Stage, s.Visible = invite.StageHello, true }, false},
		{"a member's request (IV-2)", func(s *invite.Situation) { s.Member = true }, true},
		{"a stranger's Redeem of an outstanding ticket", func(s *invite.Situation) { s.Ticket = true }, true},
		{"an accepted Ask", func(s *invite.Situation) { s.Stage, s.End = invite.StageAnswer, invite.EndAccept }, true},
	} {
		s := base
		c.s(&s)
		if got := invite.SizeMatters(s); got != c.want {
			t.Errorf("SizeMatters(%s) = %v, want %v", c.name, got, c.want)
		}
	}
}
