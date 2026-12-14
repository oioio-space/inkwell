//go:build !linux && !darwin

package project

import (
	"io/fs"
	"time"
)

// changeTime reports the change time as unknown: Windows has none in [fs.FileInfo.Sys] (it takes a handle and
// GetFileInformationByHandleEx, which the stat of an [os.Root] does not give), and the other platforms are not
// ported. The stat cache then compares size and modification time only, which a restored modification time on
// bytes of the same size defeats; the racy-timestamp margin still applies.
func changeTime(fs.FileInfo) (time.Time, bool) { return time.Time{}, false }
