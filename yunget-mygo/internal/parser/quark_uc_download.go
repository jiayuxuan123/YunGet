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

// resolveQuarkOrUCDownload 1:1 复刻原版 QuarkApi.kt / UCApi.kt 的完整取链流程：
// - 个人网盘文件（ShareID 为空）：直接 POST /1/clouddrive/file/download 取直链；
// - 分享文件（ShareID 非空）：先静默转存到「YunGet临时转存」→ 轮询 /1/clouddrive/task 拿 save_as_top_fids[0] → 用自己网盘的新 fid 取高速直链 → 异步清理临时文件，彻底解决 code=21001 file not found。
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

	var savedTempFID string
	if item.ShareID != "" && item.ShareToken != "" {
		if strings.TrimSpace(cookie) == "" {
			return "", nil, fmt.Errorf("下载%s分享文件请先登录%s网盘账号", label, label)
		}
		tempDirFID, err := r.ensureQuarkUCTempDir(ctx, apiBase, pr, referer, ua, cookie)
		if err != nil {
			return "", nil, fmt.Errorf("%s准备临时转存目录失败：%w", label, err)
		}
		taskID, err := r.saveQuarkUCShareFile(ctx, apiBase, pr, referer, ua, cookie, item.ShareID, item.ShareToken, targetFID, item.FIDToken, tempDirFID)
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

	// 请求真实高速直链（带最新 fid）
	raw, _ := json.Marshal(map[string]any{"fids": []string{targetFID}})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, dlEndpoint, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Referer", referer)
	req.Header.Set("Origin", strings.TrimSuffix(referer, "/"))
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()

	mergedCookie := mergeSetCookies(cookie, resp.Header.Values("Set-Cookie"))
	var qr struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    []struct {
			DownloadURL string `json:"download_url"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&qr); err != nil {
		return "", nil, err
	}
	if qr.Code != 0 || len(qr.Data) == 0 || qr.Data[0].DownloadURL == "" {
		return "", nil, fmt.Errorf("%s取链失败（code=%d %s）", label, qr.Code, qr.Message)
	}

	// 取链成功后异步清理临时转存文件（不阻塞下载，保持个人网盘整洁）
	if savedTempFID != "" {
		fidToClean := savedTempFID
		ckCopy := mergedCookie
		go func() {
			time.Sleep(8 * time.Second)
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

func (r *Resolver) ensureQuarkUCTempDir(ctx context.Context, apiBase, pr, referer, ua, cookie string) (string, error) {
	listURL := fmt.Sprintf("%s/1/clouddrive/file/sort?pr=%s&fr=pc&pdir_fid=0&_page=1&_size=100&_sort=file_type:asc,updated_at:desc", apiBase, pr)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Referer", referer)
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
				return f.FID, nil
			}
		}
	}

	// 未找到则新建 YunGet临时转存
	mkBody, _ := json.Marshal(map[string]any{
		"pdir_fid":      "0",
		"file_name":     tempSaveDirName,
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
		return "0", nil // 建目录失败时回退根目录
	}
	defer mkResp.Body.Close()
	var mr struct {
		Data struct {
			FID string `json:"fid"`
		} `json:"data"`
	}
	_ = json.NewDecoder(io.LimitReader(mkResp.Body, 1<<20)).Decode(&mr)
	if mr.Data.FID != "" {
		return mr.Data.FID, nil
	}
	return "0", nil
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
