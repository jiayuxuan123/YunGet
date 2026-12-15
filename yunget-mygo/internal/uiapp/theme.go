package uiapp

import (
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
)

// Palette 与 shared-ui/src/main/kotlin/com/yunget/app/ui/theme/AstryxPalette.kt 1:1 逐色值对齐！
type Palette struct {
	Dark                    bool
	Primary                 ui.Color
	OnPrimary               ui.Color
	PrimaryContainer        ui.Color
	OnPrimaryContainer      ui.Color
	Secondary               ui.Color
	SecondaryContainer      ui.Color
	OnSecondaryContainer    ui.Color
	Tertiary                ui.Color
	TertiaryContainer       ui.Color
	OnTertiaryContainer     ui.Color
	Error                   ui.Color
	ErrorContainer          ui.Color
	OnErrorContainer        ui.Color
	Background              ui.Color
	OnBackground            ui.Color
	Surface                 ui.Color
	OnSurface               ui.Color
	OnSurfaceVariant        ui.Color
	Outline                 ui.Color
	OutlineVariant          ui.Color
	SurfaceContainerLow     ui.Color
	SurfaceContainer        ui.Color
	SurfaceContainerHigh    ui.Color
	SurfaceContainerHighest ui.Color
}

var LightPalette = Palette{
	Dark:                    false,
	Primary:                 ui.RGB(0x00, 0x69, 0xE0),
	OnPrimary:               ui.RGB(0xFF, 0xFF, 0xFF),
	PrimaryContainer:        ui.RGB(0xD9, 0xEC, 0xFF),
	OnPrimaryContainer:      ui.RGB(0x00, 0x4A, 0x99),
	Secondary:               ui.RGB(0x59, 0x65, 0x77),
	SecondaryContainer:      ui.RGB(0xE4, 0xEC, 0xF6),
	OnSecondaryContainer:    ui.RGB(0x27, 0x35, 0x45),
	Tertiary:                ui.RGB(0x00, 0x7A, 0x6E),
	TertiaryContainer:       ui.RGB(0xA9, 0xF2, 0xE6),
	OnTertiaryContainer:     ui.RGB(0x00, 0x4C, 0x44),
	Error:                   ui.RGB(0xBA, 0x1A, 0x1A),
	ErrorContainer:          ui.RGB(0xFF, 0xDA, 0xD6),
	OnErrorContainer:        ui.RGB(0x93, 0x00, 0x0A),
	Background:              ui.RGB(0xF2, 0xF2, 0xF7),
	OnBackground:            ui.RGB(0x11, 0x11, 0x14),
	Surface:                 ui.RGB(0xFF, 0xFF, 0xFF),
	OnSurface:               ui.RGB(0x11, 0x11, 0x14),
	OnSurfaceVariant:        ui.RGB(0x62, 0x62, 0x6A),
	Outline:                 ui.RGB(0x8E, 0x8E, 0x93),
	OutlineVariant:          ui.RGB(0xD8, 0xD8, 0xDE),
	SurfaceContainerLow:     ui.RGB(0xFF, 0xFF, 0xFF),
	SurfaceContainer:        ui.RGB(0xF7, 0xF7, 0xFA),
	SurfaceContainerHigh:    ui.RGB(0xEC, 0xEC, 0xF1),
	SurfaceContainerHighest: ui.RGB(0xE2, 0xE2, 0xE8),
}

var DarkPalette = Palette{
	Dark:                    true,
	Primary:                 ui.RGB(0x0A, 0x84, 0xFF),
	OnPrimary:               ui.RGB(0x00, 0x15, 0x2B),
	PrimaryContainer:        ui.RGB(0x00, 0x3B, 0x66),
	OnPrimaryContainer:      ui.RGB(0xD2, 0xE8, 0xFF),
	Secondary:               ui.RGB(0xC3, 0xCB, 0xD8),
	SecondaryContainer:      ui.RGB(0x30, 0x38, 0x44),
	OnSecondaryContainer:    ui.RGB(0xDD, 0xE4, 0xEF),
	Tertiary:                ui.RGB(0x6D, 0xDB, 0xCB),
	TertiaryContainer:       ui.RGB(0x00, 0x50, 0x47),
	OnTertiaryContainer:     ui.RGB(0xB6, 0xF5, 0xEA),
	Error:                   ui.RGB(0xFF, 0xB4, 0xAB),
	ErrorContainer:          ui.RGB(0x93, 0x00, 0x0A),
	OnErrorContainer:        ui.RGB(0xFF, 0xDA, 0xD6),
	Background:              ui.RGB(0x00, 0x00, 0x00),
	OnBackground:            ui.RGB(0xF5, 0xF5, 0xF7),
	Surface:                 ui.RGB(0x11, 0x11, 0x13),
	OnSurface:               ui.RGB(0xF5, 0xF5, 0xF7),
	OnSurfaceVariant:        ui.RGB(0xA1, 0xA1, 0xA6),
	Outline:                 ui.RGB(0x63, 0x63, 0x66),
	OutlineVariant:          ui.RGB(0x38, 0x38, 0x3A),
	SurfaceContainerLow:     ui.RGB(0x11, 0x11, 0x13),
	SurfaceContainer:        ui.RGB(0x1C, 0x1C, 0x1E),
	SurfaceContainerHigh:    ui.RGB(0x24, 0x24, 0x26),
	SurfaceContainerHighest: ui.RGB(0x31, 0x31, 0x34),
}

// ClassicLightPalette 与 2.7.26 classic/ClassicColors.kt 1:1 逐色值对齐（经典浅色）。
var ClassicLightPalette = Palette{
	Dark:                    false,
	Primary:                 ui.RGB(0x41, 0x5F, 0x91),
	OnPrimary:               ui.RGB(0xFF, 0xFF, 0xFF),
	PrimaryContainer:        ui.RGB(0xD6, 0xE3, 0xFF),
	OnPrimaryContainer:      ui.RGB(0x28, 0x47, 0x77),
	Secondary:               ui.RGB(0x56, 0x5F, 0x71),
	SecondaryContainer:      ui.RGB(0xDA, 0xE2, 0xF9),
	OnSecondaryContainer:    ui.RGB(0x3E, 0x47, 0x59),
	Tertiary:                ui.RGB(0x70, 0x55, 0x75),
	TertiaryContainer:       ui.RGB(0xFA, 0xD8, 0xFD),
	OnTertiaryContainer:     ui.RGB(0x57, 0x3E, 0x5C),
	Error:                   ui.RGB(0xBA, 0x1A, 0x1A),
	ErrorContainer:          ui.RGB(0xFF, 0xDA, 0xD6),
	OnErrorContainer:        ui.RGB(0x93, 0x00, 0x0A),
	Background:              ui.RGB(0xF9, 0xF9, 0xFF),
	OnBackground:            ui.RGB(0x19, 0x1C, 0x20),
	Surface:                 ui.RGB(0xFF, 0xFF, 0xFF),
	OnSurface:               ui.RGB(0x19, 0x1C, 0x20),
	OnSurfaceVariant:        ui.RGB(0x44, 0x47, 0x4E),
	Outline:                 ui.RGB(0x74, 0x77, 0x7F),
	OutlineVariant:          ui.RGB(0xC4, 0xC6, 0xD0),
	SurfaceContainerLow:     ui.RGB(0xF3, 0xF3, 0xFA),
	SurfaceContainer:        ui.RGB(0xED, 0xED, 0xF4),
	SurfaceContainerHigh:    ui.RGB(0xE7, 0xE8, 0xEE),
	SurfaceContainerHighest: ui.RGB(0xE2, 0xE2, 0xE9),
}

// ClassicDarkPalette 与 app/ui/theme/Color.kt 1:1 逐色值对齐（经典风格 OLED 纯黑深色）。
var ClassicDarkPalette = Palette{
	Dark:                    true,
	Primary:                 ui.RGB(0x0A, 0x84, 0xFF),
	OnPrimary:               ui.RGB(0x00, 0x15, 0x2B),
	PrimaryContainer:        ui.RGB(0x00, 0x3B, 0x66),
	OnPrimaryContainer:      ui.RGB(0xD2, 0xE8, 0xFF),
	Secondary:               ui.RGB(0xC3, 0xCB, 0xD8),
	SecondaryContainer:      ui.RGB(0x30, 0x38, 0x44),
	OnSecondaryContainer:    ui.RGB(0xDD, 0xE4, 0xEF),
	Tertiary:                ui.RGB(0x6D, 0xDB, 0xCB),
	TertiaryContainer:       ui.RGB(0x00, 0x50, 0x47),
	OnTertiaryContainer:     ui.RGB(0xB6, 0xF5, 0xEA),
	Error:                   ui.RGB(0xFF, 0xB4, 0xAB),
	ErrorContainer:          ui.RGB(0x93, 0x00, 0x0A),
	OnErrorContainer:        ui.RGB(0xFF, 0xDA, 0xD6),
	Background:              ui.RGB(0x00, 0x00, 0x00),
	OnBackground:            ui.RGB(0xF5, 0xF5, 0xF7),
	Surface:                 ui.RGB(0x1C, 0x1C, 0x1E),
	OnSurface:               ui.RGB(0xF5, 0xF5, 0xF7),
	OnSurfaceVariant:        ui.RGB(0xA1, 0xA1, 0xA6),
	Outline:                 ui.RGB(0x63, 0x63, 0x66),
	OutlineVariant:          ui.RGB(0x38, 0x38, 0x3A),
	SurfaceContainerLow:     ui.RGB(0x14, 0x14, 0x16),
	SurfaceContainer:        ui.RGB(0x1C, 0x1C, 0x1E),
	SurfaceContainerHigh:    ui.RGB(0x2C, 0x2C, 0x2E),
	SurfaceContainerHighest: ui.RGB(0x3A, 0x3A, 0x3C),
}

func (p Palette) ApplyTo(c *ui.Context) {
	var t *ui.Theme
	if p.Dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t.Background = p.Background
	t.Surface = p.Surface
	t.SurfaceHover = p.SurfaceContainerHigh
	t.SurfacePressed = p.SurfaceContainerHighest
	t.Border = p.OutlineVariant
	t.Text = p.OnSurface
	t.TextMuted = p.OnSurfaceVariant
	t.Accent = p.Primary
	t.AccentText = p.OnPrimary
	t.Danger = p.Error
	t.Success = p.Tertiary
	t.Radius = 8
	c.SetTheme(t)
}
