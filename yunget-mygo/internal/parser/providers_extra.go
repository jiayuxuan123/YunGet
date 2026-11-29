package parser

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	pan123SignTable  = "adefghlmyijnopkqrstubcvwsz"
	pan123SignOffset = 57600 // +16h UTC
)

func crc32Hex(s string) string {
	return fmt.Sprintf("%x", crc32.ChecksumIEEE([]byte(s)))
}

// Pan123MakeSign 1:1 复刻 Pan123Api.kt 的 CRC32 签名算法（文档 §6.2）。
func Pan123MakeSign(apiPath string, ts int64) (string, string) {
	if ts <= 0 {
		ts = time.Now().Unix()
	}
	t := time.Unix(ts+pan123SignOffset, 0).UTC()
	minute := fmt.Sprintf("%04d%02d%02d%02d%02d", t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute())
	var sub strings.Builder
	sub.Grow(len(minute))
	for i := 0; i < len(minute); i++ {
		d := minute[i] - '0'
		if int(d) < len(pan123SignTable) {
			sub.WriteByte(pan123SignTable[d])
		}
	}
	authKey := crc32Hex(sub.String())
	rnd := rand.Intn(10_000_000)
	data := fmt.Sprintf("%d|%d|%s|web|3|%s", ts, rnd, apiPath, authKey)
	authVal := fmt.Sprintf("%d-%d-%s", ts, rnd, crc32Hex(data))
	return authKey, authVal
}

func (r *Resolver) resolveUCShare(ctx context.Context, parsed *ParsedLink, cookie string) ([]ResolvedItem, string, error) {
	bodyMap := map[string]any{
		"pwd_id":                  parsed.ShareID,
		"passcode":                parsed.Password,
		"force":                   0,
		"page":                    1,
		"size":                    50,
		"fetch_banner":            1,
		"fetch_share":             1,
		"fetch_total":             1,
		"sort":                    "file_type:asc,file_name:asc",
		"banner_platform":         "other",
		"web_platform":            "windows",
		"fetch_error_background":  1,
	}
	payload, _ := json.Marshal(bodyMap)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://pc-api.uc.cn/1/clouddrive/share/sharepage/v2/detail?pr=UCBrowser&fr=pc&ve=2.5.20",
		strings.NewReader(string(payload)))
	req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Origin", "https://drive.uc.cn")
	req.Header.Set("Referer", "https://drive.uc.cn/")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	var ur struct {
		Status  int    `json:"status"`
		Message string `json:"message"`
		Data    struct {
			DetailInfo struct {
				List []struct {
					Fid      string `json:"fid"`
					FileName string `json:"file_name"`
					Size     int64  `json:"size"`
					Dir      bool   `json:"dir"`
				} `json:"list"`
			} `json:"detail_info"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &ur); err != nil {
		return nil, "", err
	}
	if ur.Status != 200 && ur.Status != 0 {
		return nil, "", fmt.Errorf("UC 分享解析失败：%s (status=%d)", ur.Message, ur.Status)
	}
	items := make([]ResolvedItem, 0, len(ur.Data.DetailInfo.List))
	for _, f := range ur.Data.DetailInfo.List {
		items = append(items, ResolvedItem{
			ID:       f.Fid,
			Name:     f.FileName,
			Size:     f.Size,
			IsDir:    f.Dir,
			Platform: "uc",
		})
	}
	return items, fmt.Sprintf("UC 网盘分享解析成功，共 %d 项", len(items)), nil
}

func (r *Resolver) resolvePan123Share(ctx context.Context, parsed *ParsedLink) ([]ResolvedItem, string, error) {
	u := "https://yun.123pan.cn/b/api/share/get?limit=100&next=0&orderBy=file_name&orderDirection=asc&shareKey=" +
		url.QueryEscape(parsed.ShareID) + "&ParentFileId=0&Page=1"
	if parsed.Password != "" {
		u += "&SharePwd=" + url.QueryEscape(parsed.Password)
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("User-Agent", "Dart/3.12 (dart:io)")
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	var pr struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Expired  bool `json:"Expired"`
			InfoList []struct {
				FileID   json.Number `json:"FileId"`
				FileName string      `json:"FileName"`
				Size     int64       `json:"Size"`
				Type     int         `json:"Type"`
			} `json:"InfoList"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &pr); err != nil {
		return nil, "", err
	}
	if pr.Code != 0 {
		return nil, "", fmt.Errorf("123 云盘解析失败：%s (code=%d)", pr.Message, pr.Code)
	}
	if pr.Data.Expired {
		return nil, "", fmt.Errorf("123 云盘分享已失效")
	}
	items := make([]ResolvedItem, 0, len(pr.Data.InfoList))
	for _, f := range pr.Data.InfoList {
		items = append(items, ResolvedItem{
			ID:       f.FileID.String(),
			Name:     f.FileName,
			Size:     f.Size,
			IsDir:    f.Type == 1,
			Platform: "pan123",
		})
	}
	return items, fmt.Sprintf("123 云盘分享解析成功，共 %d 项", len(items)), nil
}

// resolveCtfileShare 1:1 复刻 CtfileApi.kt（含 getfile.php + get_down_url.php 真实直链获取）。
func (r *Resolver) resolveCtfileShare(ctx context.Context, parsed *ParsedLink, cookie string) ([]ResolvedItem, string, error) {
	fileCode := strings.TrimPrefix(parsed.ShareID, "f/")
	q := url.Values{
		"path":     {"f"},
		"f":        {fileCode},
		"passcode": {parsed.Password},
		"url":      {parsed.RawURL},
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://webapi.ctfile.com/getfile.php?"+q.Encode(), nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://www.ctfile.com/")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var cr struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		File    struct {
			FileID      json.Number `json:"file_id"`
			FileName    string      `json:"file_name"`
			FileSize    int64       `json:"file_size_bytes"`
			UserID      json.Number `json:"userid"`
			FileChk     string      `json:"file_chk"`
			StartTime   int64       `json:"start_time"`
			WaitSeconds int         `json:"wait_seconds"`
			ErrorType   string      `json:"error_type"`
			Message     string      `json:"message"`
		} `json:"file"`
	}
	if err := json.Unmarshal(raw, &cr); err != nil {
		return nil, "", err
	}
	if cr.Code == 423 || strings.HasPrefix(cr.File.ErrorType, "captcha_") {
		return nil, "", fmt.Errorf("此城通分享需要网页安全验证，请在网页版网盘中打开")
	}
	if cr.Code != 200 && cr.Code != 0 {
		msg := cr.File.Message
		if msg == "" {
			msg = cr.Message
		}
		return nil, "", fmt.Errorf("城通分享失败：%s (%d)", msg, cr.Code)
	}

	dlURL := ""
	if cr.File.UserID.String() != "" && cr.File.FileChk != "" && cr.File.WaitSeconds <= 5 {
		if cr.File.WaitSeconds > 0 {
			time.Sleep(time.Duration(cr.File.WaitSeconds) * time.Second)
		}
		dq := url.Values{
			"uid":          {cr.File.UserID.String()},
			"fid":          {cr.File.FileID.String()},
			"file_chk":     {cr.File.FileChk},
			"start_time":   {fmt.Sprintf("%d", cr.File.StartTime)},
			"wait_seconds": {fmt.Sprintf("%d", cr.File.WaitSeconds)},
		}
		req2, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://webapi.ctfile.com/get_down_url.php?"+dq.Encode(), nil)
		req2.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36")
		req2.Header.Set("Referer", "https://www.ctfile.com/")
		if cookie != "" {
			req2.Header.Set("Cookie", cookie)
		}
		if resp2, err := r.Client.Do(req2); err == nil {
			b2, _ := io.ReadAll(io.LimitReader(resp2.Body, 512<<10))
			resp2.Body.Close()
			var dr struct {
				DownloadURL string `json:"download_url"`
				DownURL     string `json:"downurl"`
			}
			_ = json.Unmarshal(b2, &dr)
			dlURL = dr.DownloadURL
			if dlURL == "" {
				dlURL = dr.DownURL
			}
		}
	}

	return []ResolvedItem{{
		ID:       "f" + cr.File.FileID.String(),
		Name:     cr.File.FileName,
		Size:     cr.File.FileSize,
		URL:      dlURL,
		Platform: "ctfile",
		Headers:  map[string]string{"Referer": "https://www.ctfile.com/"},
	}}, "城通网盘单文件解析成功", nil
}

func (r *Resolver) searchUCDrive(ctx context.Context, cookie, kw string) ([]ResolvedItem, error) {
	u := "https://pc-api.uc.cn/1/clouddrive/file/sort?pr=UCBrowser&fr=pc&pdir_fid=0&_page=1&_size=100&_fetch_total=1"
	if kw != "" {
		u = "https://pc-api.uc.cn/1/clouddrive/file/search?pr=UCBrowser&fr=pc&q=" + url.QueryEscape(kw) + "&_page=1&_size=100"
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://drive.uc.cn/")
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	var ur struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			List []struct {
				Fid      string `json:"fid"`
				FileName string `json:"file_name"`
				Size     int64  `json:"size"`
				Dir      bool   `json:"dir"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &ur); err != nil {
		return nil, err
	}
	if ur.Code != 0 {
		return nil, fmt.Errorf("UC 云盘接口异常（code=%d %s）", ur.Code, ur.Message)
	}
	items := make([]ResolvedItem, 0, len(ur.Data.List))
	for _, f := range ur.Data.List {
		items = append(items, ResolvedItem{ID: f.Fid, Name: f.FileName, Size: f.Size, IsDir: f.Dir, Platform: "uc"})
	}
	return items, nil
}

func (r *Resolver) searchPan123Drive(ctx context.Context, token, kw string) ([]ResolvedItem, error) {
	apiPath := "/b/api/file/list/new"
	q := url.Values{
		"driveId":        {"0"},
		"limit":          {"100"},
		"next":           {"0"},
		"orderBy":        {"file_name"},
		"orderDirection": {"asc"},
		"parentFileId":   {"0"},
		"trashed":        {"false"},
		"SearchData":     {kw},
		"Page":           {"1"},
	}
	k, v := Pan123MakeSign(apiPath, time.Now().Unix())
	q.Set(k, v)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://yun.123pan.cn"+apiPath+"?"+q.Encode(), nil)
	if !strings.HasPrefix(strings.ToLower(token), "bearer ") {
		token = "Bearer " + token
	}
	req.Header.Set("Authorization", token)
	req.Header.Set("platform", "web")
	req.Header.Set("app-version", "3")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/127.0.0.0 Safari/537.36")
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	var pr struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			InfoList []struct {
				FileID   json.Number `json:"FileId"`
				FileName string      `json:"FileName"`
				Size     int64       `json:"Size"`
				Type     int         `json:"Type"`
			} `json:"InfoList"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &pr); err != nil {
		return nil, err
	}
	if pr.Code != 0 {
		return nil, fmt.Errorf("123 云盘列表/搜索失败（code=%d %s）", pr.Code, pr.Message)
	}
	items := make([]ResolvedItem, 0, len(pr.Data.InfoList))
	for _, f := range pr.Data.InfoList {
		items = append(items, ResolvedItem{ID: f.FileID.String(), Name: f.FileName, Size: f.Size, IsDir: f.Type == 1, Platform: "pan123"})
	}
	return items, nil
}
