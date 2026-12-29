package uiapp

import (
	"encoding/json"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/relay"
	"github.com/jiayuxuan123/yunget-mygo/internal/search"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/tour"
)

func (a *App) ensureTourCtrlLocked() {
	if a.tourCtrl != nil {
		return
	}
	dataDir := ""
	if a.store != nil {
		dataDir = a.store.DataDir()
	}
	a.tourCtrl = tour.OpenController(dataDir)
}

func (a *App) ensurePairingMgrLocked() {
	if a.pairingMgr != nil {
		return
	}
	dataDir := ""
	if a.store != nil {
		dataDir = a.store.DataDir()
	}
	a.pairingMgr = relay.OpenPairingManager(dataDir)
}

// isSettingHighlighted returns true during the active tour step for that anchor OR the 1.5s search-jump pulse.
func (a *App) isSettingHighlighted(key string) bool {
	if key == "" {
		return false
	}
	if a.tourCtrl != nil {
		if _, step, _, _, ok := a.tourCtrl.Current(); ok && step.AnchorID == key {
			return true
		}
	}
	if a.highlightSettingKey == "" {
		return false
	}
	return a.highlightSettingKey == key && time.Now().Before(a.highlightUntil)
}

func (a *App) highlightSettingBorder(el ui.Element, p Palette, keys ...string) ui.Element {
	for _, k := range keys {
		if a.isSettingHighlighted(k) {
			return el.Border(2, p.Primary).Background(p.PrimaryContainer)
		}
	}
	return el
}

func (a *App) navigateToRouteLocked(route string) {
	switch strings.TrimSpace(route) {
	case "tab:resolve":
		a.showPluginMarket = false
		a.currentTab = TabResolve
	case "tab:drive":
		a.showPluginMarket = false
		a.currentTab = TabDrive
	case "tab:download":
		a.showPluginMarket = false
		a.currentTab = TabDownload
	case "tab:collections":
		a.showPluginMarket = false
		a.currentTab = TabCollections
	case "tab:settings":
		a.showPluginMarket = false
		a.currentTab = TabSettings
	case "settings:下载与引擎":
		a.showPluginMarket = false
		a.currentTab = TabSettings
		a.desktopSettingsFilter = "下载与引擎"
	case "settings:网络与加速", "settings:网络与扩展", "settings:高级与协作":
		a.showPluginMarket = false
		a.currentTab = TabSettings
		a.desktopSettingsFilter = "网络与扩展"
	case "settings:外观与界面", "settings:外观与通知":
		a.showPluginMarket = false
		a.currentTab = TabSettings
		a.desktopSettingsFilter = "外观与通知"
	case "settings:备份与迁移":
		a.showPluginMarket = false
		a.currentTab = TabSettings
		a.desktopSettingsFilter = "备份与迁移"
	case "settings:关于与诊断", "settings:关于云取":
		a.showPluginMarket = false
		a.currentTab = TabSettings
		a.desktopSettingsFilter = "关于云取"
	case "modal:plugins":
		a.showPluginMarket = true
		a.pluginModalTab = 0
		a.pluginMarketSubTab = 0
	case "modal:plugins:installed":
		a.showPluginMarket = true
		a.pluginModalTab = 0
		a.pluginMarketSubTab = 1
	case "modal:plugins:mod":
		a.showPluginMarket = true
		a.pluginModalTab = 1
	case "modal:plugins:pack":
		a.showPluginMarket = true
		a.pluginModalTab = 2
	case "modal:plugins:author":
		a.showPluginMarket = true
		a.pluginModalTab = 3
	case "modal:plugins:mcp":
		a.showPluginMarket = true
		a.pluginModalTab = 4
	case "modal:whatsnew":
		a.showWhatsNew = true
	}
}

func (a *App) jumpToSearchHitLocked(hit search.Hit) {
	a.navigateToRouteLocked(hit.Entry.Route)
	a.highlightSettingKey = hit.Entry.TargetKey
	a.highlightUntil = time.Now().Add(1500 * time.Millisecond)
	a.settingsSearchQuery = ""
}

func (a *App) startTourLocked(tourID string) bool {
	a.ensureTourCtrlLocked()
	step, ok := a.tourCtrl.Start(tourID)
	if !ok {
		return false
	}
	a.navigateToRouteLocked(step.Route)
	a.highlightSettingKey = step.AnchorID
	a.highlightUntil = time.Now().Add(3 * time.Second)
	return true
}

func (a *App) advanceTourLocked() bool {
	a.ensureTourCtrlLocked()
	nextStep, hasNext := a.tourCtrl.Next()
	if !hasNext {
		a.highlightSettingKey = ""
		return false
	}
	a.navigateToRouteLocked(nextStep.Route)
	a.highlightSettingKey = nextStep.AnchorID
	a.highlightUntil = time.Now().Add(3 * time.Second)
	return true
}

func (a *App) skipTourLocked() {
	a.ensureTourCtrlLocked()
	a.tourCtrl.Skip()
	a.highlightSettingKey = ""
}

func (a *App) renderSettingsSearchBar(c *ui.Context, p Palette) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c.Key("settings-search-in"), &a.settingsSearchQuery).
				Placeholder("搜索设置（支持关键词与拼音首字母）").
				Grow(1)
			if strings.TrimSpace(a.settingsSearchQuery) != "" {
				if OutlinedBtn(c.Key("settings-search-clr"), p, "清除").Padding(6, 12).Clicked() {
					a.settingsSearchQuery = ""
				}
			}
		})
		if strings.TrimSpace(a.settingsSearchQuery) == "" {
			return
		}
		hits := search.Search(a.settingsSearchQuery, nil)
		panel := ui.Column(c).FillWidth().Padding(8).Gap(4).Radius(10).Background(p.SurfaceContainer).Border(1, p.OutlineVariant)
		panel.Children(func() {
			if len(hits) == 0 {
				ui.Text(c, "未找到匹配设置").FontSize(12).TextColor(p.OnSurfaceVariant).Padding(4, 6)
				return
			}
			limit := len(hits)
			if limit > 8 {
				limit = 8
			}
			for _, h := range hits[:limit] {
				hit := h
				ui.Row(c.Key("ss-hit-"+hit.Entry.ID)).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					rowBtn := ui.ButtonBase(c.Key("ss-jump-"+hit.Entry.ID)).Grow(1).Padding(7, 10).Radius(8).Background(ui.Transparent).HoverBackground(p.SurfaceContainerHigh)
					if rowBtn.Children(func() {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, hit.Entry.Title).FontSize(13).Bold().TextColor(p.OnSurface).Grow(1)
							DesktopPillColors(c, hit.Entry.Section, p.SurfaceContainerHighest, p.OnSurfaceVariant)
						})
					}).Clicked() {
						a.jumpToSearchHitLocked(hit)
					}
					if hit.Entry.TourID != "" {
						if TonalButton(c.Key("ss-tour-"+hit.Entry.ID), p, "引导").Padding(5, 10).Clicked() {
							a.settingsSearchQuery = ""
							a.startTourLocked(hit.Entry.TourID)
						}
					}
				})
			}
		})
	})
}

// renderTourBannerOrOverlay renders a compact, non-blocking spotlight coach-mark banner when a tour is active.
// Never shown on cold start; only activated on demand via 功能引导 / 设置搜索 / 更新内容.
func (a *App) renderTourBannerOrOverlay(c *ui.Context, p Palette, cfg store.Settings) {
	if a.tourCtrl == nil {
		return
	}
	tourTitle, step, idx, total, ok := a.tourCtrl.Current()
	if !ok {
		return
	}
	// 非当前引导目标弹窗打开时自动退让，避免浮条遮挡无关对话框
	if a.hasOpenModalLocked(cfg) {
		isTargetPluginModal := a.showPluginMarket && strings.HasPrefix(step.Route, "modal:plugins")
		isTargetWhatsNew := a.showWhatsNew && step.Route == "modal:whatsnew"
		if !isTargetPluginModal && !isTargetWhatsNew {
			return
		}
	}
	nextLabel := "下一步"
	if idx+1 >= total {
		nextLabel = "完成"
	}
	vw, _ := c.Size()
	bannerW := float32(360)
	if vw > 0 && vw-32 < bannerW {
		bannerW = max(240, vw-32)
	}
	card := ui.Column(c.Key("tour-banner")).Absolute().Top(16).Right(16).Width(bannerW).Padding(16).Gap(10).Radius(14).Background(p.Surface).Border(2, p.Primary)
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			DesktopPillColors(c, tourTitle, p.PrimaryContainer, p.OnPrimaryContainer)
			ui.Box(c).Grow(1)
			ui.Textf(c, "%d/%d", idx+1, total).FontSize(12).Bold().TextColor(p.Primary)
		})
		ui.Text(c, step.Title).FontSize(15).Bold().TextColor(p.OnSurface)
		ui.Text(c, step.Description).FontSize(12.5).TextColor(p.OnSurfaceVariant)
		// 实操引导：在装插件关键步骤直接提供「立即一键安装官方全量整合包」行动按钮，安装成功后自动进入下一步
		if step.AnchorID == "plugins_add_source" && a.pluginRepo != nil {
			if PrimaryBtn(c.Key("tour-act-install-pack"), p, "立即一键安装官方全量整合包（全部网盘）").FillWidth().Padding(8, 12).Disabled(a.marketBusy).Clicked() {
				a.showPluginMarket = true
				a.pluginModalTab = 0
				a.pluginMarketSubTab = 0
				a.installRemoteOfficialModpackLocked("all-cloud-drives.ygpack", "官方全量网盘整合包", cfg.GitHubMirrorPrefix, func() {
					a.advanceTourLocked()
				})
			}
		}
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).AlignItems(ui.Center).Children(func() {
			if OutlinedBtn(c.Key("tour-skip-btn"), p, "跳过 (Esc)").Padding(6, 12).Clicked() {
				a.skipTourLocked()
			}
			if PrimaryBtn(c.Key("tour-next-btn"), p, nextLabel).Padding(6, 14).Clicked() {
				a.advanceTourLocked()
			}
		})
	})
}

func (a *App) generatePairingChallengeLocked() relay.PairChallenge {
	a.ensurePairingMgrLocked()
	hostName, _ := os.Hostname()
	hostName = strings.TrimSpace(hostName)
	if hostName == "" {
		hostName = "云取桌面端"
	}
	ch := a.pairingMgr.GenerateChallenge(hostName)
	if a.relaySrv != nil {
		if fp := a.relaySrv.CertFingerprint(); fp != "" {
			ch.CertFingerprint = fp
		}
		if u := a.relaySrv.LANURL(); u != "" && ch.CertFingerprint != "" {
			ch.LANURL = u
		}
	}
	a.pairActiveChallenge = &ch
	a.pairStatusText = "已生成 6 位配对码（5 分钟内有效，单次使用 · TLS 加密通道）"
	a.setToastLocked(a.pairStatusText)
	return ch
}

func (a *App) revokePairedDeviceLocked(deviceID string) error {
	a.ensurePairingMgrLocked()
	if err := a.pairingMgr.RevokeDevice(deviceID); err != nil {
		a.pairStatusText = "撤销失败：" + err.Error()
		a.setToastLocked(a.pairStatusText)
		return err
	}
	a.pairStatusText = "已撤销设备授权"
	a.setToastLocked(a.pairStatusText)
	return nil
}

func receiptStatusLabel(p Palette, status string) (string, ui.Color, ui.Color) {
	switch status {
	case "completed":
		return "已完成", p.TertiaryContainer, p.OnTertiaryContainer
	case "downloading":
		return "下载中", p.PrimaryContainer, p.OnPrimaryContainer
	case "failed":
		return "失败", p.ErrorContainer, p.OnErrorContainer
	case "cancelled":
		return "已取消", p.SurfaceContainerHighest, p.OnSurfaceVariant
	default:
		return "排队中", p.SecondaryContainer, p.OnSecondaryContainer
	}
}

func (a *App) renderDevicePairingCard(c *ui.Context, p Palette) {
	a.ensurePairingMgrLocked()
	card := ui.Column(c.Key("relay-pairing-card")).FillWidth().Padding(14).Gap(10).Radius(10).Background(p.SurfaceContainer)
	a.highlightSettingBorder(card, p, "relay_pairing").Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, "跨设备配对").FontSize(14).Bold().TextColor(p.OnSurface).Grow(1)
			if PrimaryBtn(c.Key("pair-gen-btn"), p, "生成 6 位配对码").Padding(7, 14).Clicked() {
				a.generatePairingChallengeLocked()
			}
		})
		if a.pairStatusText != "" {
			ui.Text(c, a.pairStatusText).FontSize(12).TextColor(p.Primary)
		}
		if a.pairActiveChallenge != nil {
			ch := a.pairActiveChallenge
			remSec := ch.ExpiresAt - time.Now().Unix()
			if remSec <= 0 {
				a.pairActiveChallenge = nil
			} else {
				ui.Column(c).FillWidth().Padding(10, 14).Gap(8).Radius(10).Background(p.PrimaryContainer).Children(func() {
					ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Text(c, ch.Code).FontSize(22).Bold().TextColor(p.OnPrimaryContainer)
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, ch.HostName).FontSize(12).Bold().TextColor(p.OnPrimaryContainer)
							ui.Textf(c, "剩余 %d 分 %02d 秒有效", remSec/60, remSec%60).FontSize(11).TextColor(p.OnPrimaryContainer)
						})
						if OutlinedBtn(c.Key("pair-copy-json"), p, "复制配对信息").Padding(5, 10).Clicked() {
							payload, _ := json.Marshal(map[string]string{
								"endpoint":        ch.LANURL,
								"lanUrl":          ch.LANURL,
								"code":            ch.Code,
								"certFingerprint": ch.CertFingerprint,
								"hostName":        ch.HostName,
							})
							mygo.Clipboard.WriteText(string(payload))
							a.setToastLocked("已复制局域网 TLS 配对信息（手机端可直接粘贴或扫码配对）")
						}
					})
					if ch.LANURL != "" {
						ui.Text(c, "局域网 TLS 地址："+ch.LANURL).FontSize(11).TextColor(p.OnPrimaryContainer)
					}
					if ch.CertFingerprint != "" {
						shortFP := ch.CertFingerprint
						if len(shortFP) > 24 {
							shortFP = shortFP[:24] + "…"
						}
						ui.Text(c, "证书指纹 (SHA-256)："+shortFP).FontSize(10.5).TextColor(p.OnPrimaryContainer)
					}
				})
			}
		}

		HDivider(c, p)

		devices := a.pairingMgr.ListDevices()
		ui.Textf(c, "已配对设备（%d）", len(devices)).FontSize(13).Bold().TextColor(p.OnSurface)
		if len(devices) == 0 {
			ui.Text(c, "暂无已配对设备").FontSize(12).TextColor(p.OnSurfaceVariant)
		} else {
			for _, dev := range devices {
				d := dev
				ui.Row(c.Key("pair-dev-"+d.ID)).FillWidth().Padding(8, 10).Radius(8).Background(p.Surface).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, d.Name).FontSize(13).Bold().TextColor(p.OnSurface)
						seen := time.Unix(d.LastSeenAt, 0).Format("01-02 15:04")
						ui.Text(c, "最近在线："+seen).FontSize(11).TextColor(p.OnSurfaceVariant)
					})
					if a.confirmRevokeDeviceID == d.ID {
						if DangerBtn(c.Key("pair-revoke-ok-"+d.ID), p, "确认撤销").Padding(5, 10).Clicked() {
							a.confirmRevokeDeviceID = ""
							_ = a.revokePairedDeviceLocked(d.ID)
						}
						if OutlinedBtn(c.Key("pair-revoke-no-"+d.ID), p, "取消").Padding(5, 8).Clicked() {
							a.confirmRevokeDeviceID = ""
						}
					} else if DangerBtn(c.Key("pair-revoke-"+d.ID), p, "撤销授权").Padding(5, 10).Clicked() {
						a.confirmRevokeDeviceID = d.ID
					}
				})
			}
		}

		HDivider(c, p)

		receipts := a.pairingMgr.ListReceipts("")
		ui.Textf(c, "跨设备推送回执（%d）", len(receipts)).FontSize(13).Bold().TextColor(p.OnSurface)
		if len(receipts) == 0 {
			ui.Text(c, "暂无推送回执记录").FontSize(12).TextColor(p.OnSurfaceVariant)
		} else {
			limit := len(receipts)
			if limit > 8 {
				limit = 8
			}
			for _, rec := range receipts[:limit] {
				r := rec
				title := strings.TrimSpace(r.Title)
				if title == "" {
					title = strings.TrimSpace(r.FileName)
				}
				if title == "" {
					title = r.DeliveryID
				}
				lbl, bg, fg := receiptStatusLabel(p, r.Status)
				ui.Row(c.Key("pair-rec-"+r.DeliveryID)).FillWidth().Padding(7, 10).Radius(8).Background(p.Surface).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, title).FontSize(12.5).Bold().TextColor(p.OnSurface)
						if r.Error != "" {
							ui.Text(c, r.Error).FontSize(11).TextColor(p.Error)
						} else if r.Progress > 0 {
							ui.Textf(c, "进度 %d%%", r.Progress).FontSize(11).TextColor(p.OnSurfaceVariant)
						}
					})
					DesktopPillColors(c, lbl, bg, fg)
				})
			}
		}
	})
}

func (a *App) renderTourLauncherCard(c *ui.Context, p Palette) {
	a.ensureTourCtrlLocked()
	tours := tour.BuiltinTours()
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "功能引导").FontSize(14).Bold().TextColor(p.OnSurface)
		for _, t := range tours {
			item := t
			done := a.tourCtrl.IsCompleted(item.ID)
			ui.Row(c.Key("tour-launch-"+item.ID)).FillWidth().Padding(9, 12).Radius(10).Background(p.SurfaceContainer).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, item.Title).FontSize(13).Bold().TextColor(p.OnSurface)
						if done {
							DesktopPillColors(c, "已完成", p.TertiaryContainer, p.OnTertiaryContainer)
						}
					})
					ui.Textf(c, "共 %d 步", len(item.Steps)).FontSize(11).TextColor(p.OnSurfaceVariant)
				})
				if TonalButton(c.Key("tour-go-"+item.ID), p, "带我去看看 →").Padding(6, 12).Clicked() {
					a.startTourLocked(item.ID)
				}
			})
		}
	})
}
