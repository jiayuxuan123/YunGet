package updater

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// PruneStaleUpdateCacheIn 清理指定临时目录下超龄的云取更新残留（旧版本安装包目录、暂存目录与自更新脚本）。
// 仅操作云取专属前缀项，绝不触碰应用数据目录、进行中的新版本文件或 apply.log。
func PruneStaleUpdateCacheIn(tempRoot string, maxAge time.Duration, now time.Time) (removed int, reclaimedBytes int64) {
	if strings.TrimSpace(tempRoot) == "" || maxAge <= 0 {
		return 0, 0
	}
	cutoff := now.Add(-maxAge)

	// 1. 清理 %TEMP%/yunget-updates/<old-ver>（保留 apply.log）
	updatesRoot := filepath.Join(tempRoot, "yunget-updates")
	if entries, err := os.ReadDir(updatesRoot); err == nil {
		for _, e := range entries {
			if strings.EqualFold(e.Name(), "apply.log") {
				continue
			}
			full := filepath.Join(updatesRoot, e.Name())
			info, err := e.Info()
			if err != nil || info.ModTime().After(cutoff) {
				continue
			}
			sz := pathSize(full)
			if os.RemoveAll(full) == nil {
				removed++
				reclaimedBytes += sz
			}
		}
	}

	// 2. 清理 %TEMP%/yunget-stage-* 目录与 yunget-apply-*.ps1 脚本
	if entries, err := os.ReadDir(tempRoot); err == nil {
		for _, e := range entries {
			name := strings.ToLower(e.Name())
			isStageDir := e.IsDir() && strings.HasPrefix(name, "yunget-stage-")
			isApplyScript := !e.IsDir() && strings.HasPrefix(name, "yunget-apply-") && strings.HasSuffix(name, ".ps1")
			if !isStageDir && !isApplyScript {
				continue
			}
			full := filepath.Join(tempRoot, e.Name())
			info, err := e.Info()
			if err != nil || info.ModTime().After(cutoff) {
				continue
			}
			sz := pathSize(full)
			if os.RemoveAll(full) == nil {
				removed++
				reclaimedBytes += sz
			}
		}
	}
	return removed, reclaimedBytes
}

// PruneStaleUpdateCache 使用系统默认临时目录清理超过 maxAge 的旧更新缓存。
func PruneStaleUpdateCache(maxAge time.Duration) (int, int64) {
	return PruneStaleUpdateCacheIn(os.TempDir(), maxAge, time.Now())
}

func pathSize(root string) int64 {
	var total int64
	_ = filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}
