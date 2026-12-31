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
	deskDots     = navIcon(`<circle cx="5.5" cy="12" r="1.2" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.2" fill="currentColor" stroke="none"/><circle cx="18.5" cy="12" r="1.2" fill="currentColor" stroke="none"/>`)
	deskPause    = navIcon(`<rect x="6.5" y="5" width="3.8" height="14" rx="1.2"/><rect x="13.7" y="5" width="3.8" height="14" rx="1.2"/>`)
	deskPlay     = navIcon(`<path d="M7.5 5.6a1 1 0 0 1 1.52-.85l10 6.4a1 1 0 0 1 0 1.7l-10 6.4A1 1 0 0 1 7.5 18.4Z"/>`)
	deskRetry    = navIcon(`<path d="M4.5 12a7.5 7.5 0 1 0 2.2-5.3L4.5 9"/><path d="M4.5 4.8V9h4.2"/>`)
	deskCommand  = navIcon(`<rect x="3.2" y="4.5" width="17.6" height="15" rx="3.2"/><path d="M7.8 9.8l2.7 2.4-2.7 2.4"/><path d="M12.6 14.6h3.6"/>`)
	deskBookmark = navIcon(`<path d="M6.5 5.2A2.2 2.2 0 0 1 8.7 3h6.6a2.2 2.2 0 0 1 2.2 2.2V20l-5.5-3.6L6.5 20Z"/>`)
	deskPuzzle   = navIcon(`<rect x="3.5" y="3.5" width="7" height="7" rx="2"/><rect x="3.5" y="13.5" width="7" height="7" rx="2"/><rect x="13.5" y="13.5" width="7" height="7" rx="2"/><path d="M17 3.2l3.8 3.8L17 10.8 13.2 7Z"/>`)
	deskSpeech   = navIcon(`<path d="M20.2 11.4a7.8 7.8 0 0 1-7.8 7.8c-1.3 0-2.5-.3-3.6-.9L4 19.6l1.3-4.3a7.8 7.8 0 1 1 14.9-3.9Z"/><path d="M9.2 10.6h5.6M9.2 13.8h3.6"/>`)
	deskNotice   = navIcon(`<path d="M6.2 15.8V10.5a5.8 5.8 0 0 1 11.6 0v5.3l1.6 1.9H4.6Z"/><path d="M10.2 19.5a2 2 0 0 0 3.6 0"/>`)
	deskGauge    = navIcon(`<path d="M4.5 16.5a8.5 8.5 0 1 1 15 0"/><path d="M12 13.5l3.8-4.5"/><circle cx="12" cy="13.8" r="1.4"/>`)
	deskPaste    = navIcon(`<rect x="8.5" y="2.8" width="7" height="3.6" rx="1.2"/><path d="M8.5 4.8H6.7a2 2 0 0 0-2 2v12.2a2 2 0 0 0 2 2h10.6a2 2 0 0 0 2-2V6.8a2 2 0 0 0-2-2h-1.8"/><path d="M8.8 11.5h6.4M8.8 15.2h4.2"/>`)
	deskInfo     = navIcon(`<circle cx="12" cy="12" r="8.5"/><path d="M12 11.2v4.8"/><circle cx="12" cy="8" r="0.6" fill="currentColor"/>`)
	deskOpen     = navIcon(`<path d="M14 4.5h5.5V10"/><path d="M10.5 13.5l9-9"/><path d="M18.5 13.5v4.3a2 2 0 0 1-2 2H6.2a2 2 0 0 1-2-2V7.5a2 2 0 0 1 2-2h4.3"/>`)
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
	base.ActionPrimary = base.Primary
	base.OnActionPrimary = base.OnPrimary
	if dark && tk == YunUIDarkTokens {
		// Preserve crisp light primary buttons and switches on the default dark graphite canvas.
		base.ActionPrimary = ui.RGB(236, 238, 241)
		base.OnActionPrimary = ui.RGB(24, 24, 27)
	}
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
			p.ActionPrimary = s.Primary
			p.OnActionPrimary = s.OnPrimary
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
				p.ActionPrimary = p.Primary
				p.OnActionPrimary = p.OnPrimary
				p.PrimaryContainer = pr.DarkCont
				p.OnPrimaryContainer = pr.DarkOnC
			} else {
				onP := bestOnColor(YunUIRGB{pr.LightPri.R, pr.LightPri.G, pr.LightPri.B})
				p.Primary = pr.LightPri
				p.OnPrimary = ui.RGB(onP.R, onP.G, onP.B)
				p.ActionPrimary = p.Primary
				p.OnActionPrimary = p.OnPrimary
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
	isNewYearDay := seasonalSkin == SeasonalSkinNewYearDay
	isNewYear := seasonalSkin == SeasonalSkinNewYear
	isFestive := isNewYearDay || isNewYear
	themeID := cfg.YunUIThemeID
	if themeID == "" {
		themeID = YunUIDefaultThemeID
	}
	if isNewYearDay {
		if p.Dark {
			tk = NewYearDayFestiveDarkTokens
		} else {
			tk = NewYearDayFestiveLightTokens
		}
	} else if isNewYear {
		if p.Dark {
			tk = NewYearFestiveDarkTokens
		} else {
			tk = NewYearFestiveLightTokens
		}
	} else {
		tk = ResolveYunUITokens(themeID, cfg.CustomYunUIThemeJSON, p.Dark)
	}
	p = paletteFromYunUI(tk, st, p.Dark)
	if isNewYearDay {
		if p.Dark {
			p.OnPrimaryContainer = ui.RGB(252, 231, 184)
		} else {
			p.OnPrimaryContainer = ui.RGB(154, 93, 18)
		}
	} else if isNewYear {
		if p.Dark {
			p.OnPrimaryContainer = ui.RGB(252, 228, 196)
		} else {
			p.OnPrimaryContainer = ui.RGB(140, 35, 24)
		}
	}
	// 显式选择的主题强调色在常规皮肤下优先级最高；节日限定皮肤（元旦/春节）保持专属高规格配色。
	if !isFestive && strings.TrimSpace(cfg.ThemeColor) != "" {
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
	return 214
}

func desktopButton(c *ui.Context, p Palette, icon *ui.SVG, label string, primary bool) ui.Element {
	st := p.EffStyle()
	h := p.ScaledSpace(34)
	if h < 32 {
		h = 32
	}
	if h > 40 {
		h = 40
	}
	button := ui.ButtonBase(c).Height(h).Padding(0, p.ScaledSpace(13)).Radius(st.ButtonRadius).Label(label).PressScale(0.985)
	var fg, bg ui.Color
	if primary {
		var hoverBg ui.Color
		bg, hoverBg, fg = PrimaryActionColors(p)
		button.Background(bg).HoverBackground(hoverBg)
		drawPrimaryBevel(button, bg)
	} else {
		fg = p.OnSurface
		bg = ui.RGB(255, 255, 255)
		hoverBg := ui.RGB(246, 247, 248)
		if p.Dark {
			bg = ui.RGB(46, 48, 53)
			hoverBg = ui.RGB(56, 58, 64)
		}
		button.Background(bg).Border(1, p.OutlineVariant).HoverBackground(hoverBg)
		button.Draw(func(pt *ui.Painter, r ui.Rect) {
			if p.Dark {
				pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y, W: r.W - 2, H: 1}, ui.RGBA(255, 255, 255, 0.07), 0)
			} else {
				pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y + r.H - 1, W: r.W - 2, H: 1}, ui.RGBA(0, 0, 0, 0.11), 0)
			}
		})
	}
	return button.Children(func() {
		ui.Row(c).Height(h).Gap(p.ScaledSpace(6)).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).Size(15.5, 15.5).TextColor(fg)
			t := ui.Text(c, label).FontSize(p.ScaledFont(13)).TextColor(fg)
			if primary {
				t.Bold()
			}
		})
	})
}

func deskAction(c *ui.Context, p Palette, icon *ui.SVG, label string, active bool) ui.Element {
	st := p.EffStyle()
	r := st.ButtonRadius
	if r > 8 {
		r = 8
	}
	fg := p.OnSurfaceVariant
	if active {
		fg = p.OnSurface
	}
	return ui.ButtonBase(c).Size(32, 32).Radius(r).Center().Label(label).Tooltip(label).
		Background(ui.Transparent).HoverBackground(p.SurfaceContainerHigh).PressScale(0.95).Children(func() {
		ui.Icon(c, icon).Size(16.5, 16.5).TextColor(fg)
	})
}

func (a *App) renderNavRail(c *ui.Context, p Palette, useGlass, vibrant bool, activeCount int, _ uint64) {
	width := desktopWidth(c)
	narrow := width < 100
	_, h := c.Size()
	cfg := a.store.Settings()
	rail := ui.Column(c).Width(width).Shrink(0).FillHeight().Padding(16, 12, 12, 12).Gap(2)
	// Transparent over outer mica/graphite shell so the floating canvas pops cleanly.
	rail.Background(ui.Transparent)
	rail.Children(func() {
		seasonalSkin := a.activeSeasonalSkinLocked(cfg)
		badgeText := a.seasonalBadgeTextLocked(cfg, seasonalSkin)
		ui.Row(c).FillWidth().Padding(2, 8, 16, 8).Gap(10).AlignItems(ui.Center).Children(func() {
			RenderAppMark(c, ResolveMobileScheme(cfg, p.Dark), 28)
			if !narrow {
				ui.Column(c).Gap(2).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "云取").Bold().FontSize(15).TextColor(p.OnSurface)
						if badgeText != "" {
							badgeBg := p.PrimaryContainer
							badgeBorder := ui.RGBA(p.Primary.R, p.Primary.G, p.Primary.B, 0.35)
							badgeFg := p.Primary
							badgeIcon := svgFestiveLantern
							if seasonalSkin == SeasonalSkinNewYearDay {
								badgeIcon = svgFestiveFirework
								if p.Dark {
									badgeBg = ui.RGB(47, 41, 32)
									badgeBorder = ui.RGB(204, 158, 72)
									badgeFg = ui.RGB(244, 200, 108)
								} else {
									badgeBg = ui.RGB(255, 241, 220)
									badgeBorder = ui.RGB(224, 174, 90)
									badgeFg = ui.RGB(154, 93, 18)
								}
							} else if seasonalSkin == SeasonalSkinNewYear {
								if p.Dark {
									badgeBg = ui.RGB(48, 28, 24)
									badgeBorder = ui.RGB(196, 150, 74)
									badgeFg = ui.RGB(252, 224, 156)
								} else {
									badgeBg = ui.RGB(252, 239, 224)
									badgeBorder = ui.RGB(224, 178, 102)
									badgeFg = ui.RGB(156, 36, 26)
								}
							}
							ui.Row(c).Padding(1.5, 6).Gap(3).Radius(999).Background(badgeBg).Border(1, badgeBorder).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, badgeIcon).Size(10, 10).TextColor(badgeFg)
								ui.Text(c, badgeText).FontSize(9.5).Bold().TextColor(badgeFg)
							})
						}
					})
					ui.Text(c, "YunGet").FontSize(10.5).TextColor(p.OnSurfaceVariant)
				})
			}
		})
		if !narrow {
			ui.Text(c, "工作台").FontSize(10.5).TextColor(p.OnSurfaceVariant).Padding(2, 10, 4, 10)
		}
		pillBg := p.SurfaceContainerHigh
		activeNavKey := fmt.Sprintf("rail-%d", a.currentTab)
		if a.currentTab == TabPlugins || a.showPluginMarket {
			activeNavKey = "rail-plugins"
		}
		pillEmitted := false
		nav := func(key string, icon *ui.SVG, title, hint string, chosen bool, badge string) bool {
			fg, iconFg := p.OnSurfaceVariant, p.OnSurfaceVariant
			if chosen {
				fg = p.OnSurface
				iconFg = p.OnSurface
			}
			itemH := float32(36)
			navR := float32(8.5)
			button := ui.ButtonBase(c.Key(key)).FillWidth().Height(itemH).Radius(navR).
				Background(ui.Transparent).Tooltip(hint).Label(title).PressScale(0.985)
			if !chosen {
				button.HoverBackground(ui.RGBA(p.OnSurface.R, p.OnSurface.G, p.OnSurface.B, 0.045))
			}
			if narrow {
				button.Center()
			} else {
				button.Padding(0, 11)
			}
			return button.Children(func() {
				// Pure flat neutral sliding capsule (zero side bar strip, zero blue glow).
				if chosen && !pillEmitted {
					pillEmitted = true
					ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Radius(navR).
						Background(pillBg).Match(navPillMatchKey{}, motionPillMatchDur)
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
							ui.Text(c, "Ctrl K").FontSize(10.5).TextColor(p.OnSurfaceVariant)
						} else {
							ui.Text(c, badge).FontSize(11.5).TextColor(p.OnSurfaceVariant)
						}
					}
				})
				if narrow && badge != "" && badge != "Ctrl+K" {
					ui.Box(c).Absolute().Top(7).Right(9).Size(5, 5).Radius(3).Background(p.OnSurface)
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
			navKey := fmt.Sprintf("rail-%d", tab.id)
			if nav(navKey, tab.icon, tab.name, fmt.Sprintf("%s  Ctrl+%d", tab.name, tab.shortcut), navKey == activeNavKey, badge) {
				a.showPluginMarket = false
				a.currentTab = tab.id
			}
		}
		if h >= 610 {
			ui.Box(c).Height(12)
			if !narrow {
				ui.Text(c, "扩展与社区").FontSize(10.5).TextColor(p.OnSurfaceVariant).Padding(2, 10, 4, 10)
			} else {
				HDivider(c, p)
				ui.Box(c).Height(4)
			}
			plBadge := ""
			if a.plugins != nil {
				if n := len(a.plugins.List()); n > 0 {
					plBadge = fmt.Sprint(n)
				} else {
					plBadge = "安装"
				}
			}
			plHighlight := a.isSettingHighlighted("nav_plugins_entry")
			plBox := ui.Box(c.Key("rail-plugins-wrap")).FillWidth().Radius(8.5)
			if plHighlight {
				plBox.Border(1.5, p.Outline)
			}
			plBox.Children(func() {
				if nav("rail-plugins", deskPuzzle, "扩展中心", "管理网盘扩展、整合包与创作工具", activeNavKey == "rail-plugins", plBadge) {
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
		if !narrow && h >= 660 && isAnySeasonalFestive(seasonalSkin) {
			cardBg := p.PrimaryContainer
			cardBorder := ui.RGBA(p.Warn.R, p.Warn.G, p.Warn.B, 0.42)
			cardFg := p.OnPrimaryContainer
			cardIcon := svgFestiveLantern
			cardTitle := "2027 岁启新春"
			cardSub := "春节限定装扮生效中"
			if seasonalSkin == SeasonalSkinNewYearDay {
				cardIcon = svgFestiveFirework
				cardTitle = "2027 新岁启封"
				cardSub = "元旦限定装扮生效中"
				if p.Dark {
					cardBg = ui.RGB(30, 34, 52)
					cardBorder = ui.RGB(196, 152, 74)
					cardFg = ui.RGB(252, 231, 184)
				} else {
					cardBg = ui.RGB(255, 245, 230)
					cardBorder = ui.RGB(232, 188, 114)
					cardFg = ui.RGB(146, 84, 16)
				}
			} else if p.Dark {
				cardBg = ui.RGB(44, 26, 22)
				cardBorder = ui.RGB(196, 148, 74)
				cardFg = ui.RGB(252, 224, 168)
			}
			ui.Row(c.Key("rail-festive-card")).FillWidth().Height(46).Padding(0, 10).Gap(8).Radius(10).
				Background(cardBg).Border(1, cardBorder).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(26, 26).Radius(13).Background(ui.RGBA(p.Primary.R, p.Primary.G, p.Primary.B, 0.14)).
					Center().Children(func() {
					ui.Icon(c, cardIcon).Size(14, 14).TextColor(p.Primary)
				})
				ui.Column(c).Gap(1).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, cardTitle).FontSize(11.5).Bold().TextColor(cardFg).MaxLines(1)
					ui.Text(c, cardSub).FontSize(9.5).TextColor(p.OnSurfaceVariant).MaxLines(1)
				})
			})
			ui.Box(c).Height(6)
		}
		if nav("rail-cmdk", deskCommand, "命令面板", "打开命令面板  Ctrl+K", false, "Ctrl+K") {
			a.openCommandPaletteLocked()
		}
	})
}

// renderDesktopStatusBar renders the calm 28px bottom engine & throughput strip integrated into the shell.
func (a *App) renderDesktopStatusBar(c *ui.Context, p Palette, cfg store.Settings, activeCount int, totalSpeed uint64) {
	label := "全速"
	if cfg.QuickThrottleActive {
		label = fmt.Sprintf("限速 %gM", cfg.QuickThrottleMB)
	} else if cfg.SpeedLimitMBPerSec > 0 {
		label = fmt.Sprintf("限速 %gM", cfg.SpeedLimitMBPerSec)
	}
	mirrorLabel := "直连就绪"
	if strings.TrimSpace(cfg.GitHubMirrorPrefix) != "" {
		mirrorLabel = "国内镜像就绪"
	}
	ui.Box(c).FillWidth().Height(1).Background(p.OutlineVariant)
	ui.Row(c.Key("desktop-status-bar")).FillWidth().Height(28).Padding(0, 14).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Textf(c, "活跃任务 %d", activeCount).FontSize(11.5).TextColor(p.OnSurfaceVariant)
		ui.Text(c, "合计 "+FormatSpeed(totalSpeed)).FontSize(11.5).Bold().TextColor(p.OnSurface)
		ui.Textf(c, "%d 线程上限", cfg.GlobalThreads).FontSize(11.5).TextColor(p.OnSurfaceVariant)
		ui.Box(c).Grow(1)
		ui.Text(c, mirrorLabel).FontSize(11.5).TextColor(p.OnSurfaceVariant)
		if ui.ButtonBase(c.Key("status-throttle-btn")).Padding(2, 7).Radius(5).
			Background(ui.Transparent).HoverBackground(p.SurfaceContainerHigh).Children(func() {
			ui.Text(c, label).FontSize(11.5).TextColor(p.OnSurface)
		}).Clicked() {
			a.toggleQuickThrottleLocked()
		}
	})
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
