import { untrack } from "svelte";

/**
 * The one banner state (L-8, §4.11). Every source posts here; the host shows the first banner by
 * L-8's order and lists the rest. Order: critical, then questions (oldest first), then the other
 * states that block writing, then information; inside a class, a banner about the file shown comes
 * first (its question is the one answered there: ED1 UX-3-2), then the first posted.
 */
export type BannerClass = "critical" | "question" | "blocking" | "information";

export interface BannerAction {
  label: string;
  run: () => void | Promise<void>;
  /** BN-3: the answer expected to a question. */
  suggested?: boolean;
  disabled?: boolean | undefined;
  testid?: string;
}

/** A sentence and at most two actions (BN-1). */
export interface TextBanner {
  text: string;
  tone?: "info" | "warning";
  actions?: BannerAction[];
  /** `data-testid` of the sentence. */
  testid?: string;
}

/** What the « two versions » component needs; each source supplies its own callbacks. */
export interface TwoVersions {
  source: "outside" | "homonym" | "reader" | "blob";
  /** The file's name, for the sentence. */
  name: string;
  text: string;
  /** ED-17: the reader's copy was kept unshared. */
  kept?: boolean;
  /** ED-17: she may write now, so her kept copy can be shared. */
  canShare?: boolean;
  busy?: boolean;
  /** « Ma version »: integrates the outside edit, keeps her file, keeps her copy unshared. */
  onMine: () => void | Promise<void>;
  /** « La version du projet »: rewrites the file from the document, takes the shared file, restores it. */
  onProject: () => void | Promise<void>;
  onShare?: () => void | Promise<void>;
  /** The outside edit is not integrated while the project is locked (N-3). */
  mineDisabled?: boolean;
}

export type Banner = TextBanner | { two: TwoVersions };

export interface Entry {
  id: string;
  cls: BannerClass;
  seq: number;
  /** It is about the file shown. */
  here: boolean;
  banner: Banner;
}

const RANK: Record<BannerClass, number> = { critical: 0, question: 1, blocking: 2, information: 3 };

/** A critical state, a question or a blocking state is announced at once; information is not. */
export const alerting = (cls: BannerClass): boolean => cls !== "information";

export class Banners {
  #seq = 0;
  #items = $state.raw<Entry[]>([]);

  /** Every banner in L-8's order. */
  readonly all = $derived(
    [...this.#items].sort(
      (a, b) => RANK[a.cls] - RANK[b.cls] || Number(b.here) - Number(a.here) || a.seq - b.seq,
    ),
  );
  /** The one banner on screen. */
  readonly shown = $derived<Entry | undefined>(this.all[0]);
  /** The banners behind the button, in order. */
  readonly others = $derived(this.all.slice(1));
  /** The questions among them: L-8b counts them first. */
  readonly questions = $derived(this.others.filter((e) => e.cls === "question").length);

  /**
   * Shows a banner under `id`, or updates the one already there (it keeps its place in line).
   * Returns the function that withdraws it (BN-2: a banner goes when its state ends). `here`: it is
   * about the file shown.
   */
  post(id: string, cls: BannerClass, banner: Banner, here = false): () => void {
    untrack(() => {
      const known = this.#items.find((e) => e.id === id);
      const entry = { id, cls, seq: known?.seq ?? ++this.#seq, here, banner };
      this.#items = known
        ? this.#items.map((e) => (e.id === id ? entry : e))
        : [...this.#items, entry];
    });
    return () => this.withdraw(id);
  }

  withdraw(id: string): void {
    untrack(() => {
      if (this.#items.some((e) => e.id === id))
        this.#items = this.#items.filter((e) => e.id !== id);
    });
  }
}

/** The app's banners. */
export const banners = new Banners();

export interface Posted {
  id: string;
  cls: BannerClass;
  banner: Banner;
  /** It is about the file shown: first in its class. */
  here?: boolean;
}

/**
 * A source of banners, called while a component is set up: `list` says which are due now and the
 * state they read re-posts them. A banner no longer due is withdrawn, and all of them when the
 * component goes. An id posted again keeps its place in line, so a changing sentence never jumps.
 */
export function useBanners(list: () => Posted[], bus: Banners = banners): void {
  const owned = new Set<string>();
  $effect(() => {
    const due = list();
    untrack(() => {
      const ids = new Set(due.map((p) => p.id));
      for (const id of owned) {
        if (ids.has(id)) continue;
        bus.withdraw(id);
        owned.delete(id);
      }
      for (const p of due) {
        bus.post(p.id, p.cls, p.banner, p.here);
        owned.add(p.id);
      }
    });
  });
  $effect(() => () => {
    for (const id of owned) bus.withdraw(id);
    owned.clear();
  });
}

/** One banner, or none while `due` returns null; `here`: it is about the file shown. */
export function useBanner(
  id: string,
  cls: BannerClass,
  due: () => Banner | null | undefined,
  bus: Banners = banners,
  here = false,
): void {
  useBanners(() => {
    const banner = due();
    return banner ? [{ id, cls, banner, here }] : [];
  }, bus);
}
