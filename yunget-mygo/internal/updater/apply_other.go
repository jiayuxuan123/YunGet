//go:build !windows

package updater

import "fmt"

// ApplyUpdate 在非 Windows 平台返回明确提示。
func ApplyUpdate(mode, artifactPath string) error {
	return fmt.Errorf("自动应用更新仅支持 Windows 平台（mode=%s, path=%s）", mode, artifactPath)
}
