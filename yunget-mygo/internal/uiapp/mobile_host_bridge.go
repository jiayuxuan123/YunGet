package uiapp

import (
	"context"
	"runtime"
	"time"

	"github.com/egoist/mygo"
)

// Android 原生宿主能力桥接（通过 dev.mygo.YunGetHostPlugin 注册的 "yunget.host" 插件）。
// 在 Windows 或测试环境下 mygo.Native("yunget.host").Available() 为 false，全部调用零副作用安全降级。

func hostBridgeCall(method string, args any, out any) bool {
	if runtime.GOOS != "android" {
		return false
	}
	n := mygo.Native("yunget.host")
	if !n.Available() {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return n.Call(ctx, method, args, out) == nil
}

func (a *App) refreshAndroidDynamicColors() {
	var res map[string]string
	if hostBridgeCall("getDynamicColors", map[string]any{}, &res) && len(res) > 0 {
		a.mu.Lock()
		a.dynamicColorsCache = res
		a.dynamicColorsFetched = true
		a.mu.Unlock()
		a.invalidate()
	}
}

func hostSetLauncherIcon(variant int) bool {
	var ok bool
	return hostBridgeCall("setLauncherIcon", map[string]any{"variant": variant}, &ok) && ok
}

func hostOpenDownloadFolder(path string) bool {
	var ok bool
	return hostBridgeCall("openDownloadFolder", map[string]any{"path": path}, &ok) && ok
}

func hostInstallAPK(path string) bool {
	var ok bool
	return hostBridgeCall("installApk", map[string]any{"path": path}, &ok) && ok
}

func hostRequestIgnoreBatteryOptimization() bool {
	var ok bool
	return hostBridgeCall("requestIgnoreBatteryOptimization", map[string]any{}, &ok) && ok
}

func hostOpenNotificationSettings() bool {
	var ok bool
	return hostBridgeCall("openNotificationSettings", map[string]any{}, &ok) && ok
}
