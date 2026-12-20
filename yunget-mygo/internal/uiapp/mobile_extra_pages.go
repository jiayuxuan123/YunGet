package uiapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/community"
	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

// =========================================================================
// 1. 关于云取（1:1 迁移 AboutScreen.kt）
// =========================================================================

func (a *App) renderMobileAboutPage(c *ui.Context, p Palette, dark bool) {
	s := ResolveMobileSchemeWithDynamic(a.store.Settings(), c.Theme().Dark, a.dynamicColorsCache)
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "关于云取", nil, nil)
		ui.Scroll(c).Grow(1).FillWidth().Padding(8, 16, 28, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(16).Children(func() {
				// 1:1 复刻 AboutScreen.kt AppHeader（72dp 真实 yunget_mark_approved.png + primaryContainer）
				ui.Column(c).FillWidth().Padding(20).Gap(16).Radius(24).Background(s.PrimaryContainer).Children(func() {
					ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
						RenderAppMark(c, s, 72)
						ui.Column(c).Grow(1).Gap(4).Children(func() {
							ui.Text(c, "云取").FontSize(22).Bold().TextColor(s.OnPrimaryContainer)
							ui.Text(c, "YunGet").FontSize(16).TextColor(s.OnPrimaryContainer)
							ui.Text(c, "v"+version.Current).FontSize(13).TextColor(s.OnPrimaryContainer)
						})
					})
					ui.Text(c, "网盘链接解析与高速下载").FontSize(15).TextColor(s.OnPrimaryContainer)
				})

				// 项目与帮助
				M3Card(c, s, 24, 16, func() {
					ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, MatPublic).Size(22, 22).TextColor(s.Primary)
						ui.Text(c, "项目与帮助").FontSize(16).Bold().TextColor(s.OnSurface)
					})
					if MobileNavRow(c, p, "mab-gh", MatCode, "开源仓库", "GitHub") {
						_ = platform.OpenURL("https://github.com/jiayuxuan123/YunGet")
					}
					M3Divider(c, s, 0, 0)
					if MobileNavRow(c, p, "mab-web", MatPublic, "云取官网", "yunget.yunl.us.ci") {
						_ = platform.OpenURL("https://yunget.yunl.us.ci/")
					}
					M3Divider(c, s, 0, 0)
					if MobileNavRow(c, p, "mab-faq", MatInfo, "常见问题汇总", "平台限制与各版本已修复清单") {
						_ = platform.OpenURL("https://yunget.yunl.us.ci/docs/faq/")
					}
					M3Divider(c, s, 0, 0)
					if MobileNavRow(c, p, "mab-eng", MatMemory, "下载引擎官网（TurboDL）", "turbodl.yunl.us.ci") {
						_ = platform.OpenURL("https://turbodl.yunl.us.ci/")
					}
					M3Divider(c, s, 0, 0)
					if MobileNavRow(c, p, "mab-onb", MatInfo, "重新预览欢迎界面", "首次启动引导") {
						a.onboardingStep = 0
						a.pushMobilePage("onboarding")
					}
				})

				// 应用简介
				M3Card(c, s, 24, 16, func() {
					ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, MatCloud).Size(22, 22).TextColor(s.Primary)
						ui.Text(c, "应用简介").FontSize(16).Bold().TextColor(s.OnSurface)
					})
					ui.Text(c, "云取（YunGet）是一款跨平台网盘分享链接解析与本地高速下载客户端，搭载 TurboDL C++20 原生多线程引擎。粘贴分享链接即可浏览目录、多账号切换并高速下载文件。").FontSize(13).TextColor(s.OnSurfaceVariant)
				})

				// 支持平台（真实 20dp PNG/SVG 图标徽章，1:1 对齐 AboutScreen.kt PlatformCard）
				M3Card(c, s, 24, 16, func() {
					ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, MatStorage).Size(22, 22).TextColor(s.Primary)
						ui.Text(c, "支持平台").FontSize(16).Bold().TextColor(s.OnSurface)
					})
					ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
						for _, dk := range AllDriveKinds {
							badge, _ := driveBrandBadge(dk.Key)
							ui.Row(c).Padding(8, 12).Gap(8).Radius(16).Background(s.SurfaceContainerHigh).AlignItems(ui.Center).Children(func() {
								RenderPlatformLogo(c, s, dk.Key, badge, 20)
								ui.Text(c, dk.DisplayName).FontSize(13).TextColor(s.OnSurface)
							})
						}
					})
				})

				// 核心特性与免责声明
				M3Card(c, s, 24, 16, func() {
					ui.Text(c, "免责声明与开源许可").FontSize(15).Bold().TextColor(s.OnSurface)
					ui.Text(c, "本项目基于 GNU AGPL-3.0 协议开源。所有网盘凭证仅采用 AES-256-GCM 加密保存于用户本地设备，绝不上传至任何第三方服务器。").FontSize(12).TextColor(s.OnSurfaceVariant)
				})

				ui.Text(c, "本项目基于 GNU AGPL-3.0 协议开源 · 早期版本源自 CYQawa/YunX\n云取 v"+version.Current+" · 由维护者与 DeepSeek、ChatGPT、Gemini 协作打磨").FontSize(12).TextColor(s.OnSurfaceVariant).Padding(4, 6)
			})
		})
	})
}

// =========================================================================
// 2. 支持开发（1:1 迁移 SupportScreen.kt，含真实微信/支付宝赞赏码）
// =========================================================================

func (a *App) renderMobileSupportPage(c *ui.Context, p Palette, dark bool) {
	s := ResolveMobileSchemeWithDynamic(a.store.Settings(), c.Theme().Dark, a.dynamicColorsCache)
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "支持开发", nil, nil)
		ui.Scroll(c).Grow(1).FillWidth().Padding(8, 20, 28, 20).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				M3Card(c, s, 20, 16, func() {
					ui.Text(c, "感谢支持云取维护与开发").FontSize(16).Bold().TextColor(s.OnSurface)
					ui.Text(c, "云取坚持完全免费、开源且无广告。你可以通过微信或支付宝赞赏，或在 GitHub 点亮 Star 支持项目持续迭代。").FontSize(13).TextColor(s.OnSurfaceVariant)
					AppChoiceGroup(c, s, "msup-qr-tab", []string{"微信赞赏", "支付宝赞赏"}, a.supportTab, func(idx int) {
						a.supportTab = idx
					})
					qrKey := "weixin_qr"
					qrHint := "微信扫一扫赞赏支持"
					if a.supportTab == 1 {
						qrKey = "alipay_qr"
						qrHint = "支付宝扫一扫赞赏支持"
					}
					if img := loadMobileImage(qrKey); img != nil {
						ui.Column(c).FillWidth().Gap(8).AlignItems(ui.Center).Padding(8, 0).Children(func() {
							ui.Box(c).Width(240).Height(240).Radius(16).Background(ui.RGB(0xFF, 0xFF, 0xFF)).Padding(8).Center().Children(func() {
								ui.Image(c, img).Fit(ui.Contain).Width(224).Height(224)
							})
							ui.Text(c, qrHint).FontSize(12).TextColor(s.OnSurfaceVariant)
						})
					}
				})
				M3Card(c, s, 20, 12, func() {
					if MobileNavRow(c, p, "msup-star", MatCode, "GitHub 点亮 Star · 云取 YunGet", "jiayuxuan123/YunGet") {
						_ = platform.OpenURL("https://github.com/jiayuxuan123/YunGet")
					}
					M3Divider(c, s, 0, 0)
					if MobileNavRow(c, p, "msup-star-tdl", MatMemory, "GitHub 点亮 Star · TurboDL 引擎", "jiayuxuan123/TurboDL") {
						_ = platform.OpenURL("https://github.com/jiayuxuan123/TurboDL")
					}
					M3Divider(c, s, 0, 0)
					if MobileNavRow(c, p, "msup-comm", MatPublic, "加入云取官方社区", "反馈问题与建议") {
						a.pushMobilePage("community")
					}
					M3Divider(c, s, 0, 0)
					if MobileNavRow(c, p, "msup-cp", MatContentCopy, "复制官网分享链接", "yunget.yunl.us.ci") {
						mygo.Clipboard.WriteText("https://yunget.yunl.us.ci/")
						a.setToastLocked("已复制官网地址：https://yunget.yunl.us.ci/")
					}
				})
			})
		})
	})
}

// =========================================================================
// 3. 首次启动欢迎引导页（1:1 迁移 OnboardingScreen.kt 三页式引导）
// =========================================================================

func (a *App) renderMobileOnboardingPage(c *ui.Context, p Palette, dark bool) {
	step := a.onboardingStep
	if step < 0 || step > 2 {
		step = 0
	}
	ui.Column(c).Fill().Padding(16).Gap(16).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "欢迎使用云取 · 第 %d / 3 页", step+1).FontSize(13).TextColor(p.OnSurfaceVariant).Grow(1)
			if MobileSubtlePillBtn(c.Key("monb-skip"), p, dark, "跳过").Clicked() {
				_ = a.store.UpdateSettings(func(s *store.Settings) { s.OnboardingDone = true })
				a.popMobilePage()
			}
		})

		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			switch step {
			case 0:
				MobileTonalCard(c, p, dark, 24, 20, func() {
					ui.Box(c).Width(72).Height(72).Radius(20).Background(p.Primary).Center().Children(func() {
						ui.Text(c, "云取").FontSize(26).Bold().TextColor(p.OnPrimary)
					})
					ui.Text(c, "云取 YunGet v"+version.Current).FontSize(24).Bold().TextColor(p.OnSurface)
					ui.Text(c, "网盘分享链接解析与多协议高速下载工具").FontSize(15).TextColor(p.Primary)
					ui.Text(c, "• 全面覆盖 17 大个人网盘 + 6 大官方网页网盘 + 视频/图站/GitHub\n• TurboDL C++20 原生多线程分片引擎，自动动态分片与断点续传\n• 本地 AES-256-GCM 凭证加密、WebDAV 跨端同步与 moejs 插件扩展").FontSize(13).TextColor(p.OnSurfaceVariant)
					if MobileSubtlePillBtn(c.Key("monb-gh"), p, dark, "访问 GitHub 开源仓库").Clicked() {
						_ = platform.OpenURL("https://github.com/jiayuxuan123/YunGet")
					}
				})
			case 1:
				MobileTonalCard(c, p, dark, 24, 20, func() {
					ui.Text(c, "用户协议与免责声明").FontSize(20).Bold().TextColor(p.OnSurface)
					ui.Text(c, "1. 开源许可\n本项目基于 GNU AGPL-3.0 协议开源，欢迎审计源码与参与贡献。\n\n2. 隐私与本地凭证安全\n您登录的各网盘 Cookie 与凭据均使用本机密钥经 AES-256-GCM 加密后仅存于本地设备，除非您主动启用 WebDAV 同步，否则不会向外部发送任何账号信息。\n\n3. 合规使用\n请仅将本工具用于个人拥有合法权限的文件管理与下载，遵守各网盘服务条款及当地法律法规。").FontSize(13).TextColor(p.OnSurfaceVariant)
				})
			default:
				MobileTonalCard(c, p, dark, 24, 20, func() {
					ui.Text(c, "权限与后台下载准备").FontSize(20).Bold().TextColor(p.OnSurface)
					ui.Text(c, "为保证大文件在息屏或切换应用后稳定下载，建议留意以下系统权限：").FontSize(13).TextColor(p.OnSurfaceVariant)
					ui.Column(c).FillWidth().Gap(10).Children(func() {
						for _, perm := range []struct{ t, d string }{
							{"通知栏下载进度", "用于前台下载服务保活与展示实时速度、进度条"},
							{"忽略电池优化 / 后台保活", "减少系统在锁屏后中断长连接与多线程下载任务"},
							{"下载目录存储", "下载文件默认保存至系统公共 Downloads 目录，方便随时打开"},
						} {
							ui.Column(c).FillWidth().Padding(12).Gap(4).Radius(14).Background(mobileWhitePillColor(p, dark)).Children(func() {
								ui.Text(c, perm.t).FontSize(14).Bold().TextColor(p.OnSurface)
								ui.Text(c, perm.d).FontSize(12).TextColor(p.OnSurfaceVariant)
							})
						}
					})
				})
			}
		})

		// 底部指示点 + 上一步 / 下一步 / 开始使用
		ui.Row(c).FillWidth().Justify(ui.Center).Gap(8).Children(func() {
			for i := 0; i < 3; i++ {
				w := float32(8)
				col := p.OutlineVariant
				if i == step {
					w = 24
					col = p.Primary
				}
				ui.Box(c).Width(w).Height(8).Radius(4).Background(col)
			}
		})
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			if step > 0 {
				if MobileSubtlePillBtn(c.Key("monb-prev"), p, dark, "上一步").Grow(1).Height(48).Clicked() {
					a.onboardingStep = step - 1
				}
			}
			if step < 2 {
				if MobileFullPillCTA(c.Key("monb-next"), p, "下一步").Grow(2).Clicked() {
					a.onboardingStep = step + 1
				}
			} else {
				if MobileFullPillCTA(c.Key("monb-done"), p, "开始使用云取").Grow(2).Clicked() {
					_ = a.store.UpdateSettings(func(s *store.Settings) { s.OnboardingDone = true })
					a.popMobilePage()
					a.setToastLocked("欢迎使用云取 v" + version.Current)
				}
			}
		})
	})
}

// =========================================================================
// 4. 引擎高级参数（1:1 迁移 EngineAdvancedScreen.kt）
// =========================================================================

func (a *App) renderMobileEngineAdvancedPage(c *ui.Context, p Palette, cfg store.Settings, dark bool) {
	connTimeout := cfg.ConnectTimeoutSec
	if connTimeout <= 0 {
		connTimeout = 15
	}
	readTimeout := cfg.ReadTimeoutSec
	if readTimeout <= 0 {
		readTimeout = 30
	}
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "引擎高级参数", nil, nil)
		ui.Scroll(c).Grow(1).FillWidth().Padding(4, 16, 28, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				ui.Text(c, "并发与协议").FontSize(13).Bold().TextColor(p.OnSurfaceVariant).Padding(0, 4)
				MobileTonalCard(c, p, dark, 20, 14, func() {
					ui.Text(c, "HTTP 协议策略").FontSize(14).Bold().TextColor(p.OnSurface)
					ui.Row(c).FillWidth().Gap(6).Children(func() {
						for _, hp := range []struct {
							k int
							l string
						}{
							{0, "自动"}, {1, "HTTP/1.1"}, {2, "HTTP/2"}, {3, "HTTP/3"},
						} {
							if FilterChip(c.Key("madv-hp-"+strconv.Itoa(hp.k)), p, hp.l, cfg.HTTPPolicy == hp.k).Clicked() {
								v := hp.k
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.HTTPPolicy = v })
							}
						}
					})
					maxTasks := cfg.MaxConcurrentTasks
					if maxTasks <= 0 {
						maxTasks = 3
					}
					StepperRow(c, p, "madv-mt", "最大同时下载任务数", "并行执行的下载任务上限", maxTasks, 1, 8, 1, "个", func(v int) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.MaxConcurrentTasks = v })
					})
					ui.Text(c, "单任务并发连接数").FontSize(14).Bold().TextColor(p.OnSurface)
					ui.Row(c).FillWidth().Gap(6).Children(func() {
						for _, n := range []int{16, 32, 64, 128, 256, 512} {
							if FilterChip(c.Key("madv-th-"+strconv.Itoa(n)), p, strconv.Itoa(n), cfg.GlobalThreads == n).Clicked() {
								v := n
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.GlobalThreads = v })
							}
						}
					})
					if MobileTonalPillBtn(c.Key("madv-pcon"), p, "分平台并发上限（"+strconv.Itoa(len(policy.ManagedProviders))+" 个来源）").FillWidth().Clicked() {
						a.pushMobilePage("provider_concurrency")
					}
					ui.Text(c, "同名文件冲突策略").FontSize(14).Bold().TextColor(p.OnSurface)
					ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
						for _, cf := range []struct {
							k store.ConflictPolicy
							l string
						}{
							{store.ConflictAutoRename, "自动重命名"},
							{store.ConflictKeepExisting, "保留已有"},
							{store.ConflictOverwrite, "直接覆盖"},
						} {
							if FilterChip(c.Key("madv-cf-"+string(cf.k)), p, cf.l, cfg.ConflictPolicy == cf.k).Clicked() {
								v := cf.k
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConflictPolicy = v })
							}
						}
					})
					ui.Text(c, "全部任务完成后动作").FontSize(14).Bold().TextColor(p.OnSurface)
					ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
						for _, pa := range []struct {
							act   store.PostDownloadAction
							label string
						}{
							{store.PostActionNone, "无操作"},
							{store.PostActionOpenFolder, "打开下载目录"},
							{store.PostActionSleep, "系统睡眠"},
							{store.PostActionHibernate, "休眠"},
							{store.PostActionShutdownPC, "60秒关机"},
							{store.PostActionQuit, "退出应用"},
						} {
							item := pa
							if FilterChip(c.Key("madv-pa-"+string(item.act)), p, item.label, cfg.PostDownloadAction == item.act).Clicked() {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.PostDownloadAction = item.act })
							}
						}
					})
					ui.Text(c, "全局限速").FontSize(14).Bold().TextColor(p.OnSurface)
					ui.Row(c).FillWidth().Gap(6).Children(func() {
						for _, sp := range []struct {
							b float64
							l string
						}{
							{0, "不限速"}, {5, "5M"}, {10, "10M"}, {20, "20M"}, {50, "50M"},
						} {
							if FilterChip(c.Key("madv-sp-"+sp.l), p, sp.l, cfg.SpeedLimitMBPerSec == sp.b).Clicked() {
								v := sp.b
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.SpeedLimitMBPerSec = v })
								_ = a.engine.SetSpeedLimit(uint64(v * 1024 * 1024))
							}
						}
					})
				})

				ui.Text(c, "连接与分片").FontSize(13).Bold().TextColor(p.OnSurfaceVariant).Padding(0, 4)
				MobileTonalCard(c, p, dark, 20, 14, func() {
					dyn := cfg.DynamicSplit
					if MobileSwitchRow(c, p, "madv-dyn", "动态分片", "空闲连接自动拆分剩余大块，减少尾部拖慢", &dyn) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.DynamicSplit = dyn })
					}
					tail := cfg.TailStealing
					if MobileSwitchRow(c, p, "madv-tail", "收尾托管", "最后少量分片自动由高速连接接管完成", &tail) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.TailStealing = tail })
					}
					prewarm := cfg.PrewarmConnections
					if MobileSwitchRow(c, p, "madv-pw", "连接预热", "任务启动前预建立 TLS/HTTP 连接池", &prewarm) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.PrewarmConnections = prewarm })
					}
					slow := cfg.SlowStartEnabled
					if MobileSwitchRow(c, p, "madv-ss", "慢启动", "逐步爬升并发连接，降低网盘风控触发率", &slow) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.SlowStartEnabled = slow })
					}
				})

				ui.Text(c, "吞吐与超时").FontSize(13).Bold().TextColor(p.OnSurfaceVariant).Padding(0, 4)
				MobileTonalCard(c, p, dark, 20, 14, func() {
					adapt := cfg.AdaptiveThroughput
					if MobileSwitchRow(c, p, "madv-ad", "吞吐自适应", "遇到 429/503 或背压时自动平滑调节并发", &adapt) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.AdaptiveThroughput = adapt })
					}
					StepperRow(c, p, "madv-cto", "连接超时", "单次 TCP/TLS 握手等待秒数", connTimeout, 5, 60, 5, "秒", func(v int) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConnectTimeoutSec = v })
					})
					StepperRow(c, p, "madv-rto", "读超时", "分片流停滞后主动重连秒数", readTimeout, 10, 120, 5, "秒", func(v int) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.ReadTimeoutSec = v })
					})
				})

				ui.Text(c, "局域网推送到电脑端").FontSize(13).Bold().TextColor(p.OnSurfaceVariant).Padding(0, 4)
				MobileTonalCard(c, p, dark, 20, 14, func() {
					ui.Text(c, "在电脑端云取开启局域网接收后，填入地址与配对令牌即可一键推送直链到 PC 下载。").FontSize(12).TextColor(p.OnSurfaceVariant)
					ui.TextInput(c.Key("madv-pcep"), &a.pcPushEndpointIn).Placeholder("电脑端地址，如 http://192.168.1.10:17890").FillWidth()
					ui.TextInput(c.Key("madv-pctk"), &a.pcPushTokenIn).Placeholder("配对令牌（可选）").FillWidth()
					if MobileTonalPillBtn(c.Key("madv-pcsave"), p, "保存推送目标").Clicked() {
						_ = a.store.UpdateSettings(func(s *store.Settings) {
							s.PCPushEndpoint = strings.TrimSpace(a.pcPushEndpointIn)
							s.PCPushToken = strings.TrimSpace(a.pcPushTokenIn)
						})
						a.setToastLocked("局域网电脑端推送目标已保存")
					}
				})

				ui.Text(c, "开发调试").FontSize(13).Bold().TextColor(p.OnSurfaceVariant).Padding(0, 4)
				MobileTonalCard(c, p, dark, 20, 14, func() {
					ign := cfg.IgnoreSSLCert
					if MobileSwitchRow(c, p, "madv-ssl", "忽略 SSL 证书校验（抓包调试用）", "仅调试抓包时开启，日常使用请保持关闭", &ign) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.IgnoreSSLCert = ign })
					}
				})
			})
		})
	})
}

// =========================================================================
// 5. 插件脚本编辑器与沙盒测试（1:1 迁移 PluginEditorScreen.kt）
// =========================================================================

func (a *App) renderMobilePluginEditorPage(c *ui.Context, p Palette, dark bool) {
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "插件脚本编辑器", nil, func() {
			if MobileSubtlePillBtn(c.Key("mpe-mkt"), p, dark, "插件市场").Disabled(a.isPluginMarketDisabledLocked()).Clicked() {
				a.pushMobilePage("plugins")
			}
		})
		if a.isPluginMarketDisabledLocked() {
			ui.Column(c).FillWidth().Padding(20).Gap(10).Children(func() {
				ui.Text(c, "当前版本处于安全受限状态，插件扩展入口已暂停使用。").FontSize(14).Bold().TextColor(p.Error)
				ui.Text(c, "核心下载、已有网盘与配置导出保持正常，建议尽快完成安全修复升级。").FontSize(12).TextColor(p.OnSurfaceVariant)
			})
			return
		}
		ui.Scroll(c).Grow(1).FillWidth().Padding(4, 16, 28, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				MobileTonalCard(c, p, dark, 22, 16, func() {
					ui.Text(c, "moejs 沙盒脚本编写与实时测试").FontSize(15).Bold().TextColor(p.OnSurface)
					ui.Text(c, "内置纯净 Go JS 引擎，兼容自定义网盘/直链解析插件脚本，保存后即时热加载生效。").FontSize(12).TextColor(p.OnSurfaceVariant)
					ui.TextInput(c.Key("mpe-id"), &a.pluginIDInput).Placeholder("插件 ID（例如 custom-site）").FillWidth()
					ui.TextArea(c.Key("mpe-src"), &a.pluginScriptInput).Placeholder("输入 moejs 插件 JS 代码…").Height(220)
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						if MobileTonalPillBtn(c.Key("mpe-save"), p, "校验并加载插件").Grow(1).Clicked() {
							id := strings.TrimSpace(a.pluginIDInput)
							if id == "" {
								id = "parser.custom"
							}
							if _, err := a.plugins.LoadScript(id, "editor:inline", a.pluginScriptInput); err != nil {
								a.pluginTestOutput = "加载/语法校验失败：" + err.Error()
							} else {
								a.pluginTestOutput = "已加载至 moejs 沙盒：" + id
								a.setToastLocked("插件已加载：" + id)
							}
						}
					})
				})

				MobileTonalCard(c, p, dark, 22, 16, func() {
					ui.Text(c, "沙盒试跑测试").FontSize(14).Bold().TextColor(p.OnSurface)
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						if ui.TextInput(c.Key("mpe-tin"), &a.pluginTestInput).Placeholder("输入测试链接…").Grow(1).Submitted() {
							a.runPluginTestAsyncLocked(false)
						}
						runLbl := "试跑"
						if pluginTestBusyMap[a] {
							runLbl = "测试中…"
						}
						if MobileTonalPillBtn(c.Key("mpe-run"), p, runLbl).Disabled(pluginTestBusyMap[a]).Clicked() {
							a.runPluginTestAsyncLocked(false)
						}
					})
					if a.pluginTestOutput != "" {
						ui.Box(c).FillWidth().Padding(10, 12).Radius(12).Background(mobileWhitePillColor(p, dark)).Children(func() {
							ui.Text(c, a.pluginTestOutput).FontSize(12).TextColor(p.Primary)
						})
					}
				})

				// 已载入插件一览
				loaded := a.plugins.List()
				ui.Textf(c, "当前内存已载入插件（%d）", len(loaded)).FontSize(13).Bold().TextColor(p.OnSurfaceVariant).Padding(0, 4)
				MobileTonalCard(c, p, dark, 20, 12, func() {
					if len(loaded) == 0 {
						ui.Text(c, "暂无已载入脚本插件").FontSize(12).TextColor(p.OnSurfaceVariant)
						return
					}
					for i, pl := range loaded {
						pItem := pl
						ui.Row(c.Key(fmt.Sprintf("mpe-ld-%d", i))).FillWidth().Padding(6, 4).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Textf(c, "%s (%s)", pItem.Meta.Name, pItem.ID).FontSize(13).Bold().TextColor(p.OnSurface)
								ui.Textf(c, "v%s · 解析器 %d", pItem.Meta.Version, pItem.Parsers).FontSize(11).TextColor(p.OnSurfaceVariant)
							})
							DesktopPillColors(c, "运行中", p.PrimaryContainer, p.Primary)
						})
					}
				})
			})
		})
	})
}

// =========================================================================
// 6. 网盘顺序自定义（1:1 迁移 DriveOrderDialog.kt）
// =========================================================================

func orderedDriveKinds(order []string) []DriveKind {
	if len(order) == 0 {
		return AllDriveKinds
	}
	byKey := map[string]DriveKind{}
	for _, k := range AllDriveKinds {
		byKey[k.Key] = k
	}
	seen := map[string]bool{}
	var out []DriveKind
	for _, key := range order {
		if dk, ok := byKey[key]; ok && !seen[key] {
			out = append(out, dk)
			seen[key] = true
		}
	}
	for _, dk := range AllDriveKinds {
		if !seen[dk.Key] {
			out = append(out, dk)
		}
	}
	return out
}

func (a *App) renderMobileDriveOrderPage(c *ui.Context, p Palette, cfg store.Settings, dark bool) {
	s := ResolveMobileSchemeWithDynamic(cfg, c.Theme().Dark, a.dynamicColorsCache)
	ordered := orderedDriveKinds(cfg.DriveOrder)
	ids := make([]string, len(ordered))
	for i, dk := range ordered {
		ids[i] = dk.Key
	}
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "平台排序", nil, func() {
			if M3TextBtn(c.Key("mdo-reset"), s, nil, "恢复默认", nil).Clicked() {
				_ = a.store.UpdateSettings(func(st *store.Settings) { st.DriveOrder = nil })
				a.setToastLocked("已恢复默认网盘顺序")
			}
		})
		ui.Scroll(c).Grow(1).FillWidth().Padding(8, 16, 28, 16).Children(func() {
			M3Card(c, s, 20, 8, func() {
				for i, dk := range ordered {
					idx := i
					kind := dk
					if idx > 0 {
						M3Divider(c, s, 12, 12)
					}
					badge, _ := driveBrandBadge(kind.Key)
					ui.Row(c.Key("mdo-"+kind.Key)).FillWidth().Padding(8, 8).Gap(12).AlignItems(ui.Center).Children(func() {
						RenderPlatformLogo(c, s, kind.Key, badge, 32)
						ui.Text(c, kind.DisplayName).FontSize(15).TextColor(s.OnSurface).Grow(1)
						upBtn := ui.ButtonBase(c.Key("mdo-up-" + kind.Key)).Width(38).Height(38).Radius(19).Center().Disabled(idx == 0).Children(func() {
							ui.Icon(c, MatArrowUp).Size(20, 20).TextColor(s.OnSurfaceVariant)
						})
						if upBtn.Clicked() {
							next := append([]string(nil), ids...)
							next[idx-1], next[idx] = next[idx], next[idx-1]
							_ = a.store.UpdateSettings(func(st *store.Settings) { st.DriveOrder = next })
						}
						dnBtn := ui.ButtonBase(c.Key("mdo-dn-" + kind.Key)).Width(38).Height(38).Radius(19).Center().Disabled(idx == len(ids)-1).Children(func() {
							ui.Icon(c, MatArrowDown).Size(20, 20).TextColor(s.OnSurfaceVariant)
						})
						if dnBtn.Clicked() {
							next := append([]string(nil), ids...)
							next[idx+1], next[idx] = next[idx], next[idx+1]
							_ = a.store.UpdateSettings(func(st *store.Settings) { st.DriveOrder = next })
						}
					})
				}
			})
		})
	})
}

// =========================================================================
// 7. 直链导出与局域网推送电脑端（1:1 迁移 DownloadLinkDialog.kt + PcRelayClient）
// =========================================================================

func (a *App) renderMobileLinkExportPage(c *ui.Context, p Palette, cfg store.Settings, dark bool) {
	if a.exportLinkItem == nil {
		a.popMobilePage()
		return
	}
	it := *a.exportLinkItem
	if a.pcPushEndpointIn == "" && cfg.PCPushEndpoint != "" {
		a.pcPushEndpointIn = cfg.PCPushEndpoint
		a.pcPushTokenIn = cfg.PCPushToken
	}

	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "下载链接已就绪", func() {
			a.exportLinkItem = nil
			a.popMobilePage()
		}, nil)
		ui.Scroll(c).Grow(1).FillWidth().Padding(4, 16, 28, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				MobileTonalCard(c, p, dark, 22, 16, func() {
					ui.Text(c, it.Name).FontSize(16).Bold().TextColor(p.OnSurface)
					ui.Textf(c, "大小：%s · 来源：%s", FormatBytes(it.Size), it.Platform).FontSize(12).TextColor(p.OnSurfaceVariant)
					if it.URL != "" {
						ui.Box(c).FillWidth().Padding(10).Radius(12).Background(mobileWhitePillColor(p, dark)).Children(func() {
							ui.Text(c, it.URL).FontSize(11).TextColor(p.OnSurfaceVariant)
						})
					}
					if MobileFullPillCTA(c.Key("mexp-dl"), p, "在本机高速下载").Clicked() {
						a.resolveAndEnqueueLocked(it, true, func() {
							a.exportLinkItem = nil
							a.pushMobilePage("")
						})
					}
					if it.URL != "" || (it.Platform != "" && it.ID != "") {
						urlLbl := "复制直链"
						curlLbl := "复制 cURL"
						ariaLbl := "复制 aria2c"
						if it.URL == "" {
							urlLbl = "获取并复制直链"
							curlLbl = "获取并复制 cURL"
							ariaLbl = "获取并复制 aria2c"
						}
						onResolved := func(updated parser.ResolvedItem) {
							a.exportLinkItem = &updated
						}
						ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
							if MobileTonalPillBtn(c.Key("mexp-url"), p, urlLbl).Clicked() {
								a.copyResolvedItemExportLocked(it, exportFormatURL, cfg.GlobalThreads, onResolved)
							}
							if MobileSubtlePillBtn(c.Key("mexp-curl"), p, dark, curlLbl).Clicked() {
								a.copyResolvedItemExportLocked(it, exportFormatCurl, cfg.GlobalThreads, onResolved)
							}
							if MobileSubtlePillBtn(c.Key("mexp-aria2"), p, dark, ariaLbl).Clicked() {
								a.copyResolvedItemExportLocked(it, exportFormatAria2, cfg.GlobalThreads, onResolved)
							}
						})
					}
				})

				// 推送到局域网电脑端（1:1 复刻 PcRelayClient）
				MobileTonalCard(c, p, dark, 22, 16, func() {
					ui.Text(c, "推送到局域网电脑端").FontSize(15).Bold().TextColor(p.OnSurface)
					ui.Text(c, "在电脑端云取「设置 → 浏览器扩展与局域网推送」开启局域网接收，填入地址与配对令牌即可一键推送。").FontSize(12).TextColor(p.OnSurfaceVariant)
					ui.TextInput(c.Key("mexp-pcep"), &a.pcPushEndpointIn).Placeholder("电脑端地址，如 http://192.168.1.10:17890").FillWidth()
					ui.TextInput(c.Key("mexp-pctk"), &a.pcPushTokenIn).Placeholder("配对令牌").FillWidth()
					canPush := strings.TrimSpace(a.pcPushEndpointIn) != "" && (it.URL != "" || (it.Platform != "" && it.ID != ""))
					if MobileTonalPillBtn(c.Key("mexp-push"), p, "保存到配置并立即推送").Disabled(a.pcPushBusy || !canPush).Clicked() {
						ep := strings.TrimRight(strings.TrimSpace(a.pcPushEndpointIn), "/")
						tk := strings.TrimSpace(a.pcPushTokenIn)
						_ = a.store.UpdateSettings(func(s *store.Settings) {
							s.PCPushEndpoint = ep
							s.PCPushToken = tk
						})
						a.pcPushBusy = true
						itCopy := it
						go func() {
							pushItem := itCopy
							if strings.TrimSpace(pushItem.URL) == "" && pushItem.Platform != "" && pushItem.ID != "" {
								_, sec, _ := a.store.AccountSecret(pushItem.Platform)
								rctx, rcancel := context.WithTimeout(context.Background(), 20*time.Second)
								dl, hdrs, rerr := a.resolver.ResolveDownloadLink(rctx, sec, pushItem)
								rcancel()
								if rerr != nil {
									a.mu.Lock()
									a.pcPushBusy = false
									a.setToastLocked("取链失败，无法推送：" + rerr.Error())
									a.mu.Unlock()
									a.invalidate()
									return
								}
								pushItem.URL = dl
								if len(hdrs) > 0 {
									pushItem.Headers = hdrs
								}
								a.mu.Lock()
								a.exportLinkItem = &pushItem
								a.mu.Unlock()
							}
							payload := map[string]any{
								"url":      pushItem.URL,
								"fileName": pushItem.Name,
								"headers":  pushItem.Headers,
								"mode":     "download",
							}
							body, _ := json.Marshal(payload)
							req, err := http.NewRequest(http.MethodPost, ep+"/enqueue", bytes.NewReader(body))
							var msg string
							if err != nil {
								msg = "推送地址无效：" + err.Error()
							} else {
								req.Header.Set("Content-Type", "application/json")
								if tk != "" {
									req.Header.Set("X-YunGet-Token", tk)
								}
								client := &http.Client{Timeout: 10 * time.Second}
								resp, derr := client.Do(req)
								if derr != nil {
									msg = "推送失败：" + derr.Error()
								} else {
									raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
									_ = resp.Body.Close()
									if resp.StatusCode >= 200 && resp.StatusCode < 300 {
										msg = "已成功推送到电脑端云取开始下载"
									} else {
										msg = fmt.Sprintf("电脑端拒绝请求 (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
									}
								}
							}
							a.mu.Lock()
							a.pcPushBusy = false
							a.setToastLocked(msg)
							a.mu.Unlock()
							a.invalidate()
						}()
					}
				})
			})
		})
	})
}

// =========================================================================
// 8. 认证导出与导入（1:1 迁移 ExportAuthDialog / ImportAuthDialog）
// =========================================================================

func (a *App) renderMobileAuthBackupPage(c *ui.Context, p Palette, cfg store.Settings, dark bool) {
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "认证与配置备份", nil, nil)
		ui.Scroll(c).Grow(1).FillWidth().Padding(4, 16, 28, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				MobileTonalCard(c, p, dark, 22, 16, func() {
					ui.Text(c, "导出配置与网盘认证").FontSize(15).Bold().TextColor(p.OnSurface)
					ui.Text(c, "将当前下载策略、分盘并发、书签及加密配置导出为 JSON 文件或复制到剪贴板。").FontSize(12).TextColor(p.OnSurfaceVariant)
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						if MobileTonalPillBtn(c.Key("mabk-file"), p, "导出到下载目录").Grow(1).Clicked() {
							if raw, err := a.store.ExportConfigJSON(); err == nil {
								outPath := filepath.Join(cfg.DownloadDir, "yunget-config-backup.json")
								_ = os.MkdirAll(cfg.DownloadDir, 0o755)
								if err := os.WriteFile(outPath, []byte(raw), 0o600); err != nil {
									a.authBackupStatus = "写入失败：" + err.Error()
								} else {
									a.authBackupStatus = "已导出至：" + outPath
									a.setToastLocked("配置备份已导出")
								}
							}
						}
						if MobileSubtlePillBtn(c.Key("mabk-cp"), p, dark, "复制 JSON").Clicked() {
							if raw, err := a.store.ExportConfigJSON(); err == nil {
								mygo.Clipboard.WriteText(raw)
								a.authBackupStatus = "已复制配置备份 JSON 到剪贴板"
								a.setToastLocked("已复制备份 JSON")
							}
						}
					})
				})

				MobileTonalCard(c, p, dark, 22, 16, func() {
					ui.Text(c, "导入配置与备份恢复").FontSize(15).Bold().TextColor(p.OnSurface)
					ui.TextArea(c.Key("mabk-in"), &a.authBackupInput).Placeholder("粘贴备份 JSON 内容…").Height(130)
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						if MobileSubtlePillBtn(c.Key("mabk-paste"), p, dark, "从剪贴板粘贴").Clicked() {
							if txt := mygo.Clipboard.ReadText(); strings.TrimSpace(txt) != "" {
								a.authBackupInput = txt
							}
						}
						if MobileTonalPillBtn(c.Key("mabk-imp"), p, "立即导入恢复").Disabled(strings.TrimSpace(a.authBackupInput) == "").Grow(1).Clicked() {
							if err := a.store.ImportConfigJSON(a.authBackupInput); err != nil {
								a.authBackupStatus = "导入失败：" + err.Error()
							} else {
								a.authBackupStatus = "配置已成功导入并生效"
								a.authBackupInput = ""
								a.setToastLocked("配置已恢复")
							}
						}
					})
					if a.authBackupStatus != "" {
						ui.Text(c, a.authBackupStatus).FontSize(12).TextColor(p.Primary)
					}
				})

				MobileTonalCard(c, p, dark, 20, 12, func() {
					if MobileNavRow(c, p, "mabk-wd", IconCloud, "前往 WebDAV 云端加密同步", "跨设备同步") {
						a.pushMobilePage("webdav")
					}
				})
			})
		})
	})
}

// =========================================================================
// 9. 检查更新详情页（1:1 迁移 UpdateDialog.kt）
// =========================================================================

func (a *App) renderMobileUpdatePage(c *ui.Context, p Palette, dark bool) {
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "检查更新", nil, nil)
		ui.Scroll(c).Grow(1).FillWidth().Padding(4, 16, 28, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				MobileTonalCard(c, p, dark, 22, 16, func() {
					ui.Text(c, "当前版本：YunGet v"+version.Current).FontSize(16).Bold().TextColor(p.OnSurface)
					ui.Text(c, "发布通道：GitHub Releases & 官方加速站点").FontSize(12).TextColor(p.OnSurfaceVariant)
					if a.checkingUpdate {
						ui.Progress(c, -1).Label("正在从 GitHub 检查最新版本…")
					}
					if a.updateStatus != "" {
						ui.Box(c).FillWidth().Padding(12).Radius(14).Background(mobileWhitePillColor(p, dark)).Children(func() {
							ui.Text(c, a.updateStatus).FontSize(13).TextColor(p.Primary)
						})
					}
					if a.updateResult != nil && a.updateResult.HasUpdate && a.updateResult.Latest != nil {
						rel := a.updateResult.Latest
						ui.Column(c).FillWidth().Padding(12).Gap(6).Radius(14).Background(mobileWhitePillColor(p, dark)).Children(func() {
							ui.Textf(c, "发现新版本：v%s", rel.Version).FontSize(14).Bold().TextColor(p.Primary)
							if a.updateResult.SelectedAsset != nil {
								as := a.updateResult.SelectedAsset
								ui.Textf(c, "安装包：%s（%s）", as.Name, FormatBytes(as.Size)).FontSize(12).TextColor(p.OnSurfaceVariant)
							}
							if strings.TrimSpace(rel.Summary) != "" {
								ui.Text(c, rel.Summary).FontSize(12).TextColor(p.OnSurfaceVariant)
							}
						})
						if a.updateDownloading {
							pr := a.updateProgress
							stage := pr.Stage
							if stage == "" {
								stage = "正在下载更新包…"
							}
							ui.Text(c, stage).FontSize(12).Bold().TextColor(p.Primary)
							if pr.Total > 0 {
								ui.Progress(c, float64(pr.Downloaded)/float64(pr.Total)).Label(fmt.Sprintf("%s / %s", FormatBytes(pr.Downloaded), FormatBytes(pr.Total)))
							} else {
								ui.Progress(c, -1).Label(FormatBytes(pr.Downloaded))
							}
						}
						if a.updateDownloadErr != "" {
							ui.Text(c, a.updateDownloadErr).FontSize(12).TextColor(p.Error)
						}
					}
					if MobileFullPillCTA(c.Key("mupd-chk"), p, "立即检查新版本").Disabled(a.checkingUpdate || a.updateDownloading).Clicked() {
						a.checkUpdateLocked()
					}
					if runtime.GOOS == "windows" && a.updateResult != nil && a.updateResult.HasUpdate && a.updateResult.SelectedAsset != nil {
						if a.updateDownloading {
							if MobileSubtlePillBtn(c.Key("mupd-cancel"), p, dark, "取消下载更新").FillWidth().Clicked() {
								a.cancelInAppUpdateLocked()
							}
						} else {
							if MobileFullPillCTA(c.Key("mupd-apply"), p, "一键下载并应用更新").Clicked() {
								a.startInAppUpdateLocked()
							}
						}
					}
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						if MobileTonalPillBtn(c.Key("mupd-web"), p, "打开官网下载").Grow(1).Clicked() {
							_ = platform.OpenURL("https://yunget.yunl.us.ci/")
						}
						if MobileSubtlePillBtn(c.Key("mupd-gh"), p, dark, "GitHub Release").Grow(1).Clicked() {
							_ = platform.OpenURL("https://github.com/jiayuxuan123/YunGet/releases")
						}
					})
				})
				MobileTonalCard(c, p, dark, 20, 14, func() {
					ui.Text(c, "官方公告与社区动态").FontSize(14).Bold().TextColor(p.OnSurface)
					if MobileNavRow(c, p, "mupd-comm", IconLink, "访问云取社区查看更新说明", community.BaseURL) {
						a.pushMobilePage("community")
					}
				})
			})
		})
	})
}
