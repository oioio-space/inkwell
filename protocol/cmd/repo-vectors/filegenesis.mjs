// Command filegenesis writes protocol/vectors/filegenesis.json to stdout: the golden vectors of a
// text file's genesis (FILE-GENESIS-*, ADR 0047, spec §4.10.1) and of the index G (G-GENESIS-*,
// ADR 0030 §3). It derives every id from the spec's text, independently of the webview's code, which
// the vitest ED1-V1 and ED1-V2 check against these bytes.
// Run from frontend: pnpm run vectors:filegenesis > ../protocol/vectors/filegenesis.json
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

const require = createRequire(import.meta.url);
const frontend = fileURLToPath(new URL("../../../frontend/", import.meta.url));
const A = require(require.resolve("@automerge/automerge", { paths: [frontend] }));
const { blake3 } = await import(
  require.resolve("@noble/hashes/blake3.js", { paths: [`${frontend}packages/protocol`] })
);
const { interpretAsDocumentId } = await import(
  require.resolve("@automerge/automerge-repo", { paths: [frontend] })
);

const utf8 = new TextEncoder();
const hex = (b) => Buffer.from(b).toString("hex");
const derive = (domain, ...parts) => {
  const h = blake3.create({ dkLen: 16 });
  h.update(utf8.encode(domain));
  for (const p of parts) h.update(p);
  return h.digest();
};
// The project id of the vectors: 32 bytes 0x00..0x1f (spec §6.1: the hash of the trust genesis).
const PROJECT = Uint8Array.from({ length: 32 }, (_, i) => i);
const ROOT = "automerge:4NMNnkMhL8jXrdJ9jamS58PAVdXu";

function genesis(actor, build) {
  const doc = A.change(A.init({ actor }), { time: 0 }, build);
  const change = A.getLastLocalChange(doc);
  return { change, info: A.decodeChange(change) };
}

/** FO-1 (spec §4.10.3): `salt` is absent at rank 1, a rank in decimal, or 32 random lower-case hex digits. */
function file(path, text, salt) {
  const actor = hex(derive("inkwell/file-actor/v1", PROJECT));
  const { change, info } = genesis(actor, (d) => {
    d.text = text;
    d.origin = new A.ImmutableString(path);
    if (salt !== undefined) d.salt = new A.ImmutableString(salt);
  });
  const id = derive("inkwell/file/v1", PROJECT, Buffer.from(info.hash, "hex"));
  return {
    actor_hex: actor,
    change_hex: hex(change),
    change_hash: info.hash,
    document_id: interpretAsDocumentId(id),
    node_id: hex(derive("inkwell/file-node/v1", id)),
  };
}

/** FO-1: a folder's node id, `…/v1` at rank 1, then `…/v2` with the rank (u32 big-endian) before the path. */
function dirNode(path, rank) {
  if (rank === 1) return hex(derive("inkwell/dir-node/v1", PROJECT, utf8.encode(path)));
  const r = new Uint8Array(4);
  new DataView(r.buffer).setUint32(0, rank);
  return hex(derive("inkwell/dir-node/v2", PROJECT, r, utf8.encode(path)));
}

const ctx = (extra) => ({ project_id_hex: hex(PROJECT), ...extra });
const vectors = [
  {
    id: "FILE-GENESIS-1",
    status: "proposed",
    enforce: "step-8",
    description:
      "Genèse d'un fichier texte (ED-1) : une modification de l'acteur aF, seq 1, startOp 1, time 0, deps [], qui pose text et origin ; documentId et nœud dérivés de son empreinte.",
    decoder: "file_genesis",
    context: ctx({ path: "data.csv", text: "a,b\n1,2\n" }),
    verdict: "accept",
    expect: {
      ...file("data.csv", "a,b\n1,2\n"),
      dir_node_id: hex(derive("inkwell/dir-node/v1", PROJECT, utf8.encode("tables"))),
      dir_path: "tables",
    },
  },
  {
    id: "FILE-GENESIS-2",
    status: "proposed",
    enforce: "step-8",
    description: "Genèse d'un fichier vide : text est un texte vide.",
    decoder: "file_genesis",
    context: ctx({ path: "empty.txt", text: "" }),
    verdict: "accept",
    expect: file("empty.txt", ""),
  },
  {
    id: "FILE-GENESIS-3",
    status: "proposed",
    enforce: "step-8",
    description:
      "Deux chemins, même contenu : deux genèses (origin diffère), donc deux documents et deux nœuds.",
    decoder: "file_genesis",
    context: ctx({ path: "b.md", text: "x\n", other_path: "a.md" }),
    verdict: "accept",
    expect: { ...file("b.md", "x\n"), other: file("a.md", "x\n") },
  },
  {
    id: "FILE-GENESIS-4",
    status: "proposed",
    enforce: "step-8",
    description:
      "FO-1 : le fichier de FILE-GENESIS-1 au rang 2, puis au rang 257 (la borne de FO-3) : salt après origin, en décimal ; un autre document et un autre nœud à chaque rang.",
    decoder: "file_genesis",
    context: ctx({ path: "data.csv", text: "a,b\n1,2\n", salt: "2", other_salt: "257" }),
    verdict: "accept",
    expect: {
      ...file("data.csv", "a,b\n1,2\n", "2"),
      other: file("data.csv", "a,b\n1,2\n", "257"),
    },
  },
  {
    id: "FILE-GENESIS-5",
    status: "proposed",
    enforce: "step-8",
    description:
      "FO-1 : un fichier créé, salé par 128 bits tirés au hasard (ici fixés) : salt de 32 chiffres hexadécimaux minuscules ; deux tirages, deux documents.",
    decoder: "file_genesis",
    context: ctx({
      path: "notes.typ",
      text: "",
      salt: "00112233445566778899aabbccddeeff",
      other_salt: "ffeeddccbbaa99887766554433221100",
    }),
    verdict: "accept",
    expect: {
      ...file("notes.typ", "", "00112233445566778899aabbccddeeff"),
      other: file("notes.typ", "", "ffeeddccbbaa99887766554433221100"),
    },
  },
  {
    id: "FILE-GENESIS-6",
    status: "proposed",
    enforce: "step-8",
    description:
      "FO-1 : au rang 1, la clé salt est absente : les octets de FILE-GENESIS-2. Une genèse qui écrirait « 1 » (other) est un autre document, que personne n'écrit et que tout lecteur admet (ED-5).",
    decoder: "file_genesis",
    context: ctx({ path: "empty.txt", text: "", rank: 1, other_salt: "1" }),
    verdict: "accept",
    expect: { ...file("empty.txt", ""), other: file("empty.txt", "", "1") },
  },
  {
    id: "DIR-NODE-1",
    status: "proposed",
    enforce: "step-8",
    description:
      "FO-1 : identifiant d'un dossier par rang : 1 donne la forme …/v1, les suivants la forme …/v2 avec le rang en u32 gros-boutiste avant le chemin (UTF-8, sans normalisation).",
    decoder: "dir_node_id",
    context: ctx({ paths: ["tables", "données/été"], ranks: [1, 2, 3, 256, 10000] }),
    verdict: "accept",
    expect: {
      node_ids: Object.fromEntries(
        ["tables", "données/été"].map((path) => [
          path,
          [1, 2, 3, 256, 10000].map((rank) => dirNode(path, rank)),
        ]),
      ),
    },
  },
  (() => {
    const actor = hex(derive("inkwell/index-actor/v1", PROJECT));
    const main = hex(derive("inkwell/main-node/v1", utf8.encode(ROOT)));
    const { change, info } = genesis(actor, (d) => {
      d.schema = 1;
      d.nodes = {
        [main]: {
          type: new A.ImmutableString("text"),
          name: new A.ImmutableString("main.typ"),
          parent: null,
          url: new A.ImmutableString(ROOT),
        },
      };
      d.packages = {};
    });
    return {
      id: "G-GENESIS-1",
      status: "proposed",
      enforce: "step-8",
      description:
        "Genèse de l'index G (ADR 0030 §3) : acteur a0, schema 1, nodes avec le nœud main.typ vers la racine, packages ; documentId dérivé de son empreinte.",
      decoder: "index_genesis",
      context: ctx({ root_url: ROOT }),
      verdict: "accept",
      expect: {
        actor_hex: actor,
        change_hex: hex(change),
        change_hash: info.hash,
        document_id: interpretAsDocumentId(
          derive("inkwell/index/v1", Buffer.from(info.hash, "hex")),
        ),
        main_node_id: main,
      },
    };
  })(),
];

process.stdout.write(
  `${JSON.stringify(
    {
      spec: "inkwell protocol",
      spec_version: "2.0.0-draft.11",
      generator: "protocol/cmd/repo-vectors/filegenesis.mjs (@automerge/automerge 3.5.0, @noble/hashes 2.4.0)",
      vectors,
    },
    null,
    2,
  )}\n`,
);
