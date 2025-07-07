package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const (
	SourceDir = "sqls_classified" // 分类源目录
	TargetDir = "sqls_only"       // 还原目标目录
	LogFile   = "restore.log"     // 日志文件
)

var (
	logger  *log.Logger
	logFile *os.File
)

func main() {
	fmt.Println("=== SQL文件还原工具 ===")
	fmt.Printf("源目录: %s\n", SourceDir)
	fmt.Printf("目标目录: %s\n", TargetDir)
	fmt.Printf("日志文件: %s\n", LogFile)
	fmt.Println()

	// 初始化
	if err := initialize(); err != nil {
		log.Fatalf("初始化失败: %v", err)
	}
	defer cleanup()

	// 检查源目录
	if _, err := os.Stat(SourceDir); os.IsNotExist(err) {
		log.Fatalf("源目录不存在: %s", SourceDir)
	}

	// 开始处理
	logger.Printf("开始还原处理: %s -> %s", SourceDir, TargetDir)
	fmt.Printf("开始扫描 %s 目录...\n\n", SourceDir)

	var totalFiles, restoredFiles, errorFiles int

	err := filepath.Walk(SourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			logger.Printf("访问文件失败 %s: %v", path, err)
			errorFiles++
			return nil
		}

		// 只处理.sql文件
		if !info.IsDir() && strings.HasSuffix(strings.ToLower(path), ".sql") {
			totalFiles++
			fileName := filepath.Base(path)

			// 目标路径
			targetPath := filepath.Join(TargetDir, fileName)

			// 如果目标文件已存在，生成新名称
			if _, err := os.Stat(targetPath); err == nil {
				ext := filepath.Ext(fileName)
				nameWithoutExt := strings.TrimSuffix(fileName, ext)
				counter := 1
				for {
					newName := fmt.Sprintf("%s_%d%s", nameWithoutExt, counter, ext)
					targetPath = filepath.Join(TargetDir, newName)
					if _, err := os.Stat(targetPath); os.IsNotExist(err) {
						fileName = newName
						break
					}
					counter++
				}
			}

			// 移动文件
			if err := os.Rename(path, targetPath); err != nil {
				fmt.Printf("还原失败: %s\n", fileName)
				logger.Printf("还原文件失败 %s -> %s: %v", path, targetPath, err)
				errorFiles++
			} else {
				fmt.Printf("已还原: %s\n", fileName)
				logger.Printf("还原文件: %s -> %s", path, targetPath)
				restoredFiles++
			}
		}
		return nil
	})

	if err != nil {
		log.Fatalf("遍历目录失败: %v", err)
	}

	// 清理空目录
	cleanupEmptyDirs(SourceDir)

	// 输出统计
	fmt.Printf("\n=== 还原统计 ===\n")
	fmt.Printf("总文件数: %d\n", totalFiles)
	fmt.Printf("已还原文件: %d\n", restoredFiles)
	fmt.Printf("错误文件: %d\n", errorFiles)
	fmt.Printf("还原目标目录: %s\n", TargetDir)
	fmt.Printf("日志文件: %s\n", LogFile)

	logger.Printf("还原完成! 总计: %d, 还原: %d, 错误: %d", totalFiles, restoredFiles, errorFiles)
}

// 初始化
func initialize() error {
	// 创建目标目录
	if err := os.MkdirAll(TargetDir, 0755); err != nil {
		return fmt.Errorf("创建目标目录失败: %v", err)
	}

	// 初始化日志
	var err error
	logFile, err = os.OpenFile(LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("创建日志文件失败: %v", err)
	}
	logger = log.New(logFile, "", log.LstdFlags)

	return nil
}

// 清理资源
func cleanup() {
	if logFile != nil {
		logFile.Close()
	}
}

// 清理空目录
func cleanupEmptyDirs(rootDir string) {
	filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		// 跳过根目录
		if path == rootDir {
			return nil
		}

		// 只处理目录
		if info.IsDir() {
			// 检查目录是否为空
			if isEmpty, err := isDirEmpty(path); err == nil && isEmpty {
				fmt.Printf("删除空目录: %s\n", filepath.Base(path))
				os.Remove(path)
				logger.Printf("删除空目录: %s", path)
			}
		}
		return nil
	})
}

// 检查目录是否为空
func isDirEmpty(dirPath string) (bool, error) {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return false, err
	}
	return len(entries) == 0, nil
}
