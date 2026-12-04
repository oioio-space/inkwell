import { next as A } from "@automerge/automerge";
import type { DocHandle } from "@automerge/automerge-repo";
import { t } from "../i18n";
import { isFileDoc } from "../store/genesis";
import { PERSON_COLORS, personIndex } from "../ui/people";
import { authorActor, type DeviceClaim } from "./log";
import { actionMessage, type HDoc } from "./types";

/** What the shell knows about people: the signed member list and who is present now. */
export interface Directory {
  /** The Automerge actors this device has written under (kept on this device only): the only ones that are mine. */
  myActors?: ReadonlySet<string>;
  /** The name the member list gives to the person who owns this device, if it does. */
  nameOfPeer?: (peer: string) => string | undefined;
  /** Names announced by presence, by peer id. */
  present?: Readonly<Record<string, string>>;
  /**
   * A file document's genesis (ED1, decision 7), by its change hash: the history names who added it
   * (« ajouté par ») by the claim of the actor that created its node in G, the word of that device
   * as any claim; without a claim it is unknown, as any actor. Only the genesis change gets it,
   * never another change under the genesis actor (round 3, B3): see {@link sessionAuthor}.
   */
  genesis?: { hash: string; claim: DeviceClaim | undefined };
}

export interface Author {
  actor: string;
  name: string;
  /** 1 to 8, the slot of the person's colour (the same one presence shows). */
  index: number;
  color: string;
  /** The device this actor says it is. */
  peer: string | undefined;
  /** This device (or one of mine). */
  mine: boolean;
  /** The actor is in the document's list: false for an actor nobody has introduced. */
  known: boolean;
}

/**
 * Who wrote what. Each device says, in a change of its own, which device it is and which name it
 * uses. That is a claim, and the word of that device only: the screen says so (« selon l'appareil
 * de Marie », X-20). A claim is read from the change's own actor, so nobody speaks for another.
 * What is mine is decided here, locally, from the actors this device has used: no claim, however
 * it names this device, can make an edit mine and hide it from my margin.
 */
export function authorBook(
  claims: Readonly<Record<string, DeviceClaim>> | undefined,
  dir: Directory,
): (actor: string) => Author {
  const known = claims ?? {};
  const own = new Set([...(dir.myActors ?? [])].map(authorActor));
  const cache = new Map<string, Author>();
  return (actor) => {
    let a = cache.get(actor);
    if (a) return a;
    a = authorOf(actor, known[actor], dir, own);
    cache.set(actor, a);
    return a;
  };
}

/** The author `actor` is by `claim` (the word of its device), with what this device knows. */
function authorOf(
  actor: string,
  claim: DeviceClaim | undefined,
  dir: Directory,
  own: ReadonlySet<string>,
): Author {
  const peer = claim?.peer;
  // The name the device gave itself; only without one, what presence or the member list know.
  const name =
    claim?.name ||
    (peer ? dir.present?.[peer] : undefined) ||
    (peer ? (dir.nameOfPeer?.(peer) ?? undefined) : undefined) ||
    t("history.someone");
  const index = personIndex(peer ?? actor);
  return {
    actor,
    name,
    index,
    color: PERSON_COLORS[index - 1] as string,
    peer,
    mine: own.has(authorActor(actor)),
    known: claim !== undefined,
  };
}

/**
 * Who made the session `s`: its actor's author in `book`, except a file's genesis on its own (the
 * session is that one change, found by its hash: ED1 decision 7, round 3 B3), which is whoever
 * added the file by the claim in G. Any other change under the genesis actor, a derived one
 * included, is an unclaimed actor's.
 */
export function sessionAuthor(
  book: (actor: string) => Author,
  s: { id: string; actor: string; from: number; to: number },
  dir: Directory,
): Author {
  const g = dir.genesis;
  if (!g || s.id !== g.hash || s.from !== s.to) return book(s.actor);
  return authorOf(s.actor, g.claim, dir, new Set([...(dir.myActors ?? [])].map(authorActor)));
}

/** The Automerge actor this device writes under in `handle`. */
export const actorOf = (handle: DocHandle<HDoc>): string | undefined => {
  const doc = handle.doc();
  return doc ? A.getActorId(doc) : undefined;
};

/**
 * Says, in a change of its own (it changes no text), who this device is: its peer and its name,
 * in the root or a file document (K3d).
 * Done once per actor and name; nothing is written when the claim is already right.
 */
export function claimActor(
  handle: DocHandle<HDoc>,
  me: { id: string; name: string },
  known: DeviceClaim | undefined,
): void {
  const doc: unknown = handle.doc();
  // Only into a text document, the root's or a file's (K3d): never G, whose shape has no text.
  if (!isFileDoc(doc)) return;
  if (known && known.peer === me.id && known.name === me.name) return;
  const message = actionMessage("claim", JSON.stringify({ name: me.name, peer: me.id }));
  // A change with no operation is not carried by every peer: the claim also stamps the time.
  handle.change(
    (d) => {
      d.meta ??= {};
      d.meta.claimedAt = Date.now();
    },
    { message },
  );
}
