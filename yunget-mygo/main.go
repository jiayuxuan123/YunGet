package main

import (
	"runtime/debug"

	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/uiapp"
)

func main() {
	// Windows 单实例守护：最小化到托盘后再次双击快捷方式时直接唤醒已有主窗口，
	// 防止反复启动多个进程并在右下任务栏堆积多个托盘图标。
	guard, alreadyRunning := platform.AcquireSingleInstance("Local\\YunGetDesktopSingleInstance", "云取 YunGet")
	if alreadyRunning {
		return
	}
	defer guard.Release()

	// 收紧 Go 堆增长倍率与软内存上限（128 MiB），在不影响大下载吞吐的前提下显著压低常驻 RSS。
	debug.SetGCPercent(60)
	debug.SetMemoryLimit(128 << 20)
	uiapp.Run()
}
