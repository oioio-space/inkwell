# Protocole inkwell — spécification normative

| | |
|---|---|
| Version | **2.0.0-brouillon.11** (SemVer, §1.4) |
| Date | 2026-11-09 |
| Statut | proposé ([ADR 0034](../adr/0034-protocole-unifie.md)) ; les parties marquées *existant* décrivent des octets déjà émis par inkwell et sont figées |
| Révision | 10 : revues [01-codex](reviews/01-codex.md), [02-fable](reviews/02-fable.md), [03-codex](reviews/03-codex.md), [04-fable](reviews/04-fable.md), [05-codex](reviews/05-codex.md), [06-fable](reviews/06-fable.md), [07-codex](reviews/07-codex.md), [08-fable](reviews/08-fable.md), le débat [09-debate-D1](reviews/09-debate-D1.md) (accord), [10-codex](reviews/10-codex.md), [11-fable](reviews/11-fable.md), [12-codex](reviews/12-codex.md), [13-fable](reviews/13-fable.md), [14-codex](reviews/14-codex.md), [15-fable](reviews/15-fable.md), [16-codex](reviews/16-codex.md), [17-fable](reviews/17-fable.md), [18-codex](reviews/18-codex.md), [19-fable](reviews/19-fable.md) et le débat [20-debate-D2](reviews/20-debate-D2.md) (accord) intégrés ; révision 11 : sonde de lien `/inkwell/linkprobe/1.0.0` (§8.5, [ADR 0036]) ; correspondance dans [CHANGES.md](CHANGES.md) |
| Aperçu | [README.md](README.md) |
| Vecteurs, modèle | [vectors/](vectors/) (§21), [tla/](tla/) (§7.3) |
| Paquets | module Go `github.com/oioio-space/inkwell/protocol`, paquet TypeScript `@inkwell/protocol` (§1.6) |

## 1. Conventions

### 1.1 Mots normatifs

Les mots-clés **DOIT**, **NE DOIT PAS**, **OBLIGATOIRE**, **DEVRAIT**, **NE DEVRAIT PAS**,
**RECOMMANDÉ**, **PEUT** et **OPTIONNEL** ont le sens de MUST, MUST NOT, REQUIRED, SHOULD,
SHOULD NOT, RECOMMENDED, MAY et OPTIONAL du BCP 14 ([RFC 2119], [RFC 8174]) quand, et
seulement quand, ils sont écrits en gras comme ici.

### 1.2 Notation des octets

Les entiers sont non signés et **gros-boutistes** (`u8`, `u16`, `u32`, `u64`), sauf mention
contraire. `[n]` désigne n octets bruts ; `str8` une chaîne UTF-8 précédée de sa longueur en
`u8` ; `str16` la même avec une longueur `u16`. `a || b` est la concaténation. Une structure
se lit de haut en bas, sans remplissage. Les messages CBOR sont décrits en CDDL ([RFC 8610])
dans [cddl/](cddl/).

### 1.3 Décodage strict

Sauf mention contraire, un décodeur **DOIT** refuser une entrée tronquée, une entrée suivie
d'octets en trop, une longueur annoncée au-delà de la borne du champ (avant d'allouer quoi
que ce soit), une valeur hors de son domaine, une liste censée être strictement croissante qui
ne l'est pas, et un texte qui n'est pas de l'UTF-8 valide. Pour tout objet à mise en page
binaire de ce document, l'encodage est **unique** : `encode(decode(b)) = b` pour toute entrée
acceptée. Ce choix suit [RFC 9413] : la tolérance n'est admise qu'aux points d'extension
prévus (TLV du HELLO §5.3, clés des maps CBOR ouvertes §9.2), jamais ailleurs.

### 1.4 Versions, compatibilité et évolution (exigence N14)

**But normatif.** Un nœud d'une version et un nœud d'une version plus récente ou plus
ancienne **DOIVENT** soit se comprendre, soit se refuser avec une raison définie, jamais se
mal comprendre ; on **DOIT** pouvoir ajouter des fonctions sans casser les anciens nœuds. Les
règles suivent [RFC 6709] (extensions), [RFC 9413] (tolérance seulement aux points
d'extension, extensions exercées), [RFC 8701] (GREASE) et la négociation de version de QUIC
([RFC 9000 §15], [RFC 9368]).

#### 1.4.1 Deux sortes de changement

| Sorte | Exemples | Version |
|---|---|---|
| **extension compatible** | TLV de HELLO, clé facultative d'une map CBOR ouverte, nouveau `type` de message de la couche dépôt, trame de la plage ignorable, nouvelle capacité qui ajoute des trames critiques, nouvel ensemble SET ou nouvelle version d'objet derrière une capacité | **mineure** (`2.1.0`) ; l'identifiant de protocole ne change pas |
| **changement incompatible** | mise en page d'une trame existante, sens d'un champ, retrait d'une fonction, règle de sécurité différente | **majeure** : nouveaux identifiants `/inkwell/<classe>/3.0.0` |

Correctif (`2.0.1`) : texte seulement.

#### 1.4.2 Ce qu'on fait de l'inconnu

| Inconnu | Règle | Erreur si refus |
|---|---|---|
| identifiant de protocole (majeure) | multistream-select : celui qui ouvre propose ses identifiants **du plus récent au plus ancien** ; le premier accepté est la plus haute majeure commune (symétrique) | aucune commune : message clair (§1.4.5) |
| TLV de HELLO | identifiant **pair** : ignoré ; identifiant **impair** : « à comprendre », refus | GOAWAY UNSUPPORTED_CRITICAL (`compat.json#tlv-unknown-odd-critical`) |
| capacité | ignorée (l'ensemble effectif est l'intersection) | — (`#cap-unknown`) |
| type de trame `0x40`–`0x7F` (plage **ignorable**) | sautée grâce à sa longueur, comptée (au plus 256 trames et 256 Kio par minute et par pair, puis OVERLOADED ; une extension périodique plus bavarde passe par une capacité, §20.1) | — (`#frame-ignorable-unknown`, `#frame-grease`) |
| type de trame `0x01`–`0x3F` (plage **critique**) non négocié | violation : une trame critique n'existe que par capacité | GOAWAY PROTOCOL_VIOLATION (`#frame-critical-unknown`) |
| classe de flux, ensemble SET, `kind` d'un SET | critiques : n'existent que par capacité | PROTOCOL_VIOLATION (`#set-unknown`) |
| version d'un objet de l'ère classique (op de membre v1 ou v2, attestation v1, ticket `inkwell1:`, lobby 1.0.0) | **malformé**, comme tout octet malformé : sur le fil, violation (§6.1 : la connexion est fermée si l'émetteur est un pair actif ; un étranger est laissé de côté) ; dans un fichier ou un texte, refus ; rien n'est lu au-delà, rien n'est changé, aucun repli ; aucun message particulier n'est dit à la personne que l'erreur générique d'un octet malformé. C'est la seule règle : les §4.1, §4.3, §4.11.5, §4.12, §8.3 et §16 y renvoient | (`hybrid.json#op-v1-refused`) |
| `kind` d'une décision (`policy_op`, §4.4) au-delà de ceux du registre §20.5 | la décision est contrôlée, **gardée et relayée**, sans effet : celles qui la suivent ne se perdent pas (PD-3) | — (`policy.json#fold-later-kind`, avec le lot FM1c-4b3) |
| version d'objet signé **supérieure** à celle que le récepteur lit (op de membre au-dessus de 3, attestation au-dessus de 2, tout autre objet signé de version inconnue) | l'objet est **ignoré sans sanction** (un pair plus récent est honnête), jamais lu comme une autre version (l'octet de version est dans les octets signés) ; le décodeur le refuse comme malformé (`ErrMalformed`, aussi `ErrUnknownVersion`) mais la couche de liaison ne sanctionne que l'erreur sans `ErrUnknownVersion` | — (`#object-version-unknown`) |
| clé d'une map CBOR ouverte | ignorée et non conservée ; si son nom commence par `!`, « à comprendre » : message refusé | refus (`repo.json#compat-critical-key`) |
| `type` d'un message de la couche dépôt | ignoré sans erreur, ni violation ni règle L (`remote-*` restent refusés) | — (`repo.json#compat-unknown-type`) |
| clé ou valeur d'une map CBOR **fermée** (présence) | message jeté (classe à perte) | — |

Les extensions ne peuvent pas devenir une attaque par épuisement : tout ce qui est ignoré
est d'abord borné (taille de trame, TLV ≤ 1024 o au total, profil CBOR §9.2.1 : profondeur,
nombre d'éléments, taille des maps, **y compris dans les champs ignorés**), et les trames
ignorables sont comptées.

#### 1.4.3 Négociation authentifiée, sans rétrogradation

- multistream-select et HELLO passent **à l'intérieur** du canal chiffré et authentifié
  (TLS 1.3 sur QUIC comme sur TCP, de bout en bout même à travers un relais circuit v2) : un
  intermédiaire ne peut ni retirer un identifiant ni modifier le HELLO. Signer le HELLO
  n'ajouterait rien que le canal ne garantisse déjà.
- **Liaison de la négociation** (comme la *Version Information* de [RFC 9368]) : le HELLO
  porte `VERSIONS` (TLV `0x0004`), les majeures que l'émetteur parle. Le receveur **DOIT**
  vérifier que la majeure du flux est la plus haute commune entre ses majeures et `VERSIONS` ;
  sinon GOAWAY VERSION_DOWNGRADE (`compat.json#versions-downgrade`, `#versions-ok`).
- Ce qui porte la sécurité est dans `core/2` et ne se négocie pas (§5.4).
- **Échange de clés hybride (PQ1a, PQ1b)** : toute connexion entre deux nœuds, QUIC, TCP ou circuit de relais, DOIT
  être chiffrée par TLS 1.3 et négocier X25519MLKEM768, le groupe hybride de [RFC 10024] (point de code TLS 1.3
  0x11EC), et DOIT être fermée sinon. Sur TCP et dans un circuit, la seule sécurité de flux offerte est TLS 1.3
  (`/tls/1.0.0`) : multistream-select la choisit avant toute authentification, si bien qu'un second choix laisserait
  un attaquant actif retirer TLS ; un pair qui n'offre qu'une autre sécurité de flux n'obtient aucune connexion. Un circuit v2
  porte sa propre poignée de main TLS de bout en bout sur le flux relayé : le relais n'en voit que les
  enregistrements chiffrés, et un relais qui ne vérifie rien ne rend pas pour autant un circuit classique possible.
  Chaque point vérifie, après la poignée de main, le groupe négocié de toute connexion, entrante ou sortante, vers
  un pair ou vers un relais ; un autre groupe, ou une session reprise (aucune ne l'est : les tickets de session sont
  désactivés des deux côtés), ferme la connexion. Un nœud ne s'en remet pas aux préférences par défaut de sa pile
  TLS : `GODEBUG=tlsmlkem=0` les retire en silence, et la connexion est alors refusée, jamais classique
  ([plan PQ1](../plans/2026-12-05-pq1-post-quantum.md)).

#### 1.4.4 Objets signés et données stockées

- La version d'un objet est liée à sa signature de deux façons : le domaine signé se termine
  par `/vN` (§3.3, pour tous les objets), et l'octet de version de l'objet, quand il en a un,
  fait partie des octets signés (après le `ProjectID` pour `trust-op`, `policy-op`,
  `final-ack` et `listing-op` ; en tête pour `attest`). Le tuple d'auteur (`change`) n'a pas
  d'octet de version : seul son domaine le versionne. Un vérificateur ancien et un récent ne
  peuvent donc pas lire le même octet-chaîne signé de deux façons. Une nouvelle version d'objet
  change l'octet de version, et le suffixe de domaine si la signature couvre autre chose.
- **Toujours lisible** : une implémentation lit et vérifie toutes les versions d'objet définies
  jusqu'à la sienne, pour toujours (un projet en dépend : son identifiant est l'empreinte de sa
  genèse). Exception, décidée par l'utilisatrice les 2026-12-06 et 2026-12-07 : les versions 1 et 2 de l'op de membre, la
  version 1 de l'attestation, le salon `1.0.0` et l'ancien texte de ticket n'existent plus, toute liste étant hybride dès sa
  genèse (§4.11.7) ; leurs octets sont refusés comme malformés ou de version inconnue.
- **Récent → ancien** : une version d'objet nouvelle n'est émise ou relayée qu'aux pairs dont
  l'ensemble effectif contient sa capacité. Si elle change un pli (liste, décisions, ensemble
  admis), elle n'est émise qu'une fois que la décision d'admin `format = <mineure>` (§20.5)
  l'autorise pour le projet ; un nœud qui ne connaît pas cette mineure passe le projet en
  **lecture seule** et le dit, au lieu de calculer un autre pli que les autres.
- **Ancien → récent** : un nœud récent lit tout ce qu'un ancien a signé ; rien à faire.
- **Pas d'arrêt silencieux** : un nœud qui reçoit un objet de version inconnue ne le stocke ni
  ne le relaie (il ne peut pas le vérifier) ; il le compte et le **dit** à la personne (« une
  partie de la liste vient d'une version plus récente d'inkwell : mettez à jour »). Comme une
  version qui change un pli attend la décision `format`, ce cas ne survient qu'avant cette
  décision, chez les nœuds qui la refuseront de toute façon.

#### 1.4.5 Politique de support et de retrait

- Un nœud parle la majeure courante **et la précédente** pendant au moins **12 mois** après la
  publication de la nouvelle (exception : le passage 1 → 2, direct, décidé le 2026-11-01 parce
  qu'aucune version publiée n'avait d'utilisateurs qui se synchronisent).
- Une fonction se retire seulement à une majeure, après avoir été annoncée comme dépréciée
  pendant au moins une mineure (journal des changements du module).
- Face à un pair **trop ancien ou trop récent** (aucune majeure commune), le nœud lit la liste
  des protocoles du pair par libp2p *identify* et le **dit à la personne**, sans échec
  silencieux : « L'appareil de Béa utilise une version d'inkwell trop ancienne : il doit être
  mis à jour pour travailler avec vous » (ou « … plus récente : mettez inkwell à jour »).

#### 1.4.6 Anti-ossification (GREASE)

Un émetteur **DEVRAIT**, au hasard et de temps en temps (au moins une session sur huit),
envoyer : une capacité et un TLV GREASE (`0x?A?A`, identifiant pair) ; une trame GREASE
(`0x4A`, `0x5A`, `0x6A` ou `0x7A`, corps aléatoire ≤ 64 o) sur CONTROL ; une clé GREASE
`_g` + 4 chiffres hexadécimaux dans une map CBOR ouverte ; un message de couche dépôt de
`type` `grease-` + 4 chiffres hexadécimaux. Un receveur **DOIT** tous les ignorer. Les vecteurs
en contiennent (`compat.json`, `repo.json#compat-grease-*`).

#### 1.4.7 Versions des paquets (N13)

Le **module** `protocol` suit son propre SemVer, qui décrit son **API Go**, pas le fil :
`v0.x` jusqu'à l'acceptation de la spec, `v1.0.0` ensuite ; une mineure du module ajoute de
l'API (dont les fonctions d'une mineure du protocole), une majeure du module change l'API (et
le chemin d'import, `/v2`). Le fil est exposé par paquet de majeure (`protocol/sync2`, plus
tard `protocol/sync3`, côte à côte pendant la période de support) et par les constantes
`sync2.ProtocolID` et `sync2.Minor`. Le README du module tient la table « version du module →
identifiants de protocole et mineures ». L'exécuteur de conformité est paramétré par la
version de protocole visée. `@inkwell/protocol` suit les mêmes règles.

### 1.5 Périmètre

| Partie | Statut | Sections |
|---|---|---|
| Identités, cryptographie, objets signés, pli de la liste, ensemble admis | public | §3, §4 |
| Transport libp2p, `control`/`repo`/`presence`/`large` `2.0.0`, `bulk/2.0.0`, `lobby/2.0.0`, ticket | public | §2, §5–§8 |
| Messages automerge-repo, profil CBOR, admission, garde structurelle | public | §9 |
| Contrôle de flux, machines à états, erreurs, bornes | public (comportement observable) | §10–§16 |
| Pont Go ↔ webview (Streams Wails `net`, `store`, `preview`, `present`) | **interne**, hors contrat | Annexe A |
| Organisation du code (acteurs, paquets) | informatif | §1.6, §15 |

### 1.6 Paquets de référence (exigence N13)

La spécification a deux implémentations de référence, utilisables par d'autres
applications et utilisées par inkwell lui-même (aucune copie privée des codecs) :

| Paquet | Contenu | Dépendances permises |
|---|---|---|
| module Go `github.com/oioio-space/inkwell/protocol` (dossier `protocol/`, `go.mod` propre, SemVer `v0.x` tant que la spec est un brouillon, étiquettes `protocol/vX.Y.Z`) | cœur **pur** : types et codecs du fil (§4–§8), profil CBOR et schémas (§9), validation des clés et signatures (§3), pli de la liste (§4.9), ensemble admis (§4.10), machines à états (§7.3, §11) sans E/S ni goroutine, table des bornes en constantes (§16), vecteurs embarqués (`go:embed`) et exécuteur de conformité exporté (§21) | bibliothèque standard, `filippo.io/edwards25519`, `lukechampine.com/blake3` ; **rien** d'inkwell, ni libp2p, ni Wails, ni Automerge |
| module Go `github.com/oioio-space/inkwell/protocol/libp2p` (sous-module, `go.mod` propre) | liaison libp2p : flux par classe, préambules, flux LARGE, lecture au rythme du receveur, `bulk/2.0.0` | le cœur, go-libp2p |
| paquet TypeScript `@inkwell/protocol` (`frontend/packages/protocol`, espace de travail pnpm) | profil CBOR, schémas §9, garde (§9.7) et couverture, crédits du pont, mêmes vecteurs | `cbor-x` (décodage), `@automerge/automerge` (garde) |

Règles de dépendance vérifiées par `scripts/arch-check.sh` : `protocol/...` n'importe rien
de `github.com/oioio-space/inkwell/internal` ni de `cmd` ; l'application importe
`protocol` ; seuls `internal/transport/p2p` et `protocol/libp2p` importent libp2p ; aucun
code Go n'importe Automerge (ADR 0011 inchangée : le cœur Go valide les enveloppes CBOR du
§9, jamais le contenu Automerge). Choix d'un sous-module dans ce dépôt plutôt qu'un dépôt
séparé : la spec, les vecteurs, le code et l'application changent dans le même commit, la CI
les teste ensemble, et Go sait versionner un sous-module (`protocol/v0.3.0`). Un dépôt séparé
reste possible à la 1.0 sans changer le chemin d'import si le module est servi par un
`go-import` personnalisé ; ce n'est pas nécessaire avant.

## 2. Architecture en couches

```
 L4  dépôt        messages automerge-repo (CBOR, profil §9.2) · admission · couverture
                  · garde structurelle (G1–G12) · pages d'historique
 L3  classes      ÉTAT (SET : anti-entropie d'ensembles signés ; ATTEST : dernier gagne)
                  DÉPÔT (fiable, générations, flux LARGE) · PRÉSENCE (à perte)
 L2  session      un protocole libp2p par classe de flux : /inkwell/control/2.0.0 (HELLO,
                  capacités, GOAWAY, SET, ATTEST), /inkwell/repo/2.0.0 (génération dans le
                  préambule), /inkwell/presence/2.0.0, /inkwell/large/2.0.0 (> 64 Kio)
                  /inkwell/bulk/2.0.0 : blobs (WANT/SLICE/MISSING/BUSY, Bao, BLAKE3)
                  /inkwell/lobby/2.0.0 : salon hybride, clé ML-DSA dans la requête, Welcome en flux (§8.9)
                  /inkwell/linkprobe/1.0.0 : sonde de perte d'une connexion QUIC (§8.5)
                  /inkwell/linkproof/1.0.0 : preuve de lien hybride, avant tout autre flux (§8.8)
 L1  transport    libp2p : QUIC v1 ou TCP + yamux, TLS 1.3 et X25519MLKEM768 exigés (§1.4.3) ; relais circuit v2 ;
                  DCUtR ; mDNS « _inkwell._udp » ; contrôle de flux par flux et par connexion
 L0  identité     clé Ed25519 par appareil · PeerID · signatures à domaine séparé
```

Chaque couche ne fait confiance qu'à ce que la couche du dessous a vérifié, dans l'ordre du
§12. Le seul mécanisme de contre-pression du réseau est celui du transport, par flux
([RFC 9000 §4.1] : MAX_STREAM_DATA ; fenêtre par flux de yamux) : un receveur qui ne lit pas
un flux ne freine que ce flux.

## 3. Identités et cryptographie

### 3.1 Clés et PeerID

- Chaque appareil possède une paire Ed25519 ([RFC 8032]). La clé publique (32 octets) est
  son identité dans tous les objets signés.
- Le PeerID est l'identifiant libp2p de cette clé : base58btc du multihash *identité*
  (`0x00`, longueur `0x24`) de la clé encodée en protobuf libp2p (`0x08 0x01 0x12 0x20 ||
  clé`). Il fait 52 caractères et commence par `12D3KooW` (`crypto.json#peer-id-A`).
- Un PeerID **DOIT** être canonique (le ré-encodage de la clé extraite redonne la même
  chaîne), de 1 à 64 octets ASCII imprimables sans espace, et sa clé **DOIT** être valide
  (§3.2).

### 3.2 Validité d'une clé publique

Une clé publique Ed25519 de 32 octets est **valide** si et seulement si :

1. **elle se décode en un point** selon [RFC 8032 §5.1.3] : `y < p` ; `x² = (y² − 1) /
   (d·y² + 1)` a une racine carrée ; si `x = 0`, le bit de signe vaut 0. Un filtre par plage
   et par liste noire ne suffit pas : `02 00…00` (y = 2) a `y < p`, n'est sur aucune liste, et
   n'est pas un point (`crypto.json#off-curve-public-key`) ;
2. son encodage est **canonique** : le ré-encodage du point redonne les mêmes 32 octets
   (`#noncanonical-public-keys`) ;
3. le point est dans le **sous-groupe d'ordre premier** et n'est pas le neutre : `[L]A = O` et
   `A ≠ O`. Cela exclut les huit points d'ordre petit (`#small-order-keys`) et les points
   d'ordre mixte (`#speccheck-2` … `#speccheck-9`). Une clé honnête `A = [s]B` y est toujours.
   Calcul : `[L−1]A + A = O`.

Toute clé qui entre dans le protocole **DOIT** être validée ainsi, au plus tôt, **à chaque
point d'entrée** : filtre de connexion (clé du PeerID distant, avant la fin de la poignée de
main libp2p), décodage d'un PeerID, `author` / `subject` d'une op de membre, `signer` d'une
attestation, `author` d'une décision, d'un accusé ou d'une annonce, `key` d'un tuple
d'auteur ou d'une preuve, hôte d'un ticket, **et au rechargement** de tout objet stocké
(liste, journal, annonces, configuration, import d'un projet). Une clé invalide est refusée
comme une entrée mal formée ; un objet stocké qui en contient une est mis en quarantaine
(§14).

*Raison.* Avec la clé neutre et la signature `R = O, S = 0`, l'équation sans cofacteur est
vraie pour tout message (`#ed25519-small-order-key`) : `crypto/ed25519` de Go et go-libp2p
v0.51.0 l'acceptent, donc quiconque peut s'authentifier sous ce PeerID et signer en son nom
(constat N-1, [Chalkias 2020]). La règle 3, plus stricte que « pas d'ordre petit », rend
le verdict indépendant du choix cofacteur / sans cofacteur pour la clé.

### 3.3 Signatures

- Toute signature est Ed25519 pur sur `"inkwell/" || domaine || "/v1" || 0x00 || message`,
  `domaine` pris au registre §20.4 (`crypto.json#sig-domain-1`). Une signature d'un domaine
  ne vérifie jamais pour un autre.
- **Verdict exact** (un désaccord sur une signature est un désaccord sur la liste) : une
  signature `(R, S)` de `M` par `A` est acceptée si et seulement si (a) `A` est valide
  (§3.2) ; (b) `S < L` (`#ed25519-noncanonical-s`) ; (c) avec `k = SHA-512(R || A || M) mod
  L`, l'encodage du point `[S]B − [k]A` est **octet pour octet** égal à `R` (équation sans
  cofacteur de [RFC 8032 §5.1.7], comparaison des encodages). `R` n'est pas validé
  autrement. C'est `crypto/ed25519.Verify` de Go précédé de (a). Les douze cas de
  [Chalkias 2020] sont dans `crypto.json#speccheck-0` … `#speccheck-11` avec leur verdict ;
  une implémentation **DOIT** les reproduire tous.

### 3.4 Empreintes

| Usage | Fonction | Entrée |
|---|---|---|
| op de membre, décision, accusé, annonce, preuve, identifiant de projet | SHA-256 | encodage complet, signature comprise |
| têtes et modifications de document | empreinte de modification Automerge (SHA-256, 32 octets) | format Automerge |
| identifiant de document dérivé | `BLAKE3("inkwell/doc/v1" ‖ …)[:16]` | §4.6 |
| blob | BLAKE3-256, arbre Bao à groupes de 16 Kio | contenu |

Le `ProjectID` est le SHA-256 de l'encodage de l'op de genèse (§4.1). Il ne change jamais.

### 3.5 Signatures hybrides et agilité (*proposé*, bloc PQ1c, [ADR 0048])

- **Registre `sigalg`** (§20.10) : `0` réservé ; `1` Ed25519 seul (§3.3), l'algorithme implicite des objets v1 et v2,
  jamais écrit dans un octet `sigalg` ; `2` composite ML-DSA-65 + Ed25519 de [RFC 10073]
  (`COMPSIG-MLDSA65-Ed25519-SHA512`, OID 1.3.6.1.5.5.7.6.48) ; `3`–`127` à attribuer par une mineure, avec la décision
  `format` (§1.4.4) ; `128`–`255` réservés à une majeure.
- **Où il vit.** Un objet signé d'une version nouvelle (op v3 §4.11.1, attestation v2 §4.12) porte
  `sigalg u8` en deuxième octet, juste après sa version, **dans les octets signés** : le retirer ou le changer invalide la signature, si bien qu'un tiers ne peut
  pas faire lire un objet sous un algorithme plus faible ([RFC 7696] §2.4, identifiant d'algorithme protégé). La
  longueur de `sig` est fixée par `sigalg` : 3373 octets pour `2`. Un tel objet avec `sigalg` 0 ou 1 est **mal formé**
  (refus : un objet de version nouvelle n'a pas de chemin classique) ; avec un `sigalg` non attribué, il est **ignoré
  sans sanction** comme une version inconnue (§1.4.2), compté et dit, jamais vérifié sous un autre algorithme
  (`hybrid.json#opv3-sigalg-0`, `#opv3-sigalg-1`, `#opv3-sigalg-unknown`).
- **Clé composite** ([RFC 10073 §4.1]) : `pk = mldsa_pk [1952] || ed25519_pk [32]`. La moitié Ed25519 est la clé
  d'identité de l'appareil (§3.1, son PeerID) ; la moitié ML-DSA-65 ([FIPS 204], catégorie 3) est la clé **liée** à
  cette identité, inscrite dans l'op qui admet l'appareil (§4.11.2). Tout octet-chaîne de 1952 octets se décode en clé ML-DSA-65 (FIPS 204, algorithme 23) ; la
  moitié Ed25519 **DOIT** être valide (§3.2, `#composite-small-order-ed25519`) ; l'ordre des moitiés est celui-là
  (`#composite-key-swapped`).
- **Signer** `M` dans le domaine `d` (§20.4) avec `sigalg` 2 : `ctx = "inkwell/" || d || "/v2"` (ASCII, au plus 255
  octets) ; `M' = Prefix || Label || len(ctx) u8 || ctx || SHA-512(M)`, où `Prefix` est l'ASCII
  « CompositeAlgorithmSignatures2025 » et `Label` l'ASCII « COMPSIG-MLDSA65-Ed25519-SHA512 » ;
  `sig = ML-DSA-65.Sign(mldsa_sk, M', contexte = Label) [3309] || Ed25519.Sign(ed_sk, M') [64]` ([RFC 10073 §3.2]).
  `M` est le message du domaine (pour `trust-op` : `ProjectID || op sans sig`, §4.11.2). La moitié ML-DSA **PEUT** être déterministe ou « hedged » (FIPS 204 §3.4) : le vérificateur ne les
  distingue pas. L'empreinte d'un objet couvre sa signature, donc deux signatures d'un même contenu font deux objets.
- **Verdict exact** (`sigalg` 2 ; un désaccord sur une signature est un désaccord sur la liste). La signature `sig` de
  `M` par `pk` dans le domaine `d` est acceptée si et seulement si : (a) `len(sig) = 3373` et `len(pk) = 1984`
  (`#composite-short`, `#composite-long`) ; (b) la moitié Ed25519 de `pk` est valide (§3.2) ; (c)
  `ML-DSA-65.Verify(mldsa_pk, M', sig[0:3309], contexte = Label)` réussit (FIPS 204, algorithme 3, contrôles de norme et
  d'indices compris ; `#composite-mldsa-flipped`, `#composite-mldsa-without-label`) ; (d) `sig[3309:3373]` est une
  signature de `M'` par la moitié Ed25519 selon le verdict exact du §3.3, appliqué à `M'` tel quel, sans le préfixe
  `"inkwell/" || d || "/v1" || 0x00` des signatures v1 (`#composite-ed25519-flipped`,
  `#composite-ed25519-noncanonical-s`). Les deux moitiés **DOIVENT** vérifier ; l'ordre des contrôles est libre (aucun
  secret n'y est en jeu). Une signature d'un domaine ne vérifie jamais pour un autre (`#composite-other-domain`). Les
  deux cas de l'annexe E de [RFC 10073] (`id-MLDSA65-Ed25519-SHA512`) sont `#composite-rfc10073-e` et
  `#composite-rfc10073-e-ctx`.
- **Réutilisation de la clé Ed25519** (écart assumé à [RFC 10073 §3.1, §9.3], qui interdit de réutiliser une clé
  composante). La moitié Ed25519 est la clé d'identité, qui signe aussi les objets v1 et v2 (`"inkwell/" || d || "/v1"
  || 0x00 || …`, §3.3) et le certificat TLS de libp2p (`"libp2p-tls-handshake:" || …`). Aucun de ces trois préfixes,
  `"inkwell/"`, `"libp2p-tls-handshake:"` et `Prefix`, n'est préfixe d'un autre : une signature Ed25519 de l'une de ces
  familles ne vérifie jamais pour une autre ([RFC 10073 §9.4]). Retirer la moitié ML-DSA (« stripping ») ne laisse
  qu'une signature Ed25519 de `M'`, preuve de la composite d'origine (`#composite-ed25519-half-over-m-prime`) qu'aucun
  vérificateur d'inkwell n'accepte comme signature v1 (`#composite-ed25519-half-not-v1`) ; et une liste n'accepte que
  des ops composites (R-0, §4.11.3). Raison de l'écart : l'identité reste la clé Ed25519 (PeerID,
  rang, liste ; [ADR 0048], option D5 du plan PQ1).
- **Objets proposés.** `policy-op` a sa forme hybride au §4.4. `final-ack`, `listing-op`, le tuple d'auteur et la
  preuve d'équivoque (§4.5 à §4.8) ne sont pas encore émis : ils naîtront avec `sigalg u8 || sig` à la place de `sig
  [64]`, sans version classique ; leur forme exacte (dont une signature composite par lot de tuples d'auteur, plan PQ1)
  est fixée avec leur implémentation.

## 4. Objets signés

### 4.1 Op de membre : un seul format

Il n'existe qu'**un** format d'op de membre : la version 3, hybride, composite-signée (§4.11). Les versions 1 et 2 (classiques) sont
**malformées** (§1.4.2, ligne de l'ère classique), une version supérieure à 3 est ignorée sans sanction (§1.4.2, ligne des
versions supérieures) : rien n'est lu au-delà, rien n'est appliqué, et il n'y a aucun repli (décision de l'utilisatrice du 2026-12-07 : aucune version n'est publiée, aucun projet classique n'est à conserver).
Les contraintes de chaque `kind`, le stockage et la liste scellée de 1024 ops sont ceux du §4.11 et du §6.1 ; le pli
est celui du §4.9. Vecteur de refus : `hybrid.json#op-v1-refused`.

### 4.2 Frontières vues d'une op

`seen` (la frontière du journal de décisions vue par l'auteur, [ADR 0030] D1) et `seen_listing` (les bouts de chaînes
d'annonces vus, [ADR 0031] §2, `SeenListing`) sont des champs de l'op de version 3 (§4.11.1), chacun strictement
croissant et d'au plus 64 hachages ; une genèse n'en porte pas. Une op qui coupe, suspend ou enregistre un départ les
porte comme toute autre op.

**Quand `seen` est rempli** (bloc FM1c-4a, *proposé*). Le pli du §4.9 ne lit jamais `seen` : une op s'intègre sans les
décisions qu'elle nomme, et deux ops qui ne diffèrent que par `seen` ont le même effet sur la liste.

- **SV-1.** L'appareil qui émet une op, quel que soit son `kind` hors genèse, **DOIT** y mettre la frontière du journal
  de décisions qu'il détient à cet instant : les décisions stockées qu'aucune autre ne voit. Tant que son journal est
  vide, `seen` est vide. Dans une implémentation, la liste tient cette frontière d'une seule source, donnée à sa
  création, jamais de chaque appelant. Un récepteur n'a aucun moyen de savoir si `seen` est complet : l'omission
  n'est pas une faute, elle fait tomber les décisions que l'op n'a pas vues (D1(b) de l'[ADR 0030]).
- **SV-2.** Au-delà de 64 têtes, l'émetteur garde d'abord celles qui couvrent les décisions du **sujet** de l'op (une
  tête couvre ses ancêtres), puis les autres. Une décision du sujet qui reste hors de `seen` tombe avec la coupe.

**Ce que la liste répond à une décision** (fonctions pures des ops stockées ; API : ADR 0030, « API exposée »). Une
*frontière* est l'ensemble des ops de membres qu'une décision nomme dans `members`.

- **SV-3, passé.** `past(F)` est l'ensemble des ops de F et de leurs ancêtres, annulées comprises. Une frontière se juge
  entière : si F nomme une op qui n'est pas stockée (inconnue, refusée, ou en attente d'un parent), elle n'a pas de
  passé, et `AdminAt`, `EverAdmin` et `InPast` répondent non. Le passé d'une frontière vide est vide.
  `InPast(h, F)` : h est dans `past(F)`.
- **SV-4, `EverAdmin(k, F)`** : une op de `past(F)` donne à k le rôle admin (genèse, Add ou SetRole), qu'elle ait pris
  effet ou non. La réponse ne change plus une fois F stockée : elle sert à l'admission (A4).
- **SV-5, `AdminAt(k, F)`** : une op de k dont les parents seraient F passerait les règles 3(a) et S3(a) du §4.9, **les
  ops debout étant celles de la liste entière**, jamais celles du passé de F plié seul. Sinon un admin retiré
  continuerait de décider par une clé qu'il promeut dans une op antidatée : aucune coupe ne nomme cette clé. La réponse
  peut donc changer quand une op concurrente arrive.
- **SV-6, `CutsOn(k, F)`** : les ops debout de sujet k qui retirent k, lui donnent un rôle inférieur à admin ou le
  suspendent, par une autre clé ou par k lui-même, et qui ne sont pas dans `past(F)`, en ordre ≺, chacune avec son
  `seen`. Toute coupe de soi debout compte, pas seulement la « sortie » du §4.9, que seul fait un admin aux yeux de ses
  ancêtres. Une frontière sans passé n'a vu aucune coupe : elles y sont toutes. Une suspension levée en est
  toujours une (S3(b)) ; une reprise, une promotion, une op annulée et la coupe d'un aîné déjà parti par un plus jeune
  (exception de la règle 2) n'en sont pas.
- **SV-7.** Deux appareils qui stockent les mêmes ops donnent les mêmes réponses, quel que soit l'ordre d'arrivée.
  La première question qui suit l'arrivée d'une op paie le pli du §4.9, comme toute lecture de la liste ; les autres ne
  le refont pas. Chacune coûte alors au plus |F| ≤ 64 unions d'ensembles d'ancêtres, puis un parcours des 1024 ops, même
  sur une liste écrite par un membre hostile.

Une décision de y tient (D1) si `AdminAt(y, members)` et si chaque coupe de `CutsOn(y, members)` a la décision dans le
passé de son `seen`. Modèle : [alloy/Decisions.als](alloy/Decisions.als). Vecteurs : `trustquery.json` (*proposé*),
décodeur `trust_query` : `inputs_hex` les ops, dont l'ordre ne compte pas ; `context.project_hex` ; `expect.queries`,
chacune avec `ask` (`admin_at`, `ever_admin`, `in_past`, `cuts_on`), `key_hex` ou `op_hex`, `frontier_hex`, et la
réponse : `answer`, ou `cuts` (`hash_hex`, `seen_hex`). L'exécuteur TypeScript les vérifie à partir de FM1c-4b3.

### 4.3 Attestation : un seul format

Une attestation est de version 2 (§4.12) : composite-signée, sur une liste hybride. Une attestation de version 1
(classique) est malformée (§1.4.2, ligne de l'ère classique) ; une version supérieure à 2 est ignorée sans sanction (§1.4.2). La validité (projet de la session, signature, `signer` appareil
de rôle écriture ou admin non suspendu dans la liste courante, `doc` dans l'ensemble admis du §4.10), sa portée (la
couverture du §9.4) et la conservation de plusieurs attestations d'un même (document, signataire) (§6.2) sont celles
du §4.12 ; `doc` fait au plus 64 octets (§9.2.3).

### 4.4 Décision d'admin, version 1 (*proposé*, blocs FM1c-4b1 à FM1c-4b3)

Une décision met des fichiers à la corbeille, les garde ou les restaure ([ADR 0030] §2 ; un seul format, hybride dès
sa naissance, §3.5). Le **journal** est l'ensemble des décisions d'un projet : un graphe (`prev`) d'objets adressés par
le SHA-256 de leur encodage complet. Ce paragraphe dit ce qu'est une décision, qui l'accepte et ce qu'elle dit d'un
fichier ; son transport, ses débits par pair, son stockage et le pont viennent avec FM1c-5 (§6.1, set 2), son effet sur
le disque avec FM1c-6a. Chaque règle nomme son lot : **4b1**, la décision et son admission ; **4b2**, ce que dit le
journal et l'émission ; les vecteurs partagés et la référence TypeScript sont le lot 4b3. Avant la fusion de son lot,
une règle n'est appliquée par aucun code.

```
policy_op_v1 {
  version   u8      = 1
  sigalg    u8      = 2 (§3.5)
  kind      u8      1 trash | 2 keep | 3 restore   (registre §20.5)
  lamport   u64     ≥ 1
  author    [32]    clé Ed25519 valide (§3.2)
  nprev     u8      0–64 ;  prev    [32] × nprev, strictement croissants
  nmembers  u8      1–64 ;  members [32] × nmembers, strictement croissants
  corps, selon kind :
    1, 2    gesture [16] ≠ 0 ; total u32 ;
            nplain u16 ; nplain × ( node [16] ) ;
            nasked u16 ; nasked × ( node [16] ; req [16] ≠ 0 )
    3       author [32] valide ; gesture [16] ≠ 0
  sig       [3373]  composite, domaine « policy-op », message = ProjectID || tout ce qui précède sig
}                    taille totale ≤ 8192 octets
```

- **PD-1 (4b1), une seule forme.** Chaque liste de nœuds est strictement croissante ; un nœud n'est que dans l'une des
  deux ; un nœud qui règle une demande est dans la seconde, avec l'identifiant `req` de celle-ci (§4.10) ; `1 ≤ nplain
  + nasked ≤ total`. Toute autre forme, un octet de trop ou de moins, une longueur annoncée au-delà des octets restants
  (lue avant toute allocation) : malformé. `total` est le nombre de nœuds du geste entier : un nombre à montrer, dont
  rien ne dépend.
- **PD-2 (4b1), versions.** La taille totale, puis `version` et `sigalg` se lisent d'abord ; moins de deux octets :
  malformé. Version supérieure à 1, ou `sigalg` supérieur à 2 : la décision est ignorée sans sanction (§1.4.2), ni
  gardée ni relayée, et celles qui la suivent attendent ; une telle version ne s'émet donc qu'après la décision
  `format` (§1.4.4). `version` 0, `sigalg` 0 ou 1, `kind` 0 : malformé.
- **PD-3 (4b1), `kind` d'une version plus récente** (4 à 255). Le corps est opaque : il va jusqu'à `sig`. La décision
  passe les mêmes contrôles, se garde, se relaie et compte dans les bornes ; elle n'a **aucun effet** ici. Un appareil
  ancien ne perd donc pas les décisions qui la suivent. Un appareil qui connaît ce `kind` et trouve son corps hors
  forme **DOIT** la garder de même, sans effet : la refuser séparerait son journal de ceux qui ne le connaissent pas.
  Deux appareils qui ne lisent pas le même `kind` peuvent donc répondre différemment d'un même fichier : un `kind` qui
  change ce que la présente version répond ne s'émet qu'après la décision `format` (§1.4.4).

**Admission.** Ce qui suit ne lit que la décision et ce qu'elle nomme : tous les appareils répondent pareil, sauf pour
l'attente et le scellement. Les contrôles se font **dans cet ordre**, et le premier qui échoue donne la réponse : la
forme (PD-1 à PD-3), les membres, l'auteur, la signature, les parents, l'horloge, le compte de l'auteur ; le
**scellement en dernier**. Seule une décision malformée est une violation (§6.1). Toute autre réponse, une signature
fausse comprise, est ignorée sans sanction et comptée au débit du pair qui l'envoie, comme pour une op de membre
(§4.11.5).

- **PD-4 (4b1), membres.** `members` est la frontière de la liste vue par l'auteur. Si l'une de ses ops n'est pas
  stockée, la décision **attend** ; ce n'est jamais un refus.
- **PD-5 (4b1), auteur.** `EverAdmin(author, members)` (SV-4) ; sinon refusée.
- **PD-6 (4b1), signature.** Elle vérifie (verdict exact du §3.5) sous la clé liée à l'auteur dans le passé de
  `members`, la même définition que K-1 pour une op dont les parents seraient `members` (§4.11.3) ; sans clé unique,
  refusée.
- **PD-7 (4b1), parents.** Un `prev` inconnu : la décision attend. Le **passé** d'une décision est l'ensemble de ses
  `prev`, des leurs et ainsi de suite, elle-même exclue ; elle **a vu** ce que contient son passé, et rien d'autre.
  `lamport = 1 + max(lamport des prev)`, 1 sans `prev` ; sinon refusée. Le geste nommé par un `restore` n'est pas un
  parent : il peut manquer, et rien n'est vérifié de son auteur.
- **PD-8 (4b1), bornes.** Le passé d'une décision contient au plus 1023 décisions de son auteur, de tout `kind` ; sinon
  refusée. Le compte se fait dans ce passé, jamais par ordre d'arrivée : deux appareils ne gardent pas deux parts
  différentes de la chaîne d'un auteur. À 8192 décisions, le journal est **scellé** : il ne stocke plus rien et
  continue de répondre. Ces 8192 sont, elles, les premières arrivées : deux appareils scellés par des décisions
  différentes diffèrent **pour toujours**, quoi qu'ils s'échangent ensuite (voir Sécurité).
- **Attente (4b1).** Au plus 256 décisions, chacune 2 périodes (§16.1) à compter de sa première arrivée, et seulement
  d'un auteur admin non suspendu dans la liste courante, dont la signature vérifie : sous la clé de PD-6 si `members`
  est stocké, sinon sous celle qui lui est liée aujourd'hui. Les autres ne sont pas gardées : elles reviennent au tour
  suivant. Une décision qui attend est jugée de nouveau dès que ce qu'elle nomme arrive ; refusée, elle libère aussitôt
  sa place. Si elle revient entre-temps, elle n'est stockée qu'une fois.

**Ce que dit le journal** (fonction pure des décisions et des ops de membres stockées ; `≺` = `lamport`, auteur,
empreinte).

- **PD-9 (4b2), debout.** Une décision tient si `AdminAt(author, members)` et si chaque coupe de `CutsOn(author,
  members)` l'a dans le passé de son `seen` (SV-5, SV-6) ; une empreinte de `seen` pas encore reçue ne couvre rien. Une
  décision ne tombe pas parce que celle qu'elle suit tombe. Une décision `trash` ou `keep` porte sur les nœuds qu'elle
  nomme.
- **PD-10 (4b2), `restore`** nomme un geste : un auteur et l'identifiant qu'il a tiré (le même identifiant d'un autre
  auteur est un autre geste). Elle garde chaque nœud nommé par une décision `trash` de ce geste qui **tient**, même
  arrivée après elle, ou qu'elle avait vue **et qui tenait à ce que l'auteur de la restauration savait** :
  `AdminAt(author, members)` de celle-là, et aucune coupe de `CutsOn(author, members)` qui soit dans le passé des
  `members` de la restauration ne l'a laissée hors de son `seen`. Tombée **depuis**, par une coupe que l'auteur de la
  restauration ne connaissait pas, elle reste donc restaurée ; déjà morte pour qui restaure, elle ne compte pas, même
  vue. La restauration ne touche rien d'autre : ce qu'un autre geste seul a mis à la corbeille y reste, et un auteur
  retiré n'ajoute rien à un geste déjà restauré, ni à celui que restaure quelqu'un qui le sait retiré.
- **PD-11 (4b2), registre.** Pour un nœud, parmi les décisions debout qui portent sur lui, on garde celles qu'aucune
  autre d'entre elles n'a vue. Si l'une garde ou restaure : **gardé** (un refus gagne, FM-08), et *contesté* si une
  autre met à la corbeille. Sinon, s'il en reste : **à la corbeille**, par la ≺-dernière. Sinon : non décidé. Aucun
  héritage : un nœud n'est à la corbeille que si une décision le nomme, lui, jamais pour son dossier ([ADR 0030] §3,
  amendé).
- **PD-12 (4b2), demandes.** La demande `req` d'un nœud est réglée si une décision debout nomme ce nœud avec ce `req`,
  même remplacée depuis. Une autre demande sur le même nœud est une autre question.

**Émettre.** Un appareil **DOIT** :

- **PD-13 (4b2), geste et budget.** Tirer au hasard l'identifiant d'un geste, jamais réemployé ; nommer chaque nœud, un
  dossier après ce qu'il contient, en autant de décisions qu'il faut, chacune suivant la précédente. Les compter
  **avant** de signer et n'en signer aucune si elles dépassent ce qui reste : 992 décisions par auteur pour un `trash`,
  1024 pour un `keep` ou un `restore`, ou les places du journal si elles sont moins nombreuses. Les 32 dernières
  servent à refuser et à restaurer. Ces 992 sont une règle de l'émetteur : un récepteur ne les vérifie pas. Ne rien
  signer non plus qui ne tiendrait pas.
- **PD-14 (4b2), `prev`.** Nommer 64 têtes au plus, dans cet ordre : pour un `trash`, celles qui couvrent les décisions
  qui gardent un nœud du geste et qu'aucune autre n'a remplacées ; celle qui couvre sa propre dernière décision ;
  celles qui couvrent les décisions debout portant sur les nœuds du geste, ou, pour un `restore`, les `trash` debout de
  ce geste ; puis les autres, celles qui sont debout d'abord. Un `trash` qui ne peut pas couvrir tous ces refus ne
  l'emporterait pas : ne rien signer et le dire. Un `keep` ou un `restore` se signe **toujours** : il l'emporte aussi
  sur ce qu'il n'a pas vu. `seen` d'une op de membre suit SV-2, d'après les décisions **debout** du sujet.

**Sécurité.** Un admin hostile peut tout mettre à la corbeille, tout garder, ajouter des fichiers à son propre geste
tant qu'il est admin, même déjà restauré, et sceller le journal : les 1024 par auteur bornent un usage, pas une
attaque, car un admin, même retiré, se donne d'autres clés par des ops antidatées (A4 les admet, mortes). Une mise à la
corbeille se défait par **une seule** décision `keep` ou `restore`, quel que soit le nombre de décisions concurrentes
qui la portent. L'inverse n'est pas vrai : plus de 64 refus concurrents d'un admin en place empêchent une mise à la
corbeille, jusqu'à ce que d'autres décisions les aient réunis, ou que cet admin soit retiré. Rien n'est détruit tant
que rien ne purge (FM1c-14). Un non-admin ne fait rien garder. **Scellement** : les appareils cessent alors de
converger sur les dernières décisions ; FM1c-14 devra réunir deux ensembles scellés différents, et rien ne doit être
détruit sur la réponse d'un journal scellé. **Résiduels de PD-10** : la décision restaurée ne compte plus pour personne
si, après la restauration, l'op qui a fait admin son auteur tombe, ou si une coupe que l'auteur de la restauration
connaissait, annulée alors, tient de nouveau ; un fichier qu'une autre décision met aussi à la corbeille y retourne.
**Confidentialité** : tout pair du projet lit qui a décidé quoi et les identifiants des nœuds, jamais un nom de
fichier.

**Coût.** Une décision reçue : une vérification composite et un pli de la liste à son passé, dont le coût croît comme
le carré du nombre d'ops sur un même membre (borné par §16.1). Le premier verdict demandé après une arrivée replie le
journal ; les suivants non. Une implémentation résout le `seen` de chaque coupe une fois par pli, pas une fois par
décision, et garde le verdict de chaque coupe de soi (§4.9) avec son op : il ne dépend que de ses ancêtres.

Modèle : [alloy/Decisions.als](alloy/Decisions.als). Octets exacts d'une décision de chaque forme, avec ses champs :
`protocol/policy/testdata/records.json` (4b1). Jusqu'au lot 4b3, `protocol/vectors/policy.json` contient encore la
forme abandonnée, sous le même nom de décodeur `policy_op` : il ne décrit pas ce paragraphe. Ses vecteurs (4b3,
*proposé*) : décodeurs `policy_op` (`context` : `project_hex`, `author_key_hex` ; `expect.hash_hex`) et `policy_fold` :
`inputs_hex` les ops de membres, `context.records_hex` les décisions, dans un ordre qui ne compte pas ; `expect.stored`
les empreintes gardées, `expect.standing` celles qui tiennent, `expect.nodes` (`node_hex`, `verdict`, `contested`,
`by_hex`) et `expect.settled` (`node_hex`, `req_hex`, `by_hex`).

### 4.5 Accusé final, version 1 (*proposé*, ADR 0031 M8)

```
final_ack_v1 {
  version     u8    = 1
  author      [32]  clé valide d'un appareil admin
  nmembers    u8    1–64 ;  members   [32] × nmembers, strictement croissants
  ndecisions  u8    1–64 ;  decisions [32] × ndecisions, strictement croissants
  nentries    u8    1–96 ;  entries (doc [16] ; gen u32 ; purge [32]) × nentries,
                            strictement croissantes par (doc, gen)
  sig         [64]  domaine « final-ack », message = ProjectID || tout ce qui précède sig
}                    taille totale ≤ 8192 octets
```

`purge` est l'empreinte de la décision `doc/<id> = purged` accusée. Finalité : [ADR 0031] §2
(« Purge et restauration »), prédicat pur et monotone sur les accusés détenus.

### 4.6 Annonce de document, version 1 (*proposé*, ADR 0031 M3)

```
listing_op_v1 {
  version     u8    = 1
  sort        u8    1 variant | 2 adopt   (3 node : réservé à l'index de l'ADR 0023)
  author      [32]  clé valide
  position    u32   ≥ 1 : rang sur la chaîne de l'auteur (variantes et adoptions)
  slot        u16   variant : 1 ≤ slot ≤ Q (§4.10) ; adopt : slot de l'op adoptée
  nprev       u8    0 si position = 1, 1 sinon ;  prev [32] × nprev (annonce précédente de l'auteur)
  nmembers    u8    1–64 ;  members   [32] × nmembers   (frontière de la liste vue)
  ndecisions  u8    0–64 ;  decisions [32] × ndecisions (frontière du journal vue)
  anchor      [32]  variant : empreinte de la modification d'ancrage ; adopt : empreinte de l'op adoptée
  sig         [64]  domaine « listing-op », message = ProjectID || tout ce qui précède sig
}                    taille totale ≤ 4096 octets
```

`DocId = BLAKE3("inkwell/doc/v1" ‖ ProjectID ‖ author ‖ sort ‖ slot ‖ anchor)[:16]` pour une
variante (`slot` en `u16`) ; une adoption désigne le `DocId` de l'op adoptée. Le
`documentId` automerge-repo est le bs58check de ces 16 octets. Il est **toujours
recalculé**, jamais reçu. Règles d'admission L1–L5, équivoque, adoption : [ADR 0031] §2,
résumées au §4.10.

### 4.7 Signature d'auteur d'une modification (*proposé*, ADR 0031 M1, G12)

Chaque modification Automerge émise porte un tuple signé par l'appareil qui l'a écrite :

```
changesig = Ed25519(key, "inkwell/change/v1" || 0x00 || ProjectID || key [32] || epoch [16]
                         || seq u64 || hash [32])
actor     = BLAKE3("inkwell/actor/v2" || ProjectID || key || epoch)[:16]
```

`epoch` est un aléa de 16 octets tiré et persisté par l'appareil, un par génération de
poignée Automerge, jamais réutilisé. `seq` et `hash` sont ceux de la modification. Sur le
fil, les tuples voyagent groupés par (clé, epoch) dans la trame AUTHOR (§5.2), **avant** le
message REPO ou LARGE qui contient les modifications, sur le même flux.

```
author_batch { key [32] ; epoch [16] ; n u16 ≥ 1 ; n × ( seq u64 ; hash [32] ; sig [64] ) }
```

Le receveur vérifie chaque signature (§3.3) ; la garde vérifie que l'acteur de la
modification est `actor(key, epoch)`, que `seq` et `hash` correspondent (G12, §9.7).
L'autorisation reste la couverture (§9.4) : les deux sont exigées.

### 4.8 Preuve d'équivoque, version 1 (*proposé*, ADR 0031 M9)

```
evidence_v1 { version u8 = 1 ; key [32] ; epoch [16] ; seq u64 ;
              hash_a [32] ; sig_a [64] ; hash_b [32] ; sig_b [64] }     249 octets
```

`hash_a < hash_b` (ordre des octets), et les deux tuples vérifient (§4.7). Elle se vérifie
sans Automerge. Gardée : la première par (key, epoch), au plus 4 par `key`.

### 4.9 Pli de la liste des membres (normatif)

La liste est une **fonction de l'ensemble des ops stockées**, indépendante de l'ordre
d'arrivée ; deux implémentations qui détiennent le même ensemble **DOIVENT** obtenir la même
liste. Ce texte reprend `internal/trust/doc.go` (référence exécutable, testée dans tous les
ordres) et les [ADR 0005], [ADR 0017], [ADR 0021].

Notations. `≺` ordonne les ops par (lamport, author, empreinte) et prolonge la causalité ;
`pos(o)` est l'indice de `o` dans `≺`. « o voit p » : p est un ancêtre strict de o. Deux ops
sont concurrentes si aucune ne voit l'autre. Une **op de rôle** sur x est un Add, SetRole ou
Remove de sujet x, ou la genèse pour le créateur. C'est un **octroi** si elle donne admin, une
**coupe** si c'est un Remove ou un rôle inférieur. Niveaux : Remove < lecture < écriture <
admin.

1. **Ancienneté.** Le créateur a le rang 0. Le rang d'une autre clé est `pos(g)` du premier
   (selon `≺`) octroi debout qui survit (règle 4) sur elle ; sans octroi, la clé n'a pas de
   rang. Plus petit = plus ancien. Les rangs sont distincts et gardés après rétrogradation.
2. **Portée.** Une op de rôle de y sur une autre clé x ne compte que si x n'a pas de rang ou
   est plus récent que y. Exception : un Remove, ou un SetRole/Add vers un rôle inférieur
   sans `name` ni `person`, sur un plus ancien qui **n'est pas admin** à cette op (règle 3(a)
   évaluée pour lui). Un octroi ou un renommage ne compte jamais sur un plus ancien. Une clé
   peut agir sur elle-même, mais une coupe de soi ne compte que s'il existe un autre admin
   dans la liste calculée sur les seuls ancêtres de cette op : le dernier admin ne peut pas
   partir.
3. **Debout.** Une op o de y est debout si et seulement si : (a) y est admin à o (parmi les
   ops de rôle sur y que o voit et qui survivent, la dernière selon `≺` est un octroi ; la
   genèse est debout par elle-même) ; (b) aucune coupe debout de y par une autre clé n'est
   concurrente à o, et aucune **sortie** de y n'est concurrente à o, sauf si o est elle-même
   une sortie ou est épargnée par elle ; (c) la règle 2 l'admet. Une **sortie** est une coupe
   de y par y alors que y est admin avec un autre admin dans la liste de ses ancêtres, sans
   coupe debout de y par une autre clé qui lui soit concurrente. Une sortie debout termine la
   carrière de y ; elle épargne une op o de y concurrente quand une op d'une autre clé, dans
   l'ensemble plié, voit o sans voir la sortie. Une op qui n'est pas debout n'a aucun effet.
4. **Survie.** Une op de rôle debout sur x par une autre clé est écartée si une op de rôle
   debout concurrente sur x par une autre clé donne un niveau inférieur (la révocation bat un
   octroi concurrent). Les ops d'une clé sur elle-même survivent toujours et n'écartent rien ;
   les coupes qu'autorise l'exception de la règle 2 n'écartent rien et sont écartées par un
   octroi concurrent qui survit.
5. **Résultat.** Le rôle de x est celui de la dernière (selon `≺`) op de rôle qui survit sur
   x ; si c'est un Remove, ou s'il n'y en a pas, x n'est pas membre. Add et SetRole fixent le
   nom quand il n'est pas vide (le nom de la genèse est le titre du projet) ; un Remove
   oublie les noms antérieurs. `person` vient du dernier Add qui survit après le dernier
   Remove qui survit (son empreinte si `person` est nul), sinon de l'op qui a admis x. Ordre
   d'affichage : `≺` de cet Add, le créateur en premier.
6. **Suspension** (Suspend/Resume, par un admin, sur une autre clé ; pas une op de rôle).
   S1 portée : comme la règle 2 (exception comprise). S2 état : on garde les ops de
   suspension sur x qui voient chaque Remove qui survit de x par un plus ancien ; celle d'un
   plus récent sur un plus ancien est écartée par un octroi qui survit et qu'elle ne suit
   pas ; un Resume concurrent à un Suspend gardé est écarté ; x est suspendu si la dernière
   gardée est un Suspend. S3 effet : en plus de la règle 3, une op o de y n'est debout que si
   y n'est pas suspendu à o (S2 sur ce que o voit) et si aucun Suspend debout de y par une
   autre clé n'est concurrent à o.

Chaque règle sur les ops de y ne lit que les ops des clés plus anciennes que y et les
siennes : un seul balayage par rang décide de tout, en O(n²/64 + n·e). Chaque coupe de soi
(une op qui n'est pas un octroi et dont le sujet est l'auteur) est en plus jugée par un
balayage de ses seuls ancêtres, fait une seule fois : un pli fait au plus 1 + s balayages
pour s coupes de soi (exactement 1 + s quand l'auteur de chacune a un rang), chacun au coût
d'un balayage donné ci-dessus, et ces balayages lisent au plus n + Σ|anc(k)| ops, soit au
plus 524 800 ops balayées pour une liste scellée ; ce nombre compte les ops données aux
balayages, ce n'est pas une borne de temps. Une liste scellée
(1024 ops) dont deux répliques détiennent des ensembles différents (seulement si un ex-admin
les a inondées) **DOIT** le dire : « liste de membres saturée — créez un nouveau projet ».

### 4.10 Ensemble admis de documents (normatif)

L'**ensemble admis** est la seule liste des `documentId` qu'un pair accepte, partage, charge
et pour lesquels il garde des attestations. C'est une fonction pure des ensembles signés
(§6.1) :

```
admis = racine ∪ G ∪ annonces debout sous le point de gel ∪ documents adoptés
        ∪ { d : doc/d = kept et d issu d'une annonce détenue }
        ∪ { d : legacy/d }  ∪ documents de récupération des décisions equiv/
        \ { d : doc/d = purged }
```

- **racine** : document de `root_url` de la genèse, si `root_url` est une URL de document (DU-1, §9.2.4) ; sinon la
  genèse ne nomme aucune racine et l'annonce de l'invitant fait foi (DU-3) ;
- **G**, l'index, calculé par chaque pair sans réseau, octet pour octet ([ADR 0030] §3) : une
  modification d'acteur `a0 = BLAKE3("inkwell/index-actor/v1" ‖ ProjectID)[:16]`, `seq 1`,
  `startOp 1`, `time 0`, `deps []`, qui pose à la racine `schema = 1`, `nodes = {}`,
  `packages = {}` et le nœud principal `main.typ` pointant vers `root_url`, d'identifiant
  `BLAKE3("inkwell/main-node/v1" ‖ root_url)[:16]` ; son `documentId` est
  `BLAKE3("inkwell/index/v1" ‖ empreinte(G))[:16]` (bs58check). Un vecteur doré figera
  l'empreinte de G (étape 8) ;
- **Annonce debout** (ADR 0031 L1–L5) : canonique et signée (L1) ; passé (`prev`,
  `members`, `decisions`) détenu (L2, sinon attente bornée par auteur, §16) ; `position`
  exacte et `slot` jamais répété sur la chaîne de l'auteur (L3) ; l'auteur écrit et n'est
  pas suspendu dans le pli de `members` (L4) ; nombre de variantes ≤ `Q = 32 + 32 × octrois`,
  où `octrois` compte les décisions `quota/<clé de l'auteur>` debout dans le passé de
  `decisions` (L5) ; aucune coupe de l'auteur ne lui est concurrente ; sous le **point de
  gel** : deux annonces d'un auteur à la même position gèlent sa chaîne à partir de là.
- **Adoption** : une op `adopt` vérifie L1, L4 et L5 de l'op adoptée à son émission ; une
  par (adoptant, auteur étranger, slot), jamais imbriquée.
- Un document d'un autre projet n'est jamais admis. Le pli est recalculé à chaque
  changement des ops de membres, de décisions ou d'annonces.

Le détail (purge, finalité, arbitrage `equiv/`) est dans [ADR 0031] §2 ; ce paragraphe en
est l'énoncé normatif minimal pour décider l'admission d'un `documentId`.

#### 4.10.1 Ensemble admis intérimaire et documents de fichier (blocs ED1 et FM1a, ADR 0047 et ADR 0050)

Jusqu'à l'étape 8 de l'[ADR 0034] (PT4), les annonces n'existent pas. Chaque fichier texte du projet a son propre
document (règles ED-1 à ED-17 du plan `docs/plans/2026-12-03-ed1-edit-any-file.md` ; [ADR 0047]). L'ensemble admis
est alors :

```
admis = racine ∪ G ∪ variantes(racine) ∪ T ∪ variants(T)
T     = { url des 256 premiers nœuds texte de materialize(G), par identifiant de nœud croissant }
```

`variants(T)` (K4 du plan ED1 §9) : les variantes que liste le `meta.variants` de chaque document de fichier admis,
lues par le même lecteur que celles de la racine (`AdmittedSet.refreshVariants`). Racine et fichiers partagent **un
seul budget de 255 variantes**, rempli dans l'ordre d'arrivée et collant ; au-delà, une variante n'est pas admise sur
ce pair (même classe de divergence bornée qu'ED-13). Une variante n'a pas de variantes (un seul niveau) ; un document
déjà admis garde la sorte sous laquelle il l'a été, sauf une variante que G nomme sous l'identifiant de nœud dérivé de
son document (`fileNodeId`, ADR 0047) : c'est ce document de fichier, sur tout pair et quel que soit l'ordre de lecture
(revue K de l'ED1, point 8 : une liste de variantes ne peut pas prendre d'avance l'identifiant prévisible de la genèse
d'un fichier à venir).

- **ED-4.** Un pair **DOIT** admettre exactement cet ensemble, et aucun autre `documentId`. G est calculé localement,
  octet pour octet, comme ci-dessus (ADR 0030 §3), et chargé par `import(octets, {docId})`.
  - L'ensemble est **connu** (AH-5, §9.4) une fois la racine **et** G lus.
  - Il ne fait que croître dans une époque.
  - Un nœud dont l'`url` n'est pas une URL de nœud (DU-2, §9.2.4) est ignoré ; une partie `#heads` désigne une
    version, jamais un autre document (K5).
  - Plafond (ED-13) : 2 + 255 variantes + 256 nœuds texte, plus au plus 16 nœuds texte admis au-delà (voir
    ci-dessous), soit **529 documents**.
  - La **cible** est la même partout : les 256 premiers nœuds texte par identifiant de nœud croissant. L'admission
    étant collante (elle ne fait que croître), un pair qui a admis un nœud avant qu'un identifiant plus petit n'arrive
    le garde : il tient un débordement borné à **16** nœuds au-delà de la cible, signalé par le bandeau d'ED-13. Un
    nœud hors de la cible qu'un pair n'a jamais admis ne l'est plus (décision de l'intégratrice, 2026-12-03). Son
    fichier est affiché « en attente ».
  - Tout pair synchronisé admet toute la cible **tant que son débordement a de la place**. Un pair dont les 16 places
    sont prises n'admet plus un identifiant plus petit qui entre dans la cible : les cibles admises divergent alors
    entre pairs. Borner ce cas (un rédacteur hostile qui fait tourner les identifiants) revient à PT4, avec le
    durcissement de l'admission de tout document.
  - Aucun nœud ne fait d'un document de la racine, de G ou d'une variante un document de fichier, hormis, pour une
    variante, le nœud dérivé de son document ci-dessus ; l'ancre (ED-5) refuse alors toute modification d'un document
    qui n'est pas sa genèse, si bien que nommer ainsi une vraie variante ne donne à un rédacteur rien de plus que la
    retirer de sa liste.
  - **Chemin.** `materialize(G)` seule donne un chemin à un nœud :
    - la racine est à `main.typ` ;
    - les homonymes se comparent après pliage de casse (`CollisionKey`) ;
    - un homonyme prend le suffixe hexadécimal de son identifiant, puis un compteur.

    Un nœud dont le chemin serait refusé par les règles de Go (`internal/project/names.go`, `checkTree` ; vecteurs
    `names.json`, `collision.json` et `tree.json` d'`internal/project/testdata`) n'est ni matérialisé ni envoyé : un
    bandeau le dit, sans nouvel essai. Un refus que Go rapporte malgré tout (par entrée, avec sa raison) est un fait :
    le nœud n'y est plus jamais envoyé.
  - **Valeur.** Un document de fichier est `{text: chaîne}`. Toute autre valeur, clé `text` absente comprise, est
    refusée : jamais projetée, jamais lue comme un texte vide.
- **Genèse d'un document de fichier (ED-1).** C'est une seule modification Automerge :
  - acteur `aF = BLAKE3("inkwell/file-actor/v1" ‖ ProjectID)[:16]`, `seq = 1`, `startOp = 1`, `time = 0`,
    `deps = []` ;
  - ops : à la racine, dans cet ordre, `text` (un texte, contenu UTF-8 avec fins de ligne LF), `origin` (le chemin
    d'adoption, une chaîne) et, seulement s'il y en a un, `salt` (une chaîne : le sel, FO-1, §4.10.3). Sans `salt`,
    les octets sont ceux d'avant le bloc FM1c-2a1.
  - `documentId = BLAKE3("inkwell/file/v1" ‖ ProjectID ‖ empreinte)[:16]`, où l'empreinte est le hachage de cette
    modification.
  - Nœud : `BLAKE3("inkwell/file-node/v1" ‖ documentId)[:16]` ; dossier :
    `BLAKE3("inkwell/dir-node/v1" ‖ ProjectID ‖ chemin)[:16]` au rang 1, la forme `…/v2` aux rangs suivants (FO-1).
  - Les préfixes `…/v1` sont les identifiants versionnés de cette partie : un changement de forme **DOIT** en changer
    la version.
  - Aucune autre modification **NE DOIT** porter l'acteur `aF`.
- **Publication (ED-2, ED-3 ; FM1a, [ADR 0050]).** Ouvrir un fichier importe sa genèse localement et ne publie rien :
  le document n'est pas admis, il n'est ni annoncé ni servi. Deux déclencheurs publient un fichier : sa première
  modification locale, et sa découverte dans le dossier (FD-1 à FD-4 ci-dessous). Les deux **DOIVENT** suivre une
  seule séquence, dans cet ordre :
  1. le chemin est revendiqué localement (`ClaimText`, interne ; pour la découverte, revendication **libre**, FD-4) ;
  2. le nœud est écrit dans G ;
  3. la modification du document est attestée puis envoyée.
  - Une revendication qui échoue ne publie rien.
  - Un lecteur ne publie jamais (ED-11).
- **Bandeau d'ED-14, quelle que soit la sorte du nœud.** Un nœud (texte ou blob, §4.10.2) dont la projection écraserait
  un fichier qu'Inkwell ne possède pas, ou plus (son fichier jamais adopté, son fichier revendiqué, un fichier modifié
  hors d'Inkwell que la projection ne peut pas fusionner), **NE DOIT PAS** l'écraser : le fichier garde le chemin et un
  **bandeau** (jamais un toast) demande lequel garder. Un blob modifié hors d'Inkwell n'y vient que s'il y a
  divergence : une autre version est arrivée depuis sa base, ou l'appareil ne peut pas écrire ; sinon c'est un
  remplacement, publié sans question (BN-11, bloc FM1b-2d). Les boutons disent ce qu'ils font, aucun n'a le style
  principal :
  - **« Garder le mien »** : entre deux nœuds (homonymes), le bandeau se ferme et rien ne bouge ; pour un **nœud
    unique** (un blob dont son remplacement a perdu, BN-5, ou qu'elle a modifié hors d'Inkwell), ses octets sont
    republiés comme une nouvelle version du nœud (un remplacement, BN-3), écrite après la gagnante, donc gagnante
    partout : rien ne bouge ne garderait ici deux appareils en désaccord sans que personne le voie ;
  - **« Prendre la leur »** ne publie jamais ses octets : son fichier quitte le chemin pour un nom suffixé, sous le
    contrôle d'empreinte (FD-7 dit ce qui en reste partagé ; pour un blob, il est mis de côté, local et exclu), puis
    la projection gagnante est écrite au chemin (§14, point 8).

  Aucun octet n'est perdu dans l'une ou l'autre branche (plan ED1, ED-14).
  **Une réponse est suivie d'effet ou d'une raison** (FM1b-4m1). « Prendre la leur » **DOIT** d'abord écrire les
  dernières frappes dans les fichiers qu'elle déplace, même si l'enregistrement est manuel. Si le déplacement n'a pas
  lieu, le bandeau reste et **DOIT** dire pourquoi, en nommant le fichier en cause ; il est posé de nouveau sur les
  fichiers tels qu'ils sont alors. Un fichier supprimé hors d'Inkwell ne revient pas par cette réponse. Il en va de même
  de « Garder le mien » que Go refuse. Pour un fichier jamais adopté, ce qu'elle a tapé **DOIT** retourner dans son
  fichier (FD-4) **avant** que Go le déplace, et son document partir ; si le texte n'y parvient pas, Go **NE DOIT PAS**
  déplacer le fichier. Il **NE DOIT PAS** non plus le déplacer tant qu'une de ses vues a été lue sur d'autres octets que
  ceux du fichier, changé entre-temps hors d'Inkwell : une frappe pendant le déplacement nommerait ces octets, qui sont
  peut-être ceux sur lesquels l'autre a fondé le sien. La vue **DOIT** alors s'ouvrir de nouveau, et le clic suivant
  suffit. Un fichier qui n'est pas du texte n'est pas déplacé, et la raison est un échec, non un changement. Ce qu'elle
  tape pendant un déplacement refusé est publié comme toute première modification.
- **Fichiers trouvés dans le dossier (bloc FM1a, [ADR 0050] ; plan `docs/plans/2026-12-12-fm1a-discovered-files.md`
  §4, §10).** Un fichier du dossier du projet est partagé dès qu'il est trouvé, sauf exclusion sur cet appareil
  (décision de l'utilisatrice, 2026-12-12). L'exclusion est la couche personnelle de la règle « non synchronisé »
  (architecture §6.9, IG-1 à IG-6 ; design §4.42) : ce n'est ni un contrôle d'accès ni un filtre du protocole (IG-1).
  - **FD-1 Découvrable.** Un chemin `p` est découvrable sur l'appareil `d` si et seulement si toutes ces conditions
    tiennent :
    1. `Project.List` le liste : aucun composant ne commence par un point (`.inkwell/` compris), il ne finit pas par
       `.tmp`, sa profondeur est d'au plus 64 dossiers, et c'est un fichier régulier dans la racine
       (`internal/project/files.go`) ;
    2. Go ne le possède pas (aucun enregistrement de propriété, ni projeté ni revendiqué ; une revendication « en
       attente » relève de la reprise de FD-4), et ce n'est pas un chemin que Go a retiré (FD-4) dont les octets sont
       encore ceux qu'il a consignés ;
    3. ce n'est pas le document principal (`entryPath()`) ;
    4. il n'est pas exclu sur `d` : le prédicat unique `excluded` de Go (FD-6) ne le couvre pas ;
    5. son nom passe les règles de Go (`pathRefusal`, mêmes vecteurs `names.json`, `collision.json`, `tree.json`) ;
    6. si son type au registre des extensions est `storage: "blob"`, il est découvrable lui aussi et se publie comme un
       blob (BN-6, §4.10.2 ; **FM1b-1**) : les conditions 7 et 8 ne s'appliquent pas, BN-6 les remplace (taille au
       plus la borne de fichier, quota du projet). Jusqu'à FM1b-1, un tel fichier n'est pas partagé (raison « blob ») ;
    7. Go le décode comme texte (ADR 0027, règle 6) ;
    8. il compte au plus `MAX_EDITABLE_CHARS` caractères (2 Mi) ;
    9. après pliage de casse (`CollisionKey`), il n'est le chemin nominal (avant tout suffixe d'homonyme) d'aucun nœud
       texte ou blob (BN-4 : bien formé, faute de taille comprise) du G de `d`, qu'il soit admis, au-delà du plafond ou
       refusé (`materialize`), et sa genèse (ED-1, ses octets) n'est celle d'aucun nœud que G a retiré (son
       historique) : un fichier qu'un retrait laisse aux octets de la genèse n'est jamais redécouvert, des octets
       différents en font un nouveau fichier (FD-4, « Retrait »). Pour un blob, la genèse est son contenu (BN-1). La
       genèse jugée est celle du **rang** que FO-2 donne au fichier (§4.10.3), et un fichier à la corbeille compte
       comme FO-2 le dit : ni partagé ni redécouvert.
  - **FD-2 Qui.** Un appareil **NE DOIT** découvrir que s'il peut écrire (`locked()` faux, ED-11) : jamais dans l'un
    des états qui verrouillent tout le projet (`frontend/src/workspace/readOnly.ts`, `LOCKING`) : `rightsUnknown`,
    `removed`, `notNamed`, `suspended`, `reader`, `sealed`. Aucun appareil n'est élu : deux appareils qui
    découvrent les mêmes octets au même chemin construisent la même genèse et le même nœud (ED-1), qui fusionnent.
  - **FD-3 Quand.** Seulement sur un événement, sans aucune minuterie périodique :
    - une passe dès que G a été lu une fois (`FileDocs.ready`) et que les droits sont connus ;
    - une passe par notification `Listed` (FD-12, changement de taille ou de date d'un fichier non possédé compris),
      par levée du verrou d'écriture, par exclusion levée (« Resynchroniser »), quand un nœud quitte G (son chemin
      nominal se libère) et au redémarrage de la webview ;
    - les passes s'exécutent une à la fois, dans la file de FileDocs ; les revendications d'une passe précèdent ses
      nœuds ; ses nœuds texte s'écrivent dans **une** modification de G, ses nœuds blob dans des modifications d'au
      plus 1024 nœuds (BN-6), la première portant aussi les nœuds texte ;
    - un fichier vide apparu depuis la passe de départ est retenu un anti-rebond de plus, celui des événements de la
      surveillance (WR-2 : un éditeur tronque, puis écrit) ; un fichier vide présent à la passe de départ est publié
      aussitôt.
  - **FD-4 Ordre.** La séquence de la publication ci-dessus, avec une revendication libre. Sous le verrou sous lequel
    il consigne la propriété des fichiers qu'il projette (`p.mu`), Go **DOIT** refuser un chemin qu'il possède déjà
    (sinon un fichier projeté lu avant son enregistrement serait publié une seconde fois, sous une autre genèse) et un
    chemin que son prédicat d'exclusion couvre (FD-6) : la vérification de l'exclusion et la revendication sont une
    seule opération atomique. Il refuse de même, pour une première modification comme pour une découverte, un fichier
    absent et un chemin qu'il a retiré (ci-dessous) dont les octets sont encore ceux qu'il a consignés.
    - Une revendication **de découverte** refusée ne publie rien et ne laisse rien dans le dépôt (aucune copie
      orpheline, aucun nouvel essai par fusion) ; la passe suivante, que déclenche le `Listed` de l'écriture qui l'a
      fait échouer (FD-12 : un changement de taille ou de date d'un fichier que Go ne possède pas), repart des octets
      du disque. Une première modification refusée pour un changement du fichier garde la fusion et le nouvel essai
      d'ED1 (ED-3, ED-8).
    - **Retour au fichier.** Tout document non publié qu'une publication abandonnée ou refusée, une exclusion (FD-6)
      ou une mise de côté (FD-7) laisse derrière un fichier suit cette règle : un document qui ne porte que sa genèse
      est retiré du dépôt sans rien écrire ; sinon les octets actuels du disque y sont d'abord fusionnés (ED-8, B1),
      Go écrit le texte fusionné sous le contrôle d'empreinte d'ED-7 contre ces octets et recommence (relire,
      fusionner, écrire) si le fichier a encore changé ; puis le document est retiré du dépôt. Écrire le texte du
      document sans fusion effacerait ce que la personne a enregistré entre-temps dans son éditeur (modèle
      `FileDocs`, configuration `DiscoverFlush`, mutant `FlushOverwrites`).
      **Fichier parti** (FM1b-4n1) : un retour **NE DOIT PAS** recréer un fichier qui n'est plus sur le disque ; la
      personne l'a renommé ou supprimé. Son texte attend dans la boîte d'envoi, qui retient que le fichier est parti ;
      « parti » a un seul sens, pour la vue et pour la boîte d'envoi : les deux regards de GF-4 (design §5.7). Il ne
      rejoint qu'un fichier de ce nom qui porte encore **le texte sur lequel elle a tapé**, ou le document fondé sur ce
      texte : un autre fichier arrivé sous ce nom n'est pas le sien, même si cet appareil l'a partagé, et ses mots
      **NE DOIVENT PAS** y entrer. Tant que ce texte attend, et à chaque démarrage, un bandeau le dit : « Copier le
      texte », « Oublier ce texte », et « Recréer » si rien ne porte ce nom, ni sur le disque ni dans le projet. Il
      finit quand ce texte a rejoint son fichier, par « Recréer », ou quand elle l'oublie, et pas autrement. « Oublier
      ce texte » détruit ses mots : c'est demandé d'abord, et seul le texte montré est effacé ; s'il ne peut pas être
      effacé, il reste dit et elle en est avertie. **Limite** : un autre fichier mis sous ce nom avant que deux regards
      l'aient trouvé absent, le temps où Inkwell est fermé compris, est pris pour une sauvegarde de sa part.
    - **Quitter le document** (FM1b-4k). Le retour prend du temps, et elle tape encore. Une vue **NE DOIT** quitter le
      document d'une première modification que pour un propriétaire qui écrira ce qu'elle tape ensuite, **dans l'appel
      même** où ce document est lu pour la dernière fois. Aucune attente ne sépare donc cette lecture du départ de la
      vue : aucune frappe ne peut tomber entre les deux.
      - **La vue qui le tient.** Ce qui décide est le document que la vue **tient**, jamais le fichier que la page
        montre : après deux clics rapprochés, l'éditeur du fichier quitté reste à l'écran jusqu'à ce que le suivant soit
        en place, et elle y tape encore. Une fin **DOIT** donc atteindre chaque vue qui tient un document de ce fichier,
        montrée ou non. Un document construit pour une vue partie se publie sans prendre la place du fichier montré.
      - **Propriétaire ordinaire : le texte en attente** (OP1). La vue reste ouverte sur le même texte, au même curseur.
        Ses frappes suivantes attendent, couvertes par la copie de sûreté, le document que le fichier aura une fois le
        retour fini. Elles partent alors comme une première modification (ED-3, ED-8).
      - **Repères.** Un repère dans le texte (annulation de la grille, cellule ouverte) porte le numéro du document où
        il a été pris, et **DOIT** être refusé dans tout autre : les genèses d'un projet ont toutes le même auteur, si
        bien que le même repère y désignerait un autre caractère. Une annulation qui en dépend est refusée. Une cellule
        ouverte est retrouvée dans le document quitté, puis repérée de nouveau : elle s'écrit dans sa ligne.
      - **Vue fermée aux frappes.** Là où le fichier ne se modifie plus ici (exclusion, FD-6) ou change de nom
        (« Prendre la leur », FD-7), la vue passe en lecture seule dans ce même appel, et ce qu'elle a tapé va au
        fichier, sous son nouveau nom s'il en a un.
      - **Retour impossible** (Go, disque) : la vue reprend son document, qui porte encore les frappes.
      - **Toutes les fins** passent par cette règle : refus de Go, identifiant pris (FO-10), nœud retiré entre-temps,
        fichier partagé entre-temps par les frappes d'une vue précédente, exclusion, « Prendre la leur ».
    - **Frappes laissées par un plantage.** Au redémarrage, la webview reprend chaque document non publié de son
      fichier qui porte des frappes (aucune revendication n'a atteint Go : `claimedDoc` n'en sait rien), que sa vue
      soit rouverte ou non. Si le fichier est à elle, non possédé et non exclu, sa publication repart comme une
      première modification (ED-3 : la revendication fusionne une modification extérieure et recommence) ; sinon le
      retour au fichier s'applique. La passe ne découvre pas un fichier derrière lequel un tel document attend
      (mutant `NoRecover`). Si le chemin a un nœud, ou si l'identifiant de ce document n'est plus le rang du fichier
      selon G (FO-2), le retour au fichier s'applique aussi. Si le document est entre-temps celui d'un nœud d'un autre
      chemin, les frappes y restent et la page le dit (FO-9, §4.10.3).
    - **Copie de sûreté** (FM1c-2a1). Rien ne distingue une page qui part d'une page seulement masquée, et une page qui
      part ne peut plus rien attendre.
      - **Quand :** elle est masquée ou part, et des frappes attendent encore leur document (OP1). Elles **DOIVENT**
        être copiées dans le même appel.
      - **Quoi :** l'enregistrement d'un retour au fichier : le chemin, le texte lu, le texte tapé, sous un nom tiré au
        hasard à l'ouverture. La page ne cherche aucun rang, ne construit et ne choisit aucun document ; la copie n'est
        jamais la vue ni un document du dépôt, et n'est donc jamais publiée.
      - **Où :** dans le stockage et, jusqu'à la réponse de Go, dans la session de l'onglet, car un rechargement coupe
        les requêtes en route. Le journal des documents (SAV-03b) s'y écrit d'abord ; la copie prend la place qui reste.
      - **Page seulement masquée :** la vue continue comme si de rien n'était. Quand les frappes entrent dans leur
        document, la copie **DOIT** d'abord le nommer, avec ses têtes ; le document est stocké, puis la copie part. Si
        elles retournent au fichier, elle part avec ce retour, même si ce document n'avait pas pu être stocké.
      - **Démarrage suivant :** une copie dont le document nommé est stocké avec ces têtes part sans rien écrire. Toute
        autre retourne au fichier, une fois, avant la première passe, sauf si ce retour doit attendre (ci-dessous).
    - **Un retour n'écrit jamais sous un document partagé.** Le retour d'un fichier partagé vise son **document**,
      jamais un chemin ; le chemin ne sert qu'à un fichier qui n'est pas partagé. Ce qu'un retour écrit, Go le tient en
      effet pour l'œuvre d'Inkwell : la projection d'un document le remplacerait.
      - **À son fichier seul** (FM1b-4m1). Ce qu'elle a tapé dans un fichier jamais partagé ne retourne que dans ce
        fichier, **jamais** dans un document que quelqu'un d'autre partage à son chemin. Un document placé au chemin de
        l'enregistrement est son fichier s'il y a été fondé (ED-1) sur les octets mêmes où elle tapait (ED-15), ou par
        cet appareil, sauf si son fichier est parti (« Fichier parti ») : ce que cet appareil y partage depuis est un
        autre fichier. Sinon ce document est celui d'un autre fichier, le sien ayant d'ordinaire quitté ce chemin (mis
        de côté, renommé ou supprimé hors d'Inkwell) : le retour **DOIT** viser le fichier que Go a mis de côté avec ces
        octets, s'il y en a un, et sinon attendre dans l'enregistrement. Un document que G place à ce chemin, pas encore
        chargé ici, fait attendre de même. Ce jugement a un seul lieu, pour tout enregistrement (retour, copie de
        sûreté, copie marquée), au démarrage comme page ouverte ; il se lit dans ce qui est déjà stocké, et vaut donc
        pour un enregistrement d'avant ce bloc.
      - **Attente.** Si cet appareil ne peut pas écrire dans ce document à ce moment (ED-11 : droits pas encore connus
        au démarrage, lecteur, suspendu, retiré, liste scellée), le retour **DOIT** attendre dans son enregistrement,
        sans rien écrire au fichier, jusqu'à la première passe où l'appareil le peut. L'enregistrement **DOIT** alors
        nommer ce document : le retour va à lui, même si son fichier a été renommé entre-temps, jamais à un autre
        fichier qui a pris son chemin, et il ne retient pas celui-ci (FO-4). Le droit est jugé au moment d'écrire. Une
        copie de sûreté qui nomme déjà un document de G vise ce document de même. Tant que ses droits **connus**
        l'empêchent d'écrire dans ce document et que G le place, la page **DOIT** le lui dire : un bandeau par fichier,
        sous son nom du moment, sans bouton, « Ce que vous avez tapé dans notes.md est gardé sur cet appareil : le texte
        rejoindra le fichier dès que vous pourrez de nouveau modifier ce projet. », jusqu'à ce que le texte y soit
        (FM1b-4k).
      - **Fichier pas encore partagé** (FM1b-4m1). Si ses droits partent avant la publication d'une première
        modification, ou pendant son retour, ce qu'elle a tapé reste dans son document, que sa vue soit encore montrée
        ou non. Le même bandeau **DOIT** le lui dire, sous la même condition (droits connus), une fois par fichier. Dès
        qu'elle peut de nouveau écrire, la publication **DOIT** être demandée, sans attendre une frappe ni un démarrage.
      - **Fichier retiré du projet pendant l'attente.** Le retour vise toujours ce document. Si la page le tient encore,
        les frappes y vont, et une restauration les montre. Sinon l'enregistrement reste, rien n'est écrit ailleurs, et
        le retour reprend si G place de nouveau ce document. Le bandeau d'attente s'en va avec le nœud, car sa promesse
        serait fausse, et la page ne dit rien de plus avant le bloc FM1c-6a, qui montre ce texte avec le fichier retiré.
      - **Revendication de texte en attente à ce chemin :** elle est réglée d'abord. Un nœud de ce fichier est ici : le
        retour attend son document, et le nomme. Sinon elle finit « pris », même là où FO-10 l'attesterait (nœud de cet
        appareil, ailleurs) ou la dirait retirée : le fichier est à elle, avec ses frappes. Tant qu'elle est en attente,
        le chemin est à elle : aucun autre nœud ne s'y projette.
    - **Une fois, pas deux.** Le texte fusionné est consigné avant que Go l'écrive : un enregistrement dont le fichier
      porte déjà le texte part sans rien écrire, et ceux-là partent avant tout autre retour. Un retour qui va dans un
      document partagé le nomme d'abord dans son enregistrement, avec ses têtes, comme une copie de sûreté. Une copie
      que le journal de l'onglet a remise dans le dépôt est jugée à ce démarrage, comme les autres. Si la construction
      d'un document échoue, les frappes retournent au fichier ; sans frappe, elle est retentée à la première.
    - **G stocké d'abord.** La revendication n'est dite « attestée », et la marque d'une copie que G nomme n'est
      retirée, qu'une fois G stocké. Sinon un plantage laisse un fichier que Go possède et dont le nœud n'est nulle part
      (un autre nœud à ce chemin l'écraserait), ou un document que rien ne désigne, avec les frappes qu'il contient.
    - Go **DOIT** garder **toute** revendication de la séquence (première modification ou découverte) « en attente »
      dans l'enregistrement de propriété du chemin, écrit avec elle, jusqu'à ce que la webview lui dise l'attestation
      de l'étape 3 faite (opération `SettleClaim` du Stream `store`) ; il la marque alors réglée. Aujourd'hui Go ne
      garde rien de l'attestation par chemin (`Attest` du pont porte un document et ses têtes, pas un chemin).
    - **Identité revendiquée, durable.** L'enregistrement porte un champ à part, `claimedDoc` : le `documentId` de la
      genèse revendiquée (qui donne `fileNodeId`). Seul le règlement de la revendication l'efface. Ce n'est pas le
      point de synchronisation : `Project.record` (`internal/project/project.go:609-617`) réécrit celui-ci à chaque
      `WriteProjectionAt` et `AcknowledgeAt` et l'efface à `Acknowledge`, si bien que la première projection d'un
      document revendiqué, ou une modification extérieure fusionnée, effacerait l'identité avant `SettleClaim`.
      Vecteurs de l'enregistrement et cas de fuzz (plan FM1a §6, §7).
    - **Écriture anticipée.** Avant que la webview écrive le nœud dans G (étape 2), Go marque la revendication « nœud
      écrit ». L'étape 2 n'écrit jamais un nœud que G montre retiré : la revendication se règle alors sans nœud.
    - **Seule une publication interrompue est reprise** : une revendication encore en attente est reprise par la
      passe suivante, **par `claimedDoc`**, jamais par le chemin, et **sans lire l'historique de G** (ses sauvegardes
      sont différées : un plantage peut perdre un nœud écrit, puis retiré par un pair). Si son nœud est dans G, la
      passe atteste seulement, à moins que ce nœud soit celui d'un autre fichier (FO-10, §4.10.3) ; si la revendication
      n'est pas marquée, le nœud n'a jamais été écrit : la passe l'écrit, puis atteste ; si elle est marquée et que le
      nœud est absent, la passe ne le réécrit **jamais** : la revendication se règle sans nœud. (Reprendre « si aucun
      nœud de G ne nomme le chemin » réécrirait un nœud effacé pendant l'interruption : modèle `FileDocs`, mutant
      `ResumeByPresence`.) Le document que nomme `claimedDoc` se retrouve en recalculant les rangs du fichier, et une
      reprise à court de temps laisse la revendication en attente (FO-7, §4.10.3).
    - **Règlement sans nœud.** Si cet appareil a écrit le nœud (la webview l'a écrit, puis le voit retiré de G), Go
      libère le chemin comme un retrait (ci-dessous). Sinon (l'écriture refusée parce que G montre le nœud retiré, un
      plantage après la marque, ou un retrait que G a oublié), Go **retire** le chemin : il cesse de le posséder et
      garde dans l'enregistrement l'empreinte qu'il a consignée ; le document abandonné suit le retour au fichier ;
      rien n'est supprimé. Un fichier dont cet appareil n'a jamais écrit le nœud n'est donc jamais supprimé, que le
      retrait arrive avant la passe ou pendant sa revendication (mutant `ReleaseUnwritten`). Tant que les octets du fichier sont ceux-là, ni la découverte (FD-1, condition 2)
      ni une première modification ne le publient, et le bandeau de FD-8 le liste ; des octets différents en font un
      nouveau fichier (mutant `ClaimIgnoresRetired`).
    - **Retrait** (FM1c ; ce que le modèle en suppose). À la réception d'un retrait, Go libère le chemin du nœud, sauf
      une revendication en cours (sa publication ou sa reprise la règle) : un fichier inchangé depuis la dernière
      écriture de Go est supprimé ; un fichier que la personne a modifié depuis reste sur le disque, non possédé, et la
      passe le publie comme un nouveau fichier (nouvelle genèse). Un fichier aux octets de la genèse d'un nœud retiré
      n'est jamais redécouvert (FD-1, condition 9 ; mutants `RediscoverRemoved`, `WriteIgnoresRemoval`).
  - **FD-5 Un seul état par document.** Une vue ouverte et non publiée d'un fichier que la découverte publie devient
    le document lié (chemin K9 du plan ED1) ; les frappes faites avant sont gardées (K9b). Une vue sans frappe d'un
    fichier changé depuis son ouverture est relue : sa genèse est celle des octets du disque. Un document non publié
    qui porte des frappes (un plantage l'a laissé) est d'abord repris (FD-4, « Frappes laissées par un plantage »).
  - **FD-6 Exclusion, par appareil** (IG-2, couche personnelle ; IG-5).
    - « Ne pas synchroniser » est enregistré par Go sur cet appareil seulement, en lignes gitignore ancrées et
      échappées, pour un chemin ou un préfixe de dossier, plus les motifs de nom d'IG-4 ; Go ne lit que ces formes (la syntaxe gitignore complète, par `plumbing/format/gitignore` de go-git, et son jeu de conformité d'IG-3 viennent avec AD-90). Une
      règle **NE DOIT** jamais être envoyée ; aucun pair n'apprend qu'elle existe.
    - **Correspondance.** Un chemin est comparé à une règle après normalisation : séparateurs ramenés à `/`, puis
      pliage de casse (`CollisionKey`, celui de la condition 9 de FD-1), des deux côtés. Une comparaison à la casse
      près ne suffit pas : sans ce pliage, `private/secret.txt` échapperait à une règle posée sur `Private/secret.txt` sur APFS ou
      NTFS.
    - Exclusions intégrées : les défauts d'IG-4 (`.DS_Store`, `Thumbs.db`, `desktop.ini`, `*~`, `*.swp`, `.git/`,
      `.jj/`, et les dossiers de sortie déclarés). Les fichiers dont un composant commence par un point ne sont ni
      listés ni partagés (FD-1, condition 1), comme aujourd'hui. Un dossier de sortie déclaré est le dossier de sortie
      des réglages de compilation du projet (un réglage partagé). Aujourd'hui aucun n'est déclaré : la compilation
      écrit dans un dossier temporaire hors du projet (`internal/typst/engine.go:550`) et l'export demande où
      enregistrer (`internal/app/preview.go:867-870`) ; la liste reste vide tant qu'un tel réglage n'existe pas.
    - **Un seul prédicat.** Go réunit le registre d'exclusion et les exclusions intégrées dans un prédicat unique,
      `excluded(chemin)`, qu'appellent `Project.List` (la marque), la revendication libre et `ApplyTree`, ces deux
      derniers sous `p.mu`. Vecteurs : `optout.json` (règles, séparateurs, casse, préfixes, exclusions intégrées).
    - **Projection.** Sous `p.mu`, `ApplyTree` ne matérialise jamais un nœud à un chemin, ou à sa `CollisionKey`, que
      le prédicat couvre (le fichier exclu peut être absent un instant : un éditeur qui enregistre par suppression puis
      renommage, un déplacement) : le nœud prend son nom suffixé (ADR 0023). « Couvert » veut dire visé par la règle,
      au sens gitignore ; un fichier déjà possédé ou partagé avant la règle continue de se synchroniser (préfixe de
      dossier, ci-dessous). Mutant `TreeIgnoresOptOut`.
    - **Aucun nom libre.** Si le nom suffixé est couvert lui aussi (une règle de dossier couvre le nom et chacun de
      ses suffixes), le nœud n'est pas écrit sur le disque de cet appareil : il reste dans G, sans fichier ici, et le
      bandeau de FD-8 le liste sous « dans un dossier non synchronisé », avec « Resynchroniser » (modèle : règle qui
      couvre `P` et `P2`, configuration `DiscoverFolder`, mutant `FolderSuffixed`, témoin `WitnessHidden`).
    - **Marque :** un fichier exclu, par une règle personnelle ou par une exclusion intégrée listée, porte la marque
      `cloud-off` de Fichiers (design §4.42).
    - **Fichier pas encore publié :** il n'est jamais découvert, jamais écrasé (IG-5), et **jamais adopté en place,
      même aux mêmes octets** : le nœud d'un pair à son chemin est projeté sous son nom suffixé, avec le bandeau
      d'ED-14. La confidentialité l'emporte : c'est la seule exception à la règle d'ED-14 qui adopte en place un
      fichier aux octets de la genèse du nœud (`NoDuplicateCopy`), et le modèle `FileDocs` la porte. Le bandeau propose
      « Resynchroniser ».
    - **Aucun document derrière un fichier exclu :** un fichier exclu **NE DOIT** être lié à aucun document Automerge
      (ni importé, ni ouvert comme document) ; sa vue lit le disque, en lecture seule. La confidentialité est ainsi
      structurelle, pas affaire de vue : le document de sa genèse est, aux mêmes octets, celui du nœud d'un pair
      (ED-1), et toute frappe qui s'y ferait partirait avec lui.
    - **Une vue montre ce que son fichier est** (FM1b-4m1) : elle n'est modifiable que si aucune règle lue ne l'exclut.
      Quand une lecture du listage montre exclu un fichier non partagé déjà ouvert (il vient d'apparaître, et elle l'a
      ouvert avant la passe), ce qu'elle y a tapé retourne dans son fichier (FD-4) et sa vue **DOIT** s'ouvrir de
      nouveau, en lecture seule, sans attendre une frappe.
    - **L'exclusion attend, puis vide le dépôt.** « Ne pas synchroniser » passe par la file de FileDocs : il attend la
      fin d'une publication de ce fichier en cours (revendication demandée, pas encore réglée ni refusée), sans
      l'interrompre. Si elle a publié, l'exclusion est refusée (IG-5, ci-dessous), comme le veut « partagé par
      défaut ». Sinon, dans la même opération et **avant** la règle, tout document non publié de ce fichier (frappes
      comprises, y compris celles qu'un plantage a laissées) suit le retour au fichier (FD-4) et quitte le dépôt, et
      une vue ouverte sur lui se ferme et relit le disque. Sans ce retrait, un nœud
      d'un pair aux mêmes octets ferait admettre le document et partir ses frappes (mutant `OptOutKeepsDoc`). Une vue
      encore ouverte sur un document déjà publié le quitte et relit le disque (mutant `NoUnbind`).
    - **Fichier déjà publié :** l'exclusion est refusée, avec le texte d'IG-5 : « Ce fichier est déjà partagé ; ses
      nouvelles modifications continueront de se synchroniser ». La corbeille est le seul retrait.
    - **Fichier utilisé par la compilation :** l'exclusion est refusée, avec le texte d'IG-4 (« `logo.png` est utilisé
      par le document principal ; il doit rester synchronisé »).
    - **Préfixe de dossier :** il couvre les fichiers pas encore publiés du dossier et ceux créés ensuite. Les fichiers
      déjà publiés qu'il contient continuent de se synchroniser ; le texte d'IG-5 le dit, avec leur nombre. L'aperçu
      « N fichiers concernés » (design §4.42) est montré avant que la règle soit posée.
    - **Levée.** « Resynchroniser » sur un fichier ou un dossier retire toutes les règles de cet appareil qui le
      couvrent, la sienne et celles des dossiers au-dessus. Une règle qui ne le couvre pas reste, y compris sous un
      dossier levé. Puis une passe est lancée (FD-3) ; les règles ordinaires s'appliquent ensuite :
      - un nœud de G a ce chemin pour chemin nominal (`CollisionKey`) et sa genèse est celle des octets du fichier :
        le fichier est adopté en place (ED-15, un seul document). Dans l'opération de revendication, Go délie le
        chemin suffixé où ce nœud était projeté, supprime la copie suffixée sous le contrôle d'empreinte d'ED-7 (une
        modification extérieure de la copie est fusionnée d'abord), et revendique le chemin nominal ;
      - même chemin nominal, genèse différente : c'est un homonyme d'ED-14 ;
      - aucun nœud ne le nomme : la passe le découvre (FD-1) et le publie comme un nouveau fichier (IG-5), ce que le
        toast dit.
    - Un chemin exclu sur `d` **NE DOIT** jamais être revendiqué ni publié par `d`.
  - **FD-7 Mis de côté vaut exclu.** `SetAside` (ED-14, « Prendre la leur » sur son fichier **jamais adopté**, donc
    non possédé) exclut le nom de mise de côté dans la même opération de Go : rien du fichier mis de côté n'est
    partagé ; ses documents non publiés suivent d'abord le retour au fichier (FD-4). Un fichier déjà publié que
    l'échange déplace (« Prendre la leur » sur son fichier revendiqué) garde son document et reste partagé ; Go refuse
    cet échange tant que la revendication du fichier est en cours (après un plantage, la reprise la règle d'abord ;
    sinon son règlement retirerait le fichier mis de côté, ni possédé ni exclu : mutant `SwapInFlight`). La règle suit le fichier (IG-5 : « un renommage
    applique la règle au nouveau chemin ») : une règle qui couvrait le chemin d'origine passe au nom de mise de côté
    et ne couvre plus le chemin d'origine, où le nœud gagnant est projeté.
  - **FD-8 Bornes, dites.** L'ordre de `Project.List` (dossiers d'abord, ordre naturel) choisit ce que **cet
    appareil** publie, jusqu'aux bornes d'ED-13 : 256 nœuds texte, ou 8 Mi caractères chargés. Aucune part n'est
    réservée aux publications par première modification. L'admission entre appareils reste celle d'ED-4, par
    identifiant de nœud. Un fichier n'est pas partagé s'il est au-delà d'une borne, trop gros, pas du texte (ou d'un
    type blob, jusqu'à FM1b-1 ; ensuite BN-6), sous un nom que Go refuse, ou exclu ; un nœud n'a aucun fichier ici quand une règle de dossier couvre
    tous ses noms (FD-6, « Aucun nom libre »). Un bandeau d'information unique de l'hôte des bandeaux (K6) le dit,
    selon ce que voit cet appareil : « N fichiers du dossier ne sont pas partagés », avec chaque fichier et sa raison.
    Seul un fichier exclu porte une marque de ligne (`cloud-off`, FD-6) ; un fichier écarté pour une borne, sa
    taille, son type ou son nom n'en porte aucune (cette place est à UX1-4).
    - Une passe revendique sous la borne ; si G croît entre-temps (les nœuds d'autres appareils) et que son nœud
      tombe au-delà d'ED-13, la revendication se règle normalement, le nœud refusé suit le comportement existant
      d'ED-13 (fichier en lecture seule, bandeau d'ED-13), et le bandeau de FD-8 liste ce fichier sous « au-delà d'une
      borne ».
  - **FD-9 Jamais sur un nœud.** Par la condition 9 de FD-1, la découverte ne publie jamais un chemin qu'un nœud de son
    G tient déjà ; le fichier différent de la personne garde le chemin, sous ED-14 pour un fichier jamais adopté. Avec
    un G en retard, deux appareils peuvent encore publier en même temps des octets différents au même chemin : ED-14
    le résout sans perte.
  - **FD-10 Arrivée.** Le nouveau dossier d'un appareil qui rejoint (`internal/app/join.go`) ne contient que des
    fichiers projetés, possédés : il n'en découvre aucun et reçoit chaque fichier publié par ED-4 à ED-7.
  - **FD-11 Confidentialité.** Voir « Sécurité » ci-dessous.
  - **FD-12 Surveillance.** Go signale les changements de la liste, jamais un contenu :
    - il s'abonne à chaque dossier listé, au plus `MaxWatchedDirs`, et à un nouveau dossier dès son événement
      `Create`. `MaxWatchedDirs` est une borne de ressource locale, pas du protocole : elle vit dans
      `internal/project`, sans ligne au §16, et sa valeur est mesurée à l'étape de la porte (plan FM1a §8) ;
    - il envoie une notification `Listed`, après le même anti-rebond que les modifications extérieures (200 ms), quand
      un nom listé apparaît, disparaît ou est renommé, quand la taille ou la date d'un fichier listé qu'il ne possède
      pas change (métadonnées seulement : WR-4 tient ; sans elle, un fichier enregistré sur place après que la passe
      l'a lu resterait non partagé, mutant `NoMetaListed`), et quand il cesse de posséder un fichier qu'il laisse sur
      le disque (FD-4, « Retrait ») ;
    - un débordement (`ErrEventOverflow` de fsnotify) ou un dossier au-delà de `MaxWatchedDirs` provoque une passe
      complète et une ligne de journal, **jamais** l'arrêt de la surveillance ;
    - seuls les fichiers possédés sont lus (WR-1 à WR-4 inchangées).
  - **Interopérabilité.** Aucun message ne change : un nœud écrit par la découverte est un nœud ordinaire (ED-4). Un
    appareil sans FM1a admet et projette les fichiers que les autres découvrent ; ses propres fichiers ne sont publiés
    qu'à leur première modification. `Listed` et l'exclusion sont internes à l'appareil (Stream `store`).
- **Autorité.** Le nœud porte l'autorité, pas la genèse : un document de fichier compte parce qu'un nœud de G le
  nomme, écrit par un écrivain couvert (T10). La genèse n'en porte aucune, comme un blob.
- **Interopérabilité.** Rien ne se négocie, et aucun message ne change de forme (§9). Un appareil qui ne connaît pas
  cette partie n'admet ni G ni les documents de fichier : il en jette les messages (`#not-admitted`) et continue sur
  la racine.
- **Sécurité** (écrivains pleinement byzantins). C'est le même niveau que pour la racine et les variantes
  aujourd'hui.
  - Un écrivain peut créer au plus 256 nœuds texte.
  - Il peut nommer n'importe quel document ; chaque modification de ce document doit encore être couverte.
  - Jusqu'à la garde structurelle (ADR 0030 §4, PT4), il peut effacer des nœuds de G, comme il peut effacer le texte
    de la racine ; l'historique les rend.
  - La genèse ne peut pas être contrefaite (ED-5, §9.4).
  - Confidentialité (FD-11, [ADR 0050]) : un fichier caché, exclu (« Ne pas synchroniser ») ou mis de côté ne quitte
    jamais l'appareil **tant qu'il garde son chemin** ; ouvrir n'ajoute rien. Les règles sont des règles de chemin
    (comparées par `CollisionKey`, FD-6) : renommer un fichier exclu hors de l'application, ou démasquer un fichier
    caché, le rend découvrable aussitôt ; le toast et l'aperçu de l'exclusion le disent (« Un renommage hors de
    l'application laisse la règle à l'ancien nom »). Tout autre fichier texte du dossier, découvrable (FD-1), est partagé
    avec chaque pair sans geste de la personne : inviter quelqu'un au projet couvre tout le dossier.
  - La découverte ne lit que le disque local : un pair ne peut pas la déclencher, et elle ne donne à un écrivain
    hostile rien qu'une première modification ne donne déjà. Un écrivain qui remplit G jusqu'à 256 nœuds arrête la
    découverte comme la première modification (ED-13) ; le bandeau de FD-8 le dit.
- **Preuves :**
  - vecteurs `protocol/vectors/filegenesis.json` (FILE-GENESIS-1..3, G-GENESIS-1) ;
  - modèle [tla/FileDocs.tla](tla/FileDocs.tla), section « FileDocs » de [tla/README.md](tla/README.md) :
    10 configurations, 19 mutants, 13 témoins, borné en deçà des plafonds d'ED-13 ;
  - Alloy [alloy/Tree.als](alloy/Tree.als) (`OneNodePerFile`, `DistinctFilesDistinctPaths`) ;
  - porte `gates/ED1.toml` ;
  - FM1a : extension de [tla/FileDocs.tla](tla/FileDocs.tla), section « FileDocs, block FM1a » de
    [tla/README.md](tla/README.md) (`Discover`, `ClaimFree`, `Mark`, `Resume`, `Recover`, `OptOut`, `Remove` ; invariants
    `OptOutNotShared`, `PrivateStays`, `AsideOptedOut`, `DiscoveredWasHers`, `NoAutoHomonym`, `RemovalStays`,
    `OptOutWaits`, et `Converges`) : 11 configurations, 28 mutants, 13 témoins ; tests nommés FM1a-T1 à T12 et
    FM1a-P1, porte `gates/FM1a.toml` (plan FM1a §5 à §7) ;
  - FM1b-4n1 (FD-4 « Fichier parti ») : tests Vitest FM1b4n1-*, FM1b4n1-E2E-1 et E2E-2, test Go
    `TestFM1B4N1HeadSaysGoneOnlyOfAMissingFile` ; porte `gates/FM1b-4n1.toml`.
- **À l'étape 8**, l'exception G12 de la genèse de fichier (ADR 0047 §4) s'ajoute à celles de G et de `past(L_d)`.

#### 4.10.2 Nœud blob de G et arrivée des fichiers binaires (bloc FM1b, [ADR 0023])

Un fichier binaire du projet (image, PDF : `storage: "blob"` au registre des extensions ; un CSV est du texte,
`storage: "text"`) n'a pas de document : G le nomme par un **nœud blob** qui porte son empreinte et sa taille, et ses
octets voyagent par `/inkwell/bulk/2.0.0` (§8.1). Plan :
[2026-12-14-fm1b-blobs-on-join.md](../plans/2026-12-14-fm1b-blobs-on-join.md) (décisions §2). Ce paragraphe amende ADR
0023 sur un point : ses clés séparées `hash?` et `size?` deviennent la seule clé `content` (BN-1). **FM1b-1** implémente
BN-1 à BN-4 et BN-6 (publication) ; **FM1b-2** implémente BN-5 et BN-7 à BN-10 (arrivée), **FM1b-2d** BN-11, **FM1b-5**
BN-12 à BN-14 (versions, retour, avis) ; **FM1c-1** montre ces états à l'écran (attendu, en attente d'un détenteur,
faute de taille, trop gros, confirmation) selon les règles AR-1 à AR-10 de la [spec de design
§4.16.1](../design/spec.md). Rien ne change sur le fil. Le reste (fil, magasin, vérification par tranche, reprise)
existe déjà (`internal/blob`, §8.1).

- **BN-1 Forme.** Un nœud blob est `{type: "blob", name, parent, content}`, plus les clés facultatives d'ADR 0023
  (`trashed`, `by`, `at`), inchangées. `content` est un **scalaire chaîne** Automerge (comme `type`, `name` et
  `url`, écrits en `ImmutableString`), de grammaire (ABNF, [RFC 5234]) :

  ```
  content = "blake3:" empreinte ":" taille
  empreinte = 64HEXMIN                       ; BLAKE3-256 du fichier entier (§3.4), hexadécimal minuscule
  taille  = "0" / (%x31-39 0*15CHIFFRE)        ; longueur en octets, décimal ASCII, sans zéro de tête
  HEXMIN  = %x30-39 / %x61-66
  CHIFFRE = %x30-39
  ```

  avec `taille ≤ 2^53 − 1` (le plafond des entiers du profil, §16.2 : un lecteur TypeScript la lit exactement).
  L'empreinte est la racine Bao du fichier (groupes de 16 Kio, §8.1), donc ce que `want` et `slice` nomment.
  **Une seule clé** porte empreinte et taille : Automerge résout deux écritures concurrentes clé par clé (la valeur
  au plus grand opId gagne, les autres restent dans les conflits), si bien que deux clés pourraient apparier
  l'empreinte de A et la taille de B, une fausse faute de taille permanente (BN-9) que personne n'a commise.
- **BN-2 Identifiant.** Le nœud blob d'un fichier trouvé ou ajouté au chemin `chemin` a pour identifiant
  `BLAKE3("inkwell/blob-node/v1" ‖ ProjectID ‖ empreinte (32 octets) ‖ taille (u64 gros-boutiste) ‖ chemin
  (UTF-8, octets tels quels, sans normalisation))[:16]`, en hexadécimal comme tout nœud (vecteurs `blob_node_id`).
  Deux appareils qui découvrent les mêmes octets au même chemin écrivent donc le même nœud, qui fusionne (FD-2) ; des
  octets différents au même chemin font deux nœuds, homonymes d'ED-14. Un remplacement garde le nœud et son
  identifiant (PRJ-13, BN-3). Le préfixe `…/v1` est l'identifiant versionné de cette forme (comme ceux d'ED-1).
  L'identifiant sert la **convergence** de créations concurrentes, pas l'authenticité : un lecteur **NE DOIT PAS** le
  recalculer ni refuser un nœud dont l'identifiant ne correspond pas à son `content` ou à son chemin, car un
  remplacement ou un déplacement les change sans changer l'identifiant, et un nœud créé autrement (ADR 0023 : 128 bits
  aléatoires) est valide. L'autorité vient de l'écrivain qui l'a écrit (T10), comme pour tout nœud. Cette forme est
  celle du rang 1 ; quand son identifiant est celui d'un nœud qui est maintenant ailleurs, le fichier prend un rang
  suivant et la forme `…/v2` (FO-1, FO-2, §4.10.3).
- **BN-3 Qui écrit, et comment.** Seul un appareil qui peut écrire (`locked()` faux, ED-11 ; T10) écrit un nœud
  blob ; un lecteur ne publie jamais. Deux écritures seulement :
  - **création** : **une** modification de G pose ensemble `type`, `name`, `parent` et `content` du nouveau nœud
    (jamais un nœud blob sans `content`, même un instant) ;
  - **remplacement** (« une image remplacée garde son nœud », ADR 0023) : une modification qui récrit `content`, et
    rien d'autre ; `type` n'est jamais récrit.

  La séquence de publication (**FM1b-1**, **FM1c-2a1**) suit FD-4, dans cet ordre : (1) deux requêtes du Stream
  `store` : `StoreBlob` range le fichier dans le magasin et le rend servable aussitôt (référencé pendant 1 h,
  `recentFor`), puis `ClaimBlob` le revendique sous l'identifiant que la webview a choisi (FO-6, §4.10.3) ; un
  remplacement garde une seule requête, `PutBlob` avec l'identifiant de son nœud ; (2) le nœud est écrit dans G ;
  (3) la webview envoie à Go les empreintes que G référence (`SetReferenced`, dérivé de G : nœuds blob, corbeille,
  paquets). Une requête qui échoue (trop gros, quota, fichier changé pendant la lecture) ne publie rien.
  La revendication de l'étape (1) est la **revendication libre** de FD-4, pour un fichier ajouté par la personne comme
  pour un fichier trouvé (BN-6). Elle reste en attente jusqu'à ce que la webview la règle (`SettleClaim`, après
  `SetReferenced`).

  Go garde comme identité de la revendication d'un blob l'identifiant de son nœud, avec son `content` :
  `<identifiant>|<content>` dans le champ `claimedDoc` de l'enregistrement (au plus 121 octets) ; la reprise cherche
  cet identifiant dans G, jamais le chemin, qu'un déplacement change, ni un identifiant recalculé du `content`, qu'un
  remplacement change ; le `content` ne sert qu'à vérifier les octets. Un `claimedDoc` qui contient `|` et n'est pas de
  la forme `<32 chiffres hexadécimaux minuscules>|<content de BN-1>` n'est jamais écrit par Go : un enregistrement qui
  en porte un est refusé. Un nœud de cet identifiant présent dans G règle la revendication quel que soit son `content` :
  attestée si c'est un nœud blob bien formé, au chemin du fichier ou créé par cet appareil, sinon « prise » (FO-10,
  §4.10.3 ; une revendication de remplacement est toujours attestée). Un pair qui l'a remplacé l'a publié, et le
  fichier de la personne, revendiqué, n'est jamais écrasé (BN-5, BN-10).
- **BN-4 Décodage strict.** Tout lecteur de G décode le `content` d'un nœud de type `blob` par cette seule
  grammaire, octet pour octet. Est **mal formé** : une valeur absente, `null`, un nombre, des octets, un texte
  Automerge (objet `Text`) au lieu d'un scalaire ; un autre préfixe (`BLAKE3:`, `sha256:`) ; des chiffres
  hexadécimaux majuscules ; une empreinte de longueur autre que 64 ; une taille absente, vide, signée, à zéro de
  tête, avec espace, point, exposant ou chiffre non ASCII, de plus de 16 chiffres ou au-delà de `2^53 − 1` ; un
  troisième `:`. Un nœud blob mal formé est **ignoré**, comme un nœud texte à l'`url` invalide (ED-4) : il n'a aucun
  chemin, rien n'est demandé, une ligne de journal le dit. Une clé que ce paragraphe ne nomme pas est ignorée
  (§1.4.2) ; les clés `hash` et `size` d'ADR 0023 ne remplacent pas `content`. Vecteurs : `blobnode.json` (voir
  « Preuves »).
  - **Taille trop grande pour cet appareil.** Un `content` bien formé dont la taille dépasse la borne de fichier
    (100 Mio, impl. : `blob.DefaultMaxFile`) est un nœud valide que cet appareil ne demande jamais : son chemin est
    réservé, le fichier est listé « trop gros » (`BlobStatus.Refused`).
  - Une taille fausse mais bien formée est décodée : c'est une faute du nœud (BN-9), jamais un refus de décodage.
- **BN-5 Deux remplacements concurrents (ED-14).** Deux appareils qui remplacent le même fichier en même temps
  écrivent tous deux `content` du même nœud : la valeur gagnante est la même partout (BN-1). Sur l'appareil dont le
  remplacement perd, le fichier au chemin porte ses propres octets, revendiqués par `PutBlob` : BN-10 ne l'écrase
  jamais, et c'est le bandeau d'ED-14 pour un nœud unique (§4.10.1) : « Garder le mien » republie ses octets (ils
  sont dans son magasin), « Prendre la leur » met de côté son fichier revendiqué (contrôle par l'empreinte SHA-256 des
  octets que Go a montrés tenus, `BlobState`, sans décodage ; la propriété du chemin passe au nœud), puis la copie
  gagnante est écrite (BN-10).

  La valeur perdante reste dans les conflits et l'historique de G ; son blob, plus référencé, suit le ménage de
  30 jours (ADR 0023). Modèle : `BlobArrival`, actions `KeepMine`, `TakeTheirs`, propriété `NeverOverOutsideEdit`.
- **BN-6 Publication d'un blob trouvé (FD-1, condition 6 ; FM1b-1).** Un fichier découvrable (FD-1, conditions 1 à
  5 et 9) dont le type est `storage: "blob"` est publié par la séquence de BN-3, dans la passe de FD-3, avec ses
  règles (une passe à la fois, revendication libre de FD-4 ; l'exclusion de FD-6 couvre les blobs : un fichier exclu
  n'atteint jamais `PutBlob`). Le type du nœud dans G fait autorité : le registre local des extensions ne décide
  qu'à la publication (plan FM1b §2, décision 4), si bien que des registres différents d'un appareil à l'autre ne
  changent pas ce qu'un fichier publié est. Il n'est pas partagé, et le bandeau de FD-8 le dit, s'il dépasse la
  borne de fichier (« trop gros ») ou si le quota du projet refuse le `PutBlob` (« au-delà du quota du projet »).
  ED-13 ne compte que les nœuds texte ; une passe écrit ses nœuds blob dans des modifications de G d'au plus
  **1024 nœuds** chacune, et d'au plus 16 384 opérations, dossiers compris (un nœud en coûte 6, chaque dossier créé 4 :
  des chemins profonds dépasseraient sinon les 65 536 de la garde, §16.2). `discover.ts` cesse alors de
  rendre la raison « blob ».
- **BN-7 Détenteurs (FM1b-2).** Pour la version courante d'un nœud (son `content`), l'appareil demande les tranches :
  1. d'abord aux **auteurs** du `content` des nœuds de cette empreinte (un tirage par empreinte) : pour chacun,
     l'appareil de l'acteur de l'opération gagnante, que la revendication d'acteur de l'historique rattache à son
     appareil (`authorActor`, `DeviceClaim`), s'il est connecté, membre actif non suspendu, et pas écarté pour fautes
     (§8.1) ; un auteur inconnu saute cette étape ;
  2. ensuite aux autres pairs connectés qui y ont droit, chacun une fois par tour (moins de fautes, puis moins de
     demandes sans réponse, puis PeerID ; au plus 64 par tour) ; un pair qui répond `missing` ne l'est plus pour ce
     tirage. Échecs, fautes et pair muet suivent §8.1.

  Aucune annonce de détention (HAVE) n'est envoyée. Modèle : `AuthorFirst`.
- **BN-8 Arrivée : machine à états, par nœud et par version de `content` (FM1b-2).**

  | État | Sortie | Vers |
  |---|---|---|
  | **vu** (nœud blob bien formé lu dans G) | blob déjà dans le magasin | contrôle de taille (BN-9), puis **vérifié** ou **faute de taille** |
  | | taille au-delà de la borne de fichier | **trop gros** (définitif pour cette version) |
  | | sinon | **voulu** |
  | **voulu** | un détenteur peut être demandé (BN-7) ; au plus 4 transferts à la fois, les plus petits d'abord, les textes avant (ADR 0023) | **en cours** |
  | | quota du projet dépassé | **confirmation** (PRJ-11), puis **voulu** |
  | **en cours** (détenteur `d`) | tranche vérifiée (Bao) | reste **en cours** ; le groupe passe d'absent à présent, jamais l'inverse |
  | | `d` part, se tait, répond `missing`, ou faute de `d` | **en cours** chez le détenteur suivant (BN-7), **à partir des groupes déjà vérifiés** ; sans détenteur : **en attente d'un détenteur** |
  | | taille contredite et prouvée (BN-9) | **faute de taille** |
  | | tous les groupes présents, empreinte du fichier entier vérifiée | **vérifié** (dans le magasin) |
  | **en attente d'un détenteur** | un pair se connecte ou part (l'attente repart de zéro), ou l'attente : le temps déjà attendu depuis le premier `missing` (au moins 1 s, au plus 30 s, `retryNoPeer`), tirée dans [w/2, w] (FM1b-4c) | **voulu** |
  | **vérifié** | chemin libre ou à Inkwell (BN-10) | **visible** (copie écrite une fois) |
  | | le fichier au chemin a déjà ces octets | **visible** (adopté, rien d'écrit) |
  | | fichier modifié hors d'Inkwell depuis une autre base, ou le sien (BN-5) | **tenu** : bandeau d'ED-14 (§4.10.1), la personne tranche |
  | **tenu** | « Prendre la leur » : son fichier mis de côté | **vérifié** : la copie est due de nouveau |
  | | « Garder le mien » | **vu** (nouvelle version) |
  | | son fichier lu **absent** par l'état du chemin (FM1b-4f3b) | **vérifié** : la copie est due de nouveau (écrite) |
  | | son fichier lu **visible** par l'état du chemin : il porte exactement les octets du nœud (elle les a remis) (FM1b-4f3b) | **visible** (adopté, rien d'écrit) |
  | **visible** | fichier modifié hors d'Inkwell, `content` égal à la base, appareil qui peut écrire | remplacement publié (BN-11) : **vu** (nouvelle version) |
  | | fichier modifié hors d'Inkwell, lecteur | **tenu** (BN-11) |
  | | fichier supprimé hors d'Inkwell, lu absent (FM1b-4f3b) | **vérifié** : la copie est due de nouveau |
  | **visible**, **faute de taille**, **trop gros** | nouvelle version de `content`, ou nouveau chemin | **vu** |

  **Tenu n'est pas fait.** Un chemin a un seul état par version : un chemin tenu n'est jamais compté comme une copie
  faite, et la décision de la personne rend la copie due de nouveau (modèle : `TakeTheirs`, `DueAgain`). Une copie
  visible dont l'absence est lue n'est plus faite non plus : elle est due de nouveau (modèle : `Release`,
  `Released`). « Lu » veut dire : quand Inkwell lit l'état du chemin (`BlobState`, la lecture que la page fait après
  un avis du magasin) ; un chemin tenu lu absent ou visible n'est plus tenu (modèle : `ReleaseHeld`,
  `HeldGoneReleased`, `HeldVisibleReleased`, puis `Adopt` pour le visible ; propriété `HeldReleasedOnRead` ;
  configuration `BlobArrivalRemove`). Une lecture ne libère jamais un chemin que le dossier a refusé (§14, point 8,
  `unsafe-folder`) : il le reste jusqu'à une nouvelle arborescence ou un redémarrage. Toute nouvelle arborescence
  efface la marque d'un chemin dont la version n'y était plus au moment de l'écriture (`ErrBlobMoved`) : la version
  est réessayée contre elle.

  Un tirage reprend après un redémarrage, ou chez un autre détenteur, depuis la carte des groupes vérifiés
  (`internal/blob/partial.go`), sans limite de durée ; un groupe vérifié n'est jamais redemandé, et les tranches de
  plusieurs détenteurs commutent (iroh-blobs, DESIGN.md). Une nouvelle version laisse le tirage partiel de
  l'ancienne au ménage. **Vivacité** (modèle, `HolderYields`) : si G est lu, la taille vraie, et qu'un détenteur
  honnête des octets reste connecté (ou que l'appareil les a), la copie visible finit écrite au chemin du nœud, même
  supprimée hors d'Inkwell entre-temps, sauf si le fichier de la personne (modifié hors d'Inkwell, ou son
  remplacement perdant) tient ce chemin. Les groupes vérifiés survivent au départ d'un détenteur
  (`ResumesFromOtherHolder`).
- **BN-9 Taille forgée : une faute du nœud.** La taille de `content` est comparée à la longueur réelle :
  - sans réseau, dès le décodage : l'empreinte du fichier vide (`af1349b9…3262`) avec une taille non nulle, ou la
    taille 0 avec une autre empreinte (vecteurs : verdict `accept`, `fault: "node"`) ;
  - sans réseau, pour un blob **déjà dans le magasin** : à la longueur qu'il y a ;
  - avant toute allocation et à chaque tranche (§8.1, `bulk.json#slice-size-mismatch`) : une tranche dont l'en-tête
    Bao annonce une autre longueur fait demander le dernier groupe à la longueur annoncée ; s'il se vérifie
    (**prouvée**), la taille du nœud est forgée ; s'il ne se vérifie pas (**réfutée**), c'est une faute du
    détenteur (§8.1) ; sans réponse utile, personne n'est blâmé et le détenteur suivant est demandé.

  Une taille forgée prouvée est une **faute du nœud**, imputée à l'auteur de son `content` (BN-7) : ligne de journal de
  sécurité, état **faute de taille** dit sur la ligne du fichier et dans la barre d'état (AR-10, [spec de design
  §4.16.1](../design/spec.md) : « endommagé chez son auteur »), tirage partiel jeté, version jamais redemandée ni rendue
  visible. Elle ne compte **jamais** contre le détenteur qui l'a prouvée, et une affirmation non prouvée d'un détenteur
  ne fait jamais d'un nœud honnête un nœud fautif. Modèle : `ForgedSizeIsFault`, `NoFalseSizeFault`.
- **BN-10 Copie visible.** Go écrit la copie visible (`WriteBlob`) d'un nœud blob au chemin que `materialize(G)` lui
  donne :
  - **seulement depuis le magasin**, d'un blob entier dont l'empreinte est vérifiée (BN-8), par une écriture
    atomique qui revérifie l'empreinte au passage (`WriteAtomicFrom`) ; jamais pendant le tirage, jamais par un lien
    vers le magasin (`VisibleOnlyVerified` ; `OnlyVerifiedKept` : une tranche qui ne se vérifie pas n'est jamais
    gardée, puisque la reprise fait confiance aux groupes gardés) ;
  - **une fois par chemin et par version, tant que le chemin n'est pas libéré** : un chemin dont la copie est faite
    n'est pas réécrit avant d'être libéré (BN-8 : fichier lu absent, « Prendre la leur »), et un fichier qui a déjà
    ces octets est adopté sans écriture (`WrittenOncePerPath`) ;
  - **jamais par-dessus** un fichier qu'Inkwell ne possède pas : un fichier modifié hors d'Inkwell depuis sa dernière
    écriture (empreinte du disque autre que celle consignée), un fichier créé par la personne à un chemin que seul G
    réservait, ou son propre fichier revendiqué (son remplacement perdant, BN-5). Un blob ne se fusionne pas : ces
    fichiers sont **tenus**, sous le bandeau d'ED-14 (§4.10.1) ;
  - par l'écriture de projection du §14, point 8 (nouveau contrôle, puis échange qui garde le fichier remplacé),
    si bien qu'une modification arrivée pendant l'écriture est tenue elle aussi (`NeverOverOutsideEdit`,
    `OutsideEditNeverLost`).

  Une copie visible absente du disque (supprimée hors d'Inkwell) est réécrite dès que son absence est lue, sans
  attendre un redémarrage ni une nouvelle version : rien n'y est écrasé, et la suppression répliquée est à FM1c. La
  règle vaut pour la copie d'Inkwell et pour un chemin tenu dont le fichier est parti ; supprimer son propre fichier
  revendiqué (BN-5), un fichier modifié pas encore jugé (BN-11) ou celui qu'« Annuler » peut encore mettre de côté
  est un choix de la personne, pas une copie à rétablir (modèle : `RemoveOutside`). Un nœud déplacé
  suit `ApplyTree`, qui déplace la copie inchangée.
- **BN-11 Remplacement trouvé sur le disque (FM1b-2d ; plan
  [2026-12-15-fm1b2d-outside-replace.md](../plans/2026-12-15-fm1b2d-outside-replace.md)).** La **base** d'un chemin
  blob sur un appareil est le `content` que cet appareil y a écrit en dernier (BN-10, copie écrite ou adoptée) ou
  qu'il a publié depuis ce chemin (BN-3, BN-6) ; elle est consignée avec l'empreinte SHA-256 de l'enregistrement, dans
  la même écriture que lui : à l'écriture ou à l'adoption de la copie, et pour une publication au règlement de la
  revendication (`SettleClaim`), jamais à l'écriture de G ; elle survit donc à un redémarrage comme l'enregistrement. Un fichier au chemin d'un nœud blob bien formé dont les octets diffèrent du nœud et de
  l'enregistrement (modifié hors d'Inkwell) est :
  - sur un appareil qui peut écrire (ED-11), si le `content` du nœud est encore la base : **publié** comme un
    remplacement (BN-3), dans la passe de FD-3 et avec ses règles (une passe à la fois, exclusion de FD-6, borne et
    quota de BN-6 : un `PutBlob` refusé laisse le fichier tenu, avec le bandeau de FD-8). La personne le voit par un
    toast (« logo.png mis à jour pour tout le monde ») qui offre **« Annuler »** pendant 10 s : la base est republiée
    comme un nouveau remplacement (ses octets sont dans le magasin : c'était la projection) et son fichier modifié est
    mis de côté comme par « Prendre la leur » (local, exclu) ; aucun octet n'est perdu. Après le toast, les versions
    du fichier (BN-12, BN-13) restent le chemin du retour ;
  - si le `content` n'est plus la base (une autre version est arrivée) : **tenu**, sous le bandeau d'ED-14 (BN-5) ;
  - sur un appareil qui ne peut pas écrire : **tenu**, jamais publié ; le bandeau n'a qu'une action, « Reprendre la
    version du projet » (la branche « Prendre la leur »), et dit pourquoi : la personne ne peut que lire ce projet.

  Précisions (modèle `BlobArrival`) :
  - **contrôle refait à l'écriture de G** : « le `content` est encore la base » est jugé de nouveau dans la même étape
    que l'écriture du nœud ; une version arrivée entre `PutBlob` et cette écriture rend le fichier **tenu**, jamais
    écrasé dans G (témoin `LostRace`, propriété `PublishOnlyUnmoved`) ;
  - **« Annuler »** n'agit que tant que sa version est encore le `content` du nœud ; une autre version arrivée entre-
    temps retire l'action du toast (sinon ce serait écraser la version d'un autre ; mutant `UndoOverOther`) ;
  - **un fichier tenu est jugé de nouveau** à chaque nouvelle version : si le `content` redevient sa base, il n'y a
    plus rien à choisir et la règle ci-dessus s'applique (publication) ; de même pour les octets mis au magasin par une publication
    dont l'écriture du nœud a perdu (`LostRace`) : publiés quand le `content` revient à leur base, jamais laissés en
    question (propriété `QuestionOnlyOnDivergence`, mutant `KeepUnwrittenAsked`, FM1b-5) ;
  - **base et enregistrement vont ensemble** : « Prendre la leur » et « Annuler » effacent la base avec
    l'enregistrement du fichier mis de côté ; une publication depuis le chemin consigne sa base au règlement de la
    revendication (`SettleClaim`), pas à l'écriture de G ; un déplacement (`ApplyTree`) déplace la base avec
    l'enregistrement.

  Deux appareils qui modifient le même fichier avant d'avoir vu l'autre font deux remplacements concurrents : BN-5
  (le perdant a la question, désormais vraie), avec la règle de concurrence ci-dessous.
- **BN-5a Remplacement perdu en concurrence (FM1b-2d ; modèle `BlobArrival`, propriété `ConcurrentLoserAsked`).**
  Un appareil sait qu'un remplacement a été concurrent du sien par G seul : la clé `content` du nœud, lue avec toutes
  ses valeurs (Automerge garde les valeurs concurrentes en conflit jusqu'à une écriture qui les a vues), tient, à côté
  de la valeur gagnante, une valeur dont l'identifiant d'opération (`compteur@acteur`) porte un acteur que cet
  appareil a revendiqué (`DeviceClaim`). La page envoie à Go, avec l'entrée de l'arborescence (`TreeEntry`), les
  empreintes de ces versions perdues de cet appareil. Si le fichier au chemin porte l'une d'elles, que sa
  revendication soit en attente ou réglée (enregistrement et base égaux à elle), Inkwell ne l'écrase jamais : il est
  **tenu**, et le bandeau d'ED-14 demande. « Garder le mien » écrit de nouveau `content`, ce qui remplace le conflit ;
  « Prendre la leur » met son fichier de côté et écrit la copie gagnante, dont l'enregistrement et la base deviennent
  ceux de la gagnante, si bien que le conflit qui reste ne demande plus rien. Si aucune valeur de cet appareil ne
  reste parmi celles de la clé, une écriture plus récente a vu la sienne : la nouvelle version est écrite sur son
  fichier inchangé, sans question (témoin `SequentialOverwrite`). Le règlement d'une revendication consigne sa version
  comme base, sauf si l'arborescence que Go connaît montre déjà au nœud une troisième version, ni la sienne ni
  l'ancienne base ; il ne décide jamais seul que le fichier est à Inkwell : le chemin reste revendiqué, donc tenu dès
  qu'il diverge, jusqu'à ce qu'une version écrite par Inkwell l'adopte. C'est plus prudent que le modèle, où le
  règlement rend le fichier à Inkwell et où `OwnLoss` seul le protège : là où les deux diffèrent (une version plus
  récente arrivée avant l'adoption), Inkwell pose la question au lieu d'écrire. Une valeur qu'un pair
  byzantin forgerait au nom d'un acteur de cet appareil ne peut que faire poser la question : rien n'est écrasé ni
  publié sans son geste. Un appareil sans FM1b-2d ne fait que tenir son fichier : il
  n'écrit rien de plus, et ce qu'il reçoit reste conforme.
- **BN-12 Versions d'un nœud blob (FM1b-5 ; plan
  [2026-12-15-fm1b5-blob-versions.md](../plans/2026-12-15-fm1b5-blob-versions.md)).** Les versions d'un nœud blob
  sont les valeurs bien formées (BN-4) de sa clé `content` dans l'historique de G : sa création, ses remplacements et
  les valeurs perdues en concurrence. Elles sont rangées de la plus récente à la plus ancienne selon l'ordre des
  opérations (compteur, puis acteur : l'ordre par lequel Automerge choisit la gagnante) ; l'heure du changement,
  écrite par son auteur, n'est jamais un ordre, seulement une date affichée. L'auteur d'une version est l'appareil de
  l'acteur de l'opération (`authorActor`, `DeviceClaim`), « quelqu'un » s'il est inconnu. Seules les 256 dernières
  versions d'un nœud sont gardées ; une valeur mal formée est ignorée. La liste se dérive en lisant G par incréments,
  chaque changement décodé une fois, par le lecteur d'historique de G qui existe déjà (aucun second décodeur).
- **BN-13 Revenir à une version (FM1b-5 ; modèle `BlobArrival`, configuration `BlobArrivalRestore`).** Seul un
  appareil qui peut écrire (ED-11) revient à une version, et seulement à une version dont son magasin a les octets ;
  jamais pendant que le chemin est tenu sous le bandeau d'ED-14 (la question passe d'abord). Dans l'ordre de BN-3,
  octets d'abord :
  1. Go confirme que le blob est dans le magasin, le tient pour référencé pendant une heure (comme après `PutBlob`)
     et rend sa taille stockée ; un blob absent n'écrit rien, et la version se lit « Pas sur cet appareil » ;
  2. un seul changement de G écrit `content = blake3:<empreinte>:<taille stockée>`, **seulement si la valeur gagnante
     de `content` est encore celle que la liste montrait** ; sinon rien n'est écrit et la liste se met à jour. La
     taille vient toujours du magasin, jamais de la chaîne de l'historique (une taille forgée n'est jamais republiée
     au nom de la personne, BN-9) ;
  3. la référence suit G, comme pour toute version.

  La copie visible est ensuite écrite par BN-10 (celle d'Inkwell est remplacée) et la version remplacée reste dans la
  liste. Un toast offre « Annuler » pendant 10 s : la même règle, vers la version que l'on vient de remplacer, avec
  le même contrôle. « Annuler » de BN-11 suit le même ordre : Go ranime d'abord la base, et rien n'est écrit si le
  magasin ne la tient plus (mutant `UndoUnheld`). Revenir à une version met fin à tout « Annuler » encore offert pour
  ce fichier ; son toast remplace le précédent (mutant `RestoreKeepsUndo`). Un remplacement concurrent relève de BN-5
  et BN-5a, inchangées. Propriétés `OwnWriteHeld` (toute
  valeur écrite est dans le magasin à son écriture) et `OwnWriteTrueSize` (jamais de taille forgée) ; mutants
  `RestoreOverOther`, `RestoreUnrevived`, `RestoreByReader`, `RestoreHistoricSize`, `RestoreWritesDisk`, `UndoUnheld`,
  `RestoreKeepsUndo`.
- **BN-14 Avis de remplacement (FM1b-5).** À chaque mise à jour de G après sa première lecture (le G stocké, au
  démarrage), pour chaque nœud blob dont la valeur gagnante passe à une version écrite par un autre appareil :
  « Activité » reçoit toujours une ligne (« Bob a remplacé logo.png ») ; si la gagnante remplacée avait été écrite
  par **cet** appareil et que le chemin n'est pas tenu, un toast le dit aussi (« Bob a remplacé votre version de
  logo.png », action « Versions précédentes »). Au plus un toast par mise à jour : pour plusieurs fichiers, « 3 de vos
  fichiers ont été remplacés », action « Voir l'activité ». Un chemin tenu a déjà son bandeau : pas de toast.
- **Interopérabilité.** Aucun message ne change, `/inkwell/bulk/2.0.0` non plus ; rien ne se négocie. Un appareil sans
  FM1b garde un nœud blob dans l'arborescence sans le demander ni le servir (son `#tree()` n'envoie que les textes) et
  ignore `content` ; il ne publie pas ses binaires. Une clé `content` sur un nœud texte ou dossier est ignorée.
- **Sécurité** (écrivains pleinement byzantins). Un écrivain hostile peut : forger une taille (faute du nœud sur
  chaque appareil honnête, rien d'écrit, BN-9) ; nommer une empreinte que personne n'a (le nœud reste « en attente
  d'un détenteur », sans coût au-delà des demandes bornées de §8.1) ; annoncer une taille énorme (refusée par la borne
  de fichier, ou soumise à la confirmation du quota) ; écrire beaucoup de nœuds (quota du projet, garde de G). Un
  détenteur hostile peut envoyer de fausses tranches ou une fausse longueur (fautes, §8.1), mentir par `missing` ou
  se taire (détenteur suivant). **Confidentialité** : un blob n'est servi qu'à un membre actif non suspendu et que
  s'il est référencé (§8.1, « Service ») ; l'empreinte dans G révèle aux seuls membres que deux fichiers sont égaux ;
  un fichier exclu, caché ou mis de côté n'atteint jamais `PutBlob` (FD-6, FD-11). Une copie visible n'écrase jamais
  ce que la personne a écrit (BN-10).
- **Preuves :**
  - modèle [tla/BlobArrival.tla](tla/BlobArrival.tla), section « BlobArrival » de [tla/README.md](tla/README.md) :
    6 configurations, 41 mutants, 13 témoins (FM1b-5, FM1b-4f3b) ; propriétés `VisibleOnlyVerified`, `OnlyVerifiedKept`,
    `NeverOverOutsideEdit`, `OutsideEditNeverLost`, `WrittenOncePerPath`, `ForgedSizeIsFault`, `NoFalseSizeFault`,
    `ResumesFromOtherHolder`, `AuthorFirst`, `QuestionOnlyOnDivergence`, `PublishOnlyUnmoved`,
    `ReaderNeverPublishes`, `UndoLosesNothing`, `ConcurrentLoserAsked`, `OwnWriteHeld`, `OwnWriteTrueSize`, et les vivacités `HolderYields`, `EditReachesAll` et `HeldReleasedOnRead` sous équité
    faible ;
  - vecteurs [`blobnode.json`](../../protocol/vectors/blobnode.json) (décodeurs `blob_content`, `blob_node_id`),
    exécutés en Go (`protocol/blob`, `protocol/conformance`) et en TypeScript (`@inkwell/protocol`) ; vecteurs de fil
    existants `bulk.json` (§8.1).

#### 4.10.3 Identité d'un fichier et ouverture par nœud (bloc FM1c-2a1, *proposé*, [ADR 0023])

Un nœud garde son identifiant quand son fichier est renommé ou déplacé. Or l'identifiant d'un fichier trouvé est une
fonction de son chemin et de son contenu (ED-1, BN-2) : un fichier remis au chemin d'origine d'un nœud parti ailleurs,
avec ses octets d'origine, dériverait l'identifiant de ce nœud. Il ne serait pas partagé, ou serait pris pour lui. Un
**sel** les distingue. Plan : [2026-12-31-fm1c-files-split.md](../plans/2026-12-31-fm1c-files-split.md), décision D4.

Vocabulaire. Le **chemin nominal** d'un nœud est celui que lui donne `materialize(G)` avant tout suffixe d'homonyme.
Un nœud est **ici** pour un fichier si son chemin nominal est, octet pour octet, le chemin du fichier ; sinon il est
**ailleurs**. `id(r)` est l'identifiant de nœud dérivé au rang `r` du chemin et du contenu du fichier.

- **FO-1 Sel et formes.** Le sel d'une genèse (ED-1) est absent, un rang ou un nombre tiré au hasard :

  ```
  salt    = rang / hasard
  rang    = %x32-39 / (%x31-39 1*4CHIFFRE)   ; décimal ASCII, de 2 à 99999, sans zéro de tête
  hasard  = 32HEXMIN                         ; 128 bits tirés au hasard, hexadécimal minuscule
  ```

  La longueur distingue les deux. `salt` est un scalaire chaîne (`ImmutableString`), comme `origin`. Au rang 1, la clé
  est absente : un appareil **NE DOIT PAS** écrire « 1 ». Un sel tiré au hasard n'est jamais celui d'un fichier trouvé.

  | Comment l'entrée est faite | Texte : `salt` de la genèse | Dossier, blob : identifiant du nœud |
  |---|---|---|
  | Trouvée dans le dossier, `id(1)` libre | absent | forme `…/v1` (ED-1, BN-2) |
  | Trouvée, `id(1)` pris par un autre nœud | le rang : « 2 », « 3 »… | forme `…/v2`, avec le rang |
  | Trouvée, mêmes chemin et octets qu'un fichier à la corbeille | non partagée, et dit | blob : de même ; dossier : rang suivant |
  | La même, ajoutée exprès (FM1c-9b) | le rang suivant | blob : le rang suivant |
  | Créée dans l'interface (FM1c-2a2) | un nombre tiré au hasard | dossier : comme trouvé ; blob : jamais créé, seulement ajouté |

  Les formes `…/v2` portent le rang en entier de 32 bits gros-boutiste, avant le chemin :
  - dossier : `BLAKE3("inkwell/dir-node/v2" ‖ ProjectID ‖ rang (u32) ‖ chemin (UTF-8))[:16]` ;
  - blob : `BLAKE3("inkwell/blob-node/v2" ‖ ProjectID ‖ empreinte (32 octets) ‖ taille (u64) ‖ rang (u32) ‖ chemin
    (UTF-8))[:16]`.

  Chaque partie avant le chemin a une longueur fixe : deux entrées différentes donnent deux suites d'octets
  différentes. Un rang de 0 ou de 1 **NE DOIT PAS** être mis dans une forme `…/v2`. Un lecteur **NE DOIT** ni recalculer
  un rang, ni refuser un nœud ou une genèse à cause du sien : `isFileGenesis` (ED-5) juge l'en-tête et l'empreinte, pas
  les clés, et un `salt` d'une autre forme est ignoré. La genèse garde donc sa version.
- **FO-2 Rang d'un fichier trouvé.** Un fichier trouvé à un chemin qui n'est, à la casse près (`CollisionKey`), le
  chemin nominal d'aucun nœud (FD-1, condition 9) prend le premier rang `r = 1, 2, 3…` que cette table arrête :

  | `id(r)` dans G | Suite |
  |---|---|
  | clé d'un nœud hors de la corbeille, bien formé ou non | rang suivant |
  | pour un texte : son document est nommé par un nœud de G sous une autre clé | rang suivant |
  | clé d'un nœud à la corbeille dont le chemin nominal, corbeille ignorée, est ailleurs | rang suivant |
  | clé d'un nœud à la corbeille dont ce chemin est ici | texte ou blob : arrêt, **non partagé** (raison « corbeille ») ; dossier : rang suivant |
  | absent, mais l'historique de G montre ce nœud retiré | texte ou blob : arrêt, **non partagé** (raison « retiré ») ; dossier : le rang est retenu ; document d'un fichier ouvert : rang suivant |
  | absent, jamais vu | le rang est retenu |

  Une seule fonction, le **rang selon G**, applique cette table. La découverte (FD-1), l'ouverture d'un fichier non
  partagé, celle d'un fichier ouvert à côté d'un homonyme (FO-4), le contrôle des bornes d'ED-13 et la recherche refaite
  après un identifiant pris (FO-10) **DOIVENT** toutes l'appeler. La reprise d'une revendication ne l'appelle pas : elle
  cherche ce qui a été revendiqué, sans lire G (FO-7, le **rang selon la revendication**). Deux appareils au même G
  trouvent donc le même identifiant pour le même fichier, sans se parler. Deux appareils à des G différents peuvent en
  trouver deux : ce sont deux nœuds homonymes, comme deux créations concurrentes (ED-14), et rien n'est perdu. Rien
  n'écrit `trashed` avant le bloc FM1c-6a : d'ici là, les lignes de la corbeille, ici et dans la table de FO-10, ne
  s'appliquent jamais.

  **Rangs retirés** (FM1b-4k). Une seule recherche, le rang d'un fichier **ouvert**, passe les rangs retirés ; elle sert
  au document d'une première modification et au nœud d'ici dont le document charge encore (FO-4). Le document d'un nœud
  retiré reste admis (ED-4), mais aucun nœud ne l'écrit plus dans un fichier, et ce qu'elle y taperait n'irait nulle
  part. Ouvrir ne partage toujours rien ; ce qu'elle tape fait de son fichier un nouveau fichier, ou va dans celui qu'un
  autre a déjà remis. La découverte s'arrête comme avant : un fichier retiré auquel personne ne touche n'est jamais
  partagé de nouveau.

  Écart voulu entre deux lignes : un nœud renommé puis **retiré** de G ne dit plus où il était, donc le fichier remis à
  son premier chemin est « retiré » ; le même nœud **à la corbeille** dit encore qu'il est ailleurs, donc le fichier
  prend le rang suivant.

  Un nœud d'un autre identifiant peut arriver à ce chemin après ce jugement et avant l'écriture du nœud : ce sont deux
  nœuds homonymes, comme ci-dessus. L'identifiant retenu, lui, est jugé de nouveau (FO-10).
- **FO-3 Bornes d'une recherche.** Un écrivain hostile peut occuper d'avance tous les rangs d'un fichier.
  - Un texte essaie au plus **257** rangs, un de plus que les nœuds texte d'ED-13 : des fichiers ordinaires ne peuvent
    pas les occuper tous. Un dossier, un blob ou un nœud mal formé peut tenir un rang, donc la borne arrête aussi un
    écrivain hostile bien avant ED-13. Un dossier ou un blob en essaie au plus **10 000**, le plafond des nœuds de G
    (ADR 0023).
  - Les recherches d'une même passe (FD-3) ont ensemble **10 s** ; l'ouverture d'un fichier a les siennes, 10 s. Le
    temps se lit avant chaque rang, sur l'horloge injectée ; la page reprend la main entre deux rangs. Un rang
    commencé se finit : la recherche dépasse son temps d'un rang au plus. Dans une passe, la reprise (FO-7) passe
    avant la découverte.
  - Le rang 1 ne consomme pas ce temps et s'essaie toujours : un fichier dont `id(1)` est libre n'attend jamais.
  - Au-delà d'une borne, le fichier n'est pas partagé par cette passe, sans aucune revendication, et le bandeau de FD-8
    le liste (raison « trop de fichiers de ce nom »). Un fichier ouvert reste alors en lecture seule, comme à une borne
    d'ED-13. Ce qu'elle a tapé pendant la recherche retourne au fichier (FD-4) : la vue passe en lecture seule sans
    rendre la main, puis le fichier se rouvre sur ses nouveaux octets, qui ont leurs propres rangs.
  - L'appareil garde en mémoire, par fichier (chemin, empreinte du contenu), le premier rang pas encore jugé : la passe
    suivante repart de là, si bien qu'une longue recherche finit en plusieurs passes. Le rang selon G et le rang selon
    la revendication (FO-7) ont chacun **leur** mémoire, celle de la reprise étant tenue par revendication : « ce n'est
    pas le rang revendiqué » ne dit pas qu'il est pris. Le rang d'un fichier ouvert a la sienne, par ensemble de
    documents encore en chargement : un rang passé comme pris ne cache jamais le nœud d'ici. Un rang jugé pris ne
    redevient jamais libre : un nœud ne quitte pas G sans y laisser son historique. Aucune minuterie ne lance une passe
    (FD-3).
  - Une page qui part ne cherche aucun rang : elle ne peut plus attendre. Ses frappes sans document vont dans une copie
    de sûreté (FD-4), et le démarrage suivant les remet au fichier.
- **FO-4 Adoption par le chemin.** Un fichier **NE DOIT** être pris pour un nœud, à l'ouverture comme à la découverte,
  que si ce nœud est **ici** et que le texte du fichier est celui de la genèse du nœud. L'égalité des genèses ne suffit
  jamais : ouvrir un fichier aux octets et à l'ancien chemin d'un nœud renommé l'aurait pris pour ce nœud, et la copie
  du nœud à son nouveau nom aurait été supprimée. Si plusieurs nœuds conviennent, celui qui garde le nom est pris, sinon
  le plus petit identifiant.
  - Document du nœud **chargé** : le texte de la genèse s'y lit, quel que soit son sel.
  - Document **pas chargé** : le rang se recalcule, comme celui d'un fichier ouvert (FO-2, « Rangs retirés » ; bornes de
    FO-3). Le premier rang qui n'est pas pris ailleurs donne un `documentId` ; si c'est celui du nœud d'ici, le fichier
    **est** ce nœud. Il est adopté sans attendre : même identifiant, donc même chemin, même texte et même genèse.
  - Sinon (document pas chargé, sel tiré au hasard ou texte différent), c'est un **homonyme** dès maintenant (ED-14) :
    le bandeau le dit et le fichier s'ouvre, modifiable, dans un document à lui (rang selon G). L'attente n'a pas de
    borne, puisque le seul détenteur du document peut ne jamais revenir ; elle ne doit donc pas être silencieuse.
  - Un fichier **ouvert** dans un document à lui **NE DOIT** jamais être adopté sous sa vue par le nœud d'un autre
    document : tant qu'elle est ouverte, il reste l'homonyme qu'il est, bandeau compris, même si le document du nœud
    arrive. (Si le nœud nomme le document même de la vue, il n'y a rien à échanger : FD-5, FO-9.) Une fois la vue
    fermée, il est jugé de nouveau : le bandeau est retiré et le fichier est adopté sur place (ED-15) s'il a le texte de
    la genèse, s'il n'est pas partagé et si aucune de ses frappes n'attend dans un document à lui (FD-4). Sinon il reste
    l'homonyme qu'il est ; rouvert, il montre ses frappes, jamais le document du nœud.
  - Fermer une vue **NE DOIT** jamais effacer la copie stockée d'un document non partagé qui porte des frappes, tant
    qu'elles ne sont pas dans le fichier (FD-4).
  - Un renommage du nœud reçu entre ce jugement et la fin de l'adoption vaut un renommage reçu juste après : le fichier
    suit le nœud. Go refuse de revendiquer le fichier si ses octets ont changé depuis ce jugement (ED-3) : le fichier
    n'est plus ce document, il est relu, et les frappes en attente y retournent (FD-4). S'il refuse pour une autre
    raison, le fichier reste à elle à côté du nœud (ED-14), dans un document à lui, jamais celui du nœud.
  - Un fichier n'a jamais deux documents. L'ouverture attend la fin de la passe en cours avant de choisir le sien, le
    juge de nouveau si un nœud l'a nommé entre-temps, et l'adoption passe par la même file que les réconciliations. Si
    le fichier est partagé quand le document est prêt, les frappes vont à celui qui l'est déjà. L'adoption reprend aussi
    la copie que Go garde encore du nœud sous un nom suffixé (ED-15), même si cette page ne la suit pas (un démarrage,
    un chemin que Go a refusé au nœud) : elle ne reste pas à côté du fichier. Ce refus tombe alors, puisque le fichier
    qui tenait le chemin est celui du nœud.
- **FO-5 Dossiers cherchés par leur chemin.** Le dossier d'un nouveau nœud se cherche dans G par son chemin nominal,
  octet pour octet, un composant après l'autre depuis la racine ; si plusieurs dossiers ont ce chemin, le plus petit
  identifiant est pris. S'il n'y en a aucun, le dossier est créé au rang de FO-2, dérivé de son chemin entier tel que le
  disque le donne. Un fichier trouvé est donc montré à son propre chemin, sauf si l'un de ses dossiers ne diffère d'un
  dossier de G que par la casse (`Docs` et `docs`) : le fichier est alors publié, puis son chemin est refusé sur chaque
  appareil et le bandeau le dit, comme avant ce bloc. Le bloc FM1c-2a2 traite ce cas.
  - Exception voulue : un appareil qui n'a pas encore reçu le renommage d'un dossier dérive l'identifiant de ce dossier.
    Le fichier qu'il y publie se retrouve, pour tous, dans le dossier renommé. Rien n'est perdu ni doublé.
- **FO-6 Publier un blob en deux requêtes** (amende BN-3, étape 1). Go calcule l'empreinte, mais seule la webview
  connaît G, donc le rang.
  1. **`StoreBlob`** (Stream `store`, opération 32 ; clé : le chemin ; aucune donnée). Go juge l'exclusion et le chemin
     retiré comme `PutBlob`, lit le fichier, range ses octets et répond empreinte (32 octets) et taille (u64), la
     réponse de `PutBlob`. Il **NE DOIT** rien revendiquer. Le blob est servable pendant 1 h.
  2. La webview juge la condition 9 et choisit le rang (FO-2). Un fichier non partagé s'arrête là.
  3. **`ClaimBlob`** (opération 33 ; clé : le chemin ; données, 56 octets : identifiant du nœud (16) ‖ empreinte (32) ‖
     taille (u64)). Sous `p.mu`, Go revendique le chemin sous l'identité `<identifiant>|<content>` de BN-3, avec les
     refus de FD-4. Si le magasin n'a pas ces octets, il répond « absent » (statut 1) et ne revendique rien : la webview
     renvoie `StoreBlob`, une seule fois. Si le fichier ne porte plus ces octets, il répond « changé » (statut 7) et ne
     revendique rien ; la passe suivante repart des octets du disque. Une donnée d'une autre longueur, ou d'une
     taille au-delà de `2^53 − 1`, est une trame mal formée, refusée.

  Go garde en mémoire, par chemin, ce que la dernière `StoreBlob` a lu (empreintes, taille, état du fichier) ; si cet
  état est encore digne de confiance (`readStatTrusted`), `ClaimBlob` ne relit rien. Sinon, ou après un redémarrage, il
  relit le fichier sous le verrou et compare son empreinte à celle reçue. Une revendication à corriger ensuite serait
  fausse : revendiquer au rang 1 puis changer de rang laisserait, après un plantage, une revendication qui nomme le
  nœud d'un autre fichier (mutant `RankAfterClaim`). `PutBlob` sans donnée, qui
  rangeait et revendiquait à la fois, est retiré : c'est une trame mal formée. Ces opérations sont internes à
  l'appareil ; rien ne change entre pairs.
- **FO-7 Reprise d'une revendication** (amende FD-4, « Seule une publication interrompue est reprise »). Une
  revendication en attente est d'abord jugée contre G (FO-10). Non marquée, son nœud ni dans G ni retiré, elle se
  reprend selon sa forme :
  - **texte, fichier changé :** avant tout calcul de rang, la webview demande à Go si le fichier porte encore les octets
    revendiqués : elle relit le point de synchronisation enregistré par la revendication (`ReadSyncPoint`, opération 17)
    et le renvoie tel quel (`SetSyncPoint`, 18), que Go refuse (« modifié », statut `EditedOutside`) si l'empreinte du
    fichier n'est plus celle du registre. Refusé : la revendication est retirée aussitôt, sans essayer aucun rang. Sans
    point enregistré, il n'y a rien à comparer : les rangs sont essayés ;
  - **texte :** les genèses des rangs 1, 2, 3… du chemin et du texte du fichier sont recalculées, dans les bornes de
    FO-3, jusqu'à celle dont le `documentId` est `claimedDoc`. G ne sert pas ici : un rang pris entre-temps par un
    autre nœud ne change pas ce qui a été revendiqué ;
  - **blob :** `ClaimBlob` est renvoyée avec l'identifiant, l'empreinte et la taille que la revendication porte déjà,
    jamais un identifiant recalculé ; si le magasin n'a plus les octets, `StoreBlob` la précède. Go accepte la même
    identité comme une reprise (FD-4) ;
  - **temps ou place manquants** (borne de temps de FO-3, quota) : la revendication **DOIT** rester en attente, sans
    bandeau « retiré du projet », et la passe suivante reprend au rang où celle-ci s'est arrêtée. Le bandeau de FD-8
    liste le fichier tant qu'il attend (raison « trop de fichiers de ce nom » pour le temps, « quota » pour la place) ;
  - **aucun rang ne convient** (les 257 essayés), ou Go répond « changé » : le fichier a changé depuis. La revendication
    est retirée comme aujourd'hui, rien n'est supprimé, et les nouveaux octets sont un nouveau fichier.
- **FO-8 Cycle de dossiers.** `materialize(G)` **DOIT** couper un cycle de dossiers à un seul endroit, le même pour tous
  ses nœuds : le dossier de plus petit identifiant du cycle est rattaché à la racine, et les autres gardent leur parent
  (ADR 0023 ; `Tree.als`, `breakers`). Le coût reste linéaire en nœuds : un cycle ou une chaîne de 10 000 dossiers est
  matérialisé dans le temps d'un arbre ordinaire. Couper là où le parcours commence donnait un arbre par nœud : pour A
  dans B et B dans A, un fichier de A se montrait sous `B/A` et un fichier de B sous `A/B`.
- **FO-9 Ouvrir par nœud** (MF-5). Dans la webview, ouvrir un fichier qui a un nœud dans G, c'est `open(nodeId)`.
  - Un chemin (clic dans la liste, lien, recherche) est traduit en nœud **une fois**, au geste ; un fichier sans nœud
    s'ouvre par son chemin, et sa vue prend son nœud dès qu'il est publié.
  - La vue, sa position, ses bandeaux et son historique suivent le nœud quand il est renommé ou déplacé : rien n'est
    rechargé, aucune frappe n'est perdue, seul le nom affiché change. Un renommage reçu pendant le chargement ne
    l'annule pas (FM-OPEN-5).
  - Un fichier absent du disque dont le nœud a changé de chemin dans G est en route vers ce chemin : la vue l'attend.
    Si le nœud n'a pas bougé, le fichier a été effacé ou renommé hors d'Inkwell : c'est dit, et la vue reste sur lui
    (FM1b-4n1 ; design §5.7, GF-4). Aucun autre fichier ne prend sa place : la suite de la frappe y partirait.
  - De deux ouvertures, la dernière demandée gagne, même si la première finit après elle (FM-OPEN-4 : A, B, A).
  - Si le nouveau chemin est refusé ou exclu sur cet appareil, le fichier n'y a pas de copie : la vue garde son document
    et montre le nom que G lui donne ; le bandeau existant (nom refusé, ou FD-8, « dossier exclu ») dit pourquoi le
    fichier n'est pas dans le dossier. Elle n'est jamais dite « effacée ».
  - Un nœud absent de G donne une erreur dite à la personne, jamais un autre fichier du même nom.
  - Un fichier fermé reçoit et écrit les changements des autres comme un fichier ouvert (ED-7 ; FM-OPEN-6).
  - **Fichier ouvert, pas encore partagé, dont le document devient celui d'un nœud ailleurs.** Un autre appareil a
    publié le même fichier (mêmes chemin, octets et rang), puis l'a renommé ; les deux changements arrivent ensemble. La
    vue suit ce nœud, comme toute vue ; si plusieurs nœuds nomment ce document, celui que FO-4 prendrait (il garde son
    nom, puis le plus petit identifiant), et la copie du document sur le disque est à son chemin. Ce qu'elle a tapé
    reste dans ce document, avant comme après l'arrivée ; ses frappes ne sont jamais déplacées dans un autre. Le fichier
    resté à l'ancien chemin garde les octets du disque et se retrouve, à la passe suivante, au rang suivant (FO-2). La
    page **DOIT** dire où est son texte : un bandeau nomme les deux fichiers, « Votre texte est dans « plan.md », et non
    plus dans « notes.md ». », jusqu'à ce que la personne le ferme.
  - Si son fichier n'est pas ce nœud d'ici (octets changés, refus de Go), il reste à côté (ED-14) : sans frappe, la vue
    revient au fichier ; avec des frappes, elles restent dans le document du nœud, et un renommage qui l'emporte
    ailleurs est dit comme ci-dessus.
  - **Frappes laissées par un plantage** (FD-4) dans un tel document : au redémarrage, elles restent dans ce document,
    qui est celui du nœud, et ne sont ni remises dans le fichier de l'ancien chemin ni perdues ; le même bandeau le dit.
    La marque de la copie n'est retirée qu'à la fermeture du bandeau : un second plantage le montre encore. Une copie
    sans frappe ne dit rien.
- **FO-10 Identifiant pris entre le choix et le nœud.** Le rang est retenu, puis Go revendique et la page rend la main :
  entre-temps, G peut recevoir un nœud à `id(r)`. L'appareil **DOIT** donc juger `id(r)` de nouveau, contre le G du
  moment, **juste avant d'écrire le nœud**, sans rendre la main entre ce jugement et l'écriture, et **à chaque reprise**
  d'une revendication, marquée ou non. Le jugement est le même pour un texte et pour un blob :

  | `id(r)` dans G (pour un texte : aussi tout nœud qui nomme son document) | Suite |
  |---|---|
  | absent, jamais vu | le nœud est écrit, ou la reprise continue (FO-7, FD-4) |
  | absent, mais l'historique de G montre ce nœud retiré | aucun nœud n'est écrit, la revendication finit comme FD-4 le dit |
  | nœud **de ce fichier**, et **ici** hors de la corbeille, ou créé par **cet appareil** où qu'il soit | attestée, comme avant (FD-4) |
  | tout autre nœud, bien formé ou non, **ici** compris | **pris** |

  Un nœud est **de ce fichier** : pour un texte, s'il est un nœud texte qui nomme le document revendiqué ; pour une
  image ou un autre blob, s'il est un nœud blob bien formé (BN-4), quel que soit son `content`, qu'un pair a pu
  remplacer. Un nœud au même chemin qui n'est pas de ce fichier est un homonyme (ED-14) : l'attester remplacerait ses
  octets.

  Pris, l'appareil n'écrit aucun nœud, n'atteste rien et termine la revendication par l'issue **« pris »** :
  `SettleClaim` (Stream `store`, opération 22), octet d'issue **4**, puis l'identité revendiquée, comme les trois autres
  issues. Go cesse de posséder le chemin, **sans** enregistrer « retiré » (cet enregistrement refuserait pour toujours
  les mêmes octets), ne touche ni le fichier ni une copie, puis envoie `Listed` : la passe suivante cherche à partir de
  `r + 1`, puisque `id(r)` est maintenant dans G. L'issue vaut que la marque « nœud écrit » soit posée ou non. Go la
  refuse pour une revendication de remplacement (« Garder le mien », BN-3), qui vise un nœud existant. Un octet d'issue
  hors de 1 à 4 est une trame mal formée. Un plantage avant cette issue laisse la revendication en attente : la reprise
  la juge de nouveau.

  « Créé par cet appareil » se lit dans l'historique de G : l'acteur du changement qui a créé le nœud est l'un des
  siens. Si plusieurs appareils ont créé ce nœud en même temps, c'est la création que G retient ; les autres jugent
  alors « pris » un nœud renommé, et leur fichier prend le rang suivant : un doublon, jamais une perte. Un nœud qu'il a
  créé puis qu'un autre a renommé reste donc le sien, et sa revendication est attestée. Pour un texte pris alors qu'il
  est ouvert, la vue suit le nœud (FO-9). Si aucun nœud ne nomme son document (seule la clé est prise), personne ne le
  partagerait : ses frappes retournent au fichier (FD-4), qui prend le rang suivant. Ce qu'elle tape pendant ce
  retour suit la même règle (FD-4, « Quitter le document »).
- **Interopérabilité.** Aucun message entre pairs ne change et rien ne se négocie. Un appareil d'avant ce bloc admet,
  matérialise et projette un document ou un nœud salé comme un autre : il ne recalcule jamais un identifiant. S'il
  trouve lui-même un fichier dont `id(1)` est pris, il ne le partage pas, comme avant. FO-8 change l'arbre d'un G qui
  contient un cycle : deux appareils de versions différentes le montrent alors autrement ; aucun geste n'en crée avant
  le bloc FM1c-3.
- **Sécurité** (écrivains pleinement byzantins). Les identifiants dérivés sont prévisibles : un écrivain peut créer un
  nœud à `id(1)`, à `id(2)`, etc. Il retarde ainsi le partage d'un fichier, ou l'empêche au-delà de FO-3, ce qui est
  dit ; il pouvait déjà l'empêcher en remplissant G (ED-13). Il ne peut pas faire prendre un fichier pour un autre, ni à
  l'ouverture ni à la découverte (FO-4 exige le chemin et le texte), ni pendant une publication ou sa reprise (FO-10
  juge de nouveau, et un nœud au même chemin ne suffit pas : il doit être de ce fichier) ; il ne peut ni faire supprimer
  un fichier, ni bloquer la page (FO-3). Il peut nommer, sous un autre nœud, le document prévisible d'un fichier pas
  encore partagé : le fichier prend alors le rang suivant ; s'il est ouvert, sa vue change de nom, ce qui est dit, et
  aucune frappe n'est perdue (FO-9). S'il ne prend que la clé, il force un retour au fichier, au moment qu'il choisit ;
  ce qui est tapé pendant ce retour n'est pas perdu (FO-10 ; FD-4, « Quitter le document »). Il peut aussi nommer un
  document **déjà** partagé sous un second nœud : ce pouvoir existait et ce bloc ne le change pas. Un nœud qu'il aurait
  effacé à `id(1)` rend le fichier « retiré » : c'est l'effet existant de la condition 9, dit par FD-8. Un membre qui
  connaît le chemin et le contenu d'un fichier peut dériver son identifiant, comme avant ; un tiers ne le voit pas.
- **Preuves :**
  - vecteurs `protocol/vectors/filegenesis.json` (FILE-GENESIS-4 à 6, DIR-NODE-1), `blobnode.json` (BLOB-NODE-ID du rang
    2) et `internal/bridge/testdata/storestream_fm1c2a1.json` (les deux requêtes, la réponse « changé » et l'issue
    « pris »), rejoués et fuzzés ;
  - Alloy [alloy/Tree.als](alloy/Tree.als) : `FoundFileAtItsPath` et `FolderReused` (FO-2, FO-5), `Acyclic` et
    `NoNeedlessMove` (FO-8) ; mutants `LookupByDerivedId`, `RankIgnored`, `FolderDoubled` ;
  - modèle [tla/FileDocs.tla](tla/FileDocs.tla), configurations `FileDocsRanked` et `FileDocsRankedCrash` :
    `MovedStays` (FO-4), `PendingNeverRetired` (FO-3, FO-7) ; mutants `AdoptByGenesis`, `RankedClaimRetired`,
    `TimedOutClaimRetired`. Configurations `FileDocsRankedLate` et `FileDocsRankedLateCrash`, où un nœud est renommé
    pendant l'exécution : `NeverTakenFor` (FO-10), `TypedStays` et `RenamedApart` (FO-9) ; mutants `AttestsMoved`,
    `ClaimsMoved`, `TypingLeaves` ;
  - modèle [tla/BlobArrival.tla](tla/BlobArrival.tla), configuration `BlobArrivalRanked` : `NewFileOwnNode`,
    `ClaimedIsStored`, `RankedClaimKept`, `NewFileShared` (FO-6, FO-7, FO-10 : un autre écrivain prend le rang à tout
    moment, ailleurs ou au chemin même du fichier par un nœud qui n'est pas un blob, action `OccupyNew`) ; mutants
    `RankAfterClaim`, `RankedBlobRetired`, `ChangedClaimed`, `NewNotResumed`, `AnyNodeAtWrite`, `AnyNodeAtResume`,
    `KeyHereEnough`, `TakenRetired` ;
  - tests Vitest seuls : un nœud au chemin d'un texte qui nomme un autre document (FM1c2a1-K6 : dans `FileDocs`, un nœud
    est son document), l'adoption après fermeture (O5, O7, O8), la page qui part (O6, O9 à O13), les retours au fichier
    (O14 à O16, R7 à R15) et l'attestation après le stockage de G (R6, M8 : `FileDocs` suppose qu'un plantage garde le
    nœud) ;
  - test à modèle FM1c2a1-M1 (`files.fm1c2a1.model.test.ts`), sur le vrai code et un faux Go. Des ordres tirés au hasard
    (taper, masquer, revenir, fermer, rouvrir, une passe, un plantage, un démarrage aux droits connus tard, son fichier
    renommé par un pair pendant qu'un retour les attend, l'arrivée d'un nœud ou de son document, un refus de Go) ; deux
    démarrages plus tard, chaque frappe est une fois et une seule dans un fichier à elle, sans exclusion depuis FM1b-4k.
    M2 à M11 rejouent des ordres trouvés ainsi ;
  - frappes pendant un retour (FD-4, « Quitter le document » ; FM1b-4k) : `FileDocs.tla`, configurations
    `FileDocsReturn`, `FileDocsReturnCrash` et `FileDocsReturnRemovedCrash` (`NoClobber`, `TypedOnItsWay`), mutants
    `LateInLeftDoc` et `OpensRemoved` ; tests FM1b4k-*, qui tapent une touche à chaque réponse de Go et du stockage ;
    porte `gates/FM1b-4k.toml` ;
  - tests nommés FM1c2a1-*, porte `gates/FM1c-2a1.toml`.

### 4.11 Liste des membres hybride, version 3 (*proposé*, bloc PQ1c, [ADR 0048])

Décision de l'utilisatrice (2026-12-06) : **aucun mélange**. Toute liste est hybride dès sa genèse ; une op ou une liste
classique (versions 1 et 2, §4.1-§4.2) est refusée (rupture de format : aucune version publiée ne se synchronise, les
projets d'essai se recréent). L'identité d'un appareil est sa clé Ed25519 (son PeerID, §3.1) **et** sa clé ML-DSA-65 ;
les deux voyagent dans l'op qui l'admet — la genèse pour le créateur, un Add pour les autres — et cette op, signée par
l'admin qui admet, les lie. Le pli du §4.9 est inchangé : il porte sur les ops v3 comme sur les v1. Modèle :
[alloy/KeyBinding.als](alloy/KeyBinding.als) (§4.11.9).

#### 4.11.1 Format

```
op_v3 {
  version        u8      = 3
  sigalg         u8      §3.5 : 2 (lu en deuxième : un sigalg inconnu fait ignorer l'op sans rien lire d'autre)
  kind           u8      1 Genesis | 2 Add | 3 SetRole | 4 Remove | 5 Suspend | 6 Resume
  role           u8      0 aucun | 1 lecture | 2 écriture | 3 admin (contraintes par `kind` ci-dessous)
  lamport        u64     0 pour Genesis ; sinon exactement 1 + max(lamport des parents)
  author         [32]    clé Ed25519 valide (§3.2)
  subject        [32]    clé Ed25519 valide ; Genesis : = author
  person         [32]    la personne dont `subject` est un autre appareil (Add seulement) ; zéro sinon
  name           str16   UTF-8, ≤ 128 octets ; le nom affiché de l'appareil (Genesis : le titre du projet)
  root_url       str16   UTF-8, ≤ 512 octets ; Genesis seulement, vide sinon
  nprev          u8      ≤ 64 ; prev [32] × nprev, strictement croissants ; Genesis : 0 ; sinon ≥ 1
  nseen          u8      ≤ 64 ; seen [32] × nseen, strictement croissants (sens du §4.2 ; peut être vide)
  nseen_listing  u8      ≤ 64 ; seen_listing [32] × nseen_listing, strictement croissants (peut être vide)
  nkey           u16     Genesis et Add : la taille de clé de sigalg (1952 pour 2) ; sinon 0
  key            [nkey]  Genesis et Add : la clé ML-DSA-65 du sujet
  sig            [3373]  longueur fixée par sigalg
}                         taille totale ≤ 16 384 octets
```

- Contraintes par `kind` (refus sinon, `ErrMalformed`) : **Genesis** : `author = subject`, `role = 3`, `person = 0`,
  `lamport = 0`, `nprev = nseen = nseen_listing = 0`. **Add** : `role` de 1 à 3. **SetRole** : `role` de 1 à 3,
  `person = 0`. **Remove** : `role = 0`, `person = 0`, `name` vide. **Suspend** et **Resume** : `author ≠ subject`,
  `role = 0`, `person = 0`, `name` vide. Toute op autre que la genèse : `root_url` vide, `nprev ≥ 1`, `lamport ≥ 1`.
  Sens : `role` est le rôle que l'op donne à `subject` (Add, SetRole) ; `person` regroupe les appareils d'une même
  personne et vaut zéro pour un appareil seul ; `prev` sont les parents causaux de l'op.
  `nkey` vaut la taille de clé de `sigalg` pour Genesis et Add (`hybrid.json#opv3-genesis-without-key`,
  `#opv3-add-without-key`, `#opv3-add-key-length`), 0 sinon (`#opv3-key-on-setrole`) ; `root_url` non vide hors
  genèse : refus (`#opv3-root-url-on-add`) ; un `kind` hors de 1 à 6 : refus (`#opv3-kind-7`). L'ancien rôle de la
  version 2 (`seen`, `seen_listing`, obligatoires pour une coupe, une suspension ou une sortie) passe à la version 3 :
  ces listes y sont toujours présentes, et vides quand l'émetteur n'a encore ni décision ni annonce : le décodeur les
  accepte ainsi pour tout `kind`. L'émetteur remplit `seen` selon SV-1 et SV-2 (§4.2).
- Tailles : un Add fait au plus 11 714 octets (nom de 128 octets, trois listes pleines, clé portée), environ 5,5 Kio à
  un parent ; une autre op au plus 9762 octets, environ 3,5 Kio à un parent ; une genèse 5442 octets plus son titre et
  sa racine. La borne de 16 384 octets (§16) laisse la place d'une clé et d'une signature plus grandes d'un `sigalg`
  futur.
- Décodage (§1.3) : `version`, puis `sigalg` ; 0 ou 1 : refus ; non attribué : l'op est ignorée sans sanction après le
  seul contrôle de la taille totale (`#opv3-sigalg-0`, `#opv3-sigalg-1`, `#opv3-sigalg-unknown`) ; puis les champs dans
  l'ordre, chaque longueur annoncée bornée par les octets restants avant toute allocation (`#opv3-nkey-huge`), aucun
  octet de trop (`#opv3-trailing`). Une op de version 1 ou 2 est refusée (`#op-v1-refused`).
- Empreinte : SHA-256 de l'encodage complet (§3.4) ; le `ProjectID` est l'empreinte de la genèse v3.

#### 4.11.2 Signature et clé liée

- Domaine `trust-op` (§3.5), `ctx = "inkwell/trust-op/v2"`, `M = ProjectID || op sans sig` ; la genèse est signée avec
  un `ProjectID` de 32 zéros, sous sa propre clé portée : `key || author` (`#opv3-genesis`).
- La **clé liée** d'un appareil `K` est la clé ML-DSA-65 que portent ses admissions debout (la genèse si `K` est le
  créateur, ses Add ; définition exacte au §4.11.3) ; toute autre op de `K` est signée sous `liée || K` (`#opv3-add`,
  `#opv3-add-wrong-author-key`).
  La moitié Ed25519 porte sur `M'`, jamais sur les octets v1 (`#opv3-ed25519-half-v1`).
- Pas de preuve de possession dans l'Add : la clé du nouvel appareil vient de sa demande au salon (§8.2), qui passe par
  un lien chiffré par l'échange hybride (§1.4.3) mais authentifié par Ed25519 ; PQ1e ne scelle que le ticket, de l'hôte
  vers celui qui rejoint, pas cette demande. L'admin qui admet répond de la clé comme du rôle. Une preuve signée par
  l'appareil n'ajouterait rien face à un faussaire d'Ed25519, qui la produirait sous sa propre clé ML-DSA ; la parade
  est d'authentifier l'hôte en post-quantique : PQ1d2 épingle SHA-256 de la clé ML-DSA de l'hôte dans le ticket v2, et
  PQ1f authentifie les liens (résiduel du §4.11.6 d'ici là).

#### 4.11.3 Règles (normatif)

Décidées sur l'op et ses ancêtres stockés, comme le stockage ci-dessous (même verdict partout) ; une op refusée n'est ni
stockée ni relayée, sans sanction (§6.1) :

- **R-0, hybride seulement.** Toute op d'une liste est une op v3 signée en composite (`sigalg` ≥ 2) ; une op v1 ou v2,
  même bien signée par un admin, est mal formée (`#op-v1-refused`, `#list-classical-refused` ; traitement au §4.11.5).
- **Clé liée** (définition normative). Pour un ensemble d'ops `S` et une clé d'identité `K`, `liée(S, K)` est la clé
  ML-DSA que portent les admissions de `K` dans `S` (sa genèse s'il est le créateur, ses Add) qui sont **debout dans
  `S`** (§4.9 règle 3 évaluée sur `S`) et qu'aucun Remove de `K` debout dans `S` ne suit ; si ces admissions portent
  toutes la même clé, c'est elle ; s'il n'y en a aucune, ou plusieurs différentes, `liée(S, K)` n'existe pas. Pour une
  op `o`, `S` est son passé causal ; pour la liste courante (attestations §4.12, vecteurs), `S` est la liste stockée.
- **K-1, sous la clé liée.** Une op autre que la genèse est vérifiée sous `liée(passé(o), auteur)` ; si elle n'existe
  pas, l'op est refusée (`#list-hybrid` : une op « de B » sous une autre clé ; `#list-conflicting-admissions` : une op de
  C qui voit deux admissions de C aux clés différentes). L'Add d'un admin retiré, qui n'est pas debout dans le passé de
  l'op, ne lie rien, et un admin retiré n'a plus de clé liée (`#list-removed-admin-binds-nothing`).
- **K-2, une clé par appareil.** Un Add de `K` qui porte une autre clé que `liée(passé(add), K)`, quand elle existe, est
  refusé ; avec la même clé, il est valable (`#list-one-key-per-device`). Un Remove de `K` debout efface la clé liée :
  `K` peut être admis de nouveau, sous le même PeerID, avec une nouvelle clé ML-DSA (`#list-readmitted-new-key`).
  Quand les admissions debout de `K` dans ce passé portent déjà des clés différentes (`liée` n'existe pas), tout Add de
  `K` est refusé jusqu'à un retrait debout de `K` : chacune de ces clés doit être celle que l'Add porte (modèle
  `alloy/KeyBinding.als`, `no boundIn[o.past, o.subject] - o.carried`).
- Un SetRole de `K` exige `liée(passé(op), K)` : aucun membre sans clé (`#list-hybrid`).
- Le reste du stockage (vérifié sur l'op et ses ancêtres seuls : parents connus, Lamport exact, auteur qui a reçu le rôle admin dans son passé
  causal : `#list-demoted-admin`, l'Add d'un admin rétrogradé est stocké, sans effet dans le pli) ; l'effet est le pli du §4.9, inchangé. Il n'y a ni liaison à part, ni gel, ni point de scellement.

#### 4.11.4 Machines à états

- **Projet** : une genèse v3, puis des ops v3. Aucun passage d'un état classique à un état hybride : il n'y en a pas.
- **Appareil** : il tire sa clé ML-DSA-65 une fois (PQ1d1), la garde à côté de sa clé Ed25519 et s'en sert dans tous ses
  projets. Il la donne dans sa demande au salon ; l'admin l'inscrit dans l'Add qui l'admet. Une invitation acceptée
  deux fois, par deux admins, porte la même clé, celle de la demande. Retiré, l'appareil peut revenir sous le même
  PeerID avec une nouvelle clé ML-DSA (K-2).
- **Admin** : il signe chaque op sous sa clé liée ; aucune décision ni aucune op préalable n'est requise.

#### 4.11.5 Erreurs et débit

- Sur le fil (ensemble 1 du SET, Welcome) : une op v1 ou v2, comme une op v3 mal formée (§4.11.1, `sigalg` 0 ou 1),
  est **mal formée** (§1.4.2, ligne de l'ère classique) : violation (§6.1), la connexion est fermée (aucun pair à jour
  n'en émet). `sigalg` non attribué : ignorée, comptée, dite (§1.4.2). Refusée au stockage (K-1,
  K-2, signature, auteur sans rôle) : ignorée sans sanction (§6.1). Sur le disque : une liste v1/v2 trouvée au
  chargement est mal formée (§1.4.2, ligne de l'ère classique) : refusée, rien n'est changé, et la personne n'a que
  l'erreur générique.
- Une op dont les parents manquent n'est gardée en attente (§6.1 : au plus deux périodes, dans la part du pair qui l'a
  livrée) qu'après vérification de sa signature sous `liée(liste courante, auteur)`, comme le §12 le veut et comme le
  fait `protocol/trust` aujourd'hui ; sans clé liée connue, ou si la signature ne vérifie pas, elle est jetée, pas
  gardée. Une fois ses parents là, elle est vérifiée de nouveau selon K-1, sur son passé.
- Coût : vérifier une op v3 coûte environ 160 µs (ADR 0048) ; une liste scellée (1024 ops, §16) environ 165 ms ; une
  implémentation **DEVRAIT** garder le verdict de chaque op sous son empreinte pour ne pas revérifier une liste rouverte.
  Les bornes de la liste (1024 ops, scellement) et du SET (§6.1) ne changent pas.

#### 4.11.6 Sécurité et confidentialité

- **Menace** : les écrivains pleinement byzantins du §17 (les admins en place sont de confiance), plus un **adversaire
  quantique** futur qui forge toute signature Ed25519 mais aucune ML-DSA-65.
- Toute op d'un appareil admis avec sa propre clé est de cet appareil, même face à lui (propriété `NoImpersonation`) :
  il forge la moitié Ed25519, jamais la moitié ML-DSA sous la clé liée ; aucune op classique n'est jamais stockée
  (`NoClassical`) ; une clé liée ne change pas tant que l'appareil n'est pas retiré (`OneKeyPerDevice`) ; un admin
  retiré ne lie rien (`RemovedAdminBindsNothing`).
- **Résiduels** ([ADR 0048]) : (1) un admin qui inscrit une clé que l'appareil ne détient pas (invitation erronée, ou
  demande au salon détournée par un adversaire qui casse le canal de l'invitation, résiduel du §8.4.6) laisse le
  détenteur de cette clé signer au nom de l'appareil jusqu'à son retrait (exploration `MisboundKeySigns`) ; (2) deux
  admissions concurrentes d'un appareil aux clés différentes rendent refusée toute op de lui qui les voit toutes deux
  (`ConflictRefused`) : l'appareil est retiré, puis invité de nouveau (le retrait efface sa clé liée, K-2,
  exploration `ReadmittedWithNewKey`) ; (3) l'authentification des liens, et donc de l'hôte du salon qui reçoit la clé
  d'un nouvel appareil, reste Ed25519 jusqu'à PQ1d2 (clé ML-DSA de l'hôte épinglée dans le ticket v2) et PQ1f ; les
  tuples d'auteur suivent leur propre tranche. PQ1f (§8.8) et PQ1d2b (§8.3, §8.9 : épingle, clé prise du lien, empreinte
  v2 dans le flux Ask) le referment ; ce qui en reste est au §8.9.6.
- **Confidentialité** : la clé ML-DSA-65 liée est publique comme la clé Ed25519 et relie, comme le PeerID déjà, les
  projets d'un même appareil. Rien ne sort du projet.

#### 4.11.7 Compatibilité et Welcome

- **Rupture** : une liste v1/v2 n'est plus lue. Un nœud qui en trouve une sur son disque, ou en reçoit une, la refuse et
  le dit (§4.11.5) ; §1.4.4 « Toujours lisible » ne vaut plus pour les versions 1 et 2 de l'op de membre (décision de
  l'utilisatrice, aucune version publiée ne se synchronise). La version 3 remplace les versions 1 et 2 **dans `core/2`**,
  sans capacité optionnelle (une règle de sécurité ne se négocie pas, §5.4) ni majeure nouvelle : aucune version
  publiée ne se synchronise, et PQ1b et PQ1e ont déjà coupé les nœuds anciens ; elle arrive avec PQ1d2, tous les
  appareils passant ensemble, sans décision `format`.
- **Welcome** (§8.2) : sa sémantique est vérifiable : la **liste entière**, genèse comprise, que l'appareil qui
  rejoint vérifie op par op. Il est livré sous `/inkwell/lobby/2.0.0`, op par op (chacune ≤ 16 Kio, vérifiée à la lecture, dans l'ordre causal), au
  plus 16 Mio de données d'ops en tout, hors les longueurs de cadrage : pire cas 1024 ops de 11 714 octets (12 Mo) ;
  cas courant (64 appareils, 200 ops) ≈ 1 Mo. Une op mal formée, de version ou de `sigalg` inconnus, ou refusée par
  R-0, K-1 ou K-2, **arrête** l'arrivée (jamais ignorée en silence), et l'appareil qui rejoint **DOIT** vérifier que son
  admission porte sa propre clé ML-DSA. Le format, la vérification, les délais et le budget d'octets qui tient lieu
  de débit IV-8 sont au §8.9 ; `Invitation.tla` modélise ce flux.

#### 4.11.8 Conformité

`hybrid.json` (`proposed` jusqu'aux codecs de PQ1d1 et PQ1d2) ; décodeurs `composite_signature` (`context` :
`public_hex` la clé composite, `ctx_hex`, `message_hex` ; entrée : la signature), `signature` (§3.3),
`trust_op_v3+verify` (`context` : `project_hex` et, sauf pour une genèse, `author_key_hex` : la clé liée de l'auteur, la
seule clé ML-DSA-65 de 1952 octets, pas la clé composite ;
`expect` : `hash_hex`, `project_id_hex`, `size`, `lamport`) et `trust_list` (`inputs_hex` : ops dans l'ordre causal ;
`context.project_hex` ; `expect.ops` : pour chaque op `stored` selon §4.1 et §4.11.3, au sens « détenue dans la liste
après cette entrée » (vrai pour une op nouvellement stockée comme pour la copie d'une op déjà détenue, même sur une liste
scellée) ; `expect.keys` : `key_sha256`, le
SHA-256 de `liée(liste stockée, K)` de chaque appareil nommé, ou `none`). Dans ces scénarios, seul le créateur retire,
toute op de rôle sur une autre clé vient d'une clé plus ancienne (l'exception de la règle 2 ne se présente pas), et
aucune coupe d'une autre clé autre qu'un retrait n'est concurrente à une op de son sujet, et aucune coupe de soi n'est
concurrente à une op de son auteur ni ne laisse la liste sans autre admin (les sorties ne s'y présentent pas) ;
« debout » s'y lit donc avec la règle 3(a) du §4.9 (parmi les ops de rôle sur l'auteur que l'op voit, seules comptent
celles qui sont debout dans l'ensemble plié et survivent à la règle 4 ; un retrait que l'op voit en relève) et la règle
3(b) pour les retraits (aucun Remove debout de l'auteur par une autre clé n'est concurrent à l'op). Hors de ce
périmètre, l'exécuteur de référence ne juge pas fidèlement ; seul un cycle d'ops de rôle (deux clés qui agissent
l'une sur l'autre) le fait échouer au lieu de juger. Les cas de l'annexe E de
[RFC 10073] viennent de `protocol/testdata/composite-rfc10073.json` (SHA-256
`9f7dac80f3a190ea5f09b39d3e980384d891bed1cc857cbf7f212e7e28ea684c`, extrait de rfc10073.txt, SHA-256
`f3c1a1e2499eec60c54a6334281b3341307214c41938230a65dbb711dafb43c0`). Graines de test ML-DSA-65 :
`SHA-256("inkwell/test/ml-dsa-65/" || nom)` ; clés Ed25519 : §21. Exécuteur de référence, écrit d'après ce texte et
indépendant du générateur : `protocol/cmd/vectors/hybrid_test.go` (`TestCompositeMatchesRFC10073`, `TestHybridVectors`
sur `hybrid.json` et `hybrid_seal.json`).
Les décodeurs de l'op v3, de l'attestation v2 et de la signature composite (PQ1d1, PQ1d2) sont fuzzés, les entrées de
ces vecteurs comprises dans leur corpus de départ, et leurs portes passent ces vecteurs en `enforce`.

#### 4.11.9 Modèle

[alloy/KeyBinding.als](alloy/KeyBinding.als) (portée 5, `mise run alloy`) : `NoImpersonation` (K-1, K-2, R-0 : toute op
stockée au nom d'un appareil admis avec sa clé est de lui, même face à un faussaire d'Ed25519), `NoClassical` (R-0),
`OneKeyPerDevice` (K-2), `RemovedAdminBindsNothing` (clé liée sur les seules admissions debout) ; explorations
`MisboundKeySigns`, `ConflictRefused` (les résiduels du §4.11.6), `ReadmittedWithNewKey` (retrait puis nouvelle clé) et
`HonestFlow`. Mutants (`scripts/alloy_check.py`, chacun pris) : K-1 retiré ; R-0 retiré (pris par `NoClassical` et par
`NoImpersonation`) ; K-2 retiré (pris par `OneKeyPerDevice`) ; clé liée sur toutes les admissions stockées (pris par
`RemovedAdminBindsNothing`).

### 4.12 Attestation, version 2 (*proposé*, bloc PQ1c, [ADR 0048])

```
attestation_v2 {
  version   u8      = 2
  sigalg    u8      §3.5 : 2, deuxième octet
  project   [32]    ProjectID
  signer    [32]    clé valide
  seq       u64     croissant par (doc, signer) (§6.2)
  doc       str16   identifiant de document, UTF-8, 1 à 256 octets
  nheads    u16     ≤ 64 ;  heads [32] × nheads, strictement croissantes
  sig       [3373]  domaine « attest » (ctx « inkwell/attest/v2 »), M = tout ce qui précède sig
}                    taille totale ≤ 8192 octets (5755 au plus avec sigalg 2)
```

Valable aux conditions du §4.3, et en plus : la signature vérifie sous `liée(liste stockée, signer)` (§4.11.3). Comme la liste, les attestations sont hybrides seulement : une attestation v1 est malformée (§1.4.2,
ligne de l'ère classique). `sigalg` y est le deuxième octet, comme dans toute version nouvelle (§3.5) : la mise en page ci-dessus le place
après `version` (`version u8 = 2 ; sigalg u8 ; project ; signer ; …`), la liste des champs restant celle-ci. Les décodeurs et les vecteurs (`attestation_v2+verify`) viennent
avec PQ1d2, avant toute émission ; elle suit §4.11.8 pour son émission.

Vecteurs : `attest_v2.json` (`proposed`, 17 cas, bloc PQ1d2a), décodeur `attestation_v2+verify` : entrée l'attestation ;
`context.project_hex`, le projet de la session ; `context.list_hex`, les ops v3 de la liste stockée dans l'ordre causal,
sur lesquelles se jugent `liée(liste stockée, signer)` et le rôle du §4.3. Dans ces cas, la liste est une seule chaîne
de son créateur : le pli du §4.9 s'y réduit à appliquer les ops dans l'ordre, et `doc` est supposé dans l'ensemble admis
(§4.10). Exécuteur de référence indépendant du générateur : `protocol/cmd/vectors/attestv2_test.go`
(`TestAttestationV2Vectors`). La taille totale (8192 octets) se contrôle avant tout autre champ, `sigalg` compris.

## 5. Session : `/inkwell/{control,repo,presence,large}/2.0.0`

### 5.1 Session, flux et préambule

- Une **session** est une connexion libp2p authentifiée entre deux membres. Un passage du
  relais au direct ouvre une **nouvelle** connexion, donc une nouvelle session ; l'ancienne
  se ferme (GOAWAY NO_ERROR) quand la nouvelle est Active. Il n'y a ni remplacement de flux
  ni ordre à préserver entre deux connexions.
- Dans une session, chaque pair ouvre vers l'autre des **flux unidirectionnels**, un par
  classe ; **la classe est l'identifiant de protocole libp2p** négocié par multistream-select
  (aucun octet de classe à nous) ; il n'écrit jamais sur un flux reçu et ne lit jamais un flux
  qu'il a ouvert (un octet reçu sur un flux ouvert est une violation).

| Classe | Identifiant de protocole | Préambule (premiers octets du flux) |
|---|---|---|
| CONTROL | `/inkwell/control/2.0.0` | aucun |
| REPO | `/inkwell/repo/2.0.0` | `gen u32` (génération ≥ 1, §7.3) |
| PRESENCE | `/inkwell/presence/2.0.0` | aucun |
| LARGE | `/inkwell/large/2.0.0` | `gen u32 ; id u32 ≥ 1 ; size u32` (65 537 ≤ size ≤ 4 194 304 = `r`, §10.6) |

- Tous les flux d'une session ont la majeure du flux CONTROL ; un flux d'une autre majeure est
  une violation. Les limites de nombre de flux par pair et par protocole sont celles du
  gestionnaire de ressources de libp2p (portées *protocol* et *peer*), réglé selon §16.

- **Au plus deux sessions par pair** à la fois, pendant un passage. **Départage
  déterministe** (les deux côtés calculent le même résultat, sans message de plus) : chaque
  HELLO porte `SESSION_NONCE` (`u64` aléatoire, §5.3) ; la **clé** d'une session est le couple
  (nonce envoyé par le pair de plus petit PeerID, nonce de l'autre). Entre deux sessions vers
  le même pair, on garde (1) une connexion directe plutôt qu'une connexion relayée (tous deux
  voient `/p2p-circuit` dans l'adresse), puis (2) la plus grande clé, puis (3) à clés égales
  (nonce réutilisé par un pair byzantin), la session Active la plus ancienne. Dès que la gardée est
  Active, l'autre ferme ses flux REPO, LARGE et PRESENCE puis la connexion (GOAWAY NO_ERROR).
  Deux connexions directes simultanées (DCUtR) se résolvent donc en une seule, la même des deux
  côtés. Les limites du gestionnaire de ressources sont réglées à **deux fois** celles d'une
  session (portées *peer* × *protocol*) ; la règle « un flux par classe » s'applique **par
  session**. Chaque session a aussi un identifiant local `session` (`u32`, croissant pour la
  vie du processus) qui accompagne la génération partout côté local (règle T, Annexe A).
- **Fenêtre de connexion** ([RFC 9000 §4.1]) : sur QUIC, tous les flux partagent le crédit de
  la connexion ; un flux non lu en retient jusqu'à sa fenêtre. Valeurs effectives avec
  go-libp2p v0.51.0 et quic-go v0.64.1 : fenêtres **initiales** 512 Kio (flux) et 768 Kio
  (connexion), qui grandissent avec le débit lu jusqu'aux **maximums** 10 Mio et 15 Mio ; quic-go
  garde toujours la fenêtre de connexion ≥ 1,5 × celle de tout flux. Règles :
  (a) CONTROL et PRESENCE sont **toujours lus** ;
  (b) **un seul flux de données peut rester non lu** : le flux REPO courant ; un flux LARGE
  n'est ouvert qu'après LARGE_REPLY (§7.2) et se lit aussitôt ;
  (c) au changement de génération, l'ancien flux REPO est **annulé** (STOP_SENDING) ; un flux
  LARGE entrant de l'ancienne génération n'est **pas** annulé : il est lu jusqu'au bout (il est
  déjà dans une réservation) et ses octets sont jetés, il ne retient donc jamais de crédit. Le
  crédit du REPO annulé ne revient **pas** aussitôt : il revient
  quand la taille finale est connue, c'est-à-dire à l'arrivée du RESET_STREAM (ou du FIN) du
  pair, qu'un pair honnête **DOIT** envoyer ([RFC 9000 §3.5]) — au moins un aller-retour
  ([RFC 9000 §4.5]). D'où : **au plus un flux annulé en attente** par session (un nouveau
  changement de génération attend sa fin ; la cadence est de toute façon ≥ 2 s) ; et si le
  RESET_STREAM n'arrive pas dans les **10 s**, le pair viole RFC 9000 : GOAWAY
  PROTOCOL_VIOLATION et fermeture de **cette** session ;
  (d) **la garantie** : hors de cet intervalle, un seul flux de données retient du crédit et
  le contrôle en trouve toujours (connexion ≥ 1,5 × flux) ; pendant l'intervalle entre une
  annulation et le RESET_STREAM du pair, l'ancien flux et le nouveau (s'il est déjà lu puis mis
  en pause) peuvent ensemble prendre tout le crédit, et le contrôle peut alors attendre
  **jusqu'à ce RESET_STREAM** : au plus un aller-retour avec un pair honnête, au plus 10 s
  avant la fermeture de la session d'un pair qui ne répond pas. Cela ne touche jamais une
  autre session. Une implémentation **DOIT** avoir `fenêtre maximale de connexion ≥
  fenêtre maximale de flux + fenêtre initiale de flux + 1 Mio` (vérifié au démarrage, porte
  P-QUIC). yamux n'a pas de fenêtre de connexion. Modèle : [tla/ConnCredit.tla](tla/ConnCredit.tla).
- Flux par pair, par session et par sens : **1 CONTROL**, **1 REPO** (plus, pendant au plus un tour de
  génération, l'ancien en cours de fermeture), **1 PRESENCE**, **au plus 1 LARGE non lu**
  (§7.2). Un flux de plus ou un `gen` hors règle est une violation, sauf le cas « ancien » du
  §7.3 (flux réinitialisé sans sanction) ; un identifiant inconnu est refusé par
  multistream-select (`na`).
- CONTROL, REPO et PRESENCE portent ensuite une suite de **trames** ; LARGE porte exactement
  `size` octets bruts puis la fin du flux.
- Un pair qui n'est pas membre mais que la fenêtre d'invitation laisse se connecter ne peut
  ouvrir que `/inkwell/lobby/2.0.0` ; tout autre flux de sa part est réinitialisé.

*Pourquoi un flux par classe.* Le transport donne déjà un crédit **par flux** ([RFC 9000
§4.1], fenêtre de yamux) : un receveur qui cesse de lire le flux REPO (sa webview est
lente) ne bloque ni le contrôle, ni la présence, ni les autres pairs, et le contrôle n'est
jamais derrière des données (même règle que [RFC 9113 §5.2.1], qui exempte du contrôle de
flux les trames autres que DATA). Réinitialiser un flux jette atomiquement tout ce qu'il
contenait encore ([RFC 9000 §3.5]) : c'est le mécanisme de changement de génération (§7.3).

### 5.2 Trames

```
trame { length u32 (1 ≤ length ≤ 98 304, compte type + corps) ; type u8 ; corps [length − 1] }
```

Le récepteur **DOIT** comparer `length` à la borne avant d'allouer
(`session.json#frame-too-large`). Deux plages de types (§1.4.2) : **critique** `0x01`–`0x3F`
(un type inconnu, réservé à une capacité non négociée, retiré, ou reçu sur un flux d'une autre
classe est une violation : `#frame-wrong-stream`, `#retired-type`) et **ignorable**
`0x40`–`0x7F` (un type inconnu est sauté et compté ; GREASE `0x4A`, `0x5A`, `0x6A`, `0x7A`).

| Type | Nom | Flux | Corps | Taille du corps |
|---|---|---|---|---|
| 0x01 | HELLO | CONTROL (la première, et une seule) | liste TLV (§5.3) | ≤ 1024 |
| 0x02 | GOAWAY | CONTROL | `code u8` (§20.3) | 1 |
| 0x03 | SET | CONTROL | anti-entropie d'un ensemble signé (§6.1) | ≤ 98 303 |
| 0x04 | ATTEST | CONTROL (commérage, réponses) ou REPO (avant ce qu'elle couvre) | `attestation_v2` (§4.12) | ≤ 8192 |
| 0x05 | REPO | REPO | message de la couche dépôt, CBOR (§9) | 1 à 65 536 |
| 0x06 | PRESENCE | PRESENCE | message `ephemeral`, CBOR (§9.5) | 1 à 2048 |
| 0x07 | LARGE | REPO | `id u32 ; size u32 ; flags u8 (bit 0 : indivisible ; autres bits 0) ; root [32] ; change [32] ; doc str8 (1–64)` : annonce un objet à cette place (§7.2) | 75 à 138 |
| 0x08 | — | — | retiré (ancien REPO_RESET), jamais réattribué | — |
| 0x09 | AUTHOR | REPO (avant ce qu'elle couvre) | `author_batch` (§4.7) | ≤ 98 303 |
| 0x0A | ATTEST_WANT | CONTROL | `doc str16` (1–64) : « envoie-moi tes attestations de ce document » (§6.2) | ≤ 66 |
| 0x0B | LARGE_REPLY | CONTROL | `gen u32 ; id u32 ; verdict u8` : 1 = « j'ai réservé la place, ouvre le flux LARGE `id` de la génération `gen` », 0 = « ne l'ouvre pas » (refus, ou modification indivisible que je tire par le vrac) (§7.2) | 9 |

### 5.3 HELLO

- Le flux CONTROL commence par une trame HELLO, et par une seule. Avant d'avoir lu le HELLO
  du pair, un récepteur n'accepte aucun autre flux de ce pair (ils attendent, non lus).
- Corps : une suite `id u16 || len u16 || valeur [len]`, identifiants **strictement
  croissants** (`session.json#hello-unsorted-tlv`). Un identifiant inconnu **pair** est ignoré
  (`#hello-unknown-tlv`, point d'extension du HELLO) ; un identifiant inconnu **impair** est
  « à comprendre » : GOAWAY UNSUPPORTED_CRITICAL (§1.4.2).

| id | Nom | Valeur | Règle |
|---|---|---|---|
| 0x0001 | PROJECT | `[32]` ProjectID | OBLIGATOIRE ; différent du nôtre → GOAWAY PROJECT_MISMATCH |
| 0x0002 | CAPS | `u16` × k, strictement croissants, k ≥ 1 | OBLIGATOIRE ; registre §20.2 |
| 0x0004 | VERSIONS | `u16` × k, majeures parlées, strictement croissantes | OBLIGATOIRE ; liaison de la négociation (§1.4.3) |
| 0x0008 | SESSION_NONCE | `u64` aléatoire, tiré à chaque connexion | OBLIGATOIRE ; départage des sessions (§5.1) |
| 0x?A?A | GREASE | quelconque | ignoré |

- Le HELLO **DOIT** arriver dans les 10 s suivant l'ouverture de la connexion ; sinon
  GOAWAY HELLO_TIMEOUT.

### 5.4 Capacités

- L'**ensemble effectif** est l'intersection des CAPS des deux HELLO. **`core/2` DOIT y
  figurer, sinon GOAWAY NO_COMMON_CAPABILITY** (`#hello-without-core`).
- `core/2` désigne **tout** ce que décrit cette spécification, y compris ce qui porte la
  sécurité byzantine : ops de membre v2, décisions, accusés, annonces, preuves, AUTHOR,
  pages d'historique, garde structurelle. **Une garantie de sécurité ne se négocie pas** :
  un pair qui n'en implémente qu'une partie ne peut pas annoncer `core/2`, et un récepteur
  ne désactive jamais une vérification parce que le pair « ne sait pas ». Cela ferme toute
  rétrogradation par un pair (un tiers ne peut de toute façon pas toucher au HELLO, qui
  passe dans une session authentifiée).
- Une capacité future (mineure, §1.4) ne peut ajouter que des fonctions **sans effet sur la
  sécurité** de ce qui existe ; un décodeur reçoit l'ensemble effectif en paramètre et c'est
  le seul endroit où une trame ou une version nouvelle devient acceptable.
- Un émetteur **DEVRAIT** ajouter à CAPS, et en TLV, une valeur GREASE tirée dans
  `{0x0A0A, 0x1A1A, …, 0xFAFA}` ([RFC 8701]) ; un récepteur **DOIT** l'ignorer.

### 5.5 Classes et fiabilité

| Classe | Flux, trames | Sémantique | Perte |
|---|---|---|---|
| contrôle | CONTROL : HELLO, GOAWAY | session | perte du flux = fin de session |
| état | CONTROL : SET, ATTEST, ATTEST_WANT | anti-entropie ; dernier gagne | **permise** : réparée par l'anti-entropie (§6.1) ou la réconciliation (§6.2) |
| dépôt | REPO : REPO, LARGE, AUTHOR, ATTEST ; flux LARGE | fiable, ordonnée, par génération | **interdite** : règle L (transport), règle H (receveur) |
| présence | PRESENCE | dernier gagne par `sessionId` | permise |

**Règle L (aucune perte silencieuse dans la classe dépôt).** Une perte **en transport** — flux
REPO ou LARGE réinitialisé, flux LARGE sans progrès — ou une demande de la webview **DOIT**
faire changer de génération (§7.3). La raison est l'état de synchronisation d'Automerge : un
message « envoyé » ne sera jamais renvoyé (`sentHashes`), donc une perte non dite est une
divergence durable. Toute perte d'un sens, qu'elle soit vue par l'émetteur ou par le receveur, **DOIT** terminer
l'époque de l'émetteur. Jusqu'à la session 2.0, la règle P-18 (§8.7.3) dit comment : qui voit une perte redémarre sa
propre session, et la poignée de main (§9.3) fait redémarrer l'autre côté. Un redémarrage du seul receveur fait donc
renvoyer l'émetteur **dans ce protocole**, parce que l'`arrive` du receveur fait vider à l'émetteur son état de
synchronisation (test `receiver-restart.test.ts`, sur les vrais adaptateurs) ; avec automerge-repo nu, sans cette
poignée de main, il ne fait rien renvoyer (test `restart-resends.test.ts`). Un refus dont la cause est un **droit
manquant** suit la même règle quand ce droit revient (§9.4, « Droit rendu »).

**Règle H (ce que le receveur ne garde pas, il le redemande).** Un message que le receveur a
bien reçu mais ne remet pas au `Repo` — refusé (admission, garde), non couvert ou sans tuple
d'auteur à l'expiration de son attente, document pas encore prêt et file d'attente pleine —
est un **refus** noté par (pair, document), **jamais** un changement de génération. Un refus pour couverture expirée (§9.4, étape 3) est
noté et déclenche aussitôt `history-request` au pair qui avait livré le message : la cause, une
attestation perdue, ne disparaît pas d'elle-même, personne ne la renvoie. Le refus reste noté
jusqu'à la réponse de ce pair (une page, terminale ou non) ; sans réponse, la demande est refaite
toutes les 60 s. Dans les autres cas, quand la
cause peut avoir disparu (nouvelle attestation ou nouveau tuple reçu, document prêt, file
vidée), et au plus une fois par (pair, document) et par 60 s, le receveur envoie
`history-request` (§9.6) avec ses têtes, d'abord au pair qui avait livré le message, puis, s'il
ne répond pas ou si la cause demeure, à un autre membre actif qui détient le document (à tour
de rôle) : celui-ci lui renvoie, en pages, **toute** modification hors du passé causal de ses
têtes, branches concurrentes comprises.
Ainsi un écrivain disparu ou byzantin qui atteste une tête fantôme coûte au plus une demande
par minute, sans boucle de générations entre pairs honnêtes ; et l'émetteur ne fait jamais de
règle L pour une file **locale** (§16.2).

### 5.6 Ordre

1. Les trames d'un flux sont traitées dans l'ordre d'émission ; aucun ordre n'existe entre
   deux flux.
2. Sur le flux REPO, ATTEST et AUTHOR précèdent le message qu'ils couvrent : le receveur a
   toujours la preuve avant les données. Le receveur traite une trame entièrement (vérifiée,
   enregistrée) avant la suivante du même flux.
3. Les messages REPO sont livrés dans l'ordre ; les messages LARGE aussi, entre eux. Un
   REPO lu **après** une annonce LARGE **PEUT** être livré avant le message LARGE (un gros
   transfert ne retarde pas la frappe) ; un récepteur **DOIT** le tolérer, ce qu'Automerge
   fait.

## 6. Classes d'état

### 6.1 SET : réplication des ensembles signés

Un seul mécanisme réplique les cinq ensembles d'objets signés, chacun **adressé par son
contenu** (SHA-256 de l'encodage) et **idempotent** :

| set | Ensemble | Objet | Structure | Bornes (§16) |
|---|---|---|---|---|
| 1 | membres | `op_v3` (§4.11 ; `op_v1`, `op_v2` refusés) | graphe (`prev`) | 1024 ops, scellé |
| 2 | décisions | `policy_op_v1` (§4.4) | graphe (`prev`) | 8192, scellé ; 1024 par auteur (PD-8) |
| 3 | accusés | `final_ack_v1` (§4.5) | plat | admins × entrées |
| 4 | annonces | `listing_op_v1` (§4.6) | graphe (chaîne par auteur) | Q* + 2 par auteur |
| 5 | preuves | `evidence_v1` (§4.8) | plat | 4 par clé |

```
set_msg  { set u8 ; kind u8 ; corps }
  kind 1 have    { n u16 ≤ 256 ; hash [32] × n }             frontière (sets à graphe)
  kind 2 objects { n u16 ≥ 1 ; n × ( len u16 ; objet [len] ) }
  kind 3 digest  { count u32 ; digest [32] }                  sets plats : SHA-256 des empreintes triées concaténées
```

- **Annonce.** À l'activation, puis toutes les 15 s, chaque pair envoie pour chaque set un
  `have` (sa frontière ; si elle dépasse 256 têtes, les 256 plus petites) ou un `digest`.
  Une liste scellée continue d'annoncer et de répondre (le scellement arrête seulement le
  stockage de nouvelles ops).
- **Réponse.** Un `have` reçu est répondu par les objets que le receveur détient hors du passé
  causal de cette frontière (têtes inconnues ignorées) ; un `digest` différent du sien, par
  tous les objets du set. Jamais par un `have` : aucun écho.
- **Lots, ordre causal, continuation.** La réponse est un **curseur** gardé par le pair qui
  répond : les objets sont émis dans l'ordre `≺` (lamport, auteur, empreinte ; parents
  d'abord, donc applicables dans l'ordre d'arrivée), en trames `objects` d'au plus 98 303
  octets, **à mesure que la file de sortie CONTROL du pair a de la place** ; rien n'est
  matérialisé d'avance (état : un curseur par (pair, set)). Un nouveau `have`/`digest` du
  même pair pour le même set **ne recommence pas** un curseur actif : il met seulement à jour
  le filtre (les objets désormais dans le passé de la nouvelle frontière sont sautés) et le
  curseur **reprend où il en était**, jusqu'à la fin de l'ensemble ; un lent ne peut donc pas
  affamer la fin. Un nouveau curseur ne démarre qu'une fois le précédent terminé, au plus **2
  par (pair, set) et par 15 s** (aucune amplification). Le curseur s'arrête à épuisement, à la
  sortie d'Actif, ou si le flux CONTROL tombe.
- **Achèvement.** Sans perte, une réponse amène le demandeur à l'ensemble du répondeur en un
  tour (le curseur parcourt un ensemble fini, borné §16). Avec pertes, chaque tour applique au
  moins le premier lot (parents d'abord), la frontière annoncée avance, et le tour suivant
  (15 s) ne renvoie que le reste : l'ensemble converge en un nombre fini de tours, scellé ou
  non.
- **Relais.** Un objet nouvellement stocké est envoyé (`objects`) aux autres pairs actifs.
- **Verdicts.** Un objet mal formé (§4) est une violation. Un objet bien formé mais refusé
  (parent inconnu, auteur non admin, liste scellée) est ignoré sans sanction ; un objet en
  attente de ses parents est gardé au plus deux périodes, dans la part du pair qui l'a livré
  (§10.6). Un objet déjà détenu (même empreinte), stocké ou en attente de ses parents, est
  ignoré, même sur une liste scellée : il n'est ni stocké de nouveau, ni compté dans la borne,
  ni relayé (`hybrid_seal.json#list-sealed` : une copie exacte avant la 1024e op distincte ne
  scelle pas la liste une op trop tôt, la 1025e op distincte est refusée).

### 6.2 ATTEST : attestations

- **Avant les données.** Un pair qui émet sur le flux REPO un message portant des têtes d'un
  document **DOIT** y faire précéder ce message de l'attestation de ces têtes s'il écrit, et
  des attestations qu'il détient pour les têtes qu'il relaie et que ce pair n'a pas encore
  reçues de lui dans cette génération.
- **Garde.** Par (document, signataire), le receveur garde un ensemble d'attestations
  valables, dans la part du signataire (§10.6) :
  *acceptation* — une attestation est gardée si elle apporte au moins une tête que l'ensemble
  n'a pas, sinon elle est ignorée ; *éviction* — tant que l'ensemble couvre plus de 256 têtes
  distinctes, on retire l'attestation de plus petit `seq` (les plus anciennes partent d'abord) ;
  *usage* — toutes celles qui restent comptent pour la couverture (§9.4). Toute tête encore
  dans l'ensemble de couverture d'un pair (même borne de 256) a donc son attestation, qu'un
  relais, même un appareil qui lit seulement, peut redonner. Une attestation nouvellement
  gardée est relayée aux autres pairs actifs sur CONTROL ; une ignorée ne l'est pas.
- **Signataire pas encore connu.** Une attestation bien signée dont le signataire n'est pas
  (encore) un écrivain de la liste est **gardée en attente**, comme un objet SET orphelin : au
  plus deux périodes, dans la part du pair qui l'a livrée, revérifiée à chaque changement de la
  liste ; elle n'est ni relayée ni comptée avant.
- **Activation.** À l'entrée en Actif, chaque pair envoie sur CONTROL la dernière attestation
  de chaque (document admis, signataire) qu'il garde.
- **Réconciliation (tirée par le receveur).** Quand la couverture (§9.4) attend une tête
  attestée pour un document, le receveur envoie `ATTEST_WANT(doc)` au pair qui a livré le
  message, puis toutes les 15 s tant que l'attente dure (au plus 30 s, puis règle H) ; au
  plus 64 documents demandés par pair et par 15 s. Le pair répond sur CONTROL par toutes les
  attestations qu'il garde pour `doc` ; il sert au plus 128 demandes par
  pair et par 15 s, deux fois ce qu'un pair honnête émet : les périodes de deux nœuds ne sont
  pas alignées, et une période du serveur en chevauche deux du demandeur ; au-delà il les ignore. Ainsi une attestation perdue revient en au plus
  15 s + un aller-retour, sans attendre une reconnexion, et sans trafic périodique quand rien
  ne manque.
- Une révocation ou une suspension rend caduques les attestations du signataire : le
  récepteur les oublie et la couverture cesse de les compter.

### 6.3 PRESENCE

Le flux PRESENCE porte des messages `ephemeral` (§9.5). Le Go ne les interprète pas. Il
est **toujours lu** : une file de 16 entrées par pair garde **la dernière** trame par
(pair, `sessionId`), la plus ancienne est jetée quand elle est pleine. Une PRESENCE ne
bloque rien et n'a pas de crédit sur le pont (Annexe A).

## 7. Classe dépôt

### 7.1 REPO

Un message de la couche dépôt de 1 à 65 536 octets voyage en ligne dans une trame REPO.
Jusqu'à `r` = 4 194 304 octets (la part fixe, §10.6), il voyage par un flux LARGE (§7.2).
Plus grand, il n'est qu'annoncé (avis) et le receveur redemande le document par pages d'au
plus `r` octets (§9.6) ; une modification qui ne tient pas seule dans une page est tirée par
le vrac (§8.1). Un avis ne franchit pas le pont : la webview envoie seulement `Advice` (Annexe A) ; le pont
plafonne un message à 67 108 797 octets (2^26 − 67).

### 7.2 Flux LARGE

1. L'émetteur écrit sur le flux REPO, à la place du message,
   `LARGE{id, size, flags, root, change, doc}` : `id` strictement croissant dans la
   génération, à partir de 1 ; `size` la taille de l'objet ; `root` = BLAKE3 (racine Bao) de ses
   octets ; `doc` son document. Le bit **indivisible** n'est posé que dans une réponse à
   `history-request` (§9.6) dont la page ne contiendrait qu'**une seule modification** et
   dont l'**encodage** (enveloppe CBOR comprise) dépasse `max` = `r` = 4 194 304 octets : l'objet est alors
   les octets bruts de la modification, et `change` son empreinte Automerge, couverte par le
   tuple d'auteur qui précède (§4.7) ; sinon `change` est nul (32 zéros,
   `#large-indivisible-no-change`). Une annonce indivisible de plus de 16 777 216 octets est une
   violation (la garde G1 interdit une telle modification, `#large-indivisible-too-big`) : un
   refus définitif, jamais redemandé.
   Une annonce **ordinaire** de plus de `r` octets n'est qu'un **avis** : `root` et `change`
   y sont nuls (32 zéros), l'émetteur l'annonce d'après la seule taille, sans faire passer les
   octets par le pont ni les garder (un message de synchronisation de 200 Mio n'a donc pas
   besoin de franchir le plafond de 64 Mio du pont, `#large-advice`) ; le receveur répond
   `verdict = 0` et redemande le document par pages (règle H). Après un avis, l'émetteur
   réinitialise l'état de synchronisation Automerge de ce (pair, document), comme pour un
   message remplacé (§7.4). Une annonce ordinaire ≤ `r`
   **DOIT** avoir un `root` non nul (`#large-ordinary-zero-root`). Seuls les objets ordinaires
   ≤ `r` passent par un flux LARGE.
2. Le receveur répond sur CONTROL par `LARGE_REPLY{gen, id, verdict}` (la génération lie la
   réponse : une réponse d'une génération passée ne correspond à rien et est ignorée) :
   - objet ordinaire de taille ≤ `r` (la part fixe, §10.6) : il est **toujours** admis ;
     `verdict = 1` ; l'émetteur ouvre alors seulement le flux `/inkwell/large/2.0.0` de
     préambule `(gen, id, size)`, y écrit les `size` octets et ferme son écriture ; le receveur
     le lit aussitôt dans sa réservation et vérifie `root`. Un flux LARGE ne reste donc jamais
     non lu (§5.1) ;
   - objet ordinaire plus grand que `r` (avis) : `verdict = 0` ; le receveur redemande le
     document par pages d'au plus `max = r` octets (§9.6) ;
   - objet **indivisible** : `verdict = 0`, et le receveur le **tire par le vrac** (§8.1), par
     `root`, chez l'annonceur ou chez tout autre membre qui le détient, en tranches Bao
     vérifiées, reprenables, mises en attente sur disque (§8.1, « Modifications
     indivisibles »).
   Sur `verdict = 0`, l'émetteur oublie le flux LARGE ; une modification indivisible reste
   servie par son index persistant (§8.1, « qui sert »). Un objet annoncé sans
   réponse depuis **10 min** est oublié, et l'état de synchronisation de ce (pair, document)
   réinitialisé (§7.4) ; avec des parts fixes, un receveur honnête répond toujours aussitôt.
   Un flux LARGE non demandé, ou dont le préambule ne correspond pas à la demande, est une
   violation (`#large-unannounced`).
3. Le message est livré quand exactement `size` octets ont été lus, que le flux est fini et que
   BLAKE3 donne `root` ; sinon violation.
4. Un émetteur a **au plus un flux LARGE non terminé** par pair ; l'annonce suivante attend.
5. Échec (flux réinitialisé par l'un ou l'autre, connexion perdue, **aucun progrès pendant
   60 s après `LARGE_REPLY`**) d'un flux LARGE **de l'époque courante** : le message est perdu,
   règle L. La fin, la réinitialisation ou l'échec d'un flux d'une époque **passée** n'est pas
   une perte (règle T : on l'ignore) ; en particulier, le pair qui applique la règle I
   réinitialise son LARGE sortant, et notre LARGE entrant de l'ancienne génération finit en
   RESET_STREAM sans rien déclencher. Le délai de 60 s sans progrès s'applique **aussi** à un
   LARGE d'une époque passée (il est alors réinitialisé et sa réservation libérée) : seule la
   règle L est omise ; un pair qui « goutte » un tel flux ne retient que sa propre part. Attendre sa réponse n'est jamais un échec ; la lenteur
   seule non plus ; rien n'est jamais repris pour faire de la place.

### 7.3 Générations

La synchronisation automerge-repo avec un pair vit dans une **génération** `g` (`u32`). Par
pair distant, chaque côté tient `gen` (0 au début de la session), `mode ∈ {Bas, Attente,
Synchro}` et `conf` (vrai si `gen` a été confirmée par le pair). Côté local, l'**époque** d'un
élément est le couple `(session, gen)` (§5.1) : deux sessions vers le même pair ne se
confondent jamais, même si leurs générations repartent de 0. La génération est **portée
par le préambule du flux `/inkwell/repo/2.0.0`** : tout ce qu'un flux transporte appartient à sa génération,
sans étiquette par trame. Le modèle [tla/RepoGen.tla](tla/RepoGen.tla) vérifie ces règles
(TLC, §21).

- **Règle I (engager).** Depuis Synchro, sur une perte (règle L) : en un seul pas de l'acteur
  du pair, `gen := gen + 1`, `mode := Attente`, `conf := faux`, réinitialiser le flux REPO
  sortant courant **et** tout flux LARGE sortant (ce qu'ils contenaient est jeté
  atomiquement par le transport), **annuler** (STOP_SENDING) le flux REPO entrant (un flux LARGE
  entrant de l'ancienne génération est lu jusqu'au bout et jeté, §5.1 c), ouvrir un nouveau flux
  REPO sortant de préambule `gen`, et dire à la webview que le pair part.
- **Règle B (activer).** Entrer en Actif (début de session, reprise après Restreint) est un
  engagement vers `gen + 1` si `conf`, sinon vers `max(gen, 1)` (une génération jamais
  confirmée est rouverte telle quelle, jamais dépassée).
- **Règle A (accepter un flux REPO entrant de génération h).**

| Condition | Action |
|---|---|
| `mode = Bas`, ou `h < gen` | réinitialiser ce flux, sans sanction (`#repo-stale`) |
| `h = gen`, `mode = Attente` | confirmation : lire ce flux ; `mode := Synchro`, `conf := vrai` ; la webview voit le pair revenir en génération `h` |
| `h = gen`, `mode = Synchro` | le pair a rouvert une génération non confirmée, qui n'a donc porté aucune donnée : ce flux remplace l'entrant courant |
| `h = gen + 1` | suivre : comme la règle I vers `h`, mais `mode := Synchro`, `conf := vrai`, et lire ce flux (`#repo-open-next`) |
| `h > gen + 1` | violation (`#repo-gen-jump`) : un pair honnête n'a jamais plus d'une génération d'avance |

- **Règle R (réessayer).** En Attente, si le pair réinitialise notre nouveau flux (il est Bas
  ou nous croit en retard), on rouvre un flux de la **même** génération après le délai de
  cadence ; un réessai ne change jamais `gen`.
- **Règle T (génération à chaque passage).** Elle vaut pour les éléments **et pour les
  événements** (fin, réinitialisation, échec d'un flux) : un événement d'une époque passée est
  ignoré. Tout élément de la classe dépôt (trame lue, objet
  LARGE, message du pont dans les deux sens) porte l'**époque** `(session, gen)` du flux d'où il
  vient ; à chaque passage asynchrone (file d'entrée, pont, livraison à la webview, envoi), un
  élément dont l'époque n'est pas l'époque courante en Synchro est jeté. L'annulation atomique des files
  (règle I) est l'obligation de libérer la mémoire ; la règle T est ce qui garantit qu'aucun
  ancien message n'entre dans la nouvelle génération, quel que soit l'entrelacement.
- **Barrière.** Sur un flux, aucune trame d'une génération ne précède son préambule ; aucune
  trame d'une génération dépassée n'est lue après l'acceptation d'un flux plus récent. La
  barrière est le préambule lui-même ; elle est vérifiable par le receveur.
- **Cadence.** Un pair **NE DOIT PAS** engager (règle I) ni réessayer (règle R) plus d'une
  fois par 2 s vers un même pair ; l'intervalle double à chaque nouvel engagement dans les
  10 min (jusqu'à 60 s). Les deux partagent ce seul compteur. Un flux qui **suit** (règle A,
  ligne 4) répond à un flux que nous avons ouvert et n'use pas de jeton. Le receveur compte
  donc : flux REPO entrants en 2 s ≤ 1 + nombre de flux REPO **que nous avons ouverts** dans
  les 2 s précédentes ; au-delà, GOAWAY OVERLOADED.
- **Règle W (épuisement).** `gen ≤ 2^32 − 1`. Si un pas devait dépasser cette valeur, le pair
  ferme la session (GOAWAY NO_ERROR) ; la suivante repart de 0. À la cadence ci-dessus, il
  faudrait plus de 270 ans de réinitialisations ininterrompues.
- **Ce que le modèle vérifie, et seulement cela** ([tla/](tla/README.md)). `RepoGen`, **exhaustif**
  sur `RepoGenSmall.cfg` (3 générations, 1 message par génération, 1 perte, 1 suspension, file
  de 1) : deux pairs, une seule session, flux non ordonnés entre eux, pertes locales, demandes
  de la webview, perte du flux entrant ou sortant, suspensions, livraisons asynchrones avec
  contrôle de génération — aucune violation entre pairs honnêtes ; `|gen_A − gen_B| ≤ 1` ;
  deux côtés en Synchro ont la même génération ; ce qu'un côté livre dans une génération est un
  préfixe sans trou de ce que l'autre y a envoyé ; à l'arrêt, tout ce qui a été envoyé a été
  livré ; avec un nombre fini de pertes et de suspensions, retour à une même génération. La
  livraison n'y attend pas de crédit du pont. `ConnCredit`, exhaustif : un sens d'une
  connexion QUIC, fenêtre de connexion partagée, REPO non lu, LARGE après LARGE_REPLY,
  changements de génération dont le crédit ne revient qu'au RESET_STREAM du pair, un seul flux
  annulé en attente, webview qui peut s'arrêter pour toujours — le contrôle passe toujours
  (après au plus le RESET_STREAM d'un pair honnête), ou la session d'un pair qui ne répond pas
  est fermée ; retirer LARGE_REPLY ou la fermeture à 10 s le casse. **Non modélisés,
  argumentés** : plus de deux pairs (les machines sont par pair), le passage entre deux
  sessions (époques distinctes), les crédits du pont (§10.7).

### 7.4 Émetteur : machine à états par pair

| État du flux REPO sortant | Entrées | Sorties |
|---|---|---|
| Aucun | activation (règle B) | Ouvert(g) |
| Ouvert(g) en Attente | flux du pair de génération g (règle A) → Synchro ; réinitialisé par le pair → Aucun puis règle R | — |
| Ouvert(g) en Synchro | messages de la webview de génération g, dans l'ordre : ATTEST et AUTHOR d'abord, puis REPO ou LARGE ; un LARGE à la fois | perte → règle I ; suspension → Aucun ; sortie d'Actif → Aucun |

**Rythme à la source** (aucune file locale ne déclenche la règle L) : un pair fait entrer les
documents en synchronisation avec un pair **progressivement** (au plus 64 dont le premier
message n'a pas encore reçu de réponse ; dans automerge-repo, par un `sharePolicy` qui répond
à mesure ; une place se libère à la réponse, à un `doc-unavailable`, au refus du document ou
après 60 s sans réponse) ; il garde **au plus un** message en attente de crédit par (pair, document) — un
nouveau message pour ce (pair, document) remplace l'ancien, et l'état de synchronisation
Automerge de ce seul (pair, document) est réinitialisé, ce que le protocole de synchronisation
d'Automerge tolère (l'état de synchronisation peut être perdu à tout moment ; il est même
éphémère ici, §9.3) ; aussitôt après, l'adaptateur demande à automerge-repo un nouveau
message pour ce (pair, document) (reprise de la synchronisation de ce document avec ce pair),
qui prend la place libérée. La limite de 16 Mio vaut pour la voie en ligne ; un message LARGE
attend seul dans la voie LARGE, quelle que soit sa taille (≤ 64 Mio). Un démarrage avec
10 000 documents et un pair lent ne produit donc ni débordement ni réinitialisation.

Flux LARGE sortant (le délai de 60 s sans progrès court seulement **après** LARGE_REPLY) :
`Annoncé → Demandé (LARGE_REPLY 1) → Écrit → Fini`, ou `Annoncé → Refusé (LARGE_REPLY 0)`
(une modification indivisible reste alors servie par le vrac, §8.1), ou `Réinitialisé` (règle I, sortie d'Actif,
réinitialisation par le pair, 60 s sans progrès) → règle L. L'objet est gardé, dans la part
du pair (§10.6), jusqu'à `Fini` ou `Réinitialisé`.

## 8. Vrac, salon et sonde de lien

### 8.1 `/inkwell/bulk/2.0.0` : blobs (*existant*, règles précisées ; accusé et cycle de vie des flux entrants : bloc PU1c)

Les blobs (fichiers joints, ADR 0023) peuvent venir de n'importe quel membre qui les détient :
on les vérifie contre leur empreinte. Un flux unidirectionnel par sens et par pair, trames
`u32 length` comme §5.2, `length ≤ 1 065 005`.

*Flux vrac entrants (règle P-14, bloc PU1c).* Plan :
[2026-11-17-pu1c-inbound-lifecycle.md](../plans/2026-11-17-pu1c-inbound-lifecycle.md). Le flux vrac suit les règles du
flux sync (§8.7) : le répondeur écrit l'accusé `0x01` (§8.7.2, P-4) avant toute trame, après avoir pris une **place**
dans l'ordre des flux vrac entrants de ce pair (deux places, toutes connexions et générations confondues, §8.7.3) ; un
flux sans place est **refusé pour capacité** (code `0x1002`, sans octet) ; l'ordre, le retrait et le cycle de vie sont
ceux de §8.7.3. L'ouvreur lit l'accusé avant sa première trame, dans les 15 s de l'ouverture ; un refus pour capacité
est réessayé comme pour sync (50 ms, doublé, 1 s au plus, dans les 15 s) ; tout autre refus, une violation ou la fin
du délai font échouer cet envoi : flux réinitialisé, **sans** `ClosePeer` ni événement, et l'envoi suivant ouvre un
nouveau flux. Sans accusé, l'ordre de deux flux d'un même pair (passage au direct, flux rouvert) ne se prouve pas :
deux traitements peuvent commencer dans n'importe quel ordre (modèle `InboundLifecycle`). `/inkwell/bulk/1.0.0`
n'est plus servi ni ouvert (bascule nette : aucune version publiée ne le parle).

Corps :

```
want    { kind u8 = 1 ; hash [32] ; offset u64 ; length u32 }   offset multiple de 16 384 ; length = 16 384 × k, 1 ≤ k ≤ 64
slice   { kind u8 = 2 ; hash [32] ; offset u64 ; length u32 ; bao [..] }   bao ≤ 1 064 960 octets
missing { kind u8 = 3 ; hash [32] }
busy    { kind u8 = 4 ; hash [32] ; retry_ms u32 ≤ 60 000 }
```

- **Bao** ([Bao], groupes de 2^4 blocs de 1 Kio = 16 Kio) : `bao` = taille totale du blob en
  `u64` **petit-boutiste**, puis, en préordre, les nœuds parents (64 octets : les deux valeurs
  de chaînage filles) du chemin qui mène à la plage, puis les octets des groupes de la plage ;
  il se vérifie contre le seul `hash` (`bulk.json#slice-final-group` : 8 + 64 + 4464 octets).
- **Dernier groupe.** Une demande est toujours en groupes entiers, même au-delà de la fin
  (`#want-final-group`). La réponse a `length` = la longueur demandée, ou moins **seulement si**
  `offset + length` = taille totale (`#slice-final-group`) ; une demande à la longueur exacte
  d'un dernier groupe partiel est mal formée (`#want-final-group-exact`).
- **Avant toute allocation**, le demandeur vérifie que la taille totale annoncée par `bao`
  égale la taille attendue (index du projet) et que `offset < taille` ; sinon faute
  (`#slice-size-mismatch`).
- **Appariement.** Au plus **une** demande en cours par (pair, hash) et au plus 2 par pair ;
  une réponse s'apparie par (pair, hash) ; un SLICE **DOIT** reprendre l'`offset` demandé et la
  `length` demandée, **sauf** pour la plage qui contient la fin du blob, où `length` = taille −
  `offset` (`#slice-final-group`). Un SLICE, MISSING ou BUSY sans demande en cours pour (pair, hash) est
  **non sollicité** : jeté sans vérifier Bao ; c'est une faute seulement si aucune demande de
  ce hash n'a été annulée (délai, génération, abandon) depuis 60 s (`#slice-unsolicited`).
  Demander plus de 2 à la fois est une violation.
- **Délais au progrès.** Une demande échoue si **aucun octet** de réponse n'est arrivé en
  30 s ; une réponse qui progresse n'échoue jamais. La taille des demandes s'adapte au débit
  mesuré du pair : de 64 Kio au départ, doublée quand une réponse arrive en moins de 2 s,
  divisée par deux au-delà de 8 s, entre 16 Kio et 1 Mio.
- **BUSY** : le serveur est à sa capacité pour ce pair ; le demandeur attend `retry_ms` et
  redemande. Cinq BUSY de suite sur la même plage comptent pour un échec ; un serveur envoie
  au plus 32 BUSY par pair et par minute, au-delà il se tait (et le délai au progrès joue).
- **Échecs et fautes.** Trois échecs sur une plage : on la demande à un autre détenteur.
  Une **faute** (Bao invalide, taille fausse, non sollicité fautif) compte contre le pair :
  3 fautes en 10 min, on ne l'interroge plus pendant 10 min. Une trame mal formée (décodage)
  est une **violation**, comme partout (§13).
- **Modifications indivisibles** (accord D1, [09-debate-D1](reviews/09-debate-D1.md)). Le même
  protocole sert une modification annoncée `LARGE` indivisible (§7.2), par son `root` :
  - **imputation** : tout ce qui n'est pas encore vérifié est imputé au **pair qui a fait
    l'annonce** (le livreur), toujours : le tuple d'auteur signe `change`, pas `root`, `size` ni
    `doc`, donc un relais peut associer un tuple honnête à une fausse racine ; c'est alors son
    emplacement à lui qu'il occupe (`repo.json#indivisible-tuple-false-root`). Le quota cumulé
    de l'**auteur** (N10) n'est crédité qu'**après** vérification de `change`. Il n'y a donc plus
    de principal provisoire ni de dépendance à l'étape 8 ;
  - **liaison** : le transfert est lié au document `doc`, à l'empreinte Automerge attendue
    `change`, à la taille `size` et à la racine `root` ; Bao vérifie chaque tranche contre
    `root` ; à la fin, l'empreinte Automerge des octets doit valoir `change`
    (`repo.json#indivisible-hash-mismatch`) et la longueur valoir `size`
    (`#indivisible-size-mismatch`) ; puis la modification passe la chaîne de réception normale
    (§9.4 : admission, couverture, auteur G12, garde) comme une page d'une seule modification,
    dont l'enveloppe CBOR est faite **localement** ;
  - **dédoublonnage** : une annonce d'un `root` déjà en cours de tirage **ajoute un détenteur**,
    jamais un second transfert ;
  - **qui sert** : l'annonceur, et tout membre qui détient la modification. Chacun tient un
    **index persistant** `root → (document, empreinte)` des modifications indivisibles qu'il a
    produites ou **vérifiées et admises** (jamais avant), et la sert tant que le document est
    admis ; une entrée est retirée quand le document n'est plus admis ou est purgé, ou quand la
    modification n'y est plus. **Borne** : `max` étant fixé à `r` (§9.6), une modification
    indivisible a une page singleton encodée de plus de 4 Mio, donc la modification elle-même
    fait plus de `r` moins l'enveloppe (≈ 4 Mio), et l'index a au plus une entrée par ≈ 4 Mio
    d'historique vérifié et stocké (`repo.json#page-route-*`, à `max = r`)
    (~70 octets par entrée), imputée au quota N10 de l'auteur avec sa modification ; aucune
    fenêtre de temps, ce qui couvre l'intervalle entre `LARGE_REPLY` et le premier WANT et un
    redémarrage. On la demande à l'annonceur d'abord, puis aux autres à tour de rôle ;
  - **attente sur disque** : les tranches reçues sont rangées sous le dossier de données du
    projet (§14, point 7), **par `root`**, avec la liste de ses détenteurs connus.
    **Emplacements.** Chez un receveur, chaque pair **connecté** (session Active) possède
    **un** emplacement de 16 Mio. Une entrée est **active** si et seulement si elle **occupe
    l'emplacement d'un pair connecté qui la détient** ; seules les entrées actives sont tirées.
    Une entrée dont tous les détenteurs connectés ont déjà leur emplacement pris est
    **inactive** et n'est pas tirée.
    **Attribution** (accord D2, [20-debate-D2](reviews/20-debate-D2.md)), toujours dans un
    emplacement **libre**, avec **réservation atomique** de la taille annoncée (≤ 16 Mio).
    Chaque entrée a un **rang d'attente** : l'ordre de sa première annonce chez ce receveur,
    persisté, conservé à travers les réannonces et les redémarrages. Une règle unique : **chaque
    fois qu'un emplacement devient libre ou disponible** (fin ou abandon du tirage, connexion du
    pair, redémarrage du receveur), il est réservé à l'entrée inactive **éligible** (que ce pair
    détient) **de plus petit rang**, avant toute nouvelle annonce ; s'il n'y en a pas, à la
    prochaine annonce de ce pair. Une annonce d'un `root` nouveau quand l'emplacement du pair est
    pris crée une entrée inactive, rangée en fin d'attente ; une annonce d'un `root` déjà connu
    (dédoublonnage) ajoute le détenteur, sans changer le rang. Quand le pair attribué se
    déconnecte ou est **retiré de la liste des membres**, l'entrée devient inactive (elle garde
    son rang) et suit la même règle chez ses autres détenteurs connectés ; un détenteur retiré
    de la liste des membres est **retiré de la liste des détenteurs**. Un tirage actif n'est
    **jamais** préempté. *(« Plus récemment avancée d'abord » au redémarrage, proposé par Fable,
    n'est pas retenu : une seule règle, l'ordre d'attente partout — à confirmer par les deux
    relecteurs.)*
    **Vivacité.** Hypothèse : l'entrée a au moins un détenteur **honnête, connecté et
    disponible**. Alors elle est tirée, et son attente est bornée par le nombre d'entrées de rang
    plus petit dans la file de ce détenteur, multiplié par la durée d'un transfert de 16 Mio à
    son débit ; un flux de nouvelles annonces ne passe jamais devant elle (scénario « R face à des
    annonces renouvelées », porte P-BYZ). Sans détenteur honnête connecté, aucune garantie n'est
    possible ; la règle H reste le recours.
    **Plafond global** : 1 Gio d'attente au total, entrées inactives comprises (pairs absents).
    Les entrées actives occupent au plus un emplacement par pair connecté, donc au plus
    64 × 16 Mio = 1 Gio ; pour réserver un emplacement, on retire d'abord les entrées finies ou
    plus voulues (document plus admis, modification obtenue autrement), puis les inactives **sans
    détenteur connecté**, de la moins récemment avancée à la plus récente, et seulement en dernier
    les inactives éligibles, **du plus grand rang au plus petit** (la plus ancienne en attente
    part la dernière) ; une entrée active n'est **jamais** retirée. Retirer une entrée inactive
    retire ses **octets**, jamais son rang d'attente (un enregistrement de ~100 octets, au plus 64
    par pair) : à son tour, elle repart de zéro, et la borne d'attente ci-dessus ne change pas.
    Une réservation dans l'emplacement d'un pair connecté réussit donc toujours, et ni 65
    membres successifs, ni un pair qui annonce plusieurs racines laissées par d'autres, ne
    dépassent le plafond (scénarios de la porte P-BYZ). Jamais sur un délai. Plusieurs relais
    peuvent faire tirer la même modification d'un même auteur chacun dans son emplacement (rien
    ne limite *par auteur réel* avant vérification), mais chacun reste borné par pair, et le
    dédoublonnage par `root` évite les copies d'une même racine ;
  - **plages doublées** : une plage en cours depuis plus de 30 s chez un détenteur **DOIT** être
    demandée aussi à un autre détenteur **connecté et membre**, s'il en existe un (la règle « une demande par (pair, hash) » vaut par
    pair) ; la première réponse complète gagne, les autres sont annulées. Un relais pressé qui
    annonce le premier une vraie racine puis « goutte » une plage ne retarde donc rien ;
  - **reprise** : l'état (groupes vérifiés) est persisté et repris après un redémarrage ou un
    changement de détenteur, comme les têtes de l'historique, sans limite de durée ;
  - **règle H non suspendue** : pendant un tirage pour le document D, le receveur peut
    toujours demander des pages de D à **d'autres** détenteurs ; un annonceur qui « goutte »
    ne retient donc que son propre emplacement, jamais l'accès du receveur à D ;
  - **ordonnancement** : les demandes sont servies et émises en DRR (§10.4) ; aucun quantum,
    aucune reprise pour lenteur ;
  - **échecs** : trois échecs sur une plage chez un détenteur → un autre détenteur ; plus aucun
    détenteur → règle H (le document est redemandé plus tard).
- **Service.** Un blob n'est servi que s'il est référencé par le projet, **ou** une modification
  indivisible **présente dans l'index du serveur** (ci-dessus), par son `root`, si elle appartient à un document admis et que
  le demandeur est un membre actif non suspendu ; sinon MISSING (`repo.json#indivisible-serve-unadmitted`) ;
  un blob de projet n'est servi que si le demandeur
  est un membre actif non suspendu ; sinon MISSING (indiscernable d'un blob absent). Chaque
  pair actif a une part réservée d'au moins une demande servie à la fois (§10.6), deux au plus.

### 8.2 Salon d'invitation : demandes et règles IV

Un inconnu invité parle à l'hôte sur `/inkwell/lobby/2.0.0` (§8.9) : un flux **bidirectionnel** qu'il ouvre, une trame
requête (≤ 4096 octets, lue en moins de 10 s), puis la réponse, que décrit le §8.9.1 ; le traitement côté hôte dure au
plus 3 min (il peut attendre une personne). Il n'y a aucun autre identifiant de salon : un appareil qui n'en offre pas
d'autre que `2.0.0` est servi, tout autre identifiant reçoit `na` de multistream-select.

```
requête  { kind u8 : 1 Hello | 2 Ask (name str8 ; key) | 3 Redeem (project [32] ; secret [16] ; name str8 ; key) }
réponse  { kind u8 : 1 Hello (machine str8 ; title str8 ; name str8)
                   | 2 Welcome (en-tête puis ops, §8.9.1)
                   | 3 Refused (reason u8, registre §20.7) }
```

- Hello et Ask d'un inconnu ne sont servis que pendant que l'hôte est visible ; Ask attend l'accord
  d'une personne. Redeem présente le secret d'un ticket ; l'hôte le compare **en temps constant**,
  ne l'accepte qu'une fois et avant expiration, puis signe l'ajout du nouvel appareil (règles
  IV-1 à IV-4 ci-dessous).
- Welcome porte la liste dans l'ordre d'application. Le nouvel appareil **DOIT** vérifier la
  chaîne depuis la genèse, chaque clé (§3.2), et que l'empreinte de la genèse est le
  `project` de son ticket. La racine est celle de la genèse, rien d'autre (§4.11.1).
- Un refus est volontairement grossier : ticket faux, utilisé, expiré ou d'un autre projet
  donnent toujours `1 Invalid`.

Les règles IV-1 à IV-9 (bloc IV1, [ADR 0046]) font de l'admission une opération qu'on peut
**rejouer** sans risque : la perte d'une réponse, d'un flux ou d'un circuit n'y laisse jamais un
appareil signé dehors, et une demande reçue finit par sa réponse. Modèles :
[tla/Invitation.tla](tla/Invitation.tla), et [tla/AskReason.tla](tla/AskReason.tla) pour la raison de fin d'un Ask
(IV-4) ; vecteurs : `invite.json` (`lobby_decide`, `lobby_retry`).

#### 8.2.1 Décision de l'hôte (IV-1 à IV-3)

« Membre » veut dire : rôle non nul au pli de la liste (§4.9, règle 5), suspendu ou non. La clé
du demandeur est celle que la connexion authentifie (§17) ; rien d'autre ne l'identifie.

- **IV-1 (secret).** Un Redeem n'ajoute un appareil que si son secret désigne un ticket **en
  cours** de l'hôte, pour ce `project`, avant son expiration ; un ticket admet **un seul**
  appareil. Hors IV-2, tout autre secret donne `1 Invalid` et ne change rien. Redeem est servi
  que l'hôte soit visible ou non.
- **IV-2 (une demande d'un membre ne change rien).** Un Redeem ou un Ask dont le demandeur est
  **déjà membre** **DOIT** recevoir un Welcome construit sur la liste actuelle, sans rien signer,
  quel que soit le secret présenté et que l'hôte soit visible ou non ; un Redeem ainsi servi
  dont le secret désigne un ticket en cours **consomme** ce ticket (il a servi : une invitation
  sert une fois, et la table bornée des tickets de l'hôte ne garde pas ceux qui ont servi) ; un
  refus ou une absence de réponse ne le touche pas. La clé d'idempotence de l'admission est donc la clé authentifiée de l'appareil, dont
  l'appartenance est durable (§14) : la reprise survit à l'expiration du ticket et au redémarrage
  de l'hôte. Ce Welcome tient toujours dans la borne du §8.9.1 (une liste de 1024 ops au plus, de
  16 Kio chacune, §16) : la taille ne se refuse jamais, son débit est borné par IV-8. Hello n'est pas concerné (servi seulement pendant la fenêtre « visible »).
- **IV-3 (une décision, dans l'ordre ; un refus ne change rien).** L'hôte décide les Redeem,
  les Ask d'un membre et les Ask acceptés **un à la fois** (un verrou d'admission pour toutes les
  demandes), en lisant
  l'état au moment où il décide, dans cet ordre, et s'arrête au premier échec :
  1. le demandeur est-il membre ? → IV-2 : Welcome de la liste actuelle ;
  2. Redeem : le ticket est-il en cours (IV-1) ? sinon `1 Invalid` ; Ask : une personne l'a-t-elle
     accepté ? sinon IV-4 ;
  3. signer et appliquer l'ajout (§4) ; un échec de signature, d'application ou d'écriture donne
     `4 Failed` ;
  4. consommer le ticket (Redeem), **dans la même étape** que l'ajout.

  Les étapes 3 et 4 se tiennent là où la liste change (ses changements y sont sérialisés) : juste
  avant de signer, l'hôte vérifie encore le délai `D_dec`. Un refus, à toute étape, laisse la liste
  et les tickets **exactement** comme avant. Une
  décision qui n'a pas signé dans `D_dec` = 10 s après la lecture de sa requête (Ask : après
  l'accord) ne signe plus et répond `4 Failed`. Une requête nouvelle d'un appareil **remplace**
  sa requête précédente qui attend le verrou d'admission et que l'hôte n'a pas encore commencé à
  décider : celle-ci finit sans réponse (flux réinitialisé) et ne signe jamais. Attendent ce
  verrou : un Redeem, l'Ask d'un membre (décidé sans demander à personne, IV-2) et un Ask qu'une
  personne a accepté ; l'Ask d'un inconnu n'y entre qu'à l'accord et, d'ici là, ne remplace rien.
  Un Ask d'un inconnu dont un Ask attend déjà la réponse d'une personne reçoit `3 Busy` (le
  premier finit par IV-4).

#### 8.2.2 Fin d'une demande Ask (IV-4)

- **IV-4.** Une demande Ask en attente finit par la première de ces causes, et l'hôte **DOIT** répondre la raison
  de cette cause, et nulle autre :
  - une personne l'accepte : décision IV-3 ;
  - une personne la refuse : `2 Declined` ;
  - `T_ask` = 120 s depuis sa lecture sans réponse : `6 NoAnswer` ;
  - la fin de la fenêtre « visible », d'elle-même ou fermée par une personne : `6 NoAnswer`, pour
    chaque demande en attente ;
  - la fin de son flux (réinitialisé, connexion fermée) : la demande est **retirée**, sans
    réponse ni signature, et disparaît de la liste que voit la personne.

  `Declined` dit qu'une personne a décidé ; `NoAnswer`, que personne n'a décidé (rien d'autre : l'appareil qui
  rejoint le déduisait déjà du temps passé à attendre). L'appareil qui rejoint **NE DOIT PAS** présenter un
  `NoAnswer` comme un refus, ni déduire la raison de sa propre horloge : la raison est celle du fil.
  Une réponse d'une personne à une demande finie est refusée localement ; elle ne signe rien.

  **Mémoire des refus.** Un appareil dont l'Ask a fini par le refus d'une personne ou par `T_ask` reçoit, pendant
  `T_ask` depuis cette fin, à tout nouvel Ask servi (pendant la fenêtre, comme tout Ask d'un inconnu), **la raison
  qu'il a reçue** (`2 Declined` après un refus, `6 NoAnswer` après `T_ask`) aussitôt, avant le compte des demandes en
  attente (`3 Busy`), sans qu'on redemande aux personnes : une réponse perdue ne fait pas reposer la question (IV-5
  reprend l'Ask). Un membre est servi avant la mémoire (IV-2, étape 1 de IV-3) : il reçoit le Welcome et **jamais**
  une raison retenue. La mémoire garde, par
  appareil, la raison de sa dernière fin retenue ; elle retient au plus 64 appareils, les plus anciens oubliés
  d'abord. La fin de la fenêtre n'est **jamais** retenue (personne n'a jugé l'appareil : son Ask à la fenêtre
  suivante attend de nouveau une personne), ni la fin d'un flux. Modèle :
  [tla/AskReason.tla](tla/AskReason.tla) (`ReasonIsCause`, `ReplayIsJudgement`, `MemoryIsLastJudgement`,
  `OldestForgottenFirst`, `NoReask`).

  **Côté de l'appareil qui rejoint (conseil, bloc PQ1d2c4d).** Un nouvel Ask au même hôte, moins de `T_ask` après la
  lecture d'un `Declined` ou d'un `NoAnswer`, peut recevoir la raison retenue sans qu'aucune personne ne le voie, et
  l'appareil qui rejoint ne le distingue pas d'une réponse nouvelle (mêmes octets ; il ne déduit pas la raison de son
  horloge). Une application peut donc attendre `T_ask` depuis cette lecture avant de proposer de redemander à cet
  hôte, et en dire l'heure : la mémoire de l'hôte court depuis la fin de l'Ask, qui précède la lecture, si bien qu'à
  cette heure l'hôte a oublié et la demande va de nouveau à une personne. Elle n'a pas à distinguer `T_ask` de la fin
  de la fenêtre (même raison) : attendre après une fin de fenêtre ne coûte au plus que `T_ask`.

#### 8.2.3 Côté de l'appareil qui rejoint (IV-5, IV-7)

- **IV-5 (reprise).** Quand un Redeem ou un Ask échoue **en transport** (flux réinitialisé, pas de
  réponse, connexion fermée), l'appareil qui rejoint se reconnecte à l'hôte (aux adresses du
  ticket, ou à celles de l'appareil vu sur le réseau local) et renvoie **la même requête**,
  après 2 s, puis 4 s, puis 8 s : 4 essais au plus, et un essai ne part que dans le **budget de
  départ** : Redeem 30 s, Ask `T_ask` + 30 s = 150 s, comptés depuis le **premier envoi** (la
  connexion avant le premier envoi n'est pas comptée). Chaque essai parti attend sa réponse
  jusqu'à **son propre délai**, de même valeur (30 s ou 150 s depuis son envoi), sauf échec de
  transport. Un `Refused`, une réponse mal formée ou qui ne se vérifie pas (§8.9.3), ou, pour un Ask, des mots de
  l'hôte différents de ceux que la personne a saisis (AV-1, §8.9.6), finissent la demande sans nouvel essai. Quand
  plus aucun essai n'est possible, la personne voit « connexion perdue ».
- **IV-7 (fenêtre de celui qui rejoint).** L'appareil qui rejoint laisse l'hôte, qui lui est
  inconnu, se connecter jusqu'à la **fin de sa demande** (Welcome vérifié, refus, délai, ou
  annulation par la personne), jamais pendant une durée fixe comptée avant elle. Le délai d'un
  essai couvre tout ce que l'hôte peut encore faire de sa requête : lecture en 10 s au plus
  (§8.9.1), puis `T_ask` (Ask) et `D_dec` : 10 + 120 + 10 = 140 s < 150 s, et 10 + 10 = 20 s < 30 s
  pour un Redeem. Un `Declined` ou un `NoAnswer` de l'hôte arrive donc toujours avant ce délai, et une décision
  commencée finit avant que l'appareil abandonne l'essai, tant que la réponse met moins de 10 s
  à arriver. Une réponse plus lente est, pour l'appareil, un échec de transport : il reprend
  (IV-5), ce que IV-2 rend sans effet.

#### 8.2.4 Connexions et débit (IV-6, IV-8)

- **IV-6.** Aucun appareil ne ferme, à la fin de sa fenêtre d'inconnus, la connexion d'un inconnu
  qui porte un **échange de salon en cours** (côté hôte : requête lue, réponse pas encore écrite ;
  côté de celui qui rejoint : requête envoyée, réponse pas encore lue). Il la ferme quand
  l'échange finit. L'échange reste borné : 3 min de traitement chez l'hôte, le délai IV-5 chez
  l'autre.
- **IV-8 (débit).** Un hôte ne sert à un appareil membre, parmi les Welcome que celui-ci redemande (IV-2), que ce que
  permet un **budget d'octets** par appareil : 16 Mio, puis 128 Kio/s de débit soutenu (§8.9.5) ; une requête que le
  budget ne couvre pas est réinitialisée sans réponse. Le Welcome d'une admission (celui qui suit la signature de
  l'ajout) n'est pas compté : il n'est donné qu'une fois par admission, et la première reprise d'un appareil dont ce
  Welcome s'est perdu, même aussitôt, doit avoir sa réponse. Un membre byzantin ne tire ainsi pas plus de 128 Kio/s de
  liste d'un hôte par le salon, plus un Welcome par admission qu'un admin a voulue.

#### 8.2.5 Machines à états

```
hôte, par requête :   lue ──► (Redeem, Ask d'un membre) décision IV-3 ──► Welcome | Refused
                       ├──► (Ask d'un inconnu retenu par la mémoire des refus, visible) ──► sa raison retenue
                       │
                       └──► (Ask d'un inconnu, visible) en attente ──► accord ──► décision IV-3
                                     │                        refus ──► Declined
                                     │                        T_ask, fin de fenêtre ──► NoAnswer
                                     └── fin du flux ──► retirée (sans réponse)
rejoint :  envoi ──► attente ──► Welcome vérifié ──► fini
                       │   └──► Refused / réponse fausse ──► fini (sans reprise)
                       └── échec de transport ──► reconnexion + renvoi (IV-5) ──► attente
                                                 └── plus d'essai possible ──► « connexion perdue »
```

#### 8.2.6 Sécurité, compatibilité (IV-9)

- **Rejeu.** Une requête rejouée par **le même** appareil est sans effet (IV-2) ; par un autre
  appareil, elle se heurte à IV-1 (`1 Invalid`, ticket consommé). Le flux de salon est chiffré et
  authentifié par la connexion (§17) : un tiers ne rejoue rien. Un membre ne gagne rien à IV-2 :
  la liste lui est déjà due par SET (§6.1), et IV-8 en borne le débit.
- **Résiduel.** Une admission signée dont l'appareil ne revient jamais (il abandonne, ou ne
  retrouve plus l'hôte avant son délai) laisse un membre qui ne s'est jamais connecté, que l'hôte
  avait accepté de faire entrer (ticket ou accord d'une personne). Aucun protocole à accusé ne
  supprime ce cas (la dernière réponse peut toujours se perdre) ; IV-5 et IV-7 le réduisent à une
  coupure qui dure plus que le délai. Un admin peut retirer ce membre (§4).
- **Racine.** Le Welcome ne porte que la racine de la genèse (§4.11.1) : faire énoncer par l'hôte
  une racine que la genèse n'a pas ajouterait une donnée non signée ; la racine signée relève du
  bloc TR1.
- **IV-9 (compatibilité).** Le salon n'a qu'un identifiant, `/inkwell/lobby/2.0.0` (§8.9.7). Un appareil qui ne le
  sert pas répond `na` : celui qui rejoint le dit (« l'hôte doit mettre inkwell à jour ») et ne réessaie pas. Un
  appareil dont le Welcome s'est perdu reprend par IV-5 et IV-2 sur n'importe quel hôte qui sert IV-2 ; devant un hôte
  qui ne le fait pas, il reçoit `1 Invalid` et la personne voit « invitation non valable ».

### 8.3 Ticket d'invitation

Un ticket est un secret : quiconque le détient peut rejoindre le projet une fois. Son texte fait au plus 1024 octets ;
à la lecture, la casse, les espaces et les retours à la ligne sont ignorés. Durée de vie : 15 min. Il n'existe qu'un
format, la version 2, qui va avec `/inkwell/lobby/2.0.0` (§8.9). Texte : `"inkwell2:"` suivi du base32 ([RFC 4648],
alphabet standard, sans `=`) de :

```
ticket_v2 { version u8 = 2 ; flags u8 (bit 0 : person présent, autres bits = 0) ; role u8 1–3 ;
            project [32] ; [person [32] si bit 0] ; secret [16] ; expires u64 (secondes Unix) ;
            host str8 (PeerID, clé valide §3.2) ; host_key_sha256 [32] ;
            naddr u8 ≤ 16 ; naddr × str8 (multiaddr sans « /p2p/<host> ») }
```

- `host_key_sha256` est le SHA-256 des 1952 octets de la clé ML-DSA-65 de l'hôte, celle qu'il prouve sur chaque lien
  (§8.8) et que portent ses admissions (§4.11.2). 32 octets nuls : refus. Tout octet en trop, ou un `version` autre que 2 après `"inkwell2:"`, est un refus.
- L'appareil qui rejoint **DOIT** donner cette épingle comme clé attendue de l'hôte (§8.8.3, règle 3 : `#lp-pin`) à
  **chaque** connexion qu'il ouvre vers lui, aux adresses du ticket comme à celles vues sur le réseau local ; une preuve
  sous une autre clé ferme la connexion avant tout flux de salon (§8.8.2), ce que IV-5 traite comme un échec de
  transport (nouvelle connexion, même requête). Il n'envoie donc sa requête, son secret et sa clé qu'au détenteur de la
  clé épinglée, au bout TLS de cette connexion.
- Un texte d'une autre version (préfixe `"inkwell1:"` compris) est mal formé (§1.4.2, ligne de l'ère classique) : refusé,
  sans message particulier ; il n'y a pas de repli vers un salon sans épingle.
- Vecteurs : `lobby2.json` (décodeur `ticket_v2`, §8.9.8).

### 8.4 Rendez-vous Wormhole, version 2 (*proposé*, bloc PQ1e, [ADR 0032])

Le texte du ticket (§8.3) peut voyager par un **code court** (`7-guitarist-revenge`), sur un
serveur de rendez-vous magic-wormhole ([Wormhole]). La version 2 garde l'authentification par le
code (SPAKE2) et y ajoute un **échange de clés hybride post-quantique** : le ticket est scellé
sous une clé X-Wing (ML-KEM-768 + X25519) que l'appareil qui rejoint vient de créer, **à
l'intérieur** du chiffrement de magic-wormhole, et la clé de ce scellé dépend aussi de la clé
SPAKE2 (HPKE en mode PSK). Quelqu'un qui enregistre l'échange aujourd'hui et casse demain SPAKE2
ou X25519 (calculateur quantique), puis retrouve le code par une recherche hors ligne, n'ouvre
toujours pas le ticket : il lui faudrait aussi casser ML-KEM-768 (« enregistrer maintenant,
déchiffrer plus tard »). Le texte collé (§8.3) ne change pas : il voyage par le canal de la
personne.

Rôles : l'**hôte** crée le code et scelle le ticket ; l'appareil **qui rejoint** tape le code et
ouvre le ticket. Ce canal ne transporte que ce qui suit (règle de l'[ADR 0032], amendée par
PQ1e : un ticket et la clé publique qui le protège). La version 1 (`inkwell.app/invite/v1`,
le ticket en clair dans le seul chiffrement de magic-wormhole) est **retirée** sans période de
coexistence (aucune version publiée ; rupture acceptée par l'utilisatrice, plan PQ1 §2).

#### 8.4.1 Couches et identifiants

| Couche | Ce qui est repris | Référence |
|---|---|---|
| serveur de rendez-vous | protocole du serveur de boîtes aux lettres de magic-wormhole, **tel quel** (`bind`, `allocate`, `claim`, `open`, `add`, `release`, `close` ; trames JSON sur WebSocket) ; client **à nous** (`internal/invite`), qui lit lui-même le WebSocket sous les bornes du §8.4.5 | [Wormhole] « server protocol » |
| transport vers le serveur | WebSocket sur TLS (`wss://`) ; par défaut `wss://relay.magic-wormhole.io/v1` (serveur public, TLS 1.3, vérifié le 2026-12-05 : il négocie X25519MLKEM768) ; un serveur configuré **DEVRAIT** être `wss://` ; `ws://` n'est permis que vers une adresse de bouclage (tests) ; le client **NE DOIT PAS** suivre une redirection de la poignée de main : toute réponse 3xx la termine (ErrRendezvous), sans seconde requête : le serveur de l'URL configurée et vérifiée est le seul serveur de rendez-vous contacté (un mandataire HTTP configuré sur l'appareil reste permis ; bloc RDV1) | [RFC 6455] §4.1 (suivre est laissé au client), WHATWG WebSockets (mode de redirection « error ») |
| clé du code | SPAKE2 symétrique de magic-wormhole, **tel que le calcule python-spake2 0.9** (la référence normative) : groupe Ed25519, mot de passe = le code entier (UTF-8), identité = `AppID` ; message `m` de 33 octets, `m[0] = 0x53` ; clé `K` de 32 octets ; **tout élément du groupe** (dans `m` comme dans la transcription d'où sort `K`) **DOIT** être encodé sur exactement 32 octets ([RFC 8032] §5.1.2, zéros de poids fort compris) | [Wormhole] « client protocol », python-spake2 0.9 ; vecteurs `protocol/testdata/spake2-python.json` (SHA-256 `8d829d87…61bf86a`) |
| messages chiffrés | phases de magic-wormhole, **telles quelles** : clé de phase `Kp(side, phase) = HKDF-SHA256(IKM = K, sel vide, info = "wormhole:phase:" ‖ SHA-256(side) ‖ SHA-256(phase), L = 32)` ([RFC 5869]) ; corps = hex minuscule de `nonce [24] ‖ secretbox_Kp(clair)` (XSalsa20-Poly1305 de NaCl, nonce aléatoire) | [Wormhole] « client protocol » |
| scellé du ticket | HPKE ([RFC 9180]) **mode PSK** (`0x01`), KEM `0x647A` MLKEM768-X25519 (« X-Wing »), KDF `0x0001` HKDF-SHA256, AEAD `0x0002` AES-256-GCM ; `psk = HKDF-SHA256(IKM = K, sel vide, info = "inkwell/invite/v2/psk", L = 32)`, `psk_id = "inkwell/invite/v2"` ; appel unique (numéro de séquence 0, `aad` vide) | [draft-ietf-hpke-pq-05], [X-Wing] (draft-connolly-cfrg-xwing-kem-11) |

- `AppID = "inkwell.app/invite/v2"` (registre §20.9) : le serveur range les codes par `AppID`, un
  appareil de la version 1 ne rencontre donc jamais un code de la version 2.
- Code : `^[0-9]+(-[a-z]+){3}$`, ≤ 64 caractères ; le numéro (*nameplate*) est celui que le serveur
  alloue, suivi de **trois mots** de la liste PGP de magic-wormhole, `protocol/invite/pgp-words.txt`
  (SHA-256 `cacd83bea851532c0fed1202da82620791f2e08c858cb5c56ab61d449befa404` ; 256 lignes
  « octet en hexadécimal, mot pair, mot impair ») : premier et troisième mots dans la colonne
  **impaire**, deuxième dans la colonne **paire**, chacun d'un octet tiré au hasard (comme
  magic-wormhole et wormhole-william) ; décision D8 du plan PQ1, 2026-12-05 : un Redeem admet un appareil sans accord
  d'une personne, la chance de deviner le code est donc une borne de sécurité). L'hôte **DOIT**
  produire trois mots ; celui qui rejoint **DOIT** refuser, avant tout échange, un code d'une autre
  forme (mal formé). L'hôte **NE DOIT PAS** faire de code d'un *nameplate* alloué dont un code peut
  sortir de cette forme : il **DOIT** refuser, avant de le réclamer (`claim`), un *nameplate* qui
  n'est pas de 1 à 30 chiffres ASCII, et l'échange finit en ErrRendezvous (bloc RDV2). La borne
  se déduit de la liste : 64, moins les trois tirets, moins le plus long mot de chaque colonne
  (impair, pair, impair : 11, 9 et 11 lettres pour la liste publiée), soit 30 ; une liste aux mots
  plus longs l'abaisse d'autant. Un code sert **une fois** : toute
  issue de l'échange (réussite, erreur, mauvais code, délai) le consomme.
- `side` : exactement `^[0-9a-f]{10}$` (5 octets aléatoires en hexadécimal minuscule), un par
  appareil et par échange, comme magic-wormhole ; le serveur l'attache à chaque message.
- **Le côté du pair** est celui du premier message `pake` **valide** (§8.4.2) venu d'un `side`
  bien formé autre que le sien ; il ne change plus ensuite. Choix délibéré : attendre un message
  authentifié (`version`) avant de fixer le pair obligerait à finir SPAKE2 avec plusieurs
  candidats, donc à donner **plusieurs** essais de code par échange ; fixer le pair au premier
  `pake` valide garde un seul essai, au prix d'un résiduel de déni de service (§8.4.6). Un message d'un `side` mal formé, d'un
  autre côté que ce pair (troisième client), ou du côté propre (écho du serveur) est **ignoré**.
- Une phase non numérique autre que `pake` et `version` est **ignorée** (règle de magic-wormhole).
- Ignorer n'est pas oublier : **chaque** message de boîte reçu d'un autre `side` que le sien
  (pair, troisième client, `side` mal formé, phase ignorée, message rejoué à l'identique) compte
  dans la borne de 8 messages par échange (§8.4.5).

#### 8.4.2 Messages

Le serveur relaie des **corps** (chaînes) par phase. Corps des phases d'inkwell :

```
pake        corps = hex(JSON {"pake_v1": hex(m)})            m : message SPAKE2, 33 octets (non chiffré)
version     corps = hex(nonce [24] ‖ secretbox_Kp(side,"version")(V))
"0", "1"    corps = hex(nonce [24] ‖ secretbox_Kp(side,phase)(M))

V  JSON UTF-8, ≤ 1024 octets : {"app_versions": {"inkwell-invite": 2}}
M  { tag u8 :
       0x01 Key     (rejoint → hôte, phase "0") : pk [1216]
       0x02 Sealed  (hôte → rejoint, phase "0") : enc [1120] ‖ ct [1024 + 16]
       0x03 Done    (rejoint → hôte, phase "1") : rien
       0x04 Abort   (hôte : phase "0" ; rejoint : phase "1") : reason u8
                     (1 Update : version incompatible ; 2 Invalid : message chiffré sous K mais faux) }
```

- **`pake`** : le corps est de l'hexadécimal minuscule d'un objet JSON dont le membre `pake_v1`
  est une chaîne d'hexadécimal minuscule ; les autres membres sont ignorés. `m` **DOIT** faire
  33 octets, avec `m[0] = 0x53` (SPAKE2 symétrique), et **DOIT** différer du `m` que l'appareil a
  lui-même envoyé (un serveur qui renvoie notre message ne passe pas pour le pair), et `m[1:]`
  **DOIT** se décoder en point d'Ed25519 ([RFC 8032] §5.1.3). Sinon : mal formé.
- **`pk`** : clé publique X-Wing sérialisée : `pk_M [1184] ‖ pk_X [32]`. Celui qui rejoint
  **DOIT** en créer une neuve à chaque code (graine de 32 octets d'un générateur sûr, développée
  selon X-Wing §5.2), **NE DOIT PAS** la réutiliser et l'efface à la fin de l'échange. L'hôte
  **DOIT** refuser une clé dont `pk_M` échoue au contrôle de FIPS 203 §7.2 (coefficient ≥ q), dont
  `pk_X`, lu en petit-boutiste sur ses 256 bits, est ≥ p = 2^255 − 19 (forme non canonique, bit 255
  compris), ou dont l'échange X25519 donne un secret nul (points d'ordre petit).
- **`enc ‖ ct`** : `enc = ct_M [1088] ‖ ct_X [32]` (X-Wing), `ct` = AES-256-GCM du **clair
  bourré** : le texte du ticket exactement tel que §8.3 le produit (`"inkwell2:"`, dont l'épingle voyage ainsi avec lui,
  et base32, sans espace, 10 à 1024 octets), suivi d'octets `0x00` jusqu'à
  **1024 octets**. Sealed fait donc
  **toujours** 1 + 1120 + 1024 + 16 = 2161 octets (sa taille ne dit plus rien du ticket) ; Key fait
  exactement 1217 octets, Done 1, Abort 2. À l'ouverture, le texte est ce qui précède le premier
  `0x00` (ou les 1024 octets) ; il **DOIT** faire au moins 10 octets, et tout octet après lui
  **DOIT** être `0x00` ; sinon : mal formé.
- **`info`** d'HPKE = `"inkwell/invite/v2" ‖ 0x00 ‖ T` (50 octets), où `T` est la **transcription** :

```
T = SHA-256( "inkwell/invite/v2/transcript" ‖ 0x00 ‖ lp(AppID) ‖ lp(nameplate)
             ‖ lp(side_hôte) ‖ lp(side_rejoint) ‖ lp(m_hôte) ‖ lp(m_rejoint) ‖ lp(pk) )
lp(x) = u16 (big-endian) |x| ‖ x
```

  L'ordre des champs suit les **rôles**, jamais l'ordre d'arrivée ; `nameplate` est la partie
  numérique du code (ASCII) ; `m_*` sont les 33 octets SPAKE2 bruts. `T` lie le scellé à cet
  échange-ci : le scellé d'un autre échange, ou fait pour une autre clé, ne s'ouvre pas.
- **PSK** : la clé d'HPKE dépend à la fois du secret X-Wing et de `K` (par la PSK) : casser X-Wing
  sans `K`, ou retrouver `K` sans casser X-Wing, ne donne pas la clé du scellé (défense en
  profondeur, en plus de l'emboîtement sous `Kp`).
- **`V`** : objet JSON ([RFC 8259]) ; `app_versions` **DOIT** être un objet et y porter
  `"inkwell-invite"` dont la valeur est le **nombre entier 2 sous sa forme canonique**, c'est-à-dire
  le lexème JSON `2` exactement (`2.0`, `2e0`, `"2"`, `1`, `3` ne le sont pas). Un `V` sans ce
  membre, ou avec une autre valeur (le client de magic-wormhole envoie `{"app_versions": {}}`), donne
  **Update**. Tout autre membre, à l'un ou l'autre niveau, est ignoré (§1.4.2). Un `V` qui n'est pas
  du JSON valide, dépasse 1024 octets, n'est pas un objet, a un `app_versions` qui n'est pas un objet
  ou répète un nom de membre est **mal formé**.
- Décodage strict (§1.3) : un `M` dont le `tag` n'est pas celui attendu à cette phase et de ce
  côté, ou dont la longueur n'est pas exactement celle de son `tag`, ou une raison d'Abort hors
  {1, 2}, est **mal formé**. Un message est décodé **après** son ouverture : un corps qui n'est
  pas de l'hexadécimal minuscule de longueur paire, plus court que 24 + 16 octets, ou plus long
  que sa borne (§8.4.5), est refusé avant toute ouverture.

#### 8.4.3 Déroulement et machines à états

```
hôte                                              rejoint
allocate, claim, open ; pake(m_h) ──────────────► (attend le code tapé)
                                                  claim, open ; pake(m_r)
  ◄────────────────────────────────────────────── aussitôt K : version(V_r) ; "0" Key(pk)
K ; version(V_h)  ─────────────────────────────►  K
vérifie V_r ; lit "0" Key ; scelle ──── "0" Sealed ► vérifie V_h ; ouvre ; lit le ticket (§8.3)
fini (« reçu ») ◄──────────────────────────────── "1" Done ; fermé
```

- **Hôte** : `attente-pake` → (pake reçu : `K`, envoie `version`) → `attente-version` → (V ouvert
  et compatible) → `attente-clé` → (Key valide : scelle, envoie Sealed) → `attente-fin` → (Done)
  → **reçu**. L'hôte **NE DOIT PAS** sceller avant d'avoir ouvert et accepté `V_r`. Chaque flèche ne
  part que dans cet ordre ; un message de phase numérique arrivé avant son tour est gardé (au plus
  un par phase) et lu à son tour.
- **Rejoint** : `attente-pake` → (pake reçu : `K`) → envoie **aussitôt** `version` puis Key (il
  **DOIT** les envoyer sans attendre `V_h`) → `attente-version` → (V ouvert et compatible) →
  `attente-scellé` → (Sealed ouvert, ticket lu) → envoie Done → **fini**.
- **Minuteries de l'hôte** (`T_pair` = 30 s) : après le `pake` du pair, l'hôte **DOIT** avoir reçu
  `V_r` et Key en `T_pair` ; après l'envoi de Sealed, Done ou Abort en `T_pair`. Sinon il ferme
  (`errory`), sans Abort après Sealed, et l'offre finit en ErrPeerSilent : un pair qui a fait
  `pake` puis se tait (un essai de code, ou un appareil coupé) ne retient pas l'offre jusqu'à
  l'expiration du ticket.
- **Après Sealed, l'hôte n'envoie plus rien** : aucune phase `"1"` de l'hôte n'existe, et l'hôte
  n'envoie jamais d'Abort après Sealed. Toute issue autre que Done (Abort du pair, message mal
  formé, délai, coupure) le fait fermer avec l'humeur `errory`, et l'offre finit en erreur
  (ErrNeedsUpdate, ErrMalformed ou ErrPeerSilent) ; le ticket reste en cours chez l'hôte jusqu'à son
  expiration ou son usage (§8.2) : l'hôte ne sait pas si celui qui rejoint l'a lu.
- Chaque appareil ferme la boîte (`close`) avec l'humeur de magic-wormhole : `happy` à la
  réussite, `scary` si `version` ne s'ouvre pas (mauvais code ou serveur qui altère), `errory`
  sinon. Avant de fermer pour une autre cause que `scary`, et seulement avant que l'hôte ait envoyé
  Sealed, l'appareil envoie un Abort à sa phase suivante (hôte : `"0"` ; rejoint : `"1"`) :
  **Update** s'il a vu une version incompatible, **Invalid** pour un message mal formé ou qui ne
  s'ouvre pas sous HPKE. Celui qui rejoint envoie son Abort en `"1"` même après Sealed, mais seulement
  une fois sa version et sa Key envoyées (avant, il ferme sans rien envoyer). Un appareil qui **reçoit** un Abort
  ferme sans rien envoyer.
- **Autres minuteries** : l'hôte obtient son code en 8 s (sinon « le serveur des codes ne répond
  pas ») ; l'offre vit jusqu'à l'expiration du ticket (15 min), son retrait par la personne, ou
  `T_pair` ; celui qui rejoint abandonne 30 s après avoir tapé le code. Ni l'un ni l'autre ne
  réessaie un échange : un code sert une fois, un nouvel essai demande un nouveau code.
- **Reconnexion** au serveur : non prévue ; une coupure finit l'échange en erreur (le code est
  perdu, on en demande un nouveau).
- **Envois croisés** : les deux appareils envoient `pake` sans s'attendre ; celui qui rejoint
  envoie `version` et Key dès `K` connue ; aucune autre course n'existe (chaque phase numérique a
  un seul émetteur).

#### 8.4.4 Erreurs

| Situation | Hôte | Rejoint |
|---|---|---|
| trame du serveur au-delà d'une borne du §8.4.5 (taille, nombre, octets), ou JSON du serveur mal formé | ferme le WebSocket ; ErrRendezvous | ferme le WebSocket ; ErrRendezvous |
| réponse 3xx à la poignée de main (redirection, §8.4.1), avec ou sans `Location` | aucune seconde requête ; ErrRendezvous | aucune seconde requête ; ErrRendezvous |
| *nameplate* alloué qui n'est pas de 1 à 30 chiffres ASCII (§8.4.1) | ni `claim` ni code ; ErrRendezvous (ErrMalformed dans la chaîne) | — |
| corps `pake` mal formé (pas de l'hexadécimal minuscule, pas un objet JSON à un membre `pake_v1` chaîne hexadécimale minuscule, `m` autre que 33 octets, `m[0] ≠ 0x53`, `m` égal au sien, ou `m[1:]` qui ne se décode pas en point d'Ed25519) d'un `side` bien formé, avant que le pair soit fixé : ignoré (et compté) ; après : aucune clé, donc aucun Abort | `errory` ; ErrMalformed | `errory` ; ErrMalformed |
| `version` ne s'ouvre pas (mauvais code, ou serveur qui altère) | `scary` ; « mauvais code » (ErrWrongCode) | `scary` ; « mauvais code » (ErrWrongCode) |
| corps de phase `"0"` ou `"1"` du pair qui ne s'ouvre pas sous `Kp` (alors que `version` s'est ouvert) | Abort Invalid (avant Sealed seulement ; après Sealed : `errory` sans rien envoyer) ; ErrMalformed | Abort Invalid ; ErrMalformed |
| version incompatible (v1, ou autre) | Abort Update ; « mettez à jour » (ErrNeedsUpdate) | Abort Update ; « mettez à jour » (ErrNeedsUpdate) |
| corps ou `M` mal formé, phase en double avec un autre corps, phase numérique au-delà de celles du §8.4.2, plus de 8 messages | Abort Invalid (avant Sealed seulement) ; ErrMalformed | Abort Invalid ; ErrMalformed |
| Key refusée (§8.4.2 : contrôle de FIPS 203 §7.2, `pk_X` ≥ p, secret X25519 nul) | Abort Invalid ; ErrMalformed ; rien n'est scellé | — |
| Sealed qui ne s'ouvre pas sous HPKE (clé, `enc`, `ct`, `T` ou PSK différents) | — | Abort Invalid ; ErrSealedTicket ; aucun ticket rendu |
| ticket ouvert mais bourrage ou texte refusés (§8.2, §8.3) | — | Abort Invalid ; ErrMalformed |
| Abort reçu | Update : ErrNeedsUpdate ; Invalid : ErrMalformed | idem |
| `T_pair` écoulé (§8.4.3) | `errory`, sans Abort après Sealed ; ErrPeerSilent | — |
| délai de celui qui rejoint (30 s), coupure | — | fin sans ticket |

- Un message rejoué (même côté, même phase, **même** corps) est ignoré (et compté) ; le même côté
  et la même phase avec un **autre** corps est mal formé.
- Le texte d'une ErrRendezvous est celui du client seul : l'étape (poignée de main, lecture,
  écriture) et une classe d'une liste close, tirée du **type** de l'erreur et jamais de son texte
  (nom introuvable, connexion refusée, certificat refusé, délai dépassé, refus de la poignée de
  main, fin du contexte, trame trop grande, sinon « échec »), un statut HTTP ou un code de
  fermeture écrits comme nombres ; il **NE DOIT** citer **aucun** octet choisi par le serveur
  (en-têtes de la poignée de main, `Location`, corps, raison d'une trame de fermeture, texte d'une
  trame `error`, noms d'un certificat), ni dans le texte ni dans la chaîne d'erreurs qu'il
  enveloppe : ce texte va aux journaux ([CWE-117]) et le serveur n'est pas de confiance (§8.4.6).
  De même, le texte d'une ErrMalformed de l'échange ne cite aucun octet choisi par le serveur ou
  par le pair (le nom d'un membre JSON répété, par exemple), sinon comme un nombre borné que le
  client écrit lui-même (une longueur, un indice, la valeur d'un octet) ; une valeur recopiée de
  l'entrée (un nom de membre, une phase, de quelque longueur qu'elle soit) n'y figure jamais
  (bloc RDV2). Le client **PEUT** reconnaître une raison connue d'une trame `error` par **égalité
  exacte**, après décodage JSON, avec une liste close (« crowded » : le serveur rapporte un
  troisième côté sur la plaque) et la dire dans ses propres mots ; une raison qui n'est pas une
  chaîne est inconnue, le membre est ignoré sur toute autre trame, et la valeur du membre n'entre
  jamais dans un texte ni ne fonde une décision de sécurité. Le texte d'une erreur de connexion du
  transport suit la même discipline : l'adresse d'un ticket qu'il cite, comme tout id de pair
  refusé ou autre que celui du pair attendu, **DOIT** être de 1 à 255 octets avant échappement,
  chacun de 0x21 à 0x7E, entre guillemets doubles (`"` et `\` précédés de `\`), sinon remplacée
  par un substitut de forme libre qui ne nomme que la longueur ; l'id du pair attendu, une fois
  validé (forme canonique, 1 à 64 octets, chacun de 0x21 à 0x7E), **PEUT** être cité tel quel ; la
  cause d'une connexion échouée n'est dite que par une **classe** d'une liste close tirée du type
  de l'erreur ; la cause typée **PEUT** rester accessible au programme, mais son texte **NE DOIT**
  être ni écrit ni montré (bloc RDV4).
- Celui qui rejoint **NE DOIT** rendre un ticket à l'application qu'une fois `V_h` accepté, Sealed
  ouvert et le ticket décodé (§8.3) ; rien de ce qu'apporte un message refusé n'est gardé.

#### 8.4.5 Bornes et débit

- **Serveur** (le client lit lui-même le WebSocket ; rien n'est gardé au-delà de ce que l'état du
  §8.4.3 demande) : une trame **≤ 8192 octets** (limite de lecture du WebSocket ; la plus grande
  trame légitime, l'événement `message` d'un Sealed, en fait moins de 4700) ; au plus **64 trames**
  et **65 536 octets** reçus du serveur par échange, **toutes** sortes comptées (`welcome`, `ack`,
  `allocated`, `claimed`, `message` des deux côtés et échos compris, `released`, `closed`, `pong`,
  `error`, inconnues). Au-delà : fermeture du WebSocket, ErrRendezvous.
- **Corps** (caractères hexadécimaux) : `pake` ≤ 256 ; `version` ≤ 2 × (40 + 1024) = 2128 ; `"0"` de
  celui qui rejoint = 2 × (40 + 1217) = 2514 ; `"0"` de l'hôte = 2 × (40 + 2161) = 4402 (ou 84 pour
  un Abort) ; `"1"` ≤ 2 × (40 + 2) = 84.
- **Messages** : au plus **8** messages de boîte d'un autre `side` que le sien par échange (§8.4.1 :
  pair, troisième client, `side` mal formé, phases ignorées et rejeux compris) ; au-delà : mal formé.
- **Essais** : un code, un essai ; une offre à la fois par ticket. Une attaque active réussit avec
  une chance sur 16 777 216 (trois mots de 256) par échange qu'elle consomme, et chaque échec se
  voit (« mauvais code »).

#### 8.4.6 Sécurité et confidentialité

- **Authentification** : SPAKE2 ; un attaquant actif (le serveur compris) n'a qu'**un** essai par
  code. La clé X-Wing est chiffrée sous `K` : le serveur ne peut pas la remplacer sans connaître
  `K`.
- **Confidentialité du ticket** : chiffrements emboîtés sous des clés indépendantes (`Kp` de
  SPAKE2 dehors, HPKE X-Wing dedans), et la clé d'HPKE dépend aussi de `K` (mode PSK) : casser
  SPAKE2 seul, ou X-Wing seul, ne l'ouvre pas ; X-Wing lui-même reste sûr tant que ML-KEM-768
  **ou** X25519 l'est.
- **Résiduel accepté : un intermédiaire actif qui casse SPAKE2 pendant l'échange.** Un attaquant
  qui casse SPAKE2 **en temps réel** (calculateur quantique, et le code retrouvé dans la fenêtre
  de l'échange) se met au milieu : il donne sa propre clé X-Wing à l'hôte, ouvre le ticket, puis le
  rescelle sous la vraie clé de celui qui rejoint avec la bonne `T` et la bonne PSK (il connaît
  tout). **Ni celui qui rejoint ni l'hôte ne le voient** pendant l'échange : seul un Redeem refusé
  ensuite (`1 Invalid`, l'attaquant ayant consommé le ticket le premier, §8.2) le montre, et
  l'hôte voit alors un membre qu'il n'attendait pas. Il n'existe pas de PAKE post-quantique
  normalisé ni d'implémentation à reprendre (plan PQ1 §1, draft-vos-cfrg-pqpake) ; réexaminer
  quand il y en aura une.
- **Résiduel accepté : dépense des codes sur le serveur public.** N'importe quel client peut
  lister les numéros de l'`AppID` sur le serveur public, réclamer chacun et y tenter un mot de
  passe : chaque code est consommé (l'hôte voit « mauvais code » et en demande un nouveau) et
  chaque essai a une chance sur 16 777 216 (codes de trois mots, décision D8) de réussir, donc
  d'obtenir le ticket et d'être admis sans accord d'une personne (IV-1). Parades : la personne qui
  invite voit chaque échec (et un code qui échoue n'est jamais réutilisé) ; un serveur de
  rendez-vous à soi.
- **Liaison** : `T` lie le scellé aux deux côtés, aux deux messages SPAKE2, au numéro et à la clé :
  un scellé d'un autre échange, ou une clé échangée par quelqu'un qui ne connaît pas `K`, ne
  s'ouvre pas (ErrSealedTicket).
- **SPAKE2 de la pile** : `salsa.debian.org/vasudev/gospake2` (dernière version, 2021, celle de
  wormhole-william v1.0.8) encode environ un élément sur 256 sur 31 octets au lieu de 32 ; elle
  échoue au vecteur « key » de `protocol/testdata/spake2-python.json` (mesuré le 2026-12-05) et
  n'obtiendrait pas la `K` de python-spake2 environ une fois sur 256. Le correctif (`FillBytes` sur
  32 octets, commit `f4634821` de wormhole-william du 2026-11-08) n'existe que dans une copie
  interne de wormhole-william, qu'on ne peut pas importer. inkwell **DOIT** calculer comme
  python-spake2 : `internal/invite` utilise gospake2 par un `replace` de `go.mod` vers une copie
  dans le dépôt (`third_party/gospake2`, licence MIT) qui porte ce correctif d'une ligne, et ses
  tests passent les deux vecteurs (le correctif les fait passer, mesuré). Aucun appareil n'a
  publié l'ancien calcul (pas de version publiée).
- **Résiduel accepté : le premier `pake` fixe le pair.** Quelqu'un qui atteint le numéro avant
  celui qui rejoint (le serveur, ou un client qui liste les numéros) envoie un `pake` valide : il
  devient le pair, n'a qu'un essai (§8.4.5), et le vrai appareil est ignoré ; le code est perdu
  (« mauvais code » chez l'hôte, délai chez celui qui rejoint), comme dans le résiduel suivant.
- **Serveur** : il ne garde, de nos échanges, que ce que son protocole impose ; un serveur qui
  inonde ou grossit ses trames est coupé par les bornes du §8.4.5, et le client ne garde aucune
  trame au-delà de son état.
- **Confidentialité** : le serveur voit l'`AppID`, le numéro, les deux `side`, l'adresse IP de
  chaque appareil (son message `welcome` la renvoie), les tailles (toutes fixes pour Key et
  Sealed) et l'horaire ; la liaison TLS cache le reste à un observateur du réseau.
- Aucun octet de `K`, de la PSK, de la graine X-Wing, du ticket ni du code n'est journalisé.

#### 8.4.7 Compatibilité

L'`AppID` change (`v1` → `v2`) : les deux versions ne partagent aucun code. Un client de
magic-wormhole ordinaire (ou un appareil qui annoncerait une autre version) qui utiliserait
l'`AppID` v2 est refusé à la phase `version` : l'appareil inkwell rend ErrNeedsUpdate et envoie
Abort Update (que ce client ne sait pas lire : il échoue de son côté). Une future version **DOIT**
changer l'`AppID` et la valeur de `"inkwell-invite"`.

#### 8.4.8 Conformité

Vecteurs : `invite.json`, décodeurs `invite_v2_code` (`input_hex` : le code, en octets ASCII ;
`expect` : `nameplate` et `word_bytes`, les octets des trois mots, ou `error` : `malformed`),
`invite_v2_nameplate` (`input_hex` : le *nameplate* alloué par le serveur, ses octets ; `expect` :
`nameplate`, accepté par l'hôte, ou `error` : `malformed`, refusé avant `claim`, §8.4.1),
`invite_v2_pake` (`context.own_pake_hex` : le `m` envoyé ;
`input_hex` : le corps, en octets ASCII ; `expect` : `pake_hex`, ou `error` : `malformed`),
`invite_v2_transcript` (`context` : `nameplate`, `side_host`, `side_joiner`, `pake_host_hex`,
`pake_joiner_hex`, `public_key_hex` ; `expect` : `transcript_hex`), `invite_v2_version` (`input_hex` :
`V` ; `expect.error` si refus : `update` ou `malformed`), `invite_v2_key` (`input_hex` : `M` de phase
`"0"` reçu par l'hôte ; `expect` : `public_key_hex`, ou `error` : `malformed`), `invite_v2_sealed`
(`context` : `seed_hex` (graine X-Wing de celui qui rejoint), `transcript_hex`, `k_hex` (la clé
SPAKE2 `K`) ; `input_hex` : `M` de phase `"0"` reçu par celui qui rejoint ; `expect` : `ticket_text`,
ou `error` : `sealed` ou `malformed`), `invite_v2_end` (`input_hex` : `M` de phase `"1"` reçu par
l'hôte, ou de phase `"0"` quand c'est un Abort ; `context.side` : `host` | `joiner`, celui qui
reçoit ; `expect.result` : `done`, `update` ou `invalid`, ou `error` : `malformed`). Les scellés
sont produits d'après ce texte (`protocol/cmd/vectors`, aléa fixé) ; leur X-Wing est vérifié
contre les vecteurs de draft-connolly-cfrg-xwing-kem-11 (annexe C), leur calendrier de clés
contre le vecteur `mode_psk` de RFC 9180 (CFRG), et le même encapsulat scellé en mode de base
s'ouvre avec `crypto/hpke` de Go (qui n'a pas de mode PSK). La couche magic-wormhole (SPAKE2,
`Kp`, secretbox) est reprise telle quelle ; SPAKE2 se vérifie contre les deux échanges de
python-spake2 0.9 de `protocol/testdata/spake2-python.json` (un élément à octet de poids fort nul
dans `K`, un dans `m`) ; le reste se prouve par l'échange avec le client de
wormhole-william (test « version 1 refusée », §8.4.7), pas un vecteur ; de même le refus des
redirections (§8.4.1), par les tests RDV1-1 à RDV1-5 de `internal/invite`, et le texte des
erreurs du rendez-vous et le refus d'un *nameplate* étranger (§8.4.1, §8.4.4), par les tests
RDV2-1 à RDV2-3, RDV2-6 et RDV2-7 de `internal/invite` et RDV2-4 et RDV2-5 de `internal/app` (ce qui va
au pont et aux journaux). Décodeurs fuzzés : chacun
de ceux-ci, et la lecture des trames du serveur.

#### 8.4.9 Modèle

La suite de messages est linéaire pour chaque rôle (§8.4.3), mais les deux machines, un serveur
qui retient, rejoue, échange des messages entre deux échanges ou y glisse un client v1, le ticket
à usage unique et les minuteries forment un état partagé : [tla/InvitationCode.tla](tla/InvitationCode.tla)
(README « InvitationCode ») le vérifie, à côté de [tla/Invitation.tla](tla/Invitation.tla) qui
suppose déjà qu'un appareil hostile détient le texte du ticket (le canal du code ne lui donne donc
rien de plus). Cryptographie symbolique ; deux niveaux d'attaquant : `K` cassée après l'échange
(enregistrer puis déchiffrer), `K` cassée pendant (le résiduel du §8.4.6, montré par un témoin et
non affirmé). Propriétés : le ticket ne va qu'à celui qui tient la clé scellée dans cet échange
(C1), rien après un Abort (C2), rien à une autre version (C3), un ticket et un échange par code
(C4, C5), un seul corps par phase, donc pas d'Abort de l'hôte après Sealed (C6), un scellé ne
s'ouvre que dans son échange (C7), tout échange finit et un échange honnête aboutit (L1, L2).
Chaque propriété a un mutant détecté ; retirer `pk` de `T`, ou la PSK seule, ne change rien dans
le modèle symbolique (vérifié) : leur garde est la couche des vecteurs.

### 8.5 `/inkwell/linkprobe/1.0.0` : sonde de perte d'un lien ([ADR 0036])

**Objet.** La sonde donne à un point d'une connexion QUIC la part des paquets qu'il y a envoyés
et que la pile QUIC du pair n'a **pas acceptés** (§8.5.2), mesurée par le pair lui-même, et en tire le **niveau** du lien
que la personne voit : bon, moyen ou mauvais, ou inconnu (§8.5.5, étape 6 ; Annexe A.1,
`quality`). Le chiffre de perte en ‰ n'est qu'un **diagnostic** : sa précision, bornée
honnêtement (§8.5.5, « Exactitude »), suffit à placer un lien dans un niveau, pas à le décrire au
pour mille. Une déclaration de perte de
l'émetteur ([RFC 9002 §6.1]) n'en est pas une mesure : elle compte des paquets réordonnés
(déclarations à tort), jamais les paquets qui ne contiennent que des ACK, et, chez certaines
implémentations, des marques ECN-CE. La sonde est un protocole autonome : elle ne dépend ni du
HELLO, ni des capacités, ni de la session (§5), et peut servir à d'autres programmes que inkwell.
Le paquet `protocol/linkprobe` en donne une implémentation de référence **sans E/S** (des
événements entrent, des actions sortent : `Host`, `Prober`, `Responder`), que les vecteurs
exercent (§8.5.11).

#### 8.5.1 Portée et rôles

La sonde ne se parle que sur une **connexion QUIC brute, version 1 ([RFC 9000]) ou 2
([RFC 9369])**. Sur une connexion TCP, dans un circuit de relais (ce n'est pas une connexion QUIC
de bout en bout) ou dans une session WebTransport, un point **NE DOIT PAS** ouvrir de flux de sonde
et **DOIT** refuser (réinitialiser sans le lire) tout flux de sonde du pair. Sur une connexion
QUIC, les rôles du pair décident :

| Le pair est | Ce point le sonde | Ce point lui répond |
|---|---|---|
| un membre d'un projet partagé (§4.9) | oui | oui |
| un relais que ce point utilise (premier saut d'un lien relayé) | oui | non |
| un client de ce point, qui est un relais : il y tient une réservation, ou un circuit actif passe par lui | non | oui |
| un invité qui n'a droit qu'au salon (§8.2), ou tout autre pair | non | non |

Un pair qui a **plusieurs rôles** reçoit leur union (il est sondé si l'un de ses rôles le veut,
et de même pour la réponse). Les rôles sont évalués à l'ouverture de chaque flux ; quand ils
changent (membre retiré, réservation finie), un flux de sonde que les nouveaux rôles excluent
**DOIT** être réinitialisé. « Répondre : non » veut dire : tout flux de sonde du pair est refusé.
La sonde n'ajoute aucune autorisation : elle suit celle que la connexion a déjà.

#### 8.5.2 Compteurs

Pour une connexion C, chaque point tient deux compteurs `u64`, qui partent de 0 **au premier
paquet de C, Initial compris**, ne décroissent jamais et ne passent jamais d'une connexion à une
autre (une migration de chemin, [RFC 9000 §9], reste la même connexion) :

- `sent(C)` : nombre de paquets QUIC que ce point a envoyés sur C ([RFC 9000 §12.3] : un paquet
  par numéro de paquet attribué), tous espaces de numéros confondus, chaque paquet d'un
  datagramme coalescé compté à part, y compris les retransmissions, les paquets qui ne contiennent
  que des ACK, les sondes PTO et PMTUD, et les paquets ensuite déclarés perdus ;
- `received(C)` : nombre de paquets QUIC du pair sur C que la pile QUIC de ce point a
  **acceptés** : protection d'en-tête retirée, charge déchiffrée et authentifiée ([RFC 9001 §5]),
  et traités, tous espaces de numéros confondus, chaque paquet d'un datagramme coalescé compté à
  part. Un paquet que la pile jette sans le traiter n'est pas compté, quelle qu'en soit la raison :
  corrompu, clé indisponible, doublon ([RFC 9000 §12.3]), ou paquet en retard qu'elle tient pour un
  doublon possible.

Le chiffre est donc la part des paquets que la pile du pair **n'a pas acceptés**. Un paquet en
retard qu'elle jette n'est pas acquitté : l'émetteur le déclare perdu et renvoie ses données ; pour
la personne c'est une perte, et il compte comme tel. *Informatif :* quic-go v0.64.1 fournit
exactement ces deux compteurs, `ConnectionStats().PacketsSent` et `.PacketsReceived`
(`connection.go:796-857`, `:1745`, `:1765`, `internal/ackhandler/sent_packet_handler.go:288`), et
jette avant de le compter tout paquet dont le numéro est sous une limite qu'il relève à `L + 1`
quand le pair a acquitté un paquet portant son ACK de `L` (`IgnorePacketsBelow`,
`sent_packet_handler.go:684` ; `IsPotentiallyDuplicate`, `connection.go:1229`,
`received_packet_history.go:146`) : un paquet arrivé plus d'environ un aller-retour (plus un
`max_ack_delay`) après un paquet de numéro plus grand n'est pas accepté. Mesuré à la réalisation
de C5S, sur un RTT d'environ 25 ms et sans aucune perte du réseau : 20 % des paquets en retard de
30 ms donnent 5 % ; de 60 ms, 15 %. Un réordonnancement plus court que cette boucle n'est pas une
perte (netsim P4).

**Horloge.** Les instants sont lus sur une horloge monotone locale de résolution au plus 1 ms ;
toutes les comparaisons de ce paragraphe portent sur ces valeurs, exactement (les vecteurs
donnent des millisecondes entières).

#### 8.5.3 Flux, priorité et écrivain

- **Sortant.** Le sondeur ouvre **un** flux bidirectionnel d'identifiant
  `/inkwell/linkprobe/1.0.0` **sur la connexion C qu'il mesure** (libp2p : `Conn.NewStream` sur
  cette connexion), une fois la poignée de main confirmée ([RFC 9001 §4.1.2]), donc avec un
  échantillon de RTT ([RFC 9002 §5]). Il **DOIT** mener la négociation multistream-select à son
  terme — le pair a confirmé l'identifiant ou l'a refusé (`na`) — **avant** d'écrire le premier
  PROBE (pas de négociation paresseuse : un `na` ne serait vu qu'à la première lecture) ; si elle
  n'a pas abouti **10 s** après l'ouverture (à 10 s tout juste ou plus tard), il réinitialise le
  flux : c'est un autre échec (§8.5.5, étape 1). *Informatif, go-libp2p v0.51 :* `Conn.NewStream`
  sur la connexion mesurée, puis `multistream.SelectProtoOrFail` (non paresseux : il attend la
  confirmation du pair), puis `Stream.SetProtocol` ; côté répondeur, le gestionnaire de
  `SetStreamHandler` est appelé à la fin de sa négociation.
  Il écrit le premier PROBE dès que la négociation réussit. Sur ce flux, il n'écrit que des PROBE.
- **Entrant.** Le répondeur n'ouvre jamais de flux de sonde ; sur le flux du sondeur, il n'écrit
  que des ECHO. Il a au plus **un** flux de sonde entrant ouvert par connexion : un second flux
  ouvert pendant que le premier vit **DOIT** être refusé (réinitialisé sans être lu) ; le premier
  continue. Un flux refusé n'a plus aucun effet : ses événements suivants (fin, octets) sont
  ignorés, et ne touchent pas le flux ouvert (l'implémentation distingue les flux par leur
  identité). Un flux entrant est fini quand le répondeur a lu son FIN, ou quand l'un des deux côtés
  l'a réinitialisé.
- **Toujours lu.** Les deux côtés **DOIVENT** lire leurs flux de sonde sans jamais s'arrêter, même
  quand leur écrivain est occupé (comme les flux du §5.1 (a)) : un flux de sonde non lu
  immobiliserait la fenêtre de connexion de QUIC (§16.1, fenêtres QUIC) et freinerait la session.
- **Priorité.** Un point **PEUT** donner aux flux de sonde une priorité d'envoi plus haute que
  celle des autres flux ([RFC 9218]) ; rien ne l'exige, et la borne d'erreur du §8.5.5
  (« Exactitude ») n'en suppose aucune. *Informatif :* go-libp2p v0.51 n'expose pas de priorité de
  flux (`network.Stream` n'a ni `SetPriority` ni accès au flux QUIC, sauf `Conn.As`, qui
  court-circuiterait multistream-select et le gestionnaire de ressources) ; et même avec elle,
  quic-go v0.64.1 envoie les retransmissions, de toute urgence, avant les nouvelles données de
  flux (`framer.go:141-175`), et des paquets ne portant que des ACK quand la fenêtre de congestion
  est pleine (`sent_packet_handler.go:1128-1133`) : ces paquets croisent le PROBE de toute façon.
- **Après la fin d'un flux** (FIN lu, réinitialisation par l'un ou l'autre côté, violation, ou
  FIN écrit par le sondeur qui cesse de mesurer), tout octet encore lu sur ce flux est **jeté sans
  effet** : ni violation, ni changement d'état. Un message incomplet à la fin du flux est jeté de
  même : c'est une fin de flux ordinaire.
- **Fermeture.** **Cesser de mesurer** C est définitif pour C : le sondeur écrit FIN et n'ouvre
  plus de flux de sonde sur C (il répond toujours à ceux du pair) ; il lit et jette ensuite jusqu'à
  la fin du côté du répondeur, au plus **1024 octets** (un répondeur honnête n'envoie plus que les
  ECHO des `O` sondes en attente, leurs ignorables et un message incomplet : au plus
  8 × 14 + 9 × 65 + 65 = 762 octets) ; au-delà, ou si cette
  fin n'est pas venue `B` après le FIN, il réinitialise le flux. S'il cesse de mesurer pendant la
  négociation, il écrit FIN dès qu'elle réussit, sans PROBE. Une fin de négociation annoncée sans
  négociation en cours est sans effet. Un flux à demi fermé existe encore : aucun autre flux
  sortant ne s'ouvre avant sa fin. Le répondeur qui lit le FIN ferme son sens (FIN) à son tour.
- **Réinitialiser** un flux, c'est l'abandonner dans les deux sens (libp2p `Reset` : RESET_STREAM
  et STOP_SENDING, [RFC 9000 §19.4], [RFC 9000 §19.5]) avec le code d'erreur d'application 0 ; le
  pair **NE DOIT PAS** interpréter le code : toute réinitialisation se traite de la même façon.
- **Écrivain.** Chaque côté d'un flux a un écrivain qui tient **au plus un message** : un message
  est remis au transport en entier, et l'écrivain redevient **libre** quand le transport l'a accepté
  en entier (copié dans son tampon d'envoi), jamais pendant le traitement de la lecture qui l'a
  produit (d'où au plus un ECHO par lecture). Un message ne se coupe jamais par un autre. Tant que
  l'écrivain n'est pas libre, aucun autre message n'est écrit : le PROBE de cet intervalle est
  **sauté**, l'ECHO de ce PROBE est **jeté** ; rien n'est mis en file. *Informatif :* avec
  quic-go, dont `Write` peut bloquer (contrôle de flux), l'écriture se fait sur une tâche à part
  qui ne tient qu'un message.

#### 8.5.4 Messages

Le flux est une suite de messages, sans autre en-tête :

```
message { len u8 (1 ≤ len ≤ 64, compte type + corps) ; type u8 ; corps [len − 1] }
```

| type | Nom | Écrit par | Corps | `len` |
|---|---|---|---|---|
| `0x01` | PROBE | sondeur | `seq u32` (1 ≤ seq ≤ 2³² − 1) | 5 exactement |
| `0x02` | ECHO | répondeur | `seq u32` (1 ≤ seq ≤ 2³² − 1) ; `received u64` (0 ≤ received ≤ 2⁶⁴ − 1) | 13 exactement |

- **Plages de types** (comme §5.2) : `0x00` réservé ; `0x01`–`0x3F` **critiques** (`0x03`–`0x3F`
  non attribués) ; `0x40`–`0x7F` **ignorables** (sautés grâce à `len`, sans état ni réponse ;
  GREASE `0x4A`, `0x5A`, `0x6A`, `0x7A`) ; `0x80`–`0xFF` réservés à une majeure.
- **Budget des ignorables.** Sur un flux, un lecteur accepte au plus **un ignorable par message
  critique lu, plus un** (le sondeur compte les ECHO lus, le répondeur les PROBE lus : tout message
  critique qui n'est pas une violation compte, un PROBE jeté ou un ECHO périmé ou tardif compris) ;
  un ignorable de plus est une violation. Le débit des ignorables est ainsi borné par celui des sondes, que le
  répondeur borne lui-même (§8.5.6, étape 3).
- **Décodage strict** (§1.3). Le lecteur lit `len` et **DOIT** refuser `len = 0` ou `len > 64`
  dès cet octet, sans attendre le corps ; il **DOIT** refuser un type `0x00`, un type critique
  autre que PROBE et ECHO, un type `≥ 0x80`, un PROBE ou un ECHO dont `len` n'est pas celle du
  tableau, et un `seq = 0`. Tout refus est une violation (§8.5.8). `received` n'a pas de borne de
  décodage : la règle du sondeur en juge (§8.5.5, étape 3). L'encodage est unique.
- Un lecteur garde au plus `1 + 64` octets d'un message incomplet, dans un tampon fixe : rien
  n'est alloué au-delà (*informatif :* `linkprobe.Decode` ne copie rien, le corps d'un ignorable
  est une tranche des octets lus).
- Exemples : PROBE seq 1 = `05 01 00000001` ; ECHO seq 7, received 1000 =
  `0d 02 00000007 00000000000003e8` ; un ignorable `0x4A` à corps `aa bb` = `03 4a aa bb`.

#### 8.5.5 Sondeur

**Constantes** (§8.5.7) : `I = 1 s`, `E = 500 ms`, `W = 30 s`, `M = 64`, `O = 8`, `N = 200`,
`B = 60 s` ; les bandes des niveaux (étape 6).

**État par connexion C** (une nouvelle connexion part d'un état neuf ; rien ne passe d'une
connexion à l'autre) : `dernier_envoi` (instant du dernier PROBE écrit sur C, tous flux
confondus ; aucun au départ) ; `dernier_r` (plus grand `received` lu sur C, 0 au départ) ;
`échantillons` (au plus `M` quadruplets `(t, s, r, rtt)`, par `t` croissant) ; `reprise` (instant avant
lequel aucun flux ne s'ouvre, 0 au départ) ; `refusé` (le pair a répondu `na`) ; `fini` (`seq`
épuisé : la connexion ne sera plus sondée) ; `arrêté` (le sondeur a cessé de mesurer C, §8.5.3) ;
`niveau_perte` et `niveau_rtt` (inconnus au départ). **État du flux ouvert** : `prochain` (prochain `seq`,
1 à l'ouverture), `plus_haut` (plus grand `seq` écrit, 0), `dernier_écho` (plus grand `seq` lu en
ECHO, 0), `attente` (au plus `O` PROBE sans écho : `seq`, instant d'écriture `t`, `s = sent(C)`),
le nombre d'ECHO et d'ignorables lus.

1. **Ouverture.** Quand aucun flux sortant n'existe (un flux à demi fermé existe encore), que
   `maintenant ≥ reprise` et que ni `refusé`, ni `fini`, ni `arrêté`, le sondeur ouvre le flux et
   négocie (§8.5.3). L'ouverture de l'état est refusée, sans rien changer, si un flux est déjà
   ouvert (`already_open` dans les vecteurs), si `fini` (`exhausted`) ou avant `reprise`
   (`backoff`). Si le pair répond `na` : `refusé` ; le sondeur **NE DOIT PLUS** ouvrir de flux de
   sonde sur C (le chiffre reste inconnu, §8.5.9). Tout autre échec (flux fini ou réinitialisé
   avant la fin de la négociation, négociation de plus de 10 s, erreur du transport) :
   `reprise = maintenant + B`.
2. **Envoi.** Le minuteur du sondeur se déclenche une fois par intervalle `I`, avec un écart
   aléatoire uniforme dans [−10 %, +10 %] tiré à chaque intervalle (**DEVRAIT** : deux points ne se
   synchronisent pas) ; il se déclenche aussi à la fin réussie de la négociation. Les règles de
   temps de ce paragraphe ne s'appliquent qu'à un déclenchement ou à une lecture : rien ne se passe
   entre deux. À chaque déclenchement, **dans cet ordre** : si `prochain` dépasserait 2³² − 1
   (136 ans à 1 Hz), le sondeur écrit FIN au lieu du PROBE et devient `fini` (`exhausted`) ; sinon,
   si `dernier_envoi` existe et `maintenant − dernier_envoi < E`, rien (`too_soon`) ; sinon, si
   l'écrivain n'est pas libre, le PROBE est **sauté** (`skipped` : aucun `seq` consommé, rien ne
   change) ; sinon le sondeur lit `s = sent(C)` **juste avant** de remettre le PROBE au flux, écrit
   `PROBE { seq = prochain }`, ajoute `(prochain, maintenant, s)` à `attente` (en retirant d'abord
   la plus ancienne entrée si `attente` en compte déjà `O`), et fait `plus_haut = prochain`,
   `prochain + 1`, `dernier_envoi = maintenant`.
3. **Réception d'un ECHO `{seq, r}`** à l'instant `maintenant`, `envoyés = sent(C)` lu à cet
   instant, dans cet ordre :
   1. si `seq > plus_haut` (jamais envoyé) ou `seq ≤ dernier_écho` (doublon, rejeu ou désordre :
      impossible d'un répondeur honnête sur un flux ordonné) : **violation** ;
   2. `dernier_écho = seq` ;
   3. si `r < dernier_r` (un compteur ne décroît pas) ou `r > envoyés` (le pair ne peut pas avoir
      reçu plus de paquets qu'il n'en a été envoyé) : **violation**, même pour un écho qui serait
      ensuite périmé ou tardif ;
   4. `dernier_r = r` ;
   5. les entrées d'`attente` de `seq` plus petit sont retirées (sondes jetées par le répondeur ou
      sans écho) ; si `seq` n'est pas dans `attente` (oublié parmi les `O` plus récents) : **périmé**,
      l'écho est jeté, sans faute ;
   6. l'entrée `(seq, t, s)` est retirée ; si `maintenant − t > PTO` : **tardif**, l'écho est jeté,
      sans faute (la sonde a attendu ou a été retransmise : des paquets l'ont croisée). `PTO =
      smoothed_rtt + max(4 × rttvar, kGranularity) + max_ack_delay` de C à cet instant
      ([RFC 9002 §6.2.1], sans recul exponentiel ; `kGranularity` = 1 ms ; `max_ack_delay` est
      celui qu'annonce le pair dans ses paramètres de transport, ou 26 ms si l'implémentation QUIC
      ne l'expose pas : ce qu'annonce quic-go, `MaxAckDelayInclGranularity`, au-dessus des 25 ms
      par défaut de [RFC 9000 §18.2] ; plus grand, il ne rend tardif aucun écho à l'heure), calculé à la précision des estimations de RTT puis
      **arrondi vers le haut à la milliseconde** ;
   7. sinon **accepté** : `(t, s, r, maintenant − t)` s'ajoute à `échantillons` (en retirant le
      plus ancien s'il y en a déjà `M` ; *informatif :* comme deux PROBE sont à `E` au moins l'un
      de l'autre, une fenêtre en compte au plus `W/E + 1 = 61` : `M` ne retire jamais un
      échantillon utile, il borne la mémoire).
4. **Autre message lu** : un ignorable est sauté, dans le budget du §8.5.4 ; un PROBE ou tout
   autre type est une **violation**.
5. **Chiffre de perte** à l'instant `maintenant` : soit `s₁` le plus récent échantillon. Le
   chiffre est **inconnu** s'il y a moins de deux échantillons, ou si `maintenant − t(s₁) > W`.
   Sinon, `s₀` est l'échantillon le plus ancien tel que `t(s₁) − t(s₀) ≤ W` ; il est inconnu si
   `s₀` est `s₁` lui-même, si `t(s₁) − t(s₀) < W/2` (des sondes tardives ont rapproché les deux
   bornes : un croisement y pèserait trop), ou si `ΔS = s(s₁) − s(s₀) < N`. Sinon, avec `ΔR = r(s₁) − r(s₀)` et
   `L = ΔS − min(ΔR, ΔS)` (jamais négatif), le chiffre est l'entier `⌊(1000 × L + ⌊ΔS / 2⌋) / ΔS⌋` ‰
   (0 à 1000, arrondi au plus proche, la moitié vers le haut), calculé exactement (produit sur
   128 bits).
6. **Niveau** du lien. Il avance à **chaque nouveau chiffre**, c'est-à-dire à chaque écho accepté
   dont le chiffre est connu (étape 3.7), quelle que soit la cadence de l'échantillonneur qui le
   lit. Tant que le chiffre est inconnu, le niveau montré est **inconnu**, et `niveau_perte` et
   `niveau_rtt` sont gardés ; si le chiffre redevient connu plus de `W` après le dernier chiffre
   connu, ils repartent d'**inconnu** (l'hystérésis survit à un court passage par l'inconnu, pas à
   un long). Pour avancer, avec `x` le chiffre (‰) pour la perte,
   et pour l'aller-retour la **médiane basse** des `rtt` des échantillons de la fenêtre (de `s₀` à
   `s₁` ; l'élément de rang `⌊(n − 1)/2⌋` dans l'ordre croissant), chaque niveau avance d'un pas
   selon ses deux frontières, qui ont chacune un **milieu**, un seuil de **montée** et un seuil de
   **descente** :

   | Frontière | descente | milieu | montée |
   |---|---|---|---|
   | perte, bon \| moyen | 5 ‰ | 10 ‰ | 25 ‰ |
   | perte, moyen \| mauvais | 50 ‰ | 100 ‰ | 150 ‰ |
   | aller-retour, bon \| moyen | 400 ms | 500 ms | 625 ms |
   | aller-retour, moyen \| mauvais | 1600 ms | 2 s | 2500 ms |

   Depuis **inconnu** : mauvais si `x ≥` milieu 2, sinon moyen si `x ≥` milieu 1, sinon bon. Sinon,
   dans cet ordre : un niveau qui n'est pas mauvais devient **mauvais** si `x ≥` montée 2 ; bon
   devient **moyen** si `x ≥` montée 1 ; un niveau qui n'est pas bon devient **bon** si
   `x <` descente 1 ; mauvais devient **moyen** si `x <` descente 2 ; sinon il ne change pas. Le
   niveau du lien est le **pire** des deux (Annexe A.1, `quality` : 1 bon, 2 moyen, 3 mauvais,
   0 inconnu). Les seuils et les bandes viennent de l'ADR 0036 (« Levels ») : pour les seuils, ce
   qu'une personne remarque ; pour les bandes, l'erreur du chiffre et le scintillement d'un lien
   posé sur une frontière.
7. **Fin du flux** (réinitialisé ou fermé par le pair, erreur du transport, ou FIN écrit par le
   sondeur) : `attente` est vidée, les échantillons et `dernier_r` restent, `reprise = maintenant
   + B`.
8. **Violation** : le sondeur **DOIT** réinitialiser le flux, vider `attente` et `échantillons`,
   remettre `dernier_r` à 0, et faire `reprise = maintenant + B`. Le chiffre est inconnu jusqu'à
   deux nouveaux échantillons.

*Informatif :* `dernier_envoi` est par connexion, mais comme un nouveau flux attend `B ≥ E`,
l'espacement ne retient jamais la première sonde d'un flux rouvert : la règle n'est observable
qu'à l'intérieur d'un flux.

**Exactitude.** Le chiffre compare deux comptes pris à deux instants différents : `s = sent(C)`
lu par le sondeur quand il remet le PROBE au flux, `r = received(C)` lu par le répondeur après
avoir lu ce PROBE. Un paquet **croise** le PROBE quand il est compté d'un seul côté de cette
borne : envoyé après la lecture de `s` mais arrivé avant la lecture de `r` (paquets construits
avant celui du PROBE : retransmissions, paquets d'ACK seuls, autres flux ; paquets arrivés entre
la délivrance du PROBE et la lecture de `r` ; paquets arrivés pendant que le PROBE attendait une
retransmission devant lui sur son flux), ou envoyé avant et arrivé après (réordonnancement).
L'erreur du chiffre sur sa fenêtre est `(C_fin − C_début) / ΔS`, `C` étant le nombre net de
croisements à chaque borne, **des deux signes** ; le `min(ΔR, ΔS)` coupe les erreurs négatives,
d'où un léger biais vers plus de perte près de zéro. Comme un écho n'est accepté que dans un PTO
(étape 3.6), tout paquet qui croise le PROBE de ce côté a été envoyé dans le PTO qui suit sa
remise au flux : **borne prudente**, `|erreur| ≤ (p₀ + p₁ + 2) / ΔS`, `pᵢ` étant le nombre de
paquets que le sondeur a envoyés dans le PTO qui précède et dans celui qui suit la remise du PROBE
de la borne `i` (le 2 : le paquet du PROBE compté ou non par le répondeur), un réordonnancement de
plus d'un PTO mis à part. Les sondes PMTUD de QUIC trop grandes pour le chemin sont perdues
exprès et comptent comme perdues : quic-go v0.64.1 en envoie une toutes les 5 RTT pendant sa
recherche dichotomique, qui finit en quelques secondes après la poignée de main (au plus 3 pertes
par pas, 4 pas environ) ; le premier chiffre d'un lien peu actif peut en porter une douzaine, soit
6 % sur 200 paquets : le premier niveau d'un lien au repos peut lire « moyen », et retombe à bon
dans la fenêtre suivante. Sur les profils de netsim, le modèle de l'ADR 0036 (« Levels » : ni
priorité, retransmissions et ACK qui croisent, ±1 à la lecture, lecture jusqu'à 20 ms plus tard,
blocage en tête de ligne, estimation du RTT de [RFC 9002 §5.3] nourrie par les ACK simulés et PTO
pris à la lecture de l'écho ; 10 graines × 500 fenêtres, borne supérieure à 95 % du 99,9ᵉ centile)
donne au plus **15,4 ‰** sur un profil fixe, le pire cas étant un trafic de frappe (17 paquets/s)
sur le Wi-Fi lointain ; 4,5 ‰ sur un Wi-Fi ordinaire à 60 paquets/s (la perte d'une fenêtre
comptant les paquets que la pile du pair a jetés, §8.5.2). Une fenêtre dont une borne tombe dans
les 2 s d'un changement de l'aller-retour va jusqu'à **16,2 ‰** (300 parcours du scénario par
débit, de 17 à 120 paquets/s ; 18,4 ‰ au plus haut) : juste après une baisse de l'aller-retour,
`rttvar` prend d'un coup le quart de l'écart et porte le PTO vers 0,7 s, si bien qu'une sonde
perdue à la fin de l'ancien profil, retransmise sur le nouveau chemin, est encore acceptée alors
que les paquets envoyés pendant son retard l'ont croisée. C'est pourquoi la personne voit un
niveau, dont les bandes absorbent cette erreur, et non le chiffre.

Un sondeur **NE DOIT PAS** se servir du chiffre ni du niveau pour une décision du protocole (choix de chemin,
admission, contrôle de flux, sanction) : il ne sert qu'à le montrer (§8.5.10).

#### 8.5.6 Répondeur

**État par connexion C** (il survit aux flux) : `crédit` (une durée, 1500 ms à l'établissement
de C, plafonnée à 1500 ms ; l'établissement est l'instant où le point apprend la connexion,
libp2p : la notification `Connected`), `mis_à_jour` (instant de la dernière mise à jour du
crédit, l'établissement au départ), `refus_jusqu_à` (0 au départ). **État du flux entrant
ouvert** : `ouvert_à` (instant où le répondeur **accepte** le flux : la **fin de sa négociation**
multistream-select, quand son gestionnaire du protocole reçoit le flux et commence à le lire), `dernier_seq` (0), le nombre
de PROBE et d'ignorables lus. Une fin de flux annoncée sans flux ouvert est sans effet.

1. **Flux entrant.** Il est refusé si un flux entrant vit déjà, si `maintenant < refus_jusqu_à`,
   ou si les rôles du pair l'excluent (§8.5.1) ; sinon il est ouvert. À la fin d'un flux entrant,
   quelle qu'elle soit, `refus_jusqu_à = max(refus_jusqu_à, maintenant + B/2)` : un sondeur
   honnête rouvre au plus tôt `B` après la fin, donc ce refus ne le touche jamais, et un pair ne
   peut pas renouveler son flux en boucle.
2. À chaque message lu à l'instant `maintenant` sur le flux ouvert, le crédit gagne le temps
   écoulé depuis `mis_à_jour`, ce temps étant d'abord plafonné à 1500 ms (pas de dépassement de
   capacité), et le total plafonné à 1500 ms ; `mis_à_jour = maintenant`.
3. Un ignorable est sauté, dans le budget du §8.5.4. Un ECHO ou tout autre type est une
   **violation**. **PROBE `{seq}`** : si `seq ≤ dernier_seq` (rejeu ou désordre) : **violation**.
   Soit `d = max(0, maintenant − ouvert_à)` (ramené à 0 s'il est négatif) et `borne = ⌊(d + ⌊d/64⌋)
   / E⌋ + 2` (en millisecondes ; le `d/64` est une marge de 1/64 contre les vitesses des deux
   horloges, bien au-delà des 500 ppm qu'admet NTP). Si `seq > borne + 20` (plus de sondes que le sondeur n'a pu en écrire, même
   avant que le répondeur n'accepte le flux) : **violation**. Sinon `dernier_seq = seq`, et le PROBE
   est **jeté**, sans réponse et sans dépenser de crédit, si `seq > borne`, si l'écrivain n'est pas
   libre ou si `crédit < 500 ms`. *Pourquoi 20 :* le sondeur écrit au plus une sonde par `E` ; il
   peut en avoir écrit avant que le répondeur n'accepte le flux (négociation paresseuse d'un
   client, acceptation lente), au plus pendant le délai de négociation de 10 s, soit 20. Sinon
   `crédit − 500 ms` (trois échos d'un coup au plus, puis deux par seconde, sur la connexion
   entière), le répondeur lit `r = received(C)` **aussitôt après l'appel de lecture qui lui a rendu
   le PROBE**, avant de construire l'ECHO, et **DOIT** écrire aussitôt `ECHO { seq, r }`, sans le
   retarder ni le regrouper (il **DEVRAIT** le faire en moins de 5 ms) ; au plus un ECHO part par
   lecture (§8.5.3, écrivain).
4. **Une sonde jetée n'est jamais une faute** : des PROBE retenus par le réseau puis délivrés
   d'un coup (après un blocage) sont jetés au-delà du crédit, sans autre effet.
5. **Violation** : le répondeur **DOIT** réinitialiser le flux et faire `refus_jusqu_à =
   max(refus_jusqu_à, maintenant + B)` : tout nouveau flux de sonde du pair sur C est refusé sans
   être lu pendant `B`.

**Lecture de `received`.** L'instant exact de la délivrance n'est pas observable : quic-go
v0.64.1 remet les données au lecteur pendant le traitement des trames, puis seulement incrémente
`PacketsReceived` (`connection.go:1739-1765`), si bien que le paquet du PROBE est compté ou non
selon l'ordonnancement (±1 à chaque borne), et que les paquets arrivés avant la lecture comptent
aussi. Chacun croise le PROBE (§8.5.5, « Exactitude ») ; la borne d'erreur et le modèle de
l'ADR 0036 les comptent. *Informatif :* un test d'intégration fixe ce comportement du compteur, à
refaire à chaque montée de quic-go (porte C5S).

Le répondeur répond pour la connexion par laquelle le flux est arrivé, et seulement pour elle.

#### 8.5.7 Bornes et minuteries

| Nom | Valeur | Rôle |
|---|---|---|
| `I` | 1 s (±10 % **RECOMMANDÉ**) | intervalle des sondes |
| `E` | 500 ms | écart minimal entre deux PROBE d'une connexion ; borne de `seq` du répondeur |
| `W` | 30 s | fenêtre du chiffre (`transport.LossWindow`) |
| `N` | 200 paquets | en dessous, chiffre inconnu (ADR 0036 « Levels ») |
| `W/2` | 15 s | écart minimal entre les deux échantillons d'un chiffre |
| `O` | 8 | PROBE en attente d'écho par flux |
| `M` | 64 | échantillons gardés par connexion (une fenêtre en compte au plus 61 : borne de mémoire) |
| `B` | 60 s | attente avant de rouvrir un flux sortant ; refus des flux entrants après une violation du répondeur ; réinitialisation d'une fermeture sans réponse |
| `B/2` | 30 s | refus d'un flux entrant après la fin du précédent |
| négociation | 10 s | au-delà, autre échec |
| crédit du répondeur | 1500 ms au plus, 500 ms par écho, par connexion | trois échos d'un coup, puis deux par seconde |
| `seq` reçu | ≤ ⌊(d + ⌊d/64⌋) / E⌋ + 2 répondu, `d = max(0, maintenant − ouvert_à)` ; jusqu'à 20 de plus, jeté ; au-delà, violation | anti-inondation, insensible aux retards, à une acceptation lente et aux horloges |
| fermeture | 1024 octets lus et jetés après le FIN du sondeur, puis réinitialisation | §8.5.3 |
| niveaux | perte 5 / 10 / 25 ‰ et 50 / 100 / 150 ‰ ; aller-retour 400 / 500 / 625 ms et 1,6 / 2 / 2,5 s (descente / milieu / montée) | §8.5.5, étape 6 |
| ignorables | un par message critique lu, plus un, par flux | anti-inondation |
| message | `len ≤ 64` ; au plus 65 octets gardés d'un message incomplet | décodage |
| flux | l'hôte : 1 sortant et 1 entrant par connexion ; le gestionnaire de ressources : 4 entrants et 2 sortants par pair | §8.5.3, §16.1 |
| écrivain | 1 message | §8.5.3 |

Débit d'une connexion, dans un sens : au plus 2 PROBE par seconde (6 octets) et, en réponse,
au plus `3 + 2 × t` ECHO (14 octets) en `t` secondes depuis l'établissement de C, plus l'en-tête
QUIC ; les ignorables au plus autant, plus un par flux.

#### 8.5.8 Erreurs

| Cas | Qui | Effet |
|---|---|---|
| `len` 0 ou > 64 ; type `0x00`, critique non attribué, ou `≥ 0x80` ; PROBE ou ECHO de mauvaise `len` ; `seq = 0` | lecteur | violation |
| message incomplet, puis fin du flux | lecteur | fin du flux ordinaire (sondeur : §8.5.5, étape 7) |
| octets lus après la fin du flux, ou sur un flux refusé | lecteur | jetés sans effet |
| PROBE lu par le sondeur, ECHO lu par le répondeur | lecteur | violation |
| ignorable dans le budget / au-delà | lecteur | sauté / violation |
| PROBE de `seq` qui ne croît pas, ou de plus de 20 au-dessus de la borne de débit | répondeur | violation |
| PROBE au-dessus de la borne de débit, de 20 au plus | répondeur | jeté, sans faute |
| PROBE sans crédit, ou écrivain occupé | répondeur | jeté, sans faute |
| PROBE dont l'écrivain est occupé | sondeur | sauté |
| ECHO de `seq` jamais envoyé, en double ou dans le désordre | sondeur | violation |
| ECHO de `received` qui décroît ou qui dépasse `sent(C)` | sondeur | violation (avant les règles périmé et tardif) |
| ECHO d'un PROBE oublié | sondeur | périmé : jeté sans faute |
| ECHO plus d'un PTO après son PROBE | sondeur | tardif : jeté sans faute |
| pair qui ne répond jamais | sondeur | chiffre inconnu dès `W` sans échantillon ; les PROBE continuent (au plus `O` en attente, rien en file) |
| pair muet pendant la négociation (10 s) | sondeur | flux réinitialisé, `reprise = maintenant + B` |
| pair qui ne ferme jamais son sens après le FIN du sondeur (`B`), ou qui envoie plus de 1024 octets après lui | sondeur | flux réinitialisé |
| second flux de sonde du pair | répondeur | refusé ; le premier continue |
| flux de sonde du pair moins de `B/2` après la fin du précédent, ou moins de `B` après une violation du répondeur | répondeur | refusé sans être lu |
| rôles du pair qui ne permettent plus un flux ouvert | les deux | flux réinitialisé |
| identifiant refusé (`na`) | sondeur | plus de sonde sur C ; chiffre inconnu |
| autre échec d'ouverture | sondeur | `reprise = maintenant + B` |

Une violation ne touche que le flux de sonde : elle **NE DOIT** entraîner ni GOAWAY, ni fin de
session, ni changement de rôle ; un point **PEUT** la compter (sans journaliser d'octet du flux).

#### 8.5.9 Versions et absence

- La version est dans l'identifiant, négocié par multistream-select (§1.4.2) : le sondeur propose
  ses majeures de la plus récente à la plus ancienne (aujourd'hui seulement `1.0.0`).
- Une **mineure** (`1.x`) ne peut ajouter que des types ignorables, dans leur budget (§8.5.4,
  §20.8) ; un nouveau type critique, un autre corps ou une autre règle prend une majeure
  (`/inkwell/linkprobe/2.0.0`).
- Un pair sans la sonde refuse l'identifiant (`na`) : rien d'autre ne change ; le sondeur ne
  réessaie pas sur cette connexion, et le chiffre et le niveau sont **inconnus** (Links : `quality
  = 0`, `lossPermille = 0xFFFF`, `lossScope = 0`, Annexe A.1). Un point **DOIT** accepter de ne
  jamais avoir de chiffre.
- La sonde ne se négocie pas dans le HELLO et n'est pas dans `core/2` : son absence n'affaiblit
  aucune garantie, puisque le chiffre n'est qu'affiché.
- Un émetteur **DEVRAIT** envoyer, sur au moins un flux sur huit, **un** message ignorable GREASE
  (un des quatre types, corps aléatoire ≤ 8 octets) après son premier message critique, et
  **NE DOIT PAS** en envoyer plus d'un par flux ; un lecteur **DOIT** le sauter. La limite est
  tenue par le lecteur : un ignorable au-delà de son budget (§8.5.4) est une violation.

#### 8.5.10 Sécurité et confidentialité

- **Pair byzantin (répondeur).** Il peut mentir sur `received`. Cela ne fausse que le chiffre
  de **son propre lien** chez le sondeur : borné à 0–1000 ‰, jamais au-delà de ce qui a été envoyé
  (`r ≤ sent(C)`), jamais à reculons (`r ≥ dernier_r`), et sans effet sur une décision (§8.5.5).
  Il peut le faire paraître bon ou mauvais ; il le pourrait aussi en jetant ou en retardant des
  paquets. Pendant une fermeture, ce qu'il envoie est lu et jeté, au plus 1024 octets et au plus
  `B` (§8.5.3).
- **Relais qui répond.** Le relais fixe le chiffre de premier saut (`lossScope = 2`) de **chaque**
  pair qui passe par lui, sans être membre d'aucun projet. Il voit et achemine déjà tous ces
  paquets : il pourrait de même les retarder ou les jeter. Le chiffre est marqué « premier saut »
  et n'est qu'affiché ; le niveau d'un lien relayé reste inconnu (Annexe A.1). Un point ne répond qu'aux membres et, s'il est relais, à ses clients
  (§8.5.1) ; il refuse la sonde d'un invité du salon.
- **Pair byzantin (sondeur).** Il obtient au plus `3 + 2 × t` échos par connexion en `t` secondes,
  de 14 octets contre 6 : une amplification bornée à ≈ 2,3 dans une connexion authentifiée (pas de
  réflexion vers un tiers, QUIC valide l'adresse). Il ne peut pas inonder le répondeur : au-delà de
  la borne de `seq` (plus 20) ou du budget des ignorables, son flux est réinitialisé, et un nouveau
  flux est refusé `B/2` après chaque fin, `B` après une violation. *Résiduel :* un refus n'est pas
  gratuit (une négociation multistream-select, puis une réinitialisation), et la sonde ne compte
  pas les refus ; un pair qui ouvre et se fait refuser en boucle n'est borné que par les limites de
  flux de QUIC (`MAX_STREAMS`) et du gestionnaire de ressources (§16.1), comme pour tout autre
  protocole de libp2p. Rouvrir le flux ne remplit pas le crédit
  (il est par connexion). **Une nouvelle connexion** repart d'un état neuf (crédit plein, aucun
  refus) : c'est voulu (rien ne passe d'une connexion à l'autre), et c'est borné par les limites de
  connexions du §16.1 (2 par pair) et par le temps d'établir une connexion authentifiée.
- **Sondeur honnête sur un réseau qui bloque.** Ses PROBE retenus puis délivrés d'un coup ne
  causent aucune violation : une sonde jetée n'est pas une faute, la borne de `seq` part de
  l'acceptation du flux par le répondeur, et les sondes écrites avant elle sont jetées
  (§8.5.6, étape 3).
- **Rejeu et désordre.** Impossibles par un tiers (TLS 1.3) ; d'un pair, ils sont des violations
  (`seq` strictement croissant dans chaque flux).
- **Épuisement.** Tout est borné (§8.5.7) ; aucun message n'est mis en file (écrivain d'un
  message) ; les flux de sonde sont toujours lus (§8.5.3) et ont leur propre limite du gestionnaire
  de ressources (§16.1).
- **Exactitude.** L'erreur du chiffre est bornée par les croisements du PROBE (§8.5.5,
  « Exactitude ») ; ce qu'un point fait de ses propres envois ne fausse que son propre chiffre, pas
  celui des autres. La personne ne voit que le niveau (Annexe A.1).
- **Confidentialité** ([RFC 6973]). La sonde ne porte aucun contenu, aucune adresse, aucun
  identifiant ni horodatage. `received` dit au sondeur combien de ses paquets sont arrivés, ce que
  les trames ACK lui disent déjà en grande partie ([RFC 9000 §19.3]) ; le relais qui répond sur son
  premier saut voit déjà tous ces paquets. Le délai de l'écho au niveau applicatif, au-delà du
  RTT, laisse deviner la charge du répondeur (son ordonnanceur, sa machine) : c'est un résiduel
  accepté, que l'écriture immédiate de l'écho (§8.5.6, étape 3) réduit et que le PTO borne (un écho
  plus lent est jeté). Le chiffre reste local (Annexe A.1, jamais envoyé à un pair).

#### 8.5.11 Conformité

`vectors/linkprobe.json` (portée `transport`, §21) : les messages (`linkprobe_message` : `accept`,
`reject`, `ignore`, `incomplete`), le PTO (`linkprobe_pto`), et des scripts d'événements avec les
réponses attendues pour le sondeur (`linkprobe_prober`), le répondeur d'une connexion
(`linkprobe_responder`) et l'hôte d'une connexion, sans E/S (`linkprobe_host` : transport, rôles,
négociation, octets lus par morceaux, identités des flux entrants, fins de flux, écrivain,
minuteries, actions demandées). Modèle : [tla/LinkProbe.tla](tla/LinkProbe.tla) (README
« LinkProbe »). Référence : paquet `protocol/linkprobe`. Exactitude et niveaux :
`scripts/netsim/c5model.py errors`, `flicker`, `report` (ADR 0036, « Levels »).

Ce que chaque règle normative a pour preuve :

| Règle | Preuve |
|---|---|
| transport : QUIC brut seulement, sinon jamais ouvert et flux du pair refusé (§8.5.1) | `linkprobe-host-tcp`, `-circuit`, `-webtransport` |
| table des rôles, union de rôles, changement de rôle (réinitialisation, puis `reprise = B` pendant la négociation comme sur un flux ouvert) (§8.5.1, §8.5.5) | `linkprobe-host-guest`, `-relay`, `-relay-client`, `-two-roles`, `-roles-change`, `-roles-negotiating`, `-roles-open`, `-unsupported` (réponse) |
| négociation avant le premier PROBE, premier PROBE aussitôt ; `na` → plus jamais ; autre échec ou 10 s → `B` ; fin de négociation sans négociation : sans effet (§8.5.3, §8.5.5 étape 1) | `linkprobe-host-negotiate`, `-unsupported`, `-open-failed`, `-negotiation-timeout`, `-negotiated-unasked` |
| le répondeur n'ouvre jamais de flux ; second flux refusé ; flux refusé sans effet (§8.5.3) | `linkprobe-host-relay-client`, `-second-inbound`, `linkprobe-responder-second-stream` |
| après la fin : octets jetés sans effet ; message incomplet puis fin = fin ordinaire (§8.5.3) | `linkprobe-prober-ended`, `-unknown-seq`, `linkprobe-host-truncated-end`, `-close`, `-inbound-fin`, `linkprobe-responder-ended` |
| fermeture : définitive pour la connexion, même sans flux ouvert, FIN, lecture jetée au plus 1024 octets, réinitialisation après `B`, FIN reporté pendant la négociation ; FIN en réponse (§8.5.3) | `linkprobe-host-close`, `-close-idle`, `-closing-timeout`, `-closing-junk`, `-close-negotiating`, `-inbound-fin` |
| toujours lu, même écrivain occupé (§8.5.3) | `linkprobe-host-blocked` (lecture et sondes jetées, écrivain occupé) ; porte C5S : test d'intégration des fenêtres QUIC |
| priorité facultative (§8.5.3) | rien à prouver ; la borne d'erreur ne la suppose pas : `test_error_bound_without_priority` |
| écrivain d'un message, au plus un ECHO par lecture, rien en file (§8.5.3, §8.5.6) | `linkprobe-prober-blocked`, `linkprobe-responder-blocked`, `linkprobe-host-blocked`, `-one-message` |
| refus de `len` dès le premier octet ; longueurs, types, `seq = 0` ; tampon de 65 octets ; lectures par morceaux (§8.5.4) | `linkprobe-len-only`, `-len-zero`, `-len-max-byte`, `-probe-short`, `-probe-long`, `-echo-short`, `-echo-long`, `-type-zero`, `-critical-*`, `-reserved-*`, `-*-seq-zero` ; `FuzzDecode`, `FuzzHost` |
| budget des ignorables, sondes jetées et échos périmés compris ; la limite GREASE tenue par le lecteur (§8.5.4, §8.5.9) | `linkprobe-prober-ignorable-*` (dont `-ignorable-stale`), `linkprobe-responder-ignorable-*` (dont `-ignorable-dropped`), `linkprobe-host-inbound-ignorables` |
| GREASE de l'émetteur : au plus un par flux (§8.5.9) | par construction : la référence n'en écrit pas ; un émetteur qui en écrirait plus se heurte au budget du lecteur (vecteurs ci-dessus) |
| incomplet n'est pas une faute (§8.5.4) | `linkprobe-head`, `-truncated`, `linkprobe-host-chunks` |
| espacement (§8.5.5) ; dans l'ordre : épuisé, trop tôt, écrivain occupé (étape 2) | `linkprobe-prober-spacing` (trop tôt avant occupé), `-blocked` ; `TestProberExhaustedForGood` (épuisé avant tout) |
| ouverture refusée : déjà ouvert, épuisé, avant `reprise` (§8.5.5 étape 1) | `linkprobe-prober-open-twice`, `-unknown-seq`, `-ended` ; `TestProberExhaustedForGood` |
| règles de l'ECHO, étapes 1 à 7, dans cet ordre (§8.5.5) | `linkprobe-prober-*` (périmé, tardif, doublon, désordre, `received` qui décroît ou dépasse, `-received-equals-sent`, `-stale-above-sent`) ; TLA+ `SampleBounded`, `NoLateSample`, `Monotone` |
| fin du flux : `attente` vidée, échantillons et `dernier_r` gardés ; violation : tout vidé, `dernier_r` à 0 (§8.5.5 étapes 7 et 8) | `linkprobe-prober-end-clears-pending`, `-end-keeps-received`, `-violation-forgets-received`, `-ended`, `-unknown-seq` |
| PTO, `kGranularity`, arrondi à la milliseconde, `max_ack_delay` par défaut de 26 ms (§8.5.5 étape 3.6) | `linkprobe-pto`, `-granularity`, `-granularity-zero`, `-round-up`, `-no-max-ack-delay`, `-zero-max-ack-delay` ; `TestPTO` |
| chiffre, fenêtre, arrondi, minimum de 200, écart de 15 s, borne 0–1000 (§8.5.5 étape 5) | `linkprobe-prober-basic`, `-window`, `-rounding`, `-min-packets`, `-min-span`, `-min-span-late`, `-more-received` ; `TestLossExactNearMaxUint64`, `TestLossRoundingCarry` ; TLA+ `FigureInRange`, `Exact` |
| exactitude, borne prudente (§8.5.5, §8.5.6) | `c5model.py errors`, `test_error_bound_without_priority` ; TLA+ `Exact` (mutant `LinkProbeDataOnly`) |
| niveau : chaque seuil et un en dessous, depuis chaque niveau (§8.5.5 étape 6) | `linkprobe-level-*` (32 vecteurs `linkprobe_level`) ; `TestStepBoundaries`, `TestStepMonotoneAndIdempotent` |
| niveau : à chaque nouveau chiffre, milieu après inconnu, pire de la perte et de l'aller-retour (médiane basse), hystérésis gardée moins de `W` d'inconnu, oubliée au-delà (§8.5.5 étape 6) | `linkprobe-prober-level`, `-level-rtt`, `-level-short-unknown`, `-level-unknown-boundary`, `linkprobe-host-chunks` ; `c5model_test.py` (`Levels`) ; netsim C5 (porte C5S) |
| `seq` épuisé : FIN, plus jamais sur la connexion (§8.5.5 étape 2) | `TestHostExhausted`, `TestProberExhaustedForGood` (2³² sondes : hors de portée d'un script) |
| crédit par connexion, exact à la milliseconde, plafond du temps écoulé, sondes jetées sans faute, borne de `seq` (depuis l'acceptation, ramenée à 0, marge de 1/64, 20 de marge jetés, `dernier_seq` avancé par une sonde jetée), refus `B/2` après toute fin (réinitialisation du pair comprise) et `B` après une violation, fin sans flux sans effet (§8.5.6) | `linkprobe-responder-bucket`, `-credit-exact`, `-drops-free`, `-stall`, `-seq-bound`, `-seq-from-accept`, `-seq-skew`, `-drop-updates-seq`, `-accept-delay`, `-reopen-gap`, `-replay`, `-end-without-stream`, `linkprobe-host-ban`, `-peer-reset-refusal`, `-inbound-flood`, `-inbound-malformed`, `-roles-refusal` ; `TestResponderCreditCapped`, `TestSeqBoundClampsBeforeOpening` ; TLA+ `EchoBound`, `HonestNoViolation`, `BanHolds`, `RateBound` (configuration `LinkProbeAccept`, mutant `LinkProbeNoDropBand`) |
| code de réinitialisation jamais interprété ; jamais de GOAWAY ni de fin de session (§8.5.3, §8.5.8) | par construction : l'interface `Host` ne reçoit aucun code et n'a aucune action de session |
| le chiffre n'entre dans aucune décision (§8.5.5) | porte C5S : test d'architecture (seul `internal/bridge` lit le chiffre) |
| compteurs `sent(C)`, `received(C)` ; `received` lu après la lecture du PROBE, ±1 (§8.5.2, §8.5.6) | lus du transport : tests de l'intégration (porte C5S, simulateur `natNet`), dont celui qui fixe le comportement de `PacketsReceived` à chaque montée de quic-go |
| rôles appliqués à la connexion réelle ; gestionnaire de ressources, 4 + 2 par pair (§8.5.1, §16.1) | tests de l'intégration (porte C5S) |

Sans effet observable, donc sans vecteur (une variante qui les enfreint se comporte comme la règle) :
le plafond `M` (une fenêtre compte au plus 61 échantillons), `dernier_envoi` d'un flux à l'autre
(`B ≥ E`), le retrait des entrées d'`attente` de `seq` plus petit (les plus anciennes sortent en
premier), un crédit rempli à chaque flux (il se remplit en 1,5 s, un flux rouvre 30 s plus tôt au
mieux), et l'écrivain gardé libre après une sonde jetée dans une même lecture (aucune sonde plus
loin dans la lecture ne peut avoir d'écho). Côté décodeur, un type `0x00` ou `≥ 0x80` refusé comme réservé ou comme critique non attribué
donne le même verdict.

### 8.6 Montée en direct : relances de DCUtR sur un lien relayé ([ADR 0045])

**Rôle.** Un lien vers un membre qui passe par un relais essaie de devenir direct tant qu'il le reste.
Aucun message ni identifiant nouveau : la coordination est DCUtR (`/libp2p/dcutr`, spécification libp2p
`relay/DCUtR.md`, §20.6). libp2p n'appelle DCUtR qu'une fois par connexion relayée nouvelle ; un pair qui
redémarre, ou dont l'annonce de `/libp2p/dcutr` est perdue, resterait relayé pour toujours. Cette section
fixe quand un nœud rappelle DCUtR, qui l'appelle, et les bornes qu'un pair peut observer.

**Rôles (règle H-3, H-15).** Un nœud n'initie DCUtR (`DirectConnect`) que sur un circuit **entrant** ; un
nœud qui n'a qu'un circuit sortant compose directement les adresses publiques que le pair a annoncées
(identify), s'il en a, et sinon attend l'autre côté. Avec deux circuits vers le même pair, personne
n'initie : le circuit composé par le PeerID le plus grand est fermé dès qu'aucun flux de session n'y passe
(règle des doublons de §5.1 appliquée aux circuits) ; un circuit donne un seul initiateur. Tant qu'une
preuve de vie de la règle P-15 (§8.7.4) est en cours sur une connexion à ce pair, le nœud attend sa fin avant
cette fermeture : un circuit mort n'est pas un doublon. Une preuve finie sans réponse dans `T_vie` ne retient plus
cette fermeture, et ce circuit n'est plus compté parmi les deux. Toute bascule de flux attend l'accusé du nouveau flux
(§8.7.4, P-6).

**Circuit d'une ronde (règle H-20).** Un nœud ouvre chaque ronde DCUtR qu'il initie sur le circuit qui la cause,
jamais sur la connexion que choisit libp2p. La tentative automatique s'ouvre sur le circuit entrant dont
l'arrivée la déclenche. Un appel du rythme s'ouvre sur le circuit entrant qui a ouvert l'époque en cours, ou, s'il
est fermé, sur le circuit entrant ouvert le plus récent. Si ce circuit se ferme pendant l'appel, l'appel finit et se
classe sur ce qui a été observé. Raison : libp2p préfère le circuit qui porte le plus de flux, donc le plus ancien.
Après un plantage du pair, ce circuit reste ouvert environ 30 s sans être vivant. Une ronde ouverte sur lui y
attendrait tout ce temps, en tenant l'unique appel en cours vers le pair (H-4).

**Connexion tardive (règle H-19).** Un nœud NE DOIT PAS garder une connexion directe qu'il a lui-même ouverte vers un pair si, au moment où elle s'enregistre, il ne tient aucun circuit vers ce pair, ne cherche pas à le joindre et n'a aucune connexion demandée en cours vers lui : il la ferme avant d'y accepter le moindre flux (le pair ne peut donc pas recevoir l'accusé nécessaire à `PeerUp`, §8.7.3–8.7.4) ; une connexion enregistrée
pendant qu'un circuit était tenu est la montée de ce circuit et reste quand il se ferme.

**Session sur la connexion directe (règle H-21, bloc NI5).** Tant que le flux de la session vers un pair passe par un
circuit alors qu'une connexion directe à ce pair est ouverte, le nœud DOIT tenter d'y déplacer la session (passage au
direct, §8.7.4) : à l'arrivée d'une connexion directe, à la fin d'une ouverture ou d'un retrait, et, après chaque
passage abandonné (vers une connexion directe, ou vers le circuit gardé de H-15, pendant lequel une arrivée de
connexion directe n'a pu lancer le sien), de nouveau : le k-ième passage abandonné depuis la dernière remise à zéro
est suivi d'un essai après 1 s · 2^(k−1) (plafond 30 s, ± 25 %), jusqu'à ce que la session soit directe ou
qu'aucune connexion directe à ce pair ne reste ouverte ; un pair oublié ou un nœud fermé n'arme plus d'essai. Il
tient au plus un passage en cours par pair. Le compte k revient à zéro quand une nouvelle connexion directe arrive,
que la session devient directe ou qu'elle change de flux. Un passage n'est pas un appel DCUtR (H-4 à H-11) : il ne
prend aucun jeton. Le nœud consigne chaque passage abandonné avec sa classe (délai, refus, capacité, adhésion,
connexion perdue). Raison : libp2p ne déplace aucun flux (spécification DCUtR : les flux durables sont à recréer) ;
un passage perdu laissait la session sur le circuit jusqu'à sa mort (environ 30 s sans trafic, puis le redémarrage de
la règle L), rien ne le relançant avec deux circuits (H-15) ni après l'unique relance de H-13 (bloc NI5, exécution
49176054304). Coût borné : au pire un flux ouvert et réinitialisé toutes les 30 s par pair, sur une connexion déjà
ouverte ; ce plafond borne aussi un pair qui commet une violation à chaque passage (refus, adhésion invalide) :
passé les cinq premiers essais (1, 2, 4, 8 et 16 s), il n'obtient du nœud qu'un flux toutes les 30 s.

**Rythme (règles H-4, H-6 à H-11, H-13, H-17).** Un nœud conforme :

- NE DOIT PAS avoir plus d'un seul appel en cours vers un même pair ; un appel annulé compte jusqu'à son
  retour ;
- NE DOIT PAS dépasser 12 appels (hors « occupé », `ErrHolePunchActive`) vers un même pair sur toute
  fenêtre d'une heure, soit 8 par heure en régime établi (seau de 4, un jeton de plus toutes les 7,5 min),
  quels que soient les reconnexions, les époques et les événements ;
- espace deux appels vers un pair d'au moins 1 s ; après un appel qui n'a rien envoyé au réseau, attend
  1 s · 2^j (plafond 30 s) ; après un appel qui a poinçonné ou composé en vain, 60 s · 2^k (plafond
  16 min), indéfiniment tant que le pair est voulu et relayé ; chaque attente varie de ± 25 % ;
- avance l'échéance (jamais au-delà de 1 s après le dernier appel) quand identify se termine, que le pair
  annonce `/libp2p/dcutr`, que son propre gestionnaire s'enregistre, qu'un nouveau circuit arrive (une
  nouvelle époque : l'appel en cours est annulé, son résultat ignoré, les échelles remises à zéro) ou que
  ses adresses non relayées changent (ces deux derniers remettent aussi l'échelle lente à zéro) ; aucun
  événement ne rend de jeton ;
- n'appelle sur échelle que si l'application est active (une saisie depuis moins de 5 min) ; les appels
  dus à un événement partent aussitôt ;
- si un appel réussit sans que la session devienne directe en 15 s, tente une fois de la déplacer vers la
  connexion directe (§8.7.4, P-6), puis selon H-21, et classe l'appel comme n'ayant rien envoyé.

La classe d'un appel se décide par ce qui a été observé, jamais par le texte d'une erreur : réussite (une
connexion directe existe après l'appel), occupé, dépensé (au moins une ronde admise ou une numérotation
directe émise), non dépensé, fermé (le service s'arrête).

**Ce qu'un nœud PEUT refuser (règles H-5, H-12, H-16).** Toute ronde, quel que soit l'initiateur (appels du
nœud, tentative automatique de libp2p, côté répondant), passe par le filtre d'adresses de DCUtR ; toute
destination non relayée vers un pair joignable seulement par un relais passe par le contrôleur de
connexions. Un nœud PEUT refuser :

- toute ronde et toute numérotation non relayée avec un non-membre (fenêtre d'invitation, inconnu) : aucune
  adresse publique ne lui est envoyée, il ne prend aucune place dans la file ;
- les rondes avec un membre au-delà de 45 rondes sur toute heure (seau de 9, une de plus toutes les
  100 s) ; il retient au plus 3 adresses par ronde (la première QUIC/IPv4, la première QUIC/IPv6, la
  première TCP/IPv4, publiques et non relayées) ; une adresse sans composant IP4 ou IP6 (un nom :
  `dns`, `dns4`, `dns6`, `dnsaddr`) est écartée avant ce choix, pour qu'un pair ne fasse jamais
  résoudre au nœud un nom de son choix ;
- les destinations non relayées d'un membre au-delà de 174 destinations sur toute heure (seau de 30, une
  de plus toutes les 25 s), ou hors d'une place de la file : 4 places pour tout le nœud, accordées dans
  l'ordre d'arrivée (un ticket par pair), un bail de 75 s, 12 destinations par place, 38 places au plus
  sur toute heure pour tout le nœud (seau de 8, une de plus toutes les 120 s) ; une ronde attend une place
  au plus 20 s, puis abandonne en gardant son rang.

Bornes qui en découlent : par membre byzantin et par heure ≤ 174 destinations, ≈ 5,9 Mo ; par nœud,
toutes origines comptées, ≤ 456 destinations, ≤ 15,5 Mo.

**Pas de détecteur de trou noir (règle H-18).** Les adresses injoignables d'un membre ne peuvent pas couper
les numérotations UDP ou IPv6 honnêtes : un nœud conforme NE DOIT PAS refuser une numérotation UDP (ou IPv6)
parce que les précédentes ont échoué, comme le fait le détecteur de libp2p (moins de 5 succès sur les
100 derniers résultats, sans expiration, quel que soit qui a choisi les adresses). Les seaux ci-dessus bornent
les tentatives inutiles qu'il aurait évitées ([ADR 0045]).

**Erreurs et abus.** Un membre qui initie en boucle reçoit, au-delà de son seau, une ronde sans adresse (le
flux est réinitialisé avant tout paquet de poinçonnage) ; un membre qui se reconnecte ou bascule son
protocole avance les échéances sans jamais rendre de jeton ; un membre qui pointe ses adresses vers une
victime ne lui envoie que ce que ses seaux permettent. Vecteurs : `vectors/directup.json` (classe, rôles,
échelles, seaux, sélection d'adresses ; décodeurs `directup_*`). Modèle : `tla/DirectUpgrade.tla` (S1-S18,
L1-L3, mutants M1-M30 ; bloc HP1c, plantage du pair : S19 `RoundOnLive` pour H-20, S20 `ProofKeepsLive` pour P-15,
S21 `ResolveKeepsLive` pour l'attente de H-15, mutants M31-M33), `alloy/DirectUpgradeRoles.als`.

### 8.7 `/inkwell/sync/2.0.0` : session existante, pair annoncé après son accusé, aucune perte silencieuse (*existant, précisé*, blocs PU1 et NI2br)

Plan : [2026-11-16-pu1-peerup-after-acceptance.md](../plans/2026-11-16-pu1-peerup-after-acceptance.md).
Modèle : [tla/PeerUpAck.tla](tla/PeerUpAck.tla). Vecteurs : [vectors/syncack.json](vectors/syncack.json).
Paquet de référence : `protocol/syncack` (§1.6).

**8.7.1 Rôle.** Jusqu'à la session 2.0 (§5), deux membres synchronisent par la session existante :
chacun ouvre vers l'autre **un** flux unidirectionnel `/inkwell/sync/2.0.0` (l'*ouvreur* y écrit des
trames sync, §16.1 ; le *répondeur* ne fait que les lire). La présente section ajoute à ce flux
un **accusé d'acceptation** : le seul octet que le répondeur écrive jamais sur ce flux. Il prouve
que l'application du pair a accepté le flux, sur une connexion qu'il garde, alors qu'il admettait
l'ouvreur. Le retour de l'ouverture du flux ne le prouve pas : quand le pair a déjà annoncé le
protocole (identify), libp2p ouvre le flux sans attendre la réponse de multistream-select
(négociation optimiste), donc sans aucun octet du pair.


**Demande d'attestations (§6.2, bloc NI2a).** Jusqu'à la session 2.0, ATTEST_WANT(doc) voyage sur le flux sync existant,
canal 0x04 du multiplexeur des trames sync (à côté de REPO 0x01, confiance 0x02, attestations 0x03), corps = doc (1–64 octets,
§5.2) brut, sans trame de session 2.0 : l'opcode 0x0A de la classe CONTROL reste réservé à la session 2.0. Un pair
sans ce canal l'ignore (§1.4.2 ; le multiplexeur jette un canal inconnu) et l'attente du demandeur finit à son
expiration. Une modification non couverte attend dans la file d'AH-3 (mêmes bornes, ordre AH-4), rejugée à chaque
attestation reçue ; à 30 s, refus noté (règle H). Vecteurs : `attestwant.json` ; modèle :
[tla/CoverageHold.tla](tla/CoverageHold.tla).

**8.7.2 Forme (règle P-4).** `ACK = 0x01`, un octet, sans longueur ni champ. Le répondeur l'écrit
une fois, en premier, puis n'écrit plus rien. L'ouvreur lit **exactement un** octet : `0x01` est
l'accusé ; toute autre valeur (`0x00`, `0x02`–`0xFF`) est une violation ; la fin du flux ou sa
réinitialisation avant cet octet est un refus ; tout octet après l'accusé est une violation
(comportement existant : le répondeur n'écrit jamais de données). Aucune valeur n'est ignorable :
rien ne suit l'accusé, une extension prend une majeure (P-7).

**8.7.3 Répondeur (règles P-2, P-3).** À l'arrivée d'un flux `/inkwell/sync/2.0.0`, le répondeur
DOIT, dans cet ordre : (1) le réinitialiser sans rien écrire si le nœud est fermé ; (2) le
réinitialiser **avec le code `0x494B0001`**, sans rien écrire, si le pair n'est pas membre, qu'`Admit` le refuse ou non ;
ce jugement précède toute place de l'ordre ci-dessous, si bien que le troisième flux d'un non-membre reçoit ce code et
non `0x1002`, et la clé de la connexion est déjà jugée (§8.8.10) : le code n'est jamais porté par le refus d'une clé, qui est
une réinitialisation ordinaire suivie de la fermeture de la connexion. Ensuite, le réinitialiser sans rien écrire si le pair
est tenu après une réinitialisation (§16.1) ; (3) le réinitialiser sans rien écrire si la connexion du flux est
fermée ou en cours de fermeture ; (4) écrire `0x01`, en au plus 15 s, sinon réinitialiser.
Une connexion que le répondeur ferme dès son enregistrement (connexion tardive qu'il ne garde pas,
`Admit` qui la refuse) n'accepte aucun flux : aucun accusé n'y est donc jamais écrit. Le répondeur NE DOIT PAS attendre d'avoir lui-même annoncé
l'ouvreur avant d'écrire l'accusé (sinon deux ouvertures croisées s'attendent l'une l'autre) ;
il lit les trames seulement **après** cette annonce (comportement existant, 30 s au plus).

*Ordre des flux entrants (règles P-8, P-9, bloc PU1b).* Une fois l'adhésion jugée (étape (2)) et avant l'accusé, le flux prend une
**place** dans l'ordre des flux entrants de ce pair : une liste, dans l'ordre d'arrivée. Un pair
tient **au plus deux** places, toutes connexions et toutes générations de son état confondues
(`PeerDown` puis `PeerUp` ne les rend pas) ; un flux qui n'en trouve pas est **refusé pour
capacité** : réinitialisé avec le code d'erreur de flux `0x1002` (celui du gestionnaire de ressources
de libp2p, `StreamResourceLimitExceeded`), sans octet, sans `ClosePeer`, sans événement. Un flux ne
livre ses trames que lorsqu'aucun flux devant lui ne tient de place, ou après avoir attendu 60 s
(l'ordre est alors abandonné, comportement existant). Un flux **quitte la liste aussitôt**, où qu'il
soit, quand il se termine sans avoir livré de trame (refusé, accusé non écrit, réinitialisé, fermé
en écriture par l'ouvreur sans trame à lire, ou connexion perdue avant son tour) : ses successeurs sont réveillés et attendent le flux désormais
devant eux, même s'ils attendaient déjà. Un flux qui a livré des trames la quitte une fois lu jusqu'à
sa fin. Rien n'attend pour le compte d'un flux parti. La lecture du flux de tête n'est pas bornée
dans le temps : elle finit avec le flux (fin d'écriture de l'ouvreur, réinitialisation, perte de la
connexion, fermeture du nœud) ; un pair byzantin qui tient un flux ouvert n'y perd que sa propre
place et, après 60 s, l'ordre de ses propres trames.

*Cycle de vie d'un flux entrant (règles P-10 à P-13, bloc PU1c ; voies sync et vrac, §8.1).* Plan :
[2026-11-17-pu1c-inbound-lifecycle.md](../plans/2026-11-17-pu1c-inbound-lifecycle.md). Modèle :
[tla/InboundLifecycle.tla](tla/InboundLifecycle.tla). Chaque flux entrant a **un seul lecteur** pour toute sa vie ;
aucun autre fil ne lit le flux ni ne touche à ses échéances. États : *arrivé* → *refusé* (sans place) ou *acceptation*
(place prise à l'arrivée, avant toute attente ; accusé écrit en 15 s au plus ; la fin se voit à l'échec de cette
écriture) → *attente* → *gardé* → *livraison* ⇄ *bloqué* (budget de réception de la voie plein) → *parti* (il quitte
la liste et réveille son successeur). En attente, le lecteur ne lit que pour **sonder** : au plus **un octet** par
lecture ; l'essai suivant commence **au plus 250 ms** après le précédent ; au plus un octet par période et **256 octets**
gardés en tout. Une lecture qui rend des octets et une erreur garde ses octets, dans l'ordre, avant de traiter
l'erreur ; une échéance n'est jamais une fin, seulement l'occasion de réévaluer le tour, l'annonce et les délais : le
lecteur voit donc son tour et l'annonce du pair en **250 ms au plus**. Une réinitialisation se voit en 250 ms au plus
(elle passe devant les octets en tampon, sur QUIC comme sur yamux) ; une fin **sans octet non lu** se voit aussitôt :
c'est le sens de « sans trame à lire » ci-dessus. Le flux qui finit ainsi sans aucun octet sondé quitte la liste
aussitôt ; s'il a des octets sondés, il est **gardé** : il garde sa place jusqu'à son tour, puis le décodeur livre
toutes les trames entières et jette une dernière trame tronquée (rien de plus n'est livré, ce n'est pas une
violation). Une fin derrière des octets non lus (fin d'écriture après des octets, réinitialisation à taille fiable
RESET_STREAM_AT) se voit à son tour. Au tour, le lecteur efface lui-même son échéance, puis lit les octets sondés et le
flux. **Aucun flux ne réserve ni n'attend le budget de réception avant son tour** (sync : les 256 Mio partagés par
tous les pairs ; vrac : une trame). Bloqué sur le budget, le lecteur est libéré par de la place rendue, par la perte
de **sa** connexion (pas d'une autre connexion du même pair) ou par la fermeture du nœud, et il rend toute
réservation, quelle que soit sa sortie. *Limite de ressources assumée :* sa propre réinitialisation ne se voit
qu'une fois de la place rendue ; tant que le consommateur local est arrêté, ce délai n'est pas borné, et il ne coûte
que la place de ce flux. Sur QUIC, les octets reçus et non lus des flux qui ne sont pas lus (acceptation, attente,
gardé, bloqué) des deux voies d'une même connexion tiennent le crédit de cette connexion : les fenêtres initiales
sont réglées pour qu'une tête en trouve toujours (§16.1, fenêtres QUIC), et la fenêtre initiale de connexion est
réservée au gestionnaire de ressources. Un flux qui arrive, attend son accusé ou est refusé ne tient aucun crédit
chez un pair conforme (l'ouvreur n'écrit qu'après l'accusé) ; une connexion ne porte qu'un pair, donc un pair byzantin
qui remplit des flux refusés ou non acceptés n'affame que ses propres têtes, sans borne de temps : le progrès de la
tête n'est garanti que pour un pair conforme. *Contre-pression assumée entre les
voies :* une tête dont le propre consommateur est arrêté garde sa fenêtre de flux (jusqu'à 10 Mio une fois agrandie) ;
quic-go n'agrandit alors la fenêtre de connexion que si le gestionnaire de ressources l'accorde, et l'autre voie de
cette connexion peut attendre ce consommateur (une indépendance garantie demanderait d'isoler les voies dans le
transport).

*Aucune perte silencieuse (règle P-18, bloc NI2br ; jusqu'à la session 2.0).* Plan :
[2026-12-08-ni2b-inbound-pause.md](../plans/2026-12-08-ni2b-inbound-pause.md). Modèle :
[tla/NoSilentLoss.tla](tla/NoSilentLoss.tla). L'**époque** d'un nœud vers un pair est la vie de l'état de synchronisation
de sa webview pour ce pair ; `#gone` (`peer-disconnected`) la termine et vide `sentHashes` (automerge-repo réencode
l'état au début de la suivante, et l'encodage ne garde que les têtes partagées), si bien que le nœud renvoie ensuite ce
qui manque au pair. Une trame peut se perdre ; elle NE DOIT PAS se perdre en silence : toute trame que X écrit dans une
époque est livrée à l'application de Y, ou l'époque de X prend fin.

*Qui voit une perte redémarre sa propre session.* Le nœud qui voit une perte DOIT redémarrer **sa** session avec ce
pair (`Resync`, règle L, cadencé et regroupé comme OB-6, §16.3) : `PeerDown`, son flux sortant fermé en écriture (FIN,
jamais réinitialisé) et remplacé, puis `PeerUp` après l'accusé du nouveau flux (§8.7.4). Sa webview envoie alors
`arrive`, et l'autre côté, qui avait le pair annoncé, termine son époque avant de répondre `welcome` (§9.3) : la
poignée de main fait redémarrer l'autre côté, sans aucun octet de plus sur le fil. Un redémarrage demandé alors que le flux à remplacer est déjà perdu (la perte de sa connexion l'a vidé ou remplacé entre-temps, ou aucun flux n'est ouvert) reste dû : la prochaine ouverture annonce `PeerDown` puis `PeerUp`, jamais rien. Pertes et côté qui les voit :
- *Receveur Y.* Y DOIT redémarrer quand un flux de session de X qu'il a accepté se termine autrement que par une FIN à
  une limite de trame, qu'il attende son tour ou livre ses trames : réinitialisé par X ou par Y lui-même, perdu avec sa
  connexion (même si une autre vit, dont la fermeture d'une connexion supplantée, P-15, et la fin non lue d'un flux que
  X a fermé après un passage au direct), tronqué, abandonné à `UpWait`. Y DOIT aussi redémarrer avec X, s'il reste
  connecté, quand R-E3 (§8.8.10) jette des trames de X déjà lues et mises en file.
- *Pair non annoncé.* Une trame de X lue alors que Y n'a pas X annoncé (départ, fenêtre d'un redémarrage de Y) est
  jetée ; cette période DOIT se terminer par le `PeerUp` de Y (ou par l'oubli du pair, qui n'a plus de connexion), dont
  l'`arrive` termine l'époque de X.
- *Émetteur X.* Une écriture qui échoue redémarre X (règle L). La fin de son flux de session après l'accusé (perte de
  sa connexion, réinitialisation par le pair) ne le redémarre pas : Y la voit et redémarre (modèle, mutant équivalent
  `SenderNoResync`).
- *Terminaison.* Un redémarrage ferme son flux par une FIN (seule une écriture qui échoue le réinitialise, perte que
  les deux côtés voient) : l'autre côté n'y voit aucune perte et ne redémarre pas.
  Une perte cause donc au plus deux redémarrages (un par côté qui la voit ; s'y ajoute au plus un redémarrage tardif
  par `arrive` gardé, §9.3), et chacun au plus deux `#gone`, le sien et celui que termine son `arrive` (§9.3, bloc
  NI2bw ; trois avant lui ; propriété `RestartsBounded`). Un pair qui termine ses flux sans FIN ne fait que cadencer
  nos redémarrages (OB-6).
- *Accusé du nouveau flux.* Pendant la fenêtre d'un redémarrage, les lecteurs continuent de lire (et de jeter) :
  l'accusé du pair, qui revient sur la même connexion, ne dépend pas de la marge « + 1 fenêtre de flux » de
  l'inégalité du §16.1 (vérifié sans elle, modèle `InboundLifecycleAck`, sous l'équité forte de l'accusé : quic-go
  v0.64.1 sert les flux à tour de rôle) ; cette marge reste un facteur de sûreté.
- *Hors de cette règle :* la voie vrac (§8.1), dont le demandeur redemande toute tranche perdue (son serveur ne garde
  aucun « déjà envoyé ») ; les refus de l'application (règle H, §5.5).

**8.7.4 Ouvreur (règles P-1, P-5, P-6, P-16, P-17).** Un nœud NE DOIT annoncer un pair (`PeerUp`, Annexe A.1)
qu'après avoir lu son accusé sur le flux sortant qui porte la session, que l'ouverture ait été
négociée ou optimiste. L'ouverture du flux et la lecture de l'accusé partagent **un seul** délai de 15 s, compté depuis
l'ouverture et non relancé au retour de l'ouverture (une négociation lente suivie d'un accusé tardif
n'a pas 15 s de plus) ;
à son terme, ou sur un refus ou une violation, le nœud réinitialise le flux et ferme **la connexion qui le porte, et
elle seule** (règle P-16), sans aucun événement. La perte de la connexion qui porte l'ouverture
n'est pas un refus. L'ouverture est perdue quand son erreur est celle de la connexion, quand la connexion du
flux obtenu est fermée, ou, sans flux obtenu, quand toutes les connexions au pair présentes à son début sont
fermées (libp2p le rapporte alors par un « connection failed » qui ne nomme aucune connexion) : le flux se termine
sans fermeture ni événement, et une autre connexion utilisable au pair ouvre son propre flux (action `StreamLost`
de `tla/PeerUpAck.tla` ; bloc E2E3, défauts vus par `TestOpenWindow` et `TestLanAskAndAnswer` le 2026-11-22). Une
connexion qui arrive vers un pair connecté sans flux de session ni ouverture en cours ouvre ce flux, qu'un
changement d'état du pair soit signalé ou non, et il en va de même de toute autre connexion encore ouverte après la
fermeture de celle de l'ouverture ou du flux de la session (règle P-17) : libp2p lit l'état du pair au moment d'émettre, si bien qu'une
connexion qui en remplace une perdue avant que la perte soit signalée n'émet aucun événement, et la fermeture d'une
connexion parmi plusieurs n'en émet pas non plus (action `StartOpen`, permise dès qu'une connexion est utilisable ;
propriété L3 `NeverStranded` de `tla/CloseScope.tla`). Sans cela, le pair resterait connecté sans flux ni ouverture,
et tout envoi vers lui attendrait sans fin.

**Portée d'un échec (règle P-16, bloc PU1d).** Le nœud ouvre le flux de la session sur une connexion **précise**,
qu'il nomme avant l'ouverture : celle dont l'arrivée cause l'ouverture, sinon celle que libp2p choisirait. Il ouvre
le flux sur cette connexion même (un flux de la connexion, non un flux du pair dont la pile choisit la connexion), si
bien qu'un échec survenu avant que l'ouverture rende un flux (délai, négociation refusée) nomme toujours la connexion
à fermer (propriété S7 `OpeningNamed`) ; un nœud qui ne la connaîtrait pas ne pourrait que les fermer toutes. Un refus,
une violation ou la fin du délai de cette ouverture, ou du flux de la session une fois accusé (octet après l'accusé,
fin ou réinitialisation par le pair sur une connexion vivante), ferment cette connexion et elle seule, sauf le refus pour adhésion, qui ne ferme rien
(§8.7.4, « Trois sortes de refus ») ; le nœud NE
DOIT PAS fermer pour cela ses autres connexions au pair (`ClosePeer`). Une autre connexion utilisable ouvre alors son
propre flux (P-17), sans événement (P-18 : le receveur, qui voit la fin du flux, redémarre) ; sans autre connexion, la fermeture mène à `PeerDown` si le pair était annoncé.
Seuls le retrait de l'admission (le pair n'est plus admis : `Drop`) et la fermeture du nœud ferment toutes les connexions au pair.
Raison : l'accusé ne prouve l'acceptation que d'un flux sur une connexion (P-4) ; son absence ne prouve rien de plus.
Un délai écoulé peut venir du chemin (circuit d'un relais qui ne transmet plus, connexion morte que libp2p préfère
parce qu'elle porte le plus de flux, §8.6) et non du pair ; un tiers (le relais) ou une connexion morte ne doivent
pas faire fermer une connexion directe vivante, obtenue au prix d'appels DCUtR comptés (§8.6). La connexion plus
ancienne gardée comme chemin de repli par P-15 ne sert que si l'échec de l'ouverture sur la plus récente la laisse
ouverte. Deux ouvertures croisées restent indépendantes (§8.7.5) : l'échec de la sienne ne ferme jamais une autre connexion
qui porte la session accusée du pair (propriété S6 `CrossedIndependent`). Un refus dû au pair lui-même (il ne nous
admet pas, il ne parle pas `/inkwell/sync/2.0.0`) se répète sur chaque connexion : elles se ferment une à une, une
ouverture chacune, au plus autant que de connexions au pair (deux en régime, §16.1) ; un pair byzantin ne fait fermer
que ses propres connexions, comme avant.

**Connexion supplantée (règle P-15).** Quand une connexion vers un pair s'enregistre et est gardée (H-19), chaque
connexion plus ancienne encore ouverte vers ce pair DOIT prouver qu'elle vit. Le nœud ouvre, sur cette connexion
précise, un flux `/ipfs/ping/1.0.0` et y écrit 32 octets. Tout octet reçu du pair sur cette connexion dans les
`T_vie` = 5 s qui suivent l'enregistrement est une preuve : un écho, un refus de négociation ou une
réinitialisation. Une connexion qui prouve qu'elle vit reste ouverte, et rien ne change. Une connexion sans preuve
est fermée, mais seulement une fois que la nouvelle porte un flux `/inkwell/sync/2.0.0` accusé, dans un sens ou
dans l'autre. Tant que l'ouverture sur la nouvelle connexion attend son accusé (15 s au plus, §8.7.4), l'ancienne
reste le chemin de repli. Seule une connexion plus récente encore jugée vivante lève cette attente : accusée, et dont la
preuve n'est pas restée sans réponse (la plus récente, dont la preuve est abandonnée, n'est jamais jugée). Une connexion
plus récente accusée mais elle-même muette ne compte pas : avec elle, l'ancienne reste ouverte tant que la plus récente
attend son accusé. La fermer ferait annoncer à tort la perte du pair (`PeerDown`) si cette ouverture
échouait. La fermeture a donc lieu à la plus tardive de ces deux échéances : `T_vie`, ou l'accusé sur la nouvelle
connexion. Si la nouvelle connexion se ferme avant cet accusé, la preuve est abandonnée et l'ancienne connexion
reste ouverte. Les flux d'une connexion ainsi fermée finissent comme des flux perdus avec leur connexion : la
session se rouvre ailleurs, sans `ClosePeer` ni événement, et un flux entrant qui n'a rien livré quitte l'ordre
(§8.7.3). Le nœud NE DOIT PAS fermer ainsi la connexion la plus récente, ni sa seule connexion au pair. Il tient
au plus une preuve en cours par connexion. Raison : un pair conforme ne compose que vers un pair auquel il n'est
pas relié, donc une connexion nouvelle signale que l'ancienne a pu mourir sans être fermée. Ni QUIC (30 s
d'inactivité) ni le multiplexeur (30 s) ne le voient plus tôt. `T_vie` vaut deux fois l'aller-retour de 2,5 s à
partir duquel un lien est « mauvais » (§8.5.7). Un pair qui ouvre des connexions en boucle ne fait envoyer que
32 octets par connexion plus ancienne, et ne ferme que ses propres connexions. Une connexion prouvée vivante l'est
pour la connexion qui a causé sa preuve : une autre plus récente la fait prouver de nouveau. Une preuve que le nœud
n'a pas pu mener jusqu'au pair (son propre gestionnaire de ressources refuse le flux, par exemple) ne donne aucun
verdict : la connexion n'est pas jugée sur elle et reste ouverte, comme une connexion qui a prouvé qu'elle vit, et
seule une connexion plus récente la fait prouver de nouveau. Une défaillance locale n'est jamais le silence du pair.
La fermeture se décide sur les connexions telles qu'elles sont quand elle a lieu : si la connexion plus récente
accusée s'est fermée entre-temps, l'ancienne reste ouverte.

Trois sortes de refus (règles P-8, P-16, blocs PU1b et PQ1d2c5), pour toute ouverture (flux de la session, flux rouvert,
passage au direct) : une réinitialisation avant l'accusé portant le code `0x1002` est un **refus pour
capacité** : le nœud réinitialise son flux, garde sa session et ses connexions et rouvre après une
attente (50 ms, doublée, 1 s au plus), dans le même délai de 15 s compté depuis la première ouverture ;
une réinitialisation portant `0x494B0001` est un **refus pour adhésion** : le
nœud ne ferme rien, n'attend rien et ne réessaie pas de lui-même ; l'ouverture reste **en attente** (suspendue) jusqu'à
(a) un changement d'attente chez lui (R-E4, §8.8.10), (b) un flux de projet de ce pair accepté et accusé, (c) une nouvelle
connexion à ce pair (P-17) ; `PeerDown` s'il était annoncé et n'a plus de session accusée ; une ouverture en attente
prend fin avec la dernière connexion du pair, et ne retient rien d'autre ; un réveil (a) ou (b) reçu pendant que l'ouverture attend encore sa réponse annule la suspension que son refus causerait, et l'ouverture est refaite aussitôt, une fois ; pour un passage au direct, l'envoi d'un flux vrac, le refus pour
adhésion abandonne le passage ou fait échouer l'envoi, sans rien fermer. Le code est envoyé après le jugement de la clé,
dans le TLS de bout en bout : un relais ne peut le forger ; perdu (la remise est au mieux), l'ouvreur retombe sur le refus
ci-dessous, qui est sûr. Toute autre réinitialisation avant l'accusé, ou la fin du flux, est un **refus**
(P-16 ne couvre que ces refus-là). Portée des
fermetures : un refus, une violation ou la fin du délai (refus pour capacité compris) ferment la
connexion de l'ouverture, et elle seule (P-16), **pour l'ouverture du flux de la session ou d'un flux rouvert** ;
**pour un passage au direct**, les mêmes causes n'abandonnent que le passage (flux réinitialisé,
session inchangée, aucun événement, ci-dessous et §8.7.5) ; un refus pour capacité ne ferme jamais
rien par lui-même. Un flux rouvert alors que le pair est déjà
annoncé (règle L, perte d'écriture) attend aussi son accusé avant de porter des trames, sans
nouvel événement. Le passage du relais au direct (remplacement du flux relayé par un flux sur
une connexion directe, sans événement) ne remplace le flux de la session par celui de la connexion
directe qu'après l'accusé de ce dernier ; sans accusé, le nouveau flux est réinitialisé et la
session reste où elle est, sans événement ; un passage abandonné est retenté selon H-21 (§8.6). Toute règle qui dit « la session a quitté le circuit »
s'entend donc après ce remplacement.

**8.7.5 Machines à états.**

| Ouvreur, flux de la session | Entrée | Sortie, action |
|---|---|---|
| Ouverture | retour de l'ouverture | Attente (rien d'annoncé) |
| Ouverture, Attente | échec, refus, violation, 15 s écoulées | Fermé : flux réinitialisé, connexion nommée de l'ouverture fermée, elle seule (P-16), aucun événement ; ouverture sur toute autre connexion encore ouverte après la fermeture de celle de l'ouverture (P-17) |
| Ouverture, Attente | connexion de l'ouverture perdue | Fermé : flux terminé, sans `ClosePeer` ni événement ; ouverture sur une autre connexion utilisable s'il y en a une |
| Fermé, pair connecté | nouvelle connexion, signalée ou non par un changement d'état du pair ; ou toute autre connexion encore ouverte après la fermeture de celle de l'ouverture | Ouverture sur cette connexion (P-17) |
| Attente | réinitialisation `0x1002` (capacité) | Ouverture d'un nouveau flux après l'attente, dans les 15 s ; session inchangée |
| Attente | réinitialisation `0x494B0001` (adhésion) | En attente : flux réinitialisé, rien de fermé, aucun minuteur ; `PeerDown` si le pair était annoncé ; reprise à un changement d'attente (R-E4), un flux de projet de ce pair accepté, une nouvelle connexion (P-17) |
| Attente | `0x01` | Ouvert : `PeerUp` si le pair n'était pas annoncé |
| Ouvert | octet reçu ; fin ou réinitialisation par le pair, connexion vivante | violation ou refus : flux réinitialisé, sa connexion fermée, elle seule (P-16) ; ouverture sur une autre connexion utilisable (P-17), le pair reste annoncé |
| Ouvert | flux perdu, connexion vivante | Ouverture d'un nouveau flux (le pair reste annoncé) |
| Ouvert | connexion du flux fermée faute de preuve (P-15) | comme « flux perdu » : ouverture sur une connexion utilisable, sans événement |
| tout état | plus de connexion ni de flux | `PeerDown` si le pair était annoncé |

| Ouvreur, flux d'un passage au direct | Entrée | Sortie, action |
|---|---|---|
| Ouverture, Attente | échec, refus, violation, 15 s | abandon : flux réinitialisé, session inchangée, aucun événement ; nouveau passage selon H-21 |
| Attente | réinitialisation `0x1002` (capacité) | nouvel essai après l'attente, dans les 15 s, sinon abandon |
| Attente | réinitialisation `0x494B0001` (adhésion) | abandon, sans rien fermer |
| Attente | `0x01` | remplacement du flux de la session (sans événement, ordre des trames gardé) |

| Receveur Y, flux de session de X accepté (P-18) | Entrée | Action |
|---|---|---|
| en attente ou en livraison | FIN à une limite de trame | rien : tout a été lu |
| en attente ou en livraison | toute autre fin : réinitialisation par X ou par Y, perte de sa connexion (une autre vivante ou non, P-15 compris), troncature, abandon à `UpWait` | Y redémarre sa propre session avec X (`Resync`, cadencé, OB-6) |
| mis en file | trames jetées par R-E3 (§8.8.10) | Y redémarre sa session avec X s'il reste connecté |
| en livraison | trame lue alors que X n'est pas annoncé chez Y | trame jetée ; la période se termine par le `PeerUp` de Y, dont l'`arrive` termine l'époque de X |
| en attente de son tour | 60 s (ordre abandonné) | rien : aucune trame jetée |

Un successeur accusé qu'X écarte avant de l'installer (la session d'X a changé pendant son ouverture) se termine par une
FIN, jamais par une réinitialisation : rien n'y a été écrit, et Y lirait une réinitialisation comme une perte (deuxième
ligne) et redémarrerait sa session pour rien.

Deux ouvertures croisées sont indépendantes : chaque côté accuse le flux de l'autre sans attendre
(8.7.3). Redémarrage d'une connexion : tout recommence sur la nouvelle, aucune mémoire d'accusé.

**8.7.6 Erreurs et débit.** Valeur fausse, octet de trop : violation, comme ci-dessus. Pair muet :
15 s, puis la connexion de l'ouverture est fermée (P-16) ; muet sur chacune, il les perd une à une, 15 s chacune. Inondation : un accusé par flux, et les flux sync par pair restent bornés
par le gestionnaire de ressources (4 par pair), dont deux au plus tiennent une place dans l'ordre
(§8.7.3) ; un pair qui ouvre puis réinitialise des flux en boucle ne garde ni place ni attente :
chaque flux parti sans trame quitte l'ordre aussitôt ; l'accusé n'est jamais répété ni rejoué (il vit
dans un flux chiffré et authentifié de la connexion). Un pair qui termine ses flux sans FIN pour nous faire
redémarrer (P-18) ne fait que cadencer nos redémarrages (OB-6 : environ 15 en 10 minutes), chacun un échange Automerge
par document partagé depuis les têtes partagées ; il n'obtient rien de plus qu'en envoyant des têtes vides (§5.5).

**8.7.7 Sécurité et confidentialité.** L'accusé ne transporte rien : il est authentifié par la
connexion (TLS 1.3, §3.1) et lié au flux par le multiplexeur ; un tiers ne peut ni le
forger ni le rejouer. Il ne prouve l'admission par le pair que si le pair est **conforme** : un pair
byzantin peut écrire `0x01` sans appliquer `Admit`. La garantie de l'ouvreur reste donc sa propre
admission locale, vérifiée avant d'ouvrir le flux et avant d'accepter les trames du pair (§8.7.3) ;
l'accusé ajoute seulement qu'un pair conforme a accepté **ce** flux. Un membre byzantin peut accuser puis se taire : c'est une session réelle,
brève ou muette, déjà bornée par les règles existantes (L, H, délais d'écriture) ; il ne peut pas
se faire annoncer sans avoir été admis par nous (on n'ouvre que vers un pair admis). L'accusé
n'apprend rien de nouveau au pair : un pair admis l'apprend par la session elle-même, un pair non
admis reçoit une réinitialisation, comme avant.

**8.7.8 Interopérabilité.** L'identifiant passe de `/inkwell/sync/1.0.0` à `/inkwell/sync/2.0.0`
(changement incompatible, §1.4) ; `1.0.0` n'est plus servi ni ouvert (bascule nette : aucune
version publiée ne le parle). La règle P-18 (bloc NI2br) ne change ni octet ni identifiant : elle porte sur la
réaction de chaque bout à la fin d'un flux et sur la poignée de main de la webview (§9.3). Face à un appareil qui ne connaît que `1.0.0`, multistream-select
répond `na` : l'ouverture échoue, sa connexion est fermée (P-16), aucun événement. Le flux vrac (§8.1) ne s'ouvre
qu'après `PeerUp` ; depuis le bloc PU1c il porte le même accusé (`/inkwell/bulk/2.0.0`). Dans la session 2.0 (§5, §11.1), le HELLO du pair joue ce rôle :
un nœud n'entre pas en Actif au retour de l'ouverture d'un flux, seulement sur des HELLO valides.

**8.7.9 Conformité.** Aucune perte silencieuse (bloc NI2br, P-18) : modèle `NoSilentLoss` (deux pairs, deux voies
FIFO qui portent aussi la poignée de main, le budget d'`arrive` et sa relance) : `NoSilentLoss`, `Quiesces`,
`LossRestartsSender`, `RestartsBounded`, `NoPingPong`, et depuis le bloc NI2bw `OneEpochPerOpen` et `Answered` (§9.3),
une configuration symétrique (les deux pairs écrivent et retiennent : `NoSilentLossSym`), dix-sept mutants (dont
l'`arrive` d'un pair annoncé sans `#gone`, la fin sans FIN ignorée par le receveur, la relance oubliée, l'`arrive`
tardif répondu par un `welcome`, le `welcome` qui termine une époque, l'attente du `welcome` avant d'annoncer, l'`arrive`
de fin de pause parti d'une époque vivante) et six témoins ;
`InboundLifecycleAck` : `AckDeliverable` sans la marge ; tests Go nommés de chaque chemin de perte et du côté qui le
voit, tests de la webview `receiver-restart.test.ts` (vrais adaptateurs) et `restart-resends.test.ts` (automerge-repo
nu) ; aucun vecteur (aucun octet propre) ; porte `gates/NI2br.toml`. Cycle de vie des flux entrants (bloc PU1c) : vecteurs `inbound.json` (décodeurs
`inbound_lifecycle`, `inbound_probe`, `quic_window`, portée `transport`) ; modèle `InboundLifecycle` (les deux voies à
la fois, un crédit de connexion partagé) : `Places`, `Order`, `WaitNoBudget`, `ReservationsReturned`,
`FinFramesDelivered`, `ArrivingHoldsNothing`, `EmptyLeaves`, `NoBlindWait`, `BlockedFreed`, `HeadProgresses` (« à terme » : les bornes de temps sont prouvées par les tests Go à horloge contrôlée), mutants QC1–QC8 (place après
l'attente de l'annonce, flux parti qui attend son prédécesseur, sonde aveugle après un octet, budget pris en attente,
préfixe jeté devant une trame tronquée, attente du budget non annulée par la perte de la connexion, chaîne vrac,
fenêtre de connexion trop petite), quatre témoins ; porte `gates/PU1c.toml`. Ordre des flux entrants (bloc PU1b) : vecteurs `syncorder.json` (décodeurs
`sync_order`, `sync_refusal`, portée `transport`) ; modèle `SyncOrder` : `Places`, `Order`,
`SessionKept`, `Budget`, `EmptyLeaves`, `AllDelivered`, `SessionResumes`, mutants Q1–Q5 (pas de réveil,
place gardée sans trame, `ClosePeer` sur un refus pour capacité, trois places, fin d'écriture sans trame qui garde
sa place) ; porte
`gates/PU1b.toml`. Vecteurs `syncack.json` (décodeurs `sync_ack`, `sync_ack_responder`,
`sync_ack_opener`, portée `transport`) ; décodeur `syncack.ReadAck` fuzzé (`FuzzReadAck`) ; modèle
`PeerUpAck` : invariants S1 `UpAfterAccept`, S2 `SessionOnAccepted`, S3 `NoUpOnRefused`, vivacité
L1 `BothUp`, L2 `OpenResolves`/`MoveResolves`, mutants M1–M5 (annonce au retour de l'ouverture,
accusé avant l'admission, accusé après sa propre annonce, passage sans accusé, accusé sans la
connexion), et pour le délai et l'accusé de ce flux S4 `Budget`, S5 `NoUpFromStuck` (répondeur bloqué dans son
traitement), mutants M6–M8 (délai qui attend le silence du flux, accusé compté par connexion seulement,
budget relancé au retour de l'ouverture), quatre témoins (M1–M8 en tout). Tests Go nommés par règle : porte `gates/PU1.toml`.
Connexion supplantée (bloc HP1c, P-15) : vecteurs `supersede.json` (décodeur `sync_supersede`, portée `transport`),
décision de référence `syncack.Supersede`, fuzzée (`FuzzSupersede`) ; modèle `tla/Supersede.tla`, qui étend
`PeerUpAck` sans le modifier : `SupersededBounded`, `LiveKept`, `FallbackKept`, `NeverCloseSole`, vivacité
`SessionLeavesDead`, mutants MS1–MS4 (aucune preuve, fermeture à l'échéance quelle que soit la réponse, fermeture
sans attendre l'accusé de la nouvelle connexion, fermeture de la seule connexion), trois témoins.
Admission des connexions (bloc RF1, §16.1, RF-1 à RF-6) : vecteurs `admit.json` (décodeur `admit_ledger`, portée
`transport`), registre de référence `protocol/admit`, fuzzé (`FuzzLedger`) ; modèle `tla/RelayFanout.tla`.
Portée d'un échec et ouvertures sans événement (bloc PU1d, P-16, P-17) : vecteurs `syncack.json` et `syncorder.json`
(issue `close_conn`, action `close_conn`) ; refus pour adhésion (bloc PQ1d2c5) : vecteurs `sync_refusal` de `syncorder.json` (action `park`) ; modèle `tla/CloseScope.tla`, qui étend `PeerUpAck` sans le modifier :
S6 `CrossedIndependent`, S7 `OpeningNamed`, vivacité L3 `NeverStranded`, mutants MC1 (`ClosePeer` sur un échec), MC2
(ouverture seulement sur un changement d'état du pair) et MC3 (connexion nommée seulement au retour de l'ouverture),
trois témoins.

### 8.8 `/inkwell/linkproof/1.0.0` : preuve de lien hybride (*proposé*, bloc PQ1f, [ADR 0049])

TLS authentifie une connexion par la clé Ed25519 des deux bouts (§1.4.3, §17) : un adversaire quantique qui forge
Ed25519 peut se tenir au milieu, présenter l'identité de l'un à l'autre et relayer. Chaque bout d'une connexion entre deux
nœuds prouve donc, sous la signature composite du §3.5, qu'il détient sa clé ML-DSA-65 **et** qu'il est le bout TLS de
**cette** connexion : il signe la liaison de canal `tls-exporter` de [RFC 9266], son rôle TLS et les deux identités.
Un relais (deux connexions, deux exportateurs), un rejeu (une autre connexion), un reflet (la preuve de l'autre bout)
ou une preuve sous une autre clé sont refusés. Modèle : [alloy/LinkProof.als](alloy/LinkProof.als) (§8.8.9).

#### 8.8.1 Message

```
link_proof {
  version  u8      = 1
  sigalg   u8      §3.5 : 2, deuxième octet ; fixe la taille de key et de sig
  role     u8      rôle TLS de l'émetteur : 1 client | 2 serveur
  key      [1952]  la clé ML-DSA-65 de l'émetteur
  sig      [3373]  signature composite (§3.5), domaine link-proof (ctx « inkwell/link-proof/v2 »)
}                   5328 octets exactement avec sigalg 2
M = role u8 || cb [32] || id_client [32] || id_serveur [32]
```

- `cb` est l'exportateur de la connexion selon [RFC 9266] : étiquette ASCII `EXPORTER-Channel-Binding`, contexte vide,
  32 octets ([RFC 8446 §7.5]). `id_client` et `id_serveur` sont les clés Ed25519 que la poignée de main TLS de cette
  connexion a authentifiées (les PeerID, §3.1), dans cet ordre quel que soit l'émetteur.
- La clé composite de la vérification est `key || id_émetteur` (§3.5) : la moitié Ed25519 est l'identité TLS de
  l'émetteur, la moitié ML-DSA la clé qu'il prouve détenir.
- Le **rôle** est celui de la poignée de main TLS (client ou serveur, QUIC comme TCP et circuit), pas le sens de
  l'appel libp2p : il est toujours distinct d'un bout à l'autre d'une même connexion, y compris après une montée en
  direct (§8.6), où les deux bouts ont appelé.

#### 8.8.2 Déroulement et machine à états

- Une connexion entre deux **nœuds** (pas vers un relais circuit v2, qui ne parle aucun protocole `/inkwell/*`) est
  prouvée avant tout autre protocole `/inkwell/*`. Le **client TLS** ouvre le flux `/inkwell/linkproof/1.0.0` dès la
  connexion sécurisée (après le contrôle du groupe hybride, §1.4.3) ; chaque bout y écrit sa preuve aussitôt, sans
  attendre celle de l'autre, lit celle de l'autre (5328 octets exactement), la vérifie (§8.8.3), puis ferme son côté.
- Un nœud **NE DOIT** ouvrir aucun autre flux `/inkwell/*` sur une connexion avant d'avoir vérifié la preuve de son
  pair. Un flux `/inkwell/*` reçu avant ce moment **n'est pas lu** : il attend la fin de la vérification (le pair a pu
  finir la sienne plus tôt), puis est servi si elle réussit, ou disparaît avec la connexion sinon.
- **Borne des flux tenus.** Leur nombre est celui que la limite de flux par pair et par sens permet déjà (§16.1, ligne
  « flux par pair et par sens » : un par classe, salon 4), sans constante nouvelle ; un flux de plus est refusé comme
  à l'ordinaire. Rien n'en est lu : ce qu'ils retiennent est ce que le contrôle de flux du transport laisse le pair
  envoyer sans lecture, la **fenêtre initiale** de chaque flux, et sur QUIC au total la fenêtre initiale de la
  connexion (§5.1, « Fenêtre de connexion » ; une fenêtre ne grandit qu'avec ce qui est lu), le tout pendant
  `D_proof` au plus.
- `D_proof` = 10 s depuis la connexion sécurisée : une preuve absente, incomplète ou non vérifiée à cette échéance
  ferme la connexion.

```
client : sécurisée ──► ouvre le flux, écrit sa preuve ──► lit, vérifie ──► prouvée ──► autres flux /inkwell/*
serveur : sécurisée ──► flux reçu, écrit sa preuve ─────► lit, vérifie ──► prouvée ──► sert les flux tenus en attente
           tout échec (§8.8.3, §8.8.4), « na » ou D_proof ──► connexion fermée (aucun repli)
```

#### 8.8.3 Vérification (normatif)

Le receveur, de rôle TLS `r`, accepte la preuve de son pair si et seulement si, dans cet ordre (§1.3, §5 de
[README](README.md) : taille, forme, signature, droits) :

1. elle fait 5328 octets, `version` = 1, `sigalg` = 2, `role` est l'autre rôle que `r` (`#lp-reflected`,
   `#lp-role-zero`) ;
2. la signature composite de `M`, recalculé avec **son propre** `cb` et les identités de **sa** connexion, vérifie sous
   `key || id_pair` (§3.5, verdict exact) (`#lp-relay-other-exporter`, `#lp-replay-earlier-connection`,
   `#lp-ids-swapped`, `#lp-other-peer`, `#lp-ed25519-of-other`) ;
3. `key` est la clé attendue pour ce pair, quand il en a une :
   - un pair qui est membre d'un projet hybride que le receveur détient : `liée(liste stockée, id_pair)` de ce projet
     (§4.11.3), pour **chacun** de ces projets ; une seule différence suffit à refuser (`#lp-wrong-key`) ;
   - l'hôte d'un salon que le receveur rejoint : la clé dont le ticket v2 épingle l'empreinte SHA-256 (§8.3, bloc
     PQ1d2b) (`#lp-pin`, `#lp-pin-mismatch`) ;
   - sinon (inconnu, appareil qui rejoint vu de l'hôte) : aucune ; la preuve établit seulement que le pair détient
     `key`, et c'est cette clé, et nulle autre, que l'hôte inscrit dans l'Add qui l'admet (§4.11.2, PQ1d2b).

   Les deux premiers cas peuvent valoir ensemble (l'hôte d'un salon est aussi membre d'un projet hybride que le
   receveur détient) : `key` doit alors satisfaire chacun, la clé liée **et** l'épingle (bloc PQ1d2b2).

La clé prouvée est attachée à la connexion ; les couches au-dessus (salon, liste des membres) la lisent là, jamais dans
un message qu'elles reçoivent ensuite. La règle 3 vaut à la preuve **et** à chaque flux, sous l'attente du moment
(§8.8.10).

#### 8.8.4 Erreurs et débit

- Tout écart du §8.8.3 (taille, version, `sigalg` autre que 2, rôle, signature, clé) est une **violation** : la
  connexion est fermée, l'échec compté et dit (« lien non prouvé »). Il n'y a **aucun repli** : pas de connexion
  classique, pas de nouvel essai sur la même connexion ; le pair peut rappeler, et la nouvelle connexion se prouve à
  nouveau (§8.6, IV-5 reprennent comme après toute fermeture).
- Un second flux `/inkwell/linkproof/1.0.0` sur une même connexion est réinitialisé sans effet ; des octets au-delà
  des 5328 de la preuve sont une violation.
- Le flux est ouvert par le client TLS (§8.8.2) : un flux `/inkwell/linkproof/1.0.0` que le serveur TLS ouvre est une
  violation, la connexion est fermée.
- Un pair qui ne connaît pas ce protocole (multistream-select répond `na` au client TLS) ferme la connexion **aussitôt**,
  sans attendre `D_proof` : il n'y a rien à attendre, et aucun état ambigu ne reste.
- Débit : une preuve par connexion et par bout ; les connexions non prouvées sont comptées comme des connexions non
  vérifiées (§16.1) ; la vérification coûte environ 160 µs (ADR 0048).

#### 8.8.5 Sécurité et confidentialité

- **Menace** : les écrivains byzantins du §17, plus un adversaire quantique qui forge toute signature Ed25519 (donc
  toute identité TLS) mais aucune ML-DSA-65 qu'il ne détient pas, et qui relaie, rejoue et renvoie les preuves.
- **Relais** : l'adversaire au milieu termine deux connexions TLS, aux exportateurs différents ; la preuve d'un bout
  honnête porte le sien, que l'autre bout ne retrouve pas. **Rejeu** : chaque connexion TLS 1.3 a son exportateur
  (aucune reprise de session : §1.4.3). **Reflet** : le rôle de l'émetteur est signé. **Autre clé** : un adversaire
  au bout d'une connexion signe correctement sous sa propre clé ML-DSA, que la règle 3 refuse dès qu'une clé est
  attendue (propriété `NoImpersonation`, §8.8.9).
- **Résiduels** : (1) une connexion prouvée avant que l'attente n'existe ne porte rien que l'attente courante refuse (§8.8.10) ; (2) un inconnu n'a pas de clé attendue : la preuve ne dit
  pas qui il est, seulement que la clé qu'il présente est la sienne et celle de cette connexion ; (3) la sécurité
  repose aussi sur l'échange de clés hybride (§1.4.3) : la preuve lie un canal qu'un adversaire quantique ne lit pas.
- **Confidentialité** : la clé ML-DSA-65 est publique comme le PeerID et voyage dans les ops qui admettent l'appareil
  (§4.11) ; la montrer à un pair qui se connecte ne relie rien de plus que le PeerID déjà.

#### 8.8.6 Compatibilité

Identifiant `/inkwell/linkproof/1.0.0`, négocié par multistream-select à l'intérieur du canal chiffré (§1.4.3) ; une
version future aura un nouvel identifiant. La preuve est exigée, sans capacité optionnelle ni repli (une règle de
sécurité ne se négocie pas, §5.4) : aucune version publiée ne se synchronise, et tous les appareils passent ensemble
(PQ1b, PQ1e l'ont déjà fait). Un `sigalg` non attribué ne prouve rien : la connexion est fermée (`#lp-sigalg-unknown`).

#### 8.8.7 Bornes

5328 octets par preuve, `D_proof` = 10 s (§16.1, ligne « preuve de lien »).

#### 8.8.8 Conformité

`linkproof.json` (`proposed`), décodeur `link_proof+verify` : entrée la preuve ; `context` : `cb_hex` (l'exportateur
du receveur), `client_hex` et `server_hex` (les identités TLS), `verifier_role` (`client` ou `server` : le rôle du
receveur), et, quand une clé est attendue, `expected_key_hex` (la clé ML-DSA-65 liée) ou `expected_key_sha256` (une
épingle de ticket) ; `verdict` accept ou reject. Exécuteur de référence indépendant du générateur :
`protocol/cmd/vectors/linkproof_test.go` (`TestLinkProofVectors`). Le décodeur est fuzzé ; la porte du bloc passe ces
vecteurs en `enforce`. `linkproof.json` porte aussi le décodeur `link_scope` (`proposed`, portée `transport`) :
`events`, un script par identité (`connect`, `proof_end`, `change`, `open`, `attempt`, `lose`), chaque pas avec son
verdict attendu ; exécuteur de référence `protocol/conformance` (`linkscope.go`) et nœuds réels
(`TestLinkScopeVectorsOnNodes`).

#### 8.8.9 Modèle

[alloy/LinkProof.als](alloy/LinkProof.als) (portée 4, `mise run alloy`) : `NoImpersonation` (une preuve qu'un bout
honnête accepte vient du vrai bout de la connexion, l'appareil dont l'identité est présentée) ; explorations
`HonestPair`, `RelayRefused`. Mutants (`scripts/alloy_check.py`, chacun pris) : exportateur non vérifié (relais) ;
toute connexion entre les mêmes identités (rejeu) ; rôle non vérifié (reflet) ; clé non comparée à la clé attendue.

#### 8.8.10 Portée d'une connexion prouvée (normatif, bloc PQ1d2c5)

Un flux `/inkwell/*` autre que `/inkwell/linkproof/1.0.0` est dit *de portée*. Il y en a deux sortes : le *salon*
(`/inkwell/lobby/2.0.0`), ouvert à un inconnu tant qu'aucune clé n'est attendue, et le *projet* (`/inkwell/sync/2.0.0`,
`/inkwell/bulk/2.0.0`, le flux de remplissage des simulations), réservé à un membre. La sonde de lien
(`/inkwell/linkprobe/1.0.0`) n'est pas un flux de projet : elle passe la comparaison de clé de R-E1 et non la condition
de membre. L'**attente** `E(P)` de l'identité P est, à l'instant considéré, la clé que la liste ouverte lie à P s'il en
est membre (§4.11.3) et celle qu'épingle une arrivée en cours (§8.3), les deux s'il y a lieu (§8.8.3 règle 3) ; elle
admet une clé quand celle-ci égale chaque clé attendue, et une attente vide admet toute clé prouvée. Une seule fonction
en décide, à la preuve et à chaque porte. La **clé prouvée** `clé(c)` est la clé ML-DSA-65 que le pair a prouvée sur la
connexion c ; elle est gardée avec c et disparaît avec elle.

- **R-E1 (porte).** Un flux de portée n'est ouvert ou accepté sur la connexion c que si la preuve de c a été vérifiée et
  que `E(P)` admet **à présent** `clé(c)` ; un flux de projet exige en outre que P soit membre à présent. La clé
  comparée est celle de c, jamais une clé prouvée sur une autre connexion de P (lien direct, circuit, connexion
  antérieure), jamais le seul PeerID. Un refus pour la clé ferme c (le pair n'est pas, ou plus, celui qu'on attend de P).
  Un refus pour adhésion n'est envoyé que sur une connexion dont la clé a passé : le flux est réinitialisé avec le code
  `0x494B0001` et rien n'est fermé ; l'ouvreur qui lit ce code suspend l'ouverture, selon §8.7.3 étape (2) et §8.7.4
  (« Trois sortes de refus »).
- **R-E2 (flux entrant, tenu).** Un flux entrant, ou tenu pendant la preuve (§8.8.2), passe la même porte quand il est
  servi, sous `E(P)` à ce moment et jamais sous celle avec laquelle la preuve a commencé : une preuve peut finir après un
  changement de `E(P)`.
- **R-E3 (nouveau jugement).** Quand `E(P)` change, chaque connexion prouvée de P dont la clé n'est plus admise est
  fermée avec ses flux, dans le même pas : un seul verrou couvre `E(P)`, les clés prouvées des connexions de P et les
  portes, si bien qu'aucun flux n'est ouvert ou servi, et qu'aucun octet lu après le changement n'est livré, sur une
  connexion que la nouvelle attente refuse. Une connexion dont la clé est admise est **gardée**, sans nouvelle preuve ;
  un retrait ferme toutes les connexions de P. Cette fermeture n'est pas une violation (§6.1) : un pair honnête peut la
  rencontrer ; elle est comptée à part des refus pour la clé (`rejudge_closed`) et journalisée « lien non prouvé ».
- **R-E4 (ouvertures dues).** Chaque connexion gardée se voit offrir de nouveau ce que le nouveau statut de P permet : un
  pair admis alors qu'il est connecté reçoit sa session aussitôt, sans attendre un changement de connectivité déjà
  consommé. C'est aussi le réveil (a) d'une ouverture suspendue (§8.7.4).
- **R-E5 (une preuve par connexion).** Chaque connexion se prouve : reprise, second chemin, circuit, connexion directe
  percée. Aucun état tenu par PeerID (carnet de pairs, carnet d'adresses, verdict antérieur) ne tient lieu de preuve ; une
  clé prouvée part avec sa connexion.
- **R-E6 (serveurs de relais).** Une connexion qui n'exige aucune preuve (vers un serveur de relais configuré, §8.8.2) ne
  porte aucun flux de portée, quel que soit le statut de son PeerID : « sans preuve » ne se lit jamais « prouvée », et une
  clé prouvée absente n'est admise par aucune attente, la vide comprise. Seule exception, la sonde de lien : sur une telle
  connexion, le nœud peut ouvrir la sonde dans le rôle Relais seulement, sortante, pour mesurer le chemin relayé ; il ne
  répond jamais à une sonde et ignore le rôle Membre. La sonde ne porte aucune donnée de projet.

Une connexion nouvelle se prouve sous `E(P)` à son début et passe les portes sous `E(P)` à chaque flux. Le candidat qui
rejoint pose l'épingle **avant** de se connecter : une connexion antérieure à l'épingle vers le vrai hôte est gardée (sa clé
l'égale), une connexion vers un imposteur est fermée dans le pas de l'épingle. Un circuit est en TLS de bout en bout avec
son extrémité (§1.4.3) et se prouve ; une connexion directe et un circuit vers le même PeerID ont chacun leur clé prouvée.

Modèle : [tla/LinkEligibility.tla](tla/LinkEligibility.tla) (`StreamBound`, `HolderExpected`, `HonestServed`,
`JoinerServed`) ; vecteurs : `linkproof.json`, décodeur `link_scope` (§8.8.8).

### 8.9 `/inkwell/lobby/2.0.0` : salon hybride (*proposé*, bloc PQ1d2b, [ADR 0048], [ADR 0049])

Le salon du §8.2 : la requête porte la clé ML-DSA-65 de l'appareil qui rejoint, que l'hôte inscrit dans l'Add qui
l'admet ; l'hôte est authentifié par l'épingle du ticket v2 (§8.3) et la preuve de lien (§8.8), et dans un Ask, où il
n'a pas de ticket, par la comparaison de ses quatre mots par la personne qui rejoint (AV-1 à AV-4, §8.9.6) ; le Welcome
porte la liste entière **en flux**, objet par objet, vérifié à mesure. Les règles IV-1 à IV-7 et IV-9 du §8.2 valent
telles quelles ; IV-8 devient un budget d'octets (§8.9.5). Modèle : [tla/Invitation.tla](tla/Invitation.tla) (§8.9.9).

#### 8.9.1 Messages

```
requête  { kind u8 : 1 Hello
                   | 2 Ask    (name str8 ; sigalg u8 ; key [1952])
                   | 3 Redeem (project [32] ; secret [16] ; name str8 ; sigalg u8 ; key [1952]) }
réponse  { kind u8 : 1 Hello   (machine str8 ; title str8 ; name str8)
                   | 2 Welcome (n u16 ; total u32)  puis  n × (len u16 ; op_v3 [len])
                   | 3 Refused (reason u8, registre §20.7) }
```

- La requête tient en une trame d'au plus 4096 octets (au plus 2258 : Redeem, nom de 255 octets), lue en 10 s (§16.1,
  ligne « salon »). `sigalg` vaut 2 (§3.5) et fixe la taille de `key` : la clé ML-DSA-65 de l'appareil qui rejoint ; 0
  ou 1 : mal formée ; non attribué : mal formée aussi (une clé qu'on ne sait pas lier ne s'inscrit pas). Une requête mal
  formée (kind inconnu, champ tronqué, nom non UTF-8, octet en trop) ferme le flux sans réponse.
- Hello, Refused : ceux du §8.2 ; en 2.0.0, ces deux réponses sont envoyées sans cadrage et terminent le flux. Welcome : un **en-tête** de 7 octets, `1 ≤ n ≤ 1024` (§16, liste scellée) et
  `n ≤ total ≤ 16 777 216` (16 Mio de données d'ops, hors les longueurs : `MaxWelcomeV2Bytes`), puis les `n` ops v3 de
  la liste dans l'ordre causal, genèse d'abord, chacune précédée de sa longueur, `1 ≤ len ≤ 16 384`
  (`MaxWelcomeV2ObjectBytes`), avec `Σ len = total`. Après la `n`-ième, l'hôte ferme son côté du flux : tout octet de
  plus est une faute. Il n'y a plus de `root_url` : la racine est celle de la genèse (§4.11.1), sa seule source.
- L'en-tête est « la réponse » au sens de IV-5 et IV-7 : il arrive dans le délai de l'essai (30 s Redeem, 150 s Ask) ;
  le corps suit les délais du §8.9.5.
- **Hello** (normatif, bloc PQ1d2c4c). `machine` est le nom de la machine de l'hôte, `title` le titre du projet (le nom
  de sa genèse, §4.11.1), `name` le nom que la personne de l'hôte a choisi dans l'application, celui que les membres
  voient déjà dans la présence (§18) ; `name` est **vide** quand elle n'en a choisi aucun. L'hôte **DOIT** envoyer
  chaque chaîne déjà nettoyée (ci-dessous) et sert dans chaque Hello le `name` choisi **au moment où il l'écrit**
  (bloc PQ1d2c4d) : un nom changé pendant la fenêtre « visible » est servi dès le Hello suivant, un nom effacé cesse
  aussitôt d'être servi ; changer de nom **n'ouvre ni ne prolonge** la fenêtre, et un nom changé fenêtre fermée n'est
  servi qu'une fois la fenêtre ouverte par la personne ; un Hello déjà écrit garde le nom qu'il porte. Chaque chaîne est de l'UTF-8 de 0 à 255 octets ; un Hello tient donc en
  au plus 769 octets (1 + 3 × 256), un Refused en 2. Ces 255 octets ne bornent que le cadrage : un hôte conforme
  envoie chaque chaîne déjà nettoyée, donc d'au plus 40 points de code. Celui qui rejoint lit au plus 769 octets ; une
  réponse plus longue, un champ tronqué, une chaîne qui n'est pas de l'UTF-8, un octet en trop ou un `kind` hors de 1
  à 3 rendent la réponse **mal formée** : un Hello mal formé ne fait montrer aucun appareil ; pour un Ask ou un Redeem,
  c'est une réponse fausse (IV-5 : fin sans nouvel essai). Celui qui rejoint **DOIT** nettoyer les trois chaînes avant
  de les montrer, quoi que l'hôte ait envoyé (défense en profondeur : rien ne lui garantit que l'hôte est conforme), et
  montre `name`, ou `machine` quand `name` nettoyé est vide.
- **Nettoyage d'un nom** (normatif : `machine`, `title` et `name` d'un Hello chez celui qui rejoint ; `name` d'un Ask ou
  d'un Redeem chez l'hôte, avant de le montrer à ses personnes). Garder les seuls points de code lettres (catégories
  Unicode `L*`) et chiffres décimaux (`Nd`), l'espace U+0020 et `-`, `_`, `.`, `[`, `]` ; retirer les espaces du début
  et de la fin ; garder les 40 premiers points de code, puis retirer de nouveau les espaces de la fin. Le résultat peut
  être vide. Il ôte les caractères de contrôle, les marques et isolats bidirectionnels et les caractères invisibles :
  un nom ne se fait pas passer pour un autre par ce qu'on ne voit pas, ni ne change la mise en page. La version
  d'Unicode est celle de l'implémentation : un point de code qu'elle ne classe pas est retiré.
- **Refused** : `reason` est une valeur attribuée du registre §20.7 (`1`, `2`, `3`, `4` ou `6`) ; `0`, `5` (réservé)
  ou une valeur non attribuée rendent la réponse mal formée (réponse fausse, IV-5).

#### 8.9.2 Clé de la requête et clé du lien (normatif, hôte)

À la lecture d'une requête Ask ou Redeem, avant les règles IV-1 à IV-4 (§8.2.1), l'hôte prend la clé prouvée sur la
connexion qui porte le flux (§8.8.3, dernier paragraphe : jamais celle d'un message) et :

1. si `key` n'est pas cette clé prouvée, ou
2. si le demandeur est **membre** (§8.2.1) et que cette clé prouvée n'est pas `liée(liste stockée, demandeur)`
   (§4.11.3) — un lien prouvé avant l'admission, ou par un relais (§8.9.6),

il **réinitialise** le flux sans réponse (comme IV-8) ; rien ne change, ni liste, ni ticket, ni demande en attente.
Sinon la clé de l'Add qu'il signe (IV-3, étape 3) est cette clé prouvée, et nulle autre (`lobby2.json#rq-key-mismatch`,
`#rq-key-of-other`, `#rq-member-unbound-link`). Un appareil honnête ne rencontre la réinitialisation qu'à travers un relais ou un
lien d'avant son admission : IV-5 le fait reprendre sur une connexion nouvelle, que la vérification du §8.8.3 (règle 3)
juge alors sous sa clé liée. Un `Invalid` à cet endroit terminerait la demande d'un appareil que l'hôte vient
d'admettre (défaut trouvé par le modèle, §8.9.9).

#### 8.9.3 Welcome en flux (normatif, appareil qui rejoint)

L'appareil qui rejoint vérifie le Welcome **à mesure**, dans cet ordre (§1.3 ; taille, forme, signature, droits), et
**arrête** au premier échec :

1. l'en-tête : `kind` = 2, bornes de `n` et `total` (§8.9.1) ;
2. pour chaque objet : `len` dans ses bornes et `somme lue + len ≤ total` (refusé avant de lire l'op), puis l'op lue en
   entier ; un flux fini (fin d'écriture de l'hôte) avant ces octets est un échec de cette étape ;
3. l'op se décode en op v3 (§4.11.1) ; une op v1 ou v2, de version ou de `sigalg` inconnus, est un échec (jamais
   ignorée en silence, §4.11.7) ;
4. la première est une genèse ; pour un Redeem, son empreinte est le `project` du ticket ;
5. l'op est **stockée** selon §4.1 et §4.11.3 sur les ops déjà reçues (parents tous déjà reçus, Lamport exact, auteur
   admin, K-1, K-2, signature composite) ; une op refusée, ou déjà reçue (même empreinte), est un échec ;
6. après la `n`-ième : `Σ len = total` et la fin du flux, sans octet de plus ;
7. **sa propre clé** : `liée(liste reçue, sa clé Ed25519)` (§4.11.3) est sa clé ML-DSA-65, et son rôle au pli (§4.9)
   n'est pas nul ;
8. **l'hôte vérifié** (Ask seulement, bloc PQ1d2c6, AV-3) : l'identité Ed25519 de l'hôte, celle que la poignée de main
   TLS de la connexion qui porte le flux a authentifiée, a le rôle admin au pli de la liste reçue, et
   `liée(liste reçue, hôte)` est la clé prouvée sur cette connexion, celle dont la personne a vérifié les mots (AV-1) :
   le projet gardé est celui de l'appareil vérifié, et toute connexion ultérieure à l'hôte prouve cette même clé
   (§8.8.10, attente du membre). Pour un Redeem, l'épingle du ticket tient ce rôle (§8.3) et l'étape ne s'applique pas.

Seule une liste qui passe les sept étapes (huit pour un Ask) est gardée, d'un bloc (§14) ; avant, rien n'est écrit ni
montré. Un échec des étapes 1 à 8 finit la demande sans nouvel essai (IV-5 : « une réponse qui ne se vérifie pas »),
flux réinitialisé, et la personne voit « invitation non valable » ; un délai dépassé (§8.9.5), un flux réinitialisé ou
une connexion perdue sont des échecs de **transport** (reprise IV-5).
Vecteurs : `lobby2.json`, décodeur `lobby_welcome_v2` (§8.9.8), dont l'objet où l'arrêt a lieu.

#### 8.9.4 Machines à états

```
hôte, par requête :  lue ──► §8.9.2 clé ≠ lien ──► réinitialisé (rien ne change)
                       └──► IV-1 à IV-4 (§8.2) ──► Refused | Welcome : en-tête, puis objets ──► fin du flux
                                                                    └── délai §8.9.5 ──► réinitialisé
rejoint :  connexion ──► preuve de l'hôte sous l'épingle (§8.3) ? non ──► fermée, échec de transport (IV-5)
             └── oui ──► envoi ──► en-tête ──► objet 1 … objet n ──► fin ──► sa clé ? ──► liste gardée, fini
                                      │            └── échec §8.9.3 ──► fini, « invitation non valable »
                                      └── délai §8.9.5, flux perdu ──► reprise IV-5 (nouvelle connexion)
rejoint (Ask), à chaque essai :  connexion ──► mots(identité TLS, clé prouvée) = mots saisis (AV-1) ?
             ├── non ──► rien d'écrit, flux réinitialisé, fini sans reprise, « mots différents »
             └── oui ──► envoi ──► (comme ci-dessus ; étape 8 du §8.9.3 comprise)
```

Le flux Ask n'a pas de ticket, donc pas d'épingle : l'hôte n'a pas de clé attendue (§8.8.3, règle 3, dernier cas), et
l'accord passe par la comparaison d'empreintes **dans les deux sens** du §8.9.6 : la personne qui rejoint saisit les
quatre mots que l'écran de l'hôte montre, et son appareil les compare à ceux de la connexion avant d'écrire quoi que ce
soit (AV-1) ; la personne de l'hôte compare ceux de l'appareil qui rejoint avant d'accepter.

#### 8.9.5 Délais, budget et débit (IV-8, version 2)

- **Délais du corps** (les deux bouts, même règle que WB-1 et WB-2 du bloc WB, `tla/WriteBudget.tla` : un plafond d'inactivité et un
  plafond total proportionnel à la taille). Chaque objet est écrit et lu en entier en au plus `D_obj` = 30 s après le précédent (ou
  après l'en-tête), et le corps entier en au plus `D_obj + ⌈1000 × total / F⌉` ms après l'en-tête, avec `F` = 2048
  octets/s, le plancher de lien du contrat d'envoi (W38). Au-delà, celui qui l'observe réinitialise le flux : échec de
  transport. Le pire cas, 16 Mio, est borné à 2 h 17 min ; une liste courante d'1 Mo, à 9 min ; l'honnête va au débit du
  lien. Vecteurs : `lobby_welcome_timing`.
- **IV-8, version 2 : budget d'octets.** L'hôte tient pour chaque appareil **membre** un seau ([RFC 2697], un seul
  seau) de capacité `B` = 16 777 216 octets (un Welcome entier), plein au départ (et après un redémarrage de l'hôte),
  rempli de `r` = 131 072 octets/s. Un Welcome de membre (IV-2) de `total` octets n'est servi que si le seau en
  contient au moins `total` ; il en est alors **retiré à la décision**, et ce qui n'a pas été écrit quand le flux finit
  (coupé, réinitialisé) y est **rendu**. Sinon la requête est réinitialisée sans réponse, rien ne change. Le Welcome
  d'une admission (celui qui suit la signature de l'Add) n'est pas compté. Le compte est exact (par exemple en
  millièmes d'octet : `r` × Δt en ms), plafonné à `B`. Vecteurs : `lobby_welcome_budget`.
- **Justification.** Sur toute durée `t`, un membre byzantin ne tire d'un hôte par le salon que `B + r × t` octets de
  liste : 16 Mio, puis 128 Kio/s ; une règle d'un Welcome entier par 2 s en donnerait 8 Mio/s à 16 Mio. C'est au plus 6 % de ce que le
  SET donne déjà à ce membre (§6.1 : deux curseurs de la liste entière par 15 s, ≤ 2,2 Mio/s), si bien que IV-2 n'ouvre
  aucune amplification. Un appareil honnête dont le Welcome d'admission s'est perdu trouve son seau plein (la première
  reprise, même aussitôt, a sa réponse) ; une reprise coupée ne coûte que ce qui a été écrit ; deux
  Welcome entiers de suite attendent au plus `total / r` (8 s pour 1 Mio, 128 s pour 16 Mio, à comparer aux reprises
  IV-5 de 2, 4 puis 8 s). Mesure (2026-12-06, `BenchmarkIntegrateFullListV3`, liste scellée la plus coûteuse, 1024 ops,
  3 mesures sur une machine chargée) : la vérification par l'appareil qui rejoint coûte 257 à 336 ms ; l'hôte, lui, ne
  fait que lire et écrire des octets stockés : la borne est une borne de **débit montant**, pas de calcul.
- **Mémoire.** L'hôte lit et écrit un objet à la fois (rien n'est matérialisé d'avance) ; l'appareil qui rejoint garde
  la liste reçue jusqu'à la fin (≤ 16 Mio, une demande à la fois). Un seau est un compteur par appareil membre.

#### 8.9.6 Sécurité et confidentialité

- **Menace** : les écrivains byzantins du §17, un hôte byzantin pour l'appareil qui rejoint (§8.9.3 suffit seul,
  `IV1PQByz`), et un adversaire quantique sur le chemin qui forge toute identité Ed25519 mais ne détient que sa propre
  clé ML-DSA, termine les connexions qu'il intercepte (une de chaque côté) et relaie, retient ou change les messages.
- **Redeem** : l'épingle (§8.3) fait que la requête, son secret et sa clé ne vont qu'au détenteur de la clé épinglée, au
  bout de cette connexion (§8.8.3) ; un relais quantique ne peut ni lire la requête, ni y changer la clé
  (`NoMisbinding`, mutant « épingle non vérifiée »).
- **Ask** : sans ticket, l'hôte n'est pas épinglé. Les personnes comparent des **empreintes v2**, dans les deux sens,
  chacune calculée sur `SHA-256("inkwell/fingerprint/v2" || id [32] || key [1952])`, l'identité Ed25519 et la clé
  ML-DSA-65 **prouvée sur le lien** (chez l'appareil qui vérifie) ou détenue (chez celui qui montre les siennes) ; la
  mise en mots, ci-dessous, est normative. Vers l'hôte : il montre celle de la demande, l'appareil qui rejoint la
  sienne, et la personne de l'hôte n'accepte que si elles sont les mêmes. Vers l'appareil qui rejoint : l'hôte montre
  la sienne, la personne qui rejoint la saisit, et son appareil la compare à celle du lien (AV-1 à AV-4, ci-dessous).
  Une empreinte sur la seule identité laisserait un relais changer la clé sans que personne ne le voie (`NoMisbinding`,
  mutant « clé échangée par un relais » ; `AskOnlyToHost`, mutant « mots sur l'identité seule »).
- **Ask, dans les deux sens (normatif, bloc PQ1d2c6 ; décision de l'utilisatrice du 2026-12-07, W104).** Un appareil du
  réseau local peut répondre au Hello avec le titre, le nom de la personne et le nom de machine de l'hôte (rien ne les
  authentifie) ; sans vérification de l'hôte, il admettrait l'appareil qui rejoint dans un projet à lui, où la personne
  écrirait en le croyant celui de l'hôte. Pour l'empêcher :
  - **AV-1 (comparer avant d'écrire).** Sur chaque flux de salon qui porterait un Ask, **avant d'en écrire le premier
    octet**, l'appareil qui rejoint calcule les quatre indices (`i_0 … i_3`, « Mise en mots ») de `id`, l'identité
    Ed25519 que la poignée de main TLS de **cette** connexion a authentifiée, et de `clé(c)`, la clé ML-DSA-65 prouvée
    sur **cette** connexion (§8.8.3, §8.8.10), et les compare à ceux de la saisie de sa personne (AV-2). Égaux : il
    écrit l'Ask. Différents : il n'écrit rien, réinitialise le flux, et la demande finit **sans nouvel essai**
    (IV-5 ; sa fenêtre IV-7 se ferme avec elle) ; la personne voit que les mots ne sont pas ceux de l'appareil joint et
    que rien n'a été envoyé. Chaque essai d'IV-5 compare de nouveau, sur sa propre connexion. Les mots ne se calculent
    jamais sur une clé lue dans un message (Hello, Welcome, carnet de pairs), ni sur celle d'une autre connexion, celle
    du Hello comprise : les chaînes d'un Hello ne sont qu'une étiquette (§8.9.1), et une personne ne choisit entre deux
    lignes semblables qu'à l'aide des mots. Ni le nom, ni la clé de l'appareil qui rejoint ne partent donc vers un
    appareil dont les mots diffèrent (`AskOnlyToHost`, `MismatchWritesNothing`). Entre la comparaison et l'écriture, rien
    ne peut changer ce qui a été comparé : ni l'identité ni la clé d'une connexion ne changent pendant sa vie (TLS 1.3
    n'a pas de renégociation, [RFC 8446 §4.1.2], et la poignée de main libp2p lie l'identité au certificat présenté
    [libp2p TLS] ; la clé prouvée est fixée une fois, à la fin de la preuve du lien, §8.8.3), et l'Ask s'écrit sur un
    flux de **la connexion comparée**, jamais sur une autre connexion ouverte sous la même identité. La clé comparée se
    lit donc une fois, sur la connexion du flux, à son ouverture ; une connexion fermée entre-temps fait échouer
    l'écriture (IV-5).
  - **AV-2 (les mots attendus viennent de la personne).** Les quatre mots attendus sont ceux que la personne lit sur
    l'écran de l'hôte, ou qu'on lui lit, et qu'elle **saisit** ; l'appareil qui rejoint ne montre jamais les mots d'une
    clé reçue de l'hôte, ni avant ni après la comparaison. La saisie se lit selon « Saisie des mots » ; une saisie
    illisible ne connecte rien et n'envoie rien. Raison : comparer à l'œil puis confirmer laisse passer une part des
    attaques, de 6 % à 72 % selon la présentation dans [Tan 2017], et la sélection parmi plusieurs propositions est la
    pire ; la saisie fait comparer la machine et supprime cet échec ([Kainda 2009] ; [Tan 2017] §5.4). La liste anglaise
    de BIP-39 se tape sur tout clavier (W105) et ses mots se reconnaissent à leurs quatre premières lettres.
  - **AV-3 (le projet gardé est celui de l'hôte vérifié).** §8.9.3, étape 8 : la liste reçue lie l'identité de l'hôte à
    la clé dont la personne a vérifié les mots (`KeptBindsCompared`).
  - **AV-4 (l'hôte montre ses mots).** Pendant la fenêtre « visible », l'hôte montre ses propres quatre mots, ceux de
    son identité Ed25519 et de la clé ML-DSA-65 qu'il prouve sur chaque lien (§8.8) ; ce sont les mots que la personne
    qui rejoint saisit. L'appareil qui rejoint montre les siens dès que son Ask est parti, pour la comparaison de
    l'hôte.
- **Saisie des mots (normatif, bloc PQ1d2c6 ; vecteurs `fingerprint_entry`).** La saisie se découpe en mots aux points
  de code qui ne sont ni des lettres (catégories Unicode `L*`) ni des chiffres décimaux (`Nd`) ; chaque mot passe en
  minuscules ASCII (`A`–`Z` → `a`–`z`) ; un mot qui garde un chiffre ou une lettre hors de `a`–`z` rend la saisie
  illisible. Un mot d'au moins quatre lettres désigne l'entrée de la liste anglaise dont les quatre premières lettres
  sont les siennes (BIP-39 garantit qu'il y en a au plus une) ; un mot plus court désigne l'entrée qui lui est égale ;
  un mot qui ne désigne aucune entrée rend la saisie illisible. Il faut exactement quatre mots ; ils donnent quatre
  indices, comparés dans l'ordre à `i_0 … i_3`. Les lettres au-delà de la quatrième ne comptent pas : une faute de
  frappe y est sans effet, et seule la comparaison des indices décide.
- **Mise en mots (normatif, bloc PQ1d2c4a).** `d = SHA-256("inkwell/fingerprint/v2" || id [32] || key [1952])` ;
  `t = Argon2id(mot de passe d, sel "inkwell-fp-v2" (13 octets ASCII), t = 1, m = 65 536 Kio, p = 1, version 0x13,
  8 octets)` ([RFC 9106]) ; `v` = les 44 bits de poids fort de `t` lu en gros-boutiste ;
  `i_k = (v >> 11 × (3 − k)) & 0x7FF` pour `k` = 0 … 3 ; le mot `k` est l'entrée `i_k` (à partir de 0) de la liste
  **anglaise** de BIP-39 (`bip-0039/english.txt`, 2048 mots en minuscules ASCII, SHA-256 du fichier
  `2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda`). Les deux appareils montrent les mêmes quatre
  mots anglais, quelle que soit la langue de l'interface : sans accent, ils se lisent et se tapent sur tout clavier
  (décision de l'utilisatrice, 2026-12-07, W105). Aucune autre liste ne sert à la comparaison. Argon2id rend chaque
  essai de clé coûteux (64 Mio, quelques dizaines de ms) : trouver une autre clé aux mêmes quatre mots demande 2^44
  essais en moyenne ; les profils de mots de passe du [RFC 9106] (§4) ne s'appliquent pas, l'entrée étant un condensé
  de 256 bits, et le sel est une étiquette de domaine. Vecteurs : `fingerprint.json` (§8.9.8).
- **Clé du lien** : l'Add porte la clé prouvée (§8.9.2) ; un demandeur qui nomme une clé qu'il ne détient pas (celle
  d'un autre, publique) est réinitialisé (`BindsProvenKey`).
- **Welcome** : une op que la liste refuse, une liste d'un autre projet ou une admission sous une autre clé arrêtent
  l'arrivée (`JoinVerified`) ; rien n'est gardé avant la fin. Un hôte qui retient le flux est coupé par les délais du
  §8.9.5 (`JoinEnds`).
- **Inondation** : un Welcome ne part qu'après une admission (ticket ou accord) ou vers un membre (IV-2), et ceux des
  membres sont bornés par leur seau ; un inconnu n'obtient rien d'autre que le §8.2.
- **Résiduels** : (1) un relais quantique peut empêcher une arrivée (déni de service, comme toute coupure) mais ne la
  détourne pas ; (2) le ticket est au porteur (§8.3) : un adversaire qui en tient le texte rejoint comme un appareil à
  lui, sous l'identité qu'il montre, y compris celle d'un autre appareil qui n'est pas encore membre ; la protection
  reste le canal du ticket (§8.4, PQ1e) ; (3) dans le flux Ask, la protection est la comparaison d'empreintes par les
  personnes, dans les deux sens : quatre mots, 44 bits. Un adversaire qui vise un appareil précis doit trouver une clé
  ML-DSA-65 aux mêmes quatre mots que lui : 2^44 évaluations d'Argon2id en moyenne, au moins une dizaine
  d'années-GPU H100 (borne du débit mémoire, calcul dans le plan de PQ1d2c6, non mesurée) ; une clé trouvée vaut,
  contre toute arrivée vers cet appareil, jusqu'au changement de sa clé. Une chaîne de session avec engagement préalable (ZRTP, [RFC 6189] §4.4.1.1 ; comparaison
  numérique de Bluetooth ; SAS de Matrix) ne lui laisserait qu'un essai par arrivée, au prix d'un message de plus et de
  mots qui changent à chaque arrivée : écartée, les quatre mots restent ceux de l'appareil (§8.9.6, W104) ; (4) la
  vérification vaut ce que vaut le chemin des mots : une personne qui saisit des mots que lui dicte un autre que l'hôte,
  sans les lire sur son écran, n'est pas protégée.
- **Confidentialité** : la clé ML-DSA-65 est publique (§4.11.6) ; la requête ne passe que par un lien chiffré (§1.4.3)
  et, pour un Redeem, authentifié en post-quantique de bout en bout. Hello révèle à tout appareil du réseau local le
  nom de la machine, le titre du projet et le nom choisi par la personne, **seulement** pendant la fenêtre « visible »
  qu'elle a ouverte pour 10 min, comme l'option « Tout le monde pendant 10 minutes » d'AirDrop ; hors de la fenêtre,
  rien n'est servi (§18, `AskReason.tla`, `NothingOutsideWindow`). Le nom servi est le nom actuel (§8.9.1, bloc
  PQ1d2c4d) : une personne qui efface ou change son nom pendant la fenêtre ne le laisse pas servir jusqu'à la fin de
  celle-ci, et changer de nom ne prolonge ni ne rouvre ce que la fenêtre révèle (`AskName.tla` : `CurrentName`,
  `WindowNotExtended`, `OpenOnlyByPerson`). Le nom n'est jamais dans l'annonce mDNS, que tout
  appareil du lien lit sans fenêtre ([RFC 8882] §3.2.2, [RFC 6763] §6). `NoAnswer` ne dit que ce que le temps
  d'attente disait déjà : personne n'a décidé.

#### 8.9.7 Compatibilité

Identifiant `/inkwell/lobby/2.0.0`, négocié par multistream-select (§1.4.3) ; c'est le seul identifiant de salon. Un
nœud ne sert que lui et n'émet que des tickets v2 ; tout autre identifiant reçoit `na`, sans capacité ni repli (aucune
version publiée ne se synchronise, §4.11.7). La vérification de l'hôte par l'appareil qui rejoint (AV-1 à AV-4, étape 8
du §8.9.3, bloc PQ1d2c6) ne change aucun octet du fil : un hôte la sert sans le savoir, et `2.0.0` garde son
identifiant. Le Hello à trois chaînes et la raison `6 NoAnswer` amendent `2.0.0` sur place (bloc PQ1d2c4c,
[CHANGES.md](CHANGES.md)) : aucune version publiée ne servait le salon ; un appareil du brouillon précédent lit ces
réponses comme mal formées, et n'est pas pris en charge. Le nom servi au moment où le Hello s'écrit (bloc PQ1d2c4d)
ne change aucun octet du fil. Un hôte qui répond `na` à `2.0.0` est un hôte d'une version
antérieure : l'appareil qui rejoint le dit (« l'hôte doit mettre inkwell à jour ») et ne réessaie pas. Sans ticket
(Hello, Ask), il n'offre que `2.0.0` à multistream-select : un adversaire qui se fait passer pour l'hôte et répond `na`
n'obtient aucun autre salon à qui parler.

#### 8.9.8 Conformité

`lobby2.json` (`proposed`, portée `transport`), exécuteur de référence indépendant du générateur :
`protocol/cmd/vectors/lobby2_test.go` (`TestLobby2Vectors`). Décodeurs :

- `ticket_v2` : `context.text`, le texte ; `expect` : `project_hex`, `host`, `host_key_sha256`, `role`, `naddr`,
  `person` (booléen) ; `verdict` accept ou reject.
- `lobby_request_v2+bind` : entrée la requête ; `context` : `proven_key_hex` (la clé prouvée sur le lien),
  `bound_key_hex` (pour un membre : sa clé liée ; absent sinon) ; `expect` : `result` `serve` (et `kind`,
  `key_sha256`, la clé que l'Add portera), `reset` (§8.9.2) ou `malformed` (§8.9.1).
- `lobby_welcome_v2` : entrée le flux entier (en-tête et objets) ; `context` : `project_hex` (vide pour un Ask),
  `own_public_hex` et `own_key_hex` (identité Ed25519 et clé ML-DSA-65 de celui qui rejoint), et pour un Ask
  `host_hex` et `host_key_hex` (l'identité TLS et la clé prouvée de la connexion, étape 8, bloc PQ1d2c6) ; `expect` :
  `result` `joined` (et `ops`, `project_id_hex`) ou `stop` (et `at` : `header`, ou l'indice à partir de 0 de l'objet où
  la vérification s'arrête, ou `end` pour l'étape 6, 7 ou 8 ; `step` : le numéro de l'étape du §8.9.3). Dans ces cas, la
  liste est une seule chaîne d'admins : le pli du §4.9 s'y réduit à appliquer les ops dans l'ordre.
- `lobby_welcome_timing` : `context` : `total`, `elapsed_ms` (depuis l'en-tête), `idle_ms` (depuis le dernier objet
  entier) ; `expect.cut`.
- `lobby_welcome_budget` : `events`, un script par appareil membre : `request` (`at_ms`, `total`, `admission` ;
  attendu : `serve` ou `reset`) et `end` (`at_ms`, `written` : octets écrits quand le flux finit).
- `lobby_ask_check` (bloc PQ1d2c6, AV-1, AV-2) : `context` : `host_hex` (l'identité TLS de la connexion),
  `proven_key_hex` (la clé ML-DSA-65 prouvée sur cette connexion), `entry` (la saisie, en UTF-8) ; `expect.result`
  `send`, ou `stop` et `why` : `entry-illegible` (la saisie ne se lit pas) ou `words-differ`.
- `lobby_reply_v2` (bloc PQ1d2c4c) : entrée une réponse Hello ou Refused (§8.9.1) ; `verdict` accept (bien formée) ou
  reject (mal formée) ; `expect` : `kind` `hello` (et `machine`, `title`, `name` tels que sur le fil, `shown` : le texte
  montré, `name` nettoyé ou, s'il est vide, `machine` nettoyé) ou `refused` (et `reason`).

`fingerprint.json` (`proposed`, sans `scope` : `@inkwell/protocol` l'exécute aussi), engendré par
`protocol/cmd/fingerprint-vectors/main.mjs` (`node:crypto`, c'est-à-dire OpenSSL, indépendant du code Go).
Décodeurs de la mise en mots du §8.9.6 :

- `fingerprint_v2` : entrée `id [32] || key [1952]` ; `expect` : `digest_hex` (`d`), `tag_hex` (`t`), `indices`,
  `words_en` (les quatre mots) ; `verdict` accept.
- `fingerprint_indices` : entrée les 8 octets de `t` ; `expect.indices` : la fenêtre de 44 bits et l'ordre des mots.
- `fingerprint_wordlist` : `context.lang` (`en`) ; `expect` : `sha256_hex` du fichier, `count`, `samples` (indice →
  mot).
- `fingerprint_entry` (bloc PQ1d2c6, « Saisie des mots ») : `context.entry`, la saisie en UTF-8 ; `verdict` accept
  (et `expect.indices`) ou reject (et `expect.why` : `not-a-z`, un mot qui garde un chiffre ou une lettre hors de
  `a`–`z` ; `not-a-word`, un mot qui ne désigne aucune entrée ; `count`, un autre nombre de mots que quatre).

Les décodeurs de la requête, de la réponse (Hello, Refused), du ticket v2 et du flux de Welcome, et la lecture d'une
saisie de mots, sont fuzzés, les entrées de ces vecteurs comprises dans
leur corpus de départ ; la porte du bloc passe ces vecteurs en `enforce`.

#### 8.9.9 Modèle

[tla/Invitation.tla](tla/Invitation.tla), configurations `InvitationPQRedeem.cfg`, `InvitationPQAsk.cfg`,
`InvitationPQByz.cfg` (`mise run tla`) : `NoMisbinding` (l'Add de l'appareil qui rejoint porte sa clé, quoi que fasse un
relais quantique), `BindsProvenKey` (tout Add porte la clé prouvée sur le lien de sa requête), `JoinVerified` (on ne
rejoint que sur un Welcome entièrement vérifié dont l'Add porte sa clé), avec S1 à S9 et L1 à L3 du §8.2 ; `JoinEnds`
face à un hôte byzantin. Mutants (`scripts/tla-check.sh`, chacun pris) : épingle non vérifiée ; empreinte sur la seule
identité (la clé échangée par un relais) ; Add pris de la requête sans le lien ; lecture au-delà d'une op refusée ; clé
propre non vérifiée ; pas de délai par objet. Le modèle a fait réécrire §8.9.2 (réinitialisation au lieu d'`Invalid`,
lien d'un membre sous sa clé liée) : README de `tla/`, « Post-quantum lobby ».

[tla/AskMutual.tla](tla/AskMutual.tla) (bloc PQ1d2c6), configurations `AskMutual.cfg` (un sosie du réseau local, un
adversaire quantique qui répond sous l'identité de l'hôte, fautes de frappe, hôte vérifié qui lierait une autre clé) et
`AskMutualHonest.cfg` : `AskOnlyToHost` (l'Ask ne part que vers l'hôte dont la personne a saisi les mots),
`MismatchWritesNothing`, `KeptFromHost`, `KeptBindsCompared` (étape 8), `HostAdmitsJoinerOnly`, `MutualAdmission` (une
liste gardée suppose les deux comparaisons), `JoinEnds`, `HonestJoins`. Mutants (`scripts/tla-check.sh`, chacun
pris) : pas de comparaison ; mots d'une clé qu'un message prétend ; mots de la connexion du Hello ; différence qui
n'arrête pas ; premier essai seul comparé ; étape 8 absente ; mots sur l'identité seule ; hôte qui accepte sans
comparer ; Ask écrit avant la comparaison ; Ask écrit sur une autre connexion que celle comparée (pris par
`AskOnlyToHost`). L'étape 8 du modèle compare à la clé dont la personne a vérifié les mots (`KeptBindsCompared`).

[tla/AskName.tla](tla/AskName.tla) (bloc PQ1d2c4d), configuration `AskName.cfg` (la personne ouvre la fenêtre deux
fois, la ferme ou la laisse finir, change deux fois de nom, fenêtre ouverte ou non ; celui qui rejoint cherche de
nouveau) : `NothingOutsideWindow`, `CurrentName` (chaque Hello porte le nom choisi au moment où il s'écrit),
`WindowNotExtended` (changer de nom ne déplace pas la fin de la fenêtre), `OpenOnlyByPerson`, et `JoinerSeesName`
(fenêtre ouverte et nom inchangé, celui qui cherche de nouveau finit par montrer ce nom). Mutants
(`scripts/tla-check.sh`, chacun pris) : le nom pris à l'ouverture (la règle d'avant) ; un nom donné en rouvrant la
fenêtre, qui la prolonge ; ou qui l'ouvre fenêtre fermée ; Hello servi hors de la fenêtre ; la ligne de celui qui
rejoint qui garde le premier nom lu.

[tla/AskReason.tla](tla/AskReason.tla) (bloc PQ1d2c4c), configurations `AskReason.cfg` et `AskReasonEvict.cfg` (mémoire
d'un seul appareil) : `ReasonIsCause` (la raison d'un Refused est celle de la cause chez l'hôte, et celle que lit
l'appareil qui rejoint), `ReplayIsJudgement` et `MemoryIsLastJudgement` (la mémoire des refus rejoue la raison du
dernier jugement de l'appareil, jamais la fin de la fenêtre ni celle d'un flux), `UnansweredReadsNoAnswer` (sans perte,
un Ask auquel personne n'a répondu se lit NoAnswer), `OldestForgottenFirst` (pour faire place, la mémoire oublie les
plus anciens d'abord), `NoReask`, `NothingOutsideWindow` (ni Hello ni réponse de la mémoire hors de la fenêtre),
`AskEnds`, `JoinEnds`. Mutants (chacun pris) : `T_ask` ou la fin de fenêtre répond
Declined ; un refus répond NoAnswer ; tout répond Declined (le code d'avant le bloc) ; la mémoire rejoue l'autre raison,
ou toujours Declined ; la fin de fenêtre ou d'un flux retenue ; `T_ask` non retenu ; la mémoire pleine qui oublie le
jugement le plus récent ; la mémoire ou Hello servis hors de la fenêtre ; pas de `T_ask` ; pas d'abandon. README de `tla/`, « AskReason ».

## 9. Couche dépôt : messages automerge-repo

### 9.1 Contenu

Les trames REPO et PRESENCE, et les flux LARGE, contiennent un message automerge-repo 2.x
(ou une page d'historique, §9.6) encodé en CBOR ([RFC 8949]) et décrit par
[cddl/repo.cddl](cddl/repo.cddl). Le champ `data` de `sync` et `request` est un message de
synchronisation Automerge ([Automerge format]) ; `changes` d'une page, des modifications
Automerge entières.

### 9.2 Décodage

#### 9.2.1 Profil de validité CBOR (receveur)

Ces messages ne sont **pas signés** : aucune forme canonique n'est nécessaire pour une
empreinte. Ce qu'il faut empêcher, ce sont les **désaccords d'analyse** (deux décodeurs qui
lisent deux messages différents dans les mêmes octets). Le receveur **DOIT** donc refuser,
avant tout décodage de schéma, exactement ce qui peut se lire de deux façons :

1. plus d'un élément CBOR, ou des octets après lui (`repo.json#trailing-byte`) ;
2. une longueur indéfinie (`#indefinite-map`), une information additionnelle réservée ;
3. une **étiquette** (type majeur 6), y compris le tag 64 sur une chaîne d'octets (`#tag-64`) ;
4. un **flottant** (`#float`), une valeur simple autre que `false`, `true`, `null` ;
5. un **entier négatif** (`#negative-int`) ou un entier > 2^53 − 1 (`#big-uint`), que
   JavaScript ne lit pas exactement ;
6. une clé de map qui n'est pas une chaîne de texte (`#non-text-key`), ou une **clé en
   double** (`#duplicate-key`) — `cbor-x`, par exemple, garde silencieusement la dernière.
   Deux clés sont en double si leurs **textes décodés** sont égaux, quel que soit leur
   encodage (`#duplicate-key-nonpreferred` : `64 'type'` puis `78 04 'type'`) ;
7. un texte qui n'est pas de l'UTF-8 valide (`#bad-utf8`) ;
8. une **profondeur** > 8 (l'élément racine est au niveau 1) (`#too-deep`), plus de 4096
   éléments au total, une map de plus de 64 paires, un tableau de plus de 256 éléments.

Le profil s'applique à tout le message, **champs inconnus compris**, et au CBOR imbriqué du
`data` des éphémères. Il n'exige **ni** la sérialisation préférée **ni** un ordre des clés : un
même message accepte plusieurs encodages qui donnent tous la même valeur, ce qui ne crée aucun
désaccord (`#liberal-cbor-x-map-header`). C'est une restriction de [RFC 8949 §5.3.1] (validité de base : clés en double, UTF-8) et de §5.6, pas un profil déterministe au sens de §4.2.

#### 9.2.2 Émission

Un émetteur **DOIT** produire des messages conformes au profil ; il **DEVRAIT** utiliser la
sérialisation préférée et l'ordre des clés de l'encodage déterministe de base
([RFC 8949 §4.2.1]), ce que font les vecteurs acceptés et l'encodeur de `@inkwell/protocol`.
Pour mémoire : `cbor-x` réglé comme automerge-repo (`tagUint8Array: false, useRecords:
false`) produit des messages conformes mais non déterministes (en-tête de map sur 2 octets,
ordre d'insertion) ; `encode` de `cbor-x` **sans réglage** étiquette les `Uint8Array`
(tag 64) et n'est donc **pas** conforme (constat N-12).

#### 9.2.3 Schéma et contexte

- Le message est ensuite lu contre le CDDL. Dans une map **ouverte** (`* tstr => any`), les
  clés inconnues sont ignorées et **jamais conservées ni retransmises** : le receveur
  reconstruit le message à partir des seuls champs connus (`#unknown-key-ignored`). Dans une
  map **fermée** (enveloppes, messages de présence §9.5 et de présentation), une clé de plus fait refuser le
  message (`#present-extra-key`). C'est vrai à toute profondeur.
- **Une seule règle d'identité, pour tous les types** : `senderId` **DOIT** être le PeerID
  authentifié de l'émetteur et `targetId` celui du receveur, poignée de main comprise
  (`#wrong-sender`, `#wrong-target`, `#arrive-no-target`).
- Types traités : `arrive`, `welcome`, `sync`, `request`, `doc-unavailable`, `ephemeral`,
  `history-request`, `history-page`. `remote-subscription-change` et `remote-heads-changed`
  sont refusés (`#remote-heads-changed`) ; tout **autre** type est ignoré sans erreur
  (extension future ou GREASE, §1.4.2 ; `#compat-unknown-type`).
- Une clé inconnue dont le nom commence par `!` est « à comprendre » : le message est refusé
  (`#compat-critical-key`, `#compat-nested-critical-key`). Aucune clé de cette version ne
  commence par `!`.
- Bornes exprimées dans le CDDL par des contrôles (`.size`, intervalles, occurrences) ;
  le couplage des coordonnées du pointeur (toutes deux nulles ou toutes deux entières) est
  un choix de types (`#laser-half`).

#### 9.2.4 URL de document

Une seule grammaire pour toute URL de document venue d'un pair ou lue comme racine (bloc FM1b-4f4, plan
`docs/plans/2026-12-17-fm1b4f4-admission-bounds.md`, [ADR 0051]).

- **DU-1, URL de document.** `automerge:` suivi de l'encodage base58 (alphabet Bitcoin) d'exactement 20 octets
  `p ‖ c`, `p` les 16 octets de l'identifiant du document, `c` les 4 premiers octets de SHA-256(SHA-256(`p`)), et rien
  d'autre. L'identifiant encodé a **21 à 28 caractères**, l'URL entière **31 à 38**, tous ASCII. Son `documentId` est la
  partie qui suit `automerge:`. Elle est canonique : deux URL DU-1 nomment le même document si et seulement si elles
  sont égales. Les bornes se déduisent exhaustivement : chaque octet nul en tête de `p ‖ c` donne un `1`, et la valeur
  du reste fixe son nombre de chiffres ; le minimum 21 est atteint pour `p` = 15 octets nuls puis 0x01, le maximum 28
  pour 16 × 0xff.
- **DU-2, où `#` peut suivre.** Le `projectUrl` d'une poignée de main, le `root_url` de la genèse pris comme racine
  (§4.10) et une racine enregistrée sont exactement des URL DU-1. L'`url` d'un nœud de G et une `meta.variants[].url`
  sont une URL DU-1, éventuellement suivie de `#` et de zéro ou plusieurs têtes séparées par `|`, chacune le bs58check
  de 32 octets (une empreinte de modification) ; en tout **au plus 160 caractères**, longueur qu'un lecteur **DOIT**
  tester avant tout décodage. Les têtes désignent une version, jamais un autre document (K5), et l'admission les ignore.
- **DU-3, refus.** Une poignée de main dont le `projectUrl` n'est pas DU-1 est refusée (§9.3). Un nœud ou une variante
  dont l'`url` n'est pas DU-2 est ignoré (ED-4). Une genèse dont le `root_url` n'est pas DU-1 ne nomme aucune racine :
  l'annonce de l'invitant fait foi. Une racine enregistrée qui n'est pas DU-1 n'est pas une racine.
- **DU-4, une seule implémentation.** Les analyseurs du module `protocol` (Go `protocol.ParseDocumentURL` et
  `ParseNodeURL`, TS `parseDocumentUrl` et `parseNodeUrl` de `@inkwell/protocol`) sont la référence ; tout lecteur les
  appelle. Vecteurs : `vectors/docurl.json` (décodeur `document_url`).

### 9.3 Poignée de main

`arrive` puis `welcome` (≤ 1024 octets chacun, `#handshake-too-big`) ouvrent la génération
côté dépôt. `peerMetadata` est ignorée : tout pair est éphémère et son `storageId` jamais
utilisé (aucun état de synchronisation persistant par pair). `projectUrl`, une URL de document
(DU-1, §9.2.4), annonce le document racine ; sinon la poignée de main est refusée (DU-3). Un pair peut renvoyer `arrive` au plus 3
fois, puis 1 fois par 20 s.

Époques (règle P-18, §8.7.3, blocs NI2br et NI2bw). Une époque par connexion : seul un `arrive` termine l'époque du
pair qui le reçoit. Un `arrive` accepté d'un pair annoncé termine l'époque (`#gone`) puis reçoit `welcome` ; le pair
est annoncé de nouveau. Un `welcome` accepté ne termine **jamais** d'époque : il annonce le pair s'il ne l'est pas
encore. Ainsi deux pairs qui se connectent en même temps (leurs `arrive` se croisent) vivent chacun une seule époque :
chacun annonce l'autre sur son `arrive`, et le `welcome` qui répond au sien ne la termine pas (modèle `NoSilentLoss`,
propriété `OneEpochPerOpen`, mutants `WelcomeResets` et `AnnounceOnSend` ; une seconde époque mettait fin à une demande
de document en cours, « unavailable »). Le pair n'est pas annoncé à l'envoi de son propre `arrive`, et tout `arrive`
part d'un côté dont l'époque avec ce pair est terminée (pair non annoncé) : un redémarrage, une reconnexion ou la fin
d'une pause d'AH-3. À la fin de cette pause, le côté n'envoie **pas** d'`arrive` si le pair est de nouveau annoncé :
une poignée de main acceptée depuis la fin de la pause a ouvert une époque après tout ce qu'il a jeté, et un `arrive`
parti de cette époque vivante ferait jeter au pair nos données qu'il retient sans terminer la nôtre, puisque son
`welcome` n'en termine aucune (modèle `NoSilentLoss`, configuration symétrique `NoSilentLossSym`, mutant `ResetBare`).
Exception, du seul côté qui a jeté : un `arrive` gardé et accepté tard par la relance peut l'être après des données du
pair, que son acceptation jette de la file d'attente (AH-3) ; s'il en a jeté, c'est-à-dire si la file d'attente de ce
pair n'était pas vide au moment de l'acceptation, avant sa remise à zéro, ce côté ne répond pas `welcome` : il DOIT
redémarrer sa propre session avec ce pair (qui voit une perte redémarre sa propre session, P-18 : fin de l'époque, pair
non annoncé, son propre `arrive`), et le pair, qui l'a annoncé, termine son époque, répond `welcome` et renvoie (mutant
`WelcomeIgnored`). Une acceptation dans l'ordre n'en a jamais besoin : l'`arrive` précède sur son flux toute trame de
l'époque qui le suit, et ce qu'il fait jeter appartient à une époque que son émetteur a déjà terminée. Un `arrive`
n'est jamais la réponse à une poignée de main : celui du côté qui a jeté est son propre redémarrage (P-18), au plus un
par `arrive` gardé ; un `welcome` n'est jamais répondu (aucun ping-pong : au plus deux `#gone` par redémarrage, le
sien et celui que termine son `arrive`, aucun n'étant dû à un `welcome` ; propriété `RestartsBounded`, mutant
`WelcomeResetsBound`). Un pair n'attend pas
le `welcome` de son propre `arrive` pour annoncer l'autre : un `arrive` de l'autre, accepté, l'annonce aussi (attendre
le `welcome` bloquerait pour toujours si son `arrive` était perdu et que seul l'autre côté redémarrait : mutant
`AwaitNoCross`) ; un `welcome` perdu est couvert par le redémarrage du côté qui voit la perte (P-18), qui envoie un
nouvel `arrive` même si le précédent reste sans réponse (propriété `Answered`, mutant `LostWelcomeNoRetry`). Un `arrive` au-delà du
budget est gardé (le dernier, un par pair) et la relance DOIT se réarmer tant qu'il est gardé et que le pair est
connecté ; le budget et les pauses se comptent sur une horloge monotone (`performance.now`), jamais sur l'heure
murale, qui peut reculer (mutant `RetryEarly`).

### 9.4 Chaîne de réception, admission et couverture

Un message de document n'atteint le `Repo` qu'après **toutes** ces étapes, dans cet ordre
([ADR 0031] §1, [ADR 0030] §4) :

1. **profil** (§9.2.1), **schéma et contexte** (§9.2.3) ;
2. **admission** : l'émetteur est un appareil membre actif non suspendu (la table des pairs
   de la webview ne contient que des membres) ; `documentId` est dans l'ensemble admis
   (§4.10), sinon le message est jeté sans réponse (`#not-admitted`), sauf s'il est
   **indécidable** (AH-1 ci-dessous) ; budgets de la poignée de main et des éphémères ;
3. **couverture** ([ADR 0018], T10) : pour `sync`, `request` et `history-page`, chaque
   modification apportée est une tête attestée (§4.3) par un appareil qui écrit, actuel et non
   suspendu, ou un ancêtre d'une telle tête. Une modification non encore couverte **attend**
   (au plus 4 messages par document et par pair, 8 Mio par pair, 30 s) pendant la
   réconciliation (§6.2) ; à l'expiration, c'est un refus noté (règle H) : `history-request` part aussitôt
   vers le pair qui avait livré le message, puis toutes les 60 s tant qu'il n'a pas répondu ;
4. **garde structurelle** (§9.7), y compris **G12** : chaque modification a un tuple d'auteur
   vérifié (§4.7) dont l'acteur dérivé est le sien ; un tuple manquant fait attendre (4 par
   auteur, 30 s, puis refus et règle H) ;
5. **`Repo`**.

Un message pour un document admis pas encore chargé **PEUT** attendre, dans la file d'attente
du pair décrite par AH-3 ; au-delà, la file est vidée et le pair réinitialisé avec une pause
qui double de 30 s à 600 s (AH-3).

**Droit rendu** (bloc FM1b-4m1 ; modèle [tla/CoverageHold.tla](tla/CoverageHold.tla), configuration `Regain`). Une
modification refusée à l'étape 3 parce que son auteur ne pouvait pas écrire ne revient pas d'elle-même : l'émetteur la
tient pour envoyée (`sentHashes`, règle L), et Go a refusé ses attestations entre-temps. Quand la liste signée dit qu'un
appareil peut écrire alors qu'il ne le pouvait pas (lecteur, suspendu, absent), chaque membre **DOIT** :
- oublier ses refus mémorisés : une modification refusée pour ce motif attend de nouveau sa couverture, au lieu d'être
  retirée aussitôt ;
- redémarrer sa propre session (P-18) avec chaque pair annoncé dont il a refusé une modification dans cette session, et
  avec eux seuls ; son `arrive` fait renvoyer le pair. Une modification refusée **de nouveau, de mémoire**, compte
  aussi, sans attente ni expiration : c'est le cas après une coupure du lien ;
- si c'est lui, attester de nouveau les têtes de ses documents et, s'il en avait de nouvelles à attester sans en avoir
  le droit, redémarrer sa session avec chaque pair annoncé : les autres ont pu cesser d'attendre avant qu'il l'apprenne.

L'ordre dans lequel les appareils apprennent le retour est libre : ce qui arrive avant l'attestation attend (étape 3),
30 s au plus ; au-delà, c'est un refus noté de plus, que répare ce dernier redémarrage. La règle H n'y peut rien : aucun
appareil ne répond encore à un `history-request` (§9.6).
Rien n'est accepté sans la couverture d'un appareil qui écrit : le retour de l'un ne laisse passer aucune modification
d'un autre lecteur. Un changement signé de la liste donne au plus un redémarrage **de chaque côté** d'une paire : un
pair hostile ne peut pas en provoquer. Le budget d'`arrive` (§9.3 : 3, puis un toutes les 20 s) vaut pour eux aussi : si
des coupures du lien l'ont épuisé, ce qui attend, et ce qu'elle tape entre-temps, arrive avec environ 20 s de retard.

**Message indécidable** (bloc E2E3b ; plan `docs/plans/2026-12-01-e2e3b-admission-hold.md` ;
modèle [tla/AdmissionHold.tla](tla/AdmissionHold.tla), section « AdmissionHold » de
[tla/README.md](tla/README.md)). L'ensemble admis d'une époque (une racine) n'est **connu**
qu'une fois la racine lue : la racine y entre aussitôt, ses variantes seulement après sa
lecture. Dans cet intervalle, un pair peut déjà synchroniser une variante que les deux
détiennent avec les mêmes têtes ; la jeter pour de bon laisserait l'indicateur sur
« Vérification… », car Automerge ne renvoie rien quand les têtes sont égales.

- **AH-1** Un message `sync`, `request` ou `doc-unavailable`, entièrement validé (émetteur,
  cible, identifiant de document, données), pour un document absent de l'ensemble admis tant
  que cet ensemble n'est pas encore connu, est **indécidable** : il **DOIT** être mis en
  attente, non refusé. Un `ephemeral` pour un document non admis est jeté aussitôt, avant toute
  dépense de budget ; il n'est jamais mis en attente. Ces trois types sont les seuls : un
  `history-request` ou une `history-page` pour un document non admis est refusé comme à l'étape 2,
  que l'ensemble soit connu ou non (bloc FM1b-4j1 ; une page arrive en réponse à une demande, donc
  pour un document que le demandeur admet déjà).
- **AH-2** Une fois l'ensemble connu, chaque message en attente est jugé : admis, il est remis
  au `Repo` quand son document est prêt (l'attente ci-dessus le garde jusque-là) ; jamais
  admis, il est jeté sans réponse, compté `not admitted`, et ses octets sont libérés. Seul un
  message remis compte comme reçu. Un message refusé alors que l'ensemble est déjà connu est
  jeté aussitôt, comme à l'étape 2.
- **AH-3** Une file d'attente par pair, à trois bornes : 4 messages par document, 8 Mio par
  pair, chaque message comptant au moins 1 Kio (un message vide coûte ce plancher), et
  4 × N messages par pair, N étant le plafond de l'ensemble admis (257 documents avant ED1, 529 depuis, §4.10.1). Un dépassement
  vide la file et réinitialise le pair avec la pause qui double (30 s à 600 s) ; les messages
  en attente ne survivent jamais à la session de leur pair.
- **AH-4** Ordre par (pair, document) : quand une trame arrive pour un couple qui a des
  messages en attente, ceux d'entre eux qui sont décidables sont jugés d'abord (remis ou
  refusés, dans l'ordre) ; la trame n'est remise directement que s'il n'en reste aucun en
  attente, sinon elle attend derrière eux. Le jugement a lieu aussi dans la tâche même du
  changement de l'ensemble admis, et quand le chargeur rend un document prêt.
- **AH-5** L'ensemble commence non connu. Il devient connu après la première lecture de la
  racine de l'époque, ou dès qu'aucune racine ne sera lue dans cette époque : l'ouverture
  échoue, le démarrage se termine sans ouvrir de racine (une invitation en attente, un projet
  absent, une racine à remplacer), ou l'espace de travail s'arrête — connu avec la racine
  seule, ou vide. L'échec tardif d'une ouverture plus ancienne ne règle jamais une époque plus
  récente.
- **AH-6** Un changement d'époque (une nouvelle racine) jette ce qui est en attente et ce qui a
  été entendu, et redémarre la session de synchronisation avec chaque pair annoncé (comme une
  nouvelle arrivée, qui annonce le nouveau projet), si bien qu'un document que les deux
  détiennent déjà avec les mêmes têtes est proposé de nouveau.

**Documents de fichier** (bloc ED1, §4.10.1, [ADR 0047] ; modèle [tla/FileDocs.tla](tla/FileDocs.tla)) :

- **ED-5 Ancre.** Pour un document de fichier, une modification à `deps = []` **DOIT** être sa genèse : acteur `aF`,
  `seq = 1`, `startOp = 1`, `time = 0`, et la dérivation du §4.10.1 redonne son `documentId`. Toute autre modification
  à `deps = []` est refusée, comptée `#rival-genesis`, et son message est jeté sans réponse. Le contrôle s'ajoute à la
  couverture (étape 3) et la précède. Une modification de l'acteur `aF` autre que la genèse est refusée de même,
  comme celle d'un acteur qu'Automerge dérive de `aF` (préfixe `13b22309`, une modification écrite à des têtes
  anciennes) : c'est `aF`. La genèse se reconnaît à son empreinte seule. Un document admis comme document de fichier le
  reste, quel que soit le nœud qui le nomme ensuite (l'admission est collante, ED-4) : l'ancre s'applique.
- **ED-6 Admission tardive.** Quand l'ensemble admis grandit (un nœud de G lu), le pair **DOIT**, pour chaque document
  nouvellement admis :
  - le demander (`find`) ;
  - réévaluer le partage de tous ses documents avec chaque pair : avec automerge-repo, `repo.shareConfigChanged()`.
  Le premier message d'un pair pour un document porte des têtes sans modification, puis ce pair se tait tant que ses
  têtes ne changent pas. Jeté avant la lecture du nœud (AH-2), ce message n'est donc jamais renvoyé, d'où la demande
  du receveur. `find` seul ne suffit pas : une poignée déjà en cache (une genèse ouverte, non publiée) revient sans
  qu'aucune synchronisation ne démarre (automerge-repo 2.5.6, `dist/Repo.js:398`). `shareConfigChanged`
  (`dist/Repo.js:749-750`, `CollectionSynchronizer.reevaluateDocumentShare`) la démarre avec chaque pair que la
  politique de partage autorise désormais.
- **Bornes.** La file d'attente d'AH-3 compte au plus 4 messages par document de l'ensemble admis, soit 4 × 529 par
  pair depuis ED1 ; les autres bornes d'AH-3 sont inchangées.

### 9.5 Éphémère

`ephemeral` porte la présence (`__presence`) ou le pilotage de présentation (`__present`),
≤ 1024 octets de `data` (`#ephemeral-too-big`), sur le flux PRESENCE. Budget par pair : 128
messages en rafale, 64 par seconde ensuite ; au-delà, jetés. Aucun relais sortant. Le
pointeur de présentation est en **dix-millièmes entiers** de la diapositive
(`#present-laser`) : le protocole n'a aucun flottant.

**Présence** (bloc FM1b-4j1, plan `docs/plans/2026-12-20-fm1b4j-one-repo-decoder.md` §1 ; [ADR 0052]). La présence
d'un document dit qui est là, sous quel nom, sur quel fichier, et où est sa sélection. Quatre canaux, chacun une chaîne
de texte dont la longueur se compte **en octets UTF-8** (jamais en unités UTF-16 ni en points de code) :

| Canal | Valeur | Longueur |
|---|---|---|
| `name` | nom affiché, sans point de code de l'ensemble H (PF-4) | 0 à 128 octets |
| `file` | identifiant du nœud de G du fichier montré (PF-1) : exactement 32 caractères hexadécimaux minuscules, la forme d'une clé de `nodes` (G9 R-nodes, §9.7) | 32 octets |
| `anchor`, `head` | curseurs Automerge de la sélection | 0 à 64 octets |

Les quatre messages de présence sont des maps **fermées**, aux seules clés que voici (exactement celles qu'émet
automerge-repo 2.5.6, `dist/presence/Presence.js`, `doBroadcast` et `send`) : `heartbeat` et `goodbye` = `{type}` ;
`update` = `{type, channel, value}`, un canal et sa valeur ; `snapshot` = `{type, state}`, l'état entier, lui-même
une map **fermée** d'au plus ces quatre clés, chacune facultative (automerge-repo envoie tout l'état local). Aucune
extension par clé n'est prévue dans ces maps : un canal ou un champ futur viendra par une nouvelle révision.

- **PF-1 Fichier montré.** `file` nomme le nœud de G (§4.10) du fichier que la personne montre, quelle que soit la
  présence qui le porte (celle de la racine ou celle d'un document de fichier). Une variante ouverte montre le fichier
  dont elle est issue, donc le nœud de celui-ci ; le fichier d'entrée a le sien (le nœud principal, `BLAKE3("inkwell/main-node/v1" ‖ root_url)[:16]`, §4.10) ; un fichier binaire,
  son nœud blob (§4.10.2). Absent, `file` signifie « inconnu », jamais « le fichier d'entrée ».
- **PF-2 Pas de nœud, pas d'annonce.** Un émetteur **NE DOIT PAS** annoncer `file` pour un fichier qui n'a pas de
  nœud dans son G : fichier non partagé (exclu, au-delà d'une borne, sous un nom refusé, trop gros : FD-8), ou en
  cours de publication tant que son nœud n'est pas écrit dans G ; il l'annonce dès que le nœud y est. Il n'annonce
  jamais un chemin : la présence ne révèle aucun fichier qu'un membre ne lit pas déjà dans G.
- **PF-3 Nœud inconnu.** Un receveur qui ne trouve pas le nœud dans son G (G en retard, nœud à la corbeille)
  **DOIT** montrer la personne présente, sans lieu ; ce n'est pas une raison de refuser le message. Le lieu suit le
  nœud : après un renommage, il se lit au nouveau chemin sans nouvelle annonce.
- **PF-4 Caractères cachés.** `name` **NE DOIT** contenir aucun point de code de l'ensemble **H**, figé sur
  Unicode 16.0.0 pour que le verdict ne dépende pas des tables Unicode du moteur (WebKitGTK, Chromium, Node et Go
  embarquent chacun les leurs, et `\p{…}` les suit) :

  H = `Cc` (`UnicodeData.txt`) ∪ `Default_Ignorable_Code_Point` (`DerivedCoreProperties.txt`) ∪ {U+061C,
  U+200E–U+200F, U+202A–U+202E, U+2066–U+2069} − {U+200C, U+200D, U+FE0E, U+FE0F}

  (PRECIS, [RFC 8264] §9.12 et §9.13 : commandes et ignorables par défaut interdits ; ZWNJ et ZWJ, U+200C et
  U+200D, restent permis comme la règle contextuelle JoinControl, §9.8 et annexe A.1, parce qu'ils forment les
  séquences d'émoji (« 👩‍💻 ») et plusieurs écritures ; U+FE0E et U+FE0F, sélecteurs de présentation texte et
  émoji, restent permis parce que des émoji ordinaires les portent (« ❤️ ») ; les commandes bidirectionnelles, toutes
  ignorables par défaut en 16.0, sont nommées pour qu'une révision qui en retirerait une échoue). H est **exactement**
  cette définition, pas « tout `Cf` » : U+13430–U+1343F ou U+1BCA4, par exemple, appartiennent à des écritures et ne
  sont pas ignorables par défaut. La **liste normative** est le
  fichier `protocol/testdata/presence-h.json`, produit par `protocol/cmd/presence-h/main.py` à partir des deux
  fichiers de l'UCD 16.0.0 dont il épingle le SHA-256 ; en voici les 20 plages (4 235 points de code), sorties du
  même script :

  U+0000–U+001F, U+007F–U+009F, U+00AD, U+034F, U+061C, U+115F–U+1160, U+17B4–U+17B5, U+180B–U+180F, U+200B,
  U+200E–U+200F, U+202A–U+202E, U+2060–U+206F, U+3164, U+FE00–U+FE0D, U+FEFF, U+FFA0, U+FFF0–U+FFF8,
  U+1BCA0–U+1BCA3, U+1D173–U+1D17A, U+E0000–U+E0FFF.

  H contient donc les autres sélecteurs de variante, U+FE00–U+FE0D et U+E0100–U+E01EF, par lesquels on cache des
  données dans un texte (« emoji smuggling ») ; la borne de 128 octets limite ce que U+FE0E et U+FE0F pourraient
  porter. Il contient aussi les étiquettes U+E0020–U+E007F (les drapeaux de subdivision s'annoncent en drapeau noir).
  Rien d'autre n'est refusé, ni l'absence de normalisation (NFC, NFKC). H ne change que par une nouvelle révision de ce paragraphe et du fichier. Un **émetteur** **DOIT**
  retirer de son nom les points de code de H avant de l'annoncer et **NE DOIT PAS** annoncer un nom de plus de
  128 octets (il le coupe à une frontière de point de code) ; `presenceName` de `@inkwell/protocol` et son pendant Go
  appliquent ces deux règles avec le prédicat même du receveur.
- **PF-5 Message entier.** Toute violation dans une présence (clé inconnue dans une map fermée, valeur hors de sa
  forme ; une cinquième clé d'état est forcément inconnue, d'où `presence.key`) fait **refuser tout le message** (§9.2.3), jamais la seule clé fautive : un
  receveur ne réécrit ni ne remet jamais d'octets qu'il n'a pas reçus. La raison du refus est l'une des suivantes,
  stable (c'est le `expect.reason` des vecteurs) ; quand plusieurs s'appliquent, la première dans l'ordre du tableau,
  puis, pour les valeurs, dans l'ordre `name`, `file`, `anchor`, `head`. Une clé `!` n'importe où dans `data` est
  refusée avant, avec la raison de §9.2.3 (N14).

  | Raison | Cas |
  |---|---|
  | `presence.type` | `type` absent, pas un texte, ou autre que `heartbeat`, `goodbye`, `update`, `snapshot` |
  | `presence.key` | une clé hors de celles de son message, ou dans `state` une clé autre que les quatre canaux |
  | `presence.channel` | `channel` d'un `update` absent, pas un texte, ou autre qu'un des quatre canaux |
  | `presence.state` | `state` d'un `snapshot` absent ou pas une map |
  | `presence.name` | valeur de `name` qui n'est pas un texte |
  | `presence.name.len` | `name` de plus de 128 octets UTF-8 |
  | `presence.name.h` | `name` qui contient un point de code de H |
  | `presence.file` | valeur de `file` qui n'est pas un texte de 32 caractères `[0-9a-f]` |
  | `presence.anchor` | valeur d'`anchor` qui n'est pas un texte de 0 à 64 octets UTF-8 |
  | `presence.head` | valeur de `head` qui n'est pas un texte de 0 à 64 octets UTF-8 |

  Un `update` porte sa valeur sous `value` ; ses raisons sont celles du canal qu'il nomme.

*Sécurité et confidentialité.* Un nom s'affiche chez les autres : les commandes bidirectionnelles de H sont celles de
Trojan Source (CVE-2021-42574), et ses autres caractères cachés feraient deux noms identiques à l'œil. Un identifiant
de nœud est ASCII, de taille fixe, ne nomme qu'un nœud que tout membre lit déjà dans G et ne dit rien d'un fichier
non partagé (PF-2). Un `snapshot` aux quatre canaux pleins tient en moins de 400 octets (358 tel qu'automerge-repo
2.5.6 l'encode), loin des 1024 octets de `data` : aucune valeur permise ne fait refuser l'état entier d'une personne
pour sa taille.

*Compatibilité.* Un appareil d'une révision antérieure, dont `snapshot-state` n'a pas `file`, refuse les `snapshot`
de celle-ci : avant R1, aucune version n'est publiée et le protocole est un brouillon (constaté, non atténué). Un
canal futur viendra par une nouvelle révision ; les maps restent fermées.

*Conformité.* Vecteurs `repo.json#presence-file-*`, `#presence-name-*`, `#presence-snapshot-*` (décodeur
`repo_message`) ; modèle exécutable : différentiel des décodeurs, sans état ([ADR 0052], point 9).

### 9.6 Pages d'historique (ADR 0031 M5)

- Un receveur qui n'a aucune copie d'un document admis, qui refuse un message de
  synchronisation au-delà des bornes de la garde avec une erreur récupérable, ou qui applique
  la règle H, envoie `history-request {documentId, have, max}` (`have` : ses têtes, ≤ 256 ;
  `max` : la taille maximale d'une page, enveloppe CBOR comprise, **fixée à `r` = 4 194 304**
  dans cette version — une autre valeur est refusée, `#history-request-wrong-max` ; le champ
  reste pour qu'une mineure future puisse l'assouplir, §1.4).
- Le destinataire répond par **une** page `history-page {documentId, changes, last}` : des
  modifications entières (0 à 256), formant un **préfixe causalement clos** (chaque dépendance
  d'une modification est dans le passé causal de `have` ou plus tôt dans la même page), dans
  l'ordre topologique, choisies parmi **toutes celles
  qui ne sont pas dans le passé causal de `have`** (les branches concurrentes comprises, pas
  seulement les descendants), dont l'**encodage** fait ≤ `max` octets (enveloppe CBOR
  comprise) et ≤ 16 Mio décompressés. Une modification est **indivisible** pour cette demande
  quand la page qui ne contiendrait qu'elle, **encodée**, dépasse `max` (`repo.json#page-route-*`) :
  elle part seule, annoncée `LARGE` indivisible et tirée par le vrac (§7.2, §8.1). Quand il
  n'a plus rien,
  il répond par une page **terminale** `changes = [], last = true` (`repo.json#history-page-terminal`).
- L'émetteur fait précéder chaque page, sur le flux REPO, des ATTEST et AUTHOR qui la couvrent
  (§5.6) ; une page de plus de 64 Kio passe par LARGE.
- C'est aussi le moyen de la **règle H** (§5.5) : un receveur qui a refusé ou laissé expirer
  des modifications d'un document les redemande ainsi, une fois la cause disparue.
- Le receveur passe la page par la chaîne §9.4, l'applique, la persiste, puis redemande avec
  ses nouvelles têtes, jusqu'à `last = true`. Le rythme est celui du receveur ; une reprise
  après redémarrage repart des têtes persistées. Il **PEUT** demander la page suivante dès la
  réception de la précédente, avant de l'appliquer, avec pour `have` ses têtes réunies à celles
  des modifications reçues — c'est une frontière valable **parce que** chaque page est un
  préfixe causalement clos : au plus **deux** pages en vol par (pair, document).
- *Coût.* Avec la part fixe de 4 Mio, une synchronisation initiale d'un historique de `H` octets
  demande `⌈H / 4 Mio⌉` pages successives (50 pour 200 Mio) ; à deux pages en vol, le coût en
  allers-retours est divisé par deux, sans dépasser la part.

### 9.7 Garde structurelle (normatif, [ADR 0030] §4 et [ADR 0031])

La garde décide si une modification Automerge `c` peut entrer, en fonction de `c` et de son
passé `before(c)` seulement (donc même verdict partout, sauf G8). Un refus fait jeter le
message entier. Deux implémentations **DOIVENT** rendre le même verdict.

| Règle | Contenu |
|---|---|
| G1 bornes | `c` se décode ; acteur de 1 à 32 octets ; modification ≤ 16 Mio décompressés et ≤ 65 536 opérations (analyse bornée **avant** Automerge) ; `deps` distincts ; `1 ≤ startOp`, `startOp + |ops| ≤ 2^53` ; actions `set`, `del`, `inc`, `make{Map,List,Text,Table}`, `markBegin`, `markEnd` ; types de donnée connus |
| G2 dépendances | dépendance inconnue : attendre (quota par émetteur) ; dépendance refusée : refuser |
| G3 chaîne d'acteur | `seq = 1` si l'acteur est absent de `before(c)`, sinon `(acteur, seq − 1) ∈ before(c)` |
| G4 Lamport | `startOp > maxOp(before(c))` |
| G5 objet | `obj` vaut `_root` ou désigne un `make*` de `before(c)` ou plus tôt dans `c` ; map/table : `key` ; liste/texte : `elemId` |
| G6 élément | `elemId` vaut `_head` ou désigne une insertion du même objet, dans `before(c)` ou plus tôt dans `c` |
| G7 `pred` | entrées distinctes, chacune une op `set`, `make*` ou insertion de `before(c)` (ou plus tôt dans `c`) sur le même objet et la même clé ou élément, jamais un `del` ni un `inc` |
| G8 unicité | un `(acteur, seq)` déjà admis avec une autre empreinte est refusé et prouve une équivoque (§4.8) |
| G9 schéma | pour l'index G (§4.10) : **R-root** — une op dont `obj` est `_root` n'est admise que dans G ; **R-nodes** — sur la map `nodes`, seule `makeMap` est permise, avec une clé de 32 caractères hexadécimaux minuscules et `pred` vide (ni `del`, ni scalaire, ni remplacement) (`repo.json#g9-*`) |
| G10 document complet | chargement isolé, puis chaque modification dans l'ordre topologique passe G1–G9 |
| G11 ancrage | rien d'un document dérivé avant son ancre (§4.6) ; ensuite, l'ancre est dans le passé de chaque modification |
| G12 auteur | tuple vérifié (§4.7), acteur = `actor(key, epoch)` ; exceptions : la genèse exacte G et le passé `legacy/<d>` |

## 10. Contrôle de flux et équité

### 10.1 Le principe unique

> Toute file a **un propriétaire, une borne et un crédit**. Un producteur sans crédit attend
> sans rien bloquer d'autre. Une boucle partagée par plusieurs pairs **NE DOIT** jamais
> attendre un pair. Un dépassement ne coûte qu'à celui qui l'a causé. Tout plafond partagé a
> des **parts réservées** (§10.6).

### 10.2 Sur le réseau

- **Crédit = celui du transport, par flux.** Un receveur dont la file d'un flux est pleine
  **DOIT** cesser de lire ce flux, sans le réinitialiser ; le transport freine l'émetteur, sur
  ce flux seulement.
- **Fenêtre de connexion** : voir §5.1 ; un seul flux de données (REPO) peut rester non lu
  par connexion.
- **Ce qui est toujours lu** : CONTROL (son traitement ne fait jamais attendre la lecture :
  une réponse qui ne trouve pas de place en sortie est différée par son curseur §6.1, ou
  ignorée pour ATTEST_WANT) et PRESENCE (on remplace). **Ce qui est lu au rythme du
  receveur** : REPO (place dans la file d'entrée), LARGE (réservation, §7.2).
- **Aucun délai sur la lenteur.** Une écriture bloquée parce que le receveur ne lit pas est de
  la contre-pression, pas une panne ; il n'y a pas de délai d'écriture sur CONTROL, REPO et
  PRESENCE. Une connexion morte est détectée par le transport (délai d'inactivité de QUIC,
  maintien de yamux, ping libp2p). Seul **l'arrêt complet** d'un transfert que le receveur a
  demandé ou réservé (LARGE §7.2, vrac §8.1) déclenche un échec, jamais un débit faible
  (ADR 0028 : un pair derrière un relais lent doit finir, même lentement).

### 10.3 Sur le pont interne

Le Stream Wails n'a pas de contrôle de flux : l'Annexe A définit des crédits explicites par
(pair, génération, voie), avec la règle de [RFC 9000 §4.1] (limites absolues,
idempotentes). Deux voies séparées : **en ligne** (messages REPO, fenêtre 4 Mio) et **LARGE**
(un objet à la fois, quelle que soit sa taille). Un gros objet n'occupe donc jamais la
capacité de la frappe. La présence n'a pas de crédit : à perte, coalescée par Go, jetée par la
webview si elle déborde.

### 10.4 Équité

Une boucle qui sert plusieurs pairs (livraison à la webview, traitement des SET, tirage du
vrac) choisit le pair suivant par **Deficit Round Robin** ([DRR]) : chaque pair qui a du
travail reçoit un quantum de 64 Kio par tour ; un pair inondant obtient au plus sa part. Les
pairs sans crédit sont sautés sans attendre. Dans la webview, le coût du décodage, de la
garde et de l'application est imputé à l'**auteur** (tuple §4.7), le transfert au pair qui
livre ([ADR 0031] F-A1).

### 10.5 Ordre d'émission vers un pair

Un écrivain par flux. Les flux étant séparés, l'ordre entre classes est l'affaire du
transport ; dans un flux, l'ordre d'origine. Sur CONTROL : HELLO, puis GOAWAY avant toute
autre trame en attente, puis SET et ATTEST dans l'ordre. Sur REPO : ATTEST et AUTHOR avant le
message qu'ils couvrent.

### 10.6 Plafonds partagés : parts réservées

> **Règle.** Un plafond `C` partagé par des **principaux** (pairs actifs, ou signataires
> debout) garantit à chacun une part `r = ⌊C / n⌋`, où `n` est le nombre courant de principaux
> éligibles. Un principal **sous sa part** est toujours admis : si `C` est atteint, on reprend
> à un principal **au-dessus** de sa part (le plus en excès, son élément le plus ancien),
> jamais à un principal sous sa part. Un principal au-dessus de sa part n'est admis que sur la
> place libre. Ce qu'on reprend suit la sémantique de sa classe : un élément d'état est oublié
> (il reviendra par l'anti-entropie ou la réconciliation) ; un élément de la classe dépôt est
> libéré avec la règle L.

**Parts fixes pour la mémoire réservée d'avance.** Quand une réservation n'est pas reprenable
(objet LARGE en cours de lecture), la part est **fixe** : `r = C / N_max`, avec `N_max` le
nombre maximal de principaux (64 pairs actifs, §16.1). La somme des réservations ne dépasse donc
jamais `C`, et tout nouvel objet ≤ `r` est admis aussitôt, même quand des pairs arrivent : il
n'y a rien à renégocier. Les parts dynamiques `⌊C / n⌋` restent pour ce qui est reprenable
(attestations, objets en attente).

Ainsi aucun principal, ni aucune coalition de `k` principaux, ne peut priver un principal
honnête de sa part ; un principal qui retient de la capacité (lecture au compte-gouttes) ne
retient que la sienne, plus du libre qu'on lui reprend dès qu'un autre en a besoin.

| Plafond `C` (§16) | Principaux | Reprise |
|---|---|---|
| attestations gardées : 65 536 clés, 64 Mio | signataires debout (écrivains) | oubli de sa plus ancienne (réconciliation §6.2) |
| objets LARGE réservés par le receveur : 256 Mio | **part fixe** `r = 256 Mio / 64 = 4 Mio` (64 = nombre maximal de pairs actifs) | jamais : un objet ≤ `r` est toujours admis ; plus grand, il est refusé et repris par pages ≤ `r`, ou tiré par le vrac s'il est indivisible (§7.2) |
| objets en attente de parents (SET) : 256 | pairs qui les ont livrés | oubli (tour suivant) |
| messages en attente de couverture ou d'auteur | pairs qui les ont livrés | refus, règle H |
| demandes de vrac servies : 2 par pair, `max(8, 2 × n)` au total | pairs actifs | BUSY |

Une borne qui est déjà **par principal sans total commun** (files d'un pair, budgets
éphémères, journal par auteur) n'a pas besoin de cette règle.

### 10.7 Pas d'auto-blocage

Le graphe « attend » est acyclique, donc aucune combinaison de files pleines ne bloque :

- lire CONTROL ou PRESENCE n'attend rien (§10.2) ;
- lire REPO attend la place dans la file d'entrée du pair, qui attend le crédit du pont, qui
  attend que la webview consomme ; la consommation de la webview n'attend **jamais** (a) une
  trame plus loin sur le même flux (les preuves précèdent les données, §5.6), (b) le flux
  CONTROL (une modification non couverte attend à côté, sans arrêter la consommation, et
  expire en refus, règle H), (c) un crédit **sortant** vers quelque pair que ce soit (la file
  sortante est bornée par document et remplace, §16.2 ; elle n'attend jamais), (d) un message
  LARGE (§5.6 point 3) ;
- un flux LARGE n'existe qu'après réservation (LARGE_REPLY) et se lit toujours ; la
  réservation suivante attend la livraison du précédent (voie LARGE du pont, même argument) ;
- sur QUIC, le crédit de connexion est partagé : le seul flux qui peut rester non lu (REPO)
  retient au plus sa fenêtre, plus, pendant un aller-retour après un changement de génération,
  l'ancien flux annulé (§5.1 c–d) ; CONTROL et PRESENCE trouvent donc du crédit, au pire après
  le RESET_STREAM d'un pair honnête, et un pair qui ne l'envoie pas voit sa session fermée en
  10 s (modèle `ConnCredit`) ;
- écrire n'attend que la lecture du pair ; aucun lecteur n'attend son propre écrivain.

Entre deux pairs, la seule dépendance croisée passerait par « la webview de A attend son envoi
vers B », exclue par (c). Les modèles vérifient : files bornées et générations (`RepoGen`),
crédit de connexion et webview arrêtée (`ConnCredit`) ; les crédits du pont sont argumentés
ici, non modélisés (§7.3).

## 11. Machines à états

### 11.1 Pair distant

```
          connexion authentifiée            HELLO valides des deux côtés
 Absent ───────────────────────► Sécurisé ─────────────────────────────► Actif ◄──────┐
   ▲      (clé valide §3.2,         │  HELLO absent/faux                   │   │        │ reprise
   │       membre ou fenêtre)       ▼                                      │   ▼        │ (règle B)
   │                              Fermé ◄──── GOAWAY / violation ─────── Restreint ────┘
   │                                │            (suspendu : CONTROL seul) │ suspension
   └──────── attente écoulée ──── Tenu (attente 2 s → 60 s) ◄──────────────┘ retrait → Fermé (refusé ensuite)
```

| État | Flux acceptés en entrée | Émis | Sortie |
|---|---|---|---|
| Sécurisé | CONTROL (HELLO d'abord) | CONTROL | Actif ou Restreint ; Fermé (10 s, PROJECT_MISMATCH, NO_COMMON_CAPABILITY) |
| Actif | tous | tous | Restreint (suspension de l'un des deux) ; Fermé (retrait, violation, fermeture) |
| Restreint | CONTROL (SET, ATTEST_WANT, GOAWAY) ; REPO, LARGE et PRESENCE réinitialisés sans sanction | CONTROL | Actif (reprise) ; Fermé |
| Fermé | aucun | GOAWAY éventuel | Tenu (violation, surcharge) ou Absent (retrait) |
| Tenu | — | — | Absent après l'attente (2 s, doublée à chaque incident dans les 10 min, 60 s au plus) |

Entrer en Actif applique la règle B (§7.3), envoie les `have`/`digest` (§6.1) et les
attestations gardées (§6.2). Quitter Actif ferme les flux REPO, LARGE et PRESENCE, libère
les objets retenus et les réservations, vide les files du pair, et la webview voit le pair
partir ; `gen` et `conf` sont gardés jusqu'à la fin de la session.

### 11.2 Objet LARGE

| Côté | États | Transitions |
|---|---|---|
| émetteur | Annoncé → Demandé (`LARGE_REPLY` 1) → Écrit → Fini ; Annoncé → Refusé (`LARGE_REPLY` 0) ; Annoncé → Oublié (10 min sans réponse) | Réinitialisé : règle I, sortie d'Actif, réinitialisation par le pair, 60 s sans progrès après `LARGE_REPLY` → règle L |
| receveur | Annoncé → Réservé (`LARGE_REPLY` 1) → Lu → Livré ; Annoncé → Refusé (`LARGE_REPLY` 0 : avis > `r`, ou indivisible tirée par le vrac) | Réinitialisé : idem ; Lu attend le crédit de la voie LARGE du pont |

### 11.3 Génération

§7.3 (règles I, B, A, R, T, W) et §7.4.

### 11.4 Pair vu de la webview

`Annoncé(s, g)` (PeerUp de l'époque (session s, génération g)) → `Poignée de main`
(arrive/welcome) → `Synchronise` → `Parti` (PeerDown, ou PeerUp d'une autre époque). Un
message du pont dont l'époque n'est pas celle du dernier PeerUp est jeté (règle T) : un
message tardif d'une ancienne session ne passe donc jamais, même si sa génération coïncide.

## 12. Ordre de vérification des octets non fiables

Chaque saut a **un seul point d'entrée**, qui applique les étapes dans cet ordre ; une
entrée qui échoue n'atteint jamais l'étape suivante.

| Étape | Réseau → Go (lecteur du flux) | Pont → webview (adaptateur, `@inkwell/protocol`) |
|---|---|---|
| 1. qui | clé valide (§3.2) ; membre, ou fenêtre d'invitation pour le salon seul ; limites de ressources libp2p | pair membre annoncé ; génération du message = génération courante (règle T) |
| 2. flux | identifiant de protocole (multistream-select), majeure de la session, nombre de flux (gestionnaire de ressources), préambule et règle A (§5.1, §7.3) | — |
| 3. taille | `length` ≤ borne, avant allocation ; LARGE : `size` réservée | taille ≤ borne du type (§16.2) |
| 4. droit de parler | type admis sur ce flux, dans cet état (§11.1), dans l'ensemble effectif | type admis (§9.2.3) |
| 5. place | file du flux : sinon on cesse de lire (REPO), on remplace (PRESENCE), on diffère (réponses CONTROL) | budgets du pair (§9.3, §9.5) |
| 6. forme | décodage strict (§1.3) | profil CBOR (§9.2.1), puis schéma et contexte (§9.2.3) |
| 7. preuve | signatures (§3.3) des objets, attestations, tuples d'auteur ; projet | — (fait par Go) |
| 8. admission | standing dans la liste (§4.9) ; journal ; ensemble admis (§4.10) | appareil membre ; document admis (§4.10) |
| 9. couverture | — | T10 (§9.4), attente bornée et réconciliation (§6.2) |
| 10. garde | — | G1–G12 (§9.7) |
| 11. effet | stocker, relayer, mettre en file avec sa génération | remettre au `Repo` |

## 13. Erreurs et réinitialisations

| Portée | Cause | Effet | Reprise |
|---|---|---|---|
| objet | objet signé bien formé mais refusé (auteur inconnu, rôle, ancien) ; modification refusée par la couverture définitive ou la garde | ignoré ou jeté, compté ; **pas** de règle L | anti-entropie |
| objet (vrac) | Bao invalide, taille fausse, réponse non sollicitée fautive | faute du pair (3 → 10 min sans l'interroger) | autre détenteur |
| génération | règle L (§5.5) : perte en transport, demande de la webview | règle I (§7.3) | nouvelle génération, Automerge resynchronise |
| document | règle H (§5.5) : message reçu mais non remis (refus, attente expirée, file pleine) | refus noté par (pair, document) | `history-request` (§9.6), au plus 1 par minute |
| flux | flux REPO ancien, flux en état Restreint | flux réinitialisé sans sanction | — |
| connexion | **toute trame ou tout préambule mal formé, sur tout flux** (sync, vrac) ; type interdit ; borne dépassée ; HELLO faux ou absent ; règle A violée ; trop de flux ; octet sur un flux ouvert | GOAWAY PROTOCOL_VIOLATION (ou code précis), fermeture, Tenu | après l'attente |
| connexion | cadence dépassée (§7.3), inondation | GOAWAY OVERLOADED, fermeture, Tenu | après l'attente |
| membre | retrait | fermeture, connexion refusée ensuite | réadmission |
| membre | suspension | Restreint | reprise |

Règle de portée : une **forme** fausse est une violation de la connexion (un pair honnête
n'en émet jamais) ; un **contenu** faux venu d'ailleurs (un blob relayé) est une faute ; une
**perte** est une génération ; un **refus** n'est rien de plus qu'un refus. GOAWAY est une
courtoisie : le récepteur **NE DOIT PAS** en dépendre.

## 14. Persistance et atomicité

1. **Remplacement atomique** : fichier temporaire du même dossier, `fsync`, renommage,
   `fsync` du dossier ([ADR 0020], `store.WriteAtomic`) ; un ensemble de fichiers se prépare
   dans `next/` et s'installe par renommage.
2. **Durable avant diffusé** : un objet signé localement (op, décision, accusé, annonce,
   attestation à retrouver, `epoch`) **DOIT** être persisté avant sa première émission.
3. **Vérifié avant stocké** : rien de ce qu'envoie un pair n'est écrit avant l'étape 8 du §12.
4. **Revérifié au chargement** : recharger un objet stocké repasse le décodage strict, la
   validation des clés (§3.2) et la signature ; un fichier qui échoue est mis en quarantaine
   (`.bad`), jamais effacé.
5. **Chargement = pli** : recharger un ensemble donne le même état quel que soit l'ordre.
6. **Caches** : sous le cache utilisateur (`inkwell/…`), `0700`, confinés par `os.Root`,
   nettoyés à la fin, à l'abandon et après 24 h ; jamais dans un `/tmp` en mémoire.
7. **Attente des modifications indivisibles** (§8.1) : sous le dossier de données du projet
   (`.inkwell/staging/<root>`, avec la liste de ses détenteurs et la carte des groupes vérifiés écrite par
   remplacement atomique), `0700`, `os.Root` ; **pas** un cache : conservée à travers les
   redémarrages et sans limite de durée, retirée seulement quand la modification est obtenue ou
   n'est plus voulue, ou, au plafond global de 1 Gio, si elle est inactive (§8.1) ; ces règles priment le point 6. Une reprise après plus de 24 h est
   testée (porte P-BORNES).
8. **Écriture d'une projection dans le dossier du projet** (fichier texte, ED-7, ou copie visible d'un blob, BN-10 ;
   **FM1b-2**, une seule primitive pour les deux). L'éditeur de la personne est un autre processus : `p.mu` ne
   l'arrête pas, et aucun système de fichiers ne compare un contenu au moment d'un renommage. Le remplacement du
   point 1 se fait donc en quatre temps, et une panne à n'importe quel instant se solde à la réouverture :
   1. contrôle de l'empreinte du fichier au chemin, puis copie des octets dans un fichier temporaire du dossier de
      travail d'Inkwell (`.inkwell/swap/`, sur le système de fichiers du projet, jamais dans un dossier de la
      personne), `fsync` ; si le chemin existe, une **marque
      d'échange** (les noms du dossier de travail, l'empreinte des nouveaux octets, leur point de synchronisation)
      est consignée dans l'enregistrement du chemin, `fsync` compris, avant toute publication ;
   2. **nouveau contrôle** de l'empreinte au chemin, juste avant la publication : si le fichier n'est plus celui
      qu'Inkwell a écrit (ou absent), rien n'est publié, le temporaire est retiré, la marque effacée, et l'écriture
      suit la règle de son type (fusion d'ED-7 pour un texte, fichier tenu de BN-10 pour un blob) ;
   3. publication par un **échange qui garde le fichier remplacé** : `renameat2(RENAME_EXCHANGE)` (Linux),
      `renameatx_np(RENAME_SWAP)` (macOS), `ReplaceFileW` avec un nom de sauvegarde, jamais vide (Windows).
      Ailleurs, ou quand le système de fichiers ne sait pas échanger (`EINVAL`, `ENOTSUP` : NFS, exFAT, SMB, un FUSE
      sans `rename2`), un renommage **sans remplacement** de l'ancien fichier vers le dossier de travail, puis du
      nouveau au chemin ; si le second échoue, quelle qu'en soit la raison, l'ancien fichier est remis au chemin
      sans remplacement, ou, si un fichier y est apparu, jugé comme au temps 4. Un renommage sans remplacement est
      natif (`RENAME_NOREPLACE`, `RENAME_EXCL`, `MoveFileEx` sans `MOVEFILE_REPLACE_EXISTING`) ou un lien suivi d'un
      retrait ; sans l'un ni l'autre, rien n'est publié et l'écriture échoue, le fichier en place. Un bandeau du fichier
      le dit : le dossier ne permet pas d'y écrire sans risquer une modification de la personne, et le fichier n'a pas
      changé. `ReplaceFileW` n'est pas atomique : chacun de ses échecs documentés laisse l'ancien fichier sous son nom
      ou sous le nom de sauvegarde, qu'Inkwell remet au chemin sans remplacement ou juge comme au temps 4. Un fichier
      supprimé depuis le nouveau contrôle est publié sans remplacement. `fsync` du dossier du chemin et du dossier de
      travail ;
   4. **jugement** du fichier remplacé, lu sans suivre de lien : un fichier ordinaire à un seul nom dont l'empreinte
      est celle consignée est supprimé ; tout autre chose (contenu différent, modification arrivée entre 2 et 3 ou
      écrite dans l'ancien fichier encore ouvert, lien symbolique, tube, fichier à plusieurs noms) n'est pas le
      fichier d'Inkwell : il est gardé sous un nom suffixé local, exclu (FD-7), et le bandeau « déplacé » le dit
      (§4.10.1). Chaque fichier gardé a son propre bandeau « déplacé », même quand un chemin est déplacé deux fois avant
      que la page l'ait vu ou qu'un nom gardé sert de nouveau : chaque avis porte un numéro, et la page accuse réception
      de chacun par ce numéro. Si aucun nom suffixé n'est libre ou ne tient, il est gardé dans le même dossier sous
      `inkwell-kept-` suivi de huit caractères aléatoires, et de l'extension quand elle tient. Il ne reste jamais dans
      le dossier de travail : la marque n'est effacée qu'une fois le fichier sous un nom visible. Aucun fichier n'est
      supprimé avant d'avoir été comparé. Un nom `inkwell-kept-` qui passerait dans ce dossier la longueur maximale d'un
      chemin est pris dans le dossier parent le plus proche où il tient (la racine du projet au pis) : un nom gardé est
      toujours un chemin valide et listé. L'enregistrement prend alors la nouvelle empreinte, et la marque est effacée.

   **Reprise après une panne.** À l'ouverture du projet, et avant toute écriture d'un chemin marqué, chaque marque
   d'échange est soldée : des octets au chemin égaux à l'empreinte de la marque sont consignés comme ceux d'Inkwell,
   et aucun autre ; dans le dossier de travail, les nouveaux octets sont supprimés, et tout autre fichier est remis
   au chemin sans remplacement si le chemin est vide, sinon supprimé s'il est l'ancien fichier d'Inkwell, et gardé
   sous un nom visible et signalé dans tout autre cas ; la marque est effacée en dernier. Un chemin que la personne a
   vidé après l'échange reçoit donc l'ancien fichier : sa suppression est défaite, aucun octet n'est perdu. Un
   temporaire qu'aucune marque ne nomme ne porte que des octets d'Inkwell et est supprimé.

   **Un seul processus par projet.** Les enregistrements, leurs marques et le dossier de travail n'ont qu'un
   écrivain : à l'ouverture, avant de rien lire ni écrire, Inkwell prend un verrou noyau exclusif sur
   `.inkwell/lease` (`flock`, `LockFileEx`) et vérifie que le fichier verrouillé est celui du chemin ; le verrou est
   gardé jusqu'à la fermeture, une panne le libère. Un second processus (un autre profil) est refusé sans rien lire
   ni écrire, et un système de fichiers qui refuse les verrous refuse l'ouverture. Si `.inkwell/lease` est remplacé
   pendant que le projet est ouvert, Inkwell n'y écrit plus rien.

   Aucun octet de la personne n'est ainsi détruit par une projection.

## 15. Propriété (informatif : organisation retenue par inkwell)

| État | Propriétaire unique | Accès des autres |
|---|---|---|
| connexions, flux, état §11.1 | `internal/transport/p2p` sur `protocol/libp2p` | instantané immuable publié atomiquement |
| files d'un pair, génération §7.3, curseurs §6.1 | acteur du pair (`internal/transport/session`, machines pures de `protocol/session`) | dépôt non bloquant |
| liste, journal, accusés, annonces, preuves, persistance | acteur `Wiring` | lecture concurrente (verrou court) |
| attestations gardées | magasin concurrent (parts par signataire) | lecteurs de flux (écriture), routeur (lecture) |
| objets LARGE, blobs, tirages | `blob.Service` et l'acteur du pair | API non bloquante |
| livraison à la webview, crédits du pont | `bridge.Router` | état coalescé |
| état Automerge, admission, couverture, garde | webview (`@inkwell/protocol`, adaptateur) | — |

Une goroutine partagée n'appelle jamais une écriture bloquante d'un pair ; elle dépose dans
une file bornée et continue.

## 16. Table des bornes

Chaque ligne donne une borne **normative** (sauf « impl. » : valeur d'inkwell, qu'une autre
implémentation peut choisir plus stricte sans gêner un pair honnête), sa part réservée
(§10.6), le comportement à la borne et la reprise. Les bornes sont des constantes exportées
de `protocol` ; un test par ligne vérifie la borne, la borne + 1 et la reprise.

### 16.1 Réseau

| Objet | Borne | Part réservée | À la borne | Reprise |
|---|---|---|---|---|
| montée en direct, appels (§8.6) | 1 en cours par pair ; 12 appels par pair sur toute heure (4 + 1 par 7,5 min) ; échelle lente plafonnée à 16 min | par pair | appel repoussé | jeton suivant |
| montée en direct, rondes DCUtR (§8.6) | 45 rondes par membre sur toute heure (9 + 1 par 100 s) ; 3 adresses par ronde ; aucune pour un non-membre | par pair | ronde sans adresse | jeton suivant |
| montée en direct, destinations non relayées (§8.6) | 174 destinations par membre sur toute heure (30 + 1 par 25 s) ; 4 places par nœud, bail 75 s, 12 destinations par place, 38 places par heure (8 + 1 par 120 s) | par pair et par nœud | numérotation refusée par le contrôleur | place suivante (FIFO) |
| montée en direct, échecs de numérotation UDP et IPv6 (§8.6) | aucun refus fondé sur les échecs passés (pas de détecteur de trou noir) ; les tentatives restent bornées par les seaux de destinations | par nœud | — | — |
| connexions | 2 par pair en régime, 4 au plus pendant un passage (circuit, direct, connexion supplantée en preuve P-15, appel croisé) ; membres : 128 en tout, dans un sens ou l'autre (impl.), dont 2 réservées à chacun des 63 autres membres, une troisième ou une quatrième seulement sur le reste ; un membre ajouté à la liste quand le reste est pris : le nœud ferme, juste assez pour que chaque part tienne, des connexions au-delà de la part propre (celles du membre le plus au-dessus de la sienne, la plus récente d'abord) ; relais configurés : 2 chacun, 4 relais au plus ; plus les connexions non vérifiées ; limites système et par sens de libp2p : 184 | 2 par membre | refusée | à la fermeture d'une autre |
| connexions non vérifiées (avant la poignée de main, ou non-membre identifié) | 16 par relais d'un circuit, désigné par son PeerID authentifié, jamais par son adresse IP ; 8 par adresse IPv4 (/32) ou préfixe IPv6 /56 (64 par /48) ; 48 en tout ; 15 s au plus ; admissions : seau de 16 jetons par origine, 1 de plus par 5 s ; le jeton d'un membre ou d'un relais configuré lui est rendu à sa poignée de main s'il est encore dû | par origine | refusée à l'ouverture | à la fermeture d'une connexion non vérifiée ; jeton suivant |
| connexions par IP (membres) | aucune borne par adresse ni par relais pour une connexion authentifiée d'un membre ou d'un relais configuré, ni pour une connexion sortante (8 membres derrière une même box, 63 derrière un même relais) | — | — | — |
| circuits par relais (relais inkwell) | 128 circuits par pair (64 × 2) ; réservations 256, 64 par IP ; connexions 64 par IP ; flux du service par pair et par sens 130, 8 192 en tout ; avec une liste Allow, un pair absent de la liste est refusé à sa poignée de main (il ne peut ni réserver ni relier) | par pair | `RESOURCE_LIMIT_EXCEEDED` | à la fermeture d'un circuit |
| flux par pair et par sens (gestionnaire de ressources libp2p, portées *protocol* × *peer*) | control 1, repo 1 (+1 en fermeture), presence 1, large 1 non lu ; vrac 1 ; salon 4 | — | violation (salon : réinitialisé) | Tenu |
| trame sync | 98 304 o | — | violation | Tenu |
| flux sync entrants par pair (§8.7.3) | 2 places dans l'ordre ; refus pour capacité : code `0x1002` ; nouvel essai après 50 ms, doublé jusqu'à 1 s, dans les 15 s de l'ouverture ; attente de son tour 60 s ; refus pour adhésion : code `0x494B0001` | par pair (toutes connexions, toutes générations) | flux réinitialisé avec le code, sans `ClosePeer` ; capacité : l'ouvreur réessaie, session inchangée ; adhésion : l'ouvreur suspend l'ouverture, rien n'est fermé | une place rendue (flux lu jusqu'à sa fin, ou parti sans trame) |
| cycle de vie d'un flux entrant, sync et vrac (§8.7.3, §8.1) | un seul lecteur ; deux voies ordonnées (sync, vrac), 2 places par pair et par voie ; vrac : accusé `0x01` et refus pour capacité `0x1002` comme sync ; en attente, sonde d'un octet au plus, essai suivant 250 ms au plus après le précédent, 256 o gardés au plus ; tour et annonce vus en 250 ms au plus ; budget de réception pris seulement à partir du tour | par pair et par voie | réinitialisation vue en 250 ms au plus, fin sans octet non lu aussitôt, fin derrière des octets non lus à son tour ; bloqué sur le budget : libéré par de la place rendue, la perte de sa connexion ou la fermeture du nœud | place rendue (flux lu jusqu'à sa fin, ou parti sans trame) |
| accusé de session sync (§8.7) | 1 octet `0x01` ; ouverture et accusé en 15 s ; écriture de l'accusé en 15 s | par flux | refus, violation ou délai : flux réinitialisé, sa connexion fermée, elle seule (P-16), aucun événement | autre connexion utilisable (P-17), ou nouvelle connexion |
| connexion supplantée (§8.7.4, P-15) | preuve de vie : un ping de 32 o (`/ipfs/ping/1.0.0`) sur chaque connexion plus ancienne, au plus une preuve en cours par connexion ; réponse attendue en 5 s (`T_vie`, deux fois l'aller-retour « mauvais » de §8.5.7) | par connexion | sans preuve : fermée à l'accusé d'un flux sync sur une connexion plus récente, jamais la plus récente ni la seule ; ses flux finissent comme perdus avec elle, sans `ClosePeer` ni événement | nouvelle connexion |
| trame vrac | 1 065 005 o | — | violation | Tenu |
| salon | requête 4096 o / 10 s ; traitement 3 min ; décision signée en 10 s au plus ; Ask : réponse en 120 s ; budget d'octets par membre (§8.9.5) ; reprise : 4 essais, après 2, 4 puis 8 s, dans 30 s (Redeem) ou 150 s (Ask) depuis le premier envoi | par pair | flux fermé ; débit : réinitialisé sans réponse | nouvelle requête ; reprise (IV-5) |
| salon, version 2 (§8.9) | requête 4096 o, clé ML-DSA-65 comprise ; Welcome : en-tête dans le délai de l'essai, 1 à 1024 objets de 1 à 16 384 o, 16 Mio au plus ; chaque objet en 30 s, le corps en 30 s + taille / 2048 o/s ; Welcomes d'un membre (IV-8) : seau de 16 Mio par appareil, plein au départ, 131 072 o/s, octets non écrits rendus | par appareil membre | flux réinitialisé sans réponse ; corps hors délai : échec de transport | reprise (IV-5) ; seau rempli |
| HELLO | 1024 o ; 10 s | — | GOAWAY | Tenu |
| preuve de lien (§8.8) | 5328 o par preuve, une par bout et par connexion ; 10 s depuis la connexion sécurisée | par connexion | connexion fermée, aucun repli | nouvelle connexion, nouvelle preuve |
| file d'entrée REPO d'un pair | 4 Mio et 1024 trames (impl.) | par pair | lecture du flux suspendue | dès que la webview consomme |
| file d'entrée CONTROL d'un pair | 512 Kio (impl.) | par pair | lecture suspendue **seulement** le temps que l'acteur `Wiring` traite (CPU et disque locaux) ; jamais à cause du réseau ni de la webview — « toujours lu » au sens de §5.1 (a) | immédiate |
| flux annulés en attente de RESET_STREAM | 1 par session ; 10 s | par session | GOAWAY PROTOCOL_VIOLATION, session fermée | reconnexion |
| modifications indivisibles en attente (disque, §14 point 7) | par `root` ; **un emplacement de 16 Mio par pair connecté** ; active ⇔ occupe l'emplacement d'un pair connecté qui la détient ; attribution seulement dans un emplacement libre, réservation atomique, **à l'entrée éligible de plus petit rang d'attente** (FIFO, persisté) avant toute nouvelle annonce ; rangs : ≤ 64 par pair ; **plafond global 1 Gio, pairs absents compris** (retrait, §8.1 : finies ou plus voulues, puis inactives sans détenteur connecté en LRU, puis éligibles du plus grand rang au plus petit ; octets retirés, rang gardé ; jamais une active) ; jamais remplacé, jamais sur un délai ; quota N10 de l'auteur crédité après vérification | par pair annonceur | l'annonce suivante du même pair attend ; la règle H continue auprès des autres détenteurs | reprise des groupes vérifiés, même après 24 h |
| index des modifications indivisibles | entrées vérifiées seulement ; ≤ 1 par ≈ 4 Mio d'historique stocké ; retirée avec le document ou la modification | par auteur (N10) | — | — |
| annonce indivisible | ≤ 16 777 216 octets (G1) | — | violation | — |
| flux LARGE | ≤ `r` = 4 194 304 octets ; une annonce ordinaire plus grande n'est qu'un avis (`LARGE_REPLY` 0, pages) | — | violation si un flux dépasse `r` | pages d'historique |
| PRESENCE par pair | 16 entrées, dernière par `sessionId` | par pair | la plus ancienne remplacée | — |
| file de sortie CONTROL d'un pair | 1 Mio (impl.) | par pair | curseurs SET différés ; réponses ATTEST_WANT ignorées ; commérage ATTEST jeté | tour suivant (15 s) |
| curseurs SET | 1 par (pair, set) ; 2 nouveaux par 15 s | par pair | demande ignorée | tour suivant |
| ATTEST_WANT | 64 demandes émises et 128 servies par pair et par 15 s (servies = 2 × émises) ; attente 30 s | par pair | demande non émise / ignorée | 15 s ; à 30 s, refus noté et `history-request` (règle H) |
| sortie dépôt d'un pair (pont) | voie en ligne 4 Mio ; voie LARGE 1 objet | par pair | la webview attend | crédit rendu |
| objets LARGE annoncés (émetteur) | 1 par pair, en attente de `LARGE_REPLY`, ≤ 10 min (dans la voie LARGE de la webview) | par pair | oublié au refus ou après 10 min ; état de synchronisation de ce document réinitialisé | règle H chez le receveur |
| objets LARGE réservés (receveur) | 1 par pair ; ≤ part fixe `r` = 4 Mio ; plus grand : refus (`LARGE_REPLY` 0), ou vrac si indivisible | 4 Mio (fixe) | refus | pages d'historique ≤ `r` (§9.6) |
| sessions par pair | 2 pendant un passage ; limites du gestionnaire de ressources = 2 × celles d'une session | — | la plus ancienne fermée | — |
| fenêtres QUIC | maximum de connexion ≥ maximum de flux + fenêtre initiale de flux + 1 Mio (go-libp2p v0.51.0 et quic-go v0.64.1 : 15 ≥ 10 + 0,125 + 1 Mio) ; fenêtres initiales réglées par le nœud (bloc PU1c, §8.7.3) : flux 128 Kio, connexion 1 Mio, avec (places × voies + 1) × fenêtre initiale de flux ≤ 3/4 × fenêtre initiale de connexion, soit (2 × 2 + 1) × 128 Kio = 640 Kio ≤ 768 Kio ; la fenêtre initiale de connexion est réservée au gestionnaire de ressources à l'ouverture de la connexion (184 connexions : 184 Mio des 256 Mio du nœud, bloc RF1 ; un circuit n'en réserve aucune), ses hausses aussi (auto-ajustement gardé) ; coût : 1,25 Mio/s par flux à 100 ms d'aller-retour tant que sa fenêtre n'a pas grandi | — | démarrage refusé (porte P-QUIC) ; la construction échoue si l'inégalité ne tient plus ; réservation refusée : connexion refusée | — |
| trames ignorables | 256 trames et 256 Kio par minute et par pair | par pair | OVERLOADED | — |
| sonde de lien (§8.5.7) | message : `len` ≤ 64, au plus 65 o gardés d'un message incomplet ; flux (gestionnaire de ressources libp2p, portées *protocol* × *peer*) : 4 entrants et 2 sortants par pair (2 connexions × (1 + 1 en fermeture), 2 × 1), tant que les portées *peer* et *transient* laissent de la place (la portée du protocole n'en réserve pas) ; par connexion, l'hôte en tient 1 entrant et 1 sortant ; négociation ≤ 10 s ; 1 PROBE par seconde, jamais à moins de 500 ms, `seq` ≤ (temps depuis l'acceptation, + 1/64) / 500 ms + 2 répondu, jusqu'à 20 de plus jeté ; 8 en attente ; 64 échantillons ; fenêtre 30 s, chiffre inconnu sous 200 paquets ou à moins de 15 s entre ses deux échantillons ; niveaux : perte 5 / 10 / 25 ‰ et 50 / 100 / 150 ‰, aller-retour 400 / 500 / 625 ms et 1,6 / 2 / 2,5 s ; crédit d'écho 1500 ms par connexion, 500 ms par écho ; `max_ack_delay` 26 ms s'il n'est pas exposé ; un ignorable par message, plus un, par flux ; nouveau flux entrant refusé 30 s après la fin du précédent ; 1024 o lus et jetés après le FIN du sondeur | par connexion | sonde jetée sans faute ; violation : flux de sonde réinitialisé (jamais la session), nouveaux flux du pair refusés 60 s ; fermeture sans réponse ou trop bavarde : réinitialisée | 60 s |
| progrès d'un flux LARGE | 60 s sans octet alors que réservé et lu | — | flux réinitialisé | règle L |
| génération | engagements et réessais 1 / 2 s par pair, doublé jusqu'à 60 s (mémoire 10 min) ; flux REPO entrants ≤ 2 / 2 s ; `gen ≤ 2^32 − 1` | — | retardé ; OVERLOADED ; fin de session (règle W) | — |
| vrac (demandeur) | 1 demande par (pair, hash), 2 par pair ; 30 s sans octet ; 3 échecs par plage ; 5 BUSY de suite | par pair | échec | autre détenteur |
| vrac (serveur) | 2 par pair ; `max(8, 2n)` au total ; 32 BUSY par pair et par minute ; 3 fautes → 10 min | ≥ 1 par pair | BUSY, puis silence | délai |
| transferts de blobs | 4 à la fois (impl.) | — | file d'attente | — |
| connexion réinitialisée | attente 2 s, doublée jusqu'à 60 s (mémoire 10 min) | — | refusée | après l'attente |
| liste des membres | 1024 ops (scellée) ; `have` ≤ 256 têtes | — | refus (scellée) | nouveau projet |
| objets en attente de parents | 256, 2 périodes | par pair livreur | oubli | tour suivant |
| journal de décisions | 8192 (scellé), 1024 par auteur, comptées dans le passé de chaque décision (§4.4, PD-8) | par auteur | refus | compaction (S2-R2) |
| annonces | `Q* + 2` par auteur (ADR 0031) ; attente L2 : 4 par auteur | par auteur | refus ; plus ancienne de l'auteur évincée | — |
| preuves | 1 par (key, epoch), 4 par key | par clé | ignorée | — |
| décision / accusé / annonce | 8192 / 8192 / 4096 o ; 64 parents ; 64 têtes ; 96 entrées (accusé) | — | refus | — |
| op v3 / attestation v2 (§4.11, §4.12) | 16 384 / 8192 o ; signature composite (`sigalg` 2) 3373 o ; clé liée ML-DSA-65 1952 o, une par appareil ; Welcome v2 ≤ 16 Mio, ops ≤ 16 Kio | — | refus ; objet classique : malformé (§1.4.2) | nouvelle invitation sous une nouvelle clé |
| attestations gardées | par (doc, signataire) : acceptée si elle apporte une tête nouvelle, éviction par plus petit `seq` au-delà de 256 têtes distinctes ; 65 536 clés et 64 Mio au total (impl. ≥) | ⌊C / signataires debout⌋ | reprise (§10.6) | réconciliation |
| attestations en attente de leur signataire | 2 périodes | par pair livreur | oubli | réconciliation |
| refus notés (règle H) | 1 drapeau par (pair, document admis), gardé jusqu'à la réponse ; `history-request` ≤ 1 par (pair, document) et par 60 s, refaite toutes les 60 s sans réponse | par pair | — | page d'historique |
| ticket | 1024 caractères ; 15 min ; usage unique | — | refus | nouveau ticket |
| rendez-vous d'invitation v2 (§8.4) | code en 8 s ; offre ≤ 15 min ; rejoindre ≤ 30 s ; pair silencieux 30 s (`T_pair`) ; trame du serveur ≤ 8192 o, 64 trames et 65 536 o par échange ; corps `pake` ≤ 256, `version` ≤ 2128, `"0"` 2514 (rejoint) et 4402 (hôte), `"1"` ≤ 84 caractères hexadécimaux ; 8 messages lus par échange ; un essai par code | par échange | fermeture (ErrRendezvous) ou Abort Invalid, échange fini | nouveau code |

### 16.2 Webview (couche dépôt)

| Objet | Borne | Part réservée | À la borne | Reprise |
|---|---|---|---|---|
| profil CBOR | profondeur 8 ; 4096 éléments ; map 64 ; tableau 256 ; entiers ≤ 2^53 − 1 | — | refus | — |
| poignée de main | 1024 o ; 3 `arrive` puis 1 / 20 s | par pair | jetée | attente |
| identifiants | PeerID, DocumentId ≤ 64 ; URL de document : 16 octets, 31 à 38 ; URL de nœud ≤ 160 | — | refus | — |
| éphémère | `data` ≤ 1024 o ; 128 en rafale, 64/s | par pair | jeté | seau |
| attente document non prêt | 4 par document, 8 Mio par pair | par pair | refus, règle H | page d'historique |
| attente de couverture | 4 messages par document et par pair, 8 Mio par pair, 30 s | par pair | refus, règle H | idem |
| attente de tuple d'auteur (G12) | 4 par auteur, 30 s | par auteur | refus, règle H | idem |
| attente de dépendances (G2) | quota par émetteur, ses plus anciennes évincées | par pair | refus, règle H | idem |
| couverture | 256 têtes par (doc, signataire) ; 1024 documents par signataire ; 10 000 documents | par signataire | les plus anciennes oubliées | réconciliation |
| garde | ≤ 65 536 opérations et 16 Mio décompressés par modification ; Worker 256 Mio | — | refus (avant Automerge) | pages d'historique |
| file de sortie d'un pair | **au plus 1 message en attente de crédit par (pair, document)** ; au plus 64 documents en synchronisation initiale par pair (les autres entrent à mesure) ; 16 Mio (impl.) | par pair | un nouveau message pour un (pair, document) qui en a déjà un en attente le **remplace**, et l'état de synchronisation Automerge de ce seul (pair, document) est réinitialisé (correctif de cycle de vie, ADR 0031) ; au-delà de 16 Mio, plus aucun document n'entre en synchronisation ; **jamais de règle L** | à mesure des crédits |

### 16.3 Pont interne (Annexe A)

| Objet | Borne | À la borne |
|---|---|---|
| enveloppe `net` | 64 Mio (limite Wails) ; pair ≤ 64 o | refus |
| crédit par (pair, époque, voie) | en ligne : fenêtre 4 Mio ; LARGE : 1 objet | violation : session du pont fermée, la webview se recharge |
| présence (kind 13, v1 : webview → Go, OB-2, OB-3) | pas de crédit ; au plus 128 messages et 128 Kio en attente par pair, côté Go | le message qui ne tient pas est jeté et compté, jamais une resynchronisation ni une coupure ; la coalescence par clé vient avec E2E3f |
| notifications d'état (rôles, attestations, suspension, ensemble admis) | coalescées : dernière valeur par clé | — |
| `store` | 1026 voies ; page ≤ 1 Mio ; valeur ≤ 32 Mio ; clé ≤ 4 composants de 128 o | refus |
| `preview` | requête ≤ 1 Kio ; 40 pages ; trame ≤ 48 Mio | refus |
| `present` | trame ≤ 8 Mio ; 6 fenêtres ; 256 trames / 32 Mio par fenêtre | trame suivante jetée |

**Boîte d'envoi par pair (E2E3e, règles OB-1 à OB-6 ; modèle `tla/BridgeOutbox.tla`).** Le routeur ne juge jamais un
pair sur la longueur de sa file, ni par un compte ni par une minuterie : une file qui grandit n'est pas un pair qui
ne lit pas.
- **OB-1, une seule coupure, dans le transport.** Seul le transport dit « ne lit pas » : sync/1 par
  `frame.WriteProgress` (90 s sans progrès par écriture de fragment, plus `S/FloorRate`), puis règle L ; sync/2 par SP-4.
  Le routeur n'attend jamais un pair : les autres pairs ne sont pas retardés.
- **OB-2, deux classes.** Le routeur les distingue par le kind : 13 Presence (message `ephemeral`) et 3 Message
  (synchronisation) ; la charge reste opaque et inchangée.
- **OB-3, la présence est avec perte.** Au plus 128 messages et 128 Kio en attente par pair ; au-delà, le message est
  jeté et compté, jamais une resynchronisation, jamais compté dans OB-4.
- **OB-4, la synchronisation est bornée en octets** : 16 Mio de Σ (longueur + 64 o) ; un message trop gros est compté
  à part, un seul à la fois, et attend seul dans la voie LARGE.
- **OB-5, au débordement, garder le début et resynchroniser après la vidange** : rien d'admis n'est annulé ; une fois
  la file vide, l'expéditeur du pair appelle `Resync` (règle L : flux remplacé sur la connexion ouverte, PeerDown puis
  PeerUp), le flux remplacé étant fermé et non réinitialisé, de sorte que rien de ce qui lui a été écrit n'est perdu chez le
  pair ; la présence est aussi jetée tant que le pair est dû, pour que la file se vide ; si le transport ne promet pas de
  PeerDown, le routeur ferme lui-même l'époque (PeerDown puis PeerUp vers la webview) ; Automerge n'envoie alors que ce
  qui manque au pair, donc le cycle converge.
- **OB-6, une resynchronisation est cadencée, jamais refusée** : une par pair toutes les 2 s, doublant jusqu'à 60 s dans
  les 10 minutes (§7.3, règles I et R) ; une demande trop proche s'exécute à la fin de la cadence ; le pair reste
  connecté et admis, invitation comprise. Une coupure du transport (OB-1) n'est pas cadencée : elle coûte déjà 90 s.
Les redémarrages de la règle P-18 (§8.7.3), qu'une perte soit vue par le receveur ou par l'émetteur, suivent la
même cadence.

## 17. Considérations de sécurité

- **Modèle de menace** (N7) : n'importe quel membre, y compris un appareil qui écrit ou un
  admin retiré, peut être malveillant ; il ne doit jamais gêner les autres. Les inconnus ne
  parlent qu'au salon, pendant une fenêtre d'invitation. Les admins en place sont de confiance
  ([ADR 0017], résiduel R7 de l'[ADR 0031]). Une admission par le salon se rejoue sans effet par
  l'appareil admis et se refuse à tout autre (§8.2, IV-1 à IV-3).
- **Authentification** : TLS 1.3 (sur QUIC comme sur TCP) lie chaque connexion à une clé
  Ed25519 ; le relais voit qui parle à qui et combien, jamais le contenu. Sans la validation
  du §3.2, une clé d'ordre petit enregistrée comme membre rend son identité publique (N-1).
- **Autorisation** : la liste signée (§4.9) décide qui se connecte et avec quel rôle ; les
  objets signés sont rejouables mais idempotents ; une attestation compte tant qu'elle est
  gardée (§6.2, au plus 256 têtes par document et par signataire) et que son signataire écrit
  encore. L'écriture exige la couverture (§9.4),
  l'auteur exact de chaque modification (G12) et la garde (§9.7) ; aucune de ces vérifications
  ne se négocie (§5.4).
- **Épuisement** : chaque file, carte et octet disque a une borne et un propriétaire (§16) ;
  chaque plafond partagé a des parts réservées (§10.6) ; l'attente des modifications
  indivisibles est plafonnée à 1 Gio sur disque, pairs absents compris, avec un emplacement
  garanti par pair connecté (§8.1) ; rien n'est lu sans crédit (§10.2) ;
  aucune boucle partagée n'attend un pair ; aucune combinaison de files pleines ne bloque
  (§10.7).
- **Résiduel de volume (Majeur jusqu'au quota N10)** : un appareil qui écrit peut produire
  beaucoup de modifications **valides** (couvertes, signées, conformes à la garde). Un CRDT
  byzantin garantit la convergence, pas la résistance au volume : chaque pair paie le CPU de
  la garde et le stockage. Le DRR imputé à l'auteur (§10.4) borne sa part de CPU ; le quota
  disque cumulé par personne qui écrit (exigence N10, ADR 0031 « Décision de l'utilisatrice »)
  bornera le stockage ; d'ici là, la détection et l'alerte de D-3 (256 Mio/jour par auteur)
  s'appliquent. L'auto-équivoque (R1) est un résiduel Critique accepté.
- **Rétrogradation** : impossible par un tiers (HELLO authentifié) et sans effet par un pair
  (§5.4).
- **Post-quantique** (§3.5, §4.11.6) : échanges de clés hybrides (§1.4.3) ; toute liste hybride dès sa genèse, chaque
  op signée en composite ML-DSA-65 + Ed25519 sous la clé liée que l'op d'admission de son auteur a inscrite ; aucune op
  classique. Résiduels : clé mal inscrite par un admin, admissions concurrentes aux clés différentes.
- **Horloges** : l'expiration du ticket et le `seq` des attestations (millisecondes Unix)
  dépendent de l'horloge locale ; un appareil **DEVRAIT** prendre `max(dernier seq connu + 1,
  maintenant)`.
- **Secrets** : le secret du ticket est comparé en temps constant, à usage unique, jamais
  journalisé ; aucun octet de charge n'est journalisé.
- **Sonde de lien** (§8.5.10) : un pair qui ment sur ses compteurs ne fausse que le chiffre de
  son propre lien, borné à 0–1000 ‰ et jamais au-delà de ce qui a été envoyé ; un relais qui
  répond fixe le chiffre de premier saut de ceux qu'il relaie ; le chiffre n'entre dans aucune
  décision ; au plus `3 + 2 × t` échos par connexion ; une sonde jetée n'est jamais une faute.
- **Montée en direct** (§8.6) : un non-membre n'obtient ni ronde DCUtR, ni place dans la file, ni
  numérotation directe ; ce qu'un membre fait poinçonner ou composer au nœud est borné par ses seaux
  (45 rondes, 174 destinations par heure), ce que tous ensemble font par le seau du nœud (38 places
  par heure, ≤ 456 destinations) ; un membre qui pointe ses adresses vers une victime ne lui envoie
  pas plus.

## 18. Considérations de confidentialité

Selon [RFC 6973] :

- **Relais** : il connaît les PeerID et adresses des deux bouts, l'heure et le volume. Le
  mode « relais seulement » cache l'adresse IP aux autres membres.
- **Réseau local** : mDNS (`_inkwell._udp`) annonce le PeerID seul ; pendant une fenêtre visible
  (10 min, ouverte par une personne), `Hello` du salon révèle à tout appareil du réseau local le nom
  de la machine, le titre du projet et le nom que la personne a choisi dans l'application (vide si
  elle n'en a choisi aucun) ; hors de la fenêtre, rien (§8.9.1, §8.9.6). Un Ask fini sans décision
  répond `NoAnswer`, ce que le temps d'attente disait déjà. La découverte locale se désactive.
- **Ticket** : il contient le `ProjectID`, le PeerID et les adresses de l'hôte ; il se
  partage comme un mot de passe. Le serveur Wormhole public voit le numéro du code, les deux
  `side`, l'adresse IP de chaque appareil, des tailles fixes et l'horaire, jamais le ticket (§8.4.6).
- **Entre membres** : HELLO révèle le `ProjectID` ; attestations et tuples d'auteur révèlent
  l'heure et le volume des modifications ; la présence, curseur et nom affiché. Rien ne sort
  du projet.
- **Sonde de lien** (§8.5.10) : aucun contenu, adresse, identifiant ni horodatage ; `received`
  dit au sondeur combien de ses paquets sont arrivés, ce que les ACK lui disent déjà en grande
  partie ; le délai de l'écho laisse deviner la charge du répondeur (résiduel accepté) ; le
  chiffre reste local.

- **Montée en direct** (§8.6) : les adresses publiques du nœud ne sont envoyées dans un CONNECT qu'à un
  membre ; un inconnu admis par la fenêtre d'invitation n'en reçoit aucune et n'a aucun chemin direct
  automatique vers le nœud.

## 19. Écarts avec le code au 2026-11-01

Les parties *existantes* sont émises telles quelles. Tout le reste est à implémenter selon
l'[ADR 0034] ; l'[inventaire](inventaire.md) relie chaque écart à `fichier:ligne`. Écarts
notables de l'existant : clé non validée (N-1) ; l'adaptateur webview encode avec `encode` de
`cbor-x` sans réglage (tag 64, refusé par §9.2.1) et décode avec `cbor-x`, qui accepte les clés
en double (N-12) ; le pointeur de présentation est en flottants (§9.5) ; `handshake` sans
`targetId`. Le pont v1 (E2E3e) suit les règles OB-1 à OB-6 du §16.3 : kind 13 (webview → Go), file de
présence avec perte, file de synchronisation bornée à 16 Mio, resynchronisation après la vidange et cadencée ; le
`Reset` du pair par une longueur de file, avec son refus de 2 s à 60 s, n'existe plus (inventaire, R-Reset).

## 20. Registres

### 20.1 Types de trame (majeure 2)

`0x00` réservé ; `0x01`–`0x07`, `0x09`–`0x0B` : §5.2 ; `0x08` retiré ; `0x0B`–`0x3F`
(critiques) : à attribuer par une mineure, chacun lié à une capacité et à une classe de flux ;
`0x40`–`0x7F` (ignorables) : à attribuer par une mineure, sans capacité, dont GREASE `0x4A`,
`0x5A`, `0x6A`, `0x7A` ; `0x80`–`0xFF` : réservés à une majeure. Une extension ignorable doit
tenir dans le budget des trames ignorables (§16.1) ; plus bavarde, elle prend un type
critique et une capacité.

### 20.2 Capacités (CAPS) et TLV du HELLO

| id | Capacité | État |
|---|---|---|
| 0x0001 | `core/2` : toute cette spécification | **obligatoire** |
| 0x0002–0x0005 | anciennement `member-op/2`, `policy/1`, `history/1`, `changesig/1` : incluses dans `core/2` | retirées, jamais réattribuées |
| 0x?A?A | GREASE (16 valeurs) | à ignorer |

TLV du HELLO : `0x0001` PROJECT, `0x0002` CAPS, `0x0004` VERSIONS, `0x0008` SESSION_NONCE, `0x?A?A` GREASE ; le reste à
attribuer (pair : ignorable ; impair : à comprendre).

### 20.3 Codes GOAWAY

`0x01` NO_ERROR · `0x02` PROTOCOL_VIOLATION · `0x03` HELLO_TIMEOUT · `0x04` PROJECT_MISMATCH ·
`0x05` NO_COMMON_CAPABILITY · `0x06` NOT_MEMBER · `0x07` OVERLOADED · `0x08`
UNSUPPORTED_CRITICAL · `0x09` VERSION_DOWNGRADE. Un code inconnu se lit comme
PROTOCOL_VIOLATION.

### 20.4 Domaines de signature

`trust-op` (§4.1, §4.2) · `attest` (§4.3) · `policy-op` (§4.4) · `final-ack` (§4.5) ·
`listing-op` (§4.6) · `change` (§4.7) · `link-proof` (§8.8) · réservés : `actor`, `recovery`. Un domaine ne contient
ni `/` ni octet nul. Avec `sigalg` 2 (§3.5), le domaine `d` donne le contexte `"inkwell/" || d || "/v2"` de la
signature composite ; avec Ed25519 seul, le préfixe `"inkwell/" || d || "/v1" || 0x00` du §3.3. (Les dérivations BLAKE3 `inkwell/doc/v1` et `inkwell/actor/v2` ne sont
pas des domaines de signature.)

### 20.5 Genres de décision (§4.4)

| `kind` | Nom | Corps | Bloc |
|---|---|---|---|
| 1 | `trash` | geste, total, nœuds avec la demande réglée | FM1c-4b1 |
| 2 | `keep` | le même | FM1c-4b1 |
| 3 | `restore` | auteur et identifiant d'un geste `trash` | FM1c-4b1 |
| 4–255 | non attribués : gardés sans effet (PD-3) | opaque | — |

Un nœud a une seule forme de valeur : l'un de ces genres, jamais une chaîne. Les autres décisions citées par cette
spec et par [ADR 0031] gardent leur nom, sans octets tant que leur bloc n'existe pas : `mode` (`approval` | `free`),
`main` (nœud) et `node = purged` avec FM1c-14 ; `doc` (`kept` | `trashed` | `purged`), `quota` (clé, `grant`), `legacy`
(document, têtes), `equiv` (document, `seq`, empreinte) et `format` (mineure ≥ 0 que le projet exige, §1.4.4 ; absente
= 0) avec l'étape 8. Chacune recevra un `kind` et un corps ici.

### 20.6 Identifiants de protocole

`/inkwell/control/2.0.0` · `/inkwell/repo/2.0.0` · `/inkwell/presence/2.0.0` ·
`/inkwell/large/2.0.0` · `/inkwell/bulk/2.0.0` (§8.1, accusé d'acceptation, remplace `1.0.0`) ·
`/inkwell/lobby/2.0.0` (§8.9, le seul salon) ·
`/inkwell/linkprobe/1.0.0` (§8.5 ; hors session, sans capacité : son absence est permise,
§8.5.9). `/libp2p/dcutr` (DCUtR de libp2p, inchangé ; rythme et bornes : §8.6). `/inkwell/sync/2.0.0` (§8.7, session existante avec accusé d'acceptation et règle P-18) remplace
`/inkwell/sync/1.0.0`, qui n'est plus servi ; la session 2.0 (§5) retirera `sync` (bascule nette). Une nouvelle classe de session
s'ajoute par une mineure, liée à une capacité.

### 20.7 Raisons de refus du salon

`1` Invalid · `2` Declined (une personne a refusé) · `3` Busy · `4` Failed · `6` NoAnswer (personne n'a décidé :
`T_ask` ou fin de la fenêtre, §8.2.2 ; bloc PQ1d2c4c) ; `5` réservé (ex-TooLarge : plus produit, refusé au décodage).
Toute autre valeur, `0` comprise, est refusée au décodage (§8.9.1).

### 20.8 Types de message de la sonde de lien (`/inkwell/linkprobe/1.x`)

`0x00` réservé ; `0x01` PROBE, `0x02` ECHO (§8.5.4) ; `0x03`–`0x3F` (critiques) : à attribuer
par une majeure seulement ; `0x40`–`0x7F` (ignorables) : à attribuer par une mineure, dont GREASE
`0x4A`, `0x5A`, `0x6A`, `0x7A` ; `0x80`–`0xFF` : réservés à une majeure. Une extension ignorable
doit tenir dans le budget des ignorables (§8.5.4 : un par message critique, plus un, par flux) et
ne demande au lecteur que de la sauter, sans état ni réponse ; plus bavarde, ou exigeant un
traitement, elle prend une majeure.

### 20.9 Invitation par code (§8.4)

`AppID` : `inkwell.app/invite/v2` (`inkwell.app/invite/v1` retiré, bloc PQ1e). `app_versions` :
`"inkwell-invite": 2`. Messages `M` : `0x01` Key · `0x02` Sealed · `0x03` Done · `0x04` Abort ;
raisons d'Abort : `1` Update · `2` Invalid. Suite HPKE : (`0x647A`, `0x0001`, `0x0002`), mode PSK `0x01`. Étiquettes :
`"inkwell/invite/v2"` (info d'HPKE et `psk_id`), `"inkwell/invite/v2/transcript"` (transcription),
`"inkwell/invite/v2/psk"` (dérivation de la PSK). Serveur par défaut : `wss://relay.magic-wormhole.io/v1`.

### 20.10 Algorithmes de signature (`sigalg`, §3.5)

`0` réservé · `1` Ed25519 seul (§3.3 ; implicite dans les objets v1 et v2, jamais écrit) · `2`
`COMPSIG-MLDSA65-Ed25519-SHA512` ([RFC 10073], OID 1.3.6.1.5.5.7.6.48 : signature 3373 o, clé liée ML-DSA-65 1952 o,
contexte `"inkwell/" || domaine || "/v2"`) · `3`–`127` : à attribuer par une mineure, avec la décision `format` ·
`128`–`255` : réservés à une majeure. Un objet qui porte `sigalg` 0 ou 1 est mal formé ; un `sigalg` non attribué fait
ignorer l'objet (§1.4.2).

## 21. Conformité, vecteurs et modèle

- **Vecteurs.** Les fichiers [vectors/](vectors/) sont normatifs :
  `{spec, spec_version, generator, keys?, vectors: [{id, status, enforce?, description,
  decoder, context?, input_hex | inputs_hex | (input_sha256, recipe) | events, verdict, expect?,
  current_go?, scope?}]}`. Un vecteur trop gros pour être recopié (≥ 4 Mio) donne l'empreinte SHA-256 de son entrée et la recette exacte pour la régénérer avec le générateur. `verdict` : `accept` ou
  `reject` ou `ignore` (jeté sans erreur ni sanction) ou `incomplete` (il faut lire la suite :
  ni accepté ni refusé) ; `expect` : ce qu'une implémentation
**DOIT** reproduire ; `context` : l'état du
  receveur dont le verdict dépend (pair authentifié, receveur, ensemble admis, génération et
  mode, annonces lues) ; `status` : `normative` (octets déjà émis par inkwell) ou `proposed` ;
  `enforce` : l'étape de migration de l'[ADR 0034] à partir de laquelle les exécuteurs
  l'exigent (avant, ils l'exécutent et signalent sans échouer) ; `current_go` : comportement
  actuel quand il diffère ; `scope` : `transport` pour un format de la couche libp2p qui
  n'atteint jamais la webview (la sonde, §8.5) — seules les implémentations de cette couche
  l'exécutent, `@inkwell/protocol` non ; `events` : un script de machine à états, des
  événements dans l'ordre `{op, at_ms, …, expect}` (`at_ms` : instant en ms d'une horloge
  monotone ; `context`, pour l'hôte, le transport et les rôles du pair). Les minuteries
  n'agissent qu'à un événement (un `tick` ou une lecture), jamais entre deux. Valeurs par défaut
  d'un champ absent : `writable` vrai, `sent`, `sent_now`, `received` et `pto_ms` 0, `roles` (un
  événement ou le contexte) vide si absent ou `null` ; un vecteur de message (`linkprobe_message`)
  porte **exactement un message** : des octets en trop sont un refus. Sondeur (`linkprobe_prober`,
  état d'une connexion neuve) : `open` (`expect` : `ok`, `backoff`, `already_open` ou
  `exhausted`), `probe` (`sent`, `writable` ;
  `expect` : le PROBE en hexadécimal, ou `no_stream`, `too_soon`, `skipped`, `exhausted`),
  `receive` (`message_hex`, `sent_now`, `pto_ms` ; `expect` : `accepted`, `late`, `stale`,
  `ignored`, `violation` ou `discarded`), `ended` (fin du flux), `restart` (nouvelle connexion),
  `loss` (`expect` : le chiffre en ‰, 65535 = inconnu), `level` (`expect` : `good`, `fair`,
  `poor` ou `unknown` ; l'événement fait avancer l'hystérésis, §8.5.5 étape 6). Répondeur
  (`linkprobe_responder`, une
  connexion établie au premier événement) : `stream` (`action` : `open` ou `end` ; `expect` : `ok`
  ou `refused`), `receive` (`message_hex`, `received`, `writable` ; `expect` : l'ECHO en
  hexadécimal, ou `dropped`, `ignored`, `violation`, `discarded`). Hôte (`linkprobe_host`,
  connexion établie au premier événement, `context` : `transport` `quic` (v1 ou v2, brut) | `tcp` |
  `circuit` | `webtransport`, `roles` : liste parmi `member`, `relay`, `relay_client`, vide pour un
  invité) : `tick` (`sent`, `writable`), `negotiated` (`ok`, `sent`, `writable`), `outbound_data`
  (`data_hex`, `sent_now`, `pto_ms`), `outbound_ended`, `close`, `inbound_opened` (`stream`),
  `inbound_data` (`stream`, `data_hex`, `received`, `writable`), `inbound_ended` (`stream`,
  `fin`), `roles` (`roles`), `loss`, `level` ; un événement `inbound_data` est **une lecture** : ses octets
  peuvent contenir plusieurs messages ou un morceau, et `writable` vaut pour le premier message
  écrit, l'écrivain étant ensuite occupé jusqu'à l'événement suivant ; `expect` : la liste ordonnée
  des actions demandées (`open_out`, `write_out:<hex>`, `reset_out`, `fin_out`,
  `write_in:<flux>:<hex>`, `reset_in:<flux>`, `refuse_in:<flux>`, `fin_in:<flux>`). PTO
  (`linkprobe_pto`, `context` : `srtt_us`, `rttvar_us`, `max_ack_delay_us` ou `null` s'il n'est pas
  exposé ; `expect` : `pto_ms`). Niveau (`linkprobe_level`, `context` : `kind` `loss` (valeur en ‰)
  ou `rtt` (en ms), `from` : le niveau d'avant (`unknown`, `good`, `fair`, `poor`), `value` ;
  `expect` : `level`, le niveau après un pas, §8.5.5 étape 6). Les vecteurs de la sonde sont
  `proposed` : inkwell ne les émet pas encore.
- **Générateurs.** `protocol/cmd/vectors` (Go, vrais codecs : `trust`, `blob`, `invite`,
  `bridge`, `sig`, `crypto/ed25519`, `crypto/mldsa` ; `policy.json` conservé tant que le codec
  `policy` est absent de cette branche) et
  `protocol/cmd/repo-vectors/main.cjs` (Node : `cbor-x` 1.6.7, `@automerge/automerge` 3.5.0), et
  `protocol/cmd/repo-vectors/filegenesis.mjs` (Node : `filegenesis.json`, genèses de §4.10.1), et
  `protocol/cmd/fingerprint-vectors/main.mjs` (Node, `node:crypto` seul : `fingerprint.json`, §8.9.6) ; les
  vecteurs `proposed` d'un format qui n'a pas encore de codec sont produits par des encodeurs
  écrits d'après cette spec, dans ces mêmes fichiers. Les cas `speccheck-*` viennent de
  `novifinancial/ed25519-speccheck` (`cases.json`, SHA-256 `08e47a36…3540450`).
- **Décodeurs nommés** : `public_key`, `signature`, `signature+key`, `peer_id`, `trust_op`,
  `trust_op+apply`, `trust_sync`, `attestation`, `attestation+verify`, `policy_op`, `policy_fold` (§4.4), `bulk`,
  `bulk+expect`, `ticket_text`, `lobby_request`, `lobby_reply`, `sync2_stream` (dont
  `compat.json`), `trust_fold` (`fold.json`), `author_batch+verify`, `evidence+verify`,
  `listing_op+verify`, `final_ack+verify`, `listing_admit` (`objects.json`), `guard_schema`,
  `repo_message`, `bridge_envelope` (interne), `linkprobe_message`, `linkprobe_prober`,
  `linkprobe_responder`, `linkprobe_host`, `linkprobe_pto`, `linkprobe_level` (`linkprobe.json`, portée `transport`),
  `file_genesis`, `index_genesis` (`filegenesis.json`, §4.10.1), `invite_v2_code`, `invite_v2_pake`, `invite_v2_transcript`,
  `invite_v2_version`, `invite_v2_key`, `invite_v2_sealed`, `invite_v2_end` (`invite.json`, §8.4.8,
  portée `transport`), `composite_signature`, `trust_op_v3+verify`, `trust_list` (`hybrid.json`, §4.11.8),
  `link_proof+verify` (`linkproof.json`, §8.8.8, portée `transport`), `ticket_v2`, `lobby_request_v2+bind`,
  `lobby_welcome_v2`, `lobby_welcome_timing`, `lobby_welcome_budget` (`lobby2.json`, §8.9.8, portée `transport`).
- **Matrice de compatibilité** (N14) : `compat.json` (session) et `repo.json#compat-*`
  (couche dépôt) disent ce qu'un décodeur 2.0 fait d'octets d'une mineure future ou d'une
  autre majeure (extension ignorée, « à comprendre » refusé, rétrogradation détectée, GREASE
  ignoré) ; à chaque nouvelle mineure, ses propres vecteurs y sont ajoutés avec le verdict
  qu'un décodeur 2.0 **doit** rendre, et un test croisé fait décoder les vecteurs de N+1 par
  le décodeur N (paquets `protocol/sync2` de deux versions du module).
- **Modèles.** [tla/RepoGen.tla](tla/RepoGen.tla) (`RepoGenSmall.cfg` exhaustif, `RepoGen.cfg`
  long), [tla/ConnCredit.tla](tla/ConnCredit.tla) et [tla/LinkProbe.tla](tla/LinkProbe.tla)
  (§8.5) ; `mise run tla` (TLC épinglé, SHA-256) ;
  c'est une porte de l'ADR 0034 avant la bascule. §7.3 dit exactement ce qu'ils couvrent.
- **Conformité.** Une implémentation est conforme si elle donne le verdict attendu sur tous les
  vecteurs de la version qu'elle annonce, reproduit chaque `expect`, et passe l'exécuteur
  `protocol/conformance` (Go, vecteurs embarqués, interface à implémenter par la cible) ou son
  équivalent `@inkwell/protocol/conformance` (TypeScript). inkwell s'y soumet lui-même : ses
  codecs **sont** ceux de ces paquets.
- Les clés de test sont celles de [RFC 8032 §7.1] (TEST 1 et TEST 2) : jamais de vraies clés.

## 22. Réutilisation des standards (exigence N15)

Règle : on réutilise tel quel tout standard ou bibliothèque compatible ; on adapte quand il
manque une pièce ; on n'écrit une couche à nous que si rien ne convient, avec la raison. À
égalité, le plus simple gagne.

| Mécanisme | Existant examiné | Choix | Justification |
|---|---|---|---|
| Transport, chiffrement, authentification | libp2p : QUIC v1 (TLS 1.3), TCP + TLS 1.3 + yamux | **tel quel** | déjà retenu (ADR 0002) |
| Typage des flux, négociation de majeure | multistream-select | **tel quel** | un identifiant par classe (§5.1) remplace l'octet de classe de la révision 2.0 ; propose plusieurs majeures (§1.4) |
| Contrôle de flux | crédit par flux de QUIC ([RFC 9000 §4.1]) et de yamux | **tel quel** | un flux par classe et par gros message (revue 02-fable) ; remplace OFFER/WANT/Bao et le cadrage par fragments |
| Changement de génération | réinitialisation de flux (QUIC RESET_STREAM [RFC 9000 §3.5], yamux RST) | **tel quel** | jette atomiquement le contenu ; remplace la trame REPO_RESET |
| Vivacité | ping libp2p, délai d'inactivité de QUIC, maintien de yamux | **tel quel** | remplace les délais d'écriture « 20 s + taille / 16 Kio/s » |
| Joignabilité, NAT | circuit relay v2, DCUtR, AutoNAT v2, mDNS | **tel quel** | — |
| Version du pair trop ancienne / récente | identify (liste des protocoles) | **tel quel** | message à la personne (§1.4.5) |
| Limites de connexions, de flux, mémoire par flux | gestionnaire de ressources de go-libp2p (portées system, peer, protocol, stream) | **tel quel** pour les nombres et les tampons de flux ; **à nous** pour les parts dynamiques (§10.6) | le gestionnaire plafonne mais ne garantit pas de part minimale reprise à la demande ; les attestations ne sont pas une ressource réseau |
| Cadences (générations, ATTEST_WANT, éphémères) | seaux à jetons (`golang.org/x/time/rate`) | **bibliothèque**, valeurs à nous | la valeur est sémantique (§16) |
| Équité entre pairs | Deficit Round Robin ([DRR]) | **algorithme tel quel** | — |
| Synchronisation des documents | automerge-repo 2.x (messages, poignée de main, synchronisation Automerge, éphémères) | **tel quel**, filtré | on ne spécifie que ce qu'il faut pour l'interopérabilité et l'admission (§9) ; la référence des messages est automerge-repo et le CDDL de son adaptateur WebSocket |
| Gros historiques | — (automerge-repo n'a pas de pagination) | **à nous** (extension de deux types, §9.6) | aucun standard ; à retirer si automerge-repo en offre une |
| Encodage, schéma | CBOR [RFC 8949] + CDDL [RFC 8610] (couche dépôt, imposé par automerge-repo) ; `cbor-x` | **tel quel** + profil de validité (§9.2.1) | le profil n'invente rien : il interdit ce que [RFC 8949 §5.3.1, §5.6] déclare invalide ou laisse au choix |
| Trames et préambules | protobuf (libp2p), CBOR | **à nous**, minimal | 3 à 5 champs fixes ; un décodeur binaire strict de 30 lignes, fuzzé, sans dépendance |
| Objets signés | COSE_Sign1 ([RFC 9052], EdDSA [RFC 9053] ; `veraison/go-cose` v1.3) | **garder le binaire fixe** (§4) | les objets existants sont figés (le `ProjectID` est l'empreinte de la genèse, les données stockées en dépendent) ; deux enveloppes coexisteraient, ce qui est moins simple ; chemin de migration prêt : un octet de version `0x84` (en-tête d'un tableau CBOR de 4) désignera sans ambiguïté un COSE_Sign1 non étiqueté |
| Signatures | Ed25519 [RFC 8032] ; séparation de domaine par préfixe (pratique de libp2p) | **tel quel** + règles de validité (§3.2–§3.3) | les vecteurs de [Chalkias 2020] fixent le verdict |
| Signatures post-quantiques (§3.5, §4.11) | composite ML-DSA + Ed25519 [RFC 10073] ; ML-DSA seul [FIPS 204] ; concaténation à nous ; FN-DSA (FIPS 206 pas final) ; identités post-quantiques de libp2p (specs #710, #711, ouvertes) | **tel quel** ([RFC 10073], `COMPSIG-MLDSA65-Ed25519-SHA512`, le domaine comme `ctx`), avec un écart : la clé Ed25519 d'identité est réutilisée | hybride exigé par l'utilisatrice (ANSSI, BSI) ; un standard avec vecteurs, `crypto/mldsa` de Go 1.27 ; [ADR 0048] |
| Liste des membres, rôles | MLS [RFC 9420] ; Keyhive (Ink & Switch, alpha) ; p2panda-auth 0.7 | **garder la liste signée** ; reprendre des idées | MLS exige un ordre total des commits (service de distribution), incompatible avec l'édition hors ligne sans serveur, et traite des clés de groupe, pas des droits ; Keyhive (niveaux read/edit/relay/admin, graphe de délégations, E2EE) est la cible la plus proche mais en alpha et sans implémentation Go ; p2panda-auth (CRDT d'ops, « strong removal ») ressemble à notre pli mais son API n'est pas stable et il est en Rust. À réexaminer quand Keyhive sera stable (le niveau « relay » est une idée à reprendre) |
| Anti-entropie des ensembles signés | réconciliation par intervalles (RBSR, negentropy NIP-77), échange de frontières (Hypercore, SSB) | **frontières** (existant, §6.1) | ensembles ≤ 8192, graphes : la frontière est plus simple ; RBSR si les ensembles plats grandissent |
| Blobs et modifications indivisibles | BLAKE3 + Bao (`lukechampine.com/blake3` v1.4.1), groupes de 16 Kio comme `bao-tree` d'iroh ; bitswap (IPFS) | **tel quel** (format) ; requêtes à nous (`bulk/2.0.0`, existant, étendu aux modifications indivisibles par leur racine, accord D1) | bitswap : blocs et CID SHA-256, plus lourd ; iroh-blobs : hors libp2p |
| Invitation | magic-wormhole (ADR 0032) ; HPKE [RFC 9180] avec X-Wing ([draft-ietf-hpke-pq-05]) | **serveur, SPAKE2 et phases tels quels ; scellé X-Wing à l'intérieur** (§8.4, PQ1e) | wormhole-william n'envoie qu'un message utile (texte ou fichier, puis accusé) : la clé de celui qui rejoint ne peut pas aller vers l'hôte ; PAKE post-quantique : brouillons seulement (draft-vos-cfrg-pqpake), sans implémentation |
| Ticket | tickets iroh | **à nous** (existant) | pas de standard pour libp2p ; format figé (§8.3) |
| Versionnement, extensibilité | [RFC 6709], [RFC 9413], [RFC 8701], [RFC 9368] | **méthodes reprises** | §1.4 |
| Modèle formel | TLA+ / TLC | **tel quel** | §7.3 |
| Crédits du pont Go ↔ webview | — (les Streams Wails n'ont pas de contrôle de flux) | **adapté** de [RFC 9000 §4.1] | interne |

Ce qui a été **remplacé par un standard** dans cette révision : OFFER/WANT/Bao pour les
messages et le cadrage par fragments (→ un flux libp2p par classe et par gros message), la
trame REPO_RESET et son renvoi (→ réinitialisation de flux), l'octet de classe (→
multistream-select), les délais d'écriture au débit (→ ping et délais d'inactivité du
transport), les compteurs de flux par pair (→ gestionnaire de ressources), le profil
déterministe envisagé (→ validité de [RFC 8949 §5.3.1]).

## 23. Références

- [RFC 2119], [RFC 8174] : mots-clés BCP 14.
- [RFC 3552], [RFC 6973] : sécurité, confidentialité. [RFC 4648] : base32.
- [RFC 7301] : ALPN. [RFC 9113] : HTTP/2 (§5.2.1 contrôle de flux des seules trames DATA,
  §6.5 SETTINGS).
- [RFC 8032] : EdDSA (§5.1.3 décodage d'un point, §5.1.7 vérification, §7.1 vecteurs).
- [RFC 10073] : ML-DSA composite (§2.2 `M'`, §3.2-§3.3 signature et vérification, §4 sérialisation, §9 sécurité,
  annexe E vecteurs). [FIPS 204] : ML-DSA. [RFC 7696] : agilité des algorithmes (§2.4 sélection protégée).
- [RFC 8610] : CDDL. [RFC 8949] : CBOR (§4.2.1 encodage déterministe, §5.3.1 validité de base, §5.6
  clés en double).
- [RFC 8701] : GREASE. [RFC 9000] : QUIC (§3.5 réinitialisation de flux, §4.1 crédit par flux,
  §15 versions). [RFC 9368] : négociation de version compatible de QUIC. [RFC 6709] :
  considérations de conception des extensions.
  [RFC 9413] : protocoles robustes.
- [Chalkias 2020] : K. Chalkias, F. Garillot, V. Nikolaenko, *Taming the many EdDSAs*, SSR
  2020 ; vecteurs <https://github.com/novifinancial/ed25519-speccheck>.
- [DRR] : M. Shreedhar, G. Varghese, IEEE/ACM ToN 4(3), 1996.
- [Bao] : J. O'Connor, spécification Bao ; `lukechampine.com/blake3/bao` v1.4.1 ; `bao-tree`.
- [RFC 9052], [RFC 9053] : COSE. [RFC 9420] : MLS.
- Keyhive : <https://www.inkandswitch.com/keyhive/notebook/>, <https://automerge.org/docs/keyhive/ark-api-guide/> ; p2panda-auth : <https://docs.rs/p2panda-auth> ; gestionnaire de ressources : <https://github.com/libp2p/go-libp2p/blob/master/p2p/host/resource-manager/README.md> ; go-cose : <https://github.com/veraison/go-cose> ; CDDL des messages automerge-repo : <https://www.npmjs.com/package/@automerge/automerge-repo-network-websocket>.
- [TLA+] : L. Lamport, *Specifying Systems* ; TLC (tla2tools 1.8.0).
- [Automerge format] ; messages automerge-repo ; libp2p specs ; [Wormhole].
- [ADR 0005], [ADR 0017], [ADR 0018], [ADR 0020], [ADR 0021], [ADR 0023], [ADR 0028],
  [ADR 0030], [ADR 0031], [ADR 0032], [ADR 0034], [ADR 0048].

[RFC 2119]: https://www.rfc-editor.org/rfc/rfc2119
[RFC 2697]: https://www.rfc-editor.org/rfc/rfc2697
[RFC 8174]: https://www.rfc-editor.org/rfc/rfc8174
[RFC 3552]: https://www.rfc-editor.org/rfc/rfc3552
[RFC 6973]: https://www.rfc-editor.org/rfc/rfc6973
[RFC 6763]: https://www.rfc-editor.org/rfc/rfc6763
[RFC 8882]: https://www.rfc-editor.org/rfc/rfc8882.html
[RFC 4648]: https://www.rfc-editor.org/rfc/rfc4648
[RFC 5234]: https://www.rfc-editor.org/rfc/rfc5234
[RFC 7301]: https://www.rfc-editor.org/rfc/rfc7301
[RFC 9113]: https://www.rfc-editor.org/rfc/rfc9113
[RFC 9113 §5.2.1]: https://www.rfc-editor.org/rfc/rfc9113#section-5.2.1
[RFC 9113 §6.5]: https://www.rfc-editor.org/rfc/rfc9113#section-6.5
[RFC 8032]: https://www.rfc-editor.org/rfc/rfc8032
[RFC 8032 §5.1.3]: https://www.rfc-editor.org/rfc/rfc8032#section-5.1.3
[RFC 8032 §5.1.7]: https://www.rfc-editor.org/rfc/rfc8032#section-5.1.7
[RFC 8032 §7.1]: https://www.rfc-editor.org/rfc/rfc8032#section-7.1
[RFC 8610]: https://www.rfc-editor.org/rfc/rfc8610
[RFC 8949]: https://www.rfc-editor.org/rfc/rfc8949
[RFC 8949 §4.2.1]: https://www.rfc-editor.org/rfc/rfc8949#section-4.2.1
[RFC 8949 §5.3.1]: https://www.rfc-editor.org/rfc/rfc8949#section-5.3.1
[RFC 8701]: https://www.rfc-editor.org/rfc/rfc8701
[RFC 8264]: https://www.rfc-editor.org/rfc/rfc8264
[RFC 9000]: https://www.rfc-editor.org/rfc/rfc9000
[RFC 9000 §3.5]: https://www.rfc-editor.org/rfc/rfc9000#section-3.5
[RFC 9000 §4.1]: https://www.rfc-editor.org/rfc/rfc9000#section-4.1
[RFC 9413]: https://www.rfc-editor.org/rfc/rfc9413
[RFC 9368]: https://www.rfc-editor.org/rfc/rfc9368
[RFC 10024]: https://www.rfc-editor.org/rfc/rfc10024.html
[RFC 10073]: https://www.rfc-editor.org/rfc/rfc10073.html
[RFC 9106]: https://www.rfc-editor.org/rfc/rfc9106.html
[RFC 6189]: https://www.rfc-editor.org/rfc/rfc6189.html
[Tan 2017]: https://users.ece.cmu.edu/~lbauer/papers/2017/chi2017-fingerprints-author.pdf
[Kainda 2009]: https://cups.cs.cmu.edu/soups/2009/proceedings/a11-kainda.pdf
[RFC 8446 §4.1.2]: https://www.rfc-editor.org/rfc/rfc8446#section-4.1.2
[libp2p TLS]: https://github.com/libp2p/specs/blob/master/tls/tls.md
[RFC 8446 §7.5]: https://www.rfc-editor.org/rfc/rfc8446#section-7.5
[RFC 9266]: https://www.rfc-editor.org/rfc/rfc9266
[RFC 10073 §3.1, §9.3]: https://www.rfc-editor.org/rfc/rfc10073.html#section-9.3
[RFC 10073 §3.2]: https://www.rfc-editor.org/rfc/rfc10073.html#section-3.2
[RFC 10073 §4.1]: https://www.rfc-editor.org/rfc/rfc10073.html#section-4.1
[RFC 10073 §9.4]: https://www.rfc-editor.org/rfc/rfc10073.html#section-9.4
[RFC 7696]: https://www.rfc-editor.org/rfc/rfc7696.html
[FIPS 204]: https://nvlpubs.nist.gov/nistpubs/FIPS/NIST.FIPS.204.pdf
[RFC 9052]: https://www.rfc-editor.org/rfc/rfc9052
[RFC 9053]: https://www.rfc-editor.org/rfc/rfc9053
[RFC 9420]: https://www.rfc-editor.org/rfc/rfc9420
[RFC 6709]: https://www.rfc-editor.org/rfc/rfc6709
[RFC 9000 §15]: https://www.rfc-editor.org/rfc/rfc9000#section-15
[RFC 9000 §9]: https://www.rfc-editor.org/rfc/rfc9000#section-9
[RFC 9000 §18.2]: https://www.rfc-editor.org/rfc/rfc9000#section-18.2
[RFC 9218]: https://www.rfc-editor.org/rfc/rfc9218
[RFC 9369]: https://www.rfc-editor.org/rfc/rfc9369
[RFC 9000 §12.3]: https://www.rfc-editor.org/rfc/rfc9000#section-12.3
[RFC 9000 §19.3]: https://www.rfc-editor.org/rfc/rfc9000#section-19.3
[RFC 9000 §19.4]: https://www.rfc-editor.org/rfc/rfc9000#section-19.4
[RFC 9000 §19.5]: https://www.rfc-editor.org/rfc/rfc9000#section-19.5
[RFC 9001 §4.1.2]: https://www.rfc-editor.org/rfc/rfc9001#section-4.1.2
[RFC 9001 §5]: https://www.rfc-editor.org/rfc/rfc9001#section-5
[RFC 9002 §5]: https://www.rfc-editor.org/rfc/rfc9002#section-5
[RFC 9002 §5.3]: https://www.rfc-editor.org/rfc/rfc9002#section-5.3
[RFC 9002 §6.1]: https://www.rfc-editor.org/rfc/rfc9002#section-6.1
[RFC 9002 §6.2.1]: https://www.rfc-editor.org/rfc/rfc9002#section-6.2.1
[Chalkias 2020]: https://eprint.iacr.org/2020/1244
[DRR]: https://doi.org/10.1109/90.502236
[Bao]: https://github.com/oconnor663/bao/blob/master/docs/spec.md
[TLA+]: https://lamport.azurewebsites.net/tla/book.html
[Automerge format]: https://automerge.org/automerge-binary-format-spec/
[Wormhole]: https://magic-wormhole.readthedocs.io/
[RFC 5869]: https://www.rfc-editor.org/rfc/rfc5869.html
[RFC 6455]: https://www.rfc-editor.org/rfc/rfc6455.html
[CWE-117]: https://cwe.mitre.org/data/definitions/117.html
[RFC 9180]: https://www.rfc-editor.org/rfc/rfc9180.html
[RFC 8259]: https://www.rfc-editor.org/rfc/rfc8259.html
[draft-ietf-hpke-pq-05]: https://datatracker.ietf.org/doc/draft-ietf-hpke-pq/05/
[X-Wing]: https://datatracker.ietf.org/doc/draft-connolly-cfrg-xwing-kem/11/
[ADR 0005]: ../adr/0005-trust-model-v1.md
[ADR 0017]: ../adr/0017-member-list-seniority.md
[ADR 0018]: ../adr/0018-signed-heads-write-control.md
[ADR 0020]: ../adr/0020-storage-in-go-store-stream.md
[ADR 0021]: ../adr/0021-suspension.md
[ADR 0023]: ../adr/0023-projet-multi-fichiers-blobs.md
[ADR 0028]: ../adr/0028-performance-huge-files-and-wan.md
[ADR 0030]: ../adr/0030-decisions-signees-garde-structurelle.md
[ADR 0031]: ../adr/0031-frontiere-admission-chaines-documents.md
[ADR 0032]: ../adr/0032-canal-invitation-wormhole.md
[ADR 0048]: ../adr/0048-hybrid-signatures-and-key-binding.md
[ADR 0049]: ../adr/0049-link-proof.md
[ADR 0034]: ../adr/0034-protocole-unifie.md
[ADR 0036]: ../adr/0036-link-probe.md
[ADR 0045]: ../adr/0045-direct-upgrade-retry.md
[ADR 0046]: ../adr/0046-idempotent-lobby-admission.md
[ADR 0047]: ../adr/0047-file-genesis-and-interim-file-admission.md
[ADR 0050]: ../adr/0050-discovered-files-shared-by-default.md
[ADR 0051]: ../adr/0051-document-url-parser-differential.md
[ADR 0052]: ../adr/0052-repo-message-parser-differential.md

## Annexe A — Pont interne Go ↔ webview (hors contrat public)

Ces Streams Wails relient le Go et la webview **d'un même exécutable** : aucun port local
([ADR 0009]), aucun pair distant. Les deux côtés sont construits ensemble ; un octet de version
différent ferme le Stream. Ces règles sont normatives pour inkwell seulement.

[ADR 0009]: ../adr/0009-bridge-wails-streams-gtk4.md

### A.1 Stream `net`

```
enveloppe { version u8 = 1 ; kind u8 ; peer str8 (PeerID, 1–64) ; payload [reste] }   ≤ 64 Mio
```

| kind | Nom | Sens | payload |
|---|---|---|---|
| 1 | PeerUp | Go → webview | `session u32 ; generation u32` : début d'une époque §7.3 |
| 2 | PeerDown | Go → webview | `session u32 ; generation u32` : fin de cette époque (un PeerDown, un Credit ou un Message d'une autre époque que la courante est ignoré) |
| 3 | Message | les deux | `session u32 ; generation u32 ; message` (REPO ou objet LARGE) |
| 4 | Attest | webview → Go | `Heads` : `doc str16 (1–256) ; têtes [32] × ≤ 64` |
| 5 | Attested | Go → webview | `Heads` d'un signataire `peer` valable |
| 6 | Revoked | Go → webview | vide : les attestations de `peer` sont caduques |
| 7 | Sealed | Go → webview | vide : liste pleine |
| 8 | Roles | Go → webview | `n u16 ≤ 1024 ; n × (peer str8 ; role u8 1–3 ; flags u8 bit 0 suspendu)` |
| 9 | Suspended | Go → webview | `u8` : 1 suspendu, 0 repris ; `peer` = admin auteur |
| 10 | Decide | webview → Go | intention d'admin |
| 11 | Policy | Go → webview | état plié des décisions |
| 12 | Credit | les deux | `session u32 ; generation u32 ; lane u8 (0 en ligne, 1 LARGE) ; consumed u64 ; window u32` |
| 13 | Presence | les deux ; v1 : webview → Go, implémenté (E2E3e, OB-2) | message `ephemeral` (sans crédit) ; charge opaque inchangée, classe avec perte (§16.3) |
| 14 | Reset | webview → Go | `session u32 ; generation u32` : la webview demande la règle I |
| 15 | Sign | webview → Go | lot de (`seq`, `hash`) à signer pour un `epoch` (§4.7) |
| 16 | Authored | Go → webview | tuples d'auteur vérifiés (§4.7) |
| 17 | Listed | Go → webview | ensemble admis (§4.10), avec projet et époque |
| 18 | WantAttest | webview → Go | `doc str16 (1–64)` (`attestwant.json#aw-bridge-want*`) : demander ATTEST_WANT au pair `peer`, celui qui a livré le message en attente (§6.2) ; `peer` est le pair interrogé (1–64 octets), le payload ne contient rien d'autre ; un `doc` vide ou de plus de 64 octets, un payload vide ou tronqué, un octet en trop ou un `peer` vide est refusé, l'enveloppe ignorée |
| 19 | Advice | webview → Go | `session u32 ; generation u32 ; size u32 ; doc str16 (1–64)` (`bridge-internal.json#bridge-advice`) : annoncer un avis (§7.2) sans en envoyer les octets |
| 20 | Links | Go → webview | `n u16 ≤ 1024 ; n × Link` (`bridge-internal.json#bridge-links`) : état des liens vers chaque pair, `peer` = pair local (W33, contrat v1) |

- **Links** : `Link = peer str8 (1–64) ; path u8 (0 inconnu, 1 lan, 2 direct, 3 relayed) ;
  quality u8 (0 inconnue — rien de mesuré —, 1 good, 2 fair, 3 poor) ; pathAgeMs u32 ; upgrades u16 ; fallbacks u16 ;
  rttMs u32 ; rttVarMs u32 ; rttAgeMs u32 (rttMs = 0 : pas de mesure) ; lossPermille u16
  (0xFFFF : inconnu) ; lossScope u8 (0 aucun, 1 path, 2 firstHop) ;
  upMs u32 (0 : déconnecté) ; downs10m u16 ; downsTotal u32 ; lastDownMs u32 ; resyncs10m u16 ;
  resyncs u32 ; pendingMsgs u32 ; pendingBytes u32 ; oldestPendingMs u32 ; sendFailures u32 ;
  resets u32 ; keyRefused u32 ; rejudgeClosed u32 ; scopedConns u32 ; scopedUnbound u32 ;
  connectedBeforePin u8 (0 ou 1) ; dialsAfterPin u32`, grand-boutiste. Les six derniers chiffres sont ceux de
  la règle de portée du lien (§8.8.10) : flux de portée refusés pour leur clé, connexions fermées par un changement
  de l'attente (comptées à part), connexions vivantes qui ont porté un flux de portée et, parmi elles, celles dont la
  clé prouvée n'est pas celle que l'attente exige à présent (zéro par la règle), une connexion était-elle ouverte à
  la pose de l'épingle, connexions composées vers le pair pendant que l'épingle tenait. Les instants sont envoyés en **âges** (ms écoulées) : aucune
  horloge partagée. Toute valeur hors bornes est **saturée** au maximum de son type, jamais
  tronquée ; `lossPermille` sature à 0xFFFE (0xFFFF veut dire inconnu) ; un RTT mesuré sous
  1 ms s'écrit 1 (0 veut dire « pas de mesure »). Pairs triés par `peer`, sans doublon ; un
  `path`, `quality`, `lossScope` ou `connectedBeforePin` hors domaine, un doublon, un ordre non trié ou un `n` > 1024
  est refusé (`#bridge-links-bad-*`, un vecteur par défaut). **Aucune adresse réseau** (IP,
  multiadresse) n'y figure, seulement le type de chemin (§18).
- **Sens de `quality`, `lossPermille` et `lossScope`** (depuis la révision 11, [ADR 0036]) :
  `quality` est le **niveau** du lien (§8.5.5, étape 6 : 1 bon, 2 moyen, 3 mauvais, 0 inconnu),
  le seul que l'interface montre à la personne ; `lossPermille` est le chiffre de perte de la sonde
  (§8.5.5, étape 5), jamais une déclaration de perte de l'émetteur, gardé comme **diagnostic**
  (journal, panneau de diagnostic, aide au dépannage) avec sa borne d'erreur (§8.5.5,
  « Exactitude ») : l'interface **NE DOIT PAS** le montrer comme une qualité, et rien d'autre ne
  doit en dépendre. Chemin `lan` ou `direct` : le sondeur sur la connexion QUIC directe qui porte
  la session du pair (§5.1 ; avant 2.0, celle qui porte `/inkwell/sync/2.0.0`, retiré en 2.0,
  §20.6), `lossScope = 1`, et `quality` est le niveau de cette connexion ; quand la session passe à
  une autre connexion, chiffre et niveau repartent de celle-ci (inconnus d'abord). Chemin
  `relayed` : `lossPermille` est le chiffre du sondeur sur la connexion QUIC vers le relais, si le
  relais répond à la sonde (`lossScope = 2`, premier saut seulement), mais **`quality = 0`** : la
  sonde ne mesure pas le chemin de bout en bout, et montrer le premier saut comme la qualité du
  lien tromperait la personne (une étiquette « premier saut » serait du jargon). Sinon, ou tant
  que le chiffre est inconnu : `quality = 0`, `lossPermille = 0xFFFF` et `lossScope = 0`. Le
  chiffre ne dépasse jamais 1000.
  Le signal « lien lent » (un message attend d'être envoyé depuis longtemps, `oldestPendingMs`) est
  distinct : l'indicateur de synchronisation le montre, et il n'entre jamais dans `quality`.
- **Sens de `rttMs` et `rttVarMs`** (depuis la révision 11) : une seule mesure d'aller-retour par
  lien. Chemin `lan` ou `direct` avec le chiffre de la sonde connu (`lossScope = 1`), `rttMs` est la
  **médiane basse** des `rtt` des échantillons de la même fenêtre (§8.5.5, étape 6 : celle qui
  fait avancer le niveau) et `rttVarMs` la médiane basse des écarts absolus `|rtt − rttMs|` de ces
  échantillons ; `rttAgeMs` est l'âge du plus récent échantillon. Sinon (le chemin relayé compris : la
  sonde n'y mesure que le premier saut), `rttMs` et `rttVarMs` sont l'estimation de la pile QUIC (`smoothed_rtt`, `rttvar` de [RFC 9002 §5.3]) ou, à défaut,
  le dernier ping. *Informatif :* `smoothed_rtt` ne prend un échantillon que lorsque le plus grand
  paquet acquitté avance ([RFC 9002 §5.1]) ; quand le trafic est dense et que les paquets se
  doublent (Wi-Fi), il retient surtout ceux qui ont doublé et sous-estime l'aller-retour (−15 %
  mesuré en netsim, 60 ms ± 10 ms et 120 paquets/s) ; chaque sonde, elle, est mesurée, sauf les
  tardives (étape 3.6).
- **Coalescence de Links** : dernière valeur seulement ; au plus une par seconde, et seulement
  si le contenu a changé — les âges (`pathAgeMs`, `rttAgeMs`, `upMs`, `oldestPendingMs`) ne
  comptent que par leur passage de zéro à non nul ou l'inverse, la webview les fait vieillir
  elle-même depuis la réception ; un webview qui se (re)connecte reçoit l'état courant aussitôt. Une
  notification Links n'ouvre ni ne ferme d'époque : elle n'est pas soumise à la règle T.

- **Crédits** : pour chaque (pair, génération, voie), l'émetteur compte les octets de
  `message` envoyés (`sent`) ; le receveur annonce `consumed` et `window`. Voie 0 :
  `sent + taille ≤ consumed + window`. Voie 1 : un objet à la fois (`sent = consumed` avant
  le suivant), quelle que soit sa taille. Un Credit d'une autre génération ou dont `consumed`
  recule est ignoré ; une voie inconnue est refusée (`bridge-internal.json#bridge-credit-bad-lane`).
  « Consommé » : côté Go → webview, remis au `Repo` après la garde ; côté webview → Go, écrit
  sur le flux du pair.
- **Époque** : un Message dont `(session, generation)` n'est pas celui du dernier PeerUp est
  jeté des deux côtés (règle T, `#bridge-message-gen`).
- **Ordre** : avant de livrer un Message, le routeur envoie les notifications d'état en
  attente (Roles, Attested, Revoked, Suspended, Listed, Authored), coalescées.
- **Validation tardive** : `Decide` et `Policy` sont validés par leur gestionnaire, après
  l'aiguillage par `kind` et le contrôle de taille.

### A.2 Stream `store` ([ADR 0020])

v1 : requêtes `id u32 ; op u8 ; nkey u8 ; clé ; data`, réponses `id u32 ; status u8 ;
payload` ; v2 ajoute voies, générations, Cancel/Released, pages ≤ 1 Mio. La version **DOIT**
se choisir une fois, par une première trame à l'ouverture, et non par un préfixe magique.

### A.3 Streams `preview` et `present`

`preview` : requêtes JSON ≤ 1 Kio, réponses ≤ 48 Mio. `present` : trames JSON ≤ 8 Mio dont
`type` est un mot de 1 à 16 lettres minuscules, relayées entre les fenêtres d'une même machine
(≤ 6), 256 trames / 32 Mio en attente par fenêtre, la suivante jetée au-delà.
