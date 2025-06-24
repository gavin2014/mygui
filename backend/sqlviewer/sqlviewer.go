package sqlviewer

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"mygui/backend"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type SQLViewerService struct {
	backend.BindContexts
	ctx context.Context
}

type TableInfo struct {
	Name        string
	Comment     string
	RecordCount int
	FieldNotes  []string
}

var WhiteTbName = map[string]string{
	"market_1min":            "无关",
	"market_5min":            "无关",
	"market_15min":           "无关",
	"market_30min":           "无关",
	"market_60min":           "无关",
	"market_1week":           "无关",
	"market_1mon":            "无关",
	"red_packet_ext":         "无关",
	"red_packet":             "无关",
	"coin_deal_orders_match": "无关",
	"coin_deal_orders":       "无关",
	"msg":                    "无关",
	"red_packet_confirm":     "无关",
	"chat_member":            "无关",
	"langmap":                "无关",
	"node":                   "无关",
	"chat_group":             "无关",
	"hb_country":             "无关",
	"template":               "无关",
	"fandom_topic":           "无关",
	"country":                "无关",
	"fandom_thumbs_up":       "无关",
	"xtable_set":             "无关",
	"nav":                    "无关",
	"msg_template":           "无关",
	"fandom_reply":           "无关",
	"bonus_type_vals":        "无关",
	"agreement":              "无关",
	"sms_log":                "无关",
	"sms_verify":             "无关",
	"bonus_type":             "无关",
	"help_category":          "无关",
	"advert":                 "无关",
	"advert_category":        "无关",
	"cashier":                "无关",
	"album":                  "无关",
	"album_image":            "无关",
}

func NewSQLViewerService() *SQLViewerService {
	return &SQLViewerService{}
}

func (s *SQLViewerService) BindContext(ctx context.Context) {
	s.ctx = ctx
}

func (s *SQLViewerService) ViewSQLFile(filePath string) string {
	tables := make(map[string]*TableInfo)
	processFile(s.ctx, filePath, tables)
	// 转换为 slice 并按记录数排序
	tableList := make([]*TableInfo, 0, len(tables))
	for _, t := range tables {
		if t.RecordCount == 0 {
			continue
		}
		if _, ok := WhiteTbName[t.Name]; ok {
			continue
		}
		tableList = append(tableList, t)
	}
	sort.Slice(tableList, func(i, j int) bool {
		return tableList[i].RecordCount > tableList[j].RecordCount
	})
	// 返回 JSON
	jsonBytes, err := json.Marshal(tableList)
	if err != nil {
		return "[]"
	}
	return string(jsonBytes)
}

func processFile(ctx context.Context, filename string, tables map[string]*TableInfo) {
	f, err := os.Open(filename)
	if err != nil {
		fmt.Println("读取文件失败：", err)
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	// 把单行上限调到 16 MB（按需调大）
	buf := make([]byte, 0, 1024*1024)
	scanner.Buffer(buf, 160*1024*1024)

	var (
		currentTable   string
		inCreateTable  bool
		pendingInsert  strings.Builder // 缓冲跨行 INSERT
		accInsertTable string          // 当前累积的 INSERT 属于哪张表
	)

	// ---------- 正则表达式（替换原来的 4 个） ----------
	var (
		// CREATE TABLE `user` (
		reCreate = regexp.MustCompile(`(?i)^CREATE\s+TABLE\s+` + "`?" + `([a-zA-Z0-9_]+)` + "`?")

		// `nick_name` varchar(50) NOT NULL COMMENT '昵称',
		reField = regexp.MustCompile("`([a-zA-Z0-9_]+)`[^,]*COMMENT\\s+'([^']+)'")

		// ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户表';
		reTableComment = regexp.MustCompile(`\)\s*ENGINE[^;]+COMMENT='([^']+)'`)

		// INSERT INTO `user` (...) VALUES (...),(...),(...);
		// 只关心提取表名；行数后面通过 Count 统计
		reInsert = regexp.MustCompile(`(?i)^INSERT\s+INTO\s+` + "`?" + `([a-zA-Z0-9_]+)` + "`?")
	)
	i := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		i++
		if i%1000 == 0 {
			fmt.Println("已经处理" + strconv.Itoa(i) + "行")
			runtime.EventsEmit(ctx, "sqlProcessLog", time.Now().Format(time.TimeOnly)+": 已经处理"+strconv.Itoa(i)+"行")
		}
		//-------------------------------------
		// (1) CREATE TABLE 解析（与之前一致）
		//-------------------------------------
		if reCreate.MatchString(line) {
			inCreateTable = true
			currentTable = reCreate.FindStringSubmatch(line)[1]
			if _, ok := tables[currentTable]; !ok {
				tables[currentTable] = &TableInfo{Name: currentTable}
			}
			continue
		}
		if inCreateTable {
			if reField.MatchString(line) {
				tables[currentTable].FieldNotes =
					append(tables[currentTable].FieldNotes,
						reField.FindStringSubmatch(line)[2])
			}
			if reTableComment.MatchString(line) {
				tables[currentTable].Comment =
					reTableComment.FindStringSubmatch(line)[1]
				inCreateTable, currentTable = false, ""
			}
			continue
		}

		//-------------------------------------
		// (2) INSERT 解析（支持跨行）
		//-------------------------------------
		if accInsertTable == "" && reInsert.MatchString(line) {
			// 新的 INSERT 开始
			accInsertTable = reInsert.FindStringSubmatch(line)[1]
			pendingInsert.Reset()
		}
		if accInsertTable != "" {
			pendingInsert.WriteString(line)
			// 结束符；
			if strings.HasSuffix(line, ";") {
				// 统计这一整条语句里的行数
				stmt := pendingInsert.String()
				rowCount := strings.Count(stmt, "),(") + 1
				if rowCount < 1 { // 有极端情况只有单行但没 ),(
					rowCount = 1
				}
				if _, ok := tables[accInsertTable]; !ok {
					tables[accInsertTable] = &TableInfo{Name: accInsertTable}
				}
				tables[accInsertTable].RecordCount += rowCount

				// 清理状态
				accInsertTable = ""
				pendingInsert.Reset()
			}
			continue
		}
	}
}

// 获取当前排除表名列表
func (s *SQLViewerService) GetWhiteTbName() string {
	keys := make([]string, 0, len(WhiteTbName))
	for k := range WhiteTbName {
		keys = append(keys, k)
	}
	jsonBytes, err := json.Marshal(keys)
	if err != nil {
		return "[]"
	}
	return string(jsonBytes)
}

// 设置排除表名列表
func (s *SQLViewerService) SetWhiteTbName(jsonArr string) string {
	var arr []string
	err := json.Unmarshal([]byte(jsonArr), &arr)
	if err != nil {
		return "参数错误"
	}
	WhiteTbName = make(map[string]string)
	for _, k := range arr {
		WhiteTbName[k] = "无关"
	}
	return "ok"
}
