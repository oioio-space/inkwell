import type { ProjectFile } from "../store/files";
import { fold } from "../store/names";

/** FD-6: whether the rule on `rule` (a folder's, or a file's) covers `path`, names folded as Go folds them. */
export function covers(path: string, rule: string, folder: boolean): boolean {
  return folder ? fold(path).startsWith(`${fold(rule)}/`) : fold(path) === fold(rule);
}

/**
 * FD-6, the preview of a rule before it is set (design §4.42): what « Ne pas synchroniser » on
 * `path` concerns. The files Go does not own yet (`covered`) stop being discovered; the ones it
 * owns already (`kept`) keep syncing, as IG-5 says (« partagé par défaut »).
 */
export function optOutScope(
  files: readonly ProjectFile[],
  path: string,
  folder: boolean,
): { covered: number; kept: number } {
  const under = files.filter((f) => covers(f.path, path, folder));
  const kept = under.filter((f) => f.owned === true).length;
  return { covered: under.length - kept, kept };
}
