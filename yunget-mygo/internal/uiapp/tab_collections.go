package uiapp

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/collection"
	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

var deskList = navIcon(`<line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><circle cx="4" cy="6" r="1"/><circle cx="4" cy="12" r="1"/><circle cx="4" cy="18" r="1"/>`)

func collectionTemplateLabel(tpl string) string {
	for _, t := range collection.BuiltinTemplates() {
		if t.Template == tpl {
			return t.Name
		}
	}
	return "自定义"
}

func collectionStateBadge(p Palette, st collection.ItemLocalState) (string, ui.Color, ui.Color) {
	switch st {
	case collection.StateSaved:
		return "已保存", p.TertiaryContainer, p.OnTertiaryContainer
	case collection.StateMoved:
		return "已移动", p.PrimaryContainer, p.OnPrimaryContainer
	case collection.StateInaccessible:
		return "不可访问", p.ErrorContainer, p.OnErrorContainer
	default:
		return "缺失", p.SurfaceContainerHighest, p.OnSurfaceVariant
	}
}

func (a *App) ensureCollectionsStoreLocked() {
	if a.collections != nil || a.store == nil {
		return
	}
	st, _ := collection.OpenStore(a.store.DataDir())
	a.collections = st
}

func (a *App) collectionAuthorizedDirsLocked(col *collection.Collection) []string {
	seen := map[string]bool{}
	var dirs []string
	add := func(d string) {
		clean := strings.TrimSpace(d)
		if clean == "" {
			return
		}
		clean = filepath.Clean(clean)
		low := strings.ToLower(clean)
		if seen[low] {
			return
		}
		seen[low] = true
		dirs = append(dirs, clean)
	}
	if col != nil {
		add(col.TargetDir)
	}
	if a.store != nil {
		add(a.store.Settings().DownloadDir)
	}
	return dirs
}

func (a *App) createCollectionFromTemplateLocked(templateKey, customName, targetDir string) (*collection.Collection, error) {
	a.ensureCollectionsStoreLocked()
	if a.collections == nil {
		return nil, fmt.Errorf("清单存储未初始化")
	}
	var chosen collection.Collection
	found := false
	for _, t := range collection.BuiltinTemplates() {
		if t.Template == templateKey {
			chosen = t
			found = true
			break
		}
	}
	if !found {
		chosen = collection.BuiltinTemplates()[0]
	}
	name := strings.TrimSpace(customName)
	if name == "" {
		name = chosen.Name
	}
	dir := strings.TrimSpace(targetDir)
	if dir == "" && a.store != nil {
		dir = filepath.Join(a.store.Settings().DownloadDir, name)
	}
	col := &collection.Collection{
		SchemaVersion: 1,
		ID:            fmt.Sprintf("col_%d", time.Now().UnixNano()),
		Name:          name,
		Template:      chosen.Template,
		TargetDir:     dir,
		OrganizeRule:  chosen.OrganizeRule,
		WatchPolicy:   chosen.WatchPolicy,
		Items:         []collection.CollectionItem{},
	}
	if err := a.collections.Upsert(col); err != nil {
		return nil, err
	}
	a.selectedCollectionID = col.ID
	a.colNewNameInput = ""
	a.colCheckPlan = nil
	a.colOrganizePreview = nil
	a.colLastUndo = nil
	a.colDuplicates = nil
	a.colOrganizeMode = col.OrganizeRule.Mode
	if a.colOrganizeMode == "" {
		a.colOrganizeMode = collection.OrganizeKeepOriginal
	}
	a.colOrganizePrefix = col.OrganizeRule.Prefix
	a.colStatusText = "已创建清单：" + col.Name
	a.setToastLocked(a.colStatusText)
	return col, nil
}

func (a *App) runCollectionCheckLocked(colID string) (*collection.CheckAndCompletePlan, error) {
	a.ensureCollectionsStoreLocked()
	if a.collections == nil {
		return nil, fmt.Errorf("清单存储未初始化")
	}
	col, ok := a.collections.Get(colID)
	if !ok {
		return nil, fmt.Errorf("清单不存在")
	}
	dirs := a.collectionAuthorizedDirsLocked(col)
	idx := collection.BuildLocalIndex(dirs)
	plan := collection.PlanCheckAndComplete(col, idx, nil)
	if err := a.collections.Upsert(col); err != nil {
		return plan, err
	}
	a.colCheckPlan = plan
	a.colStatusText = fmt.Sprintf("检查完成：可复用 %d，需下载 %d，需确认 %d", len(plan.Reusable), len(plan.ToDownload), len(plan.NeedsConfirmation))
	a.setToastLocked(a.colStatusText)
	return plan, nil
}

func (a *App) completeMissingCollectionItemsLocked(colID string) int {
	plan := a.colCheckPlan
	if plan == nil {
		var err error
		plan, err = a.runCollectionCheckLocked(colID)
		if err != nil {
			a.colStatusText = "检查失败：" + err.Error()
			return 0
		}
	}
	enqueued := 0
	for _, it := range plan.ToDownload {
		if strings.TrimSpace(it.SourceURL) == "" {
			continue
		}
		plat := strings.TrimSpace(it.ProviderID)
		if plat == "" {
			plat = "direct"
		}
		a.enqueueItemWithSHALocked(parser.ResolvedItem{
			ID:       it.RemoteFileID,
			Name:     it.FileName,
			URL:      it.SourceURL,
			Size:     it.ExpectedSize,
			Platform: plat,
		}, it.ExpectedSHA256)
		enqueued++
	}
	if enqueued > 0 {
		a.colStatusText = fmt.Sprintf("已将 %d 个缺失项加入下载队列", enqueued)
		a.setToastLocked(a.colStatusText)
		a.currentTab = TabDownload
		a.dlFilter = DlFilterAll
	} else {
		a.colStatusText = "没有可加入下载队列的缺失项"
		a.setToastLocked(a.colStatusText)
	}
	return enqueued
}

func (a *App) previewCollectionOrganizeLocked(colID string) (*collection.OrganizePreview, error) {
	a.ensureCollectionsStoreLocked()
	col, ok := a.collections.Get(colID)
	if !ok {
		return nil, fmt.Errorf("清单不存在")
	}
	mode := a.colOrganizeMode
	if mode == "" {
		mode = collection.OrganizeKeepOriginal
	}
	rule := collection.OrganizeRule{
		Mode:   mode,
		Prefix: strings.TrimSpace(a.colOrganizePrefix),
	}
	col.OrganizeRule = rule
	_ = a.collections.Upsert(col)
	preview := collection.PlanOrganizeAuthorized(col.TargetDir, a.collectionAuthorizedDirsLocked(col), col.Items, rule)
	a.colOrganizePreview = preview
	a.colStatusText = fmt.Sprintf("整理预览：%d 项待移动，%d 项冲突", len(preview.Moves), len(preview.Conflicts))
	a.setToastLocked(a.colStatusText)
	return preview, nil
}

func (a *App) executeCollectionOrganizeLocked(colID string) error {
	a.ensureCollectionsStoreLocked()
	if a.colOrganizePreview == nil {
		return fmt.Errorf("请先生成整理预览")
	}
	journal, err := collection.ExecuteOrganize(a.colOrganizePreview)
	if err != nil {
		a.colStatusText = "整理失败：" + err.Error()
		a.setToastLocked(a.colStatusText)
		return err
	}
	a.colLastUndo = journal
	if col, ok := a.collections.Get(colID); ok {
		byID := map[string]string{}
		for _, m := range journal.Completed {
			byID[m.ItemID] = m.ToPath
		}
		for i := range col.Items {
			if newPath, moved := byID[col.Items[i].ID]; moved {
				col.Items[i].LocalPath = newPath
				col.Items[i].LocalState = collection.StateSaved
			}
		}
		_ = a.collections.Upsert(col)
	}
	a.colOrganizePreview = nil
	a.colStatusText = fmt.Sprintf("已完成整理，移动 %d 个文件（可撤销）", len(journal.Completed))
	a.setToastLocked(a.colStatusText)
	return nil
}

func (a *App) undoCollectionOrganizeLocked(colID string) error {
	a.ensureCollectionsStoreLocked()
	if a.colLastUndo == nil {
		return fmt.Errorf("暂无可撤销的整理记录")
	}
	journal := a.colLastUndo
	if err := collection.UndoOrganize(journal); err != nil {
		a.colStatusText = "撤销整理失败：" + err.Error()
		a.setToastLocked(a.colStatusText)
		return err
	}
	if col, ok := a.collections.Get(colID); ok {
		byID := map[string]string{}
		for _, m := range journal.Completed {
			byID[m.ItemID] = m.FromPath
		}
		for i := range col.Items {
			if oldPath, restored := byID[col.Items[i].ID]; restored {
				col.Items[i].LocalPath = oldPath
			}
		}
		_ = a.collections.Upsert(col)
	}
	a.colLastUndo = nil
	a.colStatusText = fmt.Sprintf("已撤销上次整理，恢复 %d 个文件路径", len(journal.Completed))
	a.setToastLocked(a.colStatusText)
	return nil
}

func (a *App) findCollectionDuplicatesLocked(colID string) [][]string {
	a.ensureCollectionsStoreLocked()
	col, ok := a.collections.Get(colID)
	if !ok {
		return nil
	}
	var dirs []string
	if strings.TrimSpace(col.TargetDir) != "" {
		dirs = []string{filepath.Clean(col.TargetDir)}
	} else {
		dirs = a.collectionAuthorizedDirsLocked(col)
	}
	idx := collection.BuildLocalIndex(dirs)
	groups := collection.FindDuplicates(idx)
	a.colDuplicates = groups
	if len(groups) == 0 {
		a.colStatusText = "未发现重复副本"
	} else {
		a.colStatusText = fmt.Sprintf("发现 %d 组重复副本", len(groups))
	}
	a.setToastLocked(a.colStatusText)
	return groups
}

func (a *App) importCollectionManifestBytesLocked(raw []byte) (*collection.Collection, int, error) {
	a.ensureCollectionsStoreLocked()
	if a.collections == nil {
		return nil, 0, fmt.Errorf("清单存储未初始化")
	}
	col, added, err := a.collections.ImportManifestJSON(raw)
	if err != nil {
		a.colStatusText = "导入清单失败：" + err.Error()
		a.setToastLocked(a.colStatusText)
		return nil, 0, err
	}
	a.selectedCollectionID = col.ID
	a.colCheckPlan = nil
	a.colOrganizePreview = nil
	a.colDuplicates = nil
	a.colStatusText = fmt.Sprintf("已导入清单「%s」（新增 %d 项）", col.Name, added)
	a.setToastLocked(a.colStatusText)
	return col, added, nil
}

func (a *App) exportCollectionManifestBytesLocked(colID string) ([]byte, error) {
	a.ensureCollectionsStoreLocked()
	col, ok := a.collections.Get(colID)
	if !ok {
		return nil, fmt.Errorf("清单不存在")
	}
	return collection.ExportManifestJSON(col, true)
}

func (a *App) renderCollectionsTab(c *ui.Context, p Palette, cfg store.Settings) {
	a.ensureCollectionsStoreLocked()
	var list []*collection.Collection
	if a.collections != nil {
		list = a.collections.List()
	}
	if a.colNewTemplate == "" {
		a.colNewTemplate = "course"
	}
	if a.colOrganizeMode == "" {
		a.colOrganizeMode = collection.OrganizeKeepOriginal
	}

	var selected *collection.Collection
	if a.selectedCollectionID != "" && a.collections != nil {
		if col, ok := a.collections.Get(a.selectedCollectionID); ok {
			selected = col
		}
	}
	if selected == nil && len(list) > 0 {
		selected = list[0]
		a.selectedCollectionID = selected.ID
		a.colOrganizeMode = selected.OrganizeRule.Mode
		if a.colOrganizeMode == "" {
			a.colOrganizeMode = collection.OrganizeKeepOriginal
		}
		a.colOrganizePrefix = selected.OrganizeRule.Prefix
	}

	vw, _ := c.Size()
	wide := vw >= 920

	ui.Column(c).Fill().Padding(24, 26, 0, 26).Gap(14).Children(func() {
		// 顶部标题与清单导入/导出按钮
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, "云取清单").FontSize(24).Bold().TextColor(p.OnSurface).Grow(1)
			if OutlinedBtn(c.Key("col-import-btn"), p, "导入清单").Clicked() {
				go func() {
					paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
						Parent: a.win,
						Title:  "导入云取清单 JSON",
					})
					if err != nil || len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
						return
					}
					raw, rerr := os.ReadFile(paths[0])
					a.mu.Lock()
					if rerr != nil {
						a.colStatusText = "读取清单失败：" + rerr.Error()
					} else {
						_, _, _ = a.importCollectionManifestBytesLocked(raw)
					}
					a.mu.Unlock()
					a.invalidate()
				}()
			}
			if selected != nil {
				selID := selected.ID
				selName := selected.Name
				if OutlinedBtn(c.Key("col-export-btn"), p, "导出清单").Clicked() {
					raw, err := a.exportCollectionManifestBytesLocked(selID)
					if err != nil {
						a.colStatusText = "导出清单失败：" + err.Error()
					} else {
						outName := safeModpackFileName(selName) + ".yunget-collection.json"
						outPath := filepath.Join(cfg.DownloadDir, outName)
						_ = os.MkdirAll(cfg.DownloadDir, 0o755)
						if werr := os.WriteFile(outPath, raw, 0o644); werr != nil {
							a.colStatusText = "写入清单失败：" + werr.Error()
						} else {
							a.colStatusText = "已导出清单（已移除敏感参数）：" + outPath
						}
						a.setToastLocked(a.colStatusText)
					}
				}
			}
		})

		if a.colStatusText != "" {
			ui.Row(c).FillWidth().Padding(8, 12).Radius(8).Background(p.PrimaryContainer).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.colStatusText).FontSize(12).TextColor(p.OnPrimaryContainer).Grow(1)
			})
		}

		renderListPane := func() {
			// 新建清单模板条
			CardSurface(c, p, 14, func() {
				ui.Text(c, "新建清单").FontSize(14).Bold().TextColor(p.OnSurface)
				ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
					for _, tpl := range collection.BuiltinTemplates() {
						t := tpl
						if FilterChip(c.Key("col-tpl-"+t.Template), p, t.Name, a.colNewTemplate == t.Template).Clicked() {
							a.colNewTemplate = t.Template
						}
					}
				})
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c.Key("col-new-name"), &a.colNewNameInput).Placeholder("清单名称（留空使用模板名）").Grow(1)
					if PrimaryBtn(c.Key("col-create-btn"), p, "创建").Padding(7, 14).Clicked() {
						if _, err := a.createCollectionFromTemplateLocked(a.colNewTemplate, a.colNewNameInput, ""); err != nil {
							a.colStatusText = "创建失败：" + err.Error()
						}
					}
				})
			})

			// 清单列表
			if len(list) == 0 {
				DesktopEmptyCard(c, p, "暂无云取清单", "可从上方模板新建或导入清单 JSON。", "", nil)
				return
			}
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				for _, item := range list {
					col := item
					stats := col.Stats()
					collected := stats.Saved + stats.Moved
					ratio := 0.0
					if stats.Total > 0 {
						ratio = float64(collected) / float64(stats.Total)
					}
					isSel := selected != nil && selected.ID == col.ID
					cardBg := p.SurfaceContainer
					if isSel {
						cardBg = p.PrimaryContainer
					}
					btn := ui.ButtonBase(c.Key("col-item-"+col.ID)).FillWidth().Padding(12).Radius(10).Background(cardBg).HoverBackground(p.SurfaceContainerHigh)
					if isSel {
						btn.Border(1.5, p.Primary)
					}
					if btn.Children(func() {
						ui.Column(c).FillWidth().Gap(6).Children(func() {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, col.Name).FontSize(14).Bold().TextColor(p.OnSurface).Grow(1)
								DesktopPillColors(c, fmt.Sprintf("已收齐 %d/%d", collected, stats.Total), p.Surface, p.OnSurface)
							})
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, collectionTemplateLabel(col.Template)).FontSize(11).TextColor(p.OnSurfaceVariant)
								if col.WatchPolicy.Enabled {
									DesktopPillColors(c, "定期追更", p.TertiaryContainer, p.OnTertiaryContainer)
								}
							})
							YunUIProgressBar(c, p, ratio, p.Primary, 5)
						})
					}).Clicked() {
						a.selectedCollectionID = col.ID
						a.colCheckPlan = nil
						a.colOrganizePreview = nil
						a.colLastUndo = nil
						a.colDuplicates = nil
						a.colOrganizeMode = col.OrganizeRule.Mode
						if a.colOrganizeMode == "" {
							a.colOrganizeMode = collection.OrganizeKeepOriginal
						}
						a.colOrganizePrefix = col.OrganizeRule.Prefix
					}
				}
			})
		}

		renderDetailPane := func() {
			if selected == nil {
				DesktopEmptyCard(c, p, "请选择一个清单", "在左侧创建或选中清单后，可检查并补齐、预览整理与配置定期追更。", "", nil)
				return
			}
			col := selected
			stats := col.Stats()
			collected := stats.Saved + stats.Moved

			ui.Column(c).FillWidth().Gap(14).Padding(0, 0, 28, 0).Children(func() {
				// 清单头与主操作栏
				hdrBox := ui.Column(c.Key("col-hdr-"+col.ID)).FillWidth().Padding(16).Gap(12).Radius(14).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant)
				a.highlightSettingBorder(hdrBox, p, "collections", "collection_check_btn").Children(func() {
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, col.Name).FontSize(18).Bold().TextColor(p.OnSurface)
								DesktopPillColors(c, fmt.Sprintf("已收齐 %d/%d", collected, stats.Total), p.PrimaryContainer, p.OnPrimaryContainer)
							})
							ui.Text(c, "目标目录："+col.TargetDir).FontSize(12).TextColor(p.OnSurfaceVariant)
						})
						if a.confirmDeleteCollectionID == col.ID {
							if DangerBtn(c.Key("col-del-ok-"+col.ID), p, "确认删除").Padding(6, 12).Clicked() {
								_ = a.collections.Delete(col.ID)
								a.confirmDeleteCollectionID = ""
								a.selectedCollectionID = ""
								a.colCheckPlan = nil
								a.colOrganizePreview = nil
								a.colLastUndo = nil
								a.colDuplicates = nil
								a.colStatusText = "已删除清单：" + col.Name
								a.setToastLocked(a.colStatusText)
								return
							}
							if OutlinedBtn(c.Key("col-del-cancel-"+col.ID), p, "取消").Padding(6, 10).Clicked() {
								a.confirmDeleteCollectionID = ""
							}
						} else if DangerBtn(c.Key("col-del-"+col.ID), p, "删除清单").Padding(6, 12).Clicked() {
							a.confirmDeleteCollectionID = col.ID
						}
					})
					ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
						if PrimaryBtn(c.Key("col-check-btn"), p, "检查并补齐").Clicked() {
							_, _ = a.runCollectionCheckLocked(col.ID)
						}
						if OutlinedBtn(c.Key("col-dup-btn"), p, "重复副本检查").Clicked() {
							_ = a.findCollectionDuplicatesLocked(col.ID)
						}
					})
				})

				// 检查并补齐结果（可复用 / 需下载 / 需确认）
				if a.colCheckPlan != nil {
					plan := a.colCheckPlan
					CardSurface(c, p, 16, func() {
						ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
							ui.Text(c, "检查结果").FontSize(15).Bold().TextColor(p.OnSurface).Grow(1)
							if len(plan.ToDownload) > 0 {
								if PrimaryBtn(c.Key("col-complete-missing"), p, fmt.Sprintf("补齐缺失项 (%d)", len(plan.ToDownload))).Padding(6, 14).Clicked() {
									_ = a.completeMissingCollectionItemsLocked(col.ID)
								}
							}
						})
						ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
							statCard := func(label string, count int, bg, fg ui.Color) {
								ui.Column(c).Grow(1).MinWidth(110).Padding(12).Radius(10).Background(bg).Gap(2).Children(func() {
									ui.Text(c, label).FontSize(12).TextColor(fg)
									ui.Textf(c, "%d", count).FontSize(20).Bold().TextColor(fg)
								})
							}
							statCard("可复用", len(plan.Reusable), p.TertiaryContainer, p.OnTertiaryContainer)
							statCard("需下载", len(plan.ToDownload), p.PrimaryContainer, p.OnPrimaryContainer)
							statCard("需确认", len(plan.NeedsConfirmation), p.ErrorContainer, p.OnErrorContainer)
						})
						if len(plan.NeedsConfirmation) > 0 {
							HDivider(c, p)
							ui.Text(c, "需确认项").FontSize(13).Bold().TextColor(p.OnSurface)
							for i, cf := range plan.NeedsConfirmation {
								ui.Row(c.Key(fmt.Sprintf("col-cf-%d", i))).FillWidth().Gap(8).Padding(6, 10).Radius(8).Background(p.ErrorContainer).AlignItems(ui.Center).Children(func() {
									ui.Text(c, cf.Item.FileName).FontSize(12).Bold().TextColor(p.OnErrorContainer)
									ui.Text(c, cf.Reason).FontSize(12).TextColor(p.OnErrorContainer).Grow(1)
								})
							}
						}
					})
				}

				// 整理预览与撤销
				CardSurface(c, p, 16, func() {
					ui.Text(c, "文件整理与撤销").FontSize(15).Bold().TextColor(p.OnSurface)
					SegmentedControl(c, p, []SegmentOption{
						{Key: "org-keep", Label: "保留原目录", Selected: a.colOrganizeMode == collection.OrganizeKeepOriginal, OnSelect: func() { a.colOrganizeMode = collection.OrganizeKeepOriginal }},
						{Key: "org-type", Label: "按类型", Selected: a.colOrganizeMode == collection.OrganizeByType, OnSelect: func() { a.colOrganizeMode = collection.OrganizeByType }},
						{Key: "org-date", Label: "按日期", Selected: a.colOrganizeMode == collection.OrganizeByDate, OnSelect: func() { a.colOrganizeMode = collection.OrganizeByDate }},
						{Key: "org-src", Label: "按来源", Selected: a.colOrganizeMode == collection.OrganizeBySource, OnSelect: func() { a.colOrganizeMode = collection.OrganizeBySource }},
					})
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
						ui.TextInput(c.Key("col-org-prefix"), &a.colOrganizePrefix).Placeholder("文件名前缀（可选）").Width(200)
						if TonalButton(c.Key("col-org-preview"), p, "整理预览").Clicked() {
							_, _ = a.previewCollectionOrganizeLocked(col.ID)
						}
						canExec := a.colOrganizePreview != nil && len(a.colOrganizePreview.Moves) > 0 && len(a.colOrganizePreview.Conflicts) == 0
						if PrimaryBtn(c.Key("col-org-exec"), p, "执行整理").Disabled(!canExec).Clicked() {
							_ = a.executeCollectionOrganizeLocked(col.ID)
						}
						if OutlinedBtn(c.Key("col-org-undo"), p, "撤销上次整理").Disabled(a.colLastUndo == nil).Clicked() {
							_ = a.undoCollectionOrganizeLocked(col.ID)
						}
					})
					if a.colOrganizePreview != nil {
						prev := a.colOrganizePreview
						if len(prev.Conflicts) > 0 {
							ui.Column(c).FillWidth().Padding(8, 10).Radius(8).Background(p.ErrorContainer).Gap(4).Children(func() {
								ui.Textf(c, "存在 %d 项命名冲突，已阻止执行：", len(prev.Conflicts)).FontSize(12).Bold().TextColor(p.OnErrorContainer)
								for _, cf := range prev.Conflicts {
									ui.Text(c, cf).FontSize(11).TextColor(p.OnErrorContainer)
								}
							})
						}
						if len(prev.Moves) == 0 {
							ui.Text(c, "当前目录无需移动任何文件").FontSize(12).TextColor(p.OnSurfaceVariant)
						} else {
							limit := len(prev.Moves)
							if limit > 8 {
								limit = 8
							}
							for i, m := range prev.Moves[:limit] {
								ui.Row(c.Key(fmt.Sprintf("col-mv-%d", i))).FillWidth().Gap(8).Padding(6, 10).Radius(8).Background(p.SurfaceContainer).AlignItems(ui.Center).Children(func() {
									ui.Text(c, filepath.Base(m.FromPath)+" → "+m.ToPath).FontSize(11.5).TextColor(p.OnSurface).Grow(1)
									if m.Conflict != "" {
										DesktopPillColors(c, "冲突", p.ErrorContainer, p.OnErrorContainer)
									}
								})
							}
							if len(prev.Moves) > limit {
								ui.Textf(c, "其余 %d 项已折叠", len(prev.Moves)-limit).FontSize(11).TextColor(p.OnSurfaceVariant)
							}
						}
					}
				})

				// 重复副本结果
				if len(a.colDuplicates) > 0 {
					CardSurface(c, p, 16, func() {
						ui.Textf(c, "重复副本（%d 组）", len(a.colDuplicates)).FontSize(15).Bold().TextColor(p.OnSurface)
						for gi, group := range a.colDuplicates {
							ui.Column(c.Key(fmt.Sprintf("col-dup-%d", gi))).FillWidth().Padding(8, 10).Radius(8).Background(p.SurfaceContainer).Gap(3).Children(func() {
								ui.Textf(c, "第 %d 组（%d 个完全一致的文件）", gi+1, len(group)).FontSize(12).Bold().TextColor(p.OnSurface)
								for _, fp := range group {
									ui.Text(c, fp).FontSize(11).TextColor(p.OnSurfaceVariant)
								}
							})
						}
					})
				}

				// 定期追更策略
				CardSurface(c, p, 16, func() {
					ui.Text(c, "定期追更").FontSize(15).Bold().TextColor(p.OnSurface)
					policy := col.WatchPolicy
					dirty := false
					if ToggleRow(c, p, "col-watch-en-"+col.ID, "开启定期追更", "", &policy.Enabled) {
						dirty = true
					}
					if policy.Enabled {
						if policy.IntervalMinutes <= 0 {
							policy.IntervalMinutes = 360
						}
						SegmentedControl(c, p, []SegmentOption{
							{Key: "cw-60", Label: "每小时", Selected: policy.IntervalMinutes == 60, OnSelect: func() {
								policy.IntervalMinutes = 60
								col.WatchPolicy = policy
								_ = a.collections.Upsert(col)
							}},
							{Key: "cw-360", Label: "每 6 小时", Selected: policy.IntervalMinutes == 360, OnSelect: func() {
								policy.IntervalMinutes = 360
								col.WatchPolicy = policy
								_ = a.collections.Upsert(col)
							}},
							{Key: "cw-1440", Label: "每天", Selected: policy.IntervalMinutes == 1440, OnSelect: func() {
								policy.IntervalMinutes = 1440
								col.WatchPolicy = policy
								_ = a.collections.Upsert(col)
							}},
						})
						if runtime.GOOS != "windows" {
							if ToggleRow(c, p, "col-watch-wifi-"+col.ID, "仅在 Wi-Fi 下追更", "", &policy.WifiOnly) {
								dirty = true
							}
							if ToggleRow(c, p, "col-watch-chg-"+col.ID, "仅在充电时追更", "", &policy.ChargingOnly) {
								dirty = true
							}
						}
					}
					if dirty {
						col.WatchPolicy = policy
						if err := a.collections.Upsert(col); err == nil {
							a.colStatusText = "已更新定期追更设置"
						}
					}
				})

				// 清单项明细
				CardSurface(c, p, 16, func() {
					ui.Textf(c, "清单条目（%d）", len(col.Items)).FontSize(15).Bold().TextColor(p.OnSurface)
					if len(col.Items) == 0 {
						ui.Text(c, "暂无条目，可导入清单 JSON 或在批量下载中加入。").FontSize(12).TextColor(p.OnSurfaceVariant)
						return
					}
					for i, it := range col.Items {
						badgeText, bg, fg := collectionStateBadge(p, it.LocalState)
						ui.Row(c.Key(fmt.Sprintf("col-it-%d-%s", i, it.ID))).FillWidth().Padding(8, 10).Radius(8).Background(p.SurfaceContainer).Gap(10).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								ui.Text(c, it.FileName).FontSize(13).Bold().TextColor(p.OnSurface)
								meta := FormatBytes(it.ExpectedSize)
								if it.LocalPath != "" {
									meta += " · " + it.LocalPath
								}
								ui.Text(c, meta).FontSize(11).TextColor(p.OnSurfaceVariant)
								if it.LastError != "" {
									ui.Text(c, it.LastError).FontSize(11).TextColor(p.Error)
								}
							})
							DesktopPillColors(c, badgeText, bg, fg)
						})
					}
				})
			})
		}

		if wide {
			ui.Row(c).FillWidth().Grow(1).Gap(18).AlignItems(ui.Start).Children(func() {
				ui.Scroll(c.Key("col-list-scroll")).Width(300).Shrink(0).FillHeight().Children(func() {
					ui.Column(c).FillWidth().Gap(12).Padding(0, 0, 28, 0).Children(renderListPane)
				})
				ui.Scroll(c.Key("col-detail-scroll")).Grow(1).FillHeight().Children(renderDetailPane)
			})
		} else {
			ui.Scroll(c.Key("col-narrow-scroll")).FillWidth().Grow(1).Children(func() {
				ui.Column(c).FillWidth().Gap(14).Children(func() {
					renderListPane()
					renderDetailPane()
				})
			})
		}
	})
}
