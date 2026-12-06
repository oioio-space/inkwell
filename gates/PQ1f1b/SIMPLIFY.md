# /simplify — PQ1f1b

Diff : adc3e06..worktree (protocol module only : `protocol/linkproof/` nouveau, `protocol/sig/composite.go`,
`protocol/conformance/reference.go`, `protocol/cmd/vectors/linkproof{,_test}.go`, `protocol/vectors/linkproof.json`).
Relecteurs : agent go-dev (premier passage) ; la relecture Opus et la revue croisée restent à la session intégratrice.

## Appliqué

- `Binding.message` : `slices.Concat` en une allocation au lieu d'une capacité calculée puis quatre `append` ; la
  capacité calculée ne laissait que deux mutants équivalents (arithmétique de la capacité) et n'ajoutait rien.
- Le rôle du signataire se lit dans la preuve (`b.identity(role)`), une fois le rôle comparé à celui du pair : une
  seule source pour l'identité de la clé composite, au lieu de la déduire à part du rôle du vérificateur. L'exécuteur de
  référence fait de même, ce qui rend son mutant « rôle non vérifié » (R2) décelable par `lp-reflected`.
- Le commentaire d'`ExporterBytes` cite RFC 9266 §2 au lieu de recopier l'étiquette : l'exportateur se calcule dans le
  transport (PQ1f2), et le paquet pur n'en nomme rien.

## Écarté (avec la raison)

- Faire prendre à `Sign` un signataire (interface `SignComposite`) plutôt que les clés privées : la porte figée exige
  que le paquet signe par `sig.SignComposite`, et l'interface ne retirerait rien ; en PQ1f2, `internal/identity`
  appellera `linkproof.Sign` avec ses propres clés, qui ne sortent donc pas d'identity. Pour nommer le type de la clé
  ML-DSA sans importer `crypto/mldsa` (interdit hors de `protocol/sig` par la frontière de la porte), `protocol/sig`
  exporte l'alias `MLDSAPrivateKey` : ML-DSA reste dans `protocol/sig`.
- Mettre en commun la lecture du contexte d'un vecteur entre `linkproof_test.go` et `conformance/reference.go` : deux
  paquets, l'un test, l'autre exécuteur public ; quatre lignes chacun, une dépendance de test de plus pour rien.
- `Expect` à deux champs (clé liée, empreinte épinglée) plutôt qu'une interface : les deux cas du §8.8.3 et leur
  combinaison suffisent, et une valeur nulle dit « aucune clé attendue ».

## Vérifié

- Porte `gates/PQ1f1b.toml` (exécution du 2026-12-06, détachée) ; tests nommés sous `-race` ×3 ; fuzz 60 s ;
  mutants L1–L6, R1–R3 tués (L1 et R1 par `lp-client-valid`, vérifiés à la main) ; gremlins sur `protocol/linkproof` :
  24 tués, aucun vivant, efficacité 100 %.
- Vecteurs `linkproof.json` exigés à l'étape 3 (`hybridEnforce`), même empreinte que la porte (hors `enforce`).
