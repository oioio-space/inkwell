/**
 * What the problems counter says (E2E4f, §4.17): the count spoken across zero only, its hint and its
 * accessible name, as pure functions.
 */
import { t } from "../../../../i18n";

/**
 * The announcement of a count's change, or nothing: only the crossing of zero is spoken (0 to n, n to 0;
 * typing that keeps the count non-zero says nothing). `before` is `undefined` at the first read, and on a
 * remount (another file opened): nothing is spoken then. `name` is the counter's name after the change.
 */
export function counterSpeech(
  before: number | undefined,
  after: number,
  name: string,
): string | undefined {
  if (before === undefined) return undefined;
  return (before === 0) !== (after === 0) ? name : undefined;
}

/** The counter's hint: a next problem is offered only when there is one. */
export const counterHint = (count: number): string =>
  count === 0 ? t("problems.hint-none") : t("problems.hint");

/** The button's accessible name: its label, « Problème suivant » only when there is one, and the count. */
export const counterLabel = (count: number, name: string): string =>
  count === 0
    ? `${t("problems.label")} : ${name}`
    : `${t("problems.label")} : ${t("problems.next")}, ${name}`;
