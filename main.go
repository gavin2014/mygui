package main

import (
	"context"
	"embed"
	"log"
	"mygui/backend"
	"mygui/backend/dataintegrator"
	"mygui/backend/gitlabanalyzer"
	"mygui/backend/setting"
	"mygui/backend/sqlviewer"
	"mygui/backend/translator"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {

	// Create an instance of the settings manager
	settingManager := setting.NewSettingsManager()
	// Create an instance of the app structure with settings
	app := NewApp(settingManager)
	translator := translator.NewTranslatorService(settingManager)
	sqlviewer := sqlviewer.NewSQLViewerService()
	gitlabanalyzer := gitlabanalyzer.NewGitLabAnalyzerService()
	dataintegrator := dataintegrator.NewDataIntegratorService()
	app.bindContexts = []backend.BindContexts{sqlviewer, gitlabanalyzer, dataintegrator}

	AppMenu := menu.NewMenu()
	AppMenu.AddText("退出", keys.CmdOrCtrl("q"), func(_ *menu.CallbackData) {
		app.canQuitFlag = true
		app.cleanup() // 清理热键
		runtime.Quit(app.ctx)
	})

	// Create application with options
	err := wails.Run(&options.App{
		Title:  "个人工具集",
		Width:  1024,
		Height: 768,
		Menu:   AppMenu, // reference the menu above
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup:        app.startup,
		OnDomReady:       app.domReady,
		Bind: []interface{}{
			app,
			settingManager,
			translator,
			sqlviewer,
			gitlabanalyzer,
			dataintegrator,
		},
		// ✅ 添加拦截关闭
		OnBeforeClose: func(ctx context.Context) (prevent bool) {
			if app.canQuitFlag {
				log.Println("拦截到关闭窗口，直接关闭")
				app.cleanup() // 清理热键
				return false
			} else {
				log.Println("拦截到关闭窗口，转为隐藏")
				runtime.Hide(ctx)
				// ✅ 返回 true 表示"阻止关闭"
				return true
			}
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
