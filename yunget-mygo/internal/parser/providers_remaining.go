package parser

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// QuotaInfo 网盘容量配额信息。
type QuotaInfo struct {
	UsedBytes  int64
	TotalBytes int64
}

// =========================================================================
// AES-ECB PKCS7 / AES-CBC PKCS7 公共原语（复刻 FeijipanApi / ILanzouApi / C139Api）
// =========================================================================

func pkcs7Pad(data []byte, blockSize int) []byte {
	padLen := blockSize - (len(data) % blockSize)
	out := make([]byte, len(data)+padLen)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = byte(padLen)
	}
	return out
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, fmt.Errorf("invalid padded length")
	}
	padLen := int(data[len(data)-1])
	if padLen <= 0 || padLen > blockSize || padLen > len(data) {
		return nil, fmt.Errorf("invalid padding")
	}
	for _, b := range data[len(data)-padLen:] {
		if int(b) != padLen {
			return nil, fmt.Errorf("invalid padding byte")
		}
	}
	return data[:len(data)-padLen], nil
}

func aesECBEncryptHex(plain string, key []byte) (string, error) {
	blk, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	padded := pkcs7Pad([]byte(plain), blk.BlockSize())
	out := make([]byte, len(padded))
	for i := 0; i < len(padded); i += blk.BlockSize() {
		blk.Encrypt(out[i:i+blk.BlockSize()], padded[i:i+blk.BlockSize()])
	}
	return hex.EncodeToString(out), nil
}

func aesECBDecryptHex(hexStr string, key []byte) (string, error) {
	raw, err := hex.DecodeString(strings.TrimSpace(hexStr))
	if err != nil {
		return "", err
	}
	blk, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	if len(raw) == 0 || len(raw)%blk.BlockSize() != 0 {
		return "", fmt.Errorf("invalid aes ecb block length")
	}
	out := make([]byte, len(raw))
	for i := 0; i < len(raw); i += blk.BlockSize() {
		blk.Decrypt(out[i:i+blk.BlockSize()], raw[i:i+blk.BlockSize()])
	}
	unpadded, err := pkcs7Unpad(out, blk.BlockSize())
	if err != nil {
		return "", err
	}
	return string(unpadded), nil
}

// =========================================================================
// 1. 115 网盘电脑端加密协议 Pan115Crypto（1:1 逐字节复刻 Pan115Crypto.kt）
// =========================================================================

var pan115KeyTable = [144]byte{
	0xf0, 0xe5, 0x69, 0xae, 0xbf, 0xdc, 0xbf, 0x8a,
	0x1a, 0x45, 0xe8, 0xbe, 0x7d, 0xa6, 0x73, 0xb8,
	0xde, 0x8f, 0xe7, 0xc4, 0x45, 0xda, 0x86, 0xc4,
	0x9b, 0x64, 0x8b, 0x14, 0x6a, 0xb4, 0xf1, 0xaa,
	0x38, 0x01, 0x35, 0x9e, 0x26, 0x69, 0x2c, 0x86,
	0x00, 0x6b, 0x4f, 0xa5, 0x36, 0x34, 0x62, 0xa6,
	0x2a, 0x96, 0x68, 0x18, 0xf2, 0x4a, 0xfd, 0xbd,
	0x6b, 0x97, 0x8f, 0x4d, 0x8f, 0x89, 0x13, 0xb7,
	0x6c, 0x8e, 0x93, 0xed, 0x0e, 0x0d, 0x48, 0x3e,
	0xd7, 0x2f, 0x88, 0xd8, 0xfe, 0xfe, 0x7e, 0x86,
	0x50, 0x95, 0x4f, 0xd1, 0xeb, 0x83, 0x26, 0x34,
	0xdb, 0x66, 0x7b, 0x9c, 0x7e, 0x9d, 0x7a, 0x81,
	0x32, 0xea, 0xb6, 0x33, 0xde, 0x3a, 0xa9, 0x59,
	0x34, 0x66, 0x3b, 0xaa, 0xba, 0x81, 0x60, 0x48,
	0xb9, 0xd5, 0x81, 0x9c, 0xf8, 0x6c, 0x84, 0x77,
	0xff, 0x54, 0x78, 0x26, 0x5f, 0xbe, 0xe8, 0x1e,
	0x36, 0x9f, 0x34, 0x80, 0x5c, 0x45, 0x2c, 0x9b,
	0x76, 0xd5, 0x1b, 0x8f, 0xcc, 0xc3, 0xb8, 0xf5,
}

var pan115LongKey = [12]byte{
	0x78, 0x06, 0xad, 0x4c, 0x33, 0x86, 0x5d, 0x18, 0x4c, 0x01, 0x3f, 0x46,
}

var (
	pan115Modulus, _ = new(big.Int).SetString(
		"8686980c0f5a24c4b9d43020cd2c22703ff3f450756529058b1cf88f09b86021"+
			"36477198a6e2683149659bd122c33592fdb5ad47944ad1ea4d36c6b172aad633"+
			"8c3bb6ac6227502d010993ac967d1aef00f0c8e038de2e4d3bc2ec368af2e9f1"+
			"0a6f1eda4f7262f136420c07c331b871bf139f74f3010e3c4fe57df3afb71683", 16)
	pan115Exponent = big.NewInt(0x10001)
)

func pan115DeriveKey(seed []byte, size int) []byte {
	out := make([]byte, size)
	for i := 0; i < size; i++ {
		left := pan115KeyTable[size*i]
		right := pan115KeyTable[size*(size-1-i)]
		out[i] = byte((int(seed[i%len(seed)])+int(left))&0xff) ^ right
	}
	return out
}

func pan115XorTransform(data, key []byte) {
	offset := len(data) % 4
	for i := 0; i < offset; i++ {
		data[i] ^= key[i%len(key)]
	}
	for i := offset; i < len(data); i++ {
		data[i] ^= key[(i-offset)%len(key)]
	}
}

func reverseBytes(b []byte) {
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
}

func bigIntFixed128(v *big.Int) []byte {
	raw := v.Bytes()
	out := make([]byte, 128)
	if len(raw) >= 128 {
		copy(out, raw[len(raw)-128:])
	} else {
		copy(out[128-len(raw):], raw)
	}
	return out
}

// Pan115Encode 115 电脑端下载请求加密。
func Pan115Encode(payload string, key []byte) (string, error) {
	if len(key) != 16 {
		return "", fmt.Errorf("115 key 必须为 16 字节")
	}
	body := []byte(payload)
	pan115XorTransform(body, pan115DeriveKey(key, 4))
	reverseBytes(body)
	pan115XorTransform(body, pan115LongKey[:])
	plain := make([]byte, 16+len(body))
	copy(plain[:16], key)
	copy(plain[16:], body)

	var buf bytes.Buffer
	for off := 0; off < len(plain); off += 117 {
		end := off + 117
		if end > len(plain) {
			end = len(plain)
		}
		chunk := plain[off:end]
		block := make([]byte, 128)
		block[0] = 0x00
		block[1] = 0x02
		sep := 128 - len(chunk) - 1
		// PKCS#1 v1.5 Type 2 非零随机填充
		for i := 2; i < sep; i++ {
			var b [1]byte
			for b[0] == 0 {
				_, _ = rand.Read(b[:])
			}
			block[i] = b[0]
		}
		block[sep] = 0x00
		copy(block[sep+1:], chunk)
		enc := new(big.Int).Exp(new(big.Int).SetBytes(block), pan115Exponent, pan115Modulus)
		buf.Write(bigIntFixed128(enc))
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// Pan115Decode 115 电脑端下载响应解密。
func Pan115Decode(b64 string, key []byte) (string, error) {
	if len(key) != 16 {
		return "", fmt.Errorf("115 key 必须为 16 字节")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	for off := 0; off < len(raw); off += 128 {
		end := off + 128
		if end > len(raw) {
			end = len(raw)
		}
		dec := new(big.Int).Exp(new(big.Int).SetBytes(raw[off:end]), pan115Exponent, pan115Modulus)
		plain := bigIntFixed128(dec)
		start := -1
		for i := 2; i < len(plain); i++ {
			if plain[i] == 0x00 {
				start = i + 1
				break
			}
		}
		if start < 1 || start >= len(plain) {
			return "", fmt.Errorf("115 RSA 响应缺少分隔符")
		}
		out.Write(plain[start:])
	}
	decrypted := out.Bytes()
	if len(decrypted) <= 16 {
		return "", fmt.Errorf("115 下载响应长度异常")
	}
	salt := decrypted[:16]
	body := append([]byte(nil), decrypted[16:]...)
	pan115XorTransform(body, pan115DeriveKey(salt, 12))
	reverseBytes(body)
	pan115XorTransform(body, pan115DeriveKey(key, 4))
	return string(body), nil
}

func (r *Resolver) resolvePan115Share(ctx context.Context, parsed *ParsedLink, cookie string) ([]ResolvedItem, string, error) {
	u := fmt.Sprintf("https://webapi.115.com/share/snap?share_code=%s&receive_code=%s&offset=0&limit=100&asc=0&cid=0&format=json",
		url.QueryEscape(parsed.ShareID), url.QueryEscape(parsed.Password))
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("User-Agent", uaChromeDesktop)
	req.Header.Set("Referer", "https://115cdn.com/s/"+parsed.ShareID)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	var res struct {
		State bool   `json:"state"`
		Error string `json:"error"`
		Data  struct {
			UserInfo struct {
				UserID json.Number `json:"user_id"`
			} `json:"userinfo"`
			ShareInfo struct {
				Title string `json:"share_title"`
			} `json:"shareinfo"`
			List []struct {
				FID  json.Number `json:"fid"`
				CID  json.Number `json:"cid"`
				Name string      `json:"n"`
				Size int64       `json:"s"`
				PC   string      `json:"pc"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, "", err
	}
	if !res.State {
		return nil, "", fmt.Errorf("115 分享解析失败：%s", res.Error)
	}
	items := make([]ResolvedItem, 0, len(res.Data.List))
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
			Platform:   "pan115",
			FIDToken:   f.PC,
			ShareID:    parsed.ShareID,
			ShareToken: parsed.Password,
			UserID:     res.Data.UserInfo.UserID.String(),
		})
	}
	return items, fmt.Sprintf("115 网盘「%s」解析成功，共 %d 项", res.Data.ShareInfo.Title, len(items)), nil
}

func (r *Resolver) getPan115AppDownloadURL(ctx context.Context, pickCode, cookie string) (string, string, error) {
	key := make([]byte, 16)
	_, _ = rand.Read(key)
	payload, _ := json.Marshal(map[string]string{"pickcode": pickCode})
	encData, err := Pan115Encode(string(payload), key)
	if err != nil {
		return "", "", err
	}
	form := url.Values{}
	form.Set("data", encData)
	u := fmt.Sprintf("https://proapi.115.com/app/chrome/downurl?t=%d", time.Now().Unix())
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Referer", "https://115.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 115Browser/36.0.1")
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var cdnCookies []string
	for _, sc := range resp.Header.Values("Set-Cookie") {
		if pair := strings.TrimSpace(strings.Split(sc, ";")[0]); pair != "" {
			cdnCookies = append(cdnCookies, pair)
		}
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	var res struct {
		State bool   `json:"state"`
		Msg   string `json:"msg"`
		Data  string `json:"data"`
	}
	if err := json.Unmarshal(body, &res); err != nil || !res.State || res.Data == "" {
		return "", "", fmt.Errorf("115 电脑端取链失败：%s", res.Msg)
	}
	plain, err := Pan115Decode(res.Data, key)
	if err != nil {
		return "", "", err
	}
	var decoded map[string]struct {
		URL struct {
			URL string `json:"url"`
		} `json:"url"`
	}
	if err := json.Unmarshal([]byte(plain), &decoded); err != nil {
		return "", "", err
	}
	for _, v := range decoded {
		if v.URL.URL != "" {
			return v.URL.URL, strings.Join(cdnCookies, "; "), nil
		}
	}
	return "", "", fmt.Errorf("115 未返回下载地址")
}

// =========================================================================
// 2. 139 移动云盘（1:1 复刻 C139Api.kt：mcloud-sign + AES-CBC + GZIP）
// =========================================================================

var c139ShareAESKey = []byte("PVGDwmcvfs1uV3d1")

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func encodeURIComponent(s string) string {
	esc := url.QueryEscape(s)
	repl := strings.NewReplacer("+", "%20", "%21", "!", "%27", "'", "%28", "(", "%29", ")", "%2A", "*")
	return repl.Replace(esc)
}

// C139CalSign 计算 139 云盘 mcloud-sign 签名。
func C139CalSign(bodyJSON, ts, randStr string) string {
	enc := []byte(encodeURIComponent(bodyJSON))
	sort.Slice(enc, func(i, j int) bool { return enc[i] < enc[j] })
	b64 := base64.StdEncoding.EncodeToString(enc)
	return strings.ToUpper(md5Hex(md5Hex(b64) + md5Hex(ts+":"+randStr)))
}

func c139SignHeader(bodyJSON string) string {
	ts := time.Now().Format("2006-01-02 15:04:05")
	const pool = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	for i := range buf {
		buf[i] = pool[int(buf[i])%len(pool)]
	}
	randStr := string(buf)
	return fmt.Sprintf("%s,%s,%s", ts, randStr, C139CalSign(bodyJSON, ts, randStr))
}

func C139EncryptBody(plaintext string, key []byte) (string, error) {
	blk, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	iv := make([]byte, 16)
	_, _ = rand.Read(iv)
	padded := pkcs7Pad([]byte(plaintext), 16)
	ct := make([]byte, len(padded))
	cipher.NewCBCEncrypter(blk, iv).CryptBlocks(ct, padded)
	return base64.StdEncoding.EncodeToString(append(iv, ct...)), nil
}

func C139DecryptBody(b64 string, key []byte) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return "", err
	}
	if len(raw) < 32 || (len(raw)-16)%16 != 0 {
		return "", fmt.Errorf("139 响应密文长度异常")
	}
	blk, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	plain := make([]byte, len(raw)-16)
	cipher.NewCBCDecrypter(blk, raw[:16]).CryptBlocks(plain, raw[16:])
	unpadded, err := pkcs7Unpad(plain, 16)
	if err != nil {
		return "", err
	}
	if len(unpadded) > 2 && unpadded[0] == 0x1f && unpadded[1] == 0x8b {
		gr, err := gzip.NewReader(bytes.NewReader(unpadded))
		if err == nil {
			defer gr.Close()
			if dec, err := io.ReadAll(gr); err == nil {
				unpadded = dec
			}
		}
	}
	return string(unpadded), nil
}

func (r *Resolver) getC139OutLinkGeneral(ctx context.Context, linkID string) (title, passwd string) {
	payload, _ := json.Marshal(map[string]any{
		"getOutLinkGeneralReq": map[string]any{
			"linkID":   linkID,
			"isPasswd": 1,
			"account":  "",
		},
	})
	enc, err := C139EncryptBody(string(payload), c139ShareAESKey)
	if err != nil {
		return "", ""
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://share-kd-njs.yun.139.com/yun-share/richlifeApp/devapp/IOutLink/getOutLinkGeneral",
		strings.NewReader(enc))
	req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	req.Header.Set("User-Agent", uaMobileAndroid)
	req.Header.Set("Origin", "https://yun.139.com")
	req.Header.Set("Referer", "https://yun.139.com/")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("hcy-cool-flag", "1")
	req.Header.Set("x-deviceinfo", "||3|12.27.0|||||chrome 150.0.0.0|360X444|zh-cn|||")
	req.Header.Set("x-huawei-channelsrc", "10245500")
	req.Header.Set("x-mm-source", "0002")
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", ""
	}
	defer resp.Body.Close()
	rawBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	decText := string(rawBody)
	if !strings.HasPrefix(strings.TrimSpace(decText), "{") {
		if dec, err := C139DecryptBody(decText, c139ShareAESKey); err == nil {
			decText = dec
		}
	}
	var res struct {
		ResultCode string `json:"resultCode"`
		Success    *bool  `json:"success"`
		Data       struct {
			GetOutLinkGeneralResp struct {
				OutLinkGeneral []struct {
					LkName string `json:"lkName"`
					Passwd string `json:"passwd"`
				} `json:"outLinkGeneral"`
			} `json:"getOutLinkGeneralResp"`
		} `json:"data"`
	}
	if json.Unmarshal([]byte(decText), &res) != nil {
		return "", ""
	}
	if res.ResultCode != "" && res.ResultCode != "0" {
		return "", ""
	}
	if res.Success != nil && !*res.Success {
		return "", ""
	}
	arr := res.Data.GetOutLinkGeneralResp.OutLinkGeneral
	if len(arr) == 0 {
		return "", ""
	}
	return strings.TrimSpace(arr[0].LkName), strings.TrimSpace(arr[0].Passwd)
}

func (r *Resolver) resolveC139Share(ctx context.Context, parsed *ParsedLink) ([]ResolvedItem, string, error) {
	passwd := strings.TrimSpace(parsed.Password)
	title := ""
	if passwd == "" {
		var leaked string
		title, leaked = r.getC139OutLinkGeneral(ctx, parsed.ShareID)
		if leaked != "" {
			passwd = leaked
		}
	}
	var items []ResolvedItem
	begin := 1
	for page := 0; page < 20; page++ {
		payload, _ := json.Marshal(map[string]any{
			"getOutLinkInfoReq": map[string]any{
				"account": "",
				"linkID":  parsed.ShareID,
				"passwd":  passwd,
				"caSrt":   1,
				"coSrt":   1,
				"srtDr":   0,
				"bNum":    begin,
				"pCaID":   "root",
				"eNum":    begin + 199,
			},
		})
		enc, err := C139EncryptBody(string(payload), c139ShareAESKey)
		if err != nil {
			return nil, "", err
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
			return nil, "", err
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
			return nil, "", err
		}
		if res.ResultCode != "" && res.ResultCode != "0" {
			return nil, "", fmt.Errorf("139 云盘分享解析失败（%s）：%s", res.ResultCode, res.Desc)
		}
		for _, ca := range res.Data.CaLst {
			items = append(items, ResolvedItem{
				ID:         ca.CaID,
				Name:       ca.CaName,
				IsDir:      true,
				Platform:   "c139",
				ShareID:    parsed.ShareID,
				ShareToken: passwd,
			})
		}
		for _, co := range res.Data.CoLst {
			items = append(items, ResolvedItem{
				ID:         co.CoID,
				Name:       co.CoName,
				Size:       co.CoSize,
				IsDir:      co.CoType == 2,
				Platform:   "c139",
				ShareID:    parsed.ShareID,
				ShareToken: passwd,
			})
		}
		if len(res.Data.CoLst) < 200 {
			break
		}
		begin += 200
	}
	if title != "" {
		return items, fmt.Sprintf("移动 139 云盘「%s」解析成功，共 %d 项", title, len(items)), nil
	}
	return items, fmt.Sprintf("移动 139 云盘分享解析成功，共 %d 项", len(items)), nil
}

func (r *Resolver) resolveC139ShareDownload(ctx context.Context, cookie string, item ResolvedItem) (string, map[string]string, error) {
	auth := ""
	if strings.TrimSpace(cookie) != "" {
		a := extractC139Authorization(cookie)
		if strings.HasPrefix(a, "Basic ") {
			auth = a
		}
	}
	account := extractC139Account(cookie, auth)
	plainBytes, _ := json.Marshal(map[string]any{
		"dlFromOutLinkReqV3": map[string]any{
			"account": account,
			"linkID":  item.ShareID,
			"coIDLst": map[string]any{
				"item": []string{item.ID},
			},
			"commonAccountInfo": map[string]any{
				"account":     account,
				"accountType": 1,
			},
		},
	})
	plain := string(plainBytes)
	enc, err := C139EncryptBody(plain, c139ShareAESKey)
	if err != nil {
		return "", nil, err
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://share-kd-njs.yun.139.com/yun-share/richlifeApp/devapp/IOutLink/dlFromOutLinkV3",
		strings.NewReader(enc))
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	req.Header.Set("hcy-cool-flag", "1")
	req.Header.Set("x-deviceinfo", "||3|12.27.0|||||chrome 150.0.0.0|360X444|zh-cn|||")
	req.Header.Set("x-huawei-channelsrc", "10245500")
	req.Header.Set("x-mm-source", "0002")
	req.Header.Set("mcloud-sign", c139SignHeader(plain))
	req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	req.Header.Set("User-Agent", uaMobileAndroid)
	req.Header.Set("Origin", "https://yun.139.com")
	req.Header.Set("Referer", "https://yun.139.com/")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	rawBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	decText := string(rawBody)
	if !strings.HasPrefix(strings.TrimSpace(decText), "{") {
		if dec, err := C139DecryptBody(decText, c139ShareAESKey); err == nil {
			decText = dec
		}
	}
	var res struct {
		ResultCode string `json:"resultCode"`
		Desc       string `json:"desc"`
		Success    *bool  `json:"success"`
		Data       struct {
			RedrURL string `json:"redrUrl"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(decText), &res); err != nil {
		return "", nil, fmt.Errorf("139 云盘分享取链响应解析失败")
	}
	if res.ResultCode != "" && res.ResultCode != "0" {
		return "", nil, fmt.Errorf("139 云盘分享取链失败（%s）：%s", res.ResultCode, res.Desc)
	}
	if res.Success != nil && !*res.Success {
		return "", nil, fmt.Errorf("139 云盘分享取链失败：%s", res.Desc)
	}
	if strings.TrimSpace(res.Data.RedrURL) == "" {
		return "", nil, fmt.Errorf("139 云盘分享未返回有效直链")
	}
	return res.Data.RedrURL, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://yun.139.com/"}, nil
}

// =========================================================================
// 3. 迅雷云盘（1:1 复刻 XunleiApi.kt：10 盐 captcha_sign + 分享/个人盘）
// =========================================================================

var xunleiCaptchaSalts = []string{
	"9uJNVj/wLmdwKrJaVj/omlQ",
	"Oz64Lp0GigmChHMf/6TNfxx7O9PyopcczMsnf",
	"Eb+L7Ce+Ej48u",
	"jKY0",
	"ASr0zCl6v8W4aidjPK5KHd1Lq3t+vBFf41dqv5+fnOd",
	"wQlozdg6r1qxh0eRmt3QgNXOvSZO6q/GXK",
	"gmirk+ciAvIgA/cxUUCema47jr/YToixTT+Q6O",
	"5IiCoM9B1/788ntB",
	"P07JH0h6qoM6TSUAK2aL9T5s2QBVeY9JWvalf",
	"+oK0AN",
}

// XunleiCaptchaSign 计算迅雷 10 盐 MD5 验证码签名（1:1 复刻 XunleiApi.buildCaptchaSign）。
func XunleiCaptchaSign(deviceID, tsMs string) string {
	h := "Xp6vsxz_7IYVw2BB" + "8.31.0.9726" + "com.xunlei.downloadprovider" + deviceID + tsMs
	for _, salt := range xunleiCaptchaSalts {
		h = md5Hex(h + salt)
	}
	return "1." + h
}

func (r *Resolver) initXunleiCaptcha(ctx context.Context, deviceID, action string) string {
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	payload, _ := json.Marshal(map[string]any{
		"action":        action,
		"captcha_token": "",
		"client_id":     "Xp6vsxz_7IYVw2BB",
		"device_id":     deviceID,
		"meta": map[string]any{
			"client_version": "8.31.0.9726",
			"package_name":   "com.xunlei.downloadprovider",
			"timestamp":      ts,
			"captcha_sign":   XunleiCaptchaSign(deviceID, ts),
		},
		"redirect_uri": "xlaccsdk01://xunlei.com/callback?state=harbor",
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://xluser-ssl.xunlei.com/v1/shield/captcha/init", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client-Id", "Xp6vsxz_7IYVw2BB")
	req.Header.Set("X-Device-Id", deviceID)
	resp, err := r.Client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var res struct {
		CaptchaToken string `json:"captcha_token"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&res)
	return res.CaptchaToken
}

func (r *Resolver) resolveXunleiShare(ctx context.Context, parsed *ParsedLink, token string) ([]ResolvedItem, string, error) {
	devID := "78a70629a2b17d0b4302317ffa94807a"
	capTok := r.initXunleiCaptcha(ctx, devID, "GET:/drive/v1/share")
	u := fmt.Sprintf("https://api-pan.xunlei.com/drive/v1/share?share_id=%s&pass_code=%s&limit=100&page_token=&thumbnail_size=SIZE_SMALL",
		url.QueryEscape(parsed.ShareID), url.QueryEscape(parsed.Password))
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
		return nil, "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	var res struct {
		Title         string `json:"title"`
		ShareStatus   string `json:"share_status"`
		PassCodeToken string `json:"pass_code_token"`
		Files         []struct {
			ID   string      `json:"id"`
			Name string      `json:"name"`
			Size json.Number `json:"size"`
			Kind string      `json:"kind"`
		} `json:"files"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, "", err
	}
	switch res.ShareStatus {
	case "PASS_CODE_EMPTY", "PASS_CODE_NEED":
		return nil, "", fmt.Errorf("迅雷分享需要提取码，请在提取码框中填写后重试")
	case "PASS_CODE_ERROR":
		return nil, "", fmt.Errorf("迅雷分享提取码错误")
	}
	items := make([]ResolvedItem, 0, len(res.Files))
	for _, f := range res.Files {
		sz, _ := f.Size.Int64()
		items = append(items, ResolvedItem{
			ID:         f.ID,
			Name:       f.Name,
			Size:       sz,
			IsDir:      f.Kind == "drive#folder",
			Platform:   "xunlei",
			ShareID:    parsed.ShareID,
			ShareToken: res.PassCodeToken,
		})
	}
	return items, fmt.Sprintf("迅雷云盘「%s」解析成功，共 %d 项", res.Title, len(items)), nil
}

// =========================================================================
// 4. 光鸭云盘（1:1 复刻 GuangYaApi.kt）
// =========================================================================

func (r *Resolver) resolveGuangYaShare(ctx context.Context, parsed *ParsedLink) ([]ResolvedItem, string, error) {
	postGY := func(endpoint string, body map[string]any) (map[string]any, error) {
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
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
		return out, nil
	}
	tokResp, err := postGY("https://api.guangyapan.com/userres/v1/get_share_access_token", map[string]any{
		"shareId": parsed.ShareID,
		"code":    parsed.Password,
	})
	if err != nil {
		return nil, "", err
	}
	data, _ := tokResp["data"].(map[string]any)
	accessTok, _ := data["accessToken"].(string)
	if accessTok == "" {
		accessTok, _ = data["access_token"].(string)
	}
	if accessTok == "" {
		return nil, "", fmt.Errorf("光鸭分享验证失败（请检查链接或提取码）")
	}
	listResp, err := postGY("https://api.guangyapan.com/userres/v1/get_share_page_files_list", map[string]any{
		"parentId":    "",
		"pageSize":    100,
		"orderBy":     0,
		"sortType":    0,
		"accessToken": accessTok,
	})
	if err != nil {
		return nil, "", err
	}
	ldata, _ := listResp["data"].(map[string]any)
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
			ShareID:    parsed.ShareID,
			ShareToken: accessTok,
		})
	}
	return items, fmt.Sprintf("光鸭云盘分享解析成功，共 %d 项", len(items)), nil
}

// =========================================================================
// 5. 小飞机网盘（1:1 复刻 FeijipanApi.kt：AES-128-ECB）
// =========================================================================

var feijipanAESKey = []byte("dingHao-disk-app")

func FeijipanEncrypt(s string) (string, error) {
	return aesECBEncryptHex(s, feijipanAESKey)
}

func FeijipanDecrypt(hexStr string) (string, error) {
	return aesECBDecryptHex(hexStr, feijipanAESKey)
}

func (r *Resolver) feijipanURL(path, uuid string, extra map[string]string, token string, ts int64) string {
	encTS, _ := FeijipanEncrypt(strconv.FormatInt(ts, 10))
	params := []struct{ k, v string }{
		{"uuid", uuid},
		{"devType", "6"},
		{"devCode", uuid},
		{"devModel", "chrome"},
		{"devVersion", "131"},
		{"appVersion", ""},
		{"timestamp", encTS},
	}
	if token != "" {
		params = append(params, struct{ k, v string }{"appToken", token})
	}
	if path != "/ws/file/redirect" {
		params = append(params, struct{ k, v string }{"extra", "2"})
	}
	for k, v := range extra {
		params = append(params, struct{ k, v string }{k, v})
	}
	parts := make([]string, 0, len(params))
	for _, p := range params {
		ev := url.QueryEscape(p.v)
		if p.k == "appToken" {
			ev = strings.ReplaceAll(ev, "%3A", ":")
		}
		parts = append(parts, p.k+"="+ev)
	}
	return "https://api.feijipan.com" + path + "?" + strings.Join(parts, "&")
}

func (r *Resolver) resolveFeijipanShare(ctx context.Context, parsed *ParsedLink) ([]ResolvedItem, string, error) {
	now := time.Now().UnixMilli()
	uuidURL := r.feijipanURL("/ws/getUuid", "", nil, "", now)
	reqU, _ := http.NewRequestWithContext(ctx, http.MethodGet, uuidURL, nil)
	reqU.Header.Set("User-Agent", uaChromeDesktop)
	reqU.Header.Set("Referer", "https://www.feijipan.com/")
	respU, err := r.Client.Do(reqU)
	if err != nil {
		return nil, "", err
	}
	defer respU.Body.Close()
	var uRes struct {
		UUID string `json:"uuid"`
	}
	_ = json.NewDecoder(io.LimitReader(respU.Body, 1<<20)).Decode(&uRes)
	if uRes.UUID == "" {
		return nil, "", fmt.Errorf("小飞机网盘获取设备标识失败")
	}
	listURL := r.feijipanURL("/ws/recommend/list", uRes.UUID, map[string]string{
		"shareId": parsed.ShareID,
		"code":    parsed.Password,
		"offset":  "1",
		"limit":   "60",
		"type":    "0",
	}, "", time.Now().UnixMilli())
	reqL, _ := http.NewRequestWithContext(ctx, http.MethodPost, listURL, strings.NewReader("{}"))
	reqL.Header.Set("Content-Type", "application/json")
	reqL.Header.Set("User-Agent", uaChromeDesktop)
	reqL.Header.Set("Origin", "https://www.feijipan.com")
	reqL.Header.Set("Referer", "https://www.feijipan.com/")
	respL, err := r.Client.Do(reqL)
	if err != nil {
		return nil, "", err
	}
	defer respL.Body.Close()
	var lRes struct {
		Code   int `json:"code"`
		Status int `json:"status"`
		List   []struct {
			FileType   int         `json:"fileType"`
			FileID     json.Number `json:"fileId"`
			FolderID   json.Number `json:"folderId"`
			FileName   string      `json:"fileName"`
			FolderName string      `json:"folderName"`
			FileSize   json.Number `json:"fileSize"`
			FileList   []struct {
				FileType   int         `json:"fileType"`
				FileID     json.Number `json:"fileId"`
				FolderID   json.Number `json:"folderId"`
				FileName   string      `json:"fileName"`
				FolderName string      `json:"folderName"`
				FileSize   json.Number `json:"fileSize"`
			} `json:"fileList"`
		} `json:"list"`
	}
	if err := json.NewDecoder(io.LimitReader(respL.Body, 2<<20)).Decode(&lRes); err != nil {
		return nil, "", err
	}
	if lRes.Status == 1 || lRes.Status == 2 {
		return nil, "", fmt.Errorf("小飞机分享需要正确的提取码")
	}
	if lRes.Code != 200 {
		return nil, "", fmt.Errorf("小飞机分享解析失败（code=%d）", lRes.Code)
	}
	items := make([]ResolvedItem, 0, len(lRes.List))
	appendFP := func(fileType int, fidNum, dirNum json.Number, fileName, folderName string, sizeNum json.Number) {
		isDir := fileType == 2
		id := "f:" + fidNum.String()
		name := fileName
		var sz int64
		if isDir {
			id = "d:" + dirNum.String()
			name = folderName
		} else if kb, err := strconv.ParseFloat(sizeNum.String(), 64); err == nil {
			sz = int64(kb * 1024)
		}
		if name == "" {
			return
		}
		items = append(items, ResolvedItem{
			ID:         id,
			Name:       name,
			Size:       sz,
			IsDir:      isDir,
			Platform:   "feijipan",
			ShareID:    parsed.ShareID,
			ShareToken: uRes.UUID + "|" + parsed.Password,
		})
	}
	for _, row := range lRes.List {
		if len(row.FileList) > 0 {
			for _, sub := range row.FileList {
				appendFP(sub.FileType, sub.FileID, sub.FolderID, sub.FileName, sub.FolderName, sub.FileSize)
			}
		} else {
			appendFP(row.FileType, row.FileID, row.FolderID, row.FileName, row.FolderName, row.FileSize)
		}
	}
	return items, fmt.Sprintf("小飞机网盘解析成功，共 %d 项", len(items)), nil
}

// =========================================================================
// 6. 蓝奏优享版（1:1 复刻 ILanzouApi.kt：AES-128-ECB）
// =========================================================================

var ilanzouAESKey = []byte("lanZouY-disk-app")

func ILanzouEncrypt(s string) (string, error) {
	return aesECBEncryptHex(s, ilanzouAESKey)
}

func (r *Resolver) resolveILanzouShare(ctx context.Context, parsed *ParsedLink) ([]ResolvedItem, string, error) {
	uuid := md5Hex(strconv.FormatInt(time.Now().UnixNano(), 10))[:16]
	ts, _ := ILanzouEncrypt(strconv.FormatInt(time.Now().UnixMilli(), 10))
	u := fmt.Sprintf("https://apix.ilanzou.com/unproved/share/list?uuid=%s&devType=6&devCode=%s&devModel=Chrome&devVersion=125&appVersion=&timestamp=%s&extra=2&shareId=%s&offset=1&limit=60",
		uuid, uuid, url.QueryEscape(ts), url.QueryEscape(parsed.ShareID))
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("User-Agent", uaChromeDesktop)
	req.Header.Set("Referer", "https://www.ilanzou.com/s/"+parsed.ShareID)
	req.Header.Set("Origin", "https://www.ilanzou.com")
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, "", err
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
		return nil, "", err
	}
	if res.Code != 200 {
		return nil, "", fmt.Errorf("蓝奏优享解析失败（%d）：%s", res.Code, res.Msg)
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
			ShareID:    parsed.ShareID,
			ShareToken: uuid,
		})
	}
	return items, fmt.Sprintf("蓝奏优享分享解析成功，共 %d 项", len(items)), nil
}

// =========================================================================
// 7. 蓝奏云经典版（1:1 复刻 LanzouApi.kt：单文件 + 文件夹分页）
// =========================================================================

var (
	reLanzouTitle    = regexp.MustCompile(`(?is)<title>([^<]+)</title>`)
	reLanzouAjax     = regexp.MustCompile(`(?i)['"]?url['"]?\s*:\s*['"]([^'"]*ajaxm\.php[^'"]*)['"]`)
	reLanzouSign     = regexp.MustCompile(`(?i)['"]?sign['"]?\s*:\s*['"]([^'"]+)['"]`)
	reLanzouArg1     = regexp.MustCompile(`\barg1\s*=\s*'([0-9A-Fa-f]{40})'`)
	reLanzouHost     = regexp.MustCompile(`(?i)^(?:[a-z0-9-]+\.)*(?:lanzou[a-z0-9-]*|lan[zs]o[ux]|lanzn|woozooo)\.(?:com|net|org|cn)$`)
	reLanzouSubDir   = regexp.MustCompile(`(?is)(?:folderlink|mbxfolder|pc-folderlink)[^>]*>[\s\S]{0,400}?<a[^>]+href=["']/([^"'#?]+)["'][^>]*>([\s\S]{1,400}?)</a>`)
	reLanzouTagStrip = regexp.MustCompile(`<[^>]+>`)
	reLanzouFolderNameDiv = regexp.MustCompile(`(?is)class=["'][^"']*foldername[^"']*["'][^>]*>([\s\S]*?)</`)
	reLanzouFileMorePath  = regexp.MustCompile(`(?i)(/filemoreajax\.php(?:\?file=\d+\b)?)`)
	reLanzouSizeText = regexp.MustCompile(`(?i)([\d.]+)\s*([KMGT]?)`)
	reLanzouShareID  = regexp.MustCompile(`(?i)(?:[a-z0-9-]+\.)*(?:lanzou[a-z0-9-]*|lan[zs]o[ux]|lanzn)\.(?:com|net|org|cn)/([A-Za-z0-9_-]+)`)
)

type lanzouCookieJar map[string]map[string]string

func (j lanzouCookieJar) set(host, k, v string) {
	host = strings.ToLower(strings.TrimSpace(host))
	k = strings.TrimSpace(k)
	v = strings.TrimSpace(v)
	if host == "" || k == "" || v == "" {
		return
	}
	if j[host] == nil {
		j[host] = map[string]string{}
	}
	j[host][k] = v
}

func (j lanzouCookieJar) capture(host string, headers []string) {
	for _, h := range headers {
		pair := strings.TrimSpace(strings.Split(h, ";")[0])
		if eq := strings.IndexByte(pair, '='); eq > 0 {
			j.set(host, pair[:eq], pair[eq+1:])
		}
	}
}

func (j lanzouCookieJar) header(host string, extra ...string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	m := map[string]string{}
	var order []string
	add := func(k, v string) {
		if k == "" || v == "" {
			return
		}
		if _, ok := m[k]; !ok {
			order = append(order, k)
		}
		m[k] = v
	}
	for k, v := range j[host] {
		add(k, v)
	}
	for _, ex := range extra {
		for _, part := range strings.Split(ex, ";") {
			if eq := strings.IndexByte(part, '='); eq > 0 {
				add(strings.TrimSpace(part[:eq]), strings.TrimSpace(part[eq+1:]))
			}
		}
	}
	parts := make([]string, 0, len(order))
	for _, k := range order {
		parts = append(parts, k+"="+m[k])
	}
	return strings.Join(parts, "; ")
}

// LanzouAcwScV2 计算蓝奏云滑动人机校验 Cookie acw_sc__v2。
func LanzouAcwScV2(arg1 string) string {
	pos := []int{
		15, 35, 29, 24, 33, 16, 1, 38, 10, 9, 19, 31, 40, 27, 22, 23, 25, 13, 6, 11,
		39, 18, 20, 8, 14, 21, 32, 26, 2, 30, 7, 4, 17, 5, 3, 28, 34, 37, 12, 36,
	}
	const mask = "3000176000856006061501533003690027800375"
	q := make([]byte, len(pos))
	for x := 0; x < len(arg1) && x < len(pos); x++ {
		for z, p := range pos {
			if p == x+1 {
				q[z] = arg1[x]
			}
		}
	}
	u := string(q)
	var b strings.Builder
	for i := 0; i+2 <= len(u) && i+2 <= len(mask); i += 2 {
		av, err1 := strconv.ParseInt(u[i:i+2], 16, 32)
		bv, err2 := strconv.ParseInt(mask[i:i+2], 16, 32)
		if err1 != nil || err2 != nil {
			continue
		}
		fmt.Fprintf(&b, "%02x", av^bv)
	}
	return b.String()
}

func lanzouChallengeCookie(html string) string {
	m := reLanzouArg1.FindStringSubmatch(html)
	if len(m) < 2 {
		return ""
	}
	return LanzouAcwScV2(m[1])
}

func isLanzouLockedPage(html string) bool {
	return strings.Contains(html, "请输入密码") ||
		strings.Contains(html, `id="pwbox"`) ||
		strings.Contains(html, "input_password") ||
		strings.Contains(html, "密码不正确")
}

func isLanzouSharePageURL(raw string) bool {
	return reLanzouShareID.MatchString(raw) && !strings.Contains(raw, "/file/")
}

func lanzouAbsolutize(baseURL, target string) string {
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
		return target
	}
	bu, err := url.Parse(baseURL)
	if err != nil {
		return target
	}
	if strings.HasPrefix(target, "//") {
		return bu.Scheme + ":" + target
	}
	ru, err := url.Parse(target)
	if err != nil {
		return target
	}
	return bu.ResolveReference(ru).String()
}

func parseLanzouDisplaySize(text string) int64 {
	m := reLanzouSizeText.FindStringSubmatch(strings.TrimSpace(text))
	if len(m) < 2 {
		return 0
	}
	val, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0
	}
	factor := float64(1)
	switch strings.ToUpper(m[2]) {
	case "K":
		factor = 1024
	case "M":
		factor = 1024 * 1024
	case "G":
		factor = 1024 * 1024 * 1024
	case "T":
		factor = 1024 * 1024 * 1024 * 1024
	}
	return int64(val * factor)
}

func stripLanzouNotes(html string) string {
	reHTMLComment := regexp.MustCompile(`(?s)<!--.*?-->`)
	reBlockComment := regexp.MustCompile(`(?s)/\*.*?\*/`)
	s := reHTMLComment.ReplaceAllString(html, "\n")
	s = reBlockComment.ReplaceAllString(s, "\n")
	var out strings.Builder
	out.Grow(len(s))
	var quote byte
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			out.WriteByte(c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == quote || c == '\n' {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			out.WriteByte(c)
			continue
		}
		if c == '/' && i+1 < len(s) && s[i+1] == '/' {
			for i < len(s) && s[i] != '\n' {
				i++
			}
			if i < len(s) {
				out.WriteByte('\n')
			}
			continue
		}
		out.WriteByte(c)
	}
	return out.String()
}

func lanzouJSVarValue(html, name string) string {
	re := regexp.MustCompile(`(?:(?:var|let|const)\s+)?` + regexp.QuoteMeta(name) + `\s*=\s*(?:'([^']*)'|"([^"]*)"|([^;\s]+))\s*;?`)
	matches := re.FindAllStringSubmatch(html, -1)
	for i := len(matches) - 1; i >= 0; i-- {
		for j := 1; j <= 3; j++ {
			if matches[i][j] != "" {
				return matches[i][j]
			}
		}
	}
	return ""
}

func lanzouJSParam(html, key string) string {
	re := regexp.MustCompile(`['"]` + regexp.QuoteMeta(key) + `['"]\s*:\s*(?:'([^']*)'|"([^"]*)"|([^,}\s]+))`)
	matches := re.FindAllStringSubmatch(html, -1)
	if len(matches) > 0 {
		m := matches[len(matches)-1]
		val := ""
		for j := 1; j <= 3; j++ {
			if m[j] != "" {
				val = m[j]
				break
			}
		}
		bare := strings.Trim(strings.TrimSpace(val), `'"`)
		if bare != "" {
			allDigit := true
			for _, ch := range bare {
				if ch < '0' || ch > '9' {
					allDigit = false
					break
				}
			}
			if !allDigit {
				if v := lanzouJSVarValue(html, bare); v != "" {
					return v
				}
			}
			return bare
		}
	}
	return lanzouJSVarValue(html, key)
}

type lanzouSubFolder struct {
	fid  string
	name string
}

func parseLanzouSubFolders(html string) []lanzouSubFolder {
	var out []lanzouSubFolder
	seen := map[string]bool{}
	for _, m := range reLanzouSubDir.FindAllStringSubmatch(html, -1) {
		fid := strings.TrimPrefix(strings.TrimSpace(m[1]), "/")
		if fid == "" || strings.Contains(strings.ToLower(fid), "javascript:") || seen[fid] {
			continue
		}
		seen[fid] = true
		inner := m[2]
		if nm := reLanzouFolderNameDiv.FindStringSubmatch(inner); len(nm) > 1 {
			inner = nm[1]
		}
		clean := reLanzouTagStrip.ReplaceAllString(inner, " ")
		clean = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&nbsp;", " ").Replace(clean)
		clean = strings.Join(strings.Fields(clean), " ")
		if clean == "" {
			clean = fid
		}
		out = append(out, lanzouSubFolder{fid: fid, name: clean})
	}
	return out
}

type lanzouFolderParams struct {
	lx       string
	fid      string
	uid      string
	t        string
	k        string
	rep      string
	up       string
	ls       string
	ajaxPath string
	extra    map[string]string
}

func lanzouIsAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func extractLanzouFolderDataObject(source string) map[string]string {
	low := strings.ToLower(source)
	idx := strings.Index(low, "filemoreajax")
	win := source
	if idx >= 0 {
		end := idx + 2500
		if end > len(source) {
			end = len(source)
		}
		win = source[idx:end]
	}
	reData := regexp.MustCompile(`data\s*:\s*(\{[^}]+\})`)
	dm := reData.FindStringSubmatch(win)
	if len(dm) < 2 {
		return nil
	}
	body := dm[1]
	reEntry := regexp.MustCompile(`['"]?([A-Za-z0-9_]+)['"]?\s*:\s*('[^']*'|"[^"]*"|[A-Za-z0-9_.$]+)`)
	out := map[string]string{}
	for _, em := range reEntry.FindAllStringSubmatch(body, -1) {
		k := strings.TrimSpace(em[1])
		raw := strings.TrimSpace(em[2])
		if k == "" {
			continue
		}
		var v string
		switch {
		case len(raw) >= 2 && ((raw[0] == '\'' && raw[len(raw)-1] == '\'') || (raw[0] == '"' && raw[len(raw)-1] == '"')):
			v = raw[1 : len(raw)-1]
		case lanzouIsAllDigits(raw):
			v = raw
		default:
			if resolved := lanzouJSVarValue(source, raw); resolved != "" {
				v = resolved
			} else {
				v = raw
			}
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func extractLanzouFolderParams(html, fallbackFid string) lanzouFolderParams {
	clean := stripLanzouNotes(html)
	ajaxPath := "/filemoreajax.php"
	if m := reLanzouFileMorePath.FindStringSubmatch(clean); len(m) > 1 {
		ajaxPath = m[1]
	} else if m := reLanzouFileMorePath.FindStringSubmatch(html); len(m) > 1 {
		ajaxPath = m[1]
	}
	data := extractLanzouFolderDataObject(clean)
	if data == nil {
		data = extractLanzouFolderDataObject(html)
	}
	pick := func(key string) string {
		if data != nil && strings.TrimSpace(data[key]) != "" {
			return strings.TrimSpace(data[key])
		}
		if v := strings.TrimSpace(lanzouJSParam(clean, key)); v != "" {
			return v
		}
		return strings.TrimSpace(lanzouJSParam(html, key))
	}
	p := lanzouFolderParams{
		lx:       pick("lx"),
		fid:      pick("fid"),
		uid:      pick("uid"),
		t:        pick("t"),
		k:        pick("k"),
		rep:      pick("rep"),
		up:       pick("up"),
		ls:       pick("ls"),
		ajaxPath: ajaxPath,
		extra:    map[string]string{},
	}
	if p.lx == "" {
		p.lx = "2"
	}
	if p.fid == "" {
		p.fid = fallbackFid
	}
	if p.rep == "" {
		p.rep = "0"
	}
	if p.up == "" {
		p.up = "1"
	}
	if p.ls == "" {
		p.ls = "1"
	}
	reserved := map[string]bool{
		"lx": true, "fid": true, "uid": true, "pg": true, "rep": true,
		"t": true, "k": true, "up": true, "ls": true, "pwd": true,
	}
	for k, v := range data {
		if !reserved[k] {
			p.extra[k] = v
		}
	}
	return p
}

func lanzouDataObject(html string) map[string]string {
	reData := regexp.MustCompile(`data[:\s]+(\{[^}]+\})`)
	bodies := reData.FindAllStringSubmatch(html, -1)
	best := ""
	for _, b := range bodies {
		if len(b[1]) > len(best) {
			best = b[1]
		}
	}
	if best == "" {
		return nil
	}
	reField := regexp.MustCompile(`['"]([^'"]+)['"]\s*:\s*('?[^' },]*)`)
	fields := reField.FindAllStringSubmatch(best, -1)
	out := map[string]string{}
	for _, f := range fields {
		k := strings.TrimSpace(f[1])
		if k == "" {
			continue
		}
		raw := strings.TrimSpace(f[2])
		if raw == "" {
			out[k] = ""
			continue
		}
		if strings.Contains(raw, "'") || strings.Contains(raw, `"`) {
			out[k] = strings.Trim(raw, `'"`)
			continue
		}
		allDigit := true
		for _, ch := range raw {
			if ch < '0' || ch > '9' {
				allDigit = false
				break
			}
		}
		if allDigit {
			out[k] = raw
			continue
		}
		if v := lanzouJSVarValue(html, raw); v != "" {
			out[k] = v
		} else {
			out[k] = raw
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (r *Resolver) lanzouNoRedirClient() *http.Client {
	return &http.Client{
		Transport: r.Client.Transport,
		Timeout:   r.Client.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func (r *Resolver) fetchLanzouPageFollowing(ctx context.Context, rawURL string, jar lanzouCookieJar) (string, string, error) {
	cl := r.lanzouNoRedirClient()
	cur := rawURL
	challenged := map[string]bool{}
	for hop := 0; hop < 8; hop++ {
		u, err := url.Parse(cur)
		if err != nil {
			return "", "", fmt.Errorf("蓝奏分享链接无效")
		}
		host := strings.ToLower(u.Hostname())
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, cur, nil)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", cur)
		if ck := jar.header(host); ck != "" {
			req.Header.Set("Cookie", ck)
		}
		resp, err := cl.Do(req)
		if err != nil {
			return "", "", err
		}
		jar.capture(host, resp.Header.Values("Set-Cookie"))
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			loc := resp.Header.Get("Location")
			resp.Body.Close()
			if loc == "" {
				return "", "", fmt.Errorf("蓝奏页面跳转异常")
			}
			next := lanzouAbsolutize(cur, loc)
			nu, err := url.Parse(next)
			if err != nil || !reLanzouHost.MatchString(nu.Hostname()) {
				return "", "", fmt.Errorf("蓝奏分享链接无效")
			}
			cur = next
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if resp.StatusCode != 200 {
			return "", "", fmt.Errorf("蓝奏云页面请求失败（HTTP %d）", resp.StatusCode)
		}
		body := string(raw)
		if ch := lanzouChallengeCookie(body); ch != "" {
			if challenged[host] {
				return "", "", fmt.Errorf("蓝奏需要进一步验证，请在分享页完成验证后重试")
			}
			challenged[host] = true
			jar.set(host, "acw_sc__v2", ch)
			continue
		}
		if strings.Contains(body, "文件已取消") || strings.Contains(body, "不存在") {
			return "", "", fmt.Errorf("蓝奏文件已取消分享或不存在")
		}
		if strings.Contains(body, "请求过于频繁") || strings.Contains(body, "稍后再试") {
			return "", "", fmt.Errorf("蓝奏请求过于频繁，请稍后再试")
		}
		return body, cur, nil
	}
	return "", "", fmt.Errorf("蓝奏页面跳转次数过多，请重新解析")
}

func (r *Resolver) unlockLanzouSharePage(ctx context.Context, shareURL, pwd string, jar lanzouCookieJar) string {
	cl := r.lanzouNoRedirClient()
	cur := shareURL
	form := url.Values{"pwd": {pwd}}.Encode()
	for hop := 0; hop < 4; hop++ {
		u, err := url.Parse(cur)
		if err != nil {
			return ""
		}
		host := strings.ToLower(u.Hostname())
		origin := u.Scheme + "://" + u.Host
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, cur, strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", shareURL)
		req.Header.Set("Origin", origin)
		if ck := jar.header(host); ck != "" {
			req.Header.Set("Cookie", ck)
		}
		resp, err := cl.Do(req)
		if err != nil {
			return ""
		}
		jar.capture(host, resp.Header.Values("Set-Cookie"))
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			loc := resp.Header.Get("Location")
			resp.Body.Close()
			if loc == "" {
				return ""
			}
			cur = lanzouAbsolutize(cur, loc)
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		html := string(raw)
		if isLanzouLockedPage(html) {
			return ""
		}
		return html
	}
	return ""
}

func (r *Resolver) lanzouFormPost(ctx context.Context, targetURL string, form url.Values, referer, origin string, jar lanzouCookieJar) (map[string]any, error) {
	doOnce := func(uStr string) (int, []byte, error) {
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, uStr, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", referer)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		if u, err := url.Parse(uStr); err == nil {
			if ck := jar.header(u.Hostname()); ck != "" {
				req.Header.Set("Cookie", ck)
			}
		}
		resp, err := r.Client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		if u, uerr := url.Parse(uStr); uerr == nil {
			jar.capture(u.Hostname(), resp.Header.Values("Set-Cookie"))
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		return resp.StatusCode, b, nil
	}
	status, raw, err := doOnce(targetURL)
	if err != nil {
		return nil, err
	}
	if ch := lanzouChallengeCookie(string(raw)); ch != "" {
		if u, uerr := url.Parse(targetURL); uerr == nil {
			jar.set(u.Hostname(), "acw_sc__v2", ch)
			status, raw, err = doOnce(targetURL)
			if err != nil {
				return nil, err
			}
		}
	}
	if status == 404 || status == 405 || status == 407 {
		alt := ""
		if strings.Contains(targetURL, "ajaxfiles.php") {
			alt = strings.ReplaceAll(targetURL, "ajaxfiles.php", "ajaxm.php")
		} else if strings.Contains(targetURL, "ajaxfile.php") {
			alt = strings.ReplaceAll(targetURL, "ajaxfile.php", "ajaxm.php")
		} else if strings.Contains(targetURL, "ajaxm.php") {
			alt = strings.ReplaceAll(targetURL, "ajaxm.php", "ajaxfile.php")
		}
		if alt != "" {
			status, raw, err = doOnce(alt)
			if err != nil {
				return nil, err
			}
		}
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("蓝奏接口请求失败（HTTP %d）", status)
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		if strings.HasPrefix(strings.TrimSpace(string(raw)), "<") {
			return nil, fmt.Errorf("蓝奏返回了验证页面，请稍后重试或在分享页完成验证")
		}
		return nil, fmt.Errorf("蓝奏解析服务响应异常，请稍后重试")
	}
	return out, nil
}

func isGenericLanzouTitle(s string) bool {
	t := strings.TrimSpace(s)
	if t == "" {
		return true
	}
	low := strings.ToLower(t)
	stem := low
	if idx := strings.LastIndexByte(low, '.'); idx > 0 {
		stem = low[:idx]
	}
	if strings.Contains(t, "密码") || strings.Contains(t, "提取码") {
		return true
	}
	switch low {
	case "文件", "文件下载", "蓝奏云", "蓝奏分享", "蓝奏云分享", "file", "download", "0", "1", "null", "undefined":
		return true
	}
	switch stem {
	case "文件", "文件下载", "file":
		return true
	}
	return false
}

func extractLanzouHTMLFileName(html string) string {
	pats := []*regexp.Regexp{
		regexp.MustCompile(`(?i)<div[^>]+class=["']b["'][^>]*>([^<]+)<`),
		regexp.MustCompile(`(?i)<div[^>]+style=["'][^"']*font-size:\s*30px[^"']*["'][^>]*>([^<]+)<`),
		regexp.MustCompile(`(?i)<div[^>]+class=["']md["'][^>]*>([^<]+)<`),
		regexp.MustCompile(`(?i)id=["']filenajax["'][^>]*>([^<]+)<`),
		regexp.MustCompile(`(?i)class=["']filethetext["'][^>]*>([^<]+)<`),
		regexp.MustCompile(`(?i)class=["']n["']>([^<]+)<`),
		regexp.MustCompile(`var\s+filename\s*=\s*['"]([^'"]+)['"]`),
	}
	for _, re := range pats {
		if m := re.FindStringSubmatch(html); len(m) > 1 {
			cand := strings.TrimSpace(m[1])
			if !isGenericLanzouTitle(cand) {
				return cand
			}
		}
	}
	return ""
}

func extractLanzouNameFromHeaderOrURL(cdHeader, rawURL string) string {
	if cdHeader != "" {
		if m := regexp.MustCompile(`(?i)filename\*\s*=\s*(?:UTF-8)?''([^;]+)`).FindStringSubmatch(cdHeader); len(m) > 1 {
			if dec, err := url.QueryUnescape(strings.Trim(strings.TrimSpace(m[1]), `"'`)); err == nil && !isGenericLanzouTitle(dec) {
				return strings.TrimSpace(dec)
			}
		}
		if m := regexp.MustCompile(`(?i)filename\s*=\s*"([^"]+)"`).FindStringSubmatch(cdHeader); len(m) > 1 {
			raw := strings.TrimSpace(m[1])
			if dec, err := url.QueryUnescape(raw); err == nil && dec != "" {
				raw = dec
			}
			if !isGenericLanzouTitle(raw) {
				return strings.TrimSpace(raw)
			}
		}
		if m := regexp.MustCompile(`(?i)filename\s*=\s*([^;\s]+)`).FindStringSubmatch(cdHeader); len(m) > 1 {
			raw := strings.Trim(strings.TrimSpace(m[1]), `"'`)
			if dec, err := url.QueryUnescape(raw); err == nil && dec != "" {
				raw = dec
			}
			if !isGenericLanzouTitle(raw) {
				return strings.TrimSpace(raw)
			}
		}
	}
	if u, err := url.Parse(rawURL); err == nil {
		if fn := strings.TrimSpace(u.Query().Get("fn")); fn != "" && !isGenericLanzouTitle(fn) {
			return fn
		}
	}
	return ""
}

func pickBestLanzouName(shareID string, candidates ...string) string {
	cleaned := make([]string, 0, len(candidates))
	for _, c := range candidates {
		s := sanitizeName(strings.TrimSpace(c))
		if s != "" {
			cleaned = append(cleaned, s)
		}
	}
	for _, s := range cleaned {
		if s != shareID && !isGenericLanzouTitle(s) && strings.Contains(s, ".") {
			return s
		}
	}
	for _, s := range cleaned {
		if s != shareID && !isGenericLanzouTitle(s) {
			return s
		}
	}
	if len(cleaned) > 0 {
		return cleaned[0]
	}
	return shareID
}

func (r *Resolver) probeLanzouDownload(ctx context.Context, jumpURL, shareOrigin string, jar lanzouCookieJar) (string, int64, string, error) {
	cl := r.lanzouNoRedirClient()
	cur := jumpURL
	detectedName := extractLanzouNameFromHeaderOrURL("", cur)
	if u, err := url.Parse(jumpURL); err == nil {
		jar.set(u.Hostname(), "down_ip", "1")
	}
	seen := map[string]bool{}
	challenges := map[string]bool{}
	confirmed := map[string]bool{}
	for hop := 0; hop < 8; hop++ {
		u, err := url.Parse(cur)
		if err != nil || u.Host == "" {
			return "", 0, "", fmt.Errorf("蓝奏下载地址暂时不可用，请稍后重试")
		}
		if n := extractLanzouNameFromHeaderOrURL("", cur); n != "" {
			detectedName = n
		}
		host := strings.ToLower(u.Hostname())
		ck := jar.header(host, "down_ip=1")
		if seen[cur+"|"+ck] {
			return "", 0, "", fmt.Errorf("蓝奏下载地址循环跳转，请重新解析")
		}
		seen[cur+"|"+ck] = true
		req, _ := http.NewRequestWithContext(ctx, http.MethodHead, cur, nil)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", shareOrigin+"/")
		if ck != "" {
			req.Header.Set("Cookie", ck)
		}
		resp, err := cl.Do(req)
		if err != nil {
			return "", 0, "", err
		}
		jar.capture(host, resp.Header.Values("Set-Cookie"))
		code := resp.StatusCode
		loc := resp.Header.Get("Location")
		ct := strings.ToLower(resp.Header.Get("Content-Type"))
		cr := resp.Header.Get("Content-Range")
		if n := extractLanzouNameFromHeaderOrURL(resp.Header.Get("Content-Disposition"), cur); n != "" {
			detectedName = n
		}
		sz := resp.ContentLength
		resp.Body.Close()
		if cr != "" {
			if idx := strings.LastIndexByte(cr, '/'); idx >= 0 {
				if n, perr := strconv.ParseInt(strings.TrimSpace(cr[idx+1:]), 10, 64); perr == nil && n > 0 {
					sz = n
				}
			}
		}
		if code >= 300 && code < 400 {
			if loc == "" {
				return "", 0, "", fmt.Errorf("蓝奏下载地址暂时不可用，请稍后重试")
			}
			cur = lanzouAbsolutize(cur, loc)
			if n := extractLanzouNameFromHeaderOrURL("", cur); n != "" {
				detectedName = n
			}
			continue
		}
		if code == 200 || code == 206 {
			if strings.Contains(ct, "text/html") {
				greq, _ := http.NewRequestWithContext(ctx, http.MethodGet, cur, nil)
				greq.Header.Set("User-Agent", uaChromeDesktop)
				greq.Header.Set("Referer", shareOrigin+"/")
				if ck != "" {
					greq.Header.Set("Cookie", ck)
				}
				gresp, gerr := r.Client.Do(greq)
				if gerr != nil {
					return "", 0, "", gerr
				}
				graw, _ := io.ReadAll(io.LimitReader(gresp.Body, 1<<20))
				gresp.Body.Close()
				body := string(graw)
				if ch := lanzouChallengeCookie(body); ch != "" {
					if challenges[host] {
						return "", 0, "", fmt.Errorf("蓝奏需要进一步验证，请在分享页完成验证后重试")
					}
					challenges[host] = true
					jar.set(host, "acw_sc__v2", ch)
					continue
				}
				if strings.Contains(body, "验证并下载") && !confirmed[host] {
					confirmed[host] = true
					if next := r.submitLanzouVerify(ctx, cur, body, jar); next != "" {
						cur = next
						continue
					}
				}
				return "", 0, "", fmt.Errorf("蓝奏返回了验证页面，请稍后重试或在分享页完成验证")
			}
			if sz <= 0 {
				sz = 0
			}
			return cur, sz, detectedName, nil
		}
		if code == 403 || code == 404 || code == 410 {
			return "", 0, "", fmt.Errorf("蓝奏下载地址已失效，请稍后重新解析")
		}
		if code == 429 {
			return "", 0, "", fmt.Errorf("蓝奏下载请求过于频繁，请稍后再试")
		}
		return "", 0, "", fmt.Errorf("蓝奏下载地址暂时不可用（HTTP %d）", code)
	}
	return "", 0, "", fmt.Errorf("蓝奏下载地址暂时不可用，请稍后重试")
}

func (r *Resolver) submitLanzouVerify(ctx context.Context, nodeURL, html string, jar lanzouCookieJar) string {
	u, err := url.Parse(nodeURL)
	if err != nil {
		return ""
	}
	reData := regexp.MustCompile(`(?s)data\s*:\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}`)
	var fileVal, signVal string
	for _, m := range reData.FindAllStringSubmatch(html, -1) {
		b := m[1]
		if strings.Contains(b, "'file'") || strings.Contains(b, `"file"`) {
			if fm := regexp.MustCompile(`['"]?file['"]?\s*:\s*['"]([^'"]+)['"]`).FindStringSubmatch(b); len(fm) > 1 {
				fileVal = fm[1]
			}
			if sm := regexp.MustCompile(`['"]?sign['"]?\s*:\s*['"]([^'"]+)['"]`).FindStringSubmatch(b); len(sm) > 1 {
				signVal = sm[1]
			}
			break
		}
	}
	if signVal == "" {
		signVal = lanzouJSVarValue(html, "sign")
	}
	if fileVal == "" || signVal == "" {
		return ""
	}
	ajaxURL := u.Scheme + "://" + u.Host + "/ajax.php"
	form := url.Values{"file": {fileVal}, "el": {"2"}, "sign": {signVal}}
	out, err := r.lanzouFormPost(ctx, ajaxURL, form, nodeURL, u.Scheme+"://"+u.Host, jar)
	if err != nil {
		return ""
	}
	zt := 0
	if v, ok := out["zt"].(float64); ok {
		zt = int(v)
	}
	dl, _ := out["url"].(string)
	if zt != 1 || dl == "" || dl == "?SignError" {
		return ""
	}
	return dl
}

func (r *Resolver) resolveLanzouFilePage(ctx context.Context, origin, entryURL, entryHTML, pwd string, jar lanzouCookieJar) (string, int64, string, error) {
	html := entryHTML
	referer := entryURL
	reIframe := regexp.MustCompile(`(?i)<iframe[^>]+src=["']([^"']+)["']`)
	iframeURL := ""
	if im := reIframe.FindStringSubmatch(entryHTML); len(im) > 1 {
		iframeURL = lanzouAbsolutize(origin, im[1])
		ifHTML, ifFinal, err := r.fetchLanzouPageFollowing(ctx, iframeURL, jar)
		if err == nil && ifHTML != "" {
			html = ifHTML
			referer = ifFinal
		}
	}
	cleanHTML := stripLanzouNotes(html)
	pickHTML := cleanHTML
	declared := lanzouDataObject(cleanHTML)
	if declared == nil {
		declared = lanzouDataObject(html)
		if declared != nil {
			pickHTML = html
		}
	}
	fileID := ""
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile(`(?:ajaxm|ajaxfile)\.php\?file=(\d+)`),
		regexp.MustCompile(`(?i)\b(?:f_id|fid)\s*=\s*['"]?(\d+)['"]?`),
		regexp.MustCompile(`file=(\d+)`),
	} {
		if m := re.FindStringSubmatch(pickHTML); len(m) > 1 {
			fileID = m[1]
			break
		}
	}
	ajaxURL := ""
	for _, name := range []string{"domain1", "domain2"} {
		if d := lanzouJSVarValue(pickHTML, name); strings.Contains(d, "/ajax") {
			ajaxURL = d
			break
		}
	}
	if ajaxURL == "" {
		if m := regexp.MustCompile(`https?://[^'"\s]+/(?:ajaxm|ajaxfiles?)\.php\?file=\d+`).FindString(pickHTML); m != "" {
			ajaxURL = m
		}
	}
	if ajaxURL == "" {
		if m := regexp.MustCompile(`(?i)(/ajax(?:m|files?)\.php(?:\?file=\d+\b)?)`).FindStringSubmatch(pickHTML); len(m) > 1 {
			ajaxURL = lanzouAbsolutize(origin, m[1])
		}
	}
	if ajaxURL == "" {
		if m := reLanzouAjax.FindStringSubmatch(pickHTML); len(m) > 1 {
			ajaxURL = lanzouAbsolutize(origin, m[1])
		}
	}
	if ajaxURL == "" && fileID != "" {
		ajaxURL = origin + "/ajaxm.php?file=" + fileID
	}
	if ajaxURL == "" {
		return "", 0, "", fmt.Errorf("蓝奏分享页缺少下载参数，请重新解析")
	}

	form := url.Values{}
	withPwd := strings.TrimSpace(pwd) != ""
	sendPwd := withPwd && iframeURL == ""
	if declared != nil {
		for k, v := range declared {
			if sendPwd && (k == "p" || k == "kd") {
				continue
			}
			form.Set(k, v)
		}
		if sendPwd {
			form.Set("p", pwd)
			form.Set("kd", "1")
		}
	} else {
		sign := lanzouJSParam(pickHTML, "wp_sign")
		if sign == "" {
			sign = lanzouJSParam(pickHTML, "sign")
		}
		if sign == "" {
			if sm := reLanzouSign.FindStringSubmatch(pickHTML); len(sm) > 1 {
				sign = sm[1]
			}
		}
		if sign == "" {
			return "", 0, "", fmt.Errorf("蓝奏分享页缺少下载参数，请重新解析")
		}
		form.Set("action", "downprocess")
		form.Set("sign", sign)
		if sendPwd {
			form.Set("p", pwd)
			form.Set("kd", "1")
		} else {
			key := lanzouJSParam(pickHTML, "ajaxdata")
			if key == "" {
				key = lanzouJSParam(pickHTML, "websignkey")
			}
			signs := lanzouJSParam(pickHTML, "signs")
			if signs == "" {
				signs = key
			}
			if signs == "" {
				signs = "?ctdf"
			}
			kd := lanzouJSParam(pickHTML, "kdns")
			if kd == "" {
				kd = "1"
			}
			form.Set("signs", signs)
			form.Set("websignkey", key)
			form.Set("websign", lanzouJSParam(pickHTML, "websign"))
			form.Set("kd", kd)
			form.Set("ves", "1")
		}
	}

	ar, err := r.lanzouFormPost(ctx, ajaxURL, form, referer, origin, jar)
	if err != nil {
		return "", 0, "", err
	}
	zt := 0
	if v, ok := ar["zt"].(float64); ok {
		zt = int(v)
	}
	dom, _ := ar["dom"].(string)
	rel, _ := ar["url"].(string)
	inf, _ := ar["inf"].(string)
	if zt != 1 || dom == "" || rel == "" {
		if inf != "" {
			return "", 0, "", fmt.Errorf("蓝奏解析失败：%s", inf)
		}
		return "", 0, "", fmt.Errorf("蓝奏解析失败，请确认分享链接和提取码后重试")
	}
	du, err := url.Parse(dom)
	if err != nil || du.Host == "" {
		return "", 0, "", fmt.Errorf("蓝奏解析失败，请确认分享链接和提取码后重试")
	}
	jump := fmt.Sprintf("%s://%s/file/%s", du.Scheme, du.Host, strings.TrimLeft(rel, "/"))
	finalDL, size, probedName, err := r.probeLanzouDownload(ctx, jump, origin, jar)
	if err != nil {
		return "", 0, "", err
	}
	bestName := pickBestLanzouName("", probedName, inf, extractLanzouHTMLFileName(entryHTML))
	return finalDL, size, bestName, nil
}

func (r *Resolver) resolveLanzouShare(ctx context.Context, parsed *ParsedLink) ([]ResolvedItem, string, error) {
	normURL := strings.TrimSpace(parsed.RawURL)
	if strings.HasPrefix(strings.ToLower(normURL), "http://") {
		normURL = "https://" + normURL[7:]
	}
	normURL = strings.Split(normURL, "#")[0]
	normURL = strings.TrimRight(normURL, "/")

	jar := lanzouCookieJar{}
	html, finalURL, err := r.fetchLanzouPageFollowing(ctx, normURL, jar)
	if err != nil {
		return nil, "", err
	}
	if parsed.Password != "" && isLanzouLockedPage(html) {
		if unlocked := r.unlockLanzouSharePage(ctx, normURL, parsed.Password, jar); unlocked != "" {
			html = unlocked
		}
	}
	title := extractLanzouHTMLFileName(html)
	if title == "" {
		if m := reLanzouTitle.FindStringSubmatch(html); len(m) > 1 {
			t := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(m[1], " - 蓝奏云", ""), "蓝奏云", ""))
			if !isGenericLanzouTitle(t) {
				title = t
			}
		}
	}
	if title == "" {
		title = parsed.ShareID
	}
	u, _ := url.Parse(finalURL)
	origin := u.Scheme + "://" + u.Host
	shareKey := strings.TrimPrefix(u.Path, "/")
	if idx := strings.LastIndexByte(shareKey, '/'); idx >= 0 {
		shareKey = shareKey[idx+1:]
	}
	isFolder := strings.Contains(html, "filemoreajax") ||
		strings.Contains(html, `class="filemore"`) ||
		strings.Contains(html, "file_more") ||
		strings.HasPrefix(shareKey, "b")

	if isFolder {
		var items []ResolvedItem
		seen := map[string]bool{}
		for _, sub := range parseLanzouSubFolders(html) {
			if sub.fid == "" || seen[sub.fid] {
				continue
			}
			seen[sub.fid] = true
			items = append(items, ResolvedItem{
				ID:         sub.fid,
				Name:       sanitizeName(sub.name),
				IsDir:      true,
				Platform:   "lanzou",
				Path:       origin + "/" + sub.fid,
				ShareID:    parsed.ShareID,
				ShareToken: parsed.Password,
			})
		}
		fparams := extractLanzouFolderParams(html, shareKey)
		if fparams.t != "" && fparams.k != "" {
			ajaxURL := lanzouAbsolutize(origin, fparams.ajaxPath)
			pwdToSend := parsed.Password
			for pg := 1; pg <= 50; pg++ {
				form := url.Values{
					"lx":  {fparams.lx},
					"fid": {fparams.fid},
					"pg":  {strconv.Itoa(pg)},
					"rep": {fparams.rep},
					"t":   {fparams.t},
					"k":   {fparams.k},
					"up":  {fparams.up},
					"ls":  {fparams.ls},
					"pwd": {pwdToSend},
				}
				if fparams.uid != "" {
					form.Set("uid", fparams.uid)
				}
				for ek, ev := range fparams.extra {
					if _, exists := form[ek]; !exists {
						form.Set(ek, ev)
					}
				}
				body, ferr := r.lanzouFormPost(ctx, ajaxURL, form, finalURL, origin, jar)
				if ferr != nil {
					if pg == 1 && len(items) == 0 {
						return nil, "", ferr
					}
					break
				}
				zt := 0
				if v, ok := body["zt"].(float64); ok {
					zt = int(v)
				}
				if zt == 3 {
					if pwdToSend != "" {
						pwdToSend = ""
						pg--
						continue
					}
					if pg > 1 {
						break
					}
					if strings.TrimSpace(parsed.Password) != "" {
						return nil, "", fmt.Errorf("蓝奏提取码错误，请检查后重新解析")
					}
					infoMsg, _ := body["info"].(string)
					if strings.TrimSpace(infoMsg) == "" {
						infoMsg, _ = body["inf"].(string)
					}
					if strings.TrimSpace(infoMsg) != "" {
						return nil, "", fmt.Errorf("蓝奏文件夹解析失败：%s", strings.TrimSpace(infoMsg))
					}
					return nil, "", fmt.Errorf("蓝奏文件夹解析失败（zt=3）")
				}
				if zt == 2 {
					break
				}
				if zt != 1 {
					if pg == 1 && len(items) == 0 {
						return nil, "", fmt.Errorf("蓝奏文件夹解析失败（zt=%d）", zt)
					}
					break
				}
				arr, _ := body["text"].([]any)
				if len(arr) == 0 {
					break
				}
				added := 0
				for _, rawIt := range arr {
					it, ok := rawIt.(map[string]any)
					if !ok {
						continue
					}
					id, _ := it["id"].(string)
					if id == "" || seen[id] {
						continue
					}
					seen[id] = true
					fname, _ := it["name_all"].(string)
					if strings.TrimSpace(fname) == "" {
						fname, _ = it["name"].(string)
					}
					szStr, _ := it["size"].(string)
					tmStr, _ := it["time"].(string)
					items = append(items, ResolvedItem{
						ID:         id,
						Name:       sanitizeName(fname),
						Size:       parseLanzouDisplaySize(szStr),
						IsDir:      false,
						Platform:   "lanzou",
						Path:       origin + "/" + id,
						ModTime:    tmStr,
						ShareID:    parsed.ShareID,
						ShareToken: parsed.Password,
					})
					added++
				}
				if added == 0 {
					break
				}
			}
		}
		if len(items) == 0 && isLanzouLockedPage(html) && parsed.Password == "" {
			return nil, "", fmt.Errorf("该蓝奏云文件夹需要提取码")
		}
		return items, fmt.Sprintf("蓝奏云文件夹解析成功：%s（共 %d 项）", title, len(items)), nil
	}

	if isLanzouLockedPage(html) && parsed.Password == "" {
		return nil, "", fmt.Errorf("该蓝奏云分享需要提取码")
	}
	dl, size, inf, err := r.resolveLanzouFilePage(ctx, origin, finalURL, html, parsed.Password, jar)
	if err != nil {
		return nil, "", err
	}
	name := pickBestLanzouName(parsed.ShareID, inf, title)
	return []ResolvedItem{{
		ID:       parsed.ShareID,
		Name:     name,
		Size:     size,
		URL:      dl,
		Platform: "lanzou",
		Headers:  map[string]string{"User-Agent": uaChromeDesktop, "Referer": origin + "/"},
	}}, fmt.Sprintf("蓝奏云文件解析成功：%s", name), nil
}

func (r *Resolver) fetchLanzouLoginParams(ctx context.Context, cookie string) (string, string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://pc.woozooo.com/mydisk.php?item=files&action=index", nil)
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", uaChromeDesktop)
	req.Header.Set("Referer", "https://pc.woozooo.com/mydisk.php")
	req.Header.Set("Origin", "https://pc.woozooo.com")
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return "", "", fmt.Errorf("蓝奏登录态无效，请重新登录")
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	html := string(raw)
	um := reLanzouVerifyUID.FindStringSubmatch(html)
	vm := reLanzouVerifyVEI.FindStringSubmatch(html)
	if len(um) < 2 || len(vm) < 2 {
		return "", "", fmt.Errorf("蓝奏登录态无效，请重新登录")
	}
	return um[1], vm[1], nil
}

func (r *Resolver) lanzouDoupload(ctx context.Context, cookie, uid, vei string, fields url.Values, allowEnd bool) (map[string]any, error) {
	u := fmt.Sprintf("https://pc.woozooo.com/doupload.php?uid=%s&vei=%s", url.QueryEscape(uid), url.QueryEscape(vei))
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(fields.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", uaChromeDesktop)
	req.Header.Set("Referer", "https://pc.woozooo.com/mydisk.php")
	req.Header.Set("Origin", "https://pc.woozooo.com")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return nil, fmt.Errorf("蓝奏登录已过期，请重新登录")
	}
	var out map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("蓝奏个人网盘响应解析失败")
	}
	zt := -1
	if v, ok := out["zt"].(float64); ok {
		zt = int(v)
	}
	switch {
	case zt == 1:
		return out, nil
	case zt == 2 && allowEnd:
		return out, nil
	case zt == 4:
		return nil, fmt.Errorf("蓝奏请求频繁，请稍后重试")
	case zt == 9:
		return nil, fmt.Errorf("蓝奏登录已过期，请重新登录")
	default:
		return nil, fmt.Errorf("蓝奏文件操作失败（zt=%d）", zt)
	}
}

// =========================================================================
// 8. 全平台个人网盘目录浏览 / 下载直链换取 / 目录管理（1:1 复刻 DesktopDriveService）
// =========================================================================

// ListDriveDir 按目录浏览或搜索个人网盘文件（支持全部 11 个原生网盘）。
func (r *Resolver) ListDriveDir(ctx context.Context, platform, cookie, parentID, keyword string) ([]ResolvedItem, error) {
	kw := strings.TrimSpace(keyword)
	if strings.TrimSpace(cookie) == "" {
		return nil, fmt.Errorf("请先在「网盘」页登录 %s 后再浏览或搜索文件", platform)
	}
	switch platform {
	case "quark":
		pdir := parentID
		if pdir == "" {
			pdir = "0"
		}
		u := fmt.Sprintf("https://drive-pc.quark.cn/1/clouddrive/file/sort?pr=ucpro&fr=pc&pdir_fid=%s&_page=1&_size=100&_fetch_total=1", url.QueryEscape(pdir))
		if kw != "" {
			u = "https://drive-pc.quark.cn/1/clouddrive/file/search?pr=ucpro&fr=pc&q=" + url.QueryEscape(kw) + "&_page=1&_size=100"
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("Cookie", cookie)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var qr struct {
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
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&qr); err != nil {
			return nil, err
		}
		if qr.Code != 0 {
			return nil, fmt.Errorf("夸克目录加载失败（code=%d %s）", qr.Code, qr.Message)
		}
		items := make([]ResolvedItem, 0, len(qr.Data.List))
		for _, f := range qr.Data.List {
			items = append(items, ResolvedItem{ID: f.Fid, Name: f.FileName, Size: f.Size, IsDir: f.Dir, Platform: "quark", ParentID: pdir})
		}
		return items, nil

	case "baidu":
		dir := parentID
		if dir == "" {
			dir = "/"
		}
		var items []ResolvedItem
		for page := 1; page <= 20; page++ {
			u := fmt.Sprintf("https://pan.baidu.com/api/list?channel=chunlei&clienttype=0&app_id=250528&order=time&desc=1&showempty=0&web=1&page=%d&num=100&dir=%s",
				page, url.QueryEscape(dir))
			if kw != "" {
				u = fmt.Sprintf("https://pan.baidu.com/rest/2.0/xpan/file?method=search&recursion=1&key=%s&page=%d&num=100", url.QueryEscape(kw), page)
			}
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
			req.Header.Set("Cookie", cookie)
			req.Header.Set("User-Agent", uaChromeDesktop)
			req.Header.Set("Referer", "https://pan.baidu.com/disk/main")
			resp, err := r.Client.Do(req)
			if err != nil {
				return nil, err
			}
			var br struct {
				Errno int `json:"errno"`
				List  []struct {
					FsID           json.Number `json:"fs_id"`
					ServerFilename string      `json:"server_filename"`
					Size           int64       `json:"size"`
					IsDir          json.Number `json:"isdir"`
					Path           string      `json:"path"`
				} `json:"list"`
			}
			err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&br)
			resp.Body.Close()
			if err != nil {
				return nil, err
			}
			if br.Errno != 0 {
				return nil, fmt.Errorf("百度目录加载失败（errno=%d %s）", br.Errno, BaiduErrnoHint(br.Errno))
			}
			for _, f := range br.List {
				items = append(items, ResolvedItem{
					ID:       f.FsID.String(),
					Name:     f.ServerFilename,
					Size:     f.Size,
					IsDir:    f.IsDir.String() == "1",
					Path:     f.Path,
					Platform: "baidu",
					ParentID: dir,
				})
			}
			if len(br.List) < 100 || kw != "" {
				break
			}
		}
		return items, nil

	case "uc":
		return r.searchUCDrive(ctx, cookie, parentID, kw)
	case "pan123":
		return r.searchPan123Drive(ctx, cookie, parentID, kw)

	case "pan115":
		cid := parentID
		if cid == "" {
			cid = "0"
		}
		u := fmt.Sprintf("https://webapi.115.com/files?aid=1&cid=%s&o=user_ptime&asc=0&offset=0&show_dir=1&limit=100&format=json", url.QueryEscape(cid))
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("Cookie", cookie)
		req.Header.Set("Referer", "https://115.com/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var pr struct {
			State bool   `json:"state"`
			Error string `json:"error"`
			Data  []struct {
				FID  json.Number `json:"fid"`
				CID  json.Number `json:"cid"`
				Name string      `json:"n"`
				Size int64       `json:"s"`
				PC   string      `json:"pc"`
			} `json:"data"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&pr); err != nil {
			return nil, err
		}
		if !pr.State {
			return nil, fmt.Errorf("115 文件列表加载失败：%s", pr.Error)
		}
		items := make([]ResolvedItem, 0, len(pr.Data))
		for _, f := range pr.Data {
			if kw != "" && !strings.Contains(strings.ToLower(f.Name), strings.ToLower(kw)) {
				continue
			}
			fid := f.FID.String()
			isDir := fid == "" || fid == "0"
			if isDir {
				fid = f.CID.String()
			}
			items = append(items, ResolvedItem{ID: fid, Name: f.Name, Size: f.Size, IsDir: isDir, Platform: "pan115", FIDToken: f.PC, ParentID: cid})
		}
		return items, nil

	case "c139":
		pdir := parentID
		if pdir == "" {
			pdir = "/"
		}
		bodyMap := map[string]any{
			"parentFileId":   pdir,
			"pageInfo":       map[string]any{"pageSize": 100, "pageCursor": nil},
			"orderBy":        "updated_at",
			"orderDirection": "DESC",
		}
		bodyBytes, _ := json.Marshal(bodyMap)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://personal-kd-njs.yun.139.com/hcy/file/list", bytes.NewReader(bodyBytes))
		applyC139CloudHeaders(req, string(bodyBytes), cookie)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var cr struct {
			Success bool   `json:"success"`
			Message string `json:"message"`
			Data    struct {
				Items []struct {
					FileID string `json:"fileId"`
					Name   string `json:"name"`
					Size   int64  `json:"size"`
					Type   string `json:"type"`
				} `json:"items"`
			} `json:"data"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&cr); err != nil {
			return nil, err
		}
		if !cr.Success {
			return nil, fmt.Errorf("139 个人盘加载失败：%s", cr.Message)
		}
		items := make([]ResolvedItem, 0, len(cr.Data.Items))
		for _, it := range cr.Data.Items {
			if kw != "" && !strings.Contains(strings.ToLower(it.Name), strings.ToLower(kw)) {
				continue
			}
			items = append(items, ResolvedItem{ID: it.FileID, Name: it.Name, Size: it.Size, IsDir: it.Type == "folder", Platform: "c139", ParentID: pdir})
		}
		return items, nil

	case "xunlei":
		xc := parseXunleiCred(cookie)
		capTok := xc.CaptchaToken
		if capTok == "" {
			capTok = r.initXunleiCaptchaForCred(ctx, xc, "GET:/drive/v1/files")
		}
		var items []ResolvedItem
		pageTok := ""
		filters := url.QueryEscape(`{"trashed":{"eq":false}}`)
		for page := 0; page < 30; page++ {
			u := "https://api-pan.xunlei.com/drive/v1/files?limit=100&parent_id=" + url.QueryEscape(parentID) +
				"&filters=" + filters + "&page_token=" + url.QueryEscape(pageTok)
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
			applyXunleiHeaders(req, xc, capTok)
			resp, err := r.Client.Do(req)
			if err != nil {
				return nil, err
			}
			var xr struct {
				NextPageToken string `json:"next_page_token"`
				Files         []struct {
					ID   string      `json:"id"`
					Name string      `json:"name"`
					Size json.Number `json:"size"`
					Kind string      `json:"kind"`
				} `json:"files"`
			}
			err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&xr)
			resp.Body.Close()
			if err != nil {
				return nil, err
			}
			for _, f := range xr.Files {
				if kw != "" && !strings.Contains(strings.ToLower(f.Name), strings.ToLower(kw)) {
					continue
				}
				sz, _ := f.Size.Int64()
				items = append(items, ResolvedItem{ID: f.ID, Name: f.Name, Size: sz, IsDir: f.Kind == "drive#folder", Platform: "xunlei", ParentID: parentID})
			}
			if xr.NextPageToken == "" || xr.NextPageToken == pageTok {
				break
			}
			pageTok = xr.NextPageToken
		}
		return items, nil

	case "guangya":
		tok := strings.TrimPrefix(strings.TrimSpace(cookie), "Bearer ")
		body, _ := json.Marshal(map[string]any{"parentId": parentID, "page": 0, "pageSize": 100, "orderBy": 0, "sortType": 0})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.guangyapan.com/userres/v1/file/get_file_list", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Origin", "https://www.guangyapan.com")
		req.Header.Set("Referer", "https://www.guangyapan.com/")
		req.Header.Set("dt", "4")
		req.Header.Set("did", md5Hex("yunget-guangya:"+tok))
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var gr struct {
			Data struct {
				List []struct {
					FileID  string      `json:"fileId"`
					Name    string      `json:"name"`
					Size    json.Number `json:"size"`
					Type    string      `json:"type"`
					ResType json.Number `json:"resType"`
				} `json:"list"`
			} `json:"data"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&gr); err != nil {
			return nil, err
		}
		items := make([]ResolvedItem, 0, len(gr.Data.List))
		for _, f := range gr.Data.List {
			if kw != "" && !strings.Contains(strings.ToLower(f.Name), strings.ToLower(kw)) {
				continue
			}
			sz, _ := f.Size.Int64()
			items = append(items, ResolvedItem{ID: f.FileID, Name: f.Name, Size: sz, IsDir: f.Type == "folder" || f.ResType.String() == "2", Platform: "guangya", ParentID: parentID})
		}
		return items, nil

	case "lanzou":
		folderID := strings.TrimPrefix(strings.TrimSpace(parentID), "d:")
		if folderID == "" {
			folderID = "-1"
		}
		uid, vei, err := r.fetchLanzouLoginParams(ctx, cookie)
		if err != nil {
			return nil, err
		}
		var items []ResolvedItem
		fRes, err := r.lanzouDoupload(ctx, cookie, uid, vei, url.Values{"task": {"47"}, "folder_id": {folderID}}, true)
		if err != nil {
			return nil, err
		}
		if arr, ok := fRes["text"].([]any); ok {
			for _, rawIt := range arr {
				it, ok := rawIt.(map[string]any)
				if !ok {
					continue
				}
				fid := strings.TrimSpace(fmt.Sprint(it["fol_id"]))
				if fid == "" || fid == "<nil>" {
					fid = strings.TrimSpace(fmt.Sprint(it["id"]))
				}
				if fid == "" || fid == "<nil>" {
					continue
				}
				name, _ := it["name"].(string)
				if strings.TrimSpace(name) == "" {
					name, _ = it["name_all"].(string)
				}
				if kw != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(kw)) {
					continue
				}
				tm, _ := it["time"].(string)
				items = append(items, ResolvedItem{
					ID:       "d:" + fid,
					Name:     name,
					IsDir:    true,
					Platform: "lanzou",
					ModTime:  tm,
					ParentID: folderID,
				})
			}
		}
		seen := map[string]bool{}
		for pg := 1; pg <= 50; pg++ {
			res, err := r.lanzouDoupload(ctx, cookie, uid, vei, url.Values{
				"task":      {"5"},
				"folder_id": {folderID},
				"pg":        {strconv.Itoa(pg)},
			}, true)
			if err != nil {
				return nil, err
			}
			arr, ok := res["text"].([]any)
			if !ok || len(arr) == 0 {
				break
			}
			added := 0
			for _, rawIt := range arr {
				it, ok := rawIt.(map[string]any)
				if !ok {
					continue
				}
				id := strings.TrimSpace(fmt.Sprint(it["id"]))
				if id == "" || id == "<nil>" || seen[id] {
					continue
				}
				seen[id] = true
				added++
				name, _ := it["name_all"].(string)
				if strings.TrimSpace(name) == "" {
					name, _ = it["name"].(string)
				}
				if kw != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(kw)) {
					continue
				}
				szStr, _ := it["size"].(string)
				tm, _ := it["time"].(string)
				items = append(items, ResolvedItem{
					ID:       "f:" + id,
					Name:     name,
					Size:     parseLanzouDisplaySize(szStr),
					IsDir:    false,
					Platform: "lanzou",
					ModTime:  tm,
					ParentID: folderID,
				})
			}
			if added == 0 {
				break
			}
		}
		return items, nil

	case "aliyun", "tianyi", "pikpak", "weiyun", "wopan", "ctfile":
		return r.listExternalDriveDir(ctx, platform, cookie, parentID, kw)

	default:
		return nil, fmt.Errorf("%s 暂不支持服务端目录列表，请使用分享链接解析", platform)
	}
}

// ResolveDownloadLink 为个人网盘文件或分享文件实时换取真实高速下载直链（含防盗链请求头与失效刷新）。
func (r *Resolver) ResolveDownloadLink(ctx context.Context, cookie string, item ResolvedItem) (string, map[string]string, error) {
	if item.URL != "" && (strings.HasPrefix(item.URL, "http://") || strings.HasPrefix(item.URL, "https://")) && item.Platform != "lanzou" {
		return item.URL, item.Headers, nil
	}
	switch item.Platform {
	case "quark", "uc":
		return r.resolveQuarkOrUCDownload(ctx, item.Platform, cookie, item)

	case "baidu":
		return r.resolveBaiduDynamicDownload(ctx, cookie, item)

	case "pan123":
		return r.resolvePan123Download(ctx, cookie, item)

	case "pan115":
		var dl, cdnCookie string
		var err error
		if item.ShareID != "" && item.FIDToken == "" {
			dl, cdnCookie, err = r.getPan115ShareDownloadURL(ctx, item.ShareID, item.ShareToken, item.ID, cookie)
		} else if item.FIDToken != "" {
			dl, cdnCookie, err = r.getPan115AppDownloadURL(ctx, item.FIDToken, cookie)
		} else {
			return "", nil, fmt.Errorf("115 文件缺少 pickcode 或分享信息")
		}
		if err != nil {
			return "", nil, err
		}
		// 严禁把账号敏感 UID/CID/SEID Cookie 透传给第三方存储 CDN，仅附带下载响应的 CDN Cookie
		hdrs := map[string]string{
			"User-Agent": "Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 115Browser/36.0.1",
			"Referer":    "https://115.com/",
		}
		if cdnCookie != "" {
			hdrs["Cookie"] = cdnCookie
		}
		return dl, hdrs, nil

	case "feijipan":
		rawID := strings.TrimPrefix(strings.TrimPrefix(item.ID, "f:"), "d:")
		parts := strings.SplitN(item.ShareToken, "|", 2)
		uuid := ""
		code := ""
		if len(parts) > 0 {
			uuid = parts[0]
		}
		if len(parts) > 1 {
			code = parts[1]
		}
		now := time.Now().UnixMilli()
		dlID, _ := FeijipanEncrypt(rawID + "|")
		auth, _ := FeijipanEncrypt(fmt.Sprintf("%s|%d", rawID, now))
		u := r.feijipanURL("/ws/file/download", uuid, map[string]string{
			"shareId":    item.ShareID,
			"code":       code,
			"enable":     "1",
			"downloadId": dlID,
			"auth":       auth,
		}, "", now)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://www.feijipan.com/")
		resp, err := r.Client.Do(req)
		if err != nil {
			return "", nil, err
		}
		defer resp.Body.Close()
		var fr struct {
			Code        int    `json:"code"`
			DownloadURL string `json:"downloadUrl"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&fr); err != nil || fr.DownloadURL == "" {
			return "", nil, fmt.Errorf("小飞机取链失败（code=%d）", fr.Code)
		}
		plainURL, err := FeijipanDecrypt(fr.DownloadURL)
		if err != nil {
			return "", nil, err
		}
		return plainURL, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://www.feijipan.com/"}, nil

	case "ilanzou":
		rawID := strings.TrimPrefix(strings.TrimPrefix(item.ID, "f:"), "d:")
		now := time.Now().UnixMilli()
		dlID, _ := ILanzouEncrypt(rawID + "|")
		ts, _ := ILanzouEncrypt(strconv.FormatInt(now, 10))
		auth, _ := ILanzouEncrypt(fmt.Sprintf("%s|%d", rawID, now))
		u := fmt.Sprintf("https://apix.ilanzou.com/unproved/file/redirect?downloadId=%s&enable=1&devType=6&uuid=%s&timestamp=%s&auth=%s&shareId=%s",
			url.QueryEscape(dlID), url.QueryEscape(item.ShareToken), url.QueryEscape(ts), url.QueryEscape(auth), url.QueryEscape(item.ShareID))
		final := r.expandRedirect(ctx, u, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://www.ilanzou.com/"})
		return final, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://www.ilanzou.com/"}, nil

	case "guangya":
		raw, _ := json.Marshal(map[string]any{"fileId": item.ID, "accessToken": item.ShareToken})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.guangyapan.com/userres/v1/get_share_download_url", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Referer", "https://www.guangyapan.com/")
		resp, err := r.Client.Do(req)
		if err != nil {
			return "", nil, err
		}
		defer resp.Body.Close()
		var gr struct {
			Code json.Number `json:"code"`
			Data struct {
				SignedURL   string `json:"signedURL"`
				DownloadURL string `json:"downloadUrl"`
				URL         string `json:"url"`
			} `json:"data"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&gr); err != nil {
			return "", nil, err
		}
		if gr.Code.String() == "207" {
			return "", nil, fmt.Errorf("该光鸭分享文件受限，需登录账号转存后下载")
		}
		dl := gr.Data.SignedURL
		if dl == "" {
			dl = gr.Data.DownloadURL
		}
		if dl == "" {
			dl = gr.Data.URL
		}
		if dl == "" {
			return "", nil, fmt.Errorf("光鸭未返回有效下载地址")
		}
		return dl, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://www.guangyapan.com/"}, nil

	case "c139":
		if strings.TrimSpace(item.ShareID) != "" {
			return r.resolveC139ShareDownload(ctx, cookie, item)
		}
		bodyMap := map[string]any{"fileId": item.ID}
		raw, _ := json.Marshal(bodyMap)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://personal-kd-njs.yun.139.com/hcy/file/getDownloadUrl", bytes.NewReader(raw))
		applyC139CloudHeaders(req, string(raw), cookie)
		resp, err := r.Client.Do(req)
		if err != nil {
			return "", nil, err
		}
		defer resp.Body.Close()
		var cr struct {
			Data struct {
				URL string `json:"url"`
			} `json:"data"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&cr); err != nil || cr.Data.URL == "" {
			return "", nil, fmt.Errorf("139 云盘取链失败")
		}
		return cr.Data.URL, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://yun.139.com/"}, nil

	case "lanzou":
		if item.URL != "" && (strings.HasPrefix(item.URL, "http://") || strings.HasPrefix(item.URL, "https://")) && !isLanzouSharePageURL(item.URL) && item.ShareID == "" {
			return item.URL, item.Headers, nil
		}
		if strings.TrimSpace(item.ShareID) != "" {
			pageURL := strings.TrimSpace(item.Path)
			if !strings.HasPrefix(pageURL, "http") {
				if strings.HasPrefix(item.URL, "http") {
					pageURL = item.URL
				} else {
					pageURL = "https://www.lanzoux.com/" + strings.TrimPrefix(item.ID, "f:")
				}
			}
			jar := lanzouCookieJar{}
			html, finalURL, err := r.fetchLanzouPageFollowing(ctx, pageURL, jar)
			if err != nil {
				return "", nil, err
			}
			if item.ShareToken != "" && isLanzouLockedPage(html) {
				if unlocked := r.unlockLanzouSharePage(ctx, pageURL, item.ShareToken, jar); unlocked != "" {
					html = unlocked
				}
			}
			u, _ := url.Parse(finalURL)
			origin := u.Scheme + "://" + u.Host
			dl, _, _, err := r.resolveLanzouFilePage(ctx, origin, finalURL, html, item.ShareToken, jar)
			if err != nil {
				return "", nil, err
			}
			return dl, map[string]string{"User-Agent": uaChromeDesktop, "Referer": origin + "/"}, nil
		}
		if strings.TrimSpace(cookie) == "" {
			return "", nil, fmt.Errorf("请先登录蓝奏云账号")
		}
		uid, vei, err := r.fetchLanzouLoginParams(ctx, cookie)
		if err != nil {
			return "", nil, err
		}
		fileID := strings.TrimPrefix(strings.TrimSpace(item.ID), "f:")
		if fileID == "" {
			return "", nil, fmt.Errorf("蓝奏文件缺少 id")
		}
		res, err := r.lanzouDoupload(ctx, cookie, uid, vei, url.Values{"task": {"22"}, "file_id": {fileID}}, false)
		if err != nil {
			return "", nil, err
		}
		info, _ := res["info"].(map[string]any)
		if info == nil {
			return "", nil, fmt.Errorf("蓝奏未返回分享链接")
		}
		fID, _ := info["f_id"].(string)
		baseDomain, _ := info["is_newd"].(string)
		pwd, _ := info["pwd"].(string)
		onof := strings.ToLower(strings.TrimSpace(fmt.Sprint(info["onof"])))
		if onof == "0" || onof == "false" {
			pwd = ""
		}
		shareURL := strings.TrimRight(baseDomain, "/") + "/" + strings.TrimLeft(fID, "/")
		if fID == "" || baseDomain == "" {
			return "", nil, fmt.Errorf("蓝奏未返回有效分享地址")
		}
		items, _, err := r.resolveLanzouShare(ctx, &ParsedLink{
			Kind:     KindShare,
			Platform: "lanzou",
			ShareID:  strings.TrimLeft(fID, "/"),
			Password: pwd,
			RawURL:   shareURL,
		})
		if err != nil {
			return "", nil, err
		}
		if len(items) == 0 || items[0].URL == "" {
			return "", nil, fmt.Errorf("蓝奏个人网盘取链失败")
		}
		return items[0].URL, items[0].Headers, nil

	case "xunlei":
		xc := parseXunleiCred(cookie)
		fileID := item.ID
		// 分享文件先自动转存到个人网盘再取直链
		if item.ShareID != "" && item.ShareToken != "" {
			restCap := xc.CaptchaToken
			if restCap == "" {
				restCap = r.initXunleiCaptchaForCred(ctx, xc, "POST:/drive/v1/share/restore")
			}
			restBody, _ := json.Marshal(map[string]any{
				"share_id":          item.ShareID,
				"pass_code_token":   item.ShareToken,
				"parent_id":         "",
				"ancestor_ids":      []string{},
				"file_ids":          []string{item.ID},
				"specify_parent_id": false,
			})
			rReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api-pan.xunlei.com/drive/v1/share/restore", bytes.NewReader(restBody))
			rReq.Header.Set("Content-Type", "application/json")
			applyXunleiHeaders(rReq, xc, restCap)
			if rResp, rerr := r.Client.Do(rReq); rerr == nil {
				var rr struct {
					FileID string `json:"file_id"`
					Params struct {
						TraceFileIDs string `json:"trace_file_ids"`
					} `json:"params"`
				}
				_ = json.NewDecoder(io.LimitReader(rResp.Body, 1<<20)).Decode(&rr)
				rResp.Body.Close()
				if rr.Params.TraceFileIDs != "" {
					var tm map[string]string
					if json.Unmarshal([]byte(rr.Params.TraceFileIDs), &tm) == nil && tm[item.ID] != "" {
						fileID = tm[item.ID]
					}
				} else if rr.FileID != "" {
					fileID = rr.FileID
				}
			}
		}
		capTok := xc.CaptchaToken
		if capTok == "" {
			capTok = r.initXunleiCaptchaForCred(ctx, xc, "GET:/drive/v1/files/"+fileID)
		}
		u := fmt.Sprintf("https://api-pan.xunlei.com/drive/v1/files/%s?_magic=2021&usage=PLAY", url.PathEscape(fileID))
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		applyXunleiHeaders(req, xc, capTok)
		resp, err := r.Client.Do(req)
		if err != nil {
			return "", nil, err
		}
		defer resp.Body.Close()
		var xr struct {
			WebContentLink string `json:"web_content_link"`
			Links          map[string]struct {
				URL string `json:"url"`
			} `json:"links"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&xr); err != nil {
			return "", nil, err
		}
		dl := xr.Links["application/octet-stream"].URL
		if dl == "" {
			dl = xr.WebContentLink
		}
		if dl == "" {
			return "", nil, fmt.Errorf("迅雷未返回文件直链")
		}
		return dl, map[string]string{"User-Agent": xunleiAppUA}, nil
	case "aliyun", "tianyi", "pikpak", "weiyun", "wopan", "ctfile":
		return r.resolveExternalDriveDownload(ctx, cookie, item)
	}
	return "", nil, fmt.Errorf("当前项目没有可直接下载的直链")
}

// CreateFolder 在个人网盘中新建目录（夸克 / 百度 / 115 / 139 / 光鸭 / 迅雷）。
func (r *Resolver) CreateFolder(ctx context.Context, platform, cookie, parentID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("目录名称不能为空")
	}
	switch platform {
	case "quark":
		pdir := parentID
		if pdir == "" {
			pdir = "0"
		}
		raw, _ := json.Marshal(map[string]any{"pdir_fid": pdir, "file_name": name, "dir_path": "", "dir_init_lock": false})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://drive-pc.quark.cn/1/clouddrive/file?pr=ucpro&fr=pc", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("夸克新建目录失败（HTTP %d）", resp.StatusCode)
		}
		return nil
	case "baidu":
		pdir := strings.TrimRight(parentID, "/")
		fullPath := pdir + "/" + name
		form := url.Values{}
		form.Set("path", fullPath)
		form.Set("isdir", "1")
		form.Set("size", "0")
		form.Set("block_list", "[]")
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://pan.baidu.com/api/create?a=commit&channel=chunlei&web=1&app_id=250528&clienttype=0", strings.NewReader(form.Encode()))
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
			return fmt.Errorf("百度新建目录失败（errno=%d %s）", br.Errno, BaiduErrnoHint(br.Errno))
		}
		return nil
	case "pan115":
		pid := parentID
		if pid == "" {
			pid = "0"
		}
		form := url.Values{}
		form.Set("pid", pid)
		form.Set("cname", name)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://webapi.115.com/files/add", strings.NewReader(form.Encode()))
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
			return fmt.Errorf("115 新建目录失败：%s", pr.Error)
		}
		return nil
	case "lanzou":
		pid := strings.TrimPrefix(strings.TrimSpace(parentID), "d:")
		if pid == "" {
			pid = "-1"
		}
		uid, vei, err := r.fetchLanzouLoginParams(ctx, cookie)
		if err != nil {
			return err
		}
		_, err = r.lanzouDoupload(ctx, cookie, uid, vei, url.Values{
			"task":               {"2"},
			"parent_id":          {pid},
			"folder_name":        {name},
			"folder_description": {""},
		}, false)
		return err
	default:
		return fmt.Errorf("%s 新建目录暂未支持", platform)
	}
}

// DeleteDriveItems 删除个人网盘文件/目录（夸克 / 百度 / 115）。
func (r *Resolver) DeleteDriveItems(ctx context.Context, platform, cookie string, items []ResolvedItem) error {
	if len(items) == 0 {
		return nil
	}
	switch platform {
	case "quark":
		fids := make([]string, 0, len(items))
		for _, it := range items {
			fids = append(fids, it.ID)
		}
		raw, _ := json.Marshal(map[string]any{"action_type": 2, "filelist": fids, "exclude_fids": []string{}})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://drive-pc.quark.cn/1/clouddrive/file/delete?pr=ucpro&fr=pc", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("夸克删除失败（HTTP %d）", resp.StatusCode)
		}
		return nil
	case "baidu":
		paths := make([]string, 0, len(items))
		for _, it := range items {
			if it.Path != "" {
				paths = append(paths, it.Path)
			}
		}
		rawPaths, _ := json.Marshal(paths)
		form := url.Values{}
		form.Set("filelist", string(rawPaths))
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://pan.baidu.com/api/filemanager?async=2&onnest=fail&opera=delete&newVerify=1&clienttype=0&app_id=250528&web=1", strings.NewReader(form.Encode()))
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
			return fmt.Errorf("百度删除失败（errno=%d %s）", br.Errno, BaiduErrnoHint(br.Errno))
		}
		return nil
	case "pan115":
		form := url.Values{}
		for i, it := range items {
			form.Set(fmt.Sprintf("fid[%d]", i), it.ID)
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://webapi.115.com/rb/delete", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Cookie", cookie)
		req.Header.Set("Referer", "https://115.com/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		return nil
	case "lanzou":
		uid, vei, err := r.fetchLanzouLoginParams(ctx, cookie)
		if err != nil {
			return err
		}
		for _, it := range items {
			if it.IsDir || strings.HasPrefix(it.ID, "d:") {
				if _, err := r.lanzouDoupload(ctx, cookie, uid, vei, url.Values{"task": {"3"}, "folder_id": {strings.TrimPrefix(it.ID, "d:")}}, false); err != nil {
					return err
				}
			} else {
				if _, err := r.lanzouDoupload(ctx, cookie, uid, vei, url.Values{"task": {"6"}, "file_id": {strings.TrimPrefix(it.ID, "f:")}}, false); err != nil {
					return err
				}
			}
		}
		return nil
	case "c139":
		fids := make([]string, 0, len(items))
		for _, it := range items {
			if strings.TrimSpace(it.ID) != "" {
				fids = append(fids, it.ID)
			}
		}
		if len(fids) == 0 {
			return nil
		}
		return r.c139PermanentDelete(ctx, cookie, fids)
	default:
		return fmt.Errorf("%s 批量删除暂未支持", platform)
	}
}

func (r *Resolver) c139PermanentDelete(ctx context.Context, cookie string, fileIDs []string) error {
	raw, _ := json.Marshal(map[string]any{"fileIds": fileIDs})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://personal-kd-njs.yun.139.com/hcy/file/batchDelete", bytes.NewReader(raw))
	applyC139CloudHeaders(req, string(raw), cookie)
	resp, err := r.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("139 彻底删除失败（HTTP %d）", resp.StatusCode)
	}
	var out struct {
		Success bool   `json:"success"`
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
	if !out.Success && out.Code != "" && out.Code != "0000" {
		return fmt.Errorf("139 彻底删除失败（%s: %s）", out.Code, out.Message)
	}
	return nil
}

// EmptyDriveRecycleBin 清空个人网盘回收站并释放配额（当前支持 139 移动云盘）。
func (r *Resolver) EmptyDriveRecycleBin(ctx context.Context, platform, cookie string) (int, error) {
	if strings.TrimSpace(cookie) == "" {
		return 0, fmt.Errorf("未登录")
	}
	if platform != "c139" {
		return 0, fmt.Errorf("%s 清空回收站暂未支持", platform)
	}
	var allIDs []string
	var cursor any = nil
	for page := 0; page < 20; page++ {
		raw, _ := json.Marshal(map[string]any{
			"pageInfo": map[string]any{
				"pageSize":   100,
				"pageCursor": cursor,
			},
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://personal-kd-njs.yun.139.com/hcy/recyclebin/list", bytes.NewReader(raw))
		applyC139CloudHeaders(req, string(raw), cookie)
		resp, err := r.Client.Do(req)
		if err != nil {
			return 0, err
		}
		var out struct {
			Success bool   `json:"success"`
			Code    string `json:"code"`
			Message string `json:"message"`
			Data    struct {
				Items []struct {
					FileID string `json:"fileId"`
				} `json:"items"`
				NextPageCursor string `json:"nextPageCursor"`
			} `json:"data"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&out)
		resp.Body.Close()
		if !out.Success && out.Code != "" && out.Code != "0000" {
			return 0, fmt.Errorf("读取 139 回收站失败（%s: %s）", out.Code, out.Message)
		}
		if len(out.Data.Items) == 0 {
			break
		}
		for _, it := range out.Data.Items {
			if strings.TrimSpace(it.FileID) != "" {
				allIDs = append(allIDs, it.FileID)
			}
		}
		if out.Data.NextPageCursor == "" || out.Data.NextPageCursor == cursor {
			break
		}
		cursor = out.Data.NextPageCursor
	}
	if len(allIDs) == 0 {
		return 0, nil
	}
	for i := 0; i < len(allIDs); i += 100 {
		end := i + 100
		if end > len(allIDs) {
			end = len(allIDs)
		}
		if err := r.c139PermanentDelete(ctx, cookie, allIDs[i:end]); err != nil {
			return i, err
		}
	}
	return len(allIDs), nil
}

// FetchQuota 拉取个人网盘容量配额（夸克 / 百度 / 115）。
func (r *Resolver) FetchQuota(ctx context.Context, platform, cookie string) (*QuotaInfo, error) {
	if strings.TrimSpace(cookie) == "" {
		return nil, fmt.Errorf("未登录")
	}
	switch platform {
	case "quark":
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://drive-pc.quark.cn/1/clouddrive/member?pr=ucpro&fr=pc&fetch_subscribe=true&_ch=home", nil)
		req.Header.Set("Cookie", cookie)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var qr struct {
			Data struct {
				UseCapacity   int64 `json:"use_capacity"`
				TotalCapacity int64 `json:"total_capacity"`
			} `json:"data"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&qr); err != nil {
			return nil, err
		}
		return &QuotaInfo{UsedBytes: qr.Data.UseCapacity, TotalBytes: qr.Data.TotalCapacity}, nil
	case "baidu":
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://pan.baidu.com/api/quota?checkfree=1&checkexpire=1", nil)
		req.Header.Set("Cookie", cookie)
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var br struct {
			Used  int64 `json:"used"`
			Total int64 `json:"total"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&br); err != nil {
			return nil, err
		}
		return &QuotaInfo{UsedBytes: br.Used, TotalBytes: br.Total}, nil
	case "pan115":
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://webapi.115.com/files/index_info?count_space_nums=1", nil)
		req.Header.Set("Cookie", cookie)
		req.Header.Set("Referer", "https://115.com/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var pr struct {
			Data struct {
				SpaceInfo struct {
					AllUse struct {
						Size int64 `json:"size"`
					} `json:"all_use"`
					AllTotal struct {
						Size int64 `json:"size"`
					} `json:"all_total"`
				} `json:"space_info"`
			} `json:"data"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&pr); err != nil {
			return nil, err
		}
		return &QuotaInfo{UsedBytes: pr.Data.SpaceInfo.AllUse.Size, TotalBytes: pr.Data.SpaceInfo.AllTotal.Size}, nil
	}
	return nil, nil
}
