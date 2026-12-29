// SPDX-License-Identifier: MPL-2.0

// Command loadercheck is the command form of package loadercheck, kept for the frozen criteria of gates/CV1.toml.
//
// Usage: go run ./cmd/vectors/testdata/loadercheck <dir>.
package main

import (
	"os"

	"github.com/oioio-space/inkwell/protocol/cmd/vectors/internal/loadercheck"
)

func main() {
	os.Exit(loadercheck.Run(os.Args[1:], os.Stdout, os.Stderr))
}
