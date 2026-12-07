#!/usr/bin/env python3
"""Surface check of PQ1d2c2b « classical removed » (docs/plans/2026-12-07-pq1d2c-switch.md, inventory table).

The application has one member-list format. This lists every symbol, protocol id, vector decoder and text of the classical
formats (op version 1/2, attestation version 1, ticket « inkwell1: », lobby 1.0.0, Ed25519-only signer) that is still
present, and exits 1 if there is any. Tests of refusal and the fixtures of protocol/testdata/legacy are not production and
are not scanned, except where a rule says so. Every rule names what replaces or refuses the thing.
"""
import json
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent


def files(globs, tests=False):
    out = []
    for g in globs:
        for p in sorted(ROOT.glob(g)):
            if not p.is_file() or "node_modules" in p.parts or ".task" in p.parts:
                continue
            if not tests and (p.name.endswith("_test.go") or ".test." in p.name):
                continue
            out.append(p)
    return out


GO_ALL = ["cmd/**/*.go", "internal/**/*.go", "protocol/**/*.go", "*.go"]
# (id, globs, regex, tests too, what replaces or refuses it)
RULES = [
    ("T1", ["protocol/trust/*.go"], r"func New\(id ProjectID\)|func Genesis\(|func NewAttestation\(", False, "NewV3, GenesisV3, NewAttestationV2 are the only constructors"),
    ("T2", ["protocol/trust/*.go"], r"\bErrClassical\b|func \(l \*List\) checkMix|\bopVersion\b|\bhybrid +bool", False, "no mix to refuse: a version other than 3 is malformed by Decode"),
    ("T3", ["protocol/trust/*.go"], r"type Signer interface", False, "CompositeSigner is the only signer"),
    ("T4", ["internal/trust/*.go"], r"var (New|Genesis|NewAttestation|ErrClassical|Signer) |IsHybridGenesis|func Hybrid\(|type Signer ", False, "forwards of the hybrid constructors only"),
    ("I1", ["protocol/invite/*.go"], r"func ParseText\(|func \(t Ticket\) Text\(|ErrOldTicket|textPrefix\b|func DecodeRequest\(", False, "ParseTextV2 only; a v1 text is malformed"),
    ("I2", GO_ALL, r"inkwell1:", False, "tickets are « inkwell2: » only"),
    ("I3", ["internal/invite/*.go"], r"AnyTicket|func \(h \*Host\) Serve\(|func \(j Joiner\) (verify|exchange)\(|\bLobby +Lobby\b|type Lobby interface|\bhybrid +bool|func \(h \*Host\) Hybrid\(", False, "one ticket, ServeV2 only, the joiner's Caller only"),
    ("P1", GO_ALL, r"\bLobbyV1\b|\bProtocolLobby\b|HandleLobby\(|AskLobby|/inkwell/lobby/1\.0\.0", False, "/inkwell/lobby/2.0.0 is the only lobby"),
    ("A1", GO_ALL, r"trust\.Hybrid\(|trust\.IsHybridGenesis|trust\.New\(|trust\.Genesis\(|trust\.NewAttestation\(", False, "no list kind to ask: every list is hybrid"),
    ("A2", GO_ALL, r"startClassicalRuntime|startWithGenesis", True, "fixtures create hybrid projects only"),
    ("C1", ["protocol/conformance/*.go", "frontend/packages/protocol/reference.ts"], r'"(lobby_request|lobby_reply|ticket_text|attestation|attestation\+verify|trust_op|trust_op\+apply)"', False, "decoders of the one format only"),
    ("V1", ["protocol/vectors/lobby.json", "protocol/vectors/attest.json"], r"\A", False, "files retire; refusal cases live in hybrid.json (op-v1-refused) and attest_v2.json"),
    ("V2", ["protocol/vectors/*.json"], r'"decoder": *"(lobby_request|lobby_reply|ticket_text|attestation|attestation\+verify|trust_op|trust_op\+apply)"', False, "retired decoders"),
    ("M1", ["docs/protocol/tla/*.tla", "docs/protocol/tla/*.cfg"], r"lobby/1\.0\.0", False, "the invitation model runs on 2.0.0"),
    ("S1", ["docs/protocol/spec.md"], r"^/inkwell/lobby/1\.0\.0|^### (4\.1 Op de membre, version 1|4\.2 Op de membre, version 2|4\.3 Attestation, version 1|8\.2 .*lobby/1\.0\.0)|^(?!.*refus).*inkwell1:", False, "one format in the spec: the sections of op v1/v2, attestation v1 and lobby 1.0.0, and the ticket v1 text, are removed (a refusal sentence may name them)"),
]


def main():
    bad = 0
    for rid, globs, rx, tests, why in RULES:
        rex = re.compile(rx, re.M)
        hits = []
        for p in files(globs, tests):
            text = p.read_text(errors="replace")
            for m in rex.finditer(text):
                hits.append(f"{p.relative_to(ROOT)}:{text.count(chr(10), 0, m.start()) + 1}")
        if hits:
            bad += len(hits)
            print(f"{rid}: {len(hits)} classical occurrence(s), {why}: {', '.join(hits[:6])}{' …' if len(hits) > 6 else ''}")
    # the protocol surface of the vectors lists no classical decoder at all
    for p in files(["protocol/vectors/*.json"]):
        try:
            json.loads(p.read_text())
        except ValueError:
            print(f"{p}: not JSON")
            bad += 1
    if bad:
        print(f"classical_gone: {bad} occurrence(s) left")
        return 1
    print("classical_gone: no classical symbol left")
    return 0


if __name__ == "__main__":
    sys.exit(main())
