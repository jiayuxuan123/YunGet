package parser

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	quarkDownloadUA            = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) quark-cloud-drive/2.5.20 Chrome/100.0.4896.160 Electron/18.3.5.4-b478491100 Safari/537.36 Channel/pckk_other_ch"
	ucDownloadUA               = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) uc-cloud-drive/2.5.20 Chrome/100.0.4896.160 Electron/18.3.5.4-b478491100 Safari/537.36 Channel/pckk_other_ch"
	tempSaveDirName            = "YunGet临时转存"
	quarkGuestFallbackMaxBytes = 50 * 1024 * 1024
)

type quarkUCConfig struct {
	isUC       bool
	label      string
	apiBase    string
	pr         string
	referer    string
	ua         string
	dlEndpoint string
}

func quarkUCPlatformConfig(platform string) (quarkUCConfig, bool) {
	switch platform {
	case "quark":
		apiBase := "https://drive-pc.quark.cn"
		return quarkUCConfig{
			isUC:       false,
			label:      "夸克",
			apiBase:    apiBase,
			pr:         "ucpro",
			referer:    "https://pan.quark.cn/",
			ua:         quarkDownloadUA,
			dlEndpoint: apiBase + "/1/clouddrive/file/download?pr=ucpro&fr=pc&sys=win32&ve=3.23.2",
		}, true
	case "uc":
		apiBase := "https://pc-api.uc.cn"
		return quarkUCConfig{
			isUC:       true,
			label:      "UC",
			apiBase:    apiBase,
			pr:         "UCBrowser",
			referer:    "https://drive.uc.cn/",
			ua:         ucDownloadUA,
			dlEndpoint: apiBase + "/1/clouddrive/file/download?pr=UCBrowser&fr=pc&sys=win32&ve=1.6.1",
		}, true
	default:
		return quarkUCConfig{}, false
	}
}

func isQuarkUCSpaceFullError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, kw := range []string{"32003", "空间不足", "空间已满", "容量不足", "容量已满", "not enough space", "space full", "capacity"} {
		if strings.Contains(msg, kw) {
			return true
		}
	}
	return false
}

func formatQuarkUCTransferError(label string, isUC bool, err error) error {
	if isQuarkUCSpaceFullError(err) {
		if isUC {
			return fmt.Errorf("%s网盘空间不足，请先清理%s网盘空间后重试（%w）", label, label, err)
		}
		return fmt.Errorf("夸克网盘空间不足，请先清理夸克网盘空间，或使用未登录游客模式下载 50MB 以内的小文件（%w）", err)
	}
	return fmt.Errorf("%s临时转存分享文件失败：%w", label, err)
}

// mergeSetCookies 将响应 Set-Cookie 中刷新的 Cookie 键值合并进已有 Cookie 头。
func mergeSetCookies(baseCookie string, setCookies []string) string {
	if len(setCookies) == 0 {
		return baseCookie
	}
	order := []string{}
	vals := map[string]string{}
	add := func(k, v string) {
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k == "" || v == "" {
			return
		}
		if _, ok := vals[k]; !ok {
			order = append(order, k)
		}
		vals[k] = v
	}
	for _, part := range strings.Split(baseCookie, ";") {
		if eq := strings.IndexByte(part, '='); eq > 0 {
			add(part[:eq], part[eq+1:])
		}
	}
	for _, sc := range setCookies {
		first := strings.TrimSpace(strings.Split(sc, ";")[0])
		if eq := strings.IndexByte(first, '='); eq > 0 {
			add(first[:eq], first[eq+1:])
		}
	}
	parts := make([]string, 0, len(order))
	for _, k := range order {
		parts = append(parts, k+"="+vals[k])
	}
	return strings.Join(parts, "; ")
}

var quarkMinCleanupDelay = 90 * time.Second

func quarkSafeCleanupDelay(sizeBytes int64) time.Duration {
	delay := quarkMinCleanupDelay
	if sizeBytes > 0 {
		// 按保守 512 KB/s 下载速度预留时间，上限 30 分钟，防止大文件被过早清理
		est := time.Duration(sizeBytes/(512*1024)) * time.Second
		if est > delay {
			delay = est
		}
		if delay > 30*time.Minute {
			delay = 30 * time.Minute
		}
	}
	return delay
}

func extractPugsCookie(setCookies []string) string {
	for _, sc := range setCookies {
		first := strings.TrimSpace(strings.Split(sc, ";")[0])
		if strings.HasPrefix(first, "__pugs=") && len(first) > len("__pugs=") {
			return first
		}
	}
	return ""
}

// tryQuarkDirectShareDownload 夸克登录态免保存直接换直链（不创建临时目录、不转存云盘）。
// 仅在服务端成功返回 download_url 时生效；若服务端返回非 0 码则返回该 code 供上层决定快速报错（31001）或回退转存。
func (r *Resolver) tryQuarkDirectShareDownload(
	ctx context.Context,
	cfg quarkUCConfig,
	cookie string,
	item ResolvedItem,
	targetFID string,
) (string, map[string]string, int, error) {
	payload := map[string]any{
		"fids":            []string{targetFID},
		"fids_token":      []string{item.FIDToken},
		"pwd_id":          item.ShareID,
		"stoken":          item.ShareToken,
		"speedup_session": "",
		"token":           "",
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.dlEndpoint, bytes.NewReader(raw))
	if err != nil {
		return "", nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", cfg.ua)
	req.Header.Set("Referer", cfg.referer)
	req.Header.Set("Origin", strings.TrimSuffix(cfg.referer, "/"))
	req.Header.Set("Cookie", cookie)
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", nil, 0, err
	}
	defer resp.Body.Close()

	mergedCookie := mergeSetCookies(cookie, resp.Header.Values("Set-Cookie"))
	var qr struct {
		Status  int    `json:"status"`
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    []struct {
			DownloadURL string `json:"download_url"`
			Size        int64  `json:"size"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&qr); err != nil {
		return "", nil, 0, err
	}
	if (qr.Status != 0 && qr.Status != 200) || qr.Code != 0 || len(qr.Data) == 0 || qr.Data[0].DownloadURL == "" {
		return "", nil, qr.Code, fmt.Errorf("%s免保存取链未放行（code=%d %s）", cfg.label, qr.Code, qr.Message)
	}
	hdrs := map[string]string{
		"User-Agent": cfg.ua,
		"Referer":    cfg.referer,
	}
	if mergedCookie != "" {
		hdrs["Cookie"] = mergedCookie
	}
	return qr.Data[0].DownloadURL, hdrs, 0, nil
}

// resolveQuarkOrUCDownload 1:1 复刻原版 QuarkApi.kt / UCApi.kt 的完整取链流程：
// - 夸克分享无 Cookie：走游客免登直链（≤50MB，提取响应 __pugs Cookie）；
// - 个人网盘文件（ShareID 为空）：直接 POST /1/clouddrive/file/download 取直链；
// - 分享文件（ShareID 非空且已登录）：静默转存到唯一临时子目录 → 轮询 /1/clouddrive/task 拿 save_as_top_fids[0] → 取高速直链 → 安全延迟清理临时文件。
func (r *Resolver) resolveQuarkOrUCDownload(ctx context.Context, platform, cookie string, item ResolvedItem) (string, map[string]string, error) {
	cfg, ok := quarkUCPlatformConfig(platform)
	if !ok {
		cfg, _ = quarkUCPlatformConfig("quark")
	}
	isUC := cfg.isUC
	label := cfg.label
	apiBase := cfg.apiBase
	pr := cfg.pr
	referer := cfg.referer
	ua := cfg.ua
	dlEndpoint := cfg.dlEndpoint

	targetFID := strings.TrimSpace(item.ID)
	if targetFID == "" {
		return "", nil, fmt.Errorf("%s文件缺少 fid", label)
	}

	isGuestShare := false
	var transferFallbackErr error
	var savedTempFID string
	var cleanupSubDirFID string
	var cleanupBaseDirFID string
	cleanupSucceeded := false
	cleanCookie := cookie
	defer func() {
		// 若已创建临时子目录/已转存文件，但后续提链或轮询失败，必须立即清理，避免反复重试把云盘空间占满
		if cleanupSucceeded {
			return
		}
		target := cleanupSubDirFID
		if target == "" {
			target = savedTempFID
		}
		if target == "" {
			return
		}
		cleanCtx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		r.deleteQuarkUCTempDir(cleanCtx, apiBase, pr, referer, ua, cleanCookie, target, cleanupBaseDirFID)
	}()
	if item.ShareID != "" && item.ShareToken != "" {
		if strings.TrimSpace(cookie) == "" {
			if isUC {
				return "", nil, fmt.Errorf("下载%s分享文件请先登录%s网盘账号", label, label)
			}
			isGuestShare = true
		} else {
			// 夸克登录态默认优先尝试「免保存直链」（与 Android QuarkApi.getShareDownloadLinkWithoutSave 1:1 对齐）：
			// 不建临时目录、不转存，直接携带分享凭证换直链；仅在服务端拒绝时才回退临时转存。
			if !isUC && strings.TrimSpace(item.FIDToken) != "" {
				noSaveURL, noSaveHdrs, noSaveCode, noSaveErr := r.tryQuarkDirectShareDownload(ctx, cfg, cookie, item, targetFID)
				if noSaveErr == nil && noSaveURL != "" {
					cleanupSucceeded = true
					return noSaveURL, noSaveHdrs, nil
				}
				if noSaveCode == 31001 {
					return "", nil, fmt.Errorf("夸克登录态已失效，请重新登录夸克网盘后再试")
				}
			}
			baseDir, subDir, newFID, transferErr := r.transferQuarkUCShareFile(ctx, apiBase, pr, referer, ua, cookie, item, targetFID)
			if baseDir != "" {
				cleanupBaseDirFID = baseDir
			}
			if subDir != "" {
				cleanupSubDirFID = subDir
			}
			if transferErr != nil {
				// 已登录夸克转存失败（如空间已满或触发风控）时，≤50MB 文件自动降级为游客免登直链
				if !isUC && item.Size > 0 && item.Size <= quarkGuestFallbackMaxBytes {
					isGuestShare = true
					transferFallbackErr = transferErr
				} else {
					return "", nil, formatQuarkUCTransferError(label, isUC, transferErr)
				}
			} else {
				savedTempFID = newFID
				targetFID = newFID
			}
		}
	}

	// 请求真实高速直链（已登录带最新 fid，夸克游客态带分享凭证换 __pugs）
	var payloadMap map[string]any
	if isGuestShare {
		payloadMap = map[string]any{
			"fids":            []string{targetFID},
			"fids_token":      []string{item.FIDToken},
			"pwd_id":          item.ShareID,
			"stoken":          item.ShareToken,
			"speedup_session": "",
			"token":           "",
		}
	} else {
		payloadMap = map[string]any{"fids": []string{targetFID}}
	}
	raw, _ := json.Marshal(payloadMap)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, dlEndpoint, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Referer", referer)
	req.Header.Set("Origin", strings.TrimSuffix(referer, "/"))
	if !isGuestShare && cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()

	setCookies := resp.Header.Values("Set-Cookie")
	mergedCookie := mergeSetCookies(cookie, setCookies)
	if !isGuestShare && mergedCookie != "" {
		cleanCookie = mergedCookie
	}
	if isGuestShare {
		mergedCookie = extractPugsCookie(setCookies)
	}
	var qr struct {
		Status  int    `json:"status"`
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    []struct {
			DownloadURL string `json:"download_url"`
			Size        int64  `json:"size"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&qr); err != nil {
		return "", nil, err
	}
	if (qr.Status != 0 && qr.Status != 200) || qr.Code != 0 || len(qr.Data) == 0 || qr.Data[0].DownloadURL == "" {
		if isGuestShare {
			var guestErr error
			switch qr.Code {
			case 23018:
				guestErr = fmt.Errorf("该文件超出夸克游客可获取的大小上限（约 50MB），请先登录夸克网盘再下载")
			case 31001:
				guestErr = fmt.Errorf("该分享需要登录夸克网盘后才能下载")
			default:
				guestErr = fmt.Errorf("%s取链失败（code=%d %s）", label, qr.Code, qr.Message)
			}
			if transferFallbackErr != nil {
				return "", nil, fmt.Errorf("%w（已登录转存亦失败：%v）", guestErr, formatQuarkUCTransferError(label, isUC, transferFallbackErr))
			}
			return "", nil, guestErr
		}
		return "", nil, fmt.Errorf("%s取链失败（code=%d %s）", label, qr.Code, qr.Message)
	}

	// 取链成功后按文件体积安全延迟清理临时转存文件（优先删除唯一子目录，避免误删进行中的大文件）
	cleanupSucceeded = true
	cleanTarget := cleanupSubDirFID
	if cleanTarget == "" {
		cleanTarget = savedTempFID
	}
	if cleanTarget != "" {
		fidToClean := cleanTarget
		ckCopy := mergedCookie
		sz := item.Size
		if qr.Data[0].Size > sz {
			sz = qr.Data[0].Size
		}
		delay := quarkSafeCleanupDelay(sz)
		go func() {
			if delay > 0 {
				t := time.NewTimer(delay)
				<-t.C
			}
			cleanCtx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			r.deleteQuarkUCTempDir(cleanCtx, apiBase, pr, referer, ua, ckCopy, fidToClean, cleanupBaseDirFID)
		}()
	}

	hdrs := map[string]string{
		"User-Agent": ua,
		"Referer":    referer,
	}
	if mergedCookie != "" {
		hdrs["Cookie"] = mergedCookie
	}
	return qr.Data[0].DownloadURL, hdrs, nil
}

func (r *Resolver) deleteQuarkUCTempDir(ctx context.Context, apiBase, pr, referer, ua, cookie, fidToClean, baseDirFID string) {
	if fidToClean == "" || cookie == "" {
		return
	}
	delRaw, _ := json.Marshal(map[string]any{
		"action_type":  2,
		"filelist":     []string{fidToClean},
		"exclude_fids": []string{},
	})
	delURL := fmt.Sprintf("%s/1/clouddrive/file/delete?pr=%s&fr=pc&uc_param_str=", apiBase, pr)
	delReq, err := http.NewRequestWithContext(ctx, http.MethodPost, delURL, bytes.NewReader(delRaw))
	if err != nil {
		return
	}
	delReq.Header.Set("Content-Type", "application/json")
	delReq.Header.Set("Cookie", cookie)
	delReq.Header.Set("User-Agent", ua)
	delReq.Header.Set("Referer", referer)
	if delResp, err := r.Client.Do(delReq); err == nil {
		delResp.Body.Close()
	}
	// 若外层「YunGet临时转存」目录已空，顺手清理空壳目录，避免网盘堆积空文件夹
	if baseDirFID != "" && baseDirFID != fidToClean {
		checkURL := fmt.Sprintf("%s/1/clouddrive/file/sort?pr=%s&fr=pc&pdir_fid=%s&_page=1&_size=10", apiBase, pr, url.QueryEscape(baseDirFID))
		if chkReq, err := http.NewRequestWithContext(ctx, http.MethodGet, checkURL, nil); err == nil {
			chkReq.Header.Set("Cookie", cookie)
			chkReq.Header.Set("User-Agent", ua)
			chkReq.Header.Set("Referer", referer)
			if chkResp, err := r.Client.Do(chkReq); err == nil {
				var lr struct {
					Data struct {
						List []json.RawMessage `json:"list"`
					} `json:"data"`
				}
				decErr := json.NewDecoder(io.LimitReader(chkResp.Body, 512<<10)).Decode(&lr)
				chkResp.Body.Close()
				if decErr == nil && len(lr.Data.List) == 0 {
					rmBaseRaw, _ := json.Marshal(map[string]any{
						"action_type":  2,
						"filelist":     []string{baseDirFID},
						"exclude_fids": []string{},
					})
					if rmReq, err := http.NewRequestWithContext(ctx, http.MethodPost, delURL, bytes.NewReader(rmBaseRaw)); err == nil {
						rmReq.Header.Set("Content-Type", "application/json")
						rmReq.Header.Set("Cookie", cookie)
						rmReq.Header.Set("User-Agent", ua)
						rmReq.Header.Set("Referer", referer)
						if rmResp, err := r.Client.Do(rmReq); err == nil {
							rmResp.Body.Close()
						}
					}
				}
			}
		}
	}
}

func (r *Resolver) transferQuarkUCShareFile(ctx context.Context, apiBase, pr, referer, ua, cookie string, item ResolvedItem, targetFID string) (baseDirFID, subDirFID, savedFID string, err error) {
	tempDirFID, subDir, err := r.ensureQuarkUCTempDir(ctx, apiBase, pr, referer, ua, cookie)
	if err != nil {
		return "", "", "", fmt.Errorf("准备临时转存目录失败：%w", err)
	}
	if tempDirFID != "" && tempDirFID != "0" {
		baseDirFID = tempDirFID
	}
	saveParent := tempDirFID
	if subDir != "" {
		saveParent = subDir
		subDirFID = subDir
	}
	taskID, err := r.saveQuarkUCShareFile(ctx, apiBase, pr, referer, ua, cookie, item.ShareID, item.ShareToken, targetFID, item.FIDToken, saveParent)
	if err != nil {
		return baseDirFID, subDirFID, "", err
	}
	newFID, err := r.pollQuarkUCTask(ctx, apiBase, pr, referer, ua, cookie, taskID)
	if err != nil {
		return baseDirFID, subDirFID, "", fmt.Errorf("等待转存完成失败：%w", err)
	}
	return baseDirFID, subDirFID, newFID, nil
}

// CleanupQuarkUCStaleTempDirs 扫描并清理夸克/UC 根目录下 YunGet临时转存 中遗留的 tr_* 临时子目录；
// 当临时子目录全部清空且无其他内容时，一并删除空壳 YunGet临时转存 目录，返回已清理的 tr_* 子目录数量。
func (r *Resolver) CleanupQuarkUCStaleTempDirs(ctx context.Context, platform, cookie string) int {
	cookie = strings.TrimSpace(cookie)
	if cookie == "" || r == nil || r.Client == nil {
		return 0
	}
	cfg, ok := quarkUCPlatformConfig(platform)
	if !ok {
		return 0
	}
	type dirEntry struct {
		FID      string `json:"fid"`
		FileName string `json:"file_name"`
		Dir      bool   `json:"dir"`
	}
	listDir := func(pdirFID string, page int) ([]dirEntry, bool) {
		listURL := fmt.Sprintf("%s/1/clouddrive/file/sort?pr=%s&fr=pc&pdir_fid=%s&_page=%d&_size=100&_sort=file_type:asc,updated_at:desc", cfg.apiBase, cfg.pr, url.QueryEscape(pdirFID), page)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
		if err != nil {
			return nil, false
		}
		req.Header.Set("Cookie", cookie)
		req.Header.Set("User-Agent", cfg.ua)
		req.Header.Set("Referer", cfg.referer)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, false
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, false
		}
		var lr struct {
			Code int `json:"code"`
			Data struct {
				List []dirEntry `json:"list"`
			} `json:"data"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&lr); err != nil || lr.Code != 0 {
			return nil, false
		}
		return lr.Data.List, true
	}
	deleteFIDs := func(fids []string) bool {
		if len(fids) == 0 {
			return true
		}
		delRaw, _ := json.Marshal(map[string]any{
			"action_type":  2,
			"filelist":     fids,
			"exclude_fids": []string{},
		})
		delURL := fmt.Sprintf("%s/1/clouddrive/file/delete?pr=%s&fr=pc&uc_param_str=", cfg.apiBase, cfg.pr)
		delReq, err := http.NewRequestWithContext(ctx, http.MethodPost, delURL, bytes.NewReader(delRaw))
		if err != nil {
			return false
		}
		delReq.Header.Set("Content-Type", "application/json")
		delReq.Header.Set("Cookie", cookie)
		delReq.Header.Set("User-Agent", cfg.ua)
		delReq.Header.Set("Referer", cfg.referer)
		delResp, err := r.Client.Do(delReq)
		if err != nil {
			return false
		}
		defer delResp.Body.Close()
		if delResp.StatusCode < 200 || delResp.StatusCode >= 300 {
			return false
		}
		var dr struct {
			Code int `json:"code"`
		}
		if err := json.NewDecoder(io.LimitReader(delResp.Body, 512<<10)).Decode(&dr); err != nil {
			return true
		}
		return dr.Code == 0
	}

	rootItems, ok := listDir("0", 1)
	if !ok {
		return 0
	}
	baseDirFID := ""
	for _, f := range rootItems {
		if f.Dir && f.FileName == tempSaveDirName && f.FID != "" {
			baseDirFID = f.FID
			break
		}
	}
	if baseDirFID == "" {
		return 0
	}

	staleFIDs := make([]string, 0)
	hasOtherEntries := false
	hasMorePages := false
	for page := 1; page <= 10; page++ {
		items, ok := listDir(baseDirFID, page)
		if !ok {
			return 0
		}
		for _, f := range items {
			if f.Dir && strings.HasPrefix(f.FileName, "tr_") && f.FID != "" {
				staleFIDs = append(staleFIDs, f.FID)
			} else {
				hasOtherEntries = true
			}
		}
		if len(items) < 100 {
			break
		}
		if page == 10 {
			hasMorePages = true
		}
	}

	cleaned := 0
	if len(staleFIDs) > 0 {
		if !deleteFIDs(staleFIDs) {
			return 0
		}
		cleaned = len(staleFIDs)
	}
	if !hasOtherEntries && !hasMorePages {
		_ = deleteFIDs([]string{baseDirFID})
	}
	return cleaned
}

func (r *Resolver) ensureQuarkUCTempDir(ctx context.Context, apiBase, pr, referer, ua, cookie string) (string, string, error) {
	listURL := fmt.Sprintf("%s/1/clouddrive/file/sort?pr=%s&fr=pc&pdir_fid=0&_page=1&_size=100&_sort=file_type:asc,updated_at:desc", apiBase, pr)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Referer", referer)
	baseDirFID := ""
	resp, err := r.Client.Do(req)
	if err == nil {
		var lr struct {
			Data struct {
				List []struct {
					FID      string `json:"fid"`
					FileName string `json:"file_name"`
					Dir      bool   `json:"dir"`
				} `json:"list"`
			} `json:"data"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&lr)
		resp.Body.Close()
		for _, f := range lr.Data.List {
			if f.Dir && f.FileName == tempSaveDirName && f.FID != "" {
				baseDirFID = f.FID
				break
			}
		}
	}

	createFolder := func(pdir, name string) string {
		mkBody, _ := json.Marshal(map[string]any{
			"pdir_fid":      pdir,
			"file_name":     name,
			"dir_path":      "",
			"dir_init_lock": false,
		})
		mkURL := fmt.Sprintf("%s/1/clouddrive/file?pr=%s&fr=pc", apiBase, pr)
		mkReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, mkURL, bytes.NewReader(mkBody))
		mkReq.Header.Set("Content-Type", "application/json")
		mkReq.Header.Set("Cookie", cookie)
		mkReq.Header.Set("User-Agent", ua)
		mkReq.Header.Set("Referer", referer)
		mkResp, err := r.Client.Do(mkReq)
		if err != nil {
			return ""
		}
		defer mkResp.Body.Close()
		var mr struct {
			Data struct {
				FID string `json:"fid"`
			} `json:"data"`
		}
		_ = json.NewDecoder(io.LimitReader(mkResp.Body, 1<<20)).Decode(&mr)
		return strings.TrimSpace(mr.Data.FID)
	}

	if baseDirFID == "" {
		if created := createFolder("0", tempSaveDirName); created != "" {
			baseDirFID = created
		} else {
			baseDirFID = "0"
		}
	}
	subDirFID := ""
	if baseDirFID != "" && baseDirFID != "0" {
		subName := fmt.Sprintf("tr_%d", time.Now().UnixNano())
		subDirFID = createFolder(baseDirFID, subName)
	}
	return baseDirFID, subDirFID, nil
}

func (r *Resolver) saveQuarkUCShareFile(ctx context.Context, apiBase, pr, referer, ua, cookie, shareID, stoken, fid, fidToken, toPdirFID string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"pwd_id":         shareID,
		"stoken":         stoken,
		"pdir_fid":       "0",
		"to_pdir_fid":    toPdirFID,
		"fid_list":       []string{fid},
		"fid_token_list": []string{fidToken},
		"scene":          "link",
	})
	saveURL := fmt.Sprintf("%s/1/clouddrive/share/sharepage/save?pr=%s&fr=pc", apiBase, pr)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, saveURL, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Referer", referer)
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var sr struct {
		Status  int    `json:"status"`
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			TaskID string `json:"task_id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&sr); err != nil {
		return "", err
	}
	if sr.Data.TaskID == "" {
		return "", fmt.Errorf("code=%d %s", sr.Code, sr.Message)
	}
	return sr.Data.TaskID, nil
}

func (r *Resolver) pollQuarkUCTask(ctx context.Context, apiBase, pr, referer, ua, cookie, taskID string) (string, error) {
	pollURL := fmt.Sprintf("%s/1/clouddrive/task?pr=%s&fr=pc&task_id=%s&retry_index=0", apiBase, pr, url.QueryEscape(taskID))
	for i := 0; i < 15; i++ {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, pollURL, nil)
		req.Header.Set("Cookie", cookie)
		req.Header.Set("User-Agent", ua)
		req.Header.Set("Referer", referer)
		resp, err := r.Client.Do(req)
		if err == nil {
			var tr struct {
				Status  int    `json:"status"`
				Message string `json:"message"`
				Data    struct {
					Status     int   `json:"status"`
					TaskStatus int   `json:"task_status"`
					FinishedAt int64 `json:"finished_at"`
					SaveAs     struct {
						TopFIDs []string `json:"save_as_top_fids"`
					} `json:"save_as"`
				} `json:"data"`
			}
			_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tr)
			resp.Body.Close()
			finished := tr.Data.FinishedAt > 0 || tr.Data.Status == 2 || tr.Data.TaskStatus == 2
			if finished && len(tr.Data.SaveAs.TopFIDs) > 0 && tr.Data.SaveAs.TopFIDs[0] != "" {
				return tr.Data.SaveAs.TopFIDs[0], nil
			}
			if tr.Data.Status == 3 || tr.Data.TaskStatus == 3 {
				return "", fmt.Errorf("转存任务失败：%s", tr.Message)
			}
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(600 * time.Millisecond):
		}
	}
	return "", fmt.Errorf("等待网盘转存超时")
}
