import { flushSync } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ProjectFile } from "../../store/files";
import { cleanup, click, render } from "../testkit.svelte";
import Sidebar from "./Sidebar.svelte";
import { buildTree, visibleNodes } from "./tree";

const file = (path: string, main = false): ProjectFile => ({ path, size: 1, main });

const project: ProjectFile[] = [
  file("main.typ", true),
  file("chapitres/10-fin.typ"),
  file("chapitres/2-milieu.typ"),
  file("figures/architecture.svg"),
  file("notes.md"),
  file("references.bib"),
  file("inventaire.csv"),
  file("lisez-moi.txt"),
  file("plan.pdf"),
  file("config.json"),
  file("blob.bin"),
];

afterEach(cleanup);

describe("file tree", () => {
  it("UI-08 puts folders first and sorts naturally", () => {
    const tree = buildTree(project);
    expect(tree.map((n) => `${n.type}:${n.name}`)).toEqual([
      "folder:chapitres",
      "folder:figures",
      "file:blob.bin",
      "file:config.json",
      "file:inventaire.csv",
      "file:lisez-moi.txt",
      "file:main.typ",
      "file:notes.md",
      "file:plan.pdf",
      "file:references.bib",
    ]);
    const chapters = tree[0];
    expect(chapters?.type === "folder" && chapters.children.map((c) => c.name)).toEqual([
      "2-milieu.typ",
      "10-fin.typ",
    ]);
    expect(visibleNodes(tree, new Set(["chapitres"])).some((n) => n.name === "2-milieu.typ")).toBe(
      false,
    );
  });
});

describe("sidebar", () => {
  it("UI-08 draws one labelled icon per kind and marks the main file", () => {
    const host = render(Sidebar, { files: project, current: "main.typ", onOpen: () => {} });
    const kinds = (path: string) =>
      host.querySelector(`[data-path="${path}"] svg`)?.getAttribute("aria-label");
    expect(kinds("main.typ")).toBe("Typst");
    expect(kinds("notes.md")).toBe("Markdown");
    expect(kinds("lisez-moi.txt")).toBe("Texte");
    expect(kinds("inventaire.csv")).toBe("Tableau CSV");
    expect(kinds("references.bib")).toBe("Bibliographie");
    expect(kinds("figures/architecture.svg")).toBe("Image");
    expect(kinds("plan.pdf")).toBe("PDF");
    expect(kinds("config.json")).toBe("Données");
    expect(kinds("blob.bin")).toBe("Fichier");
    for (const icon of host.querySelectorAll("svg[role='img']")) {
      expect(icon.getAttribute("aria-label")).toBeTruthy();
    }
    expect(host.querySelector('[data-path="main.typ"]')?.textContent).toContain("principal");
    expect(host.querySelector('[data-path="main.typ"]')?.getAttribute("aria-current")).toBe("page");
    expect(host.querySelector('[data-path="notes.md"]')?.hasAttribute("aria-current")).toBe(false);
  });

  it("UI-08 a folder folds and unfolds", () => {
    const host = render(Sidebar, { files: project, current: "main.typ", onOpen: () => {} });
    const folder = [...host.querySelectorAll<HTMLButtonElement>("button[aria-expanded]")].find(
      (b) => b.textContent?.includes("chapitres"),
    ) as HTMLButtonElement;
    expect(folder.getAttribute("aria-expanded")).toBe("true");
    expect(host.querySelector('[data-path="chapitres/2-milieu.typ"]')).not.toBeNull();
    expect(folder.querySelector("svg[role='img']")?.getAttribute("aria-label")).toBe("Dossier");

    click(folder);
    expect(folder.getAttribute("aria-expanded")).toBe("false");
    expect(host.querySelector('[data-path="chapitres/2-milieu.typ"]')).toBeNull();

    click(folder);
    expect(host.querySelector('[data-path="chapitres/2-milieu.typ"]')).not.toBeNull();
  });

  it("UI-08 opening a file reports its path", () => {
    const onOpen = vi.fn();
    const host = render(Sidebar, { files: project, current: "main.typ", onOpen });
    click(host.querySelector('[data-path="notes.md"]') as HTMLElement);
    expect(onOpen).toHaveBeenCalledWith("notes.md");
  });
});

describe("FM1a5 the row menus under this device's rules", () => {
  /** A listing entry with the marks Go gives a file under a rule. */
  const marked = (path: string, marks: object): ProjectFile => ({ ...file(path), ...marks });
  const listing = [
    marked("prive/sub/graine.md", { owned: true, ruleFolder: "prive" }),
    marked("note.md", { optOut: true, liftable: true }),
    marked("Thumbs.db", { optOut: true }),
    marked("libre/a.md", { owned: true }),
    marked("seul/a.md", { optOut: true, liftable: true }),
    marked("haut/bas/x.md", { owned: true, ruleFolder: "haut/bas" }),
  ];

  /** The menu items of the row whose text holds `name`, or of the file `name`. */
  function menuOf(name: string): string[] {
    const host = render(Sidebar, {
      files: listing,
      current: "",
      onOpen: () => {},
      onOptOut: () => {},
      onResync: () => {},
    });
    const row =
      host.querySelector(`[data-path="${name}"]`) ??
      [...host.querySelectorAll('[data-el="files.folder"]')].find((b) =>
        b.textContent?.includes(name),
      );
    row?.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true }));
    flushSync();
    const items = [...document.querySelectorAll('[role="menuitem"]')].map((e) =>
      (e.textContent ?? "").trim(),
    );
    cleanup();
    return items;
  }

  it("FM1A5-C1 FM1A5-2 a folder under a rule offers « Resynchroniser le dossier » and no opt-out, though its only file is shared; a subfolder names the folder above", () => {
    for (const folder of ["prive", "sub"])
      expect(menuOf(folder)).toEqual(["Resynchroniser le dossier « prive »…"]);
    // The label shows the folder's path in the project. The folder above a ruled one is not ruled.
    expect(menuOf("bas")).toEqual(["Resynchroniser le dossier « haut/bas »…"]);
    expect(menuOf("haut")).toContain("Ne pas synchroniser");
    expect(menuOf("haut").join()).not.toContain("Resynchroniser");
    expect(menuOf("libre")).toContain("Ne pas synchroniser");
    expect(menuOf("libre").join()).not.toContain("Resynchroniser");
    // Private by its file's own rule only: no rule covers the folder, so its menu could lift nothing.
    expect(menuOf("seul").join()).not.toContain("Resynchroniser");
  });

  it("FM1A5-C2 FM1A5-4 a built-in exclusion has no menu, so no « Resynchroniser », and is not called a personal rule", () => {
    expect(menuOf("note.md")).toContain("Resynchroniser");
    expect(menuOf("Thumbs.db")).toEqual([]);
    const host = render(Sidebar, {
      files: listing,
      current: "",
      onOpen: () => {},
      onOptOut: () => {},
      onResync: () => {},
    });
    const actions = (path: string) =>
      host
        .querySelector(`[data-path="${path}"]`)
        ?.closest("li")
        ?.querySelector("[data-el='files.actions']");
    // An empty menu has no « ⋯ » button either; the row stays.
    expect(actions("note.md")).toBeTruthy();
    expect(actions("Thumbs.db")).toBeNull();
    const tip = host.querySelector('[data-path="Thumbs.db"] .cloud')?.getAttribute("title");
    expect(tip).toBe("Ce fichier reste sur votre ordinateur");
  });
});
