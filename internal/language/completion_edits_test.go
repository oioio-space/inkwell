package language

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// A PNG of one pixel: tinymist proposes the files it can show.
const onePixel = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="

// SES1 (b): the edits of the pinned tinymist that the editor applies (frontend/src/language/extension.ts). A new
// tinymist that answers otherwise fails here, before a person gets a quote too many; the same table says what accepting
// each item must give (completion.test.ts).
func TestCompletionEditsOfPinnedTinymist(t *testing.T) {
	requireSandbox(t)
	raw, err := os.ReadFile("testdata/completion-edits.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Cases []struct {
			Name, Typed, Label, NewText string
			Start, End, Lines, Format   int
		}
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	png, err := base64.StdEncoding.DecodeString(onePixel)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "img"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string][]byte{
		"main.typ": []byte("x"), "chapitre.typ": []byte("= A\n"), "logo.png": png, "img/photo.png": png,
	} {
		if err := os.WriteFile(filepath.Join(root, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, stop := context.WithCancel(t.Context())
	c := &testConn{ctx: ctx, input: make(chan []byte, 16), output: make(chan []byte, 128)}
	done := make(chan struct{})
	go func() { defer close(done); New(root).Serve(c) }()
	defer func() { stop(); <-done }()
	c.send(t, "initialize", 1, map[string]any{"capabilities": map[string]any{}, "rootUri": nil})
	c.reply(t, 1)
	c.send(t, "initialized", 0, map[string]any{})
	doc := map[string]any{"uri": "file:///main.typ", "languageId": "typst", "version": 1, "text": ""}
	c.send(t, "textDocument/didOpen", 0, map[string]any{"textDocument": doc})
	id := 1
	ask := func(typed string) (any, int) {
		before, after, _ := strings.Cut(typed, "|")
		lines := strings.Split(before, "\n")
		line := len(lines) - 1
		id++
		c.send(t, "textDocument/didChange", 0, map[string]any{
			"textDocument":   map[string]any{"uri": "file:///main.typ", "version": id},
			"contentChanges": []any{map[string]any{"text": before + after}},
		})
		c.send(t, "textDocument/completion", id, map[string]any{
			"textDocument": map[string]any{"uri": "file:///main.typ"},
			"position":     map[string]int{"line": line, "character": len(utf16.Encode([]rune(lines[line])))},
		})
		return c.reply(t, id)["result"], line
	}
	// The server lists the project's files after its first answers: ask until it names one.
	listed := false
	for try := 0; try < 200 && !listed; try++ {
		result, _ := ask(`#image("|")`)
		listed = len(editsOf(t, result, "logo.png")) > 0
	}
	if !listed {
		t.Fatal("tinymist never listed logo.png")
	}
	for _, k := range table.Cases {
		result, line := ask(k.Typed)
		want := fmt.Sprintf("%q format %d characters %d:%d to %d:%d",
			k.NewText, k.Format, line, k.Start, line+k.Lines, k.End)
		if got := editsOf(t, result, k.Label); !slices.Equal(got, []string{want}) {
			t.Errorf("%s, %q: tinymist answers %q for %s, want %s", k.Name, k.Typed, got, k.Label, want)
		}
	}
}

// editsOf returns the edit of each item of a completion list that has this label, in words.
func editsOf(t *testing.T, result any, label string) []string {
	t.Helper()
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	type position struct{ Line, Character int }
	type item struct {
		Label            string
		InsertTextFormat int
		TextEdit         struct {
			NewText string
			Range   struct{ Start, End position }
		}
	}
	var items []item
	if json.Unmarshal(raw, &items) != nil {
		var list struct{ Items []item }
		if err := json.Unmarshal(raw, &list); err != nil {
			t.Fatalf("completion result %.200s: %v", raw, err)
		}
		items = list.Items
	}
	var out []string
	for _, it := range items {
		if it.Label != label {
			continue
		}
		e := it.TextEdit
		out = append(out, fmt.Sprintf("%q format %d characters %d:%d to %d:%d", e.NewText, it.InsertTextFormat,
			e.Range.Start.Line, e.Range.Start.Character, e.Range.End.Line, e.Range.End.Character))
	}
	return out
}
