package main

import (
	"embed"
	"mygui/backend/setting"
	"mygui/backend/sqlviewer"
	"mygui/backend/translator"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Create an instance of the app structure
	app := NewApp()
	setting := setting.NewSettingsManager()
	translator := translator.NewTranslatorService(setting)
	sqlviewer := sqlviewer.NewSQLViewerService()

	// Create application with options
	err := wails.Run(&options.App{
		Title:  "个人工具集",
		Width:  1024,
		Height: 768,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup:        app.startup,
		Bind: []interface{}{
			app,
			setting,
			translator,
			sqlviewer,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
