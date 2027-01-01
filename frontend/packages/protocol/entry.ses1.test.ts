// SPDX-License-Identifier: MPL-2.0
// @vitest-environment node
// SES1 (c), docs/plans/2027-01-01-ses1-session-defects.md: four letters decide the word (spec §8.9.6, « Saisie des
// mots »), so « startegy » is read « start ». The reading is unchanged; what it made of a word is now named.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, test } from "vitest";
import type { Vector } from "./src/conformance";
import { parseEntry } from "./src/entry";

/** The words of entry read as another one; undefined as long as the reading does not say it. */
const altered = (entry: string) =>
  (parseEntry(entry) as { altered?: { typed: string; read: string }[] }).altered;

describe("SES1-c the words read as another", () => {
  test("SES1-c names the word typed and the word read", () => {
    const entry = "startegy sand stereo skate";
    expect(altered(entry)).toEqual([{ typed: "startegy", read: "start" }]);
    expect(parseEntry(entry)).toMatchObject({
      ok: true,
      words: ["start", "sand", "stereo", "skate"],
    });
  });

  test.each([
    ["the word itself", "strategy sand stereo skate"],
    ["its capitals", "STRATEGY Sand stereo skate"],
    ["its first four letters", "stra sand ster skat"],
    ["the word being typed", "strate"],
  ])("SES1-c says nothing of %s", (_what, entry) => {
    expect(altered(entry)).toEqual([]);
  });

  test("SES1-c names every word, as it was typed, also in an entry that is refused", () => {
    expect(altered("Startegy sandd zzzz")).toEqual([
      { typed: "Startegy", read: "start" },
      { typed: "sandd", read: "sand" },
    ]);
  });

  test("SES1-c every entry of the shared corpus keeps its verdict", () => {
    const file = new URL("../../../protocol/vectors/fingerprint.json", import.meta.url);
    const cases = (
      JSON.parse(readFileSync(fileURLToPath(file), "utf8")).vectors as Vector[]
    ).filter((v) => v.decoder === "fingerprint_entry");
    expect(cases.length).toBe(18);
    for (const v of cases) {
      const read = parseEntry(String((v.context as { entry: string }).entry));
      expect(read.ok ? { indices: read.indices } : { why: read.cause }, v.id).toEqual(v.expect);
    }
  });
});
