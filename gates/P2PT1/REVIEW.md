# P2PT1 — blind review before the freeze (Opus, 2026-12-02; standard tier, Gemini's quota spent)

Checklist: does the plan fix the test's wrong assumption without hiding a product defect; do the test hooks stay
test-only; does the arm still test what H-19 promises; can each criterion pass while the rule is broken; is the red
record a sound substitute; caps and G-1.

Verdict: the « other winner » outcome is legal (H-19, spec §8, constrains only the node's own outbound direct
connection); the old arm's assertion was vacuous there, not a product defect.

Findings (8, all applied; the plan's « Review » section gives each change):

1. High — a could still open the direct link as the DCUtR answerer: b's own rounds are removed at their cause (b's
   one-shot off and its puncher stubbed), and a's answer hook fails the scene if it ever fires.
2. High — the `-run` pattern never ran the arm (`testing` splits on top-level `|` only): rewritten.
3. Medium — the root cause was misattributed to H-15: b's call is cancelled by H-6 (a new circuit opens a new epoch,
   spec §8.6, protocol/directup newEpoch), then H-15 forbids a call while two circuits are held and H-4 spaces the next;
   the plan and the gate cite the rules that govern it.
4. Medium — the « late landing » meaning: applied in the form the rules allow (H-15 and H-6 make b's landing dial start
   after the duplicate closes): the scene asserts b's dial started after the close and after `b.Want(nil)` and
   registered while b held only the surviving circuit.
5. Medium — « a's stubs were reached » counted through the upgrader's own calls.
6. Medium — the seeded-jitter step dropped (it contradicted the plan's own set-aside and added a race): the production
   diff is the one `Options.directDial` seam.
7. Medium — name-only static checks replaced by behavioural assertions; the static guard only checks the seam is set
   from export_test.go.
8. Low-medium — a deterministic negative-control subtest gives a reproducible red; RED.md keeps the diagnosis with
   verbatim trace lines.
