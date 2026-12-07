# Glossaire

Règle du document : **« pair » dans le code, « personne » dans l'interface**. Aucun mot
technique dans l'interface par défaut ; les termes techniques vivent derrière
l'interrupteur « Détails techniques ».

| Interface (fr) | Interface (en) | Code / docs | Ne jamais dire dans l'UI |
|---|---|---|---|
| personne | person | `Peer` (une machine), `Person` (groupe de machines) | pair, nœud, peer ID |
| projet | project | `Project` (un dossier) | dossier, dépôt, repo |
| modification | change | `Change` (lot d'updates Automerge signé) | commit, opération, CRDT |
| version (nommée ou non) | version (named or not) | manifeste de têtes Automerge ; `Milestone` (projection go-git) | commit, tag, jalon, snapshot |
| divergence | divergence | `Divergence` (modifications concurrentes sur une même zone) | conflit, merge |
| variante | variant | variante Automerge (`history/graph.ts`) | branche, fork, brouillon |
| version du projet / ma version | the project's version / my version | les deux versions d'un fichier : celle que le projet détient et celle de la personne (modifiée hors d'Inkwell, son propre fichier, sa copie de lectrice) ; verbes **Garder ma version** / **Garder la version du projet**, et **Partager ma version** une fois promue (ED1, K6) | intégrer, prendre la leur, garder le mien, restaurer, écraser |
| proposer d'intégrer, intégrer | propose to integrate, integrate | fusion Automerge d'une variante | fusionner, merge, pull request |
| protéger (le projet) | protect | chiffrement par objet (§6.10) | chiffrer, clé, DEK |
| phrase de secours, kit de secours | recovery phrase, recovery kit | secret de secours, fichier de reprise (ST-8) | seed, mnémonique, BIP-39 |
| sauvegarde, copie lisible, archive | backup, readable copy, archive | dorsal, export, projection | dump |
| ressources | resources | gestionnaire de tâches (§11.1) | processus, PID, CPU |
| non synchronisé | not synced | règle d'exclusion (`.inkwellignore`) | ignoré, gitignore, exclu |
| synchronisé | in sync | `Heads` identiques | heads, vecteur d'état |
| hors ligne | offline | — | partition |
| les quatre mots | the four words | empreinte v2 : 4 mots anglais (BIP-39) dérivés de l'identité Ed25519 et de la clé ML-DSA-65 (protocole §8.9.6), en anglais quelle que soit la langue de l'interface (W103) | empreinte, clé publique, hash |
| relais | relay | relais libp2p circuit v2 | hole punching, NAT |
| écriture / lecture / admin | write / read / admin | `RoleWriter`, `RoleReader`, `RoleAdmin` | ACL, capacité |
| admission d'une connexion | connection admission | `protocol/admit` + `p2p/admission.go` : qui peut ouvrir un lien avec ce pair | accès, autorisation réseau |
| admission d'un message | message admission | `net/admission.ts` : quel message d'un pair est reçu, retenu ou refusé | filtre, pare-feu |
| admission d'un fichier | file admission | ADR 0047 (`net/fileAdmission`) : quel fichier venu d'un pair entre dans le projet | import, validation |
| admission par appartenance au projet | membership admission | `app.Membership` (`Allows`) : la liste signée des membres décide qui peut se connecter | liste blanche, ACL |

Noms d'interface figés : panneaux **Fichiers**, **Sommaire** ; tiroir **Rechercher**,
**Relire** (Problèmes, Commentaires, Activité, Versions), **IA** ; dialogue **Personnes** ; vue
**Ressources** ; boutons **Garder** / **Annuler**, **Enregistrer une version**,
**Afficher les modifications**, **Me rendre invisible**, **Réessayer**,
**Fermer quand même** ; état de progression **Enregistrement…**.
