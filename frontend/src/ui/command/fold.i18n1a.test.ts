// I18N1-a rule I-9 (docs/plans/2026-11-29-i18n1a-core.md §2): IL-9's folding, moved here from I18N1-c.
import { expect, it } from "vitest";
import { fold, foldScript, holds } from "./fold";
import { classOf, prepare, query } from "./rank";

const classIn = (label: string, q: string) => {
  const p = prepare(
    [label],
    (x) => x,
    () => [],
    "fr",
  );
  const entry = p.entries[0];
  if (!entry) throw new Error("no entry");
  return classOf(entry, query(q));
};

it("I18N1a I-9 the palette drops marks on Latin, Greek and Cyrillic only, and folds I İ ı i alike", () => {
  // Turkish: I, İ, ı and i are one letter for a search, whatever the locale.
  expect(["İstanbul", "ISPARTA", "ılık", "Iİıi"].map(fold)).toEqual([
    "istanbul",
    "isparta",
    "ilik",
    "iiii",
  ]);
  expect(classIn("ılık", "ilik")).toBe(1);
  // Latin, Greek, Cyrillic: marks dropped, as before (French unchanged).
  expect([fold("Échap"), fold("œuvre"), fold("Ἀθῆναι"), fold("Йод")]).toEqual([
    "echap",
    "oeuvre",
    "αθηναι",
    "иод",
  ]);
  // Japanese voicing marks stay: « か » does not find « が », « パ » is not « ハ ».
  expect(fold("が")).not.toBe(fold("か"));
  expect(fold("パ")).not.toBe(fold("ハ"));
  expect(classIn("が", "か")).toBe(0);
  expect(classIn("が", "が")).toBe(1);
  expect(classIn("ひらがな", "か")).toBe(0);
  // Hindi: a match may not end just before a vowel sign.
  expect(classIn("किताब", "क")).toBe(0);
  expect(classIn("किताब", "कि")).toBe(2);
  expect(classIn("पुस्तक किताब", "कि")).toBe(3);
  // Marks outside the BMP (review minor 4): Brahmi KA and its vowel sign I.
  const [ka, ki] = [String.fromCodePoint(0x11013), String.fromCodePoint(0x11013, 0x1103a)];
  expect(classIn(ki, ka)).toBe(0);
  expect(classIn(`${ki} ${ka}`, ka)).toBe(3);
  expect(holds(foldScript(ki, "NFD"), foldScript(ka, "NFD"))).toBe(false);
  // Korean: Hangul stays in conjoining jamo, letters and not marks, so a syllable being typed finds its word.
  expect(classIn("한국어", "하")).toBe(2);
  // Arabic: harakat stay.
  expect(fold("كَتَبَ")).not.toBe(fold("كتب"));
  // The CSV filter: the same marks and dotless i, its own NFD, and no match just before a mark.
  expect(holds(foldScript("ılık", "NFD"), foldScript("ilik", "NFD"))).toBe(true);
  expect(holds(foldScript("पुस्तक किताब", "NFD"), foldScript("क", "NFD"))).toBe(true);
  expect(holds(foldScript("किताब", "NFD"), foldScript("क", "NFD"))).toBe(false);
  expect(holds(foldScript("Été", "NFD"), foldScript("ete", "NFD"))).toBe(true);
});
