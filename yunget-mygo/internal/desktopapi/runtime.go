package desktopapi

import (
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

// RunDesktop launches the Windows Astryx + MyGo WebView2 desktop shell bound to the pure-Go backend.
func RunDesktop(distFS fs.FS) {
	svc, err := NewService("")
	if err != nil {
		log.Fatalf("init YunGet desktop service: %v", err)
	}
	mygo.SetFrontend(distFS)
	mygo.BindAs("YunGet", svc)

	mygo.App.SetName("云取 YunGet")
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:     "云取 YunGet " + AppVersion,
			URL:       "/",
			Width:     1280,
			Height:    820,
			MinWidth:  980,
			MinHeight: 660,
		})
		svc.SetMainWindow(w)

		// Windows 系统托盘
		var iconBytes []byte
		if exe, err := os.Executable(); err == nil {
			if b, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "resources", "icon.png")); err == nil {
				iconBytes = b
			}
		}
		if len(iconBytes) > 0 {
			trayMenu := mygo.NewMenu([]*mygo.MenuItem{
				{
					Label: "显示云取主窗口",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						w.Show()
						w.Focus()
					},
				},
				mygo.Separator(),
				{
					Label: "全部继续下载",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						svc.ResumeAll()
					},
				},
				{
					Label: "全部暂停下载",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						svc.PauseAll()
					},
				},
				{
					Label: "打开下载目录",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						_ = svc.OpenDownloadDir()
					},
				},
				mygo.Separator(),
				{
					Label: "打开官方社区",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						svc.OpenCommunityWindow("")
					},
				},
				mygo.Separator(),
				{
					Label: "退出云取",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						mygo.App.Quit()
					},
				},
			})
			_, _ = mygo.NewTray(mygo.TrayOptions{
				ID:      "yunget-desktop-tray",
				ToolTip: "云取 YunGet " + AppVersion,
				Icon:    iconBytes,
				Menu:    trayMenu,
			})
		}
	})

	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) {
		svc.Close()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatalf("mygo run failed: %v", err)
	}
}
