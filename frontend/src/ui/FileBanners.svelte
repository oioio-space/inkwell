<script lang="ts">
import { tick } from "svelte";
import { t } from "../i18n";
import type { AsideAnswer, FileBanner } from "../workspace/files.svelte";
import { readOnlyText } from "../workspace/readOnly";
import { workspace } from "../workspace/workspace.svelte";
import { type Posted, useBanners } from "./banners/banners.svelte";
import ConfirmDialog from "./ConfirmDialog.svelte";
import { focusContent } from "./focusContent";
import { notice } from "./notice.svelte";
import { resync } from "./resync";

/** How many files the banner names before « … »: the rest is in Fichiers. */
const NAMED = 3;

let busy = $state(false);
/** FD-4 « Fichier parti »: what « Oublier ce texte » asks about, while it asks. */
let forgetting = $state.raw<{ path: string; text: string } | undefined>();

async function run(action: () => Promise<void> | void) {
  busy = true;
  try {
    await action();
  } finally {
    busy = false;
    await tick();
    // GF-2: her answer took the button away: the keyboard is in the text or the table again.
    if (document.activeElement === document.body) focusContent();
  }
}

/** « Recréer » (FD-4 « Fichier parti »): says why when nothing was written. */
async function recreate(path: string) {
  try {
    if ((await workspace.recreateGone(path)) === "taken")
      notice.show(t("files.waiting.taken", { name: path }), "alert");
  } catch (err) {
    console.warn("recreate:", err instanceof Error ? err.message : "failed");
    notice.show(t("files.waiting.failed", { name: path }), "alert");
  }
}

/** « Oublier ce texte », once confirmed: says when the text could not be erased. */
async function forget(path: string, text: string) {
  try {
    await workspace.forgetGone(path, text);
  } catch (err) {
    console.warn("forget:", err instanceof Error ? err.message : "failed");
    notice.show(t("files.waiting.forget.failed", { name: path }), "alert");
  }
}

/** « Copier le texte »: she may rely on it to forget the text, so she is told whether it worked. */
async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text);
    notice.show(t("share.copied"));
  } catch {
    notice.show(t("search.error.copy"), "alert");
  }
}

// ED1: what happened to the project's other files, one banner each, shown by the banner host (never
// a toast: ED-14, ED-17). The two questions are « which version do you keep? ».
useBanners(() =>
  // The banner about the file shown comes first in its class (UX-3-2).
  workspace.fileBanners.map((banner) => ({
    // A « moved » banner is one per kept file (§14.8): a path moved twice has two.
    ...post(
      `file:${banner.kind}:${banner.kind === "moved" ? banner.aside : banner.path}`,
      banner.path,
      banner,
    ),
    here:
      banner.kind === "notShared"
        ? banner.files.some((f) => f.path === workspace.current)
        : banner.path === workspace.current ||
          (banner.kind === "elsewhere" && banner.at === workspace.current),
  })),
);

/**
 * ED-14's question on her file at `path`, « Garder le mien » or « Prendre la leur », with Go's answer to an earlier
 * « Prendre la leur » that left it there (never only a log: ED1 round 4, F5).
 */
/** Go's answer to an earlier « Prendre la leur » that left her file there, as a sentence ("" when none). */
function asideText(path: string, aside: AsideAnswer | undefined): string {
  if (!aside) return "";
  return aside.outcome === "taken"
    ? t("files.aside.taken", { aside: aside.name })
    : t(`files.aside.${aside.outcome}`, { name: aside.file ?? path });
}

function question(
  id: string,
  path: string,
  text: string,
  aside: AsideAnswer | undefined,
  source: "homonym" | "blob" = "homonym",
): Posted {
  const answer = asideText(path, aside);
  return {
    id,
    cls: "question",
    banner: {
      two: {
        source,
        name: path,
        text: [text, answer].filter(Boolean).join(" "),
        busy,
        onMine: () => run(() => workspace.keepMine(path)),
        onProject: () => run(() => workspace.takeTheirs(path)),
      },
    },
  };
}

/** BN-11: a reader's file replaced outside Inkwell: one sentence, one action (the take-theirs branch). */
function reader(id: string, path: string, aside: AsideAnswer | undefined): Posted {
  return {
    id,
    cls: "question",
    banner: {
      text: [t("files.heldReader", { name: path }), asideText(path, aside)]
        .filter(Boolean)
        .join(" "),
      tone: "warning",
      actions: [
        {
          label: t("versions.takeProject"),
          run: () => run(() => workspace.takeTheirs(path)),
          disabled: busy,
        },
      ],
    },
  };
}

const BOUND = { nodes: "boundNodes", chars: "boundChars", ranks: "boundRanks" } as const;

function post(id: string, path: string, banner: FileBanner): Posted {
  switch (banner.kind) {
    case "bound":
      return {
        id,
        // K8: a read-only reason, class « blocking », in the table's one sentence.
        cls: "blocking",
        banner: {
          text: readOnlyText(BOUND[banner.bound], path),
        },
      };
    case "elsewhere":
      // FO-9: her text is in the file of another name; said until she closes it.
      return {
        id,
        cls: "information",
        banner: {
          text: t("files.elsewhere", { name: path, at: banner.at }),
          actions: [{ label: t("external.close"), run: () => workspace.dismissElsewhere(path) }],
        },
      };
    case "waiting":
      // FD-4, ED-11: nothing to ask; it ends once her text is in the file. A state of a file she cannot write (K8, as
      // « bound »): about the file shown it comes before the access or sealed banner (L-8), and is announced. Never
      // before the access banner of a person the list does not name: that one carries her way back.
      return {
        id,
        cls:
          workspace.access === "removed" || workspace.access === "notNamed"
            ? "information"
            : "blocking",
        banner: { text: t("files.waiting", { name: path }) },
      };
    case "waitingGone":
      // FD-4 « Fichier parti »: her words are on no file: said as long as they wait, with what she can do of them.
      return {
        id,
        cls: "blocking",
        banner: {
          text: t(banner.free === false ? "files.waiting.replaced" : "files.waiting.gone", {
            name: path,
          }),
          tone: "warning",
          actions: [
            ...(banner.free
              ? [
                  {
                    label: t("external.recreate"),
                    disabled: busy,
                    run: () => run(() => recreate(path)),
                  },
                ]
              : []),
            { label: t("files.waiting.copy"), run: () => copy(banner.text) },
            {
              label: t("files.waiting.forget"),
              disabled: busy,
              run: () => {
                forgetting = { path, text: banner.text };
              },
            },
          ],
        },
      };
    case "homonym":
      return question(
        id,
        path,
        t("files.homonym", { name: path, theirs: banner.theirs }),
        banner.aside,
      );
    case "held":
      // ED-14 for one blob node (BN-5): her file holds the path; the two choices of a homonym.
      // A real divergence (another version came): the buttons say what they do (BN-11). A reader cannot write
      // (ED-11): her edit is held, never published, and the one action takes the project's version.
      return banner.reader
        ? reader(id, path, banner.aside)
        : question(id, path, t("files.held", { name: path }), banner.aside, "blob");
    case "unsafe":
      // §14.8: nothing was written, the file did not change; the next change of the document tries again.
      return {
        id,
        cls: "information",
        banner: { text: t("files.unsafe", { name: path }), tone: "warning" },
      };
    case "notShared": {
      // FD-8: one information banner for every file of the folder this device does not share, each
      // with its reason. Only the file shown can be synced again from here (the rows of Fichiers do
      // the others).
      // A file a built-in keeps out offers nothing: no lift could share it (FM1A5-4).
      const file = workspace.files.find((f) => f.path === workspace.current);
      const shown =
        file?.liftable && banner.files.some((f) => f.path === file.path && f.reason === "optedOut")
          ? file
          : undefined;
      const names = banner.files
        .slice(0, NAMED)
        .map((f) => t(`files.notShared.${f.reason}`, { name: f.path }))
        .concat(banner.files.length > NAMED ? ["…"] : [])
        .join(", ");
      return {
        id,
        cls: "information",
        banner: {
          text: t("files.notShared", { count: banner.files.length, names }),
          ...(shown
            ? {
                actions: [
                  {
                    label: shown.ruleFolder
                      ? t("files.resync.folder", { name: shown.ruleFolder })
                      : t("files.resync"),
                    run: () => run(() => resync(shown.path, false)),
                  },
                ],
              }
            : {}),
        },
      };
    }
    case "invalid":
      return {
        id,
        cls: "information",
        banner: { text: t("files.invalid", { name: path }), tone: "warning" },
      };
    case "unnamed":
      // A name from a peer that Go refuses: its controls and invisible characters are shown as �.
      return {
        id,
        cls: "information",
        banner: {
          text: t("files.unnamed", { name: path.replace(/[\p{Cc}\p{Cf}]/gu, "�") }),
          tone: "warning",
        },
      };
    case "moved":
      // K7: where Go moved her file, unshared (« Garder la version du projet »).
      return {
        id,
        cls: "information",
        banner: { text: t("files.aside.moved", { name: path, aside: banner.aside }) },
      };
    default:
      return {
        id,
        cls: "question",
        banner: {
          two: {
            source: "reader",
            name: path,
            text: t(banner.kept ? "files.kept" : "files.diverged", { name: path }),
            kept: banner.kept,
            canShare: banner.canShare,
            busy,
            onMine: () => workspace.keepUnshared(path),
            onProject: () => run(() => workspace.restoreShared(path)),
            onShare: () => run(() => workspace.shareMine(path)),
          },
        },
      };
  }
}
</script>

{#if forgetting}
  <ConfirmDialog
    el="files.forget"
    title={t("files.waiting.forget.title", { name: forgetting.path })}
    body={t("files.waiting.forget.body")}
    verb={t("files.waiting.forget")}
    danger
    answer={(yes) => {
      const asked = forgetting;
      forgetting = undefined;
      if (yes && asked) void run(() => forget(asked.path, asked.text));
    }}
  />
{/if}
