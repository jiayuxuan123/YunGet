package uiapp

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

var (
	deskPaletteIcon = navIcon(`<path d="M12 3a9 9 0 0 0 0 18h1.5a2.5 2.5 0 0 0 0-5H12a2 2 0 0 1 0-4h4a5 5 0 0 0 5-5 4 4 0 0 0-4-4Z"/><circle cx="7.5" cy="10.5" r="1"/><circle cx="10.5" cy="7.5" r="1"/><circle cx="15" cy="7.5" r="1"/>`)
	deskUndoIcon    = navIcon(`<path d="M9 14 4 9l5-5"/><path d="M20 20v-7a4 4 0 0 0-4-4H4"/>`)
	deskRedoIcon    = navIcon(`<path d="M15 14l5-5-5-5"/><path d="M4 20v-7a4 4 0 0 1 4-4h12"/>`)
	deskSparkIcon   = navIcon(`<path d="M12 3l1.7 5.3L19 10l-5.3 1.7L12 17l-1.7-5.3L5 10l5.3-1.7Z"/>`)
	deskCheckIcon   = navIcon(`<path d="M5 13l4 4L19 7"/>`)
	deskCloseIcon   = navIcon(`<path d="M6 6l12 12M18 6 6 18"/>`)
)

type themeStudioSnapshot struct {
	Name          string
	Light         YunUIPaletteTokens
	Dark          YunUIPaletteTokens
	Style         YunUIStyleTokens
	LayoutEnabled bool
	Layout        []YunUILayoutNode
}

type themeStudioState struct {
	activeTab          int // 0=色彩令牌, 1=形体与质感, 2=工作台布局, 3=JSON 代码
	editingDark        bool
	draftName          string
	draftBaseID        string
	draftLight         YunUIPaletteTokens
	draftDark          YunUIPaletteTokens
	draftStyle         YunUIStyleTokens
	draftLiquidGlass   bool
	draftLayoutEnabled bool
	draftLayout        []YunUILayoutNode

	selectedRole     string
	roleHexInput     string
	seedHexInput     string
	seedMood         string
	jsonDraft        string
	jsonErr          string
	selectedBlockIdx int
	newBtnLabel      string
	newBtnAction     string

	undoStack []themeStudioSnapshot
	redoStack []themeStudioSnapshot
}

type yunuiColorRoleMeta struct {
	Key   string
	Label string
	Group string
	Get   func(YunUIPaletteTokens) YunUIRGB
	Set   func(*YunUIPaletteTokens, YunUIRGB)
}

var yunuiColorRoles = []yunuiColorRoleMeta{
	// 背景层级
	{Key: "canvas", Label: "画布背景", Group: "背景层级", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.Canvas }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.Canvas = c }},
	{Key: "surface", Label: "容器表面", Group: "背景层级", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.Surface }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.Surface = c }},
	{Key: "surfaceRaised", Label: "抬升卡片", Group: "背景层级", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.SurfaceRaised }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.SurfaceRaised = c }},
	{Key: "surfaceSubtle", Label: "次级容器", Group: "背景层级", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.SurfaceSubtle }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.SurfaceSubtle = c }},
	// 文字描边
	{Key: "ink", Label: "主文字", Group: "文字描边", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.Ink }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.Ink = c }},
	{Key: "inkSecondary", Label: "次级文字", Group: "文字描边", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.InkSecondary }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.InkSecondary = c }},
	{Key: "inkMuted", Label: "弱化文字", Group: "文字描边", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.InkMuted }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.InkMuted = c }},
	{Key: "border", Label: "常规边框", Group: "文字描边", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.Border }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.Border = c }},
	{Key: "borderStrong", Label: "强描边", Group: "文字描边", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.BorderStrong }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.BorderStrong = c }},
	// 品牌强调
	{Key: "accent", Label: "品牌主色", Group: "品牌强调", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.Accent }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.Accent = c }},
	{Key: "accentHover", Label: "主色悬停", Group: "品牌强调", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.AccentHover }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.AccentHover = c }},
	{Key: "accentSoft", Label: "强调浅底", Group: "品牌强调", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.AccentSoft }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.AccentSoft = c }},
	{Key: "onAccent", Label: "主色反字", Group: "品牌强调", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.OnAccent }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.OnAccent = c }},
	// 状态语义
	{Key: "ok", Label: "成功语义", Group: "状态语义", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.Ok }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.Ok = c }},
	{Key: "warn", Label: "警告语义", Group: "状态语义", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.Warn }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.Warn = c }},
	{Key: "risk", Label: "危险语义", Group: "状态语义", Get: func(t YunUIPaletteTokens) YunUIRGB { return t.Risk }, Set: func(t *YunUIPaletteTokens, c YunUIRGB) { t.Risk = c }},
}

var studioProSwatches = []struct {
	Name string
	RGB  YunUIRGB
}{
	{"云蓝", YunUIRGB{45, 101, 167}},
	{"电光蓝", YunUIRGB{22, 104, 232}},
	{"青碧", YunUIRGB{14, 138, 128}},
	{"翡翠", YunUIRGB{28, 126, 78}},
	{"琥珀", YunUIRGB{194, 96, 18}},
	{"朱砂", YunUIRGB{198, 46, 46}},
	{"靛紫", YunUIRGB{108, 72, 206}},
	{"曜石", YunUIRGB{32, 34, 40}},
}

var studioHueStrip = []YunUIRGB{
	{220, 53, 69},
	{232, 104, 48},
	{218, 148, 22},
	{134, 168, 32},
	{32, 148, 86},
	{16, 152, 148},
	{26, 128, 218},
	{45, 101, 167},
	{84, 88, 214},
	{138, 72, 212},
	{196, 62, 152},
	{54, 62, 74},
}

type workbenchActionMeta struct {
	ID    string
	Label string
}

var workbenchActions = []workbenchActionMeta{
	{"paste_resolve", "粘贴并解析"},
	{"tab_downloads", "切到下载页"},
	{"tab_drive", "切到网盘"},
	{"open_bookmarks", "打开书签"},
	{"toggle_theme", "切换明暗"},
	{"open_studio", "打开工作室"},
	{"cycle_skin", "切换皮肤"},
	{"new_download", "新建下载"},
}

func workbenchActionLabel(id string) string {
	for _, a := range workbenchActions {
		if a.ID == id {
			return a.Label
		}
	}
	return "粘贴并解析"
}

func yunuiCardStyleLabel(s string) string {
	switch s {
	case CardStyleOutlined:
		return "描边"
	case CardStyleFlat:
		return "扁平"
	case CardStyleTonal:
		return "色调"
	default:
		return "柔和"
	}
}

func yunuiProgressStyleLabel(s string) string {
	switch s {
	case ProgressStyleLinear:
		return "直线"
	case ProgressStyleSegmented:
		return "分段"
	default:
		return "流光"
	}
}

func yunuiNavStyleLabel(s string) string {
	switch s {
	case NavStyleIndicator:
		return "侧条"
	case NavStyleMinimal:
		return "极简"
	default:
		return "胶囊"
	}
}

func findRoleMeta(key string) yunuiColorRoleMeta {
	for _, r := range yunuiColorRoles {
		if r.Key == key {
			return r
		}
	}
	return yunuiColorRoles[9] // accent
}

func (st *themeStudioState) activeTokensPtr() *YunUIPaletteTokens {
	if st.editingDark {
		return &st.draftDark
	}
	return &st.draftLight
}

func (st *themeStudioState) activeTokens() YunUIPaletteTokens {
	if st.editingDark {
		return st.draftDark
	}
	return st.draftLight
}

func (st *themeStudioState) syncRoleHexFromSelection() {
	rm := findRoleMeta(st.selectedRole)
	st.roleHexInput = formatHexRGB(rm.Get(st.activeTokens()))
}

func (st *themeStudioState) syncJSONDraft() {
	var layout []YunUILayoutNode
	if st.draftLayoutEnabled || len(st.draftLayout) > 0 {
		layout = st.draftLayout
	}
	st.jsonDraft = MarshalYunUIThemeV2JSON(YunUICustomThemeID, st.draftName, "YunUI 专业工作室导出", st.draftLight, st.draftDark, st.draftStyle, layout)
	st.jsonErr = ""
}

func (st *themeStudioState) snapshot() themeStudioSnapshot {
	return themeStudioSnapshot{
		Name:          st.draftName,
		Light:         st.draftLight,
		Dark:          st.draftDark,
		Style:         st.draftStyle,
		LayoutEnabled: st.draftLayoutEnabled,
		Layout:        cloneLayoutNodes(st.draftLayout),
	}
}

func (st *themeStudioState) pushUndo() {
	st.undoStack = append(st.undoStack, st.snapshot())
	if len(st.undoStack) > 40 {
		st.undoStack = st.undoStack[len(st.undoStack)-40:]
	}
	st.redoStack = nil
}

func (st *themeStudioState) applySnapshot(sn themeStudioSnapshot) {
	st.draftName = sn.Name
	st.draftLight = sn.Light
	st.draftDark = sn.Dark
	st.draftStyle = sn.Style
	st.draftLayoutEnabled = sn.LayoutEnabled
	st.draftLayout = cloneLayoutNodes(sn.Layout)
	st.syncRoleHexFromSelection()
	st.syncJSONDraft()
}

func (st *themeStudioState) undo() bool {
	if len(st.undoStack) == 0 {
		return false
	}
	st.redoStack = append(st.redoStack, st.snapshot())
	last := st.undoStack[len(st.undoStack)-1]
	st.undoStack = st.undoStack[:len(st.undoStack)-1]
	st.applySnapshot(last)
	return true
}

func (st *themeStudioState) redo() bool {
	if len(st.redoStack) == 0 {
		return false
	}
	st.undoStack = append(st.undoStack, st.snapshot())
	last := st.redoStack[len(st.redoStack)-1]
	st.redoStack = st.redoStack[:len(st.redoStack)-1]
	st.applySnapshot(last)
	return true
}

func (a *App) openThemeStudioLocked() {
	cfg := a.store.Settings()
	var preset YunUIThemePreset
	if cfg.YunUIThemeID == YunUICustomThemeID && strings.TrimSpace(cfg.CustomYunUIThemeJSON) != "" {
		if parsed, err := ParseCustomYunUIThemeJSON(cfg.CustomYunUIThemeJSON); err == nil {
			preset = parsed
		} else {
			preset = FindYunUIThemePreset(YunUIDefaultThemeID)
		}
	} else {
		preset = FindYunUIThemePreset(cfg.YunUIThemeID)
	}
	isDark := cfg.ThemeMode == store.ThemeDark
	if cfg.ThemeMode == store.ThemeSystem && a.win != nil {
		isDark = mygo.Theme.IsDark()
	}
	layout := cloneLayoutNodes(ResolveYunUIHomeLayout(cfg))
	if len(layout) == 0 {
		layout = WorkbenchTemplate("quick_hub")
	}
	st := &themeStudioState{
		activeTab:          0,
		editingDark:        isDark,
		draftName:          preset.Name,
		draftBaseID:        preset.ID,
		draftLight:         preset.Light,
		draftDark:          preset.Dark,
		draftStyle:         ResolveYunUIStyleTokens(cfg),
		draftLiquidGlass:   cfg.LiquidGlassEnabled,
		draftLayoutEnabled: cfg.CustomHomeLayoutEnabled,
		draftLayout:        layout,
		selectedRole:       "accent",
		seedHexInput:       formatHexRGB(preset.Light.Accent),
		seedMood:           MoodNeutral,
		selectedBlockIdx:   0,
		newBtnLabel:        "粘贴并解析",
		newBtnAction:       "paste_resolve",
	}
	st.syncRoleHexFromSelection()
	st.syncJSONDraft()
	a.themeStudio = st
	a.showThemeStudio = true
}

func (a *App) applyParsedYunUIThemeLocked(preset YunUIThemePreset, raw string) {
	styleJSON := ""
	if preset.HasStyle {
		if b, err := json.Marshal(NormalizeYunUIStyleTokens(preset.Style)); err == nil {
			styleJSON = string(b)
		}
	}
	layoutJSON := ""
	if preset.HasHomeLayout && len(preset.HomeLayout) > 0 {
		if b, err := json.Marshal(preset.HomeLayout); err == nil {
			layoutJSON = string(b)
		}
	}
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.UIStyle = "modern"
		s.YunUIThemeID = YunUICustomThemeID
		s.CustomYunUIThemeJSON = raw
		s.ThemeColor = ""
		if styleJSON != "" {
			s.YunUIStyleJSON = styleJSON
			s.UIFontScale = float64(preset.Style.FontScale)
			s.UISpacingScale = float64(preset.Style.SpacingScale)
		}
		if layoutJSON != "" {
			s.CustomHomeLayoutJSON = layoutJSON
			s.CustomHomeLayoutEnabled = true
		}
	})
}

func (a *App) saveThemeStudioLocked() {
	st := a.themeStudio
	if st == nil {
		return
	}
	st.draftStyle = NormalizeYunUIStyleTokens(st.draftStyle)
	v2JSON := MarshalYunUIThemeV2JSON(YunUICustomThemeID, st.draftName, "YunUI 专业工作室", st.draftLight, st.draftDark, st.draftStyle, st.draftLayout)
	styleBytes, _ := json.Marshal(st.draftStyle)
	layoutBytes, _ := json.Marshal(st.draftLayout)
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.UIStyle = "modern"
		s.YunUIThemeID = YunUICustomThemeID
		s.CustomYunUIThemeJSON = v2JSON
		s.ThemeColor = ""
		s.YunUIStyleJSON = string(styleBytes)
		s.UIFontScale = float64(st.draftStyle.FontScale)
		s.UISpacingScale = float64(st.draftStyle.SpacingScale)
		s.LiquidGlassEnabled = st.draftLiquidGlass
		s.CustomHomeLayoutEnabled = st.draftLayoutEnabled
		s.CustomHomeLayoutJSON = string(layoutBytes)
	})
	a.customYunUIJSONInput = v2JSON
	if a.win != nil {
		a.win.SetVibrancy(vibrancyFor(a.store.Settings()))
	}
	a.showThemeStudio = false
	a.setToastLocked("已保存并应用 YunUI 主题与形体配置")
}

// executeWorkbenchActionLocked executes real desktop actions triggered from custom homeLayout buttons.
func (a *App) executeWorkbenchActionLocked(action string) {
	switch action {
	case "paste_resolve":
		a.currentTab = TabResolve
		clip := strings.TrimSpace(mygo.Clipboard.ReadText())
		if clip == "" {
			a.setToastLocked("剪贴板为空")
			return
		}
		a.rawInput = clip
		resolveLastAutoRawMap[a] = clip
		if detected := parser.Detect(clip); detected != nil && detected.Password != "" {
			a.passcode = detected.Password
		} else {
			a.passcode = ""
		}
		a.startResolveLocked(clip)
	case "tab_downloads":
		a.currentTab = TabDownload
	case "tab_drive":
		a.currentTab = TabDrive
	case "open_bookmarks":
		a.showBookmarks = true
	case "toggle_theme":
		cfg := a.store.Settings()
		next := store.ThemeDark
		if cfg.ThemeMode == store.ThemeDark {
			next = store.ThemeLight
		}
		_ = a.store.UpdateSettings(func(s *store.Settings) { s.ThemeMode = next })
		a.syncNativeThemeSourceLocked(next, false)
		if next == store.ThemeDark {
			a.setToastLocked("已切换为深色主题")
		} else {
			a.setToastLocked("已切换为浅色主题")
		}
	case "open_studio":
		a.openThemeStudioLocked()
	case "cycle_skin":
		cfg := a.store.Settings()
		nextIdx := 0
		for i, pr := range YunUIThemePresets {
			if pr.ID == cfg.YunUIThemeID {
				nextIdx = (i + 1) % len(YunUIThemePresets)
				break
			}
		}
		picked := YunUIThemePresets[nextIdx]
		_ = a.store.UpdateSettings(func(s *store.Settings) {
			s.UIStyle = "modern"
			s.YunUIThemeID = picked.ID
			s.ThemeColor = ""
		})
		a.setToastLocked("已切换皮肤：" + picked.Name)
	case "new_download":
		a.showNewDownload = true
	}
}

func (a *App) expandWorkbenchTextLocked(raw string) string {
	active, done, _, totalSpeed := a.activeStatsLocked()
	r := strings.NewReplacer(
		"{active_count}", fmt.Sprint(active),
		"{done_count}", fmt.Sprint(done),
		"{total_speed}", FormatSpeed(totalSpeed),
	)
	return r.Replace(raw)
}

func propString(m map[string]any, key, fallback string) string {
	if m == nil {
		return fallback
	}
	if v, ok := m[key].(string); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

func propBool(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	v, _ := m[key].(bool)
	return v
}

func propFloat(m map[string]any, key string, fallback float64) float64 {
	if m == nil {
		return fallback
	}
	switch v := m[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	}
	return fallback
}

// renderWorkbenchLayout renders cross-platform v2 homeLayout nodes in both Resolve Tab (live) and Studio preview.
func (a *App) renderWorkbenchLayout(c *ui.Context, p Palette, nodes []YunUILayoutNode, previewOnly bool) {
	if len(nodes) == 0 {
		return
	}
	keyPrefix := "wb-live-"
	if previewOnly {
		keyPrefix = "wb-prev-"
	}
	padVal := p.ScaledSpace(14)
	gapVal := p.ScaledSpace(10)
	if previewOnly {
		padVal = p.ScaledSpace(11)
		gapVal = p.ScaledSpace(7)
	}

	var renderNode func(node YunUILayoutNode, idx int)
	renderNode = func(node YunUILayoutNode, idx int) {
		nk := fmt.Sprintf("%s%s-%d", keyPrefix, node.Key, idx)
		switch node.Kind {
		case "card":
			title := propString(node.Props, "title", "快捷工作台")
			card := ui.Column(c.Key(nk)).FillWidth().Padding(padVal).Gap(gapVal)
			p.ApplyCardChrome(card).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Icon(c, deskSparkIcon).Size(15, 15).TextColor(p.Primary)
					ui.Text(c, title).FontSize(p.ScaledFont(14)).Bold().TextColor(p.OnSurface)
					ui.Box(c).Grow(1)
					if !previewOnly {
						if ui.ButtonBase(c.Key(nk+"-edit")).Padding(3, 8).Radius(6).Background(p.SurfaceContainer).HoverBackground(p.SurfaceContainerHigh).Children(func() {
							ui.Text(c, "定制").FontSize(11).TextColor(p.OnSurfaceVariant)
						}).Clicked() {
							a.openThemeStudioLocked()
							if a.themeStudio != nil {
								a.themeStudio.activeTab = 2
							}
						}
					}
				})
				for ci, ch := range node.Children {
					renderNode(ch, ci)
				}
			})
		case "heading":
			txt := a.expandWorkbenchTextLocked(propString(node.Props, "text", "工作流"))
			ui.Text(c, txt).FontSize(p.ScaledFont(13)).Bold().TextColor(p.OnSurface)
		case "text":
			txt := a.expandWorkbenchTextLocked(propString(node.Props, "text", ""))
			if txt != "" {
				ui.Text(c, txt).FontSize(p.ScaledFont(12)).TextColor(p.OnSurfaceVariant)
			}
		case "button_row":
			ui.Row(c.Key(nk)).FillWidth().Gap(p.ScaledSpace(7)).Wrap().AlignItems(ui.Center).Children(func() {
				for bi, btn := range node.Children {
					bNode := btn
					lbl := propString(bNode.Props, "label", "动作")
					act := propString(bNode.Props, "action", "paste_resolve")
					isPrim := propBool(bNode.Props, "primary")
					bk := fmt.Sprintf("%s-b%d", nk, bi)
					var el ui.Element
					if isPrim {
						el = PrimaryBtn(c.Key(bk), p, lbl)
					} else {
						el = OutlinedBtn(c.Key(bk), p, lbl)
					}
					if previewOnly {
						el.Padding(5, 10)
					} else {
						el.Padding(p.ScaledSpace(6), p.ScaledSpace(12))
					}
					if el.Clicked() && !previewOnly {
						a.executeWorkbenchActionLocked(act)
					}
				}
			})
		case "button":
			lbl := propString(node.Props, "label", "执行动作")
			act := propString(node.Props, "action", "paste_resolve")
			var el ui.Element
			if propBool(node.Props, "primary") {
				el = PrimaryBtn(c.Key(nk), p, lbl)
			} else {
				el = TonalButton(c.Key(nk), p, lbl)
			}
			if el.Clicked() && !previewOnly {
				a.executeWorkbenchActionLocked(act)
			}
		case "metric":
			lbl := propString(node.Props, "label", "指标")
			val := a.expandWorkbenchTextLocked(propString(node.Props, "value", "--"))
			ui.Row(c.Key(nk)).FillWidth().Padding(p.ScaledSpace(6), p.ScaledSpace(10)).Radius(p.EffStyle().ButtonRadius).Background(p.SurfaceContainer).AlignItems(ui.Center).Children(func() {
				ui.Text(c, lbl).FontSize(p.ScaledFont(12)).TextColor(p.OnSurfaceVariant)
				ui.Box(c).Grow(1)
				ui.Text(c, val).FontSize(p.ScaledFont(12)).Bold().TextColor(p.OnSurface)
			})
		case "progress":
			lbl := propString(node.Props, "label", "进度")
			pct := propFloat(node.Props, "value", 65)
			if pct < 0 {
				pct = 0
			}
			if pct > 100 {
				pct = 100
			}
			ui.Column(c.Key(nk)).FillWidth().Gap(4).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, lbl).FontSize(p.ScaledFont(12)).TextColor(p.OnSurfaceVariant)
					ui.Box(c).Grow(1)
					ui.Textf(c, "%.0f%%", pct).FontSize(p.ScaledFont(12)).Bold().TextColor(p.OnSurface)
				})
				YunUIProgressBar(c, p, pct/100.0, p.Primary, 6)
			})
		case "divider":
			HDivider(c, p)
		}
	}

	ui.Column(c.Key(keyPrefix+"root")).FillWidth().Gap(gapVal).Children(func() {
		for i, n := range nodes {
			renderNode(n, i)
		}
	})
}

// renderThemeStudioModal renders the full-featured dual-pane YunUI Professional Studio.
func (a *App) renderThemeStudioModal(c *ui.Context, p Palette, cfg store.Settings) {
	if a.themeStudio == nil {
		a.openThemeStudioLocked()
	}
	st := a.themeStudio
	vw, vh := c.Size()
	modalW := vw - 36
	if modalW > 1220 {
		modalW = 1220
	}
	if modalW < 880 {
		modalW = vw - 16
	}
	modalH := vh - 32
	if modalH > 820 {
		modalH = 820
	}
	if modalH < 600 {
		modalH = vh - 16
	}

	// Studio chrome follows editingDark so switching light/dark target gives an immersive studio experience
	studioChrome := paletteFromYunUI(FindYunUIThemePreset(YunUIDefaultThemeID).Light, DefaultYunUIStyleTokens(), false)
	if st.editingDark {
		studioChrome = paletteFromYunUI(FindYunUIThemePreset(YunUIDefaultThemeID).Dark, DefaultYunUIStyleTokens(), true)
	}

	scrim := ui.RGBA(10, 14, 24, 150)
	if st.editingDark {
		scrim = ui.RGBA(4, 6, 12, 200)
	}

	ui.Box(c.Key("yunui-studio-scrim")).Absolute().Fill().Background(scrim).Center().Children(func() {
		ui.Column(c.Key("yunui-studio-shell")).
			Size(modalW, modalH).
			Radius(16).
			Background(studioChrome.Surface).
			Border(1, studioChrome.Outline).
			Clip().
			Children(func() {
				a.renderStudioTopBar(c, studioChrome, st)
				HDivider(c, studioChrome)
				ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
					// Left 470px control pane
					leftW := float32(470)
					if modalW < 960 {
						leftW = 410
					}
					ui.Column(c.Key("studio-left-pane")).Width(leftW).Shrink(0).FillHeight().Background(studioChrome.Surface).Children(func() {
						a.renderStudioLeftTabs(c, studioChrome, st)
						HDivider(c, studioChrome)
						ui.Scroll(c.Key(fmt.Sprintf("studio-left-scroll-%d", st.activeTab))).FillWidth().Grow(1).MinHeight(0).Children(func() {
							ui.Column(c).FillWidth().Padding(14, 16).Gap(12).Children(func() {
								switch st.activeTab {
								case 0:
									a.renderStudioColorsTab(c, studioChrome, st)
								case 1:
									a.renderStudioStyleTab(c, studioChrome, st)
								case 2:
									a.renderStudioLayoutTab(c, studioChrome, st)
								case 3:
									a.renderStudioJSONTab(c, studioChrome, st)
								}
							})
						})
					})
					ui.Box(c).Width(1).FillHeight().Background(studioChrome.OutlineVariant)
					// Right Grow(1) 60fps real-time desktop preview stage
					a.renderStudioPreviewStage(c, studioChrome, st)
				})
			})
	})
}

func (a *App) renderStudioTopBar(c *ui.Context, sp Palette, st *themeStudioState) {
	act := st.activeTokens()
	bodyRatio := ContrastRatio(act.Ink, act.SurfaceRaised)
	btnRatio := ContrastRatio(act.OnAccent, act.Accent)
	bodyFail := bodyRatio < 4.5
	btnFail := btnRatio < 4.5

	ui.Column(c).FillWidth().Background(sp.Surface).Children(func() {
		// Row 1: Title, Mode, Undo/Redo, Live WCAG, Save/Close
		ui.Row(c).FillWidth().Padding(10, 16).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(30, 30).Radius(8).Background(sp.PrimaryContainer).Center().Children(func() {
				ui.Icon(c, deskPaletteIcon).Size(17, 17).TextColor(sp.Primary)
			})
			ui.Column(c).Gap(1).Children(func() {
				ui.Text(c, "YunUI 专业工作室").FontSize(15).Bold().TextColor(sp.OnSurface)
			})
			ui.Box(c).Width(6)
			// Light / Dark editing target toggle
			ui.Row(c).Padding(2).Gap(2).Radius(8).Background(sp.SurfaceContainerHigh).AlignItems(ui.Center).Children(func() {
				for _, opt := range []struct {
					key   string
					label string
					dark  bool
				}{
					{"st-mode-lt", "浅色", false},
					{"st-mode-dk", "深色", true},
				} {
					selected := st.editingDark == opt.dark
					bg := ui.Transparent
					fg := sp.OnSurfaceVariant
					if selected {
						bg = sp.Surface
						fg = sp.OnSurface
					}
					if ui.ButtonBase(c.Key(opt.key)).Padding(4, 10).Radius(6).Background(bg).Children(func() {
						t := ui.Text(c, opt.label).FontSize(12).TextColor(fg)
						if selected {
							t.Bold()
						}
					}).Clicked() && st.editingDark != opt.dark {
						st.editingDark = opt.dark
						st.syncRoleHexFromSelection()
					}
				}
			})
			// Undo / Redo
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				undoDis := len(st.undoStack) == 0
				if ui.ButtonBase(c.Key("st-undo")).Padding(5, 8).Radius(7).Background(sp.SurfaceContainer).HoverBackground(sp.SurfaceContainerHigh).Disabled(undoDis).Tooltip("撤销").Children(func() {
					col := sp.OnSurface
					if undoDis {
						col = sp.OnSurfaceVariant
					}
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, deskUndoIcon).Size(14, 14).TextColor(col)
						ui.Text(c, "撤销").FontSize(12).TextColor(col)
					})
				}).Clicked() {
					st.undo()
				}
				redoDis := len(st.redoStack) == 0
				if ui.ButtonBase(c.Key("st-redo")).Padding(5, 8).Radius(7).Background(sp.SurfaceContainer).HoverBackground(sp.SurfaceContainerHigh).Disabled(redoDis).Tooltip("重做").Children(func() {
					col := sp.OnSurface
					if redoDis {
						col = sp.OnSurfaceVariant
					}
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, deskRedoIcon).Size(14, 14).TextColor(col)
						ui.Text(c, "重做").FontSize(12).TextColor(col)
					})
				}).Clicked() {
					st.redo()
				}
			})
			ui.Box(c).Grow(1)
			// Real-time WCAG Contrast Badges + AutoFix
			wcagChip := func(label string, ratio float64, fail bool) {
				bg, fg := sp.TertiaryContainer, sp.OnTertiaryContainer
				if fail {
					bg, fg = sp.ErrorContainer, sp.OnErrorContainer
				}
				ui.Box(c).Padding(4, 8).Radius(7).Background(bg).Children(func() {
					ui.Textf(c, "%s %.1f:1", label, ratio).FontSize(11).Bold().TextColor(fg)
				})
			}
			wcagChip("正文", bodyRatio, bodyFail)
			wcagChip("按钮", btnRatio, btnFail)
			fixBg, fixFg := sp.SurfaceContainer, sp.OnSurface
			if bodyFail || btnFail {
				fixBg, fixFg = sp.ErrorContainer, sp.OnErrorContainer
			}
			if ui.ButtonBase(c.Key("st-autofix")).Padding(5, 9).Radius(7).Background(fixBg).HoverBackground(sp.SurfaceContainerHigh).Children(func() {
				ui.Text(c, "一键校正").FontSize(12).Bold().TextColor(fixFg)
			}).Clicked() {
				st.pushUndo()
				if st.editingDark {
					st.draftDark = AutoFixPaletteContrast(st.draftDark, true)
				} else {
					st.draftLight = AutoFixPaletteContrast(st.draftLight, false)
				}
				st.syncRoleHexFromSelection()
				st.syncJSONDraft()
			}
			ui.Box(c).Width(4)
			if ui.ButtonBase(c.Key("st-save")).Padding(7, 14).Radius(8).Background(sp.Primary).Children(func() {
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, deskCheckIcon).Size(14, 14).TextColor(sp.OnPrimary)
					ui.Text(c, "保存并应用").FontSize(12).Bold().TextColor(sp.OnPrimary)
				})
			}).Clicked() {
				a.saveThemeStudioLocked()
			}
			if ui.ButtonBase(c.Key("st-close")).Size(30, 30).Radius(8).Center().Background(sp.SurfaceContainer).HoverBackground(sp.SurfaceContainerHigh).Tooltip("关闭工作室 (Esc)").Children(func() {
				ui.Icon(c, deskCloseIcon).Size(15, 15).TextColor(sp.OnSurface)
			}).Clicked() {
				a.showThemeStudio = false
			}
		})
		// Row 2: Quick preset clone chips strip
		ui.Row(c).FillWidth().Padding(6, 16).Gap(6).Background(sp.SurfaceContainer).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "克隆预设").FontSize(11).Bold().TextColor(sp.OnSurfaceVariant)
			for _, pr := range YunUIThemePresets {
				preset := pr
				active := st.draftBaseID == preset.ID
				bg, fg := sp.Surface, sp.OnSurfaceVariant
				if active {
					bg, fg = sp.PrimaryContainer, sp.OnPrimaryContainer
				}
				sw := ui.RGB(preset.Light.Accent.R, preset.Light.Accent.G, preset.Light.Accent.B)
				if st.editingDark {
					sw = ui.RGB(preset.Dark.Accent.R, preset.Dark.Accent.G, preset.Dark.Accent.B)
				}
				if ui.ButtonBase(c.Key("st-clone-"+preset.ID)).Padding(4, 9).Radius(7).Background(bg).Border(1, sp.OutlineVariant).HoverBackground(sp.SurfaceContainerHigh).Children(func() {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(9, 9).Radius(5).Background(sw)
						t := ui.Text(c, preset.Name).FontSize(11).TextColor(fg)
						if active {
							t.Bold()
						}
					})
				}).Clicked() {
					st.pushUndo()
					st.draftBaseID = preset.ID
					st.draftName = preset.Name + " · 定制"
					st.draftLight = preset.Light
					st.draftDark = preset.Dark
					st.seedHexInput = formatHexRGB(preset.Light.Accent)
					st.syncRoleHexFromSelection()
					st.syncJSONDraft()
				}
			}
			ui.Box(c).Grow(1)
			ui.Text(c, "Spec v2 · 跨端互通").FontSize(11).TextColor(sp.OnSurfaceVariant)
		})
	})
}

func (a *App) renderStudioLeftTabs(c *ui.Context, sp Palette, st *themeStudioState) {
	tabs := []string{"色彩令牌", "形体与质感", "工作台布局", "JSON 代码"}
	ui.Row(c).FillWidth().Padding(0, 12).Gap(4).Background(sp.Surface).Children(func() {
		for idx, title := range tabs {
			i := idx
			selected := st.activeTab == i
			fg := sp.OnSurfaceVariant
			if selected {
				fg = sp.Primary
			}
			if ui.ButtonBase(c.Key(fmt.Sprintf("st-tab-%d", i))).Grow(1).HoverBackground(sp.SurfaceContainer).Children(func() {
				ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Box(c).Padding(9, 4, 0, 4).Children(func() {
						t := ui.Text(c, title).FontSize(13).TextColor(fg)
						if selected {
							t.Bold()
						}
					})
					bar := ui.Box(c).FillWidth().Height(2).Radius(1)
					if selected {
						bar.Background(sp.Primary)
					}
				})
			}).Clicked() {
				st.activeTab = i
				if i == 3 {
					st.syncJSONDraft()
				}
			}
		}
	})
}

func (a *App) renderStudioColorsTab(c *ui.Context, sp Palette, st *themeStudioState) {
	// 1. Smart Palette Generator Strip
	ui.Column(c).FillWidth().Padding(10, 12).Gap(8).Radius(10).Background(sp.SurfaceContainer).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "按主色智能派生").FontSize(12).Bold().TextColor(sp.OnSurface)
			ui.Box(c).Grow(1)
			// 4 moods
			for _, m := range []struct{ id, label string }{
				{MoodNeutral, "中性"},
				{MoodTinted, "轻染"},
				{MoodHighContrast, "高对比"},
				{MoodWarm, "暖纸"},
			} {
				md := m
				sel := st.seedMood == md.id
				bg, fg := sp.Surface, sp.OnSurfaceVariant
				if sel {
					bg, fg = sp.Primary, sp.OnPrimary
				}
				if ui.ButtonBase(c.Key("st-mood-"+md.id)).Padding(3, 7).Radius(6).Background(bg).Children(func() {
					ui.Text(c, md.label).FontSize(11).TextColor(fg)
				}).Clicked() {
					st.seedMood = md.id
				}
			}
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			for _, sw := range studioProSwatches {
				swatch := sw
				col := ui.RGB(swatch.RGB.R, swatch.RGB.G, swatch.RGB.B)
				if ui.ButtonBase(c.Key("st-seed-sw-"+swatch.Name)).Size(20, 20).Radius(10).Background(col).Border(1, sp.OutlineVariant).Tooltip(swatch.Name).Clicked() {
					st.pushUndo()
					st.seedHexInput = formatHexRGB(swatch.RGB)
					st.draftLight, st.draftDark = GenerateSmartYunUIPalettes(swatch.RGB, st.seedMood)
					st.syncRoleHexFromSelection()
					st.syncJSONDraft()
				}
			}
			ui.Box(c).Grow(1)
			ui.TextInput(c.Key("st-seed-hex"), &st.seedHexInput).Placeholder("#2d65a7").Width(82)
			if ui.ButtonBase(c.Key("st-seed-gen")).Padding(5, 10).Radius(7).Background(sp.Primary).Children(func() {
				ui.Text(c, "派生浅/深").FontSize(11).Bold().TextColor(sp.OnPrimary)
			}).Clicked() {
				if rgb, ok := parseHexRGBStrict(st.seedHexInput); ok {
					st.pushUndo()
					st.draftLight, st.draftDark = GenerateSmartYunUIPalettes(rgb, st.seedMood)
					st.syncRoleHexFromSelection()
					st.syncJSONDraft()
				}
			}
		})
	})

	// 2. Active Selected Role Precision Color Editor
	rm := findRoleMeta(st.selectedRole)
	curRGB := rm.Get(st.activeTokens())
	setRoleRGB := func(next YunUIRGB, recordUndo bool) {
		if recordUndo {
			st.pushUndo()
		}
		tok := st.activeTokensPtr()
		rm.Set(tok, next)
		st.roleHexInput = formatHexRGB(next)
		st.syncJSONDraft()
	}

	ui.Column(c).FillWidth().Padding(10, 12).Gap(8).Radius(10).Background(sp.SurfaceContainer).Border(1, sp.OutlineVariant).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c).Size(24, 24).Radius(6).Background(ui.RGB(curRGB.R, curRGB.G, curRGB.B)).Border(1, sp.Outline)
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Textf(c, "%s  ·  %s", rm.Label, rm.Key).FontSize(12).Bold().TextColor(sp.OnSurface)
			})
			if ui.TextInput(c.Key("st-role-hex"), &st.roleHexInput).Placeholder("#RRGGBB").Width(90).Submitted() {
				if parsed, ok := parseHexRGBStrict(st.roleHexInput); ok {
					setRoleRGB(parsed, true)
				}
			}
			if ui.ButtonBase(c.Key("st-role-hex-ok")).Padding(5, 9).Radius(6).Background(sp.PrimaryContainer).Children(func() {
				ui.Text(c, "应用").FontSize(11).Bold().TextColor(sp.OnPrimaryContainer)
			}).Clicked() {
				if parsed, ok := parseHexRGBStrict(st.roleHexInput); ok {
					setRoleRGB(parsed, true)
				}
			}
		})
		// Hue strip + quick tonal adjust buttons
		ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
			for i, hc := range studioHueStrip {
				hueCol := hc
				if ui.ButtonBase(c.Key(fmt.Sprintf("st-hue-%d", i))).Grow(1).Height(18).Radius(4).Background(ui.RGB(hueCol.R, hueCol.G, hueCol.B)).Clicked() {
					setRoleRGB(hueCol, true)
				}
			}
		})
		// RGB precise channel steppers + quick lightness tweaks
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			channel := func(key, ch string, val uint8, apply func(uint8)) {
				ui.Row(c).Grow(1).Padding(2, 4).Gap(3).Radius(6).Background(sp.Surface).AlignItems(ui.Center).Children(func() {
					ui.Text(c, ch).FontSize(11).Bold().TextColor(sp.OnSurfaceVariant)
					if ui.ButtonBase(c.Key(key+"-m")).Size(18, 18).Radius(4).Center().Background(sp.SurfaceContainer).Children(func() {
						ui.Text(c, "−").FontSize(11).TextColor(sp.OnSurface)
					}).Clicked() {
						nv := int(val) - 8
						if nv < 0 {
							nv = 0
						}
						apply(uint8(nv))
					}
					ui.Textf(c, "%3d", val).FontSize(11).Bold().TextColor(sp.OnSurface).Grow(1).TextAlign(ui.Center)
					if ui.ButtonBase(c.Key(key+"-p")).Size(18, 18).Radius(4).Center().Background(sp.SurfaceContainer).Children(func() {
						ui.Text(c, "+").FontSize(11).TextColor(sp.OnSurface)
					}).Clicked() {
						nv := int(val) + 8
						if nv > 255 {
							nv = 255
						}
						apply(uint8(nv))
					}
				})
			}
			channel("st-ch-r", "R", curRGB.R, func(v uint8) { setRoleRGB(YunUIRGB{v, curRGB.G, curRGB.B}, true) })
			channel("st-ch-g", "G", curRGB.G, func(v uint8) { setRoleRGB(YunUIRGB{curRGB.R, v, curRGB.B}, true) })
			channel("st-ch-b", "B", curRGB.B, func(v uint8) { setRoleRGB(YunUIRGB{curRGB.R, curRGB.G, v}, true) })
			if ui.ButtonBase(c.Key("st-ch-lgt")).Padding(4, 6).Radius(6).Background(sp.Surface).Tooltip("提亮 6%").Children(func() {
				ui.Text(c, "亮+").FontSize(11).TextColor(sp.OnSurface)
			}).Clicked() {
				h, s, l := rgbToHSL(curRGB)
				setRoleRGB(hslToRGB(h, s, math.Min(0.98, l+0.06)), true)
			}
			if ui.ButtonBase(c.Key("st-ch-drk")).Padding(4, 6).Radius(6).Background(sp.Surface).Tooltip("压暗 6%").Children(func() {
				ui.Text(c, "暗-").FontSize(11).TextColor(sp.OnSurface)
			}).Clicked() {
				h, s, l := rgbToHSL(curRGB)
				setRoleRGB(hslToRGB(h, s, math.Max(0.02, l-0.06)), true)
			}
		})
	})

	// 3. 16 Semantic Roles Grouped 2-Column Matrix
	groups := []string{"背景层级", "文字描边", "品牌强调", "状态语义"}
	tok := st.activeTokens()
	for _, gName := range groups {
		var items []yunuiColorRoleMeta
		for _, r := range yunuiColorRoles {
			if r.Group == gName {
				items = append(items, r)
			}
		}
		ui.Column(c).FillWidth().Gap(5).Children(func() {
			ui.Text(c, gName).FontSize(11).Bold().TextColor(sp.OnSurfaceVariant)
			for row := 0; row < len(items); row += 2 {
				ui.Row(c).FillWidth().Gap(6).Children(func() {
					for col := 0; col < 2; col++ {
						idx := row + col
						if idx >= len(items) {
							ui.Box(c).Grow(1)
							continue
						}
						role := items[idx]
						rgb := role.Get(tok)
						selected := st.selectedRole == role.Key
						cardBg := sp.SurfaceContainer
						borderCol := sp.OutlineVariant
						borderW := float32(1)
						if selected {
							cardBg = sp.PrimaryContainer
							borderCol = sp.Primary
							borderW = 1.5
						}
						if ui.ButtonBase(c.Key("st-role-"+role.Key)).Grow(1).Padding(6, 8).Radius(8).Background(cardBg).Border(borderW, borderCol).HoverBackground(sp.SurfaceContainerHigh).Children(func() {
							ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
								ui.Box(c).Size(18, 18).Radius(5).Background(ui.RGB(rgb.R, rgb.G, rgb.B)).Border(1, sp.OutlineVariant)
								ui.Column(c).Grow(1).Gap(1).Children(func() {
									ui.Text(c, role.Label).FontSize(12).Bold().TextColor(sp.OnSurface).MaxLines(1)
									ui.Text(c, strings.ToUpper(formatHexRGB(rgb))).FontSize(10).TextColor(sp.OnSurfaceVariant)
								})
							})
						}).Clicked() {
							st.selectedRole = role.Key
							st.roleHexInput = formatHexRGB(rgb)
						}
					}
				})
			}
		})
	}
}

func (a *App) renderStudioStyleTab(c *ui.Context, sp Palette, st *themeStudioState) {
	style := &st.draftStyle
	commitStyle := func(fn func()) {
		st.pushUndo()
		fn()
		*style = NormalizeYunUIStyleTokens(*style)
		st.syncJSONDraft()
	}

	sectionBox := func(title string, body func()) {
		ui.Column(c).FillWidth().Padding(11, 12).Gap(9).Radius(10).Background(sp.SurfaceContainer).Children(func() {
			ui.Text(c, title).FontSize(12).Bold().TextColor(sp.OnSurfaceVariant)
			body()
		})
	}

	// Radius & Border
	sectionBox("几何与描边", func() {
		// Card Radius (0..24)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "卡片圆角").FontSize(13).Bold().TextColor(sp.OnSurface)
			ui.Box(c).Grow(1)
			for _, v := range []float32{0, 8, 14, 20} {
				val := v
				sel := math.Abs(float64(style.CardRadius-val)) < 0.5
				if FilterChip(c.Key(fmt.Sprintf("st-cr-%.0f", val)), sp, fmt.Sprintf("%.0f", val), sel).Padding(4, 8).Clicked() {
					commitStyle(func() { style.CardRadius = val })
				}
			}
			if ui.ButtonBase(c.Key("st-cr-dec")).Size(24, 24).Radius(6).Center().Background(sp.Surface).Children(func() { ui.Text(c, "−").FontSize(13).TextColor(sp.OnSurface) }).Clicked() {
				commitStyle(func() { style.CardRadius -= 2 })
			}
			ui.Textf(c, "%.0fpx", style.CardRadius).FontSize(12).Bold().TextColor(sp.OnSurface).Width(36).TextAlign(ui.Center)
			if ui.ButtonBase(c.Key("st-cr-inc")).Size(24, 24).Radius(6).Center().Background(sp.Surface).Children(func() { ui.Text(c, "+").FontSize(13).TextColor(sp.OnSurface) }).Clicked() {
				commitStyle(func() { style.CardRadius += 2 })
			}
		})
		// Button Radius (0..20)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "按钮圆角").FontSize(13).Bold().TextColor(sp.OnSurface)
			ui.Box(c).Grow(1)
			for _, v := range []float32{4, 8, 12, 18} {
				val := v
				sel := math.Abs(float64(style.ButtonRadius-val)) < 0.5
				if FilterChip(c.Key(fmt.Sprintf("st-br-%.0f", val)), sp, fmt.Sprintf("%.0f", val), sel).Padding(4, 8).Clicked() {
					commitStyle(func() { style.ButtonRadius = val })
				}
			}
			if ui.ButtonBase(c.Key("st-br-dec")).Size(24, 24).Radius(6).Center().Background(sp.Surface).Children(func() { ui.Text(c, "−").FontSize(13).TextColor(sp.OnSurface) }).Clicked() {
				commitStyle(func() { style.ButtonRadius -= 2 })
			}
			ui.Textf(c, "%.0fpx", style.ButtonRadius).FontSize(12).Bold().TextColor(sp.OnSurface).Width(36).TextAlign(ui.Center)
			if ui.ButtonBase(c.Key("st-br-inc")).Size(24, 24).Radius(6).Center().Background(sp.Surface).Children(func() { ui.Text(c, "+").FontSize(13).TextColor(sp.OnSurface) }).Clicked() {
				commitStyle(func() { style.ButtonRadius += 2 })
			}
		})
		// Border Width
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "描边粗细").FontSize(13).Bold().TextColor(sp.OnSurface)
			ui.Box(c).Grow(1)
			bwOpts := []float32{0, 0.5, 1.0, 1.5, 2.0}
			segs := make([]SegmentOption, 0, len(bwOpts))
			for _, w := range bwOpts {
				val := w
				segs = append(segs, SegmentOption{
					Key:      fmt.Sprintf("st-bw-%.1f", val),
					Label:    fmt.Sprintf("%g", val),
					Selected: math.Abs(float64(style.BorderWidth-val)) < 0.1,
					OnSelect: func() { commitStyle(func() { style.BorderWidth = val }) },
				})
			}
			SegmentedControl(c, sp, segs)
		})
	})

	// Material & Component Styles
	sectionBox("质感与组件形态", func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "卡片质感").FontSize(13).Bold().TextColor(sp.OnSurface)
			ui.Box(c).Grow(1)
			SegmentedControl(c, sp, []SegmentOption{
				{Key: "st-cs-el", Label: "柔和", Selected: style.CardStyle == CardStyleElevated, OnSelect: func() { commitStyle(func() { style.CardStyle = CardStyleElevated }) }},
				{Key: "st-cs-ou", Label: "描边", Selected: style.CardStyle == CardStyleOutlined, OnSelect: func() { commitStyle(func() { style.CardStyle = CardStyleOutlined }) }},
				{Key: "st-cs-fl", Label: "扁平", Selected: style.CardStyle == CardStyleFlat, OnSelect: func() { commitStyle(func() { style.CardStyle = CardStyleFlat }) }},
				{Key: "st-cs-tn", Label: "色调", Selected: style.CardStyle == CardStyleTonal, OnSelect: func() { commitStyle(func() { style.CardStyle = CardStyleTonal }) }},
			})
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "进度条形态").FontSize(13).Bold().TextColor(sp.OnSurface)
			ui.Box(c).Grow(1)
			SegmentedControl(c, sp, []SegmentOption{
				{Key: "st-ps-wv", Label: "流光", Selected: style.ProgressStyle == ProgressStyleWave, OnSelect: func() { commitStyle(func() { style.ProgressStyle = ProgressStyleWave }) }},
				{Key: "st-ps-ln", Label: "直线", Selected: style.ProgressStyle == ProgressStyleLinear, OnSelect: func() { commitStyle(func() { style.ProgressStyle = ProgressStyleLinear }) }},
				{Key: "st-ps-sg", Label: "分段", Selected: style.ProgressStyle == ProgressStyleSegmented, OnSelect: func() { commitStyle(func() { style.ProgressStyle = ProgressStyleSegmented }) }},
			})
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "导航栏风格").FontSize(13).Bold().TextColor(sp.OnSurface)
			ui.Box(c).Grow(1)
			SegmentedControl(c, sp, []SegmentOption{
				{Key: "st-ns-pl", Label: "胶囊", Selected: style.NavStyle == NavStylePill, OnSelect: func() { commitStyle(func() { style.NavStyle = NavStylePill }) }},
				{Key: "st-ns-in", Label: "侧条", Selected: style.NavStyle == NavStyleIndicator, OnSelect: func() { commitStyle(func() { style.NavStyle = NavStyleIndicator }) }},
				{Key: "st-ns-mn", Label: "极简", Selected: style.NavStyle == NavStyleMinimal, OnSelect: func() { commitStyle(func() { style.NavStyle = NavStyleMinimal }) }},
			})
		})
	})

	// Density, Typography & Glass
	sectionBox("密度、字号与桌面材质", func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "界面密度").FontSize(13).Bold().TextColor(sp.OnSurface)
			ui.Box(c).Grow(1)
			SegmentedControl(c, sp, []SegmentOption{
				{Key: "st-sp-85", Label: "紧凑 85%", Selected: style.SpacingScale < 0.92, OnSelect: func() { commitStyle(func() { style.SpacingScale = 0.85 }) }},
				{Key: "st-sp-100", Label: "标准 100%", Selected: style.SpacingScale >= 0.92 && style.SpacingScale <= 1.06, OnSelect: func() { commitStyle(func() { style.SpacingScale = 1.0 }) }},
				{Key: "st-sp-112", Label: "舒展 112%", Selected: style.SpacingScale > 1.06, OnSelect: func() { commitStyle(func() { style.SpacingScale = 1.12 }) }},
			})
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "字号缩放").FontSize(13).Bold().TextColor(sp.OnSurface)
			ui.Box(c).Grow(1)
			SegmentedControl(c, sp, []SegmentOption{
				{Key: "st-fs-90", Label: "90%", Selected: style.FontScale < 0.95, OnSelect: func() { commitStyle(func() { style.FontScale = 0.90 }) }},
				{Key: "st-fs-100", Label: "100%", Selected: style.FontScale >= 0.95 && style.FontScale <= 1.04, OnSelect: func() { commitStyle(func() { style.FontScale = 1.0 }) }},
				{Key: "st-fs-108", Label: "108%", Selected: style.FontScale > 1.04 && style.FontScale <= 1.12, OnSelect: func() { commitStyle(func() { style.FontScale = 1.08 }) }},
				{Key: "st-fs-115", Label: "115%", Selected: style.FontScale > 1.12, OnSelect: func() { commitStyle(func() { style.FontScale = 1.15 }) }},
			})
		})
		HDivider(c, sp)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Windows 11 液态玻璃（Acrylic 侧栏）").FontSize(13).Bold().TextColor(sp.OnSurface)
			ui.Box(c).Grow(1)
			ui.Switch(c.Key("st-glass-sw"), &st.draftLiquidGlass).Label("液态玻璃")
		})
	})

	ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
		if OutlinedBtn(c.Key("st-style-reset"), sp, "重置形体").Clicked() {
			commitStyle(func() { *style = DefaultYunUIStyleTokens() })
		}
	})
}

func (a *App) renderStudioLayoutTab(c *ui.Context, sp Palette, st *themeStudioState) {
	ensureRootCard := func() *YunUILayoutNode {
		if len(st.draftLayout) == 0 || st.draftLayout[0].Kind != "card" {
			st.draftLayout = WorkbenchTemplate("quick_hub")
		}
		return &st.draftLayout[0]
	}

	ui.Column(c).FillWidth().Padding(10, 12).Gap(9).Radius(10).Background(sp.SurfaceContainer).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "在解析页显示自定义工作台").FontSize(13).Bold().TextColor(sp.OnSurface)
			ui.Box(c).Grow(1)
			if ui.Switch(c.Key("st-layout-en"), &st.draftLayoutEnabled).Label("启用工作台").Changed() {
				st.syncJSONDraft()
			}
		})
		HDivider(c, sp)
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, "预设模板").FontSize(11).Bold().TextColor(sp.OnSurfaceVariant)
			for _, tpl := range []struct{ id, label string }{
				{"quick_hub", "极速控制面板"},
				{"status_dashboard", "状态仪表卡"},
				{"minimal_toolbar", "极简工具条"},
			} {
				tp := tpl
				if OutlinedBtn(c.Key("st-tpl-"+tp.id), sp, tp.label).Padding(5, 9).Clicked() {
					st.pushUndo()
					st.draftLayout = WorkbenchTemplate(tp.id)
					st.draftLayoutEnabled = true
					st.selectedBlockIdx = 0
					st.syncJSONDraft()
				}
			}
		})
	})

	root := ensureRootCard()
	// Card title edit
	cardTitle := propString(root.Props, "title", "快捷工作台")
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "工作台标题").FontSize(12).Bold().TextColor(sp.OnSurfaceVariant)
		if ui.TextInput(c.Key("st-wb-title"), &cardTitle).Grow(1).Submitted() || cardTitle != propString(root.Props, "title", "快捷工作台") {
			if root.Props == nil {
				root.Props = map[string]any{}
			}
			root.Props["title"] = cardTitle
			st.syncJSONDraft()
		}
	})

	// Add block toolbar
	ui.Column(c).FillWidth().Padding(10, 12).Gap(7).Radius(10).Background(sp.SurfaceContainer).Children(func() {
		ui.Text(c, "添加模块").FontSize(11).Bold().TextColor(sp.OnSurfaceVariant)
		ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
			addBlock := func(label, kind string, makeNode func(int) YunUILayoutNode) {
				if OutlinedBtn(c.Key("st-add-"+kind), sp, "+ "+label).Padding(4, 9).Clicked() {
					st.pushUndo()
					root.Children = append(root.Children, makeNode(len(root.Children)+1))
					st.selectedBlockIdx = len(root.Children) - 1
					st.draftLayoutEnabled = true
					st.syncJSONDraft()
				}
			}
			addBlock("标题", "heading", func(n int) YunUILayoutNode {
				return YunUILayoutNode{Key: fmt.Sprintf("hd-%d", n), Kind: "heading", Props: map[string]any{"text": "新分区标题"}}
			})
			addBlock("文本", "text", func(n int) YunUILayoutNode {
				return YunUILayoutNode{Key: fmt.Sprintf("tx-%d", n), Kind: "text", Props: map[string]any{"text": "活跃 {active_count} · 总速 {total_speed}"}}
			})
			addBlock("按钮行", "button_row", func(n int) YunUILayoutNode {
				return YunUILayoutNode{
					Key:  fmt.Sprintf("br-%d", n),
					Kind: "button_row",
					Children: []YunUILayoutNode{
						{Key: fmt.Sprintf("b-%d-1", n), Kind: "button", Props: map[string]any{"label": "粘贴并解析", "action": "paste_resolve", "primary": true}},
						{Key: fmt.Sprintf("b-%d-2", n), Kind: "button", Props: map[string]any{"label": "下载管理", "action": "tab_downloads"}},
					},
				}
			})
			addBlock("键值指标", "metric", func(n int) YunUILayoutNode {
				return YunUILayoutNode{Key: fmt.Sprintf("mt-%d", n), Kind: "metric", Props: map[string]any{"label": "当前总速", "value": "{total_speed}"}}
			})
			addBlock("进度条", "progress", func(n int) YunUILayoutNode {
				return YunUILayoutNode{Key: fmt.Sprintf("pg-%d", n), Kind: "progress", Props: map[string]any{"label": "队列进度", "value": 72}}
			})
			addBlock("分割线", "divider", func(n int) YunUILayoutNode {
				return YunUILayoutNode{Key: fmt.Sprintf("dv-%d", n), Kind: "divider"}
			})
		})
	})

	// Module list with up/down/delete & select
	kindLabel := func(k string) string {
		switch k {
		case "heading":
			return "标题"
		case "text":
			return "文本"
		case "button_row":
			return "按钮行"
		case "metric":
			return "指标"
		case "progress":
			return "进度条"
		case "divider":
			return "分割线"
		default:
			return k
		}
	}
	blockSummary := func(n YunUILayoutNode) string {
		switch n.Kind {
		case "heading", "text":
			return propString(n.Props, "text", "")
		case "button_row":
			var labels []string
			for _, ch := range n.Children {
				labels = append(labels, propString(ch.Props, "label", "按钮"))
			}
			return strings.Join(labels, " / ")
		case "metric":
			return propString(n.Props, "label", "") + "：" + propString(n.Props, "value", "")
		case "progress":
			return fmt.Sprintf("%s (%.0f%%)", propString(n.Props, "label", "进度"), propFloat(n.Props, "value", 50))
		case "divider":
			return "水平分割线"
		default:
			return n.Key
		}
	}

	ui.Column(c).FillWidth().Gap(5).Children(func() {
		for idx := 0; idx < len(root.Children); idx++ {
			i := idx
			blk := root.Children[i]
			selected := st.selectedBlockIdx == i
			bg := sp.SurfaceContainer
			bd := sp.OutlineVariant
			if selected {
				bg = sp.PrimaryContainer
				bd = sp.Primary
			}
			ui.Row(c.Key(fmt.Sprintf("st-blk-%d-%s", i, blk.Key))).FillWidth().Padding(6, 8).Gap(6).Radius(8).Background(bg).Border(1, bd).AlignItems(ui.Center).Children(func() {
				if ui.ButtonBase(c.Key(fmt.Sprintf("st-blk-sel-%d", i))).Grow(1).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						DesktopPillColors(c, kindLabel(blk.Kind), sp.Surface, sp.OnSurface)
						ui.Text(c, blockSummary(blk)).FontSize(12).TextColor(sp.OnSurface).Grow(1).MaxLines(1)
					})
				}).Clicked() {
					st.selectedBlockIdx = i
				}
				if ui.ButtonBase(c.Key(fmt.Sprintf("st-blk-up-%d", i))).Size(22, 22).Radius(5).Center().Background(sp.Surface).Disabled(i == 0).Children(func() {
					ui.Text(c, "↑").FontSize(11).TextColor(sp.OnSurface)
				}).Clicked() && i > 0 {
					st.pushUndo()
					root.Children[i-1], root.Children[i] = root.Children[i], root.Children[i-1]
					st.selectedBlockIdx = i - 1
					st.syncJSONDraft()
				}
				if ui.ButtonBase(c.Key(fmt.Sprintf("st-blk-dn-%d", i))).Size(22, 22).Radius(5).Center().Background(sp.Surface).Disabled(i >= len(root.Children)-1).Children(func() {
					ui.Text(c, "↓").FontSize(11).TextColor(sp.OnSurface)
				}).Clicked() && i < len(root.Children)-1 {
					st.pushUndo()
					root.Children[i+1], root.Children[i] = root.Children[i], root.Children[i+1]
					st.selectedBlockIdx = i + 1
					st.syncJSONDraft()
				}
				if ui.ButtonBase(c.Key(fmt.Sprintf("st-blk-rm-%d", i))).Size(22, 22).Radius(5).Center().Background(sp.ErrorContainer).Children(func() {
					ui.Text(c, "×").FontSize(12).Bold().TextColor(sp.OnErrorContainer)
				}).Clicked() {
					st.pushUndo()
					root.Children = append(root.Children[:i], root.Children[i+1:]...)
					if st.selectedBlockIdx >= len(root.Children) && st.selectedBlockIdx > 0 {
						st.selectedBlockIdx--
					}
					st.syncJSONDraft()
					return
				}
			})
		}
	})

	// Selected block property inspector
	if st.selectedBlockIdx >= 0 && st.selectedBlockIdx < len(root.Children) {
		blk := &root.Children[st.selectedBlockIdx]
		if blk.Props == nil {
			blk.Props = map[string]any{}
		}
		ui.Column(c).FillWidth().Padding(10, 12).Gap(8).Radius(10).Background(sp.SurfaceContainer).Border(1, sp.OutlineVariant).Children(func() {
			ui.Textf(c, "编辑模块：%s", kindLabel(blk.Kind)).FontSize(12).Bold().TextColor(sp.OnSurface)
			switch blk.Kind {
			case "heading", "text":
				txt := propString(blk.Props, "text", "")
				ui.TextInput(c.Key(fmt.Sprintf("st-ed-txt-%d", st.selectedBlockIdx)), &txt).Placeholder("输入文案（支持 {active_count} / {done_count} / {total_speed}）").FillWidth()
				if txt != propString(blk.Props, "text", "") {
					blk.Props["text"] = txt
					st.syncJSONDraft()
				}
			case "metric":
				lbl := propString(blk.Props, "label", "")
				val := propString(blk.Props, "value", "")
				ui.Row(c).FillWidth().Gap(6).Children(func() {
					ui.TextInput(c.Key(fmt.Sprintf("st-ed-ml-%d", st.selectedBlockIdx)), &lbl).Placeholder("指标名").Width(120)
					ui.TextInput(c.Key(fmt.Sprintf("st-ed-mv-%d", st.selectedBlockIdx)), &val).Placeholder("值或模板变量").Grow(1)
				})
				if lbl != propString(blk.Props, "label", "") || val != propString(blk.Props, "value", "") {
					blk.Props["label"] = lbl
					blk.Props["value"] = val
					st.syncJSONDraft()
				}
			case "progress":
				lbl := propString(blk.Props, "label", "进度")
				pct := int(propFloat(blk.Props, "value", 68))
				ui.TextInput(c.Key(fmt.Sprintf("st-ed-pl-%d", st.selectedBlockIdx)), &lbl).Placeholder("进度条标题").FillWidth()
				if lbl != propString(blk.Props, "label", "进度") {
					blk.Props["label"] = lbl
					st.syncJSONDraft()
				}
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "示例进度").FontSize(12).TextColor(sp.OnSurfaceVariant)
					ui.Box(c).Grow(1)
					for _, pv := range []int{25, 50, 68, 90} {
						v := pv
						if FilterChip(c.Key(fmt.Sprintf("st-ed-pv-%d-%d", st.selectedBlockIdx, v)), sp, fmt.Sprintf("%d%%", v), pct == v).Padding(3, 8).Clicked() {
							st.pushUndo()
							blk.Props["value"] = float64(v)
							st.syncJSONDraft()
						}
					}
				})
			case "button_row":
				for bi := 0; bi < len(blk.Children); bi++ {
					btnIdx := bi
					b := &blk.Children[btnIdx]
					bLbl := propString(b.Props, "label", "按钮")
					bAct := propString(b.Props, "action", "paste_resolve")
					ui.Row(c.Key(fmt.Sprintf("st-brow-%d-%d", st.selectedBlockIdx, btnIdx))).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.TextInput(c.Key(fmt.Sprintf("st-blbl-%d-%d", st.selectedBlockIdx, btnIdx)), &bLbl).Width(108)
						if bLbl != propString(b.Props, "label", "按钮") {
							b.Props["label"] = bLbl
							st.syncJSONDraft()
						}
						if ui.ButtonBase(c.Key(fmt.Sprintf("st-bact-%d-%d", st.selectedBlockIdx, btnIdx))).Grow(1).Padding(5, 8).Radius(6).Background(sp.Surface).Children(func() {
							ui.Text(c, "动作："+workbenchActionLabel(bAct)).FontSize(11).TextColor(sp.OnSurface)
						}).Clicked() {
							st.pushUndo()
							nextAct := workbenchActions[0].ID
							for ai, am := range workbenchActions {
								if am.ID == bAct {
									nextAct = workbenchActions[(ai+1)%len(workbenchActions)].ID
									break
								}
							}
							b.Props["action"] = nextAct
							st.syncJSONDraft()
						}
						if ui.ButtonBase(c.Key(fmt.Sprintf("st-brm-%d-%d", st.selectedBlockIdx, btnIdx))).Size(22, 22).Radius(5).Center().Background(sp.ErrorContainer).Children(func() {
							ui.Text(c, "×").FontSize(11).TextColor(sp.OnErrorContainer)
						}).Clicked() {
							st.pushUndo()
							blk.Children = append(blk.Children[:btnIdx], blk.Children[btnIdx+1:]...)
							st.syncJSONDraft()
							return
						}
					})
				}
				if OutlinedBtn(c.Key(fmt.Sprintf("st-badd-%d", st.selectedBlockIdx)), sp, "+ 添加快捷按钮").Padding(4, 10).Clicked() {
					st.pushUndo()
					blk.Children = append(blk.Children, YunUILayoutNode{
						Key:   fmt.Sprintf("btn-%d", len(blk.Children)+1),
						Kind:  "button",
						Props: map[string]any{"label": "打开工作室", "action": "open_studio"},
					})
					st.syncJSONDraft()
				}
			}
		})
	}
}

func (a *App) renderStudioJSONTab(c *ui.Context, sp Palette, st *themeStudioState) {
	ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
		if PrimaryBtn(c.Key("st-json-copy"), sp, "复制导出 v2").Padding(6, 11).Clicked() {
			st.syncJSONDraft()
			mygo.Clipboard.WriteText(st.jsonDraft)
			a.setToastLocked("已复制完整 YunUI Spec v2 JSON")
		}
		if OutlinedBtn(c.Key("st-json-paste"), sp, "粘贴").Padding(6, 10).Clicked() {
			txt := strings.TrimSpace(mygo.Clipboard.ReadText())
			if txt != "" {
				st.jsonDraft = txt
				st.jsonErr = ""
			}
		}
		if TonalButton(c.Key("st-json-import"), sp, "校验并导入草稿").Padding(6, 11).Clicked() {
			parsed, err := ParseCustomYunUIThemeJSON(st.jsonDraft)
			if err != nil {
				st.jsonErr = err.Error()
			} else {
				st.pushUndo()
				st.draftName = parsed.Name
				st.draftLight = parsed.Light
				st.draftDark = parsed.Dark
				if parsed.HasStyle {
					st.draftStyle = parsed.Style
				}
				if parsed.HasHomeLayout {
					st.draftLayout = cloneLayoutNodes(parsed.HomeLayout)
					st.draftLayoutEnabled = len(st.draftLayout) > 0
				}
				st.syncRoleHexFromSelection()
				st.syncJSONDraft()
			}
		}
		if OutlinedBtn(c.Key("st-json-reset"), sp, "重置预设").Padding(6, 10).Clicked() {
			st.pushUndo()
			base := FindYunUIThemePreset(st.draftBaseID)
			st.draftName = base.Name
			st.draftLight = base.Light
			st.draftDark = base.Dark
			st.draftStyle = DefaultYunUIStyleTokens()
			st.syncRoleHexFromSelection()
			st.syncJSONDraft()
		}
	})
	if st.jsonErr != "" {
		ui.Box(c).FillWidth().Padding(8, 10).Radius(8).Background(sp.ErrorContainer).Children(func() {
			ui.Text(c, "导入失败："+st.jsonErr).FontSize(12).TextColor(sp.OnErrorContainer)
		})
	}
	ui.TextArea(c.Key("st-json-area"), &st.jsonDraft).FillWidth().Height(460).Radius(9).Background(sp.SurfaceContainer).FontSize(12)
}

func (a *App) renderStudioPreviewStage(c *ui.Context, sp Palette, st *themeStudioState) {
	draftTokens := st.activeTokens()
	dp := paletteFromYunUI(draftTokens, st.draftStyle, st.editingDark)
	est := dp.EffStyle()

	modeLabel := "浅色预览"
	if st.editingDark {
		modeLabel = "深色预览"
	}

	ui.Column(c.Key("studio-preview-stage")).Grow(1).FillHeight().Background(sp.Background).Padding(12, 16).Gap(10).Children(func() {
		// Stage header bar
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, "实时桌面舞台").FontSize(13).Bold().TextColor(sp.OnSurface)
			DesktopPillColors(c, modeLabel, sp.PrimaryContainer, sp.OnPrimaryContainer)
			DesktopPillColors(c, fmt.Sprintf("圆角 %.0f/%.0f", est.CardRadius, est.ButtonRadius), sp.SurfaceContainer, sp.OnSurfaceVariant)
			DesktopPillColors(c, yunuiCardStyleLabel(est.CardStyle)+"卡片", sp.SurfaceContainer, sp.OnSurfaceVariant)
			DesktopPillColors(c, yunuiProgressStyleLabel(est.ProgressStyle)+"进度", sp.SurfaceContainer, sp.OnSurfaceVariant)
			DesktopPillColors(c, yunuiNavStyleLabel(est.NavStyle)+"导航", sp.SurfaceContainer, sp.OnSurfaceVariant)
			DesktopPillColors(c, fmt.Sprintf("密度 %.0f%%", est.SpacingScale*100), sp.SurfaceContainer, sp.OnSurfaceVariant)
		})

		// Live Miniature Windows Desktop Window Frame
		ui.Column(c.Key("studio-mini-window")).
			FillWidth().
			Grow(1).
			MinHeight(0).
			Radius(12).
			Background(dp.Background).
			Border(1, dp.Outline).
			Clip().
			Children(func() {
				// Mini Window Titlebar
				ui.Row(c).FillWidth().Height(32).Padding(0, 12).Gap(8).Background(dp.SurfaceContainer).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(10, 10).Radius(5).Background(dp.Primary)
					ui.Text(c, "云取 YunGet").FontSize(12).Bold().TextColor(dp.OnSurface)
					ui.Text(c, "· "+st.draftName).FontSize(11).TextColor(dp.OnSurfaceVariant)
					ui.Box(c).Grow(1)
					if st.draftLiquidGlass {
						DesktopPillColors(c, "Acrylic", dp.PrimaryContainer, dp.OnPrimaryContainer)
					}
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(9, 9).Radius(5).Background(dp.OutlineVariant)
						ui.Box(c).Size(9, 9).Radius(5).Background(dp.OutlineVariant)
						ui.Box(c).Size(9, 9).Radius(5).Background(dp.Error)
					})
				})
				ui.Box(c).FillWidth().Height(1).Background(dp.OutlineVariant)

				// Mini Desktop Body: Left Nav Rail + Right Workspace
				ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
					// Mini Nav Rail (reflects NavStyle)
					railBg := dp.SurfaceContainer
					if st.draftLiquidGlass {
						railBg.A = 232
					}
					ui.Column(c).Width(148).Shrink(0).FillHeight().Padding(10, 8).Gap(4).Background(railBg).Children(func() {
						miniNav := func(label string, icon *ui.SVG, chosen bool, badge string) {
							fg, bg := dp.OnSurfaceVariant, ui.Transparent
							navR := est.ButtonRadius
							showBar := false
							if chosen {
								switch est.NavStyle {
								case NavStyleIndicator:
									fg = dp.Primary
									bg = ui.RGBA(dp.Primary.R, dp.Primary.G, dp.Primary.B, 0.12)
									showBar = true
								case NavStyleMinimal:
									fg = dp.Primary
									bg = ui.Transparent
								default: // pill
									fg, bg = dp.OnPrimaryContainer, dp.PrimaryContainer
									if navR < 10 {
										navR = 10
									}
								}
							}
							ui.Box(c).FillWidth().Height(32).Radius(navR).Background(bg).Padding(0, 9).Children(func() {
								if showBar {
									ui.Box(c).Absolute().Left(0).Top(6).Bottom(6).Width(3).Radius(2).Background(dp.Primary)
								}
								ui.Row(c).Fill().Gap(7).AlignItems(ui.Center).Children(func() {
									ui.Icon(c, icon).Size(14, 14).TextColor(fg)
									t := ui.Text(c, label).FontSize(dp.ScaledFont(12)).TextColor(fg).NoWrap().MaxLines(1)
									if chosen {
										t.Bold()
									}
									if badge != "" {
										ui.Box(c).Grow(1)
										ui.Box(c).Padding(1, 5).Radius(8).Background(dp.Primary).Children(func() {
											ui.Text(c, badge).FontSize(9).Bold().TextColor(dp.OnPrimary)
										})
									}
								})
							})
						}
						miniNav("链接解析", IconLink, false, "")
						miniNav("我的网盘", IconCloud, false, "")
						miniNav("下载管理", IconDownload, true, "2")
						miniNav("设置", IconSettings, false, "")
						ui.Box(c).Grow(1)
						// Mini throughput card reflecting CardStyle/CardRadius
						speedCard := ui.Column(c).FillWidth().Padding(dp.ScaledSpace(8)).Gap(3)
						dp.ApplyCardChrome(speedCard).Children(func() {
							ui.Text(c, "实时速度").FontSize(10).TextColor(dp.OnSurfaceVariant)
							ui.Text(c, "64.2 MB/s").FontSize(dp.ScaledFont(13)).Bold().TextColor(dp.OnSurface)
							YunUIProgressBar(c, dp, 0.78, dp.Primary, 4)
						})
					})
					ui.Box(c).Width(1).FillHeight().Background(dp.OutlineVariant)

					// Mini Workspace (Scrollable)
					ui.Scroll(c.Key("studio-mini-ws")).Grow(1).FillHeight().Children(func() {
						ui.Column(c).FillWidth().Padding(dp.ScaledSpace(12)).Gap(dp.ScaledSpace(10)).Children(func() {
							// 1. Resolve Box & Buttons Preview (CardStyle + CardRadius + ButtonRadius)
							resCard := ui.Column(c).FillWidth().Padding(dp.ScaledSpace(12)).Gap(dp.ScaledSpace(8))
							dp.ApplyCardChrome(resCard).Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
									ui.Icon(c, IconLink).Size(15, 15).TextColor(dp.Primary)
									ui.Text(c, "快速解析").FontSize(dp.ScaledFont(13)).Bold().TextColor(dp.OnSurface)
									ui.Box(c).Grow(1)
									ui.Text(c, "已就绪").FontSize(11).TextColor(dp.OnSurfaceVariant)
								})
								ui.Box(c).FillWidth().Padding(7, 10).Radius(est.ButtonRadius).Background(dp.Background).Border(max(float32(0.5), est.BorderWidth), dp.OutlineVariant).Children(func() {
									ui.Text(c, "https://pan.quark.cn/s/yunui-studio-preview").FontSize(dp.ScaledFont(12)).TextColor(dp.OnSurfaceVariant).MaxLines(1)
								})
								ui.Row(c).FillWidth().Gap(dp.ScaledSpace(7)).Wrap().AlignItems(ui.Center).Children(func() {
									PrimaryBtn(c.Key("prev-b1"), dp, "开始解析").Padding(dp.ScaledSpace(6), dp.ScaledSpace(12))
									TonalButton(c.Key("prev-b2"), dp, "批量队列").Padding(dp.ScaledSpace(6), dp.ScaledSpace(11))
									OutlinedBtn(c.Key("prev-b3"), dp, "导出直链").Padding(dp.ScaledSpace(6), dp.ScaledSpace(11))
								})
							})

							// 2. Live Download Task Cards (CardStyle + ProgressStyle)
							dlCard := ui.Column(c).FillWidth().Padding(dp.ScaledSpace(12)).Gap(dp.ScaledSpace(9))
							dp.ApplyCardChrome(dlCard).Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
									FileIconBadge(c, dp, "Ubuntu-24.04-desktop.iso", false, 30, 16)
									ui.Column(c).Grow(1).Gap(2).Children(func() {
										ui.Text(c, "Ubuntu-24.04.2-desktop-amd64.iso").FontSize(dp.ScaledFont(12)).Bold().TextColor(dp.OnSurface).MaxLines(1)
										ui.Text(c, "直链下载 · 16 线程 · 48.6 MB/s").FontSize(10).TextColor(dp.OnSurfaceVariant)
									})
									ui.Text(c, "68%").FontSize(dp.ScaledFont(12)).Bold().TextColor(dp.Primary)
								})
								YunUIProgressBar(c, dp, 0.68, dp.Primary, 6)
								HDivider(c, dp)
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
									FileIconBadge(c, dp, "4K-Travel-Archive.zip", false, 30, 16)
									ui.Column(c).Grow(1).Gap(2).Children(func() {
										ui.Text(c, "设计素材与项目归档 2026.zip").FontSize(dp.ScaledFont(12)).Bold().TextColor(dp.OnSurface).MaxLines(1)
										ui.Text(c, "夸克网盘 · 已暂停 · 620 MB / 1.45 GB").FontSize(10).TextColor(dp.OnSurfaceVariant)
									})
									ui.Text(c, "42%").FontSize(dp.ScaledFont(12)).Bold().TextColor(dp.OnSurfaceVariant)
								})
								YunUIProgressBar(c, dp, 0.42, dp.Tertiary, 6)
							})

							// 3. Semantic Status Badges Strip
							ui.Row(c).FillWidth().Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
								DesktopPillColors(c, "校验通过 Ok", dp.TertiaryContainer, dp.OnTertiaryContainer)
								warnBg := ui.RGBA(dp.WarnColor().R, dp.WarnColor().G, dp.WarnColor().B, 0.16)
								DesktopPillColors(c, "限速提示 Warn", warnBg, dp.WarnColor())
								DesktopPillColors(c, "链接过期 Risk", dp.ErrorContainer, dp.OnErrorContainer)
								DesktopPillColors(c, "强调标签 Accent", dp.PrimaryContainer, dp.OnPrimaryContainer)
							})

							// 4. Custom Workbench Live Preview (if enabled)
							if st.draftLayoutEnabled && len(st.draftLayout) > 0 {
								a.renderWorkbenchLayout(c, dp, st.draftLayout, true)
							}
						})
					})
				})
			})
	})
}
