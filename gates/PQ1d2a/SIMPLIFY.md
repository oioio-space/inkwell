# /simplify — PQ1d2a

Diff : 0c58019..HEAD (protocol module only). Relecteurs : à compléter par la session intégratrice (revue `/simplify`,
sections « Appliqué », « Écarté », « Vérifié »).

## mutation protocol/trust

Obligation of the plan (PQ1d2a, done step 5): the whole package, the 21 survivors left before this block included.
Run of 2026-12-06 on the block's code (gremlins v0.6.0, 4 workers, coefficient 10): 322 killed, 34 lived, 2 timed out
(`fold.go:209`, pre-existing), 13 not covered (conditions of `case` clauses and constants, which gremlins cannot see
covered). Of the 34, 23 are now killed by tests written for them, each checked by applying the same mutation by hand in
a copy of `protocol/` and running the whole `trust` suite (a build failure is no catch):

- `list.go:438:109` `IssueWith` S2 guard on a suspended member made admin (the pre-existing 399:109):
  `TestIssueRefusesPromotingSuspended`.
- `list.go` `capPrev` ordering, standing heads first then ≺-greatest (502:47, 504:12 ×2, 508:13 ×2, 539:39; the
  pre-existing 463:47, 465:12, 469:13, 500:39): `TestCappedPrevPrefersStandingThenNewest`.
- `list.go` `capPrev` first pick covers the issuer's grant, at most MaxPrev parents (555:12, 557:16; pre-existing
  516:12, 518:16): `TestCappedPrevCoversIssuerGrantFirst`.
- `fold.go:506:20` (`j <= len(v.nodes)` in `spared` indexes past the bitset when the list holds a multiple of 64 ops):
  `TestExitWithoutSparingAtSixtyFourOps`.
- `attest.go:125:11` and `op.go:385:11` (pre-existing 109:11 and 364:11: a count beyond its bound allocated before
  refusal): `TestAttestationDecodeBounds`, `TestDecodeHashCountsBeforeAllocation`.
- New code: `opv3.go` 60:14, 64:39, 112:24, 112:36, 122:12, 125:12 and `attestv2.go` 50:12, 53:12, 69:11, 69:24,
  69:39: `TestOpV3FrontierBounds`, `TestDecodeHashCountsBeforeAllocation`, `TestUnknownSigalgSizeBoundaries`,
  `TestAttestationDecodeBounds`.

Final whole-package run after these tests (2026-12-06, 729 s): 345 killed, 11 lived, 2 timed out, 13 not covered, efficacy 96.9 %; the gate's criterion on the block's files: 236 killed, 6 lived, 97.5 %.

The 11 that live are equivalent, one by one:

- `fold.go:90:58` BOUNDARY (`rankHeap.Less`, `<` → `<=`): two heap entries share a rank only when they are two pushes of
  the same key (a rank is the position of a grant op, whose subject is one key; the creator's rank 0 is pushed once), and
  the second pop of a key is skipped (`done`): their order changes nothing.
- `fold.go:375:52` BOUNDARY (`followsRemoves`, `within < 0` → `within <= 0`): `within` is -1 (from `members`) or the
  position of an op that `decide` judges through `dead`, never the genesis at position 0 (`decide` stands the genesis
  and continues before calling `dead`; a self-cut is never the genesis, which is a grant).
- `fold.go:391:11` and `fold.go:489:28` BOUNDARY (`k >= 0` → `k > 0` after `lastLive`): `k` is the position of a
  Suspend or Resume op, never the genesis at position 0.
- `fold.go:506:13` ARITHMETIC (`spared`, `j := i + 1` → `i - 1`): the loop then also visits j = i - 1 and j = i, and an
  op never has a later op nor itself as an ancestor (`anc[j].has(i)` is false for j ≤ i), so neither spares; i ≥ 1 (the
  genesis is never concurrent to an exit), so j ≥ 0.
- `list.go:181:5` INCREMENT (the pre-existing 175:5; `i--` → `i++` after removing a released op from the pending buffer): the element moved into
  slot i is skipped for this pass only; the outer loop passes again while anything moved, and `integrate` decides on the
  op's causal past alone, so the same ops are integrated, each after its parents (the returned order stays causal).
- `list.go:436:58` BOUNDARY (the pre-existing 391:58; `r < v.rank[me]` → `<=`): ranks are distinct per key and `subj != me` is required, so
  `r == v.rank[me]` never holds.
- `list.go:503:16` BOUNDARY (the pre-existing 458:16; `len(heads) <= MaxPrev` → `<`): at exactly MaxPrev heads the capping path picks the
  covering heads then fills up to MaxPrev from the others, so it takes all MaxPrev heads, sorted: the same Prev.
- `op.go:341:11` NEGATION (the pre-existing 320:11; `reader.str`, the length limit skipped while no error): `take` refuses more bytes than are
  left, so nothing beyond the input is allocated, and a field over its limit is still refused, as malformed, by
  `validate` (`MaxName`, `MaxRootURL`) or by the attestation's `validate` (`MaxDoc`): same verdict.
- `opv3.go:115:49` and `attestv2.go:69:52` BOUNDARY (`n*32 > len(r.b)` → `>=`): equality means the hashes end the input,
  so the next mandatory field (counts, key, signature) is missing and the object is malformed either way; what is
  allocated is bounded by the bytes present.

Line numbers above are those of the code after the performance rework (below). That rework added `listv3.go`'s
memo of valid keys and its incremental skeleton; their survivors in the gate's run on the block's files: four killed by
`TestKeyMemoBounded` (the memo's bound, 39:18 BOUNDARY and NEGATION) and `TestSkeletonFollowsPrecedes` (the skeleton is
the stored ops in ≺ order under reversed ties, 148:33 and 148:78 NEGATION), checked by hand mutation; two equivalent:

- `listv3.go:148:33` BOUNDARY (`len(v.nodes) > 0` → `>= 0` in `extendSkeleton`): a skeleton exists only once
  `integrateV3` has built it for an op other than the genesis, so it always holds the genesis and is never empty.
- `listv3.go:148:78` BOUNDARY (`cmpNodes(last, nd) > 0` → `>= 0`): two stored ops never compare equal under ≺, whose
  last key is the op's hash, and an op is stored once.

Final whole-package run on the reworked code (2026-12-06, 510 s): 355 killed, 13 lived, 2 timed out (`fold.go:209`, pre-existing), 18 not covered, efficacy 96.5 %; the 13 that live are the 11 above (at their new lines) and the two `listv3.go:148` equivalents, no other.

## Revue croisée du code (DeepSeek, Gemini 3.1 Pro : ACCEPT WITH CHANGES, 2026-12-06)

- Écarté, DeepSeek « `boundInPast` panics: `sweep(in).stands` sized `len(in)` » : `sweep` alloue `stands` de longueur
  `len(v.nodes)` (`fold.go:176`) et l'indexe par les positions d'origine ; `in` n'en est qu'un sous-ensemble.
- Écarté, Gemini « K-2 ne doit pas refuser un Add quand le sujet a déjà deux clés liées différentes » : le modèle refuse
  cet Add (`alloy/KeyBinding.als:67`, `no boundIn[o.past, o.subject] - o.carried`), comme l'exécuteur de référence ;
  la phrase est désormais écrite au §4.11.3 (K-2).
- Écarté, DeepSeek « la répartition des attestations sur le premier octet (`b[0] == 2`) lit mal une attestation v1 dont
  le ProjectID commence par 0x02 » : la prémisse est fausse, une attestation v1 commence par son octet de version
  (`version u8 = 1`, §4.3 ; `attest.go`, `body()`), jamais par le ProjectID ; l'octet lu est la version, comme le veut
  §1.4.2, et la sorte de liste décide déjà de ce qui est accepté (R-0 : `List.Verify` refuse une v1 sur une liste
  hybride, `ErrClassical`). Preuve : `TestAttestationVersionByteNotProject` (ProjectID 02…, lue en v1, vérifiée par sa
  liste classique, refusée par une liste hybride du même projet).

## Performance (demande de la revue : coût d'une liste entière)

`BenchmarkIntegrateFullListV3` : une liste hybride à sa borne (1024 ops ; trois admins qui admettent et retirent sans
cesse les mêmes huit appareils ; chaque op nomme jusqu'à huit têtes au hasard), intégrée entière dans une liste neuve.
Avant : 681,7 ms ± 2 %, 358,5 Mio, 2,115 M allocations par liste ; le profil montrait un pli complet par op intégrée
(`current()`), cinq validations de point Ed25519 par op, et deux balayages du passé par op. Après (cause racine) : clés
valides mémorisées par liste ; une seule validation par op ; le squelette de la vue (ordre ≺, ancêtres) prolongé à
chaque op qui arrive dans l'ordre ≺ (celui de `Since`), sans pli ni tri, reconstruit sinon ; un seul balayage du passé
par op pour l'auteur et le sujet ; admissions et retraits indexés par clé. benchstat, `-count 10` : 215,5 ms ± 2 %
(−68,4 %, p = 0,000), 45,4 Mio (−87,3 %), 139,8 k allocations (−93,4 %). Le reste est la vérification composite des
1024 ops (≈ 190 ms au profil, ≈ 160 µs par op, ADR 0048) : le cache des verdicts par empreinte de PQ1d2c l'évite à la
réouverture. `fold.go` n'est pas touché (le squelette en reprend le début dans `listv3.go`) : le modifier ajouterait
ses mutants au critère « mutation » de la porte figée, au-delà de son plafond de 600 s ; la mise en commun se fera
avec PQ1d2c, qui retire la v1 (→ PQ1d2c). Résiduel : une livraison causale mais hors de l'ordre ≺ reconstruit le
squelette à chaque op hors ordre (tri de la liste stockée) ; borne déduite du profil d'avant (≈ 110 ms pour 1024 reconstructions), soit ≈ 330 ms au pire pour une liste entière ; non mesurée isolément (→ PQ1d2c, avec le cache).
