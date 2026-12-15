<script lang="ts">
import { t } from "../i18n";
import type { AsideAnswer, FileBanner } from "../workspace/files.svelte";
import { readOnlyText } from "../workspace/readOnly";
import { workspace } from "../workspace/workspace.svelte";
import { type Posted, useBanners } from "./banners/banners.svelte";

/** How many files the banner names before « … »: the rest is in Fichiers. */
const NAMED = 3;

let busy = $state(false);

async function run(action: () => Promise<void> | void) {
  busy = true;
  try {
    await action();
  } finally {
    busy = false;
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
        : banner.path === workspace.current,
  })),
);

/**
 * ED-14's question on her file at `path`, « Garder le mien » or « Prendre la leur », with Go's answer to an earlier
 * « Prendre la leur » that left it there (never only a log: ED1 round 4, F5).
 */
function question(id: string, path: string, text: string, aside: AsideAnswer | undefined): Posted {
  const answer = !aside
    ? ""
    : aside.outcome === "taken"
      ? t("files.aside.taken", { aside: aside.name })
      : t(`files.aside.${aside.outcome}`, { name: path });
  return {
    id,
    cls: "question",
    banner: {
      two: {
        source: "homonym",
        name: path,
        text: [text, answer].filter(Boolean).join(" "),
        busy,
        onMine: () => run(() => workspace.keepMine(path)),
        onProject: () => run(() => workspace.takeTheirs(path)),
      },
    },
  };
}

function post(id: string, path: string, banner: FileBanner): Posted {
  switch (banner.kind) {
    case "bound":
      return {
        id,
        // K8: a read-only reason, class « blocking », in the table's one sentence.
        cls: "blocking",
        banner: {
          text: readOnlyText(banner.bound === "nodes" ? "boundNodes" : "boundChars", path),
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
      return question(id, path, t("files.held", { name: path }), banner.aside);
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
      const shown = banner.files.find(
        (f) => f.path === workspace.current && f.reason === "optedOut",
      );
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
                    label: t("files.resync"),
                    run: () => run(() => workspace.resync(shown.path)),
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
