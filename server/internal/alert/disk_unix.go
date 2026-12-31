//go:build linux || darwin

package alert

import "syscall"

// DiskUsed is how full the disk that holds a path is, from 0 to 1, or -1 if that is unknown.
func DiskUsed(path string) float64 {
	var st syscall.Statfs_t
	if syscall.Statfs(path, &st) != nil || st.Blocks == 0 {
		return -1
	}
	used, free := float64(st.Blocks-st.Bfree), float64(st.Bavail) // some of what is free is kept for the system
	return used / (used + free)
}
