package uiapp

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/modpack"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
)

// officialYunGetPubKeyPEM 对应 YunGet-Plugins/keys/official-2026.pub，用于校验官方签名 .ygpack 整合包。
const officialYunGetPubKeyPEM = `-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEAreoDyAm377RaS2C91NsidyEFwLO8KDjvW3WLkRx7DqE=
-----END PUBLIC KEY-----`

func officialModpackPublicKey() ed25519.PublicKey {
	block, _ := pem.Decode([]byte(officialYunGetPubKeyPEM))
	if block == nil {
		return nil
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil
	}
	ed, _ := pub.(ed25519.PublicKey)
	return ed
}

// =========================================================================
// 1. 完整整合包制作器与导入预览（Modpack Builder + Verifying Importer）
// =========================================================================

func (a *App) ensureModpackBuilderDefaultsLocked() {
	if strings.TrimSpace(a.mpExportName) == "" {
		a.mpExportName = "我的云取整合包"
	}
	if strings.TrimSpace(a.mpExportID) == "" {
		a.mpExportID = "yunget.custom.pack"
	}
	if strings.TrimSpace(a.mpExportVersion) == "" {
		a.mpExportVersion = "1.0.0"
	}
	if strings.TrimSpace(a.mpExportAuthor) == "" {
		a.mpExportAuthor = "local"
	}
	if strings.TrimSpace(a.mpExportDesc) == "" {
		a.mpExportDesc = "自选插件与安全配置集合（不含任何账号凭证与 Cookie）"
	}
	if a.mpSelectedIDs == nil {
		a.mpSelectedIDs = map[string]bool{}
		if a.pluginRepo != nil {
			for _, rec := range a.pluginRepo.ListInstalled() {
				a.mpSelectedIDs[rec.ID] = true
			}
		}
	}
	if !a.mpPlatformWin && !a.mpPlatformAndroid {
		a.mpPlatformWin = true
		a.mpPlatformAndroid = true
	}
}

func (a *App) inspectModpackLocked(packPath string) {
	packPath = strings.TrimSpace(packPath)
	if packPath == "" {
		a.modpackStatusText = "请先选择或填写 .ygpack 整合包路径"
		a.setToastLocked(a.modpackStatusText)
		return
	}
	rep, err := modpack.Inspect(packPath, "windows", officialModpackPublicKey())
	if err != nil {
		a.mpInspectReport = nil
		a.modpackStatusText = "整合包校验失败：" + err.Error()
		a.setToastLocked(a.modpackStatusText)
		return
	}
	a.mpInspectReport = rep
	sigHint := "社区/未签名包（SHA-256 锁定已通过）"
	if rep.SignatureValid {
		sigHint = "官方 Ed25519 签名 + 全量 SHA-256 校验通过 ✓"
	}
	a.modpackStatusText = fmt.Sprintf("预览就绪：%s v%s · %s（可装 %d 项，跳过 %d 项）",
		rep.Manifest.Name, rep.Manifest.Version, sigHint, len(rep.CompatibleIDs), len(rep.SkippedIDs))
	a.setToastLocked(a.modpackStatusText)
}

func (a *App) importModpackLocked(packPath string) bool {
	packPath = strings.TrimSpace(packPath)
	if packPath == "" {
		a.modpackStatusText = "请先选择 .ygpack 文件"
		a.setToastLocked(a.modpackStatusText)
		return false
	}
	targetDir := filepath.Join(a.store.DataDir(), "modpacks", "staged")
	res, err := modpack.VerifyAndInstall(packPath, targetDir, "windows", officialModpackPublicKey(), false)
	if err != nil {
		a.modpackStatusText = "导入失败：" + err.Error()
		a.setToastLocked(a.modpackStatusText)
		return false
	}
	// 记录导入前已安装集合，以便回滚时能完整撤销新增与覆盖的插件并热重载
	existingBefore := map[string]bool{}
	for _, rec := range a.pluginRepo.ListInstalled() {
		existingBefore[rec.ID] = true
	}
	// 从整合包锁定表读取每个插件声明的能力，按最小权限初始化（绝不无条件硬塞 account/ui）
	capsByID := map[string][]string{}
	if rep, ierr := modpack.Inspect(packPath, "windows", officialModpackPublicKey()); ierr == nil && rep != nil {
		for _, e := range rep.Lock.Entries {
			capsByID[e.ID] = e.Capabilities
		}
	}
	allowedModpackCaps := map[string]bool{
		"http": true, "crypto": true, "log": true, "time": true,
		"storage": true, "account": true, "secrets": true,
		"ui": true, "strategy": true, "webview": true,
	}
	var addedIDs, updatedIDs []string
	loaded := 0
	for _, id := range res.InstalledIDs {
		raw, rerr := os.ReadFile(filepath.Join(targetDir, safeModpackFileName(id)+".js"))
		if rerr != nil || len(raw) == 0 {
			continue
		}
		// 从脚本读取真实名称与版本号，避免全用 pack 版本号覆盖
		pName, pVer := extractPluginMetaFromJS(string(raw), id, res.Manifest.Version)
		caps := []string{"http", "crypto", "log", "time"}
		// 仅官方验签整合包允许自动继承白名单内扩展能力；未签名整合包严格限制为最小基础权限，敏感能力由用户后续显式授权
		if res.SignatureValid && res.Manifest.TrustTier == modpack.TrustOfficial {
			seen := map[string]bool{"http": true, "crypto": true, "log": true, "time": true}
			for _, c := range capsByID[id] {
				c = strings.ToLower(strings.TrimSpace(c))
				if allowedModpackCaps[c] && !seen[c] {
					seen[c] = true
					caps = append(caps, c)
				}
			}
		}
		if _, ierr := a.pluginRepo.InstallScript(
			id, pName, pVer, string(raw),
			"modpack", packPath, string(res.Manifest.TrustTier), caps,
		); ierr == nil {
			loaded++
			if existingBefore[id] {
				updatedIDs = append(updatedIDs, id)
			} else {
				addedIDs = append(addedIDs, id)
			}
		}
	}
	a.modpackLastRollbackDir = res.RollbackDir
	a.mpLastAddedIDs = addedIDs
	a.mpLastUpdatedIDs = updatedIDs
	a.mpInspectReport = nil
	syncInstalledToModMgr(a.pluginRepo, a.modMgr)
	a.reloadPluginsLocked()

	sigTxt := "SHA-256 校验通过"
	if res.SignatureValid {
		sigTxt = "官方 Ed25519 验签 + SHA-256 通过"
	}
	a.modpackStatusText = fmt.Sprintf("%s：已安装并热加载 %d 个插件（跳过 %d 个跨平台项）", sigTxt, loaded, len(res.SkippedIDs))
	a.setToastLocked(a.modpackStatusText)
	return loaded > 0 || len(res.InstalledIDs) == 0
}

func (a *App) rollbackModpackLocked() {
	if strings.TrimSpace(a.modpackLastRollbackDir) == "" {
		a.setToastLocked("暂无可回滚的整合包记录")
		return
	}
	targetDir := filepath.Join(a.store.DataDir(), "modpacks", "staged")
	if err := modpack.Rollback(a.modpackLastRollbackDir, targetDir); err != nil {
		a.modpackStatusText = "回滚失败：" + err.Error()
		a.setToastLocked(a.modpackStatusText)
		return
	}
	// 撤销本次新增插件并回滚被覆盖插件
	for _, id := range a.mpLastAddedIDs {
		a.pluginRepo.Uninstall(id)
		if a.modMgr != nil {
			_ = a.modMgr.RemoveMod(id)
		}
	}
	for _, id := range a.mpLastUpdatedIDs {
		if a.pluginRepo.HasRollback(id) {
			_, _ = a.pluginRepo.Rollback(id)
		}
	}
	a.modpackLastRollbackDir = ""
	a.mpLastAddedIDs = nil
	a.mpLastUpdatedIDs = nil
	syncInstalledToModMgr(a.pluginRepo, a.modMgr)
	a.reloadPluginsLocked()
	a.modpackStatusText = "已完整回滚上次整合包导入并恢复运行态插件"
	a.setToastLocked(a.modpackStatusText)
}

func extractPluginMetaFromJS(script, fallbackID, fallbackVer string) (string, string) {
	name := fallbackID
	ver := fallbackVer
	if idx := strings.Index(script, "defineMeta"); idx >= 0 {
		sub := script[idx:]
		if len(sub) > 400 {
			sub = sub[:400]
		}
		if n := extractJSQuotedField(sub, "name"); n != "" {
			name = n
		}
		if v := extractJSQuotedField(sub, "version"); v != "" {
			ver = v
		}
	}
	return name, ver
}

func extractJSQuotedField(s, field string) string {
	for _, sep := range []string{field + ":", field + " :"} {
		idx := strings.Index(s, sep)
		if idx < 0 {
			continue
		}
		rest := strings.TrimSpace(s[idx+len(sep):])
		if len(rest) < 2 {
			continue
		}
		q := rest[0]
		if q != '\'' && q != '"' {
			continue
		}
		end := strings.IndexByte(rest[1:], q)
		if end > 0 {
			return strings.TrimSpace(rest[1 : 1+end])
		}
	}
	return ""
}

func (a *App) renderModpackBuilderAndImporterLocked(c *ui.Context, p Palette) {
	a.ensureModpackBuilderDefaultsLocked()
	if strings.TrimSpace(a.modpackPathInput) == "" && a.store != nil {
		a.modpackPathInput = filepath.Join(a.store.DataDir(), "modpacks", "yunget-pack.ygpack")
	}

	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			SegmentedControl(c, p, []SegmentOption{
				{Key: "mp-mode-import", Label: "导入与预览整合包", Selected: a.mpSubTab == 0, OnSelect: func() { a.mpSubTab = 0 }},
				{Key: "mp-mode-build", Label: "制作与导出整合包", Selected: a.mpSubTab == 1, OnSelect: func() {
					a.mpSubTab = 1
					if a.pluginRepo != nil {
						for _, rec := range a.pluginRepo.ListInstalled() {
							if _, exists := a.mpSelectedIDs[rec.ID]; !exists {
								a.mpSelectedIDs[rec.ID] = true
							}
						}
					}
				}},
			})
			ui.Box(c).Grow(1)
			DesktopPillColors(c, "自动剥离账号凭证与 Cookie", p.TertiaryContainer, p.OnTertiaryContainer)
		})

		if a.modpackStatusText != "" {
			ui.Text(c, a.modpackStatusText).FontSize(12).TextColor(p.Primary)
		}

		// ---- 子页 0：导入与验签预览 ----
		if a.mpSubTab == 0 {
			importBox := ui.Column(c.Key("mp-import-box")).FillWidth().Padding(8, 10).Gap(8).Radius(10).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant)
			a.highlightSettingBorder(importBox, p, "plugins_modpack_import").Children(func() {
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
								a.inspectModpackLocked(paths[0])
								a.mu.Unlock()
								a.invalidate()
							}
						}()
					}
				})

				ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
					if TonalButton(c.Key("mp-inspect"), p, "检查与验签预览").Clicked() {
						a.inspectModpackLocked(a.modpackPathInput)
					}
					if PrimaryBtn(c.Key("mp-import"), p, "确认导入并热加载").Clicked() {
						a.importModpackLocked(a.modpackPathInput)
					}
					if OutlinedBtn(c.Key("mp-rollback"), p, "回滚上次导入").Disabled(strings.TrimSpace(a.modpackLastRollbackDir) == "").Clicked() {
						a.rollbackModpackLocked()
					}
				})
			})

			if rep := a.mpInspectReport; rep != nil {
				ui.Column(c).FillWidth().Padding(10, 12).Gap(6).Radius(10).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Textf(c, "%s v%s", rep.Manifest.Name, rep.Manifest.Version).FontSize(14).Bold().TextColor(p.OnSurface).Grow(1)
						if rep.SignatureValid {
							DesktopPillColors(c, "官方 Ed25519 已验签 ✓", p.TertiaryContainer, p.OnTertiaryContainer)
						} else {
							DesktopPillColors(c, "社区包 · SHA-256 已校验", p.SecondaryContainer, p.OnSecondaryContainer)
						}
					})
					if rep.Manifest.Description != "" {
						ui.Text(c, rep.Manifest.Description).FontSize(12).TextColor(p.OnSurfaceVariant)
					}
					ui.Textf(c, "包 ID：%s · 作者：%s · 体积：%s · 可装 %d 项 / 跳过 %d 项",
						rep.Manifest.ID, rep.Manifest.Author, FormatBytes(rep.TotalBytes), len(rep.CompatibleIDs), len(rep.SkippedIDs)).
						FontSize(11.5).TextColor(p.OnSurfaceVariant)
					ui.Scroll(c.Key("mp-inspect-entries")).FillWidth().MaxHeight(180).Children(func() {
						ui.Column(c).FillWidth().Gap(4).Children(func() {
							for _, e := range rep.Lock.Entries {
								shaShort := e.SHA256
								if len(shaShort) > 12 {
									shaShort = shaShort[:12]
								}
								label := e.ID
								if strings.TrimSpace(e.Name) != "" && e.Name != e.ID {
									label = e.Name + " (" + e.ID + ")"
								}
								ui.Row(c).FillWidth().Padding(4, 6).Radius(6).Background(p.Surface).Gap(6).AlignItems(ui.Center).Children(func() {
									ui.Textf(c, "%s v%s", label, e.Version).FontSize(12).Bold().TextColor(p.OnSurface).Grow(1)
									ui.Text(c, "SHA-256 "+shaShort).FontSize(10.5).TextColor(p.OnSurfaceVariant)
								})
							}
						})
					})
				})
			}
			return
		}

		// ---- 子页 1：完整整合包制作与导出 ----
		ui.Column(c).FillWidth().Gap(8).Padding(10, 12).Radius(10).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
			ui.Text(c, "1. 整合包元数据").FontSize(13).Bold().TextColor(p.OnSurface)
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.TextInput(c.Key("mp-exp-name"), &a.mpExportName).Placeholder("整合包名称").Grow(1)
				ui.TextInput(c.Key("mp-exp-ver"), &a.mpExportVersion).Placeholder("版本（如 1.0.0）").Width(120)
			})
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.TextInput(c.Key("mp-exp-id"), &a.mpExportID).Placeholder("包 ID（如 my.power.pack）").Grow(1)
				ui.TextInput(c.Key("mp-exp-author"), &a.mpExportAuthor).Placeholder("作者").Width(140)
			})
			ui.TextInput(c.Key("mp-exp-desc"), &a.mpExportDesc).Placeholder("整合包简介").FillWidth()

			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, "适用平台：").FontSize(12).TextColor(p.OnSurfaceVariant)
				if FilterChip(c.Key("mp-plat-win"), p, "Windows", a.mpPlatformWin).Clicked() {
					a.mpPlatformWin = !a.mpPlatformWin
				}
				if FilterChip(c.Key("mp-plat-and"), p, "Android", a.mpPlatformAndroid).Clicked() {
					a.mpPlatformAndroid = !a.mpPlatformAndroid
				}
			})

			HDivider(c, p)

			installed := a.pluginRepo.ListInstalled()
			selCount := 0
			for _, rec := range installed {
				if a.mpSelectedIDs[rec.ID] {
					selCount++
				}
			}
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Textf(c, "2. 勾选要打包的插件/模组（已选 %d / %d）", selCount, len(installed)).FontSize(13).Bold().TextColor(p.OnSurface).Grow(1)
				if OutlinedBtn(c.Key("mp-sel-all"), p, "全选").Padding(4, 10).Clicked() {
					for _, rec := range installed {
						a.mpSelectedIDs[rec.ID] = true
					}
				}
				if OutlinedBtn(c.Key("mp-sel-none"), p, "清空").Padding(4, 10).Clicked() {
					a.mpSelectedIDs = map[string]bool{}
				}
			})
			if len(installed) == 0 {
				ui.Text(c, "当前未安装任何插件，可先在「制作插件」或「插件市场」安装后再打包。").FontSize(12).TextColor(p.OnSurfaceVariant)
			} else {
				ui.Scroll(c.Key("mp-pick-scroll")).FillWidth().MaxHeight(130).Children(func() {
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						for _, rec := range installed {
							r := rec
							checked := a.mpSelectedIDs[r.ID]
							ui.Row(c.Key("mp-pick-"+r.ID)).FillWidth().Padding(5, 8).Radius(6).Background(p.Surface).Gap(8).AlignItems(ui.Center).Children(func() {
								if FilterChip(c.Key("mp-chk-"+r.ID), p, func() string {
									if checked {
										return "✓ 已选"
									}
									return "未选"
								}(), checked).Clicked() {
									a.mpSelectedIDs[r.ID] = !checked
								}
								ui.Textf(c, "%s v%s", r.Name, r.Version).FontSize(12.5).Bold().TextColor(p.OnSurface).Grow(1)
								ui.Text(c, r.ID).FontSize(11).TextColor(p.OnSurfaceVariant)
							})
						}
					})
				})
			}

			HDivider(c, p)
			ui.Text(c, "3. 附带安全配置与输出路径").FontSize(13).Bold().TextColor(p.OnSurface)
			ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
				if FilterChip(c.Key("mp-cfg-theme"), p, "附带外观主题", a.mpIncludeTheme).Clicked() {
					a.mpIncludeTheme = !a.mpIncludeTheme
				}
				if FilterChip(c.Key("mp-cfg-dl"), p, "附带下载并发预设", a.mpIncludeDLConfig).Clicked() {
					a.mpIncludeDLConfig = !a.mpIncludeDLConfig
				}
				if FilterChip(c.Key("mp-cfg-order"), p, "附带加载顺序与方案", a.mpIncludeModOrder).Clicked() {
					a.mpIncludeModOrder = !a.mpIncludeModOrder
				}
			})
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c.Key("mp-exp-path"), &a.modpackPathInput).Placeholder("导出 .ygpack 目标路径").Grow(1)
				if PrimaryBtn(c.Key("mp-export-go"), p, "生成整合包 (.ygpack)").Clicked() {
					a.exportCustomModpackLocked()
				}
			})
		})
	})
}

func (a *App) exportCustomModpackLocked() {
	destPath := strings.TrimSpace(a.modpackPathInput)
	if destPath == "" {
		a.modpackStatusText = "请填写导出 .ygpack 目标路径"
		a.setToastLocked(a.modpackStatusText)
		return
	}
	if !strings.HasSuffix(strings.ToLower(destPath), ".ygpack") {
		destPath += ".ygpack"
		a.modpackPathInput = destPath
	}
	var plats []string
	if a.mpPlatformWin {
		plats = append(plats, "windows")
	}
	if a.mpPlatformAndroid {
		plats = append(plats, "android")
	}
	if len(plats) == 0 {
		plats = []string{"windows", "android"}
	}

	installed := a.pluginRepo.ListInstalled()
	plugins := make([]modpack.ExportPlugin, 0, len(installed))
	for _, rec := range installed {
		if !a.mpSelectedIDs[rec.ID] {
			continue
		}
		raw, err := os.ReadFile(rec.ScriptPath)
		if err != nil || len(raw) == 0 {
			continue
		}
		plugins = append(plugins, modpack.ExportPlugin{
			ID:           rec.ID,
			Name:         rec.Name,
			Version:      rec.Version,
			Platforms:    plats,
			Capabilities: rec.Permissions,
			Content:      raw,
		})
	}
	if len(plugins) == 0 {
		a.modpackStatusText = "请至少勾选 1 个已安装插件后再生成整合包"
		a.setToastLocked(a.modpackStatusText)
		return
	}

	cfg := a.store.Settings()
	rawCfg := map[string]any{}
	if a.mpIncludeTheme {
		rawCfg["uiStyle"] = cfg.UIStyle
		rawCfg["themeMode"] = string(cfg.ThemeMode)
		rawCfg["themeColor"] = cfg.ThemeColor
		rawCfg["yunuiThemeId"] = cfg.YunUIThemeID
	}
	if a.mpIncludeDLConfig {
		rawCfg["maxActiveTasks"] = cfg.MaxConcurrentTasks
		rawCfg["globalThreads"] = cfg.GlobalThreads
	}
	if a.mpIncludeModOrder && a.modMgr != nil {
		rawCfg["activeProfile"] = a.modMgr.ActiveProfile()
		order := make([]string, 0)
		for _, m := range a.modMgr.ListMods() {
			if a.mpSelectedIDs[m.ID] {
				order = append(order, m.ID)
			}
		}
		rawCfg["loadOrder"] = order
	}

	err := modpack.Export(destPath, modpack.ExportInput{
		Manifest: modpack.Manifest{
			ID:          strings.TrimSpace(a.mpExportID),
			Name:        strings.TrimSpace(a.mpExportName),
			Version:     strings.TrimSpace(a.mpExportVersion),
			Author:      strings.TrimSpace(a.mpExportAuthor),
			Description: strings.TrimSpace(a.mpExportDesc),
			TrustTier:   modpack.TrustCommunity,
			Platforms:   plats,
		},
		Plugins:   plugins,
		RawConfig: rawCfg,
	})
	if err != nil {
		a.modpackStatusText = "生成整合包失败：" + err.Error()
		a.setToastLocked(a.modpackStatusText)
		return
	}
	fi, _ := os.Stat(destPath)
	var sz int64
	if fi != nil {
		sz = fi.Size()
	}
	a.modpackStatusText = fmt.Sprintf("整合包已生成：%s（含 %d 个插件，%s，已剥离全部账号凭证）", destPath, len(plugins), FormatBytes(sz))
	a.setToastLocked("整合包已生成：" + filepath.Base(destPath))
}

// =========================================================================
// 2. 完整模组 / 插件制作工坊（Mod Authoring Studio）
// =========================================================================

var authorTemplates = []struct {
	Key         string
	Label       string
	DefaultID   string
	DefaultName string
	DefaultTest string
	Perms       []string
}{
	{"cloudProvider", "网盘提供者", "provider.my-cloud", "我的自定义网盘插件", "https://pan.example-cloud.com/s/demo123", []string{"http", "crypto", "time", "log", "account", "ui"}},
	{"linkParser", "链接解析器", "parser.my-link", "自定义链接解析器", "myscheme://example.com/demo.zip", []string{"http", "crypto", "time", "log"}},
	{"strategyLayer", "下载策略层", "strategy.my-tuning", "自定义限速退避策略", "https://cdn.example.com/big.bin", []string{"strategy", "time", "log", "ui"}},
	{"postProcess", "下载后处理", "postprocess.my-hook", "下载完成自动处理", "C:/Downloads/demo.zip", []string{"strategy", "fs", "time", "log"}},
	{"webViewScript", "网页增强脚本", "userscript.my-helper", "网页媒体辅助脚本", "https://example.com/video/1", []string{"webview", "time", "log"}},
	{"uiPanel", "自定义面板", "ui.my-panel", "自定义设置面板", "", []string{"ui", "storage", "time", "log"}},
}

func generateAuthorTemplateJS(kind, id, name, ver, author string, perms []string) string {
	if id == "" {
		id = "custom.my-plugin"
	}
	if name == "" {
		name = "我的自定义插件"
	}
	if ver == "" {
		ver = "1.0.0"
	}
	if author == "" {
		author = "local"
	}
	quotedPerms := make([]string, 0, len(perms))
	for _, pm := range perms {
		quotedPerms = append(quotedPerms, fmt.Sprintf("%q", pm))
	}
	header := fmt.Sprintf("plugin.requires({ abiMajor: 2, permissions: [%s] });\nplugin.defineMeta({ id: %q, name: %q, version: %q, author: %q });\n\n",
		strings.Join(quotedPerms, ", "), id, name, ver, author)

	switch kind {
	case "cloudProvider":
		shortID := strings.TrimPrefix(id, "provider.")
		return header + fmt.Sprintf(`plugin.registerCloudProvider({
  id: %q,
  name: %q,
  matchPatterns: ["*://*.example-cloud.com/*"],
  capabilities: ["share", "drive", "account"],
  verifyAccount: function(args) {
    if (!args || !args.cookie) return { ok: false, error: "缺少 Cookie/Token" };
    return { ok: true, nickname: "演示账号", usedBytes: 1073741824, totalBytes: 10737418240 };
  },
  fetchQuota: function(args) {
    return { usedBytes: 1073741824, totalBytes: 10737418240 };
  },
  listDir: function(args) {
    return {
      items: [
        { id: "file-1", name: "示例资料.pdf", size: 204800, isDir: false, platform: %q }
      ]
    };
  },
  resolveShare: function(args) {
    return {
      title: "示例分享",
      items: [
        { id: "share-1", name: "示例文件.zip", size: 1048576, isDir: false, url: "https://example.com/demo.zip", platform: %q }
      ]
    };
  },
  getDownloadLink: function(args) {
    return { url: "https://example.com/demo.zip", headers: { "User-Agent": "YunGet/3.0" } };
  },
  createFolder: function(args) { return { ok: true, id: "dir-new", name: args.name }; },
  renameItem: function(args) { return { ok: true }; },
  deleteItems: function(args) { return { ok: true }; }
});
`, shortID, name, shortID, shortID)

	case "strategyLayer":
		return header + `plugin.registerStrategyLayer({
  priority: 120,
  domains: ["*"],
  evaluate: function(ctx) {
    if (ctx && Number(ctx.httpStatus) === 429) {
      return { maxConnections: 4, retryBackoffMs: 3000, reason: "429 自动降并发退避" };
    }
    return { maxConnections: 16 };
  }
});
`
	case "postProcess":
		return header + `plugin.registerPostProcessLayer({
  priority: 100,
  domains: ["*"],
  process: function(ctx) {
    return { postActions: ["notify"], tags: { processedBy: "` + id + `" } };
  }
});
`
	case "webViewScript":
		return header + `plugin.registerWebViewScript({
  id: "main",
  matches: ["https://*/*"],
  runAt: "document_idle",
  script: "(function(){ console.log('[YunGet UserScript] active on ' + location.href); })();",
  onBridgeMessage: function(msg) {
    return { ack: true, echo: msg };
  }
});
`
	case "uiPanel":
		return header + `var panelState = { enabled: true, note: "点击下方开关或按钮测试 YunUI 0.7.0 渲染面板" };
plugin.registerUiPanel({
  id: "panel-main",
  slot: "settings",
  title: "` + name + `",
  render: function() {
    return [
      { key: "h1", kind: "heading", props: { text: "` + name + `" } },
      { key: "kv1", kind: "kv", props: { label: "当前状态", value: panelState.note } },
      { key: "sw1", kind: "switch", props: { label: "启用示例开关", checked: panelState.enabled, actionId: "toggle" } },
      { key: "btn1", kind: "button", props: { label: "触发测试动作", actionId: "ping" } }
    ];
  },
  onAction: function(ev) {
    ev = ev || {};
    if (ev.actionId === "toggle") panelState.enabled = !panelState.enabled;
    if (ev.actionId === "ping") panelState.note = "已响应 @" + host.time.now();
    return { enabled: panelState.enabled, note: panelState.note };
  }
});
`
	default: // linkParser
		return header + `plugin.registerLinkParser({
  priority: 180,
  parse: function(input) {
    var raw = String(input || "").trim();
    if (raw.indexOf("myscheme://") !== 0) return null;
    var clean = raw.replace("myscheme://", "https://");
    return [{
      url: clean,
      fileName: "parsed_file.bin",
      platform: "direct",
      headers: { "User-Agent": "YunGet/3.0" }
    }];
  }
});
`
	}
}

func (a *App) ensureAuthorDefaultsLocked() {
	if a.authorTemplate == "" {
		a.authorTemplate = "cloudProvider"
	}
	if a.authorID == "" {
		a.authorID = "provider.my-cloud"
	}
	if a.authorName == "" {
		a.authorName = "我的自定义网盘插件"
	}
	if a.authorVersion == "" {
		a.authorVersion = "1.0.0"
	}
	if a.authorAuthor == "" {
		a.authorAuthor = "local"
	}
	if a.authorPerms == nil {
		a.authorPerms = map[string]bool{"http": true, "crypto": true, "account": true, "ui": true}
	}
	if strings.TrimSpace(a.authorCode) == "" {
		a.authorCode = generateAuthorTemplateJS(a.authorTemplate, a.authorID, a.authorName, a.authorVersion, a.authorAuthor, a.authorPermListLocked())
	}
	if strings.TrimSpace(a.authorTestInput) == "" {
		a.authorTestInput = "https://pan.example-cloud.com/s/demo123"
	}
}

func (a *App) authorPermListLocked() []string {
	order := []string{"http", "crypto", "account", "strategy", "ui", "webview", "storage", "fs", "timer"}
	var out []string
	for _, k := range order {
		if a.authorPerms[k] {
			out = append(out, k)
		}
	}
	return out
}

func (a *App) validateAndTestAuthorPluginLocked(runTest bool) {
	id := strings.TrimSpace(a.authorID)
	code := a.authorCode
	if id == "" || strings.TrimSpace(code) == "" {
		a.authorStatus = "请填写插件 ID 和脚本代码"
		return
	}
	// 在完全隔离的临时沙盒中校验和试跑，绝不污染主运行时
	sandbox := plugin.NewManagerMinimal()
	for _, p := range []string{"account", "strategy", "ui", "webview", "storage", "fs", "timer", "env"} {
		sandbox.SetGrant(p, true)
	}
	grants := append([]string{"http", "crypto", "log", "time"}, a.authorPermListLocked()...)
	lp, err := sandbox.LoadScriptWithGrants(id, "studio:validate", code, grants)
	if err != nil {
		a.authorStatus = "校验失败：" + err.Error()
		a.authorTestOut = ""
		return
	}
	summary := fmt.Sprintf("ABI v2 校验通过 ✓ · 名称：%s v%s · 网盘提供者 %d / 解析器 %d / 策略层 %d / 网页脚本 %d / 面板 %d",
		lp.Meta.Name, lp.Meta.Version, lp.CloudProviders, lp.Parsers, lp.StrategyHooks, lp.WebViewScripts, lp.UiPanels)
	a.authorStatus = summary
	if !runTest {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	testIn := strings.TrimSpace(a.authorTestInput)
	var outObj any
	if cps := sandbox.CloudProviders(); len(cps) > 0 {
		raw, err := sandbox.CloudResolveShare(ctx, cps[0].ID, map[string]any{"url": testIn, "input": testIn})
		if err != nil {
			a.authorTestOut = "resolveShare 执行错误：" + err.Error()
			return
		}
		var v any
		_ = json.Unmarshal(raw, &v)
		outObj = map[string]any{"cloudProvider": cps[0].ID, "resolveShare": v}
	} else if panels := sandbox.UiPanels(""); len(panels) > 0 {
		raw, err := sandbox.RenderUiPanel(ctx, lp.ID, panels[0].ID, map[string]any{})
		if err != nil {
			a.authorTestOut = "RenderUiPanel 执行错误：" + err.Error()
			return
		}
		var v any
		_ = json.Unmarshal(raw, &v)
		outObj = map[string]any{"uiPanel": panels[0].ID, "renderIR": v}
	} else if lp.StrategyHooks > 0 {
		dir, err := sandbox.EvalStrategy("example.com", "strategy", map[string]any{"httpStatus": 429})
		if err != nil {
			a.authorTestOut = "EvalStrategy 执行错误：" + err.Error()
			return
		}
		outObj = map[string]any{"strategyDirective": dir}
	} else if descs, pName, err := sandbox.Parse(ctx, testIn); err == nil && len(descs) > 0 {
		outObj = map[string]any{"parser": pName, "descriptors": descs}
	} else if wvs := sandbox.WebViewScriptsForURL(testIn); len(wvs) > 0 {
		outObj = map[string]any{"matchedWebViewScripts": wvs}
	} else {
		outObj = map[string]any{"loaded": lp.ID, "note": "脚本加载成功，当前测试输入未命中解析规则"}
	}
	b, _ := json.MarshalIndent(outObj, "", "  ")
	a.authorTestOut = string(b)
}

func (a *App) renderModAuthorStudioLocked(c *ui.Context, p Palette) {
	a.ensureAuthorDefaultsLocked()
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		if a.authorStatus != "" {
			ui.Box(c.Key("auth-status-top")).FillWidth().Padding(8, 10).Radius(8).Background(p.PrimaryContainer).Children(func() {
				ui.Text(c, a.authorStatus).FontSize(12).Bold().TextColor(p.OnPrimaryContainer)
			})
		}
		ui.Text(c, "选择插件模板（一键生成完整可运行的 ABI v2 脚手架）").FontSize(13).Bold().TextColor(p.OnSurface)
		ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
			for _, tpl := range authorTemplates {
				t := tpl
				if FilterChip(c.Key("auth-tpl-"+t.Key), p, t.Label, a.authorTemplate == t.Key).Clicked() {
					a.authorTemplate = t.Key
					a.authorID = t.DefaultID
					a.authorName = t.DefaultName
					a.authorTestInput = t.DefaultTest
					a.authorPerms = map[string]bool{}
					for _, pm := range t.Perms {
						a.authorPerms[pm] = true
					}
					a.authorCode = generateAuthorTemplateJS(t.Key, a.authorID, a.authorName, a.authorVersion, a.authorAuthor, t.Perms)
					a.authorStatus = "已套用模板：" + t.Label + "（可导出工程目录用 VS Code 编辑）"
					a.authorTestOut = ""
				}
			}
		})

		ui.Row(c).FillWidth().Gap(8).Children(func() {
			ui.TextInput(c.Key("auth-id"), &a.authorID).Placeholder("插件 ID（如 provider.demo）").Grow(1)
			ui.TextInput(c.Key("auth-name"), &a.authorName).Placeholder("插件名称").Grow(1)
			ui.TextInput(c.Key("auth-ver"), &a.authorVersion).Placeholder("版本").Width(90)
		})

		ui.Row(c).FillWidth().Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "最小权限声明：").FontSize(12).TextColor(p.OnSurfaceVariant)
			for _, perm := range []string{"http", "crypto", "account", "strategy", "ui", "webview", "storage", "fs", "timer"} {
				pm := perm
				on := a.authorPerms[pm]
				if FilterChip(c.Key("auth-perm-"+pm), p, pm, on).Clicked() {
					a.authorPerms[pm] = !on
				}
			}
			if OutlinedBtn(c.Key("auth-regen"), p, "按表单重写模板").Padding(4, 10).Clicked() {
				a.authorCode = generateAuthorTemplateJS(a.authorTemplate, a.authorID, a.authorName, a.authorVersion, a.authorAuthor, a.authorPermListLocked())
				a.authorStatus = "已根据表单与权限重新生成模板代码"
			}
		})

		ui.TextArea(c.Key("auth-code"), &a.authorCode).Placeholder("编写 ABI v2 插件 JS 代码…").Height(150)

		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.TextInput(c.Key("auth-test-in"), &a.authorTestInput).Placeholder("沙盒试跑输入链接（用于测试 resolveShare / parse / webView）").Grow(1)
		})

		ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
			if OutlinedBtn(c.Key("auth-check"), p, "语法与 ABI 校验").Clicked() {
				a.validateAndTestAuthorPluginLocked(false)
				a.setToastLocked(a.authorStatus)
			}
			if TonalButton(c.Key("auth-run"), p, "隔离沙盒试跑").Clicked() {
				a.validateAndTestAuthorPluginLocked(true)
				a.setToastLocked(a.authorStatus)
			}
			if PrimaryBtn(c.Key("auth-install"), p, "安装到云取（热加载）").Clicked() {
				a.validateAndTestAuthorPluginLocked(false)
				if strings.HasPrefix(a.authorStatus, "ABI v2 校验通过") {
					grants := append([]string{"http", "crypto", "log", "time"}, a.authorPermListLocked()...)
					rec, err := a.pluginRepo.InstallScript(
						strings.TrimSpace(a.authorID),
						strings.TrimSpace(a.authorName),
						strings.TrimSpace(a.authorVersion),
						a.authorCode,
						"local-studio", "studio://local", "community", grants,
					)
					if err != nil {
						a.authorStatus = "安装失败：" + err.Error()
					} else {
						syncInstalledToModMgr(a.pluginRepo, a.modMgr)
						a.reloadPluginsLocked()
						a.authorStatus = fmt.Sprintf("已安装并热加载：%s v%s（SHA-256: %s）", rec.Name, rec.Version, rec.ScriptSHA256[:min(12, len(rec.ScriptSHA256))])
					}
				}
				a.setToastLocked(a.authorStatus)
			}
			if OutlinedBtn(c.Key("auth-load-js"), p, "从本地 .js 载入调试").Clicked() {
				a.setToastLocked("正在打开文件选择器…")
				go func() {
					paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
						Parent: a.win,
						Title:  "选择本地插件 .js 文件",
					})
					a.mu.Lock()
					if err != nil {
						a.authorStatus = "打开文件失败：" + err.Error()
						a.setToastLocked(a.authorStatus)
					} else if len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
						a.authorStatus = "已取消选择文件"
						a.setToastLocked(a.authorStatus)
					} else if raw, rerr := os.ReadFile(paths[0]); rerr != nil {
						a.authorStatus = "读取脚本失败：" + rerr.Error()
						a.setToastLocked(a.authorStatus)
					} else {
						a.authorCode = string(raw)
						base := strings.TrimSuffix(filepath.Base(paths[0]), ".js")
						pName, pVer := extractPluginMetaFromJS(a.authorCode, base, "1.0.0")
						a.authorID = base
						a.authorName = pName
						a.authorVersion = pVer
						a.validateAndTestAuthorPluginLocked(false)
						a.setToastLocked("已载入 " + filepath.Base(paths[0]) + " · " + a.authorStatus)
					}
					a.mu.Unlock()
					a.invalidate()
				}()
			}
			if OutlinedBtn(c.Key("auth-export"), p, "导出工程目录并打开").Clicked() {
				outDir := filepath.Join(a.store.DataDir(), "authored_plugins", safeModpackFileName(a.authorID))
				_ = os.MkdirAll(outDir, 0o755)
				jsFile := filepath.Join(outDir, safeModpackFileName(a.authorID)+".js")
				raw := []byte(a.authorCode)
				if err := os.WriteFile(jsFile, raw, 0o644); err != nil {
					a.authorStatus = "导出失败：" + err.Error()
				} else {
					sum := sha256.Sum256(raw)
					manifest, _ := json.MarshalIndent(map[string]any{
						"schemaVersion": 2,
						"id":            strings.TrimSpace(a.authorID),
						"name":          strings.TrimSpace(a.authorName),
						"version":       strings.TrimSpace(a.authorVersion),
						"author":        strings.TrimSpace(a.authorAuthor),
						"abiMajor":      2,
						"entry":         map[string]string{"language": "js", "pluginClass": filepath.Base(jsFile)},
						"sha256":        hex.EncodeToString(sum[:]),
					}, "", "  ")
					_ = os.WriteFile(filepath.Join(outDir, "turbodl-plugin.json"), manifest, 0o644)
					readme := fmt.Sprintf("# %s (%s)\n\n使用 VS Code 编辑 `%s`，然后运行：\n\n```powershell\nyunget-cli.exe plugin install %s\nyunget-cli.exe plugin test-all\n```\n", a.authorName, a.authorID, filepath.Base(jsFile), jsFile)
					_ = os.WriteFile(filepath.Join(outDir, "README.md"), []byte(readme), 0o644)
					_ = platform.OpenFolder(outDir)
					a.authorStatus = "已导出完整工程目录并在资源管理器打开：" + outDir
				}
				a.setToastLocked(a.authorStatus)
			}
		})

		if a.authorTestOut != "" {
			ui.Column(c).FillWidth().Padding(8, 10).Gap(4).Radius(8).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
				ui.Text(c, "沙盒试跑输出：").FontSize(11.5).Bold().TextColor(p.OnSurfaceVariant)
				ui.Scroll(c.Key("auth-test-out-scroll")).FillWidth().MaxHeight(180).Children(func() {
					ui.Text(c, a.authorTestOut).FontSize(11).TextColor(p.OnSurface)
				})
			})
		}
	})
}
