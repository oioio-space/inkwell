// @vitest-environment node
import { createHash } from "node:crypto";
import { next as A } from "@automerge/automerge";
import type { AutomergeUrl } from "@automerge/automerge-repo";
import fc from "fast-check";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { rng, type SimNet } from "../net/simnet";
import { materialize } from "../store/fileIndex";
import { fileGenesis, seedGenesis } from "../store/genesis";
import { SaveJournal } from "../store/journal";
import {
  type Device,
  type devices,
  line,
  live,
  mineInG,
  PROJECT,
  project,
  startAgain,
} from "./ed1kit";
import { type FileView, KEPT } from "./files.svelte";
import { MemoryStorage } from "./memoryStorage";

/**
 * FM1c-2a1, FO-3, FO-4, FO-9, FO-10 and FD-4 as one property (docs/protocol/spec.md §4.10.3), on the real FileDocs, the
 * real repos and the fake Go: whatever the order of what she does and what happens to her, each thing she typed is,
 * once all is quiet and after two more starts, exactly once in a file that is hers: the one at the path she typed in,
 * the one the page's banner names, or the file of the node her own file had become.
 *
 * One exclusion, FM1b-4k's: a keystroke typed after Go refused her file, or a node took it, and before her view changes
 * may be lost (its return to the file may be under way), never doubled nor misplaced. The commands are the ones this block's rules govern. Time is virtual and the hashes answer at once, so a
 * seed replays its run; a page dies hidden, as pagehide leaves it, between two requests to Go.
 */

const PATH = "notes.md";
const TEXT = "x\n";

/**
 * How her file stands at the start: « shared » already, « back » at the old path of the file it was, « beside » a node
 * at its path whose document nobody has sent, « apart » from that node, its document here at last but what she typed
 * before still hers (Go could not take her file), its view closed, or « new », not seen by any pass yet.
 */
const STARTS = ["shared", "back", "beside", "apart", "new"] as const;
type Start = (typeof STARTS)[number];

/** What happens to her: a pass, a node of another file here, its document, her own file's node here, or elsewhere. */
const EVENTS = ["pass", "here", "arrive", "same", "elsewhere"] as const;
type Event = (typeof EVENTS)[number];
type Late = boolean | "renamed";
type Command =
  | { do: "open" | "close" | "type" | "hide" | "settle" | Event }
  | { do: "wait"; ms: number }
  /** She opens her file and types at once, its document not built; `hide`: the page is hidden in the same moment. */
  | { do: "edit"; hide: boolean }
  /** Go answers `after` more requests, then waits; undefined: it answers all. */
  | { do: "slow"; after: number | undefined }
  /** Her file is open, `what` happens, and she types while Go is at its request number `after` of what follows. */
  | { do: "meanwhile"; what: Event; after: number }
  /**
   * The page ends and starts again. `late`: Go says her rights only a while after that start (ED-11); « renamed »: and a
   * peer renames her shared file before, if what she typed in it waits in the outbox.
   */
  | { do: "quit"; late?: Late }
  /** The tab is reloaded: Go gets `after` of the requests the page has under way. */
  | { do: "reload"; after: number; late?: Late }
  | { do: "refuse"; on: boolean };

/** One thing she typed. */
interface Token {
  text: string;
  /** The documents that were the shared file at PATH while they held it. */
  docs: Set<string>;
  /** The documents of her view, not shared here, that held it: a node may name one since (same file, same id). */
  own: Set<string>;
  /** Typed in a view whose text goes back to the file, begun or not (FM1b-4k). */
  returning: boolean;
}

/** How long after a start her rights are known, in ms, when they come late: the start's own work is over. */
const LATE = 1_000;

beforeEach(() => {
  vi.useFakeTimers({
    toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "performance", "Date"],
  });
  vi.spyOn(crypto, "getRandomValues").mockImplementation((b) => {
    const bytes = b as Uint8Array;
    for (let i = 0; i < bytes.length; i++) bytes[i] = Math.floor(random() * 256);
    return b;
  });
  vi.spyOn(crypto.subtle, "digest").mockImplementation(async (_, data) => {
    const d = createHash("sha256")
      .update(new Uint8Array(data as ArrayBuffer))
      .digest();
    return new Uint8Array(d).buffer;
  });
  vi.spyOn(console, "warn").mockImplementation(() => {});
});

/** One letter per keystroke, never the same twice: no merge of two texts can cut it. */
const LETTERS = [..."ABCDEFGHIJKLMNOPQRSTUVWXYZΑΒΓΔΕΖΗΘΙΚΛΜΝΞΟΠΡΣΤΥΦΧΨΩ"];

class World {
  a!: Device;
  b!: Device;
  net!: SimNet;
  all!: Device[];
  root!: AutomergeUrl;
  readonly storage = new MemoryStorage();
  readonly session = new Map<string, string>();
  readonly tokens: Token[] = [];
  /** The node of another file at PATH. */
  made: ReturnType<typeof fileGenesis> | undefined;
  page = 0;
  line = line();
  journal: SaveJournal | undefined;
  view: FileView | undefined;
  /** Counts the views: an opening that ends late never replaces a later one. */
  #ticket = 0;
  /** Whether Go refused her file, or a node took it, since her view opened: what the view holds goes back to the file. */
  #ended = false;
  /** The documents that are her file: of a view of hers, or claimed at PATH by her device (ED-15). */
  readonly #mine = new Set<string>();
  /** Those claimed at PATH, or that the page said her file is: hers wherever they are since (FO-9). */
  readonly #claimed = new Set<string>();
  /** The document of a file elsewhere that a view of her file opened on, unsaid: nothing typed in it is in place. */
  #wrong: string | undefined;

  async start(from: Start): Promise<void> {
    const p = await virtual(
      project(["a", "b"], { discover: true, start: false, ...this.#page("a") }),
    );
    Object.assign(this, { net: p.net, all: p.all, root: p.root, a: p.all[0], b: p.all[1] });
    const { disk } = this.a;
    const claim = disk.claimText.bind(disk);
    disk.claimText = async (...args) => {
      await claim(...args).catch((err: unknown) => {
        this.#ended ||= args[0] === PATH;
        throw err;
      });
      if (args[0] !== PATH) return;
      for (const set of [this.#mine, this.#claimed]) set.add(`automerge:${args[3]}`);
    };
    const settle = disk.settleClaim.bind(disk);
    disk.settleClaim = async (...args) => {
      this.#ended ||= args[0] === PATH && args[2] !== "attested";
      await settle(...args);
    };
    const save = this.storage.save.bind(this.storage);
    this.storage.save = async (key, data) => {
      this.#follow(); // what a return to the file put in its document is there now
      await save(key, data);
    };
    if (from === "shared" || from === "back") disk.files.set(PATH, TEXT);
    this.b.docs.start(this.b.index);
    if (from === "beside" || from === "apart") {
      await this.run({ do: "here" });
      await this.settle();
      disk.files.set(PATH, TEXT);
    }
    this.a.docs.start(this.a.index);
    this.#journalOf();
    await this.settle();
    if (from === "back") {
      this.b.index.change((g) => {
        for (const n of Object.values(g.nodes))
          if (String(n.name) === PATH) n.name = new A.ImmutableString("old.md");
      });
      mineInG(this.b);
      await this.settle();
    }
    disk.files.set(PATH, TEXT); // no pass has seen a new one
    if (from !== "apart") return;
    await this.run({ do: "refuse", on: true });
    await this.run({ do: "edit", hide: false });
    await this.settle();
    await this.run({ do: "arrive" });
    await this.settle();
    await this.run({ do: "close" });
    await this.settle();
    await this.run({ do: "refuse", on: false });
  }

  /** What a page of hers is made of: its own line to Go and its hand on the tab's session, dead with it. */
  #page(her: string): NonNullable<Parameters<typeof devices>[2]> {
    const mine = ++this.page;
    this.line = line();
    const { wrap } = this.line;
    return {
      storage: (id) => (id === her ? wrap(this.storage) : undefined),
      wire: (disk) => (this.a === undefined || disk === this.a.disk ? wrap(disk) : disk),
      session: this.#session(() => mine === this.page),
      idle: (run) => {
        const t = setTimeout(run, 0);
        return () => clearTimeout(t);
      },
      now: () => performance.now(), // clock-data: virtual time, moved by hand
      onReopen: (path) => {
        if (mine === this.page && path === PATH) this.#open();
      },
    };
  }

  #session(alive = () => true) {
    return {
      getItem: (k: string) => this.session.get(k) ?? null,
      setItem: (k: string, v: string) => void (alive() && this.session.set(k, v)),
      removeItem: (k: string) => void (alive() && this.session.delete(k)),
    };
  }

  #journalOf(): void {
    this.journal = new SaveJournal({
      storage: this.#session(),
      project: Buffer.from(PROJECT).toString("hex"),
    });
    this.journal.watch(this.a.repo);
  }

  /** Until nothing moves: bounded rounds of virtual time. */
  async settle(): Promise<void> {
    let before = "";
    for (let i = 0; i < 12; i++) {
      await vi.advanceTimersByTimeAsync(400);
      this.#follow();
      const { a, b } = this;
      const g = A.getHeads(a.index.doc()).join();
      const now = `${a.disk.log.length}|${b.disk.log.length}|${JSON.stringify([...a.disk.files])}|${g}`;
      if (now === before) return;
      before = now;
    }
  }

  #open(): void {
    const text = this.a.disk.files.get(PATH);
    if (text === undefined) return;
    const ticket = ++this.#ticket;
    void this.a.docs.open(PATH, text).then((view) => {
      if (ticket !== this.#ticket) return;
      const on = (v?: FileView) => v?.pending?.handle ?? v?.handle ?? v?.pending;
      if (on(view) !== on(this.view)) this.#ended = false;
      this.view = view;
      this.a.docs.release();
      this.#wrong = undefined;
      if (view.handle) this.#judge(view.handle);
      view.pending?.onReady((h) => this.#judge(h)); // as it is built: a node may name it next
      view.pending?.shown(); // painted: its document is built in the next idle moment
    });
  }

  /** What the document `url` of a view of her file is, as the view gets it: hers, another's, or of a file elsewhere. */
  #judge({ documentId, url }: { documentId: string; url: string }): void {
    const nodes = materialize(this.a.index.doc()).filter((p) => p.url === url);
    const here = this.#sharedUrl() === url || nodes.some((p) => p.plain === PATH);
    if (nodes.length > 0 && !here && !this.#toldIn(url)) this.#wrong = url;
    else if (url !== this.made?.url || !this.a.set.has(documentId)) this.#mine.add(url);
  }

  #sharedUrl(): string | undefined {
    return this.a.docs.paths.includes(PATH) ? this.a.docs.handleAt(PATH)?.url : undefined;
  }

  /** Whether the page says now that this document is where her file went (FO-9). */
  #toldIn(url: string): boolean {
    const at = this.a.docs.banners.find((x) => x.kind === "elsewhere" && x.path === PATH);
    const p = materialize(this.a.index.doc()).find((n) => n.url === url);
    if (at?.kind !== "elsewhere" || p?.path !== at.at) return false;
    for (const set of [this.#mine, this.#claimed]) set.add(url);
    return true;
  }

  #type(): void {
    const v = this.view;
    if (!v || v.readOnly) return;
    const token = (): Token => {
      const text = LETTERS[this.tokens.length] as string;
      const t = { text, docs: new Set<string>(), own: new Set<string>(), returning: this.#ended };
      this.tokens.push(t);
      return t;
    };
    const handle = v.pending ? v.pending.handle : v.handle;
    if (handle) {
      if (!handle.isReady() || typeof handle.doc()?.text !== "string") return;
      const t = token();
      const { docs } = this.a;
      if (this.#toldIn(handle.url) || this.#wrong !== handle.url) {
        // The view of a shared file follows it wherever it is renamed (FO-9).
        if (docs.paths.some((p) => docs.handleAt(p) === handle)) t.docs.add(handle.url);
        else if (this.#mine.has(handle.url)) t.own.add(handle.url);
      }
      handle.change((d) => A.splice(d, ["text"], 0, 0, t.text));
    } else if (v.pending && !v.pending.closed) {
      const t = token();
      v.pending.onReady((h) => {
        if (this.#wrong !== h.url && this.#mine.has(h.url)) t.own.add(h.url);
      });
      v.pending.edit([{ at: 0, remove: 0, put: t.text }]);
    }
  }

  /** `saveNow` (workspace.svelte.ts): the page is hidden, or goes. */
  hide(): void {
    this.journal?.write(this.a.repo);
    this.a.docs.writeNow();
    void this.journal?.flush(this.a.repo);
  }

  /**
   * The hidden page dies and another starts; `reload`: in the same tab, which keeps its session; `late`: it may not
   * write until its rights are known, and the view it then has is opened again.
   */
  async restart(reload: boolean, late: Late = false): Promise<void> {
    this.#follow();
    this.line.cut();
    this.page++; // dead: its session is out of its hands
    if (!reload) this.session.clear();
    this.view = undefined;
    this.#ticket++;
    const page = { discover: true, ...this.#page("a") };
    await virtual(
      startAgain(this.net, this.all, this.a, this.root, page, (a) => {
        this.a = a;
        a.locked = late !== false;
        if (late === "renamed") setTimeout(() => this.#rename(), LATE / 2);
        if (late) setTimeout(() => this.#rights(a), LATE);
      }),
    );
    this.#journalOf();
  }

  /** A peer renames the file shared at PATH: it is hers there, with what she typed in it that is in no other file. */
  #rename(): void {
    const url = this.#sharedUrl();
    const node = Object.values(this.b.index.doc().nodes).find((n) => String(n.url) === url);
    const waits = [...this.storage.data.keys()].some((k) => k.startsWith(KEPT));
    if (!url || !waits || String(node?.name) !== PATH) return;
    const others = [...this.a.disk.files].filter(([path]) => path !== PATH);
    for (const t of this.tokens)
      if (!others.some(([, text]) => text.includes(t.text))) t.docs.add(url);
    this.b.index.change((g) => {
      for (const n of Object.values(g.nodes))
        if (String(n.url) === url) n.name = new A.ImmutableString("moved.md");
    });
    mineInG(this.b);
  }

  #rights(a: Device): void {
    a.locked = false;
    if (a !== this.a) return; // that page is gone
    a.docs.rightsChanged();
    if (this.view) this.#open();
  }

  #node(id: string, name: string, url: string): void {
    this.b.index.change((g) => {
      g.nodes[id] = {
        type: new A.ImmutableString("text"),
        name: new A.ImmutableString(name),
        parent: null,
        url: new A.ImmutableString(url),
      };
    });
    mineInG(this.b);
  }

  async run(c: Command): Promise<void> {
    const { a, b } = this;
    const taken = () => materialize(b.index.doc()).some((p) => p.plain === PATH);
    switch (c.do) {
      case "open":
        this.#open();
        break;
      case "close":
        this.view = undefined;
        this.#ticket++;
        a.docs.leave();
        a.docs.release();
        break;
      case "type":
        this.#type();
        break;
      case "edit":
        if (!this.view) {
          this.#open();
          await vi.advanceTimersByTimeAsync(0);
        }
        this.#type();
        if (c.hide) this.hide();
        break;
      case "hide":
        this.hide();
        break;
      case "settle":
        await this.settle();
        break;
      case "wait":
        await vi.advanceTimersByTimeAsync(c.ms);
        break;
      case "slow":
        this.line.hold(c.after);
        break;
      case "meanwhile":
        if (!this.view) this.#open();
        await this.settle();
        this.line.hold(c.after);
        await this.run({ do: c.what });
        await this.settle();
        this.#type();
        this.line.hold();
        break;
      case "quit":
        this.line.hold();
        this.hide();
        await this.settle();
        await this.restart(false, c.late);
        break;
      case "reload":
        this.hide();
        this.line.cut(c.after, () => a.adapter.disconnect());
        this.line.hold();
        await vi.advanceTimersByTimeAsync(300);
        await this.restart(true, c.late);
        break;
      case "refuse":
        a.disk.onClaim = c.on
          ? () => {
              throw new Error("not now");
            }
          : undefined;
        break;
      case "pass":
        a.disk.emitListed();
        break;
      case "here":
        if (this.made || taken()) break;
        this.made = fileGenesis(PROJECT, PATH, TEXT, "0123456789abcdef0123456789abcdef");
        this.#node(this.made.nodeId, PATH, this.made.url);
        break;
      case "arrive":
        if (this.made) seedGenesis(b.repo, this.made);
        break;
      case "same":
        if (b.disk.files.has(PATH) || taken()) break;
        b.disk.files.set(PATH, TEXT);
        b.disk.emitListed();
        break;
      case "elsewhere": {
        // A writer takes the first id of her file for a node of its own.
        const one = fileGenesis(PROJECT, PATH, TEXT);
        if (!b.index.doc().nodes[one.nodeId]) this.#node(one.nodeId, "taken.md", one.url);
        break;
      }
    }
    // What she does next is an event of its own: the page ends its microtasks first.
    await new Promise((done) => setImmediate(done));
    this.#follow();
  }

  /** What is the shared file at PATH now, what her view shows, and what both hold. */
  #follow(): void {
    const url = this.#sharedUrl();
    const text = url && this.a.docs.handleAt(PATH)?.doc()?.text;
    if (url && text) for (const t of this.tokens) if (text.includes(t.text)) t.docs.add(url);
    const seen = this.view?.pending ? this.view.pending.handle : this.view?.handle;
    if (!seen?.isReady()) return;
    if (this.#wrong === seen.url && this.#toldIn(seen.url)) this.#wrong = undefined;
    if (this.#wrong === seen.url || !this.#mine.has(seen.url)) return;
    for (const t of this.tokens) if (seen.doc()?.text.includes(t.text)) t.own.add(seen.url);
  }

  /** The end: every cause of delay goes, the file is closed, all is quiet; then two more starts. */
  async end(): Promise<void> {
    this.line.hold();
    this.a.disk.onClaim = undefined;
    await this.settle();
    await this.run({ do: "close" });
    this.hide();
    await this.settle();
    for (let i = 0; i < 2; i++) {
      await this.run({ do: "pass" });
      await this.settle();
      this.hide();
      await this.settle();
      await this.restart(false);
      await this.settle();
    }
  }

  /** What breaks the property, in words; empty when it holds. */
  wrong(): string[] {
    const { docs, disk, index } = this.a;
    const said = docs.banners.flatMap((x) =>
      x.kind === "elsewhere" && x.path === PATH ? [x.at] : [],
    );
    const placed = materialize(index.doc());
    const pathOf = new Map(docs.paths.map((p) => [docs.handleAt(p)?.url ?? "", p]));
    return this.tokens.flatMap((t) => {
      const at = [...disk.files].flatMap(([path, text]) =>
        Array<string>(text.split(t.text).length - 1).fill(path),
      );
      const hers = placed.flatMap(({ url, plain }) =>
        t.docs.has(url) || (t.own.has(url) && (plain === PATH || this.#claimed.has(url)))
          ? [pathOf.get(url) ?? ""]
          : [],
      );
      if (at.length === 0) return t.returning ? [] : [`${t.text} is lost`];
      if (at.length > 1) return [`${t.text} is there ${at.length} times: ${at}`];
      const [path] = at as [string];
      return [PATH, ...said, ...hers].includes(path) ? [] : [`${t.text} is in ${path}, not hers`];
    });
  }
}

/** Runs `job` on virtual time. */
async function virtual<T>(job: Promise<T>): Promise<T> {
  let done = false;
  const end = () => {
    done = true;
  };
  job.then(end, end);
  while (!done) await vi.advanceTimersByTimeAsync(20);
  return job;
}

const some = <C extends Command["do"]>(...names: C[]) =>
  fc.constantFrom(...names).map((name) => ({ do: name }) as Command);

const late = fc.constantFrom<Late[]>(false, true, "renamed");
const command: fc.Arbitrary<Command> = fc.oneof(
  { weight: 5, arbitrary: some("type") },
  { weight: 3, arbitrary: some("open", "close") },
  { weight: 6, arbitrary: fc.boolean().map((hide): Command => ({ do: "edit", hide })) },
  { weight: 3, arbitrary: some("hide") },
  { weight: 4, arbitrary: some("settle") },
  {
    weight: 2,
    arbitrary: fc.constantFrom(0, 1, 20, 120).map((ms): Command => ({ do: "wait", ms })),
  },
  { weight: 8, arbitrary: some("pass", "here", "arrive", "same", "elsewhere") },
  {
    weight: 5,
    arbitrary: fc
      .record({ what: fc.constantFrom(...EVENTS), after: fc.nat(12) })
      .map((c): Command => ({ do: "meanwhile", ...c })),
  },
  {
    weight: 3,
    arbitrary: fc
      .option(fc.nat(8), { nil: undefined })
      .map((after): Command => ({ do: "slow", after })),
  },
  {
    weight: 2,
    arbitrary: fc.record({ after: fc.nat(12), late }).map((c): Command => ({ do: "reload", ...c })),
  },
  { weight: 1, arbitrary: late.map((l): Command => ({ do: "quit", late: l })) },
  { weight: 2, arbitrary: fc.boolean().map((on): Command => ({ do: "refuse", on })) },
);
const sequence = fc.tuple(
  fc.constantFrom(...STARTS),
  fc.array(command, { minLength: 4, maxLength: 16 }),
);

/** The random bytes of a run: the same each time it is replayed. */
let random = rng(1);

async function run(from: Start, commands: readonly Command[]): Promise<string[]> {
  random = rng(1);
  const w = new World();
  await w.start(from);
  for (const c of commands) await w.run(c);
  await w.end();
  const wrong = w.wrong();
  for (const d of live.splice(0)) {
    d.docs.stop();
    d.adapter.disconnect();
  }
  vi.clearAllTimers();
  return wrong;
}

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

/** Orders such a search found, each on a page that broke one rule: fixed, so that the rule keeps its proof. */
const FOUND: [rule: string, from: Start, commands: Command[]][] = [
  [
    "FO-4 the copy of a node that Go kept beside her file is taken back when a start gives the node that file",
    "back",
    [
      { do: "slow", after: 4 },
      { do: "same" },
      { do: "refuse", on: true },
      { do: "edit", hide: false },
      { do: "meanwhile", what: "arrive", after: 0 },
    ],
  ],
  [
    "FO-4 a node names the document of her view while its publication waits: it is that node, never a second one",
    "back",
    [
      { do: "slow", after: 4 },
      { do: "same" },
      { do: "meanwhile", what: "same", after: 0 },
      { do: "settle" },
      { do: "meanwhile", what: "pass", after: 0 },
    ],
  ],
  [
    "FD-4 the document of her file cannot be built: her keystrokes go to the file",
    "beside",
    [
      { do: "arrive" },
      { do: "type" },
      { do: "refuse", on: true },
      { do: "reload", after: 0 },
      { do: "edit", hide: false },
    ],
  ],
  [
    "FD-4 while her claim is pending the path is hers: the node beside it is not projected there",
    "apart",
    [
      { do: "slow", after: 0 },
      { do: "edit", hide: false },
      { do: "type" },
      { do: "reload", after: 6 },
      { do: "pass" },
      { do: "type" },
    ],
  ],
  [
    "FD-4 a copy the tab's journal brought back is judged at that start, not at a later one",
    "back",
    [
      { do: "slow", after: 2 },
      { do: "open" },
      { do: "type" },
      { do: "settle" },
      { do: "reload", after: 7 },
      { do: "open" },
      { do: "edit", hide: false },
      { do: "settle" },
      { do: "pass" },
    ],
  ],
  [
    "FO-4 a node names the document of her file while it is being built: it is judged again, never founded twice",
    "new",
    [
      { do: "refuse", on: true },
      { do: "same" },
      { do: "meanwhile", what: "pass", after: 0 },
      { do: "type" },
      { do: "reload", after: 0 },
      { do: "hide" },
      { do: "hide" },
      { do: "type" },
      { do: "pass" },
    ],
  ],
  [
    "FD-4 the mark of a copy stays until the G that names it is stored: a crash in between leaves her keystrokes told",
    "beside",
    [
      { do: "elsewhere" },
      { do: "open" },
      { do: "quit" },
      { do: "edit", hide: false },
      { do: "reload", after: 9 },
    ],
  ],
  [
    "FO-4 the copy of a node that this page follows no more, Go having refused the node a path, is taken back too",
    "beside",
    [
      { do: "quit", late: true },
      { do: "edit", hide: false },
      { do: "arrive" },
      { do: "wait", ms: 120 },
      { do: "slow", after: 0 },
      { do: "close" },
      { do: "meanwhile", what: "pass", after: 5 },
      { do: "meanwhile", what: "pass", after: 0 },
    ],
  ],
  [
    "FO-4 Go refused the node a path that her file held: once the file is that node's, the refusal holds no more",
    "beside",
    [
      { do: "arrive" },
      { do: "reload", after: 0, late: true },
      { do: "meanwhile", what: "arrive", after: 2 },
      { do: "elsewhere" },
    ],
  ],
  [
    "FD-4 a peer renames her shared file while what she typed in it waits for her rights: it goes into that file",
    "apart",
    [{ do: "elsewhere" }, { do: "reload", after: 12, late: "renamed" }],
  ],
];

FOUND.forEach(([rule, from, commands], i) => {
  it(`FM1c2a1-M${i + 2} ${rule}`, async () => {
    expect(await run(from, commands)).toEqual([]);
  });
});

/**
 * The runs of the gate: fixed, so that a failure replays, and few per seed, so that none needs a time of its own on
 * a slow machine; after the orders above, which take the time a first run costs. A longer search raises these two by
 * hand, and drops `endOnFailure` to shrink what it finds.
 */
const SEEDS = 60;
const RUNS = 5;

for (let seed = 1; seed <= SEEDS; seed++)
  it(`FM1c2a1-M1 FO-3 FO-4 FO-9 FO-10 FD-4 whatever the order, what she typed is once in a file of hers two starts later (seed ${seed})`, async () => {
    const held = fc.asyncProperty(sequence, async ([from, commands]) => {
      expect(await run(from, commands)).toEqual([]);
    });
    await fc.assert(held, { seed, numRuns: RUNS, endOnFailure: true });
  });
