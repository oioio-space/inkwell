<script lang="ts">
import { t } from "../../i18n";
import Banner from "../Banner.svelte";
import MenuButton from "../popover/MenuButton.svelte";
import { alerting, type BannerAction, type Banners, banners } from "./banners.svelte";
import TwoVersions from "./TwoVersions.svelte";
import { twoActions } from "./twoVersions";

/**
 * The one place banners appear (L-8, §4.11): the first by L-8's order, and a button for the rest
 * (« +N question(s) » in the suggested style when a question waits, else « +N autres »), which
 * opens the list of every message with its actions. A status region and an alert region stay in the
 * page from the start and the sentence is inserted afterwards: a region mounted with its text is
 * not announced reliably. Only a critical state, a question or a blocking state goes to the alert.
 *
 * @param source the banner state; the app's by default.
 */
let { source = banners }: { source?: Banners } = $props();
const shown = $derived(source.shown);
const alert = $derived(shown !== undefined && alerting(shown.cls));
const lines = $derived(
  source.others.map((e) => ({
    id: e.id,
    text: "two" in e.banner ? e.banner.two.text : e.banner.text,
    actions: "two" in e.banner ? twoActions(e.banner.two) : (e.banner.actions ?? []),
  })),
);
const label = $derived(
  source.questions > 0
    ? t("banners.more.question", { count: source.questions })
    : t("banners.more.other", { count: source.others.length }),
);

const cls = (a: BannerAction) => (a.suggested ? "sug" : "btn");
</script>

{#snippet more()}
  {#if lines.length > 0}
    <MenuButton
      data-el="banner.more"
      label={t("banners.list")}
      triggerClass={source.questions > 0 ? "suggested" : ""}
      align="end"
    >
      {#snippet trigger()}{label}{/snippet}
      {#snippet children({ close })}
        {#each lines as line (line.id)}
          <div class="line" data-banner={line.id}>
            <span class="text">{line.text}</span>
            {#each line.actions as a (a.label)}
              <button type="button" role="menuitem" data-el="banner.line-action" class={cls(a)} disabled={a.disabled} onclick={() => { close(); void a.run(); }}>
                {a.label}
              </button>
            {/each}
          </div>
        {/each}
      {/snippet}
    </MenuButton>
  {/if}
{/snippet}

{#snippet strip(entry: NonNullable<typeof shown>)}
  {#if "two" in entry.banner}
    <TwoVersions two={entry.banner.two} {more} />
  {:else}
    {@const b = entry.banner}
    <Banner tone={b.tone ?? "info"}>
      {#if b.testid}<span data-testid={b.testid}>{b.text}</span>{:else}{b.text}{/if}
      {#snippet action()}
        {#each b.actions ?? [] as a (a.label)}
          <button type="button" data-el="banner.action" class={cls(a)} data-testid={a.testid} disabled={a.disabled} onclick={() => a.run()}>
            {a.label}
          </button>
        {/each}
        {@render more()}
      {/snippet}
    </Banner>
  {/if}
{/snippet}

<div data-el="banner.status" role="status">{#if shown && !alert}{@render strip(shown)}{/if}</div>
<div data-el="banner.alert" role="alert">{#if shown && alert}{@render strip(shown)}{/if}</div>

<style>
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    padding: 6px 12px;
  }
  .text {
    flex: 1 1 200px;
    min-width: 0;
  }
  :global(.suggested) {
    background: var(--suggested-bg);
    color: var(--accent-fg);
  }
</style>
