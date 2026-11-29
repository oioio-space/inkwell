package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/internal/i18n"
	"github.com/oioio-space/inkwell/internal/instance"
)

// TestI18N1bL5SecondLaunchTellsInTheChosenLanguage: the start reads the profile's choice before any notification,
// so a launch that finds Inkwell not responding speaks the language the person chose, whatever the environment.
func TestI18N1bL5SecondLaunchTellsInTheChosenLanguage(t *testing.T) {
	for _, tc := range []struct{ choice, env, title string }{
		{"en", "fr_FR.UTF-8", "Inkwell is not responding"},
		{"fr", "en_US.UTF-8", "Inkwell ne répond pas"},
		{"system", "fr_FR.UTF-8", "Inkwell ne répond pas"},
	} {
		profile := t.TempDir()
		if err := os.WriteFile(filepath.Join(profile, i18n.ChoiceFile), []byte(`{"choice":"`+tc.choice+`"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		d := fakeDeps(t, map[string]string{"LANG": tc.env})
		d.homeDir = func() (string, error) { return profile, nil }
		d.start = func(context.Context, string, instance.Request) (*instance.Primary, error) {
			return nil, instance.ErrNotResponding
		}
		var got []message
		d.notify = func(m message) { got = append(got, m) }
		if code := startup(nil, d); code != exitNoAnswer || len(got) != 1 || got[0].title != tc.title {
			t.Errorf("L-5 choice %s, LANG %s: exit %d, told %q, want %q", tc.choice, tc.env, code, got, tc.title)
		}
	}
}

// TestI18N1bL10CloseWindowSpeaksTheAnswer: the close window's title, labels and body follow the process's
// language, French texts unchanged, and the file names are isolated.
func TestI18N1bL10CloseWindowSpeaksTheAnswer(t *testing.T) {
	old := uiLanguage.Load()
	t.Cleanup(func() { uiLanguage.Store(old) })
	view := closeView{all: true, failure: closeFrame{Reason: "disk-full", Files: []string{"main.typ", "ملف.typ"}}}

	loadLanguage(func(k string) string { return map[string]string{"LANG": "fr_FR.UTF-8"}[k] }, "", nil)
	fr := "Modifications à vérifier dans les fichiers suivants\n\nmain.typ, \u2068ملف.typ\u2069\n\n" +
		"Libérez de l’espace, puis réessayez.\n\n" +
		"Rouvrez le même projet sur cet appareil pour retrouver les modifications déjà enregistrées.\n\n" + //nolint:misspell // French
		"Si le texte est encore visible, vous pouvez le copier en revenant à l’éditeur.\n\n" +
		"« Fermer quand même » ferme toutes les fenêtres d’Inkwell."
	if got := view.message(); got != fr {
		t.Errorf("L-10 French body:\n%q\nwant\n%q", got, fr)
	}
	if savingLabel() != "Enregistrement…" || retryLabel() != "Réessayer" || forceLabel() != "Fermer quand même" {
		t.Errorf("L-10 French labels: %q %q %q", savingLabel(), retryLabel(), forceLabel())
	}

	if _, err := processLanguage().Set("en"); err != nil {
		t.Fatal(err)
	}
	if got := view.message(); !strings.HasPrefix(got, "Changes to check in the following files") || !strings.Contains(got, "Free some space") {
		t.Errorf("L-10 English body: %q", got)
	}
	if retryLabel() != "Try again" || forceLabel() != "Close anyway" || nativeText("native.close.title") != "Saving interrupted" {
		t.Errorf("L-10 English labels: %q %q", retryLabel(), forceLabel())
	}
	if got := (closeView{failure: closeFrame{Reason: "crashed"}}).message(); !strings.Contains(got, "only in the window are lost") {
		t.Errorf("L-10 English, crashed: %q", got)
	}
}
