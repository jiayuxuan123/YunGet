//go:build !windows

package platform

// TaskbarState 表示任务栏进度条状态（非 Windows 平台为安全空操作）。
type TaskbarState int

const (
	TaskbarNone TaskbarState = iota
	TaskbarNormal
	TaskbarPaused
	TaskbarError
	TaskbarIndeterminate
)

// SetTaskbarProgress 在非 Windows 平台为空操作。
func SetTaskbarProgress(TaskbarState, uint64, uint64) {}
