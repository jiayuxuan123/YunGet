package analytics

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"runtime"
	"sync"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/community"
)

const (
	DefaultEndpoint = community.BaseURL + "/api/analytics"
	maxPending      = 120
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
	httpClient *http.Client
	wake       chan struct{}
	stopCh     chan struct{}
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
		httpClient: &http.Client{Timeout: 10 * time.Second},
		wake:       make(chan struct{}, 1),
		stopCh:     make(chan struct{}),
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
	// 严格最小化白名单：仅统计版本活跃与解析/下载健康度，绝不采集任何隐私或行为轨迹。
	allowedEvents = map[string]bool{
		"app_open":           true,
		"resolve_success":    true,
		"resolve_fail":       true,
		"download_started":   true,
		"download_completed": true,
		"download_failed":    true,
	}
	allowedPropKeys = map[string]bool{
		"source":      true,
		"engine":      true,
		"error":       true,
		"http_status": true,
	}
)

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
	for k, v := range props {
		if !allowedPropKeys[k] {
			continue
		}
		switch val := v.(type) {
		case string:
			if len(val) > 0 && len(val) <= 32 {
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
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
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
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-c.wake:
			timer := time.NewTimer(1200 * time.Millisecond)
			select {
			case <-c.stopCh:
				timer.Stop()
				return
			case <-timer.C:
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
