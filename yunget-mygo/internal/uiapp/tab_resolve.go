package uiapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/jiayuxuan123/yunget-mygo/internal/export"
	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

func (a *App) startResolve(input string) {
	a.mu.Lock()
	a.startResolveLocked(input)
	a.mu.Unlock()
}

func (a *App) startResolveLocked(inputOverride string) {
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
	pwd := strings.TrimSpace(a.passcode)
	a.resolveBusy = true
	a.resolveErr = ""
	a.resolveNotice = "正在解析…"
	a.resolvedItems = nil
	a.selectedResIDs = map[string]bool{}
	a.resolveFilter = ""

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		// 1. 优先尝试 moejs 纯 Go JS 插件解析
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
			a.resolveErr = err.Error()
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

	ui.Scroll(c).Fill().Padding(24).Children(func() {
		ui.Column(c).FillWidth().Gap(16).Children(func() {
			// Header 行（1:1 对齐 DesktopResolveTab.kt L299-351）
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "智能链接解析").FontSize(24).Bold().TextColor(p.OnSurface)
					ui.Text(c, "支持 12 大网盘及口令、主流视频/图集（抖音/快手/B站/小红书/微博/Pixiv/AcFun）、GitHub、HTTP/3、HLS/DASH 与 BT/磁力").FontSize(12).TextColor(p.OnSurfaceVariant)
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					clipLbl := "剪贴板监听：关"
					if cfg.ClipboardMonitor {
						clipLbl = "剪贴板监听：开"
					}
					if FilterChip(c.Key("res-clip-toggle"), p, clipLbl, cfg.ClipboardMonitor).Clicked() {
						next := !cfg.ClipboardMonitor
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.ClipboardMonitor = next })
						if next {
							a.setToastLocked("已开启剪贴板监听")
						} else {
							a.setToastLocked("已关闭剪贴板监听")
						}
					}
					if strings.TrimSpace(a.rawInput) != "" {
						fav := a.store.IsFavorite(a.rawInput)
						lbl := "收藏"
						if fav {
							lbl = "已收藏 ★"
						}
						if OutlinedBtn(c.Key("res-fav"), p, lbl).Clicked() {
							added := a.store.ToggleFavorite(a.rawInput, a.passcode, a.resolvedSource, a.resolvedSource)
							if added {
								a.setToastLocked("已加入收藏夹")
							} else {
								a.setToastLocked("已取消收藏")
							}
						}
					}
					if len(a.resolvedItems) > 0 {
						if OutlinedBtn(c.Key("res-back-hist"), p, "历史 / 收藏").Clicked() {
							a.resolvedItems = nil
							a.resolveNotice = ""
							a.resolveErr = ""
						}
					}
					if OutlinedBtn(c.Key("res-paste"), p, "粘贴并解析").Clicked() {
						clip := strings.TrimSpace(mygo.Clipboard.ReadText())
						if clip == "" {
							a.setToastLocked("剪贴板为空")
						} else {
							a.rawInput = clip
							a.startResolveLocked(clip)
						}
					}
					if OutlinedBtn(c.Key("res-bm"), p, "书签").Clicked() {
						a.showBookmarks = true
					}
					if OutlinedBtn(c.Key("res-ann"), p, "公告").Clicked() {
						a.showAnnouncements = true
						if len(a.announcements) == 0 {
							a.fetchAnnouncementsLocked()
						}
					}
					if OutlinedBtn(c.Key("res-com"), p, "社区").Clicked() {
						a.showCommunity = true
						if len(a.communityPosts) == 0 {
							a.fetchCommunityPostsLocked()
						}
					}
					if OutlinedBtn(c.Key("res-newdl"), p, "打开种子 / 直链").Clicked() {
						a.showNewDownload = true
					}
				})
			})

			// Input Card（1:1 对齐 DesktopResolveTab.kt L354-431）
			CardSurface(c, p, 16, func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					if ui.TextInput(c.Key("res-url-in"), &a.rawInput).Placeholder("粘贴分享链接、口令、视频链接、GitHub 或直链…").Grow(1).Submitted() {
						a.startResolveLocked("")
					}
					ui.TextInput(c.Key("res-pwd-in"), &a.passcode).Placeholder("提取码").Width(120)
					if PrimaryBtn(c.Key("res-submit"), p, "解析").Disabled(a.resolveBusy || strings.TrimSpace(a.rawInput) == "").Clicked() {
						a.startResolveLocked("")
					}
					if strings.TrimSpace(a.rawInput) != "" {
						if OutlinedBtn(c.Key("res-clear"), p, "清空").Clicked() {
							a.rawInput = ""
							a.passcode = ""
							a.resolveErr = ""
							a.resolveNotice = ""
							a.resolvedItems = nil
						}
					}
				})

				// 15 平台状态胶囊（点击直接打开账号弹窗，与原版 L402-429 完全一致！）
				ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
					for _, k := range AllDriveKinds {
						kind := k
						_, logged := a.store.PrimaryAccount(kind.Key)
						bg := p.SurfaceContainerHighest
						fg := p.OnSurfaceVariant
						if logged {
							bg = p.PrimaryContainer
							fg = p.OnPrimaryContainer
						}
						chip := ui.ButtonBase(c.Key("plat-"+kind.Key)).Padding(4, 9).Radius(8).Background(bg).Children(func() {
							ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
								StatusDot(c, p, logged)
								ui.Text(c, kind.DisplayName).FontSize(11).TextColor(fg)
							})
						})
						if chip.Clicked() {
							a.openAccountDialogLocked(kind.Key)
						}
					}
				})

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
					ui.Text(c, a.resolveErr).FontSize(12).TextColor(p.OnErrorContainer)
				})
			}

			// 结果区域 / 空态与历史收藏夹（1:1 对齐 DesktopResolveTab.kt L458-560）
			if len(a.resolvedItems) == 0 {
				if len(history) == 0 && len(favs) == 0 {
					DesktopEmptyCard(
						c, p,
						"粘贴链接即可开始解析",
						"点击上方任意平台标签可快速登录；支持剪贴板自动监听、浏览器「云取链接助手」推送与插件扩展。",
						"", nil,
					)
				} else {
					CardSurface(c, p, 14, func() {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							if FilterChip(c.Key("hist-t0"), p, fmt.Sprintf("最近解析 (%d)", len(history)), a.historyTab == 0).Clicked() {
								a.historyTab = 0
							}
							if FilterChip(c.Key("hist-t1"), p, fmt.Sprintf("收藏夹 (%d)", len(favs)), a.historyTab == 1).Clicked() {
								a.historyTab = 1
							}
							ui.Box(c).Grow(1)
							if a.historyTab == 0 && len(history) > 0 {
								if OutlinedBtn(c.Key("hist-clr"), p, "清空历史").Clicked() {
									a.store.ClearHistory()
									a.setToastLocked("已清空解析历史")
								}
							}
						})
						HDivider(c, p)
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
								ui.Row(c.Key(fmt.Sprintf("hrow-%d", i))).FillWidth().Padding(6, 4).Gap(10).AlignItems(ui.Center).Children(func() {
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
				}
			} else {
				// 解析结果列表卡片（含搜索过滤、多选批量下载）
				CardSurface(c, p, 14, func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						DesktopPill(c, p, a.resolvedSource)
						ui.Textf(c, "共 %d 项", len(a.resolvedItems)).FontSize(13).Bold().TextColor(p.OnSurface)
						ui.Box(c).Grow(1)
						ui.TextInput(c.Key("res-filter"), &a.resolveFilter).Placeholder("筛选结果文件名…").Width(200)
						if PrimaryBtn(c.Key("res-dl-all"), p, "下载全部可下载项").Clicked() {
							cnt := 0
							for _, it := range a.resolvedItems {
								if !it.IsDir && (it.URL != "" || (it.Platform != "" && it.ID != "")) {
									a.enqueueItemLocked(it)
									cnt++
								}
							}
							if cnt > 0 {
								a.currentTab = TabDownload
								a.dlFilter = DlFilterActive
								a.setToastLocked(fmt.Sprintf("已提交 %d 个下载任务", cnt))
							} else {
								a.setToastLocked("当前结果中没有可下载的文件")
							}
						}
					})
					HDivider(c, p)
					q := strings.ToLower(strings.TrimSpace(a.resolveFilter))
					for i, it := range a.resolvedItems {
						item := it
						if q != "" && !strings.Contains(strings.ToLower(item.Name), q) {
							continue
						}
						ui.Row(c.Key(fmt.Sprintf("ritem-%d", i))).FillWidth().Padding(8, 6).Gap(10).AlignItems(ui.Center).Radius(10).Background(p.Surface).Border(1, p.OutlineVariant).Children(func() {
							ui.Icon(c, FileIconFor(item.Name, item.IsDir)).Size(18, 18).TextColor(p.Primary)
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, item.Name).FontSize(13).Bold().TextColor(p.OnSurface)
								ui.Textf(c, "大小：%s · 来源：%s", FormatBytes(item.Size), item.Platform).FontSize(11).TextColor(p.OnSurfaceVariant)
							})
							if !item.IsDir {
								if isPreviewableImage(item.Name) {
									if OutlinedBtn(c.Key(fmt.Sprintf("rprev-%d", i)), p, "预览").Clicked() {
										a.openMediaPreviewLocked(item)
									}
								}
								if PrimaryBtn(c.Key(fmt.Sprintf("rdl-%d", i)), p, "下载").Clicked() {
									a.enqueueItemLocked(item)
									a.currentTab = TabDownload
									a.dlFilter = DlFilterActive
								}
								if item.ShareID != "" {
									if OutlinedBtn(c.Key(fmt.Sprintf("rsave-%d", i)), p, "转存").Clicked() {
										it := item
										go func() {
											_, sec, _ := a.store.AccountSecret(it.Platform)
											ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
											defer cancel()
											err := a.resolver.SaveShareToDrive(ctx, it.Platform, sec, it, "")
											a.mu.Lock()
											if err != nil {
												a.setToastLocked("转存失败：" + err.Error())
											} else {
												a.setToastLocked("已转存到个人网盘根目录：" + it.Name)
											}
											a.mu.Unlock()
											a.invalidate()
										}()
									}
								}
								if item.URL != "" {
									if OutlinedBtn(c.Key(fmt.Sprintf("rcopy-%d", i)), p, "直链").Clicked() {
										mygo.Clipboard.WriteText(item.URL)
										a.setToastLocked("已复制直链地址")
									}
									if OutlinedBtn(c.Key(fmt.Sprintf("rcurl-%d", i)), p, "curl").Clicked() {
										mygo.Clipboard.WriteText(export.ToCurlCommand(item.URL, item.Name, item.Headers))
										a.setToastLocked("已复制 curl 下载命令（含请求头）")
									}
									if OutlinedBtn(c.Key(fmt.Sprintf("raria-%d", i)), p, "aria2").Clicked() {
										mygo.Clipboard.WriteText(export.ToAria2Command(item.URL, item.Name, item.Headers, 16))
										a.setToastLocked("已复制 aria2c 下载命令（含请求头）")
									}
								} else if item.Platform != "" && item.ID != "" {
									if OutlinedBtn(c.Key(fmt.Sprintf("rgetlink-%d", i)), p, "复制直链").Clicked() {
										it := item
										a.setToastLocked("正在获取「" + it.Name + "」高速直链…")
										go func() {
											_, sec, _ := a.store.AccountSecret(it.Platform)
											ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
											defer cancel()
											dl, hdrs, err := a.resolver.ResolveDownloadLink(ctx, sec, it)
											a.mu.Lock()
											if err != nil {
												a.setToastLocked("取链失败：" + err.Error())
											} else {
												mygo.Clipboard.WriteText(dl)
												if len(hdrs) > 0 {
													a.setToastLocked("已复制直链（部分网盘需携带请求头，建议优先用内置引擎下载）")
												} else {
													a.setToastLocked("已复制高速直链到剪贴板")
												}
											}
											a.mu.Unlock()
											a.invalidate()
										}()
									}
								}
							}
						})
					}
				})
			}
		})
	})
}
