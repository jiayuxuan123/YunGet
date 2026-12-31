package uiapp

import (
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
	// 抗锯齿矢量烟花绽放 SVG（用于 68px 沉浸式头图，避免软渲染斜线锯齿）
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
	svgHeroFireworkCoral = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 96 96" fill="none">
<g stroke="#FFB894" stroke-width="2" stroke-linecap="round">
<line x1="48" y1="48" x2="48" y2="12"/><line x1="48" y1="48" x2="48" y2="84"/>
<line x1="48" y1="48" x2="12" y2="48"/><line x1="48" y1="48" x2="84" y2="48"/>
<line x1="48" y1="48" x2="22" y2="22"/><line x1="48" y1="48" x2="74" y2="74"/>
<line x1="48" y1="48" x2="74" y2="22"/><line x1="48" y1="48" x2="22" y2="74"/>
</g>
<g stroke="#FFE8A8" stroke-width="1.3" stroke-linecap="round" opacity="0.85">
<line x1="48" y1="48" x2="62" y2="17"/><line x1="48" y1="48" x2="79" y2="34"/>
<line x1="48" y1="48" x2="79" y2="62"/><line x1="48" y1="48" x2="62" y2="79"/>
<line x1="48" y1="48" x2="34" y2="79"/><line x1="48" y1="48" x2="17" y2="62"/>
<line x1="48" y1="48" x2="17" y2="34"/><line x1="48" y1="48" x2="34" y2="17"/>
</g>
<g fill="#FFF2CE">
<circle cx="48" cy="8" r="2.2"/><circle cx="48" cy="88" r="2.2"/><circle cx="8" cy="48" r="2.2"/><circle cx="88" cy="48" r="2.2"/>
<circle cx="19" cy="19" r="2.1"/><circle cx="77" cy="77" r="2.1"/><circle cx="77" cy="19" r="2.1"/><circle cx="19" cy="77" r="2.1"/>
<circle cx="48" cy="48" r="2.6" fill="#FFFFFF"/>
</g>
<circle cx="48" cy="48" r="18" fill="#FFC58F" opacity="0.16"/>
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
	svgHeroConfetti    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 220 68" fill="none">
<path d="M18 52C38 22 56 58 78 28" stroke="#FFE6A3" stroke-width="1.6" stroke-linecap="round" opacity="0.42"/>
<path d="M132 14C152 40 168 18 192 48" stroke="#FFC499" stroke-width="1.5" stroke-linecap="round" opacity="0.38"/>
<rect x="34" y="14" width="7" height="3" rx="1.5" fill="#FFE6A3" opacity="0.72" transform="rotate(-24 34 14)"/>
<rect x="88" y="48" width="8" height="3" rx="1.5" fill="#FFB990" opacity="0.65" transform="rotate(18 88 48)"/>
<rect x="148" y="46" width="7" height="3" rx="1.5" fill="#FFF2CE" opacity="0.68" transform="rotate(-32 148 46)"/>
<rect x="196" y="18" width="6" height="3" rx="1.5" fill="#FFE6A3" opacity="0.68" transform="rotate(26 196 18)"/>
<circle cx="52" cy="18" r="2.2" fill="#FFF6DB" opacity="0.72"/>
<circle cx="114" cy="16" r="1.8" fill="#FFE59E" opacity="0.7"/>
<circle cx="170" cy="52" r="2.4" fill="#FFF4D2" opacity="0.68"/>
<circle cx="24" cy="40" r="1.6" fill="#FFD2A1" opacity="0.62"/>
</svg>`))
)

// NewYearDayFestiveLightTokens 「朝日绯霞 · 晨曦鎏金」2027 元旦限定浅色色板（彻底脱离日常默认蓝，轻快喜庆）。
var NewYearDayFestiveLightTokens = YunUIPaletteTokens{
	Canvas:        YunUIRGB{252, 249, 244}, // #FCF9F4 清透晨曦象牙白
	Surface:       YunUIRGB{245, 239, 228}, // #F5EFE4 温润香槟暖侧栏
	SurfaceRaised: YunUIRGB{255, 255, 255}, // #FFFFFF 纯白卡片
	SurfaceSubtle: YunUIRGB{236, 226, 210}, // #ECE2D2 选中/悬停暖金底
	Ink:           YunUIRGB{38, 25, 20},    // #261914 暖深墨
	InkSecondary:  YunUIRGB{107, 88, 76},   // #6B584C
	InkMuted:      YunUIRGB{140, 119, 104}, // #8C7768
	Border:        YunUIRGB{234, 224, 206}, // #EAE0CE 淡香槟金细边
	BorderStrong:  YunUIRGB{216, 197, 166}, // #D8C5A6
	Accent:        YunUIRGB{217, 78, 52},   // #D94E34 朝日珊瑚绯
	AccentHover:   YunUIRGB{194, 64, 40},   // #C24028
	AccentSoft:    YunUIRGB{255, 241, 220}, // #FFF1DC 香槟暖金胶囊
	OnAccent:      YunUIRGB{255, 255, 255},
	Secondary:     YunUIRGB{198, 139, 44}, // #C68B2C 晨曦香槟金
	Ok:            YunUIRGB{30, 122, 80},  // #1E7A50
	Warn:          YunUIRGB{198, 139, 44}, // #C68B2C 晨曦香槟金
	Risk:          YunUIRGB{201, 54, 43},  // #C9362B
}

// NewYearDayFestiveDarkTokens 「跨年夜空 · 星耀流金」2027 元旦限定深色色板（深靛星空分层，拒绝纯黑糊斑）。
var NewYearDayFestiveDarkTokens = YunUIPaletteTokens{
	Canvas:        YunUIRGB{17, 21, 36},    // #111524 午夜礼花夜空靛蓝
	Surface:       YunUIRGB{24, 30, 51},    // #181E33 抬升侧栏
	SurfaceRaised: YunUIRGB{30, 38, 64},    // #1E2640 清晰分层卡片
	SurfaceSubtle: YunUIRGB{40, 51, 84},    // #283354 选中胶囊
	Ink:           YunUIRGB{246, 243, 236}, // #F6F3EC 暖星光白
	InkSecondary:  YunUIRGB{184, 193, 217}, // #B8C1D9
	InkMuted:      YunUIRGB{133, 146, 176}, // #8592B0
	Border:        YunUIRGB{42, 53, 84},    // #2A3554
	BorderStrong:  YunUIRGB{63, 78, 120},   // #3F4E78
	Accent:        YunUIRGB{234, 184, 84},  // #EAB854 璀璨香槟鎏金
	AccentHover:   YunUIRGB{244, 200, 108}, // #F4C86C
	AccentSoft:    YunUIRGB{47, 41, 32},    // #2F2920
	OnAccent:      YunUIRGB{29, 21, 7},     // #1D1507 高对比深墨字
	Secondary:     YunUIRGB{242, 125, 102}, // #F27D66 礼花暖绯点缀
	Ok:            YunUIRGB{76, 195, 138},  // #4CC38A
	Warn:          YunUIRGB{244, 200, 108}, // #F4C86C
	Risk:          YunUIRGB{255, 138, 128}, // #FF8A80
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

// renderFestiveHeaderBanner 渲染 68px 沉浸式全矢量贺岁顶栏（元旦烟花晨曦 / 春节宫灯祥云），双端同水准且支持一键退出。
func (a *App) renderFestiveHeaderBanner(c *ui.Context, p Palette, cfg store.Settings, skin string) {
	if !isAnySeasonalFestive(skin) {
		return
	}
	isNewYearDay := skin == SeasonalSkinNewYearDay
	badgeText := a.seasonalBadgeTextLocked(cfg, skin)
	if badgeText == "" {
		if isNewYearDay {
			badgeText = "2027 元旦"
		} else {
			badgeText = "岁启新春"
		}
	}

	var gradFrom, gradTo, goldTrim ui.Color
	var headline, subtitle, watermark string
	var leadIcon *ui.SVG
	if isNewYearDay {
		headline = "辞旧迎新 · 2027 元旦快乐"
		subtitle = "新年第一缕晨光已至 · 愿每一次高速传输皆全速抵达"
		watermark = "2027"
		leadIcon = svgFestiveFirework
		if p.Dark {
			gradFrom = ui.RGB(21, 34, 78)  // #15224E 跨年星空靛蓝
			gradTo = ui.RGB(75, 46, 82)    // #4B2E52 暮霞星云紫红
			goldTrim = ui.RGB(234, 184, 84) // #EAB854
		} else {
			gradFrom = ui.RGB(200, 63, 48) // #C83F30 朝日珊瑚绯
			gradTo = ui.RGB(226, 139, 52)  // #E28B34 晨曦鎏金
			goldTrim = ui.RGB(245, 208, 126) // #F5D07E
		}
	} else {
		headline = "岁启丁未 · 新春大吉"
		subtitle = "云取春节限定主题 · 祝你新岁万事顺遂、传输如风"
		watermark = "新春"
		leadIcon = svgFestiveLantern
		if p.Dark {
			gradFrom = ui.RGB(76, 18, 16)
			gradTo = ui.RGB(138, 37, 29)
			goldTrim = ui.RGB(214, 168, 86)
		} else {
			gradFrom = ui.RGB(181, 41, 36)
			gradTo = ui.RGB(222, 90, 55)
			goldTrim = ui.RGB(235, 199, 120)
		}
	}

	banner := ui.Box(c.Key("festive-hero-banner")).FillWidth().Height(68).Clip().
		LinearGradient(gradFrom, gradTo, 102)

	banner.Draw(func(pt *ui.Painter, r ui.Rect) {
		// 仅绘制极其克制的底层柔光与底部 2px 鎏金收口细边（避免硬边大圆与斜线锯齿）
		pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, ui.RGBA(255, 240, 200, 0.22), 0)
		pt.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 2, W: r.W, H: 2}, ui.RGBA(goldTrim.R, goldTrim.G, goldTrim.B, 0.86), 0)
	})

	banner.Children(func() {
		// 大号低透明度艺术年份水印（独立错位留白，绝不压住烟花或宫灯）
		ui.Box(c).Absolute().Right(392).Bottom(-8).Children(func() {
			ui.Text(c, watermark).FontSize(50).Bold().TextColor(ui.RGBA(255, 242, 202, 0.14))
		})

		if isNewYearDay {
			goldGlow := ui.RGB(255, 232, 164)
			coralGlow := ui.RGB(255, 206, 158)
			sparkGlow := ui.RGB(255, 244, 206)
			// 彩带曲线与金箔粒子层
			ui.Box(c).Absolute().Right(120).Top(0).Children(func() {
				ui.Icon(c, svgHeroConfetti).Size(220, 68).TextColor(ui.RGBA(255, 238, 186, 0.72))
			})
			// 三簇高清抗锯齿矢量烟花绽放（暖金/星白/珊瑚发光）
			ui.Box(c).Absolute().Right(260).Top(-14).Children(func() {
				ui.Icon(c, svgHeroFireworkLarge).Size(84, 84).TextColor(goldGlow)
			})
			ui.Box(c).Absolute().Right(146).Top(12).Children(func() {
				ui.Icon(c, svgHeroFireworkCoral).Size(60, 60).TextColor(coralGlow)
			})
			ui.Box(c).Absolute().Right(348).Top(4).Children(func() {
				ui.Icon(c, svgHeroFireworkLarge).Size(34, 34).TextColor(sparkGlow)
			})
			// 精致四芒星芒
			ui.Box(c).Absolute().Right(224).Top(8).Children(func() {
				ui.Icon(c, svgHeroSparkleGold).Size(13, 13).TextColor(sparkGlow)
			})
			ui.Box(c).Absolute().Right(114).Top(40).Children(func() {
				ui.Icon(c, svgHeroSparkleGold).Size(11, 11).TextColor(goldGlow)
			})
		} else {
			// 春节：高清鎏金宫灯挂件 + 四芒星芒
			lanternGold := ui.RGB(255, 224, 140)
			lanternWarm := ui.RGB(255, 206, 118)
			sparkGlow := ui.RGB(255, 242, 196)
			ui.Box(c).Absolute().Right(218).Top(0).Children(func() {
				ui.Icon(c, svgHeroLanternGold).Size(46, 58).TextColor(lanternGold)
			})
			ui.Box(c).Absolute().Right(158).Top(4).Children(func() {
				ui.Icon(c, svgHeroLanternGold).Size(34, 44).TextColor(lanternWarm)
			})
			ui.Box(c).Absolute().Right(300).Top(14).Children(func() {
				ui.Icon(c, svgHeroSparkleGold).Size(14, 14).TextColor(sparkGlow)
			})
			ui.Box(c).Absolute().Right(270).Top(44).Children(func() {
				ui.Icon(c, svgHeroSparkleGold).Size(10, 10).TextColor(lanternGold)
			})
			ui.Box(c).Absolute().Right(130).Top(16).Children(func() {
				ui.Icon(c, svgHeroSparkleGold).Size(12, 12).TextColor(sparkGlow)
			})
		}

		ui.Row(c).Fill().Padding(0, 20).Gap(12).AlignItems(ui.Center).Children(func() {
			// 左侧磨砂圆盘矢量主图标
			ui.Box(c).Size(36, 36).Radius(18).
				Background(ui.RGBA(255, 244, 216, 0.16)).
				Border(1, ui.RGBA(goldTrim.R, goldTrim.G, goldTrim.B, 0.58)).
				Center().Children(func() {
				ui.Icon(c, leadIcon).Size(19, 19).TextColor(ui.RGB(255, 234, 172))
			})

			// 主标题 + 贺岁胶囊 + 暖心副文案
			ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Padding(1.5, 8).Gap(4).Radius(999).
						Background(ui.RGBA(24, 12, 8, 0.24)).
						Border(1, ui.RGBA(goldTrim.R, goldTrim.G, goldTrim.B, 0.78)).
						AlignItems(ui.Center).Children(func() {
						ui.Icon(c, svgFestiveSparkle).Size(10, 10).TextColor(ui.RGB(255, 230, 162))
						ui.Text(c, badgeText).FontSize(10).Bold().TextColor(ui.RGB(255, 234, 176))
					})
					ui.Text(c, headline).FontSize(15).Bold().TextColor(ui.RGB(255, 253, 247)).MaxLines(1)
				})
				ui.Text(c, subtitle).FontSize(11.5).TextColor(ui.RGBA(255, 246, 228, 0.88)).MaxLines(1)
			})

			// 右侧一键退出胶囊按钮（零压力切回常规皮肤）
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

// renderFestiveHeaderRibbon 保留旧名兼容调用方，直接转发至沉浸式头图。
func (a *App) renderFestiveHeaderRibbon(c *ui.Context, p Palette, skin string) {
	a.renderFestiveHeaderBanner(c, p, a.store.Settings(), skin)
}
