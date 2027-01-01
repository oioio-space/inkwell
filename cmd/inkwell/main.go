// Command inkwell is the desktop application: it opens the editor window and
// wires the webview to the network through the bridge (docs/architecture.md).
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/oioio-space/inkwell"
	"github.com/oioio-space/inkwell/internal/app"
	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/i18n"
	"github.com/oioio-space/inkwell/internal/instance"
	"github.com/oioio-space/inkwell/internal/language"
	"github.com/oioio-space/inkwell/internal/launch"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/selfcheck"
	"github.com/oioio-space/inkwell/internal/transport"
)

const (
	// appID is the reverse-DNS identifier of the application on Linux: the name of the
	// .desktop file, the AppStream component and the icons (ADR 0025).
	appID = "io.github.oioio_space.Inkwell"
	// lanEnv turns local network discovery on ("1"; off otherwise) in the desktop and the server builds: the
	// two-instance local e2e tests that need it set it for their launch.
	lanEnv = "INKWELL_LAN"
	// rendezvousEnv is the URL of the Wormhole rendezvous server that carries
	// the short codes: unset for the public server, "off" for no codes.
	rendezvousEnv = "INKWELL_RENDEZVOUS"
	// exportDirEnv, when set, is where "Exporter en PDF" saves without asking:
	// for headless runs (end-to-end tests), where no dialog can open.
	exportDirEnv = "INKWELL_EXPORT_DIR"
)

// run is the launch of Inkwell; configure, when set, adjusts the application before it runs (the
// native performance build). It exits with the code of [startup] when that is not 0.
func run(configure func(*application.App, *application.WebviewWindow)) {
	if code := startup(os.Args[1:], liveDeps(configure)); code != exitOK {
		os.Exit(code)
	}
}

// liveDeps are the real effects of a launch.
func liveDeps(configure func(*application.App, *application.WebviewWindow)) deps {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	var wails atomic.Pointer[application.App] // the export dialog needs the application, created last
	return deps{
		stdout:   os.Stdout,
		stderr:   os.Stderr,
		log:      log,
		getenv:   startEnv(), // the activation token survives GTK there
		unsetenv: os.Unsetenv,
		getwd:    os.Getwd,
		homeDir:  app.HomeDir,
		start: func(ctx context.Context, dir string, req instance.Request) (*instance.Primary, error) {
			return instance.Start(ctx, dir, req, instance.Options{})
		},
		notify:      tell,
		openHome:    app.OpenHome,
		openProject: openProject,
		startNetwork: func(ctx context.Context, home *os.Root, proj *project.Project, afterChange bool) (*app.Runtime, error) {
			choose := func(name string) (string, error) {
				return wails.Load().Dialog.SaveFile().SetFilename(name).AddFilter("PDF", "*.pdf").PromptForSingleSelection()
			}
			chooseStats := func(name string) (string, error) {
				return wails.Load().Dialog.SaveFile().SetFilename(name).AddFilter("JSON", "*.json").PromptForSingleSelection()
			}
			if dir := os.Getenv(exportDirEnv); dir != "" {
				choose, chooseStats = app.DirChooser(dir), app.DirChooser(dir)
			}
			return app.Start(ctx, home, app.Options{
				Log:                  log,
				Project:              proj,
				Port:                 app.DefaultPort,
				LAN:                  lanEnabled(),
				RendezvousURL:        os.Getenv(rendezvousEnv),
				ExportChoose:         choose,
				StatsChoose:          chooseStats,
				AfterChange:          afterChange,
				CanRestart:           canRestart,
				OnJoinRequests:       joinRequestsHook(emitterOf(&wails)),
				OnJoinRequestExpired: joinRequestExpiredHook(emitterOf(&wails)),
			})
		},
		window: func(ctx context.Context, s *session) int {
			return runWindow(ctx, s, log, &wails, configure)
		},
		restartChange: (*app.Runtime).RestartChange,
		restartFolder: (*app.Runtime).RestartFolder,
		restart:       restartImage,
		check:         selfcheck.Run,
	}
}

// lanEnabled reports whether local network discovery is on: opt-in with INKWELL_LAN=1, in the desktop and the server
// builds alike (an end-to-end instance would otherwise announce itself under the production discovery name).
func lanEnabled() bool {
	return os.Getenv(lanEnv) == "1"
}

// emitterOf gives the event emitter of the application once it is created, nil before.
func emitterOf(holder *atomic.Pointer[application.App]) func() func(string, ...any) bool {
	return func() func(string, ...any) bool {
		if w := holder.Load(); w != nil {
			return w.Event.Emit
		}
		return nil
	}
}

// joinRequestsHook is the [app.Options.OnJoinRequests] of the application: it publishes each snapshot of the waiting
// requests to the webview through the emitter that emitter returns at that time (nil while the application is not
// created yet).
func joinRequestsHook(emitter func() func(string, ...any) bool) func([]app.JoinRequest) {
	return func(requests []app.JoinRequest) {
		if emit := emitter(); emit != nil {
			emit(app.JoinRequestsEvent, requests)
		}
	}
}

// joinRequestExpiredHook is the [app.Options.OnJoinRequestExpired] of the application: the webview is told which
// request expired, through the emitter at that time (nil while the application is not created yet).
func joinRequestExpiredHook(emitter func() func(string, ...any) bool) func(app.JoinRequest) {
	return func(request app.JoinRequest) {
		if emit := emitter(); emit != nil {
			emit(app.JoinRequestExpiredEvent, request)
		}
	}
}

// boundServices is the list of services bound to the webview; each is wrapped by [codedService].
func boundServices(session *app.Session, projects *app.Projects, preview *app.PreviewService, present *app.PresentService, stats *app.StatsService, language *app.LanguageService) []application.Service {
	return []application.Service{
		codedService(session),
		codedService(projects),
		codedService(preview),
		codedService(present),
		codedService(stats),
		codedService(language),
	}
}

// codedService binds service so that an error its methods return reaches the webview as a code (rule L-9). Wails v3
// marshals a service's errors with the service's own MarshalError, then with its default (the exported fields of the
// error, "{}" for ours), never with the application's Options.MarshalError: pkg/application/bindings.go, Bindings.Add,
// wraps the service's marshaler with defaultMarshalError. Without this, every code reached the webview as "internal".
func codedService[T any](service *T) application.Service {
	return application.NewServiceWithOptions(service, application.ServiceOptions{MarshalError: i18n.MarshalError})
}

// runWindow serves the webview of the open project until the window closes.
func runWindow(ctx context.Context, s *session, log *slog.Logger, wailsApp *atomic.Pointer[application.App], configure func(*application.App, *application.WebviewWindow)) int {
	proj, rt := s.proj, s.rt
	router := bridge.NewRouter(rt.Repo, log)
	router.UseDrain(rt.Bridge)
	router.OnActivity(rt.Node.NoteActivity) // the page's traffic is the app in use (spec §8.6, H-17)

	if err := proj.Backup(time.Now(), backupsKept); err != nil {
		log.Warn("backing up project", "err", err) // not fatal: the store still works
	}
	var kv bridge.KV = rt.Files
	if probe, ok := ctx.Value(closeProbeKey{}).(closeProbe); ok && probe.wrapKV != nil {
		kv = probe.wrapKV(kv)
	}
	storeServer := bridge.NewStoreServer(kv, rt.Files, rt.Files, log)
	storeServer.UseDrain(rt.Bridge)
	// A held or unsafe blob path: the webview reads its BlobState.
	rt.Files.SetOnHeld(storeServer.NotifyBlob)
	rt.Files.SetOnStored(storeServer.NotifyStored)
	rt.Files.SetOnProgress(storeServer.NotifyProgress)
	windows := newWindowHost() // nil without native windows (the server build)
	var winService app.Windows
	var closer *closeCoordinator
	var shouldQuit func() bool
	if windows != nil {
		winService = windows
		closer = newCloseCoordinator()
		closer.observe = func(event string, value any) { observeClose(ctx, event, value) }
		closer.pause = s.queue.pause
		closer.drain = func(deadline time.Time) {
			drainOnClose(s.queue, func() {}, min(drainTimeout, time.Until(deadline)), log)
		}
		shouldQuit = closer.shouldQuit
		router.OnPresenceHandoff(func(conn bridge.Conn, attempt uint32) {
			if stream, ok := conn.(*application.StreamConn); ok {
				if window := stream.Window(); window != nil {
					closer.presence(window.ID(), attempt)
				}
			}
		})
	}
	presentHub := app.NewPresent(log)
	languageService := s.language
	uiLang := processLanguage()
	uiService := app.NewLanguageService(uiLang, func(st i18n.State) {
		if w := wailsApp.Load(); w != nil {
			w.Event.Emit(app.LanguageEvent, st)
		}
	})

	// Before GTK starts (block WC1i). A failure leaves the first preview as it was: slower, and deaf to a close meanwhile.
	if err := skipPluginScan(); err != nil {
		log.Warn("skipping the plugin scan", "err", err)
	}
	loops := &s.loops
	assetToken := app.NewAssetToken()
	wails := application.New(application.Options{
		Name:        "Inkwell",
		Description: "Éditeur collaboratif Typst, sans serveur",
		Services: boundServices(rt.Session, app.NewProjects(proj, rt.Files), app.NewPreviewService(rt.Preview),
			app.NewPresentService(winService), rt.Stats, uiService),
		// An error a binding returns reaches the webview as a code, never as Go's text (rule L-9).
		MarshalError: i18n.MarshalError,
		Assets: application.AssetOptions{
			Handler: app.ProjectImages(proj, assetToken, application.AssetFileServerFS(inkwell.Assets)),
			Middleware: func(next http.Handler) http.Handler {
				return app.QuietCallErrors(app.CSPNonce()(app.PageToken(assetToken)(app.LanguagePage(uiLang)(next))))
			},
		},
		// Used only by `-tags server` builds (headless end-to-end tests): bound to
		// loopback, port from INKWELL_SERVER_PORT.
		Server: application.ServerOptions{Host: "127.0.0.1", Port: serverPort()},
		// The id of the desktop entry and the icons (build/linux): the window manager matches
		// the window with them through this id (Wayland app_id, X11 WM_CLASS).
		Linux: application.LinuxOptions{ApplicationID: appID},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		DisableDefaultSignalHandler: closer != nil,
		Flags:                       map[string]any{"inkwellClose": closer != nil},
		ShouldQuit:                  shouldQuit,
		Windows:                     closeWindowsOptions(closer),
		OnShutdown: func() {
			if closer != nil && closer.forceExit() {
				s.stopAfterForce(log)
				return
			}
			s.stop(log)
		},
	})
	wailsApp.Store(wails)
	// A recorded project change quits, then restarts (rule N-12).
	if closer == nil {
		rt.SetQuit(wails.Quit)
	} else {
		rt.SetProjectClose(closer.beginProjectChange, closer.rejectProjectChange)
		rt.SetQuit(closer.finishProjectChange)
	}
	wails.HandleStream(bridge.StreamName, func(c *application.StreamConn) { router.Serve(c) })
	wails.HandleStream(bridge.StoreStreamName, func(c *application.StreamConn) { storeServer.Serve(c) })
	wails.HandleStream(app.PreviewStreamName, func(c *application.StreamConn) { rt.Preview.Serve(c) })
	wails.HandleStream(language.StreamName, func(c *application.StreamConn) { languageService.Serve(c) })
	wails.HandleStream(app.PresentStreamName, func(c *application.StreamConn) { presentHub.Serve(c) })

	loops.Go("project watch", func() {
		onExternal := func(rel string) {
			log.Info("project file edited outside Inkwell", "file", rel)
			storeServer.NotifyExternal(rel)
		}
		// Listed: the folder's listing changed, so the webview runs a discovery pass (FM1a FD-12).
		// Displaced: a file of hers a projection write kept aside, for the « moved » banner (§14.8).
		// The preview follows what the folder holds (AP-2), which is not the webview's news (WR-4): each new state
		// of an owned file, and a changed listing for the files Inkwell does not own.
		opts := storeServer.WatchOptions(log)
		opts.OnDisk = rt.Preview.Changed
		listed := opts.OnListed
		opts.OnListed = func() {
			listed()
			rt.Preview.Changed("")
		}
		if err := proj.WatchWith(ctx, onExternal, opts); err != nil {
			log.Error("watching project files", "err", err)
		}
	})

	loops.Go("bridge", func() {
		// Run only returns once ctx is cancelled or the network is closed; anything
		// else means the bridge died while the app is still running.
		if err := router.Run(ctx); ctx.Err() == nil && !errors.Is(err, transport.ErrClosed) {
			log.Error("bridge stopped", "err", err)
		}
	})

	main := wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Inkwell",
		Width:     1280,
		Height:    800,
		MinWidth:  720,
		MinHeight: 480,
		URL:       "/",
	})
	if windows != nil {
		windows.bind(wails, main)
	}
	mainRaiser := newRaiser(main)
	open := &opener{queue: s.queue, env: openEnv(proj.Path()), raise: mainRaiser.raise, log: log}
	if closer == nil {
		wails.HandleStream(openStreamName, func(c *application.StreamConn) { open.Serve(c) })
		main.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
			drainOnClose(s.queue, s.closing, drainTimeout, log)
		})
	} else {
		desktopCtx, stop := context.WithCancel(ctx)
		defer stop()
		bindDesktopClose(desktopCtx, wails, main, closer, open, windows.ClosePublic, log)
	}

	if configure != nil {
		configure(wails, main)
	}
	if err := wails.Run(); err != nil {
		log.Error("inkwell stopped", "err", err)
		return exitError
	}
	return exitOK
}

// openEnv is where the open requests are resolved: the open project dir, its Docs folder (every
// project opened is a folder of Docs) and the person's home.
func openEnv(dir string) launch.Env {
	home, _ := os.UserHomeDir() // "": the walk to a project then stops only at / or a mount point
	return launch.Env{Home: home, Docs: filepath.Dir(dir), Current: dir}
}

// windowHost is the desktop's windows for a presentation, which can only be
// bound to the application once it and its main window exist. The server build
// has none.
type windowHost interface {
	app.Windows
	bind(*application.App, *application.WebviewWindow)
}

// backupsKept is how many project backups are kept (one per launch).
const backupsKept = 10

// The store stream offers a retired page the superseded notice without blocking (RT1 rule C-1):
// the Wails stream must keep its TrySend.
var _ bridge.TrySender = (*application.StreamConn)(nil)

// openProject opens the project of the first argument of this launch when it is a project of the
// user's Inkwell folder (R2), else the most recent one, creating an untitled one on first launch
// (R1).
func openProject(own instance.Request) (*project.Project, error) {
	docs, err := app.OpenDocs()
	if err != nil {
		return nil, err
	}
	defer func() { _ = docs.Close() }() // the project keeps its own handle
	home, _ := os.UserHomeDir()
	env := launch.Env{Cwd: own.Cwd, Home: home, Docs: docs.Name()}
	return app.OpenProjectIn(docs, launch.Startup(launch.Resolve(own.Args, int(own.Dropped), env), docs.Name()))
}

// serverPort returns INKWELL_SERVER_PORT, or 8080 when unset or invalid.
func serverPort() int {
	if p, err := strconv.Atoi(os.Getenv("INKWELL_SERVER_PORT")); err == nil && p > 0 && p < 65536 {
		return p
	}
	return 8080
}

// shutdownLoopTimeout bounds shutdown when a loop is stuck sending to a dead webview.
const shutdownLoopTimeout = 5 * time.Second

type shutdownLoop struct {
	name string
	done <-chan struct{}
}

type shutdownLoops []shutdownLoop

// Go registers loops before shutdown starts, retaining their names for diagnostics.
func (loops *shutdownLoops) Go(name string, run func()) {
	done := make(chan struct{})
	*loops = append(*loops, shutdownLoop{name: name, done: done})
	go func() {
		defer close(done)
		run()
	}()
}

// shutdown gives loops a bounded time to finish before closing their resources.
func shutdown(cancel context.CancelFunc, loops *shutdownLoops, closeNetwork, closeProject func() error, log *slog.Logger) {
	cancel()
	timer := time.NewTimer(shutdownLoopTimeout)
	defer timer.Stop()
wait:
	for _, loop := range *loops {
		select {
		case <-loop.done:
		case <-timer.C:
			for _, pending := range *loops {
				select {
				case <-pending.done:
				default:
					log.Warn("shutdown loop did not stop", "loop", pending.name)
				}
			}
			break wait
		}
	}
	if err := closeNetwork(); err != nil {
		log.Warn("closing network", "err", err)
	}
	if err := closeProject(); err != nil {
		log.Warn("closing project", "err", err)
	}
}
