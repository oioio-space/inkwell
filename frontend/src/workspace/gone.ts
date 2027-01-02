/**
 * GF-4, the one meaning of « gone »: a file is gone when two looks in a row, a second apart, did not find it. An editor
 * that saves takes its file away for an instant, which one look may meet. The view and the outbox both ask here.
 */

/** From one look at a file to the next. */
export const LOOK_MS = 1000;
/** Two looks this far apart are two: a timer may be a little early, and an answer a little late. */
const APART_MS = LOOK_MS * 0.9;

export class GoneLooks {
  /** When the first look of those in a row that did not find it was, by path. */
  readonly #missed = new Map<string, number>();

  constructor(private readonly now: () => number = () => performance.now()) {}

  /** One look at `path`, which found it or not; whether it is gone. « No answer » is no look: nothing is asked here. */
  look(path: string, found: boolean): boolean {
    if (found) {
      this.#missed.delete(path);
      return false;
    }
    const first = this.#missed.get(path) ?? this.now();
    this.#missed.set(path, first);
    return this.now() - first >= APART_MS;
  }
}
