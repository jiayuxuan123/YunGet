package mygomobile

import (
	"fmt"

	realui "github.com/egoist/mygo/ui"
	realmobile "github.com/egoist/mygo/ui/mobile"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
)

// PageState 保存分页状态，与 mygo 1.0 ui/mobile.PageView 信号双向同步。
type PageState struct {
	Page int
}

// SheetOptions 映射 mygo 1.0 ui/mobile.SheetOptions。
type SheetOptions struct {
	Detents    []float32
	NoGrabber  bool
	NoDismiss  bool
	Background *ui.Color
	Label      string
}

// Ink 直接委托 mygo 1.0 原生 Material 水波纹按压效果。
func Ink(el ui.Element) ui.Element {
	realmobile.Ink(el.Raw())
	return el
}

// PageView 绑定 mygo 1.0 原生手势滑页组件 ui/mobile.PageView。
func PageView(c *ui.Context, state *PageState, count int, build func(pageIdx int)) ui.Element {
	if count <= 0 {
		return ui.Box(c).Fill()
	}
	cur := 0
	if state != nil {
		if state.Page < 0 {
			state.Page = 0
		}
		if state.Page >= count {
			state.Page = count - 1
		}
		cur = state.Page
	}
	key := fmt.Sprintf("mpv-%p", state)
	pageSig, syncedPage, wasChanged := c.GetOrCreateIntSignal(key, cur)
	if wasChanged && state != nil {
		state.Page = syncedPage
	}
	first := true
	realui.Watch(pageSig.Get, func(v, _ int) {
		if first {
			first = false
			return
		}
		if c.IsBuilding() {
			return
		}
		if state != nil {
			state.Page = v
		}
		c.SetPendingInt(key, v)
	})
	el := realmobile.PageView(pageSig, count, func(idx int) {
		if build != nil {
			build(idx)
		}
	})
	_ = el
	return ui.Box(c)
}

// Sheet 绑定 mygo 1.0 原生底部弹层组件 ui/mobile.Sheet，保留拖拽关闭与双向动画。
func Sheet(c *ui.Context, open *bool, opts SheetOptions, content func()) {
	if open == nil {
		return
	}
	key := fmt.Sprintf("msheet-%p", open)
	openSig, _ := c.GetOrCreateBoolSignal(key, open)
	first := true
	realui.Watch(openSig.Get, func(v, _ bool) {
		if first {
			first = false
			return
		}
		if c.IsBuilding() {
			return
		}
		*open = v
		c.SetPendingBool(key, v)
	})
	ro := realmobile.SheetOptions{
		Detents:   opts.Detents,
		NoGrabber: opts.NoGrabber,
		NoDismiss: opts.NoDismiss,
		Label:     opts.Label,
	}
	if opts.Background != nil {
		ro.Background = ui.ToStyleColor(*opts.Background)
	}
	realmobile.Sheet(openSig, ro, func() {
		if content != nil {
			content()
		}
	})
}
