package uiapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	mobile "github.com/jiayuxuan123/yunget-mygo/internal/mygomobile"

	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

// renderMobileResolveTab 1:1 像素级对齐 ui-2.7.39-resolve-light.webp 与 ResolveScreen.kt。
func (a *App) renderMobileResolveTab(c *ui.Context, s M3Scheme, _ store.Settings) {
	isDirect := looksLikeDirectHTTP(a.rawInput)

	ui.Scroll(c.Key("mres-scroll")).Fill().Padding(10, 16, 24, 16).Children(func() {
		ui.Column(c).FillWidth().Gap(14).Children(func() {
			// 1. 解析链接主工作区（1:1 对齐 2.7.48 ResolveScreen.kt:532：color = surface，无灰底硬白块）
			ui.Column(c).FillWidth().Padding(14).Gap(10).Radius(16).Background(s.Surface).Children(func() {
				if a.clipboardCandidate != "" && a.clipboardCandidate != a.rawInput {
					ui.Row(c.Key("mres-clip")).FillWidth().Padding(10, 12).Gap(10).Radius(14).Background(s.PrimaryContainer).AlignItems(ui.Center).
						Transition(ui.ElementTransition{
							Enter: &ui.Motion{Collapse: true, Opacity: 0},
							Exit:  &ui.Motion{Collapse: true, Opacity: 0},
						}).Children(func() {
						ui.Icon(c, MatLinkHoriz).Size(20, 20).TextColor(s.OnPrimaryContainer)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "检测到剪贴板链接").FontSize(13).TextColor(s.OnPrimaryContainer)
							ui.Text(c, a.clipboardCandidate).FontSize(11).TextColor(colorAlpha(s.OnPrimaryContainer, 0.8))
						})
						if mobile.Ink(ui.ButtonBase(c.Key("mres-clip-go")).Height(34).Padding(0, 12).Radius(10).Background(s.Primary).Clip().Center()).Children(func() {
							ui.Text(c, "粘贴并解析").FontSize(12).TextColor(s.OnPrimary)
						}).Clicked() {
							cand := a.clipboardCandidate
							a.rawInput = cand
							a.clipboardCandidate = ""
							a.startResolveLocked(cand)
							a.pushMobilePage("resolve_result")
						}
						if mobile.Ink(ui.ButtonBase(c.Key("mres-clip-x")).Width(32).Height(32).Radius(16).Clip().Center()).Children(func() {
							ui.Icon(c, MatClose).Size(18, 18).TextColor(s.OnPrimaryContainer)
						}).Clicked() {
							a.clipboardCandidate = ""
						}
					})
				}

				// 单边框 OutlinedTextField（16dp 圆角，左上角浮动标签底色与 surface 一致）
				ui.Box(c).FillWidth().Padding(6, 0, 0, 0).Children(func() {
					ui.Row(c).FillWidth().Height(76).Padding(12, 12).Gap(10).Radius(16).Border(1, s.Outline).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, MatLinkHoriz).Size(20, 20).TextColor(s.OnSurfaceVariant)
						mIn := ui.TextInput(c.Key("mres-input"), &a.rawInput).Placeholder("粘贴分享链接、口令或直链").Background(ui.Transparent).Border(0, ui.Transparent).Grow(1)
						if mIn.Changed() || resolveLastAutoRawMap[a] != a.rawInput {
							resolveLastAutoRawMap[a] = a.rawInput
							if detected := parser.Detect(a.rawInput); detected != nil && detected.Password != "" {
								a.passcode = detected.Password
							}
						}
						if mIn.Submitted() && strings.TrimSpace(a.rawInput) != "" && !a.resolveBusy {
							a.startResolveLocked("")
							a.pushMobilePage("resolve_result")
						}
						if a.rawInput != "" {
							if mobile.Ink(ui.ButtonBase(c.Key("mres-clr")).Width(32).Height(32).Radius(16).Clip().Center()).Children(func() {
								ui.Icon(c, MatClose).Size(18, 18).TextColor(s.OnSurfaceVariant)
							}).Clicked() {
								a.rawInput = ""
								a.passcode = ""
								a.resolveErr = ""
							}
						}
					})
					ui.Box(c).Absolute().Top(0).Left(12).Padding(0, 4).Background(s.Surface).Children(func() {
						ui.Text(c, "分享链接 / 直链").FontSize(11).TextColor(s.OnSurfaceVariant)
					})
				})

				// 2.7.48 ResolveScreen.kt：FlowRow 单行快捷操作「粘贴」「扫码」「提取码」
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					if M3FilledTonalBtn(c.Key("mres-paste"), s, MatContentPaste, "粘贴").Clicked() {
						if txt := strings.TrimSpace(mygo.Clipboard.ReadText()); txt != "" {
							a.rawInput = txt
							a.resolveErr = ""
						} else {
							a.setToastLocked("剪贴板为空")
						}
					}
					if M3FilledTonalBtn(c.Key("mres-scan"), s, MatQrCodeScanner, "扫码").Clicked() {
						if txt := strings.TrimSpace(mygo.Clipboard.ReadText()); strings.HasPrefix(txt, "http") || strings.HasPrefix(txt, "magnet:") {
							a.rawInput = txt
							a.setToastLocked("已从剪贴板识别链接，确认后即可解析")
						} else {
							a.setToastLocked("支持系统相册/扫码识别链接后分享至云取直接解析")
						}
					}
					pwdLbl := "提取码"
					if strings.TrimSpace(a.passcode) != "" {
						pwdLbl = "已填提取码"
					}
					arrowIcon := MatArrowDown
					if a.mobileShowPwd || strings.TrimSpace(a.passcode) != "" {
						arrowIcon = MatArrowUp
					}
					if M3TextBtn(c.Key("mres-pwd-toggle"), s, MatKey, pwdLbl, arrowIcon).Clicked() {
						a.mobileShowPwd = !a.mobileShowPwd
					}
				})

				// 可折叠提取码输入框（带展开/收起流畅过渡动画）
				if a.mobileShowPwd || strings.TrimSpace(a.passcode) != "" {
					ui.Row(c.Key("mres-pwd-box")).FillWidth().Height(48).Padding(0, 12).Gap(8).Radius(12).Border(1, s.Outline).AlignItems(ui.Center).
						Transition(ui.ElementTransition{
							Enter: &ui.Motion{Collapse: true, Opacity: 0},
							Exit:  &ui.Motion{Collapse: true, Opacity: 0},
						}).Children(func() {
						ui.Icon(c, MatKey).Size(18, 18).TextColor(s.OnSurfaceVariant)
						ui.TextInput(c.Key("mres-pwd"), &a.passcode).Placeholder("提取码（自动识别，也可手动填写）").Background(ui.Transparent).Border(0, ui.Transparent).Grow(1)
						if a.passcode != "" {
							if mobile.Ink(ui.ButtonBase(c.Key("mres-pwd-clr")).Width(32).Height(32).Radius(16).Clip().Center()).Children(func() {
								ui.Icon(c, MatClose).Size(16, 16).TextColor(s.OnSurfaceVariant)
							}).Clicked() {
								a.passcode = ""
							}
						}
					})
				}

				if a.resolveErr != "" {
					ui.Row(c).FillWidth().Padding(14).Gap(12).Radius(16).Background(s.ErrorContainer).AlignItems(ui.Start).Children(func() {
						ui.Icon(c, MatErrorOutline).Size(22, 22).TextColor(s.OnErrorContainer)
						ui.Column(c).Grow(1).Gap(4).Children(func() {
							ui.Text(c, "解析未完成").FontSize(14).Bold().TextColor(s.OnErrorContainer)
							ui.Text(c, a.resolveErr).FontSize(13).TextColor(s.OnErrorContainer)
						})
					})
				}

				// 主操作按钮：48dp 高、24dp 胶囊圆角、鲜明主题蓝 #2A62AC
				ctaIcon := MatArrowForward
				ctaLabel := "开始解析"
				if isDirect {
					ctaIcon = MatDownload
					ctaLabel = "直接下载"
				}
				if a.resolveBusy {
					ctaLabel = "正在解析…"
				}
				if M3PrimaryBtn(c.Key("mres-go"), s, ctaIcon, ctaLabel).Clicked() {
					if strings.TrimSpace(a.rawInput) == "" {
						a.setToastLocked("请先粘贴分享链接或直链")
					} else if !a.resolveBusy {
						a.startResolveLocked("")
						a.pushMobilePage("resolve_result")
					}
				}
			})

			// 2. 主页快捷方式区块（1:1 对齐 ui-2.7.39-resolve-light.webp）
			bms := a.store.Bookmarks()
			var pinned []store.Bookmark
			for _, b := range bms {
				if b.HomePinned {
					pinned = append(pinned, b)
				}
			}

			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "快捷方式").FontSize(14).TextColor(s.OnSurface).Grow(1)
					if M3TextBtn(c.Key("mres-bm-mgr"), s, MatBookmarks, "管理", nil).Clicked() {
						a.pushMobilePage("bookmarks")
					}
				})

				if len(pinned) == 0 {
					ui.Row(c).FillWidth().Padding(14).Gap(12).Radius(14).Background(s.SurfaceContainerLow).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, MatAddToHomeScreen).Size(24, 24).TextColor(s.OnSurfaceVariant)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "还没有主页快捷方式").FontSize(14).TextColor(s.OnSurface)
							ui.Text(c, "在「收藏网盘链接」页长按一条收藏 → 添加到主页").FontSize(12).TextColor(s.OnSurfaceVariant)
						})
					})
				} else {
					const cols = 4
					for start := 0; start < len(pinned); start += cols {
						end := start + cols
						if end > len(pinned) {
							end = len(pinned)
						}
						rowItems := pinned[start:end]
						ui.Row(c.Key(fmt.Sprintf("mhs-row-%d", start))).FillWidth().Gap(10).Children(func() {
							for idx, bm := range rowItems {
								b := bm
								lbl := b.HomeLabel
								if lbl == "" {
									lbl = b.Title
								}
								tile := mobile.Ink(ui.ButtonBase(c.Key(fmt.Sprintf("mhs-%d-%d", start, idx))).Grow(1).Padding(12, 6).Radius(16).Background(s.SurfaceContainerLow).Clip().Center()).Children(func() {
									ui.Column(c).Gap(6).AlignItems(ui.Center).Children(func() {
										RenderPlatformLogo(c, s, b.Platform, "链", 36)
										ui.Text(c, lbl).FontSize(12).TextColor(s.OnSurface)
									})
								})
								if tile.Clicked() {
									a.rawInput = b.Link
									a.passcode = b.Password
									a.startResolveLocked(b.Link)
									a.pushMobilePage("resolve_result")
								}
							}
							for pad := len(rowItems); pad < cols; pad++ {
								ui.Box(c).Grow(1)
							}
						})
					}
				}
			})

			hist := a.store.History()
			if len(hist) > 0 {
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, "最近解析").FontSize(14).TextColor(s.OnSurface).Grow(1)
						if M3TextBtn(c.Key("mres-hist-all"), s, MatHistory, "全部历史", nil).Clicked() {
							a.pushMobilePage("history")
						}
					})
					M3TintedCard(c, s, 16, 4, func() {
						maxShow := len(hist)
						if maxShow > 3 {
							maxShow = 3
						}
						for i := 0; i < maxShow; i++ {
							h := hist[i]
							if i > 0 {
								M3Divider(c, s, 12, 12)
							}
							title := h.Title
							if title == "" {
								title = h.Input
							}
							row := ui.ButtonBase(c.Key(fmt.Sprintf("mres-h-%d", i))).FillWidth().Padding(10, 12).Radius(12).Children(func() {
								ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
									ui.Icon(c, MatLinkHoriz).Size(18, 18).TextColor(s.Primary)
									ui.Column(c).Grow(1).Gap(2).Children(func() {
										ui.Text(c, title).FontSize(14).TextColor(s.OnSurface)
										if h.PlatformLabel != "" {
											ui.Text(c, h.PlatformLabel).FontSize(11).TextColor(s.OnSurfaceVariant)
										}
									})
									ui.Icon(c, MatChevronRight).Size(18, 18).TextColor(s.OnSurfaceVariant)
								})
							})
							if row.Clicked() {
								a.rawInput = h.Input
								a.passcode = h.Passcode
								a.startResolveLocked(h.Input)
								a.pushMobilePage("resolve_result")
							}
						}
					})
				})
			}
		})
	})
}

// renderMobileResolveResultPage 全屏推入的解析结果页（对应原版 ShareDetailScreen.kt）。
func (a *App) renderMobileResolveResultPage(c *ui.Context, p Palette, dark bool) {
	s := ResolveMobileSchemeWithDynamic(a.store.Settings(), c.Theme().Dark, a.dynamicColorsCache)

	title := "解析结果"
	if a.resolvedSource != "" {
		title = a.resolvedSource
	}
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, title, nil, func() {
			if strings.TrimSpace(a.rawInput) != "" {
				starIcon := MatStarBorder
				if a.store.IsFavorite(a.rawInput) {
					starIcon = MatStar
				}
				favBtn := ui.ButtonBase(c.Key("mres-fav")).Width(42).Height(42).Radius(21).Center().Children(func() {
					ui.Icon(c, starIcon).Size(22, 22).TextColor(s.Primary)
				})
				if favBtn.Clicked() {
					favTitle := a.resolvedSource
					if len(a.resolvedItems) > 0 && strings.TrimSpace(a.resolvedItems[0].Name) != "" {
						favTitle = a.resolvedItems[0].Name
					}
					if a.store.ToggleFavorite(a.rawInput, a.passcode, favTitle, a.resolvedSource) {
						a.setToastLocked("已加入收藏")
					} else {
						a.setToastLocked("已取消收藏")
					}
				}
			}
		})

		ui.Scroll(c).Grow(1).FillWidth().Padding(8, 16, 24, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				if a.resolveBusy {
					M3Card(c, s, 16, 20, func() {
						ui.Progress(c, -1).Label("正在解析分享链接…")
						if a.resolveNotice != "" {
							ui.Text(c, a.resolveNotice).FontSize(13).TextColor(s.OnSurfaceVariant)
						}
					})
					return
				}
				if a.resolveErr != "" {
					ui.Row(c).FillWidth().Padding(14).Gap(12).Radius(16).Background(s.ErrorContainer).AlignItems(ui.Start).Children(func() {
						ui.Icon(c, MatErrorOutline).Size(22, 22).TextColor(s.OnErrorContainer)
						ui.Column(c).Grow(1).Gap(8).Children(func() {
							ui.Text(c, "解析失败").FontSize(14).Bold().TextColor(s.OnErrorContainer)
							ui.Text(c, a.resolveErr).FontSize(13).TextColor(s.OnErrorContainer)
							if M3FilledTonalBtn(c.Key("mres-retry"), s, MatRefresh, "重新解析").Clicked() {
								a.startResolveLocked("")
							}
						})
					})
					return
				}
				if a.resolveNotice != "" {
					ui.Text(c, a.resolveNotice).FontSize(12).TextColor(s.OnSurfaceVariant)
				}
				if len(a.resolvedItems) == 0 {
					M3Card(c, s, 16, 20, func() {
						ui.Text(c, "未解析到可下载的文件").FontSize(15).Bold().TextColor(s.OnSurface)
						ui.Text(c, "请返回检查链接或提取码，或在「网盘」页登录对应账号后再试。").FontSize(12).TextColor(s.OnSurfaceVariant)
					})
					return
				}

				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Grow(1).Padding(6, 12).Gap(8).Radius(14).Background(s.SurfaceContainerLow).Border(1, s.OutlineVariant).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, MatSearch).Size(18, 18).TextColor(s.OnSurfaceVariant)
						ui.TextInput(c.Key("mres-filter"), &a.resolveFilter).Placeholder("搜索文件名…").Grow(1)
					})
					if M3FilledTonalBtn(c.Key("mres-dl-all"), s, MatDownload, fmt.Sprintf("全部 (%d)", len(a.resolvedItems))).Clicked() {
						a.enqueueItemsAsyncLocked(a.resolvedItems, true, func() {
							a.pushMobilePage("")
						})
					}
				})

				q := strings.ToLower(strings.TrimSpace(a.resolveFilter))
				for i, it := range a.resolvedItems {
					item := it
					if q != "" && !strings.Contains(strings.ToLower(item.Name), q) {
						continue
					}
					M3Card(c.Key(fmt.Sprintf("mri-%d", i)), s, 16, 14, func() {
						ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Width(36).Height(36).Radius(10).Background(s.SurfaceContainerHigh).Center().Children(func() {
								ui.Icon(c, FileIconFor(item.Name, item.IsDir)).Size(20, 20).TextColor(s.Primary)
							})
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, item.Name).FontSize(14).TextColor(s.OnSurface)
								ui.Textf(c, "%s · %s", FormatBytes(item.Size), item.Platform).FontSize(12).TextColor(s.OnSurfaceVariant)
							})
						})
						if !item.IsDir {
							ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
								if M3FilledTonalBtn(c.Key(fmt.Sprintf("mridl-%d", i)), s, MatDownload, "高速下载").Clicked() {
									a.resolveAndEnqueueLocked(item, true, func() {
										a.pushMobilePage("")
									})
								}
								if isPreviewableImage(item.Name) {
									if MobileSubtlePillBtn(c.Key(fmt.Sprintf("mriprev-%d", i)), p, dark, "预览").Clicked() {
										a.openMediaPreviewLocked(item)
									}
								}
								if item.ShareID != "" {
									if MobileSubtlePillBtn(c.Key(fmt.Sprintf("mrisave-%d", i)), p, dark, "转存").Clicked() {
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
												a.setToastLocked("已转存到个人网盘")
											}
											a.mu.Unlock()
											a.invalidate()
										}()
									}
								}
								if item.URL != "" || (item.Platform != "" && item.ID != "") {
									if MobileSubtlePillBtn(c.Key(fmt.Sprintf("mriexp-%d", i)), p, dark, "直链 / 推PC").Clicked() {
										itCopy := item
										a.exportLinkItem = &itCopy
										a.pushMobilePage("link_export")
									}
								}
							})
						}
					})
				}
			})
		})
	})
}
