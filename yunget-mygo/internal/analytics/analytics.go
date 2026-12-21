package analytics

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/community"
)

const (
	DefaultEndpoint      = community.BaseURL + "/api/analytics"
	maxPending           = 120
	flushBatchThreshold  = 20
	defaultDebounceDelay = 60 * time.Second
	defaultPeriodicFlush = 5 * time.Minute
	urgentFlushDelay     = 1500 * time.Millisecond
)

type Event struct {
	Event      string         `json:"event"`
	Product    string         `json:"product"`
	AppVersion string         `json:"app_version"`
	Platform   string         `json:"platform"`
	Properties map[string]any `json:"properties"`
}

// Client 面向 Cloudflare Workers Analytics Engine 的免谷歌账号隐私优先匿名统计客户端。
// 绝不上报链接、文件名、Cookie 或账号信息，自动按 60 秒同窗合并重复事件以节省配额。
type Client struct {
	mu         sync.Mutex
	flushMu    sync.Mutex
	endpoint   string
	installID  string
	appVersion string
	enabled    bool
	pending    map[string]*Event
	order      []string
	httpClient    *http.Client
	debounceDelay time.Duration
	periodicFlush time.Duration
	urgentDelay   time.Duration
	wake          chan struct{}
	urgentWake    chan struct{}
	stopCh        chan struct{}
	doneCh     chan struct{}
	loopCtx    context.Context
	loopCancel context.CancelFunc
	once       sync.Once
}

func NewClient(installID, appVersion string, enabled bool) *Client {
	loopCtx, loopCancel := context.WithCancel(context.Background())
	c := &Client{
		endpoint:   DefaultEndpoint,
		installID:  installID,
		appVersion: appVersion,
		enabled:    enabled,
		pending:    map[string]*Event{},
		httpClient:    &http.Client{Timeout: 10 * time.Second},
		debounceDelay: defaultDebounceDelay,
		periodicFlush: defaultPeriodicFlush,
		urgentDelay:   urgentFlushDelay,
		wake:          make(chan struct{}, 1),
		urgentWake:    make(chan struct{}, 1),
		stopCh:        make(chan struct{}),
		doneCh:     make(chan struct{}),
		loopCtx:    loopCtx,
		loopCancel: loopCancel,
	}
	go c.loop()
	return c
}

func (c *Client) SetEnabled(v bool) {
	c.mu.Lock()
	c.enabled = v
	if !v {
		c.pending = map[string]*Event{}
		c.order = nil
	}
	c.mu.Unlock()
}

var (
	// 严格最小化白名单：仅统计版本活跃、解析/下载健康度及黑匣子低基数告警，绝不采集任何隐私或行为轨迹。
	allowedEvents = map[string]bool{
		"app_open":           true,
		"resolve_success":    true,
		"resolve_fail":       true,
		"download_started":   true,
		"download_completed": true,
		"download_failed":    true,
		"app_crash":          true,
		"ui_freeze":          true,
		"task_anomaly":       true,
		"http_anomaly":       true,
	}
	allowedPropKeys = map[string]bool{
		"source":      true,
		"engine":      true,
		"error":       true,
		"http_status": true,
		"stage":       true,
	}
	knownDownloadErrors = map[string]bool{
		"unknown": true, "auth": true, "gone": true, "rate_limited": true,
		"checksum": true, "storage": true, "timeout": true, "cancelled": true,
		"network": true, "other": true, "tls": true, "range": true,
		"short_read": true, "html": true, "permission": true, "processing": true,
		"dns": true, "eof": true, "reset": true, "enospc": true, "policy_302": true,
		"http_401": true, "http_403": true, "http_404": true, "http_405": true,
		"http_407": true, "http_410": true, "http_429": true, "http_502": true,
		"http_503": true, "http_5xx": true,
	}
)

// ClassifyDownloadError 将下载失败信息与 HTTP 状态码细分为与服务端一致的低基数枚举错误码。
func ClassifyDownloadError(httpStatus int, errMsg string) string {
	low := strings.ToLower(strings.TrimSpace(errMsg))
	switch {
	case strings.Contains(low, "no space left") || strings.Contains(low, "disk full") ||
		strings.Contains(low, "not enough space") || strings.Contains(low, "enospc") ||
		strings.Contains(errMsg, "磁盘空间不足"):
		return "enospc"
	case strings.Contains(low, "permission denied") || strings.Contains(low, "access is denied") ||
		strings.Contains(low, "eacces") || strings.Contains(low, "eperm"):
		return "permission"
	case strings.Contains(low, "sha256") || strings.Contains(low, "sha-256") ||
		strings.Contains(low, "checksum") || strings.Contains(low, "hash mismatch") ||
		strings.Contains(errMsg, "校验失败"):
		return "checksum"
	case strings.Contains(low, "cancel") || strings.Contains(errMsg, "已取消"):
		return "cancelled"
	case strings.Contains(low, "timeout") || strings.Contains(low, "timed out") ||
		strings.Contains(low, "deadline exceeded"):
		return "timeout"
	case strings.Contains(low, "no such host") || strings.Contains(low, "lookup ") ||
		strings.Contains(low, "dns") || strings.Contains(low, "name resolution") ||
		strings.Contains(low, "getaddrinfo"):
		return "dns"
	case strings.Contains(low, "tls") || strings.Contains(low, "x509") ||
		strings.Contains(low, "certificate") || strings.Contains(low, "handshake") ||
		strings.Contains(low, "ssl"):
		return "tls"
	case strings.Contains(low, "short_read") || strings.Contains(low, "short read") ||
		strings.Contains(low, "unexpected eof") || strings.Contains(low, "eof"):
		return "eof"
	case strings.Contains(low, "connection reset") || strings.Contains(low, "reset by peer") ||
		strings.Contains(low, "broken pipe") || strings.Contains(low, "forcibly closed") ||
		strings.Contains(low, "connection aborted") || strings.Contains(low, "wsarecv") ||
		strings.Contains(low, "econnreset"):
		return "reset"
	case httpStatus == 416 || strings.Contains(low, "range not satisfiable"):
		return "range"
	case httpStatus == 429 || strings.Contains(low, "rate limit") || strings.Contains(low, "too many requests"):
		return "rate_limited"
	case httpStatus == 401 || httpStatus == 403 || strings.Contains(low, "unauthorized") || strings.Contains(low, "forbidden"):
		return "auth"
	case httpStatus == 404 || httpStatus == 410:
		return "gone"
	case httpStatus == 405:
		return "http_405"
	case httpStatus == 407:
		return "http_407"
	case httpStatus == 502:
		return "http_502"
	case httpStatus == 503:
		return "http_503"
	case httpStatus >= 500 && httpStatus <= 699:
		return "http_5xx"
	case strings.Contains(low, "read-only file system") || strings.Contains(low, "mkdir ") ||
		strings.Contains(low, "write ") || strings.Contains(low, "create file"):
		return "storage"
	case low == "" && httpStatus == 0:
		return "network"
	case strings.Contains(low, "connect") || strings.Contains(low, "dial") ||
		strings.Contains(low, "socket") || strings.Contains(low, "http") ||
		strings.Contains(low, "network"):
		return "network"
	default:
		return "other"
	}
}

func (c *Client) Track(event string, props map[string]any) {
	if !allowedEvents[event] {
		return
	}
	c.mu.Lock()
	if !c.enabled || c.installID == "" {
		c.mu.Unlock()
		return
	}
	clean := map[string]any{
		"schema_version": 2,
		"abi":            runtime.GOARCH,
	}
	httpStatus := 0
	if rawStatus, ok := props["http_status"].(int); ok && rawStatus >= 400 && rawStatus <= 699 {
		httpStatus = rawStatus
	}
	for k, v := range props {
		if !allowedPropKeys[k] {
			continue
		}
		switch val := v.(type) {
		case string:
			if event == "download_failed" && k == "error" && !knownDownloadErrors[val] {
				clean[k] = ClassifyDownloadError(httpStatus, val)
			} else if len(val) > 0 && len(val) <= 32 {
				clean[k] = val
			}
		case int:
			if k == "http_status" && val >= 400 && val <= 699 {
				clean[k] = val
			}
		}
	}
	// 同窗同属性聚合为 occurrences，大幅降低 Analytics Engine 写入点数
	keyBytes, _ := json.Marshal(clean)
	bucketKey := event + "|" + string(keyBytes)
	if existing, ok := c.pending[bucketKey]; ok {
		occ, _ := existing.Properties["occurrences"].(int)
		if occ < 1000 {
			existing.Properties["occurrences"] = occ + 1
		}
	} else {
		if len(c.order) >= maxPending {
			oldest := c.order[0]
			c.order = c.order[1:]
			delete(c.pending, oldest)
		}
		clean["occurrences"] = 1
		c.pending[bucketKey] = &Event{
			Event:      event,
			Product:    "yunget",
			AppVersion: c.appVersion,
			Platform:   runtime.GOOS,
			Properties: clean,
		}
		c.order = append(c.order, bucketKey)
	}
	urgent := event == "app_crash" || len(c.order) >= flushBatchThreshold
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
	if urgent {
		select {
		case c.urgentWake <- struct{}{}:
		default:
		}
	}
}

func (c *Client) Flush(ctx context.Context) bool {
	c.flushMu.Lock()
	defer c.flushMu.Unlock()

	type sentItem struct {
		key         string
		occurrences int
	}

	c.mu.Lock()
	if !c.enabled || len(c.order) == 0 {
		c.mu.Unlock()
		return true
	}
	limit := len(c.order)
	if limit > 50 {
		limit = 50
	}
	batch := make([]Event, 0, limit)
	sent := make([]sentItem, 0, limit)
	for _, k := range c.order[:limit] {
		if ev := c.pending[k]; ev != nil {
			propsCopy := make(map[string]any, len(ev.Properties))
			for pk, pv := range ev.Properties {
				propsCopy[pk] = pv
			}
			occ, _ := ev.Properties["occurrences"].(int)
			cp := *ev
			cp.Properties = propsCopy
			batch = append(batch, cp)
			sent = append(sent, sentItem{key: k, occurrences: occ})
		}
	}
	installID := c.installID
	endpoint := c.endpoint
	c.mu.Unlock()

	if len(batch) == 0 {
		return true
	}

	payload, err := json.Marshal(map[string]any{
		"install_id": installID,
		"events":     batch,
	})
	if err != nil {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("X-YunGet-Analytics", "1")
	req.Header.Set("User-Agent", "YunGet/"+c.appVersion)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted && (resp.StatusCode < 200 || resp.StatusCode >= 300) {
		return false
	}

	c.mu.Lock()
	removed := make(map[string]bool, len(sent))
	for _, item := range sent {
		ev, ok := c.pending[item.key]
		if !ok || ev == nil {
			removed[item.key] = true
			continue
		}
		curOcc, _ := ev.Properties["occurrences"].(int)
		if curOcc <= item.occurrences {
			delete(c.pending, item.key)
			removed[item.key] = true
		} else {
			ev.Properties["occurrences"] = curOcc - item.occurrences
		}
	}
	if len(removed) > 0 {
		nextOrder := make([]string, 0, len(c.order))
		for _, k := range c.order {
			if !removed[k] {
				nextOrder = append(nextOrder, k)
			}
		}
		c.order = nextOrder
	}
	c.mu.Unlock()
	return true
}

func (c *Client) loop() {
	defer close(c.doneCh)
	periodic := c.periodicFlush
	if periodic <= 0 {
		periodic = defaultPeriodicFlush
	}
	debounce := c.debounceDelay
	if debounce <= 0 {
		debounce = defaultDebounceDelay
	}
	ticker := time.NewTicker(periodic)
	defer ticker.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-c.wake:
			timer := time.NewTimer(debounce)
			urgent := false
			select {
			case <-c.stopCh:
				timer.Stop()
				return
			case <-c.urgentWake:
				timer.Stop()
				urgent = true
			case <-timer.C:
			}
			if urgent {
				uDelay := c.urgentDelay
				if uDelay <= 0 {
					uDelay = urgentFlushDelay
				}
				shortTimer := time.NewTimer(uDelay)
				select {
				case <-c.stopCh:
					shortTimer.Stop()
					return
				case <-shortTimer.C:
				}
			}
			// 清空等待期间积压的额外唤醒信号，避免立即二次刷盘
			select {
			case <-c.wake:
			default:
			}
			select {
			case <-c.urgentWake:
			default:
			}
			ctx, cancel := context.WithTimeout(c.loopCtx, 10*time.Second)
			_ = c.Flush(ctx)
			cancel()
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(c.loopCtx, 10*time.Second)
			_ = c.Flush(ctx)
			cancel()
		}
	}
}

func (c *Client) Close() {
	c.once.Do(func() {
		close(c.stopCh)
		c.loopCancel()
		<-c.doneCh
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = c.Flush(ctx)
	})
}
