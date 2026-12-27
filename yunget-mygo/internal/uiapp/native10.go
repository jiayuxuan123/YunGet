package uiapp

import (
	"fmt"
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	realui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

// nativeThemeSourceForMode 将云取主题模式映射为 mygo 1.0 原生系统外观源（驱动 Windows 11 DWM 深色标题栏、亚克力底色、系统菜单与 WebView2 prefers-color-scheme）。
func nativeThemeSourceForMode(mode store.ThemeMode) mygo.ThemeSource {
	switch mode {
	case store.ThemeDark:
		return mygo.ThemeDark
	case store.ThemeLight:
		return mygo.ThemeLight
	default:
		return mygo.ThemeSystem
	}
}

// syncNativeThemeSourceLocked 在桌面端有原生窗口时，将设置里的 ThemeMode 实时同步给 mygo.Theme.SetSource。
func (a *App) syncNativeThemeSourceLocked(mode store.ThemeMode, force bool) {
	if runtime.GOOS == "android" {
		return
	}
	if !force && a.win == nil {
		return
	}
	if !force && a.lastNativeThemeMode == mode {
		return
	}
	a.lastNativeThemeMode = mode
	mygo.Theme.SetSource(nativeThemeSourceForMode(mode))
}

// resolveSystemDarkLocked 获取真实的系统深浅色状态，避免被 c.SetTheme(...) 锁死旧值导致「跟随系统」失灵。
func (a *App) resolveSystemDarkLocked(c *ui.Context, mode store.ThemeMode) bool {
	if runtime.GOOS != "android" && a.win != nil {
		a.syncNativeThemeSourceLocked(mode, false)
		return mygo.Theme.IsDark()
	}
	return c.Theme().Dark
}

// navRailVibrantScrim 计算 Windows 11 Acrylic 穿透侧边栏的自适应半透明色罩，确保深色模式下不被浅色桌面壁纸洗白。
func navRailVibrantScrim(p Palette) ui.Color {
	if p.Dark {
		return ui.RGBA(p.Surface.R, p.Surface.G, p.Surface.B, 0.72)
	}
	return ui.RGBA(p.Surface.R, p.Surface.G, p.Surface.B, 0.78)
}

// navRailMutedForeground 计算侧边栏未选中图标与文字颜色：深色 Acrylic 下提升亮度保证 WCAG 可读性。
func navRailMutedForeground(p Palette, vibrant bool) ui.Color {
	if vibrant && p.Dark {
		return ui.RGBA(p.OnSurface.R, p.OnSurface.G, p.OnSurface.B, 0.80)
	}
	return p.OnSurfaceVariant
}

// setupNative10Features 在 mygo 1.0 视图首次挂载时运行一次：装配原生命令面板、多条堆叠可操作 Toast、主题化右键菜单、提示样式与高分屏快捷键缩放。
func (a *App) setupNative10Features(raw *realui.Context, ctrl *ui.ViewController) {
	a.mu.Lock()
	a.viewCtrl = ctrl
	a.nativeToastMounted = true
	a.mu.Unlock()

	// 1.0 主题化绘制式上下文菜单（圆角/悬停/Danger 标红/平滑过渡，跟随深浅色）
	raw.SetMenuPresentation(realui.PopoverMenus)
	raw.SetTooltipStyle(s.Of(
		s.Radius(8),
		s.Padding(5, 9),
		s.FontSize(12),
	))

	// 1.0 原生高分屏清晰缩放（Ctrl+= / Ctrl+- / Ctrl+0）
	adjustZoom := func(delta float32, reset bool) {
		cur := raw.Zoom()
		if cur <= 0 {
			cur = 1
		}
		next := cur + delta
		if reset {
			next = 1
		}
		if next < 0.75 {
			next = 0.75
		}
		if next > 1.50 {
			next = 1.50
		}
		next = float32(math.Round(float64(next)*20) / 20)
		raw.SetZoom(next)
		raw.AddToast(realui.Toast{
			ID:      "yunget-zoom",
			Title:   fmt.Sprintf("界面缩放：%d%%", int(math.Round(float64(next)*100))),
			Timeout: 2 * time.Second,
		})
	}
	realui.Shortcut(realui.Ctrl, realui.KeyEqual, func() { adjustZoom(0.10, false) })
	realui.Shortcut(realui.Ctrl, realui.KeyMinus, func() { adjustZoom(-0.10, false) })
	realui.Shortcut(realui.Ctrl, realui.Key0, func() { adjustZoom(0, true) })

	// 1.0 原生堆叠 Toast 视口（最多同时显示 3 条、悬停暂停计时，保持不透明清晰可读，不套毛玻璃糊字）
	realui.ToastViewportBase(func(v realui.Element) {
		v.Style(
			s.Position(s.Absolute),
			s.Bottom(20),
			s.Right(24),
			s.Gap(8),
			s.Align(s.End),
		)
	}, func(t realui.ToastParts) {
		t.Root.Style(
			s.Direction(s.Horizontal),
			s.Align(s.Center),
			s.Gap(10),
			s.Padding(10, 14),
			s.Radius(10),
			s.MaxWidth(420),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			realui.Animate(&realui.Transition{Animation: realui.Snappy}),
			s.Enter(s.Opacity(0), s.Y(10)),
			s.Exit(s.Opacity(0), s.Y(6)),
		)
		if t.Type == "error" {
			t.Root.Style(s.Background(s.Palette.Danger))
		} else {
			t.Root.Style(s.Background(s.Palette.Surface))
		}

		txtCol := s.Palette.Text
		subCol := s.Palette.TextMuted
		if t.Type == "error" {
			txtCol = s.Palette.AccentText
			subCol = s.Palette.AccentText
		}
		realui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			realui.Text(t.Title).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(txtCol))
			if t.Description != "" {
				realui.Text(t.Description).Style(s.FontSize(11), s.TextColor(subCol))
			}
		})
		if t.Action != "" {
			t.ActionButton().Style(
				s.Padding(4, 10),
				s.Radius(10),
				s.Background(s.Palette.Accent),
				s.TextColor(s.Palette.AccentText),
				s.FontSize(11),
				s.FontWeight(s.Bold),
			).Children(func() {
				realui.Text(t.Action).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText))
			})
		}
	})

	// 1.0 原生命令面板（虚拟化列表 + 中英文子序列模糊搜索 + 方向键/PgUp/PgDn/Enter/Esc 全键盘导航 + 自动归还焦点）
	pal := command.NewState()
	pal.Label = "云取命令面板"
	pal.Placeholder = "搜索命令：跳转页面、切换深浅主题、导出诊断包、缩放界面或控制下载…"
	pal.EmptyText = "未找到匹配的命令"
	pal.Width = 600
	pal.Height = 360

	a.mu.Lock()
	a.cmdPaletteState = pal
	a.mu.Unlock()

	realui.Effect(func() {
		open := pal.Open.Get()
		a.mu.Lock()
		a.showCommandPalette = open
		a.mu.Unlock()
	})

	command.Palette(pal, func() []command.Item {
		return a.buildNativeCommandItems()
	}, func(id string) {
		a.runNativeCommand(id, adjustZoom)
	})
}

func (a *App) openCommandPaletteLocked() {
	a.showCommandPalette = true
	a.cmdQuery = ""
	if a.cmdPaletteState != nil {
		a.cmdPaletteState.Query.Set("")
		a.cmdPaletteState.Open.Set(true)
	}
}

func (a *App) toggleCommandPaletteLocked() {
	if a.cmdPaletteState != nil {
		next := !a.cmdPaletteState.Open.Peek()
		a.showCommandPalette = next
		a.cmdQuery = ""
		if next {
			a.cmdPaletteState.Query.Set("")
		}
		a.cmdPaletteState.Open.Set(next)
		return
	}
	a.showCommandPalette = !a.showCommandPalette
	a.cmdQuery = ""
}

func (a *App) buildNativeCommandItems() []command.Item {
	cfg := a.store.Settings()
	catState := "已关闭"
	if cfg.AutoCategorizeDownloads {
		catState = "已开启"
	}
	zipState := "已关闭"
	if cfg.AutoExtractZip {
		zipState = "已开启"
	}
	throttleState := fmt.Sprintf("全速（快捷限速档 %.1f MB/s）", cfg.QuickThrottleMB)
	if cfg.QuickThrottleActive {
		throttleState = fmt.Sprintf("限速中（%.1f MB/s）", cfg.QuickThrottleMB)
	}
	schedState := "已关闭"
	if cfg.ScheduleEnabled {
		schedState = fmt.Sprintf("每日 %02d:00 开始 / %02d:00 暂停", cfg.ScheduleStartHour, cfg.ScheduleEndHour)
	}
	clipDirectState := "已关闭"
	if cfg.AutoCaptureDirectLinks {
		clipDirectState = "已开启"
	}
	return []command.Item{
		{ID: "nav-0", Title: "跳转到：智能解析", Detail: "解析网盘、视频、GitHub 与直链", Keywords: "resolve parse jiexi 解析", Shortcut: command.Shortcut{Mods: realui.Ctrl, Key: realui.Key1}},
		{ID: "nav-1", Title: "跳转到：个人网盘", Detail: "浏览、搜索与管理 11 大网盘", Keywords: "drive cloud wangpan 网盘", Shortcut: command.Shortcut{Mods: realui.Ctrl, Key: realui.Key2}},
		{ID: "nav-2", Title: "跳转到：下载队列", Detail: "管理 TurboDL 多协议并发任务", Keywords: "download xiazai queue 下载", Shortcut: command.Shortcut{Mods: realui.Ctrl, Key: realui.Key3}},
		{ID: "nav-3", Title: "跳转到：设置与运维", Detail: "引擎、代理、主题、插件与日志", Keywords: "settings shezhi 设置", Shortcut: command.Shortcut{Mods: realui.Ctrl, Key: realui.Key4}},
		{ID: "new-dl", Title: "新建下载任务", Detail: "手动输入直链 / HLS / 磁力链接", Keywords: "new download 新建", Shortcut: command.Shortcut{Mods: realui.Ctrl, Key: realui.KeyN}},
		{ID: "pause-a", Title: "暂停全部下载任务", Detail: "暂停所有活跃任务", Keywords: "pause all 暂停"},
		{ID: "resume-a", Title: "继续全部下载任务", Detail: "恢复已暂停或失败任务", Keywords: "resume all 继续 恢复"},
		{ID: "open-dir", Title: "打开默认下载目录", Detail: cfg.DownloadDir, Keywords: "folder explorer 目录 文件夹"},
		{ID: "toggle-throttle", Title: "切换快捷限速", Detail: "当前：" + throttleState, Keywords: "throttle speed limit bandwidth 限速"},
		{ID: "prov-c", Title: "打开分网盘并发快捷调节", Detail: "按网盘独立调高/调低或关闭兜底", Keywords: "concurrency threads 并发 线程"},
		{ID: "sched-queue", Title: "定时下载队列与自动化", Detail: "当前：" + schedState, Keywords: "schedule timer queue automation 定时 自动化"},
		{ID: "toggle-cat", Title: "切换分类归档", Detail: "当前：" + catState, Keywords: "category categorize folder archive 归档"},
		{ID: "toggle-zip", Title: "切换自动解压 ZIP", Detail: "当前：" + zipState, Keywords: "zip extract unzip 解压"},
		{ID: "toggle-direct-clip", Title: "切换剪贴板捕获 HTTP 直链", Detail: "当前：" + clipDirectState, Keywords: "clipboard direct link 剪贴板"},
		{ID: "toggle-multisel", Title: "切换队列多选模式", Detail: "批量勾选暂停、继续或清理下载任务", Keywords: "multiselect batch select 多选 批量"},
		{ID: "th-sys", Title: "切换外观主题：跟随系统", Detail: "跟随 Windows 深浅色与 DWM 材质", Keywords: "theme system 跟随 系统 主题"},
		{ID: "th-lt", Title: "切换外观主题：浅色", Detail: "Astryx 浅色主题 + 浅色标题栏", Keywords: "theme light 浅色 亮色 主题"},
		{ID: "th-dk", Title: "切换外观主题：深色", Detail: "Astryx 深色主题 + 深色标题栏", Keywords: "theme dark 深色 暗色 夜间 主题"},
		{ID: "open-theme-studio", Title: "打开 YunUI 专业工作室", Detail: "定制 16 色语义令牌、圆角质感、工作台布局与跨端 v2 JSON", Keywords: "studio theme editor yunui color 工作室 主题编辑器 配色 皮肤"},
		{ID: "zoom-in", Title: "界面放大 +10%", Detail: "高清无损缩放原生界面", Keywords: "zoom in scale 放大 缩放", Shortcut: command.Shortcut{Mods: realui.Ctrl, Key: realui.KeyEqual}},
		{ID: "zoom-out", Title: "界面缩小 -10%", Detail: "高清无损缩放原生界面", Keywords: "zoom out scale 缩小 缩放", Shortcut: command.Shortcut{Mods: realui.Ctrl, Key: realui.KeyMinus}},
		{ID: "zoom-reset", Title: "重置界面缩放（100%）", Detail: "恢复默认 DPI 比例", Keywords: "zoom reset 100 重置 缩放", Shortcut: command.Shortcut{Mods: realui.Ctrl, Key: realui.Key0}},
		{ID: "diag-zip", Title: "导出诊断包", Detail: "生成脱敏系统信息、配置、任务摘要与最新 300 条日志 ZIP", Keywords: "diagnostics zip bundle export debug 诊断"},
		{ID: "logs", Title: "打开运行日志查看器", Detail: "查看、过滤并复制诊断日志", Keywords: "log debug 日志"},
		{ID: "webdav", Title: "打开 WebDAV 加密备份", Detail: "上传或恢复跨端配置与账号", Keywords: "webdav backup 备份"},
	}
}

func (a *App) runNativeCommand(id string, adjustZoom func(delta float32, reset bool)) {
	switch id {
	case "zoom-in":
		if adjustZoom != nil {
			adjustZoom(0.10, false)
		}
		return
	case "zoom-out":
		if adjustZoom != nil {
			adjustZoom(-0.10, false)
		}
		return
	case "zoom-reset":
		if adjustZoom != nil {
			adjustZoom(0, true)
		}
		return
	}

	a.mu.Lock()
	cfg := a.store.Settings()
	switch id {
	case "nav-0":
		a.currentTab = TabResolve
	case "nav-1":
		a.currentTab = TabDrive
	case "nav-2":
		a.currentTab = TabDownload
	case "nav-3":
		a.currentTab = TabSettings
	case "new-dl":
		a.showNewDownload = true
	case "diag-zip":
		a.startExportDiagnosticsBundleLocked()
	case "toggle-cat":
		_ = a.store.UpdateSettings(func(st *store.Settings) { st.AutoCategorizeDownloads = !st.AutoCategorizeDownloads })
		if a.store.Settings().AutoCategorizeDownloads {
			a.setToastLocked("已开启下载分类自动归档")
		} else {
			a.setToastLocked("已关闭下载分类自动归档")
		}
	case "toggle-throttle":
		a.toggleQuickThrottleLocked()
	case "sched-queue":
		a.showWave5Automation = true
	case "toggle-zip":
		_ = a.store.UpdateSettings(func(st *store.Settings) { st.AutoExtractZip = !st.AutoExtractZip })
		if a.store.Settings().AutoExtractZip {
			a.setToastLocked("已开启下载完成自动解压 ZIP")
		} else {
			a.setToastLocked("已关闭自动解压 ZIP")
		}
	case "toggle-direct-clip":
		_ = a.store.UpdateSettings(func(st *store.Settings) { st.AutoCaptureDirectLinks = !st.AutoCaptureDirectLinks })
		if a.store.Settings().AutoCaptureDirectLinks {
			a.setToastLocked("已开启剪贴板自动捕获普通 HTTP 直链")
		} else {
			a.setToastLocked("已关闭剪贴板捕获普通 HTTP 直链")
		}
	case "toggle-multisel":
		a.currentTab = TabDownload
		a.dlMultiSelect = !a.dlMultiSelect
	case "prov-c":
		a.showProviderConcurrency = true
	case "pause-a":
		a.pauseAllLocked()
	case "resume-a":
		a.resumeAllLocked()
	case "open-dir":
		_ = platform.OpenFolder(cfg.DownloadDir)
	case "logs":
		a.showLogViewer = true
	case "webdav":
		a.showWebDAV = true
	case "th-sys":
		_ = a.store.UpdateSettings(func(st *store.Settings) { st.ThemeMode = store.ThemeSystem })
		a.syncNativeThemeSourceLocked(store.ThemeSystem, false)
	case "th-lt":
		_ = a.store.UpdateSettings(func(st *store.Settings) { st.ThemeMode = store.ThemeLight })
		a.syncNativeThemeSourceLocked(store.ThemeLight, false)
	case "th-dk":
		_ = a.store.UpdateSettings(func(st *store.Settings) { st.ThemeMode = store.ThemeDark })
		a.syncNativeThemeSourceLocked(store.ThemeDark, false)
	case "open-theme-studio":
		a.openThemeStudioLocked()
	}
	a.mu.Unlock()
	a.invalidate()
}

// pushNativeToastSafe 将消息推入 mygo 1.0 原生 Toast 队列（线程安全；若尚未挂载则静默跳过，由旧 toastText 兜底）。
func (a *App) pushNativeToastSafe(title, desc, typ, actionLabel string, onAction func()) {
	ctrl := a.viewCtrl
	if ctrl == nil || !a.nativeToastMounted {
		return
	}
	ctrl.Post(func() {
		raw := ctrl.RawContext()
		if raw == nil {
			return
		}
		timeout := 4 * time.Second
		if actionLabel != "" {
			timeout = 7 * time.Second
		}
		raw.AddToast(realui.Toast{
			Title:       title,
			Description: desc,
			Type:        typ,
			Timeout:     timeout,
			Action:      actionLabel,
			OnAction:    onAction,
		})
	})
}

func (a *App) setToastActionLocked(msg, actionLabel string, onAction func()) {
	a.toastText = msg
	a.toastUntil = time.Now().Add(6 * time.Second)
	a.pushNativeToastSafe(msg, "", "", actionLabel, onAction)
}
