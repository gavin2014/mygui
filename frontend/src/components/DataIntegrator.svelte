<script>
  import { onMount, onDestroy } from 'svelte';
  import { EventsOn } from '../../wailsjs/runtime/runtime.js';
  import { 
    ConnectDatabase, 
    TestConnection, 
    ProcessSQLFiles, 
    GetProcessedDataStats,
    GetCurrentTask,
    IsProcessing,
    CancelCurrentTask,
    PauseCurrentTask,
    GetPendingTasks,
    ResumeTask,
    GetProcessConfig,
    SetProcessConfig,
    GetRecommendedConfig
  } from '../../wailsjs/go/dataintegrator/DataIntegratorService.js';

  // 数据库配置
  let dbConfig = {
    host: 'localhost',
    port: '5432',
    dbname: 'dataintegration',
    user: 'postgres',
    password: ''
  };

  // 状态变量
  let isConnected = false;
  let isProcessing = false;
  let folderPath = '';
  let currentTask = null;
  let stats = null;
  let showTaskHistory = false;
  let pendingTasks = [];
  let showPendingTasks = false;

  // 任务状态监听
  let taskUpdateListener = null;
  let progressListener = null;

  // 获取当前任务状态
  async function loadCurrentTask() {
    try {
      const task = await GetCurrentTask();
      if (task) {
        currentTask = task;
        isProcessing = await IsProcessing();
        
        // 如果有正在运行的任务，显示任务详情
        if (isProcessing) {
          showTaskHistory = true;
        }
      }
    } catch (error) {
      console.log('获取当前任务失败:', error);
    }
  }

  // 获取待恢复任务列表
  async function loadPendingTasks() {
    try {
      pendingTasks = await GetPendingTasks();
    } catch (error) {
      console.log('获取待恢复任务失败:', error);
      pendingTasks = [];
    }
  }

  // 测试数据库连接
  async function testConnection() {
    try {
      await TestConnection(dbConfig.host, dbConfig.port, dbConfig.dbname, dbConfig.user, dbConfig.password);
      alert('数据库连接测试成功！');
    } catch (error) {
      alert(`数据库连接测试失败: ${error}`);
    }
  }

  // 连接数据库
  async function connectDatabase() {
    try {
      await ConnectDatabase(dbConfig.host, dbConfig.port, dbConfig.dbname, dbConfig.user, dbConfig.password);
      isConnected = true;
      await loadStats();
      await loadPendingTasks();
    } catch (error) {
      alert(`数据库连接失败: ${error}`);
    }
  }

  // 选择文件夹
  function selectFolder() {
    const input = document.createElement('input');
    input.type = 'file';
    input.webkitdirectory = true;
    input.onchange = (e) => {
      const target = e.target;
      if (target && target.files && target.files.length > 0) {
        folderPath = target.files[0].webkitRelativePath.split('/')[0];
      }
    };
    input.click();
  }

  // 开始处理数据
  async function startProcessing() {
    if (!isConnected) {
      alert('请先连接数据库');
      return;
    }
    
    if (!folderPath) {
      alert('请选择包含压缩文件的文件夹');
      return;
    }

    try {
      const dbConfigForTask = {
        host: dbConfig.host,
        port: dbConfig.port,
        database: dbConfig.dbname,
        user: dbConfig.user,
        password: dbConfig.password
      };
      
      await ProcessSQLFiles(folderPath, dbConfigForTask);
      
      // 开始处理后，显示任务详情
      showTaskHistory = true;
      await loadCurrentTask();
      await loadPendingTasks();
      
    } catch (error) {
      alert(`启动处理失败: ${error}`);
    }
  }

  // 暂停当前任务
  async function pauseTask() {
    if (confirm('确定要暂停当前任务吗？可以稍后恢复继续处理。')) {
      try {
        await PauseCurrentTask();
        await loadCurrentTask();
        await loadPendingTasks();
      } catch (error) {
        alert(`暂停任务失败: ${error}`);
      }
    }
  }

  // 取消当前任务
  async function cancelTask() {
    if (confirm('确定要取消当前任务吗？已处理的数据将保留。')) {
      try {
        await CancelCurrentTask();
        await loadCurrentTask();
        await loadPendingTasks();
      } catch (error) {
        alert(`取消任务失败: ${error}`);
      }
    }
  }

  // 恢复任务
  async function resumeTask(taskId) {
    if (confirm('确定要恢复这个任务吗？')) {
      try {
        await ResumeTask(taskId);
        showTaskHistory = true;
        await loadCurrentTask();
        await loadPendingTasks();
      } catch (error) {
        alert(`恢复任务失败: ${error}`);
      }
    }
  }

  // 加载统计信息
  async function loadStats() {
    if (!isConnected) return;
    
    try {
      stats = await GetProcessedDataStats();
    } catch (error) {
      console.log('获取统计信息失败:', error);
    }
  }

  // 格式化时间
  function formatDuration(startTime, endTime) {
    const start = new Date(startTime);
    const end = endTime ? new Date(endTime) : new Date();
    const duration = Math.floor((end - start) / 1000);
    
    const hours = Math.floor(duration / 3600);
    const minutes = Math.floor((duration % 3600) / 60);
    const seconds = duration % 60;
    
    if (hours > 0) {
      return `${hours}小时${minutes}分钟${seconds}秒`;
    } else if (minutes > 0) {
      return `${minutes}分钟${seconds}秒`;
    } else {
      return `${seconds}秒`;
    }
  }

  // 获取状态显示文本
  function getStatusText(status) {
    switch (status) {
      case 'running': return '运行中';
      case 'completed': return '已完成';
      case 'failed': return '失败';
      case 'cancelled': return '已取消';
      case 'paused': return '已暂停';
      default: return status;
    }
  }

  // 获取状态颜色
  function getStatusColor(status) {
    switch (status) {
      case 'running': return '#007bff';
      case 'completed': return '#28a745';
      case 'failed': return '#dc3545';
      case 'cancelled': return '#6c757d';
      case 'paused': return '#ffc107';
      default: return '#6c757d';
    }
  }

  // 监听事件
  onMount(async () => {
    // 监听任务更新事件
    taskUpdateListener = EventsOn('data-integration-task-update', (task) => {
      currentTask = task;
      isProcessing = task.status === 'running';
      
      // 任务完成后刷新统计信息
      if (task.status === 'completed') {
        loadStats();
      }
    });

    // 监听旧的进度事件（兼容性）
    progressListener = EventsOn('data-integration-progress', (progressData) => {
      if (currentTask) {
        currentTask.progress = progressData;
        currentTask = { ...currentTask }; // 触发响应式更新
      }
    });

    // 初始加载
    await loadCurrentTask();
    await loadStats();
  });

  onDestroy(() => {
    // 清理事件监听
    if (taskUpdateListener) {
      taskUpdateListener();
    }
    if (progressListener) {
      progressListener();
    }
  });
</script>

<div class="data-integrator">
  <h2>数据汇聚工具</h2>
  
  <!-- 数据库配置区域 -->
  <div class="config-section">
    <h3>数据库配置</h3>
    <div class="config-grid">
      <div class="config-item">
        <input 
          type="text" 
          bind:value={dbConfig.host} 
          placeholder="数据库主机 (localhost)"
          disabled={isConnected}
        />
      </div>
      <div class="config-item">
        <input 
          type="text" 
          bind:value={dbConfig.port} 
          placeholder="端口 (5432)"
          disabled={isConnected}
        />
      </div>
      <div class="config-item">
        <input 
          type="text" 
          bind:value={dbConfig.dbname} 
          placeholder="数据库名称"
          disabled={isConnected}
        />
      </div>
      <div class="config-item">
        <input 
          type="text" 
          bind:value={dbConfig.user} 
          placeholder="用户名"
          disabled={isConnected}
        />
      </div>
      <div class="config-item">
        <input 
          type="password" 
          bind:value={dbConfig.password} 
          placeholder="密码"
          disabled={isConnected}
        />
      </div>
    </div>
    
    <div class="config-buttons">
      <button on:click={testConnection} disabled={isConnected}>测试连接</button>
      <button on:click={connectDatabase} disabled={isConnected}>连接数据库</button>
      {#if isConnected}
        <span class="status-connected">✅ 已连接</span>
      {/if}
    </div>
  </div>

  <!-- 文件处理区域 -->
  <div class="process-section">
    <h3>SQL文件数据处理</h3>
    <div class="process-description">
      <p>递归扫描目录中的所有SQL文件，通过表名特征自动识别项目类型：</p>
      <ul>
        <li><strong>销售类型：</strong> sales、orders、payment、transaction等表</li>
        <li><strong>用户类型：</strong> users、customers、accounts、profiles等表</li>
        <li><strong>产品类型：</strong> products、inventory、catalog、goods等表</li>
        <li><strong>日志类型：</strong> logs、events、audit、history等表</li>
        <li><strong>其他类型：</strong> 不匹配上述特征的表</li>
      </ul>
      <p><strong>注意：</strong>请确保SQL文件已经解压并放在文件夹中，系统会自动递归扫描所有子目录。</p>
    </div>
    
    <div class="file-selection">
      <button on:click={selectFolder} disabled={isProcessing}>选择包含SQL文件的文件夹</button>
      {#if folderPath}
        <span class="selected-path">已选择: {folderPath}</span>
      {/if}
    </div>
    
    <div class="process-controls">
      <button 
        class="process-button" 
        on:click={startProcessing} 
        disabled={!isConnected || isProcessing || !folderPath}
      >
        {isProcessing ? 'SQL解析处理中...' : '开始SQL数据汇聚'}
      </button>
      
      {#if isProcessing}
        <button class="pause-button" on:click={pauseTask}>
          暂停任务
        </button>
        <button class="cancel-button" on:click={cancelTask}>
          取消任务
        </button>
      {/if}
      
      {#if currentTask && !isProcessing}
        <button class="toggle-history" on:click={() => showTaskHistory = !showTaskHistory}>
          {showTaskHistory ? '隐藏' : '显示'}任务详情
        </button>
      {/if}
      
      {#if pendingTasks.length > 0}
        <button class="toggle-pending" on:click={() => showPendingTasks = !showPendingTasks}>
          {showPendingTasks ? '隐藏' : '显示'}待恢复任务 ({pendingTasks.length})
        </button>
      {/if}
    </div>
  </div>

  <!-- 当前任务状态 -->
  {#if currentTask}
    <div class="task-status-section">
      <h3>
        任务状态 
        <span class="task-status" style="color: {getStatusColor(currentTask.status)}">
          {getStatusText(currentTask.status)}
        </span>
      </h3>
      
      <div class="task-info">
        <div class="task-meta">
          <div class="meta-item">
            <span class="meta-label">任务ID:</span>
            <span class="meta-value">{currentTask.id}</span>
          </div>
          <div class="meta-item">
            <span class="meta-label">开始时间:</span>
            <span class="meta-value">{new Date(currentTask.startTime).toLocaleString()}</span>
          </div>
          <div class="meta-item">
            <span class="meta-label">运行时长:</span>
            <span class="meta-value">{formatDuration(currentTask.startTime, currentTask.endTime)}</span>
          </div>
          {#if currentTask.endTime}
            <div class="meta-item">
              <span class="meta-label">结束时间:</span>
              <span class="meta-value">{new Date(currentTask.endTime).toLocaleString()}</span>
            </div>
          {/if}
        </div>

        <!-- 进度显示 -->
        {#if currentTask.status === 'running' || currentTask.progress.progress > 0}
          <div class="progress-info">
            <div class="progress-stage">当前阶段: {currentTask.progress.stage}</div>
            <div class="progress-message">{currentTask.progress.message}</div>
            {#if currentTask.progress.currentFile}
              <div class="current-file">当前文件: {currentTask.progress.currentFile}</div>
            {/if}
            {#if currentTask.progress.totalFiles > 0}
              <div class="file-count">
                文件进度: {currentTask.progress.processedFiles} / {currentTask.progress.totalFiles}
              </div>
            {/if}
          </div>
          
          <div class="progress-bar-container">
            <div class="progress-bar" style="width: {currentTask.progress.progress}%"></div>
            <span class="progress-text">{Math.round(currentTask.progress.progress)}%</span>
          </div>
        {/if}

        <!-- 任务统计 -->
        {#if currentTask.stats}
          <div class="task-stats">
            <h4>任务统计</h4>
            <div class="stats-grid">
              <div class="stat-item">
                <div class="stat-label">处理文件</div>
                <div class="stat-value">{currentTask.stats.filesCount}</div>
              </div>
              <div class="stat-item">
                <div class="stat-label">总记录数</div>
                <div class="stat-value">{currentTask.stats.totalRecords.toLocaleString()}</div>
              </div>
              <div class="stat-item">
                <div class="stat-label">处理时长</div>
                <div class="stat-value">{Math.round(currentTask.stats.processTime / 1000000000)}秒</div>
              </div>
            </div>
          </div>
        {/if}
      </div>
    </div>
  {/if}

  <!-- 待恢复任务列表 -->
  {#if showPendingTasks && pendingTasks.length > 0}
    <div class="pending-tasks-section">
      <h3>待恢复任务</h3>
      <div class="pending-tasks-list">
        {#each pendingTasks as task}
          <div class="pending-task-item">
            <div class="pending-task-info">
              <div class="pending-task-meta">
                <div class="meta-item">
                  <span class="meta-label">任务ID:</span>
                  <span class="meta-value">{task.id}</span>
                </div>
                <div class="meta-item">
                  <span class="meta-label">文件夹:</span>
                  <span class="meta-value">{task.folderPath}</span>
                </div>
                <div class="meta-item">
                  <span class="meta-label">状态:</span>
                  <span class="meta-value task-status" style="color: {getStatusColor(task.status)}">
                    {getStatusText(task.status)}
                  </span>
                </div>
                <div class="meta-item">
                  <span class="meta-label">进度:</span>
                  <span class="meta-value">
                    {task.currentFileIndex} / {task.allFiles.length} 文件
                    ({Math.round((task.currentFileIndex / task.allFiles.length) * 100)}%)
                  </span>
                </div>
                <div class="meta-item">
                  <span class="meta-label">暂停时间:</span>
                  <span class="meta-value">{new Date(task.startTime).toLocaleString()}</span>
                </div>
              </div>
            </div>
            <div class="pending-task-actions">
              <button class="resume-button" on:click={() => resumeTask(task.id)}>
                恢复任务
              </button>
            </div>
          </div>
        {/each}
      </div>
    </div>
  {/if}

  <!-- 任务日志 -->
  {#if currentTask && showTaskHistory && currentTask.logs && currentTask.logs.length > 0}
    <div class="logs-section">
      <h3>任务日志</h3>
      <div class="logs-container">
        {#each currentTask.logs.slice(-100) as log}
          <div class="log-item log-{log.type}">
            <span class="log-time">{new Date(log.timestamp).toLocaleTimeString()}</span>
            <span class="log-message">{log.message}</span>
          </div>
        {/each}
      </div>
    </div>
  {/if}

  <!-- 数据库统计信息 -->
  {#if stats}
    <div class="stats-section">
      <h3>数据库统计</h3>
      <div class="stats-grid">
        <div class="stat-item">
          <div class="stat-label">总记录数</div>
          <div class="stat-value">{stats.total_records.toLocaleString()}</div>
        </div>
        
        {#if stats.type_stats}
          {#each Object.entries(stats.type_stats) as [type, count]}
            <div class="stat-item">
              <div class="stat-label">{type}</div>
              <div class="stat-value">{count.toLocaleString()}</div>
            </div>
          {/each}
        {/if}
      </div>
      
      <button on:click={loadStats} class="refresh-stats">刷新统计</button>
    </div>
  {/if}
</div>

<style>
  .data-integrator {
    padding: 20px;
    max-width: 1200px;
    margin: 0 auto;
  }

  h2 {
    color: #333;
    margin-bottom: 30px;
    text-align: center;
  }

  h3 {
    color: #555;
    margin-bottom: 15px;
    border-bottom: 2px solid #e0e0e0;
    padding-bottom: 5px;
    display: flex;
    align-items: center;
    gap: 10px;
  }

  h4 {
    color: #666;
    margin: 15px 0 10px 0;
    font-size: 16px;
  }

  .config-section, .process-section, .task-status-section, .stats-section, .logs-section {
    background: white;
    border: 1px solid #ddd;
    border-radius: 8px;
    padding: 20px;
    margin-bottom: 20px;
  }

  .config-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 10px;
    margin-bottom: 15px;
  }

  .config-item input {
    width: 100%;
    padding: 8px 12px;
    border: 1px solid #ccc;
    border-radius: 4px;
    font-size: 14px;
  }

  .config-item input:disabled {
    background-color: #f5f5f5;
    color: #666;
  }

  .config-buttons {
    display: flex;
    gap: 10px;
    align-items: center;
  }

  .status-connected {
    color: #28a745;
    font-weight: bold;
  }

  .file-selection {
    display: flex;
    gap: 15px;
    align-items: center;
    margin-bottom: 15px;
  }

  .selected-path {
    color: #666;
    font-style: italic;
  }

  .process-controls {
    display: flex;
    gap: 10px;
    align-items: center;
  }

  .process-button {
    background: #007bff;
    color: white;
    border: none;
    padding: 12px 24px;
    border-radius: 6px;
    font-size: 16px;
    cursor: pointer;
    font-weight: bold;
  }

  .process-button:hover:not(:disabled) {
    background: #0056b3;
  }

  .process-button:disabled {
    background: #6c757d;
    cursor: not-allowed;
  }

  .cancel-button {
    background: #dc3545;
    color: white;
    border: none;
    padding: 8px 16px;
    border-radius: 4px;
    cursor: pointer;
  }

  .cancel-button:hover {
    background: #c82333;
  }

  .toggle-history {
    background: #6c757d;
    color: white;
    border: none;
    padding: 8px 16px;
    border-radius: 4px;
    cursor: pointer;
  }

  .toggle-history:hover {
    background: #5a6268;
  }

  .pause-button {
    background: #ffc107;
    color: #212529;
    border: none;
    padding: 8px 16px;
    border-radius: 4px;
    cursor: pointer;
    margin-right: 8px;
  }

  .pause-button:hover {
    background: #e0a800;
  }

  .toggle-pending {
    background: #17a2b8;
    color: white;
    border: none;
    padding: 8px 16px;
    border-radius: 4px;
    cursor: pointer;
  }

  .toggle-pending:hover {
    background: #138496;
  }

  .pending-tasks-section {
    margin-top: 20px;
    border: 1px solid #e9ecef;
    border-radius: 6px;
    padding: 20px;
    background: #f8f9fa;
  }

  .pending-tasks-list {
    display: flex;
    flex-direction: column;
    gap: 15px;
  }

  .pending-task-item {
    border: 1px solid #dee2e6;
    border-radius: 6px;
    padding: 15px;
    background: white;
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .pending-task-info {
    flex: 1;
  }

  .pending-task-meta {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 10px;
  }

  .pending-task-actions {
    margin-left: 15px;
  }

  .resume-button {
    background: #28a745;
    color: white;
    border: none;
    padding: 10px 20px;
    border-radius: 4px;
    cursor: pointer;
    font-weight: bold;
  }

  .resume-button:hover {
    background: #218838;
  }

  .task-status {
    font-weight: bold;
    font-size: 14px;
  }

  .task-info {
    border: 1px solid #e9ecef;
    border-radius: 6px;
    padding: 15px;
    background: #f8f9fa;
  }

  .task-meta {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 10px;
    margin-bottom: 15px;
  }

  .meta-item {
    display: flex;
    flex-direction: column;
    gap: 3px;
  }

  .meta-label {
    font-size: 12px;
    color: #6c757d;
    font-weight: bold;
  }

  .meta-value {
    font-size: 14px;
    color: #333;
  }

  .progress-info {
    margin-bottom: 15px;
  }

  .progress-stage {
    font-weight: bold;
    color: #007bff;
    margin-bottom: 5px;
  }

  .progress-message {
    color: #666;
    margin-bottom: 5px;
  }

  .current-file {
    color: #28a745;
    font-family: monospace;
    margin-bottom: 5px;
  }

  .file-count {
    color: #6c757d;
  }

  .progress-bar-container {
    position: relative;
    background: #e9ecef;
    border-radius: 10px;
    height: 25px;
    overflow: hidden;
    margin-bottom: 15px;
  }

  .progress-bar {
    height: 100%;
    background: linear-gradient(90deg, #28a745, #20c997);
    transition: width 0.3s ease;
    border-radius: 10px;
  }

  .progress-text {
    position: absolute;
    top: 50%;
    left: 50%;
    transform: translate(-50%, -50%);
    font-weight: bold;
    color: #333;
    font-size: 14px;
  }

  .task-stats {
    border-top: 1px solid #e9ecef;
    padding-top: 15px;
  }

  .stats-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
    gap: 15px;
    margin-bottom: 15px;
  }

  .stat-item {
    text-align: center;
    padding: 15px;
    background: #f8f9fa;
    border-radius: 6px;
    border: 1px solid #e9ecef;
  }

  .stat-label {
    font-size: 12px;
    color: #6c757d;
    margin-bottom: 5px;
    text-transform: uppercase;
    font-weight: bold;
  }

  .stat-value {
    font-size: 24px;
    font-weight: bold;
    color: #007bff;
  }

  .refresh-stats {
    background: #28a745;
    color: white;
    border: none;
    padding: 8px 16px;
    border-radius: 4px;
    cursor: pointer;
  }

  .refresh-stats:hover {
    background: #218838;
  }

  .logs-container {
    max-height: 300px;
    overflow-y: auto;
    border: 1px solid #e9ecef;
    border-radius: 4px;
    padding: 10px;
    background: #f8f9fa;
  }

  .log-item {
    display: flex;
    gap: 10px;
    padding: 5px 0;
    border-bottom: 1px solid #e9ecef;
    font-family: monospace;
    font-size: 12px;
  }

  .log-item:last-child {
    border-bottom: none;
  }

  .log-time {
    color: #6c757d;
    min-width: 80px;
  }

  .log-message {
    flex: 1;
  }

  .log-info .log-message {
    color: #333;
  }

  .log-success .log-message {
    color: #28a745;
  }

  .log-error .log-message {
    color: #dc3545;
  }

  .log-warning .log-message {
    color: #ffc107;
  }

  button {
    background: #6c757d;
    color: white;
    border: none;
    padding: 8px 16px;
    border-radius: 4px;
    cursor: pointer;
    font-size: 14px;
  }

  button:hover:not(:disabled) {
    background: #5a6268;
  }

  button:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .process-description {
    background: #f8f9fa;
    border: 1px solid #e9ecef;
    border-radius: 6px;
    padding: 15px;
    margin-bottom: 20px;
    text-align: left;
  }

  .process-description p {
    margin: 0 0 10px 0;
    color: #495057;
    font-weight: 500;
  }

  .process-description ul {
    margin: 0;
    padding-left: 20px;
    color: #666;
  }

  .process-description li {
    margin-bottom: 8px;
    font-size: 14px;
  }

  .process-description strong {
    color: #333;
  }
</style> 