package uiapp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/batch"
	"github.com/jiayuxuan123/yunget-mygo/internal/diagnostics"
	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

const maxBatchTxtBytes = 4 << 20 // 4 MiB

var batchCategories = []string{"全部", "视频", "音频", "压缩包", "文档", "安装包", "图片", "其他"}

func (a *App) buildBatchPluginRulesLocked() []batch.PluginPatternRule {
	if a.plugins == nil {
		return nil
	}
	specs := a.plugins.CloudProviders()
	if len(specs) == 0 {
		return nil
	}
	rules := make([]batch.PluginPatternRule, 0, len(specs))
	for _, cp := range specs {
		if len(cp.MatchPatterns) == 0 {
			continue
		}
		hasAcc := false
		if a.store != nil {
			if _, ok := a.store.PrimaryAccount(cp.ID); ok {
				hasAcc = true
			} else if cp.PluginID != "" {
				_, hasAcc = a.store.PrimaryAccount(cp.PluginID)
			}
		}
		display := strings.TrimSpace(cp.Name)
		if display == "" {
			display = cp.ID
		}
		rules = append(rules, batch.PluginPatternRule{
			PluginID:        cp.ID,
			DisplayName:     display,
			MatchPatterns:   cp.MatchPatterns,
			RequiresAccount: cp.LoginSpec != nil,
			HasAccount:      hasAcc,
		})
	}
	return rules
}

func (a *App) freeDownloadDiskBytesLocked() int64 {
	dlDir := ""
	if a.store != nil {
		cfg := a.store.Settings()
		dlDir = strings.TrimSpace(cfg.DownloadDir)
		if dlDir == "" {
			dlDir = filepath.Join(a.store.DataDir(), "downloads")
		}
	}
	if dlDir == "" {
		return -1
	}
	free, ok := diagnostics.FreeDiskSpaceBytes(dlDir)
	if !ok {
		return -1
	}
	return int64(free)
}

func (a *App) openBatchConfirmLocked(raw, title string) {
	if strings.TrimSpace(title) == "" {
		title = "批量下载确认"
	}
	plan := batch.BuildPlan(raw, a.buildBatchPluginRulesLocked(), a.freeDownloadDiskBytesLocked(), nil, title)
	a.activeBatchPlan = plan
	a.batchCategoryFilter = "全部"
	a.batchCodeInput = ""
	a.batchCodeDrafts = make(map[string]string, len(plan.Items))
	a.batchSubmitting = false
	for _, it := range plan.Items {
		if it.ExtractCode != "" {
			a.batchCodeDrafts[it.ID] = it.ExtractCode
		}
	}
}

func (a *App) refreshBatchSpaceLocked() {
	if a.activeBatchPlan == nil {
		return
	}
	a.activeBatchPlan.Space = batch.AssessSpace(a.activeBatchPlan.Items, a.activeBatchPlan.Space.FreeBytes)
}

func batchItemMatchesCategory(it batch.BatchItem, filter string) bool {
	if filter == "" || filter == "全部" {
		return true
	}
	return it.Category == filter
}

func batchSelectedReadyCount(plan *batch.BatchPlan) int {
	if plan == nil {
		return 0
	}
	n := 0
	for _, it := range plan.Items {
		if it.Selected && it.Status == batch.StatusReady {
			n++
		}
	}
	return n
}

func (a *App) importBatchTxtDialogLocked() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  "导入 TXT 链接列表",
			Filters: []mygo.FileFilter{
				{Name: "TXT 链接列表", Extensions: []string{"txt"}},
			},
		})
		if err != nil || len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
			return
		}
		a.mu.Lock()
		_ = a.importBatchTxtFromPathLocked(paths[0])
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) importBatchTxtFromPathLocked(filePath string) error {
	info, err := os.Stat(filePath)
	if err != nil {
		a.setToastLocked("读取文件失败：" + err.Error())
		return err
	}
	if info.Size() > maxBatchTxtBytes {
		err := fmt.Errorf("TXT 文件超过 4 MB 上限")
		a.setToastLocked(err.Error())
		return err
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		a.setToastLocked("读取文件失败：" + err.Error())
		return err
	}
	text := strings.TrimSpace(strings.TrimPrefix(string(data), "\uFEFF"))
	if text == "" {
		a.setToastLocked("文件内容为空")
		return nil
	}
	a.rawInput = text
	resolveLastAutoRawMap[a] = text
	if !batch.IsSingleFastPath(text) {
		a.openBatchConfirmLocked(text, "批量下载确认")
		a.setToastLocked(fmt.Sprintf("已导入 %d 项链接", len(a.activeBatchPlan.Items)))
		return nil
	}
	if detected := parser.Detect(text); detected != nil && detected.Password != "" {
		a.passcode = detected.Password
	}
	a.startResolveLocked(text)
	return nil
}

func isDirectBatchEnqueueItem(it batch.BatchItem) bool {
	if it.SourceKind == batch.SourceDirectHTTP || it.SourceKind == batch.SourceMagnetTorrent {
		return true
	}
	if it.SourceKind == batch.SourceGitHubRelease {
		low := strings.ToLower(it.NormalizedURL)
		return strings.Contains(low, "/releases/download/") ||
			strings.Contains(low, "raw.githubusercontent.com") ||
			strings.Contains(low, "objects.githubusercontent.com")
	}
	return false
}

func buildBatchReportFromOutcomes(plan *batch.BatchPlan, outcomes []batch.BatchItemOutcome, elapsed time.Duration) *batch.BatchReport {
	rep := &batch.BatchReport{
		Title:    "批次报告",
		Outcomes: outcomes,
	}
	if plan != nil {
		rep.BatchID = plan.BatchID
		if strings.TrimSpace(plan.Title) != "" {
			rep.Title = plan.Title
		}
	}
	rep.TotalCount = len(outcomes)
	for _, o := range outcomes {
		switch {
		case o.SkippedDuplicate:
			rep.SkippedCount++
		case o.Succeeded:
			rep.SucceededCount++
			if o.BytesDownloaded > 0 {
				rep.TotalBytes += o.BytesDownloaded
			}
		default:
			rep.FailedCount++
		}
	}
	if elapsed > 0 {
		rep.ElapsedMs = elapsed.Milliseconds()
	}
	return rep
}

func (a *App) submitBatchPlanLocked() {
	plan := a.activeBatchPlan
	if plan == nil || a.batchSubmitting {
		return
	}
	if a.isPolicyBlockedLocked() {
		a.setToastLocked("请先完成安全修复升级或备份导出")
		return
	}
	if batchSelectedReadyCount(plan) == 0 {
		a.setToastLocked("请先勾选需要下载的项目")
		return
	}

	a.batchSubmitting = true
	planCopy := *plan
	itemsCopy := append([]batch.BatchItem(nil), plan.Items...)
	planCopy.Items = itemsCopy
	codes := make(map[string]string, len(itemsCopy))
	for _, it := range itemsCopy {
		if it.ExtractCode != "" {
			codes[it.NormalizedURL] = it.ExtractCode
		}
	}
	a.batchLastCodes = codes

	go a.executeBatchPlanAsync(&planCopy)
}

func (a *App) executeBatchPlanAsync(plan *batch.BatchPlan) {
	started := time.Now()
	outcomes := make([]batch.BatchItemOutcome, 0, len(plan.Items))
	pending := make([]batch.BatchItem, 0, len(plan.Items))
	for _, it := range plan.Items {
		if it.Status == batch.StatusDuplicateSkipped {
			outcomes = append(outcomes, batch.BatchItemOutcome{
				ItemID:           it.ID,
				FileName:         it.ResolvedSaveName,
				SourceURL:        it.NormalizedURL,
				ProviderLabel:    it.ProviderLabel,
				SkippedDuplicate: true,
				ErrorMessage:     it.Reason,
			})
			continue
		}
		if it.Selected && it.Status == batch.StatusReady {
			pending = append(pending, it)
		}
	}

	blockedProviders := map[string]bool{}
	pathLock := batch.NewTargetPathLock()
	doneIDs := map[string]bool{}

	for len(doneIDs) < len(pending) {
		remaining := make([]batch.BatchItem, 0, len(pending)-len(doneIDs))
		for _, it := range pending {
			if !doneIDs[it.ID] {
				remaining = append(remaining, it)
			}
		}
		next := batch.PickNextUnblocked(remaining, blockedProviders)
		if next == nil {
			break
		}
		item := *next
		doneIDs[item.ID] = true

		lockKey := item.ResolvedSaveName
		for !pathLock.TryAcquire(lockKey) {
			lockKey += "_"
		}
		out := a.submitSingleBatchItem(item)
		pathLock.Release(lockKey)
		outcomes = append(outcomes, out)

		if !out.Succeeded && !out.SkippedDuplicate {
			lowErr := strings.ToLower(out.ErrorMessage)
			if strings.Contains(lowErr, "429") || strings.Contains(lowErr, "限流") || strings.Contains(lowErr, "频繁") {
				blockedProviders[item.ProviderID] = true
			}
		}
	}

	report := buildBatchReportFromOutcomes(plan, outcomes, time.Since(started))

	a.mu.Lock()
	a.batchSubmitting = false
	a.activeBatchPlan = nil
	a.batchLastReport = report
	a.showBatchReport = true
	if report.SucceededCount > 0 {
		a.currentTab = TabDownload
		a.dlFilter = DlFilterActive
	}
	a.setToastLocked(fmt.Sprintf("批量提交完成：成功 %d，失败 %d，跳过 %d", report.SucceededCount, report.FailedCount, report.SkippedCount))
	a.mu.Unlock()
	a.invalidate()
}

func (a *App) submitSingleBatchItem(it batch.BatchItem) batch.BatchItemOutcome {
	out := batch.BatchItemOutcome{
		ItemID:        it.ID,
		FileName:      it.ResolvedSaveName,
		SourceURL:     it.NormalizedURL,
		ProviderLabel: it.ProviderLabel,
	}

	if isDirectBatchEnqueueItem(it) {
		plat := it.ProviderID
		if it.SourceKind == batch.SourceMagnetTorrent {
			plat = "magnet"
		} else if it.SourceKind == batch.SourceDirectHTTP {
			plat = "direct"
		}
		resItem := parser.ResolvedItem{
			Name:     it.ResolvedSaveName,
			URL:      it.NormalizedURL,
			Platform: plat,
			Size:     it.SizeBytes,
		}
		a.mu.Lock()
		if a.engine == nil || a.store == nil {
			a.mu.Unlock()
			out.ErrorMessage = "下载引擎未就绪"
			return out
		}
		prevLen := len(a.tasks)
		prevToast := a.toastText
		a.enqueueItemLocked(resItem)
		newLen := len(a.tasks)
		newToast := a.toastText
		a.mu.Unlock()
		a.invalidate()

		if newLen > prevLen {
			out.Succeeded = true
			if it.SizeBytes > 0 {
				out.BytesDownloaded = it.SizeBytes
			}
			return out
		}
		if strings.Contains(newToast, "已跳过已存在文件") {
			out.SkippedDuplicate = true
			out.ErrorMessage = newToast
			return out
		}
		if newToast != "" && newToast != prevToast {
			out.ErrorMessage = newToast
		} else {
			out.ErrorMessage = "加入下载队列失败"
		}
		return out
	}

	// Cloud share / plugin custom / GitHub release page: resolve first.
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	var resolved []parser.ResolvedItem
	if a.plugins != nil {
		if descs, _, err := a.plugins.Parse(ctx, it.NormalizedURL); err == nil && len(descs) > 0 {
			for i, d := range descs {
				fn := d.FileName
				if fn == "" {
					fn = parser.GuessFileName(d.URL)
				}
				resolved = append(resolved, parser.ResolvedItem{
					ID:       fmt.Sprintf("batch-pl-%s-%d", it.ID, i),
					Name:     fn,
					Size:     d.Size,
					URL:      d.URL,
					Platform: d.Platform,
					Headers:  d.Headers,
				})
			}
		}
	}
	if len(resolved) == 0 && a.resolver != nil {
		var cookies map[string]string
		if a.store != nil {
			a.resolver.GitHubMirrorPrefix = a.store.Settings().GitHubMirrorPrefix
			cookies = a.store.AllSecrets()
		}
		_, items, _, err := a.resolver.Resolve(ctx, it.NormalizedURL, it.ExtractCode, cookies)
		if err != nil {
			out.ErrorMessage = err.Error()
			return out
		}
		resolved = items
	}
	if len(resolved) == 0 {
		out.ErrorMessage = "未解析到可下载条目"
		return out
	}

	enqueued := 0
	var lastErr string
	for _, ri := range resolved {
		if ri.IsDir || !isDownloadableResolvedItem(ri) {
			continue
		}
		if strings.TrimSpace(ri.URL) == "" && ri.Platform != "" && ri.ID != "" && a.resolver != nil {
			var sec string
			if a.store != nil {
				_, sec, _ = a.store.AccountSecret(ri.Platform)
			}
			rctx, rcancel := context.WithTimeout(context.Background(), 20*time.Second)
			dl, hdrs, rerr := a.resolver.ResolveDownloadLink(rctx, sec, ri)
			rcancel()
			if rerr != nil {
				lastErr = rerr.Error()
				continue
			}
			ri.URL = dl
			if len(hdrs) > 0 {
				ri.Headers = hdrs
			}
		}
		if strings.TrimSpace(ri.URL) == "" {
			continue
		}
		a.mu.Lock()
		if a.engine == nil || a.store == nil {
			a.mu.Unlock()
			lastErr = "下载引擎未就绪"
			continue
		}
		prevLen := len(a.tasks)
		a.enqueueItemLocked(ri)
		if len(a.tasks) > prevLen {
			enqueued++
			if ri.Size > 0 {
				out.BytesDownloaded += ri.Size
			}
		} else {
			lastErr = a.toastText
		}
		a.mu.Unlock()
		a.invalidate()
	}

	if enqueued > 0 {
		out.Succeeded = true
		return out
	}
	if lastErr == "" {
		lastErr = "未找到可下载文件"
	}
	out.ErrorMessage = lastErr
	return out
}

func (a *App) retryFailedBatchItemsLocked() {
	rep := a.batchLastReport
	if rep == nil {
		return
	}
	var lines []string
	for _, o := range rep.Outcomes {
		if o.Succeeded || o.SkippedDuplicate || strings.TrimSpace(o.SourceURL) == "" {
			continue
		}
		line := o.SourceURL
		if a.batchLastCodes != nil {
			if code := strings.TrimSpace(a.batchLastCodes[o.SourceURL]); code != "" {
				line += " 提取码: " + code
			}
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		a.setToastLocked("没有可重试的失败项")
		return
	}
	a.showBatchReport = false
	a.openBatchConfirmLocked(strings.Join(lines, "\n"), "重试失败项")
}

// renderBatchModals 渲染 M4 批量下载确认与批次报告弹窗；未遮挡其他高层弹窗。
func (a *App) renderBatchModals(c *ui.Context, p Palette, cfg store.Settings) bool {
	higherModalOpen := a.webLoginKind != "" ||
		a.previewItem != nil ||
		a.showUpdateDialog ||
		(cfg.ConcurrencyNoticeSeenVer < policy.ConcurrencyNoticeVersion && !a.showProviderConcurrency) ||
		a.showProviderConcurrency ||
		a.accountDialogKey != "" ||
		a.showNewDownload
	if higherModalOpen {
		return false
	}
	if a.showBatchReport && a.batchLastReport != nil {
		a.renderBatchReportModal(c, p)
		return true
	}
	if a.activeBatchPlan != nil {
		a.renderBatchConfirmModal(c, p)
		return true
	}
	return false
}

func (a *App) renderBatchConfirmModal(c *ui.Context, p Palette) {
	plan := a.activeBatchPlan
	if plan == nil {
		return
	}
	title := plan.Title
	if strings.TrimSpace(title) == "" {
		title = "批量下载确认"
	}
	a.renderModalShell(c, p, "batch-confirm", 820, title, func() {
		if !a.batchSubmitting {
			a.activeBatchPlan = nil
		}
	}, func() {
		// 1. 分类筛选 + 全选 / 反选
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			for _, cat := range batchCategories {
				catCopy := cat
				selected := a.batchCategoryFilter == catCopy || (a.batchCategoryFilter == "" && catCopy == "全部")
				if FilterChip(c.Key("bcat-"+catCopy), p, catCopy, selected).Clicked() {
					a.batchCategoryFilter = catCopy
				}
			}
			ui.Box(c).Grow(1)
			if OutlinedBtn(c.Key("bsel-all"), p, "全选").Padding(5, 10).Disabled(a.batchSubmitting).Clicked() {
				for i := range plan.Items {
					if plan.Items[i].Status == batch.StatusReady && batchItemMatchesCategory(plan.Items[i], a.batchCategoryFilter) {
						plan.Items[i].Selected = true
					}
				}
				a.refreshBatchSpaceLocked()
			}
			if OutlinedBtn(c.Key("bsel-inv"), p, "反选").Padding(5, 10).Disabled(a.batchSubmitting).Clicked() {
				for i := range plan.Items {
					if plan.Items[i].Status == batch.StatusReady && batchItemMatchesCategory(plan.Items[i], a.batchCategoryFilter) {
						plan.Items[i].Selected = !plan.Items[i].Selected
					}
				}
				a.refreshBatchSpaceLocked()
			}
		})

		// 2. 磁盘空间评估条
		spaceBg := p.SurfaceContainer
		spaceFg := p.OnSurface
		if !plan.Space.Sufficient {
			spaceBg = p.ErrorContainer
			spaceFg = p.OnErrorContainer
		} else if plan.Space.Warning != "" {
			spaceBg = p.SecondaryContainer
			spaceFg = p.OnSecondaryContainer
		}
		ui.Row(c.Key("bspace-bar")).FillWidth().Padding(8, 12).Radius(10).Background(spaceBg).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			needText := "未知"
			if plan.Space.KnownTotalBytes > 0 {
				needText = FormatBytes(plan.Space.KnownTotalBytes)
			}
			freeText := "未知"
			if plan.Space.FreeBytes >= 0 {
				freeText = FormatBytes(plan.Space.FreeBytes)
			}
			ui.Textf(c, "预计需要：%s · 目标盘剩余：%s", needText, freeText).FontSize(12).Bold().TextColor(spaceFg)
			if plan.Space.Warning != "" {
				ui.Text(c, plan.Space.Warning).FontSize(12).TextColor(spaceFg).Grow(1)
			}
		})

		// 3. 统一提取码快捷框（可作为「同步同组」默认值）
		hasCloud := false
		for _, it := range plan.Items {
			if it.SourceKind == batch.SourceCloudShare || it.Status == batch.StatusNeedsCode {
				hasCloud = true
				break
			}
		}
		if hasCloud {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "默认提取码").FontSize(12).TextColor(p.OnSurfaceVariant)
				ui.TextInput(c.Key("batch-code-global"), &a.batchCodeInput).Placeholder("输入 4-8 位提取码").Width(160)
			})
		}

		// 4. 条目列表（固定高度滚动，确保底部确认按钮始终可见）
		if a.batchCodeDrafts == nil {
			a.batchCodeDrafts = map[string]string{}
		}
		visible := 0
		ui.Scroll(c.Key("batch-list-scroll")).FillWidth().Height(240).Children(func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				for i := range plan.Items {
					it := &plan.Items[i]
					if !batchItemMatchesCategory(*it, a.batchCategoryFilter) {
						continue
					}
					visible++
					rowBg := p.SurfaceContainerLow
					if it.Status == batch.StatusDuplicateSkipped || it.Status == batch.StatusInvalid {
						rowBg = p.SurfaceContainer
					}
					itemIdx := i
					ui.Column(c.Key("bitem-"+it.ID)).FillWidth().Padding(10, 12).Gap(6).Radius(10).Background(rowBg).Border(1, p.OutlineVariant).Children(func() {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
							selectable := it.Status == batch.StatusReady
							checked := selectable && it.Selected
							chk := ui.Checkbox(c.Key("bchk-"+it.ID), &checked, "").Disabled(!selectable || a.batchSubmitting)
							if chk.Changed() && selectable {
								it.Selected = checked
								a.refreshBatchSpaceLocked()
							}
							ui.Text(c, it.ResolvedSaveName).FontSize(13).Bold().TextColor(p.OnSurface).Grow(1).MaxLines(1).TooltipTruncated()
							if it.ResolvedSaveName != it.FileName && it.Status != batch.StatusDuplicateSkipped {
								DesktopPillColors(c, "已重命名", p.PrimaryContainer, p.OnPrimaryContainer)
							}
							DesktopPill(c, p, it.ProviderLabel)
							if it.Category != "" {
								DesktopPillColors(c, it.Category, p.SurfaceContainerHighest, p.OnSurfaceVariant)
							}
							switch it.Status {
							case batch.StatusDuplicateSkipped:
								DesktopPillColors(c, "重复已跳过", p.SecondaryContainer, p.OnSecondaryContainer)
							case batch.StatusInvalid:
								DesktopPillColors(c, "无效", p.ErrorContainer, p.OnErrorContainer)
							case batch.StatusNeedsAccount:
								DesktopPillColors(c, "需登录", p.ErrorContainer, p.OnErrorContainer)
								if OutlinedBtn(c.Key("blogin-"+it.ID), p, "登录").Padding(3, 8).Clicked() {
									a.openAccountDialogLocked(it.ProviderID)
								}
							case batch.StatusNeedsCode:
								DesktopPillColors(c, "待填提取码", p.SecondaryContainer, p.OnSecondaryContainer)
							default:
								sizeLabel := "大小未知"
								if it.SizeBytes > 0 {
									sizeLabel = FormatBytes(it.SizeBytes)
								}
								ui.Text(c, sizeLabel).FontSize(11).TextColor(p.OnSurfaceVariant)
							}
						})

						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
							if it.Reason != "" {
								ui.Text(c, it.Reason).FontSize(11).TextColor(p.OnSurfaceVariant).Grow(1)
							} else {
								ui.Text(c, it.NormalizedURL).FontSize(11).TextColor(p.OnSurfaceVariant).Grow(1).MaxLines(1).TooltipTruncated()
							}
							if (it.SourceKind == batch.SourceCloudShare || it.Status == batch.StatusNeedsCode) &&
								it.Status != batch.StatusDuplicateSkipped && it.Status != batch.StatusInvalid {
								if it.ExtractCode != "" {
									DesktopPillColors(c, "提取码: "+it.ExtractCode, p.PrimaryContainer, p.OnPrimaryContainer)
								}
								draft := a.batchCodeDrafts[it.ID]
								if ui.TextInput(c.Key("bcode-"+it.ID), &draft).Placeholder("提取码").Width(96).Changed() {
									a.batchCodeDrafts[it.ID] = draft
									if strings.TrimSpace(draft) != "" {
										plan.Items[itemIdx].ExtractCode = strings.TrimSpace(draft)
									}
								}
								if OutlinedBtn(c.Key("bsync-"+it.ID), p, "同步同组").Padding(3, 8).Disabled(a.batchSubmitting).Clicked() {
									code := strings.TrimSpace(a.batchCodeDrafts[it.ID])
									if code == "" {
										code = strings.TrimSpace(it.ExtractCode)
									}
									if code == "" {
										code = strings.TrimSpace(a.batchCodeInput)
									}
									if code == "" {
										a.setToastLocked("请先输入提取码")
									} else {
										batch.ApplyExtractCodeToGroup(plan, it.ShareGroupKey, code)
										for j := range plan.Items {
											if plan.Items[j].ShareGroupKey == it.ShareGroupKey {
												a.batchCodeDrafts[plan.Items[j].ID] = code
											}
										}
										a.refreshBatchSpaceLocked()
										a.setToastLocked("已同步同组提取码")
									}
								}
							}
						})
					})
				}
				if visible == 0 {
					ui.Text(c, "当前分类下没有匹配项目").FontSize(12).TextColor(p.OnSurfaceVariant)
				}
			})
		})

		HDivider(c, p)

		// 5. 底部操作栏
		selCount := batchSelectedReadyCount(plan)
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "已选 %d / 共 %d 项", selCount, len(plan.Items)).FontSize(12).TextColor(p.OnSurfaceVariant).Grow(1)
			if OutlinedBtn(c.Key("bcancel"), p, "取消").Disabled(a.batchSubmitting).Clicked() {
				a.activeBatchPlan = nil
			}
			label := fmt.Sprintf("开始批量下载 (%d 项)", selCount)
			if a.batchSubmitting {
				label = "正在提交…"
			}
			if PrimaryBtn(c.Key("bstart"), p, label).Disabled(selCount == 0 || a.batchSubmitting).Clicked() {
				a.submitBatchPlanLocked()
			}
		})
	})
}

func (a *App) renderBatchReportModal(c *ui.Context, p Palette) {
	rep := a.batchLastReport
	if rep == nil {
		return
	}
	a.renderModalShell(c, p, "batch-report", 720, "批次报告", func() {
		a.showBatchReport = false
	}, func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			DesktopPillColors(c, fmt.Sprintf("成功 %d", rep.SucceededCount), p.PrimaryContainer, p.OnPrimaryContainer)
			if rep.FailedCount > 0 {
				DesktopPillColors(c, fmt.Sprintf("失败 %d", rep.FailedCount), p.ErrorContainer, p.OnErrorContainer)
			}
			if rep.SkippedCount > 0 {
				DesktopPillColors(c, fmt.Sprintf("重复已跳过 %d", rep.SkippedCount), p.SecondaryContainer, p.OnSecondaryContainer)
			}
			ui.Box(c).Grow(1)
			ui.Textf(c, "耗时 %d ms", rep.ElapsedMs).FontSize(11).TextColor(p.OnSurfaceVariant)
		})

		HDivider(c, p)

		for i, o := range rep.Outcomes {
			ui.Row(c.Key(fmt.Sprintf("brep-%d", i))).FillWidth().Padding(8, 10).Radius(9).Background(p.SurfaceContainerLow).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				DesktopPill(c, p, o.ProviderLabel)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, o.FileName).FontSize(13).Bold().TextColor(p.OnSurface).MaxLines(1).TooltipTruncated()
					if o.ErrorMessage != "" {
						ui.Text(c, o.ErrorMessage).FontSize(11).TextColor(p.OnSurfaceVariant).MaxLines(1).TooltipTruncated()
					}
				})
				switch {
				case o.SkippedDuplicate:
					DesktopPillColors(c, "重复已跳过", p.SecondaryContainer, p.OnSecondaryContainer)
				case o.Succeeded:
					DesktopPillColors(c, "已提交", p.PrimaryContainer, p.OnPrimaryContainer)
				default:
					DesktopPillColors(c, "失败", p.ErrorContainer, p.OnErrorContainer)
				}
			})
		}

		HDivider(c, p)
		ui.Row(c).FillWidth().Gap(10).Justify(ui.End).Children(func() {
			if rep.FailedCount > 0 {
				if TonalButton(c.Key("brep-retry"), p, fmt.Sprintf("重试失败项 (%d)", rep.FailedCount)).Clicked() {
					a.retryFailedBatchItemsLocked()
				}
			}
			if PrimaryBtn(c.Key("brep-done"), p, "完成").Clicked() {
				a.showBatchReport = false
			}
		})
	})
}
