import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { TYPST } from "../../editor/format/testkit";
import { registry } from "../../extensions";
import { setLive } from "../../extensions/live.svelte";
import { loadLocale } from "../../i18n";
import { workspace } from "../../workspace/workspace.svelte";
import { cleanup, fakeEditor, render } from "../testkit.svelte";
import StatusBar from "./StatusBar.svelte";

// FM1c-1 (design spec §4.16.1, AR-5 and AR-10): the one item of the status bar, in each of its texts.

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
}));

void registry;

beforeEach(() => loadLocale("fr"));
afterEach(() => {
  cleanup();
  Reflect.deleteProperty(workspace, "arrival");
});

const MIB = 1024 * 1024;
const file = (path: string, state: string, held = 0, size = 100) => ({
  path,
  hash: path,
  size,
  held,
  state,
});

/** The status bar's words with the arrival `over`, spaces of any kind made plain. */
function bar(over: object): string {
  Object.defineProperty(workspace, "arrival", {
    configurable: true,
    get: () => ({
      awaited: [],
      files: 40,
      stored: 12,
      bytes: 0,
      receivedBytes: 0,
      refused: [],
      sizeFaults: [],
      limit: 1,
      needsConfirmation: false,
      ...over,
    }),
  });
  const editor = fakeEditor("a‸");
  setLive({ fileType: TYPST.id, text: true, main: true, previewOpen: false });
  const host = render(StatusBar, {
    lang: TYPST,
    status: "alone",
    peerCount: 0,
    get editorState() {
      return editor.state;
    },
    info: undefined,
  });
  const text = host.textContent?.replace(/\s+/g, " ") ?? "";
  cleanup();
  return text;
}

it("FM1c1-B1 the item says reception, wait, pause, failed write, or what was not received", () => {
  const big = 2.4 * 1024 * MIB;
  const paused = [
    file("a", "paused", 0, big),
    file("b", "paused", 0, 0),
    file("c", "paused", 0, 0),
  ];
  expect(bar({ awaited: [file("a", "receiving")], receivedBytes: 3.2 * MIB })).toContain(
    "Réception : 12 sur 40 fichiers, 3,2 Mo",
  );
  expect(bar({ awaited: [file("a", "waiting"), file("b", "waiting")] })).toContain(
    "En attente : 2 fichiers",
  );
  expect(bar({ awaited: paused, needsConfirmation: true })).toContain(
    "En pause : 3 fichiers, 2,4 Go",
  );
  expect(bar({ awaited: [file("a", "failed")] })).toContain("Impossible d'écrire sur ce disque");
  expect(bar({ refused: ["big.mov"] })).toContain("Non reçu : 1 fichier");
  expect(bar({ refused: ["a", "b"], sizeFaults: ["c"] })).toContain("Non reçus : 3 fichiers");
  expect(bar({})).not.toMatch(/Réception|En attente|En pause|Non reçu/);
});
