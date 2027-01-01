// Command blobnode writes protocol/vectors/blobnode.json to stdout: the golden vectors of a blob
// node's `content` scalar (BN-1, BN-4, BN-9) and of its node id (BN-2), spec §4.10.2 (block FM1b-1).
// It derives every hash and id from the spec's text with @noble/hashes (BLAKE3), reading no file and
// importing no decoder, so the Go and TypeScript decoders are checked against bytes they did not
// produce: protocol/blob (Go) and @inkwell/protocol (TypeScript) run this corpus.
// Run from frontend: node ../protocol/cmd/repo-vectors/blobnode.mjs > ../protocol/vectors/blobnode.json
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

const require = createRequire(import.meta.url);
const frontend = fileURLToPath(new URL("../../../frontend/", import.meta.url));
const { blake3 } = await import(
  require.resolve("@noble/hashes/blake3.js", { paths: [`${frontend}packages/protocol`] })
);

const utf8 = new TextEncoder();
const hex = (b) => Buffer.from(b).toString("hex");
// The project id of the vectors: 32 bytes 0x00..0x1f (spec §6.1).
const PROJECT = Uint8Array.from({ length: 32 }, (_, i) => i);
const MAX_SAFE = Number.MAX_SAFE_INTEGER; // 2^53 - 1, the profile's integer ceiling (BN-1)
const FILE_LIMIT = 100 * 1024 * 1024; // blob.DefaultMaxFile (BN-4)

// The files of the vectors: "abc", the empty file, and 102 400 bytes with byte i = i mod 251.
const H3 = hex(blake3(utf8.encode("abc")));
const HE = hex(blake3(new Uint8Array(0)));
const H100K = hex(blake3(Uint8Array.from({ length: 102400 }, (_, i) => i % 251)));

/** BN-1: content = "blake3:" hash ":" size. */
const c = (hash, size) => `blake3:${hash}:${size}`;

/**
 * BN-2: BLAKE3("inkwell/blob-node/v1" ‖ ProjectID ‖ hash (32 bytes) ‖ size (u64 BE) ‖ path (UTF-8))[:16]; from rank 2
 * on (FO-1, §4.10.3), the domain is `…/v2` and the rank (u32 BE) stands before the path.
 */
function nodeId(project, hash, size, path, rank = 1) {
  const sizeBytes = new Uint8Array(8);
  new DataView(sizeBytes.buffer).setBigUint64(0, BigInt(size));
  const h = blake3.create({ dkLen: 16 });
  h.update(utf8.encode(rank === 1 ? "inkwell/blob-node/v1" : "inkwell/blob-node/v2"));
  h.update(project);
  h.update(Uint8Array.from(Buffer.from(hash, "hex")));
  h.update(sizeBytes);
  if (rank !== 1) {
    const rankBytes = new Uint8Array(4);
    new DataView(rankBytes.buffer).setUint32(0, rank);
    h.update(rankBytes);
  }
  h.update(utf8.encode(path));
  return hex(h.digest());
}

const base = { status: "proposed", enforce: "step-3" };

function content(id, description, kind, value, expect) {
  const context = kind === "absent" ? { kind } : { kind, content: value };
  return { id, ...base, description, decoder: "blob_content", context, verdict: expect.reason && !expect.fault ? "reject" : "accept", expect };
}

function nodeIdVector(id, description, input, reject) {
  const context = { project_id_hex: hex(PROJECT), ...input };
  const expect = reject
    ? { reason: `#blob-node-id-${reject}` }
    : { node_id: nodeId(PROJECT, input.hash_hex, input.size, input.path, input.rank) };
  return { id, ...base, description, decoder: "blob_node_id", context, verdict: reject ? "reject" : "accept", expect };
}

const vectors = [
  content("blob-content-abc", "BN-1 : « abc », 3 octets ; empreinte BLAKE3-256 en hexadécimal minuscule, taille décimale.", "scalar", c(H3, 3), { hash_hex: H3, size: 3 }),
  content("blob-content-empty", "BN-1 : le fichier vide, seule empreinte admise avec la taille 0.", "scalar", c(HE, 0), { hash_hex: HE, size: 0 }),
  content("blob-content-100k", "BN-1 : 102 400 octets, octet i = i mod 251 (motif des vecteurs BLAKE3), sept groupes Bao de 16 Kio.", "scalar", c(H100K, 102400), { hash_hex: H100K, size: 102400 }),
  content("blob-content-max-safe", "BN-1, BN-4 : taille 2^53 − 1, le plus grand entier du profil (§16.2) : bien formé ; au-delà de la borne de fichier (100 Mio, impl.), jamais demandé, listé « trop gros ». (Taille forgée pour ces octets, mais seul le réseau le prouve, BN-9.)", "scalar", c(H3, MAX_SAFE), { hash_hex: H3, size: MAX_SAFE, over_file_limit: true }),
  content("blob-content-file-limit", "BN-4 : taille 100 Mio exactement, la borne de fichier (impl. `blob.DefaultMaxFile`) : demandable.", "scalar", c(H3, FILE_LIMIT), { hash_hex: H3, size: FILE_LIMIT, over_file_limit: false }),
  content("blob-content-file-limit-plus-one", "BN-4 : 100 Mio + 1 : bien formé, jamais demandé, listé « trop gros ».", "scalar", c(H3, FILE_LIMIT + 1), { hash_hex: H3, size: FILE_LIMIT + 1, over_file_limit: true }),
  content("blob-content-upper-hex", "BN-4 : chiffres hexadécimaux majuscules.", "scalar", `blake3:${H3.toUpperCase()}:3`, { reason: "#blob-content-hash" }),
  content("blob-content-prefix-case", "BN-4 : préfixe en majuscules.", "scalar", `BLAKE3:${H3}:3`, { reason: "#blob-content-prefix" }),
  content("blob-content-prefix-other", "BN-4 : autre algorithme.", "scalar", `sha256:${H3}:3`, { reason: "#blob-content-prefix" }),
  content("blob-content-no-prefix", "BN-4 : préfixe absent.", "scalar", `${H3}:3`, { reason: "#blob-content-prefix" }),
  content("blob-content-hash-63", "BN-4 : 63 chiffres hexadécimaux.", "scalar", `blake3:${H3.slice(0, 63)}:3`, { reason: "#blob-content-hash" }),
  content("blob-content-hash-65", "BN-4 : 65 chiffres hexadécimaux.", "scalar", `blake3:${H3}0:3`, { reason: "#blob-content-hash" }),
  content("blob-content-hash-nonhex", "BN-4 : un chiffre non hexadécimal (`g`).", "scalar", `blake3:${H3.slice(0, 63)}g:3`, { reason: "#blob-content-hash" }),
  content("blob-content-no-size", "BN-4 : taille absente (pas de second `:`).", "scalar", `blake3:${H3}`, { reason: "#blob-content-form" }),
  content("blob-content-empty-size", "BN-4 : taille vide.", "scalar", `blake3:${H3}:`, { reason: "#blob-content-size" }),
  content("blob-content-extra-field", "BN-4 : un troisième `:`.", "scalar", `blake3:${H3}:3:x`, { reason: "#blob-content-form" }),
  content("blob-content-leading-zero", "BN-4 : zéro de tête.", "scalar", `blake3:${H3}:03`, { reason: "#blob-content-size" }),
  content("blob-content-plus", "BN-4 : signe `+`.", "scalar", `blake3:${H3}:+3`, { reason: "#blob-content-size" }),
  content("blob-content-minus", "BN-4 : taille négative.", "scalar", `blake3:${H3}:-1`, { reason: "#blob-content-size" }),
  content("blob-content-space", "BN-4 : espace avant la taille.", "scalar", `blake3:${H3}: 3`, { reason: "#blob-content-size" }),
  content("blob-content-trailing-space", "BN-4 : espace après la taille.", "scalar", `blake3:${H3}:3 `, { reason: "#blob-content-size" }),
  content("blob-content-decimal-point", "BN-4 : point décimal.", "scalar", `blake3:${H3}:3.0`, { reason: "#blob-content-size" }),
  content("blob-content-exponent", "BN-4 : exposant.", "scalar", `blake3:${H3}:3e0`, { reason: "#blob-content-size" }),
  content("blob-content-fullwidth-digit", "BN-4 : chiffre non ASCII (U+FF13, « ３ »).", "scalar", `blake3:${H3}:\uff13`, { reason: "#blob-content-size" }),
  content("blob-content-2p53", "BN-4 : 2^53, au-delà du plafond des entiers du profil.", "scalar", `blake3:${H3}:${2 ** 53}`, { reason: "#blob-content-size" }),
  content("blob-content-17-digits", "BN-4 : 17 chiffres.", "scalar", `blake3:${H3}:1${"0".repeat(16)}`, { reason: "#blob-content-size" }),
  content("blob-content-empty-string", "BN-4 : chaîne vide.", "scalar", "", { reason: "#blob-content-prefix" }),
  content("blob-content-number", "BN-4 : un nombre au lieu d'une chaîne.", "scalar", 3, { reason: "#blob-content-type" }),
  content("blob-content-null", "BN-4 : `null`.", "scalar", null, { reason: "#blob-content-type" }),
  content("blob-content-absent", "BN-4 : clé `content` absente (un nœud blob ne s'écrit jamais sans elle, BN-3).", "absent", undefined, { reason: "#blob-content-type" }),
  content("blob-content-text-object", "BN-4 : un texte Automerge (objet `Text`) aux mêmes caractères, au lieu d'un scalaire : refusé.", "text", c(H3, 3), { reason: "#blob-content-type" }),
  content("blob-content-empty-hash-nonzero", "BN-4, BN-9 : empreinte du fichier vide avec une taille non nulle : décodé (bien formé, le nœud garde son chemin), taille forgée sans réseau : faute du nœud (BN-9), rien n'est demandé ni écrit.", "scalar", c(HE, 1), { hash_hex: HE, size: 1, fault: "node", reason: "#blob-content-forged-size" }),
  content("blob-content-zero-size-nonempty", "BN-4, BN-9 : taille 0 avec une autre empreinte que celle du fichier vide : décodé, taille forgée sans réseau : faute du nœud (BN-9).", "scalar", c(H3, 0), { hash_hex: H3, size: 0, fault: "node", reason: "#blob-content-forged-size" }),
  nodeIdVector("blob-node-id-1", "BN-2 : BLAKE3(\"inkwell/blob-node/v1\" ‖ ProjectID ‖ empreinte ‖ taille u64 gros-boutiste ‖ chemin UTF-8)[:16].", { hash_hex: H3, size: 3, path: "images/logo.png" }, null),
  nodeIdVector("blob-node-id-other-path", "BN-2 : mêmes octets, autre chemin : autre nœud.", { hash_hex: H3, size: 3, path: "images/logo2.png" }, null),
  nodeIdVector("blob-node-id-other-size", "BN-2 : même empreinte, autre taille : autre nœud.", { hash_hex: H3, size: 4, path: "images/logo.png" }, null),
  nodeIdVector("blob-node-id-empty", "BN-2 : le fichier vide.", { hash_hex: HE, size: 0, path: "empty.bin" }, null),
  nodeIdVector("blob-node-id-utf8", "BN-2 : chemin non ASCII, encodé en UTF-8 tel quel, sans normalisation.", { hash_hex: H100K, size: 102400, path: "données/tableau.bin" }, null),
  nodeIdVector("blob-node-id-hash-63", "BN-2 : empreinte de 63 chiffres hexadécimaux : pas d'identifiant (les entrées sont celles d'un `content` décodé, BN-4).", { hash_hex: H3.slice(0, 63), size: 3, path: "images/logo.png" }, "hash"),
  nodeIdVector("blob-node-id-hash-upper", "BN-2 : empreinte en majuscules, que BN-4 refuse : pas d'identifiant.", { hash_hex: H3.toUpperCase(), size: 3, path: "images/logo.png" }, "hash"),
  nodeIdVector("blob-node-id-size-2p53", "BN-2 : taille 2^53, hors de la plage de BN-1 : pas d'identifiant.", { hash_hex: H3, size: 2 ** 53, path: "images/logo.png" }, "size"),
  nodeIdVector("blob-node-id-size-negative", "BN-2 : taille négative : pas d'identifiant (le u64 gros-boutiste n'est jamais un complément à deux).", { hash_hex: H3, size: -1, path: "images/logo.png" }, "size"),
  nodeIdVector("blob-node-id-project-31", "BN-2 : ProjectID de 31 octets : pas d'identifiant (les 32 octets sont lus sans longueur).", { project_id_hex: hex(PROJECT.slice(0, 31)), hash_hex: H3, size: 3, path: "images/logo.png" }, "project"),
  nodeIdVector("blob-node-id-path-empty", "BN-2 : chemin vide, que les règles de nom de Go refusent (`pathRefusal`) : pas d'identifiant.", { hash_hex: H3, size: 3, path: "" }, "path"),
  nodeIdVector("blob-node-id-rank-1", "FO-1 : rang 1 : la forme …/v1, l'identifiant de blob-node-id-1.", { hash_hex: H3, size: 3, path: "images/logo.png", rank: 1 }, null),
  nodeIdVector("blob-node-id-rank-2", "FO-1 : rang 2 : BLAKE3(\"inkwell/blob-node/v2\" ‖ ProjectID ‖ empreinte ‖ taille u64 ‖ rang u32 gros-boutiste ‖ chemin UTF-8)[:16].", { hash_hex: H3, size: 3, path: "images/logo.png", rank: 2 }, null),
  nodeIdVector("blob-node-id-rank-256", "FO-1 : rang 256 : l'ordre des octets du rang compte.", { hash_hex: H3, size: 3, path: "images/logo.png", rank: 256 }, null),
  nodeIdVector("blob-node-id-rank-10000", "FO-1, FO-3 : rang 10 000, la borne d'une recherche ; fichier vide, chemin non ASCII.", { hash_hex: HE, size: 0, path: "données/tableau.bin", rank: 10000 }, null),
  nodeIdVector("blob-node-id-rank-0", "FO-1 : rang 0 : pas d'identifiant.", { hash_hex: H3, size: 3, path: "images/logo.png", rank: 0 }, "rank"),
];

process.stdout.write(
  `${JSON.stringify(
    {
      spec: "inkwell protocol",
      spec_version: "2.0.0-draft.11",
      generator:
        "DRAFT (block FM1b-0, spec §4.10.2): hashes and node ids computed twice, with lukechampine.com/blake3 v1.5.3 (Go) and @noble/hashes 2.4.0 (Node), equal; FM1b-1 writes the generator (protocol/cmd/repo-vectors/blobnode.mjs) and the decoders blob_content and blob_node_id in Go and TypeScript, then moves this file to protocol/vectors/ with the same ids, verdicts and expectations",
      vectors,
    },
    null,
    2,
  )}\n`,
);
