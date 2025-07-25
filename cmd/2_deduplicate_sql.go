package main

import (
	"bufio"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const (
	BaseDir   = "G:\\"
	SourceDir = BaseDir + "sqls"         // 源目录
	TargetDir = BaseDir + "sqls_only"    // 目标目录
	CacheFile = BaseDir + ".dedup_cache" // 缓存文件
	LogFile   = BaseDir + "dedup.log"    // 日志文件
)

type DeduplicationCache struct {
	ProcessedHashes map[string]string // MD5哈希 -> 保留的文件名
	ProcessedFiles  map[string]string // 文件路径 -> MD5哈希
}

var (
	cache   DeduplicationCache
	logger  *log.Logger
	logFile *os.File
)

func main() {
	fmt.Println("=== SQL文件去重工具 ===")
	fmt.Printf("源目录: %s\n", SourceDir)
	fmt.Printf("目标目录: %s\n", TargetDir)
	fmt.Printf("缓存文件: %s\n", CacheFile)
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
	logger.Printf("开始去重处理: %s -> %s", SourceDir, TargetDir)
	fmt.Printf("开始扫描 %s 目录...\n\n", SourceDir)

	var totalFiles, duplicateFiles, newFiles, skippedFiles, errorFiles int

	err := filepath.Walk(SourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			logger.Printf("访问文件失败 %s: %v", path, err)
			errorFiles++
			return nil
		}

		// 只处理.sql文件
		if !info.IsDir() && strings.HasSuffix(strings.ToLower(path), ".sql") {
			totalFiles++
			status := processFile(path)
			switch status {
			case "new":
				newFiles++
			case "duplicate":
				duplicateFiles++
			case "skipped":
				skippedFiles++
			case "error":
				errorFiles++
			}
		}
		return nil
	})

	if err != nil {
		log.Fatalf("遍历目录失败: %v", err)
	}

	// 输出统计
	fmt.Printf("\n=== 去重统计 ===\n")
	fmt.Printf("总文件数: %d\n", totalFiles)
	fmt.Printf("新文件(已移动): %d\n", newFiles)
	fmt.Printf("重复文件(保留原处): %d\n", duplicateFiles)
	fmt.Printf("已处理文件(跳过): %d\n", skippedFiles)
	fmt.Printf("错误文件: %d\n", errorFiles)
	fmt.Printf("去重后目录: %s\n", TargetDir)
	fmt.Printf("日志文件: %s\n", LogFile)

	logger.Printf("去重完成! 总计: %d, 新文件: %d, 重复: %d, 跳过: %d, 错误: %d",
		totalFiles, newFiles, duplicateFiles, skippedFiles, errorFiles)

	// 显示缓存统计
	fmt.Printf("\n=== 缓存统计 ===\n")
	fmt.Printf("缓存的唯一文件数: %d\n", len(cache.ProcessedHashes))
	fmt.Printf("缓存文件: %s\n", CacheFile)
}

// 初始化缓存、日志等
func initialize() error {
	// 创建目标目录
	if err := os.MkdirAll(TargetDir, 0755); err != nil {
		return fmt.Errorf("创建目标目录失败: %v", err)
	}

	// 初始化缓存
	cache.ProcessedHashes = make(map[string]string)
	cache.ProcessedFiles = make(map[string]string)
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
	saveCache()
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
		parts := strings.SplitN(line, "|", 3)
		if len(parts) == 3 {
			// 格式: 文件路径|MD5哈希|保留的文件名
			filePath := parts[0]
			md5Hash := parts[1]
			savedFileName := parts[2]

			cache.ProcessedFiles[filePath] = md5Hash
			cache.ProcessedHashes[md5Hash] = savedFileName
		}
	}

	fmt.Printf("加载缓存: %d 个文件记录, %d 个唯一文件\n",
		len(cache.ProcessedFiles), len(cache.ProcessedHashes))
}

// 保存缓存文件
func saveCache() {
	file, err := os.Create(CacheFile)
	if err != nil {
		logger.Printf("保存缓存失败: %v", err)
		return
	}
	defer file.Close()

	for filePath, md5Hash := range cache.ProcessedFiles {
		savedFileName := cache.ProcessedHashes[md5Hash]
		fmt.Fprintf(file, "%s|%s|%s\n", filePath, md5Hash, savedFileName)
	}
}

// 计算文件MD5
func calculateMD5(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hash := md5.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

// 处理单个文件
func processFile(filePath string) string {
	fileName := filepath.Base(filePath)

	// 检查文件是否已经处理过
	if cachedHash, exists := cache.ProcessedFiles[filePath]; exists {
		fmt.Printf("跳过已处理文件: %s (MD5: %s)\n", fileName, cachedHash[:8]+"...")
		logger.Printf("跳过已处理文件: %s", filePath)
		return "skipped"
	}

	// 计算MD5
	fmt.Printf("正在处理: %s", fileName)
	md5Hash, err := calculateMD5(filePath)
	if err != nil {
		fmt.Printf(" - 错误: %v\n", err)
		logger.Printf("计算MD5失败 %s: %v", filePath, err)
		return "error"
	}

	// 检查MD5是否已存在
	if existingFile, exists := cache.ProcessedHashes[md5Hash]; exists {
		fmt.Printf(" - 重复文件，跳过 (与 %s 相同)\n", existingFile)
		logger.Printf("重复文件: %s (MD5: %s, 原文件: %s)", filePath, md5Hash, existingFile)

		// 记录到缓存，但不复制文件
		cache.ProcessedFiles[filePath] = md5Hash
		saveCache()
		return "duplicate"
	}

	// 新文件，移动到目标目录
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
	if err := os.Rename(filePath, targetPath); err != nil {
		fmt.Printf(" - 移动失败: %v\n", err)
		logger.Printf("移动文件失败 %s -> %s: %v", filePath, targetPath, err)
		return "error"
	}

	fmt.Printf(" - 已移动 (MD5: %s)\n", md5Hash[:8]+"...")
	logger.Printf("移动文件: %s -> %s (MD5: %s)", filePath, targetPath, md5Hash)

	// 更新缓存
	cache.ProcessedFiles[filePath] = md5Hash
	cache.ProcessedHashes[md5Hash] = fileName
	saveCache()

	return "new"
}
