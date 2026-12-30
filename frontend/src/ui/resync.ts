import { t } from "../i18n";
import { workspace } from "../workspace/workspace.svelte";
import { notice } from "./notice.svelte";

/**
 * « Resynchroniser » from the banner or a row's menu (FM1A5-3, FM1A5-6): says what was done, only once it is. A
 * cancelled question says nothing, and « synchronisé » is said only when a file was shared.
 */
export async function resync(path: string, folder: boolean): Promise<void> {
  try {
    const done = await workspace.resync(path, folder);
    if (!done) return;
    const name = done.folder || path;
    if (done.shared === 0) notice.show(t("files.resync.lifted", { name }));
    else if (done.folder) notice.show(t("files.resync.done.folder", { name }));
    else notice.show(t("files.resync.done", { name }));
  } catch (err) {
    console.warn("resync:", err instanceof Error ? err.message : "failed");
    notice.show(t("files.resync.failed", { name: path }), "alert");
  }
}
