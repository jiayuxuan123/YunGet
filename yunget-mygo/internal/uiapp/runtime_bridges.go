package uiapp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/creator"
	"github.com/jiayuxuan123/yunget-mygo/internal/diagnostics"
	"github.com/jiayuxuan123/yunget-mygo/internal/extkernel"
	"github.com/jiayuxuan123/yunget-mygo/internal/linkbox"
	"github.com/jiayuxuan123/yunget-mygo/internal/migration"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/nativecabi"
	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/provider"
	"github.com/jiayuxuan123/yunget-mygo/internal/sidecar"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/wasmrt"
)

// SidecarIsolationNotice states the exact L2a security boundary clearly in UI and status structs.
const SidecarIsolationNotice = "独立进程崩溃隔离（非系统级权限隔离）"

type sidecarBridgeInfo struct {
	ID       string
	Name     string
	Binary   string
	Boundary string
	Config   sidecar.Config
}

// SanitizeFileNameWithWasm routes filename sanitization through an active wasmrt module
// when loaded, and falls back safely to pure-Go sanitizeDownloadFileName otherwise.
func (a *App) SanitizeFileNameWithWasm(raw string) string {
	if a != nil && a.wasmSanitizerMod != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		payloadBytes, _ := json.Marshal(map[string]string{"name": raw})
		if res, err := a.wasmSanitizerMod.Invoke(ctx, "sanitizeFilename", string(payloadBytes)); err == nil {
			trimmed := strings.TrimSpace(res)
			if trimmed != "" {
				var out struct {
					OK        bool   `json:"ok"`
					Sanitized string `json:"sanitized"`
				}
				if json.Unmarshal([]byte(trimmed), &out) == nil && out.OK && strings.TrimSpace(out.Sanitized) != "" {
					return sanitizeDownloadFileName(out.Sanitized)
				}
				if !strings.HasPrefix(trimmed, "{") {
					return sanitizeDownloadFileName(trimmed)
				}
			}
		}
	}
	return sanitizeDownloadFileName(raw)
}

func (a *App) wasmSanitizerStatusLocked() (loaded bool, status string) {
	if a != nil && a.wasmSanitizerMod != nil {
		return true, fmt.Sprintf("WASM 模块已加载（ABI v%d，线性内存受限）", wasmrt.SupportedABIVersion)
	}
	return false, "纯 Go 安全回退中（未加载 .wasm 文件名清洗模块）"
}

func (a *App) ensureRuntimeBridgesLocked() {
	if a.nativeCABIGate == nil {
		a.nativeCABIGate = nativecabi.NewExperimentalNativeGate()
	}
	if a.creatorGate == nil {
		a.creatorGate = creator.NewCreatorModeGate()
	}
	if a.creatorWaterfall == nil {
		a.creatorWaterfall = creator.NewDevToolsWaterfall(creator.DefaultWaterfallCapacity)
	}
	if a.creatorSandbox == nil {
		a.creatorSandbox = creator.NewCreatorSandbox(a.creatorGate, a.creatorWaterfall)
	}
}

func (a *App) sidecarBridgeInfosLocked() []sidecarBridgeInfo {
	dataDir := ""
	if a.store != nil {
		dataDir = a.store.DataDir()
	}
	return []sidecarBridgeInfo{
		{
			ID:       "aria2",
			Name:     "aria2 辅助进程桥",
			Binary:   "aria2c",
			Boundary: SidecarIsolationNotice,
			Config:   sidecar.Aria2SidecarConfig(dataDir, "aria2c", nil),
		},
		{
			ID:       "yt-dlp",
			Name:     "yt-dlp 辅助进程桥",
			Binary:   "yt-dlp",
			Boundary: SidecarIsolationNotice,
			Config:   sidecar.YtDlpSidecarConfig(dataDir, "yt-dlp", nil),
		},
	}
}

func (a *App) isPureHostForService(service string) bool {
	if provider.PureHostBuild {
		return true
	}
	if a == nil || a.store == nil {
		return false
	}
	ov := a.store.Settings().PureHostOverrides
	if ov == nil {
		return false
	}
	return ov[strings.ToLower(strings.TrimSpace(service))]
}

// checkDiskSpacePreflight verifies available disk space before starting a download with known size.
// Returns a clear Chinese error message (with enospc tag) when free space is insufficient.
func checkDiskSpacePreflight(targetDir string, requiredBytes int64) error {
	if requiredBytes <= 0 {
		return nil
	}
	free, ok := diagnostics.FreeDiskSpaceBytes(targetDir)
	if !ok {
		return nil
	}
	if free < uint64(requiredBytes) {
		return fmt.Errorf("磁盘空间不足（enospc）：需要 %s，当前可用 %s，请清理磁盘或切换下载目录", FormatBytes(requiredBytes), FormatBytes(int64(free)))
	}
	return nil
}

func (a *App) installedProviderIDsMapLocked() map[string]bool {
	out := map[string]bool{}
	if a.pluginRepo != nil {
		for _, rec := range a.pluginRepo.ListInstalled() {
			if rec.Enabled {
				out[rec.ID] = true
			}
		}
	}
	return out
}

func friendlyLinkBoxGroupName(groupKey string) string {
	switch {
	case strings.HasPrefix(groupKey, "vol:"):
		return "分卷压缩包 · " + strings.TrimPrefix(groupKey, "vol:")
	case strings.HasPrefix(groupKey, "direct:"):
		h := strings.TrimPrefix(groupKey, "direct:")
		if h == "" {
			return "直链下载"
		}
		return "直链 · " + h
	default:
		if preset, ok := friendlyPluginNames[groupKey]; ok {
			return preset.name
		}
		return groupKey
	}
}

func (a *App) ensureLinkBoxSessionLocked(raw string) (*linkbox.LinkBoxSession, linkbox.RouteDecision) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		a.linkboxRaw = ""
		a.linkboxSession = nil
		return nil, linkbox.RouteDirectFastPath
	}
	if a.linkboxSession != nil && a.linkboxRaw == trimmed {
		return a.linkboxSession, a.linkboxSession.Decision
	}
	sess, decision := linkbox.Ingest(trimmed, a.installedProviderIDsMapLocked())
	if decision == linkbox.RouteLinkBoxStaging && len(sess.Items) >= 2 {
		for i := range sess.Items {
			sess.Items[i].SanitizedName = a.SanitizeFileNameWithWasm(sess.Items[i].FileName)
			if sess.Items[i].SanitizedName == "" {
				sess.Items[i].SanitizedName = sess.Items[i].FileName
			}
		}
		a.linkboxRaw = trimmed
		a.linkboxSession = sess
		return sess, decision
	}
	a.linkboxRaw = trimmed
	a.linkboxSession = nil
	return sess, decision
}

func (a *App) commitLinkBoxSelectedLocked() {
	if a.linkboxSession == nil {
		return
	}
	picked := a.linkboxSession.CommitSelected()
	if len(picked) == 0 {
		a.setToastLocked("请先勾选至少 1 个链接")
		return
	}
	var directItems []parser.ResolvedItem
	var shareURLs []string
	for _, it := range picked {
		if it.MissingPluginID != "" {
			continue
		}
		if it.ProviderID == "" {
			name := it.SanitizedName
			if name == "" {
				name = a.SanitizeFileNameWithWasm(it.FileName)
			}
			directItems = append(directItems, parser.ResolvedItem{
				ID:       it.Fingerprint[:min(16, len(it.Fingerprint))],
				Name:     name,
				Platform: "direct",
				URL:      it.NormalizedURL,
			})
		} else {
			shareURLs = append(shareURLs, it.NormalizedURL)
		}
	}
	if len(directItems) == 0 && len(shareURLs) == 0 {
		a.setToastLocked("所选条目均缺少对应扩展，请先一键安装后再加入下载")
		return
	}
	clearTray := func() {
		a.linkboxSession = nil
		a.linkboxRaw = ""
		a.rawInput = ""
		resolveLastAutoRawMap[a] = ""
	}
	if len(directItems) > 0 {
		a.enqueueItemsAsyncLocked(directItems, len(shareURLs) == 0, clearTray)
	}
	if len(shareURLs) > 0 {
		clearTray()
		a.startResolveLocked(strings.Join(shareURLs, "\n"))
	}
}

// renderLinkBoxStagingTray renders the interactive multi-link staging tray inside tab_resolve.go.
func (a *App) renderLinkBoxStagingTray(c *ui.Context, p Palette, sess *linkbox.LinkBoxSession) {
	if sess == nil || len(sess.Items) < 2 {
		return
	}
	selectedCount := 0
	groupOrder := []string{}
	groups := map[string][]int{}
	for idx, it := range sess.Items {
		if it.Selected {
			selectedCount++
		}
		if _, exists := groups[it.GroupKey]; !exists {
			groupOrder = append(groupOrder, it.GroupKey)
		}
		groups[it.GroupKey] = append(groups[it.GroupKey], idx)
	}
	sort.Strings(groupOrder)
	wasmLoaded, _ := a.wasmSanitizerStatusLocked()
	wasmBadge := "文件名已安全清洗"
	if wasmLoaded {
		wasmBadge = "已通过隔离模块清洗"
	}

	CardSurface(c, p, 14, func() {
		ui.Row(c.Key("lb-header")).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Textf(c, "多链接暂存区（%d 条 · 已选 %d）", len(sess.Items), selectedCount).FontSize(14).Bold().TextColor(p.OnSurface)
			if sess.DuplicatesDrop > 0 {
				DesktopPillColors(c, fmt.Sprintf("已去重 %d 条", sess.DuplicatesDrop), p.SurfaceContainerHigh, p.OnSurfaceVariant)
			}
			DesktopPillColors(c, wasmBadge, p.SurfaceContainerHigh, p.OnSurfaceVariant)
			ui.Box(c).Grow(1)
			if OutlinedBtn(c.Key("lb-sel-all"), p, "全选").Padding(4, 10).Clicked() {
				for i := range sess.Items {
					if sess.Items[i].MissingPluginID == "" {
						sess.Items[i].Selected = true
					}
				}
			}
			if OutlinedBtn(c.Key("lb-clear"), p, "清空").Padding(4, 10).Clicked() {
				a.rawInput = ""
				resolveLastAutoRawMap[a] = ""
				a.linkboxSession = nil
				a.linkboxRaw = ""
			}
			if PrimaryBtn(c.Key("lb-commit"), p, fmt.Sprintf("批量加入下载 (%d)", selectedCount)).Padding(5, 12).Disabled(selectedCount == 0).Clicked() {
				a.commitLinkBoxSelectedLocked()
			}
		})

		if len(sess.MissingPlugins) > 0 {
			ui.Column(c.Key("lb-missing-box")).FillWidth().Padding(10, 12).Gap(6).Radius(10).Background(p.SurfaceContainerHigh).Children(func() {
				for _, mp := range sess.MissingPlugins {
					m := mp
					ui.Row(c.Key("lb-mp-"+m.ProviderID)).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Textf(c, "检测到「%s」链接，当前未安装或未启用对应扩展", m.DisplayName).FontSize(12).TextColor(p.OnSurface).Grow(1)
						if TonalButton(c.Key("lb-mp-go-"+m.ProviderID), p, "一键安装扩展").Padding(4, 10).Clicked() {
							a.currentTab = TabPlugins
							a.pluginModalTab = 0
							a.pluginMarketSubTab = 0
							a.pluginMarketSearch = m.DisplayName
							a.setToastLocked("已跳转至扩展发现页：" + m.DisplayName)
						}
					})
				}
			})
		}

		HDivider(c, p)

		for _, gk := range groupOrder {
			idxs := groups[gk]
			groupTitle := friendlyLinkBoxGroupName(gk)
			isVolGroup := strings.HasPrefix(gk, "vol:")
			ui.Column(c.Key("lb-grp-"+gk)).FillWidth().Gap(6).Children(func() {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, groupTitle).FontSize(12.5).Bold().TextColor(p.OnSurface)
					if isVolGroup {
						DesktopPillColors(c, fmt.Sprintf("分卷包 · %d 卷", len(idxs)), p.PrimaryContainer, p.OnPrimaryContainer)
					} else {
						ui.Textf(c, "%d 项", len(idxs)).FontSize(11).TextColor(p.OnSurfaceVariant)
					}
					ui.Box(c).Grow(1)
					if OutlinedBtn(c.Key("lb-g-on-"+gk), p, "选本组").Padding(2, 8).Clicked() {
						sess.SelectGroup(gk, true)
					}
					if OutlinedBtn(c.Key("lb-g-off-"+gk), p, "取消").Padding(2, 8).Clicked() {
						sess.SelectGroup(gk, false)
					}
				})
				for _, idx := range idxs {
					i := idx
					it := sess.Items[i]
					chk := it.Selected
					ui.Row(c.Key(fmt.Sprintf("lb-it-%d", i))).FillWidth().Padding(8, 10).Gap(8).Radius(10).Background(p.Surface).Border(1, p.OutlineVariant).AlignItems(ui.Center).Children(func() {
						if ui.Checkbox(c.Key(fmt.Sprintf("lb-chk-%d", i)), &chk, "").Changed() {
							sess.Items[i].Selected = chk
						}
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
								display := it.SanitizedName
								if display == "" {
									display = it.FileName
								}
								ui.Text(c, display).FontSize(12.5).Bold().TextColor(p.OnSurface).MaxLines(1).TooltipTruncated()
								if it.IsMultiVolume {
									DesktopPillColors(c, fmt.Sprintf("分卷 %d", it.VolumePart), p.PrimaryContainer, p.OnPrimaryContainer)
								}
								if it.MissingPluginID != "" {
									DesktopPillColors(c, "缺少扩展", p.ErrorContainer, p.OnErrorContainer)
								}
							})
							ui.Text(c, it.NormalizedURL).FontSize(11).TextColor(p.OnSurfaceVariant).MaxLines(1).TooltipTruncated()
						})
					})
				}
			})
		}
	})
}

// renderRuntimeIsolationSection renders WASM sanitizer status, Sidecar L2a status,
// and the default-OFF unbypassable Native C-ABI L2b experimental toggle in Settings.
func (a *App) renderRuntimeIsolationSection(c *ui.Context, p Palette) {
	a.ensureRuntimeBridgesLocked()
	wasmLoaded, wasmDesc := a.wasmSanitizerStatusLocked()
	dataDir := ""
	if a.store != nil {
		dataDir = a.store.DataDir()
	}
	sm := extkernel.DetectSafeMode(nil, dataDir)

	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, "文件名清洗模块（WASM 运行时）").FontSize(13.5).Bold().TextColor(p.OnSurface)
			ui.Text(c, wasmDesc).FontSize(12).TextColor(p.OnSurfaceVariant)
		})
		if wasmLoaded {
			DesktopPillColors(c, "已启用", p.PrimaryContainer, p.OnPrimaryContainer)
		} else {
			DesktopPillColors(c, "纯 Go 回退", p.SurfaceContainerHigh, p.OnSurfaceVariant)
		}
	})

	HDivider(c, p)

	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, "外部辅助进程桥（Sidecar）").FontSize(13.5).Bold().TextColor(p.OnSurface).Grow(1)
			DesktopPillColors(c, SidecarIsolationNotice, p.SurfaceContainerHigh, p.OnSurfaceVariant)
		})
		infos := a.sidecarBridgeInfosLocked()
		ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
			for _, info := range infos {
				ui.Column(c.Key("sc-card-"+info.ID)).Grow(1).Basis(0).MinWidth(0).Padding(10, 12).Gap(3).Radius(10).Background(p.SurfaceContainer).Border(1, p.OutlineVariant).Children(func() {
					ui.Text(c, info.Name).FontSize(12.5).Bold().TextColor(p.OnSurface)
					ui.Textf(c, "受控进程：%s · 最多自动重启 %d 次", info.Binary, info.Config.MaxRestarts).FontSize(11).TextColor(p.OnSurfaceVariant)
					ui.Text(c, info.Boundary).FontSize(11).TextColor(p.OnSurfaceVariant)
				})
			}
		})
	})

	HDivider(c, p)

	cabiEnabled := a.nativeCABIGate.IsEnabled()
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "实验性原生 C-ABI 扩展（默认关闭）").FontSize(13.5).Bold().TextColor(p.OnSurface)
				ui.Text(c, "仅支持手动确认开启，插件/整合包/启动参数均无法绕过。原生代码与主进程共享内存，连续崩溃 2 次将自动写入安全模式并隔离。").FontSize(11.5).TextColor(p.OnSurfaceVariant)
			})
			if sm.Active {
				DesktopPillColors(c, "安全模式已自动隔离", p.ErrorContainer, p.OnErrorContainer)
			} else if cabiEnabled {
				DesktopPillColors(c, "已手动开启", p.ErrorContainer, p.OnErrorContainer)
			} else {
				DesktopPillColors(c, "默认已关闭", p.SurfaceContainerHigh, p.OnSurfaceVariant)
			}
		})
		if cabiEnabled {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, "风险提示：已允许加载经签名校验的原生动态库，如遇崩溃请立即关闭。").FontSize(11.5).TextColor(p.Error).Grow(1)
				if OutlinedBtn(c.Key("cabi-disable"), p, "立即关闭").Clicked() {
					a.nativeCABIGate.SetUserConfirmedEnabled(false)
					a.nativeCABIConfirmChecked = false
					a.setToastLocked("已关闭实验性原生 C-ABI 扩展加载")
				}
			})
		} else {
			ack := a.nativeCABIConfirmChecked
			ui.Checkbox(c.Key("cabi-ack"), &ack, "我已知晓原生扩展存在进程崩溃风险，并仅加载可信签名模块")
			a.nativeCABIConfirmChecked = ack
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				if OutlinedBtn(c.Key("cabi-enable"), p, "确认开启实验原生扩展").Disabled(!a.nativeCABIConfirmChecked || sm.Active).Clicked() {
					a.nativeCABIGate.SetUserConfirmedEnabled(true)
					a.setToastLocked("已按手动确认开启实验原生 C-ABI 门禁")
				}
				if sm.Active {
					ui.Textf(c, "安全模式原因：%s", sm.Reason).FontSize(11).TextColor(p.Error)
				}
			})
		}
	})
}

// renderPureHostAndDPAPISection renders P5 per-service PureHost grayscale toggles
// and DPAPI encrypted backup / verify / rollback drill / destroy controls.
func (a *App) renderPureHostAndDPAPISection(c *ui.Context, p Palette, cfg store.Settings) {
	services := []struct{ key, label string }{
		{"quark", "夸克网盘"},
		{"lanzou", "蓝奏云"},
		{"baidu", "百度网盘"},
		{"xunlei", "迅雷云盘"},
		{"uc", "UC 网盘"},
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "分服务纯净宿主灰度开关").FontSize(13.5).Bold().TextColor(p.OnSurface)
		ui.Text(c, "开启后对应网盘仅走外部插件路径，不再回落内置实现，便于逐步验证迁移稳定性。").FontSize(12).TextColor(p.OnSurfaceVariant)
		ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
			for _, svc := range services {
				s := svc
				on := cfg.PureHostOverrides != nil && cfg.PureHostOverrides[s.key]
				ui.Row(c.Key("ph-svc-"+s.key)).Padding(8, 12).Gap(8).Radius(10).Background(p.SurfaceContainer).Border(1, p.OutlineVariant).AlignItems(ui.Center).Children(func() {
					ui.Text(c, s.label).FontSize(12.5).TextColor(p.OnSurface)
					if CompactSwitch(c, p, "ph-sw-"+s.key, &on, s.label+" 纯净宿主灰度") {
						_ = a.store.UpdateSettings(func(st *store.Settings) {
							if st.PureHostOverrides == nil {
								st.PureHostOverrides = map[string]bool{}
							}
							st.PureHostOverrides[s.key] = on
						})
						a.setToastLocked(fmt.Sprintf("%s 纯净宿主灰度已%s", s.label, map[bool]string{true: "开启", false: "关闭"}[on]))
					}
				})
			}
		})
	})

	HDivider(c, p)

	backupPath := filepath.Join(a.store.DataDir(), "legacy_accounts_dpapi.enc.json")
	_, backupErr := os.Stat(backupPath)
	backupExists := backupErr == nil

	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, "加密旧数据备份（DPAPI）与回滚演练").FontSize(13.5).Bold().TextColor(p.OnSurface).Grow(1)
			if backupExists {
				DesktopPillColors(c, "已保存加密备份", p.PrimaryContainer, p.OnPrimaryContainer)
			} else {
				DesktopPillColors(c, "暂无加密备份", p.SurfaceContainerHigh, p.OnSurfaceVariant)
			}
		})
		if a.dpapiBackupStatus != "" {
			ui.Text(c, a.dpapiBackupStatus).FontSize(12).TextColor(p.Primary)
		}
		ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
			if PrimaryBtn(c.Key("dpapi-export"), p, "导出 DPAPI 加密备份").Padding(6, 12).Clicked() {
				accounts := a.store.AllAccounts()
				payload := fmt.Sprintf(`{"exportedAt":"%s","accountCount":%d,"taskCount":%d}`, time.Now().UTC().Format(time.RFC3339), len(accounts), len(a.tasks))
				env, err := migration.CreateEncryptedBackup(backupPath, "settings:legacy-backup", []byte(payload), nil)
				if err != nil {
					a.dpapiBackupStatus = "导出加密备份失败：" + err.Error()
				} else {
					a.dpapiBackupStatus = fmt.Sprintf("已生成 %s 加密备份（SHA-256 前缀 %s）", env.Format, env.PlaintextSHA256[:min(12, len(env.PlaintextSHA256))])
				}
				a.setToastLocked(a.dpapiBackupStatus)
			}
			if OutlinedBtn(c.Key("dpapi-verify"), p, "校验与核对").Disabled(!backupExists).Clicked() {
				pt, env, err := migration.RestoreEncryptedBackup(backupPath, nil)
				if err != nil {
					a.dpapiBackupStatus = "备份校验失败：" + err.Error()
				} else {
					a.dpapiBackupStatus = fmt.Sprintf("校验通过：%s · %d 字节明文完整性匹配", env.Format, len(pt))
				}
				a.setToastLocked(a.dpapiBackupStatus)
			}
			if TonalButton(c.Key("dpapi-drill"), p, "回滚演练").Disabled(!backupExists).Clicked() {
				_, env, err := migration.RestoreEncryptedBackup(backupPath, nil)
				if err != nil {
					a.dpapiBackupStatus = "回滚演练未通过：" + err.Error()
				} else {
					a.dpapiBackupStatus = fmt.Sprintf("回滚演练通过（未改动现网数据）：格式 %s，创建于 %s", env.Format, env.CreatedAt)
				}
				a.setToastLocked(a.dpapiBackupStatus)
			}
			if !a.confirmDestroyDPAPIBackup {
				if OutlinedBtn(c.Key("dpapi-destroy"), p, "立即销毁旧数据备份").Disabled(!backupExists).Clicked() {
					a.confirmDestroyDPAPIBackup = true
				}
			} else {
				if DangerBtn(c.Key("dpapi-destroy-ok"), p, "确认永久销毁").Clicked() {
					a.confirmDestroyDPAPIBackup = false
					if err := migration.DestroyBackup(backupPath, true); err != nil {
						a.dpapiBackupStatus = "销毁备份失败：" + err.Error()
					} else {
						a.dpapiBackupStatus = "已按确认永久销毁旧数据加密备份"
					}
					a.setToastLocked(a.dpapiBackupStatus)
				}
				if OutlinedBtn(c.Key("dpapi-destroy-cancel"), p, "取消").Clicked() {
					a.confirmDestroyDPAPIBackup = false
				}
			}
		})
	})
}

// renderCreatorSandboxCard renders the AI Creator Mode sandbox inside Extension Center "创作" tab.
// DEFAULT OFF, strictly mock HTTP + temp dir fixtures, zero real account credentials, no untrusted native exec.
func (a *App) renderCreatorSandboxCard(c *ui.Context, p Palette) {
	a.ensureRuntimeBridgesLocked()
	enabled := a.creatorGate.IsEnabled()
	summary := a.creatorWaterfall.Summary()
	fakeAccts := a.creatorSandbox.ListFakeAccounts()

	ui.Column(c.Key("creator-sandbox-card")).FillWidth().Padding(14).Gap(10).Radius(12).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "AI 创作沙盒（默认关闭）").FontSize(14).Bold().TextColor(p.OnSurface)
				ui.Text(c, "仅使用虚构测试账号、模拟请求与临时目录夹具；绝不传入真实账号凭据，禁止自动执行未受信任的原生代码。").FontSize(11.5).TextColor(p.OnSurfaceVariant)
			})
			if CompactSwitch(c, p, "creator-mode-sw", &enabled, "开启 AI 创作沙盒") {
				a.creatorGate.SetUserConfirmedEnabled(enabled)
				if enabled {
					a.creatorSandboxStatus = "已手动开启 AI 创作沙盒（隔离夹具模式）"
				} else {
					a.creatorSandboxStatus = "已关闭 AI 创作沙盒"
				}
				a.setToastLocked(a.creatorSandboxStatus)
			}
		})

		ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
			DesktopPillColors(c, "零真实账号凭据", p.SurfaceContainerHigh, p.OnSurfaceVariant)
			DesktopPillColors(c, "模拟 HTTP + 临时目录", p.SurfaceContainerHigh, p.OnSurfaceVariant)
			DesktopPillColors(c, "禁自动执行原生代码", p.SurfaceContainerHigh, p.OnSurfaceVariant)
			DesktopPillColors(c, fmt.Sprintf("瀑布记录 %d（拦截 %d）", summary["total"], summary["denied"]), p.SurfaceContainerHigh, p.OnSurfaceVariant)
		})

		if len(fakeAccts) > 0 {
			names := make([]string, 0, len(fakeAccts))
			for _, fa := range fakeAccts {
				names = append(names, fa.DisplayName)
			}
			ui.Text(c, "可用虚构账号："+strings.Join(names, "、")).FontSize(11.5).TextColor(p.OnSurfaceVariant)
		}

		if a.creatorSandboxStatus != "" {
			ui.Text(c, a.creatorSandboxStatus).FontSize(11.5).TextColor(p.Primary)
		}

		ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
			if TonalButton(c.Key("creator-run-fixture"), p, "运行沙盒夹具自检").Padding(5, 12).Disabled(!a.creatorGate.IsEnabled()).Clicked() {
				sampleScript := `plugin.requires({ abiMajor: 2, permissions: [] }); plugin.defineMeta({ id: 'creator.fixture-demo', name: '夹具示例', version: '1.0.0' });`
				rep, err := a.creatorSandbox.RunFixtureTest(context.Background(), "creator.fixture-demo", sampleScript, "mock-http-tempdir")
				if err != nil {
					a.creatorSandboxStatus = "运行被拦截：" + err.Error()
				} else if rep.OK {
					a.creatorSandboxStatus = fmt.Sprintf("夹具自检通过（虚构环境=%v，耗时 %dms）", rep.UsedSynthetic, rep.DurationMs)
				} else {
					a.creatorSandboxStatus = "夹具自检失败：" + rep.Error
				}
				a.setToastLocked(a.creatorSandboxStatus)
			}
			if OutlinedBtn(c.Key("creator-verify-deny"), p, "验证安全拦截").Padding(5, 10).Clicked() {
				err1 := a.creatorSandbox.ReadRealAccount("creator.fixture-demo", "quark", "real-user-1")
				err2 := a.creatorSandbox.ExecuteNativeArtifact("creator.fixture-demo", "untrusted.dll")
				if err1 != nil && err2 != nil {
					a.creatorSandboxStatus = "安全门禁有效：已拒绝读取真实账号与执行原生代码"
				} else {
					a.creatorSandboxStatus = "警告：安全拦截未生效"
				}
				a.setToastLocked(a.creatorSandboxStatus)
			}
		})
	})
}
