// @vitest-environment node
import * as repoModule from "@automerge/automerge-repo";
import {
  encodeHeads,
  generateAutomergeUrl,
  isValidAutomergeUrl,
  parseAutomergeUrl,
  stringifyAutomergeUrl,
} from "@automerge/automerge-repo";
import { fileNodeId, toHex } from "@inkwell/protocol";
import fc from "fast-check";
import { beforeEach, expect, it, vi } from "vitest";
import * as fileIndexModule from "../store/fileIndex";
import { MAX_TREE_NODES } from "../workspace/discover";
import { devices, nodesOf, shutdown, startAll } from "../workspace/ed1kit";
import { MAX_BASE, MAX_PROJECT_URL_LENGTH } from "./admission";
import { documentIdOf, documentOf, MAX_ID_URL_LENGTH, MAX_ID_URLS } from "./scope";
import { SimNet } from "./simnet";

vi.mock("@automerge/automerge-repo", { spy: true });
vi.mock("../store/fileIndex", { spy: true });

const isValid = vi.mocked(repoModule.isValidAutomergeUrl);
const parse = vi.mocked(repoModule.parseAutomergeUrl);

beforeEach(() => {
  vi.clearAllMocks();
});

/** A head of a url: 32 random bytes, base58check-encoded as automerge-repo writes them. */
const head = (): string => {
  const hex = [...crypto.getRandomValues(new Uint8Array(32))]
    .map((b) => b.toString(16).padStart(2, "0"))
    .join("");
  return encodeHeads([hex])[0] as string;
};

/** The uncached answer: today's code, which `documentOf` must give for every string. */
function reference(url: unknown): { id: string; nodeId: string } | undefined {
  if (typeof url !== "string") return undefined;
  const at = url.indexOf("#");
  if ((at < 0 ? url.length : at) > MAX_PROJECT_URL_LENGTH || !isValidAutomergeUrl(url))
    return undefined;
  const { documentId, binaryDocumentId } = parseAutomergeUrl(url);
  return documentId.length > 64
    ? undefined
    : { id: documentId, nodeId: toHex(fileNodeId(binaryDocumentId)) };
}

const same = (got: ReturnType<typeof documentOf>, want: ReturnType<typeof reference>): boolean =>
  got === undefined || want === undefined
    ? got === want
    : got.id === want.id && got.nodeId === want.nodeId;

it("FM1b4e-1 a url asked twice is decoded once, a valid one and an invalid one (its undefined answer kept)", () => {
  const valid = generateAutomergeUrl();
  // The last character of the id changed: its base58check checksum fails.
  const id = valid.slice("automerge:".length);
  const invalid = `automerge:${id.slice(0, -1)}${id.endsWith("1") ? "2" : "1"}`;
  expect(documentIdOf(valid)).toBe(parseAutomergeUrl(valid).documentId);
  expect(documentIdOf(invalid)).toBeUndefined();
  vi.clearAllMocks();
  for (let i = 0; i < 3; i++) {
    expect(documentIdOf(valid)).toBe(parseAutomergeUrl(valid).documentId);
    expect(documentIdOf(invalid)).toBeUndefined();
  }
  expect(isValid).not.toHaveBeenCalled();
  expect(parse).toHaveBeenCalledTimes(3); // the test's own calls, none from documentIdOf
});

/** A new value at each draw (fast-check shrinks nothing in it). */
const fresh = <T>(f: () => T) => fc.constant(null).map(f);

it("FM1b4e-2 documentOf answers as the uncached parser on generated inputs, in any order, also after evictions", () => {
  const url = () => generateAutomergeUrl();
  const input = fc.oneof(
    fresh(() => url() as unknown),
    fresh(() =>
      stringifyAutomergeUrl({
        documentId: parseAutomergeUrl(url()).documentId,
        heads: [head()] as never,
      }),
    ),
    fresh(() => `${url()}#notahead`),
    fresh(() => `automerge:${"1".repeat(MAX_PROJECT_URL_LENGTH)}`),
    fresh(() => `${url()}#${Array.from({ length: 4 }, head).join("|")}`),
    fc.string(),
    fc.oneof(fc.integer(), fc.constant(undefined), fc.constant({}), fc.constant(null)),
  );
  // Pairs: the same id first without heads, then with invalid heads, so that a key cut at `#` would answer the
  // second with the first's id.
  const pair = fresh(() => {
    const u = url();
    return [u, `${u}#notahead`, `${u}#${head()}`] as unknown[];
  });
  fc.assert(
    fc.property(
      fc.array(
        fc.oneof(
          input.map((x) => [x]),
          pair,
        ),
        { maxLength: 40 },
      ),
      fc.integer({ min: 0, max: 9 }).map((n) => n === 0), // one run in ten fills the map
      (groups, evict) => {
        const all = groups.flat();
        for (const x of [...all, ...all]) if (!same(documentOf(x), reference(x))) return false;
        if (evict) for (let i = 0; i < MAX_ID_URLS; i++) documentOf(`automerge:${i}`);
        return all.every((x) => same(documentOf(x), reference(x)));
      },
    ),
    { seed: 4_141, numRuns: 60 },
  );
}, 20_000);

it("FM1b4e-3 the map is bounded: the first url is kept through MAX_ID_URLS - 1 others, decoded again after MAX_ID_URLS", () => {
  expect(MAX_ID_URLS).toBeGreaterThanOrEqual(MAX_TREE_NODES + MAX_BASE);
  const fill = (n: number, tag: string) => {
    for (let i = 0; i < n; i++) documentOf(`automerge:${tag}${i}`);
  };
  const first = generateAutomergeUrl();
  documentOf(first);
  fill(MAX_ID_URLS - 1, "a");
  vi.clearAllMocks();
  documentOf(first);
  expect(isValid).not.toHaveBeenCalled();
  const second = generateAutomergeUrl();
  documentOf(second);
  fill(MAX_ID_URLS, "b");
  vi.clearAllMocks();
  documentOf(second);
  expect(isValid).toHaveBeenCalledTimes(1);
});

it("FM1b4e-4 a url past MAX_ID_URL_LENGTH (a short id, valid heads) is decoded on every call", () => {
  const { documentId } = parseAutomergeUrl(generateAutomergeUrl());
  const heads = Array.from({ length: 4 }, head);
  const long = stringifyAutomergeUrl({ documentId, heads: heads as never });
  expect(long.length).toBeGreaterThan(MAX_ID_URL_LENGTH);
  vi.clearAllMocks();
  expect(documentIdOf(long)).toBe(documentId);
  expect(documentIdOf(long)).toBe(documentId);
  expect(isValid).toHaveBeenCalledTimes(2);
});

it("FM1b4e-5 a discovery of 32 files on two devices decodes each url at most once, over three reconciliations or more", async () => {
  const net = new SimNet(4_242);
  const { all } = await devices(net, ["a", "b"], { discover: true, start: false });
  const [a, b] = all;
  if (!a || !b) throw new Error("devices");
  try {
    net.link("a", "b");
    await net.settle();
    for (let i = 0; i < 32; i++) a.disk.files.set(`f${i}.md`, `file ${i}`);
    vi.clearAllMocks();
    startAll(all);
    for (let t = 0; !(nodesOf(a) === 32 && b.disk.files.size === 32); t++) {
      if (t > 400) throw new Error("the discovery did not settle");
      await net.settle({ maxMessages: 1_000_000 });
      await Promise.all(all.map((d) => d.docs.settled()));
      await new Promise((r) => setTimeout(r, 20));
    }
    const reconciliations = vi.mocked(fileIndexModule.derivedFileIds).mock.calls.length;
    expect(reconciliations).toBeGreaterThanOrEqual(3);
    const counts = new Map<string, number>();
    for (const [u] of parse.mock.calls) counts.set(String(u), (counts.get(String(u)) ?? 0) + 1);
    const twice = [...counts].filter(([, n]) => n > 1);
    expect(twice, `urls parsed more than once over ${reconciliations} reconciliations`).toEqual([]);
  } finally {
    await shutdown(all);
  }
}, 60_000);
