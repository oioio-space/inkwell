/**
 * The « Langue de l'interface » row (docs/plans/2026-11-29-i18n1b-language.md, rule L-8): « Langue du système » first,
 * naming the system's answer in its own language, then each offered language by its own name, sorted for the
 * interface's language.
 */

import type { State as LanguageState } from "../../../bindings/github.com/oioio-space/inkwell/internal/i18n/models";
import { t } from "../../i18n";
import { collator } from "../../i18n/intl";

/** Go's language state (internal/i18n.State), as LanguageService returns it. */
export type { State as LanguageState } from "../../../bindings/github.com/oioio-space/inkwell/internal/i18n/models";

/** The value of the system entry, Go's i18n.System. */
export const SYSTEM = "system";

/** A language's name in that language, capitalised as a list entry (« Français », « English »). */
export function ownName(tag: string): string {
  let name = tag;
  try {
    name = new Intl.DisplayNames([tag], { type: "language" }).of(tag) ?? tag;
  } catch {
    // an unknown tag shows as itself
  }
  const first = [...name][0] ?? "";
  return first.toLocaleUpperCase(tag) + name.slice(first.length);
}

/** The options of the row, in order: the system's entry, then each offered language. */
export function languageOptions(
  state: LanguageState,
  uiLocale: string,
): { value: string; label: string }[] {
  const order = collator(uiLocale);
  const others = (state.offered ?? [])
    .map((tag) => ({ value: tag, label: ownName(tag) }))
    .sort((a, b) => order.compare(a.label, b.label));
  return [
    { value: SYSTEM, label: t("prefs.language.system", { name: ownName(state.system) }) },
    ...others,
  ];
}
