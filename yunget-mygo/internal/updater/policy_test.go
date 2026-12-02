package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestFetchVersionPolicyAllStatuses(t *testing.T) {
	statuses := []string{
		PolicyStatusOK,
		PolicyStatusOptional,
		PolicyStatusWarn,
		PolicyStatusRestrict,
		PolicyStatusBlock,
		PolicyStatusRetire,
	}

	for _, st := range statuses {
		st := st
		t.Run(st, func(t *testing.T) {
			var gotPlat, gotVer, gotSeed, hdrPlat, hdrVer string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/version-policy" {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				gotPlat = r.URL.Query().Get("platform")
				gotVer = r.URL.Query().Get("version")
				gotSeed = r.URL.Query().Get("seed")
				hdrPlat = r.Header.Get("X-YunGet-Platform")
				hdrVer = r.Header.Get("X-YunGet-Version")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":            st,
					"title":             "发现重要安全修复更新",
					"message":           "请升级至安全版本",
					"targetVersion":     "2.9.0",
					"downloadUrl":       "https://yunget.yunl.us.ci/download/",
					"allowBackupExport": true,
					"ttlSeconds":        600,
				})
			}))
			defer srv.Close()

			v := FetchVersionPolicy(context.Background(), srv.Client(), srv.URL, "2.8.0", "seed-xyz")
			if gotPlat != "windows" || gotVer != "2.8.0" || gotSeed != "seed-xyz" {
				t.Fatalf("unexpected query params: platform=%q version=%q seed=%q", gotPlat, gotVer, gotSeed)
			}
			if hdrPlat != "windows" || hdrVer != "2.8.0" {
				t.Fatalf("unexpected headers: X-YunGet-Platform=%q X-YunGet-Version=%q", hdrPlat, hdrVer)
			}
			if v.Status != st || v.Title != "发现重要安全修复更新" || v.TargetVersion != "2.9.0" || !v.AllowBackupExport || v.TTLSeconds != 600 {
				t.Fatalf("unexpected verdict for %s: %+v", st, v)
			}
		})
	}
}

func TestFetchVersionPolicyFailOpen(t *testing.T) {
	// 1. 非 200 状态降级为 ok
	srv502 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv502.Close()
	if v := FetchVersionPolicy(context.Background(), srv502.Client(), srv502.URL, "2.8.0", "s1"); v.Status != PolicyStatusOK || !v.AllowBackupExport {
		t.Fatalf("expected fail-open ok on 502, got %+v", v)
	}

	// 2. 非法 JSON 降级为 ok
	srvBadJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{not-json`))
	}))
	defer srvBadJSON.Close()
	if v := FetchVersionPolicy(context.Background(), srvBadJSON.Client(), srvBadJSON.URL, "2.8.0", "s1"); v.Status != PolicyStatusOK {
		t.Fatalf("expected fail-open ok on invalid JSON, got %+v", v)
	}

	// 3. 未知 status 降级为 ok
	srvUnknown := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"unknown_level","ttlSeconds":10}`))
	}))
	defer srvUnknown.Close()
	if v := FetchVersionPolicy(context.Background(), srvUnknown.Client(), srvUnknown.URL, "2.8.0", "s1"); v.Status != PolicyStatusOK {
		t.Fatalf("expected fail-open ok on unknown status, got %+v", v)
	}

	// 4. 超时 / 网络错误降级为 ok
	srvSlow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		_, _ = w.Write([]byte(`{"status":"block"}`))
	}))
	defer srvSlow.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if v := FetchVersionPolicy(ctx, srvSlow.Client(), srvSlow.URL, "2.8.0", "s1"); v.Status != PolicyStatusOK {
		t.Fatalf("expected fail-open ok on timeout, got %+v", v)
	}

	if v := FetchVersionPolicy(context.Background(), nil, "http://127.0.0.1:1", "2.8.0", "s1"); v.Status != PolicyStatusOK {
		t.Fatalf("expected fail-open ok on connection refused, got %+v", v)
	}
}

func TestFetchVersionPolicyProxyClientPassthrough(t *testing.T) {
	var proxyHits atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		if r.Header.Get("X-YunGet-Platform") != "windows" || r.Header.Get("X-YunGet-Version") != "2.8.1" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"status":"warn","title":"安全修复更新","message":"请及时更新","targetVersion":"2.8.2","downloadUrl":"https://yunget.yunl.us.ci/download/","ttlSeconds":900}`))
	}))
	defer proxySrv.Close()

	cl, err := NewPolicyHTTPClient(proxySrv.URL, "", 5*time.Second)
	if err != nil {
		t.Fatalf("NewPolicyHTTPClient failed: %v", err)
	}
	v := FetchVersionPolicy(context.Background(), cl, "http://policy.invalid", "2.8.1", "seed-proxy")
	if proxyHits.Load() != 1 {
		t.Fatalf("expected request to go through proxy client once, hits=%d", proxyHits.Load())
	}
	if v.Status != PolicyStatusWarn || v.TargetVersion != "2.8.2" || v.TTLSeconds != 900 {
		t.Fatalf("unexpected verdict via proxy: %+v", v)
	}
}
