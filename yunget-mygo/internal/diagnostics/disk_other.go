//go:build !windows

package diagnostics

func freeDiskSpaceBytes(string) (uint64, bool) {
	return 0, false
}
