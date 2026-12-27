package uiapp

import (
	"time"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

// SeasonalSkin 静默预埋的节日限定装扮。
// 非春节时间窗且无远端开关时恒为空串，对日常用户零露出。
const (
	SeasonalSkinNone    = ""
	SeasonalSkinNewYear = "newyear_2027"
)

// 矢量宫灯、祥云与金箔星点 SVG（零位图体积、任意 DPI 清晰锐利）
var (
	svgFestiveLantern = navIcon(`<path d="M12 2v2"/><rect x="9" y="4" width="6" height="2" rx="1"/><ellipse cx="12" cy="11.5" rx="6" ry="5.5"/><path d="M12 6v11M9.5 6.8c-1.2 2.4-1.2 7 0 9.4M14.5 6.8c1.2 2.4 1.2 7 0 9.4"/><rect x="9.5" y="17" width="5" height="1.8" rx="0.9"/><path d="M12 19v3M10.5 19l-.8 2.4M13.5 19l.8 2.4"/>`)
	svgFestiveCloud   = navIcon(`<path d="M3 16c1.8-3 4.2-3 6-1.2 1.6-3.2 5.4-3.8 7.5-1.2 1.4-1 3.2-.6 4.5 1.4"/>`)
	svgFestiveSparkle = navIcon(`<path d="M12 3l1.8 6.2L20 11l-6.2 1.8L12 19l-1.8-6.2L4 11l6.2-1.8Z"/>`)
)

// NewYearFestiveLightTokens 「故宫朱砂 + 鎏金宣纸」浅色色板（正文干净暖宣白，拒绝血红刺眼）。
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

// NewYearFestiveDarkTokens 「玄金漆黑 + 宫灯暖朱」深色色板。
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

// isNewYearWindowActive 判断当前北京时间是否处于 2027 丁未年春节窗口（2027-01-25 ~ 2027-02-24）。
func isNewYearWindowActive(now time.Time) bool {
	loc := time.FixedZone("CST", 8*3600)
	t := now.In(loc)
	ymd := t.Year()*10000 + int(t.Month())*100 + t.Day()
	return ymd >= 20270125 && ymd <= 20270224
}

func (a *App) activeSeasonalSkinLocked(cfg store.Settings) string {
	if a.seasonalPreviewOverride != "" {
		return a.seasonalPreviewOverride
	}
	if a.seasonalOptOut || cfg.UIStyle == "classic" {
		return SeasonalSkinNone
	}
	if isNewYearWindowActive(time.Now()) {
		return SeasonalSkinNewYear
	}
	return SeasonalSkinNone
}

// renderFestiveHeaderRibbon 仅渲染一条 3px 丝绸朱砂鎏金顶部饰线，不占工作区空间、不塞啰嗦文案。
func (a *App) renderFestiveHeaderRibbon(c *ui.Context, p Palette) {
	borderGold := ui.RGB(235, 199, 120)
	if p.Dark {
		borderGold = ui.RGB(196, 150, 74)
	}
	ui.Box(c).FillWidth().Height(3).Background(borderGold)
}
