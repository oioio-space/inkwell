// SPDX-License-Identifier: MPL-2.0
// Test-side reference for the extracted formats. Node crypto verifies signatures;
// the exported runner accepts any implementation, including browser implementations.
import { createHash } from "node:crypto";
import { ed25519 } from "@noble/curves/ed25519.js";
import { bytesToNumberLE, concatBytes } from "@noble/curves/utils.js";
import { sha512 } from "@noble/hashes/sha2.js";
import { ml_dsa65 } from "@noble/post-quantum/ml-dsa.js";
import { blobReference } from "./blobnode.reference";
import { fingerprintReference } from "./fingerprint.reference";
import type { Vector } from "./src/conformance";
import { decodeEnvelope, decodeLinks, decodeWant, encodeEnvelope, Kind } from "./src/envelope";
import { parseRepoMessage, type RepoMessage } from "./src/repo";
import { parseDocumentUrl, parseNodeUrl } from "./src/url";

const hex = (s = "") => Buffer.from(s, "hex");
const hash = (b: Uint8Array) => createHash("sha256").update(b).digest("hex");
function assert(ok: unknown, why = "invalid encoding"): asserts ok {
  if (!ok) throw new Error(why);
}
const equal = (a: Uint8Array, b: Uint8Array) => Buffer.from(a).equals(Buffer.from(b));
const p = (1n << 255n) - 19n;
const mod = (x: bigint) => ((x % p) + p) % p;
function pow(x: bigint, n: bigint): bigint {
  let r = 1n;
  for (; n; n >>= 1n, x = mod(x * x)) if (n & 1n) r = mod(r * x);
  return r;
}
const d = mod(-121665n * pow(121666n, p - 2n));
// Extended Edwards coordinates avoid modular inversions in the subgroup check.
type Point = [bigint, bigint, bigint, bigint];
function add([x, y, z, t]: Point, [u, v, w, q]: Point): Point {
  const a = mod((y - x) * (v - u)),
    b = mod((y + x) * (v + u));
  const c = mod(2n * d * t * q),
    e = b - a;
  const f = mod(2n * z * w - c),
    g = mod(2n * z * w + c),
    h = b + a;
  return [mod(e * f), mod(g * h), mod(f * g), mod(e * h)];
}
const validKeys = new Set<string>();
function keyValid(b: Buffer) {
  if (validKeys.has(b.toString("hex"))) return;
  assert(b.length === 32);
  const sign = b.readUInt8(31) >> 7;
  const y = BigInt(`0x${Buffer.from(b).reverse().toString("hex")}`) & ((1n << 255n) - 1n);
  assert(y < p);
  const xx = mod((y * y - 1n) * pow(d * y * y + 1n, p - 2n));
  let x = pow(xx, (p + 3n) / 8n);
  if (mod(x * x) !== xx) x = mod(x * pow(2n, (p - 1n) / 4n));
  assert(mod(x * x) === xx);
  assert(x !== 0n || sign === 0);
  if (Number(x & 1n) !== sign) x = p - x;
  assert(x !== 0n || y !== 1n);
  let a: Point = [x, y, 1n, mod(x * y)],
    r: Point = [0n, 1n, 1n, 0n];
  for (let n = (1n << 252n) + 27742317777372353535851937790883648493n; n; n >>= 1n, a = add(a, a))
    if (n & 1n) r = add(r, a);
  assert(r[2] !== 0n && r[0] === 0n && r[1] === r[2]);
  validKeys.add(b.toString("hex"));
}
// Strict Ed25519 verdict of spec §3.3: A is a valid prime-order key, S < L,
// and the encoding of [S]B − [k]A is byte-for-byte R (cofactorless, RFC 8032
// §5.1.7). @noble/curves (audited, https://github.com/paulmillr/noble-curves)
// exposes the strict `{ zip215: false }` branch, but its verify() checks the
// *cofactored* equation ([8][S]B = [8]R + [8][k]A). The protocol mandates the
// cofactorless equation with an encoding comparison, so we apply that rule
// with noble's audited point arithmetic instead.
const L = ed25519.Point.CURVE().n;
export function signature(pub: Buffer, msg: Buffer, sig: Buffer) {
  keyValid(pub);
  assert(sig.length === 64);
  const s = bytesToNumberLE(sig.subarray(32));
  assert(s < L, "signature S");
  const a = ed25519.Point.fromBytes(pub, false);
  const k = bytesToNumberLE(sha512(concatBytes(sig.subarray(0, 32), pub, msg))) % L;
  const expected = ed25519.Point.BASE.multiplyUnsafe(s).subtract(a.multiplyUnsafe(k)).toBytes();
  assert(equal(expected, sig.subarray(0, 32)), "signature");
}
// Composite ML-DSA-65 + Ed25519 of spec §3.5 (sigalg 2, RFC 10073 COMPSIG-MLDSA65-Ed25519-SHA512).
const compositeLabel = Buffer.from("COMPSIG-MLDSA65-Ed25519-SHA512");
const mldsaPublicBytes = 1952;
const mldsaSignatureBytes = 3309;
/** M' = Prefix || Label || len(ctx) || ctx || SHA-512(M) (spec §3.5, RFC 10073 §3.2). */
export function compositeMessage(ctx: Uint8Array, msg: Uint8Array): Buffer {
  assert(ctx.length <= 255, "composite ctx length");
  return Buffer.concat([
    Buffer.from("CompositeAlgorithmSignatures2025"),
    compositeLabel,
    Buffer.from([ctx.length]),
    ctx,
    sha512(msg),
  ]);
}
/** The exact verdict of spec §3.5 under the raw ctx: throws unless both halves verify. */
export function verifyComposite(pub: Buffer, ctx: Uint8Array, msg: Uint8Array, sig: Buffer) {
  assert(pub.length === mldsaPublicBytes + 32, "composite key length");
  assert(sig.length === mldsaSignatureBytes + 64, "composite signature length");
  const mp = compositeMessage(ctx, msg);
  assert(
    ml_dsa65.verify(sig.subarray(0, mldsaSignatureBytes), mp, pub.subarray(0, mldsaPublicBytes), {
      context: compositeLabel,
    }),
    "ML-DSA half",
  );
  signature(pub.subarray(mldsaPublicBytes), mp, sig.subarray(mldsaSignatureBytes));
}
class Reader {
  i = 0;
  constructor(readonly b: Buffer) {}
  take(n: number) {
    assert(n >= 0 && this.i + n <= this.b.length);
    const b = this.b.subarray(this.i, this.i + n);
    this.i += n;
    return b;
  }
  u8() {
    return this.take(1).readUInt8(0);
  }
  u16() {
    return this.take(2).readUInt16BE();
  }
  u32() {
    return this.take(4).readUInt32BE();
  }
  u64() {
    return this.take(8).readBigUInt64BE();
  }
  str(max: number) {
    const b = this.take(this.u16());
    assert(b.length <= max);
    return new TextDecoder("utf-8", { fatal: true }).decode(b);
  }
  done() {
    assert(this.i === this.b.length);
  }
}
function ordered(xs: string[]) {
  assert(xs.every((x, i) => i === 0 || (xs[i - 1] ?? "") < x));
}
interface Op {
  b: Buffer;
  h: string;
  kind: number;
  role: number;
  lamport: bigint;
  author: string;
  subject: string;
  prev: string[];
  body: Buffer;
  sig: Buffer;
  name: string;
  root: string;
  person: string;
  key: Buffer;
}
const maxOpV3 = 16384;
const maxParents = 64;
const boundKeyBytes = 1952;
const compositeBytes = 3373;
/** A member op of version 3 (spec §4.11.1): hybrid only, its sigalg read second, a composite signature last. */
function op(b: Buffer): Op {
  assert(b.length <= maxOpV3);
  const r = new Reader(b);
  assert(r.u8() === 3);
  assert(r.u8() === 2, "sigalg");
  const kind = r.u8(),
    role = r.u8(),
    lamport = r.u64(),
    author = r.take(32),
    subject = r.take(32),
    person = r.take(32).toString("hex");
  keyValid(author);
  keyValid(subject);
  const name = r.str(128),
    root = r.str(512);
  const hashes = () => {
    const n = r.u8();
    assert(n <= maxParents);
    const hs = Array.from({ length: n }, () => r.take(32).toString("hex"));
    ordered(hs);
    return hs;
  };
  const prev = hashes(),
    seen = hashes(),
    listing = hashes();
  const key = r.take(r.u16());
  const body = b.subarray(0, r.i),
    sig = r.take(compositeBytes);
  r.done();
  assert(kind >= 1 && kind <= 6);
  assert(key.length === (kind === 1 || kind === 2 ? boundKeyBytes : 0), "carried key");
  if (kind === 1)
    assert(
      equal(author, subject) &&
        role === 3 &&
        lamport === 0n &&
        !prev.length &&
        !seen.length &&
        !listing.length &&
        /^0+$/.test(person),
    );
  else {
    assert(root === "" && prev.length > 0 && lamport > 0n);
    if (kind === 2 || kind === 3) assert(role >= 1 && role <= 3);
    if (kind !== 2) assert(/^0+$/.test(person));
    if (kind >= 4) assert(role === 0 && name === "");
    if (kind >= 5) assert(!equal(author, subject));
  }
  return {
    b,
    h: hash(b),
    kind,
    role,
    lamport,
    author: author.toString("hex"),
    subject: subject.toString("hex"),
    prev,
    body,
    sig,
    name,
    root,
    person,
    key: Buffer.from(key),
  };
}
const domain = (d: string, b: Buffer) => Buffer.concat([Buffer.from(`inkwell/${d}/v1\0`), b]);
/** The composite signature of §4.11.2: ProjectID (zeros for a genesis) || body, domain trust-op, under bound || author. */
function verifyOp(o: Op, id: Buffer, bound: Buffer | undefined) {
  const key = o.kind === 1 ? o.key : bound;
  assert(key?.length === boundKeyBytes, "no bound key");
  verifyComposite(
    Buffer.concat([key, hex(o.author)]),
    Buffer.from("inkwell/trust-op/v2"),
    Buffer.concat([o.kind === 1 ? Buffer.alloc(32) : id, o.body]),
    o.sig,
  );
}
function bulk(b: Buffer) {
  const r = new Reader(b),
    kind = r.u8();
  r.take(32);
  if (kind === 1 || kind === 2) {
    const offset = r.u64(),
      n = r.u32();
    assert(n > 0 && n <= 1 << 20 && offset <= 1n << 40n && offset % 16384n === 0n);
    if (kind === 1) assert(n % 16384 === 0);
    else {
      const bao = r.take(b.length - r.i);
      assert(bao.length >= 8 + n && bao.length <= (1 << 20) + (16 << 10));
    }
  } else if (kind === 4) assert(r.u32() <= 60000);
  else assert(kind === 3);
  r.done();
}
type Member = { public_hex: string; role: number; suspended: boolean };
function fold(inputs: string[], id: Buffer) {
  const ops = inputs
    .map((x) => op(hex(x)))
    .sort((a, b) =>
      a.lamport < b.lamport ? -1 : a.lamport > b.lamport ? 1 : a.h.localeCompare(b.h),
    );
  const byHash = new Map(ops.map((o) => [o.h, o]));
  const ancestors = (o: Op): Set<string> => {
    const s = new Set<string>();
    const visit = (h: string) => {
      if (s.has(h)) return;
      s.add(h);
      for (const p of byHash.get(h)?.prev ?? []) visit(p);
    };
    for (const p of o.prev) visit(p);
    return s;
  };
  const past = new Map(ops.map((o) => [o.h, ancestors(o)]));
  const concurrent = (a: Op, b: Op) => !past.get(a.h)?.has(b.h) && !past.get(b.h)?.has(a.h);
  // Rule 4: of the concurrent role ops on one key by other keys, a lower level beats a higher: Remove < reader < writer < admin.
  const level = (o: Op) => (o.kind === 4 ? 0 : o.role);
  const roleOp = (o: Op) => o.kind <= 4 && o.author !== o.subject;

  /** The members and the standing ops of a set of ops closed under ancestors (the sweep of Go's fold.go). */
  const evaluate = (set: Op[]) => {
    const ranks = new Map<string, number>();
    for (const o of set)
      if ((o.kind === 1 || o.kind === 2) && !ranks.has(o.subject)) ranks.set(o.subject, ranks.size);
    let live = new Set(set.map((o) => o.h));
    // The ops that stood in the previous pass, less the cuts rule 2's exception lets a junior make on a senior: only
    // they compete under rule 4 (the first pass has nothing better to go by than liveness).
    let competing = new Set(live);
    for (let iteration = 0; iteration < 2 * set.length + 2; iteration++) {
      const members = new Map<string, Member>();
      const cuts: Op[] = [];
      const stood = new Set<string>();
      const exceptions = new Set<string>();
      for (const o of set) {
        if (!live.has(o.h)) continue;
        const author = members.get(o.author);
        if (o.kind !== 1 && author?.role !== 3) continue;
        if (
          roleOp(o) &&
          set.some(
            (j) =>
              j !== o &&
              competing.has(j.h) &&
              roleOp(j) &&
              j.subject === o.subject &&
              level(j) < level(o) &&
              concurrent(o, j),
          )
        )
          continue;
        const target = members.get(o.subject);
        const junior =
          (ranks.get(o.subject) ?? 0) < (ranks.get(o.author) ?? 0) && o.subject !== o.author;
        if (o.kind >= 3 && target?.role === 3 && junior) continue;
        if (
          (o.kind === 4 || (o.kind === 3 && o.role !== 3)) &&
          o.author === o.subject &&
          [...members.values()].filter((m) => m.role === 3).length === 1
        )
          continue;
        stood.add(o.h);
        if (o.kind >= 3 && junior) exceptions.add(o.h);
        if (o.kind === 1 || o.kind === 2)
          members.set(o.subject, { public_hex: o.subject, role: o.role, suspended: false });
        if (o.kind === 3 && target) target.role = o.role;
        if (o.kind === 4) {
          members.delete(o.subject);
          cuts.push(o);
        }
        if (o.kind === 5 && target) {
          target.suspended = true;
          cuts.push(o);
        }
        if (o.kind === 6 && target) target.suspended = false;
      }
      const next = new Set(
        set
          .filter(
            (o) =>
              !cuts.some(
                (c) =>
                  c.author !== c.subject &&
                  c.subject === o.author &&
                  o.kind !== 1 &&
                  !past.get(c.h)?.has(o.h) &&
                  !past.get(o.h)?.has(c.h),
              ),
          )
          .map((o) => o.h),
      );
      const nextCompeting = new Set([...stood].filter((h) => !exceptions.has(h)));
      const same = (a: Set<string>, b: Set<string>) =>
        a.size === b.size && [...a].every((h) => b.has(h));
      if (same(next, live) && same(nextCompeting, competing))
        return { members: [...members.values()], stood };
      live = next;
      competing = nextCompeting;
    }
    throw new Error("fold did not stabilize");
  };

  // K-1 (§4.11.3): an op is verified under the key bound to its author in its own past: the single key carried by the
  // author's admissions that stand there and that no standing Remove of the author follows.
  for (const o of ops) {
    if (o.kind === 1) {
      verifyOp(o, id, o.key);
      continue;
    }
    const inPast = ops.filter((x) => past.get(o.h)?.has(x.h));
    const { stood } = evaluate(inPast);
    const removes = inPast.filter((r) => r.kind === 4 && r.subject === o.author && stood.has(r.h));
    const keys = new Set(
      inPast
        .filter(
          (a) =>
            (a.kind === 1 || a.kind === 2) &&
            a.subject === o.author &&
            stood.has(a.h) &&
            !removes.some((r) => past.get(r.h)?.has(a.h)),
        )
        .map((a) => a.key.toString("hex")),
    );
    assert(keys.size === 1, "no single key bound to the author");
    verifyOp(o, id, hex([...keys][0]));
  }
  return evaluate(ops).members;
}
function repoFields(m: RepoMessage): Record<string, unknown> {
  const got: Record<string, unknown> = {
    type: m.type,
    senderId: m.senderId,
    targetId: m.targetId,
  };
  if (m.projectUrl !== undefined) got.projectUrl = m.projectUrl;
  if (m.documentId !== undefined) got.documentId = m.documentId;
  if (m.data !== undefined) got.data_len = m.data.length;
  if (m.have !== undefined) got.have = m.have;
  if (m.max !== undefined) got.max = m.max;
  if (m.changes !== undefined) got.changes = m.changes;
  if (m.last !== undefined) got.last = m.last;
  if (m.sessionId !== undefined) got.sessionId = m.sessionId;
  if (m.count !== undefined) got.count = m.count;
  return got;
}

interface VectorContext {
  from: string;
  me: string;
  admitted: string[];
  known?: boolean;
}

/** decoder `repo_message`: verdict, `expect.reason` of a refusal, `expect.undecided`, the fields of an accepted message. */
function repoReference(v: Vector, b: Buffer) {
  const c = v.context as VectorContext;
  const ctx = {
    from: c.from,
    me: c.me,
    admitted: (id: string) => c.admitted.includes(id),
    ...(c.known === undefined ? {} : { known: c.known }),
  };
  const r = parseRepoMessage(b, ctx);
  if (v.verdict === "ignore") {
    assert(r.kind === "ignored", "expected ignore");
    return;
  }
  if (v.verdict === "accept") {
    assert(
      r.kind === "message",
      `expected message, got ${r.kind === "invalid" ? r.reason : r.kind}`,
    );
    const got: Record<string, unknown> = { ...repoFields(r.message), undecided: r.undecided };
    for (const [key, want] of Object.entries(v.expect ?? {})) {
      assert(
        JSON.stringify(got[key]) === JSON.stringify(want),
        `expect ${key}: got ${JSON.stringify(got[key])}`,
      );
    }
    assert(r.undecided === (v.expect?.undecided === true), `undecided: got ${r.undecided}`);
    return;
  }
  assert(r.kind === "invalid", "expected rejection");
  const want = v.expect?.reason;
  assert(want === undefined || r.reason === want, `reason: got ${JSON.stringify(r.reason)}`);
}

/** decoder `document_url` (§9.2.4 DU-1, DU-2): the verdict, and the documentId of an accepted url. */
function documentUrlReference(v: Vector) {
  const { mode, url } = v.context as { mode: string; url: string };
  assert(mode === "strict" || mode === "node", `unknown document_url mode ${mode}`);
  const got = (mode === "strict" ? parseDocumentUrl : parseNodeUrl)(url);
  assert(
    (got !== undefined) === (v.verdict === "accept"),
    `document_url ${mode}: verdict ${v.verdict}`,
  );
  if (got !== undefined) {
    assert(got.documentId === v.expect?.document_id, `expect document_id: got ${got.documentId}`);
    assert(got.url === `automerge:${got.documentId}`, "the parsed url is not the bare url");
  }
}

function classicReference(v: Vector) {
  const b = hex(v.input_hex),
    e = v.expect ?? {};
  const id = hex(String((v.context as { project_hex?: string } | undefined)?.project_hex ?? ""));
  let accepted = true;
  try {
    switch (v.decoder) {
      case "bridge_envelope":
        {
          const env = decodeEnvelope(b);
          assert(equal(encodeEnvelope(env), b));
          if (env.kind === Kind.Links) {
            const ls = decodeLinks(env.payload);
            if (e.n !== undefined) assert(ls.length === e.n);
            if (e.peers !== undefined) {
              assert(JSON.stringify(ls.map((l) => l.peer)) === JSON.stringify(e.peers));
            }
          }
        }
        break;
      case "bridge_want_attest":
        {
          // Annex A.1, kind 18 (webview to Go): the peer to ask and the document.
          const env = decodeEnvelope(b);
          assert(env.kind === Kind.WantAttest && equal(encodeEnvelope(env), b));
          if (e.peer !== undefined) assert(env.peer === e.peer);
          if (e.doc !== undefined) assert(decodeWant(env.payload) === e.doc);
        }
        break;
      case "bulk":
        bulk(b);
        break;
      case "trust_sync": {
        const r = new Reader(b);
        const kind = r.u8(),
          n = r.u16();
        if (kind === 1) {
          assert(n <= 256);
          r.take(n * 32);
        } else {
          assert(kind === 2 && b.length <= 80 << 10);
          for (let i = 0; i < n; i++) op(r.take(r.u16()));
        }
        r.done();
        break;
      }
      case "public_key": {
        for (const k of (e.keys_hex as string[] | undefined) ?? [v.input_hex ?? ""]) {
          let valid = true;
          try {
            keyValid(hex(k));
          } catch {
            valid = false;
          }
          assert(valid === (v.verdict === "accept"), "public key verdict");
        }
        return;
      }
      case "peer_id": {
        let n = 0n;
        const s = String(e.peer_id);
        for (const c of s) {
          const digit = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz".indexOf(c);
          assert(digit >= 0);
          n = n * 58n + BigInt(digit);
        }
        let raw = n.toString(16);
        if (raw.length % 2) raw = `0${raw}`;
        const decoded = Buffer.concat([Buffer.alloc(s.match(/^1*/)?.[0].length ?? 0), hex(raw)]);
        assert(equal(decoded.subarray(0, 6), hex("002408011220")));
        keyValid(decoded.subarray(6));
        break;
      }
      case "composite_signature": {
        const c = (v.context ?? {}) as Record<string, string>;
        verifyComposite(hex(c.public_hex), hex(c.ctx_hex), hex(c.message_hex), b);
        break;
      }
      case "signature":
      case "signature+key":
      case undefined: {
        const pub = hex(String(e.public_hex));
        if (v.decoder === "signature+key") keyValid(pub);
        signature(
          pub,
          v.decoder === undefined
            ? domain(String(e.domain), hex(String(e.message_hex)))
            : hex(String(e.signed_bytes_hex ?? e.message_hex)),
          e.signature_hex === undefined ? b : hex(String(e.signature_hex)),
        );
        break;
      }
      case "trust_fold": {
        const got = fold(v.inputs_hex ?? [], id);
        assert(
          JSON.stringify(got) === JSON.stringify(e.members),
          `fold mismatch ${JSON.stringify(got)}`,
        );
        assert(
          JSON.stringify(fold([...(v.inputs_hex ?? [])].reverse(), id)) ===
            JSON.stringify(e.members),
        );
        break;
      }
      default:
        throw new Error(`unsupported: ${v.decoder}`);
    }
  } catch (error) {
    if (String(error).includes("unsupported:")) throw error;
    accepted = false;
    if (v.verdict === "accept") throw error;
  }
  assert(accepted === (v.verdict === "accept"), "verdict mismatch");
}

type Check = (v: Vector) => void;
const fromHexInput = (check: (v: Vector, b: Buffer) => void): Check => {
  return (v) => check(v, hex(v.input_hex));
};

/** The one decoder → check table of the corpus runner (FM1b4j-C1): a decoder of the corpus is here or in the ledger below. */
export const REFERENCE: Readonly<Record<string, Check>> = {
  repo_message: fromHexInput(repoReference),
  document_url: documentUrlReference,
  blob_content: blobReference,
  blob_node_id: blobReference,
  fingerprint_entry: fingerprintReference,
  fingerprint_indices: fingerprintReference,
  fingerprint_v2: fingerprintReference,
  fingerprint_wordlist: fingerprintReference,
  bridge_envelope: classicReference,
  bridge_want_attest: classicReference,
  bulk: classicReference,
  trust_sync: classicReference,
  public_key: classicReference,
  peer_id: classicReference,
  composite_signature: classicReference,
  signature: classicReference,
  "signature+key": classicReference,
  trust_fold: classicReference,
  // A case without `decoder` is a plain signature case.
  "": classicReference,
};

/**
 * Decoders of the corpus the TypeScript reference does not implement yet, each with the block that will (the
 * known-failure ledger: R1 fails on an entry that is implemented or gone from the corpus, and on a required decoder
 * that is neither here nor in the table above).
 */
export const PENDING_TS: { decoder: string; block: string }[] = [
  { decoder: "attestation_v2+verify", block: "FM1b-4j3" },
  { decoder: "trust_op_v3+verify", block: "FM1b-4j3" },
  { decoder: "trust_list", block: "FM1b-4j3" },
];

export function reference(v: Vector) {
  const check = REFERENCE[v.decoder ?? ""];
  if (check === undefined) throw new Error(`unsupported: ${v.decoder}`);
  check(v);
}
