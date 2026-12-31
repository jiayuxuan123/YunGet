package uiapp

import (
	"math"
	"strings"
	"time"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

// SeasonalSkin 静默预埋的节日限定装扮。
// 非节日时间窗且无远端开关时恒为空串，对日常用户零露出。
const (
	SeasonalSkinNone       = ""
	SeasonalSkinNewYearDay = "newyear_day_2027"
	SeasonalSkinNewYear    = "newyear_2027"
)

// 矢量宫灯、祥云、绽放烟花与金箔星芒 SVG（零位图体积、任意 DPI 清晰锐利）
var (
	svgFestiveLantern  = navIcon(`<path d="M12 2v2"/><rect x="9" y="4" width="6" height="2" rx="1"/><ellipse cx="12" cy="11.5" rx="6" ry="5.5"/><path d="M12 6v11M9.5 6.8c-1.2 2.4-1.2 7 0 9.4M14.5 6.8c1.2 2.4 1.2 7 0 9.4"/><rect x="9.5" y="17" width="5" height="1.8" rx="0.9"/><path d="M12 19v3M10.5 19l-.8 2.4M13.5 19l.8 2.4"/>`)
	svgFestiveCloud    = navIcon(`<path d="M3 16c1.8-3 4.2-3 6-1.2 1.6-3.2 5.4-3.8 7.5-1.2 1.4-1 3.2-.6 4.5 1.4"/>`)
	svgFestiveSparkle  = navIcon(`<path d="M12 3l1.8 6.2L20 11l-6.2 1.8L12 19l-1.8-6.2L4 11l6.2-1.8Z"/>`)
	svgFestiveFirework = navIcon(`<path d="M12 2v4M12 18v4M2 12h4M18 12h4M4.9 4.9l2.9 2.9M16.2 16.2l2.9 2.9M19.1 4.9l-2.9 2.9M7.8 16.2l-2.9 2.9"/><circle cx="12" cy="12" r="2.2" fill="currentColor" stroke="none"/>`)
	// 抗锯齿矢量烟花绽放 SVG（用于紧凑元旦顶栏，避免软渲染斜线锯齿）
	svgHeroFireworkLarge = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 120" fill="none">
<g stroke="#FFE59E" stroke-width="2.2" stroke-linecap="round">
<line x1="60" y1="60" x2="60" y2="12"/><line x1="60" y1="60" x2="60" y2="108"/>
<line x1="60" y1="60" x2="12" y2="60"/><line x1="60" y1="60" x2="108" y2="60"/>
<line x1="60" y1="60" x2="26" y2="26"/><line x1="60" y1="60" x2="94" y2="94"/>
<line x1="60" y1="60" x2="94" y2="26"/><line x1="60" y1="60" x2="26" y2="94"/>
</g>
<g stroke="#FFF6D6" stroke-width="1.5" stroke-linecap="round" opacity="0.88">
<line x1="60" y1="42" x2="60" y2="24"/><line x1="72.7" y1="47.3" x2="85.5" y2="34.5"/>
<line x1="60" y1="60" x2="78" y2="21"/><line x1="60" y1="60" x2="99" y2="42"/>
<line x1="60" y1="60" x2="99" y2="78"/><line x1="60" y1="60" x2="78" y2="99"/>
<line x1="60" y1="60" x2="42" y2="99"/><line x1="60" y1="60" x2="21" y2="78"/>
<line x1="60" y1="60" x2="21" y2="42"/><line x1="60" y1="60" x2="42" y2="21"/>
</g>
<g fill="#FFF9E6">
<circle cx="60" cy="8" r="2.8"/><circle cx="60" cy="112" r="2.8"/><circle cx="8" cy="60" r="2.8"/><circle cx="112" cy="60" r="2.8"/>
<circle cx="22" cy="22" r="2.6"/><circle cx="98" cy="98" r="2.6"/><circle cx="98" cy="22" r="2.6"/><circle cx="22" cy="98" r="2.6"/>
<circle cx="80" cy="16" r="2"/><circle cx="104" cy="40" r="2"/><circle cx="104" cy="80" r="2"/><circle cx="80" cy="104" r="2"/>
<circle cx="40" cy="104" r="2"/><circle cx="16" cy="80" r="2"/><circle cx="16" cy="40" r="2"/><circle cx="40" cy="16" r="2"/>
<circle cx="60" cy="60" r="5" fill="#FFE8A6" opacity="0.5"/>
<circle cx="60" cy="60" r="2.6" fill="#FFFFFF"/>
</g>
<circle cx="60" cy="60" r="24" fill="#FFE59E" opacity="0.14"/>
</svg>`))
	svgHeroLanternGold = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 80" fill="none">
<line x1="32" y1="0" x2="32" y2="12" stroke="#F5D07E" stroke-width="2.2" stroke-linecap="round"/>
<rect x="21" y="11" width="22" height="5" rx="2.5" fill="#F5D07E"/>
<ellipse cx="32" cy="34" rx="19" ry="18" fill="#D93B2B"/>
<ellipse cx="32" cy="34" rx="12" ry="17" fill="#F58246" opacity="0.38"/>
<ellipse cx="32" cy="34" rx="19" ry="18" stroke="#F5D07E" stroke-width="1.8"/>
<ellipse cx="32" cy="34" rx="8.5" ry="18" stroke="#F5D07E" stroke-width="1.2" opacity="0.8"/>
<line x1="32" y1="16" x2="32" y2="52" stroke="#F5D07E" stroke-width="1.2" opacity="0.7"/>
<rect x="21" y="50" width="22" height="5" rx="2.5" fill="#F5D07E"/>
<line x1="32" y1="55" x2="32" y2="75" stroke="#F5D07E" stroke-width="2.2" stroke-linecap="round"/>
<line x1="27" y1="55" x2="24" y2="71" stroke="#FFE59E" stroke-width="1.5" stroke-linecap="round"/>
<line x1="37" y1="55" x2="40" y2="71" stroke="#FFE59E" stroke-width="1.5" stroke-linecap="round"/>
</svg>`))
	svgHeroSparkleGold = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none"><path d="M12 1.5l2.3 8.2L22.5 12l-8.2 2.3L12 22.5l-2.3-8.2L1.5 12l8.2-2.3Z" fill="#FFF1C2" opacity="0.92"/></svg>`))
)

// NewYearDayFestiveLightTokens 冬夜港湾。
var NewYearDayFestiveLightTokens = YunUIPaletteTokens{
	Canvas:        YunUIRGB{243, 246, 247},
	Surface:       YunUIRGB{233, 240, 242},
	SurfaceRaised: YunUIRGB{255, 255, 255},
	SurfaceSubtle: YunUIRGB{220, 233, 235},
	Ink:           YunUIRGB{19, 46, 54},
	InkSecondary:  YunUIRGB{70, 95, 103},
	InkMuted:      YunUIRGB{96, 117, 126},
	Border:        YunUIRGB{213, 225, 228},
	BorderStrong:  YunUIRGB{178, 199, 206},
	Accent:        YunUIRGB{23, 97, 122},
	AccentHover:   YunUIRGB{16, 75, 96},
	AccentSoft:    YunUIRGB{217, 237, 242},
	OnAccent:      YunUIRGB{255, 255, 255},
	Secondary:     YunUIRGB{119, 88, 44},
	Ok:            YunUIRGB{30, 122, 80},
	Warn:          YunUIRGB{198, 139, 44},
	Risk:          YunUIRGB{201, 54, 43},
}

// NewYearDayFestiveDarkTokens 冬夜港湾。
var NewYearDayFestiveDarkTokens = YunUIPaletteTokens{
	Canvas:        YunUIRGB{12, 25, 31},
	Surface:       YunUIRGB{18, 36, 44},
	SurfaceRaised: YunUIRGB{24, 46, 55},
	SurfaceSubtle: YunUIRGB{33, 61, 71},
	Ink:           YunUIRGB{233, 244, 246},
	InkSecondary:  YunUIRGB{180, 201, 206},
	InkMuted:      YunUIRGB{144, 166, 172},
	Border:        YunUIRGB{43, 67, 77},
	BorderStrong:  YunUIRGB{64, 95, 105},
	Accent:        YunUIRGB{144, 207, 222},
	AccentHover:   YunUIRGB{177, 226, 236},
	AccentSoft:    YunUIRGB{32, 69, 83},
	OnAccent:      YunUIRGB{8, 38, 49},
	Secondary:     YunUIRGB{239, 197, 139},
	Ok:            YunUIRGB{76, 195, 138},
	Warn:          YunUIRGB{244, 200, 108},
	Risk:          YunUIRGB{255, 138, 128},
}

// NewYearFestiveLightTokens 「故宫朱砂 + 鎏金宣纸」春节浅色色板（正文干净暖宣白，拒绝血红刺眼）。
var NewYearFestiveLightTokens = YunUIPaletteTokens{
	Canvas:        YunUIRGB{250, 247, 242}, // #FAF7F2 暖宣纸白
	Surface:       YunUIRGB{243, 236, 226}, // #F3ECE2 温润米白容器
	SurfaceRaised: YunUIRGB{255, 255, 255}, // #FFFFFF 纯白卡片
	SurfaceSubtle: YunUIRGB{235, 224, 209}, // #EBE0D1 悬停次级底
	Ink:           YunUIRGB{35, 24, 20},    // #231814 暖深墨
	InkSecondary:  YunUIRGB{102, 83, 73},   // #665349 暖褐副文
	InkMuted:      YunUIRGB{128, 108, 96},  // #806C60
	Border:        YunUIRGB{237, 226, 210}, // #EDE2D2 香槟金细边
	BorderStrong:  YunUIRGB{217, 197, 172}, // #D9C5AC
	Accent:        YunUIRGB{201, 54, 43},   // #C9362B 故宫朱砂
	AccentHover:   YunUIRGB{174, 43, 34},   // #AE2B22
	AccentSoft:    YunUIRGB{252, 239, 224}, // #FCEFE0 暖杏金胶囊（非淡粉）
	OnAccent:      YunUIRGB{255, 255, 255},
	Ok:            YunUIRGB{31, 111, 71},
	Warn:          YunUIRGB{197, 143, 50},  // #C58F32 香槟鎏金
	Risk:          YunUIRGB{179, 38, 30},
}

// NewYearFestiveDarkTokens 「玄金漆黑 + 宫灯暖朱」春节深色色板。
var NewYearFestiveDarkTokens = YunUIPaletteTokens{
	Canvas:        YunUIRGB{17, 14, 13},    // #110E0D 漆墨玄黑
	Surface:       YunUIRGB{30, 25, 23},    // #1E1917 暖炭侧栏
	SurfaceRaised: YunUIRGB{26, 22, 21},    // #1A1615 抬升卡片
	SurfaceSubtle: YunUIRGB{43, 34, 30},    // #2B221E
	Ink:           YunUIRGB{248, 241, 232}, // #F8F1E8 暖象牙白
	InkSecondary:  YunUIRGB{197, 179, 164}, // #C5B3A4
	InkMuted:      YunUIRGB{162, 142, 128}, // #A28E80
	Border:        YunUIRGB{50, 40, 35},    // #322823 暗古铜细边
	BorderStrong:  YunUIRGB{74, 59, 51},    // #4A3B33
	Accent:        YunUIRGB{232, 104, 83},  // #E86853 宫灯暖朱
	AccentHover:   YunUIRGB{242, 125, 104}, // #F27D68
	AccentSoft:    YunUIRGB{45, 32, 26},    // #2D201A 暖漆暗金胶囊
	OnAccent:      YunUIRGB{38, 10, 7},
	Ok:            YunUIRGB{90, 180, 126},
	Warn:          YunUIRGB{233, 192, 107}, // #E9C06B 鎏金
	Risk:          YunUIRGB{255, 138, 128},
}

func cstYmd(now time.Time) int {
	loc := time.FixedZone("CST", 8*3600)
	t := now.In(loc)
	return t.Year()*10000 + int(t.Month())*100 + t.Day()
}

// isNewYearDayWindowActive 判断当前北京时间是否处于 2027 元旦窗口（2026-12-31 ~ 2027-01-03）。
func isNewYearDayWindowActive(now time.Time) bool {
	ymd := cstYmd(now)
	return ymd >= 20261231 && ymd <= 20270103
}

// isNewYearWindowActive 判断当前北京时间是否处于 2027 丁未年春节窗口（2027-01-25 ~ 2027-02-24）。
func isNewYearWindowActive(now time.Time) bool {
	ymd := cstYmd(now)
	return ymd >= 20270125 && ymd <= 20270224
}

func (a *App) activeSeasonalSkinLocked(cfg store.Settings) string {
	if a.seasonalPreviewOverride != "" {
		return a.seasonalPreviewOverride
	}
	if a.seasonalOptOut || cfg.SeasonalSkinDisabled || cfg.UIStyle == "classic" {
		return SeasonalSkinNone
	}
	now := time.Now()
	if !cfg.RemoteConfigDisabled && a.remoteConfig != nil {
		fs := a.remoteConfig.FestiveSkin
		switch strings.ToLower(strings.TrimSpace(fs.Mode)) {
		case "force_off":
			return SeasonalSkinNone
		case "force_newyear_day":
			return SeasonalSkinNewYearDay
		case "force_newyear":
			return SeasonalSkinNewYear
		case "auto":
			if fs.StartYmd > 0 && fs.EndYmd > 0 {
				ymd := cstYmd(now)
				if ymd >= fs.StartYmd && ymd <= fs.EndYmd {
					return SeasonalSkinNewYearDay
				}
			}
		}
	}
	if isNewYearDayWindowActive(now) {
		return SeasonalSkinNewYearDay
	}
	if isNewYearWindowActive(now) {
		return SeasonalSkinNewYear
	}
	return SeasonalSkinNone
}

func (a *App) seasonalBadgeTextLocked(cfg store.Settings, skin string) string {
	if !isAnySeasonalFestive(skin) {
		return ""
	}
	if !cfg.RemoteConfigDisabled && a.remoteConfig != nil && !a.remoteConfig.KillSwitch {
		if custom := strings.TrimSpace(a.remoteConfig.FestiveSkin.BadgeText); custom != "" {
			return custom
		}
	}
	switch skin {
	case SeasonalSkinNewYearDay:
		return "2027 元旦"
	case SeasonalSkinNewYear:
		return "新春"
	default:
		return ""
	}
}

func (a *App) setSeasonalEnabledLocked(enabled bool) {
	a.seasonalPreviewOverride = ""
	a.seasonalOptOut = !enabled
	if err := a.store.UpdateSettings(func(s *store.Settings) { s.SeasonalSkinDisabled = !enabled }); err != nil {
		a.setToastLocked("节日装扮偏好保存失败")
	} else if !enabled {
		a.setToastLocked("已切换回常规主题，可在设置中恢复节日装扮")
	}
}

func isAnySeasonalFestive(skin string) bool {
	return skin == SeasonalSkinNewYearDay || skin == SeasonalSkinNewYear
}

// Use the existing frame cadence. No background animation timer when idle.
func drawHarborLights(c *ui.Context, motion int) {
	phase := 0.0
	if motion != 2 {
		phase = float64(time.Now().UnixMilli()%6400) * 2 * math.Pi / 6400
	}
	sky := ui.Box(c).Grow(1).MinWidth(0).Height(46).Clip()
	sky.Draw(func(pt *ui.Painter, r ui.Rect) {
		if r.W < 64 {
			return
		}
		for i := 0; i < 24; i++ {
			x := float32((i*37+7)%101) / 101
			y := float32((i*i*13+3*i+7)%41) + 2
			alpha := float32(0.32 + 0.20*math.Sin(phase+float64(i)))
			pt.Fill(ui.Rect{X: r.X + x*r.W, Y: r.Y + y, W: 1.6, H: 1.6}, ui.RGBA(219, 240, 247, alpha), 0.8)
		}
	})
	sky.Children(func() {
		ui.Box(c).Absolute().Right(8).Top(7).Children(func() {
			ui.Icon(c, svgHeroFireworkLarge).Size(32, 32).TextColor(ui.RGB(251, 216, 150))
		})
		ui.Box(c).Absolute().Right(53).Top(17).Children(func() {
			ui.Icon(c, svgHeroSparkleGold).Size(10, 10).TextColor(ui.RGB(205, 238, 245))
		})
	})
}

func (a *App) renderFestiveHeaderBanner(c *ui.Context, p Palette, cfg store.Settings, skin string) {
	if !isAnySeasonalFestive(skin) {
		return
	}
	jan := skin == SeasonalSkinNewYearDay
	from, to := ui.RGB(181, 41, 36), ui.RGB(176, 54, 29)
	height := float32(56)
	if p.Dark {
		from, to = ui.RGB(76, 18, 16), ui.RGB(138, 37, 29)
	}
	if jan {
		height = 48
		from, to = ui.RGB(17, 46, 66), ui.RGB(38, 89, 102)
		if p.Dark {
			from, to = ui.RGB(8, 25, 34), ui.RGB(27, 66, 80)
		}
	}
	badge := a.seasonalBadgeTextLocked(cfg, skin)
	if label := []rune(badge); len(label) > 12 {
		badge = string(label[:11]) + "…"
	}
	banner := ui.Box(c.Key("festive-hero-banner")).FillWidth().Height(height).Clip().
		LinearGradient(from, to, 102)
	banner.Children(func() {
		ui.Row(c).Fill().Padding(0, 16).Gap(10).AlignItems(ui.Center).Children(func() {
			if jan {
				ui.Text(c, badge).FontSize(15).Bold().TextColor(ui.RGB(250, 250, 246)).MaxLines(1)
				drawHarborLights(c, cfg.MotionLevel)
			} else {
				ui.Icon(c, svgHeroLanternGold).Size(34, 46).TextColor(ui.RGB(255, 224, 140))
				ui.Text(c, badge).FontSize(16).Bold().TextColor(ui.RGB(255, 234, 185)).MaxLines(1)
				ui.Box(c).Grow(1).MinWidth(0).Height(54).Clip().Children(func() {
					ui.Box(c).Absolute().Right(12).Top(0).Children(func() {
						ui.Icon(c, svgHeroLanternGold).Size(38, 50).TextColor(ui.RGB(255, 220, 140))
					})
					ui.Box(c).Absolute().Right(60).Top(0).Children(func() {
						ui.Icon(c, svgHeroLanternGold).Size(24, 32).TextColor(ui.RGB(255, 202, 110))
					})
				})
			}
			if ui.ButtonBase(c.Key("festive-optout-btn")).Height(28).Padding(0, 12).Radius(999).
				Background(ui.RGBA(20, 14, 10, 0.24)).
				HoverBackground(ui.RGBA(20, 14, 10, 0.38)).
				Border(1, ui.RGBA(255, 240, 200, 0.48)).
				PressScale(0.97).Label("常规皮肤").Children(func() {
				ui.Text(c, "常规皮肤").FontSize(11.5).Bold().TextColor(ui.RGB(255, 248, 232))
			}).Clicked() {
				a.setSeasonalEnabledLocked(false)
			}
		})
	})
}

func (a *App) renderFestiveHeaderRibbon(c *ui.Context, p Palette, skin string) {
	a.renderFestiveHeaderBanner(c, p, a.store.Settings(), skin)
}
