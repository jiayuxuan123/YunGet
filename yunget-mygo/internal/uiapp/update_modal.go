package uiapp

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/updater"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

func (a *App) checkUpdateLocked() {
	a.checkUpdateInternalLocked(true)
}

func (a *App) checkUpdateInternalLocked(manual bool) {
	if runtime.GOOS == "windows" {
		a.checkVersionPolicyLocked(manual)
	}
	if a.checkingUpdate {
		if manual {
			// 启动自动检查正在进行中时，手动点击不再被静默吞掉：升级为手动可见请求并立即反馈
			a.manualCheckPending = true
			a.updateStatus = "正在检查最新版本（优先官网镜像，自动回退 GitHub）…"
			a.setToastLocked("正在检查更新…")
		}
		return
	}
	cfg := a.store.Settings()
	a.checkingUpdate = true
	a.manualCheckPending = manual
	if manual {
		a.updateStatus = "正在检查最新版本（优先官网镜像，自动回退 GitHub）…"
	}
	_, ghToken, _ := a.store.AccountSecret("github")
	opts := updater.CheckOptions{
		CurrentVersion:     version.Current,
		IncludePrerelease:  cfg.AcceptPrereleaseUpdate,
		ProxyURL:           cfg.ProxyURL,
		GitHubMirrorPrefix: cfg.GitHubMirrorPrefix,
		GitHubToken:        strings.TrimSpace(ghToken),
		TransportWrapper:   a.wrapHTTPTransport,
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
		defer cancel()
		res := updater.Check(ctx, opts)
		a.mu.Lock()
		a.checkingUpdate = false
		effectiveManual := manual || a.manualCheckPending
		a.manualCheckPending = false
		autoUpgrade := a.policyAutoUpdatePending
		a.policyAutoUpdatePending = false
		if res.Error != "" {
			if effectiveManual {
				a.updateStatus = "检查更新失败：" + res.Error
				a.setToastLocked(a.updateStatus)
			}
			a.store.AddLog("WARN", "updater", "检查更新失败："+res.Error)
			if autoUpgrade && strings.TrimSpace(a.versionPolicy.DownloadUrl) != "" {
				_ = platform.OpenURL(a.versionPolicy.DownloadUrl)
				a.setToastLocked("已为您打开安全修复更新下载页")
			}
		} else if res.HasUpdate && res.Latest != nil {
			a.updateResult = &res
			a.updateDownloadErr = ""
			srcName := "官网镜像"
			if res.Latest.Source == "github" {
				srcName = "GitHub"
			}
			a.updateStatus = fmt.Sprintf("发现新版本 v%s（当前 v%s · 来源：%s）", res.Latest.Version, version.Current, srcName)
			a.store.AddLog("INFO", "updater", a.updateStatus)
			if autoUpgrade {
				a.showUpdateDialog = true
				if runtime.GOOS == "windows" && res.SelectedAsset != nil {
					a.startInAppUpdateLocked()
				} else if strings.TrimSpace(a.versionPolicy.DownloadUrl) != "" {
					_ = platform.OpenURL(a.versionPolicy.DownloadUrl)
				}
			} else if effectiveManual {
				a.showUpdateDialog = true
			} else if res.Latest.Version != a.store.Settings().IgnoredUpdateVersion {
				a.setToastLocked(fmt.Sprintf("发现云取新版本 v%s，可点击顶部横幅或设置页一键更新", res.Latest.Version))
			}
		} else {
			a.updateResult = &res
			if autoUpgrade {
				if strings.TrimSpace(a.versionPolicy.DownloadUrl) != "" {
					_ = platform.OpenURL(a.versionPolicy.DownloadUrl)
					a.setToastLocked("已为您打开安全修复更新下载页")
				} else if effectiveManual {
					a.updateStatus = fmt.Sprintf("当前 v%s 已是最新版本", version.Current)
					a.setToastLocked(a.updateStatus)
				}
			} else if effectiveManual {
				a.updateStatus = fmt.Sprintf("当前 v%s 已是最新版本", version.Current)
				a.setToastLocked(a.updateStatus)
			}
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) hasUnreadUpdateLocked(cfg store.Settings) bool {
	if a.updateResult == nil || !a.updateResult.HasUpdate || a.updateResult.Latest == nil {
		return false
	}
	return a.updateResult.Latest.Version != "" && a.updateResult.Latest.Version != cfg.IgnoredUpdateVersion
}

func (a *App) startInAppUpdateLocked() {
	if a.updateDownloading || a.updateResult == nil || !a.updateResult.HasUpdate || a.updateResult.Latest == nil {
		return
	}
	if a.updateResult.SelectedAsset == nil || len(a.updateResult.DownloadURLs) == 0 {
		a.updateDownloadErr = "当前版本未匹配到 Windows 安装包，请点击「前往官网下载」。"
		return
	}
	cfg := a.store.Settings()
	ctx, cancel := context.WithCancel(context.Background())
	a.updateCancel = cancel
	a.updateDownloading = true
	a.updateDownloadErr = ""
	a.updateDownloadedPath = ""
	a.updateProgress = updater.DownloadProgress{Stage: "正在连接下载镜像…"}

	res := *a.updateResult
	asset := *res.SelectedAsset
	urls := append([]string(nil), res.DownloadURLs...)
	ver := res.Latest.Version
	mode := res.InstallMode
	proxyURL := cfg.ProxyURL

	go func() {
		defer cancel()
		var lastInvalidate time.Time
		emitProg := func(p updater.DownloadProgress) {
			a.mu.Lock()
			a.updateProgress = p
			a.mu.Unlock()
			if time.Since(lastInvalidate) >= 120*time.Millisecond {
				lastInvalidate = time.Now()
				a.invalidate()
			}
		}

		var dstPath string
		var err error
		applyMode := mode
		usedDelta := false

		// 优先尝试二进制增量补丁：读取当前 YunGet.exe + 下载小体积 .ygdp 补丁 + 本地合成并校验 SHA-256；失败自动回退全量包
		if runtime.GOOS == "windows" && res.DeltaAsset != nil && len(res.DeltaURLs) > 0 {
			if curExe, exeErr := os.Executable(); exeErr == nil && curExe != "" {
				emitProg(updater.DownloadProgress{Stage: fmt.Sprintf("检测到增量补丁（%s），正在下载并合并…", FormatBytes(res.DeltaAsset.Size))})
				mergedPath, deltaErr := updater.DownloadAndMergeDelta(ctx, ver, *res.DeltaAsset, res.DeltaURLs, curExe, proxyURL, a.wrapHTTPTransport, emitProg)
				if deltaErr == nil {
					dstPath = mergedPath
					applyMode = updater.InstallModeSingleExe
					usedDelta = true
					a.store.AddLog("INFO", "updater", fmt.Sprintf("增量更新补丁合并校验通过：%s", res.DeltaAsset.Name))
				} else if ctx.Err() == nil {
					a.store.AddLog("WARN", "updater", fmt.Sprintf("增量补丁不可用，已自动回退全量安装包：%v", deltaErr))
					emitProg(updater.DownloadProgress{Stage: "增量补丁校验未命中，正在回退下载全量包…"})
				} else {
					err = ctx.Err()
				}
			}
		}

		if !usedDelta && err == nil {
			dstPath, err = updater.DownloadAndVerifyWithTransport(ctx, ver, asset, urls, proxyURL, a.wrapHTTPTransport, emitProg)
		}
		if err != nil {
			a.mu.Lock()
			a.updateDownloading = false
			a.updateCancel = nil
			if ctx.Err() != nil {
				a.updateDownloadErr = "已取消下载更新"
			} else {
				a.updateDownloadErr = "更新下载/校验失败：" + err.Error()
			}
			a.store.AddLog("ERROR", "updater", a.updateDownloadErr)
			a.mu.Unlock()
			a.invalidate()
			return
		}

		doneSize := asset.Size
		if usedDelta && res.DeltaAsset != nil {
			doneSize = res.DeltaAsset.Size
		}
		a.mu.Lock()
		a.updateDownloadedPath = dstPath
		a.updateProgress = updater.DownloadProgress{
			Downloaded: doneSize,
			Total:      doneSize,
			Stage:      "校验通过，正在启动安装/自更新程序…",
		}
		a.mu.Unlock()
		a.invalidate()

		if err := updater.ApplyUpdate(applyMode, dstPath); err != nil {
			a.mu.Lock()
			a.updateDownloading = false
			a.updateCancel = nil
			a.updateDownloadErr = "启动更新失败：" + err.Error()
			a.store.AddLog("ERROR", "updater", a.updateDownloadErr)
			a.mu.Unlock()
			a.invalidate()
			return
		}

		a.mu.Lock()
		a.quitting = true
		a.updateDownloading = false
		a.updateCancel = nil
		a.showUpdateDialog = false
		a.setToastLocked("更新程序已启动，正在退出当前版本完成升级…")
		a.mu.Unlock()
		a.invalidate()

		time.Sleep(350 * time.Millisecond)
		mygo.App.Quit()
	}()
}

func (a *App) cancelInAppUpdateLocked() {
	if a.updateCancel != nil {
		a.updateCancel()
		a.updateCancel = nil
	}
	a.updateDownloading = false
}

func (a *App) renderUpdateBanner(c *ui.Context, p Palette, cfg store.Settings) {
	if !a.hasUnreadUpdateLocked(cfg) || a.showUpdateDialog {
		return
	}
	rel := a.updateResult.Latest
	ui.Row(c.Key("upd-banner")).FillWidth().Padding(8, 16).Gap(10).Background(p.PrimaryContainer).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Textf(c, "发现云取新版本 v%s（当前 v%s），支持应用内高速下载与 SHA-256 校验一键更新", rel.Version, version.Current).FontSize(12).Bold().TextColor(p.OnPrimaryContainer).Grow(1)
		if PrimaryBtn(c.Key("upd-ban-open"), p, "查看并更新").Padding(5, 12).Clicked() {
			a.showUpdateDialog = true
		}
		if OutlinedBtn(c.Key("upd-ban-ign"), p, "忽略此版本").Padding(5, 10).Clicked() {
			_ = a.store.UpdateSettings(func(s *store.Settings) { s.IgnoredUpdateVersion = rel.Version })
		}
	})
}

func (a *App) renderUpdateModal(c *ui.Context, p Palette, cfg store.Settings) bool {
	if !a.showUpdateDialog || a.updateResult == nil || a.updateResult.Latest == nil {
		return false
	}
	rel := a.updateResult.Latest
	onClose := func() {
		if a.updateDownloading {
			a.setToastLocked("正在下载更新，请先点击「取消下载」再关闭")
			return
		}
		a.showUpdateDialog = false
	}
	a.renderModalShell(c, p, "app-update", 620, fmt.Sprintf("发现新版本 v%s", rel.Version), onClose, func() {
		modeText := "便携版（自动解压覆盖并重启）"
		if a.updateResult.DeltaAsset != nil {
			modeText = "增量补丁（仅替换主程序并自动重启）"
		} else if a.updateResult.InstallMode == "installer" {
			modeText = "安装版（拉起安装器无损覆盖升级）"
		}
		srcText := "Cloudflare 官网镜像"
		if rel.Source == "github" {
			srcText = "GitHub Releases"
		}
		ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
			DesktopPillColors(c, "当前 v"+version.Current+" → v"+rel.Version, p.PrimaryContainer, p.OnPrimaryContainer)
			DesktopPill(c, p, modeText)
			DesktopPill(c, p, "源："+srcText)
			if rel.Prerelease {
				DesktopPillColors(c, "测试版", p.ErrorContainer, p.OnErrorContainer)
			}
		})

		if a.updateResult.SelectedAsset != nil {
			as := a.updateResult.SelectedAsset
			info := fmt.Sprintf("匹配安装包：%s（%s）", as.Name, FormatBytes(as.Size))
			if a.updateResult.DeltaAsset != nil {
				info = fmt.Sprintf("支持增量补丁更新：%s（仅 %s，全量 %s，失败自动回退）", a.updateResult.DeltaAsset.Name, FormatBytes(a.updateResult.DeltaAsset.Size), FormatBytes(as.Size))
			} else if as.SHA256 != "" {
				shortSHA := as.SHA256
				if len(shortSHA) > 16 {
					shortSHA = shortSHA[:16] + "…"
				}
				info += " · SHA-256: " + shortSHA
			}
			ui.Text(c, info).FontSize(12).TextColor(p.OnSurfaceVariant)
		}

		if strings.TrimSpace(rel.Summary) != "" {
			ui.Column(c).FillWidth().Padding(12).Gap(6).Radius(12).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
				ui.Text(c, "更新说明").FontSize(13).Bold().TextColor(p.OnSurface)
				ui.Text(c, rel.Summary).FontSize(12).TextColor(p.OnSurfaceVariant)
			})
		}

		if a.updateDownloading {
			pr := a.updateProgress
			pct := float32(0)
			if pr.Total > 0 && pr.Downloaded > 0 {
				pct = float32(pr.Downloaded) / float32(pr.Total)
				if pct > 1 {
					pct = 1
				}
			}
			ui.Column(c).FillWidth().Padding(12).Gap(8).Radius(12).Background(p.SurfaceContainerLow).Border(1, p.Primary).Children(func() {
				stage := pr.Stage
				if stage == "" {
					stage = "正在下载更新包…"
				}
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, stage).FontSize(13).Bold().TextColor(p.Primary).Grow(1)
					if pr.SpeedBps > 0 {
						ui.Text(c, FormatSpeed(uint64(pr.SpeedBps))).FontSize(12).TextColor(p.OnSurfaceVariant)
					}
				})
				ui.Box(c).FillWidth().Height(8).Radius(4).Background(p.SurfaceContainerHighest).Clip().Children(func() {
					fillW := pct * 540
					if fillW < 6 && pct > 0 {
						fillW = 6
					}
					ui.Box(c).Width(fillW).Height(8).Radius(4).Background(p.Primary)
				})
				if pr.Total > 0 {
					ui.Textf(c, "已下载 %s / %s (%.1f%%)", FormatBytes(pr.Downloaded), FormatBytes(pr.Total), pct*100).FontSize(11).TextColor(p.OnSurfaceVariant)
				} else if pr.Downloaded > 0 {
					ui.Textf(c, "已下载 %s", FormatBytes(pr.Downloaded)).FontSize(11).TextColor(p.OnSurfaceVariant)
				}
			})
		}

		if a.updateDownloadErr != "" {
			ui.Text(c, a.updateDownloadErr).FontSize(12).TextColor(p.Error)
		}

		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Wrap().Children(func() {
			if a.updateDownloading {
				if OutlinedBtn(c.Key("upd-cancel"), p, "取消下载").Clicked() {
					a.cancelInAppUpdateLocked()
				}
			} else {
				if OutlinedBtn(c.Key("upd-ignore"), p, "忽略此版本").Clicked() {
					_ = a.store.UpdateSettings(func(s *store.Settings) { s.IgnoredUpdateVersion = rel.Version })
					a.showUpdateDialog = false
				}
				if OutlinedBtn(c.Key("upd-web"), p, "前往官网下载").Clicked() {
					dlURL := strings.TrimSpace(a.versionPolicy.DownloadUrl)
					if dlURL == "" {
						dlURL = "https://yunget.yunl.us.ci/download/"
					}
					_ = platform.OpenURL(dlURL)
				}
				if OutlinedBtn(c.Key("upd-later"), p, "稍后再说").Clicked() {
					a.showUpdateDialog = false
				}
				if runtime.GOOS == "windows" && a.updateResult.SelectedAsset != nil {
					if PrimaryBtn(c.Key("upd-now"), p, "立即下载并一键更新").Clicked() {
						a.startInAppUpdateLocked()
					}
				}
			}
		})
	})
	return true
}
