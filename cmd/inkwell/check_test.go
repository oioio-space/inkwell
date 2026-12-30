package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/internal/app"
	"github.com/oioio-space/inkwell/internal/instance"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/selfcheck"
)

// runHeadless runs startup with deps whose every launch effect fails the test:
// only the outputs and check may be used, and check only when it is not nil.
func runHeadless(
	t *testing.T, check func(context.Context) selfcheck.Result, args ...string,
) (code int, stdout, stderr string) {
	t.Helper()
	forbidden := func(name string) { t.Helper(); t.Errorf("startup(%q) called %s", args, name) }
	if check == nil {
		check = func(context.Context) selfcheck.Result { forbidden("check"); return selfcheck.Result{} }
	}
	var out, errOut bytes.Buffer
	code = startup(args, deps{
		stdout:   &out,
		stderr:   &errOut,
		log:      slog.New(slog.DiscardHandler),
		getenv:   func(string) string { forbidden("getenv"); return "" },
		unsetenv: func(string) error { forbidden("unsetenv"); return nil },
		getwd:    func() (string, error) { forbidden("getwd"); return "", nil },
		homeDir:  func() (string, error) { forbidden("homeDir"); return "", errors.New("no") },
		start: func(context.Context, string, instance.Request) (*instance.Primary, error) {
			forbidden("start")
			return nil, errors.New("no")
		},
		notify:   func(message) { forbidden("notify") },
		openHome: func() (*os.Root, error) { forbidden("openHome"); return nil, errors.New("no") },
		openProject: func(instance.Request) (*project.Project, error) {
			forbidden("openProject")
			return nil, errors.New("no")
		},
		startNetwork: func(context.Context, *os.Root, *project.Project, bool) (*app.Runtime, error) {
			forbidden("startNetwork")
			return nil, errors.New("no")
		},
		window:  func(context.Context, *session) int { forbidden("window"); return exitError },
		restart: func(string) error { forbidden("restart"); return errors.New("no") },
		check:   check,
	})
	return code, out.String(), errOut.String()
}

func TestCheckRunsBeforeTheProfile(t *testing.T) {
	for _, tt := range []struct {
		name       string
		result     selfcheck.Result
		code       int
		out, cause string
	}{
		{"ok", selfcheck.Result{Sandbox: "namespace"}, exitOK, "sandbox: namespace\ncheck: ok\n", ""},
		{
			"failed",
			selfcheck.Result{Sandbox: "refused", Failed: selfcheck.StepSandbox, Err: errors.New("no seccomp")},
			exitError, "sandbox: refused\ncheck: failed: sandbox\n", "no seccomp\n",
		},
	} {
		checks := 0
		check := func(context.Context) selfcheck.Result { checks++; return tt.result }
		code, stdout, stderr := runHeadless(t, check, "--check")
		if code != tt.code || checks != 1 || stdout != tt.out || stderr != tt.cause {
			t.Errorf("%s: code %d, %d checks, stdout %q, stderr %q", tt.name, code, checks, stdout, stderr)
		}
	}
}

func TestCheckRejectsExtraArguments(t *testing.T) {
	for _, args := range [][]string{{"--check", "x"}, {"x", "--check"}, {"--check", "--version"}, {"--check", "--check"}} {
		code, stdout, stderr := runHeadless(t, nil, args...)
		if code != exitUsage || stdout != "" || !strings.Contains(stderr, "Usage: inkwell") {
			t.Errorf("startup(%q) = %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
}

func TestHelpNamesCheck(t *testing.T) {
	for _, arg := range []string{"--help", "-help", "-h"} {
		code, stdout, stderr := runHeadless(t, nil, arg)
		if code != exitOK || stderr != "" ||
			!strings.Contains(stdout, "--version") || !strings.Contains(stdout, "--check") {
			t.Errorf("startup(%q) = %d, stdout %q, stderr %q", arg, code, stdout, stderr)
		}
	}
}
