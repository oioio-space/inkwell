// @vitest-environment node
import { next as A } from "@automerge/automerge";
import type { DocHandle } from "@automerge/automerge-repo";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SimNet } from "./simnet";
import { heads, Kit, real } from "./testkit";

// FM1b-4m1 (docs/protocol/spec.md §5.5 rule L, §9.4 « Droit rendu »): a change refused because its author could not
// write reaches everyone once the right is back, with no key typed and no restart. Real adapters and repos on the
// simulated net.

interface Doc {
  text: string;
}
const kit = new Kit();
/** How long a change waits for its coverage here; the date stands still, so none expires but when a test says so. */
const WAIT_MS = 50;
beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
});
afterEach(async () => {
  vi.useRealTimers();
  await kit.shutdown();
});

const type = (h: DocHandle<Doc>, s: string) =>
  h.change((d) => A.splice(d as A.Doc<Doc>, ["text"], h.doc().text.length, 0, s));

/**
 * Lets the net run, a quiet round at a time, until `ok`; bounded by rounds and steps, never by the clock (method v2
 * rule 16). A net that never goes quiet fails here: the peers send each other messages without end.
 */
async function until(net: SimNet, ok: () => boolean, what: string): Promise<void> {
  for (let round = 0; round < 25 && !ok(); round++) await net.settle({ maxSteps: 120 });
  expect(ok(), what).toBe(true);
}

/** Alice, who leads the project, Bob and Carol hold one document of Bob's; `refused` counts what each one refused. */
async function trio() {
  const net = new SimNet(1);
  const refused = new Map<string, number>();
  const ids = ["alice", "bob", "carol"];
  const all = ids.map((id) =>
    kit.device(real, net, id, {
      coverageWaitMs: WAIT_MS,
      onDrop: (r) => {
        if (r.startsWith("coverage ")) refused.set(id, (refused.get(id) ?? 0) + 1);
      },
    }),
  );
  net.link("alice", "bob");
  net.link("alice", "carol");
  net.link("bob", "carol");
  await net.settle();
  const [alice, bob, carol] = all as [(typeof all)[0], (typeof all)[0], (typeof all)[0]];
  const hers = bob.repo.create<Doc>({ text: "one " });
  const handles = [
    hers,
    await alice.repo.find<Doc>(hers.url),
    await carol.repo.find<Doc>(hers.url),
  ];
  const same = () => new Set(handles.map(heads)).size === 1;
  await until(net, same, "the document did not reach everyone");
  await net.settle();
  const texts = () => handles.map((h) => h.doc().text);
  /** The date goes on until each of `who` refused something for want of its coverage. */
  const refusedBy = async (who: string[]) => {
    refused.clear();
    const expired = () => {
      vi.setSystemTime(Date.now() + WAIT_MS); // whoever holds it by now waits no longer
      return who.every((id) => refused.has(id));
    };
    await until(net, expired, "nothing was refused");
    await net.settle();
  };
  /** Alice makes `peer` a reader, who types on before the screen says so: Alice and Carol refuse it. */
  const lose = async (peer: string, h: DocHandle<Doc>, text: string, aware = true) => {
    net.demote(peer, "alice");
    if (aware) net.announceMembers();
    type(h, text);
    await refusedBy(ids.filter((id) => id !== peer));
  };
  /** Bob's links drop and come back: what was refused is sent again, and refused again at once, from memory. */
  const relink = async () => {
    for (const o of ["alice", "carol"]) net.partition("bob", o);
    await net.settle();
    for (const o of ["alice", "carol"]) net.link("bob", o);
    await net.settle();
  };
  return { net, alice, bob, carol, hers, handles, same, texts, lose, refusedBy, relink };
}

const ORDERS = [
  ["everyone at once", [["alice", "bob", "carol"]]],
  ["the others first", [["alice", "carol"], ["bob"]]],
  ["the writer first", [["bob"], ["alice", "carol"]]],
] as const;

describe("FM1b-4m1 a right to write given back", () => {
  for (const [order, told] of ORDERS)
    it(`FM1b4m1-N1 §5.5 told to ${order}: what was refused reaches everyone, no key typed since`, async () => {
      const { net, hers, same, texts, lose } = await trio();
      await lose("bob", hers, "two ");
      expect(texts()).toEqual(["one two ", "one ", "one "]);
      for (const some of told) {
        net.promote("bob", "alice", [...some]);
        await net.settle();
      }
      await until(net, same, "what was refused never came");
      expect(texts()[1]).toBe("one two ");
    });

  it("FM1b4m1-N2 §5.5 what is typed after the return leaves too, with what was refused before it", async () => {
    const { net, hers, same, texts, lose } = await trio();
    await lose("bob", hers, "two ");
    net.promote("bob", "alice");
    type(hers, "three ");
    await until(net, same, "the changes never came");
    expect(texts()[1]).toBe("one two three ");
  });

  it("FM1b4m1-N3 §9.4 a return with nothing refused starts no session again", async () => {
    const { net, alice, bob, hers, same } = await trio();
    net.demote("bob", "alice");
    net.announceMembers();
    await net.settle();
    const shaken = () => [alice, bob].map((d) => d.hs.length);
    const before = shaken();
    net.promote("bob", "alice");
    await net.settle();
    expect(shaken()).toEqual(before);
    type(hers, "two ");
    await until(net, same, "the next key did not come");
  });

  it("FM1b4m1-N4 §9.4 one right given back lets nothing of another reader through", async () => {
    const { net, hers, handles, texts, lose } = await trio();
    await lose("bob", hers, "two ");
    const carols = handles[2] as DocHandle<Doc>;
    await lose("carol", carols, "FORGED ");
    net.promote("bob", "alice");
    await until(net, () => (texts()[1] ?? "").includes("two "), "what was refused never came");
    await net.settle();
    expect(texts()[1]).toBe("one two ");
  });

  for (const [order, told] of ORDERS)
    it(`FM1b4m1-N5 §9.4 her link dropped meanwhile, told to ${order}: it reaches everyone`, async () => {
      const { net, hers, same, texts, lose, relink } = await trio();
      await lose("bob", hers, "two ");
      await relink();
      expect(texts()).toEqual(["one two ", "one ", "one "]);
      for (const some of told) {
        net.promote("bob", "alice", [...some]);
        await net.settle();
      }
      await until(net, same, "what was refused never came");
      expect(texts()[1]).toBe("one two ");
    });

  it("FM1b4m1-N6 §9.4 the same, and she types on: both arrive, and the net goes quiet", async () => {
    const { net, hers, same, texts, lose, relink } = await trio();
    await lose("bob", hers, "two ");
    await relink();
    net.promote("bob", "alice");
    await net.settle();
    type(hers, "three ");
    await until(net, same, "the changes never came");
    expect(texts()[1]).toBe("one two three ");
  });

  it("FM1b4m1-N7 §9.4 she learns it once the others gave up waiting: it reaches everyone", async () => {
    const { net, hers, same, texts, lose, refusedBy } = await trio();
    await lose("bob", hers, "two ");
    net.promote("bob", "alice", ["alice", "carol"]);
    await refusedBy(["alice", "carol"]);
    expect(texts()).toEqual(["one two ", "one ", "one "]);
    net.promote("bob", "alice", ["bob"]);
    await until(net, same, "what was refused never came");
    expect(texts()[1]).toBe("one two ");
  });

  it("FM1b4m1-N8 §9.4 a reader taken off the list, then back as a writer: its text reaches everyone", async () => {
    const { net, hers, same, texts, lose } = await trio();
    await lose("bob", hers, "two ");
    net.remove("bob", "alice");
    net.announceMembers();
    await net.settle();
    net.promote("bob", "alice", ["alice", "bob", "carol"]);
    for (const o of ["alice", "carol"]) net.link("bob", o);
    await until(net, same, "what was refused never came");
    expect(texts()[1]).toBe("one two ");
  });

  it("FM1b4m1-N9 §9.4 she typed before her page knew, the others told first: it waits for her", async () => {
    const { net, hers, same, texts, lose } = await trio();
    await lose("bob", hers, "two ", false);
    net.announceMembers();
    await net.settle();
    for (const some of [["alice", "carol"], ["bob"]]) {
      net.promote("bob", "alice", some);
      await net.settle();
    }
    await until(net, same, "what was refused never came");
    expect(texts()[1]).toBe("one two ");
  });
});
