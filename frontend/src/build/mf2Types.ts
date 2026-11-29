import { type Model, parseMessage } from "messageformat";

/** A variable's type: `number` under `.input {$x :number}`, else any text or number (rule I-5 makes it text). */
type VariableType = "number" | "string | number";

/** The variables an expression or a markup reads: its operand and its options' values. */
function reads(node: Model.Expression | Model.Markup, into: Set<string>): void {
  if (node.type === "expression" && node.arg?.type === "variable") into.add(node.arg.name);
  const options = node.type === "expression" ? node.functionRef?.options : node.options;
  for (const v of Object.values(options ?? {})) if (v.type === "variable") into.add(v.name);
}

/**
 * The arguments of a message: its `.input` declarations, and every variable read anywhere (operands and options of
 * declarations and patterns) that no `.local` declaration defines.
 */
export function variables(m: Model.Message): Map<string, VariableType> {
  const out = new Map<string, VariableType>();
  const read = new Set<string>();
  const locals = new Set<string>();
  for (const d of m.declarations) {
    if (d.type === "input")
      out.set(d.name, d.value.functionRef?.name === "number" ? "number" : "string | number");
    else locals.add(d.name);
    reads(d.value, read);
  }
  const patterns = m.type === "message" ? [m.pattern] : m.variants.map((v) => v.value);
  for (const pattern of patterns)
    for (const part of pattern) if (typeof part !== "string") reads(part, read);
  for (const name of read)
    if (!locals.has(name) && !out.has(name)) out.set(name, "string | number");
  return out;
}

/**
 * Rule I-4: `src/i18n/messages.d.ts`, generated from the source catalog by `frontend/scripts/i18n-types.mjs`. A
 * global declaration, imported by no module: the restart page's import walker (PC1 N-15) reads sources as text.
 */
export function messageTypes(source: Readonly<Record<string, string>>): string {
  const lines = [
    "// Generated from src/i18n/fr.json by `node scripts/i18n-types.mjs` (frontend/): do not edit (I18N1-a rule I-4).",
    "/** Each message key and its arguments (src/i18n/index.ts reads it as `MessageKey` and `ArgsOf`). */",
    "interface InkwellMessageArgs {",
  ];
  for (const [key, text] of Object.entries(source)) {
    const vars = [...variables(parseMessage(text))].sort(([a], [b]) =>
      a < b ? -1 : a > b ? 1 : 0,
    );
    const args = vars.map(([name, type]) => `${name}: ${type}`).join("; ");
    lines.push(`  ${JSON.stringify(key)}: ${vars.length ? `{ ${args} }` : "undefined"};`);
  }
  lines.push("}", "");
  return lines.join("\n");
}
