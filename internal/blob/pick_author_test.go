package blob

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/internal/transport"
)

// pickRig is a service with only what pick reads: the peers that are up, their faults, strikes and bans, and who
// is allowed.
func pickRig(up []transport.PeerID, faults map[transport.PeerID]int, denied ...transport.PeerID) *Service {
	v := &Service{
		up: map[transport.PeerID]struct{}{}, faults: map[transport.PeerID]int{}, strikes: map[transport.PeerID]int{},
		banned: map[transport.PeerID]time.Time{},
	}
	for _, p := range up {
		v.up[p] = struct{}{}
	}
	maps.Copy(v.faults, faults)
	v.opt.Allowed = func(p transport.PeerID) bool { return !slices.Contains(denied, p) }
	return v
}

// BN-7 (model mutant AnyFirst): the eligible writers of the blob's nodes are asked first in each round, before
// the other holders and whatever their faults below the ban; the others follow in today's order.
func TestPickAuthorFirst(t *testing.T) {
	v := pickRig([]transport.PeerID{"a", "b", "c", "w"}, map[transport.PeerID]int{"w": MaxFaults - 1, "b": 1})
	if got, want := v.pick(nil, nil, nil), []transport.PeerID{"a", "c", "b", "w"}; !slices.Equal(got, want) {
		t.Fatalf("pick without writers = %v, want today's order %v", got, want)
	}
	if got, want := v.pick([]transport.PeerID{"w"}, nil, nil), []transport.PeerID{"w", "a", "c", "b"}; !slices.Equal(got, want) {
		t.Errorf("pick with writer w (2 faults) = %v, want %v", got, want)
	}
	// Two writers (two nodes of the same bytes): both first, in today's order between them.
	if got, want := v.pick([]transport.PeerID{"w", "b"}, nil, nil), []transport.PeerID{"b", "w", "a", "c"}; !slices.Equal(got, want) {
		t.Errorf("pick with writers w and b = %v, want %v", got, want)
	}
	// In each round: a writer that failed this range is no longer first in it, and is first again in the next.
	tried := map[transport.PeerID]int{"w": 1}
	if got, want := v.pick([]transport.PeerID{"w"}, nil, tried), []transport.PeerID{"a", "c", "b", "w"}; !slices.Equal(got, want) {
		t.Errorf("pick after the writer failed this range = %v, want %v", got, want)
	}
	if got := v.pick([]transport.PeerID{"w"}, nil, map[transport.PeerID]int{}); len(got) == 0 || got[0] != "w" {
		t.Errorf("pick in a new round = %v, want the writer w first", got)
	}
}

// BN-7: a writer that is down, not allowed, banned, `missing` or skipped is not asked first (nor at all); an
// unknown writer leaves today's order.
func TestPickAuthorIneligible(t *testing.T) {
	today := []transport.PeerID{"a", "b", "w"}
	cases := []struct {
		name    string
		up      []transport.PeerID
		denied  []transport.PeerID
		banned  bool
		missing bool
		want    []transport.PeerID
	}{
		{name: "down", up: []transport.PeerID{"a", "b"}, want: []transport.PeerID{"a", "b"}},
		{name: "not allowed", up: today, denied: []transport.PeerID{"w"}, want: []transport.PeerID{"a", "b"}},
		{name: "banned", up: today, banned: true, want: []transport.PeerID{"a", "b"}},
		{name: "missing", up: today, missing: true, want: []transport.PeerID{"a", "b"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := pickRig(c.up, nil, c.denied...)
			if c.banned {
				v.banned["w"] = time.Now().Add(banFor)
			}
			var skip map[transport.PeerID]bool
			if c.missing {
				skip = map[transport.PeerID]bool{"w": true}
			}
			if got := v.pick([]transport.PeerID{"w"}, skip, nil); !slices.Equal(got, c.want) {
				t.Errorf("pick with writer w %s = %v, want %v", c.name, got, c.want)
			}
		})
	}
	// A ban that is over: eligible again, and first.
	v := pickRig(today, nil)
	v.banned["w"] = time.Now().Add(-time.Second)
	if got := v.pick([]transport.PeerID{"w"}, nil, nil); !slices.Equal(got, []transport.PeerID{"w", "a", "b"}) {
		t.Errorf("pick with a writer whose ban ended = %v, want w first", got)
	}
	// A writer nobody knows: today's order.
	v = pickRig(today, nil)
	if got := v.pick([]transport.PeerID{"zz"}, nil, nil); !slices.Equal(got, today) {
		t.Errorf("pick with an unknown writer = %v, want %v", got, today)
	}
}
