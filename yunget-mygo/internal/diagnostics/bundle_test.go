package diagnostics

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

func TestExportBundleSanitizesSecretsAndContainsExpectedEntries(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open failed: %v", err)
	}

	const (
		secretCookie    = "__pus=SUPER_SECRET_COOKIE_XYZ_987654"
		secretSFTP      = "SftpPass!Secret999"
		secretSFTPKey   = "-----BEGIN OPENSSH PRIVATE KEY-----SECRET_KEY_BODY"
		secretWebDAVEnc = "ygm:v1:webdav_encrypted_blob_secret"
		secretRelayTok  = "relay-secret-token-445566"
		secretPushTok   = "pc-push-secret-token-778899"
		secretProxyPass = "proxyPass!8888"
		secretURLQuery  = "auth_key=very-secret-url-token-123456"
	)

	if err := st.SaveAccount("quark", "测试用户", secretCookie); err != nil {
		t.Fatalf("SaveAccount failed: %v", err)
	}
	if err := st.UpdateSettings(func(s *store.Settings) {
		s.SFTPUsername = "alice"
		s.SFTPPassword = secretSFTP
		s.SFTPPrivateKey = secretSFTPKey
		s.WebDAVURL = "https://davuser:davpass@dav.example.com/yunget.json?tk=1"
		s.WebDAVUser = "davuser"
		s.WebDAVPasswordEnc = secretWebDAVEnc
		s.RelayToken = secretRelayTok
		s.PCPushToken = secretPushTok
		s.ProxyURL = "http://proxyuser:" + secretProxyPass + "@127.0.0.1:7897"
	}); err != nil {
		t.Fatalf("UpdateSettings failed: %v", err)
	}
	if err := st.SaveTasks([]store.DownloadRecord{
		{
			ID:           "task-1",
			FileName:     "movie.mp4",
			URL:          "https://cdn.example.com/files/movie.mp4?" + secretURLQuery,
			Platform:     "quark",
			SourceLabel:  "夸克网盘",
			SavePath:     `C:\Users\SecretUser\Downloads\movie.mp4`,
			TotalBytes:   1024,
			Downloaded:   512,
			Connections:  8,
			State:        turbodl.StateFailed,
			ErrorMessage: "GET https://cdn.example.com/files/movie.mp4?" + secretURLQuery + " failed with token=" + secretRelayTok,
		},
	}); err != nil {
		t.Fatalf("SaveTasks failed: %v", err)
	}
	st.AddLog("ERROR", "download", "请求失败：https://cdn.example.com/a?"+secretURLQuery+" cookie="+secretCookie)

	eng, err := turbodl.Open(turbodl.EngineOptions{CheckpointDir: t.TempDir()})
	if err != nil {
		t.Fatalf("turbodl.Open failed: %v", err)
	}
	defer func() { _ = eng.Close() }()

	outDir := t.TempDir()
	zipPath, err := ExportBundle(st, eng, outDir)
	if err != nil {
		t.Fatalf("ExportBundle failed: %v", err)
	}
	base := filepath.Base(zipPath)
	if !strings.HasPrefix(base, "yunget-diagnostics-") || !strings.HasSuffix(base, ".zip") {
		t.Fatalf("unexpected diagnostic zip filename: %q", base)
	}

	rawZip, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("zip.OpenReader failed: %v", err)
	}
	defer func() { _ = rawZip.Close() }()

	contents := map[string]string{}
	for _, f := range rawZip.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open entry %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read entry %s: %v", f.Name, err)
		}
		contents[f.Name] = string(b)
	}

	for _, required := range []string{"system.json", "settings_sanitized.json", "tasks_summary.json", "logs.txt"} {
		if _, ok := contents[required]; !ok {
			t.Fatalf("missing required zip entry %q", required)
		}
	}

	// 验证 JSON 结构完整
	var sysObj SystemInfo
	if err := json.Unmarshal([]byte(contents["system.json"]), &sysObj); err != nil {
		t.Fatalf("invalid system.json: %v", err)
	}
	if sysObj.OS == "" || sysObj.Version == "" || sysObj.EngineBackend == "" {
		t.Fatalf("incomplete system.json: %+v", sysObj)
	}

	var cfgObj store.Settings
	if err := json.Unmarshal([]byte(contents["settings_sanitized.json"]), &cfgObj); err != nil {
		t.Fatalf("invalid settings_sanitized.json: %v", err)
	}
	if cfgObj.SFTPPassword != "" || cfgObj.SFTPPrivateKey != "" || cfgObj.WebDAVPasswordEnc != "" || cfgObj.RelayToken != "" || cfgObj.PCPushToken != "" {
		t.Fatalf("expected all secret fields cleared in settings_sanitized.json: %+v", cfgObj)
	}

	var tasksObj TasksSummary
	if err := json.Unmarshal([]byte(contents["tasks_summary.json"]), &tasksObj); err != nil {
		t.Fatalf("invalid tasks_summary.json: %v", err)
	}
	if tasksObj.Total != 1 || len(tasksObj.Tasks) != 1 || tasksObj.Tasks[0].URLHost != "cdn.example.com" {
		t.Fatalf("unexpected tasks_summary.json: %+v", tasksObj)
	}

	// 严格验证整个诊断包（所有文件）绝不含任何明文密码/Token/Cookie/敏感URL参数
	forbidden := []string{
		secretCookie,
		secretSFTP,
		secretSFTPKey,
		secretWebDAVEnc,
		secretRelayTok,
		secretPushTok,
		secretProxyPass,
		secretURLQuery,
		"davpass",
	}
	for name, body := range contents {
		for _, bad := range forbidden {
			if strings.Contains(body, bad) {
				t.Fatalf("entry %q leaked secret %q in body:\n%s", name, bad, body)
			}
		}
	}

	// 验证超过 300 条日志仅保留最新 300 条
	for i := 0; i < 350; i++ {
		st.AddLog("INFO", "test", "line")
	}
	data, err := BuildBundle(st, eng)
	if err != nil {
		t.Fatalf("BuildBundle failed: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip.NewReader failed: %v", err)
	}
	for _, f := range zr.File {
		if f.Name == "logs.txt" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			lines := strings.Split(strings.TrimSpace(string(b)), "\n")
			if len(lines) > 300 {
				t.Fatalf("expected <= 300 log lines, got %d", len(lines))
			}
		}
	}

	// 验证社区脱敏诊断摘要 <= 1800 字符且不含敏感信息
	for i := 0; i < 40; i++ {
		st.AddLog("ERROR", "net", strings.Repeat("长错误日志片段", 20)+" https://cdn.example.com/dl?"+secretURLQuery+" token="+secretRelayTok)
	}
	summary := BuildCommunitySummary(st, eng)
	if summary == "" || len([]rune(summary)) > 1800 {
		t.Fatalf("expected non-empty summary <= 1800 runes, got %d", len([]rune(summary)))
	}
	if !strings.Contains(summary, "YunGet v") || !strings.Contains(summary, "Engine:") {
		t.Fatalf("summary missing version/engine header:\n%s", summary)
	}
	for _, bad := range forbidden {
		if strings.Contains(summary, bad) {
			t.Fatalf("BuildCommunitySummary leaked secret %q:\n%s", bad, summary)
		}
	}
}

func TestBuildCommunitySummaryFoldsDuplicateLogsAndSnapshotsTasks(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open failed: %v", err)
	}
	dlDir := t.TempDir()
	_ = st.UpdateSettings(func(s *store.Settings) {
		s.DownloadDir = dlDir
	})
	_ = st.SaveTasks([]store.DownloadRecord{
		{
			ID:            "t-done",
			FileName:      "SecretCompletedMovie.mkv",
			URL:           "https://cdn.example.com/SecretCompletedMovie.mkv?token=abc",
			Platform:      "baidu",
			State:         turbodl.StateCompleted,
			TotalBytes:    1000,
			Downloaded:    1000,
			Connections:   4,
			SpeedBytesSec: 0,
		},
		{
			ID:            "t-active",
			FileName:      "PrivateArchiveName.7z",
			URL:           "https://dl.quark.cn/PrivateArchiveName.7z?auth=xyz123",
			Platform:      "quark",
			State:         turbodl.StateTransferring,
			TotalBytes:    20 * 1024 * 1024,
			Downloaded:    10 * 1024 * 1024,
			Connections:   32,
			SpeedBytesSec: 2 * 1024 * 1024,
		},
		{
			ID:           "t-fail",
			FileName:     "ConfidentialReport.pdf",
			URL:          "https://cdn.xunlei.com/ConfidentialReport.pdf?pwd=999",
			Platform:     "xunlei",
			State:        turbodl.StateFailed,
			TotalBytes:   4096,
			Downloaded:   1024,
			Connections:  8,
			ErrorMessage: "GET https://cdn.xunlei.com/ConfidentialReport.pdf?pwd=999 failed 429",
		},
	})
	st.AddLog("WARN", "net", "连接超时重试")
	st.AddLog("ERROR", "download", "分片校验失败")
	st.AddLog("ERROR", "download", "分片校验失败")
	st.AddLog("ERROR", "download", "分片校验失败")
	st.AddLog("INFO", "ui", "普通信息")

	summary := BuildCommunitySummary(st, nil)
	if !strings.Contains(summary, "Tasks Snapshot:") {
		t.Fatalf("expected Tasks Snapshot section:\n%s", summary)
	}
	if !strings.Contains(summary, "[quark]") || !strings.Contains(summary, "conns=32") || !strings.Contains(summary, "[xunlei]") {
		t.Fatalf("expected active/failed task metrics in snapshot:\n%s", summary)
	}
	if strings.Contains(summary, "PrivateArchiveName") || strings.Contains(summary, "ConfidentialReport") || strings.Contains(summary, "SecretCompletedMovie") {
		t.Fatalf("snapshot leaked filename:\n%s", summary)
	}
	if strings.Contains(summary, "pwd=999") || strings.Contains(summary, "auth=xyz123") {
		t.Fatalf("snapshot leaked url query:\n%s", summary)
	}
	if !strings.Contains(summary, "分片校验失败 [×3]") {
		t.Fatalf("expected consecutive duplicate log folding [×3]:\n%s", summary)
	}
	if !strings.Contains(summary, "连接超时重试") {
		t.Fatalf("expected prior unique log preserved:\n%s", summary)
	}
	if runtime.GOOS == "windows" && !strings.Contains(summary, "DiskFree:") {
		t.Fatalf("expected DiskFree on windows:\n%s", summary)
	}
}

func TestBuildCommunitySummaryIncludesFoldedBlackboxAlerts(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open failed: %v", err)
	}
	fr := NewFlightRecorder(20)
	for i := 0; i < 3; i++ {
		fr.Record(FlightEvent{
			Kind:       EventHTTPErr,
			Source:     "quark",
			Host:       "pan.quark.cn",
			Stage:      "http_wire",
			Error:      "http_502",
			HTTPStatus: 502,
			DurBucket:  "400ms-2s",
		})
	}
	fr.Record(FlightEvent{
		Kind:      EventTaskAnomaly,
		Source:    "baidu",
		Stage:     "watchdog",
		Error:     "stuck_99",
		DurBucket: ">=30s",
	})

	summary := BuildCommunitySummaryWithRecorder(st, nil, fr)
	if !strings.Contains(summary, "Blackbox Alerts:") {
		t.Fatalf("expected Blackbox Alerts section:\n%s", summary)
	}
	if !strings.Contains(summary, "err=http_502 status=502") || !strings.Contains(summary, "[×3]") {
		t.Fatalf("expected folded blackbox alert [×3]:\n%s", summary)
	}
	if !strings.Contains(summary, "err=stuck_99") {
		t.Fatalf("expected task anomaly stuck_99 in summary:\n%s", summary)
	}
	if len([]rune(summary)) > 1800 {
		t.Fatalf("expected summary <= 1800 runes, got %d", len([]rune(summary)))
	}
}
