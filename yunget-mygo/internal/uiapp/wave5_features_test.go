package uiapp

import (
	"archive/zip"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/policy"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
	"github.com/jiayuxuan123/yunget-mygo/internal/updater"
)

func TestCategorySubdirForFile(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"demo.mp4", "视频"},
		{"movie.MKV", "视频"},
		{"song.flac", "音乐"},
		{"archive.zip", "压缩包"},
		{"bundle.7z", "压缩包"},
		{"report.pdf", "文档"},
		{"setup.exe", "安装包"},
		{"app.APK", "安装包"},
		{"photo.webp", "图片"},
		{"unknown.xyz", ""},
	}
	for _, tc := range cases {
		if got := CategorySubdirForFile(tc.name); got != tc.want {
			t.Fatalf("CategorySubdirForFile(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAutoCategorizeAndConflictOverwrite(t *testing.T) {
	a := newTestApp(t)
	defer func() {
		a.stopPollLoop()
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()

	stub := newStubUIEngine()
	a.mu.Lock()
	if a.engine != nil {
		_ = a.engine.Close()
	}
	a.engine = stub
	dlDir := t.TempDir()
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.DownloadDir = dlDir
		s.AutoCategorizeDownloads = true
		s.ConflictPolicy = store.ConflictOverwrite
	})

	// 预先放一个旧文件在分类目录下，验证 ConflictOverwrite 直接覆盖并清理旧文件
	videoDir := filepath.Join(dlDir, "视频")
	if err := os.MkdirAll(videoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	targetFile := filepath.Join(videoDir, "clip.mp4")
	if err := os.WriteFile(targetFile, []byte("old-content"), 0o644); err != nil {
		t.Fatal(err)
	}

	a.enqueueItemLocked(parser.ResolvedItem{
		Name:     "clip.mp4",
		URL:      "https://example.com/clip.mp4",
		Platform: "direct",
	})
	if len(a.tasks) != 1 {
		a.mu.Unlock()
		t.Fatalf("expected 1 task, got %d", len(a.tasks))
	}
	gotPath := a.tasks[0].SavePath
	a.mu.Unlock()

	wantPath, _ := filepath.Abs(targetFile)
	if gotPath != wantPath {
		t.Fatalf("SavePath = %q, want %q", gotPath, wantPath)
	}
	if _, err := os.Stat(targetFile); !os.IsNotExist(err) {
		t.Fatalf("expected existing file removed prior to overwrite, stat err=%v", err)
	}
}

func TestSafeExtractZipAndZipSlipProtection(t *testing.T) {
	tmp := t.TempDir()

	// 1. 合法压缩包
	goodZip := filepath.Join(tmp, "good.zip")
	f, err := os.Create(goodZip)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w1, _ := zw.Create("nested/hello.txt")
	_, _ = w1.Write([]byte("hello world"))
	_ = zw.Close()
	_ = f.Close()

	outGood := filepath.Join(tmp, "good")
	n, err := SafeExtractZip(goodZip, outGood)
	if err != nil || n != 1 {
		t.Fatalf("SafeExtractZip good failed: n=%d err=%v", n, err)
	}
	b, err := os.ReadFile(filepath.Join(outGood, "nested", "hello.txt"))
	if err != nil || string(b) != "hello world" {
		t.Fatalf("unexpected extracted content: %q err=%v", string(b), err)
	}

	// 2. ZipSlip 穿越攻击包
	badZip := filepath.Join(tmp, "evil.zip")
	ef, err := os.Create(badZip)
	if err != nil {
		t.Fatal(err)
	}
	ezw := zip.NewWriter(ef)
	ew, _ := ezw.Create("../../outside.txt")
	_, _ = ew.Write([]byte("pwn"))
	_ = ezw.Close()
	_ = ef.Close()

	outEvil := filepath.Join(tmp, "evil_out")
	if _, err := SafeExtractZip(badZip, outEvil); err == nil {
		t.Fatal("expected SafeExtractZip to reject ZipSlip traversal")
	}
	if _, err := os.Stat(filepath.Join(tmp, "outside.txt")); !os.IsNotExist(err) {
		t.Fatal("ZipSlip wrote outside target directory!")
	}
}

func TestComputeFileHashesAndMatching(t *testing.T) {
	tmp := t.TempDir()
	sample := filepath.Join(tmp, "payload.bin")
	data := []byte("yunget-wave5b-hash-verification-payload")
	if err := os.WriteFile(sample, data, 0o644); err != nil {
		t.Fatal(err)
	}

	m5, s1, s256, err := ComputeFileHashes(sample)
	if err != nil {
		t.Fatalf("ComputeFileHashes failed: %v", err)
	}
	wm5 := md5.Sum(data)
	ws1 := sha1.Sum(data)
	ws256 := sha256.Sum256(data)
	if m5 != hex.EncodeToString(wm5[:]) {
		t.Fatalf("MD5 mismatch: got %s", m5)
	}
	if s1 != hex.EncodeToString(ws1[:]) {
		t.Fatalf("SHA-1 mismatch: got %s", s1)
	}
	if s256 != hex.EncodeToString(ws256[:]) {
		t.Fatalf("SHA-256 mismatch: got %s", s256)
	}

	if got := matchHashAlgorithm(" "+strings.ToUpper(s256)+" ", m5, s1, s256); got != "SHA-256" {
		t.Fatalf("matchHashAlgorithm SHA-256 = %q", got)
	}
	if got := matchHashAlgorithm(m5, m5, s1, s256); got != "MD5" {
		t.Fatalf("matchHashAlgorithm MD5 = %q", got)
	}
	if got := matchHashAlgorithm("deadbeef", m5, s1, s256); got != "" {
		t.Fatalf("expected mismatch empty, got %q", got)
	}
}

func TestEvaluateScheduleAction(t *testing.T) {
	cfg := store.Settings{
		ScheduleEnabled:   true,
		ScheduleStartHour: 0,
		ScheduleEndHour:   7,
	}
	t0 := time.Date(2026, 12, 1, 0, 15, 0, 0, time.Local)
	act, ns, ne := EvaluateScheduleAction(t0, cfg, "", "")
	if act != "start" || ns == "" || ne != "" {
		t.Fatalf("expected start at 00:15, got act=%q ns=%q ne=%q", act, ns, ne)
	}
	// 同一小时内不重复触发
	act2, _, _ := EvaluateScheduleAction(t0.Add(5*time.Minute), cfg, ns, ne)
	if act2 != "" {
		t.Fatalf("expected no duplicate trigger in same hour, got %q", act2)
	}
	// 到达 07:00 触发暂停
	t7 := time.Date(2026, 12, 1, 7, 1, 0, 0, time.Local)
	act3, _, ne3 := EvaluateScheduleAction(t7, cfg, ns, ne)
	if act3 != "end" || ne3 == "" {
		t.Fatalf("expected end at 07:01, got act=%q ne=%q", act3, ne3)
	}
}

func TestTaskbarProgressQuickThrottleBatchAndModals(t *testing.T) {
	a := newTestApp(t)
	defer func() {
		a.stopPollLoop()
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()

	a.mu.Lock()
	a.tasks = []store.DownloadRecord{
		{ID: "t1", FileName: "a.bin", State: turbodl.StateTransferring, TotalBytes: 100, Downloaded: 40, Connections: 8},
		{ID: "t2", FileName: "b.bin", State: turbodl.StatePaused, TotalBytes: 100, Downloaded: 20, Connections: 4},
	}
	st, done, total := a.computeTaskbarProgressLocked()
	if st != platform.TaskbarNormal || done != 60 || total != 200 {
		t.Fatalf("expected Normal 60/200, got (%v, %d, %d)", st, done, total)
	}

	// 有错误红
	a.tasks[1].State = turbodl.StateFailed
	st, _, _ = a.computeTaskbarProgressLocked()
	if st != platform.TaskbarError {
		t.Fatalf("expected Error state when task failed, got %v", st)
	}

	// 全暂停黄
	a.tasks[0].State = turbodl.StatePaused
	a.tasks[1].State = turbodl.StatePaused
	st, _, _ = a.computeTaskbarProgressLocked()
	if st != platform.TaskbarPaused {
		t.Fatalf("expected Paused state, got %v", st)
	}

	// 无活跃归零隐藏
	a.tasks[0].State = turbodl.StateCompleted
	a.tasks[1].State = turbodl.StateCompleted
	st, done, total = a.computeTaskbarProgressLocked()
	if st != platform.TaskbarNone || done != 0 || total != 0 {
		t.Fatalf("expected None 0/0, got (%v, %d, %d)", st, done, total)
	}

	// 快捷限速切换
	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.SpeedLimitMBPerSec = 5.0
		s.QuickThrottleMB = 2.0
		s.QuickThrottleActive = false
	})
	a.toggleQuickThrottleLocked()
	if !a.store.Settings().QuickThrottleActive || a.store.Settings().SpeedLimitMBPerSec != 2.0 {
		t.Fatalf("expected quick throttle 2.0 MB/s active, got %+v", a.store.Settings())
	}
	a.toggleQuickThrottleLocked()
	if a.store.Settings().QuickThrottleActive || a.store.Settings().SpeedLimitMBPerSec != 5.0 {
		t.Fatalf("expected restored speed limit 5.0 MB/s, got %+v", a.store.Settings())
	}

	// 异步导出诊断包：验证不在 a.mu 锁内执行 I/O 与拉起资源管理器
	revealedCh := make(chan string, 1)
	origReveal := revealInExplorerFn
	revealInExplorerFn = func(p string) error {
		// 若此处仍持有 a.mu 则必然死锁，借此直接验证已释放 UI 锁
		a.mu.Lock()
		_ = len(a.tasks)
		a.mu.Unlock()
		revealedCh <- p
		return nil
	}
	defer func() { revealInExplorerFn = origReveal }()
	dlDir := t.TempDir()
	_ = a.store.UpdateSettings(func(s *store.Settings) { s.DownloadDir = dlDir })
	a.startExportDiagnosticsBundleLocked()
	a.mu.Unlock()

	var zipPath string
	select {
	case zipPath = <-revealedCh:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for async diagnostics export")
	}
	if _, err := os.Stat(zipPath); err != nil {
		t.Fatalf("diagnostics zip missing: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		busy := a.diagExportBusy
		a.mu.Unlock()
		if !busy {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	a.mu.Lock()
	if a.diagExportBusy {
		a.mu.Unlock()
		t.Fatal("expected diagExportBusy cleared after export")
	}

	// 批量选择删除
	a.dlSelectedIDs = map[string]bool{"t1": true}
	a.batchRemoveSelectedLocked(false)
	if len(a.tasks) != 1 || a.tasks[0].ID != "t2" {
		t.Fatalf("expected only t2 remaining, got %+v", a.tasks)
	}
	a.mu.Unlock()

	// UI 渲染零崩溃冒烟（多选队列 + 速度条 + 哈希校验弹窗 + 自动化弹窗 + 批量删除确认弹窗）
	desktop := ui.NewTester(a.view, 1180, 780)
	a.mu.Lock()
	a.currentTab = TabDownload
	a.dlMultiSelect = true
	a.tasks = []store.DownloadRecord{
		{ID: "t-act", FileName: "live.mp4", State: turbodl.StateTransferring, TotalBytes: 1000, Downloaded: 500, SpeedBytesSec: 1024 * 1024, ActiveConns: 8, Connections: 16},
		{ID: "t-done", FileName: "done.zip", State: turbodl.StateCompleted, TotalBytes: 100, Downloaded: 100, SavePath: zipPath},
	}
	a.speedHistory["t-act"] = []uint64{100, 300, 500, 400}
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	a.mu.Lock()
	a.showWave5Automation = true
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	a.mu.Lock()
	a.showWave5Automation = false
	a.showBatchDeleteModal = true
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	a.mu.Lock()
	a.showBatchDeleteModal = false
	a.hashVerifyTaskID = "t-done"
	a.hashVerifyName = "done.zip"
	a.hashVerifyPath = zipPath
	a.hashVerifyMD5 = "abc"
	a.hashVerifySHA1 = "def"
	a.hashVerifySHA256 = "ghi"
	a.hashVerifyExpected = "ghi"
	a.mu.Unlock()
	desktop.ClickAt(2, 2)

	// 窄窗（vw < 680）应能正常渲染更新弹窗与自动关机倒计时弹窗
	narrow := ui.NewTester(a.view, 520, 800)
	a.mu.Lock()
	a.hashVerifyTaskID = ""
	a.showUpdateDialog = true
	a.updateResult = &updater.CheckResult{
		HasUpdate: true,
		Latest:    &updater.ReleaseInfo{Version: "2.9.0", Source: "official", Summary: "测试更新"},
	}
	a.mu.Unlock()
	narrow.ClickAt(2, 2)

	a.mu.Lock()
	a.showUpdateDialog = false
	a.shutdownScheduled = true
	a.mu.Unlock()
	narrow.ClickAt(2, 2)
}

func TestPostDownloadActionOnlyTriggersOnRealCompletion(t *testing.T) {
	a := newTestApp(t)
	defer func() {
		a.stopPollLoop()
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()

	_ = a.store.UpdateSettings(func(s *store.Settings) {
		s.PostDownloadAction = store.PostActionQuit
		s.SystemNotifications = false
	})

	a.mu.Lock()
	cfg := a.store.Settings()

	// 1. 手动暂停 / 取消 / 失败使活跃任务归零，但从未真实完成：绝不能触发退出/关机
	a.prevActive = 1
	a.hadCompletionSinceActive = false
	a.handlePostDownloadCompletionLocked(0, false, cfg)
	if a.quitting {
		a.mu.Unlock()
		t.Fatal("manual pause/cancel/failure MUST NOT trigger PostDownloadAction")
	}

	// 2. 定时队列到达结束时间自动暂停（即使本轮曾有前序任务完成）：绝不能触发退出/关机
	a.prevActive = 1
	a.hadCompletionSinceActive = true
	a.handlePostDownloadCompletionLocked(0, true, cfg)
	if a.quitting || a.hadCompletionSinceActive {
		a.mu.Unlock()
		t.Fatalf("scheduled pause MUST NOT trigger PostDownloadAction and must clear flag (quitting=%v, flag=%v)", a.quitting, a.hadCompletionSinceActive)
	}

	// 3. 真实任务由非完成态转为 StateCompleted 且活跃归零：必须触发并复位标记
	a.prevActive = 1
	a.hadCompletionSinceActive = true
	a.handlePostDownloadCompletionLocked(0, false, cfg)
	triggered := a.quitting
	cleared := !a.hadCompletionSinceActive
	a.mu.Unlock()
	if !triggered || !cleared {
		t.Fatalf("real completion MUST trigger PostDownloadAction and reset flag (triggered=%v, cleared=%v)", triggered, cleared)
	}
}

func TestEscRespectsConcurrencyNoticeAndWebDAVBusy(t *testing.T) {
	a := newTestApp(t)
	defer func() {
		a.stopPollLoop()
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()

	desktop := ui.NewTester(a.view, 1180, 780)

	// 1. ConcurrencyNotice 遮挡期间，Esc 不得关闭下层的 showWebDAV
	a.mu.Lock()
	_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConcurrencyNoticeSeenVer = 0 })
	a.showWebDAV = true
	a.mu.Unlock()
	desktop.Frame()
	desktop.Key(0, ui.KeyEscape)
	a.mu.Lock()
	stillOpen := a.showWebDAV
	a.mu.Unlock()
	if !stillOpen {
		t.Fatal("Esc MUST NOT close showWebDAV while ConcurrencyNotice is visible")
	}

	// 2. webdavBusy=true 时，Esc 不得关闭 WebDAV 弹窗；webdavBusy=false 时正常关闭
	a.mu.Lock()
	_ = a.store.UpdateSettings(func(s *store.Settings) { s.ConcurrencyNoticeSeenVer = policy.ConcurrencyNoticeVersion })
	a.webdavBusy = true
	a.mu.Unlock()
	desktop.Frame()
	desktop.Key(0, ui.KeyEscape)
	a.mu.Lock()
	busyStillOpen := a.showWebDAV
	a.webdavBusy = false
	a.mu.Unlock()
	if !busyStillOpen {
		t.Fatal("Esc MUST NOT close showWebDAV while webdavBusy=true")
	}
	desktop.Frame()
	desktop.Key(0, ui.KeyEscape)
	a.mu.Lock()
	closedAfterIdle := !a.showWebDAV
	a.mu.Unlock()
	if !closedAfterIdle {
		t.Fatal("Esc should close showWebDAV when webdavBusy=false")
	}
}
