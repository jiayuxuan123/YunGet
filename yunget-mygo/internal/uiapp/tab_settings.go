package uiapp

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/diagnostics"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/provider"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

var pluginTestBusyMap = map[*App]bool{}

func (a *App) syncResolverNetworkLocked(cfg store.Settings) error {
	if a.resolver == nil {
		return nil
	}
	a.syncMirrorPrefixLocked(cfg)
	proxyStr := strings.TrimSpace(cfg.ProxyURL)
	var proxyFn func(*http.Request) (*url.URL, error)
	if proxyStr == "" {
		proxyFn = http.ProxyFromEnvironment
	} else {
		u, err := url.Parse(proxyStr)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return fmt.Errorf("代理地址格式无效，请使用 http:// 或 socks5://")
		}
		proxyFn = http.ProxyURL(u)
	}
	var tr *http.Transport
	if a.resolver.Client != nil {
		rawTr := diagnostics.UnwrapTransport(a.resolver.Client.Transport)
		if existing, ok := rawTr.(*http.Transport); ok && existing != nil {
			tr = existing.Clone()
		}
	}
	if tr == nil {
		if def, ok := http.DefaultTransport.(*http.Transport); ok && def != nil {
			tr = def.Clone()
		} else {
			tr = &http.Transport{}
		}
	}
	tr.Proxy = proxyFn
	if a.resolver.Client == nil {
		a.resolver.Client = &http.Client{Timeout: 18 * time.Second}
	}
	a.resolver.Client.Transport = a.wrapHTTPTransport(tr)
	return nil
}

func (a *App) runPluginTestAsyncLocked(loadFirst bool) {
	if pluginTestBusyMap[a] {
		return
	}
	id := strings.TrimSpace(a.pluginIDInput)
	if id == "" {
		id = "parser.custom"
	}
	script := a.pluginScriptInput
	testIn := a.pluginTestInput
	pluginTestBusyMap[a] = true
	a.pluginTestOutput = "正在沙盒中测试插件…"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var out string
		if loadFirst {
			if _, err := a.plugins.LoadScript(id, "editor:inline", script); err != nil {
				out = "加载失败：" + err.Error()
			}
		}
		if out == "" {
			items, name, err := a.plugins.Parse(ctx, testIn)
			if err != nil {
				out = "运行错误：" + err.Error()
			} else if len(items) == 0 {
				out = "插件已加载，未命中该测试链接"
			} else {
				out = fmt.Sprintf("命中「%s」→ %s (%s)", name, items[0].FileName, items[0].URL)
			}
		}
		a.mu.Lock()
		pluginTestBusyMap[a] = false
		a.pluginTestOutput = out
		a.mu.Unlock()
		a.invalidate()
	}()
}

// renderSettingsTab 1:1 复刻 DesktopSettingsTab.kt 全部 10 大分区（零删减）。
func (a *App) renderSettingsTab(c *ui.Context, p Palette, cfg store.Settings) {
	caps := a.capabilitiesMap()

	groups := []string{"下载与引擎", "网络与扩展", "外观与通知", "备份与迁移", "关于云取"}
	if a.desktopSettingsFilter == "" {
		a.desktopSettingsFilter = groups[0]
	}
	ui.Column(c).Fill().Padding(24, 28, 0, 28).Gap(16).Children(func() {
		ui.Text(c, "设置").FontSize(26).Bold().TextColor(p.OnSurface)
		a.renderSettingsSearchBar(c, p)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Wrap().Children(func() {
			var tabItems []SlidingTabItem
			for _, group := range groups {
				id := group
				tabItems = append(tabItems, SlidingTabItem{
					Key:    "settings-group-" + group,
					Label:  group,
					Active: a.desktopSettingsFilter == id,
					OnSelect: func() {
						a.desktopSettingsFilter = id
					},
				})
			}
			SlidingTabBar(c, p, settingsTabMatchKey{}, tabItems)
		})
		selected := a.desktopSettingsFilter
		desktopShowSettingHints = cfg.ShowSettingHints
		section := func(group, title, description string, body func()) {
			if selected == group {
				SettingsSection(c, p, title, description, body)
			}
		}
		a.driveSettingsGroupMotionLocked(c, selected)
		ui.Box(c.Key("settings-body-stage")).FillWidth().Grow(1).Clip().AttachMotion("settings-body").Children(func() {
			ui.Scroll(c.Key("set-scroll" + selected)).Fill().Children(func() {
				ui.Column(c).FillWidth().Padding(0, 0, 28, 0).Gap(22).Children(func() {
				// 1. 存储与文件
				section("下载与引擎", "存储与文件", "决定新任务的默认落盘目录以及目标文件重名时的处理策略。", func() {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						dlDirRow := ui.Column(c).FillWidth().Padding(8).Radius(10).Gap(8)
						a.highlightSettingBorder(dlDirRow, p, "dl_dir").Children(func() {
							ui.Text(c, "默认下载目录").FontSize(14).Bold().TextColor(p.OnSurface)
							ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
								ui.TextInput(c.Key("set-dldir-in"), &a.dlDirInput).Placeholder("下载目录路径").Grow(1)
								if OutlinedBtn(c.Key("set-dldir-pick"), p, "浏览选择…").Clicked() {
									go func() {
										paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
											Parent:      a.win,
											Title:       "选择默认下载目录",
											DefaultPath: cfg.DownloadDir,
											Directory:   true,
										})
										if err == nil && len(paths) > 0 && strings.TrimSpace(paths[0]) != "" {
											a.mu.Lock()
											a.dlDirInput = paths[0]
											_ = a.store.UpdateSettings(func(s *store.Settings) { s.DownloadDir = paths[0] })
											a.setToastLocked("默认下载目录已设为：" + paths[0])
											a.mu.Unlock()
											a.invalidate()
										}
									}()
								}
								if OutlinedBtn(c.Key("set-dldir-open"), p, "打开目录").Clicked() {
									_ = platform.OpenFolder(cfg.DownloadDir)
								}
								if PrimaryBtn(c.Key("set-dldir-save"), p, "保存目录").Padding(8, 14).Clicked() {
									d := strings.TrimSpace(a.dlDirInput)
									if d != "" {
										_ = a.store.UpdateSettings(func(s *store.Settings) { s.DownloadDir = d })
										a.setToastLocked("默认下载目录已更新")
									}
								}
							})
						})
					})
					HDivider(c, p)
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						ui.Text(c, "重名文件处理策略").FontSize(14).Bold().TextColor(p.OnSurface)
						SegmentedControl(c, p, []SegmentOption{
							{Key: "cp-auto", Label: "自动重命名", Selected: cfg.ConflictPolicy == store.ConflictAutoRename, OnSelect: func() {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConflictPolicy = store.ConflictAutoRename })
							}},
							{Key: "cp-keep", Label: "保留原文件并提示", Selected: cfg.ConflictPolicy == store.ConflictKeepExisting, OnSelect: func() {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConflictPolicy = store.ConflictKeepExisting })
							}},
							{Key: "cp-over", Label: "直接覆盖", Selected: cfg.ConflictPolicy == store.ConflictOverwrite, OnSelect: func() {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConflictPolicy = store.ConflictOverwrite })
							}},
						})
						desc := "目标文件已存在时自动生成新文件名（如 file (1).zip）"
						switch cfg.ConflictPolicy {
						case store.ConflictKeepExisting:
							desc = "不覆盖已有文件，保留下载缓存等待手动处理"
						case store.ConflictOverwrite:
							desc = "目标文件已存在时直接删除并覆盖旧文件"
						}
						ui.Text(c, desc).FontSize(12).TextColor(p.OnSurfaceVariant)
					})
				})

				// 2. TurboDL 下载引擎
				section("下载与引擎", "TurboDL 下载引擎", "协议策略、并发任务数、单任务分片线程数与全局限速。", func() {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						ui.Text(c, "HTTP 协议策略").FontSize(14).Bold().TextColor(p.OnSurface)
						httpOpts := []struct {
							val   int
							label string
						}{
							{0, "自动协商"},
							{1, "HTTP/1.1"},
							{2, "HTTP/2"},
							{3, "HTTP/3 (QUIC)"},
						}
						segs := make([]SegmentOption, 0, len(httpOpts))
						for _, o := range httpOpts {
							opt := o
							segs = append(segs, SegmentOption{
								Key:      fmt.Sprintf("hp-%d", opt.val),
								Label:    opt.label,
								Selected: cfg.HTTPPolicy == opt.val,
								OnSelect: func() {
									_ = a.store.UpdateSettings(func(s *store.Settings) { s.HTTPPolicy = opt.val })
								},
							})
						}
						SegmentedControl(c, p, segs)
					})
					HDivider(c, p)
					StepperRow(c, p, "st-maxtasks", "最大同时下载任务数", "超过上限的新任务将自动排队等待（即时生效）", cfg.MaxConcurrentTasks, 1, 8, 1, "个", func(v int) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.MaxConcurrentTasks = v })
						_ = a.engine.SetMaxActiveTasks(uint32(v))
						a.setToastLocked(fmt.Sprintf("最大同时下载任务数已实时调整为 %d", v))
					})
					step := 2
					if cfg.GlobalThreads >= 16 {
						step = 4
					}
					threadsWrap := ui.Column(c).FillWidth().Padding(4).Radius(10).Gap(8)
					a.highlightSettingBorder(threadsWrap, p, "threads").Children(func() {
						StepperRow(c, p, "st-conns", "单任务并发连接数", "HTTP 分片上限取决于服务器的 Range 支持和实际传输情况", cfg.GlobalThreads, 1, policy.MaxDownloadThreads, step, "线程", func(v int) {
							_ = a.store.UpdateSettings(func(s *store.Settings) { s.GlobalThreads = v })
						})
					})
					threadPresets := []int{16, 32, 64, 128, 256, 512}
					threadSegs := make([]SegmentOption, 0, len(threadPresets))
					for _, n := range threadPresets {
						v := n
						threadSegs = append(threadSegs, SegmentOption{
							Key:      fmt.Sprintf("th-%d", v),
							Label:    fmt.Sprintf("%d 线程", v),
							Selected: cfg.GlobalThreads == v,
							OnSelect: func() {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.GlobalThreads = v })
							},
						})
					}
					SegmentedControl(c, p, threadSegs)
					HDivider(c, p)
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "分网盘安全并发与快捷调节").FontSize(14).Bold().TextColor(p.OnSurface)
							sub := fmt.Sprintf("默认开启（百度 4 / 迅雷 8 / UC·115 16 / 123·139·夸克等 32；已自定义 %d 项），可随时调高或关闭", len(cfg.ProviderThreadOverrides))
							if !cfg.ProviderSafeCapEnabled {
								sub = fmt.Sprintf("已关闭默认兜底：未单独设置的网盘全部跟随全局 %d 线程", cfg.GlobalThreads)
							}
							ui.Text(c, sub).FontSize(12).TextColor(p.OnSurfaceVariant)
						})
						if OutlinedBtn(c.Key("set-prov-quick"), p, "快捷调节").Clicked() {
							a.showProviderConcurrency = true
						}
					})
					HDivider(c, p)
					speedWrap := ui.Column(c).FillWidth().Padding(4).Radius(10).Gap(8)
					a.highlightSettingBorder(speedWrap, p, "speed_limit").Children(func() {
						ui.Text(c, "全局下载限速").FontSize(14).Bold().TextColor(p.OnSurface)
						ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
							ui.TextInput(c.Key("set-spdlmt"), &a.speedLimitInput).Placeholder("输入限速值（MB/s，留空或 0 表示不限速）").Grow(1)
							if PrimaryBtn(c.Key("set-spdlmt-apply"), p, "应用").Padding(8, 14).Clicked() {
								v, _ := strconv.ParseFloat(strings.TrimSpace(a.speedLimitInput), 64)
								if v < 0 {
									v = 0
								}
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.SpeedLimitMBPerSec = v })
								_ = a.engine.SetSpeedLimit(uint64(v * 1024 * 1024))
								if v <= 0 {
									a.setToastLocked("已取消全局限速")
								} else {
									a.setToastLocked(fmt.Sprintf("全局限速已设为 %.1f MB/s", v))
								}
							}
						})
					})
					HDivider(c, p)
					prewarmOn := cfg.PrewarmConnections
					if ToggleRow(c, p, "set-prewarm", "连接预热", "下载前异步预解析目标域名，缩短起步等待时间（默认开启）", &prewarmOn) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.PrewarmConnections = prewarmOn })
					}
					HDivider(c, p)
					slowStartOn := cfg.SlowStartEnabled
					if ToggleRow(c, p, "set-slowstart", "慢启动", "独立于吞吐自适应：关闭（推荐）立即按设定线程起跑；开启后从少量连接平滑爬升至目标线程并保持，不会因波动回落", &slowStartOn) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.SlowStartEnabled = slowStartOn })
					}
					HDivider(c, p)
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "引擎高级参数（与安卓端对齐）").FontSize(14).Bold().TextColor(p.OnSurface)
							ui.Text(c, "动态分片、收尾托管、吞吐自适应、分片大小上限、单主机上限、重试与超时、UA 与 TLS 校验").FontSize(12).TextColor(p.OnSurfaceVariant)
						})
						advLbl := "展开调参"
						if a.showEngineAdvanced {
							advLbl = "收起"
						}
						if OutlinedBtn(c.Key("set-adv-toggle"), p, advLbl).Clicked() {
							a.showEngineAdvanced = !a.showEngineAdvanced
						}
					})
					if a.showEngineAdvanced {
						ui.Column(c).FillWidth().Padding(14).Radius(10).Background(p.SurfaceContainer).Gap(10).Children(func() {
							ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
								ui.Text(c, "默认值 = 推荐值，修改对新任务及续传立即生效。").FontSize(12).TextColor(p.OnSurfaceVariant).Grow(1)
								if OutlinedBtn(c.Key("set-adv-reset"), p, "全部恢复默认").Clicked() {
									_ = a.store.UpdateSettings(func(s *store.Settings) {
										s.PrewarmConnections = true
										s.SlowStartEnabled = false
										s.DynamicSplit = true
										s.TailStealing = true
										s.AdaptiveThroughput = false
										s.BlockSizeMB = 16
										s.MaxConnectionsPerHost = 0
										s.AutoRetryFailed = true
										s.RetryCount = 3
										s.ConnectTimeoutSec = 15
										s.ReadTimeoutSec = 30
										s.TrustWeakValidator = false
										s.IgnoreSSLCert = false
										s.CustomUserAgent = ""
									})
									a.customUAInput = ""
									a.setToastLocked("引擎高级参数已全部恢复默认")
								}
							})
							HDivider(c, p)
							dynOn := cfg.DynamicSplit
							if ToggleRow(c, p, "set-dynsplit", "动态分片", "根据实时连接速度与 RTT 动态调整分片大小；关闭后严格按下方「单块大小上限」固定切分", &dynOn) {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.DynamicSplit = dynOn })
							}
							HDivider(c, p)
							tailOn := cfg.TailStealing
							if ToggleRow(c, p, "set-tail", "收尾托管（慢连接接管）", "发现单条连接明显掉速或收尾拖尾时，自动把剩余尾部切给空闲连接协助完成（默认开启）", &tailOn) {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.TailStealing = tailOn })
							}
							HDivider(c, p)
							adapOn := cfg.AdaptiveThroughput
							if ToggleRow(c, p, "set-adaptive", "吞吐自适应", "独立于慢启动：按实测总吞吐与磁盘写入压力持续增减并发（网盘单连接限速场景建议关闭）", &adapOn) {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.AdaptiveThroughput = adapOn })
								if adapOn {
									a.setToastLocked("已开启吞吐自适应（网盘单连接限速场景建议保持关闭）")
								}
							}
							HDivider(c, p)
							blockMB := cfg.BlockSizeMB
							if blockMB < 1 || blockMB > 64 {
								blockMB = 16
							}
							StepperRow(c, p, "set-blockmb", "单块大小上限", "单次 Range 请求分片上限（1–64 MB，默认 16 MB）；开启或关闭动态分片时均严格遵守此上限", blockMB, 1, 64, 1, "MB", func(v int) {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.BlockSizeMB = v })
							})
							ui.Row(c).Gap(8).Wrap().Children(func() {
								for _, mb := range []int{4, 8, 16, 32, 64} {
									val := mb
									if FilterChip(c.Key(fmt.Sprintf("blk-%d", val)), p, fmt.Sprintf("%d MB", val), blockMB == val).Clicked() {
										_ = a.store.UpdateSettings(func(s *store.Settings) { s.BlockSizeMB = val })
									}
								}
							})
							HDivider(c, p)
							hostStep := 4
							if cfg.MaxConnectionsPerHost >= 64 {
								hostStep = 16
							}
							hostSub := "0 表示不额外限制，跟随单任务线程数；仅在对抗按并发封禁的 CDN 时调小"
							if cfg.MaxConnectionsPerHost > 0 {
								hostSub = fmt.Sprintf("当前限制同一主机最多 %d 条并发连接（设为 0 恢复不限）", cfg.MaxConnectionsPerHost)
							}
							StepperRow(c, p, "set-hostcap", "单主机连接上限", hostSub, cfg.MaxConnectionsPerHost, 0, policy.MaxDownloadThreads, hostStep, "连接", func(v int) {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.MaxConnectionsPerHost = v })
							})
							HDivider(c, p)
							retryOn := cfg.AutoRetryFailed
							if ToggleRow(c, p, "set-autoretry", "失败自动重试", "网络波动或连接被对端断开时自动按退避重试保留的断点（默认开启）", &retryOn) {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.AutoRetryFailed = retryOn })
							}
							if cfg.AutoRetryFailed {
								retryCnt := cfg.RetryCount
								if retryCnt < 1 {
									retryCnt = 3
								}
								StepperRow(c, p, "set-retrycnt", "单分片最大重试次数", "连续失败达到上限后暂停任务并保留已下载字节（默认 3 次）", retryCnt, 1, 50, 1, "次", func(v int) {
									_ = a.store.UpdateSettings(func(s *store.Settings) { s.RetryCount = v })
								})
							}
							HDivider(c, p)
							connSec := cfg.ConnectTimeoutSec
							if connSec < 1 {
								connSec = 15
							}
							StepperRow(c, p, "set-connto", "连接超时", "建立 TCP/TLS 连接最长等待时间（默认 15 秒）", connSec, 1, 120, 1, "秒", func(v int) {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConnectTimeoutSec = v })
							})
							readSec := cfg.ReadTimeoutSec
							if readSec < 5 {
								readSec = 30
							}
							StepperRow(c, p, "set-readto", "读超时", "建立连接后持续无数据时的兜底断开阈值（默认 30 秒）", readSec, 5, 600, 5, "秒", func(v int) {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.ReadTimeoutSec = v })
							})
							HDivider(c, p)
							weakOn := cfg.TrustWeakValidator
							if ToggleRow(c, p, "set-weakval", "弱校验器续传", "服务器未返回 ETag 时仍允许复用旧缓存继续下载（默认关闭，以防源文件变更导致静默损坏）", &weakOn) {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.TrustWeakValidator = weakOn })
							}
							HDivider(c, p)
							sslOff := cfg.IgnoreSSLCert
							if ToggleRow(c, p, "set-ignoressl", "忽略 TLS 证书校验（仅抓包/内网调试）", "跳过 HTTPS 证书链与主机名校验，存在中间人风险，日常使用请保持关闭", &sslOff) {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.IgnoreSSLCert = sslOff })
							}
							HDivider(c, p)
							ui.Column(c).FillWidth().Gap(4).Children(func() {
								ui.Text(c, "自定义默认 User-Agent").FontSize(14).Bold().TextColor(p.OnSurface)
								ui.Text(c, "留空使用引擎默认 UA；仅对未指定专用 UA 的普通直链生效，不会覆盖夸克/百度等网盘必需的 UA").FontSize(12).TextColor(p.OnSurfaceVariant)
								ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
									saveUA := func() {
										ua := strings.TrimSpace(a.customUAInput)
										_ = a.store.UpdateSettings(func(s *store.Settings) { s.CustomUserAgent = ua })
										if ua == "" {
											a.setToastLocked("已恢复引擎默认 User-Agent")
										} else {
											a.setToastLocked("自定义默认 User-Agent 已保存")
										}
									}
									if ui.TextInput(c.Key("set-custom-ua"), &a.customUAInput).Placeholder("留空使用引擎默认 UA").Grow(1).Submitted() {
										saveUA()
									}
									if TonalButton(c.Key("set-custom-ua-save"), p, "保存").Clicked() {
										saveUA()
									}
								})
							})
						})
					}
				})

				// 2.5 下载引擎切换与外部引擎管理
				section("下载与引擎", "下载引擎", "切换内置与外部下载引擎，查看在线状态并配置自动回切。", func() {
					engWrap := ui.Column(c).FillWidth().Padding(4).Radius(10).Gap(10)
					a.highlightSettingBorder(engWrap, p, "engine_switch").Children(func() {
						a.renderDownloadEnginesCard(c, p, cfg)
					})
				})

				// 3. 网络、代理与镜像加速（含 SFTP）
				section("网络与扩展", "网络、代理与镜像加速", "代理同时作用于网盘解析接口与 TurboDL 下载内核；GitHub 镜像仅用于 GitHub 源码与 Release 下载。", func() {
					saveProxy := func() {
						px := strings.TrimSpace(a.proxyInput)
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.ProxyURL = px })
						if err := a.syncResolverNetworkLocked(a.store.Settings()); err != nil {
							a.setToastLocked("代理已保存，但" + err.Error())
						} else if px == "" {
							a.setToastLocked("已清除代理设置，解析器与下载任务立即生效")
						} else {
							a.setToastLocked("代理设置已同步到解析器并立即生效")
						}
					}
					saveDoH := func() {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.DoHURL = strings.TrimSpace(a.dohInput) })
						_ = a.syncResolverNetworkLocked(a.store.Settings())
						a.setToastLocked("DoH 设置已保存并同步网络配置")
					}
					saveMirror := func() {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.GitHubMirrorPrefix = strings.TrimSpace(a.mirrorInput) })
						_ = a.syncResolverNetworkLocked(a.store.Settings())
						a.setToastLocked("GitHub 镜像前缀已保存并立即生效")
					}
					proxyWrap := ui.Row(c).FillWidth().Padding(4).Radius(10).Gap(10).AlignItems(ui.Center)
					a.highlightSettingBorder(proxyWrap, p, "proxy").Children(func() {
						if ui.TextInput(c.Key("set-proxy"), &a.proxyInput).Placeholder("网络代理（例如 http://127.0.0.1:7897 或 socks5://127.0.0.1:7891）").Grow(1).Submitted() {
							saveProxy()
						}
						if TonalButton(c.Key("set-proxy-save"), p, "保存").Clicked() {
							saveProxy()
						}
					})
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						if ui.TextInput(c.Key("set-doh"), &a.dohInput).Placeholder("DoH 地址（可选，例如 https://dns.alidns.com/dns-query）").Grow(1).Submitted() {
							saveDoH()
						}
						if TonalButton(c.Key("set-doh-save"), p, "保存").Clicked() {
							saveDoH()
						}
					})
					mirrorWrap := ui.Row(c).FillWidth().Padding(4).Radius(10).Gap(10).AlignItems(ui.Center)
					a.highlightSettingBorder(mirrorWrap, p, "github_mirror").Children(func() {
						if ui.TextInput(c.Key("set-mirror"), &a.mirrorInput).Placeholder("GitHub 下载镜像前缀（可选，例如 https://ghfast.top/）").Grow(1).Submitted() {
							saveMirror()
						}
						if TonalButton(c.Key("set-mirror-save"), p, "保存").Clicked() {
							saveMirror()
						}
					})
					ui.Row(c).Gap(8).Wrap().Children(func() {
						if OutlinedBtn(c.Key("set-ghfast"), p, "填入 ghfast.top").Clicked() {
							a.mirrorInput = "https://ghfast.top/"
							_ = a.store.UpdateSettings(func(s *store.Settings) { s.GitHubMirrorPrefix = a.mirrorInput })
							_ = a.syncResolverNetworkLocked(a.store.Settings())
							a.setToastLocked("已启用镜像 https://ghfast.top/")
						}
						if cfg.GitHubMirrorPrefix != "" {
							if OutlinedBtn(c.Key("set-ghdirect"), p, "恢复直连").Clicked() {
								a.mirrorInput = ""
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.GitHubMirrorPrefix = "" })
								_ = a.syncResolverNetworkLocked(a.store.Settings())
								a.setToastLocked("已清除 GitHub 镜像前缀")
							}
						}
					})
					HDivider(c, p)
					ui.Text(c, "SFTP 凭据与主机校验").FontSize(14).Bold().TextColor(p.OnSurface)
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						ui.TextInput(c.Key("sftp-u"), &a.sftpUserInput).Placeholder("SFTP 用户名").Grow(1)
						ui.TextInput(c.Key("sftp-p"), &a.sftpPassInput).Password().Placeholder("SFTP 密码（可选）").Grow(1)
					})
					ui.TextInput(c.Key("sftp-kh"), &a.sftpKnownInput).Placeholder("known_hosts 文件路径（主机校验）").FillWidth()
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						ui.TextInput(c.Key("sftp-pub"), &a.sftpPubInput).Placeholder("SSH 公钥路径（可选）").Grow(1)
						ui.TextInput(c.Key("sftp-priv"), &a.sftpPrivInput).Placeholder("SSH 私钥路径（可选）").Grow(1)
					})
					ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
						if TonalButton(c.Key("sftp-save"), p, "保存 SFTP 配置").Clicked() {
							_ = a.store.UpdateSettings(func(s *store.Settings) {
								s.SFTPUsername = strings.TrimSpace(a.sftpUserInput)
								s.SFTPPassword = a.sftpPassInput
								s.SFTPKnownHosts = strings.TrimSpace(a.sftpKnownInput)
								s.SFTPPublicKey = strings.TrimSpace(a.sftpPubInput)
								s.SFTPPrivateKey = strings.TrimSpace(a.sftpPrivInput)
							})
							a.setToastLocked("SFTP 配置已保存")
						}
					})
				})

				// 4. 外观与主题
				section("外观与通知", "外观与主题", "支持浅色/深色主题、现代/经典风格与 Windows 11 液态玻璃质感。", func() {
					activeStyle := ResolveYunUIStyleTokens(cfg)
					skinName := FindYunUIThemePreset(cfg.YunUIThemeID).Name
					if cfg.YunUIThemeID == YunUICustomThemeID {
						skinName = "自定义主题"
					}
					studioBanner := ui.Row(c).FillWidth().Padding(12, 14).Gap(12).Radius(p.EffStyle().ButtonRadius).Background(p.PrimaryContainer).AlignItems(ui.Center).Wrap()
					studioBanner.Children(func() {
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, "YunUI 专业工作室").FontSize(p.ScaledFont(15)).Bold().TextColor(p.OnPrimaryContainer)
								DesktopPillColors(c, "Spec v2", p.Primary, p.OnPrimary)
							})
							ui.Textf(c, "当前：%s · 圆角 %.0f/%.0f · %s卡片 · %s导航 · %s进度",
								skinName, activeStyle.CardRadius, activeStyle.ButtonRadius,
								yunuiCardStyleLabel(activeStyle.CardStyle),
								yunuiNavStyleLabel(activeStyle.NavStyle),
								yunuiProgressStyleLabel(activeStyle.ProgressStyle),
							).FontSize(12).TextColor(p.OnPrimaryContainer)
						})
						if PrimaryBtn(c.Key("btn-open-theme-studio"), p, "打开 YunUI 专业工作室").Clicked() {
							a.openThemeStudioLocked()
						}
					})
					HDivider(c, p)
					themeWrap := ui.Row(c).FillWidth().Padding(4).Radius(10).Gap(10).AlignItems(ui.Center).Wrap()
					a.highlightSettingBorder(themeWrap, p, "theme").Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "主题模式").FontSize(14).Bold().TextColor(p.OnSurface)
							if cfg.ShowSettingHints {
								ui.Text(c, "支持跟随系统或手动切换浅色 / 深色主题").FontSize(12).TextColor(p.OnSurfaceVariant)
							}
						})
						SegmentedControl(c, p, []SegmentOption{
							{Key: "tm-sys", Label: "跟随系统", Selected: cfg.ThemeMode == store.ThemeSystem, OnSelect: func() {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.ThemeMode = store.ThemeSystem })
								a.syncNativeThemeSourceLocked(store.ThemeSystem, false)
							}},
							{Key: "tm-lt", Label: "浅色", Selected: cfg.ThemeMode == store.ThemeLight, OnSelect: func() {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.ThemeMode = store.ThemeLight })
								a.syncNativeThemeSourceLocked(store.ThemeLight, false)
							}},
							{Key: "tm-dk", Label: "深色", Selected: cfg.ThemeMode == store.ThemeDark, OnSelect: func() {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.ThemeMode = store.ThemeDark })
								a.syncNativeThemeSourceLocked(store.ThemeDark, false)
							}},
						})
					})
					HDivider(c, p)
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "界面风格").FontSize(14).Bold().TextColor(p.OnSurface)
							if cfg.ShowSettingHints {
								ui.Text(c, "现代风格采用 YunUI 0.7.0 多皮肤与自定义主题体系，经典风格采用原版高亮蓝 + 深色纯黑 OLED 色板").FontSize(12).TextColor(p.OnSurfaceVariant)
							}
						})
						SegmentedControl(c, p, []SegmentOption{
							{Key: "st-mod", Label: "现代风格", Selected: cfg.UIStyle != "classic", OnSelect: func() {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.UIStyle = "modern" })
							}},
							{Key: "st-cls", Label: "经典风格", Selected: cfg.UIStyle == "classic", OnSelect: func() {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.UIStyle = "classic" })
							}},
						})
					})
					if cfg.UIStyle != "classic" {
						HDivider(c, p)
						if startupOptionalFeaturesDisabled {
							ui.Text(c, "启动抢修候选：节日装扮暂时隔离，原设置未改。").FontSize(12).TextColor(p.OnSurfaceVariant)
						} else {
							enabled := !cfg.SeasonalSkinDisabled && !a.seasonalOptOut
							if ToggleRow(c, p, "cfg-seasonal-skin", "启用节日装扮", "在节日期间自动切换主题", &enabled) {
								a.setSeasonalEnabledLocked(enabled)
							}
						}
					}
					HDivider(c, p)
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "主题强调色").FontSize(14).Bold().TextColor(p.OnSurface)
							if cfg.ShowSettingHints {
								ui.Text(c, "与移动端共用主题配色种子，切换后即时刷新界面").FontSize(12).TextColor(p.OnSurfaceVariant)
							}
						})
						curColor := cfg.ThemeColor
						colorOpts := []struct{ key, label string }{
							{"", "跟随皮肤"},
							{"blue", "蓝"},
							{"teal", "青"},
							{"green", "绿"},
							{"purple", "紫"},
							{"orange", "橙"},
							{"red", "红"},
						}
						colorSegs := make([]SegmentOption, 0, len(colorOpts))
						for _, opt := range colorOpts {
							cOpt := opt
							segKey := "tc-" + cOpt.key
							if cOpt.key == "" {
								segKey = "tc-skin"
							}
							colorSegs = append(colorSegs, SegmentOption{
								Key:      segKey,
								Label:    cOpt.label,
								Selected: curColor == cOpt.key,
								OnSelect: func() {
									_ = a.store.UpdateSettings(func(s *store.Settings) { s.ThemeColor = cOpt.key })
									a.setToastLocked("已切换主题强调色：" + cOpt.label)
								},
							})
						}
						SegmentedControl(c, p, colorSegs)
					})
					HDivider(c, p)
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "YunUI 皮肤").FontSize(14).Bold().TextColor(p.OnSurface)
						})
						curSkin := cfg.YunUIThemeID
						if curSkin == "" {
							curSkin = YunUIDefaultThemeID
						}
						skinSegs := make([]SegmentOption, 0, len(YunUIThemePresets)+1)
						for _, preset := range YunUIThemePresets {
							pr := preset
							skinSegs = append(skinSegs, SegmentOption{
								Key:      "yunui-skin-" + pr.ID,
								Label:    pr.Name,
								Selected: curSkin == pr.ID,
								OnSelect: func() {
									_ = a.store.UpdateSettings(func(s *store.Settings) {
										s.UIStyle = "modern"
										s.YunUIThemeID = pr.ID
										s.ThemeColor = ""
									})
									a.setToastLocked("已切换 YunUI 皮肤：" + pr.Name)
								},
							})
						}
						if strings.TrimSpace(cfg.CustomYunUIThemeJSON) != "" {
							skinSegs = append(skinSegs, SegmentOption{
								Key:      "yunui-skin-custom",
								Label:    "自定义 JSON",
								Selected: curSkin == YunUICustomThemeID,
								OnSelect: func() {
									_ = a.store.UpdateSettings(func(s *store.Settings) {
										s.UIStyle = "modern"
										s.YunUIThemeID = YunUICustomThemeID
										s.ThemeColor = ""
									})
									a.setToastLocked("已启用自定义 YunUI 主题 JSON")
								},
							})
						}
						SegmentedControl(c, p, skinSegs)
					})
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
						ui.TextInput(c.Key("set-yunui-json"), &a.customYunUIJSONInput).
							Placeholder("粘贴 YunUI Studio 或移动端导出的主题 JSON（支持 palettes.light / dark）").
							Grow(1)
						if OutlinedBtn(c.Key("btn-yunui-paste"), p, "粘贴").Clicked() {
							txt := strings.TrimSpace(mygo.Clipboard.ReadText())
							if txt != "" {
								a.customYunUIJSONInput = txt
							} else {
								a.setToastLocked("剪贴板为空")
							}
						}
						if TonalButton(c.Key("btn-yunui-apply"), p, "校验并应用 JSON").Clicked() {
							preset, err := ParseCustomYunUIThemeJSON(a.customYunUIJSONInput)
							if err != nil {
								a.setToastLocked("YunUI 主题 JSON 无效：" + err.Error())
							} else {
								a.applyParsedYunUIThemeLocked(preset, strings.TrimSpace(a.customYunUIJSONInput))
								a.setToastLocked("已应用自定义 YunUI 主题：" + preset.Name)
							}
						}
						if OutlinedBtn(c.Key("btn-yunui-export"), p, "导出 v2 JSON").Clicked() {
							exported := ExportYunUIThemeV2FromSettings(cfg)
							mygo.Clipboard.WriteText(exported)
							a.setToastLocked("已复制 YunUI Spec v2 主题 JSON（与 Android 端 100% 互通）")
						}
					})
					HDivider(c, p)
					showHints := cfg.ShowSettingHints
					if ToggleRow(c, p, "set-show-hints", "显示设置说明", "在设置项下方显示详细说明小字（默认关闭）", &showHints) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.ShowSettingHints = showHints })
					}
					HDivider(c, p)
					glassOn := cfg.LiquidGlassEnabled
					if ToggleRow(c, p, "set-glass", "液态玻璃质感（Windows 11 原生 Acrylic + 悬浮透镜玻璃）", "仅作用于窗口亚克力底板与侧边栏半透明层，不覆盖正文与提示浮条（即时生效）", &glassOn) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.LiquidGlassEnabled = glassOn })
						if a.win != nil {
							a.win.SetVibrancy(vibrancyFor(a.store.Settings()))
						}
					}
				})

				// 5. 账号与凭证（支持动态网盘插件 + 视频/GitHub，点击打开多账号管理弹窗）
				section("网络与扩展", "账号与凭证", "点击任意平台卡片以登录、管理多账号、导入 Cookie / Token 或退出登录。", func() {
					driveEntries := a.availableDriveEntriesLocked()
					ui.Textf(c, "网盘账号（%d 项）", len(driveEntries)).FontSize(12).Bold().TextColor(p.OnSurfaceVariant)
					if len(driveEntries) == 0 && provider.PureHostBuild {
						ui.Text(c, "纯净宿主模式：安装网盘插件或导入官方整合包后将在此显示对应网盘账号入口。").FontSize(12).TextColor(p.OnSurfaceVariant)
					} else {
						ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
							for _, ent := range driveEntries {
								k := a.findDriveKindOrPluginLocked(ent.ID)
								a.renderAccountGridCard(c, p, k)
							}
						})
					}
					HDivider(c, p)
					ui.Text(c, "视频解析与 GitHub 凭证").FontSize(12).Bold().TextColor(p.OnSurfaceVariant)
					ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
						for _, k := range AllDriveKinds {
							kind := k
							if !kind.IsVideoPlatform && kind.Key != "github" {
								continue
							}
							a.renderAccountGridCard(c, p, kind)
						}
					})
				})

				// 6. 桌面体验与通知
				section("外观与通知", "桌面体验与通知", "控制系统托盘常驻、下载完成通知、剪贴板自动识别、防休眠与下载后自动关机。", func() {
					trayOn := cfg.MinimizeToTray
					if ToggleRow(c, p, "set-tray", "关闭窗口时最小化到系统托盘", "在后台继续运行下载任务", &trayOn) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.MinimizeToTray = trayOn })
					}
					HDivider(c, p)
					notifOn := cfg.SystemNotifications
					if ToggleRow(c, p, "set-notif", "下载完成 / 失败系统通知", "任务完成或发生错误时弹出系统通知", &notifOn) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.SystemNotifications = notifOn })
					}
					HDivider(c, p)
					clipOn := cfg.ClipboardMonitor
					if ToggleRow(c, p, "set-clip", "剪贴板自动监听", "复制网盘分享、视频链接、GitHub 或磁力链接时弹出顶部快捷解析提示", &clipOn) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.ClipboardMonitor = clipOn })
					}
					HDivider(c, p)
					sleepOn := cfg.PreventSleepWhileDL
					if ToggleRow(c, p, "set-sleep", "下载时阻止系统休眠", "挂机下载大文件时防止 Windows 进入睡眠中断网络（不影响屏幕熄屏）", &sleepOn) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.PreventSleepWhileDL = sleepOn })
					}
					HDivider(c, p)
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						ui.Text(c, "全部任务完成后动作").FontSize(14).Bold().TextColor(p.OnSurface)
						postOpts := []struct {
							act   store.PostDownloadAction
							label string
						}{
							{store.PostActionNone, "无操作"},
							{store.PostActionOpenFolder, "打开下载目录"},
							{store.PostActionSleep, "系统睡眠"},
							{store.PostActionHibernate, "休眠"},
							{store.PostActionShutdownPC, "60 秒后自动关机"},
							{store.PostActionQuit, "退出应用"},
						}
						postSegs := make([]SegmentOption, 0, len(postOpts))
						for _, pa := range postOpts {
							item := pa
							postSegs = append(postSegs, SegmentOption{
								Key:      "pa-" + string(item.act),
								Label:    item.label,
								Selected: cfg.PostDownloadAction == item.act,
								OnSelect: func() {
									_ = a.store.UpdateSettings(func(s *store.Settings) { s.PostDownloadAction = item.act })
								},
							})
						}
						SegmentedControl(c, p, postSegs)
					})
				})

				// 7. 浏览器扩展接管与手机局域网推送
				section("网络与扩展", "浏览器扩展接管与手机局域网推送", "配合「云取链接助手」浏览器扩展一键发送网页链接，或让手机端云取把大文件推送到电脑满速下载。", func() {
					relayOn := cfg.RelayEnabled
					if ToggleRow(c, p, "set-relay", "启用本地链接接收服务", fmt.Sprintf("监听 127.0.0.1:%d，接收本机浏览器「云取链接助手」扩展发来的链接", cfg.RelayPort), &relayOn) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.RelayEnabled = relayOn })
						a.syncRelayServer(a.store.Settings())
					}
					if cfg.RelayEnabled {
						HDivider(c, p)
						ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
							ui.TextInput(c.Key("set-rport"), &a.relayPortInput).Placeholder("监听端口").Width(150)
							if TonalButton(c.Key("set-rport-save"), p, "保存端口").Clicked() {
								port, err := strconv.Atoi(strings.TrimSpace(a.relayPortInput))
								if err != nil || port < 1024 || port > 65535 {
									a.setToastLocked("端口需在 1024–65535 之间")
								} else {
									_ = a.store.UpdateSettings(func(s *store.Settings) { s.RelayPort = port })
									a.syncRelayServer(a.store.Settings())
									a.setToastLocked(fmt.Sprintf("接收端口已更新为 %d", port))
								}
							}
						})
						HDivider(c, p)
						lanOn := cfg.RelayAllowLan
						if ToggleRow(c, p, "set-rlan", "允许局域网手机推送（需配对令牌）", "开启后手机端云取可把分享链接或直链推送到本机解析/下载", &lanOn) {
							_ = a.store.UpdateSettings(func(s *store.Settings) { s.RelayAllowLan = lanOn })
							a.syncRelayServer(a.store.Settings())
						}
						if cfg.RelayAllowLan {
							ips := platform.LocalLanAddresses()
							host := "127.0.0.1"
							if len(ips) > 0 {
								host = ips[0]
							}
							lanPort := cfg.RelayPort + 1
							if a.relaySrv != nil && a.relaySrv.LANPort() > 0 {
								lanPort = a.relaySrv.LANPort()
							}
							endpoint := fmt.Sprintf("https://%s:%d", host, lanPort)
							ui.Text(c, "手机端局域网加密地址（TLS 1.2+）："+endpoint).FontSize(12).TextColor(p.OnSurface)
							if a.relaySrv != nil {
								if fp := a.relaySrv.CertFingerprint(); fp != "" {
									shortFP := fp
									if len(shortFP) > 28 {
										shortFP = shortFP[:28] + "…"
									}
									ui.Text(c, "证书 SHA-256 指纹："+shortFP).FontSize(11).TextColor(p.OnSurfaceVariant)
								}
							}
							ui.Row(c).Gap(8).Wrap().Children(func() {
								if OutlinedBtn(c.Key("lan-cp-ep"), p, "复制加密地址").Clicked() {
									mygo.Clipboard.WriteText(endpoint)
									a.setToastLocked("已复制局域网 TLS 加密地址")
								}
								if OutlinedBtn(c.Key("lan-cp-tk"), p, "复制旧版令牌").Clicked() {
									mygo.Clipboard.WriteText(cfg.RelayToken)
									a.setToastLocked("已复制令牌（推荐使用下方 6 位配对码进行固定指纹 TLS 配对）")
								}
							})
						}
					}
					HDivider(c, p)
					a.renderDevicePairingCard(c, p)
				})

				// 8. JS 插件沙箱与插件市场（紧凑摘要卡，完整列表/搜索/分类/制作/整合包统一在「插件与模组」窗口管理）
				section("网络与扩展", "插件与模组管理", "统一管理网盘插件、解析器、策略层、油猴脚本、整合包制作与导入，支持国内镜像源与本地 Ed25519 验签。", func() {
					plDisabled := a.isPluginMarketDisabledLocked()
					if plDisabled {
						ui.Text(c, "当前版本处于安全受限状态，插件市场与扩展入口已暂不可用；核心下载、已有网盘与配置导出保持正常。").FontSize(12).TextColor(p.Error)
					}
					loaded := a.plugins.List()
					cpCount := len(a.plugins.CloudProviders())
					panelCount := len(a.plugins.UiPanels(""))
					safeOn := a.modMgr != nil && a.modMgr.SafeMode()
					ui.Row(c).FillWidth().Padding(10, 12).Radius(10).Background(p.SurfaceContainer).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Textf(c, "运行中 %d 个插件 · %d 个网盘提供者 · %d 个配置面板", len(loaded), cpCount, panelCount).FontSize(13).Bold().TextColor(p.OnSurface)
							if safeOn {
								ui.Text(c, "安全模式已开启：第三方插件当前已暂停加载").FontSize(11.5).TextColor(p.Error)
							} else {
								ui.Text(c, "也可直接点击左侧导航栏「插件」随时打开，支持关键词搜索与分类筛选").FontSize(11.5).TextColor(p.OnSurfaceVariant)
							}
						})
						if PrimaryBtn(c.Key("pl-open-market"), p, "打开扩展中心").Disabled(plDisabled).Clicked() {
							a.showPluginMarket = false
							a.currentTab = TabPlugins
							a.pluginModalTab = 0
							a.pluginMarketSubTab = 1
						}
						if TonalButton(c.Key("pl-open-pack"), p, "整合包").Disabled(plDisabled).Clicked() {
							a.showPluginMarket = false
							a.currentTab = TabPlugins
							a.pluginModalTab = 2
						}
						if OutlinedBtn(c.Key("pl-open-author"), p, "制作插件").Disabled(plDisabled).Clicked() {
							a.showPluginMarket = false
							a.currentTab = TabPlugins
							a.pluginModalTab = 3
						}
					})
				})

				// 8b. 运行时隔离与实验能力（WASM 文件名清洗 / Sidecar 进程桥 / 实验原生 C-ABI 默认关闭）
				section("网络与扩展", "运行时隔离与实验能力", "查看受限模块与独立辅助进程状态，管理默认关闭的实验性原生扩展门禁。", func() {
					a.renderRuntimeIsolationSection(c, p)
				})

				// 9. 升级自检、无凭证快照与低打扰更新控制
				section("备份与迁移", "升级自检、历史核对与本地快照", "大版本升级前一键核对目录与任务历史，导出严格排除登录凭证的版本化快照，失败自动回退。", func() {
					if a.migrationReport == nil {
						rep := a.store.RunUpgradeSelfCheck(version.Current)
						a.migrationReport = &rep
					}
					rep := a.migrationReport
					if a.migrationStatus != "" {
						ui.Row(c).FillWidth().Padding(10, 12).Radius(10).Background(p.PrimaryContainer).Children(func() {
							ui.Text(c, a.migrationStatus).FontSize(12).TextColor(p.OnPrimaryContainer)
						})
					}
					ui.Row(c).FillWidth().Gap(16).Wrap().Children(func() {
						ui.Textf(c, "任务总计：%d", rep.TotalTasks).FontSize(13).Bold().TextColor(p.OnSurface)
						ui.Textf(c, "进行中：%d", rep.ActiveTasks).FontSize(13).TextColor(p.OnSurfaceVariant)
						ui.Textf(c, "暂停：%d", rep.PausedTasks).FontSize(13).TextColor(p.OnSurfaceVariant)
						ui.Textf(c, "已完成：%d", rep.CompletedTasks).FontSize(13).TextColor(p.OnSurfaceVariant)
						ui.Textf(c, "文件缺失待重关联：%d", rep.MissingFileTasks).FontSize(13).TextColor(p.OnSurfaceVariant)
					})
					dirCol := p.OnSurfaceVariant
					if !rep.DownloadDirHealthy {
						dirCol = p.Error
					}
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "下载目录状态："+rep.DownloadDirSummary).FontSize(12).TextColor(dirCol).Grow(1)
						if !rep.DownloadDirHealthy {
							if TonalButton(c.Key("mig-fix-dir"), p, "修复下载目录").Clicked() {
								a.desktopSettingsFilter = "下载与引擎"
							}
						}
					})
					batchSummary := strings.TrimSpace(rep.LastBatchSummary)
					if batchSummary == "" {
						batchSummary = "暂无迁移快照记录"
					}
					ui.Text(c, "最近迁移批次："+batchSummary).FontSize(12).TextColor(p.OnSurfaceVariant)
					if rep.InterruptedMigrationID != "" {
						ui.Text(c, "检测到上次迁移进程未完成（"+rep.InterruptedMigrationID+"），重新导出快照即可自动完成修复。").FontSize(12).TextColor(p.Error)
					}
					ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
						if OutlinedBtn(c.Key("mig-recheck"), p, "重新升级自检").Clicked() {
							r := a.store.RunUpgradeSelfCheck(version.Current)
							a.migrationReport = &r
							a.migrationStatus = fmt.Sprintf("升级自检完成：共核对 %d 条任务，目录正常=%v", r.TotalTasks, r.DownloadDirHealthy)
						}
						if PrimaryBtn(c.Key("mig-export"), p, "导出本地快照 (不含凭证)").Clicked() {
							batchID := fmt.Sprintf("v%s-%d", version.Current, rep.TotalTasks)
							snapDir := filepath.Join(a.store.DataDir(), "snapshots")
							res := a.store.ExportLocalSnapshot(version.Current, batchID, snapDir, store.DefaultMinFreeBytes)
							if res.OK {
								a.migrationSnapPath = res.Path
								if res.Skipped {
									a.migrationStatus = "当前批次快照已存在（幂等跳过，不重复重建）：" + res.Path
								} else {
									a.migrationStatus = fmt.Sprintf("已生成 v%d 无凭证快照（%s）：%s", store.MigrationSchemaVersion, res.BatchSummary, res.Path)
								}
								r := a.store.RunUpgradeSelfCheck(version.Current)
								a.migrationReport = &r
							} else {
								a.migrationStatus = res.Error
							}
						}
						if OutlinedBtn(c.Key("mig-restore"), p, "从快照恢复设置").Clicked() {
							go func() {
								paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
									Parent:      a.win,
									Title:       "选择云取本地快照 JSON",
									DefaultPath: filepath.Join(a.store.DataDir(), "snapshots"),
								})
								if err == nil && len(paths) > 0 && strings.TrimSpace(paths[0]) != "" {
									raw, rerr := os.ReadFile(paths[0])
									a.mu.Lock()
									if rerr != nil {
										a.migrationStatus = "读取快照失败：" + rerr.Error()
									} else {
										res := a.store.RestoreSettingsFromSnapshot(string(raw))
										if res.OK {
											a.migrationStatus = fmt.Sprintf("已从快照安全恢复 %d 项设置", len(res.RestoredKeys))
										} else {
											a.migrationStatus = res.Error
										}
									}
									a.mu.Unlock()
									a.invalidate()
								}
							}()
						}
						if OutlinedBtn(c.Key("mig-reset-def"), p, "恢复默认设置（保留账号）").Clicked() {
							if err := a.store.ResetSafeSettingsToDefault(); err != nil {
								a.migrationStatus = "恢复默认设置失败：" + err.Error()
							} else {
								a.migrationStatus = "已恢复推荐默认下载与更新设置（网盘登录态完整保留）"
							}
						}
					})
					var missingItems []store.TaskAuditItem
					for _, tr := range rep.TaskRecords {
						if tr.NeedsReassociate {
							missingItems = append(missingItems, tr)
						}
					}
					if len(missingItems) > 0 {
						HDivider(c, p)
						ui.Text(c, "以下已完成任务本地文件缺失，可单任务重新关联：").FontSize(12).Bold().TextColor(p.Primary)
						limit := len(missingItems)
						if limit > 5 {
							limit = 5
						}
						for _, mt := range missingItems[:limit] {
							item := mt
							ui.Row(c.Key("mig-re-" + item.TaskID)).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, item.DisplayName+" ("+item.SourcePlatform+")").FontSize(12).TextColor(p.OnSurface).Grow(1)
								if OutlinedBtn(c.Key("mig-reb-"+item.TaskID), p, "重新关联文件").Clicked() {
									go func() {
										paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
											Parent:      a.win,
											Title:       "重新关联本地文件：" + item.DisplayName,
											DefaultPath: cfg.DownloadDir,
										})
										if err == nil && len(paths) > 0 && strings.TrimSpace(paths[0]) != "" {
											a.mu.Lock()
											if uerr := a.store.ReassociateTaskFile(item.TaskID, paths[0]); uerr != nil {
												a.migrationStatus = "重新关联失败：" + uerr.Error()
											} else {
												a.tasks = a.store.Tasks()
												r := a.store.RunUpgradeSelfCheck(version.Current)
												a.migrationReport = &r
												a.migrationStatus = "已重新关联：" + item.DisplayName
											}
											a.mu.Unlock()
											a.invalidate()
										}
									}()
								}
							})
						}
					}
				})

				section("备份与迁移", "分服务灰度与 DPAPI 加密备份", "逐个服务控制纯净宿主灰度开关，并执行加密备份、校验、回滚演练或安全销毁旧数据。", func() {
					a.renderPureHostAndDPAPISection(c, p, cfg)
				})

				section("备份与迁移", "配置备份、更新频率与匿名统计", "控制低打扰更新提醒、WebDAV 加密同步与诊断日志（当前版本 v"+version.Current+"）。", func() {
					autoUpd := cfg.AutoCheckUpdate
					if ToggleRow(c, p, "cfg-auto-upd", "启动时自动检查更新", "优先通过官网 Cloudflare 镜像源秒速检测，失败自动回退 GitHub（遵守代理设置）", &autoUpd) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.AutoCheckUpdate = autoUpd })
					}
					HDivider(c, p)
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "版本提醒频率").FontSize(14).Bold().TextColor(p.OnSurface)
							ui.Text(c, "减少频繁打扰，按需控制自动检测间隔").FontSize(12).TextColor(p.OnSurfaceVariant)
						})
						freqCur := cfg.UpdateCheckFrequency
						if freqCur == "" {
							freqCur = "daily"
						}
						SegmentedControl(c, p, []SegmentOption{
							{Key: "uf-st", Label: "每次启动", Selected: freqCur == "startup", OnSelect: func() { _ = a.store.UpdateSettings(func(s *store.Settings) { s.UpdateCheckFrequency = "startup" }) }},
							{Key: "uf-dy", Label: "每天", Selected: freqCur == "daily", OnSelect: func() { _ = a.store.UpdateSettings(func(s *store.Settings) { s.UpdateCheckFrequency = "daily" }) }},
							{Key: "uf-wk", Label: "每周", Selected: freqCur == "weekly", OnSelect: func() { _ = a.store.UpdateSettings(func(s *store.Settings) { s.UpdateCheckFrequency = "weekly" }) }},
							{Key: "uf-mn", Label: "仅手动", Selected: freqCur == "manual", OnSelect: func() { _ = a.store.UpdateSettings(func(s *store.Settings) { s.UpdateCheckFrequency = "manual" }) }},
						})
					})
					HDivider(c, p)
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "允许提醒时段").FontSize(14).Bold().TextColor(p.OnSurface)
							ui.Text(c, "仅在选定时段内自动弹出新版本提示").FontSize(12).TextColor(p.OnSurfaceVariant)
						})
						winCur := cfg.UpdateRemindWindow
						if winCur == "" {
							winCur = "anytime"
						}
						SegmentedControl(c, p, []SegmentOption{
							{Key: "uw-any", Label: "全天", Selected: winCur == "anytime", OnSelect: func() { _ = a.store.UpdateSettings(func(s *store.Settings) { s.UpdateRemindWindow = "anytime" }) }},
							{Key: "uw-day", Label: "白天 09-21", Selected: winCur == "daytime", OnSelect: func() { _ = a.store.UpdateSettings(func(s *store.Settings) { s.UpdateRemindWindow = "daytime" }) }},
							{Key: "uw-eve", Label: "晚间 19-24", Selected: winCur == "evening", OnSelect: func() { _ = a.store.UpdateSettings(func(s *store.Settings) { s.UpdateRemindWindow = "evening" }) }},
						})
					})
					HDivider(c, p)
					preUpd := cfg.AcceptPrereleaseUpdate
					if ToggleRow(c, p, "cfg-pre-upd", "接收测试版 / 预发布更新", "退出说明：关闭本开关无需卸载，下个更高版本号的正式版发布时将自动平滑切回正式通道", &preUpd) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.AcceptPrereleaseUpdate = preUpd })
					}
					HDivider(c, p)
					if startupOptionalFeaturesDisabled {
						ui.Text(c, "启动抢修候选：暂时暂停云控与热补丁自动同步，设置保持不变。").FontSize(12).TextColor(p.OnSurfaceVariant)
					} else {
						rcEnabled := !cfg.RemoteConfigDisabled
						if ToggleRow(c, p, "cfg-remote-cfg", "接收云端热修复补丁与云控配置", "仅在云端下发小体积修复补丁、节日主题或镜像兜底时按需同步；关闭后立即恢复纯本地默认", &rcEnabled) {
							_ = a.store.UpdateSettings(func(s *store.Settings) { s.RemoteConfigDisabled = !rcEnabled })
							if !rcEnabled {
								a.clearRemoteConfigLocked()
								a.setToastLocked("已关闭云端热修复与云控接收")
							} else {
								a.checkRemoteConfigLocked(true)
							}
						}
						if rcEnabled {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								rcHint := "云控未同步（将自动在后台静默检查）"
								if a.remoteConfig != nil {
									rcHint = fmt.Sprintf("已同步云控 rev #%d", a.remoteConfig.Revision)
								}
								ui.Text(c, rcHint).FontSize(12).TextColor(p.OnSurfaceVariant).Grow(1)
								rcBtnLbl := "立即刷新云控"
								if a.remoteConfigBusy {
									rcBtnLbl = "同步中…"
								}
								if OutlinedBtn(c.Key("cfg-rc-refresh"), p, rcBtnLbl).Disabled(a.remoteConfigBusy).Clicked() {
									a.checkRemoteConfigLocked(true)
								}
							})
						}
					}
					if cfg.IgnoredUpdateVersion != "" {
						HDivider(c, p)
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "已跳过更新版本："+cfg.IgnoredUpdateVersion).FontSize(12).TextColor(p.OnSurfaceVariant).Grow(1)
							if OutlinedBtn(c.Key("cfg-clr-skip"), p, "恢复该版本提醒").Clicked() {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.IgnoredUpdateVersion = "" })
								a.setToastLocked("已清除跳过版本标记")
							}
						})
					}
					HDivider(c, p)
					diagRow := ui.Row(c).FillWidth().Padding(4).Radius(10).Gap(8).Wrap()
					a.highlightSettingBorder(diagRow, p, "diag_log").Children(func() {
						if TonalButton(c.Key("cfg-exp"), p, "导出配置备份").Clicked() {
							raw, err := a.store.ExportConfigJSON()
							if err != nil {
								a.setToastLocked("导出配置失败：" + err.Error())
							} else {
								outPath := filepath.Join(cfg.DownloadDir, "yunget-config-backup.json")
								_ = os.MkdirAll(cfg.DownloadDir, 0o755)
								if werr := os.WriteFile(outPath, []byte(raw), 0o600); werr != nil {
									a.setToastLocked("写入备份文件失败：" + werr.Error())
								} else {
									a.setToastLocked("已导出配置到：" + outPath)
								}
							}
						}
						if OutlinedBtn(c.Key("cfg-wd"), p, "WebDAV 加密备份").Clicked() {
							a.showWebDAV = true
						}
						if OutlinedBtn(c.Key("cfg-logs"), p, "打开日志查看器").Clicked() {
							a.showLogViewer = true
						}
						updLbl := "检查更新"
						if a.checkingUpdate {
							updLbl = "检查中…"
						}
						if OutlinedBtn(c.Key("cfg-upd"), p, updLbl).Disabled(a.checkingUpdate).Clicked() {
							a.checkUpdateLocked()
						}
						if a.updateResult != nil && a.updateResult.HasUpdate && a.updateResult.Latest != nil {
							if PrimaryBtn(c.Key("cfg-upd-open"), p, "立即更新至 v"+a.updateResult.Latest.Version).Clicked() {
								a.showUpdateDialog = true
							}
						}
					})
					if a.updateStatus != "" {
						ui.Text(c, a.updateStatus).FontSize(12).TextColor(p.Primary)
					}
					HDivider(c, p)
					anOn := cfg.AnonymousAnalyticsEnabled
					if ToggleRow(c, p, "set-anon-stats", "启用最小化匿名健康统计（随时可关）", "仅记录功能成败计数，绝不采集任何链接、文件名、账号、Cookie 或剪贴板", &anOn) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.AnonymousAnalyticsEnabled = anOn })
						if a.analytics != nil {
							a.analytics.SetEnabled(anOn)
							if anOn {
								a.analytics.Track("app_open", nil)
							}
						}
					}
				})

				// 10. 全新「关于云取」区块
				section("关于云取", "关于云取", "开源免费、本地直连的多网盘高速下载客户端，搭载 TurboDL C++20 原生内核与 YunUI 规范。", func() {
					ui.Row(c).FillWidth().Gap(14).Padding(4, 0, 8, 0).AlignItems(ui.Center).Children(func() {
						RenderAppMark(c, ResolveMobileScheme(cfg, p.Dark), 52)
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Text(c, "云取 YunGet v"+version.Current).FontSize(16).Bold().TextColor(p.OnSurface)
							ui.Text(c, "可扩展的跨平台多网盘解析、插件生态与高速多线程下载客户端").FontSize(12).TextColor(p.OnSurfaceVariant)
						})
						if PrimaryBtn(c.Key("about-whatsnew"), p, "更新内容").Clicked() {
							a.showWhatsNew = true
						}
						if TonalButton(c.Key("about-support"), p, "赞助与求星标").Clicked() {
							a.showSupport = true
						}
					})
					HDivider(c, p)
					ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
						if OutlinedBtn(c.Key("about-gh"), p, "GitHub 仓库").Clicked() {
							_ = platform.OpenURL("https://github.com/jiayuxuan123/YunGet")
						}
						if OutlinedBtn(c.Key("about-tdl"), p, "TurboDL 引擎").Clicked() {
							_ = platform.OpenURL("https://github.com/jiayuxuan123/TurboDL")
						}
						if OutlinedBtn(c.Key("about-faq"), p, "常见问题").Clicked() {
							_ = platform.OpenURL("https://yunget.yunl.us.ci/docs/faq/")
						}
						if OutlinedBtn(c.Key("about-site"), p, "访问官网").Clicked() {
							_ = platform.OpenURL("https://yunget.yunl.us.ci/")
						}
					})
					HDivider(c, p)
					ui.Text(c, "遵循 GNU AGPL-3.0 开源 · 早期版本源自 CYQawa/YunX（详见 NOTICE，协作约定见 CLAUDE.md）。").FontSize(12).TextColor(p.OnSurfaceVariant)
					HDivider(c, p)
					a.renderAboutOpenSourceSection(c, p)
					HDivider(c, p)
					if a.cachedBrowserAt.IsZero() || time.Since(a.cachedBrowserAt) > 30*time.Second {
						a.cachedBrowserPath = platform.FindChromiumBrowser()
						a.cachedBrowserAt = time.Now()
					}
					ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
						capItems := []struct {
							name string
							ok   bool
						}{
							{"TurboDL 原生内核", a.engine.NativeLoaded()},
							{"JS 插件沙箱", true},
							{"HTTP/3 (QUIC)", caps["http3_compiled"] || caps["http3"]},
							{"HTTP/2", caps["http2_compiled"] || caps["http2"]},
							{"HLS / DASH", caps["hls"] || caps["dash"]},
							{"BitTorrent", caps["bittorrent"]},
							{"Metalink", caps["metalink"]},
							{"SFTP", caps["sftp"]},
							{"Browser CDP", a.cachedBrowserPath != ""},
							{"AES-256-GCM 加密存储", true},
						}
						for _, ci := range capItems {
							if ci.ok {
								DesktopPillColors(c, ci.name+" ✓", p.TertiaryContainer, p.OnTertiaryContainer)
							} else {
								DesktopPillColors(c, ci.name+" —", p.SurfaceContainerHighest, p.OnSurfaceVariant)
							}
						}
					})
					dataDirDisplay := a.store.DataDir()
					if os.Getenv("YUNGET_DESKTOP_PREVIEWS") != "" {
						dataDirDisplay = `C:\Users\YunGet\AppData\Roaming\YunGet`
					} else if len(dataDirDisplay) > 58 {
						dataDirDisplay = dataDirDisplay[:24] + "…" + dataDirDisplay[len(dataDirDisplay)-28:]
					}
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "配置与缓存目录："+dataDirDisplay).FontSize(12).TextColor(p.OnSurfaceVariant).Grow(1)
						if OutlinedBtn(c.Key("open-datadir"), p, "打开数据目录").Clicked() {
							_ = platform.OpenFolder(a.store.DataDir())
						}
					})
					HDivider(c, p)
					a.renderTourLauncherCard(c, p)
				})
			})
			})
		})
	})
}

func (a *App) renderAccountGridCard(c *ui.Context, p Palette, kind DriveKind) {
	acc, logged := a.primaryAccountByAliases(kind.Key)
	bg := p.SurfaceContainer
	if logged {
		bg = p.PrimaryContainer
	}
	card := ui.ButtonBase(c.Key("sacc-" + kind.Key)).Width(190).Padding(12).Radius(10).Background(bg).HoverBackground(p.SurfaceContainerHigh)
	if kind.Key == "github" {
		a.highlightSettingBorder(card, p, "github_token")
	}
	card.Children(func() {
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				StatusDot(c, p, logged)
				ui.Text(c, kind.DisplayName).FontSize(13).Bold().TextColor(p.OnSurface)
			})
			sub := "点击配置"
			if logged {
				sub = acc.DisplayLabel()
			}
			ui.Text(c, sub).FontSize(11).TextColor(p.OnSurfaceVariant)
		})
	})
	if card.Clicked() {
		a.openAccountDialogLocked(kind.Key)
	}
}
