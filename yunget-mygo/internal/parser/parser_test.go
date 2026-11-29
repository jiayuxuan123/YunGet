package parser

import "testing"

func TestDetectBaiduFragmentAndVideoLinks(t *testing.T) {
	// 社区实报链接：带 dp-logid 与 #/home/%2F/%2F
	p := Detect("https://pan.baidu.com/s/1vBf_j7C_3yIz6X-Ix29u5A?dp-logid=60380500563641460002&pwd=1234#/home/%2F/%2F")
	if p == nil || p.Platform != "baidu" || p.ShareID != "vBf_j7C_3yIz6X-Ix29u5A" || p.Password != "1234" {
		t.Fatalf("unexpected baidu parse: %+v", p)
	}
	v := Detect("https://www.bilibili.com/video/BV1xx411c7mD/")
	if v == nil || v.Kind != KindVideo || v.Platform != "bilibili" {
		t.Fatalf("unexpected video parse: %+v", v)
	}
	g := Detect("https://github.com/jiayuxuan123/YunGet/releases/tag/v2.7.48")
	if g == nil || g.Kind != KindGitHub {
		t.Fatalf("unexpected github parse: %+v", g)
	}
	sk, sv := Pan123MakeSign("/b/api/file/list/new", 1700000000)
	if sk == "" || len(sv) < 10 {
		t.Fatalf("unexpected pan123 sign: sk=%q sv=%q", sk, sv)
	}
}

func TestCryptoAndSignaturesParity(t *testing.T) {
	// 1. 115 RSA/XOR encode smoke test
	key := []byte("0123456789abcdef")
	enc115, err := Pan115Encode(`{"pickcode":"abc123456"}`, key)
	if err != nil || len(enc115) < 100 {
		t.Fatalf("Pan115Encode failed: err=%v len=%d", err, len(enc115))
	}

	// 2. 139 AES-CBC encrypt/decrypt round-trip + mcloud-sign
	plain139 := `{"getOutLinkInfoReq":{"linkID":"demo123","pCaID":"root"}}`
	enc139, err := C139EncryptBody(plain139, c139ShareAESKey)
	if err != nil {
		t.Fatalf("C139EncryptBody failed: %v", err)
	}
	dec139, err := C139DecryptBody(enc139, c139ShareAESKey)
	if err != nil || dec139 != plain139 {
		t.Fatalf("C139DecryptBody mismatch: got=%q err=%v", dec139, err)
	}
	sign139 := C139CalSign(plain139, "2026-11-25 12:00:00", "abcdef0123456789")
	if len(sign139) != 32 {
		t.Fatalf("C139CalSign invalid length: %q", sign139)
	}

	// 3. Feijipan & ILanzou AES-ECB round-trip
	fpEnc, err := FeijipanEncrypt("https://cdn.example.com/file.zip")
	if err != nil {
		t.Fatalf("FeijipanEncrypt failed: %v", err)
	}
	fpDec, err := FeijipanDecrypt(fpEnc)
	if err != nil || fpDec != "https://cdn.example.com/file.zip" {
		t.Fatalf("FeijipanDecrypt mismatch: got=%q err=%v", fpDec, err)
	}
	ilEnc, err := ILanzouEncrypt("12345|")
	if err != nil || len(ilEnc) < 16 {
		t.Fatalf("ILanzouEncrypt failed: %v", err)
	}

	// 4. Xunlei 10-salt MD5 captcha sign
	xlSign := XunleiCaptchaSign("78a70629a2b17d0b4302317ffa94807a", "1700000000000")
	if len(xlSign) != 34 || xlSign[:2] != "1." {
		t.Fatalf("unexpected XunleiCaptchaSign: %q", xlSign)
	}
}

func TestVideoHelpersParity(t *testing.T) {
	// extractInlineJSON 括号配平 + 转义引号
	html := `<script>window.INIT_STATE = {"photo":{"caption":"a } \"b\" c","id":1}}; var x=1;</script>`
	got, ok := extractInlineJSON(html, "window.INIT_STATE")
	if !ok || got != `{"photo":{"caption":"a } \"b\" c","id":1}}` {
		t.Fatalf("extractInlineJSON failed: ok=%v got=%q", ok, got)
	}
	// 小红书去水印 CDN 换算
	clean := XhsWatermarkFreeURL("https://sns-webpic-qc.xhscdn.com/202501011200/0f5e/1040g0083123abc!nd_dft_wlteh_webp_3")
	if clean != "https://sns-img-bd.xhscdn.com/1040g0083123abc" {
		t.Fatalf("XhsWatermarkFreeURL mismatch: %q", clean)
	}
	// 微博 mid2id
	if wid := WeiboMidToID("P5kWdcfDe"); wid == "" {
		t.Fatalf("WeiboMidToID returned empty")
	}
	// 全平台链接识别覆盖
	samples := map[string]string{
		"https://pan.xunlei.com/s/VN12345678?pwd=abcd":              "xunlei",
		"https://yun.139.com/shareweb/#/w/i/2i5abcDEF123":           "c139",
		"https://115cdn.com/s/sw3abc12345?password=9999":            "pan115",
		"https://www.guangyapan.com/s/gy987654":                     "guangya",
		"https://www.feijipan.com/s/abc12345":                       "feijipan",
		"https://www.ilanzou.com/s/ilz12345":                        "ilanzou",
		"https://wwa.lanzoui.com/iAbc12345":                         "lanzou",
		"https://www.acfun.cn/v/ac12345678":                         "acfun",
		"https://v.kuaishou.com/abcDEF":                             "kuaishou",
		"https://www.pixiv.net/artworks/123456789":                  "pixiv",
		"https://www.xiaohongshu.com/explore/65a1b2c3d4e5f60718293a4b": "xhs",
		"https://weibo.com/1234567890/P5kWdcfDe":                    "weibo",
		"https://v.douyin.com/iRNBxyz/":                             "douyin",
	}
	for u, want := range samples {
		p := Detect(u)
		if p == nil || p.Platform != want {
			t.Fatalf("Detect(%q) = %+v, want platform %q", u, p, want)
		}
	}
}
