package uiapp

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/jiayuxuan123/yunget-mygo/internal/cdp"
	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

func (a *App) openAccountDialogLocked(key string) {
	a.accountDialogKey = key
	a.accErr = ""
	a.accAddAsNew = false
	a.accMode = 0
	if nick, sec, ok := a.store.AccountSecret(key); ok {
		a.accNickInput = nick
		a.accCredInput = sec
	} else {
		a.accNickInput = ""
		a.accCredInput = ""
	}
	a.accRemarkInput = ""
}

func (a *App) renderModalShell(c *ui.Context, p Palette, key string, maxW float32, title string, onClose func(), body func()) {
	scrim := ui.RGBA(0x01, 0x12, 0x28, 0x66)
	ui.Box(c.Key("modal-"+key)).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(scrim).Center().Padding(24).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(maxW).MaxHeight(640).Padding(20).Gap(14).Radius(20).Background(p.Surface).Border(1, p.OutlineVariant).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, title).FontSize(18).Bold().TextColor(p.OnSurface).Grow(1)
				if OutlinedBtn(c.Key("mclose-"+key), p, "关闭").Clicked() {
					onClose()
				}
			})
			HDivider(c, p)
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(12).Children(body)
			})
		})
	})
}

func (a *App) renderModals(c *ui.Context, p Palette, cfg store.Settings) {
	// 0. 最高优先级：应用内嵌网页登录 & 应用内媒体预览弹窗
	if a.renderInAppWebLoginModal(c, p) {
		return
	}
	if a.renderMediaPreviewModal(c, p) {
		return
	}

	// 1. 更新后分网盘安全并发说明弹窗
	if cfg.ConcurrencyNoticeSeenVer < policy.ConcurrencyNoticeVersion && !a.showProviderConcurrency {
		a.renderModalShell(c, p, "conc-notice", 560, "分网盘安全并发策略说明", func() {
			_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConcurrencyNoticeSeenVer = policy.ConcurrencyNoticeVersion })
		}, func() {
			ui.Textf(c, "普通直链与 GitHub 继续放行至你的全局设定（当前 %d 线程，最高 512）；已知网盘已自动套用默认安全上限以减少 429/503 与账号风控（百度 4、迅雷 8、UC/115 16、123/139/光鸭/蓝奏/小飞机/城通 32、夸克 64）。", cfg.GlobalThreads).FontSize(13).TextColor(p.OnSurface)
			ui.Text(c, "这些上限全部是可编辑默认值：你可以随时针对单个网盘调高、调低、设为跟随全局，或一键关闭兜底。").FontSize(12).TextColor(p.OnSurfaceVariant)
			ui.Row(c).FillWidth().Justify(ui.End).Gap(10).Children(func() {
				if OutlinedBtn(c.Key("cn-ok"), p, "我知道了").Clicked() {
					_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConcurrencyNoticeSeenVer = policy.ConcurrencyNoticeVersion })
				}
				if PrimaryBtn(c.Key("cn-tune"), p, "立即快捷调节").Clicked() {
					_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConcurrencyNoticeSeenVer = policy.ConcurrencyNoticeVersion })
					a.showProviderConcurrency = true
				}
			})
		})
		return
	}

	// 2. 分网盘并发快捷调节弹窗
	if a.showProviderConcurrency {
		a.renderModalShell(c, p, "prov-quick", 680, "分网盘并发快捷调节", func() { a.showProviderConcurrency = false }, func() {
			safeCap := cfg.ProviderSafeCapEnabled
			if ToggleRow(c, p, "pq-safe", "启用分网盘默认安全兜底", "关闭后所有未单独自定义的网盘均跟随全局线程数", &safeCap) {
				_ = a.store.UpdateSettings(func(s *store.Settings) { s.ProviderSafeCapEnabled = safeCap })
			}
			HDivider(c, p)
			presets := []int{4, 8, 16, 32, 64, 128}
			for _, prof := range policy.ManagedProviders {
				pr := prof
				eff := policy.EffectiveConnections(pr.Key, "", cfg.GlobalThreads, 0, cfg.ProviderSafeCapEnabled, cfg.ProviderThreadOverrides, policy.MaxDownloadThreads)
				ov, hasOv := cfg.ProviderThreadOverrides[pr.Key]
				status := fmt.Sprintf("默认 %d · 生效 %d", pr.DefaultSafeCap, eff)
				if hasOv && ov == policy.FollowGlobal {
					status = fmt.Sprintf("跟随全局 · 生效 %d", eff)
				} else if hasOv {
					status = fmt.Sprintf("自定义 %d · 生效 %d", ov, eff)
				}
				ui.Column(c.Key("pqr-"+pr.Key)).FillWidth().Padding(10).Gap(6).Radius(12).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, pr.DisplayName).FontSize(13).Bold().TextColor(p.OnSurface).Grow(1)
						DesktopPill(c, p, status)
					})
					ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
						for _, n := range presets {
							v := n
							if FilterChip(c.Key(fmt.Sprintf("pq-%s-%d", pr.Key, v)), p, strconv.Itoa(v), hasOv && ov == v).Clicked() {
								_ = a.store.UpdateSettings(func(s *store.Settings) { s.ProviderThreadOverrides[pr.Key] = v })
							}
						}
						if FilterChip(c.Key("pq-gl-"+pr.Key), p, "跟随全局", hasOv && ov == policy.FollowGlobal).Clicked() {
							_ = a.store.UpdateSettings(func(s *store.Settings) { s.ProviderThreadOverrides[pr.Key] = policy.FollowGlobal })
						}
						if OutlinedBtn(c.Key("pq-rs-"+pr.Key), p, "默认").Clicked() {
							_ = a.store.UpdateSettings(func(s *store.Settings) { delete(s.ProviderThreadOverrides, pr.Key) })
						}
					})
				})
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(10).Children(func() {
				if OutlinedBtn(c.Key("pq-reset-all"), p, "全部恢复默认").Clicked() {
					_ = a.store.UpdateSettings(func(s *store.Settings) {
						s.ProviderSafeCapEnabled = true
						s.ProviderThreadOverrides = map[string]int{}
					})
					a.setToastLocked("已恢复全部分网盘默认安全并发")
				}
				if PrimaryBtn(c.Key("pq-done"), p, "完成").Clicked() {
					a.showProviderConcurrency = false
				}
			})
		})
		return
	}

	// 3. 多账号管理与登录弹窗（1:1 对齐 DesktopAccountDialog）
	if a.accountDialogKey != "" {
		kind := FindDriveKind(a.accountDialogKey)
		accs := a.store.AccountsOf(kind.Key)
		a.renderModalShell(c, p, "acc-"+kind.Key, 600, "账号管理："+kind.DisplayName, func() { a.accountDialogKey = "" }, func() {
			if len(accs) > 0 {
				ui.Textf(c, "已保存账号（%d 个）", len(accs)).FontSize(13).Bold().TextColor(p.OnSurface)
				for _, ac := range accs {
					acc := ac
					ui.Row(c.Key("accrow-"+acc.ID)).FillWidth().Padding(8, 10).Gap(8).Radius(10).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).AlignItems(ui.Center).Children(func() {
						StatusDot(c, p, acc.IsPrimary)
						ui.Text(c, acc.DisplayLabel()).FontSize(13).Bold().TextColor(p.OnSurface).Grow(1)
						if acc.IsPrimary {
							DesktopPillColors(c, "主账号", p.PrimaryContainer, p.OnPrimaryContainer)
						} else if OutlinedBtn(c.Key("acc-pri-"+acc.ID), p, "设为主账号").Clicked() {
							_ = a.store.SetPrimaryAccount(kind.Key, acc.ID)
							a.setToastLocked("已切换主账号：" + acc.DisplayLabel())
						}
						if OutlinedBtn(c.Key("acc-del-"+acc.ID), p, "移除").Clicked() {
							_ = a.store.DeleteAccountByID(acc.ID)
							a.setToastLocked("已移除账号")
						}
					})
				}
				HDivider(c, p)
			}

			ui.Row(c).Gap(8).Wrap().Children(func() {
				if FilterChip(c.Key("am-man"), p, "手动凭证", a.accMode == 0).Clicked() {
					a.accMode = 0
				}
				if FilterChip(c.Key("am-web"), p, "网页登录", a.accMode == 1).Clicked() {
					a.accMode = 1
				}
				if FilterChip(c.Key("am-pwd"), p, "账号密码登录", a.accMode == 2).Clicked() {
					a.accMode = 2
				}
				if kind.Key == "xunlei" || kind.Key == "guangya" {
					if FilterChip(c.Key("am-sms"), p, "短信验证码登录", a.accMode == 3).Clicked() {
						a.accMode = 3
					}
				}
			})

			if a.accMode == 3 {
				ui.Text(c, "直接通过手机号接收官方短信验证码登录迅雷 / 光鸭（令牌自动 AES-256-GCM 加密保存）。").FontSize(12).TextColor(p.OnSurfaceVariant)
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c.Key("acc-sms-phone"), &a.accSmsPhone).Placeholder("请输入手机号（如 13800138000）").Grow(1)
					if TonalButton(c.Key("acc-sms-send"), p, "发送验证码").Disabled(a.accSmsBusy || len(strings.TrimSpace(a.accSmsPhone)) < 6).Clicked() {
						a.accSmsBusy = true
						a.accErr = ""
						a.accSmsHint = "正在请求官方发送短信验证码…"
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
				ui.TextInput(c.Key("acc-sms-code"), &a.accSmsCode).Placeholder("输入收到的短信验证码").FillWidth()
				if PrimaryBtn(c.Key("acc-sms-submit"), p, "短信登录并加密保存").Disabled(a.accSmsBusy || a.accSmsChallenge == nil || len(strings.TrimSpace(a.accSmsCode)) < 4).Clicked() {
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
							a.setToastLocked(k.DisplayName + " 短信登录成功并已加密保存")
						}
						a.mu.Unlock()
						a.invalidate()
					}()
				}
			}

			if a.accMode == 2 {
				ui.Text(c, "支持 123 云盘、小飞机、蓝奏优享、光鸭等平台直接使用账号密码登录（凭据自动 AES-256-GCM 加密保存）。").FontSize(12).TextColor(p.OnSurfaceVariant)
				ui.TextInput(c.Key("acc-pwd-user"), &a.accUserInput).Placeholder("手机号 / 用户名 / 邮箱").FillWidth()
				ui.TextInput(c.Key("acc-pwd-pass"), &a.accPassInput).Password().Placeholder("密码").FillWidth()
				if PrimaryBtn(c.Key("acc-pwd-submit"), p, "登录并加密保存").Disabled(a.accPwdBusy || strings.TrimSpace(a.accUserInput) == "" || a.accPassInput == "").Clicked() {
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
							a.setToastLocked(k.DisplayName + " 密码登录成功并已加密保存")
						}
						a.mu.Unlock()
						a.invalidate()
					}()
				}
			}

			if a.accMode == 1 {
				ui.Text(c, "推荐使用「应用内嵌网页登录」（Windows 与 Android 双端通用，登录完成后自动捕获含 HttpOnly 的完整 Cookie 并加密保存），也支持外部 Edge/Chrome CDP 自动登录。").FontSize(12).TextColor(p.OnSurfaceVariant)
				ui.Row(c).Gap(8).Wrap().Children(func() {
					if PrimaryBtn(c.Key("acc-inapp-wv"), p, "应用内嵌网页登录（推荐 · 自动捕获 Cookie）").Clicked() {
						a.openInAppWebLoginLocked(kind)
					}
					if TonalButton(c.Key("acc-cdp-auto"), p, "外部浏览器自动登录 (CDP)").Disabled(a.cdpBusy).Clicked() {
						a.cdpBusy = true
						a.cdpStatus = "正在启动本机浏览器并监听登录态…"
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
								a.accCredInput = ck
								_ = a.store.SaveAccountEx(k.Key, nick, rem, ck, -1, -1, addNew)
								a.cdpStatus = ""
								a.accountDialogKey = ""
								a.setToastLocked(k.DisplayName + " 登录成功（" + nick + "），已加密保存")
							}
							a.mu.Unlock()
							a.invalidate()
						}()
					}
					if OutlinedBtn(c.Key("acc-open-browser"), p, "外部浏览器打开").Clicked() {
						_ = platform.OpenURL(kind.WebLoginURL)
					}
				})
				if a.cdpStatus != "" {
					ui.Text(c, a.cdpStatus).FontSize(12).TextColor(p.Primary)
				}
			}

			ui.Text(c, kind.CredentialHint).FontSize(12).TextColor(p.OnSurfaceVariant)
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.TextInput(c.Key("acc-nick"), &a.accNickInput).Placeholder("昵称（可选）").Grow(1)
				ui.TextInput(c.Key("acc-rem"), &a.accRemarkInput).Placeholder("备注（如：主力号）").Grow(1)
			})
			ui.TextArea(c.Key("acc-cred"), &a.accCredInput).Placeholder("粘贴 " + kind.CredentialLabel + "…").Height(110)
			if len(accs) > 0 {
				ToggleRow(c, p, "acc-addnew", "作为新增账号保存", "关闭则更新当前主账号凭证", &a.accAddAsNew)
			}
			if a.accErr != "" {
				ui.Text(c, a.accErr).FontSize(12).TextColor(p.Error)
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(10).Children(func() {
				if PrimaryBtn(c.Key("acc-save"), p, "AES-GCM 加密保存").Clicked() {
					sec := strings.TrimSpace(a.accCredInput)
					if sec == "" {
						a.accErr = "凭证不能为空"
					} else {
						nick := strings.TrimSpace(a.accNickInput)
						if nick == "" {
							nick = kind.DisplayName + "账号"
						}
						if err := a.store.SaveAccountEx(kind.Key, nick, a.accRemarkInput, sec, -1, -1, a.accAddAsNew); err != nil {
							a.accErr = "保存失败：" + err.Error()
						} else {
							a.setToastLocked(kind.DisplayName + " 账号已加密保存")
							a.accountDialogKey = ""
						}
					}
				}
			})
		})
		return
	}

	// 4. 新建下载任务弹窗
	if a.showNewDownload {
		a.renderModalShell(c, p, "new-dl", 560, "新建下载任务", func() { a.showNewDownload = false }, func() {
			ui.TextInput(c.Key("ndl-url"), &a.newDlURL).Placeholder("输入 HTTP/HTTPS 直链、HLS/DASH 或磁力链接…").FillWidth()
			ui.TextInput(c.Key("ndl-name"), &a.newDlName).Placeholder("保存文件名（留空自动识别）").FillWidth()
			ui.TextInput(c.Key("ndl-sha"), &a.newDlSHA).Placeholder("预期 SHA-256（可选，用于完整性校验）").FillWidth()
			ui.Row(c).FillWidth().Justify(ui.End).Gap(10).Children(func() {
				if OutlinedBtn(c.Key("ndl-cancel"), p, "取消").Clicked() {
					a.showNewDownload = false
				}
				if PrimaryBtn(c.Key("ndl-ok"), p, "立即开始下载").Disabled(strings.TrimSpace(a.newDlURL) == "").Clicked() {
					a.enqueueItemWithSHALocked(parser.ResolvedItem{
						URL:      strings.TrimSpace(a.newDlURL),
						Name:     strings.TrimSpace(a.newDlName),
						Platform: "direct",
					}, strings.TrimSpace(a.newDlSHA))
					a.newDlURL = ""
					a.newDlName = ""
					a.newDlSHA = ""
					a.showNewDownload = false
					a.currentTab = TabDownload
					a.dlFilter = DlFilterActive
				}
			})
		})
		return
	}

	// 5. Ctrl+K 命令面板（1:1 对齐 DesktopCommandPaletteDialog）
	if a.showCommandPalette {
		a.renderModalShell(c, p, "cmdk", 580, "命令面板 (Ctrl+K)", func() { a.showCommandPalette = false }, func() {
			ui.TextInput(c.Key("cmdk-q"), &a.cmdQuery).Placeholder("输入关键词快速跳转页面、切换主题、管理账号或控制下载…").AutoFocus().FillWidth()
			q := strings.ToLower(strings.TrimSpace(a.cmdQuery))
			type cmdItem struct {
				id, title, sub, shortcut, kw string
				run                          func()
			}
			cmds := []cmdItem{
				{"nav-0", "跳转到：智能解析", "解析网盘、视频、GitHub 与直链", "Ctrl+1", "resolve parse jiexi", func() { a.currentTab = TabResolve }},
				{"nav-1", "跳转到：个人网盘", "浏览、搜索与管理 11 大网盘", "Ctrl+2", "drive cloud wangpan", func() { a.currentTab = TabDrive }},
				{"nav-2", "跳转到：下载队列", "管理 TurboDL 多协议并发任务", "Ctrl+3", "download xiazai queue", func() { a.currentTab = TabDownload }},
				{"nav-3", "跳转到：设置与运维", "引擎、代理、主题、插件与日志", "Ctrl+4", "settings shezhi", func() { a.currentTab = TabSettings }},
				{"new-dl", "新建下载任务", "手动输入直链 / HLS / 磁力链接", "Ctrl+N", "new download", func() { a.showNewDownload = true }},
				{"prov-c", "打开分网盘并发快捷调节", "按网盘独立调高/调低或关闭兜底", "", "concurrency threads", func() { a.showProviderConcurrency = true }},
				{"pause-a", "暂停全部下载任务", "暂停所有活跃任务", "", "pause all", func() { a.pauseAllLocked() }},
				{"resume-a", "继续全部下载任务", "恢复已暂停或失败任务", "", "resume all", func() { a.resumeAllLocked() }},
				{"open-dir", "打开默认下载目录", cfg.DownloadDir, "", "folder explorer", func() { _ = platform.OpenFolder(cfg.DownloadDir) }},
				{"logs", "打开运行日志查看器", "查看、过滤并复制诊断日志", "", "log debug", func() { a.showLogViewer = true }},
				{"webdav", "打开 WebDAV 加密备份", "上传或恢复跨端配置与账号", "", "webdav backup", func() { a.showWebDAV = true }},
				{"th-lt", "切换外观主题：浅色", "Astryx 浅色主题", "", "theme light", func() { _ = a.store.UpdateSettings(func(s *store.Settings) { s.ThemeMode = store.ThemeLight }) }},
				{"th-dk", "切换外观主题：深色", "Astryx 深色主题", "", "theme dark", func() { _ = a.store.UpdateSettings(func(s *store.Settings) { s.ThemeMode = store.ThemeDark }) }},
			}
			for _, item := range cmds {
				it := item
				if q != "" && !strings.Contains(strings.ToLower(it.title+" "+it.sub+" "+it.kw), q) {
					continue
				}
				btn := ui.ButtonBase(c.Key("cmd-"+it.id)).FillWidth().Padding(8, 12).Radius(10).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, it.title).FontSize(13).Bold().TextColor(p.OnSurface)
							if it.sub != "" {
								ui.Text(c, it.sub).FontSize(11).TextColor(p.OnSurfaceVariant)
							}
						})
						if it.shortcut != "" {
							DesktopPill(c, p, it.shortcut)
						}
					})
				})
				if btn.Clicked() {
					a.showCommandPalette = false
					it.run()
				}
			}
		})
		return
	}

	// 6. 日志查看器弹窗
	if a.showLogViewer {
		logs := a.store.Logs()
		a.renderModalShell(c, p, "logs", 680, "运行日志查看器", func() { a.showLogViewer = false }, func() {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.TextInput(c.Key("log-flt"), &a.logFilter).Placeholder("过滤日志关键词…").Grow(1)
				if OutlinedBtn(c.Key("log-cp"), p, "复制全部").Clicked() {
					var sb strings.Builder
					for _, l := range logs {
						sb.WriteString(fmt.Sprintf("[%s] [%s/%s] %s\n", l.Time, l.Level, l.Category, l.Message))
					}
					mygo.Clipboard.WriteText(sb.String())
					a.setToastLocked("已复制诊断日志")
				}
				if OutlinedBtn(c.Key("log-clr"), p, "清空").Clicked() {
					a.store.ClearLogs()
				}
			})
			fq := strings.ToLower(strings.TrimSpace(a.logFilter))
			for i := len(logs) - 1; i >= 0; i-- {
				l := logs[i]
				line := fmt.Sprintf("[%s] [%s/%s] %s", l.Time, l.Level, l.Category, l.Message)
				if fq != "" && !strings.Contains(strings.ToLower(line), fq) {
					continue
				}
				ui.Text(c, line).FontSize(11).TextColor(p.OnSurfaceVariant)
			}
		})
		return
	}

	// 7. WebDAV 加密备份弹窗
	if a.showWebDAV {
		a.renderModalShell(c, p, "webdav", 540, "WebDAV 加密备份与恢复", func() { a.showWebDAV = false }, func() {
			ui.TextInput(c.Key("wd-url"), &a.webdavURLIn).Placeholder("WebDAV HTTPS 文件地址（例如 https://dav.example.com/yunget.json）").FillWidth()
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.TextInput(c.Key("wd-usr"), &a.webdavUserIn).Placeholder("用户名").Grow(1)
				ui.TextInput(c.Key("wd-pwd"), &a.webdavPassIn).Password().Placeholder("应用密码").Grow(1)
			})
			if a.webdavStatus != "" {
				ui.Text(c, a.webdavStatus).FontSize(12).TextColor(p.Primary)
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
				if OutlinedBtn(c.Key("wd-pull"), p, "从云端恢复").Disabled(a.webdavBusy).Clicked() {
					urlStr, usr, pwd := a.webdavURLIn, a.webdavUserIn, a.webdavPassIn
					_ = a.store.UpdateSettings(func(s *store.Settings) { s.WebDAVURL = urlStr; s.WebDAVUser = usr })
					a.webdavBusy = true
					a.webdavStatus = "正在从 WebDAV 拉取并解密恢复…"
					go func() {
						err := a.store.RestoreWebDAV(urlStr, usr, pwd)
						a.mu.Lock()
						a.webdavBusy = false
						if err != nil {
							a.webdavStatus = "恢复失败：" + err.Error()
						} else {
							a.webdavStatus = "WebDAV 恢复成功"
							a.setToastLocked("已从 WebDAV 恢复配置与账号")
						}
						a.mu.Unlock()
						a.invalidate()
					}()
				}
				if PrimaryBtn(c.Key("wd-push"), p, "上传备份").Disabled(a.webdavBusy).Clicked() {
					urlStr, usr, pwd := a.webdavURLIn, a.webdavUserIn, a.webdavPassIn
					_ = a.store.UpdateSettings(func(s *store.Settings) { s.WebDAVURL = urlStr; s.WebDAVUser = usr })
					a.webdavBusy = true
					a.webdavStatus = "正在加密并上传配置到 WebDAV…"
					go func() {
						err := a.store.UploadWebDAV(urlStr, usr, pwd)
						a.mu.Lock()
						a.webdavBusy = false
						if err != nil {
							a.webdavStatus = "上传失败：" + err.Error()
						} else {
							a.webdavStatus = "WebDAV 上传成功"
							a.setToastLocked("WebDAV 备份上传成功")
						}
						a.mu.Unlock()
						a.invalidate()
					}()
				}
			})
		})
		return
	}

	// 8. 任务详情与实时速度曲线弹窗
	if a.detailTaskID != "" {
		var found *store.DownloadRecord
		for i := range a.tasks {
			if a.tasks[i].ID == a.detailTaskID {
				found = &a.tasks[i]
				break
			}
		}
		if found == nil {
			a.detailTaskID = ""
		} else {
			samples := a.speedHistory[found.ID]
			a.renderModalShell(c, p, "tdet", 600, "任务详情："+found.FileName, func() { a.detailTaskID = "" }, func() {
				ui.Textf(c, "状态：%s · 来源：%s · 目标并发：%d 线程", turbodl.StateLabel(found.State), found.SourceLabel, found.Connections).FontSize(13).TextColor(p.OnSurface)
				ui.Textf(c, "进度：%s / %s · 实时速率：%s", FormatBytes(int64(found.Downloaded)), FormatBytes(found.TotalBytes), FormatSpeed(found.SpeedBytesSec)).FontSize(12).TextColor(p.Primary)
				ui.Text(c, "保存路径："+found.SavePath).FontSize(11).TextColor(p.OnSurfaceVariant)
				ui.Text(c, "源地址："+found.URL).FontSize(11).TextColor(p.OnSurfaceVariant)
				// 实时速度柱状曲线（纯 Go GPU 绘制）
				ui.Box(c).FillWidth().Height(96).Radius(10).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Draw(func(pt *ui.Painter, r ui.Rect) {
					if len(samples) == 0 {
						return
					}
					var maxV uint64 = 1
					for _, v := range samples {
						if v > maxV {
							maxV = v
						}
					}
					n := len(samples)
					barW := (r.W - 16) / float32(n)
					if barW < 2 {
						barW = 2
					}
					for i, v := range samples {
						h := float32(v) / float32(maxV) * (r.H - 16)
						if h < 2 {
							h = 2
						}
						x := r.X + 8 + float32(i)*barW
						y := r.Y + r.H - 8 - h
						pt.Fill(ui.Rect{X: x, Y: y, W: barW - 1, H: h}, p.Primary, 2)
					}
				})
			})
		}
		return
	}

	// 9. 移除任务二次确认弹窗（含删除本地文件复选框）
	if a.removeTaskID != "" {
		idx := -1
		for i := range a.tasks {
			if a.tasks[i].ID == a.removeTaskID {
				idx = i
				break
			}
		}
		if idx < 0 {
			a.removeTaskID = ""
		} else {
			tk := a.tasks[idx]
			a.renderModalShell(c, p, "rmtask", 460, "移除下载任务", func() { a.removeTaskID = "" }, func() {
				ui.Textf(c, "确定移除任务「%s」吗？未完成的临时缓存将被清理。", tk.FileName).FontSize(13).TextColor(p.OnSurface)
				if tk.State == turbodl.StateCompleted {
					ToggleRow(c, p, "rm-local", "同时删除本地已下载文件", tk.SavePath, &a.removeDeleteLocal)
				}
				ui.Row(c).FillWidth().Justify(ui.End).Gap(10).Children(func() {
					if OutlinedBtn(c.Key("rm-cancel"), p, "取消").Clicked() {
						a.removeTaskID = ""
					}
					if PrimaryBtn(c.Key("rm-ok"), p, "移除").Clicked() {
						if tk.EngineTaskID > 0 {
							_ = a.engine.Control(tk.EngineTaskID, turbodl.CmdCancel)
							_ = a.engine.Forget(tk.EngineTaskID)
						}
						if a.removeDeleteLocal && tk.SavePath != "" {
							_ = os.Remove(tk.SavePath)
						}
						a.tasks = append(a.tasks[:idx], a.tasks[idx+1:]...)
						_ = a.store.SaveTasks(a.tasks)
						a.removeTaskID = ""
						a.setToastLocked("已移除任务：" + tk.FileName)
					}
				})
			})
		}
		return
	}

	// 10. 自动关机 60 秒取消弹窗
	if a.shutdownScheduled {
		a.renderModalShell(c, p, "shutdown", 440, "全部下载已完成，即将关机", func() {}, func() {
			ui.Text(c, "系统已计划在 60 秒后自动关机。如需继续使用电脑，请点击下方按钮立即取消。").FontSize(13).TextColor(p.OnSurface)
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				if PrimaryBtn(c.Key("shut-cancel"), p, "取消关机").Clicked() {
					_ = platform.CancelScheduledShutdown()
					a.shutdownScheduled = false
					a.setToastLocked("已取消自动关机")
				}
			})
		})
		return
	}

	// 11. Phase 2 弹窗（书签 / 官方公告 / 官方社区 / 插件市场与回滚中心）
	a.renderPhase2Modals(c, p, cfg)
}
