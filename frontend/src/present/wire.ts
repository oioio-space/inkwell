import type { PresentMessage } from "@inkwell/protocol";

/**
 * What a presenter says to the others, as ephemeral messages of the project document (never
 * saved: they ride the same channel as the cursors). The messages are the protocol's `PresentMessage`
 * (§9.5), read from the network by its `readPresent`; this module keeps the key and the view types.
 */

/** The key of the ephemeral message that carries a presentation message. */
export const MARKER = "__present";

export type ScreenMode = "show" | "black" | "white";

/** What the pilot shows: the whole of it, repeated now and then so that anyone arriving catches up. */
export interface ViewState {
  slide: number;
  step: number;
  screen: ScreenMode;
}

/** A presentation message (the gate of FM1b-4j2 names this alias; the callers read it from here). */
export type WireMessage = PresentMessage;
