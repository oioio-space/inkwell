/**
 * A test helper: runs read in an effect and keeps its last value, as a template would. Imported after
 * vi.resetModules, so it shares the Svelte runtime of the modules it watches (a runtime loaded before the reset
 * does not see their signals).
 */
export function watch<T>(read: () => T): { readonly value: T | undefined; stop(): void } {
  let value: T | undefined;
  const stop = $effect.root(() => {
    $effect(() => {
      value = read();
    });
  });
  return {
    get value() {
      return value;
    },
    stop,
  };
}
