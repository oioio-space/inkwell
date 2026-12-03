-- Materialisation of the project tree from the Automerge index (ADR 0023, "Matérialisation").
-- The index may be hostile or concurrent: parents may form cycles, point to a missing node, and
-- siblings may share a name. The visible tree is a pure function of the index:
--   * a node whose parent is missing is attached to the root;
--   * in a cycle, the node with the smallest id is attached to the root;
--   * among homonym siblings the smallest id keeps the name, the others are renamed (suffix).
-- Run: mise run alloy.
module Tree
open util/ordering[Id]

sig Id {}
sig Name {}

one sig Root {}

sig Node {
  id: one Id,
  name: one Name,
  parent: lone Node        -- the index's `parent`; none = missing (unknown or deleted id)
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

-- ── ED1 (plan docs/plans/2026-12-03-ed1-edit-any-file.md §5, rules ED-1 and ED-14) ─────────────
-- A text node's document has a deterministic genesis: its id, and so the node's id, is a pure
-- function of the file's origin path (index parent, name) and content (BLAKE3 over the genesis
-- change). Materialization is a pure function, so the property is static.
sig Content {}
sig Member {}
sig TextNode in Node {
  content: one Content,
  by: one Member           -- the member who published it (« ajouté par »)
}

fun origin[n: Node]: Node + Root { some n.parent => n.parent else Root }

-- The id is a function of (origin path, content): equal pairs, equal ids.
fact DeterministicGenesis {
  all a, b: TextNode | (origin[a] = origin[b] and a.name = b.name and a.content = b.content) => a.id = b.id
}

-- Two nodes show the same visible path: same materialized parent and name, and, for a homonym that
-- does not keep the name, the same suffix. The suffix is the member's name and the id's hex: ADR
-- 0023 (PRJ-07) names the member alone, and two homonyms of one member would then collide (one
-- person adopting two contents at one path on two devices; mutant in scripts/alloy_check.py).
pred sameVisible[a, b: Node] {
  a.mparent = b.mparent and a.name = b.name
  (a in keepsName) <=> (b in keepsName)
  a not in keepsName => (a.by = b.by and a.id = b.id)  -- suffix
}

-- ED-14: distinct (path, content) pairs keep distinct visible paths.
assert DistinctFilesDistinctPaths {
  all disj a, b: TextNode |
    (origin[a] != origin[b] or a.name != b.name or a.content != b.content) => not sameVisible[a, b]
}

-- ED-1: equal (path, content) pairs give one node.
assert OneNodePerFile {
  all a, b: TextNode |
    (origin[a] = origin[b] and a.name = b.name and a.content = b.content) => a = b
}

check OneParent for 6
check Acyclic for 6
check Rooted for 6
check UniqueVisibleNames for 6
check NoNeedlessMove for 6
check DistinctFilesDistinctPaths for 6 but 3 Content, 3 Member
check OneNodePerFile for 6 but 3 Content, 3 Member

-- Three homonym text nodes at one path, two of them by one member (both suffixed).
run TwoSuffixedByOneMember {
  some disj a, b, c: TextNode |
    a.mparent = b.mparent and b.mparent = c.mparent and a.name = b.name and b.name = c.name
    and b.by = c.by and b not in keepsName and c not in keepsName
} for 6 but 3 Content, 3 Member

run TwoCyclesAndHomonyms {
  some disj a, b: onCycle | a not in b.^parent
  some disj x, y: Node | x.mparent = y.mparent and x.name = y.name
} for 7
