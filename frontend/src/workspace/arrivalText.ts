/** What a row or a view says of a file on its way or not received (AR-5, AR-7). */
import { t } from "../i18n";
import type { ArrivalRow } from "./arrival";

/** The sentence of a row other than a reception, whose words differ between a row and a view. */
export function arrivalSentence(row: Exclude<ArrivalRow, { kind: "receiving" }>): string {
  switch (row.kind) {
    case "waiting":
      return t("files.arrival.waiting");
    case "paused":
      return t("files.arrival.paused");
    case "failed":
      return t("files.arrival.failed");
    case "refused":
      return t("files.arrival.refused");
    case "damaged":
      return t("files.arrival.damaged");
  }
}

/** What stands for a file's content (its view, its current version): « Réception… 42 % », or the row's sentence. */
export const arrivalContent = (row: ArrivalRow) =>
  row.kind === "receiving"
    ? t("history.blob.receiving", { percent: row.percent })
    : arrivalSentence(row);
