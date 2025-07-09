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
	"regexp"
	"strconv"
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

// SQL文件中的表结构信息
type TableInfo struct {
	Name      string `json:"name"`      // 表名
	FileName  string `json:"fileName"`  // 所在文件名
	FilePath  string `json:"filePath"`  // 完整文件路径
	HasData   bool   `json:"hasData"`   // 是否包含数据
	DataCount int    `json:"dataCount"` // 数据行数估计
}

// 表映射配置
type TableMapping struct {
	SourceTable string `json:"sourceTable"` // 源表名
	TargetTable string `json:"targetTable"` // 目标表名
	SourceFile  string `json:"sourceFile"`  // 源文件路径
	Selected    bool   `json:"selected"`    // 是否选中导入
}

// 导入配置
type ImportConfig struct {
	TargetDatabase string         `json:"targetDatabase"` // 目标数据库
	TableMappings  []TableMapping `json:"tableMappings"`  // 表映射
	OverwriteMode  string         `json:"overwriteMode"`  // 覆盖模式: skip, replace, append
}

// 数据库信息
type DatabaseInfo struct {
	Name  string `json:"name"`  // 数据库名称
	Owner string `json:"owner"` // 所有者
	Size  string `json:"size"`  // 大小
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
	if len(message) > 200 {
		message = message[:200]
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
		result.TableName = extractTableName(stmt, "INSERT INTO")
		result.Operation = "数据插入"
		result.RowCount = s.estimateInsertRowCount(stmt)
	} else if strings.HasPrefix(upper, "UPDATE") {
		result.Type = "UPDATE"
		result.TableName = extractTableName(stmt, "UPDATE")
		result.Operation = "数据更新"
		result.RowCount = 1 // UPDATE通常影响少量行
	} else if strings.HasPrefix(upper, "DELETE") {
		result.Type = "DELETE"
		result.TableName = extractTableName(stmt, "DELETE FROM")
		result.Operation = "数据删除"
		result.RowCount = 1
	} else if strings.HasPrefix(upper, "CREATE TABLE") {
		result.Type = "CREATE"
		result.TableName = extractTableName(stmt, "CREATE TABLE")
		result.Operation = "创建表"
		result.RowCount = 0
	} else if strings.HasPrefix(upper, "ALTER TABLE") {
		result.Type = "ALTER"
		result.TableName = extractTableName(stmt, "ALTER TABLE")
		result.Operation = "修改表结构"
		result.RowCount = 0
	} else if strings.HasPrefix(upper, "DROP TABLE") {
		result.Type = "DROP"
		result.TableName = extractTableName(stmt, "DROP TABLE")
		result.Operation = "删除表"
		result.RowCount = 0
	} else {
		result.Type = "OTHER"
		result.Operation = "其他操作"
		result.RowCount = 0
	}

	return result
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

// SelectDirectory 选择目录对话框
func (s *DataIntegratorService) SelectDirectory() (string, error) {
	if s.ctx == nil {
		return "", fmt.Errorf("context not bound")
	}

	// 使用Wails的运行时选择目录
	selectedPath, err := runtime.OpenDirectoryDialog(s.ctx, runtime.OpenDialogOptions{
		Title: "选择包含SQL文件的目录",
	})

	if err != nil {
		return "", fmt.Errorf("选择目录失败: %v", err)
	}

	if selectedPath == "" {
		return "", fmt.Errorf("未选择目录")
	}

	return selectedPath, nil
}

// AnalyzeSQLFiles 分析SQL文件中的表结构
func (s *DataIntegratorService) AnalyzeSQLFiles(folderPath string) ([]TableInfo, error) {
	files, err := s.scanSQLFiles(folderPath)
	if err != nil {
		return nil, fmt.Errorf("扫描SQL文件失败: %v", err)
	}

	var allTables []TableInfo

	for _, file := range files {
		fmt.Println(file)
		tables, err := s.parseTablesFromFile(file)
		if err != nil {
			log.Printf("解析文件 %s 失败: %v", file, err)
			continue
		}
		if len(tables) > 0 {
			fmt.Println(tables[0].Name)
		} else {
			fmt.Println("没有找到表结构")
		}
		allTables = append(allTables, tables...)
	}

	return allTables, nil
}

// parseTablesFromFile 从单个SQL文件中解析表结构
func (s *DataIntegratorService) parseTablesFromFile(filePath string) ([]TableInfo, error) {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	fileName := filepath.Base(filePath)
	sqlContent := string(content)
	// 预处理：清理开头的注释行
	sqlContent = cleanSQLComments(sqlContent)

	var tables []TableInfo

	// 分割SQL语句
	statements := strings.Split(sqlContent, ";")

	for _, stmt := range statements {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}

		// 解析CREATE TABLE语句
		if table := s.parseCreateTableStatement(stmt, fileName); table != nil {
			// 添加完整文件路径
			table.FilePath = filePath
			// 估算数据行数
			table.DataCount = estimateDataCount(sqlContent, table.Name)
			table.HasData = table.DataCount > 0
			tables = append(tables, *table)
		}
	}

	return tables, nil
}

// parseCreateTableStatement 解析CREATE TABLE语句
func (s *DataIntegratorService) parseCreateTableStatement(stmt, fileName string) *TableInfo {
	stmt = strings.TrimSpace(stmt)
	upper := strings.ToUpper(stmt)
	if !strings.HasPrefix(upper, "CREATE TABLE") {
		return nil
	}

	// 提取表名
	tableName := extractTableName(stmt, "CREATE TABLE")
	if tableName == "" {
		return nil
	}

	return &TableInfo{
		Name:     tableName,
		FileName: fileName,
	}
}

// estimateDataCount 估算表的数据行数
func estimateDataCount(sqlContent, tableName string) int {
	count := 0

	// 查找INSERT语句
	lines := strings.Split(sqlContent, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		lineUpper := strings.ToUpper(line)

		if strings.Contains(lineUpper, "INSERT INTO") && strings.Contains(lineUpper, strings.ToUpper(tableName)) {
			// 简单估算：每个INSERT语句假设插入1行，除非有多个VALUES
			if strings.Contains(lineUpper, "VALUES") {
				valuesCount := strings.Count(lineUpper, "),(")
				if valuesCount > 0 {
					count += valuesCount + 1
				} else {
					count += 1
				}
			}
		}
	}

	return count
}

// GetDatabaseList 获取数据库列表
func (s *DataIntegratorService) GetDatabaseList(host, port, user, password string) ([]DatabaseInfo, error) {
	// 连接到postgres数据库来查询数据库列表
	connStr := fmt.Sprintf("host=%s port=%s dbname=postgres user=%s password=%s sslmode=disable",
		host, port, user, password)

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("连接数据库失败: %v", err)
	}
	defer db.Close()

	if err = db.Ping(); err != nil {
		return nil, fmt.Errorf("数据库连接测试失败: %v", err)
	}

	query := `
		SELECT 
			datname,
			pg_catalog.pg_get_userbyid(datdba) as owner,
			pg_size_pretty(pg_database_size(datname)) as size
		FROM pg_database 
		WHERE datistemplate = false
		ORDER BY datname
	`

	rows, err := db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("查询数据库列表失败: %v", err)
	}
	defer rows.Close()

	var databases []DatabaseInfo
	for rows.Next() {
		var db DatabaseInfo
		if err := rows.Scan(&db.Name, &db.Owner, &db.Size); err != nil {
			continue
		}
		databases = append(databases, db)
	}

	return databases, nil
}

// CreateTableMappings 根据分析结果创建表映射配置
func (s *DataIntegratorService) CreateTableMappings(tables []TableInfo) []TableMapping {
	var mappings []TableMapping

	for _, table := range tables {
		mapping := TableMapping{
			SourceTable: table.Name,
			TargetTable: table.Name, // 默认使用相同表名
			SourceFile:  table.FilePath,
			Selected:    false, // 默认不选中
		}
		mappings = append(mappings, mapping)
	}

	return mappings
}

// ImportTablesToDatabase 将表导入到指定数据库
func (s *DataIntegratorService) ImportTablesToDatabase(folderPath string, config ImportConfig, dbConfig DatabaseConfig) error {
	s.taskMutex.Lock()

	// 检查是否已有任务在运行
	if s.isProcessing {
		s.taskMutex.Unlock()
		return fmt.Errorf("已有任务正在运行，请等待完成或取消当前任务")
	}

	// 创建新任务
	taskID := fmt.Sprintf("import_%d", time.Now().Unix())
	s.currentTask = &ProcessTask{
		ID:         taskID,
		StartTime:  time.Now(),
		Status:     "running",
		FolderPath: folderPath,
		DbConfig:   dbConfig,
		Logs:       make([]ProcessLog, 0),
		CanResume:  false, // 导入任务不支持恢复
		Progress: ProcessProgress{
			Stage:    "初始化",
			Progress: 0,
			Message:  "准备开始导入...",
		},
	}

	s.isProcessing = true
	s.taskMutex.Unlock()
	fmt.Println(config)
	// 在后台goroutine中运行导入任务
	go s.runImportTask(folderPath, config, dbConfig)

	return nil
}

// runImportTask 运行导入任务
func (s *DataIntegratorService) runImportTask(folderPath string, config ImportConfig, dbConfig DatabaseConfig) {
	defer func() {
		s.taskMutex.Lock()
		s.isProcessing = false
		if s.currentTask.Status == "running" {
			s.currentTask.Status = "completed"
		}
		now := time.Now()
		s.currentTask.EndTime = &now
		s.taskMutex.Unlock()
		s.emitTaskUpdate()
	}()

	// 连接目标数据库
	connStr := fmt.Sprintf("host=%s port=%s dbname=%s user=%s password=%s sslmode=disable",
		dbConfig.Host, dbConfig.Port, config.TargetDatabase, dbConfig.User, dbConfig.Password)

	targetDB, err := sql.Open("postgres", connStr)
	if err != nil {
		s.failTask(fmt.Sprintf("连接目标数据库失败: %v", err))
		return
	}
	defer targetDB.Close()

	if err = targetDB.Ping(); err != nil {
		s.failTask(fmt.Sprintf("目标数据库连接测试失败: %v", err))
		return
	}

	s.addTaskLog(fmt.Sprintf("已连接到目标数据库: %s", config.TargetDatabase), "info")

	// 获取选中的表映射
	selectedMappings := make([]TableMapping, 0)
	for _, mapping := range config.TableMappings {
		if mapping.Selected {
			selectedMappings = append(selectedMappings, mapping)
		}
	}

	if len(selectedMappings) == 0 {
		s.failTask("没有选择要导入的表")
		return
	}

	s.updateProgress(ProcessProgress{
		Stage:      "表导入",
		Progress:   10,
		Message:    fmt.Sprintf("开始导入 %d 个表", len(selectedMappings)),
		TotalFiles: len(selectedMappings),
	})

	// 逐个处理表
	for i, mapping := range selectedMappings {
		s.taskMutex.RLock()
		status := s.currentTask.Status
		s.taskMutex.RUnlock()

		if status == "cancelled" {
			return
		}

		s.updateProgress(ProcessProgress{
			Stage:          "表导入",
			Progress:       float64(i*80)/float64(len(selectedMappings)) + 10,
			CurrentFile:    mapping.SourceTable,
			Message:        fmt.Sprintf("正在导入表: %s -> %s", mapping.SourceTable, mapping.TargetTable),
			TotalFiles:     len(selectedMappings),
			ProcessedFiles: i,
		})

		err := s.importSingleTable(folderPath, mapping, targetDB, config.OverwriteMode)
		if err != nil {
			s.addTaskLog(fmt.Sprintf("导入表 %s 失败: %v", mapping.SourceTable, err), "error")
			continue
		}

		s.addTaskLog(fmt.Sprintf("成功导入表: %s -> %s", mapping.SourceTable, mapping.TargetTable), "success")
	}

	s.updateProgress(ProcessProgress{
		Stage:          "完成",
		Progress:       100,
		Message:        "表导入完成！",
		TotalFiles:     len(selectedMappings),
		ProcessedFiles: len(selectedMappings),
	})
	s.addTaskLog("表导入处理完成！", "success")
}

// importSingleTable 导入单个表（只处理指定文件中的特定表）
func (s *DataIntegratorService) importSingleTable(folderPath string, mapping TableMapping, targetDB *sql.DB, overwriteMode string) error {
	var content []byte
	var err error
	var sourceFileName string

	// 检查是否指定了源文件（新版本）
	if mapping.SourceFile != "" {
		// 只读取指定的文件
		content, err = os.ReadFile(folderPath + "/" + mapping.SourceFile)
		if err != nil {
			return fmt.Errorf("读取文件 %s 失败: %v", mapping.SourceFile, err)
		}
		sourceFileName = filepath.Base(mapping.SourceFile)
		s.addTaskLog(fmt.Sprintf("处理指定文件: %s 中的表: %s", sourceFileName, mapping.SourceTable), "info")
	} else {
		return fmt.Errorf("缺少来源文件选中")
	}

	var createTableSQL string
	var createTableMysqlSQL string
	var insertStatements []string
	var foundTable bool

	sqlContent := string(content)
	// 更智能的SQL语句分割，处理多行CREATE TABLE语句
	statements := splitSQLStatements(sqlContent)

	for _, stmt := range statements {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}

		// 查找CREATE TABLE语句
		if isCreateTableStatement(stmt) {
			// 记录原始SQL
			s.addTaskLog(fmt.Sprintf("找到表 %s 的CREATE TABLE语句，长度: %d 字符", mapping.SourceTable, len(stmt)), "info")
			// 替换表名并转换MySQL语法为PostgreSQL
			stmt = strings.ReplaceAll(stmt, "CREATE TABLE `"+mapping.SourceTable, "CREATE TABLE `"+mapping.TargetTable)
			pg, idx := convertCreateTable(stmt)
			fmt.Println(pg + ";")
			createTableSQL = pg + ";"
			createTableMysqlSQL = stmt
			for _, ix := range idx {
				createTableSQL = ix + ";"
			}
			s.addTaskLog(fmt.Sprintf("转换后的CREATE TABLE SQL: %s", createTableSQL), "info")
			foundTable = true

		}

		// 处理INSERT语句 - 需要先找到对应的CREATE TABLE语句
		if isInsertStatement(stmt) && foundTable {
			stmt = strings.ReplaceAll(stmt, "INSERT INTO `"+mapping.SourceTable, "INSERT INTO `"+mapping.TargetTable)
			convertedInsert := convertInsertStatementWithSchema(stmt, createTableMysqlSQL)
			insertStatements = append(insertStatements, convertedInsert)
		}
	}

	if !foundTable {
		return fmt.Errorf("未找到表 %s 的定义", mapping.SourceTable)
	}

	// 根据覆盖模式处理
	switch overwriteMode {
	case "replace":
		// 删除已存在的表
		_, err = targetDB.Exec(fmt.Sprintf("DROP TABLE IF EXISTS \"%s\" CASCADE", mapping.TargetTable))
		if err != nil {
			return fmt.Errorf("删除已存在表失败: %v", err)
		}
	case "skip":
		// 检查表是否存在，如果存在则跳过
		var exists bool
		err = targetDB.QueryRow("SELECT EXISTS (SELECT FROM information_schema.tables WHERE table_name = $1)",
			mapping.TargetTable).Scan(&exists)
		if err == nil && exists {
			return nil // 跳过已存在的表
		}
	}

	// 开始事务
	tx, err := targetDB.Begin()
	if err != nil {
		return fmt.Errorf("开始事务失败: %v", err)
	}
	defer tx.Rollback()

	// 1. 首先创建表
	s.addTaskLog(fmt.Sprintf("创建表: %s", mapping.TargetTable), "info")
	s.addTaskLog(fmt.Sprintf("转换后的CREATE TABLE SQL: %s", createTableSQL), "info")
	fmt.Println(createTableSQL)
	_, err = tx.Exec(createTableSQL)
	if err != nil {
		return fmt.Errorf("创建表失败: %v\nSQL: %s", err, createTableSQL)
	}

	// 2. 批量插入数据
	if len(insertStatements) > 0 {
		s.addTaskLog(fmt.Sprintf("插入 %d 条SQL语句到表: %s", len(insertStatements), mapping.TargetTable), "info")

		batchSize := 50 // 每批处理50条INSERT语句
		for i := 0; i < len(insertStatements); i += batchSize {
			end := i + batchSize
			if end > len(insertStatements) {
				end = len(insertStatements)
			}

			// 执行当前批次的INSERT语句
			for j := i; j < end; j++ {
				_, err = tx.Exec(insertStatements[j])
				if err != nil {
					return fmt.Errorf("执行INSERT语句失败 (第%d条): %v\nSQL: %s", j+1, err, insertStatements[j])
				}
			}

			// 更新进度
			progress := float64(end) / float64(len(insertStatements)) * 100
			s.addTaskLog(fmt.Sprintf("表 %s 数据插入进度: %.1f%% (%d/%d)",
				mapping.TargetTable, progress, end, len(insertStatements)), "info")
		}
	}

	// 提交事务
	err = tx.Commit()
	if err != nil {
		return fmt.Errorf("提交事务失败: %v", err)
	}

	s.addTaskLog(fmt.Sprintf("成功导入表 %s，包含 %d 条INSERT语句", mapping.TargetTable, len(insertStatements)), "success")
	return nil
}

func isInsertStatement(statement string) bool {
	insertRegex := regexp.MustCompile(`(?i)^INSERT\s+(IGNORE\s+)?INTO\s+`)
	return insertRegex.MatchString(strings.TrimSpace(statement))
}

// 根据CREATE TABLE schema精确转换INSERT语句
func convertInsertStatementWithSchema(insertSQL, createTableSQL string) string {
	result := insertSQL

	// 1. 移除 INSERT IGNORE，PostgreSQL 不支持
	result = regexp.MustCompile(`(?i)INSERT\s+IGNORE\s+INTO`).ReplaceAllString(result, "INSERT INTO")

	// 2. 替换反引号为双引号（更智能的处理）
	result = convertQuotesInInsert(result)

	// 3. 处理 ON DUPLICATE KEY UPDATE（PostgreSQL 使用 ON CONFLICT）
	if strings.Contains(strings.ToUpper(result), "ON DUPLICATE KEY UPDATE") {
		// 简化处理：移除这部分，因为PostgreSQL语法不同，需要具体分析
		parts := regexp.MustCompile(`(?i)\s+ON\s+DUPLICATE\s+KEY\s+UPDATE.*$`).Split(result, 2)
		if len(parts) > 0 {
			result = strings.TrimSpace(parts[0])
		}
	}

	// 4. 转换值中的一些MySQL特定格式（精确的布尔值转换）
	result = convertInsertValuesWithSchema(result, createTableSQL)

	// 5. 确保语句以分号结尾
	if !strings.HasSuffix(strings.TrimSpace(result), ";") {
		result = strings.TrimSpace(result) + ";"
	}
	return result
}

// 根据CREATE TABLE schema精确转换INSERT语句中的值
func convertInsertValuesWithSchema(insertSQL, createTableSQL string) string {
	result := insertSQL

	// 转换一些MySQL特定的值格式
	// MySQL的 0000-00-00 日期转换为 NULL
	result = strings.ReplaceAll(result, "'0000-00-00'", "NULL")
	result = strings.ReplaceAll(result, "'0000-00-00 00:00:00'", "NULL")

	// MySQL的 \N 表示 NULL
	result = strings.ReplaceAll(result, "\\N", "NULL")

	// 精确转换BOOLEAN值 - 只转换schema中定义为布尔类型的字段
	result = convertBooleanValuesWithSchema(result, createTableSQL)

	// 处理一些转义字符
	result = strings.ReplaceAll(result, "\\'", "''")  // MySQL 单引号转义转为 PostgreSQL 格式
	result = strings.ReplaceAll(result, "\\\"", "\"") // 双引号转义

	return result
}

// 根据CREATE TABLE schema精确转换布尔值
func convertBooleanValuesWithSchema(insertSQL, createTableSQL string) string {
	// 1. 解析CREATE TABLE，获取列信息
	columns := parseColumns(createTableSQL)

	// 2. 找出所有布尔类型的字段位置
	booleanColumnPositions := []int{}
	for i, col := range columns {
		// 识别布尔类型：TINYINT(1), BOOLEAN, BOOL
		if isBooleanType(col.Type, col.Length) {
			booleanColumnPositions = append(booleanColumnPositions, i)
		}
	}

	if len(booleanColumnPositions) == 0 {
		return insertSQL
	}

	// 3. 转换INSERT语句中对应位置的值
	return convertBooleanValuesByPosition(insertSQL, booleanColumnPositions)
}

// 判断是否为布尔类型
func isBooleanType(colType string, length int) bool {
	upperType := strings.ToUpper(colType)
	return (upperType == "TINYINT" && length == 1) ||
		upperType == "BOOLEAN" ||
		upperType == "BOOL"
}

// 根据位置转换布尔值
func convertBooleanValuesByPosition(insertSQL string, booleanPositions []int) string {
	// 使用正则表达式找到VALUES部分
	valuesRegex := regexp.MustCompile(`(?i)VALUES\s*(.*)`)
	matches := valuesRegex.FindStringSubmatch(insertSQL)
	if len(matches) < 2 {
		return insertSQL
	}

	valuesSection := matches[1]

	// 解析每一行VALUES
	rows := parseValueRows(valuesSection)
	var convertedRows []string

	for _, row := range rows {
		convertedRow := convertRowBooleanValues(row, booleanPositions)
		convertedRows = append(convertedRows, convertedRow)
	}

	// 重新组装SQL
	beforeValues := valuesRegex.ReplaceAllString(insertSQL, "")
	beforeValues = strings.TrimSpace(beforeValues)
	if !strings.HasSuffix(beforeValues, "VALUES") {
		beforeValues += " VALUES"
	}

	return beforeValues + "\n" + strings.Join(convertedRows, ",\n")
}

// 解析VALUES行
func parseValueRows(valuesSection string) []string {
	var rows []string
	var currentRow strings.Builder
	var parenLevel int
	var inQuotes bool
	var quoteChar rune

	for _, char := range valuesSection {
		switch char {
		case '\'', '"':
			if !inQuotes {
				inQuotes = true
				quoteChar = char
			} else if char == quoteChar {
				inQuotes = false
			}
			currentRow.WriteRune(char)
		case '(':
			if !inQuotes {
				parenLevel++
			}
			currentRow.WriteRune(char)
		case ')':
			if !inQuotes {
				parenLevel--
				currentRow.WriteRune(char)
				if parenLevel == 0 {
					// 一行结束
					row := strings.TrimSpace(currentRow.String())
					if row != "" {
						rows = append(rows, row)
					}
					currentRow.Reset()
				}
			} else {
				currentRow.WriteRune(char)
			}
		case ',':
			if !inQuotes && parenLevel == 0 {
				// 跳过行之间的逗号
			} else {
				currentRow.WriteRune(char)
			}
		default:
			currentRow.WriteRune(char)
		}
	}

	return rows
}

// 转换单行的布尔值
func convertRowBooleanValues(row string, booleanPositions []int) string {
	// 移除括号
	row = strings.TrimSpace(row)
	if strings.HasPrefix(row, "(") && strings.HasSuffix(row, ")") {
		row = row[1 : len(row)-1]
	}

	// 解析值
	values := parseRowValues(row)

	// 转换指定位置的布尔值
	for _, pos := range booleanPositions {
		if pos < len(values) {
			if values[pos] == "0" {
				values[pos] = "FALSE"
				// fmt.Printf("DEBUG: 位置 %d: 0 -> FALSE\n", pos)
			} else if values[pos] == "1" {
				values[pos] = "TRUE"
				// fmt.Printf("DEBUG: 位置 %d: 1 -> TRUE\n", pos)
			}
		}
	}

	return "(" + strings.Join(values, ",") + ")"
}

// 解析行中的值
func parseRowValues(row string) []string {
	var values []string
	var current strings.Builder
	var inQuotes bool
	var quoteChar rune

	for _, char := range row {
		switch char {
		case '\'', '"':
			if !inQuotes {
				inQuotes = true
				quoteChar = char
			} else if char == quoteChar {
				inQuotes = false
			}
			current.WriteRune(char)
		case ',':
			if !inQuotes {
				values = append(values, strings.TrimSpace(current.String()))
				current.Reset()
			} else {
				current.WriteRune(char)
			}
		default:
			current.WriteRune(char)
		}
	}

	// 添加最后一个值
	if current.Len() > 0 {
		values = append(values, strings.TrimSpace(current.String()))
	}

	return values
}

// convertQuotesInInsert 智能转换INSERT语句中的引号
func convertQuotesInInsert(insertSQL string) string {
	result := insertSQL
	var inStringLiteral bool
	var stringChar rune
	var buffer strings.Builder

	for _, char := range result {
		switch char {
		case '\'', '"':
			// 在字符串字面量内，保持原样
			if inStringLiteral && char == stringChar {
				inStringLiteral = false
			} else if !inStringLiteral {
				inStringLiteral = true
				stringChar = char
			}
			buffer.WriteRune(char)
		case '`':
			// 反引号只在非字符串字面量时转换为双引号
			if !inStringLiteral {
				buffer.WriteRune('"')
			} else {
				buffer.WriteRune(char)
			}
		default:
			buffer.WriteRune(char)
		}
	}

	return buffer.String()
}

// cleanSQLComments 清理SQL内容开头的注释行
func cleanSQLComments(sqlContent string) string {
	lines := strings.Split(sqlContent, "\n")
	var cleanLines []string
	foundSQL := false

	for _, line := range lines {
		line = strings.TrimSpace(line)
		// 跳过空行和注释行，直到找到第一个SQL语句
		if line == "" || strings.HasPrefix(line, "--") {
			if foundSQL {
				// 如果已经找到SQL语句，保留后续的注释（可能是表内注释）
				cleanLines = append(cleanLines, line)
			}
			// 否则跳过开头的注释
			continue
		} else {
			foundSQL = true
			cleanLines = append(cleanLines, line)
		}
	}

	return strings.Join(cleanLines, "\n")
}

func splitSQLStatements(sqlContent string) []string {
	// 预处理：清理开头的注释行
	sqlContent = cleanSQLComments(sqlContent)

	var statements []string
	var currentStatement strings.Builder
	var inQuotes bool
	var quoteChar rune
	var parenLevel int

	// 简单分割方法：基于分号和括号平衡
	parts := strings.Split(sqlContent, ";")

	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		if i < len(parts)-1 {
			part += ";"
		}

		currentStatement.WriteString(part)

		// 检查括号平衡
		parenLevel = 0
		inQuotes = false

		for _, char := range currentStatement.String() {
			switch char {
			case '\'', '"', '`':
				if !inQuotes {
					inQuotes = true
					quoteChar = char
				} else if char == quoteChar {
					inQuotes = false
				}
			case '(':
				if !inQuotes {
					parenLevel++
				}
			case ')':
				if !inQuotes {
					parenLevel--
				}
			}
		}

		if (parenLevel == 0 && !inQuotes) || isSingleLineStatement(currentStatement.String()) {
			stmt := strings.TrimSpace(currentStatement.String())
			if stmt != "" {
				statements = append(statements, stmt)
			}
			currentStatement.Reset()
		} else {
			if i < len(parts)-1 {
				currentStatement.WriteString("\n")
			}
		}
	}

	if currentStatement.Len() > 0 {
		stmt := strings.TrimSpace(currentStatement.String())
		if stmt != "" {
			statements = append(statements, stmt)
		}
	}

	return statements
}

func isSingleLineStatement(stmt string) bool {
	stmtUpper := strings.ToUpper(strings.TrimSpace(stmt))
	return strings.HasPrefix(stmtUpper, "INSERT INTO") ||
		strings.HasPrefix(stmtUpper, "UPDATE ") ||
		strings.HasPrefix(stmtUpper, "DELETE FROM") ||
		strings.HasPrefix(stmtUpper, "DROP TABLE")
}

func isCreateTableStatement(statement string) bool {
	createTableRegex := regexp.MustCompile(`(?i)^CREATE\s+TABLE\s+`)
	return createTableRegex.MatchString(strings.TrimSpace(statement))
}

// ----------- MySQL → PG 转换核心 ----------------

func convertCreateTable(createSQL string) (string, []string) {
	var sb strings.Builder

	// 提取表名
	tableName := extractTableName(createSQL, "CREATE TABLE")
	if tableName == "" {
		return "", nil
	}

	tbl := quote(tableName)
	sb.WriteString("CREATE TABLE " + tbl + " (\n")

	// 解析列定义
	columns := parseColumns(createSQL)

	// 解析索引
	indexes := parseIndexes(createSQL, tableName)
	var idxDDLs []string

	// 生成所有要输出的项目
	var items []string

	// 添加列定义
	for _, col := range columns {
		var colDef strings.Builder
		colDef.WriteString("    " + quote(col.Name) + " ")
		colDef.WriteString(mapType(col))

		if col.NotNull {
			colDef.WriteString(" NOT NULL")
		}

		if col.Default != "" {
			colDef.WriteString(" DEFAULT " + col.Default)
		}

		items = append(items, colDef.String())
	}

	// 添加约束定义
	for _, idx := range indexes {
		if idx.IsSeparate {
			idxDDLs = append(idxDDLs, idx.SQL)
		} else {
			items = append(items, "    "+idx.Definition)
		}
	}

	// 连接所有项目，正确处理逗号
	for i, item := range items {
		sb.WriteString(item)
		if i < len(items)-1 {
			sb.WriteString(",")
		}
		sb.WriteString("\n")
	}

	sb.WriteString(")")

	return sb.String(), idxDDLs
}

type ColumnInfo struct {
	Name          string
	Type          string
	Length        int
	Scale         int
	NotNull       bool
	Default       string
	AutoIncrement bool
}

type IndexInfo struct {
	Name       string
	Type       string
	Columns    []string
	Definition string
	SQL        string
	IsSeparate bool
}

// ----------- 解析函数 ----------------

// extractTableName 提取表名
func extractTableName(stmt, prefix string) string {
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
func parseColumns(createSQL string) []ColumnInfo {
	var columns []ColumnInfo

	// 找到列定义部分
	openParen := strings.Index(createSQL, "(")
	closeParen := strings.LastIndex(createSQL, ")")

	if openParen == -1 || closeParen == -1 || openParen >= closeParen {
		return columns
	}

	columnsPart := createSQL[openParen+1 : closeParen]

	// 智能分割列定义，考虑括号内的逗号
	lines := smartSplitColumns(columnsPart)

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || isConstraintLine(line) {
			continue
		}

		col := parseColumnDefinition(line)
		if col != nil {
			columns = append(columns, *col)
		}
	}

	return columns
}

// 智能分割列定义，避免在括号内分割
func smartSplitColumns(columnsPart string) []string {
	var parts []string
	var current strings.Builder
	var parenLevel int
	var inQuotes bool
	var quoteChar rune

	for _, char := range columnsPart {
		switch char {
		case '\'', '"', '`':
			if !inQuotes {
				inQuotes = true
				quoteChar = char
			} else if char == quoteChar {
				inQuotes = false
			}
			current.WriteRune(char)
		case '(':
			if !inQuotes {
				parenLevel++
			}
			current.WriteRune(char)
		case ')':
			if !inQuotes {
				parenLevel--
			}
			current.WriteRune(char)
		case ',':
			if !inQuotes && parenLevel == 0 {
				// 这是一个真正的分隔符
				part := strings.TrimSpace(current.String())
				if part != "" {
					parts = append(parts, part)
				}
				current.Reset()
			} else {
				current.WriteRune(char)
			}
		default:
			current.WriteRune(char)
		}
	}

	// 添加最后一部分
	part := strings.TrimSpace(current.String())
	if part != "" {
		parts = append(parts, part)
	}

	return parts
}

func isConstraintLine(line string) bool {
	lineUpper := strings.ToUpper(strings.TrimSpace(line))
	lineTrimmed := strings.TrimSpace(line)

	// 空行或只有括号的行
	if lineTrimmed == "" || lineTrimmed == ")" || lineTrimmed == "(" {
		return true
	}

	// 约束和索引定义
	if strings.HasPrefix(lineUpper, "PRIMARY KEY") ||
		strings.HasPrefix(lineUpper, "FOREIGN KEY") ||
		strings.HasPrefix(lineUpper, "CONSTRAINT") ||
		strings.HasPrefix(lineUpper, "INDEX") ||
		strings.HasPrefix(lineUpper, "KEY ") ||
		strings.HasPrefix(lineUpper, "UNIQUE KEY") ||
		strings.HasPrefix(lineUpper, "UNIQUE ") {
		return true
	}

	// MySQL的KEY定义，如：KEY `username` (`username`) USING BTREE
	if regexp.MustCompile(`(?i)^KEY\s+`).MatchString(lineUpper) {
		return true
	}

	// 识别无效的列定义（包含USING等关键字）
	if strings.Contains(lineUpper, " USING ") {
		return true
	}

	// 检查是否是合法的列定义格式：以字母/数字/下划线开头
	if !regexp.MustCompile(`^\s*[\w` + "`" + `]`).MatchString(lineTrimmed) {
		return true
	}

	// 如果行中没有数据类型关键字，可能是约束
	hasDataType := regexp.MustCompile(`(?i)\b(VARCHAR|CHAR|TEXT|LONGTEXT|MEDIUMTEXT|TINYTEXT|INT|INTEGER|BIGINT|SMALLINT|TINYINT|DECIMAL|NUMERIC|FLOAT|DOUBLE|BOOLEAN|BOOL|DATE|DATETIME|TIMESTAMP|TIME|YEAR|BLOB|LONGBLOB|MEDIUMBLOB|TINYBLOB|ENUM|SET|JSON)\b`).MatchString(lineUpper)
	if !hasDataType {
		return true
	}

	return false
}

func parseColumnDefinition(line string) *ColumnInfo {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}

	// 移除反引号
	line = strings.ReplaceAll(line, "`", "")

	// 更智能的解析：先找到列名和类型
	nameTypeMatch := regexp.MustCompile(`^(\w+)\s+(\w+(?:\([^)]+\))?)`).FindStringSubmatch(line)
	if len(nameTypeMatch) < 3 {
		return nil
	}

	col := &ColumnInfo{
		Name: nameTypeMatch[1],
		Type: nameTypeMatch[2],
	}

	lineUpper := strings.ToUpper(line)

	// 解析类型长度和精度
	if strings.Contains(col.Type, "(") {
		typeMatch := regexp.MustCompile(`(\w+)\((\d+)(?:,\s*(\d+))?\)`).FindStringSubmatch(col.Type)
		if len(typeMatch) > 2 {
			col.Type = typeMatch[1]
			if length, err := strconv.Atoi(typeMatch[2]); err == nil {
				col.Length = length
			}
			if len(typeMatch) > 3 && typeMatch[3] != "" {
				if scale, err := strconv.Atoi(typeMatch[3]); err == nil {
					col.Scale = scale
				}
			}
		}
	}

	// 检查约束
	if strings.Contains(lineUpper, "NOT NULL") {
		col.NotNull = true
	}

	if strings.Contains(lineUpper, "AUTO_INCREMENT") {
		col.AutoIncrement = true
	}

	// 更准确的默认值提取
	defaultMatch := regexp.MustCompile(`(?i)DEFAULT\s+('(?:[^'\\]|\\.)*'|"(?:[^"\\]|\\.)*"|\S+)`).FindStringSubmatch(line)
	if len(defaultMatch) > 1 {
		col.Default = defaultMatch[1]
		// 清理一些常见的后续关键字
		col.Default = regexp.MustCompile(`(?i)\s+(COMMENT|ON\s+UPDATE|,).*$`).ReplaceAllString(col.Default, "")
	}

	return col
}

func parseIndexes(createSQL, tableName string) []IndexInfo {
	var indexes []IndexInfo

	openParen := strings.Index(createSQL, "(")
	closeParen := strings.LastIndex(createSQL, ")")

	if openParen == -1 || closeParen == -1 {
		return indexes
	}

	columnsPart := createSQL[openParen+1 : closeParen]

	// 使用智能分割避免在括号内分割
	lines := smartSplitColumns(columnsPart)

	for _, line := range lines {
		line = strings.TrimSpace(line)
		lineUpper := strings.ToUpper(line)

		// 移除反引号以便匹配
		lineClean := strings.ReplaceAll(line, "`", "")

		if strings.HasPrefix(lineUpper, "PRIMARY KEY") {
			// 解析主键
			colsMatch := regexp.MustCompile(`(?i)PRIMARY\s+KEY\s*\(([^)]+)\)`).FindStringSubmatch(lineClean)
			if len(colsMatch) > 1 {
				cols := parseColumnList(colsMatch[1])
				indexes = append(indexes, IndexInfo{
					Name:       "PRIMARY",
					Type:       "PRIMARY",
					Columns:    cols,
					Definition: "PRIMARY KEY (" + strings.Join(quoteColumns(cols), ", ") + ")",
				})
			}
		} else if strings.HasPrefix(lineUpper, "UNIQUE KEY") || strings.HasPrefix(lineUpper, "UNIQUE") {
			// 解析唯一索引
			var colsMatch []string
			if strings.HasPrefix(lineUpper, "UNIQUE KEY") {
				colsMatch = regexp.MustCompile(`(?i)UNIQUE\s+KEY\s+(\w+)\s*\(([^)]+)\)`).FindStringSubmatch(lineClean)
			} else {
				colsMatch = regexp.MustCompile(`(?i)UNIQUE\s+(\w+)\s*\(([^)]+)\)`).FindStringSubmatch(lineClean)
			}

			if len(colsMatch) > 2 {
				indexName := colsMatch[1]
				cols := parseColumnList(colsMatch[2])
				// 在约束名前加上表名前缀，确保在PostgreSQL中全局唯一
				uniqueConstraintName := tableName + "_" + indexName
				indexes = append(indexes, IndexInfo{
					Name:       indexName,
					Type:       "UNIQUE",
					Columns:    cols,
					Definition: "CONSTRAINT " + quote(uniqueConstraintName) + " UNIQUE (" + strings.Join(quoteColumns(cols), ", ") + ")",
				})
			}
		}
	}

	return indexes
}

func parseColumnList(columnStr string) []string {
	var columns []string
	parts := strings.Split(columnStr, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		part = strings.Trim(part, "`\"'")
		if part != "" {
			columns = append(columns, part)
		}
	}
	return columns
}

func quoteColumns(columns []string) []string {
	var quoted []string
	for _, col := range columns {
		quoted = append(quoted, quote(col))
	}
	return quoted
}

// ----------- 类型映射 ----------------

func mapType(col ColumnInfo) string {
	typ := strings.ToUpper(col.Type)

	// 检查AUTO_INCREMENT
	if col.AutoIncrement {
		if typ == "BIGINT" {
			return "BIGSERIAL"
		}
		return "SERIAL"
	}

	switch typ {
	case "TINYINT":
		if col.Length == 1 {
			return "BOOLEAN"
		}
		return "SMALLINT"
	case "SMALLINT":
		return "SMALLINT"
	case "INT", "INTEGER", "MEDIUMINT":
		return "INTEGER"
	case "BIGINT":
		return "BIGINT"
	case "DOUBLE":
		return "DOUBLE PRECISION"
	case "FLOAT":
		return "REAL"
	case "DECIMAL", "NUMERIC":
		if col.Scale > 0 && col.Length > 0 {
			return fmt.Sprintf("DECIMAL(%d,%d)", col.Length, col.Scale)
		}
		if col.Length > 0 {
			return fmt.Sprintf("DECIMAL(%d)", col.Length)
		}
		return "DECIMAL"
	case "DATETIME", "TIMESTAMP":
		return "TIMESTAMP"
	case "BLOB", "LONGBLOB", "MEDIUMBLOB", "TINYBLOB":
		return "BYTEA"
	case "LONGTEXT", "MEDIUMTEXT", "TINYTEXT":
		return "TEXT"
	case "VARCHAR":
		if col.Length > 0 {
			return fmt.Sprintf("VARCHAR(%d)", col.Length)
		}
		return "VARCHAR"
	case "CHAR":
		if col.Length > 0 {
			return fmt.Sprintf("CHAR(%d)", col.Length)
		}
		return "CHAR"
	case "TEXT":
		return "TEXT"
	case "ENUM":
		return "TEXT"
	default:
		if col.Length > 0 {
			return fmt.Sprintf("%s(%d)", typ, col.Length)
		}
		return typ
	}
}

// ----------- 小工具 ------------

func quote(id string) string {
	return `"` + strings.ReplaceAll(id, `"`, `""`) + `"`
}

// isCreateTableForTarget 判断语句是否为指定表的CREATE TABLE语句
func (s *DataIntegratorService) isCreateTableForTarget(stmt, tableName string) bool {
	stmtUpper := strings.ToUpper(stmt)
	tableNameUpper := strings.ToUpper(tableName)

	// 必须包含CREATE TABLE
	if !strings.Contains(stmtUpper, "CREATE TABLE") {
		return false
	}

	// 提取CREATE TABLE后面的表名
	createTableIdx := strings.Index(stmtUpper, "CREATE TABLE")
	if createTableIdx == -1 {
		return false
	}

	remaining := stmt[createTableIdx+len("CREATE TABLE"):]
	remaining = strings.TrimSpace(remaining)

	// 处理 IF NOT EXISTS
	if strings.HasPrefix(strings.ToUpper(remaining), "IF NOT EXISTS") {
		remaining = remaining[len("IF NOT EXISTS"):]
		remaining = strings.TrimSpace(remaining)
	}

	// 提取表名（到第一个空格或括号）
	words := strings.FieldsFunc(remaining, func(c rune) bool {
		return c == ' ' || c == '(' || c == '\t' || c == '\n' || c == '\r'
	})

	if len(words) > 0 {
		extractedTableName := strings.Trim(words[0], "`\"'[]")
		return strings.ToUpper(extractedTableName) == tableNameUpper
	}

	return false
}

// findTableSourceFile 查找指定表名的源文件
func (s *DataIntegratorService) findTableSourceFile(folderPath, tableName string) (string, error) {
	files, err := s.scanSQLFiles(folderPath)
	if err != nil {
		return "", err
	}

	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			continue
		}

		sqlContent := string(content)
		statements := splitSQLStatements(sqlContent)

		for _, stmt := range statements {
			stmt = strings.TrimSpace(stmt)
			if stmt == "" {
				continue
			}

			// 查找CREATE TABLE语句
			if s.isCreateTableForTarget(stmt, tableName) {
				return file, nil
			}
		}
	}

	return "", fmt.Errorf("在任何SQL文件中都未找到表 %s 的定义", tableName)
}
