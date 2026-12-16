/**
 * How long a toast lives, as AdwToast keeps it (libadwaita `adw-toast-widget.c`): an inhibit count; the first hold
 * (hover, focus inside) removes the timeout, and the release back to zero starts the whole timeout again.
 */

/** Runs `run` after `ms`, returns its cancel (the page's timer by default; tests give a clock). */
export type Later = (run: () => void, ms: number) => () => void;

export const pageLater: Later = (run, ms) => {
  const id = setTimeout(run, ms);
  return () => clearTimeout(id);
};

/** The spec's durations (design spec « Toasts »): 5 s, or 10 s for a toast with an action. */
export const toastMs = (action: boolean): number => (action ? 10_000 : 5_000);

/** The life of one toast. */
export interface ToastLife {
  /** Something keeps the toast up (the pointer, the focus): the timer stops. */
  hold(): void;
  /** One hold ends; the last one starts the whole `ms` again. A release with nothing held does nothing. */
  release(): void;
  /** The toast is gone: nothing expires, and a later hold or release does nothing. */
  end(): void;
}

/** A life of `ms` that calls `onExpire` once, unless held or ended first. */
export function toastLife(ms: number, onExpire: () => void, later: Later = pageLater): ToastLife {
  let held = 0;
  let over = false;
  let cancel: (() => void) | undefined;
  const start = () => {
    cancel = later(() => {
      cancel = undefined;
      over = true;
      onExpire();
    }, ms);
  };
  start();
  return {
    hold() {
      if (over) return;
      held++;
      cancel?.();
      cancel = undefined;
    },
    release() {
      if (over || held === 0) return;
      if (--held === 0) start();
    },
    end() {
      over = true;
      cancel?.();
      cancel = undefined;
    },
  };
}
