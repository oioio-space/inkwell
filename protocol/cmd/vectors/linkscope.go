// SPDX-License-Identifier: MPL-2.0

package main

// The scope of a proven connection (spec §8.8.10 as proposed; block PQ1d2c5): a scoped stream runs only on a
// connection proven under the key now expected. Each vector is one script for one peer identity P (the keys: S is the
// honest device that holds P's identity, Q the adversary that forges P's Ed25519 identity and proves its own ML-DSA key),
// every step carrying the verdict the rule gives. Written from the proposed text, not from any implementation; the
// refused orders R1-R10 are the counterexamples of the model's mutants (docs/protocol/tla/LinkEligibility.tla).
// Proposed, scope transport (the gates are the transport's), enforced from step 3.

func lsConnect(conn, end, path string) event {
	return event{"op": "connect", "conn": conn, "end": end, "path": path}
}

func lsProofEnd(conn, expect string) event {
	return event{"op": "proof_end", "conn": conn, "expect": expect}
}

// lsChange sets the expectation to (bound, pin); closed, if not nil, is the connections the step closes.
func lsChange(bound, pin string, closed []string) event {
	e := event{"op": "change", "bound": bound, "pin": pin}
	if closed != nil {
		e["expect_closed"] = closed
	}
	return e
}

func lsOpen(conn, stream, kind, dir, expect string) event {
	return event{"op": "open", "conn": conn, "stream": stream, "kind": kind, "dir": dir, "expect": expect}
}

// lsServe serves the held stream s1 of conn (the only one a script holds at a time).
func lsServe(conn, expect string) event {
	return event{"op": "serve", "conn": conn, "stream": "s1", "expect": expect}
}

func lsAttempt(conn, expect string) event {
	return event{"op": "attempt", "conn": conn, "expect": expect}
}

func lsLose(conn string) event { return event{"op": "lose", "conn": conn} }

func lsDials(n int) event { return event{"op": "dials", "expect": n} }

// noKey is the "no key" of a change; shut is the empty list of connections a change closes.
const noKey = "none"

var shut = []string{}

func linkScopeVectors() []vector {
	v := func(id, desc string, events ...event) vector {
		return vector{ID: id, Status: "proposed", Enforce: hybridEnforce, Scope: "transport", Decoder: "link_scope", Verdict: "accept", Desc: desc, Events: events}
	}
	return []vector{
		v("ls-existing-key-dial", "A1. P est déjà membre sous la clé de S : la connexion de S est prouvée sous cette clé et reçoit la session (R-E1).",
			lsChange("S", noKey, nil), lsConnect("c1", "S", "direct"), lsProofEnd("c1", "proven"), lsAttempt("c1", "open")),
		v("ls-admitted-while-connected", "A2. S connecté comme inconnu, son ouverture dépensée (refusée : pas membre) ; l'admission garde sa connexion, sans nouvelle preuve, et lui offre aussitôt la session (R-E3 garder, R-E4).",
			lsConnect("c1", "S", "direct"), lsProofEnd("c1", "proven"), lsAttempt("c1", "refused"),
			lsChange("S", noKey, shut), lsAttempt("c1", "open")),
		v("ls-pre-pin-host-kept", "A3. La connexion à l'hôte, ouverte avant l'épingle de son ticket, porte la demande de salon : l'épingle la garde (sa clé prouvée est l'épingle), la seconde demande (Redeem) part sur elle, aucune connexion nouvelle (R-E3 garder).",
			lsConnect("c1", "S", "direct"), lsProofEnd("c1", "proven"), lsOpen("c1", "s1", "lobby", "out", "open"),
			lsChange(noKey, "S", shut), lsOpen("c1", "s2", "lobby", "out", "open"), lsDials(0)),
		v("ls-held-served-after-proof", "A4. Un flux de projet que S ouvre pendant la preuve est tenu, non lu, puis servi une fois la preuve faite, sous l'attente du moment (R-E2).",
			lsChange("S", noKey, nil), lsConnect("c1", "S", "direct"), lsOpen("c1", "s1", "project", "in", "held"),
			lsProofEnd("c1", "proven"), lsServe("c1", "open")),
		v("ls-reconnect-proves", "A5. Une connexion perdue puis refaite par un circuit se prouve elle-même : son flux tenu est servi après sa propre preuve (R-E5).",
			lsChange("S", noKey, nil), lsConnect("c1", "S", "direct"), lsProofEnd("c1", "proven"), lsAttempt("c1", "open"), lsLose("c1"),
			lsConnect("c2", "S", "circuit"), lsOpen("c2", "s1", "project", "in", "held"), lsProofEnd("c2", "proven"), lsServe("c2", "open")),
		v("ls-both-expectations", "A6. P est membre sous la clé de S et l'hôte épinglé sous la même clé : la connexion de S les satisfait toutes deux (§8.8.3 règle 3, les deux).",
			lsChange("S", "S", nil), lsConnect("c1", "S", "direct"), lsProofEnd("c1", "proven"), lsOpen("c1", "s1", "lobby", "out", "open"), lsAttempt("c1", "open")),
		v("ls-readmitted-other-key", "A7. P retiré (ses connexions sont fermées), puis admis de nouveau sous une autre clé : la liste, non le lien, dit qui est P ; la connexion nouvelle de cette clé est prouvée et servie (R-E3, K-2).",
			lsChange("S", noKey, nil), lsConnect("c1", "S", "direct"), lsProofEnd("c1", "proven"),
			lsChange(noKey, noKey, []string{"c1"}), lsChange("Q", noKey, nil), lsConnect("c2", "Q", "direct"), lsProofEnd("c2", "proven"), lsAttempt("c2", "open")),
		v("ls-two-links-same-key", "A8. Deux connexions prouvées sous la même clé (un circuit et sa montée en direct) : un changement que leur clé satisfait les garde toutes deux, un changement qu'elle ne satisfait plus les ferme toutes deux dans le même pas (R-E3 sur toute connexion de P, R-E5).",
			lsChange("S", noKey, nil), lsConnect("c1", "S", "circuit"), lsProofEnd("c1", "proven"), lsAttempt("c1", "open"),
			lsConnect("c2", "S", "direct"), lsProofEnd("c2", "proven"), lsOpen("c1", "s1", "project", "in", "open"), lsOpen("c2", "s2", "project", "in", "open"),
			lsChange("S", "S", shut), lsChange("Q", noKey, []string{"c1", "c2"})),
		v("ls-probe-key-not-membership", "A9. La sonde de lien n'est pas un flux de projet : elle passe la comparaison de clé, non la condition de membre. Un inconnu dont la clé est prouvée la fait tourner ; sur une connexion dont la clé n'est pas celle de l'épingle, elle est refusée.",
			lsConnect("c1", "S", "direct"), lsProofEnd("c1", "proven"), lsOpen("c1", "s1", "probe", "in", "open"),
			lsConnect("c2", "Q", "circuit"), lsChange(noKey, "S", shut), lsProofEnd("c2", "any"), lsOpen("c2", "s2", "probe", "in", "refused"), lsOpen("c1", "s3", "probe", "in", "open")),
		v("ls-pre-pin-impostor", "R1. La connexion de l'adversaire sous l'identité de l'hôte, prouvée avant l'épingle, porte la demande de salon d'un inconnu ; l'épingle la ferme dans le même pas, et rien n'y passe plus (R-E3, R-E1 ; mutant M1).",
			lsConnect("c1", "Q", "circuit"), lsProofEnd("c1", "proven"), lsOpen("c1", "s1", "lobby", "out", "open"),
			lsChange(noKey, "S", []string{"c1"}), lsOpen("c1", "s2", "lobby", "out", "refused")),
		v("ls-stranger-then-admitted-impostor", "R1b. Côté hôte : l'adversaire, connecté comme inconnu avec un flux de salon, est fermé par l'admission de P sous la clé de S ; la session n'y est pas due (R-E3 ; mutant M1).",
			lsConnect("c1", "Q", "circuit"), lsProofEnd("c1", "proven"), lsOpen("c1", "s1", "lobby", "in", "open"),
			lsChange("S", noKey, []string{"c1"}), lsAttempt("c1", "none")),
		v("ls-circuit-own-key", "R2. S en direct et l'adversaire par un circuit, tous deux prouvés quand P est inconnu : l'admission ferme le circuit seul, et rien de projet n'y passe (R-E1, la clé du flux lui-même ; mutant M2).",
			lsConnect("c1", "S", "direct"), lsProofEnd("c1", "proven"), lsConnect("c2", "Q", "circuit"), lsProofEnd("c2", "proven"),
			lsChange("S", noKey, []string{"c2"}), lsAttempt("c1", "open"), lsOpen("c2", "s1", "project", "in", "refused")),
		v("ls-stale-proof-held", "R3. Un flux tenu pendant la preuve de l'adversaire, l'admission de P sous la clé de S avant la fin de la preuve : au service, le flux est jugé sous l'attente du moment et refusé (R-E2 ; mutant M3).",
			lsConnect("c1", "Q", "circuit"), lsOpen("c1", "s1", "project", "in", "held"), lsChange("S", noKey, shut),
			lsProofEnd("c1", "any"), lsServe("c1", "refused")),
		v("ls-reconnect-no-inherit", "R4. S prouvé puis perdu ; l'adversaire se connecte ensuite sous l'identité de P : il ne reprend aucune preuve, sa preuve échoue, son flux tenu est refusé (R-E5 ; mutant M4).",
			lsChange("S", noKey, nil), lsConnect("c1", "S", "direct"), lsProofEnd("c1", "proven"), lsLose("c1"),
			lsConnect("c2", "Q", "direct"), lsOpen("c2", "s1", "project", "in", "held"), lsProofEnd("c2", "closed"), lsServe("c2", "refused")),
		v("ls-peerid-not-enough", "R5. P membre sous la clé de S : une connexion qui prouve une autre clé est fermée à sa preuve, quel que soit son PeerID (R-E1, §8.8.3 règle 3 ; mutant M5).",
			lsChange("S", noKey, nil), lsConnect("c1", "Q", "direct"), lsProofEnd("c1", "closed"), lsOpen("c1", "s1", "project", "in", "refused")),
		v("ls-admission-owes-opening", "R6. S connecté comme inconnu, son ouverture refusée (pas membre) : l'admission doit lui rendre une ouverture due, sans attendre un événement de connexion déjà dépensé (R-E4 ; mutant M6).",
			lsConnect("c1", "S", "direct"), lsProofEnd("c1", "proven"), lsAttempt("c1", "refused"), lsChange("S", noKey, shut), lsAttempt("c1", "open")),
		v("ls-pre-pin-no-redial-needed", "R7. L'épingle de la clé de S, posée alors que la connexion de S existe : elle est gardée, la demande y part, et aucune connexion nouvelle n'est composée (R-E3 garder ; mutant M7, la reprise à la lettre).",
			lsConnect("c1", "S", "direct"), lsProofEnd("c1", "proven"), lsChange(noKey, "S", shut), lsOpen("c1", "s1", "lobby", "out", "open"), lsDials(0)),
		v("ls-rebind-closes", "R8. P admis sous la clé de S, puis sous celle de Q : la connexion prouvée sous l'ancienne clé est fermée ; une connexion nouvelle de S est fermée à sa preuve (R-E3, règle 3).",
			lsChange("S", noKey, nil), lsConnect("c1", "S", "direct"), lsProofEnd("c1", "proven"), lsAttempt("c1", "open"),
			lsChange("Q", noKey, []string{"c1"}), lsConnect("c2", "S", "direct"), lsProofEnd("c2", "closed")),
		v("ls-relay-server-carries-nothing", "R9. Une connexion vers un relais configuré, dont le PeerID est celui de P, ne demande aucune preuve et ne porte aucun flux de portée, quel que soit le statut de P (R-E6 ; mutant M15).",
			lsConnect("r1", "S", "relay-server"), lsOpen("r1", "s1", "lobby", "in", "refused"), lsChange("S", noKey, shut), lsOpen("r1", "s2", "project", "in", "refused")),
		v("ls-pin-conflicts-bound", "R10. P membre sous la clé de S, une épingle d'une autre clé : la connexion de S ne satisfait pas les deux, elle est fermée (règle 3, les deux ; une des deux attentes seulement comparée).",
			lsChange("S", noKey, nil), lsConnect("c1", "S", "direct"), lsProofEnd("c1", "proven"), lsAttempt("c1", "open"), lsChange("S", "Q", []string{"c1"})),
	}
}
