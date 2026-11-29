package invite

// DecisionsWaiting returns how many requests of h wait for its admission lock, for the tests of rule IV-3.
func DecisionsWaiting(h *Host) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.waiting
}

// MaxTickets is the bound of the open invitations of a host.
const MaxTickets = maxTickets

// WelcomeBuilds returns how many times h encoded a Welcome, for the test of review finding 1.
func WelcomeBuilds(h *Host) int64 { return h.builds.Load() }
