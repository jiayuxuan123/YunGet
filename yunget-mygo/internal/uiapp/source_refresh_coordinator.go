package uiapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

// MaxAutoSourceRefreshes 是单个任务允许的自动换链总次数上限。
const MaxAutoSourceRefreshes = 2

// RefreshStatus 描述统一换链协调器的结果状态。
type RefreshStatus string

const (
	RefreshOK              RefreshStatus = "ok"
	RefreshPermanentReject RefreshStatus = "permanent_reject"
	RefreshMissingContext  RefreshStatus = "missing_context"
	RefreshDuplicateURL    RefreshStatus = "duplicate_url"
	RefreshPluginDisabled  RefreshStatus = "plugin_disabled"
	RefreshAuthRequired    RefreshStatus = "auth_required"
	RefreshBudgetExhausted RefreshStatus = "budget_exhausted"
	RefreshRateLimited     RefreshStatus = "rate_limited"
	RefreshFailed          RefreshStatus = "failed"
)

// RefreshResult 为单次换链调用的结构化结果。
type RefreshResult struct {
	Status       RefreshStatus
	URL          string
	Headers      map[string]string
	Source       string
	Reason       string
	RetryAfterMs int64
}

// RefreshPluginAccess 抽象插件运行时访问，方便生产环境与单元测试复用同一协调逻辑。
type RefreshPluginAccess interface {
	HasProvider(providerID string) bool
	IsProviderEnabled(providerID string) bool
	HasMethod(providerID, method string) bool
	CallMethod(ctx context.Context, providerID, method string, payload map[string]any) (json.RawMessage, error)
}

// ErrMethodNotImplemented 仅用于插件明确未实现 onRefreshDownloadLink 的情况。
var ErrMethodNotImplemented = errors.New("method not implemented")

type refreshFlight struct {
	done chan struct{}
	res  RefreshResult
}

// SourceRefreshCoordinator 是 Windows 端唯一宿主换链协调器（P1）：
//   - 同任务单飞（并发多分片 403/410 只触发 1 次刷链）
//   - 每任务最多 2 次刷新，重复 URL 最多 1 次即停
//   - 区分用户暂停/取消（generation 递增）与引擎内部暂停，防止迟到响应复活任务
//   - 跨源换链剥离敏感认证头（Authorization / Cookie / Proxy-Authorization）
//   - 严格尊重 Retry-After（retry_after=Ns / retry_after_s=N / RetryAfterUnix）
//   - 已换源或已有字节 > 0 时禁止删文件旧兜底
type SourceRefreshCoordinator struct {
	mu              sync.Mutex
	maxRefreshes    int
	inFlight        map[string]*refreshFlight
	attempts        map[string]int
	seenURLs        map[string]map[string]struct{}
	replacedTasks   map[string]bool
	userPaused      map[string]bool
	taskGenerations map[string]uint64
	retryAfterUntil map[string]int64
	terminalStop    map[string]bool
}

func NewSourceRefreshCoordinator() *SourceRefreshCoordinator {
	return &SourceRefreshCoordinator{
		maxRefreshes:    MaxAutoSourceRefreshes,
		inFlight:        map[string]*refreshFlight{},
		attempts:        map[string]int{},
		seenURLs:        map[string]map[string]struct{}{},
		replacedTasks:   map[string]bool{},
		userPaused:      map[string]bool{},
		taskGenerations: map[string]uint64{},
		retryAfterUntil: map[string]int64{},
		terminalStop:    map[string]bool{},
	}
}

func (c *SourceRefreshCoordinator) CurrentGeneration(taskID string) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.taskGenerations[taskID]
}

// MarkUserPaused 记录用户主动暂停/取消，递增代次以丢弃任何在途的迟到刷链响应。
func (c *SourceRefreshCoordinator) MarkUserPaused(taskID string) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.userPaused[taskID] = true
	c.taskGenerations[taskID]++
	return c.taskGenerations[taskID]
}

// MarkUserResumed 清除用户暂停标记，递增代次，允许新的续链周期。
func (c *SourceRefreshCoordinator) MarkUserResumed(taskID string) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.userPaused[taskID] = false
	delete(c.terminalStop, taskID)
	c.taskGenerations[taskID]++
	return c.taskGenerations[taskID]
}

// CanApplyResult 检查异步换链返回后是否仍允许应用（用户未暂停、未取消且代次未变化）。
func (c *SourceRefreshCoordinator) CanApplyResult(taskID string, capturedGen uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.userPaused[taskID] {
		return false
	}
	return c.taskGenerations[taskID] == capturedGen
}

func (c *SourceRefreshCoordinator) MarkSourceReplaced(taskID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.replacedTasks[taskID] = true
}

func (c *SourceRefreshCoordinator) IsSourceReplaced(taskID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.replacedTasks[taskID]
}

func (c *SourceRefreshCoordinator) Attempts(taskID string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.attempts[taskID]
}

func (c *SourceRefreshCoordinator) IsTerminalStopped(taskID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.terminalStop[taskID]
}

func (c *SourceRefreshCoordinator) MarkTerminalStop(taskID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.terminalStop[taskID] = true
}

func (c *SourceRefreshCoordinator) RecordRetryAfter(taskID string, retryAfterMs int64, nowMs int64) {
	if retryAfterMs <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	until := nowMs + retryAfterMs
	if until > c.retryAfterUntil[taskID] {
		c.retryAfterUntil[taskID] = until
	}
}

func (c *SourceRefreshCoordinator) CanDeletePartialForFallback(taskID string, downloadedBytes uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.replacedTasks[taskID] {
		return false
	}
	return downloadedBytes == 0
}

func (c *SourceRefreshCoordinator) ClearTask(taskID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.taskGenerations[taskID]++
	delete(c.inFlight, taskID)
	delete(c.attempts, taskID)
	delete(c.seenURLs, taskID)
	delete(c.replacedTasks, taskID)
	delete(c.userPaused, taskID)
	delete(c.retryAfterUntil, taskID)
	delete(c.terminalStop, taskID)
}

// RefreshSingleflight 在同一 taskID 上并发去重，确保多分片同时报 403/410 只发起一次刷新请求。
func (c *SourceRefreshCoordinator) RefreshSingleflight(
	ctx context.Context,
	taskID string,
	prevURL string,
	prevHeaders map[string]string,
	httpStatus int,
	reason string,
	fn func(context.Context) RefreshResult,
) RefreshResult {
	nowMs := time.Now().UnixMilli()
	c.mu.Lock()
	if until := c.retryAfterUntil[taskID]; until > nowMs {
		rem := until - nowMs
		c.mu.Unlock()
		return RefreshResult{Status: RefreshRateLimited, RetryAfterMs: rem, Reason: "处于 Retry-After 冷却期"}
	}
	if IsPermanentRejection(httpStatus, reason) {
		c.terminalStop[taskID] = true
		c.mu.Unlock()
		return RefreshResult{Status: RefreshPermanentReject, Reason: nonEmptyOr(reason, fmt.Sprintf("源站永久拒绝 (HTTP %d)", httpStatus))}
	}
	if existing, ok := c.inFlight[taskID]; ok {
		c.mu.Unlock()
		select {
		case <-existing.done:
			return existing.res
		case <-ctx.Done():
			return RefreshResult{Status: RefreshFailed, Reason: ctx.Err().Error()}
		}
	}
	flight := &refreshFlight{done: make(chan struct{})}
	c.inFlight[taskID] = flight
	c.attempts[taskID]++
	attempt := c.attempts[taskID]
	if attempt > c.maxRefreshes {
		c.attempts[taskID] = c.maxRefreshes
		c.terminalStop[taskID] = true
		delete(c.inFlight, taskID)
		flight.res = RefreshResult{Status: RefreshBudgetExhausted, Reason: fmt.Sprintf("已达自动换链上限 (%d 次)", c.maxRefreshes)}
		close(flight.done)
		c.mu.Unlock()
		return flight.res
	}
	known := c.seenURLs[taskID]
	if known == nil {
		known = map[string]struct{}{}
		c.seenURLs[taskID] = known
	}
	if trimmed := strings.TrimSpace(prevURL); trimmed != "" {
		known[trimmed] = struct{}{}
	}
	c.mu.Unlock()

	res := fn(ctx)
	if res.Status == RefreshOK {
		cleanURL := strings.TrimSpace(res.URL)
		c.mu.Lock()
		_, dup := c.seenURLs[taskID][cleanURL]
		if cleanURL == "" || dup {
			c.terminalStop[taskID] = true
			res = RefreshResult{Status: RefreshDuplicateURL, URL: cleanURL, Reason: "刷新返回重复或空直链，已停止重试"}
		} else {
			c.seenURLs[taskID][cleanURL] = struct{}{}
			res.URL = cleanURL
			res.Headers = SanitizeHeadersForOrigin(prevURL, cleanURL, prevHeaders, res.Headers)
		}
		c.mu.Unlock()
	} else {
		if res.Status == RefreshRateLimited && res.RetryAfterMs > 0 {
			c.RecordRetryAfter(taskID, res.RetryAfterMs, time.Now().UnixMilli())
		}
		if res.Status == RefreshPermanentReject || res.Status == RefreshMissingContext ||
			res.Status == RefreshPluginDisabled || res.Status == RefreshAuthRequired ||
			res.Status == RefreshRateLimited {
			c.MarkTerminalStop(taskID)
		}
	}

	c.mu.Lock()
	flight.res = res
	close(flight.done)
	if c.inFlight[taskID] == flight {
		delete(c.inFlight, taskID)
	}
	c.mu.Unlock()
	return res
}

var (
	retryAfterTagRe = regexp.MustCompile(`(?i)retry[_-]?after(?:_s)?\s*[=:]\s*(\d+)\s*s?`)
	permanentHints  = []string{
		"file deleted", "deleted", "banned", "invalid password", "wrong password",
		"share expired", "permanent_reject", "permission denied", "no permission",
		"文件已删除", "分享已失效", "提取码错误", "密码错误", "已被封禁", "无权限访问", "不存在或已删除",
	}
	sensitiveHeaderSet = map[string]bool{
		"authorization":       true,
		"cookie":              true,
		"proxy-authorization": true,
	}
)

// ParseRetryAfterMs 从错误消息或响应文本提取 Retry-After 毫秒数。
func ParseRetryAfterMs(raw string) int64 {
	text := strings.TrimSpace(raw)
	if text == "" {
		return 0
	}
	if sec, err := strconv.ParseInt(text, 10, 64); err == nil && sec > 0 {
		if sec > 86400 {
			sec = 86400
		}
		return sec * 1000
	}
	if m := retryAfterTagRe.FindStringSubmatch(text); len(m) == 2 {
		if sec, err := strconv.ParseInt(m[1], 10, 64); err == nil && sec > 0 {
			if sec > 86400 {
				sec = 86400
			}
			return sec * 1000
		}
	}
	return 0
}

// IsPermanentRejection 判断 HTTP 状态与错误文本是否属于永久拒绝（立即停止，绝不循环）。
func IsPermanentRejection(httpStatus int, reason string) bool {
	if httpStatus == 451 {
		return true
	}
	low := strings.ToLower(reason)
	for _, hint := range permanentHints {
		if strings.Contains(low, hint) {
			return true
		}
	}
	if httpStatus == 404 && !strings.Contains(low, "cdn") && !strings.Contains(low, "range") {
		return true
	}
	return false
}

func originOfURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" {
		switch scheme {
		case "https":
			port = "443"
		case "http":
			port = "80"
		}
	}
	if port != "" {
		return scheme + "://" + host + ":" + port
	}
	return scheme + "://" + host
}

// SanitizeHeadersForOrigin 跨源换链剥离旧源敏感认证头（Authorization / Cookie / Proxy-Authorization），
// 仅保留插件针对新源显式返回的头。
func SanitizeHeadersForOrigin(oldURL, newURL string, oldHeaders, returnedHeaders map[string]string) map[string]string {
	oldOrigin := originOfURL(oldURL)
	newOrigin := originOfURL(newURL)
	sameOrigin := oldOrigin != "" && oldOrigin == newOrigin

	out := map[string]string{}
	returnedLower := map[string]bool{}
	for k := range returnedHeaders {
		returnedLower[strings.ToLower(strings.TrimSpace(k))] = true
	}
	for k, v := range oldHeaders {
		kl := strings.ToLower(strings.TrimSpace(k))
		if kl == "" || returnedLower[kl] {
			continue
		}
		if !sameOrigin && sensitiveHeaderSet[kl] {
			continue
		}
		out[k] = v
	}
	for k, v := range returnedHeaders {
		key := strings.TrimSpace(k)
		if key != "" && strings.TrimSpace(v) != "" {
			out[key] = v
		}
	}
	return out
}

func isUnimplementedOnRefreshErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrMethodNotImplemented) {
		return true
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "does not implement 'onrefreshdownloadlink'") ||
		strings.Contains(low, "unsupported operation") ||
		strings.Contains(low, "method not implemented")
}

// InvokePluginRefresh 执行插件优先刷链：
//   1. 已实现 onRefreshDownloadLink -> 直接调用；若报错严禁吞错回退到 getDownloadLink！
//   2. 仅未实现 onRefreshDownloadLink 时 -> 按 SourceMeta + AccountID 重建 getDownloadLink
//      （夸克分享缺 stoken 或会话过期先调 resolveShare；蓝奏缺 shareId 直接停止不回传旧直链）。
func InvokePluginRefresh(
	ctx context.Context,
	access RefreshPluginAccess,
	providerID string,
	task store.DownloadRecord,
	httpStatus int,
	reason string,
) RefreshResult {
	if !access.IsProviderEnabled(providerID) {
		return RefreshResult{
			Status: RefreshPluginDisabled,
			Reason: fmt.Sprintf("插件 %s 已停用或不可用，断点已保留", providerID),
		}
	}

	meta := task.SourceMeta
	payload := map[string]any{
		"url":              task.URL,
		"headers":          task.Headers,
		"fileId":           meta["id"],
		"fid":              meta["id"],
		"fileName":         task.FileName,
		"shareId":          meta["shareId"],
		"shareUrl":         meta["shareUrl"],
		"passCode":         meta["passCode"],
		"pwd":              meta["pwd"],
		"shareToken":       meta["shareToken"],
		"stoken":           meta["stoken"],
		"fidToken":         meta["fidToken"],
		"path":             meta["path"],
		"accountId":        task.AccountID,
		"httpStatus":       httpStatus,
		"reason":           reason,
		"refreshReference": meta,
	}

	if access.HasMethod(providerID, "onRefreshDownloadLink") {
		raw, err := access.CallMethod(ctx, providerID, "onRefreshDownloadLink", payload)
		if err == nil {
			return parseRefreshJSON(raw, task, "plugin:"+providerID+":onRefreshDownloadLink")
		}
		if !isUnimplementedOnRefreshErr(err) {
			// 已实现回调报错：严禁吞错回退到 getDownloadLink！
			return classifyRefreshErr(err)
		}
	}

	return legacyReconstructPluginRefresh(ctx, access, providerID, task, httpStatus, reason)
}

func legacyReconstructPluginRefresh(
	ctx context.Context,
	access RefreshPluginAccess,
	providerID string,
	task store.DownloadRecord,
	httpStatus int,
	reason string,
) RefreshResult {
	meta := task.SourceMeta
	if len(meta) == 0 {
		return RefreshResult{Status: RefreshMissingContext, Reason: "旧插件缺少 SourceMeta 刷新上下文，已保留断点"}
	}
	shareID := strings.TrimSpace(meta["shareId"])
	fileID := strings.TrimSpace(meta["id"])
	if fileID == "" {
		fileID = strings.TrimSpace(meta["fileId"])
	}
	if fileID == "" {
		fileID = strings.TrimSpace(meta["fid"])
	}
	shareURL := strings.TrimSpace(meta["shareUrl"])
	if shareID == "" && fileID == "" && shareURL == "" {
		return RefreshResult{Status: RefreshMissingContext, Reason: "旧插件缺少 shareId/fileId 刷新上下文，已保留断点"}
	}

	norm := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(providerID)), "provider.")
	if norm == "lanzou" && shareID == "" && shareURL == "" {
		return RefreshResult{Status: RefreshMissingContext, Reason: "蓝奏旧插件缺少 shareId，拒绝传入旧直链，已保留断点"}
	}

	stoken := strings.TrimSpace(meta["stoken"])
	if stoken == "" {
		stoken = strings.TrimSpace(meta["shareToken"])
	}
	fidToken := strings.TrimSpace(meta["fidToken"])
	passCode := strings.TrimSpace(meta["passCode"])
	if passCode == "" {
		passCode = strings.TrimSpace(meta["pwd"])
	}

	if norm == "quark" && shareID != "" && (stoken == "" || httpStatus == 401 || httpStatus == 403 || httpStatus == 410 || httpStatus == 412) {
		su := shareURL
		if su == "" {
			su = "https://pan.quark.cn/s/" + shareID
		}
		rawShare, err := access.CallMethod(ctx, providerID, "resolveShare", map[string]any{
			"shareId":   shareID,
			"shareUrl":  su,
			"passCode":  passCode,
			"pwd":       passCode,
			"accountId": task.AccountID,
			"fileId":    fileID,
		})
		if err != nil {
			return classifyRefreshErr(err)
		}
		var parsed map[string]any
		if json.Unmarshal(rawShare, &parsed) == nil && parsed != nil {
			if s, ok := parsed["stoken"].(string); ok && strings.TrimSpace(s) != "" {
				stoken = strings.TrimSpace(s)
			} else if s, ok := parsed["shareToken"].(string); ok && strings.TrimSpace(s) != "" {
				stoken = strings.TrimSpace(s)
			}
			if ft, ok := parsed["fidToken"].(string); ok && strings.TrimSpace(ft) != "" {
				fidToken = strings.TrimSpace(ft)
			}
			if files, ok := parsed["files"].([]any); ok {
				for _, item := range files {
					m, ok := item.(map[string]any)
					if !ok {
						continue
					}
					if fmt.Sprint(m["fid"]) == fileID || fmt.Sprint(m["id"]) == fileID {
						if ft, ok := m["fidToken"].(string); ok && strings.TrimSpace(ft) != "" {
							fidToken = strings.TrimSpace(ft)
						}
						break
					}
				}
			}
		}
		if stoken == "" {
			return RefreshResult{Status: RefreshMissingContext, Reason: "夸克分享上下文刷新失败（缺 stoken），已保留断点"}
		}
	}

	// 注意：绝不把旧直链 task.URL 传入重建请求，防止旧插件原样返回！
	req := map[string]any{
		"fid":        fileID,
		"fileId":     fileID,
		"id":         fileID,
		"fileName":   task.FileName,
		"shareId":    shareID,
		"shareUrl":   shareURL,
		"passCode":   passCode,
		"pwd":        passCode,
		"stoken":     stoken,
		"shareToken": stoken,
		"fidToken":   fidToken,
		"path":       meta["path"],
		"accountId":  task.AccountID,
		"refresh":    true,
		"reason":     reason,
	}
	raw, err := access.CallMethod(ctx, providerID, "getDownloadLink", req)
	if err != nil {
		return classifyRefreshErr(err)
	}
	return parseRefreshJSON(raw, task, "plugin:"+providerID+":getDownloadLink_reconstruct")
}

func parseRefreshJSON(raw json.RawMessage, task store.DownloadRecord, source string) RefreshResult {
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed == nil {
		return RefreshResult{Status: RefreshFailed, Reason: "插件返回了无效的刷链 JSON"}
	}
	dl, _ := parsed["downloadUrl"].(string)
	if strings.TrimSpace(dl) == "" {
		dl, _ = parsed["url"].(string)
	}
	dl = strings.TrimSpace(dl)
	if dl == "" {
		if em, _ := parsed["error"].(string); strings.TrimSpace(em) != "" {
			return classifyRefreshErr(errors.New(em))
		}
		return RefreshResult{Status: RefreshFailed, Reason: "插件未返回有效下载地址"}
	}
	if sizeNum, ok := parsed["size"].(float64); ok && sizeNum > 0 && task.TotalBytes > 0 && int64(sizeNum) != task.TotalBytes {
		return RefreshResult{Status: RefreshFailed, Reason: fmt.Sprintf("刷新后文件大小不匹配（预期 %d，实际 %d），已保留断点", task.TotalBytes, int64(sizeNum))}
	}
	hdrs := map[string]string{}
	if hm, ok := parsed["headers"].(map[string]any); ok {
		for k, v := range hm {
			key := strings.TrimSpace(k)
			val := strings.TrimSpace(fmt.Sprint(v))
			if key != "" && val != "" && val != "<nil>" {
				hdrs[key] = val
			}
		}
	}
	return RefreshResult{
		Status:  RefreshOK,
		URL:     dl,
		Headers: hdrs,
		Source:  source,
	}
}

func classifyRefreshErr(err error) RefreshResult {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	low := strings.ToLower(msg)
	if ms := ParseRetryAfterMs(msg); ms > 0 || strings.Contains(low, "rate_limited") || strings.Contains(low, "429") {
		return RefreshResult{Status: RefreshRateLimited, RetryAfterMs: ms, Reason: nonEmptyOr(msg, "插件上游限流")}
	}
	if strings.Contains(low, "missing_refresh_context") || strings.Contains(low, "missing_context") {
		return RefreshResult{Status: RefreshMissingContext, Reason: nonEmptyOr(msg, "缺少刷新上下文")}
	}
	if strings.Contains(low, "auth_required") || strings.Contains(low, "not logged in") || strings.Contains(low, "未登录") {
		return RefreshResult{Status: RefreshAuthRequired, Reason: nonEmptyOr(msg, "绑定账号未登录或已失效")}
	}
	if strings.Contains(low, "permanent_reject") || IsPermanentRejection(0, msg) {
		return RefreshResult{Status: RefreshPermanentReject, Reason: nonEmptyOr(msg, "资源已被永久拒绝或删除")}
	}
	return RefreshResult{Status: RefreshFailed, Reason: nonEmptyOr(msg, "插件刷新失败")}
}

func nonEmptyOr(s, fallback string) string {
	if strings.TrimSpace(s) != "" {
		return s
	}
	return fallback
}
