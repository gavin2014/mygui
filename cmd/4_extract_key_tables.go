//go:build extract_keys
// +build extract_keys

package main

import (
	"bufio"
	"crypto/md5"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// 分类关键表定义
type CategoryKeyTables struct {
	Category string
	Tables   []string
}

// 关键表配置
var keyTablesConfig = []CategoryKeyTables{
	{"商城v3", []string{"user"}},
	{"区块链", []string{"user", "coin_address"}},
	{"钱包", []string{"address", "addresses"}},
	{"结算老", []string{"dms_会员"}},
	{"结算", []string{"会员"}},
	{"商城v5", []string{"pp_user"}},
}

// MD5缓存，用于去重
var md5Cache = make(map[string]string)

func main() {
	const (
		BaseDir   = "G:\\"
		sourceDir = BaseDir + "sqls_classified"  // 源目录
		targetDir = BaseDir + "sqls_only_keys"   // 目标目录
		logFile   = BaseDir + "extract_keys.log" // 日志文件
	)

	fmt.Println("=== SQL关键表提取工具 ===")
	fmt.Printf("源目录: %s\n", sourceDir)
	fmt.Printf("目标目录: %s\n", targetDir)
	fmt.Printf("日志文件: %s\n", logFile)
	fmt.Println()

	// 显示关键表配置
	fmt.Println("关键表配置:")
	for _, config := range keyTablesConfig {
		fmt.Printf("  %s: [%s]\n", config.Category, strings.Join(config.Tables, ", "))
	}
	fmt.Println()

	// 初始化日志
	logFileHandle, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		log.Fatalf("创建日志文件失败: %v", err)
	}
	defer logFileHandle.Close()
	logger := log.New(logFileHandle, "", log.LstdFlags)

	// 创建目标根目录
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		log.Fatalf("创建目标根目录失败: %v", err)
	}

	// 为每个分类创建子目录
	for _, config := range keyTablesConfig {
		categoryDir := filepath.Join(targetDir, config.Category)
		if err := os.MkdirAll(categoryDir, 0755); err != nil {
			log.Fatalf("创建分类目录失败 %s: %v", categoryDir, err)
		}
	}

	// 检查源目录
	if _, err := os.Stat(sourceDir); os.IsNotExist(err) {
		log.Fatalf("源目录不存在: %s", sourceDir)
	}

	// 开始处理
	logger.Printf("开始提取关键表: %s -> %s", sourceDir, targetDir)
	fmt.Printf("开始扫描 %s 目录...\n\n", sourceDir)

	// 统计变量
	var totalFiles, processedFiles, duplicateFiles, errorFiles int
	categoryStats := make(map[string]int)

	// 遍历每个分类目录
	for _, config := range keyTablesConfig {
		categoryDir := filepath.Join(sourceDir, config.Category)
		if _, err := os.Stat(categoryDir); os.IsNotExist(err) {
			fmt.Printf("跳过不存在的目录: %s\n", config.Category)
			continue
		}

		fmt.Printf("处理分类: %s\n", config.Category)
		categoryCount := 0

		err := filepath.Walk(categoryDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				logger.Printf("访问文件失败 %s: %v", path, err)
				errorFiles++
				return nil
			}

			// 只处理.sql文件
			if !info.IsDir() && strings.HasSuffix(strings.ToLower(path), ".sql") {
				totalFiles++
				fileName := filepath.Base(path)

				// 提取关键表数据
				result := extractKeyTables(path, config.Tables, logger)
				if result == "" {
					fmt.Printf("  跳过文件（无关键表）: %s\n", fileName)
					return nil
				}

				// 计算MD5
				hash := computeMD5(result)
				if existingFile, exists := md5Cache[hash]; exists {
					fmt.Printf("  跳过重复文件: %s (与 %s 重复)\n", fileName, existingFile)
					duplicateFiles++
					return nil
				}

				// 保存到目标目录
				targetPath := filepath.Join(targetDir, config.Category, fileName)
				if err := writeToFile(targetPath, result); err != nil {
					logger.Printf("保存文件失败 %s: %v", targetPath, err)
					errorFiles++
					return nil
				}

				// 记录MD5
				md5Cache[hash] = fileName
				processedFiles++
				categoryCount++
				fmt.Printf("  提取成功: %s\n", fileName)
				logger.Printf("提取关键表: %s -> %s", path, targetPath)
			}
			return nil
		})

		if err != nil {
			logger.Printf("遍历目录失败 %s: %v", categoryDir, err)
			errorFiles++
		}

		categoryStats[config.Category] = categoryCount
		fmt.Printf("分类 %s 完成: %d 个文件\n\n", config.Category, categoryCount)
	}

	// 输出统计
	fmt.Printf("=== 处理统计 ===\n")
	fmt.Printf("总扫描文件: %d\n", totalFiles)
	fmt.Printf("成功提取: %d\n", processedFiles)
	fmt.Printf("重复跳过: %d\n", duplicateFiles)
	fmt.Printf("错误文件: %d\n", errorFiles)
	fmt.Printf("分类统计:\n")
	for category, count := range categoryStats {
		fmt.Printf("  %s: %d 个文件\n", category, count)
	}
	fmt.Printf("结果目录: %s\n", targetDir)
	fmt.Printf("日志文件: %s\n", logFile)

	logger.Printf("处理完成! 总计: %d, 成功: %d, 重复: %d, 错误: %d",
		totalFiles, processedFiles, duplicateFiles, errorFiles)
}

// 从SQL文件中提取关键表的CREATE TABLE和INSERT语句
func extractKeyTables(filePath string, keyTables []string, logger *log.Logger) string {
	file, err := os.Open(filePath)
	if err != nil {
		logger.Printf("打开文件失败 %s: %v", filePath, err)
		return ""
	}
	defer file.Close()

	var result strings.Builder
	var currentTable string
	var inCreateTable bool
	var createTableContent strings.Builder
	var foundKeyTables []string

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024) // 10MB缓冲区

	// 正则表达式
	createTableRegex := regexp.MustCompile(`(?i)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?[` + "`" + `]?([a-zA-Z0-9_\p{Han}]+)[` + "`" + `]?`)
	insertIntoRegex := regexp.MustCompile(`(?i)INSERT\s+INTO\s+[` + "`" + `]?([a-zA-Z0-9_\p{Han}]+)[` + "`" + `]?`)

	for scanner.Scan() {
		line := scanner.Text()

		// 检查CREATE TABLE语句
		if matches := createTableRegex.FindStringSubmatch(line); matches != nil {
			tableName := strings.ToLower(matches[1])
			if isKeyTable(tableName, keyTables) {
				currentTable = tableName
				inCreateTable = true
				createTableContent.Reset()
				createTableContent.WriteString(line + "\n")
				continue
			}
		}

		// 如果在CREATE TABLE语句块中
		if inCreateTable {
			createTableContent.WriteString(line + "\n")
			// 检查CREATE TABLE语句块是否结束
			if strings.Contains(line, ");") || strings.Contains(line, ") ENGINE") {
				// 保存CREATE TABLE语句
				result.WriteString(createTableContent.String())
				result.WriteString("\n")
				foundKeyTables = append(foundKeyTables, currentTable)
				inCreateTable = false
				currentTable = ""
			}
			continue
		}

		// 检查INSERT INTO语句
		if matches := insertIntoRegex.FindStringSubmatch(line); matches != nil {
			tableName := strings.ToLower(matches[1])
			if isKeyTable(tableName, keyTables) {
				result.WriteString(line + "\n")
			}
		}
	}

	if err := scanner.Err(); err != nil {
		logger.Printf("扫描文件失败 %s: %v", filePath, err)
		return ""
	}

	// 如果没有找到关键表，返回空字符串
	if len(foundKeyTables) == 0 {
		return ""
	}

	// 添加文件头注释
	header := fmt.Sprintf("-- 提取自: %s\n-- 关键表: [%s]\n-- 生成时间: %s\n\n",
		filepath.Base(filePath),
		strings.Join(foundKeyTables, ", "),
		time.Now().Format("2006-01-02 15:04:05"))

	return header + result.String()
}

// 检查是否为关键表
func isKeyTable(tableName string, keyTables []string) bool {
	tableLower := strings.ToLower(tableName)
	for _, keyTable := range keyTables {
		keyLower := strings.ToLower(keyTable)

		// 特殊处理不同的匹配规则
		switch keyLower {
		case "user":
			// user表需要精确匹配，避免匹配到user_xxx表
			if tableLower == "user" {
				return true
			}
		case "pp_user":
			// pp_user开头的表都匹配
			if strings.HasPrefix(tableLower, "pp_user") {
				return true
			}
		case "address", "addresses":
			// address和addresses精确匹配
			if tableLower == keyLower {
				return true
			}
		case "dms_会员":
			// dms_会员精确匹配
			if tableLower == keyLower {
				return true
			}
		case "会员":
			// 包含会员的表都匹配
			if tableLower == keyLower {
				return true
			}
		case "coin_address":
			// coin_address精确匹配
			if tableLower == keyLower {
				return true
			}
		default:
			// 默认精确匹配
			if tableLower == keyLower {
				return true
			}
		}
	}
	return false
}

// 计算字符串的MD5哈希
func computeMD5(content string) string {
	hash := md5.New()
	hash.Write([]byte(content))
	return fmt.Sprintf("%x", hash.Sum(nil))
}

// 保存内容到文件
func writeToFile(filePath, content string) error {
	// 确保目录存在
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	// 写入文件
	file, err := os.Create(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = file.WriteString(content)
	return err
}
