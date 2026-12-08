package uiapp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

// openRenameTaskLocked 打开已完成任务的本地文件重命名弹窗。
func (a *App) openRenameTaskLocked(rec store.DownloadRecord) {
	a.dlRenameTaskID = rec.ID
	a.dlRenameResolveItem = nil
	a.dlRenameInput = rec.FileName
	a.dlRenameErr = ""
}

// openPreDownloadRenameLocked 在解析列表点击「改名下载」时打开下载前重命名弹窗。
func (a *App) openPreDownloadRenameLocked(item parser.ResolvedItem) {
	cp := item
	a.dlRenameTaskID = ""
	a.dlRenameResolveItem = &cp
	a.dlRenameInput = item.Name
	a.dlRenameErr = ""
}

func (a *App) closeRenameModalLocked() {
	a.dlRenameTaskID = ""
	a.dlRenameResolveItem = nil
	a.dlRenameInput = ""
	a.dlRenameErr = ""
}

func (a *App) commitRenameLocked() {
	raw := strings.TrimSpace(a.dlRenameInput)
	if raw == "" {
		a.dlRenameErr = "文件名不能为空"
		return
	}
	if strings.ContainsAny(raw, `/\`) || raw == "." || raw == ".." {
		a.dlRenameErr = "文件名不能包含路径分隔符（/ 或 \\）"
		return
	}
	cleanName := sanitizeDownloadFileName(raw)
	if cleanName == "" {
		a.dlRenameErr = "文件名无效，请重新输入"
		return
	}

	// 模式一：下载前改名并加入队列
	if a.dlRenameResolveItem != nil {
		it := *a.dlRenameResolveItem
		it.Name = cleanName
		a.closeRenameModalLocked()
		a.resolveAndEnqueueLocked(it, true, nil)
		return
	}

	// 模式二：已完成任务原地重命名本地文件
	idx := a.findTaskIndexByIDLocked(a.dlRenameTaskID)
	if idx < 0 {
		a.closeRenameModalLocked()
		return
	}
	rec := a.tasks[idx]
	if rec.State != turbodl.StateCompleted {
		a.dlRenameErr = "仅支持对已完成的任务重命名本地文件"
		return
	}
	if cleanName == rec.FileName {
		a.closeRenameModalLocked()
		a.setToastLocked("文件名未变化")
		return
	}
	oldPath := strings.TrimSpace(rec.SavePath)
	if oldPath == "" {
		a.dlRenameErr = "缺少本地保存路径"
		return
	}
	if _, err := os.Stat(oldPath); err != nil {
		a.dlRenameErr = "本地文件不存在或已被移动：" + err.Error()
		return
	}
	newPath := filepath.Join(filepath.Dir(oldPath), cleanName)
	if !strings.EqualFold(oldPath, newPath) {
		if _, err := os.Stat(newPath); err == nil {
			a.dlRenameErr = "同目录已存在同名文件：" + cleanName
			return
		}
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		a.dlRenameErr = "重命名失败（请确认文件未被占用）：" + err.Error()
		return
	}
	a.tasks[idx].FileName = cleanName
	a.tasks[idx].SavePath = newPath
	a.saveTasksAsyncLocked()
	a.store.AddLog("INFO", "download", fmt.Sprintf("本地文件重命名：%s -> %s", rec.FileName, cleanName))
	a.closeRenameModalLocked()
	a.setToastLocked("已重命名为：" + cleanName)
}

func (a *App) renderRenameModal(c *ui.Context, p Palette) {
	isPreDownload := a.dlRenameResolveItem != nil
	title := "重命名本地文件"
	confirmLbl := "确认重命名"
	hint := "仅修改当前所在目录内的文件名，不会移动目录或影响其他文件。"
	var currentPath string
	if isPreDownload {
		title = "修改文件名并下载"
		confirmLbl = "改名并开始下载"
		hint = "下载前可自定义保存文件名（如无特殊需要请保留原有扩展名）。"
		currentPath = a.dlRenameResolveItem.Name
	} else if idx := a.findTaskIndexByIDLocked(a.dlRenameTaskID); idx >= 0 {
		currentPath = a.tasks[idx].SavePath
	} else {
		a.closeRenameModalLocked()
		return
	}

	a.renderModalShell(c, p, "rename-file", 520, title, func() { a.closeRenameModalLocked() }, func() {
		if currentPath != "" {
			lbl := "当前路径："
			if isPreDownload {
				lbl = "原始文件名："
			}
			ui.Text(c, lbl+currentPath).FontSize(11).TextColor(p.OnSurfaceVariant)
		}
		ui.Text(c, hint).FontSize(12).TextColor(p.OnSurfaceVariant)
		in := ui.TextInput(c.Key("rename-in"), &a.dlRenameInput).Placeholder("输入新的文件名（含扩展名）…").AutoFocus().FillWidth()
		if in.Submitted() {
			a.commitRenameLocked()
		}
		if a.dlRenameErr != "" {
			ui.Text(c, a.dlRenameErr).FontSize(12).TextColor(p.Error)
		}
		ui.Row(c).FillWidth().Justify(ui.End).Gap(10).Children(func() {
			if OutlinedBtn(c.Key("rename-cancel"), p, "取消").Clicked() {
				a.closeRenameModalLocked()
			}
			if PrimaryBtn(c.Key("rename-ok"), p, confirmLbl).Disabled(strings.TrimSpace(a.dlRenameInput) == "").Clicked() {
				a.commitRenameLocked()
			}
		})
	})
}

// openPartialRepairLocked 打开独立大文件半成品差量修补弹窗（GitHub #19）。
func (a *App) openPartialRepairLocked() {
	a.showPartialRepair = true
	a.repairTaskID = ""
	a.repairHeaders = nil
	a.repairErr = ""
	a.repairSummary = ""
}

// openPartialRepairForTaskLocked 从失败/暂停的下载任务预填本地半成品路径与直链打开修补弹窗。
func (a *App) openPartialRepairForTaskLocked(rec store.DownloadRecord) {
	a.showPartialRepair = true
	a.repairTaskID = rec.ID
	a.repairURL = rec.URL
	a.repairHeaders = rec.Headers
	a.repairErr = ""
	a.repairSummary = ""
	a.repairProgress = turbodl.RepairProgress{}

	// 优先定位存在的 .part 半成品文件，否则回退到 SavePath
	partPath := rec.SavePath + ".part"
	if info, err := os.Stat(partPath); err == nil && !info.IsDir() {
		a.repairLocalPath = partPath
	} else {
		a.repairLocalPath = rec.SavePath
	}
}

func (a *App) closePartialRepairLocked() {
	if a.repairBusy && a.repairCancel != nil {
		a.repairCancel()
		a.repairCancel = nil
	}
	a.showPartialRepair = false
}

func (a *App) startPartialRepairLocked() {
	if a.repairBusy {
		return
	}
	lp := strings.Trim(strings.TrimSpace(a.repairLocalPath), "\"'")
	u := strings.TrimSpace(a.repairURL)
	if lp == "" || u == "" {
		a.repairErr = "请同时选择本地半成品文件并填写对应的有效下载直链"
		return
	}
	cfg := a.store.Settings()
	ctx, cancel := context.WithCancel(context.Background())
	a.repairBusy = true
	a.repairCancel = cancel
	a.repairErr = ""
	a.repairSummary = ""
	a.repairProgress = turbodl.RepairProgress{Stage: "probing", Message: "正在连接远端并探测 Range 支持…"}
	taskID := a.repairTaskID
	headers := make(map[string]string, len(a.repairHeaders))
	for k, v := range a.repairHeaders {
		headers[k] = v
	}

	go func() {
		defer cancel()
		res, err := turbodl.RepairPartialFile(ctx, turbodl.RepairOptions{
			URL:       u,
			LocalPath: lp,
			Headers:   headers,
			ProxyURL:  cfg.ProxyURL,
			OnProgress: func(prog turbodl.RepairProgress) {
				a.mu.Lock()
				a.repairProgress = prog
				a.mu.Unlock()
				a.invalidate()
			},
		})
		a.mu.Lock()
		a.repairBusy = false
		a.repairCancel = nil
		if err != nil {
			if ctx.Err() != nil {
				a.repairErr = "已取消修补（已写入的本地进度已安全保留，可随时再次继续）"
			} else {
				a.repairErr = err.Error()
			}
			a.store.AddLog("WARN", "repair", fmt.Sprintf("半成品修补中止 [%s]: %v", filepath.Base(lp), err))
		} else {
			finalPath := lp
			// 若从失败任务的 .part 发起且目标文件尚未落盘，修补完成后自动转正并标记任务已完成
			if taskID != "" {
				if idx := a.findTaskIndexByIDLocked(taskID); idx >= 0 {
					rec := &a.tasks[idx]
					if strings.EqualFold(lp, rec.SavePath+".part") {
						if _, stErr := os.Stat(rec.SavePath); os.IsNotExist(stErr) {
							if os.Rename(lp, rec.SavePath) == nil {
								finalPath = rec.SavePath
								a.repairLocalPath = finalPath
								_ = os.Remove(rec.SavePath + ".part.tdmeta")
								_ = os.Remove(rec.SavePath + ".tdpart")
							}
						}
					}
					if strings.EqualFold(finalPath, rec.SavePath) {
						rec.State = turbodl.StateCompleted
						rec.TotalBytes = res.TotalBytes
						rec.Downloaded = uint64(res.TotalBytes)
						rec.ErrorMessage = ""
						a.saveTasksAsyncLocked()
					}
				}
			}
			if res.AlreadyComplete {
				a.repairSummary = fmt.Sprintf("校验通过：本地文件已是完整版本（%s），未重复下载任何字节。", FormatBytes(res.TotalBytes))
			} else if res.StrippedZeroTail > 0 {
				a.repairSummary = fmt.Sprintf(
					"修补完成：复用本地有效数据 %s（自动剔除末尾 %s 预分配空洞），仅补下 %s！",
					FormatBytes(res.ReusedBytes), FormatBytes(res.StrippedZeroTail), FormatBytes(res.RepairedBytes),
				)
			} else {
				a.repairSummary = fmt.Sprintf(
					"修补完成：复用本地 %s，仅补下缺失 %s（总计 %s）！",
					FormatBytes(res.ReusedBytes), FormatBytes(res.RepairedBytes), FormatBytes(res.TotalBytes),
				)
			}
			a.store.AddLog("INFO", "repair", fmt.Sprintf("半成品修补成功 [%s]: %s", filepath.Base(finalPath), a.repairSummary))
			a.setToastLocked("大文件半成品修补完成：" + filepath.Base(finalPath))
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) renderPartialRepairModal(c *ui.Context, p Palette) {
	a.renderModalShell(c, p, "partial-repair", 640, "大文件半成品差量修补", func() {
		if !a.repairBusy {
			a.showPartialRepair = false
		}
	}, func() {
		ui.Text(c, "已有下载中断的大文件（如 .part 或未下完的压缩包/镜像）时，自动比对头尾指纹、剔除末尾零洞并仅通过 HTTP Range 续传剩余缺失字节，无需从零重下。").FontSize(12).TextColor(p.OnSurfaceVariant)

		ui.Text(c, "1. 本地半成品文件").FontSize(12).Bold().TextColor(p.OnSurface)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c.Key("rep-local"), &a.repairLocalPath).Placeholder("选择或粘贴本地未下载完成的文件路径（支持 .part）…").Grow(1)
			if OutlinedBtn(c.Key("rep-pick"), p, "浏览文件…").Disabled(a.repairBusy).Clicked() {
				go func() {
					files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
						Parent: a.win,
						Title:  "选择需要续传修补的本地半成品文件",
					})
					if err == nil && len(files) > 0 && strings.TrimSpace(files[0]) != "" {
						a.mu.Lock()
						a.repairLocalPath = files[0]
						a.repairErr = ""
						a.mu.Unlock()
						a.invalidate()
					}
				}()
			}
		})

		ui.Text(c, "2. 对应的最新有效下载直链（需支持 Range）").FontSize(12).Bold().TextColor(p.OnSurface)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c.Key("rep-url"), &a.repairURL).Placeholder("粘贴该文件对应的有效 http(s) 直链（如网盘重新解析的新直链）…").Grow(1)
			if OutlinedBtn(c.Key("rep-paste"), p, "粘贴").Disabled(a.repairBusy).Clicked() {
				a.repairURL = strings.TrimSpace(mygo.Clipboard.ReadText())
			}
		})

		if a.repairBusy {
			prog := a.repairProgress
			var frac float64 = -1
			if prog.TotalBytes > 0 && prog.Stage == "downloading" {
				frac = float64(prog.ValidBaseBytes+prog.DownloadedBytes) / float64(prog.TotalBytes)
				if frac > 1 {
					frac = 1
				}
			}
			ui.Progress(c, frac).Label("大文件差量修补进度")
			statusLine := prog.Message
			if prog.Stage == "downloading" && prog.TotalBytes > 0 {
				cur := prog.ValidBaseBytes + prog.DownloadedBytes
				statusLine = fmt.Sprintf("总进度 %s / %s · 本次已补下 %s · %s",
					FormatBytes(cur), FormatBytes(prog.TotalBytes), FormatBytes(prog.DownloadedBytes), FormatSpeed(prog.SpeedBytesSec))
			}
			ui.Text(c, statusLine).FontSize(12).TextColor(p.Primary)
		}

		if a.repairSummary != "" {
			ui.Row(c).FillWidth().Padding(10, 12).Radius(10).Background(p.TertiaryContainer).Children(func() {
				ui.Text(c, a.repairSummary).FontSize(12).Bold().TextColor(p.OnTertiaryContainer)
			})
		}
		if a.repairErr != "" {
			ui.Text(c, a.repairErr).FontSize(12).TextColor(p.Error)
		}

		ui.Row(c).FillWidth().Justify(ui.End).Gap(10).Children(func() {
			if a.repairSummary != "" && strings.TrimSpace(a.repairLocalPath) != "" {
				if OutlinedBtn(c.Key("rep-reveal"), p, "定位文件").Clicked() {
					_ = platform.RevealInExplorer(a.repairLocalPath)
				}
			}
			if a.repairBusy {
				if DangerBtn(c.Key("rep-cancel"), p, "中止修补").Clicked() {
					if a.repairCancel != nil {
						a.repairCancel()
					}
				}
			} else {
				if OutlinedBtn(c.Key("rep-close"), p, "关闭").Clicked() {
					a.showPartialRepair = false
				}
				canStart := strings.TrimSpace(a.repairLocalPath) != "" && strings.TrimSpace(a.repairURL) != ""
				if PrimaryBtn(c.Key("rep-start"), p, "校验并修补缺失部分").Disabled(!canStart).Clicked() {
					a.startPartialRepairLocked()
				}
			}
		})
	})
}
