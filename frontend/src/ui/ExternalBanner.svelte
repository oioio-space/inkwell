<script lang="ts">
import { t } from "../i18n";
import { workspace } from "../workspace/workspace.svelte";
import { useBanner } from "./banners/banners.svelte";

let busy = $state(false);

async function run(action: () => Promise<void>) {
  busy = true;
  try {
    await action();
  } finally {
    busy = false;
  }
}

// A file that is gone or no longer text: Inkwell keeps its text and waits for the person (critical, L-8).
useBanner("external.file", "critical", () => {
  const notice = workspace.notice;
  if (notice?.kind === "deleted") {
    return {
      text: t("external.deleted", { name: notice.name }),
      tone: "warning",
      actions: [
        {
          label: t("external.recreate"),
          disabled: busy,
          run: () => run(() => workspace.recreate()),
        },
        { label: t("external.close"), run: () => workspace.dismissNotice() },
      ],
    };
  }
  if (notice?.kind !== "binary" && notice?.kind !== "invalid") return null;
  const text =
    notice.kind === "binary"
      ? t("external.binary", { name: notice.name })
      : notice.line !== undefined
        ? t("external.invalid", { name: notice.name, line: notice.line })
        : t("external.invalid.noline", { name: notice.name });
  return {
    text,
    tone: "warning",
    actions: [
      {
        label: t("versions.keepProject"),
        disabled: busy,
        run: () => run(() => workspace.keepOurs()),
      },
    ],
  };
});
</script>
