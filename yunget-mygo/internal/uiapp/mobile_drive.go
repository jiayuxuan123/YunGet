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
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

func driveBrandBadge(key string) (string, ui.Color) {
	switch key {
	case "quark":
		return "夸", ui.RGB(0x5B, 0x50, 0xF6)
	case "baidu":
		return "百", ui.RGB(0x2B, 0x73, 0xF5)
	case "uc":
		return "UC", ui.RGB(0xF5, 0x7C, 0x00)
	case "xunlei":
		return "迅", ui.RGB(0x19, 0x76, 0xD2)
	case "c139":
		return "139", ui.RGB(0x00, 0x89, 0x7B)
	case "pan123":
		return "123", ui.RGB(0x3B, 0x6D, 0xE7)
	case "pan115":
		return "115", ui.RGB(0x00, 0x83, 0x8F)
	case "ilanzou":
		return "优", ui.RGB(0x2E, 0x7D, 0x32)
	case "guangya":
		return "鸭", ui.RGB(0xEF, 0x6C, 0x00)
	case "lanzou":
		return "蓝", ui.RGB(0x43, 0xA0, 0x47)
	case "feijipan":
		return "飞", ui.RGB(0x1E, 0x88, 0xE5)
	case "bilibili":
		return "B", ui.RGB(0xFB, 0x72, 0x99)
	case "xhs":
		return "红", ui.RGB(0xE5, 0x39, 0x35)
	case "pixiv":
		return "P", ui.RGB(0x00, 0x96, 0xFA)
	case "github":
		return "GH", ui.RGB(0x37, 0x47, 0x4F)
	default:
		return "云", ui.RGB(0x25, 0x58, 0x9E)
	}
}

// renderMobileDriveTab 1:1 严格对照原版 DriveScreen.kt (lines 727-948)：
// 顶部 primaryContainer 总览卡 + 平台排序/隐藏未登录卡 + 已登录/待登录 24dp 分组卡（使用真实 40dp PNG/SVG 平台 Logo）。
func (a *App) renderMobileDriveTab(c *ui.Context, s M3Scheme, cfg store.Settings) {
	var loggedDrives []DriveKind
	var pendingDrives []DriveKind
	for _, k := range orderedDriveKinds(cfg.DriveOrder) {
		if !k.SupportsPersonalDrive {
			continue
		}
		if _, ok := a.store.PrimaryAccount(k.Key); ok {
			loggedDrives = append(loggedDrives, k)
		} else {
			pendingDrives = append(pendingDrives, k)
		}
	}
	totalPersonal := len(loggedDrives) + len(pendingDrives)

	renderDriveGroup := func(groupTitle string, list []DriveKind, logged bool) {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Row(c).FillWidth().Padding(0, 4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, groupTitle).FontSize(15).TextColor(s.OnSurface).Grow(1)
				ui.Textf(c, "%d 个平台", len(list)).FontSize(13).TextColor(s.OnSurfaceVariant)
			})
			ui.Column(c).FillWidth().Padding(4).Radius(20).Background(s.SurfaceContainerLow).Children(func() {
				for idx, dk := range list {
					kind := dk
					if idx > 0 {
						M3Divider(c, s, 12, 12)
					}
					abbr, _ := driveBrandBadge(kind.Key)
					acc, hasAcc := a.store.PrimaryAccount(kind.Key)
					desc := "登录后浏览文件与下载"
					if hasAcc {
						desc = acc.DisplayLabel()
					}
					ui.Row(c).FillWidth().Padding(4, 6).Gap(4).AlignItems(ui.Center).Children(func() {
						row := mobile.Ink(ui.ButtonBase(c.Key("mdrv-card-"+kind.Key)).Grow(1).Padding(8, 6).Radius(16).Clip()).Children(func() {
							ui.Column(c).FillWidth().Gap(8).Children(func() {
								ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
									if kind.Key == "baidu" {
										ui.Box(c).Width(44).Height(44).Radius(12).Background(s.SurfaceContainerLowest).Center().Children(func() {
											RenderPlatformLogo(c, s, kind.Key, abbr, 34)
										})
									} else {
										RenderPlatformLogo(c, s, kind.Key, abbr, 42)
									}
									ui.Text(c, kind.DisplayName).FontSize(16).TextColor(s.OnSurface).Grow(1)
									if !logged {
										ui.Icon(c, MatLogin).Size(22, 22).TextColor(s.Primary)
									}
								})
								ui.Column(c).FillWidth().Padding(0, 0, 0, 54).Gap(6).Children(func() {
									ui.Text(c, desc).FontSize(13).TextColor(s.OnSurfaceVariant)
									if logged && hasAcc && acc.TotalBytes > 0 {
										ratio := float64(acc.UsedBytes) / float64(acc.TotalBytes)
										ui.Textf(c, "已用 %s / %s", FormatBytes(acc.UsedBytes), FormatBytes(acc.TotalBytes)).FontSize(13).TextColor(s.OnSurfaceVariant)
										M3ProgressBar(c, s, ratio, s.Primary)
									}
								})
							})
						})
						if row.Clicked() {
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
							more := mobile.Ink(ui.ButtonBase(c.Key("mdrv-more-" + kind.Key)).Width(40).Height(40).Radius(20).Clip().Center()).Children(func() {
								ui.Icon(c, MatMoreVert).Size(22, 22).TextColor(s.OnSurfaceVariant)
							})
							if more.Clicked() {
								a.openAccountDialogLocked(kind.Key)
								a.pushMobilePage("account_login")
							}
						}
					})
				}
			})
		})
	}

	ui.Scroll(c.Key("mdrv-scroll")).Fill().Padding(10, 16, 24, 16).Children(func() {
		ui.Column(c).FillWidth().Gap(14).Children(func() {
			// 1. DriveOverview（2.7.48 DriveScreen.kt:811：PrimaryContainer, Radius 18dp）
			ui.Row(c).FillWidth().Padding(14).Gap(12).Radius(18).Background(s.PrimaryContainer).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(42).Height(42).Radius(13).Background(colorAlpha(s.Primary, 0.12)).Center().Children(func() {
					ui.Icon(c, MatCloud).Size(22, 22).TextColor(s.Primary)
				})
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						ui.Textf(c, "%d / %d", len(loggedDrives), totalPersonal).FontSize(15).Bold().TextColor(s.OnPrimaryContainer)
						ui.Text(c, " 个平台已登录").FontSize(15).TextColor(s.OnPrimaryContainer)
					})
					sub := "浏览文件或管理账号"
					if len(loggedDrives) == 0 {
						sub = "选择平台登录后浏览与下载"
					}
					ui.Text(c, sub).FontSize(12).TextColor(colorAlpha(s.OnPrimaryContainer, 0.78))
				})
				if len(loggedDrives) > 0 {
					mgr := mobile.Ink(ui.ButtonBase(c.Key("mdrv-mgr")).Height(40).Padding(0, 14).Radius(12).Background(s.SurfaceContainerLow).Clip().Center()).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, MatManageAccounts).Size(18, 18).TextColor(s.OnSurface)
							ui.Text(c, "管理账号").FontSize(13).TextColor(s.OnSurface)
						})
					})
					if mgr.Clicked() {
						a.pushMobilePage("account_manager")
					}
				}
			})

			// 2. Display Options Card（1:1 对齐 DriveScreen.kt:753：color = surface，非硬白块）
			ui.Column(c).FillWidth().Padding(4).Radius(16).Background(s.Surface).Children(func() {
				sortRow := mobile.Ink(ui.ButtonBase(c.Key("mdrv-sort")).FillWidth().Padding(10, 12).Radius(16).Clip()).Children(func() {
					ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, MatSort).Size(22, 22).TextColor(s.Primary)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "平台排序").FontSize(15).TextColor(s.OnSurface)
							ui.Text(c, "调整各分组内的显示顺序").FontSize(12).TextColor(s.OnSurfaceVariant)
						})
						ui.Icon(c, MatChevronRight).Size(20, 20).TextColor(s.OnSurfaceVariant)
					})
				})
				if sortRow.Clicked() {
					a.pushMobilePage("drive_order")
				}
				M3Divider(c, s, 46, 12)
				hideUn := cfg.HideUnloggedDrives
				ui.Row(c.Key("mdrv-hide-unlogged")).FillWidth().Padding(10, 12).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, MatCloud).Size(22, 22).TextColor(s.OnSurfaceVariant)
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, "隐藏未登录网盘").FontSize(15).TextColor(s.OnSurface)
						ui.Text(c, "只显示已经登录的平台").FontSize(12).TextColor(s.OnSurfaceVariant)
					})
					if M3Switch(c, s, "mdrv-hide-sw", &hideUn) {
						_ = a.store.UpdateSettings(func(st *store.Settings) { st.HideUnloggedDrives = hideUn })
					}
				})
			})

			// 3. 已登录分组
			if len(loggedDrives) > 0 {
				renderDriveGroup("已登录", loggedDrives, true)
			}

			// 4. 待登录 / 全部网盘分组
			if !cfg.HideUnloggedDrives && len(pendingDrives) > 0 {
				t := "待登录"
				if len(loggedDrives) == 0 {
					t = "全部网盘"
				}
				renderDriveGroup(t, pendingDrives, false)
			}

			// 5. 空态（隐藏未登录且 0 已登录时，对齐 DriveScreen.kt:789-805）
			if cfg.HideUnloggedDrives && len(loggedDrives) == 0 {
				M3Card(c, s, 24, 20, func() {
					ui.Icon(c, MatCloud).Size(28, 28).TextColor(s.Primary)
					ui.Text(c, "还没有已登录账号").FontSize(16).Bold().TextColor(s.OnSurface)
					ui.Text(c, "显示全部网盘，选择一个平台登录后即可浏览文件与下载。").FontSize(13).TextColor(s.OnSurfaceVariant)
					if M3FilledTonalBtn(c.Key("mdrv-show-all"), s, nil, "显示全部网盘").Clicked() {
						_ = a.store.UpdateSettings(func(st *store.Settings) { st.HideUnloggedDrives = false })
					}
				})
			}

			// 6. 官方网页网盘（6 大内嵌网页连接器）
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Row(c).FillWidth().Padding(0, 4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "官方网页网盘").FontSize(16).Bold().TextColor(s.OnSurface).Grow(1)
					ui.Textf(c, "%d 个平台", len(OfficialWebDrives)).FontSize(13).TextColor(s.OnSurfaceVariant)
				})
				ui.Column(c).FillWidth().Padding(4).Radius(24).Background(s.SurfaceContainerLow).Children(func() {
					for idx, wd := range OfficialWebDrives {
						w := wd
						if idx > 0 {
							M3Divider(c, s, 12, 12)
						}
						btn := mobile.Ink(ui.ButtonBase(c.Key("mdrv-web-" + w.ID)).FillWidth().Padding(12).Radius(16).Clip()).Children(func() {
							ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
								RenderPlatformLogo(c, s, w.ID, "网", 40)
								ui.Column(c).Grow(1).Gap(2).Children(func() {
									ui.Text(c, w.DisplayName).FontSize(15).TextColor(s.OnSurface)
									ui.Text(c, "应用内官方网页浏览 · 下载自动接管").FontSize(12).TextColor(s.OnSurfaceVariant)
								})
								ui.Icon(c, MatOpenInNew).Size(20, 20).TextColor(s.Primary)
							})
						})
						if btn.Clicked() {
							a.selectedWebDrive = w.ID
							a.pushMobilePage("web_drive")
						}
					}
				})
			})

			// 7. 视频平台与辅助凭证（B站 / 小红书 / Pixiv / GitHub，使用真实 PNG Logo）
			var auxDrives []DriveKind
			for _, k := range AllDriveKinds {
				if !k.SupportsPersonalDrive {
					auxDrives = append(auxDrives, k)
				}
			}
			if len(auxDrives) > 0 {
				ui.Column(c).FillWidth().Gap(10).Children(func() {
					ui.Row(c).FillWidth().Padding(0, 4).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "视频与辅助凭证").FontSize(16).Bold().TextColor(s.OnSurface).Grow(1)
						ui.Textf(c, "%d 个平台", len(auxDrives)).FontSize(13).TextColor(s.OnSurfaceVariant)
					})
					ui.Column(c).FillWidth().Padding(4).Radius(24).Background(s.SurfaceContainerLow).Children(func() {
						for idx, k := range auxDrives {
							kind := k
							if idx > 0 {
								M3Divider(c, s, 12, 12)
							}
							abbr, _ := driveBrandBadge(kind.Key)
							acc, ok := a.store.PrimaryAccount(kind.Key)
							sub := "未配置凭证"
							if ok {
								sub = "已登录：" + acc.DisplayLabel()
							}
							btn := mobile.Ink(ui.ButtonBase(c.Key("mdrv-aux-" + kind.Key)).FillWidth().Padding(12).Radius(16).Clip()).Children(func() {
								ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
									RenderPlatformLogo(c, s, kind.Key, abbr, 40)
									ui.Column(c).Grow(1).Gap(2).Children(func() {
										ui.Text(c, kind.DisplayName).FontSize(15).TextColor(s.OnSurface)
										ui.Text(c, sub).FontSize(12).TextColor(s.OnSurfaceVariant)
									})
									ui.Icon(c, MatChevronRight).Size(20, 20).TextColor(s.OnSurfaceVariant)
								})
							})
							if btn.Clicked() {
								a.openAccountDialogLocked(kind.Key)
								a.pushMobilePage("account_login")
							}
						}
					})
				})
			}
		})
	})
}

// renderMobileDriveBrowserPage 全屏推入的个人网盘文件浏览器（对应 CloudDriveScreen.kt）。
func (a *App) renderMobileDriveBrowserPage(c *ui.Context, p Palette, dark bool) {
	kind := FindDriveKind(a.selectedDrive)
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, kind.DisplayName, func() {
			if len(a.driveBreadcrumbs) > 0 {
				a.driveBreadcrumbs = a.driveBreadcrumbs[:len(a.driveBreadcrumbs)-1]
				a.driveFileSearch = ""
				a.loadDriveFilesLocked()
			} else {
				a.popMobilePage()
			}
		}, func() {
			if MobileSubtlePillBtn(c.Key("mdb-acc"), p, dark, "账号").Clicked() {
				a.openAccountDialogLocked(kind.Key)
				a.pushMobilePage("account_login")
			}
		})

		ui.Scroll(c).Grow(1).FillWidth().Padding(4, 16, 24, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				// 搜索框 + 快捷操作行
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					if ui.TextInput(c.Key("mdb-search"), &a.driveFileSearch).Placeholder("搜索网盘文件…").Grow(1).Submitted() {
						a.loadDriveFilesLocked()
					}
					if MobileTonalPillBtn(c.Key("mdb-go"), p, "搜索").Clicked() {
						a.loadDriveFilesLocked()
					}
				})

				ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
					if MobileSubtlePillBtn(c.Key("mdb-ref"), p, dark, "刷新").Clicked() {
						a.loadDriveFilesLocked()
					}
					if MobileSubtlePillBtn(c.Key("mdb-mk"), p, dark, "新建文件夹").Clicked() {
						a.showNewFolder = !a.showNewFolder
					}
					if MobileSubtlePillBtn(c.Key("mdb-up"), p, dark, "上传文件").Clicked() {
						a.showUploadBar = !a.showUploadBar
					}
					if MobileSubtlePillBtn(c.Key("mdb-quota"), p, dark, "刷新容量").Clicked() {
						a.refreshDriveQuotaLocked(kind.Key)
					}
				})

				// 面包屑路径
				ui.Row(c).FillWidth().Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
					if FilterChip(c.Key("mdb-root"), p, "根目录", len(a.driveBreadcrumbs) == 0).Clicked() {
						a.driveBreadcrumbs = nil
						a.driveFileSearch = ""
						a.loadDriveFilesLocked()
					}
					for ci, cr := range a.driveBreadcrumbs {
						idx := ci
						crumb := cr
						if FilterChip(c.Key(fmt.Sprintf("mdb-cr-%d", idx)), p, crumb.Name, idx == len(a.driveBreadcrumbs)-1).Clicked() {
							a.driveBreadcrumbs = a.driveBreadcrumbs[:idx+1]
							a.driveFileSearch = ""
							a.loadDriveFilesLocked()
						}
					}
				})

				// 新建文件夹内联卡
				if a.showNewFolder {
					MobileTonalCard(c, p, dark, 16, 12, func() {
						ui.TextInput(c.Key("mdb-nf-in"), &a.newFolderInput).Placeholder("新文件夹名称…").FillWidth()
						if MobileTonalPillBtn(c.Key("mdb-nf-ok"), p, "确认新建").Disabled(strings.TrimSpace(a.newFolderInput) == "").Clicked() {
							name := strings.TrimSpace(a.newFolderInput)
							parentID := a.currentDriveParentID()
							drv := kind.Key
							a.showNewFolder = false
							a.newFolderInput = ""
							go func() {
								_, sec, _ := a.store.AccountSecret(drv)
								ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
								defer cancel()
								err := a.resolver.CreateFolder(ctx, drv, sec, parentID, name)
								a.mu.Lock()
								if err != nil {
									a.setToastLocked("新建失败：" + err.Error())
								} else {
									a.setToastLocked("已新建：" + name)
									a.loadDriveFilesLocked()
								}
								a.mu.Unlock()
								a.invalidate()
							}()
						}
					})
				}

				// 上传本地文件内联卡
				if a.showUploadBar {
					MobileTonalCard(c, p, dark, 16, 12, func() {
						ui.TextInput(c.Key("mdb-up-in"), &a.uploadPathInput).Placeholder("选择或输入本地文件路径…").FillWidth()
						ui.Row(c).Gap(8).Children(func() {
							if MobileSubtlePillBtn(c.Key("mdb-up-pick"), p, dark, "选择文件…").Clicked() {
								go func() {
									files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择待上传文件"})
									if err == nil && len(files) > 0 {
										a.mu.Lock()
										a.uploadPathInput = files[0]
										a.mu.Unlock()
										a.invalidate()
									}
								}()
							}
							if MobileTonalPillBtn(c.Key("mdb-up-ok"), p, "开始上传").Disabled(strings.TrimSpace(a.uploadPathInput) == "").Clicked() {
								lp := strings.Trim(strings.TrimSpace(a.uploadPathInput), "\"'")
								parentID := a.currentDriveParentID()
								drv := kind.Key
								a.showUploadBar = false
								a.setToastLocked("正在上传到 " + kind.DisplayName + "…")
								go func() {
									_, sec, _ := a.store.AccountSecret(drv)
									ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
									defer cancel()
									err := a.resolver.UploadLocalFile(ctx, drv, sec, parentID, lp)
									a.mu.Lock()
									if err != nil {
										a.setToastLocked("上传失败：" + err.Error())
									} else {
										a.uploadPathInput = ""
										a.setToastLocked("上传完成")
										a.loadDriveFilesLocked()
									}
									a.mu.Unlock()
									a.invalidate()
								}()
							}
						})
					})
				}

				// 重命名内联卡
				if a.renameItemID != "" {
					MobileTonalCard(c, p, dark, 16, 12, func() {
						ui.TextInput(c.Key("mdb-ren-in"), &a.renameInput).Placeholder("输入新文件名…").FillWidth()
						ui.Row(c).Gap(8).Children(func() {
							if MobileTonalPillBtn(c.Key("mdb-ren-ok"), p, "确认改名").Clicked() {
								var target parser.ResolvedItem
								for _, f := range a.driveFiles {
									if f.ID == a.renameItemID {
										target = f
										break
									}
								}
								newName := strings.TrimSpace(a.renameInput)
								drv := kind.Key
								a.renameItemID = ""
								go func() {
									_, sec, _ := a.store.AccountSecret(drv)
									ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
									defer cancel()
									err := a.resolver.RenameDriveItem(ctx, drv, sec, target, newName)
									a.mu.Lock()
									if err != nil {
										a.setToastLocked("重命名失败：" + err.Error())
									} else {
										a.setToastLocked("已重命名为：" + newName)
										a.loadDriveFilesLocked()
									}
									a.mu.Unlock()
									a.invalidate()
								}()
							}
							if MobileSubtlePillBtn(c.Key("mdb-ren-cancel"), p, dark, "取消").Clicked() {
								a.renameItemID = ""
							}
						})
					})
				}

				// 批量选中工具条（下载/移动/分享/删除）
				selCount := len(a.driveSelectedIDs)
				if selCount > 0 {
					MobileTonalCard(c, p, dark, 16, 12, func() {
						ui.Textf(c, "已选 %d 项", selCount).FontSize(13).Bold().TextColor(p.Primary)
						ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
							if MobileTonalPillBtn(c.Key("mdb-bdl"), p, "下载所选").Clicked() {
								var targets []parser.ResolvedItem
								for _, f := range a.driveFiles {
									if a.driveSelectedIDs[f.ID] && !f.IsDir {
										targets = append(targets, f)
									}
								}
								a.enqueueItemsAsyncLocked(targets, true, func() {
									a.pushMobilePage("")
								})
							}
							if MobileSubtlePillBtn(c.Key("mdb-bmv"), p, dark, "移动").Clicked() {
								a.showMoveBar = !a.showMoveBar
								if a.moveTargetInput == "" {
									if kind.Key == "baidu" || kind.Key == "c139" {
										a.moveTargetInput = "/"
									} else {
										a.moveTargetInput = "0"
									}
								}
							}
							if MobileSubtlePillBtn(c.Key("mdb-bsh"), p, dark, "分享").Clicked() {
								var targets []parser.ResolvedItem
								for _, f := range a.driveFiles {
									if a.driveSelectedIDs[f.ID] {
										targets = append(targets, f)
									}
								}
								drv := kind.Key
								go func() {
									_, sec, _ := a.store.AccountSecret(drv)
									ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
									defer cancel()
									res, err := a.resolver.CreateShareLink(ctx, drv, sec, targets, "", 7)
									a.mu.Lock()
									if err != nil {
										a.setToastLocked("创建分享失败：" + err.Error())
									} else {
										txt := res.URL
										if res.Passcode != "" {
											txt += " 提取码: " + res.Passcode
										}
										mygo.Clipboard.WriteText(txt)
										a.setToastLocked("分享已复制到剪贴板")
									}
									a.mu.Unlock()
									a.invalidate()
								}()
							}
							if MobileSubtlePillBtn(c.Key("mdb-bdel"), p, dark, "删除").Clicked() {
								var targets []parser.ResolvedItem
								for _, f := range a.driveFiles {
									if a.driveSelectedIDs[f.ID] {
										targets = append(targets, f)
									}
								}
								drv := kind.Key
								go func() {
									_, sec, _ := a.store.AccountSecret(drv)
									ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
									defer cancel()
									err := a.resolver.DeleteDriveItems(ctx, drv, sec, targets)
									a.mu.Lock()
									if err != nil {
										a.setToastLocked("删除失败：" + err.Error())
									} else {
										a.driveSelectedIDs = map[string]bool{}
										a.setToastLocked(fmt.Sprintf("已删除 %d 项", len(targets)))
										a.loadDriveFilesLocked()
									}
									a.mu.Unlock()
									a.invalidate()
								}()
							}
						})
						if a.showMoveBar {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								ui.TextInput(c.Key("mdb-mv-dest"), &a.moveTargetInput).Placeholder("目标文件夹 ID/路径").Grow(1)
								if MobileTonalPillBtn(c.Key("mdb-mv-ok"), p, "确认移动").Clicked() {
									var targets []parser.ResolvedItem
									for _, f := range a.driveFiles {
										if a.driveSelectedIDs[f.ID] {
											targets = append(targets, f)
										}
									}
									dest := strings.TrimSpace(a.moveTargetInput)
									drv := kind.Key
									a.showMoveBar = false
									go func() {
										_, sec, _ := a.store.AccountSecret(drv)
										ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
										defer cancel()
										err := a.resolver.MoveDriveItems(ctx, drv, sec, targets, dest)
										a.mu.Lock()
										if err != nil {
											a.setToastLocked("移动失败：" + err.Error())
										} else {
											a.driveSelectedIDs = map[string]bool{}
											a.setToastLocked("移动完成")
											a.loadDriveFilesLocked()
										}
										a.mu.Unlock()
										a.invalidate()
									}()
								}
							})
						}
					})
				}

				if a.driveBusy {
					ui.Progress(c, -1).Label("加载目录中")
				}
				if a.driveErr != "" {
					ui.Box(c).FillWidth().Padding(12).Radius(14).Background(p.ErrorContainer).Children(func() {
						ui.Text(c, a.driveErr).FontSize(13).TextColor(p.OnErrorContainer)
					})
				}

				if len(a.driveFiles) == 0 && !a.driveBusy && a.driveErr == "" {
					MobileTonalCard(c, p, dark, 20, 20, func() {
						ui.Text(c, "当前目录为空").FontSize(15).Bold().TextColor(p.OnSurface)
						ui.Text(c, "可点击上方「刷新」或「上传文件」。").FontSize(12).TextColor(p.OnSurfaceVariant)
					})
				}

				for i, f := range a.driveFiles {
					item := f
					checked := a.driveSelectedIDs[item.ID]
					MobileTonalCard(c.Key(fmt.Sprintf("mdbf-%d", i)), p, dark, 18, 12, func() {
						ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
							chk := ui.ButtonBase(c.Key(fmt.Sprintf("mdbchk-%d", i))).Width(28).Height(28).Radius(14).Background(mobileTrackColor(p, dark)).Center().Children(func() {
								t := "○"
								if checked {
									t = "✓"
								}
								ui.Text(c, t).FontSize(13).Bold().TextColor(p.Primary)
							})
							if chk.Clicked() {
								if checked {
									delete(a.driveSelectedIDs, item.ID)
								} else {
									a.driveSelectedIDs[item.ID] = true
								}
							}
							ui.Icon(c, FileIconFor(item.Name, item.IsDir)).Size(22, 22).TextColor(p.Primary)
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, item.Name).FontSize(14).Bold().TextColor(p.OnSurface)
								sub := FormatBytes(item.Size)
								if item.IsDir {
									sub = "文件夹"
								}
								ui.Text(c, sub).FontSize(11).TextColor(p.OnSurfaceVariant)
							})
						})
						ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
							if item.IsDir {
								if MobileTonalPillBtn(c.Key(fmt.Sprintf("mdbop-%d", i)), p, "进入目录").Clicked() {
									nextID := item.ID
									if item.Platform == "baidu" && item.Path != "" {
										nextID = item.Path
									}
									a.driveBreadcrumbs = append(a.driveBreadcrumbs, driveCrumb{ID: nextID, Name: item.Name})
									a.driveFileSearch = ""
									a.loadDriveFilesLocked()
								}
							} else {
								if MobileTonalPillBtn(c.Key(fmt.Sprintf("mdbdl-%d", i)), p, "下载").Clicked() {
									a.resolveAndEnqueueLocked(item, true, func() {
										a.pushMobilePage("")
									})
								}
								if isPreviewableImage(item.Name) {
									if MobileSubtlePillBtn(c.Key(fmt.Sprintf("mdbprv-%d", i)), p, dark, "预览").Clicked() {
										a.openMediaPreviewLocked(item)
									}
								}
							}
							if MobileSubtlePillBtn(c.Key(fmt.Sprintf("mdbren-%d", i)), p, dark, "改名").Clicked() {
								a.renameItemID = item.ID
								a.renameInput = item.Name
							}
						})
					})
				}
			})
		})
	})
}

// renderMobileWebDrivePage 全屏推入的官方网页网盘内嵌 WebView 页面。
func (a *App) renderMobileWebDrivePage(c *ui.Context, p Palette, dark bool) {
	var wd WebDriveMeta
	for _, item := range OfficialWebDrives {
		if item.ID == a.selectedWebDrive {
			wd = item
			break
		}
	}
	if wd.ID == "" {
		a.popMobilePage()
		return
	}
	wv, err := a.getOrCreateWebDriveViewLocked(wd)
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, wd.DisplayName, nil, func() {
			if wv != nil {
				if MobileSubtlePillBtn(c.Key("mwd-rel"), p, dark, "刷新").Clicked() {
					wv.Page().Reload()
				}
				if MobileTonalPillBtn(c.Key("mwd-parse"), p, "解析").Clicked() {
					cur := strings.TrimSpace(wv.Page().URL())
					if cur != "" {
						a.rawInput = cur
						a.pushMobilePage("")
						a.currentTab = TabResolve
						a.startResolveLocked(cur)
						a.pushMobilePage("resolve_result")
					}
				}
			}
		})
		if err != nil || wv == nil {
			ui.Box(c).FillWidth().Padding(16).Children(func() {
				MobileTonalCard(c, p, dark, 18, 16, func() {
					ui.Text(c, "内嵌网页初始化失败："+fmt.Sprint(err)).FontSize(13).TextColor(p.Error)
					if MobileTonalPillBtn(c.Key("mwd-ext"), p, "用系统浏览器打开").Clicked() {
						_ = platform.OpenURL(wd.EntryURL)
					}
				})
			})
		} else {
			ui.WebView(c.Key("mwd-wv-"+wd.ID), wv).FillWidth().Grow(1)
		}
	})
}
