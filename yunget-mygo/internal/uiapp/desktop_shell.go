package uiapp

import (
	"fmt"
	"strings"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

var (
	deskPlus     = navIcon(`<path d="M12 5v14M5 12h14"/>`)
	deskDots     = navIcon(`<circle cx="5" cy="12" r="1.1"/><circle cx="12" cy="12" r="1.1"/><circle cx="19" cy="12" r="1.1"/>`)
	deskPause    = navIcon(`<path d="M8 5v14M16 5v14" stroke-width="3"/>`)
	deskPlay     = navIcon(`<path d="M7 4l13 8-13 8Z"/>`)
	deskRetry    = navIcon(`<path d="M3 5v6h6M4 10a8 8 0 1 1 1 7"/>`)
	deskCommand  = navIcon(`<rect x="2" y="5" width="20" height="14" rx="3"/><path d="M6 10h.1M10 10h.1M14 10h.1M18 10h.1M8 15h8"/>`)
	deskBookmark = navIcon(`<path d="M6 4a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v17l-6-4-6 4Z"/>`)
	deskPuzzle   = navIcon(`<path d="M19.4 13.5a2 2 0 1 0 0-3h-1.4V7a1 1 0 0 0-1-1h-3.5V4.6a2 2 0 1 0-3 0V6H7a1 1 0 0 0-1 1v3.5H4.6a2 2 0 1 0 0 3H6V17a1 1 0 0 0 1 1h3.5v1.4a2 2 0 1 0 3 0V18H17a1 1 0 0 0 1-1v-3.5h1.4Z"/>`)
	deskSpeech   = navIcon(`<path d="M20 11a8 8 0 0 1-8 8H4l2-4a8 8 0 1 1 14-4Z"/><path d="M9 10h6M9 13h4"/>`)
	deskNotice   = navIcon(`<path d="M4 17h16l-2-4V9a6 6 0 0 0-12 0v4ZM10 20a2 2 0 0 0 4 0"/>`)
	deskGauge    = navIcon(`<path d="M4 18a9 9 0 1 1 16 0H4ZM12 14l4-5"/>`)
	deskPaste    = navIcon(`<rect x="8" y="2" width="8" height="4" rx="2"/><path d="M8 4H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V6a2 2 0 0 0-2-2h-2M8 11h8M8 15h6"/>`)
	deskInfo     = navIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 7.5v.5"/>`)
	deskOpen     = navIcon(`<path d="M13 4h7v7M10 14L20 4M9 5H5a1 1 0 0 0-1 1v13a1 1 0 0 0 1 1h13a1 1 0 0 0 1-1v-4"/>`)
)

// paletteFromYunUI builds a complete desktop Palette from YunUI palette + style tokens.
// Shared identically between the live desktop shell and the Studio real-time preview stage.
func paletteFromYunUI(tk YunUIPaletteTokens, style YunUIStyleTokens, dark bool) Palette {
	base := LightPalette
	if dark {
		base = DarkPalette
	}
	rgb := func(c YunUIRGB) ui.Color { return ui.RGB(c.R, c.G, c.B) }
	base.Dark = dark
	base.Background = rgb(tk.Canvas)
	base.Surface = rgb(tk.SurfaceRaised)
	base.SurfaceContainerLow = rgb(tk.SurfaceRaised)
	base.SurfaceContainer = rgb(tk.Surface)
	base.SurfaceContainerHigh = rgb(tk.SurfaceSubtle)
	base.SurfaceContainerHighest = rgb(tk.BorderStrong)
	base.OnSurface = rgb(tk.Ink)
	base.OnBackground = rgb(tk.Ink)
	base.OnSurfaceVariant = rgb(tk.InkSecondary)
	base.Outline = rgb(tk.BorderStrong)
	base.OutlineVariant = rgb(tk.Border)
	base.Primary = rgb(tk.Accent)
	base.OnPrimary = rgb(tk.OnAccent)
	base.PrimaryContainer = rgb(tk.AccentSoft)
	base.OnPrimaryContainer = rgb(tk.Ink)
	base.Secondary = rgb(tk.EffectiveSecondary())
	base.SecondaryContainer = rgb(tk.Surface)
	base.OnSecondaryContainer = rgb(tk.Ink)
	base.Tertiary = rgb(tk.Ok)
	if dark {
		base.TertiaryContainer = rgb(mixYunUIRGB(tk.Canvas, tk.Ok, 0.24))
		base.OnTertiaryContainer = rgb(mixYunUIRGB(tk.Ok, YunUIRGB{255, 255, 255}, 0.55))
	} else {
		base.TertiaryContainer = rgb(mixYunUIRGB(YunUIRGB{255, 255, 255}, tk.Ok, 0.14))
		base.OnTertiaryContainer = rgb(tk.Ok)
	}
	base.Warn = rgb(tk.Warn)
	base.Error = rgb(tk.Risk)
	base.ErrorContainer = rgb(tk.EffectiveRiskSoft(dark))
	if dark {
		base.OnErrorContainer = ui.RGB(255, 194, 198)
	} else {
		base.OnErrorContainer = ui.RGB(140, 29, 24)
	}
	base.Style = NormalizeYunUIStyleTokens(style)
	return base
}

// applyDesktopThemeColor overlays an explicit ThemeColor (or custom seed hex) onto Primary roles.
// When colorKey == "", the active YunUI skin's native accent is preserved untouched.
func applyDesktopThemeColor(p Palette, colorKey, customSeedHex string, dark bool) Palette {
	key := strings.TrimSpace(colorKey)
	if key == "" {
		return p
	}
	if key == "custom" {
		if seed, ok := parseHexColor(customSeedHex); ok {
			s := applySeedAccent(M3Scheme{}, seed, dark)
			p.Primary = s.Primary
			p.OnPrimary = s.OnPrimary
			p.PrimaryContainer = s.PrimaryContainer
			p.OnPrimaryContainer = s.OnPrimaryContainer
			return p
		}
		return p
	}
	for _, pr := range PresetThemeSeeds {
		if pr.Key == key {
			if dark {
				onP := bestOnColor(YunUIRGB{pr.DarkPri.R, pr.DarkPri.G, pr.DarkPri.B})
				p.Primary = pr.DarkPri
				p.OnPrimary = ui.RGB(onP.R, onP.G, onP.B)
				p.PrimaryContainer = pr.DarkCont
				p.OnPrimaryContainer = pr.DarkOnC
			} else {
				onP := bestOnColor(YunUIRGB{pr.LightPri.R, pr.LightPri.G, pr.LightPri.B})
				p.Primary = pr.LightPri
				p.OnPrimary = ui.RGB(onP.R, onP.G, onP.B)
				p.PrimaryContainer = pr.LightCont
				p.OnPrimaryContainer = pr.LightOnC
			}
			return p
		}
	}
	return p
}

func desktopPalette(p Palette, cfg store.Settings, seasonalSkin string) Palette {
	st := ResolveYunUIStyleTokens(cfg)
	if cfg.UIStyle == "classic" {
		p.Style = st
		return applyDesktopThemeColor(p, cfg.ThemeColor, cfg.CustomSeedHex, p.Dark)
	}
	var tk YunUIPaletteTokens
	isNewYear := seasonalSkin == SeasonalSkinNewYear
	themeID := cfg.YunUIThemeID
	if themeID == "" {
		themeID = YunUIDefaultThemeID
	}
	if isNewYear {
		if p.Dark {
			tk = NewYearFestiveDarkTokens
		} else {
			tk = NewYearFestiveLightTokens
		}
	} else {
		tk = ResolveYunUITokens(themeID, cfg.CustomYunUIThemeJSON, p.Dark)
	}
	p = paletteFromYunUI(tk, st, p.Dark)
	if isNewYear {
		if p.Dark {
			p.OnPrimaryContainer = ui.RGB(252, 228, 196)
		} else {
			p.OnPrimaryContainer = ui.RGB(140, 35, 24)
		}
	}
	// 显式选择的主题强调色优先级最高：无论处于何种 YunUI 皮肤（或经典风格），立即覆盖 Primary 色组。
	// 切换皮肤、导入 JSON 或从工作室保存时会自动清空 ThemeColor 以跟随皮肤原色。
	if strings.TrimSpace(cfg.ThemeColor) != "" {
		p = applyDesktopThemeColor(p, cfg.ThemeColor, cfg.CustomSeedHex, p.Dark)
	}
	return p
}

func desktopWidth(c *ui.Context) float32 {
	w, _ := c.Size()
	if w < 720 {
		return 0
	}
	if w < 980 {
		return 72
	}
	return 204
}

func desktopButton(c *ui.Context, p Palette, icon *ui.SVG, label string, primary bool) ui.Element {
	st := p.EffStyle()
	h := p.ScaledSpace(38)
	if h < 32 {
		h = 32
	}
	if h > 44 {
		h = 44
	}
	fg, bg := p.OnSurface, p.SurfaceContainer
	if p.Dark && !primary {
		bg = p.SurfaceContainerHigh
	}
	button := ui.ButtonBase(c).Height(h).Padding(0, p.ScaledSpace(14)).Radius(st.ButtonRadius).Label(label)
	if primary {
		fg, bg = p.OnPrimary, p.Primary
	} else {
		button.HoverBackground(p.SurfaceContainerHighest)
		if st.BorderWidth > 0 && st.CardStyle == CardStyleOutlined {
			button.Border(st.BorderWidth, p.OutlineVariant)
		}
	}
	return button.Background(bg).Children(func() {
		ui.Row(c).Height(h).Gap(p.ScaledSpace(7)).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).Size(17, 17).TextColor(fg)
			t := ui.Text(c, label).FontSize(p.ScaledFont(14)).TextColor(fg)
			if primary {
				t.Bold()
			}
		})
	})
}

func deskAction(c *ui.Context, p Palette, icon *ui.SVG, label string, active bool) ui.Element {
	st := p.EffStyle()
	r := st.ButtonRadius
	if r > 10 {
		r = 10
	}
	fg, bg := p.OnSurfaceVariant, ui.Transparent
	if active {
		fg, bg = p.OnPrimaryContainer, p.PrimaryContainer
	}
	return ui.ButtonBase(c).Size(34, 34).Radius(r).Center().Label(label).Tooltip(label).Background(bg).HoverBackground(p.SurfaceContainerHigh).Children(func() {
		ui.Icon(c, icon).Size(18, 18).TextColor(fg)
	})
}

func (a *App) renderNavRail(c *ui.Context, p Palette, useGlass, vibrant bool, activeCount int, totalSpeed uint64) {
	width := desktopWidth(c)
	narrow := width < 100
	_, h := c.Size()
	cfg := a.store.Settings()
	rail := ui.Column(c).Width(width).Shrink(0).FillHeight().Padding(14, 10).Gap(3)
	bg := p.SurfaceContainer
	if vibrant && useGlass {
		bg.A = 230
	}
	rail.Background(bg)
	rail.Children(func() {
		isNewYear := a.activeSeasonalSkinLocked(cfg) == SeasonalSkinNewYear
		ui.Row(c).FillWidth().Padding(2, 6, 14, 6).Gap(8).AlignItems(ui.Center).Children(func() {
			RenderAppMark(c, ResolveMobileScheme(cfg, p.Dark), 28)
			if !narrow {
				ui.Text(c, "云取").Bold().FontSize(16).TextColor(p.OnSurface)
				if isNewYear {
					ui.Box(c).Padding(2, 6).Radius(5).Background(p.PrimaryContainer).Children(func() {
						ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, svgFestiveLantern).Size(11, 11).TextColor(p.Primary)
							ui.Text(c, "新春").FontSize(10).Bold().TextColor(p.Primary)
						})
					})
				} else {
					ui.Text(c, "YunGet").FontSize(12).TextColor(p.OnSurfaceVariant)
				}
			}
		})
		st := p.EffStyle()
		nav := func(key string, icon *ui.SVG, title, hint string, chosen bool, badge string) bool {
			fg, iconFg, bg := p.OnSurface, p.OnSurfaceVariant, ui.Transparent
			navR := float32(6)
			showIndicatorBar := false
			if chosen {
				switch st.NavStyle {
				case NavStyleIndicator:
					fg = p.OnSurface
					iconFg = p.Primary
					bg = p.Surface
					showIndicatorBar = true
				case NavStyleMinimal:
					fg = p.Primary
					iconFg = p.Primary
					bg = ui.Transparent
				default:
					fg, iconFg, bg = p.OnPrimaryContainer, p.Primary, p.PrimaryContainer
					navR = 8
				}
			}
			itemH := float32(36)
			button := ui.ButtonBase(c.Key(key)).FillWidth().Height(itemH).Radius(navR).Background(bg).HoverBackground(p.SurfaceContainerHigh).Tooltip(hint).Label(title)
			if chosen && st.NavStyle == NavStyleIndicator {
				button.Border(1, p.OutlineVariant)
			}
			if narrow {
				button.Center()
			} else {
				button.Padding(0, 10)
			}
			return button.Children(func() {
				if showIndicatorBar {
					ui.Box(c).Absolute().Left(0).Top(10).Bottom(10).Width(3).Radius(2).Background(p.Primary)
				}
				r := ui.Row(c).Height(itemH).Gap(10).AlignItems(ui.Center)
				if !narrow {
					r.FillWidth()
				}
				r.Children(func() {
					ui.Icon(c, icon).Size(16, 16).TextColor(iconFg)
					if narrow {
						return
					}
					t := ui.Text(c, title).FontSize(13.5).TextColor(fg)
					if chosen {
						t.Bold()
					}
					if badge != "" {
						ui.Box(c).Grow(1)
						if badge == "Ctrl+K" {
							ui.Text(c, badge).FontSize(10.5).TextColor(p.OnSurfaceVariant)
						} else {
							ui.Box(c).Height(18).MinWidth(20).Padding(0, 6).Radius(5).Background(p.SurfaceContainerHigh).Center().Children(func() {
								ui.Text(c, badge).FontSize(10.5).TextColor(p.OnSurfaceVariant)
							})
						}
					}
				})
				if narrow && badge != "" && badge != "Ctrl+K" {
					ui.Box(c).Absolute().Top(6).Right(8).Size(6, 6).Radius(3).Background(p.Primary)
				}
			}).Clicked()
		}
		for _, tab := range []struct {
			id       int
			icon     *ui.SVG
			name     string
			shortcut int
		}{
			{TabResolve, IconLink, "链接解析", 1},
			{TabDrive, IconCloud, "我的网盘", 2},
			{TabDownload, IconDownload, "下载管理", 3},
			{TabCollections, deskList, "清单", 5},
			{TabSettings, IconSettings, "设置", 4},
		} {
			badge := ""
			if tab.id == TabDownload && activeCount > 0 {
				badge = fmt.Sprint(activeCount)
			}
			if tab.id == TabSettings && a.hasUnreadUpdateLocked(cfg) {
				badge = "更新"
			}
			if nav(fmt.Sprintf("rail-%d", tab.id), tab.icon, tab.name, fmt.Sprintf("%s  Ctrl+%d", tab.name, tab.shortcut), tab.id == a.currentTab, badge) {
				a.currentTab = tab.id
			}
		}
		if h >= 610 {
			ui.Box(c).Height(7)
			HDivider(c, p)
			ui.Box(c).Height(7)
			plBadge := ""
			if a.plugins != nil {
				if n := len(a.plugins.List()); n > 0 {
					plBadge = fmt.Sprint(n)
				} else {
					plBadge = "安装"
				}
			}
			plHighlight := a.isSettingHighlighted("nav_plugins_entry")
			plBox := ui.Box(c.Key("rail-plugins-wrap")).FillWidth().Radius(10)
			if plHighlight {
				plBox.Border(2, p.Primary).Background(p.PrimaryContainer)
			}
			plBox.Children(func() {
				if nav("rail-plugins", deskPuzzle, "扩展中心", "管理网盘扩展、整合包与创作工具", a.currentTab == TabPlugins || a.showPluginMarket || plHighlight, plBadge) {
					a.showPluginMarket = false
					a.currentTab = TabPlugins
					if plHighlight {
						a.advanceTourLocked()
					}
				}
			})
			if nav("rail-bookmarks", deskBookmark, "书签", "管理书签", false, "") {
				a.showBookmarks = true
			}
			if nav("rail-community", deskSpeech, "社区", "云取社区", false, "") {
				a.showCommunity = true
				if len(a.communityPosts) == 0 {
					a.fetchCommunityPostsLocked()
				}
			}
			if nav("rail-announcements", deskNotice, "公告", "查看公告", false, "") {
				a.showAnnouncements = true
				if len(a.announcements) == 0 {
					a.fetchAnnouncementsLocked()
				}
			}
		}
		ui.Box(c).Grow(1)
		label := "全速"
		if cfg.QuickThrottleActive {
			label = fmt.Sprintf("限速 %gM", cfg.QuickThrottleMB)
		} else if cfg.SpeedLimitMBPerSec > 0 {
			label = fmt.Sprintf("限速 %gM", cfg.SpeedLimitMBPerSec)
		}
		if !narrow && h >= 520 {
			ui.Row(c.Key("rail-speed-bar")).FillWidth().Padding(8, 10).Gap(8).Radius(6).
				Background(p.Surface).Border(1, p.OutlineVariant).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, IconDownload).Size(14, 14).TextColor(p.Primary)
				ui.Text(c, FormatSpeed(totalSpeed)).FontSize(12).Bold().TextColor(p.OnSurface).Grow(1)
				if ui.ButtonBase(c.Key("rail-throttle-inline")).Padding(2, 7).Radius(4).
					Background(p.SurfaceContainerHigh).HoverBackground(p.SurfaceContainerHighest).
					Children(func() {
						ui.Text(c, label).FontSize(10.5).TextColor(p.OnSurfaceVariant)
					}).Clicked() {
					a.toggleQuickThrottleLocked()
				}
			})
			ui.Box(c).Height(3)
		} else {
			if nav("rail-throttle", deskGauge, label, "切换快捷限速", cfg.QuickThrottleActive, "") {
				a.toggleQuickThrottleLocked()
			}
		}
		if nav("rail-cmdk", deskCommand, "命令面板", "打开命令面板  Ctrl+K", false, "Ctrl+K") {
			a.openCommandPaletteLocked()
		}
	})
	ui.Box(c).Width(1).FillHeight().Background(p.OutlineVariant)
}

// Right-align samples so tasks started at different times share the same latest tick.
func (a *App) drawThroughput(c *ui.Context, p Palette) {
	var samples [36]uint64
	var peak uint64
	for _, task := range a.tasks {
		if task.State != turbodl.StateTransferring {
			continue
		}
		h := a.speedHistory[task.ID]
		if len(h) > len(samples) {
			h = h[len(h)-len(samples):]
		}
		for i, bps := range h {
			at := len(samples) - len(h) + i
			samples[at] += bps
			if samples[at] > peak {
				peak = samples[at]
			}
		}
	}
	if peak == 0 {
		return
	}
	ui.Box(c).FillWidth().Height(34).Draw(func(pt *ui.Painter, r ui.Rect) {
		step := r.W / float32(len(samples))
		for i, bps := range samples {
			height := max(float32(2), float32(bps)/float32(peak)*r.H)
			color := p.Primary
			if bps == 0 {
				color = p.SurfaceContainerHighest
			}
			pt.Fill(ui.Rect{X: r.X + float32(i)*step, Y: r.Y + r.H - height, W: step - 1, H: height}, color, 1)
		}
	})
}
