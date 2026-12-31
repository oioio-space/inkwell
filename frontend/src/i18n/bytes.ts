/** A size as the locale writes it: bytes in full, then « 6 ko », « 3,2 Mo », « 2,4 Go ». */
import { numberFormat, uiLocale } from "./intl";

export function byteSize(bytes: number): string {
  const [unit, n, unitDisplay] =
    bytes < 1024
      ? (["byte", bytes, "long"] as const)
      : bytes < 1024 ** 2
        ? (["kilobyte", Math.round(bytes / 1024), "short"] as const)
        : bytes < 1024 ** 3
          ? (["megabyte", bytes / 1024 ** 2, "short"] as const)
          : (["gigabyte", bytes / 1024 ** 3, "short"] as const);
  return numberFormat(uiLocale(), {
    style: "unit",
    unit,
    unitDisplay,
    maximumFractionDigits: 1,
  }).format(n);
}
