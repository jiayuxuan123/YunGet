package uiapp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
)

func webLoginDomainsFor(platformKey string) []string {
	switch platformKey {
	case "quark":
		return []string{"quark.cn"}
	case "baidu":
		return []string{"baidu.com"}
	case "uc":
		return []string{"uc.cn"}
	case "pan115":
		return []string{"115.com"}
	case "c139":
		return []string{"139.com"}
	case "lanzou":
		return []string{"woozooo.com"}
	case "douyin":
		return []string{"douyin.com", "iesdouyin.com"}
	case "bilibili":
		return []string{"bilibili.com"}
	case "xhs":
		return []string{"xiaohongshu.com"}
	case "pixiv":
		return []string{"pixiv.net"}
	case "kuaishou":
		return []string{"kuaishou.com"}
	case "weibo":
		return []string{"weibo.cn", "weibo.com"}
	case "acfun":
		return []string{"acfun.cn"}
	case "xunlei":
		return []string{"xunlei.com"}
	case "pan123":
		return []string{"123pan.com", "123pan.cn"}
	case "guangya":
		return []string{"guangyapan.com"}
	case "ilanzou":
		return []string{"ilanzou.com"}
	case "feijipan":
		return []string{"feijipan.com"}
	case "aliyun":
		return []string{"alipan.com", "aliyundrive.com"}
	case "tianyi":
		return []string{"189.cn"}
	case "pikpak":
		return []string{"mypikpak.com", "mypikpak.net"}
	case "weiyun":
		return []string{"weiyun.com", "qq.com"}
	case "wopan":
		return []string{"wo.cn", "mail.wo.cn"}
	case "ctfile":
		return []string{"ctfile.com", "my.ctfile.com"}
	default:
		return nil
	}
}

func collectWebLoginCookies(sess *mygo.Session, platformKey string) string {
	if sess == nil {
		return ""
	}
	domains := webLoginDomainsFor(platformKey)
	if len(domains) == 0 {
		return ""
	}
	all := make([]mygo.Cookie, 0, 32)
	for _, dom := range domains {
		if list, err := sess.Cookies.List(mygo.CookieFilter{Domain: dom}); err == nil && len(list) > 0 {
			all = append(all, list...)
		}
	}
	return formatMyGoCookies(all)
}

func evalWebLoginLocalStorage(wv *mygo.WebView, platformKey string) string {
	if wv == nil || wv.IsDestroyed() {
		return ""
	}
	var js string
	switch platformKey {
	case "aliyun":
		js = `(function(){try{return localStorage.getItem('token')||'';}catch(e){return '';}})()`
	case "pikpak":
		js = `(function(){try{var cid='YUMx5nI8ZU8Ap8pm';var storages=[window.localStorage,window.sessionStorage];function getAny(k){for(var s=0;s<storages.length;s++){var st=storages[s];if(!st)continue;var v=st.getItem(k);if(v)return v;}return '';}var sub=(getAny('current_sub')||'').trim();var device=(getAny('deviceid')||getAny('_deviceid')||'').trim();if(device.length>32)device=device.slice(-32);var cap='';var rawCap=getAny('captcha_'+cid);if(rawCap){try{var co=JSON.parse(rawCap);if(co&&co.captcha_token&&(!co.expires_at||co.expires_at>Date.now()+30000))cap=co.captcha_token;}catch(e){}}var cand=null;if(sub){var r1=getAny('credentials_'+cid+'@'+sub);if(r1){try{cand=JSON.parse(r1);}catch(e){}}}if(!cand){var r2=getAny('credentials_'+cid);if(r2){try{cand=JSON.parse(r2);}catch(e){}}}if(!cand){for(var s=0;s<storages.length&&!cand;s++){var st=storages[s];if(!st)continue;for(var i=0;i<st.length;i++){var k=st.key(i)||'';var v=st.getItem(k)||'';if(k.indexOf('credentials')===0&&(v.indexOf('access_token')>=0||v.indexOf('refresh_token')>=0)){try{cand=JSON.parse(v);break;}catch(e){}}}}}if(cand){if(device&&!cand.device_id)cand.device_id=device;if(cap&&!cand.captcha_token)cand.captcha_token=cap;if(!cand.client_id)cand.client_id=cid;if(sub&&!cand.sub)cand.sub=sub;return JSON.stringify(cand);}return getAny('token')||'';}catch(e){return '';}})()`
	case "wopan":
		js = `(function(){try{var out={};var aKeys=['accessToken','access_token','psToken','ps_token','wo_token','token','Authorization'];var rKeys=['refreshToken','refresh_token'];var storages=[window.localStorage,window.sessionStorage];for(var s=0;s<storages.length;s++){var st=storages[s];if(!st)continue;for(var j=0;j<aKeys.length&&!out.accessToken;j++){var dv=(st.getItem(aKeys[j])||'').replace(/^Bearer\s+/i,'').trim();if(dv&&dv.length>=16&&dv[0]!=='{'&&dv.indexOf(' ')<0)out.accessToken=dv;}for(var r=0;r<rKeys.length&&!out.refreshToken;r++){var rv=(st.getItem(rKeys[r])||'').trim();if(rv&&rv.length>=16&&rv[0]!=='{'&&rv.indexOf(' ')<0)out.refreshToken=rv;}}function scan(obj,d){if(!obj||d>6)return;if(typeof obj==='string'){if(obj.length>12&&obj[0]==='{'){try{scan(JSON.parse(obj),d+1);}catch(e){}}return;}if(typeof obj!=='object')return;for(var k in obj){var v=obj[k];if(typeof v==='string'){var c=v.replace(/^Bearer\s+/i,'').trim();if(!out.accessToken&&/(access_?token|ps_?token|wo_?token|^token$|authorization)/i.test(k)&&c.length>=16&&c.indexOf(' ')<0)out.accessToken=c;if(!out.refreshToken&&/refresh_?token/i.test(k)&&c.length>=16&&c.indexOf(' ')<0)out.refreshToken=c;}else{scan(v,d+1);}}}for(var s2=0;s2<storages.length;s2++){var st2=storages[s2];if(!st2)continue;for(var i=0;i<st2.length;i++){scan(st2.getItem(st2.key(i))||'',0);}}if(out.accessToken||out.refreshToken){out.clientId='1001000035';return JSON.stringify(out);}return '';}catch(e){return '';}})()`
	case "xunlei":
		js = `(function(){try{var cid='Xqp0kJBXWhwaTpB6';var sub=(localStorage.getItem('current_sub')||'').trim();var dev=(localStorage.getItem('deviceid')||'').trim();if(dev.length>32)dev=dev.slice(-32);var cap='';var rc=localStorage.getItem('captcha_'+cid);if(rc){try{var co=JSON.parse(rc);if(co&&co.captcha_token&&(!co.expires_at||co.expires_at>Date.now()+30000))cap=co.captcha_token;}catch(e){}}var cand=null;if(sub){var r1=localStorage.getItem('credentials_'+cid+'@'+sub);if(r1){try{cand=JSON.parse(r1);}catch(e){}}}if(!cand){var r2=localStorage.getItem('credentials_'+cid);if(r2){try{cand=JSON.parse(r2);}catch(e){}}}if(!cand){for(var i=0;i<localStorage.length;i++){var k=localStorage.key(i)||'';if(k.indexOf('credentials_')===0){try{var o=JSON.parse(localStorage.getItem(k)||'');if(o&&o.access_token&&o.access_token.length>20){cand=o;break;}}catch(e){}}}}if(cand&&cand.access_token&&cand.access_token.length>20){cand.client_id=cand.client_id||cid;if(dev&&!cand.device_id)cand.device_id=dev;if(cap&&!cand.captcha_token)cand.captcha_token=cap;if(sub&&!cand.sub)cand.sub=sub;return JSON.stringify(cand);}return '';}catch(e){return '';}})()`
	case "guangya", "ilanzou", "feijipan":
		js = `(function(){try{
			var keys=['accessToken','access_token','appToken','token','Authorization'];
			var storages=[window.localStorage,window.sessionStorage];
			for(var s=0;s<storages.length;s++){
				var st=storages[s]; if(!st) continue;
				for(var j=0;j<keys.length;j++){
					var dv=(st.getItem(keys[j])||'').replace(/^Bearer\s+/i,'').trim();
					if(dv&&dv.length>=20&&dv[0]!=='{'&&dv.indexOf(' ')<0) return dv;
				}
				for(var i=0;i<st.length;i++){
					var raw=st.getItem(st.key(i))||'';
					if(raw.length>20&&raw[0]==='{'){
						try{
							var o=JSON.parse(raw);
							var cand=o.accessToken||o.access_token||o.appToken||o.token||(o.data&&(o.data.accessToken||o.data.appToken||o.data.token))||'';
							if(typeof cand==='string'&&cand.length>=20&&cand.indexOf(' ')<0) return cand;
						}catch(e){}
					}
				}
			}
			return '';
		}catch(e){return '';}})()`
	case "pan123":
		js = `(function(){try{return localStorage.getItem('authorToken')||'';}catch(e){return '';}})()`
	default:
		return ""
	}
	v, err := wv.Page().Eval(js)
	if err != nil || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func extractWebLoginCredential(wv *mygo.WebView, sess *mygo.Session, platformKey string) string {
	cookieStr := collectWebLoginCookies(sess, platformKey)
	switch platformKey {
	case "aliyun", "pikpak", "pan123", "guangya", "ilanzou", "feijipan":
		return evalWebLoginLocalStorage(wv, platformKey)
	case "wopan":
		lsRaw := evalWebLoginLocalStorage(wv, platformKey)
		obj := map[string]string{}
		if lsRaw != "" {
			var parsed map[string]any
			if json.Unmarshal([]byte(lsRaw), &parsed) == nil {
				for _, k := range []string{"accessToken", "refreshToken", "clientId"} {
					if v, ok := parsed[k].(string); ok && strings.TrimSpace(v) != "" {
						obj[k] = strings.TrimSpace(v)
					}
				}
			} else {
				obj["accessToken"] = lsRaw
			}
		}
		if cookieStr != "" {
			obj["cookie"] = cookieStr
		}
		if len(obj) == 0 {
			return ""
		}
		b, _ := json.Marshal(obj)
		return string(b)
	case "xunlei":
		lsRaw := evalWebLoginLocalStorage(wv, platformKey)
		if lsRaw == "" {
			return ""
		}
		// 若 localStorage 没有 device_id，从 deviceid Cookie 补充
		if cm := parser.ParseCookieMap(cookieStr); cm["deviceid"] != "" {
			var parsed map[string]any
			if json.Unmarshal([]byte(lsRaw), &parsed) == nil {
				if cur, _ := parsed["device_id"].(string); cur == "" {
					dev := cm["deviceid"]
					if len(dev) > 32 {
						dev = dev[len(dev)-32:]
					}
					parsed["device_id"] = dev
					if b, err := json.Marshal(parsed); err == nil {
						return string(b)
					}
				}
			}
		}
		return lsRaw
	default:
		return cookieStr
	}
}

func formatMyGoCookies(cookies []mygo.Cookie) string {
	valByName := map[string]string{}
	order := make([]string, 0, len(cookies))
	for _, ck := range cookies {
		name := strings.TrimSpace(ck.Name)
		val := strings.TrimSpace(ck.Value)
		if name == "" {
			continue
		}
		prev, exists := valByName[name]
		if !exists {
			order = append(order, name)
			valByName[name] = val
		} else if prev == "" && val != "" {
			// 主域已保留非空 Cookie 时不被次域覆盖；若主域为空而次域非空则补全
			valByName[name] = val
		}
	}
	parts := make([]string, 0, len(order))
	for _, name := range order {
		if v := valByName[name]; v != "" {
			parts = append(parts, name+"="+v)
		}
	}
	return strings.Join(parts, "; ")
}

// openInAppWebLoginLocked 在主窗口内打开隔离会话的原生 WebView 登录页（Windows WebView2 / Android WebView 双端通用）。
// 自动轮询时严格经过 parser.HasPlausibleLoginCookies + parser.VerifyLoginCookie 真实接口验活，绝不误捕获游客 Cookie。
func (a *App) openInAppWebLoginLocked(kind DriveKind) {
	a.closeInAppWebLoginLocked()
	if a.win == nil {
		a.accErr = "窗口尚未就绪，请稍后重试"
		return
	}
	a.suppressFreezeThisFrame = true
	sess := mygo.NewEphemeralSession()
	wv, err := a.win.NewWebView(mygo.WebViewOptions{
		URL: kind.WebLoginURL,
		Page: mygo.PageOptions{
			Session: sess,
		},
	})
	if err != nil {
		low := strings.ToLower(err.Error())
		if strings.Contains(low, "webview2") || strings.Contains(low, "not installed") {
			a.accErr = "当前系统缺少 Microsoft Edge WebView2 运行时，无法打开应用内嵌登录页。请安装微软官方 WebView2 Runtime（go.microsoft.com/fwlink/p/?LinkId=2124703）后重启云取，或先在手机端云取登录并通过 WebDAV 加密同步账号到电脑。"
		} else {
			a.accErr = "无法打开应用内嵌网页：" + err.Error()
		}
		return
	}
	// 拦截 window.open() / target="_blank"（如 QQ/微信 OAuth 弹窗），保持在同一隔离会话内并维持 window.opener
	wv.Page().SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		if strings.TrimSpace(req.URL) == "" {
			return nil
		}
		return &mygo.WindowOptions{
			Title:  kind.DisplayName + " · 授权验证",
			Width:  540,
			Height: 680,
			Page:   mygo.PageOptions{Session: sess},
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	a.webLoginKind = kind.Key
	a.webLoginSession = sess
	a.webLoginView = wv
	a.webLoginCancel = cancel
	a.webLoginHint = "请在下方官方页面完成扫码或账号登录（自动忽略游客态，真实登录验活成功后才自动保存）…"

	domains := webLoginDomainsFor(kind.Key)
	addNew := a.accAddAsNew
	rem := a.accRemarkInput
	go func() {
		ticker := time.NewTicker(1800 * time.Millisecond)
		defer ticker.Stop()
		lastTried := ""
		var lastTriedAt time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if len(domains) == 0 {
					continue
				}
				ckStr := extractWebLoginCredential(wv, sess, kind.Key)
				if ckStr == "" {
					continue
				}
				if ckStr == lastTried && time.Since(lastTriedAt) < 10*time.Second {
					continue
				}
				if !parser.HasPlausibleLoginCookies(kind.Key, ckStr) {
					continue
				}
				lastTried = ckStr
				lastTriedAt = time.Now()
				vctx, vcancel := context.WithTimeout(ctx, 6*time.Second)
				nick, ok := a.resolver.VerifyLoginCookie(vctx, kind.Key, ckStr)
				vcancel()
				if !ok {
					continue
				}
				if nick == "" {
					nick = kind.DisplayName + "账号"
				}
				a.mu.Lock()
				if a.webLoginKind != kind.Key || a.webLoginView != wv || ctx.Err() != nil {
					a.mu.Unlock()
					return
				}
				_ = a.store.SaveAccountEx(kind.Key, nick, rem, ckStr, -1, -1, addNew)
				a.saveAccountToPluginVault(kind.Key, nick, ckStr)
				a.accCredInput = ckStr
				a.accountDialogKey = ""
				a.closeInAppWebLoginLocked()
				a.setToastLocked(kind.DisplayName + " 登录成功（" + nick + "），已加密保存")
				a.mu.Unlock()
				a.invalidate()
				return
			}
		}
	}()
}

func (a *App) closeInAppWebLoginLocked() {
	if a.webLoginCancel != nil {
		a.webLoginCancel()
		a.webLoginCancel = nil
	}
	if a.webLoginView != nil {
		wv := a.webLoginView
		a.webLoginView = nil
		go wv.Destroy()
	}
	a.webLoginSession = nil
	a.webLoginKind = ""
	a.webLoginHint = ""
}

func (a *App) renderInAppWebLoginModal(c *ui.Context, p Palette) bool {
	if a.webLoginKind == "" || a.webLoginView == nil {
		return false
	}
	kind := a.findDriveKindOrPluginLocked(a.webLoginKind)
	vw, vh := c.Size()
	modalW := float32(1060)
	if vw > 0 && vw-32 < modalW {
		modalW = vw - 32
		if modalW < 420 {
			modalW = 420
		}
	}
	modalH := float32(760)
	if vh > 0 && vh-32 < modalH {
		modalH = vh - 32
		if modalH < 360 {
			modalH = 360
		}
	}
	scrim := ui.RGBA(0x01, 0x12, 0x28, 0x77)
	ui.Box(c.Key("modal-weblogin")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(scrim).Center().Padding(16).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(modalW).FillHeight().MaxHeight(modalH).Padding(16).Gap(10).Radius(20).Background(p.Surface).Border(1, p.OutlineVariant).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, kind.DisplayName+" · 应用内嵌网页登录").FontSize(16).Bold().TextColor(p.OnSurface).Grow(1)
				if OutlinedBtn(c.Key("wl-back"), p, "← 后退").Clicked() {
					a.webLoginView.Page().GoBack()
				}
				if OutlinedBtn(c.Key("wl-reload"), p, "刷新").Clicked() {
					a.webLoginView.Page().Reload()
				}
				if OutlinedBtn(c.Key("wl-zoom-out"), p, "缩小").Clicked() {
					_, _ = a.webLoginView.Page().Eval(`(function(){var z=parseFloat(document.documentElement.style.zoom||'1')||1;z=Math.max(0.5,+(z-0.1).toFixed(2));document.documentElement.style.zoom=String(z);document.documentElement.style.overflowX='auto';if(document.body)document.body.style.overflowX='auto';})()`)
				}
				if OutlinedBtn(c.Key("wl-zoom-reset"), p, "100%").Clicked() {
					_, _ = a.webLoginView.Page().Eval(`(function(){document.documentElement.style.zoom='1';document.documentElement.style.overflowX='auto';if(document.body)document.body.style.overflowX='auto';})()`)
				}
				if OutlinedBtn(c.Key("wl-zoom-in"), p, "放大").Clicked() {
					_, _ = a.webLoginView.Page().Eval(`(function(){var z=parseFloat(document.documentElement.style.zoom||'1')||1;z=Math.min(1.5,+(z+0.1).toFixed(2));document.documentElement.style.zoom=String(z);document.documentElement.style.overflowX='auto';if(document.body)document.body.style.overflowX='auto';})()`)
				}
				if strings.TrimSpace(kind.WebLoginURL) != "" {
					if OutlinedBtn(c.Key("wl-ext"), p, "外部浏览器").Clicked() {
						_ = platform.OpenURL(kind.WebLoginURL)
						a.setToastLocked("已在系统浏览器打开登录页，可登录后复制凭证粘贴")
					}
				}
				if PrimaryBtn(c.Key("wl-extract"), p, "验证并保存登录态").Clicked() {
					sess := a.webLoginSession
					wv := a.webLoginView
					addNew := a.accAddAsNew
					rem := a.accRemarkInput
					go func() {
						ckStr := extractWebLoginCredential(wv, sess, kind.Key)
						if !parser.HasPlausibleLoginCookies(kind.Key, ckStr) {
							a.mu.Lock()
							a.webLoginHint = "当前页面尚未检测到真实登录凭证（仍是游客态），请先完成登录后再试"
							a.mu.Unlock()
							a.invalidate()
							return
						}
						vctx, vcancel := context.WithTimeout(context.Background(), 8*time.Second)
						nick, ok := a.resolver.VerifyLoginCookie(vctx, kind.Key, ckStr)
						vcancel()
						a.mu.Lock()
						if !ok {
							a.webLoginHint = "登录态校验未通过（可能尚未完全登录或已过期），请刷新页面确认已进入个人网盘后再试"
						} else {
							if nick == "" {
								nick = kind.DisplayName + "账号"
							}
							_ = a.store.SaveAccountEx(kind.Key, nick, rem, ckStr, -1, -1, addNew)
							a.saveAccountToPluginVault(kind.Key, nick, ckStr)
							a.accCredInput = ckStr
							a.accountDialogKey = ""
							a.closeInAppWebLoginLocked()
							a.setToastLocked(kind.DisplayName + " 登录态已验活并加密保存（" + nick + "）")
						}
						a.mu.Unlock()
						a.invalidate()
					}()
				}
				if OutlinedBtn(c.Key("wl-close"), p, "关闭").Clicked() {
					a.closeInAppWebLoginLocked()
				}
			})
			if a.webLoginHint != "" {
				ui.Text(c, a.webLoginHint).FontSize(12).TextColor(p.Primary)
			}
			ui.Box(c).FillWidth().Grow(1).Radius(12).Border(1, p.OutlineVariant).Children(func() {
				ui.WebView(c.Key("wl-wv-"+kind.Key), a.webLoginView).Fill()
			})
		})
	})
	return true
}

// =========================================================================
// 6 大官方网页网盘应用内嵌浏览器（1:1 复刻 DesktopWebDrivePanel）
// =========================================================================

func (a *App) getOrCreateWebDriveViewLocked(wd WebDriveMeta) (*mygo.WebView, error) {
	if a.webDriveViews == nil {
		a.webDriveViews = map[string]*mygo.WebView{}
	}
	if wv, ok := a.webDriveViews[wd.ID]; ok && wv != nil && !wv.IsDestroyed() {
		return wv, nil
	}
	if a.win == nil {
		return nil, fmt.Errorf("窗口尚未就绪")
	}
	if a.webViewInitCooldown != nil {
		if until, ok := a.webViewInitCooldown["wd-"+wd.ID]; ok && time.Now().Before(until) {
			return nil, fmt.Errorf("网页组件初始化冷却中，请稍候重试")
		}
	}
	a.suppressFreezeThisFrame = true
	sess := mygo.NewSession("yunget-webdrive-" + wd.ID)
	wv, err := a.win.NewWebView(mygo.WebViewOptions{
		URL: wd.EntryURL,
		Page: mygo.PageOptions{
			Session: sess,
		},
	})
	if err != nil {
		if a.webViewInitCooldown == nil {
			a.webViewInitCooldown = map[string]time.Time{}
		}
		a.webViewInitCooldown["wd-"+wd.ID] = time.Now().Add(5 * time.Second)
		return nil, err
	}
	a.webDriveViews[wd.ID] = wv
	return wv, nil
}

func (a *App) renderEmbeddedWebDrive(c *ui.Context, p Palette, wd WebDriveMeta) {
	wv, err := a.getOrCreateWebDriveViewLocked(wd)
	ui.Column(c).Fill().Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, wd.DisplayName+"（官方网页网盘）").FontSize(20).Bold().TextColor(p.OnSurface).Grow(1)
			if wv != nil {
				if OutlinedBtn(c.Key("wd-back-"+wd.ID), p, "← 后退").Clicked() {
					wv.Page().GoBack()
				}
				if OutlinedBtn(c.Key("wd-fwd-"+wd.ID), p, "前进 →").Clicked() {
					wv.Page().GoForward()
				}
				if OutlinedBtn(c.Key("wd-rel-"+wd.ID), p, "刷新").Clicked() {
					wv.Page().Reload()
				}
				if OutlinedBtn(c.Key("wd-home-"+wd.ID), p, "主页").Clicked() {
					wv.Page().LoadURL(wd.EntryURL)
				}
				if TonalButton(c.Key("wd-parse-"+wd.ID), p, "解析当前链接").Clicked() {
					cur := strings.TrimSpace(wv.Page().URL())
					if cur != "" {
						a.rawInput = cur
						a.currentTab = TabResolve
						a.startResolveLocked(cur)
					}
				}
			}
			if OutlinedBtn(c.Key("wd-open-ext-"+wd.ID), p, "外部浏览器打开").Clicked() {
				_ = platform.OpenURL(wd.EntryURL)
			}
		})
		if err != nil || wv == nil {
			CardSurface(c, p, 20, func() {
				ui.Text(c, "内嵌 WebView 初始化失败："+fmt.Sprint(err)).FontSize(13).TextColor(p.Error)
				ui.Text(c, "您仍可在外部浏览器打开 "+wd.EntryURL+" 并配合「云取链接助手 v2.1.0」自动接管下载。").FontSize(12).TextColor(p.OnSurfaceVariant)
			})
		} else {
			ui.Box(c).FillWidth().Grow(1).Radius(14).Border(1, p.OutlineVariant).Children(func() {
				ui.WebView(c.Key("wd-wv-"+wd.ID), wv).Fill()
			})
		}
	})
}

// =========================================================================
// 应用内媒体 / 图片预览弹窗（支持 Pixiv / 小红书 / 微博 / 网盘原图带头加载）
// =========================================================================

func isPreviewableImage(name string) bool {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	switch ext {
	case "jpg", "jpeg", "png", "webp", "gif", "bmp", "svg":
		return true
	default:
		return false
	}
}

func (a *App) openMediaPreviewLocked(item parser.ResolvedItem) {
	a.previewItem = &item
	a.previewImg = nil
	a.previewErr = ""
	a.previewBusy = true
	it := item
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		dlURL := strings.TrimSpace(it.URL)
		hdrs := map[string]string{}
		for k, v := range it.Headers {
			hdrs[k] = v
		}
		if dlURL == "" && it.Platform != "" && it.ID != "" {
			_, sec, _ := a.store.AccountSecret(it.Platform)
			u, h, err := a.resolver.ResolveDownloadLink(ctx, sec, it)
			if err != nil {
				a.mu.Lock()
				a.previewBusy = false
				a.previewErr = "获取预览地址失败：" + err.Error()
				a.mu.Unlock()
				a.invalidate()
				return
			}
			dlURL = u
			for k, v := range h {
				hdrs[k] = v
			}
		}
		if dlURL == "" {
			a.mu.Lock()
			a.previewBusy = false
			a.previewErr = "缺少可预览的图片直链"
			a.mu.Unlock()
			a.invalidate()
			return
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
		if err != nil {
			a.mu.Lock()
			a.previewBusy = false
			a.previewErr = err.Error()
			a.mu.Unlock()
			a.invalidate()
			return
		}
		for k, v := range hdrs {
			req.Header.Set(k, v)
		}
		if req.Header.Get("User-Agent") == "" {
			req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36")
		}
		resp, err := a.resolver.Client.Do(req)
		if err != nil {
			a.mu.Lock()
			a.previewBusy = false
			a.previewErr = "加载图片失败：" + err.Error()
			a.mu.Unlock()
			a.invalidate()
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			a.mu.Lock()
			a.previewBusy = false
			a.previewErr = fmt.Sprintf("图片服务器返回 HTTP %d", resp.StatusCode)
			a.mu.Unlock()
			a.invalidate()
			return
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		if err != nil {
			a.mu.Lock()
			a.previewBusy = false
			a.previewErr = "读取图片数据失败：" + err.Error()
			a.mu.Unlock()
			a.invalidate()
			return
		}
		src, err := ui.DecodeImage(data)
		a.mu.Lock()
		a.previewBusy = false
		if err != nil {
			a.previewErr = "解码图片失败：" + err.Error()
		} else {
			a.previewImg = src
			if a.previewItem != nil && a.previewItem.URL == "" {
				a.previewItem.URL = dlURL
			}
		}
		a.mu.Unlock()
		a.invalidate()
	}()
}

func (a *App) renderMediaPreviewModal(c *ui.Context, p Palette) bool {
	if a.previewItem == nil {
		return false
	}
	it := *a.previewItem
	a.renderModalShell(c, p, "media-preview", 820, "预览："+it.Name, func() {
		a.previewItem = nil
		a.previewImg = nil
		a.previewErr = ""
		a.previewBusy = false
	}, func() {
		if a.previewBusy {
			ui.Progress(c, -1).Label("正在加载原图预览…")
		} else if a.previewErr != "" {
			ui.Box(c).FillWidth().Padding(12).Radius(12).Background(p.ErrorContainer).Children(func() {
				ui.Text(c, a.previewErr).FontSize(13).TextColor(p.OnErrorContainer)
			})
		} else if a.previewImg != nil {
			ui.Box(c).FillWidth().Height(440).Radius(12).Background(p.SurfaceContainerLow).Center().Children(func() {
				ui.Image(c, a.previewImg).Fit(ui.Contain).Fill()
			})
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Textf(c, "大小：%s · 来源：%s", FormatBytes(it.Size), it.Platform).FontSize(12).TextColor(p.OnSurfaceVariant).Grow(1)
			if it.URL != "" {
				if OutlinedBtn(c.Key("prev-copy"), p, "复制直链").Clicked() {
					mygo.Clipboard.WriteText(it.URL)
					a.setToastLocked("已复制直链")
				}
			}
			if PrimaryBtn(c.Key("prev-dl"), p, "高速下载原文件").Clicked() {
				a.enqueueItemLocked(it)
				a.previewItem = nil
				a.previewImg = nil
				a.currentTab = TabDownload
				a.dlFilter = DlFilterActive
			}
		})
	})
	return true
}
