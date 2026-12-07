package uiapp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/updater"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

func (a *App) effectivePolicyStatusLocked() string {
	s := strings.ToLower(strings.TrimSpace(a.versionPolicy.Status))
	if s == "" {
		return updater.PolicyStatusOK
	}
	return s
}

func (a *App) isPolicyWarnLocked() bool {
	return a.effectivePolicyStatusLocked() == updater.PolicyStatusWarn
}

func (a *App) isPolicyRestrictLocked() bool {
	return a.effectivePolicyStatusLocked() == updater.PolicyStatusRestrict
}

func (a *App) isPolicyBlockedLocked() bool {
	s := a.effectivePolicyStatusLocked()
	return s == updater.PolicyStatusBlock || s == updater.PolicyStatusRetire
}

func (a *App) isPluginMarketDisabledLocked() bool {
	return a.isPolicyRestrictLocked() || a.isPolicyBlockedLocked()
}

func (a *App) policyDismissKeyLocked() string {
	return fmt.Sprintf("%s|%s|%s", a.effectivePolicyStatusLocked(), a.versionPolicy.TargetVersion, a.versionPolicy.Message)
}

func (a *App) policyTTLDurationLocked() time.Duration {
	if a.versionPolicy.TTLSeconds <= 0 {
		if a.isPolicyBlockedLocked() {
			return 5 * time.Minute
		}
		return 30 * time.Minute
	}
	d := time.Duration(a.versionPolicy.TTLSeconds) * time.Second
	if d < 30*time.Second {
		return 30 * time.Second
	}
	return d
}

func (a *App) policyDisplayTextsLocked() (string, string) {
	title := strings.TrimSpace(a.versionPolicy.Title)
	if title == "" {
		title = "安全修复更新"
	}
	msg := strings.TrimSpace(a.versionPolicy.Message)
	return title, msg
}

func (a *App) checkVersionPolicyLocked(force bool) {
	if a.versionPolicyChecking {
		return
	}
	if !force && !a.versionPolicyCheckedAt.IsZero() && time.Since(a.versionPolicyCheckedAt) < a.policyTTLDurationLocked() {
		return
	}
	cfg := a.store.Settings()
	baseURL := a.versionPolicyBaseURL
	a.versionPolicyChecking = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		cl, err := updater.NewPolicyHTTPClient(cfg.ProxyURL, cfg.DoHURL, 8*time.Second)
		if err != nil {
			cl = &http.Client{Timeout: 8 * time.Second}
		}
		cl.Transport = a.wrapHTTPTransport(cl.Transport)
		verdict := updater.FetchVersionPolicy(ctx, cl, baseURL, version.Current, cfg.InstallID)
		a.mu.Lock()
		a.versionPolicyChecking = false
		a.versionPolicyCheckedAt = time.Now()
		a.versionPolicy = verdict
		if !a.isPolicyWarnLocked() {
			a.versionPolicyDismissed = ""
		}
		if a.isPluginMarketDisabledLocked() {
			a.showPluginMarket = false
		}
		if force {
			switch {
			case a.isPolicyBlockedLocked():
				a.setToastLocked("状态已刷新：当前仍需先完成安全修复升级")
			case a.isPolicyRestrictLocked():
				a.setToastLocked("状态已刷新：请尽快升级至安全修复版本")
			default:
				a.setToastLocked("状态已更新，当前版本可正常使用")
			}
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) triggerPolicyWarnUpgradeLocked() {
	if a.updateResult != nil && a.updateResult.HasUpdate && a.updateResult.Latest != nil {
		a.showUpdateDialog = true
		return
	}
	a.checkUpdateInternalLocked(true)
}

func (a *App) startPolicyUpgradeLocked() {
	if a.updateResult != nil && a.updateResult.HasUpdate && a.updateResult.Latest != nil {
		a.showUpdateDialog = true
		if runtime.GOOS == "windows" && a.updateResult.SelectedAsset != nil {
			a.startInAppUpdateLocked()
		}
		return
	}
	a.policyAutoUpdatePending = true
	a.checkUpdateInternalLocked(true)
}

func (a *App) openPolicyBackupExportLocked(cfg store.Settings) {
	dir := strings.TrimSpace(cfg.DownloadDir)
	if dir == "" {
		dir = a.store.DataDir()
	}
	_ = os.MkdirAll(dir, 0o755)
	exportedLocal := false
	if raw, err := a.store.ExportConfigJSON(); err == nil {
		cfgOut := filepath.Join(dir, "yunget-config-backup.json")
		if werr := os.WriteFile(cfgOut, []byte(raw), 0o600); werr == nil {
			exportedLocal = true
		}
	}
	if len(a.tasks) > 0 {
		if tb, err := json.MarshalIndent(a.tasks, "", "  "); err == nil {
			_ = os.WriteFile(filepath.Join(dir, "yunget-tasks-backup.json"), tb, 0o600)
		}
	}
	a.showWebDAV = true
	if exportedLocal {
		a.setToastLocked("已导出本地配置与任务备份，并已打开 WebDAV 加密备份")
	} else {
		a.setToastLocked("已打开 WebDAV 加密备份")
	}
}

func (a *App) renderVersionPolicyBanner(c *ui.Context, p Palette, cfg store.Settings, narrow bool) {
	isWarn := a.isPolicyWarnLocked()
	isRestrict := a.isPolicyRestrictLocked()
	if !isWarn && !isRestrict {
		return
	}
	if isWarn && a.versionPolicyDismissed == a.policyDismissKeyLocked() {
		return
	}
	if a.showUpdateDialog {
		return
	}

	title, msg := a.policyDisplayTextsLocked()
	summaryText := title
	if msg != "" {
		summaryText = title + "：" + msg
	}
	if a.versionPolicy.TargetVersion != "" {
		summaryText += "（目标版本 v" + a.versionPolicy.TargetVersion + "）"
	}

	bg := p.SecondaryContainer
	fg := p.OnSecondaryContainer
	if isRestrict {
		bg = p.ErrorContainer
		fg = p.OnErrorContainer
	}

	padV := float32(8)
	padH := float32(16)
	if narrow {
		padH = 12
	}

	ui.Row(c.Key("policy-banner")).FillWidth().Padding(padV, padH).Gap(10).Background(bg).AlignItems(ui.Center).Wrap().Children(func() {
		DesktopPillColors(c, "安全修复更新", p.Error, p.OnPrimary)
		ui.Text(c, summaryText).FontSize(12).Bold().TextColor(fg).Grow(1)
		if PrimaryBtn(c.Key("pol-ban-upg"), p, "立即升级").Padding(5, 12).Clicked() {
			a.triggerPolicyWarnUpgradeLocked()
		}
		if isWarn {
			if OutlinedBtn(c.Key("pol-ban-close"), p, "关闭").Padding(5, 10).Clicked() {
				a.versionPolicyDismissed = a.policyDismissKeyLocked()
			}
		}
	})
}

func (a *App) renderVersionPolicyBlockOverlay(c *ui.Context, p Palette, cfg store.Settings, narrow bool) bool {
	if !a.isPolicyBlockedLocked() {
		return false
	}
	// 由阻断页触发的更新弹窗或 WebDAV 加密备份弹窗可叠加在其上方操作
	if a.showUpdateDialog || a.showWebDAV {
		return false
	}

	title, msg := a.policyDisplayTextsLocked()
	scrim := ui.RGBA(0x01, 0x12, 0x28, 0xCC)
	pad := float32(24)
	maxW := float32(560)
	if narrow {
		pad = 14
		maxW = 420
	}

	// 不可 Esc 关闭、不可点击遮罩关闭的安全修复阻断页
	ui.Box(c.Key("policy-block-overlay")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(scrim).Center().Padding(pad).Modal().Children(func() {
		ui.Column(c).FillWidth().MaxWidth(maxW).Padding(22).Gap(14).Radius(20).Background(p.Surface).Border(1, p.Error).OnClick(func() {}).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				DesktopPillColors(c, "安全修复更新", p.Error, p.OnPrimary)
				if a.versionPolicy.TargetVersion != "" {
					DesktopPillColors(c, "目标版本 v"+a.versionPolicy.TargetVersion, p.PrimaryContainer, p.OnPrimaryContainer)
				}
			})
			ui.Text(c, title).FontSize(18).Bold().TextColor(p.OnSurface)
			if msg != "" {
				ui.Text(c, msg).FontSize(13).TextColor(p.OnSurfaceVariant)
			}
			if a.checkingUpdate && a.updateStatus != "" {
				ui.Text(c, a.updateStatus).FontSize(12).TextColor(p.Primary)
			}
			if a.versionPolicyChecking {
				ui.Text(c, "正在重新检查版本状态…").FontSize(12).TextColor(p.Primary)
			}

			ui.Column(c).FillWidth().Gap(10).Children(func() {
				upgLbl := "立即下载并安全升级"
				if a.checkingUpdate {
					upgLbl = "正在检查升级包…"
				}
				if PrimaryBtn(c.Key("pol-blk-upg"), p, upgLbl).FillWidth().Disabled(a.checkingUpdate || a.updateDownloading).Clicked() {
					a.startPolicyUpgradeLocked()
				}
				if a.versionPolicy.AllowBackupExport {
					if TonalButton(c.Key("pol-blk-bak"), p, "导出配置与加密备份").FillWidth().Clicked() {
						a.openPolicyBackupExportLocked(cfg)
					}
				}
				recheckLbl := "重新检查状态"
				if a.versionPolicyChecking {
					recheckLbl = "正在检查…"
				}
				if OutlinedBtn(c.Key("pol-blk-recheck"), p, recheckLbl).FillWidth().Disabled(a.versionPolicyChecking).Clicked() {
					a.checkVersionPolicyLocked(true)
				}
			})
		})
	})
	return true
}
