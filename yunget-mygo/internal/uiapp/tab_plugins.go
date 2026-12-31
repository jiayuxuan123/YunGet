package uiapp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/updater"
)

type extMarketEntry struct {
	source plugin.PluginSource
	plugin plugin.MarketPlugin
	latest plugin.MarketVersion
}

func (a *App) buildExtensionMarketLookupLocked(installed []plugin.InstalledRecord, liveVerMap map[string]string) (map[string]extMarketEntry, map[string]extMarketEntry) {
	lookup := map[string]extMarketEntry{}
	updates := map[string]extMarketEntry{}
	if a.pluginRepo == nil || len(a.marketIndexes) == 0 {
		return lookup, updates
	}
	for _, src := range a.pluginRepo.ListSources() {
		idx := a.marketIndexes[src.ID]
		if idx == nil {
			continue
		}
		for _, mp := range idx.Plugins {
			latest := mp.Latest()
			if latest == nil {
				continue
			}
			prev, exists := lookup[mp.ID]
			if !exists || updater.CompareVersion(latest.Version, prev.latest.Version) > 0 {
				lookup[mp.ID] = extMarketEntry{source: src, plugin: mp, latest: *latest}
			}
		}
	}
	for _, rec := range installed {
		entry, ok := lookup[rec.ID]
		if !ok {
			continue
		}
		curVer := strings.TrimSpace(liveVerMap[rec.ID])
		if curVer == "" {
			curVer = strings.TrimSpace(rec.Version)
		}
		if entry.latest.Version != "" && updater.CompareVersion(entry.latest.Version, curVer) > 0 {
			updates[rec.ID] = entry
		}
	}
	return lookup, updates
}

func (a *App) installMarketVersionAsyncLocked(src plugin.PluginSource, mp plugin.MarketPlugin, ver plugin.MarketVersion, globalMirror string) {
	if a.marketBusy || a.pluginRepo == nil {
		return
	}
	a.marketBusy = true
	a.marketInstallingID = mp.ID
	a.marketProgressDone = 0
	a.marketProgressTotal = 1
	a.marketStatus = fmt.Sprintf("正在校验并安装 %s v%s…", mp.Name, ver.Version)
	a.setToastLocked(a.marketStatus)
	sm := src.MirrorPrefix
	tl := src.TrustLevel
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		rec, err := a.pluginRepo.InstallFromMarket(ctx, mp, ver, globalMirror, sm, tl)
		cancel()
		a.mu.Lock()
		a.marketBusy = false
		a.marketInstallingID = ""
		a.marketProgressDone = 1
		a.marketProgressTotal = 1
		if err != nil {
			a.marketStatus = fmt.Sprintf("切换 %s v%s 失败：%s", mp.Name, ver.Version, err.Error())
		} else {
			syncInstalledToModMgr(a.pluginRepo, a.modMgr)
			a.reloadPluginsLocked()
			a.clearPluginPanelCacheLocked(rec.ID)
			a.marketStatus = fmt.Sprintf("已切换 %s 至 v%s 并热加载", rec.Name, rec.Version)
		}
		a.setToastLocked(a.marketStatus)
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) batchInstallMarketEntriesLocked(entries []extMarketEntry, globalMirror string) {
	if a.marketBusy || a.pluginRepo == nil || len(entries) == 0 {
		return
	}
	a.marketBusy = true
	a.marketInstallingID = ""
	a.marketProgressDone = 0
	a.marketProgressTotal = len(entries)
	a.marketStatus = fmt.Sprintf("正在批量校验并更新 0/%d …", len(entries))
	a.setToastLocked(a.marketStatus)
	snapshot := append([]extMarketEntry(nil), entries...)
	go func() {
		okCount := 0
		failCount := 0
		var lastErr string
		for idx, entry := range snapshot {
			a.mu.Lock()
			a.marketInstallingID = entry.plugin.ID
			a.marketProgressDone = idx
			a.marketStatus = fmt.Sprintf("正在更新 %d/%d：%s v%s…", idx+1, len(snapshot), entry.plugin.Name, entry.latest.Version)
			a.mu.Unlock()
			a.invalidate()

			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			_, err := a.pluginRepo.InstallFromMarket(ctx, entry.plugin, entry.latest, globalMirror, entry.source.MirrorPrefix, entry.source.TrustLevel)
			cancel()
			if err != nil {
				failCount++
				lastErr = fmt.Sprintf("%s：%s", entry.plugin.Name, err.Error())
			} else {
				okCount++
			}
		}
		a.mu.Lock()
		a.marketBusy = false
		a.marketInstallingID = ""
		a.marketProgressDone = len(snapshot)
		a.marketProgressTotal = len(snapshot)
		syncInstalledToModMgr(a.pluginRepo, a.modMgr)
		a.reloadPluginsLocked()
		a.marketSelectedIDs = map[string]bool{}
		if failCount == 0 {
			a.marketStatus = fmt.Sprintf("全部更新完成：成功 %d 项并已热加载", okCount)
		} else {
			a.marketStatus = fmt.Sprintf("批量更新完成：成功 %d 项，失败 %d 项（%s）", okCount, failCount, lastErr)
		}
		a.setToastLocked(a.marketStatus)
		a.mu.Unlock()
		a.invalidate()
	}()
}

// Refined 1.75px vector icons for non-brand extensions (with category-tinted icon tiles).
var (
	svgExtEngine = navIcon(`<rect x="3.5" y="4" width="17" height="6.5" rx="2"/><rect x="3.5" y="13.5" width="17" height="6.5" rx="2"/><circle cx="7.5" cy="7.25" r="0.9" fill="currentColor" stroke="none"/><circle cx="7.5" cy="16.75" r="0.9" fill="currentColor" stroke="none"/><path d="M11 7.25h5.5M11 16.75h5.5"/>`)
	svgExtWasm   = navIcon(`<path d="M12 3.2L19.8 7.6v8.8L12 20.8 4.2 16.4V7.6Z"/><path d="M12 12l7.8-4.4M12 12v8.8M12 12L4.2 7.6"/><circle cx="12" cy="12" r="1.4" fill="currentColor" stroke="none"/>`)
	svgExtCloud  = navIcon(`<path d="M17.2 18.5H7.8a4.3 4.3 0 0 1-.8-8.52A5.5 5.5 0 0 1 17.55 10.6a3.95 3.95 0 0 1-.35 7.9Z"/>`)
	svgExtTune   = navIcon(`<path d="M4.5 7.5h8.5M17 7.5h2.5M4.5 16.5h2.5M11 16.5h8.5"/><circle cx="15" cy="7.5" r="2.1"/><circle cx="9" cy="16.5" r="2.1"/>`)
	svgExtScript = navIcon(`<path d="M8.5 8.2L4.5 12l4 3.8M15.5 8.2l4 3.8-4 3.8M13.2 5.8l-2.4 12.4"/>`)
	svgExtFolder = navIcon(`<path d="M3.5 7.2A2.2 2.2 0 0 1 5.7 5h3.7l2 2.2h6.9A2.2 2.2 0 0 1 20.5 9.4v7.9a2.2 2.2 0 0 1-2.2 2.2H5.7a2.2 2.2 0 0 1-2.2-2.2Z"/><path d="M9.5 13.5l1.8 1.8 3.5-3.6"/>`)
	svgExtSearch = navIcon(`<circle cx="11" cy="11" r="6.5"/><path d="M16 16l4 4"/>`)
	svgExtChev   = navIcon(`<path d="M9.5 6.5L15 12l-5.5 5.5"/>`)
)

// fluentTheme derives WinUI 3 / Fluent 2 semantic colors directly from the active global Palette.
type fluentTheme struct {
	canvas      ui.Color
	sidebar     ui.Color
	card        ui.Color
	cardHover   ui.Color
	subtle      ui.Color
	hairline    ui.Color
	accent      ui.Color
	accentHover ui.Color
	accentSoft  ui.Color
	onAccent    ui.Color
	ink         ui.Color
	inkMuted    ui.Color
	dark        bool
}

func fluentThemeFromPalette(p Palette) fluentTheme {
	btnBg, btnHover, btnFg := PrimaryActionColors(p)
	return fluentTheme{
		canvas:      ui.Transparent,
		sidebar:     p.Surface,
		card:        p.Surface,
		cardHover:   p.SurfaceContainerHigh,
		subtle:      p.SurfaceContainerHigh,
		hairline:    p.OutlineVariant,
		accent:      btnBg,
		accentHover: btnHover,
		accentSoft:  p.SurfaceContainerHigh,
		onAccent:    btnFg,
		ink:         p.OnSurface,
		inkMuted:    p.OnSurfaceVariant,
		dark:        p.Dark,
	}
}

func brandAssetKeyForPlugin(id string) string {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "provider.quark":
		return "quark"
	case "provider.baidu":
		return "baidu"
	case "provider.lanzou":
		return "lanzou"
	case "provider.ilanzou":
		return "ilanzou"
	case "provider.uc":
		return "uc"
	case "provider.xunlei":
		return "xunlei"
	case "provider.mobile139":
		return "c139"
	case "provider.pan123":
		return "pan123"
	case "provider.pan115":
		return "pan115"
	case "provider.guangya":
		return "guangya"
	case "provider.feijipan":
		return "feijipan"
	case "provider.ctfile":
		return "ctfile"
	case "parser.github-mirror-accelerator":
		return "github"
	default:
		return ""
	}
}

// renderExtensionIcon renders the REAL embedded PNG/SVG brand logo on a clean neutral tile,
// or a monochrome neutral vector icon tile otherwise (ZERO pastel AI colors, ZERO monogram letters).
func renderExtensionIcon(c *ui.Context, ft fluentTheme, id string, size float32) {
	brandKey := brandAssetKeyForPlugin(id)
	inner := size * 0.68
	tileR := size * 0.24
	if tileR < 8 {
		tileR = 8
	}
	brandBg := ui.RGB(250, 250, 250)
	if ft.dark {
		brandBg = ui.RGB(31, 31, 31)
	}
	if brandKey == "feijipan" {
		ui.Box(c).Size(size, size).Shrink(0).Radius(tileR).Background(ui.RGB(22, 119, 255)).Center().Children(func() {
			ui.Icon(c, svgLogoFeijipanFg).Size(size*0.74, size*0.74).TextColor(ui.RGB(255, 255, 255))
		})
		return
	}
	if brandKey == "ctfile" {
		ui.Box(c).Size(size, size).Shrink(0).Radius(tileR).Background(ui.RGB(244, 123, 32)).Center().Children(func() {
			ui.Icon(c, svgLogoCtfileFg).Size(size*0.74, size*0.74).TextColor(ui.RGB(255, 255, 255))
		})
		return
	}
	if brandKey != "" {
		if src := loadMobileImage(brandKey); src != nil {
			ui.Box(c).Size(size, size).Shrink(0).Radius(tileR).Background(brandBg).Border(1, ft.hairline).Center().Children(func() {
				ui.Image(c, src).Fit(ui.Contain).Width(inner).Height(inner)
			})
			return
		}
	}

	var icon *ui.SVG
	switch {
	case strings.HasPrefix(id, "engine."):
		icon = svgExtEngine
	case strings.HasPrefix(id, "wasm."):
		icon = svgExtWasm
	case strings.HasPrefix(id, "strategy."):
		icon = svgExtTune
	case strings.HasPrefix(id, "postprocess."):
		icon = svgExtFolder
	case strings.HasPrefix(id, "userscript."), strings.HasPrefix(id, "parser."):
		icon = svgExtScript
	default:
		icon = svgExtCloud
	}
	neutralBg, neutralFg := ui.RGB(242, 242, 242), ui.RGB(51, 51, 51)
	if ft.dark {
		neutralBg, neutralFg = ui.RGB(36, 36, 36), ui.RGB(212, 212, 212)
	}
	ui.Box(c).Size(size, size).Shrink(0).Radius(tileR).Background(neutralBg).Center().Children(func() {
		ui.Icon(c, icon).Size(size*0.5, size*0.5).TextColor(neutralFg)
	})
}

func pluginCategoryKey(id string) string {
	switch {
	case strings.HasPrefix(id, "provider."):
		return "provider"
	case strings.HasPrefix(id, "parser."):
		return "parser"
	case strings.HasPrefix(id, "strategy.") || strings.HasPrefix(id, "postprocess."):
		return "strategy"
	case strings.HasPrefix(id, "engine.") || strings.HasPrefix(id, "userscript.") || strings.HasPrefix(id, "ui.") || strings.HasPrefix(id, "wasm."):
		return "engine"
	default:
		return "other"
	}
}

func fluentControlBtn(c *ui.Context, ft fluentTheme, label string) ui.Element {
	bg := ui.RGB(255, 255, 255)
	hoverBg := ui.RGB(246, 247, 248)
	if ft.dark {
		bg = ui.RGB(46, 48, 53)
		hoverBg = ui.RGB(56, 58, 64)
	}
	el := ui.ButtonBase(c).Height(32).Padding(0, 12).Radius(7).
		Background(bg).Border(1, ft.hairline).HoverBackground(hoverBg).PressScale(0.985).Center().Label(label)
	el.Draw(func(pt *ui.Painter, r ui.Rect) {
		if ft.dark {
			pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y, W: r.W - 2, H: 1}, ui.RGBA(255, 255, 255, 0.07), 0)
		} else {
			pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y + r.H - 1, W: r.W - 2, H: 1}, ui.RGBA(0, 0, 0, 0.11), 0)
		}
	})
	return el.Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(ft.ink)
	})
}

func fluentPrimaryBtn(c *ui.Context, ft fluentTheme, label string) ui.Element {
	el := ui.ButtonBase(c).Height(32).Padding(0, 14).Radius(7).
		Background(ft.accent).HoverBackground(ft.accentHover).PressScale(0.985).Center().Label(label)
	drawPrimaryBevel(el, ft.accent)
	return el.Children(func() {
		ui.Text(c, label).FontSize(13).Bold().TextColor(ft.onAccent)
	})
}

// renderPluginsWorkbenchTab renders the full-page WinUI 3 / Fluent 2 Extension Center:
// 26px TitleTextBlock, underline Pivot tabs, 4px elevation TextBox, SettingsCard stack (4px gap)
// with real brand logos / monochrome Fluent vector icons, native ToggleSwitch, and right sidebar.
func (a *App) renderPluginsWorkbenchTab(c *ui.Context, p Palette, cfg store.Settings) {
	if a.pluginSelectedIDs == nil {
		a.pluginSelectedIDs = map[string]bool{}
	}
	ft := fluentThemeFromPalette(p)
	var installed []plugin.InstalledRecord
	if a.pluginRepo != nil {
		installed = a.pluginRepo.ListInstalled()
	}
	livePermsMap := map[string][]string{}
	liveNameMap := map[string]string{}
	liveVerMap := map[string]string{}
	if a.plugins != nil {
		for _, lp := range a.plugins.List() {
			livePermsMap[lp.ID] = lp.Permissions
			if strings.TrimSpace(lp.Meta.Name) != "" {
				liveNameMap[lp.ID] = strings.TrimSpace(lp.Meta.Name)
			}
			if strings.TrimSpace(lp.Meta.Version) != "" {
				liveVerMap[lp.ID] = strings.TrimSpace(lp.Meta.Version)
			}
		}
	}

	catCounts := map[string]int{"": len(installed)}
	for _, r := range installed {
		catCounts[pluginCategoryKey(r.ID)]++
	}
	marketLookup, availableUpdates := a.buildExtensionMarketLookupLocked(installed, liveVerMap)

	var detailRec *plugin.InstalledRecord
	if a.pluginDetailID != "" {
		for _, r := range installed {
			if r.ID == a.pluginDetailID {
				cp := r
				detailRec = &cp
				break
			}
		}
		if detailRec == nil {
			a.pluginDetailID = ""
		}
	}

	vw, _ := c.Size()
	twoCol := detailRec == nil && vw >= 1060

	ui.Row(c.Key("ext-workbench-root")).Fill().Background(ft.canvas).Children(func() {
		// ========== LEFT: Clean Floating Extension Center ==========
		ui.Column(c).Grow(1).FillHeight().Children(func() {
			ui.Column(c).FillWidth().Padding(24, 28, 12, 28).Gap(12).Children(func() {
				// Title + quiet frameless actions
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, "扩展中心").FontSize(22).Bold().TextColor(ft.ink)
						sub := fmt.Sprintf("已安装 %d 项 · 统一管理网盘服务与工具模块", len(installed))
						if len(availableUpdates) > 0 {
							sub = fmt.Sprintf("已安装 %d 项 · 发现 %d 项可更新", len(installed), len(availableUpdates))
						}
						ui.Text(c, sub).FontSize(12).TextColor(ft.inkMuted)
					})
					ui.Spacer(c)
					if GhostBtn(c.Key("wb-open-dir"), p, IconFolder, "打开目录").Clicked() {
						dir := filepath.Join(a.store.DataDir(), "plugins")
						_ = os.MkdirAll(dir, 0o755)
						if err := platform.OpenFolder(dir); err != nil {
							a.marketStatus = "打开目录失败：" + err.Error()
						} else {
							a.marketStatus = "已打开扩展目录"
						}
						a.setToastLocked(a.marketStatus)
					}
					if GhostBtn(c.Key("wb-check-upd"), p, IconHistory, "检查更新").Clicked() {
						if a.pluginRepo != nil {
							sources := a.pluginRepo.ListSources()
							started := 0
							for _, src := range sources {
								if src.Enabled {
									a.fetchMarketSourceLocked(src)
									started++
								}
							}
							if started == 0 {
								a.marketStatus = "暂无已启用的扩展源"
							} else {
								a.marketStatus = fmt.Sprintf("正在从 %d 个源检查扩展更新…", started)
							}
							a.setToastLocked(a.marketStatus)
						}
					}
					if len(availableUpdates) > 0 {
						updLabel := fmt.Sprintf("全部更新 (%d)", len(availableUpdates))
						if a.marketBusy {
							updLabel = "更新中…"
						}
						if fluentPrimaryBtn(c.Key("wb-upd-all"), ft, updLabel).Disabled(a.marketBusy).Clicked() {
							var entries []extMarketEntry
							for _, entry := range availableUpdates {
								entries = append(entries, entry)
							}
							sort.Slice(entries, func(i, j int) bool { return entries[i].plugin.Name < entries[j].plugin.Name })
							a.batchInstallMarketEntriesLocked(entries, cfg.GitHubMirrorPrefix)
						}
					}
					if fluentControlBtn(c.Key("wb-from-file"), ft, "从文件安装").Clicked() {
						a.pluginModalTab = 2
						a.mpSubTab = 0
					}
				})

				// Frameless sliding tab bar + search on a single clean row
				ui.Row(c).FillWidth().AlignItems(ui.Center).Wrap().Gap(10).Children(func() {
					SlidingTabBar(c, p, extTabMatchKey{}, []SlidingTabItem{
						{Key: "wb-tab-0-1", Label: "已安装", Count: len(installed), HasCount: true, Active: a.pluginModalTab == 0 && a.pluginMarketSubTab == 1, OnSelect: func() {
							a.pluginModalTab = 0
							a.pluginMarketSubTab = 1
						}},
						{Key: "wb-tab-0-0", Label: "发现", Active: a.pluginModalTab == 0 && a.pluginMarketSubTab == 0, OnSelect: func() {
							a.pluginModalTab = 0
							a.pluginMarketSubTab = 0
						}},
						{Key: "wb-tab-2-0", Label: "整合包", Active: a.pluginModalTab == 2, OnSelect: func() {
							a.pluginModalTab = 2
						}},
						{Key: "wb-tab-1-0", Label: "方案", Active: a.pluginModalTab == 1, OnSelect: func() {
							a.pluginModalTab = 1
						}},
						{Key: "wb-tab-3-0", Label: "制作", Active: a.pluginModalTab == 3, OnSelect: func() {
							a.pluginModalTab = 3
						}},
						{Key: "wb-tab-4-0", Label: "MCP 开发", Active: a.pluginModalTab == 4, OnSelect: func() {
							a.pluginModalTab = 4
						}},
					})
					ui.Box(c).Grow(1)
					if a.pluginModalTab == 0 {
						SearchPillInput(c, p, "wb-search", &a.pluginMarketSearch, "搜索扩展", 200)
					}
				})

				// Persistent live progress & status banner for extension installs / batch updates
				if a.marketBusy || strings.TrimSpace(a.marketStatus) != "" {
					statusIsErr := strings.Contains(a.marketStatus, "失败")
					bannerBorder := ft.hairline
					statusColor := ft.ink
					if statusIsErr {
						bannerBorder = p.Error
						statusColor = p.Error
					} else if a.marketBusy {
						bannerBorder = p.Outline
					}
					ui.Column(c.Key("wb-market-status")).FillWidth().Padding(10, 14).Gap(6).Radius(8).
						Background(ft.card).Border(1, bannerBorder).Children(func() {
						ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
							txt := a.marketStatus
							if txt == "" && a.marketBusy {
								txt = "正在处理扩展操作…"
							}
							stEl := ui.Text(c, txt).Grow(1).MinWidth(0).FontSize(12).TextColor(statusColor)
							if a.marketBusy {
								stEl.Bold()
							}
							if a.marketBusy && a.marketProgressTotal > 0 {
								ui.Textf(c, "%d / %d", a.marketProgressDone, a.marketProgressTotal).FontSize(11.5).TextColor(ft.inkMuted)
							}
							if !a.marketBusy {
								if ui.ButtonBase(c.Key("wb-status-close")).Height(22).Padding(0, 8).Radius(5).
									HoverBackground(ft.subtle).Center().Label("关闭").Children(func() {
									ui.Text(c, "关闭").FontSize(11).TextColor(ft.inkMuted)
								}).Clicked() {
									a.marketStatus = ""
								}
							}
						})
						if a.marketBusy {
							pct := float64(-1)
							if a.marketProgressTotal > 0 {
								pct = float64(a.marketProgressDone) / float64(a.marketProgressTotal)
								if pct < 0.05 {
									pct = 0.05
								}
								if pct > 1 {
									pct = 1
								}
							}
							ui.Progress(c, pct).FillWidth().Height(5).Label("扩展安装进度")
						}
					})
				}
			})

			// Clean 2-column airy card grid (auto-collapses to 1 column when inspector opens)
			a.driveExtTabMotionLocked(c)
			ui.Box(c.Key("ext-body-stage")).Grow(1).FillWidth().Clip().AttachMotion("ext-body").Children(func() {
				ui.Scroll(c.Key("wb-main-scroll")).Fill().Children(func() {
					ui.Column(c).FillWidth().Padding(4, 28, 28, 28).Gap(10).Children(func() {
						switch {
						case a.pluginModalTab == 0 && a.pluginMarketSubTab == 1:
							a.renderWorkbenchInstalledCards(c, p, ft, installed, liveNameMap, liveVerMap, availableUpdates, twoCol)
						case a.pluginModalTab == 0 && a.pluginMarketSubTab == 0:
							a.renderWorkbenchDiscoverCards(c, p, ft, installed, marketLookup, availableUpdates, cfg, twoCol)
						case a.pluginModalTab == 2:
							a.renderModAndPackSection(c, p)
						case a.pluginModalTab == 1:
							a.renderModOrderAndProfilesPanelLocked(c, p)
						case a.pluginModalTab == 3:
							a.renderModAuthorStudioLocked(c, p)
						case a.pluginModalTab == 4:
							a.renderMCPAndDocsPanelLocked(c, p, cfg)
						default:
							a.renderWorkbenchInstalledCards(c, p, ft, installed, liveNameMap, liveVerMap, availableUpdates, twoCol)
						}
					})
				})
			})
		})

		// Soft 1px vertical divider inside the floating sheet
		ui.Box(c).Width(1).FillHeight().Background(ft.hairline)

		// ========== RIGHT: Full-Height Sidebar (Filter / Animated Inspector) ==========
		if detailRec != nil {
			a.driveExtDetailMotionLocked(c, detailRec.ID)
		} else {
			a.driveExtDetailMotionLocked(c, "")
		}
		ui.Column(c.Key("wb-right-sidebar")).Width(252).Shrink(0).FillHeight().Background(ft.sidebar).Clip().Children(func() {
			ui.Scroll(c.Key("wb-side-scroll")).Fill().Children(func() {
				if detailRec != nil {
					ui.Column(c.Key("wb-inspector-wrap")).FillWidth().Padding(22, 18).Gap(14).AttachMotion("ext-inspector").Children(func() {
						a.renderWorkbenchInspector(c, p, ft, cfg, *detailRec, livePermsMap[detailRec.ID], liveNameMap[detailRec.ID], liveVerMap[detailRec.ID], marketLookup[detailRec.ID], availableUpdates[detailRec.ID])
					})
				} else {
					ui.Column(c.Key("wb-filter-wrap")).FillWidth().Padding(22, 18).Gap(16).Children(func() {
						a.renderWorkbenchFilterSidebar(c, p, ft, catCounts, installed, cfg, len(availableUpdates) > 0)
					})
				}
			})
		})
	})
}

func (a *App) renderWorkbenchInstalledCards(
	c *ui.Context,
	p Palette,
	ft fluentTheme,
	installed []plugin.InstalledRecord,
	liveNameMap, liveVerMap map[string]string,
	availableUpdates map[string]extMarketEntry,
	twoCol bool,
) {
	q := strings.ToLower(strings.TrimSpace(a.pluginMarketSearch))
	var visible []plugin.InstalledRecord
	for _, r := range installed {
		catKey := pluginCategoryKey(r.ID)
		if a.pluginMarketCat != "" && catKey != a.pluginMarketCat {
			continue
		}
		if a.pluginOnlyEnabled && !r.Enabled {
			continue
		}
		_, hasUpd := availableUpdates[r.ID]
		rowVM := BuildExtensionListRow(r, hasUpd, liveNameMap[r.ID], liveVerMap[r.ID])
		if a.pluginSourceFilter != "" {
			switch a.pluginSourceFilter {
			case "official":
				if rowVM.SourceBadge != "官方" {
					continue
				}
			case "modpack":
				if r.SourceKind != "modpack" {
					continue
				}
			case "local":
				if r.SourceKind != "local" && r.SourceKind != "editor" {
					continue
				}
			}
		}
		if q != "" && !strings.Contains(strings.ToLower(rowVM.DisplayName), q) && !strings.Contains(strings.ToLower(rowVM.Summary), q) {
			continue
		}
		visible = append(visible, r)
	}

	renderOneCard := func(rec plugin.InstalledRecord) {
		updEntry, hasUpd := availableUpdates[rec.ID]
		rowVM := BuildExtensionListRow(rec, hasUpd, liveNameMap[rec.ID], liveVerMap[rec.ID])
		selected := a.pluginDetailID == rec.ID
		cardBg := ft.card
		cardBorder := ft.hairline
		if selected {
			cardBg = ft.cardHover
			cardBorder = ft.inkMuted
		}
		cardEl := ui.Column(c.Key("wbc-"+rec.ID)).Grow(1).Basis(0).MinWidth(0).Padding(14).Gap(10).Radius(10).
			Background(cardBg).Border(1, cardBorder).HoverBackground(ft.cardHover)
		cardEl.Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				renderExtensionIcon(c, ft, rec.ID, 36)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, rowVM.DisplayName).FontSize(13.5).Bold().TextColor(ft.ink).MaxLines(1).TooltipTruncated()
					meta := rowVM.SourceBadge
					if rowVM.VersionText != "" {
						meta += " · " + rowVM.VersionText
					}
					if hasUpd && updEntry.latest.Version != "" {
						meta += " · 可升级至 v" + updEntry.latest.Version
					} else if !rec.Enabled {
						meta += " · 已停用"
					}
					ui.Text(c, meta).FontSize(11).TextColor(ft.inkMuted).MaxLines(1)
				})
				on := rec.Enabled
				if CompactSwitch(c, p, "wbsw-"+rec.ID, &on, "启用 "+rowVM.DisplayName) {
					if err := a.pluginRepo.SetEnabled(rec.ID, on); err != nil {
						a.marketStatus = "切换失败：" + err.Error()
					} else {
						syncInstalledToModMgr(a.pluginRepo, a.modMgr)
						a.reloadPluginsLocked()
						if on {
							a.marketStatus = "已启用：" + rowVM.DisplayName
						} else {
							a.marketStatus = "已停用：" + rowVM.DisplayName
						}
					}
					a.setToastLocked(a.marketStatus)
					a.clearPluginPanelCacheLocked(rec.ID)
				}
			})
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, rowVM.Summary).Grow(1).MinWidth(0).FontSize(11.5).TextColor(ft.inkMuted).MaxLines(1).TooltipTruncated()
				detLbl := "详情"
				if selected {
					detLbl = "收起"
				}
				if ui.ButtonBase(c.Key("wbdet-"+rec.ID)).Height(24).Padding(0, 8).Radius(6).
					HoverBackground(ft.subtle).PressScale(0.96).Center().Label(detLbl).Shrink(0).
					Children(func() {
						ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
							ui.Text(c, detLbl).FontSize(11.5).TextColor(ft.inkMuted)
							ui.Icon(c, svgExtChev).Size(11, 11).TextColor(ft.inkMuted)
						})
					}).Clicked() {
					if selected {
						a.pluginDetailID = ""
					} else {
						a.pluginDetailID = rec.ID
					}
				}
			})
		})
	}

	if twoCol {
		for i := 0; i < len(visible); i += 2 {
			ui.Row(c.Key(fmt.Sprintf("wbrow-%d", i))).FillWidth().Gap(10).AlignItems(ui.Stretch).Children(func() {
				renderOneCard(visible[i])
				if i+1 < len(visible) {
					renderOneCard(visible[i+1])
				} else {
					ui.Box(c).Grow(1).Basis(0).MinWidth(0)
				}
			})
		}
	} else {
		for _, rec := range visible {
			ui.Row(c.Key("wbsingle-"+rec.ID)).FillWidth().Children(func() {
				renderOneCard(rec)
			})
		}
	}

	if len(installed) == 0 {
		ui.Column(c).FillWidth().Padding(40).Gap(10).Center().Children(func() {
			ui.Text(c, "尚未安装任何扩展").FontSize(14).Bold().TextColor(ft.ink)
			ui.Text(c, "前往「发现」一键装齐官方网盘与常用工具").FontSize(12).TextColor(ft.inkMuted)
			if fluentPrimaryBtn(c.Key("wb-empty-go"), ft, "发现扩展").Clicked() {
				a.pluginMarketSubTab = 0
			}
		})
	} else if len(visible) == 0 {
		ui.Column(c).FillWidth().Padding(28).Gap(6).Center().Children(func() {
			ui.Text(c, "当前筛选条件下没有匹配的扩展").FontSize(13).TextColor(ft.inkMuted)
		})
	}
}

func (a *App) renderWorkbenchDiscoverCards(
	c *ui.Context,
	p Palette,
	ft fluentTheme,
	installed []plugin.InstalledRecord,
	marketLookup map[string]extMarketEntry,
	availableUpdates map[string]extMarketEntry,
	cfg store.Settings,
	twoCol bool,
) {
	// Auto-fetch enabled sources once when entering Discover with an empty cache.
	if a.pluginRepo != nil && len(a.marketIndexes) == 0 && !a.marketBusy && !a.marketAutoFetched {
		a.marketAutoFetched = true
		for _, src := range a.pluginRepo.ListSources() {
			if src.Enabled {
				a.fetchMarketSourceLocked(src)
			}
		}
	}

	// Calm pure-neutral flat hero banner (zero blue gradient, zero shadow)
	ui.Row(c.Key("wb-hero-pack")).FillWidth().Padding(16, 18).Gap(14).Radius(10).
		Background(ft.card).Border(1, ft.hairline).AlignItems(ui.Center).Children(func() {
		if src := loadMobileImage("app_mark"); src != nil {
			ui.Image(c, src).Fit(ui.Contain).Width(34).Height(34)
		}
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, "官方全网盘整合包").FontSize(14.5).Bold().TextColor(ft.ink)
			ui.Text(c, "一次装齐全部常用网盘与增强工具，经签名校验并优先走国内镜像源").FontSize(12).TextColor(ft.inkMuted)
		})
		packLbl := "一键装齐"
		if a.marketBusy {
			packLbl = "安装中…"
		}
		if fluentPrimaryBtn(c.Key("wb-install-official-pack"), ft, packLbl).Disabled(a.marketBusy).Clicked() {
			a.installRemoteOfficialModpackLocked("all-cloud-drives.ygpack", "官方全量网盘整合包", cfg.GitHubMirrorPrefix, nil)
		}
	})

	instSet := map[string]bool{}
	for _, r := range installed {
		instSet[r.ID] = true
	}

	var allEntries []extMarketEntry
	for _, e := range marketLookup {
		allEntries = append(allEntries, e)
	}
	sort.Slice(allEntries, func(i, j int) bool {
		ci, cj := pluginCategoryKey(allEntries[i].plugin.ID), pluginCategoryKey(allEntries[j].plugin.ID)
		if ci != cj {
			order := map[string]int{"engine": 0, "provider": 1, "parser": 2, "strategy": 3, "other": 4}
			if order[ci] != order[cj] {
				return order[ci] < order[cj]
			}
		}
		return allEntries[i].plugin.Name < allEntries[j].plugin.Name
	})

	ui.Box(c).Height(6)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Textf(c, "扩展目录（%d 项）", len(allEntries)).FontSize(12.5).Bold().TextColor(ft.inkMuted).Grow(1)
		if GhostBtn(c.Key("wb-disc-refresh"), p, IconHistory, "刷新目录").Disabled(a.marketBusy).Clicked() && a.pluginRepo != nil {
			started := 0
			for _, src := range a.pluginRepo.ListSources() {
				if src.Enabled {
					a.fetchMarketSourceLocked(src)
					started++
				}
			}
			if started == 0 {
				a.marketStatus = "暂无已启用的扩展源"
				a.setToastLocked(a.marketStatus)
			}
		}
	})

	if len(allEntries) == 0 {
		ui.Column(c).FillWidth().Padding(32).Gap(10).Center().Children(func() {
			if a.marketBusy {
				ui.Text(c, "正在从扩展源加载目录…").FontSize(13).TextColor(ft.inkMuted)
			} else {
				ui.Text(c, "暂无可浏览的扩展目录").FontSize(13.5).Bold().TextColor(ft.ink)
				ui.Text(c, "点击下方按钮从已启用扩展源拉取最新列表").FontSize(12).TextColor(ft.inkMuted)
				if fluentControlBtn(c.Key("wb-disc-retry"), ft, "点击刷新扩展目录").Clicked() && a.pluginRepo != nil {
					for _, src := range a.pluginRepo.ListSources() {
						if src.Enabled {
							a.fetchMarketSourceLocked(src)
						}
					}
				}
			}
		})
		return
	}

	q := strings.ToLower(strings.TrimSpace(a.pluginMarketSearch))
	var vis []extMarketEntry
	for _, entry := range allEntries {
		cat := pluginCategoryKey(entry.plugin.ID)
		if a.pluginMarketCat != "" && cat != a.pluginMarketCat {
			continue
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(entry.plugin.Name), q) &&
			!strings.Contains(strings.ToLower(entry.plugin.Description), q) &&
			!strings.Contains(strings.ToLower(entry.plugin.ID), q) {
			continue
		}
		vis = append(vis, entry)
	}

	if len(vis) == 0 {
		ui.Column(c).FillWidth().Padding(28).Gap(6).Center().Children(func() {
			ui.Text(c, "当前筛选条件下没有匹配的扩展").FontSize(13).TextColor(ft.inkMuted)
		})
		return
	}

	renderDiscCard := func(entry extMarketEntry) {
		pl := entry.plugin
		has := instSet[pl.ID]
		updEntry, hasUpd := availableUpdates[pl.ID]
		isInstalling := a.marketBusy && a.marketInstallingID == pl.ID
		trustLabel := "社区"
		if strings.EqualFold(entry.source.TrustLevel, "official") || strings.EqualFold(entry.source.TrustLevel, "verified") {
			trustLabel = "官方"
		}
		desc := strings.TrimSpace(pl.Description)
		if desc == "" {
			desc = pl.ID
		}
		ui.Column(c.Key("wbd-"+pl.ID)).Grow(1).Basis(0).MinWidth(0).Padding(14).Gap(10).Radius(10).
			Background(ft.card).Border(1, ft.hairline).HoverBackground(ft.cardHover).Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				renderExtensionIcon(c, ft, pl.ID, 36)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, pl.Name).FontSize(13.5).Bold().TextColor(ft.ink).MaxLines(1).TooltipTruncated()
					meta := fmt.Sprintf("%s · v%s", trustLabel, entry.latest.Version)
					if strings.HasPrefix(pl.ID, "wasm.") || strings.Contains(strings.ToLower(entry.latest.ScriptURL+entry.latest.DownloadURL), ".wasm") {
						meta += " · WASM"
					}
					ui.Text(c, meta).FontSize(11).TextColor(ft.inkMuted).MaxLines(1)
				})
				switch {
				case hasUpd:
					btnLbl := "升级 v" + updEntry.latest.Version
					if isInstalling {
						btnLbl = "升级中…"
					}
					if fluentControlBtn(c.Key("wbd-upd-"+pl.ID), ft, btnLbl).Disabled(a.marketBusy).Clicked() {
						a.installMarketVersionAsyncLocked(updEntry.source, updEntry.plugin, updEntry.latest, cfg.GitHubMirrorPrefix)
					}
				case has:
					if ui.ButtonBase(c.Key("wbd-open-"+pl.ID)).Height(26).Padding(0, 9).Radius(6).
						HoverBackground(ft.subtle).PressScale(0.96).Center().Label("已安装").Shrink(0).
						Children(func() {
							ui.Text(c, "已安装").FontSize(11.5).TextColor(ft.inkMuted)
						}).Clicked() {
						a.pluginMarketSubTab = 1
						a.pluginDetailID = pl.ID
					}
				default:
					btnLbl := "安装"
					if isInstalling {
						btnLbl = "安装中…"
					}
					if fluentControlBtn(c.Key("wbd-add-"+pl.ID), ft, btnLbl).Disabled(a.marketBusy).Clicked() {
						a.installMarketVersionAsyncLocked(entry.source, entry.plugin, entry.latest, cfg.GitHubMirrorPrefix)
					}
				}
			})
			ui.Text(c, desc).FillWidth().FontSize(11.5).TextColor(ft.inkMuted).MaxLines(1).TooltipTruncated()
		})
	}

	if twoCol {
		for i := 0; i < len(vis); i += 2 {
			ui.Row(c.Key(fmt.Sprintf("wbdrow-%d", i))).FillWidth().Gap(10).AlignItems(ui.Stretch).Children(func() {
				renderDiscCard(vis[i])
				if i+1 < len(vis) {
					renderDiscCard(vis[i+1])
				} else {
					ui.Box(c).Grow(1).Basis(0).MinWidth(0)
				}
			})
		}
	} else {
		for _, it := range vis {
			ui.Row(c.Key("wbdsingle-"+it.plugin.ID)).FillWidth().Children(func() {
				renderDiscCard(it)
			})
		}
	}
}

func (a *App) renderWorkbenchFilterSidebar(
	c *ui.Context,
	p Palette,
	ft fluentTheme,
	catCounts map[string]int,
	installed []plugin.InstalledRecord,
	cfg store.Settings,
	hasUpdates bool,
) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, "仅显示已启用").FontSize(13).TextColor(ft.ink).Grow(1)
		CompactSwitch(c, p, "wb-only-enabled", &a.pluginOnlyEnabled, "仅显示已启用")
	})

	ui.Box(c).FillWidth().Height(1).Background(ft.hairline)

	ui.Text(c, "类别").FontSize(11.5).Bold().TextColor(ft.inkMuted)
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		for _, item := range []struct {
			key, label string
		}{
			{"", "全部扩展"},
			{"provider", "网盘服务"},
			{"parser", "解析加速"},
			{"strategy", "策略整理"},
			{"engine", "引擎工具"},
		} {
			it := item
			active := a.pluginMarketCat == it.key
			btn := ui.ButtonBase(c.Key("wbs-cat-"+it.key)).FillWidth().Height(32).Padding(0, 10).Radius(8).
				Background(ui.Transparent).PressScale(0.98).Label(it.label)
			if !active {
				btn.HoverBackground(ft.subtle)
			}
			if btn.Children(func() {
				if active {
					ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Radius(8).
						Background(ft.subtle).Match(extCatMatchKey{}, motionPillMatchDur)
				}
				ui.Row(c).FillWidth().Height(32).AlignItems(ui.Center).Gap(8).Children(func() {
					txt := ui.Text(c, it.label).FontSize(13).TextColor(ft.ink).Grow(1)
					if active {
						txt.Bold()
					}
					ui.Textf(c, "%d", catCounts[it.key]).FontSize(11.5).TextColor(ft.inkMuted)
				})
			}).Clicked() {
				a.pluginMarketCat = it.key
			}
		}
	})

	ui.Box(c).FillWidth().Height(1).Background(ft.hairline)

	ui.Text(c, "来源").FontSize(11.5).Bold().TextColor(ft.inkMuted)
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		for _, item := range []struct {
			key, label string
		}{
			{"", "全部来源"},
			{"official", "官方"},
			{"modpack", "整合包"},
			{"local", "本地导入"},
		} {
			it := item
			active := a.pluginSourceFilter == it.key
			btn := ui.ButtonBase(c.Key("wbs-src-"+it.key)).FillWidth().Height(30).Padding(0, 10).Radius(8).
				Background(ui.Transparent).PressScale(0.98).Label(it.label)
			if !active {
				btn.HoverBackground(ft.subtle)
			}
			if btn.Children(func() {
				if active {
					ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Radius(8).
						Background(ft.subtle).Match(extSrcMatchKey{}, motionPillMatchDur)
				}
				ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).Gap(8).Children(func() {
					txt := ui.Text(c, it.label).FontSize(12.5).TextColor(ft.ink)
					if active {
						txt.Bold()
					}
				})
			}).Clicked() {
				a.pluginSourceFilter = it.key
			}
		}
	})

	ui.Box(c).FillWidth().Height(1).Background(ft.hairline)

	ui.Column(c).FillWidth().Gap(8).Children(func() {
		packLbl := "一键装齐官方整合包"
		if a.marketBusy {
			packLbl = "安装中…"
		}
		var packBtn ui.Element
		if hasUpdates || (a.pluginModalTab == 0 && a.pluginMarketSubTab == 0) {
			packBtn = fluentControlBtn(c.Key("wbs-quick-pack"), ft, packLbl)
		} else {
			packBtn = fluentPrimaryBtn(c.Key("wbs-quick-pack"), ft, packLbl)
		}
		if packBtn.FillWidth().Disabled(a.marketBusy).Clicked() {
			a.installRemoteOfficialModpackLocked("all-cloud-drives.ygpack", "官方全量网盘整合包", cfg.GitHubMirrorPrefix, nil)
		}
		enabledCount := 0
		for _, r := range installed {
			if r.Enabled {
				enabledCount++
			}
		}
		ui.Textf(c, "当前启用 %d / %d 项", enabledCount, len(installed)).FontSize(11.5).TextColor(ft.inkMuted)
	})
}

func (a *App) renderWorkbenchInspector(
	c *ui.Context,
	p Palette,
	ft fluentTheme,
	cfg store.Settings,
	rec plugin.InstalledRecord,
	livePerms []string,
	liveName, liveVer string,
	marketEntry extMarketEntry,
	updateEntry extMarketEntry,
) {
	hasUpd := updateEntry.latest.Version != ""
	rowVM := BuildExtensionListRow(rec, hasUpd, liveName, liveVer)
	caps := pluginOptInCaps(rec, livePerms)
	drawer := BuildExtensionDetailDrawer(rec, caps, a.pluginRepo.HasRollback(rec.ID), nil)

	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, "扩展详情").FontSize(12).Bold().TextColor(ft.inkMuted).Grow(1)
		if fluentControlBtn(c.Key("wbi-back"), ft, "返回筛选").Clicked() {
			a.pluginDetailID = ""
		}
	})

	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		renderExtensionIcon(c, ft, rec.ID, 36)
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, rowVM.DisplayName).FontSize(15).Bold().TextColor(ft.ink)
			ui.Textf(c, "%s · %s", rowVM.SourceBadge, rowVM.VersionText).FontSize(11.5).TextColor(ft.inkMuted)
		})
	})

	ui.Text(c, rowVM.Summary).FontSize(12).TextColor(ft.inkMuted)

	if hasUpd {
		warn := BuildUpgradeDiffWarning(livePerms, updateEntry.plugin.Permissions, nil, nil)
		ui.Column(c.Key("wbi-upd-box")).FillWidth().Padding(11, 12).Gap(8).Radius(10).
			Background(p.PrimaryContainer).Border(1, p.Outline).Children(func() {
			ui.Textf(c, "发现新版本 v%s", updateEntry.latest.Version).FontSize(12.5).Bold().TextColor(p.OnPrimaryContainer)
			if warn.RequiresConfirmation && warn.Headline != "" {
				ui.Text(c, warn.Headline).FontSize(11).TextColor(p.OnPrimaryContainer)
			}
			if fluentPrimaryBtn(c.Key("wbi-upd-now"), ft, "升级至 v"+updateEntry.latest.Version).FillWidth().Clicked() {
				a.installMarketVersionAsyncLocked(updateEntry.source, updateEntry.plugin, updateEntry.latest, cfg.GitHubMirrorPrefix)
			}
		})
	}
	ui.Box(c).FillWidth().Height(1).Background(ft.hairline)

	ui.Text(c, "权限与安全").FontSize(12).Bold().TextColor(ft.ink)
	if len(drawer.Caps) == 0 {
		ui.Text(c, "未申请额外敏感权限").FontSize(12).TextColor(ft.inkMuted)
	} else {
		for _, capLbl := range drawer.Caps {
			ck := capLbl.Key
			granted := hasGrant(rec.ApprovedGrants, ck)
			ui.Row(c.Key("wbi-cap-"+ck)).FillWidth().Padding(11, 12).Radius(10).Background(p.SurfaceContainer).Border(1, ft.hairline).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, capLbl.Title).FontSize(12.5).TextColor(ft.ink)
					ui.Text(c, capLbl.Description).FontSize(10.5).TextColor(ft.inkMuted)
				})
				sw := granted
				if CompactSwitch(c, p, "wbicap-sw-"+ck, &sw, capLbl.Title) {
					next, on := toggleGrant(rec.ApprovedGrants, ck)
					if err := a.pluginRepo.SetPluginGrants(rec.ID, next); err != nil {
						a.marketStatus = "权限更新提示：" + err.Error()
					} else if on {
						a.marketStatus = "已允许：" + capLbl.Title
					} else {
						a.marketStatus = "已撤销：" + capLbl.Title
					}
					a.reloadPluginsLocked()
					a.setToastLocked(a.marketStatus)
				}
			})
		}
	}

	ui.Box(c).FillWidth().Height(1).Background(ft.hairline)

	ui.Text(c, "版本与校验").FontSize(12).Bold().TextColor(ft.ink)
	ui.Column(c).FillWidth().Padding(11, 12).Gap(4).Radius(10).Background(p.SurfaceContainer).Border(1, ft.hairline).Children(func() {
		ui.Textf(c, "标识：%s", drawer.TechnicalID).FontSize(11).TextColor(ft.inkMuted)
		if drawer.SHA256 != "" {
			ui.Textf(c, "SHA-256：%s", drawer.SHA256[:min(24, len(drawer.SHA256))]).FontSize(10.5).TextColor(ft.inkMuted)
		}
	})

	if len(marketEntry.plugin.Versions) > 1 {
		curVer := strings.TrimSpace(liveVer)
		if curVer == "" {
			curVer = strings.TrimSpace(rec.Version)
		}
		ui.Column(c.Key("wbi-ver-list")).FillWidth().Gap(4).Children(func() {
			ui.Text(c, "可用版本").FontSize(11.5).Bold().TextColor(ft.inkMuted)
			limit := len(marketEntry.plugin.Versions)
			if limit > 5 {
				limit = 5
			}
			for _, v := range marketEntry.plugin.Versions[:limit] {
				vv := v
				isCur := updater.CompareVersion(vv.Version, curVer) == 0
				ui.Row(c.Key("wbiver-"+vv.Version)).FillWidth().Padding(6, 10).Radius(8).
					Background(p.SurfaceContainer).Border(1, ft.hairline).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Textf(c, "v%s", vv.Version).FontSize(11.5).TextColor(ft.ink).Grow(1)
					if isCur {
						ui.Text(c, "当前").FontSize(10.5).TextColor(ft.inkMuted)
					} else if fluentControlBtn(c.Key("wbiver-sw-"+vv.Version), ft, "切换").Height(24).Padding(0, 8).Clicked() {
						a.installMarketVersionAsyncLocked(marketEntry.source, marketEntry.plugin, vv, cfg.GitHubMirrorPrefix)
					}
				})
			}
		})
	}

	ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
		if drawer.CanRollback {
			if fluentControlBtn(c.Key("wbi-rb"), ft, "回滚上一版").Clicked() {
				if rb, err := a.pluginRepo.Rollback(rec.ID); err != nil {
					a.marketStatus = "回滚失败：" + err.Error()
				} else {
					syncInstalledToModMgr(a.pluginRepo, a.modMgr)
					a.reloadPluginsLocked()
					a.marketStatus = fmt.Sprintf("已回滚 %s 至 v%s", rb.Name, rb.Version)
				}
				a.setToastLocked(a.marketStatus)
			}
		}
		if fluentControlBtn(c.Key("wbi-un"), ft, "卸载扩展").Clicked() {
			a.pluginRepo.Uninstall(rec.ID)
			if a.modMgr != nil {
				_ = a.modMgr.RemoveMod(rec.ID)
			}
			a.reloadPluginsLocked()
			a.pluginDetailID = ""
			a.marketStatus = "已卸载：" + rowVM.DisplayName
			a.setToastLocked(a.marketStatus)
		}
	})
}
