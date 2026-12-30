package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"github.com/oioio-space/inkwell/internal/version"
)

// usage is the command line, as « --help » and a refused command line show it.
const usage = `Usage: inkwell [FILE | FOLDER]...
       inkwell --version
       inkwell --check
       inkwell --help

  --version  print the version, then exit
  --check    check that this system can lay out and complete a document,
             without opening a window, then exit
  --help     print this help, then exit
`

// versionRequested reports whether args, the command line without the program
// name, ask only for the version. It is checked before anything else starts,
// so that "inkwell --version" never opens a window, a project or the network.
func versionRequested(args []string) bool {
	return len(args) == 1 && slices.Contains([]string{"--version", "-version", "version"}, args[0])
}

// headless runs the command lines that open nothing: the version, the help and
// the self-check. handled reports whether args were one of them.
func headless(args []string, d deps) (code int, handled bool) {
	switch {
	case versionRequested(args):
		_, _ = fmt.Fprintln(d.stdout, version.Current())
	case len(args) == 1 && slices.Contains([]string{"--help", "-help", "-h"}, args[0]):
		_, _ = fmt.Fprint(d.stdout, usage)
	case slices.Equal(args, []string{"--check"}):
		// An interrupted check is cancelled, not killed: it removes its folder.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		context.AfterFunc(ctx, stop) // a second signal then ends a check that does not stop
		result := d.check(ctx)
		_, _ = fmt.Fprint(d.stdout, result)
		if result.Err != nil {
			_, _ = fmt.Fprintln(d.stderr, result.Err)
		}
		if !result.OK() {
			return exitError, true
		}
	case slices.Contains(args, "--check"):
		_, _ = fmt.Fprint(d.stderr, usage)
		return exitUsage, true
	default:
		return 0, false
	}
	return exitOK, true
}
