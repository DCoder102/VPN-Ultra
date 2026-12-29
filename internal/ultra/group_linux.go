package ultra

import (
	"os"
	"syscall"
)

// A setgid service directory assigns the final group at creation time.
func nativeGroup(file *os.File, gid int) bool {
	info, err := file.Stat()
	if err != nil {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Gid) == gid
}
