-- Materialisation of the project tree from the Automerge index (ADR 0023, "Matérialisation").
-- The index may be hostile or concurrent: parents may form cycles, point to a missing node, and
-- siblings may share a name. The visible tree is a pure function of the index:
--   * a node whose parent is missing is attached to the root;
--   * in a cycle, the node with the smallest id is attached to the root;
--   * among homonym siblings the smallest id keeps the name, the others are renamed (suffix).
-- FM1c-2a1 adds how a found file gets its node: ranks, and folders looked up by visible path (§4.10.3).
-- Run: mise run alloy.
module Tree
open util/ordering[Id]
open util/ordering[Rank] as ranks

sig Id {}
sig Name {}

one sig Root {}

sig Node {
  id: one Id,
  name: one Name,
  parent: lone Node,       -- the index's `parent`; none = missing (unknown or deleted id)
  born: one Path,          -- the path it was first found at, which a rename never changes
  rank: one Rank           -- the rank its id was derived with (FO-1)
}

fact UniqueIds { all disj a, b: Node | a.id != b.id }

-- Nodes on a parent cycle of the raw index.
fun onCycle: set Node { { n: Node | n in n.^parent } }

-- The cycle breaker of each cycle: the smallest id among the nodes of that cycle.
fun breakers: set Node {
  { n: onCycle | all m: onCycle | (m in n.^parent and n in m.^parent) implies lte[n.id, m.id] }
}

-- Materialised parent: Root for a missing parent or a cycle breaker, else the index parent.
fun mparent: Node -> (Node + Root) {
  { n: Node, p: Node + Root |
      (no n.parent or n in breakers) => p = Root else p = n.parent }
}

-- Homonyms keep the name only for the smallest id among siblings that share it.
fun keepsName: set Node {
  { n: Node | all m: Node - n |
      (n.mparent = m.mparent and n.name = m.name) implies lt[n.id, m.id] }
}

-- ── Properties ──────────────────────────────────────────────────────────────────────────────────

-- Every node has exactly one materialised parent.
assert OneParent { all n: Node | one n.mparent }

-- The materialised tree has no cycle.
assert Acyclic { no n: Node | n in n.^mparent }

-- Every node is reachable from the root.
assert Rooted { all n: Node | Root in n.^mparent }

-- After renaming, no two siblings show the same name.
assert UniqueVisibleNames {
  all disj a, b: keepsName | a.mparent = b.mparent implies a.name != b.name
}

-- A node outside any cycle with a present parent keeps its index parent (no needless moves).
assert NoNeedlessMove {
  all n: Node | (some n.parent and n not in onCycle) implies n.mparent = n.parent
}

-- ── ED1 (plan docs/plans/2026-12-03-ed1-edit-any-file.md §5, rules ED-1 and ED-14), FM1c-2a1 (plan
-- docs/plans/2026-12-31-fm1c-files-split.md D4, spec §4.10.3) ────────────────────────────────────
-- A node's derived id is a pure function of where and how it was first found: the path on the disk
-- then (`born`), the content of a text, and the salt, here the rank (the first rank: no `salt` key,
-- today's bytes). A rename changes `name` or `parent`, never `born`, `content` or `rank`. A salt of
-- random digits equals no found file's: it is a rank no search tries, and adds no case here.
sig Rank {}
sig Content {}
sig Path {                 -- a path as it is seen on a disk
  up: lone Path,           -- its folder; none = the project's root
  leaf: one Name
}
fact Paths {
  no q: Path | q in q.^up
  all disj a, b: Path | a.up != b.up or a.leaf != b.leaf
}
sig Dir in Node {}
sig TextNode in Node { content: one Content }
fact Kinds { no Dir & TextNode and Node = Dir + TextNode }

-- ED-1, FO-1: the id is a function of (kind, first path, content, rank): equal, equal ids.
fact DeterministicGenesis {
  all a, b: TextNode | (a.born = b.born and a.content = b.content and a.rank = b.rank) => a.id = b.id
  all a, b: Dir | (a.born = b.born and a.rank = b.rank) => a.id = b.id  -- folders
}

-- Two nodes show the same visible path: same materialized parent and name, and, for a homonym that
-- does not keep the name, the same suffix: the id's hex alone, never a member's name (ADR 0023,
-- amended on 2026-12-03: each device names the members from its own list, so a name in the suffix
-- would give two devices two trees). A prefix is lengthened until free: the whole id stands for it.
pred sameVisible[a, b: Node] {
  a.mparent = b.mparent and a.name = b.name
  (a in keepsName) <=> (b in keepsName)
  a not in keepsName => a.id = b.id  -- suffix
}

-- ED-14: distinct (first path, content, rank) keep distinct visible paths.
assert DistinctFilesDistinctPaths {
  all disj a, b: TextNode |
    (a.born != b.born or a.content != b.content or a.rank != b.rank) => not sameVisible[a, b]
}

-- ED-1: equal (first path, content, rank) give one node.
assert OneNodePerFile {
  all a, b: TextNode |
    (a.born = b.born and a.content = b.content and a.rank = b.rank) => a = b
}

-- ── FM1c-2a1: a file found on the disk ──────────────────────────────────────────────────────────
-- The plain visible path of each node (before any homonym's suffix), where the instance has that
-- path. Well founded: neither `mparent` nor `up` has a cycle.
sig View { vis: Node -> Path }
fact Visible {
  all v: View, n: Node, q: Path | n -> q in v.vis <=> (q.leaf = n.name
    and (n.mparent = Root => no q.up else some m: Node | n.mparent = m and some q.up and m -> q.up in v.vis))
}
fun plain: Node -> Path { View.vis }

-- One device's G before the pass (closed: a known node's parent is known), and the file the pass found.
sig Known in Node {}
fact KnownIsClosed { all n: Known | n.parent in Known }
sig Found { at: one Path, holds: one Content }

-- FO-2: the found file's id of rank r is a node of G that is now elsewhere.
pred textElsewhere[r: Rank] {
  some n: Known & TextNode | n.born = Found.at and n.content = Found.holds and n.rank = r and Found.at not in n.plain
}
fun textRank: lone Rank { { r: Rank | not textElsewhere[r] and all s: ranks/prevs[r] | textElsewhere[s] } }

-- FO-5: the folder a new node of folder q goes under: the smallest id among those visible at q.
fun visibleDirs[q: Path]: set Dir { { d: Known & Dir | q in d.plain } }
fun lookup[q: Path]: lone Dir { { d: visibleDirs[q] | all e: visibleDirs[q] | lte[d.id, e.id] } }

-- FO-5: with none there, the folder is made at the first rank whose id G does not hold.
pred dirTaken[q: Path, r: Rank] { some d: Known & Dir | d.born = q and d.rank = r }
fun dirRank[q: Path]: lone Rank { { r: Rank | not dirTaken[q, r] and all s: ranks/prevs[r] | dirTaken[q, s] } }

-- The folder of q in G after the pass. One level of folders is made above the file and a deeper one
-- is found: making it is this same step again.
pred folderOf[q: Path, d: Dir] {
  some lookup[q] => d = lookup[q] else {
    d not in Known and d.born = q and d.rank = dirRank[q] and d.name = q.leaf
    no q.up => no d.parent else (some lookup[q.up] and d.parent = lookup[q.up])
  }
}

-- The pass writes the found file: the node of its derived id is in G; a node already there is left
-- as it is (writeNodes), so only a new one is placed.
pred written[n: TextNode] {
  n.born = Found.at and n.content = Found.holds and n.rank = textRank
  n not in Known => {
    n.name = Found.at.leaf
    no Found.at.up => no n.parent else some d: Dir | folderOf[Found.at.up, d] and n.parent = d
  }
}

-- FO-2, FO-5: the found file's node is at the file's own path.
assert FoundFileAtItsPath { all n: TextNode | written[n] => Found.at in n.plain }

-- FO-5: a folder visible at the path is used, never doubled.
assert FolderReused {
  all d: Dir | (some visibleDirs[Found.at.up & Path] and some Found.at.up and folderOf[Found.at.up, d])
    => d in visibleDirs[Found.at.up]
}

check OneParent for 6 but 3 Path, 2 Rank, 3 Content, 0 View, 0 Found
check Acyclic for 6 but 3 Path, 2 Rank, 3 Content, 0 View, 0 Found
check Rooted for 6 but 3 Path, 2 Rank, 3 Content, 0 View, 0 Found
check UniqueVisibleNames for 6 but 3 Path, 2 Rank, 3 Content, 0 View, 0 Found
check NoNeedlessMove for 6 but 3 Path, 2 Rank, 3 Content, 0 View, 0 Found
check DistinctFilesDistinctPaths for 6 but 3 Path, 3 Rank, 3 Content, 0 View, 0 Found
check OneNodePerFile for 6 but 3 Path, 3 Rank, 3 Content, 0 View, 0 Found
check FoundFileAtItsPath for 5 but 4 Path, 3 Rank, 2 Content, 3 Name, exactly 1 View, exactly 1 Found
check FolderReused for 5 but 4 Path, 3 Rank, 2 Content, 3 Name, exactly 1 View, exactly 1 Found

-- Three homonym text nodes at one path, two of them suffixed.
run TwoSuffixed {
  some disj a, b, c: TextNode |
    a.mparent = b.mparent and b.mparent = c.mparent and a.name = b.name and b.name = c.name
    and b not in keepsName and c not in keepsName
} for 6 but 3 Path, 3 Rank, 3 Content, 0 View, 0 Found

-- `chapitres/a` whose folder was renamed `parties`, then the same bytes found at `chapitres/a`: the
-- text at rank 2, in a new folder at rank 2.
run FoundWhereRenamed {
  some n: TextNode - Known | written[n] and n.rank = ranks/next[ranks/first]
    and n.parent in Dir - Known and n.parent.rank = ranks/next[ranks/first]
} for 5 but 4 Path, 3 Rank, 2 Content, 3 Name, exactly 1 View, exactly 1 Found

-- FO-5, the case left open on purpose: a device that has not received a folder's rename puts its file
-- under the folder's id, so for everyone the file is in the renamed folder. Nothing is lost.
run MissedRename {
  some d: Dir - Known, n: TextNode - Known | n.parent = d and d.born = Found.at.up and d.rank = ranks/first
    and Found.at.up not in d.plain and n.born = Found.at and n.name = Found.at.leaf and some n.plain
} for 5 but 4 Path, 3 Rank, 2 Content, 3 Name, exactly 1 View, exactly 1 Found

run TwoCyclesAndHomonyms {
  some disj a, b: onCycle | a not in b.^parent
  some disj x, y: Node | x.mparent = y.mparent and x.name = y.name
} for 7 but 3 Path, 3 Rank, 3 Content, 0 View, 0 Found
