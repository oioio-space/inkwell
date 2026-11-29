package app

import (
	"net/http"
	"strings"

	"github.com/oioio-space/inkwell/internal/i18n"
)

// LanguageEvent is the Wails event every window receives when the interface language changes (rule L-7).
const LanguageEvent = "i18n:language"

// LanguageService is the webview's access to the interface language (docs/plans/2026-11-29-i18n1b-language.md):
// the state the Preferences row shows, and the person's choice.
type LanguageService struct {
	lang *i18n.Language
	emit func(i18n.State)
}

// NewLanguageService returns the service of lang; emit sends a new state to every window.
func NewLanguageService(lang *i18n.Language, emit func(i18n.State)) *LanguageService {
	return &LanguageService{lang: lang, emit: emit}
}

// State returns the language in force, the choice, the system's answer and the offered languages.
func (s *LanguageService) State() i18n.State { return s.lang.State() }

// Set makes choice (« system » or an offered tag) the language in force, keeps it on this device, and tells every
// window (rule L-7).
func (s *LanguageService) Set(choice string) (i18n.State, error) {
	st, err := s.lang.Set(choice)
	if err != nil {
		return st, err
	}
	s.emit(st)
	return st, nil
}

// The placeholders of every HTML page of the frontend, replaced per request by [LanguagePage] (rule L-6).
const (
	langPlaceholder    = "__UI_LANG__"
	dirPlaceholder     = "__UI_DIR__"
	localesPlaceholder = "__UI_LOCALES__"
)

// LanguagePage returns asset-server middleware that writes the language in force into each HTML page it serves:
// `<html lang dir>` and the chain, so the webview has Go's answer before any script runs (rules L-2, L-6). It is
// read per request: a change of choice shows on the next load.
func LanguagePage(lang *i18n.Language) func(http.Handler) http.Handler {
	return pageRewriteBy(func(r *http.Request) *strings.Replacer {
		requestSystem(lang, r)
		st := lang.State()
		return strings.NewReplacer(langPlaceholder, st.Lang, dirPlaceholder, st.Dir,
			localesPlaceholder, strings.Join(st.Chain, " "))
	})
}
