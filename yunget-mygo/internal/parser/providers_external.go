package parser

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func parseAliyunSession(raw string) (accessToken, refreshToken, driveID string) {
	trimmed := strings.TrimSpace(raw)
	var m map[string]any
	if json.Unmarshal([]byte(trimmed), &m) == nil && m != nil {
		getStr := func(keys ...string) string {
			for _, k := range keys {
				if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
					return strings.TrimSpace(v)
				}
			}
			return ""
		}
		accessToken = getStr("access_token", "accessToken")
		refreshToken = getStr("refresh_token", "refreshToken")
		driveID = getStr("resource_drive_id", "default_drive_id", "drive_id")
		return
	}
	if strings.Count(trimmed, ".") == 2 && len(trimmed) > 60 {
		accessToken = strings.TrimSpace(strings.TrimPrefix(trimmed, "Bearer "))
	} else {
		refreshToken = trimmed
	}
	return
}

func (r *Resolver) refreshAliyunToken(ctx context.Context, refreshToken string) (string, string, error) {
	body, _ := json.Marshal(map[string]any{
		"grant_type":    "refresh_token",
		"refresh_token": refreshToken,
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://auth.alipan.com/v2/account/token", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", uaChromeDesktop)
	req.Header.Set("Origin", "https://www.alipan.com")
	req.Header.Set("Referer", "https://www.alipan.com/")
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var out struct {
		AccessToken     string `json:"access_token"`
		DefaultDriveID  string `json:"default_drive_id"`
		ResourceDriveID string `json:"resource_drive_id"`
		Message         string `json:"message"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
	if out.AccessToken == "" {
		return "", "", fmt.Errorf("阿里云盘刷新 Token 失败：%s", out.Message)
	}
	drv := out.ResourceDriveID
	if drv == "" {
		drv = out.DefaultDriveID
	}
	return out.AccessToken, drv, nil
}

func (r *Resolver) ensureAliyunAccess(ctx context.Context, secret string) (string, string, error) {
	at, rt, drv := parseAliyunSession(secret)
	if at == "" && rt != "" {
		var err error
		at, drv, err = r.refreshAliyunToken(ctx, rt)
		if err != nil {
			return "", "", err
		}
	}
	if at == "" {
		return "", "", fmt.Errorf("请填写阿里云盘 refresh_token 或 token JSON")
	}
	if drv == "" {
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://user.alipan.com/v2/user/get", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+at)
		req.Header.Set("User-Agent", uaChromeDesktop)
		if resp, err := r.Client.Do(req); err == nil {
			var u struct {
				DefaultDriveID  string `json:"default_drive_id"`
				ResourceDriveID string `json:"resource_drive_id"`
			}
			_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&u)
			resp.Body.Close()
			if u.ResourceDriveID != "" {
				drv = u.ResourceDriveID
			} else {
				drv = u.DefaultDriveID
			}
		}
	}
	if drv == "" {
		return "", "", fmt.Errorf("未能获取阿里云盘 drive_id，请检查 Token 是否过期")
	}
	return at, drv, nil
}

func extractWopanCred(secret string) (token, cookie string) {
	trimmed := strings.TrimSpace(secret)
	if trimmed == "" {
		return "", ""
	}
	var m map[string]any
	if json.Unmarshal([]byte(trimmed), &m) == nil && m != nil {
		for _, k := range []string{"accessToken", "access_token", "psToken", "wo_token", "token"} {
			if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
				token = strings.TrimSpace(v)
				break
			}
		}
		if v, ok := m["cookie"].(string); ok {
			cookie = strings.TrimSpace(v)
		}
		if token == "" && cookie != "" {
			cm := ParseCookieMap(cookie)
			for _, k := range []string{"accesstoken", "pstoken", "wo_token", "token"} {
				if v := strings.TrimSpace(cm[k]); len(v) >= 12 {
					token = v
					break
				}
			}
		}
		return token, cookie
	}
	if strings.Contains(trimmed, "=") && (strings.Contains(trimmed, ";") || strings.Contains(strings.ToLower(trimmed), "token=")) {
		cookie = trimmed
		cm := ParseCookieMap(trimmed)
		for _, k := range []string{"accesstoken", "pstoken", "wo_token", "token"} {
			if v := strings.TrimSpace(cm[k]); len(v) >= 12 {
				token = v
				break
			}
		}
		return token, cookie
	}
	return trimmed, ""
}

func weiyunGtk(cookie string) string {
	for _, part := range strings.Split(cookie, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), "wyctoken") && strings.TrimSpace(kv[1]) != "" {
			return strings.TrimSpace(kv[1])
		}
	}
	key := ""
	for _, name := range []string{"p_skey", "skey"} {
		for _, part := range strings.Split(cookie, ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), name) && strings.TrimSpace(kv[1]) != "" {
				key = strings.TrimSpace(kv[1])
				break
			}
		}
		if key != "" {
			break
		}
	}
	if key == "" {
		return "5381"
	}
	var h int64 = 5381
	for _, c := range key {
		h += (h << 5) + int64(c)
	}
	return strconv.FormatInt(h&0x7fffffff, 10)
}

func (r *Resolver) listExternalDriveDir(ctx context.Context, platform, secret, parentID, kw string) ([]ResolvedItem, error) {
	switch platform {
	case "aliyun":
		at, drv, err := r.ensureAliyunAccess(ctx, secret)
		if err != nil {
			return nil, err
		}
		pdir := parentID
		if pdir == "" {
			pdir = "root"
		}
		payload, _ := json.Marshal(map[string]any{
			"drive_id":        drv,
			"parent_file_id":  pdir,
			"limit":           100,
			"order_by":        "updated_at",
			"order_direction": "DESC",
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.alipan.com/adrive/v3/file/list", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+at)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://www.alipan.com/")
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var ar struct {
			Items []struct {
				FileID string `json:"file_id"`
				Name   string `json:"name"`
				Size   int64  `json:"size"`
				Type   string `json:"type"`
			} `json:"items"`
			Message string `json:"message"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&ar); err != nil {
			return nil, err
		}
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("阿里云盘目录读取失败：%s (HTTP %d)", ar.Message, resp.StatusCode)
		}
		items := make([]ResolvedItem, 0, len(ar.Items))
		for _, f := range ar.Items {
			if kw != "" && !strings.Contains(strings.ToLower(f.Name), strings.ToLower(kw)) {
				continue
			}
			items = append(items, ResolvedItem{
				ID: f.FileID, Name: f.Name, Size: f.Size, IsDir: f.Type == "folder",
				Platform: "aliyun", ParentID: pdir, ShareID: drv,
			})
		}
		return items, nil

	case "tianyi":
		fid := parentID
		if fid == "" {
			fid = "-11"
		}
		u := "https://cloud.189.cn/api/open/file/listFiles.action?pageSize=100&pageNum=1&mediaType=0&folderId=" +
			url.QueryEscape(fid) + "&iconOption=5&orderBy=lastOpTime&descending=true"
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("Cookie", secret)
		req.Header.Set("Accept", "application/json;charset=UTF-8")
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://cloud.189.cn/")
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var tr struct {
			ResCode    int    `json:"res_code"`
			ResMessage string `json:"res_message"`
			FileListAO struct {
				FolderList []struct {
					ID   json.Number `json:"id"`
					Name string      `json:"name"`
				} `json:"folderList"`
				FileList []struct {
					ID   json.Number `json:"id"`
					Name string      `json:"name"`
					Size int64       `json:"size"`
				} `json:"fileList"`
			} `json:"fileListAO"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&tr); err != nil {
			return nil, err
		}
		if tr.ResCode != 0 {
			return nil, fmt.Errorf("天翼云盘目录失败：%s (%d)", tr.ResMessage, tr.ResCode)
		}
		items := make([]ResolvedItem, 0, len(tr.FileListAO.FolderList)+len(tr.FileListAO.FileList))
		for _, d := range tr.FileListAO.FolderList {
			if kw != "" && !strings.Contains(strings.ToLower(d.Name), strings.ToLower(kw)) {
				continue
			}
			items = append(items, ResolvedItem{ID: d.ID.String(), Name: d.Name, IsDir: true, Platform: "tianyi", ParentID: fid})
		}
		for _, f := range tr.FileListAO.FileList {
			if kw != "" && !strings.Contains(strings.ToLower(f.Name), strings.ToLower(kw)) {
				continue
			}
			items = append(items, ResolvedItem{ID: f.ID.String(), Name: f.Name, Size: f.Size, IsDir: false, Platform: "tianyi", ParentID: fid})
		}
		return items, nil

	case "pikpak":
		at, _, _ := parseAliyunSession(secret)
		if at == "" {
			at = strings.TrimSpace(strings.TrimPrefix(secret, "Bearer "))
		}
		u := "https://api-drive.mypikpak.com/drive/v1/files?parent_id=" + url.QueryEscape(parentID) +
			"&limit=100&filters=" + url.QueryEscape(`{"trashed":{"eq":false}}`)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("Authorization", "Bearer "+at)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var pr struct {
			Files []struct {
				ID   string      `json:"id"`
				Name string      `json:"name"`
				Size json.Number `json:"size"`
				Kind string      `json:"kind"`
			} `json:"files"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&pr); err != nil {
			return nil, err
		}
		items := make([]ResolvedItem, 0, len(pr.Files))
		for _, f := range pr.Files {
			if kw != "" && !strings.Contains(strings.ToLower(f.Name), strings.ToLower(kw)) {
				continue
			}
			sz, _ := f.Size.Int64()
			items = append(items, ResolvedItem{ID: f.ID, Name: f.Name, Size: sz, IsDir: f.Kind == "drive#folder", Platform: "pikpak", ParentID: parentID})
		}
		return items, nil

	case "weiyun":
		gtk := weiyunGtk(secret)
		envBody := map[string]any{
			"req_header": map[string]any{"cmd": "DiskUserInfoGet", "main_v": 11, "sub_v": 1, "encrypt": 0, "msg_seq": time.Now().Unix() & 0x7fffffff, "source": 30111},
			"req_body":   map[string]any{"ReqMsg_body": map[string]any{"ext_req_head": map[string]any{}, ".weiyun.DiskUserInfoGetMsgReq_body": map[string]any{}}},
		}
		rawEnv, _ := json.Marshal(envBody)
		outer, _ := json.Marshal(map[string]string{"data": string(rawEnv)})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://www.weiyun.com/webapp/json/weiyunQdiskClient/DiskUserInfoGet?g_tk="+url.QueryEscape(gtk), bytes.NewReader(outer))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", secret)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://www.weiyun.com/disk")
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		rawInfo, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		var infoMap map[string]any
		_ = json.Unmarshal(rawInfo, &infoMap)
		mainDir := parentID
		if mainDir == "" {
			if s := string(rawInfo); strings.Contains(s, "main_dir_key") {
				if idx := strings.Index(s, `"main_dir_key":"`); idx > 0 {
					rest := s[idx+16:]
					if end := strings.Index(rest, `"`); end > 0 {
						mainDir = rest[:end]
					}
				}
			}
		}
		listEnv := map[string]any{
			"req_header": map[string]any{"cmd": "DiskDirBatchList", "main_v": 11, "sub_v": 1, "encrypt": 0, "msg_seq": (time.Now().Unix() + 1) & 0x7fffffff, "source": 30111},
			"req_body": map[string]any{"ReqMsg_body": map[string]any{
				"ext_req_head": map[string]any{},
				".weiyun.DiskDirBatchListMsgReq_body": map[string]any{
					"dir_list": []map[string]any{{"get_type": 0, "start": 0, "count": 100, "sort_field": 2, "dir_key": mainDir}},
				},
			}},
		}
		rawListEnv, _ := json.Marshal(listEnv)
		outerList, _ := json.Marshal(map[string]string{"data": string(rawListEnv)})
		req2, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://www.weiyun.com/webapp/json/weiyunQdiskClient/DiskDirBatchList?g_tk="+url.QueryEscape(gtk), bytes.NewReader(outerList))
		req2.Header.Set("Content-Type", "application/json")
		req2.Header.Set("Cookie", secret)
		req2.Header.Set("User-Agent", uaChromeDesktop)
		req2.Header.Set("Referer", "https://www.weiyun.com/disk")
		resp2, err := r.Client.Do(req2)
		if err != nil {
			return nil, err
		}
		defer resp2.Body.Close()
		var wr struct {
			Data struct {
				RspBody struct {
					RspMsgBody struct {
						Body struct {
							DirList []struct {
								DirList []struct {
									DirKey  string `json:"dir_key"`
									DirName string `json:"dir_name"`
								} `json:"dir_list"`
								FileList []struct {
									FileID   string `json:"file_id"`
									Filename string `json:"filename"`
									FileSize int64  `json:"file_size"`
								} `json:"file_list"`
							} `json:"dir_list"`
						} `json:".weiyun.DiskDirBatchListMsgRsp_body"`
					} `json:"RspMsg_body"`
				} `json:"rsp_body"`
			} `json:"data"`
		}
		if err := json.NewDecoder(io.LimitReader(resp2.Body, 4<<20)).Decode(&wr); err != nil {
			return nil, err
		}
		var items []ResolvedItem
		if len(wr.Data.RspBody.RspMsgBody.Body.DirList) > 0 {
			first := wr.Data.RspBody.RspMsgBody.Body.DirList[0]
			for _, d := range first.DirList {
				items = append(items, ResolvedItem{ID: d.DirKey, Name: d.DirName, IsDir: true, Platform: "weiyun", ParentID: mainDir})
			}
			for _, f := range first.FileList {
				items = append(items, ResolvedItem{ID: f.FileID, Name: f.Filename, Size: f.FileSize, IsDir: false, Platform: "weiyun", ParentID: mainDir, Path: mainDir})
			}
		}
		return items, nil

	case "wopan":
		dirID := parentID
		if dirID == "" {
			dirID = "0"
		}
		woToken, woCookie := extractWopanCred(secret)
		payload, _ := json.Marshal(map[string]any{
			"header": map[string]any{"key": "QueryAllFiles", "resTime": time.Now().UnixMilli(), "reqSeq": time.Now().Unix() & 0x7fffffff, "channel": "wohome", "clientId": "1001000035", "version": "1.0.0", "token": woToken},
			"body":   map[string]any{"parentDirectoryId": dirID, "pageNum": 0, "pageSize": 100, "sortRule": 0},
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://panservice.mail.wo.cn/wohome/dispatcher", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if woToken != "" {
			req.Header.Set("accessToken", woToken)
		}
		if woCookie != "" {
			req.Header.Set("Cookie", woCookie)
		}
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://pan.wo.cn/")
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var wr struct {
			RSP struct {
				DATA struct {
					Files []struct {
						FID  string `json:"fid"`
						ID   string `json:"id"`
						Name string `json:"name"`
						Size int64  `json:"size"`
						Type int    `json:"type"`
					} `json:"files"`
				} `json:"DATA"`
			} `json:"RSP"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&wr); err != nil {
			return nil, err
		}
		items := make([]ResolvedItem, 0, len(wr.RSP.DATA.Files))
		for _, f := range wr.RSP.DATA.Files {
			id := f.FID
			if id == "" {
				id = f.ID
			}
			items = append(items, ResolvedItem{ID: id, Name: f.Name, Size: f.Size, IsDir: f.Type == 0, Platform: "wopan", ParentID: dirID})
		}
		return items, nil

	case "ctfile":
		folderID := parentID
		if folderID == "" {
			folderID = "d0"
		}
		session := strings.TrimSpace(secret)
		for _, part := range strings.Split(secret, ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), "pubcookie") {
				session = strings.TrimSpace(kv[1])
				break
			}
		}
		payload, _ := json.Marshal(map[string]any{"session": session, "folder_id": folderID, "reload": true})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://rest.ctfile.com/v1/public/file/list", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", secret)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://www.ctfile.com/")
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var cr struct {
			Results []struct {
				Key  string `json:"key"`
				Name string `json:"name"`
				Size int64  `json:"size"`
				Icon string `json:"icon"`
			} `json:"results"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&cr); err != nil {
			return nil, err
		}
		items := make([]ResolvedItem, 0, len(cr.Results))
		for _, f := range cr.Results {
			items = append(items, ResolvedItem{ID: f.Key, Name: f.Name, Size: f.Size, IsDir: strings.HasPrefix(f.Key, "d") || f.Icon == "folder", Platform: "ctfile", ParentID: folderID})
		}
		return items, nil
	}
	return nil, fmt.Errorf("%s 暂不支持服务端目录列表", platform)
}

func (r *Resolver) resolveExternalDriveDownload(ctx context.Context, secret string, item ResolvedItem) (string, map[string]string, error) {
	switch item.Platform {
	case "aliyun":
		at, drv, err := r.ensureAliyunAccess(ctx, secret)
		if err != nil {
			return "", nil, err
		}
		if item.ShareID != "" {
			drv = item.ShareID
		}
		payload, _ := json.Marshal(map[string]any{"drive_id": drv, "file_id": item.ID})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.alipan.com/v2/file/get_download_url", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+at)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://www.alipan.com/")
		resp, err := r.Client.Do(req)
		if err != nil {
			return "", nil, err
		}
		defer resp.Body.Close()
		var out struct {
			URL         string `json:"url"`
			InternalURL string `json:"internal_url"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
		dl := out.URL
		if dl == "" {
			dl = out.InternalURL
		}
		if dl == "" {
			return "", nil, fmt.Errorf("阿里云盘未返回有效下载地址")
		}
		return dl, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://www.alipan.com/"}, nil

	case "tianyi":
		u := "https://cloud.189.cn/api/open/file/getFileDownloadUrl.action?fileId=" + url.QueryEscape(item.ID)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("Cookie", secret)
		req.Header.Set("Accept", "application/json;charset=UTF-8")
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://cloud.189.cn/")
		resp, err := r.Client.Do(req)
		if err != nil {
			return "", nil, err
		}
		defer resp.Body.Close()
		var out struct {
			FileDownloadURL string `json:"fileDownloadUrl"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
		if out.FileDownloadURL == "" {
			return "", nil, fmt.Errorf("天翼云盘未返回下载地址")
		}
		final := r.expandRedirect(ctx, out.FileDownloadURL, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://cloud.189.cn/", "Cookie": secret})
		return final, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://cloud.189.cn/"}, nil

	case "pikpak":
		at, _, _ := parseAliyunSession(secret)
		if at == "" {
			at = strings.TrimSpace(strings.TrimPrefix(secret, "Bearer "))
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api-drive.mypikpak.com/drive/v1/files/"+url.PathEscape(item.ID), nil)
		req.Header.Set("Authorization", "Bearer "+at)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return "", nil, err
		}
		defer resp.Body.Close()
		var out struct {
			WebContentLink string `json:"web_content_link"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
		if out.WebContentLink == "" {
			return "", nil, fmt.Errorf("PikPak 未返回下载地址")
		}
		return out.WebContentLink, map[string]string{"User-Agent": uaChromeDesktop}, nil

	case "weiyun":
		gtk := weiyunGtk(secret)
		envBody := map[string]any{
			"req_header": map[string]any{"cmd": "DiskFileBatchDownload", "main_v": 11, "sub_v": 1, "encrypt": 0, "msg_seq": time.Now().Unix() & 0x7fffffff, "source": 30111},
			"req_body": map[string]any{"ReqMsg_body": map[string]any{
				"ext_req_head": map[string]any{},
				".weiyun.DiskFileBatchDownloadMsgReq_body": map[string]any{
					"download_type": 0,
					"file_list":     []map[string]any{{"file_id": item.ID, "pdir_key": item.Path, "filename": item.Name}},
				},
			}},
		}
		rawEnv, _ := json.Marshal(envBody)
		outer, _ := json.Marshal(map[string]string{"data": string(rawEnv)})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://www.weiyun.com/webapp/json/weiyunQdiskClient/DiskFileBatchDownload?g_tk="+url.QueryEscape(gtk), bytes.NewReader(outer))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", secret)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://www.weiyun.com/disk")
		resp, err := r.Client.Do(req)
		if err != nil {
			return "", nil, err
		}
		defer resp.Body.Close()
		var out struct {
			Data struct {
				RspBody struct {
					RspMsgBody struct {
						Body struct {
							FileList []struct {
								HTTPSDownloadURL string `json:"https_download_url"`
								DownloadURL      string `json:"download_url"`
								CookieName       string `json:"cookie_name"`
								CookieValue      string `json:"cookie_value"`
							} `json:"file_list"`
						} `json:".weiyun.DiskFileBatchDownloadMsgRsp_body"`
					} `json:"RspMsg_body"`
				} `json:"rsp_body"`
			} `json:"data"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
		if len(out.Data.RspBody.RspMsgBody.Body.FileList) == 0 {
			return "", nil, fmt.Errorf("腾讯微云未返回下载地址")
		}
		f := out.Data.RspBody.RspMsgBody.Body.FileList[0]
		dl := f.HTTPSDownloadURL
		if dl == "" {
			dl = f.DownloadURL
		}
		hdrs := map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://www.weiyun.com/"}
		if f.CookieName != "" && f.CookieValue != "" {
			hdrs["Cookie"] = f.CookieName + "=" + f.CookieValue
		}
		return dl, hdrs, nil

	case "wopan":
		woToken, woCookie := extractWopanCred(secret)
		payload, _ := json.Marshal(map[string]any{
			"header": map[string]any{"key": "GetDownloadUrlV2", "resTime": time.Now().UnixMilli(), "reqSeq": time.Now().Unix() & 0x7fffffff, "channel": "wohome", "clientId": "1001000035", "version": "1.0.0", "token": woToken},
			"body":   map[string]any{"fidList": []string{item.ID}},
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://panservice.mail.wo.cn/wohome/dispatcher", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if woToken != "" {
			req.Header.Set("accessToken", woToken)
		}
		if woCookie != "" {
			req.Header.Set("Cookie", woCookie)
		}
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://pan.wo.cn/")
		resp, err := r.Client.Do(req)
		if err != nil {
			return "", nil, err
		}
		defer resp.Body.Close()
		var out struct {
			RSP struct {
				DATA struct {
					List []struct {
						DownloadURL string `json:"downloadUrl"`
					} `json:"list"`
				} `json:"DATA"`
			} `json:"RSP"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
		if len(out.RSP.DATA.List) == 0 || out.RSP.DATA.List[0].DownloadURL == "" {
			return "", nil, fmt.Errorf("联通沃盘未返回下载地址")
		}
		return out.RSP.DATA.List[0].DownloadURL, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://pan.wo.cn/"}, nil

	case "ctfile":
		session := strings.TrimSpace(secret)
		for _, part := range strings.Split(secret, ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), "pubcookie") {
				session = strings.TrimSpace(kv[1])
				break
			}
		}
		payload, _ := json.Marshal(map[string]any{"session": session, "file_id": item.ID})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://rest.ctfile.com/v1/public/file/fetch", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", secret)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://www.ctfile.com/")
		resp, err := r.Client.Do(req)
		if err != nil {
			return "", nil, err
		}
		defer resp.Body.Close()
		var out struct {
			DownloadURL string `json:"download_url"`
			DownURL     string `json:"downurl"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
		dl := out.DownloadURL
		if dl == "" {
			dl = out.DownURL
		}
		if dl == "" {
			return "", nil, fmt.Errorf("城通网盘未返回下载地址")
		}
		return dl, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://www.ctfile.com/"}, nil
	}
	return "", nil, fmt.Errorf("当前项目没有可直接下载的直链")
}
