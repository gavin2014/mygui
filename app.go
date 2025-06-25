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
}

func (a *App) domReady(ctx context.Context) {
	a.ctx = ctx

	cfg := a.settingsManager.GetSettings().Translator

	go func() {
		mainthread.Init(func() {
			// 注册 Esc 最小化
			escHotkey := hotkey.New([]hotkey.Modifier{}, hotkey.KeyEscape)
			err := escHotkey.Register()
			if err != nil {
				log.Println("注册 Esc 热键失败:", err)
			} else {
				a.hotkeys = append(a.hotkeys, escHotkey)
				go func() {
					for range escHotkey.Keydown() {
						log.Println("按下 Esc，隐藏窗口")
						runtime.Hide(a.ctx)
						runtime.WindowSetAlwaysOnTop(a.ctx, false)
					}
				}()
			}

			// 注册快捷键显示窗口并翻译剪贴板
			if cfg.ShortcutKey != "" {
				modifiers, key := parseShortcutKey(cfg.ShortcutKey)
				if key != 0 {
					translateHotkey := hotkey.New(modifiers, key)
					err := translateHotkey.Register()
					if err != nil {
						log.Printf("注册 %s 热键失败: %v", cfg.ShortcutKey, err)
					} else {
						a.hotkeys = append(a.hotkeys, translateHotkey)
						go func() {
							for range translateHotkey.Keydown() {
								log.Printf("按下 %s，还原显示窗口", cfg.ShortcutKey)
								runtime.Show(a.ctx)
								runtime.WindowSetAlwaysOnTop(a.ctx, true)
								text, err := runtime.ClipboardGetText(a.ctx)
								if err != nil {
									log.Println("剪贴板读取失败:", err)
									return
								}
								runtime.EventsEmit(a.ctx, "translate", text)
							}
						}()
					}
				}
			}

			// 鼠标中键功能保留使用robotgo的定时检测方式
			if cfg.EnableMiddleMouse {
				go a.monitorMiddleClick()
			}
		})
	}()
}

func (a *App) monitorMiddleClick() {
	if a.mouseHookActive {
		return // 避免重复启动
	}
	a.mouseHookActive = true

	log.Println("启动鼠标中键监听...")

	// 注册鼠标中键监听
	hook.Register(hook.MouseDown, []string{""}, func(e hook.Event) {
		if e.Button == hook.MouseMap["center"] {
			log.Println("检测到鼠标中键，还原显示窗口")
			txt := getSelectedTextViaRobotGo()
			runtime.EventsEmit(a.ctx, "translate", txt)
			runtime.Show(a.ctx)
			runtime.WindowSetAlwaysOnTop(a.ctx, true)
		}
	})

	// 启动鼠标事件监听
	go func() {
		defer func() {
			if a.mouseHookActive {
				hook.End()
				a.mouseHookActive = false
				log.Println("鼠标中键监听已停止")
			}
		}()

		evChan := hook.Start()

		for {
			if a.canQuitFlag {
				break
			}
			select {
			case <-evChan:
				// 事件已由回调函数处理
			case <-time.After(100 * time.Millisecond):
				// 定期检查退出标志
			}
		}
	}()
}

func parseShortcutKey(shortcut string) ([]hotkey.Modifier, hotkey.Key) {
	parts := strings.Split(strings.ToLower(shortcut), "+")
	var modifiers []hotkey.Modifier
	var key hotkey.Key

	for _, part := range parts {
		part = strings.TrimSpace(part)
		switch part {
		case "ctrl", "cmd":
			modifiers = append(modifiers, hotkey.ModCtrl)
		case "alt":
			modifiers = append(modifiers, hotkey.ModAlt)
		case "shift":
			modifiers = append(modifiers, hotkey.ModShift)
		case "x":
			key = hotkey.KeyX
		case "z":
			key = hotkey.KeyZ
		case "c":
			key = hotkey.KeyC
		case "v":
			key = hotkey.KeyV
		case "a":
			key = hotkey.KeyA
		case "s":
			key = hotkey.KeyS
		case "d":
			key = hotkey.KeyD
		case "f":
			key = hotkey.KeyF
		case "g":
			key = hotkey.KeyG
		case "h":
			key = hotkey.KeyH
		case "j":
			key = hotkey.KeyJ
		case "k":
			key = hotkey.KeyK
		case "l":
			key = hotkey.KeyL
		case "q":
			key = hotkey.KeyQ
		case "w":
			key = hotkey.KeyW
		case "e":
			key = hotkey.KeyE
		case "r":
			key = hotkey.KeyR
		case "t":
			key = hotkey.KeyT
		case "y":
			key = hotkey.KeyY
		case "u":
			key = hotkey.KeyU
		case "i":
			key = hotkey.KeyI
		case "o":
			key = hotkey.KeyO
		case "p":
			key = hotkey.KeyP
		case "b":
			key = hotkey.KeyB
		case "n":
			key = hotkey.KeyN
		case "m":
			key = hotkey.KeyM
		case "f1":
			key = hotkey.KeyF1
		case "f2":
			key = hotkey.KeyF2
		case "f3":
			key = hotkey.KeyF3
		case "f4":
			key = hotkey.KeyF4
		case "f5":
			key = hotkey.KeyF5
		case "f6":
			key = hotkey.KeyF6
		case "f7":
			key = hotkey.KeyF7
		case "f8":
			key = hotkey.KeyF8
		case "f9":
			key = hotkey.KeyF9
		case "f10":
			key = hotkey.KeyF10
		case "f11":
			key = hotkey.KeyF11
		case "f12":
			key = hotkey.KeyF12
		}
	}

	return modifiers, key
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

	// 设置退出标志，让鼠标监听goroutine自然退出并清理
	a.canQuitFlag = true

	// 等待一下让goroutine有时间清理
	time.Sleep(200 * time.Millisecond)

	log.Println("热键和鼠标钩子清理完成")
}
