// SPDX-License-Identifier: MPL-2.0

package invite_test

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/invite"
	"github.com/oioio-space/inkwell/protocol/trust"
)

// probe is an io.Reader over b that counts the bytes it gave and the largest buffer it was asked to fill; once b is
// exhausted it returns end, or io.EOF when end is nil.
type probe struct {
	end       error
	b         []byte
	read, ask int
}

func (p *probe) Read(buf []byte) (int, error) {
	p.ask = max(p.ask, len(buf))
	if len(p.b) > 0 {
		n := copy(buf, p.b)
		p.b, p.read = p.b[n:], p.read+n
		return n, nil
	}
	if p.end != nil {
		return 0, p.end
	}
	return 0, io.EOF
}

// joinerJ is the device that joins in lobby2.json's Welcome cases, on the ticket of project (nil: an Ask).
func joinerJ(t testing.TB, f lobby2, project *trust.ProjectID) invite.Joiner {
	t.Helper()
	k := f.key(t, "J")
	return invite.Joiner{Project: project, Public: k.pub, Key: k.ml}
}

// wantStop checks that err is a verification failure of step at object i (i is ignored for steps 1, 6 and 7).
func wantStop(t *testing.T, name string, l *trust.List, err error, step, i int) {
	t.Helper()
	we, ok := errors.AsType[*invite.WelcomeError](err)
	if l != nil || !ok || we.Step != step || (step >= 2 && step <= 5 && we.Object != i) {
		t.Errorf("%s: ReadWelcomeV2 = %v, %v; want a stop at step %d, object %d", name, l, err, step, i)
		return
	}
	if msg := err.Error(); !strings.HasPrefix(msg, "invite: welcome ") || !strings.Contains(msg, we.Err.Error()) {
		t.Errorf("%s: error text %q does not say where the Welcome stopped and why", name, msg)
	}
}

// TestWelcomeV2RoundTrip: the host's encoder streams its hybrid list, genesis first, in causal order, with n and total
// (§8.9.1); the joiner's reader accepts it and returns the list and its ProjectID (§8.9.3), for a Redeem and an Ask.
func TestWelcomeV2RoundTrip(t *testing.T) {
	f := loadLobby2(t)
	spec := f.input(t, "wl-via-second-admin")
	ops := welcomeOps(t, spec)
	host := hybridList(t, ops)
	w, err := invite.NewWelcomeV2(host)
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, o := range ops {
		total += len(o)
	}
	if w.Total() != total {
		t.Errorf("Total() = %d, want %d", w.Total(), total)
	}
	var stream bytes.Buffer
	var paced []int
	written, err := w.Send(&stream, func(n int) { paced = append(paced, n) })
	if err != nil || written != total {
		t.Fatalf("Send = %d, %v; want %d bytes of ops", written, err, total)
	}
	if !bytes.Equal(stream.Bytes(), spec) {
		t.Errorf("Send wrote %x,\nwant the stream of wl-via-second-admin %x", stream.Bytes(), spec)
	}
	if want := slices.Repeat([]int{total}, len(ops)+1); !slices.Equal(paced, want) {
		t.Errorf("Send paced %v, want %v (after the header and each object)", paced, want)
	}

	pid := host.Project()
	for name, project := range map[string]*trust.ProjectID{"redeem": &pid, "ask": nil} {
		paced = nil
		l, err := invite.ReadWelcomeV2(bytes.NewReader(spec), joinerJ(t, f, project), func(n int) { paced = append(paced, n) })
		if err != nil {
			t.Fatalf("%s: ReadWelcomeV2 = %v", name, err)
		}
		if l.Project() != pid || l.Len() != len(ops) || !slices.EqualFunc(l.Since(nil), host.Since(nil), func(a, b trust.Op) bool {
			return bytes.Equal(trust.Encode(a), trust.Encode(b))
		}) {
			t.Errorf("%s: joined list %v of %d ops, want the host's %v of %d", name, l.Project(), l.Len(), pid, len(ops))
		}
		if want := slices.Repeat([]int{total}, len(ops)+1); !slices.Equal(paced, want) {
			t.Errorf("%s: ReadWelcomeV2 paced %v, want %v", name, paced, want)
		}
	}
	if _, err := invite.ReadWelcomeV2(bytes.NewReader(spec), joinerJ(t, f, nil), nil); err != nil {
		t.Errorf("ReadWelcomeV2 without pace = %v", err)
	}
	// The idle deadline runs from the end of each object's bytes, not from the end of its verification (§8.9.5): pace
	// comes before the op is decoded and stored, so an object that then fails was paced too.
	for id, objects := range map[string]int{"wl-refused-op": 2, "wl-v1-op": 2, "wl-other-project": 1} {
		paced = nil
		_, err := invite.ReadWelcomeV2(bytes.NewReader(f.input(t, id)), joinerJ(t, f, &pid), func(n int) { paced = append(paced, n) })
		if err == nil || len(paced) != 1+objects {
			t.Errorf("%s: paced %d times, then %v; want the header and the %d objects read, the last one failing", id, len(paced), err, objects)
		}
	}

	// A write that fails reports the bytes of ops it wrote: what a Grant does not refund.
	cut := &limitWriter{room: 7 + 2 + len(ops[0]) + 2 + 10}
	if written, err := w.Send(cut, nil); !errors.Is(err, errFull) || written != len(ops[0])+10 {
		t.Errorf("Send(cut) = %d, %v; want %d, errFull", written, err, len(ops[0])+10)
	}
	if written, err := w.Send(&limitWriter{room: 3}, nil); !errors.Is(err, errFull) || written != 0 {
		t.Errorf("Send(cut in the header) = %d, %v; want 0, errFull", written, err)
	}
	if written, err := w.Send(&limitWriter{room: 8}, nil); !errors.Is(err, errFull) || written != 0 {
		t.Errorf("Send(cut in a length) = %d, %v; want 0, errFull", written, err)
	}

	if _, err := invite.NewWelcomeV2(trust.NewV3(pid)); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("NewWelcomeV2(empty list) = %v, want ErrMalformed", err)
	}
	if _, err := invite.NewWelcomeV2(newProject(t).list); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("NewWelcomeV2(classical list) = %v, want ErrMalformed", err)
	}
}

var errFull = errors.New("writer full")

// limitWriter accepts room bytes, then fails.
type limitWriter struct{ room int }

func (w *limitWriter) Write(b []byte) (int, error) {
	n := min(len(b), w.room)
	w.room -= n
	if n < len(b) {
		return n, errFull
	}
	return n, nil
}

// TestWelcomeV2StopsAtFirstRefused: the reader stops at the first object that fails, consuming no byte past it, and
// returns no list (§8.9.3); an end of stream fails its step, any other read error is a transport failure (IV-5).
func TestWelcomeV2StopsAtFirstRefused(t *testing.T) {
	f := loadLobby2(t)
	pid := hybridList(t, welcomeOps(t, f.input(t, "wl-joined"))[:1]).Project()
	j := joinerJ(t, f, &pid)
	for _, c := range []struct {
		id         string
		step, at   int
		lenRefused bool // refused on its length, before its op is read
	}{
		{id: "wl-refused-op", step: 5, at: 1},
		{id: "wl-parent-later", step: 5, at: 1},
		{id: "wl-duplicate", step: 5, at: 2},
		{id: "wl-second-genesis", step: 5, at: 2},
		{id: "wl-v1-op", step: 3, at: 1},
		{id: "wl-sigalg-unknown", step: 3, at: 1},
		{id: "wl-other-project", step: 4, at: 0},
		{id: "wl-not-genesis-first", step: 4, at: 0},
		{id: "wl-len-over-total", step: 2, at: 1, lenRefused: true},
	} {
		in := f.input(t, c.id)
		end := 7 // the bytes up to the end of the failing object, or of its length
		for i := 0; ; i++ {
			size := int(binary.BigEndian.Uint16(in[end:]))
			end += 2
			if i == c.at && c.lenRefused {
				break
			}
			end += size
			if i == c.at {
				break
			}
		}
		p := &probe{b: in}
		l, err := invite.ReadWelcomeV2(p, j, nil)
		wantStop(t, c.id, l, err, c.step, c.at)
		if p.read != end {
			t.Errorf("%s: read %d bytes of %d, want %d: nothing past the failing object", c.id, p.read, len(in), end)
		}
	}

	joined := f.input(t, "wl-joined")
	for _, cut := range []int{0, 3, 7, 8, 12, len(joined) - 1} {
		l, err := invite.ReadWelcomeV2(bytes.NewReader(joined[:cut]), j, nil)
		step := 2
		if cut < 7 {
			step = 1
		}
		if we, ok := errors.AsType[*invite.WelcomeError](err); !ok || we.Step != step || !errors.Is(err, invite.ErrMalformed) || l != nil {
			t.Errorf("stream cut at %d: ReadWelcomeV2 = %v, %v; want a stop at step %d", cut, l, err, step)
		}
	}
	reset := errors.New("stream reset")
	for _, cut := range []int{0, 7, 9, len(joined)} {
		l, err := invite.ReadWelcomeV2(&probe{b: joined[:cut], end: reset}, j, nil)
		if _, verify := errors.AsType[*invite.WelcomeError](err); verify || !errors.Is(err, reset) || l != nil {
			t.Errorf("stream reset after %d bytes: ReadWelcomeV2 = %v, %v; want the transport's error", cut, l, err)
		}
	}
	trailing := append(slices.Clone(joined), 0)
	l, err := invite.ReadWelcomeV2(bytes.NewReader(trailing), j, nil)
	wantStop(t, "trailing byte", l, err, 6, 0)
	if !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("trailing byte: %v, want ErrMalformed", err)
	}
}

// TestWelcomeV2BoundsBeforeRead: n, total and every len are refused before the object is read or allocated (§8.9.1;
// §8.9.3, steps 1 and 2).
func TestWelcomeV2BoundsBeforeRead(t *testing.T) {
	f := loadLobby2(t)
	j := joinerJ(t, f, nil)
	const maxOps, maxTotal, maxLen = protocol.MaxMemberOps, protocol.MaxWelcomeV2Bytes, protocol.MaxWelcomeV2ObjectBytes
	head := func(kind byte, n, total int) []byte {
		return binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint16([]byte{kind}, uint16(n)), uint32(total)) // #nosec G115 -- test values.
	}
	obj := func(size int) []byte {
		return append(binary.BigEndian.AppendUint16(nil, uint16(size)), make([]byte, size)...)
	} // #nosec G115 -- test values.
	for _, c := range []struct {
		name       string
		in         []byte
		step, read int
	}{
		{name: "kind refused", in: append(head(3, 1, 1), obj(1)...), step: 1, read: 7},
		{name: "n zero", in: head(2, 0, 0), step: 1, read: 7},
		{name: "n over", in: append(head(2, maxOps+1, maxTotal), obj(maxLen)...), step: 1, read: 7},
		{name: "total below n", in: append(head(2, 2, 1), obj(1)...), step: 1, read: 7},
		{name: "total over", in: append(head(2, 1, maxTotal+1), obj(maxLen)...), step: 1, read: 7},
		{name: "len zero", in: append(head(2, 1, 1), obj(0)...), step: 2, read: 9},
		{name: "len over", in: append(head(2, 1, maxTotal), obj(maxLen+1)...), step: 2, read: 9},
		{name: "len over total", in: append(head(2, 1, 10), obj(11)...), step: 2, read: 9},
		{name: "n and total at their bounds", in: append(head(2, maxOps, maxTotal), obj(maxLen+1)...), step: 2, read: 9},
		// The length bounds themselves pass: the op is read, then refused as an op (step 3).
		{name: "len one", in: append(head(2, 1, 1), obj(1)...), step: 3, read: 10},
		{name: "len at its bound", in: append(head(2, 1, maxLen), obj(maxLen)...), step: 3, read: 9 + maxLen},
	} {
		p := &probe{b: c.in}
		l, err := invite.ReadWelcomeV2(p, j, nil)
		wantStop(t, c.name, l, err, c.step, 0)
		if p.read != c.read || (c.step <= 2 && p.ask > 7) { // refused on its bounds: the header's buffer is the largest
			t.Errorf("%s: read %d bytes in buffers of up to %d, want %d bytes", c.name, p.read, p.ask, c.read)
		}
	}
	// The largest header announces 16 MiB: refusing its first object's length allocates nothing near that.
	in := append(head(2, maxOps, maxTotal), obj(maxLen+1)...)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	const runs = 32
	for range runs {
		if _, err := invite.ReadWelcomeV2(bytes.NewReader(in), j, nil); err == nil {
			t.Fatal("accepted")
		}
	}
	runtime.ReadMemStats(&after)
	if per := (after.TotalAlloc - before.TotalAlloc) / runs; per > maxLen/4 {
		t.Errorf("a refused length allocates %d bytes per read, want far less than an object (%d)", per, maxLen)
	}
}

// TestWelcomeV2OwnKey: a list where the joiner's binding is absent, under another key, or removed is refused at the
// end (§8.9.3, step 7), and so is a joiner whose key is not the one its admission carries.
func TestWelcomeV2OwnKey(t *testing.T) {
	f := loadLobby2(t)
	j := joinerJ(t, f, nil)
	for _, id := range []string{"wl-not-admitted", "wl-own-key-other", "wl-removed"} {
		l, err := invite.ReadWelcomeV2(bytes.NewReader(f.input(t, id)), j, nil)
		wantStop(t, id, l, err, 7, 0)
	}
	joined := f.input(t, "wl-joined")
	other := j
	other.Key = f.key(t, "Q").ml
	l, err := invite.ReadWelcomeV2(bytes.NewReader(joined), other, nil)
	wantStop(t, "J's identity, Q's key", l, err, 7, 0)
	q := f.key(t, "Q")
	l, err = invite.ReadWelcomeV2(bytes.NewReader(joined), invite.Joiner{Public: q.pub, Key: q.ml}, nil)
	wantStop(t, "Q, not admitted", l, err, 7, 0)
	if _, err := invite.ReadWelcomeV2(bytes.NewReader(joined), j, nil); err != nil {
		t.Errorf("wl-joined: ReadWelcomeV2 = %v", err)
	}
}

// TestWelcomeV2Deadline: the body is cut D_obj = 30 s after the last whole object, and D_obj + ⌈1000 × total / F⌉ ms
// after the header, F = 2048 bytes per second, whichever comes first (§8.9.5).
func TestWelcomeV2Deadline(t *testing.T) {
	h := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	ms := func(n int64) time.Time { return h.Add(time.Duration(n) * time.Millisecond) }
	for _, c := range []struct {
		name   string
		last   time.Time
		total  int
		cutsAt time.Time
	}{
		{name: "idle from the header", last: h, total: protocol.MaxWelcomeV2Bytes, cutsAt: ms(30000)},
		{name: "idle from an object", last: ms(5000), total: protocol.MaxWelcomeV2Bytes, cutsAt: ms(35000)},
		{name: "size term, 2048 bytes", last: ms(29000), total: 2048, cutsAt: ms(31000)},
		{name: "rounded up, 1 byte", last: ms(20000), total: 1, cutsAt: ms(30001)},
		{name: "rounded up, 2049 bytes", last: ms(20000), total: 2049, cutsAt: ms(31001)},
		{name: "worst case, 16 MiB", last: ms(8200000), total: protocol.MaxWelcomeV2Bytes, cutsAt: ms(8222000)},
	} {
		if got := invite.WelcomeDeadline(h, c.last, c.total); !got.Equal(c.cutsAt) {
			t.Errorf("%s: WelcomeDeadline = %v, want %v", c.name, got.Sub(h), c.cutsAt.Sub(h))
		}
	}
}

// TestWelcomeV2Budget: IV-8, version 2 (§8.9.5): a member's bucket is full at the start, a Welcome reserves its total
// at the decision, what was not written comes back at its end, the refill at r is capped at B, an admission's Welcome
// is not charged, and concurrent reservations on one device never exceed the bucket.
func TestWelcomeV2Budget(t *testing.T) {
	const capacity, rate, mib = protocol.LobbyWelcomeBudgetBytes, protocol.LobbyWelcomeRefillRate, 1 << 20
	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	at := t0.Add
	serve := func(t *testing.T, b *invite.Budget, now time.Time, total int, admission bool) *invite.Grant {
		t.Helper()
		g, ok := b.Reserve(now, total, admission)
		if !ok || g == nil {
			t.Fatalf("Reserve(%d bytes) refused, want served", total)
		}
		return g
	}
	reset := func(t *testing.T, b *invite.Budget, now time.Time, total int) {
		t.Helper()
		if g, ok := b.Reserve(now, total, false); ok || g != nil {
			t.Fatalf("Reserve(%d bytes) served, want reset", total)
		}
	}

	t.Run("full at the start, reserved at the decision", func(t *testing.T) {
		var b invite.Budget
		g := serve(t, &b, t0, capacity/2, false)
		serve(t, &b, t0, capacity/2, false)
		reset(t, &b, t0, 1) // before either Welcome ends
		g.End(t0, capacity/2)
		reset(t, &b, t0, 1)
	})
	t.Run("unwritten bytes refunded once", func(t *testing.T) {
		var b invite.Budget
		g := serve(t, &b, t0, capacity, false)
		g.End(t0, mib)
		g.End(t0, 0) // a second end refunds nothing
		serve(t, &b, t0, capacity-mib, false)
		reset(t, &b, t0, 1)
	})
	t.Run("a copy of a grant refunds nothing more", func(t *testing.T) {
		var b invite.Budget
		g := serve(t, &b, t0, capacity/2, false)
		serve(t, &b, t0, capacity/2, false) // still running
		c := *g
		g.End(t0, 0)
		c.End(t0, 0)
		reset(t, &b, t0, capacity/2+1)
		serve(t, &b, t0, capacity/2, false)
	})
	t.Run("written beyond the reservation refunds nothing", func(t *testing.T) {
		var b invite.Budget
		serve(t, &b, t0, mib, false).End(t0, 2*mib)
		serve(t, &b, t0, capacity-mib, false)
		reset(t, &b, t0, 1)
	})
	t.Run("refill at r, exact, capped at B", func(t *testing.T) {
		var b invite.Budget
		serve(t, &b, t0, capacity, false).End(t0, capacity)
		reset(t, &b, at(time.Second-time.Nanosecond), rate)
		serve(t, &b, at(time.Second), rate, false)
		reset(t, &b, at(time.Second), 1)
		serve(t, &b, at(time.Second+125*time.Millisecond), rate/8, false)
		reset(t, &b, at(time.Hour), capacity+1)
		serve(t, &b, at(time.Hour), capacity, false)
		reset(t, &b, at(time.Hour), 1)
	})
	t.Run("a clock that goes back brings nothing", func(t *testing.T) {
		var b invite.Budget
		serve(t, &b, at(time.Hour), capacity, false).End(at(time.Hour), capacity)
		reset(t, &b, t0, 1)
		reset(t, &b, at(time.Hour), 1)
		serve(t, &b, at(time.Hour+time.Second), rate, false)
	})
	t.Run("an admission is not charged", func(t *testing.T) {
		var b invite.Budget
		serve(t, &b, t0, capacity, true).End(t0, capacity)
		serve(t, &b, t0, capacity, true)
		serve(t, &b, t0, capacity, false)
		reset(t, &b, t0, 1)
		serve(t, &b, t0, capacity, true) // a stranger admitted is never reset by IV-8
	})
	t.Run("concurrent reservations", func(t *testing.T) {
		var b invite.Budget
		var wg sync.WaitGroup
		var mu sync.Mutex
		served := 0
		for range 4 * capacity / mib {
			wg.Go(func() {
				if _, ok := b.Reserve(t0, mib, false); ok {
					mu.Lock()
					served++
					mu.Unlock()
				}
			})
		}
		wg.Wait()
		if served != capacity/mib {
			t.Errorf("%d Welcomes of 1 MiB served at once, want %d", served, capacity/mib)
		}
	})
}

// FuzzReadWelcomeV2: no panic, and a reader never returns a list on a stream it stopped (§8.9.3); seeded with the
// Welcome cases of lobby2.json.
func FuzzReadWelcomeV2(f *testing.F) {
	v := loadLobby2(f)
	for _, c := range v.Vectors {
		var dec, in string
		if json.Unmarshal(c["decoder"], &dec) == nil && dec == "lobby_welcome_v2" && json.Unmarshal(c["input_hex"], &in) == nil {
			b, err := hex.DecodeString(in)
			if err != nil {
				f.Fatal(err)
			}
			f.Add(b)
		}
	}
	j := joinerJ(f, v, nil)
	f.Fuzz(func(t *testing.T, b []byte) {
		p := &probe{b: b}
		l, err := invite.ReadWelcomeV2(p, j, nil)
		if (l == nil) == (err == nil) {
			t.Fatalf("ReadWelcomeV2 = %v, %v: a list and an error, or neither", l, err)
		}
		if _, ok := errors.AsType[*invite.WelcomeError](err); err != nil && !ok {
			t.Fatalf("ReadWelcomeV2 on a finite stream = %v, want a WelcomeError", err)
		}
		if l != nil && p.read != len(b) {
			t.Fatalf("joined after reading %d bytes of %d", p.read, len(b))
		}
	})
}
