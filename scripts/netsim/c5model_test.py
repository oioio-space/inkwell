"""Tests of scripts/netsim/c5model.py, the statistical specification of NI-1 clause C5
(docs/plans/2026-11-09-c5-sound.md) and of the quality levels of spec §8.5.5 step 6 (ADR 0036,
« Levels »). Each test names the rule it proves.

The rule tests are simulations with fixed seeds, so they are deterministic. A bound on a
probability is the exact one-sided 95 % Clopper-Pearson bound: 0 failures in 3000 runs bounds
the false-failure rate by 1e-3, and 3000 rejections out of 3000 bound the power from below by
0.999. Run: ./scripts/heavy.sh timeout 600 python3 -m unittest scripts/netsim/c5model_test.py
"""

import dataclasses
import datetime
import functools
import io
import json
import math
import os
import pathlib
import random
import re
import statistics
import sys
import tempfile
import unittest
from contextlib import redirect_stdout
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import c5model as m  # noqa: E402

SPIKE_SEED = 158  # a run of Transition.PLAN with one step outside the tolerance without the lag term
RUNS = 3000  # the fewest runs for which 0 / RUNS bounds a rate by 1e-3 (95 %)
DESIGN_RATE = 60.0  # packets/s of the accuracy findings (the C5 rule runs at m.DESIGN_RATE, plan section 5)
LIMITS_GO = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "protocol", "limits.go")
VECTORS = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "protocol", "vectors", "linkprobe.json")
# A real trace pair written by quic-go v0.64.1 on loopback (block NC2): 55 packets client -> server, all received.
QLOG = pathlib.Path(__file__).resolve().parent / "testdata" / "qlog"
ODCID = "99c2d9ed3856a8813d75d9"


def model_input(seeds=(0, 1)) -> dict:
    """A verdict input (netsim.spec.ts's format) from one model run per direction: the qdisc counters with the
    per-packet end-to-end series, every sampler step, a figure step just before each (block NC1) and one
    connection record per direction (block NC2). A fresh copy at each call."""
    return json.loads(_model_input(tuple(seeds)))


@functools.cache
def _model_input(seeds) -> str:
    data = {"counters": {}, "steps": [], "figures": [], "e2e_conn": {}}
    for i, d in zip(seeds, ("AB", "BA")):
        tr_ = m.trace(m.design_traffic(), random.Random(i), detect=False)
        shown = m.levels_of(tr_)
        data["counters"][d] = [{"t": sec, "hops": [{"sent": a, "dropped": b} for a, b in hops],
                                "e2e": {"sent": s, "lost": lost}}
                               for (sec, hops), (s, lost) in zip(tr_.counters, tr_.e2e)]
        data["e2e_conn"][d] = {"conn": f"model-{d}", "others": {}, "unmatched": 0, "min_owd_ms": 0.1,
                               "settled": None, "horizon_s": m.HORIZON_S}
        for k, (t, figs, _, label, *_) in enumerate(tr_.steps):
            lp = 0xFFFF if math.isnan(figs["honest"]) else round(figs["honest"] * 1000)
            data["steps"].append({"t": t, "phase": label, "dir": d, "quality": shown[k], "lossPermille": lp})
            if lp != 0xFFFF:  # the model's prober computes one figure per step, just before it
                data["figures"].append({"t": t - 0.01, "dir": d, "lossPermille": lp})
    return json.dumps(data)


def run_verdict(data) -> tuple[int, dict]:
    """`c5model.py verdict` on data: (exit status, its JSON output)."""
    stdin, out = sys.stdin, io.StringIO()
    sys.stdin = io.StringIO(json.dumps(data))
    try:
        with redirect_stdout(out):
            code = m.main(["verdict"])
    finally:
        sys.stdin = stdin
    return code, json.loads(out.getvalue())


def load_fixture(name):
    """(header, events) of a qlog fixture under QLOG."""
    recs = [r for r in (QLOG / name).read_bytes().split(b"\x1e") if r.strip()]
    return json.loads(recs[0]), [json.loads(r) for r in recs[1:]]


def qlog_blob(head, events) -> bytes:
    return b"".join(b"\x1e" + json.dumps(x).encode() + b"\n" for x in [head, *events])


class Netem(unittest.TestCase):
    """Plan section 3.1: the model is netem's own per-packet semantics."""

    def test_gemodel_stationary_loss(self):
        """Gilbert-Elliott drops at pi_B * (1-h) + pi_G * (1-k), times (1 - dup) (sch_netem.c:
        a duplicated packet that loses its loss draw still leaves once)."""
        prof = m.PROFILES["wifi"]
        n = 300_000
        _, arrivals, dropped = m.netem_hop([(i * 1e-3, -1) for i in range(n)], prof, random.Random(1), 0, n)
        originals = n
        rate = dropped / originals
        want = prof.ge.loss() * (1 - prof.dup)
        # Losses cluster in bad-state bursts: the variance is about 3 times the binomial one.
        sd = math.sqrt(3.1 * want / originals)
        self.assertLess(abs(rate - want), 4 * sd, (rate, want))
        self.assertAlmostEqual(prof.ge.loss(), 0.01 / 0.31 * 0.5 + 0.30 / 0.31 * 0.001, places=12)
        self.assertGreater(arrivals, originals)  # duplicates go through the qdisc again

    def test_loss_draw_uses_state_before_transition(self):
        """loss_gilb_ell: the transition draw comes first, but the loss probability is that of the
        state the packet found. With p = 1, good loss 0, bad loss 1, packets alternate."""
        prof = m.Netem(0.0, ge=m.GE(1.0, 1.0, 1.0, 0.0))
        rng = random.Random(2)
        rng.random = lambda it=iter([0.9] + [0.5] * 100): next(it)  # start GOOD, then any draw < 1
        out, _, dropped = m.netem_hop([(i, i) for i in range(6)], prof, rng, 0, 10)
        self.assertEqual(sorted(tag for _, tag, _ in out), [0, 2, 4])
        self.assertEqual(dropped, 3)

    def test_jitter_reorders_and_reorder_sends_at_once(self):
        """tfifo sorts by time_to_send, so a normal jitter reorders; `reorder 80%` sends 80 % of
        packets at once (tc sets gap 1)."""
        rng = random.Random(3)
        sent = [(i * 0.002, i) for i in range(5000)]
        out, _, _ = m.netem_hop(sent, m.PROFILES["wifi-clean"], rng, 0, 100)
        order = [tag for _, tag, _ in sorted(out)]
        self.assertGreater(sum(a > b for a, b in zip(order, order[1:])), 100)
        out, _, _ = m.netem_hop(sent, m.PROFILES["wifi-reorder-deep"], rng, 0, 100)
        at_once = sum(1 for (t, tag, _) in out if t == sent[tag][0])
        self.assertAlmostEqual(at_once / len(out), 0.80, delta=0.03)


class Detector(unittest.TestCase):
    """Plan section 2: quic-go v0.64.1 declares losses on reordering (RFC 9002 section 6.1)."""

    def setUp(self):
        self.prof = m.Netem(0.010)  # fixed 10 ms per hop: no reordering of ACKs

    def run_detector(self, arrivals, adapted):
        sends = [i * 0.005 for i in range(len(arrivals))]
        det = m.QuicLossDetector(self.prof, random.Random(4), adapted=adapted)
        return det.run(sends, arrivals, [True] * len(sends), -1, 100)

    def test_in_order_path_declares_nothing(self):
        sends = [i * 0.005 for i in range(400)]
        self.assertEqual(self.run_detector([t + 0.02 for t in sends], adapted=False), 0)

    def test_one_late_packet_is_a_spurious_declaration(self):
        """A packet 200 ms late behind faster ones exceeds 9/8 RTT: declared lost, then ACKed."""
        sends = [i * 0.005 for i in range(400)]
        arrivals = [t + 0.02 for t in sends]
        arrivals[200] += 0.2
        self.assertEqual(self.run_detector(arrivals, adapted=False), 1)

    def test_adaptation_lowers_but_does_not_end_spurious_losses(self):
        """After spurious losses quic-go waits up to 2 RTT; the first P4 (a fifth held 60 ms) still
        exceeds it."""
        m.PHASES["P4D"] = "wifi-reorder-deep"
        tr = m.Traffic(rate=DESIGN_RATE)
        rng = random.Random(5)
        ws = [m.loss_window("P4D", tr, rng, detect=True) for _ in range(20)]
        rates = [w.spurious / w.sent for w in ws]
        self.assertGreater(min(rates), 0.03, rates)  # above the 2.5 % that turns good into fair


class Levels(unittest.TestCase):
    """Spec §8.5.5 step 6: the level, its boundaries and its hysteresis."""

    def test_bands_are_the_protocol_constants(self):
        """One set of numbers: the model's bands are protocol/limits.go's (permille, durations)."""
        with open(LIMITS_GO, encoding="utf-8") as f:
            src = f.read()

        def const(name):
            v = re.search(rf"^\s*{name}\s*=\s*(\d+)(?:\s*\*\s*time\.(Millisecond|Second))?", src, re.M)
            self.assertIsNotNone(v, name)
            n, unit = int(v.group(1)), v.group(2)
            return n / 1000 if unit in (None, "Millisecond") else float(n)

        for b, kind in zip(m.LEVELS.loss, ("Fair", "Poor")):
            self.assertEqual((b.down, b.mid, b.up), tuple(const(f"LinkProbeLoss{kind}{s}") for s in ("Down", "", "Up")))
        for b, kind in zip(m.LEVELS.rtt, ("Fair", "Poor")):
            self.assertEqual((b.down, b.mid, b.up), tuple(const(f"LinkProbeRTT{kind}{s}") for s in ("Down", "", "Up")))

    def test_step_boundaries(self):
        """The same table as protocol/linkprobe TestStepBoundaries, in fractions."""
        b = m.LEVELS.loss
        cases = [(m.UNKNOWN, 0.009, m.GOOD), (m.UNKNOWN, 0.010, m.FAIR), (m.UNKNOWN, 0.100, m.POOR),
                 (m.GOOD, 0.024, m.GOOD), (m.GOOD, 0.025, m.FAIR), (m.GOOD, 0.150, m.POOR),
                 (m.FAIR, 0.005, m.FAIR), (m.FAIR, 0.004, m.GOOD), (m.FAIR, 0.150, m.POOR),
                 (m.POOR, 0.050, m.POOR), (m.POOR, 0.049, m.FAIR), (m.POOR, 0.004, m.GOOD)]
        for prev, x, want in cases:
            self.assertEqual(m.step(prev, x, b), want, (prev, x))

    def test_hysteresis_keeps_a_boundary_link_steady(self):
        """ADR 0036, « Levels »: a steady link whose loss sits exactly at 1 % changes level about
        twice an hour at 60 packets/s with the chosen bands (4 h: 1.75/h), hundreds of times
        without hysteresis."""
        chosen = m.steady_changes(0.01, DESIGN_RATE, 1.0, m.LEVELS, 17)
        flat = m.steady_changes(0.01, DESIGN_RATE, 1.0, m.no_hysteresis(m.LEVELS), 17)
        self.assertLessEqual(chosen, 6.0)
        self.assertGreater(flat, 100.0)

    def test_classifier_keeps_short_unknown_spells(self):
        """Review 4, F4: the hysteresis survives an unknown spell of at most W, not a longer one."""
        c = m.Classifier()
        self.assertEqual(c.update(0.02, now=0), m.FAIR)  # from unknown: against the midpoint
        self.assertEqual(c.update(0.006, now=1), m.FAIR)  # inside the band: kept
        self.assertEqual(c.update(math.nan, now=2), m.UNKNOWN)
        self.assertEqual(c.update(0.006, now=31), m.FAIR)  # 30 s after the last known figure: kept
        self.assertEqual(c.update(math.nan, now=32), m.UNKNOWN)
        self.assertEqual(c.update(0.006, now=62), m.GOOD)  # 31 s: forgotten, the midpoint again
        self.assertEqual(c.update(0.0, rtt=0.7, now=63), m.FAIR)  # the worse of loss and round trip


class Rule(unittest.TestCase):
    """Plan section 4: the classification rule and its application to measured values."""

    def test_level_must_follow_the_figures(self):
        """R1 (review 4): the level of every step is the one spec §8.5.5 step 6 gives for the figures
        shown, so a level that never falls back is caught at the first figure under 0.5 %."""
        rows = [("P3", "AB", t, lv, fig, 0, math.nan, math.nan)
                for t, lv, fig in ((15, m.FAIR, 0.02), (16, m.FAIR, 0.006), (17, m.FAIR, 0.004))]
        ok, why = m.judge_run(m.RULE, rows)
        self.assertFalse(ok)
        self.assertIn("gives good", why[0])
        rows[-1] = rows[-1][:3] + (m.GOOD,) + rows[-1][4:]
        _, why = m.judge_run(m.RULE, rows)
        self.assertFalse([w for w in why if "gives" in w], why)  # R1 holds; R3 still asks for P0 to P2

    def test_level_follows_figures_between_sampler_steps(self):
        """R1 (block NC1): spec §8.5.5 step 6 moves the level at every new figure, not once per sampler
        step. Run 5-s20793 on CI: the figure fell to 0.4 % between two sampler reads (good) and was back
        at 0.5 % (inside good's band, so good) at the next read; a judge replaying only the sampler's
        figures saw 0.6 % then 0.5 %, kept fair, and failed a correct prober. Replaying the logged
        figure steps accepts it, and still refuses any sampler step whose level is not the replay's."""
        nan = math.nan
        app = m.Classifier()  # the prober of the spec: one update per new figure
        figures = [("BA", t, fig) for t, fig in ((148.4, 0.012), (149.4, 0.006), (149.9, 0.004), (150.15, 0.005))]
        level_at = {t: app.update(fig, now=t) for _, t, fig in figures}
        self.assertEqual(level_at[150.15], m.GOOD)
        reads = ((148.5, 148.4, 0.012), (149.5, 149.4, 0.006), (150.189, 150.15, 0.005))  # (sampler t, last figure t, figure)
        rows = [("P2>P3", "BA", ts, level_at[tf], fig, 0, nan, nan) for ts, tf, fig in reads]

        def gives(rows, figures=None):
            return [w for w in m.judge_run(m.RULE, rows, figures)[1] if "gives" in w]

        # Without the figure steps the sampler never saw 0.4 %: the CI failure, reproduced.
        self.assertEqual(len(gives(rows)), 1)
        self.assertFalse(gives(rows, figures), "a correct prober is refused although every figure is logged")
        # A missing figure step brings the failure back: the replay needs every figure, not a subset.
        self.assertEqual(len(gives(rows, [f for f in figures if f[1] != 149.9])), 1)
        # No loosening: a sampler step showing another level than the replay's is refused, named by its instant.
        for wrong in (m.FAIR, m.POOR, m.UNKNOWN):
            bad = rows[:-1] + [rows[-1][:3] + (wrong,) + rows[-1][4:]]
            why = gives(bad, figures)
            self.assertEqual(len(why), 1, (wrong, why))
            self.assertIn("t=150.189", why[0])
            self.assertIn("gives good", why[0])
        # A sampler step whose figure is unknown shows unknown, whatever the replay says.
        stale = rows + [("P3", "BA", 151.189, m.UNKNOWN, nan, 0, nan, nan)]
        self.assertFalse(gives(stale, figures))
        stale[-1] = stale[-1][:3] + (m.GOOD,) + stale[-1][4:]
        self.assertEqual(len(gives(stale, figures)), 1)
        # A known level shown before any figure step is refused (the replay is still unknown there).
        self.assertIn("t=148.5:", gives(rows, figures[1:])[0])

    def test_replay_by_figure_number(self):
        """R1 (block NC1), as the product logs it: each figure step carries its connection and its number
        there, each sampler step the connection it looked at and how many figures it had, so the level it
        must show is that figure's, however close the instants. Another connection's figures do not count,
        and a figure step missing from the log is named, not read as a quiet second."""
        nan = math.nan
        figs = [("BA", t, fig, "c1", k + 1) for k, (t, fig) in enumerate(((148.4, 0.012), (149.4, 0.006), (149.9, 0.004), (150.15, 0.005)))]
        other = [("BA", 150.0, 0.2, "c0", 1)]  # the hop to a relay, say: its own probe, its own level
        rows = [("P2>P3", "BA", ts, lv, fig, 0, nan, nan, "c1", nf)
                for ts, lv, fig, nf in ((148.5, m.FAIR, 0.012, 1), (149.5, m.FAIR, 0.006, 2), (150.15, m.GOOD, 0.005, 4))]

        def why(figures, rows=rows):
            return [w for w in m.judge_run(m.RULE, rows, figures)[1] if "shown" in w]

        self.assertFalse(why(figs + other))
        self.assertIn("figure 4 of its connection was not logged", why(figs[:3])[0])
        self.assertIn("figure 3 of its connection was not logged", why(figs[:2] + figs[3:])[0])
        wrong = rows[:2] + [rows[2][:3] + (m.FAIR,) + rows[2][4:]]
        self.assertIn("gives good", why(figs, wrong)[0])

    def test_verdict_replays_figure_steps(self):
        """R1 (block NC1): `c5model.py verdict` reads the figure steps netsim.spec.ts logs (`figures`:
        {t, dir, lossPermille}) and replays the level on them; a run without any figure step is refused
        (a judge falling back to the sampler's cadence is the defect NC1 removes). The counters carry the
        model's per-packet end-to-end series (block NC2)."""
        data = model_input()
        self.assertEqual(self.verdict(data), (0, True))
        self.assertEqual(self.verdict({**data, "figures": []}), (1, False))
        self.assertEqual(self.verdict({k: v for k, v in data.items() if k != "figures"}), (1, False))

    def test_truth_from_qstats(self):
        n, t = m.truth_of("P1", [(980, 20), (970, 10)])
        self.assertEqual(n, 1000)
        self.assertAlmostEqual(t, 1 - 0.98 * (1 - 10 / 980) * 0.999**2, places=12)
        self.assertEqual(m.truth_of("P3", [(1000, 0), (1000, 0)]), (1000, 0.0))

    def test_verdict_command(self):
        """netsim.spec.ts pipes its measures to `c5model.py verdict`: one rule, one place. Here a
        run of the model goes through the JSON path, then one step is turned wrong. The model's prober
        computes one figure per step, logged as a figure step just before it (R1, block NC1); the counters
        carry the model's per-packet end-to-end series (block NC2)."""
        data = model_input()
        self.assertEqual(self.verdict(data), (0, True))
        bad = json.loads(json.dumps(data))
        next(r for r in bad["steps"] if r["phase"] == "P3")["quality"] = m.POOR
        self.assertEqual(self.verdict(bad), (1, False))
        short = {**data, "steps": [r for r in data["steps"] if r["phase"] != "P4"]}
        self.assertEqual(self.verdict(short), (1, False))

    def verdict(self, data):
        code, out = run_verdict(data)
        return code, out["ok"]

    def test_e2e_from_qlog(self):
        """Block NC2: T* is the share of the probed connection's packets, sent in a window, that the peer never
        received, read per packet from quic-go's qlog (`c5model.py e2e`). On a real v0.64.1 trace pair, edited:
        pairing is per packet (receptions moved across second boundaries do not move a loss), the number space
        is part of the key (RFC 9000 §12.3), receptions of packets never sent are counted and ignored, duplicate
        and decrypt-failure drops are not receptions, a relay and a short direct connection are not chosen;
        two direct connections over the span, a receiver clock 50 ms early, an unreadable inner record and an
        observation that settles before the span's end are refused, each by name; a trace with no whole record yet
        (quic-go's 4 KB buffer) is no candidate, or leaves the observation incomplete, and a whole last record that
        does not read is corruption."""
        head_c, cli = load_fixture(f"{ODCID}_client.sqlog")
        head_s, srv = load_fixture(f"{ODCID}_server.sqlog")
        pn = lambda e: e["data"]["header"]["packet_number"]  # noqa: E731
        name = lambda e: e["name"]  # noqa: E731
        is_rx = lambda e, n: name(e) == "transport:packet_received" and e["data"]["header"]["packet_type"] == "1RTT" and pn(e) == n  # noqa: E731

        def rx(t, kind, n, event="transport:packet_received", **extra):
            return {"time": t, "name": event, "data": {"header": {"packet_type": kind, "packet_number": n}, **extra}}

        def closed_at(evs, t):
            return [dict(e, time=t) if name(e) == "transport:connection_closed" else e for e in evs]

        def remote(evs, ip):
            return [dict(e, data=dict(e["data"], remote={"ip_v4": ip, "port_v4": 7419}))
                    if name(e) == "transport:connection_started" else e for e in evs]

        # Lost: 10, 20, 30 (sent in second 0), 53, 54 (second 1); 40 received in second 1, 41 in second 2.
        srv2 = []
        for e in srv:
            if any(is_rx(e, n) for n in (10, 20, 30, 53, 54)):
                continue
            for n, t in ((40, 1100.0), (41, 2100.0)):
                if is_rx(e, n):
                    e = dict(e, time=t)
            srv2.append(e)
        srv2 = closed_at(srv2, 2200.0)
        t11 = next(e["time"] for e in srv if is_rx(e, 11))
        srv2 += [rx(1120.0, "1RTT", 999), rx(1130.0, "initial", 53),
                 rx(t11 + 1, "1RTT", 11, "transport:packet_dropped", trigger="duplicate"),
                 rx(t11 + 2, "1RTT", 10, "transport:packet_dropped", trigger="payload_decrypt_error")]
        srv2.sort(key=lambda e: e["time"])
        cli2 = closed_at(cli, 2250.0)
        relay = []
        for e in cli:
            relay.append(e)
            if name(e) == "transport:packet_sent":
                relay.append(dict(e, data=dict(e["data"], header=dict(e["data"]["header"], packet_number=pn(e) + 1000))))
        short = closed_at([e for e in cli if name(e) in ("transport:connection_started", "transport:connection_closed")
                           or 600 <= e["time"] < 900], 900.0)
        short_n = sum(name(e) == "transport:packet_sent" for e in short)
        zero = datetime.datetime.fromisoformat(head_c["trace"]["common_fields"]["reference_time"]["wall_clock_time"]).timestamp() * 1000
        with tempfile.TemporaryDirectory() as d:
            snd, rcv = pathlib.Path(d, "sender"), pathlib.Path(d, "receiver")

            def put(sender, receiver, extra=()):
                for p in (snd, rcv):
                    p.mkdir(exist_ok=True)
                    for f in p.iterdir():
                        f.unlink()
                (snd / f"{ODCID}_client.sqlog").write_bytes(sender)
                (rcv / f"{ODCID}_server.sqlog").write_bytes(receiver)
                (snd / "deadbeef_client.sqlog").write_bytes(qlog_blob(head_c, remote(relay, "11.0.0.10")))
                (rcv / "deadbeef_server.sqlog").write_bytes(qlog_blob(head_s, srv))
                (snd / "0badc0de_client.sqlog").write_bytes(qlog_blob(head_c, short))
                (rcv / "0badc0de_server.sqlog").write_bytes(qlog_blob(head_s, [e for e in srv if e["time"] < 900]))
                for f, data in extra:
                    (snd if f.endswith("_client.sqlog") else rcv).joinpath(f).write_bytes(data)

            def e2e(seconds=2, horizon=5.0):
                return m.e2e_truth(snd, rcv, "127.0.0.1", zero, 0, seconds, horizon)

            put(qlog_blob(head_c, cli2), qlog_blob(head_s, srv2))
            out = e2e()
            self.assertEqual({k: out[k] for k in ("sent", "lost", "conn", "others", "unmatched", "settled")},
                             {"sent": [0, 53, 55], "lost": [0, 3, 5], "conn": ODCID,
                              "others": {"0badc0de": [0, short_n, short_n]}, "unmatched": 2, "settled": None})
            self.assertTrue(0 <= out["min_owd_ms"] < 5, out["min_owd_ms"])  # loopback, one host clock
            self.assertEqual(out["horizon_s"], 5.0)  # the horizon the reduction ran with, for the verdict to check
            put(qlog_blob(head_c, cli2), qlog_blob(head_s, srv2), [("abcabc_client.sqlog", qlog_blob(head_c, cli2)),
                                                                    ("abcabc_server.sqlog", qlog_blob(head_s, srv2))])
            with self.assertRaisesRegex(m.E2EError, "ambiguous"):
                e2e()
            early = json.loads(json.dumps(head_s))
            ref = early["trace"]["common_fields"]["reference_time"]
            ref["wall_clock_time"] = (datetime.datetime.fromisoformat(ref["wall_clock_time"]) - datetime.timedelta(milliseconds=50)).isoformat()
            put(qlog_blob(head_c, cli2), qlog_blob(early, srv2))
            with self.assertRaisesRegex(m.E2EError, "clock"):
                e2e()
            # An open receiver trace cut inside its last record settles from its last whole record (1130 ms).
            cut = b"\x1e" + json.dumps(rx(1180.0, "1RTT", 52)).encode()
            put(qlog_blob(head_c, cli2), qlog_blob(head_s, [e for e in srv2 if e["time"] <= 1150 and name(e) != "transport:connection_closed"]) + cut[:len(cut) // 2])
            out = e2e(seconds=1, horizon=0.05)
            self.assertEqual((out["sent"], out["lost"]), ([0, 53], [0, 4]))
            self.assertTrue(1.0 <= out["settled"] < 1.2, out["settled"])
            with self.assertRaisesRegex(m.E2EError, "incomplete"):
                e2e(seconds=2, horizon=0.05)
            recs = qlog_blob(head_s, srv2).split(b"\x1e")
            recs[len(recs) // 2] = recs[len(recs) // 2][:20]
            put(qlog_blob(head_c, cli2), b"\x1e".join(recs))
            with self.assertRaisesRegex(m.E2EError, "corrupt"):
                e2e()
            # Code review 1: quic-go v0.64.1 creates each trace empty and buffers 4 KB before its first write
            # (qlog/qlog_dir.go, bufio.NewWriter), so a young connection's trace holds no whole record yet: a write in
            # progress, never corruption. In the sender's directory it is no candidate (it has not started); as the probed
            # connection's receiver trace, the observation is incomplete.
            hdr = qlog_blob(head_c, [])
            for young in (b"", hdr[: len(hdr) // 2]):
                with self.subTest(young=len(young)):
                    put(qlog_blob(head_c, cli2), qlog_blob(head_s, srv2), [("feedface_client.sqlog", young)])
                    self.assertEqual(e2e()["lost"], [0, 3, 5])
                    put(qlog_blob(head_c, cli2), young)
                    with self.assertRaisesRegex(m.E2EError, "incomplete"):
                        e2e()
            # Codex: quic-go ends every record with a newline, so a last record that has its newline is whole; unreadable,
            # it is corruption, not a write in progress (only a last record without its newline is in progress).
            put(qlog_blob(head_c, cli2), qlog_blob(head_s, srv2) + b"\x1e{}\n")
            with self.assertRaisesRegex(m.E2EError, "corrupt"):
                e2e()
            put(qlog_blob(head_c, remote(cli2, "11.0.0.10")), qlog_blob(head_s, srv2))
            with self.assertRaisesRegex(m.E2EError, "no direct connection"):
                e2e()

    def test_truth_is_end_to_end(self):
        """Block NC2, R2: T* of a window is read from the end-to-end series (packets the peer never received over
        packets sent, cumulative at whole seconds), not from the qdisc counters; n stays the first hop's packets.
        Hand-computed for none, some and all lost, the qdisc counters showing no loss."""
        for lost_per_s, want in ((0, 0.0), (10, 0.1), (100, 1.0)):
            counters = [{"t": s, "hops": [{"sent": 110 * s, "dropped": 0}, {"sent": 110 * s, "dropped": 0}],
                         "e2e": {"sent": 100 * s, "lost": lost_per_s * s}} for s in range(40)]
            truth = m.series_truth(counters, "P3")
            n, lo, hi, q_lo, q_hi = m.window_range(truth, 35.0)
            self.assertEqual(n, 110 * 28)
            self.assertAlmostEqual(lo, want, places=12)
            self.assertAlmostEqual(hi, want, places=12)
            self.assertEqual((q_lo, q_hi), (0.0, 0.0))
        self.assertEqual(m.series_truth([], "P3")(0, 30), (0, 0.0, 0.0))  # no counters: no packets

    def test_noise_term_reads_qdisc_truth(self):
        """Block NC2: the tolerance's noise term reads the qdisc truth of the same windows, so a loss measured
        end to end shifts the range of an honest figure and never widens it: the width with an end-to-end loss L
        equals the width with L = 0 for the same qdisc counters; the R2 message prints both truths and n."""
        widths = []
        for e2e in ((0.010, 0.012), (0.030, 0.032)):
            rows = [("P5", "BA", 285.0, m.FAIR, 0.999, 5360, *e2e, None, None, (0.010, 0.012))]
            why = [w for w in m.judge_run(m.RULE, rows)[1] if "outside" in w]
            mm = re.search(r"outside \[(-?[\d.]+), ([\d.]+)\] \(T\* ([\d.]+)\.\.([\d.]+), qdisc T\* ([\d.]+)\.\.([\d.]+), n (\d+)\)", why[0])
            self.assertIsNotNone(mm, why)
            lo, hi, t_lo, t_hi, q_lo, q_hi, n = (float(x) for x in mm.groups())
            self.assertEqual((t_lo, t_hi, q_lo, q_hi, n), (*e2e, 0.010, 0.012, 5360))
            widths.append((hi - t_hi, t_lo - lo))
            want = m.RULE.scale("P5") * (m.RULE.q * math.sqrt(0.012 / 5360) + m.RULE.c("P5") / 5360)
            self.assertAlmostEqual(hi - t_hi, want, places=4)
        for a, b in zip(*widths):  # printed to 4 decimals: equal up to the parse
            self.assertAlmostEqual(a, b, places=9)

    def test_verdict_requires_e2e(self):
        """Block NC2: `verdict` refuses an input without the end-to-end series (« no end-to-end truth »), a
        connection record whose horizon is below HORIZON_S, and a direction whose judged steps carry more than
        one prober connection (the figure is per connection, so is the truth)."""
        data = model_input()
        self.assertEqual(self.verdict(data), (0, True))
        bare = model_input()
        for x in bare["counters"]["BA"]:
            x.pop("e2e")
        code, out = run_verdict(bare)
        self.assertEqual((code, out["ok"]), (1, False))
        self.assertTrue(any("no end-to-end truth" in w for w in out["why"]), out["why"])
        code, out = run_verdict({k: v for k, v in model_input().items() if k != "e2e_conn"})
        self.assertEqual((code, out["ok"]), (1, False))
        short = model_input()
        short["e2e_conn"]["AB"]["horizon_s"] = m.HORIZON_S - 0.5
        code, out = run_verdict(short)
        self.assertEqual((code, out["ok"]), (1, False))
        self.assertTrue(any("horizon" in w for w in out["why"]), out["why"])
        two = model_input()
        for k, s in enumerate(x for x in two["steps"] if x["dir"] == "AB"):
            s["conn"] = "c1" if k % 2 else "c2"
        code, out = run_verdict(two)
        self.assertEqual((code, out["ok"]), (1, False))
        self.assertTrue(any("prober connections" in w for w in out["why"]), out["why"])

    def test_r2q_one_sided(self):
        """Block NC2, R2q: the end-to-end T* range is not below the qdisc T* range by more than the tolerance (a
        stack or trace that hides loss is refused); above it, by any amount, passes (a loss outside netem)."""
        tol = m.RULE.scale("P1") * (m.RULE.q * math.sqrt(0.040 / 5500) + m.RULE.c("P1") / 5500)

        def r2q(e2e_hi):
            rows = [("P1", "AB", 40.0, m.FAIR, e2e_hi, 5500, e2e_hi - 0.001, e2e_hi, None, None, (0.036, 0.040))]
            return [w for w in m.judge_run(m.RULE, rows)[1] if "R2q" in w]

        self.assertEqual(len(r2q(0.036 - tol * 1.01)), 1)
        self.assertIn("P1 AB t=40: R2q", r2q(0.036 - tol * 1.01)[0])
        self.assertEqual(r2q(0.036 - tol * 0.99), [])
        self.assertEqual(r2q(0.036), [])
        self.assertEqual(r2q(0.5), [])  # far above netem's loss: one-sided

    # Block NC2b (docs/plans/2026-12-21-nc2b-c5-real-window.md): the judge replays the prober's window from the record.

    @staticmethod
    def figure_log(f, pto=None, rate=120.0, extra=None):
        """A connection's figure log on one P3 phase (modelled peak PTO 0.118 s), `rate` of our packets a second, plus
        `extra(t)` more sent before t."""
        def sent(t):
            return rate * t + (extra(t) if extra else 0.0)

        return m.FigureLog(list(f), lambda lo, hi: sent(hi) - sent(lo), [(0.0, "P3")], 200, pto)

    def test_pto_series(self):
        """Spec §8.5.5 step 3.6, the PTO bounding a sample's round trip (plan, point 1): `pto_of` is the protocol's
        formula (its six vectors). The reducer's `pto_ms` (`c5model.py e2e`) is, for each second i, the largest PTO in
        force in [i − 1, i] s, the value in force at its start included, from the sender's `recovery:metrics_updated`
        with each field carried forward (quic-go v0.64.1 writes only the fields that changed), null until both
        estimates exist. On the real trace pair, edited: an event 0.3 ms after a second (the trace's reference time has
        a fraction of a ms), one with rtt_variance alone, and one in the receiver's trace, which is not read."""
        with open(VECTORS, encoding="utf-8") as fh:
            vec = [v for v in json.load(fh)["vectors"] if v["id"].startswith("linkprobe-pto")]
        self.assertEqual(len(vec), 6)
        for v in vec:
            c, mad = v["context"], v["context"]["max_ack_delay_us"]
            got = m.pto_of(c["srtt_us"] / 1e6, c["rttvar_us"] / 1e6, None if mad is None else mad / 1e6)
            self.assertEqual(round(got * 1000, 6), v["expect"]["pto_ms"], v["id"])
        head_c, cli = load_fixture(f"{ODCID}_client.sqlog")
        head_s, srv = load_fixture(f"{ODCID}_server.sqlog")

        def ref(head):
            return datetime.datetime.fromisoformat(head["trace"]["common_fields"]["reference_time"]["wall_clock_time"]).timestamp() * 1000

        ref_c, ref_s = ref(head_c), ref(head_s)
        zero = int(ref_c)
        self.assertTrue(0.1 < ref_c - zero < 0.9, ref_c - zero)

        def ev(r, at, **data):
            return {"time": zero + at - r, "name": "recovery:metrics_updated", "data": data}

        def closed_at(evs, r, at):
            return [dict(e, time=zero + at - r) if e["name"] == "transport:connection_closed" else e for e in evs]

        cli2 = sorted(closed_at(cli, ref_c, 4250.0) + [
            ev(ref_c, 1000.3, smoothed_rtt=400.0, rtt_variance=100.0), ev(ref_c, 1500.0, smoothed_rtt=3000.0, rtt_variance=500.0),
            ev(ref_c, 1600.0, smoothed_rtt=100.0, rtt_variance=10.0), ev(ref_c, 2400.0, rtt_variance=2000.0),
            ev(ref_c, 2700.0, smoothed_rtt=100.0, rtt_variance=10.0)], key=lambda e: e["time"])
        srv2 = sorted(closed_at(srv, ref_s, 4200.0) + [ev(ref_s, 2500.0, smoothed_rtt=9000.0, rtt_variance=0.5)],
                      key=lambda e: e["time"])
        with tempfile.TemporaryDirectory() as d:
            snd, rcv = pathlib.Path(d, "sender"), pathlib.Path(d, "receiver")
            snd.mkdir()
            rcv.mkdir()
            (snd / f"{ODCID}_client.sqlog").write_bytes(qlog_blob(head_c, cli2))
            (rcv / f"{ODCID}_server.sqlog").write_bytes(qlog_blob(head_s, srv2))
            out = m.e2e_truth(snd, rcv, "127.0.0.1", zero, 0, 4, 5.0)
        # Second 1 holds the fixture's own estimates (75 ms), not the event at 1000.3 ms; second 2 the 5 s spike; second
        # 3 the rtt_variance-only event on the carried smoothed_rtt (100 + 4 × 2000 + 26); second 4 the value in force.
        self.assertEqual(out["pto_ms"], [None, 75, 5026, 8126, 166])

    def test_pto_updates(self):
        """Block NC2c (plan point 1): the reducer's `pto_updates` are the exact instants (s after zero) and values (whole
        ms) of each change of the sender's PTO in force, fields carried forward, from the first event with both
        estimates: on the edited pair of `test_pto_series`, the five inserted events are its last five changes, the
        receiver's event is not read, and the fixture's own changes come first, to the microsecond."""
        head_c, cli = load_fixture(f"{ODCID}_client.sqlog")
        head_s, srv = load_fixture(f"{ODCID}_server.sqlog")

        def ref(head):
            return datetime.datetime.fromisoformat(head["trace"]["common_fields"]["reference_time"]["wall_clock_time"]).timestamp() * 1000

        ref_c, ref_s = ref(head_c), ref(head_s)
        zero = int(ref_c)

        def ev(r, at, **data):
            return {"time": zero + at - r, "name": "recovery:metrics_updated", "data": data}

        def closed_at(evs, r, at):
            return [dict(e, time=zero + at - r) if e["name"] == "transport:connection_closed" else e for e in evs]

        cli2 = sorted(closed_at(cli, ref_c, 4250.0) + [
            ev(ref_c, 1000.3, smoothed_rtt=400.0, rtt_variance=100.0), ev(ref_c, 1500.0, smoothed_rtt=3000.0, rtt_variance=500.0),
            ev(ref_c, 1600.0, smoothed_rtt=100.0, rtt_variance=10.0), ev(ref_c, 2400.0, rtt_variance=2000.0),
            ev(ref_c, 2700.0, smoothed_rtt=100.0, rtt_variance=10.0)], key=lambda e: e["time"])
        srv2 = sorted(closed_at(srv, ref_s, 4200.0) + [ev(ref_s, 2500.0, smoothed_rtt=9000.0, rtt_variance=0.5)],
                      key=lambda e: e["time"])
        with tempfile.TemporaryDirectory() as d:
            snd, rcv = pathlib.Path(d, "sender"), pathlib.Path(d, "receiver")
            snd.mkdir()
            rcv.mkdir()
            (snd / f"{ODCID}_client.sqlog").write_bytes(qlog_blob(head_c, cli2))
            (rcv / f"{ODCID}_server.sqlog").write_bytes(qlog_blob(head_s, srv2))
            out = m.e2e_truth(snd, rcv, "127.0.0.1", zero, 0, 4, 5.0)
        upd = out["pto_updates"]
        self.assertEqual([[round(t, 4), p] for t, p in upd if t >= 1.4], [[1.5, 5026], [1.6, 166], [2.4, 8126], [2.7, 166]])
        self.assertIn([1.0003, 826], [[round(t, 4), p] for t, p in upd])
        self.assertTrue(all(a[1] != b[1] and a[0] < b[0] for a, b in zip(upd, upd[1:])), upd)
        self.assertEqual(upd[0], [0.002264, 30])  # the first event of the fixture with both estimates

    def test_check_instant(self):
        """Block NC2c (plan, Design 4): a figure logged with its check instant c (the product's `check`, Unix ms: ε = 1 ms)
        and the PTO p that check compared (`pto`, whole ms) brackets its sample's hand-over by [c − p, c + ε]: anchored
        at c + ε with ρ = p + ε, whatever the PTO updates say around c (the PTO may fall between the stats read and the
        check, review finding 1). A log where any figure lacks either (all or none) keeps the 1 s bracket of its log
        lines [f − 1, f]. Values are literal, so ε = 0, an anchor at the log line, or ρ read from the updates fail."""
        f = [j + 0.5 for j in range(60)]
        upd = [(0.0, 0.1)] + [p for j in range(60) for p in ((j + 0.05, 5.0), (j + 0.15, 0.1))]

        def log(e=None, p=None, u=upd):
            return m.FigureLog(list(f), lambda lo, hi: 120.0 * (hi - lo), [(0.0, "P3")], 200, None, u, e, p)

        e = [x - 0.2 for x in f]  # each figure checked 0.2 s before its log line
        plain, checked = log(), log(e, [0.1] * 60)
        self.assertEqual(plain.rho[40], 5.0)  # [39.5, 40.5] holds the pulse at 40.05-40.15
        self.assertAlmostEqual(checked.f[40], 40.301, places=9)  # c + ε, not the log line 40.5
        self.assertAlmostEqual(checked.rho[40], 0.101, places=9)  # p + ε
        self.assertEqual(checked.logged[40], 40.5)
        k = 41  # figure 41, checked at 40.3 s: s₁ handed over in [40.2, 40.301]
        self.assertEqual(sorted({b for _, b in m.replay_windows(checked, k)}), [40, 41])
        self.assertEqual(sorted({b for _, b in m.replay_windows(plain, k)}), [35, 36, 37, 38, 39, 40, 41])
        # The PTO compared exceeds the updates' value at c (it fell between the stats read and the check): the logged one.
        held = log(e, [0.1] * 40 + [3.0] + [0.1] * 19)
        self.assertAlmostEqual(held.rho[40], 3.001, places=9)
        # R, the reach of a possibly hidden sample, counts a logged PTO above every update.
        self.assertEqual((checked.pto_max, log(e, [0.1] * 40 + [9.0] + [0.1] * 19).pto_max), (5.0, 9.0))
        self.assertEqual(sorted({b for _, b in m.replay_windows(held, k)}), [37, 38, 39, 40, 41])
        # A pulse in the updates at c, the check having compared 0.1 s: still the logged one.
        pulse = log(e, [0.1] * 60, [(0.0, 0.1), (40.25, 5.0), (40.35, 0.1)])
        self.assertAlmostEqual(pulse.rho[40], 0.101, places=9)
        for partial in (log(e[:-1] + [None], [0.1] * 60), log(e, [0.1] * 59 + [None]), log(e, None)):
            self.assertEqual((partial.f[40], partial.rho[40]), (40.5, 5.0))

    def test_replay_windows(self):
        """Plan, point 3: a known step's windows are the whole-second pairs the record allows, s₁ in the newest
        figure's bracket [f_k − ρ_k, f_k] and s₀ between the oldest accepted sample at or after t₁ − W (logged or
        possibly hidden) and the newest certain bound, spans W/2 − 1 to W + 1. A continuous stream gives windows inside
        the envelope's span; after a 16 s sample gap s₀ lies after it (spans 14-16 s), so the step is not judged by R2
        and is reported short; a figure held 3 s (its PTO in force) has a bracket of 3 s."""
        W = m.WINDOW
        log = self.figure_log([j + 0.5 for j in range(120)])
        wins = m.replay_windows(log, 81)  # figure 81 at 80.5 s, read by the step at 81 s
        self.assertEqual(sorted(wins), [(50, 80), (50, 81), (51, 80), (51, 81), (52, 80), (52, 81)])
        r = 81.0
        self.assertTrue(all(r - m.READ_BACK - W <= a and b <= r for a, b in wins), wins)
        # The gap: no figure from 81.5 s to 97.5 s, as on the fixture of run 5-s2.
        gap = self.figure_log([j + 0.5 for j in range(82)] + [j + 0.5 for j in range(97, 131)])
        k = 82 + (112 - 97) + 1  # the figure logged at 112.5 s
        self.assertEqual(gap.f[k - 1], 112.5)
        self.assertEqual(sorted(m.replay_windows(gap, k)), [(97, 112), (97, 113), (98, 112), (98, 113)])

        def truth(lo, hi, label=None):  # 132 first-hop packets a second, no loss
            return 132 * (hi - lo), 0.0, 0.0

        n, lo_t, hi_t, q_lo, q_hi, rep = m.replayed_range(gap, truth, 113.4, "P3", k, True)
        self.assertEqual((rep.n_rep, rep.span), (132 * 14, 14))  # (98, 112): s₀ after the gap
        self.assertLess(rep.n_rep, m.RULE.n_min)
        self.assertGreaterEqual(132 * (W - 2), m.RULE.n_min)  # the envelope alone is not short
        notes = {}
        _, why = m.judge_run(m.RULE, [m.Row("P3", "BA", 113.4, m.GOOD, 0.0, n, lo_t, hi_t, None, k, (q_lo, q_hi), rep)],
                             notes=notes)
        self.assertEqual((notes["short"], notes["unknown"]), ([["BA", 113.4]], []))
        self.assertFalse([w for w in why if "113.4" in w], why)
        # A figure held 3 s: the PTO in force over its second is 3 s, so its sample may be 3 s older than its log line.
        held = self.figure_log([j + 0.5 for j in range(120)], pto=[3.0 if i in (80, 81) else 0.118 for i in range(201)])
        self.assertEqual(held.rho[80], 3.0)
        self.assertEqual({b for _, b in m.replay_windows(held, 81)}, {77, 78, 79, 80, 81})

    def test_unknown_allowed_by_spec(self):
        """Plan, point 5: an unknown figure at a judged step is legitimate iff the record lets spec §8.5.5 step 5 give
        it: no figure yet; the newest sample may be older than W (clause 2: f_k − ρ_k < r − W); or a possibly hidden
        sample after the newest figure's bracket (clause 3: no logged bracket inside [x − W, x − W/2], or fewer than N
        packets). Each holds alone below, a dead prober's unknowns are accepted, two unknowns are refused, and a known
        figure older than W at the previous step is refused, named by step 5."""
        W = m.WINDOW
        stream = self.figure_log([j + 0.5 for j in range(120)])
        self.assertTrue(m.unknown_allowed(stream, 0, 50.0))  # no figure yet
        self.assertFalse(m.unknown_allowed(stream, 81, 81.2))  # refused: a figure 0.7 s old, samples every second
        gap = self.figure_log([j + 0.5 for j in range(82)] + [j + 0.5 for j in range(97, 131)])
        k = 83  # the first figure after the gap, at 97.5 s
        # Clause 3 alone: a sample after 111.38 s may have lost the pre-gap s₀ (span < W/2) and not been logged.
        self.assertGreaterEqual(gap.f[k - 1] - gap.rho[k - 1], 112.2 - W)
        self.assertTrue(m.unknown_allowed(gap, k, 112.2))
        self.assertFalse(m.unknown_allowed(gap, k, 105.0))  # refused: every instant to 105 s is covered
        # Clause 2 alone: the newest figure's bracket starts before r − W, while an earlier figure, with a shorter
        # bracket, covers every instant to r (ρ_j < ρ_k − (f_k − f_j)): only the PTO series gives such brackets.
        two = self.figure_log([j + 0.9 for j in range(39, 70)] + [70.5], pto=[1.0 if i == 71 else 0.1 for i in range(201)])
        k, r = len(two.f), 99.7
        self.assertEqual((two.rho[k - 2], two.rho[k - 1]), (0.1, 1.0))
        self.assertLess(two.f[k - 1] - two.rho[k - 1], r - W)
        self.assertFalse(two.hidden_in(two.f[k - 1] - two.rho[k - 1], r))  # clause 3 does not hold
        self.assertTrue(m.unknown_allowed(two, k, r))
        # A dead prober: no figure after 200.5 s, unknown from W after it.
        dead = self.figure_log([j + 0.5 for j in range(201)])
        self.assertTrue(all(m.unknown_allowed(dead, 201, t + 0.2) for t in range(231, 260)))
        # A known figure older than W at the previous step's instant: step 5 made it unknown at the evaluation.
        def rows(newest):
            return [m.Row("P3", "BA", t, m.GOOD, 0.0, 5000, 0.0, 0.0, None, 1, (0.0, 0.0), m.Replayed(newest))
                    for t in (100.0, 101.0)]

        def step5(newest):
            return [w for w in m.judge_run(m.RULE, rows(newest))[1] if "spec 8.5.5 step 5" in w]

        self.assertEqual(len(step5(69.9)), 1)
        self.assertTrue(step5(69.9)[0].startswith("P3 BA t=101: known"), step5(69.9))
        self.assertEqual(step5(70.5), [])  # older than W at 101 s, not at the previous step (100 s): not proved

    def test_crossing_excess(self):
        """Plan, point 6: a sample whose PTO ρ exceeds B = max(P, M) (P the peak PTO the class models, M the run's
        median PTO over the class's seconds) may carry the packets sent in its extra ρ − B; `crossing_excess` returns
        their sum over s₀ and s₁ in seconds of the step's mean traffic. Zero without a series (samples of the step's
        class) and at the class's PTO; ρ − max(P, M) above it; weighted by the largest per-second count over the bracket;
        and an envelope step's tolerance is NC2's exactly."""
        f = [j + 0.5 for j in range(120)]
        P = m.class_peak("P3")
        self.assertEqual(m.crossing_excess(self.figure_log(f), 81, P, 120.0), 0.0)
        flat = self.figure_log(f, pto=[P] * 201)
        self.assertEqual(m.crossing_excess(flat, 81, flat.bound("P3"), 120.0), 0.0)
        spike = [1.0 if i in (80, 81) else P for i in range(201)]
        log = self.figure_log(f, pto=spike)
        self.assertEqual(log.bound("P3"), P)
        self.assertAlmostEqual(m.crossing_excess(log, 81, log.bound("P3"), 120.0), 1.0 - P, places=9)
        high = self.figure_log(f, pto=[1.0 if i in (80, 81) else 0.2 for i in range(201)])  # M = 0.2 > P
        self.assertEqual(high.bound("P3"), 0.2)
        self.assertAlmostEqual(m.crossing_excess(high, 81, high.bound("P3"), 120.0), 0.8, places=9)
        # Twice the traffic in the seconds of s₁'s bracket: twice the packets it may carry, at the same mean rate.
        busy = self.figure_log(f, pto=[1.0 if i in (80, 81) else 0.2 for i in range(201)],
                               extra=lambda t: 120.0 * min(max(t - 79.0, 0.0), 2.0))
        self.assertAlmostEqual(m.crossing_excess(busy, 81, busy.bound("P3"), 120.0), 1.6, places=9)
        # An envelope step (no replayed window, no excess): NC2's tolerance, to the last bit.
        rule, label, q_hi, n = m.RULE, "P2>P3", 0.012, 4000
        nc2 = rule.scale(label) * (rule.q * math.sqrt(q_hi / n) + rule.c(label) / n + rule.lag(label) / (m.WINDOW - 2))
        self.assertGreater(rule.lag(label), 0)
        self.assertEqual(m._tol(rule, label, q_hi, n, m.Replayed()), nc2)
        self.assertEqual(m.tolerance(rule, label, 0.01, 0.012, n, q_hi, m.Replayed()), (0.01 - nc2, 0.012 + nc2))

    def test_design_runs_draw_stalls(self):
        """Plan, point 8: one design run in two draws a host stall, its start uniform over the plan, S ~ U(0.5, 3) s, B ~
        U(0, rate × S), and passes the same Stall to both directions' trace (None without one). Checked under a stub
        trace, as the gate's `structure` does."""
        calls = []
        tr = m.design_traffic()
        self.assertEqual(tr.stall_p, 0.5)
        total = sum(x for _, x in m.PLAN)
        stalls = []
        with mock.patch.object(m, "trace", lambda *a, **k: calls.append(k.get("stall", "absent"))), \
                mock.patch.object(m, "mutant_rows", lambda t_, d: {e: [] for e in m.ESTIMATORS}):
            for i in range(400):
                calls.clear()
                m.simulate_run(tr, random.Random(i))
                self.assertEqual(len(calls), 2, calls)
                self.assertNotIn("absent", calls)
                self.assertIs(calls[0], calls[1])
                stalls.append(calls[0])
        st = [s for s in stalls if s is not None]
        self.assertTrue(167 <= len(st) <= 233, len(st))
        self.assertTrue(all(0.5 <= s.s <= 3.0 and 0.0 <= s.lost <= tr.rate * s.s and 0.0 <= s.ts <= total for s in st))
        self.assertLess(abs(statistics.fmean(s.s for s in st) - 1.75), 0.25)
        self.assertLess(abs(statistics.fmean(s.lost / (tr.rate * s.s) for s in st) - 0.5), 0.1)
        self.assertLess(abs(statistics.fmean(s.ts for s in st) / total - 0.5), 0.1)


class Scale(unittest.TestCase):
    """Plan BK6: R2's margin is scaled by k, read from the honest runs' tail at ALPHA_RUN per run."""

    def test_margin_used_is_the_k_at_which_r2_fails(self):
        """A run using u of a window class's margin at scale 1 passes R2 there for a scale >= u, fails it below."""
        rows = [("P1", "AB", 40.0, m.FAIR, 0.046, 5500, 0.0363, 0.0387)]
        u = m.margin_used(dataclasses.replace(m.RULE, ks=()), rows)["P1"]
        self.assertGreater(u, 0)
        for k, ok in ((u * 0.99, False), (u * 1.01, True)):
            rule = dataclasses.replace(m.RULE, ks=(("P1", k),))
            lo, hi = m.tolerance(rule, "P1", 0.0363, 0.0387, 5500)
            self.assertEqual(lo <= 0.046 <= hi, ok, k)
            run = {"honest": (False, {"P1": u})}
            self.assertEqual(m.rejected(run, "honest", {"P1": k}), not ok, k)
        self.assertEqual(m.margin_used(m.RULE, [rows[0][:5] + (2999,) + rows[0][6:]])["P1"], math.inf)

    def test_r2q_margin_used(self):
        """Block NC2: a run using u of R2q's margin in a window class at scale 1 passes R2q there for a scale >= u,
        fails it below: the quantity `scale` derives at ALPHA_RUN for R2q (`derived_ks_r2q`). A step whose
        end-to-end range is not below the qdisc range uses none of it."""
        rows = [("P1", "AB", 40.0, m.FAIR, 0.030, 5500, 0.0290, 0.0300, None, None, (0.0363, 0.0387))]
        u = m.margin_used_r2q(dataclasses.replace(m.RULE, ks=()), rows)["P1"]
        self.assertGreater(u, 0)
        for k, ok in ((u * 0.99, False), (u * 1.01, True)):
            rule = dataclasses.replace(m.RULE, ks=(("P1", k),))
            self.assertEqual(not [w for w in m.judge_run(rule, rows)[1] if "R2q" in w], ok, k)
        inside = [rows[0][:6] + (0.0370, 0.0380) + rows[0][8:]]
        self.assertEqual(m.margin_used_r2q(m.RULE, inside), {"P1": 0.0})
        self.assertEqual(m.margin_used_r2q(m.RULE, [rows[0][:5] + (2999,) + rows[0][6:]])["P1"], math.inf)

    def test_degenerate_tail_is_no_excursion(self):
        """Block NC2 (plan, « Degenerate tail »): fewer than two excesses over the 0.9 quantile, or excesses of zero
        variance, leave no tail to fit; the class's honest runs never come near the margin, so its scale is 1."""
        for xs in ([0.0] * 3000, [0.0] * 2999 + [0.3], [0.0] * 2990 + [0.2] * 10):
            d = m.derive_scale(xs)
            self.assertEqual((d["k"], d.get("no_excursion")), (1.0, True), xs[-3:])

    def test_derived_scale_covers_an_exponential_tail(self):
        """Maxima with an exponential tail, P(X > x) = e^-x, so the level at 1e-7 is ln(1e7) = 16.1: on ten
        samples of 3000, the bootstrap upper bound is never below it (k is not anti-conservative) and k
        rounds it up."""
        exact = math.log(1e7)
        for seed in range(10):
            rng = random.Random(seed)
            d = m.derive_scale([rng.expovariate(1.0) for _ in range(3000)], boots=100)
            self.assertGreaterEqual(d["upper"], exact, seed)
            self.assertGreaterEqual(d["k"], d["upper"], seed)


    def test_window_classes(self):
        """A phase without loss keeps 1 (c bounds its error), a change at one traffic rate takes the larger
        scale of its two phases, and a phase with loss or the P0>P1 change of rate gets its own tail."""
        rng = random.Random(5)
        res = [{"honest": (False, {lb: rng.expovariate(4.0) for lb in ("P0", "P1", "P2", "P5", "P0>P1")})}
               for _ in range(3000)]
        d = m.derive_scales(res)
        self.assertEqual((d["P3"]["k"], d["P4"]["k"], d["P3>P4"]["k"]), (1.0, 1.0, 1.0))
        self.assertEqual(d["P1>P2"]["k"], max(d["P1"]["k"], d["P2"]["k"]))
        self.assertEqual(d["P4>P5"]["k"], d["P5"]["k"])
        for lb in ("P0", "P1", "P2", "P5", "P0>P1"):
            self.assertEqual(d[lb]["how"], "tail", lb)
            self.assertGreater(d[lb]["k"], 1.0, lb)  # exponential, mean 0.25: ln(11e7) / 4 = 4.6 > 1


class Transition(unittest.TestCase):
    """Spec §8.5.5 step 3.6 and « Exactitude » (run 5-s1-r8): a sample at a change of the round trip."""

    PLAN = (("P1", 40.0), ("P2", 40.0), ("P3", 40.0))  # the profiles of the run, its drop at t = 80

    def test_pto_climbs_after_the_drop(self):
        """RFC 9002 §5.3, as quic-go updates it: after P2 (300 ms) falls to P3 (60 ms) rttvar takes a
        quarter of the gap at once, so the PTO of C, steady at about 390 ms, reaches 0.6 to 0.8 s for
        a few hundred milliseconds, then settles near P3's 117 ms; `pto_peak` bounds it from above."""
        a, b = m.PROFILES[m.PHASES["P2"]], m.PROFILES[m.PHASES["P3"]]
        steady, peak = m.pto_peak(a, b)
        self.assertAlmostEqual(steady, m.pto_peak(b, b)[1], places=9)  # no change: no lag
        self.assertEqual(m.transition_lag(b, b), 0.0)
        highest = []
        for seed in range(6):
            t_ = m.trace(m.design_traffic(), random.Random(seed), plan=self.PLAN, detect=False)
            r = t_.path.rtt
            before = r.pto(79.9)
            after = [r.pto(80.0 + k / 100) for k in range(100)]
            self.assertLess(abs(before - m.pto_peak(a, a)[0]), 0.05, before)
            highest.append(max(after))
            self.assertLess(r.pto(83.0), 0.16)
        self.assertGreater(min(highest), 0.6, highest)
        self.assertLessEqual(max(highest), peak, (highest, peak))

    def test_single_step_spike_at_the_p2_p3_drop(self):
        """Run 5-s1-r8: one step of P2>P3, its oldest sample a PROBE of the end of P2 resent (or held
        behind a resent one) across the drop and accepted within the inflated PTO, reads a figure above
        the tolerance without the lag term, while its neighbours stay inside; with the lag of
        `transition_lag` (the crossing term of a sample at a change) it is inside."""
        rule, old = m.RULE, dataclasses.replace(m.RULE, lags=())
        t_ = m.trace(m.design_traffic(), random.Random(SPIKE_SEED), plan=self.PLAN, detect=False)
        bad = []
        # The judge's tolerance: the end-to-end range widened by a noise term on the qdisc truth (block NC2).
        for t, figs, _, label, n, lo_t, hi_t, _, q_hi in t_.steps:
            if math.isnan(lo_t) or math.isnan(figs["honest"]):
                continue
            lo, hi = m.tolerance(old, label, lo_t, hi_t, n, q_hi)
            if not lo <= figs["honest"] <= hi:
                bad.append((t, figs, label, n, lo_t, hi_t, q_hi))
        self.assertEqual(len(bad), 1, [b[0] for b in bad])  # red with the old tolerance: one step
        t, figs, label, n, lo_t, hi_t, q_hi = bad[0]
        self.assertEqual(label, "P2>P3")
        s0 = figs["s0"]  # (hand-over, r read at, counted, round trip, transmissions, held)
        self.assertGreater(figs["honest"], m.tolerance(old, label, lo_t, hi_t, n, q_hi)[1])  # too much loss
        self.assertTrue(79.0 < s0[0] < 80.0, s0)  # handed over at the end of P2
        self.assertTrue(s0[4] > 1 or s0[5], s0)  # resent, or held behind a resent PROBE
        self.assertGreater(s0[3], m.pto_peak(m.PROFILES["wifi-far"], m.PROFILES["wifi-far"])[0], s0)
        lo, hi = m.tolerance(rule, label, lo_t, hi_t, n, q_hi)
        self.assertTrue(lo <= figs["honest"] <= hi, (figs["honest"], lo, hi))  # green with the lag


class Statistics(unittest.TestCase):
    """Plan section 4: false failures <= 1e-3 per run, power >= 0.999 against every mutant."""

    @classmethod
    def setUpClass(cls):
        cls.design = m.assess(m.RULE, m.design_traffic(), RUNS, seed=101, workers=4)

    def test_false_failure_rate(self):
        self.assertLessEqual(self.design.false_failure_upper(), 1e-3, (self.design.failures, self.design.reasons))

    def test_power_against_each_mutant(self):
        """Review 4: always fair, sticky, the entry against `up`, thresholds ×2, M5b and a 60 s window
        among them."""
        for mutant in m.MUTANTS:
            with self.subTest(mutant=mutant):
                self.assertGreaterEqual(self.design.power_lower(mutant), 0.999, self.design.failures)
        for mutant in m.EXTRA_MUTANTS:
            with self.subTest(mutant=mutant):
                self.assertGreaterEqual(self.design.power_lower(mutant), 0.99, self.design.failures)

    def test_r2q_false_failure_rate(self):
        """Block NC2, R2q (one-sided: the end-to-end loss is not below the netem loss by more than the tolerance):
        over the class's honest runs, under the end-to-end truth (one design run in two draws a host stall, block
        NC2b), R2q refuses none, so the 95 % upper bound of its false-failure rate is <= 1e-3, as for the whole rule."""
        self.assertEqual(self.design.r2q, 0, self.design.reasons.get("honest"))
        self.assertLessEqual(m.clopper_pearson_upper(self.design.r2q, self.design.runs), 1e-3)


class HostStall(unittest.TestCase):
    """Block NC2: a host stall (run 50689858781, P5 BA: about 3 s, about 48 packets lost between the two netem qdiscs).
    Every packet that would reach a host during [ts, ts + S] waits until the stall ends, B of ours lost outside
    netem (`m.Stall`), at the CI's magnitude (the design runs draw smaller ones too, block NC2b)."""

    @staticmethod
    def clear(figs, stall) -> bool:
        """The step's figure was taken as the judge's windows assume: both samples' PROBEs lived outside the stall
        (handed over after it or read before it) and the two samples are at least W - 2 apart. Otherwise the stall
        moved the samples themselves (no sample during it, a PROBE read after it crossed by the held packets),
        which NC2's fixed windows did not cover; block NC2b's replay judges them too (test_every_step_judged)."""
        if math.isnan(figs["honest"]) or "s0" not in figs:
            return False
        s0, s1 = figs["s0"], figs["s1"]
        return s1[0] - s0[0] >= m.WINDOW - 2 and not any(x[0] <= stall.ts + stall.s and x[1] >= stall.ts for x in (s0, s1))

    def test_host_stall_counted(self):
        """Model, many seeds: a stall of S = 2.5 to 3 s inside P5's windows (the CI's: 268 s) that loses B = 50 held
        packets (the CI's 48) leaves the honest prober inside R2 with the end-to-end truth at every step whose figure
        the stall did not displace (the figure counted the loss, so does T*), and the qdisc truth, blind to it,
        refuses the run: B / n (about 1.3 %) exceeds P5's margin (about 1 %; a window across a change of the round
        trip has a wider one). A stall that loses nothing (held packets and paused timers only) stays inside too."""
        def outside(t_, d, stall, qdisc=False):
            rows = m._rows(t_, m.levels_of(t_), d)
            if qdisc:  # the judge of main: T* from the qdisc counters only
                rows = [r._replace(lo_t=r.qdisc[0], hi_t=r.qdisc[1], qdisc=None) for r in rows]
            judged = {t for t, figs, *_ in t_.steps if self.clear(figs, stall)}
            return [w for w in m.judge_run(m.RULE, rows)[1] if "outside" in w and float(w.split("t=")[1].split(":")[0]) in judged]

        tr = m.design_traffic()
        for seed in range(12):
            rng = random.Random(1000 + seed)
            stall = m.Stall(rng.uniform(235.0, 285.0), rng.uniform(2.5, 3.0), 50)
            with self.subTest(seed=seed, stall=stall):
                t_ = m.trace(tr, random.Random(seed), detect=False, stall=stall)
                self.assertEqual(t_.stall_lost, 50)
                self.assertEqual(outside(t_, "BA", stall), [])
                self.assertTrue(outside(t_, "BA", stall, qdisc=True), "the qdisc truth does not see the host loss")
                calm = m.Stall(stall.ts, stall.s, 0)
                t_ = m.trace(tr, random.Random(seed), detect=False, stall=calm)
                self.assertEqual(t_.stall_lost, 0)
                self.assertEqual(outside(t_, "BA", calm), [])

    def test_every_step_judged(self):
        """Block NC2b: the judge replays the prober's real window and bounds a sample's crossings by the PTO in force,
        so every step of a stalled run is judged, not only the clear ones: at the CI's magnitude, on 12 runs, no step
        of R2's kind is refused (the end-to-end truth), none is short and no unknown figure is accepted."""
        tr = m.design_traffic()
        for seed in range(12):
            rng = random.Random(1000 + seed)
            stall = m.Stall(rng.uniform(235.0, 285.0), rng.uniform(2.5, 3.0), 50)
            with self.subTest(seed=seed, stall=stall):
                t_ = m.trace(tr, random.Random(seed), detect=False, stall=stall)
                notes = {}
                _, why = m.judge_run(m.RULE, m._rows(t_, m.levels_of(t_), "BA"), notes=notes)
                self.assertEqual([w for w in why if re.search(r"outside|no figure|n_min|R2q|8\.5\.5", w)], [])
                self.assertEqual((notes["short"], notes["unknown"]), ([], []))


class Findings(unittest.TestCase):
    """Plan sections 1 and 2, ADR 0036: what the model explains and what the redesign rests on."""

    def test_old_rule_is_flaky_on_the_code_of_today(self):
        """Today's traffic (about 17 packets/s per hop) and an ack-eliciting share of 2/3: the old
        fixed [1 %, 10 %] floor on PacketsLost / PacketsSent fails a sizeable share of runs, as
        seen (1 of 4 runs of A in the SI1b A/B)."""
        rng = random.Random(303)
        tr = m.Traffic(rate=17.0, ae=2 / 3)
        fails = 0
        for _ in range(300):
            rows = [(ph, m.loss_window(ph, tr, rng, detect=ph == "P3").incumbent)
                    for ph in ("P1", "P2", "P3") for _ in ("AB", "BA")]
            fails += m.old_rule_fails(rows)
        self.assertGreater(fails / 300, 0.05)
        self.assertLess(fails / 300, 0.60)

    def test_jitter_alone_makes_quic_declare_losses(self):
        """P3 has no loss, yet today's estimator read 0.5 % to 0.7 % there: with its first time
        threshold (9/8 RTT) quic-go declares about 2 reordered packets lost per 30 s window under
        the 5 ms jitter of wifi-clean, at today's traffic; PacketsLost (v0.64.1) keeps them."""
        rng = random.Random(505)
        tr = m.Traffic(rate=17.0, ae=2 / 3)
        ws = [m.loss_window("P3", tr, rng, detect=True, adapted=False) for _ in range(200)]
        self.assertGreater(statistics.fmean(w.spurious for w in ws), 1.0)
        self.assertGreater(sum(w.spurious >= 3 for w in ws) / len(ws), 0.1)  # >= 0.5 % of ~510

    def test_error_bound_without_priority(self):
        """ADR 0036, « Levels » (review 3, F1 to F3): with no priority, crossing retransmissions
        and ACK-only packets, the +-1 read race, a 20 ms read delay and head-of-line blocking, the
        figure stays within 15 permille of its window's loss at the 99.9th percentile, on every
        seed, at typing traffic on the heavy-reordering profile (the worst modelled case)."""
        r = m.errors(m.Traffic(rate=17), "P4", 600, range(31, 36))
        self.assertLess(max(r["error_p999_per_seed"]), 0.015, r)
        r = m.errors(m.Traffic(rate=DESIGN_RATE), "P1", 400, range(41, 44))
        self.assertLess(max(r["error_p999_per_seed"]), 0.008, r)

    def test_late_packets_beyond_the_ack_loop_are_loss(self):
        """Spec §8.5.2 (implementation of C5S): quic-go discards a packet that arrives more than its ACK
        loop after a higher-numbered one, before counting it. With no network loss and an RTT of
        25 ms, 20 % of the packets 60 ms late give about 15 % (measured: 15 %); P4, reordered within the
        loop, reads no loss; the first P4, beyond it, reads more than 10 %."""
        m.PROFILES["ack-loop"] = m.Netem(0.00625, 0.0)
        rng = random.Random(4)
        ours = m._poisson_times(rng, 120, 0, 60)
        late = [t + 0.0125 + (0.060 if rng.random() < 0.2 else 0.0) for t in ours]
        share = m._discard_late(late, lambda _t: m.PROFILES["ack-loop"], rng) / len(ours)
        self.assertGreater(share, 0.12)
        self.assertLess(share, 0.20)
        for prof, lo, hi in (("wifi-reorder", 0.0, 0.003), ("wifi-reorder-deep", 0.10, 0.25)):
            m.PHASES["PX"] = prof
            t_ = m.trace(m.Traffic(rate=120), random.Random(5), plan=(("PX", 60.0),), detect=False)
            figs = sorted(s[1]["honest"] for s in t_.steps if not math.isnan(s[1]["honest"]))
            with self.subTest(profile=prof):
                self.assertGreaterEqual(figs[len(figs) // 2], lo)
                self.assertLessEqual(figs[len(figs) // 2], hi)

    def test_paced_sender_keeps_its_echoes(self):
        """F8: with a paced sender (waits of a few ms) few echoes are late; a 300 ms stack wait
        makes most of them late, so the figure goes unknown rather than wrong."""
        rng = random.Random(2)
        paced = [m.loss_window("P1", m.Traffic(rate=300, stack=0.005), rng) for _ in range(150)]
        stuck = [m.loss_window("P1", m.Traffic(rate=300, stack=0.3), rng) for _ in range(150)]
        self.assertLess(statistics.fmean(w.late / 2 for w in paced), 0.2)
        self.assertGreater(statistics.fmean(w.late / 2 for w in stuck), 1.0)

    def test_minimum_of_200_packets(self):
        """§8.5.5: under 200 packets in the window the figure is unknown. At 2 packets/s (an
        idle link), 50 would show phantom loss of 10 permille or more in some windows."""
        rng = random.Random(9)
        tr = m.Traffic(rate=2)
        ws = [m.loss_window(ph, tr, rng) for ph in ("P3", "P4") for _ in range(600)]
        self.assertEqual([w for w in ws if w.sent >= 200], [])
        self.assertTrue(all(math.isnan(w.honest) for w in ws))

    def test_d1_needs_several_times_the_traffic_of_d2(self):
        """D1 counts only ack-eliciting packets (a sample of share f = 1/2 of ours): its residual
        is about twice as wide, so it needs about four times the traffic for the same rule."""
        rng = random.Random(404)
        tr = m.Traffic(rate=DESIGN_RATE)
        z2, z1 = [], []
        for i in range(1500):
            w = m.loss_window(("P1", "P2")[i % 2], tr, rng)
            s = math.sqrt(w.truth / w.n)
            z2.append((w.honest - w.truth) / s)
            z1.append((w.d1 - w.truth) / s)
        self.assertGreater(statistics.pstdev(z1) / statistics.pstdev(z2), 1.5)
        self.assertLess(abs(statistics.fmean(z2)), 0.15)  # D2 is about unbiased against qdisc truth


if __name__ == "__main__":
    unittest.main()
