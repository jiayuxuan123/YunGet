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
	quarkDownloadUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) quark-cloud-drive/2.5.20 Chrome/100.0.4896.160 Electron/18.3.5.4-b478491100 Safari/537.36 Channel/pckk_other_ch"
	ucDownloadUA    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) uc-cloud-drive/2.5.20 Chrome/100.0.4896.160 Electron/18.3.5.4-b478491100 Safari/537.36 Channel/pckk_other_ch"
	tempSaveDirName = "YunGet临时转存"
)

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

// resolveQuarkOrUCDownload 1:1 复刻原版 QuarkApi.kt / UCApi.kt 的完整取链流程：
// - 夸克分享无 Cookie：走游客免登直链（≤50MB，提取响应 __pugs Cookie）；
// - 个人网盘文件（ShareID 为空）：直接 POST /1/clouddrive/file/download 取直链；
// - 分享文件（ShareID 非空且已登录）：静默转存到唯一临时子目录 → 轮询 /1/clouddrive/task 拿 save_as_top_fids[0] → 取高速直链 → 安全延迟清理临时文件。
func (r *Resolver) resolveQuarkOrUCDownload(ctx context.Context, platform, cookie string, item ResolvedItem) (string, map[string]string, error) {
	isUC := platform == "uc"
	label := "夸克"
	apiBase := "https://drive-pc.quark.cn"
	pr := "ucpro"
	referer := "https://pan.quark.cn/"
	ua := quarkDownloadUA
	dlEndpoint := apiBase + "/1/clouddrive/file/download?pr=ucpro&fr=pc&sys=win32&ve=3.23.2"
	if isUC {
		label = "UC"
		apiBase = "https://pc-api.uc.cn"
		pr = "UCBrowser"
		referer = "https://drive.uc.cn/"
		ua = ucDownloadUA
		dlEndpoint = apiBase + "/1/clouddrive/file/download?pr=UCBrowser&fr=pc&sys=win32&ve=1.6.1"
	}

	targetFID := strings.TrimSpace(item.ID)
	if targetFID == "" {
		return "", nil, fmt.Errorf("%s文件缺少 fid", label)
	}

	isGuestShare := false
	var savedTempFID string
	var cleanupSubDirFID string
	var cleanupBaseDirFID string
	if item.ShareID != "" && item.ShareToken != "" {
		if strings.TrimSpace(cookie) == "" {
			if isUC {
				return "", nil, fmt.Errorf("下载%s分享文件请先登录%s网盘账号", label, label)
			}
			isGuestShare = true
		} else {
			tempDirFID, subDirFID, err := r.ensureQuarkUCTempDir(ctx, apiBase, pr, referer, ua, cookie)
			if err != nil {
				return "", nil, fmt.Errorf("%s准备临时转存目录失败：%w", label, err)
			}
			if tempDirFID != "" && tempDirFID != "0" {
				cleanupBaseDirFID = tempDirFID
			}
			saveParent := tempDirFID
			if subDirFID != "" {
				saveParent = subDirFID
				cleanupSubDirFID = subDirFID
			}
			taskID, err := r.saveQuarkUCShareFile(ctx, apiBase, pr, referer, ua, cookie, item.ShareID, item.ShareToken, targetFID, item.FIDToken, saveParent)
			if err != nil {
				return "", nil, fmt.Errorf("%s临时转存分享文件失败：%w", label, err)
			}
			newFID, err := r.pollQuarkUCTask(ctx, apiBase, pr, referer, ua, cookie, taskID)
			if err != nil {
				return "", nil, fmt.Errorf("%s等待转存完成失败：%w", label, err)
			}
			savedTempFID = newFID
			targetFID = newFID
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
			switch qr.Code {
			case 23018:
				return "", nil, fmt.Errorf("该文件超出夸克游客可获取的大小上限（约 50MB），请先登录夸克网盘再下载")
			case 31001:
				return "", nil, fmt.Errorf("该分享需要登录夸克网盘后才能下载")
			}
		}
		return "", nil, fmt.Errorf("%s取链失败（code=%d %s）", label, qr.Code, qr.Message)
	}

	// 取链成功后按文件体积安全延迟清理临时转存文件（优先删除唯一子目录，避免误删进行中的大文件）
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
			delRaw, _ := json.Marshal(map[string]any{
				"action_type":  2,
				"filelist":     []string{fidToClean},
				"exclude_fids": []string{},
			})
			delURL := fmt.Sprintf("%s/1/clouddrive/file/delete?pr=%s&fr=pc&uc_param_str=", apiBase, pr)
			delReq, err := http.NewRequestWithContext(cleanCtx, http.MethodPost, delURL, bytes.NewReader(delRaw))
			if err != nil {
				return
			}
			delReq.Header.Set("Content-Type", "application/json")
			delReq.Header.Set("Cookie", ckCopy)
			delReq.Header.Set("User-Agent", ua)
			delReq.Header.Set("Referer", referer)
			if delResp, err := r.Client.Do(delReq); err == nil {
				delResp.Body.Close()
			}
			// 若外层「YunGet临时转存」目录已空，顺手清理空壳目录，避免网盘堆积空文件夹
			if cleanupBaseDirFID != "" && cleanupBaseDirFID != fidToClean {
				checkURL := fmt.Sprintf("%s/1/clouddrive/file/sort?pr=%s&fr=pc&pdir_fid=%s&_page=1&_size=10", apiBase, pr, url.QueryEscape(cleanupBaseDirFID))
				if chkReq, err := http.NewRequestWithContext(cleanCtx, http.MethodGet, checkURL, nil); err == nil {
					chkReq.Header.Set("Cookie", ckCopy)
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
								"filelist":     []string{cleanupBaseDirFID},
								"exclude_fids": []string{},
							})
							if rmReq, err := http.NewRequestWithContext(cleanCtx, http.MethodPost, delURL, bytes.NewReader(rmBaseRaw)); err == nil {
								rmReq.Header.Set("Content-Type", "application/json")
								rmReq.Header.Set("Cookie", ckCopy)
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
