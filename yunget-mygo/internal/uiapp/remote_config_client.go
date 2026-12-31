package uiapp

import (
	"context"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"time"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/updater"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

func (a *App) remoteConfigTTLDurationLocked() time.Duration {
	if a.remoteConfig == nil || a.remoteConfig.TTLSeconds <= 0 {
		return 30 * time.Minute
	}
	d := time.Duration(a.remoteConfig.TTLSeconds) * time.Second
	if d < time.Minute {
		return time.Minute
	}
	if d > 24*time.Hour {
		return 24 * time.Hour
	}
	return d
}

func (a *App) syncMirrorPrefixLocked(cfg store.Settings) {
	if a.resolver == nil {
		return
	}
	prefix := strings.TrimSpace(cfg.GitHubMirrorPrefix)
	if rc := a.remoteConfig; prefix == "" && !cfg.RemoteConfigDisabled && rc != nil && !rc.KillSwitch && len(rc.Mirrors.GitHubPrefixes) > 0 {
		prefix = rc.Mirrors.GitHubPrefixes[0]
	}
	a.resolver.GitHubMirrorPrefix = prefix
}

func (a *App) clearRemoteConfigLocked() {
	a.remoteConfig = nil
	a.remoteConfigFetchedAt = time.Time{}
	a.syncMirrorPrefixLocked(a.store.Settings())
}

func (a *App) checkRemoteConfigLocked(force bool) {
	if startupOptionalFeaturesDisabled {
		return
	}
	cfg := a.store.Settings()
	if cfg.RemoteConfigDisabled {
		a.clearRemoteConfigLocked()
		if force {
			a.setToastLocked("已关闭云控与热补丁接收")
		}
		return
	}
	if a.remoteConfigBusy {
		return
	}
	if !force && !a.remoteConfigFetchedAt.IsZero() && time.Since(a.remoteConfigFetchedAt) < a.remoteConfigTTLDurationLocked() {
		return
	}
	baseURL := a.versionPolicyBaseURL
	a.remoteConfigBusy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		cl, err := updater.NewPolicyHTTPClient(cfg.ProxyURL, cfg.DoHURL, 8*time.Second)
		if err != nil {
			cl = &http.Client{Timeout: 8 * time.Second}
		}
		cl.Transport = a.wrapHTTPTransport(cl.Transport)
		rc := updater.FetchRemoteConfig(ctx, cl, baseURL, version.Current, cfg.InstallID)
		a.mu.Lock()
		// 若拉取期间用户已关闭云控开关，丢弃结果。
		if a.store.Settings().RemoteConfigDisabled {
			a.clearRemoteConfigLocked()
			a.remoteConfigBusy = false
			a.mu.Unlock()
			return
		}
		a.remoteConfig = &rc
		a.remoteConfigFetchedAt = time.Now()
		a.remoteConfigBusy = false
		// 仅在用户未手动配置镜像前缀时，用云控首个镜像作为默认兜底。
		a.syncMirrorPrefixLocked(a.store.Settings())
		if force {
			if rc.KillSwitch {
				a.setToastLocked("已刷新云控：云端当前处于安全暂停态")
			} else if rc.ActiveHotfix != nil {
				a.setToastLocked("已刷新云控：检测到热修复补丁 v" + rc.ActiveHotfix.TargetVersion)
			} else {
				a.setToastLocked(fmt.Sprintf("云控配置已同步（rev #%d）", rc.Revision))
			}
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) triggerRemoteHotfixLocked() {
	if startupOptionalFeaturesDisabled {
		return
	}
	if a.remoteConfig == nil || a.remoteConfig.ActiveHotfix == nil {
		return
	}
	res := updater.BuildHotfixCheckResult(version.Current, a.remoteConfig.ActiveHotfix)
	if res == nil {
		a.setToastLocked("热补丁元数据不完整，已跳过")
		return
	}
	a.updateResult = res
	a.showUpdateDialog = true
	a.startInAppUpdateLocked()
}

func (a *App) renderHotfixBannerLocked(c *ui.Context, p Palette, cfg store.Settings) {
	if startupOptionalFeaturesDisabled {
		return
	}
	if cfg.RemoteConfigDisabled || a.remoteConfig == nil || a.remoteConfig.KillSwitch || a.remoteConfig.ActiveHotfix == nil {
		return
	}
	hf := a.remoteConfig.ActiveHotfix
	key := fmt.Sprintf("hotfix:%q:%q", hf.ID, hf.TargetVersion)
	if a.dismissedHotfixID == key {
		return
	}
	bg := p.PrimaryContainer
	fg := p.OnPrimaryContainer
	borderCol := p.Primary
	if p.Dark {
		borderCol = ui.RGBA(p.Primary.R, p.Primary.G, p.Primary.B, 0.55)
	} else {
		borderCol = ui.RGBA(p.Primary.R, p.Primary.G, p.Primary.B, 0.35)
	}
	sizeHint := ""
	if hf.DeltaSize > 0 {
		sizeHint = " · 约 " + FormatBytes(hf.DeltaSize)
	}
	ui.Box(c.Key("rc-hotfix-banner")).FillWidth().Padding(8, 16, 0, 16).Children(func() {
		ui.Row(c).FillWidth().Padding(9, 14).Gap(10).Radius(10).Background(bg).Border(1, borderCol).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, deskNotice).Size(15, 15).TextColor(p.Primary)
			ui.Text(c, hf.Title+sizeHint).FontSize(12.5).Bold().TextColor(fg).Grow(1)
			if PrimaryBtn(c.Key("rc-hf-apply"), p, "一键热修").Clicked() {
				a.triggerRemoteHotfixLocked()
			}
			if OutlinedBtn(c.Key("rc-hf-later"), p, "稍后").Clicked() {
				a.dismissedHotfixID = key
			}
		})
	})
}

func (a *App) renderRemoteBannerLocked(c *ui.Context, p Palette, cfg store.Settings, seasonalSkin string) {
	if startupOptionalFeaturesDisabled {
		return
	}
	if cfg.RemoteConfigDisabled || a.remoteConfig == nil || a.remoteConfig.KillSwitch || a.remoteConfig.Banner == nil {
		return
	}
	bn := a.remoteConfig.Banner
	key := "id:" + bn.ID
	if bn.ID == "" {
		key = fmt.Sprintf("content:%q:%q:%q", bn.Title, bn.Message, bn.ActionURL)
	}
	if a.dismissedRemoteBannerID == key {
		return
	}
	bg := p.Surface
	borderCol := p.OutlineVariant
	accent := p.Primary
	titleCol := p.OnSurface
	switch strings.ToLower(bn.Tone) {
	case "festive":
		if seasonalSkin == SeasonalSkinNewYearDay {
			if p.Dark {
				bg = ui.RGB(28, 34, 54)
				borderCol = ui.RGB(196, 152, 74)
				accent = ui.RGB(244, 200, 108)
				titleCol = ui.RGB(252, 231, 184)
			} else {
				bg = ui.RGB(255, 246, 232)
				borderCol = ui.RGB(232, 188, 114)
				accent = ui.RGB(217, 78, 52)
				titleCol = ui.RGB(132, 68, 16)
			}
		} else {
			bg = p.PrimaryContainer
			borderCol = p.Warn
			accent = p.Warn
			titleCol = p.OnPrimaryContainer
		}
	case "warn":
		borderCol = p.Warn
		accent = p.Warn
	}
	ui.Box(c.Key("rc-info-banner")).FillWidth().Padding(8, 16, 0, 16).Children(func() {
		ui.Row(c).FillWidth().Padding(8, 14).Gap(10).Radius(10).Background(bg).Border(1, borderCol).AlignItems(ui.Center).Children(func() {
			if strings.EqualFold(bn.Tone, "festive") {
				ui.Icon(c, svgFestiveSparkle).Size(15, 15).TextColor(accent)
			} else {
				ui.Icon(c, deskInfo).Size(15, 15).TextColor(accent)
			}
			line := bn.Title
			if bn.Message != "" {
				if line != "" {
					line += " · "
				}
				line += bn.Message
			}
			ui.Text(c, line).FontSize(12.5).TextColor(titleCol).Grow(1)
			if bn.ActionLabel != "" && bn.ActionURL != "" && updater.ValidatePublicHTTPSURL(bn.ActionURL) {
				if OutlinedBtn(c.Key("rc-bn-act"), p, bn.ActionLabel).Clicked() {
					_ = platform.OpenURL(bn.ActionURL)
				}
			}
			if bn.Dismissible {
				if OutlinedBtn(c.Key("rc-bn-close"), p, "关闭").Clicked() {
					a.dismissedRemoteBannerID = key
				}
			}
		})
	})
}

func (a *App) scheduleRemoteConfigPollLocked() {
	if startupOptionalFeaturesDisabled {
		return
	}
	if runtime.GOOS == "windows" && !a.remoteConfigFetchedAt.IsZero() && !a.remoteConfigBusy && !a.store.Settings().RemoteConfigDisabled {
		if time.Since(a.remoteConfigFetchedAt) >= a.remoteConfigTTLDurationLocked() {
			a.checkRemoteConfigLocked(false)
		}
	}
}
