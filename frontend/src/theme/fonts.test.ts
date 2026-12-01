import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

// The interface's fonts (UX1-0b2, docs/plans/2026-12-01-ux10b2-bundled-fonts.md): fonts.css declares each committed
// file once, and nothing else; the font stacks start with the two families.
const dir = import.meta.dirname;
const css = readFileSync(join(dir, "fonts.css"), "utf8");
const tokens = readFileSync(join(dir, "tokens.css"), "utf8");
const files = readdirSync(join(dir, "fonts")).filter((f) => f.endsWith(".woff2"));

type Face = { family: string; style: string; weight: string; display: string; src: string };
const faces: Face[] = [...css.matchAll(/@font-face\s*\{([^}]*)\}/g)].map(([, body]) => {
  const prop = (name: string) =>
    new RegExp(`${name}:\\s*([^;]+);`).exec(body ?? "")?.[1]?.trim() ?? "";
  return {
    family: prop("font-family").replaceAll('"', ""),
    style: prop("font-style"),
    weight: prop("font-weight"),
    display: prop("font-display"),
    src: /url\("\.\/fonts\/([^"]+)"\)/.exec(body ?? "")?.[1] ?? "",
  };
});

// adwaita-sans-latin-600-normal.woff2 → Adwaita Sans, 600, normal.
const expected = (file: string) => {
  const m = /^adwaita-(sans|mono)-latin-(\d{3})-(normal|italic)\.woff2$/.exec(file);
  if (!m) throw new Error(`unexpected font file ${file}`);
  return { family: m[1] === "sans" ? "Adwaita Sans" : "Adwaita Mono", weight: m[2], style: m[3] };
};

describe("UX1-0b2 fonts", () => {
  it("UX1-0b2-V1 every committed font file has one @font-face with its family, weight, style and font-display block", () => {
    expect(files).toHaveLength(7);
    for (const file of files) {
      const mine = faces.filter((f) => f.src === file);
      expect(mine, file).toHaveLength(1);
      const [face] = mine;
      expect({ family: face?.family, weight: face?.weight, style: face?.style }, file).toEqual(
        expected(file),
      );
      expect(face?.display, file).toBe("block");
    }
  });

  it("UX1-0b2-V2 every @font-face names a committed file", () => {
    expect(faces).toHaveLength(files.length);
    for (const face of faces) expect(files, face.src).toContain(face.src);
  });

  it("UX1-0b2-V3 --font-ui and --font-mono start with Adwaita Sans and Adwaita Mono", () => {
    expect(tokens).toMatch(/--font-ui:\s*"Adwaita Sans",/);
    expect(tokens).toMatch(/--font-mono:\s*"Adwaita Mono",/);
  });
});
