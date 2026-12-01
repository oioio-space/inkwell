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
if (!isPublic) preloadStartup();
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
