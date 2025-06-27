<script>
  import { GetAllUsersWorkSummary, StartRealTimeAnalysis } from '../../wailsjs/go/gitlabanalyzer/GitLabAnalyzerService.js'
  import { EventsOn } from '../../wailsjs/runtime/runtime.js'
  
  let config = {
    apiKey: '',
    baseUrl: 'https://gitlab.com',
    whitelist: []
  }
  
  let targetDate = new Date().toISOString().split('T')[0] // 默认今天
  let isLoading = false
  let errorMessage = ''
  let workSummaries = []
  let showResults = false
  let useRealTime = true
  
  // 实时分析相关状态
  let analysisProgress = {
    total: 0,
    current: 0,
    message: ''
  }
  
  let whitelistText = '' // 用于显示和编辑白名单的文本框
  
  // 从localStorage加载配置
  function loadConfig() {
    const saved = localStorage.getItem('gitlab-config')
    if (saved) {
      const savedConfig = JSON.parse(saved)
      config = { ...config, ...savedConfig }
      // 加载白名单文本，改为逗号分割
      if (savedConfig.whitelist && Array.isArray(savedConfig.whitelist)) {
        whitelistText = savedConfig.whitelist.join(', ')
      }
    }
  }
  
  // 保存配置到localStorage
  function saveConfig() {
    // 处理白名单：将逗号分割的文本转换为数组
    const whitelist = whitelistText
      .split(',')
      .map(name => name.trim())
      .filter(name => name.length > 0)
    
    const configToSave = {
      ...config,
      whitelist: whitelist
    }
    
    localStorage.setItem('gitlab-config', JSON.stringify(configToSave))
    config.whitelist = whitelist
  }
  
  async function analyzeWorkLogs() {
    if (!config.apiKey || !config.baseUrl) {
      errorMessage = '请填写完整的GitLab配置信息'
      return
    }
    
    isLoading = true
    errorMessage = ''
    workSummaries = []
    showResults = true
    analysisProgress = { total: 0, current: 0, message: '' }
    
    try {
      saveConfig()
      
      if (useRealTime) {
        // 使用实时分析
        await StartRealTimeAnalysis({
          config: config,
          date: targetDate
        })
      } else {
        // 使用原来的批量分析
        workSummaries = await GetAllUsersWorkSummary({
          config: config,
          date: targetDate
        })
        isLoading = false
        
        if (workSummaries.length === 0) {
          errorMessage = '未找到任何活跃用户'
        }
      }
    } catch (error) {
      errorMessage = `分析失败: ${error.message || error}`
      console.error('GitLab分析失败:', error)
      isLoading = false
    }
  }
  
  function getWorkloadColor(summary) {
    if (!summary.hasWork) return '#999'
    if (summary.commitCount >= 8 || summary.totalLines >= 300) return '#f56565' // 重度 - 红色
    if (summary.commitCount >= 4 || summary.totalLines >= 150) return '#ed8936' // 中度 - 橙色
    return '#38a169' // 轻度 - 绿色
  }
  
  function formatCommitTitle(title) {
    return title && title.length > 50 ? title.substring(0, 50) + '...' : (title || '未知提交')
  }
  
  function openCommitLink(webUrl) {
    if (webUrl) {
      window.open(webUrl, '_blank')
    }
  }
  
  function openUserProfile(username) {
    if (username && config.baseUrl) {
      const userUrl = `${config.baseUrl.replace(/\/$/, '')}/${username}`
      window.open(userUrl, '_blank')
    }
  }
  
  function sortSummaries(summaries) {
    return summaries.sort((a, b) => {
      // 有工作的排在前面
      if (a.hasWork && !b.hasWork) return -1
      if (!a.hasWork && b.hasWork) return 1
      // 都有工作的话按提交数量排序
      if (a.hasWork && b.hasWork) {
        return b.commitCount - a.commitCount
      }
      // 都没有工作的话按用户名排序
      return a.userName.localeCompare(b.userName)
    })
  }
  
  // 组件挂载时加载配置和设置事件监听
  import { onMount } from 'svelte'
  onMount(() => {
    loadConfig()
    
    // 监听实时分析事件
    EventsOn("analysis-start", (data) => {
      console.log("分析开始:", data)
      analysisProgress.message = data.message
    })
    
    EventsOn("analysis-progress", (data) => {
      console.log("分析进度:", data)
      analysisProgress = {
        total: data.total,
        current: data.current,
        message: data.message
      }
    })
    
    EventsOn("user-analysis-complete", (userSummary) => {
      console.log("用户分析完成:", userSummary)
      workSummaries = [...workSummaries, userSummary]
    })
    
    EventsOn("analysis-complete", (data) => {
      console.log("所有分析完成:", data)
      isLoading = false
      analysisProgress.message = data.message
    })
    
    EventsOn("analysis-error", (data) => {
      console.error("分析错误:", data)
      errorMessage = data.error
      isLoading = false
    })
  })
  
  $: sortedSummaries = showResults ? sortSummaries(workSummaries) : []
  $: progressPercentage = analysisProgress.total > 0 ? (analysisProgress.current / analysisProgress.total) * 100 : 0
</script>

<div class="gitlab-analyzer">
  <div class="header">
    <h2>🔍 GitLab团队工作分析</h2>
    <p>分析GitLab实例中所有活跃用户的每日代码工作量和内容</p>
  </div>

  <!-- 配置区域 -->
  <div class="config-section">
    <h3>GitLab配置</h3>
    <div class="form-grid">
      <div class="form-group">
        <input 
          type="password" 
          bind:value={config.apiKey} 
          placeholder="GitLab管理员API密钥 (需要管理员权限)"
          class="form-input"
        />
        <small>在GitLab个人设置 → Access Tokens中创建</small>
      </div>
      
      <div class="form-group">
        <input 
          type="url" 
          bind:value={config.baseUrl} 
          placeholder="GitLab地址 (如: https://gitlab.com)"
          class="form-input"
        />
      </div>
      
      <div class="form-group">
        <div class="date-input-group">
          <input 
            type="date" 
            bind:value={targetDate} 
            class="form-input"
            title="选择要分析的日期"
          />
          <button 
            type="button" 
            class="today-btn"
            on:click={() => targetDate = new Date().toISOString().split('T')[0]}
            title="设置为今天"
          >
            今天
          </button>
        </div>
      </div>
      
      <div class="form-group whitelist-group">
        <textarea 
          bind:value={whitelistText} 
          placeholder="用户名白名单 (逗号分割，支持多行输入)&#10;如: 张三, 李四, 王五,&#10;    john.doe, admin"
          class="form-textarea"
          rows="3"
        ></textarea>
        <small>只分析列表中的用户，支持用户名和真实姓名，用逗号分割，可多行输入</small>
      </div>
    </div>
    
    <button 
      class="analyze-btn" 
      on:click={analyzeWorkLogs}
      disabled={isLoading}
    >
      {isLoading ? '正在分析所有用户...' : '开始分析团队工作'}
    </button>
    
    {#if isLoading}
      <div class="loading-info">
        <div class="progress-section">
          <div class="progress-header">
            <h4>🔄 正在分析团队工作</h4>
            {#if analysisProgress.total > 0}
              <span class="progress-text">
                {analysisProgress.current} / {analysisProgress.total}
              </span>
            {/if}
          </div>
          
          {#if analysisProgress.total > 0}
            <div class="progress-bar">
              <div 
                class="progress-fill" 
                style="width: {progressPercentage}%"
              ></div>
            </div>
            <div class="progress-percentage">{Math.round(progressPercentage)}%</div>
          {/if}
          
          <div class="progress-message">
            {analysisProgress.message || '正在获取用户列表...'}
          </div>
        </div>
      </div>
    {/if}
  </div>

  <!-- 错误提示 -->
  {#if errorMessage}
    <div class="error-message">
      ❌ {errorMessage}
    </div>
  {/if}

  <!-- 结果展示 -->
  {#if showResults}
    <div class="results-section">
      <div class="results-header">
        <h3>📊 团队工作分析结果</h3>
        <div class="date-info">分析日期: {targetDate}</div>
        <div class="summary-stats">
          共分析 {sortedSummaries.length} 位活跃用户，
          其中 {sortedSummaries.filter(s => s.hasWork).length} 人有代码提交工作
        </div>
      </div>

      <div class="summaries-grid">
        {#each sortedSummaries as summary}
          <div class="summary-card" style="border-left-color: {getWorkloadColor(summary)}">
            <div class="user-header">
              <div class="user-info">
                <h4 
                  class="user-name clickable" 
                  on:click={() => openUserProfile(summary.username)}
                  title="点击访问GitLab个人页面"
                >
                  {summary.userName}
                </h4>
                <span class="username">@{summary.username}</span>
                <span class="user-email">{summary.userEmail}</span>
              </div>
              <div class="work-status" style="color: {getWorkloadColor(summary)}">
                {summary.hasWork ? '📝 有工作' : '😴 无提交'}
              </div>
            </div>

            {#if summary.hasWork}
              <div class="work-stats">
                <div class="stat">
                  <span class="stat-label">提交次数:</span>
                  <span class="stat-value">{summary.commitCount}</span>
                </div>
                <div class="stat">
                  <span class="stat-label">涉及项目:</span>
                  <span class="stat-value">{summary.projectCount}个</span>
                </div>
                <div class="stat">
                  <span class="stat-label">代码变更:</span>
                  <span class="stat-value">
                    <span class="additions">+{summary.additions}</span>
                    <span class="deletions">-{summary.deletions}</span>
                  </span>
                </div>
              </div>

              <!-- 涉及的项目 -->
              {#if summary.projects && summary.projects.length > 0}
                <div class="projects-section">
                  <h5>💼 涉及项目</h5>
                  <div class="projects-list">
                    {#each summary.projects.slice(0, 3) as project}
                      <span class="project-tag">{project}</span>
                    {/each}
                    {#if summary.projects.length > 3}
                      <span class="project-more">+{summary.projects.length - 3}个</span>
                    {/if}
                  </div>
                </div>
              {/if}

              <!-- AI分析结果 -->
              <div class="analysis">
                <h5>🤖 工作分析</h5>
                <div class="analysis-content">
                  {summary.analysis}
                </div>
              </div>

              <!-- 提交记录详情 -->
              <details class="commits-detail">
                <summary>查看提交详情 ({summary.commitCount || 0}个)</summary>
                <div class="commits-list">
                  {#each (summary.commits || []) as commit}
                    <div class="commit-item">
                      <div class="commit-header">
                        <code 
                          class="commit-id clickable" 
                          on:click={() => openCommitLink(commit.webUrl)}
                          title="点击查看提交详情"
                        >
                          {commit.shortId || commit.id?.substring(0, 8) || 'unknown'}
                        </code>
                        <span class="commit-title">{formatCommitTitle(commit.title)}</span>
                      </div>
                      <div class="commit-project">{commit.projectName || '未知项目'}</div>
                      {#if commit.stats}
                        <div class="commit-stats">
                          <span class="additions">+{commit.stats.additions || 0}</span>
                          <span class="deletions">-{commit.stats.deletions || 0}</span>
                        </div>
                      {/if}
                      {#if commit.message && commit.message !== commit.title}
                        <div class="commit-message">{commit.message}</div>
                      {/if}
                    </div>
                  {/each}
                </div>
              </details>
            {:else}
              <div class="no-work">
                <p>📭 该用户在 {targetDate} 没有代码提交记录</p>
              </div>
            {/if}
          </div>
        {/each}
      </div>
    </div>
  {/if}
</div>

<style>
  .gitlab-analyzer {
    max-width: 800px;
    margin: 0 auto;
    padding: 20px;
  }

  .header {
    text-align: center;
    margin-bottom: 30px;
  }

  .header h2 {
    color: #2c3e50;
    margin-bottom: 8px;
  }

  .header p {
    color: #666;
    margin: 0;
  }

  .config-section {
    background: #ffffff;
    border-radius: 8px;
    padding: 20px;
    margin-bottom: 20px;
    border: 1px solid #e9ecef;
  }

  .config-section h3 {
    margin-top: 0;
    color: #2c3e50;
    margin-bottom: 16px;
  }

  .form-grid {
    display: grid;
    gap: 15px;
  }

  .form-group {
    display: flex;
    flex-direction: column;
  }

  .date-input-group {
    display: flex;
    gap: 8px;
    align-items: center;
  }

  .date-input-group .form-input {
    flex: 1;
  }

  .today-btn {
    background: #6b7280;
    color: white;
    border: none;
    padding: 12px 16px;
    border-radius: 6px;
    cursor: pointer;
    font-size: 14px;
    white-space: nowrap;
  }

  .today-btn:hover {
    background: #4b5563;
  }

  .whitelist-group .form-textarea {
    min-height: 80px;
    resize: vertical;
    line-height: 1.4;
  }

  .form-input, .form-textarea {
    padding: 12px;
    border: 1px solid #d1d5db;
    border-radius: 6px;
    background: #ffffff;
    color: #374151;
    font-size: 14px;
  }

  .form-input:focus, .form-textarea:focus {
    outline: none;
    border-color: #3b82f6;
    box-shadow: 0 0 0 2px rgba(59, 130, 246, 0.1);
  }

  small {
    color: var(--color-text-secondary);
    font-size: 12px;
    margin-top: 4px;
  }

  .analyze-btn {
    background: #3b82f6;
    color: white;
    border: none;
    padding: 12px 24px;
    border-radius: 6px;
    cursor: pointer;
    font-weight: 500;
  }

  .analyze-btn:hover {
    background: #2563eb;
  }

  .analyze-btn:disabled {
    background: #9ca3af;
    cursor: not-allowed;
  }

  .loading-info {
    background: #eff6ff;
    border: 1px solid #dbeafe;
    border-radius: 8px;
    padding: 20px;
    color: #1e40af;
    margin-bottom: 24px;
  }

  .progress-section {
    margin: 20px 0;
    padding: 15px;
    background: var(--color-bg-secondary);
    border-radius: 8px;
    border: 1px solid var(--border-color);
  }

  .progress-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 16px;
  }

  .progress-header h4 {
    margin: 0;
    color: #1e40af;
    font-size: 16px;
  }

  .progress-text {
    font-weight: 500;
    color: #3730a3;
  }

  .progress-bar {
    width: 100%;
    height: 8px;
    background: var(--color-bg-tertiary);
    border-radius: 4px;
    overflow: hidden;
    margin: 10px 0;
  }

  .progress-fill {
    height: 100%;
    background: linear-gradient(90deg, var(--color-primary), var(--color-primary-hover));
    border-radius: 4px;
    transition: width 0.3s ease;
  }

  .progress-percentage {
    font-size: 14px;
    font-weight: 600;
    color: #1e40af;
    margin-bottom: 12px;
  }

  .progress-message {
    color: #4338ca;
    font-size: 14px;
    font-style: italic;
  }

  .results-section {
    margin-top: 20px;
  }

  .results-header {
    text-align: center;
    margin-bottom: 24px;
    padding-bottom: 16px;
    border-bottom: 1px solid #e5e7eb;
  }

  .results-header h3 {
    margin: 0 0 8px 0;
    color: #2c3e50;
  }

  .date-info {
    color: #666;
    margin-bottom: 4px;
  }

  .summary-stats {
    color: #4f46e5;
    font-weight: 500;
  }

  .summaries-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(450px, 1fr));
    gap: 20px;
  }

  .summary-card {
    border: 1px solid #e5e7eb;
    border-radius: 8px;
    padding: 20px;
    border-left-width: 4px;
    background: #fafafa;
    text-align: left;
  }

  .user-header {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    margin-bottom: 16px;
  }
  
  .user-info h4 {
    margin: 0 0 4px 0;
    color: #2c3e50;
    font-size: 16px;
  }

  .user-name.clickable {
    cursor: pointer;
    color: #3b82f6;
    transition: all 0.2s ease;
  }

  .user-name.clickable:hover {
    color: #2563eb;
    text-decoration: underline;
    transform: translateY(-1px);
  }

  .username {
    color: #3b82f6;
    font-size: 13px;
    font-weight: 500;
    margin-right: 8px;
  }

  .user-email {
    color: #666;
    font-size: 12px;
  }

  .work-status {
    font-weight: 500;
    font-size: 14px;
  }

  .work-stats {
    display: flex;
    gap: 16px;
    margin-bottom: 16px;
    padding: 12px;
    background: white;
    border-radius: 6px;
    flex-wrap: wrap;
  }

  .stat {
    display: flex;
    flex-direction: column;
    align-items: center;
    min-width: 80px;
  }

  .stat-label {
    font-size: 11px;
    color: #666;
    margin-bottom: 4px;
  }

  .stat-value {
    font-weight: 600;
    color: #2c3e50;
    font-size: 14px;
  }

  .additions {
    color: #059669;
    margin-right: 8px;
  }

  .deletions {
    color: #dc2626;
  }

  .projects-section {
    margin-bottom: 16px;
  }

  .projects-section h5 {
    margin: 0 0 8px 0;
    color: #2c3e50;
    font-size: 13px;
  }

  .projects-list {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .project-tag {
    background: #e0e7ff;
    color: #3730a3;
    padding: 2px 8px;
    border-radius: 12px;
    font-size: 11px;
    font-weight: 500;
  }

  .project-more {
    color: #6b7280;
    font-size: 11px;
    font-style: italic;
  }

  .analysis {
    margin-bottom: 16px;
  }

  .analysis h5 {
    margin: 0 0 8px 0;
    color: #2c3e50;
    font-size: 13px;
  }

  .analysis-content {
    background: white;
    padding: 12px;
    border-radius: 6px;
    border-left: 3px solid #3b82f6;
    font-size: 13px;
    line-height: 1.5;
    white-space: pre-line;
  }

  .commits-detail {
    margin-top: 16px;
  }

  .commits-detail summary {
    cursor: pointer;
    color: #3b82f6;
    font-weight: 500;
    margin-bottom: 8px;
    font-size: 13px;
  }

  .commits-list {
    max-height: 300px;
    overflow-y: auto;
    background: white;
    border-radius: 6px;
    padding: 8px;
  }

  .commit-item {
    padding: 8px;
    border-bottom: 1px solid #f3f4f6;
    font-size: 12px;
  }

  .commit-item:last-child {
    border-bottom: none;
  }

  .commit-header {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 4px;
  }

  .commit-id {
    background: #f3f4f6;
    padding: 2px 6px;
    border-radius: 4px;
    font-family: 'Courier New', monospace;
    font-size: 10px;
  }

  .commit-title {
    flex: 1;
    color: #2c3e50;
  }

  .commit-project {
    color: #6366f1;
    font-size: 11px;
    margin-bottom: 4px;
    font-weight: 500;
  }

  .commit-stats {
    font-size: 10px;
    margin-left: 8px;
  }

  .commit-message {
    color: #666;
    font-size: 11px;
    margin-top: 4px;
    padding-left: 8px;
  }

  .no-work {
    text-align: center;
    padding: 20px;
    color: #666;
  }

  .no-work p {
    margin: 0;
  }
</style> 