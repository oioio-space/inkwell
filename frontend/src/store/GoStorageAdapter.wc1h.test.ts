// @vitest-environment node
import { generateAutomergeUrl, parseAutomergeUrl } from "@automerge/automerge-repo";
import { afterEach, expect, it, vi } from "vitest";
import { FakeGoStore } from "./fakeStore";
import { GoStorageAdapter, StoreError, StreamClosedError } from "./GoStorageAdapter";
import { Status } from "./protocol";

// WC1h, H2 (plan docs/plans/2026-12-21-wc1h-retry-after-resume.md § 5; WindowClose.tla, StaleDecided): a close hold
// still awaits every write in flight (pendingWrites), and a rejection fails it, except one: a document save of D
// (a Save at [D, "incremental" | "snapshot", …], the keys of automerge-repo's StorageSubsystem) is superseded once a
// save of D started after it has succeeded, the retry's own flush of D. saveDoc moves D's saved heads only after a
// write succeeds, so that later save wrote everything the failed one held. A superseded rejection is excused and
// logged (console.warn, its error name only); every other rejection (another document, a sync state, a blob, a sync
// point, an outbox record) still fails the wait. While the later save of D is still in flight, the failure is neither
// excused nor reported: the wait follows the later save, and its outcome decides (it succeeds: excused; it fails: the
// wait fails).
//
// Freeze guard: gates/WC1h.toml runs these cases with WC1H_SPEC=1, and the implementation removes the guard
// (criterion guards). On main pendingWrites fails on any rejection, so the excused cases are red and the others pass.
const WC1H_SPEC = process.env.WC1H_SPEC === "1";

const adapters: GoStorageAdapter[] = [];
afterEach(() => {
  vi.restoreAllMocks();
  for (const a of adapters.splice(0)) a.close();
});

const docId = () => parseAutomergeUrl(generateAutomergeUrl()).documentId;
const chunk = new Uint8Array([1]);
const diskFull: [Status, Uint8Array] = [Status.Error, new TextEncoder().encode("disk full")];

/** An adapter whose stream is open. */
async function opened() {
  const go = new FakeGoStore();
  const a = new GoStorageAdapter(() => go.socket());
  adapters.push(a);
  await a.load(["doc", "snapshot", "h"]);
  return { go, a };
}

/**
 * A write Go reads but never answers: `go.held` drops it, and only a stream drop settles it (rejected). Wrapped, so
 * that awaiting this helper does not await the write.
 */
async function held(go: FakeGoStore, write: () => Promise<unknown>) {
  const reads = go.log.length;
  go.held = true;
  const settled = write();
  settled.catch(() => {}); // each case reads its outcome where it matters
  await vi.waitFor(() => expect(go.log.length).toBeGreaterThan(reads));
  go.held = false;
  return { settled };
}

/**
 * A write Go reads and keeps (`go.parking`) until the case answers it (`go.answerParked`, oldest first), so that it can
 * succeed or fail while the other writes are still in flight. Wrapped, as {@link held} is.
 */
async function parked(go: FakeGoStore, write: () => Promise<unknown>) {
  const before = go.parked;
  go.parking = true;
  const settled = write();
  settled.catch(() => {});
  await vi.waitFor(() => expect(go.parked).toBeGreaterThan(before));
  go.parking = false;
  return { settled };
}

/** Whether `p` has settled once every task queued so far has run. */
async function settledYet(p: Promise<unknown>) {
  let settled = false;
  p.then(
    () => (settled = true),
    () => (settled = true),
  );
  await new Promise((r) => setTimeout(r, 0));
  return settled;
}

it.runIf(WC1H_SPEC)("a retry's wait does not fail on a superseded save", async () => {
  // The interleaving of the model's counterexample (WindowCloseStaleHoldFails), on the real adapter: attempt 1's save
  // of D is in flight when attempt 2's hold starts its wait, then attempt 2's flush saves D again and succeeds, then
  // the stream drops and attempt 1's save fails.
  const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
  const { go, a } = await opened();
  const d = docId();
  const { settled: stale } = await held(go, () => a.save([d, "incremental", "h1"], chunk));
  const retry = a.pendingWrites();
  await a.save([d, "incremental", "h2"], chunk);
  go.dropConnections();
  await expect(stale).rejects.toThrow();
  await expect(retry).resolves.toBeUndefined();
  expect(warn).toHaveBeenCalledOnce();
});

it.runIf(WC1H_SPEC)(
  "a superseded save's rejection is excused and logged by its error name only",
  async () => {
    // Superseded by a compaction (a snapshot of D) this time; the log names the failure, never the key or the document.
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const { go, a } = await opened();
    const d = docId();
    const { settled: stale } = await held(go, () => a.save([d, "incremental", "h1"], chunk));
    const retry = a.pendingWrites();
    await a.save([d, "snapshot", "h2"], chunk);
    go.dropConnections();
    await expect(stale).rejects.toThrow();
    await expect(retry).resolves.toBeUndefined();
    expect(warn).toHaveBeenCalledOnce();
    const logged = warn.mock.calls[0]?.map(String).join(" ") ?? "";
    expect(logged).toContain("superseded");
    expect(logged).toContain("StreamClosedError");
    expect(logged).not.toContain(d);
    expect(logged).not.toContain("h1");
  },
);

it.runIf(WC1H_SPEC)(
  "an unrelated document's save rejecting during the retry still fails it",
  async () => {
    const { go, a } = await opened();
    const { settled: other } = await held(go, () => a.save([docId(), "incremental", "h1"], chunk));
    const retry = a.pendingWrites();
    await a.save([docId(), "incremental", "h2"], chunk);
    go.dropConnections();
    await expect(other).rejects.toThrow();
    await expect(retry).rejects.toBeInstanceOf(StreamClosedError);
  },
);

it.runIf(WC1H_SPEC)("a write that is not a document save still fails the retry", async () => {
  const d = docId();
  const writes: [string, (a: GoStorageAdapter) => Promise<unknown>][] = [
    ["a blob", (a) => a.putBlob("img/a.png")],
    ["a sync point", (a) => a.setSyncPoint("main.typ", "p")],
    ["the sync state of the saved document", (a) => a.save([d, "sync-state", "peer"], chunk)],
    ["an outbox record", (a) => a.save(["inkwell-fm1b4b-kept", d], chunk)],
  ];
  for (const [what, write] of writes) {
    const { go, a } = await opened();
    const { settled } = await held(go, () => write(a));
    const retry = a.pendingWrites();
    await a.save([d, "incremental", "h2"], chunk);
    go.dropConnections();
    await expect(settled, what).rejects.toThrow();
    await expect(retry, what).rejects.toBeInstanceOf(StreamClosedError);
  }
});

// The first save of D fails while the retry's own save of D is still in flight (WindowClose.tla, StaleDecided): the
// wait neither excuses nor reports the failure yet, and the later save's outcome decides. A rule that decides at once
// fails the first case: failing unless a later save has already succeeded settles the wait early, excusing logs
// before the later save has succeeded. A rule that excuses whatever the later save's outcome fails the second.
it.runIf(WC1H_SPEC)(
  "a retry waits for a later save in flight, then resolves once it succeeds",
  async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const { go, a } = await opened();
    const d = docId();
    const { settled: stale } = await parked(go, () => a.save([d, "incremental", "h1"], chunk));
    const retry = a.pendingWrites();
    const { settled: later } = await parked(go, () => a.save([d, "incremental", "h2"], chunk));
    go.answerParked(diskFull);
    await expect(stale).rejects.toBeInstanceOf(StoreError);
    expect(await settledYet(retry)).toBe(false);
    expect(warn).not.toHaveBeenCalled();
    go.answerParked();
    await expect(later).resolves.toBeUndefined();
    await expect(retry).resolves.toBeUndefined();
    expect(warn).toHaveBeenCalledOnce();
  },
);

it.runIf(WC1H_SPEC)(
  "a retry waits for a later save in flight, then fails once it fails",
  async () => {
    const { go, a } = await opened();
    const d = docId();
    const { settled: stale } = await parked(go, () => a.save([d, "incremental", "h1"], chunk));
    const retry = a.pendingWrites();
    const { settled: later } = await parked(go, () => a.save([d, "incremental", "h2"], chunk));
    go.answerParked(diskFull);
    await expect(stale).rejects.toBeInstanceOf(StoreError);
    expect(await settledYet(retry)).toBe(false);
    go.answerParked(diskFull);
    await expect(later).rejects.toBeInstanceOf(StoreError);
    await expect(retry).rejects.toBeInstanceOf(StoreError);
  },
);
