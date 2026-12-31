<script lang="ts">
import { SvelteSet } from "svelte/reactivity";
import { t } from "../../i18n";
import type { ProjectFile } from "../../store/files";
import { arrivalPaths, arrivalRows } from "../../workspace/arrival";
import { arrivalSentence } from "../../workspace/arrivalText";
import { optOutScope } from "../../workspace/optoutScope";
import { workspace } from "../../workspace/workspace.svelte";
import FileIcon from "../icons/FileIcon.svelte";
import Icon from "../icons/Icon.svelte";
import MenuButton from "../popover/MenuButton.svelte";
import { buildTree, type FolderNode, type TreeNode, visibleNodes } from "./tree";

/**
 * The project's files as a tree; folders fold, the main document is marked. The body of the left
 * side's panel `app.files` (EX0c2): the side (ui/command/PanelSide.svelte) draws its frame.
 */
let {
  files,
  current,
  onOpen,
  onOptOut,
  onResync,
  onVersions,
  isBinary,
}: {
  files: readonly ProjectFile[];
  current: string;
  /** `keepFocus`: opened with Space, the focus stays on the tree. */
  onOpen: (path: string, keepFocus?: boolean) => void;
  /** FD-6 « Ne pas synchroniser » on a file, or on a folder and what is in it. */
  onOptOut?: (path: string, folder: boolean) => void;
  /** FD-6 « Resynchroniser »: lifts the rule of a file or a folder. */
  onResync?: (path: string, folder: boolean) => void;
  /** BN-12 « Versions précédentes » of a binary file: it opens, with « Relire › Historique » on its versions. */
  onVersions?: (path: string) => void;
  /** Whether a file is a binary one of the project (the rows offer its versions). */
  isBinary?: (path: string) => boolean;
} = $props();

/** FD-6: the rows offer « Ne pas synchroniser » and « Resynchroniser » when the workspace handles both. */
const canSync = $derived(Boolean(onOptOut && onResync));

const collapsed = new SvelteSet<string>();
/** What each file on its way or refused says of itself (AR-5). */
const arriving = $derived(arrivalRows(workspace.arrival));
/** The files of the disk by path: the others a row is drawn for have no file yet (AR-2, AR-10). */
const listed = $derived(new Map(files.map((f) => [f.path, f])));
const rows = $derived(
  arrivalPaths(
    files.map((f) => f.path),
    workspace.arrival,
    arriving,
  ).map((path) => listed.get(path) ?? { path, size: 0, main: false }),
);
const nodes = $derived(visibleNodes(buildTree(rows), collapsed));

/** The row menus that are open, by path (a right click opens the one of the row). */
const menu: Record<string, boolean> = $state({});

/** Whether every file under `folder` is opted out: its row is shown as not synced. */
function folderOff(folder: FolderNode): boolean {
  const files = folder.children.flatMap((c) => (c.type === "file" ? [c.file] : []));
  const below = folder.children.filter((c): c is FolderNode => c.type === "folder");
  return (
    files.length + below.length > 0 &&
    files.every((f) => f.optOut === true) &&
    below.every(folderOff)
  );
}

/**
 * The ruled folder that is `folder` or above it (FM1A5-2): a folder under a rule offers to lift it, not to opt
 * out. Any file below tells: under a ruled folder they all name the outermost one, which is then `folder` or
 * above it; elsewhere they name none, or one deeper than `folder`.
 */
function ruleOver(folder: FolderNode): string | undefined {
  let node: TreeNode | undefined = folder;
  while (node?.type === "folder") node = node.children[0];
  const rule = node?.file.ruleFolder;
  return rule && `${folder.path}/`.startsWith(`${rule}/`) ? rule : undefined;
}

function context(e: MouseEvent, path: string) {
  e.preventDefault();
  menu[path] = true;
}

function toggle(path: string) {
  if (collapsed.has(path)) collapsed.delete(path);
  else collapsed.add(path);
}
</script>

<!-- `optOut` and `resync` say which of the two the menu offers; `rule` is the ruled folder a resync would lift. -->
{#snippet actions(
  path: string,
  name: string,
  folder: boolean,
  optOut: boolean,
  resync: boolean,
  rule: string | undefined,
)}
  <MenuButton data-el="files.actions" bind:open={() => menu[path] === true, (v) => (menu[path] = v)} label={t("sidebar.actions", { name })} name={t("sidebar.actions", { name })} align="end" width={220} triggerClass="more">
    {#snippet trigger()}<Icon name="more" size={14} />{/snippet}
    {#snippet children({ close })}
      {#if folder && optOut}
        <div class="cap" data-el="files.optout-preview">{t("files.optOut.preview", { count: optOutScope(files, path, true).covered })}</div>
      {/if}
      {#if optOut}
        <button data-el="files.optout" type="button" class="mi" role="menuitem" onclick={() => { close(); onOptOut?.(path, folder); }}>
          <span>{t("files.optOut")}</span>
        </button>
      {/if}
      {#if !folder && onVersions && isBinary?.(path)}
        <button data-el="files.versions" type="button" class="mi" role="menuitem" onclick={() => { close(); onVersions?.(path); }}>
          <span>{t("files.versions")}</span>
        </button>
      {/if}
      {#if resync}
        <button data-el="files.resync" type="button" class="mi" role="menuitem" onclick={() => { close(); onResync?.(path, folder); }}>
          <span>{rule ? t("files.resync.folder", { name: rule }) : t("files.resync")}</span>
        </button>
      {/if}
    {/snippet}
  </MenuButton>
{/snippet}

<div class="head"><h2>{t("sidebar.title")}</h2></div>
  <nav data-el="files.nav" aria-label={t("sidebar.files")}>
    <ul>
      {#each nodes as node (node.path)}
        <li style:--depth={node.depth} class="item">
          {#if node.type === "folder"}
            {@const open = !collapsed.has(node.path)}
            {@const off = folderOff(node)}
            <button data-el="files.folder" type="button" class="row folder" class:off aria-expanded={open} onclick={() => toggle(node.path)} oncontextmenu={(e) => context(e, node.path)}>
              <span class="chev" class:open><Icon name="right" size={12} /></span>
              <FileIcon folder />
              <span class="name">{node.name}</span>
              {#if off}<span class="cloud" title={t("files.notSynced.tip")}><Icon name="cloudoff" size={14} /></span>{/if}
            </button>
            {#if canSync}
              {@const rule = ruleOver(node)}
              {@render actions(node.path, node.name, true, !rule, Boolean(rule), rule)}
            {/if}
          {:else}
            <button data-el="files.file"
              type="button"
              class="row"
              class:sel={node.path === current}
              class:off={node.file.optOut}
              aria-current={node.path === current ? "page" : undefined}
              data-path={node.path}
              onclick={() => onOpen(node.path)}
              oncontextmenu={(e) => context(e, node.path)}
              onkeydown={(e) => {
                if (e.key !== " ") return;
                e.preventDefault();
                onOpen(node.path, true);
              }}
              onkeyup={(e) => {
                if (e.key === " ") e.preventDefault();
              }}
            >
              <span class="chev spacer"></span>
              <FileIcon path={node.file.path} />
              <span class="name">{node.name}</span>
              {#if node.file.main}<span class="tag">{t("sidebar.main")}</span>{/if}
              {#if node.file.optOut}
                {@const why = t(node.file.liftable ? "files.notSynced.tip" : "files.notSynced.builtin")}
                <span class="cloud" title={why} role="img" aria-label={why}><Icon name="cloudoff" size={14} /></span>
              {/if}
            </button>
            <!-- A built-in exclusion can be neither opted out nor lifted: only a binary file keeps a menu. -->
            {@const lifts = node.file.liftable === true}
            {@const versions = onVersions && isBinary?.(node.path)}
            <!-- A file with no copy here yet has nothing to opt out, only its versions. -->
            {@const optOut = listed.has(node.path) && !node.file.optOut}
            {#if canSync && !node.file.main && (optOut || lifts || versions)}
              {@render actions(node.path, node.name, false, optOut, lifts, node.file.ruleFolder)}
            {/if}
            {@const coming = arriving.get(node.path)}
            {#if coming}
              <!-- Beside the row's button, whose children have no role (AR-9). -->
              <span class="arrival" data-el="files.arrival">
                {#if coming.kind === "receiving" || coming.kind === "waiting"}
                  <span
                    class="track"
                    role="progressbar"
                    aria-label={node.name}
                    aria-valuemin="0"
                    aria-valuemax="100"
                    aria-valuenow={coming.percent}
                  >
                    <span class="fill" style:width="{coming.percent}%"></span>
                  </span>
                {/if}
                <span>
                  {coming.kind === "receiving"
                    ? t("files.arrival.percent", { percent: coming.percent })
                    : arrivalSentence(coming)}
                </span>
              </span>
            {/if}
          {/if}
        </li>
      {/each}
    </ul>
  </nav>

<style>
  .head {
    display: grid;
    place-items: center;
    height: 47px;
    flex: none;
  }
  h2 {
    margin: 0;
    font: 700 14.5px/1 var(--font-ui);
  }
  nav {
    flex: 1;
    min-height: 0;
    padding: 6px;
    overflow-y: auto;
  }
  ul {
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .item {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
  }
  .arrival {
    display: flex;
    grid-column: 1 / -1;
    align-items: center;
    gap: 8px;
    padding: 0 10px 4px calc(26px + var(--depth, 0) * 20px);
    color: var(--fg-dim);
    font-size: 12px;
    font-variant-numeric: tabular-nums;
  }
  /* The bar keeps a width beside a long sentence, which wraps instead. */
  .track {
    flex: 1 0 64px;
    height: 3px;
    overflow: hidden;
    border-radius: 2px;
    background: var(--hover-bg);
  }
  .fill {
    display: block;
    height: 100%;
    background: var(--suggested-bg);
  }
  .arrival > span:last-child {
    min-width: 0;
  }
  /* Forced colours drop backgrounds: the bar keeps an outline and a fill of the system's (WCAG 1.4.11). */
  @media (forced-colors: active) {
    .track {
      box-sizing: border-box;
      height: 6px;
      border: 1px solid CanvasText;
    }
    .fill {
      forced-color-adjust: none;
      background: Highlight;
    }
  }
  .item :global(.more) {
    opacity: 0;
    min-width: 28px;
    padding: 0 4px;
  }
  .item:hover :global(.more),
  .item:focus-within :global(.more),
  .item :global(.more[aria-expanded="true"]) {
    opacity: 1;
  }
  .row {
    box-sizing: border-box;
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    height: 36px;
    padding: 0 10px 0 calc(6px + var(--depth, 0) * 20px);
    border: 0;
    border-radius: var(--radius-small);
    background: transparent;
    color: inherit;
    font: inherit;
    text-align: start;
    cursor: default;
  }
  .row:hover {
    background: var(--hover-bg);
  }
  .row.off .name {
    color: var(--fg-dim);
  }
  .cloud {
    display: inline-grid;
    place-items: center;
    color: var(--fg-dim);
  }
  .row.sel {
    background: var(--selected-bg);
    font-weight: 600;
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .tag {
    color: var(--fg-dim);
    font-size: 12px;
    font-weight: 400;
  }
  .row.sel .tag {
    color: var(--fg);
  }
  .chev {
    display: inline-grid;
    place-items: center;
    width: 12px;
    color: var(--fg-dim);
    transition: transform var(--duration);
  }
  .chev.open {
    transform: rotate(90deg);
  }
  @media (prefers-reduced-motion: reduce) {
    .chev {
      transition: none;
    }
  }
</style>
