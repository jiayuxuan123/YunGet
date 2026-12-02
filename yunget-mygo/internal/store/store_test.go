package store

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestEncryptedAccountRoundTripWithoutKeystoreCrash(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if err := s.SaveAccount("quark", "夸克测试", "__pus=abc; __puus=xyz"); err != nil {
		t.Fatalf("SaveAccount failed: %v", err)
	}
	nick, sec, ok := s.AccountSecret("quark")
	if !ok || nick != "夸克测试" || sec != "__pus=abc; __puus=xyz" {
		t.Fatalf("unexpected account: ok=%v nick=%q sec=%q", ok, nick, sec)
	}
}

func TestPBKDF2AndAuthV2V1Compatibility(t *testing.T) {
	// RFC 7914 / standard PBKDF2-HMAC-SHA256 vector: password="password", salt="salt", c=1 -> 120fb6cf...
	dk := pbkdf2HMACSHA256([]byte("password"), []byte("salt"), 1, 32)
	want1 := "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"
	if got := hex.EncodeToString(dk); got != want1 {
		t.Fatalf("PBKDF2 c=1 mismatch: got %s want %s", got, want1)
	}
	dk4096 := pbkdf2HMACSHA256([]byte("password"), []byte("salt"), 4096, 32)
	want4096 := "c5e478d59288c841aa530db6845c4c8d962893a001ce4e11a4963873aa98134a"
	if got := hex.EncodeToString(dk4096); got != want4096 {
		t.Fatalf("PBKDF2 c=4096 mismatch: got %s want %s", got, want4096)
	}

	if _, err := EncryptAuthV2([]byte("hello"), "short"); err == nil {
		t.Fatal("expected passphrase < 8 chars to fail")
	}

	plain := []byte(`{"app":"yunget_auth_backup","version":1,"accounts":[]}`)
	enc, err := EncryptAuthV2(plain, "backup-pass-123")
	if err != nil {
		t.Fatalf("EncryptAuthV2 failed: %v", err)
	}
	rawPayload, err := base64.StdEncoding.DecodeString(enc)
	if err != nil || !bytes.HasPrefix(rawPayload, []byte("YUNX_AUTH_V2")) {
		t.Fatalf("expected YUNX_AUTH_V2 header, got err=%v", err)
	}
	dec, err := DecryptAuthV2(enc, "backup-pass-123")
	if err != nil || !bytes.Equal(dec, plain) {
		t.Fatalf("DecryptAuthV2 mismatch: got=%q err=%v", dec, err)
	}
	if _, err := DecryptAuthV2(enc, "wrong-pass-123"); err == nil {
		t.Fatal("expected wrong passphrase to fail")
	}

	// 构造 YUNX_AUTH_V1 (10,000 次迭代) 验证兼容解码
	salt := make([]byte, 16)
	iv := make([]byte, 12)
	_, _ = rand.Read(salt)
	_, _ = rand.Read(iv)
	k1 := pbkdf2HMACSHA256([]byte("v1-pass-8888"), salt, 10_000, 32)
	blk, _ := aes.NewCipher(k1)
	gcm, _ := cipher.NewGCM(blk)
	ct := gcm.Seal(nil, iv, plain, nil)
	v1Payload := append([]byte("YUNX_AUTH_V1"), salt...)
	v1Payload = append(v1Payload, iv...)
	v1Payload = append(v1Payload, ct...)
	v1B64 := base64.StdEncoding.EncodeToString(v1Payload)

	decV1, err := DecryptAuthV2(v1B64, "v1-pass-8888")
	if err != nil || !bytes.Equal(decV1, plain) {
		t.Fatalf("DecryptAuthV2 V1 compat failed: got=%q err=%v", decV1, err)
	}
}

type stubRoundTripper func(*http.Request) (*http.Response, error)

func (f stubRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestWebDAVCrossDeviceEncryptedSyncAndETagAndSSRF(t *testing.T) {
	// 1) URL 安全与 SSRF 校验
	badURLs := []string{
		"ftp://dav.example.com/backup.yunget",
		"https://user:pass@dav.example.com/backup.yunget",
		"https://dav.example.com/backup.yunget?token=1",
		"https://dav.example.com/backup.yunget#frag",
		"https://dav.example.com/",
		"https://localhost/backup.yunget",
		"https://127.0.0.1/backup.yunget",
		"https://10.0.0.1/backup.yunget",
		"https://192.168.1.50/backup.yunget",
		"https://169.254.169.254/backup.yunget",
	}
	srcStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range badURLs {
		if err := srcStore.UploadWebDAVEncrypted(u, "u", "p", "backup-pass-123"); err == nil {
			t.Fatalf("expected bad WebDAV URL %q to be rejected", u)
		}
	}

	// 验证默认客户端确实阻止回环地址 httptest
	loopSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer loopSrv.Close()
	if err := srcStore.RestoreWebDAVEncrypted(loopSrv.URL+"/b.yunget", "", "", "backup-pass-123"); err == nil {
		t.Fatal("expected SSRF protection to block loopback server")
	}

	// 2) 准备源端数据（主账号 + 副账号 + 书签 + 下载设置 + 不可移植字段）
	if err := srcStore.SaveAccountEx("quark", "主夸克", "主力", "cookie-primary", 10, 100, false); err != nil {
		t.Fatal(err)
	}
	if err := srcStore.SaveAccountEx("quark", "副夸克", "备用", "cookie-extra", 0, 0, true); err != nil {
		t.Fatal(err)
	}
	if err := srcStore.SaveAccount("xunlei", "迅雷测试", `{"accessToken":"xl-tok","refreshToken":"xl-ref","deviceId":"dev1"}`); err != nil {
		t.Fatal(err)
	}
	srcStore.AddBookmark("https://pan.quark.cn/s/abc", "测试收藏", "quark", "1234", "软件", "收藏", true)
	if err := srcStore.UpdateSettings(func(st *Settings) {
		st.DownloadDir = `D:\CustomWindowsOnly`
		st.InstallID = "win-install-id-1"
		st.GlobalThreads = 24
		st.MaxConcurrentTasks = 4
		st.SpeedLimitMBPerSec = 2
		st.HTTPPolicy = 2
		st.ProviderThreadOverrides = map[string]int{"baidu": 4}
	}); err != nil {
		t.Fatal(err)
	}

	// 3) 模拟支持 ETag / If-None-Match / If-Match 与弱 ETag 412 的 WebDAV 服务端
	var mu sync.Mutex
	var remoteBody string
	var remoteETag string
	var rejectWeakIfMatch = true
	var sawIfNoneMatch bool
	var sawIfMatch string

	mockClient := &http.Client{
		Transport: stubRoundTripper(func(r *http.Request) (*http.Response, error) {
			mu.Lock()
			defer mu.Unlock()
			switch r.Method {
			case http.MethodGet:
				if remoteBody == "" {
					return &http.Response{StatusCode: http.StatusNotFound, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
				}
				h := make(http.Header)
				if remoteETag != "" {
					h.Set("ETag", remoteETag)
				}
				return &http.Response{StatusCode: http.StatusOK, Header: h, Body: io.NopCloser(strings.NewReader(remoteBody))}, nil
			case http.MethodPut:
				b, _ := io.ReadAll(r.Body)
				if inm := r.Header.Get("If-None-Match"); inm == "*" {
					sawIfNoneMatch = true
					if remoteBody != "" {
						return &http.Response{StatusCode: http.StatusPreconditionFailed, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("exists"))}, nil
					}
				}
				if im := r.Header.Get("If-Match"); im != "" {
					sawIfMatch = im
					if rejectWeakIfMatch && strings.HasPrefix(im, "W/") {
						return &http.Response{StatusCode: http.StatusPreconditionFailed, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("weak etag"))}, nil
					}
					if im != remoteETag {
						return &http.Response{StatusCode: http.StatusPreconditionFailed, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("stale"))}, nil
					}
				}
				remoteBody = string(b)
				remoteETag = `W/"v2"`
				return &http.Response{StatusCode: http.StatusCreated, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
			default:
				return &http.Response{StatusCode: http.StatusMethodNotAllowed, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
			}
		}),
	}
	srcStore.webdavClient = mockClient

	davURL := "https://dav.example.com/yunget/backup.yunget"
	if err := srcStore.UploadWebDAVEncrypted(davURL, "alice", "dav-pass", "enc-pass-1234"); err != nil {
		t.Fatalf("first UploadWebDAVEncrypted failed: %v", err)
	}
	if !sawIfNoneMatch {
		t.Fatal("expected If-None-Match: * on initial upload")
	}

	// 校验密文格式与 Android Schema（不含 DownloadDir / InstallID）
	plainBytes, err := DecryptAuthV2(remoteBody, "enc-pass-1234")
	if err != nil {
		t.Fatalf("DecryptAuthV2 remoteBody failed: %v", err)
	}
	var snapMap map[string]any
	if err := json.Unmarshal(plainBytes, &snapMap); err != nil {
		t.Fatal(err)
	}
	if snapMap["app"] != "yunget_auth_backup" {
		t.Fatalf("unexpected app tag: %v", snapMap["app"])
	}
	if strings.Contains(string(plainBytes), "CustomWindowsOnly") || strings.Contains(string(plainBytes), "win-install-id-1") {
		t.Fatalf("non-portable fields leaked into WebDAV snapshot: %s", string(plainBytes))
	}

	// 二次上传：带弱 ETag W/"v2" -> 服务端首次 412 -> 二次 GET 验证未变 -> 无条件 PUT 成功
	if err := srcStore.UploadWebDAVEncrypted(davURL, "alice", "dav-pass", "enc-pass-1234"); err != nil {
		t.Fatalf("second UploadWebDAVEncrypted with weak ETag retry failed: %v", err)
	}
	if sawIfMatch != `W/"v2"` {
		t.Fatalf("expected If-Match W/\"v2\", got %q", sawIfMatch)
	}

	// 4) 恢复到另一台拥有独立 .master.key 的设备
	dstStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dstStore.webdavClient = mockClient
	origDstDir := dstStore.Settings().DownloadDir
	origDstInstall := dstStore.Settings().InstallID

	if err := dstStore.RestoreWebDAVEncrypted(davURL, "alice", "dav-pass", "enc-pass-1234"); err != nil {
		t.Fatalf("RestoreWebDAVEncrypted failed: %v", err)
	}
	nick, sec, ok := dstStore.AccountSecret("quark")
	if !ok || sec != "cookie-primary" || nick != "主力" {
		t.Fatalf("unexpected primary quark account after cross-device restore: ok=%v nick=%q sec=%q", ok, nick, sec)
	}
	if got := len(dstStore.AccountsOf("quark")); got != 2 {
		t.Fatalf("expected 2 quark accounts (primary+extra), got %d", got)
	}
	_, xlSec, xlOK := dstStore.AccountSecret("xunlei")
	if !xlOK || !strings.Contains(xlSec, "xl-tok") || !strings.Contains(xlSec, "xl-ref") {
		t.Fatalf("unexpected xunlei restored secret: ok=%v sec=%q", xlOK, xlSec)
	}
	if bms := dstStore.Bookmarks(); len(bms) != 1 || bms[0].Link != "https://pan.quark.cn/s/abc" {
		t.Fatalf("expected restored bookmark, got %+v", bms)
	}
	dstCfg := dstStore.Settings()
	if dstCfg.GlobalThreads != 24 || dstCfg.MaxConcurrentTasks != 4 || dstCfg.HTTPPolicy != 2 || dstCfg.ProviderThreadOverrides["baidu"] != 4 {
		t.Fatalf("downloadSettings not restored accurately: %+v", dstCfg)
	}
	if dstCfg.DownloadDir != origDstDir || dstCfg.InstallID != origDstInstall {
		t.Fatalf("local non-portable fields were overwritten: dir=%q install=%q", dstCfg.DownloadDir, dstCfg.InstallID)
	}
	_ = net.IP{} // keep net import if needed
}

func TestPortableModeDisasterRecoveryDeepCopyAndSettingsCrypto(t *testing.T) {
	// 1) 便携模式探测
	exeDirFlag := t.TempDir()
	_ = os.WriteFile(filepath.Join(exeDirFlag, "portable.flag"), []byte("1"), 0o644)
	if pDir, ok := detectPortableDataDir(exeDirFlag); !ok || pDir != filepath.Join(exeDirFlag, "data") {
		t.Fatalf("expected portable.flag detection, got %q %v", pDir, ok)
	}
	exeDirData := t.TempDir()
	_ = os.MkdirAll(filepath.Join(exeDirData, "data"), 0o755)
	if pDir, ok := detectPortableDataDir(exeDirData); !ok || pDir != filepath.Join(exeDirData, "data") {
		t.Fatalf("expected data/ dir detection, got %q %v", pDir, ok)
	}
	if _, ok := detectPortableDataDir(t.TempDir()); ok {
		t.Fatal("expected non-portable dir to return false")
	}

	// 2) Settings 深拷贝 DriveOrder 与 ProviderThreadOverrides + 敏感字段磁盘加密
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSettings(func(st *Settings) {
		st.DriveOrder = []string{"quark", "baidu"}
		st.ProviderThreadOverrides["quark"] = 16
		st.SFTPPassword = "sftp-secret-password"
		st.SFTPPrivateKey = "-----BEGIN OPENSSH PRIVATE KEY-----"
		st.RelayToken = "relay-secret-token"
		st.PCPushToken = "pcpush-secret-token"
	}); err != nil {
		t.Fatal(err)
	}

	// 验证磁盘 state.json 内敏感字段已加密且不含有明文，同时 state.json.bak 已生成
	rawDisk, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawDisk), "sftp-secret-password") ||
		strings.Contains(string(rawDisk), "OPENSSH PRIVATE KEY") ||
		strings.Contains(string(rawDisk), "relay-secret-token") ||
		strings.Contains(string(rawDisk), "pcpush-secret-token") {
		t.Fatalf("plaintext secrets leaked into state.json: %s", string(rawDisk))
	}
	if _, err := os.Stat(filepath.Join(dir, "state.json.bak")); err != nil {
		t.Fatalf("expected state.json.bak to be maintained: %v", err)
	}

	gotCfg := s.Settings()
	if gotCfg.SFTPPassword != "sftp-secret-password" || gotCfg.RelayToken != "relay-secret-token" || gotCfg.PCPushToken != "pcpush-secret-token" {
		t.Fatalf("unexpected decrypted settings: %+v", gotCfg)
	}
	gotCfg.DriveOrder[0] = "mutated"
	gotCfg.ProviderThreadOverrides["quark"] = 999
	fresh := s.Settings()
	if fresh.DriveOrder[0] != "quark" || fresh.ProviderThreadOverrides["quark"] != 16 {
		t.Fatalf("Settings() failed to deep copy DriveOrder/ProviderThreadOverrides: %+v", fresh)
	}

	// 3) 容灾测试：再保存一次保证 .bak 是最新有效状态，然后损坏 state.json，重新 Open 应保留损坏文件并从 .bak 恢复
	if err := s.SaveAccount("uc", "UC账号", "uc-cookie"); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSettings(func(st *Settings) { st.GlobalThreads = 20 }); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("{corrupted json!!!"), 0o600); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("Open after corrupt state.json failed: %v", err)
	}
	if _, sec, ok := s2.AccountSecret("uc"); !ok || sec != "uc-cookie" {
		t.Fatalf("expected recovery from state.json.bak, got ok=%v sec=%q", ok, sec)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "state.json.corrupt.*"))
	if len(matches) == 0 {
		t.Fatal("expected state.json.corrupt.<ts> backup file to be created")
	}

	// 4) 平滑兼容旧明文敏感字段迁移
	plainDir := t.TempDir()
	sPlain, err := Open(plainDir)
	if err != nil {
		t.Fatal(err)
	}
	legacyJSON := `{"settings":{"downloadDir":"D:\\DL","globalThreads":16,"maxConcurrentTasks":1,"sftpPassword":"legacy-plain-sftp","relayToken":"legacy-plain-relay","settingsSchemaVer":3},"accounts":[]}`
	if err := os.WriteFile(filepath.Join(plainDir, "state.json"), []byte(legacyJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = sPlain
	sMigrated, err := Open(plainDir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg := sMigrated.Settings(); cfg.SFTPPassword != "legacy-plain-sftp" || cfg.RelayToken != "legacy-plain-relay" {
		t.Fatalf("legacy plaintext migration read failed: %+v", cfg)
	}
	migratedDisk, _ := os.ReadFile(filepath.Join(plainDir, "state.json"))
	if strings.Contains(string(migratedDisk), "legacy-plain-sftp") || strings.Contains(string(migratedDisk), "legacy-plain-relay") {
		t.Fatalf("expected legacy plaintext secrets to be encrypted on migration: %s", string(migratedDisk))
	}
	_ = context.Background()
	_ = time.Second
}

func TestWebDAVSnapshotExportsSixOfficialDrivesToExternalAccounts(t *testing.T) {
	src, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	externalPlats := []struct {
		plat, nick, sec string
	}{
		{"feijipan", "小飞机主号", `{"token":"fp-tok-123"}`},
		{"aliyun", "阿里主号", `{"refresh_token":"ali-rt-123"}`},
		{"tianyi", "天翼主号", "COOKIE_LOGIN_USER=ty-123"},
		{"weiyun", "微云主号", "uin=o100; p_skey=wy-123"},
		{"wopan", "沃盘主号", `{"accessToken":"wo-123"}`},
		{"ctfile", "城通主号", "pubcookie=ct-123"},
		{"pikpak", "PikPak主号", `{"access_token":"pp-123"}`},
	}
	for _, tc := range externalPlats {
		if err := src.SaveAccount(tc.plat, tc.nick, tc.sec); err != nil {
			t.Fatalf("SaveAccount(%s) failed: %v", tc.plat, err)
		}
	}
	// 追加一个 aliyun 副账号，验证 Windows 恢复不产生第三条重复记录
	if err := src.SaveAccountEx("aliyun", "阿里副号", "副号备注", `{"refresh_token":"ali-rt-extra"}`, 0, 0, true); err != nil {
		t.Fatalf("SaveAccountEx(aliyun) failed: %v", err)
	}

	rawSnap, err := src.buildWebDAVSnapshotJSON()
	if err != nil {
		t.Fatalf("buildWebDAVSnapshotJSON failed: %v", err)
	}
	var snap webdavSnapshot
	if err := json.Unmarshal(rawSnap, &snap); err != nil {
		t.Fatalf("unmarshal snapshot failed: %v", err)
	}

	extByPlat := make(map[string]map[string]any)
	for _, row := range snap.ExternalAccounts {
		p, _ := row["platform"].(string)
		extByPlat[p] = row
	}
	for _, tc := range externalPlats {
		row, ok := extByPlat[tc.plat]
		if !ok {
			t.Fatalf("expected %s in externalAccounts, got keys=%v", tc.plat, extByPlat)
		}
		if row["nickname"] != tc.nick || row["payload"] != tc.sec {
			t.Fatalf("externalAccounts[%s] mismatch: %+v", tc.plat, row)
		}
	}

	// 验证保留旧兼容 accounts/extraAccounts 且 Windows 恢复无重复
	dst, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := dst.restoreAndroidSnapshot(rawSnap); err != nil {
		t.Fatalf("restoreAndroidSnapshot failed: %v", err)
	}
	for _, tc := range externalPlats {
		nick, sec, ok := dst.AccountSecret(tc.plat)
		if !ok || nick != tc.nick || sec != tc.sec {
			t.Fatalf("restored %s mismatch: ok=%v nick=%q sec=%q", tc.plat, ok, nick, sec)
		}
	}
	if got := len(dst.AccountsOf("aliyun")); got != 2 {
		t.Fatalf("expected 2 aliyun accounts (no duplicate from externalAccounts), got %d", got)
	}
}
