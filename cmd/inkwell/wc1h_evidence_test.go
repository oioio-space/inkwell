//go:build wc1hspec

// WC1h's freeze guard: gates/WC1h.toml runs this file with -tags wc1hspec, and the implementation removes the
// constraint above (criterion guards), so that main stays green while the evidence does not exist yet.

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"
)

// failureEvidence is what a close-failed event carries in the walk's transcript, as the probe writes it (JSON): the
// attempt, the abort's cause (one per abortLocked site), the frame's reason, the page's error name and the wait that
// rejected, the time since the attempt started and the attempt's whole budget (its deadline, which a quit inherits
// from the attempt it replaces), and the attempt's progress (cuts, and how many were sent a prepare, saved, handed
// off). These fields and no others: no document name reaches the evidence (recordFailures refuses unknown fields).
type failureEvidence struct {
	Attempt    uint32 `json:"attempt"`
	Cause      string `json:"cause"`
	Reason     string `json:"reason"`
	Error      string `json:"error"`
	Wait       string `json:"wait"`
	ElapsedMS  int64  `json:"elapsedMs"`
	DeadlineMS int64  `json:"deadlineMs"`
	Prepared   bool   `json:"prepared"`
	Cuts       int    `json:"cuts"`
	Sent       int    `json:"sent"`
	Saved      int    `json:"saved"`
	Presence   int    `json:"presence"`
}

// recordFailures decodes every close-failed value f's coordinator records, through JSON as the walk reads it.
func recordFailures(t *testing.T, f *closeFixture) *[]failureEvidence {
	t.Helper()
	got := new([]failureEvidence)
	f.coordinator.observe = func(event string, value any) {
		if event != "close-failed" {
			return
		}
		b, err := json.Marshal(value)
		if err != nil {
			t.Errorf("close-failed value %#v does not encode: %v", value, err)
			return
		}
		var e failureEvidence
		decoder := json.NewDecoder(bytes.NewReader(b))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&e); err != nil {
			t.Errorf("close-failed value %s is not the evidence: %v", b, err)
			return
		}
		*got = append(*got, e)
	}
	return got
}

// connectFailing attaches window with a stream whose send fails for frames of kind failKind.
func connectFailing(t *testing.T, f *closeFixture, window uint, failKind string) {
	t.Helper()
	frames := make(chan closeFrame, 8)
	f.frames[window] = frames
	send := func(frame closeFrame) error {
		if frame.Kind == failKind {
			return errors.New("stream closed")
		}
		frames <- frame
		return nil
	}
	f.generations[window] = f.coordinator.attach(window, send, func(frame closeFrame) { frames <- frame })
	if !f.coordinator.ready(window, f.generations[window]) || (<-frames).Kind != "ready" {
		t.Fatalf("fixture failed to start editor %d", window)
	}
}

// pageReply decodes a close reply as the bridge does, so that a field the page sends reaches report as it would.
func pageReply(t *testing.T, format string, args ...any) closeFrame {
	t.Helper()
	var frame closeFrame
	if err := json.Unmarshal(fmt.Appendf(nil, format, args...), &frame); err != nil {
		t.Fatal(err)
	}
	return frame
}

// projectApproved runs a project change on window 1 up to its approval and returns the attempt.
func projectApproved(t *testing.T, f *closeFixture) uint32 {
	t.Helper()
	f.reply(1, 0, "project")
	a := f.frame(t, 1, "prepare")
	f.confirm(1, a.Attempt)
	f.frame(t, 1, "project-approved")
	return a.Attempt
}

// TestWC1W4FailureEvidence proves WC1h's evidence (plan § 5, step 1): every abortLocked site records close-failed
// with its own cause, the attempt's elapsed time on its clock (5000 ms for the deadline), its budget and its progress,
// and a page's failed reply keeps its error name only when it is one (^[A-Za-z]{1,64}$) and its wait only when it is
// one of the page's (flush, writes, projection).
func TestWC1W4FailureEvidence(t *testing.T) {
	type failures = []failureEvidence
	cases := []struct {
		name    string
		windows []uint
		run     func(t *testing.T, f *closeFixture) []uint32 // triggers the aborts and returns their attempts, in order
		want    failures                                     // each Attempt is the one run returns at its place
	}{
		{"the deadline expires", []uint{1}, func(t *testing.T, f *closeFixture) []uint32 {
			f.coordinator.requestWindow(1)
			a := f.frame(t, 1, "prepare")
			time.Sleep(closeDeadline)
			return []uint32{a.Attempt}
		}, failures{{
			Cause: "expire", Reason: "timeout", ElapsedMS: 5000, DeadlineMS: 5000, Prepared: true, Cuts: 1, Sent: 1,
		}}},
		{"a reply after the deadline", []uint{1}, func(t *testing.T, f *closeFixture) []uint32 {
			f.coordinator.requestWindow(1)
			a := f.frame(t, 1, "prepare")
			// The report takes the lock before the deadline's timer runs: stop the timer to make that order certain.
			f.coordinator.mu.Lock()
			f.coordinator.current.stopTimer()
			f.coordinator.mu.Unlock()
			time.Sleep(closeDeadline)
			f.reply(1, a.Attempt, "saved")
			return []uint32{a.Attempt}
		}, failures{{
			Cause: "late-report", Reason: "timeout", ElapsedMS: 5000, DeadlineMS: 5000, Prepared: true, Cuts: 1, Sent: 1,
		}}},
		{"the page fails its save", []uint{1}, func(t *testing.T, f *closeFixture) []uint32 {
			f.coordinator.requestWindow(1)
			a := f.frame(t, 1, "prepare")
			time.Sleep(time.Second)
			f.coordinator.report(1, f.generations[1], pageReply(t,
				`{"close":"failed","attempt":%d,"reason":"disk-full","files":["main.typ"],`+
					`"error":"QuotaExceededError","wait":"writes"}`, a.Attempt))
			return []uint32{a.Attempt}
		}, failures{{
			Cause: "page", Reason: "disk-full", Error: "QuotaExceededError", Wait: "writes", ElapsedMS: 1000,
			DeadlineMS: 5000, Prepared: true, Cuts: 1, Sent: 1,
		}}},
		{"the page fails with a name and a wait that are not ones", []uint{1}, func(t *testing.T, f *closeFixture) []uint32 {
			f.coordinator.requestWindow(1)
			a := f.frame(t, 1, "prepare")
			f.coordinator.report(1, f.generations[1], pageReply(t,
				`{"close":"failed","attempt":%d,"error":"Quota exceeded: /home/x","wait":"/home/x/main.typ"}`, a.Attempt))
			return []uint32{a.Attempt}
		}, failures{{Cause: "page", DeadlineMS: 5000, Prepared: true, Cuts: 1, Sent: 1}}},
		{"the prepare cannot be sent", nil, func(t *testing.T, f *closeFixture) []uint32 {
			f.coordinator.register(1, func() { f.released <- 1 })
			connectFailing(t, f, 1, "prepare")
			f.coordinator.requestWindow(1)
			synctest.Wait()
			return []uint32{f.coordinator.current.id}
		}, failures{{Cause: "prepare-send", Reason: "renderer", DeadlineMS: 5000, Prepared: true, Cuts: 1}}},
		{"the project approval cannot be sent", nil, func(t *testing.T, f *closeFixture) []uint32 {
			f.coordinator.register(1, func() { f.released <- 1 })
			connectFailing(t, f, 1, "project-approved")
			f.reply(1, 0, "project")
			a := f.frame(t, 1, "prepare")
			f.confirm(1, a.Attempt)
			synctest.Wait()
			return []uint32{a.Attempt}
		}, failures{{
			Cause: "approve-send", Reason: "renderer", DeadlineMS: 5000, Prepared: true, Cuts: 1, Sent: 1, Saved: 1,
			Presence: 1,
		}}},
		{"the stream detaches", []uint{1}, func(t *testing.T, f *closeFixture) []uint32 {
			f.coordinator.requestWindow(1)
			a := f.frame(t, 1, "prepare")
			time.Sleep(2 * time.Second)
			f.coordinator.detach(1, f.generations[1])
			return []uint32{a.Attempt}
		}, failures{{
			Cause: "detach", Reason: "renderer", ElapsedMS: 2000, DeadlineMS: 5000, Prepared: true, Cuts: 1, Sent: 1,
		}}},
		{"a new page replaces the held one", []uint{1}, func(t *testing.T, f *closeFixture) []uint32 {
			f.coordinator.requestWindow(1)
			a := f.frame(t, 1, "prepare")
			f.reply(1, a.Attempt, "saved")
			f.connect(t, 1)
			return []uint32{a.Attempt}
		}, failures{{
			Cause: "replaced", Reason: "replaced", DeadlineMS: 5000, Prepared: true, Cuts: 1, Sent: 1, Saved: 1,
		}}},
		{"a new page replaces an approved project change", []uint{1}, func(t *testing.T, f *closeFixture) []uint32 {
			a := projectApproved(t, f)
			f.connect(t, 1)
			return []uint32{a}
		}, failures{{
			Cause: "replaced", Reason: "replaced", DeadlineMS: 5000, Prepared: true, Cuts: 1, Sent: 1, Saved: 1,
			Presence: 1,
		}}},
		{"the renderer crashes during the attempt", []uint{1}, func(t *testing.T, f *closeFixture) []uint32 {
			f.coordinator.requestWindow(1)
			a := f.frame(t, 1, "prepare")
			f.coordinator.rendererCrashed(1)
			return []uint32{a.Attempt}
		}, failures{{Cause: "crashed", Reason: "crashed", DeadlineMS: 5000, Prepared: true, Cuts: 1, Sent: 1}}},
		{"the renderer crashed before the attempt", []uint{1}, func(t *testing.T, f *closeFixture) []uint32 {
			f.coordinator.rendererCrashed(1)
			f.coordinator.requestWindow(1)
			return []uint32{f.coordinator.current.id}
		}, failures{{Cause: "crashed", Reason: "crashed", DeadlineMS: 5000, Cuts: 1}}},
		{"quit replaces a window's attempt", []uint{1, 2}, func(t *testing.T, f *closeFixture) []uint32 {
			f.coordinator.requestWindow(1)
			a := f.frame(t, 1, "prepare")
			f.coordinator.requestAll()
			synctest.Wait()
			return []uint32{a.Attempt}
		}, failures{{Cause: "quit", DeadlineMS: 5000, Prepared: true, Cuts: 1, Sent: 1}}},
		{"the quit keeps the replaced attempt's deadline", []uint{1}, func(t *testing.T, f *closeFixture) []uint32 {
			// W-4: one deadline from the first request. Two seconds into the window's attempt a quit replaces it; the
			// quit's attempt expires three seconds later, at the deadline it inherited: 3000 ms of a 3000 ms budget.
			f.coordinator.requestWindow(1)
			a := f.frame(t, 1, "prepare")
			time.Sleep(2 * time.Second)
			f.coordinator.requestAll()
			f.frame(t, 1, "abort")
			quit := f.frame(t, 1, "prepare")
			time.Sleep(3 * time.Second)
			return []uint32{a.Attempt, quit.Attempt}
		}, failures{
			{Cause: "quit", ElapsedMS: 2000, DeadlineMS: 5000, Prepared: true, Cuts: 1, Sent: 1},
			{Cause: "expire", Reason: "timeout", ElapsedMS: 3000, DeadlineMS: 3000, Prepared: true, Cuts: 1, Sent: 1},
		}},
		{"the project change is refused", []uint{1}, func(t *testing.T, f *closeFixture) []uint32 {
			a := projectApproved(t, f)
			if !f.coordinator.beginProjectChange() {
				t.Fatal("the saved project change could not begin")
			}
			f.coordinator.rejectProjectChange()
			return []uint32{a}
		}, failures{{
			Cause: "leaving", Reason: "leaving", DeadlineMS: 5000, Prepared: true, Cuts: 1, Sent: 1, Saved: 1,
			Presence: 1,
		}}},
	}
	causes := map[string]bool{}
	for _, tc := range cases {
		for _, w := range tc.want {
			causes[w.Cause] = true
		}
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newCloseFixture(t, tc.windows...)
				got := recordFailures(t, f)
				attempts := tc.run(t, f)
				synctest.Wait()
				if len(attempts) != len(tc.want) {
					t.Fatalf("the case returned %d attempts for %d expected records", len(attempts), len(tc.want))
				}
				if len(*got) != len(tc.want) {
					t.Fatalf("close-failed recorded %d times, want %d: %+v", len(*got), len(tc.want), *got)
				}
				for i, want := range tc.want {
					want.Attempt = attempts[i]
					if (*got)[i] != want {
						t.Errorf("close-failed evidence %d\n got %+v\nwant %+v", i, (*got)[i], want)
					}
				}
			})
		})
	}
	// The ten abort causes of plan § 1 each name their site (two sites share replaced, two crashed).
	if len(causes) != 10 {
		t.Errorf("the cases name %d causes, want the 10 of plan § 1", len(causes))
	}
}
