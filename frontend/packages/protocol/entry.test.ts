// SPDX-License-Identifier: MPL-2.0
// @vitest-environment node
// The inline reading of a typed entry (`parseEntry`) agrees with the shared corpus: the same cases of
// protocol/vectors/fingerprint.json that the Go decoder and the independent runner read (spec §8.9.6, « Saisie des
// mots »). The device that sends decides in Go; this is the feedback shown before « Send ».
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, test } from "vitest";
import type { Vector } from "./src/conformance";
import { ASK_TIMEOUT_MS, parseEntry } from "./src/entry";
import { WORDS_EN } from "./src/wordlist";

const file = fileURLToPath(new URL("../../../protocol/vectors/fingerprint.json", import.meta.url));
const listFile = fileURLToPath(
  new URL("../../../protocol/fingerprint/wordlist/en.txt", import.meta.url),
);
const cases = (JSON.parse(readFileSync(file, "utf8")).vectors as Vector[]).filter(
  (v) => v.decoder === "fingerprint_entry",
);

describe("parseEntry", () => {
  test("reads the 18 entry cases of fingerprint.json", () => expect(cases.length).toBe(18));

  test.each(cases.map((v) => [v.id, v] as const))("parseEntry %s", (_id, v) => {
    const read = parseEntry(String((v.context as { entry: string }).entry));
    expect(read.ok).toBe(v.verdict === "accept");
    expect(read.ok ? { indices: read.indices } : { why: read.cause }).toEqual(v.expect);
  });

  test("the word list is the one the Go module embeds", () => {
    expect(`${WORDS_EN.join("\n")}\n`).toBe(readFileSync(listFile, "utf8"));
  });

  test("shows the words it read in full, and the word it stopped at", () => {
    expect(parseEntry("expe maid")).toMatchObject({
      ok: false,
      cause: "count",
      words: ["expect", "maid"],
    });
    expect(parseEntry("expe maid pati xyzw")).toMatchObject({
      ok: false,
      cause: "not-a-word",
      words: ["expect", "maid", "patient"],
      word: "xyzw",
    });
    expect(parseEntry("exp3ct")).toMatchObject({ ok: false, cause: "not-a-z", word: "exp3ct" });
  });

  test("what separates words is judged by Unicode category, what a word holds by ASCII", () => {
    const read = (entry: string) => parseEntry(entry);
    // A superscript digit (U+00B2, category No) is neither a letter nor a decimal digit: it separates.
    expect(read("expect\u00b2maid patient cushion")).toMatchObject({
      ok: true,
      indices: [642, 1072, 1288, 435],
    });
    // The Kelvin sign (U+212A) is a letter that Unicode lowers to an ASCII k: the ASCII-only lowering leaves it outside a-z.
    expect(read("\u212Aite maid patient cushion")).toMatchObject({ ok: false, cause: "not-a-z" });
    expect(read("expect maid patient cus\u212Aion")).toMatchObject({ ok: false, cause: "not-a-z" });
    expect(read("kite maid patient cushion").ok).toBe(true);
  });
});

test("ASK_TIMEOUT_MS is T_ask of §8.2.2", () => {
  expect(ASK_TIMEOUT_MS).toBe(120_000); // Go's invite.AskTimeout is the same 120 s
});
