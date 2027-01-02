import type { Splice } from "./csv/records";

/** What turns `oldRaw`, at `base`, into `newRaw`, as one splice: the text common at both ends is left out. */
export function minimalSplice(base: number, oldRaw: string, newRaw: string): Splice | undefined {
  if (oldRaw === newRaw) return undefined;
  const max = Math.min(oldRaw.length, newRaw.length);
  let p = 0;
  while (p < max && oldRaw.charCodeAt(p) === newRaw.charCodeAt(p)) p++;
  let s = 0;
  while (
    s < max - p &&
    oldRaw.charCodeAt(oldRaw.length - 1 - s) === newRaw.charCodeAt(newRaw.length - 1 - s)
  )
    s++;
  return {
    pos: base + p,
    del: oldRaw.length - p - s,
    ins: newRaw.slice(p, newRaw.length - s),
  };
}
