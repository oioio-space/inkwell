//go:build server

package app

import (
	"net/http"

	"golang.org/x/text/language"

	"github.com/oioio-space/inkwell/internal/i18n"
)

// requestSystem makes the page request's Accept-Language the system's list (rule L-1): in the server build of the
// end-to-end tests, the browser stands for the desktop. A header that does not parse, or names no language, leaves the list as it is.
func requestSystem(lang *i18n.Language, r *http.Request) {
	tags, _, err := language.ParseAcceptLanguage(r.Header.Get("Accept-Language"))
	if err != nil || len(tags) == 0 {
		return // no list of its own: the system's stays as it was
	}
	prefs := make([]string, len(tags))
	for i, t := range tags {
		prefs[i] = t.String()
	}
	lang.SetSystem(prefs)
}
