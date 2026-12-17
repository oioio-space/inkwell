import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { ExternalEditError, RefusedError, StoreError } from "../store/GoStorageAdapter";
import { FakeDisk } from "./fakeDisk";

/**
 * FD-4, FD-6: the fake's claim refuses in the order Go's vectors state (internal/project/testdata/claimorder.json, the
 * file TestClaimOrderVectors reads), so that what the suites assume of Go cannot drift from Go (block FM1b-4f2).
 */
interface Vectors {
  cases: {
    name: string;
    path: string;
    want: string;
    state: Record<
      "rule" | "record" | "free" | "claimOther" | "file" | "sumMatches" | "retiredSame",
      boolean
    >;
  }[];
}

// The suites run from frontend/, the module's folder.
const vectors = JSON.parse(
  readFileSync(resolve(process.cwd(), "../internal/project/testdata/claimorder.json"), "utf8"),
) as Vectors;

const sha256 = async (text: string) =>
  new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text)));

/** The refusal of a claim, named as the vectors name it. */
function refusal(err: unknown): string {
  if (err === undefined) return "ok";
  if (err instanceof RefusedError) return err.reason;
  if (err instanceof ExternalEditError) return "external";
  if (err instanceof StoreError && err.message === "absent") return "absent";
  return `unexpected: ${String(err)}`;
}

const body = "a\n";

for (const c of vectors.cases) {
  it(`FM1b4f2-V1 FD-4 FD-6 the fake disk refuses a claim in Go's order: ${c.name}`, async () => {
    const s = c.state;
    const disk = new FakeDisk();
    if (s.file) disk.files.set(c.path, body);
    if (s.retiredSame) disk.retired.set(c.path, body);
    if (s.record) disk.records.set(c.path, { recorded: body, point: "[]" });
    if (s.claimOther) disk.claims.set(c.path, { doc: "other", written: false });
    if (s.rule) disk.rules.push({ path: c.path.slice(0, c.path.lastIndexOf("/")), folder: true });
    const sum = await sha256(s.sumMatches ? body : "read before an edit\n");
    let err: unknown;
    try {
      await disk.claimText(c.path, "[]", sum, "mine", s.free);
    } catch (e) {
      err = e;
    }
    expect(refusal(err)).toBe(c.want);
  });
}
