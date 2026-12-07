package uiapp

import (
	"embed"
	"sync"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"
)

//go:embed assets/*.png
var mobileAssetFS embed.FS

var (
	mobileImgOnce  sync.Once
	mobileImgCache map[string]ui.ImageSource

	// 直接来自原版 app/src/main/res/drawable/logo_feijipan.xml 与 logo_ctfile.xml
	svgLogoFeijipan = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 96 96"><path fill="#1677FF" d="M22,18h52a8,8 0,0 1,8 8v44a8,8 0,0 1,-8 8h-52a8,8 0,0 1,-8 -8v-44a8,8 0,0 1,8 -8z"/><path fill="#FFFFFF" d="M23,33l51,-13 -19,55 -10,-20zM33,43l12,9 17,-24 -24,18z"/></svg>`))
	svgLogoCtfile   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 96 96"><path fill="#F47B20" d="M48,6a42,42 0,1 0,0 84a42,42 0,1 0,0 -84z"/><path fill="#FFFFFF" d="M42,25h12v27h14l-20,23 -20,-23h14z"/></svg>`))
)

var platformLogoFileMap = map[string]string{
	"quark":     "assets/logo_quark.png",
	"baidu":     "assets/logo_baidu.png",
	"uc":        "assets/logo_uc.png",
	"xunlei":    "assets/logo_xunlei.png",
	"c139":      "assets/logo_c139.png",
	"pan123":    "assets/logo_123pan.png",
	"pan115":    "assets/logo_pan115.png",
	"guangya":   "assets/logo_guangya.png",
	"ilanzou":   "assets/logo_ilanzou.png",
	"lanzou":    "assets/logo_lanzou.png",
	"bilibili":  "assets/logo_bilibili.png",
	"douyin":    "assets/logo_douyin.png",
	"kuaishou":  "assets/logo_kuaishou.png",
	"xhs":       "assets/logo_xhs.png",
	"pixiv":     "assets/logo_pixiv.png",
	"acfun":     "assets/logo_acfun.png",
	"weibo":     "assets/logo_weibo.png",
	"github":    "assets/logo_github.png",
	"app_mark":  "assets/yunget_mark_approved.png",
	"weixin_qr": "assets/weixin.png",
	"alipay_qr": "assets/alipay_qr.png",
}

func loadMobileImage(key string) ui.ImageSource {
	mobileImgOnce.Do(func() {
		mobileImgCache = map[string]ui.ImageSource{}
		for k, path := range platformLogoFileMap {
			if raw, err := mobileAssetFS.ReadFile(path); err == nil && len(raw) > 0 {
				if src, err := ui.DecodeImage(raw); err == nil {
					mobileImgCache[k] = src
				}
			}
		}
	})
	return mobileImgCache[key]
}

// RenderPlatformLogo 1:1 对齐原版 PlatformLogos.kt，优先渲染真实 PNG/SVG 平台图标，无素材时回退到二级容器圆角字标。
func RenderPlatformLogo(c *ui.Context, s M3Scheme, key, fallback string, size float32) {
	if key == "feijipan" {
		ui.Icon(c, svgLogoFeijipan).Size(size, size)
		return
	}
	if key == "ctfile" {
		ui.Icon(c, svgLogoCtfile).Size(size, size)
		return
	}
	if src := loadMobileImage(key); src != nil {
		ui.Box(c).Width(size).Height(size).Radius(size * 0.25).Children(func() {
			ui.Image(c, src).Fit(ui.Contain).Width(size).Height(size)
		})
		return
	}
	r := size * 0.4
	if r > 16 {
		r = 16
	}
	ui.Box(c).Width(size).Height(size).Radius(r).Background(s.SecondaryContainer).Center().Children(func() {
		ui.Text(c, fallback).FontSize(size * 0.34).Bold().TextColor(s.OnSecondaryContainer)
	})
}

// RenderAppMark 渲染原版云取官方应用标（yunget_mark_approved.png）。
func RenderAppMark(c *ui.Context, s M3Scheme, size float32) {
	if src := loadMobileImage("app_mark"); src != nil {
		ui.Image(c, src).Fit(ui.Contain).Width(size).Height(size)
		return
	}
	ui.Box(c).Width(size).Height(size).Radius(size * 0.25).Background(s.Primary).Center().Children(func() {
		ui.Text(c, "云取").FontSize(size * 0.32).Bold().TextColor(s.OnPrimary)
	})
}
