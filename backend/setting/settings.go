package setting

import (
	"encoding/json"
	"errors"
	"io/ioutil"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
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
	changed := false
	if s.Config.Common.AutoStart != settings.Common.AutoStart {
		changed = true
	}
	s.Config = settings
	data, err := json.MarshalIndent(s.Config, "", "  ")
	if err != nil {
		return err
	}
	path, err := s.settingsPath()
	if err != nil {
		return err
	}
	err = ioutil.WriteFile(path, data, 0644)
	if err != nil {
		return err
	}
	if changed {
		ok := SetAutoStart(s.Config.Common.AutoStart)
		if ok != "ok" {
			return errors.New("设置开机启动失败")
		}
	}
	return nil
}

func (s *SettingsManager) GetSettings() Settings {
	s.loadSettings()
	return s.Config
}

// 设置开机自启动
func SetAutoStart(enable bool) string {
	appName := "mygui"
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\\Microsoft\\Windows\\CurrentVersion\\Run`, registry.SET_VALUE)
	if err != nil {
		return err.Error()
	}
	defer k.Close()

	exePath, _ := os.Executable()
	exePath, _ = filepath.Abs(exePath)

	if enable {
		err = k.SetStringValue(appName, exePath)
		if err != nil {
			return err.Error()
		}
		return "ok"
	} else {
		err = k.DeleteValue(appName)
		if err != nil && err != registry.ErrNotExist {
			return err.Error()
		}
		return "ok"
	}
}
