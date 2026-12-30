# WC1i — the first preview page no longer waits for a scan of the GStreamer plugins

Tier: **standard**. Gate: `gates/WC1i.toml`. Caps and freeze set: `gates/WC1i/FREEZE.md`.
Status: step 1 (specification, draft gate, red tests). No product code is written by this step.
Need: `main`'s run 52800355927 (tip 61b10985), job `desktop-walk`, `TestWC1NativeClose/SIGTERM`: the app did not exit.

## Cause

The preview shows each page as an SVG image. WebKitGTK 2.52 gives an SVG image a private page and document. To choose
the kind of document, it asks GStreamer which media types it can play. That question initialises GStreamer on the
page's main thread, and GStreamer scans every installed plugin if it finds no registry. The page answers nothing
during the scan. A close at that moment waits for the page, W-4's five seconds expire, and the app keeps its window
and shows its notice, as the plan of WC1 asks.

The call path, read in the sources of WebKitGTK 2.52.6 and GStreamer 1.24.2:

1. `SVGImage.cpp`, `SVGImage::dataChanged`: a private `Page`, then `DocumentWriter` with the type `image/svg+xml`
2. `DOMImplementation.cpp:185`, `createDocument` → `MIMETypeRegistry::isSupportedMediaMIMEType("image/svg+xml")`,
   which comes before the branch that makes an SVG document
3. `MIMETypeRegistry.cpp`, `supportedMediaMIMETypes` → `MediaPlayer::getSupportedTypes`, for every media engine
4. `GStreamerRegistryScanner::getSupportedDecodingTypes` → `singleton()` → `ensureGStreamerInitialized()`
5. `GStreamerCommon.cpp`: `gst_init_check` inside a `std::call_once`
6. `gstregistry.c`: `ensure_current_registry` → `scan_and_update_registry`, which waits for `gst-plugin-scanner`

**The path predicts, and the measurement agrees.** Steps 2 to 6 need no SVG: a frame of type `text/xml` must scan too,
and `text/plain`, which `createDocument` answers earlier, must not. WebKitGTK 2.54 answers step 2 without GStreamer
unless the type starts with `video/`, `audio/` or `application/`; there only `application/xml` must scan. A bare
WebKitGTK view, without inkwell, one empty cache per page (2026-12-30; 2.52.6 three times, 2.54.5 once):

| Page | 2.52.6, pinned image | 2.54.5, development host |
|---|---|---|
| no image; `text/plain` frame; PNG `<img>` | no GStreamer, no scan | no GStreamer, no scan |
| **SVG `<img>`** | **scan** | no GStreamer, no scan |
| `text/xml` frame | scan | no GStreamer, no scan |
| `application/xml` frame | scan | scan |

An inline `<svg>` does not scan on 2.52.6 either (review, 3 of 3). The stack of a blocked page shows GStreamer on the
main thread; its WebKit frames were not symbolised, so steps 1 to 4 rest on the source and on this table.

**Upstream corrected it as a side effect** of WebKit bug 305859 (commit 59efb640749a, 2026-04-30, about `video/mp2t`):
the early answer of step 2. It is in 2.54.0 and not in 2.46.0, 2.48.0, 2.50.0, 2.52.0 or 2.52.6.

**Who meets it.** A person whose WebKitGTK is older than 2.54 and whose `~/.cache/gstreamer-1.0` holds no registry yet:
the first launch on a new account, or after the cache was cleared. In the pinned image the scan writes the registry
there and it stays (3 of 3 runs), so the next launch only checks it. That is measured on this image alone: WebKit bug
268759 reports a sandbox (2.42.4) that could reach neither the registry nor the scanner. GStreamer scans again the
plugins that a system update changed. Every case of the walk starts with an empty cache, so every case is exposed.

## Evidence

The failed attempt (artefact of run 52800355927, seconds from the start of the subtest):

| At | Event |
|---|---|
| +2.953 | the typed key is accepted; SIGTERM follows |
| +2.963 | the window shows the saving banner |
| +7.959 | `close-failed`: `expire`, `timeout`, 5000 ms, `prepared`, `cuts 1`, `sent 1`, `saved 0`; the notice shows |
| to 240 | nothing: the walk waits for an exit that needs a person |

Reproduction, in the pinned CI image at 4 vCPU:

| Condition | Passed | Failed |
|---|---|---|
| one session, quiet machine | 10 | 0 |
| six sessions at once, plugins present | 28 | 5 |
| six sessions at once, no plugin to scan | 33 | 0 |
| scanner slowed by 6 s, no registry (« det3 ») | 0 | 3 |
| the same slow scanner, registry already filled | 3 | 0 |

- Closes measured before the comparison: 58 passed and 1 failed in five sessions at once, and
  5 passed at half a CPU. Two series, « det1 » and « det2 », are void: the sandbox could not run their scanner.
- The five loaded failures and the three of det3 carry the record above.
- In the three failures whose page was timed, the main thread stops between `img.src` and its `load` event: 4.0, 4.8
  and 4.8 s.
- Stack samples (eu-stack) show the web process's main thread in GStreamer with a `gst-plugin-scan` child.
- GStreamer's own log dates it: with the slow scanner, `gst_init` takes 6.3 s in the web process (pid 2).

**Limit.** The artefact of the failed run has no timing of the page. That this cause made that run fail is an inference
from the identical record, not an observation.

## Candidates measured

Each arm: det3's slow scanner, empty registry, pinned image, `GST_DEBUG=GST_INIT:4` (2026-12-30).

| Arm | Scan started | SIGTERM |
|---|---|---|
| WebKit setting `enable-media` false | yes, 6.3 s | 1 of 1 failed |
| that and `webaudio`, `mediasource`, `media-stream`, `media-capabilities` false | yes, 6.3 s | 1 of 1 failed |
| the last four without `enable-media` | yes, 6.3 s | passed: the signal came after the scan |
| `GST_PLUGIN_SYSTEM_PATH_1_0` empty | registry pass, no scanner | 3 of 3 passed |
| **`GST_REGISTRY_DISABLE=yes`** | **no: « registry update disabled by environment »** | **3 of 3 passed** |

**Settings are out**, by the measured arms: GStreamer still scanned with each. The source agrees: steps 2 to 6 look at
no setting, and `SVGImage::dataChanged` already turns media off for its private page. Wails also creates its
`WebKitSettings` itself (`linux_cgo.go`, `windowNewWebview`) and exposes only the GPU policy.

**`GST_REGISTRY_DISABLE=yes` beats the empty path.** It skips `ensure_current_registry` whole. The empty path still
runs the pass, which drops the plugins it did not see and rewrites the registry: read in `scan_and_update_registry`,
it would empty the file that every other GStreamer program of the person shares.

**The variable is undocumented.** GStreamer's page « Running and debugging » lists `GST_REGISTRY`,
`GST_REGISTRY_FORK`, `GST_REGISTRY_UPDATE` and `GST_REGISTRY_MODE`, not this one. It comes from GNOME bug 773089 and is
read in `gst.c:581` (1.24.2 and 1.28.0); only the exact value `yes` counts. A later GStreamer could drop it unannounced:
`NoPluginScan` is the guard, since it requires « registry update disabled by environment » on every engine.

**The variable need not leak.** The C library's `setenv` changes the environment WebKitGTK hands to its processes. Go
copied its own environment at start-up and never sees the change, so `os.Environ()` and every `exec.Command` stay
clean. Measured on the prototype: the web process gets it, a program started as Wails starts `xdg-open` does not.

## Decision

`cmd/inkwell` gets `skipPluginScan() error`, called in `runWindow` before `application.New`. In the GTK build it calls
the C library's `setenv("GST_REGISTRY_DISABLE", "yes", 1)` through purego, as `close_view_gtk.go` already resolves GTK.
Other builds get a stub. A failure is logged and the app goes on: the preview then works as today.

inkwell plays no sound and no video, so its window needs no GStreamer plugin.

**Alternatives set aside:** `os.Setenv` with an opener that removes the variable (two places to keep in step, and
Wails' `xdg-open` call is not ours); filling the registry before the window opens (moves the wait
to the start); requiring WebKitGTK 2.54 (the CI image, on Ubuntu 24.04, has 2.52.6); showing the preview without SVG
images (a rewrite of the preview, for a defect the engine has since lost).

## Rules

| Id | Rule | Proof |
|---|---|---|
| WC1I-1 | On an empty cache, the first preview page starts no plugin scan | `NoPluginScan` |
| WC1I-2 | A scanner that never answers holds no close, and no text is lost | `HungScannerSIGTERM` |
| WC1I-3 | The setting is in the C environment only | `TestOpenedProgramsKeepTheirPlugins`, `structure` |
| WC1I-4 | One function sets it, in the GTK build, before Wails starts GTK | `structure` |
| WC1I-5 | Quit, SIGTERM and GNOME logout keep their tests, deadline and budget | `modes`, `contracts` |

The first two proofs are cases of `TestWC1NativeFirstPreview`.

**`NoPluginScan`.** The witness of the first page is the `load` event of the preview's own image, sent by the test page
(`nativeCloseProbe.ts`, event `preview-shown`), never a line that an engine may not log. The case then requires no scan
line, no second process and no registry written; and, if GStreamer did start, « registry update disabled by
environment ». « No GStreamer at all » cannot be the rule: 2.52 always starts it for an SVG image, in about 1 ms with
the fix. Silence proves nothing if the log is not read, so the page then asks `canPlayType` (command `media`), which
starts GStreamer on every WebKitGTK: its lines must appear, with the same three requirements. This check has served:
GStreamer 1.28 writes the thread as a decimal number where 1.24 writes an address, and the test's first pattern read
nothing on the host while every « no line » assertion passed.

**`HungScannerSIGTERM`.** The signal is sent at the first of « GStreamer starts » and « the preview's image loaded », so
the case waits for nothing an engine does not do. On 2.54 it passes without the fix, as that engine has no such scan;
`NoPluginScan` is red there without the fix, by its media question. WebKitGTK's sandbox binds the file named by
`GST_PLUGIN_SCANNER`, so the test builds a small static program that reads and never answers: no root, no mount, no
delay to tune.

**The verdict script** (step 2). `scripts/wc1_native_check.py` must require both cases, or a walk that lost them stays
green. `scripts/wc1_native_check_test.py` must cover them in both its loops, « never ran » and « failed », and name them
itself. Criterion `verdict` checks all three.

The native cases run in the pinned image in the gate, and in CI's `desktop-walk` at every push.

## Unchanged

- W-4's `closeDeadline` (5 s), the walk's `walkBudget` (240 s) and every existing case.
- `docs/protocol/tla/WindowClose.tla`: it already allows an expiry with a page that does not answer, and promises the
  success of a quit only in a healthy environment. The fix restores that environment; it changes no transition.
- The product's frontend: `nativeCloseProbe.ts` runs only in an instrumented test build, on a test page.
- The walk's own defect goes to **WC1h3**: `cleanExit` waits out 240 s when `close-failed` and its notice are already a
  terminal state of the model. It must stop there and name the cause.

## Programs the app starts

Every program that Go code starts gets Go's environment, or an explicit one, so none inherits the setting. The Go
runtime copies the environment at start (`runtime/runtime1.go`, `goenvs_unix`; `syscall/env_unix.go:26`), so
`os.Environ()`, a nil `cmd.Env` and `syscall.Exec` never see a later C `setenv`:

| Program | Where | Environment |
|---|---|---|
| `xdg-open`, for a link | `external.ts` → `Browser.OpenURL` → Wails `internal/browser/browser_other.go` | Go's |
| typst, tinymist | `internal/sidecar/run.go:212` | the list of the launch alone |
| the sandbox launcher | `internal/sidecar/launcher_linux.go:232`, `:566` | `os.Environ()` |
| the scope holder | `internal/sidecar/scope_linux.go:404` | empty |
| inkwell, restarted on a project change | `cmd/inkwell/restart_linux.go:38` | `os.Environ()`, set again at start |

Wails can also open a file or a file manager (`BrowserManager.OpenFile`, `EnvironmentManager.OpenFileManager`); inkwell
calls neither.

**What does inherit it** is what C code starts from the app: WebKitGTK's `bwrap`, web process, network process and
`xdg-dbus-proxy`, `gst-plugin-scanner` if the web process ever starts one, and any program GTK or GIO would launch. The
first ones are the target. For the last, Wails' Linux files hold no `g_app_info_launch`, `gtk_show_uri` or `g_spawn`: no
leak is known today. This is the limit of WC1I-3: a later GTK or Wails call that launches a program from C would hand it
the variable, and `TestOpenedProgramsKeepTheirPlugins` covers the Go paths only.

## Open point for the integrator

**A second SIGTERM after a failed attempt is ignored** → block **WC1j** of `PROGRESS.md`: `requestAllLocked` returns
while the attempt carries a failure (`cmd/inkwell/window_close.go:286`), and W-6's notice waits for a person. With
nobody at the screen, only SIGKILL ends the app. The integrator's decision (2026-12-30): a product block of its own,
where a SIGTERM received after a failed attempt starts a fresh one, like « Réessayer », and never drops unsaved text
silently. It does not block R1. The owner confirms it, because text typed after the last save could be lost.

## Set aside

- A longer deadline, a retry, or waiting for the preview before SIGTERM: each turns the walk green and leaves the
  blocked page to the person.
- A registry filled by the walk alone: it hides the defect from the only test that saw it.

## Not confirmed

- How long the scan took on the CI runner.
- Other blocks of the page at the first preview: without plugins, gaps of up to 4.0 s remain under six sessions at
  once, with no failure in 33 closes.
- A real desktop session: the host's walk runs under a headless Mutter, as the image's does.
- Which other releases show the defect: 2.52.6 is measured, the older ones only read (« Cause »).

## Sources

- WebKitGTK 2.52.6, under `Source/WebCore/`: `svg/graphics/SVGImage.cpp`, `loader/DocumentWriter.cpp`,
  `dom/DOMImplementation.cpp`, `platform/MIMETypeRegistry.cpp`, `platform/graphics/MediaPlayer.cpp`,
  `platform/graphics/gstreamer/{MediaPlayerPrivateGStreamer,GStreamerRegistryScanner,GStreamerCommon}.cpp`; and
  `Source/WebKit/UIProcess/Launcher/glib/BubblewrapLauncher.cpp:443`
  (<https://github.com/WebKit/WebKit/tree/webkitgtk-2.52.6>). The same `MIMETypeRegistry.cpp` in 2.54.0 and 2.54.5.
- The upstream change: <https://github.com/WebKit/WebKit/commit/59efb640749a3024a2c6caeb1fb985d852c6f730>; its bug,
  305859, is not public.
- GStreamer 1.24.2 and 1.28.0: `subprojects/gstreamer/gst/{gst,gstregistry}.c`
  (<https://github.com/GStreamer/gstreamer/tree/1.24.2>). 1.20.0 and 1.22.0 read `GST_REGISTRY_DISABLE` too. Its origin:
  <https://bugzilla.gnome.org/show_bug.cgi?id=773089>. The documented variables:
  <https://gstreamer.freedesktop.org/documentation/gstreamer/running.html>.
- WebKit bugs near this one:
  - <https://bugs.webkit.org/show_bug.cgi?id=209332>: « Lazy initialization support », resolved fixed; one comment tells
    of the registry rebuilt for each view.
  - <https://bugs.webkit.org/show_bug.cgi?id=140131>: about seccomp, closed as « won't fix ».
  - <https://bugs.webkit.org/show_bug.cgi?id=309062>: WPE on Android.
  - <https://bugs.webkit.org/show_bug.cgi?id=268759>: on 2.42.4 the sandbox reached neither registry nor scanner.
- Wails v3.1.0: `pkg/application/linux_cgo.go`, `internal/browser/browser_other.go`.
- The plans of WC1 (`docs/plans/2026-11-21-wc1-window-close.md`, W-4 and W-6) and WC1h
  (`docs/plans/2026-12-21-wc1h-retry-after-resume.md`, § 4).
