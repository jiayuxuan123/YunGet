package parser

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ShareCreatedResult 创建分享链后的返回结果。
type ShareCreatedResult struct {
	URL      string
	Passcode string
}

// =========================================================================
// 1. 个人网盘完整操作：重命名 / 创建分享 / 分享转存 / 文件上传
// =========================================================================

// RenameDriveItem 重命名网盘文件/文件夹（夸克 / 百度 / 115 / 139 / 光鸭 / 迅雷）。
func (r *Resolver) RenameDriveItem(ctx context.Context, platform, cookie string, item ResolvedItem, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return fmt.Errorf("新名称不能为空")
	}
	switch platform {
	case "quark":
		raw, _ := json.Marshal(map[string]any{"fid": item.ID, "file_name": newName})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://drive-pc.quark.cn/1/clouddrive/file/rename?pr=ucpro&fr=pc", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("夸克重命名失败（HTTP %d）", resp.StatusCode)
		}
		return nil

	case "baidu":
		if item.Path == "" {
			return fmt.Errorf("百度文件缺少原路径")
		}
		fl, _ := json.Marshal([]map[string]string{{"path": item.Path, "newname": newName}})
		form := url.Values{}
		form.Set("filelist", string(fl))
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://pan.baidu.com/api/filemanager?async=2&onnest=fail&opera=rename&newVerify=1&clienttype=0&app_id=250528&web=1", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		var br struct {
			Errno int `json:"errno"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&br)
		if br.Errno != 0 {
			return fmt.Errorf("百度重命名失败（errno=%d %s）", br.Errno, BaiduErrnoHint(br.Errno))
		}
		return nil

	case "pan115":
		form := url.Values{}
		form.Set("files_new_name["+item.ID+"]", newName)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://webapi.115.com/files/batch_rename", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("Referer", "https://115.com/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		var pr struct {
			State bool   `json:"state"`
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&pr)
		if !pr.State {
			return fmt.Errorf("115 重命名失败：%s", pr.Error)
		}
		return nil

	case "c139":
		raw, _ := json.Marshal(map[string]any{"fileId": item.ID, "name": newName})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://personal-kd-njs.yun.139.com/hcy/file/update", bytes.NewReader(raw))
		applyC139CloudHeaders(req, string(raw), cookie)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("139 重命名失败（HTTP %d）", resp.StatusCode)
		}
		return nil

	case "guangya":
		tok := strings.TrimPrefix(strings.TrimSpace(cookie), "Bearer ")
		raw, _ := json.Marshal(map[string]any{"fileId": item.ID, "newName": newName})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.guangyapan.com/userres/v1/file/rename", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Origin", "https://www.guangyapan.com")
		req.Header.Set("Referer", "https://www.guangyapan.com/")
		req.Header.Set("dt", "4")
		req.Header.Set("did", md5Hex("yunget-guangya:"+tok))
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("光鸭重命名失败（HTTP %d）", resp.StatusCode)
		}
		return nil

	case "xunlei":
		xc := parseXunleiCred(cookie)
		capTok := xc.CaptchaToken
		if capTok == "" {
			capTok = r.initXunleiCaptchaForCred(ctx, xc, "PATCH:/drive/v1/files/"+item.ID)
		}
		raw, _ := json.Marshal(map[string]any{"name": newName})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPatch, "https://api-pan.xunlei.com/drive/v1/files/"+url.PathEscape(item.ID), bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		applyXunleiHeaders(req, xc, capTok)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("迅雷重命名失败（HTTP %d）", resp.StatusCode)
		}
		return nil
	case "lanzou":
		uid, vei, err := r.fetchLanzouLoginParams(ctx, cookie)
		if err != nil {
			return err
		}
		if item.IsDir || strings.HasPrefix(item.ID, "d:") {
			_, err = r.lanzouDoupload(ctx, cookie, uid, vei, url.Values{
				"task":               {"4"},
				"folder_id":          {strings.TrimPrefix(item.ID, "d:")},
				"folder_name":        {newName},
				"folder_description": {""},
			}, false)
			return err
		}
		_, err = r.lanzouDoupload(ctx, cookie, uid, vei, url.Values{
			"task":      {"46"},
			"file_id":   {strings.TrimPrefix(item.ID, "f:")},
			"file_name": {newName},
			"type":      {"2"},
		}, false)
		return err
	default:
		return fmt.Errorf("%s 暂不支持重命名", platform)
	}
}

// CreateShareLink 为个人网盘选定文件创建公开/加密分享链接（夸克 / 百度 / 115 / 迅雷）。
func (r *Resolver) CreateShareLink(ctx context.Context, platform, cookie string, items []ResolvedItem, passcode string, expireDays int) (*ShareCreatedResult, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("请先选择要分享的文件")
	}
	if expireDays <= 0 {
		expireDays = 7
	}
	switch platform {
	case "quark":
		fids := make([]string, 0, len(items))
		for _, it := range items {
			fids = append(fids, it.ID)
		}
		expType := 1 // 永久
		if expireDays == 1 {
			expType = 2
		} else if expireDays == 7 {
			expType = 3
		} else if expireDays == 30 {
			expType = 4
		}
		bodyMap := map[string]any{
			"fid_list":     fids,
			"title":        items[0].Name,
			"url_type":     1,
			"expired_type": expType,
		}
		if strings.TrimSpace(passcode) != "" {
			bodyMap["url_type"] = 2
			bodyMap["passcode"] = strings.TrimSpace(passcode)
		}
		raw, _ := json.Marshal(bodyMap)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://drive-pc.quark.cn/1/clouddrive/share?pr=ucpro&fr=pc", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var qr struct {
			Data struct {
				TaskID  string `json:"task_id"`
				ShareID string `json:"share_id"`
			} `json:"data"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&qr)
		shareID := qr.Data.ShareID
		if shareID == "" && qr.Data.TaskID != "" {
			for i := 0; i < 8; i++ {
				time.Sleep(450 * time.Millisecond)
				tu := "https://drive-pc.quark.cn/1/clouddrive/task?pr=ucpro&fr=pc&task_id=" + url.QueryEscape(qr.Data.TaskID)
				rt, _ := http.NewRequestWithContext(ctx, http.MethodGet, tu, nil)
				rt.Header.Set("Cookie", cookie)
				rt.Header.Set("User-Agent", uaChromeDesktop)
				if rsp, err := r.Client.Do(rt); err == nil {
					var tr struct {
						Data struct {
							ShareID string `json:"share_id"`
						} `json:"data"`
					}
					_ = json.NewDecoder(io.LimitReader(rsp.Body, 1<<20)).Decode(&tr)
					rsp.Body.Close()
					if tr.Data.ShareID != "" {
						shareID = tr.Data.ShareID
						break
					}
				}
			}
		}
		if shareID == "" {
			return nil, fmt.Errorf("夸克创建分享未返回 share_id")
		}
		raw2, _ := json.Marshal(map[string]string{"share_id": shareID})
		req2, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://drive-pc.quark.cn/1/clouddrive/share/password?pr=ucpro&fr=pc", bytes.NewReader(raw2))
		req2.Header.Set("Content-Type", "application/json")
		req2.Header.Set("Cookie", cookie)
		req2.Header.Set("User-Agent", uaChromeDesktop)
		resp2, err := r.Client.Do(req2)
		if err != nil {
			return nil, err
		}
		defer resp2.Body.Close()
		var pr struct {
			Data struct {
				ShareURL string `json:"share_url"`
				Passcode string `json:"passcode"`
			} `json:"data"`
		}
		_ = json.NewDecoder(io.LimitReader(resp2.Body, 1<<20)).Decode(&pr)
		if pr.Data.ShareURL == "" {
			return nil, fmt.Errorf("夸克未返回分享链接")
		}
		return &ShareCreatedResult{URL: pr.Data.ShareURL, Passcode: pr.Data.Passcode}, nil

	case "baidu":
		fids := make([]string, 0, len(items))
		for _, it := range items {
			fids = append(fids, it.ID)
		}
		pwd := strings.TrimSpace(passcode)
		if len(pwd) != 4 {
			pwd = "yun8"
		}
		form := url.Values{}
		form.Set("schannel", "4")
		form.Set("channel_list", "[]")
		form.Set("period", fmt.Sprintf("%d", expireDays))
		form.Set("pwd", pwd)
		form.Set("fid_list", "["+strings.Join(fids, ",")+"]")
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://pan.baidu.com/share/set?channel=chunlei&clienttype=0&web=1&app_id=250528", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("Referer", "https://pan.baidu.com/disk/main")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var br struct {
			Errno int    `json:"errno"`
			Link  string `json:"link"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&br)
		if br.Errno != 0 || br.Link == "" {
			return nil, fmt.Errorf("百度创建分享失败（errno=%d %s）", br.Errno, BaiduErrnoHint(br.Errno))
		}
		return &ShareCreatedResult{URL: br.Link, Passcode: pwd}, nil

	case "pan115":
		ids := make([]string, 0, len(items))
		for _, it := range items {
			ids = append(ids, it.ID)
		}
		form := url.Values{}
		form.Set("file_ids", strings.Join(ids, ","))
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://webapi.115.com/share/send", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("Referer", "https://115.com/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var pr struct {
			State bool `json:"state"`
			Data  struct {
				ShareURL    string `json:"share_url"`
				ShareCode   string `json:"share_code"`
				ReceiveCode string `json:"receive_code"`
			} `json:"data"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&pr)
		if !pr.State || (pr.Data.ShareURL == "" && pr.Data.ShareCode == "") {
			return nil, fmt.Errorf("115 创建分享失败")
		}
		u := pr.Data.ShareURL
		if u == "" {
			u = "https://115cdn.com/s/" + pr.Data.ShareCode
		}
		return &ShareCreatedResult{URL: u, Passcode: pr.Data.ReceiveCode}, nil

	case "xunlei":
		devID := "78a70629a2b17d0b4302317ffa94807a"
		capTok := r.initXunleiCaptcha(ctx, devID, "POST:/drive/v1/share")
		ids := make([]string, 0, len(items))
		for _, it := range items {
			ids = append(ids, it.ID)
		}
		raw, _ := json.Marshal(map[string]any{
			"file_ids":        ids,
			"title":           items[0].Name,
			"expiration_days": fmt.Sprintf("%d", expireDays),
			"restore_limit":   "-1",
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api-pan.xunlei.com/drive/v1/share", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Client-Id", "Xp6vsxz_7IYVw2BB")
		req.Header.Set("X-Device-Id", devID)
		if capTok != "" {
			req.Header.Set("X-Captcha-Token", capTok)
		}
		req.Header.Set("Authorization", "Bearer "+strings.TrimPrefix(strings.TrimSpace(cookie), "Bearer "))
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var xr struct {
			ShareURL string `json:"share_url"`
			PassCode string `json:"pass_code"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&xr)
		if xr.ShareURL == "" {
			return nil, fmt.Errorf("迅雷创建分享失败")
		}
		return &ShareCreatedResult{URL: xr.ShareURL, Passcode: xr.PassCode}, nil
	default:
		return nil, fmt.Errorf("%s 暂不支持直接创建分享链", platform)
	}
}

// SaveShareToDrive 将分享解析结果转存到用户自己的个人网盘根目录/指定目录（夸克 / 115 / 迅雷 / 光鸭）。
func (r *Resolver) SaveShareToDrive(ctx context.Context, platform, cookie string, item ResolvedItem, targetDirID string) error {
	if strings.TrimSpace(cookie) == "" {
		return fmt.Errorf("请先登录 %s 账号后再转存", platform)
	}
	switch platform {
	case "quark":
		toDir := targetDirID
		if toDir == "" {
			toDir = "0"
		}
		raw, _ := json.Marshal(map[string]any{
			"fid_list":       []string{item.ID},
			"fid_token_list": []string{item.FIDToken},
			"to_pdir_fid":    toDir,
			"pwd_id":         item.ShareID,
			"stoken":         item.ShareToken,
			"pdir_fid":       "0",
			"scene":          "link",
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://drive-pc.quark.cn/1/clouddrive/share/sharepage/save?pr=ucpro&fr=pc", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		var qr struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&qr)
		if qr.Code != 0 {
			return fmt.Errorf("夸克转存失败（code=%d %s）", qr.Code, qr.Message)
		}
		return nil

	case "pan115":
		cid := targetDirID
		if cid == "" {
			cid = "0"
		}
		form := url.Values{}
		form.Set("cid", cid)
		form.Set("share_code", item.ShareID)
		form.Set("receive_code", item.ShareToken)
		form.Set("user_id", item.UserID)
		form.Set("file_id", item.ID)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://webapi.115.com/share/receive", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("Referer", "https://115cdn.com/s/"+item.ShareID)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		var pr struct {
			State bool   `json:"state"`
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&pr)
		if !pr.State {
			return fmt.Errorf("115 转存失败：%s", pr.Error)
		}
		return nil

	case "xunlei":
		devID := "78a70629a2b17d0b4302317ffa94807a"
		capTok := r.initXunleiCaptcha(ctx, devID, "POST:/drive/v1/share/restore")
		raw, _ := json.Marshal(map[string]any{
			"share_id":          item.ShareID,
			"pass_code_token":   item.ShareToken,
			"parent_id":         targetDirID,
			"ancestor_ids":      []string{},
			"file_ids":          []string{item.ID},
			"specify_parent_id": true,
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api-pan.xunlei.com/drive/v1/share/restore", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Client-Id", "Xp6vsxz_7IYVw2BB")
		req.Header.Set("X-Device-Id", devID)
		if capTok != "" {
			req.Header.Set("X-Captcha-Token", capTok)
		}
		req.Header.Set("Authorization", "Bearer "+strings.TrimPrefix(strings.TrimSpace(cookie), "Bearer "))
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("迅雷转存失败（HTTP %d）", resp.StatusCode)
		}
		return nil

	case "guangya":
		raw, _ := json.Marshal(map[string]any{
			"accessToken": item.ShareToken,
			"fileIds":     []string{item.ID},
			"parentId":    targetDirID,
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.guangyapan.com/userres/v1/restore_share", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+strings.TrimPrefix(strings.TrimSpace(cookie), "Bearer "))
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("光鸭转存失败（HTTP %d）", resp.StatusCode)
		}
		return nil

	default:
		return fmt.Errorf("%s 暂不支持直接转存，可直接点击下载", platform)
	}
}

// =========================================================================
// 2. 账号密码直接登录（小飞机 / 蓝奏优享 / 光鸭 / 迅雷）
// =========================================================================

func (r *Resolver) LoginWithPassword(ctx context.Context, platform, username, password string) (secret string, nickname string, err error) {
	u := strings.TrimSpace(username)
	if u == "" || password == "" {
		return "", "", fmt.Errorf("请输入账号和密码")
	}
	switch platform {
	case "feijipan":
		uuidURL := r.feijipanURL("/ws/getUuid", "", nil, "", time.Now().UnixMilli())
		reqU, _ := http.NewRequestWithContext(ctx, http.MethodGet, uuidURL, nil)
		reqU.Header.Set("User-Agent", uaChromeDesktop)
		respU, err := r.Client.Do(reqU)
		if err != nil {
			return "", "", err
		}
		defer respU.Body.Close()
		var uRes struct {
			UUID string `json:"uuid"`
		}
		_ = json.NewDecoder(io.LimitReader(respU.Body, 1<<20)).Decode(&uRes)
		if uRes.UUID == "" {
			return "", "", fmt.Errorf("小飞机获取设备标识失败")
		}
		body, _ := json.Marshal(map[string]string{"loginName": u, "loginPwd": password})
		loginURL := r.feijipanURL("/ws/login", uRes.UUID, nil, "", time.Now().UnixMilli())
		reqL, _ := http.NewRequestWithContext(ctx, http.MethodPost, loginURL, bytes.NewReader(body))
		reqL.Header.Set("Content-Type", "application/json")
		reqL.Header.Set("User-Agent", uaChromeDesktop)
		respL, err := r.Client.Do(reqL)
		if err != nil {
			return "", "", err
		}
		defer respL.Body.Close()
		var lRes struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
			Data struct {
				AppToken string `json:"appToken"`
			} `json:"data"`
		}
		_ = json.NewDecoder(io.LimitReader(respL.Body, 1<<20)).Decode(&lRes)
		if lRes.Code != 200 || lRes.Data.AppToken == "" {
			return "", "", fmt.Errorf("小飞机登录失败：%s", lRes.Msg)
		}
		cred, _ := json.Marshal(map[string]string{"token": lRes.Data.AppToken, "uuid": uRes.UUID})
		return string(cred), u, nil

	case "ilanzou":
		uuid := md5Hex(fmt.Sprintf("%d", time.Now().UnixNano()))[:16]
		ts, _ := ILanzouEncrypt(fmt.Sprintf("%d", time.Now().UnixMilli()))
		loginURL := fmt.Sprintf("https://apis.ilanzou.com/unproved/login?uuid=%s&devType=6&devCode=%s&devModel=chrome&devVersion=125&appVersion=&timestamp=%s&extra=2",
			uuid, uuid, url.QueryEscape(ts))
		body, _ := json.Marshal(map[string]string{"loginName": u, "loginPwd": password})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, loginURL, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return "", "", err
		}
		defer resp.Body.Close()
		var lRes struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
			Data struct {
				AppToken string `json:"appToken"`
			} `json:"data"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&lRes)
		if lRes.Code != 200 || lRes.Data.AppToken == "" {
			return "", "", fmt.Errorf("蓝奏优享登录失败：%s", lRes.Msg)
		}
		cred, _ := json.Marshal(map[string]string{"appToken": lRes.Data.AppToken, "uuid": uuid})
		return string(cred), u, nil

	case "guangya":
		devID := md5Hex(u + "guangya")
		raw, _ := json.Marshal(map[string]any{
			"client_id": "aMe-8VSlkrbQXpUR",
			"username":  u,
			"password":  password,
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://account.guangyapan.com/v1/auth/signin", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Client-Id", "aMe-8VSlkrbQXpUR")
		req.Header.Set("X-Device-Id", devID)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return "", "", err
		}
		defer resp.Body.Close()
		var gr struct {
			AccessToken string `json:"access_token"`
			ErrorDesc   string `json:"error_description"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&gr)
		if gr.AccessToken == "" {
			return "", "", fmt.Errorf("光鸭登录失败：%s", gr.ErrorDesc)
		}
		return gr.AccessToken, u, nil

	case "pan123":
		return r.loginPan123Password(ctx, u, password)

	default:
		return "", "", fmt.Errorf("该平台请使用「内嵌网页登录 / 浏览器自动登录」或粘贴 Cookie/Token")
	}
}

// =========================================================================
// 3. 本地文件上传到个人网盘（百度网盘单文件直传 + 分片提交）
// =========================================================================

// UploadLocalFile 上传本地文件到个人网盘当前目录（目前支持百度网盘 PCS 完整预创建+分片上传+合并）。
func (r *Resolver) UploadLocalFile(ctx context.Context, platform, cookie, parentID, localPath string) error {
	st, err := os.Stat(localPath)
	if err != nil || st.IsDir() {
		return fmt.Errorf("请选择有效的本地文件")
	}
	if strings.TrimSpace(cookie) == "" {
		return fmt.Errorf("请先登录 %s 账号", platform)
	}
	switch platform {
	case "baidu":
		data, err := os.ReadFile(localPath)
		if err != nil {
			return err
		}
		if len(data) > 64<<20 {
			return fmt.Errorf("单次快速上传上限 64MB，大文件请使用网页端续传")
		}
		dir := strings.TrimRight(parentID, "/")
		remotePath := dir + "/" + filepath.Base(localPath)
		sum := md5.Sum(data)
		blockMD5 := hex.EncodeToString(sum[:])
		blockListJSON, _ := json.Marshal([]string{blockMD5})

		// Step 1: precreate
		form1 := url.Values{}
		form1.Set("path", remotePath)
		form1.Set("size", fmt.Sprintf("%d", len(data)))
		form1.Set("isdir", "0")
		form1.Set("autoinit", "1")
		form1.Set("rtype", "1")
		form1.Set("block_list", string(blockListJSON))
		req1, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://pan.baidu.com/api/precreate?channel=chunlei&web=1&app_id=250528&clienttype=0", strings.NewReader(form1.Encode()))
		req1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req1.Header.Set("Cookie", cookie)
		req1.Header.Set("User-Agent", uaChromeDesktop)
		resp1, err := r.Client.Do(req1)
		if err != nil {
			return err
		}
		var pre struct {
			Errno    int    `json:"errno"`
			UploadID string `json:"uploadid"`
		}
		_ = json.NewDecoder(io.LimitReader(resp1.Body, 1<<20)).Decode(&pre)
		resp1.Body.Close()
		if pre.Errno != 0 || pre.UploadID == "" {
			return fmt.Errorf("百度上传预创建失败（errno=%d %s）", pre.Errno, BaiduErrnoHint(pre.Errno))
		}

		// Step 2: superfile2 multipart upload
		var mbuf bytes.Buffer
		mw := multipart.NewWriter(&mbuf)
		fw, _ := mw.CreateFormFile("file", filepath.Base(localPath))
		_, _ = fw.Write(data)
		_ = mw.Close()
		upURL := fmt.Sprintf("https://d.pcs.baidu.com/rest/2.0/pcs/superfile2?method=upload&type=tmpfile&app_id=250528&path=%s&uploadid=%s&partseq=0",
			url.QueryEscape(remotePath), url.QueryEscape(pre.UploadID))
		req2, _ := http.NewRequestWithContext(ctx, http.MethodPost, upURL, &mbuf)
		req2.Header.Set("Content-Type", mw.FormDataContentType())
		req2.Header.Set("Cookie", cookie)
		req2.Header.Set("User-Agent", uaChromeDesktop)
		resp2, err := r.Client.Do(req2)
		if err != nil {
			return err
		}
		resp2.Body.Close()
		if resp2.StatusCode >= 300 {
			return fmt.Errorf("百度分片上传失败（HTTP %d）", resp2.StatusCode)
		}

		// Step 3: create commit
		form3 := url.Values{}
		form3.Set("path", remotePath)
		form3.Set("size", fmt.Sprintf("%d", len(data)))
		form3.Set("isdir", "0")
		form3.Set("rtype", "1")
		form3.Set("uploadid", pre.UploadID)
		form3.Set("block_list", string(blockListJSON))
		req3, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://pan.baidu.com/api/create?a=commit&channel=chunlei&web=1&app_id=250528&clienttype=0", strings.NewReader(form3.Encode()))
		req3.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req3.Header.Set("Cookie", cookie)
		req3.Header.Set("User-Agent", uaChromeDesktop)
		resp3, err := r.Client.Do(req3)
		if err != nil {
			return err
		}
		defer resp3.Body.Close()
		var fin struct {
			Errno int `json:"errno"`
		}
		_ = json.NewDecoder(io.LimitReader(resp3.Body, 1<<20)).Decode(&fin)
		if fin.Errno != 0 {
			return fmt.Errorf("百度上传合并失败（errno=%d %s）", fin.Errno, BaiduErrnoHint(fin.Errno))
		}
		return nil

	default:
		return r.uploadExtraDrive(ctx, platform, cookie, parentID, localPath)
	}
}

// =========================================================================
// 4. GitHub 完整仓库树 / Blob / Release 解析（支持 Token 与镜像加速）
// =========================================================================

var (
	reGHTree       = regexp.MustCompile(`(?i)^https?://github\.com/([^/]+)/([^/?#]+)/tree/([^/?#]+)(?:/([^?#]*))?`)
	reGHBlob       = regexp.MustCompile(`(?i)^https?://github\.com/([^/]+)/([^/?#]+)/blob/([^/?#]+)/([^?#]+)`)
	reGHRaw        = regexp.MustCompile(`(?i)^https?://github\.com/([^/]+)/([^/?#]+)/raw/([^/?#]+)/([^?#]+)`)
	reGHRawDirect  = regexp.MustCompile(`(?i)^https?://raw\.githubusercontent\.com/([^/]+)/([^/?#]+)/([^/?#]+)/([^?#]+)`)
	reGHReleaseDL  = regexp.MustCompile(`(?i)^https?://github\.com/([^/]+)/([^/?#]+)/releases/download/([^/?#]+)/([^?#]+)`)
	reGHUsersAPI   = regexp.MustCompile(`(?i)^https?://(?:api\.)?github\.com/users/([^/?#]+)/repos/?`)
	reGHAccount    = regexp.MustCompile(`(?i)^https?://github\.com/([A-Za-z0-9_.-]+)/?(?:[?#].*)?$`)
	ghSpecialPaths = map[string]bool{
		"features": true, "topics": true, "trending": true, "collections": true, "events": true,
		"sponsors": true, "about": true, "pricing": true, "login": true, "signup": true, "join": true,
		"marketplace": true, "explore": true, "notifications": true, "settings": true, "new": true,
		"orgs": true, "sites": true, "customer-stories": true, "team": true, "enterprise": true,
		"readme": true, "contact": true, "security": true, "resources": true, "users": true,
	}
)

func isGitHubURL(raw string) bool {
	if reGHRawDirect.MatchString(raw) || reGHReleaseDL.MatchString(raw) || reGHRaw.MatchString(raw) ||
		reGHBlob.MatchString(raw) || reGHTree.MatchString(raw) || reGHUsersAPI.MatchString(raw) {
		return true
	}
	if m := reGHRepo.FindStringSubmatch(raw); len(m) >= 3 {
		return !ghSpecialPaths[strings.ToLower(m[1])]
	}
	if m := reGHAccount.FindStringSubmatch(raw); len(m) >= 2 {
		return !ghSpecialPaths[strings.ToLower(m[1])]
	}
	return false
}

func applyGitHubMirror(rawURL, mirrorPrefix string) string {
	p := strings.TrimSpace(mirrorPrefix)
	if p == "" {
		return rawURL
	}
	if !strings.HasSuffix(p, "/") {
		p += "/"
	}
	return p + rawURL
}

// GitHubMirrorFallbackURLs returns ordered download URL candidates starting with the configured
// mirror, followed by a backup public mirror and finally the direct GitHub URL.
func GitHubMirrorFallbackURLs(rawURL, mirrorPrefix string) []string {
	clean := strings.TrimSpace(rawURL)
	if clean == "" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(u string) {
		if u != "" && !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	if mp := strings.TrimSpace(mirrorPrefix); mp != "" {
		add(applyGitHubMirror(clean, mp))
	}
	low := strings.ToLower(clean)
	if strings.Contains(low, "github.com/") || strings.Contains(low, "githubusercontent.com/") {
		add(applyGitHubMirror(clean, "https://ghfast.top/"))
	}
	add(clean)
	return out
}

// FetchGitHubWithFallback tries mirrored/backup/direct GitHub URLs safely until one returns 2xx.
func (r *Resolver) FetchGitHubWithFallback(ctx context.Context, rawURL, mirrorPrefix string, applyHeaders func(*http.Request)) (*http.Response, string, error) {
	cands := GitHubMirrorFallbackURLs(rawURL, mirrorPrefix)
	var lastErr error
	for _, cand := range cands {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, cand, nil)
		if err != nil {
			lastErr = err
			continue
		}
		if applyHeaders != nil {
			applyHeaders(req)
		}
		resp, err := r.Client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return resp, cand, nil
		}
		_ = resp.Body.Close()
		lastErr = fmt.Errorf("HTTP %d from %s", resp.StatusCode, cand)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no github candidate urls available")
	}
	return nil, "", lastErr
}

func (r *Resolver) resolveGitHubFull(ctx context.Context, rawURL, token, mirrorPrefix string) ([]ResolvedItem, string, error) {
	authHdrs := func(req *http.Request) {
		req.Header.Set("User-Agent", "YunGet/3.0.0")
		req.Header.Set("Accept", "application/vnd.github+json")
		if strings.TrimSpace(token) != "" {
			req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
		}
	}
	// 0. raw.githubusercontent.com / releases/download / github.com/.../raw/ 直链
	if m := reGHRawDirect.FindStringSubmatch(rawURL); len(m) == 5 {
		clean := strings.Split(strings.Split(rawURL, "?")[0], "#")[0]
		return []ResolvedItem{{
			ID:       clean,
			Name:     filepath.Base(m[4]),
			URL:      applyGitHubMirror(clean, mirrorPrefix),
			Platform: "github",
			Author:   m[1],
		}}, fmt.Sprintf("GitHub Raw 直链：%s/%s", m[1], strings.TrimSuffix(m[2], ".git")), nil
	}
	if m := reGHReleaseDL.FindStringSubmatch(rawURL); len(m) == 5 {
		clean := strings.Split(strings.Split(rawURL, "?")[0], "#")[0]
		return []ResolvedItem{{
			ID:       clean,
			Name:     filepath.Base(m[4]),
			URL:      applyGitHubMirror(clean, mirrorPrefix),
			Platform: "github",
			Author:   m[1],
		}}, fmt.Sprintf("GitHub Release 文件直链：%s/%s", m[1], strings.TrimSuffix(m[2], ".git")), nil
	}
	lowRaw := strings.ToLower(strings.TrimSpace(rawURL))
	if strings.Contains(lowRaw, "codeload.github.com/") || strings.Contains(lowRaw, "objects.githubusercontent.com/") ||
		strings.Contains(lowRaw, "/archive/") || strings.Contains(lowRaw, "/releases/latest/download/") {
		clean := strings.Split(strings.Split(rawURL, "?")[0], "#")[0]
		name := filepath.Base(clean)
		if name == "" || name == "." || name == "/" {
			name = "github-download.zip"
		}
		return []ResolvedItem{{
			ID:       clean,
			Name:     name,
			URL:      applyGitHubMirror(clean, mirrorPrefix),
			Platform: "github",
		}}, "GitHub 文件直链（免 API 限额）", nil
	}
	if m := reGHRaw.FindStringSubmatch(rawURL); len(m) == 5 {
		owner, repo, branch, fpath := m[1], strings.TrimSuffix(m[2], ".git"), m[3], m[4]
		raw := fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s", owner, repo, branch, fpath)
		return []ResolvedItem{{
			ID:       raw,
			Name:     filepath.Base(fpath),
			URL:      applyGitHubMirror(raw, mirrorPrefix),
			Platform: "github",
			Author:   owner,
		}}, fmt.Sprintf("GitHub Raw 文件已解析：%s/%s@%s", owner, repo, branch), nil
	}
	// 1. 单文件 blob 链接 -> raw 直链（套用镜像）
	if m := reGHBlob.FindStringSubmatch(rawURL); len(m) == 5 {
		owner, repo, branch, fpath := m[1], strings.TrimSuffix(m[2], ".git"), m[3], m[4]
		raw := fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s", owner, repo, branch, fpath)
		dl := applyGitHubMirror(raw, mirrorPrefix)
		return []ResolvedItem{{
			ID:       raw,
			Name:     filepath.Base(fpath),
			URL:      dl,
			Platform: "github",
			Author:   owner,
		}}, fmt.Sprintf("GitHub 单文件已解析：%s/%s@%s", owner, repo, branch), nil
	}
	// 2. 仓库目录 tree 链接 -> Contents API 列出目录文件
	if m := reGHTree.FindStringSubmatch(rawURL); len(m) >= 4 {
		owner, repo, branch, subpath := m[1], strings.TrimSuffix(m[2], ".git"), m[3], ""
		if len(m) > 4 {
			subpath = strings.Trim(m[4], "/")
		}
		apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/contents/%s?ref=%s", owner, repo, subpath, url.QueryEscape(branch))
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
		authHdrs(req)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
			return nil, "", fmt.Errorf("GitHub 匿名 API 限额已用尽（HTTP %d），请在设置中配置 GitHub Token，或直接粘贴 Release 下载直链", resp.StatusCode)
		}
		var entries []struct {
			Name        string `json:"name"`
			Path        string `json:"path"`
			Size        int64  `json:"size"`
			Type        string `json:"type"`
			DownloadURL string `json:"download_url"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&entries); err != nil {
			return nil, "", err
		}
		items := make([]ResolvedItem, 0, len(entries))
		for _, e := range entries {
			dl := ""
			if e.DownloadURL != "" {
				dl = applyGitHubMirror(e.DownloadURL, mirrorPrefix)
			}
			items = append(items, ResolvedItem{
				ID:       e.Path,
				Name:     e.Name,
				Size:     e.Size,
				IsDir:    e.Type == "dir",
				URL:      dl,
				Path:     e.Path,
				Platform: "github",
				Author:   owner,
			})
		}
		return items, fmt.Sprintf("GitHub 仓库目录 %s/%s@%s（共 %d 项）", owner, repo, branch, len(items)), nil
	}
	// 3. 用户 / 组织仓库列表（/users/{owner}/repos 或 github.com/{owner}）
	userOwner := ""
	if m := reGHUsersAPI.FindStringSubmatch(rawURL); len(m) == 2 {
		userOwner = m[1]
	} else if m := reGHAccount.FindStringSubmatch(rawURL); len(m) == 2 && !ghSpecialPaths[strings.ToLower(m[1])] {
		userOwner = m[1]
	}
	if userOwner != "" {
		apiURL := fmt.Sprintf("https://api.github.com/users/%s/repos?per_page=100&page=1&sort=updated", url.PathEscape(userOwner))
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
		authHdrs(req)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, "", fmt.Errorf("GitHub 用户仓库列表请求失败（HTTP %d）", resp.StatusCode)
		}
		var repos []struct {
			Name          string `json:"name"`
			FullName      string `json:"full_name"`
			Description   string `json:"description"`
			DefaultBranch string `json:"default_branch"`
			UpdatedAt     string `json:"updated_at"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&repos); err != nil {
			return nil, "", err
		}
		items := make([]ResolvedItem, 0, len(repos))
		for _, rp := range repos {
			branch := strings.TrimSpace(rp.DefaultBranch)
			if branch == "" {
				branch = "main"
			}
			fullName := rp.FullName
			if fullName == "" {
				fullName = userOwner + "/" + rp.Name
			}
			zipURL := applyGitHubMirror(fmt.Sprintf("https://github.com/%s/archive/refs/heads/%s.zip", fullName, branch), mirrorPrefix)
			items = append(items, ResolvedItem{
				ID:       fullName,
				Name:     fmt.Sprintf("%s-%s.zip", rp.Name, branch),
				URL:      zipURL,
				Platform: "github",
				Author:   userOwner,
				Summary:  rp.Description,
				ModTime:  rp.UpdatedAt,
			})
		}
		return items, fmt.Sprintf("GitHub 用户 %s 公开仓库（共 %d 个）", userOwner, len(items)), nil
	}
	// 4. 仓库主页 / Release -> Release 附件（失败时查 default_branch 并退回默认分支 zip）
	m := reGHRepo.FindStringSubmatch(rawURL)
	if len(m) < 3 {
		return []ResolvedItem{r.probeDirect(ctx, applyGitHubMirror(rawURL, mirrorPrefix))}, "GitHub 直链", nil
	}
	owner, repo, tag := m[1], strings.TrimSuffix(m[2], ".git"), m[3]
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", owner, repo)
	if tag != "" {
		apiURL = fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/tags/%s", owner, repo, url.PathEscape(tag))
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	authHdrs(req)
	resp, err := r.Client.Do(req)
	if err == nil && resp.StatusCode == 200 {
		defer resp.Body.Close()
		var rel struct {
			TagName string `json:"tag_name"`
			Assets  []struct {
				ID                 int64  `json:"id"`
				Name               string `json:"name"`
				Size               int64  `json:"size"`
				BrowserDownloadURL string `json:"browser_download_url"`
			} `json:"assets"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel) == nil && len(rel.Assets) > 0 {
			items := make([]ResolvedItem, 0, len(rel.Assets))
			for _, a := range rel.Assets {
				items = append(items, ResolvedItem{
					ID:       fmt.Sprintf("%d", a.ID),
					Name:     a.Name,
					Size:     a.Size,
					URL:      applyGitHubMirror(a.BrowserDownloadURL, mirrorPrefix),
					Platform: "github",
					Author:   owner,
				})
			}
			if tag := strings.TrimSpace(rel.TagName); tag != "" {
				tagZip := applyGitHubMirror(fmt.Sprintf("https://github.com/%s/%s/archive/refs/tags/%s.zip", owner, repo, tag), mirrorPrefix)
				tagTar := applyGitHubMirror(fmt.Sprintf("https://github.com/%s/%s/archive/refs/tags/%s.tar.gz", owner, repo, tag), mirrorPrefix)
				items = append(items,
					ResolvedItem{
						ID:       tagZip,
						Name:     fmt.Sprintf("Source code (%s).zip", tag),
						URL:      tagZip,
						Platform: "github",
						Author:   owner,
					},
					ResolvedItem{
						ID:       tagTar,
						Name:     fmt.Sprintf("Source code (%s).tar.gz", tag),
						URL:      tagTar,
						Platform: "github",
						Author:   owner,
					},
				)
			}
			return items, fmt.Sprintf("GitHub Release %s/%s %s（共 %d 个下载项）", owner, repo, rel.TagName, len(items)), nil
		}
	} else if resp != nil {
		resp.Body.Close()
	}
	// 无 Release 时查询仓库 default_branch 再生成源码 ZIP 包
	defaultBranch := "main"
	repoReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("https://api.github.com/repos/%s/%s", owner, repo), nil)
	authHdrs(repoReq)
	if repoResp, rerr := r.Client.Do(repoReq); rerr == nil {
		if repoResp.StatusCode == 200 {
			var info struct {
				DefaultBranch string `json:"default_branch"`
			}
			if json.NewDecoder(io.LimitReader(repoResp.Body, 1<<20)).Decode(&info) == nil && strings.TrimSpace(info.DefaultBranch) != "" {
				defaultBranch = strings.TrimSpace(info.DefaultBranch)
			}
		}
		repoResp.Body.Close()
	}
	zipURL := applyGitHubMirror(fmt.Sprintf("https://github.com/%s/%s/archive/refs/heads/%s.zip", owner, repo, defaultBranch), mirrorPrefix)
	return []ResolvedItem{{
		ID:       zipURL,
		Name:     fmt.Sprintf("%s-%s.zip", repo, defaultBranch),
		URL:      zipURL,
		Platform: "github",
		Author:   owner,
	}}, fmt.Sprintf("GitHub 仓库 %s/%s（%s 分支源码归档）", owner, repo, defaultBranch), nil
}
