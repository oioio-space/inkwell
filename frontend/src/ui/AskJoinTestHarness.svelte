<script lang="ts">
import { t } from "../i18n";
import AskJoin from "./AskJoin.svelte";

let open = $state(true);
</script>
<button data-el="ask-harness.close" type="button" data-testid="close-ask-dialog" onclick={() => (open = false)}>{t("share.close")}</button>
<AskJoin dialogOpen={open} name="Bob" />
