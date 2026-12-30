package mygoui

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	realui "github.com/egoist/mygo/ui"
)

type shortcutKey struct {
	mods Modifiers
	key  Key
}

// ViewController 将外部 goroutine 刷新请求安全合并到 mygo 1.0 主线程信号，并在窗口不可见时自动停帧节电。
type ViewController struct {
	mu               sync.Mutex
	rawCtx           *realui.Context
	rev              *realui.Signal[uint64]
	state            *viewState
	pendingInv       atomic.Bool
	hidden           atomic.Bool
	dirtyWhileHidden atomic.Bool
	deferredForIME   atomic.Bool
}

func (vc *ViewController) attach(raw *realui.Context, rev *realui.Signal[uint64], st *viewState) {
	vc.mu.Lock()
	vc.rawCtx = raw
	vc.rev = rev
	vc.state = st
	vc.mu.Unlock()
}

// RawContext 返回底层 mygo 1.0 *ui.Context（窗口就绪前可能为 nil）。
func (vc *ViewController) RawContext() *realui.Context {
	vc.mu.Lock()
	defer vc.mu.Unlock()
	return vc.rawCtx
}

// Post 安全投递到 mygo 1.0 UI 主线程执行。
func (vc *ViewController) Post(fn func()) {
	if fn == nil {
		return
	}
	vc.mu.Lock()
	raw := vc.rawCtx
	vc.mu.Unlock()
	if raw != nil {
		raw.Post(fn)
	}
}

// SetHidden 由 mygo 1.0 raw.WindowHidden() 信号驱动：窗口最小化/遮挡时停帧节电，恢复显示时立即补刷最新状态。
func (vc *ViewController) SetHidden(hidden bool) {
	wasHidden := vc.hidden.Swap(hidden)
	if wasHidden && !hidden && vc.dirtyWhileHidden.Swap(false) {
		vc.bumpOnUIThread()
	}
}

// IsHidden 报告当前窗口是否处于不可见节电态。
func (vc *ViewController) IsHidden() bool {
	return vc.hidden.Load()
}

// Invalidate 线程安全、自动合并的响应式刷新触发器。
func (vc *ViewController) Invalidate() {
	if vc == nil {
		return
	}
	if vc.hidden.Load() {
		vc.dirtyWhileHidden.Store(true)
		return
	}
	if !vc.pendingInv.CompareAndSwap(false, true) {
		return
	}
	vc.mu.Lock()
	raw := vc.rawCtx
	vc.mu.Unlock()
	if raw == nil {
		vc.pendingInv.Store(false)
		return
	}
	raw.Post(func() {
		vc.pendingInv.Store(false)
		vc.bumpOnUIThread()
	})
}

func (vc *ViewController) bumpOnUIThread() {
	vc.mu.Lock()
	rev := vc.rev
	st := vc.state
	vc.mu.Unlock()
	if rev == nil {
		return
	}
	// 中文/CJK 输入法组合态保护：组合未上屏时暂缓重建，避免打断候选词。
	if st != nil && st.isComposing() {
		vc.deferredForIME.Store(true)
		return
	}
	vc.deferredForIME.Store(false)
	rev.Update(func(v uint64) uint64 { return v + 1 })
}

func (vc *ViewController) flushDeferredIME() {
	if vc.deferredForIME.Swap(false) {
		vc.bumpOnUIThread()
	}
}

// BumpSync 供无头 Tester 在主线程同步推进一帧。
func (vc *ViewController) BumpSync() {
	vc.bumpOnUIThread()
}

// MotionChannel 持有窗口级持久化 GPU 动画值（X/Y/Scale/Opacity），
// 必须在 DynamicOn 外部预分配，避免每次状态重建销毁 FrameLoop 导致动画中断。
type MotionChannel struct {
	X       *realui.Animated
	Y       *realui.Animated
	Scale   *realui.Animated
	Opacity *realui.Animated
}

func newMotionChannel() *MotionChannel {
	return &MotionChannel{
		X:       realui.NewAnimated(0, realui.Animation{}),
		Y:       realui.NewAnimated(0, realui.Animation{}),
		Scale:   realui.NewAnimated(1, realui.Animation{}),
		Opacity: realui.NewAnimated(1, realui.Animation{NonMotion: true}),
	}
}

const motionPoolSize = 16

type animSlot struct {
	value   float32
	target  float32
	updated time.Time
}

type viewState struct {
	ctrl              *ViewController
	raw               *realui.Context
	rev               *realui.Signal[uint64]
	autoSeq           int
	pendingClick      string
	pendingChange     string
	pendingBoolVal    bool
	pendingIntChange  string
	pendingIntVal     int
	pendingSubmit     string
	pendingLongPress  string
	pendingElShortcut string
	pendingShortcut   shortcutKey
	hasShortcut       bool
	shortcutRepeated  bool
	needsFollowUp     bool
	followUpScheduled bool
	inTester          bool
	building          bool
	draining          bool

	// 持久化控件信号与滚动状态：避免动态重建时丢失文本框内容、开关状态、弹层动画与滚动位置。
	strSignals   map[string]*realui.Signal[string]
	strPtrs      map[string]*string
	boolSignals  map[string]*realui.Signal[bool]
	boolPtrs     map[string]*bool
	intSignals   map[string]*realui.Signal[int]
	scrollStates map[string]*realui.ScrollState

	// 焦点与 IME 保护状态
	focusedKey   string
	selStart     int
	selEnd       int
	activeInputs map[string]*realui.TextInputElement
	activeAreas  map[string]*realui.TextAreaElement
	composingKey string

	// 轻量平滑插值缓存（用于移动端胶囊/开关自定义绘制）
	anims map[string]*animSlot

	// 窗口级持久化 GPU 动效通道池（在 DynamicOn 外部创建）
	motionPool  []*MotionChannel
	motionSlots map[string]*MotionChannel

	// 动态注册的快捷键集合
	regShortcuts map[shortcutKey]bool

	// 主题去重缓存，避免每帧重复触发 SetTheme 重建样式表
	lastThemeSet *Theme
}

func newViewState(ctrl *ViewController, raw *realui.Context, rev *realui.Signal[uint64], inTester bool) *viewState {
	return &viewState{
		ctrl:         ctrl,
		raw:          raw,
		rev:          rev,
		inTester:     inTester,
		strSignals:   make(map[string]*realui.Signal[string]),
		strPtrs:      make(map[string]*string),
		boolSignals:  make(map[string]*realui.Signal[bool]),
		boolPtrs:     make(map[string]*bool),
		intSignals:   make(map[string]*realui.Signal[int]),
		scrollStates: make(map[string]*realui.ScrollState),
		activeInputs: make(map[string]*realui.TextInputElement),
		activeAreas:  make(map[string]*realui.TextAreaElement),
		anims:        make(map[string]*animSlot),
		motionSlots:  make(map[string]*MotionChannel),
		regShortcuts: make(map[shortcutKey]bool),
	}
}

func (st *viewState) isComposing() bool {
	if st.focusedKey != "" {
		if inp, ok := st.activeInputs[st.focusedKey]; ok && inp != nil && inp.Valid() && inp.Composing() {
			return true
		}
		if ar, ok := st.activeAreas[st.focusedKey]; ok && ar != nil && ar.Valid() && ar.Composing() {
			return true
		}
	}
	for _, inp := range st.activeInputs {
		if inp != nil && inp.Valid() && inp.Composing() {
			return true
		}
	}
	for _, ar := range st.activeAreas {
		if ar != nil && ar.Valid() && ar.Composing() {
			return true
		}
	}
	return false
}

func (st *viewState) captureFocusedSelection() {
	if st.focusedKey == "" {
		return
	}
	if inp, ok := st.activeInputs[st.focusedKey]; ok && inp != nil && inp.Valid() {
		if inp.Focused() {
			st.selStart, st.selEnd = inp.TextSelection()
			return
		}
		st.focusedKey = ""
	}
	if ar, ok := st.activeAreas[st.focusedKey]; ok && ar != nil && ar.Valid() {
		if ar.Focused() {
			st.selStart, st.selEnd = ar.TextSelection()
			return
		}
		st.focusedKey = ""
	}
}

func (st *viewState) scheduleBump() {
	if st.inTester {
		st.rev.Update(func(v uint64) uint64 { return v + 1 })
		return
	}
	st.ctrl.Invalidate()
}

// bumpFromHandler 在 UI 主线程事件处理器（OnClick/Watch/OnSubmit/Shortcut）中同步推进状态与紧邻 follow-up 帧，避免一帧延迟或点击失效。
func (st *viewState) bumpFromHandler() {
	if st.building {
		st.needsFollowUp = true
		return
	}
	if st.draining {
		st.needsFollowUp = true
		return
	}
	st.draining = true
	defer func() { st.draining = false }()

	st.rev.Update(func(v uint64) uint64 { return v + 1 })
	for i := 0; i < 3 && st.needsFollowUp; i++ {
		st.needsFollowUp = false
		st.rev.Update(func(v uint64) uint64 { return v + 1 })
	}
}

func (st *viewState) setPendingBool(key string, val bool) {
	st.pendingChange = key
	st.pendingBoolVal = val
}

func (st *viewState) consumePendingBool(key string) (bool, bool) {
	if st.pendingChange == key {
		st.pendingChange = ""
		return st.pendingBoolVal, true
	}
	return false, false
}

func (st *viewState) setPendingInt(key string, val int) {
	st.pendingIntChange = key
	st.pendingIntVal = val
}

func (st *viewState) consumePendingInt(key string) (int, bool) {
	if st.pendingIntChange == key {
		st.pendingIntChange = ""
		return st.pendingIntVal, true
	}
	return 0, false
}

func (st *viewState) getOrCreateScrollState(key string) *realui.ScrollState {
	ss, ok := st.scrollStates[key]
	if !ok {
		ss = realui.NewScrollState()
		st.scrollStates[key] = ss
	}
	return ss
}

func (st *viewState) scheduleFollowUp() {
	st.needsFollowUp = true
	if st.inTester || st.draining || st.followUpScheduled {
		return
	}
	st.followUpScheduled = true
	st.raw.Post(func() {
		st.followUpScheduled = false
		if st.needsFollowUp {
			st.needsFollowUp = false
			st.bumpFromHandler()
		}
	})
}

func (st *viewState) nextAutoKey(prefix string) string {
	st.autoSeq++
	return fmt.Sprintf("%s#%d", prefix, st.autoSeq)
}

// Context 为单次视图构建提供 mygo 1.0 窗口服务与元素键作用域。
type Context struct {
	raw     *realui.Context
	state   *viewState
	key     string
	keyUsed bool
}

func (c *Context) Raw() *realui.Context {
	return c.raw
}

func (c *Context) Key(k any) *Context {
	return &Context{
		raw:   c.raw,
		state: c.state,
		key:   fmt.Sprint(k),
	}
}

func (c *Context) takeKey() string {
	if c.key == "" || c.keyUsed {
		return ""
	}
	c.keyUsed = true
	return c.key
}

func (c *Context) resolveKey(prefix string) string {
	if k := c.takeKey(); k != "" {
		return k
	}
	return c.state.nextAutoKey(prefix)
}

func (c *Context) Root() Element {
	return Element{raw: c.raw.Root(), ctx: c}
}

func (c *Context) Size() (float32, float32) {
	sz := c.raw.Size().Peek()
	return sz.Width, sz.Height
}

func (c *Context) Vibrancy() bool {
	return c.raw.Vibrancy().Peek()
}

func (c *Context) IsBuilding() bool {
	return c.state != nil && c.state.building
}

func (c *Context) Theme() *Theme {
	return fromRealTheme(c.raw.Theme())
}

func (c *Context) SetTheme(t *Theme) {
	if t == nil {
		return
	}
	if c.state.lastThemeSet != nil && *c.state.lastThemeSet == *t {
		return
	}
	cp := *t
	c.state.lastThemeSet = &cp
	c.raw.SetTheme(toRealTheme(t))
}

func (c *Context) Shortcut(mods Modifiers, key Key) bool {
	sk := shortcutKey{mods: mods, key: key}
	if c.state.hasShortcut && c.state.pendingShortcut == sk {
		c.state.hasShortcut = false
		c.state.scheduleFollowUp()
		return true
	}
	return false
}

func (c *Context) ShortcutRepeated() bool {
	return c.state.shortcutRepeated
}

func (c *Context) AddToast(t Toast) string {
	return c.raw.AddToast(t)
}

func (c *Context) Toast(msg string) {
	c.raw.Toast(msg)
}

func (c *Context) ToastAction(msg, label string, action func()) {
	c.raw.ToastAction(msg, label, action)
}

func (c *Context) SetZoom(z float32) {
	c.raw.SetZoom(z)
}

func (c *Context) Zoom() float32 {
	return c.raw.Zoom()
}

func (c *Context) SetMenuPresentation(p MenuPresentation) {
	c.raw.SetMenuPresentation(p)
}

func (c *Context) SetTooltipStyle(attrs ...s.Attr) {
	if len(attrs) == 0 {
		return
	}
	c.raw.SetTooltipStyle(s.Of(attrs...))
}

// GetOrCreateBoolSignal 供内部/移动端组件挂载持久化 1.0 布尔信号；若存在待消费的用户切换值则优先写回调用方指针。
func (c *Context) GetOrCreateBoolSignal(key string, ptr *bool) (*realui.Signal[bool], bool) {
	st := c.state
	pendingVal, wasChanged := st.consumePendingBool(key)
	sig, ok := st.boolSignals[key]
	if !ok {
		initVal := false
		if wasChanged {
			initVal = pendingVal
		} else if ptr != nil {
			initVal = *ptr
		}
		sig = realui.NewSignal(initVal)
		st.boolSignals[key] = sig
	}
	if wasChanged {
		if ptr != nil {
			*ptr = pendingVal
		}
		if sig.Peek() != pendingVal {
			sig.Set(pendingVal)
		}
	} else if ptr != nil && sig.Peek() != *ptr {
		sig.Set(*ptr)
	}
	st.boolPtrs[key] = ptr
	return sig, wasChanged
}

// SetPendingBool 记录用户通过 1.0 原生布尔控件触发的新值，确保下一帧写回调用方局部变量指针。
func (c *Context) SetPendingBool(key string, val bool) {
	c.state.setPendingBool(key, val)
	c.state.bumpFromHandler()
}

// GetOrCreateIntSignal 供移动端分页等组件挂载持久化 1.0 整型信号；若存在待消费的用户滑页值则优先返回。
func (c *Context) GetOrCreateIntSignal(key string, initVal int) (*realui.Signal[int], int, bool) {
	st := c.state
	pendingVal, wasChanged := st.consumePendingInt(key)
	sig, ok := st.intSignals[key]
	if !ok {
		if wasChanged {
			initVal = pendingVal
		}
		sig = realui.NewSignal(initVal)
		st.intSignals[key] = sig
	}
	if wasChanged {
		if sig.Peek() != pendingVal {
			sig.Set(pendingVal)
		}
		return sig, pendingVal, true
	}
	if sig.Peek() != initVal {
		sig.Set(initVal)
	}
	return sig, initVal, false
}

// SetPendingInt 记录用户通过 1.0 原生滑页控件触发的新页码并立即同步刷新。
func (c *Context) SetPendingInt(key string, val int) {
	c.state.setPendingInt(key, val)
	c.state.bumpFromHandler()
}

// MarkDirty 触发下一帧增量刷新。
func (c *Context) MarkDirty() {
	c.state.scheduleFollowUp()
}

// getOrClaimMotion 从窗口级预分配池中按 slot 获取或复用持久化 MotionChannel。
func (c *Context) getOrClaimMotion(slot string) *MotionChannel {
	if c == nil || c.state == nil || slot == "" {
		return nil
	}
	st := c.state
	if ch, ok := st.motionSlots[slot]; ok {
		return ch
	}
	idx := len(st.motionSlots)
	if idx >= len(st.motionPool) {
		return nil
	}
	ch := st.motionPool[idx]
	st.motionSlots[slot] = ch
	return ch
}

// TriggerMotion 使用克制的四次缓出曲线（零弹性过冲）触发指定通道的 GPU 帧动画。
func (c *Context) TriggerMotion(slot string, fromX, fromY, fromScale, fromOpacity float32, dur time.Duration) {
	ch := c.getOrClaimMotion(slot)
	if ch == nil {
		return
	}
	if fromScale <= 0 {
		fromScale = 1
	}
	if fromOpacity < 0 {
		fromOpacity = 0
	} else if fromOpacity > 1 {
		fromOpacity = 1
	}
	if dur <= 0 {
		ch.X.Jump(0)
		ch.Y.Jump(0)
		ch.Scale.Jump(1)
		ch.Opacity.Jump(1)
		return
	}
	poseAnim := realui.Animation{Duration: dur, Ease: FluentEaseOut}
	fadeAnim := realui.Animation{Duration: dur, Ease: FluentEaseOut, NonMotion: true}
	ch.X.Jump(fromX)
	ch.X.Animate(0, poseAnim)
	ch.Y.Jump(fromY)
	ch.Y.Animate(0, poseAnim)
	ch.Scale.Jump(fromScale)
	ch.Scale.Animate(1, poseAnim)
	ch.Opacity.Jump(fromOpacity)
	ch.Opacity.Animate(1, fadeAnim)
}

// MotionState 返回指定动效通道当前的插值状态，供测试断言动画中间帧与收敛态。
func (c *Context) MotionState(slot string) (x, y, scale, opacity float32) {
	if c == nil || c.state == nil {
		return 0, 0, 1, 1
	}
	ch, ok := c.state.motionSlots[slot]
	if !ok || ch == nil {
		return 0, 0, 1, 1
	}
	return ch.X.Peek(), ch.Y.Peek(), ch.Scale.Peek(), ch.Opacity.Peek()
}

var defaultShortcuts = []shortcutKey{
	{Ctrl, KeyK},
	{Ctrl, Key1},
	{Ctrl, Key2},
	{Ctrl, Key3},
	{Ctrl, Key4},
	{Ctrl, Key5},
	{Ctrl, KeyN},
	{0, KeyEscape},
}

func mountReactiveView(view func(*Context), setup func(raw *realui.Context, ctrl *ViewController), ctrl *ViewController, inTester bool) func() {
	return func() {
		raw := realui.Current()
		rev := realui.NewSignal(uint64(0))
		st := newViewState(ctrl, raw, rev, inTester)
		ctrl.attach(raw, rev, st)

		// 关键：在 DynamicOn 外部（窗口顶级响应式根下）预分配持久化 MotionChannel，
		// 避免每次 rev 递增重建子树时销毁 FrameLoop 导致切换动画中断。
		st.motionPool = make([]*MotionChannel, motionPoolSize)
		for i := range st.motionPool {
			st.motionPool[i] = newMotionChannel()
		}

		// 1.0 原生窗口隐藏节电监听
		hiddenReader := raw.WindowHidden()
		realui.Watch(hiddenReader.Get, func(hidden, _ bool) {
			ctrl.SetHidden(hidden)
		})

		// 窗口尺寸或毛玻璃材质变化时触发一次按需刷新（非重入）
		sizeReader := raw.Size()
		vibReader := raw.Vibrancy()
		type viewportKey struct {
			w, h    float32
			vibrant bool
		}
		firstViewport := true
		realui.Watch(func() viewportKey {
			sz := sizeReader.Get()
			return viewportKey{w: sz.Width, h: sz.Height, vibrant: vibReader.Get()}
		}, func(_, _ viewportKey) {
			if firstViewport {
				firstViewport = false
				return
			}
			st.scheduleBump()
		})

		// 注册全局快捷键（由 1.0 引擎原生分发，生命周期与窗口绑定）
		for _, sk := range defaultShortcuts {
			keyCombo := sk
			st.regShortcuts[keyCombo] = true
			realui.Shortcut(keyCombo.mods, keyCombo.key, func() {
				st.pendingShortcut = keyCombo
				st.hasShortcut = true
				st.shortcutRepeated = raw.ShortcutRepeated()
				st.bumpFromHandler()
			})
		}

		// 动态内容树：使用 DynamicOn 仅追踪 rev 信号，彻底避免 SetTheme/控件同步触发响应式重入循环
		realui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			realui.DynamicOn(rev.Get, func(_ uint64) {
				st.building = true
				defer func() { st.building = false }()

				st.captureFocusedSelection()
				st.autoSeq = 0
				st.activeInputs = make(map[string]*realui.TextInputElement)
				st.activeAreas = make(map[string]*realui.TextAreaElement)

				ctx := &Context{raw: raw, state: st}
				view(ctx)

				// 消费未命中的一次性点击/提交事件，防止残留到无关帧
				st.pendingClick = ""
				st.pendingChange = ""
				st.pendingIntChange = ""
				st.pendingSubmit = ""
				st.pendingLongPress = ""
				st.pendingElShortcut = ""
				st.hasShortcut = false

				// 重建后无缝恢复输入框焦点与光标位置
				if st.focusedKey != "" {
					if inp, ok := st.activeInputs[st.focusedKey]; ok && inp != nil && inp.Valid() {
						inp.Focus()
						inp.SetTextSelection(st.selStart, st.selEnd)
					} else if ar, ok := st.activeAreas[st.focusedKey]; ok && ar != nil && ar.Valid() {
						ar.Focus()
						ar.SetTextSelection(st.selStart, st.selEnd)
					}
				}
			})
		})

		// 1.0 原生常驻层（如 command.Palette、ToastViewportBase、全局缩放快捷键）只挂载一次
		if setup != nil {
			setup(raw, ctrl)
		}
	}
}

// View 创建 mygo 1.0 原生窗口内容。
func View(view func(*Context)) *Content {
	ctrl := &ViewController{}
	return realui.View(mountReactiveView(view, nil, ctrl, false))
}

// ViewWithSetup 创建支持 1.0 常驻特性（命令面板/Toast/缩放/菜单样式）与外部信号刷新的窗口内容。
func ViewWithSetup(view func(*Context), setup func(raw *realui.Context, ctrl *ViewController)) (*Content, *ViewController) {
	ctrl := &ViewController{}
	return realui.View(mountReactiveView(view, setup, ctrl, false)), ctrl
}
