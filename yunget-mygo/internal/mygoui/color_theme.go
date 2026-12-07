package mygoui

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	realui "github.com/egoist/mygo/ui"
)

// Color 是 8-bit sRGB 颜色值，避免 Go 结构体字面量触发 mygo 1.0 style.Color 未设置标记的静默陷阱。
type Color struct {
	R, G, B, A uint8
}

var Transparent = Color{R: 0, G: 0, B: 0, A: 0}

func RGB(r, g, b uint8) Color {
	return Color{R: r, G: g, B: b, A: 255}
}

// RGBA 兼容 0..1 浮点透明度与历史 0..255 整型透明度。
func RGBA(r, g, b uint8, a float32) Color {
	var alpha uint8
	switch {
	case a <= 0:
		alpha = 0
	case a <= 1:
		alpha = uint8(math.Round(float64(a * 255)))
	case a >= 255:
		alpha = 255
	default:
		alpha = uint8(math.Round(float64(a)))
	}
	return Color{R: r, G: g, B: b, A: alpha}
}

func Hex(code string) Color {
	return FromStyleColor(s.Hex(code))
}

func ToStyleColor(c Color) s.Color {
	if c.A == 0 && c.R == 0 && c.G == 0 && c.B == 0 {
		return s.Transparent
	}
	return s.RGBA(c.R, c.G, c.B, float32(c.A)/255.0)
}

func FromStyleColor(c s.Color) Color {
	return Color{R: c.R, G: c.G, B: c.B, A: c.A}
}

// Theme 对齐 mygo/ui.Theme 并使用 Color 字段，方便安全构造与双向同步。
type Theme struct {
	Dark               bool
	DisableAutoDimming bool
	Background         Color
	Surface            Color
	SurfaceHover       Color
	SurfacePressed     Color
	Border             Color
	Text               Color
	TextMuted          Color
	Accent             Color
	AccentHover        Color
	AccentPressed      Color
	AccentText         Color
	InactiveAccent     Color
	Danger             Color
	Warning            Color
	Success            Color
	Selection          Color
	Focus              Color
	FocusRingWidth     float32
	FocusRingOffset    float32
	Inverse            Color
	InverseText        Color
	Radius             float32
	TooltipDelay       time.Duration
}

func LightTheme() *Theme {
	return fromRealTheme(realui.LightTheme())
}

func DarkTheme() *Theme {
	return fromRealTheme(realui.DarkTheme())
}

func fromRealTheme(rt *realui.Theme) *Theme {
	if rt == nil {
		rt = realui.LightTheme()
	}
	return &Theme{
		Dark:               rt.Dark,
		DisableAutoDimming: rt.DisableAutoDimming,
		Background:         FromStyleColor(rt.Background),
		Surface:            FromStyleColor(rt.Surface),
		SurfaceHover:       FromStyleColor(rt.SurfaceHover),
		SurfacePressed:     FromStyleColor(rt.SurfacePressed),
		Border:             FromStyleColor(rt.Border),
		Text:               FromStyleColor(rt.Text),
		TextMuted:          FromStyleColor(rt.TextMuted),
		Accent:             FromStyleColor(rt.Accent),
		AccentHover:        FromStyleColor(rt.AccentHover),
		AccentPressed:      FromStyleColor(rt.AccentPressed),
		AccentText:         FromStyleColor(rt.AccentText),
		InactiveAccent:     FromStyleColor(rt.InactiveAccent),
		Danger:             FromStyleColor(rt.Danger),
		Warning:            FromStyleColor(rt.Warning),
		Success:            FromStyleColor(rt.Success),
		Selection:          FromStyleColor(rt.Selection),
		Focus:              FromStyleColor(rt.Focus),
		FocusRingWidth:     rt.FocusRingWidth,
		FocusRingOffset:    rt.FocusRingOffset,
		Inverse:            FromStyleColor(rt.Inverse),
		InverseText:        FromStyleColor(rt.InverseText),
		TooltipDelay:       rt.TooltipDelay,
	}
}

func toRealTheme(t *Theme) *realui.Theme {
	var base *realui.Theme
	if t != nil && t.Dark {
		base = realui.DarkTheme()
	} else {
		base = realui.LightTheme()
	}
	if t == nil {
		return base
	}
	base.Dark = t.Dark
	base.DisableAutoDimming = t.DisableAutoDimming
	base.Background = ToStyleColor(t.Background)
	base.Surface = ToStyleColor(t.Surface)
	base.SurfaceHover = ToStyleColor(t.SurfaceHover)
	base.SurfacePressed = ToStyleColor(t.SurfacePressed)
	base.Border = ToStyleColor(t.Border)
	base.Text = ToStyleColor(t.Text)
	base.TextMuted = ToStyleColor(t.TextMuted)
	base.Accent = ToStyleColor(t.Accent)
	base.AccentHover = ToStyleColor(t.AccentHover)
	base.AccentPressed = ToStyleColor(t.AccentPressed)
	base.AccentText = ToStyleColor(t.AccentText)
	if t.InactiveAccent.A > 0 {
		base.InactiveAccent = ToStyleColor(t.InactiveAccent)
	}
	if t.Danger.A > 0 {
		base.Danger = ToStyleColor(t.Danger)
	}
	if t.Warning.A > 0 {
		base.Warning = ToStyleColor(t.Warning)
	}
	if t.Success.A > 0 {
		base.Success = ToStyleColor(t.Success)
	}
	if t.Selection.A > 0 {
		base.Selection = ToStyleColor(t.Selection)
	}
	base.Focus = ToStyleColor(t.Focus)
	base.FocusRingWidth = t.FocusRingWidth
	base.FocusRingOffset = t.FocusRingOffset
	if t.Inverse.A > 0 {
		base.Inverse = ToStyleColor(t.Inverse)
	}
	if t.InverseText.A > 0 {
		base.InverseText = ToStyleColor(t.InverseText)
	}
	if t.TooltipDelay != 0 {
		base.TooltipDelay = t.TooltipDelay
	}
	return base
}

// 几何、图像、键盘、菜单、Toast 与动画类型别名，直接复用 mygo 1.0 原生类型。
type (
	Rect             = realui.Rect
	Point            = realui.Point
	Size             = realui.Size
	SVG              = realui.SVG
	Bitmap           = realui.Bitmap
	ImageSource      = realui.ImageSource
	Fit              = realui.Fit
	Alignment        = s.Alignment
	Key              = realui.Key
	Modifiers        = realui.Modifiers
	Material         = realui.Material
	Menu             = realui.Menu
	MenuItem         = realui.MenuItem
	MenuPresentation = realui.MenuPresentation
	Toast            = realui.Toast
	ToastParts       = realui.ToastParts
	Animation        = realui.Animation
	Transition       = realui.Transition
	PageTransition   = realui.PageTransition
	NativeWebView    = realui.NativeWebView
	Content          = realui.Content
)

const (
	Contain     = realui.Contain
	Cover       = realui.Cover
	Fill        = realui.FillBox
	FillBox     = realui.FillBox
	ScaleDown   = realui.ScaleDown
	NaturalSize = realui.NaturalSize

	Start        = s.Start
	Center       = s.Center
	End          = s.End
	Stretch      = s.Stretch
	SpaceBetween = s.SpaceBetween
	SpaceAround  = s.SpaceAround

	SystemMenus  = realui.SystemMenus
	PopoverMenus = realui.PopoverMenus

	TransitionNone = realui.PageNone
	TransitionAuto = realui.PageAuto
	TransitionFade = realui.PageFade
	PageAuto       = realui.PageAuto
	PageFade       = realui.PageFade
	PageNone       = realui.PageNone

	Shift = realui.Shift
	Ctrl  = realui.Ctrl
	Alt   = realui.Alt
	Super = realui.Super

	KeyUnknown      = realui.KeyUnknown
	KeyEnter        = realui.KeyEnter
	KeyEscape       = realui.KeyEscape
	KeyBackspace    = realui.KeyBackspace
	KeyTab          = realui.KeyTab
	KeySpace        = realui.KeySpace
	KeyDelete       = realui.KeyDelete
	KeyInsert       = realui.KeyInsert
	KeyHome         = realui.KeyHome
	KeyEnd          = realui.KeyEnd
	KeyPageUp       = realui.KeyPageUp
	KeyPageDown     = realui.KeyPageDown
	KeyLeft         = realui.KeyLeft
	KeyRight        = realui.KeyRight
	KeyUp           = realui.KeyUp
	KeyDown         = realui.KeyDown
	KeyMinus        = realui.KeyMinus
	KeyEqual        = realui.KeyEqual
	Key0            = realui.Key0
	Key1            = realui.Key1
	Key2            = realui.Key2
	Key3            = realui.Key3
	Key4            = realui.Key4
	Key5            = realui.Key5
	Key6            = realui.Key6
	Key7            = realui.Key7
	Key8            = realui.Key8
	Key9            = realui.Key9
	KeyA            = realui.KeyA
	KeyB            = realui.KeyB
	KeyC            = realui.KeyC
	KeyD            = realui.KeyD
	KeyE            = realui.KeyE
	KeyF            = realui.KeyF
	KeyG            = realui.KeyG
	KeyH            = realui.KeyH
	KeyI            = realui.KeyI
	KeyJ            = realui.KeyJ
	KeyK            = realui.KeyK
	KeyL            = realui.KeyL
	KeyM            = realui.KeyM
	KeyN            = realui.KeyN
	KeyO            = realui.KeyO
	KeyP            = realui.KeyP
	KeyQ            = realui.KeyQ
	KeyR            = realui.KeyR
	KeyS            = realui.KeyS
	KeyT            = realui.KeyT
	KeyU            = realui.KeyU
	KeyV            = realui.KeyV
	KeyW            = realui.KeyW
	KeyX            = realui.KeyX
	KeyY            = realui.KeyY
	KeyZ            = realui.KeyZ
	KeyF1           = realui.KeyF1
	KeyF2           = realui.KeyF2
	KeyF3           = realui.KeyF3
	KeyF4           = realui.KeyF4
	KeyF5           = realui.KeyF5
	KeyF6           = realui.KeyF6
	KeyF7           = realui.KeyF7
	KeyF8           = realui.KeyF8
	KeyF9           = realui.KeyF9
	KeyF10          = realui.KeyF10
	KeyF11          = realui.KeyF11
	KeyF12          = realui.KeyF12
)

var (
	Cmd    = realui.Cmd
	Smooth = realui.Smooth
	Snappy = realui.Snappy
	Bouncy = realui.Bouncy
)

// Motion 与 ElementTransition 转换为 mygo 1.0 原生 s.Enter / s.Exit / ui.Animate(&ui.Transition{...})。
type Motion struct {
	Collapse bool
	Opacity  float32
	X        float32
	Y        float32
	Scale    float32
}

type ElementTransition struct {
	Animation Animation
	Enter     *Motion
	Exit      *Motion
	Duration  time.Duration
}

func DecodeImage(data []byte) (ImageSource, error) {
	return realui.DecodeImage(data)
}

func DecodeBitmap(data []byte) (*Bitmap, error) {
	return realui.DecodeBitmap(data)
}

func ParseSVG(data []byte) (*SVG, error) {
	return realui.ParseSVG(data)
}

func MustParseSVG(data []byte) *SVG {
	return realui.MustParseSVG(data)
}
