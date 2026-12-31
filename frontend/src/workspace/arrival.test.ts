// @vitest-environment node
import { describe, expect, it } from "vitest";
import {
  type Arrival,
  arrivalBar,
  arrivalPaths,
  arrivalQuestion,
  arrivalRows,
  arrivalSync,
} from "./arrival";

// FM1c-1, the decision table of the arrival (design spec §4.16.1, AR-2 to AR-8): state of a path × its row × the
// status bar × the header. Pure: what Go says in, what the screen shows out.

const GIB = 2 ** 30;

function arrival(over: Partial<Arrival> = {}): Arrival {
  return {
    awaited: [],
    files: 40,
    stored: 12,
    bytes: 10_000_000,
    receivedBytes: 3_000_000,
    refused: [],
    sizeFaults: [],
    limit: 2 * GIB,
    needsConfirmation: false,
    ...over,
  };
}

/** An awaited file; its version is its own unless `hash` says two paths share one. */
const file = (
  path: string,
  state: Arrival["awaited"][number]["state"],
  held = 0,
  size = 1000,
  hash = path,
) => ({
  path,
  hash,
  size,
  held,
  state,
});

describe("rows (AR-5)", () => {
  it("FM1c1-T1 a file received or queued shows its percentage, the integer part; 100 only when all is here", () => {
    const rows = arrivalRows(
      arrival({
        awaited: [
          file("a.png", "receiving", 999),
          file("b.png", "queued"),
          file("c.png", "receiving", 1000),
        ],
      }),
    );
    expect(rows.get("a.png")).toEqual({ kind: "receiving", percent: 99 });
    expect(rows.get("b.png")).toEqual({ kind: "receiving", percent: 0 });
    expect(rows.get("c.png")).toEqual({ kind: "receiving", percent: 100 });
  });

  it("FM1c1-T2 waiting keeps the percentage it reached; failed, paused, too big and damaged each say so", () => {
    const rows = arrivalRows(
      arrival({
        awaited: [file("w.png", "waiting", 400), file("p.png", "paused"), file("f.png", "failed")],
        refused: ["big.mov"],
        sizeFaults: ["bad.pdf"],
      }),
    );
    expect(rows.get("w.png")).toEqual({ kind: "waiting", percent: 40 });
    expect(rows.get("p.png")).toEqual({ kind: "paused" });
    expect(rows.get("f.png")).toEqual({ kind: "failed" });
    expect(rows.get("big.mov")).toEqual({ kind: "refused" });
    expect(rows.get("bad.pdf")).toEqual({ kind: "damaged" });
  });

  it("FM1c1-T3 an awaited path with no file yet has a row; a listed one is not doubled", () => {
    expect(
      arrivalPaths(
        ["main.typ", "a.png"],
        arrival({ awaited: [file("a.png", "receiving"), file("b.png", "queued")] }),
      ),
    ).toEqual(["main.typ", "a.png", "b.png"]);
  });

  it("FM1c1-T11 AR-10 a refused or damaged file has a row, even with no file yet", () => {
    expect(
      arrivalPaths(["main.typ"], arrival({ refused: ["big.mov"], sizeFaults: ["bad.pdf"] })),
    ).toEqual(["main.typ", "big.mov", "bad.pdf"]);
  });
});

describe("status bar (AR-5)", () => {
  it("FM1c1-T4 receiving counts the versions here of the project's and the bytes Go says it received", () => {
    // Go counts each version once, stored or held: the page adds nothing to it.
    expect(
      arrivalBar(
        arrival({
          awaited: [file("a.png", "receiving", 200_000, 500_000)],
          receivedBytes: 3_200_000,
        }),
      ),
    ).toEqual({
      kind: "receiving",
      stored: 12,
      files: 40,
      bytes: 3_200_000,
    });
  });

  it("FM1c1-T5 all awaited files waiting: « En attente »; one still arriving keeps « Réception »", () => {
    expect(arrivalBar(arrival({ awaited: [file("a", "waiting"), file("b", "waiting")] }))).toEqual({
      kind: "waiting",
      count: 2,
    });
    expect(
      arrivalBar(arrival({ awaited: [file("a", "waiting"), file("b", "receiving")] }))?.kind,
    ).toBe("receiving");
  });

  it("FM1c1-T6 paused: the paths left, the missing bytes of each version once; nothing awaited: no item", () => {
    const awaited = [
      file("a", "paused", 0, 100),
      file("b", "paused", 100, 400, "v"),
      file("copy-of-b", "paused", 100, 400, "v"),
    ];
    expect(arrivalBar(arrival({ awaited, needsConfirmation: true }))).toEqual({
      kind: "paused",
      count: 3,
      bytes: 400,
    });
    expect(arrivalBar(arrival())).toBeUndefined();
    expect(arrivalBar(undefined)).toBeUndefined();
  });

  it("FM1c1-T13 a pause wins over receiving and waiting, alone or together", () => {
    const paused = file("p", "paused", 0, 100);
    for (const others of [
      [file("r", "receiving")],
      [file("w", "waiting")],
      [file("r", "receiving"), file("w", "waiting")],
    ]) {
      expect(
        arrivalBar(arrival({ awaited: [paused, ...others], needsConfirmation: true })),
      ).toEqual({ kind: "paused", count: 1, bytes: 100 });
    }
  });

  it("FM1c1-T14 a failed write wins over receiving and waiting, a pause over it", () => {
    const awaited = [file("f", "failed"), file("r", "receiving"), file("w", "waiting")];
    expect(arrivalBar(arrival({ awaited }))).toEqual({ kind: "failed" });
    expect(
      arrivalBar(arrival({ awaited: [...awaited, file("p", "paused")], needsConfirmation: true }))
        ?.kind,
    ).toBe("paused");
  });

  it("FM1c1-T12 AR-10 with nothing awaited, the files not received are counted; awaited ones come first", () => {
    const none = { refused: ["big.mov"], sizeFaults: ["bad.pdf"] };
    expect(arrivalBar(arrival(none))).toEqual({ kind: "notReceived", count: 2 });
    expect(arrivalBar(arrival({ ...none, awaited: [file("a", "receiving")] }))?.kind).toBe(
      "receiving",
    );
  });
});

describe("« Synchronisé » (AR-6)", () => {
  it("FM1c1-T7 never while a path is awaited, whatever its state", () => {
    for (const state of ["queued", "receiving", "waiting", "failed", "paused"] as const) {
      expect(arrivalSync("synced", arrival({ awaited: [file("a", state)] }), true)).toBe("behind");
    }
  });

  it("FM1c1-T8 not before Go's status answers the last tree sent; refused and damaged files do not hold it", () => {
    expect(arrivalSync("synced", arrival(), false)).toBe("behind");
    expect(arrivalSync("synced", undefined, true)).toBe("behind");
    expect(
      arrivalSync("synced", arrival({ refused: ["big.mov"], sizeFaults: ["bad.pdf"] }), true),
    ).toBe("synced");
    for (const other of ["offline", "checking", "behind", "sending"] as const) {
      expect(arrivalSync(other, arrival({ awaited: [file("a", "receiving")] }), true)).toBe(other);
    }
  });
});

describe("the quota question (AR-8)", () => {
  it("FM1c1-T9 asked while Go waits for the answer, with the limit", () => {
    const paused = arrival({
      needsConfirmation: true,
      awaited: [file("a", "paused", 100, 1000, "v"), file("b", "paused", 100, 1000, "v")],
    });
    expect(arrivalQuestion(paused, false)).toEqual({ limit: 2 * GIB });
  });

  it("FM1c1-T10 « Plus tard » hides it and leaves the files paused; no question without a wait", () => {
    const paused = arrival({ needsConfirmation: true, awaited: [file("a", "paused")] });
    expect(arrivalQuestion(paused, true)).toBeUndefined();
    expect(arrivalRows(paused).get("a")).toEqual({ kind: "paused" });
    expect(arrivalQuestion(arrival(), false)).toBeUndefined();
  });
});
