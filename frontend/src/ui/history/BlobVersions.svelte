<script lang="ts">
import { when } from "../../history/when";
import { t, uiLocale } from "../../i18n";
import { numberFormat } from "../../i18n/intl";
import { MAX_BLOBS_HELD } from "../../store/protocol";
import type { BlobVersion } from "../../workspace/files.svelte";
import { workspace } from "../../workspace/workspace.svelte";
import { arrowStep, history, ROW_HEIGHT } from "./history.svelte";

/**
 * « Historique » of a binary file (BN-12, BN-13): its versions, newest first, in the text history's listbox (same
 * keyboard, same row height). Each row says who, when and how big; the current one « Actuelle », hers « Vous »; a
 * version this device's store does not hold reads « Pas sur cet appareil » and offers nothing. The selected version
 * offers « Revenir à cette version », disabled for a reader; no dialog: the toast's « Annuler » and the list undo it.
 */
let { path }: { path: string } = $props();

const versions = $derived(workspace.blobVersions(path) ?? []);
const hashes = $derived([...new Set(versions.map((v) => v.hash))].slice(0, MAX_BLOBS_HELD));
/** The hashes asked, as one key: Go is asked again only when the list's blobs change. */
const asked = $derived(hashes.join(","));
let held = $state.raw<ReadonlyMap<string, boolean>>(new Map());
let selected = $state<string | undefined>();
const sel = $derived(versions.find((v) => v.id === selected));
const why = $derived(history.readOnly ? t("history.readonly") : undefined);

$effect(() => {
  const ask = asked === "" ? [] : asked.split(",");
  void workspace.blobsStored; // a version landed in Go's store: ask again
  let live = true;
  void workspace.blobsHeld(ask).then((answer) => {
    if (live) held = new Map(ask.map((h, i) => [h, answer[i] === true]));
  });
  return () => {
    live = false;
  };
});

/** Whether this device's store holds the version's bytes: only then can it be gone back to. */
const here = (v: BlobVersion) => !v.gone && held.get(v.hash) === true;

const who = (v: BlobVersion) => (v.by.mine ? t("history.you") : v.by.name);

/** A size as the locale writes it: bytes in full, then kilobytes and megabytes short (« 300 octets », « 6 ko »). */
function size(bytes: number): string {
  const [unit, n, unitDisplay] =
    bytes < 1024
      ? (["byte", bytes, "long"] as const)
      : bytes < 1024 * 1024
        ? (["kilobyte", Math.round(bytes / 1024), "short"] as const)
        : (["megabyte", bytes / (1024 * 1024), "short"] as const);
  return numberFormat(uiLocale(), {
    style: "unit",
    unit,
    unitDisplay,
    maximumFractionDigits: 1,
  }).format(n);
}

function onKey(e: KeyboardEvent) {
  const v = arrowStep(
    e,
    versions,
    versions.findIndex((x) => x.id === selected),
  );
  if (v) selected = v.id;
}

const optionId = (v: BlobVersion) => `blob-version-${v.id.replace(/[^\w-]/g, "-")}`;
</script>

<div
  class="list"
  role="listbox"
  tabindex="0"
  data-el="history.blob-versions"
  aria-label={t("history.blob.list", { name: path })}
  aria-activedescendant={sel ? optionId(sel) : undefined}
  onkeydown={onKey}
>
  {#each versions as v (v.id)}
    <div
      id={optionId(v)}
      class="row"
      class:selected={selected === v.id}
      role="option"
      aria-selected={selected === v.id}
      tabindex="-1"
      data-el="history.blob-version"
      style:height="{ROW_HEIGHT}px"
      onclick={() => (selected = v.id)}
      onkeydown={(e) => (e.key === "Enter" || e.key === " ") && (selected = v.id)}
    >
      <span class="t">{who(v)} · {when(v.time)} · {size(v.size)}</span>
      <span class="s">
        {#if v.current}<span class="tag">{t("history.blob.current")}</span>{/if}
        {#if !here(v)}<span>{t("history.blob.notHere")}</span>{/if}
      </span>
    </div>
  {:else}
    <p class="note">{t("history.blob.empty")}</p>
  {/each}
</div>

{#if sel && !sel.current && here(sel)}
  {@const v = sel}
  <section class="card actions" aria-label={t("history.actions")} data-el="history.blob-actions">
    <button type="button" class="sug" data-el="history.blob-revert" disabled={history.readOnly} title={why} onclick={() => void workspace.restoreVersion(path, v)}>{t("history.revert")}</button>
  </section>
{/if}

<style>
  .list {
    flex: 1 1 auto;
    min-height: 0;
    overflow: auto;
  }
  .list:focus-visible {
    outline: var(--focus-ring);
    border-radius: var(--radius-button);
  }
  .row {
    box-sizing: border-box;
    display: flex;
    flex-direction: column;
    justify-content: center;
    padding: 0 10px;
    border-radius: var(--radius-button);
    cursor: default;
  }
  .row:hover {
    background: var(--hover-bg);
  }
  .row.selected {
    background: var(--selected-bg);
  }
  .t {
    overflow: hidden;
    font-weight: 700;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .s {
    display: flex;
    gap: 8px;
    color: var(--fg-dim);
    font-size: 12.5px;
  }
  .tag {
    color: var(--accent);
    font-weight: 700;
  }
  .actions {
    flex: none;
    padding: 10px;
  }
  .note {
    margin: 0;
    color: var(--fg-dim);
    font-size: 12.5px;
    line-height: 1.5;
  }
</style>
