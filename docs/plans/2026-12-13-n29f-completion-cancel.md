# N29f — a pending completion survives a document change that keeps the text

Standard tier (rule 4 of the method v2: no automatic write across devices, no protocol change). Block filed by
FM1a4 §4 (`docs/plans/2026-12-13-fm1a4-shard4-after-si2.md`).

## 1. Symptom

N29 (Typst completion, `frontend/e2e/problems.spec.ts`) failed once in drawer 4 of candidate run 49114949294: the
language service was ready at the first poll, yet no completion list appeared within 5 s. It passed on retry.

## 2. What was measured (2026-12-13)

- Not reproduced: 40 Chromium runs and 60 WebKit runs in the pinned CI image (`mise run e2e:webkit`, one worker, no
  retries) all passed.
- The window exists. With the client instrumented (`N29DBG`, archived in
  `~/inkwell-archive/2026-12-13/n29dbg-instrumentation.patch`), 2 of 40 runs showed `LanguageClient.change` called with
  the same text and new Automerge heads 7 to 11 ms after a real change. Each such call raises the workspace revision,
  cancels every pending request and sends an empty `didChange`. Neither run had a completion pending at that moment.
- The code path: `App.svelte` feeds `language.open(path, doc.text, A.getHeads(doc).join(","))` on every handle
  `change` event. `LanguageClient.change` treats a heads change as a document change, even with equal text
  (`frontend/src/language/client.ts`). A completion cancelled this way resolves to `undefined`. CodeMirror shows no
  list and does not ask again until the next keystroke. Under a loaded CI machine, a late heads-only event landing
  while the completion is in flight gives exactly the N29 failure.
- `Document.revision` is written and compared, never read for anything else. Diagnostics are matched by `version`
  alone, and a version is only a label (`problems.svelte.ts`).

The CI failure itself is not proven to be this window. The defect is proven by a deterministic test (§4, N29f-1),
the cheapest layer that holds its class (rule 16).

## 3. Root cause and fix

**Root cause:** the language client keys a document's state on Automerge heads. The language service (tinymist)
only ever sees text. A change of heads that keeps the text changes nothing the service computed on. Yet the client
discards its replies and bumps the version as if the text had changed.

**Fix:**
- the client's document state is its text;
- `open` and `change` take no revision;
- `change` with equal text is a no-op;
- `App.svelte` stops computing `A.getHeads` for the language service (four call sites; one less heads read per
  keystroke).

An A→B→A merge delivered as one change event leaves the service at A, which is what the client holds. So a reply
computed on A stays right.

**Prior art:** the LSP 3.17 specification versions a text document by its content changes (`didChange` carries
`contentChanges`). It has no notion of a revision outside the text
(https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#textDocument_didChange).
CodeMirror's `@codemirror/autocomplete` drops a result only when the editor state it was asked for has changed
(`CompletionContext.aborted`). Same rule: a result is stale when the text it was computed on is gone.

**Set aside:**
- re-asking CodeMirror after a cancellation would mask the false cancellation, not remove it;
- lengthening N29's 5 s wait is a symptom fix, forbidden.

## 4. Tests

- **N29f-1** (`client.test.ts`): a hover pending on `#text()`; `open` then `change` with the same text (as each
  heads-only change event now reaches the client); the reply is delivered and no `didChange` is sent. It replaces
  « discards replies when Automerge heads change even if text is identical », whose expectation was the defect.
- These tests stay as they are:
  - « discards replies after local or remote document changes », « cancels work superseded by a document change »;
  - « discards a main reply when an imported open document changes ».
- **Mutant** (in place, restored and checked by SHA-256): the equal-text guard in `change` never returns, so equal
  text counts as a change again, as new heads did. N29f-1 must kill it.
- **Signatures:** `open` and `change` take `(file: string, text: string)`; svelte-check then refuses any caller
  that still passes heads.
- **N29 replay:** 30 WebKit runs, no retries. This is a non-regression check, not proof of the CI case.

## 5. Acceptance

`gates/N29f.toml`, frozen before the code. On `main` d865988 the gate is red: N29f-1 is absent and the
signatures still take a revision. The trigger of the heads-only change events seen in §2 is not identified (the
probe logged calls, not their source); the fix makes the client indifferent to it.
