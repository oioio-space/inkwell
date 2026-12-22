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


def census(files: dict[str, str]) -> list[dict]:
    with tempfile.TemporaryDirectory() as d:
        root = pathlib.Path(d)
        for name, text in files.items():
            p = root / name
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_text(textwrap.dedent(text).lstrip("\n"))
        return cb.census(root)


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

if __name__ == "__main__":
    unittest.main()
