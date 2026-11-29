package main

import (
	"io/fs"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"

	"github.com/oioio-space/inkwell"
	"github.com/oioio-space/inkwell/internal/i18n"
)

// catalogs are the interface's catalogs, embedded in the root package and checked by internal/i18n's tests.
var catalogs = sync.OnceValue(func() *i18n.Catalogs {
	sub, err := fs.Sub(inkwell.Catalogs, inkwell.CatalogDir)
	if err == nil {
		var c *i18n.Catalogs
		if c, err = i18n.Load(sub); err == nil {
			return c
		}
	}
	panic("inkwell: the embedded catalogs do not load: " + err.Error())
})

// uiLanguage is the interface language of this process (docs/plans/2026-11-29-i18n1b-language.md): set by the start
// from the system's list and the profile's choice, changed by the webview through app.LanguageService.
var uiLanguage atomic.Pointer[i18n.Language]

// loadLanguage returns the language of a launch: the system's list of getenv and the choice kept in the profile
// folder profile (rule L-5), and makes it the process's.
func loadLanguage(getenv func(string) string, profile string, log *slog.Logger) *i18n.Language {
	l := i18n.New(catalogs(), i18n.Preferred(getenv), profile, log)
	uiLanguage.Store(l)
	return l
}

// processLanguage returns the process's language; before a start set it (a view under test), the environment's.
func processLanguage() *i18n.Language {
	if l := uiLanguage.Load(); l != nil {
		return l
	}
	l := i18n.New(catalogs(), i18n.Preferred(os.Getenv), "", nil)
	uiLanguage.CompareAndSwap(nil, l)
	return uiLanguage.Load()
}

// nativeText is the native.* message key in the process's language (rule L-10).
func nativeText(key string) string { return processLanguage().Text(key, nil) }

// The labels of the close window, which WC1's native walk also looks for.
func savingLabel() string { return nativeText("native.close.saving") }
func retryLabel() string  { return nativeText("native.close.retry") }
func forceLabel() string  { return nativeText("native.close.force") }
