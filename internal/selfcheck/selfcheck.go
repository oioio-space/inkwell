// Package selfcheck is the headless self-check of « inkwell --check » (plan
// docs/plans/2026-12-30-sb2p-apparmor-package.md, (c)): it decides the sandbox
// tier, compiles a small document to PDF with the pinned typst and asks the
// pinned tinymist one completion, without a window, a project or the network.
//
//	result := selfcheck.Run(ctx)
//	fmt.Print(result) // "sandbox: namespace\ncheck: ok\n"
package selfcheck

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/oioio-space/inkwell/internal/sidecar"
	"github.com/oioio-space/inkwell/internal/typst"
)

// deadline bounds the compilation and the completion.
const deadline = 60 * time.Second

// mainFile is the document of the check, and document its content.
const (
	mainFile = "main.typ"
	document = "= Inkwell\n\nSelf-check.\n"
)

// modeUnavailable is printed where [typst.ModeOf] has no word.
const modeUnavailable = "unavailable"

// Step names the step of the check that failed.
type Step string

// The steps of the check, in order.
const (
	StepSandbox    Step = "sandbox"
	StepCompile    Step = "compile"
	StepCompletion Step = "completion"
)

// Result is what the check found.
type Result struct {
	// Sandbox is the mode of [typst.ModeOf], or "unavailable".
	Sandbox string
	// Failed is the first step that failed, empty when all passed.
	Failed Step
	// Err is why it failed; nil when all passed.
	Err error
}

// OK reports whether every step passed.
func (r Result) OK() bool { return r.Failed == "" }

// String is the two lines of « inkwell --check ».
func (r Result) String() string {
	verdict := "ok"
	if !r.OK() {
		verdict = "failed: " + string(r.Failed)
	}
	return "sandbox: " + r.Sandbox + "\ncheck: " + verdict + "\n"
}

// steps are the three steps of the check.
type steps struct {
	// sandbox starts the engine and returns its mode ([typst.ModeOf]).
	sandbox             func() (string, error)
	compile, completion func(context.Context) error
}

func run(ctx context.Context, s steps) Result {
	mode, err := s.sandbox()
	if mode == "" {
		mode = modeUnavailable
	}
	r := Result{Sandbox: mode}
	if err != nil {
		r.Failed, r.Err = StepSandbox, err
		return r
	}
	if err := s.compile(ctx); err != nil {
		r.Failed, r.Err = StepCompile, err
	} else if err := s.completion(ctx); err != nil {
		r.Failed, r.Err = StepCompletion, err
	}
	return r
}

// Run runs the check. A 60 s deadline, and ctx, bound the compilation and the
// completion; the sandbox step takes no context (its probe has its own bounds).
// The sidecars, packages and fonts it extracts go to one private temporary folder
// that it removes, and the sandbox probe removes its own: nothing goes to the
// person's cache or profile.
func Run(ctx context.Context) Result {
	ctx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()
	dir, project, err := prepare()
	if err != nil {
		return Result{Sandbox: modeUnavailable, Failed: StepSandbox, Err: err}
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			slog.Warn("self-check folder left behind", "err", err)
		}
	}()
	defer sidecar.Shutdown() // the sandbox holder runs a program of dir
	cache := filepath.Join(dir, "cache")

	var engine *typst.Engine
	return run(ctx, steps{
		sandbox: func() (string, error) {
			var err error
			engine, err = typst.New(typst.Config{CacheDir: cache})
			return typst.ModeOf(engine, err), err
		},
		compile: func(ctx context.Context) error {
			res, err := engine.Compile(ctx, typst.Project{Root: project}, mainFile, typst.WithFormats(typst.FormatPDF))
			if err != nil {
				return err
			}
			if len(res.PDF) == 0 {
				return errors.New("selfcheck: the compilation produced no PDF")
			}
			return nil
		},
		completion: func(ctx context.Context) error { return complete(ctx, project, cache) },
	})
}

// prepare makes the temporary folder of the check and, in it, the project.
func prepare() (dir, project string, err error) {
	dir, err = os.MkdirTemp("", "inkwell-check-")
	if err != nil {
		return "", "", fmt.Errorf("selfcheck: %w", err)
	}
	project = filepath.Join(dir, "project")
	if err = os.Mkdir(project, 0o700); err == nil {
		err = os.WriteFile(filepath.Join(project, mainFile), []byte(document), 0o600)
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", "", fmt.Errorf("selfcheck: %w", err)
	}
	return dir, project, nil
}
