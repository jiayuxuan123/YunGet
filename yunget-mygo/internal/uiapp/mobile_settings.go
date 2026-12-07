package uiapp

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	mobile "github.com/jiayuxuan123/yunget-mygo/internal/mygomobile"

	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

// renderMobileSettingsTab 1:1 对齐 2.7.48 SettingsScreen.kt（SettingsOverview + 2 列快捷瓷砖 + 精确 9 分组 + 长按「关于云取」开发菜单）。
func (a *App) renderMobileSettingsTab(c *ui.Context, s M3Scheme, cfg store.Settings) {
	showDesc := cfg.ShowSettingHints
	renderGroup := func(title, desc string, body func()) {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Column(c).FillWidth().Padding(8, 16, 0, 16).Gap(2).Children(func() {
				ui.Text(c, title).FontSize(14).Bold().TextColor(s.OnSurface)
				if showDesc && desc != "" {
					ui.Text(c, desc).FontSize(12).TextColor(s.OnSurfaceVariant)
				}
			})
			// 1:1 对齐 2.7.48 SettingsSection.kt:45（color = MaterialTheme.colorScheme.surface，与画布自然融合，不做灰底纯白块）
			ui.Column(c).FillWidth().Radius(16).Background(s.Surface).Children(body)
		})
	}

	ui.Scroll(c.Key("mset-scroll")).Fill().Padding(8, 14, 24, 14).Children(func() {
		ui.Column(c).FillWidth().Gap(14).Children(func() {
			// 1. SettingsOverview（SettingsScreen.kt:1808-1848：PrimaryContainer + 34dp 图标块 + 引擎名 + 并发摘要 + 右箭头）
			engineName := "TurboDL"
			if cfg.EngineImpl == "compat" {
				engineName = "内置兼容"
			}
			ov := mobile.Ink(ui.ButtonBase(c.Key("ms-overview")).FillWidth().Padding(11, 13).Radius(16).Background(s.PrimaryContainer).Clip()).Children(func() {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(34).Height(34).Radius(10).Background(s.SurfaceContainerLow).Center().Children(func() {
						ui.Icon(c, MatMemory).Size(19, 19).TextColor(s.OnPrimaryContainer)
					})
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, engineName).FontSize(16).Bold().TextColor(s.OnPrimaryContainer)
						ui.Textf(c, "并发 %d 项 · 每项 %d 连接", cfg.MaxConcurrentTasks, cfg.GlobalThreads).FontSize(12).TextColor(s.OnPrimaryContainer)
					})
					ui.Icon(c, MatChevronRight).Size(20, 20).TextColor(s.OnPrimaryContainer)
				})
			})
			if ov.Clicked() {
				a.pushMobilePage("engine")
			}

			// 2. SettingsQuickActions（SettingsScreen.kt:1851-1891：精确 2 列等宽「主题外观 | 实时日志」）
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				for _, qt := range []struct {
					key, label, page string
					icon             *ui.SVG
				}{
					{"mq-thm", "主题外观", "theme", MatPalette},
					{"mq-log", "实时日志", "logs", MatReceiptLong},
				} {
					tile := qt
					btn := mobile.Ink(ui.ButtonBase(c.Key(tile.key)).Grow(1).Height(62).Padding(10, 8).Radius(14).Background(s.SurfaceContainerLow).Clip().Center()).Children(func() {
						ui.Column(c).Gap(4).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, tile.icon).Size(21, 21).TextColor(s.Primary)
							ui.Text(c, tile.label).FontSize(12).TextColor(s.OnSurface)
						})
					})
					if btn.Clicked() {
						a.pushMobilePage(tile.page)
					}
				}
			})

			// 3. 分组 1：下载任务（SettingsScreen.kt:416-499）
			renderGroup("下载任务", "保存位置、并发与速度", func() {
				dlShort := filepath.Base(cfg.DownloadDir)
				if dlShort == "" || dlShort == "." || strings.EqualFold(dlShort, "Downloads") {
					dlShort = "Download"
				}
				if M3SettingsItem(c, s, "ms-dir", MatFolder, "下载保存目录", cfg.DownloadDir, dlShort, showDesc) {
					go func() {
						paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择下载目录", DefaultPath: cfg.DownloadDir, Directory: true})
						if err == nil && len(paths) > 0 && strings.TrimSpace(paths[0]) != "" {
							a.mu.Lock()
							a.dlDirInput = paths[0]
							_ = a.store.UpdateSettings(func(st *store.Settings) { st.DownloadDir = paths[0] })
							a.setToastLocked("下载目录已更新：" + paths[0])
							a.mu.Unlock()
							a.invalidate()
						}
					}()
				}
				M3Divider(c, s, 50, 16)
				if M3SettingsItem(c, s, "ms-tasks", MatLayers, "最大同时下载任务数", fmt.Sprintf("同时下载 %d 个任务（限制后台并发，避免占满带宽）", cfg.MaxConcurrentTasks), fmt.Sprintf("%d 个任务", cfg.MaxConcurrentTasks), showDesc) {
					next := cfg.MaxConcurrentTasks + 1
					if next > 8 {
						next = 1
					}
					_ = a.store.UpdateSettings(func(st *store.Settings) { st.MaxConcurrentTasks = next })
				}
				M3Divider(c, s, 50, 16)
				if M3SettingsItem(c, s, "ms-threads", MatTuneHoriz, "最大下载线程数", "单任务最大并发连接数（1–512）", fmt.Sprintf("%d 条连接", cfg.GlobalThreads), showDesc) {
					a.pushMobilePage("engine_advanced")
				}
				M3Divider(c, s, 50, 16)
				limStr := "不限速"
				if cfg.SpeedLimitMBPerSec > 0 {
					limStr = fmt.Sprintf("%.1f MB/s", cfg.SpeedLimitMBPerSec)
				}
				if M3SettingsItem(c, s, "ms-limit", MatSpeed, "下载速度限制", limStr, limStr, showDesc) {
					a.pushMobilePage("engine_advanced")
				}
				M3Divider(c, s, 50, 16)
				rc := cfg.RetryCount
				retryLabel := fmt.Sprintf("%d 次", rc)
				if rc == 0 {
					retryLabel = "不重试"
				}
				if M3SettingsItem(c, s, "ms-retry", MatRefresh, "失败自动重试", "失败后自动断点续传重试次数", retryLabel, showDesc) {
					next := 3
					switch rc {
					case 0:
						next = 1
					case 1:
						next = 3
					case 3:
						next = 5
					case 5:
						next = 10
					default:
						next = 0
					}
					_ = a.store.UpdateSettings(func(st *store.Settings) { st.RetryCount = next; st.AutoRetryFailed = next > 0 })
				}
			})

			// 4. 分组 2：下载引擎（SettingsScreen.kt:502-555）
			renderGroup("下载引擎", "选择引擎，调整连接与高级参数", func() {
				if M3SettingsItem(c, s, "ms-eng", MatMemory, "下载引擎", "TurboDL · 自适应并发与断点续传", engineName, showDesc) {
					a.pushMobilePage("engine")
				}
				M3Divider(c, s, 50, 16)
				if M3SettingsItem(c, s, "ms-engadv", MatTuneHoriz, "引擎高级参数", "HTTP、分片、并发、背压与超时", "", showDesc) {
					a.pushMobilePage("engine_advanced")
				}
				M3Divider(c, s, 50, 16)
				pwOn := cfg.PrewarmConnections
				if M3SettingsSwitchItem(c, s, "ms-prewarm", MatBolt, "连接预热", "下载前预建连接并预解析 DNS，起步更快", showDesc, &pwOn) {
					_ = a.store.UpdateSettings(func(st *store.Settings) { st.PrewarmConnections = pwOn })
				}
				M3Divider(c, s, 50, 16)
				ssOn := cfg.SlowStartEnabled
				if M3SettingsSwitchItem(c, s, "ms-slowstart", MatTrendingUp, "慢启动", "并发从少量逐步爬升到设定值，减少瞬时连接冲击", showDesc, &ssOn) {
					_ = a.store.UpdateSettings(func(st *store.Settings) { st.SlowStartEnabled = ssOn })
				}
			})

			// 5. 分组 3：链接解析与插件（SettingsScreen.kt:557-598）
			renderGroup("链接解析与插件", "管理解析能力与链接识别", func() {
				pList := a.plugins.List()
				plDisabled := a.isPluginMarketDisabledLocked()
				plVal := fmt.Sprintf("已安装 %d · 已启用 %d", len(pList), len(pList))
				mktVal := ""
				if plDisabled {
					plVal = "已暂停（安全更新）"
					mktVal = "已暂停（安全更新）"
				}
				if M3SettingsItem(c, s, "ms-pledit", MatExtension, "插件", "导入或粘贴 moejs 脚本扩展解析能力", plVal, showDesc) {
					if plDisabled {
						a.setToastLocked("当前版本处于安全受限状态，请先完成安全修复升级")
					} else {
						a.pushMobilePage("plugin_editor")
					}
				}
				M3Divider(c, s, 50, 16)
				if M3SettingsItem(c, s, "ms-plugins", MatStorefront, "插件市场", "从插件源浏览并安装 · 检查插件更新", mktVal, showDesc) {
					if plDisabled {
						a.setToastLocked("当前版本处于安全受限状态，插件市场已暂不可用")
					} else {
						a.pushMobilePage("plugins")
					}
				}
				M3Divider(c, s, 50, 16)
				clipOn := cfg.ClipboardMonitor
				if M3SettingsSwitchItem(c, s, "ms-clip", MatContentPaste, "自动识别剪贴板", "复制分享链接后自动提示解析", showDesc, &clipOn) {
					_ = a.store.UpdateSettings(func(st *store.Settings) { st.ClipboardMonitor = clipOn })
				}
			})

			// 6. 分组 4：网络访问（SettingsScreen.kt:600-625）
			renderGroup("网络访问", "镜像分发与域名解析", func() {
				mirVal := "自动 / 直连"
				if strings.TrimSpace(cfg.GitHubMirrorPrefix) != "" {
					mirVal = cfg.GitHubMirrorPrefix
				}
				if M3SettingsItem(c, s, "ms-net", MatPublic, "GitHub 网络镜像", "加速插件源、更新检查与远程图片", mirVal, showDesc) {
					a.pushMobilePage("network_config")
				}
				M3Divider(c, s, 50, 16)
				dohVal := "系统 DNS"
				if strings.TrimSpace(cfg.DoHURL) != "" {
					dohVal = cfg.DoHURL
				}
				if M3SettingsItem(c, s, "ms-doh", MatDns, "自定义 DNS (DoH)", "使用系统 DNS 或配置 DNS over HTTPS", dohVal, showDesc) {
					a.pushMobilePage("network_config")
				}
			})

			// 7. 分组 5：后台与通知（SettingsScreen.kt:627-673）
			renderGroup("后台与通知", "让下载在后台继续，随时掌握进度", func() {
				keepAwake := cfg.PreventSleepWhileDL
				if M3SettingsSwitchItem(c, s, "ms-awake", MatBattery, "锁屏后保持下载", "开启后下载时获取 WakeLock 并可加入忽略电池优化白名单", showDesc, &keepAwake) {
					_ = a.store.UpdateSettings(func(st *store.Settings) { st.PreventSleepWhileDL = keepAwake })
					if keepAwake {
						_ = hostRequestIgnoreBatteryOptimization()
					}
				}
				M3Divider(c, s, 50, 16)
				notifOn := cfg.NotificationShowSpeed
				if M3SettingsSwitchItem(c, s, "ms-notif", MatNotifications, "通知栏下载进度", "完整通知：进度条 + 下载速度", showDesc, &notifOn) {
					_ = a.store.UpdateSettings(func(st *store.Settings) {
						st.NotificationShowSpeed = notifOn
						st.SystemNotifications = notifOn
					})
					if notifOn {
						_ = hostOpenNotificationSettings()
					}
				}
			})

			// 8. 分组 6：外观与文件列表（SettingsScreen.kt:675-702：含「显示设置说明」开关！）
			renderGroup("外观与文件列表", "主题配色、显示与浏览体验", func() {
				shOn := cfg.ShowSettingHints
				if M3SettingsSwitchItem(c, s, "ms-hints", MatInfo, "显示设置说明", "在各设置项下方展示详细说明文案", showDesc, &shOn) {
					_ = a.store.UpdateSettings(func(st *store.Settings) { st.ShowSettingHints = shOn })
				}
				M3Divider(c, s, 50, 16)
				if M3SettingsItem(c, s, "ms-theme", MatPalette, "主题与外观", "主题色、动态色彩与深色模式", "", showDesc) {
					a.pushMobilePage("theme")
				}
				M3Divider(c, s, 50, 16)
				thumbOn := cfg.CloudThumbnails
				if M3SettingsSwitchItem(c, s, "ms-thumb", MatImage, "列表缩略图", "图片文件在列表里显示小图", showDesc, &thumbOn) {
					_ = a.store.UpdateSettings(func(st *store.Settings) { st.CloudThumbnails = thumbOn })
				}
			})

			// 9. 分组 7：认证与备份（SettingsScreen.kt:704-726：精确 3 项）
			renderGroup("认证与备份", "导入或加密备份网盘登录信息", func() {
				if M3SettingsItem(c, s, "ms-exauth", MatBackup, "导出网盘认证", "使用至少 8 位口令加密 Cookie/JWT 后导出", "", showDesc) {
					a.pushMobilePage("auth_backup")
				}
				M3Divider(c, s, 50, 16)
				if M3SettingsItem(c, s, "ms-imauth", MatRestore, "导入网盘认证", "选择加密或明文的认证备份文件，恢复网盘登录", "", showDesc) {
					a.pushMobilePage("auth_backup")
				}
				M3Divider(c, s, 50, 16)
				if M3SettingsItem(c, s, "ms-webdav", MatBackup, "WebDAV 加密备份", "在手机与电脑之间恢复网盘认证和下载设置", "", showDesc) {
					a.pushMobilePage("webdav")
				}
			})

			// 10. 分组 8：帮助与反馈（SettingsScreen.kt:728-750：精确 3 项，含「导出日志」）
			renderGroup("帮助与反馈", "查看公告、定位问题与导出记录", func() {
				if M3SettingsItem(c, s, "ms-ann", MatCampaign, "公告与社区", "维护公告、已知问题与交流反馈", "", showDesc) {
					a.pushMobilePage("announcements")
					if len(a.announcements) == 0 {
						a.fetchAnnouncementsLocked()
					}
				}
				M3Divider(c, s, 50, 16)
				if M3SettingsItem(c, s, "ms-logs", MatReceiptLong, "实时日志", "筛选、查看并复制最近日志", "", showDesc) {
					a.pushMobilePage("logs")
				}
				M3Divider(c, s, 50, 16)
				if M3SettingsItem(c, s, "ms-explog", MatArticle, "导出日志", "导出诊断信息与崩溃日志", "", showDesc) {
					var sb strings.Builder
					for _, l := range a.store.Logs() {
						sb.WriteString(fmt.Sprintf("[%s] %s/%s: %s\n", l.Time, l.Level, l.Category, l.Message))
					}
					mygo.Clipboard.WriteText(sb.String())
					a.setToastLocked(fmt.Sprintf("已导出并复制 %d 条诊断日志到剪贴板", len(a.store.Logs())))
				}
			})

			// 11. 分组 9：关于与更新（SettingsScreen.kt:752-807：长按「关于云取」打开隐藏开发菜单）
			renderGroup("关于与更新", "版本信息与项目支持", func() {
				anOn := cfg.AnonymousAnalyticsEnabled
				if M3SettingsSwitchItem(c, s, "ms-anon", MatAnalytics, "匿名使用统计", "仅记录功能结果和匿名安装标识，不包含链接、文件名、账号或 Cookie", showDesc, &anOn) {
					_ = a.store.UpdateSettings(func(st *store.Settings) { st.AnonymousAnalyticsEnabled = anOn })
					if a.analytics != nil {
						a.analytics.SetEnabled(anOn)
					}
				}
				M3Divider(c, s, 50, 16)
				updVal := "v" + version.Current
				if a.checkingUpdate {
					updVal = "检查中…"
				}
				if M3SettingsItem(c, s, "ms-upd", MatSystemUpdate, "检查更新", "检查 GitHub 是否有新版本可用", updVal, showDesc) {
					a.pushMobilePage("update_page")
					a.checkUpdateLocked()
				}
				M3Divider(c, s, 50, 16)
				aboutClicked, aboutLong := M3SettingsItemEx(c, s, "ms-about", MatInfo, "关于云取", "版本信息、支持平台与技术说明", "", showDesc)
				if aboutLong {
					a.showDevMenu = true
				} else if aboutClicked {
					a.pushMobilePage("about")
				}
				M3Divider(c, s, 50, 16)
				if M3SettingsItem(c, s, "ms-support", MatHeart, "支持开发", "微信 / 支付宝扫码支持维护", "", showDesc) {
					a.pushMobilePage("support")
				}
			})
		})
	})
}

// renderMobileNetworkPage 全屏推入的网络代理 / DoH / GitHub 镜像 / SFTP 配置页。
func (a *App) renderMobileNetworkPage(c *ui.Context, p Palette, dark bool) {
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "网络、镜像与 SFTP", nil, nil)
		ui.Scroll(c).Grow(1).FillWidth().Padding(8, 16, 24, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				MobileTonalCard(c, p, dark, 20, 16, func() {
					ui.Text(c, "网络代理 / DoH / GitHub 镜像").FontSize(15).Bold().TextColor(p.OnSurface)
					ui.TextInput(c.Key("mnet-proxy"), &a.proxyInput).Placeholder("代理地址，如 http://127.0.0.1:7897").FillWidth()
					ui.TextInput(c.Key("mnet-doh"), &a.dohInput).Placeholder("DoH 地址（可选）").FillWidth()
					ui.TextInput(c.Key("mnet-mirror"), &a.mirrorInput).Placeholder("GitHub 镜像前缀，如 https://ghfast.top/").FillWidth()
					if MobileFullPillCTA(c.Key("mnet-save"), p, "保存网络设置").Clicked() {
						_ = a.store.UpdateSettings(func(s *store.Settings) {
							s.ProxyURL = strings.TrimSpace(a.proxyInput)
							s.DoHURL = strings.TrimSpace(a.dohInput)
							s.GitHubMirrorPrefix = strings.TrimSpace(a.mirrorInput)
						})
						if err := a.syncResolverNetworkLocked(a.store.Settings()); err != nil {
							a.setToastLocked("网络设置已保存，但" + err.Error())
						} else {
							a.setToastLocked("网络设置已保存并立即生效")
						}
					}
				})
				MobileTonalCard(c, p, dark, 20, 16, func() {
					ui.Text(c, "SFTP 凭据与主机校验").FontSize(15).Bold().TextColor(p.OnSurface)
					ui.TextInput(c.Key("msftp-u"), &a.sftpUserInput).Placeholder("SFTP 用户名").FillWidth()
					ui.TextInput(c.Key("msftp-p"), &a.sftpPassInput).Password().Placeholder("SFTP 密码（可选）").FillWidth()
					ui.TextInput(c.Key("msftp-kh"), &a.sftpKnownInput).Placeholder("known_hosts 路径").FillWidth()
					if MobileTonalPillBtn(c.Key("msftp-save"), p, "保存 SFTP 配置").Clicked() {
						_ = a.store.UpdateSettings(func(s *store.Settings) {
							s.SFTPUsername = strings.TrimSpace(a.sftpUserInput)
							s.SFTPPassword = a.sftpPassInput
							s.SFTPKnownHosts = strings.TrimSpace(a.sftpKnownInput)
						})
						a.setToastLocked("SFTP 配置已保存")
					}
				})
			})
		})
	})
}

// renderMobileProviderConcurrencyPage 全屏推入的分网盘安全并发调节页。
func (a *App) renderMobileProviderConcurrencyPage(c *ui.Context, p Palette, cfg store.Settings, dark bool) {
	ui.Column(c).Fill().Children(func() {
		a.renderMobileSubTopBar(c, p, "分网盘安全并发", nil, func() {
			if MobileSubtlePillBtn(c.Key("mpcap-reset"), p, dark, "恢复默认").Clicked() {
				_ = a.store.UpdateSettings(func(s *store.Settings) {
					s.ProviderSafeCapEnabled = true
					s.ProviderThreadOverrides = map[string]int{}
				})
				a.setToastLocked("已恢复全部分网盘默认并发")
			}
		})
		ui.Scroll(c).Grow(1).FillWidth().Padding(8, 16, 24, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				MobileTonalCard(c, p, dark, 20, 14, func() {
					safeCap := cfg.ProviderSafeCapEnabled
					if MobileSwitchRow(c, p, "mpcap-sw", "启用分网盘默认安全兜底", "降低限速与 429/503 风险，可按网盘单独调高", &safeCap) {
						_ = a.store.UpdateSettings(func(s *store.Settings) { s.ProviderSafeCapEnabled = safeCap })
					}
				})
				presets := []int{4, 8, 16, 32, 64, 128}
				for _, prof := range policy.ManagedProviders {
					pr := prof
					eff := policy.EffectiveConnections(pr.Key, "", cfg.GlobalThreads, 0, cfg.ProviderSafeCapEnabled, cfg.ProviderThreadOverrides, policy.MaxDownloadThreads)
					ov, hasOv := cfg.ProviderThreadOverrides[pr.Key]
					MobileTonalCard(c.Key("mpcr-"+pr.Key), p, dark, 18, 12, func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
							ui.Text(c, pr.DisplayName).FontSize(14).Bold().TextColor(p.OnSurface).Grow(1)
							ui.Textf(c, "当前 %d 线程", eff).FontSize(12).Bold().TextColor(p.Primary)
						})
						ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
							for _, n := range presets {
								v := n
								if FilterChip(c.Key(fmt.Sprintf("mpcv-%s-%d", pr.Key, v)), p, strconv.Itoa(v), hasOv && ov == v).Clicked() {
									_ = a.store.UpdateSettings(func(s *store.Settings) { s.ProviderThreadOverrides[pr.Key] = v })
								}
							}
							if FilterChip(c.Key("mpcgl-"+pr.Key), p, "跟随全局", hasOv && ov == policy.FollowGlobal).Clicked() {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.ProviderThreadOverrides[pr.Key] = policy.FollowGlobal })
							}
						})
					})
				}
			})
		})
	})
}
