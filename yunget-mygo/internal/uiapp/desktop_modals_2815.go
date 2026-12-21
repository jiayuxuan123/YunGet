package uiapp

import (
	"fmt"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

var (
	deskBlock = navIcon(`<circle cx="12" cy="12" r="9"/><path d="M5.6 5.6l12.8 12.8"/>`)
	deskHeart = navIcon(`<path d="M12 20.5S4 15.2 4 9.5A4.5 4.5 0 0 1 12 6.8a4.5 4.5 0 0 1 8 2.7c0 5.7-8 11-8 11Z"/>`)
	deskStar  = navIcon(`<path d="M12 3l2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1-4.4-4.3 6.1-.9Z"/>`)
	deskChevR = navIcon(`<path d="M9 6l6 6-6 6"/>`)
	deskTune  = navIcon(`<path d="M4 7h10M18 7h2M4 17h4M12 17h8"/><circle cx="16" cy="7" r="2"/><circle cx="10" cy="17" r="2"/>`)
	deskGuard = navIcon(`<path d="M12 3l7 3v5c0 4.5-3 8.2-7 9.8C8 19.2 5 15.5 5 11V6Z"/><path d="M9 12l2 2 4-4"/>`)
	deskWrench = navIcon(`<path d="M14.7 6.3a4.5 4.5 0 0 0-5.8 5.8L4 17l3 3 4.9-4.9a4.5 4.5 0 0 0 5.8-5.8l-2.5 2.5-2.5-2.5Z"/>`)
)

func (a *App) closeWhatsNewLocked() {
	a.showWhatsNew = false
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.LastSeenWhatsNewVersion = version.Current
	})
}

// renderDesktop2815Modals 渲染 2.8.15 新增的 BiliPai 风格「更新内容」弹窗与「赞助与求星标」弹窗。
func (a *App) renderDesktop2815Modals(c *ui.Context, p Palette, cfg store.Settings) bool {
	if a.showWhatsNew {
		a.renderWhatsNewModal(c, p)
		return true
	}
	if a.showSupport {
		a.renderSupportModal(c, p, cfg)
		return true
	}
	return false
}

func (a *App) renderWhatsNewModal(c *ui.Context, p Palette) {
	scrim := ui.RGBA(8, 12, 20, 175)
	if !p.Dark {
		scrim = ui.RGBA(16, 24, 40, 108)
	}
	panelBg := p.Surface
	if p.Dark {
		panelBg = p.SurfaceContainer
	}
	ui.Box(c.Key("whatsnew-scrim")).Absolute().Fill().Background(scrim).Center().Padding(24).Children(func() {
		ui.Column(c.Key("whatsnew-card")).Width(504).Padding(24).Radius(16).Background(panelBg).Gap(12).Children(func() {
			// 顶部标题栏：左标题 + 右版本号
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "更新内容").FontSize(21).Bold().TextColor(p.OnSurface)
				ui.Box(c).Grow(1)
				ui.Text(c, "v"+version.Current).FontSize(14).Bold().TextColor(p.OnSurfaceVariant)
			})
			HDivider(c, p)

			type wnItem struct {
				key   string
				icon  *ui.SVG
				title string
				desc  string
				click func()
			}
			items := []wnItem{
				{
					key:   "wn-claude",
					icon:  deskBlock,
					title: "项目声明：正式拒绝 Claude 参与本项目",
					desc:  "云取与 TurboDL 双仓均坚持 CLAUDE.md、PR 贡献保证与附加条款，正式拒绝 Claude 参与代码贡献；项目由维护者与 DeepSeek、ChatGPT、Gemini 协作打磨。",
				},
				{
					key:   "wn-support",
					icon:  deskHeart,
					title: "支持作者继续打磨应用",
					desc:  "如果云取对你有帮助，欢迎在赞赏页面支持维护，或前往 GitHub 点亮星标。",
					click: func() {
						a.closeWhatsNewLocked()
						a.showSupport = true
					},
				},
				{
					key:   "wn-yunui",
					icon:  deskStar,
					title: "YunUI 0.7.0 纯中性视觉焕新：告别灰蓝雾与套娃边框",
					desc:  "浅色采用纯中性浅灰底 + 无框纯白卡片，深色升级极净炭黑与清晰抬升层级，全面提升主/次按钮对比度；Android 端同步全量接入统一弹簧转场与预测性返回。",
					click: func() {
						a.closeWhatsNewLocked()
						a.currentTab = TabSettings
						a.desktopSettingsFilter = "外观与通知"
					},
				},
				{
					key:   "wn-engine",
					icon:  deskGauge,
					title: "TurboDL v0.6.4 引擎升级：修复 60%~70% 尾段掉速、WAL 缩 6.1×",
					desc:  "修复高并发任务后半程线程衰减掉速问题（32 线程锁稳至 80%+）；新增引擎级共享 4 MiB Slab 缓冲池、跨任务 CURL 句柄复用、写入队列背压与 SQLite WAL 自动截断。",
				},
				{
					key:   "wn-batch",
					icon:  deskTune,
					title: "2.9 前瞻：混合多链接智能预检与桌面端写盘/内存瘦身",
					desc:  "支持粘贴多平台杂糅文本自动提取去重、独立绑定提取码不串码；持久化存储新增 SHA-256 脏检测、300ms 写盘防抖、速度历史切片防泄漏与启动异步清理过期更新缓存。",
					click: func() {
						a.closeWhatsNewLocked()
						a.currentTab = TabResolve
					},
				},
				{
					key:   "wn-delta",
					icon:  deskGuard,
					title: "YGDP 增量差分升级（缩小 3.11×）与启动查更修复",
					desc:  "升级 128B 锚点与 OP_DIFF 增量编码，Windows 差分更新包体积直降 67.9%；同步修复启动自动检查更新期间手动点击「检查更新」被静默吞掉的问题。",
					click: func() {
						a.closeWhatsNewLocked()
						a.currentTab = TabSettings
						a.desktopSettingsFilter = "备份与迁移"
					},
				},
				{
					key:   "wn-fixes",
					icon:  deskWrench,
					title: "夸克临时目录清理、移动云盘 c139 与 Android 真机故障修复",
					desc:  "PC 端夸克/UC 提取直链失败后立即清理残留临时转存目录；修复中国移动云盘新版链接识别误下网页；Android 同步修复 Snackbar 查更死锁、迁移页状态栏灰条、滑页卡死与 115 403。",
				},
			}

			ui.Scroll(c.Key("wn-scroll")).FillWidth().MaxHeight(460).Children(func() {
				ui.Column(c).FillWidth().Gap(0).Children(func() {
					for idx, it := range items {
						entry := it
						rowBody := func() {
							ui.Row(c).FillWidth().Padding(11, 4).Gap(12).AlignItems(ui.Start).Children(func() {
								ui.Box(c).Padding(2, 0, 0, 0).Children(func() {
									ui.Icon(c, entry.icon).Size(19, 19).TextColor(p.OnSurfaceVariant)
								})
								ui.Column(c).Grow(1).Gap(3).Children(func() {
									ui.Text(c, entry.title).FontSize(14).Bold().TextColor(p.OnSurface)
									ui.Text(c, entry.desc).FontSize(12.5).TextColor(p.OnSurfaceVariant)
								})
								if entry.click != nil {
									ui.Box(c).Padding(2, 0, 0, 0).Children(func() {
										ui.Icon(c, deskChevR).Size(17, 17).TextColor(p.OnSurfaceVariant)
									})
								}
							})
						}
						if entry.click != nil {
							if ui.ButtonBase(c.Key(entry.key)).FillWidth().Radius(10).Background(ui.Transparent).HoverBackground(p.SurfaceContainerHigh).Children(rowBody).Clicked() {
								entry.click()
							}
						} else {
							ui.Box(c.Key(entry.key)).FillWidth().Children(rowBody)
						}
						if idx < len(items)-1 {
							HDivider(c, p)
						}
					}
				})
			})

			HDivider(c, p)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("共 %d 项更新 · 滚轮向下可查看全部详情", len(items))).FontSize(11.5).TextColor(p.OnSurfaceVariant)
			})
			if ui.ButtonBase(c.Key("wn-close")).FillWidth().Height(42).Radius(10).Center().Background(p.SurfaceContainerHigh).HoverBackground(p.SurfaceContainerHighest).Children(func() {
				ui.Text(c, "关闭").FontSize(14).Bold().TextColor(p.OnSurface)
			}).Clicked() {
				a.closeWhatsNewLocked()
			}
		})
	})
}

func (a *App) renderSupportModal(c *ui.Context, p Palette, cfg store.Settings) {
	scrim := ui.RGBA(8, 12, 20, 175)
	if !p.Dark {
		scrim = ui.RGBA(16, 24, 40, 108)
	}
	panelBg := p.Surface
	if p.Dark {
		panelBg = p.SurfaceContainer
	}
	ui.Box(c.Key("support-scrim")).Absolute().Fill().Background(scrim).Center().Padding(20).Children(func() {
		ui.Column(c.Key("support-card")).Width(504).Padding(22).Radius(16).Background(panelBg).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "支持开发与求星标").FontSize(20).Bold().TextColor(p.OnSurface)
				ui.Box(c).Grow(1)
				ui.Text(c, "v"+version.Current).FontSize(13).TextColor(p.OnSurfaceVariant)
			})
			ui.Text(c, "云取一直免费、开源且无广告。若对你有帮助，欢迎扫码赞赏，或前往 GitHub 点亮 Star 支持维护。").FontSize(13).TextColor(p.OnSurfaceVariant)

			// 1. 求赞助（微信 / 支付宝赞赏码，扁平无套娃底框）
			SegmentedControl(c, p, []SegmentOption{
				{Key: "sup-wx", Label: "微信赞赏", Selected: a.supportTab == 0, OnSelect: func() { a.supportTab = 0 }},
				{Key: "sup-ali", Label: "支付宝赞赏", Selected: a.supportTab == 1, OnSelect: func() { a.supportTab = 1 }},
			})
			qrKey := "weixin_qr"
			qrHint := "微信扫一扫赞赏支持"
			if a.supportTab == 1 {
				qrKey = "alipay_qr"
				qrHint = "支付宝扫一扫赞赏支持"
			}
			ui.Column(c).FillWidth().Padding(4, 0).AlignItems(ui.Center).Gap(6).Children(func() {
				if img := loadMobileImage(qrKey); img != nil {
					ui.Box(c).Width(176).Height(176).Radius(12).Background(ui.RGB(255, 255, 255)).Padding(6).Center().Children(func() {
						ui.Image(c, img).Fit(ui.Contain).Width(164).Height(164)
					})
				} else {
					ui.Text(c, "请访问官网支持页获取赞赏码").FontSize(13).TextColor(p.OnSurfaceVariant)
				}
				ui.Text(c, qrHint).FontSize(12).TextColor(p.OnSurfaceVariant)
			})

			HDivider(c, p)

			// 2. 求星标（紧贴求赞助下方）
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, deskStar).Size(18, 18).TextColor(p.Primary)
					ui.Text(c, "免费支持 · 点亮 GitHub 星标").FontSize(15).Bold().TextColor(p.OnSurface)
				})
				ui.Text(c, "不方便赞赏也没关系，给开源仓库点一颗 Star 同样是对项目最大的鼓励。").FontSize(12).TextColor(p.OnSurfaceVariant)
				starRow := func(key, name, repo, link string) {
					ui.Row(c).FillWidth().Padding(9, 12).Radius(10).Background(p.SurfaceContainerLow).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, name).FontSize(14).Bold().TextColor(p.OnSurface)
							ui.Text(c, repo).FontSize(12).TextColor(p.OnSurfaceVariant)
						})
						if TonalButton(c.Key(key), p, "去点星标").Clicked() {
							_ = platform.OpenURL(link)
						}
					})
				}
				starRow("sup-star-yg", "云取 YunGet", "github.com/jiayuxuan123/YunGet", "https://github.com/jiayuxuan123/YunGet")
				starRow("sup-star-tdl", "TurboDL 下载引擎", "github.com/jiayuxuan123/TurboDL", "https://github.com/jiayuxuan123/TurboDL")
			})

			ui.Text(c, fmt.Sprintf("云取 v%s · 由维护者与 DeepSeek、ChatGPT、Gemini 协作打磨", version.Current)).FontSize(11).TextColor(p.OnSurfaceVariant)
			if ui.ButtonBase(c.Key("sup-close-x")).FillWidth().Height(40).Radius(10).Center().Background(p.SurfaceContainerHigh).HoverBackground(p.SurfaceContainerHighest).Children(func() {
				ui.Text(c, "关闭").FontSize(14).Bold().TextColor(p.OnSurface)
			}).Clicked() {
				a.showSupport = false
			}
		})
	})
}
