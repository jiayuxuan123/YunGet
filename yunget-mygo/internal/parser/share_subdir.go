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

// ListShareDir 列出分享解析结果中指定子文件夹的内容，支持主流网盘分享目录浏览。
func (r *Resolver) ListShareDir(ctx context.Context, dir ResolvedItem, cookies map[string]string) ([]ResolvedItem, error) {
	if !dir.IsDir {
		return nil, fmt.Errorf("目标不是文件夹")
	}
	cookie := ""
	if cookies != nil {
		cookie = cookies[dir.Platform]
	}
	if dir.ShareID == "" && dir.Platform != "lanzou" {
		return r.ListDriveDir(ctx, dir.Platform, cookie, dir.ID, "")
	}

	switch dir.Platform {
	case "quark":
		return r.listQuarkShareDir(ctx, dir, cookie)
	case "uc":
		return r.listUCShareDir(ctx, dir, cookie)
	case "baidu":
		return r.listBaiduShareDir(ctx, dir, cookie)
	case "xunlei":
		return r.listXunleiShareDir(ctx, dir, cookie)
	case "pan123":
		return r.listPan123ShareDir(ctx, dir)
	case "pan115":
		return r.listPan115ShareDir(ctx, dir, cookie)
	case "c139":
		return r.listC139ShareDir(ctx, dir)
	case "guangya":
		return r.listGuangYaShareDir(ctx, dir)
	case "feijipan":
		return r.listFeijipanShareDir(ctx, dir)
	case "ilanzou":
		return r.listILanzouShareDir(ctx, dir)
	case "lanzou":
		rawURL := strings.TrimSpace(dir.Path)
		if rawURL == "" {
			return nil, fmt.Errorf("蓝奏云子目录缺少链接地址")
		}
		items, _, err := r.resolveLanzouShare(ctx, &ParsedLink{
			Kind:     KindShare,
			Platform: "lanzou",
			ShareID:  dir.ID,
			Password: dir.ShareToken,
			RawURL:   rawURL,
		})
		return items, err
	default:
		return nil, fmt.Errorf("平台 %s 暂不支持展开分享子目录", dir.Platform)
	}
}

func (r *Resolver) listQuarkShareDir(ctx context.Context, dir ResolvedItem, cookie string) ([]ResolvedItem, error) {
	var items []ResolvedItem
	for page := 1; page <= 20; page++ {
		u := fmt.Sprintf(
			"https://drive-h.quark.cn/1/clouddrive/share/sharepage/detail?pr=ucpro&fr=pc&pwd_id=%s&stoken=%s&pdir_fid=%s&force=0&_page=%d&_size=100",
			url.QueryEscape(dir.ShareID),
			url.QueryEscape(dir.ShareToken),
			url.QueryEscape(dir.ID),
			page,
		)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("User-Agent", uaChromeDesktop)
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		var dr struct {
			Status  int    `json:"status"`
			Message string `json:"message"`
			Data    struct {
				List []struct {
					Fid           string      `json:"fid"`
					FileName      string      `json:"file_name"`
					Size          int64       `json:"size"`
					Dir           bool        `json:"dir"`
					ShareFidToken string      `json:"share_fid_token"`
					UpdatedAt     json.Number `json:"updated_at"`
				} `json:"list"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &dr); err != nil {
			return nil, err
		}
		if dr.Status != 0 && dr.Status != 200 {
			return nil, fmt.Errorf("夸克子目录加载失败：%s", dr.Message)
		}
		for _, f := range dr.Data.List {
			items = append(items, ResolvedItem{
				ID:         f.Fid,
				Name:       f.FileName,
				Size:       f.Size,
				IsDir:      f.Dir,
				Platform:   "quark",
				ModTime:    f.UpdatedAt.String(),
				FIDToken:   f.ShareFidToken,
				ShareID:    dir.ShareID,
				ShareToken: dir.ShareToken,
				ParentID:   dir.ID,
			})
		}
		if len(dr.Data.List) < 100 {
			break
		}
	}
	return items, nil
}

func (r *Resolver) listUCShareDir(ctx context.Context, dir ResolvedItem, cookie string) ([]ResolvedItem, error) {
	var items []ResolvedItem
	for page := 1; page <= 20; page++ {
		u := fmt.Sprintf(
			"https://pc-api.uc.cn/1/clouddrive/transfer_share/detail?pr=UCBrowser&fr=pc&entry=ft&fetch_file_list=1&pwd_id=%s&stoken=%s&pdir_fid=%s&_page=%d&_size=100&_fetch_total=1&_sort=file_type:asc,file_name:asc",
			url.QueryEscape(dir.ShareID),
			url.QueryEscape(dir.ShareToken),
			url.QueryEscape(dir.ID),
			page,
		)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Origin", "https://fast.uc.cn")
		req.Header.Set("Referer", "https://fast.uc.cn/")
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		var ur struct {
			Status  int    `json:"status"`
			Message string `json:"message"`
			Data    struct {
				List []struct {
					Fid           string      `json:"fid"`
					FileName      string      `json:"file_name"`
					Size          int64       `json:"size"`
					Dir           bool        `json:"dir"`
					ShareFidToken string      `json:"share_fid_token"`
					UpdatedAt     json.Number `json:"updated_at"`
				} `json:"list"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &ur); err != nil {
			return nil, err
		}
		if ur.Status != 0 && ur.Status != 200 {
			return nil, fmt.Errorf("UC 子目录加载失败：%s", ur.Message)
		}
		for _, f := range ur.Data.List {
			items = append(items, ResolvedItem{
				ID:         f.Fid,
				Name:       f.FileName,
				Size:       f.Size,
				IsDir:      f.Dir,
				Platform:   "uc",
				ModTime:    f.UpdatedAt.String(),
				ShareID:    dir.ShareID,
				ShareToken: dir.ShareToken,
				FIDToken:   f.ShareFidToken,
				ParentID:   dir.ID,
			})
		}
		if len(ur.Data.List) < 100 {
			break
		}
	}
	return items, nil
}

func (r *Resolver) listBaiduShareDir(ctx context.Context, dir ResolvedItem, cookie string) ([]ResolvedItem, error) {
	shortURL := strings.TrimSpace(dir.ParentID)
	if shortURL == "" {
		shortURL = dir.ShareID
	}
	dirPath := strings.TrimSpace(dir.Path)
	if dirPath == "" {
		dirPath = "/" + strings.TrimPrefix(dir.Name, "/")
	}
	var items []ResolvedItem
	for page := 1; page <= 20; page++ {
		u := fmt.Sprintf(
			"https://pan.baidu.com/rest/2.0/xpan/share?method=list&shorturl=%s&page=%d&num=100&root=0&dir=%s",
			url.QueryEscape(shortURL),
			page,
			url.QueryEscape(dirPath),
		)
		if dir.ShareToken != "" {
			u += "&sekey=" + dir.ShareToken
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://pan.baidu.com/s/1"+shortURL)
		authCookie := replaceCookieKey(cookie, "BDCLND", dir.ShareToken)
		if authCookie != "" {
			req.Header.Set("Cookie", authCookie)
		}
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		var lr struct {
			Errno int `json:"errno"`
			List  []struct {
				FsID           json.Number `json:"fs_id"`
				ServerFilename string      `json:"server_filename"`
				Size           json.Number `json:"size"`
				IsDir          json.Number `json:"isdir"`
				Path           string      `json:"path"`
				ServerMtime    json.Number `json:"server_mtime"`
			} `json:"list"`
		}
		if err := json.Unmarshal(raw, &lr); err != nil {
			return nil, err
		}
		if lr.Errno != 0 {
			hint := BaiduErrnoHint(lr.Errno)
			if hint != "" {
				return nil, fmt.Errorf("百度子目录失败（errno=%d，%s）", lr.Errno, hint)
			}
			return nil, fmt.Errorf("百度子目录失败（errno=%d）", lr.Errno)
		}
		for _, f := range lr.List {
			sz, _ := f.Size.Int64()
			fsID := f.FsID.String()
			items = append(items, ResolvedItem{
				ID:         fsID,
				Name:       f.ServerFilename,
				Size:       sz,
				IsDir:      f.IsDir.String() == "1",
				Path:       f.Path,
				ModTime:    f.ServerMtime.String(),
				Platform:   "baidu",
				FIDToken:   fsID,
				ShareID:    dir.ShareID,
				ShareToken: dir.ShareToken,
				UserID:     dir.UserID,
				ParentID:   shortURL,
			})
		}
		if len(lr.List) < 100 {
			break
		}
	}
	return items, nil
}

func (r *Resolver) listXunleiShareDir(ctx context.Context, dir ResolvedItem, token string) ([]ResolvedItem, error) {
	devID := "78a70629a2b17d0b4302317ffa94807a"
	capTok := r.initXunleiCaptcha(ctx, devID, "GET:/drive/v1/share/detail")
	var items []ResolvedItem
	pageToken := ""
	for page := 0; page < 20; page++ {
		u := fmt.Sprintf(
			"https://api-pan.xunlei.com/drive/v1/share/detail?share_id=%s&pass_code_token=%s&parent_id=%s&limit=100&page_token=%s&thumbnail_size=SIZE_SMALL",
			url.QueryEscape(dir.ShareID),
			url.QueryEscape(dir.ShareToken),
			url.QueryEscape(dir.ID),
			url.QueryEscape(pageToken),
		)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("X-Client-Id", "Xp6vsxz_7IYVw2BB")
		req.Header.Set("X-Device-Id", devID)
		if capTok != "" {
			req.Header.Set("X-Captcha-Token", capTok)
		}
		if strings.TrimSpace(token) != "" {
			if strings.HasPrefix(strings.ToLower(token), "bearer ") {
				req.Header.Set("Authorization", token)
			} else {
				req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
			}
		}
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		var res struct {
			Error         string `json:"error"`
			Message       string `json:"error_description"`
			NextPageToken string `json:"next_page_token"`
			Files         []struct {
				ID           string      `json:"id"`
				Name         string      `json:"name"`
				Size         json.Number `json:"size"`
				Kind         string      `json:"kind"`
				ModifiedTime string      `json:"modified_time"`
			} `json:"files"`
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			return nil, err
		}
		if res.Error != "" {
			msg := strings.TrimSpace(res.Message)
			if msg == "" {
				msg = res.Error
			}
			return nil, fmt.Errorf("迅雷子目录失败：%s", msg)
		}
		for _, f := range res.Files {
			sz, _ := f.Size.Int64()
			items = append(items, ResolvedItem{
				ID:         f.ID,
				Name:       f.Name,
				Size:       sz,
				IsDir:      f.Kind == "drive#folder",
				ModTime:    f.ModifiedTime,
				Platform:   "xunlei",
				ShareID:    dir.ShareID,
				ShareToken: dir.ShareToken,
				ParentID:   dir.ID,
			})
		}
		if res.NextPageToken == "" || len(res.Files) == 0 {
			break
		}
		pageToken = res.NextPageToken
	}
	return items, nil
}

func (r *Resolver) listPan123ShareDir(ctx context.Context, dir ResolvedItem) ([]ResolvedItem, error) {
	var items []ResolvedItem
	for page := 1; page <= 20; page++ {
		u := fmt.Sprintf(
			"https://www.123pan.com/api/share/get?limit=100&next=1&orderBy=file_name&orderDirection=asc&shareKey=%s&ParentFileId=%s&Page=%d&event=homeListFile",
			url.QueryEscape(dir.ShareID),
			url.QueryEscape(dir.ID),
			page,
		)
		if dir.ShareToken != "" {
			u += "&SharePwd=" + url.QueryEscape(dir.ShareToken)
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("User-Agent", "Dart/3.12 (dart:io)")
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		var pr struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Data    struct {
				InfoList []struct {
					FileID    json.Number `json:"FileId"`
					FileName  string      `json:"FileName"`
					Size      int64       `json:"Size"`
					Type      int         `json:"Type"`
					S3KeyFlag string      `json:"S3KeyFlag"`
					Etag      string      `json:"Etag"`
					UpdateAt  string      `json:"UpdateAt"`
				} `json:"InfoList"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &pr); err != nil {
			return nil, err
		}
		if pr.Code != 0 {
			return nil, fmt.Errorf("123 云盘子目录失败：%s (code=%d)", pr.Message, pr.Code)
		}
		for _, f := range pr.Data.InfoList {
			items = append(items, ResolvedItem{
				ID:         f.FileID.String(),
				Name:       f.FileName,
				Size:       f.Size,
				IsDir:      f.Type == 1,
				ModTime:    f.UpdateAt,
				Platform:   "pan123",
				ShareID:    dir.ShareID,
				ShareToken: dir.ShareToken,
				ParentID:   dir.ID,
				FIDToken:   f.S3KeyFlag + "|" + f.Etag,
			})
		}
		if len(pr.Data.InfoList) < 100 {
			break
		}
	}
	return items, nil
}

func (r *Resolver) listPan115ShareDir(ctx context.Context, dir ResolvedItem, cookie string) ([]ResolvedItem, error) {
	var items []ResolvedItem
	for offset := 0; offset < 2000; offset += 100 {
		u := fmt.Sprintf(
			"https://webapi.115.com/share/snap?share_code=%s&receive_code=%s&offset=%d&limit=100&asc=0&cid=%s&format=json",
			url.QueryEscape(dir.ShareID),
			url.QueryEscape(dir.ShareToken),
			offset,
			url.QueryEscape(dir.ID),
		)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://115cdn.com/s/"+dir.ShareID)
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		var res struct {
			State bool   `json:"state"`
			Error string `json:"error"`
			Data  struct {
				List []struct {
					FID  json.Number `json:"fid"`
					CID  json.Number `json:"cid"`
					Name string      `json:"n"`
					Size int64       `json:"s"`
					PC   string      `json:"pc"`
					Time json.Number `json:"t"`
				} `json:"list"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			return nil, err
		}
		if !res.State {
			return nil, fmt.Errorf("115 子目录失败：%s", res.Error)
		}
		for _, f := range res.Data.List {
			fid := f.FID.String()
			isDir := fid == "" || fid == "0"
			if isDir {
				fid = f.CID.String()
			}
			items = append(items, ResolvedItem{
				ID:         fid,
				Name:       f.Name,
				Size:       f.Size,
				IsDir:      isDir,
				ModTime:    f.Time.String(),
				Platform:   "pan115",
				FIDToken:   f.PC,
				ShareID:    dir.ShareID,
				ShareToken: dir.ShareToken,
				UserID:     dir.UserID,
				ParentID:   dir.ID,
			})
		}
		if len(res.Data.List) < 100 {
			break
		}
	}
	return items, nil
}

func (r *Resolver) listC139ShareDir(ctx context.Context, dir ResolvedItem) ([]ResolvedItem, error) {
	var items []ResolvedItem
	begin := 1
	for page := 0; page < 20; page++ {
		payload, _ := json.Marshal(map[string]any{
			"getOutLinkInfoReq": map[string]any{
				"account": "",
				"linkID":  dir.ShareID,
				"passwd":  dir.ShareToken,
				"caSrt":   1,
				"coSrt":   1,
				"srtDr":   0,
				"bNum":    begin,
				"pCaID":   dir.ID,
				"eNum":    begin + 199,
			},
		})
		enc, err := C139EncryptBody(string(payload), c139ShareAESKey)
		if err != nil {
			return nil, err
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
			"https://share-kd-njs.yun.139.com/yun-share/richlifeApp/devapp/IOutLink/getOutLinkInfoV6",
			strings.NewReader(enc))
		req.Header.Set("Content-Type", "application/json;charset=UTF-8")
		req.Header.Set("User-Agent", uaMobileAndroid)
		req.Header.Set("Origin", "https://yun.139.com")
		req.Header.Set("Referer", "https://yun.139.com/")
		req.Header.Set("hcy-cool-flag", "1")
		req.Header.Set("x-deviceinfo", "||3|12.27.0|||||chrome 150.0.0.0|360X444|zh-cn|||")
		req.Header.Set("x-huawei-channelsrc", "10245500")
		req.Header.Set("x-mm-source", "0002")
		req.Header.Set("x-yun-svc-type", "1")
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		rawBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		decText := string(rawBody)
		if !strings.HasPrefix(strings.TrimSpace(decText), "{") {
			if dec, err := C139DecryptBody(decText, c139ShareAESKey); err == nil {
				decText = dec
			}
		}
		var res struct {
			ResultCode string `json:"resultCode"`
			Desc       string `json:"desc"`
			Data       struct {
				CaLst []struct {
					CaID   string `json:"caID"`
					CaName string `json:"caName"`
				} `json:"caLst"`
				CoLst []struct {
					CoID   string `json:"coID"`
					CoName string `json:"coName"`
					CoSize int64  `json:"coSize"`
					CoType int    `json:"coType"`
				} `json:"coLst"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(decText), &res); err != nil {
			return nil, err
		}
		if res.ResultCode != "" && res.ResultCode != "0" {
			return nil, fmt.Errorf("139 子目录失败（%s）：%s", res.ResultCode, res.Desc)
		}
		for _, ca := range res.Data.CaLst {
			items = append(items, ResolvedItem{
				ID:         ca.CaID,
				Name:       ca.CaName,
				IsDir:      true,
				Platform:   "c139",
				ShareID:    dir.ShareID,
				ShareToken: dir.ShareToken,
				ParentID:   dir.ID,
			})
		}
		for _, co := range res.Data.CoLst {
			items = append(items, ResolvedItem{
				ID:         co.CoID,
				Name:       co.CoName,
				Size:       co.CoSize,
				IsDir:      co.CoType == 2,
				Platform:   "c139",
				ShareID:    dir.ShareID,
				ShareToken: dir.ShareToken,
				ParentID:   dir.ID,
			})
		}
		if len(res.Data.CoLst) < 200 {
			break
		}
		begin += 200
	}
	return items, nil
}

func (r *Resolver) listGuangYaShareDir(ctx context.Context, dir ResolvedItem) ([]ResolvedItem, error) {
	raw, _ := json.Marshal(map[string]any{
		"parentId":    dir.ID,
		"pageSize":    100,
		"orderBy":     0,
		"sortType":    0,
		"accessToken": dir.ShareToken,
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.guangyapan.com/userres/v1/get_share_page_files_list",
		bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", uaChromeDesktop)
	req.Header.Set("Referer", "https://www.guangyapan.com/")
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&out); err != nil {
		return nil, err
	}
	ldata, _ := out["data"].(map[string]any)
	arr, _ := ldata["list"].([]any)
	if len(arr) == 0 {
		arr, _ = ldata["files"].([]any)
	}
	items := make([]ResolvedItem, 0, len(arr))
	for _, it := range arr {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		fid := fmt.Sprint(m["fileId"])
		if fid == "" || fid == "<nil>" {
			fid = fmt.Sprint(m["id"])
		}
		name, _ := m["name"].(string)
		if name == "" {
			name, _ = m["fileName"].(string)
		}
		var sz int64
		if f, ok := m["size"].(float64); ok {
			sz = int64(f)
		}
		isDir := fmt.Sprint(m["type"]) == "folder" || fmt.Sprint(m["isDir"]) == "true" || fmt.Sprint(m["fileType"]) == "1"
		items = append(items, ResolvedItem{
			ID:         fid,
			Name:       name,
			Size:       sz,
			IsDir:      isDir,
			Platform:   "guangya",
			ShareID:    dir.ShareID,
			ShareToken: dir.ShareToken,
			ParentID:   dir.ID,
		})
	}
	return items, nil
}

func (r *Resolver) listFeijipanShareDir(ctx context.Context, dir ResolvedItem) ([]ResolvedItem, error) {
	uuidPart, codePart, _ := strings.Cut(dir.ShareToken, "|")
	folderID := strings.TrimPrefix(dir.ID, "d:")
	listURL := r.feijipanURL("/ws/recommend/list", uuidPart, map[string]string{
		"shareId":  dir.ShareID,
		"code":     codePart,
		"folderId": folderID,
		"offset":   "1",
		"limit":    "100",
		"type":     "0",
	}, "", time.Now().UnixMilli())
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, listURL, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", uaChromeDesktop)
	req.Header.Set("Origin", "https://www.feijipan.com")
	req.Header.Set("Referer", "https://www.feijipan.com/")
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var lRes struct {
		Code int `json:"code"`
		List []struct {
			FileType   int         `json:"fileType"`
			FileID     json.Number `json:"fileId"`
			FolderID   json.Number `json:"folderId"`
			FileName   string      `json:"fileName"`
			FolderName string      `json:"folderName"`
			FileSize   json.Number `json:"fileSize"`
		} `json:"list"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&lRes); err != nil {
		return nil, err
	}
	if lRes.Code != 200 {
		return nil, fmt.Errorf("小飞机子目录失败（code=%d）", lRes.Code)
	}
	items := make([]ResolvedItem, 0, len(lRes.List))
	for _, row := range lRes.List {
		isDir := row.FileType == 2
		id := "f:" + row.FileID.String()
		name := row.FileName
		var sz int64
		if isDir {
			id = "d:" + row.FolderID.String()
			name = row.FolderName
		} else if kb, err := strconv.ParseFloat(row.FileSize.String(), 64); err == nil {
			sz = int64(kb * 1024)
		}
		if name == "" {
			continue
		}
		items = append(items, ResolvedItem{
			ID:         id,
			Name:       name,
			Size:       sz,
			IsDir:      isDir,
			Platform:   "feijipan",
			ShareID:    dir.ShareID,
			ShareToken: dir.ShareToken,
			ParentID:   dir.ID,
		})
	}
	return items, nil
}

func (r *Resolver) listILanzouShareDir(ctx context.Context, dir ResolvedItem) ([]ResolvedItem, error) {
	uuid := dir.ShareToken
	if uuid == "" {
		uuid = md5Hex(strconv.FormatInt(time.Now().UnixNano(), 10))[:16]
	}
	ts, _ := ILanzouEncrypt(strconv.FormatInt(time.Now().UnixMilli(), 10))
	folderID := strings.TrimPrefix(dir.ID, "d:")
	u := fmt.Sprintf(
		"https://apix.ilanzou.com/unproved/share/list?uuid=%s&devType=6&devCode=%s&devModel=Chrome&devVersion=125&appVersion=&timestamp=%s&extra=2&shareId=%s&folderId=%s&offset=1&limit=100",
		uuid, uuid, url.QueryEscape(ts), url.QueryEscape(dir.ShareID), url.QueryEscape(folderID),
	)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("User-Agent", uaChromeDesktop)
	req.Header.Set("Referer", "https://www.ilanzou.com/s/"+dir.ShareID)
	req.Header.Set("Origin", "https://www.ilanzou.com")
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var res struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		List []struct {
			FileType   int         `json:"fileType"`
			FileID     json.Number `json:"fileId"`
			FolderID   json.Number `json:"folderId"`
			FileName   string      `json:"fileName"`
			FolderName string      `json:"folderName"`
			FileSize   json.Number `json:"fileSize"`
		} `json:"list"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&res); err != nil {
		return nil, err
	}
	if res.Code != 200 {
		return nil, fmt.Errorf("蓝奏优享子目录失败（%d）：%s", res.Code, res.Msg)
	}
	items := make([]ResolvedItem, 0, len(res.List))
	for _, row := range res.List {
		isDir := row.FileType == 2
		id := "f:" + row.FileID.String()
		name := row.FileName
		var sz int64
		if isDir {
			id = "d:" + row.FolderID.String()
			name = row.FolderName
		} else if kb, err := strconv.ParseFloat(row.FileSize.String(), 64); err == nil {
			sz = int64(kb * 1024)
		}
		items = append(items, ResolvedItem{
			ID:         id,
			Name:       name,
			Size:       sz,
			IsDir:      isDir,
			Platform:   "ilanzou",
			ShareID:    dir.ShareID,
			ShareToken: uuid,
			ParentID:   dir.ID,
		})
	}
	return items, nil
}
