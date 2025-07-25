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
	BaseDir   = "G:\\"
	SourceDir = BaseDir + "sqls_only"            // 源目录
	TargetDir = BaseDir + "sqls_classified"      // 分类目标根目录
	LogFile   = BaseDir + "classify_cleanup.log" // 日志文件
	OtherDir  = "其他"                             // 未匹配文件的目录名
)

var (
	logger  *log.Logger
	logFile *os.File
)

// 分类规则：按优先级顺序定义
type ClassifyRule struct {
	Category string
	Tables   []string
}

// 按优先级顺序排列的分类规则（低优先级规则）
var classifyRules = []ClassifyRule{
	{"区块链", []string{"coin_address"}},
	{"商城v3", []string{"user"}},
}

func main() {
	fmt.Println("=== SQL文件分类与清理工具 ===")
	fmt.Printf("源目录: %s\n", SourceDir)
	fmt.Printf("分类根目录: %s\n", TargetDir)
	fmt.Printf("日志文件: %s\n", LogFile)
	fmt.Println()

	// 显示分类规则
	fmt.Println("分类规则（按优先级顺序，任一条件满足即可）:")
	fmt.Printf("  1. %s: 包含dms_开头的表\n", "结算老")
	fmt.Printf("  2. %s: 包含会员表\n", "结算")
	fmt.Printf("  3. %s: 包含address/addresses表且有private字段\n", "钱包")
	fmt.Printf("  4. %s: 包含pp_user开头的表\n", "商城v5")

	fmt.Println("清理规则:")
	fmt.Println("  1. 删除0KB大小的文件")
	fmt.Println("  2. 删除没有INSERT语句的文件")
	fmt.Println()

	// 初始化
	if err := initialize(); err != nil {
		log.Fatalf("初始化失败: %v", err)
	}
	defer cleanup()

	// 检查源目录
	if _, err := os.Stat(SourceDir); os.IsNotExist(err) {
		log.Fatalf("源目录不存在: %s\n请先运行去重工具生成 %s 目录", SourceDir, SourceDir)
	}

	// 开始处理
	logger.Printf("开始分类与清理处理: %s -> %s", SourceDir, TargetDir)
	fmt.Printf("开始扫描 %s 目录...\n\n", SourceDir)

	// 统计变量
	var totalFiles int
	categoryStats := make(map[string]int)
	var zeroSizeFiles, noInsertFiles, errorFiles int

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

			// 检查文件大小
			if info.Size() == 0 {
				fmt.Printf("删除空文件: %s\n", fileName)
				if err := os.Remove(path); err != nil {
					logger.Printf("删除空文件失败 %s: %v", path, err)
					errorFiles++
				} else {
					logger.Printf("删除空文件: %s", path)
					zeroSizeFiles++
				}
				return nil
			}

			// 大文件优化：大于10MB的文件跳过INSERT检查，直接进行分类
			const largeSizeThreshold = 10 * 1024 * 1024 // 10MB
			if info.Size() <= largeSizeThreshold {
				// 小文件：检查是否包含INSERT语句
				hasInsert, err := hasInsertStatement(path)
				if err != nil {
					logger.Printf("检查INSERT语句失败 %s: %v", path, err)
					errorFiles++
					return nil
				}

				if !hasInsert {
					fmt.Printf("删除无INSERT文件: %s (%.2f KB)\n", fileName, float64(info.Size())/1024)
					if err := os.Remove(path); err != nil {
						logger.Printf("删除无INSERT文件失败 %s: %v", path, err)
						errorFiles++
					} else {
						logger.Printf("删除无INSERT文件: %s", path)
						noInsertFiles++
					}
					return nil
				}
			} else {
				// 大文件：跳过INSERT检查，直接分类
				fmt.Printf("大文件跳过INSERT检查: %s (%.2f MB)\n", fileName, float64(info.Size())/(1024*1024))
				logger.Printf("大文件跳过INSERT检查: %s (%.2f MB)", path, float64(info.Size())/(1024*1024))
			}

			// 有效文件，进行分类
			category, reason := classifyFileWithReason(path)

			// 如果分类过程中出现错误（返回空字符串），则跳过不处理
			if category == "" {
				errorFiles++
				fmt.Printf("分类出错，文件保持原处: %s\n", fileName)
				logger.Printf("分类出错，文件保持原处: %s", path)
				return nil // 跳过这个文件，继续处理下一个
			}

			if moveFileToCategory(path, category) {
				categoryStats[category]++
				fmt.Printf("已分类: %s -> %s (%s)\n", fileName, category, reason)
			} else {
				errorFiles++
				fmt.Printf("移动失败，文件保持原处: %s\n", fileName)
			}
		}
		return nil
	})

	if err != nil {
		log.Fatalf("遍历目录失败: %v", err)
	}

	// 输出统计
	fmt.Printf("\n=== 处理统计 ===\n")
	fmt.Printf("总文件数: %d\n", totalFiles)
	fmt.Printf("删除空文件(0KB): %d\n", zeroSizeFiles)
	fmt.Printf("删除无INSERT文件: %d\n", noInsertFiles)
	fmt.Printf("分类统计:\n")
	for category, count := range categoryStats {
		fmt.Printf("  %s: %d 个文件\n", category, count)
	}
	fmt.Printf("错误文件: %d\n", errorFiles)
	fmt.Printf("分类结果目录: %s\n", TargetDir)
	fmt.Printf("日志文件: %s\n", LogFile)

	logger.Printf("处理完成! 总计: %d, 删除空文件: %d, 删除无INSERT: %d, 错误: %d",
		totalFiles, zeroSizeFiles, noInsertFiles, errorFiles)
	for category, count := range categoryStats {
		logger.Printf("分类统计 - %s: %d", category, count)
	}
}

// 初始化日志等
func initialize() error {
	// 创建分类根目录
	if err := os.MkdirAll(TargetDir, 0755); err != nil {
		return fmt.Errorf("创建分类根目录失败: %v", err)
	}

	// 创建高优先级分类目录
	priorityCategories := []string{"钱包", "结算老", "结算", "商城v5"}
	for _, category := range priorityCategories {
		categoryDir := filepath.Join(TargetDir, category)
		if err := os.MkdirAll(categoryDir, 0755); err != nil {
			return fmt.Errorf("创建分类目录失败 %s: %v", categoryDir, err)
		}
	}

	// 为每个分类创建子目录
	for _, rule := range classifyRules {
		categoryDir := filepath.Join(TargetDir, rule.Category)
		if err := os.MkdirAll(categoryDir, 0755); err != nil {
			return fmt.Errorf("创建分类目录失败 %s: %v", categoryDir, err)
		}
	}

	// 创建"其他"目录
	otherDir := filepath.Join(TargetDir, OtherDir)
	if err := os.MkdirAll(otherDir, 0755); err != nil {
		return fmt.Errorf("创建其他目录失败 %s: %v", otherDir, err)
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

// 检查文件是否包含INSERT语句
func hasInsertStatement(filePath string) (bool, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return false, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024) // 10MB缓冲区

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if len(line) > 0 && strings.HasPrefix(strings.ToUpper(line), "INSERT") {
			return true, nil
		}
	}

	return false, scanner.Err()
}

// 分类文件并返回分类原因
func classifyFileWithReason(filePath string) (string, string) {
	tables, isWallet, err := extractTableNamesWithWalletCheck(filePath)
	if err != nil {
		logger.Printf("提取表名失败 %s: %v", filePath, err)
		return "", ""
	}
	// fmt.Println(tables, isWallet)
	// panic(11)
	if len(tables) == 0 {
		return OtherDir, "无表名"
	}

	// 钱包检测具有最高优先级
	if isWallet {
		return "钱包", "address表+private字段"
	}
	// 按优先级检查高优先级类别
	for _, table := range tables {
		category := getTableCategory(table)
		if category == "" {
			continue
		}
		return category, getEarlyExitReason(table)
	}

	return OtherDir, "未匹配规则"
}

// 提取表名并检查是否为钱包文件
func extractTableNamesWithWalletCheck(filePath string) ([]string, bool, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, false, err
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return nil, false, err
	}

	isLargeFile := stat.Size() > 10*1024*1024 // 10MB
	fileName := filepath.Base(filePath)

	if isLargeFile {
		fmt.Printf("开始处理大文件: %s (%.2f MB)\n", fileName, float64(stat.Size())/(1024*1024))
	}

	var tables []string
	tableSet := make(map[string]bool)
	var isWalletFile bool
	var currentTable string
	var inCreateTable bool
	var lineCount int

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024) // 10MB缓冲区

	createTableRegex := regexp.MustCompile(`(?i)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?[` + "`" + `]?([a-zA-Z0-9_\p{Han}]+)[` + "`" + `]?`)
	insertIntoRegex := regexp.MustCompile(`(?i)INSERT\s+INTO\s+[` + "`" + `]?([a-zA-Z0-9_\p{Han}]+)[` + "`" + `]?`)

	for scanner.Scan() {
		line := scanner.Text()
		lineCount++

		// 大文件进度提示
		if isLargeFile && lineCount%10000 == 0 {
			fmt.Printf("  处理进度: %d 行, 已找到 %d 个表\n", lineCount, len(tables))
		}

		// 大文件优化：非INSERT开头的行直接跳过
		if isLargeFile {
			trimmed := strings.TrimSpace(line)
			if len(trimmed) == 0 || (!strings.HasPrefix(strings.ToUpper(trimmed), "INSERT") &&
				!strings.HasPrefix(strings.ToUpper(trimmed), "CREATE") &&
				!strings.HasPrefix(strings.ToUpper(trimmed), "DROP")) {
				continue
			}
		}

		// 检查是否在CREATE TABLE语句块中
		if inCreateTable {
			// 检查当前address表是否包含private字段
			if currentTable == "address" || currentTable == "addresses" {
				if strings.Contains(strings.ToLower(line), "private") || strings.Contains(strings.ToLower(line), "private_enc") {
					isWalletFile = true
					if isLargeFile {
						fmt.Printf("  找到钱包表 %s 包含private字段，提前退出扫描\n", currentTable)
					}
					return tables, true, nil
				}
			}

			// 检查CREATE TABLE语句块是否结束
			if strings.Contains(line, ");") || strings.Contains(line, ") ENGINE") {
				inCreateTable = false
				currentTable = ""
			}
		}

		// 匹配 CREATE TABLE
		if matches := createTableRegex.FindAllStringSubmatch(line, -1); matches != nil {
			for _, match := range matches {
				if len(match) > 1 {
					tableName := strings.ToLower(match[1])
					if !tableSet[tableName] {
						tables = append(tables, tableName)
						tableSet[tableName] = true

						// 设置当前处理的表
						currentTable = tableName
						inCreateTable = true

						// 早期退出检查：找到关键表名就可以退出（address表除外，需要检查字段）
						if shouldEarlyExit(tableName) {
							if isLargeFile {
								reason := getEarlyExitReason(tableName)
								fmt.Printf("  找到关键表 %s (%s)，提前退出扫描\n", tableName, reason)
							}
							return tables, false, nil
						}
					}
				}
			}
		}

		// 匹配 INSERT INTO
		if matches := insertIntoRegex.FindAllStringSubmatch(line, -1); matches != nil {
			for _, match := range matches {
				if len(match) > 1 {
					tableName := strings.ToLower(match[1])
					if !tableSet[tableName] {
						tables = append(tables, tableName)
						tableSet[tableName] = true

						// 早期退出检查：找到关键表名就可以退出
						if shouldEarlyExit(tableName) {
							if isLargeFile {
								reason := getEarlyExitReason(tableName)
								fmt.Printf("  找到关键表 %s (%s)，提前退出扫描\n", tableName, reason)
							}
							return tables, false, nil
						}
					}
				}
			}
		}
	}

	// 大文件处理完成提示
	if isLargeFile {
		fmt.Printf("  大文件 %s 处理完成: 总共 %d 行，找到 %d 个表\n", fileName, lineCount, len(tables))
	}

	return tables, isWalletFile, scanner.Err()
}

// 统一的表名分类逻辑
func getTableCategory(tableName string) string {
	tableLower := strings.ToLower(tableName)

	// 按优先级检查高优先级类别
	if strings.HasPrefix(tableLower, "dms_") {
		return "结算老"
	}
	if strings.Contains(tableLower, "会员") {
		return "结算"
	}
	if strings.HasPrefix(tableLower, "pp_") {
		return "商城v5"
	}
	if tableLower == "user" {
		return "商城v3"
	}
	if tableLower == "coin_address" {
		return "区块链"
	}
	return ""
}

// 检查是否应该早期退出扫描（找到关键表名）
func shouldEarlyExit(tableName string) bool {
	category := getTableCategory(tableName)
	// 只有高优先级类别需要早期退出，address表需要特殊验证所以不在此退出
	return category == "结算老" || category == "结算" || category == "商城v5" || category == "商城v3" || category == "区块链"
}

// 获取早期退出的原因说明
func getEarlyExitReason(tableName string) string {
	category := getTableCategory(tableName)
	switch category {
	case "结算老":
		return "dms_前缀→结算老"
	case "结算":
		return "包含会员→结算"
	case "商城v5":
		return "pp_user前缀→商城v5"
	case "商城v3":
		return "user表→商城v3"
	case "区块链":
		return "coin_address表→区块链"
	default:
		return "关键表匹配"
	}
}

// 单个表名匹配逻辑
func matchSingleTable(foundTable, requiredTable string) bool {
	// address和addresses使用精确匹配
	if requiredTable == "address" || requiredTable == "addresses" {
		return foundTable == requiredTable
	}
	// 其他使用完全匹配或包含关系
	return foundTable == requiredTable || strings.Contains(foundTable, requiredTable)
}

// 检查是否包含任一必需的表名
func matchesAnyTable(foundTables, requiredTables []string) bool {
	for _, foundTable := range foundTables {
		foundLower := strings.ToLower(foundTable)
		for _, required := range requiredTables {
			requiredLower := strings.ToLower(required)
			if matchSingleTable(foundLower, requiredLower) {
				return true
			}
		}
	}
	return false
}

// 将文件移动到指定分类目录
func moveFileToCategory(filePath, category string) bool {
	fileName := filepath.Base(filePath)
	targetDir := filepath.Join(TargetDir, category)
	targetPath := filepath.Join(targetDir, fileName)

	// 如果目标文件已存在，生成新名称
	if _, err := os.Stat(targetPath); err == nil {
		ext := filepath.Ext(fileName)
		nameWithoutExt := strings.TrimSuffix(fileName, ext)
		counter := 1
		for {
			newName := fmt.Sprintf("%s_%d%s", nameWithoutExt, counter, ext)
			targetPath = filepath.Join(targetDir, newName)
			if _, err := os.Stat(targetPath); os.IsNotExist(err) {
				break
			}
			counter++
		}
	}

	// 移动文件
	if err := os.Rename(filePath, targetPath); err != nil {
		logger.Printf("移动文件失败 %s -> %s: %v", filePath, targetPath, err)
		return false
	}

	logger.Printf("移动文件: %s -> %s/%s", filePath, category, filepath.Base(targetPath))
	return true
}
