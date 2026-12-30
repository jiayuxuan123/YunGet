package uiapp

import (
	"fmt"
	"strings"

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
	IconDisc     = navIcon(`<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="2.6"/>`)
	IconApk      = navIcon(`<path d="M12 3l8 4.5v9L12 21l-8-4.5v-9L12 3z"/><path d="M12 12l8-4.5M12 12v9M12 12L4 7.5"/>`)
	IconApp      = navIcon(`<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M3 9h18"/><path d="M7 6.5h.01M10 6.5h.01"/>`)
	IconDoc      = navIcon(`<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="8" y1="13" x2="16" y2="13"/><line x1="8" y1="17" x2="13" y2="17"/>`)
	IconCode     = navIcon(`<polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/>`)
	IconTorrent  = navIcon(`<circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/><line x1="8.59" y1="13.51" x2="15.42" y2="17.49"/><line x1="15.41" y1="6.51" x2="8.59" y2="10.49"/>`)
	IconFile     = navIcon(`<path d="M13 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><polyline points="13 2 13 9 20 9"/>`)
	IconHistory  = navIcon(`<circle cx="12" cy="12" r="9"/><polyline points="12 7 12 12 15.5 14"/>`)
	IconInfo     = navIcon(`<circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/>`)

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
	bg, fg := p.SurfaceContainer, p.OnSurfaceVariant
	if selected {
		bg, fg = p.PrimaryContainer, p.OnPrimaryContainer
	}
	el := ui.ButtonBase(c).Padding(p.ScaledSpace(7), p.ScaledSpace(12)).Radius(st.ButtonRadius).Background(bg).HoverBackground(p.SurfaceContainerHigh)
	if !selected && st.BorderWidth > 0 && st.CardStyle == CardStyleOutlined {
		el.Border(st.BorderWidth, p.OutlineVariant)
	}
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

// SegmentedControl 渲染无框嵌套的色阶凹槽分段控件，并响应当前 YunUI 按钮圆角与密度。
func SegmentedControl(c *ui.Context, p Palette, opts []SegmentOption) {
	st := p.EffStyle()
	trackBg := p.SurfaceContainerHigh
	activeBg := p.Surface
	if p.Dark {
		trackBg = p.SurfaceContainerLow
		activeBg = p.SurfaceContainerHighest
	}
	outerR := st.ButtonRadius
	innerR := outerR - 2
	if innerR < 0 {
		innerR = 0
	}
	ui.Row(c).Wrap().AlignItems(ui.Center).Children(func() {
		track := ui.Row(c).Padding(3).Gap(2).Radius(outerR).Background(trackBg).Wrap().AlignItems(ui.Center)
		if st.CardStyle == CardStyleOutlined && st.BorderWidth > 0 {
			track.Border(st.BorderWidth, p.OutlineVariant)
		}
		track.Children(func() {
			for _, opt := range opts {
				o := opt
				btn := ui.ButtonBase(c.Key(o.Key)).Padding(p.ScaledSpace(6), p.ScaledSpace(13)).Radius(innerR)
				if o.Selected {
					btn.Background(activeBg)
				} else {
					btn.Background(ui.Transparent).HoverBackground(p.SurfaceContainer)
				}
				if btn.Children(func() {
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

func TonalButton(c *ui.Context, p Palette, label string) ui.Element {
	st := p.EffStyle()
	el := ui.ButtonBase(c).Padding(p.ScaledSpace(7), p.ScaledSpace(13)).Radius(st.ButtonRadius).Background(p.PrimaryContainer).HoverBackground(p.SurfaceContainerHighest)
	if st.BorderWidth > 0 {
		el.Border(st.BorderWidth, ui.RGBA(p.Primary.R, p.Primary.G, p.Primary.B, 0.28))
	}
	return el.Children(func() {
		ui.Text(c, label).FontSize(p.ScaledFont(13)).Bold().TextColor(p.Primary)
	})
}

func DangerBtn(c *ui.Context, p Palette, label string) ui.Element {
	st := p.EffStyle()
	return ui.ButtonBase(c).Padding(p.ScaledSpace(7), p.ScaledSpace(13)).Radius(st.ButtonRadius).Background(p.ErrorContainer).Children(func() {
		ui.Text(c, label).FontSize(p.ScaledFont(13)).Bold().TextColor(p.OnErrorContainer)
	})
}

func OutlinedBtn(c *ui.Context, p Palette, label string) ui.Element {
	st := p.EffStyle()
	bg := p.Surface
	if p.Dark {
		bg = p.SurfaceContainerHigh
	}
	el := ui.ButtonBase(c).Padding(p.ScaledSpace(6), p.ScaledSpace(12)).Radius(st.ButtonRadius).Background(bg).HoverBackground(p.SurfaceContainerHighest)
	if st.BorderWidth > 0 {
		el.Border(st.BorderWidth, p.OutlineVariant)
	}
	// WinUI 3 ControlElevationBorderBrush approximation: crisp bottom bevel (light) / top glint (dark).
	el.Draw(func(pt *ui.Painter, r ui.Rect) {
		if p.Dark {
			pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y, W: r.W - 2, H: 1}, ui.RGBA(255, 255, 255, 0.08), 0)
		} else {
			pt.Fill(ui.Rect{X: r.X + 1, Y: r.Y + r.H - 1, W: r.W - 2, H: 1}, ui.RGBA(0, 0, 0, 0.14), 0)
		}
	})
	return el.Children(func() {
		ui.Text(c, label).FontSize(p.ScaledFont(13)).TextColor(p.OnSurface)
	})
}

func PrimaryBtn(c *ui.Context, p Palette, label string) ui.Element {
	st := p.EffStyle()
	return ui.ButtonBase(c).Padding(p.ScaledSpace(7), p.ScaledSpace(14)).Radius(st.ButtonRadius).Background(p.Primary).Children(func() {
		ui.Text(c, label).FontSize(p.ScaledFont(13)).Bold().TextColor(p.OnPrimary)
	})
}

// YunUIProgressBar renders a real progress bar matching the active progressStyle (wave / linear / segmented).
func YunUIProgressBar(c *ui.Context, p Palette, fraction float64, color ui.Color, height float32) {
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	if height <= 0 {
		height = 6
	}
	style := p.EffStyle().ProgressStyle
	switch style {
	case ProgressStyleLinear:
		ui.Box(c).Height(height).FillWidth().Radius(1).Background(p.SurfaceContainerHighest).Draw(func(pt *ui.Painter, r ui.Rect) {
			if fraction > 0 {
				fillW := r.W * float32(fraction)
				if fillW < 2 {
					fillW = 2
				}
				pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, color, 1)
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
	default: // ProgressStyleWave
		rad := height / 2
		ui.Box(c).Height(height).FillWidth().Radius(rad).Background(p.SurfaceContainerHighest).Draw(func(pt *ui.Painter, r ui.Rect) {
			if fraction <= 0 {
				return
			}
			fillW := r.W * float32(fraction)
			if fillW < height {
				fillW = height
			}
			if fillW > r.W {
				fillW = r.W
			}
			pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, color, rad)
			// Subtle luminous flow sheen along upper half & leading edge
			sheen := ui.RGBA(255, 255, 255, 0.28)
			if fillW > height*1.6 {
				pt.Fill(ui.Rect{X: r.X + 2, Y: r.Y + 1, W: fillW - 4, H: r.H * 0.38}, sheen, rad)
			}
			glowW := min(float32(18), fillW*0.35)
			if glowW >= 4 {
				pt.Fill(ui.Rect{X: r.X + fillW - glowW, Y: r.Y, W: glowW, H: r.H}, ui.RGBA(255, 255, 255, 0.22), rad)
			}
		})
	}
}

func HDivider(c *ui.Context, p Palette) {
	ui.Box(c).FillWidth().Height(1).Background(p.OutlineVariant)
}

func SettingsSection(c *ui.Context, p Palette, title, description string, body func()) {
	ui.Column(c).FillWidth().Gap(p.ScaledSpace(9)).Children(func() {
		ui.Text(c, title).FontSize(p.ScaledFont(16)).Bold().TextColor(p.OnSurface).Tooltip(description)
		sec := ui.Column(c).FillWidth().Padding(p.ScaledSpace(18)).Gap(p.ScaledSpace(14))
		p.ApplyCardChrome(sec).Children(body)
	})
}

// desktopShowSettingHints 由 renderSettingsTab 按 cfg.ShowSettingHints 同步；默认 false，不堆砌冗余副标题。
var desktopShowSettingHints bool

// ToggleRow 1:1 复刻 DesktopSettingsTab.kt ToggleRow。
func ToggleRow(c *ui.Context, p Palette, key, title, subtitle string, val *bool) bool {
	changed := false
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
		if ui.Switch(c.Key(key), val).Label(title).Changed() {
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
