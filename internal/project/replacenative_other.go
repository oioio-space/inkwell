//go:build !windows

package project

// replaceNative is Windows's ReplaceFileW, absent here: the exchange publishes instead.
func (p *Project) replaceNative(replaceNames) (recovery, bool, error) { return 0, false, nil }
