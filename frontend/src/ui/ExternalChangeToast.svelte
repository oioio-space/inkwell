<script lang="ts">
import { revealExternal } from "../editor/external";
import { t } from "../i18n";
import { workspace } from "../workspace/workspace.svelte";
import { useBanner, useBanners } from "./banners/banners.svelte";
import { session } from "./editorSession.svelte";
import Toast from "./Toast.svelte";
import { type ToastLife, toastLife, toastMs } from "./toastLife";

let busy = $state(false);
const notice = $derived(workspace.notice);

async function resolve(action: () => Promise<void>) {
  busy = true;
  try {
    await action();
  } finally {
    busy = false;
  }
}

function view() {
  const first = notice?.kind === "merged" ? notice.ranges[0] : undefined;
  if (session.placeAt && first) session.placeAt(first.from);
  else if (session.view) revealExternal(session.view);
}

// The toast that reports a done thing goes away by itself (the lines remain marked, and Ctrl+Z still takes it back):
// 10 s when it offers « Voir », else 5 s, and never while the pointer or the focus is on it. One that asks waits for an answer.
let life = $state.raw<ToastLife | undefined>();
$effect(() => {
  if (notice?.kind !== "merged") {
    life = undefined;
    return;
  }
  const own = toastLife(toastMs(notice.ranges.length > 0), () => workspace.dismissNotice());
  life = own;
  return () => own.end();
});

// A file changed outside in « Demander » mode is a question: the banner host asks which version stays.
// It is about the file shown, so it comes before the questions listed for the others (UX-3-2).
useBanner(
  "external.ask",
  "question",
  () => {
    const ask = notice?.kind === "ask" ? notice : undefined;
    if (!ask) return null;
    return {
      two: {
        source: "outside",
        name: ask.name,
        text: t("external.message", { name: ask.name }),
        busy,
        mineDisabled: workspace.locked,
        onMine: () => resolve(() => workspace.integrateExternal()),
        onProject: () => resolve(() => workspace.keepOurs()),
      },
    };
  },
  undefined,
  true,
);

// The same question for a file not shown is listed, never dropped (K3a, I-1): it is answered once
// its file is open, where it shows as above.
useBanners(() =>
  workspace.questions.map(({ path }) => ({
    id: `external.ask:${path}`,
    cls: "question" as const,
    banner: {
      text: t("external.message", { name: path }),
      tone: "warning" as const,
      actions: [
        { label: t("external.open"), suggested: true, run: () => workspace.openFile(path) },
      ],
    },
  })),
);
</script>

{#if notice?.kind === "merged"}
  <Toast role="status" {life} onclose={() => workspace.dismissNotice()}>
    {notice.lines > 0 ? t("external.merged", { count: notice.lines }) : t("external.locked")}
    {#snippet actions()}
      {#if notice.ranges.length > 0}
        <button type="button" class="fb lbl" onclick={view}>{t("external.view")}</button>
        <!-- Someone who cannot write is offered no undo (N-3, UX-5-2): only to see what came in. -->
        {#if !workspace.locked}
          <button type="button" data-el="external.undo" class="fb lbl" onclick={() => workspace.undoExternal()}>
            {t("external.undo")}
          </button>
        {/if}
      {/if}
    {/snippet}
  </Toast>
{/if}
