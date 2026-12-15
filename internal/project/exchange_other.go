//go:build !linux && !darwin

package project

// oNoFollow is not known here: the judge checks the file it opened is the one it found.
const oNoFollow = 0

// oNonBlock is not known here: the judge relies on its Lstat to never open a fifo.
const oNonBlock = 0

// exchangeNative is not available here: [errNoNative] sends the write to ReplaceFileW (Windows)
// or to the fallback.
func (p *Project) exchangeNative(string, string) error { return errNoNative }
