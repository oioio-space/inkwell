import type { CountUnit } from "../../editor/stats/stats";
import { t } from "../../i18n";

/** "1 284 mots" in French, "1,284 words" in English: the `count.<unit>` plural messages (rule I-8). */
export function count(n: number, unit: CountUnit): string {
  return t(`count.${unit}`, { count: n });
}
