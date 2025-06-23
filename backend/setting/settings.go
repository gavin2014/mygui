package setting

import (
	"encoding/json"
	"io/ioutil"
	"os"
	"path/filepath"
)

type Settings struct {
	Common struct {
		Theme       string `json:"theme"`
		AutoStart   bool   `json:"autoStart"`
		ShortcutKey string `json:"shortcutKey"`
	}
	Translator struct {
		APIEndpoint string `json:"apiEndpoint"`
		APIKey      string `json:"apiKey"`
		Model       string `json:"model"`
		HTTPProxy   string `json:"httpProxy"`
	}
	SQLViewer struct {
		DefaultPath     string `json:"defaultPath"`
		SyntaxHighlight bool   `json:"syntaxHighlight"`
		WordWrap        bool   `json:"wordWrap"`
	}
}

type SettingsManager struct {
	Config Settings
}

func NewSettingsManager() *SettingsManager {
	return &SettingsManager{
		Config: Settings{ /* 默认值设置 */ },
	}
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

func (s *SettingsManager) LoadSettings() error {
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
