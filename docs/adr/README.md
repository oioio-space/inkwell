# Décisions d'architecture (ADR)

Format [MADR 4](https://adr.github.io/madr/) avec en-tête YAML. Une décision acceptée n'est
jamais réécrite : une nouvelle ADR la remplace (`status: superseded by NNNN`).
On écrit une ADR pour ce qui serait **coûteux, risqué ou déroutant à défaire** sans en
connaître la raison — pas pour le reste. Modèle : [`template.md`](template.md).

| # | Décision | Statut |
|---|---|---|
| [0001](0001-record-decisions-madr.md) | Consigner les décisions en MADR | acceptée |
| [0002](0002-automerge-in-webview.md) | Automerge dans la webview, Go ne voit que des octets | acceptée, amendée par 0009, 0011 |
| [0003](0003-wails-v3-cgo-native-builds.md) | Wails v3, cgo assumé, builds natifs par plateforme ; [limites des sorties sidecar](../sidecar-platform-limits.md) | acceptée |
| [0004](0004-network-stack-libp2p.md) | Pile réseau maison : go-libp2p + wormhole-william derrière `Transport` | acceptée |
| [0005](0005-trust-model-v1.md) | Modèle de confiance v1 : liste de membres signée | acceptée, amendée par 0017 |
| [0006](0006-blobs-by-hash-vendored-packages.md) | Binaires adressés par BLAKE3, paquets Typst vendus | acceptée |
| [0007](0007-testing-strategy.md) | Tests : simulation à graine, rejeu, fuzz, e2e | acceptée, amendée par 0011 |
| [0008](0008-dependency-policy.md) | Dépendances épinglées, mises à jour proposées jamais fusionnées seules | acceptée |
| [0009](0009-bridge-wails-streams-gtk4.md) | Pont webview ↔ Go par Streams Wails ; GTK4 sous Linux | acceptée |
| [0010](0010-frontend-toolchain.md) | Chaîne frontend : Svelte 5, Vite, TS, pnpm, Biome, Vitest | acceptée |
| [0011](0011-simulation-without-automerge-go.md) | Simulation sans automerge-go | acceptée |
| [0012](0012-license-mpl-2.md) | Licence MPL-2.0 | acceptée |
| [0013](0013-model-routing-token-economy.md) | Routage des modèles : économie de tokens sans perte de qualité | acceptée |
| [0017](0017-member-list-seniority.md) | Liste de membres : DAG signé, ancienneté stricte (amende 0005) | acceptée |
| [0018](0018-signed-heads-write-control.md) | Contrôle d'écriture par têtes signées | acceptée |
| [0020](0020-storage-in-go-store-stream.md) | Stockage en Go par un Stream `store` : KV atomique et vérifié, dossier projet | acceptée |
| [0021](0021-suspension.md) | Suspension : déconnecter et laisser revenir (op signées) | proposée |
| [0022](0022-zones-verrouillees.md) | Zones verrouillées : verrous dans le document, admission déterministe | proposée |
| [0023](0023-projet-multi-fichiers-blobs.md) | Projet multi-fichiers : index à nœuds stables, blobs BLAKE3/Bao | acceptée (nœuds texte, ED1 ; le reste avec FM1) |
| [0024](0024-sidecars-typst-tinymist.md) | Sidecars Typst : `typst` compile, `tinymist` sert l'éditeur ; récupérés à la construction, embarqués, vérifiés | acceptée |
| [0025](0025-versions-et-paquets.md) | Versions SemVer par tags, paquets .deb/.rpm natifs par architecture, installés avant publication | acceptée |
| [0026](0026-grille-csv.md) | Tableur CSV/TSV : grille Svelte maison virtualisée, texte Automerge pour seule source | proposée |
| [0028](0028-performance-huge-files-and-wan.md) | Performance : paliers par taille, Automerge dans un Worker, très gros textes lus par Go, fragments et priorités sur le réseau | proposée |
| [0029](0029-reliability.md) | Fiabilité : invariants de non-perte, pannes injectées (netem, LazyFS, disque plein), endurance, état de synchro honnête | proposée |
| [0030](0030-decisions-signees-garde-structurelle.md) | Décisions d'admin dans un journal signé hors du CRDT ; garde structurelle de toute modification Automerge avant le `Repo` | proposée |
| [0031](0031-frontiere-admission-chaines-documents.md) | Frontière d'admission : signature par modification, chaînes par auteur, purge à accusé définitif, arbitrage d'équivocation |
| [0032](0032-canal-invitation-wormhole.md) | Le rendez-vous d'invitation Wormhole est un canal séparé, limité à `internal/invite` |
| [0033](0033-sidecar-directory-bound.md) | F5 : tmpfs privé borné, vérification des sorties et repli Landlock à parts fixes (limite des fichiers creux documentée) | proposée |
| [0034](0034-protocole-unifie.md) | Protocole unique et public : flux ordonné de petites trames, tirage par le receveur, crédits sur le pont, HELLO et générations | proposée |
| [0035](0035-send-path.md) | One send path: receiver-consumed progress, one credit per hop, one cut timer, resume by hash, a typing lane | proposée |
| [0036](0036-link-probe.md) | Link loss is counted by the receiver: protocol `/inkwell/linkprobe/1.0.0` | acceptée |
| [0037](0037-single-instance.md) | One Inkwell per profile: a kernel lock and a private local socket, not Wails' single instance | acceptée |
| [0038](0038-paired-performance.md) | Performance criteria are paired and interleaved, and judged as non-inferiority bounds | acceptée |
| [0042](0042-sandbox-memory-scope-and-no-core-helper.md) | The sandboxed sidecar gets its memory limit from a transient systemd user scope, and never reaches a crash helper | acceptée |
| [0046](0046-idempotent-lobby-admission.md) | A lobby admission is idempotent for the admitted device, and the joiner retries a request lost in transport (block IV1) | acceptée |
| [0047](0047-file-genesis-and-interim-file-admission.md) | A text file's document has a self-certifying genesis, admitted through the index G before ADR 0034 step 8 (block ED1) | acceptée |
| [0048](0048-hybrid-signatures-and-key-binding.md) | Hybrid signatures (RFC 10073 composite ML-DSA-65 + Ed25519) with an algorithm byte, and a post-quantum key bound once to each device's Ed25519 identity (block PQ1c) | proposée |
| [0049](0049-link-proof.md) | Hybrid link proof: a composite signature over the RFC 9266 `tls-exporter` channel binding, on every link (block PQ1f) |
| [0050](0050-discovered-files-shared-by-default.md) | Files found in the project folder are shared by default, with a per-device opt-out (amends 0047; block FM1a) | acceptée |
| [0051](0051-document-url-parser-differential.md) | The document-URL grammar's executable model is a parser differential (three independent implementations, fast-check, Go fuzzing, mutants), not TLA+ or Alloy (block FM1b-4f4) | acceptée |
| [0052](0052-repo-message-parser-differential.md) | The repo message decoder's executable model is a parser differential, as for the document URL (extends 0051; block FM1b-4j1) | acceptée |
