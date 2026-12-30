import { describe, expect, it } from "vitest";
import vectors from "../../../internal/bridge/testdata/fm1a5_wire.json";
import { t } from "../i18n";
import * as files from "./files";
import * as protocol from "./protocol";

// FM1a5 (docs/plans/2026-12-30-fm1a5-folder-rule-resync.md, « The wire »): the webview's side of the vectors
// Go's TestFM1A5FileListWire, TestFM1A5LiftPlanWire and TestFM1A5LiftPreviewData read.

const unhex = (s: string) => Uint8Array.from(s.match(/../g) ?? [], (b) => Number.parseInt(b, 16));

interface Plan {
  folder: string;
  freed: string[];
}
const wire = files as unknown as {
  decodeLiftPlan(b: Uint8Array): Plan;
  encodeLiftPlan(p: Plan): Uint8Array;
};

/** The vectors' entries as the decoder gives them: a mark that is not set is absent. */
const listed = vectors.filelist.files.map((f) => ({
  main: false,
  owned: false,
  optOut: false,
  ...f,
}));

describe("FM1a5 wire", () => {
  it("FM1A5-W1 the file list version 3 carries the ruled folder and the liftable flag, both ways", () => {
    const b = unhex(vectors.filelist.wireHex);
    expect(files.decodeFileList(b)).toEqual(listed);
    expect(files.encodeFileList(listed)).toEqual(b);
  });

  it("FM1A5-W2 version 2, an unknown flag, liftable without opted out or a ruled folder that is none of the path is refused", () => {
    const one = (flags: number, rule: number) =>
      unhex(`0300000001${flags.toString(16).padStart(2, "0")}000000000000000100036e2f61000${rule}`);
    expect(files.decodeFileList(one(20, 1))).toHaveLength(1);
    expect(() => files.decodeFileList(one(36, 0))).toThrow("bad file entry");
    for (const bad of vectors.filelist.invalid)
      expect(() => files.decodeFileList(unhex(bad))).toThrow("bad file entry");
    for (const rule of [2, 3, 4])
      expect(() => files.decodeFileList(one(0, rule))).toThrow("bad file entry");
    expect(() => files.decodeFileList(unhex("0200000000"))).toThrow("bad file list header");
  });

  it("FM1A5-W3 the answer of OpLiftPreview decodes and encodes; a cut or longer one is refused", () => {
    for (const { wireHex, ...plan } of vectors.liftPlans) {
      const b = unhex(wireHex);
      expect(wire.decodeLiftPlan(b)).toEqual(plan);
      expect(wire.encodeLiftPlan(plan)).toEqual(b);
      expect(() => wire.decodeLiftPlan(b.subarray(0, -1))).toThrow();
      expect(() => wire.decodeLiftPlan(Uint8Array.from([...b, 0]))).toThrow();
    }
  });

  it("FM1A5-W4 the request of OpLiftPreview is the folder bit alone", () => {
    const p = protocol as unknown as {
      encodeLiftPreview(folder: boolean): Uint8Array;
      Op: { LiftPreview: number };
    };
    expect(p.Op.LiftPreview).toBe(vectors.liftPreview.op);
    expect(p.encodeLiftPreview(false)).toEqual(unhex(vectors.liftPreview.file));
    expect(p.encodeLiftPreview(true)).toEqual(unhex(vectors.liftPreview.folder));
  });
});

it("FM1A5-C6 FM1A5-3 the confirmation says how many files, with whom, what follows and that it cannot be undone", () => {
  const say = t as unknown as (key: string, params: object) => string;
  const rest =
    " avec les autres personnes du projet, comme ceux que vous y ajouterez ensuite. " +
    "Cela ne peut pas être annulé : les copies reçues ne peuvent pas être retirées.";
  expect(say("files.resync.confirm", { count: 1 })).toBe(
    `1 fichier de ce dossier sera partagé${rest}`,
  );
  expect(say("files.resync.confirm", { count: 2 })).toBe(
    `2 fichiers de ce dossier seront partagés${rest}`,
  );
  expect(say("files.resync.confirm.title", { name: "prive" })).toBe(
    "Resynchroniser le dossier « prive » ?",
  );
});
