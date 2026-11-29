/**
 * What a toast says: a text, or a function that writes it, read at each render so a toast already up follows a
 * change of language (I18N1-b rule L-7: it keeps its key and arguments, not its text).
 */
type NoticeText = string | (() => string);

/** A short message at the bottom of the window (an AdwToast) that goes away by itself. */
class Notice {
  #source = $state<NoticeText>("");
  /** "alert" interrupts a screen reader: for what failed. */
  role = $state<"alert" | "status">("status");
  #timer: ReturnType<typeof setTimeout> | undefined;
  #queue: { text: NoticeText; role: "alert" | "status"; ms: number }[] = [];

  /** The text shown, "" when none. */
  get text(): string {
    const s = this.#source;
    return typeof s === "function" ? s() : s;
  }

  show(text: string, role: "alert" | "status" = "status", ms = 7000): void {
    this.#put(text, role, ms);
  }

  /** Shows the text render writes, again at each render: it follows a change of language. */
  showLive(render: () => string, role: "alert" | "status" = "status", ms = 7000): void {
    this.#put(render, role, ms);
  }

  #put(text: NoticeText, role: "alert" | "status", ms: number): void {
    clearTimeout(this.#timer);
    this.#source = text;
    this.role = role;
    this.#timer = setTimeout(() => this.hide(), ms);
  }

  /** Shows text once the toasts already up or queued have gone (AdwToastOverlay: one at a time). */
  queue(text: string, role: "alert" | "status" = "status", ms = 7000): void {
    this.#later(text, role, ms);
  }

  /** queue, for the text render writes (showLive). */
  queueLive(render: () => string, role: "alert" | "status" = "status", ms = 7000): void {
    this.#later(render, role, ms);
  }

  #later(text: NoticeText, role: "alert" | "status", ms: number): void {
    if (this.#source) this.#queue.push({ text, role, ms });
    else this.#put(text, role, ms);
  }

  hide(): void {
    clearTimeout(this.#timer);
    this.#source = "";
    const next = this.#queue.shift();
    if (next) this.#put(next.text, next.role, next.ms);
  }
}

export const notice = new Notice();
