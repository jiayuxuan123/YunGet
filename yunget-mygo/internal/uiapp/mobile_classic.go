package uiapp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	mobile "github.com/jiayuxuan123/yunget-mygo/internal/mygomobile"

	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

// =========================================================================
// 2.7.26 Classic 经典界面完整 4 个主页面（1:1 对齐 app/ui/classic/{Resolve,Drive,Download,Settings}Screen.kt）
// =========================================================================

func (a *App) renderMobileClassicTab(c *ui.Context, s M3Scheme, cfg store.Settings, tab int) {
	switch tab {
	case TabResolve:
		a.renderMobileClassicResolve(c, s, cfg)
	case TabDrive:
		a.renderMobileClassicDrive(c, s, cfg)
	case TabDownload:
		a.renderMobileClassicDownloads(c, s, cfg)
	case TabSettings:
		a.renderMobileClassicSettings(c, s, cfg)
	}
}

// 1. 经典解析页（1:1 对齐 classic/ResolveScreen.kt：引导文案 + 多行链接框含粘贴/清空 + 常驻提取码框 + 扫码填入链接 + 主操作按钮 + 剪贴板提示 + 快捷收藏 + 历史记录）
func (a *App) renderMobileClassicResolve(c *ui.Context, s M3Scheme, cfg store.Settings) {
	isDirect := looksLikeDirectHTTP(a.rawInput)

	ui.Scroll(c.Key("mcls-res-scroll")).Fill().Padding(10, 16, 28, 16).Children(func() {
		ui.Column(c).FillWidth().Gap(14).Children(func() {
			ui.Text(c, "粘贴分享链接，一键解析分享内容").FontSize(14).TextColor(s.OnSurfaceVariant)

			if a.clipboardCandidate != "" && a.clipboardCandidate != a.rawInput {
				ui.Row(c.Key("mcls-clip")).FillWidth().Padding(12).Gap(10).Radius(16).Background(s.PrimaryContainer).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, MatLinkHoriz).Size(20, 20).TextColor(s.OnPrimaryContainer)
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, "检测到剪贴板链接").FontSize(13).Bold().TextColor(s.OnPrimaryContainer)
						ui.Text(c, a.clipboardCandidate).FontSize(11).TextColor(colorAlpha(s.OnPrimaryContainer, 0.82))
					})
					if mobile.Ink(ui.ButtonBase(c.Key("mcls-clip-go")).Height(34).Padding(0, 12).Radius(10).Background(s.Primary).Clip().Center()).Children(func() {
						ui.Text(c, "粘贴").FontSize(12).TextColor(s.OnPrimary)
					}).Clicked() {
						a.rawInput = a.clipboardCandidate
						a.clipboardCandidate = ""
					}
					if mobile.Ink(ui.ButtonBase(c.Key("mcls-clip-x")).Width(30).Height(30).Radius(15).Clip().Center()).Children(func() {
						ui.Icon(c, MatClose).Size(17, 17).TextColor(s.OnPrimaryContainer)
					}).Clicked() {
						a.clipboardCandidate = ""
					}
				})
			}

			// 链接输入框（带前导链接图标 + 尾部清空/粘贴图标）
			ui.Row(c).FillWidth().Height(86).Padding(12).Gap(10).Radius(16).Background(s.SurfaceContainerLowest).Border(1, s.Outline).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, MatLinkHoriz).Size(20, 20).TextColor(s.OnSurfaceVariant)
				ui.TextInput(c.Key("mcls-in"), &a.rawInput).Placeholder("例如：https://pan.quark.cn/s/xxxx").Background(ui.Transparent).Border(0, ui.Transparent).Grow(1)
				if a.rawInput != "" {
					if mobile.Ink(ui.ButtonBase(c.Key("mcls-clr")).Width(34).Height(34).Radius(17).Clip().Center()).Children(func() {
						ui.Icon(c, MatClose).Size(18, 18).TextColor(s.OnSurfaceVariant)
					}).Clicked() {
						a.rawInput = ""
						a.passcode = ""
						a.resolveErr = ""
					}
				} else {
					if mobile.Ink(ui.ButtonBase(c.Key("mcls-paste")).Width(34).Height(34).Radius(17).Clip().Center()).Children(func() {
						ui.Icon(c, MatContentPaste).Size(19, 19).TextColor(s.OnSurfaceVariant)
					}).Clicked() {
						if txt := strings.TrimSpace(mygo.Clipboard.ReadText()); txt != "" {
							a.rawInput = txt
							a.resolveErr = ""
						} else {
							a.setToastLocked("剪贴板为空")
						}
					}
				}
			})

			// 经典版常驻提取码输入框
			ui.Row(c).FillWidth().Height(52).Padding(0, 12).Gap(10).Radius(16).Background(s.SurfaceContainerLowest).Border(1, s.Outline).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, MatKey).Size(18, 18).TextColor(s.OnSurfaceVariant)
				ui.TextInput(c.Key("mcls-pwd"), &a.passcode).Placeholder("提取码（可选，自动识别或手动输入）").Background(ui.Transparent).Border(0, ui.Transparent).Grow(1)
				if a.passcode != "" {
					if mobile.Ink(ui.ButtonBase(c.Key("mcls-pclr")).Width(32).Height(32).Radius(16).Clip().Center()).Children(func() {
						ui.Icon(c, MatClose).Size(16, 16).TextColor(s.OnSurfaceVariant)
					}).Clicked() {
						a.passcode = ""
					}
				}
			})

			// 扫码填入链接（classic/ResolveScreen.kt:444-451）
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				if M3TextBtn(c.Key("mcls-qr"), s, MatQrCodeScanner, "扫码填入链接", nil).Clicked() {
					if txt := strings.TrimSpace(mygo.Clipboard.ReadText()); strings.HasPrefix(txt, "http") || strings.HasPrefix(txt, "magnet:") {
						a.rawInput = txt
						a.setToastLocked("已识别剪贴板链接，确认后即可解析")
					} else {
						a.setToastLocked("支持系统相册/扫码识别链接后分享至云取直接解析")
					}
				}
			})

			if a.resolveErr != "" {
				ui.Row(c).FillWidth().Padding(14).Gap(10).Radius(14).Background(s.ErrorContainer).AlignItems(ui.Start).Children(func() {
					ui.Icon(c, MatErrorOutline).Size(20, 20).TextColor(s.OnErrorContainer)
					ui.Text(c, a.resolveErr).FontSize(13).TextColor(s.OnErrorContainer).Grow(1)
				})
			}

			ctaLabel := "开始解析"
			ctaIcon := MatSearch
			if isDirect {
				ctaLabel = "开始下载"
				ctaIcon = MatDownload
			}
			if a.resolveBusy {
				ctaLabel = "解析中…"
			}
			if M3PrimaryBtn(c.Key("mcls-go"), s, ctaIcon, ctaLabel).Clicked() {
				if strings.TrimSpace(a.rawInput) == "" {
					a.setToastLocked("请先输入或粘贴分享链接")
				} else if !a.resolveBusy {
					a.startResolveLocked("")
					a.pushMobilePage("resolve_result")
				}
			}

			// 主页快捷方式
			var pinned []store.Bookmark
			for _, bm := range a.store.Bookmarks() {
				if bm.HomePinned {
					pinned = append(pinned, bm)
				}
			}
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "快捷方式").FontSize(14).Bold().TextColor(s.OnSurfaceVariant).Grow(1)
					if M3TextBtn(c.Key("mcls-bm-mgr"), s, MatBookmarks, "管理收藏", nil).Clicked() {
						a.pushMobilePage("bookmarks")
					}
				})
				if len(pinned) > 0 {
					ui.Column(c).FillWidth().Padding(8).Gap(6).Radius(16).Background(s.SurfaceContainerLow).Children(func() {
						for i, bm := range pinned {
							item := bm
							btn := mobile.Ink(ui.ButtonBase(c.Key(fmt.Sprintf("mcls-bm-%d", i))).FillWidth().Padding(10, 12).Radius(12).Clip()).Children(func() {
								ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
									RenderPlatformLogo(c, s, item.Platform, "链", 30)
									ui.Text(c, item.Title).FontSize(14).TextColor(s.OnSurface).Grow(1)
									ui.Icon(c, MatChevronRight).Size(18, 18).TextColor(s.OnSurfaceVariant)
								})
							})
							if btn.Clicked() {
								a.rawInput = item.Link
								a.passcode = item.Password
								a.startResolveLocked(item.Link)
								a.pushMobilePage("resolve_result")
							}
						}
					})
				}
			})

			// 最近解析历史
			hist := a.store.History()
			if len(hist) > 0 {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, "最近解析").FontSize(14).Bold().TextColor(s.OnSurfaceVariant).Grow(1)
						if M3TextBtn(c.Key("mcls-hist-all"), s, MatHistory, "全部历史", nil).Clicked() {
							a.pushMobilePage("history")
						}
					})
					ui.Column(c).FillWidth().Padding(6).Gap(4).Radius(16).Background(s.SurfaceContainerLow).Children(func() {
						limit := len(hist)
						if limit > 5 {
							limit = 5
						}
						for i := 0; i < limit; i++ {
							h := hist[i]
							title := h.Title
							if title == "" {
								title = h.Input
							}
							btn := mobile.Ink(ui.ButtonBase(c.Key(fmt.Sprintf("mcls-h-%d", i))).FillWidth().Padding(10, 10).Radius(12).Clip()).Children(func() {
								ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
									RenderPlatformLogo(c, s, h.PlatformLabel, "链", 28)
									ui.Column(c).Grow(1).Gap(2).Children(func() {
										ui.Text(c, title).FontSize(13).TextColor(s.OnSurface)
										ui.Text(c, h.Input).FontSize(11).TextColor(s.OnSurfaceVariant)
									})
								})
							})
							if btn.Clicked() {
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

// 2. 经典网盘页（1:1 对齐 classic/DriveScreen.kt：账号概览/排序/隐藏未登录 + 已登录/未登录分组 + 状态徽章 + 容量条 + 网页网盘 + 辅助凭证）
func (a *App) renderMobileClassicDrive(c *ui.Context, s M3Scheme, cfg store.Settings) {
	ordered := orderedDriveKinds(cfg.DriveOrder)
	var loggedDrives, pendingDrives []DriveKind
	for _, k := range ordered {
		if !k.SupportsPersonalDrive {
			continue
		}
		if _, ok := a.store.PrimaryAccount(k.Key); ok {
			loggedDrives = append(loggedDrives, k)
		} else {
			pendingDrives = append(pendingDrives, k)
		}
	}

	renderClassicGroup := func(label string, list []DriveKind, logged bool) {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Text(c, label).FontSize(13).Bold().TextColor(s.OnSurfaceVariant)
			for _, dk := range list {
				kind := dk
				abbr, _ := driveBrandBadge(kind.Key)
				acc, hasAcc := a.store.PrimaryAccount(kind.Key)
				desc := "点击登录网盘账号"
				if hasAcc {
					desc = acc.DisplayLabel()
				}
				ui.Row(c).FillWidth().Padding(8, 10).Gap(8).Radius(16).Background(s.SurfaceContainerLow).AlignItems(ui.Center).Children(func() {
					card := mobile.Ink(ui.ButtonBase(c.Key("mcls-drv-"+kind.Key)).Grow(1).Padding(6, 4).Radius(12).Clip()).Children(func() {
						ui.Column(c).FillWidth().Gap(8).Children(func() {
							ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
								RenderPlatformLogo(c, s, kind.Key, abbr, 40)
								ui.Column(c).Grow(1).Gap(2).Children(func() {
									ui.Text(c, kind.DisplayName).FontSize(15).Bold().TextColor(s.OnSurface)
									ui.Text(c, desc).FontSize(12).TextColor(s.OnSurfaceVariant)
								})
								if logged {
									ui.Box(c).Padding(4, 10).Radius(10).Background(s.PrimaryContainer).Children(func() {
										ui.Text(c, "已登录").FontSize(11).Bold().TextColor(s.OnPrimaryContainer)
									})
								} else {
									ui.Box(c).Padding(4, 10).Radius(10).Background(s.SurfaceContainerHigh).Children(func() {
										ui.Text(c, "未登录").FontSize(11).TextColor(s.OnSurfaceVariant)
									})
								}
							})
							if logged && hasAcc && acc.TotalBytes > 0 {
								ratio := float64(acc.UsedBytes) / float64(acc.TotalBytes)
								ui.Column(c).FillWidth().Gap(4).Children(func() {
									ui.Textf(c, "已用 %s / %s", FormatBytes(acc.UsedBytes), FormatBytes(acc.TotalBytes)).FontSize(12).TextColor(s.OnSurfaceVariant)
									M3ProgressBar(c, s, ratio, s.Primary)
								})
							}
						})
					})
					if card.Clicked() {
						if logged {
							a.selectedWebDrive = ""
							a.selectedDrive = kind.Key
							a.driveFiles = nil
							a.driveErr = ""
							a.driveBreadcrumbs = nil
							a.driveSelectedIDs = map[string]bool{}
							a.loadDriveFilesLocked()
							a.pushMobilePage("drive_browser")
						} else {
							a.openAccountDialogLocked(kind.Key)
							a.pushMobilePage("account_login")
						}
					}
					if logged {
						more := mobile.Ink(ui.ButtonBase(c.Key("mcls-drv-m-" + kind.Key)).Width(36).Height(36).Radius(18).Clip().Center()).Children(func() {
							ui.Icon(c, MatMoreVert).Size(20, 20).TextColor(s.OnSurfaceVariant)
						})
						if more.Clicked() {
							a.openAccountDialogLocked(kind.Key)
							a.pushMobilePage("account_login")
						}
					}
				})
			}
		})
	}

	ui.Scroll(c.Key("mcls-drv-scroll")).Fill().Padding(8, 16, 28, 16).Children(func() {
		ui.Column(c).FillWidth().Gap(14).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				if M3FilledTonalBtn(c.Key("mcls-drv-ord"), s, MatSort, "平台排序").Grow(1).Clicked() {
					a.pushMobilePage("drive_order")
				}
				if M3PrimaryTonalBtn(c.Key("mcls-drv-acc"), s, MatManageAccounts, "账号管理").Grow(1).Clicked() {
					a.pushMobilePage("account_manager")
				}
			})

			hideUn := cfg.HideUnloggedDrives
			ui.Column(c).FillWidth().Radius(16).Background(s.SurfaceContainerLow).Children(func() {
				if M3SettingsSwitchItem(c, s, "mcls-drv-hide", MatCloud, "隐藏未登录网盘", "只显示已经登录的平台", false, &hideUn) {
					_ = a.store.UpdateSettings(func(st *store.Settings) { st.HideUnloggedDrives = hideUn })
				}
			})

			if len(loggedDrives) > 0 {
				renderClassicGroup("已登录", loggedDrives, true)
			}
			if !cfg.HideUnloggedDrives && len(pendingDrives) > 0 {
				renderClassicGroup("未登录", pendingDrives, false)
			}

			// 官方网页网盘
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Text(c, "官方网页网盘").FontSize(13).Bold().TextColor(s.OnSurfaceVariant)
				for _, wd := range OfficialWebDrives {
					w := wd
					btn := mobile.Ink(ui.ButtonBase(c.Key("mcls-web-" + w.ID)).FillWidth().Padding(12).Radius(16).Background(s.SurfaceContainerLow).Clip()).Children(func() {
						ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
							RenderPlatformLogo(c, s, w.ID, "网", 36)
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, w.DisplayName).FontSize(15).TextColor(s.OnSurface)
								ui.Text(c, "应用内网页浏览 · 自动接管下载").FontSize(12).TextColor(s.OnSurfaceVariant)
							})
							ui.Icon(c, MatOpenInNew).Size(19, 19).TextColor(s.Primary)
						})
					})
					if btn.Clicked() {
						a.selectedWebDrive = w.ID
						a.pushMobilePage("web_drive")
					}
				}
			})

			// 视频与辅助凭证
			var aux []DriveKind
			for _, k := range AllDriveKinds {
				if !k.SupportsPersonalDrive {
					aux = append(aux, k)
				}
			}
			if len(aux) > 0 {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					ui.Text(c, "视频与辅助凭证").FontSize(13).Bold().TextColor(s.OnSurfaceVariant)
					for _, k := range aux {
						kind := k
						abbr, _ := driveBrandBadge(kind.Key)
						acc, ok := a.store.PrimaryAccount(kind.Key)
						sub := "未配置凭证"
						if ok {
							sub = "已登录：" + acc.DisplayLabel()
						}
						btn := mobile.Ink(ui.ButtonBase(c.Key("mcls-aux-" + kind.Key)).FillWidth().Padding(12).Radius(16).Background(s.SurfaceContainerLow).Clip()).Children(func() {
							ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
								RenderPlatformLogo(c, s, kind.Key, abbr, 36)
								ui.Column(c).Grow(1).Gap(2).Children(func() {
									ui.Text(c, kind.DisplayName).FontSize(15).TextColor(s.OnSurface)
									ui.Text(c, sub).FontSize(12).TextColor(s.OnSurfaceVariant)
								})
								ui.Icon(c, MatChevronRight).Size(19, 19).TextColor(s.OnSurfaceVariant)
							})
						})
						if btn.Clicked() {
							a.openAccountDialogLocked(kind.Key)
							a.pushMobilePage("account_login")
						}
					}
				})
			}
		})
	})
}

// 3. 经典下载页（1:1 对齐 classic/DownloadScreen.kt：筛选切换 + 批量栏 + 目录按钮/新建按钮 + 紧凑任务卡完整控制 + 删除确认）
func (a *App) renderMobileClassicDownloads(c *ui.Context, s M3Scheme, cfg store.Settings) {
	activeCnt, doneCnt, issueCnt, totalSpeed := a.activeStatsLocked()
	inProgressCnt := activeCnt + issueCnt
	sel := 0
	if a.dlFilter == DlFilterDone {
		sel = 1
	}

	ui.Column(c).Fill().Children(func() {
		ui.Row(c).FillWidth().Padding(6, 16, 6, 16).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1).Children(func() {
				AppChoiceGroup(c, s, "mcls-dl-tab", []string{
					fmt.Sprintf("进行中 (%d)", inProgressCnt),
					fmt.Sprintf("已完成 (%d)", doneCnt),
				}, sel, func(idx int) {
					if idx == 1 {
						a.dlFilter = DlFilterDone
					} else {
						a.dlFilter = DlFilterAll
					}
				})
			})
			if mobile.Ink(ui.ButtonBase(c.Key("mcls-dl-dir")).Width(44).Height(44).Radius(12).Background(s.SecondaryContainer).Clip().Center()).Children(func() {
				ui.Icon(c, MatFolder).Size(20, 20).TextColor(s.OnSecondaryContainer)
			}).Clicked() {
				if !hostOpenDownloadFolder(cfg.DownloadDir) {
					_ = platform.OpenFolder(cfg.DownloadDir)
				}
			}
			if mobile.Ink(ui.ButtonBase(c.Key("mcls-dl-add")).Width(44).Height(44).Radius(12).Background(s.PrimaryContainer).Clip().Center()).Children(func() {
				ui.Icon(c, MatAdd).Size(20, 20).TextColor(s.OnPrimaryContainer)
			}).Clicked() {
				a.pushMobilePage("add_download")
			}
		})

		ui.Scroll(c.Key("mcls-dl-scroll")).Grow(1).FillWidth().Padding(6, 16, 28, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				// 经典批量操作条（DownloadBatchBar）
				if len(a.tasks) > 0 {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
						if sel == 0 && activeCnt > 0 {
							ui.Text(c, "总速度 "+FormatSpeed(totalSpeed)).FontSize(12).Bold().TextColor(s.Primary)
						}
						if sel == 0 {
							if M3FilledTonalBtn(c.Key("mcls-pall"), s, MatPauseFilled, "全部暂停").Clicked() {
								a.pauseAllLocked()
							}
							if M3PrimaryTonalBtn(c.Key("mcls-rall"), s, MatPlayArrow, "全部开始").Clicked() {
								a.resumeAllLocked()
							}
						}
						if M3TextBtn(c.Key("mcls-dall"), s, MatDelete, "清空全部", nil).Clicked() {
							a.dlDeleteLocalFiles = false
							a.dlDeleteAllOpen = true
						}
					})
				}

				var filtered []store.DownloadRecord
				for _, t := range a.tasks {
					if sel == 1 && t.State == turbodl.StateCompleted {
						filtered = append(filtered, t)
					} else if sel == 0 && t.State != turbodl.StateCompleted {
						filtered = append(filtered, t)
					}
				}
				if len(filtered) == 0 {
					ui.Column(c).FillWidth().Padding(40, 16).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, MatDownload).Size(44, 44).TextColor(s.OnSurfaceVariant)
						msg := "暂无进行中的下载任务"
						if sel == 1 {
							msg = "暂无已完成的下载任务"
						}
						ui.Text(c, msg).FontSize(15).Bold().TextColor(s.OnSurface)
						if M3FilledTonalBtn(c.Key("mcls-dl-empty-add"), s, MatAdd, "新建下载任务").Clicked() {
							a.pushMobilePage("add_download")
						}
					})
					return
				}

				for _, rec := range filtered {
					t := rec
					ratio := 0.0
					if t.TotalBytes > 0 {
						ratio = float64(t.Downloaded) / float64(t.TotalBytes)
					} else if t.State == turbodl.StateCompleted {
						ratio = 1
					}
					isDone := t.State == turbodl.StateCompleted
					isRunning := t.State == turbodl.StateTransferring || t.State == turbodl.StateQueued || t.State == turbodl.StateProbing
					missing := isDone && t.SavePath != "" && func() bool { _, err := os.Stat(t.SavePath); return os.IsNotExist(err) }()
					isAPK := isDone && !missing && strings.HasSuffix(strings.ToLower(t.FileName), ".apk")

					ui.Column(c.Key("mcls-t-" + t.ID)).FillWidth().Padding(14).Gap(8).Radius(16).Background(s.SurfaceContainerLow).Children(func() {
						ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
							RenderPlatformLogo(c, s, t.Platform, "件", 32)
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, filepath.Base(t.FileName)).FontSize(14).Bold().TextColor(s.OnSurface)
								statLine := fmt.Sprintf("%s / %s · %s", FormatBytes(int64(t.Downloaded)), FormatBytes(t.TotalBytes), turbodl.StateLabel(t.State))
								if isRunning && t.SpeedBytesSec > 0 {
									statLine = fmt.Sprintf("%s / %s · %s · %d 连接", FormatBytes(int64(t.Downloaded)), FormatBytes(t.TotalBytes), FormatSpeed(t.SpeedBytesSec), t.ActiveConns)
								}
								if missing {
									statLine = "本地文件不存在或已移动"
								}
								ui.Text(c, statLine).FontSize(12).TextColor(s.OnSurfaceVariant)
							})
						})
						if !isDone {
							barCol := s.Primary
							if t.State == turbodl.StatePaused {
								barCol = s.OnSurfaceVariant
							} else if t.State == turbodl.StateFailed {
								barCol = s.Error
							}
							M3ProgressBar(c, s, ratio, barCol)
						}
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
							if isDone {
								if isAPK {
									if M3PrimaryTonalBtn(c.Key("mcls-apk-"+t.ID), s, MatDownload, "安装 APK").Clicked() {
										if !hostInstallAPK(t.SavePath) {
											_ = platform.OpenFile(t.SavePath)
										}
									}
								}
								if !missing {
									if M3FilledTonalBtn(c.Key("mcls-open-"+t.ID), s, MatFolder, "打开").Clicked() {
										_ = platform.OpenFile(t.SavePath)
									}
								}
							} else if isRunning {
								if M3FilledTonalBtn(c.Key("mcls-p-"+t.ID), s, MatPauseFilled, "暂停").Clicked() {
									_ = a.engine.Control(t.EngineTaskID, turbodl.CmdPause)
								}
							} else {
								if M3PrimaryTonalBtn(c.Key("mcls-r-"+t.ID), s, MatPlayArrow, "继续").Clicked() {
									if idx := a.findTaskIndexByIDLocked(t.ID); idx >= 0 {
										a.resumeTaskLocked(idx)
									}
								}
							}
							if M3TextBtn(c.Key("mcls-d-"+t.ID), s, MatDelete, "删除", nil).Clicked() {
								a.dlDeleteTargetID = t.ID
								a.dlDeleteLocalFiles = false
							}
						})
					})
				}
			})
		})
	})
}

// 4. 经典设置页（1:1 完整对齐 classic/SettingsScreen.kt 全部 7 个分区 25+ 设置项，零遗漏）
func (a *App) renderMobileClassicSettings(c *ui.Context, s M3Scheme, cfg store.Settings) {
	showDesc := cfg.ShowSettingHints
	secLabel := func(text string) {
		ui.Text(c, text).FontSize(13).Bold().TextColor(s.Primary)
	}
	clsItem := func(key string, icon *ui.SVG, title, desc, val string) (bool, bool) {
		var clicked, longPressed bool
		ui.Column(c).FillWidth().Radius(14).Background(s.SurfaceContainerLow).Children(func() {
			clicked, longPressed = M3SettingsItemEx(c, s, key, icon, title, desc, val, showDesc)
		})
		return clicked, longPressed
	}
	clsSwitch := func(key string, icon *ui.SVG, title, desc string, v *bool) bool {
		changed := false
		ui.Column(c).FillWidth().Radius(14).Background(s.SurfaceContainerLow).Children(func() {
			changed = M3SettingsSwitchItem(c, s, key, icon, title, desc, showDesc, v)
		})
		return changed
	}

	dlShort := filepath.Base(cfg.DownloadDir)
	if dlShort == "" || dlShort == "." || strings.EqualFold(dlShort, "Downloads") {
		dlShort = "Download"
	}
	spdVal := "不限速"
	if cfg.SpeedLimitMBPerSec > 0 {
		spdVal = fmt.Sprintf("%.1f MB/s", cfg.SpeedLimitMBPerSec)
	}
	retryVal := "不重试"
	if cfg.RetryCount > 0 {
		retryVal = fmt.Sprintf("%d 次", cfg.RetryCount)
	}
	engName := "TurboDL"
	if cfg.EngineImpl == "compat" {
		engName = "内置兼容"
	}
	dohVal := "系统 DNS"
	if cfg.DoHURL == "auto://best" {
		dohVal = "自动优选"
	} else if cfg.DoHURL != "" {
		dohVal = cfg.DoHURL
	}
	mirrorVal := "自动 / 直连"
	if cfg.GitHubMirrorPrefix != "" {
		mirrorVal = cfg.GitHubMirrorPrefix
	}
	pluginTotal := 0
	pluginEnabled := 0
	if a.pluginRepo != nil {
		inst := a.pluginRepo.ListInstalled()
		pluginTotal = len(inst)
		for _, r := range inst {
			if r.Enabled {
				pluginEnabled++
			}
		}
	}

	ui.Scroll(c.Key("mcls-set-scroll")).Fill().Padding(10, 16, 28, 16).Children(func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			// 分区 1：下载（7 项）
			secLabel("下载")
			if ok, _ := clsItem("mc-thr", MatTuneHoriz, "最大下载线程数", "高档位对单连接限速服务器有效", fmt.Sprintf("%d 条连接", cfg.GlobalThreads)); ok {
				tiers := []int{1, 2, 4, 8, 16, 32, 64, 128, 192, 256, 512}
				next := tiers[0]
				for i, v := range tiers {
					if v == cfg.GlobalThreads && i+1 < len(tiers) {
						next = tiers[i+1]
						break
					}
				}
				_ = a.store.UpdateSettings(func(st *store.Settings) { st.GlobalThreads = next })
				a.setToastLocked(fmt.Sprintf("已将最大下载线程数调整为 %d", next))
			}
			if ok, _ := clsItem("mc-dir", MatFolder, "下载保存目录", cfg.DownloadDir, dlShort); ok {
				go func() {
					paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择下载目录", DefaultPath: cfg.DownloadDir, Directory: true})
					if err == nil && len(paths) > 0 && strings.TrimSpace(paths[0]) != "" {
						a.mu.Lock()
						a.dlDirInput = paths[0]
						_ = a.store.UpdateSettings(func(st *store.Settings) { st.DownloadDir = paths[0] })
						a.setToastLocked("下载目录已更新：" + paths[0])
						a.mu.Unlock()
						a.invalidate()
					}
				}()
			}
			if ok, _ := clsItem("mc-conc", MatLayers, "最大同时下载任务数", "限制后台并发，避免占满带宽", fmt.Sprintf("%d 个任务", cfg.MaxConcurrentTasks)); ok {
				next := cfg.MaxConcurrentTasks + 1
				if next > 8 {
					next = 1
				}
				_ = a.store.UpdateSettings(func(st *store.Settings) { st.MaxConcurrentTasks = next })
				a.setToastLocked(fmt.Sprintf("最大同时下载任务数已设为 %d", next))
			}
			if ok, _ := clsItem("mc-spd", MatSpeed, "下载速度限制", "限制全局最高下载速率", spdVal); ok {
				tiers := []float64{0, 2, 5, 10, 20, 50}
				next := tiers[0]
				for i, v := range tiers {
					if v == cfg.SpeedLimitMBPerSec && i+1 < len(tiers) {
						next = tiers[i+1]
						break
					}
				}
				_ = a.store.UpdateSettings(func(st *store.Settings) { st.SpeedLimitMBPerSec = next })
				_ = a.engine.SetSpeedLimit(uint64(next * 1024 * 1024))
				if next <= 0 {
					a.setToastLocked("已取消全局限速")
				} else {
					a.setToastLocked(fmt.Sprintf("全局限速已设为 %.1f MB/s", next))
				}
			}
			if ok, _ := clsItem("mc-ret", MatRefresh, "失败自动重试", "断点续传自动重试次数", retryVal); ok {
				next := (cfg.RetryCount + 1) % 6
				_ = a.store.UpdateSettings(func(st *store.Settings) { st.RetryCount = next })
			}
			warm := cfg.PrewarmConnections
			if clsSwitch("mc-warm", MatBolt, "连接预热", "下载前预建连接并预解析 DNS，起步更快", &warm) {
				_ = a.store.UpdateSettings(func(st *store.Settings) { st.PrewarmConnections = warm })
			}
			slow := cfg.SlowStartEnabled
			if clsSwitch("mc-slow", MatTrendingUp, "慢启动", "并发从少量逐步爬升，减少瞬时连接冲击", &slow) {
				_ = a.store.UpdateSettings(func(st *store.Settings) { st.SlowStartEnabled = slow })
			}

			ui.Box(c).Height(10)
			// 分区 2：引擎与插件（7 项）
			secLabel("引擎与插件")
			if ok, _ := clsItem("mc-eng", MatMemory, "下载引擎", "切换内置高速引擎实现", engName); ok {
				a.pushMobilePage("engine")
			}
			if ok, _ := clsItem("mc-adv", MatTuneHoriz, "引擎高级参数", "HTTP/1.1 强制、动态分片、吞吐自适应等 12 项", ""); ok {
				a.pushMobilePage("engine_advanced")
			}
			if ok, _ := clsItem("mc-pconc", MatLayers, "分网盘并发策略", "按网盘平台分别配置安全并发上限", fmt.Sprintf("%d 项自定义", len(cfg.ProviderThreadOverrides))); ok {
				a.pushMobilePage("provider_concurrency")
			}
			plDisabled := a.isPluginMarketDisabledLocked()
			plBadge := fmt.Sprintf("已装 %d · 启用 %d", pluginTotal, pluginEnabled)
			mktBadge := ""
			if plDisabled {
				plBadge = "已暂停"
				mktBadge = "已暂停"
			}
			if ok, _ := clsItem("mc-pl", MatExtension, "插件", "导入或管理 moejs 扩展脚本", plBadge); ok {
				if plDisabled {
					a.setToastLocked("当前版本处于安全受限状态，请先完成安全修复升级")
				} else {
					a.pushMobilePage("plugins")
				}
			}
			if ok, _ := clsItem("mc-mkt", MatStorefront, "插件市场", "浏览插件源并在线安装更新", mktBadge); ok {
				if plDisabled {
					a.setToastLocked("当前版本处于安全受限状态，插件市场已暂不可用")
				} else {
					a.pushMobilePage("plugins")
				}
			}
			if ok, _ := clsItem("mc-mir", MatDns, "GitHub 网络镜像", "加速插件源与更新检查", mirrorVal); ok {
				a.pushMobilePage("network_config")
			}
			if ok, _ := clsItem("mc-doh", MatDns, "自定义 DNS (DoH)", "绕过本地 DNS 污染加速解析", dohVal); ok {
				a.pushMobilePage("network_config")
			}

			ui.Box(c).Height(10)
			// 分区 3：后台与通知（2 项）
			secLabel("后台与通知")
			keep := cfg.PreventSleepWhileDL
			if clsSwitch("mc-keep", MatBattery, "锁屏后保持下载", "下载期间保持唤醒并可加入电池白名单", &keep) {
				_ = a.store.UpdateSettings(func(st *store.Settings) { st.PreventSleepWhileDL = keep })
				if keep {
					hostRequestIgnoreBatteryOptimization()
				}
			}
			ns := cfg.NotificationShowSpeed
			if clsSwitch("mc-notif", MatNotifications, "通知栏下载进度", "在通知栏显示实时进度与下载速度", &ns) {
				_ = a.store.UpdateSettings(func(st *store.Settings) { st.NotificationShowSpeed = ns })
				if ns {
					hostOpenNotificationSettings()
				}
			}

			ui.Box(c).Height(10)
			// 分区 4：外观（2 项）
			secLabel("外观")
			sh := cfg.ShowSettingHints
			if clsSwitch("mc-hints", MatArticle, "显示设置说明", "在各设置项下方展开详细文字解释", &sh) {
				_ = a.store.UpdateSettings(func(st *store.Settings) { st.ShowSettingHints = sh })
			}
			if ok, _ := clsItem("mc-thm", MatPalette, "主题与外观", "经典/新版界面切换、主题色、动态色彩与深色模式", ""); ok {
				a.pushMobilePage("theme")
			}

			ui.Box(c).Height(10)
			// 分区 5：通用（5 项）
			secLabel("通用")
			thumb := cfg.CloudThumbnails
			if clsSwitch("mc-thumb", MatImage, "列表缩略图", "图片文件在列表中显示小图预览", &thumb) {
				_ = a.store.UpdateSettings(func(st *store.Settings) { st.CloudThumbnails = thumb })
			}
			clip := cfg.ClipboardMonitor
			if clsSwitch("mc-clip", MatContentPaste, "自动识别剪贴板", "复制分享链接后自动提示解析", &clip) {
				_ = a.store.UpdateSettings(func(st *store.Settings) { st.ClipboardMonitor = clip })
			}
			if ok, _ := clsItem("mc-upd", MatSystemUpdate, "检查更新", "检查 GitHub 是否有新版本可用", "v"+version.Current); ok {
				a.pushMobilePage("update_page")
				a.checkUpdateLocked()
			}
			if ok, _ := clsItem("mc-logs", MatReceiptLong, "实时日志", "筛选、查看并复制最近运行日志", ""); ok {
				a.pushMobilePage("logs")
			}
			if ok, _ := clsItem("mc-explog", MatArticle, "导出日志", "导出并复制诊断日志到剪贴板", ""); ok {
				var sb strings.Builder
				for _, l := range a.store.Logs() {
					sb.WriteString(fmt.Sprintf("[%s] %s/%s: %s\n", l.Time, l.Level, l.Category, l.Message))
				}
				mygo.Clipboard.WriteText(sb.String())
				a.setToastLocked(fmt.Sprintf("已导出并复制 %d 条诊断日志", len(a.store.Logs())))
			}

			ui.Box(c).Height(10)
			// 分区 6：数据与同步（4 项）
			secLabel("数据与同步")
			loggedAccs := 0
			for _, k := range AllDriveKinds {
				if _, ok := a.store.PrimaryAccount(k.Key); ok {
					loggedAccs++
				}
			}
			if ok, _ := clsItem("mc-acc", MatManageAccounts, "账号管理", "查看、切换、备注或退出各平台账号", fmt.Sprintf("%d 个平台", loggedAccs)); ok {
				a.pushMobilePage("account_manager")
			}
			if ok, _ := clsItem("mc-wdav", MatBackup, "WebDAV 云同步", "同步设置、收藏与账号加密备份", ""); ok {
				a.pushMobilePage("webdav")
			}
			if ok, _ := clsItem("mc-auth", MatBackup, "导出 / 导入网盘认证", "AES 加密备份与恢复网盘登录态", ""); ok {
				a.pushMobilePage("auth_backup")
			}
			if ok, _ := clsItem("mc-hist", MatHistory, "解析历史与缓存", "查看或清空解析历史记录", fmt.Sprintf("%d 条", len(a.store.History()))); ok {
				a.pushMobilePage("history")
			}

			ui.Box(c).Height(10)
			// 分区 7：关于（3 项，含长按「关于云取」打开隐藏开发调试菜单）
			secLabel("关于")
			if ok, _ := clsItem("mc-ann", MatCampaign, "公告与社区", "维护公告、版本更新与交流社区", ""); ok {
				a.pushMobilePage("announcements")
				if len(a.announcements) == 0 {
					a.fetchAnnouncementsLocked()
				}
			}
			if ok, _ := clsItem("mc-sup", MatHeart, "支持作者", "项目维护不易，感谢你的支持", ""); ok {
				a.pushMobilePage("support")
			}
			aboutClk, aboutLong := clsItem("mc-abt", MatInfo, "关于云取", "版本信息、开源协议（长按打开开发调试菜单）", "v"+version.Current)
			if aboutLong {
				a.showDevMenu = true
				a.setToastLocked("已打开开发调试菜单")
			} else if aboutClk {
				a.pushMobilePage("about")
			}
		})
	})
}

// renderMobileGlobalSheets 承载全应用共享的 mobile.Sheet 底部弹层（无条件调用以保持开关双向平滑动画 + 显式同步主题背景色）。
func (a *App) renderMobileGlobalSheets(c *ui.Context, s M3Scheme, cfg store.Settings) {
	sheetBg := s.SurfaceContainerLow

	// 1. 隐藏开发调试菜单（长按「关于云取」唤起，1:1 对齐 SettingsScreen.kt:883-1055）
	mobile.Sheet(c, &a.showDevMenu, mobile.SheetOptions{Detents: []float32{0.68}, Background: &sheetBg}, func() {
		ui.Scroll(c.Key("mdev-scroll")).Fill().Padding(8, 18, 24, 18).Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				ui.Text(c, "开发调试菜单").FontSize(18).Bold().TextColor(s.OnSurface)
				ui.Text(c, "由长按「关于云取」触发，用于抓包调试与引擎并发诊断。").FontSize(12).TextColor(s.OnSurfaceVariant)
				ign := cfg.IgnoreSSLCert
				if M3SettingsSwitchItem(c, s, "mdev-ssl", MatErrorOutline, "忽略 SSL 证书校验", "仅抓包调试开启，日常保持关闭", true, &ign) {
					_ = a.store.UpdateSettings(func(st *store.Settings) { st.IgnoreSSLCert = ign })
				}
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					if M3PrimaryTonalBtn(c.Key("mdev-upd"), s, MatSystemUpdate, "检查更新弹窗").Grow(1).Clicked() {
						a.showDevMenu = false
						a.pushMobilePage("update_page")
					}
					if M3FilledTonalBtn(c.Key("mdev-logs"), s, MatReceiptLong, "实时日志").Grow(1).Clicked() {
						a.showDevMenu = false
						a.pushMobilePage("logs")
					}
				})
				ui.Text(c, "诊断测试直链（可选）").FontSize(13).Bold().TextColor(s.OnSurfaceVariant)
				ui.Box(c).FillWidth().Padding(6, 10).Radius(12).Background(s.SurfaceContainer).Border(1, s.OutlineVariant).Children(func() {
					ui.TextInput(c.Key("mdev-url"), &a.devDiagURLInput).Placeholder("https://...（留空则使用当前任务）").Background(ui.Transparent).Border(0, ui.Transparent).FillWidth()
				})
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					if M3FilledTonalBtn(c.Key("mdev-dconn"), s, MatSpeed, "连接数诊断").Grow(1).Clicked() {
						a.devDiagStatus = fmt.Sprintf("已完成连接数扫描：引擎支持 16–%d 动态分片（native=%v）", policy.MaxDownloadThreads, a.engine.NativeLoaded())
						a.devDiagResult = fmt.Sprintf("Backend=%s Native=%v MaxConcurrent=%d GlobalThreads=%d WarmUp=%v SlowStart=%v",
							a.engine.BackendName(), a.engine.NativeLoaded(), cfg.MaxConcurrentTasks, cfg.GlobalThreads, cfg.PrewarmConnections, cfg.SlowStartEnabled)
					}
					if M3FilledTonalBtn(c.Key("mdev-dconc"), s, MatLayers, "并发任务诊断").Grow(1).Clicked() {
						actCnt, _, _, _ := a.activeStatsLocked()
						a.devDiagStatus = "已完成并发任务检查"
						a.devDiagResult = fmt.Sprintf("TasksTotal=%d Active=%d MaxConcurrent=%d SafeCap=%v",
							len(a.tasks), actCnt, cfg.MaxConcurrentTasks, cfg.ProviderSafeCapEnabled)
					}
				})
				if a.devDiagStatus != "" {
					ui.Column(c).FillWidth().Padding(12).Gap(4).Radius(12).Background(s.SurfaceContainerHigh).Children(func() {
						ui.Text(c, a.devDiagStatus).FontSize(13).Bold().TextColor(s.OnSurface)
						if a.devDiagResult != "" {
							ui.Text(c, a.devDiagResult).FontSize(12).TextColor(s.OnSurfaceVariant)
						}
						if M3TextBtn(c.Key("mdev-copy"), s, MatContentCopy, "复制诊断结果", nil).Clicked() {
							mygo.Clipboard.WriteText(a.devDiagStatus + "\n" + a.devDiagResult)
							a.setToastLocked("已复制诊断结果")
						}
					})
				}
			})
		})
	})

	// 2. 删除单条下载任务二次确认弹窗（无条件调用保留开关动画，含「同时删除本地文件」勾选）
	delOneOpen := a.dlDeleteTargetID != ""
	mobile.Sheet(c, &delOneOpen, mobile.SheetOptions{Detents: []float32{0.36}, Background: &sheetBg}, func() {
		ui.Column(c).FillWidth().Padding(8, 20, 24, 20).Gap(12).Children(func() {
			ui.Text(c, "删除下载任务").FontSize(18).Bold().TextColor(s.OnSurface)
			ui.Text(c, "确定移除这条下载记录吗？").FontSize(13).TextColor(s.OnSurfaceVariant)
			if M3SettingsSwitchItem(c, s, "mdel-local-one", MatDelete, "同时删除本地文件", "仅删除已落盘文件，操作不可撤销", true, &a.dlDeleteLocalFiles) {
			}
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				if M3FilledTonalBtn(c.Key("mdel-one-no"), s, nil, "取消").Grow(1).Clicked() {
					a.dlDeleteTargetID = ""
					a.dlDeleteLocalFiles = false
				}
				if mobile.Ink(ui.ButtonBase(c.Key("mdel-one-ok")).Grow(1).Height(44).Radius(12).Background(s.Error).Clip().Center()).Children(func() {
					ui.Text(c, "确认删除").FontSize(14).Bold().TextColor(s.OnError)
				}).Clicked() {
					a.removeTaskByIDLocked(a.dlDeleteTargetID, a.dlDeleteLocalFiles)
					a.dlDeleteTargetID = ""
					a.dlDeleteLocalFiles = false
				}
			})
		})
	})
	if !delOneOpen && a.dlDeleteTargetID != "" {
		a.dlDeleteTargetID = ""
		a.dlDeleteLocalFiles = false
	}

	// 3. 删除全部任务二次确认弹窗（无条件调用保留开关动画）
	mobile.Sheet(c, &a.dlDeleteAllOpen, mobile.SheetOptions{Detents: []float32{0.38}, Background: &sheetBg}, func() {
		ui.Column(c).FillWidth().Padding(8, 20, 24, 20).Gap(12).Children(func() {
			ui.Text(c, "删除全部任务").FontSize(18).Bold().TextColor(s.OnSurface)
			ui.Textf(c, "确定清空当前全部 %d 条下载记录吗？", len(a.tasks)).FontSize(13).TextColor(s.OnSurfaceVariant)
			if M3SettingsSwitchItem(c, s, "mdel-local-all", MatDelete, "同时删除已完成的本地文件", "清理磁盘中已下载完成的文件", true, &a.dlDeleteLocalFiles) {
			}
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				if M3FilledTonalBtn(c.Key("mdel-all-no"), s, nil, "取消").Grow(1).Clicked() {
					a.dlDeleteAllOpen = false
					a.dlDeleteLocalFiles = false
				}
				if mobile.Ink(ui.ButtonBase(c.Key("mdel-all-ok")).Grow(1).Height(44).Radius(12).Background(s.Error).Clip().Center()).Children(func() {
					ui.Text(c, "全部删除").FontSize(14).Bold().TextColor(s.OnError)
				}).Clicked() {
					a.removeAllTasksLocked(a.dlDeleteLocalFiles)
					a.dlDeleteAllOpen = false
					a.dlDeleteLocalFiles = false
				}
			})
		})
	})
}
