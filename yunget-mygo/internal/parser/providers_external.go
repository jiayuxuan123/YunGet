package parser

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	uaMobileAndroid = "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"
	pikpakWebCID    = "YUMx5nI8ZU8Ap8pm"
	pikpakWebVer    = "2.0.0"
	pikpakWebPkg    = "mypikpak.com"
	pikpakWebTS     = "1792067577543"
	pikpakAppCID    = "YNxT9w7GMdWvEOKa"
	pikpakAppSec    = "dbw2OtmVEeuUvIptb1Coyg"
	pikpakAppVer    = "1.21.0"
	pikpakAppPkg    = "com.pikcloud.pikpak"
	pikpakAppUA     = "ANDROID-com.pikcloud.pikpak/1.21.0"

	wopanAppCID = "1001000021"
	wopanAppSec = "XFmi9GS2hzk98jGX"
	wopanWebCID = "1001000035"
	wopanWebSec = "iELf0UL07o6I8eRK"
	wopanAESIV  = "wNSOYIB1k1DjY5lA"
)

var (
	pikpakWebSalts = []string{
		"C9qPpZLN8ucRTaTiUMWYS9cQvWOE", "+r6CQVxjzJV6LCV", "F", "pFJRC",
		"9WXYIDGrwTCz2OiVlgZa90qpECPD6olt", "/750aCr4lm/Sly/c", "RB+DT/gZCrbV", "",
		"CyLsf7hdkIRxRm215hl", "7xHvLi2tOYP0Y92b", "ZGTXXxu8E/MIWaEDB+Sm/", "1UI3",
		"E7fP5Pfijd+7K+t6Tg/NhuLq0eEUVChpJSkrKxpO", "ihtqpG6FMt65+Xk+tWUH2", "NhXXU9rg4XXdzo7u5o",
	}
	pikpakAppSalts = []string{
		"", "E32cSkYXC2bciKJGxRsE8ZgwmH/YwkvpD6/O9guSOa2irCwciH4xPHaH", "QtqgfMgHP2TFl",
		"zOKgHT56L7nIzFzDpUGhpWFrgP53m3G6ML", "S", "THxpsktzfFXizUv7DK1y/N7NZ1WhayViluBEvAJJ8bA1Wr6",
		"y9PXH3xGUhG/zQI8CaapRw2LhldCaFM9CRlKpZXJvj+pifu", "+RaaG7T8FRTI4cP019N5y9ofLyHE9ySFUr",
		"6Pf1l8UTeuzYldGtb/d",
	}

	aliyunSessMu sync.Mutex
	aliyunSessAt = map[string]time.Time{}

	ctfileV4Mu    sync.Mutex
	ctfileV4Cache = map[string]ctfileV4Token{}
)

type ctfileV4Token struct {
	Token     string
	ExpiresAt time.Time
}

func randomHex32() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func extractJWTClaim(tok, claim string) string {
	parts := strings.Split(strings.TrimSpace(tok), ".")
	if len(parts) < 2 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	if s, ok := m[claim].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

// =========================================================================
// 纯 Go secp256k1 + RFC6979 low-s ECDSA（阿里云盘设备签名）
// =========================================================================
var (
	secpP, _    = new(big.Int).SetString("FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFEFFFFFC2F", 16)
	secpN, _    = new(big.Int).SetString("FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFEBAAEDCE6AF48A03BBFD25E8CD0364141", 16)
	secpHalfN   = new(big.Int).Rsh(secpN, 1)
	secpGX, _   = new(big.Int).SetString("79BE667EF9DCBBAC55A06295CE870B07029BFCDB2DCE28D959F2815B16F81798", 16)
	secpGY, _   = new(big.Int).SetString("483ADA7726A3C4655DA4FBFC0E1108A8FD17B448A68554199C47D08FFB10D4B8", 16)
	secpTwo     = big.NewInt(2)
	secpThree   = big.NewInt(3)
	aliyunAppID = "5dde4e1bdf9e4966b387ba58f4b3fdc3"
)

type secpPoint struct{ x, y *big.Int }

func secpAdd(p1, p2 secpPoint) secpPoint {
	if p1.x == nil {
		return p2
	}
	if p2.x == nil {
		return p1
	}
	if p1.x.Cmp(p2.x) == 0 {
		if p1.y.Cmp(p2.y) == 0 && p1.y.Sign() != 0 {
			return secpDbl(p1)
		}
		return secpPoint{}
	}
	dx := new(big.Int).Sub(p2.x, p1.x)
	dx.Mod(dx, secpP)
	dy := new(big.Int).Sub(p2.y, p1.y)
	dy.Mod(dy, secpP)
	inv := new(big.Int).ModInverse(dx, secpP)
	lam := new(big.Int).Mul(dy, inv)
	lam.Mod(lam, secpP)
	x3 := new(big.Int).Mul(lam, lam)
	x3.Sub(x3, p1.x).Sub(x3, p2.x).Mod(x3, secpP)
	y3 := new(big.Int).Sub(p1.x, x3)
	y3.Mul(lam, y3).Sub(y3, p1.y).Mod(y3, secpP)
	return secpPoint{x3, y3}
}

func secpDbl(p secpPoint) secpPoint {
	if p.x == nil || p.y.Sign() == 0 {
		return secpPoint{}
	}
	num := new(big.Int).Mul(secpThree, p.x)
	num.Mul(num, p.x).Mod(num, secpP)
	den := new(big.Int).Mul(secpTwo, p.y)
	den.Mod(den, secpP)
	lam := new(big.Int).Mul(num, new(big.Int).ModInverse(den, secpP))
	lam.Mod(lam, secpP)
	x3 := new(big.Int).Mul(lam, lam)
	x3.Sub(x3, new(big.Int).Mul(secpTwo, p.x)).Mod(x3, secpP)
	y3 := new(big.Int).Sub(p.x, x3)
	y3.Mul(lam, y3).Sub(y3, p.y).Mod(y3, secpP)
	return secpPoint{x3, y3}
}

func secpMul(base secpPoint, k *big.Int) secpPoint {
	res := secpPoint{}
	addend := base
	for i := 0; i < k.BitLen(); i++ {
		if k.Bit(i) == 1 {
			res = secpAdd(res, addend)
		}
		addend = secpDbl(addend)
	}
	return res
}

func bigInt32(v *big.Int) []byte {
	out := make([]byte, 32)
	b := v.Bytes()
	if len(b) > 32 {
		b = b[len(b)-32:]
	}
	copy(out[32-len(b):], b)
	return out
}

func hmacSHA256Bytes(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

func rfc6979K(d *big.Int, digest []byte) *big.Int {
	xBytes := bigInt32(d)
	z := new(big.Int).SetBytes(digest)
	z.Mod(z, secpN)
	h1 := bigInt32(z)
	v := bytes.Repeat([]byte{0x01}, 32)
	k := make([]byte, 32)
	buf := make([]byte, 0, 97)
	buf = append(buf, v...)
	buf = append(buf, 0x00)
	buf = append(buf, xBytes...)
	buf = append(buf, h1...)
	k = hmacSHA256Bytes(k, buf)
	v = hmacSHA256Bytes(k, v)
	buf = buf[:0]
	buf = append(buf, v...)
	buf = append(buf, 0x01)
	buf = append(buf, xBytes...)
	buf = append(buf, h1...)
	k = hmacSHA256Bytes(k, buf)
	v = hmacSHA256Bytes(k, v)
	for {
		v = hmacSHA256Bytes(k, v)
		cand := new(big.Int).SetBytes(v)
		if cand.Sign() > 0 && cand.Cmp(secpN) < 0 {
			return cand
		}
		k = hmacSHA256Bytes(k, append(append([]byte(nil), v...), 0x00))
		v = hmacSHA256Bytes(k, v)
	}
}

func aliyunSign(privHex, deviceID, userID string, nonce int) (sigHex, pubHex string) {
	d, ok := new(big.Int).SetString(privHex, 16)
	if !ok || d.Sign() <= 0 || d.Cmp(secpN) >= 0 {
		h := sha256.Sum256([]byte("yunget-aliyun:" + deviceID + ":" + userID))
		d = new(big.Int).SetBytes(h[:])
		d.Mod(d, secpN)
		if d.Sign() == 0 {
			d = big.NewInt(1)
		}
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%s:%s:%d", aliyunAppID, deviceID, userID, nonce)))
	z := new(big.Int).SetBytes(sum[:])
	z.Mod(z, secpN)
	k := rfc6979K(d, sum[:])
	g := secpPoint{secpGX, secpGY}
	rp := secpMul(g, k)
	r := new(big.Int).Mod(rp.x, secpN)
	kInv := new(big.Int).ModInverse(k, secpN)
	s := new(big.Int).Mul(r, d)
	s.Add(s, z).Mod(s, secpN).Mul(s, kInv).Mod(s, secpN)
	rec := 0
	if rp.y.Bit(0) == 1 {
		rec |= 1
	}
	if rp.x.Cmp(secpN) >= 0 {
		rec |= 2
	}
	if s.Cmp(secpHalfN) > 0 {
		s = new(big.Int).Sub(secpN, s)
		rec ^= 1
	}
	pub := secpMul(g, d)
	pubHex = "04" + hex.EncodeToString(bigInt32(pub.x)) + hex.EncodeToString(bigInt32(pub.y))
	sigHex = hex.EncodeToString(bigInt32(r)) + hex.EncodeToString(bigInt32(s)) + fmt.Sprintf("%02x", rec)
	return sigHex, pubHex
}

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
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://auth.aliyundrive.com/v2/account/token", bytes.NewReader(body))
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

func (r *Resolver) ensureAliyunDeviceSession(ctx context.Context, accessToken, userID, deviceID, privHex string, force bool) {
	if accessToken == "" || userID == "" {
		return
	}
	key := userID + ":" + deviceID
	aliyunSessMu.Lock()
	last := aliyunSessAt[key]
	aliyunSessMu.Unlock()
	if !force && time.Since(last) < 25*time.Minute {
		return
	}
	sig, pub := aliyunSign(privHex, deviceID, userID, 0)
	body, _ := json.Marshal(map[string]any{
		"deviceName": "Chrome浏览器",
		"modelName":  "Windows网页版",
		"pubKey":     pub,
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.alipan.com/users/v1/users/device/create_session", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("User-Agent", uaChromeDesktop)
	req.Header.Set("Origin", "https://www.alipan.com")
	req.Header.Set("Referer", "https://www.alipan.com/")
	req.Header.Set("X-Device-Id", deviceID)
	req.Header.Set("X-Signature", sig)
	req.Header.Set("X-Canary", "client=web,app=adrive,version=v6.8.12")
	resp, err := r.Client.Do(req)
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			aliyunSessMu.Lock()
			aliyunSessAt[key] = time.Now()
			aliyunSessMu.Unlock()
		}
	}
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
			if resp.StatusCode == 401 && rt != "" {
				resp.Body.Close()
				if nat, ndrv, rerr := r.refreshAliyunToken(ctx, rt); rerr == nil {
					at = nat
					if ndrv != "" {
						drv = ndrv
					}
				}
			} else {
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
	}
	if drv == "" {
		return "", "", fmt.Errorf("未能获取阿里云盘 drive_id，请检查 Token 是否过期")
	}
	return at, drv, nil
}

func (r *Resolver) aliyunSignedPost(ctx context.Context, endpoint, secret string, body map[string]any, canary string) (map[string]any, int, error) {
	at, rt, _ := parseAliyunSession(secret)
	if at == "" && rt != "" {
		var err error
		at, _, err = r.refreshAliyunToken(ctx, rt)
		if err != nil {
			return nil, 0, err
		}
	}
	uid := extractJWTClaim(at, "sub")
	devID := md5Hex("yunget-alipan:" + uid)
	privSum := sha256.Sum256([]byte("yunget-alipan-priv:" + uid))
	privHex := hex.EncodeToString(privSum[:])
	r.ensureAliyunDeviceSession(ctx, at, uid, devID, privHex, false)

	payload, _ := json.Marshal(body)
	for attempt := 0; attempt < 2; attempt++ {
		sig, _ := aliyunSign(privHex, devID, uid, 0)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+at)
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Origin", "https://www.alipan.com")
		req.Header.Set("Referer", "https://www.alipan.com/")
		req.Header.Set("X-Canary", canary)
		if uid != "" {
			req.Header.Set("X-Device-Id", devID)
			req.Header.Set("X-Signature", sig)
		}
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, 0, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		code, _ := out["code"].(string)
		if (resp.StatusCode == 401 || code == "AccessTokenInvalid" || code == "AccessTokenExpired") && attempt == 0 && rt != "" {
			if nat, _, rerr := r.refreshAliyunToken(ctx, rt); rerr == nil {
				at = nat
				uid = extractJWTClaim(at, "sub")
				r.ensureAliyunDeviceSession(ctx, at, uid, devID, privHex, true)
				continue
			}
		}
		if attempt == 0 && (code == "DeviceSessionSignatureInvalid" || code == "UserDeviceOffline" || code == "DeviceSessionNotFound" || code == "SignatureInvalid" || code == "InvalidDeviceSession") {
			r.ensureAliyunDeviceSession(ctx, at, uid, devID, privHex, true)
			continue
		}
		return out, resp.StatusCode, nil
	}
	return nil, 401, fmt.Errorf("阿里云盘认证已失效，请重新登录")
}

// =========================================================================
// PikPak 会话 + 15/9 盐链 captcha/init + 自动续期
// =========================================================================
type pikpakCred struct {
	AccessToken  string
	RefreshToken string
	ClientID     string
	DeviceID     string
	CaptchaToken string
	UserID       string
}

func parsePikPakCred(secret string) pikpakCred {
	trimmed := strings.TrimSpace(secret)
	c := pikpakCred{ClientID: pikpakWebCID}
	var m map[string]any
	if json.Unmarshal([]byte(trimmed), &m) == nil && m != nil {
		getS := func(keys ...string) string {
			for _, k := range keys {
				if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
					return strings.TrimSpace(v)
				}
			}
			return ""
		}
		c.AccessToken = getS("access_token", "accessToken")
		c.RefreshToken = getS("refresh_token", "refreshToken")
		if v := getS("client_id", "clientId"); v != "" {
			c.ClientID = v
		}
		c.DeviceID = getS("device_id", "deviceId")
		c.CaptchaToken = getS("captcha_token", "captchaToken")
		c.UserID = getS("sub", "user_id")
	} else if trimmed != "" {
		if strings.Count(trimmed, ".") == 2 {
			c.AccessToken = strings.TrimSpace(strings.TrimPrefix(trimmed, "Bearer "))
		} else {
			c.RefreshToken = trimmed
		}
	}
	if c.UserID == "" && c.AccessToken != "" {
		c.UserID = extractJWTClaim(c.AccessToken, "sub")
	}
	if c.DeviceID == "" {
		seed := c.UserID
		if seed == "" {
			seed = c.AccessToken
		}
		if seed == "" {
			seed = c.RefreshToken
		}
		c.DeviceID = md5Hex("yunget-pikpak:" + seed)
	}
	return c
}

func (r *Resolver) pikpakInitCaptcha(ctx context.Context, c pikpakCred, action string) (string, error) {
	web := c.ClientID == pikpakWebCID
	ts := pikpakWebTS
	ver := pikpakWebVer
	pkg := pikpakWebPkg
	salts := pikpakWebSalts
	redir := "https://mypikpak.com/loading"
	if !web {
		ts = strconv.FormatInt(time.Now().UnixMilli(), 10)
		ver = pikpakAppVer
		pkg = pikpakAppPkg
		salts = pikpakAppSalts
		redir = "https://api.mypikpak.com/v1/auth/callback"
	}
	sign := c.ClientID + ver + pkg + c.DeviceID + ts
	for _, s := range salts {
		sign = md5Hex(sign + s)
	}
	body, _ := json.Marshal(map[string]any{
		"client_id":     c.ClientID,
		"device_id":     c.DeviceID,
		"action":        action,
		"captcha_token": c.CaptchaToken,
		"meta": map[string]any{
			"captcha_sign":   "1." + sign,
			"user_id":        c.UserID,
			"package_name":   pkg,
			"client_version": ver,
			"timestamp":      ts,
		},
		"redirect_uri": redir,
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://user.mypikpak.com/v1/shield/captcha/init", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Device-Id", c.DeviceID)
	req.Header.Set("X-Client-Id", c.ClientID)
	if web {
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Origin", "https://mypikpak.com")
		req.Header.Set("Referer", "https://mypikpak.com/")
		req.Header.Set("X-Sdk-Version", "8.1.4")
		req.Header.Set("X-Protocol-Version", "301")
	} else {
		req.Header.Set("User-Agent", pikpakAppUA)
	}
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		CaptchaToken string `json:"captcha_token"`
		URL          string `json:"url"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
	if out.URL != "" {
		return "", fmt.Errorf("PikPak 需要安全验证，请在网页登录后重试")
	}
	if out.CaptchaToken == "" {
		return "", fmt.Errorf("PikPak 验证码初始化失败（HTTP %d）", resp.StatusCode)
	}
	return out.CaptchaToken, nil
}

func (r *Resolver) pikpakRefresh(ctx context.Context, c pikpakCred) (string, string, error) {
	if c.RefreshToken == "" {
		return "", "", fmt.Errorf("PikPak 缺少 refresh_token")
	}
	m := map[string]any{
		"client_id":     c.ClientID,
		"grant_type":    "refresh_token",
		"refresh_token": c.RefreshToken,
	}
	if c.ClientID == pikpakAppCID {
		m["client_secret"] = pikpakAppSec
	}
	body, _ := json.Marshal(m)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://user.mypikpak.com/v1/auth/token", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Device-Id", c.DeviceID)
	req.Header.Set("X-Client-Id", c.ClientID)
	req.Header.Set("User-Agent", uaChromeDesktop)
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var out struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || out.AccessToken == "" {
		return "", "", fmt.Errorf("PikPak 刷新 Token 失败（HTTP %d）", resp.StatusCode)
	}
	rt := out.RefreshToken
	if rt == "" {
		rt = c.RefreshToken
	}
	return out.AccessToken, rt, nil
}

func (r *Resolver) pikpakGetJSON(ctx context.Context, c *pikpakCred, endpoint, action string) (map[string]any, error) {
	if c.AccessToken == "" && c.RefreshToken != "" {
		if at, rt, err := r.pikpakRefresh(ctx, *c); err == nil {
			c.AccessToken = at
			c.RefreshToken = rt
			if c.UserID == "" {
				c.UserID = extractJWTClaim(at, "sub")
			}
		}
	}
	refreshedAuth := false
	refreshedCap := false
	web := c.ClientID == pikpakWebCID
	for attempt := 0; attempt < 3; attempt++ {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		req.Header.Set("X-Device-Id", c.DeviceID)
		req.Header.Set("X-Client-Id", c.ClientID)
		if web {
			req.Header.Set("User-Agent", uaChromeDesktop)
			req.Header.Set("Origin", "https://mypikpak.com")
			req.Header.Set("Referer", "https://mypikpak.com/")
			req.Header.Set("X-Sdk-Version", "8.1.4")
			req.Header.Set("X-Protocol-Version", "301")
		} else {
			req.Header.Set("User-Agent", pikpakAppUA)
		}
		if c.AccessToken != "" {
			req.Header.Set("Authorization", "Bearer "+c.AccessToken)
		}
		if c.CaptchaToken != "" {
			req.Header.Set("X-Captcha-Token", c.CaptchaToken)
		}
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		errKey, _ := out["error"].(string)
		errCode := 0
		if f, ok := out["error_code"].(float64); ok {
			errCode = int(f)
		}
		if (resp.StatusCode == 401 || errCode == 4126 || errKey == "unauthenticated") && !refreshedAuth && c.RefreshToken != "" {
			refreshedAuth = true
			if at, rt, rerr := r.pikpakRefresh(ctx, *c); rerr == nil {
				c.AccessToken = at
				c.RefreshToken = rt
				continue
			}
		}
		if (errKey == "captcha_required" || errKey == "captcha_invalid" || errKey == "captcha_token_invalid") && !refreshedCap {
			refreshedCap = true
			capTok, cerr := r.pikpakInitCaptcha(ctx, *c, action)
			if cerr != nil {
				return nil, cerr
			}
			c.CaptchaToken = capTok
			continue
		}
		if resp.StatusCode == 401 || errCode == 4126 || errKey == "unauthenticated" {
			return nil, fmt.Errorf("PikPak 登录已过期，请重新登录")
		}
		if resp.StatusCode >= 400 || errCode != 0 || errKey != "" {
			desc, _ := out["error_description"].(string)
			if desc == "" {
				desc = errKey
			}
			return nil, fmt.Errorf("PikPak 请求失败（%s HTTP %d）", desc, resp.StatusCode)
		}
		return out, nil
	}
	return nil, fmt.Errorf("PikPak 请求失败，请重新登录")
}

// =========================================================================
// 联通沃盘：完整 AES-128-CBC + MD5 header.sign + H5 1001000035 协议
// =========================================================================
func extractWopanCred(secret string) (token, cookie string) {
	t, _, _, ck := parseWopanSession(secret)
	return t, ck
}

func parseWopanSession(secret string) (token, refreshToken, clientID, cookie string) {
	trimmed := strings.TrimSpace(secret)
	clientID = wopanWebCID
	if trimmed == "" {
		return
	}
	var m map[string]any
	if json.Unmarshal([]byte(trimmed), &m) == nil && m != nil {
		for _, k := range []string{"accessToken", "access_token", "psToken", "wo_token", "token"} {
			if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
				token = strings.TrimSpace(v)
				break
			}
		}
		for _, k := range []string{"refreshToken", "refresh_token"} {
			if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
				refreshToken = strings.TrimSpace(v)
				break
			}
		}
		if v, ok := m["clientId"].(string); ok && strings.TrimSpace(v) != "" {
			clientID = strings.TrimSpace(v)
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
		return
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
		return
	}
	token = trimmed
	return
}

func wopanAESEncrypt(plain []byte, key string) (string, error) {
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", err
	}
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	padded := append(append([]byte(nil), plain...), bytes.Repeat([]byte{byte(pad)}, pad)...)
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, []byte(wopanAESIV)).CryptBlocks(out, padded)
	return base64.StdEncoding.EncodeToString(out), nil
}

func wopanAESDecrypt(b64, key string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil || len(raw) == 0 || len(raw)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("沃盘密文无效")
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(raw))
	cipher.NewCBCDecrypter(block, []byte(wopanAESIV)).CryptBlocks(out, raw)
	pad := int(out[len(out)-1])
	if pad <= 0 || pad > aes.BlockSize || pad > len(out) {
		return nil, fmt.Errorf("沃盘解密填充无效")
	}
	return out[:len(out)-pad], nil
}

func (r *Resolver) wopanCall(ctx context.Context, channel, key string, param map[string]any, secret string) (any, error) {
	at, rt, cid, _ := parseWopanSession(secret)
	sec := wopanAppSec
	if cid == wopanWebCID {
		sec = wopanWebSec
	}
	doCall := func(curAt string) (any, bool, error) {
		aesKey := sec
		if channel != "api-user" {
			if len(curAt) < 16 {
				return nil, true, fmt.Errorf("联通沃盘 accessToken 长度不足")
			}
			aesKey = curAt[:16]
		}
		p := map[string]any{}
		for k, v := range param {
			p[k] = v
		}
		if channel == "wohome" && key != "ClassifyRule" {
			p["clientId"] = cid
		}
		if key == "AppQueryUser" {
			p["accessToken"] = curAt
		}
		pBytes, _ := json.Marshal(p)
		encParam, err := wopanAESEncrypt(pBytes, aesKey)
		if err != nil {
			return nil, false, err
		}
		now := time.Now().UnixMilli()
		seq := 100000 + int(now%89999)
		sign := md5Hex(fmt.Sprintf("%s%d%d%s", key, now, seq, channel))
		bodyObj := map[string]any{"secret": true, "param": encParam}
		if channel == "api-user" {
			bodyObj["clientId"] = cid
		}
		payload, _ := json.Marshal(map[string]any{
			"header": map[string]any{
				"key":     key,
				"resTime": now,
				"reqSeq":  seq,
				"channel": channel,
				"sign":    sign,
				"version": "",
			},
			"body": bodyObj,
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://panservice.mail.wo.cn/"+channel+"/dispatcher", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		req.Header.Set("User-Agent", uaChromeDesktop)
		if curAt != "" {
			req.Header.Set("Accesstoken", curAt)
		}
		if cid == wopanWebCID {
			req.Header.Set("Origin", "https://panservice.mail.wo.cn")
			req.Header.Set("Referer", "https://panservice.mail.wo.cn/h5/wocloud_ai/login")
			req.Header.Set("X-PATH", "/h5/wocloud_ai/login")
			req.Header.Set("X-CM-SERVICE", "PHONE")
			req.Header.Set("Client-Id", wopanWebCID)
			req.Header.Set("X-YP-Client-Id", wopanWebCID)
			req.Header.Set("clientId", wopanWebCID)
			req.Header.Set("source-type", "woapi")
			req.Header.Set("X-YP-Open-Version", "v1.0")
			req.Header.Set("requestTime", strconv.FormatInt(now, 10))
			if curAt != "" {
				req.Header.Set("X-YP-Access-Token", curAt)
			}
		} else {
			req.Header.Set("Origin", "https://pan.wo.cn")
			req.Header.Set("Referer", "https://pan.wo.cn/")
		}
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, false, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			return nil, true, fmt.Errorf("联通沃盘登录已过期")
		}
		var root struct {
			STATUS string `json:"STATUS"`
			RSP    struct {
				RSPCode string `json:"RSP_CODE"`
				RSPDesc string `json:"RSP_DESC"`
				DATA    any    `json:"DATA"`
			} `json:"RSP"`
		}
		if err := json.Unmarshal(raw, &root); err != nil {
			return nil, false, fmt.Errorf("联通沃盘响应解析失败（HTTP %d）", resp.StatusCode)
		}
		if root.STATUS != "200" || root.RSP.RSPCode != "0000" {
			desc := root.RSP.RSPDesc
			unauth := strings.Contains(strings.ToLower(desc), "token") || strings.Contains(desc, "登录") || strings.Contains(desc, "令牌")
			return nil, unauth, fmt.Errorf("联通沃盘请求失败（%s %s）", root.RSP.RSPCode, desc)
		}
		if root.RSP.DATA == nil {
			return map[string]any{}, false, nil
		}
		if s, ok := root.RSP.DATA.(string); ok {
			if strings.TrimSpace(s) == "" {
				return map[string]any{}, false, nil
			}
			plain, derr := wopanAESDecrypt(s, aesKey)
			if derr != nil {
				return nil, false, derr
			}
			var decoded any
			if jerr := json.Unmarshal(plain, &decoded); jerr != nil {
				return nil, false, jerr
			}
			return decoded, false, nil
		}
		return root.RSP.DATA, false, nil
	}

	if len(at) < 16 && rt != "" {
		if refreshed, _, rerr := doCall(""); rerr == nil {
			_ = refreshed
		}
	}
	res, unauth, err := doCall(at)
	if unauth && rt != "" && key != "AppRefreshToken" {
		if rdata, rerr := r.wopanCall(ctx, "api-user", "AppRefreshToken", map[string]any{
			"refreshToken": rt,
			"clientSecret": sec,
		}, secret); rerr == nil {
			if rm, ok := rdata.(map[string]any); ok {
				if nat, _ := rm["access_token"].(string); len(nat) >= 16 {
					res, _, err = doCall(nat)
				}
			}
		}
	}
	return res, err
}

// =========================================================================
// 腾讯微云：无 data 外壳 JSON-RPC + QQ/微信/OpenID 三态 token_info
// =========================================================================
func weiyunGtk(cookie string) string {
	cm := ParseCookieMap(cookie)
	if wyc := strings.TrimSpace(cm["wyctoken"]); wyc != "" {
		return wyc
	}
	key := strings.TrimSpace(cm["p_skey"])
	if key == "" {
		key = strings.TrimSpace(cm["skey"])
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

func weiyunTokenInfo(cookie string) map[string]any {
	cm := ParseCookieMap(cookie)
	if cm["weiyun_qq_openid"] != "" || cm["weiyun_wx_openid"] != "" {
		m := map[string]any{"token_type": 3, "login_key_type": 1540}
		if cm["weiyun_qq_openid"] != "" {
			m["qq_openid"] = cm["weiyun_qq_openid"]
		}
		if cm["weiyun_wx_openid"] != "" {
			m["openid"] = cm["weiyun_wx_openid"]
		}
		return m
	}
	if cm["openid"] != "" && cm["access_token"] != "" {
		return map[string]any{
			"token_type":      1,
			"openid":          cm["openid"],
			"open_appid":      cm["wy_appid"],
			"access_token":    cm["access_token"],
			"login_key_type":  192,
			"login_key_value": cm["access_token"],
		}
	}
	return map[string]any{
		"token_type":      0,
		"login_key_type":  27,
		"login_key_value": cm["p_skey"],
		"openid":          "",
	}
}

func (r *Resolver) weiyunCall(ctx context.Context, protocol, name string, cmd int, body map[string]any, cookie string) (map[string]any, error) {
	info := weiyunTokenInfo(cookie)
	gtk := weiyunGtk(cookie)
	wxOpenID, _ := info["openid"].(string)
	qqOpenID, _ := info["qq_openid"].(string)
	reqHeaderBytes, _ := json.Marshal(map[string]any{
		"seq":           time.Now().Unix(),
		"cmd":           cmd,
		"wx_openid":     wxOpenID,
		"qq_openid":     qqOpenID,
		"user_flag":     info["token_type"],
		"type":          1,
		"appid":         30013,
		"version":       3,
		"major_version": 3,
		"minor_version": 3,
		"fix_version":   3,
	})
	reqBodyBytes, _ := json.Marshal(map[string]any{
		"ReqMsg_body": map[string]any{
			"ext_req_head": map[string]any{
				"token_info":    info,
				"language_info": map[string]any{"language_type": 2052},
			},
			".weiyun." + name + "MsgReq_body": body,
		},
	})
	payload, _ := json.Marshal(map[string]string{
		"req_header": string(reqHeaderBytes),
		"req_body":   string(reqBodyBytes),
	})
	u := fmt.Sprintf("https://www.weiyun.com/webapp/json/%s/%s?g_tk=%s&cmd=%d", protocol, name, url.QueryEscape(gtk), cmd)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", uaChromeDesktop)
	req.Header.Set("Origin", "https://www.weiyun.com")
	req.Header.Set("Referer", "https://www.weiyun.com/disk")
	cl := r.Client
	if cl == nil {
		cl = http.DefaultClient
	}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return nil, fmt.Errorf("腾讯微云登录已过期，请重新登录")
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("腾讯微云响应解析失败（HTTP %d）", resp.StatusCode)
	}
	asMap := func(v any) map[string]any {
		if m, ok := v.(map[string]any); ok {
			return m
		}
		if s, ok := v.(string); ok {
			var m map[string]any
			if json.Unmarshal([]byte(s), &m) == nil {
				return m
			}
		}
		return nil
	}
	env := asMap(root["data"])
	if env == nil {
		env = asMap(root["result"])
	}
	if env == nil {
		env = root
	}
	rspHeader := asMap(env["rsp_header"])
	if rspHeader != nil {
		if rc, ok := rspHeader["retcode"].(float64); ok && int(rc) != 0 {
			msg, _ := rspHeader["retmsg"].(string)
			return nil, fmt.Errorf("腾讯微云请求失败（%d %s）", int(rc), msg)
		}
	}
	rspBody := asMap(env["rsp_body"])
	if rspBody == nil {
		return env, nil
	}
	msgBody := asMap(rspBody["RspMsg_body"])
	if msgBody == nil {
		return rspBody, nil
	}
	if exact := asMap(msgBody[".weiyun."+name+"MsgRsp_body"]); exact != nil {
		return exact, nil
	}
	if exact := asMap(msgBody["weiyun."+name+"MsgRsp_body"]); exact != nil {
		return exact, nil
	}
	for k, v := range msgBody {
		if strings.HasSuffix(k, "MsgRsp_body") {
			if m := asMap(v); m != nil {
				return m, nil
			}
		}
	}
	return msgBody, nil
}

// =========================================================================
// 城通网盘：新版 Web v4（ctfile_session → /v4/user/auth/exchange-token）
// =========================================================================
func isCtfileWebV4(cookie string) bool {
	return strings.TrimSpace(ParseCookieMap(cookie)["ctfile_session"]) != ""
}

func (r *Resolver) ctfileV4Token(ctx context.Context, cookie string, force bool) (string, error) {
	if !force {
		ctfileV4Mu.Lock()
		cached, ok := ctfileV4Cache[cookie]
		ctfileV4Mu.Unlock()
		if ok && time.Now().Before(cached.ExpiresAt) {
			return cached.Token, nil
		}
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.ctfile.com/v4/user/auth/exchange-token", strings.NewReader(`{"rotate_token":false}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Referer", "https://my.ctfile.com/")
	req.Header.Set("User-Agent", uaChromeDesktop)
	req.Header.Set("Accept-Language", "zh-CN")
	resp, err := r.Client.Do(req)
	if err != nil {
		return "", err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	var out struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Token   string `json:"token"`
		Data    struct {
			Token     string `json:"token"`
			ExpiresIn int    `json:"expires_in"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &out) != nil || resp.StatusCode == 401 || out.Code == 401 {
		return "", fmt.Errorf("城通登录已过期，请重新登录")
	}
	tok := out.Data.Token
	if tok == "" {
		tok = out.Token
	}
	if resp.StatusCode >= 400 || out.Code != 200 || tok == "" {
		return "", fmt.Errorf("城通换取令牌失败：%s (%d)", out.Message, out.Code)
	}
	ttl := out.Data.ExpiresIn
	if ttl < 60 {
		ttl = 900
	}
	ctfileV4Mu.Lock()
	ctfileV4Cache[cookie] = ctfileV4Token{Token: tok, ExpiresAt: time.Now().Add(time.Duration(ttl-30) * time.Second)}
	ctfileV4Mu.Unlock()
	return tok, nil
}

func (r *Resolver) ctfileV4Post(ctx context.Context, cookie, apiPath string, body map[string]any) (map[string]any, error) {
	payload, _ := json.Marshal(body)
	for attempt := 0; attempt < 2; attempt++ {
		tok, err := r.ctfileV4Token(ctx, cookie, attempt > 0)
		if err != nil {
			return nil, err
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.ctfile.com/v4/"+apiPath, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Referer", "https://my.ctfile.com/")
		req.Header.Set("User-Agent", uaChromeDesktop)
		req.Header.Set("Accept-Language", "zh-CN")
		resp, err := r.Client.Do(req)
		if err != nil {
			return nil, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		code := 0
		if f, ok := out["code"].(float64); ok {
			code = int(f)
		}
		if (resp.StatusCode == 401 || code == 401) && attempt == 0 {
			ctfileV4Mu.Lock()
			delete(ctfileV4Cache, cookie)
			ctfileV4Mu.Unlock()
			continue
		}
		if resp.StatusCode >= 400 || code != 200 {
			msg, _ := out["message"].(string)
			return nil, fmt.Errorf("城通请求失败：%s (%d)", msg, code)
		}
		if inner, ok := out["data"].(map[string]any); ok {
			for k, v := range inner {
				out[k] = v
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("城通登录已过期，请重新登录")
}

func (r *Resolver) ctfileV4DefaultWorkspace(ctx context.Context, cookie string) (string, error) {
	res, err := r.ctfileV4Post(ctx, cookie, "workspace/manage/list", map[string]any{"start": 0, "pagesize": 100})
	if err != nil {
		return "", err
	}
	arr, _ := res["workspaces"].([]any)
	wsID := ""
	for _, it := range arr {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		id := fmt.Sprint(m["id"])
		if id == "" || id == "<nil>" {
			continue
		}
		if wsID == "" {
			wsID = id
		}
		if def, ok := m["is_default"].(bool); ok && def {
			return id, nil
		}
	}
	if wsID == "" {
		return "", fmt.Errorf("城通账号暂无可访问的存储空间")
	}
	return wsID, nil
}

// =========================================================================
// 天翼云盘 H5 签名降级（FileTooLarge）
// =========================================================================
func tianyiSignature(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	return md5Hex(strings.Join(parts, "&"))
}

func applyTianyiCommonHeaders(req *http.Request, cookie, origin, referer string) {
	if strings.TrimSpace(cookie) != "" {
		req.Header.Set("Cookie", cookie)
	}
	req.Header.Set("Accept", "application/json;charset=UTF-8")
	req.Header.Set("Sign-Type", "1")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Browser-Id", tianyiBrowserID(cookie))
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
}

func tianyiBrowserID(seed string) string {
	return md5Hex("yunget-tianyi-browser-id:" + strings.TrimSpace(seed))
}

func (r *Resolver) tianyiH5SignedDownload(ctx context.Context, cookie, fileID string) (string, error) {
	req1, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://cloud.189.cn/api/portal/v2/getUserBriefInfo.action?noCache=0."+strconv.FormatInt(time.Now().UnixMilli(), 10), nil)
	applyTianyiCommonHeaders(req1, cookie, "https://cloud.189.cn", "https://cloud.189.cn/")
	req1.Header.Set("User-Agent", uaChromeDesktop)
	resp1, err := r.Client.Do(req1)
	if err != nil {
		return "", err
	}
	var brief struct {
		SessionKey string `json:"sessionKey"`
	}
	_ = json.NewDecoder(io.LimitReader(resp1.Body, 1<<20)).Decode(&brief)
	resp1.Body.Close()
	if brief.SessionKey == "" {
		return "", fmt.Errorf("天翼大文件降级失败：缺少 sessionKey")
	}
	ts1 := strconv.FormatInt(time.Now().UnixMilli(), 10)
	sig1 := tianyiSignature(map[string]string{"AppKey": "600100422", "Timestamp": ts1, "sessionKey": brief.SessionKey})
	req2, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://cloud.189.cn/api/open/oauth2/getAccessTokenBySsKey.action?sessionKey="+url.QueryEscape(brief.SessionKey), nil)
	req2.Header.Set("Cookie", cookie)
	req2.Header.Set("AppKey", "600100422")
	req2.Header.Set("Timestamp", ts1)
	req2.Header.Set("Signature", sig1)
	req2.Header.Set("Sign-Type", "1")
	req2.Header.Set("Accept", "application/json;charset=UTF-8")
	req2.Header.Set("User-Agent", uaChromeDesktop)
	resp2, err := r.Client.Do(req2)
	if err != nil {
		return "", err
	}
	var tok struct {
		AccessToken string `json:"accessToken"`
	}
	_ = json.NewDecoder(io.LimitReader(resp2.Body, 1<<20)).Decode(&tok)
	resp2.Body.Close()
	if tok.AccessToken == "" {
		return "", fmt.Errorf("天翼大文件降级失败：获取 AccessToken 失败")
	}
	ts2 := strconv.FormatInt(time.Now().UnixMilli(), 10)
	sig2 := tianyiSignature(map[string]string{"AccessToken": tok.AccessToken, "Timestamp": ts2, "fileId": fileID})
	req3, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.cloud.189.cn/open/file/getFileDownloadUrl.action?fileId="+url.QueryEscape(fileID), nil)
	req3.Header.Set("User-Agent", uaMobileAndroid)
	req3.Header.Set("Accept", "application/json;charset=UTF-8")
	req3.Header.Set("Origin", "https://h5.cloud.189.cn")
	req3.Header.Set("Referer", "https://h5.cloud.189.cn/")
	req3.Header.Set("AccessToken", tok.AccessToken)
	req3.Header.Set("Timestamp", ts2)
	req3.Header.Set("Signature", sig2)
	req3.Header.Set("Sign-Type", "1")
	req3.Header.Set("X-Request-ID", randomHex32())
	resp3, err := r.Client.Do(req3)
	if err != nil {
		return "", err
	}
	defer resp3.Body.Close()
	var dl struct {
		FileDownloadURL string `json:"fileDownloadUrl"`
	}
	_ = json.NewDecoder(io.LimitReader(resp3.Body, 1<<20)).Decode(&dl)
	if dl.FileDownloadURL == "" {
		return "", fmt.Errorf("天翼大文件未返回下载地址")
	}
	return dl.FileDownloadURL, nil
}

// =========================================================================
// 统一入口：listExternalDriveDir / resolveExternalDriveDownload
// =========================================================================
func (r *Resolver) listExternalDriveDir(ctx context.Context, platform, secret, parentID, kw string) ([]ResolvedItem, error) {
	switch platform {
	case "aliyun":
		_, drv, err := r.ensureAliyunAccess(ctx, secret)
		if err != nil {
			return nil, err
		}
		pdir := parentID
		if pdir == "" {
			pdir = "root"
		}
		var items []ResolvedItem
		marker := ""
		for page := 0; page < 30; page++ {
			body := map[string]any{
				"drive_id":        drv,
				"parent_file_id":  pdir,
				"limit":           200,
				"all":             false,
				"fields":          "*",
				"order_by":        "updated_at",
				"order_direction": "DESC",
			}
			if marker != "" {
				body["marker"] = marker
			}
			out, status, err := r.aliyunSignedPost(ctx, "https://api.alipan.com/adrive/v3/file/list", secret, body, "client=web,app=adrive,version=v6.8.12")
			if err != nil {
				return nil, err
			}
			if status >= 400 {
				msg, _ := out["message"].(string)
				return nil, fmt.Errorf("阿里云盘目录读取失败：%s (HTTP %d)", msg, status)
			}
			arr, _ := out["items"].([]any)
			for _, it := range arr {
				m, ok := it.(map[string]any)
				if !ok {
					continue
				}
				fid, _ := m["file_id"].(string)
				name, _ := m["name"].(string)
				typ, _ := m["type"].(string)
				sz := int64(0)
				if f, ok := m["size"].(float64); ok {
					sz = int64(f)
				}
				if fid == "" || name == "" {
					continue
				}
				if kw != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(kw)) {
					continue
				}
				items = append(items, ResolvedItem{
					ID: fid, Name: name, Size: sz, IsDir: typ == "folder",
					Platform: "aliyun", ParentID: pdir, ShareID: drv,
				})
			}
			marker, _ = out["next_marker"].(string)
			if marker == "" {
				break
			}
		}
		return items, nil

	case "tianyi":
		fid := parentID
		if fid == "" {
			fid = "-11"
		}
		var items []ResolvedItem
		seen := map[string]bool{}
		for page := 1; page <= 30; page++ {
			u := fmt.Sprintf("https://cloud.189.cn/api/open/file/listFiles.action?pageSize=100&pageNum=%d&mediaType=0&folderId=%s&iconOption=5&orderBy=lastOpTime&descending=true&noCache=0.%d",
				page, url.QueryEscape(fid), time.Now().UnixMilli())
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
			applyTianyiCommonHeaders(req, secret, "https://cloud.189.cn", "https://cloud.189.cn/")
			req.Header.Set("User-Agent", uaChromeDesktop)
			resp, err := r.Client.Do(req)
			if err != nil {
				return nil, err
			}
			var tr struct {
				ResCode    int    `json:"res_code"`
				ResMessage string `json:"res_message"`
				FileListAO struct {
					Count      int `json:"count"`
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
			err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&tr)
			resp.Body.Close()
			if err != nil {
				return nil, err
			}
			if tr.ResCode != 0 {
				return nil, fmt.Errorf("天翼云盘目录失败：%s (%d)", tr.ResMessage, tr.ResCode)
			}
			added := 0
			for _, d := range tr.FileListAO.FolderList {
				did := d.ID.String()
				if did == "" || seen["d:"+did] {
					continue
				}
				seen["d:"+did] = true
				added++
				if kw != "" && !strings.Contains(strings.ToLower(d.Name), strings.ToLower(kw)) {
					continue
				}
				items = append(items, ResolvedItem{ID: did, Name: d.Name, IsDir: true, Platform: "tianyi", ParentID: fid})
			}
			for _, f := range tr.FileListAO.FileList {
				fidItem := f.ID.String()
				if fidItem == "" || seen["f:"+fidItem] {
					continue
				}
				seen["f:"+fidItem] = true
				added++
				if kw != "" && !strings.Contains(strings.ToLower(f.Name), strings.ToLower(kw)) {
					continue
				}
				items = append(items, ResolvedItem{ID: fidItem, Name: f.Name, Size: f.Size, IsDir: false, Platform: "tianyi", ParentID: fid})
			}
			if len(tr.FileListAO.FolderList)+len(tr.FileListAO.FileList) == 0 || added == 0 {
				break
			}
		}
		return items, nil

	case "pikpak":
		cred := parsePikPakCred(secret)
		var items []ResolvedItem
		pageTok := ""
		seenTok := map[string]bool{}
		filters := url.QueryEscape(`{"trashed":{"eq":false}}`)
		for page := 0; page < 30; page++ {
			u := "https://api-drive.mypikpak.com/drive/v1/files?parent_id=" + url.QueryEscape(parentID) +
				"&limit=500&with_audit=false&thumbnail_size=SIZE_SMALL&filters=" + filters + "&page_token=" + url.QueryEscape(pageTok)
			out, err := r.pikpakGetJSON(ctx, &cred, u, "GET:/drive/v1/files")
			if err != nil {
				return nil, err
			}
			arr, _ := out["files"].([]any)
			for _, it := range arr {
				m, ok := it.(map[string]any)
				if !ok {
					continue
				}
				id, _ := m["id"].(string)
				name, _ := m["name"].(string)
				kind, _ := m["kind"].(string)
				sz, _ := strconv.ParseInt(fmt.Sprint(m["size"]), 10, 64)
				if id == "" || name == "" {
					continue
				}
				if kw != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(kw)) {
					continue
				}
				items = append(items, ResolvedItem{ID: id, Name: name, Size: sz, IsDir: kind == "drive#folder", Platform: "pikpak", ParentID: parentID})
			}
			pageTok, _ = out["next_page_token"].(string)
			if pageTok == "" || seenTok[pageTok] {
				break
			}
			seenTok[pageTok] = true
		}
		return items, nil

	case "weiyun":
		mainDir := parentID
		if mainDir == "" {
			info, err := r.weiyunCall(ctx, "weiyunQdiskClient", "DiskUserInfoGet", 2201, map[string]any{
				"is_get_upload_flow_flag":     false,
				"is_get_high_speed_flow_info": false,
				"is_get_weiyun_flag":          false,
				"is_get_space_clean_info":     false,
				"is_get_user_reward_info":     false,
			}, secret)
			if err != nil {
				return nil, err
			}
			mainDir, _ = info["main_dir_key"].(string)
		}
		var items []ResolvedItem
		start := 0
		seen := map[string]bool{}
		for page := 0; page < 30; page++ {
			res, err := r.weiyunCall(ctx, "weiyunQdisk", "DiskDirList", 2208, map[string]any{
				"get_type":         0,
				"start":            start,
				"count":            500,
				"sort_field":       2,
				"reverse_order":    false,
				"get_abstract_url": true,
				"dir_key":          mainDir,
			}, secret)
			if err != nil {
				return nil, err
			}
			addedTotal := 0
			addedFiles := 0
			if dirs, ok := res["dir_list"].([]any); ok {
				for _, d := range dirs {
					dm, ok := d.(map[string]any)
					if !ok {
						continue
					}
					dk, _ := dm["dir_key"].(string)
					dn, _ := dm["dir_name"].(string)
					if dk == "" || dn == "" || seen["d:"+dk] {
						continue
					}
					seen["d:"+dk] = true
					addedTotal++
					if kw != "" && !strings.Contains(strings.ToLower(dn), strings.ToLower(kw)) {
						continue
					}
					items = append(items, ResolvedItem{ID: dk, Name: dn, IsDir: true, Platform: "weiyun", ParentID: mainDir})
				}
			}
			if files, ok := res["file_list"].([]any); ok {
				for _, f := range files {
					fm, ok := f.(map[string]any)
					if !ok {
						continue
					}
					fid, _ := fm["file_id"].(string)
					fn, _ := fm["filename"].(string)
					sz := int64(0)
					if fv, ok := fm["file_size"].(float64); ok {
						sz = int64(fv)
					}
					if fid == "" || fn == "" || seen["f:"+fid] {
						continue
					}
					seen["f:"+fid] = true
					addedTotal++
					addedFiles++
					if kw != "" && !strings.Contains(strings.ToLower(fn), strings.ToLower(kw)) {
						continue
					}
					items = append(items, ResolvedItem{ID: fid, Name: fn, Size: sz, IsDir: false, Platform: "weiyun", ParentID: mainDir, Path: mainDir})
				}
			}
			finished := false
			switch fv := res["finish_flag"].(type) {
			case bool:
				finished = fv
			case float64:
				finished = fv != 0
			case int:
				finished = fv != 0
			case string:
				finished = fv == "1" || strings.EqualFold(fv, "true")
			}
			if finished || addedTotal == 0 || addedFiles == 0 {
				break
			}
			start += addedFiles
		}
		return items, nil

	case "wopan":
		dirID := parentID
		if dirID == "" {
			dirID = "0"
		}
		var items []ResolvedItem
		seen := map[string]bool{}
		for page := 0; page < 30; page++ {
			decoded, err := r.wopanCall(ctx, "wohome", "QueryAllFiles", map[string]any{
				"spaceType":         "0",
				"parentDirectoryId": dirID,
				"pageNum":           page,
				"pageSize":          100,
				"sortRule":          0,
			}, secret)
			if err != nil {
				return nil, err
			}
			dm, _ := decoded.(map[string]any)
			arr, _ := dm["files"].([]any)
			added := 0
			for _, it := range arr {
				m, ok := it.(map[string]any)
				if !ok {
					continue
				}
				id, _ := m["id"].(string)
				dlFid, _ := m["fid"].(string)
				if id == "" {
					id = dlFid
				}
				name, _ := m["name"].(string)
				if id == "" || name == "" || seen[id] {
					continue
				}
				seen[id] = true
				added++
				sz := int64(0)
				if f, ok := m["size"].(float64); ok {
					sz = int64(f)
				}
				typ := 1
				if f, ok := m["type"].(float64); ok {
					typ = int(f)
				}
				if kw != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(kw)) {
					continue
				}
				if dlFid == "" {
					dlFid = id
				}
				items = append(items, ResolvedItem{
					ID: id, Name: name, Size: sz, IsDir: typ == 0,
					Platform: "wopan", ParentID: dirID, FIDToken: dlFid,
				})
			}
			if len(arr) < 100 || added == 0 {
				break
			}
		}
		return items, nil

	case "ctfile":
		folderID := parentID
		if folderID == "" {
			folderID = "d0"
		}
		if isCtfileWebV4(secret) {
			wsID, err := r.ctfileV4DefaultWorkspace(ctx, secret)
			if err != nil {
				return nil, err
			}
			var items []ResolvedItem
			start := 0
			for page := 0; page < 30; page++ {
				res, err := r.ctfileV4Post(ctx, secret, "file/browse/list", map[string]any{
					"workspace_id": wsID,
					"folder_id":    folderID,
					"start":        start,
					"pagesize":     100,
					"orderby":      "old",
				})
				if err != nil {
					return nil, err
				}
				rows, _ := res["results"].([]any)
				for _, it := range rows {
					m, ok := it.(map[string]any)
					if !ok {
						continue
					}
					id, _ := m["fid"].(string)
					if id == "" {
						id, _ = m["key"].(string)
					}
					name, _ := m["name"].(string)
					if id == "" || name == "" {
						continue
					}
					sz := int64(0)
					if f, ok := m["size"].(float64); ok {
						sz = int64(f)
					}
					if kw != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(kw)) {
						continue
					}
					items = append(items, ResolvedItem{
						ID: id, Name: name, Size: sz, IsDir: strings.HasPrefix(id, "d"),
						Platform: "ctfile", ParentID: folderID, ShareID: wsID,
					})
				}
				total := -1
				if f, ok := res["totalNum"].(float64); ok {
					total = int(f)
				}
				if len(rows) == 0 || (total >= 0 && len(items) >= total) {
					break
				}
				start += len(rows)
			}
			return items, nil
		}
		// 旧版 OpenAPI 兼容
		session := strings.TrimSpace(secret)
		if v := ParseCookieMap(secret)["pubcookie"]; v != "" {
			session = v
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
			Code    int    `json:"code"`
			Message string `json:"message"`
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
		if cr.Code != 0 && cr.Code != 200 {
			return nil, fmt.Errorf("城通目录失败：%s (%d)", cr.Message, cr.Code)
		}
		items := make([]ResolvedItem, 0, len(cr.Results))
		for _, f := range cr.Results {
			if kw != "" && !strings.Contains(strings.ToLower(f.Name), strings.ToLower(kw)) {
				continue
			}
			items = append(items, ResolvedItem{ID: f.Key, Name: f.Name, Size: f.Size, IsDir: strings.HasPrefix(f.Key, "d") || f.Icon == "folder", Platform: "ctfile", ParentID: folderID})
		}
		return items, nil
	}
	return nil, fmt.Errorf("%s 暂不支持服务端目录列表", platform)
}

func (r *Resolver) resolveExternalDriveDownload(ctx context.Context, secret string, item ResolvedItem) (string, map[string]string, error) {
	switch item.Platform {
	case "aliyun":
		_, drv, err := r.ensureAliyunAccess(ctx, secret)
		if err != nil {
			return "", nil, err
		}
		if item.ShareID != "" {
			drv = item.ShareID
		}
		dl := ""
		for _, canary := range []string{"client=web,app=adrive,version=v6.8.12", "client=Android,app=adrive,version=v4.1.0"} {
			if dl != "" {
				break
			}
			out, _, err := r.aliyunSignedPost(ctx, "https://api.alipan.com/v2/file/get_download_url", secret, map[string]any{
				"drive_id":   drv,
				"file_id":    item.ID,
				"expire_sec": 14400,
			}, canary)
			if err == nil && out != nil {
				for _, k := range []string{"download_url", "cdn_url", "url", "internal_url"} {
					if v, ok := out[k].(string); ok && strings.HasPrefix(v, "http") {
						dl = v
						break
					}
				}
			}
		}
		if dl == "" {
			// 回退 /v2/file/get（仅取 download_url）
			if fb, _, ferr := r.aliyunSignedPost(ctx, "https://api.alipan.com/v2/file/get", secret, map[string]any{
				"drive_id":       drv,
				"file_id":        item.ID,
				"fields":         "*",
				"url_expire_sec": 14400,
			}, "client=web,app=adrive,version=v6.8.12"); ferr == nil && fb != nil {
				if v, ok := fb["download_url"].(string); ok && strings.HasPrefix(v, "http") {
					dl = v
				}
			}
		}
		if dl == "" {
			return "", nil, fmt.Errorf("阿里云盘未返回有效下载地址")
		}
		return dl, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://www.alipan.com/"}, nil

	case "tianyi":
		noCache := strconv.FormatInt(time.Now().UnixMilli(), 10)
		endpoints := []string{
			"https://cloud.189.cn/api/open/file/getFileDownloadUrl.action?fileId=" + url.QueryEscape(item.ID) + "&noCache=0." + noCache,
			"https://cloud.189.cn/api/portal/getNewVlcVideoPlayUrl.action?fileId=" + url.QueryEscape(item.ID) + "&noCache=0." + noCache,
		}
		var out struct {
			FileDownloadURL string `json:"fileDownloadUrl"`
			ErrorCode       string `json:"errorCode"`
			ResMessage      string `json:"res_message"`
		}
		var lastStatus int
		for _, u := range endpoints {
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
			applyTianyiCommonHeaders(req, secret, "https://cloud.189.cn", "https://cloud.189.cn/")
			req.Header.Set("User-Agent", uaChromeDesktop)
			resp, err := r.Client.Do(req)
			if err != nil {
				continue
			}
			lastStatus = resp.StatusCode
			out = struct {
				FileDownloadURL string `json:"fileDownloadUrl"`
				ErrorCode       string `json:"errorCode"`
				ResMessage      string `json:"res_message"`
			}{}
			_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest && out.FileDownloadURL != "" {
				break
			}
			if strings.EqualFold(out.ErrorCode, "FileTooLarge") || strings.Contains(out.ResMessage, "FileTooLarge") {
				break
			}
		}
		dl := out.FileDownloadURL
		mobile := false
		if dl == "" && (lastStatus == http.StatusBadRequest || strings.EqualFold(out.ErrorCode, "FileTooLarge") || strings.Contains(out.ResMessage, "FileTooLarge")) {
			if h5URL, herr := r.tianyiH5SignedDownload(ctx, secret, item.ID); herr == nil {
				dl = h5URL
				mobile = true
			}
		}
		if dl == "" {
			return "", nil, fmt.Errorf("天翼云盘未返回下载地址（%s）", out.ResMessage)
		}
		dl = strings.ReplaceAll(strings.TrimSpace(dl), "&amp;", "&")
		if strings.HasPrefix(strings.ToLower(dl), "http://download.cloud.189.cn") {
			dl = "https://" + dl[len("http://"):]
		}
		if mobile {
			return dl, map[string]string{"User-Agent": uaMobileAndroid, "Referer": "https://h5.cloud.189.cn/"}, nil
		}
		return dl, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://cloud.189.cn/"}, nil

	case "pikpak":
		cred := parsePikPakCred(secret)
		out, err := r.pikpakGetJSON(ctx, &cred, "https://api-drive.mypikpak.com/drive/v1/files/"+url.PathEscape(item.ID)+"?thumbnail_size=SIZE_SMALL", "GET:/drive/v1/files")
		if err != nil {
			return "", nil, err
		}
		dl := ""
		if links, ok := out["links"].(map[string]any); ok {
			if oct, ok := links["application/octet-stream"].(map[string]any); ok {
				dl, _ = oct["url"].(string)
			}
		}
		if dl == "" {
			dl, _ = out["web_content_link"].(string)
		}
		if dl == "" {
			return "", nil, fmt.Errorf("PikPak 未返回有效原文件直链")
		}
		return dl, map[string]string{"User-Agent": pikpakAppUA}, nil

	case "weiyun":
		res, err := r.weiyunCall(ctx, "weiyunQdiskClient", "DiskFileBatchDownload", 2402, map[string]any{
			"download_type": 0,
			"file_list":     []map[string]any{{"file_id": item.ID, "pdir_key": item.Path, "filename": item.Name}},
		}, secret)
		if err != nil {
			return "", nil, err
		}
		arr, _ := res["file_list"].([]any)
		if len(arr) == 0 {
			return "", nil, fmt.Errorf("腾讯微云未返回下载地址")
		}
		fm, _ := arr[0].(map[string]any)
		dl, _ := fm["https_download_url"].(string)
		if dl == "" {
			dl, _ = fm["download_url"].(string)
		}
		if dl == "" {
			return "", nil, fmt.Errorf("腾讯微云未返回有效直链")
		}
		hdrs := map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://www.weiyun.com/"}
		cn, _ := fm["cookie_name"].(string)
		cv, _ := fm["cookie_value"].(string)
		if cn != "" && cv != "" {
			hdrs["Cookie"] = cn + "=" + cv
		}
		return dl, hdrs, nil

	case "wopan":
		dlFid := item.FIDToken
		if dlFid == "" {
			dlFid = item.ID
		}
		dl := ""
		extractWopanURL := func(v any) string {
			if m, ok := v.(map[string]any); ok {
				if arr, ok := m["list"].([]any); ok && len(arr) > 0 {
					if first, ok := arr[0].(map[string]any); ok {
						if u, _ := first["downloadUrl"].(string); u != "" {
							return u
						}
						if u, _ := first["url"].(string); u != "" {
							return u
						}
					}
				}
				if u, _ := m["downloadUrl"].(string); u != "" {
					return u
				}
			}
			if arr, ok := v.([]any); ok && len(arr) > 0 {
				if first, ok := arr[0].(map[string]any); ok {
					if u, _ := first["downloadUrl"].(string); u != "" {
						return u
					}
				}
			}
			return ""
		}
		if v, err := r.wopanCall(ctx, "wohome", "GetDownloadUrlV2", map[string]any{
			"type":    "1",
			"fidList": []string{dlFid},
		}, secret); err == nil {
			dl = extractWopanURL(v)
		}
		if dl == "" {
			if v, err := r.wopanCall(ctx, "wohome", "GetDownloadUrl", map[string]any{
				"spaceType": "0",
				"fidList":   []string{dlFid},
			}, secret); err == nil {
				dl = extractWopanURL(v)
			}
		}
		if dl == "" {
			return "", nil, fmt.Errorf("联通沃盘未返回有效下载地址")
		}
		return dl, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://pan.wo.cn/"}, nil

	case "ctfile":
		if isCtfileWebV4(secret) {
			wsID := item.ShareID
			if wsID == "" {
				var err error
				wsID, err = r.ctfileV4DefaultWorkspace(ctx, secret)
				if err != nil {
					return "", nil, err
				}
			}
			res, err := r.ctfileV4Post(ctx, secret, "file/browse/fetch-url", map[string]any{
				"workspace_id": wsID,
				"file_id":      item.ID,
			})
			if err != nil {
				return "", nil, err
			}
			dl, _ := res["download_url"].(string)
			if dl == "" {
				return "", nil, fmt.Errorf("城通未返回有效下载地址")
			}
			return dl, map[string]string{"User-Agent": uaChromeDesktop, "Referer": "https://my.ctfile.com/"}, nil
		}
		// 旧版 OpenAPI：修正为 /v1/public/file/fetch_url 并去掉 'f' 前缀
		session := strings.TrimSpace(secret)
		if v := ParseCookieMap(secret)["pubcookie"]; v != "" {
			session = v
		}
		cleanID := strings.TrimPrefix(item.ID, "f")
		payload, _ := json.Marshal(map[string]any{"session": session, "file_id": cleanID})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://rest.ctfile.com/v1/public/file/fetch_url", bytes.NewReader(payload))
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

// 确保 md5 包引用在所有构建标签下稳定
var _ = md5.New
