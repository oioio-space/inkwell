package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/oioio-space/inkwell/internal/app"
	"github.com/oioio-space/inkwell/internal/filelock"
	"github.com/oioio-space/inkwell/internal/i18n"
	"github.com/oioio-space/inkwell/internal/instance"
	"github.com/oioio-space/inkwell/internal/language"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/selfcheck"
	"github.com/oioio-space/inkwell/internal/sidecar"
)

// Exit codes of a launch (plan docs/plans/2026-11-11-oi-single-instance-open.md, rows R10-R18).
const (
	exitOK    = 0
	exitError = 1
	// exitUsage: the command line is not understood.
	exitUsage = 2
	// exitNoAnswer: an Inkwell of this profile runs but does not answer, or is of another version
	// (R11, R17).
	exitNoAnswer = 3
	// exitNoLock: the profile folder cannot be locked, so Inkwell does not start (R18).
	exitNoLock = 4
	// exitProjectBusy: the project folder is open in another Inkwell (another profile): this one
	// does not start, and does not retry (spec §14 point 8; OI3 gives the person's message).
	exitProjectBusy = 5
	// exitProjectNoLock: the project folder's file system cannot lock its lease, so this Inkwell
	// does not open it (spec §14 point 8, as R18 for the profile).
	exitProjectNoLock = 6
)

// afterTakeOverEnv is set to "1" in the environment of the image a project change restarts
// (rule N-12): that image reads it once, removes it, and says how the change went.
const afterTakeOverEnv = "INKWELL_AFTER_TAKEOVER"

// deps are the effects of a launch, injected so that the order of startup is tested.
type deps struct {
	stdout   io.Writer
	stderr   io.Writer
	log      *slog.Logger
	getenv   func(string) string
	unsetenv func(string) error
	getwd    func() (string, error)
	// homeDir returns the profile folder, created private to the user.
	homeDir func() (string, error)
	// start claims the profile or hands the request over (instance.Start).
	start func(ctx context.Context, dir string, req instance.Request) (*instance.Primary, error)
	// notify tells the person something went wrong, where no window exists.
	notify func(m message)
	// openHome, openProject and startNetwork open the identity, the project and the network: only
	// the primary reaches them, after the claim.
	openHome    func() (*os.Root, error)
	openProject func(own instance.Request) (*project.Project, error)
	// afterChange is set when this image was started by the restart of a project change.
	startNetwork func(ctx context.Context, home *os.Root, proj *project.Project, afterChange bool) (*app.Runtime, error)
	// window runs the window until it closes, once the network is up.
	window func(ctx context.Context, s *session) int
	// restartChange returns the kind of the project change rt recorded, "" when none
	// ([app.Runtime.RestartChange]).
	restartChange func(rt *app.Runtime) string
	// restartFolder returns the folder the restart opens when it is not the open project's: the
	// one a join installed ([app.Runtime.RestartFolder]); "" otherwise.
	restartFolder func(rt *app.Runtime) string
	// restart replaces this process image by a new launch on the project folder dir (rule N-12);
	// it returns only when it failed.
	restart func(dir string) error
	// check is the headless self-check of « inkwell --check » ([selfcheck.Run]).
	check func(context.Context) selfcheck.Result
}

// session is what the primary has open while its window runs.
type session struct {
	cancel context.CancelFunc
	proj   *project.Project
	rt     *app.Runtime
	queue  *openQueue
	// language is the language service of the window; shutdown waits until its child has exited
	// (rule N-14).
	language *language.Service
	// closing and closeInstance are the primary's Closing and Close: the first and the last step of
	// shutdown.
	closing       func()
	closeInstance func() error
	// loops are the window's loops, registered by it before it runs; shutdown waits for them.
	loops    shutdownLoops
	stopOnce sync.Once
	forced   bool // set by the desktop shutdown callback before the native loop returns
}

// stop is the shutdown of the session ([stopAll]), once: the window's OnShutdown runs it, and so
// does runPrimary after the window returned, in case the window ended without it.
func (s *session) stop(log *slog.Logger) {
	if s.forced {
		return
	}
	s.stopOnce.Do(func() {
		s.stopResources(log)
	})
}

func (s *session) stopResources(log *slog.Logger) {
	closeNetwork := func() error {
		s.language.Close() // its child ends before the network and the lock (rule N-14)
		err := s.rt.Close()
		sidecar.Shutdown() // and so does the sandbox holder, once the previews are closed
		return err
	}
	stopAll(s.closing, s.cancel, &s.loops, closeNetwork, s.proj.Close, s.closeInstance, log)
}

// stopAfterForce allows resource cleanup to finish when it can, while a store
// operation that never returns cannot keep the process alive.
func (s *session) stopAfterForce(log *slog.Logger) {
	s.forced = true
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.stopResources(log)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		log.Warn("leaving after an explicit force close with cleanup still pending")
	}
}

// startup runs a launch with the arguments args (the command line without the program name) and
// returns its exit code. The order is fixed (plan section 4.3): the headless commands (version,
// help, self-check), then the claim of the profile, and only then, in the primary, the
// identity, the project, the network and the window.
// A launch that hands its request over opens none of them.
func startup(args []string, d deps) int {
	if code, handled := headless(args, d); handled {
		return code
	}
	dir, err := d.homeDir()
	if err != nil {
		d.log.Error("opening the profile folder", "err", err)
		return exitError
	}
	// The language of the launch: the system's and the profile's choice, before any notification (rule L-5).
	lang := loadLanguage(d.getenv, dir, d.log)
	// Read once and removed, so that nothing started from this image inherits it (rule N-12).
	afterChange := d.getenv(afterTakeOverEnv) == "1"
	if err := d.unsetenv(afterTakeOverEnv); err != nil {
		d.log.Warn("clearing the restart marker", "err", err)
	}
	cwd, err := d.getwd()
	if err != nil {
		cwd = "" // relative arguments are then not found; absolute ones still open
	}
	req := instance.NewRequest(args, cwd, cmp.Or(d.getenv("XDG_ACTIVATION_TOKEN"), d.getenv("DESKTOP_STARTUP_ID")))
	ctx := context.Background()
	p, err := d.start(ctx, dir, req)
	switch {
	case errors.Is(err, instance.ErrNotResponding):
		d.notify(messageIn(lang, msgNotResponding))
		return exitNoAnswer
	case errors.Is(err, instance.ErrOtherVersion):
		d.notify(messageIn(lang, msgOtherVersion))
		return exitNoAnswer
	case errors.Is(err, instance.ErrNoLock):
		d.notify(messageIn(lang, msgNoLock))
		return exitNoLock
	case err != nil:
		d.log.Error("claiming the profile", "err", err)
		return exitError
	case p == nil:
		return exitOK // handed over: the running Inkwell shows it (R10)
	}
	// The lock lives as long as p: it must stay reachable until the very end (F13).
	defer runtime.KeepAlive(p)
	queue := newOpenQueue()
	p.Serve(queue.push)
	queue.own(req) // the primary's own arguments take the same path as forwarded ones
	code, change, restartDir := runPrimary(ctx, d, req, queue, p, dir, afterChange)
	if err := p.Close(); err != nil { // already done by a clean shutdown; a no-op then
		d.log.Warn("releasing the profile", "err", err)
	}
	if restartDir == "" {
		return code
	}
	// The session is closed and the lock released: the change is on disk, the next image loads it.
	// Its slog time opens the restart window of the network proof (rule J-7).
	d.log.Info("restarting", "change", change, "folder", restartDir)
	err = d.restart(restartDir)
	d.log.Error("restarting after a project change", "err", err)
	// No image got the restart marker: the next launch on this folder says how the change went.
	if err := leaveRestartMark(dir, restartDir); err != nil {
		d.log.Warn("recording the failed restart", "err", err)
	}
	d.notify(messageIn(lang, msgRestartFailed))
	return exitError
}

// runPrimary opens the identity, the project and the network, then runs the window. Once the
// window returned and the session is stopped, it returns the kind of the project change this
// image recorded and the folder to restart on (rule N-12; the joined folder for a join, rule J-6),
// else "" twice. profile is the profile folder.
func runPrimary(ctx context.Context, d deps, own instance.Request, queue *openQueue, p *instance.Primary, profile string, afterChange bool) (code int, change, restartDir string) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	home, err := d.openHome()
	if err != nil {
		d.log.Error("opening identity directory", "err", err)
		return exitError, "", ""
	}
	proj, err := d.openProject(own)
	if err != nil {
		_ = home.Close()
		return projectExit(d.log, err), "", ""
	}
	// A change on this folder whose restart failed is told like one that restarted (rule N-12).
	if takeRestartMark(profile, proj.Path()) {
		afterChange = true
	}
	rt, err := d.startNetwork(ctx, home, proj, afterChange)
	if err := home.Close(); err != nil {
		d.log.Warn("closing identity directory", "err", err)
	}
	if err != nil {
		d.log.Error("starting network", "err", err)
		_ = proj.Close()
		return exitError, "", ""
	}
	queue.open() // ready to show a file: launches are acknowledged from now on (« busy » until then)
	s := &session{cancel: cancel, proj: proj, rt: rt, queue: queue, language: language.New(proj.Path()), closing: p.Closing, closeInstance: p.Close}
	code = d.window(ctx, s)
	s.stop(d.log) // a no-op after the window's OnShutdown
	if change = d.restartChange(rt); change == "" {
		return code, "", ""
	}
	// A join restarts on the folder of the joined document, a take-over on the same folder.
	return code, change, cmp.Or(d.restartFolder(rt), proj.Path())
}

// projectExit logs why the project did not open and returns the launch's exit code: its own for a
// folder another Inkwell holds and for one whose file system cannot lock, each never retried.
func projectExit(log *slog.Logger, err error) int {
	switch {
	case errors.Is(err, project.ErrProjectBusy):
		log.Error("the project folder is open in another Inkwell", "err", err)
		return exitProjectBusy
	case errors.Is(err, filelock.ErrNoLock):
		log.Error("the project folder cannot be locked", "err", err)
		return exitProjectNoLock
	}
	log.Error("opening project", "err", err)
	return exitError
}

// stopAll is the shutdown of the primary, in this order: answer « closing » to any new launch, so
// that it waits for the lock instead of handing over to a process that is going away; stop the
// loops and close the network and the project; and only then let the lock go (rule D-HOLD).
func stopAll(closing func(), cancel context.CancelFunc, loops *shutdownLoops, closeNetwork, closeProject, closeInstance func() error, log *slog.Logger) {
	closing()
	shutdown(cancel, loops, closeNetwork, closeProject, log)
	if err := closeInstance(); err != nil {
		log.Warn("releasing the profile", "err", err)
	}
}

// message is a notification of a launch that has no window: a title and a body.
type message struct{ title, body string }

// The notifications of a launch with no window (plan section 2): native.* keys, each with a title and a body, in
// the language of the launch (rule L-10).
const (
	msgNotResponding = "native.notResponding" // R11
	msgOtherVersion  = "native.otherVersion"  // R17
	msgNoLock        = "native.noLock"        // R18
	msgRestartFailed = "native.restartFailed" // N-12
)

// messageIn returns the notification id in the language l.
func messageIn(l *i18n.Language, id string) message {
	return message{l.Text(id+".title", nil), l.Text(id+".body", nil)}
}

// notifyTimeout bounds the desktop notification, so that a stuck bus never holds a launch.
const notifyTimeout = 2 * time.Second

// tell prints m on standard error and shows it as a desktop notification when one can be sent.
func tell(m message) {
	_, _ = fmt.Fprintf(os.Stderr, "%s: %s\n", m.title, m.body)
	ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
	defer cancel()
	_ = desktopNotify(ctx, m) // standard error already has it
}
