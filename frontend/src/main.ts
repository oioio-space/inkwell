import { Events } from "@wailsio/runtime";
import { mount } from "svelte";
import { preloadStartup } from "./extensions/loader";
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
  const { installNativeEarly } = await import("./perf/nativeEarly");
  installNativeEarly(true);
}
// Automerge initialises its wasm with a top-level await. WebKitGTK 2.52 (Ubuntu 24.04, the R1 target) runs a
// module whose async dependency is still pending as soon as a second import() reaches it (WebKit bug 242740,
// fixed in 2.54): preloadStartup() and the root import both reach `people`, which extends a class of that
// chunk, so it ran with the class still undefined and the window stayed empty (WK1). Settle the wasm first:
// once it is done no import() of the application graph meets a pending module. The public window never loads
// Automerge.
if (!isPublic) {
  await import("@automerge/automerge");
  preloadStartup();
}
// One loader per root, never `cond ? import(a) : import(b)`: Vite wraps each import() in a preload
// call whose dependency list (the chunk's CSS) is filled in after the minifier ran, and the
// minifier folds the two identical-looking calls of a conditional into one, which then carries
// App's list for both branches (the public window got App's CSS and not its own, 2026-11-24).
const roots = {
  public: () => import("./present/PublicWindow.svelte"),
  app: () => import("./App.svelte"),
};
// The active catalog loads beside the root (rule I-6), in parallel.
const [{ default: Root }] = await Promise.all([roots[isPublic ? "public" : "app"](), ready]);
mount(Root, { target });
