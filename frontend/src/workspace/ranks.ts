/** FO-3 (docs/protocol/spec.md §4.10.3): the bounds of a search for a file's rank. */

/** The most ranks a text tries: one more than the text nodes of ED-13. */
export const TEXT_RANKS = 257;
/** The time the searches of one pass, or of one opening, have together. */
const SEARCH_MS = 10_000;

/** The time a search has, on the injected clock, from its first reading. */
export class SearchClock {
  #start: number | undefined;
  constructor(readonly now: () => number) {}
  /** Read before each rank above 1. */
  out(): boolean {
    const t = this.now();
    this.#start ??= t;
    return t - this.#start >= SEARCH_MS;
  }
}

/** FO-1: the salt of a genesis at `rank`; none at rank 1. */
export const saltOf = (rank: number) => (rank === 1 ? undefined : String(rank));

/** The page gets the hand back between two ranks. */
export const breathe = () => new Promise<void>((r) => setTimeout(r));
