package gitlabanalyzer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type GitLabAnalyzerService struct {
	ctx context.Context
}

type GitLabConfig struct {
	ApiKey    string   `json:"apiKey"`
	BaseURL   string   `json:"baseUrl"`
	Whitelist []string `json:"whitelist"` // 用户名白名单
}

type User struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	State    string `json:"state"`
}

type CommitInfo struct {
	ID            string       `json:"id"`
	ShortID       string       `json:"short_id"`
	Title         string       `json:"title"`
	Message       string       `json:"message"`
	AuthorName    string       `json:"author_name"`
	AuthorEmail   string       `json:"author_email"`
	AuthoredDate  time.Time    `json:"authored_date"`
	CommittedDate time.Time    `json:"committed_date"`
	WebURL        string       `json:"web_url"`
	ProjectName   string       `json:"project_name"`
	ProjectID     int          `json:"project_id"`
	Stats         *CommitStats `json:"stats,omitempty"`
}

type CommitStats struct {
	Additions int `json:"additions"`
	Deletions int `json:"deletions"`
	Total     int `json:"total"`
}

type UserWorkSummary struct {
	UserID       int          `json:"userId"`
	UserName     string       `json:"userName"`
	UserEmail    string       `json:"userEmail"`
	Username     string       `json:"username"`
	CommitCount  int          `json:"commitCount"`
	ProjectCount int          `json:"projectCount"`
	Commits      []CommitInfo `json:"commits"`
	Analysis     string       `json:"analysis"`
	TotalLines   int          `json:"totalLines"`
	Additions    int          `json:"additions"`
	Deletions    int          `json:"deletions"`
	HasWork      bool         `json:"hasWork"`
	Projects     []string     `json:"projects"`
}

type AnalyzeRequest struct {
	Config GitLabConfig `json:"config"`
	Date   string       `json:"date"` // YYYY-MM-DD 格式
}

type Project struct {
	ID                int    `json:"id"`
	Name              string `json:"name"`
	NameWithNamespace string `json:"name_with_namespace"`
	Path              string `json:"path"`
	PathWithNamespace string `json:"path_with_namespace"`
}

func NewGitLabAnalyzerService() *GitLabAnalyzerService {
	return &GitLabAnalyzerService{}
}

func (g *GitLabAnalyzerService) BindContext(ctx context.Context) {
	g.ctx = ctx
}

// GetAllUsersWorkSummary 获取所有活跃用户的工作总结
func (g *GitLabAnalyzerService) GetAllUsersWorkSummary(req AnalyzeRequest) ([]UserWorkSummary, error) {
	if req.Config.ApiKey == "" || req.Config.BaseURL == "" {
		return nil, fmt.Errorf("GitLab配置不完整")
	}

	// 如果没有指定日期，使用今天
	targetDate := req.Date
	if targetDate == "" {
		targetDate = time.Now().Format("2006-01-02")
	}

	// 获取所有活跃用户
	users, err := g.getAllActiveUsers(req.Config)
	if err != nil {
		return nil, fmt.Errorf("获取用户列表失败: %v", err)
	}

	log.Printf("找到 %d 个活跃用户", len(users))

	var summaries []UserWorkSummary

	// 为每个用户获取工作总结
	for _, user := range users {
		summary, err := g.getUserWorkSummary(req.Config, user, targetDate)
		if err != nil {
			log.Printf("获取用户 %s 工作总结失败: %v", user.Username, err)
			// 创建一个空的总结
			summary = UserWorkSummary{
				UserID:    user.ID,
				UserName:  user.Name,
				UserEmail: user.Email,
				Username:  user.Username,
				HasWork:   false,
				Analysis:  "获取工作数据失败",
			}
		}
		summaries = append(summaries, summary)
	}

	return summaries, nil
}

// StartRealTimeAnalysis 开始实时分析，通过事件推送结果
func (g *GitLabAnalyzerService) StartRealTimeAnalysis(req AnalyzeRequest) error {
	if req.Config.ApiKey == "" || req.Config.BaseURL == "" {
		return fmt.Errorf("GitLab配置不完整")
	}

	// 如果没有指定日期，使用今天
	targetDate := req.Date
	if targetDate == "" {
		targetDate = time.Now().Format("2006-01-02")
	}

	go func() {
		// 发送开始分析事件
		runtime.EventsEmit(g.ctx, "analysis-start", map[string]interface{}{
			"message": "开始获取用户列表...",
		})

		// 获取所有活跃用户
		users, err := g.getAllActiveUsers(req.Config)
		if err != nil {
			runtime.EventsEmit(g.ctx, "analysis-error", map[string]interface{}{
				"error": fmt.Sprintf("获取用户列表失败: %v", err),
			})
			return
		}

		// 如果有白名单，只分析白名单用户
		if len(req.Config.Whitelist) > 0 {
			filteredUsers := make([]User, 0)
			for _, user := range users {
				for _, whitelistUser := range req.Config.Whitelist {
					if strings.EqualFold(user.Username, whitelistUser) || strings.EqualFold(user.Name, whitelistUser) {
						filteredUsers = append(filteredUsers, user)
						break
					}
				}
			}
			users = filteredUsers
		}

		log.Printf("找到 %d 个活跃用户，开始实时分析", len(users))

		// 发送用户总数
		runtime.EventsEmit(g.ctx, "analysis-progress", map[string]interface{}{
			"total":   len(users),
			"current": 0,
			"message": fmt.Sprintf("找到 %d 个活跃用户，开始分析...", len(users)),
		})

		// 逐个分析用户
		for i, user := range users {
			// 发送当前进度
			runtime.EventsEmit(g.ctx, "analysis-progress", map[string]interface{}{
				"total":   len(users),
				"current": i + 1,
				"message": fmt.Sprintf("正在分析 %s (%d/%d)", user.Name, i+1, len(users)),
			})

			summary, err := g.getUserWorkSummary(req.Config, user, targetDate)
			if err != nil {
				log.Printf("获取用户 %s 工作总结失败: %v", user.Username, err)
				// 创建一个空的总结
				summary = UserWorkSummary{
					UserID:    user.ID,
					UserName:  user.Name,
					UserEmail: user.Email,
					Username:  user.Username,
					HasWork:   false,
					Analysis:  "获取工作数据失败",
				}
			}

			// 立即推送这个用户的结果
			runtime.EventsEmit(g.ctx, "user-analysis-complete", summary)
		}

		// 发送完成事件
		runtime.EventsEmit(g.ctx, "analysis-complete", map[string]interface{}{
			"message": "所有用户分析完成",
			"total":   len(users),
		})
	}()

	return nil
}

// getAllActiveUsers 获取所有活跃用户
func (g *GitLabAnalyzerService) getAllActiveUsers(config GitLabConfig) ([]User, error) {
	url := fmt.Sprintf("%s/api/v4/users", strings.TrimSuffix(config.BaseURL, "/"))

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	q := req.URL.Query()
	q.Add("active", "true")  // 只获取活跃用户
	q.Add("per_page", "100") // 每页100个用户
	req.URL.RawQuery = q.Encode()

	req.Header.Set("PRIVATE-TOKEN", config.ApiKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("获取用户列表失败: %d, %s", resp.StatusCode, string(body))
	}

	var users []User
	if err := json.NewDecoder(resp.Body).Decode(&users); err != nil {
		return nil, fmt.Errorf("解析用户列表失败: %v", err)
	}

	// 过滤掉系统用户和机器人
	var activeUsers []User
	for _, user := range users {
		if user.State == "active" && !strings.Contains(strings.ToLower(user.Username), "bot") {
			activeUsers = append(activeUsers, user)
		}
	}

	return activeUsers, nil
}

// getUserWorkSummary 获取单个用户的工作总结
func (g *GitLabAnalyzerService) getUserWorkSummary(config GitLabConfig, user User, date string) (UserWorkSummary, error) {
	summary := UserWorkSummary{
		UserID:    user.ID,
		UserName:  user.Name,
		UserEmail: user.Email,
		Username:  user.Username,
		HasWork:   false,
		Projects:  make([]string, 0),
	}

	log.Printf("正在分析用户: %s (%s), 日期: %s", user.Name, user.Username, date)

	// 获取用户的所有项目提交
	commits, err := g.getUserCommits(config, user.ID, date)
	if err != nil {
		log.Printf("获取用户 %s 的提交失败: %v", user.Username, err)
		return summary, err
	}

	log.Printf("用户 %s 找到 %d 个提交", user.Username, len(commits))

	summary.Commits = commits
	summary.CommitCount = len(commits)
	summary.HasWork = len(commits) > 0

	if summary.HasWork {
		// 统计项目和代码变更
		projectMap := make(map[string]bool)
		for _, commit := range commits {
			if commit.ProjectName != "" {
				projectMap[commit.ProjectName] = true
			}
			if commit.Stats != nil {
				summary.Additions += commit.Stats.Additions
				summary.Deletions += commit.Stats.Deletions
				summary.TotalLines += commit.Stats.Total
			}
		}

		// 转换项目映射为切片
		for projectName := range projectMap {
			summary.Projects = append(summary.Projects, projectName)
		}
		summary.ProjectCount = len(summary.Projects)

		// 生成AI分析
		analysis, err := g.analyzeUserWork(summary, date)
		if err != nil {
			log.Printf("分析用户 %s 工作内容失败: %v", user.Username, err)
			summary.Analysis = "AI分析失败"
		} else {
			summary.Analysis = analysis
		}
	} else {
		summary.Analysis = "今天没有代码提交工作"
	}

	return summary, nil
}

// getUserCommits 获取用户在指定日期的所有提交（通过活动API获取所有项目）
func (g *GitLabAnalyzerService) getUserCommits(config GitLabConfig, userID int, date string) ([]CommitInfo, error) {
	log.Printf("通过活动API获取用户 %d 在 %s 的所有提交", userID, date)

	// 直接使用用户活动API，它包含用户在所有项目的活动
	activityCommits, err := g.getUserActivityCommits(config, userID, date)
	if err != nil {
		return nil, fmt.Errorf("获取用户活动提交失败: %v", err)
	}

	log.Printf("用户 %d 总共找到 %d 个提交", userID, len(activityCommits))
	return activityCommits, nil
}

// getUserProjects 获取用户参与的项目（限制数量避免API限制）
func (g *GitLabAnalyzerService) getUserProjects(config GitLabConfig, userID int) ([]Project, error) {
	url := fmt.Sprintf("%s/api/v4/users/%d/projects",
		strings.TrimSuffix(config.BaseURL, "/"), userID)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	q := req.URL.Query()
	q.Add("per_page", "50") // 限制项目数量
	q.Add("simple", "true") // 简化响应
	req.URL.RawQuery = q.Encode()

	req.Header.Set("PRIVATE-TOKEN", config.ApiKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("获取用户项目失败: %d, %s", resp.StatusCode, string(body))
	}

	var projects []Project
	if err := json.NewDecoder(resp.Body).Decode(&projects); err != nil {
		return nil, fmt.Errorf("解析项目列表失败: %v", err)
	}

	return projects, nil
}

// getUserActivityCommits 通过用户活动API获取用户参与的所有项目提交
func (g *GitLabAnalyzerService) getUserActivityCommits(config GitLabConfig, userID int, date string) ([]CommitInfo, error) {
	url := fmt.Sprintf("%s/api/v4/users/%d/events",
		strings.TrimSuffix(config.BaseURL, "/"), userID)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	// 使用简单的日期格式，查询目标日期当天
	// 解析输入日期
	targetDate, err := time.Parse("2006-01-02", date)
	if err != nil {
		return nil, fmt.Errorf("日期格式错误: %v", err)
	}

	// 计算日期范围：after是目标日期，before是后一天
	afterDate := targetDate                   // 目标日期本身
	beforeDate := targetDate.AddDate(0, 0, 1) // 后一天

	q := req.URL.Query()
	q.Add("after", afterDate.Format("2006-01-02"))
	q.Add("before", beforeDate.Format("2006-01-02"))
	// 移除action过滤器，获取所有活动类型，在代码中过滤
	q.Add("per_page", "100") // 获取更多活动记录
	req.URL.RawQuery = q.Encode()

	log.Printf("请求用户活动API: %s", req.URL.String())
	log.Printf("查询日期范围: %s ~ %s", afterDate.Format("2006-01-02"), beforeDate.Format("2006-01-02"))

	req.Header.Set("PRIVATE-TOKEN", config.ApiKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// 如果无法获取活动，返回空结果而不是错误
		if resp.StatusCode == 404 || resp.StatusCode == 403 {
			return []CommitInfo{}, nil
		}
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("获取用户活动失败: %d, %s", resp.StatusCode, string(body))
	}

	// 读取响应体
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应体失败: %v", err)
	}

	log.Println("--------------------------------")
	log.Println("API Key:", config.ApiKey)
	log.Println("Response Body:", string(body))

	var events []struct {
		ActionName string `json:"action_name"`
		ProjectID  int    `json:"project_id"`
		PushData   struct {
			CommitCount int    `json:"commit_count"`
			RefType     string `json:"ref_type"`
			Ref         string `json:"ref"`
		} `json:"push_data,omitempty"`
		Project struct {
			ID                int    `json:"id"`
			Name              string `json:"name"`
			NameWithNamespace string `json:"name_with_namespace"`
		} `json:"project"`
	}

	if err := json.Unmarshal(body, &events); err != nil {
		return nil, fmt.Errorf("解析用户活动失败: %v", err)
	}

	log.Printf("用户 %d 活动API返回 %d 个事件", userID, len(events))

	var allCommits []CommitInfo
	processedProjects := make(map[int]bool)

	// 从推送事件中提取项目ID，然后获取这些项目的提交
	for _, event := range events {
		log.Printf("处理事件: action_name=%s, project_id=%d, project_name=%s",
			event.ActionName, event.ProjectID, event.Project.NameWithNamespace)

		// 修改匹配条件：GitLab API返回的是 "pushed to" 而不是 "pushed"
		if strings.Contains(event.ActionName, "pushed") && !processedProjects[event.ProjectID] {
			processedProjects[event.ProjectID] = true

			log.Printf("从活动中发现项目: %s (ID: %d)", event.Project.NameWithNamespace, event.ProjectID)

			commits, err := g.getProjectCommitsForUser(config, event.ProjectID, userID, date)
			if err != nil {
				log.Printf("获取活动项目 %s 的提交失败: %v", event.Project.NameWithNamespace, err)
				continue
			}

			log.Printf("活动项目 %s 找到 %d 个提交", event.Project.NameWithNamespace, len(commits))

			// 为每个提交添加项目信息
			for _, commit := range commits {
				commit.ProjectName = event.Project.NameWithNamespace
				commit.ProjectID = event.ProjectID
				allCommits = append(allCommits, commit)
			}
		}
	}

	return allCommits, nil
}

// getProjectCommitsForUser 获取项目中特定用户的提交记录（所有分支）
func (g *GitLabAnalyzerService) getProjectCommitsForUser(config GitLabConfig, projectID, userID int, date string) ([]CommitInfo, error) {
	url := fmt.Sprintf("%s/api/v4/projects/%d/repository/commits",
		strings.TrimSuffix(config.BaseURL, "/"), projectID)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	// 使用简单的日期格式，查询目标日期当天
	// 解析输入日期
	targetDate, err := time.Parse("2006-01-02", date)
	if err != nil {
		return nil, fmt.Errorf("日期格式错误: %v", err)
	}

	// 计算日期范围：since是目标日期，until是后一天
	sinceDate := targetDate                  // 目标日期本身
	untilDate := targetDate.AddDate(0, 0, 1) // 后一天

	q := req.URL.Query()
	q.Add("since", sinceDate.Format("2006-01-02"))
	q.Add("until", untilDate.Format("2006-01-02"))
	q.Add("author_id", fmt.Sprintf("%d", userID))
	q.Add("all", "true")    // 关键修改：检查所有分支，不只是默认分支
	q.Add("per_page", "50") // 增加每页数量，因为可能有更多提交
	req.URL.RawQuery = q.Encode()

	req.Header.Set("PRIVATE-TOKEN", config.ApiKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// 404可能表示用户没有权限或项目不存在，这是正常的
		if resp.StatusCode == 404 {
			return []CommitInfo{}, nil
		}
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("获取项目提交失败: %d, %s", resp.StatusCode, string(body))
	}

	var commits []CommitInfo
	if err := json.NewDecoder(resp.Body).Decode(&commits); err != nil {
		return nil, fmt.Errorf("解析提交记录失败: %v", err)
	}

	log.Printf("项目 %d 在所有分支中找到用户 %d 的 %d 个提交", projectID, userID, len(commits))

	// 为每个提交获取统计信息（限制数量避免过多API调用）
	for i := range commits {
		if i >= 10 { // 增加到最多获取10个提交的详细统计
			break
		}
		stats, err := g.getCommitStats(config, projectID, commits[i].ID)
		if err != nil {
			log.Printf("获取提交 %s 统计信息失败: %v", commits[i].ShortID, err)
		} else {
			commits[i].Stats = stats
		}
	}

	return commits, nil
}

// getCommitStats 获取单个提交的统计信息
func (g *GitLabAnalyzerService) getCommitStats(config GitLabConfig, projectID int, commitID string) (*CommitStats, error) {
	url := fmt.Sprintf("%s/api/v4/projects/%d/repository/commits/%s",
		strings.TrimSuffix(config.BaseURL, "/"), projectID, commitID)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("PRIVATE-TOKEN", config.ApiKey)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("获取提交统计失败: %d", resp.StatusCode)
	}

	var commitDetail struct {
		Stats struct {
			Additions int `json:"additions"`
			Deletions int `json:"deletions"`
			Total     int `json:"total"`
		} `json:"stats"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&commitDetail); err != nil {
		return nil, err
	}

	return &CommitStats{
		Additions: commitDetail.Stats.Additions,
		Deletions: commitDetail.Stats.Deletions,
		Total:     commitDetail.Stats.Total,
	}, nil
}

// analyzeUserWork 使用AI分析用户工作内容
func (g *GitLabAnalyzerService) analyzeUserWork(summary UserWorkSummary, date string) (string, error) {
	// 暂时使用基础分析，后续可以集成AI服务
	analysis := g.generateBasicAnalysis(summary)
	return analysis, nil
}

// generateBasicAnalysis 生成基础分析
func (g *GitLabAnalyzerService) generateBasicAnalysis(summary UserWorkSummary) string {
	if !summary.HasWork {
		return "今天没有代码提交工作"
	}

	// 过滤掉大型库提交（单次提交超过10000行的认为是库提交）
	validCommits := make([]CommitInfo, 0)
	totalValidLines := 0
	libraryCommits := 0

	for _, commit := range summary.Commits {
		if commit.Stats != nil && commit.Stats.Total > 10000 {
			libraryCommits++
			continue // 跳过库提交
		}
		validCommits = append(validCommits, commit)
		if commit.Stats != nil {
			totalValidLines += commit.Stats.Total
		}
	}

	validCommitCount := len(validCommits)
	if validCommitCount == 0 {
		if libraryCommits > 0 {
			return fmt.Sprintf("今天有%d个库/自动生成代码的提交，无有效业务代码工作", libraryCommits)
		}
		return "今天没有有效的代码工作"
	}

	workload := "轻度"
	if validCommitCount >= 8 || totalValidLines >= 300 {
		workload = "重度"
	} else if validCommitCount >= 4 || totalValidLines >= 150 {
		workload = "中度"
	}

	// 分析提交类型（只分析有效提交）
	commitTypes := make(map[string]int)
	for _, commit := range validCommits {
		title := strings.ToLower(commit.Title)
		if strings.Contains(title, "fix") || strings.Contains(title, "bug") {
			commitTypes["修复"]++
		} else if strings.Contains(title, "feat") || strings.Contains(title, "add") {
			commitTypes["功能开发"]++
		} else if strings.Contains(title, "refactor") || strings.Contains(title, "optimize") {
			commitTypes["重构优化"]++
		} else if strings.Contains(title, "doc") || strings.Contains(title, "readme") {
			commitTypes["文档"]++
		} else if strings.Contains(title, "test") {
			commitTypes["测试"]++
		} else {
			commitTypes["其他"]++
		}
	}

	var mainWork string
	maxCount := 0
	for workType, count := range commitTypes {
		if count > maxCount {
			maxCount = count
			mainWork = workType
		}
	}

	projectsInfo := ""
	if summary.ProjectCount > 0 {
		projectsInfo = fmt.Sprintf("，涉及%d个项目", summary.ProjectCount)
	}

	libraryInfo := ""
	if libraryCommits > 0 {
		libraryInfo = fmt.Sprintf("（排除%d个库提交）", libraryCommits)
	}

	return fmt.Sprintf(`工作量评估: %s
主要工作: %s
提交统计: %d次有效提交，%d行代码变更%s%s
工作概述: 完成了%d个有效提交，主要进行%s工作，代码变更量为%d行。活跃在%d个项目中。`,
		workload, mainWork, validCommitCount, totalValidLines, projectsInfo, libraryInfo,
		validCommitCount, mainWork, totalValidLines, summary.ProjectCount)
}
