import { Events } from "@wailsio/runtime";
import { mount } from "svelte";
import { oneAtATime, preloadStartup } from "./extensions/loader";
import { type Answer, ready, switchLanguage } from "./i18n";
import { installReactiveLanguage } from "./i18n/reactive.svelte";
import "./theme/fonts.css";
import "./theme/tokens.css";
import "./theme/adwaita.css";

// The language changes live (I18N1-b rule L-7): every template text follows it, and so does every window, told by Go.
installReactiveLanguage();
Events.On("i18n:language", (e: { data: Answer }) => void switchLanguage(e.data));

const target = document.getElementById("app");
if (!target) throw new Error("missing #app mount point");

// `?view=public` is the audience window of a presentation: the slide alone, with no project, no
// editor and no stream but the one that joins it to the presenter's window.
const isPublic = new URLSearchParams(location.search).get("view") === "public";
if (import.meta.env.VITE_PERF_NATIVE === "1" && !isPublic) {
  const { installNativeEarly } = await oneAtATime(() => import("./perf/nativeEarly"));
  installNativeEarly(true);
}
// WebKitGTK 2.52 (Ubuntu 24.04, the R1 target) runs a module before a dependency that is still evaluating when two
// import() graphs evaluate at once (WebKit bug 242740, fixed in 2.54). Automerge's top-level await makes the graphs
// asynchronous, and the window stayed empty: first a class extended before it existed (WK1), then PERSON_COLORS read
// before `workspace.svelte` was initialised (WK1b). So every import() of the application graph goes through one chain,
// one at a time (`oneAtATime`, extensions/loader.ts): Automerge's wasm first, then the root, then the startup
// preloads. The public window never loads Automerge.
if (!isPublic) await oneAtATime(() => import("@automerge/automerge"));
// One loader per root, never `cond ? import(a) : import(b)`: Vite wraps each import() in a preload
// call whose dependency list (the chunk's CSS) is filled in after the minifier ran, and the
// minifier folds the two identical-looking calls of a conditional into one, which then carries
// App's list for both branches (the public window got App's CSS and not its own, 2026-11-24).
const roots = {
  public: () => oneAtATime(() => import("./present/PublicWindow.svelte")),
  app: () => oneAtATime(() => import("./App.svelte")),
};
// The active catalog loads beside the root (rule I-6), in parallel: a catalog is a leaf module (no import).
const [{ default: Root }] = await Promise.all([roots[isPublic ? "public" : "app"](), ready]);
// The startup preloads queue behind the root, whose graph has now evaluated.
if (!isPublic) preloadStartup();
mount(Root, { target });
