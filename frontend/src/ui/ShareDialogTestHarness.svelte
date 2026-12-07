<script lang="ts">
import ShareDialog from "./ShareDialog.svelte";

let open = $state(true);
</script>
<button data-el="share-harness.close" type="button" data-testid="harness-close" aria-label="." onclick={() => (open = false)}></button>
<button data-el="share-harness.open" type="button" data-testid="harness-open" aria-label="." onclick={() => (open = true)}></button>
<ShareDialog bind:open />
