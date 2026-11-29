//go:build windows

package i18n

import "golang.org/x/sys/windows"

// Preferred returns the system's list of languages (rule L-1): an explicit locale in the environment wins (the
// plan's §6); otherwise the user's interface languages, GetUserPreferredUILanguages(MUI_LANGUAGE_NAME).
func Preferred(getenv func(string) string) []string {
	if hasLocale(getenv) {
		return SystemList(getenv)
	}
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return nil
	}
	return langs
}
