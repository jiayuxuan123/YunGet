package uiapp

import (
	"archive/zip"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/diagnostics"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

const maxZipExtractFileBytes = 16 << 30 // 16 GiB 单文件解压上限

var hashVerifySeqGen atomic.Uint64

// CategorySubdirForFile 按文件扩展名返回自动归档子目录名称（视频/音乐/压缩包/文档/安装包/图片），未命中返回空字符串。
func CategorySubdirForFile(fileName string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(strings.TrimSpace(fileName)), "."))
	switch ext {
	case "mp4", "mkv", "avi", "mov", "flv", "wmv", "webm", "m4v", "m4s", "ts", "m3u8", "rmvb", "mpg", "mpeg":
		return "视频"
	case "mp3", "flac", "wav", "aac", "ogg", "m4a", "wma", "opus", "ape", "alac":
		return "音乐"
	case "zip", "rar", "7z", "tar", "gz", "tgz", "xz", "bz2", "zst", "iso", "cab":
		return "压缩包"
	case "pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "md", "csv", "epub", "rtf", "odt":
		return "文档"
	case "exe", "msi", "msix", "appx", "apk", "aab", "dmg", "pkg", "deb", "rpm", "appimage":
		return "安装包"
	case "jpg", "jpeg", "png", "webp", "gif", "bmp", "svg", "ico", "tiff", "heic", "avif", "raw":
		return "图片"
	default:
		return ""
	}
}

// SafeExtractZip 安全解压 ZIP 到目标目录，严格防御 ZipSlip 路径穿越与符号链接逃逸。
func SafeExtractZip(zipPath, destDir string) (int, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, err
	}
	defer func() { _ = zr.Close() }()

	cleanDest, err := filepath.Abs(filepath.Clean(destDir))
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(cleanDest, 0o755); err != nil {
		return 0, err
	}

	extracted := 0
	for _, f := range zr.File {
		rawName := strings.ReplaceAll(f.Name, "\\", "/")
		if strings.HasPrefix(rawName, "/") || strings.Contains(rawName, ":") {
			return extracted, fmt.Errorf("拒绝非法压缩包路径：%s", f.Name)
		}
		cleanRel := filepath.Clean(filepath.FromSlash(rawName))
		if cleanRel == "." || cleanRel == "" {
			continue
		}
		if cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) || filepath.IsAbs(cleanRel) {
			return extracted, fmt.Errorf("检测到 ZipSlip 路径穿越：%s", f.Name)
		}
		targetPath := filepath.Join(cleanDest, cleanRel)
		rel, relErr := filepath.Rel(cleanDest, targetPath)
		if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return extracted, fmt.Errorf("检测到 ZipSlip 目标越界：%s", f.Name)
		}

		// 跳过符号链接，防止目录逃逸
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if f.FileInfo().IsDir() {
			if mkErr := os.MkdirAll(targetPath, 0o755); mkErr != nil {
				return extracted, mkErr
			}
			continue
		}

		if mkErr := os.MkdirAll(filepath.Dir(targetPath), 0o755); mkErr != nil {
			return extracted, mkErr
		}
		rc, openErr := f.Open()
		if openErr != nil {
			return extracted, openErr
		}
		out, createErr := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if createErr != nil {
			_ = rc.Close()
			return extracted, createErr
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, maxZipExtractFileBytes))
		closeOutErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return extracted, copyErr
		}
		if closeOutErr != nil {
			return extracted, closeOutErr
		}
		extracted++
	}
	return extracted, nil
}

func (a *App) maybeAutoExtractZipLocked(rec store.DownloadRecord) {
	if rec.SavePath == "" || !strings.HasSuffix(strings.ToLower(rec.SavePath), ".zip") {
		return
	}
	if a.extractedZipIDs == nil {
		a.extractedZipIDs = map[string]bool{}
	}
	if a.extractedZipIDs[rec.ID] {
		return
	}
	a.extractedZipIDs[rec.ID] = true

	zipPath := rec.SavePath
	stem := strings.TrimSuffix(filepath.Base(zipPath), filepath.Ext(zipPath))
	if stem == "" {
		stem = "extracted"
	}
	destDir := filepath.Join(filepath.Dir(zipPath), stem)

	go func(fileName, zp, dd string) {
		count, err := SafeExtractZip(zp, dd)
		if err != nil {
			a.store.AddLog("ERROR", "extract", fmt.Sprintf("自动解压失败 [%s]：%v", fileName, err))
			a.notify(fmt.Sprintf("自动解压失败（%s）：%v", fileName, err))
			return
		}
		a.store.AddLog("INFO", "extract", fmt.Sprintf("已自动解压 %s 到 %s（共 %d 个文件）", fileName, dd, count))
		a.notify(fmt.Sprintf("已自动解压「%s」至同名目录（%d 个文件）", fileName, count))
	}(rec.FileName, zipPath, destDir)
}

// ComputeFileHashes 单遍流式计算文件的 MD5、SHA-1 与 SHA-256 十六进制摘要。
func ComputeFileHashes(path string) (md5Hex, sha1Hex, sha256Hex string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", "", "", err
	}
	defer func() { _ = f.Close() }()

	hMD5 := md5.New()
	hSHA1 := sha1.New()
	hSHA256 := sha256.New()
	mw := io.MultiWriter(hMD5, hSHA1, hSHA256)
	buf := make([]byte, 256*1024)
	if _, err := io.CopyBuffer(mw, f, buf); err != nil {
		return "", "", "", err
	}
	return hex.EncodeToString(hMD5.Sum(nil)),
		hex.EncodeToString(hSHA1.Sum(nil)),
		hex.EncodeToString(hSHA256.Sum(nil)),
		nil
}

func matchHashAlgorithm(expected, md5Hex, sha1Hex, sha256Hex string) string {
	norm := strings.ToLower(strings.TrimSpace(expected))
	if norm == "" {
		return ""
	}
	switch norm {
	case strings.ToLower(md5Hex):
		if md5Hex != "" {
			return "MD5"
		}
	case strings.ToLower(sha1Hex):
		if sha1Hex != "" {
			return "SHA-1"
		}
	case strings.ToLower(sha256Hex):
		if sha256Hex != "" {
			return "SHA-256"
		}
	}
	return ""
}

func (a *App) openHashVerifyLocked(rec store.DownloadRecord) {
	seq := hashVerifySeqGen.Add(1)
	a.hashVerifySeq = seq
	a.hashVerifyTaskID = rec.ID
	a.hashVerifyPath = rec.SavePath
	a.hashVerifyName = rec.FileName
	a.hashVerifyBusy = true
	a.hashVerifyErr = ""
	a.hashVerifyMD5 = ""
	a.hashVerifySHA1 = ""
	a.hashVerifySHA256 = ""
	a.hashVerifyExpected = ""

	go func(expectedSeq uint64, filePath string) {
		m5, s1, s256, err := ComputeFileHashes(filePath)
		a.mu.Lock()
		if a.hashVerifySeq == expectedSeq {
			a.hashVerifyBusy = false
			if err != nil {
				a.hashVerifyErr = "计算哈希失败：" + err.Error()
			} else {
				a.hashVerifyMD5 = m5
				a.hashVerifySHA1 = s1
				a.hashVerifySHA256 = s256
			}
		}
		a.mu.Unlock()
		a.invalidate()
	}(seq, rec.SavePath)
}

// EvaluateScheduleAction 根据当前时间与定时计划配置返回应执行的队列动作（"start" / "end" / ""）。
func EvaluateScheduleAction(now time.Time, cfg store.Settings, lastStartStamp, lastEndStamp string) (action, nextStartStamp, nextEndStamp string) {
	nextStartStamp = lastStartStamp
	nextEndStamp = lastEndStamp
	if !cfg.ScheduleEnabled {
		return "", nextStartStamp, nextEndStamp
	}
	startH := cfg.ScheduleStartHour
	endH := cfg.ScheduleEndHour
	if startH < 0 || startH > 23 || endH < 0 || endH > 23 || startH == endH {
		return "", nextStartStamp, nextEndStamp
	}
	hourStamp := now.Format("2006-01-02-15")
	curHour := now.Hour()
	if curHour == startH && lastStartStamp != hourStamp {
		return "start", hourStamp, nextEndStamp
	}
	if curHour == endH && lastEndStamp != hourStamp {
		return "end", nextStartStamp, hourStamp
	}
	return "", nextStartStamp, nextEndStamp
}

func (a *App) checkScheduledQueueLocked(now time.Time, cfg store.Settings) bool {
	_, changed := a.checkScheduledQueueActionLocked(now, cfg)
	return changed
}

func (a *App) checkScheduledQueueActionLocked(now time.Time, cfg store.Settings) (string, bool) {
	act, ns, ne := EvaluateScheduleAction(now, cfg, a.lastScheduleStart, a.lastScheduleEnd)
	a.lastScheduleStart = ns
	a.lastScheduleEnd = ne
	switch act {
	case "start":
		a.resumeAllLocked()
		a.store.AddLog("INFO", "schedule", fmt.Sprintf("定时队列到达开始时间 (%02d:00)，已自动恢复任务", cfg.ScheduleStartHour))
		a.setToastLocked(fmt.Sprintf("定时队列 (%02d:00) 已自动开始下载", cfg.ScheduleStartHour))
		return act, true
	case "end":
		a.pauseAllLocked()
		a.store.AddLog("INFO", "schedule", fmt.Sprintf("定时队列到达结束时间 (%02d:00)，已自动暂停活跃任务", cfg.ScheduleEndHour))
		a.setToastLocked(fmt.Sprintf("定时队列 (%02d:00) 已自动暂停下载", cfg.ScheduleEndHour))
		return act, true
	default:
		return "", false
	}
}

func (a *App) computeTaskbarProgressLocked() (platform.TaskbarState, uint64, uint64) {
	var (
		activeCount int
		pausedCount int
		failedCount int
		totalBytes  uint64
		doneBytes   uint64
	)
	for _, t := range a.tasks {
		switch t.State {
		case turbodl.StateQueued, turbodl.StateProbing, turbodl.StateTransferring, turbodl.StatePausing, turbodl.StateVerifying:
			activeCount++
			if t.TotalBytes > 0 {
				totalBytes += uint64(t.TotalBytes)
				dl := t.Downloaded
				if dl > uint64(t.TotalBytes) {
					dl = uint64(t.TotalBytes)
				}
				doneBytes += dl
			}
		case turbodl.StatePaused:
			pausedCount++
			if t.TotalBytes > 0 {
				totalBytes += uint64(t.TotalBytes)
				dl := t.Downloaded
				if dl > uint64(t.TotalBytes) {
					dl = uint64(t.TotalBytes)
				}
				doneBytes += dl
			}
		case turbodl.StateFailed:
			failedCount++
			if t.TotalBytes > 0 {
				totalBytes += uint64(t.TotalBytes)
				dl := t.Downloaded
				if dl > uint64(t.TotalBytes) {
					dl = uint64(t.TotalBytes)
				}
				doneBytes += dl
			}
		}
	}

	if activeCount == 0 && pausedCount == 0 && failedCount == 0 {
		return platform.TaskbarNone, 0, 0
	}
	if failedCount > 0 {
		if totalBytes == 0 {
			return platform.TaskbarError, 1, 1
		}
		if doneBytes == 0 {
			return platform.TaskbarError, 1, totalBytes
		}
		return platform.TaskbarError, doneBytes, totalBytes
	}
	if activeCount > 0 {
		if totalBytes == 0 {
			return platform.TaskbarIndeterminate, 0, 0
		}
		return platform.TaskbarNormal, doneBytes, totalBytes
	}
	if totalBytes == 0 {
		return platform.TaskbarPaused, 1, 2
	}
	if doneBytes == 0 {
		return platform.TaskbarPaused, 1, totalBytes
	}
	return platform.TaskbarPaused, doneBytes, totalBytes
}

func (a *App) syncTaskbarProgressLocked() {
	st, done, total := a.computeTaskbarProgressLocked()
	if st == a.lastTaskbarState && done == a.lastTaskbarDone && total == a.lastTaskbarTotal {
		return
	}
	a.lastTaskbarState = st
	a.lastTaskbarDone = done
	a.lastTaskbarTotal = total
	platform.SetTaskbarProgress(st, done, total)
}

func (a *App) toggleQuickThrottleLocked() {
	cfg := a.store.Settings()
	if !cfg.QuickThrottleActive {
		a.preThrottleLimitMB = cfg.SpeedLimitMBPerSec
		qmb := cfg.QuickThrottleMB
		if qmb <= 0 {
			qmb = 2.0
		}
		_ = a.store.UpdateSettings(func(s *store.Settings) {
			s.QuickThrottleActive = true
			s.QuickThrottleMB = qmb
			s.SpeedLimitMBPerSec = qmb
		})
		if a.engine != nil {
			_ = a.engine.SetSpeedLimit(uint64(qmb * 1024 * 1024))
		}
		a.speedLimitInput = fmt.Sprintf("%.1f", qmb)
		a.store.AddLog("INFO", "throttle", fmt.Sprintf("开启快捷限速：%.1f MB/s", qmb))
		a.setToastLocked(fmt.Sprintf("已开启快捷限速：%.1f MB/s", qmb))
		return
	}

	restored := a.preThrottleLimitMB
	if restored < 0 {
		restored = 0
	}
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.QuickThrottleActive = false
		s.SpeedLimitMBPerSec = restored
	})
	if a.engine != nil {
		_ = a.engine.SetSpeedLimit(uint64(restored * 1024 * 1024))
	}
	if restored > 0 {
		a.speedLimitInput = fmt.Sprintf("%.1f", restored)
		a.setToastLocked(fmt.Sprintf("已关闭快捷限速，恢复 %.1f MB/s", restored))
	} else {
		a.speedLimitInput = ""
		a.setToastLocked("已恢复全速下载")
	}
	a.store.AddLog("INFO", "throttle", "已关闭快捷限速")
}

// exportDiagnosticsBundleSync 在无 UI 锁上下文中执行诊断 ZIP 打包并打开目录。
func exportDiagnosticsBundleSync(st *store.Store, eng turbodl.Engine, outDir, fallbackDir string) (string, error) {
	dir := strings.TrimSpace(outDir)
	if dir == "" {
		dir = fallbackDir
	}
	zipPath, err := diagnostics.ExportBundle(st, eng, dir)
	if err != nil && dir != fallbackDir && strings.TrimSpace(fallbackDir) != "" {
		zipPath, err = diagnostics.ExportBundle(st, eng, fallbackDir)
	}
	if err != nil {
		return "", err
	}
	if revealInExplorerFn != nil {
		_ = revealInExplorerFn(zipPath)
	}
	return zipPath, nil
}

// startExportDiagnosticsBundleLocked 锁内仅采集轻量参数快照，实际 ZIP 打包与打开资源管理器放到后台 goroutine 执行。
func (a *App) startExportDiagnosticsBundleLocked() {
	if a.diagExportBusy {
		a.setToastLocked("诊断包正在后台生成，请稍候…")
		return
	}
	cfg := a.store.Settings()
	outDir := strings.TrimSpace(cfg.DownloadDir)
	fallbackDir := a.store.DataDir()
	st := a.store
	eng := a.engine
	a.diagExportBusy = true
	a.setToastLocked("正在后台生成脱敏诊断包…")

	go func() {
		zipPath, err := exportDiagnosticsBundleSync(st, eng, outDir, fallbackDir)
		a.mu.Lock()
		a.diagExportBusy = false
		if err != nil {
			a.store.AddLog("ERROR", "diagnostics", "导出诊断包失败："+err.Error())
			a.setToastLocked("导出诊断包失败：" + err.Error())
		} else {
			a.store.AddLog("INFO", "diagnostics", "已导出脱敏诊断包："+zipPath)
			a.setToastLocked("已导出脱敏诊断包：" + filepath.Base(zipPath))
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

var revealInExplorerFn = platform.RevealInExplorer

func (a *App) ensureSelectedMapLocked() {
	if a.dlSelectedIDs == nil {
		a.dlSelectedIDs = map[string]bool{}
	}
}

func (a *App) selectedTaskCountLocked() int {
	n := 0
	for _, t := range a.tasks {
		if a.dlSelectedIDs[t.ID] {
			n++
		}
	}
	return n
}

func (a *App) batchPauseSelectedLocked() {
	count := 0
	for i := range a.tasks {
		if !a.dlSelectedIDs[a.tasks[i].ID] {
			continue
		}
		if a.tasks[i].State == turbodl.StateQueued || a.tasks[i].State == turbodl.StateTransferring || a.tasks[i].State == turbodl.StateProbing {
			if a.tasks[i].EngineTaskID > 0 {
				_ = a.engine.Control(a.tasks[i].EngineTaskID, turbodl.CmdPause)
			} else {
				a.tasks[i].State = turbodl.StatePaused
			}
			count++
		}
	}
	a.setToastLocked(fmt.Sprintf("已暂停 %d 个选中任务", count))
}

func (a *App) batchResumeSelectedLocked() {
	count := 0
	for i := range a.tasks {
		if !a.dlSelectedIDs[a.tasks[i].ID] {
			continue
		}
		if a.tasks[i].State == turbodl.StatePaused || a.tasks[i].State == turbodl.StateFailed {
			a.resumeTaskLocked(i)
			count++
		}
	}
	a.setToastLocked(fmt.Sprintf("已继续 %d 个选中任务", count))
}

func (a *App) batchRemoveSelectedLocked(deleteLocal bool) {
	if len(a.dlSelectedIDs) == 0 {
		return
	}
	next := make([]store.DownloadRecord, 0, len(a.tasks))
	removed := 0
	for _, row := range a.tasks {
		if a.dlSelectedIDs[row.ID] {
			a.cancelAndScheduleCleanupLocked(row, deleteLocal && row.State == turbodl.StateCompleted)
			delete(a.dlSelectedIDs, row.ID)
			removed++
			continue
		}
		next = append(next, row)
	}
	a.replaceTasksLocked(next)
	a.saveTasksAsyncLocked()
	a.setToastLocked(fmt.Sprintf("已批量移除 %d 个任务", removed))
}

func (a *App) renderBatchActionBar(c *ui.Context, p Palette, visibleIDs []string) {
	if !a.dlMultiSelect {
		return
	}
	a.ensureSelectedMapLocked()
	selCount := a.selectedTaskCountLocked()

	ui.Row(c).FillWidth().Padding(10, 14).Gap(8).Radius(14).Background(p.SecondaryContainer).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Textf(c, "多选模式 · 已选 %d / %d 项", selCount, len(visibleIDs)).FontSize(12).Bold().TextColor(p.OnSecondaryContainer).Grow(1)
		if OutlinedBtn(c.Key("dl-sel-all"), p, "全选").Disabled(len(visibleIDs) == 0).Clicked() {
			for _, id := range visibleIDs {
				a.dlSelectedIDs[id] = true
			}
		}
		if OutlinedBtn(c.Key("dl-sel-none"), p, "取消全选").Disabled(selCount == 0).Clicked() {
			a.dlSelectedIDs = map[string]bool{}
		}
		if TonalButton(c.Key("dl-batch-pause"), p, "批量暂停").Disabled(selCount == 0).Clicked() {
			a.batchPauseSelectedLocked()
		}
		if TonalButton(c.Key("dl-batch-resume"), p, "批量继续").Disabled(selCount == 0).Clicked() {
			a.batchResumeSelectedLocked()
		}
		if DangerBtn(c.Key("dl-batch-del"), p, "批量删除").Disabled(selCount == 0).Clicked() {
			a.batchDeleteLocal = false
			a.showBatchDeleteModal = true
		}
	})
}

// renderTaskCardSpeedStrip 在任务卡片底部渲染简洁速度波动柱状条与活跃连接数可视指示。
func (a *App) renderTaskCardSpeedStrip(c *ui.Context, p Palette, row store.DownloadRecord) {
	samples := a.speedHistory[row.ID]
	if row.State != turbodl.StateTransferring && len(samples) < 2 {
		return
	}
	var peak uint64
	for _, v := range samples {
		if v > peak {
			peak = v
		}
	}
	activeConns := int(row.ActiveConns)
	if activeConns == 0 && row.State == turbodl.StateTransferring {
		activeConns = row.Connections
	}
	targetConns := row.Connections
	if targetConns < activeConns {
		targetConns = activeConns
	}
	if targetConns <= 0 {
		targetConns = 1
	}

	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c.Key("tspark-"+row.ID)).Grow(1).Height(26).Radius(8).Background(p.Surface).Border(1, p.OutlineVariant).Draw(func(pt *ui.Painter, r ui.Rect) {
			if len(samples) == 0 {
				return
			}
			maxV := peak
			if maxV == 0 {
				maxV = 1
			}
			n := len(samples)
			slotW := (r.W - 8) / float32(n)
			if slotW < 2 {
				slotW = 2
			}
			barW := slotW - 1
			if barW < 1 {
				barW = 1
			}
			for i, v := range samples {
				h := float32(v) / float32(maxV) * (r.H - 6)
				if h < 2 {
					h = 2
				}
				x := r.X + 4 + float32(i)*slotW
				y := r.Y + r.H - 3 - h
				pt.Fill(ui.Rect{X: x, Y: y, W: barW, H: h}, p.Primary, 1)
			}
		})

		// 活跃连接槽位指示条（最多展示 16 格以保持简洁）
		dots := targetConns
		if dots > 16 {
			dots = 16
		}
		lit := activeConns
		if targetConns > 16 && targetConns > 0 {
			lit = activeConns * 16 / targetConns
		}
		if lit > dots {
			lit = dots
		}
		ui.Column(c).Gap(2).AlignItems(ui.End).Children(func() {
			ui.Box(c.Key("tconns-" + row.ID)).Width(float32(dots*5 + 2)).Height(10).Draw(func(pt *ui.Painter, r ui.Rect) {
				for i := 0; i < dots; i++ {
					col := p.OutlineVariant
					if i < lit {
						col = p.Tertiary
					}
					pt.Fill(ui.Rect{X: r.X + float32(i)*5, Y: r.Y + 1, W: 3.5, H: 8}, col, 1)
				}
			})
			if peak > 0 {
				ui.Textf(c, "峰值 %s · %d/%d 连接", FormatSpeed(peak), activeConns, targetConns).FontSize(10).TextColor(p.OnSurfaceVariant)
			} else {
				ui.Textf(c, "%d/%d 连接", activeConns, targetConns).FontSize(10).TextColor(p.OnSurfaceVariant)
			}
		})
	})
}

func (a *App) renderWave5Modals(c *ui.Context, p Palette, cfg store.Settings) bool {
	higherModalOpen := a.webLoginKind != "" ||
		a.previewItem != nil ||
		a.showUpdateDialog ||
		(cfg.ConcurrencyNoticeSeenVer < policy.ConcurrencyNoticeVersion && !a.showProviderConcurrency) ||
		a.showProviderConcurrency ||
		a.accountDialogKey != "" ||
		a.showNewDownload
	if higherModalOpen {
		return false
	}

	if a.showCommandPalette && a.cmdPaletteState == nil {
		a.renderWave5CommandPalette(c, p, cfg)
		return true
	}

	if a.hashVerifyTaskID != "" {
		a.renderHashVerifyModal(c, p)
		return true
	}

	if a.dlRenameTaskID != "" || a.dlRenameResolveItem != nil {
		a.renderRenameModal(c, p)
		return true
	}

	if a.showPartialRepair {
		a.renderPartialRepairModal(c, p)
		return true
	}

	if a.showBatchDeleteModal {
		a.renderBatchDeleteModal(c, p)
		return true
	}

	if a.showWave5Automation {
		a.renderWave5AutomationModal(c, p, cfg)
		return true
	}

	return false
}

func (a *App) renderWave5CommandPalette(c *ui.Context, p Palette, cfg store.Settings) {
	a.renderModalShell(c, p, "cmdk", 580, "命令面板 (Ctrl+K)", func() { a.showCommandPalette = false }, func() {
		ui.TextInput(c.Key("cmdk-q"), &a.cmdQuery).Placeholder("输入关键词快速跳转页面、切换主题、导出诊断包或控制下载…").AutoFocus().FillWidth()
		q := strings.ToLower(strings.TrimSpace(a.cmdQuery))
		type cmdItem struct {
			id, title, sub, shortcut, kw string
			run                          func()
		}
		catState := "已关闭"
		if cfg.AutoCategorizeDownloads {
			catState = "已开启"
		}
		zipState := "已关闭"
		if cfg.AutoExtractZip {
			zipState = "已开启"
		}
		throttleState := fmt.Sprintf("全速（快捷限速档 %.1f MB/s）", cfg.QuickThrottleMB)
		if cfg.QuickThrottleActive {
			throttleState = fmt.Sprintf("限速中（%.1f MB/s）", cfg.QuickThrottleMB)
		}
		schedState := "已关闭"
		if cfg.ScheduleEnabled {
			schedState = fmt.Sprintf("每日 %02d:00 开始 / %02d:00 暂停", cfg.ScheduleStartHour, cfg.ScheduleEndHour)
		}
		clipDirectState := "已关闭"
		if cfg.AutoCaptureDirectLinks {
			clipDirectState = "已开启"
		}

		cmds := []cmdItem{
			{"nav-0", "跳转到：智能解析", "解析网盘、视频、GitHub 与直链", "Ctrl+1", "resolve parse jiexi", func() { a.currentTab = TabResolve }},
			{"nav-1", "跳转到：个人网盘", "浏览、搜索与管理 11 大网盘", "Ctrl+2", "drive cloud wangpan", func() { a.currentTab = TabDrive }},
			{"nav-2", "跳转到：下载队列", "管理 TurboDL 多协议并发任务", "Ctrl+3", "download xiazai queue", func() { a.currentTab = TabDownload }},
			{"nav-3", "跳转到：设置与运维", "引擎、代理、主题、插件与日志", "Ctrl+4", "settings shezhi", func() { a.currentTab = TabSettings }},
			{"new-dl", "新建下载任务", "手动输入直链 / HLS / 磁力链接", "Ctrl+N", "new download", func() { a.showNewDownload = true }},
			{"diag-zip", "诊断预览与导出", "先预览脱敏系统信息、配置、任务摘要与日志，确认后导出 ZIP", "", "diagnostics zip bundle export debug preview", func() { a.openDiagnosticsPreviewLocked() }},
			{"toggle-cat", "切换分类归档", "当前：" + catState + "（按视频/音乐/压缩包/文档/安装包/图片归类）", "", "category categorize folder archive", func() {
				_ = a.store.UpdateSettings(func(s *store.Settings) { s.AutoCategorizeDownloads = !s.AutoCategorizeDownloads })
				if a.store.Settings().AutoCategorizeDownloads {
					a.setToastLocked("已开启下载分类自动归档")
				} else {
					a.setToastLocked("已关闭下载分类自动归档")
				}
			}},
			{"toggle-throttle", "切换快捷限速", "当前：" + throttleState, "", "throttle speed limit bandwidth", func() { a.toggleQuickThrottleLocked() }},
			{"sched-queue", "定时下载队列与自动化", "当前：" + schedState + "（含自动解压/冲突覆盖/完后电源动作）", "", "schedule timer queue automation zip sleep", func() { a.showWave5Automation = true }},
			{"toggle-zip", "切换自动解压 ZIP", "当前：" + zipState + "（下载完成后安全解压至同名子目录）", "", "zip extract unzip", func() {
				_ = a.store.UpdateSettings(func(s *store.Settings) { s.AutoExtractZip = !s.AutoExtractZip })
				if a.store.Settings().AutoExtractZip {
					a.setToastLocked("已开启下载完成自动解压 ZIP")
				} else {
					a.setToastLocked("已关闭自动解压 ZIP")
				}
			}},
			{"toggle-direct-clip", "切换剪贴板捕获 HTTP 直链", "当前：" + clipDirectState, "", "clipboard direct link monitor", func() {
				_ = a.store.UpdateSettings(func(s *store.Settings) { s.AutoCaptureDirectLinks = !s.AutoCaptureDirectLinks })
				if a.store.Settings().AutoCaptureDirectLinks {
					a.setToastLocked("已开启剪贴板自动捕获普通 HTTP 直链")
				} else {
					a.setToastLocked("已关闭剪贴板捕获普通 HTTP 直链")
				}
			}},
			{"toggle-multisel", "切换队列多选模式", "批量勾选暂停、继续或清理下载任务", "", "multiselect batch select", func() {
				a.currentTab = TabDownload
				a.dlMultiSelect = !a.dlMultiSelect
			}},
			{"prov-c", "打开分网盘并发快捷调节", "按网盘独立调高/调低或关闭兜底", "", "concurrency threads", func() { a.showProviderConcurrency = true }},
			{"pause-a", "暂停全部下载任务", "暂停所有活跃任务", "", "pause all", func() { a.pauseAllLocked() }},
			{"resume-a", "继续全部下载任务", "恢复已暂停或失败任务", "", "resume all", func() { a.resumeAllLocked() }},
			{"open-dir", "打开默认下载目录", cfg.DownloadDir, "", "folder explorer", func() { _ = platform.OpenFolder(cfg.DownloadDir) }},
			{"logs", "打开运行日志查看器", "查看、过滤并复制诊断日志", "", "log debug", func() { a.showLogViewer = true }},
			{"webdav", "打开 WebDAV 加密备份", "上传或恢复跨端配置与账号", "", "webdav backup", func() { a.showWebDAV = true }},
			{"th-lt", "切换外观主题：浅色", "Astryx 浅色主题", "", "theme light", func() { _ = a.store.UpdateSettings(func(s *store.Settings) { s.ThemeMode = store.ThemeLight }) }},
			{"th-dk", "切换外观主题：深色", "Astryx 深色主题", "", "theme dark", func() { _ = a.store.UpdateSettings(func(s *store.Settings) { s.ThemeMode = store.ThemeDark }) }},
		}
		for _, item := range cmds {
			it := item
			if q != "" && !strings.Contains(strings.ToLower(it.title+" "+it.sub+" "+it.kw), q) {
				continue
			}
			btn := ui.ButtonBase(c.Key("cmd-"+it.id)).FillWidth().Padding(8, 12).Radius(10).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, it.title).FontSize(13).Bold().TextColor(p.OnSurface)
						if it.sub != "" {
							ui.Text(c, it.sub).FontSize(11).TextColor(p.OnSurfaceVariant)
						}
					})
					if it.shortcut != "" {
						DesktopPill(c, p, it.shortcut)
					}
				})
			})
			if btn.Clicked() {
				a.showCommandPalette = false
				it.run()
			}
		}
	})
}

func (a *App) renderHashVerifyModal(c *ui.Context, p Palette) {
	a.renderModalShell(c, p, "hash-verify", 600, "文件完整性哈希校验", func() { a.hashVerifyTaskID = "" }, func() {
		ui.Text(c, "文件："+a.hashVerifyName).FontSize(14).Bold().TextColor(p.OnSurface)
		ui.Text(c, "路径："+a.hashVerifyPath).FontSize(11).TextColor(p.OnSurfaceVariant)

		if a.hashVerifyBusy {
			ui.Row(c).FillWidth().Padding(10, 12).Radius(10).Background(p.SecondaryContainer).Children(func() {
				ui.Text(c, "正在单遍流式计算 MD5 / SHA-1 / SHA-256，请稍候…").FontSize(12).TextColor(p.OnSecondaryContainer)
			})
		} else if a.hashVerifyErr != "" {
			ui.Text(c, a.hashVerifyErr).FontSize(12).TextColor(p.Error)
		} else {
			hashRows := []struct {
				label string
				val   string
			}{
				{"MD5", a.hashVerifyMD5},
				{"SHA-1", a.hashVerifySHA1},
				{"SHA-256", a.hashVerifySHA256},
			}
			for _, hr := range hashRows {
				r := hr
				ui.Row(c).FillWidth().Padding(8, 10).Gap(8).Radius(10).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).AlignItems(ui.Center).Children(func() {
					ui.Text(c, r.label).FontSize(12).Bold().Width(62).TextColor(p.Primary)
					ui.Text(c, r.val).FontSize(11).TextColor(p.OnSurface).Grow(1)
					if OutlinedBtn(c.Key("hv-cp-"+r.label), p, "复制").Clicked() {
						mygo.Clipboard.WriteText(r.val)
						a.setToastLocked("已复制 " + r.label + " 校验值")
					}
				})
			}
		}

		HDivider(c, p)
		ui.Text(c, "期望哈希比对").FontSize(13).Bold().TextColor(p.OnSurface)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c.Key("hv-exp"), &a.hashVerifyExpected).Placeholder("粘贴官方提供的 MD5 / SHA-1 / SHA-256 校验值…").Grow(1)
			if OutlinedBtn(c.Key("hv-paste"), p, "粘贴").Clicked() {
				a.hashVerifyExpected = strings.TrimSpace(mygo.Clipboard.ReadText())
			}
		})

		exp := strings.TrimSpace(a.hashVerifyExpected)
		if exp != "" && !a.hashVerifyBusy && a.hashVerifyErr == "" {
			if matched := matchHashAlgorithm(exp, a.hashVerifyMD5, a.hashVerifySHA1, a.hashVerifySHA256); matched != "" {
				DesktopPillColors(c, "✓ 一致（匹配 "+matched+"）", p.TertiaryContainer, p.OnTertiaryContainer)
			} else {
				DesktopPillColors(c, "✗ 不匹配（校验值与本地文件不一致）", p.ErrorContainer, p.OnErrorContainer)
			}
		}
	})
}

func (a *App) renderBatchDeleteModal(c *ui.Context, p Palette) {
	selCount := a.selectedTaskCountLocked()
	a.renderModalShell(c, p, "batch-rm", 460, "批量移除下载任务", func() { a.showBatchDeleteModal = false }, func() {
		ui.Textf(c, "确定移除已选中的 %d 个任务吗？未完成的临时缓存将被清理。", selCount).FontSize(13).TextColor(p.OnSurface)
		ToggleRow(c, p, "brm-local", "同时删除已选已完成任务的本地文件", "仅删除已完成任务的本地磁盘文件，安全跳过进行中文件", &a.batchDeleteLocal)
		ui.Row(c).FillWidth().Justify(ui.End).Gap(10).Children(func() {
			if OutlinedBtn(c.Key("brm-cancel"), p, "取消").Clicked() {
				a.showBatchDeleteModal = false
			}
			if DangerBtn(c.Key("brm-ok"), p, "确认批量移除").Clicked() {
				a.batchRemoveSelectedLocked(a.batchDeleteLocal)
				a.showBatchDeleteModal = false
			}
		})
	})
}

func (a *App) renderWave5AutomationModal(c *ui.Context, p Palette, cfg store.Settings) {
	a.renderModalShell(c, p, "w5-auto", 620, "自动化策略与定时下载队列", func() { a.showWave5Automation = false }, func() {
		autoCat := cfg.AutoCategorizeDownloads
		if ToggleRow(c, p, "w5-cat", "下载分类自动归档", "按扩展名自动归入 视频 / 音乐 / 压缩包 / 文档 / 安装包 / 图片 子目录", &autoCat) {
			_ = a.store.UpdateSettings(func(s *store.Settings) { s.AutoCategorizeDownloads = autoCat })
		}
		autoZip := cfg.AutoExtractZip
		if ToggleRow(c, p, "w5-zip", "下载完成后自动解压 ZIP", "对完成的 .zip 任务安全解压（防 ZipSlip）到同名子目录", &autoZip) {
			_ = a.store.UpdateSettings(func(s *store.Settings) { s.AutoExtractZip = autoZip })
		}
		autoDirect := cfg.AutoCaptureDirectLinks
		if ToggleRow(c, p, "w5-clip", "剪贴板同时捕获普通 HTTP 直链", "开启后复制任意 http(s) 直链也会弹出快速下载横幅", &autoDirect) {
			_ = a.store.UpdateSettings(func(s *store.Settings) { s.AutoCaptureDirectLinks = autoDirect })
		}

		HDivider(c, p)
		ui.Text(c, "重名文件冲突策略").FontSize(13).Bold().TextColor(p.OnSurface)
		ui.Row(c).Gap(8).Wrap().Children(func() {
			if FilterChip(c.Key("w5-cp-auto"), p, "自动重命名", cfg.ConflictPolicy == store.ConflictAutoRename).Clicked() {
				_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConflictPolicy = store.ConflictAutoRename })
			}
			if FilterChip(c.Key("w5-cp-keep"), p, "跳过并保留原文件", cfg.ConflictPolicy == store.ConflictKeepExisting).Clicked() {
				_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConflictPolicy = store.ConflictKeepExisting })
			}
			if FilterChip(c.Key("w5-cp-over"), p, "直接覆盖", cfg.ConflictPolicy == store.ConflictOverwrite).Clicked() {
				_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConflictPolicy = store.ConflictOverwrite })
			}
		})

		HDivider(c, p)
		ui.Text(c, "全部任务完成后电源与系统动作").FontSize(13).Bold().TextColor(p.OnSurface)
		ui.Row(c).Gap(8).Wrap().Children(func() {
			actions := []struct {
				act   store.PostDownloadAction
				label string
			}{
				{store.PostActionNone, "无操作"},
				{store.PostActionOpenFolder, "打开目录"},
				{store.PostActionSleep, "睡眠"},
				{store.PostActionHibernate, "休眠"},
				{store.PostActionShutdownPC, "60秒关机"},
				{store.PostActionQuit, "退出云取"},
			}
			for _, it := range actions {
				item := it
				if FilterChip(c.Key("w5-pa-"+string(item.act)), p, item.label, cfg.PostDownloadAction == item.act).Clicked() {
					_ = a.store.UpdateSettings(func(s *store.Settings) { s.PostDownloadAction = item.act })
				}
			}
		})

		HDivider(c, p)
		ui.Text(c, "快捷低占用限速档位").FontSize(13).Bold().TextColor(p.OnSurface)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			for _, mb := range []float64{1.0, 2.0, 5.0, 10.0} {
				v := mb
				if FilterChip(c.Key(fmt.Sprintf("w5-qt-%.0f", v)), p, fmt.Sprintf("%.0f MB/s", v), cfg.QuickThrottleMB == v).Clicked() {
					_ = a.store.UpdateSettings(func(s *store.Settings) {
						s.QuickThrottleMB = v
						if s.QuickThrottleActive {
							s.SpeedLimitMBPerSec = v
						}
					})
					if a.store.Settings().QuickThrottleActive && a.engine != nil {
						_ = a.engine.SetSpeedLimit(uint64(v * 1024 * 1024))
					}
				}
			}
			lbl := "立即开启快捷限速"
			if cfg.QuickThrottleActive {
				lbl = "恢复全速"
			}
			if TonalButton(c.Key("w5-qt-toggle"), p, lbl).Clicked() {
				a.toggleQuickThrottleLocked()
			}
		})

		HDivider(c, p)
		schedOn := cfg.ScheduleEnabled
		if ToggleRow(c, p, "w5-sched", "启用每日定时下载队列", "在指定时段自动开始全部下载，到截止整点自动暂停", &schedOn) {
			_ = a.store.UpdateSettings(func(s *store.Settings) { s.ScheduleEnabled = schedOn })
		}
		StepperRow(c, p, "w5-sh", "自动开始时间", "每日到达该整点自动恢复排队/暂停任务", cfg.ScheduleStartHour, 0, 23, 1, "时", func(nv int) {
			_ = a.store.UpdateSettings(func(s *store.Settings) { s.ScheduleStartHour = nv })
		})
		StepperRow(c, p, "w5-eh", "自动暂停时间", "每日到达该整点自动暂停全部活跃下载", cfg.ScheduleEndHour, 0, 23, 1, "时", func(nv int) {
			_ = a.store.UpdateSettings(func(s *store.Settings) { s.ScheduleEndHour = nv })
		})

		HDivider(c, p)
		ui.Row(c).FillWidth().Justify(ui.End).Gap(10).Children(func() {
			if OutlinedBtn(c.Key("w5-diag"), p, "一键导出脱敏诊断 ZIP 包").Disabled(a.diagExportBusy).Clicked() {
				a.startExportDiagnosticsBundleLocked()
			}
			if PrimaryBtn(c.Key("w5-done"), p, "完成").Clicked() {
				a.showWave5Automation = false
			}
		})
	})
}

var _ = errors.New
