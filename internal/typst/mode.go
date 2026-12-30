package typst

import (
	"errors"

	"github.com/oioio-space/inkwell/internal/sidecar"
)

// The sandbox modes [ModeOf] answers (ADR 0044 point 7). The empty string is
// any other start failure.
const (
	// ModeNamespace: Typst runs in the namespace tier.
	ModeNamespace = "namespace"
	// ModeReduced: Typst runs in the namespace-free tier.
	ModeReduced = "reduced"
	// ModeRefused: this system cannot confine Typst ([sidecar.ErrSandboxRefused]).
	ModeRefused = "refused"
	// ModePending: the sandbox probe was inconclusive; a later start may
	// succeed ([sidecar.ErrProbeInconclusive]).
	ModePending = "pending"
)

// ModeOf says how Typst is confined on this system, or why it is not: it is the
// one mapping from the outcome of starting an engine ([New]) to a mode word.
// eng is read only when err is nil.
func ModeOf(eng interface{ NetworkMode() string }, err error) string {
	switch {
	case err == nil:
		return eng.NetworkMode()
	case errors.Is(err, sidecar.ErrSandboxRefused):
		return ModeRefused
	case errors.Is(err, sidecar.ErrProbeInconclusive):
		return ModePending
	}
	return ""
}
