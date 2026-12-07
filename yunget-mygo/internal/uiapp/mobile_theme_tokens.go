package uiapp

import (
	"strconv"
	"strings"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

// M3Scheme 完整对照 YunGet/app 2.7.48 theme/Color.kt、Theme.kt 与 classic/ClassicColors.kt 全部 Material 3 颜色角色。
type M3Scheme struct {
	Dark    bool
	Classic bool

	Primary              ui.Color
	OnPrimary            ui.Color
	PrimaryContainer     ui.Color
	OnPrimaryContainer   ui.Color
	Secondary            ui.Color
	OnSecondary          ui.Color
	SecondaryContainer   ui.Color
	OnSecondaryContainer ui.Color
	Tertiary             ui.Color
	OnTertiary           ui.Color
	TertiaryContainer    ui.Color
	OnTertiaryContainer  ui.Color
	Error                ui.Color
	OnError              ui.Color
	ErrorContainer       ui.Color
	OnErrorContainer     ui.Color

	Background              ui.Color
	OnBackground            ui.Color
	Surface                 ui.Color
	OnSurface               ui.Color
	SurfaceVariant          ui.Color
	OnSurfaceVariant        ui.Color
	Outline                 ui.Color
	OutlineVariant          ui.Color
	SurfaceContainerLowest  ui.Color
	SurfaceContainerLow     ui.Color
	SurfaceContainer        ui.Color
	SurfaceContainerHigh    ui.Color
	SurfaceContainerHighest ui.Color
}

// ModernLightScheme 1:1 对齐 2.7.48 app/src/main/kotlin/com/yunget/app/ui/theme/Color.kt:22-56（标准浅色）。
var ModernLightScheme = M3Scheme{
	Dark:                    false,
	Classic:                 false,
	Primary:                 ui.RGB(0x00, 0x69, 0xE0),
	OnPrimary:               ui.RGB(0xFF, 0xFF, 0xFF),
	PrimaryContainer:        ui.RGB(0xD9, 0xEC, 0xFF),
	OnPrimaryContainer:      ui.RGB(0x00, 0x4A, 0x99),
	Secondary:               ui.RGB(0x59, 0x65, 0x77),
	OnSecondary:             ui.RGB(0xFF, 0xFF, 0xFF),
	SecondaryContainer:      ui.RGB(0xE4, 0xEC, 0xF6),
	OnSecondaryContainer:    ui.RGB(0x27, 0x35, 0x45),
	Tertiary:                ui.RGB(0x00, 0x7A, 0x6E),
	OnTertiary:              ui.RGB(0xFF, 0xFF, 0xFF),
	TertiaryContainer:       ui.RGB(0xA9, 0xF2, 0xE6),
	OnTertiaryContainer:     ui.RGB(0x00, 0x4C, 0x44),
	Error:                   ui.RGB(0xBA, 0x1A, 0x1A),
	OnError:                 ui.RGB(0xFF, 0xFF, 0xFF),
	ErrorContainer:          ui.RGB(0xFF, 0xDA, 0xD6),
	OnErrorContainer:        ui.RGB(0x93, 0x00, 0x0A),
	Background:              ui.RGB(0xF2, 0xF2, 0xF7),
	OnBackground:            ui.RGB(0x11, 0x11, 0x14),
	Surface:                 ui.RGB(0xF2, 0xF2, 0xF7),
	OnSurface:               ui.RGB(0x11, 0x11, 0x14),
	SurfaceVariant:          ui.RGB(0xE5, 0xE5, 0xEA),
	OnSurfaceVariant:        ui.RGB(0x62, 0x62, 0x6A),
	Outline:                 ui.RGB(0x8E, 0x8E, 0x93),
	OutlineVariant:          ui.RGB(0xD8, 0xD8, 0xDE),
	SurfaceContainerLowest:  ui.RGB(0xFF, 0xFF, 0xFF),
	SurfaceContainerLow:     ui.RGB(0xFF, 0xFF, 0xFF),
	SurfaceContainer:        ui.RGB(0xF7, 0xF7, 0xFA),
	SurfaceContainerHigh:    ui.RGB(0xEC, 0xEC, 0xF1),
	SurfaceContainerHighest: ui.RGB(0xE2, 0xE2, 0xE8),
}

// ModernLightMediumContrastScheme 1:1 对齐 2.7.48 Color.kt:58-92（中等对比浅色）。
var ModernLightMediumContrastScheme = M3Scheme{
	Dark:                    false,
	Classic:                 false,
	Primary:                 ui.RGB(0x13, 0x36, 0x65),
	OnPrimary:               ui.RGB(0xFF, 0xFF, 0xFF),
	PrimaryContainer:        ui.RGB(0x50, 0x6D, 0xA0),
	OnPrimaryContainer:      ui.RGB(0xFF, 0xFF, 0xFF),
	Secondary:               ui.RGB(0x2E, 0x36, 0x47),
	OnSecondary:             ui.RGB(0xFF, 0xFF, 0xFF),
	SecondaryContainer:      ui.RGB(0x64, 0x6D, 0x80),
	OnSecondaryContainer:    ui.RGB(0xFF, 0xFF, 0xFF),
	Tertiary:                ui.RGB(0x45, 0x2E, 0x4A),
	OnTertiary:              ui.RGB(0xFF, 0xFF, 0xFF),
	TertiaryContainer:       ui.RGB(0x7F, 0x64, 0x84),
	OnTertiaryContainer:     ui.RGB(0xFF, 0xFF, 0xFF),
	Error:                   ui.RGB(0x74, 0x00, 0x06),
	OnError:                 ui.RGB(0xFF, 0xFF, 0xFF),
	ErrorContainer:          ui.RGB(0xCF, 0x2C, 0x27),
	OnErrorContainer:        ui.RGB(0xFF, 0xFF, 0xFF),
	Background:              ui.RGB(0xF8, 0xFA, 0xFD),
	OnBackground:            ui.RGB(0x19, 0x1C, 0x20),
	Surface:                 ui.RGB(0xF8, 0xFA, 0xFD),
	OnSurface:               ui.RGB(0x0F, 0x11, 0x16),
	SurfaceVariant:          ui.RGB(0xE0, 0xE2, 0xEC),
	OnSurfaceVariant:        ui.RGB(0x33, 0x36, 0x3E),
	Outline:                 ui.RGB(0x4F, 0x52, 0x5A),
	OutlineVariant:          ui.RGB(0x6A, 0x6D, 0x75),
	SurfaceContainerLowest:  ui.RGB(0xFF, 0xFF, 0xFF),
	SurfaceContainerLow:     ui.RGB(0xF1, 0xF4, 0xF9),
	SurfaceContainer:        ui.RGB(0xE4, 0xEA, 0xF2),
	SurfaceContainerHigh:    ui.RGB(0xDC, 0xDC, 0xE3),
	SurfaceContainerHighest: ui.RGB(0xD1, 0xD1, 0xD8),
}

// ModernLightHighContrastScheme 1:1 对齐 2.7.48 Color.kt:94-128（高对比浅色）。
var ModernLightHighContrastScheme = M3Scheme{
	Dark:                    false,
	Classic:                 false,
	Primary:                 ui.RGB(0x03, 0x2B, 0x5B),
	OnPrimary:               ui.RGB(0xFF, 0xFF, 0xFF),
	PrimaryContainer:        ui.RGB(0x2A, 0x49, 0x7A),
	OnPrimaryContainer:      ui.RGB(0xFF, 0xFF, 0xFF),
	Secondary:               ui.RGB(0x23, 0x2C, 0x3D),
	OnSecondary:             ui.RGB(0xFF, 0xFF, 0xFF),
	SecondaryContainer:      ui.RGB(0x41, 0x49, 0x5B),
	OnSecondaryContainer:    ui.RGB(0xFF, 0xFF, 0xFF),
	Tertiary:                ui.RGB(0x3A, 0x24, 0x40),
	OnTertiary:              ui.RGB(0xFF, 0xFF, 0xFF),
	TertiaryContainer:       ui.RGB(0x59, 0x40, 0x5E),
	OnTertiaryContainer:     ui.RGB(0xFF, 0xFF, 0xFF),
	Error:                   ui.RGB(0x60, 0x00, 0x04),
	OnError:                 ui.RGB(0xFF, 0xFF, 0xFF),
	ErrorContainer:          ui.RGB(0x98, 0x00, 0x0A),
	OnErrorContainer:        ui.RGB(0xFF, 0xFF, 0xFF),
	Background:              ui.RGB(0xF8, 0xFA, 0xFD),
	OnBackground:            ui.RGB(0x19, 0x1C, 0x20),
	Surface:                 ui.RGB(0xF8, 0xFA, 0xFD),
	OnSurface:               ui.RGB(0x00, 0x00, 0x00),
	SurfaceVariant:          ui.RGB(0xE0, 0xE2, 0xEC),
	OnSurfaceVariant:        ui.RGB(0x00, 0x00, 0x00),
	Outline:                 ui.RGB(0x29, 0x2C, 0x33),
	OutlineVariant:          ui.RGB(0x46, 0x49, 0x51),
	SurfaceContainerLowest:  ui.RGB(0xFF, 0xFF, 0xFF),
	SurfaceContainerLow:     ui.RGB(0xF0, 0xF0, 0xF7),
	SurfaceContainer:        ui.RGB(0xDD, 0xE3, 0xEC),
	SurfaceContainerHigh:    ui.RGB(0xD3, 0xD4, 0xDB),
	SurfaceContainerHighest: ui.RGB(0xC5, 0xC6, 0xCD),
}

// ModernDarkScheme 1:1 对齐 2.7.48 Color.kt:130-164（标准 OLED 纯黑深色）。
var ModernDarkScheme = M3Scheme{
	Dark:                    true,
	Classic:                 false,
	Primary:                 ui.RGB(0x0A, 0x84, 0xFF),
	OnPrimary:               ui.RGB(0x00, 0x15, 0x2B),
	PrimaryContainer:        ui.RGB(0x00, 0x3B, 0x66),
	OnPrimaryContainer:      ui.RGB(0xD2, 0xE8, 0xFF),
	Secondary:               ui.RGB(0xC3, 0xCB, 0xD8),
	OnSecondary:             ui.RGB(0x28, 0x31, 0x3D),
	SecondaryContainer:      ui.RGB(0x30, 0x38, 0x44),
	OnSecondaryContainer:    ui.RGB(0xDD, 0xE4, 0xEF),
	Tertiary:                ui.RGB(0x6D, 0xDB, 0xCB),
	OnTertiary:              ui.RGB(0x00, 0x38, 0x2F),
	TertiaryContainer:       ui.RGB(0x00, 0x50, 0x47),
	OnTertiaryContainer:     ui.RGB(0xB6, 0xF5, 0xEA),
	Error:                   ui.RGB(0xFF, 0xB4, 0xAB),
	OnError:                 ui.RGB(0x69, 0x00, 0x05),
	ErrorContainer:          ui.RGB(0x93, 0x00, 0x0A),
	OnErrorContainer:        ui.RGB(0xFF, 0xDA, 0xD6),
	Background:              ui.RGB(0x00, 0x00, 0x00),
	OnBackground:            ui.RGB(0xF5, 0xF5, 0xF7),
	Surface:                 ui.RGB(0x00, 0x00, 0x00),
	OnSurface:               ui.RGB(0xF5, 0xF5, 0xF7),
	SurfaceVariant:          ui.RGB(0x2C, 0x2C, 0x2E),
	OnSurfaceVariant:        ui.RGB(0xA1, 0xA1, 0xA6),
	Outline:                 ui.RGB(0x63, 0x63, 0x66),
	OutlineVariant:          ui.RGB(0x38, 0x38, 0x3A),
	SurfaceContainerLowest:  ui.RGB(0x00, 0x00, 0x00),
	SurfaceContainerLow:     ui.RGB(0x11, 0x11, 0x13),
	SurfaceContainer:        ui.RGB(0x1C, 0x1C, 0x1E),
	SurfaceContainerHigh:    ui.RGB(0x24, 0x24, 0x26),
	SurfaceContainerHighest: ui.RGB(0x31, 0x31, 0x34),
}

// ModernDarkMediumContrastScheme 1:1 对齐 2.7.48 Color.kt:166-200（中等对比深色）。
var ModernDarkMediumContrastScheme = M3Scheme{
	Dark:                    true,
	Classic:                 false,
	Primary:                 ui.RGB(0xCD, 0xDD, 0xFF),
	OnPrimary:               ui.RGB(0x00, 0x25, 0x51),
	PrimaryContainer:        ui.RGB(0x74, 0x91, 0xC7),
	OnPrimaryContainer:      ui.RGB(0x00, 0x00, 0x00),
	Secondary:               ui.RGB(0xD4, 0xDC, 0xF2),
	OnSecondary:             ui.RGB(0x1D, 0x26, 0x36),
	SecondaryContainer:      ui.RGB(0x88, 0x91, 0xA5),
	OnSecondaryContainer:    ui.RGB(0x00, 0x00, 0x00),
	Tertiary:                ui.RGB(0xF3, 0xD2, 0xF7),
	OnTertiary:              ui.RGB(0x33, 0x1D, 0x39),
	TertiaryContainer:       ui.RGB(0xA4, 0x87, 0xA9),
	OnTertiaryContainer:     ui.RGB(0x00, 0x00, 0x00),
	Error:                   ui.RGB(0xFF, 0xD2, 0xCC),
	OnError:                 ui.RGB(0x54, 0x00, 0x03),
	ErrorContainer:          ui.RGB(0xFF, 0x54, 0x49),
	OnErrorContainer:        ui.RGB(0x00, 0x00, 0x00),
	Background:              ui.RGB(0x11, 0x13, 0x18),
	OnBackground:            ui.RGB(0xDD, 0xE3, 0xEC),
	Surface:                 ui.RGB(0x11, 0x13, 0x18),
	OnSurface:               ui.RGB(0xFF, 0xFF, 0xFF),
	SurfaceVariant:          ui.RGB(0x44, 0x47, 0x4E),
	OnSurfaceVariant:        ui.RGB(0xDA, 0xDC, 0xE6),
	Outline:                 ui.RGB(0xAF, 0xB2, 0xBB),
	OutlineVariant:          ui.RGB(0x8E, 0x90, 0x99),
	SurfaceContainerLowest:  ui.RGB(0x06, 0x07, 0x0C),
	SurfaceContainerLow:     ui.RGB(0x1B, 0x1E, 0x22),
	SurfaceContainer:        ui.RGB(0x26, 0x28, 0x2D),
	SurfaceContainerHigh:    ui.RGB(0x31, 0x32, 0x38),
	SurfaceContainerHighest: ui.RGB(0x3C, 0x3E, 0x43),
}

// ModernDarkHighContrastScheme 1:1 对齐 2.7.48 Color.kt:202-236（高对比深色）。
var ModernDarkHighContrastScheme = M3Scheme{
	Dark:                    true,
	Classic:                 false,
	Primary:                 ui.RGB(0xEB, 0xF0, 0xFF),
	OnPrimary:               ui.RGB(0x00, 0x00, 0x00),
	PrimaryContainer:        ui.RGB(0xA6, 0xC3, 0xFC),
	OnPrimaryContainer:      ui.RGB(0x00, 0x0B, 0x20),
	Secondary:               ui.RGB(0xEB, 0xF0, 0xFF),
	OnSecondary:             ui.RGB(0x00, 0x00, 0x00),
	SecondaryContainer:      ui.RGB(0xBA, 0xC3, 0xD8),
	OnSecondaryContainer:    ui.RGB(0x03, 0x0B, 0x1A),
	Tertiary:                ui.RGB(0xFF, 0xE9, 0xFF),
	OnTertiary:              ui.RGB(0x00, 0x00, 0x00),
	TertiaryContainer:       ui.RGB(0xD8, 0xB8, 0xDC),
	OnTertiaryContainer:     ui.RGB(0x16, 0x04, 0x1D),
	Error:                   ui.RGB(0xFF, 0xEC, 0xE9),
	OnError:                 ui.RGB(0x00, 0x00, 0x00),
	ErrorContainer:          ui.RGB(0xFF, 0xAE, 0xA4),
	OnErrorContainer:        ui.RGB(0x22, 0x00, 0x01),
	Background:              ui.RGB(0x11, 0x13, 0x18),
	OnBackground:            ui.RGB(0xDD, 0xE3, 0xEC),
	Surface:                 ui.RGB(0x11, 0x13, 0x18),
	OnSurface:               ui.RGB(0xFF, 0xFF, 0xFF),
	SurfaceVariant:          ui.RGB(0x44, 0x47, 0x4E),
	OnSurfaceVariant:        ui.RGB(0xFF, 0xFF, 0xFF),
	Outline:                 ui.RGB(0xEE, 0xEF, 0xF9),
	OutlineVariant:          ui.RGB(0xC0, 0xC2, 0xCC),
	SurfaceContainerLowest:  ui.RGB(0x00, 0x00, 0x00),
	SurfaceContainerLow:     ui.RGB(0x1D, 0x20, 0x24),
	SurfaceContainer:        ui.RGB(0x2E, 0x30, 0x36),
	SurfaceContainerHigh:    ui.RGB(0x39, 0x3B, 0x41),
	SurfaceContainerHighest: ui.RGB(0x45, 0x47, 0x4C),
}

// ClassicLightScheme 1:1 对齐 2.7.26 classic/ClassicColors.kt:22-56（经典浅色）。
var ClassicLightScheme = M3Scheme{
	Dark:                    false,
	Classic:                 true,
	Primary:                 ui.RGB(0x41, 0x5F, 0x91),
	OnPrimary:               ui.RGB(0xFF, 0xFF, 0xFF),
	PrimaryContainer:        ui.RGB(0xD6, 0xE3, 0xFF),
	OnPrimaryContainer:      ui.RGB(0x28, 0x47, 0x77),
	Secondary:               ui.RGB(0x56, 0x5F, 0x71),
	OnSecondary:             ui.RGB(0xFF, 0xFF, 0xFF),
	SecondaryContainer:      ui.RGB(0xDA, 0xE2, 0xF9),
	OnSecondaryContainer:    ui.RGB(0x3E, 0x47, 0x59),
	Tertiary:                ui.RGB(0x70, 0x55, 0x75),
	OnTertiary:              ui.RGB(0xFF, 0xFF, 0xFF),
	TertiaryContainer:       ui.RGB(0xFA, 0xD8, 0xFD),
	OnTertiaryContainer:     ui.RGB(0x57, 0x3E, 0x5C),
	Error:                   ui.RGB(0xBA, 0x1A, 0x1A),
	OnError:                 ui.RGB(0xFF, 0xFF, 0xFF),
	ErrorContainer:          ui.RGB(0xFF, 0xDA, 0xD6),
	OnErrorContainer:        ui.RGB(0x93, 0x00, 0x0A),
	Background:              ui.RGB(0xF9, 0xF9, 0xFF),
	OnBackground:            ui.RGB(0x19, 0x1C, 0x20),
	Surface:                 ui.RGB(0xF9, 0xF9, 0xFF),
	OnSurface:               ui.RGB(0x19, 0x1C, 0x20),
	SurfaceVariant:          ui.RGB(0xE0, 0xE2, 0xEC),
	OnSurfaceVariant:        ui.RGB(0x44, 0x47, 0x4E),
	Outline:                 ui.RGB(0x74, 0x77, 0x7F),
	OutlineVariant:          ui.RGB(0xC4, 0xC6, 0xD0),
	SurfaceContainerLowest:  ui.RGB(0xFF, 0xFF, 0xFF),
	SurfaceContainerLow:     ui.RGB(0xF3, 0xF3, 0xFA),
	SurfaceContainer:        ui.RGB(0xED, 0xED, 0xF4),
	SurfaceContainerHigh:    ui.RGB(0xE7, 0xE8, 0xEE),
	SurfaceContainerHighest: ui.RGB(0xE2, 0xE2, 0xE9),
}

// ClassicDarkScheme 1:1 对齐 2.7.26 classic/ClassicColors.kt（经典深色）。
var ClassicDarkScheme = M3Scheme{
	Dark:                    true,
	Classic:                 true,
	Primary:                 ui.RGB(0xAA, 0xC7, 0xFF),
	OnPrimary:               ui.RGB(0x0A, 0x30, 0x5F),
	PrimaryContainer:        ui.RGB(0x28, 0x47, 0x77),
	OnPrimaryContainer:      ui.RGB(0xD6, 0xE3, 0xFF),
	Secondary:               ui.RGB(0xBE, 0xC6, 0xDC),
	OnSecondary:             ui.RGB(0x28, 0x31, 0x41),
	SecondaryContainer:      ui.RGB(0x3E, 0x47, 0x59),
	OnSecondaryContainer:    ui.RGB(0xDA, 0xE2, 0xF9),
	Tertiary:                ui.RGB(0xDD, 0xBC, 0xE0),
	OnTertiary:              ui.RGB(0x3F, 0x28, 0x44),
	TertiaryContainer:       ui.RGB(0x57, 0x3E, 0x5C),
	OnTertiaryContainer:     ui.RGB(0xFA, 0xD8, 0xFD),
	Error:                   ui.RGB(0xFF, 0xB4, 0xAB),
	OnError:                 ui.RGB(0x69, 0x00, 0x05),
	ErrorContainer:          ui.RGB(0x93, 0x00, 0x0A),
	OnErrorContainer:        ui.RGB(0xFF, 0xDA, 0xD6),
	Background:              ui.RGB(0x11, 0x13, 0x18),
	OnBackground:            ui.RGB(0xE2, 0xE2, 0xE9),
	Surface:                 ui.RGB(0x11, 0x13, 0x18),
	OnSurface:               ui.RGB(0xE2, 0xE2, 0xE9),
	SurfaceVariant:          ui.RGB(0x44, 0x47, 0x4E),
	OnSurfaceVariant:        ui.RGB(0xC4, 0xC6, 0xD0),
	Outline:                 ui.RGB(0x8E, 0x90, 0x99),
	OutlineVariant:          ui.RGB(0x44, 0x47, 0x4E),
	SurfaceContainerLowest:  ui.RGB(0x0C, 0x0E, 0x13),
	SurfaceContainerLow:     ui.RGB(0x19, 0x1C, 0x20),
	SurfaceContainer:        ui.RGB(0x1D, 0x20, 0x24),
	SurfaceContainerHigh:    ui.RGB(0x28, 0x2A, 0x2F),
	SurfaceContainerHighest: ui.RGB(0x33, 0x35, 0x3A),
}

// PresetThemeSeed 1:1 来自 ThemeScreen.kt lines 99-103 全部 10 种官方预置种子色。
type PresetThemeSeed struct {
	Key        string
	Label      string
	Swatch     ui.Color
	LightPri   ui.Color
	LightCont  ui.Color
	LightOnC   ui.Color
	DarkPri    ui.Color
	DarkCont   ui.Color
	DarkOnC    ui.Color
	LightCheck bool
}

var PresetThemeSeeds = []PresetThemeSeed{
	{Key: "blue", Label: "云取蓝", Swatch: ui.RGB(0x00, 0x69, 0xE0), LightPri: ui.RGB(0x00, 0x69, 0xE0), LightCont: ui.RGB(0xD9, 0xEC, 0xFF), LightOnC: ui.RGB(0x00, 0x4A, 0x99), DarkPri: ui.RGB(0x0A, 0x84, 0xFF), DarkCont: ui.RGB(0x00, 0x3B, 0x66), DarkOnC: ui.RGB(0xD2, 0xE8, 0xFF)},
	{Key: "indigo", Label: "靛蓝", Swatch: ui.RGB(0x3F, 0x51, 0xB5), LightPri: ui.RGB(0x3F, 0x51, 0xB5), LightCont: ui.RGB(0xDF, 0xE0, 0xFF), LightOnC: ui.RGB(0x00, 0x11, 0x59), DarkPri: ui.RGB(0xBC, 0xC2, 0xFF), DarkCont: ui.RGB(0x24, 0x37, 0x9C), DarkOnC: ui.RGB(0xDF, 0xE0, 0xFF)},
	{Key: "purple", Label: "紫色", Swatch: ui.RGB(0x67, 0x50, 0xA4), LightPri: ui.RGB(0x67, 0x50, 0xA4), LightCont: ui.RGB(0xEA, 0xDD, 0xFF), LightOnC: ui.RGB(0x21, 0x00, 0x5D), DarkPri: ui.RGB(0xD0, 0xBC, 0xFF), DarkCont: ui.RGB(0x4F, 0x37, 0x8B), DarkOnC: ui.RGB(0xEA, 0xDD, 0xFF)},
	{Key: "pink", Label: "玫红", Swatch: ui.RGB(0xC2, 0x18, 0x5B), LightPri: ui.RGB(0xB4, 0x1C, 0x58), LightCont: ui.RGB(0xFF, 0xD9, 0xE2), LightOnC: ui.RGB(0x3E, 0x00, 0x1D), DarkPri: ui.RGB(0xFF, 0xB1, 0xC8), DarkCont: ui.RGB(0x8D, 0x00, 0x42), DarkOnC: ui.RGB(0xFF, 0xD9, 0xE2)},
	{Key: "red", Label: "红色", Swatch: ui.RGB(0xB3, 0x26, 0x1E), LightPri: ui.RGB(0xB3, 0x26, 0x1E), LightCont: ui.RGB(0xFF, 0xDA, 0xD6), LightOnC: ui.RGB(0x41, 0x00, 0x02), DarkPri: ui.RGB(0xFF, 0xB4, 0xAB), DarkCont: ui.RGB(0x93, 0x00, 0x0A), DarkOnC: ui.RGB(0xFF, 0xDA, 0xD6)},
	{Key: "orange", Label: "橙色", Swatch: ui.RGB(0xF4, 0x63, 0x1C), LightPri: ui.RGB(0xAE, 0x3B, 0x00), LightCont: ui.RGB(0xFF, 0xDB, 0xCD), LightOnC: ui.RGB(0x3A, 0x0E, 0x00), DarkPri: ui.RGB(0xFF, 0xB5, 0x99), DarkCont: ui.RGB(0x84, 0x2B, 0x00), DarkOnC: ui.RGB(0xFF, 0xDB, 0xCD)},
	{Key: "gold", Label: "金黄", Swatch: ui.RGB(0xF9, 0xA8, 0x25), LightPri: ui.RGB(0x85, 0x54, 0x00), LightCont: ui.RGB(0xFF, 0xDD, 0xB4), LightOnC: ui.RGB(0x2A, 0x18, 0x00), DarkPri: ui.RGB(0xFF, 0xB9, 0x51), DarkCont: ui.RGB(0x65, 0x3E, 0x00), DarkOnC: ui.RGB(0xFF, 0xDD, 0xB4), LightCheck: true},
	{Key: "green", Label: "绿色", Swatch: ui.RGB(0x38, 0x76, 0x1D), LightPri: ui.RGB(0x35, 0x6A, 0x1B), LightCont: ui.RGB(0xB5, 0xF3, 0x92), LightOnC: ui.RGB(0x0A, 0x21, 0x00), DarkPri: ui.RGB(0x9A, 0xD6, 0x79), DarkCont: ui.RGB(0x1D, 0x51, 0x03), DarkOnC: ui.RGB(0xB5, 0xF3, 0x92)},
	{Key: "teal", Label: "青色", Swatch: ui.RGB(0x00, 0x89, 0x7B), LightPri: ui.RGB(0x00, 0x6A, 0x60), LightCont: ui.RGB(0x74, 0xF8, 0xE5), LightOnC: ui.RGB(0x00, 0x20, 0x1C), DarkPri: ui.RGB(0x53, 0xDB, 0xC9), DarkCont: ui.RGB(0x00, 0x50, 0x48), DarkOnC: ui.RGB(0x74, 0xF8, 0xE5)},
	{Key: "sky", Label: "天蓝", Swatch: ui.RGB(0x02, 0x88, 0xD1), LightPri: ui.RGB(0x00, 0x64, 0x97), LightCont: ui.RGB(0xCC, 0xE5, 0xFF), LightOnC: ui.RGB(0x00, 0x1E, 0x31), DarkPri: ui.RGB(0x92, 0xCC, 0xFF), DarkCont: ui.RGB(0x00, 0x4B, 0x73), DarkOnC: ui.RGB(0xCC, 0xE5, 0xFF)},
}

func parseHexColor(raw string) (ui.Color, bool) {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(raw, "#"), "0x"))
	if len(s) == 8 {
		s = s[2:]
	}
	if len(s) != 6 {
		return ui.Color{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return ui.Color{}, false
	}
	return ui.RGB(uint8((v>>16)&0xFF), uint8((v>>8)&0xFF), uint8(v&0xFF)), true
}

func mixRGB(a, b ui.Color, t float32) ui.Color {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	r := uint8(float32(a.R)*(1-t) + float32(b.R)*t)
	g := uint8(float32(a.G)*(1-t) + float32(b.G)*t)
	bl := uint8(float32(a.B)*(1-t) + float32(b.B)*t)
	return ui.RGB(r, g, bl)
}

func applySeedAccent(s M3Scheme, seed ui.Color, dark bool) M3Scheme {
	// 保持中性灰白/纯黑表面（1:1 对齐 Theme.kt SchemeNeutral 修正），仅由种子色生成强调角色。
	if dark {
		s.Primary = mixRGB(seed, ui.RGB(0xFF, 0xFF, 0xFF), 0.42)
		s.OnPrimary = mixRGB(seed, ui.RGB(0x00, 0x00, 0x00), 0.78)
		s.PrimaryContainer = mixRGB(seed, ui.RGB(0x00, 0x00, 0x00), 0.56)
		s.OnPrimaryContainer = mixRGB(seed, ui.RGB(0xFF, 0xFF, 0xFF), 0.78)
	} else {
		s.Primary = mixRGB(seed, ui.RGB(0x00, 0x00, 0x00), 0.12)
		s.OnPrimary = ui.RGB(0xFF, 0xFF, 0xFF)
		s.PrimaryContainer = mixRGB(seed, ui.RGB(0xFF, 0xFF, 0xFF), 0.82)
		s.OnPrimaryContainer = mixRGB(seed, ui.RGB(0x00, 0x00, 0x00), 0.45)
	}
	return s
}

// ResolveMobileSchemeWithDynamic 按 2.7.48 Theme.kt 规则解析 6 套内置方案 + 10 预设/自定义种子色 + Android 12+ 动态色。
func ResolveMobileSchemeWithDynamic(cfg store.Settings, sysDark bool, dyn map[string]string) M3Scheme {
	dark := sysDark
	switch cfg.ThemeMode {
	case store.ThemeLight:
		dark = false
	case store.ThemeDark:
		dark = true
	}
	classic := cfg.UIStyle == "classic"
	var s M3Scheme
	if classic {
		if dark {
			s = ClassicDarkScheme
		} else {
			s = ClassicLightScheme
		}
		if cfg.ContrastLevel == 1 && !dark {
			s.OnSurface = ui.RGB(0x0F, 0x11, 0x16)
			s.OnSurfaceVariant = ui.RGB(0x33, 0x36, 0x3E)
		} else if cfg.ContrastLevel == 2 && !dark {
			s.OnSurface = ui.RGB(0x00, 0x00, 0x00)
			s.OnSurfaceVariant = ui.RGB(0x00, 0x00, 0x00)
		}
	} else {
		switch {
		case dark && cfg.ContrastLevel == 2:
			s = ModernDarkHighContrastScheme
		case dark && cfg.ContrastLevel == 1:
			s = ModernDarkMediumContrastScheme
		case dark:
			s = ModernDarkScheme
		case cfg.ContrastLevel == 2:
			s = ModernLightHighContrastScheme
		case cfg.ContrastLevel == 1:
			s = ModernLightMediumContrastScheme
		default:
			s = ModernLightScheme
		}
	}

	if cfg.DynamicColor && len(dyn) > 0 {
		if c, ok := parseHexColor(dyn["accent1_600"]); ok {
			s = applySeedAccent(s, c, dark)
		}
		if dark {
			if c, ok := parseHexColor(dyn["accent1_200"]); ok {
				s.Primary = c
			}
			if c, ok := parseHexColor(dyn["accent1_800"]); ok {
				s.PrimaryContainer = c
			}
			if c, ok := parseHexColor(dyn["accent1_100"]); ok {
				s.OnPrimaryContainer = c
			}
		} else {
			if c, ok := parseHexColor(dyn["accent1_600"]); ok {
				s.Primary = c
			}
			if c, ok := parseHexColor(dyn["accent1_100"]); ok {
				s.PrimaryContainer = c
			}
			if c, ok := parseHexColor(dyn["accent1_900"]); ok {
				s.OnPrimaryContainer = c
			}
		}
		return s
	}

	if cfg.ThemeColor == "custom" {
		if seed, ok := parseHexColor(cfg.CustomSeedHex); ok {
			return applySeedAccent(s, seed, dark)
		}
	}
	if cfg.ThemeColor != "" && cfg.ThemeColor != "blue" {
		for _, pr := range PresetThemeSeeds {
			if pr.Key == cfg.ThemeColor {
				if dark {
					s.Primary = pr.DarkPri
					s.PrimaryContainer = pr.DarkCont
					s.OnPrimaryContainer = pr.DarkOnC
				} else {
					s.Primary = pr.LightPri
					s.PrimaryContainer = pr.LightCont
					s.OnPrimaryContainer = pr.LightOnC
				}
				break
			}
		}
	}
	return s
}

// ResolveMobileScheme 保持无参缓存兼容签名。
func ResolveMobileScheme(cfg store.Settings, sysDark bool) M3Scheme {
	return ResolveMobileSchemeWithDynamic(cfg, sysDark, nil)
}

func colorAlpha(c ui.Color, a float32) ui.Color {
	return ui.RGBA(c.R, c.G, c.B, a)
}
