package bridge

// The decoders of the two responses only the webview reads in production (store/tree.ts, store/protocol.ts):
// Go keeps them for its own round-trip, limit and fuzz tests, so they live with the tests and leave the
// production binary (deadcode, 2026-12-04).

import (
	"encoding/binary"
	"fmt"
	"unicode/utf8"

	"github.com/oioio-space/inkwell/internal/project"
)

// DecodeAside parses the payload built by [EncodeAside]: a known outcome and a
// UTF-8 name, not empty when the file moved.
func DecodeAside(b []byte) (project.AsideOutcome, string, error) {
	if len(b) < 1 || project.AsideOutcome(b[0]) > project.AsideNotHers || !utf8.Valid(b[1:]) ||
		(project.AsideOutcome(b[0]) == project.AsideMoved && len(b) == 1) {
		return 0, "", fmt.Errorf("%w: set aside payload of %d bytes", ErrMalformed, len(b))
	}
	return project.AsideOutcome(b[0]), string(b[1:]), nil
}

// DecodeTreeResult parses the payload built by [EncodeTreeResult]: each
// refusal's path and reason (Err is nil). It returns an error wrapping
// [ErrMalformed] for anything else, an unknown reason or a path that is not
// UTF-8 included.
func DecodeTreeResult(b []byte) ([]project.Rejection, error) {
	if len(b) < 5 || b[0] != treeVersion {
		return nil, fmt.Errorf("%w: tree result header", ErrMalformed)
	}
	count := binary.BigEndian.Uint32(b[1:])
	b = b[5:]
	if uint64(count) > uint64(len(b))/3 {
		return nil, fmt.Errorf("%w: %d refusals in %d bytes", ErrMalformed, count, len(b))
	}
	out := make([]project.Rejection, 0, count)
	for range count {
		if len(b) < 3 {
			return nil, fmt.Errorf("%w: truncated refusal", ErrMalformed)
		}
		reason := project.RejectReason(b[0])
		n := int(binary.BigEndian.Uint16(b[1:]))
		if reason < project.RejectName || reason > project.RejectDisk || len(b)-3 < n || !utf8.Valid(b[3:3+n]) {
			return nil, fmt.Errorf("%w: refusal of reason %d and %d bytes", ErrMalformed, reason, n)
		}
		out = append(out, project.Rejection{Path: string(b[3 : 3+n]), Reason: reason})
		b = b[3+n:]
	}
	if len(b) != 0 {
		return nil, fmt.Errorf("%w: %d trailing bytes", ErrMalformed, len(b))
	}
	return out, nil
}
