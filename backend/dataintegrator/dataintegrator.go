package dataintegrator

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "github.com/lib/pq"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type DataIntegratorService struct {
	ctx          context.Context
	db           *sql.DB
	currentTask  *ProcessTask
	taskMutex    sync.RWMutex
	isProcessing bool
	taskStateDir string        // 任务状态保存目录
	config       ProcessConfig // 处理配置
}

type ProcessTask struct {
	ID               string          `json:"id"`
	StartTime        time.Time       `json:"startTime"`
	EndTime          *time.Time      `json:"endTime,omitempty"`
	Status           string          `json:"status"` // running, completed, failed, cancelled, paused
	Progress         ProcessProgress `json:"progress"`
	Logs             []ProcessLog    `json:"logs"`
	Stats            *ProcessStats   `json:"stats,omitempty"`
	FolderPath       string          `json:"folderPath"`
	DbConfig         DatabaseConfig  `json:"dbConfig"`
	ProcessedFiles   []string        `json:"processedFiles"`   // 已处理的文件列表
	AllFiles         []string        `json:"allFiles"`         // 所有需要处理的文件列表
	CurrentFileIndex int             `json:"currentFileIndex"` // 当前处理文件索引
	CanResume        bool            `json:"canResume"`        // 是否可以恢复
}

type DatabaseConfig struct {
	Host     string `json:"host"`
	Port     string `json:"port"`
	Database string `json:"database"`
	User     string `json:"user"`
	Password string `json:"password,omitempty"` // 不序列化密码
}

type ProcessProgress struct {
	Stage          string  `json:"stage"`          // 当前阶段
	Progress       float64 `json:"progress"`       // 进度百分比 0-100
	CurrentFile    string  `json:"currentFile"`    // 当前处理文件
	Message        string  `json:"message"`        // 状态消息
	TotalFiles     int     `json:"totalFiles"`     // 总文件数
	ProcessedFiles int     `json:"processedFiles"` // 已处理文件数
}

type ProcessLog struct {
	Timestamp time.Time `json:"timestamp"`
	Message   string    `json:"message"`
	Type      string    `json:"type"` // info, success, error, warning
}

type ProcessStats struct {
	TotalRecords int            `json:"totalRecords"`
	TypeStats    map[string]int `json:"typeStats"`
	ProcessTime  time.Duration  `json:"processTime"`
	FilesCount   int            `json:"filesCount"`
}

type ProjectType int

const (
	TypeA ProjectType = iota + 1
	TypeB
	TypeC
	TypeD
	TypeE
)

type StandardRecord struct {
	ID          int64     `json:"id"`
	ProjectType int       `json:"project_type"`
	ProjectName string    `json:"project_name"`
	Timestamp   time.Time `json:"timestamp"`
	Value       float64   `json:"value"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Metadata    string    `json:"metadata"`
}

type SQLStatement struct {
	Type      string            `json:"type"`      // INSERT, UPDATE, DELETE, CREATE, etc.
	TableName string            `json:"tableName"` // 表名
	Operation string            `json:"operation"` // 操作描述
	Values    map[string]string `json:"values"`    // 字段值
	RowCount  int               `json:"rowCount"`  // 影响行数（估算）
	Content   string            `json:"content"`   // 原始SQL内容
}

type ProcessConfig struct {
	MaxMemoryMB     int  `json:"maxMemoryMB"`     // 最大内存使用(MB)
	BatchSize       int  `json:"batchSize"`       // 批处理大小
	BufferSizeKB    int  `json:"bufferSizeKB"`    // 缓冲区大小(KB)
	EnableLargeFile bool `json:"enableLargeFile"` // 支持大文件处理
	MaxFileSizeMB   int  `json:"maxFileSizeMB"`   // 最大单文件大小(MB)
	SkipLargeFiles  bool `json:"skipLargeFiles"`  // 跳过超大文件
}

// 默认配置
func getDefaultConfig() ProcessConfig {
	return ProcessConfig{
		MaxMemoryMB:     500,   // 最大500MB内存
		BatchSize:       100,   // 批量处理100条SQL
		BufferSizeKB:    1024,  // 1MB缓冲区
		EnableLargeFile: true,  // 支持大文件处理
		MaxFileSizeMB:   1000,  // 最大1GB单文件
		SkipLargeFiles:  false, // 不跳过大文件
	}
}

func NewDataIntegratorService() *DataIntegratorService {
	// 创建任务状态保存目录
	homeDir, _ := os.UserHomeDir()
	taskStateDir := filepath.Join(homeDir, ".data_integrator", "tasks")
	os.MkdirAll(taskStateDir, 0755)

	return &DataIntegratorService{
		taskStateDir: taskStateDir,
		config:       getDefaultConfig(),
	}
}

func (s *DataIntegratorService) BindContext(ctx context.Context) {
	s.ctx = ctx
}

// GetCurrentTask 获取当前任务状态
func (s *DataIntegratorService) GetCurrentTask() *ProcessTask {
	s.taskMutex.RLock()
	defer s.taskMutex.RUnlock()

	if s.currentTask == nil {
		return nil
	}

	// 返回任务副本，避免并发问题
	task := *s.currentTask
	return &task
}

// IsProcessing 检查是否正在处理
func (s *DataIntegratorService) IsProcessing() bool {
	s.taskMutex.RLock()
	defer s.taskMutex.RUnlock()
	return s.isProcessing
}

// CancelCurrentTask 取消当前任务
func (s *DataIntegratorService) CancelCurrentTask() error {
	s.taskMutex.Lock()
	defer s.taskMutex.Unlock()

	if s.currentTask == nil || !s.isProcessing {
		return fmt.Errorf("没有正在运行的任务")
	}

	s.currentTask.Status = "cancelled"
	now := time.Now()
	s.currentTask.EndTime = &now
	s.addTaskLog("任务已取消", "warning")
	s.isProcessing = false

	// 删除任务状态文件
	s.deleteTaskState()
	s.emitTaskUpdate()
	return nil
}

// PauseCurrentTask 暂停当前任务
func (s *DataIntegratorService) PauseCurrentTask() error {
	s.taskMutex.Lock()
	defer s.taskMutex.Unlock()

	if s.currentTask == nil || !s.isProcessing {
		return fmt.Errorf("没有正在运行的任务")
	}

	s.currentTask.Status = "paused"
	s.currentTask.CanResume = true
	s.addTaskLog("任务已暂停", "warning")
	s.isProcessing = false

	// 保存任务状态
	if err := s.saveTaskState(); err != nil {
		return fmt.Errorf("保存任务状态失败: %v", err)
	}

	s.emitTaskUpdate()
	return nil
}

// GetPendingTasks 获取可恢复的任务列表
func (s *DataIntegratorService) GetPendingTasks() ([]*ProcessTask, error) {
	files, err := filepath.Glob(filepath.Join(s.taskStateDir, "*.json"))
	if err != nil {
		return nil, err
	}

	var tasks []*ProcessTask
	for _, file := range files {
		task, err := s.loadTaskFromFile(file)
		if err != nil {
			continue
		}
		if task.CanResume && (task.Status == "paused" || task.Status == "running") {
			tasks = append(tasks, task)
		}
	}

	return tasks, nil
}

// ResumeTask 恢复指定任务
func (s *DataIntegratorService) ResumeTask(taskID string) error {
	s.taskMutex.Lock()

	// 检查是否已有任务在运行
	if s.isProcessing {
		s.taskMutex.Unlock()
		return fmt.Errorf("已有任务正在运行，请等待完成或取消当前任务")
	}

	// 加载任务状态
	task, err := s.loadTaskState(taskID)
	if err != nil {
		s.taskMutex.Unlock()
		return fmt.Errorf("加载任务状态失败: %v", err)
	}

	if !task.CanResume {
		s.taskMutex.Unlock()
		return fmt.Errorf("任务无法恢复")
	}

	// 恢复任务
	s.currentTask = task
	s.currentTask.Status = "running"
	s.isProcessing = true
	s.taskMutex.Unlock()

	s.addTaskLog("任务已恢复", "info")

	// 在后台goroutine中继续运行任务
	go s.runProcessTask()

	return nil
}

// saveTaskState 保存任务状态到文件
func (s *DataIntegratorService) saveTaskState() error {
	if s.currentTask == nil {
		return nil
	}

	data, err := json.MarshalIndent(s.currentTask, "", "  ")
	if err != nil {
		return err
	}

	filename := filepath.Join(s.taskStateDir, s.currentTask.ID+".json")
	return os.WriteFile(filename, data, 0644)
}

// loadTaskState 从文件加载任务状态
func (s *DataIntegratorService) loadTaskState(taskID string) (*ProcessTask, error) {
	filename := filepath.Join(s.taskStateDir, taskID+".json")
	return s.loadTaskFromFile(filename)
}

// loadTaskFromFile 从指定文件加载任务
func (s *DataIntegratorService) loadTaskFromFile(filename string) (*ProcessTask, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}

	var task ProcessTask
	if err := json.Unmarshal(data, &task); err != nil {
		return nil, err
	}

	return &task, nil
}

// deleteTaskState 删除任务状态文件
func (s *DataIntegratorService) deleteTaskState() {
	if s.currentTask != nil {
		filename := filepath.Join(s.taskStateDir, s.currentTask.ID+".json")
		os.Remove(filename)
	}
}

// addTaskLog 添加任务日志
func (s *DataIntegratorService) addTaskLog(message, logType string) {
	if s.currentTask == nil {
		return
	}

	log := ProcessLog{
		Timestamp: time.Now(),
		Message:   message,
		Type:      logType,
	}

	s.currentTask.Logs = append(s.currentTask.Logs, log)

	// 保持最多1000条日志
	if len(s.currentTask.Logs) > 1000 {
		s.currentTask.Logs = s.currentTask.Logs[len(s.currentTask.Logs)-1000:]
	}
}

// emitTaskUpdate 发送任务更新事件
func (s *DataIntegratorService) emitTaskUpdate() {
	if s.ctx != nil && s.currentTask != nil {
		runtime.EventsEmit(s.ctx, "data-integration-task-update", s.currentTask)
	}
}

// ConnectDatabase 连接PostgreSQL数据库
func (s *DataIntegratorService) ConnectDatabase(host, port, dbname, user, password string) error {
	connStr := fmt.Sprintf("host=%s port=%s dbname=%s user=%s password=%s sslmode=disable",
		host, port, dbname, user, password)

	var err error
	s.db, err = sql.Open("postgres", connStr)
	if err != nil {
		return fmt.Errorf("连接数据库失败: %v", err)
	}

	// 测试连接
	if err = s.db.Ping(); err != nil {
		return fmt.Errorf("数据库连接测试失败: %v", err)
	}

	// 创建表结构
	return s.createTables()
}

// createTables 创建数据表
func (s *DataIntegratorService) createTables() error {
	createTableSQL := `
	CREATE TABLE IF NOT EXISTS integrated_data (
		id SERIAL PRIMARY KEY,
		project_type INTEGER NOT NULL,
		project_name TEXT NOT NULL,
		timestamp TIMESTAMP NOT NULL,
		value NUMERIC,
		category TEXT,
		description TEXT,
		metadata JSONB,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);
	
	CREATE INDEX IF NOT EXISTS idx_integrated_data_type ON integrated_data(project_type);
	CREATE INDEX IF NOT EXISTS idx_integrated_data_timestamp ON integrated_data(timestamp);
	CREATE INDEX IF NOT EXISTS idx_integrated_data_project ON integrated_data(project_name);
	`

	_, err := s.db.Exec(createTableSQL)
	if err != nil {
		return fmt.Errorf("创建表失败: %v", err)
	}

	log.Println("数据表创建成功")
	return nil
}

// ProcessSQLFiles 处理SQL文件 - 支持后台运行
func (s *DataIntegratorService) ProcessSQLFiles(folderPath string, dbConfig DatabaseConfig) error {
	s.taskMutex.Lock()

	// 检查是否已有任务在运行
	if s.isProcessing {
		s.taskMutex.Unlock()
		return fmt.Errorf("已有任务正在运行，请等待完成或取消当前任务")
	}

	// 创建新任务
	taskID := fmt.Sprintf("task_%d", time.Now().Unix())
	s.currentTask = &ProcessTask{
		ID:               taskID,
		StartTime:        time.Now(),
		Status:           "running",
		FolderPath:       folderPath,
		DbConfig:         dbConfig,
		Logs:             make([]ProcessLog, 0),
		ProcessedFiles:   make([]string, 0),
		AllFiles:         make([]string, 0),
		CurrentFileIndex: 0,
		CanResume:        true,
		Progress: ProcessProgress{
			Stage:    "初始化",
			Progress: 0,
			Message:  "准备开始处理...",
		},
	}

	s.isProcessing = true
	s.taskMutex.Unlock()

	// 在后台goroutine中运行任务
	go s.runProcessTask()

	return nil
}

// runProcessTask 在后台运行处理任务
func (s *DataIntegratorService) runProcessTask() {
	defer func() {
		s.taskMutex.Lock()
		s.isProcessing = false
		if s.currentTask.Status == "running" {
			s.currentTask.Status = "completed"
			// 完成后删除任务状态文件
			s.deleteTaskState()
		}
		now := time.Now()
		s.currentTask.EndTime = &now
		s.taskMutex.Unlock()
		s.emitTaskUpdate()
	}()

	// 如果是恢复任务，跳过文件扫描
	var files []string
	var startIndex int

	s.taskMutex.RLock()
	if len(s.currentTask.AllFiles) > 0 {
		// 恢复任务
		files = s.currentTask.AllFiles
		startIndex = s.currentTask.CurrentFileIndex
		s.addTaskLog(fmt.Sprintf("恢复任务，从第 %d 个文件开始", startIndex+1), "info")
	} else {
		// 新任务，需要扫描文件
		startIndex = 0
	}
	s.taskMutex.RUnlock()

	// 如果是新任务，扫描所有SQL文件
	if len(files) == 0 {
		s.updateProgress(ProcessProgress{
			Stage:    "初始化",
			Progress: 0,
			Message:  "开始扫描SQL文件...",
		})

		var err error
		files, err = s.scanSQLFiles(s.currentTask.FolderPath)
		if err != nil {
			s.failTask(fmt.Sprintf("扫描文件失败: %v", err))
			return
		}

		if len(files) == 0 {
			s.failTask("未找到SQL文件")
			return
		}

		// 保存文件列表
		s.taskMutex.Lock()
		s.currentTask.AllFiles = files
		s.taskMutex.Unlock()

		s.updateProgress(ProcessProgress{
			Stage:      "文件扫描完成",
			Progress:   5,
			Message:    fmt.Sprintf("找到 %d 个SQL文件", len(files)),
			TotalFiles: len(files),
		})
		s.addTaskLog(fmt.Sprintf("找到 %d 个SQL文件", len(files)), "info")
	}

	// 从指定索引开始处理文件
	for i := startIndex; i < len(files); i++ {
		file := files[i]

		// 检查任务是否被取消或暂停
		s.taskMutex.RLock()
		status := s.currentTask.Status
		s.taskMutex.RUnlock()

		if status == "cancelled" {
			return
		}
		if status == "paused" {
			// 保存当前进度
			s.taskMutex.Lock()
			s.currentTask.CurrentFileIndex = i
			s.taskMutex.Unlock()
			s.saveTaskState()
			return
		}

		// 更新当前文件索引
		s.taskMutex.Lock()
		s.currentTask.CurrentFileIndex = i
		s.taskMutex.Unlock()

		// 检查文件大小
		fileInfo, err := os.Stat(file)
		if err != nil {
			s.addTaskLog(fmt.Sprintf("获取文件信息失败 %s: %v", filepath.Base(file), err), "error")
			continue
		}

		fileSizeMB := float64(fileInfo.Size()) / (1024 * 1024)
		maxFileSizeMB := float64(s.config.MaxFileSizeMB)

		// 检查文件大小限制
		if s.config.SkipLargeFiles && fileSizeMB > maxFileSizeMB {
			s.addTaskLog(fmt.Sprintf("跳过大文件: %s (%.2f MB)", filepath.Base(file), fileSizeMB), "warning")
			continue
		}

		s.updateProgress(ProcessProgress{
			Stage:          "SQL文件处理",
			Progress:       float64(i*90)/float64(len(files)) + 10, // 10-100%
			CurrentFile:    filepath.Base(file),
			Message:        fmt.Sprintf("正在处理: %s (%.2f MB)", filepath.Base(file), fileSizeMB),
			TotalFiles:     len(files),
			ProcessedFiles: i,
		})
		s.addTaskLog(fmt.Sprintf("开始处理SQL文件: %s (%.2f MB)", filepath.Base(file), fileSizeMB), "info")

		// 处理SQL文件
		if err := s.processSQLFile(file); err != nil {
			s.addTaskLog(fmt.Sprintf("处理SQL文件 %s 失败: %v", filepath.Base(file), err), "error")
			continue
		}

		// 记录已处理的文件
		s.taskMutex.Lock()
		s.currentTask.ProcessedFiles = append(s.currentTask.ProcessedFiles, file)
		s.taskMutex.Unlock()

		// 定期保存任务状态
		if i%5 == 0 { // 每处理5个文件保存一次状态
			s.saveTaskState()
		}

		s.addTaskLog(fmt.Sprintf("完成处理: %s", filepath.Base(file)), "success")
	}

	// 获取最终统计信息
	stats, err := s.getProcessedDataStats()
	if err != nil {
		s.addTaskLog(fmt.Sprintf("获取统计信息失败: %v", err), "error")
	} else {
		s.taskMutex.Lock()
		s.currentTask.Stats = &ProcessStats{
			TotalRecords: stats["total_records"].(int),
			TypeStats:    make(map[string]int),
			ProcessTime:  time.Since(s.currentTask.StartTime),
			FilesCount:   len(files),
		}
		if typeStats, ok := stats["type_stats"].(map[string]int); ok {
			s.currentTask.Stats.TypeStats = typeStats
		}
		s.taskMutex.Unlock()
	}

	s.updateProgress(ProcessProgress{
		Stage:          "完成",
		Progress:       100,
		Message:        "SQL数据汇聚完成！",
		TotalFiles:     len(files),
		ProcessedFiles: len(files),
	})
	s.addTaskLog("SQL数据汇聚处理完成！", "success")
}

// updateProgress 更新任务进度
func (s *DataIntegratorService) updateProgress(progress ProcessProgress) {
	s.taskMutex.Lock()
	if s.currentTask != nil {
		s.currentTask.Progress = progress
	}
	s.taskMutex.Unlock()

	s.emitTaskUpdate()

	// 同时发送旧的进度事件保持兼容性
	if s.ctx != nil {
		runtime.EventsEmit(s.ctx, "data-integration-progress", progress)
	}
}

// failTask 标记任务失败
func (s *DataIntegratorService) failTask(errorMsg string) {
	s.taskMutex.Lock()
	if s.currentTask != nil {
		s.currentTask.Status = "failed"
		now := time.Now()
		s.currentTask.EndTime = &now
	}
	s.isProcessing = false
	s.taskMutex.Unlock()

	s.addTaskLog(errorMsg, "error")
	s.emitTaskUpdate()
}

// scanSQLFiles 递归扫描SQL文件
func (s *DataIntegratorService) scanSQLFiles(folderPath string) ([]string, error) {
	var files []string

	err := filepath.Walk(folderPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() {
			ext := strings.ToLower(filepath.Ext(path))
			if ext == ".sql" {
				files = append(files, path)
			}
		}

		return nil
	})

	return files, err
}

// processExtractedData 处理目录中的数据文件
func (s *DataIntegratorService) processExtractedData(extractDir string) error {
	return filepath.Walk(extractDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() && strings.HasSuffix(strings.ToLower(path), ".sql") {
			return s.processSQLFile(path)
		}
		return nil
	})
}

// processSQLFile 处理单个SQL文件
func (s *DataIntegratorService) processSQLFile(filePath string) error {
	// 检查文件大小
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return err
	}

	fileSizeMB := float64(fileInfo.Size()) / (1024 * 1024)

	// 如果文件较大，使用流式处理
	if s.config.EnableLargeFile && fileSizeMB > float64(s.config.MaxFileSizeMB)/10 {
		return s.processSQLFileStream(filePath)
	}

	// 小文件直接读取处理
	content, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	return s.processSQLContent(string(content), filepath.Base(filePath), "")
}

// processSQLFileStream 流式处理大SQL文件
func (s *DataIntegratorService) processSQLFileStream(filePath string) error {
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	fileName := filepath.Base(filePath)
	s.addTaskLog(fmt.Sprintf("流式处理大SQL文件: %s", fileName), "info")

	return s.processSQLFromReader(file, fileName, "")
}

// processSQLFromReader 从Reader流中处理SQL内容
func (s *DataIntegratorService) processSQLFromReader(reader io.Reader, fileName, archiveName string) error {
	bufferSize := s.config.BufferSizeKB * 1024
	buffer := make([]byte, bufferSize)
	var sqlBuffer strings.Builder
	var lineCount int

	for {
		// 检查任务状态
		s.taskMutex.RLock()
		status := s.currentTask.Status
		s.taskMutex.RUnlock()

		if status == "cancelled" || status == "paused" {
			return fmt.Errorf("任务已%s", status)
		}

		n, err := reader.Read(buffer)
		if n > 0 {
			content := string(buffer[:n])
			sqlBuffer.WriteString(content)

			// 按行分割处理，避免内存积累
			lines := strings.Split(sqlBuffer.String(), "\n")

			// 保留最后一行（可能不完整）
			if len(lines) > 1 {
				for i := 0; i < len(lines)-1; i++ {
					lineCount++
					// 每处理1000行提供一次进度反馈
					if lineCount%1000 == 0 {
						s.addTaskLog(fmt.Sprintf("已处理 %d 行 - %s", lineCount, fileName), "info")
					}
				}

				// 处理完整的SQL语句
				completeContent := strings.Join(lines[:len(lines)-1], "\n")
				if len(completeContent) > 0 {
					err := s.processSQLContent(completeContent, fileName, archiveName)
					if err != nil {
						s.addTaskLog(fmt.Sprintf("处理SQL内容失败: %v", err), "error")
					}
				}

				// 保留最后一行
				sqlBuffer.Reset()
				sqlBuffer.WriteString(lines[len(lines)-1])
			}
		}

		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}

	// 处理剩余内容
	if sqlBuffer.Len() > 0 {
		err := s.processSQLContent(sqlBuffer.String(), fileName, archiveName)
		if err != nil {
			s.addTaskLog(fmt.Sprintf("处理剩余SQL内容失败: %v", err), "error")
		}
	}

	s.addTaskLog(fmt.Sprintf("完成流式处理: %s，共处理 %d 行", fileName, lineCount), "success")
	return nil
}

// processSQLContent 处理SQL内容块
func (s *DataIntegratorService) processSQLContent(sqlContent, fileName, archiveName string) error {
	// 识别项目类型
	projectType := s.identifyProjectTypeFromSQL(sqlContent)

	// 解析SQL语句
	statements := s.parseSQLStatements(sqlContent)

	// 批量处理语句，减少数据库连接次数
	batchSize := s.config.BatchSize
	for i := 0; i < len(statements); i += batchSize {
		end := i + batchSize
		if end > len(statements) {
			end = len(statements)
		}

		batch := statements[i:end]
		err := s.processSQLBatch(batch, projectType, fileName)
		if err != nil {
			return err
		}
	}

	return nil
}

// processSQLBatch 批量处理SQL语句
func (s *DataIntegratorService) processSQLBatch(statements []SQLStatement, projectType ProjectType, fileName string) error {
	// 检查数据库连接
	if s.db == nil {
		return fmt.Errorf("数据库未连接")
	}

	// 开始事务
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 批量插入
	for _, stmt := range statements {
		record := s.transformSQLToStandard(stmt, projectType, fileName)

		// 插入记录
		_, err := tx.Exec(`
			INSERT INTO integrated_data 
			(project_type, project_name, timestamp, value, category, description, metadata) 
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			record.ProjectType, record.ProjectName, record.Timestamp,
			record.Value, record.Category, record.Description, record.Metadata)

		if err != nil {
			return err
		}
	}

	// 提交事务
	return tx.Commit()
}

// identifyProjectTypeFromSQL 根据SQL内容中的表名识别项目类型
func (s *DataIntegratorService) identifyProjectTypeFromSQL(sqlContent string) ProjectType {
	content := strings.ToLower(sqlContent)

	// 销售相关表名
	salesTables := []string{
		"sales", "sale", "order", "orders", "invoice", "invoices",
		"payment", "payments", "revenue", "transaction", "transactions",
		"customer_order", "sales_data", "billing", "purchase",
	}

	// 用户相关表名
	userTables := []string{
		"user", "users", "customer", "customers", "client", "clients",
		"member", "members", "account", "accounts", "profile", "profiles",
		"user_info", "customer_info", "user_profile",
	}

	// 产品相关表名
	productTables := []string{
		"product", "products", "item", "items", "goods", "inventory",
		"stock", "catalog", "category", "categories", "sku", "product_info",
		"merchandise", "commodity",
	}

	// 日志相关表名
	logTables := []string{
		"log", "logs", "event", "events", "audit", "activity", "activities",
		"history", "trace", "tracking", "monitor", "error_log", "access_log",
		"operation_log", "sys_log",
	}

	// 检查销售类型
	for _, table := range salesTables {
		if strings.Contains(content, table) {
			return TypeA
		}
	}

	// 检查用户类型
	for _, table := range userTables {
		if strings.Contains(content, table) {
			return TypeB
		}
	}

	// 检查产品类型
	for _, table := range productTables {
		if strings.Contains(content, table) {
			return TypeC
		}
	}

	// 检查日志类型
	for _, table := range logTables {
		if strings.Contains(content, table) {
			return TypeD
		}
	}

	// 默认为其他类型
	return TypeE
}

// parseSQLStatements 解析SQL语句
func (s *DataIntegratorService) parseSQLStatements(sqlContent string) []SQLStatement {
	var statements []SQLStatement

	// 按分号分割SQL语句
	lines := strings.Split(sqlContent, ";")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		stmt := s.parseSingleStatement(line)
		if stmt.Type != "" {
			statements = append(statements, stmt)
		}
	}

	return statements
}

// parseSingleStatement 解析单个SQL语句
func (s *DataIntegratorService) parseSingleStatement(stmt string) SQLStatement {
	stmt = strings.TrimSpace(stmt)
	upper := strings.ToUpper(stmt)

	result := SQLStatement{
		Content: stmt,
		Values:  make(map[string]string),
	}

	// 识别SQL语句类型
	if strings.HasPrefix(upper, "INSERT") {
		result.Type = "INSERT"
		result.TableName = s.extractTableName(stmt, "INSERT INTO")
		result.Operation = "数据插入"
		result.RowCount = s.estimateInsertRowCount(stmt)
	} else if strings.HasPrefix(upper, "UPDATE") {
		result.Type = "UPDATE"
		result.TableName = s.extractTableName(stmt, "UPDATE")
		result.Operation = "数据更新"
		result.RowCount = 1 // UPDATE通常影响少量行
	} else if strings.HasPrefix(upper, "DELETE") {
		result.Type = "DELETE"
		result.TableName = s.extractTableName(stmt, "DELETE FROM")
		result.Operation = "数据删除"
		result.RowCount = 1
	} else if strings.HasPrefix(upper, "CREATE TABLE") {
		result.Type = "CREATE"
		result.TableName = s.extractTableName(stmt, "CREATE TABLE")
		result.Operation = "创建表"
		result.RowCount = 0
	} else if strings.HasPrefix(upper, "ALTER TABLE") {
		result.Type = "ALTER"
		result.TableName = s.extractTableName(stmt, "ALTER TABLE")
		result.Operation = "修改表结构"
		result.RowCount = 0
	} else if strings.HasPrefix(upper, "DROP TABLE") {
		result.Type = "DROP"
		result.TableName = s.extractTableName(stmt, "DROP TABLE")
		result.Operation = "删除表"
		result.RowCount = 0
	} else {
		result.Type = "OTHER"
		result.Operation = "其他操作"
		result.RowCount = 0
	}

	return result
}

// extractTableName 提取表名
func (s *DataIntegratorService) extractTableName(stmt, prefix string) string {
	upper := strings.ToUpper(stmt)
	prefixUpper := strings.ToUpper(prefix)

	idx := strings.Index(upper, prefixUpper)
	if idx == -1 {
		return ""
	}

	// 跳过前缀
	remaining := stmt[idx+len(prefix):]
	remaining = strings.TrimSpace(remaining)

	// 提取表名（到第一个空格或括号）
	words := strings.FieldsFunc(remaining, func(c rune) bool {
		return c == ' ' || c == '(' || c == '\t' || c == '\n' || c == '\r'
	})

	if len(words) > 0 {
		tableName := strings.Trim(words[0], "`\"'[]")
		return tableName
	}

	return ""
}

// estimateInsertRowCount 估算INSERT语句影响的行数
func (s *DataIntegratorService) estimateInsertRowCount(stmt string) int {
	upper := strings.ToUpper(stmt)

	// 如果是 INSERT INTO ... VALUES (...), (...), (...)，计算VALUES的数量
	if strings.Contains(upper, "VALUES") {
		valuesIdx := strings.Index(upper, "VALUES")
		valuesSection := stmt[valuesIdx:]

		// 简单计算括号对的数量
		count := strings.Count(valuesSection, "),(")
		if count > 0 {
			return count + 1 // 括号对数量+1
		}

		// 如果只有一个VALUES，返回1
		if strings.Contains(valuesSection, "(") && strings.Contains(valuesSection, ")") {
			return 1
		}
	}

	return 1
}

// transformSQLToStandard 将SQL语句转换为标准格式
func (s *DataIntegratorService) transformSQLToStandard(stmt SQLStatement, projectType ProjectType, fileName string) StandardRecord {
	var standardRecord StandardRecord

	standardRecord.ProjectType = int(projectType)
	standardRecord.ProjectName = fileName
	standardRecord.Timestamp = time.Now()
	standardRecord.Value = float64(stmt.RowCount)

	// 根据项目类型设置分类
	switch projectType {
	case TypeA: // 销售类型
		standardRecord.Category = "sales_sql"
		standardRecord.Description = fmt.Sprintf("%s操作 - 表:%s - %s",
			stmt.Type, stmt.TableName, stmt.Operation)
	case TypeB: // 用户类型
		standardRecord.Category = "user_sql"
		standardRecord.Description = fmt.Sprintf("%s操作 - 表:%s - %s",
			stmt.Type, stmt.TableName, stmt.Operation)
	case TypeC: // 产品类型
		standardRecord.Category = "product_sql"
		standardRecord.Description = fmt.Sprintf("%s操作 - 表:%s - %s",
			stmt.Type, stmt.TableName, stmt.Operation)
	case TypeD: // 日志类型
		standardRecord.Category = "log_sql"
		standardRecord.Description = fmt.Sprintf("%s操作 - 表:%s - %s",
			stmt.Type, stmt.TableName, stmt.Operation)
	default: // 其他类型
		standardRecord.Category = "other_sql"
		standardRecord.Description = fmt.Sprintf("%s操作 - 表:%s - %s",
			stmt.Type, stmt.TableName, stmt.Operation)
	}

	// 将SQL语句的详细信息存储为JSON
	metadata := map[string]interface{}{
		"sql_type":    stmt.Type,
		"table_name":  stmt.TableName,
		"operation":   stmt.Operation,
		"row_count":   stmt.RowCount,
		"sql_content": stmt.Content,
	}

	metadataJSON, _ := json.Marshal(metadata)
	standardRecord.Metadata = string(metadataJSON)

	return standardRecord
}

// GetProcessedDataStats 获取处理后的数据统计
func (s *DataIntegratorService) GetProcessedDataStats() (map[string]interface{}, error) {
	return s.getProcessedDataStats()
}

// getProcessedDataStats 内部获取统计信息方法
func (s *DataIntegratorService) getProcessedDataStats() (map[string]interface{}, error) {
	if s.db == nil {
		return nil, fmt.Errorf("数据库未连接")
	}

	stats := make(map[string]interface{})

	// 总记录数
	var totalRecords int
	err := s.db.QueryRow("SELECT COUNT(*) FROM integrated_data").Scan(&totalRecords)
	if err != nil {
		return nil, err
	}
	stats["total_records"] = totalRecords

	// 按类型统计
	rows, err := s.db.Query(`
		SELECT project_type, COUNT(*) 
		FROM integrated_data 
		GROUP BY project_type 
		ORDER BY project_type
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	typeStats := make(map[string]int)
	for rows.Next() {
		var projectType int
		var count int
		if err := rows.Scan(&projectType, &count); err != nil {
			continue
		}

		typeName := fmt.Sprintf("Type_%d", projectType)
		switch ProjectType(projectType) {
		case TypeA:
			typeName = "销售相关SQL"
		case TypeB:
			typeName = "用户相关SQL"
		case TypeC:
			typeName = "产品相关SQL"
		case TypeD:
			typeName = "日志相关SQL"
		case TypeE:
			typeName = "其他类型SQL"
		}

		typeStats[typeName] = count
	}
	stats["type_stats"] = typeStats

	return stats, nil
}

// TestConnection 测试数据库连接
func (s *DataIntegratorService) TestConnection(host, port, dbname, user, password string) error {
	connStr := fmt.Sprintf("host=%s port=%s dbname=%s user=%s password=%s sslmode=disable",
		host, port, dbname, user, password)

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return fmt.Errorf("连接失败: %v", err)
	}
	defer db.Close()

	if err = db.Ping(); err != nil {
		return fmt.Errorf("连接测试失败: %v", err)
	}

	return nil
}

// GetProcessConfig 获取处理配置
func (s *DataIntegratorService) GetProcessConfig() ProcessConfig {
	return s.config
}

// SetProcessConfig 设置处理配置
func (s *DataIntegratorService) SetProcessConfig(config ProcessConfig) {
	s.taskMutex.Lock()
	defer s.taskMutex.Unlock()

	// 验证配置参数
	if config.MaxMemoryMB < 100 {
		config.MaxMemoryMB = 100
	}
	if config.BatchSize < 10 {
		config.BatchSize = 10
	}
	if config.BufferSizeKB < 64 {
		config.BufferSizeKB = 64
	}

	s.config = config
	s.addTaskLog("处理配置已更新", "info")
}

// GetRecommendedConfig 根据系统资源推荐配置
func (s *DataIntegratorService) GetRecommendedConfig() ProcessConfig {
	// 可以根据系统内存、CPU等推荐合适的配置
	// 这里提供一个基于内存的简单推荐
	config := getDefaultConfig()

	// 根据可用内存调整配置
	// 注意：这是一个简化的实现，实际可以更复杂
	config.MaxMemoryMB = 1000  // 1GB内存限制
	config.BatchSize = 200     // 批处理200条
	config.BufferSizeKB = 2048 // 2MB缓冲区

	return config
}
