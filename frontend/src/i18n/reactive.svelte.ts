/**
 * The live switch of the templates (docs/plans/2026-11-29-i18n1b-language.md, rule L-7): every read of the language
 * reads this signal, so a template that calls t() re-renders when the language changes. Kept out of i18n/locale.ts,
 * which the restart page imports without Svelte (rule N-15).
 */
import { onLanguageChange } from "./index";
import { onLanguageRead } from "./locale";

let version = $state(0);

/** Makes t() and uiLocale() reactive in Svelte templates, $derived and $effect (main.ts, once). */
export function installReactiveLanguage(): void {
  onLanguageRead(() => version);
  onLanguageChange(() => {
    version += 1;
  });
}
