//go:build linux

package project

import "golang.org/x/sys/unix"

// exchangeSys is renameat2 with RENAME_EXCHANGE (Linux 3.15; ext4, btrfs, tmpfs, xfs, f2fs, vfat
// 6.0 and others; not NFS, exFAT, CIFS, nor a FUSE server without rename2, which answer EINVAL).
func exchangeSys(sfd int, src string, dfd int, dst string) error {
	return unix.Renameat2(sfd, src, dfd, dst, unix.RENAME_EXCHANGE)
}
