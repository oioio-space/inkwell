// @vitest-environment node
import { generateAutomergeUrl, parseAutomergeUrl } from "@automerge/automerge-repo";
import { afterEach, expect, it, vi } from "vitest";
import { FakeGoStore } from "../store/fakeStore";
import { GoStorageAdapter, StreamClosedError } from "../store/GoStorageAdapter";
import { Status } from "../store/protocol";
import { awaitCloseWaits, holdWaits } from "./closePage";

// WC1h, the failed reply's wait (plan docs/plans/2026-12-21-wc1h-retry-after-resume.md): `writes` holds the writes
// already in flight when the hold starts, never the hold's own saves, so that the evidence tells a stale write's
// failure (H2, wait "writes") from a failure of the hold's own save (wait "flush"). Started after the flush, `writes`
// also awaits the hold's own save of D, and its failure is named by whichever wait rejects first.

const adapters: GoStorageAdapter[] = [];
afterEach(() => {
  vi.restoreAllMocks();
  for (const a of adapters.splice(0)) a.close();
});

const docId = () => parseAutomergeUrl(generateAutomergeUrl()).documentId;
const chunk = new Uint8Array([1]);
const diskFull: [Status, Uint8Array] = [Status.Error, new TextEncoder().encode("disk full")];

async function opened() {
  const go = new FakeGoStore();
  const a = new GoStorageAdapter(() => go.socket());
  adapters.push(a);
  await a.load(["doc", "snapshot", "h"]);
  return { go, a };
}

it("a failure of the hold's own save is named by flush, not writes", async () => {
  const { go, a } = await opened();
  const d = docId();
  go.parking = true;
  const waits = holdWaits(
    () => a.pendingWrites(),
    () => a.save([d, "incremental", "h1"], chunk),
    () => undefined,
  );
  const failed = awaitCloseWaits(waits);
  failed.catch(() => {});
  await vi.waitFor(() => expect(go.parked).toBe(1));
  go.parking = false;
  go.answerParked(diskFull);
  await expect(failed).rejects.toMatchObject({ closeWait: "flush" });
  await expect(waits.writes).resolves.toBeUndefined();
});

it("a stale write's failure alone is named by writes", async () => {
  const { go, a } = await opened();
  const reads = go.log.length;
  go.held = true;
  const stale = a.save([docId(), "incremental", "h1"], chunk);
  stale.catch(() => {});
  await vi.waitFor(() => expect(go.log.length).toBeGreaterThan(reads));
  go.held = false;
  const waits = holdWaits(
    () => a.pendingWrites(),
    () => a.save([docId(), "incremental", "h2"], chunk),
    () => undefined,
  );
  const failed = awaitCloseWaits(waits);
  failed.catch(() => {});
  await expect(waits.flush).resolves.toBeUndefined();
  go.dropConnections();
  await expect(failed).rejects.toMatchObject({ closeWait: "writes" });
  await expect(failed).rejects.toBeInstanceOf(StreamClosedError);
});
