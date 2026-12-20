/**
 * A test helper: runs read in an effect and keeps its last value, as a template would. Imported after
 * vi.resetModules, so it shares the Svelte runtime of the modules it watches (a runtime loaded before the reset
 * does not see their signals).
 */
export function watch<T>(read: () => T): {
  readonly value: T | undefined;
  /** How many times `read` ran: a test tells whether a change reached what depends on it. */
  readonly runs: number;
  stop(): void;
} {
  let value: T | undefined;
  let runs = 0;
  const stop = $effect.root(() => {
    $effect(() => {
      value = read();
      runs++;
    });
  });
  return {
    get value() {
      return value;
    },
    get runs() {
      return runs;
    },
    stop,
  };
}
