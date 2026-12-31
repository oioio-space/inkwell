package bridge

import "github.com/oioio-space/inkwell/internal/transport"

// BR1PeerState reports what r holds for peer: a queue and its sender in the attached session, and
// failure counters (rule BR1-3).
func (r *Router) BR1PeerState(peer transport.PeerID) (queue, counts bool) {
	s := r.current()
	if s != nil {
		s.omu.Lock()
		queue = s.out[peer] != nil
		s.omu.Unlock()
	}
	r.mu.Lock()
	counts = r.counts[peer] != nil
	r.mu.Unlock()
	return queue, counts
}

// BR1QueuesLocked reports whether the queue lock of the attached session is held.
func (r *Router) BR1QueuesLocked() bool {
	s := r.current()
	if !s.omu.TryLock() {
		return true
	}
	s.omu.Unlock()
	return false
}
