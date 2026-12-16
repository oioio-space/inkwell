<script lang="ts">
import { tick } from "svelte";
import { t } from "../../../../i18n";
import { markOpen } from "../../../../perf/openMarks";
import { session } from "../../../../ui/editorSession.svelte";
import { notice } from "../../../../ui/notice.svelte";
import Sidebar from "../../../../ui/shell/Sidebar.svelte";
import { optOutScope } from "../../../../workspace/optoutScope";
import { viewChoice } from "../../../../workspace/viewChoice.svelte";
import { workspace } from "../../../../workspace/workspace.svelte";

/**
 * The left side's panel `app.files` (EX0c2): the project's file tree. A file opened from it takes
 * the keyboard, unless it was opened with Space (the focus stays on the tree), as before.
 */
function open(path: string, keepFocus = false) {
  markOpen(path);
  viewChoice.arrive();
  void workspace
    .openFile(path)
    .then(() => tick())
    .then(() => {
      if (keepFocus) return;
      if (session.view) session.focus();
      else document.querySelector<HTMLElement>(".file-view, [role=grid]")?.focus();
    });
}

/** FD-6 « Ne pas synchroniser »: the toast says what it means (design §4.42), or why it is refused (IG-5). */
async function optOut(path: string, folder: boolean) {
  const { kept } = optOutScope(workspace.files, path, folder);
  const done = await workspace.optOut(path, folder);
  if (!done.ok)
    return notice.show(
      done.reason === "used"
        ? t("files.optOut.used", { name: done.name })
        : t("files.optOut.shared"),
    );
  // IG-5: what was already shared keeps syncing; the toast says how many.
  const more = kept > 0 ? ` ${t("files.optOut.kept", { count: kept })}` : "";
  notice.show(`${t("files.optOut.done", { name: path })}${more}`);
}

/** FD-6 « Resynchroniser »: the file is imported as a new one, which the toast says. */
async function resync(path: string, folder: boolean) {
  await workspace.resync(path, folder);
  notice.show(t("files.resync.done", { name: path }));
}
</script>

<Sidebar
  files={workspace.files}
  current={workspace.current}
  onOpen={open}
  onOptOut={optOut}
  onResync={resync}
  onVersions={(path) => void workspace.showVersions(path)}
  isBinary={(path) => workspace.isBlobPath(path)}
/>
