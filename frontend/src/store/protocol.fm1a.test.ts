import { describe, expect, it } from "vitest";
import vectors from "../../../internal/bridge/testdata/storestream_fm1a.json";
import {
  decodeBlobState,
  decodeBlobsHeld,
  decodePendingClaims,
  decodeRefused,
  decodeRequest,
  decodeResponse,
  decodeStoredSize,
  encodeAdoptInPlace,
  encodeBlobsHeld,
  encodeClaimedDoc,
  encodeClaimText,
  encodePutBlob,
  encodeRequest,
  encodeResponse,
  encodeReviveBlob,
  encodeSetOptOut,
  encodeSettle,
  encodeWriteBack,
  Op,
  ProtocolError,
  type Refused,
  Status,
} from "./protocol";

const hex = (b: Uint8Array) => Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
const unhex = (s: string) => Uint8Array.from(s.match(/../g) ?? [], (h) => Number.parseInt(h, 16));
const text = new TextDecoder();

type Vector = {
  name: string;
  type: "request" | "response";
  id: number;
  op?: keyof typeof Op;
  key?: string[];
  status?: keyof typeof Status;
  dataHex?: string;
  payloadHex?: string;
  wireHex: string;
  decoded?: Record<string, unknown>;
};

describe("FM1a store protocol vectors (shared with Go)", () => {
  for (const v of (vectors as { vectors: Vector[] }).vectors) {
    it(v.name, () => {
      if (v.type === "request") {
        const req = {
          id: v.id,
          op: Op[v.op as keyof typeof Op],
          key: v.key as string[],
          data: unhex(v.dataHex as string),
        };
        expect(hex(encodeRequest(req))).toBe(v.wireHex);
        expect(decodeRequest(unhex(v.wireHex))).toEqual(req);
        const d = v.decoded ?? {};
        // The data builders the adapter uses produce the vector's data.
        if (v.op === "ClaimText")
          expect(
            hex(
              encodeClaimText(
                unhex(d.pointHex as string),
                unhex(d.sumHex as string),
                d.doc as string,
                d.free as boolean,
              ),
            ),
          ).toBe(v.dataHex);
        else if (v.op === "AdoptInPlace")
          expect(
            hex(
              encodeAdoptInPlace(
                unhex(d.pointHex as string),
                unhex(d.sumHex as string),
                unhex(d.asideSumHex as string),
                d.doc as string,
                d.aside as string,
              ),
            ),
          ).toBe(v.dataHex);
        else if (v.op === "MarkNodeWritten")
          expect(hex(encodeClaimedDoc(d.doc as string))).toBe(v.dataHex);
        else if (v.op === "SettleClaim")
          expect(
            hex(
              encodeSettle(
                (["attested", "released", "retired"] as const)[
                  (d.outcome as number) - 1
                ] as "attested",
                d.doc as string,
              ),
            ),
          ).toBe(v.dataHex);
        else if (v.op === "PutBlob" && "node" in d)
          expect(hex(encodePutBlob(d.node as string, d.baseHex as string | undefined))).toBe(
            v.dataHex,
          );
        else if (v.op === "SetOptOut")
          expect(hex(encodeSetOptOut(d.set as boolean, d.folder as boolean))).toBe(v.dataHex);
        else if (v.op === "ReviveBlob")
          expect(hex(encodeReviveBlob(d.hashHex as string))).toBe(v.dataHex);
        else if (v.op === "BlobsHeld") {
          const count = d.count as number;
          const hashes = (v.dataHex as string).slice(4).match(/.{64}/g) ?? [];
          expect(hashes).toHaveLength(count);
          expect(hex(encodeBlobsHeld(hashes))).toBe(v.dataHex);
        } else if (v.op === "WriteBack")
          expect(
            hex(
              encodeWriteBack(
                /^0+$/.test(d.sumHex as string) ? undefined : unhex(d.sumHex as string),
                new TextEncoder().encode(d.text as string),
              ),
            ),
          ).toBe(v.dataHex);
      } else {
        const resp = {
          id: v.id,
          status: Status[v.status as keyof typeof Status],
          payload: unhex(v.payloadHex as string),
        };
        expect(hex(encodeResponse(resp))).toBe(v.wireHex);
        expect(decodeResponse(unhex(v.wireHex))).toEqual(resp);
        const d = v.decoded ?? {};
        if (v.status === "Refused")
          expect(decodeRefused(resp.payload)).toBe(reasons[d.reason as number]);
        if (v.decoded && "claims" in v.decoded)
          expect(decodePendingClaims(resp.payload)).toEqual(d.claims);
        if (v.op === "ReviveBlob" && v.status === "OK")
          expect(decodeStoredSize(resp.payload)).toBe(d.size);
        if (v.op === "BlobsHeld" && v.status === "OK") {
          const held = d.held as boolean[];
          expect(decodeBlobsHeld(resp.payload, held.length)).toEqual(held);
        }
        if (v.op === "BlobState" && v.status === "OK")
          expect(decodeBlobState(resp.payload)).toEqual({
            state: (["none", "absent", "visible", "held", "unsafe", "edited"] as const)[
              d.state as number
            ],
            sum: unhex(d.sumHex as string),
            ...(d.baseHex ? { base: unhex(d.baseHex as string) } : {}),
          });
      }
    });
  }

  it("a frame of Go's own statuses past Displaced is refused, a Refused payload must be one known byte", () => {
    expect(() => decodeResponse(Uint8Array.of(0, 0, 0, 1, 13))).toThrow(ProtocolError);
    expect(() => decodeRefused(Uint8Array.of())).toThrow(ProtocolError);
    expect(() => decodeRefused(Uint8Array.of(9))).toThrow(ProtocolError);
    expect(() => decodePendingClaims(Uint8Array.of(0, 0, 0, 1))).toThrow(ProtocolError);
    expect(() => encodeClaimedDoc("")).toThrow(ProtocolError);
    expect(() => encodeClaimedDoc("x".repeat(129))).toThrow(ProtocolError);
    expect(text.decode(encodeClaimedDoc("d1"))).toBe("d1");
    const sum = new Uint8Array(32);
    expect(() => encodeAdoptInPlace(Uint8Array.of(1), sum, sum, "d", "")).toThrow(ProtocolError);
    expect(() => encodeAdoptInPlace(Uint8Array.of(), sum, sum, "d", "b.md")).toThrow(ProtocolError);
    expect(() =>
      encodeAdoptInPlace(Uint8Array.of(1), sum, new Uint8Array(31), "d", "b.md"),
    ).toThrow(ProtocolError);
    expect(() => encodeAdoptInPlace(Uint8Array.of(1), sum, sum, "", "b.md")).toThrow(ProtocolError);
  });
});

const reasons: Record<number, Refused> = {
  1: "owned",
  2: "optedOut",
  3: "retired",
  4: "inFlight",
  5: "shared",
  6: "noClaim",
  7: "quota",
  8: "undo",
};
