//go:build !windows

package diagnostics

func FreeDiskSpaceBytes(dir string) (uint64, bool) {
	return freeDiskSpaceBytes(dir)
}

func freeDiskSpaceBytes(string) (uint64, bool) {
	return 0, false
}
