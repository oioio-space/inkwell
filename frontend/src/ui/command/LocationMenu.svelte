<script lang="ts">
import type { Snippet } from "svelte";
import { menuOf } from "../../extensions/commands";
import MenuButton from "../popover/MenuButton.svelte";
import CommandMenuItem from "./CommandMenuItem.svelte";

/**
 * A menu drawn from a location (the main menu): its items whose `when` holds, a separator
 * between groups, each item its command's (label, chord, toggle, reason when greyed).
 */
let {
  location,
  label,
  name,
  align = "end",
  width = 300,
  trigger,
  extras = [],
}: {
  location: string;
  label: string;
  name?: string;
  align?: "start" | "end";
  width?: number;
  trigger: Snippet;
  /** Commands another bar had to hide (the header's, E2E4g): their own group at the top, never one the menu lists. */
  extras?: readonly string[];
} = $props();

let open = $state(false);
const groups = $derived(open ? menuOf(location) : []);
</script>

<MenuButton data-el={`menu.${location}`} bind:open {label} name={name ?? label} {align} {width} {trigger}>
  {#snippet children({ close })}
    {#each extras as id (id)}
      <CommandMenuItem data-el={`${location}.${id}`} {id} {close} />
    {/each}
    {#if extras.length > 0 && groups.length > 0}<div class="sep" role="separator"></div>{/if}
    {#each groups as g, i (g.group)}
      {#if i > 0}<div class="sep" role="separator"></div>{/if}
      {#each g.items as c (c.id)}
        <CommandMenuItem data-el={`${location}.${c.id}`} id={c.id} {close} />
      {/each}
    {/each}
  {/snippet}
</MenuButton>
