<script lang="ts">
import type { Snippet } from "svelte";
import Banner from "../Banner.svelte";
import type { TwoVersions } from "./banners.svelte";
import { twoActions } from "./twoVersions";

/**
 * The one question « which version do you keep? », for its three sources: a file changed outside
 * Inkwell in « Demander » mode, a shared file with the name of hers (ED-14), a reader's copy
 * edited outside (ED-17). Same sentence shape, same two verbs; each source brings its callbacks.
 *
 * @param more the host's « +N » button, in the strip after the actions.
 */
let { two, more }: { two: TwoVersions; more?: Snippet } = $props();
</script>

<div data-two-versions={two.source}>
  <Banner tone="warning">
    {two.text}
    {#snippet action()}
      {#each twoActions(two) as a (a.label)}
        <button type="button" data-el="banner.two-action" class={a.suggested ? "sug" : "btn"} disabled={a.disabled} onclick={() => a.run()}>
          {a.label}
        </button>
      {/each}
      {@render more?.()}
    {/snippet}
  </Banner>
</div>
