package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	TargetDir = "sqls_classified" // 分类目录
	LogFile   = "cleanup.log"     // 日志文件
)

var (
	logger  *log.Logger
	logFile *os.File
)

func main() {
	fmt.Println("=== SQL文件清理工具 ===")
	fmt.Printf("目标目录: %s\n", TargetDir)
	fmt.Printf("日志文件: %s\n", LogFile)
	fmt.Println()

	fmt.Println("清理规则:")
	fmt.Println("  1. 删除0KB大小的文件")
	fmt.Println("  2. 删除没有INSERT语句的文件")
	fmt.Println()

	// 初始化
	if err := initialize(); err != nil {
		log.Fatalf("初始化失败: %v", err)
	}
	defer cleanup()

	// 检查目标目录
	if _, err := os.Stat(TargetDir); os.IsNotExist(err) {
		log.Fatalf("目标目录不存在: %s\n请先运行分类工具生成分类目录", TargetDir)
	}

	// 开始处理
	logger.Printf("开始清理处理: %s", TargetDir)
	fmt.Printf("开始扫描 %s 目录...\n\n", TargetDir)

	// 统计变量
	var totalFiles, zeroSizeFiles, noInsertFiles, validFiles, errorFiles int

	err := filepath.Walk(TargetDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			logger.Printf("访问文件失败 %s: %v", path, err)
			errorFiles++
			return nil
		}

		// 只处理.sql文件
		if !info.IsDir() && strings.HasSuffix(strings.ToLower(path), ".sql") {
			totalFiles++

			relPath, _ := filepath.Rel(TargetDir, path)

			// 检查文件大小
			if info.Size() == 0 {
				fmt.Printf("删除空文件: %s\n", relPath)
				if err := os.Remove(path); err != nil {
					logger.Printf("删除空文件失败 %s: %v", path, err)
					errorFiles++
				} else {
					logger.Printf("删除空文件: %s", path)
					zeroSizeFiles++
				}
				return nil
			}

			// 检查是否包含INSERT语句
			hasInsert, err := hasInsertStatement(path)
			if err != nil {
				logger.Printf("检查INSERT语句失败 %s: %v", path, err)
				errorFiles++
				return nil
			}

			if !hasInsert {
				fmt.Printf("删除无INSERT文件: %s\n", relPath)
				if err := os.Remove(path); err != nil {
					logger.Printf("删除无INSERT文件失败 %s: %v", path, err)
					errorFiles++
				} else {
					logger.Printf("删除无INSERT文件: %s", path)
					noInsertFiles++
				}
				return nil
			}

			// 有效文件
			fmt.Printf("保留有效文件: %s (%.2f KB)\n", relPath, float64(info.Size())/1024)
			validFiles++
		}
		return nil
	})

	if err != nil {
		log.Fatalf("遍历目录失败: %v", err)
	}

	// 清理空目录
	emptyDirs := cleanupEmptyDirs(TargetDir)

	// 输出统计
	fmt.Printf("\n=== 清理统计 ===\n")
	fmt.Printf("总文件数: %d\n", totalFiles)
	fmt.Printf("删除空文件(0KB): %d\n", zeroSizeFiles)
	fmt.Printf("删除无INSERT文件: %d\n", noInsertFiles)
	fmt.Printf("保留有效文件: %d\n", validFiles)
	fmt.Printf("清理空目录: %d\n", emptyDirs)
	fmt.Printf("错误文件: %d\n", errorFiles)
	fmt.Printf("日志文件: %s\n", LogFile)

	logger.Printf("清理完成! 总计: %d, 删除空文件: %d, 删除无INSERT: %d, 保留: %d, 错误: %d",
		totalFiles, zeroSizeFiles, noInsertFiles, validFiles, errorFiles)
}

// 初始化日志
func initialize() error {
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

// 检查文件是否包含INSERT语句
func hasInsertStatement(filePath string) (bool, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return false, err
	}
	defer file.Close()

	// 正则表达式匹配 INSERT INTO 语句
	insertRegex := regexp.MustCompile(`(?i)INSERT\s+INTO\s+`)

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()

		// 检查是否包含INSERT语句
		if insertRegex.MatchString(line) {
			return true, nil
		}
	}

	return false, scanner.Err()
}

// 清理空目录
func cleanupEmptyDirs(rootDir string) int {
	var deletedDirs int

	// 多次遍历，因为删除子目录后父目录可能变空
	for {
		deleted := 0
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
					if err := os.Remove(path); err == nil {
						logger.Printf("删除空目录: %s", path)
						deleted++
					} else {
						logger.Printf("删除空目录失败 %s: %v", path, err)
					}
				}
			}
			return nil
		})

		if deleted == 0 {
			break
		}
		deletedDirs += deleted
	}

	return deletedDirs
}

// 检查目录是否为空
func isDirEmpty(dirPath string) (bool, error) {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return false, err
	}
	return len(entries) == 0, nil
}
