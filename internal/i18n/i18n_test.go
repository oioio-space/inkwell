package i18n

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/fstest"
)

// catalogDir holds the real catalogs, the same files the webview reads.
const catalogDir = "../../frontend/src/i18n"

type vectors struct {
	System []struct {
		Env  map[string]string `json:"env"`
		List []string          `json:"list"`
	} `json:"system"`
	Negotiation []struct {
		Offered []string `json:"offered"`
		Cases   [][2]any `json:"cases"`
	} `json:"negotiation"`
	Chain []struct {
		Offered []string `json:"offered"`
		Cases   [][2]any `json:"cases"`
	} `json:"chain"`
	Dir map[string][]string `json:"dir"`
}

func readVectors(t *testing.T) vectors {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(catalogDir, "testdata", "language.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func strs(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

// fakeCatalogs offers tags, each a complete catalog of the same two keys.
func fakeCatalogs(t *testing.T, tags ...string) *Catalogs {
	t.Helper()
	fsys := fstest.MapFS{}
	for _, tag := range append([]string{Source, Default}, tags...) {
		fsys[tag+".json"] = &fstest.MapFile{Data: []byte(`{"a": "` + tag + `", "native.x": "x {$v}"}`)}
	}
	c, err := Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func realCatalogs(t *testing.T) *Catalogs {
	t.Helper()
	c, err := Load(os.DirFS(catalogDir))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestI18N1bL1SystemListFollowsGettext(t *testing.T) {
	for _, c := range readVectors(t).System {
		got := SystemList(func(k string) string { return c.Env[k] })
		if !slices.Equal(got, c.List) && (len(got) != 0 || len(c.List) != 0) {
			t.Errorf("L-1 %v: list %q, want %q", c.Env, got, c.List)
		}
		// The negotiation of an empty list is English (« LANGUAGE=fr, no LANG », review minor 3).
		if len(c.List) == 0 && realCatalogs(t).Negotiate(got) != Default {
			t.Errorf("L-1 %v: an empty list does not negotiate to %s", c.Env, Default)
		}
	}
	if got := Preferred(func(string) string { return "" }); len(got) != 0 {
		t.Errorf("L-1 no locale in the environment: %q", got)
	}
}

func TestI18N1bL2NegotiationAcceptsHighConfidenceOnly(t *testing.T) {
	for _, n := range readVectors(t).Negotiation {
		c := fakeCatalogs(t, n.Offered...)
		for _, cs := range n.Cases {
			prefs, want := strs(cs[0]), cs[1].(string)
			if got := c.Negotiate(prefs); got != want {
				t.Errorf("L-2 offered %v, prefs %q: %q, want %q", n.Offered, prefs, got, want)
			}
		}
	}
	// The answer is the catalog's own tag, never the matcher's (fr-u-rg-cazzzz).
	if got := realCatalogs(t).Negotiate([]string{"fr-CA"}); got != "fr" {
		t.Errorf("L-2 fr-CA on the real catalogs: %q", got)
	}
}

func TestI18N1bL3ChainEndsInEnglishThenFrench(t *testing.T) {
	for _, n := range readVectors(t).Chain {
		c := fakeCatalogs(t, n.Offered...)
		for _, cs := range n.Cases {
			tag, want := cs[0].(string), strs(cs[1])
			if got := c.Chain(tag); !slices.Equal(got, want) {
				t.Errorf("L-3 offered %v, %s: chain %q, want %q", n.Offered, tag, got, want)
			}
		}
	}
	// A key the chosen catalog lacks reads the next one of the chain.
	c := &Catalogs{messages: map[string]map[string]string{"fr-CA": {}, "fr": {"k": "fr"}, "en": {"k": "en"}}}
	if m, ok := c.Message([]string{"fr-CA", "fr", "en"}, "k"); !ok || m != "fr" {
		t.Errorf("L-3 fr-CA then fr: %q %v", m, ok)
	}
}

func TestI18N1bL4OfferedAreTheCompleteCatalogs(t *testing.T) {
	fsys := fstest.MapFS{
		"fr.json":     {Data: []byte(`{"a": "1", "b": "2"}`)},
		"en.json":     {Data: []byte(`{"a": "1", "b": "2"}`)},
		"eo.json":     {Data: []byte(`{"a": "1", "b": "2"}`)}, // complete: offered with no code
		"xx.json":     {Data: []byte(`{"a": "1", "b": "2"}`)}, // complete, but no language's tag
		"de.json":     {Data: []byte(`{"a": "1"}`)},           // incomplete
		"es.json":     {Data: []byte(`{"a": "1", "b": "2", "c": "3"}`)},
		"messages.ts": {Data: []byte(`x`)},
	}
	c, err := Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Offered(); !slices.Equal(got, []string{"en", "eo", "fr"}) {
		t.Errorf("L-4 offered %q, want en, eo, fr", got)
	}
	if got := realCatalogs(t).Offered(); !slices.Equal(got, []string{"en", "fr"}) {
		t.Errorf("L-4 the shipped catalogs: %q", got)
	}
	if _, err := Load(fstest.MapFS{"fr.json": {Data: []byte(`{}`)}}); err == nil {
		t.Error("L-4 a source without a complete en.json loads")
	}
	for k, want := range readVectors(t).Dir {
		for _, tag := range want {
			if Dir(tag) != k {
				t.Errorf("L-6 Dir(%s) = %s, want %s", tag, Dir(tag), k)
			}
		}
	}
}

func TestI18N1bL5ChoiceIsKeptPerDevice(t *testing.T) {
	home := t.TempDir()
	c := fakeCatalogs(t, "de")
	l := New(c, []string{"fr-FR"}, home, nil)
	if st := l.State(); st.Choice != System || st.Lang != "fr" || st.System != "fr" {
		t.Fatalf("L-5 default: %+v", st)
	}
	st, err := l.Set("de")
	if err != nil || st.Lang != "de" || st.Choice != "de" || st.System != "fr" {
		t.Fatalf("L-5 set de: %+v %v", st, err)
	}
	info, err := os.Stat(filepath.Join(home, ChoiceFile))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("L-5 %s: %v %v, want 0600", ChoiceFile, info, err)
	}
	if got := New(c, []string{"fr-FR"}, home, nil).State().Lang; got != "de" {
		t.Errorf("L-5 the choice is read again at start: %s", got)
	}
	if _, err := l.Set("zz"); err == nil {
		t.Error("L-5 an unknown choice is accepted")
	} else if e, ok := errors.AsType[*Error](err); !ok || e.Code != CodeUnknownLanguage {
		t.Errorf("L-5 an unknown choice: %v", err)
	}
	// No longer offered, unreadable: the system.
	for _, data := range []string{`{"choice": "de"}`, `{"choice": "zz"}`, `not json`} {
		_ = os.WriteFile(filepath.Join(home, ChoiceFile), []byte(data), 0o600)
		got := New(fakeCatalogs(t), []string{"fr-FR"}, home, nil).State()
		if got.Choice != System || got.Lang != "fr" {
			t.Errorf("L-5 %s with en and fr only: %+v", data, got)
		}
	}
	// Written atomically: no temporary file is left, and the file is the whole choice.
	l = New(c, nil, home, nil)
	var wg sync.WaitGroup
	for _, choice := range []string{"de", "fr", "en", System, "de", "fr"} {
		wg.Go(func() { _, _ = l.Set(choice) })
	}
	wg.Wait()
	b, _ := os.ReadFile(filepath.Join(home, ChoiceFile))
	var f choiceFile
	if err := json.Unmarshal(b, &f); err != nil || f.Choice != l.State().Choice {
		t.Errorf("L-5 two windows choosing at once: the file says %q, the answer %q (%v)", b, l.State().Choice, err)
	}
	entries, _ := os.ReadDir(home)
	if len(entries) != 1 {
		t.Errorf("L-5 the profile holds %d entries, want only %s", len(entries), ChoiceFile)
	}
}

func TestI18N1bL9ErrorsCarryCodes(t *testing.T) {
	var got map[string]any
	coded := &Error{Code: CodeUnknownPerson, Args: map[string]string{"who": "Ana"}, Err: errors.New("no such person")}
	for _, err := range []error{coded, errors.Join(errors.New("wrapping"), coded)} {
		if err := json.Unmarshal(MarshalError(err), &got); err != nil {
			t.Fatal(err)
		}
		if got["code"] != "unknown-person" || got["args"].(map[string]any)["who"] != "Ana" {
			t.Errorf("L-9 a coded error: %v", got)
		}
	}
	raw := MarshalError(errors.New("disk on fire /home/ana/secret"))
	if string(raw) != `{"code":"internal"}` {
		t.Errorf("L-9 a plain error is sent as %s, want the internal code only", raw)
	}
	// Every code is an error.* key of every catalog (the codes are generated from them).
	c := realCatalogs(t)
	for _, code := range Codes {
		for _, tag := range c.Offered() {
			if _, ok := c.messages[tag]["error."+string(code)]; !ok {
				t.Errorf("L-9 %s.json lacks error.%s", tag, code)
			}
		}
	}
}

func TestI18N1bL10NativeTextsAreSimpleAndIsolated(t *testing.T) {
	c := realCatalogs(t)
	n := 0
	for _, tag := range c.Offered() {
		for k, m := range c.messages[tag] {
			if len(k) > 7 && k[:7] == "native." {
				n++
				if _, err := parseSimple(m); err != nil {
					t.Errorf("L-10 %s %s is not a simple pattern: %v", tag, k, err)
				}
			}
		}
	}
	if n < 40 {
		t.Errorf("L-10 %d native.* messages in fr and en, want at least 20 each", n)
	}
	for _, bad := range []string{".input {$a :number}{{x}}", "a {$b :number}", "{|lit|}", "a {#b}", "a }", "a {$", `\q`} {
		if _, err := parseSimple(bad); err == nil {
			t.Errorf("L-10 %q is taken for a simple pattern", bad)
		}
	}
	if p, err := parseSimple(`a \{ {$x} \\`); err != nil || len(p) != 3 || p[0].text != "a { " || p[2].text != ` \` {
		t.Errorf("L-10 escapes: %+v %v", p, err)
	}
	b, err := os.ReadFile(filepath.Join(catalogDir, "testdata", "isolation.json"))
	if err != nil {
		t.Fatal(err)
	}
	var iso struct {
		Message string `json:"message"`
		Cases   []struct{ Dir, Value, Want string }
	}
	if err := json.Unmarshal(b, &iso); err != nil {
		t.Fatal(err)
	}
	parts, err := parseSimple(iso.Message)
	if err != nil {
		t.Fatal(err)
	}
	for _, cs := range iso.Cases {
		if got, err := format(parts, map[string]string{"f": cs.Value}, cs.Dir); err != nil || got != cs.Want {
			t.Errorf("L-10 %s %+q: %+q, want %+q (%v)", cs.Dir, cs.Value, got, cs.Want, err)
		}
	}
	if _, err := format(parts, nil, "ltr"); err == nil {
		t.Error("L-10 a missing argument formats")
	}
	// In the language in force, French then English.
	home := t.TempDir()
	l := New(c, []string{"fr"}, home, nil)
	if got := l.Text("native.close.retry", nil); got != "Réessayer" {
		t.Errorf("L-10 French: %q", got)
	}
	if _, err := l.Set("en"); err != nil {
		t.Fatal(err)
	}
	if got := l.Text("native.close.retry", nil); got != "Try again" {
		t.Errorf("L-10 after the choice of English: %q", got)
	}
	if got := l.Text("native.nope", nil); got != "native.nope" {
		t.Errorf("L-10 a missing key: %q", got)
	}
}

// TestI18N1bL7VersionRisesWithEachChoice: every choice raises the state's version, a refused one does not.
func TestI18N1bL7VersionRisesWithEachChoice(t *testing.T) {
	l := New(fakeCatalogs(t), []string{"fr"}, "", nil)
	v0 := l.State().Version
	a, _ := l.Set("en")
	b, _ := l.Set(System)
	_, _ = l.Set("zz")
	if a.Version <= v0 || b.Version <= a.Version || l.State().Version != b.Version {
		t.Errorf("L-7 versions %d, %d, %d, then %d", v0, a.Version, b.Version, l.State().Version)
	}
}
