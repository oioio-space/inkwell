package project

import (
	"io/fs"
	"syscall"
	"time"
)

// changeTime returns the inode change time of the file, which a user cannot set (unlike the modification time,
// which cp -p, touch -r, unzip or a backup restore put back), and whether the platform tells it.
func changeTime(info fs.FileInfo) (time.Time, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return time.Time{}, false
	}
	return time.Unix(st.Ctimespec.Sec, st.Ctimespec.Nsec), true
}
