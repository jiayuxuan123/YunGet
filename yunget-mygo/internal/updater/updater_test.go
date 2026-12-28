package updater

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2.7.55", "2.8.0", -1},
		{"2.8.0", "2.7.55", 1},
		{"v2.8.0", "2.8.0", 0},
		{"V2.8", "2.8.0", 0},
		{"2.8.0-dev", "2.8.0-rc1", -1},
		{"2.8.0-rc1", "2.8.0", -1},
		{"2.8.0", "2.8.0-rc1", 1},
		{"2.8.0-dev9", "2.8.0-dev12", -1},
		{"2.8.0-dev12", "2.8.0-dev9", 1},
		{"2.8.0-rc.2", "2.8.0-rc.10", -1},
		{"2.8.0-alpha.1", "2.8.0-beta.1", -1},
		{"2.8.0-rc1+build99", "2.8.0-rc1", 0},
		{"2.10.0", "2.9.99", 1},
		{"26.12.28", "2.8.22", 1},
		{"v26.12.28", "2.8.22", 1},
		{"27.01.15.1", "27.01.15", 1},
		{"27.01.15", "27.01.15-beta.1", 1},
		{"27.01.15-beta.1", "27.01.15", -1},
		{"27.01.15-beta.2", "27.01.15-beta.10", -1},
		{"27.01.15", "27.1.15", 0},
		{"27.01.15+build.1", "27.01.15", 0},
		{"27.01.15-beta.1+build.2", "27.01.15-beta.1", 0},
	}
	for _, tc := range cases {
		if got := CompareVersion(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersion(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckMultiSourceAndPrereleaseFilter(t *testing.T) {
	officialSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"latest": "v2.8.0",
			"releases": []map[string]any{
				{
					"tag":        "v2.7.55",
					"name":       "v2.7.55",
					"prerelease": false,
					"assets": []map[string]any{
						{"name": "YunGet-2.7.55-windows-x64-Setup.exe", "size": 100, "url": "https://github.com/jiayuxuan123/YunGet/releases/download/v2.7.55/YunGet-2.7.55-windows-x64-Setup.exe"},
					},
				},
				{
					"tag":        "v2.8.0",
					"name":       "v2.8.0",
					"prerelease": false,
					"url":        "https://github.com/jiayuxuan123/YunGet/releases/tag/v2.8.0",
					"summary":    "正式版",
					"assets": []map[string]any{
						{"name": "YunGet-2.8.0-windows-x64-Setup.exe", "size": 2048, "url": "https://github.com/jiayuxuan123/YunGet/releases/download/v2.8.0/YunGet-2.8.0-windows-x64-Setup.exe", "sha256": "ABCD"},
						{"name": "YunGet-2.8.0-windows-x64-portable.zip", "size": 1024, "url": "https://github.com/jiayuxuan123/YunGet/releases/download/v2.8.0/YunGet-2.8.0-windows-x64-portable.zip", "sha256": "EF01"},
					},
				},
				{
					"tag":        "v2.9.0-rc1",
					"name":       "v2.9.0-rc1",
					"prerelease": true,
					"assets": []map[string]any{
						{"name": "YunGet-2.9.0-rc1-windows-x64-portable.zip", "size": 1024, "url": "https://github.com/jiayuxuan123/YunGet/releases/download/v2.9.0-rc1/YunGet-2.9.0-rc1-windows-x64-portable.zip"},
					},
				},
			},
		})
	}))
	defer officialSrv.Close()

	exeDir := t.TempDir()
	res := checkReleases(context.Background(), CheckOptions{
		CurrentVersion:     "2.7.55",
		IncludePrerelease:  false,
		GitHubMirrorPrefix: "https://mirror.example.com/",
	}, checkEndpoints{
		primaryURL:      officialSrv.URL,
		downloadBaseURL: OfficialDownloadCDN,
		exeDir:          exeDir,
	})
	if res.Error != "" || !res.HasUpdate || res.Latest == nil || res.Latest.Version != "2.8.0" {
		t.Fatalf("unexpected check result: %+v", res)
	}
	if res.Latest.Source != "official" {
		t.Fatalf("expected source official, got %q", res.Latest.Source)
	}
	if res.InstallMode != InstallModePortable || res.SelectedAsset == nil || !strings.HasSuffix(res.SelectedAsset.Name, "portable.zip") {
		t.Fatalf("expected portable zip selected, got mode=%q asset=%+v", res.InstallMode, res.SelectedAsset)
	}
	if len(res.DownloadURLs) != 3 ||
		!strings.HasPrefix(res.DownloadURLs[0], "https://dl.yunl.us.ci/") ||
		!strings.HasPrefix(res.DownloadURLs[1], "https://mirror.example.com/https://github.com/") ||
		!strings.HasPrefix(res.DownloadURLs[2], "https://github.com/") {
		t.Fatalf("unexpected download URLs order: %#v", res.DownloadURLs)
	}

	// IncludePrerelease = true 应选中 2.9.0-rc1
	preRes := checkReleases(context.Background(), CheckOptions{
		CurrentVersion:    "2.8.0",
		IncludePrerelease: true,
	}, checkEndpoints{
		primaryURL:      officialSrv.URL,
		downloadBaseURL: OfficialDownloadCDN,
		exeDir:          exeDir,
	})
	if !preRes.HasUpdate || preRes.Latest == nil || preRes.Latest.Version != "2.9.0-rc1" {
		t.Fatalf("expected 2.9.0-rc1 with IncludePrerelease=true, got %+v", preRes)
	}

	// 主源 502 时应回退到 GitHub API
	brokenPrimary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer brokenPrimary.Close()

	ghHits := 0
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ghHits++
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{
				"tag_name":     "v2.8.1",
				"name":         "YunGet v2.8.1",
				"published_at": "2026-12-01T00:00:00Z",
				"prerelease":   false,
				"draft":        false,
				"html_url":     "https://github.com/jiayuxuan123/YunGet/releases/tag/v2.8.1",
				"body":         "fallback ok",
				"assets": []map[string]any{
					{"name": "YunGet-2.8.1-x64-Setup.exe", "size": 4096, "browser_download_url": "https://github.com/jiayuxuan123/YunGet/releases/download/v2.8.1/YunGet-2.8.1-x64-Setup.exe", "digest": "sha256:deadbeef"},
				},
			},
		})
	}))
	defer ghSrv.Close()
	atomSynced := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<feed><entry><link href="https://github.com/jiayuxuan123/YunGet/releases/tag/v2.8.0"/></entry></feed>`))
	}))
	defer atomSynced.Close()
	atomNewer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<feed><entry><link href="https://github.com/jiayuxuan123/YunGet/releases/tag/v2.8.1"/></entry><entry><link href="https://github.com/jiayuxuan123/YunGet/releases/tag/v2.8.0"/></entry></feed>`))
	}))
	defer atomNewer.Close()

	// 场景 1：官网 CF 镜像与零配额 Atom 版本已对齐 → 0 次 api.github.com 请求（绝不消耗 60/h 限额）
	primaryOnly := checkReleases(context.Background(), CheckOptions{CurrentVersion: "2.8.0"},
		checkEndpoints{primaryURL: officialSrv.URL, atomURL: atomSynced.URL, fallbackURL: ghSrv.URL, exeDir: exeDir})
	if primaryOnly.Error != "" || primaryOnly.Latest == nil || primaryOnly.Latest.Source != "official" {
		t.Fatalf("expected official mirror result, got %+v", primaryOnly)
	}
	if ghHits != 0 {
		t.Fatalf("official mirror matched atom latest, but GitHub API was hit %d times", ghHits)
	}

	// 场景 2：仓库刚发 v2.8.1 而 CF 镜像仍停留在 v2.8.0 → Atom 秒级感知后按需拉一次 GitHub API 对齐仓库
	stale := checkReleases(context.Background(), CheckOptions{CurrentVersion: "2.8.0"},
		checkEndpoints{primaryURL: officialSrv.URL, atomURL: atomNewer.URL, fallbackURL: ghSrv.URL, exeDir: exeDir})
	if !stale.HasUpdate || stale.Latest == nil || stale.Latest.Version != "2.8.1" {
		t.Fatalf("stale mirror hid newer stable GitHub release: %+v", stale)
	}
	if ghHits != 1 {
		t.Fatalf("expected exactly 1 GitHub API fetch when atom reports newer release, got %d", ghHits)
	}

	if err := os.WriteFile(filepath.Join(exeDir, "uninstall.exe"), []byte("mz"), 0o644); err != nil {
		t.Fatal(err)
	}
	fbRes := checkReleases(context.Background(), CheckOptions{
		CurrentVersion: "2.8.0",
	}, checkEndpoints{
		primaryURL:      brokenPrimary.URL,
		fallbackURL:     ghSrv.URL,
		downloadBaseURL: OfficialDownloadCDN,
		exeDir:          exeDir,
	})
	if fbRes.Error != "" || !fbRes.HasUpdate || fbRes.Latest == nil || fbRes.Latest.Source != "github" || fbRes.Latest.Version != "2.8.1" {
		t.Fatalf("expected github fallback v2.8.1, got %+v", fbRes)
	}
	if fbRes.InstallMode != InstallModeInstaller || fbRes.SelectedAsset == nil || fbRes.SelectedAsset.SHA256 != "deadbeef" {
		t.Fatalf("expected installer setup exe with sha256, got mode=%q asset=%+v", fbRes.InstallMode, fbRes.SelectedAsset)
	}

	// 双源均失败
	errRes := checkReleases(context.Background(), CheckOptions{CurrentVersion: "2.8.0"}, checkEndpoints{
		primaryURL:  brokenPrimary.URL,
		fallbackURL: brokenPrimary.URL,
		exeDir:      exeDir,
	})
	if errRes.HasUpdate || errRes.Error == "" {
		t.Fatalf("expected error when both sources fail, got %+v", errRes)
	}
}

func TestDetectInstallModeAndSelectAsset(t *testing.T) {
	dir := t.TempDir()
	if got := DetectInstallModeInDir(dir); got != InstallModePortable {
		t.Fatalf("empty dir mode = %q, want portable", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "uninstall.exe"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := DetectInstallModeInDir(dir); got != InstallModeInstaller {
		t.Fatalf("dir with uninstall.exe mode = %q, want installer", got)
	}

	rel := ReleaseInfo{
		Tag: "v2.8.0",
		Assets: []ReleaseAsset{
			{Name: "YunGet-2.8.0-windows-x64-portable.zip", URL: "https://example.com/p.zip"},
			{Name: "YunGet-2.8.0-x64-Setup.exe", URL: "https://example.com/s.exe"},
		},
	}
	if a := SelectAsset(rel, InstallModeInstaller); a == nil || a.Name != "YunGet-2.8.0-x64-Setup.exe" {
		t.Fatalf("SelectAsset(installer) = %+v", a)
	}
	if a := SelectAsset(rel, InstallModePortable); a == nil || a.Name != "YunGet-2.8.0-windows-x64-portable.zip" {
		t.Fatalf("SelectAsset(portable) = %+v", a)
	}
}

func TestDownloadAndVerifySuccessAndTamperRejection(t *testing.T) {
	payload := []byte("YunGet-Binary-Update-Payload-Content-1234567890")
	sum := sha256.Sum256(payload)
	expectedUpper := strings.ToUpper(hex.EncodeToString(sum[:]))

	failFirst := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer failFirst.Close()

	goodSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer goodSrv.Close()

	ver := "test-2.8.99-pass"
	asset := ReleaseAsset{
		Name:   "YunGet-2.8.99-windows-x64-portable.zip",
		Size:   int64(len(payload)),
		SHA256: expectedUpper,
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join(os.TempDir(), "yunget-updates", ver))
	})

	var stages []string
	outPath, err := DownloadAndVerify(
		context.Background(),
		ver,
		asset,
		[]string{failFirst.URL, goodSrv.URL},
		"",
		func(p DownloadProgress) {
			stages = append(stages, p.Stage)
		},
	)
	if err != nil {
		t.Fatalf("DownloadAndVerify failed: %v", err)
	}
	gotData, err := os.ReadFile(outPath)
	if err != nil || string(gotData) != string(payload) {
		t.Fatalf("downloaded file mismatch: err=%v len=%d", err, len(gotData))
	}
	if _, err := os.Stat(outPath + ".part"); !os.IsNotExist(err) {
		t.Fatalf(".part file should have been renamed away, stat err=%v", err)
	}
	if len(stages) == 0 || stages[len(stages)-1] != "completed" {
		t.Fatalf("expected completed stage, got %#v", stages)
	}

	// 篡改 SHA-256 应拦截并清理 .part 文件
	badAsset := ReleaseAsset{
		Name:   "YunGet-2.8.99-tampered.zip",
		Size:   int64(len(payload)),
		SHA256: strings.Repeat("0", 64),
	}
	badVer := "test-2.8.99-bad"
	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join(os.TempDir(), "yunget-updates", badVer))
	})
	if _, err := DownloadAndVerify(context.Background(), badVer, badAsset, []string{goodSrv.URL}, "", nil); err == nil {
		t.Fatal("expected SHA-256 mismatch error")
	}
	partPath := filepath.Join(os.TempDir(), "yunget-updates", badVer, badAsset.Name+".part")
	if _, err := os.Stat(partPath); !os.IsNotExist(err) {
		t.Fatalf("tampered .part file MUST be deleted, stat err=%v", err)
	}
}

func TestExtractZipSafeRejectsZipSlipAndAcceptsValidPortable(t *testing.T) {
	tmp := t.TempDir()

	// 构造含 ../escape.txt 的恶意 ZIP
	slipZip := filepath.Join(tmp, "slip.zip")
	if err := writeTestZip(slipZip, map[string]string{
		"YunGet.exe":    "ok",
		"../escape.txt": "evil",
	}); err != nil {
		t.Fatal(err)
	}
	destSlip := filepath.Join(tmp, "dest-slip")
	if err := ExtractZipSafe(slipZip, destSlip); err == nil || !strings.Contains(err.Error(), "ZipSlip") {
		t.Fatalf("expected ZipSlip error, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "escape.txt")); !os.IsNotExist(err) {
		t.Fatal("ZipSlip wrote file outside destination directory")
	}

	// 合法便携包解压与 Windows 应用脚本生成检查
	goodZip := filepath.Join(tmp, "portable.zip")
	if err := writeTestZip(goodZip, map[string]string{
		"YunGet.exe":      "binary",
		"data/readme.txt": "hello",
	}); err != nil {
		t.Fatal(err)
	}
	destGood := filepath.Join(tmp, "dest-good")
	if err := ExtractZipSafe(goodZip, destGood); err != nil {
		t.Fatalf("ExtractZipSafe valid zip failed: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(destGood, "YunGet.exe")); err != nil || string(b) != "binary" {
		t.Fatalf("expected YunGet.exe extracted, err=%v", err)
	}
}

func TestCheckOfficialWebsiteReleasesObjectFormat(t *testing.T) {
	// 1:1 对齐真实 website/data/releases.json 结构（latest 为对象且含 downloads/sha256）
	realWebsiteJSON := `{
  "repo": "jiayuxuan123/YunGet",
  "latest": {
    "tag": "v2.7.55",
    "name": "YunGet v2.7.55",
    "published": "2026-12-01T08:14:21Z",
    "prerelease": false,
    "url": "https://github.com/jiayuxuan123/YunGet/releases/tag/v2.7.55",
    "summary": "YunGet v2.7.55（双端 17 大网盘协议与登录系统全面升级）",
    "assets": [
      {
        "name": "app-arm64-v8a-release.apk",
        "size": 14871726,
        "url": "https://github.com/jiayuxuan123/YunGet/releases/download/v2.7.55/app-arm64-v8a-release.apk",
        "downloads": 0,
        "sha256": "349546b350fbf5e25c4f439bb55eaefe3d5f4b4e510573dceb12907ef6a665c8"
      },
      {
        "name": "YunGet-2.7.55-windows-x64-portable.zip",
        "size": 20090970,
        "url": "https://github.com/jiayuxuan123/YunGet/releases/download/v2.7.55/YunGet-2.7.55-windows-x64-portable.zip",
        "downloads": 0,
        "sha256": "b3ceb164def2b8b3730472ea9a1cd6eda54b14f965cd1ff943a72df8aa96fc2a"
      },
      {
        "name": "YunGet-2.7.55-x64-Setup.exe",
        "size": 14885949,
        "url": "https://github.com/jiayuxuan123/YunGet/releases/download/v2.7.55/YunGet-2.7.55-x64-Setup.exe",
        "downloads": 0,
        "sha256": "5ab430960c84d144a76f998eaaeefa0d9b1c1cdddc045263d425c6e1ad57cf99"
      }
    ]
  },
  "releases": [
    {
      "tag": "v2.7.55",
      "name": "YunGet v2.7.55",
      "published": "2026-12-01T08:14:21Z",
      "prerelease": false,
      "url": "https://github.com/jiayuxuan123/YunGet/releases/tag/v2.7.55",
      "summary": "YunGet v2.7.55（双端 17 大网盘协议与登录系统全面升级）",
      "assets": [
        {
          "name": "YunGet-2.7.55-windows-x64-portable.zip",
          "size": 20090970,
          "url": "https://github.com/jiayuxuan123/YunGet/releases/download/v2.7.55/YunGet-2.7.55-windows-x64-portable.zip",
          "downloads": 0,
          "sha256": "b3ceb164def2b8b3730472ea9a1cd6eda54b14f965cd1ff943a72df8aa96fc2a"
        },
        {
          "name": "YunGet-2.7.55-x64-Setup.exe",
          "size": 14885949,
          "url": "https://github.com/jiayuxuan123/YunGet/releases/download/v2.7.55/YunGet-2.7.55-x64-Setup.exe",
          "downloads": 0,
          "sha256": "5ab430960c84d144a76f998eaaeefa0d9b1c1cdddc045263d425c6e1ad57cf99"
        }
      ]
    }
  ]
}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(realWebsiteJSON))
	}))
	defer srv.Close()

	// 便携版检查
	portableDir := t.TempDir()
	res := checkReleases(context.Background(), CheckOptions{
		CurrentVersion: "2.7.54",
	}, checkEndpoints{
		primaryURL:      srv.URL,
		downloadBaseURL: OfficialDownloadCDN,
		exeDir:          portableDir,
	})
	if res.Error != "" || !res.HasUpdate || res.Latest == nil || res.Latest.Version != "2.7.55" || res.Latest.Source != "official" {
		t.Fatalf("unexpected real releases.json portable result: %+v", res)
	}
	if res.SelectedAsset == nil || res.SelectedAsset.Name != "YunGet-2.7.55-windows-x64-portable.zip" || res.SelectedAsset.SHA256 == "" {
		t.Fatalf("expected portable asset with sha256, got %+v", res.SelectedAsset)
	}

	// 安装版检查
	instDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(instDir, "uninstall.exe"), []byte("mz"), 0o644); err != nil {
		t.Fatal(err)
	}
	instRes := checkReleases(context.Background(), CheckOptions{
		CurrentVersion: "2.7.54",
	}, checkEndpoints{
		primaryURL:      srv.URL,
		downloadBaseURL: OfficialDownloadCDN,
		exeDir:          instDir,
	})
	if instRes.Error != "" || !instRes.HasUpdate || instRes.SelectedAsset == nil || instRes.SelectedAsset.Name != "YunGet-2.7.55-x64-Setup.exe" {
		t.Fatalf("expected Setup.exe selected for installer mode, got %+v", instRes.SelectedAsset)
	}

	// 仅 latest 对象、releases 为空数组也应正常兜底解析
	onlyLatestSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"repo":"jiayuxuan123/YunGet","latest":{"tag":"v2.7.56","prerelease":false,"assets":[{"name":"YunGet-2.7.56-windows-x64-portable.zip","url":"https://example.com/p.zip","sha256":"abc123"}]},"releases":[]}`))
	}))
	defer onlyLatestSrv.Close()
	onlyRes := checkReleases(context.Background(), CheckOptions{
		CurrentVersion: "2.7.55",
	}, checkEndpoints{
		primaryURL:      onlyLatestSrv.URL,
		downloadBaseURL: OfficialDownloadCDN,
		exeDir:          portableDir,
	})
	if onlyRes.Error != "" || !onlyRes.HasUpdate || onlyRes.Latest == nil || onlyRes.Latest.Version != "2.7.56" {
		t.Fatalf("expected latest object fallback when releases is empty, got %+v", onlyRes)
	}
}

func writeTestZip(path string, files map[string]string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			_ = zw.Close()
			return err
		}
		if _, err := w.Write([]byte(content)); err != nil {
			_ = zw.Close()
			return err
		}
	}
	return zw.Close()
}
