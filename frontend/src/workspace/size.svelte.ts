import type { DocHandle } from "@automerge/automerge-repo";
import { textOf } from "../store/genesis";
import { type SizeTier, sizeTier } from "../store/limits";

/**
 * How big the document shown is (ADR 0028 D1), measured at most twice a second: it follows the
 * current file's handle (K3b), so « large » describes the file shown, never the root behind it.
 */
export class SizeWatch {
  tier = $state<SizeTier>("fluid");
  #handle: DocHandle<unknown> | undefined;
  #off: (() => void) | undefined;

  /** Follows `handle` (none: fluid); following the same handle again changes nothing. */
  follow(handle: DocHandle<unknown> | undefined): void {
    if (handle === this.#handle && this.#off) return;
    this.#off?.();
    this.#handle = handle;
    if (!handle) {
      this.#off = () => {};
      this.tier = "fluid";
      return;
    }
    let timer: ReturnType<typeof setTimeout> | undefined;
    const measure = () => {
      timer = undefined;
      this.tier = sizeTier(textOf(handle.doc())?.length ?? 0);
    };
    const onChange = () => {
      timer ??= setTimeout(measure, 500);
    };
    measure();
    handle.on("change", onChange);
    this.#off = () => {
      clearTimeout(timer);
      handle.off("change", onChange);
    };
  }

  stop(): void {
    this.#off?.();
    this.#off = undefined;
    this.#handle = undefined;
  }
}
