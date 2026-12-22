import { expect, it, vi } from "vitest";
import { ClosePage } from "./closePage";

it("confirms an empty cut before workspace startup without waiting on presence", async () => {
  const save = vi.fn(async () => false);
  const goodbye = vi.fn();
  const restore = vi.fn();
  const send = vi.fn();
  const page = new ClosePage({ save, goodbye, restore, describe: () => ({}) });

  page.receive({ close: "prepare", attempt: 1 }, send);
  await Promise.resolve();

  expect(send.mock.calls).toEqual([[{ close: "empty", attempt: 1 }]]);
  expect(goodbye).not.toHaveBeenCalled();
  expect(restore).not.toHaveBeenCalled();
  page.receive({ close: "abort", attempt: 1 }, send);
  expect(restore).toHaveBeenCalledOnce();
});

// WC1h's freeze guard: gates/WC1h.toml runs this case with WC1H_SPEC=1, and the implementation removes the guard
// (criterion guards), so that main stays green while the page does not report its error name yet.
const WC1H_SPEC = process.env.WC1H_SPEC === "1";

it.runIf(WC1H_SPEC)("a failed save reports its error name", async () => {
  const failedReply = async (thrown: unknown) => {
    const send = vi.fn();
    const page = new ClosePage({
      save: async () => {
        throw thrown;
      },
      goodbye: vi.fn(),
      restore: vi.fn(),
      describe: () => ({ reason: "disk-full" }),
    });
    page.receive({ close: "prepare", attempt: 1 }, send);
    await vi.waitFor(() => expect(send).toHaveBeenCalledOnce());
    return send.mock.calls[0]?.[0];
  };
  const named = (name: string) => Object.assign(new Error("save failed"), { name });

  // The name of the thrown error crosses the local bridge, so the coordinator's evidence can name it (plan WC1h § 5).
  expect(await failedReply(named("QuotaExceededError"))).toEqual({
    close: "failed",
    attempt: 1,
    reason: "disk-full",
    error: "QuotaExceededError",
  });
  // Only a name: anything outside ^[A-Za-z]{1,64}$ (a message, a path, a long string) is dropped, as is a non-error.
  for (const thrown of [
    named("Quota exceeded: /home/x"),
    named("A".repeat(65)),
    named(""),
    "QuotaExceededError",
  ]) {
    expect(await failedReply(thrown)).toEqual({ close: "failed", attempt: 1, reason: "disk-full" });
  }
  // The wait that rejected (plan WC1h § 5, H2): one of the page's three, as awaitCloseWaits tags it; any other is dropped.
  const tagged = Object.assign(named("QuotaExceededError"), { closeWait: "writes" });
  expect(await failedReply(tagged)).toEqual({
    close: "failed",
    attempt: 1,
    reason: "disk-full",
    error: "QuotaExceededError",
    wait: "writes",
  });
  for (const closeWait of ["/home/x/main.typ", "buffers", "", 1]) {
    expect(await failedReply(Object.assign(named("QuotaExceededError"), { closeWait }))).toEqual({
      close: "failed",
      attempt: 1,
      reason: "disk-full",
      error: "QuotaExceededError",
    });
  }
});

it.runIf(WC1H_SPEC)("a close wait's rejection names the wait", async () => {
  // Loaded here, so that main's suite, which runs without WC1H_SPEC, does not need the export before its code.
  const { awaitCloseWaits } = (await import("./closePage")) as unknown as {
    awaitCloseWaits: (
      waits: Record<"flush" | "writes" | "projection", Promise<unknown> | undefined>,
      pending?: Set<string>,
    ) => Promise<void>;
  };
  // All settled: it resolves, and the pending names are gone.
  const pending = new Set<string>();
  await expect(
    awaitCloseWaits(
      { flush: Promise.resolve(), writes: undefined, projection: Promise.resolve() },
      pending,
    ),
  ).resolves.toBeUndefined();
  expect([...pending]).toEqual([]);

  // A wait that rejects (the store refused one of this hold's writes): the same error, tagged with that wait's name,
  // while the waits still open stay named.
  let rejectWrites: (error: unknown) => void = () => {};
  const writes = new Promise<void>((_, reject) => {
    rejectWrites = reject;
  });
  const failure = Object.assign(new Error("quota"), { name: "QuotaExceededError" });
  const open = new Promise<void>(() => {});
  const waiting = awaitCloseWaits({ flush: Promise.resolve(), writes, projection: open }, pending);
  await vi.waitFor(() => expect([...pending].sort()).toEqual(["projection", "writes"]));
  rejectWrites(failure);
  const thrown = await waiting.then(
    () => undefined,
    (error: unknown) => error,
  );
  expect(thrown).toBe(failure);
  expect(thrown).toMatchObject({ name: "QuotaExceededError", closeWait: "writes" });
  expect([...pending]).toEqual(["projection"]);

  // A rejection that is not an object is passed on as it is.
  await expect(
    awaitCloseWaits({ flush: Promise.reject("gone"), writes: undefined, projection: undefined }),
  ).rejects.toBe("gone");
});

it.runIf(WC1H_SPEC)(
  "a hold's failure after its abort is logged under its own attempt",
  async () => {
    // H2 (plan WC1h § 5): attempt 1's save still settles after attempt 2 replaced it. Its failure never reaches the
    // coordinator as a reply (attempt 2's barrier is not attempt 1's), but it is not lost either: it is logged under
    // attempt 1, by error name only.
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    try {
      let failFirst: (error: unknown) => void = () => {};
      const first = new Promise<boolean>((_, reject) => {
        failFirst = reject;
      });
      const save = vi
        .fn()
        .mockReturnValueOnce(first)
        .mockReturnValueOnce(new Promise<boolean>(() => {}));
      const send = vi.fn();
      const page = new ClosePage({
        save,
        goodbye: vi.fn(),
        restore: vi.fn(),
        describe: () => ({}),
      });
      page.receive({ close: "prepare", attempt: 1 }, send);
      page.receive({ close: "prepare", attempt: 2 }, send);
      failFirst(
        Object.assign(new Error("Quota exceeded: /home/x/main.typ"), { name: "StreamClosedError" }),
      );
      await vi.waitFor(() => expect(warn).toHaveBeenCalledOnce());
      const logged = warn.mock.calls[0]?.map(String).join(" ") ?? "";
      expect(logged).toContain("attempt 1");
      expect(logged).toContain("StreamClosedError");
      expect(logged).not.toContain("/home/x");
      expect(send).not.toHaveBeenCalled();
    } finally {
      warn.mockRestore();
    }
  },
);
