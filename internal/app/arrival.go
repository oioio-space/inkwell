package app

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/oioio-space/inkwell/internal/blob"
)

// What [Files] says of the files on their way (design spec §4.16.1, AR-1 to AR-4).

const (
	// progressEvery bounds how often the listener of [Files.SetOnProgress] is told (AR-1).
	progressEvery = 250 * time.Millisecond
	// waitingAfter is how long after its last verified slice, or its first request, a version waits for someone (AR-4):
	// the timeout of one request.
	waitingAfter = 30 * time.Second
)

// ArrivalState says why the visible copy of an awaited path is not there yet (AR-5).
type ArrivalState string

// The states of an awaited path; when several hold, paused goes before failed, waiting, receiving and queued.
const (
	// ArrivalQueued: waiting for one of the transfer places, or for its next attempt.
	ArrivalQueued ArrivalState = "queued"
	// ArrivalReceiving: being asked for, or received and not yet written.
	ArrivalReceiving ArrivalState = "receiving"
	// ArrivalWaiting: nobody asked has it, or nothing verified arrived for 30 s.
	ArrivalWaiting ArrivalState = "waiting"
	// ArrivalFailed: the disk cannot take it.
	ArrivalFailed ArrivalState = "failed"
	// ArrivalPaused: the project is over its quota and the user has not confirmed.
	ArrivalPaused ArrivalState = "paused"
)

// awaitedCopy is the version awaited at a path, its hash encoded once for all the statuses that name it.
type awaitedCopy struct {
	v   blob.Ref
	hex string
}

// ArrivalFile is a path whose visible copy is awaited (AR-2).
type ArrivalFile struct {
	// Path is the file's path in the project.
	Path string
	// Hash names the version awaited there, in hex.
	Hash string
	// Size is its length, and Held how many of its bytes are here, verified. Held never goes down for one version
	// (AR-3).
	Size, Held int64
	// State says what it waits for.
	State ArrivalState
}

// SetOnProgress sets fn to be called when [Files.Status] changed, a change that only time causes included, at most
// once per 250 ms (AR-1): the store stream's [bridge.StoreServer.NotifyProgress]. fn runs
// on a goroutine of [Files.Run] and reads the status itself.
func (f *Files) SetOnProgress(fn func()) {
	f.mu.Lock()
	f.onProgress = fn
	f.mu.Unlock()
}

// changed tells [Files.pushProgress] that the status may have changed.
func (f *Files) changed() {
	select {
	case f.news <- struct{}{}:
	default:
	}
}

// pushProgress tells the listener of each change until ctx is done: at once after a quiet 250 ms, else at their end,
// the changes in between told by that one call.
func (f *Files) pushProgress(ctx context.Context) {
	stall := time.NewTimer(waitingAfter)
	stall.Stop() // armed by the first change that needs it
	defer stall.Stop()
	var last time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-f.news:
		case <-stall.C:
		}
		if wait := progressEvery - time.Since(last); wait > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}
		select {
		case <-f.news: // told by this call
		default:
		}
		f.mu.Lock()
		fn := f.onProgress
		if d, ok := f.nextStallLocked(); ok {
			stall.Reset(d)
		} else {
			stall.Stop() // nothing left that only time changes: no push of no news
		}
		f.mu.Unlock()
		last = time.Now()
		if fn != nil {
			fn()
		}
	}
}

// nextStallLocked is how long until the next version becomes waiting by time alone. The caller holds f.mu.
func (f *Files) nextStallLocked() (next time.Duration, ok bool) {
	now := f.now()
	for _, at := range f.heard {
		if d := at.Add(waitingAfter).Sub(now); d > 0 && (!ok || d < next) {
			next, ok = d, true
		}
	}
	return next, ok
}

// asking records the first request of a version: its 30 s start then (AR-4). An entry that outlived an attempt (no
// peer had the blob, zero; or a wait of [waitingAfter] already) is kept, so a retry never restarts the clock of a
// version waiting for someone: it waits until a verified slice.
func (f *Files) asking(ref blob.Ref) {
	f.mu.Lock()
	if _, ok := f.heard[ref]; !ok {
		f.heard[ref] = f.now()
	}
	f.mu.Unlock()
	f.changed()
}

// verified records a verified slice of a version.
func (f *Files) verified(ref blob.Ref) {
	f.mu.Lock()
	f.heard[ref] = f.now()
	f.mu.Unlock()
	f.changed()
}

// hereLocked reports whether the store holds the version ref, at its size.
func (f *Files) hereLocked(ref blob.Ref) bool {
	size, err := f.blobs.Size(ref.Hash)
	return err == nil && size == ref.Size
}

// awaitLocked makes the due paths of the version ref awaited. The caller holds f.mu.
func (f *Files) awaitLocked(ref blob.Ref) {
	var hex string
	for _, rel := range f.wanted[ref] {
		if f.dueAtLocked(rel, ref) {
			if hex == "" {
				hex = ref.Hash.Hex()
			}
			f.awaited[rel] = awaitedCopy{ref, hex}
		}
	}
}

// treeArrivalLocked brings the arrival to a new tree, current giving each path its version: a due path whose bytes
// are not here is awaited, one already here is not (AR-2: nothing blinks at a restart); a version over the size bound
// is refused at once, whatever pause or queue there is (AR-5); what was learnt of the versions that left is forgotten;
// and a pause over the quota ends once the rest fits (AR-8). The caller holds f.mu.
func (f *Files) treeArrivalLocked(current map[string]blob.Ref) {
	for rel, c := range f.awaited {
		if current[rel] != c.v {
			delete(f.awaited, rel)
		}
	}
	maps.DeleteFunc(f.heard, func(v blob.Ref, _ time.Time) bool {
		_, named := f.wanted[v]
		return !named
	})
	maps.DeleteFunc(f.refused, func(v blob.Ref, _ struct{}) bool {
		_, named := f.wanted[v]
		return !named
	})
	maxFile, _ := f.blobs.Limits()
	for v := range f.wanted {
		if v.Size < 0 || v.Size > maxFile {
			if _, known := f.refused[v]; !known {
				f.refused[v] = struct{}{}
				f.log.Warn("blob over the size limit not brought in", "hash", v.Hash, "size", v.Size)
			}
			continue
		}
		// A version with no due path has nothing to await: the store is not asked about it, so that a tree costs no
		// stat once the copies are written.
		if f.dueLocked(v) && !f.hereLocked(v) {
			f.awaitLocked(v)
		}
	}
	if f.paused {
		// A version with a size fault is never fetched: its forged size must not hold the pause (AR-8).
		rest := slices.DeleteFunc(slices.Collect(maps.Keys(f.wanted)), func(v blob.Ref) bool {
			_, fault := f.sizeFaults[v]
			return fault
		})
		f.paused = f.blobs.Plan(rest).NeedsConfirmation
	}
}

// appendAwaitedLocked appends to list the awaited paths among paths, those of the version ref, of which held bytes
// are here (all of them when here). The caller holds f.mu.
func (f *Files) appendAwaitedLocked(
	list []ArrivalFile, ref blob.Ref, paths []string, held int64, here bool, now time.Time,
) []ArrivalFile {
	var state ArrivalState
	for _, rel := range paths {
		c, ok := f.awaited[rel]
		if !ok || c.v != ref {
			continue
		}
		if state == "" {
			state = f.stateLocked(ref, here, now)
		}
		list = append(list, ArrivalFile{Path: rel, Hash: c.hex, Size: ref.Size, Held: held, State: state})
	}
	return list
}

// stateLocked is the state of the awaited paths of the version ref (AR-5). The caller holds f.mu.
func (f *Files) stateLocked(ref blob.Ref, here bool, now time.Time) ArrivalState {
	_, flying := f.flying[ref]
	at, asked := f.heard[ref]
	switch {
	case f.paused && !flying && !here: // a transfer in flight ends; a stored version lacks nothing
		return ArrivalPaused
	case f.failed[ref].unwritable:
		return ArrivalFailed
	case !here && asked && now.Sub(at) >= waitingAfter: // nothing is asked of anyone for bytes already here
		return ArrivalWaiting
	case flying && (asked || here): // asked for, or received and not yet written
		return ArrivalReceiving
	}
	return ArrivalQueued
}
