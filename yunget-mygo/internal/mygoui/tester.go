package mygoui

import (
	"image"
	"time"

	realui "github.com/egoist/mygo/ui"
)

// Tester 封装 mygo 1.0 无头 Tester，支持自动刷新状态变更帧、快捷键与右键菜单断言。
type Tester struct {
	raw  *realui.Tester
	ctrl *ViewController
}

func NewTester(view func(*Context), width, height float32) *Tester {
	return NewTesterWithSetup(view, nil, width, height)
}

func NewTesterWithSetup(view func(*Context), setup func(raw *realui.Context, ctrl *ViewController), width, height float32) *Tester {
	ctrl := &ViewController{}
	raw := realui.NewTester(mountReactiveView(view, setup, ctrl, true), width, height)
	t := &Tester{raw: raw, ctrl: ctrl}
	t.drain()
	return t
}

func (t *Tester) drain() {
	if t.ctrl == nil || t.ctrl.state == nil {
		return
	}
	for i := 0; i < 4; i++ {
		if !t.ctrl.state.needsFollowUp {
			break
		}
		t.ctrl.state.needsFollowUp = false
		t.ctrl.BumpSync()
		t.raw.Frame()
	}
}

func (t *Tester) Raw() *realui.Tester {
	return t.raw
}

func (t *Tester) Controller() *ViewController {
	return t.ctrl
}

func (t *Tester) Frame() {
	t.ctrl.BumpSync()
	t.raw.Frame()
	t.drain()
}

func (t *Tester) Click(text string) error {
	err := t.raw.Click(text)
	t.drain()
	return err
}

func (t *Tester) ClickAt(x, y float32) {
	t.raw.ClickAt(Point{X: x, Y: y})
	t.ctrl.BumpSync()
	t.raw.Frame()
	t.drain()
}

func (t *Tester) RightClick(text string) error {
	err := t.raw.RightClick(text)
	t.drain()
	return err
}

func (t *Tester) Key(mods Modifiers, key Key) {
	t.raw.Key(mods, key)
	t.drain()
}

func (t *Tester) Type(text string) {
	t.raw.Type(text)
	t.drain()
}

func (t *Tester) Resize(width, height float32) {
	t.raw.Resize(width, height)
	t.ctrl.BumpSync()
	t.raw.Frame()
	t.drain()
}

func (t *Tester) Advance(d time.Duration) {
	t.raw.Advance(d)
	t.drain()
}

func (t *Tester) HasText(s string) bool {
	return t.raw.HasText(s)
}

func (t *Tester) Texts() []string {
	return t.raw.Texts()
}

func (t *Tester) Menu() []string {
	return t.raw.Menu()
}

func (t *Tester) Image() *image.RGBA {
	return t.raw.Image()
}

// Render 离线渲染一帧视图为 RGBA 图像。
func Render(view func(*Context), width, height int, scale float32) *image.RGBA {
	ctrl := &ViewController{}
	return realui.Render(mountReactiveView(view, nil, ctrl, true), width, height, scale)
}
