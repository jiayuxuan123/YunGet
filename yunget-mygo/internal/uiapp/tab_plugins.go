package uiapp

import (
	"fmt"
	"strings"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

// Monochrome Fluent 1.5px SVG line icons for non-brand extensions (zero AI monogram letters).
var (
	svgExtEngine = navIcon(`<rect x="3" y="4" width="18" height="6" rx="1.5"/><rect x="3" y="14" width="18" height="6" rx="1.5"/><path d="M7 7h.01M7 17h.01"/>`)
	svgExtWasm   = navIcon(`<path d="M12 3l8 4.5v9L12 21l-8-4.5v-9L12 3Z"/><path d="M12 12l8-4.5M12 12v9M12 12L4 7.5"/>`)
	svgExtCloud  = navIcon(`<path d="M17.5 19H9a6 6 0 1 1 5.9-7.1A4.2 4.2 0 1 1 17.5 19Z"/>`)
	svgExtTune   = navIcon(`<path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>`)
	svgExtScript = navIcon(`<path d="M8 9l-3 3 3 3M16 9l3 3-3 3M13.5 6l-3 12"/>`)
	svgExtFolder = navIcon(`<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z"/>`)
	svgExtSearch = navIcon(`<circle cx="11" cy="11" r="6.5"/><path d="M16 16l4 4"/>`)
	svgExtChev   = navIcon(`<path d="M9 6l6 6-6 6"/>`)
)

// fluentTheme derives WinUI 3 / Fluent 2 semantic colors directly from the active global Palette.
type fluentTheme struct {
	canvas     ui.Color
	sidebar    ui.Color
	card       ui.Color
	cardHover  ui.Color
	subtle     ui.Color
	hairline   ui.Color
	accent     ui.Color
	accentSoft ui.Color
	onAccent   ui.Color
	ink        ui.Color
	inkMuted   ui.Color
	dark       bool
}

func fluentThemeFromPalette(p Palette) fluentTheme {
	return fluentTheme{
		canvas:     p.Background,
		sidebar:    p.SurfaceContainer,
		card:       p.Surface,
		cardHover:  p.SurfaceContainerHigh,
		subtle:     p.SurfaceContainerHigh,
		hairline:   p.OutlineVariant,
		accent:     p.Primary,
		accentSoft: p.PrimaryContainer,
		onAccent:   p.OnPrimary,
		ink:        p.OnSurface,
		inkMuted:   p.OnSurfaceVariant,
		dark:       p.Dark,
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

// renderExtensionIcon renders the REAL embedded PNG/SVG brand logo when available,
// or a crisp monochrome Fluent 1.5px vector icon otherwise (ZERO single-letter monogram boxes).
func renderExtensionIcon(c *ui.Context, ft fluentTheme, id string, size float32) {
	brandKey := brandAssetKeyForPlugin(id)
	inner := size * 0.72
	if brandKey == "feijipan" {
		ui.Box(c).Size(size, size).Shrink(0).Radius(6).Center().Children(func() {
			ui.Icon(c, svgLogoFeijipan).Size(inner, inner)
		})
		return
	}
	if brandKey == "ctfile" {
		ui.Box(c).Size(size, size).Shrink(0).Radius(6).Center().Children(func() {
			ui.Icon(c, svgLogoCtfile).Size(inner, inner)
		})
		return
	}
	if brandKey != "" {
		if src := loadMobileImage(brandKey); src != nil {
			ui.Box(c).Size(size, size).Shrink(0).Radius(6).Background(ft.card).Border(1, ft.hairline).Center().Children(func() {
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
	ui.Box(c).Size(size, size).Shrink(0).Radius(6).Background(ft.subtle).Center().Children(func() {
		ui.Icon(c, icon).Size(size*0.5, size*0.5).TextColor(ft.ink)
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
	bg := ft.card
	if ft.dark {
		bg = ft.subtle
	}
	el := ui.ButtonBase(c).Height(32).Padding(0, 12).Radius(4).
		Background(bg).HoverBackground(ft.cardHover).
		Border(1, ft.hairline).Center().Label(label)
	el.Draw(func(pt *ui.Painter, r ui.Rect) {
		if ft.dark {
			pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y, W: r.W - 2, H: 1}, ui.RGBA(255, 255, 255, 0.08), 0)
		} else {
			pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y + r.H - 1, W: r.W - 2, H: 1}, ui.RGBA(0, 0, 0, 0.14), 0)
		}
	})
	return el.Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(ft.ink)
	})
}

func fluentPrimaryBtn(c *ui.Context, ft fluentTheme, label string) ui.Element {
	el := ui.ButtonBase(c).Height(32).Padding(0, 14).Radius(4).
		Background(ft.accent).Center().Label(label)
	el.Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y + r.H - 1, W: r.W - 2, H: 1}, ui.RGBA(0, 0, 0, 0.22), 0)
	})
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

	ui.Row(c.Key("ext-workbench-root")).Fill().Background(ft.canvas).Children(func() {
		// ========== LEFT: Full-Height WinUI 3 Main Content ==========
		ui.Column(c).Grow(1).FillHeight().Children(func() {
			ui.Column(c).FillWidth().Padding(24, 32, 8, 32).Gap(14).Children(func() {
				// TitleTextBlock (26px) + quiet right toolbar
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Text(c, "扩展中心").FontSize(26).Bold().TextColor(ft.ink)
					ui.Textf(c, "已安装 %d 项", len(installed)).FontSize(12).TextColor(ft.inkMuted)
					ui.Spacer(c)
					if fluentControlBtn(c.Key("wb-open-dir"), ft, "打开目录").Clicked() {
						a.marketStatus = "已定位扩展目录"
						a.setToastLocked(a.marketStatus)
					}
					if fluentControlBtn(c.Key("wb-from-file"), ft, "从文件安装").Clicked() {
						a.pluginModalTab = 2
						a.mpSubTab = 0
					}
				})

				// WinUI 3 underline Pivot navigation strip
				ui.Column(c).FillWidth().Gap(0).Children(func() {
					ui.Row(c).FillWidth().Gap(22).AlignItems(ui.Center).Children(func() {
						tabs := []struct {
							id     int
							subTab int
							label  string
						}{
							{0, 1, "已安装"},
							{0, 0, "发现扩展"},
							{2, 0, "整合包"},
							{1, 0, "加载与方案"},
							{4, 0, "创作与诊断"},
						}
						for _, tb := range tabs {
							t := tb
							active := a.pluginModalTab == t.id && (t.id != 0 || a.pluginMarketSubTab == t.subTab)
							fg := ft.inkMuted
							if active {
								fg = ft.ink
							}
							if ui.ButtonBase(c.Key(fmt.Sprintf("wb-tab-%d-%d", t.id, t.subTab))).
								Padding(6, 2, 10, 2).Label(t.label).
								Children(func() {
									ui.Column(c).AlignItems(ui.Center).Gap(7).Children(func() {
										txt := ui.Text(c, t.label).FontSize(14).TextColor(fg)
										if active {
											txt.Bold()
										}
										indColor := ui.Transparent
										if active {
											indColor = ft.accent
										}
										ui.Box(c).Width(24).Height(3).Radius(2).Background(indColor)
									})
								}).Clicked() {
								a.pluginModalTab = t.id
								if t.id == 0 {
									a.pluginMarketSubTab = t.subTab
								}
							}
						}
					})
					ui.Box(c).FillWidth().Height(1).Background(ft.hairline)
				})

				// WinUI 3 TextBox search bar (4px radius + subtle bottom stroke)
				if a.pluginModalTab == 0 {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						searchBox := ui.Row(c).Grow(1).Height(34).Padding(0, 10).Gap(8).Radius(4).
							Background(ft.card).Border(1, ft.hairline).AlignItems(ui.Center)
						searchBox.Draw(func(pt *ui.Painter, r ui.Rect) {
							bottomCol := ui.RGBA(0, 0, 0, 0.35)
							if ft.dark {
								bottomCol = ui.RGBA(255, 255, 255, 0.35)
							}
							pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y + r.H - 1, W: r.W - 2, H: 1}, bottomCol, 0)
						})
						searchBox.Children(func() {
							ui.Icon(c, svgExtSearch).Size(14, 14).TextColor(ft.inkMuted)
							ui.TextInput(c.Key("wb-search"), &a.pluginMarketSearch).Placeholder("搜索扩展名称或功能").Grow(1)
						})
					})
				}
			})

			// Scrollable SettingsCard stack (exact 4px SettingsCardSpacing)
			ui.Scroll(c.Key("wb-main-scroll")).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(8, 32, 28, 32).Gap(4).Children(func() {
					switch {
					case a.pluginModalTab == 0 && a.pluginMarketSubTab == 1:
						a.renderWorkbenchInstalledCards(c, ft, installed, liveNameMap, liveVerMap)
					case a.pluginModalTab == 0 && a.pluginMarketSubTab == 0:
						a.renderWorkbenchDiscoverCards(c, ft, installed, cfg)
					case a.pluginModalTab == 2:
						a.renderModAndPackSection(c, p)
					case a.pluginModalTab == 1:
						a.renderModOrderAndProfilesPanelLocked(c, p)
					case a.pluginModalTab == 4:
						a.renderMCPAndDocsPanelLocked(c, p, cfg)
					default:
						a.renderWorkbenchInstalledCards(c, ft, installed, liveNameMap, liveVerMap)
					}
				})
			})
		})

		// Crisp 1px vertical divider
		ui.Box(c).Width(1).FillHeight().Background(ft.hairline)

		// ========== RIGHT: Full-Height Sidebar (Filter / Inspector) ==========
		ui.Column(c.Key("wb-right-sidebar")).Width(272).Shrink(0).FillHeight().Background(ft.sidebar).Children(func() {
			ui.Scroll(c.Key("wb-side-scroll")).Fill().Children(func() {
				ui.Column(c).FillWidth().Padding(22, 18).Gap(16).Children(func() {
					if detailRec != nil {
						a.renderWorkbenchInspector(c, ft, *detailRec, livePermsMap[detailRec.ID], liveNameMap[detailRec.ID], liveVerMap[detailRec.ID])
					} else {
						a.renderWorkbenchFilterSidebar(c, ft, catCounts, installed, cfg)
					}
				})
			})
		})
	})
}

func (a *App) renderWorkbenchInstalledCards(
	c *ui.Context,
	ft fluentTheme,
	installed []plugin.InstalledRecord,
	liveNameMap, liveVerMap map[string]string,
) {
	q := strings.ToLower(strings.TrimSpace(a.pluginMarketSearch))
	shown := 0
	for _, r := range installed {
		rec := r
		catKey := pluginCategoryKey(rec.ID)
		if a.pluginMarketCat != "" && catKey != a.pluginMarketCat {
			continue
		}
		if a.pluginOnlyEnabled && !rec.Enabled {
			continue
		}
		rowVM := BuildExtensionListRow(rec, false, liveNameMap[rec.ID], liveVerMap[rec.ID])
		if a.pluginSourceFilter != "" {
			switch a.pluginSourceFilter {
			case "official":
				if rowVM.SourceBadge != "官方" {
					continue
				}
			case "modpack":
				if rec.SourceKind != "modpack" {
					continue
				}
			case "local":
				if rec.SourceKind != "local" && rec.SourceKind != "editor" {
					continue
				}
			}
		}
		if q != "" && !strings.Contains(strings.ToLower(rowVM.DisplayName), q) && !strings.Contains(strings.ToLower(rowVM.Summary), q) {
			continue
		}
		shown++
		selected := a.pluginDetailID == rec.ID
		cardBg := ft.card
		cardBorder := ft.hairline
		if selected {
			cardBg = ft.accentSoft
			cardBorder = ft.accent
		}

		// Authentic WinUI 3 SettingsCard: real brand logo / monochrome Fluent icon,
		// 14px title + quiet inline metadata, 12px description, native Switch, subtle Details chevron.
		ui.Row(c.Key("wbc-"+rec.ID)).FillWidth().Padding(14, 16).Gap(14).Radius(6).
			Background(cardBg).Border(1, cardBorder).AlignItems(ui.Center).Children(func() {
			renderExtensionIcon(c, ft, rec.ID, 36)

			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, rowVM.DisplayName).FontSize(14).TextColor(ft.ink)
					meta := rowVM.SourceBadge
					if rowVM.VersionText != "" {
						meta += " · " + rowVM.VersionText
					}
					if !rec.Enabled {
						meta += " · 已停用"
					}
					ui.Text(c, meta).FontSize(11.5).TextColor(ft.inkMuted)
				})
				ui.Text(c, rowVM.Summary).FontSize(12).TextColor(ft.inkMuted)
			})

			ui.Row(c).Gap(12).Shrink(0).AlignItems(ui.Center).Children(func() {
				on := rec.Enabled
				if ui.Switch(c.Key("wbsw-"+rec.ID), &on).Changed() {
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
				detLbl := "详情"
				if selected {
					detLbl = "收起"
				}
				if ui.ButtonBase(c.Key("wbdet-"+rec.ID)).Height(28).Padding(0, 8).Radius(4).
					HoverBackground(ft.subtle).Center().Label(detLbl).
					Children(func() {
						ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
							ui.Text(c, detLbl).FontSize(12).TextColor(ft.inkMuted)
							ui.Icon(c, svgExtChev).Size(12, 12).TextColor(ft.inkMuted)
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
	if len(installed) == 0 {
		ui.Column(c).FillWidth().Padding(36).Gap(10).Radius(6).Background(ft.card).Border(1, ft.hairline).Center().Children(func() {
			ui.Text(c, "尚未安装任何扩展").FontSize(14).Bold().TextColor(ft.ink)
			ui.Text(c, "前往「发现扩展」一键装齐官方网盘与常用工具").FontSize(12).TextColor(ft.inkMuted)
			if fluentPrimaryBtn(c.Key("wb-empty-go"), ft, "发现扩展").Clicked() {
				a.pluginMarketSubTab = 0
			}
		})
	} else if shown == 0 {
		ui.Column(c).FillWidth().Padding(24).Gap(6).Radius(6).Background(ft.card).Border(1, ft.hairline).Center().Children(func() {
			ui.Text(c, "当前筛选条件下没有匹配的扩展").FontSize(13).TextColor(ft.inkMuted)
		})
	}
}

func (a *App) renderWorkbenchDiscoverCards(
	c *ui.Context,
	ft fluentTheme,
	installed []plugin.InstalledRecord,
	cfg store.Settings,
) {
	// Calm WinUI 3 hero card using real app mark (yunget_mark_approved.png)
	ui.Row(c.Key("wb-hero-pack")).FillWidth().Padding(16, 18).Gap(14).Radius(6).
		Background(ft.card).Border(1, ft.hairline).AlignItems(ui.Center).Children(func() {
		if src := loadMobileImage("app_mark"); src != nil {
			ui.Image(c, src).Fit(ui.Contain).Width(36).Height(36)
		}
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, "官方全网盘整合包").FontSize(14).Bold().TextColor(ft.ink)
			ui.Text(c, "一次装齐 22 家常用网盘与实用工具，经签名校验并优先走国内镜像源").FontSize(12).TextColor(ft.inkMuted)
		})
		if fluentPrimaryBtn(c.Key("wb-install-official-pack"), ft, "一键装齐").Clicked() {
			a.installRemoteOfficialModpackLocked("all-cloud-drives.ygpack", "官方全量网盘整合包", cfg.GitHubMirrorPrefix, nil)
		}
	})

	ui.Box(c).Height(12)
	ui.Text(c, "精选扩展").FontSize(13).Bold().TextColor(ft.ink)
	ui.Box(c).Height(2)

	instSet := map[string]bool{}
	for _, r := range installed {
		instSet[r.ID] = true
	}

	catalog := []struct {
		id, name, desc, cat, ver string
	}{
		{"provider.quark", "夸克网盘", "支持分享解析、目录浏览、上传与高速直链续链", "provider", "2.1.0"},
		{"provider.lanzou", "蓝奏云", "支持分享解析、提取码识别与目录管理", "provider", "2.0.3"},
		{"provider.baidu", "百度网盘", "支持分享解析、目录浏览与转存下载", "provider", "2.0.1"},
		{"provider.aliyun", "阿里云盘", "支持公开分享浏览与直链取链", "provider", "2.0.0"},
		{"wasm.filename-sanitizer", "文件名清洗与分卷识别", "安全清理非法字符并自动分组分卷压缩包", "engine", "1.0.0"},
		{"wasm.link-fingerprint", "链接归一化与指纹", "去除追踪参数并生成稳定去重指纹", "engine", "1.0.0"},
		{"engine.aria2-bridge", "aria2 下载引擎", "通过独立辅助进程连接本机 aria2", "engine", "1.2.0"},
	}
	q := strings.ToLower(strings.TrimSpace(a.pluginMarketSearch))
	for _, item := range catalog {
		it := item
		if a.pluginMarketCat != "" && it.cat != a.pluginMarketCat {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(it.name), q) && !strings.Contains(strings.ToLower(it.desc), q) {
			continue
		}
		has := instSet[it.id]
		ui.Row(c.Key("wbd-"+it.id)).FillWidth().Padding(14, 16).Gap(14).Radius(6).
			Background(ft.card).Border(1, ft.hairline).AlignItems(ui.Center).Children(func() {
			renderExtensionIcon(c, ft, it.id, 36)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, it.name).FontSize(14).TextColor(ft.ink)
					ui.Textf(c, "官方 · v%s", it.ver).FontSize(11.5).TextColor(ft.inkMuted)
				})
				ui.Text(c, it.desc).FontSize(12).TextColor(ft.inkMuted)
			})
			if has {
				if ui.ButtonBase(c.Key("wbd-open-"+it.id)).Height(28).Padding(0, 10).Radius(4).
					HoverBackground(ft.subtle).Center().Label("已安装").
					Children(func() {
						ui.Text(c, "已安装").FontSize(12).TextColor(ft.inkMuted)
					}).Clicked() {
					a.pluginMarketSubTab = 1
					a.pluginDetailID = it.id
				}
			} else {
				if fluentControlBtn(c.Key("wbd-add-"+it.id), ft, "安装").Clicked() {
					a.pluginMarketSubTab = 0
					a.marketStatus = "已加入安装队列：" + it.name
					a.setToastLocked(a.marketStatus)
				}
			}
		})
	}
}

func (a *App) renderWorkbenchFilterSidebar(
	c *ui.Context,
	ft fluentTheme,
	catCounts map[string]int,
	installed []plugin.InstalledRecord,
	cfg store.Settings,
) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, "仅显示已启用").FontSize(13).TextColor(ft.ink).Grow(1)
		ui.Switch(c.Key("wb-only-enabled"), &a.pluginOnlyEnabled)
	})

	ui.Box(c).FillWidth().Height(1).Background(ft.hairline)

	ui.Text(c, "类别").FontSize(12).Bold().TextColor(ft.inkMuted)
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
			bg := ui.Transparent
			if active {
				bg = ft.subtle
			}
			btn := ui.ButtonBase(c.Key("wbs-cat-"+it.key)).FillWidth().Height(32).Padding(0, 8).Radius(4).
				Background(bg).HoverBackground(ft.subtle).Label(it.label)
			if btn.Children(func() {
				ui.Row(c).FillWidth().Height(32).AlignItems(ui.Center).Gap(8).Children(func() {
					indColor := ui.Transparent
					if active {
						indColor = ft.accent
					}
					ui.Box(c).Width(3).Height(14).Radius(2).Background(indColor)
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

	ui.Text(c, "来源").FontSize(12).Bold().TextColor(ft.inkMuted)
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
			bg := ui.Transparent
			if active {
				bg = ft.subtle
			}
			btn := ui.ButtonBase(c.Key("wbs-src-"+it.key)).FillWidth().Height(30).Padding(0, 8).Radius(4).
				Background(bg).HoverBackground(ft.subtle).Label(it.label)
			if btn.Children(func() {
				ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).Gap(8).Children(func() {
					indColor := ui.Transparent
					if active {
						indColor = ft.accent
					}
					ui.Box(c).Width(3).Height(13).Radius(2).Background(indColor)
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

	ui.Column(c).FillWidth().Padding(12).Gap(8).Radius(6).Background(ft.card).Border(1, ft.hairline).Children(func() {
		ui.Text(c, "快捷操作").FontSize(12).Bold().TextColor(ft.ink)
		if fluentPrimaryBtn(c.Key("wbs-quick-pack"), ft, "一键装齐官方整合包").FillWidth().Clicked() {
			a.installRemoteOfficialModpackLocked("all-cloud-drives.ygpack", "官方全量网盘整合包", cfg.GitHubMirrorPrefix, nil)
		}
		if fluentControlBtn(c.Key("wbs-quick-file"), ft, "从本地文件安装").FillWidth().Clicked() {
			a.pluginModalTab = 2
			a.mpSubTab = 0
		}
		enabledCount := 0
		for _, r := range installed {
			if r.Enabled {
				enabledCount++
			}
		}
		ui.Textf(c, "当前启用 %d / %d 项", enabledCount, len(installed)).FontSize(11).TextColor(ft.inkMuted)
	})
}

func (a *App) renderWorkbenchInspector(
	c *ui.Context,
	ft fluentTheme,
	rec plugin.InstalledRecord,
	livePerms []string,
	liveName, liveVer string,
) {
	rowVM := BuildExtensionListRow(rec, false, liveName, liveVer)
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
	ui.Box(c).FillWidth().Height(1).Background(ft.hairline)

	ui.Text(c, "权限与安全").FontSize(12).Bold().TextColor(ft.ink)
	if len(drawer.Caps) == 0 {
		ui.Text(c, "未申请额外敏感权限").FontSize(12).TextColor(ft.inkMuted)
	} else {
		for _, capLbl := range drawer.Caps {
			ck := capLbl.Key
			granted := hasGrant(rec.ApprovedGrants, ck)
			ui.Row(c.Key("wbi-cap-"+ck)).FillWidth().Padding(10).Radius(6).Background(ft.card).Border(1, ft.hairline).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, capLbl.Title).FontSize(12.5).TextColor(ft.ink)
					ui.Text(c, capLbl.Description).FontSize(10.5).TextColor(ft.inkMuted)
				})
				sw := granted
				if ui.Switch(c.Key("wbicap-sw-"+ck), &sw).Changed() {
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
	ui.Column(c).FillWidth().Padding(10).Gap(4).Radius(6).Background(ft.card).Border(1, ft.hairline).Children(func() {
		ui.Textf(c, "标识：%s", drawer.TechnicalID).FontSize(11).TextColor(ft.inkMuted)
		if drawer.SHA256 != "" {
			ui.Textf(c, "SHA-256：%s", drawer.SHA256[:min(24, len(drawer.SHA256))]).FontSize(10.5).TextColor(ft.inkMuted)
		}
	})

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
