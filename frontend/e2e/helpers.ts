import {
  type Browser,
  type BrowserContextOptions,
  expect,
  type Page,
  test,
} from "@playwright/test";

export const editor = (p: Page) => p.locator(".cm-content");

/**
 * Resizes the viewport and returns once the page lays out for the new size. The window's `resize` event, which the
 * app's window state follows (Svelte's `innerWidth`), is dispatched in the next « update the rendering » step, before
 * that step's animation frame callbacks (HTML standard); Svelte applies the new state in a microtask after the event.
 * So: wait for the new size, then one frame (MR1: E2E4g-3 measured the previous width's layout in between).
 */
export async function resizeViewport(p: Page, size: { width: number; height: number }) {
  await p.setViewportSize(size);
  await p.waitForFunction(
    ([w, h]) => innerWidth === w && innerHeight === h,
    [size.width, size.height],
  );
  await p.evaluate(() => new Promise(requestAnimationFrame));
}

/**
 * What is wrong with the status bar's layout: two items whose texts overlap, a text past the bar's left or
 * right edge, or past the window's. Every visible text box is checked; the live region (`aria-live`) is not
 * text a person sees.
 */
export const statusOverlaps = (p: Page) =>
  p.locator("footer.bot").evaluate((bar) => {
    const edge = bar.getBoundingClientRect();
    const boxes = [...bar.children]
      .map((c) => {
        // The text's own box: an item can let its text spill over the next one or past the bar.
        let left = Number.POSITIVE_INFINITY;
        let right = Number.NEGATIVE_INFINITY;
        const walk = document.createTreeWalker(c, NodeFilter.SHOW_TEXT);
        for (let n = walk.nextNode(); n; n = walk.nextNode()) {
          if (!(n.textContent ?? "").trim() || n.parentElement?.closest("[aria-live]")) continue;
          const range = document.createRange();
          range.selectNodeContents(n);
          for (const r of range.getClientRects()) {
            if (r.width <= 0) continue;
            left = Math.min(left, r.left);
            right = Math.max(right, r.right);
          }
        }
        return { name: (c.textContent ?? "").trim(), left, right };
      })
      .filter((b) => b.right > b.left);
    const out: string[] = [];
    for (let i = 0; i < boxes.length; i++)
      for (let j = i + 1; j < boxes.length; j++) {
        const a = boxes[i];
        const b = boxes[j];
        if (a && b && a.left < b.right - 1 && b.left < a.right - 1)
          out.push(`${a.name} / ${b.name}`);
      }
    for (const b of boxes) {
      if (b.left < edge.left - 1) out.push(`${b.name}: cut off at the left of the bar`);
      if (b.right > edge.right + 1) out.push(`${b.name}: cut off at the right of the bar`);
      if (b.right > window.innerWidth + 1) out.push(`${b.name}: past the window`);
    }
    return out;
  });

/**
 * A wall-clock budget is a claim about an idle machine (decision of commit b240aeb, 2026-11-24): it
 * is judged only where the run holds the machine alone (`scripts/heavy.sh --exclusive` sets
 * INKWELL_HEAVY_SLOT=all, as the gates' e2e criteria run them), so a gate still fails on it. In a
 * shared slot (GitHub's runner, a local `mise run e2e`) the measure is reported as a `perf-unjudged`
 * annotation, and the test's functional assertions stay.
 */
export function judgeBudget(report: string, judge: () => void): void {
  if (process.env.INKWELL_HEAVY_SLOT === "all") judge();
  else test.info().annotations.push({ type: "perf-unjudged", description: report });
}

/** Runs the same page-side barrier as desktop close before a controlled WebKit departure. */
export async function prepareDeparture(page: Page): Promise<void> {
  await page.evaluate(() => {
    const prepare = (globalThis as { __inkwellPrepareDeparture?: () => Promise<void> })
      .__inkwellPrepareDeparture;
    if (!prepare) throw new Error("missing WC1 page-side barrier");
    return prepare();
  });
}

/**
 * The document text as typed, read from the editor's state through the `__inkwellDocText` hook of
 * instrumented builds (VITE_E2E_OBSERVE=1, what `mise run e2e:build` makes), not from the page:
 * CodeMirror does not render the parts of lines beyond 20 000 characters, so the rendered text of a
 * long paste is incomplete. Line breaks are dropped, as the callers compare lines joined.
 */
export const docText = (p: Page) =>
  p.evaluate(() => {
    const f = (globalThis as { __inkwellDocText?: () => string | undefined }).__inkwellDocText;
    const text = typeof f === "function" ? f() : undefined;
    if (text === undefined)
      throw new Error("docText: no __inkwellDocText (build with VITE_E2E_OBSERVE=1)");
    return text.replace(/[\u200b\u2060\n]/g, "");
  });

export async function rename(p: Page, name: string) {
  const field = p.getByLabel(/Votre nom/);
  await field.fill(name);
  await field.blur();
}

/**
 * Opens one instance in a fresh browser context, French interface. `state` is the web storage of an earlier
 * context of the same instance (`context().storageState()`): a reopened page then remembers what the webview
 * of a restarted app does, such as the person's name.
 */
export async function open(
  browser: Browser,
  url: string,
  dark = false,
  state?: BrowserContextOptions["storageState"],
): Promise<Page> {
  const page = await (
    await browser.newContext({
      locale: "fr-FR",
      viewport: { width: 1100, height: 640 },
      colorScheme: dark ? "dark" : "light",
      storageState: state,
    })
  ).newPage();
  // A page resource that fails to load (ERR_NETWORK_CHANGED, reset, ...) breaks the page: fail at once,
  // naming it, instead of letting a later wait run to its timeout. Only the page's own resources: the
  // app may abort its own fetches on purpose.
  const origin = new URL(url).origin;
  const pageResources = new Set(["document", "stylesheet", "script", "font"]);
  const broken = new Promise<never>((_, reject) => {
    page.on("requestfailed", (req) => {
      if (new URL(req.url()).origin !== origin || !pageResources.has(req.resourceType())) return;
      reject(
        new Error(
          `open ${url}: request ${req.method()} ${req.url()} failed: ${req.failure()?.errorText}`,
        ),
      );
    });
  });
  broken.catch(() => {}); // a failure after the load is not an unhandled rejection
  await Promise.race([
    (async () => {
      await page.goto(url);
      await expect(editor(page)).toBeVisible();
      // The editor is locked until Go has said the rights of this device (W58a, N-3): keys typed
      // before that are lost, so wait for what ends the lock, a writable editor or the banner
      // that says why it stays read-only.
      await expect(
        page
          .locator('.cm-content:not([aria-readonly="true"]), [data-testid="access-banner"]')
          .first(),
      ).toBeVisible();
    })(),
    broken,
  ]);
  return page;
}

/**
 * Opens "Partager" on `host` (naming them `name`, if given), asks for an invitation and returns
 * its text. An invitation works once, and the dialog keeps showing the last one after it is
 * closed: a new one is awaited, never the stale one (a third person given the second's used
 * invitation never connects). Asking is retried: the node refuses until it has an address to put
 * in the ticket (through a relay, after its reservation).
 */
export async function freshInvitation(host: Page, name?: string): Promise<string> {
  await host.getByRole("button", { name: "Partager" }).click();
  if (name) await rename(host, name);
  const field = host.getByLabel("Invitation", { exact: true });
  const stale = (await field.count()) > 0 ? await field.inputValue() : "";
  await expect(async () => {
    await host.getByRole("button", { name: "Inviter" }).click();
    await expect(field).toHaveValue(/^inkwell2:/, { timeout: 1_000 }); // a project the app creates is hybrid: a ticket v2 (spec §8.3)
    expect(await field.inputValue()).not.toBe(stale);
  }).toPass({ timeout: 60_000 });
  const text = await field.inputValue();
  await host.getByRole("button", { name: "Fermer" }).click();
  return text;
}

/**
 * « Rejoindre », and « Redémarrer et ouvrir » when the question follows (PC1b, rule J-2): an
 * invitation into another document restarts Inkwell on it once confirmed; one into the document
 * already open here (J-5) asks nothing and the dialog « Écrire à plusieurs » just closes.
 */
export async function acceptJoin(guest: Page) {
  await guest.getByRole("button", { name: "Rejoindre" }).click();
  const yes = guest
    .getByTestId("join-confirm")
    .getByRole("button", { name: "Redémarrer et ouvrir" });
  const closed = guest.locator('dialog[aria-labelledby="share-title"]:not([open])');
  await yes.or(closed).first().waitFor({ state: "attached", timeout: 60_000 });
  if (await yes.isVisible()) await yes.click();
}

/**
 * `host` invites and `guest` joins under `guestName` with the invitation text; the guest ends
 * up "Synchronisé". The dialog is closed afterwards.
 */
export async function joinAs(host: Page, guest: Page, guestName: string, hostName?: string) {
  const text = await freshInvitation(host, hostName);
  await guest.getByRole("button", { name: "Partager" }).click();
  await rename(guest, guestName);
  await guest.getByPlaceholder("Collez l'invitation ici").fill(text);
  await acceptJoin(guest);
  await expect(guest.getByRole("status").first()).toHaveText(/Synchronisé/, { timeout: 60_000 });
  await guest.keyboard.press("Escape");
}

/**
 * Alice invites, Bob joins with the invitation text; both end up "Synchronisé" and every given
 * page counts `people` people (2 for a pair; 3 when a third person has joined `alice`).
 */
export async function pair(alice: Page, bob: Page, people = 2) {
  const text = await freshInvitation(alice, "Alice");

  await bob.getByRole("button", { name: "Partager" }).click();
  await rename(bob, "Bob");
  await bob.getByPlaceholder("Collez l'invitation ici").fill(text);
  await acceptJoin(bob);

  await expect(alice.getByRole("status").first()).toHaveText(/Synchronisé/, { timeout: 60_000 });
  await expect(bob.getByRole("status").first()).toHaveText(/Synchronisé/, { timeout: 60_000 });

  // The header and the status bar come from the same list of people: they never disagree.
  for (const page of [alice, bob]) {
    const bar = page.getByRole("contentinfo", { name: "Barre d'état" });
    await expect(bar).toContainText(`${people} personnes`);
    await expect(bar).not.toContainText("Seul");
    await expect(page.getByRole("status").first()).not.toHaveText(/Seul/);
  }
}

/** Pastes `text` at the end of the document as one edit (one change, one clipboard insertion). */
export async function pasteAtEnd(p: Page, text: string) {
  await editor(p).click();
  await p.keyboard.press("ControlOrMeta+End");
  await p.keyboard.insertText(text);
}

/** Types at the end of the document. */
export async function typeAtEnd(p: Page, text: string) {
  await editor(p).click();
  await p.keyboard.press("ControlOrMeta+End");
  await p.keyboard.type(text);
}

/** Starts from an empty document: the instances keep their project between tests and runs. */
export async function clear(p: Page) {
  await editor(p).click();
  await p.keyboard.press("ControlOrMeta+a");
  await p.keyboard.press("Delete");
  await expect.poll(() => docText(p)).toBe("");
}
