// @vitest-environment node
import { afterEach, expect, it } from "vitest";
import { FakeGoStore } from "./fakeStore";
import { GoStorageAdapter, RefusedError, StoreError } from "./GoStorageAdapter";
import { Refused, Status } from "./protocol";
import { encodeBlobInfo } from "./tree";

const adapters: GoStorageAdapter[] = [];
afterEach(() => {
  for (const a of adapters.splice(0)) a.close();
});

const hash = Uint8Array.from({ length: 32 }, (_, i) => i);

it("FM1b1-T8 BN-3 putBlob decodes the blob info and maps every refusal, quota included; setReferenced encodes the hashes", async () => {
  const go = new FakeGoStore();
  const a = new GoStorageAdapter(() => go.socket());
  adapters.push(a);
  // Taken: the hash and the size the answer carries.
  go.blobAnswers.set("img/ok.png", [Status.OK, encodeBlobInfo({ hash, size: 12345 })]);
  expect(await a.putBlob("img/ok.png")).toEqual({ ok: true, hash, size: 12345 });
  // Refused: each reason of Go's claim and the project's quota, told apart.
  for (const reason of ["owned", "optedOut", "retired", "inFlight", "quota"] as const) {
    go.blobAnswers.set(`r/${reason}`, [Status.Refused, Uint8Array.of(Refused[reason])]);
    expect(await a.putBlob(`r/${reason}`)).toEqual({ ok: false, reason });
  }
  // Over the limit of a blob: the limit Go gives, a u64.
  go.blobAnswers.set("big.png", [Status.TooLarge, Uint8Array.of(0, 0, 0, 0, 6, 64, 0, 0)]);
  expect(await a.putBlob("big.png")).toEqual({ ok: false, reason: "tooBig", limit: 104857600 });
  // The file is gone (Go's fs.ErrNotExist is NotFound), or changed while Go read it.
  expect(await a.putBlob("gone.png")).toEqual({ ok: false, reason: "absent" });
  go.blobAnswers.set("moved.png", [Status.EditedOutside, new Uint8Array()]);
  expect(await a.putBlob("moved.png")).toEqual({ ok: false, reason: "changed" });
  // A refusal that is no blob's (a settlement's), and any other failure, reject.
  go.blobAnswers.set("noclaim.png", [Status.Refused, Uint8Array.of(Refused.noClaim)]);
  await expect(a.putBlob("noclaim.png")).rejects.toBeInstanceOf(RefusedError);
  go.blobAnswers.set("err.png", [Status.Error, new TextEncoder().encode("boom")]);
  await expect(a.putBlob("err.png")).rejects.toBeInstanceOf(StoreError);
  // SetReferenced: the hashes, 32 bytes each, in order; the empty list too.
  const other = hash.map((x) => 255 - x);
  await a.setReferenced([hash, other]);
  expect(go.referenced).toEqual([hash, other]);
  await a.setReferenced([]);
  expect(go.referenced).toEqual([]);
});
