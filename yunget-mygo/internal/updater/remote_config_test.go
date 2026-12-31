package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidatePublicHTTPSURL(t *testing.T) {
	if !ValidatePublicHTTPSURL("https://community.yunget.yunl.us.ci/api/remote-config") {
		t.Fatal("expected public https domain to be allowed")
	}
	for _, bad := range []string{
		"",
		"http://yunget.yunl.us.ci/a.ygdp",
		"https://localhost/a.ygdp",
		"https://127.0.0.1/a.ygdp",
		"https://10.0.0.1/a.ygdp",
		"https://172.16.5.4/a.ygdp",
		"https://192.168.1.9/a.ygdp",
		"https://169.254.169.254/latest",
		"https://[::1]/a.ygdp",
		"https://[fc00::1]/a.ygdp",
		"https://[fe80::1]/a.ygdp",
		"https://user:pass@yunget.yunl.us.ci/a.ygdp",
	} {
		if ValidatePublicHTTPSURL(bad) {
			t.Fatalf("expected %q to be rejected", bad)
		}
	}
}

func TestFetchRemoteConfigFailOpenAndSanitize(t *testing.T) {
	// 500 server -> Fail-Open
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer errSrv.Close()
	got := FetchRemoteConfig(context.Background(), errSrv.Client(), errSrv.URL, "27.01.01", "seed")
	if got.KillSwitch || got.Banner != nil || got.ActiveHotfix != nil || got.FestiveSkin.Mode != "auto" {
		t.Fatalf("expected default fail-open config, got %+v", got)
	}

	// Valid payload with malicious local URLs stripped
	sha := strings.Repeat("b", 64)
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(RemoteConfig{
			Revision:    5,
			TTLSeconds:  900,
			FestiveSkin: RemoteFestiveSkin{Mode: "force_newyear_day", BadgeText: "2027 元旦"},
			Banner: &RemoteBanner{
				ID:        "bn1",
				Tone:      "festive",
				Title:     "2027 元旦快乐",
				ActionURL: "https://127.0.0.1/evil",
			},
			Mirrors: RemoteMirrors{
				GitHubPrefixes: []string{"https://ghfast.top", "http://evil.example.com/"},
			},
			ActiveHotfix: &RemoteHotfix{
				ID:            "hf1",
				Title:         "修复小问题",
				Platform:      "windows",
				BaseVersion:   "27.01.01",
				TargetVersion: "27.01.02",
				DeltaURL:      "https://github.com/jiayuxuan123/YunGet/releases/download/v27.01.02/win.ygdp",
				DeltaSHA256:   sha,
				DeltaSize:     4096,
			},
		})
	}))
	defer okSrv.Close()
	rc := FetchRemoteConfig(context.Background(), okSrv.Client(), okSrv.URL, "27.01.01", "seed")
	if rc.Revision != 5 || rc.FestiveSkin.Mode != "force_newyear_day" {
		t.Fatalf("unexpected rc: %+v", rc)
	}
	if rc.Banner == nil || rc.Banner.ActionURL != "" {
		t.Fatalf("expected unsafe banner URL stripped, got %+v", rc.Banner)
	}
	if len(rc.Mirrors.GitHubPrefixes) != 1 || rc.Mirrors.GitHubPrefixes[0] != "https://ghfast.top/" {
		t.Fatalf("unexpected mirrors: %+v", rc.Mirrors.GitHubPrefixes)
	}
	chk := BuildHotfixCheckResult("27.01.01", rc.ActiveHotfix)
	if chk == nil || !chk.HasUpdate || chk.DeltaAsset == nil || chk.DeltaAsset.SHA256 != sha || chk.InstallMode != InstallModeSingleExe {
		t.Fatalf("unexpected CheckResult from hotfix: %+v", chk)
	}
	for _, current := range []string{"26.12.31", "27.01.02", "27.01.03"} {
		if BuildHotfixCheckResult(current, rc.ActiveHotfix) != nil {
			t.Fatalf("unexpected hotfix for %s", current)
		}
	}
	wrongPlatform := *rc.ActiveHotfix
	wrongPlatform.Platform = "android"
	if BuildHotfixCheckResult("27.01.01", &wrongPlatform) != nil {
		t.Fatal("Android hotfix offered on Windows")
	}
}
