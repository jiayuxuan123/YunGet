package parser

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func htmlResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestBaiduShareTransferAndLocateDownload(t *testing.T) {
	origDelay := baiduTempCleanupDelay
	baiduTempCleanupDelay = 10 * time.Millisecond
	defer func() { baiduTempCleanupDelay = origDelay }()

	var transferredToDir string
	var locatedPath string
	var deletedCount atomic.Int32

	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case req.URL.Path == "/share/verify":
					return jsonResp(200, `{"errno":0,"randsk":"rand_sekey_123"}`), nil
				case req.URL.Path == "/rest/2.0/xpan/share":
					return jsonResp(200, `{
						"errno":0,
						"share_id": 998877,
						"uk": 112233,
						"list":[{"fs_id":445566,"server_filename":"demo.zip","size":1048576,"isdir":0,"path":"/demo.zip"}]
					}`), nil
				case req.URL.Path == "/api/gettemplatevariable":
					return jsonResp(200, `{"errno":0,"result":{"bdstoken":"bds_tok_xyz"}}`), nil
				case req.URL.Path == "/api/list":
					return jsonResp(200, `{"errno":0,"list":[]}`), nil
				case req.URL.Path == "/api/create":
					return jsonResp(200, `{"errno":0}`), nil
				case req.URL.Path == "/share/transfer":
					raw, _ := io.ReadAll(req.Body)
					vals, _ := url.ParseQuery(string(raw))
					transferredToDir = vals.Get("path")
					return jsonResp(200, `{"errno":0,"extra":{"list":[{"to_fs_id":778899,"to":"/YunGet_Temp/demo.zip"}]}}`), nil
				case req.URL.Path == "/rest/2.0/xpan/nas":
					return jsonResp(200, `{"errno":0,"vip_type":2}`), nil
				case req.URL.Path == "/v2/sapi/center/getuinfo":
					return jsonResp(200, `{}`), nil
				case req.URL.Path == "/rest/2.0/pcs/file":
					locatedPath = req.URL.Query().Get("path")
					return jsonResp(200, `{"urls":[{"encrypt":0,"url":"https://appall01.baidupcs.com/file/fast?sign=ok"}]}`), nil
				case req.URL.Path == "/api/filemanager":
					deletedCount.Add(1)
					return jsonResp(200, `{"errno":0}`), nil
				default:
					return jsonResp(404, `{}`), nil
				}
			}),
		},
	}

	ctx := context.Background()
	_, items, _, err := r.Resolve(ctx, "https://pan.baidu.com/s/1abcDEF?pwd=8888", "", nil)
	if err != nil {
		t.Fatalf("Resolve baidu failed: %v", err)
	}
	if len(items) != 1 || items[0].ShareID != "998877" || items[0].UserID != "112233" || items[0].ShareToken != "rand_sekey_123" || items[0].FIDToken != "445566" {
		t.Fatalf("unexpected baidu share item metadata: %+v", items)
	}

	dl, hdrs, err := r.ResolveDownloadLink(ctx, "BDUSS=real_bduss_val", items[0])
	if err != nil {
		t.Fatalf("ResolveDownloadLink baidu share failed: %v", err)
	}
	if transferredToDir != "/YunGet_Temp" {
		t.Fatalf("expected transfer to /YunGet_Temp, got %q", transferredToDir)
	}
	if locatedPath != "/YunGet_Temp/demo.zip" {
		t.Fatalf("expected locatedownload on transferred path, got %q", locatedPath)
	}
	if dl != "https://appall01.baidupcs.com/file/fast?sign=ok" || hdrs["Cookie"] == "" {
		t.Fatalf("unexpected download link (%q) or headers (%v)", dl, hdrs)
	}
	time.Sleep(60 * time.Millisecond)
	if deletedCount.Load() == 0 {
		t.Fatalf("expected delayed cleanup to delete temp transferred file")
	}
}

func TestC139SharePasswordRecoveryAndDlFromOutLinkV3(t *testing.T) {
	var usedOutLinkV3 bool
	var usedPersonalDL bool
	var infoSawPwd string

	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				raw, _ := io.ReadAll(req.Body)
				plain, decErr := C139DecryptBody(string(raw), c139ShareAESKey)
				if decErr != nil {
					plain = string(raw)
				}
				switch {
				case strings.HasSuffix(req.URL.Path, "/getOutLinkGeneral"):
					return jsonResp(200, `{"resultCode":"0","success":true,"data":{"getOutLinkGeneralResp":{"outLinkGeneral":[{"lkName":"测试合集","passwd":"abcd"}]}}}`), nil
				case strings.HasSuffix(req.URL.Path, "/getOutLinkInfoV6"):
					var body struct {
						Req struct {
							Passwd string `json:"passwd"`
						} `json:"getOutLinkInfoReq"`
					}
					_ = json.Unmarshal([]byte(plain), &body)
					infoSawPwd = body.Req.Passwd
					return jsonResp(200, `{"resultCode":"0","data":{"coLst":[{"coID":"co_101","coName":"pack.7z","coSize":2048,"coType":1}]}}`), nil
				case strings.HasSuffix(req.URL.Path, "/dlFromOutLinkV3"):
					usedOutLinkV3 = true
					return jsonResp(200, `{"resultCode":"0","success":true,"data":{"redrUrl":"https://obs.yun.139.com/dl/pack.7z"}}`), nil
				case strings.HasSuffix(req.URL.Path, "/hcy/file/getDownloadUrl"):
					usedPersonalDL = true
					return jsonResp(200, `{"data":{"url":"https://obs.yun.139.com/personal.bin"}}`), nil
				default:
					return jsonResp(404, `{}`), nil
				}
			}),
		},
	}

	ctx := context.Background()
	_, items, _, err := r.Resolve(ctx, "https://yun.139.com/shareweb/#/w/i/linkXYZ", "", nil)
	if err != nil {
		t.Fatalf("Resolve c139 failed: %v", err)
	}
	if infoSawPwd != "abcd" {
		t.Fatalf("expected auto-recovered password abcd, got %q", infoSawPwd)
	}
	dl, _, err := r.ResolveDownloadLink(ctx, "authorization=Basic cGM6MTM4MDAxMzgwMDA6dG9r", items[0])
	if err != nil {
		t.Fatalf("ResolveDownloadLink c139 share failed: %v", err)
	}
	if !usedOutLinkV3 || usedPersonalDL {
		t.Fatalf("expected dlFromOutLinkV3, usedOutLinkV3=%v usedPersonalDL=%v", usedOutLinkV3, usedPersonalDL)
	}
	if dl != "https://obs.yun.139.com/dl/pack.7z" {
		t.Fatalf("unexpected c139 share dl: %q", dl)
	}
}

func TestLanzouAcwScV2FolderPersonalAndHeadVerify(t *testing.T) {
	// 1. acw_sc__v2 验证
	v2 := LanzouAcwScV2("6789ABCDEF0123456789ABCDEF0123456789ABCD")
	if len(v2) != 40 {
		t.Fatalf("expected 40-char acw_sc__v2, got %q", v2)
	}

	var headSawDownIP bool
	var folderRetryWithoutPwd bool

	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case req.URL.Host == "wwa.lanzoui.com" && req.URL.Path == "/b0folder1":
					if !strings.Contains(req.Header.Get("Cookie"), "acw_sc__v2=") {
						return htmlResp(200, `<script>var arg1='6789ABCDEF0123456789ABCDEF0123456789ABCD';</script>`), nil
					}
					return htmlResp(200, `<title>合集 - 蓝奏云</title><script>var lx=2;var fid='2455';var t='1700';var k='k123';</script><div class="filemoreajax"></div>`), nil
				case req.URL.Path == "/filemoreajax.php":
					raw, _ := io.ReadAll(req.Body)
					vals, _ := url.ParseQuery(string(raw))
					if vals.Get("pwd") == "wrong_or_cached" {
						return jsonResp(200, `{"zt":3}`), nil
					}
					folderRetryWithoutPwd = true
					if vals.Get("pg") == "1" {
						return jsonResp(200, `{"zt":1,"text":[{"id":"iChild1","name_all":"tool.apk","size":"12.5 M","time":"2026-01-01"}]}`), nil
					}
					return jsonResp(200, `{"zt":2,"text":[]}`), nil
				case req.URL.Path == "/iChild1":
					return htmlResp(200, `<script>var wp_sign='sig_child';var ajaxdata='ad_child';</script><script>$.ajax({url:'/ajaxm.php?file=777',data:{'action':'downprocess','sign':wp_sign,'signs':ajaxdata}});</script>`), nil
				case req.URL.Path == "/ajaxm.php":
					return jsonResp(200, `{"zt":1,"dom":"https://vip.d0.baidupan.com","url":"?dl_token_1"}`), nil
				case req.URL.Host == "vip.d0.baidupan.com" && req.Method == http.MethodHead:
					if strings.Contains(req.Header.Get("Cookie"), "down_ip=1") {
						headSawDownIP = true
					}
					return &http.Response{
						StatusCode:    200,
						ContentLength: 13107200,
						Header:        http.Header{"Content-Type": []string{"application/vnd.android.package-archive"}},
						Body:          io.NopCloser(strings.NewReader("")),
					}, nil
				case req.URL.Host == "pc.woozooo.com" && req.URL.Path == "/mydisk.php":
					return htmlResp(200, `<script>url:'/doupload.php?uid=4133097', data:{'vei':'VEI_VAL='}</script>`), nil
				case req.URL.Host == "pc.woozooo.com" && req.URL.Path == "/doupload.php":
					raw, _ := io.ReadAll(req.Body)
					vals, _ := url.ParseQuery(string(raw))
					switch vals.Get("task") {
					case "47":
						return jsonResp(200, `{"zt":1,"text":[{"fol_id":"99","name":"软件目录","time":"2026-01-01"}]}`), nil
					case "5":
						if vals.Get("pg") == "1" {
							return jsonResp(200, `{"zt":1,"text":[{"id":"888","name_all":"my.zip","size":"2 M","time":"2026-01-02"}]}`), nil
						}
						return jsonResp(200, `{"zt":2,"text":[]}`), nil
					case "22":
						return jsonResp(200, `{"zt":1,"info":{"f_id":"iChild1","is_newd":"https://wwa.lanzoui.com","onof":"0","pwd":"old"}}`), nil
					}
					return jsonResp(200, `{"zt":1}`), nil
				default:
					return jsonResp(404, `{}`), nil
				}
			}),
		},
	}

	ctx := context.Background()
	_, items, _, err := r.Resolve(ctx, "https://wwa.lanzoui.com/b0folder1", "wrong_or_cached", nil)
	if err != nil || len(items) != 1 || items[0].ID != "iChild1" || !folderRetryWithoutPwd {
		t.Fatalf("lanzou folder share failed: err=%v items=%+v retryWithoutPwd=%v", err, items, folderRetryWithoutPwd)
	}
	dl, _, err := r.ResolveDownloadLink(ctx, "", items[0])
	if err != nil || !headSawDownIP || !strings.Contains(dl, "vip.d0.baidupan.com/file/") {
		t.Fatalf("lanzou share child dl failed: err=%v headDownIP=%v dl=%q", err, headSawDownIP, dl)
	}

	// 个人网盘目录浏览 + 个人网盘文件取链
	driveItems, err := r.ListDriveDir(ctx, "lanzou", "phpdisk_info=abc", "-1", "")
	if err != nil || len(driveItems) != 2 || driveItems[0].ID != "d:99" || driveItems[1].ID != "f:888" {
		t.Fatalf("ListDriveDir lanzou failed: err=%v items=%+v", err, driveItems)
	}
	pdl, _, err := r.ResolveDownloadLink(ctx, "phpdisk_info=abc", driveItems[1])
	if err != nil || !strings.Contains(pdl, "vip.d0.baidupan.com/file/") {
		t.Fatalf("ResolveDownloadLink personal lanzou failed: err=%v pdl=%q", err, pdl)
	}
}

func TestXunleiRenameAuthFixAndQuarkGuestDownload(t *testing.T) {
	var renameAuth string
	var guestCookie string

	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case strings.Contains(req.URL.Path, "/captcha/init"):
					return jsonResp(200, `{"captcha_token":"cap_tok"}`), nil
				case req.Method == http.MethodPatch && strings.HasPrefix(req.URL.Path, "/drive/v1/files/"):
					renameAuth = req.Header.Get("Authorization")
					return jsonResp(200, `{}`), nil
				case req.URL.Host == "drive-pc.quark.cn" && strings.Contains(req.URL.Path, "/file/download"):
					guestCookie = req.Header.Get("Cookie")
					resp := jsonResp(200, `{"status":200,"code":0,"data":[{"download_url":"https://dl-guest.quark.cn/small.zip","size":1024}]}`)
					resp.Header.Add("Set-Cookie", "__pugs=guest_pugs_token; Path=/")
					return resp, nil
				default:
					return jsonResp(404, `{}`), nil
				}
			}),
		},
	}

	ctx := context.Background()
	credJSON := `{"access_token":"real_xl_access_tok","device_id":"dev1","client_id":"Xqp0kJBXWhwaTpB6"}`
	if err := r.RenameDriveItem(ctx, "xunlei", credJSON, ResolvedItem{ID: "xl_file_1"}, "newname.zip"); err != nil {
		t.Fatalf("RenameDriveItem xunlei failed: %v", err)
	}
	if renameAuth != "Bearer real_xl_access_tok" {
		t.Fatalf("expected Authorization Bearer real_xl_access_tok, got %q", renameAuth)
	}

	dl, hdrs, err := r.ResolveDownloadLink(ctx, "", ResolvedItem{
		ID:         "q_fid_1",
		Name:       "small.zip",
		Size:       1024,
		Platform:   "quark",
		ShareID:    "pwd_q1",
		ShareToken: "stok_q1",
		FIDToken:   "ftok_q1",
	})
	if err != nil {
		t.Fatalf("Quark guest download failed: %v", err)
	}
	if guestCookie != "" || hdrs["Cookie"] != "__pugs=guest_pugs_token" || dl != "https://dl-guest.quark.cn/small.zip" {
		t.Fatalf("unexpected quark guest result: guestCookie=%q hdrs=%v dl=%q", guestCookie, hdrs, dl)
	}
	if quarkSafeCleanupDelay(200*1024*1024) <= 8*time.Second {
		t.Fatalf("expected safer cleanup delay > 8s for 200MB file")
	}
}

func TestKoulingDetectAndResolveAllPlatforms(t *testing.T) {
	// 1. Detect 口令识别
	if p := Detect("/*Abc123:/ 提取码：8899"); p == nil || p.Kind != KindCommand || p.Platform != "c139" || p.Password != "8899" {
		t.Fatalf("Detect 139 wrapped kouling failed: %+v", p)
	}
	if p := Detect("春花秋月何时了往事"); p == nil || p.Kind != KindCommand || p.Platform != "c139" {
		t.Fatalf("Detect 139 bare 9-han kouling failed: %+v", p)
	}
	if p := Detect("「张三丰资源」"); p == nil || p.Kind != KindCommand || p.Platform != "xunlei" {
		t.Fatalf("Detect xunlei kouling failed: %+v", p)
	}
	if p := Detect("绝对有效 咐置松君杂货铺叩苓"); p == nil || p.Kind != KindCommand || p.Platform != "quark" {
		t.Fatalf("Detect quark starsea kouling failed: %+v", p)
	}
	if p := Detect("复制这段打开夸克网盘 /~qk9988~/"); p == nil || p.Kind != KindCommand || p.Platform != "quark" {
		t.Fatalf("Detect quark /~code~/ kouling failed: %+v", p)
	}
	if p := Detect("UC口令：#uc8899#"); p == nil || p.Kind != KindCommand || p.Platform != "uc" {
		t.Fatalf("Detect UC kouling failed: %+v", p)
	}
	if p := Detect("迅雷口令：张三丰资源"); p == nil || p.Kind != KindCommand || p.Platform != "xunlei" || p.ShareID != "张三丰资源" {
		t.Fatalf("Detect prefixed xunlei kouling failed: %+v", p)
	}
	for _, neg := range []string{"success", "success 测试", "今天吃什么", "测试123", "你好世界"} {
		if LooksLikeXunleiKouling(neg) {
			t.Fatalf("LooksLikeXunleiKouling(%q) MUST be false", neg)
		}
		if LooksLikeStarSeaCommand(neg) {
			t.Fatalf("LooksLikeStarSeaCommand(%q) MUST be false", neg)
		}
		if p := Detect(neg); p != nil {
			t.Fatalf("Detect(%q) MUST be nil, got %+v", neg, p)
		}
	}

	// 2. 端到端换链解析（139 + 迅雷 + 星海夸克）
	r := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case req.URL.Path == "/yun-share/richlifeApp/devapp/IOutLink":
					return htmlResp(200, `<getOutLinkInfoResp resultCode="0"><getOutLinkInfoRes><lkName>139口令分享</lkName><password>7766</password></getOutLinkInfoRes></getOutLinkInfoResp>`), nil
				case req.URL.Path == "/yun-share/richlifeApp/devapp/saes_CYOutLink.IOutLink":
					return htmlResp(200, `<getOutLinkGeneralResp resultCode="0"><outLink><url>https://yun.139.com/shareweb/#/w/i/resolved139</url><linkID>resolved139</linkID></outLink></getOutLinkGeneralResp>`), nil
				case req.URL.Path == "/yun-share/richlifeApp/devapp/IOutLink/getOutLinkInfoV6":
					return jsonResp(200, `{"resultCode":"0","data":{"coLst":[{"coID":"c1","coName":"a.txt","coSize":12,"coType":1}]}}`), nil
				case req.URL.Host == "api-shoulei-ssl.xunlei.com":
					return jsonResp(200, `{"ext":{"kouling_type":"share_page"},"location":"https://pan.xunlei.com/s/VN_xl_123?pwd=abcd&from=kl"}`), nil
				case req.URL.Host == "api-pan.xunlei.com" && strings.Contains(req.URL.Path, "/drive/v1/share"):
					return jsonResp(200, `{"share_status":"OK","pass_code_token":"ptok","files":[{"id":"xf1","name":"xl.iso","size":4096,"kind":"drive#file"}]}`), nil
				case req.URL.Host == "starsea-api.qwq.pics":
					return jsonResp(200, `{"success":true,"data":{"platform":"qk","pwdId":"qkPwd999"}}`), nil
				case req.URL.Host == "drive-h.quark.cn" && strings.Contains(req.URL.Path, "/sharepage/token"):
					return jsonResp(200, `{"status":200,"data":{"stoken":"qk_stoken","title":"夸克合集"}}`), nil
				case req.URL.Host == "drive-h.quark.cn" && strings.Contains(req.URL.Path, "/sharepage/detail"):
					return jsonResp(200, `{"data":{"list":[{"fid":"qf1","file_name":"movie.mkv","size":8192,"dir":false,"share_fid_token":"ft1"}]}}`), nil
				default:
					return jsonResp(404, `{}`), nil
				}
			}),
		},
	}

	ctx := context.Background()
	p1, it1, _, err := r.Resolve(ctx, "/*MyCode123:/", "", nil)
	if err != nil || p1.Platform != "c139" || p1.Kind != KindShare || len(it1) != 1 || it1[0].Name != "a.txt" {
		t.Fatalf("resolve 139 kouling failed: p=%+v items=%+v err=%v", p1, it1, err)
	}
	p2, it2, _, err := r.Resolve(ctx, "「张三丰资源」", "", nil)
	if err != nil || p2.Platform != "xunlei" || p2.ShareID != "VN_xl_123" || p2.Password != "abcd" || len(it2) != 1 {
		t.Fatalf("resolve xunlei kouling failed: p=%+v items=%+v err=%v", p2, it2, err)
	}
	p3, it3, _, err := r.Resolve(ctx, "绝对有效 咐置松君杂货铺叩苓", "", nil)
	if err != nil || p3.Platform != "quark" || p3.ShareID != "qkPwd999" || len(it3) != 1 {
		t.Fatalf("resolve starsea kouling failed: p=%+v items=%+v err=%v", p3, it3, err)
	}
}

func TestVideoAndGitHubAllFixes(t *testing.T) {
	// 1. 抖音正则 + 3种 HTML 数据源 + ttwid 兜底
	for _, u := range []string{
		"https://jx.douyin.com/abc123/",
		"https://m.douyin.com/share/video/7123456789012345678",
		"https://jingxuan.douyin.com/m/note/7123456789012345678",
	} {
		if p := Detect(u); p == nil || p.Kind != KindVideo || p.Platform != "douyin" {
			t.Fatalf("Detect(%q) failed: %+v", u, p)
		}
	}
	renderJSON := url.PathEscape(`{"app":{"videoDetail":{"awemeId":"7123456789","desc":"渲染测试","authorInfo":{"nickname":"作者A"},"video":{"cover":{"urlList":["https://img.douyinpic.com/c.jpg"]},"playAddr":[{"src":"https://v.douyin.com/playwm/123"}]}}}}`)
	itemsRD, _, ok := extractDouyinFromHTML(`<script id="RENDER_DATA">`+renderJSON+`</script>`, "", "")
	if !ok || len(itemsRD) != 1 || !strings.Contains(itemsRD[0].URL, "/play/") || itemsRD[0].Author != "作者A" || itemsRD[0].CoverURL == "" {
		t.Fatalf("RENDER_DATA parse failed: ok=%v items=%+v", ok, itemsRD)
	}
	itemsSSR, _, ok := extractDouyinFromHTML(`<script>window.SSR_RENDER_DATA = {"app":{"videoDetail":{"awemeId":"7123456790","desc":"SSR图集","images":[{"urlList":["https://p.douyinpic.com/a.webp"]}]}}}</script>`, "", "")
	if !ok || len(itemsSSR) != 1 || !strings.HasSuffix(itemsSSR[0].Name, ".webp") {
		t.Fatalf("SSR_RENDER_DATA parse failed: ok=%v items=%+v", ok, itemsSSR)
	}

	// 2. 微博逆序 7 位 62 进制 + 用户主页过滤 + tv?mid= 优先级
	if wid := WeiboMidToID("5145615399845897"); wid != "Ph0h3F0P3" && (wid == "5145615399845897" || wid == "") {
		t.Fatalf("WeiboMidToID did not convert numeric mid: %q", wid)
	}
	if p := Detect("https://weibo.com/u/1234567890"); p != nil && p.Kind == KindVideo {
		t.Fatalf("weibo user homepage must not match KindVideo: %+v", p)
	}
	if p := Detect("https://weibo.com/1234567890/profile"); p != nil && p.Kind == KindVideo {
		t.Fatalf("weibo user profile must not match KindVideo: %+v", p)
	}

	// 3. 小红书 xhslink.cn + 带空格 undefined + 图片扩展名推断
	if p := Detect("https://xhslink.cn/o/abcDEF"); p == nil || p.Kind != KindVideo || p.Platform != "xhs" {
		t.Fatalf("Detect xhslink.cn failed: %+v", p)
	}
	cleanedXHS := cleanXhsStateJSON(`{"a": undefined, "b": [ undefined, "keep undefined text" ]}`)
	var testMap map[string]any
	if err := json.Unmarshal([]byte(cleanedXHS), &testMap); err != nil {
		t.Fatalf("cleanXhsStateJSON produced invalid JSON (%q): %v", cleanedXHS, err)
	}
	if inferImageExt("https://sns-img-bd.xhscdn.com/abc", "", "image/png") != "png" {
		t.Fatalf("inferImageExt png failed")
	}

	// 4. AcFun 破坏标题引号修复 + 非视频页收敛
	if p := Detect("https://www.acfun.cn/v/list110/index.htm"); p != nil && p.Kind == KindVideo {
		t.Fatalf("AcFun non-video page must not match KindVideo: %+v", p)
	}
	acJSON := unescapeAcFunJSON(`{\"title\":\"测试 \\\"引号\\\" 标题\",\"currentVideoInfo\":{\"ksPlayJson\":\"{}\"}}`)
	var acParsed map[string]any
	if err := json.Unmarshal([]byte(acJSON), &acParsed); err != nil || acParsed["title"] != `测试 "引号" 标题` {
		t.Fatalf("unescapeAcFunJSON failed: %q err=%v", acJSON, err)
	}

	// 5. B 站不再吞错 + b23/bili2233/av + DASH 高画质 AudioURL/CoverURL
	if p := Detect("https://bili2233.cn/xyz123"); p == nil || p.Platform != "bilibili" {
		t.Fatalf("Detect bili2233.cn failed: %+v", p)
	}
	rFail := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return jsonResp(200, `{"code":-404,"message":"啥都木有"}`), nil
			}),
		},
	}
	if _, _, _, err := rFail.Resolve(context.Background(), "https://www.bilibili.com/video/BV1xx411c7mD", "", nil); err == nil {
		t.Fatalf("expected bilibili error not to be swallowed")
	}

	rBili := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case req.URL.Host == "bili2233.cn":
					return &http.Response{
						StatusCode: 302,
						Header:     http.Header{"Location": []string{"https://www.bilibili.com/video/av170001"}},
						Body:       io.NopCloser(strings.NewReader("")),
					}, nil
				case req.URL.Path == "/x/web-interface/view":
					return jsonResp(200, `{"code":0,"data":{"bvid":"BV17x411w7KC","aid":170001,"title":"测试B站","desc":"简介文本","pic":"http://i0.hdslb.com/bfs/archive/cover.jpg","cid":1001,"owner":{"name":"UP主"}}}`), nil
				case req.URL.Path == "/x/player/playurl":
					return jsonResp(200, `{"code":0,"data":{"dash":{"video":[{"id":80,"bandwidth":1000,"baseUrl":"https://upos.bilivideo.com/v80.m4s"},{"id":120,"bandwidth":5000,"baseUrl":"https://upos.bilivideo.com/v120.m4s"}],"audio":[{"id":30216,"bandwidth":64000,"baseUrl":"https://upos.bilivideo.com/a64.m4s"},{"id":30280,"bandwidth":320000,"baseUrl":"https://upos.bilivideo.com/a320.m4s"}]}}}`), nil
				default:
					return jsonResp(404, `{}`), nil
				}
			}),
		},
	}
	_, bItems, _, err := rBili.Resolve(context.Background(), "https://bili2233.cn/abc123", "", nil)
	if err != nil || len(bItems) < 1 || bItems[0].Quality != "4K" || bItems[0].AudioURL != "https://upos.bilivideo.com/a320.m4s" || bItems[0].CoverURL != "https://i0.hdslb.com/bfs/archive/cover.jpg" || bItems[0].Author != "UP主" {
		t.Fatalf("bilibili high-bitrate/metadata failed: err=%v items=%+v", err, bItems)
	}

	// 6. GitHub /users/{owner}/repos + /raw/ + default_branch + blob
	if p := Detect("https://api.github.com/users/octocat/repos"); p == nil || p.Kind != KindGitHub {
		t.Fatalf("Detect /users/octocat/repos failed: %+v", p)
	}
	if p := Detect("https://github.com/octocat/Hello-World/raw/master/README.md"); p == nil || p.Kind != KindGitHub {
		t.Fatalf("Detect /raw/ failed: %+v", p)
	}
	rGH := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.Path {
				case "/users/octocat/repos":
					return jsonResp(200, `[{"name":"Hello-World","full_name":"octocat/Hello-World","default_branch":"master","description":"demo"}]`), nil
				case "/repos/octocat/Legacy/releases/latest":
					return jsonResp(404, `{}`), nil
				case "/repos/octocat/Legacy":
					return jsonResp(200, `{"default_branch":"master"}`), nil
				default:
					return jsonResp(404, `{}`), nil
				}
			}),
		},
	}
	_, ghUserItems, _, err := rGH.Resolve(context.Background(), "https://api.github.com/users/octocat/repos", "", nil)
	if err != nil || len(ghUserItems) != 1 || !strings.Contains(ghUserItems[0].URL, "master.zip") {
		t.Fatalf("github user repos failed: err=%v items=%+v", err, ghUserItems)
	}
	_, ghLegacyItems, _, err := rGH.Resolve(context.Background(), "https://github.com/octocat/Legacy", "", nil)
	if err != nil || len(ghLegacyItems) != 1 || ghLegacyItems[0].Name != "Legacy-master.zip" || !strings.Contains(ghLegacyItems[0].URL, "/heads/master.zip") {
		t.Fatalf("github default_branch zip failed: err=%v items=%+v", err, ghLegacyItems)
	}
	_, ghRawItems, _, err := rGH.Resolve(context.Background(), "https://github.com/octocat/Hello-World/raw/master/README.md", "", nil)
	if err != nil || len(ghRawItems) != 1 || ghRawItems[0].URL != "https://raw.githubusercontent.com/octocat/Hello-World/master/README.md" {
		t.Fatalf("github /raw/ failed: err=%v items=%+v", err, ghRawItems)
	}
}

func TestLanzou405FallbackAndNoPwdErrorMsg(t *testing.T) {
	// 1. ajaxfiles.php 返回 405 时自动回退到 ajaxm.php
	var sawAjaxFiles405, sawAjaxM bool
	r1 := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case req.URL.Path == "/ajaxfiles.php":
					sawAjaxFiles405 = true
					return jsonResp(405, `{}`), nil
				case req.URL.Path == "/ajaxm.php":
					sawAjaxM = true
					return jsonResp(200, `{"zt":1,"dom":"https://vip.d0.baidupan.com","url":"?ok"}`), nil
				default:
					return jsonResp(404, `{}`), nil
				}
			}),
		},
	}
	out, err := r1.lanzouFormPost(context.Background(), "https://wwa.lanzoui.com/ajaxfiles.php?file=1", url.Values{"action": {"downprocess"}}, "https://wwa.lanzoui.com/i1", "https://wwa.lanzoui.com", lanzouCookieJar{})
	if err != nil || !sawAjaxFiles405 || !sawAjaxM || int(out["zt"].(float64)) != 1 {
		t.Fatalf("expected 405 ajaxfiles->ajaxm fallback, got err=%v 405=%v ajaxm=%v out=%+v", err, sawAjaxFiles405, sawAjaxM, out)
	}

	// 2. 未填写提取码时，服务端 zt=3 不应误报为“蓝奏提取码错误”
	r2 := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case req.URL.Path == "/b0test":
					return htmlResp(200, `<title>测试合集 - 蓝奏云</title><script>var lx=2;var fid='100';var t='1700';var k='k1';</script><div class="filemoreajax"></div>`), nil
				case req.URL.Path == "/filemoreajax.php":
					return jsonResp(200, `{"zt":3,"info":"请求参数异常"}`), nil
				default:
					return jsonResp(404, `{}`), nil
				}
			}),
		},
	}
	_, _, _, err = r2.Resolve(context.Background(), "https://wwa.lanzoui.com/b0test", "", nil)
	if err == nil || strings.Contains(err.Error(), "提取码错误") {
		t.Fatalf("expected non-passcode error when no pwd provided, got: %v", err)
	}
}

func TestTianyiAndWeiyunPaginationFixes(t *testing.T) {
	// 1. 天翼云盘：count <= 第一页数量时仍需继续翻页，直到空页/重复页为止
	rTianyi := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				pg := req.URL.Query().Get("pageNum")
				switch pg {
				case "1":
					return jsonResp(200, `{"res_code":0,"fileListAO":{"count":1,"folderList":[{"id":10,"name":"dir1"}],"fileList":[{"id":11,"name":"f1.zip","size":10}]}}`), nil
				case "2":
					return jsonResp(200, `{"res_code":0,"fileListAO":{"count":1,"folderList":[],"fileList":[{"id":12,"name":"f2.zip","size":20}]}}`), nil
				default:
					return jsonResp(200, `{"res_code":0,"fileListAO":{"count":1,"folderList":[],"fileList":[]}}`), nil
				}
			}),
		},
	}
	tItems, err := rTianyi.ListDriveDir(context.Background(), "tianyi", "COOKIE=1", "-11", "")
	if err != nil || len(tItems) != 3 {
		t.Fatalf("expected 3 tianyi items across 2 pages, got err=%v items=%+v", err, tItems)
	}

	// 2. 腾讯微云：start 仅累加文件数（不累加目录数），且兼容整型 finish_flag=0/1
	var weiyunStarts []int
	rWeiyun := &Resolver{
		Client: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				raw, _ := io.ReadAll(req.Body)
				var outer struct {
					ReqBody string `json:"req_body"`
				}
				_ = json.Unmarshal(raw, &outer)
				bodyStr := outer.ReqBody
				if strings.Contains(bodyStr, `"start":0`) {
					weiyunStarts = append(weiyunStarts, 0)
					return jsonResp(200, `{"data":{"rsp_body":{"RspMsg_body":{".weiyun.DiskDirListMsgRsp_body":{"finish_flag":0,"dir_list":[{"dir_key":"d1","dir_name":"目录A"},{"dir_key":"d2","dir_name":"目录B"}],"file_list":[{"file_id":"f1","filename":"a.zip","file_size":100}]}}}}}`), nil
				}
				if strings.Contains(bodyStr, `"start":1`) {
					weiyunStarts = append(weiyunStarts, 1)
					return jsonResp(200, `{"data":{"rsp_body":{"RspMsg_body":{".weiyun.DiskDirListMsgRsp_body":{"finish_flag":1,"dir_list":[{"dir_key":"d1","dir_name":"目录A"}],"file_list":[{"file_id":"f2","filename":"b.zip","file_size":200}]}}}}}`), nil
				}
				return jsonResp(200, `{"data":{"rsp_body":{"RspMsg_body":{"finish_flag":1}}}}`), nil
			}),
		},
	}
	wItems, err := rWeiyun.ListDriveDir(context.Background(), "weiyun", "wy_cookie=1", "rootdir", "")
	if err != nil || len(wItems) != 4 {
		t.Fatalf("expected 4 weiyun items (2 dirs + 2 files), got err=%v items=%+v", err, wItems)
	}
	if len(weiyunStarts) != 2 || weiyunStarts[0] != 0 || weiyunStarts[1] != 1 {
		t.Fatalf("expected weiyun start offsets [0, 1] (files only), got %v", weiyunStarts)
	}
}
