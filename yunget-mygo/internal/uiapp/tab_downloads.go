package uiapp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

var downloadTaskSeq atomic.Uint64

func nextDownloadStableKey() string {
	seq := downloadTaskSeq.Add(1)
	return fmt.Sprintf("ygm-%d-%d", time.Now().UnixMilli(), seq)
}

func normalizePathKey(p string) string {
	c := filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(c)
	}
	return c
}

func (a *App) occupiedPathsLocked() map[string]struct{} {
	occupied := make(map[string]struct{}, len(a.tasks))
	for _, t := range a.tasks {
		if t.SavePath == "" {
			continue
		}
		if t.State == turbodl.StateCompleted || t.State == turbodl.StateFailed || t.State == turbodl.StateCancelled {
			continue
		}
		occupied[normalizePathKey(t.SavePath)] = struct{}{}
	}
	return occupied
}

func (a *App) findTaskIndexByIDLocked(id string) int {
	for i := range a.tasks {
		if a.tasks[i].ID == id {
			return i
		}
	}
	return -1
}

func prewarmDownloadHost(rawURL string) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" || strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
		return
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return
		}
		return
	}
	go func(h string) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = net.DefaultResolver.LookupHost(ctx, h)
	}(host)
}

func buildDownloadTaskOptions(cfg store.Settings, urlStr, dst, stableKey, expectedSHA, cooldownGroup string, headers map[string]string, conns int) turbodl.TaskOptions {
	retry := uint32(cfg.RetryCount)
	if !cfg.AutoRetryFailed {
		retry = 0
	} else if retry == 0 {
		retry = 3
	}
	connMs := uint32(cfg.ConnectTimeoutSec) * 1000
	readMs := uint32(cfg.ReadTimeoutSec) * 1000
	httpVer := uint32(cfg.HTTPPolicy)
	// 自动策略下多连接分片默认走 HTTP/1.1，避免 libcurl 默认 HTTP/2 把多线程复用到单条 TCP 上。
	if httpVer == 0 && conns > 1 {
		httpVer = 1
	}
	blockMB := cfg.BlockSizeMB
	if blockMB < 1 || blockMB > 64 {
		blockMB = 16
	}
	var xferFlags uint32
	if strings.TrimSpace(expectedSHA) == "" {
		xferFlags |= turbodl.TransferSkipFinalHash
	}
	if conns >= 8 && (cfg.AdaptiveThroughput || cfg.SlowStartEnabled) {
		xferFlags |= turbodl.TransferAutoConcurrency
	}
	if !cfg.DynamicSplit {
		xferFlags |= turbodl.TransferDisableDynamicSplit
	}
	if !cfg.TailStealing {
		xferFlags |= turbodl.TransferDisableTailAssist
	}
	if !cfg.TrustWeakValidator {
		xferFlags |= turbodl.TransferRestartUnverifiableCache
	}
	effHeaders := headers
	if ua := strings.TrimSpace(cfg.CustomUserAgent); ua != "" {
		hasUA := false
		for k := range headers {
			if strings.EqualFold(k, "User-Agent") {
				hasUA = true
				break
			}
		}
		if !hasUA {
			effHeaders = make(map[string]string, len(headers)+1)
			for k, v := range headers {
				effHeaders[k] = v
			}
			effHeaders["User-Agent"] = ua
		}
	}
	if cfg.PrewarmConnections {
		prewarmDownloadHost(urlStr)
	}
	maxHost := uint32(0)
	if cfg.MaxConnectionsPerHost > 0 {
		maxHost = uint32(cfg.MaxConnectionsPerHost)
	}
	return turbodl.TaskOptions{
		URL:                   urlStr,
		Destination:           dst,
		StableKey:             stableKey,
		ExpectedSHA256:        strings.TrimSpace(expectedSHA),
		Headers:               effHeaders,
		Connections:           uint32(conns),
		MaxConnectionsPerHost: maxHost,
		RequestWindowBytes:    uint64(blockMB) << 20,
		CooldownGroup:         cooldownGroup,
		RetryCount:            retry,
		ConnectTimeout:        connMs,
		ReadTimeout:           readMs,
		ProxyURL:              cfg.ProxyURL,
		DoHURL:                cfg.DoHURL,
		HTTPVersion:           httpVer,
		InsecureTLS:           cfg.IgnoreSSLCert,
		SFTPUsername:          cfg.SFTPUsername,
		SFTPPassword:          cfg.SFTPPassword,
		SFTPKnownHosts:        cfg.SFTPKnownHosts,
		SFTPPublicKey:         cfg.SFTPPublicKey,
		SFTPPrivateKey:        cfg.SFTPPrivateKey,
		TransferFlags:         xferFlags,
	}
}

func (a *App) enqueueItemLocked(item parser.ResolvedItem) {
	a.enqueueItemWithSHALocked(item, "")
}

func (a *App) enqueueItemWithSHALocked(item parser.ResolvedItem, expectedSHA string) {
	if a.isPolicyBlockedLocked() {
		a.setToastLocked("请先完成安全修复升级或备份导出")
		return
	}
	if strings.TrimSpace(item.URL) == "" && item.Platform != "" && item.ID != "" {
		// 个人网盘或分享条目尚未换取直链：异步实时换取直链后再提交 TurboDL
		a.setToastLocked("正在为「" + item.Name + "」获取高速直链…")
		go func(it parser.ResolvedItem, sha string) {
			_, sec, _ := a.store.AccountSecret(it.Platform)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			dl, hdrs, err := a.resolver.ResolveDownloadLink(ctx, sec, it)
			a.mu.Lock()
			defer func() {
				a.mu.Unlock()
				a.invalidate()
			}()
			if err != nil {
				a.setToastLocked("取链失败：" + err.Error())
				a.store.AddLog("ERROR", "download", fmt.Sprintf("取链失败 [%s] %s: %v", it.Platform, it.Name, err))
				return
			}
			it.URL = dl
			if len(hdrs) > 0 {
				it.Headers = hdrs
			}
			a.enqueueItemWithSHALocked(it, sha)
		}(item, expectedSHA)
		return
	}
	if strings.TrimSpace(item.URL) == "" {
		a.setToastLocked("缺少有效下载链接")
		return
	}
	cfg := a.store.Settings()
	conns := policy.EffectiveConnections(
		item.Platform,
		item.URL,
		cfg.GlobalThreads,
		0,
		cfg.ProviderSafeCapEnabled,
		cfg.ProviderThreadOverrides,
		policy.MaxDownloadThreads,
	)
	dlDir := strings.TrimSpace(cfg.DownloadDir)
	if dlDir == "" {
		dlDir = filepath.Join(a.store.DataDir(), "downloads")
	}
	_ = os.MkdirAll(dlDir, 0o755)
	fileName := sanitizeDownloadFileName(item.Name)
	if fileName == "" {
		fileName = sanitizeDownloadFileName(parser.GuessFileName(item.URL))
	}
	if fileName == "" {
		fileName = fmt.Sprintf("download_%d.bin", time.Now().Unix())
	}
	lowURL := strings.ToLower(strings.TrimSpace(item.URL))
	isBT := item.Platform == "magnet" || strings.HasPrefix(lowURL, "magnet:?") || strings.HasSuffix(lowURL, ".torrent")
	targetDir := dlDir
	if !isBT && cfg.AutoCategorizeDownloads {
		if sub := CategorySubdirForFile(fileName); sub != "" {
			targetDir = filepath.Join(dlDir, sub)
			_ = os.MkdirAll(targetDir, 0o755)
		}
	}
	dst := filepath.Join(targetDir, fileName)
	if absDst, absErr := filepath.Abs(dst); absErr == nil {
		dst = absDst
	}
	if !isBT {
		occupied := a.occupiedPathsLocked()
		switch cfg.ConflictPolicy {
		case store.ConflictKeepExisting:
			free, statErr := isPathFree(dst, occupied)
			if statErr != nil {
				a.setToastLocked("检查目标路径失败：" + statErr.Error())
				a.store.AddLog("ERROR", "download", "检查目标路径失败："+statErr.Error())
				return
			}
			if !free {
				a.setToastLocked("已跳过已存在文件：" + fileName)
				a.store.AddLog("INFO", "download", "已跳过已存在文件："+dst)
				return
			}
		case store.ConflictOverwrite:
			if _, busy := occupied[normalizePathKey(dst)]; busy {
				resolvedDst, pathErr := uniqueFilePath(dst, occupied)
				if pathErr != nil {
					a.setToastLocked("检查目标路径失败：" + pathErr.Error())
					a.store.AddLog("ERROR", "download", "检查目标路径失败："+pathErr.Error())
					return
				}
				dst = resolvedDst
				fileName = filepath.Base(dst)
			} else if info, stErr := os.Stat(dst); stErr == nil && !info.IsDir() {
				_ = os.Remove(dst)
			}
		default:
			resolvedDst, pathErr := uniqueFilePath(dst, occupied)
			if pathErr != nil {
				a.setToastLocked("检查目标路径失败：" + pathErr.Error())
				a.store.AddLog("ERROR", "download", "检查目标路径失败："+pathErr.Error())
				return
			}
			dst = resolvedDst
			fileName = filepath.Base(dst)
		}
	}
	stableKey := nextDownloadStableKey()
	cg := policy.SourceKey(item.Platform, item.URL, "")

	var (
		taskID uint64
		err    error
	)
	switch {
	case isBT:
		btDir := filepath.Join(dlDir, "bt-"+stableKey)
		_ = os.MkdirAll(btDir, 0o755)
		dst = btDir
		taskID, err = a.engine.SubmitTorrent(context.Background(), item.URL, btDir, stableKey, 64)
	case item.IsHLS || strings.Contains(lowURL, ".m3u8"):
		taskID, err = a.engine.SubmitMedia(context.Background(), buildDownloadTaskOptions(cfg, item.URL, dst, stableKey, expectedSHA, cg, item.Headers, conns), turbodl.MediaHLS, 4)
	default:
		taskID, err = a.engine.Submit(context.Background(), buildDownloadTaskOptions(cfg, item.URL, dst, stableKey, expectedSHA, cg, item.Headers, conns))
	}
	if err != nil {
		a.setToastLocked("加入下载失败：" + err.Error())
		a.store.AddLog("ERROR", "download", "提交任务失败："+err.Error())
		return
	}
	srcLabel := item.Platform
	if srcLabel == "" || srcLabel == "direct" {
		srcLabel = "HTTP 直链"
	}
	var srcMeta map[string]string
	if item.ID != "" || item.ShareID != "" || item.Path != "" {
		srcMeta = map[string]string{
			"id":         item.ID,
			"fidToken":   item.FIDToken,
			"shareId":    item.ShareID,
			"shareToken": item.ShareToken,
			"userId":     item.UserID,
			"path":       item.Path,
		}
	}
	rec := store.DownloadRecord{
		ID:           stableKey,
		EngineTaskID: taskID,
		FileName:     fileName,
		URL:          item.URL,
		Platform:     item.Platform,
		SourceLabel:  srcLabel,
		SavePath:     dst,
		Headers:      item.Headers,
		TotalBytes:   item.Size,
		Connections:  conns,
		State:        turbodl.StateQueued,
		SourceMeta:   srcMeta,
		CreatedAt:    time.Now().UnixMilli(),
	}
	a.replaceTasksLocked(append([]store.DownloadRecord{rec}, a.tasks...))
	a.saveTasksAsyncLocked()
	if a.analytics != nil {
		engName := "turbodl"
		if !a.engine.NativeLoaded() {
			engName = "mygo-fallback"
		}
		a.analytics.Track("download_started", map[string]any{"source": item.Platform, "engine": engName})
	}
	a.store.AddLog("INFO", "download", fmt.Sprintf("新建任务：%s (conns=%d, group=%s)", fileName, conns, cg))
	a.setToastLocked(fmt.Sprintf("已加入下载队列：%s（%d 线程）", fileName, conns))
}

func sanitizeDownloadFileName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r < 0x20 || r == 0x7f || (r >= 0x200B && r <= 0x200F) || (r >= 0x202A && r <= 0x202E) || r == 0xFEFF {
			continue
		}
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimRight(strings.TrimSpace(b.String()), ". ")
	if out == "" || out == "." || out == ".." {
		return ""
	}
	const maxNameRunes = 255
	if runes := []rune(out); len(runes) > maxNameRunes {
		ext := filepath.Ext(out)
		extRunes := []rune(ext)
		if len(extRunes) > 0 && len(extRunes) < 64 && ext != out {
			baseRunes := []rune(strings.TrimSuffix(out, ext))
			maxBase := maxNameRunes - len(extRunes)
			if maxBase < 1 {
				maxBase = 1
			}
			if len(baseRunes) > maxBase {
				baseRunes = baseRunes[:maxBase]
			}
			trimmedBase := strings.TrimRight(string(baseRunes), ". ")
			if trimmedBase != "" {
				out = trimmedBase + ext
			}
		}
		if r := []rune(out); len(r) > maxNameRunes {
			out = strings.TrimRight(string(r[:maxNameRunes]), ". ")
		}
		if out == "" || out == "." || out == ".." {
			return ""
		}
	}
	upper := strings.ToUpper(strings.TrimSuffix(out, filepath.Ext(out)))
	switch upper {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		out = "_" + out
	}
	return out
}

// refreshAndResumeTaskLocked 针对失效/过期直链重新向网盘换取新直链并调用 TurboDL td_task_replace_source 热替换续传。
func (a *App) refreshAndResumeTaskLocked(idx int) {
	if idx < 0 || idx >= len(a.tasks) {
		return
	}
	rec := a.tasks[idx]
	if len(rec.SourceMeta) == 0 {
		_ = a.engine.Control(rec.EngineTaskID, turbodl.CmdResume)
		return
	}
	a.setToastLocked("正在刷新「" + rec.FileName + "」的高速直链…")
	go func(task store.DownloadRecord) {
		_, sec, _ := a.store.AccountSecret(task.Platform)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		dl, hdrs, err := a.resolver.ResolveDownloadLink(ctx, sec, parser.ResolvedItem{
			ID:         task.SourceMeta["id"],
			Name:       task.FileName,
			Platform:   task.Platform,
			FIDToken:   task.SourceMeta["fidToken"],
			ShareID:    task.SourceMeta["shareId"],
			ShareToken: task.SourceMeta["shareToken"],
			UserID:     task.SourceMeta["userId"],
			Path:       task.SourceMeta["path"],
		})
		a.mu.Lock()
		defer func() {
			a.mu.Unlock()
			a.invalidate()
		}()
		a.applyRefreshedSourceLocked(task, dl, hdrs, err)
	}(rec)
}

func (a *App) applyRefreshedSourceLocked(task store.DownloadRecord, dl string, hdrs map[string]string, err error) {
	curIdx := a.findTaskIndexByIDLocked(task.ID)
	if curIdx < 0 || a.tasks[curIdx].EngineTaskID != task.EngineTaskID || a.tasks[curIdx].State != task.State {
		return
	}
	if err != nil {
		a.setToastLocked("刷新直链失败：" + err.Error())
		return
	}
	// 优先热替换原生引擎中的任务源（保留已下载断点），失败则以同一 StableKey 重新提交续传
	if task.EngineTaskID > 0 {
		if repErr := a.engine.ReplaceSource(task.EngineTaskID, dl, hdrs); repErr == nil {
			if resumeErr := a.engine.Control(task.EngineTaskID, turbodl.CmdResume); resumeErr == nil {
				a.tasks[curIdx].URL = dl
				if len(hdrs) > 0 {
					a.tasks[curIdx].Headers = hdrs
				}
				a.tasks[curIdx].State = turbodl.StateQueued
				a.tasks[curIdx].ErrorMessage = ""
				a.saveTasksAsyncLocked()
				a.setToastLocked("直链已刷新，正在从断点续传：" + task.FileName)
				return
			}
			a.setToastLocked("引擎暂时无法从断点恢复：" + task.FileName)
			return
		}
	}
	cfg := a.store.Settings()
	conns := policy.EffectiveConnections(task.Platform, dl, cfg.GlobalThreads, 0, cfg.ProviderSafeCapEnabled, cfg.ProviderThreadOverrides, policy.MaxDownloadThreads)
	cg := policy.SourceKey(task.Platform, dl, task.SourceLabel)
	if task.EngineTaskID > 0 {
		_ = a.engine.Forget(task.EngineTaskID)
	}
	dlOpts := buildDownloadTaskOptions(cfg, dl, task.SavePath, task.ID, "", cg, hdrs, conns)
	lowDL := strings.ToLower(strings.TrimSpace(dl))
	lowOrig := strings.ToLower(strings.TrimSpace(task.URL))
	var (
		newID  uint64
		subErr error
	)
	if strings.Contains(lowDL, ".m3u8") || strings.Contains(lowOrig, ".m3u8") {
		newID, subErr = a.engine.SubmitMedia(context.Background(), dlOpts, turbodl.MediaHLS, 4)
	} else {
		newID, subErr = a.engine.Submit(context.Background(), dlOpts)
	}
	if subErr != nil {
		a.setToastLocked("断点续传提交失败：" + subErr.Error())
		return
	}
	a.setTaskEngineIDLocked(curIdx, newID)
	a.tasks[curIdx].URL = dl
	a.tasks[curIdx].Headers = hdrs
	a.tasks[curIdx].Connections = conns
	a.tasks[curIdx].State = turbodl.StateQueued
	a.tasks[curIdx].ErrorMessage = ""
	a.saveTasksAsyncLocked()
	a.setToastLocked("直链已刷新并重新接续下载：" + task.FileName)
}

func isPathFree(path string, occupied map[string]struct{}) (bool, error) {
	if occupied != nil {
		if _, ok := occupied[normalizePathKey(path)]; ok {
			return false, nil
		}
	}
	_, err := os.Stat(path)
	if err == nil {
		return false, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	return false, err
}

func uniqueFilePath(path string, occupied map[string]struct{}) (string, error) {
	free, err := isPathFree(path, occupied)
	if err != nil {
		return "", err
	}
	if free {
		return path, nil
	}
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 1; i < 999; i++ {
		cand := fmt.Sprintf("%s (%d)%s", base, i, ext)
		free, err = isPathFree(cand, occupied)
		if err != nil {
			return "", err
		}
		if free {
			return cand, nil
		}
	}
	return fmt.Sprintf("%s (%d)%s", base, time.Now().UnixNano(), ext), nil
}

func (a *App) pauseAllLocked() {
	a.hadCompletionSinceActive = false
	for i := range a.tasks {
		if a.tasks[i].State == turbodl.StateQueued || a.tasks[i].State == turbodl.StateTransferring || a.tasks[i].State == turbodl.StateProbing {
			if a.tasks[i].EngineTaskID > 0 {
				_ = a.engine.Control(a.tasks[i].EngineTaskID, turbodl.CmdPause)
			} else {
				a.tasks[i].State = turbodl.StatePaused
			}
		}
	}
	a.setToastLocked("已暂停全部任务")
}

// resumeTaskLocked 统一恢复单个任务：先尝试原生 CmdResume，若引擎句柄失效（如重启后）则以原 StableKey 自动重新接续断点。
func (a *App) resumeTaskLocked(idx int) {
	if idx < 0 || idx >= len(a.tasks) {
		return
	}
	cfg := a.store.Settings()
	rec := &a.tasks[idx]
	conns := policy.EffectiveConnections(
		rec.Platform, rec.URL, cfg.GlobalThreads, 0,
		cfg.ProviderSafeCapEnabled, cfg.ProviderThreadOverrides, policy.MaxDownloadThreads,
	)
	rec.Connections = conns
	rec.ErrorMessage = ""
	if rec.EngineTaskID > 0 {
		if err := a.engine.Control(rec.EngineTaskID, turbodl.CmdResume); err == nil {
			rec.State = turbodl.StateQueued
			return
		}
		_ = a.engine.Forget(rec.EngineTaskID)
		a.setTaskEngineIDLocked(idx, 0)
	}
	if len(rec.SourceMeta) > 0 {
		a.refreshAndResumeTaskLocked(idx)
		return
	}
	lowURL := strings.ToLower(strings.TrimSpace(rec.URL))
	cg := policy.SourceKey(rec.Platform, rec.URL, rec.SourceLabel)
	var (
		newID uint64
		err   error
	)
	switch {
	case rec.Platform == "magnet" || strings.HasPrefix(lowURL, "magnet:?") || strings.HasSuffix(lowURL, ".torrent"):
		_ = os.MkdirAll(rec.SavePath, 0o755)
		newID, err = a.engine.SubmitTorrent(context.Background(), rec.URL, rec.SavePath, rec.ID, 64)
	case strings.Contains(lowURL, ".m3u8"):
		newID, err = a.engine.SubmitMedia(context.Background(), buildDownloadTaskOptions(cfg, rec.URL, rec.SavePath, rec.ID, "", cg, rec.Headers, conns), turbodl.MediaHLS, 4)
	default:
		newID, err = a.engine.Submit(context.Background(), buildDownloadTaskOptions(cfg, rec.URL, rec.SavePath, rec.ID, "", cg, rec.Headers, conns))
	}
	if err != nil {
		rec.State = turbodl.StateFailed
		rec.ErrorMessage = err.Error()
		a.setToastLocked("恢复失败：" + err.Error())
		return
	}
	a.setTaskEngineIDLocked(idx, newID)
	rec.State = turbodl.StateQueued
	a.saveTasksAsyncLocked()
}

// retryTaskSingleConnectionLocked 当服务端忽略 Range 返回 HTTP 200（TD_ERROR_RANGE）时，
// 清理不兼容的半成品分片并自动降级为单连接整文件流重试一次。
func (a *App) retryTaskSingleConnectionLocked(idx int) {
	if idx < 0 || idx >= len(a.tasks) {
		return
	}
	rec := &a.tasks[idx]
	if rec.EngineTaskID > 0 {
		_ = a.engine.Forget(rec.EngineTaskID)
		a.setTaskEngineIDLocked(idx, 0)
	}
	if rec.SavePath != "" {
		_ = os.Remove(rec.SavePath)
		_ = os.Remove(rec.SavePath + ".part")
		_ = os.Remove(rec.SavePath + ".turbodl")
		_ = os.Remove(rec.SavePath + ".turbodl.meta")
		_ = os.Remove(rec.SavePath + ".part.turbodl")
		_ = os.Remove(rec.SavePath + ".part.turbodl.meta")
	}
	cfg := a.store.Settings()
	cg := policy.SourceKey(rec.Platform, rec.URL, rec.SourceLabel)
	newID, err := a.engine.Submit(context.Background(), buildDownloadTaskOptions(cfg, rec.URL, rec.SavePath, rec.ID, "", cg, rec.Headers, 1))
	if err != nil {
		rec.State = turbodl.StateFailed
		rec.ErrorMessage = err.Error()
		return
	}
	rec.Downloaded = 0
	rec.ErrorMessage = ""
	a.setTaskEngineIDLocked(idx, newID)
	rec.State = turbodl.StateQueued
	a.store.AddLog("WARN", "download", fmt.Sprintf("服务端忽略 Range，已自动降级单连接整文件流重试：%s", rec.FileName))
	a.saveTasksAsyncLocked()
}

func (a *App) resumeAllLocked() {
	for i := range a.tasks {
		if a.tasks[i].State == turbodl.StatePaused || a.tasks[i].State == turbodl.StateFailed {
			a.resumeTaskLocked(i)
		}
	}
	a.setToastLocked("已恢复任务队列")
}

func (a *App) retryFailedLocked() {
	n := 0
	for i := range a.tasks {
		if a.tasks[i].State == turbodl.StateFailed {
			a.resumeTaskLocked(i)
			n++
		}
	}
	if n > 0 {
		a.setToastLocked(fmt.Sprintf("已重新启动 %d 个失败任务", n))
	}
}

// renderDownloadsTab 1:1 复刻 DesktopDownloadsTab.kt。
func (a *App) renderDownloadsTab(c *ui.Context, p Palette, cfg store.Settings) {
	activeCount, doneCount, issueCount, totalSpeed := a.activeStatsLocked()
	failedCount := 0
	for _, t := range a.tasks {
		if t.State == turbodl.StateFailed {
			failedCount++
		}
	}

	ui.Scroll(c.Key("dl-scroll")).Fill().Padding(24).Children(func() {
		ui.Column(c).FillWidth().Gap(14).Children(func() {
			// Header & 5 Global Buttons（1:1 对齐 L101-136）
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "下载队列").FontSize(24).Bold().TextColor(p.OnSurface)
					sub := fmt.Sprintf("当前空闲 · 共 %d 个任务（%d 个已完成）", len(a.tasks), doneCount)
					if activeCount > 0 {
						sub = fmt.Sprintf("总速率 %s · %d 个进行中 · %d 个已完成", FormatSpeed(totalSpeed), activeCount, doneCount)
					}
					ui.Text(c, sub).FontSize(12).TextColor(p.OnSurfaceVariant)
				})
				ui.Row(c).Gap(8).Wrap().Children(func() {
					if PrimaryBtn(c.Key("dl-new"), p, "新建任务").Clicked() {
						a.showNewDownload = true
					}
					if OutlinedBtn(c.Key("dl-pall"), p, "全部暂停").Disabled(activeCount == 0).Clicked() {
						a.pauseAllLocked()
					}
					if OutlinedBtn(c.Key("dl-rall"), p, "全部继续").Disabled(issueCount == 0).Clicked() {
						a.resumeAllLocked()
					}
					if failedCount > 0 {
						if OutlinedBtn(c.Key("dl-retry-fail"), p, fmt.Sprintf("重试失败 (%d)", failedCount)).Clicked() {
							a.retryFailedLocked()
						}
					}
					if OutlinedBtn(c.Key("dl-clrdone"), p, "清理已完成").Disabled(doneCount == 0).Clicked() {
						next := make([]store.DownloadRecord, 0, len(a.tasks))
						for _, t := range a.tasks {
							if t.State != turbodl.StateCompleted {
								next = append(next, t)
								continue
							}
							if t.EngineTaskID > 0 {
								_ = a.engine.Forget(t.EngineTaskID)
							}
							delete(a.speedHistory, t.ID)
							delete(a.autoRefreshed, t.ID)
						}
						a.replaceTasksLocked(next)
						a.saveTasksAsyncLocked()
						a.setToastLocked("已清理已完成记录")
					}
					if OutlinedBtn(c.Key("dl-opendir"), p, "打开下载目录").Clicked() {
						_ = platform.OpenFolder(cfg.DownloadDir)
					}
					if FilterChip(c.Key("dl-multiselect"), p, "多选", a.dlMultiSelect).Clicked() {
						a.dlMultiSelect = !a.dlMultiSelect
					}
					if OutlinedBtn(c.Key("dl-auto-cfg"), p, "自动与定时").Clicked() {
						a.showWave5Automation = true
					}
					if OutlinedBtn(c.Key("dl-partial-repair"), p, "半成品修补").Clicked() {
						a.openPartialRepairLocked()
					}
					if OutlinedBtn(c.Key("dl-diag-zip"), p, "导出诊断包").Disabled(a.diagExportBusy).Clicked() {
						a.startExportDiagnosticsBundleLocked()
					}
				})
			})

			// Filter chips + Limit pills + 分盘并发按钮 + 搜索任务框（1:1 对齐 L139-190）
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				if FilterChip(c.Key("dlf-all"), p, fmt.Sprintf("全部 (%d)", len(a.tasks)), a.dlFilter == DlFilterAll).Clicked() {
					a.dlFilter = DlFilterAll
				}
				if FilterChip(c.Key("dlf-act"), p, fmt.Sprintf("进行中 (%d)", activeCount), a.dlFilter == DlFilterActive).Clicked() {
					a.dlFilter = DlFilterActive
				}
				if FilterChip(c.Key("dlf-done"), p, fmt.Sprintf("已完成 (%d)", doneCount), a.dlFilter == DlFilterDone).Clicked() {
					a.dlFilter = DlFilterDone
				}
				if FilterChip(c.Key("dlf-iss"), p, fmt.Sprintf("异常 / 暂停 (%d)", issueCount), a.dlFilter == DlFilterIssues).Clicked() {
					a.dlFilter = DlFilterIssues
				}
				ui.Box(c).Grow(1)
				DesktopPill(c, p, fmt.Sprintf("并发上限 %d", cfg.MaxConcurrentTasks))
				DesktopPill(c, p, fmt.Sprintf("单任务 %d 线程", cfg.GlobalThreads))
				provLbl := "分盘并发"
				if !cfg.ProviderSafeCapEnabled {
					provLbl = "分盘并发：已关兜底"
				} else if len(cfg.ProviderThreadOverrides) > 0 {
					provLbl = fmt.Sprintf("分盘并发 (%d 自定义)", len(cfg.ProviderThreadOverrides))
				}
				if OutlinedBtn(c.Key("dl-prov-cap"), p, provLbl).Clicked() {
					a.showProviderConcurrency = true
				}
				if cfg.SpeedLimitMBPerSec > 0 {
					DesktopPill(c, p, fmt.Sprintf("限速 %.1f MB/s", cfg.SpeedLimitMBPerSec))
				}
				ui.TextInput(c.Key("dl-search"), &a.dlSearch).Placeholder("搜索任务…").Width(190)
			})

			q := strings.ToLower(strings.TrimSpace(a.dlSearch))
			var filteredIdx []int
			var visibleIDs []string
			for i := range a.tasks {
				row := a.tasks[i]
				if a.dlFilter == DlFilterActive && (row.State == turbodl.StateCompleted || row.State == turbodl.StatePaused || row.State == turbodl.StateFailed || row.State == turbodl.StateCancelled) {
					continue
				}
				if a.dlFilter == DlFilterDone && row.State != turbodl.StateCompleted {
					continue
				}
				if a.dlFilter == DlFilterIssues && (row.State != turbodl.StatePaused && row.State != turbodl.StateFailed && row.State != turbodl.StateCancelled) {
					continue
				}
				if q != "" && !strings.Contains(strings.ToLower(row.FileName), q) && !strings.Contains(strings.ToLower(row.SourceLabel), q) && !strings.Contains(strings.ToLower(row.URL), q) {
					continue
				}
				filteredIdx = append(filteredIdx, i)
				visibleIDs = append(visibleIDs, row.ID)
			}

			a.renderBatchActionBar(c, p, visibleIDs)

			shown := len(filteredIdx)
			for _, i := range filteredIdx {
				a.renderTaskCard(c, p, cfg, i, a.tasks[i])
			}

			if shown == 0 {
				title := "当前筛选下没有任务"
				sub := "尝试切换上方筛选条件查看其他任务。"
				act := ""
				var onAct func()
				if len(a.tasks) == 0 {
					title = "暂无下载任务"
					sub = "在「解析」或「网盘」页选择文件下载，或点击右上角「新建任务」直接输入链接/种子。"
					act = "新建下载任务"
					onAct = func() { a.showNewDownload = true }
				}
				DesktopEmptyCard(c, p, title, sub, act, onAct)
			}
		})
	})
}

func (a *App) renderTaskCard(c *ui.Context, p Palette, cfg store.Settings, idx int, row store.DownloadRecord) {
	statusLabel := turbodl.StateLabel(row.State)
	statusBg, statusFg := p.SecondaryContainer, p.OnSecondaryContainer
	switch row.State {
	case turbodl.StateTransferring:
		statusBg, statusFg = p.PrimaryContainer, p.OnPrimaryContainer
	case turbodl.StateCompleted:
		statusBg, statusFg = p.TertiaryContainer, p.OnTertiaryContainer
	case turbodl.StateFailed:
		statusBg, statusFg = p.ErrorContainer, p.OnErrorContainer
	case turbodl.StatePaused:
		statusBg, statusFg = p.SurfaceContainerHighest, p.OnSurfaceVariant
	}

	cardEl := CardSurface(c.Key("tcard-"+row.ID), p, 16, func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			if a.dlMultiSelect {
				a.ensureSelectedMapLocked()
				checked := a.dlSelectedIDs[row.ID]
				if ui.Checkbox(c.Key("tsel-"+row.ID), &checked, "").Changed() {
					if checked {
						a.dlSelectedIDs[row.ID] = true
					} else {
						delete(a.dlSelectedIDs, row.ID)
					}
				}
			}
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					FileIconBadge(c, p, row.FileName, false, 28, 16)
					DesktopPillColors(c, statusLabel, statusBg, statusFg)
					if row.SourceLabel != "" {
						DesktopPill(c, p, row.SourceLabel)
					}
					ui.Text(c, row.FileName).FontSize(14).Bold().TextColor(p.OnSurface).MaxLines(1).TooltipTruncated()
				})
				ui.Text(c, filepath.Dir(row.SavePath)).FontSize(11).TextColor(p.OnSurfaceVariant).MaxLines(1).TooltipTruncated()
			})
			ui.Row(c).Gap(6).Wrap().Children(func() {
				switch row.State {
				case turbodl.StateTransferring, turbodl.StateQueued, turbodl.StateProbing:
					if TonalButton(c.Key("tpause-"+row.ID), p, "暂停").Clicked() {
						_ = a.engine.Control(row.EngineTaskID, turbodl.CmdPause)
					}
				case turbodl.StateCompleted:
					if TonalButton(c.Key("topen-"+row.ID), p, "打开文件").Clicked() {
						_ = platform.OpenFile(row.SavePath)
					}
					if OutlinedBtn(c.Key("treveal-"+row.ID), p, "定位目录").Clicked() {
						_ = platform.RevealInExplorer(row.SavePath)
					}
					if OutlinedBtn(c.Key("thash-"+row.ID), p, "校验哈希").Clicked() {
						a.openHashVerifyLocked(row)
					}
					if OutlinedBtn(c.Key("trename-"+row.ID), p, "重命名").Clicked() {
						a.openRenameTaskLocked(row)
					}
				default:
					lbl := "继续"
					if row.State == turbodl.StateFailed {
						lbl = "重试"
					}
					if TonalButton(c.Key("tresume-"+row.ID), p, lbl).Clicked() {
						a.resumeTaskLocked(idx)
					}
					if len(row.SourceMeta) > 0 {
						if OutlinedBtn(c.Key("trefresh-"+row.ID), p, "刷新直链重试").Clicked() {
							a.refreshAndResumeTaskLocked(idx)
						}
					}
				}
				if OutlinedBtn(c.Key("tdet-"+row.ID), p, "详情").Clicked() {
					a.detailTaskID = row.ID
				}
				if OutlinedBtn(c.Key("tcopy-"+row.ID), p, "复制链接").Clicked() {
					mygo.Clipboard.WriteText(row.URL)
					a.setToastLocked("已复制任务源地址")
				}
				if OutlinedBtn(c.Key("tdel-"+row.ID), p, "移除").Clicked() {
					a.removeTaskID = row.ID
					a.removeDeleteLocal = false
				}
			})
		})

		if row.State != turbodl.StateCompleted {
			var frac float64
			if row.TotalBytes > 0 {
				frac = float64(row.Downloaded) / float64(row.TotalBytes)
			} else if row.State == turbodl.StateTransferring {
				frac = -1
			}
			ui.Progress(c, frac).Label(row.FileName)
		}

		// 指标行（大小/百分比/速度/剩余时间/连接数）
		ui.Row(c).FillWidth().Gap(12).Wrap().Children(func() {
			sizeText := FormatBytes(int64(row.Downloaded))
			if row.TotalBytes > 0 {
				pct := int(float64(row.Downloaded) * 100 / float64(row.TotalBytes))
				if pct > 100 {
					pct = 100
				}
				sizeText = fmt.Sprintf("%s / %s (%d%%)", FormatBytes(int64(row.Downloaded)), FormatBytes(row.TotalBytes), pct)
			}
			ui.Text(c, sizeText).FontSize(12).TextColor(p.OnSurface)
			if row.State == turbodl.StateTransferring {
				ui.Text(c, FormatSpeed(row.SpeedBytesSec)).FontSize(12).Bold().TextColor(p.Primary)
				if row.TotalBytes > int64(row.Downloaded) && row.SpeedBytesSec > 0 {
					eta := (row.TotalBytes - int64(row.Downloaded)) / int64(row.SpeedBytesSec)
					ui.Text(c, "剩余 "+FormatETA(eta)).FontSize(12).TextColor(p.OnSurfaceVariant)
				}
				conns := row.ActiveConns
				if conns == 0 {
					conns = uint32(row.Connections)
				}
				ui.Textf(c, "%d 连接", conns).FontSize(12).TextColor(p.OnSurfaceVariant)
			} else {
				ui.Textf(c, "目标 %d 线程", row.Connections).FontSize(12).TextColor(p.OnSurfaceVariant)
			}
		})
		if row.ErrorMessage != "" {
			ui.Text(c, row.ErrorMessage).FontSize(12).TextColor(p.Error)
		}
		a.renderTaskCardSpeedStrip(c, p, row)
	})
	recCopy := row
	cardEl.HoverBorder(p.Primary).ContextMenu(func(m *ui.Menu) {
		switch recCopy.State {
		case turbodl.StateTransferring, turbodl.StateQueued, turbodl.StateProbing:
			m.Item("暂停任务").OnClick(func() {
				a.mu.Lock()
				tid := recCopy.EngineTaskID
				if curIdx := a.findTaskIndexByIDLocked(recCopy.ID); curIdx >= 0 {
					tid = a.tasks[curIdx].EngineTaskID
				}
				if tid > 0 {
					_ = a.engine.Control(tid, turbodl.CmdPause)
				}
				a.mu.Unlock()
				a.invalidate()
			})
		case turbodl.StateCompleted:
			m.Item("打开文件").Trailing(FormatBytes(recCopy.TotalBytes)).OnClick(func() {
				_ = platform.OpenFile(recCopy.SavePath)
			})
			m.Item("在资源管理器中定位").OnClick(func() {
				_ = platform.RevealInExplorer(recCopy.SavePath)
			})
			m.Item("校验文件哈希…").OnClick(func() {
				a.mu.Lock()
				a.openHashVerifyLocked(recCopy)
				a.mu.Unlock()
				a.invalidate()
			})
			m.Item("重命名本地文件…").OnClick(func() {
				a.mu.Lock()
				a.openRenameTaskLocked(recCopy)
				a.mu.Unlock()
				a.invalidate()
			})
		default:
			m.Item("继续 / 重试").OnClick(func() {
				a.mu.Lock()
				if curIdx := a.findTaskIndexByIDLocked(recCopy.ID); curIdx >= 0 {
					a.resumeTaskLocked(curIdx)
				}
				a.mu.Unlock()
				a.invalidate()
			})
			if len(recCopy.SourceMeta) > 0 {
				m.Item("刷新过期直链并续传").OnClick(func() {
					a.mu.Lock()
					if curIdx := a.findTaskIndexByIDLocked(recCopy.ID); curIdx >= 0 {
						a.refreshAndResumeTaskLocked(curIdx)
					}
					a.mu.Unlock()
					a.invalidate()
				})
			}
			m.Item("半成品差量修补…").OnClick(func() {
				a.mu.Lock()
				a.openPartialRepairForTaskLocked(recCopy)
				a.mu.Unlock()
				a.invalidate()
			})
		}
		m.Item("查看任务详情").OnClick(func() {
			a.mu.Lock()
			a.detailTaskID = recCopy.ID
			a.mu.Unlock()
			a.invalidate()
		})
		m.Item("复制下载链接").OnClick(func() {
			mygo.Clipboard.WriteText(recCopy.URL)
			a.mu.Lock()
			a.setToastLocked("已复制任务源地址")
			a.mu.Unlock()
			a.invalidate()
		})
		m.Separator()
		m.Item("移除任务…").Danger().OnClick(func() {
			a.mu.Lock()
			a.removeTaskID = recCopy.ID
			a.removeDeleteLocal = false
			a.mu.Unlock()
			a.invalidate()
		})
	})
}
