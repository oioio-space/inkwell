# E2E3i — TestOB6CadenceIsForgottenWhenThePeerSettles drops a peer without revoking it (light tier, a test defect)

**Defect.** In CI4b's candidate run 46969130376 (job ci, the CI image, under load) the test failed at
`internal/transport/p2p/dial_test.go:304` (`Recv: context deadline exceeded`, 0.08 s real time under synctest).
Reproduced 16 of 300 runs at GOMAXPROCS=1 (0 at 2 and 4). **Cause** (traces in the session scratch `ob6b/`): b had
started a direct dial to a (its DCUtR call on the inbound circuit, `dcutr.go`) before `b.Drop(a)`; Drop cancels the
dial, yet the direct connection still lands 30–40 ms later, a sees it before it learns the relay circuit closed, so a
never becomes « not connected » and owes no PeerDown: the peer really is connected again. The product is right:
b's Admit is nil, a is still a member, and `Node.Drop` documents « revoke the peer in Options.Admit first, or it may
reconnect at once ». The test called a dropped-but-admitted peer « gone for good ».

**Rule (the test only).** As `TestWantStopsAndDrop` does, b's Admit refuses a, and the test sets that refusal just
before `b.Drop(a.Local())`; a late connection is then refused at b's gate. No product change, no longer wait.

**Proof (gate `gates/E2E3i.toml`).** The test text (a revoking Admit on b, set before the Drop); the test 300 times at
each of 1, 2 and 4 CPUs under -race with no failure; the full p2p package; lint; inventory.

**Residual.** Drop does not stop a dial already in flight; with revocation the gate refuses the late connection,
except perhaps one whose handshake was approved before the revocation — an unproven window, filed as DROP1.
