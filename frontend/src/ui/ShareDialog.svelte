<script lang="ts">
import { untrack } from "svelte";
import { Session } from "../../bindings/github.com/oioio-space/inkwell/internal/app/index";
import { t } from "../i18n";
import { errorText } from "../i18n/errors";
import { clockTime } from "../i18n/intl";
import { workspace } from "../workspace/workspace.svelte";
import AskJoin from "./AskJoin.svelte";
import Icon from "./icons/Icon.svelte";
import { inviteRequests } from "./inviteRequests.svelte";
import JoinConfirmDialog from "./JoinConfirmDialog.svelte";
import JoinRequests from "./JoinRequests.svelte";
import WordList from "./WordList.svelte";

let { open = $bindable(false) }: { open: boolean } = $props();
let dialog: HTMLDialogElement | undefined = $state();
let address = $state("");
let copied = $state(false);
/** Whether Go has answered, for this opening, what became of the invitation shown (J-8). */
let checked = $state(false);
let asking = $state(false);
let nearbyVisible = $state(false);
let visibleUntil = $state("");
let nearbyError = $state("");
let visibilityLoaded = $state(false);
/** This device's four words, read to the person who asks to join while it is visible (spec §8.9.6, AV-4). */
let ownWords = $state<string[]>([]);

const hostHelp = $derived(
  {
    loading: t("share.host.loading"),
    admin: t("share.host.help"),
    nonAdmin: t("share.host.adminOnly"),
    notMember: t("share.host.notMember"),
  }[workspace.inviteState],
);
const foreign = $derived(workspace.inviteState === "notMember");

$effect(() => {
  if (open && !dialog?.open) dialog?.showModal();
  if (!open && dialog?.open) dialog.close();
});

// The invitation shown is the one Go still holds, never a used or expired one (PC1b, rule J-8):
// at each opening it shows only once Go has answered, so a spent one never flashes by.
// The outcomes of the requests answered here stay while this dialog is open (a toast would sit under it).
$effect(() => {
  inviteRequests.dialogOpen = open;
  if (!open) inviteRequests.clearOutcomes();
});

$effect(() => {
  if (!open) return;
  checked = false;
  // Once per opening: a new invitation made here is open, and is not asked about again.
  untrack(() => void workspace.refreshInvitation().finally(() => (checked = true)));
});

$effect(() => {
  if (!nearbyVisible || !visibleUntil) return;
  const until = Date.parse(visibleUntil);
  if (!Number.isFinite(until)) return;
  const timer = setTimeout(
    () => {
      nearbyVisible = false;
      visibleUntil = "";
    },
    Math.max(0, until - Date.now()),
  );
  return () => clearTimeout(timer);
});

// The words are shown only while the device is visible nearby: they are what a person at the other device compares.
$effect(() => {
  if (!nearbyVisible) {
    ownWords = [];
    return;
  }
  let current = true;
  Session.OwnWords()
    .then((words) => {
      if (current) ownWords = words ?? [];
    })
    .catch(() => undefined);
  return () => {
    current = false;
  };
});

$effect(() => {
  if (!open) return;
  visibilityLoaded = false;
  void Promise.all([Session.Visible(), Session.VisibleUntil()])
    .then(([visible, until]) => {
      visibleUntil = deadline(until);
      nearbyVisible = visible;
    })
    .catch(() => undefined)
    .finally(() => (visibilityLoaded = true));
});

/** The end of the window as Go sends it, or "" when the window is closed (Go's zero time, year 1). */
function deadline(until: string): string {
  return Date.parse(until) > 0 ? until : "";
}

/**
 * Keeps the name and gives it to Go at once: while the window is open the next Hello says it (a name cleared stops
 * being served), while it is closed Go ignores it and the next opening takes its own (spec §8.9.1).
 */
function rename(value: string) {
  workspace.setName(value);
  Session.SetVisibleName(workspace.chosenName).catch(() => undefined);
}

async function toggleNearby() {
  const next = !nearbyVisible;
  nearbyError = "";
  try {
    await Session.SetVisible(next, workspace.chosenName);
    // The deadline first: the timer below reads both, and a stale one (Go's zero time while the window was closed)
    // would end the window the moment it opens.
    visibleUntil = next ? deadline(await Session.VisibleUntil()) : "";
    nearbyVisible = next;
  } catch (e) {
    nearbyError = errorText(e);
  }
}

// A dropped invitation is used (PC1b, rule J-2): its text leaves the field.
$effect(() => {
  if (workspace.joinCancelled) address = "";
});

async function copy() {
  await navigator.clipboard.writeText(workspace.invitation);
  copied = true;
  setTimeout(() => (copied = false), 1500);
}

async function join(e: SubmitEvent) {
  e.preventDefault();
  await workspace.join(address);
  // An invitation into another document waits for the confirmation, over this dialog.
  if (!workspace.error && !workspace.joinOffer) open = false;
}
</script>

{#snippet hostCards()}
  <label class="boxed card name">
    <span class="row">
      <span>{t("share.name")}</span>
      <input data-el="share.name" class="field"
        value={workspace.myName}
        maxlength="40"
        autocomplete="nickname"
        onchange={(e) => rename(e.currentTarget.value)}
      />
    </span>
  </label>

  <section data-el="share.host-card" class="boxed card">
    <div class="row">
      <span>{hostHelp}</span>
      <button data-el="share.host" type="button" class="btn" disabled={!workspace.mayInvite} onclick={() => workspace.host()}>{t("share.host")}</button>
    </div>
    {#if !checked}
      <!-- Go is asked what became of the invitation: nothing is offered meanwhile. -->
    {:else if workspace.invitation && workspace.invitationState !== "open"}
      <div data-el="share.invitation-state" class="row" role="status">
        <span>{t(workspace.invitationState === "expired" ? "share.expired" : "share.used")}</span>
        <button data-el="share.renew" type="button" class="btn" disabled={!workspace.mayInvite} onclick={() => workspace.host()}>{t("share.renew")}</button>
      </div>
    {:else if workspace.invitation}
      <div class="row">
        <input data-el="share.invitation"
          class="field invitation"
          readonly
          aria-label={t("share.invitation")}
          value={workspace.invitation}
          onfocus={(e) => e.currentTarget.select()}
        />
        <button data-el="share.copy" type="button" class="btn flat" onclick={copy}>
          {copied ? t("share.copied") : t("share.copy")}
        </button>
      </div>
    {/if}
  </section>

  <section data-el="share.nearby-host" class="boxed card nearby-host" data-testid="nearby-host">
    <label class="row">
      <span>{t("share.visible")}</span>
      <input data-el="share.nearby-visible" type="checkbox" class="check" checked={nearbyVisible} disabled={!workspace.mayInvite || !visibilityLoaded} data-testid="nearby-visible" onchange={toggleNearby} />
    </label>
    {#if nearbyVisible && visibleUntil}<p class="note in-card">{t("share.visible.until", { time: clockTime(visibleUntil) })}</p>{/if}
    {#if nearbyVisible && ownWords.length}
      <WordList data-el="share.visible-words" title={t("share.visible.words")} help={t("share.visible.wordsHelp")} words={ownWords} testid="visible-words" />
    {/if}
    {#if nearbyError}<p data-el="share.nearby-error" class="error in-card" role="alert">{nearbyError}</p>{/if}
  </section>
{/snippet}

<dialog data-el="share.dialog" bind:this={dialog} onclose={() => (open = false)} aria-labelledby="share-title">
  <header data-el="share.header">
    <h2 id="share-title">{t("share.title")}</h2>
    <button data-el="share.close" type="button" class="close" aria-label={t("share.close")} onclick={() => (open = false)}>
      <span class="disc"><Icon name="close" size={12} /></span>
    </button>
  </header>

  <!-- What waits for the person comes first, in the markup as on screen, so its buttons are in view without scrolling
       and the keyboard reaches them first: the requests to answer, then the request this person made. -->
  {#if inviteRequests.visible}<JoinRequests />{/if}
  {#if !asking}{@render hostCards()}{/if}
  <AskJoin bind:asking dialogOpen={open} name={workspace.myName} onClose={() => (open = false)} onJoined={workspace.followJoin} />
  {#if asking}{@render hostCards()}{/if}

  <form data-el="share.join-card" class="boxed card" onsubmit={join}>
    <label class="row">
      <span>{foreign ? t("share.join.foreignHelp") : t("share.join.help")}</span>
      <input data-el="share.join-address" class="field"
        bind:value={address}
        placeholder={t("share.join.placeholder")}
        spellcheck="false"
        required
      />
    </label>
    <div class="row end">
      <button data-el="share.join" type="submit" class="sug" disabled={workspace.joining} aria-busy={workspace.joining}>
        {t("share.join")}
      </button>
    </div>
    <!-- While the person who invites answers, the card says so; before, that a join into another
         document restarts Inkwell and keeps the current one (PC1b, rule J-2; in a copy of this
         one it does not); after « Annuler », that the invitation is used; after a failed attempt,
         only the error below. -->
    {#if workspace.joining}
      <p data-el="share.joining" class="note in-card" role="status">{t("join.connecting")}</p>
    {:else if workspace.joinCancelled}
      <p data-el="share.join-cancelled" class="note in-card" role="status">{t("join.cancelled")}</p>
    {:else if !foreign && !workspace.error}
      <p class="note in-card">{t("join.restart.note")} {t("join.restart.kept")}</p>
    {/if}
  </form>

  {#if workspace.error}
    <p data-el="share.error" class="error" role="alert">{workspace.error}</p>
  {/if}
  <p class="note">{t("share.trust")}</p>
</dialog>

{#if workspace.joinOffer}
  <JoinConfirmDialog
    offer={workspace.joinOffer}
    busy={workspace.leaving}
    onyes={() => workspace.confirmJoin()}
    onno={() => workspace.cancelJoin()}
  />
{/if}

<style>
  dialog {
    box-sizing: border-box;
    width: min(480px, calc(100vw - 32px));
    padding: var(--space-4);
    border: 0;
    border-radius: var(--radius);
    background: var(--window-bg);
    color: var(--fg);
    box-shadow:
      0 0 0 1px var(--border),
      0 12px 32px rgb(0 0 0 / 25%);
  }
  /* A column, so the card that waits for the person can come first (order) and the cards keep one gap. */
  dialog[open] {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 30%);
  }
  header {
    position: relative;
    display: grid;
    place-items: center;
    min-height: 34px;
  }
  h2 {
    margin: 0;
    font: 700 14.5px/1.3 var(--font-ui);
  }
  /* A 44 px target around a 26 px round button. */
  .close {
    position: absolute;
    inset-inline-end: -10px;
    display: grid;
    place-items: center;
    width: var(--target-min);
    height: var(--target-min);
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--fg);
  }
  .disc {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border-radius: 50%;
    background: var(--btn-bg);
  }
  .boxed {
    display: block;
    margin: 0;
  }
  .nearby-host { display: block; }
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    min-height: var(--target-min);
    padding: var(--space-2) var(--space-3);
  }
  .row > span {
    font-size: 14px;
  }
  .end {
    justify-content: flex-end;
  }
  /* A checkbox is a small control at the end of its row: the row (a label) is the 44 px target. */
  .check {
    flex: none;
    width: 22px;
    min-height: 0;
    height: 22px;
    padding: 0;
    accent-color: var(--accent);
  }
  .invitation {
    flex: 1 1 auto;
    min-width: 0;
    font: 13px var(--font-mono);
    text-overflow: ellipsis;
  }
  dialog :global(.btn),
  dialog :global(.sug) {
    min-height: var(--target-min);
  }
  .error {
    color: var(--warning);
    font-size: 14px;
  }
  .note {
    margin: var(--space-2) 0 0;
    color: var(--fg-dim);
    font-size: 13px;
  }
  .in-card {
    margin: 0;
    padding: 0 var(--space-3) var(--space-2);
  }
</style>
