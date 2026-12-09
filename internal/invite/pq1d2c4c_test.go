package invite_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/trust"
)

// Block PQ1d2c4c (spec §8.2.2 IV-4, §8.9.1; model docs/protocol/tla/AskReason.tla): the reason an Ask ends with is the
// cause of its end at the host, the memory of refusals replays the reason it answered, and Hello says the name the
// person chose when the window opened. Time-driven cases run in a synctest bubble: the host reads the bubble's clock,
// so T_ask and the end of the window are virtual seconds, never a real wait.

// timedProject is a project whose host reads the clock of the synctest bubble it is made in.
func timedProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	cfg := p.config()
	cfg.Now = time.Now
	p.host = invite.NewHost(cfg)
	return p
}

// askRow is one Ask of a device, served by the host in a goroutine.
type askRow struct {
	w      *answerLog
	done   chan struct{}
	cancel context.CancelFunc
	served bool // what ServeV2 returned; read once done is closed
}

// openAsk has dev ask p's host, and returns once the Ask is answered or waits for a person.
func openAsk(p *project, dev *identity.Device) *askRow {
	key := dev.MLDSAPublicKey()
	ctx, cancel := context.WithCancel(context.Background())
	row := &askRow{w: &answerLog{}, done: make(chan struct{}), cancel: cancel}
	host := p.host
	go func() {
		defer close(row.done)
		row.served = host.ServeV2(ctx, peerOf(dev), key, requestV2(invite.KindAsk, invite.Ticket{}, key), row.w)
	}()
	synctest.Wait()
	return row
}

// finished reports whether the host has answered or reset the Ask.
func (r *askRow) finished() bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

// fataler is what a test reports through: a *testing.T, or the *rapid.T of a model.
type fataler interface {
	Helper()
	Fatalf(format string, args ...any)
	Fatal(args ...any)
}

// reply is the Refused the host answered; it fails the test for anything else.
func (r *askRow) reply(t fataler) invite.Reply {
	t.Helper()
	if !r.finished() {
		t.Fatal("the Ask still waits, want an answer")
	}
	if !r.served {
		t.Fatal("the host reset the stream, want a Refused")
	}
	rep, err := invite.DecodeReply(r.w.bytes())
	if err != nil || rep.Kind != invite.ReplyRefused {
		t.Fatalf("the answer is %x (%v), want a Refused", r.w.bytes(), err)
	}
	return rep
}

// end cuts the stream of the Ask and waits for the host to let go of it.
func (r *askRow) end() {
	r.cancel()
	<-r.done
}

// person answers the only waiting request: a refusal, or an acceptance as a writer.
func person(t *testing.T, p *project, accept bool) {
	t.Helper()
	pend := p.host.Pending()
	if len(pend) != 1 {
		t.Fatalf("Pending() = %v, want one request", pend)
	}
	if err := p.host.Answer(pend[0].ID, pend[0].Words, accept, trust.RoleWriter); err != nil {
		t.Fatal(err)
	}
	synctest.Wait()
}

// TestAskEndReasonOnTheWire (IV-4): the reason the joiner reads is the host's cause: a person's refusal is Declined; T_ask,
// the window closed by a person and the window ending by itself are NoAnswer; the end of the stream is no reply.
func TestAskEndReasonOnTheWire(t *testing.T) {
	for _, tc := range []struct {
		name string
		want invite.Reason // 0: no reply
		end  func(t *testing.T, p *project, row *askRow)
		open time.Duration // how long the window has been open when the Ask arrives
	}{
		{"a person refuses", invite.ReasonDeclined, func(t *testing.T, p *project, _ *askRow) { person(t, p, false) }, 0},
		{"T_ask expires", invite.ReasonNoAnswer, func(*testing.T, *project, *askRow) { time.Sleep(invite.AskTimeout) }, 0},
		{"the window is closed", invite.ReasonNoAnswer, func(_ *testing.T, p *project, _ *askRow) { p.host.SetVisible(false, "") }, 0},
		{"the window ends by itself", invite.ReasonNoAnswer, func(*testing.T, *project, *askRow) { time.Sleep(time.Minute) }, invite.VisibleFor - time.Minute},
		{"the stream ends", 0, func(_ *testing.T, _ *project, row *askRow) { row.cancel() }, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := timedProject(t)
				p.host.SetVisible(true, "")
				time.Sleep(tc.open)
				row := openAsk(p, testDevice(t))
				if row.finished() || len(p.host.Pending()) != 1 {
					t.Fatalf("the Ask of a stranger does not wait for a person (pending %d)", len(p.host.Pending()))
				}
				tc.end(t, p, row)
				synctest.Wait()
				if tc.want == 0 {
					<-row.done
					if row.served || len(row.w.bytes()) != 0 {
						t.Errorf("the stream ended, the host answered %x (served %v), want no reply", row.w.bytes(), row.served)
					}
					return
				}
				if got := row.reply(t).Reason; got != tc.want {
					t.Errorf("%s: the Ask ended with reason %d, want %d", tc.name, got, tc.want)
				}
				if n := len(p.host.Pending()); n != 0 {
					t.Errorf("%s: %d requests still wait", tc.name, n)
				}
			})
		})
	}
}

// TestNoAnswerIsRemembered (IV-4, §8.2.2): a device whose Ask ended by T_ask is answered NoAnswer at once, the people
// not asked again, until T_ask after that end; then a person is asked again.
func TestNoAnswerIsRemembered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := timedProject(t)
		p.host.SetVisible(true, "")
		zoe := testDevice(t)
		first := openAsk(p, zoe)
		time.Sleep(invite.AskTimeout)
		synctest.Wait()
		if got := first.reply(t).Reason; got != invite.ReasonNoAnswer {
			t.Fatalf("the Ask that timed out ended with reason %d, want NoAnswer", got)
		}
		time.Sleep(invite.AskTimeout - time.Millisecond)
		again := openAsk(p, zoe) // its NoAnswer was lost: the joiner asks again (IV-5)
		if got := again.reply(t).Reason; got != invite.ReasonNoAnswer || len(p.host.Pending()) != 0 {
			t.Errorf("T_ask - 1 ms after: reason %d, %d waiting; want NoAnswer at once, the people not asked again", got, len(p.host.Pending()))
		}
		time.Sleep(time.Millisecond)
		later := openAsk(p, zoe)
		defer later.end()
		if later.finished() || len(p.host.Pending()) != 1 {
			t.Errorf("T_ask after the end: the Ask is answered or not waiting (%d), want the people asked again", len(p.host.Pending()))
		}
	})
}

// TestWindowEndIsNotRemembered (§8.2.2): the end of the window judges nobody: the same device, asking in the next window,
// waits for a person, whether the window was closed or ended by itself.
func TestWindowEndIsNotRemembered(t *testing.T) {
	for name, closeIt := range map[string]func(*project){
		"closed by a person": func(p *project) { p.host.SetVisible(false, "") },
		"ended by itself":    func(*project) { time.Sleep(invite.VisibleFor) },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := timedProject(t)
				p.host.SetVisible(true, "")
				zoe := testDevice(t)
				first := openAsk(p, zoe)
				closeIt(p)
				synctest.Wait()
				if got := first.reply(t).Reason; got != invite.ReasonNoAnswer {
					t.Fatalf("the window ended the Ask with reason %d, want NoAnswer", got)
				}
				p.host.SetVisible(true, "")
				next := openAsk(p, zoe)
				defer next.end()
				if next.finished() || len(p.host.Pending()) != 1 {
					t.Errorf("the window's end was remembered: the Ask of the next window is answered (pending %d), want it to wait for a person", len(p.host.Pending()))
				}
			})
		})
	}
}

// TestDeclineMemoryForgetsOldest (§8.2.2): the memory holds 64 devices, the oldest forgotten first: of 65 devices
// judged, the first asks the people again and the others are still answered at once.
func TestDeclineMemoryForgetsOldest(t *testing.T) {
	const devices = 65
	synctest.Test(t, func(t *testing.T) {
		p := timedProject(t)
		p.host.SetVisible(true, "")
		devs := make([]*identity.Device, devices)
		for i := range devs {
			devs[i] = testDevice(t)
			row := openAsk(p, devs[i])
			person(t, p, false)
			if got := row.reply(t).Reason; got != invite.ReasonDeclined {
				t.Fatalf("device %d refused: reason %d, want Declined", i, got)
			}
			time.Sleep(time.Millisecond)
		}
		oldest := openAsk(p, devs[0])
		defer oldest.end()
		if oldest.finished() || len(p.host.Pending()) != 1 {
			t.Errorf("the oldest judgement is still remembered after %d devices (pending %d), want it forgotten", devices, len(p.host.Pending()))
		}
		for _, i := range []int{1, devices / 2, devices - 1} {
			row := openAsk(p, devs[i])
			if got := row.reply(t).Reason; got != invite.ReasonDeclined {
				t.Errorf("device %d: reason %d, want Declined replayed", i, got)
			}
		}
		if n := len(p.host.Pending()); n != 1 {
			t.Errorf("%d requests wait, want only the oldest device's", n)
		}
	})
}

// TestDeclineMemoryOnlyInWindow (§8.2.2): the memory answers only while the window is open, as every Ask of a stranger:
// outside it the stream is reset with no reply, so a device learns nothing; inside again, it answers.
func TestDeclineMemoryOnlyInWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := timedProject(t)
		p.host.SetVisible(true, "")
		zoe := testDevice(t)
		first := openAsk(p, zoe)
		person(t, p, false)
		first.reply(t)
		p.host.SetVisible(false, "")
		closed := openAsk(p, zoe)
		<-closed.done
		if closed.served || len(closed.w.bytes()) != 0 {
			t.Errorf("a remembered device asking outside the window got %x (served %v), want no reply", closed.w.bytes(), closed.served)
		}
		p.host.SetVisible(true, "")
		open := openAsk(p, zoe)
		if got := open.reply(t).Reason; got != invite.ReasonDeclined {
			t.Errorf("the window open again: reason %d, want the remembered Declined", got)
		}
	})
}

// helloOf asks p's host for its Hello as a stranger and returns what was written.
func helloOf(t *testing.T, p *project) (invite.Reply, bool) {
	t.Helper()
	return serve(t, p, testDevice(t), invite.Request{Kind: invite.KindHello})
}

// TestHelloCarriesNameGivenAtOpening (§8.9.1): Hello says the name given when the window opened, cleaned on the host's
// side already (the wire holds what a conforming host sends), empty when none; a name chosen later is served at the next
// opening; a closed window serves nothing.
func TestHelloCarriesNameGivenAtOpening(t *testing.T) {
	p := newProject(t)
	for _, tc := range []struct{ given, want string }{
		{"Marc", "Marc"},
		{"", ""},
		{"  \u202eLéa\x07  ", "Léa"},
		{"\u200b\u200b", ""},
		{strings.Repeat("é", 60), strings.Repeat("é", 40)},
	} {
		p.host.SetVisible(true, tc.given)
		rep, ok := helloOf(t, p)
		if !ok || rep.Kind != invite.ReplyHello || rep.Name != tc.want || rep.Machine != "portable" || rep.Title != "Mon livre" {
			t.Errorf("SetVisible(true, %q): Hello = %+v (%v), want name %q on the wire", tc.given, rep, ok, tc.want)
		}
	}
	p.host.SetVisible(true, "Marc")
	p.host.SetVisible(true, "Léa") // the person renamed: the next opening carries it
	if rep, _ := helloOf(t, p); rep.Name != "Léa" {
		t.Errorf("after a new opening, Hello says %q, want Léa", rep.Name)
	}
	p.host.SetVisible(false, "Zoé")
	if _, ok := helloOf(t, p); ok {
		t.Error("a closed window answered Hello")
	}
	p.host.SetVisible(true, "")
	if rep, _ := helloOf(t, p); rep.Name != "" {
		t.Errorf("a window opened with no name says %q (the closing's name leaked?), want none", rep.Name)
	}
}

// TestJoinerShowsNameOrMachine (§8.9.1): the joiner cleans the three strings whatever the host sent and shows the name,
// or the machine when the cleaned name is empty.
func TestJoinerShowsNameOrMachine(t *testing.T) {
	p := newProject(t)
	joiner := p.joiner(testDevice(t), "Léa")
	for _, tc := range []struct{ given, wantName, wantShown string }{
		{"Marc", "Marc", "Marc"},
		{"", "", "portable"},
	} {
		p.host.SetVisible(true, tc.given)
		h, err := joiner.Hello(t.Context(), peerOf(p.admin))
		if err != nil || h.Name != tc.wantName || h.Shown() != tc.wantShown || h.Machine != "portable" || h.Title != "Mon livre" {
			t.Errorf("Hello after SetVisible(true, %q) = %+v (shown %q), %v; want name %q shown %q", tc.given, h, h.Shown(), err, tc.wantName, tc.wantShown)
		}
	}

	// A host that does not clean what it sends: the joiner does.
	d := &direct{host: p.host, from: peerOf(p.admin), proven: nil, clock: p.clock, serve: func(_ context.Context, _ transport.PeerID, _, _ []byte, w transport.LobbyReply) bool {
		_, err := w.Write(invite.Reply{Kind: invite.ReplyHello, Machine: "  pc\u202e\x07 ", Title: "T\u200b", Name: "\u200b \u202e"}.Encode())
		return err == nil
	}}
	hostile := invite.Joiner{Caller: d, KeyOf: keyOf, Now: p.clock.Now}
	h, err := hostile.Hello(t.Context(), peerOf(p.admin))
	if err != nil || h.Machine != "pc" || h.Title != "T" || h.Name != "" || h.Shown() != "pc" {
		t.Errorf("Hello from a host that sends uncleaned strings = %+v (shown %q), %v; want pc / T / no name, shown pc", h, h.Shown(), err)
	}
}

// reasonModel is the reference of AskReason.tla (rules ReasonIsCause, ReplayIsJudgement, MemoryIsLastJudgement,
// NoReask, NothingOutsideWindow): per device, whether an Ask waits (since when), the last judgement kept (reason and
// instant), whether it is a member, and the window's end. It knows nothing of how the host stores them. The instants
// are those of the synctest bubble, where the host's timers fire exactly at their end.
type reasonModel struct {
	p         *project
	devs      []*identity.Device
	rows      []*askRow   // per device: its waiting Ask, nil when none waits
	since     []time.Time // per device: when its waiting Ask was read
	memory    []modelJudgement
	members   []bool
	windowEnd time.Time
}

// modelFailure is a divergence between the host and the model, raised inside the bubble and reported outside it.
type modelFailure string

func (*reasonModel) Helper() {}

func (*reasonModel) Fatalf(format string, args ...any) {
	panic(modelFailure(fmt.Sprintf(format, args...)))
}

func (*reasonModel) Fatal(args ...any) { panic(modelFailure(fmt.Sprint(args...))) }

type modelJudgement struct {
	at     time.Time
	reason invite.Reason // 0: nothing remembered
}

func (m *reasonModel) visible() bool { return time.Now().Before(m.windowEnd) }

func isWelcome(row *askRow) bool {
	b := row.w.bytes()
	return row.finished() && row.served && len(b) > 0 && b[0] == byte(invite.ReplyWelcome)
}

// open opens the window, as a person does: it ends VisibleFor from now.
func (m *reasonModel) open() {
	m.p.host.SetVisible(true, "")
	m.windowEnd = time.Now().Add(invite.VisibleFor)
}

// closeWindow closes it: every waiting Ask ends with NoAnswer, and nobody is judged.
func (m *reasonModel) closeWindow() {
	m.p.host.SetVisible(false, "")
	m.windowEnd = time.Time{}
	m.resolve()
}

// ask has device d ask, and checks the host's answer against the model's.
func (m *reasonModel) ask(d int) {
	if m.rows[d] != nil {
		return // this device already waits: a second request of it is no event of this model
	}
	row := openAsk(m.p, m.devs[d])
	now := time.Now()
	switch j := m.memory[d]; {
	case m.members[d]:
		if !isWelcome(row) {
			m.Fatalf("member device %d: answer %x, want its Welcome (IV-2 before the memory)", d, row.w.bytes())
		}
	case !m.visible():
		if !row.finished() || row.served || len(row.w.bytes()) != 0 {
			m.Fatalf("device %d asked outside the window: answer %x (served %v), want no reply", d, row.w.bytes(), row.served)
		}
	case j.reason != 0 && now.Sub(j.at) < invite.AskTimeout:
		if rep := row.reply(m); rep.Reason != j.reason {
			m.Fatalf("device %d judged %v ago: reason %d, want %d replayed at once", d, now.Sub(j.at), rep.Reason, j.reason)
		}
		if n := len(m.p.host.Pending()); n != m.waiting() {
			m.Fatalf("a replayed answer registered a request for the people: %d waiting, the model %d", n, m.waiting())
		}
	default:
		if row.finished() {
			m.Fatalf("device %d, nothing remembered: the Ask is answered with %x, want it to wait for a person", d, row.w.bytes())
		}
		m.rows[d], m.since[d] = row, now
	}
}

func (m *reasonModel) waiting() (n int) {
	for _, row := range m.rows {
		if row != nil {
			n++
		}
	}
	return n
}

// resolve ends, in the model, the Asks whose end has come at this instant (T_ask, else the window's end), and checks
// that the host did the same, with the reason of the cause; the others must still wait.
func (m *reasonModel) resolve() {
	synctest.Wait()
	now := time.Now()
	for d, row := range m.rows {
		if row == nil {
			continue
		}
		switch {
		case !now.Before(m.since[d].Add(invite.AskTimeout)): // T_ask first when both come at once
			if rep := row.reply(m); rep.Reason != invite.ReasonNoAnswer {
				m.Fatalf("device %d: T_ask expired, reason %d, want NoAnswer", d, rep.Reason)
			}
			m.memory[d] = modelJudgement{at: now, reason: invite.ReasonNoAnswer}
		case !m.visible():
			if rep := row.reply(m); rep.Reason != invite.ReasonNoAnswer {
				m.Fatalf("device %d: the window ended, reason %d, want NoAnswer", d, rep.Reason)
			}
		default:
			if row.finished() {
				m.Fatalf("device %d: its Ask ended with %x though no cause came", d, row.w.bytes())
			}
			continue
		}
		m.rows[d] = nil
	}
}

// advance lets d pass, in steps that stop at every instant something ends, so that each end is judged at its own
// instant, as the host's timers do.
func (m *reasonModel) advance(d time.Duration) {
	target := time.Now().Add(d)
	for {
		next := target
		for i, row := range m.rows {
			if row != nil {
				next = minTime(next, m.since[i].Add(invite.AskTimeout))
			}
		}
		if m.visible() {
			next = minTime(next, m.windowEnd)
		}
		time.Sleep(max(0, time.Until(next)))
		m.resolve()
		if !time.Now().Before(target) {
			return
		}
	}
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// check is the invariant after every action: the host's waiting requests are the model's.
func (m *reasonModel) check() {
	m.resolve()
	if got := len(m.p.host.Pending()); got != m.waiting() {
		m.Fatalf("Pending() has %d requests, the model %d", got, m.waiting())
	}
}

// answer has a person answer the oldest waiting request of the model.
func (m *reasonModel) answer(accept bool) {
	target := -1
	for d, row := range m.rows {
		if row != nil && (target < 0 || m.since[d].Before(m.since[target])) {
			target = d
		}
	}
	if target < 0 {
		return
	}
	row := m.rows[target]
	var shown *invite.Pending
	for _, pd := range m.p.host.Pending() {
		if pd.Peer == peerOf(m.devs[target]) {
			shown = &pd
		}
	}
	if shown == nil {
		m.Fatalf("no request of device %d waits at the host, the model has one", target)
	}
	if err := m.p.host.Answer(shown.ID, shown.Words, accept, trust.RoleWriter); err != nil {
		m.Fatalf("Answer(device %d, accept %v) = %v", target, accept, err)
	}
	synctest.Wait()
	m.rows[target] = nil
	if accept {
		if !isWelcome(row) {
			m.Fatalf("device %d accepted: answer %x, want its Welcome", target, row.w.bytes())
		}
		m.members[target] = true
		return
	}
	if rep := row.reply(m); rep.Reason != invite.ReasonDeclined {
		m.Fatalf("device %d refused by a person: reason %d, want Declined", target, rep.Reason)
	}
	m.memory[target] = modelJudgement{at: time.Now(), reason: invite.ReasonDeclined}
}

// modelStep is one action of a script of TestAskReasonModel.
type modelStep struct {
	kind string // ask, refuse, accept, windowOn, windowOff, wait, check
	dev  int    // ask
	wait time.Duration
}

// do plays the step.
func (m *reasonModel) do(st modelStep) {
	switch st.kind {
	case "ask":
		m.ask(st.dev)
	case "refuse":
		m.answer(false)
	case "accept":
		m.answer(true)
	case "windowOn":
		m.open()
	case "windowOff":
		m.closeWindow()
	case "wait":
		m.advance(st.wait)
	}
	m.check()
}

// replayReasonModel plays script on a new host in a synctest bubble and returns the first divergence from the model, or
// "". The script is drawn outside the bubble, which rapid cannot enter (it reads the test's deadline).
func replayReasonModel(t *testing.T, admin *identity.Device, devs []*identity.Device, script []modelStep) (failure string) {
	synctest.Test(t, func(t *testing.T) {
		p := projectOf(t, admin, nil)
		cfg := p.config()
		cfg.Now = time.Now
		p.host = invite.NewHost(cfg)
		m := &reasonModel{
			p: p, devs: devs, rows: make([]*askRow, len(devs)), since: make([]time.Time, len(devs)),
			memory: make([]modelJudgement, len(devs)), members: make([]bool, len(devs)),
		}
		defer func() {
			if r := recover(); r != nil {
				f, ok := r.(modelFailure)
				if !ok {
					panic(r)
				}
				failure = string(f)
			}
		}()
		defer func() {
			for _, row := range m.rows {
				if row != nil {
					row.end()
				}
			}
		}()
		m.open()
		for _, st := range script {
			m.do(st)
		}
	})
	return failure
}

// TestAskReasonModel (§8.2.2, IV-4): any sequence of Asks of three devices, refusals, acceptances, the window closed
// and opened, and time passing gives the joiner the reason of the host's cause (a person's refusal Declined; T_ask or
// the window's end NoAnswer), and the memory replays the last judgement of a device for T_ask, never the window's end,
// never to a member, never outside the window, against the reference of AskReason.tla.
func TestAskReasonModel(t *testing.T) {
	admin := testDevice(t)
	devs := []*identity.Device{testDevice(t), testDevice(t), testDevice(t)}
	waits := []time.Duration{time.Millisecond, 7 * time.Second, invite.AskTimeout - time.Millisecond, invite.AskTimeout, 4 * time.Minute}
	step := rapid.Custom(func(rt *rapid.T) modelStep {
		return modelStep{
			kind: rapid.SampledFrom([]string{"ask", "ask", "ask", "refuse", "accept", "windowOn", "windowOff", "wait", "wait"}).Draw(rt, "action"),
			dev:  rapid.IntRange(0, len(devs)-1).Draw(rt, "device"),
			wait: rapid.SampledFrom(waits).Draw(rt, "wait"),
		}
	})
	rapid.Check(t, func(rt *rapid.T) {
		script := rapid.SliceOfN(step, 1, 40).Draw(rt, "script")
		if failure := replayReasonModel(t, admin, devs, script); failure != "" {
			rt.Fatalf("%s\nscript: %+v", failure, script)
		}
	})
}
