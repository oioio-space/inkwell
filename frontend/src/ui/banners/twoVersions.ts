import { t } from "../../i18n";
import type { BannerAction, TwoVersions } from "./banners.svelte";

/**
 * The buttons of a « two versions » question, two at most (BN-1). The same two verbs for every
 * source (K6b, glossary): « Garder ma version » keeps the person's own (the outside edit, her file,
 * her copy), « Garder la version du projet » the one the project holds; the banner's sentence says
 * which is which. Once her copy is kept and she may write, the
 * second button shares it.
 */
export function twoActions(two: TwoVersions): BannerAction[] {
  // ED-14 amended (BN-11): the question of a real divergence at a blob path says what each button does, and neither
  // is the primary style: no default on a choice that sets her bytes or the project's aside.
  if (two.source === "blob")
    return [
      {
        label: t("versions.keepMineShare"),
        run: two.onMine,
        disabled: two.busy || two.mineDisabled,
      },
      { label: t("versions.keepReceived"), run: two.onProject, disabled: two.busy },
    ];
  const mine: BannerAction = {
    label: t("versions.keepMine"),
    run: two.onMine,
    suggested: true,
    disabled: two.busy || two.mineDisabled,
  };
  const project: BannerAction = {
    label: t("versions.keepProject"),
    run: two.onProject,
    disabled: two.busy,
  };
  if (two.source !== "reader" || !two.kept) return [mine, project];
  if (!(two.canShare && two.onShare)) return [project];
  return [
    project,
    { label: t("versions.share"), run: two.onShare, suggested: true, disabled: two.busy },
  ];
}
