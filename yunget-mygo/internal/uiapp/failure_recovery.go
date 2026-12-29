package uiapp

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/jiayuxuan123/yunget-mygo/internal/diagnostics"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

type FailureOrigin string

const (
	FailureOriginRemote FailureOrigin = "源端"
	FailureOriginLocal  FailureOrigin = "本地"
)

type FailureCategory string

const (
	FailExpiredLink   FailureCategory = "expired_link"
	FailAuthExpired   FailureCategory = "auth_expired"
	FailRateLimited   FailureCategory = "rate_limited"
	FailStorageSpace  FailureCategory = "storage_space"
	FailStoragePerm   FailureCategory = "storage_perm"
	FailWriteConflict FailureCategory = "write_conflict"
	FailSourceGone    FailureCategory = "source_gone"
	FailIntegrity     FailureCategory = "integrity"
	FailNetwork       FailureCategory = "network"
	FailUnknown       FailureCategory = "unknown"
)

type TaskFailureInfo struct {
	Category      FailureCategory
	Label         string
	Origin        FailureOrigin
	Stage         string
	StageLabel    string
	ActionHint    string
	NextAction    string // replace_link | relogin | switch_dir | cancel_wait | retry
	RetryAfterSec int
}

type errorDedupeEntry struct {
	LastAt time.Time
	Count  int
}

var (
	reRetryAfterTag = regexp.MustCompile(`(?i)retry[_-]?after\s*[=:]\s*(\d+)\s*s?`)
	reSanitizeURL   = regexp.MustCompile(`https?://[^\s"'<>]+`)
	reSanitizeKV    = regexp.MustCompile(`(?i)(token|cookie|password|passwd|pwd|secret|authorization|auth_key|sign)=([^&\s;"']+)`)
)

// ParseRetryAfter 解析服务器 Retry-After（秒数、HTTP-Date 或 TurboDL 报错中的 retry_after=Ns）。
func ParseRetryAfter(raw string, now time.Time) time.Duration {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	if secs, err := strconv.ParseInt(s, 10, 64); err == nil && secs > 0 {
		if secs > 86400 {
			secs = 86400
		}
		return time.Duration(secs) * time.Second
	}
	if m := reRetryAfterTag.FindStringSubmatch(s); len(m) == 2 {
		if secs, err := strconv.ParseInt(m[1], 10, 64); err == nil && secs > 0 {
			if secs > 86400 {
				secs = 86400
			}
			return time.Duration(secs) * time.Second
		}
	}
	if t, err := http.ParseTime(s); err == nil && t.After(now) {
		d := t.Sub(now)
		if d > 24*time.Hour {
			d = 24 * time.Hour
		}
		return d
	}
	return 0
}

func FailureStageLabel(stage string) string {
	switch strings.ToLower(strings.TrimSpace(stage)) {
	case "resolve":
		return "解析取链"
	case "probe", "probing", "queued":
		return "探测文件"
	case "transfer", "transferring":
		return "传输下载"
	case "verify", "verifying":
		return "校验文件"
	case "save", "saving", "save_failed":
		return "写入保存"
	default:
		return "下载阶段"
	}
}

// ClassifyTaskFailure 统一归类任务失败原因，区分源端与本地错误，并给出明确下一步动作。
func ClassifyTaskFailure(rec store.DownloadRecord, now time.Time) TaskFailureInfo {
	msg := strings.ToLower(strings.TrimSpace(rec.ErrorMessage))
	stage := strings.TrimSpace(rec.FailureStage)
	if stage == "" {
		stage = "transfer"
	}
	httpCode := rec.FailureHTTP
	waitSec := 0
	if rec.RetryAfterUnix > 0 {
		if diff := rec.RetryAfterUnix - now.Unix(); diff > 0 {
			waitSec = int(diff)
		}
	}
	if waitSec == 0 {
		if d := ParseRetryAfter(rec.ErrorMessage, now); d > 0 {
			waitSec = int(d.Seconds())
		}
	}

	makeInfo := func(cat FailureCategory, label string, origin FailureOrigin, hint, action string) TaskFailureInfo {
		return TaskFailureInfo{
			Category:      cat,
			Label:         label,
			Origin:        origin,
			Stage:         stage,
			StageLabel:    FailureStageLabel(stage),
			ActionHint:    hint,
			NextAction:    action,
			RetryAfterSec: waitSec,
		}
	}

	// 1. 重复写入 / 目标文件被其他活跃任务占用
	if strings.Contains(msg, "重复写入") || strings.Contains(msg, "另一任务写入") ||
		strings.Contains(msg, "rc=3") || strings.Contains(msg, "already owned") {
		return makeInfo(FailWriteConflict, "写入冲突", FailureOriginLocal,
			"目标文件正被另一活跃任务写入，请切换保存位置或等待原任务结束", "switch_dir")
	}
	// 2. 存储空间不足
	if strings.Contains(msg, "enospc") || strings.Contains(msg, "no space") ||
		strings.Contains(msg, "空间不足") || strings.Contains(msg, "disk full") {
		return makeInfo(FailStorageSpace, "磁盘空间不足", FailureOriginLocal,
			"目标磁盘剩余空间不足，请清理空间或切换保存位置", "switch_dir")
	}
	// 3. 存储权限 / 目录不可写 / 磁盘操作失败 / 文件被占用
	if strings.Contains(msg, "permission denied") || strings.Contains(msg, "access is denied") ||
		strings.Contains(msg, "disk operation failed") || strings.Contains(msg, "prior checkpoint retained") ||
		strings.Contains(msg, "file lock") || strings.Contains(msg, "failed to create") ||
		strings.Contains(msg, "failed to open") || strings.Contains(msg, "不可访问") ||
		strings.Contains(msg, "路径受限") || strings.Contains(msg, "被占用") ||
		strings.Contains(msg, "rc=4") || strings.Contains(msg, "cannot open") ||
		strings.Contains(msg, "read-only") || stage == "save" || stage == "save_failed" {
		return makeInfo(FailStoragePerm, "存储权限或磁盘写入失败", FailureOriginLocal,
			"保存目录不可写、路径不存在或文件被安全软件/其他程序占用，请检查目录权限或切换保存位置后重试", "switch_dir")
	}
	// 4. 限流 / 429 / 503 等待
	if httpCode == 429 || httpCode == 503 || waitSec > 0 ||
		strings.Contains(msg, "rate limit") || strings.Contains(msg, "429") || strings.Contains(msg, "限流") {
		action := "retry"
		hint := "服务端触发限流，稍后自动重试"
		if waitSec > 0 {
			action = "cancel_wait"
			hint = fmt.Sprintf("服务端限流冷却中，%d 秒后自动重试（可取消等待立即重试）", waitSec)
		}
		return makeInfo(FailRateLimited, "限流等待", FailureOriginRemote, hint, action)
	}
	// 5. 登录失效 / 撤权（账号相关）
	if strings.Contains(msg, "撤权") || strings.Contains(msg, "已注销") || strings.Contains(msg, "账号已移除") ||
		strings.Contains(msg, "重新登录") || strings.Contains(msg, "登录失效") ||
		(httpCode == 401 && rec.Platform != "" && rec.Platform != "direct") {
		return makeInfo(FailAuthExpired, "登录已失效", FailureOriginRemote,
			"原网盘账号凭证已失效或被撤权，请按原账号重新登录（登录成功后将自动恢复）", "relogin")
	}
	// 6. 直链过期 / 403 / 410
	if httpCode == 403 || httpCode == 410 ||
		strings.Contains(msg, "过期") || strings.Contains(msg, "expired") ||
		strings.Contains(msg, "403") || strings.Contains(msg, "410") ||
		strings.Contains(msg, "authorization failed") || strings.Contains(msg, "authentication") {
		if rec.Platform != "" && rec.Platform != "direct" && strings.Contains(msg, "authentication") && len(rec.SourceMeta) == 0 {
			return makeInfo(FailAuthExpired, "登录已失效", FailureOriginRemote,
				"网盘鉴权失败，请按原账号重新登录", "relogin")
		}
		return makeInfo(FailExpiredLink, "直链已过期", FailureOriginRemote,
			"下载直链已失效，可原位刷新或粘贴新直链保留已下断点继续下载", "replace_link")
	}
	// 7. 源端不存在 / 404
	if httpCode == 404 || strings.Contains(msg, "404") || strings.Contains(msg, "not found") {
		return makeInfo(FailSourceGone, "源端资源不存在", FailureOriginRemote,
			"远端文件已删除或地址变更，请原位换链后继续", "replace_link")
	}
	// 8. 完整性校验失败
	if strings.Contains(msg, "sha-256") || strings.Contains(msg, "integrity") ||
		strings.Contains(msg, "校验失败") || strings.Contains(msg, "checksum") || stage == "verify" {
		return makeInfo(FailIntegrity, "文件校验失败", FailureOriginLocal,
			"文件内容与预期校验值不一致，已保留现场，可尝试修复或重新下载", "retry")
	}
	// 9. 网络错误 / 超时 / DNS
	if strings.Contains(msg, "network") || strings.Contains(msg, "timeout") ||
		strings.Contains(msg, "timed out") || strings.Contains(msg, "dns") ||
		strings.Contains(msg, "connection") || strings.Contains(msg, "reset") ||
		strings.Contains(msg, "eof") || strings.Contains(msg, "tls") {
		return makeInfo(FailNetwork, "网络中断", FailureOriginRemote,
			"网络连接中断或超时，已保留已同步断点进度，可直接重试", "retry")
	}
	return makeInfo(FailUnknown, "下载失败", FailureOriginRemote,
		"请查看失败阶段与脱敏原因后重试或原位换链", "retry")
}

// SanitizedFailureReason 生成可安全复制的脱敏失败原因（不含分享地址、文件名、Cookie/Token 与账号信息）。
func SanitizedFailureReason(rec store.DownloadRecord, now time.Time) string {
	info := ClassifyTaskFailure(rec, now)
	plat := strings.TrimSpace(rec.Platform)
	if plat == "" {
		plat = "direct"
	}
	cleanErr := strings.TrimSpace(rec.ErrorMessage)
	if fn := strings.TrimSpace(rec.FileName); len(fn) >= 3 {
		cleanErr = strings.ReplaceAll(cleanErr, fn, "[FILE]")
	}
	if sp := strings.TrimSpace(rec.SavePath); len(sp) >= 4 {
		cleanErr = strings.ReplaceAll(cleanErr, sp, "[PATH]")
	}
	if dir := filepath.Dir(strings.TrimSpace(rec.SavePath)); len(dir) >= 4 && dir != "." {
		cleanErr = strings.ReplaceAll(cleanErr, dir, "[DIR]")
	}
	cleanErr = reSanitizeKV.ReplaceAllString(cleanErr, "$1=[REDACTED]")
	cleanErr = reSanitizeURL.ReplaceAllString(cleanErr, "[URL]")
	if len([]rune(cleanErr)) > 160 {
		cleanErr = string([]rune(cleanErr)[:160]) + "…"
	}
	httpPart := ""
	if rec.FailureHTTP >= 400 {
		httpPart = fmt.Sprintf(" | HTTP=%d", rec.FailureHTTP)
	}
	durablePart := ""
	if rec.DurableBytes > 0 {
		durablePart = fmt.Sprintf(" | 已落盘=%s", FormatBytes(int64(rec.DurableBytes)))
	}
	return fmt.Sprintf("分类=%s（%s）| 阶段=%s | 来源=%s%s%s | 摘要=%s",
		info.Label, info.Origin, info.StageLabel, plat, httpPart, durablePart, cleanErr)
}

func FormatDiskFreeHint(dir string, requiredBytes int64) (string, bool) {
	free, ok := diagnostics.FreeDiskSpaceBytes(dir)
	if !ok {
		return "", false
	}
	low := (requiredBytes > 0 && int64(free) < requiredBytes) || free < 512<<20
	if requiredBytes > 0 {
		return fmt.Sprintf("目标盘可用空间：%s（当前任务约需 %s）", FormatBytes(int64(free)), FormatBytes(requiredBytes)), low
	}
	return fmt.Sprintf("目标盘可用空间：%s", FormatBytes(int64(free))), low
}

// dedupeErrorLogLocked 短时间内折叠重复报错，返回当前累计次数（>1 时日志/提示带 [×N]）。
func (a *App) dedupeErrorLogLocked(key, category, msg string, now time.Time) int {
	if a.errorDedupe == nil {
		a.errorDedupe = map[string]*errorDedupeEntry{}
	}
	if ent, ok := a.errorDedupe[key]; ok && now.Sub(ent.LastAt) <= 15*time.Second {
		ent.Count++
		ent.LastAt = now
		if ent.Count == 2 || ent.Count%5 == 0 {
			a.store.AddLog("WARN", category, fmt.Sprintf("%s [×%d]", msg, ent.Count))
		}
		return ent.Count
	}
	a.errorDedupe[key] = &errorDedupeEntry{LastAt: now, Count: 1}
	a.store.AddLog("ERROR", category, msg)
	return 1
}

// hasActivePathConflictLocked 检查是否有其他活跃任务正写入同一规范目标路径（YG-2.8.14-017）。
func (a *App) hasActivePathConflictLocked(excludeTaskID, targetPath string) (string, bool) {
	norm := normalizePathKey(targetPath)
	if norm == "" {
		return "", false
	}
	for _, t := range a.tasks {
		if t.ID == excludeTaskID {
			continue
		}
		if t.State == turbodl.StateQueued || t.State == turbodl.StateProbing ||
			t.State == turbodl.StateTransferring || t.State == turbodl.StatePausing ||
			t.State == turbodl.StateVerifying {
			if normalizePathKey(t.SavePath) == norm {
				return t.FileName, true
			}
		}
	}
	return "", false
}

// pauseTasksForRevokedAccountLocked 撤权/注销账号后立即停止关联任务请求并清理等待重试（YG-2.8.14-018）。
func (a *App) pauseTasksForRevokedAccountLocked(platformKey, accountID string) int {
	stopped := 0
	for i := range a.tasks {
		t := &a.tasks[i]
		if t.Platform != platformKey {
			continue
		}
		if accountID != "" && t.AccountID != "" && t.AccountID != accountID {
			continue
		}
		if t.State == turbodl.StateCompleted || t.State == turbodl.StateCancelled {
			continue
		}
		wasActiveOrWaiting := t.State == turbodl.StateQueued || t.State == turbodl.StateProbing ||
			t.State == turbodl.StateTransferring || t.State == turbodl.StateVerifying ||
			t.RetryAfterUnix > 0
		if !wasActiveOrWaiting {
			continue
		}
		if t.EngineTaskID > 0 {
			_ = a.engine.Control(t.EngineTaskID, turbodl.CmdPause)
		}
		t.State = turbodl.StateFailed
		t.SpeedBytesSec = 0
		t.ActiveConns = 0
		t.RetryAfterUnix = 0
		t.FailureStage = "transfer"
		t.FailureHTTP = 401
		t.ErrorMessage = "原账号已移除或撤权，已停止请求；重新登录后可自动恢复"
		stopped++
	}
	if stopped > 0 {
		a.saveTasksAsyncLocked()
		a.store.AddLog("WARN", "account", fmt.Sprintf("账号撤权/移除，已立即停止 %d 个关联 %s 任务", stopped, platformKey))
	}
	return stopped
}

// autoResumeTasksForReloggedAccountLocked 按原账号重新登录后自动恢复该账号下因登录失效挂起的任务（YG-2.8.14-006 / 014）。
func (a *App) autoResumeTasksForReloggedAccountLocked(platformKey, targetAccountID string) int {
	if strings.TrimSpace(platformKey) == "" {
		return 0
	}
	newPrimaryID := a.store.PrimaryAccountID(platformKey)
	now := time.Now()
	resumed := 0
	for i := range a.tasks {
		t := a.tasks[i]
		if t.Platform != platformKey || t.State != turbodl.StateFailed {
			continue
		}
		// 按账号隔离：若明确指定了原账号 ID，只恢复绑定该账号（或历史未绑定账号）的任务
		if targetAccountID != "" && t.AccountID != "" && t.AccountID != targetAccountID {
			continue
		}
		info := ClassifyTaskFailure(t, now)
		if info.Category != FailAuthExpired && info.Category != FailExpiredLink {
			continue
		}
		if newPrimaryID != "" {
			a.tasks[i].AccountID = newPrimaryID
		}
		a.tasks[i].RetryAfterUnix = 0
		a.resumeTaskLocked(i)
		resumed++
	}
	if resumed > 0 {
		a.setToastLocked(fmt.Sprintf("已按原账号自动恢复 %d 个关联任务", resumed))
	}
	return resumed
}

// openReloginForTaskLocked 为鉴权失效任务定位到原网盘与原账号槽位（YG-2.8.14-006）。
func (a *App) openReloginForTaskLocked(rec store.DownloadRecord) {
	if strings.TrimSpace(rec.Platform) == "" || rec.Platform == "direct" {
		a.openReplaceLinkModalLocked(rec.ID)
		return
	}
	a.reloginAccountID = rec.AccountID
	a.openAccountDialogLocked(rec.Platform)
	// 覆盖更新原账号而不是无意新增重复账号
	a.accAddAsNew = false
}

// openReplaceLinkModalLocked 打开原位换链弹窗（YG-2.8.14-003）。
func (a *App) openReplaceLinkModalLocked(taskID string) {
	idx := a.findTaskIndexByIDLocked(taskID)
	if idx < 0 {
		return
	}
	a.replaceLinkTaskID = taskID
	a.replaceLinkInput = ""
}

// applyManualReplaceLinkLocked 原位替换任务下载直链，保留任务与已落盘断点进度（YG-2.8.14-003）。
func (a *App) applyManualReplaceLinkLocked(taskID, newURL string) error {
	cleanURL := strings.TrimSpace(newURL)
	if !strings.HasPrefix(strings.ToLower(cleanURL), "http://") && !strings.HasPrefix(strings.ToLower(cleanURL), "https://") {
		return fmt.Errorf("请输入有效的 http:// 或 https:// 下载直链")
	}
	idx := a.findTaskIndexByIDLocked(taskID)
	if idx < 0 {
		return fmt.Errorf("未找到目标任务")
	}
	rec := a.tasks[idx]
	if rec.State == turbodl.StateCompleted {
		return fmt.Errorf("已完成任务不可替换链接")
	}
	if conflictName, busy := a.hasActivePathConflictLocked(rec.ID, rec.SavePath); busy {
		return fmt.Errorf("目标文件正被另一任务「%s」写入，请先切换保存位置", conflictName)
	}
	sanitized := SanitizeHeadersForOrigin(rec.URL, cleanURL, rec.Headers, nil)
	// 优先原生 ReplaceSource 热替换，保留断点
	if rec.EngineTaskID > 0 {
		if err := a.engine.ReplaceSource(rec.EngineTaskID, cleanURL, sanitized); err == nil {
			if rerr := a.engine.Control(rec.EngineTaskID, turbodl.CmdResume); rerr == nil {
				a.ensureRefreshCoord().MarkSourceReplaced(rec.ID)
				a.tasks[idx].URL = cleanURL
				a.tasks[idx].Headers = sanitized
				a.tasks[idx].State = turbodl.StateQueued
				a.tasks[idx].ErrorMessage = ""
				a.tasks[idx].FailureHTTP = 0
				a.tasks[idx].RetryAfterUnix = 0
				a.saveTasksAsyncLocked()
				a.setToastLocked("已原位换链并从断点继续：" + rec.FileName)
				return nil
			}
		}
		_ = a.engine.Forget(rec.EngineTaskID)
		a.setTaskEngineIDLocked(idx, 0)
	}
	cfg := a.store.Settings()
	conns := policy.EffectiveConnections(rec.Platform, cleanURL, cfg.GlobalThreads, 0, cfg.ProviderSafeCapEnabled, cfg.ProviderThreadOverrides, policy.MaxDownloadThreads)
	cg := policy.SourceKey(rec.Platform, cleanURL, rec.SourceLabel)
	newID, err := a.engine.Submit(context.Background(), buildDownloadTaskOptions(cfg, cleanURL, rec.SavePath, rec.ID, "", cg, sanitized, conns))
	if err != nil {
		return err
	}
	a.ensureRefreshCoord().MarkSourceReplaced(rec.ID)
	a.setTaskEngineIDLocked(idx, newID)
	a.tasks[idx].URL = cleanURL
	a.tasks[idx].Headers = sanitized
	a.tasks[idx].Connections = conns
	a.tasks[idx].State = turbodl.StateQueued
	a.tasks[idx].ErrorMessage = ""
	a.tasks[idx].FailureHTTP = 0
	a.tasks[idx].RetryAfterUnix = 0
	a.saveTasksAsyncLocked()
	a.setToastLocked("已原位换链并接续断点下载：" + rec.FileName)
	return nil
}

// switchTaskSaveDirLocked 为存储空间不足/权限失败任务切换保存目录并尽量保留已有断点（YG-2.8.14-007）。
func (a *App) switchTaskSaveDirLocked(idx int, newDir string) error {
	if idx < 0 || idx >= len(a.tasks) {
		return fmt.Errorf("任务不存在")
	}
	dir := strings.TrimSpace(newDir)
	if dir == "" {
		return fmt.Errorf("保存目录不能为空")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("无法创建目录：%w", err)
	}
	rec := a.tasks[idx]
	if rec.State == turbodl.StateCompleted {
		return fmt.Errorf("已完成任务请使用定位目录查看")
	}
	newDst := filepath.Join(dir, sanitizeDownloadFileName(rec.FileName))
	if absDst, err := filepath.Abs(newDst); err == nil {
		newDst = absDst
	}
	if conflictName, busy := a.hasActivePathConflictLocked(rec.ID, newDst); busy {
		return fmt.Errorf("新路径与活跃任务「%s」冲突", conflictName)
	}
	if rec.EngineTaskID > 0 {
		_ = a.engine.Control(rec.EngineTaskID, turbodl.CmdPause)
		_ = a.engine.Forget(rec.EngineTaskID)
		a.setTaskEngineIDLocked(idx, 0)
	}
	// 若旧路径存在局部文件，尽量迁移到新目录以保留已下载内容
	if rec.SavePath != "" && normalizePathKey(rec.SavePath) != normalizePathKey(newDst) {
		for _, suffix := range []string{"", ".part", ".turbodl", ".turbodl.meta"} {
			src := rec.SavePath + suffix
			if info, err := os.Stat(src); err == nil && !info.IsDir() {
				_ = os.Rename(src, newDst+suffix)
			}
		}
	}
	a.tasks[idx].SavePath = newDst
	a.tasks[idx].ErrorMessage = ""
	a.tasks[idx].FailureHTTP = 0
	a.tasks[idx].RetryAfterUnix = 0
	a.saveTasksAsyncLocked()
	a.resumeTaskLocked(idx)
	return nil
}

// cancelTaskWaitAndRetryLocked 取消当前限流/重试等待并立即重试（YG-2.8.14-009）。
func (a *App) cancelTaskWaitAndRetryLocked(idx int) {
	if idx < 0 || idx >= len(a.tasks) {
		return
	}
	if a.tasks[idx].State == turbodl.StateCompleted {
		return
	}
	a.tasks[idx].RetryAfterUnix = 0
	a.tasks[idx].ErrorMessage = ""
	a.resumeTaskLocked(idx)
	a.setToastLocked("已取消等待，立即重试：" + a.tasks[idx].FileName)
}

// openDiagnosticsPreviewLocked 打开脱敏诊断预览弹窗，导出前确认不会泄露隐私（YG-2.8.14-005）。
func (a *App) openDiagnosticsPreviewLocked() {
	a.diagPreviewText = diagnostics.BuildSanitizedPreview(a.store, a.engine)
	a.showDiagPreview = true
}

func (a *App) renderDiagnosticsPreviewModal(c *ui.Context, p Palette) bool {
	if !a.showDiagPreview {
		return false
	}
	a.renderModalShell(c, p, "diag-preview", 640, "诊断信息预览（已脱敏）", func() { a.showDiagPreview = false }, func() {
		ui.Text(c, "导出前请核对下方内容：已自动移除分享地址、文件名、Cookie/Token 与账号信息。").FontSize(12).TextColor(p.OnSurfaceVariant)
		ui.TextArea(c.Key("diag-prev-txt"), &a.diagPreviewText).Height(260)
		ui.Row(c).FillWidth().Justify(ui.End).Gap(10).Children(func() {
			if OutlinedBtn(c.Key("diag-prev-cp"), p, "复制脱敏摘要").Clicked() {
				mygo.Clipboard.WriteText(a.diagPreviewText)
				a.setToastLocked("已复制脱敏诊断摘要")
			}
			if PrimaryBtn(c.Key("diag-prev-export"), p, "确认导出诊断包 ZIP").Disabled(a.diagExportBusy).Clicked() {
				a.showDiagPreview = false
				a.startExportDiagnosticsBundleLocked()
			}
		})
	})
	return true
}

func (a *App) renderReplaceLinkModal(c *ui.Context, p Palette) bool {
	if a.replaceLinkTaskID == "" {
		return false
	}
	idx := a.findTaskIndexByIDLocked(a.replaceLinkTaskID)
	if idx < 0 {
		a.replaceLinkTaskID = ""
		return false
	}
	rec := a.tasks[idx]
	a.renderModalShell(c, p, "replace-link", 560, "原位换链："+rec.FileName, func() { a.replaceLinkTaskID = "" }, func() {
		ui.Text(c, "粘贴同一文件的新高速直链后将原地替换源地址，保留已下载断点继续传输，无需删除原任务。").FontSize(12).TextColor(p.OnSurfaceVariant)
		if rec.DurableBytes > 0 {
			ui.Textf(c, "已安全落盘进度：%s / %s", FormatBytes(int64(rec.DurableBytes)), FormatBytes(rec.TotalBytes)).FontSize(12).TextColor(p.Primary)
		}
		ui.TextInput(c.Key("repl-url-in"), &a.replaceLinkInput).Placeholder("粘贴新的 http:// 或 https:// 直链…").FillWidth()
		ui.Row(c).FillWidth().Justify(ui.End).Gap(10).Children(func() {
			if len(rec.SourceMeta) > 0 {
				if TonalButton(c.Key("repl-auto"), p, "自动向网盘刷新直链").Clicked() {
					a.replaceLinkTaskID = ""
					a.refreshAndResumeTaskLocked(idx)
				}
			}
			if OutlinedBtn(c.Key("repl-paste"), p, "从剪贴板粘贴").Clicked() {
				a.replaceLinkInput = strings.TrimSpace(mygo.Clipboard.ReadText())
			}
			if PrimaryBtn(c.Key("repl-ok"), p, "原位替换并续传").Disabled(strings.TrimSpace(a.replaceLinkInput) == "").Clicked() {
				if err := a.applyManualReplaceLinkLocked(rec.ID, a.replaceLinkInput); err != nil {
					a.setToastLocked("换链失败：" + err.Error())
				} else {
					a.replaceLinkTaskID = ""
					a.replaceLinkInput = ""
				}
			}
		})
	})
	return true
}
