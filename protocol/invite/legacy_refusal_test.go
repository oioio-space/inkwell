package invite_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/oioio-space/inkwell/protocol/invite"
)

// PQ1d2c2b « classical removed »: an invitation text of version 1 ("inkwell1:", written by the last version that knew
// it, testdata/legacy) is malformed: there is one ticket and one parser.
func TestParseTextV2RefusesTicketV1Text(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "testdata", "legacy", "ticket_v1.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if tk, err := invite.ParseTextV2(string(b)); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("ParseTextV2(inkwell1: text) = %+v, %v; want ErrMalformed", tk, err)
	}
	// A version 2 body under the prefix of version 1: the prefix is the gate of the text, not only the body.
	text := sampleTicket().Text()
	if tk, err := invite.ParseTextV2("inkwell1:" + text[len("inkwell2:"):]); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("ParseTextV2(inkwell1: prefix on a version 2 body) = %+v, %v; want ErrMalformed", tk, err)
	}
}
