"""Tests of the clock census (block TB1, docs/plans/2026-12-22-tb1-clock-bounds.md, « Census »): each class and each
kind on a minimal gofmt'd or Biome-formatted snippet, in a fixture tree that is no git work tree. Each shape the plan
names has its case; the never-refused classes are only given on a positive proof, so each has a case where the proof is
missing and the site falls into a refused class."""
import pathlib
import re
import sys
import tempfile
import textwrap
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import clock_bounds as cb  # noqa: E402


def census(files: dict[str, str], accounted: dict | None = None) -> list[dict]:
    with tempfile.TemporaryDirectory() as d:
        root = pathlib.Path(d)
        for name, text in files.items():
            p = root / name
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_text(textwrap.dedent(text).lstrip("\n"))
        return cb.census(root, accounted)


def kinds(sites: list[dict], *, lang: str | None = None) -> list[tuple[int, str, str]]:
    return [(s["line"], s["class"], s["kind"]) for s in sites if lang is None or s["lang"] == lang]


GO_HEAD = 'package p\n\nimport (\n\t"testing"\n\t"time"\n)\n\n'


def go(body: str) -> str:
    return GO_HEAD + textwrap.dedent(body).lstrip("\n").replace("    ", "\t")


class GoCensus(unittest.TestCase):
    def test_select_timeout_that_fails_is_liveness(self):
        s = census({"p/a_test.go": go("""
            func TestA(t *testing.T) {
                select {
                case <-done:
                case <-time.After(5 * time.Second):
                    t.Fatal("never done")
                }
            }
            """)})
        self.assertEqual(kinds(s), [(11, "liveness", "select-timeout")])
        self.assertEqual(s[0]["value_ms"], 5000)

    def test_silent_timer_arm_beside_a_failing_arm_is_absence_by_silence(self):
        s = census({"p/a_test.go": go("""
            func TestA(t *testing.T) {
                select {
                case <-sent:
                    t.Fatal("sent")
                case <-time.After(100 * time.Millisecond):
                }
            }
            """)})
        self.assertEqual(kinds(s), [(12, "misuse", "absence-by-silence")])

    def test_elapsed_comparisons_are_costs_by_direction(self):
        s = census({"p/a_test.go": go("""
            func TestA(t *testing.T) {
                start := time.Now()
                if d := time.Since(start); d > 25*time.Millisecond {
                    t.Fatal(d)
                }
                if d := time.Since(start); d < time.Second {
                    t.Fatal(d)
                }
                if err == nil || time.Since(start) > 2*time.Second {
                    t.Fatal(err)
                }
                took := time.Since(start)
                if took < time.Second || took > 3*time.Second {
                    t.Fatal(took)
                }
                t.Logf("took %v", time.Since(start))
            }
            """)})
        self.assertEqual(kinds(s), [(10, "cost", "upper-elapsed"), (13, "cost", "lower-elapsed"),
                                    (16, "cost", "upper-elapsed"), (20, "cost", "band-elapsed"),
                                    (23, "measure", "elapsed-logged")])

    def test_elapsed_shapes_the_first_census_missed(self):
        s = census({"p/a_test.go": go("""
            func TestA(t *testing.T) {
                start := time.Now()
                if d := time.Since(start); d.Seconds() > 2 {
                    t.Fatal(d)
                }
                if time.Since(start).Milliseconds() > 25 {
                    t.Fatal("slow")
                }
                a, b := time.Since(start), time.Since(start)
                if a > time.Second {
                    t.Fatal(a, b)
                }
                if now := time.Now(); now.Sub(start) > time.Second {
                    t.Fatal(now)
                }
                if got := time.Now().Sub(start); got < 0 {
                    t.Fatal("went back")
                }
                checkUnder(t, time.Since(start), time.Second)
                spans = append(spans, time.Since(start))
            }

            func checkUnder(t *testing.T, got, limit time.Duration) {
                if got > limit {
                    t.Fatal(got)
                }
            }
            """)})
        self.assertEqual(kinds(s), [(10, "cost", "upper-elapsed"), (13, "cost", "upper-elapsed"),
                                    (16, "measure", "elapsed-logged"), (17, "cost", "upper-elapsed"),
                                    (20, "cost", "upper-elapsed"), (23, "order", "elapsed-sign"),
                                    (26, "cost", "upper-elapsed"), (27, "cost", "elapsed-unknown"),
                                    (31, "relay", "compare")])
        self.assertEqual(s[6]["via"], "checkUnder")

    def test_synctest_bubble_and_its_only_helpers_are_fake(self):
        s = census({"p/a_test.go": go("""
            func TestA(t *testing.T) {
                synctest.Test(t, func(t *testing.T) {
                    time.Sleep(time.Second)
                    wait(t)
                })
            }

            func wait(t *testing.T) {
                if d := time.Since(t0); d != 5*time.Second {
                    t.Fatal(d)
                }
            }

            func TestB(t *testing.T) {
                time.Sleep(time.Second)
            }
            """)})
        self.assertEqual(kinds(s), [(10, "fake", "sleep"), (16, "fake", "exact-elapsed"), (22, "misuse", "sleep")])

    def test_sleeps_by_context(self):
        s = census({"p/a_test.go": go("""
            func TestA(t *testing.T) {
                for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
                    time.Sleep(10 * time.Millisecond)
                }
                t.Fatal("never ready")
                for i := 0; i < 50; i++ {
                    if ready() {
                        break
                    }
                    time.Sleep(10 * time.Millisecond)
                }
                time.Sleep(time.Hour)
                ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
                time.AfterFunc(50*time.Millisecond, cut)
            }
            """)})
        self.assertEqual(kinds(s), [(9, "liveness", "deadline"), (10, "interval", "poll-interval"),
                                    (17, "liveness", "count-poll"), (19, "stub", "hang-stub"),
                                    (20, "liveness", "context-timeout"), (21, "misuse", "delayed-fault")])
        self.assertEqual(s[1]["link"], 9)
        self.assertEqual((s[2]["expr"], s[2]["value_ms"]), ("50 * (10 * time.Millisecond)", 500))

    def test_interval_needs_a_failing_deadline_in_its_loop(self):
        s = census({"p/a_test.go": go("""
            func TestA(t *testing.T) {
                for i := 0; i < 5; i++ {
                    stamps = append(stamps, time.Now())
                    time.Sleep(50 * time.Millisecond)
                }
                end := time.Now().Add(time.Second)
                for time.Now().Before(end) {
                    if bad() {
                        t.Fatal("bad")
                    }
                    time.Sleep(10 * time.Millisecond)
                }
                for {
                    if time.Since(start) > 5*time.Second {
                        t.Fatal("timeout")
                    }
                    time.Sleep(10 * time.Millisecond)
                }
            }
            """)})
        self.assertEqual(kinds(s), [(11, "misuse", "sleep"), (13, "misuse", "timed-window"),
                                    (18, "misuse", "sleep"), (21, "liveness", "deadline"),
                                    (24, "interval", "poll-interval")])
        self.assertEqual(s[4]["link"], 21)

    def test_benchmark_measures(self):
        # Rule 2 sends a clock measurement of cost to a benchmark: inside a Benchmark function an elapsed time or a
        # pacing sleep is a measurement, never a refused site; a liveness bound there stays one.
        s = census({"p/a_test.go": go("""
            func BenchmarkA(b *testing.B) {
                ctx, cancel := context.WithTimeout(b.Context(), time.Minute)
                for b.Loop() {
                    start := time.Now()
                    spans = append(spans, time.Since(start))
                    time.Sleep(time.Millisecond)
                }
            }
            """)})
        self.assertEqual(kinds(s), [(9, "liveness", "context-timeout"), (12, "measure", "bench"),
                                    (13, "measure", "bench")])

    def test_timer_shapes(self):
        s = census({"p/a_test.go": go("""
            func TestA(t *testing.T) {
                tm := time.NewTimer(time.Second)
                tm.Reset(2 * time.Second)
                c.SetReadDeadline(time.Now().Add(3 * time.Second))
                c.SetDeadline(time.Time{})
                ctx, cancel := context.WithTimeoutCause(t.Context(), 4*time.Second, errSlow)
                time.AfterFunc(5*time.Second, func() {
                    t.Error("hung")
                })
                time.AfterFunc(6*time.Second, cancel)
                require.Eventually(t, ready, 7*time.Second, 10*time.Millisecond)
                assert.Never(t, sent, 100*time.Millisecond, 10*time.Millisecond)
            }

            func (*buf) SetWriteDeadline(time.Time) error { return nil }
            """)})
        self.assertEqual(kinds(s), [(9, "liveness", "timer"), (10, "liveness", "timer"), (11, "liveness", "io-deadline"),
                                    (12, "data", "deadline-clear"), (13, "liveness", "context-timeout"),
                                    (14, "liveness", "watchdog"), (17, "liveness", "watchdog"),
                                    (18, "liveness", "eventually"), (19, "misuse", "absence-by-silence")])
        self.assertEqual([x["value_ms"] for x in s[:3]] + [s[4]["value_ms"], s[7]["value_ms"]],
                         [1000, 2000, 3000, 4000, 7000])

    def test_context_timeout_whose_expiry_is_the_success_is_absence_by_silence(self):
        s = census({"p/a_test.go": go("""
            func TestA(t *testing.T) {
                ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
                defer cancel()
                if ev, err := n.Recv(ctx); err == nil {
                    t.Errorf("unexpected %v", ev)
                }
            }
            """)})
        self.assertEqual(kinds(s), [(9, "misuse", "absence-by-silence")])

    def test_a_duration_parameter_makes_each_call_a_site(self):
        s = census({"p/a_test.go": go("""
            func within(t *testing.T, d time.Duration, cond func() bool) {
                for end := time.Now().Add(d); !cond(); time.Sleep(10 * time.Millisecond) {
                    if time.Now().After(end) {
                        t.Fatal("not within")
                    }
                }
            }

            func ready(t *testing.T, wait time.Duration) {
                within(t, wait, ok)
            }

            func TestA(t *testing.T) {
                within(t, 100*time.Millisecond, ok)
                ready(t, 5*time.Second)
            }
            """)})
        self.assertEqual(kinds(s), [(9, "relay", "deadline"), (9, "interval", "poll-interval"),
                                    (17, "relay", "deadline"), (21, "liveness", "deadline"),
                                    (22, "liveness", "deadline")])
        self.assertEqual([(x["via"], x["value_ms"]) for x in s[3:]], [("within", 100), ("ready", 5000)])

    def test_duration_tokens_are_attributed_or_reported(self):
        s = census({"p/a_test.go": go("""
            func TestA(t *testing.T) {
                start := time.Now()
                opts := Options{Idle: 50 * time.Millisecond}
                past := start.Add(-time.Hour) // clock-data: a timestamp in the past, never waited on
                time.Sleep(time.Second)
            }
            """), "q/b_test.go": go("""
            func TestB(t *testing.T) {
                b := Busy{Retry: time.Hour}
            }
            """)})
        self.assertEqual(kinds(s), [(10, "unattributed", "time.Millisecond"), (11, "data", "marked"),
                                    (12, "misuse", "sleep"), (9, "data", "virtual")])

    def test_resolved_names(self):
        s = census({"p/a_test.go": go("""
            const wait = 5 * time.Second // clock-bound: some-wait

            func TestA(t *testing.T) {
                select {
                case <-done:
                case <-time.After(wait):
                    t.Fatal("never done")
                }
                select {
                case <-done:
                case <-time.After(invite.TicketTTL + time.Minute):
                    t.Fatal("never expired")
                }
            }
            """)})
        self.assertEqual([(x["value_ms"], x.get("decl"), x.get("derived")) for x in s],
                         [(5000, "p/a_test.go:8", None), (None, None, "invite.TicketTTL")])

    def test_comments_strings_and_non_test_files_are_ignored(self):
        s = census({"p/a_test.go": go("""
            // time.Sleep(time.Second)
            func TestA(t *testing.T) {
                t.Log("time.Sleep(time.Second)")
            }
            """), "p/a.go": go("""
            func f() { time.Sleep(time.Second) }
            """)})
        self.assertEqual(s, [])

    def test_test_only_packages_are_in_scope(self):
        s = census({
            "go.mod": "module example.com/m\n\ngo 1.27\n",
            "kit/kittest/kit.go": 'package kittest\n\nimport "time"\n\nfunc Settle() {\n\ttime.Sleep(time.Second)\n}\n',
            "kit/kit.go": 'package kit\n\nimport "time"\n\nfunc Run() {\n\ttime.Sleep(time.Second)\n}\n',
            "app/a_test.go": 'package app\n\nimport (\n\t"testing"\n\n\t"example.com/m/kit/kittest"\n)\n\n'
                             'func TestA(t *testing.T) {\n\tkittest.Settle()\n}\n',
            "app/a.go": 'package app\n\nimport "example.com/m/kit"\n\nfunc A() { kit.Run() }\n',
        })
        self.assertEqual([(x["file"], x["line"], x["class"]) for x in s], [("kit/kittest/kit.go", 6, "misuse")])


    def test_a_duration_handed_to_a_product_function_that_reads_the_clock_is_a_site(self):
        # A test call into product code is a site when the product function's duration parameter reaches a clock
        # primitive (package functions, to a fixpoint inside the product); the product's own sites are not reported.
        # The site counts even in a file that never reads the clock itself.
        s = census({
            "go.mod": "module example.com/m\n\ngo 1.27\n",
            "r/wait.go": 'package r\n\nimport (\n\t"context"\n\t"time"\n)\n\nfunc Settle(d time.Duration) {\n'
                         '\tpause(d)\n}\n\nfunc pause(d time.Duration) {\n\ttime.Sleep(d)\n}\n\n'
                         'func Dial(ctx context.Context, timeout time.Duration) error {\n'
                         '\tctx, cancel := context.WithTimeout(ctx, timeout)\n\tdefer cancel()\n\treturn ctx.Err()\n}\n',
            "cmd/m/main.go": 'package main\n\nimport _ "example.com/m/r"\n\nfunc main() {}\n',
            "q/b_test.go": 'package q\n\nimport (\n\t"testing"\n\t"time"\n\n\t"example.com/m/r"\n)\n\n'
                           'func TestB(t *testing.T) {\n\tr.Settle(10 * time.Millisecond)\n'
                           '\t_ = r.Dial(t.Context(), 5*time.Second)\n\tb := Busy{Retry: time.Hour}\n}\n',
        })
        self.assertEqual([(x["file"], x["line"], x["class"], x["kind"], x.get("via")) for x in s],
                         [("q/b_test.go", 11, "misuse", "sleep", "Settle"),
                          ("q/b_test.go", 12, "liveness", "context-timeout", "Dial"),
                          ("q/b_test.go", 13, "data", "virtual", None)])
        self.assertEqual(s[1]["value_ms"], 5000)

    def test_an_unresolved_relay_is_never_free(self):
        # A helper whose bound is a parameter but whose calls the census cannot resolve (none in scope, or called
        # through a function value) is refused: the helper's site is unattributed, and the value's token at the
        # unresolved call is unattributed too.
        s = census({"p/a_test.go": go("""
            func waitDone(t *testing.T, d time.Duration) {
                select {
                case <-done:
                case <-time.After(d):
                    t.Fatal("not done")
                }
            }

            func within(t *testing.T, d time.Duration, cond func() bool) {
                for end := time.Now().Add(d); !cond(); time.Sleep(10 * time.Millisecond) {
                    if time.Now().After(end) {
                        t.Fatal("not within")
                    }
                }
            }

            func TestA(t *testing.T) {
                f := within
                f(t, 100*time.Millisecond, ok)
            }
            """)})
        self.assertEqual(kinds(s), [(11, "unattributed", "relay-uncalled"), (17, "unattributed", "relay-uncalled"),
                                    (17, "interval", "poll-interval"), (26, "unattributed", "time.Millisecond")])

    def test_a_one_line_function_body_calls_its_relay(self):
        s = census({"p/a_test.go": go("""
            func sessionWithin(d time.Duration) bool {
                for deadline := time.Now().Add(d); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
                    if ready() {
                        return true
                    }
                }
                return false
            }

            func noSession(d time.Duration) bool { return !sessionWithin(d) }

            func TestA(t *testing.T) {
                if noSession(time.Second) {
                    t.Fatal("no session")
                }
            }
            """)})
        self.assertEqual([(x["line"], x["class"], x.get("via")) for x in s if x["class"] != "interval"],
                         [(9, "relay", None), (17, "relay", "sessionWithin"), (20, "liveness", "noSession")])

    def test_an_aliased_time_import_is_refused(self):
        s = census({"p/a_test.go": 'package p\n\nimport (\n\t"testing"\n\tclock "time"\n)\n\n'
                                   'func TestA(t *testing.T) {\n\tclock.Sleep(clock.Second)\n}\n'})
        self.assertEqual(kinds(s), [(5, "unattributed", "time-alias")])

    def test_each_site_names_its_enclosing_test(self):
        s = census({"p/a_test.go": go("""
            const wait = 5 * time.Second

            func helper(t *testing.T) {
                time.Sleep(time.Millisecond)
            }

            func TestA(t *testing.T) {
                t.Run("sub", func(t *testing.T) {
                    time.Sleep(wait)
                })
            }
            """), "frontend/e2e/a.spec.ts": """
            const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));
            test.describe("d", () => {
              test("the title", async ({ page }) => {
                await page.waitForTimeout(600);
              });
            });
            """})
        self.assertEqual([(x["line"], x["test"]) for x in s if x["class"] != "relay"],
                         [(11, None), (16, "TestA"), (1, None), (4, "the title")])

    def test_a_test_whose_parameters_span_lines_still_holds_its_body(self):
        s = census({"frontend/e2e/a.spec.ts": """
            test("long", async ({
              browser,
            }) => {
              const page = await browser.newPage();
              await page.waitForTimeout(600);
            });
            """})
        self.assertEqual([(x["line"], x["test"]) for x in s], [(5, "long")])

    def test_reads_real_is_the_virtual_proof(self):
        self.assertFalse(cb.reads_real("package p\n\nvar d = 5 * time.Second\n", "p/a_test.go"))
        self.assertTrue(cb.reads_real("package p\n\nvar s = time.Now()\n", "p/a_test.go"))
        self.assertFalse(cb.reads_real("package p\n\n// time.Now()\n", "p/a_test.go"))

    def test_as_real_counts_a_base_files_tokens_as_if_it_read_the_clock(self):
        # Transfer rule T3 caps a flipped file's unattributed growth at what its base content held, classified with
        # the virtual proof denied: the base's tokens may flip, a new one may not ride along.
        base = go("""
            func TestV(t *testing.T) {
                b := Busy{Retry: time.Hour}
                _ = b
            }
            """)
        now = go("""
            func TestV(t *testing.T) {
                b := Busy{Retry: time.Hour}
                c := Busy{Retry: time.Hour}
                _, _ = b, c
                _ = time.Now()
            }
            """)
        with tempfile.TemporaryDirectory() as d:
            root = pathlib.Path(d)
            (root / "p").mkdir()
            (root / "p/v_test.go").write_text(now)
            def hours(sites):
                return [(s["line"], s["class"]) for s in sites if s["file"] == "p/v_test.go" and s["kind"] == "time.Hour"]
            self.assertEqual(hours(cb.census(root)), [(9, "unattributed"), (10, "unattributed")])
            self.assertEqual(hours(cb.census(root, as_real={"p/v_test.go": base})), [(9, "unattributed")])
            (root / "p/v_test.go").write_text(base)
            self.assertEqual([(s["line"], s["class"], s["kind"]) for s in cb.census(root)], [(9, "data", "virtual")])


class TsCensus(unittest.TestCase):
    def test_playwright_sites(self):
        s = census({"frontend/e2e/a.spec.ts": """
            test("a", async ({ page }) => {
              test.setTimeout(120_000);
              await expect(page.getByRole("status")).toHaveText(/ok/, { timeout: 20_000 });
              await page.waitForTimeout(600);
              const t0 = Date.now();
              expect(Date.now() - t0).toBeLessThan(5_000);
              await expect.poll(() => count()).toBe(2);
              await expect(async () => check()).toPass();
            });
            """})
        self.assertEqual(kinds(s), [(2, "liveness", "set-timeout"), (3, "liveness", "option-timeout"),
                                    (4, "misuse", "wait-for-timeout"), (6, "cost", "upper-elapsed"),
                                    (7, "liveness", "poll-default"), (8, "liveness", "pass-default")])
        self.assertTrue(all(x["lang"] == "playwright" for x in s))
        self.assertEqual(s[1]["value_ms"], 20_000)
        self.assertEqual([x["outer_ms"] for x in s[:2]], [None, 120_000])

    def test_vitest_timers(self):
        s = census({"frontend/src/a.test.ts": """
            const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));
            it("a", async () => {
              await new Promise((r) => setTimeout(r, 0));
              await new Promise((r) => setTimeout(r, 20));
              await sleep(50);
              for (let i = 0; i < 500 && !cond(); i++) await new Promise((r) => setTimeout(r, 2));
              await Promise.race([p, new Promise((r) => setTimeout(() => r("late"), 1000))]);
            }, 30_000);
            describe("b", () => {
              beforeEach(() => {
                vi.useFakeTimers();
              });
              it("c", async () => {
                await new Promise((r) => setTimeout(r, 20));
              });
            });
            """})
        self.assertEqual(kinds(s), [(1, "relay", "sleep"), (3, "interval", "flush"), (4, "misuse", "sleep"),
                                    (5, "misuse", "sleep"), (6, "liveness", "count-poll"),
                                    (7, "liveness", "race-timeout"), (8, "liveness", "test-timeout-arg"),
                                    (14, "fake", "sleep")])
        self.assertTrue(all(x["lang"] == "vitest" for x in s))
        self.assertEqual((s[4]["expr"], s[4]["value_ms"]), ("500 * (2)", 1000))
        self.assertEqual(s[3]["via"], "sleep")

    def test_elapsed_and_interval_shapes(self):
        s = census({"frontend/src/a.test.ts": """
            it("a", async () => {
              const t0 = Date.now();
              while (!ready()) {
                if (Date.now() - t0 > 5_000) throw new Error("timeout");
                await new Promise((r) => setTimeout(r, 10));
              }
              const took = performance.now() - t0;
              expect(took < 100).toBe(true);
              const id = setInterval(() => ticks++, 1);
              expect(entry.at - HoldMs).toBeGreaterThanOrEqual(prev.at);
            });
            """})
        self.assertEqual(kinds(s), [(4, "liveness", "deadline"), (5, "interval", "poll-interval"),
                                    (8, "cost", "upper-elapsed"), (9, "misuse", "interval-timer")])

    def test_imported_sleepers_timers_promises_and_helper_relays(self):
        s = census({
            "frontend/src/net/kit.ts": """
                export const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));
                """,
            "frontend/e2e/disk.ts": """
                export async function holds(what: string, condition: () => boolean, ms: number): Promise<void> {
                  const end = Date.now() + ms;
                  do {
                    expect(condition(), what).toBe(true);
                    await new Promise((r) => setTimeout(r, 50));
                  } while (Date.now() < end);
                }
                """,
            "frontend/e2e/a.spec.ts": """
                import { setTimeout as delay } from "node:timers/promises";
                import { holds } from "./disk";
                test("a", async () => {
                  await delay(100);
                  await holds("quiet", () => true, 3_000);
                });
                """,
            "frontend/src/net/a.test.ts": """
                import { sleep } from "./kit";
                it("a", async () => {
                  await sleep(50);
                });
                """,
        })
        got = sorted((x["file"], x["line"], x["class"], x["kind"]) for x in s)
        self.assertEqual(got, [("frontend/e2e/a.spec.ts", 4, "misuse", "sleep"),
                               ("frontend/e2e/a.spec.ts", 5, "misuse", "timed-window"),
                               ("frontend/e2e/disk.ts", 2, "relay", "timed-window"),
                               ("frontend/e2e/disk.ts", 5, "misuse", "sleep"),
                               ("frontend/src/net/a.test.ts", 3, "misuse", "sleep"),
                               ("frontend/src/net/kit.ts", 1, "relay", "sleep")])

    def test_vitest_waits_and_polls_on_the_default(self):
        # vi.waitFor, vi.waitUntil and Vitest's expect.poll wait 1 000 ms by default (a number as second argument is
        # the timeout); Playwright's expect.poll waits the expect timeout, 5 000 ms by default; under fake timers they
        # are fake.
        s = census({"frontend/src/a.test.ts": """
            it("a", async () => {
              await vi.waitFor(() => ready());
              await vi.waitUntil(() => ready(), 3_000);
              await vi.waitFor(() => ready(), { timeout: 2_000 });
              await expect.poll(() => count()).toBe(2);
              window.setTimeout(() => done(), 20);
            });
            describe("b", () => {
              beforeEach(() => {
                vi.useFakeTimers();
              });
              it("c", async () => {
                await vi.waitFor(() => ready());
              });
            });
            """, "frontend/e2e/a.spec.ts": """
            test("a", async () => {
              await expect.poll(() => count()).toBe(2);
            });
            """})
        self.assertEqual([(x["file"][-9:], x["line"], x["class"], x["kind"], x["value_ms"]) for x in s],
                         [("a.spec.ts", 2, "liveness", "poll-default", 5000),
                          ("a.test.ts", 2, "liveness", "poll-default", 1000),
                          ("a.test.ts", 3, "liveness", "wait-timeout-arg", 3000),
                          ("a.test.ts", 4, "liveness", "option-timeout", 2000),
                          ("a.test.ts", 5, "liveness", "poll-default", 1000),
                          ("a.test.ts", 6, "misuse", "delayed-action", 20),
                          ("a.test.ts", 13, "fake", "poll-default", 1000)])

    def test_a_ms_handed_to_a_product_function_that_waits_is_a_site(self):
        # The TypeScript side of product relays: an exported product function whose parameter reaches a timer makes
        # each test call a site; a namespace import of the timers module is refused.
        s = census({
            "frontend/index.html": '<script type="module" src="/src/main.ts"></script>\n',
            "frontend/src/main.ts": 'import { retry } from "./retry";\nretry(() => true, 100);\n',
            "frontend/src/retry.ts": "export function retry(fn: () => boolean, ms: number): Promise<void> {\n"
                                     "  return new Promise((r) => setTimeout(r, ms));\n}\n",
            "frontend/src/a.test.ts": """
                import * as timers from "node:timers/promises";
                import { retry } from "./retry";
                it("a", async () => {
                  await retry(() => true, 200);
                });
                """,
        })
        self.assertEqual([(x["file"], x["line"], x["class"], x["kind"], x.get("via")) for x in s],
                         [("frontend/src/a.test.ts", 1, "unattributed", "timers-namespace", None),
                          ("frontend/src/a.test.ts", 4, "misuse", "sleep", "retry")])

    def test_runner_defaults_are_synthetic_sites(self):
        s = census({
            "frontend/vite.config.ts": """
                export default defineConfig({
                  test: {
                    environment: "happy-dom",
                  },
                });
                """,
            "frontend/playwright.config.ts": """
                const instance = (port: number) => ({
                  url: "x",
                  timeout: 30_000,
                });
                export default defineConfig({
                  testDir: "e2e",
                  webServer: [instance(1)],
                });
                """,
            "frontend/e2e/a.spec.ts": """
                test("a", async ({ page }) => {
                  await expect(page.getByRole("status")).toHaveText(/ok/, { timeout: 60_000 });
                });
                """,
        })
        self.assertEqual(sorted((x["file"], x["line"], x["kind"], x["value_ms"]) for x in s if x["synthetic"]),
                         [("frontend/playwright.config.ts", 5, "default-expect-timeout", 5000),
                          ("frontend/playwright.config.ts", 5, "default-test-timeout", 30000),
                          ("frontend/vite.config.ts", 2, "default-hook-timeout", 10000),
                          ("frontend/vite.config.ts", 2, "default-test-timeout", 5000)])
        spec = [x for x in s if x["file"] == "frontend/e2e/a.spec.ts"]
        self.assertEqual([(x["value_ms"], x["outer_ms"], x["nesting"]) for x in spec], [(60_000, 30_000, True)])


class GateCensus(unittest.TestCase):
    def test_every_cap_of_every_criterion(self):
        s = census({"gates/X.toml": '''
            max_minutes = 5
            [[criteria]]
            id = "a"
            command = "timeout -k 10 120 go test ./... && scripts/heavy.sh --timeout 60 true"
            '''})
        self.assertEqual([(x["func"], x["value_ms"], x["class"]) for x in s],
                         [("a", 120_000, "liveness"), ("a", 60_000, "liveness")])


class Keys(unittest.TestCase):
    def test_keys_are_stable_across_a_line_move_and_unique(self):
        body = """
            func TestA(t *testing.T) {
                time.Sleep(time.Second)
                time.Sleep(time.Second)
            }
            """
        a = census({"p/a_test.go": go(body)})
        b = census({"p/a_test.go": go("\n\n" + body)})
        self.assertEqual([x["key"] for x in a], [x["key"] for x in b])
        self.assertEqual(len({x["key"] for x in a}), 2)



class TsGlobs(unittest.TestCase):
    def test_import_meta_glob_reaches_its_files(self):
        """An import.meta.glob reaches the files its patterns match, negated ones left out, hidden names and any depth
        under `**` included, `*` and `?` within one segment."""
        frontend = ["frontend/src/a/x.test.ts", "frontend/src/a/b/c/y.ts", "frontend/src/a/.h/z.ts",
                    "frontend/src/a/skip.ts", "frontend/src/c.ts", "frontend/src/a/k1.ts", "frontend/src/a/kk.ts",
                    "frontend/src/a/d/k1.ts", "frontend/src/b/e/f.ts"]
        raw = ('const m = import.meta.glob(["./a/**/*.ts", "!./a/skip.ts"]);\n'
               'const n = import.meta.glob("./a/k?.ts");\nconst o = import.meta.glob("./b/*.ts");\n')
        self.assertEqual(cb.ts_globs("frontend/src/main.ts", raw, frontend),
                         {"frontend/src/a/x.test.ts", "frontend/src/a/b/c/y.ts", "frontend/src/a/.h/z.ts",
                          "frontend/src/a/k1.ts", "frontend/src/a/kk.ts", "frontend/src/a/d/k1.ts"})

    # glob.translate(p, recursive=True, include_hidden=True) on Python 3.15, recorded (block TB1r): the pairs that
    # match; every other pair of PATTERNS x PATHS does not. Normalised patterns and file paths, the census's domain.
    PATTERNS = ("a/**/b.ts", "**/*.test.ts", "**/b.ts", "x/*/y?.ts", "x/[ab]c.ts", "x/[!a]c.ts", "x/[]a]c.ts",
                "x/[!]a]c.ts", "x/**", "*.ts", ".h/*.ts", "x/**/.y/*.ts", "x/a+b(c).ts", "x/[a", "a/*.ts", "a/?.ts", "a/**/**/b.ts",
                "a?b.ts", "x/*.ts")
    PATHS = ("a/b.ts", "a/c/d/b.ts", "q.test.ts", "z/q.test.ts", "z/w/q.test.ts", "x/k/y1.ts", "x/k/m/y1.ts",
             "x/ac.ts", "x/bc.ts", "x/]c.ts", "x/cc.ts", "x/m/n", "x", "q.ts", "z/q.ts", ".h/z.ts", "x/m/.y/z.ts",
             "x/.y/z.ts", "x/a+b(c).ts", "x/[a", "a/x.ts", "a/b/x.ts", "a/1.ts", "a/b/1.ts", "b.ts", "x/.z.ts")
    MATCH = {
        ("a/**/b.ts", "a/b.ts"), ("a/**/b.ts", "a/c/d/b.ts"), ("**/*.test.ts", "q.test.ts"),
        ("**/*.test.ts", "z/q.test.ts"), ("**/*.test.ts", "z/w/q.test.ts"), ("**/b.ts", "a/b.ts"),
        ("**/b.ts", "a/c/d/b.ts"), ("**/b.ts", "b.ts"), ("x/*/y?.ts", "x/k/y1.ts"), ("x/[ab]c.ts", "x/ac.ts"),
        ("x/[ab]c.ts", "x/bc.ts"), ("x/[!a]c.ts", "x/bc.ts"), ("x/[!a]c.ts", "x/]c.ts"), ("x/[!a]c.ts", "x/cc.ts"),
        ("x/[]a]c.ts", "x/ac.ts"), ("x/[]a]c.ts", "x/]c.ts"), ("x/[!]a]c.ts", "x/bc.ts"), ("x/[!]a]c.ts", "x/cc.ts"), ("x/**", "x/k/y1.ts"), ("x/**", "x/k/m/y1.ts"),
        ("x/**", "x/ac.ts"), ("x/**", "x/bc.ts"), ("x/**", "x/]c.ts"), ("x/**", "x/cc.ts"), ("x/**", "x/m/n"),
        ("x/**", "x/m/.y/z.ts"), ("x/**", "x/.y/z.ts"), ("x/**", "x/a+b(c).ts"), ("x/**", "x/[a"),
        ("x/**", "x/.z.ts"), ("*.ts", "q.test.ts"), ("*.ts", "q.ts"), ("*.ts", "b.ts"), (".h/*.ts", ".h/z.ts"),
        ("x/**/.y/*.ts", "x/m/.y/z.ts"), ("x/**/.y/*.ts", "x/.y/z.ts"), ("x/a+b(c).ts", "x/a+b(c).ts"),
        ("x/[a", "x/[a"), ("a/*.ts", "a/b.ts"), ("a/*.ts", "a/x.ts"), ("a/*.ts", "a/1.ts"), ("a/?.ts", "a/b.ts"),
        ("a/?.ts", "a/x.ts"), ("a/?.ts", "a/1.ts"), ("a/**/**/b.ts", "a/b.ts"), ("a/**/**/b.ts", "a/c/d/b.ts"),
        ("x/*.ts", "x/ac.ts"), ("x/*.ts", "x/bc.ts"), ("x/*.ts", "x/]c.ts"), ("x/*.ts", "x/cc.ts"),
        ("x/*.ts", "x/a+b(c).ts"), ("x/*.ts", "x/.z.ts"),
    }

    def test_glob_regex_decides_as_glob_translate(self):
        """glob_regex decides each recorded pair as glob.translate does, on every Python, the CI image's 3.12 included
        (it has no glob.translate): `*` and `?` never cross `/`, a whole `**` spans zero or more non-empty segments,
        `[!...]` negates, `[]...]` and `[!]...]` hold a `]`, an unclosed `[` is literal, regex metacharacters are literal."""
        for p in self.PATTERNS:
            got = re.compile(cb.glob_regex(p))
            for path in self.PATHS:
                with self.subTest(pattern=p, path=path):
                    self.assertEqual(bool(got.fullmatch(path)), (p, path) in self.MATCH)

    def test_glob_regex_table_is_glob_translate(self):
        """Where glob.translate exists (Python 3.13+), the recorded table is its verdict."""
        import glob
        if not hasattr(glob, "translate"):
            self.skipTest("Python < 3.13: no glob.translate; the table test above still runs")
        for p in self.PATTERNS:
            want = re.compile(glob.translate(p, recursive=True, include_hidden=True))
            for path in self.PATHS:
                with self.subTest(pattern=p, path=path):
                    self.assertEqual(bool(want.fullmatch(path)), (p, path) in self.MATCH)

def py(body: str) -> str:
    return "import subprocess\nimport time\nimport unittest\n\n\n" + textwrap.dedent(body).lstrip("\n")


class PyCensus(unittest.TestCase):
    """Block TB2a: the Python tooling tests (`scripts/**/*_test.py` and the gate self-test), read with `ast` and
    classified by the same rule as Go and TypeScript (plan docs/plans/2026-12-29-tb2a-clock-census-python.md, « The
    Python scanner »)."""

    def test_sleeps_by_context(self):
        s = census({"scripts/a_test.py": py("""
            class T(unittest.TestCase):
                def test_a(self):
                    time.sleep(0.4)
                    for _ in range(100):
                        if ready():
                            break
                        time.sleep(0.1)
                    self.fail("never ready")
                    deadline = time.monotonic() + 15
                    while pending() and time.monotonic() < deadline:
                        time.sleep(0.2)
                    self.assertTrue(done())
                    time.sleep(3600)
                    time.sleep(599)
                    time.sleep(600)
                    for _ in range(3):
                        time.sleep(5)
                        print(deadline)
                    for _ in range(20):
                        if ready():
                            return
                        time.sleep(0.5)
                    raise AssertionError("never ready")

                def test_b(self):
                    window = time.monotonic() + 2
                    while time.monotonic() < window:
                        time.sleep(0.1)
            """)})
        self.assertEqual(kinds(s, lang="py"), [(8, "misuse", "sleep"), (12, "liveness", "count-poll"),
                                               (14, "liveness", "deadline"), (16, "interval", "poll-interval"),
                                               (18, "stub", "hang-stub"), (19, "misuse", "sleep"), (20, "stub", "hang-stub"),
                                               (22, "misuse", "sleep"), (27, "liveness", "count-poll"),
                                               (31, "misuse", "timed-window"), (33, "misuse", "sleep")])
        self.assertEqual([x["value_ms"] for x in s], [400, 10_000, 15_000, 200, 3_600_000, 599_000, 600_000, 5000, 10_000,
                                                      2000, 100])
        self.assertEqual(s[3]["link"], 14)
        self.assertEqual([x["func"] for x in s], ["test_a"] * 9 + ["test_b"] * 2)

    def test_a_poll_without_a_failure_is_a_sleep_and_an_else_failure_counts(self):
        s = census({"scripts/a_test.py": py("""
            class T(unittest.TestCase):
                def test_a(self):
                    for _ in range(10):
                        if ready():
                            break
                        time.sleep(0.1)
                    self.assertEqual(state(), "ready")
                    for _ in range(10):
                        if ready():
                            break
                        time.sleep(0.1)
                    else:
                        raise AssertionError("never ready")
                    for _ in range(10):
                        tick()
                        time.sleep(0.1)
                    print("done")
            """)})
        self.assertEqual(kinds(s, lang="py"), [(11, "liveness", "count-poll"), (16, "liveness", "count-poll"),
                                               (21, "misuse", "sleep")])

    def test_elapsed_shapes(self):
        s = census({"scripts/a_test.py": py("""
            class T(unittest.TestCase):
                def test_a(self):
                    began = time.monotonic()
                    run()
                    took = time.monotonic() - began
                    self.assertLess(took, 2.0)
                    start = time.monotonic()
                    self.assertLess(time.monotonic() - start, 15)
                    t = time.monotonic()
                    self.assertGreater(time.monotonic() - t, 2, "waited")
                    self.assertGreaterEqual(time.monotonic() - t, 0)
                    spans = []
                    for i in range(50):
                        b = time.perf_counter()
                        emit(i)
                        spans.append(time.perf_counter() - b)
                    self.assertLess(statistics.median(spans), 0.005)
                    logged = time.monotonic() - t
                    print(f"took {logged}")
                    if time.monotonic() - t > 3:
                        self.fail("slow")
                    self.assertLessEqual(time.monotonic() - t, 4)
                    self.assertTrue(time.monotonic() - t < 5)
                    shown = time.monotonic() - t
                    print(shown)
                    self.assertGreater(6.0, shown)
                    both = time.monotonic() - t
                    self.assertTrue(7 > both > 0)
                    kept = []
                    kept.append(time.monotonic() - t)
                    log.info("%s", kept)
                    seen = time.monotonic() - t
                    print(seen)
                    record(seen)
                    self.assertFalse(time.monotonic() - t > 8)

                def timed(self):
                    t0 = time.perf_counter()
                    run()
                    took = time.perf_counter() - t0
                    return took
            """)})
        # an elapsed appended to a list (spans, kept) is a cost at the append: a measure needs a plain local name
        self.assertEqual(kinds(s, lang="py"), [(11, "cost", "upper-elapsed"), (13, "cost", "upper-elapsed"),
                                               (15, "cost", "lower-elapsed"), (16, "order", "elapsed-sign"),
                                               (21, "cost", "elapsed-use"), (23, "measure", "elapsed-logged"),
                                               (25, "cost", "upper-elapsed"), (27, "cost", "upper-elapsed"),
                                               (28, "cost", "upper-elapsed"), (31, "cost", "upper-elapsed"),
                                               (33, "cost", "band-elapsed"), (35, "cost", "elapsed-use"),
                                               (37, "cost", "elapsed-use"), (40, "cost", "upper-elapsed"),
                                               (45, "cost", "elapsed-use")])
        self.assertEqual([x["value_ms"] for x in s if x["kind"] == "upper-elapsed"], [2000, 15_000, 3000, 4000, 5000, 6000, 8000])

    def test_timeouts_alarms_selects_and_waits(self):
        s = census({"scripts/a_test.py": py("""
            LIMIT = 20


            def run_heavy(script, *, timeout=60):
                return subprocess.run(["bash", "-c", script], capture_output=True, timeout=timeout)


            class T(unittest.TestCase):
                def test_a(self):
                    p = subprocess.Popen(["sleep", "9"])
                    self.assertEqual(p.wait(timeout=30), 0)
                    signal.alarm(5)
                    signal.alarm(0)
                    select.select([fd], [], [], 2.5)
                    select.select([fd], [], [])
                    run_heavy("true", timeout=10)
                    subprocess.run(["x"], timeout=LIMIT)
                    timeout = sys.exc_info()[1]
                    if timeout == 3:
                        pass
                    subprocess.run(
                        ["y"],
                        timeout=45,
                    )
                    ev.wait(0.5)
                    t.join(0.5)
                    threading.Timer(1.5, stop).start()
                    p.wait(limit)
                    ", ".join(parts)
                    t.join()
            """)})
        self.assertEqual(kinds(s, lang="py"), [(9, "data", "def-default"), (10, "liveness", "timeout-arg"),
                                               (16, "liveness", "timeout-arg"), (17, "liveness", "alarm"),
                                               (18, "data", "deadline-clear"), (19, "liveness", "select-timeout"),
                                               (20, "misuse", "select-forever"), (21, "liveness", "timeout-arg"),
                                               (22, "liveness", "timeout-arg"), (28, "liveness", "timeout-arg"),
                                               (30, "liveness", "wait-arg"), (31, "liveness", "wait-arg"),
                                               (32, "liveness", "timer"), (33, "liveness", "wait-arg")])
        self.assertEqual([x["value_ms"] for x in s], [60_000, None, 30_000, 5000, 0, 2500, None, 10_000, None, 45_000,
                                                      500, 500, 1500, None])

    def test_data_uses_aliases_and_injected_deadlines(self):
        s = census({"scripts/a_test.py": py("""
            from time import sleep
            import time as clock


            class T(unittest.TestCase):
                def test_a(self):
                    old = time.time() - 300
                    os.utime(path, (old, old))
                    stamp = time.time() - 2 * 86400  # clock-data: an old cache entry
                    real, started = time.monotonic, []  # clock-data: no, an alias is never data
                    cr._deadline = time.monotonic() + cr.BUDGET
                    snippet = "time.Sleep(50 * time.Millisecond)"

                def test_b(self):
                    latest = time.time() + 2
                    tick()
                    if time.time() > latest:
                        self.fail("late")
            """)})
        self.assertEqual(sorted(kinds(s, lang="py")), [(6, "unattributed", "time-alias"), (7, "unattributed", "time-alias"),
                                                       (12, "unattributed", "time.time"), (14, "data", "marked"),
                                                       (15, "unattributed", "time-alias"), (16, "liveness", "deadline"),
                                                       (20, "liveness", "deadline")])
        self.assertEqual([x["value_ms"] for x in s if x["class"] == "liveness"], [None, 2000])
        self.assertFalse(any(x.get("data_marker") for x in s if x["kind"] == "time-alias"))

    def test_strings_and_comments_are_blanked_and_scope_is_the_tooling_tests(self):
        s = census({"scripts/a_test.py": py("""
            class T(unittest.TestCase):
                def test_a(self):
                    code = \"\"\"
                        time.Sleep(time.Second)
                        setTimeout(() => {}, 50)
                    \"\"\"
                    # time.sleep(1) in a comment
                    self.assertEqual(run(code, timeout=5), "ok")
                    page = "a\fb"
                    p.wait(timeout=None)
            """), "scripts/tool.py": "import time\ntime.sleep(1)\n", "other/b_test.py": "import time\ntime.sleep(1)\n"})
        self.assertEqual(kinds(s, lang="py"), [(13, "liveness", "timeout-arg"), (15, "liveness", "timeout-arg")])
        self.assertEqual({x["file"] for x in s}, {"scripts/a_test.py"})

    def test_unparsable_text_is_one_refused_site(self):
        s = census({"scripts/a_test.py": "import time\ndef f(:\n    time.sleep(1)\n"})
        self.assertEqual(kinds(s, lang="py"), [(2, "unattributed", "unparsable")])

    def test_bounds_behind_long_strings_and_multi_line_calls_are_seen(self):
        # Review round 2, M1: a line-based reader lost `timeout=` after a multi-line string, in a module-level call
        # spanning lines, inside a call whose result is assigned to a name called `timeout`, and a `p.wait(` whose
        # argument sits on the next line.
        s = census({"scripts/a_test.py": py("""
            SCRIPT = \"\"\"
            timeout=1
            \"\"\"
            OUT = subprocess.run(
                ["true"],
                timeout=45,
            )


            class T(unittest.TestCase):
                def test_a(self):
                    timeout = subprocess.run(["true"], timeout=5).returncode
                    p.wait(
                        5)
            """)})
        self.assertEqual(kinds(s, lang="py"), [(11, "liveness", "timeout-arg"), (17, "liveness", "timeout-arg"),
                                               (19, "liveness", "wait-arg")])

    def test_a_duration_parameter_is_data_only_when_every_use_is_a_bound(self):
        # Review round 2, M2 and S4: a one-line body is a body, not a default; forwarding through `**kw` or a
        # positional slot other than a wait's hides the bound (liveness); `p.communicate(None, t)` is a wait.
        s = census({"scripts/a_test.py": py("""
            def run(cmd, timeout=30): return subprocess.run(cmd, timeout=timeout)
            def fwd(cmd, timeout=30):
                return subprocess.run(cmd, **{"timeout": timeout})
            def pos(cmd, timeout=30):
                return helper(cmd, timeout)
            def comm(p, timeout=30):
                return p.communicate(None, timeout)
            def unused(cmd, timeout=30):
                return cmd


            class T(unittest.TestCase):
                def run_heavy(self, script, *, timeout=60):
                    return subprocess.run(["bash", "-c", script], timeout=timeout)

                def test_a(self):
                    q.get(True, 3)
                    t.join(limit)
                    d.get("k", {})
            """)})
        self.assertEqual(kinds(s, lang="py"), [(6, "data", "def-default"), (6, "liveness", "timeout-arg"),
                                               (7, "liveness", "def-default"), (9, "liveness", "def-default"),
                                               (11, "data", "def-default"), (12, "liveness", "wait-arg"),
                                               (13, "data", "def-default"), (18, "data", "def-default"),
                                               (19, "liveness", "timeout-arg"), (22, "liveness", "wait-arg")])

    def test_an_elapsed_time_is_a_cost_unless_it_is_only_logged(self):
        # Review round 2, M3, S1, S2 and N3: an append to an attribute, a conditional expression that fails, a
        # multi-line string whose lines start at column 0, a bare `assert`, `deadline - now()` compared, a window whose
        # remainder is only printed, and an exact comparison are all read from the tree, not from indentation.
        s = census({"scripts/a_test.py": py("""
            class T(unittest.TestCase):
                def test_a(self):
                    t0 = time.monotonic()
                    work()
                    self.seen.append(time.monotonic() - t0)
                    self.assertLess(self.seen[0], 5)

                def test_b(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    print(took) if took < 2 else self.fail("slow")

                def test_c(self):
                    t0 = time.monotonic()
                    code = \"\"\"
            x = 1
            \"\"\"
                    took = time.monotonic() - t0
                    self.assertLess(took, 3)

                def test_d(self):
                    t0 = time.monotonic()
                    d = time.monotonic() - t0
                    assert d < 4

                def test_e(self):
                    deadline = time.monotonic() + 9
                    tick()
                    self.assertGreater(deadline - time.monotonic(), 3)

                def test_f(self):
                    end = time.monotonic() + 2
                    left = end - time.monotonic()
                    print(left)

                def test_g(self):
                    t0 = time.monotonic()
                    self.assertEqual(time.monotonic() - t0, 2)
            """)})
        # the two `now() + x` of test_e and test_f are read back only in an elapsed: stamps, judged at the elapsed;
        # the append to `self.seen` is a cost at the append (round 4, M1: no following of lists)
        self.assertEqual(kinds(s, lang="py"), [(10, "cost", "elapsed-use"), (16, "cost", "upper-elapsed"),
                                               (24, "cost", "upper-elapsed"), (29, "cost", "upper-elapsed"),
                                               (34, "cost", "upper-elapsed"), (38, "measure", "elapsed-logged"),
                                               (43, "misuse", "exact-elapsed")])
        # `deadline - now() > 3` with `deadline = now() + 9` fails once 6 s have elapsed: an upper bound of 6 s
        self.assertEqual([x["value_ms"] for x in s], [None, 2000, 3000, 4000, 6000, None, 2000])

    def test_a_deadline_read_back_is_judged_as_the_elapsed_it_states(self):
        # Review round 3, M1: `deadline - now() > 0` is no sign check but « less than x elapsed »; `now() - (t0 + 5)`
        # is an elapsed offset; a deadline with another use is a window; a remainder only printed is a measure.
        s = census({"scripts/a_test.py": py("""
            class T(unittest.TestCase):
                def test_a(self):
                    limit = time.monotonic() + 5
                    run()
                    self.assertGreater(limit - time.monotonic(), 0)

                def test_b(self):
                    t0 = time.monotonic()
                    self.assertLess(time.monotonic() - (t0 + 5), 0)

                def test_c(self):
                    end = time.monotonic() + 2
                    tool.wait_until(end)
                    left = end - time.monotonic()
                    print(left)

                def test_d(self):
                    limit = time.monotonic() + 5
                    run()
                    assert limit - time.monotonic() > 0
            """)})
        self.assertEqual(kinds(s, lang="py"), [(10, "cost", "upper-elapsed"), (14, "cost", "upper-elapsed"),
                                               (17, "misuse", "timed-window"), (19, "measure", "elapsed-logged"),
                                               (25, "cost", "upper-elapsed")])
        self.assertEqual([x["value_ms"] for x in s], [5000, 5000, 2000, None, 5000])

    def test_a_default_forwarded_to_no_site_is_refused(self):
        # Review round 3, M2 and N6: the default is data only when the use is a site the scanner reports (`t.join(name)`,
        # `p.communicate(data, t)`, `q.get(block, t)`, `d.get(key, t)` are none); a default behind `/` pairs right.
        s = census({"scripts/a_test.py": py("""
            def stop(t, timeout=0.01): t.join(timeout)
            def talk(p, data, timeout=0.01):
                return p.communicate(data, timeout)
            def pull(q, block, timeout=0.01):
                return q.get(block, timeout)
            def look(d, timeout=0.01):
                return d.get("k", timeout)
            def okay(p, timeout=0.01):
                return p.communicate(None, timeout)
            def g(a, b=1, /, timeout=30):
                return run(a, timeout=timeout)
            """)})
        self.assertEqual(kinds(s, lang="py"), [(6, "liveness", "def-default"), (7, "liveness", "def-default"),
                                               (9, "liveness", "def-default"), (11, "liveness", "def-default"),
                                               (13, "data", "def-default"), (14, "liveness", "wait-arg"),
                                               (15, "data", "def-default"), (16, "liveness", "timeout-arg")])
        self.assertEqual([x["value_ms"] for x in s if x["line"] in (15, 16)], [30_000, None])

    def test_every_use_of_a_stored_elapsed_counts_wherever_it_is(self):
        # Review round 3, M3: a sign check beside another use, a use on an earlier line that a loop runs later, a use
        # in a nested function, an attribute list asserted in tearDown, a receiver use: all costs.
        s = census({"scripts/a_test.py": py("""
            class T(unittest.TestCase):
                def test_a(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    self.assertGreaterEqual(took, 0)
                    self.check_fast(took)

                def test_b(self):
                    t0 = time.monotonic()
                    took = 0
                    while took < 5:
                        step()
                        took = time.monotonic() - t0
                    print(took)

                def test_c(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    print(took)
                    def check():
                        self.assertLess(took, 2)
                    check()

                def test_d(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    self.check_fast(took).log("done")

                def setUp(self):
                    self.spans = []

                def test_e(self):
                    t = time.monotonic()
                    def cb():
                        self.spans.append(time.monotonic() - t)
                        print(self.spans)
                    cb()

                def tearDown(self):
                    if self.spans:
                        self.assertLess(max(self.spans), 2)
            """)})
        self.assertEqual(kinds(s, lang="py"), [(9, "cost", "elapsed-use"), (16, "cost", "lower-elapsed"),
                                               (26, "cost", "upper-elapsed"), (31, "cost", "elapsed-use"),
                                               (40, "cost", "elapsed-use")])

    def test_a_measure_or_an_order_needs_its_proof(self):
        # Review round 4, M1 and M2: a measure is a plain local name whose every load is a log argument (an append,
        # a module list, a callback's list, a class attribute, a nested log call are costs); an order is a plain
        # `now() - start` on a pure stamp, compared with zero and used nowhere else; a deadline set in an enclosing
        # function or the module is found from a nested function.
        s = census({"scripts/a_test.py": py("""
            SPANS = []
            LIMIT = time.monotonic() + 5


            class T(unittest.TestCase):
                def test_a(self):
                    t0 = time.monotonic()
                    spans = []
                    for _ in range(3):
                        took = time.monotonic() - t0
                        print(took)
                        spans.append(took)
                    self.assertLess(max(spans), 0.005)

                def test_b(self):
                    t0 = time.monotonic()
                    SPANS.append(time.monotonic() - t0)
                    print(SPANS)

                def test_c(self):
                    t0 = time.monotonic()
                    spans = []
                    def cb():
                        spans.append(time.monotonic() - t0)
                    cb()
                    self.assertLess(max(spans), 2)

                @classmethod
                def setUpClass(cls):
                    cls.t0 = time.monotonic()
                    cls.took = time.monotonic() - cls.t0
                    print(cls.took)

                def test_d(self):
                    def check():
                        self.assertLess(time.monotonic() - LIMIT, 0)
                    check()

                def test_e(self):
                    limit = time.monotonic() + 5
                    def check():
                        self.assertLess(time.monotonic() - limit, 0)
                    check()

                def test_f(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    self.assertTrue(took >= 0 and fast(took))

                def test_g(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    print(fmt(took))

                def test_h(self):
                    global took
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    print(took)

                def test_i(self):
                    t0 = time.monotonic()
                    spent = time.monotonic() - t0
                    print(spent)
                    spent = other()

                def test_j(self):
                    limit = t0 + 5
                    self.assertLess(time.monotonic() - limit, 0)

                def test_k(self):
                    start = time.monotonic()
                    start = other()
                    self.assertLess(time.monotonic() - start, 0)


            T0 = time.monotonic()
            TOOK = time.monotonic() - T0
            print(TOOK)
            """)})
        self.assertEqual(kinds(s, lang="py"), [(15, "cost", "elapsed-use"), (22, "cost", "elapsed-use"),
                                               (29, "cost", "elapsed-use"), (36, "cost", "elapsed-use"),
                                               (41, "cost", "upper-elapsed"), (47, "cost", "upper-elapsed"),
                                               (52, "cost", "elapsed-use"), (57, "cost", "elapsed-use"),
                                               (63, "cost", "elapsed-use"), (68, "cost", "elapsed-use"),
                                               (74, "cost", "elapsed-use"), (79, "cost", "elapsed-use"),
                                               (83, "cost", "elapsed-use")])
        self.assertEqual([x["value_ms"] for x in s], [None, None, None, None, 5000, 5000, None, None, None, None, None, None, None])

    def test_a_stamp_is_consumed_only_by_elapsed_reads(self):
        # Review round 4, M3: `start = now()` is accounted only when every load of the name is inside an elapsed;
        # a stamp also compared with another stamp (`mid - start`) keeps its token, and so does the other stamp.
        s = census({"scripts/a_test.py": py("""
            class T(unittest.TestCase):
                def test_a(self):
                    start = time.monotonic()
                    one()
                    mid = time.monotonic()
                    total = time.monotonic() - start
                    print(total)
                    self.assertLess(mid - start, 2)

                def test_b(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    print(took)
                    self.assert_within(t0, 2)
            """)})
        self.assertEqual(kinds(s, lang="py"), [(8, "unattributed", "time.monotonic"), (10, "unattributed", "time.monotonic"),
                                               (11, "measure", "elapsed-logged"), (16, "unattributed", "time.monotonic"),
                                               (17, "measure", "elapsed-logged")])

    def test_module_aliases_lambda_defaults_steps_and_joins(self):
        # Review round 4, S1, S4 and S5: `import signal as sig` reaches `sig.alarm`; a lambda's `timeout=` default
        # forwarded to a positional slot is refused; a range with a step counts its iterations; a string join with a
        # literal first argument is no wait; a remainder's bound keeps its arithmetic grouped.
        s = census({"scripts/a_test.py": py("""
            import os
            import signal as sig


            class T(unittest.TestCase):
                def test_a(self):
                    os.path.join("/tmp", name)
                    os.sep.join("ab")
                    sig.alarm(5)
                    for _ in range(0, 100, 5):
                        if ready():
                            break
                        time.sleep(1)
                    limit = time.monotonic() + 5
                    self.assertGreater(limit - time.monotonic(), 2 + 1)
                    f = lambda cmd, timeout=5: tool(cmd, timeout)
                    g = lambda cmd, timeout=6: tool(cmd, timeout=timeout)
            """)})
        self.assertEqual(kinds(s, lang="py"), [(14, "liveness", "alarm"), (18, "liveness", "count-poll"),
                                               (20, "cost", "upper-elapsed"), (21, "liveness", "def-default"),
                                               (22, "data", "def-default"), (22, "liveness", "timeout-arg")])
        self.assertEqual([x["value_ms"] for x in s], [5000, 20_000, 2000, 5000, 6000, None])

    def test_every_region_of_the_tree_is_visited(self):
        # Review round 3, M4 and S3: a class body, a decorator, a parameter default expression, a `match` case, a
        # lambda, a Timer by keyword, an alarm imported by name.
        s = census({"scripts/a_test.py": py("""
            class T(unittest.TestCase):
                OUT = subprocess.run(["true"], timeout=5)
                p.wait(5)
                threading.Timer(3, f).start()

                @unittest.skipUnless(subprocess.run(["true"], timeout=6).returncode == 0, "x")
                def test_a(self, x=subprocess.run(["x"], timeout=7)):
                    match mode:
                        case "a":
                            subprocess.run(["y"], timeout=8)
                            signal.alarm(3)
                    f = lambda: time.sleep(1)
                    threading.Timer(interval=4, function=f)
            from signal import alarm
            alarm(2)
            """)})
        self.assertEqual(kinds(s, lang="py"), [(7, "liveness", "timeout-arg"), (8, "liveness", "wait-arg"),
                                               (9, "liveness", "timer"), (11, "liveness", "timeout-arg"),
                                               (12, "liveness", "timeout-arg"), (15, "liveness", "timeout-arg"),
                                               (16, "liveness", "alarm"), (17, "misuse", "sleep"),
                                               (18, "liveness", "timer"), (20, "liveness", "alarm")])

    def test_a_bound_nested_in_an_elapsed_and_the_module_as_a_value_are_seen(self):
        # Review round 3, M5 and M6, N6: only the clock read is consumed by an elapsed; `clk = time`, a default `time`,
        # `getattr(time, …)` are refused aliases; a `clock-data:` inside a string is no marker.
        s = census({"scripts/a_test.py": py("""
            class T(unittest.TestCase):
                def test_a(self):
                    self.assertGreaterEqual(time.time() - float(subprocess.check_output(["date"], timeout=5)), 0)

                def test_b(self):
                    clk = time
                    clk.sleep(5)

                def test_c(self, clock=time):
                    getattr(time, "sleep")(5)
                    raw = time.time(); s = "clock-data: no"
            """)})
        self.assertEqual(kinds(s, lang="py"), [(8, "cost", "lower-elapsed"), (8, "liveness", "timeout-arg"),
                                               (11, "unattributed", "time-alias"), (14, "unattributed", "time-alias"),
                                               (15, "unattributed", "time-alias"), (16, "unattributed", "time.time")])

    def test_windows_stay_windows_and_with_blocks_are_read_once(self):
        # Review round 3, S1, S4 and N6: a loop on the clock alone, written as a remainder or a negation, or followed
        # by a conditional raise, is a timed window; a `with` header is not its body; an inner loop's break does not
        # leave the outer loop.
        s = census({"scripts/a_test.py": py("""
            class T(unittest.TestCase):
                def test_a(self):
                    end = time.monotonic() + 2
                    while end - time.monotonic() > 0:
                        time.sleep(0.1)

                def test_b(self):
                    end = time.monotonic() + 2
                    while not time.monotonic() >= end:
                        time.sleep(0.1)

                def test_c(self):
                    end = time.monotonic() + 2
                    while time.monotonic() < end:
                        time.sleep(0.1)
                    if broken():
                        raise RuntimeError("x")

                def test_d(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    with self.subTest():
                        self.assertLess(took, 2)

                def test_e(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    with lock:
                        print(took)

                def test_f(self):
                    for _ in range(3):
                        for x in y:
                            break
                        time.sleep(5)

                def test_g(self):
                    end = time.monotonic() + 2
                    while running and time.monotonic() < end:
                        time.sleep(0.1)
                    end = time.monotonic() + 3
                    while int(time.monotonic()) < int(end):
                        time.sleep(0.1)
                    end = time.monotonic() + 4
                    while time.monotonic() < end:
                        time.sleep(0.1)
                    else:
                        self.fail("late")
                    end = time.monotonic() + 5
                    if time.monotonic() > end:
                        log.info("late")
            """)})
        # round 4, S3: a state held in a name is a state; a call around the clock is the clock test; a name reused
        # for a second window is judged from its own line; an `if` on a deadline that does not fail is a window
        self.assertEqual(kinds(s, lang="py"), [(8, "misuse", "timed-window"), (10, "misuse", "sleep"),
                                               (13, "misuse", "timed-window"), (15, "misuse", "sleep"),
                                               (18, "misuse", "timed-window"), (20, "misuse", "sleep"),
                                               (28, "cost", "upper-elapsed"), (32, "measure", "elapsed-logged"),
                                               (40, "misuse", "sleep"), (43, "liveness", "deadline"),
                                               (45, "interval", "poll-interval"), (46, "misuse", "timed-window"),
                                               (48, "misuse", "sleep"), (49, "liveness", "deadline"),
                                               (51, "interval", "poll-interval"), (54, "misuse", "timed-window")])
        self.assertEqual([x.get("link") for x in s if x["kind"] == "poll-interval"], [43, 49])

    def test_stamps_logs_and_windows_are_proved_over_every_store_and_load(self):
        # Review round 5, M1-M3 and S1-S5, S7: a start changed by `+=` (plain, attribute, nonlocal) is no pure stamp;
        # a stamp or deadline is consumed only when every load, in every function of a `global` name, through any
        # receiver of an attribute, on any line (a nested def above, a helper), is an elapsed; a log hides no call
        # (`.label` after a call, a format spec, `round(...)`, a `self.log` helper, a value shown in an assertion
        # message); a class body in a function is no local; a deadline's test consumes only the clock reads compared
        # with it; each branch's deadline has its own life; a deadline extended inside its loop is judged by it; a
        # constant or `t < end` is no state; a loop's `else:` is no poll; an augmented deadline has no value.
        s = census({"scripts/a_test.py": py("""

            class Run:
                def __init__(self):
                    self.start = time.monotonic()

                def report(self):
                    print(time.monotonic() - self.start)


            class T(unittest.TestCase):
                def test_a(self):
                    start = time.monotonic()
                    start += 5
                    run()
                    self.assertLess(time.monotonic() - start, 0)

                def test_b(self):
                    r = Run()
                    r.report()
                    self.assert_within(r.start, 2)

                def test_c(self):
                    global begun
                    begun = time.monotonic()
                    took = time.monotonic() - begun
                    print(took)

                def tearDown(self):
                    self.assert_within(begun, 2)

                def test_d(self):
                    def pending():
                        return tool.poll(until=end)
                    end = time.monotonic() + 5
                    left = end - time.monotonic()
                    print(left)
                    pending()

                def test_e(self):
                    global limit
                    limit = time.monotonic() + 5
                    left = limit - time.monotonic()
                    print(left)

                def helper(self):
                    tool.wait_until(limit)

                def test_f(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    print(self.check_fast(took).label)
                    took2 = time.monotonic() - t0
                    print(f"{x:{self.check_fast(took2)}}")
                    took3 = round(time.monotonic() - t0, 2)
                    print(took3)
                    took4 = time.monotonic() - t0
                    self.log(took4)
                    took5 = time.monotonic() - t0
                    self.assertGreaterEqual(took5, 0, f"{took5}")

                def test_g(self):
                    t0 = time.monotonic()
                    class R:
                        took = time.monotonic() - t0
                        print(took)
                    self.assertLess(R.took, 2)

                def test_h(self):
                    t0 = time.monotonic()
                    end = time.monotonic() + 60
                    while pending() and time.monotonic() < end and time.monotonic() - t0 < 2:
                        time.sleep(0.1)
                    else:
                        time.sleep(5)

                def test_i(self):
                    if slow:
                        end = time.monotonic() + 60
                    else:
                        end = time.monotonic() + 5
                    while pending() and time.monotonic() < end:
                        time.sleep(0.1)
                    end = time.monotonic() + 5
                    while pending() and time.monotonic() < end:
                        if done():
                            end = time.monotonic() + 5
                        time.sleep(0.1)

                def test_j(self):
                    end = time.monotonic() + 2
                    while time.monotonic() < end and True:
                        time.sleep(0.1)
                    t = time.monotonic()
                    while t < end:
                        time.sleep(0.1)
                        t = time.monotonic()
                    cap = time.monotonic() + 5
                    cap += 60
                    self.assertGreater(cap - time.monotonic(), 0)

                def test_k(self):
                    end = time.monotonic() + 2
                    left = end - time.monotonic()
                    print(left)
                    end = time.monotonic() + 3
                    tool.wait_until(end)

                def test_l(self):
                    start = time.monotonic()
                    def cb():
                        nonlocal start
                        start += 1
                    cb()
                    self.assertLess(time.monotonic() - start, 0)
            
            """)})
        self.assertEqual(kinds(s, lang="py"), [(8, "unattributed", "time.monotonic"), (11, "cost", "elapsed-use"), (19, "cost", "elapsed-use"),
                                               (28, "unattributed", "time.monotonic"), (29, "measure", "elapsed-logged"), (38, "misuse", "timed-window"),
                                               (39, "measure", "elapsed-logged"), (45, "misuse", "timed-window"), (46, "measure", "elapsed-logged"),
                                               (54, "cost", "elapsed-use"), (56, "cost", "elapsed-use"), (58, "cost", "elapsed-use"),
                                               (60, "cost", "elapsed-use"), (62, "cost", "elapsed-use"), (68, "cost", "elapsed-use"),
                                               (74, "liveness", "deadline"), (75, "cost", "lower-elapsed"), (76, "interval", "poll-interval"),
                                               (78, "misuse", "sleep"), (82, "liveness", "deadline"), (84, "liveness", "deadline"),
                                               (86, "interval", "poll-interval"), (87, "liveness", "deadline"), (90, "liveness", "deadline"),
                                               (91, "interval", "poll-interval"), (94, "misuse", "timed-window"), (96, "misuse", "sleep"),
                                               (97, "unattributed", "time.monotonic"), (99, "misuse", "sleep"), (100, "unattributed", "time.monotonic"),
                                               (103, "cost", "upper-elapsed"), (106, "misuse", "timed-window"), (107, "measure", "elapsed-logged"),
                                               (109, "misuse", "timed-window"), (118, "cost", "elapsed-use")])
        self.assertEqual([x["value_ms"] for x in s], [None, None, None, None, None, 5000, None, 5000, None, None, None, None, None, None, None, 60_000, 2000, 100, 5000, 60_000, 5000, 100, 5000, 5000, 100, 2000, 100, None, 100, None, None, 2000, None, 3000, None])
        self.assertEqual([(x["line"], x.get("link")) for x in s if x["kind"] == "poll-interval"], [(76, 74), (86, 84), (91, 87)])

    def test_bindings_and_operands_are_proofs_too(self):
        # Review round 6, M1, M2, S1, S3: a name bound by a parameter, an import or `except … as` is a store of
        # unknown value (no pure stamp, and the first scope that binds the name is the one judged: an unrelated
        # local of another test never lends its purity); a stamp or a deadline handed to a call inside its elapsed
        # (`now() - tool.wait_until(end)`) is not consumed by it; a log hides no walrus, `super()` or `T.log(self, …)`;
        # a nested def's parameter named like a deadline hides it from the poll interval; a `global` stored elapsed,
        # a second value under the name and a value in a log's receiver (`logs[took].info`) are costs.
        s = census({"scripts/a_test.py": py("""
            class T(unittest.TestCase):
                def check_before(self, start):
                    self.assertLess(time.monotonic() - start, 0)

                def test_a(self):
                    self.check_before(tool.began() + 5)

                def test_b(self):
                    start = time.monotonic()
                    run()
                    took = time.monotonic() - start
                    print(took)

                def test_c(self):
                    start = time.monotonic()
                    from tool import began_plus_5 as start
                    run()
                    self.assertLess(time.monotonic() - start, 0)

                def test_d(self):
                    start = time.monotonic()
                    try:
                        run()
                    except Slow as start:
                        pass
                    self.assertLess(time.monotonic() - start, 0)

                def test_e(self):
                    end = time.monotonic() + 5
                    waited = time.monotonic() - tool.wait_until(end)
                    print(waited)

                def test_f(self):
                    start = time.monotonic()
                    run()
                    took = time.monotonic() - self.assert_within(start, 2)
                    print(took)

                def test_g(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    print(d := took)
                    self.assertLess(d, 2)

                def test_h(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    super().log(took)

                def test_i(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    T.log(self, took)

                def test_j(self):
                    end = time.monotonic() + 5
                    while pending() and time.monotonic() < end:
                        time.sleep(0.1)
                    def spin(end):
                        while running(end):
                            time.sleep(3)
                    spin(3)

                def test_k(self):
                    global took_all
                    t0 = time.monotonic()
                    took_all = time.monotonic() - t0
                    print(took_all)

                def test_l(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    print(took)
                    took = other()
                    print(took)

                def test_m(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    logs[took].info("slot")
            """)})
        self.assertEqual(kinds(s, lang="py"), [(8, "cost", "elapsed-use"), (16, "measure", "elapsed-logged"), (23, "cost", "elapsed-use"),
                                               (31, "cost", "elapsed-use"), (34, "misuse", "timed-window"), (35, "measure", "elapsed-logged"),
                                               (39, "unattributed", "time.monotonic"), (41, "measure", "elapsed-logged"), (46, "cost", "elapsed-use"),
                                               (52, "cost", "elapsed-use"), (57, "cost", "elapsed-use"), (61, "liveness", "deadline"),
                                               (63, "interval", "poll-interval"), (66, "misuse", "sleep"), (72, "cost", "elapsed-use"),
                                               (77, "cost", "elapsed-use"), (84, "cost", "elapsed-use")])
        self.assertEqual([x["value_ms"] for x in s], [None, None, None, None, 5000, None, None, None, None, None, None, 5000, 100, 3000, None, None, None])
        self.assertEqual([(x["line"], x.get("link")) for x in s if x["kind"] == "poll-interval"], [(63, 61)])

    def test_every_row_of_the_binding_catalogue_holds(self):
        # Review round 7, S1-S5: each binder of the plan's « Catalogue of bindings » on a stamp's name makes the
        # start impure (a type parameter binds in its def's own annotation scope and leaves the stamp pure); the
        # first scope that binds the name itself is judged (a nested function's local is its own; a name no scope
        # binds, a star import's, is impure); an order stands on a plain name only (an attribute may be set by a
        # tool); a deadline rebound before a loop no longer bounds it; a log handed `self` by keyword is a helper; a
        # membership test beside zero is another use; a chained alias (`nap = rest = time.sleep`) binds both names.
        s = census({"scripts/a_test.py": py("""
            from tool import *

            class T(unittest.TestCase):
                def test_for(self):
                    start = time.monotonic()
                    for start in tool.limits():
                        self.assertLess(time.monotonic() - start, 0)

                def test_with(self):
                    start = time.monotonic()
                    with tool.limit() as start:
                        self.assertLess(time.monotonic() - start, 0)

                def test_tuple(self):
                    start = time.monotonic()
                    start, b = tool.pair()
                    self.assertLess(time.monotonic() - start, 0)

                def test_starred(self):
                    start = time.monotonic()
                    a, *start = tool.pair()
                    self.assertLess(time.monotonic() - start, 0)

                def test_annotated(self):
                    start = time.monotonic()
                    start: float = tool.limit()
                    self.assertLess(time.monotonic() - start, 0)

                def test_comprehension(self):
                    start = time.monotonic()
                    self.assertTrue(all([time.monotonic() - start <= 0 for start in tool.limits()]))

                def test_walrus(self):
                    start = time.monotonic()
                    if (start := tool.limit()):
                        self.assertLess(time.monotonic() - start, 0)

                def test_del(self):
                    start = time.monotonic()
                    del start
                    self.assertLess(time.monotonic() - start, 0)

                def test_lambda(self):
                    start = time.monotonic()
                    check(lambda start: time.monotonic() - start <= 0)

                def test_import(self):
                    start = time.monotonic()
                    import start
                    self.assertLess(time.monotonic() - start, 0)

                def test_def(self):
                    start = time.monotonic()
                    def start():
                        pass
                    self.assertLess(time.monotonic() - start, 0)

                def test_class(self):
                    start = time.monotonic()
                    class start:
                        pass
                    self.assertLess(time.monotonic() - start, 0)

                def test_match_as(self):
                    start = time.monotonic()
                    match tool.got():
                        case start:
                            self.assertLess(time.monotonic() - start, 0)

                def test_match_star(self):
                    start = time.monotonic()
                    match tool.got():
                        case [*start]:
                            self.assertLess(time.monotonic() - start, 0)

                def test_match_mapping(self):
                    start = time.monotonic()
                    match tool.got():
                        case {**start}:
                            self.assertLess(time.monotonic() - start, 0)

                def test_type_var(self):
                    start = time.monotonic()
                    def f[start](x):
                        pass
                    self.assertLess(time.monotonic() - start, 0)

                def test_type_var_tuple(self):
                    start = time.monotonic()
                    def f[*start](x):
                        pass
                    self.assertLess(time.monotonic() - start, 0)

                def test_param_spec(self):
                    start = time.monotonic()
                    def f[**start](x):
                        pass
                    self.assertLess(time.monotonic() - start, 0)

                def test_type_alias(self):
                    start = time.monotonic()
                    type start = int
                    self.assertLess(time.monotonic() - start, 0)

                def test_nested_binding_is_its_own(self):
                    def worker():
                        begun = time.monotonic()
                        run()
                        took = time.monotonic() - begun
                        print(took)
                    worker()
                    self.assertLess(time.monotonic() - begun, 0)

                def test_star_import_name(self):
                    self.assertLess(time.monotonic() - limit, 0)

                def test_attribute_set_by_a_tool(self):
                    job = tool.launch(lease=5)
                    self.assertLess(time.monotonic() - job.expires, 0)

                def test_attribute_stamp(self):
                    self.expires = time.monotonic()
                    took = time.monotonic() - self.expires
                    print(took)

                def test_deadline_rebound(self):
                    end = time.monotonic() + 5
                    while pending() and time.monotonic() < end:
                        time.sleep(0.1)
                    end = tool.rounds()
                    while running(end):
                        time.sleep(3)

                def test_self_by_keyword(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    T.log(value=took, case=self)

                def test_membership(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    self.assertTrue(0 <= took in FAST)

                def test_chained_alias(self):
                    nap = rest = time.sleep
                    nap(700)
                    rest(3)

                def test_membership_direct(self):
                    t0 = time.monotonic()
                    self.assertTrue(0 <= time.monotonic() - t0 in FAST)

                def test_nested_def_above(self):
                    def spin(end):
                        while running(end):
                            time.sleep(3)
                    end = time.monotonic() + 5
                    while pending() and time.monotonic() < end:
                        time.sleep(0.1)
                    spin(3)
            """)})
        self.assertEqual(kinds(s, lang="py"), [(12, "cost", "elapsed-use"), (17, "cost", "elapsed-use"), (22, "cost", "elapsed-use"),
                                               (27, "cost", "elapsed-use"), (32, "cost", "elapsed-use"), (36, "cost", "elapsed-use"),
                                               (41, "cost", "elapsed-use"), (46, "cost", "elapsed-use"), (50, "cost", "elapsed-use"),
                                               (55, "cost", "elapsed-use"), (61, "cost", "elapsed-use"), (67, "cost", "elapsed-use"),
                                               (73, "cost", "elapsed-use"), (79, "cost", "elapsed-use"), (85, "cost", "elapsed-use"),
                                               (91, "order", "elapsed-sign"), (97, "order", "elapsed-sign"), (103, "order", "elapsed-sign"),
                                               (108, "cost", "elapsed-use"), (114, "measure", "elapsed-logged"), (117, "cost", "elapsed-use"),
                                               (120, "cost", "elapsed-use"), (124, "cost", "elapsed-use"), (128, "measure", "elapsed-logged"),
                                               (132, "liveness", "deadline"), (134, "interval", "poll-interval"), (137, "misuse", "sleep"),
                                               (141, "cost", "elapsed-use"), (146, "cost", "elapsed-use"), (151, "stub", "hang-stub"),
                                               (152, "misuse", "sleep"), (156, "cost", "elapsed-use"), (161, "misuse", "sleep"),
                                               (162, "liveness", "deadline"), (164, "interval", "poll-interval")])
        self.assertEqual([x["value_ms"] for x in s], [None, None, None, None, None, None, None, None, None, None, None, None, None, None, None, 0, 0, 0, None, None, None, None, None, None, 5000, 100, 3000, None, None, 700_000, 3000, None, 3000, 5000, 100])
        self.assertEqual([(x["line"], x.get("link")) for x in s if x["kind"] == "poll-interval"], [(134, 132), (164, 162)])

    def test_async_headers_account_their_own_line_and_a_huge_literal_is_no_duration(self):
        # /simplify review of TB2a, correctness observations 2 and 3: an `async with`, an `async for` and a
        # `try … except*` are compound statements like their plain forms (their header is their own text, not
        # their body), and `time.sleep(10**400)` is a sleep of no literal value, not a crash of the census.
        accounted: dict = {}
        s = census({"scripts/a_test.py": py("""
            class T(unittest.IsolatedAsyncioTestCase):
                async def test_a(self):
                    async with tool.lease(timeout=5) as lease:
                        started = time.monotonic()
                        tool.record(started)
                    async for item in tool.items(timeout=2):
                        run()
                    try:
                        run()
                    except* tool.slow(timeout=1):
                        pass
                    time.sleep(10**400)
            """)}, accounted)
        self.assertEqual(kinds(s, lang="py"), [(8, "liveness", "timeout-arg"), (9, "unattributed", "time.monotonic"),
                                               (11, "liveness", "timeout-arg"), (15, "liveness", "timeout-arg"),
                                               (17, "misuse", "sleep")])
        self.assertEqual([x["value_ms"] for x in s], [5000, None, 2000, 1000, None])
        # code review, S8: the proof of the headers is what they account for: their own line, never their body
        # (`tool.record(started)` on line 10, `run()` on 12 and 14, `pass` on 16 stay unaccounted)
        self.assertEqual(accounted["scripts/a_test.py"], [8, 9, 11, 15, 17])

    def test_the_code_review_shapes_classify_without_a_crash(self):
        # Blind code review of TB2a (M1, S1, S2, S4-S7). M1: a module-level `def` or `class`, or a `def` in a `match`
        # case, named in an elapsed's operand used to crash the census (their parent has no line). S1: the bound of a
        # sum is the sum of its literals plus the deadline's own x. S2: a deadline rebound inside its loop, or a
        # `global`/`nonlocal` one bound elsewhere in the file, no longer bounds the loop's sleep. S4: a `not` around a
        # comparison reverses its reading. S5: a stored elapsed is judged at its first comparison by position, and a
        # second value stored under the name makes each store a cost. S6: a `return` in a nested loop leaves the
        # counted loop; an `async for`'s `break` does not. S7: a power is no literal duration (and never evaluated).
        s = census({"scripts/a_test.py": py("""
            def mtime(p):
                return 0


            class Rec:
                t = 0


            end = time.monotonic() + 5
            def end(): pass


            class T(unittest.TestCase):
                def test_module_binders(self):
                    print(time.time() - mtime("x"))
                    self.assertLess(time.time() - Rec.t, 5)
                    while pending() and time.monotonic() < end:
                        time.sleep(1)
                    match self.x:
                        case 1:
                            def start(): pass
                    self.assertLess(time.time() - start, 5)
                def test_sums(self):
                    t0 = time.monotonic()
                    self.assertLess(time.monotonic() - (t0 + 1 + 2), 4)
                    end = time.monotonic() + 5
                    self.assertGreater(end + 1 - time.monotonic(), 0)
                    self.assertLess(time.monotonic() - (end + 1), 2)
                def test_rebound_in_loop(self):
                    end = time.monotonic() + 5
                    while pending() and time.monotonic() < end:
                        end = tool.rounds()
                        time.sleep(3)
                def test_nonlocal(self):
                    stop = time.monotonic() + 5
                    def push():
                        nonlocal stop
                        stop = tool.never()
                    push()
                    while pending() and time.monotonic() < stop:
                        time.sleep(3)
                def test_global(self):
                    global until
                    until = time.monotonic() + 5
                    push()
                    while pending() and time.monotonic() < until:
                        time.sleep(3)
                def test_not(self):
                    t0 = time.monotonic()
                    assert not time.monotonic() - t0 > 8
                    self.assertTrue(not time.monotonic() - t0 > 8)
                    if not time.monotonic() - t0 < 8:
                        self.fail()
                def test_first_comparison(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    if strict:
                        self.assertLess(took, 5)
                    self.assertGreater(took, 1)
                def test_two_values(self):
                    t0 = time.monotonic()
                    took = time.monotonic() - t0
                    self.assertLess(took, 5)
                    took = time.monotonic() - t0
                    self.assertGreater(took, 1)
                def test_nested_return(self):
                    for _ in range(5):
                        for w in ws():
                            if w.ok:
                                return
                        time.sleep(1)
                    raise X
                async def test_async_break(self):
                    for _ in range(5):
                        async for w in ws():
                            break
                        time.sleep(1)
                def test_power(self):
                    time.sleep(9**9**9)
                def test_deadline_plus_name(self):
                    end = time.monotonic() + 5
                    self.assertGreater(end + slack - time.monotonic(), 0)
                def test_rebound_in_else(self):
                    end = time.monotonic() + 5
                    while pending() and time.monotonic() < end:
                        time.sleep(0.1)
                    else:
                        end = None


            def push():
                global until
                until = tool.never()
            """)})
        self.assertEqual(kinds(s, lang="py"), [
            (14, "liveness", "deadline"), (20, "cost", "elapsed-use"), (21, "cost", "upper-elapsed"),
            (23, "misuse", "sleep"), (27, "cost", "upper-elapsed"),  # the module deadline, rebound by `def end`
            (30, "cost", "upper-elapsed"), (32, "cost", "upper-elapsed"), (33, "cost", "upper-elapsed"),
            (35, "liveness", "deadline"), (38, "misuse", "sleep"),  # rebound inside the loop
            (40, "liveness", "deadline"), (46, "misuse", "sleep"),  # `nonlocal`, bound by the nested def
            (49, "liveness", "deadline"), (52, "misuse", "sleep"),  # `global`, bound by a module-level def
            (55, "cost", "upper-elapsed"), (56, "cost", "upper-elapsed"), (57, "cost", "upper-elapsed"),
            (63, "cost", "band-elapsed"),  # at the first comparison by position, inside the `if`
            (67, "cost", "elapsed-use"), (69, "cost", "elapsed-use"),  # two values under one name
            (76, "liveness", "count-poll"), (82, "misuse", "sleep"), (84, "misuse", "sleep"),
            (87, "cost", "upper-elapsed"),  # round 2, S1b: a deadline plus an unknown name has no value
            (89, "liveness", "deadline"), (91, "interval", "poll-interval")])  # round 2, S2b: the `else:` runs after
        self.assertEqual([(x["line"], x["expr"], x["value_ms"]) for x in s if x["line"] in (30, 32, 33, 55, 56, 57, 63, 76, 84, 87)],
                         [(30, "(1 + 2) + (4)", 7000), (32, "(5 + 1) - (0)", 6000), (33, "(5 + 1) + (2)", 8000),
                          (55, "8", 8000), (56, "8", 8000), (57, "8", 8000), (63, "1, 5", None),
                          (76, "range(5) * (1)", 5000), (84, "9 ** 9 ** 9", None), (87, "(end + slack) - (0)", None)])
        self.assertEqual([(x["line"], x["link"]) for x in s if x["kind"] == "poll-interval"], [(91, 89)])

    def test_a_clock_reached_through_any_alias_form_is_read(self):
        # Review round 2, S4: `import os, time as clock`, `from time import sleep as nap`, a module alias used
        # through an attribute, and the sleep-through-alias is a misuse like a direct one.
        s = census({"scripts/a_test.py": py("""
            import os, time as clock
            from time import sleep as nap


            class T(unittest.TestCase):
                def test_a(self):
                    clock.sleep(3)
                    nap(1)
                    t0 = clock.monotonic()
                    self.assertLess(clock.monotonic() - t0, 7)
            """)})
        self.assertEqual(kinds(s, lang="py"), [(12, "misuse", "sleep"), (13, "misuse", "sleep"),
                                               (15, "cost", "upper-elapsed")])

    def test_each_site_names_its_enclosing_test_or_none(self):
        # TB1c1: a bound is declared in a test the row can name and the harness runs: a `test*` method of a module-level
        # TestCase (unittest.TestCase, a bare TestCase, or a module-level class deriving from one), as `Class.method`
        # (unittest's prefix and its loader's unit); a helper, setUp, a module-level `test_*` function (unittest never
        # runs it), a nested function, a method under an `if`, a class nested in a function or in a class, a class the
        # loader never collects, or a module-level statement is outside a test.
        s = census({"scripts/a_test.py": py("""
            from unittest import TestCase


            def test_free():
                subprocess.run(["x"], timeout=5)


            def helper():
                subprocess.run(["x"], timeout=6)


            class T(unittest.TestCase):
                def setUp(self):
                    subprocess.run(["x"], timeout=7)

                def test_a(self):
                    subprocess.run(["x"], timeout=8)

                def run_it(self):
                    subprocess.run(["x"], timeout=9)

                def testLegacy(self):
                    subprocess.run(["x"], timeout=10)

                def test_nested(self):
                    def inner():
                        subprocess.run(["x"], timeout=12)
                    inner()

                if True:
                    def test_under_if(self):
                        subprocess.run(["x"], timeout=13)

                class Inner(unittest.TestCase):
                    def test_inner(self):
                        subprocess.run(["x"], timeout=14)


            class Base(TestCase):
                pass


            class Derived(Base):
                def test_d(self):
                    subprocess.run(["x"], timeout=15)


            class Plain(dict):
                def test_p(self):
                    subprocess.run(["x"], timeout=16)


            def make():
                class Local(unittest.TestCase):
                    def test_l(self):
                        subprocess.run(["x"], timeout=17)
                return Local

            subprocess.run(["x"], timeout=11)
            """)})
        self.assertEqual([(x["func"], x["test"]) for x in s],
                         [("test_free", None), ("helper", None), ("setUp", None), ("test_a", "T.test_a"),
                          ("run_it", None), ("testLegacy", "T.testLegacy"), ("inner", None), ("test_under_if", None),
                          ("test_inner", None), ("test_d", "Derived.test_d"), ("test_p", None), ("test_l", None),
                          ("", None)])

    def test_each_site_takes_the_cap_of_the_test_py_entry_that_runs_its_file(self):
        # TB1c1: a Python bound's enclosing timeout is the cap of the test:py entry that runs its file (`heavy.sh
        # --timeout N` or `timeout N`), the files named outright or listed by `$(ls …)` after a `cd`; none under an
        # uncapped entry, for a file no entry runs or one the listing excludes; a file two entries run keeps the smaller
        # cap; a bound at the cap or above nests wrongly.
        mise = ('[tasks."test:py"]\nrun = ["./scripts/heavy.sh --timeout -k 5 600 python3 -m unittest scripts/a_test.py scripts/b_test.py", '
                '"./scripts/heavy.sh timeout 300 python3 -m unittest scripts/b_test.py", '
                '"cd scripts/perf && ../heavy.sh --timeout 120 python3 -m unittest $(ls *_test.py | grep -v -e \'^skip_test\\\\.py$\' | sed \'s/\\\\.py$//\')", '
                '"cd scripts/u && ../heavy.sh python3 -m unittest $(ls *_test.py | sed \'s/\\\\.py$//\')", '
                '"./scripts/heavy.sh python3 scripts/v_test.py --timeout 30", '
                '"cd scripts/w && ../heavy.sh --timeout 60 python3 -m unittest $(ls *_test.py | grep -v skip_test | sed \'s/\\\\.py$//\')", '
                '"./scripts/heavy.sh --timeout 600 timeout 30 python3 -m unittest scripts/x_test.py", '
                '"timeout 10 true && python3 -m unittest scripts/y_test.py", '
                '"cd scripts/z && ../heavy.sh --timeout 60 python3 -m unittest $(ls *_test.py | grep -vE \'skip\' | sed \'s/\\\\.py$//\')", '
                '"cd scripts/k && ../heavy.sh --timeout 60 python3 -m unittest $(ls *_test.py | head -1 | sed \'s/\\\\.py$//\')"]\n')
        t = "class T(unittest.TestCase):\n    def test_a(self):\n        subprocess.run([\"x\"], timeout={})\n"
        s = census({"mise.toml": mise, "scripts/a_test.py": py(t.format(8)), "scripts/b_test.py": py(t.format(300)),
                    "scripts/c_test.py": py(t.format(1)), "scripts/perf/p_test.py": py(t.format(1)),
                    "scripts/perf/skip_test.py": py(t.format(1)), "scripts/u/u_test.py": py(t.format(1)),
                    "scripts/v_test.py": py(t.format(1)), "scripts/w/w_test.py": py(t.format(1)),
                    "scripts/x_test.py": py(t.format(1)), "scripts/y_test.py": py(t.format(1)),
                    "scripts/z/z_test.py": py(t.format(1)), "scripts/k/k_test.py": py(t.format(1))})
        # v_test.py: the entry's own cap comes before the interpreter; a `--timeout` among the script's arguments is not it.
        # w_test.py: an exclusion the census cannot read (`grep -v skip_test`, unanchored, unquoted) caps nothing.
        # x_test.py: two caps (heavy.sh's and timeout's): the smaller holds. y_test.py: a cap before `&&` belongs to
        # another command. z_test.py, k_test.py: a listing stage the census does not read (a filter it cannot invert,
        # `head`) caps nothing: the files it runs are not the ones the census would name.
        self.assertEqual([(x["file"], x["outer_ms"], x["nesting"]) for x in s],
                         [("scripts/a_test.py", 600_000, False), ("scripts/b_test.py", 300_000, True),
                          ("scripts/c_test.py", None, False), ("scripts/k/k_test.py", None, False),
                          ("scripts/perf/p_test.py", 120_000, False),
                          ("scripts/perf/skip_test.py", None, False), ("scripts/u/u_test.py", None, False),
                          ("scripts/v_test.py", None, False), ("scripts/w/w_test.py", None, False),
                          ("scripts/x_test.py", 30_000, False), ("scripts/y_test.py", None, False),
                          ("scripts/z/z_test.py", None, False)])


if __name__ == "__main__":
    unittest.main()
