//go:build unix

package preview

import (
	"os"
	"syscall"
)

// fileIsHardLinked reports a link count above one: archiving one link archives
// every path pointing at the same inode, which the preview archive forbids.
func fileIsHardLinked(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink > 1
}
