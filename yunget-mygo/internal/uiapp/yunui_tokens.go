// YunUI 0.7.0-alpha.5 multi-theme palette registry & custom JSON engine for YunGet Desktop.
// Source of Truth: @yunget/yunui/codegen-tokens (yunui-tokens.json) + pre-planted New Year skin.
package uiapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// YunUIRGB represents an 8-bit sRGB color.
type YunUIRGB struct {
	R, G, B uint8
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
	Ok            YunUIRGB
	Warn          YunUIRGB
	Risk          YunUIRGB
}

type YunUIThemePreset struct {
	ID          string
	Name        string
	Badge       string
	Description string
	Light       YunUIPaletteTokens
	Dark        YunUIPaletteTokens
}

const (
	YunUIDefaultThemeID = "yunget-3"
	YunUICustomThemeID  = "custom"
)

var YunUILightTokens = YunUIPaletteTokens{
	Canvas:        YunUIRGB{246, 248, 252}, // #F6F8FC YunUI 0.7.0 yunget-3
	Surface:       YunUIRGB{238, 242, 248}, // #EEF2F8
	SurfaceRaised: YunUIRGB{255, 255, 255}, // #FFFFFF
	SurfaceSubtle: YunUIRGB{229, 234, 243}, // #E5EAF3
	Ink:           YunUIRGB{20, 28, 46},    // #141C2E
	InkSecondary:  YunUIRGB{70, 83, 107},   // #46536B
	InkMuted:      YunUIRGB{87, 101, 125},  // #57657D
	Border:        YunUIRGB{223, 229, 239}, // #DFE5EF
	BorderStrong:  YunUIRGB{203, 212, 226}, // #CBD4E2
	Accent:        YunUIRGB{45, 101, 167},  // #2D65A7
	AccentHover:   YunUIRGB{35, 84, 142},   // #23548E
	AccentSoft:    YunUIRGB{234, 241, 250}, // #EAF1FA
	OnAccent:      YunUIRGB{255, 255, 255},
	Ok:            YunUIRGB{31, 111, 71},
	Warn:          YunUIRGB{143, 96, 0},
	Risk:          YunUIRGB{179, 38, 30},
}

var YunUIDarkTokens = YunUIPaletteTokens{
	Canvas:        YunUIRGB{17, 22, 32},    // #111620 YunUI 0.7.0 yunget-3
	Surface:       YunUIRGB{20, 28, 46},    // #141C2E
	SurfaceRaised: YunUIRGB{25, 30, 41},    // #191E29
	SurfaceSubtle: YunUIRGB{41, 50, 67},    // #293243
	Ink:           YunUIRGB{240, 240, 242}, // #F0F0F2
	InkSecondary:  YunUIRGB{166, 166, 174}, // #A6A6AE
	InkMuted:      YunUIRGB{161, 172, 193}, // #A1ACC1
	Border:        YunUIRGB{48, 57, 75},    // #30394B
	BorderStrong:  YunUIRGB{67, 80, 103},   // #435067
	Accent:        YunUIRGB{120, 166, 227}, // #78A6E3
	AccentHover:   YunUIRGB{149, 188, 234}, // #95BCEA
	AccentSoft:    YunUIRGB{29, 39, 53},    // #1D2735
	OnAccent:      YunUIRGB{13, 21, 34},    // #0D1522
	Ok:            YunUIRGB{90, 180, 126},
	Warn:          YunUIRGB{211, 162, 76},
	Risk:          YunUIRGB{224, 114, 107},
}

var YunUIThemePresets = []YunUIThemePreset{
	{
		ID:          "yunget-3",
		Name:        "YunUI 蓝",
		Badge:       "默认",
		Description: "YunUI 0.7.0 官方默认主题：云蓝主色、冷灰底色与高对比文字。",
		Light:       YunUILightTokens,
		Dark:        YunUIDarkTokens,
	},
	{
		ID:          "yunget-neutral",
		Name:        "极净中性",
		Badge:       "中性",
		Description: "纯中性浅灰白与深炭黑底色，高通透亮蓝强调。",
		Light: YunUIPaletteTokens{
			Canvas: YunUIRGB{245, 246, 248}, Surface: YunUIRGB{237, 239, 243}, SurfaceRaised: YunUIRGB{255, 255, 255},
			SurfaceSubtle: YunUIRGB{227, 230, 236}, Ink: YunUIRGB{17, 19, 24}, InkSecondary: YunUIRGB{80, 86, 98},
			InkMuted: YunUIRGB{102, 109, 123}, Border: YunUIRGB{228, 231, 236}, BorderStrong: YunUIRGB{200, 205, 214},
			Accent: YunUIRGB{22, 104, 232}, AccentHover: YunUIRGB{17, 87, 204}, AccentSoft: YunUIRGB{229, 240, 255},
			OnAccent: YunUIRGB{255, 255, 255}, Ok: YunUIRGB{21, 122, 79}, Warn: YunUIRGB{154, 96, 0}, Risk: YunUIRGB{198, 40, 40},
		},
		Dark: YunUIPaletteTokens{
			Canvas: YunUIRGB{11, 12, 14}, Surface: YunUIRGB{30, 33, 40}, SurfaceRaised: YunUIRGB{22, 24, 29},
			SurfaceSubtle: YunUIRGB{39, 43, 52}, Ink: YunUIRGB{243, 245, 248}, InkSecondary: YunUIRGB{164, 171, 184},
			InkMuted: YunUIRGB{138, 146, 160}, Border: YunUIRGB{38, 42, 51}, BorderStrong: YunUIRGB{62, 68, 82},
			Accent: YunUIRGB{88, 150, 255}, AccentHover: YunUIRGB{116, 169, 255}, AccentSoft: YunUIRGB{27, 45, 79},
			OnAccent: YunUIRGB{7, 22, 51}, Ok: YunUIRGB{76, 195, 138}, Warn: YunUIRGB{229, 169, 60}, Risk: YunUIRGB{240, 113, 120},
		},
	},
	{
		ID:          "yunget-blue",
		Name:        "官网蓝",
		Badge:       "官网",
		Description: "纯白画布、克制边框与深海蓝主色。",
		Light: YunUIPaletteTokens{
			Canvas: YunUIRGB{255, 255, 255}, Surface: YunUIRGB{247, 247, 247}, SurfaceRaised: YunUIRGB{255, 255, 255},
			SurfaceSubtle: YunUIRGB{239, 239, 239}, Ink: YunUIRGB{23, 23, 23}, InkSecondary: YunUIRGB{82, 82, 82},
			InkMuted: YunUIRGB{89, 89, 89}, Border: YunUIRGB{229, 229, 229}, BorderStrong: YunUIRGB{212, 212, 212},
			Accent: YunUIRGB{29, 78, 137}, AccentHover: YunUIRGB{21, 60, 107}, AccentSoft: YunUIRGB{232, 239, 247},
			OnAccent: YunUIRGB{255, 255, 255}, Ok: YunUIRGB{22, 101, 52}, Warn: YunUIRGB{154, 85, 12}, Risk: YunUIRGB{180, 35, 24},
		},
		Dark: YunUIPaletteTokens{
			Canvas: YunUIRGB{18, 18, 18}, Surface: YunUIRGB{24, 24, 24}, SurfaceRaised: YunUIRGB{28, 28, 28},
			SurfaceSubtle: YunUIRGB{37, 37, 37}, Ink: YunUIRGB{237, 237, 237}, InkSecondary: YunUIRGB{163, 163, 163},
			InkMuted: YunUIRGB{148, 148, 148}, Border: YunUIRGB{40, 40, 40}, BorderStrong: YunUIRGB{56, 56, 56},
			Accent: YunUIRGB{122, 170, 224}, AccentHover: YunUIRGB{158, 192, 234}, AccentSoft: YunUIRGB{26, 39, 54},
			OnAccent: YunUIRGB{13, 25, 41}, Ok: YunUIRGB{101, 200, 138}, Warn: YunUIRGB{224, 167, 66}, Risk: YunUIRGB{240, 138, 128},
		},
	},
	{
		ID:          "rune-obsidian",
		Name:        "Rune 曜石",
		Badge:       "紧凑",
		Description: "炭灰分层、锐利轮廓与琥珀高亮。",
		Light: YunUIPaletteTokens{
			Canvas: YunUIRGB{250, 250, 250}, Surface: YunUIRGB{242, 242, 243}, SurfaceRaised: YunUIRGB{255, 255, 255},
			SurfaceSubtle: YunUIRGB{232, 232, 234}, Ink: YunUIRGB{24, 24, 27}, InkSecondary: YunUIRGB{82, 82, 91},
			InkMuted: YunUIRGB{106, 106, 114}, Border: YunUIRGB{226, 226, 229}, BorderStrong: YunUIRGB{203, 203, 209},
			Accent: YunUIRGB{183, 76, 18}, AccentHover: YunUIRGB{159, 67, 15}, AccentSoft: YunUIRGB{251, 238, 229},
			OnAccent: YunUIRGB{255, 255, 255}, Ok: YunUIRGB{18, 119, 57}, Warn: YunUIRGB{161, 98, 7}, Risk: YunUIRGB{190, 18, 60},
		},
		Dark: YunUIPaletteTokens{
			Canvas: YunUIRGB{15, 15, 17}, Surface: YunUIRGB{22, 22, 24}, SurfaceRaised: YunUIRGB{28, 28, 31},
			SurfaceSubtle: YunUIRGB{41, 50, 67}, Ink: YunUIRGB{236, 236, 239}, InkSecondary: YunUIRGB{161, 161, 170},
			InkMuted: YunUIRGB{138, 138, 147}, Border: YunUIRGB{39, 39, 44}, BorderStrong: YunUIRGB{57, 57, 65},
			Accent: YunUIRGB{235, 139, 82}, AccentHover: YunUIRGB{243, 164, 116}, AccentSoft: YunUIRGB{46, 30, 21},
			OnAccent: YunUIRGB{24, 13, 6}, Ok: YunUIRGB{74, 222, 128}, Warn: YunUIRGB{250, 204, 21}, Risk: YunUIRGB{251, 113, 133},
		},
	},
	{
		ID:          "editorial-ink",
		Name:        "墨白编辑",
		Badge:       "极简",
		Description: "高对比纯中性墨白，让位给任务数据。",
		Light: YunUIPaletteTokens{
			Canvas: YunUIRGB{255, 255, 255}, Surface: YunUIRGB{245, 245, 244}, SurfaceRaised: YunUIRGB{255, 255, 255},
			SurfaceSubtle: YunUIRGB{231, 229, 228}, Ink: YunUIRGB{12, 10, 9}, InkSecondary: YunUIRGB{68, 64, 60},
			InkMuted: YunUIRGB{87, 83, 78}, Border: YunUIRGB{229, 227, 223}, BorderStrong: YunUIRGB{199, 196, 190},
			Accent: YunUIRGB{28, 25, 23}, AccentHover: YunUIRGB{54, 50, 46}, AccentSoft: YunUIRGB{236, 234, 231},
			OnAccent: YunUIRGB{250, 250, 249}, Ok: YunUIRGB{22, 101, 52}, Warn: YunUIRGB{146, 64, 14}, Risk: YunUIRGB{153, 27, 27},
		},
		Dark: YunUIPaletteTokens{
			Canvas: YunUIRGB{16, 16, 15}, Surface: YunUIRGB{23, 23, 21}, SurfaceRaised: YunUIRGB{31, 31, 28},
			SurfaceSubtle: YunUIRGB{42, 42, 38}, Ink: YunUIRGB{245, 245, 243}, InkSecondary: YunUIRGB{168, 162, 158},
			InkMuted: YunUIRGB{143, 137, 132}, Border: YunUIRGB{41, 41, 36}, BorderStrong: YunUIRGB{61, 60, 54},
			Accent: YunUIRGB{245, 245, 243}, AccentHover: YunUIRGB{226, 225, 220}, AccentSoft: YunUIRGB{43, 43, 38},
			OnAccent: YunUIRGB{16, 16, 15}, Ok: YunUIRGB{110, 231, 183}, Warn: YunUIRGB{252, 211, 77}, Risk: YunUIRGB{252, 165, 165},
		},
	},
	{
		ID:          "yunget-paper",
		Name:        "导视暖纸绿",
		Badge:       "暖色",
		Description: "暖纸基底与森林路线绿。",
		Light: YunUIPaletteTokens{
			Canvas: YunUIRGB{244, 240, 230}, Surface: YunUIRGB{233, 226, 211}, SurfaceRaised: YunUIRGB{250, 247, 239},
			SurfaceSubtle: YunUIRGB{226, 218, 201}, Ink: YunUIRGB{23, 32, 28}, InkSecondary: YunUIRGB{52, 67, 59},
			InkMuted: YunUIRGB{78, 93, 85}, Border: YunUIRGB{199, 194, 179}, BorderStrong: YunUIRGB{167, 161, 144},
			Accent: YunUIRGB{36, 116, 90}, AccentHover: YunUIRGB{24, 82, 62}, AccentSoft: YunUIRGB{207, 227, 216},
			OnAccent: YunUIRGB{250, 247, 239}, Ok: YunUIRGB{24, 82, 62}, Warn: YunUIRGB{143, 98, 0}, Risk: YunUIRGB{181, 59, 30},
		},
		Dark: YunUIPaletteTokens{
			Canvas: YunUIRGB{18, 24, 21}, Surface: YunUIRGB{25, 33, 29}, SurfaceRaised: YunUIRGB{32, 42, 37},
			SurfaceSubtle: YunUIRGB{41, 53, 47}, Ink: YunUIRGB{239, 234, 224}, InkSecondary: YunUIRGB{183, 193, 186},
			InkMuted: YunUIRGB{153, 165, 158}, Border: YunUIRGB{45, 58, 51}, BorderStrong: YunUIRGB{63, 81, 72},
			Accent: YunUIRGB{108, 192, 158}, AccentHover: YunUIRGB{138, 208, 179}, AccentSoft: YunUIRGB{25, 53, 41},
			OnAccent: YunUIRGB{13, 26, 20}, Ok: YunUIRGB{108, 192, 158}, Warn: YunUIRGB{241, 200, 75}, Risk: YunUIRGB{240, 130, 97},
		},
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

func parseHexRGB(raw string, fallback YunUIRGB) YunUIRGB {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) == 8 {
		s = s[2:]
	}
	if len(s) != 6 {
		return fallback
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return fallback
	}
	return YunUIRGB{R: uint8(v >> 16), G: uint8((v >> 8) & 0xFF), B: uint8(v & 0xFF)}
}

func formatHexRGB(c YunUIRGB) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// ParseCustomYunUIThemeJSON parses a YunUI Studio single theme JSON or full yunui-tokens.json.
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
	decode := func(m map[string]any, base YunUIPaletteTokens) YunUIPaletteTokens {
		str := func(k string) string {
			if v, ok := m[k].(string); ok {
				return v
			}
			return ""
		}
		return YunUIPaletteTokens{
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
			Ok:            parseHexRGB(str("ok"), base.Ok),
			Warn:          parseHexRGB(str("warn"), base.Warn),
			Risk:          parseHexRGB(str("risk"), base.Risk),
		}
	}
	name, _ := themeObj["name"].(string)
	if strings.TrimSpace(name) == "" {
		name = "自定义 YunUI 主题"
	}
	desc, _ := themeObj["description"].(string)
	return YunUIThemePreset{
		ID:          YunUICustomThemeID,
		Name:        strings.TrimSpace(name),
		Badge:       "自定义",
		Description: strings.TrimSpace(desc),
		Light:       decode(lightMap, YunUILightTokens),
		Dark:        decode(darkMap, YunUIDarkTokens),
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

// ExportYunUIThemeJSON exports the current desktop theme as standard YunUI JSON (cross-compatible with Android & YunUI Studio).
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
	enc := func(t YunUIPaletteTokens) map[string]string {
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
			"ok":            formatHexRGB(t.Ok),
			"warn":          formatHexRGB(t.Warn),
			"risk":          formatHexRGB(t.Risk),
		}
	}
	b, _ := json.MarshalIndent(map[string]any{
		"id":          preset.ID,
		"name":        preset.Name,
		"description": preset.Description,
		"palettes": map[string]any{
			"light": enc(preset.Light),
			"dark":  enc(preset.Dark),
		},
	}, "", "  ")
	return string(b)
}

const (
	YunUIRadiusSm float32 = 8
	YunUIRadiusMd float32 = 10
	YunUIRadiusLg float32 = 14
)
