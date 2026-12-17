/**
 * The plain object a JSON text holds, or undefined when there is none: no text, damaged text, an array, `null` or a
 * scalar. The one reader of the records this device stores (settings, sync points, the outbox); each caller checks its
 * own fields (FM1b-4f1, item J).
 */
export function parseRecord(raw: string | null | undefined): Record<string, unknown> | undefined {
  if (!raw) return undefined;
  try {
    const value: unknown = JSON.parse(raw);
    return value !== null && typeof value === "object" && !Array.isArray(value)
      ? (value as Record<string, unknown>)
      : undefined;
  } catch {
    return undefined;
  }
}
