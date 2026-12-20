// @vitest-environment node
// FM1b-4f4 (spec §9.2.4 DU-1 to DU-4): the app's readers of a peer-written or root url call the owner. A1, A2: the
// handshake's projectUrl is read as the reference reads it; R1: rootOf and documentOf are the owner's parsers; R2: a
// string never reaches setRoot.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { type BinaryDocumentId, stringifyAutomergeUrl } from "@automerge/automerge-repo";
import {
  type CBORValue,
  decodeRepoMessage,
  encodeCBOR,
  parseDocumentUrl,
  parseNodeUrl,
  type Vector,
} from "@inkwell/protocol";
import fc from "fast-check";
import { expect, it } from "vitest";
import { type Handshake, parsePeerMessage } from "./admission";
import { type AdmittedSet, documentOf, rootOf } from "./scope";

const dir = fileURLToPath(new URL("../../../protocol/vectors/", import.meta.url));
const read = (file: string): Vector[] => JSON.parse(readFileSync(`${dir}/${file}`, "utf8")).vectors;
const docurl = read("docurl.json").filter((v) => v.decoder === "document_url");
const handshakes = read("repo.json").filter(
  (v) =>
    v.decoder === "repo_message" &&
    (v.id === "arrive" || v.id === "welcome" || v.id.startsWith("project-url-")),
);
const urlOf = (v: Vector) => (v.context as { url: string }).url;

for (const v of handshakes) {
  it(`FM1b4f4-A1 ${v.id}`, () => {
    const ctx = v.context as { from: string; me: string; admitted: string[] };
    const got = parsePeerMessage(Buffer.from(String(v.input_hex), "hex"), {
      from: ctx.from,
      me: ctx.me,
      announced: true,
      admitted: new Set(ctx.admitted),
    });
    expect(got !== undefined, `verdict ${v.verdict}`).toBe(v.verdict === "accept");
    if (got) expect((got.message as Handshake).projectUrl).toBe(v.expect?.projectUrl);
  });
}

const FROM = "12D3KooWQK1wnefoLrcVHbbnf5tLzbopUd3K3bFAoJpA7YJgL5pV";
const ME = "12D3KooWDwTirQce1RRKnasT5fPVFgzXCy6SiRgSwrwPGLC7zE91";
/** base58check of b, as automerge-repo writes an id. */
const encodeId = (b: Uint8Array) =>
  stringifyAutomergeUrl(b as BinaryDocumentId).slice("automerge:".length);
const ALPHABET = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz";
/** A projectUrl: a DU-1 url or a near miss (size, checksum, heads, prefix), or any string. */
const projectUrl = fc.oneof(
  fc
    .tuple(
      fc.integer({ min: 0, max: 48 }).chain((n) => fc.uint8Array({ minLength: n, maxLength: n })),
      fc.constantFrom("", "#", "/text", " "),
      fc.option(fc.tuple(fc.nat(), fc.constantFrom(...ALPHABET)), { nil: undefined }),
    )
    .map(([b, tail, flip]) => {
      let id = encodeId(b);
      if (flip) {
        const at = flip[0] % id.length;
        id = id.slice(0, at) + flip[1] + id.slice(at + 1);
      }
      return `automerge:${id}${tail}`;
    }),
  fc.uint8Array({ minLength: 16, maxLength: 16 }).map((b) => `automerge:${encodeId(b)}`),
  fc.string({ maxLength: 90 }),
  fc.constantFrom(...docurl.map(urlOf)),
);

for (const seed of [1, 2, 3, 4, 5, 6]) {
  it(`FM1b4f4-A2 parsePeerMessage accepts an arrive exactly when decodeRepoMessage does — seed ${seed}`, () => {
    fc.assert(
      fc.property(fc.option(projectUrl, { nil: undefined }), (url) => {
        const bytes = encodeCBOR({
          type: "arrive",
          senderId: FROM,
          targetId: ME,
          peerMetadata: {},
          ...(url === undefined ? {} : { projectUrl: url }),
        } as CBORValue);
        let reference: string | undefined | null = null; // null: refused
        try {
          const r = decodeRepoMessage(bytes, { from: FROM, me: ME, admitted: () => false });
          if (r.kind === "message") reference = r.message.projectUrl;
        } catch {
          reference = null;
        }
        const got = parsePeerMessage(bytes, {
          from: FROM,
          me: ME,
          announced: true,
          admitted: new Set(),
        });
        const app = got === undefined ? null : (got.message as Handshake).projectUrl;
        return app === reference;
      }),
      { seed, numRuns: 1_000 },
    );
  }, 30_000);
}

it("FM1b4f4-R1 rootOf and documentOf give the owner's answers on every docurl.json url", () => {
  for (const v of docurl) {
    const url = urlOf(v);
    const strict = parseDocumentUrl(url);
    const root = rootOf(url);
    expect(root?.url, v.id).toBe(strict?.url);
    expect(root?.id, v.id).toBe(strict?.documentId);
    expect(documentOf(url)?.id, v.id).toBe(parseNodeUrl(url)?.documentId);
  }
  // ED1-K5b's form: a node url with one head names its bare url's document.
  const [withHead] = docurl.filter((v) => v.id === "nodeurl-one-head").map(urlOf);
  const bare = withHead?.split("#")[0];
  expect(withHead && documentOf(withHead)?.id).toBe(bare && rootOf(bare)?.id);
  expect(documentOf(withHead)).toBeDefined();
});

it("FM1b4f4-R2 setRoot takes a RootRef that only rootOf builds; rootOf refuses every strict reject", () => {
  // Checked by svelte-check, never run: a string is not a RootRef.
  const typeOnly = (set: AdmittedSet) => {
    // @ts-expect-error a string never reaches setRoot (FM1b-4f4 plan §3.3)
    set.setRoot("automerge:2j9knpCseyhnK8izDmLpGP5WMdZQ");
  };
  expect(typeOnly).toBeTypeOf("function");
  const rejects = docurl.filter((v) => (v.context as { mode: string }).mode === "strict");
  expect(rejects.length).toBeGreaterThan(0);
  for (const v of rejects) {
    expect(rootOf(urlOf(v)) !== undefined, v.id).toBe(v.verdict === "accept");
  }
});
