package app_test

import (
	"cmp"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/oioio-space/inkwell/internal/app"
	"github.com/oioio-space/inkwell/internal/i18n"
)

// langPage is a frontend page with the language placeholders, as frontend/index.html has them.
const langPage = `<html lang="__UI_LANG__" dir="__UI_DIR__"><meta name="ui-locales" content="__UI_LOCALES__">`

func testLanguage(t *testing.T, system ...string) *i18n.Language {
	t.Helper()
	cat, err := i18n.Load(os.DirFS(filepath.Join("..", "..", "frontend", "src", "i18n")))
	if err != nil {
		t.Fatal(err)
	}
	return i18n.New(cat, system, t.TempDir(), nil)
}

// pages returns the frontend's page behind the middleware of lang, as the application builds it once.
func pages(lang *i18n.Language) http.Handler {
	return app.LanguagePage(lang)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, langPage)
	}))
}

// servePage returns the page as the middleware of lang serves it for a request with the Accept-Language header accept.
func servePage(t *testing.T, lang *i18n.Language, accept string) string {
	t.Helper()
	return serveWith(pages(lang), accept)
}

// serveWith returns the page h serves for a request with the Accept-Language header accept.
func serveWith(h http.Handler, accept string) string {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if accept != "" {
		req.Header.Set("Accept-Language", accept)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Body.String()
}

func want(lang, chain string) string {
	return `<html lang="` + lang + `" dir="ltr"><meta name="ui-locales" content="` + chain + `">`
}

func TestI18N1bL6PagesCarryTheAnswer(t *testing.T) {
	lang := testLanguage(t, "fr-FR")
	h := pages(lang) // built once, as the application builds it
	if got := serveWith(h, ""); got != want("fr", "fr en") {
		t.Errorf("L-6 the system's answer: %s", got)
	}
	// A change of choice shows on the next page, with no restart.
	if _, err := lang.Set("en"); err != nil {
		t.Fatal(err)
	}
	if got := serveWith(h, ""); got != want("en", "en fr") {
		t.Errorf("L-6 after the choice of English: %s", got)
	}
	// Assets other than pages pass untouched.
	script := app.LanguagePage(lang)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "__UI_LANG__")
	}))
	rec := httptest.NewRecorder()
	script.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/a.js", nil))
	if rec.Body.String() != "__UI_LANG__" {
		t.Errorf("L-6 a script was rewritten: %s", rec.Body.String())
	}
}

func TestI18N1bL7SetSwitchesEveryWindow(t *testing.T) {
	var sent []i18n.State
	s := app.NewLanguageService(testLanguage(t, "fr"), func(st i18n.State) { sent = append(sent, st) })
	if st := s.State(); st.Lang != "fr" || st.Choice != i18n.System || !slices.Equal(st.Offered, []string{"en", "fr"}) {
		t.Fatalf("L-7 state: %+v", st)
	}
	st, err := s.Set("en")
	if err != nil || st.Lang != "en" || len(sent) != 1 || sent[0].Lang != "en" || !slices.Equal(sent[0].Chain, []string{"en", "fr"}) {
		t.Fatalf("L-7 set en: %+v %v, sent %+v", st, err, sent)
	}
	if _, err := s.Set("klingon"); err == nil || len(sent) != 1 {
		t.Errorf("L-7 an unknown choice: %v, sent %d", err, len(sent))
	}
	if !strings.Contains(string(i18n.MarshalError(func() error { _, err := s.Set("zz"); return err }())), `"code":"unknown-language"`) {
		t.Error("L-7 an unknown choice is not coded")
	}
}

// TestI18N1bL7ConcurrentChoicesEndOnTheLatest: windows choosing at once may be told in any order (Set emits after
// the language's lock); each state carries a version raised under that lock, so the newest one is the one in force.
func TestI18N1bL7ConcurrentChoicesEndOnTheLatest(t *testing.T) {
	var mu sync.Mutex
	var sent []i18n.State
	s := app.NewLanguageService(testLanguage(t, "fr"), func(st i18n.State) {
		mu.Lock()
		defer mu.Unlock()
		sent = append(sent, st)
	})
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() { _, _ = s.Set([]string{"en", "fr", i18n.System}[i%3]) })
	}
	wg.Wait()
	final := s.State()
	newest := slices.MaxFunc(sent, func(a, b i18n.State) int { return cmp.Compare(a.Version, b.Version) })
	if len(sent) != 40 || newest.Version != final.Version || newest.Choice != final.Choice || newest.Lang != final.Lang {
		t.Errorf("L-7 %d states told; the newest %+v, the state in force %+v", len(sent), newest, final)
	}
	seen := map[uint64]bool{}
	for _, st := range sent {
		if seen[st.Version] {
			t.Errorf("L-7 version %d told twice", st.Version)
		}
		seen[st.Version] = true
	}
}

// TestI18N1bL9NoGoTextReachesTheWebview: a binding's error answer keeps its code (the cause) and loses Go's text,
// which Wails puts in the CallError's message; a plain-text error answer loses its text too.
func TestI18N1bL9NoGoTextReachesTheWebview(t *testing.T) {
	answer := func(status int, ctype, body string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", ctype)
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		})
	}
	call := func(h http.Handler) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		app.QuietCallErrors(h).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/wails/runtime", nil))
		return rec
	}
	rec := call(answer(http.StatusUnprocessableEntity, "application/json",
		`{"message":"open /home/ana/secret.typ: permission denied","cause":{"code":"internal"},"kind":"RuntimeError"}`))
	if got := rec.Body.String(); strings.Contains(got, "secret") || !strings.Contains(got, `"cause":{"code":"internal"}`) ||
		!strings.Contains(got, `"kind":"RuntimeError"`) || rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("L-9 a call error reaches the webview as %d %s", rec.Code, got)
	}
	if got := call(answer(http.StatusUnprocessableEntity, "text/plain", "unknown bound method /home/ana")).Body.String(); got != "" {
		t.Errorf("L-9 a plain-text error reaches the webview as %q", got)
	}
	if got := call(answer(http.StatusOK, "application/json", `{"lang":"fr"}`)).Body.String(); got != `{"lang":"fr"}` {
		t.Errorf("L-9 a result was changed: %s", got)
	}
}
