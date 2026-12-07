// SPDX-License-Identifier: MPL-2.0
// Generator of protocol/vectors/fingerprint.json (spec §8.9.6 « Mise en mots », §8.9.8), written from the spec text
// with node:crypto only (OpenSSL: SHA-256, Argon2id, Ed25519, ML-DSA-65), independently of the Go code it checks.
//
//   node protocol/cmd/fingerprint-vectors/main.mjs internal/identity/wordlist/en.txt > protocol/vectors/fingerprint.json
//
// Needs Node >= 24.7 (crypto.argon2Sync) on OpenSSL >= 3.5 (ML-DSA); the output is deterministic.
import crypto from "node:crypto";
import fs from "node:fs";

const EN_SHA256 = "2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda"; // bip-0039/english.txt
const DOMAIN = "inkwell/fingerprint/v2";
const SALT = "inkwell-fp-v2";
const ENFORCE = "step-3";

const listPath = process.argv[2];
if (!listPath) {
  console.error("usage: node main.mjs ENGLISH_WORDLIST > fingerprint.json");
  process.exit(2);
}
const listBytes = fs.readFileSync(listPath);
const listSha = crypto.createHash("sha256").update(listBytes).digest("hex");
if (listSha !== EN_SHA256) {
  console.error(`${listPath}: SHA-256 ${listSha}, want the BIP-39 English list ${EN_SHA256}`);
  process.exit(1);
}
const words = listBytes.toString("utf8").split("\n").filter((w) => w !== "");
if (words.length !== 2048) throw new Error(`${words.length} words`);

const hex = (b) => Buffer.from(b).toString("hex");
const ed25519Public = (seed) => {
  const der = Buffer.concat([Buffer.from("302e020100300506032b657004220420", "hex"), seed]);
  const priv = crypto.createPrivateKey({ key: der, format: "der", type: "pkcs8" });
  return crypto.createPublicKey(priv).export({ format: "der", type: "spki" }).subarray(-32);
};
const mldsa65Public = (seed) => {
  // PKCS#8 seed-only form (draft-ietf-lamps-dilithium-certificates): OID 2.16.840.1.101.3.4.3.18, [0] seed.
  const der = Buffer.concat([Buffer.from("3034020100300b0609608648016503040312042280" + "20", "hex"), seed]);
  const priv = crypto.createPrivateKey({ key: der, format: "der", type: "pkcs8" });
  const spki = crypto.createPublicKey(priv).export({ format: "der", type: "spki" });
  return spki.subarray(-1952);
};
const indices = (tag) => {
  const v = tag.readBigUInt64BE(0) >> 20n; // the 44 most significant bits
  return [0, 1, 2, 3].map((k) => Number((v >> BigInt(11 * (3 - k))) & 0x7ffn));
};
const derive = (id, key) => {
  const d = crypto.createHash("sha256").update(DOMAIN).update(id).update(key).digest();
  const t = crypto.argon2Sync("argon2id", {
    message: d, nonce: Buffer.from(SALT), parallelism: 1, tagLength: 8, memory: 65536, passes: 1,
  });
  const idx = indices(t);
  return { digest_hex: hex(d), tag_hex: hex(t), indices: idx, words_en: idx.map((i) => words[i]) };
};

const id0 = ed25519Public(Buffer.from([...Array(32).keys()]));
const id9 = ed25519Public(Buffer.alloc(32, 9));
const k5a = Buffer.alloc(1952, 0x5a);
const k5b = Buffer.from(k5a);
k5b[1951] = 0x5b;
const kml = mldsa65Public(Buffer.alloc(32, 7));

const v2 = (id, description, idBytes, key) => ({
  id, status: "proposed", enforce: ENFORCE, description, decoder: "fingerprint_v2",
  input_hex: hex(Buffer.concat([idBytes, key])), verdict: "accept", expect: derive(idBytes, key),
});
const ix = (id, description, tagHex) => ({
  id, status: "proposed", enforce: ENFORCE, description, decoder: "fingerprint_indices",
  input_hex: tagHex, verdict: "accept", expect: { indices: indices(Buffer.from(tagHex, "hex")) },
});

const vectors = [
  v2("fp-golden", "Identité de la graine 00…1f, clé 1952 × 0x5a : la dérivation entière du §8.9.6.", id0, k5a),
  v2("fp-key-last-byte", "Même identité, dernier octet de la clé changé : la clé entière est dans le condensé.", id0, k5b),
  v2("fp-id-other", "Autre identité (graine 09×32), même clé : l'identité est dans le condensé.", id9, k5a),
  v2("fp-real-keys", "Clé ML-DSA-65 réelle (graine 07×32, forme PKCS#8 réduite à la graine), identité de la graine 09×32.", id9, kml),
  ix("ix-zero", "Tout à zéro : les indices 0.", "0000000000000000"),
  ix("ix-ones", "Tout à un : l'indice 2047 quatre fois (masque de 11 bits).", "ffffffffffffffff"),
  ix("ix-msb", "Bit de poids fort seul : premier mot 1024 (gros-boutiste, premier mot en tête).", "8000000000000000"),
  ix("ix-second", "Bit 52 : deuxième mot 1024 (décalage par mot).", "0010000000000000"),
  ix("ix-lsb44", "Bit 20, le plus faible des 44 : quatrième mot 1.", "0000000000100000"),
  ix("ix-below", "Les 20 bits faibles ne comptent pas.", "00000000000fffff"),
  {
    id: "wl-en", status: "proposed", enforce: ENFORCE, decoder: "fingerprint_wordlist",
    description: "La liste anglaise de BIP-39, telle quelle (ASCII) : la seule de la comparaison (W103).",
    context: { lang: "en" }, verdict: "accept",
    expect: { sha256_hex: listSha, count: words.length, samples: { 0: words[0], 1: words[1], 1024: words[1024], 2047: words[2047] } },
  },
];

process.stdout.write(`${JSON.stringify({
  spec: "inkwell protocol",
  spec_version: "2.0.0-draft.11",
  generator: "protocol/cmd/fingerprint-vectors/main.mjs (node:crypto, OpenSSL; written from spec §8.9.6, independent of the Go code)",
  vectors,
}, null, 2)}\n`);
