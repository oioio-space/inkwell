<script lang="ts">
import type { JoinRequest } from "../../bindings/github.com/oioio-space/inkwell/internal/app/models";
import { t } from "../i18n";
import { useBanner } from "./banners/banners.svelte";
import { inviteRequests } from "./inviteRequests.svelte";

let { requests, onOpen = () => {} }: { requests?: JoinRequest[]; onOpen?: () => void } = $props();
const activeRequests = $derived(requests ?? inviteRequests.rows);
useBanner("join-request", "question", () => {
  const first = activeRequests[0];
  return first
    ? {
        text: t("banner.joinRequest", { name: first.name }),
        actions: [{ label: t("banner.joinRequest.open"), run: onOpen }],
      }
    : null;
});
</script>
