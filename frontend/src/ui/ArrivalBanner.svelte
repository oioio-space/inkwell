<script lang="ts">
import { t } from "../i18n";
import { byteSize } from "../i18n/bytes";
import { arrivalQuestion } from "../workspace/arrival";
import { workspace } from "../workspace/workspace.svelte";
import { useBanner } from "./banners/banners.svelte";

// PRJ-11: the files over the project's quota wait for an answer, a question in L-8's order (AR-8).
useBanner("quota", "question", () => {
  const question = arrivalQuestion(workspace.arrival, workspace.quotaLater);
  if (!question) return null;
  return {
    text: t("quota.banner", { limit: byteSize(question.limit) }),
    actions: [
      { label: t("quota.receive"), suggested: true, run: () => workspace.receiveRest() },
      {
        label: t("quota.later"),
        run: () => {
          workspace.quotaLater = true;
        },
      },
    ],
  };
});
</script>
