import { type DocHandle, Presence } from "@automerge/automerge-repo";
import { presenceName } from "@inkwell/protocol";
import { closePublisher } from "../workspace/closePage";

/**
 * What each person broadcasts: who they are, the G node of the file they show (PF-1: a node id, never a path;
 * absent when the file has none, PF-2) and where their selection is.
 */
export type CursorState = { name: string; file?: string; anchor?: string; head?: string };

/** A person currently present in the document; `file` is the G node id they announced. */
export type Person = { peerId: string; name: string; file?: string };

type Channel = keyof CursorState;

/**
 * What a person announces when they start (PF-1, PF-2, PF-4): the name without the code points of H, and the G node of
 * the file shown, absent while the file has none.
 */
function initialPresence(me: { name: string; node?: string | undefined }): CursorState {
  return { name: presenceName(me.name), ...(me.node ? { file: me.node } : {}) };
}

/** One holder of a handle's presence: the last value it set per channel (`undefined`: it withdrew the channel). */
type Holder = {
  readonly values: Map<Channel, { value: string | undefined; at: number }>;
  readonly offs: (() => void)[];
};

/** The one presence of this peer on one document handle, and who holds it. */
type Entry = {
  readonly presence: Presence<CursorState, unknown>;
  readonly holders: Set<Holder>;
  /** Orders the writes of all holders: the announced value of a channel is the latest write's. */
  clock: number;
  /** Stopped by the page closing: nothing is sent, and only the resume starts it again. */
  paused: boolean;
  unregister: () => void;
  /** Observation only (block WC1g): the remote peers this instance removed, by cause, and the cause of the last. */
  removals: PeerRemovals;
};

/**
 * automerge-repo forgets a peer on `goodbye` by its peer id alone, so two `Presence` of one peer on one handle erase
 * each other's state (a goodbye from the instance going away wipes what the other just announced). Exactly one
 * instance per (this peer, handle) lives here, shared by leases.
 */
const entries = new WeakMap<object, Entry>();

/**
 * Observation only, read by the native walk's probe (block WC1g): how many remote peers the `Presence` of one
 * document removed by their own `goodbye` and how many by its `pruning` of a silent peer (45 s), and the cause of the
 * last. Per document, so another document's goodbye never stands for this one's; separate counts let a reader tell a
 * new removal, and its cause, from a stale one.
 */
export type PeerRemovals = { goodbyes: number; prunings: number; last?: "goodbye" | "pruning" };

/** The removals seen by the `Presence` of `handle`'s document so far; zero counts when it has none. */
export const peerRemovals = (handle: object | undefined): PeerRemovals => {
  const seen = handle === undefined ? undefined : entries.get(handle)?.removals;
  return seen === undefined ? { goodbyes: 0, prunings: 0 } : { ...seen };
};

/** The state every holder's writes add up to: per channel, the latest write (withdrawn when that write is undefined). */
function stateOf(entry: Entry): CursorState {
  const latest = new Map<Channel, { value: string | undefined; at: number }>();
  for (const holder of entry.holders)
    for (const [channel, write] of holder.values)
      if (write.at > (latest.get(channel)?.at ?? 0)) latest.set(channel, write);
  const state: Record<string, string> = {};
  for (const [channel, { value }] of latest) if (value !== undefined) state[channel] = value;
  return state as CursorState;
}

/**
 * Makes the instance announce what the holders add up to. Presence cannot remove a channel (an `undefined` value
 * makes every peer refuse the update, PF-5), so a withdrawal is a `goodbye` then a snapshot of the target, on the
 * same instance; a changed value is a plain update.
 */
function sync(entry: Entry): void {
  if (entry.paused) return;
  const { presence } = entry;
  const target = stateOf(entry);
  const local = presence.getLocalState();
  const gone = Object.keys(local).some((channel) => !(channel in target));
  if (gone) {
    presence.stop();
    presence.start({ initialState: target });
    return;
  }
  for (const channel of Object.keys(target) as Channel[])
    if (local[channel] !== target[channel]) presence.broadcast(channel, target[channel]);
}

/** A holder's write on `channel`: it becomes the announced value, sent unless it already is (`force`: always). */
function write(
  entry: Entry,
  holder: Holder,
  channel: Channel,
  value: string | undefined,
  force = false,
): void {
  holder.values.set(channel, { value, at: ++entry.clock });
  if (entry.paused) return;
  if (value === undefined) sync(entry);
  else if (force || entry.presence.getLocalState()[channel] !== value)
    entry.presence.broadcast(channel, value);
}

/** The people of a presence's peer states: the name, and the G node of their file when they announced one. */
function peopleOf(peers: { [peerId: string]: { peerId: string; value: CursorState } }): Person[] {
  return Object.values(peers).map(({ peerId, value: { name, file } }) => ({
    peerId,
    name,
    ...(file ? { file } : {}),
  }));
}

/** One holder's hold on the presence of a handle. */
export type PresenceLease = {
  /** The shared instance: read it (peers, local state), never stop or start it. */
  readonly presence: Presence<CursorState, unknown>;
  /** Announces the G node of the file shown, or withdraws it when the file has none (PF-1, PF-2). */
  place: (node: string | undefined) => void;
  /** Announces the name, without the code points of H (PF-4). */
  rename: (name: string) => void;
  /** Announces a selection anchor or head. */
  broadcast: (channel: "anchor" | "head", value: string) => void;
  /** The people the document's presence holds now. */
  peers: () => { peerId: string; value: CursorState }[];
  /** The people the document's presence holds now, as the App lists them. */
  people: () => Person[];
  /** The node of the file this holder announced last (not another holder's: an editor's cursor filter reads it). */
  file: () => string | undefined;
  /** Calls `fn` on every change of the peers' state, until this lease is released. */
  listen: (fn: () => void) => void;
  /**
   * Gives the hold back; idempotent. Every other holder's values stay announced; the last release says goodbye.
   */
  release: () => void;
};

/**
 * Takes a lease on this peer's presence on `handle`: the first lease creates and starts it, the others share it and
 * reconcile the name and the file shown as their own (so a rename made during a hand-over is kept). The announced
 * value of each channel is the most recent holder's; releasing restores the others' values channel by channel and
 * withdraws only a channel nobody left holds. Only the last release says goodbye. The page closing stops the one
 * instance (goodbye) and brings it back; a lease taken meanwhile never restarts it.
 */
export function leasePresence<D>(
  handle: DocHandle<D>,
  me: { name: string; node?: string | undefined },
): PresenceLease {
  const state = initialPresence(me);
  let entry = entries.get(handle);
  const joined = entry !== undefined;
  if (!entry) {
    const created: Entry = {
      presence: new Presence<CursorState, unknown>({ handle: handle as DocHandle<unknown> }),
      holders: new Set(),
      clock: 0,
      paused: false,
      unregister: () => {},
      removals: { goodbyes: 0, prunings: 0 },
    };
    for (const cause of ["goodbye", "pruning"] as const)
      created.presence.on(cause, () => {
        created.removals[cause === "goodbye" ? "goodbyes" : "prunings"]++;
        created.removals.last = cause;
      });
    created.unregister = registerClose(created);
    if (!created.paused) created.presence.start({ initialState: state });
    entry = created;
    entries.set(handle, entry);
  }
  const shared = entry;
  const holder: Holder = { values: new Map(), offs: [] };
  shared.holders.add(holder);
  if (joined) {
    write(shared, holder, "name", state.name);
    write(shared, holder, "file", me.node);
  } else {
    holder.values.set("name", { value: state.name, at: ++shared.clock });
    holder.values.set("file", { value: me.node, at: ++shared.clock });
  }
  const { presence } = shared;
  return {
    presence,
    place: (node) => write(shared, holder, "file", node),
    rename: (name) => write(shared, holder, "name", presenceName(name)),
    broadcast: (channel, value) => write(shared, holder, channel, value, true),
    peers: () => Object.values(presence.getPeerStates().value),
    people: () => peopleOf(presence.getPeerStates().value),
    file: () => holder.values.get("file")?.value,
    listen: (fn) => {
      for (const event of ["update", "snapshot", "goodbye", "pruning"] as const) {
        presence.on(event, fn);
        holder.offs.push(() => presence.off(event, fn));
      }
    },
    release: () => {
      if (!shared.holders.delete(holder)) return;
      for (const off of holder.offs) off();
      if (shared.holders.size > 0) {
        sync(shared);
        return;
      }
      shared.unregister();
      presence.stop();
      entries.delete(handle);
    },
  };
}

/** The page closing (`pagehide`, routed by closePage) says goodbye and, if the close is cancelled or the page comes back from the bfcache, the instance restarts. */
function registerClose(entry: Entry): () => void {
  return closePublisher(
    () => {
      entry.paused = true;
      entry.presence.stop();
    },
    () => {
      entry.paused = false;
      entry.presence.start({ initialState: stateOf(entry) });
    },
  );
}

/**
 * The presence the App shows when the file shown is not the root document (K1): names and places of the people on the
 * root. It leases the root's presence, hears the people, and returns its release.
 */
export function rootPresence<D>(
  handle: DocHandle<D>,
  me: { name: string; node?: string | undefined },
  onPeople: (people: Person[]) => void,
): () => void {
  const lease = leasePresence(handle, me);
  lease.listen(() => onPeople(lease.people()));
  return lease.release;
}
