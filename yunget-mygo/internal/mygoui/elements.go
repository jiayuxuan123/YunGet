package mygoui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	realui "github.com/egoist/mygo/ui"
)

// BoxShadow 重新导出 mygo/style 的阴影结构。
type BoxShadow = s.BoxShadow

// FluentEaseOut 为克制的四次缓出曲线（1 - (1-t)^4），零弹性过冲，避免界面晃眼。
func FluentEaseOut(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	u := 1 - t
	return 1 - u*u*u*u
}

// Element 封装 mygo 1.0 原生 ui.Element，兼容旧链式布局并开放 1.0 原生 Tooltip/ContextMenu/Hover/Transition 能力。
type Element struct {
	raw        realui.Element
	inp        *realui.TextInputElement
	area       *realui.TextAreaElement
	img        *realui.ImageElement
	ctx        *Context
	key        string
	clicked     bool
	changed     bool
	submitted   bool
	longPressed bool
	overlayEsc  bool
}

func (e Element) Raw() realui.Element {
	return e.raw
}

func (e Element) Style(attrs ...s.Attr) Element {
	e.raw.Style(attrs...)
	return e
}

func (e Element) Width(w float32) Element {
	e.raw.Style(s.Width(w))
	return e
}

func (e Element) Height(h float32) Element {
	e.raw.Style(s.Height(h))
	return e
}

func (e Element) Size(w, h float32) Element {
	e.raw.Style(s.Width(w), s.Height(h))
	return e
}

func (e Element) MinWidth(w float32) Element {
	e.raw.Style(s.MinWidth(s.Px(w)))
	return e
}

func (e Element) MaxWidth(w float32) Element {
	e.raw.Style(s.MaxWidth(w))
	return e
}

func (e Element) MinHeight(h float32) Element {
	e.raw.Style(s.MinHeight(h))
	return e
}

func (e Element) MaxHeight(h float32) Element {
	e.raw.Style(s.MaxHeight(h))
	return e
}

func (e Element) Fill() Element {
	e.raw.Style(s.Width(s.Fill), s.Height(s.Fill))
	return e
}

func (e Element) FillWidth() Element {
	e.raw.Style(s.Width(s.Fill))
	return e
}

func (e Element) FillHeight() Element {
	e.raw.Style(s.Height(s.Fill))
	return e
}

func (e Element) Grow(f float32) Element {
	e.raw.Style(s.Grow(f))
	return e
}

func (e Element) Basis(v float32) Element {
	e.raw.Style(s.Basis(s.Px(v)))
	return e
}

func (e Element) Shrink(f float32) Element {
	if f == 0 {
		e.raw.Style(s.NoShrink(true))
	} else {
		e.raw.Style(s.Shrink(f))
	}
	return e
}

func (e Element) Padding(v ...float32) Element {
	switch len(v) {
	case 1:
		e.raw.Style(s.Padding(v[0]))
	case 2:
		e.raw.Style(s.Padding(v[0], v[1]))
	case 3:
		e.raw.Style(s.Padding(v[0], v[1], v[2]))
	case 4:
		e.raw.Style(s.Padding(v[0], v[1], v[2], v[3]))
	}
	return e
}

func (e Element) Radius(r float32) Element {
	e.raw.Style(s.Radius(r))
	return e
}

func (e Element) Background(c Color) Element {
	e.raw.Style(s.Background(ToStyleColor(c)))
	return e
}

func (e Element) Border(width float32, c Color) Element {
	e.raw.Style(s.BorderWidth(width), s.BorderColor(ToStyleColor(c)))
	return e
}

func (e Element) Gap(g float32) Element {
	e.raw.Style(s.Gap(g))
	return e
}

func (e Element) AlignItems(a Alignment) Element {
	e.raw.Style(s.Align(a))
	return e
}

func (e Element) Justify(a Alignment) Element {
	e.raw.Style(s.Justify(a))
	return e
}

func (e Element) Center() Element {
	e.raw.Style(s.Align(s.Center), s.Justify(s.Center))
	return e
}

func (e Element) Wrap() Element {
	e.raw.Style(s.Wrap(true))
	return e
}

func (e Element) NoWrap() Element {
	e.raw.Style(s.NoWrap(true))
	return e
}

func (e Element) MaxLines(n int) Element {
	e.raw.Style(s.MaxLines(n))
	return e
}

func (e Element) Clip() Element {
	e.raw.Style(s.Overflow(s.Clip))
	return e
}

func (e Element) Scroll() Element {
	e.raw.Style(s.Overflow(s.Scroll))
	return e
}

func (e Element) Absolute() Element {
	e.raw.Style(s.Position(s.Absolute))
	return e
}

func (e Element) Top(v float32) Element {
	e.raw.Style(s.Top(v))
	return e
}

func (e Element) Right(v float32) Element {
	e.raw.Style(s.Right(v))
	return e
}

func (e Element) Bottom(v float32) Element {
	e.raw.Style(s.Bottom(v))
	return e
}

func (e Element) Left(v float32) Element {
	e.raw.Style(s.Left(v))
	return e
}

func (e Element) FontSize(sz float32) Element {
	e.raw.Style(s.FontSize(sz))
	return e
}

func (e Element) Bold() Element {
	e.raw.Style(s.FontWeight(s.Bold))
	return e
}

func (e Element) TextColor(c Color) Element {
	e.raw.Style(s.TextColor(ToStyleColor(c)))
	return e
}

func (e Element) TextAlign(a Alignment) Element {
	e.raw.Style(s.TextAlign(a))
	return e
}

func (e Element) Fit(f Fit) Element {
	if e.img != nil {
		e.img.Fit(f)
	}
	return e
}

func (e Element) Placeholder(text string) Element {
	if e.inp != nil {
		e.inp.Placeholder(text)
	} else if e.area != nil {
		e.area.Placeholder(text)
	}
	return e
}

func (e Element) Password() Element {
	if e.inp != nil {
		e.inp.Password(true)
	}
	return e
}

func (e Element) AutoFocus() Element {
	e.raw.AutoFocus()
	return e
}

func (e Element) Disabled(d bool) Element {
	e.raw.Disabled(d)
	return e
}

func (e Element) Label(text string) Element {
	e.raw.Label(text)
	return e
}

func (e Element) RoleSwitch(checked bool) Element {
	e.raw.Role(realui.RoleSwitch).Checked(checked)
	return e
}

// Tooltip 挂载 mygo 1.0 原生悬停/焦点工具提示。
func (e Element) Tooltip(text string) Element {
	if text != "" {
		e.raw.Tooltip(text)
	}
	return e
}

// TooltipTruncated 挂载 mygo 1.0 原生超长截断自动提示（仅在文本被截断时显示完整内容）。
func (e Element) TooltipTruncated() Element {
	e.raw.TooltipTruncated()
	return e
}

// ContextMenu 挂载 mygo 1.0 原生右键上下文菜单（支持触摸长按与 Shift+F10）。
func (e Element) ContextMenu(build func(m *Menu)) Element {
	if build != nil {
		e.raw.ContextMenu(build)
	}
	return e
}

// PopoverMenu 挂载 mygo 1.0 窗口内按主题绘制的右键菜单。
func (e Element) PopoverMenu(build func(m *Menu)) Element {
	if build != nil {
		e.raw.PopoverMenu(build)
	}
	return e
}

// HoverBackground 利用 mygo 1.0 原生 s.Hover + ui.Animate 实现零重绘悬停高亮。
func (e Element) HoverBackground(c Color) Element {
	e.raw.Style(
		s.Hover(s.Background(ToStyleColor(c))),
		realui.Animate(&realui.Transition{
			Animation: realui.Animation{Duration: 110 * time.Millisecond},
			Colors:    true,
		}),
	)
	return e
}

// HoverBorder 利用 mygo 1.0 原生 s.Hover 悬停边框高亮。
func (e Element) HoverBorder(c Color) Element {
	e.raw.Style(
		s.Hover(s.BorderColor(ToStyleColor(c))),
		realui.Animate(&realui.Transition{
			Animation: realui.Animation{Duration: 110 * time.Millisecond},
			Colors:    true,
		}),
	)
	return e
}

// Shadow 设置元素单层或多层 box-shadow。
func (e Element) Shadow(shadows ...s.BoxShadow) Element {
	if len(shadows) == 0 {
		return e
	}
	e.raw.Style(s.Shadow(shadows[0], shadows[1:]...))
	return e
}

// HoverElevation 组合悬停底色、边框色与阴影过渡，提供细腻的浮层反馈。
func (e Element) HoverElevation(bg, border Color, shadows ...s.BoxShadow) Element {
	attrs := []s.Attr{
		s.Background(ToStyleColor(bg)),
		s.BorderColor(ToStyleColor(border)),
	}
	if len(shadows) > 0 {
		attrs = append(attrs, s.Shadow(shadows[0], shadows[1:]...))
	}
	e.raw.Style(
		s.Hover(attrs...),
		realui.Animate(&realui.Transition{
			Animation: realui.Animation{Duration: 140 * time.Millisecond, Ease: FluentEaseOut},
			Colors:    true,
			Shadow:    true,
		}),
	)
	return e
}

// PressScale 为按压态添加轻盈微缩放反馈。
func (e Element) PressScale(scale float32) Element {
	if scale <= 0 {
		scale = 1
	}
	e.raw.Style(
		s.Pressed(s.Scale(scale)),
		realui.Animate(&realui.Transition{
			Animation: realui.Animation{Duration: 100 * time.Millisecond, Ease: FluentEaseOut},
			Pose:      true,
		}),
	)
	return e
}

// Match 为共享元素（如导航高亮胶囊、分段标签滑块）启用跨帧平滑滑移与尺寸自适应，
// 并设置 PassThrough(true) 防止滑行中的背景装饰层拦截快速点击事件。
func (e Element) Match(key any, dur time.Duration) Element {
	if key == nil {
		return e
	}
	if dur <= 0 {
		dur = 200 * time.Millisecond
	}
	e.raw.PassThrough(true)
	e.raw.Style(realui.Animate(&realui.Transition{
		Animation: realui.Animation{Duration: dur, Ease: FluentEaseOut},
		Colors:    true,
		Radius:    true,
		Shadow:    true,
		Match:     key,
	}))
	return e
}

// AttachMotion 将窗口级持久化 MotionChannel 通过 LivePose/LiveOpacity 绑定到元素上，
// 在 GPU 绘制期直驱位置/缩放/透明度，免疫子树重建与高频状态轮询打断。
func (e Element) AttachMotion(slot string) Element {
	if e.ctx == nil {
		return e
	}
	ch := e.ctx.getOrClaimMotion(slot)
	if ch == nil {
		return e
	}
	e.raw.Style(
		realui.LivePose(realui.AnimatedPose{X: ch.X, Y: ch.Y, Scale: ch.Scale}),
		realui.LiveOpacity(ch.Opacity),
	)
	return e
}

// Borderless 清除 TextInput/TextArea 默认边框、底色与内边距，用于嵌套在自定义圆角搜索框内部。
func (e Element) Borderless() Element {
	e.raw.Style(
		s.BorderWidth(0),
		s.Background(s.Transparent),
		s.Padding(0),
		s.MinHeight(20),
		s.MinWidth(20),
		s.Hover(s.BorderColor(s.Transparent)),
		s.Focused(s.BorderColor(s.Transparent)),
	)
	return e
}

// LinearGradient 使用 Oklab 线性渐变填充元素背景。
func (e Element) LinearGradient(from, to Color, angle float32) Element {
	e.raw.Style(realui.GradientFill(realui.LinearGradient{
		From:  ToStyleColor(from),
		To:    ToStyleColor(to),
		Angle: angle,
		Oklab: true,
	}))
	return e
}

func (e Element) Modal() Element {
	e.raw.Modal()
	return e
}

func (e Element) Material(m Material) Element {
	e.raw.Material(m)
	return e
}

func (e Element) Transition(t ElementTransition) Element {
	anim := t.Animation
	if anim.Duration == 0 && t.Duration > 0 {
		anim.Duration = t.Duration
	}
	tr := &realui.Transition{
		Animation: anim,
		Colors:    true,
		Opacity:   true,
		Radius:    true,
		Pose:      true,
	}
	attrs := []s.Attr{realui.Animate(tr)}
	if t.Enter != nil {
		var enterAttrs []s.Attr
		if t.Enter.Collapse {
			enterAttrs = append(enterAttrs, s.Collapse(true))
		}
		enterAttrs = append(enterAttrs, s.Opacity(t.Enter.Opacity))
		if t.Enter.X != 0 {
			enterAttrs = append(enterAttrs, s.X(t.Enter.X))
		}
		if t.Enter.Y != 0 {
			enterAttrs = append(enterAttrs, s.Y(t.Enter.Y))
		}
		if t.Enter.Scale > 0 && t.Enter.Scale != 1 {
			enterAttrs = append(enterAttrs, s.Scale(t.Enter.Scale))
		}
		attrs = append(attrs, s.Enter(enterAttrs...))
	}
	if t.Exit != nil {
		var exitAttrs []s.Attr
		if t.Exit.Collapse {
			exitAttrs = append(exitAttrs, s.Collapse(true))
		}
		exitAttrs = append(exitAttrs, s.Opacity(t.Exit.Opacity))
		if t.Exit.X != 0 {
			exitAttrs = append(exitAttrs, s.X(t.Exit.X))
		}
		if t.Exit.Y != 0 {
			exitAttrs = append(exitAttrs, s.Y(t.Exit.Y))
		}
		if t.Exit.Scale > 0 && t.Exit.Scale != 1 {
			exitAttrs = append(exitAttrs, s.Scale(t.Exit.Scale))
		}
		attrs = append(attrs, s.Exit(exitAttrs...))
	}
	e.raw.Style(attrs...)
	return e
}

// AnimateTo 提供与原即模式兼容的键值目标平滑值（在测试/普通帧下快速收敛到 target）。
func (e Element) AnimateTo(key string, target float32, _ Animation) float32 {
	if e.ctx == nil || e.ctx.state == nil {
		return target
	}
	st := e.ctx.state
	now := e.ctx.raw.Now()
	slot, ok := st.anims[key]
	if !ok {
		st.anims[key] = &animSlot{value: target, target: target, updated: now}
		return target
	}
	slot.target = target
	if st.inTester || slot.value == target {
		slot.value = target
		slot.updated = now
		return target
	}
	dt := float32(now.Sub(slot.updated).Seconds())
	if dt <= 0 {
		dt = 1.0 / 60.0
	}
	step := dt * 12.0
	if step > 1 {
		step = 1
	}
	slot.value += (target - slot.value) * step
	if abs32(target-slot.value) < 0.01 {
		slot.value = target
	}
	slot.updated = now
	return slot.value
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func (e Element) Draw(fn func(p *Painter, r Rect)) Element {
	if fn == nil {
		return e
	}
	e.raw.Draw(func(rp *realui.Painter, r Rect) {
		fn(&Painter{raw: rp}, r)
	})
	return e
}

func (e Element) Children(fn func()) Element {
	e.raw.Children(fn)
	return e
}

func (e Element) OnClick(fn func()) Element {
	st := e.ctx.state
	e.raw.OnClick(func() {
		if fn != nil {
			fn()
		}
		st.bumpFromHandler()
	})
	return e
}

func (e Element) Clicked() bool {
	if e.clicked && e.ctx != nil && e.ctx.state != nil {
		e.ctx.state.scheduleFollowUp()
	}
	return e.clicked
}

func (e Element) Changed() bool {
	if e.changed && e.ctx != nil && e.ctx.state != nil {
		e.ctx.state.scheduleFollowUp()
	}
	return e.changed
}

func (e Element) Submitted() bool {
	if e.submitted && e.ctx != nil && e.ctx.state != nil {
		e.ctx.state.scheduleFollowUp()
	}
	return e.submitted
}

func (e Element) LongPressed() bool {
	if e.longPressed && e.ctx != nil && e.ctx.state != nil {
		e.ctx.state.scheduleFollowUp()
	}
	return e.longPressed
}

func (e Element) Shortcut(mods Modifiers, key Key) bool {
	if e.ctx == nil || e.ctx.state == nil {
		return false
	}
	st := e.ctx.state
	sk := fmt.Sprintf("%s:%d:%d", e.key, mods, key)
	if e.area != nil {
		e.area.OnTextKey(func(tk realui.TextKey) bool {
			if tk.Key == key && tk.Mods == mods {
				st.pendingElShortcut = sk
				st.scheduleBump()
				return true
			}
			return false
		})
	} else if e.inp != nil {
		e.inp.OnTextKey(func(tk realui.TextKey) bool {
			if tk.Key == key && tk.Mods == mods {
				st.pendingElShortcut = sk
				st.scheduleBump()
				return true
			}
			return false
		})
	} else {
		e.raw.OnKey(func(ev realui.KeyEvent) bool {
			if ev.Key == key && ev.Mods == mods {
				st.pendingElShortcut = sk
				st.scheduleBump()
				return true
			}
			return false
		})
	}
	if st.pendingElShortcut == sk {
		st.pendingElShortcut = ""
		st.scheduleFollowUp()
		return true
	}
	return false
}

func (e Element) OverlayShortcut(mods Modifiers, key Key) bool {
	if e.ctx == nil {
		return false
	}
	return e.ctx.Shortcut(mods, key)
}

// Painter 封装 mygo 1.0 原生 GPU/CPU 绘制器。
type Painter struct {
	raw *realui.Painter
}

func (p *Painter) Raw() *realui.Painter {
	return p.raw
}

func (p *Painter) Fill(r Rect, c Color, radius float32) {
	p.raw.Fill(r, ToStyleColor(c), radius)
}

func (p *Painter) FillGradient(r Rect, from, to Color, angle, radius float32) {
	p.raw.FillGradient(r, realui.LinearGradient{
		From:  ToStyleColor(from),
		To:    ToStyleColor(to),
		Angle: angle,
		Oklab: true,
	}, radius)
}

func (p *Painter) Shadow(r Rect, radius, x, y, blur, spread float32, c Color) {
	p.raw.Shadow(r, radius, x, y, blur, spread, ToStyleColor(c))
}

func (p *Painter) Border(r Rect, c Color, width, radius float32) {
	p.raw.Border(r, ToStyleColor(c), width, radius)
}

func (p *Painter) Line(x0, y0, x1, y1, width float32, c Color) {
	p.raw.Line(x0, y0, x1, y1, width, ToStyleColor(c))
}

// ---- 基础与交互元素构造函数 ----

func Box(c *Context) Element {
	el := realui.Box()
	k := c.takeKey()
	if k != "" {
		el.Key(k)
	}
	return Element{raw: el, ctx: c, key: k}
}

func Column(c *Context) Element {
	el := realui.Column()
	k := c.takeKey()
	if k != "" {
		el.Key(k)
	}
	return Element{raw: el, ctx: c, key: k}
}

func Row(c *Context) Element {
	el := realui.Row()
	k := c.takeKey()
	if k != "" {
		el.Key(k)
	}
	return Element{raw: el, ctx: c, key: k}
}

func Spacer(c *Context) Element {
	return Element{raw: realui.Spacer(), ctx: c}
}

func Text(c *Context, text string) Element {
	el := realui.Text(text)
	k := c.takeKey()
	if k != "" {
		el.Key(k)
	}
	return Element{raw: el, ctx: c, key: k}
}

func Textf(c *Context, format string, args ...any) Element {
	return Text(c, fmt.Sprintf(format, args...))
}

func wireClickable(c *Context, el realui.Element, prefix string) Element {
	key := c.resolveKey(prefix)
	el.Key(key)
	st := c.state
	wasClicked := st.pendingClick == key
	if wasClicked {
		st.pendingClick = ""
	}
	wasLong := st.pendingLongPress == key
	if wasLong {
		st.pendingLongPress = ""
	}
	el.OnClick(func() {
		st.pendingClick = key
		st.bumpFromHandler()
	})
	return Element{raw: el, ctx: c, key: key, clicked: wasClicked, longPressed: wasLong}
}

func Button(c *Context, label string) Element {
	return wireClickable(c, realui.Button(label), "btn")
}

func PrimaryButton(c *Context, label string) Element {
	return wireClickable(c, realui.PrimaryButton(label), "pbtn")
}

func ButtonBase(c *Context) Element {
	return wireClickable(c, realui.ButtonBase(), "bbase")
}

func Checkbox(c *Context, checked *bool, label string) Element {
	key := c.resolveKey("chk")
	st := c.state
	sig, wasChanged := c.GetOrCreateBoolSignal(key, checked)
	el := realui.Checkbox(sig, label)
	el.Key(key)
	// 用 Watch 捕获用户切换并记录到 pendingBoolVal，确保下一帧写回调用方的局部或字段指针
	first := true
	realui.Watch(sig.Get, func(v, _ bool) {
		if first {
			first = false
			return
		}
		if st.building {
			return
		}
		if ptr := st.boolPtrs[key]; ptr != nil {
			*ptr = v
		}
		st.setPendingBool(key, v)
		st.bumpFromHandler()
	})
	return Element{raw: el, ctx: c, key: key, changed: wasChanged}
}

func Switch(c *Context, on *bool, label ...string) Element {
	key := c.resolveKey("sw")
	st := c.state
	sig, wasChanged := c.GetOrCreateBoolSignal(key, on)
	lbl := ""
	if len(label) > 0 {
		lbl = label[0]
	}
	el := realui.Switch(sig, lbl)
	el.Key(key)
	first := true
	realui.Watch(sig.Get, func(v, _ bool) {
		if first {
			first = false
			return
		}
		if st.building {
			return
		}
		if ptr := st.boolPtrs[key]; ptr != nil {
			*ptr = v
		}
		st.setPendingBool(key, v)
		st.bumpFromHandler()
	})
	return Element{raw: el, ctx: c, key: key, changed: wasChanged}
}

func Progress(c *Context, value float64) Element {
	return ProgressBar(c, value)
}

func ProgressBar(c *Context, value float64) Element {
	el := realui.ProgressBar(value)
	k := c.takeKey()
	if k != "" {
		el.Key(k)
	}
	return Element{raw: el, ctx: c, key: k}
}

func Scroll(c *Context) Element {
	return ScrollView(c)
}

func ScrollHorizontal(c *Context) Element {
	key := c.resolveKey("hscroll")
	el := realui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX))
	el.Key(key)
	el.TrackScroll(c.state.getOrCreateScrollState(key))
	return Element{raw: el, ctx: c, key: key}
}

func ScrollView(c *Context) Element {
	key := c.resolveKey("scroll")
	el := realui.ScrollView()
	el.Key(key)
	el.TrackScroll(c.state.getOrCreateScrollState(key))
	return Element{raw: el, ctx: c, key: key}
}

func TextInput(c *Context, value *string) Element {
	key := c.resolveKey("inp")
	st := c.state
	sig, ok := st.strSignals[key]
	if !ok {
		initVal := ""
		if value != nil {
			initVal = *value
		}
		sig = realui.NewSignal(initVal)
		st.strSignals[key] = sig
	} else if value != nil && sig.Peek() != *value {
		sig.Set(*value)
	}
	st.strPtrs[key] = value

	wasSubmitted := st.pendingSubmit == key
	if wasSubmitted {
		st.pendingSubmit = ""
	}

	inp := realui.TextInput(sig)
	inp.Key(key)
	st.activeInputs[key] = inp

	inp.OnFocus(func(focused bool) {
		if focused {
			st.focusedKey = key
		} else if st.focusedKey == key {
			st.focusedKey = ""
			st.ctrl.flushDeferredIME()
		}
	})
	inp.OnChange(func() {
		v := sig.Peek()
		if ptr := st.strPtrs[key]; ptr != nil {
			*ptr = v
		}
		st.selStart, st.selEnd = inp.TextSelection()
		if !st.building && !inp.Composing() {
			st.scheduleBump()
		}
	})
	inp.OnSubmit(func() {
		if ptr := st.strPtrs[key]; ptr != nil {
			*ptr = sig.Peek()
		}
		st.pendingSubmit = key
		st.bumpFromHandler()
	})
	return Element{raw: inp.Element, inp: inp, ctx: c, key: key, submitted: wasSubmitted}
}

func TextArea(c *Context, value *string) Element {
	key := c.resolveKey("area")
	st := c.state
	sig, ok := st.strSignals[key]
	if !ok {
		initVal := ""
		if value != nil {
			initVal = *value
		}
		sig = realui.NewSignal(initVal)
		st.strSignals[key] = sig
	} else if value != nil && sig.Peek() != *value {
		sig.Set(*value)
	}
	st.strPtrs[key] = value

	wasSubmitted := st.pendingSubmit == key
	if wasSubmitted {
		st.pendingSubmit = ""
	}

	ar := realui.TextArea(sig)
	ar.Key(key)
	st.activeAreas[key] = ar

	ar.OnFocus(func(focused bool) {
		if focused {
			st.focusedKey = key
		} else if st.focusedKey == key {
			st.focusedKey = ""
			st.ctrl.flushDeferredIME()
		}
	})
	ar.OnChange(func() {
		v := sig.Peek()
		if ptr := st.strPtrs[key]; ptr != nil {
			*ptr = v
		}
		st.selStart, st.selEnd = ar.TextSelection()
		if !st.building && !ar.Composing() {
			st.scheduleBump()
		}
	})
	ar.OnSubmit(func() {
		if ptr := st.strPtrs[key]; ptr != nil {
			*ptr = sig.Peek()
		}
		st.pendingSubmit = key
		st.bumpFromHandler()
	})
	return Element{raw: ar.Element, area: ar, ctx: c, key: key, submitted: wasSubmitted}
}

func Icon(c *Context, svg *SVG) Element {
	el := realui.Icon(svg)
	k := c.takeKey()
	if k != "" {
		el.Key(k)
	}
	return Element{raw: el, ctx: c, key: k}
}

func Image(c *Context, src ImageSource) Element {
	var im *realui.ImageElement
	switch v := src.(type) {
	case *Bitmap:
		im = realui.Image(v)
	case *SVG:
		im = realui.Image(v)
	default:
		im = realui.Image(func() ImageSource { return src })
	}
	k := c.takeKey()
	if k != "" {
		im.Key(k)
	}
	return Element{raw: im.Element, img: im, ctx: c, key: k}
}

func WebView(c *Context, wv NativeWebView) Element {
	el := realui.WebView(wv)
	k := c.takeKey()
	if k != "" {
		el.Key(k)
	}
	return Element{raw: el, ctx: c, key: k}
}

// ---- 轻量级确定性 Router（兼容 mobileRouter.View(c, func(r *ui.Route))）----

type Router struct {
	Transition PageTransition
	Animation  *Animation
	history    []string
	idx        int
}

func NewRouter(path string) *Router {
	if path == "" {
		path = "/"
	}
	return &Router{
		Transition: PageAuto,
		history:    []string{path},
		idx:        0,
	}
}

func (r *Router) Path() string {
	if r == nil || len(r.history) == 0 {
		return "/"
	}
	if r.idx < 0 || r.idx >= len(r.history) {
		return "/"
	}
	return r.history[r.idx]
}

func (r *Router) CanGoBack() bool {
	return r != nil && r.idx > 0
}

func (r *Router) CanGoForward() bool {
	return r != nil && r.idx+1 < len(r.history)
}

func (r *Router) Push(target string) {
	if r == nil {
		return
	}
	if target == "" {
		target = "/"
	}
	if r.idx+1 < len(r.history) {
		r.history = r.history[:r.idx+1]
	}
	r.history = append(r.history, target)
	r.idx = len(r.history) - 1
}

func (r *Router) Replace(target string) {
	if r == nil {
		return
	}
	if target == "" {
		target = "/"
	}
	if len(r.history) == 0 {
		r.history = []string{target}
		r.idx = 0
		return
	}
	r.history[r.idx] = target
}

func (r *Router) Back() {
	if r.CanGoBack() {
		r.idx--
	}
}

func (r *Router) Forward() {
	if r.CanGoForward() {
		r.idx++
	}
}

type Route struct {
	path   string
	params map[string]string
}

func (rt *Route) Path() string {
	return rt.path
}

func (rt *Route) Param(name string) string {
	if rt.params == nil {
		return ""
	}
	return rt.params[name]
}

func (rt *Route) Match(pattern string) bool {
	p := strings.TrimSpace(pattern)
	if p == rt.path {
		return true
	}
	if p == "/" {
		return rt.path == "" || rt.path == "/"
	}
	// 支持 /{rest...} 与 /{id} 匹配
	pParts := strings.Split(strings.Trim(p, "/"), "/")
	rParts := strings.Split(strings.Trim(rt.path, "/"), "/")
	if len(rParts) == 1 && rParts[0] == "" {
		rParts = nil
	}
	params := make(map[string]string)
	for i, seg := range pParts {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "...}") {
			name := strings.TrimSuffix(strings.TrimPrefix(seg, "{"), "...}")
			if i >= len(rParts) {
				return false
			}
			params[name] = strings.Join(rParts[i:], "/")
			rt.params = params
			return true
		}
		if i >= len(rParts) {
			return false
		}
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			name := strings.TrimSuffix(strings.TrimPrefix(seg, "{"), "}")
			params[name] = rParts[i]
			continue
		}
		if seg != rParts[i] {
			return false
		}
	}
	if len(pParts) != len(rParts) {
		return false
	}
	rt.params = params
	return true
}

func (r *Router) View(c *Context, fn func(rt *Route)) Element {
	box := Box(c.Key("router-" + r.Path())).Fill()
	if r.Transition != PageNone && r.Animation != nil {
		box.Transition(ElementTransition{
			Animation: *r.Animation,
			Enter:     &Motion{Opacity: 0.25},
		})
	}
	box.Children(func() {
		if fn != nil {
			fn(&Route{path: r.Path()})
		}
	})
	return box
}
