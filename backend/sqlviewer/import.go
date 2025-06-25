package sqlviewer

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ImportSQLReq 用于接收前端传来的SQL导入请求
type ImportSQLReq struct {
	Host       string   `json:"host"`
	Port       string   `json:"port"`
	User       string   `json:"user"`
	Password   string   `json:"password"`
	TargetDB   string   `json:"targetDB"`
	FilePath   string   `json:"filePath"`
	TableNames []string `json:"tableNames"` // 指定要导入的表名，为空则导入所有
}

// ImportSQLFile 从SQL文件导入数据到指定数据库
func (s *SQLViewerService) ImportSQLFile(jsonReq string) string {
	var req ImportSQLReq
	err := json.Unmarshal([]byte(jsonReq), &req)
	if err != nil {
		return `{"error":"参数解析失败"}`
	}

	// 连接到目标数据库
	dsn := req.User + ":" + req.Password + "@tcp(" + req.Host + ":" + req.Port + ")/" + req.TargetDB + "?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return `{"error":"数据库连接失败，请检查连接信息"}`
	}
	defer db.Close()

	// 检查目标数据库是否存在
	_, err = db.Exec("USE " + req.TargetDB)
	if err != nil {
		return `{"error":"目标数据库不存在"}`
	}

	// 获取已存在的表
	existingTables := make(map[string]bool)
	rows, err := db.Query("SHOW TABLES")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var tableName string
			if err := rows.Scan(&tableName); err == nil {
				existingTables[tableName] = true
			}
		}
	}

	// 解析SQL文件
	result, err := s.parseSQLFileForImport(req.FilePath, req.TableNames, existingTables, db)
	if err != nil {
		return fmt.Sprintf(`{"error":"%s"}`, err.Error())
	}

	return result
}

// parseSQLFileForImport 解析SQL文件并执行导入
func (s *SQLViewerService) parseSQLFileForImport(filePath string, targetTables []string, existingTables map[string]bool, db *sql.DB) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("无法打开文件: %v", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	buf := make([]byte, 0, 1024*1024)
	scanner.Buffer(buf, 160*1024*1024) // 设置大缓冲区

	var (
		currentStatement strings.Builder
		inStatement      bool
		createdTables    []string
		insertedTables   []string
		skippedTables    []string
		totalLines       int
		processedLines   int
	)

	// 创建目标表的映射
	targetTableMap := make(map[string]bool)
	if len(targetTables) > 0 {
		for _, table := range targetTables {
			targetTableMap[table] = true
		}
	}

	// 正则表达式
	createTableRegex := regexp.MustCompile(`(?i)^CREATE\s+TABLE\s+` + "`?" + `([a-zA-Z0-9_]+)` + "`?")
	insertTableRegex := regexp.MustCompile(`(?i)^INSERT\s+INTO\s+` + "`?" + `([a-zA-Z0-9_]+)` + "`?")

	// 第一遍扫描，计算总行数
	for scanner.Scan() {
		totalLines++
	}
	file.Seek(0, 0) // 重置文件指针
	scanner = bufio.NewScanner(file)
	scanner.Buffer(buf, 160*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		processedLines++

		// 每处理1000行发送进度事件
		if processedLines%1000 == 0 {
			progress := float64(processedLines) / float64(totalLines) * 100
			runtime.EventsEmit(s.ctx, "importProgress", fmt.Sprintf("正在处理: %.1f%% (%d/%d)", progress, processedLines, totalLines))
		}

		// 跳过注释和空行
		if line == "" || strings.HasPrefix(line, "--") || strings.HasPrefix(line, "/*") {
			continue
		}

		// 检查是否是CREATE TABLE语句
		if createTableRegex.MatchString(line) {
			tableName := createTableRegex.FindStringSubmatch(line)[1]

			// 检查是否在目标表列表中（如果指定了的话）
			if len(targetTables) > 0 && !targetTableMap[tableName] {
				continue
			}

			// 检查表是否已存在
			if existingTables[tableName] {
				skippedTables = append(skippedTables, tableName)
				continue
			}

			inStatement = true
			currentStatement.Reset()
			currentStatement.WriteString(line)
			continue
		}

		// 检查是否是INSERT语句
		if insertTableRegex.MatchString(line) {
			tableName := insertTableRegex.FindStringSubmatch(line)[1]

			// 检查是否在目标表列表中（如果指定了的话）
			if len(targetTables) > 0 && !targetTableMap[tableName] {
				continue
			}

			// 检查表是否已存在（INSERT语句只在表存在时执行）
			if !existingTables[tableName] {
				continue
			}

			inStatement = true
			currentStatement.Reset()
			currentStatement.WriteString(line)
			continue
		}

		// 如果在语句中，继续收集
		if inStatement {
			currentStatement.WriteString(" ")
			currentStatement.WriteString(line)

			// 检查语句是否结束
			if strings.HasSuffix(line, ";") {
				statement := currentStatement.String()

				// 执行语句
				_, err := db.Exec(statement)
				if err != nil {
					runtime.EventsEmit(s.ctx, "importProgress", fmt.Sprintf("执行失败: %s", err.Error()))
				} else {
					// 判断是CREATE还是INSERT
					if createTableRegex.MatchString(statement) {
						tableName := createTableRegex.FindStringSubmatch(statement)[1]
						createdTables = append(createdTables, tableName)
						existingTables[tableName] = true // 更新已存在表列表
						runtime.EventsEmit(s.ctx, "importProgress", fmt.Sprintf("创建表: %s", tableName))
					} else if insertTableRegex.MatchString(statement) {
						tableName := insertTableRegex.FindStringSubmatch(statement)[1]
						if !containsString(insertedTables, tableName) {
							insertedTables = append(insertedTables, tableName)
						}
					}
				}

				inStatement = false
				currentStatement.Reset()
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("读取文件失败: %v", err)
	}

	// 返回结果
	result := map[string]interface{}{
		"success":        true,
		"createdTables":  createdTables,
		"insertedTables": insertedTables,
		"skippedTables":  skippedTables,
		"totalLines":     totalLines,
	}

	jsonBytes, _ := json.Marshal(result)
	return string(jsonBytes), nil
}

// containsString 辅助函数：检查切片是否包含某个元素
func containsString(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}
