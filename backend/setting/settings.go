package setting

import (
	"encoding/json"
	"io/ioutil"
	"os"
	"path/filepath"
)

type Common struct {
	Theme     string `json:"theme"`
	AutoStart bool   `json:"autoStart"`
}
type Translator struct {
	APIEndpoint       string `json:"apiEndpoint"`
	APIKey            string `json:"apiKey"`
	Model             string `json:"model"`
	HTTPProxy         string `json:"httpProxy"`
	ShortcutKey       string `json:"shortcutKey"`
	EnableMiddleMouse bool   `json:"enableMiddleMouse"`
}
type SQLViewer struct {
	DefaultPath     string `json:"defaultPath"`
	SyntaxHighlight bool   `json:"syntaxHighlight"`
	WordWrap        bool   `json:"wordWrap"`
}
type Settings struct {
	Common     Common
	Translator Translator
	SQLViewer  SQLViewer
}

type SettingsManager struct {
	Config Settings
}

func NewSettingsManager() *SettingsManager {
	s := &SettingsManager{}
	s.loadSettings()
	// 设置默认值
	if s.Config.Common.Theme == "" {
		s.Config.Common.Theme = "light"
	}
	if s.Config.Translator.ShortcutKey == "" {
		s.Config.Translator.ShortcutKey = "alt+x"
	}
	if !s.Config.Translator.EnableMiddleMouse {
		// 默认开启鼠标中键
		s.Config.Translator.EnableMiddleMouse = true
	}
	return s
}

func (s *SettingsManager) settingsPath() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(homeDir, ".mygui", "settings.json")
	_ = os.MkdirAll(filepath.Dir(path), 0755)
	return path, nil
}

func (s *SettingsManager) loadSettings() error {
	path, err := s.settingsPath()
	if err != nil {
		return err
	}
	data, err := ioutil.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return json.Unmarshal(data, &s.Config)
}

func (s *SettingsManager) SaveSettings(settings Settings) error {
	s.Config = settings
	data, err := json.MarshalIndent(s.Config, "", "  ")
	if err != nil {
		return err
	}
	path, err := s.settingsPath()
	if err != nil {
		return err
	}
	return ioutil.WriteFile(path, data, 0644)
}

func (s *SettingsManager) GetSettings() Settings {
	s.loadSettings()
	return s.Config
}
