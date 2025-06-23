package translator

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	genai "google.golang.org/genai"

	"mygui/backend/setting"
)

// TranslatorService provides translation capabilities using LLMs.
// Configuration is read from the SettingsManager at creation time.
type TranslatorService struct {
	settings *setting.SettingsManager
	client   *genai.Client
}

// NewTranslatorService creates a new TranslatorService instance bound to the
// provided SettingsManager. The settings are used to configure the OpenAI
// client, such as API key, endpoint and proxy.
func NewTranslatorService(settings *setting.SettingsManager) *TranslatorService {
	t := &TranslatorService{settings: settings}
	t.initClient()
	return t
}

// initClient initialises the OpenAI client based on the current settings.
func (t *TranslatorService) initClient() {
	cfg := t.settings.Config.Translator

	httpClient := &http.Client{}
	if cfg.HTTPProxy != "" {
		if proxyURL, err := url.Parse(cfg.HTTPProxy); err == nil {
			httpClient.Transport = &http.Transport{Proxy: http.ProxyURL(proxyURL)}
		}
	}

	client, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		APIKey:      cfg.APIKey,
		HTTPClient:  httpClient,
		HTTPOptions: genai.HTTPOptions{BaseURL: cfg.APIEndpoint},
	})
	if err != nil {
		fmt.Println("init translator client:", err)
		return
	}
	t.client = client
}

// Translate sends the text to the configured LLM model and returns the
// translated result. The target language is specified by `targetLang`. If any
// error occurs the error message is returned to the caller.
func (t *TranslatorService) Translate(text string, targetLang string) string {
	if t.client == nil {
		t.initClient()
	}

	if text == "" {
		return ""
	}

	model := t.settings.Config.Translator.Model
	if model == "" {
		model = "gemini-pro"
	}

	prompt := "Translate the following text"
	if targetLang != "" {
		prompt += " to " + targetLang
	}
	prompt += ":\n" + text

	resp, err := t.client.Models.GenerateContent(context.Background(), model, genai.Text(prompt), nil)
	if err != nil {
		return err.Error()
	}

	return resp.Text()
}
