// YunUI 0.7.0 multi-theme palette registry, Theme Spec v2 engine, WCAG contrast checker,
// smart palette generator & cross-platform workbench layout IR for YunGet Desktop.
package uiapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

// YunUIRGB represents an 8-bit sRGB color.
type YunUIRGB struct {
	R, G, B uint8
}

func (c YunUIRGB) isZero() bool {
	return c.R == 0 && c.G == 0 && c.B == 0
}

// YunUIPaletteTokens holds semantic colors shared across YunUI, Android, and Windows.
type YunUIPaletteTokens struct {
	Canvas        YunUIRGB
	Surface       YunUIRGB
	SurfaceRaised YunUIRGB
	SurfaceSubtle YunUIRGB
	Ink           YunUIRGB
	InkSecondary  YunUIRGB
	InkMuted      YunUIRGB
	Border        YunUIRGB
	BorderStrong  YunUIRGB
	Accent        YunUIRGB
	AccentHover   YunUIRGB
	AccentSoft    YunUIRGB
	OnAccent      YunUIRGB
	Secondary     YunUIRGB
	Ok            YunUIRGB
	Warn          YunUIRGB
	Risk          YunUIRGB
	RiskSoft      YunUIRGB
}

func (t YunUIPaletteTokens) EffectiveSecondary() YunUIRGB {
	if !t.Secondary.isZero() {
		return t.Secondary
	}
	return t.InkSecondary
}

func (t YunUIPaletteTokens) EffectiveRiskSoft(dark bool) YunUIRGB {
	if !t.RiskSoft.isZero() {
		return t.RiskSoft
	}
	if dark {
		return mixYunUIRGB(t.Canvas, t.Risk, 0.22)
	}
	return mixYunUIRGB(YunUIRGB{255, 255, 255}, t.Risk, 0.12)
}

// YunUIStyleTokens controls real desktop geometry, chrome, progress, nav rail & density.
type YunUIStyleTokens struct {
	CardRadius    float32 `json:"cardRadius"`
	ButtonRadius  float32 `json:"buttonRadius"`
	BorderWidth   float32 `json:"borderWidth"`
	CardStyle     string  `json:"cardStyle"`     // "elevated" | "outlined" | "flat" | "tonal"
	ProgressStyle string  `json:"progressStyle"` // "wave" | "linear" | "segmented"
	NavStyle      string  `json:"navStyle"`      // "pill" | "indicator" | "minimal"
	FontScale     float32 `json:"fontScale"`     // 0.85..1.25
	SpacingScale  float32 `json:"spacingScale"`  // 0.85..1.20
}

// YunUILayoutNode is the cross-platform RenderIR node for custom workbench home layouts.
type YunUILayoutNode struct {
	Key      string            `json:"key"`
	Kind     string            `json:"kind"` // "card" | "heading" | "text" | "button_row" | "button" | "metric" | "progress" | "divider"
	Props    map[string]any    `json:"props,omitempty"`
	Children []YunUILayoutNode `json:"children,omitempty"`
}

type YunUIThemePreset struct {
	Version       int
	ID            string
	Name          string
	Badge         string
	Description   string
	Light         YunUIPaletteTokens
	Dark          YunUIPaletteTokens
	HasStyle      bool
	Style         YunUIStyleTokens
	HasHomeLayout bool
	HomeLayout    []YunUILayoutNode
}

const (
	YunUIDefaultThemeID = "yunget-3"
	YunUICustomThemeID  = "custom"

	CardStyleElevated = "elevated"
	CardStyleOutlined = "outlined"
	CardStyleFlat     = "flat"
	CardStyleTonal    = "tonal"

	ProgressStyleWave      = "wave"
	ProgressStyleLinear    = "linear"
	ProgressStyleSegmented = "segmented"

	NavStylePill      = "pill"
	NavStyleIndicator = "indicator"
	NavStyleMinimal   = "minimal"

	MoodNeutral      = "neutral"
	MoodTinted       = "tinted"
	MoodHighContrast = "high_contrast"
	MoodWarm         = "warm"
)

func DefaultYunUIStyleTokens() YunUIStyleTokens {
	return YunUIStyleTokens{
		CardRadius:    6,
		ButtonRadius:  4,
		BorderWidth:   1.0,
		CardStyle:     CardStyleOutlined,
		ProgressStyle: ProgressStyleLinear,
		NavStyle:      NavStyleIndicator,
		FontScale:     1.0,
		SpacingScale:  1.0,
	}
}

func NormalizeYunUIStyleTokens(s YunUIStyleTokens) YunUIStyleTokens {
	def := DefaultYunUIStyleTokens()
	if s.CardRadius < 0 {
		s.CardRadius = 0
	} else if s.CardRadius > 24 {
		s.CardRadius = 24
	}
	if s.ButtonRadius < 0 {
		s.ButtonRadius = 0
	} else if s.ButtonRadius > 20 {
		s.ButtonRadius = 20
	}
	if s.BorderWidth < 0 {
		s.BorderWidth = 0
	} else if s.BorderWidth > 2.5 {
		s.BorderWidth = 2.0
	}
	switch s.CardStyle {
	case CardStyleElevated, CardStyleOutlined, CardStyleFlat, CardStyleTonal:
	default:
		s.CardStyle = def.CardStyle
	}
	switch s.ProgressStyle {
	case ProgressStyleWave, ProgressStyleLinear, ProgressStyleSegmented:
	default:
		s.ProgressStyle = def.ProgressStyle
	}
	switch s.NavStyle {
	case NavStylePill, NavStyleIndicator, NavStyleMinimal:
	default:
		s.NavStyle = def.NavStyle
	}
	if s.FontScale <= 0 {
		s.FontScale = def.FontScale
	} else if s.FontScale < 0.85 {
		s.FontScale = 0.85
	} else if s.FontScale > 1.25 {
		s.FontScale = 1.25
	}
	if s.SpacingScale <= 0 {
		s.SpacingScale = def.SpacingScale
	} else if s.SpacingScale < 0.80 {
		s.SpacingScale = 0.80
	} else if s.SpacingScale > 1.20 {
		s.SpacingScale = 1.20
	}
	return s
}

var YunUILightTokens = YunUIPaletteTokens{
	Canvas:        YunUIRGB{249, 249, 249}, // #F9F9F9 WinUI 3 LayerFillColorDefault Alt
	Surface:       YunUIRGB{243, 243, 243}, // #F3F3F3 WinUI 3 Mica base
	SurfaceRaised: YunUIRGB{255, 255, 255}, // #FFFFFF WinUI 3 CardBackgroundFillColorDefault
	SurfaceSubtle: YunUIRGB{237, 237, 237}, // #EDEDED WinUI 3 SubtleFillColorSecondary
	Ink:           YunUIRGB{27, 27, 27},    // #1B1B1B TextFillColorPrimary
	InkSecondary:  YunUIRGB{92, 92, 92},    // #5C5C5C TextFillColorSecondary
	InkMuted:      YunUIRGB{118, 118, 118}, // #767676 TextFillColorTertiary
	Border:        YunUIRGB{229, 229, 229}, // #E5E5E5 ControlStrokeColorDefault
	BorderStrong:  YunUIRGB{204, 204, 204}, // #CCCCCC ControlStrokeColorSecondary
	Accent:        YunUIRGB{0, 103, 192},   // #0067C0 AccentFillColorDefault
	AccentHover:   YunUIRGB{0, 86, 163},    // #0056A3
	AccentSoft:    YunUIRGB{235, 243, 252}, // #EBF3FC
	OnAccent:      YunUIRGB{255, 255, 255},
	Secondary:     YunUIRGB{92, 92, 92},
	Ok:            YunUIRGB{15, 123, 66},
	Warn:          YunUIRGB{157, 93, 0},
	Risk:          YunUIRGB{196, 43, 28},
	RiskSoft:      YunUIRGB{253, 238, 236},
}

var YunUIDarkTokens = YunUIPaletteTokens{
	Canvas:        YunUIRGB{32, 32, 32},    // #202020 WinUI 3 Dark Mica base
	Surface:       YunUIRGB{28, 28, 28},    // #1C1C1C WinUI 3 Dark rail/sidebar
	SurfaceRaised: YunUIRGB{43, 43, 43},    // #2B2B2B (~#0DFFFFFF over #202020)
	SurfaceSubtle: YunUIRGB{56, 56, 56},    // #383838 (~#18FFFFFF over #202020)
	Ink:           YunUIRGB{243, 243, 243}, // #F3F3F3 TextFillColorPrimary
	InkSecondary:  YunUIRGB{181, 181, 181}, // #B5B5B5 TextFillColorSecondary
	InkMuted:      YunUIRGB{146, 146, 146}, // #929292 TextFillColorTertiary
	Border:        YunUIRGB{56, 56, 56},    // #383838 ControlStrokeColorSecondary
	BorderStrong:  YunUIRGB{74, 74, 74},    // #4A4A4A ControlStrongStrokeColorDefault
	Accent:        YunUIRGB{96, 205, 255},  // #60CDFF AccentFillColorDefault
	AccentHover:   YunUIRGB{128, 216, 255}, // #80D8FF
	AccentSoft:    YunUIRGB{30, 50, 69},    // #1E3245
	OnAccent:      YunUIRGB{0, 24, 41},     // #001829
	Secondary:     YunUIRGB{181, 181, 181},
	Ok:            YunUIRGB{108, 203, 145},
	Warn:          YunUIRGB{252, 225, 114},
	Risk:          YunUIRGB{255, 153, 164},
	RiskSoft:      YunUIRGB{56, 30, 32},
}

var YunUIThemePresets = []YunUIThemePreset{
	{
		Version:     2,
		ID:          "yunget-3",
		Name:        "YunUI 蓝",
		Badge:       "默认",
		Description: "YunUI 0.7.0 官方默认主题：云蓝主色、冷灰底色与高对比文字。",
		Light:       YunUILightTokens,
		Dark:        YunUIDarkTokens,
		Style:       DefaultYunUIStyleTokens(),
	},
	{
		Version:     2,
		ID:          "yunget-neutral",
		Name:        "极净中性",
		Badge:       "中性",
		Description: "纯中性浅灰白与深炭黑底色，高通透亮蓝强调。",
		Light: YunUIPaletteTokens{
			Canvas: YunUIRGB{245, 246, 248}, Surface: YunUIRGB{237, 239, 243}, SurfaceRaised: YunUIRGB{255, 255, 255},
			SurfaceSubtle: YunUIRGB{227, 230, 236}, Ink: YunUIRGB{17, 19, 24}, InkSecondary: YunUIRGB{80, 86, 98},
			InkMuted: YunUIRGB{102, 109, 123}, Border: YunUIRGB{228, 231, 236}, BorderStrong: YunUIRGB{200, 205, 214},
			Accent: YunUIRGB{22, 104, 232}, AccentHover: YunUIRGB{17, 87, 204}, AccentSoft: YunUIRGB{229, 240, 255},
			OnAccent: YunUIRGB{255, 255, 255}, Secondary: YunUIRGB{80, 86, 98},
			Ok: YunUIRGB{21, 122, 79}, Warn: YunUIRGB{154, 96, 0}, Risk: YunUIRGB{198, 40, 40}, RiskSoft: YunUIRGB{253, 236, 236},
		},
		Dark: YunUIPaletteTokens{
			Canvas: YunUIRGB{11, 12, 14}, Surface: YunUIRGB{30, 33, 40}, SurfaceRaised: YunUIRGB{22, 24, 29},
			SurfaceSubtle: YunUIRGB{39, 43, 52}, Ink: YunUIRGB{243, 245, 248}, InkSecondary: YunUIRGB{164, 171, 184},
			InkMuted: YunUIRGB{138, 146, 160}, Border: YunUIRGB{38, 42, 51}, BorderStrong: YunUIRGB{62, 68, 82},
			Accent: YunUIRGB{88, 150, 255}, AccentHover: YunUIRGB{116, 169, 255}, AccentSoft: YunUIRGB{27, 45, 79},
			OnAccent: YunUIRGB{7, 22, 51}, Secondary: YunUIRGB{164, 171, 184},
			Ok: YunUIRGB{76, 195, 138}, Warn: YunUIRGB{229, 169, 60}, Risk: YunUIRGB{240, 113, 120}, RiskSoft: YunUIRGB{48, 22, 26},
		},
		Style: DefaultYunUIStyleTokens(),
	},
	{
		Version:     2,
		ID:          "yunget-blue",
		Name:        "官网蓝",
		Badge:       "官网",
		Description: "纯白画布、克制边框与深海蓝主色。",
		Light: YunUIPaletteTokens{
			Canvas: YunUIRGB{255, 255, 255}, Surface: YunUIRGB{247, 247, 247}, SurfaceRaised: YunUIRGB{255, 255, 255},
			SurfaceSubtle: YunUIRGB{239, 239, 239}, Ink: YunUIRGB{23, 23, 23}, InkSecondary: YunUIRGB{82, 82, 82},
			InkMuted: YunUIRGB{89, 89, 89}, Border: YunUIRGB{229, 229, 229}, BorderStrong: YunUIRGB{212, 212, 212},
			Accent: YunUIRGB{29, 78, 137}, AccentHover: YunUIRGB{21, 60, 107}, AccentSoft: YunUIRGB{232, 239, 247},
			OnAccent: YunUIRGB{255, 255, 255}, Secondary: YunUIRGB{82, 82, 82},
			Ok: YunUIRGB{22, 101, 52}, Warn: YunUIRGB{154, 85, 12}, Risk: YunUIRGB{180, 35, 24}, RiskSoft: YunUIRGB{254, 236, 235},
		},
		Dark: YunUIPaletteTokens{
			Canvas: YunUIRGB{18, 18, 18}, Surface: YunUIRGB{24, 24, 24}, SurfaceRaised: YunUIRGB{28, 28, 28},
			SurfaceSubtle: YunUIRGB{37, 37, 37}, Ink: YunUIRGB{237, 237, 237}, InkSecondary: YunUIRGB{163, 163, 163},
			InkMuted: YunUIRGB{148, 148, 148}, Border: YunUIRGB{40, 40, 40}, BorderStrong: YunUIRGB{56, 56, 56},
			Accent: YunUIRGB{122, 170, 224}, AccentHover: YunUIRGB{158, 192, 234}, AccentSoft: YunUIRGB{26, 39, 54},
			OnAccent: YunUIRGB{13, 25, 41}, Secondary: YunUIRGB{163, 163, 163},
			Ok: YunUIRGB{101, 200, 138}, Warn: YunUIRGB{224, 167, 66}, Risk: YunUIRGB{240, 138, 128}, RiskSoft: YunUIRGB{48, 24, 22},
		},
		Style: DefaultYunUIStyleTokens(),
	},
	{
		Version:     2,
		ID:          "rune-obsidian",
		Name:        "Rune 曜石",
		Badge:       "紧凑",
		Description: "炭灰分层、锐利轮廓与琥珀高亮。",
		Light: YunUIPaletteTokens{
			Canvas: YunUIRGB{250, 250, 250}, Surface: YunUIRGB{242, 242, 243}, SurfaceRaised: YunUIRGB{255, 255, 255},
			SurfaceSubtle: YunUIRGB{232, 232, 234}, Ink: YunUIRGB{24, 24, 27}, InkSecondary: YunUIRGB{82, 82, 91},
			InkMuted: YunUIRGB{106, 106, 114}, Border: YunUIRGB{226, 226, 229}, BorderStrong: YunUIRGB{203, 203, 209},
			Accent: YunUIRGB{183, 76, 18}, AccentHover: YunUIRGB{159, 67, 15}, AccentSoft: YunUIRGB{251, 238, 229},
			OnAccent: YunUIRGB{255, 255, 255}, Secondary: YunUIRGB{82, 82, 91},
			Ok: YunUIRGB{18, 119, 57}, Warn: YunUIRGB{161, 98, 7}, Risk: YunUIRGB{190, 18, 60}, RiskSoft: YunUIRGB{255, 228, 234},
		},
		Dark: YunUIPaletteTokens{
			Canvas: YunUIRGB{15, 15, 17}, Surface: YunUIRGB{22, 22, 24}, SurfaceRaised: YunUIRGB{28, 28, 31},
			SurfaceSubtle: YunUIRGB{41, 50, 67}, Ink: YunUIRGB{236, 236, 239}, InkSecondary: YunUIRGB{161, 161, 170},
			InkMuted: YunUIRGB{138, 138, 147}, Border: YunUIRGB{39, 39, 44}, BorderStrong: YunUIRGB{57, 57, 65},
			Accent: YunUIRGB{235, 139, 82}, AccentHover: YunUIRGB{243, 164, 116}, AccentSoft: YunUIRGB{46, 30, 21},
			OnAccent: YunUIRGB{24, 13, 6}, Secondary: YunUIRGB{161, 161, 170},
			Ok: YunUIRGB{74, 222, 128}, Warn: YunUIRGB{250, 204, 21}, Risk: YunUIRGB{251, 113, 133}, RiskSoft: YunUIRGB{52, 20, 28},
		},
		Style: DefaultYunUIStyleTokens(),
	},
	{
		Version:     2,
		ID:          "editorial-ink",
		Name:        "墨白编辑",
		Badge:       "极简",
		Description: "高对比纯中性墨白，让位给任务数据。",
		Light: YunUIPaletteTokens{
			Canvas: YunUIRGB{255, 255, 255}, Surface: YunUIRGB{245, 245, 244}, SurfaceRaised: YunUIRGB{255, 255, 255},
			SurfaceSubtle: YunUIRGB{231, 229, 228}, Ink: YunUIRGB{12, 10, 9}, InkSecondary: YunUIRGB{68, 64, 60},
			InkMuted: YunUIRGB{87, 83, 78}, Border: YunUIRGB{229, 227, 223}, BorderStrong: YunUIRGB{199, 196, 190},
			Accent: YunUIRGB{28, 25, 23}, AccentHover: YunUIRGB{54, 50, 46}, AccentSoft: YunUIRGB{236, 234, 231},
			OnAccent: YunUIRGB{250, 250, 249}, Secondary: YunUIRGB{68, 64, 60},
			Ok: YunUIRGB{22, 101, 52}, Warn: YunUIRGB{146, 64, 14}, Risk: YunUIRGB{153, 27, 27}, RiskSoft: YunUIRGB{254, 235, 235},
		},
		Dark: YunUIPaletteTokens{
			Canvas: YunUIRGB{16, 16, 15}, Surface: YunUIRGB{23, 23, 21}, SurfaceRaised: YunUIRGB{31, 31, 28},
			SurfaceSubtle: YunUIRGB{42, 42, 38}, Ink: YunUIRGB{245, 245, 243}, InkSecondary: YunUIRGB{168, 162, 158},
			InkMuted: YunUIRGB{143, 137, 132}, Border: YunUIRGB{41, 41, 36}, BorderStrong: YunUIRGB{61, 60, 54},
			Accent: YunUIRGB{245, 245, 243}, AccentHover: YunUIRGB{226, 225, 220}, AccentSoft: YunUIRGB{43, 43, 38},
			OnAccent: YunUIRGB{16, 16, 15}, Secondary: YunUIRGB{168, 162, 158},
			Ok: YunUIRGB{110, 231, 183}, Warn: YunUIRGB{252, 211, 77}, Risk: YunUIRGB{252, 165, 165}, RiskSoft: YunUIRGB{50, 24, 24},
		},
		Style: DefaultYunUIStyleTokens(),
	},
	{
		Version:     2,
		ID:          "yunget-paper",
		Name:        "导视暖纸绿",
		Badge:       "暖色",
		Description: "暖纸基底与森林路线绿。",
		Light: YunUIPaletteTokens{
			Canvas: YunUIRGB{244, 240, 230}, Surface: YunUIRGB{233, 226, 211}, SurfaceRaised: YunUIRGB{250, 247, 239},
			SurfaceSubtle: YunUIRGB{226, 218, 201}, Ink: YunUIRGB{23, 32, 28}, InkSecondary: YunUIRGB{52, 67, 59},
			InkMuted: YunUIRGB{78, 93, 85}, Border: YunUIRGB{199, 194, 179}, BorderStrong: YunUIRGB{167, 161, 144},
			Accent: YunUIRGB{36, 116, 90}, AccentHover: YunUIRGB{24, 82, 62}, AccentSoft: YunUIRGB{207, 227, 216},
			OnAccent: YunUIRGB{250, 247, 239}, Secondary: YunUIRGB{52, 67, 59},
			Ok: YunUIRGB{24, 82, 62}, Warn: YunUIRGB{143, 98, 0}, Risk: YunUIRGB{181, 59, 30}, RiskSoft: YunUIRGB{250, 232, 226},
		},
		Dark: YunUIPaletteTokens{
			Canvas: YunUIRGB{18, 24, 21}, Surface: YunUIRGB{25, 33, 29}, SurfaceRaised: YunUIRGB{32, 42, 37},
			SurfaceSubtle: YunUIRGB{41, 53, 47}, Ink: YunUIRGB{239, 234, 224}, InkSecondary: YunUIRGB{183, 193, 186},
			InkMuted: YunUIRGB{153, 165, 158}, Border: YunUIRGB{45, 58, 51}, BorderStrong: YunUIRGB{63, 81, 72},
			Accent: YunUIRGB{108, 192, 158}, AccentHover: YunUIRGB{138, 208, 179}, AccentSoft: YunUIRGB{25, 53, 41},
			OnAccent: YunUIRGB{13, 26, 20}, Secondary: YunUIRGB{183, 193, 186},
			Ok: YunUIRGB{108, 192, 158}, Warn: YunUIRGB{241, 200, 75}, Risk: YunUIRGB{240, 130, 97}, RiskSoft: YunUIRGB{49, 27, 21},
		},
		Style: DefaultYunUIStyleTokens(),
	},
}

func FindYunUIThemePreset(id string) YunUIThemePreset {
	for _, p := range YunUIThemePresets {
		if p.ID == id {
			return p
		}
	}
	return YunUIThemePresets[0]
}

func parseHexRGBStrict(raw string) (YunUIRGB, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) == 8 {
		s = s[2:]
	}
	if len(s) != 6 {
		return YunUIRGB{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return YunUIRGB{}, false
	}
	return YunUIRGB{R: uint8(v >> 16), G: uint8((v >> 8) & 0xFF), B: uint8(v & 0xFF)}, true
}

func parseHexRGB(raw string, fallback YunUIRGB) YunUIRGB {
	if c, ok := parseHexRGBStrict(raw); ok {
		return c
	}
	return fallback
}

func formatHexRGB(c YunUIRGB) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func mixYunUIRGB(a, b YunUIRGB, t float64) YunUIRGB {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return YunUIRGB{
		R: clampByte(float64(a.R)*(1-t) + float64(b.R)*t),
		G: clampByte(float64(a.G)*(1-t) + float64(b.G)*t),
		B: clampByte(float64(a.B)*(1-t) + float64(b.B)*t),
	}
}

func rgbToHSL(c YunUIRGB) (h, s, l float64) {
	r := float64(c.R) / 255.0
	g := float64(c.G) / 255.0
	b := float64(c.B) / 255.0
	mx := math.Max(r, math.Max(g, b))
	mn := math.Min(r, math.Min(g, b))
	l = (mx + mn) / 2.0
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	if l > 0.5 {
		s = d / (2.0 - mx - mn)
	} else {
		s = d / (mx + mn)
	}
	switch mx {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	case b:
		h = (r-g)/d + 4
	}
	h *= 60
	return h, s, l
}

func hslToRGB(h, s, l float64) YunUIRGB {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	if s < 0 {
		s = 0
	}
	if s > 1 {
		s = 1
	}
	if l < 0 {
		l = 0
	}
	if l > 1 {
		l = 1
	}
	if s == 0 {
		v := clampByte(l * 255)
		return YunUIRGB{v, v, v}
	}
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	hk := h / 360.0
	hue2rgb := func(t float64) float64 {
		if t < 0 {
			t += 1
		}
		if t > 1 {
			t -= 1
		}
		switch {
		case t < 1.0/6.0:
			return p + (q-p)*6*t
		case t < 1.0/2.0:
			return q
		case t < 2.0/3.0:
			return p + (q-p)*(2.0/3.0-t)*6
		default:
			return p
		}
	}
	return YunUIRGB{
		R: clampByte(hue2rgb(hk+1.0/3.0) * 255),
		G: clampByte(hue2rgb(hk) * 255),
		B: clampByte(hue2rgb(hk-1.0/3.0) * 255),
	}
}

// RelativeLuminance computes WCAG 2.1 sRGB relative luminance in [0, 1].
func RelativeLuminance(c YunUIRGB) float64 {
	lin := func(u uint8) float64 {
		v := float64(u) / 255.0
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// ContrastRatio returns WCAG 2.1 contrast ratio in [1, 21].
func ContrastRatio(fg, bg YunUIRGB) float64 {
	l1 := RelativeLuminance(fg)
	l2 := RelativeLuminance(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func bestOnColor(bg YunUIRGB) YunUIRGB {
	white := YunUIRGB{255, 255, 255}
	dark := YunUIRGB{14, 18, 28}
	if ContrastRatio(white, bg) >= ContrastRatio(dark, bg) {
		return white
	}
	return dark
}

func adjustColorForContrast(fg, bg YunUIRGB, target float64, preferDarken bool) YunUIRGB {
	if ContrastRatio(fg, bg) >= target {
		return fg
	}
	h, s, l := rgbToHSL(fg)
	step := 0.025
	if preferDarken {
		step = -0.025
	}
	cur := fg
	for i := 0; i < 40; i++ {
		l += step
		if l < 0.03 {
			l = 0.03
		}
		if l > 0.97 {
			l = 0.97
		}
		cur = hslToRGB(h, s, l)
		if ContrastRatio(cur, bg) >= target {
			return cur
		}
		if l == 0.03 || l == 0.97 {
			break
		}
	}
	return cur
}

// AutoFixPaletteContrast adjusts ink, secondary text, accent/onAccent and status colors to satisfy WCAG readability.
func AutoFixPaletteContrast(p YunUIPaletteTokens, dark bool) YunUIPaletteTokens {
	// 1. Primary ink vs raised surface & canvas (target >= 7.0)
	p.Ink = adjustColorForContrast(p.Ink, p.SurfaceRaised, 7.0, !dark)
	if ContrastRatio(p.Ink, p.Canvas) < 6.0 {
		p.Ink = adjustColorForContrast(p.Ink, p.Canvas, 6.0, !dark)
	}
	// 2. Secondary & muted ink
	p.InkSecondary = adjustColorForContrast(p.InkSecondary, p.SurfaceRaised, 4.6, !dark)
	p.InkMuted = adjustColorForContrast(p.InkMuted, p.SurfaceRaised, 3.3, !dark)
	// 3. Accent vs surface (for icons/links/borders)
	p.Accent = adjustColorForContrast(p.Accent, p.SurfaceRaised, 3.2, !dark)
	// 4. OnAccent vs Accent (>= 4.6)
	if ContrastRatio(p.OnAccent, p.Accent) < 4.6 {
		cand := bestOnColor(p.Accent)
		if ContrastRatio(cand, p.Accent) >= 4.6 {
			p.OnAccent = cand
		} else {
			// Shift accent slightly to guarantee 4.6+ against chosen OnAccent
			preferDarkenAccent := cand.R > 128
			p.Accent = adjustColorForContrast(p.Accent, cand, 4.7, preferDarkenAccent)
			p.OnAccent = cand
		}
	}
	// Keep AccentHover aligned
	h, s, l := rgbToHSL(p.Accent)
	if dark {
		p.AccentHover = hslToRGB(h, s, math.Min(0.88, l+0.07))
	} else {
		p.AccentHover = hslToRGB(h, s, math.Max(0.14, l-0.07))
	}
	// 5. Status colors readability
	p.Ok = adjustColorForContrast(p.Ok, p.SurfaceRaised, 4.5, !dark)
	p.Warn = adjustColorForContrast(p.Warn, p.SurfaceRaised, 4.5, !dark)
	p.Risk = adjustColorForContrast(p.Risk, p.SurfaceRaised, 4.5, !dark)
	return p
}

// GenerateSmartYunUIPalettes derives balanced Light & Dark 16+2 token palettes from an accent seed & mood.
// mood: "neutral" | "tinted" | "high_contrast" | "warm"
func GenerateSmartYunUIPalettes(accent YunUIRGB, mood string) (light YunUIPaletteTokens, dark YunUIPaletteTokens) {
	h, s, l := rgbToHSL(accent)
	if s < 0.08 {
		s = 0.08
	}

	lightAccent := hslToRGB(h, math.Min(0.90, s), math.Min(0.46, math.Max(0.28, l)))
	darkAccent := hslToRGB(h, math.Min(0.85, math.Max(0.42, s*0.92)), math.Max(0.64, math.Min(0.76, l+0.20)))

	switch mood {
	case MoodTinted:
		light = YunUIPaletteTokens{
			Canvas:        hslToRGB(h, 0.24, 0.965),
			Surface:       hslToRGB(h, 0.24, 0.928),
			SurfaceRaised: hslToRGB(h, 0.28, 0.992),
			SurfaceSubtle: hslToRGB(h, 0.24, 0.885),
			Ink:           hslToRGB(h, 0.30, 0.12),
			InkSecondary:  hslToRGB(h, 0.18, 0.34),
			InkMuted:      hslToRGB(h, 0.14, 0.44),
			Border:        hslToRGB(h, 0.22, 0.85),
			BorderStrong:  hslToRGB(h, 0.22, 0.74),
			Accent:        lightAccent,
			AccentHover:   hslToRGB(h, math.Min(0.92, s), math.Max(0.18, l-0.07)),
			AccentSoft:    hslToRGB(h, 0.45, 0.92),
			OnAccent:      bestOnColor(lightAccent),
			Secondary:     hslToRGB(h, 0.20, 0.38),
			Ok:            YunUIRGB{25, 118, 72},
			Warn:          YunUIRGB{150, 96, 8},
			Risk:          YunUIRGB{186, 36, 36},
			RiskSoft:      YunUIRGB{253, 235, 235},
		}
		dark = YunUIPaletteTokens{
			Canvas:        hslToRGB(h, 0.28, 0.085),
			Surface:       hslToRGB(h, 0.28, 0.125),
			SurfaceRaised: hslToRGB(h, 0.26, 0.155),
			SurfaceSubtle: hslToRGB(h, 0.24, 0.21),
			Ink:           hslToRGB(h, 0.14, 0.94),
			InkSecondary:  hslToRGB(h, 0.16, 0.72),
			InkMuted:      hslToRGB(h, 0.14, 0.58),
			Border:        hslToRGB(h, 0.22, 0.24),
			BorderStrong:  hslToRGB(h, 0.22, 0.34),
			Accent:        darkAccent,
			AccentHover:   hslToRGB(h, math.Min(0.90, s), 0.78),
			AccentSoft:    hslToRGB(h, 0.36, 0.20),
			OnAccent:      bestOnColor(darkAccent),
			Secondary:     hslToRGB(h, 0.18, 0.68),
			Ok:            YunUIRGB{88, 196, 136},
			Warn:          YunUIRGB{230, 174, 72},
			Risk:          YunUIRGB{242, 118, 118},
			RiskSoft:      YunUIRGB{52, 23, 26},
		}
	case MoodHighContrast:
		lightAccent = hslToRGB(h, math.Min(0.95, math.Max(0.55, s)), 0.36)
		darkAccent = hslToRGB(h, math.Min(0.95, math.Max(0.60, s)), 0.72)
		light = YunUIPaletteTokens{
			Canvas:        YunUIRGB{255, 255, 255},
			Surface:       YunUIRGB{244, 245, 248},
			SurfaceRaised: YunUIRGB{255, 255, 255},
			SurfaceSubtle: YunUIRGB{232, 235, 241},
			Ink:           YunUIRGB{8, 10, 14},
			InkSecondary:  YunUIRGB{42, 48, 60},
			InkMuted:      YunUIRGB{66, 74, 88},
			Border:        YunUIRGB{186, 193, 206},
			BorderStrong:  YunUIRGB{128, 138, 156},
			Accent:        lightAccent,
			AccentHover:   hslToRGB(h, 0.90, 0.28),
			AccentSoft:    hslToRGB(h, 0.55, 0.92),
			OnAccent:      YunUIRGB{255, 255, 255},
			Secondary:     YunUIRGB{42, 48, 60},
			Ok:            YunUIRGB{14, 106, 56},
			Warn:          YunUIRGB{138, 82, 0},
			Risk:          YunUIRGB{174, 18, 24},
			RiskSoft:      YunUIRGB{255, 232, 232},
		}
		dark = YunUIPaletteTokens{
			Canvas:        YunUIRGB{4, 5, 8},
			Surface:       YunUIRGB{16, 18, 24},
			SurfaceRaised: YunUIRGB{22, 25, 33},
			SurfaceSubtle: YunUIRGB{34, 39, 50},
			Ink:           YunUIRGB{255, 255, 255},
			InkSecondary:  YunUIRGB{206, 212, 224},
			InkMuted:      YunUIRGB{172, 180, 196},
			Border:        YunUIRGB{72, 80, 98},
			BorderStrong:  YunUIRGB{112, 122, 144},
			Accent:        darkAccent,
			AccentHover:   hslToRGB(h, 0.90, 0.80),
			AccentSoft:    hslToRGB(h, 0.45, 0.22),
			OnAccent:      YunUIRGB{6, 10, 18},
			Secondary:     YunUIRGB{206, 212, 224},
			Ok:            YunUIRGB{102, 228, 152},
			Warn:          YunUIRGB{252, 202, 74},
			Risk:          YunUIRGB{255, 134, 134},
			RiskSoft:      YunUIRGB{64, 20, 24},
		}
	case MoodWarm:
		light = YunUIPaletteTokens{
			Canvas:        YunUIRGB{248, 244, 236},
			Surface:       YunUIRGB{240, 233, 221},
			SurfaceRaised: YunUIRGB{253, 251, 246},
			SurfaceSubtle: YunUIRGB{231, 223, 208},
			Ink:           YunUIRGB{32, 27, 22},
			InkSecondary:  YunUIRGB{88, 78, 67},
			InkMuted:      YunUIRGB{114, 103, 91},
			Border:        YunUIRGB{218, 209, 194},
			BorderStrong:  YunUIRGB{186, 175, 158},
			Accent:        lightAccent,
			AccentHover:   hslToRGB(h, math.Min(0.90, s), math.Max(0.20, l-0.07)),
			AccentSoft:    mixYunUIRGB(YunUIRGB{248, 244, 236}, lightAccent, 0.14),
			OnAccent:      bestOnColor(lightAccent),
			Secondary:     YunUIRGB{92, 82, 71},
			Ok:            YunUIRGB{32, 114, 72},
			Warn:          YunUIRGB{154, 98, 10},
			Risk:          YunUIRGB{182, 46, 32},
			RiskSoft:      YunUIRGB{251, 234, 228},
		}
		dark = YunUIPaletteTokens{
			Canvas:        YunUIRGB{20, 18, 16},
			Surface:       YunUIRGB{29, 26, 23},
			SurfaceRaised: YunUIRGB{36, 32, 28},
			SurfaceSubtle: YunUIRGB{48, 43, 38},
			Ink:           YunUIRGB{244, 238, 229},
			InkSecondary:  YunUIRGB{186, 177, 164},
			InkMuted:      YunUIRGB{152, 143, 130},
			Border:        YunUIRGB{58, 52, 46},
			BorderStrong:  YunUIRGB{82, 74, 65},
			Accent:        darkAccent,
			AccentHover:   hslToRGB(h, math.Min(0.85, s), 0.78),
			AccentSoft:    mixYunUIRGB(YunUIRGB{29, 26, 23}, darkAccent, 0.18),
			OnAccent:      bestOnColor(darkAccent),
			Secondary:     YunUIRGB{186, 177, 164},
			Ok:            YunUIRGB{96, 196, 142},
			Warn:          YunUIRGB{236, 184, 82},
			Risk:          YunUIRGB{242, 128, 112},
			RiskSoft:      YunUIRGB{54, 28, 22},
		}
	default: // MoodNeutral
		light = YunUIPaletteTokens{
			Canvas:        YunUIRGB{246, 247, 250},
			Surface:       YunUIRGB{238, 240, 245},
			SurfaceRaised: YunUIRGB{255, 255, 255},
			SurfaceSubtle: YunUIRGB{228, 231, 238},
			Ink:           YunUIRGB{18, 22, 31},
			InkSecondary:  YunUIRGB{76, 84, 99},
			InkMuted:      YunUIRGB{98, 106, 122},
			Border:        YunUIRGB{224, 228, 236},
			BorderStrong:  YunUIRGB{198, 204, 216},
			Accent:        lightAccent,
			AccentHover:   hslToRGB(h, math.Min(0.92, s), math.Max(0.20, l-0.07)),
			AccentSoft:    mixYunUIRGB(YunUIRGB{255, 255, 255}, lightAccent, 0.12),
			OnAccent:      bestOnColor(lightAccent),
			Secondary:     YunUIRGB{82, 90, 106},
			Ok:            YunUIRGB{24, 118, 74},
			Warn:          YunUIRGB{148, 94, 0},
			Risk:          YunUIRGB{184, 34, 34},
			RiskSoft:      YunUIRGB{253, 236, 236},
		}
		dark = YunUIPaletteTokens{
			Canvas:        YunUIRGB{14, 16, 21},
			Surface:       YunUIRGB{22, 25, 33},
			SurfaceRaised: YunUIRGB{28, 32, 41},
			SurfaceSubtle: YunUIRGB{39, 44, 56},
			Ink:           YunUIRGB{242, 244, 248},
			InkSecondary:  YunUIRGB{166, 173, 186},
			InkMuted:      YunUIRGB{138, 146, 162},
			Border:        YunUIRGB{44, 50, 63},
			BorderStrong:  YunUIRGB{66, 74, 92},
			Accent:        darkAccent,
			AccentHover:   hslToRGB(h, math.Min(0.85, s), 0.78),
			AccentSoft:    mixYunUIRGB(YunUIRGB{22, 25, 33}, darkAccent, 0.18),
			OnAccent:      bestOnColor(darkAccent),
			Secondary:     YunUIRGB{166, 173, 186},
			Ok:            YunUIRGB{84, 196, 138},
			Warn:          YunUIRGB{228, 172, 68},
			Risk:          YunUIRGB{240, 116, 120},
			RiskSoft:      YunUIRGB{48, 22, 26},
		}
	}
	return AutoFixPaletteContrast(light, false), AutoFixPaletteContrast(dark, true)
}

// WorkbenchTemplate returns built-in cross-platform v2 homeLayout templates.
func WorkbenchTemplate(id string) []YunUILayoutNode {
	switch id {
	case "status_dashboard":
		return []YunUILayoutNode{
			{
				Key:   "status-hub",
				Kind:  "card",
				Props: map[string]any{"title": "状态仪表卡"},
				Children: []YunUILayoutNode{
					{Key: "m-active", Kind: "metric", Props: map[string]any{"label": "活跃任务", "value": "{active_count} 项"}},
					{Key: "m-speed", Kind: "metric", Props: map[string]any{"label": "当前总速", "value": "{total_speed}"}},
					{Key: "p-queue", Kind: "progress", Props: map[string]any{"label": "队列总进度", "value": 68}},
					{Key: "d-1", Kind: "divider"},
					{
						Key:  "btn-row-dash",
						Kind: "button_row",
						Children: []YunUILayoutNode{
							{Key: "b-dl", Kind: "button", Props: map[string]any{"label": "下载队列", "action": "tab_downloads", "primary": true}},
							{Key: "b-drive", Kind: "button", Props: map[string]any{"label": "我的网盘", "action": "tab_drive"}},
							{Key: "b-studio", Kind: "button", Props: map[string]any{"label": "打开工作室", "action": "open_studio"}},
						},
					},
				},
			},
		}
	case "minimal_toolbar":
		return []YunUILayoutNode{
			{
				Key:   "mini-bar",
				Kind:  "card",
				Props: map[string]any{"title": "极简工具条"},
				Children: []YunUILayoutNode{
					{
						Key:  "btn-row-mini",
						Kind: "button_row",
						Children: []YunUILayoutNode{
							{Key: "b-paste", Kind: "button", Props: map[string]any{"label": "粘贴并解析", "action": "paste_resolve", "primary": true}},
							{Key: "b-bm", Kind: "button", Props: map[string]any{"label": "书签", "action": "open_bookmarks"}},
							{Key: "b-theme", Kind: "button", Props: map[string]any{"label": "切换明暗", "action": "toggle_theme"}},
							{Key: "b-skin", Kind: "button", Props: map[string]any{"label": "切换皮肤", "action": "cycle_skin"}},
						},
					},
				},
			},
		}
	default: // "quick_hub"
		return []YunUILayoutNode{
			{
				Key:   "quick-hub",
				Kind:  "card",
				Props: map[string]any{"title": "快捷工作台"},
				Children: []YunUILayoutNode{
					{Key: "h-1", Kind: "heading", Props: map[string]any{"text": "高频工作流"}},
					{
						Key:  "btn-row-1",
						Kind: "button_row",
						Children: []YunUILayoutNode{
							{Key: "b-paste", Kind: "button", Props: map[string]any{"label": "粘贴并解析", "action": "paste_resolve", "primary": true}},
							{Key: "b-dl", Kind: "button", Props: map[string]any{"label": "下载管理", "action": "tab_downloads"}},
							{Key: "b-drive", Kind: "button", Props: map[string]any{"label": "我的网盘", "action": "tab_drive"}},
							{Key: "b-bm", Kind: "button", Props: map[string]any{"label": "书签", "action": "open_bookmarks"}},
							{Key: "b-theme", Kind: "button", Props: map[string]any{"label": "切换明暗", "action": "toggle_theme"}},
						},
					},
					{Key: "m-stat", Kind: "metric", Props: map[string]any{"label": "实时队列", "value": "活跃 {active_count} · 完成 {done_count} · {total_speed}"}},
				},
			},
		}
	}
}

func cloneLayoutNodes(nodes []YunUILayoutNode) []YunUILayoutNode {
	if len(nodes) == 0 {
		return nil
	}
	b, err := json.Marshal(nodes)
	if err != nil {
		return nil
	}
	var out []YunUILayoutNode
	if err := json.Unmarshal(b, &out); err != nil {
		return nil
	}
	return out
}

func decodeStyleMap(raw any) (YunUIStyleTokens, bool) {
	m, ok := raw.(map[string]any)
	if !ok || len(m) == 0 {
		return DefaultYunUIStyleTokens(), false
	}
	b, err := json.Marshal(m)
	if err != nil {
		return DefaultYunUIStyleTokens(), false
	}
	st := DefaultYunUIStyleTokens()
	if err := json.Unmarshal(b, &st); err != nil {
		return DefaultYunUIStyleTokens(), false
	}
	return NormalizeYunUIStyleTokens(st), true
}

func decodeHomeLayout(raw any) ([]YunUILayoutNode, bool) {
	if raw == nil {
		return nil, false
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, false
	}
	var nodes []YunUILayoutNode
	if err := json.Unmarshal(b, &nodes); err != nil {
		return nil, false
	}
	return nodes, true
}

// ParseCustomYunUIThemeJSON parses a YunUI Theme Spec v2 JSON, legacy v1 JSON, or full yunui-tokens.json (themes[]).
func ParseCustomYunUIThemeJSON(raw string) (YunUIThemePreset, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return YunUIThemePreset{}, errors.New("主题 JSON 不能为空")
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(trimmed), &root); err != nil {
		return YunUIThemePreset{}, err
	}
	themeObj := root
	if themes, ok := root["themes"].([]any); ok && len(themes) > 0 {
		if first, ok := themes[0].(map[string]any); ok {
			themeObj = first
		}
	}
	palettes, ok := themeObj["palettes"].(map[string]any)
	if !ok {
		return YunUIThemePreset{}, errors.New("缺少 palettes 字段（需包含 light / dark）")
	}
	lightMap, ok := palettes["light"].(map[string]any)
	if !ok {
		return YunUIThemePreset{}, errors.New("缺少 palettes.light 色板")
	}
	darkMap, ok := palettes["dark"].(map[string]any)
	if !ok {
		darkMap = lightMap
	}
	decode := func(m map[string]any, base YunUIPaletteTokens, dark bool) YunUIPaletteTokens {
		str := func(k string) string {
			if v, ok := m[k].(string); ok {
				return v
			}
			return ""
		}
		tok := YunUIPaletteTokens{
			Canvas:        parseHexRGB(str("canvas"), base.Canvas),
			Surface:       parseHexRGB(str("surface"), base.Surface),
			SurfaceRaised: parseHexRGB(str("surfaceRaised"), base.SurfaceRaised),
			SurfaceSubtle: parseHexRGB(str("surfaceSubtle"), base.SurfaceSubtle),
			Ink:           parseHexRGB(str("ink"), base.Ink),
			InkSecondary:  parseHexRGB(str("inkSecondary"), base.InkSecondary),
			InkMuted:      parseHexRGB(str("inkMuted"), base.InkMuted),
			Border:        parseHexRGB(str("border"), base.Border),
			BorderStrong:  parseHexRGB(str("borderStrong"), base.BorderStrong),
			Accent:        parseHexRGB(str("accent"), base.Accent),
			AccentHover:   parseHexRGB(str("accentHover"), base.AccentHover),
			AccentSoft:    parseHexRGB(str("accentSoft"), base.AccentSoft),
			OnAccent:      parseHexRGB(str("onAccent"), base.OnAccent),
			Secondary:     parseHexRGB(str("secondary"), base.EffectiveSecondary()),
			Ok:            parseHexRGB(str("ok"), base.Ok),
			Warn:          parseHexRGB(str("warn"), base.Warn),
			Risk:          parseHexRGB(str("risk"), base.Risk),
			RiskSoft:      parseHexRGB(str("riskSoft"), base.EffectiveRiskSoft(dark)),
		}
		return tok
	}
	ver := 1
	if v, ok := themeObj["version"].(float64); ok && int(v) >= 2 {
		ver = int(v)
	}
	name, _ := themeObj["name"].(string)
	if strings.TrimSpace(name) == "" {
		name = "自定义 YunUI 主题"
	}
	desc, _ := themeObj["description"].(string)
	st, hasStyle := decodeStyleMap(themeObj["style"])
	layout, hasLayout := decodeHomeLayout(themeObj["homeLayout"])
	if hasStyle || hasLayout {
		ver = 2
	}
	return YunUIThemePreset{
		Version:       ver,
		ID:            YunUICustomThemeID,
		Name:          strings.TrimSpace(name),
		Badge:         "自定义",
		Description:   strings.TrimSpace(desc),
		Light:         decode(lightMap, YunUILightTokens, false),
		Dark:          decode(darkMap, YunUIDarkTokens, true),
		HasStyle:      hasStyle,
		Style:         st,
		HasHomeLayout: hasLayout,
		HomeLayout:    layout,
	}, nil
}

// ResolveYunUITokens resolves the active YunUI 0.7.0 palette for Windows Desktop.
func ResolveYunUITokens(themeID, customJSON string, dark bool) YunUIPaletteTokens {
	var preset YunUIThemePreset
	if themeID == YunUICustomThemeID && strings.TrimSpace(customJSON) != "" {
		if parsed, err := ParseCustomYunUIThemeJSON(customJSON); err == nil {
			preset = parsed
		} else {
			preset = FindYunUIThemePreset(YunUIDefaultThemeID)
		}
	} else {
		preset = FindYunUIThemePreset(themeID)
	}
	if dark {
		return preset.Dark
	}
	return preset.Light
}

// ResolveYunUIStyleTokens resolves effective style tokens (supporting both preset overrides and v2 custom JSON).
func ResolveYunUIStyleTokens(cfg store.Settings) YunUIStyleTokens {
	st := DefaultYunUIStyleTokens()
	if cfg.YunUIThemeID == YunUICustomThemeID && strings.TrimSpace(cfg.CustomYunUIThemeJSON) != "" {
		if parsed, err := ParseCustomYunUIThemeJSON(cfg.CustomYunUIThemeJSON); err == nil && parsed.HasStyle {
			st = parsed.Style
		}
	}
	if strings.TrimSpace(cfg.YunUIStyleJSON) != "" {
		var ov YunUIStyleTokens
		if err := json.Unmarshal([]byte(cfg.YunUIStyleJSON), &ov); err == nil {
			st = ov
		}
	}
	return NormalizeYunUIStyleTokens(st)
}

// ResolveYunUIHomeLayout resolves the active custom workbench nodes.
func ResolveYunUIHomeLayout(cfg store.Settings) []YunUILayoutNode {
	if strings.TrimSpace(cfg.CustomHomeLayoutJSON) != "" {
		var nodes []YunUILayoutNode
		if err := json.Unmarshal([]byte(cfg.CustomHomeLayoutJSON), &nodes); err == nil && len(nodes) > 0 {
			return nodes
		}
	}
	if cfg.YunUIThemeID == YunUICustomThemeID && strings.TrimSpace(cfg.CustomYunUIThemeJSON) != "" {
		if parsed, err := ParseCustomYunUIThemeJSON(cfg.CustomYunUIThemeJSON); err == nil && parsed.HasHomeLayout && len(parsed.HomeLayout) > 0 {
			return parsed.HomeLayout
		}
	}
	return WorkbenchTemplate("quick_hub")
}

func encodePaletteMap(t YunUIPaletteTokens, dark bool) map[string]string {
	return map[string]string{
		"canvas":        formatHexRGB(t.Canvas),
		"surface":       formatHexRGB(t.Surface),
		"surfaceRaised": formatHexRGB(t.SurfaceRaised),
		"surfaceSubtle": formatHexRGB(t.SurfaceSubtle),
		"ink":           formatHexRGB(t.Ink),
		"inkSecondary":  formatHexRGB(t.InkSecondary),
		"inkMuted":      formatHexRGB(t.InkMuted),
		"border":        formatHexRGB(t.Border),
		"borderStrong":  formatHexRGB(t.BorderStrong),
		"accent":        formatHexRGB(t.Accent),
		"accentHover":   formatHexRGB(t.AccentHover),
		"accentSoft":    formatHexRGB(t.AccentSoft),
		"onAccent":      formatHexRGB(t.OnAccent),
		"secondary":     formatHexRGB(t.EffectiveSecondary()),
		"ok":            formatHexRGB(t.Ok),
		"warn":          formatHexRGB(t.Warn),
		"risk":          formatHexRGB(t.Risk),
		"riskSoft":      formatHexRGB(t.EffectiveRiskSoft(dark)),
	}
}

// MarshalYunUIThemeV2JSON marshals palettes + style + optional homeLayout into cross-platform Theme Spec v2 JSON.
func MarshalYunUIThemeV2JSON(id, name, desc string, light, dark YunUIPaletteTokens, style YunUIStyleTokens, homeLayout []YunUILayoutNode) string {
	if strings.TrimSpace(id) == "" {
		id = YunUICustomThemeID
	}
	if strings.TrimSpace(name) == "" {
		name = "我的主题"
	}
	doc := map[string]any{
		"version":     2,
		"id":          id,
		"name":        name,
		"description": desc,
		"palettes": map[string]any{
			"light": encodePaletteMap(light, false),
			"dark":  encodePaletteMap(dark, true),
		},
		"style": NormalizeYunUIStyleTokens(style),
	}
	if len(homeLayout) > 0 {
		doc["homeLayout"] = homeLayout
	}
	b, _ := json.MarshalIndent(doc, "", "  ")
	return string(b)
}

// ExportYunUIThemeJSON exports the theme as standard YunUI Spec v2 JSON (backward compatible signature).
func ExportYunUIThemeJSON(themeID, customJSON string) string {
	var preset YunUIThemePreset
	if themeID == YunUICustomThemeID && strings.TrimSpace(customJSON) != "" {
		if parsed, err := ParseCustomYunUIThemeJSON(customJSON); err == nil {
			preset = parsed
		} else {
			preset = FindYunUIThemePreset(YunUIDefaultThemeID)
		}
	} else {
		preset = FindYunUIThemePreset(themeID)
	}
	st := DefaultYunUIStyleTokens()
	if preset.HasStyle {
		st = preset.Style
	}
	return MarshalYunUIThemeV2JSON(preset.ID, preset.Name, preset.Description, preset.Light, preset.Dark, st, preset.HomeLayout)
}

// ExportYunUIThemeV2FromSettings aggregates active palette + style override + homeLayout into a single v2 JSON.
func ExportYunUIThemeV2FromSettings(cfg store.Settings) string {
	var preset YunUIThemePreset
	if cfg.YunUIThemeID == YunUICustomThemeID && strings.TrimSpace(cfg.CustomYunUIThemeJSON) != "" {
		if parsed, err := ParseCustomYunUIThemeJSON(cfg.CustomYunUIThemeJSON); err == nil {
			preset = parsed
		} else {
			preset = FindYunUIThemePreset(YunUIDefaultThemeID)
		}
	} else {
		preset = FindYunUIThemePreset(cfg.YunUIThemeID)
	}
	st := ResolveYunUIStyleTokens(cfg)
	var layout []YunUILayoutNode
	if cfg.CustomHomeLayoutEnabled || strings.TrimSpace(cfg.CustomHomeLayoutJSON) != "" {
		layout = ResolveYunUIHomeLayout(cfg)
	} else if preset.HasHomeLayout {
		layout = preset.HomeLayout
	}
	return MarshalYunUIThemeV2JSON(preset.ID, preset.Name, preset.Description, preset.Light, preset.Dark, st, layout)
}

const (
	YunUIRadiusSm float32 = 8
	YunUIRadiusMd float32 = 10
	YunUIRadiusLg float32 = 14
)
