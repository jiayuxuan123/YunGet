package uiapp

import (
	"fmt"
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
	deskSpeech   = navIcon(`<path d="M20 11a8 8 0 0 1-8 8H4l2-4a8 8 0 1 1 14-4Z"/><path d="M9 10h6M9 13h4"/>`)
	deskNotice   = navIcon(`<path d="M4 17h16l-2-4V9a6 6 0 0 0-12 0v4ZM10 20a2 2 0 0 0 4 0"/>`)
	deskGauge    = navIcon(`<path d="M4 18a9 9 0 1 1 16 0H4ZM12 14l4-5"/>`)
	deskPaste    = navIcon(`<rect x="8" y="2" width="8" height="4" rx="2"/><path d="M8 4H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V6a2 2 0 0 0-2-2h-2M8 11h8M8 15h6"/>`)
	deskInfo     = navIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 7.5v.5"/>`)
	deskOpen     = navIcon(`<path d="M13 4h7v7M10 14L20 4M9 5H5a1 1 0 0 0-1 1v13a1 1 0 0 0 1 1h13a1 1 0 0 0 1-1v-4"/>`)
)

func desktopPalette(p Palette, cfg store.Settings, seasonalSkin string) Palette {
	if cfg.UIStyle == "classic" {
		return p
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
	rgb := func(c YunUIRGB) ui.Color { return ui.RGB(c.R, c.G, c.B) }
	p.Background = rgb(tk.Canvas)
	p.Surface = rgb(tk.SurfaceRaised)
	p.SurfaceContainerLow = rgb(tk.SurfaceRaised)
	p.SurfaceContainer = rgb(tk.Surface)
	p.SurfaceContainerHigh = rgb(tk.SurfaceSubtle)
	p.SurfaceContainerHighest = rgb(tk.BorderStrong)
	p.OnSurface = rgb(tk.Ink)
	p.OnSurfaceVariant = rgb(tk.InkSecondary)
	p.OutlineVariant = rgb(tk.Border)
	p.Tertiary = rgb(tk.Ok)
	p.Error = rgb(tk.Risk)
	if p.Dark {
		p.ErrorContainer = ui.RGB(46, 23, 25)
		p.OnErrorContainer = ui.RGB(255, 194, 198)
	} else {
		p.ErrorContainer = ui.RGB(253, 237, 237)
		p.OnErrorContainer = ui.RGB(140, 29, 24)
	}
	if isNewYear || themeID != YunUIDefaultThemeID || cfg.ThemeColor == "blue" || cfg.ThemeColor == "" {
		p.Primary = rgb(tk.Accent)
		p.OnPrimary = rgb(tk.OnAccent)
		p.PrimaryContainer = rgb(tk.AccentSoft)
		if isNewYear {
			if p.Dark {
				p.OnPrimaryContainer = ui.RGB(252, 228, 196)
			} else {
				p.OnPrimaryContainer = ui.RGB(140, 35, 24)
			}
		} else {
			p.OnPrimaryContainer = rgb(tk.Ink)
		}
	}
	p.OnBackground = p.OnSurface
	p.SecondaryContainer = p.SurfaceContainer
	p.OnSecondaryContainer = p.OnSurface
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
	fg, bg := p.OnSurface, p.SurfaceContainer
	if p.Dark && !primary {
		bg = p.SurfaceContainerHigh
	}
	button := ui.ButtonBase(c).Height(38).Padding(0, 14).Radius(9).Label(label)
	if primary {
		fg, bg = p.OnPrimary, p.Primary
	} else {
		button.HoverBackground(p.SurfaceContainerHighest)
	}
	return button.Background(bg).Children(func() {
		ui.Row(c).Height(38).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).Size(17, 17).TextColor(fg)
			t := ui.Text(c, label).FontSize(14).TextColor(fg)
			if primary {
				t.Bold()
			}
		})
	})
}

func deskAction(c *ui.Context, p Palette, icon *ui.SVG, label string, active bool) ui.Element {
	fg, bg := p.OnSurfaceVariant, ui.Transparent
	if active {
		fg, bg = p.OnPrimaryContainer, p.PrimaryContainer
	}
	return ui.ButtonBase(c).Size(34, 34).Radius(8).Center().Label(label).Tooltip(label).Background(bg).HoverBackground(p.SurfaceContainerHigh).Children(func() {
		ui.Icon(c, icon).Size(18, 18).TextColor(fg)
	})
}

func (a *App) renderNavRail(c *ui.Context, p Palette, useGlass, vibrant bool, activeCount int, totalSpeed uint64) {
	width := desktopWidth(c)
	narrow := width < 100
	_, h := c.Size()
	cfg := a.store.Settings()
	rail := ui.Column(c).Width(width).Shrink(0).FillHeight().Padding(20, 12).Gap(6)
	bg := p.SurfaceContainer
	if vibrant && useGlass {
		bg.A = 220
	}
	rail.Background(bg)
	rail.Children(func() {
		isNewYear := a.activeSeasonalSkinLocked(cfg) == SeasonalSkinNewYear
		ui.Row(c).FillWidth().Padding(0, 6, 20, 6).Gap(10).AlignItems(ui.Center).Children(func() {
			RenderAppMark(c, ResolveMobileScheme(cfg, p.Dark), 36)
			if !narrow {
				ui.Text(c, "云取").Bold().FontSize(20).TextColor(p.OnSurface)
				if isNewYear {
					ui.Box(c).Padding(2, 7).Radius(999).Background(p.PrimaryContainer).Children(func() {
						ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, svgFestiveLantern).Size(12, 12).TextColor(p.Primary)
							ui.Text(c, "新春").FontSize(11).Bold().TextColor(p.OnPrimaryContainer)
						})
					})
				} else {
					ui.Text(c, "YunGet").FontSize(14).TextColor(p.OnSurfaceVariant)
				}
			}
		})
		nav := func(key string, icon *ui.SVG, title, hint string, chosen bool, badge string) bool {
			fg, bg := navRailMutedForeground(p, vibrant), ui.Transparent
			if chosen {
				fg, bg = p.OnPrimaryContainer, p.PrimaryContainer
			}
			button := ui.ButtonBase(c.Key(key)).FillWidth().Height(43).Radius(9).Background(bg).HoverBackground(p.SurfaceContainerHighest).Tooltip(hint).Label(title)
			if narrow {
				button.Center()
			} else {
				button.Padding(0, 13)
			}
			return button.Children(func() {
				r := ui.Row(c).Height(43).Gap(12).AlignItems(ui.Center)
				if !narrow {
					r.FillWidth()
				}
				r.Children(func() {
					ui.Icon(c, icon).Size(20, 20).TextColor(fg)
					if narrow {
						return
					}
					t := ui.Text(c, title).FontSize(15).TextColor(fg)
					if chosen {
						t.Bold()
					}
					if badge != "" {
						ui.Box(c).Grow(1)
						if badge == "Ctrl+K" {
							ui.Text(c, badge).FontSize(11).TextColor(p.OnSurfaceVariant)
						} else {
							ui.Box(c).Height(20).MinWidth(22).Padding(0, 7).Radius(10).Background(p.Primary).Center().Children(func() {
								ui.Text(c, badge).FontSize(12).Bold().TextColor(p.OnPrimary)
							})
						}
					}
				})
				if narrow && badge != "" && badge != "Ctrl+K" {
					if len([]rune(badge)) <= 2 {
						ui.Box(c).Absolute().Top(5).Right(6).Padding(1, 5).Radius(8).Background(p.Primary).Center().Children(func() {
							ui.Text(c, badge).FontSize(10).Bold().TextColor(p.OnPrimary)
						})
					} else {
						ui.Box(c).Absolute().Top(8).Right(10).Size(7, 7).Radius(4).Background(p.Primary)
					}
				}
			}).Clicked()
		}
		for _, tab := range []struct {
			id   int
			icon *ui.SVG
			name string
		}{
			{TabResolve, IconLink, "链接解析"}, {TabDrive, IconCloud, "我的网盘"}, {TabDownload, IconDownload, "下载管理"}, {TabSettings, IconSettings, "设置"},
		} {
			badge := ""
			if tab.id == TabDownload && activeCount > 0 {
				badge = fmt.Sprint(activeCount)
			}
			if tab.id == TabSettings && a.hasUnreadUpdateLocked(cfg) {
				badge = "更新"
			}
			if nav(fmt.Sprintf("rail-%d", tab.id), tab.icon, tab.name, fmt.Sprintf("%s  Ctrl+%d", tab.name, tab.id+1), tab.id == a.currentTab, badge) {
				a.currentTab = tab.id
			}
		}
		if h >= 610 {
			ui.Box(c).Height(7)
			HDivider(c, p)
			ui.Box(c).Height(7)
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
		if !narrow && h >= 640 {
			speedBg := p.Surface
			if p.Dark {
				speedBg = p.SurfaceContainerLow
			}
			ui.Column(c).FillWidth().Padding(14).Gap(7).Radius(12).Background(speedBg).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, IconDownload).Size(15, 15).TextColor(p.Primary)
					ui.Text(c, "下载速度").FontSize(13).TextColor(p.OnSurfaceVariant)
				})
				ui.Text(c, FormatSpeed(totalSpeed)).FontSize(20).Bold().TextColor(p.OnSurface)
				a.drawThroughput(c, p)
			})
		}
		label := "全速下载"
		if cfg.QuickThrottleActive {
			label = fmt.Sprintf("限速 %g MB/s", cfg.QuickThrottleMB)
		} else if cfg.SpeedLimitMBPerSec > 0 {
			label = fmt.Sprintf("限速 %g MB/s", cfg.SpeedLimitMBPerSec)
		}
		if nav("rail-throttle", deskGauge, label, "切换快捷限速", cfg.QuickThrottleActive, "") {
			a.toggleQuickThrottleLocked()
		}
		if nav("rail-cmdk", deskCommand, "命令面板", "打开命令面板  Ctrl+K", false, "Ctrl+K") {
			a.openCommandPaletteLocked()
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
