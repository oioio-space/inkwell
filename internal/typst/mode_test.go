package typst

import (
	"errors"
	"fmt"
	"testing"

	"github.com/oioio-space/inkwell/internal/sidecar"
)

type fixedMode string

func (m fixedMode) NetworkMode() string { return string(m) }

func TestModeOf(t *testing.T) {
	for _, tt := range []struct {
		name   string
		engine interface{ NetworkMode() string }
		err    error
		want   string
	}{
		{"namespace tier", fixedMode(ModeNamespace), nil, "namespace"},
		{"namespace-free tier", fixedMode(ModeReduced), nil, "reduced"},
		{"refused", nil, fmt.Errorf("typst: %w: typst: no launcher", sidecar.ErrSandboxRefused), "refused"},
		{"inconclusive probe", nil, fmt.Errorf("typst: %w", sidecar.ErrProbeInconclusive), "pending"},
		{"any other failure", nil, errors.New("typst: disk full"), ""},
		{"not embedded", nil, fmt.Errorf("typst: %w", sidecar.ErrNotEmbedded), ""},
	} {
		if got := ModeOf(tt.engine, tt.err); got != tt.want {
			t.Errorf("%s: ModeOf = %q, want %q", tt.name, got, tt.want)
		}
	}
}
