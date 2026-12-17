<script lang="ts">
import { LanguageService } from "../../../bindings/github.com/oioio-space/inkwell/internal/app/index";
import { switchLanguage, t, uiLocale } from "../../i18n";
import {
  type ExternalPolicy,
  SAVE_DELAYS,
  type SaveDelay,
  type SaveMode,
  settings,
} from "../../store/settings.svelte";
import Icon from "../icons/Icon.svelte";
import { focusBack } from "../shell/focusBack";
import { type LanguageState, languageOptions } from "./language";

/**
 * Preferences (a modal dialog). The values are stored in `settings`; what they change — when
 * files are written, what happens to outside edits — is applied by the saving work.
 */
let { open = $bindable(false) }: { open: boolean } = $props();
let dialog: HTMLDialogElement | undefined = $state();

$effect(() => {
  if (open && !dialog?.open) dialog?.showModal();
  if (!open && dialog?.open) dialog.close();
});

// The interface language (I18N1-b rule L-8): Go's state, read at each opening; a choice applies at once (L-7).
let language: LanguageState | undefined = $state();
$effect(() => {
  if (!open) return;
  LanguageService.State().then(
    (st) => {
      language = st;
    },
    (err: unknown) => console.warn("language:", err),
  );
});

async function chooseLanguage(choice: string) {
  try {
    // Go tells every window too (i18n:language); this one applies the answer it got, whichever comes first.
    const next = await LanguageService.Set(choice);
    language = next;
    await switchLanguage({
      lang: next.lang,
      dir: next.dir === "rtl" ? "rtl" : "ltr",
      chain: next.chain ?? [],
      version: next.version,
    });
  } catch (err) {
    console.warn("language:", err);
  }
}

const MODES: SaveMode[] = ["auto", "manual"];
const POLICIES: ExternalPolicy[] = ["ask", "import", "keep"];

function onChange(e: Event, set: (value: string) => void) {
  set((e.currentTarget as HTMLSelectElement).value);
}
</script>

<dialog
  data-el="prefs.dialog"
  bind:this={dialog}
  aria-labelledby="prefs-title"
  onclose={() => {
    open = false;
    focusBack();
  }}
>
  <header>
    <h2 id="prefs-title">{t("prefs.title")}</h2>
    <button type="button" class="close" aria-label={t("prefs.close")} onclick={() => (open = false)}>
      <span class="disc"><Icon name="close" size={12} /></span>
    </button>
  </header>

  <h3>{t("prefs.save.title")}</h3>
  <div class="card boxed">
    <div class="row">
      <span id="save-mode">{t("prefs.save.mode")}</span>
      <div class="tg" role="radiogroup" aria-labelledby="save-mode">
        {#each MODES as mode (mode)}
          <button
            type="button"
            role="radio"
            aria-checked={settings.saveMode === mode}
            onclick={() => settings.setSaveMode(mode)}
          >
            {t(`prefs.save.${mode}`)}
          </button>
        {/each}
      </div>
    </div>
    <label class="row" class:off={settings.saveMode === "manual"}>
      <span>{t("prefs.save.delay")}</span>
      <select
        class="btn"
        disabled={settings.saveMode === "manual"}
        value={String(settings.saveDelay)}
        onchange={(e) => onChange(e, (v) => settings.setSaveDelay(Number(v) as SaveDelay))}
      >
        {#each SAVE_DELAYS as seconds (seconds)}
          <option value={String(seconds)}>{t("prefs.save.seconds", { count: seconds })}</option>
        {/each}
      </select>
    </label>
  </div>
  <p class="note">{t("prefs.save.note")}</p>

  <h3>{t("prefs.external.title")}</h3>
  <div class="card boxed">
    <label class="row">
      <span class="text">
        <span>{t("prefs.external.when")}</span>
        <span class="sub">{t("prefs.external.hint")}</span>
      </span>
      <select
        class="btn"
        value={settings.externalPolicy}
        onchange={(e) => onChange(e, (v) => settings.setExternalPolicy(v as ExternalPolicy))}
      >
        {#each POLICIES as policy (policy)}
          <option value={policy}>{t(`prefs.external.${policy}`)}</option>
        {/each}
      </select>
    </label>
  </div>
  <p class="note">{t("prefs.external.note")}</p>

  <h3>{t("prefs.ui.title")}</h3>
  <div class="card boxed">
    <label class="row">
      <span>{t("prefs.language.label")}</span>
      <select
        class="btn"
        disabled={!language}
        value={language?.choice}
        onchange={(e) => onChange(e, (v) => void chooseLanguage(v))}
      >
        {#if language}
          {#each languageOptions(language, uiLocale()) as option (option.value)}
            <option value={option.value}>{option.label}</option>
          {/each}
        {/if}
      </select>
    </label>
  </div>
</dialog>

<style>
  dialog {
    box-sizing: border-box;
    width: min(520px, calc(100vw - 32px));
    max-height: calc(100vh - 32px);
    padding: 0 22px 22px;
    border: 0;
    border-radius: var(--radius-window);
    background: var(--window-bg);
    color: var(--fg);
    box-shadow:
      0 0 0 1px var(--border),
      0 12px 40px rgb(0 0 0 / 30%);
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 30%);
  }
  header {
    position: relative;
    display: grid;
    place-items: center;
    height: 56px;
    margin: 0 -22px;
  }
  h2 {
    margin: 0;
    font: 700 14.5px/1.3 var(--font-ui);
  }
  /* A 44 px target around a 26 px round button. */
  .close {
    position: absolute;
    inset-inline-end: 8px;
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
  h3 {
    margin: 20px 4px 8px;
    font: 700 14.5px/1.3 var(--font-ui);
  }
  .row {
    min-height: 52px;
    justify-content: space-between;
  }
  .row.off {
    opacity: 0.45;
  }
  .text {
    display: flex;
    flex-direction: column;
    line-height: 1.35;
  }
  .tg button {
    min-height: 36px;
  }
  select {
    min-height: var(--target-min);
    padding: 0 12px;
    font: inherit;
    font-weight: 600;
  }
  .note {
    margin: 8px 4px 0;
    color: var(--fg-dim);
    font-size: 13px;
    line-height: 1.5;
  }
</style>
