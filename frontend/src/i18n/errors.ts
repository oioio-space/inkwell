/**
 * The errors Go sends by code (docs/plans/2026-11-29-i18n1b-language.md, rule L-9): a binding's error carries
 * `{ code, args }` as its cause (Wails' CallError, Go's i18n.MarshalError), the store stream's error its code as
 * its message. The webview writes the text, error.<code>, in its language; an unknown code reads error.internal.
 * Go's own text is never shown.
 */
import { hasMessage, type MessageKey, t } from "./index";

interface Coded {
  readonly code?: unknown;
  readonly args?: unknown;
}

/** The code err carries, or "internal". */
export function errorCode(err: unknown): string {
  const cause = (err as { cause?: Coded } | null)?.cause;
  const code =
    typeof cause?.code === "string"
      ? cause.code
      : err instanceof Error && /^[a-z][a-z-]*$/.test(err.message)
        ? err.message
        : "internal";
  return hasMessage(`error.${code}`) ? code : "internal";
}

/** The text of the error code in the interface's language, read at use (rule L-7). */
export function codeText(code: string, args: Readonly<Record<string, string>> = {}): string {
  const key = (hasMessage(`error.${code}`) ? `error.${code}` : "error.internal") as MessageKey;
  return (t as (key: MessageKey, args?: Readonly<Record<string, string>>) => string)(key, args);
}

/** The text of err in the interface's language. */
export function errorText(err: unknown): string {
  const raw = (err as { cause?: Coded } | null)?.cause?.args;
  const args =
    raw && typeof raw === "object"
      ? Object.fromEntries(Object.entries(raw).map(([k, v]) => [k, String(v)]))
      : {};
  return codeText(errorCode(err), args);
}
