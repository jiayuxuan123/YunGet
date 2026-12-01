package parser

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// SmsChallenge 短信登录发码后返回的上下文挑战凭据。
type SmsChallenge struct {
	Platform       string
	Phone          string
	DeviceID       string
	CreditKey      string // 迅雷 creditkey
	SmsToken       string // 迅雷 token
	VerificationID string // 光鸭 verification_id
	IsUser         bool   // 光鸭是否老用户
	Message        string
}

// =========================================================================
// 1. 全部网盘批量移动：MoveDriveItems（夸克/UC/百度/115/139/123/迅雷/光鸭/蓝奏优享/蓝奏）
// =========================================================================

func (r *Resolver) MoveDriveItems(ctx context.Context, platform, cookie string, items []ResolvedItem, destParentID string) error {
	if len(items) == 0 {
		return fmt.Errorf("请先选择要移动的文件或文件夹")
	}
	if strings.TrimSpace(cookie) == "" {
		return fmt.Errorf("请先登录 %s 账号", platform)
	}
	dest := strings.TrimSpace(destParentID)
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}

	switch platform {
	case "quark", "uc":
		if dest == "" {
			dest = "0"
		}
		endpoint := "https://drive-pc.quark.cn/1/clouddrive/file/move?pr=ucpro&fr=pc"
		if platform == "uc" {
			endpoint = "https://pc-api.uc.cn/1/clouddrive/file/move?pr=UCBrowser&fr=pc"
		}
		raw, _ := json.Marshal(map[string]any{
			"action_type": 1,
			"to_pdir_fid": dest,
			"filelist":    ids,
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("%s 移动失败（HTTP %d）", platform, resp.StatusCode)
		}
		return nil

	case "baidu":
		if dest == "" {
			dest = "/"
		}
		list := make([]map[string]string, 0, len(items))
		for _, it := range items {
			if it.Path == "" {
				continue
			}
			list = append(list, map[string]string{
				"path":    it.Path,
				"dest":    dest,
				"newname": it.Name,
			})
		}
		if len(list) == 0 {
			return fmt.Errorf("百度所选文件缺少原路径信息")
		}
		fl, _ := json.Marshal(list)
		form := url.Values{}
		form.Set("filelist", string(fl))
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://pan.baidu.com/api/filemanager?async=2&onnest=fail&opera=move&newVerify=1&clienttype=0&app_id=250528&web=1", strings.NewReader(form.Encode()))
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
			return fmt.Errorf("百度移动失败（errno=%d %s）", br.Errno, BaiduErrnoHint(br.Errno))
		}
		return nil

	case "pan115":
		if dest == "" {
			dest = "0"
		}
		form := url.Values{}
		form.Set("pid", dest)
		for i, id := range ids {
			form.Set(fmt.Sprintf("fid[%d]", i), id)
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://webapi.115.com/files/move", strings.NewReader(form.Encode()))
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
			return fmt.Errorf("115 移动失败：%s", pr.Error)
		}
		return nil

	case "c139":
		if dest == "" {
			dest = "/"
		}
		raw, _ := json.Marshal(map[string]any{
			"fileIds":        ids,
			"toParentFileId": dest,
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://personal-kd-njs.yun.139.com/hcy/file/batchMove", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json;charset=UTF-8")
		req.Header.Set("Authorization", cookie)
		req.Header.Set("mcloud-sign", c139SignHeader(string(raw)))
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("移动云盘移动失败（HTTP %d）", resp.StatusCode)
		}
		return nil

	case "pan123":
		pid, _ := strconv.ParseInt(dest, 10, 64)
		list := make([]map[string]any, 0, len(ids))
		for _, id := range ids {
			fid, _ := strconv.ParseInt(id, 10, 64)
			list = append(list, map[string]any{"FileId": fid})
		}
		raw, _ := json.Marshal(map[string]any{
			"fileIdList":    list,
			"parentFileId":  pid,
			"event":         "fileMove",
			"operatePlace":  1,
			"RequestSource": nil,
		})
		signKey, signVal := Pan123MakeSign("/b/api/file/mod_pid", time.Now().Unix())
		u := fmt.Sprintf("https://yun.123pan.cn/b/api/file/mod_pid?%s=%s", signKey, signVal)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+strings.TrimPrefix(strings.TrimSpace(cookie), "Bearer "))
		req.Header.Set("Platform", "web")
		req.Header.Set("App-Version", "3")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		var pr struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&pr)
		if pr.Code != 0 {
			return fmt.Errorf("123 云盘移动失败：%s", pr.Message)
		}
		return nil

	case "xunlei":
		devID := "78a70629a2b17d0b4302317ffa94807a"
		capTok := r.initXunleiCaptcha(ctx, devID, "POST:/drive/v1/files:batchMove")
		raw, _ := json.Marshal(map[string]any{
			"ids": ids,
			"to":  map[string]any{"parent_id": dest},
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api-pan.xunlei.com/drive/v1/files:batchMove", bytes.NewReader(raw))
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
			return fmt.Errorf("迅雷移动失败（HTTP %d）", resp.StatusCode)
		}
		return nil

	case "guangya":
		raw, _ := json.Marshal(map[string]any{
			"fileIds":  ids,
			"parentId": dest,
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.guangyapan.com/userres/v1/file/move_file", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+strings.TrimPrefix(strings.TrimSpace(cookie), "Bearer "))
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("光鸭移动失败（HTTP %d）", resp.StatusCode)
		}
		return nil

	case "ilanzou":
		appToken, uuid := parseILanzouCred(cookie)
		if dest == "" {
			dest = "-1"
		}
		ts, _ := ILanzouEncrypt(fmt.Sprintf("%d", time.Now().UnixMilli()))
		u := fmt.Sprintf("https://apis.ilanzou.com/proved/file/folder/move?uuid=%s&devType=6&devCode=%s&devModel=chrome&devVersion=125&appVersion=&appToken=%s&timestamp=%s&extra=2",
			url.QueryEscape(uuid), url.QueryEscape(uuid), url.QueryEscape(appToken), url.QueryEscape(ts))
		raw, _ := json.Marshal(map[string]any{
			"fileIds":  strings.Join(ids, ","),
			"folderId": dest,
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("蓝奏优享移动失败（HTTP %d）", resp.StatusCode)
		}
		return nil

	case "lanzou":
		if dest == "" {
			dest = "-1"
		}
		for _, it := range items {
			form := url.Values{}
			form.Set("task", "20")
			form.Set("folder_id", dest)
			form.Set("file_id", strings.TrimPrefix(it.ID, "f:"))
			req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://pc.woozooo.com/doupload.php", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Cookie", cookie)
			req.Header.Set("Referer", "https://pc.woozooo.com/mydisk.php")
			req.Header.Set("User-Agent", uaChromeDesktop)
			resp, err := r.Client.Do(req)
			if err != nil {
				return err
			}
			resp.Body.Close()
			if resp.StatusCode >= 300 {
				return fmt.Errorf("蓝奏云移动失败（HTTP %d）", resp.StatusCode)
			}
		}
		return nil

	default:
		return fmt.Errorf("%s 暂不支持移动文件", platform)
	}
}

// =========================================================================
// 2. 全网盘真实本地文件上传（夸克/UC/115/139/123/蓝奏优享/光鸭/蓝奏）
// =========================================================================

func fileDigests(path string) (md5Hex, sha1Hex, sha256Hex string, size int64, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", "", "", 0, err
	}
	defer f.Close()
	hMD5 := md5.New()
	hSHA1 := sha1.New()
	hSHA256 := sha256.New()
	n, err := io.Copy(io.MultiWriter(hMD5, hSHA1, hSHA256), f)
	if err != nil {
		return "", "", "", 0, err
	}
	return hex.EncodeToString(hMD5.Sum(nil)), hex.EncodeToString(hSHA1.Sum(nil)), hex.EncodeToString(hSHA256.Sum(nil)), n, nil
}

func guessMimeType(name string) string {
	if mt := mime.TypeByExtension(filepath.Ext(name)); mt != "" {
		if idx := strings.IndexByte(mt, ';'); idx > 0 {
			return strings.TrimSpace(mt[:idx])
		}
		return mt
	}
	return "application/octet-stream"
}

func (r *Resolver) uploadExtraDrive(ctx context.Context, platform, cookie, parentID, localPath string) error {
	switch platform {
	case "quark":
		return r.uploadQuarkLike(ctx, "https://drive-pc.quark.cn", "ucpro", "https://pan.quark.cn", cookie, parentID, localPath)
	case "uc":
		return r.uploadQuarkLike(ctx, "https://pc-api.uc.cn", "UCBrowser", "https://drive.uc.cn", cookie, parentID, localPath)
	case "pan115":
		return r.uploadPan115(ctx, cookie, parentID, localPath)
	case "c139":
		return r.uploadC139(ctx, cookie, parentID, localPath)
	case "pan123":
		return r.uploadPan123(ctx, cookie, parentID, localPath)
	case "ilanzou":
		return r.uploadILanzou(ctx, cookie, parentID, localPath)
	case "guangya":
		return r.uploadGuangYa(ctx, cookie, parentID, localPath)
	case "lanzou":
		return r.uploadLanzou(ctx, cookie, parentID, localPath)
	default:
		return fmt.Errorf("%s 暂不支持客户端直传", platform)
	}
}

// uploadQuarkLike 1:1 复刻 QuarkUpload.kt（夸克 / UC 共用 OSS 分片+秒传协议）。
func (r *Resolver) uploadQuarkLike(ctx context.Context, apiBase, product, origin, cookie, parentFid, localPath string) error {
	if parentFid == "" {
		parentFid = "0"
	}
	md5Str, sha1Str, _, size, err := fileDigests(localPath)
	if err != nil {
		return err
	}
	if size == 0 {
		return fmt.Errorf("网盘不支持上传空文件")
	}
	name := filepath.Base(localPath)
	mimeType := guessMimeType(name)
	const ossAgent = "aliyun-sdk-js/6.6.1 Chrome 98.0.4758.80 on Windows 10 64-bit"

	postJSON := func(apiPath string, body map[string]any) (map[string]any, error) {
		raw, _ := json.Marshal(body)
		u := fmt.Sprintf("%s/1/clouddrive/%s?pr=%s&fr=pc", apiBase, apiPath, product)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("Referer", origin+"/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out)
		if resp.StatusCode >= 300 {
			return nil, fmt.Errorf("请求 %s 失败（HTTP %d）", apiPath, resp.StatusCode)
		}
		if data, ok := out["data"].(map[string]any); ok {
			return data, nil
		}
		return out, nil
	}

	nowMs := time.Now().UnixMilli()
	pre, err := postJSON("file/upload/pre", map[string]any{
		"ccp_hash_update": true,
		"dir_name":        "",
		"file_name":       name,
		"format_type":     mimeType,
		"pdir_fid":        parentFid,
		"size":            size,
		"l_created_at":    nowMs,
		"l_updated_at":    nowMs,
		"same_path_reuse": false,
	})
	if err != nil {
		return err
	}
	taskID, _ := pre["task_id"].(string)
	if taskID == "" {
		return fmt.Errorf("网盘未返回上传任务 ID")
	}

	// 秒传校验
	hashRes, err := postJSON("file/update/hash", map[string]any{
		"md5":     md5Str,
		"sha1":    sha1Str,
		"task_id": taskID,
	})
	if err != nil {
		return err
	}
	if fin, _ := hashRes["finish"].(bool); fin {
		return nil
	}

	bucket, _ := pre["bucket"].(string)
	objKey, _ := pre["obj_key"].(string)
	uploadID, _ := pre["upload_id"].(string)
	uploadURLStr, _ := pre["upload_url"].(string)
	parsedUp, _ := url.Parse(uploadURLStr)
	if bucket == "" || objKey == "" || uploadID == "" || parsedUp == nil || parsedUp.Host == "" {
		return fmt.Errorf("网盘未返回完整 OSS 上传凭据")
	}
	bucketHost := parsedUp.Host
	if !strings.HasPrefix(bucketHost, bucket+".") {
		bucketHost = bucket + "." + bucketHost
	}
	segs := strings.Split(objKey, "/")
	for i, s := range segs {
		segs[i] = strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
	}
	address := "https://" + bucketHost + "/" + strings.Join(segs, "/")

	partSize := int64(8 * 1024 * 1024)
	if md, ok := pre["metadata"].(map[string]any); ok {
		if ps, ok := md["part_size"].(float64); ok && ps > 0 {
			partSize = int64(ps)
		}
	}

	authorize := func(meta string) (string, error) {
		res, err := postJSON("file/upload/auth", map[string]any{
			"auth_info": pre["auth_info"],
			"auth_meta": meta,
			"task_id":   taskID,
		})
		if err != nil {
			return "", err
		}
		ak, _ := res["auth_key"].(string)
		if ak == "" {
			return "", fmt.Errorf("网盘未签发 OSS 授权")
		}
		return ak, nil
	}

	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer f.Close()

	count := (size + partSize - 1) / partSize
	etags := make([]string, 0, count)
	for idx := int64(0); idx < count; idx++ {
		start := idx * partSize
		length := partSize
		if start+length > size {
			length = size - start
		}
		buf := make([]byte, length)
		if _, err := io.ReadFull(io.NewSectionReader(f, start, length), buf); err != nil {
			return err
		}
		date := time.Now().UTC().Format(http.TimeFormat)
		meta := fmt.Sprintf("PUT\n\n%s\n%s\nx-oss-date:%s\nx-oss-user-agent:%s\n/%s/%s?partNumber=%d&uploadId=%s",
			mimeType, date, date, ossAgent, bucket, objKey, idx+1, uploadID)
		ak, err := authorize(meta)
		if err != nil {
			return err
		}
		putReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, fmt.Sprintf("%s?partNumber=%d&uploadId=%s", address, idx+1, uploadID), bytes.NewReader(buf))
		putReq.Header.Set("Content-Type", mimeType)
		putReq.Header.Set("Authorization", ak)
		putReq.Header.Set("Referer", origin+"/")
		putReq.Header.Set("User-Agent", uaChromeDesktop)
		putReq.Header.Set("x-oss-date", date)
		putReq.Header.Set("x-oss-user-agent", ossAgent)
		putResp, err := r.Client.Do(putReq)
		if err != nil {
			return err
		}
		etag := putResp.Header.Get("ETag")
		putResp.Body.Close()
		if putResp.StatusCode >= 300 || etag == "" {
			return fmt.Errorf("分片 %d 上传失败（HTTP %d）", idx+1, putResp.StatusCode)
		}
		etags = append(etags, etag)
	}

	// Complete multipart XML
	var xmlBuf strings.Builder
	xmlBuf.WriteString("<CompleteMultipartUpload>")
	for i, et := range etags {
		xmlBuf.WriteString(fmt.Sprintf("<Part><PartNumber>%d</PartNumber><ETag>%s</ETag></Part>", i+1, et))
	}
	xmlBuf.WriteString("</CompleteMultipartUpload>")
	xmlStr := xmlBuf.String()
	md5Sum := md5.Sum([]byte(xmlStr))
	contentMD5 := base64.StdEncoding.EncodeToString(md5Sum[:])
	cbBytes, _ := json.Marshal(pre["callback"])
	cbB64 := base64.StdEncoding.EncodeToString(cbBytes)
	date := time.Now().UTC().Format(http.TimeFormat)
	compMeta := fmt.Sprintf("POST\n%s\napplication/xml\n%s\nx-oss-callback:%s\nx-oss-date:%s\nx-oss-user-agent:%s\n/%s/%s?uploadId=%s",
		contentMD5, date, cbB64, date, ossAgent, bucket, objKey, uploadID)
	compAuth, err := authorize(compMeta)
	if err != nil {
		return err
	}
	compReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s?uploadId=%s", address, uploadID), strings.NewReader(xmlStr))
	compReq.Header.Set("Content-Type", "application/xml")
	compReq.Header.Set("Authorization", compAuth)
	compReq.Header.Set("Content-MD5", contentMD5)
	compReq.Header.Set("Referer", origin+"/")
	compReq.Header.Set("User-Agent", uaChromeDesktop)
	compReq.Header.Set("x-oss-callback", cbB64)
	compReq.Header.Set("x-oss-date", date)
	compReq.Header.Set("x-oss-user-agent", ossAgent)
	compResp, err := r.Client.Do(compReq)
	if err != nil {
		return err
	}
	compResp.Body.Close()
	if compResp.StatusCode >= 300 {
		return fmt.Errorf("合并 OSS 分段失败（HTTP %d）", compResp.StatusCode)
	}
	_, err = postJSON("file/upload/finish", map[string]any{"obj_key": objKey, "task_id": taskID})
	return err
}

// uploadPan115 1:1 复刻 Pan115Api.upload（sampleinitupload.php + OSS 表单直传）。
func (r *Resolver) uploadPan115(ctx context.Context, cookie, pid, localPath string) error {
	if pid == "" {
		pid = "0"
	}
	st, err := os.Stat(localPath)
	if err != nil {
		return err
	}
	name := filepath.Base(localPath)
	form := url.Values{}
	form.Set("filename", name)
	form.Set("filesize", strconv.FormatInt(st.Size(), 10))
	form.Set("target", "U_1_"+pid)
	form.Set("path", "")
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://uplb.115.com/3.0/sampleinitupload.php", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Referer", "https://115.com/")
	req.Header.Set("User-Agent", uaChromeDesktop)
	resp, err := r.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var initRes struct {
		Host      string `json:"host"`
		Object    string `json:"object"`
		Policy    string `json:"policy"`
		AccessID  string `json:"accessid"`
		Signature string `json:"signature"`
		Callback  string `json:"callback"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&initRes)
	if initRes.Host == "" || initRes.Object == "" || initRes.Policy == "" {
		return fmt.Errorf("115 获取上传凭据失败（请检查登录态与空间）")
	}

	var mbuf bytes.Buffer
	mw := multipart.NewWriter(&mbuf)
	_ = mw.WriteField("name", name)
	_ = mw.WriteField("key", initRes.Object)
	_ = mw.WriteField("policy", initRes.Policy)
	_ = mw.WriteField("OSSAccessKeyId", initRes.AccessID)
	_ = mw.WriteField("success_action_status", "200")
	_ = mw.WriteField("callback", initRes.Callback)
	_ = mw.WriteField("signature", initRes.Signature)
	fw, err := mw.CreateFormFile("file", name)
	if err != nil {
		return err
	}
	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	_, err = io.Copy(fw, f)
	f.Close()
	if err != nil {
		return err
	}
	_ = mw.Close()

	upReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, initRes.Host, &mbuf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("User-Agent", uaChromeDesktop)
	upResp, err := r.Client.Do(upReq)
	if err != nil {
		return err
	}
	defer upResp.Body.Close()
	if upResp.StatusCode >= 300 {
		return fmt.Errorf("115 OSS 上传失败（HTTP %d）", upResp.StatusCode)
	}
	return nil
}

// uploadC139 1:1 复刻 C139Api.upload（SHA-256 秒传 + 分片 PUT + complete）。
func (r *Resolver) uploadC139(ctx context.Context, cookie, parentID, localPath string) error {
	if parentID == "" {
		parentID = "/"
	}
	_, _, sha256Hex, size, err := fileDigests(localPath)
	if err != nil {
		return err
	}
	name := filepath.Base(localPath)
	partSize := int64(100 * 1024 * 1024)
	count := (size + partSize - 1) / partSize
	if count < 1 {
		count = 1
	}
	parts := make([]map[string]any, 0, count)
	for i := int64(0); i < count; i++ {
		ps := partSize
		if i*partSize+ps > size {
			ps = size - i*partSize
		}
		parts = append(parts, map[string]any{
			"partNumber":      i + 1,
			"partSize":        ps,
			"parallelHashCtx": map[string]any{"partOffset": i * partSize},
		})
	}
	postCloud := func(endpoint string, body map[string]any) (map[string]any, error) {
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json;charset=UTF-8")
		req.Header.Set("Authorization", cookie)
		req.Header.Set("mcloud-sign", c139SignHeader(string(raw)))
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out)
		if resp.StatusCode >= 300 {
			return nil, fmt.Errorf("移动云盘接口失败（HTTP %d）", resp.StatusCode)
		}
		if d, ok := out["data"].(map[string]any); ok {
			return d, nil
		}
		return out, nil
	}

	firstBatch := parts
	if len(firstBatch) > 100 {
		firstBatch = firstBatch[:100]
	}
	created, err := postCloud("https://personal-kd-njs.yun.139.com/hcy/file/create", map[string]any{
		"contentHash":          sha256Hex,
		"contentHashAlgorithm": "SHA256",
		"contentType":          "application/octet-stream",
		"parallelUpload":       false,
		"partInfos":            firstBatch,
		"size":                 size,
		"parentFileId":         parentID,
		"name":                 name,
		"type":                 "file",
		"fileRenameMode":       "auto_rename",
	})
	if err != nil {
		return err
	}
	fileID, _ := created["fileId"].(string)
	if rapid, _ := created["rapidUpload"].(bool); rapid {
		return nil
	}
	uploadID, _ := created["uploadId"].(string)
	if fileID == "" || uploadID == "" {
		return fmt.Errorf("移动云盘未返回有效上传任务")
	}

	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer f.Close()

	batchData := created
	for first := int64(0); first < count; {
		if first > 0 {
			end := first + 100
			if end > count {
				end = count
			}
			batchData, err = postCloud("https://personal-kd-njs.yun.139.com/hcy/file/getUploadUrl", map[string]any{
				"fileId":    fileID,
				"uploadId":  uploadID,
				"partInfos": parts[first:end],
			})
			if err != nil {
				return err
			}
		}
		arr, _ := batchData["partInfos"].([]any)
		if len(arr) == 0 {
			return fmt.Errorf("移动云盘未返回分片上传地址")
		}
		for _, rawPart := range arr {
			pm, _ := rawPart.(map[string]any)
			pn := int64(pm["partNumber"].(float64)) - 1
			upURL, _ := pm["uploadUrl"].(string)
			start := pn * partSize
			length := partSize
			if start+length > size {
				length = size - start
			}
			putReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, upURL, io.NewSectionReader(f, start, length))
			putReq.ContentLength = length
			putReq.Header.Set("Content-Type", "application/octet-stream")
			putReq.Header.Set("Origin", "https://yun.139.com")
			putReq.Header.Set("Referer", "https://yun.139.com/")
			putResp, err := r.Client.Do(putReq)
			if err != nil {
				return err
			}
			putResp.Body.Close()
			if putResp.StatusCode >= 300 {
				return fmt.Errorf("移动云盘分片上传失败（HTTP %d）", putResp.StatusCode)
			}
		}
		first += int64(len(arr))
	}

	_, err = postCloud("https://personal-kd-njs.yun.139.com/hcy/file/complete", map[string]any{
		"contentHash":          sha256Hex,
		"contentHashAlgorithm": "SHA256",
		"fileId":               fileID,
		"uploadId":             uploadID,
	})
	return err
}

// uploadPan123 1:1 复刻 Pan123Api.upload（upload_request 秒传 + 预签名分片 PUT + upload_complete/v2）。
func (r *Resolver) uploadPan123(ctx context.Context, token, parentID, localPath string) error {
	md5Str, _, _, size, err := fileDigests(localPath)
	if err != nil {
		return err
	}
	pid, _ := strconv.ParseInt(parentID, 10, 64)
	name := filepath.Base(localPath)
	post123 := func(apiPath string, body map[string]any) (map[string]any, error) {
		raw, _ := json.Marshal(body)
		sk, sv := Pan123MakeSign(apiPath, time.Now().Unix())
		u := fmt.Sprintf("https://yun.123pan.cn%s?%s=%s", apiPath, sk, sv)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+strings.TrimPrefix(strings.TrimSpace(token), "Bearer "))
		req.Header.Set("Platform", "web")
		req.Header.Set("App-Version", "3")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out)
		if code, ok := out["code"].(float64); ok && int(code) != 0 {
			msg, _ := out["message"].(string)
			return nil, fmt.Errorf("123 云盘接口错误：%s", msg)
		}
		if d, ok := out["data"].(map[string]any); ok {
			return d, nil
		}
		return out, nil
	}

	pre, err := post123("/b/api/file/upload_request", map[string]any{
		"driveId":      0,
		"duplicate":    1,
		"etag":         md5Str,
		"fileName":     name,
		"parentFileId": pid,
		"size":         size,
		"type":         0,
	})
	if err != nil {
		return err
	}
	if reuse, _ := pre["Reuse"].(bool); reuse {
		return nil
	}
	uploadID, _ := pre["UploadId"].(string)
	bucket, _ := pre["Bucket"].(string)
	objKey, _ := pre["Key"].(string)
	if uploadID == "" || objKey == "" {
		return fmt.Errorf("123 云盘未返回预签名上传凭据")
	}

	var fileIDNum int64
	if info, ok := pre["Info"].(map[string]any); ok {
		if fid, ok := info["FileId"].(float64); ok {
			fileIDNum = int64(fid)
		}
	}
	if fileIDNum == 0 {
		if fid, ok := pre["FileId"].(float64); ok {
			fileIDNum = int64(fid)
		}
	}

	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer f.Close()

	chunkSize := int64(16 * 1024 * 1024)
	count := (size + chunkSize - 1) / chunkSize
	if count < 1 {
		count = 1
	}
	for i := int64(0); i < count; i++ {
		apiPath := "/b/api/file/s3_repare_upload_parts_batch"
		if count == 1 {
			apiPath = "/b/api/file/s3_upload_object/auth"
		}
		authData, err := post123(apiPath, map[string]any{
			"StorageNode":     pre["StorageNode"],
			"bucket":          bucket,
			"key":             objKey,
			"uploadId":        uploadID,
			"partNumberStart": i + 1,
			"partNumberEnd":   i + 2,
		})
		if err != nil {
			return err
		}
		urls, _ := authData["presignedUrls"].(map[string]any)
		upURL, _ := urls[strconv.FormatInt(i+1, 10)].(string)
		if upURL == "" {
			return fmt.Errorf("123 云盘未返回分片 %d 预签名地址", i+1)
		}
		start := i * chunkSize
		length := chunkSize
		if start+length > size {
			length = size - start
		}
		putReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, upURL, io.NewSectionReader(f, start, length))
		putReq.ContentLength = length
		putResp, err := r.Client.Do(putReq)
		if err != nil {
			return err
		}
		putResp.Body.Close()
		if putResp.StatusCode >= 300 {
			return fmt.Errorf("123 分片上传失败（HTTP %d）", putResp.StatusCode)
		}
	}

	_, err = post123("/b/api/file/upload_complete/v2", map[string]any{
		"StorageNode": pre["StorageNode"],
		"bucket":      bucket,
		"key":         objKey,
		"uploadId":    uploadID,
		"fileId":      fileIDNum,
		"fileSize":    size,
		"isMultipart": count > 1,
	})
	return err
}

func parseILanzouCred(cookie string) (appToken, uuid string) {
	var obj struct {
		AppToken string `json:"appToken"`
		UUID     string `json:"uuid"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(cookie)), &obj) == nil && obj.AppToken != "" {
		if obj.UUID == "" {
			obj.UUID = md5Hex(obj.AppToken)[:16]
		}
		return obj.AppToken, obj.UUID
	}
	t := strings.TrimSpace(cookie)
	return t, md5Hex(t)[:16]
}

// uploadILanzou 1:1 复刻 ILanzouApi.upload（getUpToken 秒传 + 七牛表单直传 + 7n/results 轮询）。
func (r *Resolver) uploadILanzou(ctx context.Context, cookie, folderID, localPath string) error {
	if folderID == "" {
		folderID = "-1"
	}
	appToken, uuid := parseILanzouCred(cookie)
	md5Str, _, _, size, err := fileDigests(localPath)
	if err != nil {
		return err
	}
	name := filepath.Base(localPath)
	ts, _ := ILanzouEncrypt(fmt.Sprintf("%d", time.Now().UnixMilli()))
	preURL := fmt.Sprintf("https://apis.ilanzou.com/proved/7n/getUpToken?uuid=%s&devType=6&devCode=%s&devModel=chrome&devVersion=125&appVersion=&appToken=%s&timestamp=%s&extra=2",
		url.QueryEscape(uuid), url.QueryEscape(uuid), url.QueryEscape(appToken), url.QueryEscape(ts))
	sizeKiB := (size + 1023) / 1024
	if sizeKiB < 1 {
		sizeKiB = 1
	}
	preBody, _ := json.Marshal(map[string]any{
		"fileId":   "",
		"fileName": name,
		"fileSize": sizeKiB,
		"folderId": folderID,
		"md5":      md5Str,
		"type":     1,
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, preURL, bytes.NewReader(preBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", uaChromeDesktop)
	resp, err := r.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var pre struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			UpToken string `json:"upToken"`
		} `json:"data"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&pre)
	if pre.Data.UpToken == "" {
		return fmt.Errorf("蓝奏优享获取上传凭证失败：%s", pre.Msg)
	}
	if pre.Data.UpToken == "-1" {
		return nil // 秒传命中
	}

	now := time.Now()
	key := fmt.Sprintf("disk/%04d/%02d/%02d/%s/%d.rar", now.Year(), now.Month(), now.Day(), uuid, now.UnixMilli())
	var mbuf bytes.Buffer
	mw := multipart.NewWriter(&mbuf)
	_ = mw.WriteField("token", pre.Data.UpToken)
	_ = mw.WriteField("key", key)
	_ = mw.WriteField("fname", name)
	fw, err := mw.CreateFormFile("file", name)
	if err != nil {
		return err
	}
	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	_, err = io.Copy(fw, f)
	f.Close()
	if err != nil {
		return err
	}
	_ = mw.Close()

	upReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://upload.qiniup.com/", &mbuf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("User-Agent", uaChromeDesktop)
	upResp, err := r.Client.Do(upReq)
	if err != nil {
		return err
	}
	defer upResp.Body.Close()
	if upResp.StatusCode >= 300 {
		return fmt.Errorf("蓝奏优享七牛上传失败（HTTP %d）", upResp.StatusCode)
	}
	return nil
}

// uploadGuangYa 1:1 复刻 GuangYaApi.upload（get_res_center_token 秒传 + OSS STS V1 签名直传 + 任务轮询）。
func (r *Resolver) uploadGuangYa(ctx context.Context, token, parentID, localPath string) error {
	md5Str, _, _, size, err := fileDigests(localPath)
	if err != nil {
		return err
	}
	name := filepath.Base(localPath)
	bearer := "Bearer " + strings.TrimPrefix(strings.TrimSpace(token), "Bearer ")
	body, _ := json.Marshal(map[string]any{
		"capacity": 2,
		"name":     name,
		"parentId": parentID,
		"res":      map[string]any{"fileSize": size, "md5": md5Str},
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.guangyapan.com/nd.bizuserres.s/v1/get_res_center_token", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", bearer)
	req.Header.Set("User-Agent", uaChromeDesktop)
	resp, err := r.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var res map[string]any
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&res)
	codeStr := fmt.Sprintf("%v", res["code"])
	data, _ := res["data"].(map[string]any)
	if data == nil {
		return fmt.Errorf("光鸭未返回上传任务（code=%s）", codeStr)
	}
	taskID, _ := data["taskId"].(string)
	if codeStr != "156" {
		strField := func(k string) string {
			if v, ok := data[k].(string); ok && v != "" {
				return v
			}
			if cr, ok := data["creds"].(map[string]any); ok {
				if v, ok := cr[k].(string); ok {
					return v
				}
			}
			return ""
		}
		endpoint := strField("fullEndPoint")
		if endpoint == "" {
			endpoint = strField("endPoint")
		}
		bucket := strField("bucketName")
		objPath := strings.TrimPrefix(strField("objectPath"), "/")
		ak := strField("accessKeyID")
		if ak == "" {
			ak = strField("accessKeyId")
		}
		sk := strField("secretAccessKey")
		sts := strField("sessionToken")
		if endpoint == "" || bucket == "" || objPath == "" || ak == "" || sk == "" {
			return fmt.Errorf("光鸭返回 OSS 凭据不完整")
		}
		if !strings.HasPrefix(endpoint, "http") {
			endpoint = "https://" + endpoint
		}
		u, _ := url.Parse(endpoint)
		host := u.Host
		if !strings.HasPrefix(host, bucket+".") {
			host = bucket + "." + host
		}
		putURL := "https://" + host + "/" + objPath
		date := time.Now().UTC().Format(http.TimeFormat)
		mimeType := "application/octet-stream"
		canon := fmt.Sprintf("PUT\n\n%s\n%s\nx-oss-security-token:%s\n/%s/%s", mimeType, date, sts, bucket, objPath)
		mac := hmac.New(sha1.New, []byte(sk))
		mac.Write([]byte(canon))
		sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))

		f, err := os.Open(localPath)
		if err != nil {
			return err
		}
		putReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, putURL, f)
		putReq.ContentLength = size
		putReq.Header.Set("Content-Type", mimeType)
		putReq.Header.Set("Date", date)
		putReq.Header.Set("x-oss-security-token", sts)
		putReq.Header.Set("Authorization", "OSS "+ak+":"+sig)
		putResp, err := r.Client.Do(putReq)
		f.Close()
		if err != nil {
			return err
		}
		putResp.Body.Close()
		if putResp.StatusCode >= 300 {
			return fmt.Errorf("光鸭 OSS 直传失败（HTTP %d）", putResp.StatusCode)
		}
	}
	if taskID != "" {
		// 轮询任务确认落库
		for i := 0; i < 8; i++ {
			tb, _ := json.Marshal(map[string]string{"taskId": taskID})
			treq, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.guangyapan.com/nd.bizuserres.s/v1/get_info_by_task_id", bytes.NewReader(tb))
			treq.Header.Set("Content-Type", "application/json")
			treq.Header.Set("Authorization", bearer)
			tresp, err := r.Client.Do(treq)
			if err == nil {
				var tr map[string]any
				_ = json.NewDecoder(io.LimitReader(tresp.Body, 1<<20)).Decode(&tr)
				tresp.Body.Close()
				if td, ok := tr["data"].(map[string]any); ok {
					if fid, _ := td["fileId"].(string); fid != "" {
						return nil
					}
				}
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(800 * time.Millisecond):
			}
		}
	}
	return nil
}

// uploadLanzou 1:1 复刻 LanzouUpload.kt（html5up.php 表单上传）。
func (r *Resolver) uploadLanzou(ctx context.Context, cookie, folderID, localPath string) error {
	if folderID == "" {
		folderID = "-1"
	}
	name := filepath.Base(localPath)
	var mbuf bytes.Buffer
	mw := multipart.NewWriter(&mbuf)
	_ = mw.WriteField("task", "1")
	_ = mw.WriteField("vie", "2")
	_ = mw.WriteField("ve", "2")
	_ = mw.WriteField("id", "WU_FILE_0")
	_ = mw.WriteField("name", name)
	_ = mw.WriteField("folder_id_bb_n", folderID)
	fw, err := mw.CreateFormFile("upload_file", name)
	if err != nil {
		return err
	}
	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	_, err = io.Copy(fw, f)
	f.Close()
	if err != nil {
		return err
	}
	_ = mw.Close()

	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://up.woozooo.com/html5up.php", &mbuf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Referer", "https://pc.woozooo.com/mydisk.php")
	req.Header.Set("Origin", "https://pc.woozooo.com")
	req.Header.Set("User-Agent", uaChromeDesktop)
	resp, err := r.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return fmt.Errorf("蓝奏云登录已过期，请重新登录")
	}
	var out struct {
		ZT   int    `json:"zt"`
		Info string `json:"info"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
	if out.ZT != 1 {
		return fmt.Errorf("蓝奏云上传失败（zt=%d %s）", out.ZT, out.Info)
	}
	return nil
}

// =========================================================================
// 3. 123 云盘密码登录 + 迅雷/光鸭短信验证码登录
// =========================================================================

func (r *Resolver) loginPan123Password(ctx context.Context, username, password string) (string, string, error) {
	body, _ := json.Marshal(map[string]any{
		"passport": username,
		"password": password,
		"remember": true,
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://user.123pan.cn/api/user/sign_in", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("platform", "web")
	req.Header.Set("app-version", "132")
	req.Header.Set("loginuuid", randomHex32())
	req.Header.Set("Origin", "https://user.123pan.cn")
	req.Header.Set("Referer", "https://user.123pan.cn/")
	req.Header.Set("User-Agent", uaChromeDesktop)
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var res struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&res)
	if res.Code != 200 && res.Code != 0 {
		return "", "", fmt.Errorf("123 云盘登录失败：%s", res.Message)
	}
	if res.Data.Token == "" {
		return "", "", fmt.Errorf("123 云盘未返回登录 Token")
	}
	return res.Data.Token, username, nil
}

// SendSmsCode 发送短信登录验证码（支持迅雷云盘与光鸭网盘）。
func (r *Resolver) SendSmsCode(ctx context.Context, platform, phone string) (*SmsChallenge, error) {
	phone = strings.TrimSpace(phone)
	if len(phone) < 6 {
		return nil, fmt.Errorf("请输入正确的手机号")
	}
	switch platform {
	case "xunlei":
		devID := md5Hex(phone + "yunget-xunlei")
		body, _ := json.Marshal(map[string]any{
			"clientVersion":  "8.31.0.9726",
			"packageName":    "com.xunlei.downloadprovider",
			"deviceModel":    "YunGet",
			"deviceName":     "YunGet",
			"OSVersion":      "14",
			"devicesign":     XunleiDeviceSign(devID),
			"platformVersion": "10",
			"providerName":   "NONE",
			"protocolVersion": "301",
			"clientID":       "Xp6vsxz_7IYVw2BB",
			"appName":        "ANDROID-com.xunlei.downloadprovider",
			"isCompressed":   "0",
			"sdkVersion":     "231500",
			"creditkey":      "",
			"mobile":         phone,
			"register":       "0",
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://xluser-ssl.xunlei.com/xluser.core.login/v3/sendsms", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "android-ok-http-client/xl-acc-sdk/version-5.0.12.512000")
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var out struct {
			CreditKey string `json:"creditkey"`
			Token     string `json:"token"`
			ErrorDesc string `json:"errorDesc"`
			ErrorCode int    `json:"errorCode"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
		if out.ErrorCode != 0 && out.CreditKey == "" {
			return nil, fmt.Errorf("迅雷发送短信失败：%s", out.ErrorDesc)
		}
		msg := out.ErrorDesc
		if msg == "" {
			msg = "迅雷短信验证码已发送"
		}
		return &SmsChallenge{
			Platform:  "xunlei",
			Phone:     phone,
			DeviceID:  devID,
			CreditKey: out.CreditKey,
			SmsToken:  out.Token,
			Message:   msg,
		}, nil

	case "guangya":
		phone = normalizeGuangYaPhone(phone)
		devID := md5Hex(phone + "yunget-guangya")
		// Step 1: init captcha
		capBody, _ := json.Marshal(map[string]any{
			"client_id": "aMe-8VSlkrbQXpUR",
			"device_id": devID,
			"action":    "POST:/v1/auth/verification",
			"meta":      map[string]any{"phone_number": phone},
		})
		capReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://account.guangyapan.com/v1/shield/captcha/init", bytes.NewReader(capBody))
		capReq.Header.Set("Content-Type", "application/json")
		capReq.Header.Set("X-Client-Id", "aMe-8VSlkrbQXpUR")
		capReq.Header.Set("X-Device-Id", devID)
		capResp, err := r.Client.Do(capReq)
		if err != nil {
			return nil, err
		}
		var capOut struct {
			CaptchaToken string `json:"captcha_token"`
			URL          string `json:"url"`
		}
		_ = json.NewDecoder(io.LimitReader(capResp.Body, 1<<20)).Decode(&capOut)
		capResp.Body.Close()
		if capOut.URL != "" {
			return nil, fmt.Errorf("光鸭触发了网页人机验证，请改用内嵌网页登录或账号密码登录")
		}
		// Step 2: send verification code
		vBody, _ := json.Marshal(map[string]any{
			"client_id":    "aMe-8VSlkrbQXpUR",
			"phone_number": phone,
			"target":       "ANY",
		})
		vReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://account.guangyapan.com/v1/auth/verification", bytes.NewReader(vBody))
		vReq.Header.Set("Content-Type", "application/json")
		vReq.Header.Set("X-Client-Id", "aMe-8VSlkrbQXpUR")
		vReq.Header.Set("X-Device-Id", devID)
		vReq.Header.Set("X-Captcha-Token", capOut.CaptchaToken)
		vResp, err := r.Client.Do(vReq)
		if err != nil {
			return nil, err
		}
		defer vResp.Body.Close()
		var vOut struct {
			VerificationID string `json:"verification_id"`
			IsUser         bool   `json:"is_user"`
			ErrorDesc      string `json:"error_description"`
			Message        string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(vResp.Body, 1<<20)).Decode(&vOut)
		if vOut.VerificationID == "" {
			errMsg := vOut.ErrorDesc
			if errMsg == "" {
				errMsg = vOut.Message
			}
			return nil, fmt.Errorf("光鸭发送验证码失败：%s", errMsg)
		}
		return &SmsChallenge{
			Platform:       "guangya",
			Phone:          phone,
			DeviceID:       devID,
			VerificationID: vOut.VerificationID,
			IsUser:         vOut.IsUser,
			Message:        "光鸭短信验证码已发送",
		}, nil

	default:
		return nil, fmt.Errorf("%s 暂不支持短信验证码登录", platform)
	}
}

// LoginWithSms 使用短信验证码完成登录并返回加密存储凭据与显示昵称。
func (r *Resolver) LoginWithSms(ctx context.Context, ch *SmsChallenge, smsCode string) (string, string, error) {
	if ch == nil {
		return "", "", fmt.Errorf("请先发送短信验证码")
	}
	code := strings.TrimSpace(smsCode)
	if len(code) < 4 {
		return "", "", fmt.Errorf("请输入收到的短信验证码")
	}
	switch ch.Platform {
	case "xunlei":
		body, _ := json.Marshal(map[string]any{
			"clientVersion":   "8.31.0.9726",
			"packageName":     "com.xunlei.downloadprovider",
			"deviceModel":     "YunGet",
			"deviceName":      "YunGet",
			"OSVersion":       "14",
			"devicesign":      XunleiDeviceSign(ch.DeviceID),
			"platformVersion": "10",
			"providerName":    "NONE",
			"protocolVersion": "301",
			"clientID":        "Xp6vsxz_7IYVw2BB",
			"appName":         "ANDROID-com.xunlei.downloadprovider",
			"isCompressed":    "0",
			"sdkVersion":      "231500",
			"creditkey":       ch.CreditKey,
			"mobile":          ch.Phone,
			"smsCode":         code,
			"token":           ch.SmsToken,
			"register":        "0",
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://xluser-ssl.xunlei.com/xluser.core.login/v3/smslogin", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "android-ok-http-client/xl-acc-sdk/version-5.0.12.512000")
		resp, err := r.Client.Do(req)
		if err != nil {
			return "", "", err
		}
		defer resp.Body.Close()
		var loginOut struct {
			SessionID string `json:"sessionID"`
			NickName  string `json:"nickName"`
			ErrorDesc string `json:"errorDesc"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&loginOut)
		if loginOut.SessionID == "" {
			return "", "", fmt.Errorf("迅雷短信登录失败：%s", loginOut.ErrorDesc)
		}
		// Step 2: exchange sessionID for access_token
		capTok := r.initXunleiCaptcha(ctx, ch.DeviceID, "POST:/auth/signin/token")
		exBody, _ := json.Marshal(map[string]any{
			"client_id":     "Xp6vsxz_7IYVw2BB",
			"client_secret": "Xp6vsy4tN9toTVdMSpomVdXpRmES",
			"provider":      "access_end_point_token",
			"signin_token":  loginOut.SessionID,
		})
		exReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://xluser-ssl.xunlei.com/v1/auth/signin/token", bytes.NewReader(exBody))
		exReq.Header.Set("Content-Type", "application/json")
		exReq.Header.Set("X-Client-Id", "Xp6vsxz_7IYVw2BB")
		exReq.Header.Set("X-Device-Id", ch.DeviceID)
		if capTok != "" {
			exReq.Header.Set("X-Captcha-Token", capTok)
		}
		exResp, err := r.Client.Do(exReq)
		if err != nil {
			return "", "", err
		}
		defer exResp.Body.Close()
		var tokOut struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
		}
		_ = json.NewDecoder(io.LimitReader(exResp.Body, 1<<20)).Decode(&tokOut)
		if tokOut.AccessToken == "" {
			return "", "", fmt.Errorf("迅雷换取访问令牌失败")
		}
		nick := loginOut.NickName
		if nick == "" {
			nick = ch.Phone
		}
		credJSON, _ := json.Marshal(map[string]any{
			"access_token":  tokOut.AccessToken,
			"refresh_token": tokOut.RefreshToken,
			"device_id":     ch.DeviceID,
			"client_id":     xunleiAppClientID,
		})
		return string(credJSON), nick, nil

	case "guangya":
		// Verify code -> verification_token -> signin
		vBody, _ := json.Marshal(map[string]any{
			"client_id":         "aMe-8VSlkrbQXpUR",
			"verification_id":   ch.VerificationID,
			"verification_code": code,
		})
		vReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://account.guangyapan.com/v1/auth/verification/verify", bytes.NewReader(vBody))
		vReq.Header.Set("Content-Type", "application/json")
		vReq.Header.Set("X-Client-Id", "aMe-8VSlkrbQXpUR")
		vReq.Header.Set("X-Device-Id", ch.DeviceID)
		vResp, err := r.Client.Do(vReq)
		if err != nil {
			return "", "", err
		}
		var vOut struct {
			VerificationToken string `json:"verification_token"`
			ErrorDesc         string `json:"error_description"`
		}
		_ = json.NewDecoder(io.LimitReader(vResp.Body, 1<<20)).Decode(&vOut)
		vResp.Body.Close()
		if vOut.VerificationToken == "" {
			return "", "", fmt.Errorf("光鸭短信验证码错误或已过期：%s", vOut.ErrorDesc)
		}
		sBody, _ := json.Marshal(map[string]any{
			"client_id":          "aMe-8VSlkrbQXpUR",
			"username":           ch.Phone,
			"verification_code":  code,
			"verification_token": vOut.VerificationToken,
		})
		sReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://account.guangyapan.com/v1/auth/signin", bytes.NewReader(sBody))
		sReq.Header.Set("Content-Type", "application/json")
		sReq.Header.Set("X-Client-Id", "aMe-8VSlkrbQXpUR")
		sReq.Header.Set("X-Device-Id", ch.DeviceID)
		sResp, err := r.Client.Do(sReq)
		if err != nil {
			return "", "", err
		}
		defer sResp.Body.Close()
		var sOut struct {
			AccessToken string `json:"access_token"`
			ErrorDesc   string `json:"error_description"`
		}
		_ = json.NewDecoder(io.LimitReader(sResp.Body, 1<<20)).Decode(&sOut)
		if sOut.AccessToken == "" {
			return "", "", fmt.Errorf("光鸭短信登录失败：%s", sOut.ErrorDesc)
		}
		return sOut.AccessToken, ch.Phone, nil

	default:
		return "", "", fmt.Errorf("%s 暂不支持短信登录", ch.Platform)
	}
}
