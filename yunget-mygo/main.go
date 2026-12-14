package main

import (
	"runtime/debug"

	"github.com/jiayuxuan123/yunget-mygo/internal/uiapp"
)

func main() {
	// 收紧 Go 堆增长倍率与软内存上限（128 MiB），在不影响大下载吞吐的前提下显著压低常驻 RSS。
	debug.SetGCPercent(60)
	debug.SetMemoryLimit(128 << 20)
	uiapp.Run()
}
