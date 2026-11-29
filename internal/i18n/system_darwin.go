//go:build darwin

package i18n

import (
	"sync"

	"github.com/ebitengine/purego"
)

// coreFoundation are the CoreFoundation functions [Preferred] calls, loaded once through purego: own code imports
// no C (tools/archexec), the system's library is called directly.
var coreFoundation = sync.OnceValues(func() (*cf, error) {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation",
		purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	c := &cf{}
	purego.RegisterLibFunc(&c.preferredLanguages, lib, "CFLocaleCopyPreferredLanguages")
	purego.RegisterLibFunc(&c.arrayCount, lib, "CFArrayGetCount")
	purego.RegisterLibFunc(&c.arrayValue, lib, "CFArrayGetValueAtIndex")
	purego.RegisterLibFunc(&c.stringCString, lib, "CFStringGetCString")
	purego.RegisterLibFunc(&c.release, lib, "CFRelease")
	return c, nil
})

type cf struct {
	preferredLanguages func() uintptr
	arrayCount         func(array uintptr) int
	arrayValue         func(array uintptr, i int) uintptr
	stringCString      func(s uintptr, buf *byte, size int, encoding uint32) bool
	release            func(ref uintptr)
}

const cfStringEncodingUTF8 = 0x08000100

// Preferred returns the system's list of languages (rule L-1): an explicit locale in the environment wins (the
// plan's §6); otherwise the user's languages, CFLocaleCopyPreferredLanguages.
func Preferred(getenv func(string) string) []string {
	if hasLocale(getenv) {
		return SystemList(getenv)
	}
	c, err := coreFoundation()
	if err != nil {
		return nil
	}
	langs := c.preferredLanguages()
	if langs == 0 {
		return nil
	}
	defer c.release(langs)
	var out []string
	buf := make([]byte, 64) // a BCP 47 tag of the system's list is short; a longer one is skipped
	for i := range c.arrayCount(langs) {
		if s := c.arrayValue(langs, i); s != 0 && c.stringCString(s, &buf[0], len(buf), cfStringEncodingUTF8) {
			n := 0
			for n < len(buf) && buf[n] != 0 {
				n++
			}
			out = append(out, string(buf[:n]))
		}
	}
	return out
}
