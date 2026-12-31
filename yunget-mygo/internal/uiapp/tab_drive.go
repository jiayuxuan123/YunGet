package uiapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/provider"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

type driveCrumb struct {
	ID   string
	Name string
}

var driveLastAccMap = map[*App]map[string]string{}

func (a *App) findDriveKindOrPluginLocked(key string) DriveKind {
	low := strings.ToLower(strings.TrimSpace(key))
	if low == "" {
		return FindDriveKind(key)
	}
	for _, k := range AllDriveKinds {
		if strings.EqualFold(k.Key, low) {
			return k
		}
	}
	for _, al := range canonicalDriveAliases(low) {
		for _, k := range AllDriveKinds {
			if strings.EqualFold(k.Key, al) {
				return k
			}
		}
	}
	if spec, ok := a.findCloudProviderSpec(low); ok {
		name := strings.TrimSpace(spec.Name)
		if name == "" {
			name = spec.ID
		}
		dk := DriveKind{
			Key:                   spec.ID,
			DisplayName:           name,
			CredentialLabel:       "Cookie / Token",
			CredentialHint:        fmt.Sprintf("粘贴 %s 的 Cookie 或访问令牌（已由插件提供）", name),
			SupportsPersonalDrive: true,
		}
		if ls, ok := spec.LoginSpec.(map[string]any); ok {
			pickStr := func(keys ...string) string {
				for _, k := range keys {
					if v, ok := ls[k].(string); ok && strings.TrimSpace(v) != "" {
						return strings.TrimSpace(v)
					}
				}
				return ""
			}
			hasWebMethod := false
			if rawMethods, ok := ls["methods"].([]any); ok {
				for _, rm := range rawMethods {
					if s, ok := rm.(string); ok && strings.EqualFold(strings.TrimSpace(s), "weblogin") {
						hasWebMethod = true
						break
					}
				}
			}
			if lbl := pickStr("credentialLabel", "placeholder"); lbl != "" {
				dk.CredentialLabel = lbl
			}
			if hint := pickStr("hint", "placeholder"); hint != "" {
				dk.CredentialHint = hint
			}
			if wurl := pickStr("webLoginUrl"); wurl != "" {
				dk.WebLoginURL = wurl
			} else if hasWebMethod {
				if lurl := pickStr("loginUrl", "helpUrl"); lurl != "" {
					dk.WebLoginURL = lurl
				}
			}
		}
		return dk
	}
	return DriveKind{
		Key:                   low,
		DisplayName:           strings.TrimSpace(key),
		CredentialLabel:       "Cookie / Token",
		CredentialHint:        fmt.Sprintf("粘贴 %s 的凭证或访问令牌", strings.TrimSpace(key)),
		SupportsPersonalDrive: true,
	}
}

func sameDriveAlias(aKey, bKey string) bool {
	if strings.EqualFold(strings.TrimSpace(aKey), strings.TrimSpace(bKey)) {
		return true
	}
	for _, al := range canonicalDriveAliases(aKey) {
		for _, bl := range canonicalDriveAliases(bKey) {
			if al == bl {
				return true
			}
		}
	}
	return false
}

func (a *App) submitCreateFolderLocked(drv string) {
	name := strings.TrimSpace(a.newFolderInput)
	if name == "" {
		return
	}
	parentID := a.currentDriveParentID()
	a.showNewFolder = false
	a.newFolderInput = ""
	go func() {
		sec, _ := a.resolveDriveSecretWithPlugin(drv)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		handled, err := a.createFolderViaPlugin(ctx, drv, sec, parentID, name)
		if !handled {
			if provider.PureHostBuild {
				err = fmt.Errorf("未安装 %s 插件或插件未实现新建文件夹", drv)
			} else {
				err = a.resolver.CreateFolder(ctx, drv, sec, parentID, name)
			}
		}
		a.mu.Lock()
		if err != nil {
			a.setToastLocked("新建失败：" + err.Error())
		} else {
			a.setToastLocked("已新建文件夹：" + name)
			a.loadDriveFilesLocked()
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) submitRenameItemLocked(drv string) {
	newName := strings.TrimSpace(a.renameInput)
	if newName == "" || a.renameItemID == "" {
		return
	}
	var target parser.ResolvedItem
	for _, f := range a.driveFiles {
		if f.ID == a.renameItemID {
			target = f
			break
		}
	}
	a.renameItemID = ""
	go func() {
		sec, _ := a.resolveDriveSecretWithPlugin(drv)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		handled, err := a.renameItemViaPlugin(ctx, drv, sec, target, newName)
		if !handled {
			if provider.PureHostBuild {
				err = fmt.Errorf("未安装 %s 插件或插件未实现重命名", drv)
			} else {
				err = a.resolver.RenameDriveItem(ctx, drv, sec, target, newName)
			}
		}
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

func (a *App) currentDriveParentID() string {
	if len(a.driveBreadcrumbs) == 0 {
		return ""
	}
	return a.driveBreadcrumbs[len(a.driveBreadcrumbs)-1].ID
}

func (a *App) loadDriveFilesLocked() {
	if a.isPolicyBlockedLocked() {
		return
	}
	drv := a.selectedDrive
	kw := strings.TrimSpace(a.driveFileSearch)
	parentID := a.currentDriveParentID()
	a.driveLoadSeq++
	seq := a.driveLoadSeq
	a.driveBusy = true
	a.driveErr = ""
	a.driveSelectedIDs = map[string]bool{}

	go func() {
		_, sec, ok := a.accountSecretByAliases(drv)
		if spec, found := a.findCloudProviderSpec(drv); found {
			if vsec := a.resolvePluginSecret(spec.PluginID, sec); vsec != "" {
				sec = vsec
				ok = true
			}
		}
		if !ok || sec == "" {
			a.mu.Lock()
			if a.driveLoadSeq == seq {
				a.driveBusy = false
				a.driveFiles = nil
				a.driveErr = "尚未登录该网盘，点击右上角「立即登录」配置账号。"
			}
			a.mu.Unlock()
			a.invalidate()
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
		defer cancel()
		items, handled, err := a.listDriveDirViaPlugin(ctx, drv, sec, parentID, kw)
		if !handled {
			if provider.PureHostBuild {
				err = fmt.Errorf("未安装 %s 的网盘插件或该插件未实现目录浏览", drv)
			} else {
				items, err = a.resolver.ListDriveDir(ctx, drv, sec, parentID, kw)
			}
		}
		a.mu.Lock()
		if a.driveLoadSeq == seq {
			a.driveBusy = false
			if err != nil {
				a.driveErr = err.Error()
			} else {
				a.driveFiles = items
			}
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) refreshDriveQuotaLocked(drv string) {
	go func() {
		_, sec, ok := a.accountSecretByAliases(drv)
		if spec, found := a.findCloudProviderSpec(drv); found {
			if vsec := a.resolvePluginSecret(spec.PluginID, sec); vsec != "" {
				sec = vsec
				ok = true
			}
		}
		if !ok || sec == "" {
			a.notify("尚未登录该网盘，无法查询容量")
			return
		}
		acc, _ := a.primaryAccountByAliases(drv)
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		q, handled, err := a.fetchQuotaViaPlugin(ctx, drv, sec)
		if !handled {
			if provider.PureHostBuild {
				err = fmt.Errorf("未安装 %s 插件或插件未实现容量查询", drv)
			} else {
				q, err = a.resolver.FetchQuota(ctx, drv, sec)
			}
		}
		if err != nil {
			a.notify("查询容量失败：" + err.Error())
			return
		}
		if q == nil {
			a.notify("该网盘暂不支持查询实时容量")
			return
		}
		_ = a.store.SaveAccountEx(drv, acc.Nickname, acc.Remark, sec, q.UsedBytes, q.TotalBytes, false)
		a.mu.Lock()
		a.setToastLocked(fmt.Sprintf("已更新容量：%s / %s", FormatBytes(q.UsedBytes), FormatBytes(q.TotalBytes)))
		a.mu.Unlock()
		a.invalidate()
	}()
}

// renderDriveTab 1:1 复刻 DesktopDriveTab.kt 左右分栏，并在手机竖屏（<760dp）自动切换为顶部网盘切换栏 + 全宽文件区。
func (a *App) renderDriveTab(c *ui.Context, p Palette, _ store.Settings) {
	entries := a.availableDriveEntriesLocked()
	if len(entries) > 0 && a.selectedWebDrive == "" {
		foundCur := false
		for _, ent := range entries {
			if strings.EqualFold(ent.ID, a.selectedDrive) {
				foundCur = true
				break
			}
		}
		if !foundCur {
			a.selectedDrive = entries[0].ID
		}
	}
	vw, _ := c.Size()
	compact := vw < 760
	if compact {
		ui.Column(c).Fill().Children(func() {
			ui.Box(c).FillWidth().Background(p.Surface).Children(func() {
				ui.ScrollHorizontal(c.Key("mdrv-chips-scroll")).FillWidth().Padding(8, 12).Gap(6).AlignItems(ui.Center).Children(func() {
					for _, ent := range entries {
						e := ent
						_, logged := a.primaryAccountByAliases(e.ID)
						selected := a.selectedWebDrive == "" && strings.EqualFold(a.selectedDrive, e.ID)
						lbl := e.Name
						if logged {
							lbl += " ✓"
						}
						if FilterChip(c.Key("mdrv-"+e.ID), p, lbl, selected).Clicked() {
							a.selectedWebDrive = ""
							a.selectedDrive = e.ID
							a.driveFiles = nil
							a.driveErr = ""
							a.driveBreadcrumbs = nil
							a.driveSelectedIDs = map[string]bool{}
							if logged {
								a.loadDriveFilesLocked()
							}
						}
					}
					if !provider.PureHostBuild {
						for _, w := range OfficialWebDrives {
							wd := w
							if FilterChip(c.Key("mwdrv-"+wd.ID), p, wd.DisplayName+"(网页)", a.selectedWebDrive == wd.ID).Clicked() {
								a.selectedWebDrive = wd.ID
							}
						}
					}
				})
			})
			HDivider(c, p)
			a.renderDriveDetailPane(c, p)
		})
		return
	}

	ui.Row(c).Fill().Children(func() {
		width, _ := c.Size()
		listWidth := float32(218)
		if width < 980 {
			listWidth = 174
		}
		ui.Column(c).Width(listWidth).Shrink(0).FillHeight().Padding(24, 12).Gap(12).Background(p.SurfaceContainer).Children(func() {
			ui.Text(c, "我的网盘").FontSize(18).Bold().TextColor(p.OnSurface).Padding(0, 6)
			ui.Row(c).FillWidth().Height(34).Shrink(0).AlignItems(ui.Center).Children(func() {
				SearchPillInput(c, p, "drv-list-search", &a.driveSearch, "搜索网盘…", 0)
			})
			term := strings.ToLower(strings.TrimSpace(a.driveSearch))

			ui.Scroll(c.Key("drv-nav-scroll")).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(0, 0, 12, 0).Gap(4).Children(func() {
					matchedNative := 0
					for _, ent := range entries {
						e := ent
						if term != "" && !strings.Contains(strings.ToLower(e.Name), term) && !strings.Contains(strings.ToLower(e.ID), term) {
							continue
						}
						matchedNative++
						acc, logged := a.primaryAccountByAliases(e.ID)
						selected := a.selectedWebDrive == "" && strings.EqualFold(a.selectedDrive, e.ID)
						bg := ui.Transparent
						if selected {
							bg = p.SurfaceContainerHigh
							if p.Dark {
								bg = p.SurfaceContainerHighest
							}
						}
						card := ui.ButtonBase(c.Key("dside-"+e.ID)).FillWidth().Padding(8, 10).Radius(8).Background(bg).HoverBackground(p.SurfaceContainerHigh).Children(func() {
							ui.Column(c).FillWidth().Gap(4).Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
									ui.Row(c).Grow(1).Gap(8).AlignItems(ui.Center).Children(func() {
										if selected {
											ui.Box(c).Width(3).Height(16).Radius(2).Background(p.Primary).Shrink(0)
										}
										badgeBg, badgeFg := p.SurfaceContainer, p.OnSurfaceVariant
										if selected {
											badgeBg, badgeFg = p.PrimaryContainer, p.OnPrimaryContainer
										}
										mark := driveShortMark(e.ID, e.Name)
										markSize := float32(11)
										if len([]rune(mark)) >= 3 {
											markSize = 8.5
										} else if len([]rune(mark)) == 2 {
											markSize = 9.5
										}
										ui.Box(c).Size(22, 22).Radius(6).Background(badgeBg).Shrink(0).Center().Children(func() {
											ui.Text(c, mark).FontSize(markSize).Bold().TextColor(badgeFg)
										})
										t := ui.Text(c, e.Name).FontSize(14).TextColor(p.OnSurface).MaxLines(1)
										if selected {
											t.Bold()
										}
										if e.IsPlugin && !logged {
											ui.Box(c).Shrink(0).Padding(1, 5).Radius(6).Background(p.PrimaryContainer).Children(func() {
												ui.Text(c, "插件").FontSize(10).Bold().TextColor(p.OnPrimaryContainer).MaxLines(1)
											})
										}
									})
									if logged {
										ui.Text(c, "已登录").FontSize(11).TextColor(p.Primary).Shrink(0)
									}
								})
								if logged {
									ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
										ui.Text(c, acc.DisplayLabel()).FontSize(11).TextColor(p.OnSurfaceVariant).MaxLines(1).Grow(1)
										if e.IsPlugin {
											ui.Box(c).Shrink(0).Padding(1, 5).Radius(6).Background(p.PrimaryContainer).Children(func() {
												ui.Text(c, "插件").FontSize(10).Bold().TextColor(p.OnPrimaryContainer).MaxLines(1)
											})
										}
									})
									if acc.TotalBytes > 0 {
										ratio := float64(acc.UsedBytes) / float64(acc.TotalBytes)
										if ratio < 0 {
											ratio = 0
										}
										if ratio > 1 {
											ratio = 1
										}
										ui.Progress(c, ratio).Label(e.Name + "配额")
										ui.Textf(c, "%s / %s", FormatBytes(acc.UsedBytes), FormatBytes(acc.TotalBytes)).FontSize(10).TextColor(p.OnSurfaceVariant)
									}
								}
							})
						})
						if card.Clicked() {
							a.selectedWebDrive = ""
							a.selectedDrive = e.ID
							a.driveFiles = nil
							a.driveErr = ""
							a.driveBreadcrumbs = nil
							a.driveSelectedIDs = map[string]bool{}
							if logged {
								a.loadDriveFilesLocked()
							}
						}
					}

					// 网页版网盘（仅非纯净宿主模式展示）
					matchedWeb := 0
					if !provider.PureHostBuild {
						ui.Text(c, "网页版网盘").FontSize(11).Bold().TextColor(p.OnSurfaceVariant).Padding(6, 4, 2, 4)
						for _, w := range OfficialWebDrives {
							wd := w
							if term != "" && !strings.Contains(strings.ToLower(wd.DisplayName), term) && !strings.Contains(strings.ToLower(wd.ID), term) {
								continue
							}
							matchedWeb++
							selected := a.selectedWebDrive == wd.ID
							bg := ui.Transparent
							if selected {
								bg = p.SurfaceContainerHigh
								if p.Dark {
									bg = p.SurfaceContainerHighest
								}
							}
							btn := ui.ButtonBase(c.Key("wside-"+wd.ID)).FillWidth().Padding(8, 10).Radius(8).Background(bg).HoverBackground(p.SurfaceContainerHigh).Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
									ui.Text(c, wd.DisplayName).FontSize(13).TextColor(p.OnSurface).Grow(1)
									DesktopPill(c, p, "网页")
								})
							})
							if btn.Clicked() {
								a.selectedWebDrive = wd.ID
							}
						}
					}
					if matchedNative == 0 && provider.PureHostBuild {
						ui.Column(c).FillWidth().Padding(10).Gap(8).Radius(10).Background(p.SurfaceContainer).Children(func() {
							ui.Text(c, "纯净宿主模式 · 尚未安装网盘插件").FontSize(12).Bold().TextColor(p.OnSurface)
							ui.Text(c, "安装网盘插件或导入 .ygpack 整合包后即可在此登录与管理网盘。").FontSize(11).TextColor(p.OnSurfaceVariant)
							if PrimaryBtn(c.Key("pure-open-pl"), p, "安装网盘插件").FillWidth().Clicked() {
								a.showPluginMarket = false
								a.currentTab = TabPlugins
								a.pluginModalTab = 0
								a.pluginMarketSubTab = 0
							}
						})
					}
					if matchedNative == 0 && matchedWeb == 0 && !provider.PureHostBuild {
						ui.Text(c, "未找到匹配的网盘").FontSize(12).TextColor(p.OnSurfaceVariant).Padding(6)
					}
				})
			})

			HDivider(c, p)
			ui.Text(c, "辅助凭证（解析加速）").FontSize(11).TextColor(p.OnSurfaceVariant)
			_, ghLogged := a.store.PrimaryAccount("github")
			ghLbl := "GitHub"
			if ghLogged {
				ghLbl = "GitHub ✓"
			}
			if OutlinedBtn(c.Key("dside-gh"), p, ghLbl).FillWidth().Clicked() {
				a.openAccountDialogLocked("github")
			}
		})

		ui.Box(c).Width(1).FillHeight().Background(p.OutlineVariant)
		driveKey := a.selectedDrive
		if a.selectedWebDrive != "" {
			driveKey = "web:" + a.selectedWebDrive
		}
		a.driveDriveSwitchMotionLocked(c, driveKey)
		ui.Box(c.Key("drive-detail-stage")).Grow(1).FillHeight().Clip().AttachMotion("drive-files").Children(func() {
			a.renderDriveDetailPane(c, p)
		})
	})
}

func (a *App) renderDriveDetailPane(c *ui.Context, p Palette) {
	if a.selectedWebDrive != "" {
		var wd WebDriveMeta
		for _, item := range OfficialWebDrives {
			if item.ID == a.selectedWebDrive {
				wd = item
				break
			}
		}
		ui.Box(c).Grow(1).Fill().Padding(16).Children(func() {
			a.renderEmbeddedWebDrive(c, p, wd)
		})
		return
	}
	ui.Scroll(c.Key("drv-main-scroll")).Grow(1).Fill().Padding(20).Children(func() {
		if provider.PureHostBuild && len(a.availableDriveEntriesLocked()) == 0 {
			emptyPanel(
				c, p, IconCloud,
				"纯净宿主模式 · 尚未安装网盘插件",
				"当前构建不包含任何硬编码网盘。前往「插件与模组」一键安装官方全量整合包或单个网盘插件即可使用。",
				"前往安装网盘插件",
				func() {
					a.showPluginMarket = false
					a.currentTab = TabPlugins
					a.pluginModalTab = 0
					a.pluginMarketSubTab = 0
				},
			)
			return
		}
		kind := a.findDriveKindOrPluginLocked(a.selectedDrive)
		curAcc, logged := a.primaryAccountByAliases(kind.Key)
		allAccs := a.accountsOfByAliases(kind.Key)
		accCache := driveLastAccMap[a]
		if accCache == nil {
			accCache = map[string]string{}
			driveLastAccMap[a] = accCache
		}
		prevAccID := accCache[kind.Key]
		if !logged {
			if prevAccID != "" {
				delete(accCache, kind.Key)
				a.driveAutoInit = false
				a.driveFiles = nil
				a.driveBreadcrumbs = nil
				a.driveSelectedIDs = map[string]bool{}
				a.driveErr = ""
			}
		} else if prevAccID != curAcc.ID {
			accCache[kind.Key] = curAcc.ID
			a.driveAutoInit = true
			a.driveFiles = nil
			a.driveBreadcrumbs = nil
			a.driveSelectedIDs = map[string]bool{}
			a.driveErr = ""
			if !a.driveBusy {
				a.loadDriveFilesLocked()
			}
		} else if !a.driveAutoInit && len(a.driveFiles) == 0 && !a.driveBusy && a.driveErr == "" {
			a.driveAutoInit = true
			a.loadDriveFilesLocked()
		}

		ui.Column(c).FillWidth().Gap(14).Children(func() {
			// 头部行：网盘名 + 主账号胶囊 + 多账号切换 + 操作按钮（1:1 对齐 L460-520）
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Text(c, kind.DisplayName).FontSize(24).Bold().TextColor(p.OnSurface)
						if logged {
							DesktopPill(c, p, curAcc.DisplayLabel())
						}
						if len(allAccs) > 1 {
							for _, acc := range allAccs {
								ac := acc
								if FilterChip(c.Key("dacc-"+ac.ID), p, ac.DisplayLabel(), ac.IsPrimary).Clicked() && !ac.IsPrimary {
									_ = a.store.SetPrimaryAccount(kind.Key, ac.ID)
									a.driveBreadcrumbs = nil
									a.driveFiles = nil
									a.setToastLocked("已切换账号：" + ac.DisplayLabel())
									a.loadDriveFilesLocked()
								}
							}
						}
						if logged {
							if FilterChip(c.Key("dacc-add-"+kind.Key), p, "+ 添加账号", false).Clicked() {
								a.openAccountDialogLocked(kind.Key)
								a.accAddAsNew = true
							}
						}
					})
					if logged && curAcc.TotalBytes > 0 {
						ui.Textf(c, "容量：%s / %s", FormatBytes(curAcc.UsedBytes), FormatBytes(curAcc.TotalBytes)).FontSize(12).TextColor(p.OnSurfaceVariant)
					}
				})
				ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
					accBtnLbl := "立即登录"
					if logged {
						accBtnLbl = "账号管理"
					}
					if logged && OutlinedBtn(c.Key("drv-acc-btn"), p, accBtnLbl).Clicked() {
						a.openAccountDialogLocked(kind.Key)
					}
					if logged {
						if OutlinedBtn(c.Key("drv-quota"), p, "刷新容量").Clicked() {
							a.refreshDriveQuotaLocked(kind.Key)
						}
						if OutlinedBtn(c.Key("drv-mkdir-toggle"), p, "新建文件夹").Clicked() {
							a.showNewFolder = !a.showNewFolder
						}
						if OutlinedBtn(c.Key("drv-up-toggle"), p, "上传文件").Clicked() {
							a.showUploadBar = !a.showUploadBar
						}
						if kind.Key == "c139" && OutlinedBtn(c.Key("drv-empty-trash"), p, "清空回收站").Disabled(a.driveBusy).Clicked() {
							drvKey := kind.Key
							a.driveBusy = true
							go func() {
								_, sec, _ := a.store.AccountSecret(drvKey)
								ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
								defer cancel()
								n, err := a.resolver.EmptyDriveRecycleBin(ctx, drvKey, sec)
								a.mu.Lock()
								a.driveBusy = false
								if err != nil {
									a.setToastLocked("清空回收站失败：" + err.Error())
								} else if n == 0 {
									a.setToastLocked("139 回收站当前已为空")
								} else {
									a.setToastLocked(fmt.Sprintf("已彻底清空 139 回收站（共 %d 项），云盘空间即将释放", n))
									a.refreshDriveQuotaLocked(drvKey)
								}
								a.mu.Unlock()
								a.invalidate()
							}()
						}
						if OutlinedBtn(c.Key("drv-refresh"), p, "刷新").Disabled(a.driveBusy).Clicked() {
							a.loadDriveFilesLocked()
						}
					}
				})
			})

			if !logged {
				emptyPanel(
					c, p, IconCloud,
					"连接"+kind.DisplayName,
					"登录后可以浏览文件、上传和下载。",
					"立即登录" + kind.DisplayName,
					func() { a.openAccountDialogLocked(kind.Key) },
				)
				return
			}

			// 目录面包屑导航（1:1 复刻 DesktopDriveTab 路径切换）
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
				if FilterChip(c.Key("crumb-root"), p, "根目录", len(a.driveBreadcrumbs) == 0).Clicked() {
					a.driveBreadcrumbs = nil
					a.driveFileSearch = ""
					a.loadDriveFilesLocked()
				}
				for ci, cr := range a.driveBreadcrumbs {
					idx := ci
					crumb := cr
					ui.Text(c, "/").FontSize(12).TextColor(p.OnSurfaceVariant)
					if FilterChip(c.Key(fmt.Sprintf("crumb-%d", idx)), p, crumb.Name, idx == len(a.driveBreadcrumbs)-1).Clicked() {
						a.driveBreadcrumbs = a.driveBreadcrumbs[:idx+1]
						a.driveFileSearch = ""
						a.loadDriveFilesLocked()
					}
				}
			})

			// 内联新建文件夹栏
			if a.showNewFolder {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					if ui.TextInput(c.Key("drv-newfolder-in"), &a.newFolderInput).Placeholder("输入新文件夹名称…").Grow(1).Submitted() {
						a.submitCreateFolderLocked(kind.Key)
					}
					if PrimaryBtn(c.Key("drv-newfolder-ok"), p, "确认新建").Disabled(strings.TrimSpace(a.newFolderInput) == "").Clicked() {
						a.submitCreateFolderLocked(kind.Key)
					}
				})
			}

			// 内联上传本地文件栏
			if a.showUploadBar {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c.Key("drv-upload-in"), &a.uploadPathInput).Placeholder("输入或浏览选择待上传的本地文件…").Grow(1)
					if OutlinedBtn(c.Key("drv-upload-pick"), p, "浏览文件…").Clicked() {
						title := "选择要上传到 " + kind.DisplayName + " 的本地文件"
						go func() {
							files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
								Parent: a.win,
								Title:  title,
							})
							if err == nil && len(files) > 0 && strings.TrimSpace(files[0]) != "" {
								a.mu.Lock()
								a.uploadPathInput = files[0]
								a.mu.Unlock()
								a.invalidate()
							}
						}()
					}
					if PrimaryBtn(c.Key("drv-upload-ok"), p, "开始上传").Disabled(strings.TrimSpace(a.uploadPathInput) == "").Clicked() {
						lp := strings.Trim(strings.TrimSpace(a.uploadPathInput), "\"'")
						parentID := a.currentDriveParentID()
						drv := kind.Key
						a.showUploadBar = false
						a.setToastLocked("正在上传本地文件到 " + kind.DisplayName + "…")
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
								a.setToastLocked("上传完成，已刷新目录")
								a.loadDriveFilesLocked()
							}
							a.mu.Unlock()
							a.invalidate()
						}()
					}
				})
			}

			// 内联重命名栏
			if a.renameItemID != "" {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					if ui.TextInput(c.Key("drv-ren-in"), &a.renameInput).Placeholder("输入新文件名…").Grow(1).Submitted() {
						a.submitRenameItemLocked(kind.Key)
					}
					if PrimaryBtn(c.Key("drv-ren-ok"), p, "确认重命名").Disabled(strings.TrimSpace(a.renameInput) == "").Clicked() {
						a.submitRenameItemLocked(kind.Key)
					}
					if OutlinedBtn(c.Key("drv-ren-cancel"), p, "取消").Clicked() {
						a.renameItemID = ""
					}
				})
			}

			// 搜索栏（响应社区需求：个人网盘文件搜索！）
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.TextInput(c.Key("drv-file-search"), &a.driveFileSearch).Placeholder("搜索个人网盘文件（支持服务端全盘搜索，留空列当前目录）…").Grow(1).Submitted() {
					a.loadDriveFilesLocked()
				}
				if PrimaryBtn(c.Key("drv-file-search-go"), p, "搜索 / 浏览").Disabled(a.driveBusy).Clicked() {
					a.loadDriveFilesLocked()
				}
			})

			if a.driveBusy {
				ui.Progress(c, -1).Label("正在加载网盘目录")
			}
			if a.driveErr != "" {
				ui.Box(c).FillWidth().Padding(10, 14).Radius(12).Background(p.ErrorContainer).Children(func() {
					ui.Text(c, a.driveErr).FontSize(12).TextColor(p.OnErrorContainer)
				})
			}

			if len(a.driveFiles) == 0 && !a.driveBusy && a.driveErr == "" {
				DesktopEmptyCard(c, p, "当前目录暂无文件", "点击上方「刷新」或输入关键词执行全盘搜索。", "立即加载根目录", func() {
					a.loadDriveFilesLocked()
				})
			} else if len(a.driveFiles) > 0 {
				selCount := len(a.driveSelectedIDs)
				CardSurface(c, p, 12, func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Textf(c, "共 %d 个文件 / 目录（已选 %d）", len(a.driveFiles), selCount).FontSize(12).TextColor(p.OnSurfaceVariant)
						renderFileSortChips(c, p, "drv-sort", &a.driveSort)
						ui.Box(c).Grow(1)
						if OutlinedBtn(c.Key("drv-sel-all"), p, "全选").Clicked() {
							for _, f := range a.driveFiles {
								a.driveSelectedIDs[f.ID] = true
							}
						}
						if selCount > 0 {
							if PrimaryBtn(c.Key("drv-batch-dl"), p, fmt.Sprintf("下载所选 (%d)", selCount)).Clicked() {
								var targets []parser.ResolvedItem
								for _, f := range a.driveFiles {
									if a.driveSelectedIDs[f.ID] && !f.IsDir {
										targets = append(targets, f)
									}
								}
								a.enqueueItemsAsyncLocked(targets, true, nil)
							}
							if OutlinedBtn(c.Key("drv-batch-move"), p, "移动所选").Clicked() {
								a.showMoveBar = !a.showMoveBar
								if a.moveTargetInput == "" {
									if kind.Key == "baidu" || kind.Key == "c139" {
										a.moveTargetInput = "/"
									} else {
										a.moveTargetInput = "0"
									}
								}
							}
							if OutlinedBtn(c.Key("drv-batch-share"), p, "创建分享").Clicked() {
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
										a.setToastLocked("分享已创建并复制到剪贴板：" + txt)
									}
									a.mu.Unlock()
									a.invalidate()
								}()
							}
							if DangerBtn(c.Key("drv-batch-del"), p, "删除所选").Clicked() {
								var targets []parser.ResolvedItem
								for _, f := range a.driveFiles {
									if a.driveSelectedIDs[f.ID] {
										targets = append(targets, f)
									}
								}
								drv := kind.Key
								go func() {
									sec, _ := a.resolveDriveSecretWithPlugin(drv)
									ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
									defer cancel()
									handled, err := a.deleteItemsViaPlugin(ctx, drv, sec, targets)
									if !handled {
										if provider.PureHostBuild {
											err = fmt.Errorf("未安装 %s 插件或插件未实现删除", drv)
										} else {
											err = a.resolver.DeleteDriveItems(ctx, drv, sec, targets)
										}
									}
									a.mu.Lock()
									if err != nil {
										a.setToastLocked("删除失败：" + err.Error())
									} else {
										a.setToastLocked(fmt.Sprintf("已删除 %d 项", len(targets)))
										a.loadDriveFilesLocked()
									}
									a.mu.Unlock()
									a.invalidate()
								}()
							}
						}
					})
					if a.showMoveBar && selCount > 0 {
						ui.Column(c.Key("drv-move-bar")).FillWidth().Padding(10).Gap(8).Radius(12).Background(p.SurfaceContainerHigh).Border(1, p.OutlineVariant).Children(func() {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								ui.TextInput(c.Key("drv-move-dest"), &a.moveTargetInput).Placeholder("目标文件夹 ID 或路径（如 0 或 /文档）…").Grow(1)
								if OutlinedBtn(c.Key("drv-move-root"), p, "根目录").Clicked() {
									if kind.Key == "baidu" || kind.Key == "c139" {
										a.moveTargetInput = "/"
									} else {
										a.moveTargetInput = "0"
									}
								}
								if PrimaryBtn(c.Key("drv-move-ok"), p, "确认移动").Disabled(strings.TrimSpace(a.moveTargetInput) == "").Clicked() {
									var targets []parser.ResolvedItem
									for _, f := range a.driveFiles {
										if a.driveSelectedIDs[f.ID] {
											targets = append(targets, f)
										}
									}
									dest := strings.TrimSpace(a.moveTargetInput)
									drv := kind.Key
									a.showMoveBar = false
									a.setToastLocked(fmt.Sprintf("正在移动 %d 项到 %s…", len(targets), dest))
									go func() {
										sec, _ := a.resolveDriveSecretWithPlugin(drv)
										ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
										defer cancel()
										handled, err := a.moveItemsViaPlugin(ctx, drv, sec, targets, dest)
										if !handled {
											if provider.PureHostBuild {
												err = fmt.Errorf("未安装 %s 插件或插件未实现移动", drv)
											} else {
												err = a.resolver.MoveDriveItems(ctx, drv, sec, targets, dest)
											}
										}
										a.mu.Lock()
										if err != nil {
											a.setToastLocked("移动失败：" + err.Error())
										} else {
											a.driveSelectedIDs = map[string]bool{}
											a.setToastLocked(fmt.Sprintf("已移动 %d 项", len(targets)))
											a.loadDriveFilesLocked()
										}
										a.mu.Unlock()
										a.invalidate()
									}()
								}
							})
							// 快捷选择当前目录下的子文件夹作为目标
							var subDirs []parser.ResolvedItem
							for _, f := range a.driveFiles {
								if f.IsDir && !a.driveSelectedIDs[f.ID] {
									subDirs = append(subDirs, f)
								}
							}
							if len(subDirs) > 0 {
								ui.Row(c).FillWidth().Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
									ui.Text(c, "快捷目标：").FontSize(11).TextColor(p.OnSurfaceVariant)
									for di, sd := range subDirs {
										if di >= 8 {
											break
										}
										dirItem := sd
										targetVal := dirItem.ID
										if kind.Key == "baidu" && dirItem.Path != "" {
											targetVal = dirItem.Path
										}
										if FilterChip(c.Key("mvdir-"+dirItem.ID), p, dirItem.Name, a.moveTargetInput == targetVal).Clicked() {
											a.moveTargetInput = targetVal
										}
									}
								})
							}
						})
					}
					HDivider(c, p)
					sortedDriveOrder := SortedResolvedIndices(a.driveFiles, a.driveSort)
					for _, origIdx := range sortedDriveOrder {
						i := origIdx
						item := a.driveFiles[i]
						checked := a.driveSelectedIDs[item.ID]
						rowEl := ui.Row(c.Key(fmt.Sprintf("df-%d", i))).FillWidth().Padding(8, 8).Gap(10).AlignItems(ui.Center).Wrap().Radius(10).Background(p.Surface).Border(1, p.OutlineVariant).Children(func() {
							if FilterChip(c.Key(fmt.Sprintf("dfchk-%d", i)), p, map[bool]string{true: "✓", false: "○"}[checked], checked).Clicked() {
								if checked {
									delete(a.driveSelectedIDs, item.ID)
								} else {
									a.driveSelectedIDs[item.ID] = true
								}
							}
							FileIconBadge(c, p, item.Name, item.IsDir, 32, 18)
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, item.Name).FontSize(13).Bold().TextColor(p.OnSurface).MaxLines(1).TooltipTruncated()
								sub := FormatBytes(item.Size)
								if item.IsDir {
									sub = "文件夹"
								}
								if item.Path != "" {
									sub += " · " + item.Path
								}
								ui.Text(c, sub).FontSize(11).TextColor(p.OnSurfaceVariant)
							})
							ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
								if !item.IsDir && isPreviewableImage(item.Name) {
									if OutlinedBtn(c.Key(fmt.Sprintf("dfprev-%d", i)), p, "预览").Clicked() {
										a.openMediaPreviewLocked(item)
									}
								}
								if OutlinedBtn(c.Key(fmt.Sprintf("dfren-%d", i)), p, "改名").Clicked() {
									a.renameItemID = item.ID
									a.renameInput = item.Name
								}
								if item.IsDir {
									if OutlinedBtn(c.Key(fmt.Sprintf("dfopen-%d", i)), p, "进入目录").Clicked() {
										nextID := item.ID
										if item.Platform == "baidu" && item.Path != "" {
											nextID = item.Path
										}
										a.driveBreadcrumbs = append(a.driveBreadcrumbs, driveCrumb{ID: nextID, Name: item.Name})
										a.driveFileSearch = ""
										a.loadDriveFilesLocked()
									}
								} else {
									if PrimaryBtn(c.Key(fmt.Sprintf("dfdl-%d", i)), p, "下载").Clicked() {
										a.resolveAndEnqueueLocked(item, true, nil)
									}
								}
							})
						})
						itCopy := item
						drvKey := kind.Key
						rowEl.HoverBackground(p.SurfaceContainerLow).ContextMenu(func(m *ui.Menu) {
							if itCopy.IsDir {
								m.Item("进入目录").OnClick(func() {
									a.mu.Lock()
									nextID := itCopy.ID
									if itCopy.Platform == "baidu" && itCopy.Path != "" {
										nextID = itCopy.Path
									}
									a.driveBreadcrumbs = append(a.driveBreadcrumbs, driveCrumb{ID: nextID, Name: itCopy.Name})
									a.driveFileSearch = ""
									a.loadDriveFilesLocked()
									a.mu.Unlock()
									a.invalidate()
								})
							} else {
								m.Item("高速下载").Trailing(FormatBytes(itCopy.Size)).OnClick(func() {
									a.mu.Lock()
									a.resolveAndEnqueueLocked(itCopy, true, nil)
									a.mu.Unlock()
									a.invalidate()
								})
								if isPreviewableImage(itCopy.Name) {
									m.Item("在线预览").OnClick(func() {
										a.mu.Lock()
										a.openMediaPreviewLocked(itCopy)
										a.mu.Unlock()
										a.invalidate()
									})
								}
							}
							m.Item("重命名").OnClick(func() {
								a.mu.Lock()
								a.renameItemID = itCopy.ID
								a.renameInput = itCopy.Name
								a.mu.Unlock()
								a.invalidate()
							})
							m.Item("移动到…").OnClick(func() {
								a.mu.Lock()
								a.driveSelectedIDs = map[string]bool{itCopy.ID: true}
								a.showMoveBar = true
								if a.moveTargetInput == "" {
									if drvKey == "baidu" || drvKey == "c139" {
										a.moveTargetInput = "/"
									} else {
										a.moveTargetInput = "0"
									}
								}
								a.mu.Unlock()
								a.invalidate()
							})
							m.Item("创建分享链接").OnClick(func() {
								go func() {
									_, sec, _ := a.store.AccountSecret(drvKey)
									ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
									defer cancel()
									res, err := a.resolver.CreateShareLink(ctx, drvKey, sec, []parser.ResolvedItem{itCopy}, "", 7)
									a.mu.Lock()
									if err != nil {
										a.setToastLocked("创建分享失败：" + err.Error())
									} else {
										txt := res.URL
										if res.Passcode != "" {
											txt += " 提取码: " + res.Passcode
										}
										mygo.Clipboard.WriteText(txt)
										a.setToastLocked("分享已创建并复制到剪贴板：" + txt)
									}
									a.mu.Unlock()
									a.invalidate()
								}()
							})
							m.Separator()
							m.Item("删除此项").Danger().OnClick(func() {
								go func() {
									sec, _ := a.resolveDriveSecretWithPlugin(drvKey)
									ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
									defer cancel()
									handled, err := a.deleteItemsViaPlugin(ctx, drvKey, sec, []parser.ResolvedItem{itCopy})
									if !handled {
										if provider.PureHostBuild {
											err = fmt.Errorf("未安装 %s 插件或插件未实现删除", drvKey)
										} else {
											err = a.resolver.DeleteDriveItems(ctx, drvKey, sec, []parser.ResolvedItem{itCopy})
										}
									}
									a.mu.Lock()
									if err != nil {
										a.setToastLocked("删除失败：" + err.Error())
									} else {
										a.setToastLocked("已删除：" + itCopy.Name)
										a.loadDriveFilesLocked()
									}
									a.mu.Unlock()
									a.invalidate()
								}()
							})
						})
					}
				})
			}
		})
	})
}

func driveShortMark(key, displayName string) string {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "quark":
		return "夸"
	case "baidu":
		return "百"
	case "aliyun", "alipan":
		return "阿"
	case "uc":
		return "UC"
	case "115", "pan115":
		return "115"
	case "123", "pan123":
		return "123"
	case "139", "c139", "caiyun":
		return "139"
	case "189", "tianyi":
		return "天"
	case "xunlei":
		return "迅"
	case "ilanzou":
		return "优"
	case "guangya":
		return "光"
	case "lanzou":
		return "蓝"
	case "weiyun":
		return "微"
	case "wopan":
		return "沃"
	case "ctfile":
		return "城"
	case "feijipan", "xiaofeiji":
		return "飞"
	case "pikpak":
		return "PP"
	case "onedrive":
		return "OD"
	case "googledrive", "gdrive":
		return "GD"
	case "webdav":
		return "WD"
	case "alist", "openlist":
		return "AL"
	case "github":
		return "GH"
	}
	runes := []rune(strings.TrimSpace(displayName))
	if len(runes) > 0 {
		return string(runes[0])
	}
	return "云"
}
