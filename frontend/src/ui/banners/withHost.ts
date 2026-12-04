import { render } from "../testkit.svelte";
import BannerHost from "./BannerHost.svelte";

/**
 * Test helper: mounts the banner host, then a banner source, and returns the one container of the
 * two: the host's strip and the source's own toast or dialog, and nothing else on the page (ED1 K
 * review 16).
 */
export function renderWithHost<P extends Record<string, unknown>>(
  // biome-ignore lint/suspicious/noExplicitAny: Svelte's component type is generic per component
  component: any,
  props: P,
): HTMLElement {
  const both = document.createElement("div");
  document.body.append(both);
  both.append(render(BannerHost, {}), render(component, props));
  return both;
}
