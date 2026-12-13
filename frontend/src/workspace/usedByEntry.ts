/**
 * IG-4: whether the compile entry's text names the project file `path` in a string literal (an
 * `#include`, an `image(...)`, a `read(...)`, a `bibliography(...)`): such a file must stay shared,
 * the others need it for their preview. A literal is compared as a project path, with or without a
 * leading slash, after folding case as every path of the project is.
 */
import { fold } from "../store/names";

const LITERAL = /"((?:[^"\\\n]|\\.)*)"/g;

export function usedByEntry(entryText: string, path: string): boolean {
  const key = fold(path);
  for (const m of entryText.matchAll(LITERAL)) {
    const lit = (m[1] ?? "").replace(/^\/+/, "");
    if (lit !== "" && fold(lit) === key) return true;
  }
  return false;
}
