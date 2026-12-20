// SPDX-License-Identifier: MPL-2.0
import stepFile from "../../../../protocol/vectors/step.json" with { type: "json" };

/** The current migration step (ADR 0034), the one number both languages read: protocol/vectors/step.json. */
export const CURRENT_STEP: number = stepFile.current_step;

/**
 * The step to enforce: INKWELL_PROTOCOL_STEP when it is a whole number, else the current step (empty or malformed
 * included). Go's StepFromEnv reads it alike.
 */
export function stepFromEnv(env: Readonly<Record<string, string | undefined>>): number {
  const raw = env.INKWELL_PROTOCOL_STEP ?? "";
  return /^\d+$/.test(raw) ? Number(raw) : CURRENT_STEP;
}

/** A complete case from the shared JSON corpus; extensions are retained. */
export interface Vector {
  id: string;
  decoder?: string;
  status: string;
  enforce?: string;
  /** "transport": run only by implementations of the libp2p layer (spec §21). */
  scope?: string;
  verdict: string;
  input_hex?: string;
  inputs_hex?: string[];
  expect?: Record<string, unknown>;
  [field: string]: unknown;
}
/** A case verdict, including informational failures from future migration steps. */
export interface Result {
  vector: Vector;
  required: boolean;
  passed: boolean;
  error?: unknown;
}
/** Execute every supplied case. A check succeeds only when verdict and expectations agree. */
export async function runConformance(
  vectors: Vector[],
  check: (vector: Vector) => void | Promise<void>,
  step = CURRENT_STEP,
): Promise<Result[]> {
  const results: Result[] = [];
  for (const vector of vectors) {
    const required = vector.enforce
      ? Number(vector.enforce.replace("step-", "")) <= step
      : vector.status === "normative";
    try {
      await check(vector);
      results.push({ vector, required, passed: true });
    } catch (error) {
      results.push({ vector, required, passed: false, error });
    }
  }
  return results;
}
