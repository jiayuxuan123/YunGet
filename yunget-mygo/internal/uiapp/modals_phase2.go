package uiapp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/community"
	"github.com/jiayuxuan123/yunget-mygo/internal/diagnostics"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

func (a *App) fetchAnnouncementsLocked() {
	if a.announceBusy {
		return
	}
	a.announceBusy = true
	a.announceErr = ""
	cfg := a.store.Settings()
	cachePath := filepath.Join(a.store.DataDir(), "announcements_cache.json")
	cl := a.sharedHTTPClientLocked(12 * time.Second)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		items, src, err := community.FetchAnnouncementsWithClient(ctx, cl, cfg.GitHubMirrorPrefix, cachePath)
		a.mu.Lock()
		a.announceBusy = false
		if err != nil {
			a.announceErr = err.Error()
		} else {
			a.announcements = items
			a.announceSource = src
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) fetchCommunityPostsLocked() {
	if a.communityBusy {
		return
	}
	a.communityBusy = true
	a.communityErr = ""
	cl := a.sharedHTTPClientLocked(12 * time.Second)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		posts, err := community.FetchRecentPostsWithClient(ctx, cl)
		a.mu.Lock()
		a.communityBusy = false
		if err != nil {
			a.communityErr = err.Error()
		} else {
			a.communityPosts = posts
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) fetchMarketSourceLocked(src plugin.PluginSource) {
	if a.marketBusy || a.pluginRepo == nil {
		return
	}
	a.marketBusy = true
	a.marketStatus = "正在拉取「" + src.Name + "」插件索引…"
	mirror := a.store.Settings().GitHubMirrorPrefix
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		idx, route, err := a.pluginRepo.FetchSourceIndex(ctx, src, mirror)
		a.mu.Lock()
		a.marketBusy = false
		if err != nil {
			a.marketStatus = "拉取失败：" + err.Error()
		} else {
			a.marketIndexes[src.ID] = idx
			a.marketStatus = fmt.Sprintf("「%s」已更新：%d 个插件（通道：%s）", src.Name, len(idx.Plugins), route)
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

// installRemoteOfficialModpackLocked 通过内置国内 CF Edge 镜像（自动回退公共国内镜像与 GitHub 直连）
// 一键下载官方 .ygpack 整合包，校验 Ed25519 签名与全部 SHA-256 后批量安装并热加载。
func (a *App) installRemoteOfficialModpackLocked(packFile, title, globalMirror string, onSuccess func()) {
	if a.marketBusy || a.pluginRepo == nil || a.store == nil {
		return
	}
	a.marketBusy = true
	a.marketStatus = "正在从国内镜像下载「" + title + "」…"
	rawURL := "https://raw.githubusercontent.com/jiayuxuan123/YunGet-Plugins/main/packs/" + strings.TrimLeft(packFile, "/")
	cands := plugin.MirrorCandidates(rawURL, globalMirror, "")
	destDir := filepath.Join(a.store.DataDir(), "modpacks")
	destPath := filepath.Join(destDir, filepath.Base(packFile))
	cl := a.sharedHTTPClientLocked(25 * time.Second)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		var payload []byte
		var usedRoute plugin.MirrorRoute
		var lastErr error
		for _, cand := range cands {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, cand.URL, nil)
			if err != nil {
				lastErr = err
				continue
			}
			req.Header.Set("User-Agent", "YunGet/3.0")
			resp, err := cl.Do(req)
			if err != nil {
				lastErr = err
				continue
			}
			data, rerr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
			resp.Body.Close()
			if rerr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 || len(data) < 64 {
				if rerr != nil {
					lastErr = rerr
				} else {
					lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
				}
				continue
			}
			payload = data
			usedRoute = cand.Route
			break
		}
		if len(payload) == 0 {
			a.mu.Lock()
			a.marketBusy = false
			if lastErr != nil {
				a.marketStatus = "下载整合包失败：" + lastErr.Error()
			} else {
				a.marketStatus = "下载整合包失败：全部镜像通道不可达"
			}
			a.setToastLocked(a.marketStatus)
			a.mu.Unlock()
			a.invalidate()
			return
		}
		_ = os.MkdirAll(destDir, 0o755)
		if err := os.WriteFile(destPath, payload, 0o644); err != nil {
			a.mu.Lock()
			a.marketBusy = false
			a.marketStatus = "保存整合包失败：" + err.Error()
			a.setToastLocked(a.marketStatus)
			a.mu.Unlock()
			a.invalidate()
			return
		}
		a.mu.Lock()
		a.modpackPathInput = destPath
		ok := a.importModpackLocked(destPath)
		a.marketBusy = false
		if ok {
			a.marketStatus = fmt.Sprintf("「%s」已完成（通道：%s）· %s", title, usedRoute, a.modpackStatusText)
			a.pluginMarketSubTab = 1
			a.setToastLocked("已一键安装并启用「" + title + "」")
			if onSuccess != nil {
				onSuccess()
			}
		} else {
			a.marketStatus = fmt.Sprintf("「%s」导入失败（通道：%s）· %s", title, usedRoute, a.modpackStatusText)
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) batchInstallMarketPluginsLocked(src plugin.PluginSource, items []plugin.MarketPlugin, globalMirror string) {
	if a.marketBusy || a.pluginRepo == nil || len(items) == 0 {
		return
	}
	a.marketBusy = true
	a.marketProgressDone = 0
	a.marketProgressTotal = len(items)
	a.marketStatus = fmt.Sprintf("正在批量校验并安装 0/%d …", len(items))
	a.setToastLocked(a.marketStatus)
	sm := src.MirrorPrefix
	tl := src.TrustLevel
	go func() {
		okCount := 0
		failCount := 0
		var lastErr string
		for idx, pl := range items {
			latest := pl.Latest()
			if latest == nil {
				continue
			}
			a.mu.Lock()
			a.marketProgressDone = idx
			a.marketStatus = fmt.Sprintf("正在批量校验并安装 %d/%d：%s…", idx+1, len(items), pl.Name)
			a.mu.Unlock()
			a.invalidate()

			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			_, err := a.pluginRepo.InstallFromMarket(ctx, pl, *latest, globalMirror, sm, tl)
			cancel()
			if err != nil {
				failCount++
				lastErr = pl.Name + ": " + err.Error()
			} else {
				okCount++
			}
		}
		a.mu.Lock()
		a.marketBusy = false
		a.marketProgressDone = len(items)
		a.marketProgressTotal = len(items)
		syncInstalledToModMgr(a.pluginRepo, a.modMgr)
		a.reloadPluginsLocked()
		a.marketSelectedIDs = map[string]bool{}
		if failCount == 0 {
			a.marketStatus = fmt.Sprintf("批量安装完成：成功 %d 个并已热加载至运行态", okCount)
			a.pluginMarketSubTab = 1
		} else {
			a.marketStatus = fmt.Sprintf("批量安装完成：成功 %d 个，失败 %d 个（%s）", okCount, failCount, lastErr)
		}
		a.setToastLocked(a.marketStatus)
		a.mu.Unlock()
		a.invalidate()
	}()
}

var optInPluginCaps = []string{"storage", "account", "strategy", "ui", "webview", "fs", "timer"}

func (a *App) addMarketSourceAndFetchLocked() {
	if a.pluginRepo == nil || strings.TrimSpace(a.marketSrcURLInput) == "" {
		return
	}
	prevLen := len(a.pluginRepo.ListSources())
	if err := a.pluginRepo.AddSource(a.marketSrcNameInput, a.marketSrcURLInput, ""); err != nil {
		a.marketStatus = "添加失败：" + err.Error()
		a.setToastLocked(a.marketStatus)
		return
	}
	a.marketSrcNameInput = ""
	a.marketSrcURLInput = ""
	sources := a.pluginRepo.ListSources()
	if len(sources) > prevLen {
		added := sources[len(sources)-1]
		a.marketStatus = "已添加插件源：" + added.Name
		a.setToastLocked(a.marketStatus)
		a.fetchMarketSourceLocked(added)
		return
	}
	a.marketStatus = "已添加自定义插件源"
	a.setToastLocked(a.marketStatus)
}

func pluginOptInCaps(rec plugin.InstalledRecord, livePerms []string) []string {
	declared := map[string]bool{}
	for _, list := range [][]string{rec.Permissions, rec.ApprovedGrants, livePerms} {
		for _, item := range list {
			declared[strings.TrimSpace(item)] = true
		}
	}
	var out []string
	for _, capName := range optInPluginCaps {
		if declared[capName] {
			out = append(out, capName)
		}
	}
	return out
}

func hasGrant(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func toggleGrant(list []string, target string) ([]string, bool) {
	if hasGrant(list, target) {
		out := make([]string, 0, len(list))
		for _, item := range list {
			if item != target {
				out = append(out, item)
			}
		}
		return out, false
	}
	out := make([]string, 0, len(list)+1)
	out = append(out, list...)
	out = append(out, target)
	return out, true
}

func (a *App) ensurePluginPanelMapsLocked() {
	if a.pluginPanelNodes == nil {
		a.pluginPanelNodes = map[string][]YunIRNode{}
	}
	if a.pluginPanelState == nil {
		a.pluginPanelState = map[string]map[string]string{}
	}
	if a.pluginPanelErr == nil {
		a.pluginPanelErr = map[string]string{}
	}
	if a.pluginPanelBusy == nil {
		a.pluginPanelBusy = map[string]bool{}
	}
}

func pluginPanelCacheKey(pluginID, panelID string) string {
	return pluginID + ":" + panelID
}

func (a *App) clearPluginPanelCacheLocked(pluginID string) {
	a.pluginPanelEpoch++
	prefix := pluginID + ":"
	for k := range a.pluginPanelNodes {
		if k == pluginID || strings.HasPrefix(k, prefix) {
			delete(a.pluginPanelNodes, k)
		}
	}
	for k := range a.pluginPanelErr {
		if k == pluginID || strings.HasPrefix(k, prefix) {
			delete(a.pluginPanelErr, k)
		}
	}
	for k := range a.pluginPanelBusy {
		if k == pluginID || strings.HasPrefix(k, prefix) {
			delete(a.pluginPanelBusy, k)
		}
	}
}

func (a *App) refreshPluginPanelIRAsyncLocked(pluginID, panelID string) {
	if a.plugins == nil {
		return
	}
	a.ensurePluginPanelMapsLocked()
	cacheKey := pluginPanelCacheKey(pluginID, panelID)
	if a.pluginPanelBusy[cacheKey] {
		return
	}
	stStr := a.pluginPanelState[cacheKey]
	stAny := make(map[string]any, len(stStr))
	for k, v := range stStr {
		stAny[k] = v
	}
	a.pluginPanelBusy[cacheKey] = true
	epoch := a.pluginPanelEpoch
	pm := a.plugins
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		raw, err := pm.RenderUiPanel(ctx, pluginID, panelID, stAny)
		var nodes []YunIRNode
		if err == nil {
			nodes, err = DecodeYunIR(string(raw))
		}
		a.mu.Lock()
		if a.pluginPanelEpoch != epoch {
			a.mu.Unlock()
			return
		}
		a.ensurePluginPanelMapsLocked()
		delete(a.pluginPanelBusy, cacheKey)
		if err != nil {
			a.pluginPanelErr[cacheKey] = err.Error()
			delete(a.pluginPanelNodes, cacheKey)
		} else {
			delete(a.pluginPanelErr, cacheKey)
			a.pluginPanelNodes[cacheKey] = nodes
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) renderPluginUIPanelLocked(c *ui.Context, p Palette, pluginID string, panel plugin.UiPanelSpec) {
	a.ensurePluginPanelMapsLocked()
	cacheKey := pluginPanelCacheKey(pluginID, panel.ID)
	if _, hasNodes := a.pluginPanelNodes[cacheKey]; !hasNodes {
		if _, hasErr := a.pluginPanelErr[cacheKey]; !hasErr && !a.pluginPanelBusy[cacheKey] {
			a.refreshPluginPanelIRAsyncLocked(pluginID, panel.ID)
		}
	}
	st := a.pluginPanelState[cacheKey]
	if st == nil {
		st = map[string]string{}
		a.pluginPanelState[cacheKey] = st
	}
	ui.Column(c.Key("plpanel-"+cacheKey)).FillWidth().Padding(10).Gap(8).Radius(10).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
		nodes := a.pluginPanelNodes[cacheKey]
		hasLeadingHeading := len(nodes) > 0 && (strings.EqualFold(nodes[0].Type, "heading") || strings.EqualFold(nodes[0].Type, "title"))
		if !hasLeadingHeading && strings.TrimSpace(panel.Title) != "" {
			ui.Text(c, panel.Title).FontSize(12).Bold().TextColor(p.OnSurface)
		}
		if a.pluginPanelBusy[cacheKey] && len(nodes) == 0 {
			ui.Progress(c, -1).Label("正在加载插件配置面板")
			return
		}
		if errMsg := a.pluginPanelErr[cacheKey]; errMsg != "" {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, errMsg).FontSize(11).TextColor(p.Error).Grow(1)
				if OutlinedBtn(c.Key("plpanel-retry-"+cacheKey), p, "重试").Padding(4, 10).Clicked() {
					delete(a.pluginPanelErr, cacheKey)
					a.refreshPluginPanelIRAsyncLocked(pluginID, panel.ID)
				}
			})
			return
		}
		RenderYunIRSurface(c, p, nodes, st, func(eventID, action string, payload any) {
			if a.plugins == nil || a.pluginPanelBusy[cacheKey] {
				return
			}
			stSnap := make(map[string]string, len(st))
			for k, v := range st {
				stSnap[k] = v
			}
			evPayload := map[string]any{
				"eventId":  eventID,
				"actionId": eventID,
				"fieldId":  eventID,
				"action":   action,
				"payload":  payload,
				"value":    payload,
				"state":    stSnap,
			}
			if b, ok := payload.(bool); ok {
				evPayload["checked"] = b
			}
			a.pluginPanelBusy[cacheKey] = true
			epoch := a.pluginPanelEpoch
			pm := a.plugins
			pid := panel.ID
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_, err := pm.DispatchUiAction(ctx, pluginID, pid, evPayload)
				var raw []byte
				var nextNodes []YunIRNode
				if err == nil {
					raw, err = pm.RenderUiPanel(ctx, pluginID, pid, map[string]any{})
					if err == nil {
						nextNodes, err = DecodeYunIR(string(raw))
					}
				}
				a.mu.Lock()
				if a.pluginPanelEpoch != epoch {
					a.mu.Unlock()
					return
				}
				a.ensurePluginPanelMapsLocked()
				delete(a.pluginPanelBusy, cacheKey)
				if err != nil {
					a.pluginPanelErr[cacheKey] = err.Error()
					a.setToastLocked("面板操作失败：" + err.Error())
				} else {
					delete(a.pluginPanelErr, cacheKey)
					a.pluginPanelState[cacheKey] = map[string]string{}
					a.pluginPanelNodes[cacheKey] = nextNodes
				}
				a.mu.Unlock()
				a.invalidate()
			}()
		})
	})
}

// renderPhase2Modals 渲染社区直览、官方公告、分类书签与插件市场/回滚中心弹窗。
func (a *App) renderPhase2Modals(c *ui.Context, p Palette, cfg store.Settings) bool {
	_, vh := c.Size()
	// A. 分类书签与主页快捷方式弹窗（1:1 对齐 BookmarkScreen）
	if a.showBookmarks {
		bms := a.store.Bookmarks()
		saveBookmark := func() {
			if strings.TrimSpace(a.bmLinkInput) == "" {
				return
			}
			cat := a.bmCategoryFilter
			if cat == "" || cat == "全部" {
				cat = "未分类"
			}
			a.store.AddBookmark(a.bmLinkInput, a.bmTitleInput, "", a.bmPwdInput, cat, "", a.bmPinNew)
			a.bmLinkInput = ""
			a.bmTitleInput = ""
			a.bmPwdInput = ""
			a.setToastLocked("已保存书签")
		}
		bmListH := float32(240)
		if vh > 0 && vh-340 < bmListH {
			bmListH = max(160, vh-340)
		}
		a.renderModalShell(c, p, "bookmarks", 680, "网盘书签与主页快捷方式", func() { a.showBookmarks = false }, func() {
			// 新增书签区
			ui.Column(c).FillWidth().Padding(10).Gap(8).Radius(12).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
				ui.Text(c, "添加书签").FontSize(13).Bold().TextColor(p.OnSurface)
				ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
					if ui.TextInput(c.Key("bm-link"), &a.bmLinkInput).Placeholder("分享链接 / 完整文案…").Grow(1).Submitted() {
						saveBookmark()
					}
					if ui.TextInput(c.Key("bm-pwd"), &a.bmPwdInput).Placeholder("提取码").Width(100).Submitted() {
						saveBookmark()
					}
				})
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					if ui.TextInput(c.Key("bm-title"), &a.bmTitleInput).Placeholder("标题（可选）").Grow(1).Submitted() {
						saveBookmark()
					}
					if FilterChip(c.Key("bm-pin-new"), p, "固定到解析主页", a.bmPinNew).Clicked() {
						a.bmPinNew = !a.bmPinNew
					}
					if PrimaryBtn(c.Key("bm-add-btn"), p, "保存书签").Disabled(strings.TrimSpace(a.bmLinkInput) == "").Clicked() {
						saveBookmark()
					}
				})
			})

			// 8 大分类筛选
			ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
				if FilterChip(c.Key("bmcat-all"), p, "全部", a.bmCategoryFilter == "" || a.bmCategoryFilter == "全部").Clicked() {
					a.bmCategoryFilter = "全部"
				}
				for _, cat := range store.CollectBookmarkCategories(bms) {
					cc := cat
					if FilterChip(c.Key("bmcat-"+cc), p, cc, a.bmCategoryFilter == cc).Clicked() {
						a.bmCategoryFilter = cc
					}
				}
			})

			ui.Scroll(c).FillWidth().Height(bmListH).Children(func() {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					shown := 0
					for i, b := range bms {
						bm := b
						if a.bmCategoryFilter != "" && a.bmCategoryFilter != "全部" && bm.Category != a.bmCategoryFilter {
							continue
						}
						shown++
						ui.Row(c.Key(fmt.Sprintf("bmrow-%d", i))).FillWidth().Padding(8, 10).Gap(8).Radius(10).Background(p.Surface).Border(1, p.OutlineVariant).AlignItems(ui.Center).Wrap().Children(func() {
							DesktopPill(c, p, bm.Category)
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, bm.Title).FontSize(13).Bold().TextColor(p.OnSurface)
								ui.Text(c, bm.Link).FontSize(11).TextColor(p.OnSurfaceVariant)
							})
							pinLbl := "固定主页"
							if bm.HomePinned {
								pinLbl = "已固定 ★"
							}
							if OutlinedBtn(c.Key(fmt.Sprintf("bmpin-%d", i)), p, pinLbl).Clicked() {
								a.store.ToggleBookmarkPin(bm.ID)
							}
							if TonalButton(c.Key(fmt.Sprintf("bmgo-%d", i)), p, "解析").Clicked() {
								a.rawInput = bm.Link
								a.passcode = bm.Password
								a.showBookmarks = false
								a.currentTab = TabResolve
								a.startResolveLocked(bm.Link)
							}
							if OutlinedBtn(c.Key(fmt.Sprintf("bmdel-%d", i)), p, "删").Clicked() {
								a.store.DeleteBookmark(bm.ID)
							}
						})
					}
					if shown == 0 {
						ui.Text(c, "该分类下暂无书签").FontSize(12).TextColor(p.OnSurfaceVariant).Padding(8)
					}
				})
			})
		})
		return true
	}

	// B. 官方公告弹窗（1:1 对齐 AnnouncementScreen）
	if a.showAnnouncements {
		annH := float32(320)
		if vh > 0 && vh-260 < annH {
			annH = max(180, vh-260)
		}
		a.renderModalShell(c, p, "announcements", 640, "云取官方公告", func() { a.showAnnouncements = false }, func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, "来源：community.yunget.yunl.us.ci（支持镜像与本机离线缓存）").FontSize(12).TextColor(p.OnSurfaceVariant).Grow(1)
				if OutlinedBtn(c.Key("ann-ref"), p, "刷新公告").Disabled(a.announceBusy).Clicked() {
					a.fetchAnnouncementsLocked()
				}
			})
			if a.announceBusy {
				ui.Progress(c, -1).Label("正在拉取公告")
			}
			if a.announceErr != "" {
				ui.Text(c, a.announceErr).FontSize(12).TextColor(p.Error)
			}
			ui.Scroll(c).FillWidth().Height(annH).Children(func() {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					if len(a.announcements) == 0 && !a.announceBusy {
						ui.Text(c, "暂无公告内容，点击「刷新公告」拉取最新公告。").FontSize(12).TextColor(p.OnSurfaceVariant)
					}
					for i, item := range a.announcements {
						an := item
						read := a.store.IsAnnouncementRead(an.ID)
						ui.Column(c.Key(fmt.Sprintf("ann-%d", i))).FillWidth().Padding(12).Gap(6).Radius(12).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
								if an.Pinned {
									DesktopPillColors(c, "置顶", p.PrimaryContainer, p.OnPrimaryContainer)
								}
								if an.Important && !read {
									DesktopPillColors(c, "重要未读", p.ErrorContainer, p.OnErrorContainer)
								}
								ui.Text(c, an.Title).FontSize(14).Bold().TextColor(p.OnSurface).Grow(1)
								ui.Text(c, an.Date).FontSize(11).TextColor(p.OnSurfaceVariant)
							})
							ui.Text(c, an.Body).FontSize(12).TextColor(p.OnSurface)
							if !read {
								if OutlinedBtn(c.Key(fmt.Sprintf("ann-rd-%d", i)), p, "标为已读").Clicked() {
									a.store.MarkAnnouncementRead(an.ID)
								}
							}
						})
					}
				})
			})
		})
		return true
	}

	// C. 云取社区应用内 WebView2 直览弹窗（正式域名 https://community.yunget.yunl.us.ci/?embed=app）
	if a.showCommunity {
		targetURL := strings.TrimSpace(a.communityURL)
		if targetURL == "" {
			targetURL = community.BaseURL + "/?embed=app"
		}
		a.renderModalShell(c, p, "community", 860, "云取官方社区", func() {
			a.showCommunity = false
			if a.communityWebView != nil {
				a.communityWebView.Destroy()
				a.communityWebView = nil
			}
		}, func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, "官方社区："+community.BaseURL).FontSize(12).TextColor(p.OnSurfaceVariant).Grow(1)
				if OutlinedBtn(c.Key("com-back"), p, "后退").Clicked() {
					if a.communityWebView != nil && !a.communityWebView.IsDestroyed() && a.communityWebView.Page().CanGoBack() {
						a.communityWebView.Page().GoBack()
					}
				}
				if OutlinedBtn(c.Key("com-ref"), p, "刷新").Clicked() {
					if a.communityWebView != nil && !a.communityWebView.IsDestroyed() {
						a.communityWebView.Page().Reload()
					}
				}
				if OutlinedBtn(c.Key("com-copy-diag"), p, "复制脱敏诊断摘要").Clicked() {
					summary := diagnostics.BuildCommunitySummaryWithRecorder(a.store, a.engine, a.blackbox)
					mygo.Clipboard.WriteText(summary)
					a.setToastLocked("已复制脱敏诊断摘要，可直接粘贴到社区反馈")
				}
				if PrimaryBtn(c.Key("com-open"), p, "外部浏览器打开").Clicked() {
					_ = platform.OpenURL(community.BaseURL + "/")
				}
				if OutlinedBtn(c.Key("com-admin"), p, "开发者后台").Clicked() {
					if a.communityWebView != nil && !a.communityWebView.IsDestroyed() {
						a.communityWebView.Page().LoadURL(community.DeveloperURL)
					} else {
						_ = platform.OpenURL(community.DeveloperURL)
					}
				}
			})
			if a.win != nil {
				if a.communityWebView == nil || a.communityWebView.IsDestroyed() {
					if a.webViewInitCooldown == nil || !time.Now().Before(a.webViewInitCooldown["community"]) {
						a.suppressFreezeThisFrame = true
						sess := mygo.NewSession("yunget-community")
						if wv, err := a.win.NewWebView(mygo.WebViewOptions{
							URL:  targetURL,
							Page: mygo.PageOptions{Session: sess},
						}); err == nil {
							wv.Page().SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
								if strings.TrimSpace(req.URL) == "" {
									return nil
								}
								return &mygo.WindowOptions{
									Title:  "云取社区 · 授权登录",
									Width:  640,
									Height: 720,
									Page:   mygo.PageOptions{Session: sess},
								}
							})
							a.communityWebView = wv
						} else {
							if a.webViewInitCooldown == nil {
								a.webViewInitCooldown = map[string]time.Time{}
							}
							a.webViewInitCooldown["community"] = time.Now().Add(5 * time.Second)
						}
					}
				}
				if a.communityWebView != nil && !a.communityWebView.IsDestroyed() {
					wvH := float32(430)
					if vh > 0 && vh-230 < wvH {
						wvH = max(220, vh-230)
					}
					ui.Box(c.Key("dcom-wv-box")).FillWidth().Height(wvH).Radius(12).Border(1, p.OutlineVariant).Clip().Children(func() {
						ui.WebView(c.Key("dcom-wv"), a.communityWebView).Fill()
					})
				} else {
					ui.Column(c).FillWidth().Height(200).Center().Gap(8).Children(func() {
						ui.Text(c, "内置 WebView2 社区视图初始化失败，请点击右上角「外部浏览器打开」。").FontSize(13).TextColor(p.OnSurfaceVariant)
					})
				}
			} else {
				ui.Column(c).FillWidth().Height(200).Center().Gap(8).Children(func() {
					ui.Text(c, "社区地址："+targetURL).FontSize(13).TextColor(p.OnSurfaceVariant)
				})
			}
		})
		return true
	}

	// D. 插件市场、源管理与回滚中心弹窗（1:1 对齐 PluginMarketScreen + PluginRollbackStore）
	if a.showPluginMarket && a.isPluginMarketDisabledLocked() {
		a.showPluginMarket = false
		return false
	}
	if a.showPluginMarket && a.pluginRepo != nil {
		sources := a.pluginRepo.ListSources()
		installed := a.pluginRepo.ListInstalled()
		instMap := map[string]plugin.InstalledRecord{}
		for _, r := range installed {
			instMap[r.ID] = r
		}
		a.renderModalShell(c, p, "pl-market", 740, "插件与模组", func() { a.showPluginMarket = false }, func() {
			SegmentedControl(c, p, []SegmentOption{
				{Key: "pl-tab-market", Label: "插件市场", Selected: a.pluginModalTab == 0, OnSelect: func() { a.pluginModalTab = 0 }},
				{Key: "pl-tab-mods", Label: "加载与方案", Selected: a.pluginModalTab == 1, OnSelect: func() {
					syncInstalledToModMgr(a.pluginRepo, a.modMgr)
					a.pluginModalTab = 1
				}},
				{Key: "pl-tab-pack", Label: "整合包", Selected: a.pluginModalTab == 2, OnSelect: func() { a.pluginModalTab = 2 }},
				{Key: "pl-tab-author", Label: "制作插件", Selected: a.pluginModalTab == 3, OnSelect: func() { a.pluginModalTab = 3 }},
				{Key: "pl-tab-mcp", Label: "AI 与 MCP", Selected: a.pluginModalTab == 4, OnSelect: func() { a.pluginModalTab = 4 }},
			})
			if a.pluginModalTab != 0 {
				mkH := float32(460)
				if vh > 0 {
					mkH = max(200, min(vh-230, 560))
				}
				ui.Scroll(c.Key(fmt.Sprintf("pl-modpack-scroll-%d", a.pluginModalTab))).FillWidth().Height(mkH).Children(func() {
					ui.Column(c).FillWidth().Gap(12).Children(func() {
						if a.pluginModalTab == 4 {
							a.renderMCPAndDocsPanelLocked(c, p, cfg)
						} else {
							a.renderModAndPackSection(c, p)
						}
					})
				})
				return
			}
			if a.marketStatus != "" {
				ui.Text(c, a.marketStatus).FontSize(12).TextColor(p.Primary)
			}
			if a.marketBusy {
				ui.Progress(c, -1).Label("正在同步或安装插件")
			}

			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				if FilterChip(c.Key("mk-sub-browse"), p, "一键整合包与插件源", a.pluginMarketSubTab == 0).Clicked() {
					a.pluginMarketSubTab = 0
				}
				if FilterChip(c.Key("mk-sub-installed"), p, fmt.Sprintf("已安装插件（%d）", len(installed)), a.pluginMarketSubTab == 1).Clicked() {
					a.pluginMarketSubTab = 1
				}
				ui.Box(c).Grow(1)
				if OutlinedBtn(c.Key("mk-sub-tour"), p, "装插件引导").Padding(4, 10).Clicked() {
					a.startTourLocked("tour_v3_plugins")
				}
			})

			mkH := float32(440)
			if vh > 0 {
				mkH = max(200, min(vh-250, 540))
			}
			ui.Scroll(c.Key(fmt.Sprintf("mk-scroll-%d", a.pluginMarketSubTab))).FillWidth().Height(mkH).Children(func() {
				ui.Column(c).FillWidth().Gap(12).Children(func() {
					if a.pluginMarketSubTab == 0 {
						quickGuideCard := ui.Column(c.Key("mk-quick-guide")).FillWidth().Padding(10, 12).Gap(8).Radius(12).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant)
						a.highlightSettingBorder(quickGuideCard, p, "plugins_add_source", "plugins_market").Children(func() {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
								ui.Text(c, "官方一键整合包 · 国内 Cloudflare Edge 镜像加速").FontSize(13).Bold().TextColor(p.OnSurface).Grow(1)
								if len(installed) == 0 {
									DesktopPillColors(c, "推荐一键装齐", p.PrimaryContainer, p.OnPrimaryContainer)
								} else {
									DesktopPillColors(c, "Ed25519 + SHA-256 验签", p.TertiaryContainer, p.OnTertiaryContainer)
								}
							})
							ui.Text(c, "直接点下方按钮即可一个包一次性装好全部官方网盘与增强插件（支持随时在「整合包」页一键回滚）；国内优先走 community.yunget.yunl.us.ci/plugins-mirror/ 并自动回退公共镜像与直连。").FontSize(11).TextColor(p.OnSurfaceVariant)
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
								if PrimaryBtn(c.Key("mk-pack-all"), p, "一键安装官方全量整合包（全部网盘 + 增强）").Padding(7, 12).Disabled(a.marketBusy).Clicked() {
									a.installRemoteOfficialModpackLocked("all-cloud-drives.ygpack", "官方全量网盘整合包", cfg.GitHubMirrorPrefix, nil)
								}
								if TonalButton(c.Key("mk-pack-starter"), p, "一键安装推荐整合包").Padding(7, 12).Disabled(a.marketBusy).Clicked() {
									a.installRemoteOfficialModpackLocked("starter-power-pack.ygpack", "官方推荐增强整合包", cfg.GitHubMirrorPrefix, nil)
								}
							})
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
								if OutlinedBtn(c.Key("mk-quick-fetch"), p, "拉取单插件目录").Padding(5, 10).Disabled(a.marketBusy || len(sources) == 0).Clicked() {
									target := sources[0]
									for _, s := range sources {
										if s.ID == "official-yunget" {
											target = s
											break
										}
									}
									a.fetchMarketSourceLocked(target)
								}
								if OutlinedBtn(c.Key("mk-quick-pack"), p, "导入本地 .ygpack").Padding(5, 10).Clicked() {
									a.pluginModalTab = 2
									a.mpSubTab = 0
								}
								if OutlinedBtn(c.Key("mk-quick-copy"), p, "复制镜像源地址").Padding(5, 10).Clicked() {
									mygo.Clipboard.WriteText("https://community.yunget.yunl.us.ci/plugins-mirror/plugins.json")
									a.marketStatus = "已复制官方国内镜像源地址到剪贴板"
									a.setToastLocked(a.marketStatus)
								}
							})
							addSource := func() {
								a.addMarketSourceAndFetchLocked()
							}
							ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
								ui.TextInput(c.Key("mk-src-name"), &a.marketSrcNameInput).Placeholder("源名称（可选）").Width(140)
								if ui.TextInput(c.Key("mk-src-url"), &a.marketSrcURLInput).Placeholder("plugins.json 地址或 owner/repo").Grow(1).Submitted() {
									addSource()
								}
								if TonalButton(c.Key("mk-src-add"), p, "添加源").Disabled(strings.TrimSpace(a.marketSrcURLInput) == "").Clicked() {
									addSource()
								}
							})
						})

						ui.Textf(c, "插件源（%d 个）", len(sources)).FontSize(13).Bold().TextColor(p.OnSurface)
						if a.marketSelectedIDs == nil {
							a.marketSelectedIDs = map[string]bool{}
						}
						for i, s := range sources {
							src := s
							idx := a.marketIndexes[src.ID]
							ui.Column(c.Key("mksrc-"+src.ID)).FillWidth().Padding(10).Gap(8).Radius(12).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
								ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
									ui.Column(c).Grow(1).Gap(2).Children(func() {
										ui.Text(c, src.Name).FontSize(13).Bold().TextColor(p.OnSurface)
										ui.Text(c, src.IndexURL).FontSize(11).TextColor(p.OnSurfaceVariant)
									})
									if OutlinedBtn(c.Key("mkref-"+src.ID), p, "拉取索引").Disabled(a.marketBusy).Clicked() {
										a.fetchMarketSourceLocked(src)
									}
									if src.ID != "official-yunget" {
										if OutlinedBtn(c.Key("mkdel-"+src.ID), p, "移除").Clicked() {
											a.pluginRepo.RemoveSource(src.ID)
											a.marketStatus = "已移除插件源：" + src.Name
											a.setToastLocked(a.marketStatus)
										}
									}
								})
								if idx != nil && len(idx.Plugins) > 0 {
									var selectedList []plugin.MarketPlugin
									var uninstalledProviders []plugin.MarketPlugin
									for _, mp := range idx.Plugins {
										if a.marketSelectedIDs[mp.ID] {
											selectedList = append(selectedList, mp)
										}
										if strings.HasPrefix(mp.ID, "provider.") {
											if _, has := instMap[mp.ID]; !has {
												uninstalledProviders = append(uninstalledProviders, mp)
											}
										}
									}
									ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
										if OutlinedBtn(c.Key("mk-sel-all-"+src.ID), p, "全选未装").Padding(4, 9).Clicked() {
											for _, mp := range idx.Plugins {
												if _, has := instMap[mp.ID]; !has {
													a.marketSelectedIDs[mp.ID] = true
												}
											}
										}
										if OutlinedBtn(c.Key("mk-sel-clr-"+src.ID), p, "清空选择").Padding(4, 9).Clicked() {
											a.marketSelectedIDs = map[string]bool{}
										}
										if len(uninstalledProviders) > 0 {
											if TonalButton(c.Key("mk-inst-drv-"+src.ID), p, fmt.Sprintf("装未装网盘（%d）", len(uninstalledProviders))).Padding(4, 10).Disabled(a.marketBusy).Clicked() {
												a.batchInstallMarketPluginsLocked(src, uninstalledProviders, cfg.GitHubMirrorPrefix)
											}
										}
										if len(selectedList) > 0 {
											if PrimaryBtn(c.Key("mk-inst-sel-"+src.ID), p, fmt.Sprintf("批量安装已选（%d）", len(selectedList))).Padding(4, 10).Disabled(a.marketBusy).Clicked() {
												a.batchInstallMarketPluginsLocked(src, selectedList, cfg.GitHubMirrorPrefix)
											}
										}
									})
									for _, mp := range idx.Plugins {
										pl := mp
										latest := pl.Latest()
										if latest == nil {
											continue
										}
										cur, hasCur := instMap[pl.ID]
										checked := a.marketSelectedIDs[pl.ID]
										ui.Row(c.Key(fmt.Sprintf("mkp-%d-%s", i, pl.ID))).FillWidth().Padding(8).Gap(8).Radius(8).Background(p.Surface).Border(1, p.OutlineVariant).AlignItems(ui.Center).Wrap().Children(func() {
											if ui.Checkbox(c.Key("mkchk-"+src.ID+"-"+pl.ID), &checked, "").Changed() {
												if checked {
													a.marketSelectedIDs[pl.ID] = true
												} else {
													delete(a.marketSelectedIDs, pl.ID)
												}
											}
											ui.Column(c).Grow(1).Gap(2).Children(func() {
												ui.Textf(c, "%s v%s (%s)", pl.Name, latest.Version, pl.ID).FontSize(13).Bold().TextColor(p.OnSurface)
												ui.Text(c, pl.Description).FontSize(11).TextColor(p.OnSurfaceVariant)
											})
											btnLbl := "安装"
											if hasCur {
												if plugin.CompareSemver(latest.Version, cur.Version) > 0 {
													btnLbl = "更新到 v" + latest.Version
												} else {
													btnLbl = "重装"
												}
											}
											if PrimaryBtn(c.Key("mkinst-"+src.ID+"-"+pl.ID), p, btnLbl).Disabled(a.marketBusy).Clicked() {
												a.batchInstallMarketPluginsLocked(src, []plugin.MarketPlugin{pl}, cfg.GitHubMirrorPrefix)
											}
										})
									}
								}
							})
						}
						return
					}

					// 子页 1：消费级零噪音已安装列表（主列表零技术 ID / 零哈希 / 零英文权限缩写，技术详情收进右侧抽屉）
					if a.pluginSelectedIDs == nil {
						a.pluginSelectedIDs = map[string]bool{}
					}
					instHeader := ui.Row(c.Key("mk-inst-hdr")).FillWidth().Padding(4, 6).Radius(8).Gap(8).AlignItems(ui.Center).Wrap()
					a.highlightSettingBorder(instHeader, p, "plugins_grants").Children(func() {
						ui.Textf(c, "已安装扩展（%d）", len(installed)).FontSize(13).Bold().TextColor(p.OnSurface).Grow(1)
						if OutlinedBtn(c.Key("mk-open-dir"), p, "打开目录").Padding(4, 10).Clicked() {
							dir := filepath.Join(a.store.DataDir(), "plugins")
							_ = os.MkdirAll(dir, 0o755)
							if err := platform.OpenFolder(dir); err != nil {
								a.marketStatus = "打开目录失败：" + err.Error()
							} else {
								a.marketStatus = "已打开扩展目录"
							}
							a.setToastLocked(a.marketStatus)
						}
						if OutlinedBtn(c.Key("mk-from-file"), p, "从文件安装").Padding(4, 10).Clicked() {
							a.pluginModalTab = 2
							a.mpSubTab = 0
						}
						if OutlinedBtn(c.Key("mk-go-discover"), p, "去发现").Padding(4, 10).Clicked() {
							a.pluginMarketSubTab = 0
						}
						allSelected := len(installed) > 0 && len(a.pluginSelectedIDs) >= len(installed)
						selLbl := "全选"
						if allSelected {
							selLbl = "取消全选"
						}
						if OutlinedBtn(c.Key("mk-sel-all-inst"), p, selLbl).Padding(4, 10).Disabled(len(installed) == 0).Clicked() {
							if allSelected {
								a.pluginSelectedIDs = map[string]bool{}
							} else {
								for _, r := range installed {
									a.pluginSelectedIDs[r.ID] = true
								}
							}
						}
					})
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
						ui.TextInput(c.Key("mk-inst-search"), &a.pluginMarketSearch).Placeholder("搜索扩展名称…").Grow(1)
						if strings.TrimSpace(a.pluginMarketSearch) != "" {
							if OutlinedBtn(c.Key("mk-inst-clr"), p, "清除").Padding(4, 8).Clicked() {
								a.pluginMarketSearch = ""
							}
						}
					})
					ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
						for _, st := range []struct{ key, lbl string }{
							{"", "全部"},
							{"enabled", "已启用"},
							{"disabled", "已禁用"},
							{"updatable", "可更新"},
						} {
							sk := st.key
							if FilterChip(c.Key("mk-st-"+sk), p, st.lbl, a.pluginStatusFilter == sk).Clicked() {
								a.pluginStatusFilter = sk
							}
						}
						ui.Spacer(c)
						for _, cat := range []struct{ key, lbl string }{
							{"", "全部分类"},
							{"provider", "网盘"},
							{"parser", "解析加速"},
							{"strategy", "策略整理"},
							{"engine", "引擎工具"},
						} {
							ck := cat.key
							if FilterChip(c.Key("mk-cat-"+ck), p, cat.lbl, a.pluginMarketCat == ck).Clicked() {
								a.pluginMarketCat = ck
							}
						}
					})
					livePermsMap := map[string][]string{}
					liveNameMap := map[string]string{}
					liveVerMap := map[string]string{}
					panelsByPlugin := map[string][]plugin.UiPanelSpec{}
					if a.plugins != nil {
						for _, lp := range a.plugins.List() {
							livePermsMap[lp.ID] = lp.Permissions
							if strings.TrimSpace(lp.Meta.Name) != "" {
								liveNameMap[lp.ID] = strings.TrimSpace(lp.Meta.Name)
							}
							if strings.TrimSpace(lp.Meta.Version) != "" {
								liveVerMap[lp.ID] = strings.TrimSpace(lp.Meta.Version)
							}
						}
						for _, sp := range a.plugins.UiPanels("") {
							panelsByPlugin[sp.PluginID] = append(panelsByPlugin[sp.PluginID], sp)
						}
					}
					q := strings.ToLower(strings.TrimSpace(a.pluginMarketSearch))
					matchCat := func(id string) bool {
						switch a.pluginMarketCat {
						case "":
							return true
						case "provider":
							return strings.HasPrefix(id, "provider.")
						case "parser":
							return strings.HasPrefix(id, "parser.")
						case "strategy":
							return strings.HasPrefix(id, "strategy.") || strings.HasPrefix(id, "postprocess.")
						case "engine":
							return strings.HasPrefix(id, "engine.") || strings.HasPrefix(id, "userscript.") || strings.HasPrefix(id, "ui.") || strings.HasPrefix(id, "wasm.")
						default:
							return true
						}
					}
					var detailRec *plugin.InstalledRecord
					shownCount := 0
					ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
						ui.Column(c).Grow(1).Gap(8).Children(func() {
							for _, r := range installed {
								rec := r
								if !matchCat(rec.ID) {
									continue
								}
								if a.pluginStatusFilter == "enabled" && !rec.Enabled {
									continue
								}
								if a.pluginStatusFilter == "disabled" && rec.Enabled {
									continue
								}
								if a.pluginStatusFilter == "updatable" {
									continue
								}
								rowVM := BuildExtensionListRow(rec, false, liveNameMap[rec.ID], liveVerMap[rec.ID])
								if q != "" && !strings.Contains(strings.ToLower(rowVM.DisplayName), q) && !strings.Contains(strings.ToLower(rowVM.Summary), q) {
									continue
								}
								if a.pluginDetailID == rec.ID {
									copied := rec
									detailRec = &copied
								}
								shownCount++
								checked := a.pluginSelectedIDs[rec.ID]
								rowBg := p.Surface
								rowBorder := p.OutlineVariant
								if a.pluginDetailID == rec.ID {
									rowBg = p.SecondaryContainer
									rowBorder = p.Primary
								}
								ui.Row(c.Key("mkinsted-"+rec.ID)).FillWidth().Padding(10, 12).Gap(10).Radius(12).Background(rowBg).Border(1, rowBorder).AlignItems(ui.Center).Children(func() {
									if ui.Checkbox(c.Key("mkisel-"+rec.ID), &checked, "").Changed() {
										if checked {
											a.pluginSelectedIDs[rec.ID] = true
										} else {
											delete(a.pluginSelectedIDs, rec.ID)
										}
									}
									ui.Column(c).Grow(1).Gap(3).Children(func() {
										ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
											ui.Text(c, rowVM.DisplayName).FontSize(13).Bold().TextColor(p.OnSurface)
											if rowVM.VersionText != "" {
												ui.Text(c, rowVM.VersionText).FontSize(11).TextColor(p.OnSurfaceVariant)
											}
											DesktopPillColors(c, rowVM.SourceBadge, p.SurfaceContainerHigh, p.OnSurfaceVariant)
											if rowVM.StatusBadge == "运行中" {
												DesktopPillColors(c, "运行中", p.TertiaryContainer, p.OnTertiaryContainer)
											} else if rowVM.StatusBadge == "需关注" {
												DesktopPillColors(c, "需关注", p.ErrorContainer, p.OnErrorContainer)
											} else {
												DesktopPillColors(c, rowVM.StatusBadge, p.SurfaceContainerHigh, p.OnSurfaceVariant)
											}
										})
										ui.Text(c, rowVM.Summary).FontSize(11).TextColor(p.OnSurfaceVariant)
									})
									togLbl := "启用"
									if rec.Enabled {
										togLbl = "停用"
									}
									if OutlinedBtn(c.Key("mktog-"+rec.ID), p, togLbl).Padding(4, 10).Clicked() {
										if err := a.pluginRepo.SetEnabled(rec.ID, !rec.Enabled); err != nil {
											a.marketStatus = "切换失败：" + err.Error()
										} else {
											syncInstalledToModMgr(a.pluginRepo, a.modMgr)
											a.reloadPluginsLocked()
											if !rec.Enabled {
												a.marketStatus = "已启用：" + rowVM.DisplayName
											} else {
												a.marketStatus = "已停用：" + rowVM.DisplayName
											}
										}
										a.setToastLocked(a.marketStatus)
										a.clearPluginPanelCacheLocked(rec.ID)
									}
									detailLbl := "详情"
									if a.pluginDetailID == rec.ID {
										detailLbl = "收起"
									}
									if TonalButton(c.Key("mkdet-"+rec.ID), p, detailLbl).Padding(4, 10).Clicked() {
										if a.pluginDetailID == rec.ID {
											a.pluginDetailID = ""
										} else {
											a.pluginDetailID = rec.ID
										}
									}
								})
							}
							if len(installed) > 0 && shownCount == 0 {
								ui.Text(c, "当前筛选条件下没有匹配的扩展").FontSize(12).TextColor(p.OnSurfaceVariant)
							}
							if len(a.pluginSelectedIDs) > 0 {
								ui.Row(c.Key("mk-batch-bar")).FillWidth().Padding(8, 12).Gap(8).Radius(10).Background(p.PrimaryContainer).AlignItems(ui.Center).Children(func() {
									ui.Textf(c, "已选择 %d 项", len(a.pluginSelectedIDs)).FontSize(12).Bold().TextColor(p.OnPrimaryContainer).Grow(1)
									if TonalButton(c.Key("mk-batch-on"), p, "批量启用").Padding(4, 10).Clicked() {
										for id := range a.pluginSelectedIDs {
											_ = a.pluginRepo.SetEnabled(id, true)
										}
										syncInstalledToModMgr(a.pluginRepo, a.modMgr)
										a.reloadPluginsLocked()
										a.marketStatus = "已批量启用所选扩展"
										a.setToastLocked(a.marketStatus)
									}
									if OutlinedBtn(c.Key("mk-batch-off"), p, "批量停用").Padding(4, 10).Clicked() {
										for id := range a.pluginSelectedIDs {
											_ = a.pluginRepo.SetEnabled(id, false)
										}
										syncInstalledToModMgr(a.pluginRepo, a.modMgr)
										a.reloadPluginsLocked()
										a.marketStatus = "已批量停用所选扩展"
										a.setToastLocked(a.marketStatus)
									}
									if OutlinedBtn(c.Key("mk-batch-clr"), p, "清空").Padding(4, 10).Clicked() {
										a.pluginSelectedIDs = map[string]bool{}
									}
								})
							}
						})

						// 右侧详情抽屉：技术标识、SHA-256、版本回滚、中文权限授权与运行面板统一下沉至此
						if detailRec != nil {
							rec := *detailRec
							rowVM := BuildExtensionListRow(rec, false, liveNameMap[rec.ID], liveVerMap[rec.ID])
							caps := pluginOptInCaps(rec, livePermsMap[rec.ID])
							drawer := BuildExtensionDetailDrawer(rec, caps, a.pluginRepo.HasRollback(rec.ID), nil)
							panels := panelsByPlugin[rec.ID]
							ui.Column(c.Key("mk-drawer-"+rec.ID)).Width(258).Padding(12).Gap(10).Radius(12).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
									ui.Text(c, rowVM.DisplayName).FontSize(14).Bold().TextColor(p.OnSurface).Grow(1)
									if OutlinedBtn(c.Key("mk-drawer-close"), p, "关闭").Padding(3, 8).Clicked() {
										a.pluginDetailID = ""
									}
								})
								ui.Text(c, rowVM.Summary).FontSize(12).TextColor(p.OnSurfaceVariant)
								HDivider(c, p)
								ui.Text(c, "权限与安全").FontSize(12).Bold().TextColor(p.OnSurface)
								if len(drawer.Caps) == 0 {
									ui.Text(c, "当前未申请额外敏感权限").FontSize(11).TextColor(p.OnSurfaceVariant)
								} else {
									for _, capLbl := range drawer.Caps {
										ck := capLbl.Key
										granted := hasGrant(rec.ApprovedGrants, ck)
										ui.Row(c.Key("mkdcap-"+rec.ID+"-"+ck)).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
											ui.Column(c).Grow(1).Gap(1).Children(func() {
												ui.Text(c, capLbl.Title).FontSize(12).TextColor(p.OnSurface)
												ui.Text(c, capLbl.Description).FontSize(10).TextColor(p.OnSurfaceVariant)
											})
											btnLbl := "允许"
											if granted {
												btnLbl = "已允许"
											}
											clicked := false
											if granted {
												clicked = TonalButton(c.Key("mkcap-"+rec.ID+"-"+ck), p, btnLbl).Padding(3, 8).Clicked()
											} else {
												clicked = OutlinedBtn(c.Key("mkcap-"+rec.ID+"-"+ck), p, btnLbl).Padding(3, 8).Clicked()
											}
											if clicked {
												next, on := toggleGrant(rec.ApprovedGrants, ck)
												if err := a.pluginRepo.SetPluginGrants(rec.ID, next); err != nil {
													a.marketStatus = "权限更新提示：" + err.Error()
												} else if on {
													a.marketStatus = "已允许：" + capLbl.Title
												} else {
													a.marketStatus = "已撤销：" + capLbl.Title
												}
												a.reloadPluginsLocked()
												a.clearPluginPanelCacheLocked(rec.ID)
												a.setToastLocked(a.marketStatus)
											}
										})
									}
								}
								HDivider(c, p)
								ui.Text(c, "版本与校验").FontSize(12).Bold().TextColor(p.OnSurface)
								ui.Textf(c, "来源：%s · 版本：%s", drawer.SourceKind, rowVM.VersionText).FontSize(11).TextColor(p.OnSurfaceVariant)
								ui.Textf(c, "标识：%s", drawer.TechnicalID).FontSize(10).TextColor(p.OnSurfaceVariant)
								if drawer.SHA256 != "" {
									ui.Textf(c, "SHA-256：%s", drawer.SHA256[:min(20, len(drawer.SHA256))]).FontSize(10).TextColor(p.OnSurfaceVariant)
								}
								if drawer.LastError != "" {
									ui.Text(c, "异常："+drawer.LastError).FontSize(11).TextColor(p.Error)
								}
								ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
									if drawer.CanRollback {
										if TonalButton(c.Key("mkrb-"+rec.ID), p, "回滚上一版").Padding(4, 10).Clicked() {
											if rb, err := a.pluginRepo.Rollback(rec.ID); err != nil {
												a.marketStatus = "回滚失败：" + err.Error()
											} else {
												syncInstalledToModMgr(a.pluginRepo, a.modMgr)
												a.reloadPluginsLocked()
												a.clearPluginPanelCacheLocked(rec.ID)
												a.marketStatus = fmt.Sprintf("已回滚 %s 至 v%s", rb.Name, rb.Version)
											}
											a.setToastLocked(a.marketStatus)
										}
									}
									if OutlinedBtn(c.Key("mkun-"+rec.ID), p, "卸载扩展").Padding(4, 10).Clicked() {
										a.pluginRepo.Uninstall(rec.ID)
										if a.modMgr != nil {
											_ = a.modMgr.RemoveMod(rec.ID)
										}
										a.reloadPluginsLocked()
										a.pluginDetailID = ""
										delete(a.pluginSelectedIDs, rec.ID)
										a.clearPluginPanelCacheLocked(rec.ID)
										a.marketStatus = "已卸载：" + rowVM.DisplayName
										a.setToastLocked(a.marketStatus)
									}
								})
								if len(panels) > 0 {
									for _, panel := range panels {
										a.renderPluginUIPanelLocked(c, p, rec.ID, panel)
									}
								}
							})
						}
					})
				})
			})
		})
		return true
	}

	return false
}
