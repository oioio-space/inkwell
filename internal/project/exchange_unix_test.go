//go:build linux || darwin

package project

import (
	"errors"
	"io/fs"
	"testing"

	"golang.org/x/sys/unix"
)

// TestExchangeErrClassification (§14.8 step 3, plan §8.7 h): a file system that cannot exchange
// sends the write to the fallback; a name gone is « deleted since the recheck »; two mounts fail
// closed; any other error is returned as it is.
func TestExchangeErrClassification(t *testing.T) {
	for _, tt := range []struct {
		in   error
		want error
	}{
		{unix.EINVAL, errNoNative},
		{unix.ENOSYS, errNoNative},
		{unix.ENOTSUP, errNoNative},
		{unix.EOPNOTSUPP, errNoNative},
		{unix.ENOENT, fs.ErrNotExist},
		{unix.EXDEV, ErrNoSafeReplace},
		{unix.EACCES, unix.EACCES},
		{unix.EIO, unix.EIO},
	} {
		got := exchangeErr(tt.in)
		if !errors.Is(got, tt.want) {
			t.Errorf("exchangeErr(%v) = %v, want %v", tt.in, got, tt.want)
		}
		if !errors.Is(tt.want, errNoNative) && errors.Is(got, errNoNative) {
			t.Errorf("exchangeErr(%v) = %v: a hard error sent to the fallback", tt.in, got)
		}
	}
	if err := exchangeErr(nil); err != nil {
		t.Errorf("exchangeErr(nil) = %v", err)
	}
}
