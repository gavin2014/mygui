package main

import (
	"context"
	"github.com/atotto/clipboard"
	"github.com/go-vgo/robotgo"
	hook "github.com/robotn/gohook"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"log"
	"mygui/backend"
	"strings"
	"time"

	"mygui/backend/setting"
)

type App struct {
	ctx             context.Context
	canQuitFlag     bool
	bindContexts    []backend.BindContexts
	settingsManager *setting.SettingsManager
}

func NewApp(manager *setting.SettingsManager) *App {
	return &App{settingsManager: manager}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	// ✅ 初始化托盘
	Init(ctx, func() {
		runtime.Show(ctx)
	}, func() {
		a.canQuitFlag = true
		runtime.Quit(ctx)
	})
	for _, b := range a.bindContexts {
		b.BindContext(ctx)
	}

}
func (a *App) domReady(ctx context.Context) {
	a.ctx = ctx

	cfg := a.settingsManager.GetSettings().Translator
	hotkey := strings.Split(strings.ToLower(cfg.ShortcutKey), "+")

	go func() {
		// 注册 Esc 最小化
		hook.Register(hook.KeyUp, []string{"esc"}, func(e hook.Event) {
			log.Println("按下 Esc，隐藏窗口")
			runtime.Hide(a.ctx)
			runtime.WindowSetAlwaysOnTop(a.ctx, false)
		})

		// 注册快捷键显示窗口并翻译剪贴板
		if len(hotkey) > 0 {
			hook.Register(hook.KeyUp, hotkey, func(e hook.Event) {
				log.Printf("按下 %s，还原显示窗口", cfg.ShortcutKey)
				runtime.Show(a.ctx)
				runtime.WindowSetAlwaysOnTop(a.ctx, true)
				text, err := runtime.ClipboardGetText(a.ctx)
				if err != nil {
					log.Println("剪贴板读取失败:", err)
					return
				}
				runtime.EventsEmit(a.ctx, "translate", text)
			})
		}
		if cfg.EnableMiddleMouse {
			hook.Register(hook.MouseDown, []string{""}, func(e hook.Event) {
				if e.Button == hook.MouseMap["center"] {
					log.Println("按下 鼠标中键，还原显示窗口")
					txt := getSelectedTextViaRobotGo()
					runtime.EventsEmit(a.ctx, "translate", txt)
					runtime.Show(a.ctx)
					runtime.WindowSetAlwaysOnTop(a.ctx, true)
				}
			})
		}

		// ✅ 只启动一次 hook 监听器
		evChan := hook.Start()
		defer hook.End()       // 可选：退出时清理钩子
		<-hook.Process(evChan) // 阻塞监听
	}()
}

func getSelectedTextViaRobotGo() string {
	// 模拟 Ctrl+C
	robotgo.KeyTap("c", robotgo.CmdCtrl(), "command")
	// 等待应用处理
	time.Sleep(200 * time.Millisecond)
	// 读取剪贴板内容
	text, err := clipboard.ReadAll()
	if err != nil {
		log.Println("剪贴板读取失败:", err)
		return ""
	}
	return text
}
