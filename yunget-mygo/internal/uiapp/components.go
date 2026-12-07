package uiapp

import (
	"fmt"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
)

func navIcon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	IconLink     = navIcon(`<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>`)
	IconCloud    = navIcon(`<path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/>`)
	IconDownload = navIcon(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/>`)
	IconSettings = navIcon(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.604.852.997 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z"/>`)
	IconFolder   = navIcon(`<path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/>`)
	IconVideo    = navIcon(`<rect x="2" y="4" width="20" height="16" rx="2"/><polygon points="10 9 15 12 10 15 10 9"/>`)
	IconAudio    = navIcon(`<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>`)
	IconImage    = navIcon(`<rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="8.5" cy="8.5" r="1.5"/><polyline points="21 15 16 10 5 21"/>`)
	IconArchive  = navIcon(`<path d="M21 8v13H3V8"/><path d="M1 3h22v5H1z"/><path d="M10 12h4"/>`)
	IconApk      = navIcon(`<rect x="5" y="2" width="14" height="20" rx="2"/><line x1="12" y1="18" x2="12.01" y2="18"/>`)
	IconDoc      = navIcon(`<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/>`)
	IconFile     = navIcon(`<path d="M13 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><polyline points="13 2 13 9 20 9"/>`)
	IconInfo     = navIcon(`<circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/>`)
)

// FileIconFor 按扩展名返回原版对应类型的矢量图标。
func FileIconFor(name string, isDir bool) *ui.SVG {
	if isDir {
		return IconFolder
	}
	dot := len(name) - 1
	for dot >= 0 && name[dot] != '.' {
		dot--
	}
	if dot < 0 {
		return IconFile
	}
	ext := name[dot+1:]
	switch ext {
	case "mp4", "mkv", "avi", "mov", "flv", "webm", "m4s", "ts", "m3u8", "MP4", "MKV":
		return IconVideo
	case "mp3", "flac", "wav", "aac", "ogg", "m4a", "MP3", "FLAC":
		return IconAudio
	case "jpg", "jpeg", "png", "webp", "gif", "bmp", "svg", "JPG", "PNG":
		return IconImage
	case "zip", "rar", "7z", "tar", "gz", "xz", "bz2", "iso", "ZIP", "RAR":
		return IconArchive
	case "apk", "aab", "exe", "msi", "dmg", "APK", "EXE":
		return IconApk
	case "pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "md", "PDF":
		return IconDoc
	default:
		return IconFile
	}
}

// DesktopPill 与 DesktopUiCommon.kt 中 DesktopPill 1:1 一致。
func DesktopPill(c *ui.Context, p Palette, text string) {
	DesktopPillColors(c, text, p.SecondaryContainer, p.OnSecondaryContainer)
}

func DesktopPillColors(c *ui.Context, text string, bg, fg ui.Color) {
	ui.Box(c).Padding(3, 9).Radius(999).Background(bg).Children(func() {
		ui.Text(c, text).FontSize(11).TextColor(fg)
	})
}

// StatusDot 与 DesktopUiCommon.kt 中 StatusDot 1:1 一致。
func StatusDot(c *ui.Context, p Palette, active bool) {
	col := p.OutlineVariant
	if active {
		col = p.Tertiary
	}
	ui.Box(c).Width(8).Height(8).Radius(4).Background(col)
}

// CardSurface 复刻原版 Surface(shape = large/16dp, color = surfaceContainerLow, border = 1dp outlineVariant)。
func CardSurface(c *ui.Context, p Palette, padding float32, body func()) ui.Element {
	return ui.Column(c).FillWidth().Padding(padding).Gap(12).Radius(16).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(body)
}

// DesktopEmptyCard 1:1 复刻 DesktopUiCommon.kt 中 DesktopEmptyCard。
func DesktopEmptyCard(c *ui.Context, p Palette, title, subtitle, actionLabel string, onAction func()) {
	ui.Column(c).FillWidth().Padding(32, 24).Gap(8).Radius(16).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(16).Bold().TextColor(p.OnSurface)
		ui.Text(c, subtitle).FontSize(12).TextColor(p.OnSurfaceVariant)
		if actionLabel != "" && onAction != nil {
			ui.Box(c).Height(4)
			if TonalButton(c.Key("empty-act"), p, actionLabel).Clicked() {
				onAction()
			}
		}
	})
}

// FilterChip 1:1 复刻 Material3 FilterChip 样式。
func FilterChip(c *ui.Context, p Palette, label string, selected bool) ui.Element {
	bg := p.Surface
	fg := p.OnSurfaceVariant
	bd := p.OutlineVariant
	if selected {
		bg = p.PrimaryContainer
		fg = p.OnPrimaryContainer
		bd = p.Primary
	}
	btn := ui.ButtonBase(c).Padding(6, 12).Radius(8).Background(bg).Border(1, bd).Children(func() {
		txt := ui.Text(c, label).FontSize(12).TextColor(fg)
		if selected {
			txt.Bold()
		}
	})
	return btn
}

// TonalButton 1:1 复刻 Material3 FilledTonalButton。
func TonalButton(c *ui.Context, p Palette, label string) ui.Element {
	return ui.ButtonBase(c).Padding(8, 16).Radius(20).Background(p.SecondaryContainer).Children(func() {
		ui.Text(c, label).FontSize(13).Bold().TextColor(p.OnSecondaryContainer)
	})
}

// DangerBtn 1:1 复刻 Material3 危险操作按钮。
func DangerBtn(c *ui.Context, p Palette, label string) ui.Element {
	return ui.ButtonBase(c).Padding(8, 16).Radius(20).Background(p.ErrorContainer).Border(1, p.Error).Children(func() {
		ui.Text(c, label).FontSize(13).Bold().TextColor(p.OnErrorContainer)
	})
}

// OutlinedBtn 1:1 复刻 Material3 OutlinedButton。
func OutlinedBtn(c *ui.Context, p Palette, label string) ui.Element {
	return ui.ButtonBase(c).Padding(8, 14).Radius(20).Background(p.Surface).Border(1, p.OutlineVariant).Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(p.Primary)
	})
}

// PrimaryBtn 1:1 复刻 Material3 Filled Button。
func PrimaryBtn(c *ui.Context, p Palette, label string) ui.Element {
	return ui.ButtonBase(c).Padding(9, 18).Radius(20).Background(p.Primary).Children(func() {
		ui.Text(c, label).FontSize(13).Bold().TextColor(p.OnPrimary)
	})
}

// HDivider 1:1 复刻 HorizontalDivider。
func HDivider(c *ui.Context, p Palette) {
	ui.Box(c).FillWidth().Height(1).Background(p.OutlineVariant)
}

// SettingsSection 1:1 复刻 shared-ui SettingsSection。
func SettingsSection(c *ui.Context, p Palette, title, description string, body func()) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			ui.Text(c, title).FontSize(15).Bold().TextColor(p.OnSurface)
			if description != "" {
				ui.Text(c, description).FontSize(12).TextColor(p.OnSurfaceVariant)
			}
		})
		ui.Column(c).FillWidth().Padding(16).Gap(12).Radius(16).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(body)
	})
}

// ToggleRow 1:1 复刻 DesktopSettingsTab.kt ToggleRow。
func ToggleRow(c *ui.Context, p Palette, key, title, subtitle string, val *bool) bool {
	changed := false
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(14).Bold().TextColor(p.OnSurface)
			ui.Text(c, subtitle).FontSize(12).TextColor(p.OnSurfaceVariant)
		})
		if ui.Switch(c.Key(key), val).Label(title).Changed() {
			changed = true
		}
	})
	return changed
}

// StepperRow 1:1 复刻 DesktopSettingsTab.kt StepperRow。
func StepperRow(c *ui.Context, p Palette, key, title, subtitle string, value, minVal, maxVal, step int, unit string, onChange func(int)) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(14).Bold().TextColor(p.OnSurface)
			ui.Text(c, subtitle).FontSize(12).TextColor(p.OnSurfaceVariant)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if OutlinedBtn(c.Key(key+"-dec"), p, "−").Disabled(value <= minVal).Clicked() {
				nv := value - step
				if nv < minVal {
					nv = minVal
				}
				onChange(nv)
			}
			ui.Text(c, fmt.Sprintf("%d %s", value, unit)).FontSize(13).Bold().Width(72).TextAlign(ui.Center)
			if OutlinedBtn(c.Key(key+"-inc"), p, "+").Disabled(value >= maxVal).Clicked() {
				nv := value + step
				if nv > maxVal {
					nv = maxVal
				}
				onChange(nv)
			}
		})
	})
}

func FormatBytes(b int64) string {
	if b <= 0 {
		return "--"
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v := float64(b)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

func FormatSpeed(bps uint64) string {
	if bps == 0 {
		return "0 B/s"
	}
	return FormatBytes(int64(bps)) + "/s"
}

func FormatETA(sec int64) string {
	if sec < 0 {
		return "--"
	}
	if sec < 60 {
		return fmt.Sprintf("%d 秒", sec)
	}
	if sec < 3600 {
		return fmt.Sprintf("%d 分 %d 秒", sec/60, sec%60)
	}
	return fmt.Sprintf("%d 时 %d 分", sec/3600, (sec%3600)/60)
}
