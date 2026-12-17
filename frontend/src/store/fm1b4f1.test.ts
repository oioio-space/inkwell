// @vitest-environment node
/**
 * FM1b-4f1 (plan docs/plans/2026-12-17-fm1b4f1-ts-refactors.md): one bounded insertion-ordered map, one tolerant JSON
 * record reader, and documentOf's answer holding the node id string instead of shared bytes.
 */
import { generateAutomergeUrl, parseAutomergeUrl } from "@automerge/automerge-repo";
import { fileNodeId, toHex } from "@inkwell/protocol";
import fc from "fast-check";
import { expect, it } from "vitest";
import { documentOf } from "../net/scope";
import { remember } from "./bounded";
import { parseRecord } from "./jsonRecord";

it("FM1b4f1-1 remember holds at most max entries, whatever is set", () => {
  const map = new Map<number, number>();
  for (let i = 0; i < 50; i++) {
    remember(map, i, i, 8);
    expect(map.size).toBeLessThanOrEqual(8);
  }
  expect(map.size).toBe(8);
});

it("FM1b4f1-2 remember drops the oldest entry first and keeps the newest", () => {
  const map = new Map<string, number>();
  for (const k of ["a", "b", "c"]) remember(map, k, 0, 3);
  remember(map, "d", 1, 3);
  expect([...map.keys()]).toEqual(["b", "c", "d"]);
  expect(map.get("d")).toBe(1);
});

it("FM1b4f1-3 remember moves a key set again to the newest place, with its new value", () => {
  const map = new Map<string, number>();
  for (const k of ["a", "b", "c"]) remember(map, k, 0, 3);
  remember(map, "b", 2, 3);
  expect([...map.keys()]).toEqual(["a", "c", "b"]);
  remember(map, "d", 3, 3);
  expect([...map.keys()]).toEqual(["c", "b", "d"]);
  expect(map.get("b")).toBe(2);
});

it("FM1b4f1-4 parseRecord gives back the plain object a JSON text holds", () => {
  fc.assert(
    fc.property(fc.dictionary(fc.string(), fc.jsonValue()), (record) => {
      const text = JSON.stringify(record);
      expect(parseRecord(text)).toEqual(JSON.parse(text));
    }),
    { seed: 4, numRuns: 200 },
  );
  expect(parseRecord('{"a":1}')).toEqual({ a: 1 });
});

it("FM1b4f1-5 parseRecord answers undefined for anything but a JSON object: absent, damaged, array, null, scalar", () => {
  for (const raw of [
    undefined,
    null,
    "",
    "{",
    "not json",
    "[]",
    "[1,2]",
    "null",
    "1",
    '"s"',
    "true",
  ])
    expect(parseRecord(raw)).toBeUndefined();
  fc.assert(
    fc.property(fc.array(fc.jsonValue()), (list) => {
      expect(parseRecord(JSON.stringify(list))).toBeUndefined();
    }),
    { seed: 5, numRuns: 100 },
  );
});

it("FM1b4f1-6 documentOf's node id is the hash of the url's document id, as derivedFileIds compares it", () => {
  for (let i = 0; i < 64; i++) {
    const url = generateAutomergeUrl();
    const ref = documentOf(url);
    const { documentId, binaryDocumentId } = parseAutomergeUrl(url);
    expect(ref?.id).toBe(documentId);
    expect(ref?.nodeId).toBe(toHex(fileNodeId(binaryDocumentId)));
  }
});
