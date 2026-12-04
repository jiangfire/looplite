//go:build !unix

package preview

import "os"

// Windows os.FileInfo carries no link count. An NTFS hardlink is archived with
// its full content under the chosen path, which stays a correct archive; only
// the shared-inode rejection is lost on this platform.
func fileIsHardLinked(info os.FileInfo) bool {
	return false
}
