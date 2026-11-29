package uiapp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

// renderMobileDownloadsTab 1:1 对齐 2.7.48 DownloadScreen.kt（DownloadTabs + 打开文件夹 + '+' + mobile.PageView 左右滑页 + MoreVert + 文件夹分组 + 二次确认删除）。
func (a *App) renderMobileDownloadsTab(c *ui.Context, s M3Scheme, cfg store.Settings) {
	activeCnt, doneCnt, issueCnt, totalSpeed := a.activeStatsLocked()
	inProgressCnt := activeCnt + issueCnt
	var downloading, pending, paused, failed int
	for _, t := range a.tasks {
		switch t.State {
		case turbodl.StateTransferring:
			downloading++
		case turbodl.StateQueued, turbodl.StateProbing:
			pending++
		case turbodl.StatePaused:
			paused++
		case turbodl.StateFailed:
			failed++
		}
	}
	if a.dlFilter == DlFilterDone {
		a.dlPageState.Page = 1
	} else {
		a.dlPageState.Page = 0
	}

	ui.Column(c).Fill().Children(func() {
		// 1. 顶部操作行：DownloadTabs（直连 PageView.Progress() 实时跟手） + 打开下载文件夹按钮 + '+' 按钮
		ui.Row(c).FillWidth().Padding(4, 14, 6, 14).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1).Children(func() {
				AppChoiceGroupProgress(c, s, "mdl-seg", []string{
					fmt.Sprintf("下载  %d", inProgressCnt),
					fmt.Sprintf("已完成  %d", doneCnt),
				}, a.dlPageState.Page, a.dlPageState.Progress(), func(idx int) {
					a.dlPageState.Page = idx
					if idx == 1 {
						a.dlFilter = DlFilterDone
					} else {
						a.dlFilter = DlFilterAll
					}
				})
			})
			folderBtn := mobile.Ink(ui.ButtonBase(c.Key("mdl-dir")).Width(48).Height(48).Radius(12).Background(s.SecondaryContainer).Clip().Center()).Children(func() {
				ui.Icon(c, MatFolder).Size(22, 22).TextColor(s.OnSecondaryContainer)
			})
			if folderBtn.Clicked() {
				if !hostOpenDownloadFolder(cfg.DownloadDir) {
					if err := platform.OpenFolder(cfg.DownloadDir); err != nil {
						a.setToastLocked("下载目录：" + cfg.DownloadDir)
					}
				}
			}
			addBtn := mobile.Ink(ui.ButtonBase(c.Key("mdl-add")).Width(48).Height(48).Radius(12).Background(s.SecondaryContainer).Clip().Center()).Children(func() {
				ui.Icon(c, MatAdd).Size(22, 22).TextColor(s.OnSecondaryContainer)
			})
			if addBtn.Clicked() {
				a.pushMobilePage("add_download")
			}
		})

		// 2. mobile.PageView 左右滑动分页（1:1 替代 HorizontalPager，拖拽进度实时回传顶部标签）
		mobile.PageView(c.Key("mdl-pager"), &a.dlPageState, 2, func(pageIdx int) {
			a.renderMobileDownloadPage(c, s, cfg, pageIdx, doneCnt, downloading, pending, paused, failed, totalSpeed)
		}).Grow(1).FillWidth()

		// 反向同步手势滑页结果到 dlFilter
		if a.dlPageState.Page == 1 {
			a.dlFilter = DlFilterDone
		} else {
			a.dlFilter = DlFilterAll
		}
	})

	// 批量操作底部菜单 Sheet（无条件调用以保留平滑开关动画 + 同步主题背景）
	sheetBg := s.SurfaceContainerLow
	mobile.Sheet(c, &a.dlMoreMenuOpen, mobile.SheetOptions{Detents: []float32{0.34}, Background: &sheetBg}, func() {
		ui.Column(c).FillWidth().Padding(8, 18, 24, 18).Gap(10).Children(func() {
			ui.Text(c, "批量操作").FontSize(17).Bold().TextColor(s.OnSurface)
			if a.dlPageState.Page == 0 && (downloading+pending) > 0 {
				if M3FilledTonalBtn(c.Key("mdlm-pall"), s, MatPauseFilled, "全部暂停").FillWidth().Clicked() {
					a.dlMoreMenuOpen = false
					a.pauseAllLocked()
				}
			}
			if a.dlPageState.Page == 0 && (paused+failed) > 0 {
				if M3PrimaryTonalBtn(c.Key("mdlm-rall"), s, MatPlayArrow, "全部开始").FillWidth().Clicked() {
					a.dlMoreMenuOpen = false
					a.resumeAllLocked()
				}
			}
			if mobile.Ink(ui.ButtonBase(c.Key("mdlm-dall")).FillWidth().Height(44).Radius(12).Background(s.ErrorContainer).Clip().Center()).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, MatDelete).Size(18, 18).TextColor(s.OnErrorContainer)
					ui.Text(c, "删除全部任务").FontSize(14).Bold().TextColor(s.OnErrorContainer)
				})
			}).Clicked() {
				a.dlMoreMenuOpen = false
				a.dlDeleteLocalFiles = false
				a.dlDeleteAllOpen = true
			}
		})
	})
}

func (a *App) renderMobileDownloadPage(c *ui.Context, s M3Scheme, cfg store.Settings, pageIdx, doneCnt, downloading, pending, paused, failed int, totalSpeed uint64) {
	ui.Scroll(c.Key(fmt.Sprintf("mdl-scroll-%d", pageIdx))).Fill().Padding(4, 14, 24, 14).Children(func() {
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			// DownloadOverview（DownloadScreen.kt:489-563）：标题 + 总速度 + 其他状态 + 右侧 MoreVert
			if len(a.tasks) > 0 {
				ui.Row(c).FillWidth().Padding(4, 4).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						headline := "下载队列已完成"
						if pageIdx == 1 {
							headline = fmt.Sprintf("%d 项已完成", doneCnt)
						} else if downloading > 0 {
							headline = fmt.Sprintf("%d 项正在下载", downloading)
						} else if pending > 0 {
							headline = fmt.Sprintf("%d 项等待下载", pending)
						} else if failed > 0 {
							headline = fmt.Sprintf("%d 项下载需要重试", failed)
						} else if paused > 0 {
							headline = fmt.Sprintf("%d 项下载已暂停", paused)
						}
						ui.Text(c, headline).FontSize(14).Bold().TextColor(s.OnSurface)
						if pageIdx == 0 && downloading > 0 {
							ui.Text(c, "总速度 "+FormatSpeed(totalSpeed)).FontSize(13).Bold().TextColor(s.Primary)
						}
						if pageIdx == 0 {
							var subParts []string
							if downloading > 0 && pending > 0 {
								subParts = append(subParts, fmt.Sprintf("等待 %d", pending))
							}
							if (downloading+pending) > 0 && failed > 0 {
								subParts = append(subParts, fmt.Sprintf("失败 %d", failed))
							}
							if (downloading+pending+failed) > 0 && paused > 0 {
								subParts = append(subParts, fmt.Sprintf("暂停 %d", paused))
							}
							if len(subParts) > 0 {
								ui.Text(c, strings.Join(subParts, " · ")).FontSize(12).TextColor(s.OnSurfaceVariant)
							}
						}
					})
					moreBtn := mobile.Ink(ui.ButtonBase(c.Key(fmt.Sprintf("mdl-more-%d", pageIdx))).Width(42).Height(42).Radius(21).Clip().Center()).Children(func() {
						ui.Icon(c, MatMoreVert).Size(20, 20).TextColor(s.OnSurfaceVariant)
					})
					if moreBtn.Clicked() {
						a.dlMoreMenuOpen = true
					}
				})
			}

			// 按目录前缀分组折叠（对齐 DownloadFolderHeader）+ 普通单文件任务
			type taskRef struct {
				idx int
				row store.DownloadRecord
			}
			var singles []taskRef
			folderOrder := []string{}
			folders := map[string][]taskRef{}
			for i := range a.tasks {
				row := a.tasks[i]
				isDone := row.State == turbodl.StateCompleted
				if (pageIdx == 1 && !isDone) || (pageIdx == 0 && isDone) {
					continue
				}
				if slash := strings.Index(row.FileName, "/"); slash > 0 {
					dir := row.FileName[:slash]
					if _, ok := folders[dir]; !ok {
						folderOrder = append(folderOrder, dir)
					}
					folders[dir] = append(folders[dir], taskRef{i, row})
				} else {
					singles = append(singles, taskRef{i, row})
				}
			}
			shown := len(singles)
			for _, dir := range folderOrder {
				items := folders[dir]
				shown += len(items)
				collapsed := a.dlCollapsedFolders != nil && a.dlCollapsedFolders[dir]
				hdr := mobile.Ink(ui.ButtonBase(c.Key(fmt.Sprintf("mdl-f-%d-%s", pageIdx, dir))).FillWidth().Padding(10, 14).Radius(14).Background(s.SurfaceContainerHigh).Clip()).Children(func() {
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, MatFolder).Size(20, 20).TextColor(s.Primary)
						ui.Textf(c, "%s（%d 项）", dir, len(items)).FontSize(14).Bold().TextColor(s.OnSurface).Grow(1)
						ic := MatArrowUp
						if collapsed {
							ic = MatArrowDown
						}
						ui.Icon(c, ic).Size(18, 18).TextColor(s.OnSurfaceVariant)
					})
				})
				if hdr.Clicked() {
					if a.dlCollapsedFolders == nil {
						a.dlCollapsedFolders = map[string]bool{}
					}
					a.dlCollapsedFolders[dir] = !collapsed
				}
				if !collapsed {
					for _, tr := range items {
						a.renderMobileTaskCard(c, s, cfg, tr.idx, tr.row)
					}
				}
			}
			for _, tr := range singles {
				a.renderMobileTaskCard(c, s, cfg, tr.idx, tr.row)
			}

			if shown == 0 {
				M3Card(c, s, 20, 24, func() {
					ui.Column(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, MatDownload).Size(36, 36).TextColor(s.Primary)
						emptyTitle := "暂无进行中的下载任务"
						if pageIdx == 1 {
							emptyTitle = "暂无已完成的下载记录"
						}
						ui.Text(c, emptyTitle).FontSize(15).Bold().TextColor(s.OnSurface)
						ui.Text(c, "可在「解析」页解析网盘链接，或点击右上角 + 新建直链任务").FontSize(12).TextColor(s.OnSurfaceVariant)
						if M3FilledTonalBtn(c.Key(fmt.Sprintf("mdl-empty-add-%d", pageIdx)), s, MatAdd, "添加下载任务").Clicked() {
							a.pushMobilePage("add_download")
						}
					})
				})
			}
		})
	})
}

func (a *App) renderMobileTaskCard(c *ui.Context, s M3Scheme, cfg store.Settings, idx int, row store.DownloadRecord) {
	M3Card(c.Key("mtask-"+row.ID), s, 20, 14, func() {
		// 1. 40dp 文件图标块 + 文件名 + 6dp 圆角状态小标签（不显示多余平台文字）
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
			ui.Box(c).Width(40).Height(40).Radius(10).Background(s.SurfaceContainerHigh).Center().Children(func() {
				ui.Icon(c, MatInsertDriveFile).Size(20, 20).TextColor(s.OnSurfaceVariant)
			})
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				ui.Text(c, row.FileName).FontSize(15).TextColor(s.OnSurface)
				stText := turbodl.StateLabel(row.State)
				stBg := s.SurfaceContainerHigh
				stFg := s.OnSurfaceVariant
				switch row.State {
				case turbodl.StateTransferring:
					stBg = ui.RGB(0xE8, 0xF0, 0xFB)
					stFg = s.Primary
				case turbodl.StateFailed:
					stBg = s.ErrorContainer
					stFg = s.OnErrorContainer
				case turbodl.StateCompleted:
					stBg = s.TertiaryContainer
					stFg = s.OnTertiaryContainer
				}
				ui.Row(c).Children(func() {
					ui.Box(c).Padding(3, 8).Radius(6).Background(stBg).Children(func() {
						ui.Text(c, stText).FontSize(11).TextColor(stFg)
					})
				})
			})
		})

		// 2. 4dp M3 线性进度条（下载中为 #2A62AC，暂停态为中性灰 #8B949E！）
		var ratio float64
		if row.TotalBytes > 0 {
			ratio = float64(row.Downloaded) / float64(row.TotalBytes)
			if ratio < 0 {
				ratio = 0
			}
			if ratio > 1 {
				ratio = 1
			}
		} else if row.State == turbodl.StateCompleted {
			ratio = 1
		}
		if row.State != turbodl.StateCompleted {
			barColor := s.Primary
			if row.State == turbodl.StatePaused {
				barColor = ui.RGB(0x8B, 0x94, 0x9E)
			} else if row.State == turbodl.StateFailed {
				barColor = s.Error
			}
			M3ProgressBar(c, s, ratio, barColor)
		}

		// 3. 两行指标（第 1 行：大小 + 百分比；第 2 行：速率 + 剩余时间 + 8/16 连接）
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Textf(c, "%s / %s", FormatBytes(int64(row.Downloaded)), FormatBytes(row.TotalBytes)).FontSize(12).TextColor(s.OnSurfaceVariant)
				if row.TotalBytes > 0 {
					pct := int(ratio * 100)
					ui.Textf(c, "%d%%", pct).FontSize(12).Bold().TextColor(s.OnSurface)
				}
			})
			if row.State == turbodl.StateTransferring {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, FormatSpeed(row.SpeedBytesSec)).FontSize(12).TextColor(s.Primary)
					if row.TotalBytes > int64(row.Downloaded) && row.SpeedBytesSec > 0 {
						eta := (row.TotalBytes - int64(row.Downloaded)) / int64(row.SpeedBytesSec)
						ui.Text(c, "剩余 "+FormatETA(eta)).FontSize(12).TextColor(s.OnSurfaceVariant)
					}
					if row.Connections > 0 {
						ui.Textf(c, "%d/%d 连接", row.ActiveConns, row.Connections).FontSize(12).TextColor(s.OnSurfaceVariant)
					}
				})
			}
		})

		if row.ErrorMessage != "" && row.State == turbodl.StateFailed {
			ui.Text(c, row.ErrorMessage).FontSize(12).TextColor(s.Error)
		}

		// 4. 操作栏：[暂停/继续 #E7EEFA 按钮] + 18dp + [详情] + 14dp + [垃圾桶]（紧随其后，不推至最右！）
		ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
			switch row.State {
			case turbodl.StateTransferring, turbodl.StateQueued, turbodl.StateProbing:
				if M3PrimaryTonalBtn(c.Key("mpause-"+row.ID), s, MatPauseFilled, "暂停").Clicked() {
					_ = a.engine.Control(row.EngineTaskID, turbodl.CmdPause)
				}
			case turbodl.StateCompleted:
				missing := row.SavePath != ""
				if missing {
					if _, err := os.Stat(row.SavePath); err == nil {
						missing = false
					}
				}
				if missing {
					ui.Text(c, "本地文件已移走或删除").FontSize(12).TextColor(s.Error)
				} else if strings.HasSuffix(strings.ToLower(row.FileName), ".apk") {
					if M3PrimaryTonalBtn(c.Key("minst-"+row.ID), s, MatSystemUpdate, "安装 APK").Clicked() {
						if !hostInstallAPK(row.SavePath) {
							_ = platform.OpenFile(row.SavePath)
						}
					}
				} else {
					if M3PrimaryTonalBtn(c.Key("mopen-"+row.ID), s, MatOpenInNew, "打开").Clicked() {
						_ = platform.OpenFile(row.SavePath)
					}
				}
			default:
				lbl := "继续"
				ic := MatPlayArrow
				if row.State == turbodl.StateFailed {
					lbl = "重试"
					ic = MatRefresh
				}
				if M3PrimaryTonalBtn(c.Key("mres-"+row.ID), s, ic, lbl).Clicked() {
					a.tasks[idx].Connections = policy.EffectiveConnections(
						row.Platform, row.URL, cfg.GlobalThreads, 0,
						cfg.ProviderSafeCapEnabled, cfg.ProviderThreadOverrides, policy.MaxDownloadThreads,
					)
					_ = a.engine.Control(row.EngineTaskID, turbodl.CmdResume)
				}
			}
			if mobile.Ink(ui.ButtonBase(c.Key("mdet-"+row.ID)).Padding(6, 6).Radius(8).Clip()).Children(func() {
				ui.Text(c, "详情").FontSize(13).TextColor(s.Primary)
			}).Clicked() {
				a.detailTaskID = row.ID
				a.pushMobilePage("task_detail")
			}
			if mobile.Ink(ui.ButtonBase(c.Key("mdel-"+row.ID)).Width(36).Height(36).Radius(18).Clip().Center()).Children(func() {
				ui.Icon(c, MatDelete).Size(19, 19).TextColor(s.OnSurfaceVariant)
			}).Clicked() {
				a.dlDeleteLocalFiles = false
				a.dlDeleteTargetID = row.ID
			}
		})
	})
}

func (a *App) renderMobileTaskDetailPage(c *ui.Context, p Palette, dark bool) {
	var tk *store.DownloadRecord
	idx := -1
	for i := range a.tasks {
		if a.tasks[i].ID == a.detailTaskID {
			tk = &a.tasks[i]
			idx = i
			break
		}
	}
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "任务详情", nil, nil)
		if tk == nil {
			ui.Box(c).Padding(16).Children(func() {
				ui.Text(c, "任务不存在或已移除").FontSize(14).TextColor(p.OnSurfaceVariant)
			})
			return
		}
		ui.Scroll(c).Grow(1).FillWidth().Padding(8, 16, 24, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				MobileTonalCard(c, p, dark, 20, 16, func() {
					ui.Text(c, tk.FileName).FontSize(16).Bold().TextColor(p.OnSurface)
					ui.Text(c, "状态："+turbodl.StateLabel(tk.State)).FontSize(13).TextColor(p.Primary)
					ui.Text(c, "来源："+tk.SourceLabel).FontSize(12).TextColor(p.OnSurfaceVariant)
					ui.Textf(c, "已下载：%s / %s", FormatBytes(int64(tk.Downloaded)), FormatBytes(tk.TotalBytes)).FontSize(12).TextColor(p.OnSurfaceVariant)
					ui.Textf(c, "目标并发：%d 线程 · 当前连接：%d", tk.Connections, tk.ActiveConns).FontSize(12).TextColor(p.OnSurfaceVariant)
					ui.Text(c, "保存路径："+tk.SavePath).FontSize(12).TextColor(p.OnSurfaceVariant)
					ui.Text(c, "源链接："+tk.URL).FontSize(11).TextColor(p.OnSurfaceVariant)
					if tk.ErrorMessage != "" {
						ui.Text(c, "错误信息："+tk.ErrorMessage).FontSize(12).TextColor(p.Error)
					}
				})

				// 实时速度曲线柱状图（1:1 对齐 SpeedChart.kt）
				samples := a.speedHistory[tk.ID]
				MobileTonalCard(c, p, dark, 20, 14, func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, "实时速度曲线").FontSize(14).Bold().TextColor(p.OnSurface).Grow(1)
						ui.Text(c, FormatSpeed(tk.SpeedBytesSec)).FontSize(13).Bold().TextColor(p.Primary)
					})
					if len(samples) == 0 {
						ui.Text(c, "暂无采样数据（传输中将自动绘制实时速率波动）").FontSize(12).TextColor(p.OnSurfaceVariant)
					} else {
						var peak uint64 = 1
						for _, s := range samples {
							if s > peak {
								peak = s
							}
						}
						start := 0
						if len(samples) > 28 {
							start = len(samples) - 28
						}
						ui.Row(c).FillWidth().Height(72).Gap(3).AlignItems(ui.End).Children(func() {
							for si, spd := range samples[start:] {
								h := float32(spd) / float32(peak) * 64
								if h < 4 {
									h = 4
								}
								ui.Box(c.Key(fmt.Sprintf("mspd-%d", si))).Grow(1).Height(h).Radius(3).Background(p.Primary)
							}
						})
						ui.Textf(c, "峰值速率：%s · 采样点：%d", FormatSpeed(peak), len(samples)).FontSize(11).TextColor(p.OnSurfaceVariant)
					}
				})
				ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
					if MobileTonalPillBtn(c.Key("mtd-cp"), p, "复制源链接").Clicked() {
						mygo.Clipboard.WriteText(tk.URL)
						a.setToastLocked("已复制下载链接")
					}
					if tk.State == turbodl.StateCompleted {
						if MobileTonalPillBtn(c.Key("mtd-open"), p, "打开文件").Clicked() {
							_ = platform.OpenFile(tk.SavePath)
						}
						if MobileSubtlePillBtn(c.Key("mtd-dir"), p, dark, "打开所在目录").Clicked() {
							_ = platform.OpenFolder(filepath.Dir(tk.SavePath))
						}
					}
					if MobileSubtlePillBtn(c.Key("mtd-rmfile"), p, dark, "移除并删本地文件").Clicked() {
						_ = a.engine.Control(tk.EngineTaskID, turbodl.CmdCancel)
						if tk.SavePath != "" {
							_ = os.Remove(tk.SavePath)
						}
						if idx >= 0 && idx < len(a.tasks) {
							a.tasks = append(a.tasks[:idx], a.tasks[idx+1:]...)
							_ = a.store.SaveTasks(a.tasks)
						}
						a.setToastLocked("已移除任务并删除本地文件")
						a.popMobilePage()
					}
				})
			})
		})
	})
}

func (a *App) renderMobileAddDownloadPage(c *ui.Context, p Palette, dark bool) {
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "新建下载任务", nil, nil)
		ui.Scroll(c).Grow(1).FillWidth().Padding(8, 16, 24, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				MobileTonalCard(c, p, dark, 20, 16, func() {
					ui.Text(c, "支持 HTTP/HTTPS 直链、HLS (.m3u8)、磁力链接 (magnet:?) 或 .torrent 路径").FontSize(12).TextColor(p.OnSurfaceVariant)
					ui.TextInput(c.Key("madd-url"), &a.newDlURL).Placeholder("输入下载链接…").FillWidth()
					ui.TextInput(c.Key("madd-name"), &a.newDlName).Placeholder("自定义文件名（可选）").FillWidth()
					if MobileSubtlePillBtn(c.Key("madd-paste"), p, dark, "从剪贴板粘贴").Clicked() {
						a.newDlURL = strings.TrimSpace(mygo.Clipboard.ReadText())
					}
					if MobileFullPillCTA(c.Key("madd-go"), p, "开始高速下载").Disabled(strings.TrimSpace(a.newDlURL) == "").Clicked() {
						u := strings.TrimSpace(a.newDlURL)
						name := strings.TrimSpace(a.newDlName)
						if name == "" {
							name = parser.GuessFileName(u)
						}
						a.enqueueItemLocked(parser.ResolvedItem{
							Name:     name,
							URL:      u,
							Platform: "direct",
						})
						a.newDlURL = ""
						a.newDlName = ""
						a.mobileStack = nil
						a.currentTab = TabDownload
						a.dlFilter = DlFilterAll
					}
				})
			})
		})
	})
}
