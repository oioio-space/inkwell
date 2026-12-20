# Principes UX/UI — la beauté comme exigence

Le critère de réussite n'est pas la liste des fonctions mais **le temps qu'il faut à
quelqu'un pour réussir cinq tâches** (créer, partager, relire, présenter, exporter),
mesuré en tests utilisateurs à chaque étape.

## Les dix règles (document de conception)

1. **Une fenêtre, trois zones** : Fichiers à gauche, éditeur au centre, aperçu à droite ;
   chaque zone se replie d'un geste et se souvient de son état par projet.
2. **Le texte d'abord** : barre d'en-tête Adwaita (titre, état de synchro, avatars) ; les barres
   présentes et la barre de mise en forme (fixe, repliable, choix de l'utilisatrice) sont fixées par
   la [spec de design](design/spec.md), principe P1 et §3 (« La barre de mise en forme suit le choix de la
   personne ») ; les panneaux secondaires partagent un
   tiroir à onglets à droite.
3. **Trois accès à tout** : clic, raccourci, palette (Ctrl/Cmd+Maj+P, et menu › « Rechercher une commande… ») qui affiche le
   raccourci ; Ctrl/Cmd+K reste « lien » (décision de cohérence C14, 2026-11-01).
4. **Zéro jargon** : voir [glossaire](glossary.md).
5. **Chaque message dit quoi faire** : une phrase + une action, jamais un code seul ; toute
   attente a une durée ou une progression visible.
6. **Réversible plutôt que confirmé** : toast « Annuler » quelques secondes au lieu d'une
   boîte de confirmation ; corbeille et historique rattrapent le reste.
7. **Même langage visuel que le résultat** : police de code, couleurs des blocs et encadrés
   reprises de la charte du PDF produit.
8. **Première minute soignée** : nom, couleur, projet d'exemple ouvert, aperçu qui se met à
   jour dès la première frappe ; aucune question réseau avant le premier partage.
9. **Clavier complet, lecteur d'écran, contraste** : focus visible, tailles de cible de la spec de design (A-7),
   `prefers-reduced-motion`, thème système.
10. **Rien ne quitte l'appareil sans un geste explicite** : aucune télémétrie, aucun envoi automatique ; partager
    un projet est le geste qui couvre tout son dossier, hors fichiers cachés et « Ne pas synchroniser » (décision de
    l'utilisatrice du 2026-12-12, FM1a) ;
    les statistiques locales sont permises, sous le contrôle de la personne (voir, exporter, effacer,
    couper : `docs/plans/2026-11-24-obs1-observability.md`) ; l'interface se mesure par des tests en
    personne. Seule place de cette règle : les autres textes y renvoient.

## Système visuel

- **Adwaita en CSS** : reprendre la palette et les variables de libadwaita (≥ 1.8) plutôt
  que dépendre d'une feuille entière ; polices **Adwaita Sans** / **Adwaita Mono**
  (libres), JetBrains Mono en option (ligatures désactivables).
- **Jetons de design** en trois niveaux — primitifs → sémantiques → composants — en
  propriétés CSS. Les composants ne référencent que des jetons sémantiques, jamais une
  valeur brute.
- **Thème** : `color-scheme: light dark` + `light-dark()` ; l'OS décide par défaut,
  `data-theme` sur la racine permet de forcer. Haut contraste via media query.
- **Mouvement** : toute animation non essentielle est coupée sous
  `prefers-reduced-motion: reduce` ; les jetons de durée ont leur variante réduite.
- **Couleurs des personnes** : 8 teintes Okabe-Ito, lisibles par les daltoniens ; le nom
  est toujours visible au survol — **jamais la couleur seule comme information**.
- **Lecture longue** : style « document » (police document, interligne augmenté) pour
  l'aperçu et les panneaux de texte, comme `.document` de libadwaita 1.8.

## Chaque élément (W82, 2026-11-24)

Règle d'ensemble : Adwaita et la HIG de GNOME donnent le langage ; les autres guides (Apple, Fluent 2, Material 3,
NN/g, WCAG, APG) ne comblent que ce qu'ils taisent. Sources, raisons et conflits tranchés :
`docs/plans/2026-11-24-ux1-interface-plan.md` (§3). Chaque élément de l'interface a une fiche d'inspection, et une
machine vérifie qu'aucun n'en manque (EL-1).

**Présence**
11. Chaque élément visible sert une tâche nommée de son écran ; sinon il descend d'un niveau (menu, palette).
12. Une commande, un seul contrôle visible par état d'écran (clavier, palette et barre de menus de macOS exceptés) ;
    un menu contextuel ne reprend que ce que l'interface offre déjà.
13. Un fait, une seule place : un état (synchronisation, non enregistré, rôle, problèmes, présence) est montré par un
    seul élément par état d'écran.
14. Même fonction, même identité partout : un libellé, une icône, un raccourci et une infobulle, tirés du registre des
    commandes et de lui seul ; une icône, un seul sens.
15. Dans une barre : au début la navigation et les panneaux, au centre le titre et l'état, à la fin les menus et ce qui
    ouvre le tiroir ; une action principale au plus, à la fin.
16. Rien d'essentiel ne vit seulement dans la barre d'état.
17. Les cibles fréquentes sont grandes et près de leur contenu ; un menu s'ouvre à son déclencheur ; une action
    destructrice n'est jamais voisine d'une action fréquente.

**Groupes et hiérarchie**
18. L'écart entre deux groupes vaut au moins deux fois le plus grand écart dans un groupe (grille de 6 px : 6 dans un
    groupe, 12 à 18 entre groupes) ; une étiquette est plus près de son contrôle que de tout autre.
19. Des éléments frères partagent un bord d'attaque ; le retrait marque la subordination ; compteurs et heures en
    chiffres tabulaires.
20. Par vue : trois tailles de texte au plus dans le cadre, un seul point focal (test du flou).
21. Des boutons voisins ont la même largeur, deux largeurs au plus par fenêtre ; hors des barres, icône ou texte, pas
    les deux.
22. Dans la barre d'en-tête, des boutons plats ; ni style suggéré, ni destructeur, ni lié (dialogues d'action exceptés) ;
    « Partager » est plat, avec son libellé (P11).
23. Dialogues, préférences, écrans vides et listes ont une largeur maximale et se centrent.

**Divulgation**
24. Deux niveaux au plus : visible, puis un geste (popover, panneau, menu), puis un dialogue ; jamais un popover dans
    un popover, un sous-menu dans un sous-menu, un dialogue sur un dialogue.
25. Un menu a au moins trois entrées (un sous-menu, trois à six), rangées par tâche ou fréquence ; des adjectifs pour
    les réglages ; le groupe standard à la fin.
26. Un popover mêle peu de sortes de contrôles et n'a de titre que si son rôle est ambigu.
27. Un menu contextuel : seulement les commandes probables pour cet objet, la plus fréquente au plus près du pointeur,
    sur chaque sorte d'objet ou aucune ; les entrées indisponibles sont masquées, pas grisées.
28. Un dialogue a un à trois boutons, dans l'ordre du système hôte (spec §4.8). Exception nommée : un dialogue qui
    répond au geste de la personne mais dont l'issue n'est connue qu'ensuite (« Réessayer / Fermer quand même » de WC1
    après un enregistrement manqué à la fermeture) ; chaque exception est listée par son `data-el`.
29. Au-delà d'environ sept choix, des groupes ou un filtre.

**Messages et formulaires**
30. La sorte du message choisit le composant : indicateur sur l'élément, validation près du champ, notification en
    toast, bandeau ou, seulement si une réponse est indispensable, dialogue.
31. Une erreur se place près de sa source, garde ce qui a été saisi, dit le remède, n'accuse jamais (« invalide »,
    « incorrect » proscrits).
32. Un même message ne revient pas tant que sa cause n'a pas changé ; jamais de message de promotion ni de demande d'avis.
33. Formulaires : une colonne, une étiquette visible (jamais le texte indicatif seul), un champ à la taille de la saisie
    attendue, « facultatif » écrit, Annuler plus discret que l'action.
34. Un écran vide dit aussi ce qui apparaîtra ici, et ne porte jamais seul une information essentielle.

**Mots**
35. Un réglage dit ce qu'il fait quand il est activé ; pour envoyer vers un réglage, un bouton qui l'ouvre, jamais son
    chemin en toutes lettres.
36. Des libellés courts, sans abréviation latine (« ex. », « etc. ») ; des messages en langage simple : mots
    courants, une idée par phrase, voix active, ni double négation ni subordonnées enchâssées.
37. Le nom lu par le lecteur d'écran commence par le libellé visible ; celui d'un bouton à icône est le nom de son
    infobulle.

**Couleur et texte**
38. Une couleur, un sens : l'accent pour l'interactif et la sélection, les jetons d'erreur pour l'erreur et le
    destructeur, les couleurs des personnes pour les personnes ; aucune couleur décorative.
39. Le contraste APCA est relevé à côté du rapport WCAG, à titre d'information (Lc 75 pour le texte courant, 60 pour les
    libellés du cadre, 45 pour le grand texte, 30 pour les icônes pleines) ; WCAG 2.2 reste la règle.
40. Aucune graisse sous 400 ; deux graisses au plus dans le cadre, en plus de celle des titres.
41. Texte de lecture : interligne de 1,4 à 1,5, 45 à 90 signes par ligne.

**Clavier et lecteur d'écran**
42. Dans une barre, un menu ou une liste, un élément désactivé reste atteignable (`aria-disabled`) pour que son
    « pourquoi » soit lisible au clavier.
43. Rien n'apparaît seulement au survol : ce que le survol montre, le focus le montre aussi.
44. Les annonces de l'activité des autres se réduisent à un résumé ou se coupent, et ne submergent jamais.

**Mouvement**
45. Une grande surface s'anime plus longtemps qu'une petite ; la sortie est plus rapide que l'entrée.
46. Ce qui entre par un bord sort par le même bord.
47. Rien ne saute : ni le changement de largeur, ni le curseur, ni le survol, ni le texte reçu ne déplacent le texte
    sans animation.

**Leçons des autres éditeurs**
48. Sans saisie, la palette montre d'abord les commandes récentes ; avec une saisie, la qualité de la correspondance
    passe d'abord, la récence départage les égales (EX0b2).
49. Le défilement « machine à écrire » n'est jamais actif par défaut ni pendant une sélection.
50. Un bouton à icône seule n'existe que dans les barres, pour une icône universelle (rechercher, annuler, rétablir,
    fermer, menu), avec infobulle et nom accessible ; toute autre commande montre son libellé ; la reconnaissance est
    vérifiée en séance.
51. La beauté se juge après la réussite des tâches, jamais à sa place.
52. Chaque surface a sa note « ce qu'Inkwell fait mieux » face à deux éditeurs nommés.

**Cohérence de l'ensemble** (un élément peut être bon seul et détonner parmi les autres ; la règle 14, P30, P2 et K-3 de
la spec de design le disent déjà, la machine le vérifie)
53. Une seule échelle : chaque espacement, taille, rayon, graisse, interligne et durée vient des jetons, et un même rôle
    a les mêmes valeurs sur tous les écrans.
54. Une même grammaire d'écran : barre d'en-tête, barre de vue, onglets, panneaux, tiroir et barre d'état occupent les
    mêmes régions, aux mêmes hauteurs, sur chaque écran principal ; une commande garde sa région d'un écran à l'autre.

Preuves : `docs/engineering-principles.md` §5, UF-13 à UF-26 (vérifications EL-1 à EL-14 du plan).

## Cohérence d'une fonctionnalité nouvelle

Règle de travail (venue de `CLAUDE.md`, « Cohérence de l'interface », CMD1, 2026-12-20) : une fonctionnalité nouvelle
s'intègre à l'existant, jamais en « verrue » :
- mêmes composants, jetons et motifs Adwaita (barre d'en-tête, panneaux à onglets, bannières, toasts, popovers), même
  vocabulaire, mêmes raccourcis ;
- place dans un panneau ou un menu existant avant d'en créer un ;
- revue de cohérence visuelle avant la fusion (règle K-3 de `docs/design/spec.md`, vérifiée par UF-26 de
  `docs/engineering-principles.md` §5, à écrire en UX1-0) ;
- règles de ce document et leurs preuves exécutables (jetons Adwaita, accessibilité, cliquabilité, effort par tâche,
  parcours en machines à états) : `docs/engineering-principles.md` §5.

## Preuves

Ce qui, dans ces règles, se vérifie par une machine a sa preuve dans
[engineering-principles.md](engineering-principles.md) §5 (plan : `docs/plans/2026-11-09-ui-formal.md`).

## Références assumées

libadwaita / GNOME HIG (structure), typst.app (source ↔ aperçu), Figma (présence),
Google Docs (commentaires), Keynote (présentation).
