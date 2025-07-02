package main

import (
	"fmt"
)

// 模拟ExtractionResult结构
type TestExtractionResult struct {
	ExtractedFiles []string
	NestedArchives []string
	Success        bool
}

// 测试清理逻辑
func testCleanupLogic() {
	// 模拟处理结果
	result := &TestExtractionResult{
		ExtractedFiles: []string{"file1.sql", "file2.sql"},
		NestedArchives: []string{"nested1.zip", "nested2.zip"},
		Success:        true,
	}

	// 模拟嵌套处理后的结果（可能包含重复项）
	nestedResult1 := &TestExtractionResult{
		ExtractedFiles: []string{"nested_file1.sql"},
		NestedArchives: []string{"deep_nested.zip"},
		Success:        true,
	}

	nestedResult2 := &TestExtractionResult{
		ExtractedFiles: []string{"nested_file2.sql"},
		NestedArchives: []string{"deep_nested.zip"}, // 重复项
		Success:        true,
	}

	// 合并结果（模拟当前代码的行为）
	result.ExtractedFiles = append(result.ExtractedFiles, nestedResult1.ExtractedFiles...)
	result.ExtractedFiles = append(result.ExtractedFiles, nestedResult2.ExtractedFiles...)
	result.NestedArchives = append(result.NestedArchives, nestedResult1.NestedArchives...)
	result.NestedArchives = append(result.NestedArchives, nestedResult2.NestedArchives...)

	fmt.Println("处理前的文件列表:")
	fmt.Printf("SQL文件: %v\n", result.ExtractedFiles)
	fmt.Printf("嵌套文件: %v\n", result.NestedArchives)

	// 清理逻辑
	allFilesToDelete := append(result.ExtractedFiles, result.NestedArchives...)
	fmt.Printf("合并后的清理列表: %v\n", allFilesToDelete)

	// 去重
	fileSet := make(map[string]bool)
	for _, file := range allFilesToDelete {
		fileSet[file] = true
	}

	fmt.Printf("去重后的清理列表: ")
	for file := range fileSet {
		fmt.Printf("%s ", file)
	}
	fmt.Println()

	fmt.Printf("需要清理的文件总数: %d\n", len(fileSet))
}

func main() {
	testCleanupLogic()
}
