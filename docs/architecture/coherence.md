# Passe de cohérence globale (N36)

| | |
|---|---|
| Date | 2026-11-01 (révision 8.3 de l’architecture, `spec.md` 1.0.0-brouillon.12, acceptée en révision 8.1) |
| But | relire ensemble tout ce qui a été demandé à la volée (N17–N41, U*, L*), résoudre les contradictions, combler ou différer explicitement les manques, fusionner les doublons, et ramener le tout à la finalité : **des personnes qui aiment écrire, ensemble, sans serveur** |
| Entrées | [audit de cohérence de Codex](reviews/coherence-codex.md) ; revues du tour 2 ([Fable](reviews/03-fable-r2.md) §4, [Codex](reviews/04-codex-r2.md) §4) ; études [encryption](research/encryption.md), [sync-ignore](research/sync-ignore.md), [ai §12](research/ai.md), [editor-features](research/editor-features.md), [plugins](research/plugins.md) ; [design rév. 4](../design/spec.md) ; [exigences](../exigences.md) |
| Règle de tri | à valeur égale, ce qui sert d'abord le parcours **écrire → partager → retrouver → corriger → exporter** passe devant ; une plate-forme (extensions, IA, coffre) se construit sur ce parcours, jamais à sa place |

Une remarque d'audit est **écartée** : Codex propose l'échange DOCX et ODT (gap 5 et phasage v1).
L'utilisatrice l'a **refusé** (N40) : aucune intégration native des formats bureautiques ; un
greffon (`importers`, `exporters`) peut l'offrir. Le reste de cet écart est noté en C21.

## 1. Contradictions et leur résolution

| # | Contradiction | Résolution | Où |
|---|---|---|---|
| C01 | Projet chiffré (N37) contre projet en clair (NG3, §6.2) | NG3 retiré ; coffre par objet, sans montage ; G13 | spec §1.3, §6.10 ; `AD-91` |
| C02 | Chiffrement contre BLAKE3/Bao et révocation | identifiants du protocole **dans** les objets chiffrés, noms physiques opaques ; DEK par appareil, aucune clé de groupe ; un membre retiré garde ce qu'il a reçu | §6.10 EN-1, EN-2, EN-7 |
| C03 | Coffre contre fichiers réels (Typst, LSP, Git, recherche, export) | dossier de travail **en mémoire** (tmpfs sans swap en clair, Linux seulement) ou sur un disque **chiffré par le système, vérifié** ; sinon compilation refusée pour un projet protégé ; borne de 512 Mio et matérialisation par dépendances ; Git dans le coffre (billy) ; index dans le dossier de travail ; projection lisible durable = choix explicite | §6.10 EN-3–EN-5 |
| C04 | « Annuaire » contre aucun serveur | l'annuaire **est** la liste signée des membres ; annuaire d'entreprise = suggestion, jamais autorité ; clé X25519 dans les ops de membres reportée (PD-3) | §6.10 EN-8, §15.19 |
| C05 | Linux seulement (AD-18) contre N35 | port `internal/sandbox` à trois implémentations ; capacité **refusée** sur une cible non prouvée (INV-13) ; Linux seul = alpha annoncée | §9.11 ; `AD-18`, `AD-94` |
| C06 | « Jamais installé depuis un pair » contre N23 | réception d'un paquet ≠ activation ≠ installation globale ; jamais d'installation globale ; greffon de projet borné ; « aucun code reçu » banni des promesses | §15.10 |
| C07 | N23 et politique IA contre registre de décisions fermé | PD-1 réécrit (encodage, schémas, émission, règle de pli, transition `format`) ; bloqué d'ici l'acceptation | §15.19 |
| C08 | « Remplacer le stockage » (N22) contre copie locale obligatoire | trois intentions : stockage de travail, sauvegarde, miroir ; N22 servie en v1 par la sauvegarde, **non déclarée satisfaite** ; vrai fournisseur reporté | §6.7 |
| C09 | 24 mots contre clé + projet + compteur | phrase = secret seul ; **kit de secours** versionné à part | §6.7 ST-8 |
| C10 | « Pas de téléchargement » de portée variable | table des flux unique (§3.1) : moteurs embarqués ; paquets Typst fournis ; greffons importés sur geste ; modèles d'IA installés hors application ; inférence = requête vers un hôte autorisé, sur geste ; W4 (outillage du dépôt) ne vaut pas pour le produit | spec §3.1, NG6 |
| C11 | ACP « soumis aux capacités » contre processus à pleins droits | aucune garantie prêtée à l'agent ; option indisponible sans bac à sable prouvé | §15.18 ACP-1 |
| C12 | IA et RAG : portée de lecture | portée de session choisie avant récupération, appliquée à chaque requête ; provenance par extrait ; contamination monotone ; `ai: never` et fichiers non synchronisés exclus | §15.18 RG-1–RG-5 |
| C13 | Problèmes : popover, onglet, compteur d'en-tête ou de barre d'état | un service ; **un** compteur, dans la barre d'état ; clic = suivant ; liste dans « Relire » | §15.17 ER-1 |
| C14 | Raccourcis répartis (registre du design, `toolbar/spec.ts`, `editor/format/keymap.ts`), collision de l'export avec le bloc de code, recommandation périmée Ctrl+. dans l'inventaire du design | un registre exécutable unique ; Ctrl+K = lien (code, `keymap.ts:16`), Ctrl+Maj+P = palette (**déjà** dans `ux-principles.md:14`, rien à y corriger), Alt+Entrée = corrections ; export : raccourci libre après audit du registre ; inventaire du design à mettre à jour | §15.13 ; design rév. 5 |
| C15 | « Aucun modèle fourni » contre styles « Rapport », Markdown + CSS, deux emplacements | aucun gabarit livré ; un emplacement (`Documents/Inkwell/Modèles/`) ; CSS pour l'export HTML seulement, décision de l'utilisatrice (`AD-78`) ; le projet d'exemple n'est pas un modèle | §6.8 |
| C16 | Ignorer contre « tout recevoir » (N5) | ignorer = ne pas importer un fichier local, ne pas télécharger un blob ; jamais `.typstdeps/`, polices, charte, ressources référencées ; jamais un retrait chez les autres | §6.9 |
| C17 | Versions : Git vérité ou projection ? | vérité = manifestes de têtes Automerge ; Git = projection go-git reconstructible ; restaurer = nouvelle modification | §6.11 |
| C18 | Plusieurs projets (conception p. 13) contre un projet à la fois | un `Runtime` par projet dès maintenant ; v1 : un projet ouvert, fenêtres auxiliaires (présentation, extensions) distinctes ; fermer un projet arrête sa synchronisation, et c'est dit | `AD-01` (utilisatrice) |
| C19 | « Rien n'est perdu » contre 200 ms au pire | états distincts : en mémoire, durable, projeté, envoyé, reçu ; le message dit l'état connu ; la qualité accompagne chaque tranche (pas en dernier) | design §5.16 ; §10 |
| C20 | Onglets exigés (N19) contre AD-47 | **onglets retenus** (N19) : ouverts ≠ chargés ≠ actif ; G-0 d'abord, barre d'onglets ensuite | §6.6 ; `AD-47` |
| C21 | Pandoc (AD-33), DOCX dans la carte et le phasage de Codex, contre N40 | aucune intégration bureautique native, aucun pandoc livré ; greffons possibles | §1.3 NG1 ; `AD-33` |
| C22 | Écrivain Git maison (AD-13) contre N39 (go-git) | go-git (Go pur) retenu, mesuré ; jamais de binaire `git` | §6.11 HI-5 ; INV-12 |
| C23 | Tâches en WebAssembly contre parité des plates-formes | Tâches redevient TypeScript ; Graphviz porte le chemin WebAssembly | §9.10 |
| C24 | Deux comportements de proposition (greffon : appliquer puis annuler ; IA : relire puis accepter) | une seule règle : relire par morceau ; « appliquer sans relire » réglable par greffon, jamais pour un greffon de projet ni l'IA | §15.5 |
| C25 | UTCP « option exportée » contre MCP interface unique | UTCP écarté de la spec | §15.12 |

## 2. Manques : comblés ou différés, avec raison

| # | Manque | Décision | Où |
|---|---|---|---|
| M01 | Récupérer son travail sans expertise | « Sauvegarder / Restaurer une copie » : sauvegarde locale (liens durs) + destination indépendante (§6.7), date du dernier succès vérifié, restauration **à côté** sans écraser ; kit de secours | §6.7, §10.3 ; MVP (local), v1 (destination) |
| M02 | Appareils, identité, perte de tous les appareils | parcours ajouter / remplacer / retirer un appareil (groupe d'appareils, ADR 0017) ; distinguer restaurer les documents (sauvegarde), l'autorité d'admin (second admin conseillé, ADR 0017) et le droit de déchiffrer (destinataire de secours) ; perte de tout sans second admin ni pair : nouveau projet, dit à l'avance | §6.7, §6.10, §9.4 |
| M03 | Relecture de groupe complète | commentaires ancrés, fils, résolution, mentions (étape 4) ; commentaires des **lecteurs** derrière la mineure du protocole (`AD-14`) ; MVP : lecteurs sans commentaire, annoncé | design ; `AD-14` |
| M04 | Messages différés | « À relire » dérivé des commentaires et de l'Activité, lu localement, dédupliqué à la reconnexion ; aucune livraison immédiate promise sans pair joignable | v1 |
| M05 | Entrer depuis d'autres outils | **N40** : pas de DOCX/ODT natifs ; collage riche (HTML → Typst ou Markdown) dans le cœur ; formats bureautiques par greffon | NG1 ; v1 (collage) |
| M06 | Mises à jour sur tout le cycle | `AD-17` + rotation de la clé de signature, refus du retour arrière, mise à jour hors ligne, données distinctes de l'exécutable | v1 ; ADR 0038 |
| M07 | Accessibilité de la collaboration | script de bout en bout au lecteur d'écran (identifier une personne sans la couleur, atteindre sa modification, commenter, suivre et quitter), annonces groupées et désactivables ; Orca, puis VoiceOver et NVDA | design rév. 5 ; v1 |
| M08 | Migration compréhensible | avant : espace nécessaire, personnes à mettre à jour ; après : ouvrir en lecture seule une copie si trop récent | §6.4 ; v1 |
| M09 | Désinstaller | projets et archives gardés ; écran de nettoyage volontaire (caches, index, préférences, clés) avec avertissement sur les clés | v1 |
| M10 | Très grands projets | budgets cumulés (§2 budget global, §12.5) ; priorité : texte actif, puis dépendances, puis arrière-plan ; import partiel sans casser les références | §12.5 |
| M11 | Réglages entre appareils | export et import d'un profil sans secrets ; synchronisation personnelle **différée** | après v1 |
| M12 | Lire sans installer | PDF et HTML accessibles ; lien web vivant **différé** (AD-34) | après v1 |
| M13 | Gestionnaire de tâches (N32) | vue « Ressources », superviseur du cœur | §11.1 ; `AD-88` |
| M14 | RAG (N33) | index lexical local d'abord, expérimentation | §15.18 ; `AD-89` |
| M15 | Fichiers non synchronisés (N34) | couche personnelle d'abord, règle de projet après PD-1 | §6.9 ; `AD-90` |
| M16 | Six plates-formes (N35) | port d'enfermement, portes par OS | §9.11 |
| M17 | Projet chiffré (N37) | coffre par objet, expérimentation | §6.10 |
| M18 | Performance mesurée (N38) | table des budgets, règles de concurrence, PGO, CI | §12.5 |
| M19 | Historique sans Git (N39) | voyager, restaurer, comparer, versions, projection go-git | §6.11 |
| M20 | Variantes et intégrations (N41) | vocabulaire d'écriture, sur les variantes existantes | §6.11 HI-6 |
| M21 | Impression | MVP : PDF ouvert dans le lecteur du système ; v1 : impression intégrée | design §5.12 |
| M22 | Accueil et aide | guide embarqué unique (créer, partager, récupérer, hors ligne, protéger) ; pas de seconde « plateforme d'accueil » | design |

## 3. Doublons fusionnés

| Doublon | Fusion |
|---|---|
| Registre de commandes du design, registre des contributions, outils d'IA et de MCP, raccourcis répartis dans le code | **un** registre de contributions ; palette, menus, aide, IA, MCP en sont des projections filtrées ; les interfaces WIT ne créent pas un second catalogue |
| Diagnostics, relecture, problèmes du tableur | **un** modèle de diagnostic (source, gravité, cible ancrée, révision, action) ; vues « Erreurs » et « Relecture » filtrées |
| Commentaires, Activité, Historique, Relecture, Problèmes | **un** tiroir « Relire » à sous-vues : Problèmes, Commentaires, Activité, Versions ; même donnée d'événements, même navigation |
| Recherche humaine (AD-42), outils de l'IA (`index.*`), Sommaire, liens | **un** service de navigation `ouvrir(cible, révision)` ; la recherche exacte et les expressions régulières gardent leur sens ; l'IA ajoute le classement |
| Sauvegarde, miroir, modèle, archive, version | quatre intentions nommées : **restaurer un état** (version), **récupérer après une perte** (sauvegarde), **transmettre** (archive), **commencer autre chose** (modèle) ; un seul mécanisme d'instantané ; jamais tout appelé « Exporter » |
| « Version nommée » et « jalon » ; « brouillon » et « variante » ; « fusionner » | interface : **version**, **variante**, **intégrer** ; glossaire mis à jour |
| « Extension », « greffon », `.inkplug`, `.inkwell-plugin` | interface : **extension** ; code : plugin ; un format, `.inkwell-plugin` ; portée et provenance sont des attributs |
| « En cours » (design §4.40), Inspecteur, journaux, coûts d'IA | **une** vue Ressources (§11.1) ; l'Inspecteur est son détail en mode développeur ; les compteurs d'IA y sont agrégés |
| Dialogues recopiés, sept bandeaux, trois toasts | un composant de dialogue, un hôte de bandeaux à priorité, un hôte de toasts |
| Doublons du registre des exigences (N30/N31 sur une ligne, U34 deux fois) | identifiants gardés, suffixes stables ajoutés par la personne qui tient le registre ; traçabilité par identifiant |

## 4. Carte produit : chaque fonction à sa place

Principe : **calme, l'écriture d'abord**. À l'ouverture : Fichiers à gauche, le texte, l'aperçu
si la fenêtre est assez large ; **aucun tiroir ouvert** ; la barre de mise en forme suit le choix de la personne
(spec de design, P1 : fixe, repliable).
Trois accès à toute action : menu, raccourci, palette. Rien d'affiché pour une fonction absente
ou non installée. Le tableau ci-dessous donne les surfaces ; la liste des fonctions, chacune avec son
écran, son emplacement et son rang, son bloc, ses exigences et son état, a une seule place à partir
d'UX1-A : l'arbre des fonctions `docs/ux/functions.toml` (W85, [plan UX1](../plans/2026-11-24-ux1-interface-plan.md)
UX1-A) → UX1.

| Surface | Contenu | Surcharge constatée → simplification |
|---|---|---|
| **Accueil** | nom et couleur au premier usage ; projets récents ; Nouveau (Typst, Markdown, texte, tableau ; depuis un modèle de la personne) ; Ouvrir ; Rejoindre ; Restaurer une copie | — ; aucun modèle préinstallé |
| **Barre d'en-tête** | projet et fichier ; état de synchronisation et d'enregistrement ; personnes ; Partager ; menu de l'application ; bouton « Extensions » (pièce de puzzle) **seulement** si une extension tierce ou de projet existe ; actions **épinglées par la personne** ; indicateur « IA : envoi vers X » seulement pendant une session d'IA | compteur de problèmes, IA, puzzle, actions s'ajoutaient → le compteur va à la barre d'état ; l'IA n'apparaît qu'activée ; ≤ 6 actions épinglées |
| **Onglets et document** | fichiers ouverts en onglets (N19) ; éditeur du type (Typst, Markdown, tableau, texte, code coloré, image, PDF, carte) ; barre contextuelle ; menu Insérer (image, tableau, note, citation, renvoi, symbole, diagramme) ; complétion, signature, erreurs au point d'écriture | — |
| **Gauche** | deux onglets : **Fichiers** (avec corbeille et marque « non synchronisé ») et **Sommaire** ; Tâches = filtre du Sommaire | quatre onglets (Fichiers, Sommaire, Liens, Tâches) + extensions dans 264 px → deux onglets ; Liens dans les détails d'un fichier |
| **Aperçu** | pages ; « Vue lecture » accessible ; saut source ↔ aperçu ; zoom ; Exporter ; Présenter | aperçu + tiroir + gauche compriment le texte → une seule zone secondaire à la fois sous une largeur donnée, retour garanti au texte |
| **Tiroir (droite)** | trois destinations : **Rechercher**, **Relire** (Problèmes, Commentaires, Activité, Versions et « voyager dans le temps »), **IA** (si activée) ; panneaux d'extensions comme sous-vues ou quatrième destination « Extensions » | jusqu'à huit vues → trois destinations ; Ressources et Inspecteur sortent du tiroir |
| **Barre d'état** | problèmes (compteur, clic = suivant) ; non enregistré ; position et mots ; page (avec l'aperçu) ; indicateur de pause des ressources ; le reste sous « ⋯ » (zoom, langue, encodage, fin de ligne, mise en page) | treize rubriques → quatre visibles |
| **Préférences** | Écriture (éditeur, orthographe et dictionnaires, extraits, typographie, objectifs, concentration, raccourcis) ; Apparence et moi (thème, taille, nom, couleur, appareils) ; Projet (principal, rôles, suppression, verrous, sauvegarde, non synchronisés, protection, règles partagées) ; IA (profils, limites, MCP, index) ; Extensions ; Application (langue, mises à jour, réseau, confidentialité, nettoyage, mode développeur) | chaque ligne dit « ce projet », « cet appareil » ou « mes appareils » |
| **Vue Ressources** | §11.1 ; ouverte par le menu, la palette, le menu Extensions | — |
| **Dialogues sur geste** | Partager, Rejoindre, empreinte ; Personnes ; Exporter (copie lisible, archive complète, chiffrée ou non) ; Imprimer ; Importer ; Enregistrer comme modèle ; droits d'une extension ; aperçu d'envoi à l'IA ; Déverrouiller ; Restaurer ; confirmation d'un effet irréversible ; Aide, À propos, rapport local | un seul composant de dialogue |

## 5. Phasage, sur les étapes de `PROGRESS.md`

Chaque lot livre un usage complet ; qualité, clavier et reprise accompagnent chaque lot (pas en
dernier). Une alpha Linux ne clôt ni N35, ni N37, ni L5. Les lots ci-dessous disent la valeur, le risque
et la porte ; ils ne listent pas les fonctions une à une : à UX1-A, leur colonne « Exigences » se réduit
aux identifiants et chaque fonction renvoie à son nœud de l'arbre des fonctions (W85) → UX1.

### MVP (alpha utile) — terminer les étapes 1 à 3, avec le minimum des étapes 5 et 6

WC1 belongs to **Collaborer sans perdre** and uses the existing editing and presence paths. [Window-close rules](../plans/2026-11-21-wc1-window-close.md) → WC1
E2E3 verifies the existing invitation flow in **Collaborer sans perdre** and variant sharing in **Relire** → E2E3
HP1 and HP1r upgrade the existing relayed connection in **Collaborer sans perdre** while keeping PU1's acceptance and inbound lifecycle rules. [Direct-upgrade rules](../plans/2026-11-16-hp1-direct-upgrade.md) → HP1
DEP1 refreshes the build, release and dependency pins used by Distribution. The local `pregate` checks the tool lock for both Linux architectures. WAILS1 qualifies the existing native window and Streams used in Collaborer sans perdre. [Evidence and W48 scope](../plans/2026-11-22-dep1.md) → DEP1, WAILS1
FR1c prépare l'arbre de base de la répétition des portes (FR1) comme tout worktree où une porte tourne (`scripts/worktree-prepare.sh` : sidecars épinglés, paquets du frontend, bindings), sans fonction nouvelle ; il garde fiable la vérification qui décide si une porte peut être gelée. [Plan FR1c](../plans/2026-12-22-fr1c-rehearsal-sidecars.md) → FR1c
FR1d précise la règle G-5 de cette même répétition : le témoin peut retirer la ligne `//go:build` qui gardait un test de spécification gelé avant son code, et rien d'autre ; aucune fonction nouvelle.
OBS1 ajoute un point de contribution (`metrics`) au registre des **Fondations extensibles** : chaque module ou greffon y déclare ses mesures et son état de débogage, gardés sur l'appareil ; ils sont lus plus tard dans **Première minute et secours** (rapport RP1, page de débogage) et par une page de statistiques personnelles (W86). [Plan d'observabilité](../plans/2026-11-24-obs1-observability.md) → OBS1
TB2 étend aux tests Python de l'outillage (portes, `heavy.sh`, mesures locales, dossiers de travail) la règle d'horloge de TB1, sans fonction nouvelle : aucune durée réelle n'y décide d'une assertion, hors bornes de vivacité déclarées ; il garde les vérifications qui protègent **Collaborer sans perdre** fiables sous charge ; en trois tranches : TB2a (recensement et lint), TB2b (sites de coût et de mésusage), TB2c (bornes de vivacité déclarées). [Plan FR1b](../plans/2026-12-22-fr1b-rehearsal-test-clock.md), [plan TB2a](../plans/2026-12-29-tb2a-clock-census-python.md) → TB2a, TB2b, TB2c
MB2 et MB3 précisent la règle d'admission IV-3 de l'invitation existante (**Collaborer sans perdre**), sans fonction nouvelle : MB2 nomme l'Ask d'un membre dans la phrase de remplacement de §8.2.1 et le modélise dans `Invitation.tla` ; MB3 rend `TestNewerRequestSupersedes` déterministe (`testing/synctest`). [Plan MB1](../plans/2026-12-22-mb1-member-budget-test.md) → MB2, MB3
KR1 (W95, après R1) ajoute au mécanisme d'identité existant (`internal/identity`) un second lieu de garde des clés de l'appareil, le coffre de clés du système, en option dans les Préférences existantes ; les fichiers du profil restent le défaut → KR1
UX1 inspecte chaque surface existante d'**Écrire et retrouver** et de **Première minute et secours** contre un seul jeu de règles, et les fonctions nouvelles entrent par le registre des **Fondations extensibles** (W82, W83, W84, W85). [Plan de l'interface](../plans/2026-11-24-ux1-interface-plan.md) → UX1

| Lot | Exigences | Valeur | Risque traité | Porte |
|---|---|---|---|---|
| Mesure de référence (N38) | `PERF-TYPE`, `PERF-SYNC-*`, `PERF-START`, `PERF-MEM` (dont W76, lot ML1 : budgets mémoire du bac à sable fixés sur le corpus de gros documents), bancs Go de `HOT_PATHS:`, corpus de §12.5 PM-1 | sans elle, aucun budget n'est un seuil | budgets restés des souhaits | résultats bruts archivés, seuils fixés (PM-5) |
| Mesure appariée (PB, W50) | `PERF-START` et tout critère de régression de performance | un seuil jugé contre sa référence validée, mesuré par paires entrelacées sur la même machine | verdicts de performance bruités ou rendus à la main | `gates/PB.toml` (ADR 0038) |
| Écrire et retrouver | G-0a puis G-0b ; W40 R3 (registre de commandes, palette, liste des raccourcis) et R10 (les quatre états de fenêtre de la spec §3.4) ; W41 (ouvrir depuis le système : `%F`, instance unique, table de décision, `docs/plans/2026-11-09-os-integration.md`) ; W42 (gros fichiers fluides : `docs/plans/2026-11-09-large-files.md`, `docs/plans/2026-11-09-ide-large-file-practices.md`) ; **onglets (N19) au lot G-0c, qui dépend du Worker** (ADR 0028 D2), dont le déchargement des documents inactifs est avancé avant R1 au lot DU1 (W108 : un projet de 300 fichiers et plus entièrement partagé, sans la borne fixe ED-13) : G-0a en lecture seule ne satisfait ni N19 ni N20 ; N20, U1, U3–U8, U13, U14, U24–U26 | ouvrir vraiment plusieurs fichiers, créer, renommer, corbeille, txt, md, typ, csv | parcours principal cassé aujourd'hui | FM-OPEN-1…8, export du bon projet après redémarrage |
| Collaborer sans perdre | N1–N16, N-1, U7, U32–U34, W32 (tests sur réseau perturbé), W33 (voir comment on est relié et la qualité du lien, dans le popover des personnes et la barre d'état existants) ; W46 (écriture à plusieurs claire et réactive : présence, curseurs, suivre, qui a écrit quoi ; blocs CP0-CP5, `docs/plans/2026-11-10-collab-presence.md`); W43 (verrouiller un fichier entier, extension de N4) ; W39 et W40 (règles d'interface exécutables — Adwaita, effort, simplicité sans bride —, appliquées d'abord à ce lot : blocs UF1 puis UF2, `docs/plans/2026-11-09-ui-formal.md` ; un seul bandeau et un seul toast, état de synchro cliquable, « Partager » refait : R1, R2, R5) ; migration ADR 0034 et admission ADR 0031 ; W45 (chaque partie du protocole aux dix points de `docs/protocol/README.md` : sonde de lien ADR 0036, puis audit PA) | inviter, retirer, hors ligne puis converger | sécurité byzantine avant exposition | P-* d'ADR 0034, deux appareils réels, disque plein, plantage |
| Comprendre, corriger, produire | N28, N29 (socle), U4, U9, U15, U17, U18, L1 | erreurs cliquables, F8, complétion et survol de la charte, aperçu et PDF hors ligne | tinymist non branché | `problems.spec.ts`, `PERF-LSP` |
| Première minute et secours | N17, N19, U31, U32 ; W40 R4 (accueil, nom et couleur, projet d'exemple, écran Projets avec « Rejoindre ») ; W44 (journaux de diagnostic, plantage repris, santé visible, « Copier le rapport » : `docs/plans/2026-11-09-diagnostics.md`) ; sauvegarde locale et restauration à côté ; aide embarquée ; fr et en | ne jamais avoir peur de perdre | confiance | tests en personne, Orca |
| Revenir en arrière | N39 (voyager, restaurer, comparer, versions nommées), **après** les épingles des versions dans le ménage (HI-9) et la sémantique d'« Intégrer » (HI-6) | se tromper et revenir sans Git | perte perçue | e2e Historique |
| Fondations extensibles | registre unique, extensions intégrées TypeScript (N21, N24 socle) ; W86 (point `metrics` : mesures et état de débogage locaux, OBS1) ; W34 (portage mobile : étude, garder Typst derrière une interface) | ajouter sans « verrue » | réécriture plus tard | P-EXT-1, P-EXT-2 |

### v1 (première version générale) — finir les étapes 3 et 4, industrialiser 5 et 6

| Lot | Exigences | Pourquoi maintenant |
|---|---|---|
| Six plates-formes | N35, L1–L5, W41 (associations Windows et macOS) | promesse finale ; portes P-SANDBOX-* ; aperçu sur chaque cible |
| Projet protégé | N37 | données stabilisées avant la 1.0 (format figé, ADR 0025) ; P-VAULT |
| Relire ensemble | étape 4 : commentaires, mentions, Activité ; N4, N6 ; U11, U12, U16, U27, U29, U30 | valeur directe pour la relecture de groupe ; schéma avant interface |
| Variantes | N41 | sur les variantes déjà présentes |
| Extensions utilisables | N21–N26, N32 ; API 1.0 ; Graphviz ; N23 après PD-1 | après P-PLUG-PROTO et P-PLUG-BENCH ; vue Ressources dès le premier greffon tiers |
| Modèles et écriture | N27, N30 ; N34 (couche personnelle des fichiers non synchronisés ; couche du projet après PD-1) | modèles de la personne, orthographe, références, concentration |
| IA, étroite | N31, N33 (lexical) | fournisseur de l'entreprise par Go, aperçu d'envoi, propositions par morceau, discussion, index lexical, MCP stdio ; politique partagée après PD-1 |
| Distribution | étapes 5 et 6, N38, M06, M08, M09 | signatures, mises à jour, migrations, nettoyage, preuves WAN et gros projets |

### Après v1 — selon l'usage mesuré

ACP, client MCP sortant, vecteurs et reclassement (N33 R1, R2), voix ; vrai fournisseur de
stockage et stockage de groupe (N22 complète, `AD-68`) ; catalogue d'extensions (`AD-61`) ;
plusieurs projets ouverts (`AD-01` option 2), lecteur web, télécommande ; mode Suggestion,
brouillons privés, intégration entre projets ; Mermaid complet (P-FRAME) ; API 1.2.

## 6. Ce que le design doit changer (révision 5)

1. **Onglets** de documents (N19) : barre d'onglets, ouverts ≠ chargés, un éditeur visible ;
   comportement à la fermeture d'un onglet non enregistré (aucune question, SAV-03).
2. **Tiroir à trois destinations** : Rechercher, **Relire** (Problèmes, Commentaires, Activité,
   Versions), IA ; retirer Inspecteur et « En cours » du tiroir.
3. **Panneau de gauche à deux onglets** (Fichiers, Sommaire) ; Liens dans les détails d'un
   fichier ; Tâches en filtre du Sommaire ; marque « non synchronisé » (nuage barré, info-bulle).
4. **Problèmes** : un seul compteur, dans la barre d'état ; clic = suivant ; liste dans Relire ;
   aucun compteur dans l'en-tête (C13).
5. **Barre d'état** : quatre éléments visibles, le reste sous « ⋯ ».
6. **Raccourcis** : Ctrl+K lien, Ctrl+Maj+P palette (déjà dans `ux-principles.md`), Alt+Entrée
   corrections ; raccourci d'export attribué après audit du registre ; retirer la recommandation
   périmée Ctrl+. de l'inventaire ; menus et aide générés depuis le registre.
7. **Historique sans Git** : vue « voyager dans le temps » (curseur temporel, Revenir au présent),
   « Restaurer cette version » avec aperçu et Annuler, « Comparer » par mots ; vocabulaire
   **version**, **variante**, **proposer d'intégrer**, **intégrer**, **abandonner la variante** ;
   jamais branche, fusion, commit.
8. **Variantes** (N41) : créer, comparer avec l'original, proposer d'intégrer, intégrer, divergence
   affichée ; « Dupliquer le projet ».
9. **Protection du projet** (N37) : case « Protéger ce projet », **facultative** et **jamais cochée par
   défaut**, même pour un projet partagé (décision de l'utilisatrice, 2026-11-01, EN-0), message « Pour compiler un projet protégé ici, activez le chiffrement du disque » quand
   la cible l'exige (§6.10 EN-4), message de la borne de 512 Mio, déverrouillage, phrase et **kit de secours** (impression, QR), « les données sont
   perdues sans eux » dit à l'activation, export chiffré ou lisible.
9 bis. **Polices et ressources** (N43) : onglet « Polices » des paramètres du projet et section
   des Préférences (FT-14) ; entrées `font.local` et `font.unknown` dans les problèmes ; liste
   cochable du rassemblement des ressources au partage et à l'export (§6.13) ; « Installer pour tous
   mes projets » pour une police ou une extension du projet (FT-12, PP-8).
10. **Sauvegarde et restauration** : « Sauvegarder / Restaurer une copie », date du dernier succès,
    restauration à côté, avertissement de fraîcheur d'un appareil neuf (§6.7 ST-7).
11. **Vue Ressources** (N32) : tableau façon `about:processes`, verbes annuler, mettre en pause,
    arrêter, désactiver ; limites réglables à la baisse ; noms sans jargon.
12. **Fichiers non synchronisés** (N34) : « Ne pas synchroniser » et « Pour tout le projet » (admin),
    aperçu « 12 fichiers concernés », phrase « ne retire pas les copies déjà reçues ».
13. **IA** : indicateur « IA : envoi vers X » ; aperçu d'envoi à chaque nouvelle provenance ;
    consommation (jetons, estimation marquée, coût inconnu) ; diff par morceau ; marques « marqué
    IA par Camille » ; jeton de lancement par client MCP, nom « se présente comme ».
14. **Propositions** : une seule présentation (diff par morceau) pour extensions, IA, MCP ;
    « appliquer sans relire » réglable par extension.
15. **Modèles** : bibliothèque visible dans `Documents/Inkwell/Modèles/`, aucun modèle fourni, pas
    de « Rapport »/« Lettre » proposés comme gabarits ; « Enregistrer comme modèle » avec choix des
    fichiers ; CSS présenté comme réglage de l'export HTML.
16. **États honnêtes** (C19) : messages fondés sur l'état connu (durable, envoyé, reçu) ; aucun
    « rien n'est perdu » au-delà de ce qui est acquitté.
17. **Extensions** : un seul gestionnaire (portée, provenance, droits) ; bouton puzzle ; actions
    épinglées par la personne ; « Redémarrer sans extensions » ; badge « Extension du projet ».
18. **Plates-formes** : contrôles natifs de chaque OS (menus, raccourcis Cmd sur macOS, tube nommé
    invisible), et l'écran « aperçu indisponible sur ce système » tant qu'une porte manque.
19. **Formats bureautiques** : aucune entrée Word/ODT/Google Docs dans les menus (N40) ; collage
    riche oui.
20. **Glossaire** : ajouter version, variante, intégrer, protéger, kit de secours, ressources,
    non synchronisé ; retirer jalon, brouillon (v1), fusionner.

## 7. Carte d'ensemble : chaque notion, un seul responsable (COH1, 2026-12-03)

Demande de l'utilisatrice (2026-12-03, 20:03) : juger chaque morceau contre l'ensemble, construit et prévu. Source :
trois inventaires du code, chaque doublon lu sur ses deux sites (`docs/architecture/reviews/2026-12-03-coh1-webview.md`,
`…-coh1-go.md`, `…-coh1-ui-planned.md`) ; 56 incohérences, presque toutes d'une même cause : une notion calculée,
vérifiée ou nommée à plusieurs endroits. Règle : chaque notion ci-dessous a un seul responsable ; tout autre endroit
l'appelle. Un plan de bloc commence par sa place sur cette carte (règle 6 de `docs/engineering-principles.md` § 0).

| Notion | Responsable unique (cible) | Écart relevé | Bloc |
|---|---|---|---|
| Fichier | le « fichier courant » (contexte unique) et la liste des fichiers ; `main.typ` est un fichier comme les autres, avec la propriété « point d'entrée de la compilation » | `mainFile`, `handle`, `active`, `opened` choisis à la main ; ≈ 25 littéraux `"main.typ"` ; drapeau `main` sans lecteur côté Go | ED1 (ce qu'il touche), puis COH1a |
| Nom et chemin valides | règles de noms de Go (`internal/project/names.go`), portées dans l'interface avec les vecteurs partagés ; aussi pour les noms de dossier de projet, de copie mise de côté et d'arrivée, avec un seul schéma de suffixe | trois règles (Go, `validFilePath`, `validComponent`), deux nettoyeurs de nom de dossier, un nom de copie mise de côté fixe à côté du schéma « nom (n) » de `makeFolder` et `freeJoinName`, cinq constantes 1024, profondeur 32 contre 64 | ED1 (TS), COH1a (Go) |
| Document reçu | un seul contrôle de forme (`isFileDoc`) partout où le texte est lu | sept types `Doc` locaux ; éditeur et tableau lisent un `text` absent comme "" | ED1 |
| Appareil et auteur | `authorActor` et les déclarations d'appareil | l'ensemble « mes appareils » reconstruit trois fois | COH1a |
| Rôles et droits | la liste signée (`protocol/trust` : `Role`, `ParseRole`) ; une seule fonction « peut modifier » avec sa raison | `roleName`, `parseRole`, `roleLevel` ; deux types de rôle TS ; test « suspendu » écrit quatre fois ; `sealed` hors de `locked` | ED1 (`sealed` dans `locked`, raisons de lecture seule), COH1a (le reste) |
| Enregistrer | une seule écriture de tous les fichiers (Ctrl+S, export, fermeture) et un « non enregistré » par fichier | export PDF n'écrit que `main.typ` ; trois signaux pour un booléen | ED1 |
| Modification hors de l'application | la surveillance de Go, poussée pour tout fichier ouvert ou possédé | sondage toutes les 2 s en plus ; deux lectures de texte (HTTP et flux) ; un contournement du point de synchronisation | ED1 (contournement), COH1a |
| Messages à l'écran | un hôte de bandeaux et un hôte de notifications (spec L-8, L-9) ; un seul composant « deux versions d'un fichier » pour la modification extérieure, l'homonyme et la copie d'un lecteur, avec une seule paire de verbes | sept bandeaux empilés, trois canaux de notifications, onze dialogues ; quatre formulations du même choix | ED1 (ses bandeaux), UX1-3 |
| Limites | `protocol/limits.json`, lu par les tests de Go et de l'interface | adresse de document bornée à 80, 128, 255 et 512 ; « 64 Mio » en cinq littéraux | COH1a |
| URL de document | la grammaire DU-1 à DU-4 (spec §9.2.4), une implémentation par langue dans le module `protocol` : `protocol.ParseDocumentURL` et `ParseNodeURL` (Go), `parseDocumentUrl` et `parseNodeUrl` de `@inkwell/protocol` (TS) ; l'application les appelle par `documentOf` et `rootOf` | six règles pour une adresse (spec, deux références, générateur, `admission.ts`, `scope.ts`, `validRootURL`) ; FM1b-4f4 y range tout lecteur d'une URL écrite par un pair ou lue comme racine ; restent les entrées de l'arborescence (`internal/bridge/tree.go`, `store/tree.ts`, 255) | FM1b-4f4, COH1a7 |
| Historique et variantes | le document de chaque fichier ; une variante est admise avec son document | variantes d'un fichier non principal jamais admises ; correction des titres et taille sur le seul fichier affiché | ED1 |
| Écriture atomique | `store.WriteAtomic` (options : mode, sans remplacement, synchronisation) | cinq copies, dont `identity.syncDir` identique | COH1a |
| Mots à l'écran | le glossaire, en table vérifiée (`docs/ux/vocabulary.toml`, UX1-0) | « Synchronisé » et « À jour » ; six phrases « lecture seule » ; « Rétablir » pour refaire et restaurer ; « Fusionner » banni mais affiché ; document, projet et dossier mêlés | COH1b |
| Admission | quatre mécanismes, quatre noms : connexion (`admit`), appartenance (`Membership`), octets d'un pair (`admission`), fichiers (ADR 0047) | un mot pour quatre choses | COH1a |
| Durabilité d'une modification (document → magasin Go, jusqu'au rechargement) | `GoStorageAdapter` et son journal (`frontend/src/store/journal.ts`) : une modification que Go n'a pas encore confirmée part au journal de l'onglet à la fin de la page, dans le seul pas de fin de page commun à `saveNow` et `saveForClose` (WC1), et revient par l'import du dépôt au démarrage suivant | aucun doublon après OP1 (la perte au rechargement, SAV-03b, venait du transport : requête annulée, session Wails retirée) | OP1 |
| Clés d'appareil | `internal/identity`, seul détenteur des clés privées : Ed25519 (identité, PeerID) et graine ML-DSA-65 (clé liée, spec §4.11) | — (la graine ML-DSA n'existe pas encore) | PQ1d1 |
| Signature | `protocol/sig` : un seul constructeur du message signé, un verdict par algorithme du registre `sigalg` (spec §3.5, §20.10) | le préfixe `inkwell/<domaine>/v1` construit deux fois (`identity/device.go:177`, `protocol/trust/op.go:382`, COH1c I-9) | PQ1d1 |
| Liaison de clé post-quantique | `protocol/trust` : la clé ML-DSA-65 d'un appareil, portée par l'op qui l'admet (genèse, Add), règles R-0, K-1, K-2 de la spec §4.11.3 ; `internal/invite` la transmet dans la demande au salon | — | PQ1d2 |
| Sécurité des liens | `internal/transport/p2p` : un prédicat `requireHybridKEX`, appelé par le nœud et par `cmd/inkwell-relay` | — (le doublon de `relay.go` relevé par le plan PQ1 est résolu : `pqlink.go`) | PQ1a, PQ1b |
| Échange de clés de l'invitation | `internal/invite` (E/S), format du fil dans `protocol/invite` (spec §8.4) | — | PQ1e |

Blocs prévus, un seul responsable chacun : SR1 dans UX1-2 (recherche) ; ED1 pour l'index `G` et la création des nœuds de
texte, FM1 pour renommer, la corbeille, les binaires et les dossiers (plan ED1 §3.6) ; VR3 dans VAR1 (variantes par fichier) ; U11, U12, N39 à RV1, W65 n'y renvoie ;
COH1 trace la carte et tranche entre couches, UX1 l'applique écran par écran ; LK1 étend le verrou d'ED1 (ED-11) au
lieu d'en créer un second ; une seule case d'état par ligne de fichier reçoit tous les états à venir (non enregistré, en
attente, non synchronisé, verrouillé, qui modifie, deux versions). Les identifiants RP1 et RG1, chacun donné à deux
blocs, sont renommés (COH1b).

Ordre (décision du 2026-12-03) : cette carte d'abord ; ED1 n'est fusionné que conforme à la carte pour ce qu'il touche
(colonne « Bloc ») ; puis COH1a (cœur Go, limites, rôles, admission), COH1b (mots, identifiants, blocs prévus) ; puis
TY1 et la suite, chacun vérifié contre la carte avant d'être écrit.

Corrections du 2026-12-03 (relecture de la carte par la spécification ED1 §9) : renommer et la corbeille vont à FM1, pas
à ED1 ; `sealed` est traité dans ED1 (K8) ; le schéma « nom (n) » existe déjà, partagé par `makeFolder` et
`freeJoinName`, seul le nom de copie mise de côté s'en écarte (K7). Mots du composant « deux versions » : le verbe est
toujours « Garder » suivi du nom de la version ; « Intégrer » seulement là où les deux textes se réunissent.
