package uiapp

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/cdp"
	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

type webdavExtraState struct {
	encPass string
}

var webdavExtraMap = map[*App]*webdavExtraState{}

func (a *App) webdavExtra() *webdavExtraState {
	st := webdavExtraMap[a]
	if st == nil {
		st = &webdavExtraState{}
		webdavExtraMap[a] = st
	}
	return st
}

func (a *App) startWebDAVTransferLocked(upload bool) {
	if a.webdavBusy {
		return
	}
	urlStr, usr, pwd := a.webdavURLIn, a.webdavUserIn, a.webdavPassIn
	rawEncPass := a.webdavExtra().encPass
	backupPass := rawEncPass
	if backupPass == "" {
		backupPass = pwd
	}
	var passEnc, backupEnc string
	if pwd != "" {
		if enc, eerr := a.store.Encrypt(pwd, "webdav:password"); eerr == nil {
			passEnc = enc
		}
	}
	if rawEncPass != "" {
		if enc, eerr := a.store.Encrypt(rawEncPass, "webdav:backup_pass"); eerr == nil {
			backupEnc = enc
		}
	}
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.WebDAVURL = urlStr
		s.WebDAVUser = usr
		s.WebDAVPasswordEnc = passEnc
		s.WebDAVBackupPassEnc = backupEnc
	})
	a.webdavBusy = true
	if upload {
		a.webdavStatus = "正在以 YUNX_AUTH_V2 加密并上传到 WebDAV…"
	} else {
		a.webdavStatus = "正在从 WebDAV 拉取并解密恢复…"
	}
	go func() {
		var err error
		if upload {
			err = a.store.UploadWebDAVEncrypted(urlStr, usr, pwd, backupPass)
		} else {
			err = a.store.RestoreWebDAVEncrypted(urlStr, usr, pwd, backupPass)
		}
		a.mu.Lock()
		a.webdavBusy = false
		if err != nil {
			if upload {
				a.webdavStatus = "上传失败：" + err.Error()
			} else {
				a.webdavStatus = "恢复失败：" + err.Error()
			}
		} else if upload {
			a.webdavStatus = "WebDAV 加密备份上传成功"
			a.setToastLocked("WebDAV 备份上传成功")
		} else {
			a.webdavStatus = "WebDAV 恢复成功"
			a.setToastLocked("已从 WebDAV 恢复配置与账号")
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) sendSmsCodeLocked(kind DriveKind) {
	if a.accSmsBusy || len(strings.TrimSpace(a.accSmsPhone)) < 6 {
		return
	}
	a.accSmsBusy = true
	a.accErr = ""
	a.accSmsHint = "正在请求官方发送短信验证码…"
	ph := strings.TrimSpace(a.accSmsPhone)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		ch, err := a.resolver.SendSmsCode(ctx, kind.Key, ph)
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

func (a *App) submitSmsLoginLocked(kind DriveKind) {
	if a.accSmsBusy || a.accSmsChallenge == nil || len(strings.TrimSpace(a.accSmsCode)) < 4 {
		return
	}
	a.accSmsBusy = true
	a.accErr = ""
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
			_ = a.store.SaveAccountEx(kind.Key, nick, rem, sec, -1, -1, addNew)
			a.saveAccountToPluginVault(kind.Key, nick, sec)
			a.accSmsCode = ""
			a.accSmsChallenge = nil
			a.accSmsHint = ""
			a.accountDialogKey = ""
			reloginID := a.reloginAccountID
			a.reloginAccountID = ""
			if resumed := a.autoResumeTasksForReloggedAccountLocked(kind.Key, reloginID); resumed == 0 {
				a.setToastLocked(kind.DisplayName + " 短信登录成功并已加密保存")
			}
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) submitPasswordLoginLocked(kind DriveKind) {
	if a.accPwdBusy || strings.TrimSpace(a.accUserInput) == "" || a.accPassInput == "" {
		return
	}
	a.accPwdBusy = true
	a.accErr = ""
	u := a.accUserInput
	pw := a.accPassInput
	rem := a.accRemarkInput
	addNew := a.accAddAsNew
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		sec, nick, err := a.resolver.LoginWithPassword(ctx, kind.Key, u, pw)
		a.mu.Lock()
		a.accPwdBusy = false
		if err != nil {
			a.accErr = err.Error()
		} else {
			_ = a.store.SaveAccountEx(kind.Key, nick, rem, sec, -1, -1, addNew)
			a.saveAccountToPluginVault(kind.Key, nick, sec)
			a.accPassInput = ""
			a.accountDialogKey = ""
			reloginID := a.reloginAccountID
			a.reloginAccountID = ""
			if resumed := a.autoResumeTasksForReloggedAccountLocked(kind.Key, reloginID); resumed == 0 {
				a.setToastLocked(kind.DisplayName + " 密码登录成功并已加密保存")
			}
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) submitNewDownloadLocked() {
	rawURL := strings.TrimSpace(a.newDlURL)
	if rawURL == "" {
		return
	}
	a.enqueueItemWithSHALocked(parser.ResolvedItem{
		URL:      rawURL,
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

func (a *App) openAccountDialogLocked(key string) {
	kind := a.findDriveKindOrPluginLocked(key)
	a.accountDialogKey = kind.Key
	a.accErr = ""
	accs := a.store.AccountsOf(kind.Key)
	a.accAddAsNew = len(accs) > 0
	if kind.SupportsPasswordLogin {
		a.accMode = 2
	} else if strings.TrimSpace(kind.WebLoginURL) != "" {
		a.accMode = 1
	} else {
		a.accMode = 0
	}
	a.accUserInput = ""
	a.accPassInput = ""
	a.accPwdBusy = false
	a.accSmsPhone = ""
	a.accSmsCode = ""
	a.accSmsBusy = false
	a.accSmsHint = ""
	a.accSmsChallenge = nil
	a.cdpBusy = false
	a.cdpStatus = ""
	if nick, sec, ok := a.accountSecretByAliases(kind.Key); ok {
		a.accNickInput = nick
		a.accCredInput = sec
	} else {
		a.accNickInput = ""
		a.accCredInput = ""
	}
	a.accRemarkInput = ""
}

func (a *App) renderModalShell(c *ui.Context, p Palette, key string, maxW float32, title string, onClose func(), body func()) {
	_, vh := c.Size()
	maxH := float32(580)
	if vh > 0 && vh-64 < maxH {
		maxH = vh - 64
		if maxH < 320 {
			maxH = 320
		}
	}
	scrim := ui.RGBA(0x01, 0x12, 0x28, 0x66)
	modalBox := ui.Box(c.Key("modal-" + key)).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(scrim).Center().Padding(24).Modal().OnClick(func() {
		if onClose != nil && !a.updateDownloading && !a.webdavBusy {
			onClose()
		}
	})
	if modalBox.OverlayShortcut(0, ui.KeyEscape) {
		if onClose != nil && key != "conc-notice" && !a.updateDownloading && !a.webdavBusy {
			onClose()
		}
	}
	modalBox.Children(func() {
		ui.Column(c).FillWidth().MaxWidth(maxW).MaxHeight(maxH).Padding(20).Gap(14).Radius(20).Background(p.Surface).Border(1, p.OutlineVariant).OnClick(func() {}).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, title).FontSize(18).Bold().TextColor(p.OnSurface).Grow(1)
				if OutlinedBtn(c.Key("mclose-"+key), p, "关闭").Clicked() {
					if onClose != nil {
						onClose()
					}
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
	// 0. 最高优先级：应用内嵌网页登录、媒体预览与版本更新弹窗
	if a.renderInAppWebLoginModal(c, p) {
		return
	}
	if a.renderMediaPreviewModal(c, p) {
		return
	}
	if a.renderUpdateModal(c, p, cfg) {
		return
	}
	if a.renderDiagnosticsPreviewModal(c, p) {
		return
	}
	if a.renderReplaceLinkModal(c, p) {
		return
	}

	// 1. 更新后分网盘安全并发说明弹窗
	if cfg.ConcurrencyNoticeSeenVer < policy.ConcurrencyNoticeVersion && !a.showProviderConcurrency {
		a.renderModalShell(c, p, "conc-notice", 560, "分网盘安全并发策略说明", func() {
			_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConcurrencyNoticeSeenVer = policy.ConcurrencyNoticeVersion })
		}, func() {
			ui.Textf(c, "普通直链与 GitHub 继续放行至你的全局设定（当前 %d 线程，最高 512）；已知网盘已自动套用默认安全上限以减少 429/503 与账号风控（百度 4、迅雷 8、UC/115 16、123/139/光鸭/蓝奏/小飞机/城通/夸克 32）。", cfg.GlobalThreads).FontSize(13).TextColor(p.OnSurface)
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
		kind := a.findDriveKindOrPluginLocked(a.accountDialogKey)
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
							if a.selectedDrive == kind.Key {
								a.driveBreadcrumbs = nil
								a.driveFiles = nil
								a.loadDriveFilesLocked()
							}
						}
						if OutlinedBtn(c.Key("acc-del-"+acc.ID), p, "移除").Clicked() {
							_ = a.store.DeleteAccountByID(acc.ID)
							stopped := a.pauseTasksForRevokedAccountLocked(kind.Key, acc.ID)
							if stopped > 0 {
								a.setToastLocked(fmt.Sprintf("已移除账号，并立即停止 %d 个关联下载任务", stopped))
							} else {
								a.setToastLocked("已移除账号")
							}
						}
					})
				}
				HDivider(c, p)
			}

			ui.Row(c).Gap(8).Wrap().Children(func() {
				if FilterChip(c.Key("am-man"), p, "手动凭证", a.accMode == 0).Clicked() {
					a.accMode = 0
				}
				if strings.TrimSpace(kind.WebLoginURL) != "" {
					if FilterChip(c.Key("am-web"), p, "网页登录", a.accMode == 1).Clicked() {
						a.accMode = 1
					}
				}
				if kind.SupportsPasswordLogin {
					if FilterChip(c.Key("am-pwd"), p, "账号密码登录", a.accMode == 2).Clicked() {
						a.accMode = 2
					}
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
					if ui.TextInput(c.Key("acc-sms-phone"), &a.accSmsPhone).Placeholder("请输入手机号（如 13800138000）").Grow(1).Submitted() {
						a.sendSmsCodeLocked(kind)
					}
					if TonalButton(c.Key("acc-sms-send"), p, "发送验证码").Disabled(a.accSmsBusy || len(strings.TrimSpace(a.accSmsPhone)) < 6).Clicked() {
						a.sendSmsCodeLocked(kind)
					}
				})
				if a.accSmsHint != "" {
					ui.Text(c, a.accSmsHint).FontSize(12).TextColor(p.Primary)
				}
				if ui.TextInput(c.Key("acc-sms-code"), &a.accSmsCode).Placeholder("输入收到的短信验证码").FillWidth().Submitted() {
					a.submitSmsLoginLocked(kind)
				}
				ui.TextInput(c.Key("acc-sms-rem"), &a.accRemarkInput).Placeholder("账号备注（可选，如：主号 / 小号）").FillWidth()
				if len(accs) > 0 {
					ToggleRow(c, p, "acc-sms-addnew", "作为新增账号保存", "开启后保留已有账号并添加新号；关闭则覆盖当前主账号", &a.accAddAsNew)
				}
				if PrimaryBtn(c.Key("acc-sms-submit"), p, "短信登录并加密保存").Disabled(a.accSmsBusy || a.accSmsChallenge == nil || len(strings.TrimSpace(a.accSmsCode)) < 4).Clicked() {
					a.submitSmsLoginLocked(kind)
				}
			}

			if a.accMode == 2 {
				ui.Text(c, "支持 123 云盘、小飞机、蓝奏优享、光鸭等平台直接使用账号密码登录（凭据自动 AES-256-GCM 加密保存）。").FontSize(12).TextColor(p.OnSurfaceVariant)
				if ui.TextInput(c.Key("acc-pwd-user"), &a.accUserInput).Placeholder("手机号 / 用户名 / 邮箱").FillWidth().Submitted() {
					a.submitPasswordLoginLocked(kind)
				}
				if ui.TextInput(c.Key("acc-pwd-pass"), &a.accPassInput).Password().Placeholder("密码").FillWidth().Submitted() {
					a.submitPasswordLoginLocked(kind)
				}
				ui.TextInput(c.Key("acc-pwd-rem"), &a.accRemarkInput).Placeholder("账号备注（可选，如：主号 / 小号）").FillWidth()
				if len(accs) > 0 {
					ToggleRow(c, p, "acc-pwd-addnew", "作为新增账号保存", "开启后保留已有账号并添加新号；关闭则覆盖当前主账号", &a.accAddAsNew)
				}
				if PrimaryBtn(c.Key("acc-pwd-submit"), p, "登录并加密保存").Disabled(a.accPwdBusy || strings.TrimSpace(a.accUserInput) == "" || a.accPassInput == "").Clicked() {
					a.submitPasswordLoginLocked(kind)
				}
			}

			if a.accMode == 1 {
				ui.Text(c, "推荐使用「应用内嵌网页登录」（Windows 与 Android 双端通用，登录完成后自动捕获含 HttpOnly 的完整 Cookie 并加密保存），也支持外部 Edge/Chrome CDP 自动登录。").FontSize(12).TextColor(p.OnSurfaceVariant)
				ui.TextInput(c.Key("acc-web-rem"), &a.accRemarkInput).Placeholder("账号备注（可选，如：主号 / 小号）").FillWidth()
				if len(accs) > 0 {
					ToggleRow(c, p, "acc-web-addnew", "作为新增账号保存", "开启后保留已有账号并添加新号；关闭则覆盖当前主账号", &a.accAddAsNew)
				}
				ui.Row(c).Gap(8).Wrap().Children(func() {
					if PrimaryBtn(c.Key("acc-inapp-wv"), p, "应用内嵌网页登录（推荐 · 自动捕获 Cookie）").Clicked() {
						a.openInAppWebLoginLocked(kind)
					}
					if cdp.SpecForPlatform(kind.Key).LoginURL != "" {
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
									a.saveAccountToPluginVault(k.Key, nick, ck)
									a.cdpStatus = ""
									a.accountDialogKey = ""
									if sameDriveAlias(a.selectedDrive, k.Key) {
										a.driveBreadcrumbs = nil
										a.driveFiles = nil
										a.loadDriveFilesLocked()
									}
									reloginID := a.reloginAccountID
									a.reloginAccountID = ""
									if resumed := a.autoResumeTasksForReloggedAccountLocked(k.Key, reloginID); resumed == 0 {
										a.setToastLocked(k.DisplayName + " 登录成功（" + nick + "），已加密保存")
									}
								}
								a.mu.Unlock()
								a.invalidate()
							}()
						}
					}
					if OutlinedBtn(c.Key("acc-open-browser"), p, "外部浏览器打开").Clicked() {
						_ = platform.OpenURL(kind.WebLoginURL)
					}
				})
				if a.cdpStatus != "" {
					ui.Text(c, a.cdpStatus).FontSize(12).TextColor(p.Primary)
				}
			}

			if a.accMode == 0 || a.accMode == 1 {
				if a.accMode == 1 {
					HDivider(c, p)
				}
				ui.Text(c, kind.CredentialHint).FontSize(12).TextColor(p.OnSurfaceVariant)
				if a.accMode == 0 {
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						ui.TextInput(c.Key("acc-nick"), &a.accNickInput).Placeholder("昵称（可选）").Grow(1)
						ui.TextInput(c.Key("acc-rem"), &a.accRemarkInput).Placeholder("备注（如：主力号）").Grow(1)
					})
				} else {
					ui.TextInput(c.Key("acc-nick"), &a.accNickInput).Placeholder("昵称（手动粘贴时可选）").FillWidth()
				}
				ui.TextArea(c.Key("acc-cred"), &a.accCredInput).Placeholder("粘贴 " + kind.CredentialLabel + "…").Height(110)
				if a.accMode == 0 && len(accs) > 0 {
					ToggleRow(c, p, "acc-addnew", "作为新增账号保存", "关闭则更新当前主账号凭证", &a.accAddAsNew)
				}
			}
			if a.accErr != "" {
				ui.Text(c, a.accErr).FontSize(12).TextColor(p.Error)
			}
			if a.accMode == 0 || a.accMode == 1 {
				ui.Row(c).FillWidth().Justify(ui.End).Gap(10).Children(func() {
					if spec, hasPlugin := a.findCloudProviderSpec(kind.Key); hasPlugin && a.plugins.CloudProviderHasMethod(spec.ID, "verifyAccount") {
						if TonalButton(c.Key("acc-verify-plugin"), p, "插件校验并保存").Clicked() {
							sec := strings.TrimSpace(a.accCredInput)
							if sec == "" {
								a.accErr = "凭证不能为空"
							} else {
								nickIn := strings.TrimSpace(a.accNickInput)
								remIn := a.accRemarkInput
								addNew := a.accAddAsNew
								drvKey := kind.Key
								dispName := kind.DisplayName
								a.accErr = ""
								a.setToastLocked("正在通过插件「" + spec.Name + "」校验账号…")
								go func() {
									ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
									defer cancel()
									vnick, used, total, _, verr := a.verifyAccountViaPlugin(ctx, drvKey, sec)
									a.mu.Lock()
									if verr != nil {
										a.accErr = "插件校验失败：" + verr.Error()
									} else {
										finalNick := nickIn
										if finalNick == "" {
											finalNick = vnick
										}
										if finalNick == "" {
											finalNick = dispName + "账号"
										}
										_ = a.store.SaveAccountEx(drvKey, finalNick, remIn, sec, used, total, addNew)
										a.saveAccountToPluginVault(drvKey, finalNick, sec)
										reloginID := a.reloginAccountID
										a.reloginAccountID = ""
										a.accountDialogKey = ""
										if resumed := a.autoResumeTasksForReloggedAccountLocked(drvKey, reloginID); resumed == 0 {
											a.setToastLocked(dispName + "（插件校验通过）账号已隔离加密保存")
										}
										if sameDriveAlias(a.selectedDrive, drvKey) {
											a.driveBreadcrumbs = nil
											a.driveFiles = nil
											a.loadDriveFilesLocked()
										}
									}
									a.mu.Unlock()
									a.invalidate()
								}()
							}
						}
					}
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
								a.saveAccountToPluginVault(kind.Key, nick, sec)
								reloginID := a.reloginAccountID
								a.reloginAccountID = ""
								a.accountDialogKey = ""
								if resumed := a.autoResumeTasksForReloggedAccountLocked(kind.Key, reloginID); resumed == 0 {
									a.setToastLocked(kind.DisplayName + " 账号已加密保存")
								}
								if sameDriveAlias(a.selectedDrive, kind.Key) {
									a.driveBreadcrumbs = nil
									a.driveFiles = nil
									a.loadDriveFilesLocked()
								}
							}
						}
					}
				})
			}
		})
		return
	}

	// 4. 新建下载任务弹窗
	if a.showNewDownload {
		a.renderModalShell(c, p, "new-dl", 560, "新建下载任务", func() { a.showNewDownload = false }, func() {
			if hint, low := FormatDiskFreeHint(cfg.DownloadDir, 0); hint != "" {
				hintCol := p.OnSurfaceVariant
				if low {
					hintCol = p.Error
				}
				ui.Text(c, "保存目录："+cfg.DownloadDir+" · "+hint).FontSize(12).TextColor(hintCol)
			}
			if ui.TextInput(c.Key("ndl-url"), &a.newDlURL).Placeholder("输入 HTTP/HTTPS 直链、HLS/DASH 或磁力链接…").FillWidth().Submitted() {
				a.submitNewDownloadLocked()
			}
			if ui.TextInput(c.Key("ndl-name"), &a.newDlName).Placeholder("保存文件名（留空自动识别）").FillWidth().Submitted() {
				a.submitNewDownloadLocked()
			}
			if ui.TextInput(c.Key("ndl-sha"), &a.newDlSHA).Placeholder("预期 SHA-256（可选，用于完整性校验）").FillWidth().Submitted() {
				a.submitNewDownloadLocked()
			}
			ui.Row(c).FillWidth().Justify(ui.End).Gap(10).Children(func() {
				if OutlinedBtn(c.Key("ndl-cancel"), p, "取消").Clicked() {
					a.showNewDownload = false
				}
				if PrimaryBtn(c.Key("ndl-ok"), p, "立即开始下载").Disabled(strings.TrimSpace(a.newDlURL) == "").Clicked() {
					a.submitNewDownloadLocked()
				}
			})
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
	if a.renderWebDAVModal(c, p) {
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
			a.renderModalShell(c, p, "tdet", 620, "任务详情："+found.FileName, func() { a.detailTaskID = "" }, func() {
				ui.Textf(c, "状态：%s · 来源：%s · 目标并发：%d 线程", turbodl.StateLabel(found.State), found.SourceLabel, found.Connections).FontSize(13).TextColor(p.OnSurface)
				ui.Textf(c, "进度：%s / %s · 实时速率：%s", FormatBytes(int64(found.Downloaded)), FormatBytes(found.TotalBytes), FormatSpeed(found.SpeedBytesSec)).FontSize(12).TextColor(p.Primary)
				if found.EngineTaskID > 0 {
					ts, errTS := a.engine.QueryTransferStats(found.EngineTaskID)
					hm, errHM := a.engine.QueryHTTPMetrics(found.EngineTaskID)
					if errTS == nil || errHM == nil {
						ttfb := "-"
						if hm.TaskFirstByteMicros > 0 {
							ttfb = fmt.Sprintf("%.1f ms", float64(hm.TaskFirstByteMicros)/1000.0)
						}
						ui.Textf(c, "TurboDL 0.6.1 遥测：协议 %s · 活跃/峰值连接 %d/%d · 首字节 %s · 慢连接接管 %d 次 · 复用 %s",
							hm.ProtocolLabel(), hm.ActiveConnections, hm.PeakConnections, ttfb, ts.TailHandoffs, FormatBytes(int64(ts.ReusedBytes)),
						).FontSize(11).TextColor(p.OnSurfaceVariant)
					}
					if found.State == turbodl.StateTransferring || found.State == turbodl.StateProbing || found.State == turbodl.StateQueued {
						curLimit := uint64(0)
						if a.taskSpeedLimits != nil {
							curLimit = a.taskSpeedLimits[found.ID]
						}
						ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, "单任务限速：").FontSize(11).TextColor(p.OnSurfaceVariant)
							for _, opt := range []struct {
								lbl string
								bps uint64
							}{
								{"不限速", 0},
								{"2 MB/s", 2 << 20},
								{"5 MB/s", 5 << 20},
								{"10 MB/s", 10 << 20},
								{"20 MB/s", 20 << 20},
							} {
								if FilterChip(c.Key("tdet-lim-"+opt.lbl), p, opt.lbl, curLimit == opt.bps).Clicked() {
									if a.taskSpeedLimits == nil {
										a.taskSpeedLimits = map[string]uint64{}
									}
									a.taskSpeedLimits[found.ID] = opt.bps
									_ = a.engine.SetTaskSpeedLimit(found.EngineTaskID, opt.bps)
									a.setToastLocked("已更新该任务限速：" + opt.lbl)
								}
							}
						})
					}
				}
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
				ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
					if found.State == turbodl.StateCompleted {
						if OutlinedBtn(c.Key("tdet-rename"), p, "重命名本地文件").Clicked() {
							recCopy := *found
							a.detailTaskID = ""
							a.openRenameTaskLocked(recCopy)
						}
					} else if found.State == turbodl.StateFailed || found.State == turbodl.StatePaused {
						if OutlinedBtn(c.Key("tdet-repair"), p, "半成品差量修补").Clicked() {
							recCopy := *found
							a.detailTaskID = ""
							a.openPartialRepairForTaskLocked(recCopy)
						}
					} else if found.State == turbodl.StateTransferring || found.State == turbodl.StateProbing {
						if OutlinedBtn(c.Key("tdet-net"), p, "刷新网络路由重连").Clicked() {
							_ = a.engine.NotifyNetworkChanged()
							a.setToastLocked("已通知 TurboDL 刷新连接路由")
						}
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
						delLocal := a.removeDeleteLocal
						a.removeTaskByIDLocked(tk.ID, delLocal)
						a.removeTaskID = ""
						a.removeDeleteLocal = false
					}
				})
			})
		}
		return
	}

	// 10. 自动关机 60 秒取消弹窗
	if a.renderShutdownModal(c, p) {
		return
	}

	// 11. Phase 2 弹窗（书签 / 官方公告 / 官方社区 / 插件市场与回滚中心）
	a.renderPhase2Modals(c, p, cfg)
}

func (a *App) renderWebDAVModal(c *ui.Context, p Palette) bool {
	if !a.showWebDAV {
		return false
	}
	wdExtra := a.webdavExtra()
	a.renderModalShell(c, p, "webdav", 540, "WebDAV 加密备份与恢复", func() { a.showWebDAV = false }, func() {
		ui.TextInput(c.Key("wd-url"), &a.webdavURLIn).Placeholder("WebDAV HTTPS 文件地址（例如 https://dav.example.com/yunget.json）").FillWidth()
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			ui.TextInput(c.Key("wd-usr"), &a.webdavUserIn).Placeholder("用户名").Grow(1)
			ui.TextInput(c.Key("wd-pwd"), &a.webdavPassIn).Password().Placeholder("WebDAV 应用密码").Grow(1)
		})
		ui.TextInput(c.Key("wd-enc"), &wdExtra.encPass).Password().Placeholder("独立备份加密口令（留空默认同 WebDAV 密码）").FillWidth()
		ui.Text(c, "端到端 AES-256-GCM 加密，与 Android 云取 YUNX_AUTH_V2 完全互通；应用密码与备份口令仅在本机加密记忆。").FontSize(11).TextColor(p.OnSurfaceVariant)
		if a.webdavStatus != "" {
			ui.Text(c, a.webdavStatus).FontSize(12).TextColor(p.Primary)
		}
		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			if a.webdavPassIn != "" || wdExtra.encPass != "" {
				if OutlinedBtn(c.Key("wd-clear-pwd"), p, "清除已记密码").Disabled(a.webdavBusy).Clicked() {
					a.webdavPassIn = ""
					wdExtra.encPass = ""
					_ = a.store.UpdateSettings(func(s *store.Settings) {
						s.WebDAVPasswordEnc = ""
						s.WebDAVBackupPassEnc = ""
					})
					a.webdavStatus = "已清除本机记忆的 WebDAV 密码与口令"
				}
			}
			if OutlinedBtn(c.Key("wd-pull"), p, "从云端恢复").Disabled(a.webdavBusy).Clicked() {
				a.startWebDAVTransferLocked(false)
			}
			if PrimaryBtn(c.Key("wd-push"), p, "上传备份").Disabled(a.webdavBusy).Clicked() {
				a.startWebDAVTransferLocked(true)
			}
		})
	})
	return true
}

func (a *App) renderShutdownModal(c *ui.Context, p Palette) bool {
	if !a.shutdownScheduled {
		return false
	}
	a.renderModalShell(c, p, "shutdown", 440, "全部下载已完成，即将关机", func() {
		_ = platform.CancelScheduledShutdown()
		a.shutdownScheduled = false
		a.setToastLocked("已取消自动关机")
	}, func() {
		ui.Text(c, "系统已计划在 60 秒后自动关机。如需继续使用电脑，请点击下方按钮立即取消。").FontSize(13).TextColor(p.OnSurface)
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			if PrimaryBtn(c.Key("shut-cancel"), p, "取消关机").Clicked() {
				_ = platform.CancelScheduledShutdown()
				a.shutdownScheduled = false
				a.setToastLocked("已取消自动关机")
			}
		})
	})
	return true
}
