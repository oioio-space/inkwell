import { next as A } from "@automerge/automerge";
import { Stream } from "@wailsio/runtime";
import { tick } from "svelte";
import { peerRemovals } from "../editor/sharedPresence";
import { t } from "../i18n";
import type { SocketLike } from "../net/WailsNetworkAdapter";
import { textOf } from "../store/genesis";
import { session } from "../ui/editorSession.svelte";

import { workspace } from "./workspace.svelte";

interface ProbeCommand {
  command: string;
  value?: string;
}

const decoder = new TextDecoder();
const encoder = new TextEncoder();

// Only an explicitly instrumented test page connects to the native test supervisor.
export function nativeCloseProbe(mode: string, ready: Promise<unknown>) {
  const socket = Stream("wc1-proof") as unknown as SocketLike;
  socket.binaryType = "arraybuffer";
  const send = (event: string, value: unknown = null) =>
    socket.send(encoder.encode(JSON.stringify({ event, value })));
  const editing = () => session.view?.state.doc.toString();
  const waitFor = async (predicate: () => boolean, bound = 10_000) => {
    const end = performance.now() + bound;
    while (!predicate()) {
      if (performance.now() >= end) throw new Error("native page condition did not arrive");
      await new Promise<void>((resolve) => setTimeout(resolve, 10));
    }
  };
  const removalsOf = ({ goodbyes, prunings, last }: ReturnType<typeof peerRemovals>) => ({
    goodbyes,
    prunings,
    selectionCleared: last,
  });
  const inspect = () => ({
    text: editing() ?? textOf(workspace.file.handle?.doc()) ?? "",
    unsaved: document.querySelector("[data-testid=unsaved]")?.textContent?.trim() ?? "",
    remote: document.querySelectorAll(".cell.rem").length,
    peers: workspace.peers.length,
    // The main file's document, whose stored chunks the walk loads after a forced close (block WC1f).
    doc: workspace.file.handle?.documentId ?? "",
    // How many remote peers the shown document's Presence removed, and how the last one went (block WC1g): its
    // goodbye, not Presence's 45 s pruning; another document's goodbye never counts here.
    ...removalsOf(peerRemovals(workspace.file.handle)),
  });
  // The first preview page shown (block WC1i): a load event does not bubble, and may come before the socket opens.
  const previewShown = new Promise<void>((resolve) => {
    const loaded = ({ target }: Event) => {
      if (!(target instanceof HTMLImageElement) || !target.closest("[data-testid=pages]")) return;
      document.removeEventListener("load", loaded, true);
      resolve();
    };
    document.addEventListener("load", loaded, true);
  });
  let release: (() => void) | undefined;
  socket.onopen = () => {
    void previewShown.then(() => send("preview-shown"));
    void ready
      .then(async () => {
        await waitFor(() => editing() !== undefined);
        send("page-ready", inspect());
      })
      .catch((error) => send("page-error", String(error)));
  };
  socket.onmessage = (event) => {
    const { command, value } = JSON.parse(
      decoder.decode(event.data as ArrayBuffer),
    ) as ProbeCommand;
    void (async () => {
      switch (command) {
        case "state":
          send(command, inspect());
          break;
        case "type": {
          const view = session.view;
          if (!view) throw new Error("editor is missing");
          const baseline = view.state.doc.toString();
          view.dispatch({ selection: { anchor: view.state.doc.length } });
          view.focus();
          send("type-ready", baseline);
          await waitFor(() => editing() !== baseline);
          send("input-accepted", editing());
          break;
        }
        case "durable": {
          // The walk learns which wait held a save that did not finish in 5 s (block DW1): saveForClose checks its
          // signal only once its waits settle, so the probe races it against the signal.
          const signal = AbortSignal.timeout(5000);
          const pending = new Set<string>();
          const start = performance.now();
          const aborted = new Promise<never>((_, reject) =>
            signal.addEventListener("abort", () => reject(signal.reason), { once: true }),
          );
          try {
            await Promise.race([workspace.saveForClose(signal, pending), aborted]);
            send(command, inspect());
          } catch (error) {
            send("durable-failed", {
              error: String(error),
              ms: Math.round(performance.now() - start),
              pending: [...pending],
            });
          } finally {
            workspace.resumeAfterClose();
          }
          break;
        }
        case "hang":
          send("hang-armed");
          setTimeout(() => {
            // The fixture holds the WebKit renderer, while GTK and Go can still respond.
            for (;;) Math.sqrt(Date.now());
          }, 0);
          break;
        case "write": {
          const handle = workspace.file.handle;
          if (!handle || value === undefined) throw new Error("document is missing");
          handle.change((doc) => {
            doc.text = value;
          });
          send(command, inspect());
          break;
        }
        case "media":
          // Every WebKitGTK asks GStreamer here, so its log must follow (block WC1i).
          document.createElement("video").canPlayType("video/mp4");
          send(command);
          break;
        case "invite":
          await workspace.host();
          if (!workspace.invitation) throw new Error(workspace.error || "no invitation");
          send(command, workspace.invitation);
          break;
        case "join":
          await workspace.join(value ?? "");
          if (workspace.error) throw new Error(workspace.error);
          // Into another document Go holds the Welcome and the page asks before Inkwell restarts
          // (PC1b, rules J-1 and J-2).
          if (workspace.joinOffer) send("join-held", workspace.joinOffer);
          else send(command, inspect());
          break;
        case "confirm-join": {
          // « Redémarrer et ouvrir », as the person presses it: the page leaves through the
          // desktop close approval and this process restarts in place (PC1b, rule J-2).
          await tick();
          const yes = [
            ...document.querySelectorAll<HTMLButtonElement>("[data-testid=join-confirm] button"),
          ].find((b) => b.textContent?.trim() === t("join.confirm.yes"));
          if (!yes) throw new Error("the join confirmation is missing");
          yes.click();
          send(command);
          break;
        }
        case "sheet": {
          // A real .csv of the project, opened as the sidebar opens it (ED1, ED-16): on the guest,
          // once the host's publication made it a file of the joined project.
          const path = value ?? "sheet.csv";
          let asking = false;
          await waitFor(() => {
            if (!asking && workspace.current !== path) {
              asking = true;
              void workspace
                .refreshFiles()
                .then(() => workspace.openFile(path))
                .finally(() => {
                  asking = false;
                });
            }
            return document.querySelector("#cell-2-2") !== null;
          }, 20_000);
          send(command, inspect());
          break;
        }
        case "publish": {
          // One key typed and taken back in the open file: its first change publishes it (ED-3),
          // its text unchanged. A file is shown on its text and gets its document later (OP1: after a
          // dwell and an idle moment); a typed key asks for it at once (`PendingText.edit`), as does
          // `ready()`, which this uses.
          const opened = workspace.opened;
          const handle = opened?.handle ?? (await opened?.pending?.ready());
          if (!handle) throw new Error("no file document is open");
          const end = textOf(handle.doc())?.length ?? 0;
          handle.change((doc) => A.splice(doc, ["text"], end, 0, "x"));
          handle.change((doc) => A.splice(doc, ["text"], end, 1));
          send(command, inspect());
          break;
        }
        case "select": {
          const first = document.querySelector("#cell-1-1");
          const last = document.querySelector("#cell-2-2");
          if (!first || !last) throw new Error("sheet cells are missing");
          first.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, button: 0 }));
          last.dispatchEvent(
            new PointerEvent("pointerdown", { bubbles: true, button: 0, shiftKey: true }),
          );
          send(command, inspect());
          break;
        }
        case "release":
          release?.();
          break;
        default:
          throw new Error(`unrecognized native fixture command ${command}`);
      }
    })().catch((error) => send("page-error", String(error)));
  };
  return {
    waitForSelectionClear(signal: AbortSignal): Promise<void> {
      if (mode !== "selection-hold") return Promise.resolve();
      return new Promise<void>((resolve, reject) => {
        release = resolve;
        signal.addEventListener("abort", () => reject(signal.reason), { once: true });
      });
    },
    stop: () => socket.close(),
  };
}
