package diagnostics

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
)

const (
	EventHTTPErr     = "HTTP_ERR"
	EventHTTPSlow    = "HTTP_SLOW"
	EventUIFreeze    = "UI_FREEZE"
	EventTaskAnomaly = "TASK_ANOMALY"
	EventPanic       = "PANIC"

	DefaultRecorderCapacity = 200
	DefaultSlowHTTPTimeout  = 8 * time.Second
	DefaultDailyQuota       = 30
	DefaultDedupWindow      = 5 * time.Minute
	DefaultHTTPBurstWindow  = 2 * time.Minute
	DefaultHTTPBurstMinHits = 3
)

// AnalyticsTracker 抽象匿名统计上报客户端，避免诊断包反向耦合具体实现。
type AnalyticsTracker interface {
	Track(event string, props map[string]any)
}

// FlightEvent 为单条脱敏黑匣子记录，仅包含安全元信息（绝不含文件名、完整 URL、账号或 Cookie）。
type FlightEvent struct {
	Time       time.Time `json:"time"`
	Kind       string    `json:"kind"`
	Source     string    `json:"source,omitempty"`
	Host       string    `json:"host,omitempty"`
	Stage      string    `json:"stage,omitempty"`
	Error      string    `json:"error,omitempty"`
	HTTPStatus int       `json:"httpStatus,omitempty"`
	DurBucket  string    `json:"durBucket,omitempty"`
}

// FlightRecorder 固定容量的线程安全环形黑匣子事件记录器。
type FlightRecorder struct {
	mu    sync.Mutex
	buf   []FlightEvent
	cap   int
	head  int
	count int
}

func NewFlightRecorder(capacity int) *FlightRecorder {
	if capacity <= 0 {
		capacity = DefaultRecorderCapacity
	}
	return &FlightRecorder{
		buf: make([]FlightEvent, capacity),
		cap: capacity,
	}
}

func (fr *FlightRecorder) Record(ev FlightEvent) {
	if fr == nil {
		return
	}
	if ev.Time.IsZero() {
		ev.Time = time.Now()
	}
	ev.Host = sanitizeHost(ev.Host)
	ev.Source = NormalizeSource(ev.Source, ev.Host)
	ev.Stage = sanitizeToken(ev.Stage, "unknown", 32)
	ev.Error = sanitizeToken(ev.Error, "unknown", 32)
	if ev.HTTPStatus < 400 || ev.HTTPStatus > 699 {
		ev.HTTPStatus = 0
	}
	ev.DurBucket = sanitizeToken(ev.DurBucket, "", 16)

	fr.mu.Lock()
	idx := (fr.head + fr.count) % fr.cap
	if fr.count == fr.cap {
		fr.buf[fr.head] = ev
		fr.head = (fr.head + 1) % fr.cap
	} else {
		fr.buf[idx] = ev
		fr.count++
	}
	fr.mu.Unlock()
}

func (fr *FlightRecorder) Snapshot() []FlightEvent {
	if fr == nil {
		return nil
	}
	fr.mu.Lock()
	defer fr.mu.Unlock()
	if fr.count == 0 {
		return nil
	}
	out := make([]FlightEvent, fr.count)
	for i := 0; i < fr.count; i++ {
		out[i] = fr.buf[(fr.head+i)%fr.cap]
	}
	return out
}

// FoldRecentAlerts 生成去重折叠后的黑匣子告警摘要行，用于社区脱敏诊断反馈。
func (fr *FlightRecorder) FoldRecentAlerts(maxGroups int) []string {
	events := fr.Snapshot()
	if len(events) == 0 {
		return nil
	}
	type foldedAlert struct {
		latestTime string
		key        string
		body       string
		count      int
	}
	var groups []foldedAlert
	byKey := make(map[string]int)
	for i := len(events) - 1; i >= 0; i-- {
		ev := events[i]
		key := fmt.Sprintf("%s|%s|%s|%s|%s|%d", ev.Kind, ev.Source, ev.Host, ev.Stage, ev.Error, ev.HTTPStatus)
		if idx, ok := byKey[key]; ok {
			groups[idx].count++
			continue
		}
		if maxGroups > 0 && len(groups) >= maxGroups {
			continue
		}
		var parts []string
		parts = append(parts, fmt.Sprintf("[%s/%s]", ev.Kind, ev.Stage))
		if ev.Source != "" && ev.Source != "unknown" {
			parts = append(parts, "src="+ev.Source)
		}
		if ev.Host != "" {
			parts = append(parts, "host="+ev.Host)
		}
		if ev.Error != "" {
			parts = append(parts, "err="+ev.Error)
		}
		if ev.HTTPStatus >= 400 {
			parts = append(parts, fmt.Sprintf("status=%d", ev.HTTPStatus))
		}
		if ev.DurBucket != "" {
			parts = append(parts, "dur="+ev.DurBucket)
		}
		byKey[key] = len(groups)
		groups = append(groups, foldedAlert{
			latestTime: ev.Time.Format("15:04:05"),
			key:        key,
			body:       strings.Join(parts, " "),
			count:      1,
		})
	}
	out := make([]string, 0, len(groups))
	for _, g := range groups {
		line := fmt.Sprintf("- [%s] %s", g.latestTime, g.body)
		if g.count > 1 {
			line += fmt.Sprintf(" [×%d]", g.count)
		}
		out = append(out, line)
	}
	return out
}

func sanitizeHost(raw string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil {
			s = strings.ToLower(strings.TrimSpace(u.Hostname()))
		}
	}
	if idx := strings.IndexAny(s, "/?#"); idx >= 0 {
		s = s[:idx]
	}
	if at := strings.LastIndex(s, "@"); at >= 0 {
		s = s[at+1:]
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

func sanitizeToken(raw, fallback string, maxLen int) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return fallback
	}
	if maxLen > 0 && len(s) > maxLen {
		s = s[:maxLen]
	}
	return s
}

// DurationBucket 将耗时映射为低基数耗时桶。
func DurationBucket(d time.Duration) string {
	switch {
	case d < 400*time.Millisecond:
		return "<400ms"
	case d < 2*time.Second:
		return "400ms-2s"
	case d < 8*time.Second:
		return "2s-8s"
	case d < 30*time.Second:
		return "8s-30s"
	default:
		return ">=30s"
	}
}

// SourceFromHost 根据脱敏 host 反推安全 source 枚举（绝不传原始 URL）。
func SourceFromHost(host string) string {
	h := sanitizeHost(host)
	if h == "" {
		return "unknown"
	}
	switch {
	case h == "community.yunget.yunl.us.ci":
		return "community"
	case h == "yunget.yunl.us.ci" || h == "dl.yunl.us.ci" || strings.HasSuffix(h, ".yunl.us.ci"):
		return "update"
	case h == "github.com" || strings.HasSuffix(h, ".github.com") || strings.HasSuffix(h, ".githubusercontent.com"):
		return "github"
	case h == "quark.cn" || strings.HasSuffix(h, ".quark.cn"):
		return "quark"
	case h == "baidu.com" || strings.HasSuffix(h, ".baidu.com") || strings.HasSuffix(h, ".baidupcs.com"):
		return "baidu"
	case h == "uc.cn" || strings.HasSuffix(h, ".uc.cn"):
		return "uc"
	case h == "xunlei.com" || strings.HasSuffix(h, ".xunlei.com") || strings.HasSuffix(h, ".sandai.net"):
		return "xunlei"
	case h == "123pan.com" || strings.HasSuffix(h, ".123pan.com") ||
		h == "123pan.cn" || strings.HasSuffix(h, ".123pan.cn") ||
		strings.HasSuffix(h, ".123684.com") || strings.HasSuffix(h, ".123865.com") || strings.HasSuffix(h, ".123912.com"):
		return "pan123"
	case h == "139.com" || strings.HasSuffix(h, ".139.com"):
		return "c139"
	case h == "115.com" || strings.HasSuffix(h, ".115.com") || strings.HasSuffix(h, ".115cdn.com") || strings.HasSuffix(h, ".anxia.com"):
		return "pan115"
	case h == "ilanzou.com" || strings.HasSuffix(h, ".ilanzou.com"):
		return "ilanzou"
	case strings.Contains(h, "lanzou") || h == "woozooo.com" || strings.HasSuffix(h, ".woozooo.com"):
		return "lanzou"
	case h == "guangyapan.com" || strings.HasSuffix(h, ".guangyapan.com"):
		return "guangya"
	case h == "feijipan.com" || strings.HasSuffix(h, ".feijipan.com"):
		return "feijipan"
	case h == "ctfile.com" || strings.HasSuffix(h, ".ctfile.com") || strings.HasSuffix(h, ".tv002.com"):
		return "ctfile"
	case h == "alipan.com" || strings.HasSuffix(h, ".alipan.com") || h == "aliyundrive.com" || strings.HasSuffix(h, ".aliyundrive.com") || h == "aliyundrive.net" || strings.HasSuffix(h, ".aliyundrive.net") || h == "aliyundrive.cloud" || strings.HasSuffix(h, ".aliyundrive.cloud"):
		return "aliyun"
	case h == "189.cn" || strings.HasSuffix(h, ".189.cn"):
		return "tianyi"
	case h == "weiyun.com" || strings.HasSuffix(h, ".weiyun.com"):
		return "weiyun"
	case h == "wo.cn" || strings.HasSuffix(h, ".wo.cn"):
		return "wopan"
	case h == "mypikpak.com" || strings.HasSuffix(h, ".mypikpak.com") || strings.HasSuffix(h, ".pikpak.me"):
		return "pikpak"
	case h == "bilibili.com" || strings.HasSuffix(h, ".bilibili.com") || strings.HasSuffix(h, ".bilivideo.com") || h == "b23.tv":
		return "bilibili"
	case h == "xiaohongshu.com" || strings.HasSuffix(h, ".xiaohongshu.com") || strings.HasSuffix(h, ".xhscdn.com"):
		return "xhs"
	case h == "pixiv.net" || strings.HasSuffix(h, ".pixiv.net") || strings.HasSuffix(h, ".pximg.net"):
		return "pixiv"
	case h == "douyin.com" || strings.HasSuffix(h, ".douyin.com") || strings.HasSuffix(h, ".iesdouyin.com"):
		return "douyin"
	case h == "weibo.com" || strings.HasSuffix(h, ".weibo.com") || strings.HasSuffix(h, ".weibo.cn"):
		return "weibo"
	case h == "kuaishou.com" || strings.HasSuffix(h, ".kuaishou.com"):
		return "kuaishou"
	case h == "acfun.cn" || strings.HasSuffix(h, ".acfun.cn"):
		return "acfun"
	default:
		return "other"
	}
}

var knownSources = map[string]bool{
	"unknown": true, "other": true, "direct": true, "quark": true, "uc": true,
	"xunlei": true, "baidu": true, "pan123": true, "c139": true, "pan115": true,
	"guangya": true, "ilanzou": true, "lanzou": true, "feijipan": true, "ctfile": true,
	"aliyun": true, "tianyi": true, "weiyun": true, "wopan": true, "pikpak": true,
	"github": true, "douyin": true, "weibo": true, "xiaohongshu": true, "xhs": true,
	"bilibili": true, "kuaishou": true, "acfun": true, "pixiv": true, "magnet": true,
	"community": true, "update": true, "webdav": true, "plugin": true,
}

// NormalizeSource 归一化平台来源，若无法识别则回退至由 host 推导或 other。
func NormalizeSource(src, host string) string {
	s := strings.TrimSpace(strings.ToLower(src))
	if knownSources[s] {
		return s
	}
	if host != "" {
		return SourceFromHost(host)
	}
	if s == "" {
		return "unknown"
	}
	return "other"
}

// ClassifyHTTPTransportError 将底层网络错误归类为低基数枚举错误码。
func ClassifyHTTPTransportError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "dns"
	}
	var certErr x509.CertificateInvalidError
	var unknownAuth x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	if errors.As(err, &certErr) || errors.As(err, &unknownAuth) || errors.As(err, &hostErr) {
		return "tls"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timeout"
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "eof"
	}
	low := strings.ToLower(err.Error())
	switch {
	case strings.Contains(low, "timeout") || strings.Contains(low, "timed out") || strings.Contains(low, "deadline exceeded"):
		return "timeout"
	case strings.Contains(low, "no such host") || strings.Contains(low, "lookup ") || strings.Contains(low, "dns"):
		return "dns"
	case strings.Contains(low, "tls:") || strings.Contains(low, "x509:") || strings.Contains(low, "certificate") || strings.Contains(low, "handshake"):
		return "tls"
	case strings.Contains(low, "eof"):
		return "eof"
	case strings.Contains(low, "connection reset") || strings.Contains(low, "reset by peer") ||
		strings.Contains(low, "broken pipe") || strings.Contains(low, "forcibly closed") ||
		strings.Contains(low, "connection aborted") || strings.Contains(low, "wsarecv") ||
		strings.Contains(low, "econnreset"):
		return "reset"
	default:
		return "network"
	}
}

// ClassifyHTTPStatus 将 >=400 的 HTTP 状态码映射为低基数枚举错误码。
func ClassifyHTTPStatus(status int) string {
	switch status {
	case 401:
		return "http_401"
	case 403:
		return "http_403"
	case 404:
		return "http_404"
	case 405:
		return "http_405"
	case 407:
		return "http_407"
	case 410:
		return "http_410"
	case 429:
		return "http_429"
	case 502:
		return "http_502"
	case 503:
		return "http_503"
	default:
		if status >= 500 && status <= 699 {
			return "http_5xx"
		}
		if status >= 400 && status < 500 {
			return fmt.Sprintf("http_%d", status)
		}
		return "other"
	}
}

type anomalyRoundTripper struct {
	base          http.RoundTripper
	onAnomalies   []func(FlightEvent)
	slowThreshold time.Duration
	nowFn         func() time.Time
}

// WrapRoundTripper 包装任意 http.RoundTripper，零侵入捕获网络错误、HTTP>=400 与 >8s 慢请求。
func WrapRoundTripper(base http.RoundTripper, onAnomaly ...func(FlightEvent)) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	var filtered []func(FlightEvent)
	for _, fn := range onAnomaly {
		if fn != nil {
			filtered = append(filtered, fn)
		}
	}
	if len(filtered) == 0 {
		return base
	}
	// 若传入已被同一个包装器包装，合并回调而不是套多层
	if existing, ok := base.(*anomalyRoundTripper); ok {
		merged := make([]func(FlightEvent), 0, len(existing.onAnomalies)+len(filtered))
		merged = append(merged, existing.onAnomalies...)
		merged = append(merged, filtered...)
		return &anomalyRoundTripper{
			base:          existing.base,
			onAnomalies:   merged,
			slowThreshold: existing.slowThreshold,
			nowFn:         existing.nowFn,
		}
	}
	return &anomalyRoundTripper{
		base:          base,
		onAnomalies:   filtered,
		slowThreshold: DefaultSlowHTTPTimeout,
		nowFn:         time.Now,
	}
}

// UnwrapTransport 提取被 WrapRoundTripper 包装的底层 http.RoundTripper，便于代理配置克隆更新。
func UnwrapTransport(rt http.RoundTripper) http.RoundTripper {
	if wrapped, ok := rt.(*anomalyRoundTripper); ok && wrapped != nil {
		return wrapped.base
	}
	return rt
}

func (rt *anomalyRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	now := rt.nowFn
	if now == nil {
		now = time.Now
	}
	start := now()
	resp, err := rt.base.RoundTrip(req)
	dur := now().Sub(start)

	var host string
	if req != nil && req.URL != nil {
		host = sanitizeHost(req.URL.Hostname())
	}
	source := SourceFromHost(host)

	switch {
	case err != nil:
		if !errors.Is(err, context.Canceled) {
			rt.emit(FlightEvent{
				Time:      now(),
				Kind:      EventHTTPErr,
				Source:    source,
				Host:      host,
				Stage:     "http_wire",
				Error:     ClassifyHTTPTransportError(err),
				DurBucket: DurationBucket(dur),
			})
		}
	case resp != nil && resp.StatusCode >= 400:
		rt.emit(FlightEvent{
			Time:       now(),
			Kind:       EventHTTPErr,
			Source:     source,
			Host:       host,
			Stage:      "http_wire",
			Error:      ClassifyHTTPStatus(resp.StatusCode),
			HTTPStatus: resp.StatusCode,
			DurBucket:  DurationBucket(dur),
		})
	case rt.slowThreshold > 0 && dur > rt.slowThreshold:
		rt.emit(FlightEvent{
			Time:      now(),
			Kind:      EventHTTPSlow,
			Source:    source,
			Host:      host,
			Stage:     "http_wire",
			Error:     "slow_http",
			DurBucket: DurationBucket(dur),
		})
	}
	return resp, err
}

func (rt *anomalyRoundTripper) emit(ev FlightEvent) {
	for _, fn := range rt.onAnomalies {
		fn(ev)
	}
}

// AnalyticsEventForFlightEvent 将内部黑匣子事件映射为服务端匿名统计事件名。
func AnalyticsEventForFlightEvent(kind string) string {
	switch kind {
	case EventPanic:
		return "app_crash"
	case EventUIFreeze:
		return "ui_freeze"
	case EventTaskAnomaly:
		return "task_anomaly"
	case EventHTTPErr, EventHTTPSlow:
		return "http_anomaly"
	default:
		return ""
	}
}

// BlackboxQuotaGate 客户端防爆仓闸门：
// 1. 同一 (event, source, stage, error, httpStatus) 在 5 分钟滑动窗口内去重，只放行 1 次；
// 2. http_anomaly 仅在同 (source, error) 2 分钟内累计出现 >= 3 次才放行，过滤偶发抖动；
// 3. 单设备 24 小时硬上限 30 条，并按优先级保留高优配额（app_crash > ui_freeze > task_anomaly > http_anomaly）。
type BlackboxQuotaGate struct {
	mu           sync.Mutex
	maxDaily     int
	dedupWindow  time.Duration
	burstWindow  time.Duration
	burstMinHits int
	dedup5m      map[string]time.Time
	httpBurst2m  map[string][]time.Time
	sent24h      []time.Time
}

func NewBlackboxQuotaGate() *BlackboxQuotaGate {
	return &BlackboxQuotaGate{
		maxDaily:     DefaultDailyQuota,
		dedupWindow:  DefaultDedupWindow,
		burstWindow:  DefaultHTTPBurstWindow,
		burstMinHits: DefaultHTTPBurstMinHits,
		dedup5m:      make(map[string]time.Time),
		httpBurst2m:  make(map[string][]time.Time),
	}
}

func eventPriorityCap(event string, maxDaily int) int {
	if maxDaily <= 0 {
		return 0
	}
	// 为高优先级事件（app_crash/ui_freeze/task_anomaly）保留硬配额余量，避免低优网络抖动占满 30 条上限。
	switch event {
	case "app_crash":
		return maxDaily
	case "ui_freeze":
		if maxDaily >= 10 {
			return maxDaily - 2
		}
		return maxDaily
	case "task_anomaly":
		if maxDaily >= 10 {
			return maxDaily - 5
		}
		return maxDaily
	case "http_anomaly":
		if maxDaily >= 15 {
			return maxDaily - 10
		}
		if maxDaily >= 6 {
			return maxDaily - 2
		}
		return maxDaily
	default:
		return 0
	}
}

// Admit 评估事件是否允许通过防爆仓闸门上报；放行返回 true 并记录配额消耗。
func (g *BlackboxQuotaGate) Admit(event, source, stage, errCode string, httpStatus int, now time.Time) bool {
	if g == nil {
		return false
	}
	if now.IsZero() {
		now = time.Now()
	}
	tierCap := eventPriorityCap(event, g.maxDaily)
	if tierCap == 0 {
		return false
	}

	source = NormalizeSource(source, "")
	stage = sanitizeToken(stage, "unknown", 32)
	errCode = sanitizeToken(errCode, "unknown", 32)
	if httpStatus < 400 || httpStatus > 699 {
		httpStatus = 0
	}
	if event == "http_anomaly" && isNoisyRemoteHTTPError(errCode) {
		return false
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	g.pruneLocked(now)

	if event == "http_anomaly" {
		bKey := source + "|" + errCode
		hits := append(g.httpBurst2m[bKey], now)
		kept := hits[:0]
		for _, ts := range hits {
			if now.Sub(ts) <= g.burstWindow {
				kept = append(kept, ts)
			}
		}
		g.httpBurst2m[bKey] = kept
		if len(kept) < g.burstMinHits {
			return false
		}
	}

	dedupKey := fmt.Sprintf("%s|%s|%s|%s|%d", event, source, stage, errCode, httpStatus)
	if last, ok := g.dedup5m[dedupKey]; ok && now.Sub(last) < g.dedupWindow {
		return false
	}

	if len(g.sent24h) >= tierCap || len(g.sent24h) >= g.maxDaily {
		return false
	}

	g.dedup5m[dedupKey] = now
	g.sent24h = append(g.sent24h, now)
	if event == "http_anomaly" {
		delete(g.httpBurst2m, source+"|"+errCode)
	}
	return true
}

func (g *BlackboxQuotaGate) SentCount24h(now time.Time) int {
	if g == nil {
		return 0
	}
	if now.IsZero() {
		now = time.Now()
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pruneLocked(now)
	return len(g.sent24h)
}

func (g *BlackboxQuotaGate) pruneLocked(now time.Time) {
	const day = 24 * time.Hour
	kept := g.sent24h[:0]
	for _, ts := range g.sent24h {
		if now.Sub(ts) < day {
			kept = append(kept, ts)
		}
	}
	g.sent24h = kept

	for k, ts := range g.dedup5m {
		if now.Sub(ts) >= g.dedupWindow {
			delete(g.dedup5m, k)
		}
	}
	for k, hits := range g.httpBurst2m {
		keptHits := hits[:0]
		for _, ts := range hits {
			if now.Sub(ts) <= g.burstWindow {
				keptHits = append(keptHits, ts)
			}
		}
		if len(keptHits) == 0 {
			delete(g.httpBurst2m, k)
		} else {
			g.httpBurst2m[k] = keptHits
		}
	}
}

// TaskWatchSnapshot 供状态机巡检器使用的轻量任务快照（不含敏感路径、文件名或完整 URL）。
type TaskWatchSnapshot struct {
	ID         string
	Source     string
	Host       string
	State      uint32
	TotalBytes int64
	Downloaded uint64
}

type taskTrackState struct {
	lastSeenAt     time.Time
	lastState      uint32
	lastBytes      uint64
	lastProgressAt time.Time
	stuck99Since   time.Time
	failTimes      []time.Time
	lastAlerted    map[string]time.Time
	errorLocked    bool
}

// TaskAnomalyDetector 通用下载任务状态机不变量巡检器（检测 stuck_99 / zero_progress / retry_loop）。
type TaskAnomalyDetector struct {
	mu               sync.Mutex
	tasks            map[string]*taskTrackState
	stuck99Thresh    time.Duration
	zeroProgThresh   time.Duration
	retryWindow      time.Duration
	retryMinCount    int
	alertCooldown    time.Duration
	staleTaskCleanup time.Duration
}

func isNoisyRemoteHTTPError(errCode string) bool {
	switch errCode {
	case "slow_http", "dns", "timeout", "reset", "eof", "network", "http_404", "http_410":
		return true
	default:
		return false
	}
}

func NewTaskAnomalyDetector() *TaskAnomalyDetector {
	return &TaskAnomalyDetector{
		tasks:            make(map[string]*taskTrackState),
		stuck99Thresh:    30 * time.Second,
		zeroProgThresh:   65 * time.Second,
		retryWindow:      60 * time.Second,
		retryMinCount:    3,
		alertCooldown:    5 * time.Minute,
		staleTaskCleanup: 10 * time.Minute,
	}
}

func isRunningDownloadState(st uint32) bool {
	return st == turbodl.StateProbing ||
		st == turbodl.StateTransferring ||
		st == turbodl.StatePausing ||
		st == turbodl.StateVerifying
}

// LockTaskError 锁定单任务的首次错误上报，阻止同一任务后续重试/伴生 zero_progress/retry_loop 刷屏。
func (d *TaskAnomalyDetector) LockTaskError(taskID string) {
	if d == nil || strings.TrimSpace(taskID) == "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	ts := d.ensureTaskLocked(taskID, turbodl.StateFailed, 0, time.Now())
	ts.errorLocked = true
}

// ClearTaskErrorLock 在任务完成后解除单任务错误锁定。
func (d *TaskAnomalyDetector) ClearTaskErrorLock(taskID string) {
	if d == nil || strings.TrimSpace(taskID) == "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if ts, ok := d.tasks[taskID]; ok {
		ts.errorLocked = false
	}
}

// IsTaskErrorLocked 返回该任务是否已触发过首次错误锁定。
func (d *TaskAnomalyDetector) IsTaskErrorLocked(taskID string) bool {
	if d == nil || strings.TrimSpace(taskID) == "" {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	ts, ok := d.tasks[taskID]
	return ok && ts.errorLocked
}

// ObserveFailure 在检测到单次失败/自动重试时即时记录时间戳，防止 15s 轮询间隔漏掉快速重试循环。
func (d *TaskAnomalyDetector) ObserveFailure(taskID, source, host string, now time.Time) []FlightEvent {
	if d == nil || strings.TrimSpace(taskID) == "" {
		return nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	ts := d.ensureTaskLocked(taskID, turbodl.StateFailed, 0, now)
	ts.lastSeenAt = now
	ts.lastState = turbodl.StateFailed
	ts.stuck99Since = time.Time{}
	if ts.errorLocked {
		return nil
	}
	ts.failTimes = append(ts.failTimes, now)
	return d.checkRetryLoopLocked(ts, source, host, now)
}

// Inspect 巡检当前活跃/失败任务列表快照，返回命中的状态机不变量异常事件。
func (d *TaskAnomalyDetector) Inspect(snaps []TaskWatchSnapshot, now time.Time) []FlightEvent {
	if d == nil {
		return nil
	}
	if now.IsZero() {
		now = time.Now()
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	var anomalies []FlightEvent
	for _, snap := range snaps {
		if strings.TrimSpace(snap.ID) == "" {
			continue
		}
		host := sanitizeHost(snap.Host)
		src := NormalizeSource(snap.Source, host)

		ts, existed := d.tasks[snap.ID]
		if !existed {
			ts = d.ensureTaskLocked(snap.ID, snap.State, snap.Downloaded, now)
			if snap.State == turbodl.StateFailed {
				ts.failTimes = append(ts.failTimes, now)
			}
		} else {
			prevState := ts.lastState
			ts.lastSeenAt = now
			ts.lastState = snap.State
			if prevState != turbodl.StateFailed && snap.State == turbodl.StateFailed {
				ts.failTimes = append(ts.failTimes, now)
			}
		}

		if !ts.errorLocked {
			if evs := d.checkRetryLoopLocked(ts, src, host, now); len(evs) > 0 {
				anomalies = append(anomalies, evs...)
			}
		}

		if !isRunningDownloadState(snap.State) || ts.errorLocked {
			ts.stuck99Since = time.Time{}
			ts.lastBytes = snap.Downloaded
			ts.lastProgressAt = now
			continue
		}

		// 1. stuck_99：进度 >= 99% 且连续 >= 30s 未完成（若非校验态且单次推进 >= 256 KiB，说明大文件尾段正常传输中，重置计时防误报）
		is99 := snap.TotalBytes > 0 && float64(snap.Downloaded)/float64(snap.TotalBytes) >= 0.99
		if is99 {
			if ts.stuck99Since.IsZero() {
				ts.stuck99Since = now
			} else if snap.State != turbodl.StateVerifying && snap.Downloaded >= ts.lastBytes+256*1024 {
				ts.stuck99Since = now
			} else if now.Sub(ts.stuck99Since) >= d.stuck99Thresh && d.canAlertLocked(ts, "stuck_99", now) {
				anomalies = append(anomalies, FlightEvent{
					Time:      now,
					Kind:      EventTaskAnomaly,
					Source:    src,
					Host:      host,
					Stage:     "watchdog",
					Error:     "stuck_99",
					DurBucket: DurationBucket(now.Sub(ts.stuck99Since)),
				})
			}
		} else {
			ts.stuck99Since = time.Time{}
		}

		// 2. zero_progress：探测/传输中连续 >= 25s 已下字节零增长（校验阶段字节不再增长，交由 stuck_99 覆盖）
		if snap.State != turbodl.StateVerifying {
			if snap.Downloaded > ts.lastBytes {
				ts.lastBytes = snap.Downloaded
				ts.lastProgressAt = now
			} else if now.Sub(ts.lastProgressAt) >= d.zeroProgThresh && d.canAlertLocked(ts, "zero_progress", now) {
				anomalies = append(anomalies, FlightEvent{
					Time:      now,
					Kind:      EventTaskAnomaly,
					Source:    src,
					Host:      host,
					Stage:     "watchdog",
					Error:     "zero_progress",
					DurBucket: DurationBucket(now.Sub(ts.lastProgressAt)),
				})
			}
		}
	}

	for id, ts := range d.tasks {
		if now.Sub(ts.lastSeenAt) > d.staleTaskCleanup {
			delete(d.tasks, id)
		}
	}
	return anomalies
}

func (d *TaskAnomalyDetector) ensureTaskLocked(id string, state uint32, downloaded uint64, now time.Time) *taskTrackState {
	if ts, ok := d.tasks[id]; ok {
		return ts
	}
	ts := &taskTrackState{
		lastSeenAt:     now,
		lastState:      state,
		lastBytes:      downloaded,
		lastProgressAt: now,
		lastAlerted:    make(map[string]time.Time),
	}
	d.tasks[id] = ts
	return ts
}

func (d *TaskAnomalyDetector) checkRetryLoopLocked(ts *taskTrackState, source, host string, now time.Time) []FlightEvent {
	kept := ts.failTimes[:0]
	for _, ft := range ts.failTimes {
		if now.Sub(ft) <= d.retryWindow {
			kept = append(kept, ft)
		}
	}
	ts.failTimes = kept
	if len(kept) >= d.retryMinCount && d.canAlertLocked(ts, "retry_loop", now) {
		return []FlightEvent{{
			Time:   now,
			Kind:   EventTaskAnomaly,
			Source: NormalizeSource(source, host),
			Host:   sanitizeHost(host),
			Stage:  "watchdog",
			Error:  "retry_loop",
		}}
	}
	return nil
}

func (d *TaskAnomalyDetector) canAlertLocked(ts *taskTrackState, errCode string, now time.Time) bool {
	if last, ok := ts.lastAlerted[errCode]; ok && now.Sub(last) < d.alertCooldown {
		return false
	}
	ts.lastAlerted[errCode] = now
	return true
}

// ReportFlightEvent 将单条黑匣子事件写入环形缓冲，并通过防爆仓闸门后上报匿名统计。
func ReportFlightEvent(fr *FlightRecorder, gate *BlackboxQuotaGate, tracker AnalyticsTracker, ev FlightEvent) bool {
	if ev.Time.IsZero() {
		ev.Time = time.Now()
	}
	if fr != nil {
		fr.Record(ev)
	}
	anEvent := AnalyticsEventForFlightEvent(ev.Kind)
	if anEvent == "" || gate == nil || tracker == nil {
		return false
	}
	src := NormalizeSource(ev.Source, ev.Host)
	if !gate.Admit(anEvent, src, ev.Stage, ev.Error, ev.HTTPStatus, ev.Time) {
		return false
	}
	props := map[string]any{
		"source": src,
		"stage":  sanitizeToken(ev.Stage, "unknown", 32),
		"error":  sanitizeToken(ev.Error, "unknown", 32),
	}
	if ev.HTTPStatus >= 400 && ev.HTTPStatus <= 699 {
		props["http_status"] = ev.HTTPStatus
	}
	tracker.Track(anEvent, props)
	return true
}
