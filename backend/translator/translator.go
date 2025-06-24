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
var lastPrompt = ""
var lastResult = ""

func (t *TranslatorService) Translate(text string) string {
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

	prompt := "你是一个翻译助手。如果用户提供的是非中文资料请将用户提供的原始文本翻译成中文，" +
		"如果用户提供的是中文资料请将其翻译成英文，并保持原始格式。如果是代码，请保留代码结构。注意不要有任何多余的解释，直接返回翻译结果。"

	prompt = fmt.Sprintf("%s\n这是需要你翻译的内容：%s", prompt, text)
	if lastPrompt == prompt {
		return lastResult
	}
	println(prompt)
	resp, err := t.client.Models.GenerateContent(context.Background(), model, genai.Text(prompt), nil)
	if err != nil {
		return err.Error()
	}
	lastPrompt = prompt
	lastResult = resp.Text()
	return lastResult
}
