// Command docurl writes protocol/vectors/docurl.json to stdout: the document-URL grammar of spec §9.2.4
// (DU-1 strict, DU-2 node), read from the spec's text alone with node:crypto and its own base58, independently of
// bs58check (the TS owner) and of Go (protocol.ParseDocumentURL). main.cjs imports its check and its urls for the
// handshake vectors of repo.json.
// Run from frontend: pnpm run vectors:docurl > ../protocol/vectors/docurl.json
import { createHash } from "node:crypto";

const ALPHABET = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz";
const PREFIX = "automerge:";
const MIN_URL = 31, MAX_URL = 38, MAX_NODE_URL = 160, ID_BYTES = 16, HEAD_BYTES = 32;

const sha256d = (b) => createHash("sha256").update(createHash("sha256").update(b).digest()).digest();

/** Base58 (Bitcoin alphabet) of b, each leading zero byte a "1". */
export function encode58(b) {
  let x = 0n;
  for (const byte of b) x = (x << 8n) | BigInt(byte);
  let s = "";
  while (x > 0n) {
    s = ALPHABET[Number(x % 58n)] + s;
    x /= 58n;
  }
  for (const byte of b) {
    if (byte !== 0) break;
    s = `1${s}`;
  }
  return s;
}

/** Bytes of a base58 string, or undefined outside the alphabet. */
export function decode58(s) {
  let x = 0n;
  for (const c of s) {
    const i = ALPHABET.indexOf(c);
    if (i < 0) return undefined;
    x = x * 58n + BigInt(i);
  }
  const body = [];
  while (x > 0n) {
    body.unshift(Number(x & 0xffn));
    x >>= 8n;
  }
  let zeros = 0;
  while (zeros < s.length && s[zeros] === "1") zeros++;
  return Buffer.from([...new Array(zeros).fill(0), ...body]);
}

/** base58check of p: p then the first four bytes of SHA-256(SHA-256(p)). */
export const check58 = (p) => encode58(Buffer.concat([Buffer.from(p), sha256d(p).subarray(0, 4)]));

/** Whether s is the base58check of exactly size bytes. */
export function isCheck58(s, size) {
  if (s === "") return false;
  const b = decode58(s);
  return b !== undefined && b.length === size + 4 && sha256d(b.subarray(0, size)).subarray(0, 4).equals(b.subarray(size));
}

/** DU-1: the documentId of a document URL, or undefined. */
export function strictId(u) {
  if (typeof u !== "string" || u.length < MIN_URL || u.length > MAX_URL || !u.startsWith(PREFIX)) return undefined;
  const id = u.slice(PREFIX.length);
  return isCheck58(id, ID_BYTES) ? id : undefined;
}

/** DU-2: the documentId of a node URL (heads checked, then ignored), or undefined. */
export function nodeId(u) {
  if (typeof u !== "string" || u.length > MAX_NODE_URL) return undefined;
  const at = u.indexOf("#");
  const id = strictId(at < 0 ? u : u.slice(0, at));
  if (id === undefined || at < 0 || at === u.length - 1) return id;
  return u.slice(at + 1).split("|").every((h) => isCheck58(h, HEAD_BYTES)) ? id : undefined;
}

const bytes = (n, f) => Buffer.from(Array.from({ length: n }, (_, i) => f(i)));
const digest = (label) => createHash("sha256").update(`inkwell/docurl-vectors/${label}`).digest();
const url = (p) => PREFIX + check58(p);

/** The arrive vector's root (repo.json), a typical 16-byte id. */
export const TYPICAL = "automerge:2j9knpCseyhnK8izDmLpGP5WMdZQ";
const H1 = check58(digest("head-1")), H2 = check58(digest("head-2")), H3 = check58(digest("head-3"));
const badChecksum = (() => {
  const raw = decode58(TYPICAL.slice(PREFIX.length));
  raw[19] ^= 0x01;
  return PREFIX + encode58(raw);
})();
const badHead = (() => {
  const raw = decode58(H1);
  raw[35] ^= 0x01;
  return encode58(raw);
})();

/** Each case: id, mode, url, intended verdict, description (spec text in French, like the other vectors). */
export const CASES = [
  ["docurl-min", "strict", url(bytes(16, (i) => (i === 15 ? 1 : 0))), "accept", "Le plus court : 15 octets nuls puis 0x01, 31 caractères (DU-1)."],
  ["docurl-zero", "strict", url(bytes(16, () => 0)), "accept", "Identifiant tout nul : 32 caractères (DU-1)."],
  ["docurl-max", "strict", url(bytes(16, () => 0xff)), "accept", "16 × 0xff : le plus long, 38 caractères (DU-1)."],
  ["docurl-typical", "strict", TYPICAL, "accept", "La racine du vecteur arrive de repo.json (DU-1)."],
  ["docurl-heads", "strict", `${TYPICAL}#${H1}`, "reject", "Une tête après # : refusé là où une URL de document est exigée (DU-2)."],
  ["docurl-empty-heads", "strict", `${TYPICAL}#`, "reject", "# sans tête : refusé là où une URL de document est exigée (DU-2)."],
  ["docurl-bad-checksum", "strict", badChecksum, "reject", "Somme de contrôle fausse (dernier octet inversé) : refusé (DU-1)."],
  ["docurl-15-bytes", "strict", url(digest("15").subarray(0, 15)), "reject", "bs58check de 15 octets : refusé (DU-1, exactement 16)."],
  ["docurl-17-bytes", "strict", url(digest("17").subarray(0, 17)), "reject", "bs58check de 17 octets : refusé (DU-1, exactement 16)."],
  ["docurl-empty-payload", "strict", url(Buffer.alloc(0)), "reject", "bs58check de 0 octet (valide pour automerge-repo) : refusé (DU-1)."],
  ["docurl-long-id", "strict", url(Buffer.concat([digest("47a"), digest("47b")]).subarray(0, 47)), "reject", "bs58check de 47 octets (69 caractères) : refusé (DU-1)."],
  ["docurl-not-base58", "strict", `${TYPICAL.slice(0, 20)}0${TYPICAL.slice(21)}`, "reject", "Un « 0 », hors de l'alphabet base58 : refusé (DU-1)."],
  ["docurl-prefix-case", "strict", `Automerge:${TYPICAL.slice(PREFIX.length)}`, "reject", "Préfixe « Automerge: » : refusé (DU-1, préfixe exact)."],
  ["docurl-no-prefix", "strict", TYPICAL.slice(PREFIX.length), "reject", "Identifiant sans préfixe : refusé (DU-1)."],
  ["docurl-trailing-space", "strict", `${TYPICAL} `, "reject", "Espace final : refusé (DU-1, rien d'autre)."],
  ["docurl-path", "strict", `${TYPICAL}/text`, "reject", "Chemin « /text » (forme d'automerge-repo 2.6) : refusé (DU-1)."],
  ["nodeurl-bare", "node", TYPICAL, "accept", "URL de nœud sans tête (DU-2)."],
  ["nodeurl-one-head", "node", `${TYPICAL}#${H1}`, "accept", "URL de nœud à une tête, la forme d'ED1-K5b (DU-2)."],
  ["nodeurl-two-heads", "node", `${TYPICAL}#${H1}|${H2}`, "accept", "URL de nœud à deux têtes séparées par | (DU-2)."],
  ["nodeurl-empty-heads", "node", `${TYPICAL}#`, "accept", "URL de nœud suivie de # et d'aucune tête (DU-2)."],
  ["nodeurl-bad-head-checksum", "node", `${TYPICAL}#${badHead}`, "reject", "Tête de 36 octets à la somme de contrôle fausse : ignoré (DU-2)."],
  ["nodeurl-head-31-bytes", "node", `${TYPICAL}#${check58(digest("head-31").subarray(0, 31))}`, "reject", "Tête de 31 octets : ignoré (DU-2, 32 octets)."],
  ["nodeurl-over-160", "node", `${TYPICAL}#${H1}|${H2}|${H3}`, "reject", "Trois têtes valides, plus de 160 caractères : ignoré (DU-2)."],
  ["nodeurl-long-head", "node", `${TYPICAL}#${"z".repeat(4000)}`, "reject", "# suivi de 4 000 « z » : ignoré sans décodage (DU-2, longueur d'abord)."],
  ["nodeurl-bad-id", "node", `${badChecksum}#${H1}`, "reject", "Tête valide, identifiant à la somme de contrôle fausse : ignoré (DU-2)."],
  ["nodeurl-17-bytes", "node", url(digest("17").subarray(0, 17)), "reject", "Identifiant de 17 octets : ignoré (DU-2)."],
  ["nodeurl-empty-head", "node", `${TYPICAL}#${H1}||${H2}`, "reject", "Tête vide entre deux têtes valides : ignoré (DU-2)."],
];

/** The urls of the same-named docurl cases, by id. */
export const URLS = Object.fromEntries(CASES.map(([id, , u]) => [id, u]));

function vectors() {
  return CASES.map(([id, mode, u, intended, description]) => {
    const got = (mode === "strict" ? strictId : nodeId)(u);
    if ((got !== undefined) !== (intended === "accept")) throw new Error(`${id}: DU gives ${got === undefined ? "reject" : "accept"}`);
    return {
      id,
      status: "proposed",
      enforce: "step-3",
      description,
      decoder: "document_url",
      context: { mode, url: u },
      verdict: intended,
      expect: got === undefined ? { reason: "not a DU-1 or DU-2 url" } : { document_id: got },
    };
  });
}

if (import.meta.main) {
  process.stdout.write(
    `${JSON.stringify({ spec: "inkwell protocol", spec_version: "2.0.0-draft.11", generator: "protocol/cmd/repo-vectors/docurl.mjs (node:crypto, own base58)", vectors: vectors() }, null, 2)}\n`,
  );
}
