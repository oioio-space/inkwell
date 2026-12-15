import { describe, expect, it } from "vitest";
import { isElementSource, lint, listSites, pendingOf, shrinkProblems } from "./static";

const FORWARDER = `<script lang="ts">
let { id, ...rest }: { id: string; [key: \`data-\${string}\`]: string | undefined } = $props();
</script>
<button type="button" {...rest}>{id}</button>`;

const CALLER = `<script lang="ts">
import Fwd from "./Fwd.svelte";
let { location }: { location: string } = $props();
</script>
<header data-el="bar.header">
  <Fwd id="a" data-el={\`\${location}.a\`} />
  {#each [1, 2] as n (n)}<button type="button" data-el="bar.item">{n}</button>{/each}
  <div role="toolbar" aria-label="x"><a href="/x">x</a></div>
  <span onclick={() => {}}>y</span>
  <p>not listed</p>
</header>`;

describe("UX1-0a static list (H-1, H-2)", () => {
  it("UX1-0a H-1 the static list finds every interactive site and every call of a forwarding component", () => {
    const sites = listSites({ "ui/Fwd.svelte": FORWARDER, "ui/Bar.svelte": CALLER });
    const bar = sites.filter((s) => s.file === "ui/Bar.svelte");
    expect(bar.map((s) => s.tag)).toEqual(["header", "Fwd", "button", "div", "a", "span"]);
    expect(bar.find((s) => s.tag === "Fwd")?.el).toBe(`{\`\${location}.a\`}`);
    expect(bar.find((s) => s.tag === "button")).toMatchObject({ el: "bar.item", each: true });
    expect(bar.find((s) => s.tag === "header")).toMatchObject({
      el: "bar.header",
      each: false,
      line: 5,
    });
    // The forwarder's own button takes its caller's data-el.
    expect(sites.find((s) => s.file === "ui/Fwd.svelte")).toMatchObject({
      forwards: true,
      el: "{...rest}",
    });
    expect(lint(sites, { "ui/Bar.svelte": { count: 3 } })).toEqual([]);
  });

  it("UX1-0a H-1 a missing, malformed or duplicated data-el fails", () => {
    const one = (body: string) => listSites({ "ui/X.svelte": body });
    expect(lint(one(`<button type="button">x</button>`), {})[0]).toMatch(/without data-el/);
    expect(lint(one(`<button type="button" data-el="Bad">x</button>`), {})[0]).toMatch(
      /not surface.name/,
    );
    expect(
      lint(one(`<button data-el="a.b">x</button><button data-el="a.b">y</button>`), {})[0],
    ).toMatch(/already at/);
    expect(lint(one(`<button type="button" data-el="a.b">x</button>`), {})).toEqual([]);
  });

  it("UX1-0a H-2 the pending list only shrinks", () => {
    const sites = listSites({
      "ui/A.svelte": `<button>a</button><button>b</button>`,
      "ui/B.svelte": `<nav>x</nav>`,
    });
    const want = pendingOf(sites);
    expect(Object.fromEntries(Object.entries(want).map(([f, ids]) => [f, ids.length]))).toEqual({
      "ui/A.svelte": 2,
      "ui/B.svelte": 1,
    });
    const entry = (f: string) => ({
      count: want[f]?.length ?? 0,
      block: "UX1",
      sites: want[f] ?? [],
    });
    const pending = { "ui/A.svelte": entry("ui/A.svelte"), "ui/B.svelte": entry("ui/B.svelte") };
    expect(shrinkProblems(pending, sites, [pending])).toEqual([]);
    // Against a base: a site it does not list, a new file.
    // The same count at the base but other sites: one was swapped for another.
    const swapped = {
      ...pending,
      "ui/A.svelte": { ...entry("ui/A.svelte"), sites: ["x#1", "y#1"] },
    };
    expect(shrinkProblems(pending, sites, [swapped])[0]).toMatch(/not at the base/);
    const fewer = {
      ...pending,
      "ui/A.svelte": {
        ...entry("ui/A.svelte"),
        count: 1,
        sites: (want["ui/A.svelte"] ?? []).slice(0, 1),
      },
    };
    expect(shrinkProblems(pending, sites, [fewer])[0]).toMatch(/not at the base/);
    expect(shrinkProblems(pending, sites, [{ "ui/A.svelte": entry("ui/A.svelte") }])[0]).toMatch(
      /new since the base/,
    );
    // The list equals the sources: an entry with nothing left, a count or a site that differs.
    expect(
      shrinkProblems(
        { ...pending, "ui/C.svelte": { count: 1, block: "UX1", sites: ["x"] } },
        sites,
        [],
      )[0],
    ).toMatch(/remove the entry/);
    expect(
      shrinkProblems(
        { ...pending, "ui/A.svelte": { ...entry("ui/A.svelte"), count: 1 } },
        sites,
        [],
      ).length,
    ).toBeGreaterThan(0);
  });

  it("UX1-0a review a pending site swapped for another one is a new site", () => {
    const before = listSites({ "ui/A.svelte": `<button class="a">a</button><nav>x</nav>` });
    const base = {
      "ui/A.svelte": { count: 2, block: "UX1", sites: pendingOf(before)["ui/A.svelte"] ?? [] },
    };
    // Same count, another button: the swap is found.
    const after = listSites({ "ui/A.svelte": `<button class="b">b</button><nav>x</nav>` });
    const now = {
      "ui/A.svelte": { count: 2, block: "UX1", sites: pendingOf(after)["ui/A.svelte"] ?? [] },
    };
    expect(shrinkProblems(now, after, [base])[0]).toMatch(/not at the base/);
    // The same sites, moved or with other text: the same identities.
    const moved = listSites({
      "ui/A.svelte": `<p>intro</p><button class="a">autre</button>\n<nav>y</nav>`,
    });
    expect(shrinkProblems(base, moved, [base])).toEqual([]);
  });

  it("UX1-0a review a data-el expression is a literal template or a spread", () => {
    const one = (attr: string) =>
      lint(listSites({ "ui/X.svelte": `<button ${attr}>x</button>` }), {});
    expect(one("data-el={`${location}.${c.id}`}")).toEqual([]);
    expect(one('data-el={`${rest["data-el"]}.panel`}')).toEqual([]);
    expect(one("data-el={`format.${command.id}.tip`}")).toEqual([]);
    expect(one("data-el={pick(location)}")[0]).toMatch(/not a literal template/);
    expect(one("data-el={`${a ? b : c}.x`}")[0]).toMatch(/not a literal template/);
  });
});

describe("H-1 the walk reads the sources, never an in-test mutant copy", () => {
  it("H-1 a .svelte file is a source; a mutant copy (src/mutant.ts names it .mutant-<tag>-<hash>) is not", () => {
    expect(isElementSource("AskJoin.svelte")).toBe(true);
    expect(isElementSource("AskJoin.mutant-D1-fc631a87.svelte")).toBe(false);
    expect(isElementSource("files.svelte.ts")).toBe(false);
    expect(isElementSource("static.ts")).toBe(false);
  });
});
