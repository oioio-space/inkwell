import { type MessageKey, megabytesOf, t } from "../i18n";

/**
 * K8, the one read-only reason of a file (plan ED1 §9): the first that holds, in this order. The
 * rights and the sealed list lock every file, main.typ too ({@link locks}); the others are the
 * file's own (ED-11, ED-13, ADR 0028, ED1 round 4 B2).
 */
export const REASONS = [
  "rightsUnknown",
  "removed",
  "notNamed",
  "suspended",
  "reader",
  "sealed",
  "malformed",
  "gone",
  "replaced",
  "optedOut",
  "boundNodes",
  "boundChars",
  "boundRanks",
  "tooBig",
] as const;
export type ReadOnlyReason = (typeof REASONS)[number];

/** What decides a file's reason: the device's rights, then what the file itself is. */
export interface ReadOnlyFacts {
  /** Go has said the standing and, for a member, the role. */
  rightsKnown: boolean;
  access?: "reader" | "suspended" | "notNamed" | "removed" | undefined;
  sealed?: boolean;
  /** Its document is not `{text: string}`. */
  malformed?: boolean;
  /** GF-4: it is no longer on the disk; its view stays. */
  gone?: boolean;
  /** GF-4: another file has its name by now; the view of the one that left stays. */
  replaced?: boolean;
  /** FD-6: the file is not synced on this device; its view reads the disk, read-only. */
  optedOut?: boolean;
  /** An unpublished file at a bound of ED-13. */
  bound?: "nodes" | "chars" | "ranks" | undefined;
  /** Too big to take into a document (ADR 0028). */
  tooBig?: boolean;
}

/** The one reason a file is read-only, by {@link REASONS}' order; undefined when it may be edited. */
export function readOnlyReason(f: ReadOnlyFacts): ReadOnlyReason | undefined {
  const holds: Record<ReadOnlyReason, boolean> = {
    rightsUnknown: !f.rightsKnown,
    removed: f.access === "removed",
    notNamed: f.access === "notNamed",
    suspended: f.access === "suspended",
    reader: f.access === "reader",
    sealed: f.sealed === true,
    malformed: f.malformed === true,
    gone: f.gone === true,
    replaced: f.replaced === true,
    optedOut: f.optedOut === true,
    boundNodes: f.bound === "nodes",
    boundChars: f.bound === "chars",
    boundRanks: f.bound === "ranks",
    tooBig: f.tooBig === true,
  };
  return REASONS.find((r) => holds[r]);
}

/** The reasons that lock every file of the project, main.typ included: rights and a sealed list. */
const LOCKING: ReadonlySet<ReadOnlyReason> = new Set([
  "rightsUnknown",
  "removed",
  "notNamed",
  "suspended",
  "reader",
  "sealed",
]);

/** Whether `reason` locks the whole project (`workspace.locked`), not only one file. */
export const locks = (reason: ReadOnlyReason | undefined): boolean =>
  reason !== undefined && LOCKING.has(reason);

/**
 * The reasons a banner of the host states already: the access banner (a reader, a suspended,
 * removed or unnamed device), the sealed list's and ED-13's bound banner. A view never says them a
 * second time (UX-5-1): one sentence on screen.
 */
const HOSTED: ReadonlySet<ReadOnlyReason> = new Set([
  "removed",
  "notNamed",
  "suspended",
  "reader",
  "sealed",
  "boundNodes",
  "boundChars",
  "boundRanks",
  "optedOut",
]);

/** Whether the banner host already says `reason`, so the view showing the file does not. */
export const statedByHost = (reason: ReadOnlyReason | undefined): boolean =>
  reason !== undefined && HOSTED.has(reason);

/** The one sentence of each reason: the banner, the editor's read-only text and the grid show it. */
export const READ_ONLY_TEXT: Record<ReadOnlyReason, MessageKey> = {
  rightsUnknown: "readOnly.rightsUnknown",
  removed: "foreign.removed",
  notNamed: "foreign.notNamed",
  suspended: "readOnly.suspended",
  reader: "access.reader",
  sealed: "sealed.message",
  malformed: "readOnly.malformed",
  gone: "readOnly.gone",
  replaced: "readOnly.replaced",
  optedOut: "files.optedOut.readOnly",
  boundNodes: "files.bound.nodes",
  boundChars: "files.bound.chars",
  boundRanks: "files.bound.ranks",
  tooBig: "limit.tooBig",
};

/**
 * The sentence of `reason` for the file at `name` (K8): the banner, the editor and the grid say it.
 * `chars`, the file's length, gives a too-big file its size (ED1 K review 4).
 */
export function readOnlyText(reason: ReadOnlyReason, name: string, chars = 0): string {
  const key = READ_ONLY_TEXT[reason];
  switch (key) {
    case "files.bound.nodes":
    case "files.bound.chars":
      return t(key, { name });
    case "limit.tooBig":
      return t(key, { size: megabytesOf(chars) });
    default:
      return t(
        key as Exclude<MessageKey, "files.bound.nodes" | "files.bound.chars" | "limit.tooBig">,
      );
  }
}
