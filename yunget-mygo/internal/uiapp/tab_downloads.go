package uiapp

import (
	"context"
	"encoding/json"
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
	"github.com/jiayuxuan123/yunget-mygo/internal/provider"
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
	if conns >= 8 && cfg.AdaptiveThroughput {
		xferFlags |= turbodl.TransferAutoConcurrency
	}
	if conns >= 8 && cfg.SlowStartEnabled {
		xferFlags |= turbodl.TransferSlowStart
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
			_, sec, _ := a.accountSecretByAliases(it.Platform)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_, hasPlugin := a.findCloudProviderSpec(it.Platform)
			var (
				dl   string
				hdrs map[string]string
				err  error
			)
			if hasPlugin {
				// 已安装对应网盘插件时强制走插件取链，报错原样呈现，绝不悄悄回落内置代码掩盖问题
				dl, hdrs, err = a.resolveDownloadLinkViaPlugin(ctx, it, sec)
			} else if provider.PureHostBuild {
				err = fmt.Errorf("当前为纯净宿主模式，请先前往「插件与模组」安装 %s 插件", it.Platform)
			} else {
				dl, hdrs, err = a.resolver.ResolveDownloadLink(ctx, sec, it)
			}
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
	if mkErr := os.MkdirAll(dlDir, 0o755); mkErr != nil {
		msg := "无法创建下载目录（请检查目录权限或切换保存位置）：" + mkErr.Error()
		a.setToastLocked(msg)
		a.store.AddLog("ERROR", "download", msg)
		return
	}
	fileName := a.SanitizeFileNameWithWasm(item.Name)
	if fileName == "" {
		fileName = a.SanitizeFileNameWithWasm(parser.GuessFileName(item.URL))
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
			if mkErr := os.MkdirAll(targetDir, 0o755); mkErr != nil {
				msg := "无法创建分类下载目录（请检查目录权限）：" + mkErr.Error()
				a.setToastLocked(msg)
				a.store.AddLog("ERROR", "download", msg)
				return
			}
		}
	}
	if !isBT && item.Size > 0 {
		if spErr := checkDiskSpacePreflight(targetDir, item.Size); spErr != nil {
			a.setToastLocked(spErr.Error())
			a.store.AddLog("ERROR", "download", spErr.Error())
			if a.analytics != nil {
				a.analytics.Track("download_failed", map[string]any{"source": item.Platform, "error": "enospc"})
			}
			return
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
		AccountID:    a.store.PrimaryAccountID(item.Platform),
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

func (a *App) ensureRefreshCoord() *SourceRefreshCoordinator {
	if a.refreshCoord == nil {
		a.refreshCoord = NewSourceRefreshCoordinator()
	}
	return a.refreshCoord
}

type appRefreshPluginAccess struct {
	app *App
}

func (p appRefreshPluginAccess) HasProvider(providerID string) bool {
	if p.app == nil || p.app.plugins == nil {
		return false
	}
	_, ok := p.app.findCloudProviderSpec(providerID)
	return ok
}

func (p appRefreshPluginAccess) IsProviderEnabled(providerID string) bool {
	return p.HasProvider(providerID)
}

func (p appRefreshPluginAccess) HasMethod(providerID, method string) bool {
	if p.app == nil || p.app.plugins == nil {
		return false
	}
	spec, ok := p.app.findCloudProviderSpec(providerID)
	if !ok {
		return false
	}
	return p.app.plugins.CloudProviderHasMethod(spec.ID, method)
}

func (p appRefreshPluginAccess) CallMethod(ctx context.Context, providerID, method string, payload map[string]any) (json.RawMessage, error) {
	if p.app == nil || p.app.plugins == nil {
		return nil, ErrMethodNotImplemented
	}
	spec, ok := p.app.findCloudProviderSpec(providerID)
	if !ok {
		return nil, fmt.Errorf("插件 %s 未安装或已停用", providerID)
	}
	switch method {
	case "onRefreshDownloadLink":
		return p.app.plugins.CloudOnRefreshDownloadLink(ctx, spec.ID, payload)
	case "resolveShare":
		return p.app.plugins.CloudResolveShare(ctx, spec.ID, payload)
	case "getDownloadLink":
		return p.app.plugins.CloudGetDownloadLink(ctx, spec.ID, payload)
	default:
		return p.app.plugins.CallCloudProvider(ctx, spec.ID, method, payload)
	}
}

// refreshAndResumeTaskLocked 针对失效/过期直链统一经 SourceRefreshCoordinator 单飞刷链，
// 插件优先（onRefreshDownloadLink 报错绝不吞错回退；仅未实现时重建 getDownloadLink），
// 并在返回后校验用户暂停/代次防止迟到响应复活任务。
func (a *App) refreshAndResumeTaskLocked(idx int) {
	if idx < 0 || idx >= len(a.tasks) {
		return
	}
	rec := a.tasks[idx]
	coord := a.ensureRefreshCoord()
	if coord.IsTerminalStopped(rec.ID) {
		return
	}
	if len(rec.SourceMeta) == 0 {
		a.setToastLocked("缺少刷新上下文，已保留断点：" + rec.FileName)
		return
	}
	if ms := ParseRetryAfterMs(rec.ErrorMessage); ms > 0 {
		coord.RecordRetryAfter(rec.ID, ms, time.Now().UnixMilli())
		a.tasks[idx].RetryAfterUnix = time.Now().Unix() + (ms+999)/1000
		a.saveTasksAsyncLocked()
		return
	}
	capturedGen := coord.CurrentGeneration(rec.ID)
	httpStatus := rec.FailureHTTP
	reason := rec.ErrorMessage
	a.setToastLocked("正在刷新「" + rec.FileName + "」的高速直链…")
	go func(task store.DownloadRecord, gen uint64, status int, errMsg string) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		res := coord.RefreshSingleflight(ctx, task.ID, task.URL, task.Headers, status, errMsg, func(rctx context.Context) RefreshResult {
			access := appRefreshPluginAccess{app: a}
			if access.HasProvider(task.Platform) {
				return InvokePluginRefresh(rctx, access, task.Platform, task, status, errMsg)
			}
			if provider.PureHostBuild {
				return RefreshResult{
					Status: RefreshPluginDisabled,
					Reason: fmt.Sprintf("PureHost 模式下未找到可用网盘插件（%s），断点已保留", task.Platform),
				}
			}
			_, sec, _ := a.store.AccountSecret(task.Platform)
			dl, hdrs, err := a.resolver.ResolveDownloadLink(rctx, sec, parser.ResolvedItem{
				ID:         task.SourceMeta["id"],
				Name:       task.FileName,
				Platform:   task.Platform,
				FIDToken:   task.SourceMeta["fidToken"],
				ShareID:    task.SourceMeta["shareId"],
				ShareToken: task.SourceMeta["shareToken"],
				UserID:     task.SourceMeta["userId"],
				Path:       task.SourceMeta["path"],
			})
			if err != nil {
				return classifyRefreshErr(err)
			}
			return RefreshResult{Status: RefreshOK, URL: dl, Headers: hdrs, Source: "legacy:" + task.Platform}
		})
		a.mu.Lock()
		defer func() {
			a.mu.Unlock()
			a.invalidate()
		}()
		if !coord.CanApplyResult(task.ID, gen) {
			return
		}
		if res.Status != RefreshOK {
			if res.Status == RefreshRateLimited && res.RetryAfterMs > 0 {
				if curIdx := a.findTaskIndexByIDLocked(task.ID); curIdx >= 0 {
					a.tasks[curIdx].RetryAfterUnix = time.Now().Unix() + (res.RetryAfterMs+999)/1000
					a.tasks[curIdx].ErrorMessage = res.Reason
					a.saveTasksAsyncLocked()
				}
			}
			a.setToastLocked("刷新直链停止：" + res.Reason)
			return
		}
		a.applyRefreshedSourceLocked(task, res.URL, res.Headers, nil)
	}(rec, capturedGen, httpStatus, reason)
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
	sanitized := SanitizeHeadersForOrigin(task.URL, dl, task.Headers, hdrs)
	coord := a.ensureRefreshCoord()
	// Path A: 优先热替换原生引擎中的任务源（保留已下载断点）
	if task.EngineTaskID > 0 {
		if repErr := a.engine.ReplaceSource(task.EngineTaskID, dl, sanitized); repErr == nil {
			if resumeErr := a.engine.Control(task.EngineTaskID, turbodl.CmdResume); resumeErr == nil {
				coord.MarkSourceReplaced(task.ID)
				a.tasks[curIdx].URL = dl
				a.tasks[curIdx].Headers = sanitized
				a.tasks[curIdx].State = turbodl.StateQueued
				a.tasks[curIdx].ErrorMessage = ""
				a.saveTasksAsyncLocked()
				a.setToastLocked("直链已刷新，正在从断点续传：" + task.FileName)
				return
			}
			// 引擎恢复失败时显式落回 StateFailed，避免界面/存储残留幽灵运行态
			a.tasks[curIdx].State = turbodl.StateFailed
			a.tasks[curIdx].ErrorMessage = "引擎暂时无法从断点恢复，已保留已下载数据"
			a.saveTasksAsyncLocked()
			a.setToastLocked("引擎暂时无法从断点恢复：" + task.FileName)
			return
		}
	}
	// Path B: 重启/原位失败后以同一 StableKey 重新提交续传
	cfg := a.store.Settings()
	conns := policy.EffectiveConnections(task.Platform, dl, cfg.GlobalThreads, 0, cfg.ProviderSafeCapEnabled, cfg.ProviderThreadOverrides, policy.MaxDownloadThreads)
	cg := policy.SourceKey(task.Platform, dl, task.SourceLabel)
	if task.EngineTaskID > 0 {
		_ = a.engine.Forget(task.EngineTaskID)
		a.setTaskEngineIDLocked(curIdx, 0)
	}
	dlOpts := buildDownloadTaskOptions(cfg, dl, task.SavePath, task.ID, "", cg, sanitized, conns)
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
		// 提交失败确保任务处于 StateFailed，不残留幽灵运行态
		a.tasks[curIdx].State = turbodl.StateFailed
		a.tasks[curIdx].ErrorMessage = "断点续传提交失败：" + subErr.Error()
		a.saveTasksAsyncLocked()
		a.setToastLocked("断点续传提交失败：" + subErr.Error())
		return
	}
	coord.MarkSourceReplaced(task.ID)
	a.setTaskEngineIDLocked(curIdx, newID)
	a.tasks[curIdx].URL = dl
	a.tasks[curIdx].Headers = sanitized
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

// Explicit retries must clear the pause generation without bypassing server backoff.
func (a *App) retrySourceFromMenuLocked(idx int) {
	if idx < 0 || idx >= len(a.tasks) {
		return
	}
	rec := a.tasks[idx]
	switch rec.State {
	case turbodl.StatePaused, turbodl.StateFailed, turbodl.StateCancelled:
	default:
		return
	}
	if remaining := rec.RetryAfterUnix - time.Now().Unix(); remaining > 0 {
		a.setToastLocked(fmt.Sprintf("请在 %d 秒后重试", remaining))
		return
	}
	a.ensureRefreshCoord().MarkUserResumed(rec.ID)
	a.refreshAndResumeTaskLocked(idx)
}

// Keep single-task and bulk pauses in sync with automatic link refresh.
func (a *App) pauseDownloadAtLocked(idx int) bool {
	if idx < 0 || idx >= len(a.tasks) {
		return false
	}
	rec := &a.tasks[idx]
	switch rec.State {
	case turbodl.StateQueued, turbodl.StateTransferring, turbodl.StateProbing:
	default:
		return false
	}
	if rec.EngineTaskID > 0 {
		if err := a.engine.Control(rec.EngineTaskID, turbodl.CmdPause); err != nil {
			return false
		}
	} else {
		rec.State = turbodl.StatePaused
	}
	a.ensureRefreshCoord().MarkUserPaused(rec.ID)
	return true
}

func (a *App) pauseAllLocked() {
	a.hadCompletionSinceActive = false
	failed, requested := 0, 0
	for i := range a.tasks {
		switch a.tasks[i].State {
		case turbodl.StateQueued, turbodl.StateTransferring, turbodl.StateProbing:
			requested++
			if !a.pauseDownloadAtLocked(i) {
				failed++
			}
		}
	}
	switch {
	case requested == 0:
		a.setToastLocked("没有可暂停的任务")
	case failed > 0:
		a.setToastLocked(fmt.Sprintf("有 %d 个任务未能暂停，请重试", failed))
	default:
		a.setToastLocked("已请求暂停全部任务")
	}
}

func (a *App) copyTaskSourceLocked(raw string) {
	link := strings.TrimSpace(raw)
	if link == "" {
		a.setToastLocked("此任务没有可复制的源地址")
		return
	}
	mygo.Clipboard.WriteText(link)
	a.setToastLocked("已复制任务源地址")
}

func (a *App) openDownloadTarget(path string, reveal bool) {
	go func() {
		var message string
		if strings.TrimSpace(path) == "" {
			message = "任务没有保存路径"
		} else if _, err := os.Stat(path); os.IsNotExist(err) {
			message = "文件已移动或删除，请检查保存位置"
		} else if err != nil {
			message = "无法访问保存位置，请检查权限或磁盘连接"
		} else if reveal {
			if platform.RevealInExplorer(path) != nil {
				message = "无法在资源管理器中定位文件"
			}
		} else if platform.OpenFile(path) != nil {
			message = "无法打开文件，请检查默认应用"
		}
		if message != "" {
			a.mu.Lock()
			a.setToastLocked(message)
			a.mu.Unlock()
			a.invalidate()
		}
	}()
}

// resumeTaskLocked 统一恢复单个任务：先尝试原生 CmdResume，若引擎句柄失效（如重启后）则以原 StableKey 自动重新接续断点。
func (a *App) resumeTaskLocked(idx int) {
	if idx < 0 || idx >= len(a.tasks) {
		return
	}
	cfg := a.store.Settings()
	rec := &a.tasks[idx]
	if rec.State == turbodl.StateCompleted {
		return
	}
	if conflictName, busy := a.hasActivePathConflictLocked(rec.ID, rec.SavePath); busy {
		rec.State = turbodl.StateFailed
		rec.FailureStage = "probe"
		rec.ErrorMessage = fmt.Sprintf("禁止重复写入：目标路径正被另一活跃任务「%s」写入，请切换保存位置", conflictName)
		a.setToastLocked(rec.ErrorMessage)
		return
	}
	conns := policy.EffectiveConnections(
		rec.Platform, rec.URL, cfg.GlobalThreads, 0,
		cfg.ProviderSafeCapEnabled, cfg.ProviderThreadOverrides, policy.MaxDownloadThreads,
	)
	a.ensureRefreshCoord().MarkUserResumed(rec.ID)
	rec.Connections = conns
	rec.ErrorMessage = ""
	rec.FailureHTTP = 0
	rec.RetryAfterUnix = 0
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
// 安全降级为单连接整文件流重试一次：严禁删除已有非空目标文件或已下载的大文件进度。
func (a *App) retryTaskSingleConnectionLocked(idx int) {
	if idx < 0 || idx >= len(a.tasks) {
		return
	}
	rec := &a.tasks[idx]
	// P1 硬红线：已换源或已有已落盘数据时遇到 Range 200 / 错误 206，严禁删文件或死循环重提！
	if !a.ensureRefreshCoord().CanDeletePartialForFallback(rec.ID, rec.Downloaded) {
		rec.State = turbodl.StateFailed
		rec.ErrorMessage = "服务端拒绝 Range 分片，已保留已下载数据与断点（停止自动重试）"
		a.store.AddLog("WARN", "download", fmt.Sprintf("检测到已换源或已有进度（%d B），保留断点不删文件且不循环重试：%s", rec.Downloaded, rec.FileName))
		a.saveTasksAsyncLocked()
		return
	}
	if rec.EngineTaskID > 0 {
		_ = a.engine.Control(rec.EngineTaskID, turbodl.CmdCancel)
		_ = a.engine.Forget(rec.EngineTaskID)
		a.setTaskEngineIDLocked(idx, 0)
	}
	if rec.SavePath != "" {
		// 仅清理 0 字节占位或残余空分片侧车，绝不删除非空目标文件
		if fi, serr := os.Stat(rec.SavePath); serr == nil && !fi.IsDir() && fi.Size() == 0 {
			_ = os.Remove(rec.SavePath)
		}
		for _, suffix := range []string{".turbodl", ".turbodl.meta", ".part.turbodl", ".part.turbodl.meta"} {
			_ = os.Remove(rec.SavePath + suffix)
		}
	}
	cfg := a.store.Settings()
	cg := policy.SourceKey(rec.Platform, rec.URL, rec.SourceLabel)
	newID, err := a.engine.Submit(context.Background(), buildDownloadTaskOptions(cfg, rec.URL, rec.SavePath, rec.ID, "", cg, rec.Headers, 1))
	if err != nil {
		rec.State = turbodl.StateFailed
		rec.ErrorMessage = err.Error()
		return
	}
	rec.Connections = 1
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
		if a.tasks[i].State != turbodl.StateFailed {
			continue
		}
		// 撤权停止的任务需先重新登录，避免盲目发起无效请求（YG-2.8.14-018）
		if strings.Contains(a.tasks[i].ErrorMessage, "撤权") || strings.Contains(a.tasks[i].ErrorMessage, "已移除") {
			continue
		}
		a.resumeTaskLocked(i)
		n++
	}
	if n > 0 {
		a.setToastLocked(fmt.Sprintf("已重新启动 %d 个失败任务（已完成项不受影响）", n))
	}
}

// renderDownloadsTab 1:1 复刻 DesktopDownloadsTab.kt。
func (a *App) clearCompletedLocked() {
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

func (a *App) renderDownloadsTab(c *ui.Context, p Palette, cfg store.Settings) {
	activeCount, doneCount, issueCount, totalSpeed := a.activeStatsLocked()
	failedCount := 0
	for _, t := range a.tasks {
		if t.State == turbodl.StateFailed {
			failedCount++
		}
	}
	w, _ := c.Size()
	compact := w-desktopWidth(c) < 820
	pad := float32(30)
	if compact {
		pad = 18
	}
	ui.Column(c).Fill().Padding(24, pad, 0, pad).Gap(14).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, "下载管理").FontSize(24).Bold().TextColor(p.OnSurface)
				summary := fmt.Sprintf("共 %d 项任务", len(a.tasks))
				if activeCount > 0 {
					summary = fmt.Sprintf("%d 项下载中 · %s", activeCount, FormatSpeed(totalSpeed))
				} else if doneCount > 0 {
					summary = fmt.Sprintf("队列已空闲 · %d 项已完成", doneCount)
				}
				ui.Text(c, summary).FontSize(12).TextColor(p.OnSurfaceVariant)
			})
			ui.Box(c).Grow(1)
			if len(a.tasks) > 0 {
				if activeCount > 0 && GhostBtn(c.Key("dl-pall"), p, deskPause, "全部暂停").Clicked() {
					a.pauseAllLocked()
				}
				if issueCount > 0 && GhostBtn(c.Key("dl-rall"), p, deskPlay, "全部继续").Clicked() {
					a.resumeAllLocked()
				}
				if failedCount > 0 {
					if ui.ButtonBase(c.Key("dl-retry-fail")).Height(32).Padding(0, 10).Radius(7).
						Background(p.ErrorContainer).PressScale(0.98).Center().Children(func() {
						ui.Text(c, fmt.Sprintf("重试失败 %d", failedCount)).FontSize(12.5).Bold().TextColor(p.OnErrorContainer)
					}).Clicked() {
						a.retryFailedLocked()
					}
				}
				if deskAction(c.Key("dl-tools"), p, deskDots, "更多下载工具", a.desktopQueueTools).Clicked() {
					a.desktopQueueTools = !a.desktopQueueTools
				}
			}
			if GhostBtn(c.Key("dl-opendir"), p, IconFolder, "下载目录").Clicked() {
				if err := platform.OpenFolder(cfg.DownloadDir); err != nil {
					a.setToastLocked("无法打开下载目录，请检查目录设置与权限")
				}
			}
			if desktopButton(c.Key("dl-new"), p, deskPlus, "新建任务", true).Clicked() {
				a.showNewDownload = true
			}
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Wrap().Children(func() {
			SlidingTabBar(c, p, dlTabMatchKey{}, []SlidingTabItem{
				{Key: "dlf-all", Label: "全部", Count: len(a.tasks), HasCount: true, Active: a.dlFilter == DlFilterAll, OnSelect: func() {
					a.dlFilter = DlFilterAll
					a.desktopTaskTools = ""
				}},
				{Key: "dlf-act", Label: "进行中", Count: activeCount, HasCount: true, Active: a.dlFilter == DlFilterActive, OnSelect: func() {
					a.dlFilter = DlFilterActive
					a.desktopTaskTools = ""
				}},
				{Key: "dlf-done", Label: "已完成", Count: doneCount, HasCount: true, Active: a.dlFilter == DlFilterDone, OnSelect: func() {
					a.dlFilter = DlFilterDone
					a.desktopTaskTools = ""
				}},
				{Key: "dlf-iss", Label: "暂停与异常", Count: issueCount, HasCount: true, Active: a.dlFilter == DlFilterIssues, OnSelect: func() {
					a.dlFilter = DlFilterIssues
					a.desktopTaskTools = ""
				}},
			})
			ui.Box(c).Grow(1)
			if len(a.tasks) > 0 && !compact {
				if a.dlMultiSelect {
					if FilterChip(c.Key("dl-multiselect"), p, "完成多选", true).Clicked() {
						a.dlMultiSelect = false
						a.dlSelectedIDs = map[string]bool{}
					}
				} else if GhostBtn(c.Key("dl-multiselect"), p, nil, "多选").Clicked() {
					a.dlMultiSelect = true
				}
			}
			if !compact {
				SearchPillInput(c, p, "dl-search", &a.dlSearch, "搜索任务", 220)
			}
		})
		HDivider(c, p)
		if len(a.tasks) > 0 {
			if compact {
				ui.Row(c).FillWidth().Height(34).Shrink(0).AlignItems(ui.Center).Children(func() {
					SearchPillInput(c, p, "dl-search", &a.dlSearch, "搜索任务", 0)
				})
			}
			a.driveDlToolsMotionLocked(c)
			if a.desktopQueueTools {
				ui.Row(c.Key("dl-tools-bar")).FillWidth().Padding(8, 12).Gap(6).Radius(8).
					Background(p.SurfaceContainer).AlignItems(ui.Center).Wrap().AttachMotion("dl-tools").Children(func() {
					if GhostBtn(c.Key("dl-prov-cap"), p, nil, "分盘并发").Clicked() {
						a.showProviderConcurrency = true
					}
					if GhostBtn(c.Key("dl-auto-cfg"), p, nil, "自动与定时").Clicked() {
						a.showWave5Automation = true
					}
					if GhostBtn(c.Key("dl-partial-repair"), p, nil, "修复文件").Clicked() {
						a.openPartialRepairLocked()
					}
					if GhostBtn(c.Key("dl-diag-zip"), p, nil, "诊断导出").Disabled(a.diagExportBusy).Clicked() {
						a.openDiagnosticsPreviewLocked()
					}
					if GhostBtn(c.Key("dl-clrdone"), p, nil, "清理已完成").Disabled(doneCount == 0).Clicked() {
						a.clearCompletedLocked()
					}
					ui.Box(c).Grow(1)
					ui.Textf(c, "最多 %d 任务 · %d 线程", cfg.MaxConcurrentTasks, cfg.GlobalThreads).FontSize(11.5).TextColor(p.OnSurfaceVariant)
				})
			}
		} else {
			a.driveDlToolsMotionLocked(c)
		}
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

		a.driveDlFilterMotionLocked(c)
		ui.Box(c.Key("dl-list-stage")).Grow(1).FillWidth().Clip().AttachMotion("dl-list").Children(func() {
			if len(filteredIdx) == 0 {
				if len(a.tasks) == 0 {
					emptyPanel(c, p, IconDownload, "还没有下载任务", "新建任务，或从链接解析和网盘中选择文件。", "新建任务", func() { a.showNewDownload = true })
				} else {
					emptyPanel(c, p, IconFolder, "没有匹配的任务", "", "显示全部任务", func() { a.dlSearch = ""; a.dlFilter = DlFilterAll })
				}
				return
			}
			ui.Scroll(c.Key("dl-scroll")).Fill().Children(func() {
				ui.Column(c).FillWidth().Padding(0, 0, 24, 0).Gap(0).Children(func() {
					if !compact {
						ui.Row(c).FillWidth().Padding(2, 10, 8, 10).Gap(22).Children(func() {
							if a.dlMultiSelect {
								ui.Box(c).Width(22)
							}
							ui.Text(c, "文件").Grow(1).FontSize(11.5).TextColor(p.OnSurfaceVariant)
							ui.Text(c, "进度").Width(186).FontSize(11.5).TextColor(p.OnSurfaceVariant)
							ui.Text(c, "状态与速率").Width(116).FontSize(11.5).TextColor(p.OnSurfaceVariant)
							ui.Text(c, "操作").Width(110).FontSize(11.5).TextColor(p.OnSurfaceVariant)
						})
						HDivider(c, p)
					}
					for _, i := range filteredIdx {
						a.renderTaskCard(c, p, compact, i, a.tasks[i])
						HDivider(c, p)
					}
				})
			})
		})
	})
}

func (a *App) renderTaskCard(c *ui.Context, p Palette, compact bool, idx int, row store.DownloadRecord) {
	color := p.OnSurfaceVariant
	switch row.State {
	case turbodl.StateTransferring:
		color = p.Primary
	case turbodl.StateCompleted:
		color = p.Tertiary
	case turbodl.StateFailed:
		color = p.Error
	}
	expanded := a.desktopTaskTools == row.ID
	hoverBg := p.Surface
	card := ui.Column(c.Key("tcard-"+row.ID)).FillWidth().
		Padding(p.ScaledSpace(13), p.ScaledSpace(12)).Gap(p.ScaledSpace(10)).Radius(9).
		Background(ui.Transparent).HoverBackground(hoverBg)
	if expanded {
		card.Background(p.Surface)
	}
	cardEl := card.Children(func() {
		hasFail := row.State == turbodl.StateFailed
		var failInfo TaskFailureInfo
		if hasFail {
			failInfo = ClassifyTaskFailure(row, time.Now())
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(22).Children(func() {
			if a.dlMultiSelect {
				a.ensureSelectedMapLocked()
				selected := a.dlSelectedIDs[row.ID]
				if ui.Checkbox(c.Key("tsel-"+row.ID), &selected, "").Width(22).Changed() {
					if selected {
						a.dlSelectedIDs[row.ID] = true
					} else {
						delete(a.dlSelectedIDs, row.ID)
					}
				}
			}
			ui.Row(c).Grow(1).MinWidth(0).Gap(12).AlignItems(ui.Center).Children(func() {
				FileIconBadge(c, p, row.FileName, false, 40, 21)
				ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
					ui.Text(c, row.FileName).FillWidth().FontSize(14).Bold().TextColor(p.OnSurface).MaxLines(1).TooltipTruncated()
					sub := row.SourceLabel
					if hasFail {
						prefix := fmt.Sprintf("[%s·%s·%s] ", failInfo.Label, failInfo.StageLabel, failInfo.Origin)
						if row.ErrorMessage != "" {
							sub = prefix + row.ErrorMessage
						} else {
							sub = prefix + failInfo.ActionHint
						}
					} else if row.ErrorMessage != "" {
						if sub != "" {
							sub += "  ·  " + row.ErrorMessage
						} else {
							sub = row.ErrorMessage
						}
					} else if row.SavePath != "" {
						if sub != "" {
							sub += "  ·  "
						}
						sub += filepath.Dir(row.SavePath)
					}
					subColor := p.OnSurfaceVariant
					if hasFail || row.ErrorMessage != "" {
						subColor = p.Error
					}
					if sub != "" {
						ui.Text(c, sub).FillWidth().FontSize(12).TextColor(subColor).MaxLines(1).TooltipTruncated()
					}
				})
			})
			if !compact {
				taskProgress(c, p, row, color, 186)
			}
			ui.Column(c).Width(116).Gap(4).Children(func() {
				status := turbodl.StateLabel(row.State)
				extra := ""
				if row.State == turbodl.StateTransferring && row.SpeedBytesSec > 0 {
					status = FormatSpeed(row.SpeedBytesSec)
					if row.TotalBytes > int64(row.Downloaded) {
						extra = "剩余 " + FormatETA((row.TotalBytes-int64(row.Downloaded))/int64(row.SpeedBytesSec))
					}
				} else if hasFail {
					status = failInfo.Label
					if failInfo.RetryAfterSec > 0 {
						extra = fmt.Sprintf("%d 秒后重试", failInfo.RetryAfterSec)
					} else {
						extra = failInfo.StageLabel
					}
				}
				ui.Text(c, status).FontSize(13).Bold().TextColor(color)
				if extra != "" {
					ui.Text(c, extra).FontSize(12).TextColor(p.OnSurfaceVariant)
				}
			})
			ui.Row(c).Width(110).Gap(4).AlignItems(ui.Center).Children(func() {
				switch row.State {
				case turbodl.StateTransferring, turbodl.StateQueued, turbodl.StateProbing:
					if deskAction(c.Key("tpause-"+row.ID), p, deskPause, "暂停", true).Clicked() {
						if !a.pauseDownloadAtLocked(idx) {
							a.setToastLocked("未能暂停任务，请重试")
						}
					}
				case turbodl.StateCompleted:
					if deskAction(c.Key("topen-"+row.ID), p, deskOpen, "打开文件", true).Clicked() {
						a.openDownloadTarget(row.SavePath, false)
					}
				case turbodl.StatePausing, turbodl.StateVerifying:
					ui.Box(c).Width(34)
				default:
					icon, label := deskPlay, "继续"
					if row.State == turbodl.StateFailed {
						icon, label = deskRetry, "重试"
					}
					if deskAction(c.Key("tresume-"+row.ID), p, icon, label, true).Clicked() {
						a.resumeTaskLocked(idx)
					}
				}
				if deskAction(c.Key("tdet-"+row.ID), p, deskInfo, "任务详情", false).Clicked() {
					a.detailTaskID = row.ID
				}
				if deskAction(c.Key("tmore-"+row.ID), p, deskDots, "更多操作", expanded).Clicked() {
					if expanded {
						a.desktopTaskTools = ""
					} else {
						a.desktopTaskTools = row.ID
					}
				}
			})
		})
		if compact {
			taskProgress(c, p, row, color, 0)
		}
		if hasFail {
			fi := failInfo
			ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
				ui.Text(c, fi.ActionHint).FontSize(12).TextColor(p.OnSurfaceVariant)
				if fi.Category == FailStorageSpace || fi.Category == FailStoragePerm {
					dir := filepath.Dir(row.SavePath)
					if dir != a.cachedDiskFreeDir || row.TotalBytes != a.cachedDiskFreeReqBytes || time.Since(a.cachedDiskFreeAt) > 5*time.Second {
						hint, low := FormatDiskFreeHint(dir, row.TotalBytes)
						a.cachedDiskFreeDir = dir
						a.cachedDiskFreeReqBytes = row.TotalBytes
						a.cachedDiskFreeHint = hint
						a.cachedDiskFreeLow = low
						a.cachedDiskFreeAt = time.Now()
					}
					if a.cachedDiskFreeHint != "" {
						ui.Text(c, "· "+a.cachedDiskFreeHint).FontSize(12).TextColor(p.Error)
					}
				}
				ui.Box(c).Grow(1)
				if fi.RetryAfterSec > 0 {
					if TonalButton(c.Key("tnow-"+row.ID), p, fmt.Sprintf("立即重试（取消 %ds 等待）", fi.RetryAfterSec)).Clicked() {
						a.cancelTaskWaitAndRetryLocked(idx)
					}
				}
				switch fi.NextAction {
				case "replace_link":
					if TonalButton(c.Key("trepl-"+row.ID), p, "原位换链").Clicked() {
						a.openReplaceLinkModalLocked(row.ID)
					}
				case "relogin":
					if TonalButton(c.Key("trelog-"+row.ID), p, "按原账号重登").Clicked() {
						a.openReloginForTaskLocked(row)
					}
				case "switch_dir":
					if TonalButton(c.Key("tswdir-"+row.ID), p, "切换保存位置").Clicked() {
						taskID := row.ID
						defaultDir := filepath.Dir(row.SavePath)
						go func() {
							paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
								Parent:      a.win,
								Title:       "为失败任务选择新的保存目录",
								DefaultPath: defaultDir,
								Directory:   true,
							})
							if err == nil && len(paths) > 0 && strings.TrimSpace(paths[0]) != "" {
								a.mu.Lock()
								if curIdx := a.findTaskIndexByIDLocked(taskID); curIdx >= 0 {
									if serr := a.switchTaskSaveDirLocked(curIdx, paths[0]); serr != nil {
										a.setToastLocked("切换目录失败：" + serr.Error())
									} else {
										a.setToastLocked("已切换保存目录并继续下载")
									}
								}
								a.mu.Unlock()
								a.invalidate()
							}
						}()
					}
				}
				if OutlinedBtn(c.Key("tsan-"+row.ID), p, "复制脱敏原因").Clicked() {
					mygo.Clipboard.WriteText(SanitizedFailureReason(row, time.Now()))
					a.setToastLocked("已复制脱敏失败原因（不含链接与文件名）")
				}
			})
		}
		if expanded {
			if len(a.speedHistory[row.ID]) > 1 {
				a.renderTaskCardSpeedStrip(c, p, row)
			}
			ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
				if row.State == turbodl.StateCompleted {
					if OutlinedBtn(c.Key("treveal-"+row.ID), p, "定位目录").Clicked() {
						a.openDownloadTarget(row.SavePath, true)
					}
					if OutlinedBtn(c.Key("thash-"+row.ID), p, "校验哈希").Clicked() {
						a.openHashVerifyLocked(row)
					}
					if OutlinedBtn(c.Key("trename-"+row.ID), p, "重命名").Clicked() {
						a.openRenameTaskLocked(row)
					}
				} else if len(row.SourceMeta) > 0 && (row.State == turbodl.StatePaused || row.State == turbodl.StateFailed || row.State == turbodl.StateCancelled) {
					if OutlinedBtn(c.Key("trefresh-"+row.ID), p, "刷新直链重试").Clicked() {
						a.retrySourceFromMenuLocked(idx)
					}
				}
				if OutlinedBtn(c.Key("tcopy-"+row.ID), p, "复制链接").Clicked() {
					a.copyTaskSourceLocked(row.URL)
				}
				if DangerBtn(c.Key("tdel-"+row.ID), p, "移除").Clicked() {
					a.removeTaskID = row.ID
					a.removeDeleteLocal = false
				}
			})
		}
	})
	recCopy := row
	cardEl.ContextMenu(func(m *ui.Menu) {
		switch recCopy.State {
		case turbodl.StateTransferring, turbodl.StateQueued, turbodl.StateProbing:
			m.Item("暂停任务").OnClick(func() {
				a.mu.Lock()
				if !a.pauseDownloadAtLocked(a.findTaskIndexByIDLocked(recCopy.ID)) {
					a.setToastLocked("未能暂停任务，请检查任务状态")
				}
				a.mu.Unlock()
				a.invalidate()
			})
		case turbodl.StateCompleted:
			m.Item("打开文件").Trailing(FormatBytes(recCopy.TotalBytes)).OnClick(func() {
				a.openDownloadTarget(recCopy.SavePath, false)
			})
			m.Item("在资源管理器中定位").OnClick(func() {
				a.openDownloadTarget(recCopy.SavePath, true)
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
		case turbodl.StatePausing, turbodl.StateVerifying:
			// No resume or repair while the engine is still processing this task.
		default:
			m.Item("继续 / 重试").OnClick(func() {
				a.mu.Lock()
				if curIdx := a.findTaskIndexByIDLocked(recCopy.ID); curIdx >= 0 && a.tasks[curIdx].State == recCopy.State {
					a.resumeTaskLocked(curIdx)
				}
				a.mu.Unlock()
				a.invalidate()
			})
			if len(recCopy.SourceMeta) > 0 {
				m.Item("刷新过期直链并续传").OnClick(func() {
					a.mu.Lock()
					if curIdx := a.findTaskIndexByIDLocked(recCopy.ID); curIdx >= 0 {
						a.retrySourceFromMenuLocked(curIdx)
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
			a.mu.Lock()
			a.copyTaskSourceLocked(recCopy.URL)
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

func taskProgress(c *ui.Context, p Palette, row store.DownloadRecord, color ui.Color, width float32) {
	column := ui.Column(c).Gap(7)
	if width > 0 {
		column.Width(width)
	} else {
		column.FillWidth()
	}
	column.Children(func() {
		size := FormatBytes(int64(row.Downloaded))
		if row.State == turbodl.StateCompleted {
			if row.TotalBytes > 0 {
				size = FormatBytes(row.TotalBytes)
			}
			ui.Text(c, size).FontSize(13).TextColor(p.OnSurface)
			return
		}
		if row.TotalBytes <= 0 {
			ui.Text(c, "已下载 "+size).FontSize(12).TextColor(p.OnSurfaceVariant)
			return
		}
		fraction := min(float64(1), float64(row.Downloaded)/float64(row.TotalBytes))
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, size+" / "+FormatBytes(row.TotalBytes)).FontSize(p.ScaledFont(12)).TextColor(p.OnSurfaceVariant).Grow(1).MaxLines(1).TooltipTruncated()
			ui.Textf(c, "%d%%", int(fraction*100)).FontSize(p.ScaledFont(12)).Bold().TextColor(p.OnSurface)
		})
		YunUIProgressBar(c, p, fraction, color, 6)
	})
}
