import { expect, test } from "../fixtures";
import { open } from "../helpers";
import { ALICE_URL } from "../ports";

// E2E4f2 (docs/plans/2026-12-16-e2e4f2-main-webkit.md): the status bar's fit never changes the layout inside its
// ResizeObserver's delivery, which makes the browser fire « ResizeObserver loop completed with undelivered
// notifications » on the window. Chromium fires it too as an ErrorEvent; Playwright reports it as a page error only
// under WebKit, so the test listens on the window itself.

test("E2E4f2-1 an item of the status bar growing or shrinking, so that the fit hides or shows another, raises no ResizeObserver loop error", async ({
  browser,
}) => {
  const page = await open(browser, ALICE_URL);
  await page.evaluate(() => {
    const w = window as unknown as { __roLoop: string[] };
    w.__roLoop = [];
    window.addEventListener("error", (e) => {
      if (String(e.message).includes("ResizeObserver loop")) w.__roLoop.push(e.message);
    });
  });
  const loops = () => page.evaluate(() => (window as unknown as { __roLoop: string[] }).__roLoop);
  const bar = page.locator("footer.bot");
  // The items drawn in the bar, by id: the fit hides a built-in in its slot and moves an extension's to ⋯ (which
  // then shows), so a hide or a reshow changes this list whichever item the fit drops.
  const drawn = () =>
    bar.evaluate((b) =>
      [...b.querySelectorAll<HTMLElement>(":scope > [data-status-item]")]
        .filter((slot) => [...slot.children].some((x) => x.getBoundingClientRect().width > 0))
        .map((slot) => slot.dataset.statusItem)
        .join(" "),
    );
  const overflow = () => bar.evaluate((b) => b.scrollWidth - b.clientWidth);
  await page.setViewportSize({ width: 900, height: 640 });
  await expect.poll(overflow).toBeLessThanOrEqual(1);
  await expect(page.getByTestId("problems")).toBeVisible();
  // The fit has settled: the same drawn items across a frame (a pending reshow lands one frame later).
  const settled = async () => {
    const first = await drawn();
    await page.evaluate(() => new Promise(requestAnimationFrame));
    return first === (await drawn());
  };
  await expect.poll(settled).toBe(true);
  const before = await drawn();
  // An item's content changes width as the app runs (its text is replaced in place, which no MutationObserver
  // of the bar sees): only that item's box is delivered to the observer, the deepest depth, and the fit it
  // triggers hides or shows a sibling's box at that same depth. Here the problems counter, which the fit never
  // hides (its group has no drop rank), grows by more than the bar's free room, then shrinks back. Going back to
  // `before` rests on the bar at 900 px keeping at least RESHOW_MARGIN (8 px) of free room, as it does with
  // the files side open or closed: a bar that filled it would keep its last item hidden and fail here, not pass.
  for (let i = 0; i < 4; i++) {
    await bar.evaluate((b) => {
      const item = b.querySelector<HTMLElement>('[data-status-item="typst.problems"] > button');
      const room = b.querySelector<HTMLElement>(":scope > .sp")?.getBoundingClientRect().width ?? 0;
      if (!item) throw new Error("no problems counter in the status bar");
      item.dataset.e2e4f2 = "grown";
      // Its content box grows, as a longer text makes it grow: padding would not, and the observer, which watches
      // content boxes, would not be told.
      item.style.minWidth = `${Math.ceil(item.getBoundingClientRect().width + room) + 40}px`;
    });
    // The fit dropped an item and the bar holds again.
    await expect.poll(drawn).not.toBe(before);
    await expect.poll(overflow).toBeLessThanOrEqual(1);
    await bar.evaluate((b) => {
      const item = b.querySelector<HTMLElement>('[data-e2e4f2="grown"]');
      if (item) {
        item.style.minWidth = "";
        delete item.dataset.e2e4f2;
      }
    });
    await expect.poll(drawn).toBe(before);
  }
  expect(await loops()).toEqual([]);
});
