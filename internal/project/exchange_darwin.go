//go:build darwin

package project

import "golang.org/x/sys/unix"

// exchangeSys is renameatx_np with RENAME_SWAP (APFS and HFS+; a volume without
// VOL_CAP_INT_RENAME_SWAP answers ENOTSUP).
func exchangeSys(sfd int, src string, dfd int, dst string) error {
	return unix.RenameatxNp(sfd, src, dfd, dst, unix.RENAME_SWAP)
}
