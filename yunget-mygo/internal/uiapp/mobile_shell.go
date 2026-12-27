package uiapp

import (
	"fmt"
	"strings"
	"time"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	mobile "github.com/jiayuxuan123/yunget-mygo/internal/mygomobile"

	"github.com/jiayuxuan123/yunget-mygo/internal/community"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

type MobileThemePreset struct {
	Key   string
	Label string
	Light ui.Color
	Dark  ui.Color
	TintL ui.Color
	TintD ui.Color
}

var MobileThemePresets = func() []MobileThemePreset {
	out := make([]MobileThemePreset, len(PresetThemeSeeds))
	for i, pr := range PresetThemeSeeds {
		out[i] = MobileThemePreset{
			Key: pr.Key, Label: pr.Label,
			Light: pr.LightPri, Dark: pr.DarkPri,
			TintL: pr.LightCont, TintD: pr.DarkCont,
		}
	}
	return out
}()

func applyMobileThemeColor(p Palette, colorKey string, dark bool) Palette {
	if colorKey == "" {
		colorKey = "blue"
	}
	for _, pr := range PresetThemeSeeds {
		if pr.Key == colorKey {
			if dark {
				onP := bestOnColor(YunUIRGB{pr.DarkPri.R, pr.DarkPri.G, pr.DarkPri.B})
				p.Primary = pr.DarkPri
				p.OnPrimary = ui.RGB(onP.R, onP.G, onP.B)
				p.PrimaryContainer = pr.DarkCont
				p.OnPrimaryContainer = pr.DarkOnC
				p.SecondaryContainer = pr.DarkCont
				p.OnSecondaryContainer = pr.DarkOnC
			} else {
				onP := bestOnColor(YunUIRGB{pr.LightPri.R, pr.LightPri.G, pr.LightPri.B})
				p.Primary = pr.LightPri
				p.OnPrimary = ui.RGB(onP.R, onP.G, onP.B)
				p.PrimaryContainer = pr.LightCont
				p.OnPrimaryContainer = pr.LightOnC
				p.SecondaryContainer = pr.LightCont
				p.OnSecondaryContainer = pr.LightOnC
			}
			return p
		}
	}
	return p
}

// =========================================================================
// 原版 Android Material 3 像素级基础组件（M3Switch / M3ProgressBar / AppChoiceGroup / M3Card）
// =========================================================================

// M3Switch 1:1 复刻 Material 3 Switch（Painter.Draw 满帧 120Hz 弹簧动画，零 Absolute 子节点重排）。
func M3Switch(c *ui.Context, s M3Scheme, key string, val *bool) bool {
	on := *val
	sw := ui.ButtonBase(c.Key(key)).Width(52).Height(32).Radius(16).Clip()
	target := float32(0)
	if on {
		target = 1
	}
	prog := sw.AnimateTo("sw-"+key, target, ui.Snappy)
	trackBg := mixRGB(s.SurfaceVariant, s.Primary, prog)
	borderCol := mixRGB(s.Outline, s.Primary, prog)
	thumbCol := mixRGB(s.Outline, s.OnPrimary, prog)
	sw.Draw(func(p *ui.Painter, r ui.Rect) {
		rad := r.H / 2
		p.Fill(r, borderCol, rad)
		if prog < 0.99 {
			inner := ui.Rect{X: r.X + 2, Y: r.Y + 2, W: r.W - 4, H: r.H - 4}
			p.Fill(inner, trackBg, (r.H-4)/2)
		} else {
			p.Fill(r, trackBg, rad)
		}
		d := 16 + 8*prog
		cx := r.X + 16 + 20*prog
		cy := r.Y + r.H/2
		knob := ui.Rect{X: cx - d/2, Y: cy - d/2, W: d, H: d}
		p.Fill(knob, thumbCol, d/2)
	})
	if sw.Clicked() {
		*val = !on
		return true
	}
	return false
}

// M3ProgressBar 1:1 复刻 Material 3 Expressive 4dp 线性进度条（含 4dp 间隔与右侧 4dp 止点圆点，支持暂停灰态）。
func M3ProgressBar(c *ui.Context, s M3Scheme, ratio float64, activeColor ui.Color) {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	ui.Row(c).FillWidth().Height(4).Gap(4).AlignItems(ui.Center).Children(func() {
		if ratio > 0.01 {
			ui.Box(c).Grow(float32(ratio)).Height(4).Radius(2).Background(activeColor)
		}
		if ratio < 0.99 {
			rem := float32(1 - ratio)
			ui.Row(c).Grow(rem).Height(4).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Grow(1).Height(4).Radius(2).Background(s.SurfaceContainerHighest)
				ui.Box(c).Width(4).Height(4).Radius(2).Background(activeColor)
			})
		}
	})
}

func M3Card(c *ui.Context, s M3Scheme, radius, padding float32, body func()) ui.Element {
	return ui.Column(c).FillWidth().Padding(padding).Gap(10).Radius(radius).Background(s.SurfaceContainerLow).Children(body)
}

func M3TintedCard(c *ui.Context, s M3Scheme, radius, padding float32, body func()) ui.Element {
	return ui.Column(c).FillWidth().Padding(padding).Gap(10).Radius(radius).Background(s.SurfaceContainerLow).Children(body)
}

func M3Divider(c *ui.Context, s M3Scheme, startPad, endPad float32) {
	ui.Box(c).FillWidth().Padding(0, endPad, 0, startPad).Children(func() {
		ui.Box(c).FillWidth().Height(1).Background(colorAlpha(s.OutlineVariant, 0.55))
	})
}

func M3FilledTonalBtn(c *ui.Context, s M3Scheme, icon *ui.SVG, label string) ui.Element {
	btn := ui.ButtonBase(c).Height(44).Padding(0, 16).Radius(12).Background(s.SecondaryContainer).Clip().Center()
	return mobile.Ink(btn).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).Size(18, 18).TextColor(s.OnSecondaryContainer)
			}
			ui.Text(c, label).FontSize(14).TextColor(s.OnSecondaryContainer)
		})
	})
}

func M3PrimaryTonalBtn(c *ui.Context, s M3Scheme, icon *ui.SVG, label string) ui.Element {
	btn := ui.ButtonBase(c).Height(42).Padding(0, 18).Radius(12).Background(s.PrimaryContainer).Clip().Center()
	return mobile.Ink(btn).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).Size(17, 17).TextColor(s.OnPrimaryContainer)
			}
			ui.Text(c, label).FontSize(14).TextColor(s.OnPrimaryContainer)
		})
	})
}

func M3TextBtn(c *ui.Context, s M3Scheme, leftIcon *ui.SVG, label string, rightIcon *ui.SVG) ui.Element {
	btn := ui.ButtonBase(c).Height(42).Padding(0, 10).Radius(10).Clip().Center()
	return mobile.Ink(btn).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if leftIcon != nil {
				ui.Icon(c, leftIcon).Size(18, 18).TextColor(s.Primary)
			}
			ui.Text(c, label).FontSize(14).TextColor(s.Primary)
			if rightIcon != nil {
				ui.Icon(c, rightIcon).Size(18, 18).TextColor(s.Primary)
			}
		})
	})
}

func M3PrimaryBtn(c *ui.Context, s M3Scheme, icon *ui.SVG, label string) ui.Element {
	btn := ui.ButtonBase(c).FillWidth().Height(48).Radius(24).Background(s.Primary).Clip().Center()
	return mobile.Ink(btn).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).Size(19, 19).TextColor(s.OnPrimary)
			}
			ui.Text(c, label).FontSize(15).Bold().TextColor(s.OnPrimary)
		})
	})
}

// AppChoiceGroup 1:1 对齐 2.7.48 AppChoiceGroup.kt：通过 track.Draw 在底层绘制滑块，绝不遮挡前景文字。
func AppChoiceGroup(c *ui.Context, s M3Scheme, keyPrefix string, labels []string, selected int, onSelect func(int)) {
	appChoiceGroupCore(c, s, keyPrefix, labels, selected, float32(selected), false, onSelect)
}

// AppChoiceGroupProgress 支持绑定 PageView.Progress() 的实时跟手分段切换栏（拖拽过程中滑块 1:1 实时同步）。
func AppChoiceGroupProgress(c *ui.Context, s M3Scheme, keyPrefix string, labels []string, selected int, liveProgress float32, onSelect func(int)) {
	appChoiceGroupCore(c, s, keyPrefix, labels, selected, liveProgress, true, onSelect)
}

func appChoiceGroupCore(c *ui.Context, s M3Scheme, keyPrefix string, labels []string, selected int, liveProgress float32, useLive bool, onSelect func(int)) {
	n := len(labels)
	if n == 0 {
		return
	}
	track := ui.Row(c.Key(keyPrefix + "-track")).FillWidth().Padding(4).Gap(4).Radius(14).Background(s.SurfaceContainerHigh)
	pos := liveProgress
	if !useLive {
		pos = track.AnimateTo("ch-"+keyPrefix, float32(selected), ui.Snappy)
	}
	if pos < 0 {
		pos = 0
	} else if maxP := float32(n - 1); pos > maxP {
		pos = maxP
	}
	pillBg := s.SurfaceContainerLowest
	if s.Dark {
		pillBg = s.SurfaceContainerHighest
	}
	track.Draw(func(p *ui.Painter, r ui.Rect) {
		pad := float32(4)
		gap := float32(4)
		innerW := r.W - pad*2
		innerH := r.H - pad*2
		if innerW <= 0 || innerH <= 0 {
			return
		}
		segW := (innerW - gap*float32(n-1)) / float32(n)
		pillX := r.X + pad + pos*(segW+gap)
		pillRect := ui.Rect{X: pillX, Y: r.Y + pad, W: segW, H: innerH}
		if !s.Dark {
			p.Shadow(pillRect, 10, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.08))
		}
		p.Fill(pillRect, pillBg, 10)
	})
	visualIdx := int(pos + 0.5)
	track.Children(func() {
		for i, lbl := range labels {
			idx := i
			active := idx == visualIdx
			btn := ui.ButtonBase(c.Key(fmt.Sprintf("%s-%d", keyPrefix, idx))).Grow(1).Height(40).Padding(0, 6).Radius(10).Clip().Center()
			mobile.Ink(btn).Children(func() {
				t := ui.Text(c, lbl).FontSize(13)
				if active {
					t.Bold().TextColor(s.Primary)
				} else {
					t.TextColor(s.OnSurfaceVariant)
				}
			})
			if btn.Clicked() && onSelect != nil {
				onSelect(idx)
			}
		}
	})
}

// M3SettingsItemEx 1:1 对齐 2.7.48 SettingsScreen.kt（支持水波纹与长按触发隐藏开发菜单）。
func M3SettingsItemEx(c *ui.Context, s M3Scheme, key string, icon *ui.SVG, title, desc, valueText string, showDesc bool) (bool, bool) {
	btn := ui.ButtonBase(c.Key(key)).FillWidth().Padding(13, 16).Radius(12).Clip()
	mobile.Ink(btn).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).Size(22, 22).TextColor(s.OnSurfaceVariant)
			}
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, title).FontSize(15).TextColor(s.OnSurface)
				if showDesc && desc != "" {
					ui.Text(c, desc).FontSize(12).TextColor(s.OnSurfaceVariant)
				}
			})
			if valueText != "" {
				ui.Text(c, valueText).FontSize(13).TextColor(s.OnSurfaceVariant)
			}
			ui.Icon(c, MatChevronRight).Size(19, 19).TextColor(colorAlpha(s.OnSurfaceVariant, 0.72))
		})
	})
	return btn.Clicked(), btn.LongPressed()
}

func M3SettingsItem(c *ui.Context, s M3Scheme, key string, icon *ui.SVG, title, desc, valueText string, showDesc bool) bool {
	clicked, _ := M3SettingsItemEx(c, s, key, icon, title, desc, valueText, showDesc)
	return clicked
}

// M3SettingsSwitchItem 1:1 对齐原版 SettingsItem 带 M3Switch 行
func M3SettingsSwitchItem(c *ui.Context, s M3Scheme, key string, icon *ui.SVG, title, desc string, showDesc bool, val *bool) bool {
	changed := false
	ui.Row(c.Key(key)).FillWidth().Padding(11, 16).Gap(14).AlignItems(ui.Center).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(22, 22).TextColor(s.OnSurfaceVariant)
		}
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(15).TextColor(s.OnSurface)
			if showDesc && desc != "" {
				ui.Text(c, desc).FontSize(12).TextColor(s.OnSurfaceVariant)
			}
		})
		if M3Switch(c, s, key+"-sw", val) {
			changed = true
		}
	})
	return changed
}

// 兼容次级页面调用的薄包装函数（统一使用精确 M3 色阶与 M3Switch）
func mobileCanvasColor(p Palette, dark bool) ui.Color {
	if dark {
		return ModernDarkScheme.Background
	}
	return ModernLightScheme.Background
}

func mobileCardColor(p Palette, dark bool) ui.Color {
	if dark {
		return ModernDarkScheme.SurfaceContainerLow
	}
	return ModernLightScheme.SurfaceContainerLowest
}

func mobileTrackColor(p Palette, dark bool) ui.Color {
	if dark {
		return ModernDarkScheme.SurfaceContainerHigh
	}
	return ModernLightScheme.SurfaceContainerHigh
}

func mobileWhitePillColor(p Palette, dark bool) ui.Color {
	if dark {
		return ModernDarkScheme.SurfaceContainer
	}
	return ModernLightScheme.SurfaceContainerLowest
}

func MobileTonalCard(c *ui.Context, p Palette, dark bool, radius, padding float32, body func()) ui.Element {
	return ui.Column(c).FillWidth().Padding(padding).Gap(12).Radius(radius).Background(mobileCardColor(p, dark)).Children(body)
}

func MobileSegmentedPill(c *ui.Context, p Palette, dark bool, keyPrefix string, labels []string, selectedIdx int, onSelect func(int)) {
	s := ModernLightScheme
	if dark {
		s = ModernDarkScheme
	}
	s.Primary = p.Primary
	s.PrimaryContainer = p.PrimaryContainer
	AppChoiceGroup(c, s, keyPrefix, labels, selectedIdx, onSelect)
}

func MobileFullPillCTA(c *ui.Context, p Palette, label string) ui.Element {
	return ui.ButtonBase(c).FillWidth().Height(48).Radius(24).Background(p.Primary).Center().Children(func() {
		ui.Text(c, label).FontSize(15).TextColor(p.OnPrimary)
	})
}

func MobileTonalPillBtn(c *ui.Context, p Palette, label string) ui.Element {
	return ui.ButtonBase(c).Height(40).Padding(0, 16).Radius(12).Background(p.PrimaryContainer).Center().Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(p.OnPrimaryContainer)
	})
}

func MobileSubtlePillBtn(c *ui.Context, p Palette, dark bool, label string) ui.Element {
	return ui.ButtonBase(c).Height(40).Padding(0, 14).Radius(12).Background(mobileTrackColor(p, dark)).Center().Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(p.OnSurface)
	})
}

func MobileSwitchRow(c *ui.Context, p Palette, key, title, subtitle string, val *bool) bool {
	s := ModernLightScheme
	if p.Dark {
		s = ModernDarkScheme
	}
	s.Primary = p.Primary
	changed := false
	ui.Row(c.Key(key)).FillWidth().Padding(8, 2).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(15).TextColor(p.OnSurface)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12).TextColor(p.OnSurfaceVariant)
			}
		})
		if M3Switch(c, s, key+"-sw", val) {
			changed = true
		}
	})
	return changed
}

func MobileNavRow(c *ui.Context, p Palette, key string, icon *ui.SVG, title, value string) bool {
	btn := ui.ButtonBase(c.Key(key)).FillWidth().Padding(10, 4).Radius(12).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).Size(20, 20).TextColor(p.OnSurfaceVariant)
			}
			ui.Text(c, title).FontSize(15).TextColor(p.OnSurface).Grow(1)
			if value != "" {
				ui.Text(c, value).FontSize(13).TextColor(p.OnSurfaceVariant)
			}
			ui.Icon(c, MatChevronRight).Size(20, 20).TextColor(colorAlpha(p.OnSurfaceVariant, 0.72))
		})
	})
	return btn.Clicked()
}

// =========================================================================
// MainAppBar 1:1 对齐 2.7.48 MainScreen.kt:1646-1739（顶栏 background 无割裂感 + 标题动效 + 书签/分盘并发/社区通知铃铛）
// =========================================================================

func (a *App) openCommunityWebLocked(targetURL string, fromAnnouncement bool) {
	if strings.TrimSpace(targetURL) == "" {
		targetURL = community.BaseURL + "/?embed=app"
	}
	a.communityURL = targetURL
	a.communityFromAnnounce = fromAnnouncement
	if a.communityWebView != nil && !a.communityWebView.IsDestroyed() {
		a.communityWebView.Page().LoadURL(targetURL)
	}
	a.pushMobilePage("community")
}

func (a *App) renderMobileMainAppBar(c *ui.Context, s M3Scheme, tab int) {
	titles := []string{"云取", "网盘", "下载", "设置"}
	title := titles[0]
	if tab >= 0 && tab < len(titles) {
		title = titles[tab]
	}
	unread := a.communityUnread
	if unread == 0 {
		unread = a.unreadAnnouncementCountLocked()
	}
	barH := float32(56)
	titleSize := float32(22)
	if s.Classic {
		barH = 68
		titleSize = 26
	}

	ui.Row(c).FillWidth().Height(barH).Padding(0, 12, 0, 16).Gap(6).AlignItems(ui.Center).Background(s.Background).Children(func() {
		ui.Box(c.Key(fmt.Sprintf("mbar-title-%d", tab))).Grow(1).Transition(ui.ElementTransition{
			Enter:    &ui.Motion{X: 10, Opacity: 0},
			Duration: 180 * time.Millisecond,
		}).Children(func() {
			ui.Text(c, title).FontSize(titleSize).Bold().TextColor(s.OnSurface)
		})

		if tab == TabResolve {
			bmBtn := mobile.Ink(ui.ButtonBase(c.Key("mbar-bm")).Width(42).Height(42).Radius(21).Clip().Center()).Children(func() {
				ui.Icon(c, MatBookmarksDouble).Size(22, 22).TextColor(s.OnSurfaceVariant)
			})
			if bmBtn.Clicked() {
				a.pushMobilePage("bookmarks")
			}
		}

		if tab == TabDownload {
			tuneBtn := mobile.Ink(ui.ButtonBase(c.Key("mbar-tune")).Width(42).Height(42).Radius(21).Clip().Center()).Children(func() {
				ui.Icon(c, MatTuneHoriz).Size(22, 22).TextColor(s.OnSurfaceVariant)
			})
			if tuneBtn.Clicked() {
				a.pushMobilePage("provider_concurrency")
			}
		}

		bell := mobile.Ink(ui.ButtonBase(c.Key(fmt.Sprintf("mbar-bell-%d", tab))).Width(40).Height(40).Radius(20).Background(s.SecondaryContainer).Clip().Center()).Children(func() {
			ui.Box(c).Center().Children(func() {
				ui.Icon(c, MatNotifications).Size(20, 20).TextColor(s.OnSecondaryContainer)
				if unread > 0 {
					ui.Box(c).Absolute().Top(-4).Right(-6).Padding(1, 4).Radius(8).Background(s.Error).Center().Children(func() {
						badge := fmt.Sprintf("%d", unread)
						if unread > 99 {
							badge = "99+"
						}
						ui.Text(c, badge).FontSize(9).Bold().TextColor(s.OnError)
					})
				}
			})
		})
		if bell.Clicked() {
			a.openCommunityWebLocked(community.BaseURL+"/notifications?embed=app", false)
		}
	})
}

// renderMobileSubTopBar 1:1 对齐 2.7.48 二级页顶栏（与根背景无缝融合 + 水波纹返回箭头）。
func (a *App) renderMobileSubTopBar(c *ui.Context, p Palette, title string, onBack func(), right func()) {
	bg := p.Background
	ui.Row(c).FillWidth().Height(56).Padding(0, 12, 0, 6).Gap(6).AlignItems(ui.Center).Background(bg).Children(func() {
		backBtn := mobile.Ink(ui.ButtonBase(c.Key("msub-back-" + title)).Width(44).Height(44).Radius(22).Clip().Center()).Children(func() {
			ui.Icon(c, MatArrowBack).Size(22, 22).TextColor(p.OnSurface)
		})
		if backBtn.Clicked() {
			if onBack != nil {
				onBack()
			} else {
				a.popMobilePage()
			}
		}
		ui.Text(c, title).FontSize(20).Bold().TextColor(p.OnSurface).Grow(1)
		if right != nil {
			right()
		}
	})
}

func (a *App) ensureMobileRouter(motionLevel int) *ui.Router {
	if a.mobileRouter == nil {
		a.mobileRouter = ui.NewRouter("/")
	}
	switch motionLevel {
	case 2:
		a.mobileRouter.Transition = ui.TransitionNone
		a.mobileRouter.Animation = nil
	case 1:
		a.mobileRouter.Transition = ui.TransitionAuto
		a.mobileRouter.Animation = &ui.Animation{Duration: 220 * time.Millisecond}
	default:
		a.mobileRouter.Transition = ui.TransitionAuto
		a.mobileRouter.Animation = &ui.Snappy
	}
	return a.mobileRouter
}

func mobilePageFromPath(p string) string {
	trimmed := strings.Trim(p, "/")
	if trimmed == "" {
		return ""
	}
	parts := strings.Split(trimmed, "/")
	return parts[len(parts)-1]
}

func (a *App) pushMobilePage(page string) {
	r := a.ensureMobileRouter(a.store.Settings().MotionLevel)
	if page == "" {
		a.mobileStack = nil
		for r.CanGoBack() {
			r.Back()
		}
		if r.Path() != "/" {
			r.Replace("/")
		}
		return
	}
	cur := mobilePageFromPath(r.Path())
	if cur == page {
		return
	}
	base := strings.TrimRight(r.Path(), "/")
	nextPath := base + "/" + page
	if base == "" || base == "/" {
		nextPath = "/" + page
	}
	a.mobileStack = append(a.mobileStack, page)
	r.Push(nextPath)
}

func (a *App) popMobilePage() {
	r := a.ensureMobileRouter(a.store.Settings().MotionLevel)
	top := mobilePageFromPath(r.Path())
	if r.CanGoBack() {
		r.Back()
	} else if r.Path() != "/" {
		r.Replace("/")
	}
	if len(a.mobileStack) > 0 {
		a.mobileStack = a.mobileStack[:len(a.mobileStack)-1]
	}
	if top == "inapp_weblogin" {
		a.closeInAppWebLoginLocked()
	}
	if top == "media_preview" {
		a.previewItem = nil
		a.previewImg = nil
		a.previewErr = ""
		a.previewBusy = false
	}
}

func (a *App) currentMobilePage() string {
	if a.mobileRouter != nil {
		return mobilePageFromPath(a.mobileRouter.Path())
	}
	if len(a.mobileStack) == 0 {
		return ""
	}
	return a.mobileStack[len(a.mobileStack)-1]
}

func (a *App) syncMyGoMobileTheme(c *ui.Context, s M3Scheme) {
	base := ui.LightTheme()
	if s.Dark {
		base = ui.DarkTheme()
	}
	base.Dark = s.Dark
	base.Background = s.Background
	base.Surface = s.SurfaceContainerLow
	base.SurfaceHover = s.SurfaceContainerHigh
	base.SurfacePressed = s.SurfaceContainerHighest
	base.Border = s.OutlineVariant
	base.Text = s.OnSurface
	base.TextMuted = s.OnSurfaceVariant
	base.Accent = s.Primary
	base.AccentHover = s.Primary
	base.AccentPressed = s.Primary
	base.AccentText = s.OnPrimary
	base.InactiveAccent = s.Primary
	base.Danger = s.Error
	base.Selection = colorAlpha(s.Primary, 0.24)
	// 移动端触控界面不需要桌面蓝/白焦点框
	base.Focus = ui.Transparent
	base.FocusRingWidth = 0
	base.FocusRingOffset = 0
	base.Inverse = s.OnSurface
	base.InverseText = s.SurfaceContainerLowest
	c.SetTheme(base)
}

func (a *App) renderMobileShell(c *ui.Context, p Palette, cfg store.Settings, dark bool, activeCount int) {
	s := ResolveMobileSchemeWithDynamic(cfg, c.Theme().Dark, a.dynamicColorsCache)
	a.syncMyGoMobileTheme(c, s)
	p.Dark = s.Dark
	p.Primary = s.Primary
	p.OnPrimary = s.OnPrimary
	p.PrimaryContainer = s.PrimaryContainer
	p.OnPrimaryContainer = s.OnPrimaryContainer
	p.SecondaryContainer = s.SecondaryContainer
	p.OnSecondaryContainer = s.OnSecondaryContainer
	p.Background = s.Background
	p.Surface = s.Surface
	p.SurfaceContainerLow = s.SurfaceContainerLow
	p.SurfaceContainer = s.SurfaceContainer
	p.SurfaceContainerHigh = s.SurfaceContainerHigh
	p.SurfaceContainerHighest = s.SurfaceContainerHighest
	p.OnSurface = s.OnSurface
	p.OnSurfaceVariant = s.OnSurfaceVariant
	p.Outline = s.Outline
	p.OutlineVariant = s.OutlineVariant
	p.Error = s.Error
	p.ErrorContainer = s.ErrorContainer
	p.OnErrorContainer = s.OnErrorContainer

	// 真沉浸式状态栏/导航栏：将 c.Root() 背景与系统栏深浅色图标同步到当前主题背景色，零色差割裂。
	a.syncMobileSystemBarsLocked(c, s.Background, s.Dark)

	router := a.ensureMobileRouter(cfg.MotionLevel)

	ui.Box(c).Fill().Background(s.Background).Children(func() {
		if a.webLoginKind != "" && a.webLoginView != nil {
			a.renderMobileInAppWebLoginPage(c, p, s.Dark)
			a.renderMobileToast(c, s)
			return
		}
		if a.previewItem != nil {
			a.renderMobileMediaPreviewPage(c, p, s.Dark)
			a.renderMobileToast(c, s)
			return
		}

		router.View(c, func(r *ui.Route) {
			switch {
			case r.Match("/"):
				ui.Column(c).Fill().Background(s.Background).Children(func() {
					a.renderMobileMainAppBar(c, s, a.currentTab)
					a.renderVersionPolicyBanner(c, p, cfg, true)
					ui.Box(c).Grow(1).FillWidth().Clip().Children(func() {
						if s.Classic {
							a.renderMobileClassicTab(c, s, cfg, a.currentTab)
						} else {
							switch a.currentTab {
							case TabResolve:
								a.renderMobileResolveTab(c, s, cfg)
							case TabDrive:
								a.renderMobileDriveTab(c, s, cfg)
							case TabDownload:
								a.renderMobileDownloadsTab(c, s, cfg)
							case TabSettings:
								a.renderMobileSettingsTab(c, s, cfg)
							}
						}
					})
					a.renderMobileBottomBar(c, s)
				})
			case r.Match("/{rest...}"):
				subPage := mobilePageFromPath(r.Param("rest"))
				ui.Box(c).Fill().Background(s.Background).Children(func() {
					a.renderMobileSubPage(c, p, cfg, s.Dark, subPage)
				})
			}
		}).Fill()

		if a.isPolicyBlockedLocked() {
			if !a.renderVersionPolicyBlockOverlay(c, p, cfg, true) {
				if !a.renderUpdateModal(c, p, cfg) {
					a.renderWebDAVModal(c, p)
				}
			}
			a.renderMobileToast(c, s)
			return
		}

		a.renderMobileGlobalSheets(c, s, cfg)
		if !a.renderUpdateModal(c, p, cfg) {
			a.renderShutdownModal(c, p)
		}
		a.renderMobileToast(c, s)
	})
}

// renderMobileBottomBar 1:1 对齐 2.7.48 PrimaryNavigation.kt（NavigationBar containerColor=surface，胶囊通过 Draw 绘制在图标底层，绝不遮挡图标）。
func (a *App) renderMobileBottomBar(c *ui.Context, s M3Scheme) {
	ui.Column(c).FillWidth().Shrink(0).Background(s.Surface).Children(func() {
		ui.Row(c).FillWidth().Height(74).Padding(6, 8, 8, 8).AlignItems(ui.Center).Children(func() {
			tabs := []struct {
				id      int
				title   string
				icon    *ui.SVG
				selIcon *ui.SVG
			}{
				{TabResolve, "解析", MatLinkHoriz, MatLinkHoriz},
				{TabDrive, "网盘", MatCloud, MatCloudFilled},
				{TabDownload, "下载", MatDownload, MatDownloadFilled},
				{TabSettings, "设置", MatSettings, MatSettingsFilled},
			}
			for _, tb := range tabs {
				t := tb
				sel := a.currentTab == t.id
				btn := mobile.Ink(ui.ButtonBase(c.Key(fmt.Sprintf("mnav-%d", t.id))).Grow(1).FillHeight().Radius(16).Clip().Center()).Children(func() {
					ui.Column(c).AlignItems(ui.Center).Gap(4).Children(func() {
						iconBox := ui.Box(c.Key(fmt.Sprintf("mnav-ic-%d", t.id))).Width(64).Height(32).Center()
						target := float32(0)
						if sel {
							target = 1
						}
						prog := iconBox.AnimateTo(fmt.Sprintf("mnav-pill-%d", t.id), target, ui.Snappy)
						pillCol := s.PrimaryContainer
						if s.Classic {
							pillCol = s.SecondaryContainer
						}
						iconBox.Draw(func(p *ui.Painter, r ui.Rect) {
							if prog <= 0.01 {
								return
							}
							pw := r.W * (0.45 + 0.55*prog)
							px := r.X + (r.W-pw)/2
							p.Fill(ui.Rect{X: px, Y: r.Y, W: pw, H: r.H}, colorAlpha(pillCol, prog), r.H/2)
						})
						iconBox.Children(func() {
							ic := t.icon
							icCol := s.OnSurfaceVariant
							if sel {
								ic = t.selIcon
								icCol = s.Primary
								if s.Classic {
									icCol = s.OnSecondaryContainer
								}
							}
							ui.Icon(c, ic).Size(22, 22).TextColor(icCol)
						})
						txt := ui.Text(c, t.title).FontSize(12)
						if sel {
							txt.Bold().TextColor(s.Primary)
						} else {
							txt.TextColor(s.OnSurfaceVariant)
						}
					})
				})
				if btn.Clicked() {
					a.currentTab = t.id
					a.pushMobilePage("")
				}
			}
		})
	})
}

func (a *App) renderMobileToast(c *ui.Context, s M3Scheme) {
	if a.toastText == "" {
		return
	}
	ui.Box(c).Absolute().Bottom(86).Left(16).Right(16).Padding(12, 16).Radius(12).Background(s.OnSurface).Children(func() {
		ui.Text(c, a.toastText).FontSize(13).TextColor(s.SurfaceContainerLowest)
	})
}

func (a *App) unreadAnnouncementCountLocked() int {
	n := 0
	for _, an := range a.announcements {
		if an.Important && !a.store.IsAnnouncementRead(an.ID) {
			n++
		}
	}
	return n
}

func looksLikeDirectHTTP(raw string) bool {
	s := strings.TrimSpace(strings.ToLower(raw))
	if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		return false
	}
	for _, host := range []string{"pan.quark.cn", "pan.baidu.com", "drive.uc.cn", "pan.xunlei.com", "yun.139.com", "123pan", "123684", "123865", "115.com", "115cdn", "lanzou", "ilanzou", "feijipan", "ctfile", "bilibili.com", "b23.tv", "douyin.com", "xiaohongshu.com", "xhslink.com", "pixiv.net", "github.com"} {
		if strings.Contains(s, host) {
			return false
		}
	}
	return true
}
