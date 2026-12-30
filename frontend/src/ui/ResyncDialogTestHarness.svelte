<script lang="ts">
import type { ResyncQuestion } from "../workspace/files.svelte";
import ResyncDialog from "./ResyncDialog.svelte";

/** Shows the dialog while a question is asked, as App.svelte does. */
let { slot }: { slot: { value: (ResyncQuestion & { answer(yes: boolean): void }) | undefined } } =
  $props();
</script>

{#if slot.value}
  {#key slot.value}<ResyncDialog ask={slot.value} />{/key}
{/if}
