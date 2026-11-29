//go:build !server

package app_test

import "testing"

func TestI18N1bL1DesktopIgnoresAcceptLanguage(t *testing.T) {
	lang := testLanguage(t, "fr-FR")
	if got := servePage(t, lang, "en-US,en;q=0.9"); got != want("fr", "fr en") {
		t.Errorf("L-1 the desktop took the request's language: %s", got)
	}
	if st := lang.State(); st.System != "fr" {
		t.Errorf("L-1 the desktop's system answer changed: %+v", st)
	}
}
