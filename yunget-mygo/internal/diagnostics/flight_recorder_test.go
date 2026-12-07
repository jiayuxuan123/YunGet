package diagnostics

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type fakeTimeoutNetErr struct{}

func (fakeTimeoutNetErr) Error() string   { return "i/o timeout" }
func (fakeTimeoutNetErr) Timeout() bool   { return true }
func (fakeTimeoutNetErr) Temporary() bool { return true }

type mockTracker struct {
	mu     sync.Mutex
	events []struct {
		name  string
		props map[string]any
	}
}

func (m *mockTracker) Track(event string, props map[string]any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make(map[string]any, len(props))
	for k, v := range props {
		cp[k] = v
	}
	m.events = append(m.events, struct {
		name  string
		props map[string]any
	}{name: event, props: cp})
}

func TestFlightRecorderRingBufferCapacityAndSanitization(t *testing.T) {
	fr := NewFlightRecorder(5)
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				fr.Record(FlightEvent{
					Kind:   EventHTTPErr,
					Host:   "https://user:pass@pan.quark.cn:443/secret/file.zip?cookie=abc",
					Stage:  "http_wire",
					Error:  fmt.Sprintf("err_%d_%d", id, i),
					Source: "",
				})
			}
		}(g)
	}
	wg.Wait()

	snap := fr.Snapshot()
	if len(snap) != 5 {
		t.Fatalf("expected fixed ring capacity 5, got %d", len(snap))
	}
	for _, ev := range snap {
		if ev.Host != "pan.quark.cn" {
			t.Fatalf("expected sanitized host pan.quark.cn, got %q", ev.Host)
		}
		if ev.Source != "quark" {
			t.Fatalf("expected inferred source quark, got %q", ev.Source)
		}
		if strings.Contains(ev.Host, "pass") || strings.Contains(ev.Host, "cookie") || strings.Contains(ev.Host, "file.zip") {
			t.Fatalf("sensitive info leaked in host: %q", ev.Host)
		}
	}
}

func TestWrapRoundTripperClassificationAndSlowRequest(t *testing.T) {
	cases := []struct {
		name       string
		url        string
		respStatus int
		respErr    error
		elapsed    time.Duration
		wantKind   string
		wantSource string
		wantError  string
		wantStatus int
	}{
		{
			name:       "timeout",
			url:        "https://pan.quark.cn/file?token=secret",
			respErr:    context.DeadlineExceeded,
			elapsed:    500 * time.Millisecond,
			wantKind:   EventHTTPErr,
			wantSource: "quark",
			wantError:  "timeout",
		},
		{
			name:       "net_timeout",
			url:        "https://pan.baidu.com/api",
			respErr:    fakeTimeoutNetErr{},
			elapsed:    1 * time.Second,
			wantKind:   EventHTTPErr,
			wantSource: "baidu",
			wantError:  "timeout",
		},
		{
			name:       "dns",
			url:        "https://pan.xunlei.com/dl",
			respErr:    &net.DNSError{Err: "no such host", Name: "pan.xunlei.com"},
			elapsed:    100 * time.Millisecond,
			wantKind:   EventHTTPErr,
			wantSource: "xunlei",
			wantError:  "dns",
		},
		{
			name:       "tls",
			url:        "https://wwi.lanzouo.com/s/abc",
			respErr:    x509.CertificateInvalidError{Reason: x509.Expired},
			elapsed:    200 * time.Millisecond,
			wantKind:   EventHTTPErr,
			wantSource: "lanzou",
			wantError:  "tls",
		},
		{
			name:       "eof",
			url:        "https://api.github.com/repos",
			respErr:    io.ErrUnexpectedEOF,
			elapsed:    200 * time.Millisecond,
			wantKind:   EventHTTPErr,
			wantSource: "github",
			wantError:  "eof",
		},
		{
			name:       "reset",
			url:        "https://community.yunget.yunl.us.ci/api/posts",
			respErr:    errors.New("read tcp: connection reset by peer"),
			elapsed:    200 * time.Millisecond,
			wantKind:   EventHTTPErr,
			wantSource: "community",
			wantError:  "reset",
		},
		{
			name:       "http_502",
			url:        "https://yunget.yunl.us.ci/assets/releases.json",
			respStatus: http.StatusBadGateway,
			elapsed:    300 * time.Millisecond,
			wantKind:   EventHTTPErr,
			wantSource: "update",
			wantError:  "http_502",
			wantStatus: 502,
		},
		{
			name:       "http_429",
			url:        "https://pan.quark.cn/share",
			respStatus: http.StatusTooManyRequests,
			elapsed:    100 * time.Millisecond,
			wantKind:   EventHTTPErr,
			wantSource: "quark",
			wantError:  "http_429",
			wantStatus: 429,
		},
		{
			name:       "http_504_maps_to_5xx",
			url:        "https://example.org/data",
			respStatus: http.StatusGatewayTimeout,
			elapsed:    100 * time.Millisecond,
			wantKind:   EventHTTPErr,
			wantSource: "other",
			wantError:  "http_5xx",
			wantStatus: 504,
		},
		{
			name:       "slow_8s",
			url:        "https://pan.quark.cn/list?cookie=hidden",
			respStatus: http.StatusOK,
			elapsed:    8500 * time.Millisecond,
			wantKind:   EventHTTPSlow,
			wantSource: "quark",
			wantError:  "slow_http",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got []FlightEvent
			cur := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
			calls := 0
			base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if tc.respErr != nil {
					return nil, tc.respErr
				}
				return &http.Response{
					StatusCode: tc.respStatus,
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			})
			rt := WrapRoundTripper(base, func(ev FlightEvent) {
				got = append(got, ev)
			}).(*anomalyRoundTripper)
			rt.nowFn = func() time.Time {
				calls++
				if calls == 1 {
					return cur
				}
				return cur.Add(tc.elapsed)
			}

			req, _ := http.NewRequest(http.MethodGet, tc.url, nil)
			_, _ = rt.RoundTrip(req)

			if len(got) != 1 {
				t.Fatalf("expected 1 anomaly event, got %d (%+v)", len(got), got)
			}
			ev := got[0]
			if ev.Kind != tc.wantKind || ev.Source != tc.wantSource || ev.Error != tc.wantError || ev.HTTPStatus != tc.wantStatus {
				t.Fatalf("unexpected event: got=%+v want kind=%s src=%s err=%s status=%d",
					ev, tc.wantKind, tc.wantSource, tc.wantError, tc.wantStatus)
			}
			if ev.Stage != "http_wire" {
				t.Fatalf("expected stage=http_wire, got %q", ev.Stage)
			}
		})
	}

	// 验证正常 200 且耗时 <=8s 不会误报
	var cleanEvents []FlightEvent
	rtClean := WrapRoundTripper(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ok"))}, nil
	}), func(ev FlightEvent) {
		cleanEvents = append(cleanEvents, ev)
	})
	req, _ := http.NewRequest(http.MethodGet, "https://pan.quark.cn/ok", nil)
	if _, err := rtClean.RoundTrip(req); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(cleanEvents) != 0 {
		t.Fatalf("expected 0 anomalies on fast 200 OK, got %+v", cleanEvents)
	}
}

func TestBlackboxQuotaGateBurstDedupAndPriorityCap(t *testing.T) {
	baseTime := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	t.Run("http_anomaly_3_hits_threshold_and_5m_dedup", func(t *testing.T) {
		gate := NewBlackboxQuotaGate()
		// 前 2 次偶发抖动必须拦截
		if gate.Admit("http_anomaly", "quark", "http_wire", "http_502", 502, baseTime) {
			t.Fatal("1st http_anomaly hit should be suppressed")
		}
		if gate.Admit("http_anomaly", "quark", "http_wire", "http_502", 502, baseTime.Add(30*time.Second)) {
			t.Fatal("2nd http_anomaly hit should be suppressed")
		}
		// 第 3 次在 2 分钟内累计命中 -> 放行 1 次
		if !gate.Admit("http_anomaly", "quark", "http_wire", "http_502", 502, baseTime.Add(60*time.Second)) {
			t.Fatal("3rd http_anomaly hit within 2m should be admitted")
		}
		// 5 分钟窗口内继续出现 -> 去重合并拦截
		for i := 1; i <= 4; i++ {
			ts := baseTime.Add(time.Duration(60+i*10) * time.Second)
			if gate.Admit("http_anomaly", "quark", "http_wire", "http_502", 502, ts) {
				t.Fatalf("duplicate http_anomaly within 5m should be deduped (iter=%d)", i)
			}
		}
		// 超过 5 分钟窗口后，重新累计 3 次可再次放行 1 次
		after5m := baseTime.Add(6*time.Minute + 5*time.Second)
		if gate.Admit("http_anomaly", "quark", "http_wire", "http_502", 502, after5m) {
			t.Fatal("expected fresh 2m burst count after 5m")
		}
		if gate.Admit("http_anomaly", "quark", "http_wire", "http_502", 502, after5m.Add(5*time.Second)) {
			t.Fatal("expected 2nd hit suppressed after 5m")
		}
		if !gate.Admit("http_anomaly", "quark", "http_wire", "http_502", 502, after5m.Add(10*time.Second)) {
			t.Fatal("expected 3rd hit admitted after 5m dedup expiry")
		}
	})

	t.Run("task_anomaly_5m_dedup", func(t *testing.T) {
		gate := NewBlackboxQuotaGate()
		if !gate.Admit("task_anomaly", "baidu", "watchdog", "stuck_99", 0, baseTime) {
			t.Fatal("first task_anomaly should be admitted")
		}
		if gate.Admit("task_anomaly", "baidu", "watchdog", "stuck_99", 0, baseTime.Add(4*time.Minute)) {
			t.Fatal("same tuple within 5m should be deduped")
		}
		if !gate.Admit("task_anomaly", "baidu", "watchdog", "zero_progress", 0, baseTime.Add(4*time.Minute)) {
			t.Fatal("different error tuple should be admitted")
		}
		if !gate.Admit("task_anomaly", "baidu", "watchdog", "stuck_99", 0, baseTime.Add(5*time.Minute+time.Second)) {
			t.Fatal("same tuple after 5m should be admitted")
		}
	})

	t.Run("24h_30_hard_cap_with_priority_retention", func(t *testing.T) {
		gate := NewBlackboxQuotaGate()
		admittedHTTP := 0
		for i := 0; i < 30; i++ {
			errCode := fmt.Sprintf("http_5%02d", i)
			ts := baseTime.Add(time.Duration(i) * time.Second)
			_ = gate.Admit("http_anomaly", "quark", "http_wire", errCode, 502, ts)
			_ = gate.Admit("http_anomaly", "quark", "http_wire", errCode, 502, ts.Add(100*time.Millisecond))
			if gate.Admit("http_anomaly", "quark", "http_wire", errCode, 502, ts.Add(200*time.Millisecond)) {
				admittedHTTP++
			}
		}
		if admittedHTTP != 20 {
			t.Fatalf("expected http_anomaly capped at 20 to preserve high-priority headroom, got %d", admittedHTTP)
		}

		// 高优先级事件仍必须能写入剩余 10 条配额（5 条 task_anomaly + 3 条 ui_freeze + 2 条 app_crash）
		for i := 0; i < 6; i++ {
			ok := gate.Admit("task_anomaly", "baidu", "watchdog", fmt.Sprintf("e_%d", i), 0, baseTime.Add(time.Minute))
			if i < 5 && !ok {
				t.Fatalf("task_anomaly #%d should be admitted within reserved quota", i)
			}
			if i == 5 && ok {
				t.Fatal("task_anomaly should leave ui_freeze/app_crash headroom")
			}
		}
		for i := 0; i < 4; i++ {
			ok := gate.Admit("ui_freeze", "unknown", "ui", fmt.Sprintf("f_%d", i), 0, baseTime.Add(2*time.Minute))
			if i < 3 && !ok {
				t.Fatalf("ui_freeze #%d should be admitted within reserved quota", i)
			}
			if i == 3 && ok {
				t.Fatal("ui_freeze should leave app_crash headroom")
			}
		}
		for i := 0; i < 3; i++ {
			ok := gate.Admit("app_crash", "unknown", "startup", fmt.Sprintf("c_%d", i), 0, baseTime.Add(3*time.Minute))
			if i < 2 && !ok {
				t.Fatalf("app_crash #%d should be admitted up to 30 hard cap", i)
			}
			if i == 2 && ok {
				t.Fatal("31st event must be rejected by 24h 30-event hard cap")
			}
		}
		if got := gate.SentCount24h(baseTime.Add(4 * time.Minute)); got != 30 {
			t.Fatalf("expected exactly 30 events in 24h window, got %d", got)
		}

		// 超过 24 小时后配额恢复
		if !gate.Admit("app_crash", "unknown", "startup", "after_24h", 0, baseTime.Add(24*time.Hour+time.Minute)) {
			t.Fatal("expected quota restored after 24h")
		}
	})
}

func TestTaskAnomalyDetectorInvariants(t *testing.T) {
	t0 := time.Date(2026, 12, 2, 14, 0, 0, 0, time.UTC)

	t.Run("stuck_99", func(t *testing.T) {
		det := NewTaskAnomalyDetector()
		snap := TaskWatchSnapshot{
			ID:         "t-99",
			Source:     "quark",
			Host:       "dl.quark.cn",
			State:      turbodl.StateTransferring,
			TotalBytes: 1000,
			Downloaded: 990,
		}
		if evs := det.Inspect([]TaskWatchSnapshot{snap}, t0); len(evs) != 0 {
			t.Fatalf("expected no alert on initial observation, got %+v", evs)
		}
		if evs := det.Inspect([]TaskWatchSnapshot{snap}, t0.Add(20*time.Second)); len(evs) != 0 {
			t.Fatalf("expected no stuck_99 before 30s, got %+v", evs)
		}
		// 20s 时 bytes 未增长尚未触发 zero_progress(25s)；30s 时触发 stuck_99（同时 zero_progress 在 25s+）
		snap.Downloaded = 995 // 推进一点字节以单独验证 stuck_99（>=99% 未完成超过 30s）
		evs := det.Inspect([]TaskWatchSnapshot{snap}, t0.Add(31*time.Second))
		foundStuck99 := false
		for _, ev := range evs {
			if ev.Error == "stuck_99" && ev.Stage == "watchdog" && ev.Source == "quark" {
				foundStuck99 = true
			}
		}
		if !foundStuck99 {
			t.Fatalf("expected stuck_99 after >=30s at >=99%%, got %+v", evs)
		}
	})

	t.Run("zero_progress", func(t *testing.T) {
		det := NewTaskAnomalyDetector()
		snap := TaskWatchSnapshot{
			ID:         "t-zp",
			Source:     "baidu",
			State:      turbodl.StateTransferring,
			TotalBytes: 10000,
			Downloaded: 1000,
		}
		_ = det.Inspect([]TaskWatchSnapshot{snap}, t0)
		// 15s 内有进展，重置计时
		snap.Downloaded = 2000
		if evs := det.Inspect([]TaskWatchSnapshot{snap}, t0.Add(15*time.Second)); len(evs) != 0 {
			t.Fatalf("expected no zero_progress when bytes grow, got %+v", evs)
		}
		// 45s 无增长仍不触发（等待 45s 自动恢复窗口结束）
		if evs := det.Inspect([]TaskWatchSnapshot{snap}, t0.Add(60*time.Second)); len(evs) != 0 {
			t.Fatalf("expected no zero_progress at 45s (<65s), got %+v", evs)
		}
		// >=65s 无增长触发 zero_progress
		evs := det.Inspect([]TaskWatchSnapshot{snap}, t0.Add(81*time.Second))
		if len(evs) != 1 || evs[0].Error != "zero_progress" || evs[0].Stage != "watchdog" {
			t.Fatalf("expected zero_progress after >=65s, got %+v", evs)
		}
	})

	t.Run("retry_loop", func(t *testing.T) {
		det := NewTaskAnomalyDetector()
		// 60s 内失败 3 次（含快速轮询失败或跨状态转移）
		if evs := det.ObserveFailure("t-retry", "xunlei", "dl.xunlei.com", t0); len(evs) != 0 {
			t.Fatalf("1st failure should not trigger retry_loop: %+v", evs)
		}
		if evs := det.ObserveFailure("t-retry", "xunlei", "dl.xunlei.com", t0.Add(20*time.Second)); len(evs) != 0 {
			t.Fatalf("2nd failure should not trigger retry_loop: %+v", evs)
		}
		evs := det.ObserveFailure("t-retry", "xunlei", "dl.xunlei.com", t0.Add(45*time.Second))
		if len(evs) != 1 || evs[0].Error != "retry_loop" || evs[0].Source != "xunlei" || evs[0].Stage != "watchdog" {
			t.Fatalf("expected retry_loop on 3rd failure within 60s, got %+v", evs)
		}

		// 超过 60s 窗口分散失败不触发
		det2 := NewTaskAnomalyDetector()
		_ = det2.ObserveFailure("t-slow-fail", "quark", "", t0)
		_ = det2.ObserveFailure("t-slow-fail", "quark", "", t0.Add(40*time.Second))
		if evs := det2.ObserveFailure("t-slow-fail", "quark", "", t0.Add(75*time.Second)); len(evs) != 0 {
			t.Fatalf("failures spread >60s apart should not trigger retry_loop, got %+v", evs)
		}
	})
}

func TestReportFlightEventEndToEnd(t *testing.T) {
	fr := NewFlightRecorder(10)
	gate := NewBlackboxQuotaGate()
	tracker := &mockTracker{}
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)

	ev := FlightEvent{
		Time:       now,
		Kind:       EventTaskAnomaly,
		Source:     "quark",
		Host:       "dl.quark.cn",
		Stage:      "watchdog",
		Error:      "stuck_99",
		DurBucket:  ">=30s",
	}
	if !ReportFlightEvent(fr, gate, tracker, ev) {
		t.Fatal("expected ReportFlightEvent to admit and track task_anomaly")
	}
	if len(fr.Snapshot()) != 1 {
		t.Fatalf("expected 1 recorded event in ring buffer")
	}
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	if len(tracker.events) != 1 {
		t.Fatalf("expected 1 tracked analytics event, got %d", len(tracker.events))
	}
	got := tracker.events[0]
	if got.name != "task_anomaly" || got.props["source"] != "quark" || got.props["stage"] != "watchdog" || got.props["error"] != "stuck_99" {
		t.Fatalf("unexpected analytics payload: %+v", got)
	}
	if _, hasHost := got.props["host"]; hasHost {
		t.Fatalf("analytics payload must not leak host field")
	}
}
