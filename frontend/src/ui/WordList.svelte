<script lang="ts">
/** The four words of a request, one per line (the same list on the asker's and the host's screens). */
let { words, testid }: { words: readonly string[]; testid: string } = $props();
</script>

<ol data-testid={testid}>
  {#each words as word, i (`${i}-${word}`)}<li>{word}</li>{/each}
</ol>

<style>
  ol {
    display: grid;
    gap: var(--space-1);
    margin: 0;
    padding-inline-start: var(--space-5);
    font-size: var(--text-large);
  }
</style>
