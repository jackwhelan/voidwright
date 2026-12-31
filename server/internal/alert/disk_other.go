//go:build !linux && !darwin

package alert

// DiskUsed is unknown here.
func DiskUsed(string) float64 { return -1 }
