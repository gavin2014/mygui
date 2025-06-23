package translator

type TranslatorService struct{}

func NewTranslatorService() *TranslatorService {
	return &TranslatorService{}
}

func (t *TranslatorService) Translate(text string, _ string) string {
	return "这是自动翻译的结果"
}
