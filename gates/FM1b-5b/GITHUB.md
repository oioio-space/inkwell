# FM1b-5b — GitHub candidate run

run: 49712775063

Dispatched by `scripts/candidate.sh fm1b-5-2 641a6cd` on branch candidate/fm1b-5-2, head 641a6cd: the FM1b-5 block
commit 75f3384 (BN-12, BN-13, BN-14 and BN-11's re-judgement; gates FM1b-5a and FM1b-5a2 green on it) plus the
netsim harness fix. Run 49704271490 on candidate/fm1b-5-1 (75f3384) was green, but the gate's own netsim criterion
then failed on the harness clock: Alice's absence and the publication, read with the 1 ms `Date.now()`, shared a
millisecond, so `aliceGoneMs < publishMs` was false although the harness orders them; 641a6cd reads them on
`performance.now()`, which changes the tested tree, hence this run.

An earlier run of the same commit, 49698038233 on candidate/fm1b5-1, is not this gate's evidence: its branch did not
carry the gate's prefix (`candidate/fm1b-5`, the integrator's slip). It also had two flaky e2e tests, N29 and UX-L3-6;
measured unrelated to the block (10 interleaved runs each on main 1c0c491 and 75f3384, Chromium: N29 median 1439 ms
against 1437 ms, UX-L3-6 2744 ms against 2534 ms; the same bridge traffic while typing; nothing FM1b-5 adds runs on a
keystroke or a compile). The traces show an input dropped by a WebKit page still starting (Ctrl+Space giving no
tooltip; a Shift+click on the problems counter while `openPanel` finds no panel yet and does nothing), filed as
E2E4d in PROGRESS.md.
