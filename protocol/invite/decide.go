// SPDX-License-Identifier: MPL-2.0

package invite

import (
	"time"

	transport "github.com/oioio-space/inkwell/protocol"
)

// The lobby's decisions (spec §8.2.1-§8.2.4, rules IV-1 to IV-8; model docs/protocol/tla/Invitation.tla). They are
// pure: the host gathers what it sees at the moment it decides into a [Situation], and the joiner what an attempt
// gave; time is passed in, never read.
const (
	// DecisionTimeout is D_dec (rule IV-3).
	DecisionTimeout = transport.LobbyDecisionTimeout
	// AskTimeout is T_ask (rule IV-4).
	AskTimeout = transport.LobbyAskTimeout
	// WelcomeInterval is the least time between two Welcomes to one peer (rule IV-8).
	WelcomeInterval = transport.LobbyWelcomeInterval
	// RetryAttempts bounds the attempts of one request, the first included (rule IV-5).
	RetryAttempts = transport.LobbyRetryAttempts
	// RetryDelay is the wait before the first retry, doubled before each next one (rule IV-5).
	RetryDelay = transport.LobbyRetryDelay
)

// Stage says what the host decides on.
type Stage byte

// The stages of a lobby request at the host.
const (
	// StageHello is a Hello just read.
	StageHello Stage = iota + 1
	// StageAsk is an Ask just read.
	StageAsk
	// StageRedeem is a Redeem just read.
	StageRedeem
	// StageAnswer is a waiting Ask that ends, by [Situation.End].
	StageAnswer
)

// Waiting is what already waits for a person when an Ask arrives.
type Waiting byte

// The waiting states of [Situation.Waiting].
const (
	// WaitingNone: room for this peer's Ask.
	WaitingNone Waiting = iota
	// WaitingSamePeer: an Ask of this peer already waits.
	WaitingSamePeer
	// WaitingFull: as many Asks wait as the host takes.
	WaitingFull
)

// End is how a waiting Ask ended (rule IV-4).
type End byte

// The ends of a waiting Ask.
const (
	// EndNone: it has not ended.
	EndNone End = iota
	// EndAccept: a person accepted it; the decision of IV-3 follows.
	EndAccept
	// EndDecline: a person refused it.
	EndDecline
	// EndTimeout: nobody answered within [AskTimeout].
	EndTimeout
	// EndWindow: the window « visible » ended, by itself or closed by a person.
	EndWindow
	// EndStream: its stream ended; the request is withdrawn.
	EndStream
)

// Situation is the host's view of one request at the moment it decides.
type Situation struct {
	// Elapsed is the time since the request was read (an Ask: since its acceptance).
	Elapsed time.Duration
	// SinceWelcome is the time since this peer's last Welcome; negative when there was none.
	SinceWelcome time.Duration
	// Stage says what is decided.
	Stage Stage
	// Waiting is what waits already (StageAsk).
	Waiting Waiting
	// End is how the Ask ended (StageAnswer).
	End End
	// Member: the requester's authenticated key has a role in the list (§4.9), suspended or not.
	Member bool
	// Visible: the window « visible » is open.
	Visible bool
	// Ticket: the secret names an outstanding ticket of the host, for this project, before its expiry (StageRedeem).
	Ticket bool
	// Fits: the Welcome of the current list plus one Add (at most [trust.MaxOpSize] bytes and its 4-byte length)
	// fits in [MaxReply].
	Fits bool
	// FitsNow: the Welcome of the current list fits in [MaxReply]. Fits implies FitsNow.
	FitsNow bool
	// SignOK: signing, applying and writing the Add succeeds. A host decides with true, and decides again with
	// false when its signature failed.
	SignOK bool
}

// Answer is what the host sends back.
type Answer byte

// The answers of a [Decision].
const (
	// AnswerNone: no answer, the stream is reset.
	AnswerNone Answer = iota
	// AnswerHello: the host says who it is.
	AnswerHello
	// AnswerWelcome: the Welcome of the list.
	AnswerWelcome
	// AnswerRefused: a Refused with [Decision.Reason].
	AnswerRefused
	// AnswerWait: the Ask is registered and waits for a person.
	AnswerWait
)

// Decision is the host's decision on a [Situation].
type Decision struct {
	// Answer is what is sent back.
	Answer Answer
	// Reason is set for [AnswerRefused].
	Reason Reason
	// Sign: an Add of the requester is signed and applied before the Welcome.
	Sign bool
	// Consume: the ticket is consumed, with the Welcome (and in the same step as the Add, when one is signed).
	Consume bool
}

func refused(r Reason) Decision { return Decision{Answer: AnswerRefused, Reason: r} }

// Decide returns the host's decision on s (rules IV-1 to IV-4 and IV-8). A refusal and no answer change nothing: only
// a stranger's Redeem of an outstanding ticket or an accepted Ask signs, and only a Redeem answered by a Welcome
// consumes its outstanding ticket (a member's too, IV-2: an invitation works once).
func Decide(s Situation) Decision {
	switch s.Stage {
	case StageHello:
		if s.Visible {
			return Decision{Answer: AnswerHello}
		}
		return Decision{}
	case StageAsk:
		if !s.Member {
			switch {
			case !s.Visible:
				return Decision{}
			case s.Waiting != WaitingNone:
				return refused(ReasonBusy)
			}
			return Decision{Answer: AnswerWait}
		}
	case StageAnswer:
		switch s.End {
		case EndAccept:
		case EndDecline, EndTimeout, EndWindow:
			return refused(ReasonDeclined)
		default:
			return Decision{} // withdrawn with its stream (IV-4)
		}
	case StageRedeem:
	default:
		return Decision{}
	}
	// IV-3, in order; IV-8 bounds the Welcomes.
	tooSoon := s.SinceWelcome >= 0 && s.SinceWelcome < WelcomeInterval
	if s.Member { // IV-2: the Welcome of the current list, nothing signed; the ticket presented has served
		switch {
		case tooSoon:
			return Decision{}
		case !s.FitsNow:
			return refused(ReasonTooLarge)
		}
		return Decision{Answer: AnswerWelcome, Consume: s.Stage == StageRedeem && s.Ticket}
	}
	switch {
	case s.Stage == StageRedeem && !s.Ticket:
		return refused(ReasonInvalid)
	case !s.Fits:
		return refused(ReasonTooLarge)
	case s.Elapsed >= DecisionTimeout || !s.SignOK:
		return refused(ReasonFailed)
	case tooSoon:
		return Decision{}
	}
	return Decision{Answer: AnswerWelcome, Sign: true, Consume: s.Stage == StageRedeem}
}

// SizeMatters reports whether Decide's answer on s depends on the size of the Welcome (Fits, FitsNow): when it does
// not, the host need not measure the list. A member's request refused by IV-8 and a stranger's Redeem without a
// ticket are decided before any size.
func SizeMatters(s Situation) bool {
	s.Fits, s.FitsNow = true, true
	all := Decide(s)
	s.Fits = false
	now := Decide(s)
	s.FitsNow = false
	return all != now || now != Decide(s)
}

// Result is what one attempt of the joiner gave.
type Result byte

// The results of an attempt.
const (
	// ResultWelcome: a Welcome that verifies.
	ResultWelcome Result = iota + 1
	// ResultRefused: a Refused.
	ResultRefused
	// ResultTransport: the stream reset, no answer before the attempt's deadline, or the connection closed.
	ResultTransport
	// ResultInvalidReply: a reply that is malformed or does not verify.
	ResultInvalidReply
)

// Action is the joiner's next step.
type Action byte

// The actions of a [Next].
const (
	// ActionDone: joined.
	ActionDone Action = iota + 1
	// ActionRetry: reconnect and send the same request again after [Next.After].
	ActionRetry
	// ActionStop: the request ends with [Next.Outcome].
	ActionStop
)

// Outcome is what the person sees when a request stops.
type Outcome byte

// The outcomes of a stopped request.
const (
	// OutcomeNone: not stopped.
	OutcomeNone Outcome = iota
	// OutcomeClosed: no attempt is possible any more, « connexion perdue ».
	OutcomeClosed
	// OutcomeRefused: the host refused.
	OutcomeRefused
	// OutcomeInvalidReply: the host's reply is malformed or does not verify.
	OutcomeInvalidReply
)

// Next is the joiner's next step after an attempt.
type Next struct {
	// After is the wait before the retry (ActionRetry).
	After time.Duration
	// Action is the step.
	Action Action
	// Outcome is set for ActionStop.
	Outcome Outcome
}

// Deadline returns the start budget of a request of kind, from its first send, which is also each attempt's own
// deadline from its send (rules IV-5, IV-7): 30 s for a Redeem, 150 s for an Ask. Any other kind has no retry.
func Deadline(kind RequestKind) time.Duration {
	if kind == KindAsk {
		return transport.LobbyAskDeadline
	}
	return transport.LobbyRedeemDeadline
}

// NextAttempt returns the joiner's next step (rule IV-5) after its attempts-th attempt of a request of kind gave
// result, elapsed after the first send. Only a transport failure is retried, after 2, 4 then 8 s, at most
// [RetryAttempts] attempts in all, each starting within [Deadline] of the first send.
func NextAttempt(kind RequestKind, result Result, attempts int, elapsed time.Duration) Next {
	switch result {
	case ResultWelcome:
		return Next{Action: ActionDone}
	case ResultRefused:
		return Next{Action: ActionStop, Outcome: OutcomeRefused}
	case ResultTransport:
	default:
		return Next{Action: ActionStop, Outcome: OutcomeInvalidReply}
	}
	if attempts < 1 || attempts >= RetryAttempts {
		return Next{Action: ActionStop, Outcome: OutcomeClosed}
	}
	after := RetryDelay << (attempts - 1)
	if elapsed+after >= Deadline(kind) {
		return Next{Action: ActionStop, Outcome: OutcomeClosed}
	}
	return Next{Action: ActionRetry, After: after}
}
