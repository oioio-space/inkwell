<script lang="ts">
import { tick } from "svelte";
import { run } from "../../../../extensions/commands";
import { t } from "../../../../i18n";
import { problems } from "../../../../language/problems.svelte";
import { preview } from "../../../../preview/preview.svelte";
import type { StatusItemProps } from "../../../../ui/command/status.svelte";
import Icon from "../../../../ui/icons/Icon.svelte";
import MenuButton from "../../../../ui/popover/MenuButton.svelte";
import { counterHint, counterLabel, counterSpeech } from "./counter";

/**
 * The problems of the document, for a Typst file (`fileType == typst`). In the main window the
 * counter steps through them (its command), Shift+click or a right click opens their list;
 * elsewhere it opens the compilation's list.
 */
let { item, bar }: StatusItemProps = $props();

let open = $state(false);
const errors = $derived(bar.problemsNav ? problems.errors : preview.errors);
const warnings = $derived(bar.problemsNav ? problems.warnings : preview.warnings);
const name = $derived(
  errors + warnings === 0
    ? t("problems.none")
    : [
        errors > 0 ? t("problems.errors", { count: errors }) : "",
        warnings > 0 ? t("problems.warnings", { count: warnings }) : "",
      ]
        .filter(Boolean)
        .join(", "),
);
const count = $derived(errors + warnings);
// Not `announce()`: it shows a toast, and §4.17 asks for speech only.
// The count's change across zero is spoken in a region that exists before its text does; it is emptied
// before it takes the same text again, so that a second « 1 erreur » is spoken too (E2E4f, WCAG 4.1.3).
let speech = $state("");
let before: number | undefined;
$effect(() => {
  const said = counterSpeech(before, count, name);
  before = count;
  // A change that does not cross zero empties the region (silently): it never keeps a count the button no
  // longer shows (UX-E2E4f-7).
  if (!said) {
    speech = "";
    return;
  }
  speech = "";
  void tick().then(() => {
    speech = said;
  });
});
// With no problem the counter binds no command (E2E4f2): a click then runs nothing, as the command itself did.
const next = () => {
  if (count > 0 && item.command) run(item.command);
};
</script>

<!-- The counter, the same in both places (errors and warnings follow problemsNav): its content and its reserved width (ST-4). -->
{#snippet counter()}
  <span class="problems" data-reserve={t("problems.none")} data-testid="problems" data-errors={errors} data-warnings={warnings}><span class="pc">
    {#if errors + warnings === 0}
      <Icon name="check" size={13} /><span class="ptext">{t("problems.none")}</span>
    {:else}
      {#if errors > 0}<span class="n err"><Icon name="fail" size={13} />{errors}</span>{/if}
      {#if warnings > 0}<span class="n warn"><Icon name="warn" size={13} />{warnings}</span>{/if}
    {/if}
  </span></span>
{/snippet}

{#if bar.problemsNav}
  <!-- The problems are the compilation's: a Typst file takes part in it, a note or a picture does not (UX-L2-1). -->
  {#if preview.hasResult || problems.entries.length > 0}
    <button data-el="status.problems" type="button" class="fb" title={counterHint(count)} aria-label={counterLabel(count, name)} data-cmd={count > 0 ? item.command : undefined} onclick={(event) => event.shiftKey ? problems.show() : next()} oncontextmenu={(event) => {event.preventDefault();problems.show();}}>
      {@render counter()}
    </button>
  {/if}
{:else if preview.hasResult}
  <MenuButton data-el="status.problems-menu" bind:open up align={item.side} width={460} label={t("problems.label")} name={`${t("problems.label")} : ${name}`}>
    {#snippet trigger()}
      {@render counter()}
    {/snippet}
    {#snippet children({ close })}
      {#if preview.diagnostics.length === 0}
        <p class="none">{t("problems.empty")}</p>
      {/if}
      {#each preview.diagnostics as d, i (i)}
        <button data-el="status.problem"
          type="button"
          class="mi two problem"
          role="menuitem"
          data-severity={d.severity}
          disabled={d.line === undefined}
          onclick={() => {
            close(false);
            bar.onProblem(d);
          }}
        >
          <Icon name={d.severity === "error" ? "fail" : "warn"} size={14} />
          <span class="text">
            {d.message.split("\n")[0]}
            {#if d.line !== undefined}
              <span class="sub">{t("problems.where", { file: d.file ?? "", line: d.line })}</span>
            {/if}
          </span>
        </button>
      {/each}
      {#if preview.truncated}<p class="none">{t("problems.more")}</p>{/if}
    {/snippet}
  </MenuButton>
{/if}

<!-- Always there, outside the {#if}s: a live region must exist before its text changes. -->
<span data-el="status.problems-speech" class="sr-only" aria-live="polite" data-testid="problems-speech">{speech}</span>

<style>
  /* One box for every state: the content and an invisible copy of « no problem » share one grid
     cell, so the counter is never narrower than that sentence and nothing after it moves when a
     compile ends (E2E4d). The copy is a pseudo-element: no hidden text in the DOM. */
  .problems {
    /* The icon's size (Icon size={13}) and the gap after it, shared by the content and the reserve. */
    --icon: 13px;
    --gap: 10px;
    display: inline-grid;
    font-size: 12.5px;
  }
  .problems > .pc,
  .problems::after {
    grid-area: 1 / 1;
  }
  .problems::after {
    content: attr(data-reserve);
    visibility: hidden;
    height: 0;
    overflow: hidden;
    white-space: nowrap;
    /* the check icon and the gap, as in the clean state */
    padding-inline-start: calc(var(--icon) + var(--gap));
  }
  .problems > .pc {
    display: inline-flex;
    align-items: center;
    gap: var(--gap);
  }
  .problems .n {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-variant-numeric: tabular-nums;
  }
  .problems .err {
    color: var(--error);
  }
  .problems .warn {
    color: var(--warning);
  }
</style>
