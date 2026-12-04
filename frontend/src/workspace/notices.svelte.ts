import type { Notice } from "../store/externalSync";

/**
 * What each file was told about outside Inkwell, kept by path like its failed write and its size
 * (K3a): the file shown shows its own, a question for a hidden file is listed until it is answered
 * (never dropped, I-1), and a file's notice comes back with the file.
 */
export class NoticeBoard {
  #by = $state.raw<ReadonlyMap<string, Notice>>(new Map());

  /** Sets (or, with null, clears) the notice of `path`. */
  set(path: string, notice: Notice | null): void {
    const next = new Map(this.#by);
    if (notice) next.set(path, notice);
    else next.delete(path);
    this.#by = next;
  }

  /**
   * `path` is left: the report of a merge done there goes with it (it says what just happened, a
   * toast of the moment), so it never shows again when the file opens later (UX-5-2). A question
   * or a problem stays until it is answered (K3a).
   */
  leave(path: string): void {
    if (this.#by.get(path)?.kind === "merged") this.set(path, null);
  }

  /** The notice of `path`, null if none. */
  of(path: string): Notice | null {
    return this.#by.get(path) ?? null;
  }

  /** The questions waiting for a file other than `shown`, oldest first (L-8). */
  questionsBesides(shown: string): { path: string; notice: Notice }[] {
    return [...this.#by]
      .filter(([path, n]) => path !== shown && n.kind === "ask")
      .map(([path, notice]) => ({ path, notice }));
  }

  /** Forgets every notice: another project's files are other files. */
  clear(): void {
    this.#by = new Map();
  }
}
