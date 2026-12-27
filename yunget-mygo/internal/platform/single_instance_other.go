//go:build !windows

package platform

// SingleInstanceGuard 非 Windows 平台占位实现。
type SingleInstanceGuard struct{}

func (g *SingleInstanceGuard) Release() {}

func AcquireSingleInstance(_, _ string) (*SingleInstanceGuard, bool) {
	return &SingleInstanceGuard{}, false
}
