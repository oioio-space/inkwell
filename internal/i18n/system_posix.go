//go:build !darwin && !windows

package i18n

// Preferred returns the system's list of languages (rule L-1): on Linux and the BSDs, the environment's, which is
// also the only place they keep it.
func Preferred(getenv func(string) string) []string {
	if !hasLocale(getenv) {
		return nil
	}
	return SystemList(getenv)
}
