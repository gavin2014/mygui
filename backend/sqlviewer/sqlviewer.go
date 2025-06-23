package sqlviewer

import (
	"fmt"
	"io/ioutil"
)

type SQLViewerService struct{}

func NewSQLViewerService() *SQLViewerService {
	return &SQLViewerService{}
}

func (s *SQLViewerService) ViewSQLFile(filePath string) string {
	content, err := ioutil.ReadFile(filePath)
	if err != nil {
		return fmt.Sprintf("Error reading file: %v", err)
	}
	return string(content)
}
