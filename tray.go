package main

import (
	"context"
	_ "embed"
	"os"
	"time"

	"github.com/getlantern/systray"
)

var (
	globalCtx context.Context
	iconBytes []byte

	onShowFunc func()
	onQuitFunc func()
)

func Init(ctx context.Context, showFunc func(), quitFunc func()) {
	globalCtx = ctx
	onShowFunc = showFunc
	onQuitFunc = quitFunc

	go systray.Run(onReady, onExit)
}

//go:embed build/windows/icon.ico
var trayIcon []byte

func onReady() {
	systray.SetIcon(trayIcon)
	systray.SetTitle("个人工具")
	systray.SetTooltip("运行中...")

	mShow := systray.AddMenuItem("显示主界面", "显示窗口")
	mQuit := systray.AddMenuItem("退出程序", "退出应用")

	go func() {
		for {
			select {
			case <-mShow.ClickedCh:
				if onShowFunc != nil {
					onShowFunc()
				}
			case <-mQuit.ClickedCh:
				if onQuitFunc != nil {
					onQuitFunc()
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
}

func onExit() {
	// 清理托盘资源（如有）
	// 先退出 systray
	systray.Quit()
	// 关闭主窗口并退出进程
	os.Exit(0)
}
