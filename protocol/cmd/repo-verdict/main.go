// SPDX-License-Identifier: MPL-2.0

// Command repo-verdict is the Go half of the repo message parser differential (ADR 0052). It reads JSON lines
// {id, input_hex, context} (the TypeScript side writes them, with more fields it ignores) on standard input and writes
// one JSON line {id, verdict, reason} per input line on standard output:
//
//	admitted   the message passed protocol/repo.Decode
//	undecided  the message passed and AH-1 holds it (spec §9.4)
//	ignored    an unknown type (N14)
//	refused    Decode failed; reason is its error text, the PF-5 reason of a presence refusal
//
// reason is present only on a refusal. A line that is not JSON or whose input_hex is not hexadecimal stops the
// program with a non-zero status: the differential must never skip a line.
package main

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/oioio-space/inkwell/protocol/repo"
)

type line struct {
	ID       string       `json:"id"`
	InputHex string       `json:"input_hex"`
	Context  repo.Context `json:"context"`
}

type verdict struct {
	ID      string `json:"id"`
	Verdict string `json:"verdict"`
	Reason  string `json:"reason,omitzero"`
}

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "repo-verdict:", err)
		os.Exit(1)
	}
}

// run streams the verdicts of every line of in to out.
func run(in io.Reader, out io.Writer) error {
	dec := json.NewDecoder(bufio.NewReader(in))
	w := bufio.NewWriter(out)
	enc := json.NewEncoder(w)
	for n := 1; ; n++ {
		l := line{Context: repo.Context{Known: true}} // an absent "known" is a known set (§9.4 AH-1)
		if err := dec.Decode(&l); errors.Is(err, io.EOF) {
			return w.Flush()
		} else if err != nil {
			return fmt.Errorf("line %d: %w", n, err)
		}
		input, err := hex.DecodeString(l.InputHex)
		if err != nil {
			return fmt.Errorf("line %d (%s): input_hex: %w", n, l.ID, err)
		}
		if err := enc.Encode(judge(l.ID, input, l.Context)); err != nil {
			return err
		}
	}
}

// judge is the verdict of repo.Decode on input under ctx.
func judge(id string, input []byte, ctx repo.Context) verdict {
	res, err := repo.Decode(input, ctx)
	switch {
	case err != nil:
		return verdict{ID: id, Verdict: "refused", Reason: err.Error()}
	case res.Ignored:
		return verdict{ID: id, Verdict: "ignored"}
	case res.Message.Undecided:
		return verdict{ID: id, Verdict: "undecided"}
	default:
		return verdict{ID: id, Verdict: "admitted"}
	}
}
