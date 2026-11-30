package uiapp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

func buildDownloadTaskOptions(cfg store.Settings, urlStr, dst, stableKey, expectedSHA, cooldownGroup string, headers map[string]string, conns int) turbodl.TaskOptions {
	retry := uint32(cfg.RetryCount)
	if retry == 0 {
		retry = 3
	}
	connMs := uint32(cfg.ConnectTimeoutSec) * 1000
	readMs := uint32(cfg.ReadTimeoutSec) * 1000
	httpVer := uint32(cfg.HTTPPolicy)
	// 自动策略下多连接分片默认走 HTTP/1.1，避免 libcurl 默认 HTTP/2 把多线程复用到单条 TCP 上。
	if httpVer == 0 && conns > 1 {
		httpVer = 1
	}
	return turbodl.TaskOptions{
		URL:                urlStr,
		Destination:        dst,
		StableKey:          stableKey,
		ExpectedSHA256:     strings.TrimSpace(expectedSHA),
		Headers:            headers,
		Connections:        uint32(conns),
		RequestWindowBytes: 4 << 20,
		CooldownGroup:      cooldownGroup,
		RetryCount:         retry,
		ConnectTimeout:     connMs,
		ReadTimeout:        readMs,
		ProxyURL:           cfg.ProxyURL,
		DoHURL:             cfg.DoHURL,
		HTTPVersion:        httpVer,
		SFTPUsername:       cfg.SFTPUsername,
		SFTPPassword:       cfg.SFTPPassword,
		SFTPKnownHosts:     cfg.SFTPKnownHosts,
		SFTPPublicKey:      cfg.SFTPPublicKey,
		SFTPPrivateKey:     cfg.SFTPPrivateKey,
	}
}

func (a *App) enqueueItemLocked(item parser.ResolvedItem) {
	a.enqueueItemWithSHALocked(item, "")
}

func (a *App) enqueueItemWithSHALocked(item parser.ResolvedItem, expectedSHA string) {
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
	dst := filepath.Join(dlDir, fileName)
	if absDst, absErr := filepath.Abs(dst); absErr == nil {
		dst = absDst
	}
	if cfg.ConflictPolicy == store.ConflictAutoRename {
		dst = uniqueFilePath(dst)
		fileName = filepath.Base(dst)
	}
	stableKey := fmt.Sprintf("ygm-%d", time.Now().UnixNano())
	cg := policy.SourceKey(item.Platform, item.URL, "")

	var (
		taskID uint64
		err    error
	)
	lowURL := strings.ToLower(strings.TrimSpace(item.URL))
	switch {
	case item.Platform == "magnet" || strings.HasPrefix(lowURL, "magnet:?") || strings.HasSuffix(lowURL, ".torrent"):
		btDir := filepath.Join(cfg.DownloadDir, "bt-"+stableKey)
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
	a.tasks = append([]store.DownloadRecord{rec}, a.tasks...)
	_ = a.store.SaveTasks(a.tasks)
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
		if r < 0x20 || r == 0x7f {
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
		if err != nil {
			a.setToastLocked("刷新直链失败：" + err.Error())
			return
		}
		// 优先热替换原生引擎中的任务源（保留已下载断点），失败则以同一 StableKey 重新提交续传
		if repErr := a.engine.ReplaceSource(task.EngineTaskID, dl, hdrs); repErr == nil {
			_ = a.engine.Control(task.EngineTaskID, turbodl.CmdResume)
			a.setToastLocked("直链已刷新，正在从断点续传：" + task.FileName)
			return
		}
		cfg := a.store.Settings()
		conns := policy.EffectiveConnections(task.Platform, dl, cfg.GlobalThreads, 0, cfg.ProviderSafeCapEnabled, cfg.ProviderThreadOverrides, policy.MaxDownloadThreads)
		cg := policy.SourceKey(task.Platform, dl, task.SourceLabel)
		if task.EngineTaskID > 0 {
			_ = a.engine.Forget(task.EngineTaskID)
		}
		newID, subErr := a.engine.Submit(context.Background(), buildDownloadTaskOptions(cfg, dl, task.SavePath, task.ID, "", cg, hdrs, conns))
		if subErr != nil {
			a.setToastLocked("断点续传提交失败：" + subErr.Error())
			return
		}
		for i := range a.tasks {
			if a.tasks[i].ID == task.ID {
				a.tasks[i].EngineTaskID = newID
				a.tasks[i].URL = dl
				a.tasks[i].Headers = hdrs
				a.tasks[i].Connections = conns
				a.tasks[i].State = turbodl.StateQueued
				a.tasks[i].ErrorMessage = ""
				break
			}
		}
		_ = a.store.SaveTasks(a.tasks)
		a.setToastLocked("直链已刷新并重新接续下载：" + task.FileName)
	}(rec)
}

func uniqueFilePath(path string) string {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return path
	}
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 1; i < 999; i++ {
		cand := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return path
}

func (a *App) pauseAllLocked() {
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
		rec.EngineTaskID = 0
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
	rec.EngineTaskID = newID
	rec.State = turbodl.StateQueued
	_ = a.store.SaveTasks(a.tasks)
}

func (a *App) resumeAllLocked() {
	for i := range a.tasks {
		if a.tasks[i].State == turbodl.StatePaused || a.tasks[i].State == turbodl.StateFailed {
			a.resumeTaskLocked(i)
		}
	}
	a.setToastLocked("已恢复任务队列")
}

// renderDownloadsTab 1:1 复刻 DesktopDownloadsTab.kt。
func (a *App) renderDownloadsTab(c *ui.Context, p Palette, cfg store.Settings) {
	activeCount, doneCount, issueCount, totalSpeed := a.activeStatsLocked()

	ui.Scroll(c).Fill().Padding(24).Children(func() {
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
					if OutlinedBtn(c.Key("dl-clrdone"), p, "清理已完成").Disabled(doneCount == 0).Clicked() {
						next := make([]store.DownloadRecord, 0, len(a.tasks))
						for _, t := range a.tasks {
							if t.State != turbodl.StateCompleted {
								next = append(next, t)
							}
						}
						a.tasks = next
						_ = a.store.SaveTasks(a.tasks)
						a.setToastLocked("已清理已完成记录")
					}
					if OutlinedBtn(c.Key("dl-opendir"), p, "打开下载目录").Clicked() {
						_ = platform.OpenFolder(cfg.DownloadDir)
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
			shown := 0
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
				shown++
				a.renderTaskCard(c, p, cfg, i, row)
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
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Icon(c, FileIconFor(row.FileName, false)).Size(16, 16).TextColor(p.Primary)
					DesktopPillColors(c, statusLabel, statusBg, statusFg)
					if row.SourceLabel != "" {
						DesktopPill(c, p, row.SourceLabel)
					}
					ui.Text(c, row.FileName).FontSize(14).Bold().TextColor(p.OnSurface)
				})
				ui.Text(c, filepath.Dir(row.SavePath)).FontSize(11).TextColor(p.OnSurfaceVariant)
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
	})
	if cardEl.RightClicked() && a.win != nil {
		recCopy := row
		idxCopy := idx
		var mItems []*mygo.MenuItem
		switch recCopy.State {
		case turbodl.StateTransferring, turbodl.StateQueued, turbodl.StateProbing:
			mItems = append(mItems, &mygo.MenuItem{
				Label: "暂停任务",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					_ = a.engine.Control(recCopy.EngineTaskID, turbodl.CmdPause)
				},
			})
		case turbodl.StateCompleted:
			mItems = append(mItems,
				&mygo.MenuItem{
					Label: "打开文件",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						_ = platform.OpenFile(recCopy.SavePath)
					},
				},
				&mygo.MenuItem{
					Label: "在资源管理器中定位",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						_ = platform.RevealInExplorer(recCopy.SavePath)
					},
				},
			)
		default:
			mItems = append(mItems, &mygo.MenuItem{
				Label: "继续 / 重试",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					a.mu.Lock()
					a.resumeTaskLocked(idxCopy)
					a.mu.Unlock()
					a.invalidate()
				},
			})
			if len(recCopy.SourceMeta) > 0 {
				mItems = append(mItems, &mygo.MenuItem{
					Label: "刷新过期直链并续传",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						a.mu.Lock()
						a.refreshAndResumeTaskLocked(idxCopy)
						a.mu.Unlock()
						a.invalidate()
					},
				})
			}
		}
		mItems = append(mItems,
			&mygo.MenuItem{
				Label: "查看任务详情",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					a.mu.Lock()
					a.detailTaskID = recCopy.ID
					a.mu.Unlock()
					a.invalidate()
				},
			},
			&mygo.MenuItem{
				Label: "复制下载链接",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					mygo.Clipboard.WriteText(recCopy.URL)
					a.mu.Lock()
					a.setToastLocked("已复制任务源地址")
					a.mu.Unlock()
					a.invalidate()
				},
			},
			mygo.Separator(),
			&mygo.MenuItem{
				Label: "移除任务…",
				Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
					a.mu.Lock()
					a.removeTaskID = recCopy.ID
					a.removeDeleteLocal = false
					a.mu.Unlock()
					a.invalidate()
				},
			},
		)
		go mygo.NewMenu(mItems).Popup(a.win)
	}
}
