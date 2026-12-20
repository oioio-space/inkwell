// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/protocol/repo"
)

func TestRunWritesOneVerdictPerLine(t *testing.T) {
	const from, me, doc = "12D3KooWQK1wnefoLrcVHbbnf5tLzbopUd3K3bFAoJpA7YJgL5pV", "12D3KooWDwTirQce1RRKnasT5fPVFgzXCy6SiRgSwrwPGLC7zE91", "4NMNnkMhL8jXrdJ9jamS58PAVdXu"
	msg := func(typ string, extra map[string]any) string {
		m := map[string]any{"type": typ, "senderId": from, "targetId": me, "documentId": doc}
		maps.Copy(m, extra)
		b, err := repo.Encode(m)
		if err != nil {
			t.Fatal(err)
		}
		return hex.EncodeToString(b)
	}
	ctx := func(known bool, admitted ...string) string {
		b, _ := json.Marshal(map[string]any{"from": from, "me": me, "admitted": admitted, "known": known})
		return string(b)
	}
	lines := []string{
		`{"id":"ok","input_hex":"` + msg("sync", map[string]any{"data": []byte{1}}) + `","context":` + ctx(true, doc) + `}`,
		`{"id":"held","input_hex":"` + msg("sync", map[string]any{"data": []byte{1}}) + `","context":` + ctx(false) + `}`,
		`{"id":"refused","input_hex":"` + msg("sync", map[string]any{"data": []byte{1}}) + `","context":` + ctx(true) + `}`,
		`{"id":"ignored","input_hex":"` + msg("future", nil) + `","context":` + ctx(true, doc) + `}`,
		`{"id":"nocontextknown","input_hex":"` + msg("sync", map[string]any{"data": []byte{1}}) + `","context":{"from":"` + from + `","me":"` + me + `"}}`,
	}
	var out bytes.Buffer
	if err := run(strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	want := []string{
		`{"id":"ok","verdict":"admitted"}`,
		`{"id":"held","verdict":"undecided"}`,
		`{"id":"refused","verdict":"refused","reason":"document not in the admitted set"}`,
		`{"id":"ignored","verdict":"ignored"}`,
		`{"id":"nocontextknown","verdict":"refused","reason":"document not in the admitted set"}`,
	}
	if got := strings.Split(strings.TrimSpace(out.String()), "\n"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestRunStopsOnAMalformedLine(t *testing.T) {
	for _, in := range []string{`{"id":"x","input_hex":"zz","context":{}}`, `not json`} {
		if err := run(strings.NewReader(in+"\n"), &bytes.Buffer{}); err == nil {
			t.Errorf("run(%q) = nil, want an error", in)
		}
	}
}
