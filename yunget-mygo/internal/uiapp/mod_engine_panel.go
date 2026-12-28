package uiapp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/enginehub"
	"github.com/jiayuxuan123/yunget-mygo/internal/modmgr"
	"github.com/jiayuxuan123/yunget-mygo/internal/modpack"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

func engineKindLabel(kind enginehub.Kind) string {
	switch kind {
	case enginehub.KindBuiltinTurboDL:
		return "内置 TurboDL"
	case enginehub.KindAria2RPC:
		return "aria2 JSON-RPC"
	case enginehub.KindGopeedREST:
		return "Gopeed REST"
	case enginehub.KindYtDlpCLI:
		return "yt-dlp"
	case enginehub.KindSameABIDLL:
		return "同 ABI DLL"
	default:
		return string(kind)
	}
}

func engineEndpointPlaceholder(kind enginehub.Kind) string {
	switch kind {
	case enginehub.KindGopeedREST:
		return "http://127.0.0.1:9999"
	case enginehub.KindYtDlpCLI:
		return "yt-dlp 或可执行文件路径"
	case enginehub.KindSameABIDLL:
		return "DLL 文件路径"
	default:
		return "http://127.0.0.1:6800/jsonrpc"
	}
}

func sanitizeEngineID(kind enginehub.Kind) string {
	base := strings.TrimSpace(string(kind))
	if base == "" {
		base = "engine"
	}
	return fmt.Sprintf("%s-%d", base, time.Now().UnixNano()%1_000_000)
}

func safeModpackFileName(id string) string {
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	s := strings.Trim(b.String(), "._")
	if s == "" {
		return "plugin"
	}
	return s
}

func syncInstalledToModMgr(prepo *plugin.Repository, mgr *modmgr.Manager) {
	if prepo == nil || mgr == nil {
		return
	}
	installed := prepo.ListInstalled()
	existing := map[string]modmgr.ModEntry{}
	for _, m := range mgr.ListMods() {
		existing[m.ID] = m
	}
	for _, rec := range installed {
		if prev, ok := existing[rec.ID]; ok {
			enabled := rec.Enabled
			if prev.Quarantined {
				enabled = false
			}
			if prev.Name == rec.Name && prev.Version == rec.Version && prev.Enabled == enabled && prev.TrustLevel == rec.TrustLevel {
				continue
			}
			prev.Name = rec.Name
			prev.Version = rec.Version
			prev.Enabled = enabled
			prev.TrustLevel = rec.TrustLevel
			_ = mgr.UpsertMod(prev)
			continue
		}
		_ = mgr.UpsertMod(modmgr.ModEntry{
			ID:         rec.ID,
			Name:       rec.Name,
			Version:    rec.Version,
			Category:   "provider",
			Enabled:    rec.Enabled,
			TrustLevel: rec.TrustLevel,
		})
	}
}

func (a *App) syncProfileEnabledToPluginRepoLocked() {
	if a.modMgr == nil || a.pluginRepo == nil {
		return
	}
	instMap := map[string]plugin.InstalledRecord{}
	for _, rec := range a.pluginRepo.ListInstalled() {
		instMap[rec.ID] = rec
	}
	for _, m := range a.modMgr.ListMods() {
		rec, ok := instMap[m.ID]
		if !ok {
			continue
		}
		if rec.Enabled != m.Enabled {
			_ = a.pluginRepo.SetEnabled(m.ID, m.Enabled)
			a.clearPluginPanelCacheLocked(m.ID)
		}
	}
}

func (a *App) seedEngineStatusesLocked() {
	if a.engineHub == nil {
		return
	}
	activeID := a.engineHub.ActiveID()
	descs := a.engineHub.List()
	seeded := make([]enginehub.HealthStatus, 0, len(descs))
	for _, d := range descs {
		seeded = append(seeded, enginehub.HealthStatus{
			Descriptor: d,
			Active:     d.ID == activeID,
			Healthy:    d.BuiltIn,
		})
	}
	a.engineStatuses = seeded
}

func (a *App) refreshEngineStatusesAsyncLocked() {
	if a.engineHub == nil || a.engineStatusBusy {
		return
	}
	hub := a.engineHub
	a.engineStatusBusy = true
	go func() {
		statuses := hub.Statuses()
		a.mu.Lock()
		a.engineStatuses = statuses
		a.engineStatusBusy = false
		a.engineStatusAt = time.Now()
		a.mu.Unlock()
		a.invalidate()
	}()
}

// renderDownloadEnginesCard 渲染设置页「下载引擎」区块：支持切换内置与外部引擎、健康状态、自动回切与新增外部引擎。
func (a *App) renderDownloadEnginesCard(c *ui.Context, p Palette, _ store.Settings) {
	if a.engineHub == nil {
		ui.Text(c, "下载引擎未初始化").FontSize(12).TextColor(p.OnSurfaceVariant)
		return
	}
	if len(a.engineStatuses) == 0 {
		a.seedEngineStatusesLocked()
	}
	if !a.engineStatusBusy && (a.engineStatusAt.IsZero() || time.Since(a.engineStatusAt) > 15*time.Second) {
		a.refreshEngineStatusesAsyncLocked()
	}

	if a.engineStatusText != "" {
		ui.Text(c, a.engineStatusText).FontSize(12).TextColor(p.Primary)
	}

	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		autoFailover := a.engineHub.AutoFailover()
		if ToggleRow(c, p, "eng-auto-failover", "外部引擎不可用时自动回切内置引擎", "", &autoFailover) {
			if err := a.engineHub.SetAutoFailover(autoFailover); err != nil {
				a.engineStatusText = "保存失败：" + err.Error()
			} else if autoFailover {
				a.engineStatusText = "已开启自动回切内置引擎"
			} else {
				a.engineStatusText = "已关闭自动回切内置引擎"
			}
		}
	})
	ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
		lbl := "刷新状态"
		if a.engineStatusBusy {
			lbl = "检测中…"
		}
		if OutlinedBtn(c.Key("eng-refresh"), p, lbl).Disabled(a.engineStatusBusy).Clicked() {
			a.refreshEngineStatusesAsyncLocked()
		}
	})

	HDivider(c, p)

	for i, st := range a.engineStatuses {
		status := st
		desc := status.Descriptor
		ui.Column(c.Key(fmt.Sprintf("eng-row-%d-%s", i, desc.ID))).FillWidth().Padding(10, 12).Gap(6).Radius(10).Background(p.SurfaceContainer).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					title := desc.Name
					if desc.Version != "" {
						title = fmt.Sprintf("%s v%s", desc.Name, desc.Version)
					}
					ui.Text(c, title).FontSize(13).Bold().TextColor(p.OnSurface)
					meta := fmt.Sprintf("%s · 活跃任务 %d", engineKindLabel(desc.Kind), status.ActiveTasks)
					if desc.Endpoint != "" {
						meta = fmt.Sprintf("%s · %s · 活跃任务 %d", engineKindLabel(desc.Kind), desc.Endpoint, status.ActiveTasks)
					}
					ui.Text(c, meta).FontSize(11).TextColor(p.OnSurfaceVariant)
				})
				if status.Healthy {
					DesktopPillColors(c, "在线", p.TertiaryContainer, p.OnTertiaryContainer)
				} else {
					DesktopPillColors(c, "未连接", p.ErrorContainer, p.OnErrorContainer)
				}
				if status.Active {
					DesktopPillColors(c, "当前使用", p.PrimaryContainer, p.OnPrimaryContainer)
				} else {
					if PrimaryBtn(c.Key("eng-use-"+desc.ID), p, "设为当前").Padding(6, 12).Disabled(!status.Healthy || a.engineStatusBusy).Clicked() {
						hub := a.engineHub
						id := desc.ID
						name := desc.Name
						a.engineStatusBusy = true
						go func() {
							err := hub.SetActive(id)
							statuses := hub.Statuses()
							a.mu.Lock()
							a.engineStatuses = statuses
							a.engineStatusBusy = false
							a.engineStatusAt = time.Now()
							if err != nil {
								a.engineStatusText = "切换引擎失败：" + err.Error()
							} else {
								a.engineStatusText = "已切换至：" + name
							}
							a.mu.Unlock()
							a.invalidate()
						}()
					}
				}
				if !desc.BuiltIn {
					if OutlinedBtn(c.Key("eng-rm-"+desc.ID), p, "移除").Clicked() {
						if err := a.engineHub.Remove(desc.ID); err != nil {
							a.engineStatusText = "移除失败：" + err.Error()
						} else {
							a.engineStatusText = "已移除引擎：" + desc.Name
							a.seedEngineStatusesLocked()
							a.refreshEngineStatusesAsyncLocked()
						}
					}
				}
			})
			if status.LastError != "" {
				ui.Text(c, status.LastError).FontSize(11).TextColor(p.Error)
			}
		})
	}

	HDivider(c, p)

	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Text(c, "添加外部引擎").FontSize(14).Bold().TextColor(p.OnSurface)
		curKind := enginehub.Kind(strings.TrimSpace(a.engineKindInput))
		if curKind == "" {
			curKind = enginehub.KindAria2RPC
			a.engineKindInput = string(curKind)
		}
		kinds := []struct {
			kind  enginehub.Kind
			label string
		}{
			{enginehub.KindAria2RPC, "aria2 JSON-RPC"},
			{enginehub.KindGopeedREST, "Gopeed REST"},
			{enginehub.KindYtDlpCLI, "yt-dlp"},
			{enginehub.KindSameABIDLL, "同 ABI DLL"},
		}
		segs := make([]SegmentOption, 0, len(kinds))
		for _, item := range kinds {
			k := item
			segs = append(segs, SegmentOption{
				Key:      "engk-" + string(k.kind),
				Label:    k.label,
				Selected: curKind == k.kind,
				OnSelect: func() {
					a.engineKindInput = string(k.kind)
					a.engineStatusText = ""
				},
			})
		}
		SegmentedControl(c, p, segs)

		ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
			ui.TextInput(c.Key("eng-name-in"), &a.engineNameInput).Placeholder("名称（如 本机 aria2）").Width(160)
			ui.TextInput(c.Key("eng-ep-in"), &a.engineEndpointInput).Placeholder(engineEndpointPlaceholder(curKind)).Grow(1)
		})
		if curKind == enginehub.KindAria2RPC || curKind == enginehub.KindGopeedREST {
			ui.TextInput(c.Key("eng-secret-in"), &a.engineSecretInput).Password().Placeholder("访问令牌（可选）").FillWidth()
		}
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			if PrimaryBtn(c.Key("eng-add-btn"), p, "添加引擎").Clicked() {
				endpoint := strings.TrimSpace(a.engineEndpointInput)
				if curKind == enginehub.KindYtDlpCLI && endpoint == "" {
					endpoint = "yt-dlp"
				}
				if endpoint == "" {
					a.engineStatusText = "请填写引擎地址或文件路径"
					return
				}
				name := strings.TrimSpace(a.engineNameInput)
				if name == "" {
					name = engineKindLabel(curKind)
				}
				desc := enginehub.Descriptor{
					ID:       sanitizeEngineID(curKind),
					Name:     name,
					Kind:     curKind,
					Endpoint: endpoint,
					Secret:   strings.TrimSpace(a.engineSecretInput),
				}
				if err := a.engineHub.AddAndPersist(desc); err != nil {
					a.engineStatusText = "添加失败：" + err.Error()
				} else {
					a.engineNameInput = ""
					a.engineEndpointInput = ""
					a.engineSecretInput = ""
					a.engineStatusText = "已添加引擎：" + name
					a.seedEngineStatusesLocked()
					a.refreshEngineStatusesAsyncLocked()
				}
			}
		})
	})
}

// renderModAndPackSection 渲染插件弹窗中的「加载与方案」(tab=1)、「整合包」(tab=2) 与「制作插件」(tab=3) 视图。
func (a *App) renderModAndPackSection(c *ui.Context, p Palette) {
	switch a.pluginModalTab {
	case 2:
		a.renderModpackBuilderAndImporterLocked(c, p)
		return
	case 3:
		a.renderModAuthorStudioLocked(c, p)
		return
	}
	a.renderModOrderAndProfilesPanelLocked(c, p)
}

func (a *App) renderModOrderAndProfilesPanelLocked(c *ui.Context, p Palette) {
	if a.modMgr == nil {
		ui.Text(c, "插件与模组管理器未初始化").FontSize(12).TextColor(p.OnSurfaceVariant)
		return
	}
	if a.modStatusText != "" {
		ui.Text(c, a.modStatusText).FontSize(12).TextColor(p.Primary)
	}

	safeMode := a.modMgr.SafeMode()
	if ToggleRow(c, p, "mod-safe-mode", "安全模式", "开启后立即从运行时卸载所有第三方插件，不影响正在进行的下载任务", &safeMode) {
		if err := a.modMgr.SetSafeMode(safeMode); err != nil {
			a.modStatusText = "切换失败：" + err.Error()
		} else {
			a.reloadPluginsLocked()
			if safeMode {
				a.modStatusText = "已开启安全模式：已卸载运行中插件"
			} else {
				a.modStatusText = "已关闭安全模式：已按序恢复插件"
			}
		}
	}

	HDivider(c, p)

	// 配置方案
	activeProfile := a.modMgr.ActiveProfile()
	profiles := a.modMgr.ListProfiles()
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "配置方案").FontSize(13).Bold().TextColor(p.OnSurface)
		ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			for i, prof := range profiles {
				pr := prof
				isActive := pr.Name == activeProfile
				ui.Row(c.Key(fmt.Sprintf("mod-prof-%d", i))).Gap(4).AlignItems(ui.Center).Children(func() {
					if FilterChip(c.Key(fmt.Sprintf("mod-prof-btn-%d", i)), p, pr.Name, isActive).Clicked() && !isActive {
						if err := a.modMgr.SwitchProfile(pr.Name); err != nil {
							a.modStatusText = "切换方案失败：" + err.Error()
						} else {
							a.syncProfileEnabledToPluginRepoLocked()
							a.reloadPluginsLocked()
							a.modStatusText = "已切换配置方案并热重载：" + pr.Name
						}
					}
					if !isActive {
						if OutlinedBtn(c.Key(fmt.Sprintf("mod-prof-del-%d", i)), p, "删").Padding(5, 8).Clicked() {
							if err := a.modMgr.DeleteProfile(pr.Name); err != nil {
								a.modStatusText = "删除方案失败：" + err.Error()
							} else {
								a.modStatusText = "已删除方案：" + pr.Name
							}
						}
					}
				})
			}
		})
		ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			ui.TextInput(c.Key("mod-prof-name"), &a.modProfileNameInput).Placeholder("新方案名称").Grow(1)
			if TonalButton(c.Key("mod-prof-save"), p, "保存新方案").Disabled(strings.TrimSpace(a.modProfileNameInput) == "").Clicked() {
				name := strings.TrimSpace(a.modProfileNameInput)
				if err := a.modMgr.SaveProfile(name); err != nil {
					a.modStatusText = "保存方案失败：" + err.Error()
				} else {
					a.modProfileNameInput = ""
					a.modStatusText = "已保存配置方案：" + name
				}
			}
			if OutlinedBtn(c.Key("mod-prof-rename"), p, "重命名当前").Disabled(strings.TrimSpace(a.modProfileNameInput) == "").Clicked() {
				newName := strings.TrimSpace(a.modProfileNameInput)
				if err := a.modMgr.RenameProfile(activeProfile, newName); err != nil {
					a.modStatusText = "重命名失败：" + err.Error()
				} else {
					a.modProfileNameInput = ""
					a.modStatusText = "已重命名为：" + newName
				}
			}
		})
	})

	HDivider(c, p)

	// 冲突与依赖诊断
	issues := a.modMgr.DiagnoseActive()
	if len(issues) > 0 {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			for i, iss := range issues {
				item := iss
				ui.Row(c.Key(fmt.Sprintf("mod-diag-%d", i))).FillWidth().Padding(8, 10).Gap(8).Radius(8).Background(p.ErrorContainer).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, item.Message).FontSize(12).TextColor(p.OnErrorContainer).Grow(1)
					if item.ActionHint == "disable_conflict" {
						if OutlinedBtn(c.Key(fmt.Sprintf("mod-fix-cf-%d", i)), p, "禁用冲突项").Padding(5, 10).Clicked() {
							if err := a.modMgr.SetEnabled(item.RelatedID, false); err != nil {
								a.modStatusText = "操作失败：" + err.Error()
							} else {
								a.syncProfileEnabledToPluginRepoLocked()
								a.reloadPluginsLocked()
								a.modStatusText = "已禁用冲突项并重载：" + item.RelatedID
							}
						}
					} else if item.ActionHint == "enable_dep" {
						if TonalButton(c.Key(fmt.Sprintf("mod-fix-dep-%d", i)), p, "启用依赖").Padding(5, 10).Clicked() {
							if err := a.modMgr.SetEnabled(item.RelatedID, true); err != nil {
								a.modStatusText = "操作失败：" + err.Error()
							} else {
								a.syncProfileEnabledToPluginRepoLocked()
								a.reloadPluginsLocked()
								a.modStatusText = "已启用依赖并重载：" + item.RelatedID
							}
						}
					}
				})
			}
		})
	}

	// 加载顺序列表
	mods := a.modMgr.ListMods()
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Textf(c, "加载顺序（%d 项）", len(mods)).FontSize(13).Bold().TextColor(p.OnSurface).Grow(1)
		if OutlinedBtn(c.Key("mod-autosort"), p, "按依赖排序").Disabled(len(mods) < 2).Clicked() {
			if _, err := a.modMgr.AutoSortByDependencies(); err != nil {
				a.modStatusText = "排序失败：" + err.Error()
			} else {
				a.reloadPluginsLocked()
				a.modStatusText = "已按依赖关系排序并热重载"
			}
		}
	})

	if len(mods) == 0 {
		ui.Text(c, "暂无已安装插件").FontSize(12).TextColor(p.OnSurfaceVariant)
		return
	}

	ui.Scroll(c.Key("mod-order-scroll")).FillWidth().Height(170).Children(func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			for i, mod := range mods {
				m := mod
				ui.Column(c.Key(fmt.Sprintf("mod-item-%d-%s", i, m.ID))).FillWidth().Padding(8, 10).Gap(6).Radius(10).Background(p.Surface).Border(1, p.OutlineVariant).Children(func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Textf(c, "%d.", i+1).FontSize(12).Bold().TextColor(p.OnSurfaceVariant)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Textf(c, "%s v%s", m.Name, m.Version).FontSize(13).Bold().TextColor(p.OnSurface)
							ui.Text(c, m.ID).FontSize(11).TextColor(p.OnSurfaceVariant)
						})
						if m.Quarantined {
							DesktopPillColors(c, "已隔离", p.ErrorContainer, p.OnErrorContainer)
						} else if m.Enabled {
							DesktopPillColors(c, "已启用", p.TertiaryContainer, p.OnTertiaryContainer)
						} else {
							DesktopPillColors(c, "已停用", p.SurfaceContainerHigh, p.OnSurfaceVariant)
						}
						if OutlinedBtn(c.Key("mod-up-"+m.ID), p, "↑").Padding(5, 9).Disabled(i == 0).Clicked() {
							if err := a.modMgr.MoveOrder(m.ID, -1); err != nil {
								a.modStatusText = "调整顺序失败：" + err.Error()
							} else {
								a.reloadPluginsLocked()
							}
						}
						if OutlinedBtn(c.Key("mod-dn-"+m.ID), p, "↓").Padding(5, 9).Disabled(i == len(mods)-1).Clicked() {
							if err := a.modMgr.MoveOrder(m.ID, 1); err != nil {
								a.modStatusText = "调整顺序失败：" + err.Error()
							} else {
								a.reloadPluginsLocked()
							}
						}
					})
					if m.Quarantined {
						ui.Row(c).FillWidth().Padding(6, 10).Gap(8).Radius(8).Background(p.ErrorContainer).AlignItems(ui.Center).Wrap().Children(func() {
							msg := "该插件已自动隔离"
							if m.QuarantineWhy != "" {
								msg = "已隔离：" + m.QuarantineWhy
							}
							ui.Text(c, msg).FontSize(11).TextColor(p.OnErrorContainer).Grow(1)
							if TonalButton(c.Key("mod-unq-"+m.ID), p, "解除隔离").Padding(5, 10).Clicked() {
								if err := a.modMgr.ClearQuarantine(m.ID); err != nil {
									a.modStatusText = "解除隔离失败：" + err.Error()
								} else {
									a.reloadPluginsLocked()
									a.modStatusText = "已解除隔离并重载：" + m.Name
								}
							}
						})
					}
				})
			}
		})
	})
}

func (a *App) renderModpackPanelLocked(c *ui.Context, p Palette) {
	if a.modpackStatusText != "" {
		ui.Text(c, a.modpackStatusText).FontSize(12).TextColor(p.Primary)
	}
	if strings.TrimSpace(a.modpackPathInput) == "" && a.store != nil {
		a.modpackPathInput = filepath.Join(a.store.DataDir(), "modpacks", "yunget-pack.ygpack")
	}

	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "整合包 (.ygpack)").FontSize(13).Bold().TextColor(p.OnSurface).Grow(1)
			DesktopPillColors(c, "不含账号凭证与 Cookie", p.SurfaceContainerHigh, p.OnSurfaceVariant)
		})
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.TextInput(c.Key("mp-path-in"), &a.modpackPathInput).Placeholder("选择或输入 .ygpack 文件路径").Grow(1)
			if OutlinedBtn(c.Key("mp-pick-file"), p, "选择文件…").Clicked() {
				go func() {
					paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
						Parent: a.win,
						Title:  "选择 .ygpack 整合包",
					})
					if err == nil && len(paths) > 0 && strings.TrimSpace(paths[0]) != "" {
						a.mu.Lock()
						a.modpackPathInput = paths[0]
						a.mu.Unlock()
						a.invalidate()
					}
				}()
			}
		})
		ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
			if PrimaryBtn(c.Key("mp-export"), p, "导出整合包").Clicked() {
				destPath := strings.TrimSpace(a.modpackPathInput)
				if destPath == "" {
					a.modpackStatusText = "请先填写导出路径"
					return
				}
				installed := a.pluginRepo.ListInstalled()
				plugins := make([]modpack.ExportPlugin, 0, len(installed))
				for _, rec := range installed {
					raw, err := os.ReadFile(rec.ScriptPath)
					if err != nil || len(raw) == 0 {
						continue
					}
					plugins = append(plugins, modpack.ExportPlugin{
						ID:           rec.ID,
						Version:      rec.Version,
						Platforms:    []string{"windows", "android"},
						Capabilities: rec.Permissions,
						Content:      raw,
					})
				}
				cfg := a.store.Settings()
				rawCfg := map[string]any{
					"uiStyle":        cfg.UIStyle,
					"themeMode":      string(cfg.ThemeMode),
					"themeColor":     cfg.ThemeColor,
					"yunuiThemeId":   cfg.YunUIThemeID,
					"maxActiveTasks": cfg.MaxConcurrentTasks,
					"globalThreads":  cfg.GlobalThreads,
				}
				err := modpack.Export(destPath, modpack.ExportInput{
					Manifest: modpack.Manifest{
						ID:          "yunget.local.pack",
						Name:        "云取整合包",
						Version:     "1.0.0",
						Author:      "local",
						Description: "不含账号凭证与 Cookie",
						TrustTier:   modpack.TrustCommunity,
						Platforms:   []string{"windows", "android"},
					},
					Plugins:   plugins,
					RawConfig: rawCfg,
				})
				if err != nil {
					a.modpackStatusText = "导出失败：" + err.Error()
				} else {
					a.modpackStatusText = fmt.Sprintf("已导出 %d 个插件（不含凭证与 Cookie）：%s", len(plugins), destPath)
				}
			}
			if TonalButton(c.Key("mp-import"), p, "导入并校验 SHA-256").Clicked() {
				packPath := strings.TrimSpace(a.modpackPathInput)
				if packPath == "" {
					a.modpackStatusText = "请先选择 .ygpack 文件"
					return
				}
				targetDir := filepath.Join(a.store.DataDir(), "modpacks", "staged")
				res, err := modpack.VerifyAndInstall(packPath, targetDir, "windows", nil, false)
				if err != nil {
					a.modpackStatusText = "导入失败：" + err.Error()
					return
				}
				a.modpackLastRollbackDir = res.RollbackDir
				loaded := 0
				for _, id := range res.InstalledIDs {
					raw, rerr := os.ReadFile(filepath.Join(targetDir, safeModpackFileName(id)+".js"))
					if rerr != nil || len(raw) == 0 {
						continue
					}
					if _, ierr := a.pluginRepo.InstallScript(
						id, id, res.Manifest.Version, string(raw),
						"modpack", packPath, string(res.Manifest.TrustTier), nil,
					); ierr == nil {
						loaded++
					}
				}
				syncInstalledToModMgr(a.pluginRepo, a.modMgr)
				a.modpackStatusText = fmt.Sprintf("SHA-256 校验通过：已安装 %d 项，跳过 %d 项", loaded, len(res.SkippedIDs))
			}
			if OutlinedBtn(c.Key("mp-rollback"), p, "回滚上次导入").Disabled(strings.TrimSpace(a.modpackLastRollbackDir) == "").Clicked() {
				targetDir := filepath.Join(a.store.DataDir(), "modpacks", "staged")
				if err := modpack.Rollback(a.modpackLastRollbackDir, targetDir); err != nil {
					a.modpackStatusText = "回滚失败：" + err.Error()
				} else {
					a.modpackLastRollbackDir = ""
					a.modpackStatusText = "已回滚上次导入"
				}
			}
		})
	})
}
