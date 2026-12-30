package uiapp

import (
	"time"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
)

// 强类型 Match 共享元素标识：不同导航组互不干扰。
type (
	navPillMatchKey     struct{}
	navBarMatchKey      struct{}
	dlTabMatchKey       struct{}
	extTabMatchKey      struct{}
	extCatMatchKey      struct{}
	extSrcMatchKey      struct{}
	settingsTabMatchKey struct{}
	resolveHistMatchKey struct{}
)

// 克制、干脆的桌面动效节奏（零弹性过冲，避免眩晕）。
const (
	motionPageDur      = 190 * time.Millisecond
	motionSegmentDur   = 165 * time.Millisecond
	motionInspectorDur = 180 * time.Millisecond
	motionToolbarDur   = 160 * time.Millisecond
	motionPillMatchDur = 210 * time.Millisecond
)

func desktopTabVisualOrder(tab int) int {
	switch tab {
	case TabResolve:
		return 0
	case TabDrive:
		return 1
	case TabDownload:
		return 2
	case TabCollections:
		return 3
	case TabSettings:
		return 4
	case TabPlugins:
		return 5
	default:
		return 0
	}
}

func settingsGroupOrder(group string) int {
	switch group {
	case "下载与引擎":
		return 0
	case "网络与扩展":
		return 1
	case "外观与通知":
		return 2
	case "备份与迁移":
		return 3
	case "关于云取":
		return 4
	default:
		return 0
	}
}

func extSubTabOrder(modalTab, marketSubTab int) int {
	switch {
	case modalTab == 0 && marketSubTab == 1:
		return 0
	case modalTab == 0 && marketSubTab == 0:
		return 1
	case modalTab == 2:
		return 2
	case modalTab == 1:
		return 3
	case modalTab == 4:
		return 4
	default:
		return 0
	}
}

// initMotionStateLocked 初始化动效追踪哨兵，避免首次静态渲染误触发切换动画。
func (a *App) initMotionStateLocked() {
	if !a.animInited {
		a.animInited = true
		a.animPrevTab = -1
		a.animPrevDlFilter = -1
		a.animPrevExtTab = -1
		a.animPrevHistoryTab = -1
		a.animPrevExtDetail = "\x00"
	}
}

// drivePageMotionLocked 在主页面真实切换时触发克制的纵向微移与淡入（190ms）。
func (a *App) drivePageMotionLocked(c *ui.Context) {
	a.initMotionStateLocked()
	if a.animPrevTab == -1 {
		a.animPrevTab = a.currentTab
		return
	}
	if a.animPrevTab == a.currentTab {
		return
	}
	fromY := float32(10)
	if desktopTabVisualOrder(a.currentTab) < desktopTabVisualOrder(a.animPrevTab) {
		fromY = -10
	}
	a.animPrevTab = a.currentTab
	c.TriggerMotion("page", 0, fromY, 0.996, 0.25, motionPageDur)
}

// driveDlFilterMotionLocked 在下载筛选页签切换时触发水平微移淡入（165ms）。
func (a *App) driveDlFilterMotionLocked(c *ui.Context) {
	a.initMotionStateLocked()
	if a.animPrevDlFilter == -1 {
		a.animPrevDlFilter = a.dlFilter
		return
	}
	if a.animPrevDlFilter == a.dlFilter {
		return
	}
	fromX := float32(12)
	if a.dlFilter < a.animPrevDlFilter {
		fromX = -12
	}
	a.animPrevDlFilter = a.dlFilter
	c.TriggerMotion("dl-list", fromX, 0, 1, 0.30, motionSegmentDur)
}

// driveDlToolsMotionLocked 在展开更多下载工具条时触发轻柔下拉淡入（160ms）。
func (a *App) driveDlToolsMotionLocked(c *ui.Context) {
	a.initMotionStateLocked()
	if a.desktopQueueTools && !a.animPrevQueueTools {
		c.TriggerMotion("dl-tools", 0, -8, 1, 0.25, motionToolbarDur)
	}
	a.animPrevQueueTools = a.desktopQueueTools
}

// driveExtTabMotionLocked 在扩展中心子页签切换时触发水平微移淡入（165ms）。
func (a *App) driveExtTabMotionLocked(c *ui.Context) {
	a.initMotionStateLocked()
	cur := extSubTabOrder(a.pluginModalTab, a.pluginMarketSubTab)
	if a.animPrevExtTab == -1 {
		a.animPrevExtTab = cur
		return
	}
	if a.animPrevExtTab == cur {
		return
	}
	fromX := float32(12)
	if cur < a.animPrevExtTab {
		fromX = -12
	}
	a.animPrevExtTab = cur
	c.TriggerMotion("ext-body", fromX, 0, 1, 0.30, motionSegmentDur)
}

// driveExtDetailMotionLocked 在右侧检查器打开或切换对象时触发轻柔滑入淡现（180ms）。
func (a *App) driveExtDetailMotionLocked(c *ui.Context, detailID string) {
	a.initMotionStateLocked()
	if a.animPrevExtDetail == "\x00" {
		a.animPrevExtDetail = detailID
		return
	}
	if detailID == "" {
		a.animPrevExtDetail = ""
		return
	}
	if a.animPrevExtDetail == detailID {
		return
	}
	a.animPrevExtDetail = detailID
	c.TriggerMotion("ext-inspector", 16, 0, 1, 0.20, motionInspectorDur)
}

// driveSettingsGroupMotionLocked 在设置分类切换时触发水平微移淡入（165ms）。
func (a *App) driveSettingsGroupMotionLocked(c *ui.Context, group string) {
	a.initMotionStateLocked()
	if a.animPrevSettingsGroup == "" {
		a.animPrevSettingsGroup = group
		return
	}
	if a.animPrevSettingsGroup == group {
		return
	}
	fromX := float32(12)
	if settingsGroupOrder(group) < settingsGroupOrder(a.animPrevSettingsGroup) {
		fromX = -12
	}
	a.animPrevSettingsGroup = group
	c.TriggerMotion("settings-body", fromX, 0, 1, 0.30, motionSegmentDur)
}

// driveResolveHistMotionLocked 在解析页历史/收藏切换时触发水平微移淡入（165ms）。
func (a *App) driveResolveHistMotionLocked(c *ui.Context) {
	a.initMotionStateLocked()
	if a.animPrevHistoryTab == -1 {
		a.animPrevHistoryTab = a.historyTab
		return
	}
	if a.animPrevHistoryTab == a.historyTab {
		return
	}
	fromX := float32(10)
	if a.historyTab < a.animPrevHistoryTab {
		fromX = -10
	}
	a.animPrevHistoryTab = a.historyTab
	c.TriggerMotion("resolve-hist", fromX, 0, 1, 0.30, motionSegmentDur)
}

// driveDriveSwitchMotionLocked 在切换左侧网盘账号/平台时触发柔和微移淡入（165ms）。
func (a *App) driveDriveSwitchMotionLocked(c *ui.Context, drv string) {
	a.initMotionStateLocked()
	if a.animPrevDrive == "" {
		a.animPrevDrive = drv
		return
	}
	if a.animPrevDrive == drv {
		return
	}
	a.animPrevDrive = drv
	c.TriggerMotion("drive-files", 10, 0, 1, 0.30, motionSegmentDur)
}
