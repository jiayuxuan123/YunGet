package desktopapi

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

type stubDesktopEngine struct {
	mu          sync.Mutex
	nextID      uint64
	submitted   []turbodl.TaskOptions
	controls    []uint32
	forgotten   []uint64
	events      []turbodl.Event
	states      map[uint64]uint32
	cancelAsync bool
}

func newStubDesktopEngine() *stubDesktopEngine {
	return &stubDesktopEngine{states: map[uint64]uint32{}}
}

func (e *stubDesktopEngine) BackendName() string  { return "stub" }
func (e *stubDesktopEngine) NativeLoaded() bool   { return true }
func (e *stubDesktopEngine) Capabilities() string { return "{}" }
func (e *stubDesktopEngine) Submit(_ context.Context, opts turbodl.TaskOptions) (uint64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.nextID++
	id := e.nextID
	e.submitted = append(e.submitted, opts)
	e.states[id] = turbodl.StateQueued
	return id, nil
}
func (e *stubDesktopEngine) SubmitMedia(ctx context.Context, opts turbodl.TaskOptions, _ uint32, _ uint32) (uint64, error) {
	return e.Submit(ctx, opts)
}
func (e *stubDesktopEngine) SubmitTorrent(_ context.Context, _, _, _ string, _ uint32) (uint64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.nextID++
	e.states[e.nextID] = turbodl.StateQueued
	return e.nextID, nil
}
func (e *stubDesktopEngine) ReplaceSource(uint64, string, map[string]string) error { return nil }
func (e *stubDesktopEngine) SetTaskSpeedLimit(uint64, uint64) error               { return nil }
func (e *stubDesktopEngine) ApplyTaskPolicy(uint64, turbodl.TaskPolicyUpdate) error { return nil }
func (e *stubDesktopEngine) SetMaxActiveTasks(uint32) error                       { return nil }
func (e *stubDesktopEngine) NotifyNetworkChanged() error                          { return nil }
func (e *stubDesktopEngine) QueryTransferStats(uint64) (turbodl.TransferStats, error) {
	return turbodl.TransferStats{}, nil
}
func (e *stubDesktopEngine) QueryHTTPMetrics(uint64) (turbodl.HTTPMetrics, error) {
	return turbodl.HTTPMetrics{}, nil
}
func (e *stubDesktopEngine) Control(taskID uint64, command uint32) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.controls = append(e.controls, command)
	if command == turbodl.CmdCancel {
		e.states[taskID] = turbodl.StateCancelled
		if !e.cancelAsync {
			e.events = append(e.events, turbodl.Event{
				Kind: turbodl.EventState,
				Snapshot: turbodl.Snapshot{
					TaskID: taskID,
					State:  turbodl.StateCancelled,
				},
			})
		}
	}
	return nil
}
func (e *stubDesktopEngine) Forget(taskID uint64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.forgotten = append(e.forgotten, taskID)
	delete(e.states, taskID)
	return nil
}
func (e *stubDesktopEngine) Query(taskID uint64) (turbodl.Snapshot, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	st, ok := e.states[taskID]
	if !ok {
		return turbodl.Snapshot{}, os.ErrNotExist
	}
	return turbodl.Snapshot{TaskID: taskID, State: st}, nil
}
func (e *stubDesktopEngine) Poll(maxEvents int) ([]turbodl.Event, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.events) == 0 {
		return nil, nil
	}
	n := min(maxEvents, len(e.events))
	out := append([]turbodl.Event(nil), e.events[:n]...)
	e.events = e.events[n:]
	return out, nil
}
func (e *stubDesktopEngine) SetSpeedLimit(uint64) error { return nil }
func (e *stubDesktopEngine) Close() error               { return nil }
func (e *stubDesktopEngine) pushEvent(ev turbodl.Event) {
	e.mu.Lock()
	e.events = append(e.events, ev)
	e.mu.Unlock()
}

func TestServiceBootstrapAndSettingsRoundTrip(t *testing.T) {
	svc, err := NewService(t.TempDir())
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	defer svc.Close()

	boot := svc.GetBootstrap()
	if boot.Version != AppVersion {
		t.Fatalf("Version = %q, want %q", boot.Version, AppVersion)
	}
	if len(boot.Drives) < 10 {
		t.Fatalf("expected >=10 drives, got %d", len(boot.Drives))
	}
	if len(boot.WebDrives) != 6 {
		t.Fatalf("expected 6 web drives, got %d", len(boot.WebDrives))
	}
	if boot.CommunityURL != "https://community.yunget.yunl.us.ci" {
		t.Fatalf("unexpected CommunityURL: %q", boot.CommunityURL)
	}

	next := boot.Settings
	next.GlobalThreads = 32
	next.MaxConcurrentTasks = 3
	updated, err := svc.UpdateSettings(next)
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if updated.GlobalThreads != 32 || updated.MaxConcurrentTasks != 3 {
		t.Fatalf("settings did not persist: %+v", updated)
	}

	bm := svc.AddBookmark("https://pan.quark.cn/s/demo123", "测试资源", "quark", "abcd", "软件", "测试", true)
	if bm.ID == "" {
		t.Fatalf("expected bookmark id")
	}
	if len(svc.GetBootstrap().Bookmarks) != 1 {
		t.Fatalf("expected 1 bookmark")
	}
	svc.DeleteBookmark(bm.ID)
	if len(svc.GetBootstrap().Bookmarks) != 0 {
		t.Fatalf("expected 0 bookmarks after delete")
	}
}

func TestServiceStartupSanitizesTasksAndResumeResubmits(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveTasks([]store.DownloadRecord{
		{
			ID:           "ygd-1",
			EngineTaskID: 88,
			FileName:     "a.bin",
			URL:          "https://example.com/a.bin",
			SavePath:     filepath.Join(dir, "a.bin"),
			Platform:     "direct",
			State:        turbodl.StateTransferring,
		},
	}); err != nil {
		t.Fatal(err)
	}

	svc, err := NewService(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	tasks := svc.GetTasks().Tasks
	if len(tasks) != 1 || tasks[0].EngineTaskID != 0 || tasks[0].State != turbodl.StatePaused {
		t.Fatalf("expected EngineTaskID=0 and StatePaused on startup, got %+v", tasks)
	}

	stub := newStubDesktopEngine()
	svc.mu.Lock()
	if svc.engine != nil {
		_ = svc.engine.Close()
	}
	svc.engine = stub
	svc.mu.Unlock()

	if err := svc.ResumeTask("ygd-1"); err != nil {
		t.Fatalf("ResumeTask: %v", err)
	}
	stub.mu.Lock()
	subCount := len(stub.submitted)
	stub.mu.Unlock()
	if subCount != 1 {
		t.Fatalf("expected ResumeTask with EngineTaskID=0 to re-submit, got %d", subCount)
	}
	tasks = svc.GetTasks().Tasks
	if tasks[0].EngineTaskID == 0 || tasks[0].State != turbodl.StateQueued {
		t.Fatalf("expected new EngineTaskID and StateQueued after resume, got %+v", tasks[0])
	}
}

func TestServicePathTraversalSanitizedAndConflictPolicy(t *testing.T) {
	svc, err := NewService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	stub := newStubDesktopEngine()
	svc.mu.Lock()
	if svc.engine != nil {
		_ = svc.engine.Close()
	}
	svc.engine = stub
	svc.mu.Unlock()

	destDir := t.TempDir()
	if err := svc.submitDownloadTask("https://example.com/a.bin", "../../evil.exe", "direct", "直链", 0, nil, destDir, nil); err != nil {
		t.Fatalf("submitDownloadTask traversal input: %v", err)
	}
	tasks := svc.GetTasks().Tasks
	if len(tasks) != 1 {
		t.Fatalf("expected 1 task, got %d", len(tasks))
	}
	if filepath.Dir(tasks[0].SavePath) != destDir {
		t.Fatalf("path escaped destDir: %q not in %q", tasks[0].SavePath, destDir)
	}

	// 同名在途任务（AUTO_RENAME）应生成不碰撞路径与唯一 StableKey
	if err := svc.submitDownloadTask("https://example.com/a.bin", "../../evil.exe", "direct", "直链", 0, nil, destDir, nil); err != nil {
		t.Fatalf("second submitDownloadTask: %v", err)
	}
	stub.mu.Lock()
	if len(stub.submitted) != 2 || stub.submitted[0].StableKey == stub.submitted[1].StableKey {
		t.Fatalf("expected unique StableKeys, got %+v", stub.submitted)
	}
	if stub.submitted[0].Destination == stub.submitted[1].Destination {
		t.Fatalf("expected distinct destinations for in-flight conflict, got %q", stub.submitted[1].Destination)
	}
	stub.mu.Unlock()

	// KEEP_EXISTING 且文件已存在时应跳过且不提交引擎
	cfg := svc.store.Settings()
	cfg.ConflictPolicy = store.ConflictKeepExisting
	if _, err := svc.UpdateSettings(cfg); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(destDir, "keep.bin")
	if err := os.WriteFile(existing, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = svc.submitDownloadTask("https://example.com/keep.bin", "keep.bin", "direct", "直链", 0, nil, destDir, nil)
	if err == nil || !strings.Contains(err.Error(), "已跳过已存在文件") {
		t.Fatalf("expected ConflictKeepExisting skip message, got %v", err)
	}
	stub.mu.Lock()
	totalSub := len(stub.submitted)
	stub.mu.Unlock()
	if totalSub != 2 {
		t.Fatalf("expected no engine Submit on ConflictKeepExisting, got %d", totalSub)
	}
}

func TestServiceTerminalAndRemoveTaskCallsForgetAndDeletesLocal(t *testing.T) {
	svc, err := NewService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	stub := newStubDesktopEngine()
	stub.cancelAsync = true
	svc.mu.Lock()
	if svc.engine != nil {
		_ = svc.engine.Close()
	}
	svc.engine = stub
	svc.mu.Unlock()

	destDir := t.TempDir()
	if err := svc.submitDownloadTask("https://example.com/f1.bin", "f1.bin", "direct", "直链", 0, nil, destDir, nil); err != nil {
		t.Fatal(err)
	}
	t1 := svc.GetTasks().Tasks[0]
	if err := os.WriteFile(t1.SavePath, []byte("partial"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc.RemoveTask(t1.ID, true)
	// 尚未收到终态前不应同步删掉本地文件或同步 Forget
	stub.mu.Lock()
	fgNow := len(stub.forgotten)
	stub.mu.Unlock()
	if fgNow != 0 {
		t.Fatalf("expected async Forget after terminal state, got %d immediate forgets", fgNow)
	}
	// 推送终态事件后 pollLoop 应调用 Forget 并删除本地文件
	stub.pushEvent(turbodl.Event{
		Kind: turbodl.EventState,
		Snapshot: turbodl.Snapshot{
			TaskID: t1.EngineTaskID,
			State:  turbodl.StateCancelled,
		},
	})
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		stub.mu.Lock()
		fg := len(stub.forgotten)
		stub.mu.Unlock()
		_, statErr := os.Stat(t1.SavePath)
		if fg >= 1 && os.IsNotExist(statErr) {
			return
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("expected pollLoop to Forget(%d) and remove %q", t1.EngineTaskID, t1.SavePath)
}

func TestServiceSaveAccountPreservesQuotaAndRelayRebuilds(t *testing.T) {
	svc, err := NewService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	if err := svc.store.SaveAccountEx("quark", "n1", "r1", "sec1", 12345, 99999, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveAccountCookie("quark", "n1-new", "r1", "sec2", false); err != nil {
		t.Fatal(err)
	}
	accs := svc.store.AccountsOf("quark")
	if len(accs) != 1 || accs[0].UsedBytes != 12345 || accs[0].TotalBytes != 99999 {
		t.Fatalf("expected quota preserved (-1,-1), got %+v", accs)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	cfg := svc.store.Settings()
	cfg.RelayEnabled = true
	cfg.RelayPort = port
	cfg.RelayAllowLan = false
	cfg.RelayToken = "tok-1"
	if _, err := svc.UpdateSettings(cfg); err != nil {
		t.Fatal(err)
	}
	svc.mu.Lock()
	srv1 := svc.relaySrv
	svc.mu.Unlock()
	if srv1 == nil {
		t.Fatalf("expected relaySrv started")
	}

	cfg.RelayToken = "tok-2"
	if _, err := svc.UpdateSettings(cfg); err != nil {
		t.Fatal(err)
	}
	svc.mu.Lock()
	srv2 := svc.relaySrv
	svc.mu.Unlock()
	if srv2 == nil || srv2 == srv1 {
		t.Fatalf("expected relaySrv rebuilt when RelayToken changed")
	}
}

func TestBuildDrivesLockedRequiresValidSecretDecrypt(t *testing.T) {
	dir := t.TempDir()
	svc, err := NewService(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.store.SaveAccountEx("quark", "正常账号", "", "valid-cookie", 10, 100, false); err != nil {
		t.Fatal(err)
	}
	svc.Close()

	// 破坏主密钥导致密文解密失败，模拟密文损坏场景
	if err := os.WriteFile(filepath.Join(dir, ".master.key"), []byte("0123456789abcdef0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc2, err := NewService(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer svc2.Close()

	boot := svc2.GetBootstrap()
	for _, d := range boot.Drives {
		if d.Key == "quark" && d.LoggedIn {
			t.Fatalf("expected quark LoggedIn=false when SecretEnc fails to decrypt, got %+v", d)
		}
	}
}
