import { expect, test } from "../fixtures";
import { editor, open } from "../helpers";
import { ALICE_URL } from "../ports";

/**
 * E2E4d: N29's sequence under load (gates/E2E4d.toml, criterion load). Typing « #tex » then Ctrl+Space as soon as the
 * language service is ready shows the completion list, 60 times, each in a fresh context; the gate loads the machine
 * with busy loops while this runs. Run only with INKWELL_STRESS=1 (playwright.config.ts ignores e2e/stress/
 * otherwise). The counts go to the `E2E4d-load` attachment; a failed run is counted, not thrown, so all 60 run.
 */
const RUNS = 60;

test("E2E4d-load: Ctrl+Space right after typing shows the completion list, 60 times under load", async ({
  browser,
}, info) => {
  // Below heavy.sh's 900 s cap, so Playwright's own timeout reports first.
  test.setTimeout(RUNS * 12_000);
  let failures = 0;
  for (let i = 0; i < RUNS; i++) {
    const page = await open(browser, ALICE_URL);
    try {
      await editor(page).fill("#tex");
      await expect
        .poll(
          () =>
            page.evaluate(() =>
              (
                globalThis as typeof globalThis & { __inkwellLanguageReady?: () => boolean }
              ).__inkwellLanguageReady?.(),
            ),
          { timeout: 30_000 },
        )
        .toBe(true);
      await page.keyboard.press("ControlOrMeta+Space");
      const shown = await expect(page.locator(".cm-tooltip-autocomplete"))
        .toContainText("text", { timeout: 5_000 })
        .then(
          () => true,
          () => false,
        );
      if (!shown) failures++;
      await page.keyboard.press("Escape");
      await editor(page).fill("");
    } finally {
      await page.context().close();
    }
  }
  await info.attach("E2E4d-load", {
    body: JSON.stringify({ runs: RUNS, failures }),
    contentType: "application/json",
  });
  expect(failures).toBe(0);
});
