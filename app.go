package main

import (
	"context"
	"log"
	"mygui/backend"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/go-vgo/robotgo"
	hook "github.com/robotn/gohook"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.design/x/hotkey"
	"golang.design/x/hotkey/mainthread"

	"mygui/backend/setting"
)

type App struct {
	ctx             context.Context
	canQuitFlag     bool
	bindContexts    []backend.BindContexts
	settingsManager *setting.SettingsManager
	hotkeys         []*hotkey.Hotkey
	mouseHookActive bool
}

func NewApp(manager *setting.SettingsManager) *App {
	return &App{settingsManager: manager, hotkeys: make([]*hotkey.Hotkey, 0)}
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

	//cfg := a.settingsManager.GetSettings().Translator

	go func() {
		mainthread.Init(func() {
			// // 注册 Esc 最小化
			// escHotkey := hotkey.New([]hotkey.Modifier{}, hotkey.KeyEscape)
			// err := escHotkey.Register()
			// if err != nil {
			// 	log.Println("注册 Esc 热键失败:", err)
			// } else {
			// 	a.hotkeys = append(a.hotkeys, escHotkey)
			// 	go func() {
			// 		for range escHotkey.Keydown() {
			// 			log.Println("按下 Esc，隐藏窗口")
			// 			runtime.Hide(a.ctx)
			// 			runtime.WindowSetAlwaysOnTop(a.ctx, false)
			// 		}
			// 	}()
			// }

			// 注册快捷键显示窗口并翻译剪贴板
			// if cfg.ShortcutKey != "" {
			// 	modifiers, key := parseShortcutKey(cfg.ShortcutKey)
			// 	if key != 0 {
			// 		translateHotkey := hotkey.New(modifiers, key)
			// 		err := translateHotkey.Register()
			// 		if err != nil {
			// 			log.Printf("注册 %s 热键失败: %v", cfg.ShortcutKey, err)
			// 		} else {
			// 			a.hotkeys = append(a.hotkeys, translateHotkey)
			// 			go func() {
			// 				for range translateHotkey.Keydown() {
			// 					log.Printf("按下 %s，还原显示窗口", cfg.ShortcutKey)
			// 					runtime.Show(a.ctx)
			// 					runtime.WindowSetAlwaysOnTop(a.ctx, true)
			// 					text, err := runtime.ClipboardGetText(a.ctx)
			// 					if err != nil {
			// 						log.Println("剪贴板读取失败:", err)
			// 						return
			// 					}
			// 					runtime.EventsEmit(a.ctx, "translate", text)
			// 				}
			// 			}()
			// 		}
			// 	}
			// }

			// 启动统一的hook管理，避免多实例冲突
			if true {
				go a.startUnifiedHook()
			}
		})
	}()
}

// 统一的hook管理函数，避免多实例冲突
func (a *App) startUnifiedHook() {
	if a.mouseHookActive {
		return // 避免重复启动
	}
	a.mouseHookActive = true

	log.Println("启动统一Hook监听...")
	// 根据配置注册鼠标中键监听
	cfg := a.settingsManager.GetSettings().Translator

	if cfg.ShortcutKey != "" {
		// 注册ShortcutKey监听
		hook.Register(hook.KeyUp, strings.Split(cfg.ShortcutKey, "+"), func(e hook.Event) {
			log.Println("按下" + cfg.ShortcutKey)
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

	// 注册ESC键监听
	hook.Register(hook.KeyUp, []string{"esc"}, func(e hook.Event) {
		log.Println("按下 Esc，隐藏窗口")
		runtime.Hide(a.ctx)
		runtime.WindowSetAlwaysOnTop(a.ctx, false)
	})

	if cfg.EnableMiddleMouse {
		hook.Register(hook.MouseDown, []string{""}, func(e hook.Event) {
			if e.Button == hook.MouseMap["center"] {
				log.Printf("检测到鼠标中键，还原显示窗口 按键值:%d", e.Button)
				txt := getSelectedTextViaRobotGo()
				runtime.EventsEmit(a.ctx, "translate", txt)
				runtime.Show(a.ctx)
				runtime.WindowSetAlwaysOnTop(a.ctx, true)
			}
		})
	}
	s := hook.Start()
	<-hook.Process(s)
}

func (a *App) domReady(ctx context.Context) {
	a.ctx = ctx

}

// stopUnifiedHook 停止统一的hook监听
func (a *App) stopUnifiedHook() {
	if a.mouseHookActive {
		a.canQuitFlag = true
		// 等待hook goroutine自然退出
		time.Sleep(100 * time.Millisecond)
		log.Println("统一Hook监听停止请求已发送")
	}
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

func (a *App) cleanup() {
	// 清理热键注册
	for _, hk := range a.hotkeys {
		hk.Unregister()
	}

	// 停止统一的hook监听
	a.stopUnifiedHook()

	// 等待一下让goroutine有时间清理
	time.Sleep(200 * time.Millisecond)

	log.Println("热键和鼠标钩子清理完成")
}
