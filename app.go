package main

import (
	"context"
	"mygui/backend/setting"
	"mygui/backend/sqlviewer"
	"mygui/backend/translator"
)

type App struct {
	ctx        context.Context
	Settings   *setting.SettingsManager
	Translator *translator.TranslatorService
	SQLViewer  *sqlviewer.SQLViewerService
}

func NewApp() *App {
	return &App{
		Settings:   setting.NewSettingsManager(),
		Translator: translator.NewTranslatorService(),
		SQLViewer:  sqlviewer.NewSQLViewerService(),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	_ = a.Settings.Load() // 可打印日志等处理
}

func (a *App) SaveSettings(settings setting.Settings) error {
	return a.Settings.Save(settings)
}

func (a *App) ViewSQLFile(path string) string {
	return a.SQLViewer.ViewSQLFile(path)
}

func (a *App) Translate(text string, lang string) string {
	return a.Translator.Translate(text, lang)
}
