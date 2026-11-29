//go:build server

package app_test

import "testing"

func TestI18N1bL1ServerReadsAcceptLanguage(t *testing.T) {
	lang := testLanguage(t, "fr-FR")
	// In order: the last page served decides the binding's system answer (a map's order is random).
	for _, c := range []struct{ accept, want string }{
		{"fr-CA,fr;q=0.9", want("fr", "fr en")},
		{"en-GB", want("en", "en fr")},
		{"de-DE,de;q=0.9", want("en", "en fr")},
		{"zh-TW", want("en", "en fr")},
		{"de;q=0.5,fr-BE;q=0.8", want("fr", "fr en")},
	} {
		if got := servePage(t, lang, c.accept); got != c.want {
			t.Errorf("L-1 Accept-Language %q: %s, want %s", c.accept, got, c.want)
		}
	}
	if st := lang.State(); st.System != "fr" {
		t.Errorf("L-1 the binding's system answer is the last page's: %+v", st)
	}
}
