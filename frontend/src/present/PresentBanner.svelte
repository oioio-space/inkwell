<script lang="ts">
import { t } from "../i18n";
import { useBanner } from "../ui/banners/banners.svelte";
import { presentSession as session } from "./session.svelte";

/** "Paul présente." with a button to follow: shown under the toolbar while someone else presents. */
// Watching the project's presenters lasts as long as this strip exists, whatever it shows.
$effect(() => session.watch());

useBanner("present", "information", () =>
  session.announced && !session.current
    ? {
        text: t("present.banner", { name: session.announced.name }),
        testid: "present-banner",
        actions: [
          {
            label: t("present.banner.follow"),
            testid: "present-banner-follow",
            suggested: true,
            run: () => session.start("follower"),
          },
        ],
      }
    : null,
);
</script>
