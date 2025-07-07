package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	CacheFile      = ".processed_files.cache"
	LogFile        = "extraction.log"
	OutputDir      = "sqls"
	MaxFileSize    = 10 * 1024 * 1024 * 1024 // 10GB
	MaxNestedDepth = 3                       // 最大嵌套深度
	AutoCleanup    = true                    // 自动删除解压后的文件
)

type FileCache struct {
	ProcessedFiles map[string]string // 文件路径 -> 文件标识(修改时间+大小)
}

type ExtractionLog struct {
	Timestamp   string `json:"timestamp"`
	SourceFile  string `json:"source_file"`
	ExtractedTo string `json:"extracted_to"`
	FileSize    int64  `json:"file_size"`
	Status      string `json:"status"`
}

// 用于跟踪每次处理提取的文件
type ExtractionResult struct {
	ExtractedFiles []string // 提取出的SQL文件路径列表
	NestedArchives []string // 提取出的嵌套压缩文件路径列表
	Success        bool     // 是否成功
	Error          error    // 错误信息
}

var (
	cache          FileCache
	logger         *log.Logger
	logFile        *os.File
	processedCount int // 已处理文件计数，用于批量保存缓存
)

func main() {
	// 设置信号处理，确保异常终止时保存缓存
	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt, syscall.SIGTERM)
		<-c
		fmt.Println("\n接收到终止信号，正在保存缓存...")
		saveCache()
		fmt.Println("缓存已保存，程序退出")
		os.Exit(0)
	}()

	if len(os.Args) < 2 {
		fmt.Printf("使用方法: %s <压缩文件路径或目录>\n", os.Args[0])
		fmt.Println("支持的格式: .zip, .gz, .tar.gz, .7z")
		fmt.Println("示例: go run extract_sql.go ./archives/")
		fmt.Println("注意: 启用了自动清理功能，提取完成后会删除临时文件")
		fmt.Println("TAR.GZ格式现已完全支持！")
		os.Exit(1)
	}

	inputPath := os.Args[1]

	// 初始化
	if err := initialize(); err != nil {
		log.Fatalf("初始化失败: %v", err)
	}
	defer cleanup()

	// 开始处理
	logger.Printf("开始处理: %s", inputPath)

	fileInfo, err := os.Stat(inputPath)
	if err != nil {
		log.Fatalf("无法访问路径: %v", err)
	}

	var totalProcessed, totalSkipped, totalErrors int

	if fileInfo.IsDir() {
		// 处理目录
		err = filepath.Walk(inputPath, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				logger.Printf("访问文件失败 %s: %v", path, err)
				totalErrors++
				return nil
			}

			if !info.IsDir() {
				if isCompressedFile(path) {
					// 处理压缩文件
					status := processFile(path)
					switch status {
					case "processed":
						totalProcessed++
					case "skipped":
						totalSkipped++
					case "error":
						totalErrors++
					}
				} else if strings.HasSuffix(strings.ToLower(path), ".sql") {
					// 处理直接的SQL文件
					status := processSQLFile(path)
					switch status {
					case "processed":
						totalProcessed++
					case "skipped":
						totalSkipped++
					case "error":
						totalErrors++
					}
				}
			}
			return nil
		})
		if err != nil {
			log.Fatalf("遍历目录失败: %v", err)
		}
	} else {
		// 处理单个文件
		if isCompressedFile(inputPath) {
			status := processFile(inputPath)
			switch status {
			case "processed":
				totalProcessed++
			case "skipped":
				totalSkipped++
			case "error":
				totalErrors++
			}
		} else if strings.HasSuffix(strings.ToLower(inputPath), ".sql") {
			// 处理直接的SQL文件
			status := processSQLFile(inputPath)
			switch status {
			case "processed":
				totalProcessed++
			case "skipped":
				totalSkipped++
			case "error":
				totalErrors++
			}
		} else {
			fmt.Printf("不支持的文件格式: %s\n", inputPath)
		}
	}

	// 输出统计
	logger.Printf("处理完成! 已处理: %d, 跳过: %d, 错误: %d", totalProcessed, totalSkipped, totalErrors)
	fmt.Printf("\n=== 处理统计 ===\n")
	fmt.Printf("已处理文件: %d\n", totalProcessed)
	fmt.Printf("跳过文件: %d\n", totalSkipped)
	fmt.Printf("错误文件: %d\n", totalErrors)
	fmt.Printf("SQL文件保存在: %s\n", OutputDir)
	fmt.Printf("日志文件: %s\n", LogFile)
	if AutoCleanup {
		fmt.Printf("已启用自动清理功能，临时文件已删除\n")
	}
}

// 初始化缓存、日志等
func initialize() error {
	// 创建输出目录
	if err := os.MkdirAll(OutputDir, 0755); err != nil {
		return fmt.Errorf("创建输出目录失败: %v", err)
	}

	// 初始化缓存和计数器
	cache.ProcessedFiles = make(map[string]string)
	processedCount = 0
	loadCache()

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
	// 确保最终保存缓存
	saveCache()
	if processedCount > 0 {
		logger.Printf("程序结束，最终保存缓存，共处理 %d 个文件", processedCount)
	}
	if logFile != nil {
		logFile.Close()
	}
}

// 加载缓存文件
func loadCache() {
	file, err := os.Open(CacheFile)
	if err != nil {
		return // 缓存文件不存在，忽略
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.SplitN(line, "|", 2)
		if len(parts) == 2 {
			cache.ProcessedFiles[parts[0]] = parts[1]
		}
	}
}

// 保存缓存文件
func saveCache() {
	file, err := os.Create(CacheFile)
	if err != nil {
		logger.Printf("保存缓存失败: %v", err)
		return
	}
	defer file.Close()

	for path, identity := range cache.ProcessedFiles {
		fmt.Fprintf(file, "%s|%s\n", path, identity)
	}
}

// 计算文件标识(基于修改时间和文件大小，比MD5快得多)
// 性能优化：对于大文件，MD5计算可能需要几十秒到几分钟
// 而获取文件属性只需要毫秒级时间，性能提升可达数千倍
func calculateFileIdentity(filePath string) (string, error) {
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return "", err
	}

	// 使用修改时间+文件大小作为文件标识
	// 这个组合在实际使用中已经足够准确，重复的概率极低
	modTime := fileInfo.ModTime().Unix()
	size := fileInfo.Size()

	return fmt.Sprintf("%d_%d", modTime, size), nil
}

// 检查文件是否已处理
func isFileProcessed(filePath string) bool {
	identity, err := calculateFileIdentity(filePath)
	if err != nil {
		return false
	}

	cachedIdentity, exists := cache.ProcessedFiles[filePath]
	return exists && cachedIdentity == identity
}

// 标记文件为已处理
func markFileProcessed(filePath string) {
	identity, err := calculateFileIdentity(filePath)
	if err != nil {
		logger.Printf("计算文件标识失败 %s: %v", filePath, err)
		return
	}
	cache.ProcessedFiles[filePath] = identity
}

// 检查是否为压缩文件
func isCompressedFile(filePath string) bool {
	ext := strings.ToLower(filepath.Ext(filePath))
	supportedExts := []string{".zip", ".gz", ".7z"}

	for _, supportedExt := range supportedExts {
		if ext == supportedExt {
			return true
		}
	}

	// 检查 .tar.gz
	if strings.HasSuffix(strings.ToLower(filePath), ".tar.gz") {
		return true
	}

	return false
}

// 检查文件是否在根目录（不包含路径分隔符）
func isFileInRootDir(fileName string) bool {
	// 清理路径并检查是否包含目录分隔符
	cleanPath := filepath.Clean(fileName)
	return !strings.Contains(cleanPath, "/") && !strings.Contains(cleanPath, "\\")
}

// 检查文件名是否为压缩文件格式
func isCompressedFileName(fileName string) bool {
	ext := strings.ToLower(filepath.Ext(fileName))
	supportedExts := []string{".zip", ".gz", ".7z"}

	for _, supportedExt := range supportedExts {
		if ext == supportedExt {
			return true
		}
	}

	// 检查 .tar.gz
	return strings.HasSuffix(fileName, ".tar.gz")
}

// 处理嵌套的压缩文件
func processNestedArchive(nestedPath, parentPath string) (*ExtractionResult, error) {
	return processNestedArchiveWithDepth(nestedPath, parentPath, 1)
}

// 带深度限制的嵌套压缩文件处理
func processNestedArchiveWithDepth(nestedPath, parentPath string, depth int) (*ExtractionResult, error) {
	logger.Printf("处理嵌套压缩文件: %s (来源: %s, 深度: %d)", nestedPath, parentPath, depth)

	// 检查深度限制
	if depth > MaxNestedDepth {
		logger.Printf("嵌套深度超过限制 %d，跳过: %s", MaxNestedDepth, nestedPath)
		fmt.Printf("  警告: 嵌套深度过深，跳过: %s\n", filepath.Base(nestedPath))
		return &ExtractionResult{Success: true}, nil
	}

	// 检查嵌套文件是否为支持的压缩格式
	if !isCompressedFile(nestedPath) {
		return &ExtractionResult{Success: true}, nil
	}

	// 根据文件类型选择解压方法
	var extractFunc func(string) (*ExtractionResult, error)
	ext := strings.ToLower(filepath.Ext(nestedPath))

	switch {
	case ext == ".zip":
		extractFunc = extractZip
	case ext == ".gz":
		if strings.HasSuffix(strings.ToLower(nestedPath), ".tar.gz") {
			extractFunc = extractTarGz
		} else {
			extractFunc = extractGzip
		}
	default:
		logger.Printf("嵌套文件格式不支持: %s", nestedPath)
		return &ExtractionResult{Success: true}, nil
	}

	// 执行解压
	result, err := extractFunc(nestedPath)
	if err != nil {
		return result, err
	}

	// 如果有更深层的嵌套文件，继续处理（带深度限制）
	if len(result.NestedArchives) > 0 && depth < MaxNestedDepth {
		fmt.Printf("    发现 %d 个嵌套文件（深度 %d）\n", len(result.NestedArchives), depth+1)

		var allExtractedFiles []string
		allExtractedFiles = append(allExtractedFiles, result.ExtractedFiles...)

		for _, deepNestedArchive := range result.NestedArchives {
			deepResult, err := processNestedArchiveWithDepth(deepNestedArchive, nestedPath, depth+1)
			if err != nil {
				logger.Printf("处理深层嵌套文件失败 %s: %v", deepNestedArchive, err)
				continue
			}
			allExtractedFiles = append(allExtractedFiles, deepResult.ExtractedFiles...)
		}

		result.ExtractedFiles = allExtractedFiles
		// 不再传递更深层的嵌套文件列表，避免无限递归
		result.NestedArchives = []string{}
	}

	return result, nil
}

// 处理单个文件
func processFile(filePath string) string {
	// 检查是否已处理
	if isFileProcessed(filePath) {
		fmt.Printf("跳过已处理文件: %s\n", filePath)
		logger.Printf("跳过已处理文件: %s", filePath)
		return "skipped"
	}

	// 检查文件大小
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		fmt.Printf("获取文件信息失败 %s: %v\n", filePath, err)
		logger.Printf("获取文件信息失败 %s: %v", filePath, err)
		return "error"
	}

	if fileInfo.Size() > MaxFileSize {
		fmt.Printf("文件过大，跳过: %s (%.2f MB)\n", filePath, float64(fileInfo.Size())/(1024*1024))
		logger.Printf("文件过大，跳过: %s (%.2f MB)", filePath, float64(fileInfo.Size())/(1024*1024))
		return "skipped"
	}

	fmt.Printf("正在处理: %s (%.2f MB)\n", filePath, float64(fileInfo.Size())/(1024*1024))

	// 根据文件类型选择解压方法
	var extractFunc func(string) (*ExtractionResult, error)
	ext := strings.ToLower(filepath.Ext(filePath))

	switch {
	case ext == ".zip":
		extractFunc = extractZip
	case ext == ".gz":
		if strings.HasSuffix(strings.ToLower(filePath), ".tar.gz") {
			extractFunc = extractTarGz
		} else {
			extractFunc = extractGzip
		}
	case ext == ".7z":
		fmt.Printf("7z格式需要外部工具，跳过: %s\n", filePath)
		logger.Printf("7z格式暂不支持: %s", filePath)
		return "skipped"
	default:
		fmt.Printf("不支持的格式: %s\n", filePath)
		logger.Printf("不支持的格式: %s", filePath)
		return "error"
	}

	// 执行解压
	result, err := extractFunc(filePath)
	if err != nil {
		fmt.Printf("解压失败 %s: %v\n", filePath, err)
		logger.Printf("解压失败 %s: %v", filePath, err)
		return "error"
	}

	// 处理嵌套的压缩文件 (只处理根目录的，不递归子目录)
	if len(result.NestedArchives) > 0 {
		fmt.Printf("发现 %d 个嵌套压缩文件，开始处理\n", len(result.NestedArchives))
		logger.Printf("开始处理嵌套压缩文件: %d 个 (来源: %s)", len(result.NestedArchives), filePath)

		for _, nestedArchive := range result.NestedArchives {
			fmt.Printf("  处理嵌套文件: %s\n", filepath.Base(nestedArchive))
			nestedResult, err := processNestedArchive(nestedArchive, filePath)
			if err != nil {
				logger.Printf("处理嵌套文件失败 %s: %v", nestedArchive, err)
				continue
			}

			// 将嵌套文件的提取结果合并到主结果中
			result.ExtractedFiles = append(result.ExtractedFiles, nestedResult.ExtractedFiles...)
			// 注意：不再合并更深层的嵌套文件，避免无限递归（已在processNestedArchiveWithDepth中处理）
		}
	}

	// 如果启用自动清理且处理成功，删除临时的嵌套压缩文件（但保留SQL文件）
	if AutoCleanup && result.Success && len(result.NestedArchives) > 0 {
		deletedCount := 0

		// 去重，避免重复删除
		fileSet := make(map[string]bool)
		for _, file := range result.NestedArchives {
			fileSet[file] = true
		}

		for file := range fileSet {
			if err := os.Remove(file); err != nil {
				logger.Printf("删除临时压缩文件失败 %s: %v", file, err)
			} else {
				deletedCount++
			}
		}

		if deletedCount > 0 {
			fmt.Printf("已清理 %d 个临时压缩文件\n", deletedCount)
			logger.Printf("清理了 %d 个临时压缩文件 (来源: %s)", deletedCount, filePath)
		}
	}

	// 标记为已处理
	markFileProcessed(filePath)
	processedCount++

	// 每个文件处理完立即保存缓存，确保不丢失任何进度
	saveCache()
	logger.Printf("成功处理: %s (已保存缓存)", filePath)
	return "processed"
}

// 处理直接的SQL文件（复制到输出目录）
func processSQLFile(filePath string) string {
	// 检查是否已处理
	if isFileProcessed(filePath) {
		fmt.Printf("跳过已处理SQL文件: %s\n", filePath)
		logger.Printf("跳过已处理SQL文件: %s", filePath)
		return "skipped"
	}

	// 检查文件大小
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		fmt.Printf("获取SQL文件信息失败 %s: %v\n", filePath, err)
		logger.Printf("获取SQL文件信息失败 %s: %v", filePath, err)
		return "error"
	}

	if fileInfo.Size() > MaxFileSize {
		fmt.Printf("SQL文件过大，跳过: %s (%.2f MB)\n", filePath, float64(fileInfo.Size())/(1024*1024))
		logger.Printf("SQL文件过大，跳过: %s (%.2f MB)", filePath, float64(fileInfo.Size())/(1024*1024))
		return "skipped"
	}

	fmt.Printf("正在复制SQL文件: %s (%.2f MB)\n", filePath, float64(fileInfo.Size())/(1024*1024))

	// 生成输出文件名
	outputName := generateOutputFileName(filepath.Base(filePath), filePath)
	outputPath := filepath.Join(OutputDir, outputName)

	// 复制文件
	sourceFile, err := os.Open(filePath)
	if err != nil {
		fmt.Printf("打开SQL文件失败 %s: %v\n", filePath, err)
		logger.Printf("打开SQL文件失败 %s: %v", filePath, err)
		return "error"
	}
	defer sourceFile.Close()

	destFile, err := os.Create(outputPath)
	if err != nil {
		fmt.Printf("创建输出文件失败 %s: %v\n", outputPath, err)
		logger.Printf("创建输出文件失败 %s: %v", outputPath, err)
		return "error"
	}
	defer destFile.Close()

	_, err = io.Copy(destFile, sourceFile)
	if err != nil {
		fmt.Printf("复制SQL文件内容失败 %s: %v\n", filePath, err)
		logger.Printf("复制SQL文件内容失败 %s: %v", filePath, err)
		return "error"
	}

	// 记录日志
	logger.Printf("复制SQL文件: %s -> %s", filePath, outputPath)
	fmt.Printf("已复制SQL文件: %s\n", filepath.Base(filePath))

	// 标记为已处理
	markFileProcessed(filePath)
	processedCount++

	// 每个文件处理完立即保存缓存，确保不丢失任何进度
	saveCache()
	logger.Printf("成功复制SQL文件: %s (已保存缓存)", filePath)

	return "processed"
}

// 解压ZIP文件
func extractZip(filePath string) (*ExtractionResult, error) {
	result := &ExtractionResult{
		ExtractedFiles: make([]string, 0),
		NestedArchives: make([]string, 0),
		Success:        false,
	}

	reader, err := zip.OpenReader(filePath)
	if err != nil {
		result.Error = err
		return result, err
	}
	defer reader.Close()

	extractedCount := 0
	nestedCount := 0

	for _, file := range reader.File {
		fileName := strings.ToLower(file.Name)

		// 检查是否为SQL文件
		if strings.HasSuffix(fileName, ".sql") {
			outputPath, err := extractZipFile(file, filePath)
			if err != nil {
				logger.Printf("提取ZIP文件失败 %s: %v", file.Name, err)
				continue
			}
			result.ExtractedFiles = append(result.ExtractedFiles, outputPath)
			extractedCount++
		} else if isFileInRootDir(file.Name) && isCompressedFileName(fileName) {
			// 检查根目录中的嵌套压缩文件
			outputPath, err := extractZipFile(file, filePath)
			if err != nil {
				logger.Printf("提取嵌套压缩文件失败 %s: %v", file.Name, err)
				continue
			}
			result.NestedArchives = append(result.NestedArchives, outputPath)
			nestedCount++
		}
	}

	result.Success = true
	fmt.Printf("从 %s 提取了 %d 个SQL文件", filepath.Base(filePath), extractedCount)
	if nestedCount > 0 {
		fmt.Printf("，%d 个嵌套压缩文件", nestedCount)
	}
	fmt.Println()
	return result, nil
}

// 从ZIP中提取单个文件
func extractZipFile(file *zip.File, sourcePath string) (string, error) {
	reader, err := file.Open()
	if err != nil {
		return "", err
	}
	defer reader.Close()

	// 生成输出文件名
	outputName := generateOutputFileName(file.Name, sourcePath)
	outputPath := filepath.Join(OutputDir, outputName)

	// 创建输出文件
	outFile, err := os.Create(outputPath)
	if err != nil {
		return "", err
	}
	defer outFile.Close()

	// 复制内容
	_, err = io.Copy(outFile, reader)
	if err != nil {
		return "", err
	}

	// 记录日志
	logger.Printf("提取: %s -> %s (来源: %s)", file.Name, outputPath, sourcePath)
	return outputPath, nil
}

// 解压GZIP文件
func extractGzip(filePath string) (*ExtractionResult, error) {
	result := &ExtractionResult{
		ExtractedFiles: make([]string, 0),
		NestedArchives: make([]string, 0),
		Success:        false,
	}

	file, err := os.Open(filePath)
	if err != nil {
		result.Error = err
		return result, err
	}
	defer file.Close()

	reader, err := gzip.NewReader(file)
	if err != nil {
		result.Error = err
		return result, err
	}
	defer reader.Close()

	// 获取原始文件名
	fileName := strings.TrimSuffix(filepath.Base(filePath), ".gz")
	fileNameLower := strings.ToLower(fileName)

	// 检查是否为SQL文件或嵌套压缩文件
	if strings.HasSuffix(fileNameLower, ".sql") {
		// 处理SQL文件
		outputName := generateOutputFileName(fileName, filePath)
		outputPath := filepath.Join(OutputDir, outputName)

		outFile, err := os.Create(outputPath)
		if err != nil {
			result.Error = err
			return result, err
		}
		defer outFile.Close()

		_, err = io.Copy(outFile, reader)
		if err != nil {
			result.Error = err
			return result, err
		}

		result.ExtractedFiles = append(result.ExtractedFiles, outputPath)
		logger.Printf("提取: %s -> %s (来源: %s)", fileName, outputPath, filePath)
		fmt.Printf("从 %s 提取了 1 个SQL文件\n", filepath.Base(filePath))

	} else if isCompressedFileName(fileNameLower) {
		// 处理嵌套压缩文件
		outputName := generateOutputFileName(fileName, filePath)
		outputPath := filepath.Join(OutputDir, outputName)

		outFile, err := os.Create(outputPath)
		if err != nil {
			result.Error = err
			return result, err
		}
		defer outFile.Close()

		_, err = io.Copy(outFile, reader)
		if err != nil {
			result.Error = err
			return result, err
		}

		result.NestedArchives = append(result.NestedArchives, outputPath)
		logger.Printf("提取嵌套压缩文件: %s -> %s (来源: %s)", fileName, outputPath, filePath)
		fmt.Printf("从 %s 提取了 1 个嵌套压缩文件\n", filepath.Base(filePath))

	} else {
		// 既不是SQL文件也不是压缩文件，跳过
		logger.Printf("跳过非SQL和非压缩文件: %s (来源: %s)", fileName, filePath)
	}

	result.Success = true
	return result, nil
}

// 解压TAR.GZ文件
func extractTarGz(filePath string) (*ExtractionResult, error) {
	result := &ExtractionResult{
		ExtractedFiles: make([]string, 0),
		NestedArchives: make([]string, 0),
		Success:        false,
	}

	// 检查文件大小
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		result.Error = err
		return result, err
	}

	fileSize := fileInfo.Size()
	logger.Printf("处理tar.gz文件: %s, 大小: %.2f GB", filepath.Base(filePath), float64(fileSize)/1024/1024/1024)

	// 如果文件太大（超过10GB），给出警告
	if fileSize > 10*1024*1024*1024 {
		logger.Printf("警告: 文件很大(%.2f GB)，处理可能需要较长时间", float64(fileSize)/1024/1024/1024)
	}

	// 验证文件完整性
	logger.Printf("验证tar.gz文件完整性...")
	if err := validateTarGz(filePath); err != nil {
		logger.Printf("文件验证失败: %v", err)
		result.Error = fmt.Errorf("文件验证失败: %v", err)
		return result, err
	}
	logger.Printf("文件验证通过")

	// 打开文件
	file, err := os.Open(filePath)
	if err != nil {
		result.Error = err
		return result, err
	}
	defer file.Close()

	// 创建gzip读取器
	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		result.Error = err
		return result, err
	}
	defer gzipReader.Close()

	// 创建tar读取器
	tarReader := tar.NewReader(gzipReader)

	extractedCount := 0
	nestedCount := 0
	processedCount := 0

	// 遍历tar中的所有文件
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break // 到达文件末尾
		}
		if err != nil {
			logger.Printf("读取tar文件失败: %v", err)
			// 如果是EOF错误，可能是文件不完整，但不应该继续处理
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				logger.Printf("tar文件可能不完整或损坏: %s", filePath)
				// 如果已经处理了一些文件，不完全失败
				if processedCount > 0 {
					logger.Printf("已成功处理 %d 个文件，忽略后续错误", processedCount)
					break
				}
				result.Error = fmt.Errorf("tar文件读取失败: %v", err)
				return result, err
			}
			continue
		}

		processedCount++

		// 每处理100个文件输出一次进度
		if processedCount%100 == 0 {
			logger.Printf("已处理 %d 个文件...", processedCount)
		}

		// 跳过目录
		if header.Typeflag == tar.TypeDir {
			continue
		}

		fileName := strings.ToLower(header.Name)

		// 检查是否为SQL文件
		if strings.HasSuffix(fileName, ".sql") {
			outputPath, err := extractTarFile(tarReader, header, filePath)
			if err != nil {
				logger.Printf("提取TAR.GZ中的SQL文件失败 %s: %v", header.Name, err)
				continue
			}
			result.ExtractedFiles = append(result.ExtractedFiles, outputPath)
			extractedCount++
		} else if isFileInRootDir(header.Name) && isCompressedFileName(fileName) {
			// 检查根目录中的嵌套压缩文件
			outputPath, err := extractTarFile(tarReader, header, filePath)
			if err != nil {
				logger.Printf("提取TAR.GZ中的嵌套压缩文件失败 %s: %v", header.Name, err)
				continue
			}
			result.NestedArchives = append(result.NestedArchives, outputPath)
			nestedCount++
		}
	}

	result.Success = true
	fmt.Printf("从 %s 提取了 %d 个SQL文件", filepath.Base(filePath), extractedCount)
	if nestedCount > 0 {
		fmt.Printf("，%d 个嵌套压缩文件", nestedCount)
	}
	fmt.Println()
	return result, nil
}

// 从TAR中提取单个文件
func extractTarFile(tarReader *tar.Reader, header *tar.Header, sourcePath string) (string, error) {
	// 生成输出文件名
	outputName := generateOutputFileName(header.Name, sourcePath)
	outputPath := filepath.Join(OutputDir, outputName)

	// 创建输出文件
	outFile, err := os.Create(outputPath)
	if err != nil {
		return "", err
	}
	defer outFile.Close()

	// 限制单个文件的最大大小（10GB）
	maxSize := int64(10240 * 1024 * 1024)
	limitedReader := io.LimitReader(tarReader, maxSize)

	// 复制内容
	written, err := io.Copy(outFile, limitedReader)
	if err != nil {
		return "", fmt.Errorf("复制文件内容失败: %v", err)
	}

	// 检查文件大小
	if written >= maxSize {
		logger.Printf("警告: 文件 %s 可能被截断（超过10GB限制）", header.Name)
	}

	// 记录日志
	logger.Printf("提取: %s -> %s (%.2f MB) (来源: %s)", header.Name, outputPath, float64(written)/1024/1024/1024, sourcePath)
	return outputPath, nil
}

// 生成输出文件名，避免重名，同时保留文件来源信息
func generateOutputFileName(originalName, sourcePath string) string {
	// 获取原始SQL文件名
	sqlFileName := filepath.Base(originalName)
	ext := filepath.Ext(sqlFileName)
	nameWithoutExt := strings.TrimSuffix(sqlFileName, ext)

	// 获取压缩文件名（不含路径）
	archiveFileName := filepath.Base(sourcePath)
	archiveNameWithoutExt := strings.TrimSuffix(archiveFileName, filepath.Ext(archiveFileName))

	// 获取压缩文件所在目录路径（如果有的话）
	sourceDir := filepath.Dir(sourcePath)
	sourceDirName := filepath.Base(sourceDir)

	// 清理文件名中的特殊字符，避免文件系统问题
	cleanArchiveName := cleanFileName(archiveNameWithoutExt)
	cleanDirName := cleanFileName(sourceDirName)
	cleanSqlName := cleanFileName(nameWithoutExt)

	// 构建新的文件名：[目录名_]压缩文件名_SQL文件名.sql
	var newFileName string
	if sourceDirName != "." && sourceDirName != "" && sourceDirName != filepath.Base(sourcePath) {
		// 如果有有意义的目录名，包含目录信息
		newFileName = fmt.Sprintf("%s_%s_%s%s", cleanDirName, cleanArchiveName, cleanSqlName, ext)
	} else {
		// 只使用压缩文件名
		newFileName = fmt.Sprintf("%s_%s%s", cleanArchiveName, cleanSqlName, ext)
	}

	return newFileName
}

// 清理文件名中的特殊字符
func cleanFileName(name string) string {
	// 替换特殊字符为下划线
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
		" ", "_",
		".", "_",
	)
	cleaned := replacer.Replace(name)

	// 移除多个连续的下划线
	for strings.Contains(cleaned, "__") {
		cleaned = strings.ReplaceAll(cleaned, "__", "_")
	}

	// 移除开头和结尾的下划线
	cleaned = strings.Trim(cleaned, "_")

	// 如果清理后为空，使用默认名称
	if cleaned == "" {
		cleaned = "unnamed"
	}

	return cleaned
}

// 计算字符串哈希
func calculateStringHash(s string) string {
	hash := md5.Sum([]byte(s))
	return hex.EncodeToString(hash[:])
}

// 检查tar.gz文件是否损坏
func validateTarGz(filePath string) error {
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	// 创建gzip读取器
	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("gzip文件损坏: %v", err)
	}
	defer gzipReader.Close()

	// 创建tar读取器
	tarReader := tar.NewReader(gzipReader)

	// 尝试读取前几个文件头来验证
	count := 0
	for count < 5 { // 只检查前5个文件
		_, err := tarReader.Next()
		if err == io.EOF {
			break // 正常结束
		}
		if err != nil {
			return fmt.Errorf("tar文件损坏: %v", err)
		}
		count++
	}

	return nil
}
