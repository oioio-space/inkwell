package invite_test

import (
	"testing"
	"time"

	"github.com/oioio-space/inkwell/internal/invite"
)

// TestHelloFollowsRename (§8.9.1, model AskName N2, N3): while the window is open, the next Hello carries the name the
// person has now, cleaned as at the opening, and the window's end does not move; a Hello read before keeps its name.
func TestHelloFollowsRename(t *testing.T) {
	p := newProject(t)
	p.host.SetVisible(true, "Marc")
	until := p.host.VisibleUntil()
	before, _ := helloOf(t, p)
	p.clock.Advance(3 * time.Minute)

	p.host.Rename("Léa")
	if rep, ok := helloOf(t, p); !ok || rep.Kind != invite.ReplyHello || rep.Name != "Léa" {
		t.Errorf("after Rename(Léa), Hello = %+v (%v), want name Léa", rep, ok)
	}
	if got := p.host.VisibleUntil(); !got.Equal(until) {
		t.Errorf("Rename moved the window's end from %v to %v", until, got)
	}
	if before.Name != "Marc" {
		t.Errorf("a Hello read before the rename says %q, want Marc", before.Name)
	}

	p.host.Rename("")
	if rep, _ := helloOf(t, p); rep.Name != "" {
		t.Errorf("after Rename(\"\"), Hello says %q, want none", rep.Name)
	}
	p.host.Rename("  \u202eZoé\x07 ")
	if rep, _ := helloOf(t, p); rep.Name != "Zoé" {
		t.Errorf("after Rename of an unclean name, Hello says %q, want Zoé", rep.Name)
	}
	if got := p.host.VisibleUntil(); !got.Equal(until) {
		t.Errorf("the window's end moved from %v to %v", until, got)
	}
}

// TestRenameOpensNothing (§8.9.1, §8.9.6, model AskName N1, N4): a rename while the window is closed (never opened,
// closed by the person, ended by the clock) neither opens it nor moves its end; the next opening serves its own name.
func TestRenameOpensNothing(t *testing.T) {
	check := func(t *testing.T, p *project, state string) {
		t.Helper()
		until := p.host.VisibleUntil()
		p.host.Rename("Léa")
		if p.host.Visible() {
			t.Errorf("%s: Rename opened the window", state)
		}
		if got := p.host.VisibleUntil(); !got.Equal(until) {
			t.Errorf("%s: Rename moved the window's end from %v to %v", state, until, got)
		}
		if _, ok := helloOf(t, p); ok {
			t.Errorf("%s: a closed window answered Hello after Rename", state)
		}
	}
	p := newProject(t)
	check(t, p, "never opened")

	p.host.SetVisible(true, "Marc")
	p.host.SetVisible(false, "")
	check(t, p, "closed by the person")

	p.host.SetVisible(true, "Marc")
	p.clock.Advance(invite.VisibleFor + time.Minute)
	check(t, p, "ended by the clock")

	p.host.SetVisible(true, "Zoé")
	if rep, ok := helloOf(t, p); !ok || rep.Name != "Zoé" {
		t.Errorf("the next opening serves %+v (%v), want its own name Zoé", rep, ok)
	}
}
