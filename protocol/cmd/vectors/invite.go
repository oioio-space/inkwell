// SPDX-License-Identifier: MPL-2.0

package main

// The lobby's decisions (spec §8.2.1-§8.2.4, block IV1, rules IV-1 to IV-8; model docs/protocol/tla/Invitation.tla).
// Written from the text of the spec, not from any implementation. Status proposed, scope transport (the lobby is
// served by the libp2p layer, never by the webview). Enforced from step 3: the reference is protocol/invite (Decide,
// NextAttempt), through the conformance decoders lobby_decide and lobby_retry; the cases are step 1's, unchanged.

// ldIn is the host's view of one lobby request at the moment it decides (decoder lobby_decide): the request's kind
// (hello, ask, redeem; answer: a waiting Ask that ends), whether the requester is a member (role > 0, §4.9), whether
// the host is visible, the ticket the secret names (outstanding, or none: unknown, used, cancelled, expired or of
// another project, §8.2), whether the Welcome with one more op fits (262 144 bytes), whether the Welcome of the
// current list fits (fits_now; fits implies fits_now; IV-2 for a member, review C1), the peer's waiting requests
// (none, same_peer, full), how a waiting Ask ended, whether the signature succeeds, the time since the request was
// read (or accepted), and the time since this peer's last Welcome (-1: none).
type ldIn struct {
	kind, ticket, waiting, end string
	member, visible, fits      bool
	fitsNow                    bool
	signOK                     bool
	elapsedMs, sinceWelcomeMs  int
}

// ld is a stranger's Redeem of an outstanding ticket, on a host not visible, that fits and signs: the case every
// other varies.
func ld() ldIn {
	return ldIn{kind: "redeem", ticket: "outstanding", waiting: "none", end: "none", fits: true, fitsNow: true, signOK: true, sinceWelcomeMs: -1}
}

// ldCase is one decision: the reply (hello, welcome, refused, wait: registered for a person's answer, none: no answer,
// the stream is reset), the reason of a refusal (§20.7), and its effects: an Add signed, the ticket consumed.
func ldCase(id, desc string, in ldIn, reply string, reason int, sign, consume bool) vector {
	return vector{
		ID: id, Status: "proposed", Enforce: "step-3", Desc: desc, Decoder: "lobby_decide", Verdict: "accept", Scope: "transport",
		Context: map[string]any{
			"kind": in.kind, "member": in.member, "visible": in.visible, "ticket": in.ticket, "fits": in.fits, "fits_now": in.fitsNow,
			"waiting": in.waiting, "end": in.end, "sign_ok": in.signOK, "elapsed_ms": in.elapsedMs,
			"since_welcome_ms": in.sinceWelcomeMs,
		},
		Expect: map[string]any{"reply": reply, "reason": reason, "sign": sign, "consume": consume},
	}
}

// lrCase is the joiner's next step after one attempt (decoder lobby_retry, rule IV-5): the request (redeem, ask), the
// attempt's result (welcome: verified; refused, with its reason; transport: reset, no answer or connection closed;
// invalid_reply: malformed or not verified), the attempts made and the time since the first send. Expect: done,
// retry after after_ms (the next attempt must start within the start budget: 30 s for Redeem, 150 s for Ask, from the
// first send), or stop with the outcome shown (closed, refused, invalid_reply). Each attempt sent then waits for its
// own deadline of the same value from its send; that wait is not a case here.
func lrCase(id, desc, request, result string, reason, attempts, elapsedMs int, action string, afterMs int, outcome string) vector {
	return vector{
		ID: id, Status: "proposed", Enforce: "step-3", Desc: desc, Decoder: "lobby_retry", Verdict: "accept", Scope: "transport",
		Context: map[string]any{"request": request, "result": result, "reason": reason, "attempts": attempts, "elapsed_ms": elapsedMs},
		Expect:  map[string]any{"action": action, "after_ms": afterMs, "outcome": outcome},
	}
}

func inviteVectors() []vector {
	with := func(f func(*ldIn)) ldIn { in := ld(); f(&in); return in }
	answer := func(end string, f func(*ldIn)) ldIn {
		return with(func(in *ldIn) { in.kind, in.ticket, in.visible, in.end = "answer", "none", true, end; f(in) })
	}
	return []vector{
		// IV-1: a Redeem admits only with an outstanding ticket, whatever the visibility; the ticket is consumed with the
		// signature.
		ldCase("lobby-redeem-stranger-outstanding", "IV-1 : un inconnu présente le secret d'un ticket en cours : l'ajout est signé, le ticket consommé, Welcome.",
			ld(), "welcome", 0, true, true),
		ldCase("lobby-redeem-stranger-no-ticket", "IV-1 : un inconnu présente un secret faux, utilisé, expiré ou d'un autre projet : Invalid, rien ne change.",
			with(func(in *ldIn) { in.ticket = "none" }), "refused", 1, false, false),
		ldCase("lobby-redeem-visible", "IV-1 : la visibilité ne change rien à un Redeem.",
			with(func(in *ldIn) { in.visible = true }), "welcome", 0, true, true),
		// IV-2: a member's request is answered by the Welcome and changes nothing (the NS8 retry).
		ldCase("lobby-redeem-member-ticket-used", "IV-2 : l'appareil admis par ce ticket redemande après la perte du Welcome : Welcome de la liste actuelle, rien de signé, aucun ticket touché (NS8).",
			with(func(in *ldIn) { in.member, in.ticket = true, "none" }), "welcome", 0, false, false),
		ldCase("lobby-redeem-member-ticket-outstanding", "IV-2 : un membre présente un ticket en cours : Welcome, rien de signé, le ticket a servi et est consommé (une invitation sert une fois).",
			with(func(in *ldIn) { in.member = true }), "welcome", 0, false, true),
		ldCase("lobby-ask-member-not-visible", "IV-2 : un membre redemande par Ask après la fin de la fenêtre : Welcome, rien de signé.",
			with(func(in *ldIn) { in.kind, in.member, in.ticket = "ask", true, "none" }), "welcome", 0, false, false),
		// IV-2 (review C1): a member's Welcome is bounded like any other; the rate (IV-8) comes first.
		ldCase("lobby-redeem-member-too-large", "IV-2 : la liste a dépassé 262 144 octets depuis l'admission : le membre qui redemande reçoit TooLarge, rien ne change.",
			with(func(in *ldIn) { in.member, in.ticket, in.fits, in.fitsNow = true, "none", false, false }), "refused", 5, false, false),
		ldCase("lobby-ask-member-too-large", "IV-2 : de même pour l'Ask d'un membre hors fenêtre : TooLarge.",
			with(func(in *ldIn) { in.kind, in.member, in.ticket, in.fits, in.fitsNow = "ask", true, "none", false, false }), "refused", 5, false, false),
		ldCase("lobby-answer-accept-member-too-large", "IV-2 : accepté, devenu membre entre-temps, la liste ne tient plus : TooLarge, rien de signé.",
			answer("accept", func(in *ldIn) { in.member, in.fits, in.fitsNow = true, false, false }), "refused", 5, false, false),
		ldCase("lobby-redeem-member-too-soon-too-large", "IV-8 avant IV-2 : un Welcome il y a 1 s et une liste trop grande : pas de réponse, le flux est réinitialisé.",
			with(func(in *ldIn) {
				in.member, in.ticket, in.fits, in.fitsNow, in.sinceWelcomeMs = true, "none", false, false, 1000
			}), "none", 0, false, false),
		// IV-3: in order, a refusal changes nothing; the decision is bounded in time.
		ldCase("lobby-redeem-too-large", "IV-3 : le Welcome avec un op de plus ne tiendrait pas : TooLarge, rien de signé, le ticket reste en cours.",
			with(func(in *ldIn) { in.fits = false }), "refused", 5, false, false),
		ldCase("lobby-redeem-sign-fails", "IV-3 : la signature (ou son écriture) échoue : Failed, le ticket reste en cours.",
			with(func(in *ldIn) { in.signOK = false }), "refused", 4, false, false),
		ldCase("lobby-redeem-slow-decision", "IV-3 : 10 s après la lecture, la décision n'a pas signé : elle ne signe plus, Failed, le ticket reste en cours.",
			with(func(in *ldIn) { in.elapsedMs = 10000 }), "refused", 4, false, false),
		ldCase("lobby-redeem-just-in-time", "IV-3 : 9,999 s après la lecture, la décision signe encore.",
			with(func(in *ldIn) { in.elapsedMs = 9999 }), "welcome", 0, true, true),
		ldCase("lobby-redeem-no-ticket-too-large", "IV-3 : l'ordre : le ticket est vérifié avant la taille : Invalid.",
			with(func(in *ldIn) { in.ticket, in.fits = "none", false }), "refused", 1, false, false),
		// IV-8: at most one Welcome per peer every 2 s.
		ldCase("lobby-redeem-member-welcome-too-soon", "IV-8 : un Welcome à ce pair il y a 1,999 s : pas de réponse, le flux est réinitialisé.",
			with(func(in *ldIn) { in.member, in.ticket, in.sinceWelcomeMs = true, "none", 1999 }), "none", 0, false, false),
		ldCase("lobby-redeem-member-welcome-after-2s", "IV-8 : un Welcome à ce pair il y a 2 s : Welcome.",
			with(func(in *ldIn) { in.member, in.ticket, in.sinceWelcomeMs = true, "none", 2000 }), "welcome", 0, false, false),
		// Hello and Ask of a stranger: served only while visible (unchanged).
		ldCase("lobby-hello-visible", "Hello pendant que l'hôte est visible : Hello.",
			with(func(in *ldIn) { in.kind, in.ticket, in.visible = "hello", "none", true }), "hello", 0, false, false),
		ldCase("lobby-hello-not-visible", "Hello quand l'hôte n'est pas visible : aucune réponse (un inconnu n'apprend rien).",
			with(func(in *ldIn) { in.kind, in.ticket = "hello", "none" }), "none", 0, false, false),
		ldCase("lobby-hello-member-not-visible", "IV-2 ne touche pas Hello : un membre qui dit Hello hors fenêtre n'a pas de réponse.",
			with(func(in *ldIn) { in.kind, in.ticket, in.member = "hello", "none", true }), "none", 0, false, false),
		ldCase("lobby-ask-stranger-visible", "Ask d'un inconnu pendant la fenêtre : la demande attend une personne.",
			with(func(in *ldIn) { in.kind, in.ticket, in.visible = "ask", "none", true }), "wait", 0, false, false),
		ldCase("lobby-ask-stranger-not-visible", "Ask d'un inconnu hors fenêtre : aucune réponse.",
			with(func(in *ldIn) { in.kind, in.ticket = "ask", "none" }), "none", 0, false, false),
		ldCase("lobby-ask-same-peer-waiting", "Ask d'un pair qui a déjà une demande en attente : Busy.",
			with(func(in *ldIn) { in.kind, in.ticket, in.visible, in.waiting = "ask", "none", true, "same_peer" }), "refused", 3, false, false),
		ldCase("lobby-ask-full", "Ask quand 8 demandes attendent : Busy.",
			with(func(in *ldIn) { in.kind, in.ticket, in.visible, in.waiting = "ask", "none", true, "full" }), "refused", 3, false, false),
		// IV-3 and IV-4: the end of a waiting Ask.
		ldCase("lobby-answer-accept", "Une personne accepte : l'ajout est signé, Welcome.",
			answer("accept", func(*ldIn) {}), "welcome", 0, true, false),
		ldCase("lobby-answer-accept-member", "IV-2 : accepté, mais l'appareil est devenu membre entre-temps : Welcome, rien de signé.",
			answer("accept", func(in *ldIn) { in.member = true }), "welcome", 0, false, false),
		ldCase("lobby-answer-accept-too-large", "IV-3 : accepté, mais le Welcome ne tiendrait pas : TooLarge, rien de signé.",
			answer("accept", func(in *ldIn) { in.fits = false }), "refused", 5, false, false),
		ldCase("lobby-answer-accept-sign-fails", "IV-3 : accepté, la signature échoue : Failed.",
			answer("accept", func(in *ldIn) { in.signOK = false }), "refused", 4, false, false),
		ldCase("lobby-answer-accept-slow", "IV-3 : accepté, 10 s sans signer : Failed, rien de signé.",
			answer("accept", func(in *ldIn) { in.elapsedMs = 10000 }), "refused", 4, false, false),
		ldCase("lobby-answer-decline", "Une personne refuse : Declined.",
			answer("decline", func(*ldIn) {}), "refused", 2, false, false),
		ldCase("lobby-answer-timeout", "IV-4 : personne n'a répondu en T_ask (120 s) : Declined.",
			answer("timeout", func(*ldIn) {}), "refused", 2, false, false),
		ldCase("lobby-answer-window", "IV-4 : la fenêtre « visible » finit, d'elle-même ou fermée : Declined pour chaque demande en attente.",
			answer("window", func(in *ldIn) { in.visible = false }), "refused", 2, false, false),
		ldCase("lobby-answer-stream", "IV-4 : le flux de la demande a fini : elle est retirée, sans réponse, rien de signé.",
			answer("stream", func(*ldIn) {}), "none", 0, false, false),

		// IV-5: the joiner's retry.
		lrCase("lobby-retry-redeem-first-loss", "IV-5 : premier essai perdu en route : nouvel essai après 2 s.",
			"redeem", "transport", 0, 1, 300, "retry", 2000, ""),
		lrCase("lobby-retry-redeem-second-loss", "IV-5 : deuxième essai perdu : nouvel essai après 4 s.",
			"redeem", "transport", 0, 2, 2500, "retry", 4000, ""),
		lrCase("lobby-retry-redeem-third-loss", "IV-5 : troisième essai perdu à 7 s : nouvel essai après 8 s (15 s < 30 s).",
			"redeem", "transport", 0, 3, 7000, "retry", 8000, ""),
		lrCase("lobby-retry-redeem-fourth-loss", "IV-5 : quatre essais faits : arrêt, « connexion perdue ».",
			"redeem", "transport", 0, 4, 15500, "stop", 0, "closed"),
		lrCase("lobby-retry-redeem-deadline", "IV-5 : le nouvel essai partirait à 30 s, hors du budget de départ de 30 s : arrêt.",
			"redeem", "transport", 0, 2, 26000, "stop", 0, "closed"),
		lrCase("lobby-retry-redeem-deadline-edge", "IV-5 : 25,999 s + 4 s < 30 s, dans le budget de départ : nouvel essai.",
			"redeem", "transport", 0, 2, 25999, "retry", 4000, ""),
		lrCase("lobby-retry-redeem-refused", "IV-5 : un refus finit la demande, sans nouvel essai.",
			"redeem", "refused", 1, 2, 2500, "stop", 0, "refused"),
		lrCase("lobby-retry-redeem-welcome", "Welcome vérifié : la demande est finie.",
			"redeem", "welcome", 0, 2, 2500, "done", 0, ""),
		lrCase("lobby-retry-redeem-invalid-reply", "IV-5 : une réponse mal formée ou qui ne se vérifie pas finit la demande, sans nouvel essai.",
			"redeem", "invalid_reply", 0, 1, 300, "stop", 0, "invalid_reply"),
		lrCase("lobby-retry-ask-loss-after-wait", "IV-5 : Ask perdu après 125 s d'attente : nouvel essai après 2 s (budget de départ 150 s).",
			"ask", "transport", 0, 1, 125000, "retry", 2000, ""),
		lrCase("lobby-retry-ask-deadline", "IV-5 : Ask perdu à 148 s : 148 + 2 = 150 s, hors du budget de départ : arrêt.",
			"ask", "transport", 0, 1, 148000, "stop", 0, "closed"),
		lrCase("lobby-retry-ask-declined", "Declined finit la demande, sans nouvel essai.",
			"ask", "refused", 2, 1, 120050, "stop", 0, "refused"),
	}
}
