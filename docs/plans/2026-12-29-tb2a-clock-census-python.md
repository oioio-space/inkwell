# TB2a — the clock census and lint cover the Python tooling tests

Block TB2a (standard, tooling; first slice of TB2, filed on 2026-12-22 by FR1b's specification review). Gate:
`gates/TB2a.toml`. Parent plan: `docs/plans/2026-12-22-tb1-clock-bounds.md` (the rule, the census, the lint, the
ledger, the transfer rules); the defect list: `docs/plans/2026-12-22-fr1b-rehearsal-test-clock.md` § 7.

## Need

TB1's rule (a test asserts a wall-clock bound only as a declared liveness bound; a cost by counts or a fake clock;
real time never a synchronization) is enforced by `scripts/clock_lint.py` on every Go and TypeScript test, from the
census of `scripts/clock_bounds.py`. The Python tests of the tooling (`scripts/**/*_test.py`, 79 files, and the
gate self-test `scripts/gate-selftest.py`, run by `mise run test:py`) are out of its scope (« filed elsewhere »):
34 of them hold a clock site (9 read the clock itself, 3 only sleep, the rest pass bounds), and FR1b's review listed ten sites in six files where a real duration decides an
assertion — the shape of the defect that broke eleven blocks (TB1 plan, « Need »). Nothing stops an eleventh of
the census's shapes in Python today, and the ten are still there (`PROGRESS.md`, TB2b). The census sees eight of the
ten at their line (`scripts/gate_deadline_test.py:142`, `real() - begin < 20`, through the alias
`real = time.monotonic` of line 132, resolved); the other two do not hold a clock read of their own:
`scripts/metrics_hooks_test.py:67` (`wait_s < 1.0`; `:76`, `wait_s >= 0.8`, and `scripts/heavy_cap_test.py:91`,
`assertGreater(seconds, 1)`, are the second halves of two counted rows), durations heavy.sh measured and wrote, and
`scripts/heavy_cap_test.py:123` (`hold_slot(10, …)`), seen only through its poll at line 129. The gate self-test adds
one of its own: `overlap()` (lines 233-249) races two gates with a `time.sleep(0.05)` poll and a 2 s window. TB2b's
exit criteria name these explicitly (`PROGRESS.md`, TB2b), since its ledger can reach zero with them still there.

## Cause

The census starts from each language's real-clock primitives and has no Python scanner; the lint judges the census
only. The defect is a scope hole in the tool, not in the tests themselves: the rule already covers them in intent
(`docs/engineering-principles.md` § 0, point 5).

## Fix, in three slices

- **TB2a (this block)**: the census gains a Python scanner (`py_sites`) over the tooling tests; the lint's slices gain
  the Python classes; every Python site enters the ledger by transfer rule T2 (a classifier change: the census now sees
  old sites in files the diff leaves alone). No scanned Python test file changes in this block except the census's
  own `scripts/clock_bounds_test.py` (it holds no clock site: its fixtures are strings), by construction (T2 refuses
  growth in a changed file), so the defects are only named here: eight of FR1b's ten by the ledger, the other two
  by TB2b's exit criteria (« Need »).
- **TB2b**: the Python cost and misuse sites are fixed by the rule (a sleep-as-synchronization becomes a wait on a
  signal — a FIFO the held command writes, a pidfd the test selects on, heavy.sh's wait file; a timed cost becomes a
  count or an order between two recorded timestamps; a measured median moves out of the tests); each conversion hands
  its new wait to the liveness slice by T1; the ledger shrinks to zero for those classes.
- **TB2c**: the Python liveness sites (subprocess timeouts, count-bounded polls, candidate_run's budget) are declared
  with a measured floor on the CI image (TB1c's harness, with a `py` runner factor), or made parameters of their
  helper; the ledger shrinks to zero for Python.

### The Python scanner

Scope: every tracked `*_test.py` under `scripts/` and `scripts/gate-selftest.py` (`test:py` runs these but six
`scripts/perf` tests it skips, `paired_e2e_test.py` among them, which the census scans all the same;
`gate-guard.py --self-test` holds no clock read). The tools the tests import are product code (`scripts/*.py`):
their sites are not reported, as Go product packages are not. Each file is read as its syntax tree (the standard
`ast` module, `PyScan` in `scripts/clock_bounds.py`): a string or a comment is never a token (a Go or TypeScript
snippet inside a test's string is not a site), a call spanning lines is one node, a `def`'s body is its `body`
whatever its layout, and the clock is followed through its aliases (`import time as clock`,
`from time import sleep as nap`, `real = time.monotonic`, a tuple assignment included; `from signal import alarm`
and `import signal as sig` and their like for the bound-taking calls). Sites are found by one walk over the whole
tree, so a class body, a decorator, a parameter default, a `match` case and a lambda are read like a function body;
the statement structure (the enclosing loop of a sleep, the loads of a stored value) is context only. An elapsed
consumes its clock read alone: a bound nested in its other operand keeps its own site. A never-refused class
(measure, order, a consumed stamp) is granted only on a positive proof over every load of the name it rests on; what
cannot be proved is refused. A file the parser refuses is one refused site (unattributed `unparsable`, at the
error's line) with every line accounted, so a broken test can never pass as clock-free.

Sites, from the primitives (`time.sleep`, `time.monotonic`, `time.time`, `time.perf_counter`, a `timeout=` keyword
argument, `signal.alarm`, `select.select`'s last argument, a positional wait `.wait(x)`, `.join(0.5)`,
`q.get(True, t)`, `p.communicate(None, t)`, `Timer(x, …)`, a `timeout` parameter default, and the `time` module or
one of its functions under another name); every other clock token on no site is `unattributed` (kind = the token):

| Shape | Class, kind | Value |
| --- | --- | --- |
| `time.sleep(x)` alone | misuse `sleep` | x s |
| `time.sleep(x)` in a `for … in range(n)` loop that can leave early (`break` or `return` in its body), as Go's count-bounded poll; `range(a, b, step)` counts its iterations | liveness `count-poll` | n × x |
| `time.sleep(x)` in a `for … in range(n)` loop that never leaves early (a fixed pacing) | misuse `sleep` | x |
| `time.sleep(x)` in the body of a loop bounded by a `deadline` site (the latest one set above the loop under that name, in its function, an enclosing one or the module — a function that binds the name itself, by a parameter or another store, hides the outer ones: `def spin(end): while running(end): sleep(3)` is a plain sleep; a name rebound by the scope since the deadline, `end = tool.rounds()` or `for end in …`, is no longer it); a sleep in the loop's `else:` runs once, after it: a plain sleep | interval `poll-interval`, linked to the deadline line | x |
| `time.sleep(x)`, x ≥ 600 s | stub `hang-stub` | x |
| `name = time.monotonic() + x` (or `time.time()`) whose later use (up to the next assignment of the name in the same block; a deadline extended inside its own loop is judged by that loop) is a loop with a state predicate (`while pending() and now < name`, `while running and …`: an operand of the test's `and`/`or` holding neither a clock read nor the deadline's name), an `if` that fails unconditionally, a loop whose `else:` or whose next statements fail, or an attribute assignment (`tool._deadline = now + x`, an injected deadline); the test's clock reads compared with the name belong to the deadline, any other elapsed in the test keeps its own site | liveness `deadline` | x |
| `name = time.monotonic() + x` whose later use is a loop on the clock alone (`now < name`, `name - now() > 0`, `not now() >= name`, `int(now()) < int(name)`, `t < name` with `t = now()` re-read in the loop, `… and True`: a comparison around the clock or with the deadline is the clock test, a constant no state) with an exit that does not fail unconditionally (a `raise` under an `if` after the loop is conditional), an `if` whose body does not fail, or no loop or `if` at all (a timed window) | misuse `timed-window` | x |
| `name = time.monotonic() + x` whose every load of the name, on any line of its function (a nested `def` written above included; the whole file for a `global` or `nonlocal` name), is inside an elapsed `name - time.monotonic()` outside a loop or `if` test, with nothing but `+`/`-` arithmetic between the name and the subtraction (`now() - tool.wait_until(name)` hands the name to a call: not an elapsed of it) | no site: a stamp, judged at the elapsed (next rows); `name += y` anywhere in that scope leaves the value unknown | — |
| `start = time.monotonic()` whose every load, in the function that sets it (the whole file for a `global` or `nonlocal` name; for an attribute, every attribute of that last component whatever its receiver: `self.start`, `r.start`), is inside an elapsed (`now() - start`, `start - now()`, `now() - (start + x)`, a loop test included; never through a call, a conditional or a walrus: `now() - self.within(start, 2)` is no elapsed of `start`) | no site: a start stamp, accounted; its clock read consumed by the elapsed, even when the stamp is impure (an impure stamp makes the elapsed a cost when it is compared; a merely logged elapsed stays a measure, and the stamp's value is then nobody's bound) | — |
| `start = time.monotonic()` with any other load (`mid - start`, `helper(start)`, `t < end`, `now() - helper(start)`, a load in another function or through another receiver) | unattributed, kind = the token: the stamp is a datum the census cannot judge | — |
| `time.monotonic() - start` (any of the three clocks) bounded from above on its failing side: `assertLess`/`assertLessEqual` (either operand order), `assertTrue(d < 5)`, `assert d < 5`, `if d > 3: fail`, `ok if d < 2 else self.fail()` | cost `upper-elapsed` | the bound |
| the same bounded from below (`assertGreater`/`assertGreaterEqual`, `>`, `>=` on the passing side) | cost `lower-elapsed` | the bound |
| `deadline - time.monotonic()` compared with b, `deadline = now() + x` set in the function, an enclosing one or the module: the elapsed compared with (x) − (b) on the other side (`assertGreater(deadline - now(), 0)` fails once x has elapsed: an upper bound of x; `> 2 + 1` with x = 5 is 2 s); `time.monotonic() - (start + x)` compared with b: the elapsed compared with (x) + (b); any other arithmetic beside the clock: a cost with the written bound | cost, by the direction so read | x − b, x + b |
| the same bounded on both sides (`assertTrue(7 > d > 0)`) | cost `band-elapsed` | — |
| the same compared for equality (`assertEqual(d, 2)`, `d == 2`) | misuse `exact-elapsed` | the value |
| `time.monotonic() - start` compared with 0 only (`0 <= d in FAST`, a membership or identity test beside it, is another use), where `start` is a plain name (an attribute such as `job.expires` may be set by a tool outside the file: no order) holding a pure stamp (every binding of its name in the first enclosing scope that binds it itself — an assignment, `+=`, a `for` or `with` target, a `del`, a walrus, and the binders without a store context: a parameter, an import, `except … as`, a `def`, a `class`, a `match` capture (« Catalogue of bindings ») — is `= now()`, every load an elapsed; a parameter named `start` is that parameter, never an outer or another test's stamp; a name no scope binds has no stamp) and, when stored, every other load of the stored name is a log argument | order `elapsed-sign` | — |
| the same compared with 0 where the start is not a pure stamp (`limit = t0 + 5`, `start += 5`, a deadline set in no reachable scope, a reassigned start) or beside another use of the stored value in any statement (`assertTrue(d >= 0 and fast(d))`, `assertGreaterEqual(d, 0, f"{d}")`) | cost `elapsed-use` | — |
| the same, stored in a plain local name of a function (not `global`, not `nonlocal`, not in a class body, not assigned a second non-literal value), whose every load in the function, nested functions included, is an argument of a log call (`print`, a logger method, a write — never a method of `self` or `cls`, of `super()` or of any call, nor one handed `self` or `cls` as an argument, positional, by keyword or in a starred list (`T.log(self, d)`, `T.log(value=d, case=self)`): a test helper; the value, or an expression of it holding no call, walrus, `yield` or `await`, in the arguments or an f-string; never the receiver (`logs[d].info(…)`), never with a call at any depth in the argument: `fmt(d)`, `self.check(d).label`, a format spec, `print(d := took)`) | measure `elapsed-logged` | — |
| the same, stored in a plain local name and compared later (a load that is an operand of a comparison or an assert method, read on its failing side) | cost, by the direction so read, at the first comparison; the store accounted | the bound |
| the same, stored and loaded otherwise (returned, passed to a call or a receiver, `print(fmt(d))`, appended, a store under the name of a second value), stored anywhere but a plain local name (`spans.append(now() - t0)`, `self.took = …`, `cls.took = …`, a class body's name, a module-level name, a `global`/`nonlocal` name: the loads of such a target are beyond the proof), or neither stored nor compared (`print(now() - t0)`, `took = round(now() - t0, 2)`: the value leaves through a call) | cost `elapsed-use`, at the store or the expression | — |
| `timeout=x` keyword in a call (`subprocess.run`, `.wait`, `.communicate`, `.join`, `.get`, `.result`, `Event.wait`), a module constant or a parameter as `x` included (value `None`), wherever the call sits (a module-level statement, a class body, a decorator, a parameter default expression, a `match` case, a lambda, a call spanning lines, the right side of `timeout = subprocess.run(…, timeout=5).returncode`, the other operand of an elapsed) | liveness `timeout-arg` | x |
| `timeout=x` as a parameter default of a `def`, a method or a lambda whose every use of the parameter is a `timeout=` keyword or the positional slot of a wait the scanner reports (`timeout=timeout`, `p.wait(timeout)`, `p.communicate(None, timeout)`), or that never uses it | data `def-default`: the bound acts where the function passes it on, a site of its own | x |
| `timeout=x` as a parameter default used otherwise (`**{"timeout": timeout}`, `helper(cmd, timeout)`, `t.join(timeout)`, `p.communicate(data, timeout)`, `q.get(block, timeout)`, `caps.append(timeout)`, `lambda cmd, timeout=5: tool(cmd, timeout)`: the bound acts where no site shows it) | liveness `def-default` (refused until TB2c resolves the helper) | x |
| `timeout = …` as a plain statement (a variable, not a keyword), `timeout == 3` | no site, no token | — |
| `.wait(x)`, `.join(0.5)` with a positional duration (a name for `.wait`, a numeric literal for `.join`: never `sep.join(parts)`, `os.path.join("/tmp", name)` or `t.join(limit)`), `q.get(True, t)`, `p.communicate(None, t)` (a constant first) | liveness `wait-arg` | x |
| `threading.Timer(x, f)`, `Timer(interval=x, function=f)` | liveness `timer` | x |
| `signal.alarm(n)`, `select.select(r, w, x, t)` (`alarm(n)` after `from signal import alarm`, `sig.alarm(n)` after `import signal as sig` likewise) | liveness `alarm`, `select-timeout` | n, t |
| `signal.alarm(0)` | data `deadline-clear` (TB1's kind: a cleared deadline is no bound) | — |
| `select.select(r, w, x)` without a timeout | misuse `select-forever` | — |
| `from time import …`, `import time as …`, `real = time.monotonic`: an alias the file then calls | no site: the alias's definition line is accounted, its calls are the sites | — |
| the same alias never called, a clock function used as a value elsewhere (`clock=time.monotonic`), the `time` module as a value (`clk = time`, a parameter default `time`, `getattr(time, "sleep")`) | unattributed `time-alias`, never silenced by `clock-data:` (its calls are beyond the census) | — |
| any other clock call on no site (a stamp stored as data, a `time.time() - 300`, a clock read inside a lambda handed to a tool) | unattributed, kind = the token (`time.time`); TB2b marks the data uses `clock-data:` | — |
| a file `ast.parse` refuses | unattributed `unparsable`, every line accounted | — |
| a line whose comment is `# clock-data: <why>`, holding a token and no site (a marker inside a string is none) | data `marked` | — |

An unconditional failure (`self.fail(`, `raise`, `sys.exit(`, `pytest.fail(`, `assert False`, as a statement of the
block itself, not under a nested `if`) is what makes a loop's exit a failure; an assertion after the loop
(`self.assertTrue(done())`) is not, as in Go (`t.Fatal` after the loop).
An assertion's operator is read on its failing side, as Go's `if d > bound { t.Fatal }` is: `assertLess(d, 2)`,
`assertTrue(d < 2)` and `assert d < 2` bound `d` from above; `assertFalse(d > 8)` and `if d > 8: self.fail()` state
their failing side themselves; `x if d < 2 else self.fail()` (and an `if` whose `else` fails) states the passing
side. Values are seconds in Python: a literal, or a product/sum of literals (`2 * 60`), becomes milliseconds; a
name is not resolved in this slice (value `None`, a liveness site all the same; TB2c resolves module constants when
it declares them, as TB1c does for Go constants). The relay class (TB1's « Bounds that travel »: each call of a
helper a site, an uncalled helper `relay-uncalled`) is not given to Python in this slice: a helper's own
`timeout=timeout` line is a refused liveness site (value `None`) and its `timeout` default a data site, so a bound
passed on by keyword is always seen where it acts; a default used any other way is a refused `def-default`. What a
helper does with a positional duration of its own is beyond this slice (« Out of reach »); TB2c resolves helpers'
calls when it declares their bounds. A budget loop written as a remainder (`left = end - now()`, then `if left <= 0:
self.fail()` and a sleep) reads as a cost `upper-elapsed` plus a misuse `sleep`, strictly as the table says; TB2b
rewrites it as a deadline loop (`while now() < end`) that TB2c can declare.

### Catalogue of bindings

The proofs above (a pure stamp, a consumed stamp or deadline, a plain local name) rest on « every binding of the name
in its scope ». Python's `ast` grammar (docs.python.org/3/library/ast.html, « Abstract Grammar ») binds a name in two
ways, and the scanner reads both (`PyScan.binders`); a form missing here would be a hole, so the list is closed:

| Binding | Grammar node | Read by |
| --- | --- | --- |
| assignment, `+=`, annotated assignment, `for`/`with`/comprehension target, tuple unpacking, `*rest`, walrus `:=`, `del` | `Name(ctx=Store)`, `Name(ctx=Del)` (`Attribute`, `Subscript` likewise for attributes) | the `Store`/`Del` context |
| parameter (`def f(start)`, `lambda start:`) | `arg(identifier arg)` | `binds()` |
| `import m as x`, `from m import x [as y]` | `alias(identifier name, identifier? asname)` | `binds()` |
| `except E as x` | `ExceptHandler(identifier? name)` | `binds()` |
| `def x`, `async def x`, `class x` | `FunctionDef`, `AsyncFunctionDef`, `ClassDef(identifier name)` | `binds()` |
| `case x`, `case [*x]`, `case {**x}` | `MatchAs(identifier? name)`, `MatchStar(identifier? name)`, `MatchMapping(identifier? rest)` | `binds()` |
| `def f[T]`, `class C[T]`, `type X[T] = …` | `TypeVar`, `ParamSpec`, `TypeVarTuple(identifier name)` | not a binding of the enclosing name: a type parameter lives in the annotation scope of its own `def`, `class` or `type` (a stamp of that name stays pure; fixture P) |
| `from m import *` | `alias(name="*")` | binds nothing the census can see: a name only a star import could bind has no binding, and is impure for that (fixture P) |
| `global x`, `nonlocal x` | `Global`, `Nonlocal(identifier* names)` | a declaration, not a binding: it widens the scope to the file (`shared()`) |

A stamp is pure only when every binding of the name in the first enclosing scope that binds it **itself** is
`name = now()` (a nested function's parameters and locals are its own, a class body's names are the class's, a
`global`/`nonlocal` name's bindings are the whole file's; a name no scope binds is impure); a function that binds a
deadline's name itself (a parameter, any store) hides the outer deadlines from its loops and elapsed reads, and a
deadline rebound by its own scope between its line and the loop (`end = tool.rounds()`, `for end in …`) no longer
bounds that loop; a load counts as « inside an elapsed » only through `+`/`-` arithmetic (`BinOp(Add|Sub)`) up to the
subtraction with the clock — a `Call`, `IfExp`, `NamedExpr`, `Subscript` or any other node between them hands the
value elsewhere first. Reads the scanner does not follow (reflection, strings) are listed under « Out of reach ».

### Out of reach

Beyond the census, stated so that no one reads completeness as « every wait »: `datetime.now()`-based deadlines,
`socket.settimeout`, `signal.setitimer`, `asyncio.wait_for` and the event loop's timeouts; a positional duration
passed to a user helper (`wait_for(p, 0.01)`, `hold_slot(10, …)`: the helper's own wait line is the site); a
duration computed by a tool and read back by a test (FR1b's `wait_s` assertions); a wait whose duration is not in a
wait's position behind a constant (`t.join(limit)`, `q.get(block, t)`, `p.communicate(data, t)`,
`**{"timeout": t}` on a call: a refused `def-default` when `t` is a parameter default, nothing otherwise); other
positional waits (`fut.result(5)`, `lock.acquire(True, 5)`, `cond.wait_for(ready, 5)`, `poller.poll(5000)`); the
clock reached through the module stored as a value (`clk = time` then `clk.sleep(5)`: the definition is refused, the
call is not seen) or through a container (`clocks["now"]()`); a bound-taking module or clock function reached
through a second assignment (`s = signal` then `s.alarm(5)`; `nap = sleep` after `from time import sleep`: the
definition is refused as an alias, the call not seen; `import signal as sig` and a chained `nap = rest = time.sleep`
are seen); the loads of a stored elapsed
beyond a plain local name (an appended list compared later, a class attribute asserted in another method: refused
as a cost at the store, their bound not read); a value reached by reflection or indirection (`getattr(self, "start")`,
`setattr`, `**locals()`, `case Run(start=s)`, a class-body stamp read as `self.start`, a value written to a buffer and
read back): not chased, the stamp or elapsed is judged on its visible loads; Python or JavaScript source inside a
string that the test then runs (today's tree: `scripts/gate_rehearse_test.py:54`, `give_up = time.monotonic() + 5`
in a fake criterion; `scripts/perf/paired_e2e_test.py:186` and `:236`, 3 s spins; `scripts/metrics_hooks_test.py:106`,
a fake's `time.sleep(3)`; `scripts/perf/cpu_test.py:125-127`, a helper spinning on `time.process_time()` then
`time.sleep(60)`; `scripts/perf/cpu_test.py:133-134`, a 30 s `Date.now()` deadline that throws;
`scripts/perf/paired_e2e_test.py:178`, a 1 s `setTimeout`): TB2b judges these seven by hand (`PROGRESS.md`, TB2b);
a duration a tool measured and the test asserts on (today's tree, besides the two of « Need »:
`scripts/metrics_hooks_test.py:66`, `run_s >= 0.2` for a `sleep 0.2`; `scripts/perf/paired_e2e_test.py:148-155` and
`:195-196`, page times of fake editors sleeping 100 and 160 ms, their medians 60 ms apart within 6, each slot's
window under its time plus 200 ms; `scripts/perf/paired_e2e_test.py:245`, an app's CPU time over half its real
window; the CPU-time assertions of `scripts/perf/cpu_test.py:163-164` and `:176-177`, process time, not wall time):
TB2b's exit criteria name them too; and a positional duration to a user helper or a duration keyword under another
name (today's tree: `hold_slot(1)`, `hold_slot(3 if flags else 1, …)` at `scripts/heavy_cap_test.py:46`, `:86`,
`:116`; `self.burn(8, 2.5)` at `scripts/perf/paired_e2e_test.py:204`; `ready_timeout_ms=1500` at
`scripts/perf/paired_e2e_test.py:160`): the helper's own wait or the tool's own bound is the site. Today's tree
holds none of the other forms except `timeout=timeout` forwarding, which is a site.

The ledger entries carry `"lang": "py"` and the slice of their class: cost and misuse → TB2b, liveness and
unattributed → TB2c (`SLICE` in `scripts/clock_bounds.py`, the lint's `in_slice`); each new entry carries the reason
« T2: the census scans the Python tooling tests since TB2a ». The lint's `RUNNERS` (the measured hosts of declared
rows) is unchanged: no Python row is declared before TB2c brings its host factor.

### Completeness, as for Go and TypeScript

The gate's `census-py` criterion classifies one fixture of each shape of the table, positive and negative, as the
table says, with its value and its link (the implementation cannot meet the ledger by weakening the classifier); its
`tree-census` criterion checks, from outside the tool (its own walk of each file's syntax tree, with its own alias
resolution), that every tracked `scripts/**/*_test.py` and the gate self-test are scanned, that every clock read of
the tree (a `time` attribute or an alias of one) is on a line the census accounts for, that every bound token (a
`timeout=` keyword, an alarm, a select, a Timer, a positional wait, a `timeout` default, the `time` module as a
value) has a site of its kind at its own line and column (two bounds on one line are two sites, so a site cannot
account for a bound it never classified), that every accounted line without a site is one of the site-less forms (an
alias definition, a start stamp, an elapsed stored or appended for a later comparison, a deadline read back later,
the header of a loop or `if` on a deadline name, the statement carrying a site, a decorator above its `def`), and
that an unparsable file is exactly one `unparsable` site. The census's unit tests (`PyCensus` in
`scripts/clock_bounds_test.py`, twenty-three cases) give each shape of the table its case on a minimal file, each
never-refused class (interval, stub, measure, order, data) a case where its proof is missing, and the shapes seven
blind reviews found a reader losing (a bound behind a multi-line string or in a module-level call spanning lines, a
one-line `def`, a forwarded default, an append to an attribute, a conditional expression that fails, a bare
`assert`, each alias form, a deadline read back against zero, a default forwarded to a positional slot, a use of a
stored value in a loop, a nested function or another test, a class body, a decorator, a default expression, a
`match` case, a lambda, a bound nested in an elapsed, the module as a value, a window written as a remainder or a
negation, a `with` block, an inner loop's break, a logged elapsed appended in a loop or stored in a module list, a
callback's list or a class attribute, a deadline set in an enclosing function or the module, a sign check beside
another use in one statement, a stamp also compared with another stamp, a `global` name, a reassigned name, a
nested log call, a module alias, a lambda default, a range step, a string join with a literal, a state held in a
name, a call around the clock, a name reused for a second window, an `if` on a deadline that logs, a start changed
by `+=` or through `nonlocal`, a stamp loaded in another function, through another receiver or above its line, a
call hidden behind an attribute or a format spec in a log, a `self.log` helper, a class body in a function, a second
elapsed in a deadline's test, a deadline per branch or extended in its loop, `and True`, `t < end`, a sleep in a
loop's `else:`, an augmented deadline, a start bound by a parameter, an import or `except … as` while another test
holds a pure stamp of that name, a stamp or deadline handed to a call inside its elapsed, a walrus in a log,
`super().log`, `T.log(self, …)`, a value in a log's receiver, a nested `def` whose parameter is named like a deadline,
a `global` stored elapsed, a second value under a logged name, every binder row of the catalogue on a stamp's
name, a nested function's own binding, a name no scope binds, an attribute set by a tool, a deadline rebound before
its loop, `self` handed by keyword, a membership test beside zero, a chained alias) their case. The scanner's
mutants (`scripts/clock_bounds_py.mutants.toml`, P1-P91, each naming its rule: the thresholds, the proofs of each never-refused class, each alias form, each region of
the tree, the per-token consumption, the failing-side readings, the shared wait predicate, every load of a stored
value, the stamp's consumption and purity over every binding and load of its scope, the deadline lookup through scopes
and from each line, the arithmetic-only elapsed, the comment-only marker) must each be killed by `PyCensus` alone, by an assertion failure and
never by an error, after an unmutated control run (`mutants` criterion); `py-tests` requires at least twenty cases.
The lint's decision table
gains the Python rows in `lint-spec-py`: an undeclared Python misuse, liveness, cost or unattributed site is refused
at its file:line, a site outside the scope is not seen while the one beside it is, a ledger entry with `lang: "py"`
covers its site when its block is its class's slice and is refused in a TB1 slice or the other Python slice, and the
T2 transfer admits a grown entry with its reason only in a file the diff leaves alone.

### Rejected alternatives

- **Fix the ten sites first, without the census** (TB2 as one block): nothing would prevent the next Python
  wall-clock assertion, which is the cause; and the fixed files could not enter the ledger (T2 refuses a changed
  file) — the sites would have to be fixed to zero refused classes in one go, declarations included.
- **A separate Python lint** (`scripts/py_clock_lint.py`): a second decision table and a second ledger for one rule;
  the census is built to be multi-language (lang, kinds, classes, slices), and the lint judges sites, not languages.
- **A fourth transfer rule « new language »**: T2 already says exactly this (the census's digest changed, the file did
  not); a new rule would be a second home for the same reason.
- **`tokenize` plus indentation instead of `ast`** (the first design, rejected on 2026-12-29 after two blind
  specification reviews found a line-based reader losing a `timeout=` after a multi-line string and in a
  module-level call spanning lines, reading a one-line `def` as a default, cutting a function at a column-0 string,
  and forwarding hiding a bound): the Go and TypeScript scanners read formatted text line by line because gofmt and
  Biome fix the layout; Python's layout is free, and every heuristic repaired opened the next hole (the golden rule:
  stop, reformalize). `ast` gives the statements, the calls and the aliases exactly; the only thing it loses, the
  `clock-data:` comment, is read back from the line's comment token, and the line, column and text key of a site are
  the node's. The shared line-based helpers (`call_args`, `nth`, `innermost`) stay with Go and TypeScript.
- **A hand-rolled statement walk over the tree** (the second design, rejected on 2026-12-29 after the third review
  found a class body, a decorator, a parameter default, a `match` case and a lambda never visited): sites come from
  one `ast.walk` over the whole tree; the statement structure is read only for context, and the oracle checks each
  bound token at its own position, so a region the walk could skip is a token without its site.
- **Granting a measure or an order by searching for counter-uses** (the third design, rejected on 2026-12-29 after
  the fourth review found a logged elapsed appended in a loop, a module list, a callback's list and a class
  attribute all read as measures, and a sign check granted on a deadline set one scope up or beside another use in
  the same statement): a never-refused class is now proved from a whitelist — every load of a plain local name
  classified one by one, a pure stamp for an order, a stamp consumed only by elapsed reads — and anything the proof
  does not cover is refused. The cost: an appended elapsed compared later is a cost at the append without its bound
  (TB2b reads the bound by hand); the real tree moved by one kind on one site. The fifth review then widened each
  proof to every store and load of the name's whole scope (a `global` or `nonlocal` name: the file; an attribute: its
  last component under any receiver; a load on any line) and to every call hidden in a log argument; the real tree
  did not move. The sixth review found the proofs reading only the `Store` contexts and any depth of expression: they
  now read every binder of the `ast` grammar (« Catalogue of bindings ») and only `+`/`-` arithmetic between a name
  and its elapsed; the real tree did not move. The seventh review accepted the gate; its SHOULD findings (a fixture
  for every catalogue row, a scope's own bindings, an order on a plain name only, a rebound deadline, `self` by
  keyword, a membership test, a chained alias) were applied before the freeze, the real tree still unchanged.
- **Making the Python test files' own `timeout=` bounds declared now**: a declaration needs 99 runs on the CI image
  with a `py` host factor (TB1, « The floor of a declared bound »); that is TB2c's harness work, not a scope fix.

## Sources

- TB1 plan (« The rule », « Census », « The lint », transfer rules T1-T3, « Slices »); FR1b plan § 7 (the ten
  sites, their margins and the rule they break).
- Python standard library: `ast` (`parse`, `walk`, `unparse` and `end_lineno` since 3.8/3.9; `keyword.lineno`), `time` (monotonic, perf_counter,
  sleep), `subprocess` (`timeout=` on `run`, `wait`, `communicate`; a `TimeoutExpired` wait is implemented by polling
  — psutil, « From Python 3.3 to today: ending 15 years of subprocess polling », 2026), `os.pidfd_open` (3.9+;
  `PIDFD_NONBLOCK` 3.12+; pidfd_open(2): poll the descriptor for exit) — the signal TB2b uses instead of a sleep.
- Fake clocks in Python, for TB2b's choices: time-machine's comparison page (its `time.monotonic()` returns the wall
  clock; monotonic is not a real monotonic clock under it), freezegun's docs (monotonic and perf_counter frozen,
  relative changes only) — hence an injected clock (`gate.clock`, `candidate_run._deadline`) over a patched module,
  as FR1b did; Martin Fowler, « Eradicating Non-Determinism in Tests » and « Clock Wrapper ».
- The CI image's Python is 3.12 (TB1r): `ast.unparse` and `os.pidfd_open` exist there; the census runs under `python3
  -I`, standard library only.
