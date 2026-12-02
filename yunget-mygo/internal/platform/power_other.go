//go:build !windows

package platform

// SleepSystem 在非 Windows 平台为空操作。
func SleepSystem() error { return nil }

// HibernateSystem 在非 Windows 平台为空操作。
func HibernateSystem() error { return nil }
