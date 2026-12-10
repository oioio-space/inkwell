<script lang="ts">
/**
 * The four words of a request, one per line, under their heading and an optional help line: the same row on
 * the asker's screen, the host's own screen and the host's request list. Other attributes (`data-el`) go to the row.
 */
import type { HTMLAttributes } from "svelte/elements";

let {
  title,
  help,
  words,
  testid,
  ...rest
}: {
  title: string;
  help?: string;
  words: readonly string[];
  testid: string;
} & HTMLAttributes<HTMLDivElement> = $props();
</script>

<div class="words" {...rest}>
  <div class="head">
    <h4>{title}</h4>
    {#if help}<p>{help}</p>{/if}
  </div>
  <ol data-testid={testid}>
    {#each words as word, i (`${i}-${word}`)}<li>{word}</li>{/each}
  </ol>
</div>

<style>
  /* Its own padding: the row sits in a card or in a list item, where the card's row rule does not reach it. */
  .words {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    padding: var(--space-2) var(--space-3);
  }
  .head {
    display: grid;
    gap: var(--space-1);
  }
  h4,
  p {
    margin: 0;
  }
  h4 {
    font: 600 14px/1.4 var(--font-ui);
  }
  p {
    color: var(--fg-dim);
    font-size: 13px;
  }
  ol {
    display: grid;
    gap: var(--space-1);
    margin: 0;
    padding-inline-start: var(--space-5);
    font-size: var(--text-large);
  }
</style>
