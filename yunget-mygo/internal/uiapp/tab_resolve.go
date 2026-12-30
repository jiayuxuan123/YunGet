package uiapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/batch"
	"github.com/jiayuxuan123/yunget-mygo/internal/export"
	"github.com/jiayuxuan123/yunget-mygo/internal/linkbox"
	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/provider"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

var resolveLastAutoRawMap = map[*App]string{}

type linkExportFormat int

const (
	exportFormatURL linkExportFormat = iota
	exportFormatCurl
	exportFormatAria2
)

func cleanUserError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.TrimSpace(err.Error())
	for _, pref := range []string{"Error: ", "error: ", "TypeError: "} {
		if strings.HasPrefix(msg, pref) {
			msg = strings.TrimSpace(strings.TrimPrefix(msg, pref))
		}
	}
	return msg
}

func resItemSelectKey(idx int, item parser.ResolvedItem) string {
	if item.ID != "" {
		return fmt.Sprintf("%d|%s", idx, item.ID)
	}
	return fmt.Sprintf("%d|%s", idx, item.Name)
}

func isDownloadableResolvedItem(it parser.ResolvedItem) bool {
	return !it.IsDir && (strings.TrimSpace(it.URL) != "" || (it.Platform != "" && it.ID != ""))
}

func splitBatchResolveLines(text string) []string {
	// 优先使用上下文感知的混合多链接提取（支持同行多链、跨行提取码配对与自动去重）
	if detected := parser.DetectAll(text); len(detected) >= 2 {
		out := make([]string, 0, len(detected))
		for _, item := range detected {
			if item.Password != "" {
				out = append(out, item.RawURL+" 提取码: "+item.Password)
			} else {
				out = append(out, item.RawURL)
			}
		}
		return out
	}
	rawLines := strings.Split(text, "\n")
	var linkLines []string
	for _, raw := range rawLines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		low := strings.ToLower(line)
		hasURL := strings.Contains(low, "http://") || strings.Contains(low, "https://") || strings.HasPrefix(low, "magnet:?")
		if p := parser.Detect(line); p != nil && (p.Kind != parser.KindDirect || hasURL) {
			linkLines = append(linkLines, line)
		}
	}
	if len(linkLines) >= 2 {
		return linkLines
	}
	return nil
}

func formatResolvedExport(item parser.ResolvedItem, format linkExportFormat, aria2Conns int) (text, toast string) {
	switch format {
	case exportFormatCurl:
		return export.ToCurlCommand(item.URL, item.Name, item.Headers), "已复制 curl 下载命令（含请求头）"
	case exportFormatAria2:
		if aria2Conns <= 0 {
			aria2Conns = 16
		}
		return export.ToAria2Command(item.URL, item.Name, item.Headers, aria2Conns), "已复制 aria2c 下载命令（含请求头）"
	default:
		if len(item.Headers) > 0 {
			return item.URL, "已复制直链（部分网盘需携带请求头，建议优先用内置引擎下载）"
		}
		return item.URL, "已复制高速直链到剪贴板"
	}
}

func (a *App) copyResolvedItemExportLocked(item parser.ResolvedItem, format linkExportFormat, aria2Conns int, onResolved func(parser.ResolvedItem)) {
	if strings.TrimSpace(item.URL) != "" {
		txt, msg := formatResolvedExport(item, format, aria2Conns)
		mygo.Clipboard.WriteText(txt)
		a.setToastLocked(msg)
		return
	}
	if item.Platform == "" || item.ID == "" {
		a.setToastLocked("缺少有效下载链接")
		return
	}
	a.setToastLocked("正在获取「" + item.Name + "」高速直链…")
	go func(it parser.ResolvedItem) {
		sec, _ := a.resolveDriveSecretWithPlugin(it.Platform)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var dl string
		var hdrs map[string]string
		var err error
		if _, hasPl := a.findCloudProviderSpec(it.Platform); hasPl {
			dl, hdrs, err = a.resolveDownloadLinkViaPlugin(ctx, it, sec)
		} else if provider.PureHostBuild {
			err = fmt.Errorf("未安装 %s 网盘插件", it.Platform)
		} else {
			dl, hdrs, err = a.resolver.ResolveDownloadLink(ctx, sec, it)
		}
		a.mu.Lock()
		if err != nil {
			a.setToastLocked("取链失败：" + err.Error())
		} else {
			it.URL = dl
			if len(hdrs) > 0 {
				it.Headers = hdrs
			}
			txt, msg := formatResolvedExport(it, format, aria2Conns)
			mygo.Clipboard.WriteText(txt)
			a.setToastLocked(msg)
			if onResolved != nil {
				onResolved(it)
			}
		}
		a.mu.Unlock()
		a.invalidate()
	}(item)
}

func (a *App) resolveAndEnqueueLocked(item parser.ResolvedItem, switchToDownload bool, onSuccess func()) {
	a.enqueueItemsAsyncLocked([]parser.ResolvedItem{item}, switchToDownload, onSuccess)
}

func (a *App) enqueueItemsAsyncLocked(items []parser.ResolvedItem, switchToDownload bool, onSuccess func()) {
	var directItems []parser.ResolvedItem
	var delayedItems []parser.ResolvedItem
	for _, it := range items {
		if !isDownloadableResolvedItem(it) {
			continue
		}
		if strings.TrimSpace(it.URL) != "" {
			directItems = append(directItems, it)
		} else {
			delayedItems = append(delayedItems, it)
		}
	}
	if len(directItems) == 0 && len(delayedItems) == 0 {
		a.setToastLocked("当前没有可下载的文件")
		return
	}
	for _, it := range directItems {
		a.enqueueItemLocked(it)
	}
	switched := false
	if len(directItems) > 0 {
		if switchToDownload {
			a.currentTab = TabDownload
			a.dlFilter = DlFilterActive
		}
		if onSuccess != nil {
			onSuccess()
		}
		switched = true
		if len(delayedItems) == 0 && len(directItems) > 1 {
			a.setToastLocked(fmt.Sprintf("已提交 %d 个下载任务", len(directItems)))
		}
	}
	if len(delayedItems) == 0 {
		return
	}
	if len(delayedItems) == 1 {
		a.setToastLocked("正在为「" + delayedItems[0].Name + "」获取高速直链…")
	} else {
		a.setToastLocked(fmt.Sprintf("正在为 %d 个网盘条目获取高速直链…", len(delayedItems)))
	}
	go func(list []parser.ResolvedItem, alreadySwitched bool) {
		okCnt := 0
		failCnt := 0
		var lastErr error
		didSwitch := alreadySwitched
		for _, it := range list {
			sec, _ := a.resolveDriveSecretWithPlugin(it.Platform)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			var dl string
			var hdrs map[string]string
			var err error
			if _, hasPl := a.findCloudProviderSpec(it.Platform); hasPl {
				dl, hdrs, err = a.resolveDownloadLinkViaPlugin(ctx, it, sec)
			} else if provider.PureHostBuild {
				err = fmt.Errorf("未安装 %s 网盘插件", it.Platform)
			} else {
				dl, hdrs, err = a.resolver.ResolveDownloadLink(ctx, sec, it)
			}
			cancel()
			a.mu.Lock()
			if err != nil {
				failCnt++
				lastErr = err
				a.store.AddLog("ERROR", "download", fmt.Sprintf("取链失败 [%s] %s: %v", it.Platform, it.Name, err))
			} else {
				okCnt++
				it.URL = dl
				if len(hdrs) > 0 {
					it.Headers = hdrs
				}
				a.enqueueItemLocked(it)
				if !didSwitch {
					didSwitch = true
					if switchToDownload {
						a.currentTab = TabDownload
						a.dlFilter = DlFilterActive
					}
					if onSuccess != nil {
						onSuccess()
					}
				}
			}
			a.mu.Unlock()
			a.invalidate()
		}
		if okCnt == 0 && lastErr != nil {
			a.notify("取链失败：" + lastErr.Error())
		} else if len(list) > 1 {
			if failCnt > 0 {
				a.notify(fmt.Sprintf("已提交 %d 个下载任务（%d 个取链失败）", okCnt, failCnt))
			} else {
				a.notify(fmt.Sprintf("已提交 %d 个下载任务", okCnt))
			}
		}
	}(delayedItems, switched)
}

func (a *App) startResolve(input string) {
	a.mu.Lock()
	a.startResolveLocked(input)
	a.mu.Unlock()
}

// enterResolveDirLocked 进入解析结果中的子文件夹，并保存上级目录快照供面包屑瞬时返回。
func (a *App) enterResolveDirLocked(dir parser.ResolvedItem) {
	if !dir.IsDir || a.resolveBusy {
		return
	}
	prevItems := append([]parser.ResolvedItem(nil), a.resolvedItems...)
	dirCopy := dir
	a.resolveBusy = true
	a.resolveErr = ""
	a.resolveNotice = "正在展开目录：" + dirCopy.Name + "…"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		subItems, handled, err := a.listShareDirViaPlugin(ctx, dirCopy)
		if !handled {
			if provider.PureHostBuild {
				err = fmt.Errorf("未安装 %s 网盘插件或插件未实现分享子目录展开", dirCopy.Platform)
			} else {
				cookies := a.store.AllSecrets()
				subItems, err = a.resolver.ListShareDir(ctx, dirCopy, cookies)
			}
		}
		a.mu.Lock()
		a.resolveBusy = false
		if err != nil {
			a.resolveErr = cleanUserError(err)
			a.resolveNotice = ""
		} else {
			a.resolveCrumbs = append(a.resolveCrumbs, resolveCrumb{
				Name:      dirCopy.Name,
				PrevItems: prevItems,
			})
			a.resolvedItems = subItems
			a.selectedResIDs = map[string]bool{}
			a.resolveFilter = ""
			a.resolveNotice = fmt.Sprintf("目录「%s」共 %d 项", dirCopy.Name, len(subItems))
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) startResolveLocked(inputOverride string) {
	if a.isPolicyBlockedLocked() {
		a.setToastLocked("请先完成安全修复升级或备份导出")
		return
	}
	text := strings.TrimSpace(inputOverride)
	if text == "" {
		text = strings.TrimSpace(a.rawInput)
	}
	if text == "" {
		a.resolveErr = "请先粘贴网盘链接/口令、视频链接、GitHub 链接、直链或磁力链接"
		return
	}
	if a.resolveBusy {
		return
	}
	if !batch.IsSingleFastPath(text) {
		a.openBatchConfirmLocked(text, "批量下载确认")
		return
	}
	pwd := strings.TrimSpace(a.passcode)
	a.resolveBusy = true
	a.resolveErr = ""
	a.resolveNotice = "正在解析…"
	a.resolvedItems = nil
	a.resolveCrumbs = nil
	a.selectedResIDs = map[string]bool{}
	a.resolveFilter = ""

	go func() {
		batchLines := splitBatchResolveLines(text)
		if len(batchLines) >= 2 {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			a.resolver.GitHubMirrorPrefix = a.store.Settings().GitHubMirrorPrefix
			cookies := a.store.AllSecrets()
			var allItems []parser.ResolvedItem
			okCount := 0
			failCount := 0
			var lastErr error
			lastPlat := ""
			for li, line := range batchLines {
				linePwd := pwd
				if detected := parser.Detect(line); detected != nil && detected.Password != "" {
					linePwd = detected.Password
				}
				if pItems, pLabel, handled, perr := a.resolveShareViaPlugin(ctx, line, linePwd); handled {
					if perr != nil {
						failCount++
						lastErr = fmt.Errorf("%s: %w", pLabel, perr)
						a.store.AddLog("WARN", "resolve", fmt.Sprintf("批量插件解析第 %d 行失败 [%s]：%v", li+1, pLabel, perr))
					} else {
						okCount++
						lastPlat = pLabel
						allItems = append(allItems, pItems...)
					}
					continue
				}
				if descs, pluginName, err := a.plugins.Parse(ctx, line); err == nil && len(descs) > 0 {
					okCount++
					lastPlat = pluginName
					for ii, d := range descs {
						fn := d.FileName
						if fn == "" {
							fn = parser.GuessFileName(d.URL)
						}
						allItems = append(allItems, parser.ResolvedItem{
							ID:       fmt.Sprintf("batch-pl-%d-%d", li, ii),
							Name:     fn,
							Size:     d.Size,
							URL:      d.URL,
							Platform: d.Platform,
							Headers:  d.Headers,
						})
					}
					continue
				}
				parsed, items, _, err := a.resolver.Resolve(ctx, line, linePwd, cookies)
				if err != nil {
					failCount++
					lastErr = err
					a.store.AddLog("WARN", "resolve", fmt.Sprintf("批量解析第 %d 行失败：%v", li+1, err))
					continue
				}
				okCount++
				if parsed != nil && parsed.Platform != "" {
					lastPlat = parsed.Platform
				}
				allItems = append(allItems, items...)
			}
			a.mu.Lock()
			a.resolveBusy = false
			if len(allItems) == 0 {
				if lastErr != nil {
					a.resolveErr = lastErr.Error()
				} else {
					a.resolveErr = "批量解析未获得有效条目"
				}
				a.resolveNotice = ""
			} else {
				a.resolvedItems = allItems
				plat := fmt.Sprintf("批量 (%d)", okCount)
				if okCount == 1 && lastPlat != "" {
					plat = lastPlat
				}
				a.resolvedSource = plat
				if failCount > 0 {
					a.resolveNotice = fmt.Sprintf("批量解析完成：成功 %d 条，失败 %d 条，共 %d 项", okCount, failCount, len(allItems))
				} else {
					a.resolveNotice = fmt.Sprintf("批量解析完成：%d 条链接，共 %d 项", okCount, len(allItems))
				}
				title := allItems[0].Name
				if title == "" {
					title = text
				}
				a.store.RecordHistory(text, pwd, title, plat)
				a.store.AddLog("INFO", "resolve", a.resolveNotice)
			}
			a.mu.Unlock()
			a.invalidate()
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		// 1. 优先由已安装的 JS CloudProvider 网盘插件解析（命中后不再悄悄回落内置代码，便于实测核验每个插件）
		if pItems, pLabel, handled, perr := a.resolveShareViaPlugin(ctx, text, pwd); handled {
			a.mu.Lock()
			a.resolveBusy = false
			if perr != nil {
				a.resolveErr = fmt.Sprintf("[%s] %s", pLabel, cleanUserError(perr))
				a.resolveNotice = ""
				a.store.AddLog("WARN", "resolve", fmt.Sprintf("插件解析失败 [%s]：%v", pLabel, perr))
			} else if len(pItems) == 0 {
				a.resolveErr = fmt.Sprintf("[%s] 未解析到有效文件条目", pLabel)
				a.resolveNotice = ""
			} else {
				a.resolvedItems = pItems
				a.resolvedSource = pLabel
				a.resolveNotice = fmt.Sprintf("由插件「%s」解析完成，共 %d 项", pLabel, len(pItems))
				a.store.RecordHistory(text, pwd, pItems[0].Name, pLabel)
				a.store.AddLog("INFO", "resolve", a.resolveNotice)
			}
			a.mu.Unlock()
			a.invalidate()
			return
		}

		// 1b. 优先尝试 moejs 通用链接解析插件
		if descs, pluginName, err := a.plugins.Parse(ctx, text); err == nil && len(descs) > 0 {
			items := make([]parser.ResolvedItem, 0, len(descs))
			for i, d := range descs {
				fn := d.FileName
				if fn == "" {
					fn = parser.GuessFileName(d.URL)
				}
				items = append(items, parser.ResolvedItem{
					ID:       fmt.Sprintf("plugin-%d", i),
					Name:     fn,
					Size:     d.Size,
					URL:      d.URL,
					Platform: d.Platform,
					Headers:  d.Headers,
				})
			}
			a.store.RecordHistory(text, pwd, items[0].Name, pluginName)
			a.store.AddLog("INFO", "resolve", fmt.Sprintf("插件「%s」解析成功：%d 项", pluginName, len(items)))
			a.mu.Lock()
			a.resolveBusy = false
			a.resolvedItems = items
			a.resolvedSource = pluginName
			a.resolveNotice = fmt.Sprintf("由插件「%s」解析完成，共 %d 项", pluginName, len(items))
			a.mu.Unlock()
			a.invalidate()
			return
		}

		// 2. 内置纯 Go 解析器（12 网盘 + 7 视频平台 + GitHub 仓库树/Release + 直链/磁力）
		a.resolver.GitHubMirrorPrefix = a.store.Settings().GitHubMirrorPrefix
		cookies := a.store.AllSecrets()
		parsed, items, notice, err := a.resolver.Resolve(ctx, text, pwd, cookies)
		a.mu.Lock()
		a.resolveBusy = false
		if err != nil {
			a.resolveErr = cleanUserError(err)
			a.resolveNotice = ""
			a.store.AddLog("WARN", "resolve", "解析失败："+err.Error())
			if a.analytics != nil {
				src := "unknown"
				if parsed != nil && parsed.Platform != "" {
					src = parsed.Platform
				}
				a.analytics.Track("resolve_fail", map[string]any{"source": src, "error": "other"})
			}
		} else {
			a.resolvedItems = items
			plat := "链接"
			if parsed != nil {
				plat = parsed.Platform
			}
			a.resolvedSource = plat
			a.resolveNotice = notice
			if a.analytics != nil {
				a.analytics.Track("resolve_success", map[string]any{"source": plat})
			}
			title := text
			if len(items) > 0 && items[0].Name != "" {
				title = items[0].Name
			}
			a.store.RecordHistory(text, pwd, title, plat)
			a.store.AddLog("INFO", "resolve", fmt.Sprintf("解析成功：%s (%d 项)", plat, len(items)))
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

// renderResolveTab 1:1 复刻 DesktopResolveTab.kt 全部布局与交互。
func (a *App) renderResolveTab(c *ui.Context, p Palette, cfg store.Settings) {
	history := a.store.History()
	favs := a.store.Favorites()

	w, h := c.Size()
	pad := float32(30)
	if w < 980 {
		pad = 18
	}
	ui.Scroll(c.Key("res-scroll")).Fill().Padding(24, pad).Children(func() {
		ui.Column(c).FillWidth().Gap(22).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Text(c, "链接解析").FontSize(26).Bold().TextColor(p.OnSurface)
				ui.Box(c).Grow(1)
				monitor := cfg.ClipboardMonitor
				ui.Text(c, "监听剪贴板").FontSize(13).TextColor(p.OnSurfaceVariant)
				if CompactSwitch(c, p, "res-clip-toggle", &monitor, "监听剪贴板") {
					_ = a.store.UpdateSettings(func(st *store.Settings) { st.ClipboardMonitor = monitor })
				}
				if desktopButton(c.Key("res-newdl"), p, deskPlus, "新建任务", false).Tooltip("打开种子或新建下载").Clicked() {
					a.showNewDownload = true
				}
			})
			if h < 610 || w < 720 {
				ui.Row(c).Gap(8).Wrap().Children(func() {
					if OutlinedBtn(c.Key("res-bm"), p, "书签").Padding(5, 10).Clicked() {
						a.showBookmarks = true
					}
					if OutlinedBtn(c.Key("res-ann"), p, "公告").Padding(5, 10).Clicked() {
						a.showAnnouncements = true
						if len(a.announcements) == 0 {
							a.fetchAnnouncementsLocked()
						}
					}
					if OutlinedBtn(c.Key("res-com"), p, "社区").Padding(5, 10).Clicked() {
						a.showCommunity = true
						if len(a.communityPosts) == 0 {
							a.fetchCommunityPostsLocked()
						}
					}
				})
			}
			if cfg.CustomHomeLayoutEnabled {
				a.renderWorkbenchLayout(c, p, ResolveYunUIHomeLayout(cfg), false)
			}
			resolveCard := ui.Column(c).FillWidth().Padding(p.ScaledSpace(20)).Gap(p.ScaledSpace(14))
			p.ApplyCardChrome(resolveCard).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Icon(c, IconLink).Size(19, 19).TextColor(p.Primary)
					ui.Text(c, "分享链接或口令").FontSize(15).Bold().TextColor(p.OnSurface)
					ui.Box(c).Grow(1)
					ui.Text(c, "每行一个链接，支持批量解析").FontSize(12).TextColor(p.OnSurfaceVariant)
				})
				urlArea := ui.TextArea(c.Key("res-url-in"), &a.rawInput).Placeholder("粘贴网盘分享、视频链接、GitHub 地址或下载直链…").Height(116).FillWidth().Background(p.Surface).Radius(9).FontSize(14)
				if urlArea.Changed() || resolveLastAutoRawMap[a] != a.rawInput {
					resolveLastAutoRawMap[a] = a.rawInput
					if detected := parser.Detect(a.rawInput); detected != nil && detected.Password != "" {
						a.passcode = detected.Password
					}
				}
				if urlArea.Submitted() || urlArea.Shortcut(ui.Ctrl, ui.KeyEnter) {
					a.startResolveLocked("")
				}
				if lbSess, lbDecision := a.ensureLinkBoxSessionLocked(a.rawInput); lbDecision == linkbox.RouteDirectFastPath || lbSess == nil || len(lbSess.Items) < 2 {
					if batchPreview := parser.DetectAll(a.rawInput); len(batchPreview) >= 2 {
						shareCnt, directCnt, withPwd := 0, 0, 0
						for _, it := range batchPreview {
							if it.Kind == parser.KindShare {
								shareCnt++
							} else {
								directCnt++
							}
							if it.Password != "" {
								withPwd++
							}
						}
						summaryTxt := fmt.Sprintf("已识别 %d 条混合链接（已去重 · 网盘分享 %d · 直链/视频/磁力 %d · 已配码 %d）", len(batchPreview), shareCnt, directCnt, withPwd)
						ui.Row(c.Key("res-batch-bar")).FillWidth().Padding(8, 12).Gap(8).Radius(9).Background(p.PrimaryContainer).AlignItems(ui.Center).Children(func() {
							ui.Text(c, summaryTxt).FontSize(12).Bold().TextColor(p.OnPrimaryContainer).Grow(1)
							if OutlinedBtn(c.Key("res-batch-go"), p, fmt.Sprintf("批量解析 (%d)", len(batchPreview))).Padding(4, 10).Disabled(a.resolveBusy).Clicked() {
								a.startResolveLocked("")
							}
						})
					}
				}
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
					if ui.TextInput(c.Key("res-pwd-in"), &a.passcode).Placeholder("提取码（自动识别）").Width(166).Submitted() {
						a.startResolveLocked("")
					}
					if OutlinedBtn(c.Key("res-import-txt"), p, "导入 TXT 链接列表").Padding(5, 10).Disabled(a.resolveBusy).Clicked() {
						a.importBatchTxtDialogLocked()
					}
					if strings.TrimSpace(a.rawInput) != "" && OutlinedBtn(c.Key("res-clear"), p, "清空").Clicked() {
						a.rawInput = ""
						resolveLastAutoRawMap[a] = ""
						a.passcode = ""
						a.resolveErr = ""
						a.resolveNotice = ""
						a.resolvedItems = nil
						a.selectedResIDs = map[string]bool{}
					}
					if strings.TrimSpace(a.rawInput) != "" {
						fav := a.store.IsFavorite(a.rawInput)
						lbl := "收藏"
						if fav {
							lbl = "已收藏 ★"
						}
						if OutlinedBtn(c.Key("res-fav"), p, lbl).Padding(5, 10).Clicked() {
							favTitle := a.resolvedSource
							if len(a.resolvedItems) > 0 && strings.TrimSpace(a.resolvedItems[0].Name) != "" {
								favTitle = a.resolvedItems[0].Name
							}
							added := a.store.ToggleFavorite(a.rawInput, a.passcode, favTitle, a.resolvedSource)
							if added {
								a.setToastLocked("已加入收藏夹")
							} else {
								a.setToastLocked("已取消收藏")
							}
						}
					}
					if len(a.resolvedItems) > 0 {
						if OutlinedBtn(c.Key("res-back-hist"), p, "历史 / 收藏").Padding(5, 10).Clicked() {
							a.resolvedItems = nil
							a.selectedResIDs = map[string]bool{}
							a.resolveNotice = ""
							a.resolveErr = ""
						}
					}

					ui.Box(c).Grow(1)
					blank := strings.TrimSpace(a.rawInput) == ""
					if desktopButton(c.Key("res-paste"), p, deskPaste, "粘贴并解析", blank).Disabled(a.resolveBusy).Clicked() {
						clip := strings.TrimSpace(mygo.Clipboard.ReadText())
						if clip == "" {
							a.setToastLocked("剪贴板为空")
						} else {
							a.rawInput = clip
							resolveLastAutoRawMap[a] = clip
							if detected := parser.Detect(clip); detected != nil && detected.Password != "" {
								a.passcode = detected.Password
							} else {
								a.passcode = ""
							}
							a.startResolveLocked(clip)
						}
					}
					if !blank && desktopButton(c.Key("res-submit"), p, IconLink, "开始解析", true).Tooltip("Ctrl+Enter").Disabled(a.resolveBusy).Clicked() {
						a.startResolveLocked("")
					}
				})
			})
			if lbSess, lbDecision := a.ensureLinkBoxSessionLocked(a.rawInput); lbDecision == linkbox.RouteLinkBoxStaging && lbSess != nil && len(lbSess.Items) >= 2 {
				a.renderLinkBoxStagingTray(c, p, lbSess)
			}
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				var loggedNames []string
				for _, k := range AllDriveKinds {
					if _, logged := a.store.PrimaryAccount(k.Key); logged {
						loggedNames = append(loggedNames, k.DisplayName)
					}
				}
				summary := "暂未登录网盘账号"
				if len(loggedNames) > 0 {
					summary = fmt.Sprintf("已登录 %d 个平台（%s）", len(loggedNames), strings.Join(loggedNames, "、"))
				}
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, IconCloud).Size(17, 17).TextColor(p.OnSurfaceVariant)
					ui.Text(c, "平台账号").FontSize(14).Bold().TextColor(p.OnSurface)
					ui.Text(c, summary).FontSize(12).TextColor(p.OnSurfaceVariant).Grow(1).MaxLines(1).TooltipTruncated()
					label := fmt.Sprintf("查看全部平台 (%d)", len(AllDriveKinds))
					if a.desktopSources {
						label = "收起平台"
					}
					if OutlinedBtn(c.Key("res-sources"), p, label).Padding(6, 12).Clicked() {
						a.desktopSources = !a.desktopSources
					}
				})
				if a.desktopSources {
					ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
						for _, k := range AllDriveKinds {
							kind := k
							_, logged := a.store.PrimaryAccount(kind.Key)
							bg := p.SurfaceContainer
							fg := p.OnSurfaceVariant
							if logged {
								bg = p.PrimaryContainer
								fg = p.OnPrimaryContainer
							}
							chip := ui.ButtonBase(c.Key("plat-"+kind.Key)).Padding(7, 11).Radius(7).Background(bg).Children(func() {
								ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
									StatusDot(c, p, logged)
									ui.Text(c, kind.DisplayName).FontSize(13).TextColor(fg)
								})
							})
							if chip.Clicked() {
								a.openAccountDialogLocked(kind.Key)
							}
						}
					})

				}
				// 主页固定书签快捷网格（1:1 对齐 Android ResolveScreen homePinned）
				var pinned []store.Bookmark
				for _, bm := range a.store.Bookmarks() {
					if bm.HomePinned {
						pinned = append(pinned, bm)
					}
				}
				if len(pinned) > 0 {
					HDivider(c, p)
					ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
						ui.Text(c, "快捷书签：").FontSize(11).TextColor(p.OnSurfaceVariant)
						for pi, bm := range pinned {
							item := bm
							lbl := item.HomeLabel
							if lbl == "" {
								lbl = item.Title
							}
							if runes := []rune(lbl); len(runes) > 12 {
								lbl = string(runes[:12]) + "…"
							}
							if FilterChip(c.Key(fmt.Sprintf("pinbm-%d", pi)), p, "★ "+lbl, false).Clicked() {
								a.rawInput = item.Link
								a.passcode = item.Password
								a.startResolveLocked(item.Link)
							}
						}
					})
				}
			})

			if a.resolveBusy {
				ui.Progress(c, -1).Label("解析中")
			}
			if a.resolveNotice != "" {
				ui.Text(c, a.resolveNotice).FontSize(12).TextColor(p.Primary)
			}
			if a.resolveErr != "" {
				ui.Box(c).FillWidth().Padding(10, 14).Radius(12).Background(p.ErrorContainer).Children(func() {
					if isGitHubTokenPromptError(a.resolveErr) {
						ui.Column(c).FillWidth().Gap(8).Children(func() {
							ui.Text(c, a.resolveErr).FontSize(12).TextColor(p.OnErrorContainer)
							ui.Row(c).Gap(8).Children(func() {
								if OutlinedBtn(c.Key("res-gh-token"), p, "配置 GitHub 令牌").Clicked() {
									a.openAccountDialogLocked("github")
									a.accMode = 0
								}
							})
						})
					} else {
						ui.Text(c, a.resolveErr).FontSize(12).TextColor(p.OnErrorContainer)
					}
				})
			}

			// 结果区域 / 空态与历史收藏夹（1:1 对齐 DesktopResolveTab.kt L458-560）
			if len(a.resolvedItems) == 0 {
				if len(history) == 0 && len(favs) == 0 {
					HDivider(c, p)
					emptyPanel(c, p, IconHistory, "暂无解析记录", "解析过的链接会保存在这里，常用链接可以加入收藏。", "", nil)
				} else {
					CardSurface(c, p, 14, func() {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							SlidingTabBar(c, p, resolveHistMatchKey{}, []SlidingTabItem{
								{Key: "hist-t0", Label: "最近解析", Count: len(history), HasCount: true, Active: a.historyTab == 0, OnSelect: func() {
									a.historyTab = 0
								}},
								{Key: "hist-t1", Label: "收藏夹", Count: len(favs), HasCount: true, Active: a.historyTab == 1, OnSelect: func() {
									a.historyTab = 1
								}},
							})
							ui.Box(c).Grow(1)
							if a.historyTab == 0 && len(history) > 0 {
								if OutlinedBtn(c.Key("hist-clr"), p, "清空历史").Clicked() {
									a.store.ClearHistory()
									a.setToastLocked("已清空解析历史")
								}
							}
						})
						HDivider(c, p)
						a.driveResolveHistMotionLocked(c)
						ui.Column(c.Key("resolve-hist-stage")).FillWidth().Gap(6).Clip().AttachMotion("resolve-hist").Children(func() {
							list := history
							if a.historyTab == 1 {
								list = favs
							}
							if len(list) == 0 {
								msg := "暂无解析历史，粘贴链接解析后会自动记录。"
								if a.historyTab == 1 {
									msg = "暂无收藏记录，解析链接后点击右上角「收藏」即可保存。"
								}
								ui.Text(c, msg).FontSize(12).TextColor(p.OnSurfaceVariant)
							} else {
								for i, r := range list {
									rec := r
									isFav := a.store.IsFavorite(rec.Input)
									ui.Row(c.Key(fmt.Sprintf("hrow-%d", i))).FillWidth().Padding(8, 8).Gap(10).Radius(8).
										HoverBackground(p.SurfaceContainer).AlignItems(ui.Center).Children(func() {
										if rec.PlatformLabel != "" {
											DesktopPill(c, p, rec.PlatformLabel)
										}
										ui.Column(c).Grow(1).Gap(2).Children(func() {
											title := rec.Title
											if title == "" {
												title = rec.Input
											}
											ui.Text(c, title).FontSize(13).Bold().TextColor(p.OnSurface)
											sub := rec.Input
											if rec.Passcode != "" {
												sub += "  [提取码: " + rec.Passcode + "]"
											}
											ui.Text(c, sub).FontSize(11).TextColor(p.OnSurfaceVariant)
										})
										star := "☆"
										if isFav {
											star = "★"
										}
										if OutlinedBtn(c.Key(fmt.Sprintf("hfav-%d", i)), p, star).Clicked() {
											added := a.store.ToggleFavorite(rec.Input, rec.Passcode, rec.Title, rec.PlatformLabel)
											if added {
												a.setToastLocked("已加入收藏夹")
											} else {
												a.setToastLocked("已取消收藏")
											}
										}
										if TonalButton(c.Key(fmt.Sprintf("hgo-%d", i)), p, "解析").Clicked() {
											a.rawInput = rec.Input
											a.passcode = rec.Passcode
											a.startResolveLocked(rec.Input)
										}
										if a.historyTab == 0 {
											if OutlinedBtn(c.Key(fmt.Sprintf("hdel-%d", i)), p, "移除").Clicked() {
												a.store.RemoveHistory(rec.ID)
											}
										}
									})
								}
							}
						})
					})
				}
			} else {
				// 解析结果列表卡片（含搜索过滤、多选批量下载与导出直链）
				CardSurface(c, p, 14, func() {
					var selectedItems []parser.ResolvedItem
					for idx, it := range a.resolvedItems {
						if isDownloadableResolvedItem(it) && a.selectedResIDs[resItemSelectKey(idx, it)] {
							selectedItems = append(selectedItems, it)
						}
					}
					selCount := len(selectedItems)

					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
						DesktopPill(c, p, a.resolvedSource)
						ui.Textf(c, "共 %d 项（已选 %d）", len(a.resolvedItems), selCount).FontSize(13).Bold().TextColor(p.OnSurface)
						renderFileSortChips(c, p, "res-sort", &a.resolveSort)
						ui.Box(c).Grow(1)
						ui.TextInput(c.Key("res-filter"), &a.resolveFilter).Placeholder("筛选结果文件名…").Width(180)
						if OutlinedBtn(c.Key("res-sel-all"), p, "全选").Clicked() {
							q := strings.ToLower(strings.TrimSpace(a.resolveFilter))
							for idx, it := range a.resolvedItems {
								if !isDownloadableResolvedItem(it) {
									continue
								}
								if q != "" && !strings.Contains(strings.ToLower(it.Name), q) {
									continue
								}
								a.selectedResIDs[resItemSelectKey(idx, it)] = true
							}
						}
						if OutlinedBtn(c.Key("res-sel-none"), p, "取消全选").Disabled(selCount == 0).Clicked() {
							a.selectedResIDs = map[string]bool{}
						}
						if PrimaryBtn(c.Key("res-dl-sel"), p, fmt.Sprintf("下载所选 (%d)", selCount)).Disabled(selCount == 0).Clicked() {
							a.enqueueItemsAsyncLocked(selectedItems, true, nil)
						}
						if OutlinedBtn(c.Key("res-exp-sel"), p, "导出所选直链").Disabled(selCount == 0).Clicked() {
							list := append([]parser.ResolvedItem(nil), selectedItems...)
							var needResolve int
							for _, it := range list {
								if strings.TrimSpace(it.URL) == "" {
									needResolve++
								}
							}
							if needResolve == 0 {
								urls := make([]string, 0, len(list))
								for _, it := range list {
									urls = append(urls, it.URL)
								}
								mygo.Clipboard.WriteText(strings.Join(urls, "\n"))
								a.setToastLocked(fmt.Sprintf("已导出 %d 条直链到剪贴板", len(urls)))
							} else {
								a.setToastLocked(fmt.Sprintf("正在批量获取 %d 条直链…", len(list)))
								go func() {
									var urls []string
									var fail int
									for _, it := range list {
										if strings.TrimSpace(it.URL) != "" {
											urls = append(urls, it.URL)
											continue
										}
										_, sec, _ := a.store.AccountSecret(it.Platform)
										ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
										dl, _, err := a.resolver.ResolveDownloadLink(ctx, sec, it)
										cancel()
										if err != nil || strings.TrimSpace(dl) == "" {
											fail++
										} else {
											urls = append(urls, dl)
										}
									}
									a.mu.Lock()
									if len(urls) > 0 {
										mygo.Clipboard.WriteText(strings.Join(urls, "\n"))
										if fail > 0 {
											a.setToastLocked(fmt.Sprintf("已导出 %d 条直链（%d 条获取失败）", len(urls), fail))
										} else {
											a.setToastLocked(fmt.Sprintf("已导出 %d 条直链到剪贴板", len(urls)))
										}
									} else {
										a.setToastLocked("导出直链失败，请先确认网盘账号已登录")
									}
									a.mu.Unlock()
									a.invalidate()
								}()
							}
						}
						if TonalButton(c.Key("res-dl-all"), p, "下载全部").Clicked() {
							a.enqueueItemsAsyncLocked(a.resolvedItems, true, nil)
						}
					})
					HDivider(c, p)
					if len(a.resolveCrumbs) > 0 {
						ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
							if OutlinedBtn(c.Key("res-crumb-back"), p, "返回上一级").Disabled(a.resolveBusy).Clicked() {
								last := a.resolveCrumbs[len(a.resolveCrumbs)-1]
								a.resolveCrumbs = a.resolveCrumbs[:len(a.resolveCrumbs)-1]
								a.resolvedItems = last.PrevItems
								a.selectedResIDs = map[string]bool{}
								a.resolveFilter = ""
								a.resolveErr = ""
							}
							if FilterChip(c.Key("res-crumb-root"), p, "根目录", false).Clicked() {
								a.resolvedItems = a.resolveCrumbs[0].PrevItems
								a.resolveCrumbs = nil
								a.selectedResIDs = map[string]bool{}
								a.resolveFilter = ""
								a.resolveErr = ""
							}
							for ci, cr := range a.resolveCrumbs {
								cIdx := ci
								crumb := cr
								ui.Text(c, "/").FontSize(12).TextColor(p.OnSurfaceVariant)
								isLast := cIdx == len(a.resolveCrumbs)-1
								if FilterChip(c.Key(fmt.Sprintf("res-crumb-%d", cIdx)), p, crumb.Name, isLast).Clicked() && !isLast {
									a.resolvedItems = a.resolveCrumbs[cIdx+1].PrevItems
									a.resolveCrumbs = a.resolveCrumbs[:cIdx+1]
									a.selectedResIDs = map[string]bool{}
									a.resolveFilter = ""
									a.resolveErr = ""
								}
							}
						})
					}
					q := strings.ToLower(strings.TrimSpace(a.resolveFilter))
					sortedOrder := SortedResolvedIndices(a.resolvedItems, a.resolveSort)
					for _, origIdx := range sortedOrder {
						idx := origIdx
						item := a.resolvedItems[idx]
						if q != "" && !strings.Contains(strings.ToLower(item.Name), q) {
							continue
						}
						selKey := resItemSelectKey(idx, item)
						downloadable := isDownloadableResolvedItem(item)
						checked := downloadable && a.selectedResIDs[selKey]
						resRow := ui.Row(c.Key(fmt.Sprintf("ritem-%d", idx))).FillWidth().Padding(8, 6).Gap(10).AlignItems(ui.Center).Wrap().Radius(10).Background(p.Surface).Border(1, p.OutlineVariant).HoverBackground(p.SurfaceContainerLow).Children(func() {
							if downloadable {
								if ui.Checkbox(c.Key(fmt.Sprintf("rchk-%d", idx)), &checked, "").Changed() {
									if checked {
										a.selectedResIDs[selKey] = true
									} else {
										delete(a.selectedResIDs, selKey)
									}
								}
							}
							FileIconBadge(c, p, item.Name, item.IsDir, 32, 18)
							infoCol := ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, item.Name).FontSize(13).Bold().TextColor(p.OnSurface).MaxLines(1).TooltipTruncated()
								if item.IsDir {
									ui.Textf(c, "文件夹 · 来源：%s（点击进入）", item.Platform).FontSize(11).TextColor(p.OnSurfaceVariant)
								} else {
									ui.Textf(c, "大小：%s · 来源：%s", FormatBytes(item.Size), item.Platform).FontSize(11).TextColor(p.OnSurfaceVariant)
								}
							})
							if item.IsDir && infoCol.Clicked() {
								a.enterResolveDirLocked(item)
							}
							if item.IsDir {
								if OutlinedBtn(c.Key(fmt.Sprintf("ropen-%d", idx)), p, "进入目录").Disabled(a.resolveBusy).Clicked() {
									a.enterResolveDirLocked(item)
								}
							} else {
								ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
									if isPreviewableImage(item.Name) {
										if OutlinedBtn(c.Key(fmt.Sprintf("rprev-%d", idx)), p, "预览").Clicked() {
											a.openMediaPreviewLocked(item)
										}
									}
									if PrimaryBtn(c.Key(fmt.Sprintf("rdl-%d", idx)), p, "下载").Clicked() {
										a.resolveAndEnqueueLocked(item, true, nil)
									}
									if item.ShareID != "" {
										if OutlinedBtn(c.Key(fmt.Sprintf("rsave-%d", idx)), p, "转存").Clicked() {
											itCopy := item
											go func() {
												_, sec, _ := a.store.AccountSecret(itCopy.Platform)
												ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
												defer cancel()
												err := a.resolver.SaveShareToDrive(ctx, itCopy.Platform, sec, itCopy, "")
												a.mu.Lock()
												if err != nil {
													a.setToastLocked("转存失败：" + err.Error())
												} else {
													a.setToastLocked("已转存到个人网盘根目录：" + itCopy.Name)
												}
												a.mu.Unlock()
												a.invalidate()
											}()
										}
									}
									if item.URL != "" || (item.Platform != "" && item.ID != "") {
										urlLbl := "直链"
										if item.URL == "" {
											urlLbl = "复制直链"
										}
										onResolved := func(updated parser.ResolvedItem) {
											if idx >= 0 && idx < len(a.resolvedItems) {
												a.resolvedItems[idx].URL = updated.URL
												if len(updated.Headers) > 0 {
													a.resolvedItems[idx].Headers = updated.Headers
												}
											}
										}
										if OutlinedBtn(c.Key(fmt.Sprintf("rcopy-%d", idx)), p, urlLbl).Clicked() {
											a.copyResolvedItemExportLocked(item, exportFormatURL, cfg.GlobalThreads, onResolved)
										}
										if OutlinedBtn(c.Key(fmt.Sprintf("rcurl-%d", idx)), p, "curl").Clicked() {
											a.copyResolvedItemExportLocked(item, exportFormatCurl, cfg.GlobalThreads, onResolved)
										}
										if OutlinedBtn(c.Key(fmt.Sprintf("raria-%d", idx)), p, "aria2").Clicked() {
											a.copyResolvedItemExportLocked(item, exportFormatAria2, cfg.GlobalThreads, onResolved)
										}
									}
								})
							}
						})
						itMenuCopy := item
						resRow.ContextMenu(func(m *ui.Menu) {
							if itMenuCopy.IsDir {
								m.Item("进入目录").OnClick(func() {
									a.mu.Lock()
									a.enterResolveDirLocked(itMenuCopy)
									a.mu.Unlock()
									a.invalidate()
								})
							} else {
								m.Item("高速下载").Trailing(FormatBytes(itMenuCopy.Size)).OnClick(func() {
									a.mu.Lock()
									a.resolveAndEnqueueLocked(itMenuCopy, true, nil)
									a.mu.Unlock()
									a.invalidate()
								})
								m.Item("改名下载…").OnClick(func() {
									a.mu.Lock()
									a.openPreDownloadRenameLocked(itMenuCopy)
									a.mu.Unlock()
									a.invalidate()
								})
								if isPreviewableImage(itMenuCopy.Name) {
									m.Item("在线预览").OnClick(func() {
										a.mu.Lock()
										a.openMediaPreviewLocked(itMenuCopy)
										a.mu.Unlock()
										a.invalidate()
									})
								}
								if itMenuCopy.ShareID != "" {
									m.Item("转存到我的网盘").OnClick(func() {
										go func() {
											_, sec, _ := a.store.AccountSecret(itMenuCopy.Platform)
											ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
											defer cancel()
											err := a.resolver.SaveShareToDrive(ctx, itMenuCopy.Platform, sec, itMenuCopy, "")
											a.mu.Lock()
											if err != nil {
												a.setToastLocked("转存失败：" + err.Error())
											} else {
												a.setToastLocked("已转存到个人网盘根目录：" + itMenuCopy.Name)
											}
											a.mu.Unlock()
											a.invalidate()
										}()
									})
								}
							}
							m.Separator()
							m.Item("复制文件名").OnClick(func() {
								mygo.Clipboard.WriteText(itMenuCopy.Name)
								a.mu.Lock()
								a.setToastLocked("已复制文件名：" + itMenuCopy.Name)
								a.mu.Unlock()
								a.invalidate()
							})
						})
					}
				})
			}
		})
	})
}

func isGitHubTokenPromptError(msg string) bool {
	low := strings.ToLower(msg)
	if !strings.Contains(low, "github") {
		return false
	}
	return strings.Contains(msg, "限额") ||
		strings.Contains(msg, "限流") ||
		strings.Contains(low, "token") ||
		strings.Contains(msg, "令牌") ||
		strings.Contains(low, "403") ||
		strings.Contains(low, "429")
}
