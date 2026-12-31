package uiapp

import (
	"fmt"
	"strings"
	"time"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
)

func navIcon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	IconLink     = navIcon(`<path d="M9.5 14.5l5-5"/><path d="M11 6.5l1.5-1.5a4 4 0 0 1 5.66 5.66L16.5 12.3"/><path d="M13 17.5l-1.5 1.5a4 4 0 0 1-5.66-5.66L7.5 11.7"/>`)
	IconCloud    = navIcon(`<path d="M17.2 18.5H7.8a4.3 4.3 0 0 1-.8-8.52A5.5 5.5 0 0 1 17.55 10.6a3.95 3.95 0 0 1-.35 7.9Z"/>`)
	IconDownload = navIcon(`<path d="M12 4v11"/><path d="M7.5 11L12 15.5 16.5 11"/><path d="M5 18.5a1.5 1.5 0 0 0 1.5 1.5h11a1.5 1.5 0 0 0 1.5-1.5"/>`)
	IconSettings = navIcon(`<circle cx="12" cy="12" r="3"/><path d="M12 3.2v2.2M12 18.6v2.2M3.2 12h2.2M18.6 12h2.2M5.8 5.8l1.6 1.6M16.6 16.6l1.6 1.6M18.2 5.8l-1.6 1.6M7.4 16.6l-1.6 1.6"/><circle cx="12" cy="12" r="6.7"/>`)
	IconFolder   = navIcon(`<path d="M3.5 7.2A2.2 2.2 0 0 1 5.7 5h3.7l2 2.2h6.9A2.2 2.2 0 0 1 20.5 9.4v7.9a2.2 2.2 0 0 1-2.2 2.2H5.7a2.2 2.2 0 0 1-2.2-2.2Z"/>`)
	IconVideo    = navIcon(`<rect x="2" y="4" width="20" height="16" rx="2"/><polygon points="10 9 15 12 10 15 10 9"/>`)
	IconAudio    = navIcon(`<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>`)
	IconImage    = navIcon(`<rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="8.5" cy="8.5" r="1.5"/><polyline points="21 15 16 10 5 21"/>`)
	IconArchive  = navIcon(`<path d="M21 8v13H3V8"/><path d="M1 3h22v5H1z"/><path d="M10 12h4"/>`)
	IconDisc     = navIcon(`<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="2.6"/>`)
	IconApk      = navIcon(`<path d="M12 3l8 4.5v9L12 21l-8-4.5v-9L12 3z"/><path d="M12 12l8-4.5M12 12v9M12 12L4 7.5"/>`)
	IconApp      = navIcon(`<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M3 9h18"/><path d="M7 6.5h.01M10 6.5h.01"/>`)
	IconDoc      = navIcon(`<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="8" y1="13" x2="16" y2="13"/><line x1="8" y1="17" x2="13" y2="17"/>`)
	IconCode     = navIcon(`<polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/>`)
	IconTorrent  = navIcon(`<circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/><line x1="8.59" y1="13.51" x2="15.42" y2="17.49"/><line x1="15.41" y1="6.51" x2="8.59" y2="10.49"/>`)
	IconFile     = navIcon(`<path d="M13 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><polyline points="13 2 13 9 20 9"/>`)
	IconHistory  = navIcon(`<path d="M3.5 12a8.5 8.5 0 1 0 2.5-6.01L3.5 8.5"/><path d="M3.5 4.5v4h4"/><path d="M12 7.5v4.8l3.2 1.9"/>`)
	IconInfo     = navIcon(`<circle cx="12" cy="12" r="8.5"/><path d="M12 11.2v4.8"/><circle cx="12" cy="8" r="0.6" fill="currentColor"/>`)

	// 原生折角文档与双层文件夹矢量图层（40x40 像素网格）
	fileSheetBodySVG   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40" fill="currentColor"><path d="M9.5 3H25.5L35 12.5V33.5A3.5 3.5 0 0 1 31.5 37H9.5A3.5 3.5 0 0 1 6 33.5V6.5A3.5 3.5 0 0 1 9.5 3Z"/></svg>`))
	fileSheetFoldSVG   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40" fill="currentColor"><path d="M25.5 3V10.5A2 2 0 0 0 27.5 12.5H35Z"/></svg>`))
	fileSheetStrokeSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40" fill="none" stroke="currentColor" stroke-width="1.25" stroke-linejoin="round"><path d="M9.5 3H25.5L35 12.5V33.5A3.5 3.5 0 0 1 31.5 37H9.5A3.5 3.5 0 0 1 6 33.5V6.5A3.5 3.5 0 0 1 9.5 3Z"/><path d="M25.5 3V10.5A2 2 0 0 0 27.5 12.5H35"/></svg>`))
	fileSheetLinesSVG  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40" fill="currentColor"><rect x="10.5" y="10" width="10.5" height="2" rx="1"/><rect x="10.5" y="15" width="16.5" height="2" rx="1"/></svg>`))

	folderBackSVG  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40" fill="currentColor"><path d="M4 11.5A3 3 0 0 1 7 8.5H15.5L18.8 12.2H33A3 3 0 0 1 36 15.2V31A3 3 0 0 1 33 34H7A3 3 0 0 1 4 31Z"/></svg>`))
	folderFrontSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40" fill="currentColor"><path d="M4 15.5A2.5 2.5 0 0 1 6.5 13H33.5A2.5 2.5 0 0 1 36 15.5V31A3 3 0 0 1 33 34H7A3 3 0 0 1 4 31Z"/></svg>`))
	folderEdgeSVG  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40" fill="none" stroke="currentColor" stroke-width="1.15" stroke-linejoin="round"><path d="M4 15.5A2.5 2.5 0 0 1 6.5 13H33.5A2.5 2.5 0 0 1 36 15.5V31A3 3 0 0 1 33 34H7A3 3 0 0 1 4 31Z"/></svg>`))
)

func fileExtLower(name string) string {
	clean := strings.TrimSpace(name)
	if i := strings.LastIndexAny(clean, `/\`); i >= 0 {
		clean = clean[i+1:]
	}
	dot := strings.LastIndexByte(clean, '.')
	if dot <= 0 || dot == len(clean)-1 {
		return ""
	}
	return strings.ToLower(clean[dot+1:])
}

// FileIconFor 按扩展名返回原版对应类型的矢量图标。
func FileIconFor(name string, isDir bool) *ui.SVG {
	if isDir {
		return IconFolder
	}
	switch fileExtLower(name) {
	case "mp4", "mkv", "avi", "mov", "flv", "webm", "m4v", "m4s", "ts", "m3u8", "mpd", "wmv", "rmvb":
		return IconVideo
	case "mp3", "flac", "wav", "aac", "ogg", "opus", "m4a", "wma", "ape":
		return IconAudio
	case "jpg", "jpeg", "png", "webp", "gif", "bmp", "svg", "heic", "avif", "ico", "psd":
		return IconImage
	case "iso", "img":
		return IconDisc
	case "zip", "rar", "7z", "tar", "gz", "tgz", "xz", "bz2", "zst", "jar", "cab":
		return IconArchive
	case "apk", "apks", "xapk", "aab":
		return IconApk
	case "exe", "msi", "dmg", "pkg", "deb", "rpm", "appimage", "msix":
		return IconApp
	case "pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "md", "rtf", "csv", "epub", "mobi":
		return IconDoc
	case "kt", "java", "py", "go", "js", "mjs", "tsx", "jsx", "json", "xml", "yaml", "yml", "html", "css", "c", "cpp", "h", "rs", "sh", "ps1", "sql":
		return IconCode
	case "torrent", "metalink", "meta4":
		return IconTorrent
	default:
		return IconFile
	}
}

// FileIconColors 返回按文件扩展名区分的语义色彩（适配亮/暗主题，响应 GitHub Issue #23）。
func FileIconColors(p Palette, name string, isDir bool) (ui.Color, ui.Color) {
	if isDir {
		if p.Dark {
			return ui.RGB(0x45, 0x2C, 0x07), ui.RGB(0xFB, 0xBF, 0x24)
		}
		return ui.RGB(0xFE, 0xF3, 0xC7), ui.RGB(0xB4, 0x53, 0x09)
	}
	switch fileExtLower(name) {
	case "mp4", "mkv", "avi", "mov", "flv", "webm", "m4v", "m4s", "ts", "m3u8", "mpd", "wmv", "rmvb":
		if p.Dark {
			return ui.RGB(0x4C, 0x0F, 0x1D), ui.RGB(0xFB, 0x71, 0x85)
		}
		return ui.RGB(0xFF, 0xE4, 0xE6), ui.RGB(0xBE, 0x12, 0x3C)
	case "mp3", "flac", "wav", "aac", "ogg", "opus", "m4a", "wma", "ape":
		if p.Dark {
			return ui.RGB(0x34, 0x14, 0x4F), ui.RGB(0xC0, 0x84, 0xFC)
		}
		return ui.RGB(0xF3, 0xE8, 0xFF), ui.RGB(0x7E, 0x22, 0xCE)
	case "jpg", "jpeg", "png", "webp", "gif", "bmp", "svg", "heic", "avif", "ico", "psd":
		if p.Dark {
			return ui.RGB(0x0B, 0x3A, 0x2C), ui.RGB(0x34, 0xD3, 0x99)
		}
		return ui.RGB(0xD1, 0xFA, 0xE5), ui.RGB(0x04, 0x78, 0x57)
	case "zip", "rar", "7z", "tar", "gz", "tgz", "xz", "bz2", "zst", "iso", "jar":
		if p.Dark {
			return ui.RGB(0x4A, 0x20, 0x08), ui.RGB(0xFB, 0x92, 0x3C)
		}
		return ui.RGB(0xFF, 0xED, 0xD5), ui.RGB(0xC2, 0x41, 0x0C)
	case "apk", "apks", "xapk", "aab":
		if p.Dark {
			return ui.RGB(0x0E, 0x3A, 0x1E), ui.RGB(0x4A, 0xDE, 0x80)
		}
		return ui.RGB(0xDC, 0xFC, 0xE7), ui.RGB(0x15, 0x80, 0x3D)
	case "exe", "msi", "dmg", "pkg", "deb", "rpm", "appimage":
		if p.Dark {
			return ui.RGB(0x0C, 0x38, 0x36), ui.RGB(0x2D, 0xD4, 0xBF)
		}
		return ui.RGB(0xCC, 0xFB, 0xF1), ui.RGB(0x0F, 0x76, 0x6E)
	case "pdf":
		if p.Dark {
			return ui.RGB(0x47, 0x12, 0x12), ui.RGB(0xF8, 0x71, 0x71)
		}
		return ui.RGB(0xFE, 0xE2, 0xE2), ui.RGB(0xB9, 0x1C, 0x1C)
	case "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "md", "rtf", "csv", "epub", "mobi":
		if p.Dark {
			return ui.RGB(0x12, 0x28, 0x4D), ui.RGB(0x60, 0xA5, 0xFA)
		}
		return ui.RGB(0xDB, 0xEA, 0xFE), ui.RGB(0x1D, 0x4E, 0xD8)
	case "kt", "java", "py", "go", "js", "mjs", "tsx", "jsx", "json", "xml", "yaml", "yml", "html", "css", "c", "cpp", "h", "rs", "sh", "ps1", "sql":
		if p.Dark {
			return ui.RGB(0x1E, 0x1E, 0x4F), ui.RGB(0x81, 0x8C, 0xF8)
		}
		return ui.RGB(0xE0, 0xE7, 0xFF), ui.RGB(0x43, 0x38, 0xCA)
	case "torrent", "metalink", "meta4":
		if p.Dark {
			return ui.RGB(0x0A, 0x34, 0x42), ui.RGB(0x22, 0xD3, 0xEE)
		}
		return ui.RGB(0xCF, 0xFA, 0xFE), ui.RGB(0x0E, 0x74, 0x90)
	default:
		return p.SurfaceContainerHighest, p.OnSurfaceVariant
	}
}

func fileExtTag(name string) string {
	ext := fileExtLower(name)
	switch ext {
	case "":
		return "FILE"
	case "jpeg":
		return "JPG"
	case "markdown":
		return "MD"
	case "torrent":
		return "BT"
	case "metalink", "meta4":
		return "META"
	case "appimage":
		return "APP"
	case "properties":
		return "CFG"
	}
	var b strings.Builder
	for _, r := range ext {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			if b.Len() == 4 {
				break
			}
		}
	}
	if b.Len() == 0 {
		return "FILE"
	}
	return strings.ToUpper(b.String())
}

func fileTagAccent(p Palette, name string) ui.Color {
	switch fileExtLower(name) {
	case "mp4", "mkv", "avi", "mov", "flv", "webm", "m4v", "m4s", "ts", "m3u8", "mpd", "wmv", "rmvb":
		if p.Dark {
			return ui.RGB(0xCF, 0x4D, 0x6B)
		}
		return ui.RGB(0xBE, 0x34, 0x55)
	case "mp3", "flac", "wav", "aac", "ogg", "opus", "m4a", "wma", "ape":
		if p.Dark {
			return ui.RGB(0x86, 0x61, 0xC2)
		}
		return ui.RGB(0x6D, 0x46, 0xA8)
	case "jpg", "jpeg", "png", "webp", "gif", "bmp", "svg", "heic", "avif", "ico", "psd":
		if p.Dark {
			return ui.RGB(0x2B, 0x94, 0x80)
		}
		return ui.RGB(0x1B, 0x7A, 0x68)
	case "iso", "img", "dmg":
		if p.Dark {
			return ui.RGB(0x53, 0x76, 0xAA)
		}
		return ui.RGB(0x3B, 0x5B, 0x8A)
	case "zip", "rar", "7z", "tar", "gz", "tgz", "xz", "bz2", "zst", "jar", "cab":
		if p.Dark {
			return ui.RGB(0xC9, 0x6F, 0x30)
		}
		return ui.RGB(0xB4, 0x58, 0x1B)
	case "apk", "apks", "xapk", "aab", "apkm":
		if p.Dark {
			return ui.RGB(0x38, 0x96, 0x5F)
		}
		return ui.RGB(0x28, 0x7D, 0x4B)
	case "exe", "msi", "pkg", "deb", "rpm", "appimage", "msix":
		if p.Dark {
			return ui.RGB(0x32, 0x85, 0x96)
		}
		return ui.RGB(0x1F, 0x6B, 0x7A)
	case "pdf":
		if p.Dark {
			return ui.RGB(0xCF, 0x48, 0x48)
		}
		return ui.RGB(0xB9, 0x2E, 0x2E)
	case "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "md", "markdown", "rtf", "csv", "epub", "mobi":
		if p.Dark {
			return ui.RGB(0x46, 0x7B, 0xC7)
		}
		return ui.RGB(0x29, 0x5D, 0xA8)
	case "kt", "kts", "java", "py", "go", "js", "mjs", "tsx", "jsx", "json", "xml", "yaml", "yml", "html", "css", "c", "cpp", "h", "rs", "sh", "ps1", "sql":
		if p.Dark {
			return ui.RGB(0x63, 0x70, 0xC2)
		}
		return ui.RGB(0x48, 0x54, 0xA3)
	case "torrent", "metalink", "meta4":
		if p.Dark {
			return ui.RGB(0x33, 0x8F, 0xA8)
		}
		return ui.RGB(0x1E, 0x73, 0x8A)
	default:
		if p.Dark {
			return ui.RGB(0x69, 0x7A, 0x94)
		}
		return ui.RGB(0x56, 0x65, 0x7A)
	}
}

// FileIconBadge 渲染原生折角文档图标（带底部精炼扩展名色标）或双层文件夹图标。
func FileIconBadge(c *ui.Context, p Palette, name string, isDir bool, boxSize, iconSize float32) {
	if isDir {
		backCol, frontCol, edgeCol := ui.RGB(0xD4, 0x95, 0x35), ui.RGB(0xF2, 0xC0, 0x5C), ui.RGB(0xC4, 0x84, 0x22)
		if p.Dark {
			backCol, frontCol, edgeCol = ui.RGB(0x9E, 0x6E, 0x24), ui.RGB(0xC7, 0x92, 0x38), ui.RGB(0xDD, 0xA7, 0x48)
		}
		ui.Box(c).Width(boxSize).Height(boxSize).Shrink(0).Children(func() {
			ui.Icon(c, folderBackSVG).Absolute().Top(0).Left(0).Size(boxSize, boxSize).TextColor(backCol)
			ui.Icon(c, folderFrontSVG).Absolute().Top(0).Left(0).Size(boxSize, boxSize).TextColor(frontCol)
			ui.Icon(c, folderEdgeSVG).Absolute().Top(0).Left(0).Size(boxSize, boxSize).TextColor(edgeCol)
		})
		return
	}
	paperFill, foldFill, strokeCol, lineCol := ui.RGB(0xFF, 0xFF, 0xFF), ui.RGB(0xE3, 0xEA, 0xF4), ui.RGB(0xC5, 0xD0, 0xE0), ui.RGB(0xD9, 0xE2, 0xEF)
	if p.Dark {
		paperFill, foldFill, strokeCol, lineCol = ui.RGB(0x28, 0x33, 0x45), ui.RGB(0x3B, 0x49, 0x62), ui.RGB(0x48, 0x58, 0x74), ui.RGB(0x3D, 0x4B, 0x63)
	}
	tag := fileExtTag(name)
	tagBg := fileTagAccent(p, name)
	tagW := boxSize * 0.78
	tagH := boxSize * 0.35
	tagLeft := boxSize * 0.04
	tagBottom := boxSize * 0.125
	fontSize := boxSize * 0.235
	if len(tag) >= 4 {
		fontSize = boxSize * 0.205
	}
	if fontSize < 7.5 {
		fontSize = 7.5
	}
	ui.Box(c).Width(boxSize).Height(boxSize).Shrink(0).Children(func() {
		ui.Icon(c, fileSheetBodySVG).Absolute().Top(0).Left(0).Size(boxSize, boxSize).TextColor(paperFill)
		ui.Icon(c, fileSheetFoldSVG).Absolute().Top(0).Left(0).Size(boxSize, boxSize).TextColor(foldFill)
		ui.Icon(c, fileSheetLinesSVG).Absolute().Top(0).Left(0).Size(boxSize, boxSize).TextColor(lineCol)
		ui.Icon(c, fileSheetStrokeSVG).Absolute().Top(0).Left(0).Size(boxSize, boxSize).TextColor(strokeCol)
		ui.Box(c).Absolute().Left(tagLeft).Bottom(tagBottom).Width(tagW).Height(tagH).Radius(boxSize * 0.085).Background(tagBg).Center().Children(func() {
			ui.Text(c, tag).FontSize(fontSize).Bold().TextColor(ui.RGB(255, 255, 255)).MaxLines(1)
		})
	})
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

// Cards group form controls and dialogs via active YunUI cardStyle, cardRadius & borderWidth.
func CardSurface(c *ui.Context, p Palette, padding float32, body func()) ui.Element {
	el := ui.Column(c).FillWidth().Padding(p.ScaledSpace(padding)).Gap(p.ScaledSpace(12))
	return p.ApplyCardChrome(el).Children(body)
}

func DesktopEmptyCard(c *ui.Context, p Palette, title, subtitle, actionLabel string, onAction func()) {
	emptyPanel(c, p, IconFolder, title, subtitle, actionLabel, onAction)
}

func emptyPanel(c *ui.Context, p Palette, icon *ui.SVG, title, subtitle, action string, run func()) {
	ui.Column(c).FillWidth().Padding(46, 24).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(54, 54).Radius(27).Background(p.SurfaceContainer).Center().Children(func() {
			ui.Icon(c, icon).Size(24, 24).TextColor(p.OnSurfaceVariant)
		})
		ui.Text(c, title).FontSize(17).Bold().TextColor(p.OnSurface)
		if subtitle != "" {
			ui.Text(c, subtitle).MaxWidth(460).TextAlign(ui.Center).FontSize(13).TextColor(p.OnSurfaceVariant)
		}
		if run != nil && action != "" {
			ui.Box(c).Height(4)
			if PrimaryBtn(c.Key("empty-act"), p, action).Clicked() {
				run()
			}
		}
	})
}

func FilterChip(c *ui.Context, p Palette, label string, selected bool) ui.Element {
	st := p.EffStyle()
	bg, fg := ui.Transparent, p.OnSurfaceVariant
	if selected {
		bg, fg = p.SurfaceContainerHigh, p.OnSurface
	}
	el := ui.ButtonBase(c).Padding(p.ScaledSpace(6), p.ScaledSpace(11)).Radius(st.ButtonRadius).
		Background(bg).HoverBackground(p.SurfaceContainerHigh).PressScale(0.985)
	return el.Children(func() {
		labelEl := ui.Text(c, label).FontSize(p.ScaledFont(13)).TextColor(fg)
		if selected {
			labelEl.Bold()
		}
	})
}

// SegmentOption 描述一体式分段控件（Segmented Control）中的单个选项。
type SegmentOption struct {
	Key      string
	Label    string
	Selected bool
	OnSelect func()
}

// segMatchKeyType 为每个 SegmentedControl 实例隔离共享滑块标识。
type segMatchKeyType struct{ group string }

// SegmentedControl 渲染极简扁平凹槽分段控件，带原生 GPU 滑块平滑滑移（零厚重阴影）。
func SegmentedControl(c *ui.Context, p Palette, opts []SegmentOption) {
	st := p.EffStyle()
	trackBg := ui.RGB(244, 244, 244)
	activeBg := ui.RGB(255, 255, 255)
	activeBorder := p.OutlineVariant
	if p.Dark {
		trackBg = ui.RGB(26, 26, 26)
		activeBg = ui.RGB(44, 44, 44)
		activeBorder = ui.RGB(60, 60, 60)
	}
	outerR := st.ButtonRadius + 1
	if outerR > 9 {
		outerR = 9
	}
	innerR := outerR - 2
	if innerR < 4 {
		innerR = 4
	}
	groupKey := ""
	if len(opts) > 0 {
		groupKey = opts[0].Key
	}
	matchKey := segMatchKeyType{group: groupKey}
	ui.Row(c).Wrap().AlignItems(ui.Center).Children(func() {
		track := ui.Row(c).Padding(2.5).Gap(2).Radius(outerR).Background(trackBg).Wrap().AlignItems(ui.Center)
		track.Children(func() {
			for _, opt := range opts {
				o := opt
				btn := ui.ButtonBase(c.Key(o.Key)).Padding(p.ScaledSpace(5.5), p.ScaledSpace(12)).Radius(innerR).
					Background(ui.Transparent).PressScale(0.98)
				if !o.Selected {
					btn.HoverBackground(ui.RGBA(p.OnSurface.R, p.OnSurface.G, p.OnSurface.B, 0.045))
				}
				if btn.Children(func() {
					if o.Selected {
						ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Radius(innerR).
							Background(activeBg).Border(1, activeBorder).
							Match(matchKey, 200*time.Millisecond)
					}
					fg := p.OnSurfaceVariant
					if o.Selected {
						fg = p.OnSurface
					}
					t := ui.Text(c, o.Label).FontSize(p.ScaledFont(13)).TextColor(fg)
					if o.Selected {
						t.Bold()
					}
				}).Clicked() && o.OnSelect != nil {
					o.OnSelect()
				}
			}
		})
	})
}

func mixUIColor(a, b ui.Color, t float32) ui.Color {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	lerp := func(x, y uint8) uint8 {
		v := float32(x) + (float32(y)-float32(x))*t
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v + 0.5)
	}
	return ui.RGB(lerp(a.R, b.R), lerp(a.G, b.G), lerp(a.B, b.B))
}

func colorLuma(c ui.Color) float32 {
	return 0.299*float32(c.R) + 0.587*float32(c.G) + 0.114*float32(c.B)
}

func drawPrimaryBevel(el ui.Element, bg ui.Color) {
	isLightFill := colorLuma(bg) > 180
	el.Draw(func(pt *ui.Painter, r ui.Rect) {
		if isLightFill {
			pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y + r.H - 1, W: r.W - 2, H: 1}, ui.RGBA(0, 0, 0, 0.08), 0)
			return
		}
		pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y, W: r.W - 2, H: 1}, ui.RGBA(255, 255, 255, 0.14), 0)
		pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y + r.H - 1, W: r.W - 2, H: 1}, ui.RGBA(0, 0, 0, 0.14), 0)
	})
}

// PrimaryActionColors returns the semantic fill, hover fill, and foreground colors for
// primary buttons and active toggle switches. Default light uses calm slate-ocean blue
// (#33749E); default dark preserves crisp soft-white buttons (#ECEEF1); custom ThemeColor
// or YunUI Studio accents automatically flow through ActionPrimary/Primary.
func PrimaryActionColors(p Palette) (bg, hoverBg, fg ui.Color) {
	switch {
	case p.ActionPrimary.A > 0:
		bg = p.ActionPrimary
		fg = p.OnActionPrimary
	case p.Primary.A > 0:
		bg = p.Primary
		fg = p.OnPrimary
	case p.Dark:
		bg = ui.RGB(236, 238, 241)
		fg = ui.RGB(24, 24, 27)
	default:
		bg = ui.RGB(51, 116, 158)
		fg = ui.RGB(255, 255, 255)
	}
	if fg.A == 0 {
		if colorLuma(bg) > 180 {
			fg = ui.RGB(24, 24, 27)
		} else {
			fg = ui.RGB(255, 255, 255)
		}
	}
	switch {
	case colorLuma(bg) > 180:
		hoverBg = mixUIColor(bg, ui.RGB(255, 255, 255), 0.45)
	case p.Dark:
		hoverBg = mixUIColor(bg, ui.RGB(255, 255, 255), 0.14)
	default:
		hoverBg = mixUIColor(bg, ui.RGB(0, 0, 0), 0.13)
	}
	return bg, hoverBg, fg
}

// CompactSwitch renders a refined 34x18 capsule toggle switch following PrimaryActionColors.
func CompactSwitch(c *ui.Context, p Palette, key string, val *bool, labels ...string) bool {
	cur := val != nil && *val
	trackBg := ui.RGB(216, 221, 228)
	knobCol := ui.RGB(255, 255, 255)
	knobLeft := float32(3)
	if p.Dark {
		trackBg = ui.RGB(58, 61, 68)
		knobCol = ui.RGB(160, 165, 174)
	}
	if cur {
		trackBg, _, knobCol = PrimaryActionColors(p)
		knobLeft = 19
	}
	btn := ui.ButtonBase(c.Key(key)).Width(34).Height(18).Radius(9).Shrink(0).
		Background(trackBg).PressScale(0.95).RoleSwitch(cur)
	if len(labels) > 0 && labels[0] != "" {
		btn.Label(labels[0])
	}
	btn.Children(func() {
		ui.Box(c).Absolute().Top(3).Left(knobLeft).Width(12).Height(12).Radius(6).Background(knobCol)
	})
	if btn.Clicked() {
		if val != nil {
			*val = !*val
		}
		return true
	}
	return false
}

// SlidingTabItem 描述现代滑动分段标签栏中的单项。
type SlidingTabItem struct {
	Key      string
	Label    string
	Count    int
	HasCount bool
	Active   bool
	OnSelect func()
}

// SlidingTabBar 渲染极简柔和滑移标签栏：无单边彩色竖条/蓝线，选中项为纯平实底滑块。
func SlidingTabBar(c *ui.Context, p Palette, matchKey any, items []SlidingTabItem) {
	trackBg := ui.RGBA(p.OnSurface.R, p.OnSurface.G, p.OnSurface.B, 0.045)
	activeBg := ui.RGB(255, 255, 255)
	activeBorder := p.OutlineVariant
	if p.Dark {
		trackBg = ui.RGBA(255, 255, 255, 0.045)
		activeBg = ui.RGB(50, 53, 59)
		activeBorder = ui.RGB(66, 69, 76)
	}
	ui.Row(c).Padding(3).Gap(2).Radius(9).Background(trackBg).AlignItems(ui.Center).Children(func() {
		pillEmitted := false
		for _, item := range items {
			it := item
			btn := ui.ButtonBase(c.Key(it.Key)).Height(28).Padding(0, 12).Radius(6.5).
				Background(ui.Transparent).Center().Label(it.Label).PressScale(0.98)
			if !it.Active {
				btn.HoverBackground(ui.RGBA(p.OnSurface.R, p.OnSurface.G, p.OnSurface.B, 0.045))
			}
			if btn.Children(func() {
				if it.Active && !pillEmitted {
					pillEmitted = true
					ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Radius(6.5).
						Background(activeBg).Border(1, activeBorder).
						Match(matchKey, 200*time.Millisecond)
				}
				fg := p.OnSurfaceVariant
				if it.Active {
					fg = p.OnSurface
				}
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					t := ui.Text(c, it.Label).FontSize(13).TextColor(fg)
					if it.Active {
						t.Bold()
					}
					if it.HasCount {
						ui.Textf(c, "%d", it.Count).FontSize(11.5).TextColor(p.OnSurfaceVariant)
					}
				})
			}).Clicked() && it.OnSelect != nil {
				it.OnSelect()
			}
		}
	})
}

var svgCommonSearch = navIcon(`<circle cx="11" cy="11" r="6.5"/><path d="M16 16l4 4"/>`)

// SearchPillInput 渲染无阴影扁平轻凹槽单边框搜索框（内层 Borderless TextInput，彻底消除双层细线）。
func SearchPillInput(c *ui.Context, p Palette, key string, val *string, placeholder string, width float32) {
	bg := ui.RGB(242, 243, 245)
	if p.Dark {
		bg = ui.RGB(31, 32, 36)
	}
	box := ui.Row(c.Key(key+"-wrap")).Height(34).Shrink(0).Padding(0, 11).Gap(7).Radius(8).
		Background(bg).AlignItems(ui.Center).
		HoverBackground(p.SurfaceContainerHigh)
	if p.Dark {
		box.Border(1, p.OutlineVariant)
	}
	if width > 0 {
		box.Width(width)
	} else {
		box.Grow(1)
	}
	box.Children(func() {
		ui.Icon(c, svgCommonSearch).Size(14.5, 14.5).TextColor(p.OnSurfaceVariant).Shrink(0)
		ui.TextInput(c.Key(key), val).Placeholder(placeholder).Borderless().Grow(1)
	})
}

// GhostBtn 渲染透明无框无影的轻盈文字/图标操作按钮，仅悬停呈现极淡中性底。
func GhostBtn(c *ui.Context, p Palette, icon *ui.SVG, label string) ui.Element {
	return ui.ButtonBase(c).Height(32).Padding(0, 10).Radius(7).
		Background(ui.Transparent).HoverBackground(p.SurfaceContainerHigh).
		PressScale(0.98).Center().Label(label).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).Size(15, 15).TextColor(p.OnSurfaceVariant)
			}
			ui.Text(c, label).FontSize(13).TextColor(p.OnSurfaceVariant)
		})
	})
}

func TonalButton(c *ui.Context, p Palette, label string) ui.Element {
	st := p.EffStyle()
	return ui.ButtonBase(c).Padding(p.ScaledSpace(6.5), p.ScaledSpace(12)).Radius(st.ButtonRadius).
		Background(p.SurfaceContainerHigh).HoverBackground(p.SurfaceContainerHighest).PressScale(0.985).Children(func() {
		ui.Text(c, label).FontSize(p.ScaledFont(13)).Bold().TextColor(p.OnSurface)
	})
}

func DangerBtn(c *ui.Context, p Palette, label string) ui.Element {
	st := p.EffStyle()
	return ui.ButtonBase(c).Padding(p.ScaledSpace(6.5), p.ScaledSpace(12)).Radius(st.ButtonRadius).
		Background(p.ErrorContainer).PressScale(0.985).Children(func() {
		ui.Text(c, label).FontSize(p.ScaledFont(13)).Bold().TextColor(p.OnErrorContainer)
	})
}

func OutlinedBtn(c *ui.Context, p Palette, label string) ui.Element {
	st := p.EffStyle()
	bg := ui.RGB(255, 255, 255)
	hoverBg := ui.RGB(246, 247, 248)
	if p.Dark {
		bg = ui.RGB(46, 48, 53)
		hoverBg = ui.RGB(56, 58, 64)
	}
	el := ui.ButtonBase(c).Padding(p.ScaledSpace(6), p.ScaledSpace(12)).Radius(st.ButtonRadius).
		Background(bg).Border(1, p.OutlineVariant).HoverBackground(hoverBg).PressScale(0.985)
	el.Draw(func(pt *ui.Painter, r ui.Rect) {
		if p.Dark {
			pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y, W: r.W - 2, H: 1}, ui.RGBA(255, 255, 255, 0.07), 0)
		} else {
			pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y + r.H - 1, W: r.W - 2, H: 1}, ui.RGBA(0, 0, 0, 0.11), 0)
		}
	})
	return el.Children(func() {
		ui.Text(c, label).FontSize(p.ScaledFont(13)).TextColor(p.OnSurface)
	})
}

func PrimaryBtn(c *ui.Context, p Palette, label string) ui.Element {
	st := p.EffStyle()
	bg, hoverBg, fg := PrimaryActionColors(p)
	el := ui.ButtonBase(c).Padding(p.ScaledSpace(6.5), p.ScaledSpace(14)).Radius(st.ButtonRadius).
		Background(bg).HoverBackground(hoverBg).PressScale(0.985)
	drawPrimaryBevel(el, bg)
	return el.Children(func() {
		ui.Text(c, label).FontSize(p.ScaledFont(13)).Bold().TextColor(fg)
	})
}

// YunUIProgressBar renders a real progress bar matching the active progressStyle (linear / wave / segmented).
func YunUIProgressBar(c *ui.Context, p Palette, fraction float64, color ui.Color, height float32) {
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	if height <= 0 {
		height = 4
	}
	style := p.EffStyle().ProgressStyle
	switch style {
	case ProgressStyleWave:
		rad := height / 2
		ui.Box(c).Height(height).FillWidth().Radius(rad).Background(p.SurfaceContainerHigh).Draw(func(pt *ui.Painter, r ui.Rect) {
			if fraction > 0 {
				fillW := r.W * float32(fraction)
				if fillW < height {
					fillW = height
				}
				pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, color, rad)
			}
		})
	case ProgressStyleSegmented:
		segH := height + 1
		ui.Box(c).Height(segH).FillWidth().Draw(func(pt *ui.Painter, r ui.Rect) {
			const segments = 10
			gap := float32(3)
			segW := (r.W - gap*float32(segments-1)) / float32(segments)
			if segW < 2 {
				segW = 2
			}
			filledExact := fraction * float64(segments)
			segR := segH * 0.35
			if segR > 3 {
				segR = 3
			}
			for i := 0; i < segments; i++ {
				x := r.X + float32(i)*(segW+gap)
				segRect := ui.Rect{X: x, Y: r.Y, W: segW, H: r.H}
				pt.Fill(segRect, p.SurfaceContainerHighest, segR)
				part := filledExact - float64(i)
				if part >= 1 {
					pt.Fill(segRect, color, segR)
				} else if part > 0.04 {
					pt.Fill(ui.Rect{X: x, Y: r.Y, W: segW * float32(part), H: r.H}, color, segR)
				}
			}
		})
	default: // ProgressStyleLinear — calm crisp flat rounded bar
		h := height
		if h > 5 {
			h = 4.5
		}
		rad := h / 2
		ui.Box(c).Height(h).FillWidth().Radius(rad).Background(p.SurfaceContainerHigh).Draw(func(pt *ui.Painter, r ui.Rect) {
			if fraction > 0 {
				fillW := r.W * float32(fraction)
				if fillW < h {
					fillW = h
				}
				pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, color, rad)
			}
		})
	}
}

func HDivider(c *ui.Context, p Palette) {
	ui.Box(c).FillWidth().Height(1).Background(p.OutlineVariant)
}

func SettingsSection(c *ui.Context, p Palette, title, description string, body func()) {
	if p.EffStyle().CardStyle == CardStyleFlat {
		// Soft layered rounded section inside the floating canvas sheet.
		ui.Column(c).FillWidth().Gap(p.ScaledSpace(8)).Children(func() {
			ui.Text(c, title).FontSize(p.ScaledFont(13.5)).Bold().TextColor(p.OnSurfaceVariant).Padding(0, 2).Tooltip(description)
			ui.Column(c).FillWidth().Padding(p.ScaledSpace(14), p.ScaledSpace(16)).Gap(p.ScaledSpace(12)).
				Radius(10).Background(p.Surface).Border(1, p.OutlineVariant).Children(body)
		})
		return
	}
	ui.Column(c).FillWidth().Gap(p.ScaledSpace(9)).Children(func() {
		ui.Text(c, title).FontSize(p.ScaledFont(16)).Bold().TextColor(p.OnSurface).Tooltip(description)
		sec := ui.Column(c).FillWidth().Padding(p.ScaledSpace(18)).Gap(p.ScaledSpace(14))
		p.ApplyCardChrome(sec).Children(body)
	})
}

// desktopShowSettingHints 由 renderSettingsTab 按 cfg.ShowSettingHints 同步；默认 false，不堆砌冗余副标题。
var desktopShowSettingHints bool

// ToggleRow renders a clean settings row with a compact monochrome switch.
func ToggleRow(c *ui.Context, p Palette, key, title, subtitle string, val *bool) bool {
	changed := false
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			t := ui.Text(c, title).FontSize(13.5).Bold().TextColor(p.OnSurface)
			if subtitle != "" && !desktopShowSettingHints {
				t.Tooltip(subtitle)
			}
			if subtitle != "" && desktopShowSettingHints {
				ui.Text(c, subtitle).FontSize(12).TextColor(p.OnSurfaceVariant)
			}
		})
		if CompactSwitch(c, p, key, val, title) {
			changed = true
		}
	})
	return changed
}

// StepperRow 渲染无框嵌套的色阶一体式紧凑步进控件（[ −  数值  + ]）。
func StepperRow(c *ui.Context, p Palette, key, title, subtitle string, value, minVal, maxVal, step int, unit string, onChange func(int)) {
	trackBg := p.SurfaceContainerHigh
	valBg := p.Surface
	if p.Dark {
		trackBg = p.SurfaceContainerLow
		valBg = p.SurfaceContainerHighest
	}
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			t := ui.Text(c, title).FontSize(14).Bold().TextColor(p.OnSurface)
			if subtitle != "" && !desktopShowSettingHints {
				t.Tooltip(subtitle)
			}
			if subtitle != "" && desktopShowSettingHints {
				ui.Text(c, subtitle).FontSize(12).TextColor(p.OnSurfaceVariant)
			}
		})
		ui.Row(c).Padding(3).Gap(3).Radius(9).Background(trackBg).AlignItems(ui.Center).Children(func() {
			if ui.ButtonBase(c.Key(key+"-dec")).Size(28, 28).Radius(6.5).Center().Background(ui.Transparent).HoverBackground(p.SurfaceContainer).Disabled(value <= minVal).Children(func() {
				col := p.OnSurface
				if value <= minVal {
					col = p.OnSurfaceVariant
				}
				ui.Text(c, "−").FontSize(14).Bold().TextColor(col)
			}).Clicked() {
				nv := value - step
				if nv < minVal {
					nv = minVal
				}
				onChange(nv)
			}
			ui.Box(c).Height(28).Width(72).Radius(6.5).Background(valBg).Center().Children(func() {
				ui.Text(c, fmt.Sprintf("%d %s", value, unit)).FontSize(13).Bold().TextColor(p.OnSurface).TextAlign(ui.Center)
			})
			if ui.ButtonBase(c.Key(key+"-inc")).Size(28, 28).Radius(6.5).Center().Background(ui.Transparent).HoverBackground(p.SurfaceContainer).Disabled(value >= maxVal).Children(func() {
				col := p.OnSurface
				if value >= maxVal {
					col = p.OnSurfaceVariant
				}
				ui.Text(c, "+").FontSize(14).Bold().TextColor(col)
			}).Clicked() {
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
