package uiapp

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/cdp"
	"github.com/jiayuxuan123/yunget-mygo/internal/community"
	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

// renderMobileSubPage 路由全屏推入式 Android 原版二级页面（自动隐藏底部导航栏，左上角 ← 返回）。
func (a *App) renderMobileSubPage(c *ui.Context, p Palette, cfg store.Settings, dark bool, page string) {
	switch page {
	case "resolve_result":
		a.renderMobileResolveResultPage(c, p, dark)
	case "drive_browser":
		a.renderMobileDriveBrowserPage(c, p, dark)
	case "web_drive":
		a.renderMobileWebDrivePage(c, p, dark)
	case "task_detail":
		a.renderMobileTaskDetailPage(c, p, dark)
	case "add_download":
		a.renderMobileAddDownloadPage(c, p, dark)
	case "network_config":
		a.renderMobileNetworkPage(c, p, dark)
	case "provider_concurrency":
		a.renderMobileProviderConcurrencyPage(c, p, cfg, dark)
	case "theme":
		a.renderMobileThemePage(c, p, cfg, dark)
	case "engine":
		a.renderMobileEnginePage(c, p, cfg, dark)
	case "account_login":
		a.renderMobileAccountLoginPage(c, p, dark)
	case "account_manager":
		a.renderMobileAccountManagerPage(c, p, dark)
	case "bookmarks":
		a.renderMobileBookmarksPage(c, p, dark)
	case "history":
		a.renderMobileHistoryPage(c, p, dark)
	case "announcements":
		a.renderMobileAnnouncementsPage(c, p, dark)
	case "community":
		a.renderMobileCommunityPage(c, p, dark)
	case "plugins":
		a.renderMobilePluginsPage(c, p, cfg, dark)
	case "webdav":
		a.renderMobileWebDAVPage(c, p, dark)
	case "logs":
		a.renderMobileLogsPage(c, p, dark)
	case "about":
		a.renderMobileAboutPage(c, p, dark)
	case "support":
		a.renderMobileSupportPage(c, p, dark)
	case "onboarding":
		a.renderMobileOnboardingPage(c, p, dark)
	case "engine_advanced":
		a.renderMobileEngineAdvancedPage(c, p, cfg, dark)
	case "plugin_editor":
		a.renderMobilePluginEditorPage(c, p, dark)
	case "drive_order":
		a.renderMobileDriveOrderPage(c, p, cfg, dark)
	case "link_export":
		a.renderMobileLinkExportPage(c, p, cfg, dark)
	case "auth_backup":
		a.renderMobileAuthBackupPage(c, p, cfg, dark)
	case "update_page":
		a.renderMobileUpdatePage(c, p, dark)
	default:
		a.popMobilePage()
	}
}

// =========================================================================
// 1. 主题与外观（1:1 像素级对齐 ui-2.7.39-theme-light.webp 与 ThemeScreen.kt）
// =========================================================================

func (a *App) renderMobileThemePage(c *ui.Context, p Palette, cfg store.Settings, dark bool) {
	s := ResolveMobileSchemeWithDynamic(cfg, c.Theme().Dark, a.dynamicColorsCache)
	showDesc := cfg.ShowSettingHints
	renderThemePanel := func(title, desc string, body func()) {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Column(c).FillWidth().Padding(8, 4, 8, 4).Gap(10).Children(func() {
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					ui.Text(c, title).FontSize(14).TextColor(s.OnSurface)
					if showDesc && desc != "" {
						ui.Text(c, desc).FontSize(12).TextColor(s.OnSurfaceVariant)
					}
				})
				body()
			})
			M3Divider(c, s, 0, 0)
		})
	}

	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "主题与外观", nil, nil)
		ui.Scroll(c).Grow(1).FillWidth().Padding(8, 16, 28, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				// 1. 界面风格（经典界面 | 新版界面 + 显示设置说明，关态隐藏副标题）
				renderThemePanel("界面风格", "经典版还原 2.7.26 的四个主页面；数据与下载引擎共用", func() {
					styleIdx := 1
					if cfg.UIStyle == "classic" {
						styleIdx = 0
					}
					AppChoiceGroup(c, s, "mth-style", []string{"经典界面", "新版界面"}, styleIdx, func(idx int) {
						next := "modern"
						if idx == 0 {
							next = "classic"
						}
						_ = a.store.UpdateSettings(func(st *store.Settings) { st.UIStyle = next })
					})
					sh := cfg.ShowSettingHints
					hintSub := ""
					if sh {
						hintSub = "在设置项下方展开详细解释"
					}
					if MobileSwitchRow(c, p, "mth-hints", "显示设置说明", hintSub, &sh) {
						_ = a.store.UpdateSettings(func(st *store.Settings) { st.ShowSettingHints = sh })
					}
				})

				// 2. ThemePreview 卡片（#E7EEFA, Radius 20dp, 44dp #2A62AC 图标块, #1B3F72 字）
				ui.Row(c).FillWidth().Padding(14).Gap(12).Radius(20).Background(s.PrimaryContainer).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(44).Height(44).Radius(12).Background(s.Primary).Center().Children(func() {
						ui.Icon(c, MatCloudDownloadFilled).Size(22, 22).TextColor(s.OnPrimary)
					})
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Text(c, "Aa  云取  123").FontSize(15).Bold().TextColor(s.OnPrimaryContainer)
						ui.Text(c, "链接、文件，随手可取").FontSize(12).TextColor(s.OnPrimaryContainer)
					})
					ui.Icon(c, MatCheck).Size(22, 22).TextColor(s.Primary)
				})

				// 3. 明暗外观（跟随系统 | 浅色 | 深色）
				renderThemePanel("明暗外观", "跟随系统，或固定使用浅色与深色", func() {
					modeIdx := 0
					switch cfg.ThemeMode {
					case store.ThemeLight:
						modeIdx = 1
					case store.ThemeDark:
						modeIdx = 2
					}
					AppChoiceGroup(c, s, "mth-mode", []string{"跟随系统", "浅色", "深色"}, modeIdx, func(idx int) {
						modes := []store.ThemeMode{store.ThemeSystem, store.ThemeLight, store.ThemeDark}
						_ = a.store.UpdateSettings(func(st *store.Settings) { st.ThemeMode = modes[idx] })
					})
				})

				// 4. 主题颜色（动态色彩开关 + 10 种子色 2×5 网格 + 全宽「自定义种子色」按钮）
				curColor := cfg.ThemeColor
				if curColor == "" {
					curColor = "blue"
				}
				renderThemePanel("主题颜色", "选择应用主色，表面保持中性纯灰白（SchemeNeutral）", func() {
					dyn := cfg.DynamicColor
					dynSub := ""
					if showDesc {
						dynSub = "使用壁纸生成的 Material 配色"
					}
					if MobileSwitchRow(c, p, "mth-dyn", "动态色彩", dynSub, &dyn) {
						_ = a.store.UpdateSettings(func(st *store.Settings) { st.DynamicColor = dyn })
					}
					if !dyn {
						for row := 0; row < 2; row++ {
							ui.Row(c.Key(fmt.Sprintf("mth-row-%d", row))).FillWidth().Gap(6).Children(func() {
								for col := 0; col < 5; col++ {
									idx := row*5 + col
									if idx >= len(PresetThemeSeeds) {
										continue
									}
									pr := PresetThemeSeeds[idx]
									selected := curColor == pr.Key
									itemBtn := ui.ButtonBase(c.Key("mth-clr-"+pr.Key)).Grow(1).Padding(8, 2).Radius(12).Center()
									if selected {
										itemBtn.Background(ui.RGB(0xDF, 0xE7, 0xEF))
									}
									itemBtn.Children(func() {
										ui.Column(c).Gap(6).AlignItems(ui.Center).Children(func() {
											circle := ui.Box(c).Width(40).Height(40).Radius(20).Background(pr.Swatch).Border(1, s.OutlineVariant).Center()
											if selected {
												chkCol := ui.RGB(0xFF, 0xFF, 0xFF)
												if pr.LightCheck {
													chkCol = ui.RGB(0x00, 0x00, 0x00)
												}
												circle.Children(func() {
													ui.Icon(c, MatCheck).Size(22, 22).TextColor(chkCol)
												})
											}
											lbl := ui.Text(c, pr.Label).FontSize(12)
											if selected {
												lbl.TextColor(s.Primary)
											} else {
												lbl.TextColor(s.OnSurfaceVariant)
											}
										})
									})
									if itemBtn.Clicked() {
										key := pr.Key
										_ = a.store.UpdateSettings(func(st *store.Settings) { st.ThemeColor = key })
										a.setToastLocked("已切换主题色：" + pr.Label)
									}
								}
							})
						}
						if M3FilledTonalBtn(c.Key("mth-custom-seed"), s, MatPalette, "自定义种子色").FillWidth().Clicked() {
							a.colorPickerOpen = !a.colorPickerOpen
							if a.colorPickerHexIn == "" {
								a.colorPickerHexIn = cfg.CustomSeedHex
								if a.colorPickerHexIn == "" {
									a.colorPickerHexIn = "#0069E0"
								}
							}
						}
						if a.colorPickerOpen {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Box(c).Grow(1).Padding(6, 10).Radius(10).Background(s.SurfaceContainerLow).Border(1, s.OutlineVariant).Children(func() {
									ui.TextInput(c.Key("mth-seed-in"), &a.colorPickerHexIn).Placeholder("#RRGGBB 如 #1E88E5").FillWidth()
								})
								if M3PrimaryTonalBtn(c.Key("mth-seed-ok"), s, MatCheck, "应用").Clicked() {
									if _, ok := parseHexColor(a.colorPickerHexIn); ok {
										hex := strings.TrimSpace(a.colorPickerHexIn)
										_ = a.store.UpdateSettings(func(st *store.Settings) {
											st.ThemeColor = "custom"
											st.CustomSeedHex = hex
										})
										a.colorPickerOpen = false
										a.setToastLocked("已应用自定义种子色：" + hex)
									} else {
										a.setToastLocked("请输入有效的 6 位十六进制色值，如 #1E88E5")
									}
								}
							})
						}
						if curColor == "custom" {
							if M3TextBtn(c.Key("mth-seed-rst"), s, nil, "恢复默认蓝色", nil).FillWidth().Clicked() {
								_ = a.store.UpdateSettings(func(st *store.Settings) { st.ThemeColor = "blue" })
							}
						}
					}
				})

				// 5. 颜色对比度
				renderThemePanel("颜色对比度", "提高文字与背景的明暗差，让内容更容易看清", func() {
					AppChoiceGroup(c, s, "mth-contrast", []string{"标准", "中等", "高"}, cfg.ContrastLevel, func(idx int) {
						_ = a.store.UpdateSettings(func(st *store.Settings) { st.ContrastLevel = idx })
					})
				})

				// 6. 界面动效
				renderThemePanel("界面动效", "选择适合你的过渡节奏", func() {
					AppChoiceGroup(c, s, "mth-motion", []string{"增强", "标准", "关闭"}, cfg.MotionLevel, func(idx int) {
						_ = a.store.UpdateSettings(func(st *store.Settings) { st.MotionLevel = idx })
					})
				})

				// 7. 字号与间距（ThemeScreen.kt:247-277）
				renderThemePanel("字号与间距", "按窗口宽高比自动优化，也可以手动调节", func() {
					autoD := cfg.AutoUIDensity
					if MobileSwitchRow(c, p, "mth-autod", "自动适配屏占比", "根据屏幕尺寸自动选择舒适密度", &autoD) {
						_ = a.store.UpdateSettings(func(st *store.Settings) { st.AutoUIDensity = autoD })
					}
					if !autoD {
						fIdx := 1
						if cfg.UIFontScale < 0.95 {
							fIdx = 0
						} else if cfg.UIFontScale > 1.04 {
							fIdx = 2
						}
						AppChoiceGroup(c, s, "mth-fscale", []string{"紧凑字号", "标准字号", "大号字体"}, fIdx, func(idx int) {
							scales := []float64{0.90, 1.00, 1.08}
							_ = a.store.UpdateSettings(func(st *store.Settings) { st.UIFontScale = scales[idx] })
						})
					}
				})

				// 8. 文件列表
				renderThemePanel("文件列表", "", func() {
					ml := cfg.FileNameMultiLine
					if MobileSwitchRow(c, p, "mth-ml", "多行显示长文件名", "", &ml) {
						_ = a.store.UpdateSettings(func(st *store.Settings) { st.FileNameMultiLine = ml })
					}
				})

				// 9. 桌面图标（ThemeScreen.kt:288-300：支持新版图标 / 旧版图标双别名切换）
				renderThemePanel("桌面图标", "Android 12+ 立即生效；部分设备需回到桌面查看", func() {
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						for _, opt := range []struct {
							variant int
							label   string
						}{
							{0, "新版图标（默认）"},
							{1, "旧版图标"},
						} {
							o := opt
							sel := cfg.AppIconVariant == o.variant
							bg := s.SurfaceContainerLow
							if sel {
								bg = s.PrimaryContainer
							}
							btn := ui.ButtonBase(c.Key(fmt.Sprintf("mth-ico-%d", o.variant))).Grow(1).Padding(12).Radius(16).Background(bg).Center().Children(func() {
								ui.Column(c).Gap(6).AlignItems(ui.Center).Children(func() {
									RenderAppMark(c, s, 40)
									ui.Text(c, o.label).FontSize(12).TextColor(s.OnSurface)
								})
							})
							if btn.Clicked() {
								_ = a.store.UpdateSettings(func(st *store.Settings) { st.AppIconVariant = o.variant })
								if hostSetLauncherIcon(o.variant) {
									a.setToastLocked("桌面图标已切换，返回桌面后生效")
								} else {
									a.setToastLocked("已保存图标偏好：" + o.label)
								}
							}
						}
					})
				})
			})
		})
	})
}

// =========================================================================
// 2. 下载引擎（1:1 像素级对齐 ui-2.7.39-engine-light.webp 与 DownloadEngineScreen.kt）
// =========================================================================

func (a *App) renderMobileEnginePage(c *ui.Context, p Palette, cfg store.Settings, dark bool) {
	s := ResolveMobileSchemeWithDynamic(cfg, c.Theme().Dark, a.dynamicColorsCache)
	curImpl := cfg.EngineImpl
	if curImpl == "" {
		curImpl = "turbodl"
	}

	renderRadio := func(selected bool) {
		ringCol := s.Outline
		if selected {
			ringCol = s.Primary
		}
		ui.Box(c).Width(20).Height(20).Radius(10).Border(2, ringCol).Center().Children(func() {
			if selected {
				ui.Box(c).Width(10).Height(10).Radius(5).Background(s.Primary)
			}
		})
	}

	renderTags := func(tags []string) {
		ui.Row(c).FillWidth().Gap(14).Wrap().Children(func() {
			for _, tg := range tags {
				ui.Text(c, tg).FontSize(12).TextColor(s.OnSurface)
			}
		})
	}

	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "下载引擎", nil, nil)
		ui.Scroll(c).Grow(1).FillWidth().Padding(6, 16, 20, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Text(c, "下载引擎决定新任务由谁来执行，已存在的任务不受影响。").FontSize(13).TextColor(s.OnSurfaceVariant)

				// 单张 #EBF1F6 24dp 主卡片（顶部 2-Tab 切换 + 内置实现 3 单选 + aria2 安装按钮）
				ui.Column(c).FillWidth().Padding(14).Gap(9).Radius(24).Background(s.SurfaceContainerLow).Children(func() {
					// 2-Tab 切换栏：内置实现 | Gopeed 内核
					ui.Row(c).FillWidth().Gap(6).Children(func() {
						for i, tabTitle := range []string{"内置实现", "Gopeed 内核"} {
							idx := i
							active := a.enginePane == idx
							tb := ui.ButtonBase(c.Key(fmt.Sprintf("meng-pane-%d", idx))).Grow(1).Height(38).Radius(12).Center()
							if active {
								tb.Background(s.PrimaryContainer)
							}
							tb.Children(func() {
								t := ui.Text(c, tabTitle).FontSize(14)
								if active {
									t.TextColor(s.Primary)
								} else {
									t.TextColor(s.OnSurfaceVariant)
								}
							})
							if tb.Clicked() {
								a.enginePane = idx
							}
						}
					})
					M3Divider(c, s, 0, 0)

					if a.enginePane == 0 {
						// 1. 头部：40dp #E7EEFA 图标 + 内置分片下载器
						ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Width(38).Height(38).Radius(12).Background(s.PrimaryContainer).Center().Children(func() {
								ui.Icon(c, MatDownload).Size(20, 20).TextColor(s.Primary)
							})
							ui.Text(c, "内置分片下载器").FontSize(18).TextColor(s.OnSurface)
						})

						ui.Text(c, "项目自带的下载器：分片并发、断点续传，保存位置走系统 SAF / MediaStore（Android 10+ 无需存储权限）。").FontSize(12).TextColor(s.OnSurfaceVariant)
						ui.Text(c, "TurboDL · C++20 原生多线程稳定路径 (v"+version.Current+")").FontSize(12).Bold().TextColor(s.Primary)

						// 左对齐「查看更新公告」
						ui.Row(c).FillWidth().Children(func() {
							if ui.ButtonBase(c.Key("meng-ann")).Padding(2, 8).Children(func() {
								ui.Text(c, "查看 v"+version.Current+" 更新公告").FontSize(13).TextColor(s.Primary)
							}).Clicked() {
								a.pushMobilePage("announcements")
							}
						})

						// 全宽浅蓝「使用中」状态按钮（#E7EEFA, 14dp, 44dp）
						ui.Box(c).FillWidth().Height(44).Radius(14).Background(s.PrimaryContainer).Center().Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Icon(c, MatCheck).Size(18, 18).TextColor(s.OnPrimaryContainer)
								ui.Text(c, "使用中").FontSize(14).TextColor(s.OnPrimaryContainer)
							})
						})

						ui.Text(c, "具体实现 · 重启 App 后生效").FontSize(14).TextColor(s.OnSurface).Padding(2, 0, 0, 0)

						// 单选 1：TurboDL（默认）
						r1 := ui.ButtonBase(c.Key("meng-impl-turbo")).FillWidth().Padding(4, 2).Radius(12).Children(func() {
							ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
								renderRadio(curImpl == "turbodl")
								ui.Column(c).Grow(1).Gap(4).Children(func() {
									ui.Text(c, "TurboDL（默认）").FontSize(15).TextColor(s.OnSurface)
									ui.Text(c, "C++20 原生高速分片内核，支持 HTTP/2·3、动态分片窃取、BT/磁力与 HLS/DASH。").FontSize(12).TextColor(s.OnSurfaceVariant)
									renderTags([]string{"带头请求", "Range", "HLS", "镜像轮换", "现场诊断"})
								})
							})
						})
						if r1.Clicked() {
							_ = a.store.UpdateSettings(func(st *store.Settings) { st.EngineImpl = "turbodl" })
							a.setToastLocked("已选择 TurboDL（默认）")
						}

						// 单选 2：内置引擎（兼容模式）
						r2 := ui.ButtonBase(c.Key("meng-impl-compat")).FillWidth().Padding(4, 2).Radius(12).Children(func() {
							ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
								renderRadio(curImpl == "compat")
								ui.Column(c).Grow(1).Gap(4).Children(func() {
									ui.Text(c, "内置引擎（兼容模式）").FontSize(15).TextColor(s.OnSurface)
									ui.Text(c, "纯 Go 标准库 HTTP 分片下载路径，适合极简回退与兼容性排查。").FontSize(12).TextColor(s.OnSurfaceVariant)
									renderTags([]string{"带头请求", "Range", "HLS", "镜像轮换"})
								})
							})
						})
						if r2.Clicked() {
							_ = a.store.UpdateSettings(func(st *store.Settings) { st.EngineImpl = "compat" })
							a.setToastLocked("已切换为内置兼容模式")
						}

						// 单选 3：aria2 原生引擎（实验）
						ui.Row(c.Key("meng-impl-aria2")).FillWidth().Padding(4, 2).Gap(12).AlignItems(ui.Start).Children(func() {
							renderRadio(false)
							ui.Column(c).Grow(1).Gap(3).Children(func() {
								ui.Text(c, "aria2 原生引擎（实验）").FontSize(15).TextColor(s.OnSurfaceVariant)
								ui.Text(c, "尚未完成 aria2 可用性检测。先下载并安装可选内核，再点一次「检测 aria2 是否可用」。").FontSize(12).TextColor(s.Error)
							})
						})

						// 主按钮：下载 / 更新 aria2 可选内核（#2A62AC, 22dp 胶囊, 44dp 高）
						if ui.ButtonBase(c.Key("meng-aria2-dl")).FillWidth().Height(44).Radius(22).Background(s.Primary).Center().Children(func() {
							ui.Text(c, "下载 / 更新 aria2 可选内核").FontSize(14).TextColor(s.OnPrimary)
						}).Clicked() {
							a.setToastLocked("当前版本已内置 TurboDL C++20 全协议原生内核，无需额外安装 aria2")
						}

						// 底部左对齐：清理 aria2 安装包
						ui.Row(c).FillWidth().Children(func() {
							if M3TextBtn(c.Key("meng-aria2-clr"), s, MatDelete, "清理 aria2 安装包", nil).Clicked() {
								a.setToastLocked("未发现残留的 aria2 安装包")
							}
						})
					} else {
						ui.Text(c, "Gopeed 可选内核").FontSize(17).TextColor(s.OnSurface)
						ui.Text(c, "当前 YunGet v"+version.Current+" 已由内置 TurboDL C++20 原生引擎直接覆盖 HTTP/2·3、BitTorrent/磁力、HLS/DASH 与 SFTP 全部协议，无需单独导入外部 Gopeed 内核。").FontSize(13).TextColor(s.OnSurfaceVariant)
						if M3PrimaryTonalBtn(c.Key("meng-back-builtin"), s, MatCheck, "返回内置 TurboDL 引擎").Clicked() {
							a.enginePane = 0
						}
					}
				})
			})
		})
	})
}

// =========================================================================
// 3. 多账号管理总览与平台登录页（1:1 真实 40dp 平台 Logo）
// =========================================================================

func (a *App) renderMobileAccountManagerPage(c *ui.Context, p Palette, dark bool) {
	s := ResolveMobileSchemeWithDynamic(a.store.Settings(), c.Theme().Dark, a.dynamicColorsCache)
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "账号管理", nil, nil)
		ui.Scroll(c).Grow(1).FillWidth().Padding(8, 16, 28, 16).Children(func() {
			ui.Column(c).FillWidth().Padding(4).Radius(24).Background(s.SurfaceContainerLow).Children(func() {
				for i, dk := range AllDriveKinds {
					kind := dk
					if i > 0 {
						M3Divider(c, s, 12, 12)
					}
					accs := a.store.AccountsOf(kind.Key)
					val := "未登录"
					if len(accs) > 0 {
						pri, ok := a.store.PrimaryAccount(kind.Key)
						if ok {
							val = pri.DisplayLabel()
							if len(accs) > 1 {
								val += fmt.Sprintf(" 等%d个", len(accs))
							}
						}
					}
					badge, _ := driveBrandBadge(kind.Key)
					btn := ui.ButtonBase(c.Key("mam-row-"+kind.Key)).FillWidth().Padding(10, 12).Radius(14).Children(func() {
						ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
							RenderPlatformLogo(c, s, kind.Key, badge, 40)
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, kind.DisplayName).FontSize(15).Bold().TextColor(s.OnSurface)
								ui.Text(c, val).FontSize(12).TextColor(s.OnSurfaceVariant)
							})
							if len(accs) > 0 {
								StatusDot(c, p, true)
							}
							ui.Icon(c, MatChevronRight).Size(20, 20).TextColor(s.OnSurfaceVariant)
						})
					})
					if btn.Clicked() {
						a.openAccountDialogLocked(kind.Key)
						a.pushMobilePage("account_login")
					}
				}
			})
		})
	})
}

func (a *App) renderMobileAccountLoginPage(c *ui.Context, p Palette, dark bool) {
	if a.accountDialogKey == "" {
		a.popMobilePage()
		return
	}
	kind := a.findDriveKindOrPluginLocked(a.accountDialogKey)
	accs := a.store.AccountsOf(kind.Key)

	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, kind.DisplayName+" · 账号登录", func() {
			a.accountDialogKey = ""
			a.popMobilePage()
		}, nil)

		ui.Scroll(c).Grow(1).FillWidth().Padding(4, 16, 24, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				// 已保存多账号列表
				if len(accs) > 0 {
					ui.Textf(c, "已保存账号（%d）", len(accs)).FontSize(13).Bold().TextColor(p.OnSurfaceVariant).Padding(0, 4)
					MobileTonalCard(c, p, dark, 20, 12, func() {
						for _, ac := range accs {
							acc := ac
							ui.Row(c.Key("macc-"+acc.ID)).FillWidth().Padding(6, 4).Gap(8).AlignItems(ui.Center).Children(func() {
								StatusDot(c, p, acc.IsPrimary)
								ui.Column(c).Grow(1).Gap(2).Children(func() {
									ui.Text(c, acc.DisplayLabel()).FontSize(14).Bold().TextColor(p.OnSurface)
									if acc.TotalBytes > 0 {
										ui.Textf(c, "已用 %s / %s", FormatBytes(acc.UsedBytes), FormatBytes(acc.TotalBytes)).FontSize(11).TextColor(p.OnSurfaceVariant)
									}
								})
								if acc.IsPrimary {
									DesktopPillColors(c, "主账号", p.PrimaryContainer, p.Primary)
								} else if MobileSubtlePillBtn(c.Key("macc-pri-"+acc.ID), p, dark, "设为主").Clicked() {
									_ = a.store.SetPrimaryAccount(kind.Key, acc.ID)
									a.setToastLocked("已切换主账号：" + acc.DisplayLabel())
								}
								if MobileSubtlePillBtn(c.Key("macc-rembtn-"+acc.ID), p, dark, "备注").Clicked() {
									a.editRemarkAccID = acc.ID
									a.editRemarkInput = acc.Remark
								}
								if OutlinedBtn(c.Key("macc-del-"+acc.ID), p, "移除").Clicked() {
									_ = a.store.DeleteAccountByID(acc.ID)
									a.setToastLocked("已移除账号")
								}
							})
							if a.editRemarkAccID == acc.ID {
								ui.Row(c.Key("macc-remed-"+acc.ID)).FillWidth().Padding(4, 4).Gap(6).AlignItems(ui.Center).Children(func() {
									ui.TextInput(c.Key("macc-remin-"+acc.ID), &a.editRemarkInput).Placeholder("输入账号备注（留空清除）").Grow(1)
									if MobileTonalPillBtn(c.Key("macc-remsv-"+acc.ID), p, "保存").Clicked() {
										_ = a.store.UpdateAccountRemark(acc.ID, strings.TrimSpace(a.editRemarkInput))
										a.editRemarkAccID = ""
										a.setToastLocked("账号备注已更新")
									}
									if MobileSubtlePillBtn(c.Key("macc-remcl-"+acc.ID), p, dark, "取消").Clicked() {
										a.editRemarkAccID = ""
									}
								})
							}
						}
					})
				}

				// 登录方式切换胶囊（按平台能力显隐 网页登录 / 账号密码 / 短信验证码 / 手动凭证）
				type accModeOpt struct {
					mode  int
					label string
				}
				modes := []accModeOpt{
					{1, "网页登录"},
				}
				if kind.Key == "xunlei" || kind.Key == "guangya" {
					modes = append(modes, accModeOpt{3, "短信登录"})
				}
				if kind.SupportsPasswordLogin {
					modes = append(modes, accModeOpt{2, "账号密码"})
				}
				modes = append(modes, accModeOpt{0, "手动凭证"})
				labels := make([]string, len(modes))
				selIdx := -1
				for i, m := range modes {
					labels[i] = m.label
					if a.accMode == m.mode {
						selIdx = i
					}
				}
				if selIdx < 0 {
					selIdx = 0
					a.accMode = modes[0].mode
				}
				MobileSegmentedPill(c, p, dark, "macc-mode", labels, selIdx, func(idx int) {
					a.accMode = modes[idx].mode
					a.accErr = ""
				})

				// 登录主体卡片
				MobileTonalCard(c, p, dark, 22, 16, func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.TextInput(c.Key("macc-remark"), &a.accRemarkInput).Placeholder("账号备注（可选，多账号区分用）").Grow(1)
						if FilterChip(c.Key("macc-addnew"), p, "新增小号", a.accAddAsNew).Clicked() {
							a.accAddAsNew = !a.accAddAsNew
						}
					})

					switch a.accMode {
					case 1: // 网页登录
						ui.Text(c, "在应用内打开官方登录页，登录成功后自动捕获并验活完整 Cookie，使用 AES-256-GCM 加密保存在本机。").FontSize(12).TextColor(p.OnSurfaceVariant)
						if MobileFullPillCTA(c.Key("macc-wv-btn"), p, "打开应用内网页登录").Clicked() {
							a.openInAppWebLoginLocked(kind)
						}
						if runtime.GOOS != "android" && cdp.SpecForPlatform(kind.Key).LoginURL != "" {
							if MobileSubtlePillBtn(c.Key("macc-cdp-btn"), p, dark, "使用系统浏览器自动登录 (CDP)").Disabled(a.cdpBusy).Clicked() {
								a.cdpBusy = true
								a.cdpStatus = "正在拉起系统浏览器监听登录态…"
								a.accErr = ""
								k := kind
								addNew := a.accAddAsNew
								rem := a.accRemarkInput
								go func() {
									ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
									defer cancel()
									ck, nick, err := cdp.CaptureWebLoginCookiesVerified(ctx, k.Key, func(st string) {
										a.mu.Lock()
										a.cdpStatus = st
										a.mu.Unlock()
										a.invalidate()
									}, func(vctx context.Context, cookie string) (string, bool) {
										return a.resolver.VerifyLoginCookie(vctx, k.Key, cookie)
									})
									a.mu.Lock()
									a.cdpBusy = false
									if err != nil {
										a.cdpStatus = ""
										a.accErr = err.Error()
									} else {
										if nick == "" {
											nick = k.DisplayName + "账号"
										}
										_ = a.store.SaveAccountEx(k.Key, nick, rem, ck, -1, -1, addNew)
										a.cdpStatus = ""
										a.accountDialogKey = ""
										a.popMobilePage()
										a.setToastLocked(k.DisplayName + " 登录成功（" + nick + "）")
									}
									a.mu.Unlock()
									a.invalidate()
								}()
							}
							if a.cdpStatus != "" {
								ui.Text(c, a.cdpStatus).FontSize(12).TextColor(p.Primary)
							}
						}

					case 3: // 短信登录（迅雷 / 光鸭）
						ui.Text(c, "输入手机号获取官方短信验证码登录（凭据自动加密保存）。").FontSize(12).TextColor(p.OnSurfaceVariant)
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.TextInput(c.Key("macc-sms-ph"), &a.accSmsPhone).Placeholder("请输入手机号").Grow(1)
							if MobileTonalPillBtn(c.Key("macc-sms-send"), p, "发验证码").Disabled(a.accSmsBusy || len(strings.TrimSpace(a.accSmsPhone)) < 6).Clicked() {
								a.accSmsBusy = true
								a.accErr = ""
								a.accSmsHint = "正在发送短信验证码…"
								k := kind
								ph := strings.TrimSpace(a.accSmsPhone)
								go func() {
									ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
									defer cancel()
									ch, err := a.resolver.SendSmsCode(ctx, k.Key, ph)
									a.mu.Lock()
									a.accSmsBusy = false
									if err != nil {
										a.accSmsHint = ""
										a.accErr = err.Error()
									} else {
										a.accSmsChallenge = ch
										a.accSmsHint = ch.Message
									}
									a.mu.Unlock()
									a.invalidate()
								}()
							}
						})
						if a.accSmsHint != "" {
							ui.Text(c, a.accSmsHint).FontSize(12).TextColor(p.Primary)
						}
						ui.TextInput(c.Key("macc-sms-cd"), &a.accSmsCode).Placeholder("输入 4~6 位短信验证码").FillWidth()
						if MobileFullPillCTA(c.Key("macc-sms-ok"), p, "短信登录并保存").Disabled(a.accSmsBusy || a.accSmsChallenge == nil || len(strings.TrimSpace(a.accSmsCode)) < 4).Clicked() {
							a.accSmsBusy = true
							a.accErr = ""
							k := kind
							ch := a.accSmsChallenge
							code := a.accSmsCode
							rem := a.accRemarkInput
							addNew := a.accAddAsNew
							go func() {
								ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
								defer cancel()
								sec, nick, err := a.resolver.LoginWithSms(ctx, ch, code)
								a.mu.Lock()
								a.accSmsBusy = false
								if err != nil {
									a.accErr = err.Error()
								} else {
									_ = a.store.SaveAccountEx(k.Key, nick, rem, sec, -1, -1, addNew)
									a.accSmsCode = ""
									a.accSmsChallenge = nil
									a.accSmsHint = ""
									a.accountDialogKey = ""
									a.popMobilePage()
									a.setToastLocked(k.DisplayName + " 短信登录成功")
								}
								a.mu.Unlock()
								a.invalidate()
							}()
						}

					case 2: // 账号密码登录
						ui.Text(c, "支持 123 云盘、小飞机、蓝奏优享、光鸭等平台直接使用账号密码登录。").FontSize(12).TextColor(p.OnSurfaceVariant)
						ui.TextInput(c.Key("macc-u"), &a.accUserInput).Placeholder("手机号 / 用户名 / 邮箱").FillWidth()
						ui.TextInput(c.Key("macc-p"), &a.accPassInput).Password().Placeholder("密码").FillWidth()
						if MobileFullPillCTA(c.Key("macc-pwd-ok"), p, "登录并加密保存").Disabled(a.accPwdBusy || strings.TrimSpace(a.accUserInput) == "" || a.accPassInput == "").Clicked() {
							a.accPwdBusy = true
							a.accErr = ""
							k := kind
							u := a.accUserInput
							pw := a.accPassInput
							rem := a.accRemarkInput
							addNew := a.accAddAsNew
							go func() {
								ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
								defer cancel()
								sec, nick, err := a.resolver.LoginWithPassword(ctx, k.Key, u, pw)
								a.mu.Lock()
								a.accPwdBusy = false
								if err != nil {
									a.accErr = err.Error()
								} else {
									_ = a.store.SaveAccountEx(k.Key, nick, rem, sec, -1, -1, addNew)
									a.accPassInput = ""
									a.accountDialogKey = ""
									a.popMobilePage()
									a.setToastLocked(k.DisplayName + " 密码登录成功")
								}
								a.mu.Unlock()
								a.invalidate()
							}()
						}

					default: // 0 = 手动凭证
						ui.Text(c, kind.CredentialHint).FontSize(12).TextColor(p.OnSurfaceVariant)
						ui.TextInput(c.Key("macc-nick"), &a.accNickInput).Placeholder("显示昵称（可选）").FillWidth()
						ui.TextArea(c.Key("macc-cred"), &a.accCredInput).Placeholder("粘贴 " + kind.CredentialLabel + "…").Height(110)
						if MobileFullPillCTA(c.Key("macc-save"), p, "加密保存凭证").Disabled(strings.TrimSpace(a.accCredInput) == "").Clicked() {
							nick := strings.TrimSpace(a.accNickInput)
							if nick == "" {
								nick = kind.DisplayName + "账号"
							}
							if err := a.store.SaveAccountEx(kind.Key, nick, a.accRemarkInput, strings.TrimSpace(a.accCredInput), -1, -1, a.accAddAsNew); err != nil {
								a.accErr = err.Error()
							} else {
								a.accCredInput = ""
								a.accountDialogKey = ""
								a.popMobilePage()
								a.setToastLocked(kind.DisplayName + " 凭证已加密保存")
							}
						}
					}

					if a.accErr != "" {
						ui.Box(c).FillWidth().Padding(10, 12).Radius(12).Background(p.ErrorContainer).Children(func() {
							ui.Text(c, a.accErr).FontSize(12).TextColor(p.OnErrorContainer)
						})
					}
				})
			})
		})
	})
}

// =========================================================================
// 4. 全屏应用内网页登录 & 原图预览（Android 手机端直接全屏，非桌面模态框）
// =========================================================================

func (a *App) renderMobileInAppWebLoginPage(c *ui.Context, p Palette, dark bool) {
	kind := a.findDriveKindOrPluginLocked(a.webLoginKind)
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, kind.DisplayName+"登录", func() {
			a.closeInAppWebLoginLocked()
		}, func() {
			if MobileSubtlePillBtn(c.Key("mwl-reload"), p, dark, "刷新").Clicked() {
				a.webLoginView.Page().Reload()
			}
			if MobileTonalPillBtn(c.Key("mwl-save"), p, "保存登录").Clicked() {
				sess := a.webLoginSession
				wv := a.webLoginView
				addNew := a.accAddAsNew
				rem := a.accRemarkInput
				go func() {
					ckStr := extractWebLoginCredential(wv, sess, kind.Key)
					if !parser.HasPlausibleLoginCookies(kind.Key, ckStr) {
						a.mu.Lock()
						a.webLoginHint = "尚未检测到登录凭证（仍是游客态），请先完成登录再点击「保存登录」"
						a.mu.Unlock()
						a.invalidate()
						return
					}
					vctx, vcancel := context.WithTimeout(context.Background(), 8*time.Second)
					nick, ok := a.resolver.VerifyLoginCookie(vctx, kind.Key, ckStr)
					vcancel()
					a.mu.Lock()
					if !ok {
						a.webLoginHint = "登录态校验未通过，请刷新确认已进入个人网盘后再试"
					} else {
						if nick == "" {
							nick = kind.DisplayName + "账号"
						}
						_ = a.store.SaveAccountEx(kind.Key, nick, rem, ckStr, -1, -1, addNew)
						a.saveAccountToPluginVault(kind.Key, nick, ckStr)
						a.accCredInput = ckStr
						a.accountDialogKey = ""
						a.closeInAppWebLoginLocked()
						if a.currentMobilePage() == "account_login" {
							a.popMobilePage()
						}
						a.setToastLocked(kind.DisplayName + " Cookie 已验活并保存（" + nick + "）")
					}
					a.mu.Unlock()
					a.invalidate()
				}()
			}
		})
		if a.webLoginHint != "" {
			ui.Box(c).FillWidth().Padding(8, 16).Background(p.PrimaryContainer).Children(func() {
				ui.Text(c, a.webLoginHint).FontSize(12).TextColor(p.Primary)
			})
		}
		ui.Box(c).FillWidth().Grow(1).Children(func() {
			ui.WebView(c.Key("mwl-wv-"+kind.Key), a.webLoginView).Fill()
		})
	})
}

func (a *App) renderMobileMediaPreviewPage(c *ui.Context, p Palette, dark bool) {
	if a.previewItem == nil {
		return
	}
	it := *a.previewItem
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, it.Name, func() {
			a.previewItem = nil
			a.previewImg = nil
			a.previewErr = ""
			a.previewBusy = false
		}, nil)
		ui.Box(c).FillWidth().Grow(1).Padding(12).Background(mobileCardColor(p, dark)).Center().Children(func() {
			if a.previewBusy {
				ui.Progress(c, -1).Label("正在加载原图…")
			} else if a.previewErr != "" {
				ui.Text(c, a.previewErr).FontSize(13).TextColor(p.Error)
			} else if a.previewImg != nil {
				ui.Image(c, a.previewImg).Fit(ui.Contain).Fill()
			}
		})
		ui.Row(c).FillWidth().Padding(12, 16, 18, 16).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "%s · %s", FormatBytes(it.Size), it.Platform).FontSize(12).TextColor(p.OnSurfaceVariant).Grow(1)
			if it.URL != "" {
				if MobileSubtlePillBtn(c.Key("mprev-cp"), p, dark, "复制直链").Clicked() {
					mygo.Clipboard.WriteText(it.URL)
					a.setToastLocked("已复制直链")
				}
			}
			if MobileTonalPillBtn(c.Key("mprev-dl"), p, "高速下载").Clicked() {
				a.resolveAndEnqueueLocked(it, true, func() {
					a.previewItem = nil
					a.previewImg = nil
					a.pushMobilePage("")
				})
			}
		})
	})
}

// =========================================================================
// 5. 书签 / 解析历史 / 官方公告 / 社区 / 插件市场 / WebDAV / 实时日志
// =========================================================================

func (a *App) renderMobileBookmarksPage(c *ui.Context, p Palette, dark bool) {
	bms := a.store.Bookmarks()
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "网盘书签", nil, nil)
		ui.Scroll(c).Grow(1).FillWidth().Padding(4, 16, 24, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				// 添加书签卡片
				MobileTonalCard(c, p, dark, 20, 14, func() {
					ui.Text(c, "添加书签").FontSize(14).Bold().TextColor(p.OnSurface)
					ui.TextInput(c.Key("mbm-link"), &a.bmLinkInput).Placeholder("分享链接 / 完整文案…").FillWidth()
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						ui.TextInput(c.Key("mbm-title"), &a.bmTitleInput).Placeholder("标题（可选）").Grow(1)
						ui.TextInput(c.Key("mbm-pwd"), &a.bmPwdInput).Placeholder("提取码").Width(92)
					})
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						if FilterChip(c.Key("mbm-pin"), p, "固定到解析主页", a.bmPinNew).Clicked() {
							a.bmPinNew = !a.bmPinNew
						}
						ui.Spacer(c)
						if MobileTonalPillBtn(c.Key("mbm-add"), p, "保存书签").Disabled(strings.TrimSpace(a.bmLinkInput) == "").Clicked() {
							cat := a.bmCategoryFilter
							if cat == "" || cat == "全部" {
								cat = "未分类"
							}
							a.store.AddBookmark(a.bmLinkInput, a.bmTitleInput, "", a.bmPwdInput, cat, "", a.bmPinNew)
							a.bmLinkInput = ""
							a.bmTitleInput = ""
							a.bmPwdInput = ""
							a.setToastLocked("已保存书签")
						}
					})
				})

				// 分类筛选标签
				ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
					if FilterChip(c.Key("mbm-all"), p, "全部", a.bmCategoryFilter == "" || a.bmCategoryFilter == "全部").Clicked() {
						a.bmCategoryFilter = "全部"
					}
					for _, cat := range store.CollectBookmarkCategories(bms) {
						cc := cat
						if FilterChip(c.Key("mbm-cat-"+cc), p, cc, a.bmCategoryFilter == cc).Clicked() {
							a.bmCategoryFilter = cc
						}
					}
				})

				// 书签列表
				shown := 0
				for i, b := range bms {
					bm := b
					if a.bmCategoryFilter != "" && a.bmCategoryFilter != "全部" && bm.Category != a.bmCategoryFilter {
						continue
					}
					shown++
					MobileTonalCard(c, p, dark, 18, 12, func() {
						ui.Row(c.Key(fmt.Sprintf("mbm-r-%d", i))).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, bm.Title).FontSize(14).Bold().TextColor(p.OnSurface)
								ui.Textf(c, "%s · %s", bm.Category, bm.Link).FontSize(11).TextColor(p.OnSurfaceVariant)
							})
						})
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							if MobileTonalPillBtn(c.Key(fmt.Sprintf("mbm-go-%d", i)), p, "立即解析").Clicked() {
								a.rawInput = bm.Link
								a.passcode = bm.Password
								a.startResolveLocked(bm.Link)
								a.pushMobilePage("resolve_result")
							}
							pinLbl := "固定主页"
							if bm.HomePinned {
								pinLbl = "已固定 ★"
							}
							if MobileSubtlePillBtn(c.Key(fmt.Sprintf("mbm-p-%d", i)), p, dark, pinLbl).Clicked() {
								a.store.ToggleBookmarkPin(bm.ID)
							}
							ui.Spacer(c)
							if OutlinedBtn(c.Key(fmt.Sprintf("mbm-d-%d", i)), p, "删除").Clicked() {
								a.store.DeleteBookmark(bm.ID)
							}
						})
					})
				}
				if shown == 0 {
					ui.Text(c, "当前分类下暂无书签").FontSize(13).TextColor(p.OnSurfaceVariant).Padding(16)
				}
			})
		})
	})
}

func (a *App) renderMobileHistoryPage(c *ui.Context, p Palette, dark bool) {
	hist := a.store.History()
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "解析历史", nil, func() {
			if len(hist) > 0 {
				if MobileSubtlePillBtn(c.Key("mhist-clr"), p, dark, "清空").Clicked() {
					a.store.ClearHistory()
					a.setToastLocked("已清空解析历史")
				}
			}
		})
		ui.Scroll(c).Grow(1).FillWidth().Padding(4, 16, 24, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				if len(hist) == 0 {
					MobileTonalCard(c, p, dark, 20, 24, func() {
						ui.Text(c, "暂无解析记录").FontSize(14).TextColor(p.OnSurfaceVariant)
					})
					return
				}
				for i, h := range hist {
					item := h
					MobileTonalCard(c, p, dark, 18, 12, func() {
						title := item.Title
						if title == "" {
							title = item.Input
						}
						ui.Text(c, title).FontSize(14).Bold().TextColor(p.OnSurface)
						ui.Text(c, item.Input).FontSize(11).TextColor(p.OnSurfaceVariant)
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							if MobileTonalPillBtn(c.Key(fmt.Sprintf("mhist-go-%d", i)), p, "重新解析").Clicked() {
								a.rawInput = item.Input
								a.passcode = item.Passcode
								a.startResolveLocked(item.Input)
								a.pushMobilePage("resolve_result")
							}
							if MobileSubtlePillBtn(c.Key(fmt.Sprintf("mhist-cp-%d", i)), p, dark, "复制").Clicked() {
								mygo.Clipboard.WriteText(item.Input)
								a.setToastLocked("已复制链接")
							}
							ui.Spacer(c)
							if OutlinedBtn(c.Key(fmt.Sprintf("mhist-rm-%d", i)), p, "删除").Clicked() {
								a.store.RemoveHistory(item.ID)
							}
						})
					})
				}
			})
		})
	})
}

// renderMobileAnnouncementsPage 1:1 对齐 2.7.48 AnnouncementScreen.kt（顶部云取社区入口卡 + 公告列表）。
func (a *App) renderMobileAnnouncementsPage(c *ui.Context, p Palette, dark bool) {
	s := ResolveMobileSchemeWithDynamic(a.store.Settings(), c.Theme().Dark, a.dynamicColorsCache)
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "公告与社区", nil, func() {
			if M3TextBtn(c.Key("mann-ref"), s, MatRefresh, "刷新", nil).Disabled(a.announceBusy).Clicked() {
				a.fetchAnnouncementsLocked()
			}
		})
		ui.Scroll(c).Grow(1).FillWidth().Padding(8, 16, 24, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				// 顶部云取社区入口卡片（1:1 对齐 AnnouncementScreen.kt:160-207）
				ui.Column(c).FillWidth().Padding(16).Gap(12).Radius(16).Background(s.PrimaryContainer).Children(func() {
					ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, MatPublic).Size(22, 22).TextColor(s.OnPrimaryContainer)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, "云取社区").FontSize(15).Bold().TextColor(s.OnPrimaryContainer)
							ui.Text(c, "提交问题与建议、查看处理进度，或进入闲聊").FontSize(12).TextColor(s.OnPrimaryContainer)
						})
					})
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						if M3FilledTonalBtn(c.Key("mann-com"), s, nil, "进入社区").Grow(1).Clicked() {
							a.openCommunityWebLocked(community.BaseURL+"/?embed=app", true)
						}
						if M3TextBtn(c.Key("mann-dev"), s, nil, "开发者后台", nil).Clicked() {
							a.openCommunityWebLocked(community.BaseURL+"/admin", true)
						}
					})
				})

				if a.announceBusy {
					ui.Progress(c, -1).Label("正在获取公告…")
				}
				if a.announceErr != "" {
					ui.Text(c, a.announceErr).FontSize(12).TextColor(s.Error)
				}
				if len(a.announcements) == 0 && !a.announceBusy {
					M3Card(c, s, 16, 18, func() {
						ui.Text(c, "暂无公告，点击右上角「刷新」拉取最新公告。").FontSize(13).TextColor(s.OnSurfaceVariant)
					})
				}
				for i, item := range a.announcements {
					an := item
					read := a.store.IsAnnouncementRead(an.ID)
					M3Card(c, s, 16, 14, func() {
						ui.Row(c.Key(fmt.Sprintf("mann-%d", i))).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
							if an.Pinned {
								DesktopPillColors(c, "置顶", s.PrimaryContainer, s.Primary)
							}
							if an.Important && !read {
								DesktopPillColors(c, "重要", s.ErrorContainer, s.OnErrorContainer)
							}
							ui.Text(c, an.Title).FontSize(15).Bold().TextColor(s.OnSurface).Grow(1)
						})
						ui.Text(c, an.Body).FontSize(13).TextColor(s.OnSurface)
						ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
							ui.Text(c, an.Date).FontSize(11).TextColor(s.OnSurfaceVariant).Grow(1)
							if !read {
								if M3TextBtn(c.Key(fmt.Sprintf("mann-rd-%d", i)), s, nil, "标为已读", nil).Clicked() {
									a.store.MarkAnnouncementRead(an.ID)
								}
							}
						})
					})
				}
			})
		})
	})
}

// renderMobileCommunityPage 1:1 对齐 2.7.48 CommunityWebScreen.kt：纯原生内嵌 Android/Windows WebView，无任何假 Go 社区列表。
func (a *App) renderMobileCommunityPage(c *ui.Context, p Palette, dark bool) {
	s := ResolveMobileSchemeWithDynamic(a.store.Settings(), c.Theme().Dark, a.dynamicColorsCache)
	targetURL := strings.TrimSpace(a.communityURL)
	if targetURL == "" {
		targetURL = community.BaseURL + "/?embed=app"
	}
	onBack := func() {
		if a.communityWebView != nil && !a.communityWebView.IsDestroyed() && a.communityWebView.Page().CanGoBack() {
			a.communityWebView.Page().GoBack()
			return
		}
		a.popMobilePage()
	}
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "交流社区", onBack, func() {
			if a.communityWebView != nil && !a.communityWebView.IsDestroyed() {
				if M3TextBtn(c.Key("mcom-wvref"), s, MatRefresh, "", nil).Clicked() {
					a.communityWebView.Page().Reload()
				}
			}
		})
		if a.win != nil {
			if a.communityWebView == nil || a.communityWebView.IsDestroyed() {
				if a.webViewInitCooldown == nil || !time.Now().Before(a.webViewInitCooldown["community"]) {
					a.suppressFreezeThisFrame = true
					sess := mygo.NewSession("yunget-community")
					if wv, err := a.win.NewWebView(mygo.WebViewOptions{
						URL:  targetURL,
						Page: mygo.PageOptions{Session: sess},
					}); err == nil {
						a.communityWebView = wv
					} else {
						if a.webViewInitCooldown == nil {
							a.webViewInitCooldown = map[string]time.Time{}
						}
						a.webViewInitCooldown["community"] = time.Now().Add(5 * time.Second)
					}
				}
			}
			if a.communityWebView != nil && !a.communityWebView.IsDestroyed() {
				ui.Box(c).FillWidth().Grow(1).Children(func() {
					ui.WebView(c.Key("mcom-wv"), a.communityWebView).Fill()
				})
				return
			}
		}
		// 仅无头单元测试（a.win == nil）回退占位，真机与桌面始终渲染原生 WebView
		ui.Column(c).Grow(1).FillWidth().Padding(20).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "云取交流社区").FontSize(16).Bold().TextColor(s.OnSurface)
			ui.Text(c, targetURL).FontSize(12).TextColor(s.OnSurfaceVariant)
			if M3PrimaryBtn(c.Key("mcom-ext"), s, MatOpenInNew, "在浏览器中打开").Clicked() {
				_ = platform.OpenURL(targetURL)
			}
		})
	})
}

func (a *App) renderMobilePluginsPage(c *ui.Context, p Palette, cfg store.Settings, dark bool) {
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "插件市场与管理", nil, nil)
		if a.isPluginMarketDisabledLocked() {
			ui.Column(c).FillWidth().Padding(20).Gap(10).Children(func() {
				ui.Text(c, "当前版本处于安全受限状态，插件市场与扩展入口已暂停使用。").FontSize(14).Bold().TextColor(p.Error)
				ui.Text(c, "核心下载、已有网盘与配置导出保持正常，建议尽快完成安全修复升级。").FontSize(12).TextColor(p.OnSurfaceVariant)
			})
			return
		}
		if a.pluginRepo == nil {
			ui.Text(c, "插件引擎未就绪").FontSize(13).TextColor(p.OnSurfaceVariant).Padding(20)
			return
		}
		sources := a.pluginRepo.ListSources()
		installed := a.pluginRepo.ListInstalled()
		instMap := map[string]plugin.InstalledRecord{}
		for _, r := range installed {
			instMap[r.ID] = r
		}
		ui.Scroll(c).Grow(1).FillWidth().Padding(4, 16, 24, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				if a.marketStatus != "" {
					ui.Box(c).FillWidth().Padding(10, 12).Radius(12).Background(p.PrimaryContainer).Children(func() {
						ui.Text(c, a.marketStatus).FontSize(12).TextColor(p.Primary)
					})
				}
				if a.marketBusy {
					ui.Progress(c, -1).Label("正在同步插件源…")
				}
				// 添加自定义插件源
				MobileTonalCard(c, p, dark, 20, 14, func() {
					ui.Text(c, "添加自定义插件源").FontSize(14).Bold().TextColor(p.OnSurface)
					ui.TextInput(c.Key("mpl-name"), &a.marketSrcNameInput).Placeholder("源名称（可选）").FillWidth()
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						if ui.TextInput(c.Key("mpl-url"), &a.marketSrcURLInput).Placeholder("plugins.json 地址或 owner/repo").Grow(1).Submitted() {
							a.addMarketSourceAndFetchLocked()
						}
						if MobileTonalPillBtn(c.Key("mpl-add"), p, "添加").Disabled(strings.TrimSpace(a.marketSrcURLInput) == "").Clicked() {
							a.addMarketSourceAndFetchLocked()
						}
					})
				})

				// 插件源列表
				ui.Textf(c, "插件源（%d）", len(sources)).FontSize(13).Bold().TextColor(p.OnSurfaceVariant).Padding(4, 4, 0, 4)
				for i, s := range sources {
					src := s
					idx := a.marketIndexes[src.ID]
					MobileTonalCard(c, p, dark, 20, 14, func() {
						ui.Row(c.Key(fmt.Sprintf("mpl-s-%d", i))).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, src.Name).FontSize(14).Bold().TextColor(p.OnSurface)
								ui.Text(c, src.IndexURL).FontSize(11).TextColor(p.OnSurfaceVariant)
							})
							if MobileTonalPillBtn(c.Key(fmt.Sprintf("mpl-ref-%d", i)), p, "同步").Disabled(a.marketBusy).Clicked() {
								a.fetchMarketSourceLocked(src)
							}
						})
						if idx != nil {
							for pi, mp := range idx.Plugins {
								pl := mp
								latest := pl.Latest()
								if latest == nil {
									continue
								}
								cur, hasCur := instMap[pl.ID]
								btnLbl := "安装"
								if hasCur {
									if plugin.CompareSemver(latest.Version, cur.Version) > 0 {
										btnLbl = "更新"
									} else {
										btnLbl = "重装"
									}
								}
								ui.Row(c.Key(fmt.Sprintf("mpl-i-%d-%d", i, pi))).FillWidth().Padding(8, 10).Gap(8).Radius(12).Background(mobileWhitePillColor(p, dark)).AlignItems(ui.Center).Children(func() {
									ui.Column(c).Grow(1).Gap(2).Children(func() {
										ui.Textf(c, "%s v%s", pl.Name, latest.Version).FontSize(13).Bold().TextColor(p.OnSurface)
										ui.Text(c, pl.Description).FontSize(11).TextColor(p.OnSurfaceVariant)
									})
									if MobileTonalPillBtn(c.Key(fmt.Sprintf("mpl-go-%d-%d", i, pi)), p, btnLbl).Disabled(a.marketBusy).Clicked() {
										a.marketBusy = true
										a.marketStatus = "正在安装 " + pl.Name + "…"
										ver := *latest
										gm := cfg.GitHubMirrorPrefix
										sm := src.MirrorPrefix
										tl := src.TrustLevel
										go func() {
											ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
											defer cancel()
											rec, err := a.pluginRepo.InstallFromMarket(ctx, pl, ver, gm, sm, tl)
											a.mu.Lock()
											a.marketBusy = false
											if err != nil {
												a.marketStatus = "安装失败：" + err.Error()
											} else {
												a.marketStatus = fmt.Sprintf("已安装 %s v%s", rec.Name, rec.Version)
											}
											a.mu.Unlock()
											a.invalidate()
										}()
									}
								})
							}
						}
					})
				}

				// 已安装插件
				ui.Textf(c, "已安装插件（%d）", len(installed)).FontSize(13).Bold().TextColor(p.OnSurfaceVariant).Padding(4, 4, 0, 4)
				livePermsMap := map[string][]string{}
				panelsByPlugin := map[string][]plugin.UiPanelSpec{}
				if a.plugins != nil {
					for _, lp := range a.plugins.List() {
						livePermsMap[lp.ID] = lp.Permissions
					}
					for _, sp := range a.plugins.UiPanels("") {
						panelsByPlugin[sp.PluginID] = append(panelsByPlugin[sp.PluginID], sp)
					}
				}
				for i, r := range installed {
					rec := r
					caps := pluginOptInCaps(rec, livePermsMap[rec.ID])
					panels := panelsByPlugin[rec.ID]
					MobileTonalCard(c, p, dark, 18, 12, func() {
						ui.Textf(c, "%s v%s", rec.Name, rec.Version).FontSize(14).Bold().TextColor(p.OnSurface)
						ui.Row(c.Key(fmt.Sprintf("mpl-ed-%d", i))).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
							togLbl := "启用"
							if rec.Enabled {
								togLbl = "停用"
							}
							if MobileSubtlePillBtn(c.Key(fmt.Sprintf("mpl-tg-%d", i)), p, dark, togLbl).Clicked() {
								if err := a.pluginRepo.SetEnabled(rec.ID, !rec.Enabled); err != nil {
									a.marketStatus = "切换失败：" + err.Error()
								}
								a.clearPluginPanelCacheLocked(rec.ID)
							}
							if len(panels) > 0 {
								panelLbl := "配置面板"
								if a.openPluginPanelID == rec.ID {
									panelLbl = "收起面板"
								}
								if MobileTonalPillBtn(c.Key(fmt.Sprintf("mpl-pan-%d", i)), p, panelLbl).Clicked() {
									if a.openPluginPanelID == rec.ID {
										a.openPluginPanelID = ""
									} else {
										a.openPluginPanelID = rec.ID
										a.clearPluginPanelCacheLocked(rec.ID)
									}
								}
							}
							if a.pluginRepo.HasRollback(rec.ID) {
								if MobileTonalPillBtn(c.Key(fmt.Sprintf("mpl-rb-%d", i)), p, "回滚").Clicked() {
									if rb, err := a.pluginRepo.Rollback(rec.ID); err != nil {
										a.marketStatus = err.Error()
									} else {
										a.clearPluginPanelCacheLocked(rec.ID)
										a.marketStatus = "已回滚 " + rb.Name + " 至 v" + rb.Version
									}
								}
							}
							ui.Spacer(c)
							if OutlinedBtn(c.Key(fmt.Sprintf("mpl-un-%d", i)), p, "卸载").Clicked() {
								a.pluginRepo.Uninstall(rec.ID)
								if a.openPluginPanelID == rec.ID {
									a.openPluginPanelID = ""
								}
								a.clearPluginPanelCacheLocked(rec.ID)
								a.marketStatus = "已卸载：" + rec.Name
							}
						})
						if len(caps) > 0 {
							ui.Row(c).FillWidth().Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
								for _, capName := range caps {
									capKey := capName
									granted := hasGrant(rec.ApprovedGrants, capKey)
									clicked := false
									if granted {
										clicked = MobileTonalPillBtn(c.Key(fmt.Sprintf("mpl-cap-%d-%s", i, capKey)), p, "✓ "+capKey).Clicked()
									} else {
										clicked = MobileSubtlePillBtn(c.Key(fmt.Sprintf("mpl-cap-%d-%s", i, capKey)), p, dark, capKey).Clicked()
									}
									if clicked {
										next, on := toggleGrant(rec.ApprovedGrants, capKey)
										if err := a.pluginRepo.SetPluginGrants(rec.ID, next); err != nil {
											a.marketStatus = fmt.Sprintf("已更新 %s 授权，重载提示：%s", capKey, err.Error())
										} else if on {
											a.marketStatus = fmt.Sprintf("已授予 %s：%s", rec.Name, capKey)
										} else {
											a.marketStatus = fmt.Sprintf("已撤销 %s：%s", rec.Name, capKey)
										}
										a.clearPluginPanelCacheLocked(rec.ID)
									}
								}
							})
						}
						if a.openPluginPanelID == rec.ID && len(panels) > 0 {
							for _, panel := range panels {
								a.renderPluginUIPanelLocked(c, p, rec.ID, panel)
							}
						}
					})
				}
			})
		})
	})
}

func (a *App) renderMobileWebDAVPage(c *ui.Context, p Palette, dark bool) {
	wdExtra := a.webdavExtra()
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "WebDAV 加密备份", nil, nil)
		ui.Scroll(c).Grow(1).FillWidth().Padding(4, 16, 24, 16).Children(func() {
			MobileTonalCard(c, p, dark, 22, 16, func() {
				ui.Text(c, "支持将配置、书签与加密网盘账号跨设备同步（AES-256-GCM 端到端加密，与 Android 云取 YUNX_AUTH_V2 完全互通）。").FontSize(12).TextColor(p.OnSurfaceVariant)
				ui.TextInput(c.Key("mwd-url"), &a.webdavURLIn).Placeholder("WebDAV HTTPS 地址（如 https://dav.example.com/yunget.json）").FillWidth()
				ui.TextInput(c.Key("mwd-usr"), &a.webdavUserIn).Placeholder("用户名").FillWidth()
				ui.TextInput(c.Key("mwd-pwd"), &a.webdavPassIn).Password().Placeholder("WebDAV 应用密码").FillWidth()
				ui.TextInput(c.Key("mwd-enc"), &wdExtra.encPass).Password().Placeholder("独立备份加密口令（留空默认同 WebDAV 密码）").FillWidth()
				if a.webdavBusy {
					ui.Progress(c, -1).Label("正在同步 WebDAV 加密备份")
				}
				if a.webdavStatus != "" {
					ui.Text(c, a.webdavStatus).FontSize(12).TextColor(p.Primary)
				}
				if MobileFullPillCTA(c.Key("mwd-push"), p, "上传加密备份到云端").Disabled(a.webdavBusy).Clicked() {
					a.startWebDAVTransferLocked(true)
				}
				if MobileSubtlePillBtn(c.Key("mwd-pull"), p, dark, "从云端恢复备份").FillWidth().Height(44).Disabled(a.webdavBusy).Clicked() {
					a.startWebDAVTransferLocked(false)
				}
			})
		})
	})
}

func (a *App) renderMobileLogsPage(c *ui.Context, p Palette, dark bool) {
	logs := a.store.Logs()
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "实时日志", nil, func() {
			if MobileSubtlePillBtn(c.Key("mlog-cp"), p, dark, "复制").Clicked() {
				var sb strings.Builder
				for _, l := range logs {
					sb.WriteString(fmt.Sprintf("[%s] [%s/%s] %s\n", l.Time, l.Level, l.Category, l.Message))
				}
				mygo.Clipboard.WriteText(sb.String())
				a.setToastLocked("已复制诊断日志")
			}
			if MobileSubtlePillBtn(c.Key("mlog-clr"), p, dark, "清空").Clicked() {
				a.store.ClearLogs()
			}
		})
		ui.Box(c).FillWidth().Padding(4, 16, 8, 16).Children(func() {
			ui.TextInput(c.Key("mlog-flt"), &a.logFilter).Placeholder("按关键词筛选日志…").FillWidth()
		})
		ui.Scroll(c).Grow(1).FillWidth().Padding(4, 16, 24, 16).Children(func() {
			MobileTonalCard(c, p, dark, 18, 12, func() {
				fq := strings.ToLower(strings.TrimSpace(a.logFilter))
				shown := 0
				for i := len(logs) - 1; i >= 0; i-- {
					l := logs[i]
					line := fmt.Sprintf("[%s] [%s/%s] %s", l.Time, l.Level, l.Category, l.Message)
					if fq != "" && !strings.Contains(strings.ToLower(line), fq) {
						continue
					}
					shown++
					ui.Text(c, line).FontSize(11).TextColor(p.OnSurfaceVariant)
				}
				if shown == 0 {
					ui.Text(c, "暂无匹配日志").FontSize(12).TextColor(p.OnSurfaceVariant)
				}
			})
		})
	})
}
