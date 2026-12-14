import { type BrowserContext, test as base } from "@playwright/test";

export { expect } from "@playwright/test";

/**
 * `test` with one guarantee: every browser context a test opens is closed when the test ends.
 *
 * A context made with `browser.newContext()` is not closed by Playwright until the browser
 * itself goes away, so its page would live on through the next tests. An Inkwell page that
 * lives on keeps talking to its instance: it reconnects to the store stream (which serves one
 * page at a time) and takes it from the page under test, writes its own text to main.typ, and
 * keeps the CPU busy retrying. Specs share the instances, so each must leave nothing behind.
 *
 * One exception, for worker-scoped fixtures only: a context passed to `keepForWorker` lives on past
 * the test that opened it, and the worker fixture that kept it closes it in its own teardown.
 */
const keptForWorker = new WeakSet<BrowserContext>();

/** Keeps `context` open past the current test: for a worker-scoped fixture, which closes it itself. */
export function keepForWorker(context: BrowserContext): void {
  keptForWorker.add(context);
}

// biome-ignore lint/suspicious/noConfusingVoidType: Playwright types a value-less auto fixture as void
export const test = base.extend<{ closeContexts: void }>({
  closeContexts: [
    async ({ browser }, use) => {
      const opened: Awaited<ReturnType<typeof browser.newContext>>[] = [];
      const newContext = browser.newContext.bind(browser);
      browser.newContext = async (options) => {
        const context = await newContext(options);
        opened.push(context);
        return context;
      };
      try {
        await use();
      } finally {
        browser.newContext = newContext;
        await Promise.all(
          opened.filter((c) => !keptForWorker.has(c)).map((c) => c.close().catch(() => {})),
        );
      }
    },
    { auto: true },
  ],
});
