package uiapp

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/jiayuxuan123/yunget-mygo/internal/community"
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
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		items, src, err := community.FetchAnnouncements(ctx, cfg.GitHubMirrorPrefix, cachePath)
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
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		posts, err := community.FetchRecentPosts(ctx)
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

// renderPhase2Modals 渲染社区直览、官方公告、分类书签与插件市场/回滚中心弹窗。
func (a *App) renderPhase2Modals(c *ui.Context, p Palette, cfg store.Settings) bool {
	// A. 分类书签与主页快捷方式弹窗（1:1 对齐 BookmarkScreen）
	if a.showBookmarks {
		bms := a.store.Bookmarks()
		a.renderModalShell(c, p, "bookmarks", 680, "网盘书签与主页快捷方式", func() { a.showBookmarks = false }, func() {
			// 新增书签区
			ui.Column(c).FillWidth().Padding(10).Gap(8).Radius(12).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
				ui.Text(c, "添加书签").FontSize(13).Bold().TextColor(p.OnSurface)
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					ui.TextInput(c.Key("bm-link"), &a.bmLinkInput).Placeholder("分享链接 / 完整文案…").Grow(1)
					ui.TextInput(c.Key("bm-pwd"), &a.bmPwdInput).Placeholder("提取码").Width(100)
				})
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c.Key("bm-title"), &a.bmTitleInput).Placeholder("标题（可选）").Grow(1)
					if FilterChip(c.Key("bm-pin-new"), p, "固定到解析主页", a.bmPinNew).Clicked() {
						a.bmPinNew = !a.bmPinNew
					}
					if PrimaryBtn(c.Key("bm-add-btn"), p, "保存书签").Disabled(strings.TrimSpace(a.bmLinkInput) == "").Clicked() {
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
				})
			})

			// 8 大分类筛选
			ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
				if FilterChip(c.Key("bmcat-all"), p, "全部", a.bmCategoryFilter == "" || a.bmCategoryFilter == "全部").Clicked() {
					a.bmCategoryFilter = "全部"
				}
				for _, cat := range store.PresetBookmarkCategories {
					cc := cat
					if FilterChip(c.Key("bmcat-"+cc), p, cc, a.bmCategoryFilter == cc).Clicked() {
						a.bmCategoryFilter = cc
					}
				}
			})

			ui.Scroll(c).FillWidth().Height(280).Children(func() {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					shown := 0
					for i, b := range bms {
						bm := b
						if a.bmCategoryFilter != "" && a.bmCategoryFilter != "全部" && bm.Category != a.bmCategoryFilter {
							continue
						}
						shown++
						ui.Row(c.Key(fmt.Sprintf("bmrow-%d", i))).FillWidth().Padding(8, 10).Gap(8).Radius(10).Background(p.Surface).Border(1, p.OutlineVariant).AlignItems(ui.Center).Children(func() {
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
		a.renderModalShell(c, p, "announcements", 640, "云取官方公告", func() { a.showAnnouncements = false }, func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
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
			ui.Scroll(c).FillWidth().Height(340).Children(func() {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					if len(a.announcements) == 0 && !a.announceBusy {
						ui.Text(c, "暂无公告内容，点击「刷新公告」拉取最新公告。").FontSize(12).TextColor(p.OnSurfaceVariant)
					}
					for i, item := range a.announcements {
						an := item
						read := a.store.IsAnnouncementRead(an.ID)
						ui.Column(c.Key(fmt.Sprintf("ann-%d", i))).FillWidth().Padding(12).Gap(6).Radius(12).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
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
					sess := mygo.NewSession("yunget-community")
					if wv, err := a.win.NewWebView(mygo.WebViewOptions{
						URL:  targetURL,
						Page: mygo.PageOptions{Session: sess},
					}); err == nil {
						a.communityWebView = wv
					}
				}
				if a.communityWebView != nil && !a.communityWebView.IsDestroyed() {
					ui.Box(c.Key("dcom-wv-box")).FillWidth().Height(480).Radius(12).Border(1, p.OutlineVariant).Clip().Children(func() {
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
	if a.showPluginMarket && a.pluginRepo != nil {
		sources := a.pluginRepo.ListSources()
		installed := a.pluginRepo.ListInstalled()
		instMap := map[string]plugin.InstalledRecord{}
		for _, r := range installed {
			instMap[r.ID] = r
		}
		a.renderModalShell(c, p, "pl-market", 740, "moejs 插件市场与回滚中心", func() { a.showPluginMarket = false }, func() {
			if a.marketStatus != "" {
				ui.Text(c, a.marketStatus).FontSize(12).TextColor(p.Primary)
			}
			if a.marketBusy {
				ui.Progress(c, -1).Label("正在同步插件源")
			}

			// 添加自定义插件源
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.TextInput(c.Key("mk-src-name"), &a.marketSrcNameInput).Placeholder("源名称（可选）").Width(140)
				ui.TextInput(c.Key("mk-src-url"), &a.marketSrcURLInput).Placeholder("插件源 plugins.json 地址 (https://...)").Grow(1)
				if TonalButton(c.Key("mk-src-add"), p, "添加源").Disabled(strings.TrimSpace(a.marketSrcURLInput) == "").Clicked() {
					if err := a.pluginRepo.AddSource(a.marketSrcNameInput, a.marketSrcURLInput, ""); err != nil {
						a.marketStatus = err.Error()
					} else {
						a.marketSrcNameInput = ""
						a.marketSrcURLInput = ""
						a.marketStatus = "已添加自定义插件源"
					}
				}
			})

			ui.Scroll(c).FillWidth().Height(360).Children(func() {
				ui.Column(c).FillWidth().Gap(12).Children(func() {
					ui.Textf(c, "插件源（%d 个）", len(sources)).FontSize(13).Bold().TextColor(p.OnSurface)
					for i, s := range sources {
						src := s
						idx := a.marketIndexes[src.ID]
						ui.Column(c.Key(fmt.Sprintf("mksrc-%d", i))).FillWidth().Padding(10).Gap(8).Radius(12).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Column(c).Grow(1).Gap(2).Children(func() {
									ui.Text(c, src.Name).FontSize(13).Bold().TextColor(p.OnSurface)
									ui.Text(c, src.IndexURL).FontSize(11).TextColor(p.OnSurfaceVariant)
								})
								if OutlinedBtn(c.Key(fmt.Sprintf("mkref-%d", i)), p, "拉取索引").Disabled(a.marketBusy).Clicked() {
									a.fetchMarketSourceLocked(src)
								}
								if src.ID != "official-yunget" {
									if OutlinedBtn(c.Key(fmt.Sprintf("mkdel-%d", i)), p, "移除").Clicked() {
										a.pluginRepo.RemoveSource(src.ID)
									}
								}
							})
							if idx != nil {
								for pi, mp := range idx.Plugins {
									pl := mp
									latest := pl.Latest()
									if latest == nil {
										continue
									}
									cur, hasCur := instMap[pl.ID]
									ui.Row(c.Key(fmt.Sprintf("mkp-%d-%d", i, pi))).FillWidth().Padding(8).Gap(8).Radius(8).Background(p.Surface).Border(1, p.OutlineVariant).AlignItems(ui.Center).Children(func() {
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
										if PrimaryBtn(c.Key(fmt.Sprintf("mkinst-%d-%d", i, pi)), p, btnLbl).Disabled(a.marketBusy).Clicked() {
											a.marketBusy = true
											a.marketStatus = "正在校验 SHA-256 并安装 " + pl.Name + "…"
											ver := *latest
											gm := cfg.GitHubMirrorPrefix
											sm := src.MirrorPrefix
											tl := src.TrustLevel
											go func() {
												ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
												defer cancel()
												rec, err := a.pluginRepo.InstallFromMarket(ctx, pl, ver, gm, sm, tl)
												a.mu.Lock()
												a.marketBusy = false
												if err != nil {
													a.marketStatus = "安装失败：" + err.Error()
												} else {
													a.marketStatus = fmt.Sprintf("已安装 %s v%s 并加载至 moejs 沙盒", rec.Name, rec.Version)
												}
												a.mu.Unlock()
												a.invalidate()
											}()
										}
									})
								}
							}
						})
					}

					HDivider(c, p)
					ui.Textf(c, "已安装持久插件（%d 个）", len(installed)).FontSize(13).Bold().TextColor(p.OnSurface)
					for i, r := range installed {
						rec := r
						canRollback := a.pluginRepo.HasRollback(rec.ID)
						ui.Row(c.Key(fmt.Sprintf("mkinsted-%d", i))).FillWidth().Padding(8, 10).Gap(8).Radius(10).Background(p.Surface).Border(1, p.OutlineVariant).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Textf(c, "%s v%s (%s)", rec.Name, rec.Version, rec.ID).FontSize(13).Bold().TextColor(p.OnSurface)
								ui.Textf(c, "来源：%s · SHA-256: %s", rec.SourceKind, rec.ScriptSHA256[:min(12, len(rec.ScriptSHA256))]).FontSize(11).TextColor(p.OnSurfaceVariant)
							})
							togLbl := "启用"
							if rec.Enabled {
								togLbl = "停用"
							}
							if OutlinedBtn(c.Key(fmt.Sprintf("mktog-%d", i)), p, togLbl).Clicked() {
								_ = a.pluginRepo.SetEnabled(rec.ID, !rec.Enabled)
							}
							if canRollback {
								if TonalButton(c.Key(fmt.Sprintf("mkrb-%d", i)), p, "回滚上一版").Clicked() {
									if rb, err := a.pluginRepo.Rollback(rec.ID); err != nil {
										a.marketStatus = "回滚失败：" + err.Error()
									} else {
										a.marketStatus = fmt.Sprintf("已回滚 %s 至 v%s", rb.Name, rb.Version)
									}
								}
							}
							if OutlinedBtn(c.Key(fmt.Sprintf("mkun-%d", i)), p, "卸载").Clicked() {
								a.pluginRepo.Uninstall(rec.ID)
								a.marketStatus = "已卸载插件：" + rec.Name
							}
						})
					}
				})
			})
		})
		return true
	}

	return false
}
