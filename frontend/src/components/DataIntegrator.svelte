<script>
  import { onMount, onDestroy } from 'svelte';
  import { EventsOn } from '../../wailsjs/runtime/runtime.js';
  import { 
    TestConnection,
    AnalyzeSQLFiles,
    GetDatabaseList,
    ImportTablesToDatabase,
    GetCurrentTask,
    IsProcessing,
    CancelCurrentTask,
    SelectDirectory
  } from '../../wailsjs/go/dataintegrator/DataIntegratorService.js';

  // 工作流程步骤
  let currentStep = 1; // 1: 选择文件, 2: 分析表结构, 3: 选择数据库, 4: 配置导入, 5: 执行导入

  // 数据库连接配置
  let dbConfig = {
    host: 'localhost',
    port: '5432',
    user: 'postgres',
    password: ''
  };

  // 状态变量
  let folderPath = '';
  let tables = [];
  let databases = [];
  let selectedDatabase = '';
  let tableMappings = [];
  let overwriteMode = 'skip'; // skip, replace, append
  let isAnalyzing = false;
  let isLoadingDatabases = false;
  let isImporting = false;
  let currentTask = null;

  // 任务监听
  let taskUpdateListener = null;

  // 步骤1: 选择文件夹
  async function selectFolder() {
    try {
      const selectedPath = await SelectDirectory();
      if (selectedPath) {
        folderPath = selectedPath;
      }
    } catch (error) {
      console.error('选择目录失败:', error);
      alert(`选择目录失败: ${error}`);
    }
  }

  // 步骤2: 分析SQL文件
  async function analyzeFiles() {
    if (!folderPath) {
      alert('请先选择包含SQL文件的文件夹');
      return;
    }

    isAnalyzing = true;
    try {
      tables = await AnalyzeSQLFiles(folderPath);
      if (tables == null) {
        alert('分析失败，请检查文件夹中是否存在有效的SQL文件');
        return;
      }
      if (tables.length === 0) {
        alert('未在文件夹中找到有效的SQL表结构');
        return;
      }
      currentStep = 3; // 进入选择数据库步骤
    } catch (error) {
      alert(`分析SQL文件失败: ${error}`);
    } finally {
      isAnalyzing = false;
    }
  }

  // 步骤3: 测试连接并获取数据库列表
  async function loadDatabases() {
    if (!dbConfig.host || !dbConfig.port || !dbConfig.user || !dbConfig.password) {
      alert('请填写完整的数据库连接信息');
      return;
    }

    isLoadingDatabases = true;
    try {
      // 先测试连接
      await TestConnection(dbConfig.host, dbConfig.port, 'postgres', dbConfig.user, dbConfig.password);
      
      // 获取数据库列表
      databases = await GetDatabaseList(dbConfig.host, dbConfig.port, dbConfig.user, dbConfig.password);
      
      if (databases.length === 0) {
        alert('未找到可用的数据库');
        return;
      }
    } catch (error) {
      alert(`连接数据库失败: ${error}`);
    } finally {
      isLoadingDatabases = false;
    }
  }

  // 步骤4: 配置表映射
  function configureMapping() {
    if (!selectedDatabase) {
      alert('请选择目标数据库');
      return;
    }

    // 名称计数器：记录每个表名出现的次数
    const nameCount = {};

    // 初始化表映射配置，并为 targetTable 添加序号
    tableMappings = tables.map(table => {
      const baseName = table.name;
      nameCount[baseName] = (nameCount[baseName] || 0) + 1;
      const numberedName = `${baseName}_${nameCount[baseName]}`;

      return {
        sourceTable: baseName,
        targetTable: numberedName, // 添加序号后的目标表名
        selected: true,
        sourceFile: table.fileName
      };
    });

    currentStep = 4;
  }

  // 更新表映射
  function updateTableMapping(index, field, value) {
    tableMappings[index][field] = value;
    tableMappings = [...tableMappings]; // 触发响应式更新
  }

  // 全选/取消全选
  function toggleAllTables(selected) {
    tableMappings = tableMappings.map(mapping => ({
      ...mapping,
      selected: selected
    }));
  }

  // 步骤5: 执行导入
  async function startImport() {
    const selectedMappings = tableMappings.filter(mapping => mapping.selected);
    if (selectedMappings.length === 0) {
      alert('请至少选择一个表进行导入');
      return;
    }

    const importConfig = {
      targetDatabase: selectedDatabase,
      tableMappings: tableMappings,
      overwriteMode: overwriteMode
    };

    try {
      await ImportTablesToDatabase(folderPath, importConfig, dbConfig);
      currentStep = 5; // 进入导入监控步骤
      await loadCurrentTask();
    } catch (error) {
      alert(`启动导入失败: ${error}`);
    }
  }

  // 获取当前任务状态
  async function loadCurrentTask() {
    try {
      const task = await GetCurrentTask();
      if (task) {
        currentTask = task;
        isImporting = await IsProcessing();
      }
    } catch (error) {
      console.log('获取当前任务失败:', error);
    }
  }

  // 取消导入任务
  async function cancelImport() {
    if (confirm('确定要取消导入任务吗？')) {
      try {
        await CancelCurrentTask();
        await loadCurrentTask();
      } catch (error) {
        alert(`取消任务失败: ${error}`);
      }
    }
  }

  // 重新开始
  function restart() {
    currentStep = 1;
    folderPath = '';
    tables = [];
    databases = [];
    selectedDatabase = '';
    tableMappings = [];
    currentTask = null;
    isImporting = false;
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
      default: return '#6c757d';
    }
  }

  // 监听事件
  onMount(async () => {
    // 监听任务更新事件
    taskUpdateListener = EventsOn('data-integration-task-update', (task) => {
      currentTask = task;
      isImporting = task.status === 'running';
    });

    // 初始加载
    await loadCurrentTask();
    if (isImporting) {
      currentStep = 5; // 如果有正在运行的导入任务，直接跳转到监控页面
    }
  });

  onDestroy(() => {
    // 清理事件监听
    if (taskUpdateListener) {
      taskUpdateListener();
    }
  });
</script>

<div class="data-integrator">
  <h2>SQL表导入工具</h2>
  
  <!-- 进度条 -->
  <div class="progress-steps">
    <div class="step" class:active={currentStep >= 1} class:completed={currentStep > 1}>
      <div class="step-number">1</div>
      <div class="step-title">选择SQL文件</div>
    </div>
    <div class="step" class:active={currentStep >= 2} class:completed={currentStep > 2}>
      <div class="step-number">2</div>
      <div class="step-title">分析表结构</div>
    </div>
    <div class="step" class:active={currentStep >= 3} class:completed={currentStep > 3}>
      <div class="step-number">3</div>
      <div class="step-title">选择数据库</div>
    </div>
    <div class="step" class:active={currentStep >= 4} class:completed={currentStep > 4}>
      <div class="step-number">4</div>
      <div class="step-title">配置导入</div>
    </div>
    <div class="step" class:active={currentStep >= 5}>
      <div class="step-number">5</div>
      <div class="step-title">执行导入</div>
    </div>
  </div>

  <!-- 步骤1: 选择SQL文件 -->
  {#if currentStep === 1}
    <div class="step-content">
      <h3>选择包含SQL文件的文件夹</h3>
      <p>请选择包含CREATE TABLE和INSERT语句的SQL文件所在的文件夹。系统会递归扫描所有子目录中的.sql文件。</p>
      
      <div class="file-selection">
        <div class="selection-options">
          <button on:click={selectFolder} class="primary-button">选择文件夹</button>
          <span class="option-divider">或</span>
          <div class="manual-input">
            <label>手动输入路径:</label>
            <input 
              type="text" 
              bind:value={folderPath} 
              placeholder="例如: ./example.sql"
              class="path-input"
            />
          </div>
        </div>
        {#if folderPath}
          <div class="selected-path">当前路径: {folderPath}</div>
        {/if}
      </div>

      <div class="step-actions">
        <button 
          on:click={analyzeFiles} 
          disabled={!folderPath || isAnalyzing}
          class="primary-button"
        >
          {isAnalyzing ? '分析中...' : '分析SQL文件'}
        </button>
      </div>
    </div>
  {/if}

  <!-- 步骤2: 分析结果展示 -->
  {#if currentStep === 2}
    <div class="step-content">
      <h3>SQL文件分析中...</h3>
      <div class="loading">
        <div class="spinner"></div>
        <p>正在分析SQL文件中的表结构，请稍候...</p>
      </div>
    </div>
  {/if}

  <!-- 步骤3: 选择数据库 -->
  {#if currentStep === 3}
    <div class="step-content">
      <h3>数据库连接配置</h3>
      
      <!-- 分析结果摘要 -->
      <div class="analysis-summary">
        <h4>分析结果</h4>
        <p>在文件夹 <code>{folderPath}</code> 中找到 <strong>{tables.length}</strong> 个表：</p>
        <div class="table-list">
                     {#each tables as table}
             <div class="table-item">
               <div class="table-item-main">
                 <span class="table-name">{table.name}</span>
                 <span class="table-info">
                   {#if table.hasData}
                     约 {table.dataCount} 行数据
                   {/if}
                 </span>
               </div>
               <div class="table-source-file">📁 {table.fileName}</div>
             </div>
           {/each}
        </div>
      </div>

      <!-- 数据库配置 -->
      <div class="database-config">
        <h4>数据库连接信息</h4>
        <div class="config-grid">
          <div class="config-item">
            <label>主机地址:</label>
            <input type="text" bind:value={dbConfig.host} placeholder="localhost" />
          </div>
          <div class="config-item">
            <label>端口:</label>
            <input type="text" bind:value={dbConfig.port} placeholder="5432" />
          </div>
          <div class="config-item">
            <label>用户名:</label>
            <input type="text" bind:value={dbConfig.user} placeholder="postgres" />
          </div>
          <div class="config-item">
            <label>密码:</label>
            <input type="password" bind:value={dbConfig.password} placeholder="数据库密码" />
          </div>
        </div>
      </div>

      <div class="step-actions">
        <button on:click={() => currentStep = 1} class="secondary-button">上一步</button>
        <button 
          on:click={loadDatabases} 
          disabled={isLoadingDatabases}
          class="primary-button"
        >
          {isLoadingDatabases ? '连接中...' : '连接并获取数据库列表'}
        </button>
      </div>

      <!-- 数据库列表 -->
      {#if databases.length > 0}
        <div class="database-list">
          <h4>选择目标数据库</h4>
          <div class="database-options">
            {#each databases as database}
              <label class="database-option">
                <input 
                  type="radio" 
                  bind:group={selectedDatabase} 
                  value={database.name}
                />
                <div class="database-info">
                  <div class="database-name">{database.name}</div>
                  <div class="database-details">所有者: {database.owner} · 大小: {database.size}</div>
                </div>
              </label>
            {/each}
          </div>
          
          <div class="step-actions">
            <button 
              on:click={configureMapping} 
              disabled={!selectedDatabase}
              class="primary-button"
            >
              下一步：配置表映射
            </button>
          </div>
        </div>
      {/if}
    </div>
  {/if}

  <!-- 步骤4: 配置表映射 -->
  {#if currentStep === 4}
    <div class="step-content">
      <h3>配置表映射</h3>
      <p>目标数据库: <strong>{selectedDatabase}</strong></p>

      <!-- 导入选项 -->
      <div class="import-options">
        <h4>导入选项</h4>
        <div class="option-group">
          <label>表已存在时的处理方式:</label>
          <div class="radio-group">
            <label>
              <input type="radio" bind:group={overwriteMode} value="skip" />
              跳过 (保留已存在的表)
            </label>
            <label>
              <input type="radio" bind:group={overwriteMode} value="replace" />
              替换 (删除并重新创建)
            </label>
            <label>
              <input type="radio" bind:group={overwriteMode} value="append" />
              追加 (仅追加数据，需表结构兼容)
            </label>
          </div>
        </div>
      </div>

      <!-- 表映射配置 -->
      <div class="table-mapping">
        <h4>表映射配置</h4>
        
        <div class="table-actions">
          <button on:click={() => toggleAllTables(true)} class="secondary-button">全选</button>
          <button on:click={() => toggleAllTables(false)} class="secondary-button">取消全选</button>
        </div>

        <div class="mapping-list">
          {#each tableMappings as mapping, index}
            <div class="mapping-item" class:selected={mapping.selected}>
              <div class="mapping-checkbox">
                <input 
                  type="checkbox" 
                  checked={mapping.selected}
                  on:change={(e) => updateTableMapping(index, 'selected', e.target.checked)}
                />
              </div>
                             <div class="mapping-source">
                 <div class="table-name">{mapping.sourceTable}</div>
                 <div class="table-details">
                   {#if tables[index].hasData}
                     {tables[index].dataCount} 行数据
                   {/if}
                 </div>
                 <div class="table-file">来源文件: {tables[index].fileName}</div>
               </div>
              <div class="mapping-arrow">→</div>
              <div class="mapping-target">
                <input 
                  type="text" 
                  value={mapping.targetTable}
                  on:input={(e) => updateTableMapping(index, 'targetTable', e.target.value)}
                  placeholder="目标表名"
                  disabled={!mapping.selected}
                />
              </div>
            </div>
          {/each}
        </div>
      </div>

      <div class="step-actions">
        <button on:click={() => currentStep = 3} class="secondary-button">上一步</button>
        <button 
          on:click={startImport} 
          disabled={tableMappings.filter(m => m.selected).length === 0}
          class="primary-button"
        >
          开始导入 ({tableMappings.filter(m => m.selected).length} 个表)
        </button>
      </div>
    </div>
  {/if}

  <!-- 步骤5: 执行导入 -->
  {#if currentStep === 5}
    <div class="step-content">
      <h3>导入进度</h3>
      
      {#if currentTask}
        <div class="task-status">
          <div class="task-header">
            <h4>
              任务状态: 
              <span class="status" style="color: {getStatusColor(currentTask.status)}">
                {getStatusText(currentTask.status)}
              </span>
            </h4>
            <div class="task-meta">
              <span>开始时间: {new Date(currentTask.startTime).toLocaleString()}</span>
              <span>运行时长: {formatDuration(currentTask.startTime, currentTask.endTime)}</span>
            </div>
          </div>

          <!-- 进度条 -->
          {#if currentTask.status === 'running' || currentTask.progress.progress > 0}
            <div class="progress-info">
              <div class="progress-details">
                <div class="progress-stage">阶段: {currentTask.progress.stage}</div>
                <div class="progress-message">{currentTask.progress.message}</div>
                {#if currentTask.progress.currentFile}
                  <div class="current-file">当前: {currentTask.progress.currentFile}</div>
                {/if}
                {#if currentTask.progress.totalFiles > 0}
                  <div class="file-progress">
                    进度: {currentTask.progress.processedFiles} / {currentTask.progress.totalFiles}
                  </div>
                {/if}
              </div>
              
              <div class="progress-bar-container">
                <div class="progress-bar" style="width: {currentTask.progress.progress}%"></div>
                <span class="progress-text">{Math.round(currentTask.progress.progress)}%</span>
              </div>
            </div>
          {/if}

          <!-- 任务日志 -->
          {#if currentTask.logs && currentTask.logs.length > 0}
            <div class="task-logs">
              <h5>执行日志</h5>
              <div class="logs-container">
                {#each currentTask.logs.slice(-10) as log}
                  <div class="log-item log-{log.type}">
                    <span class="log-time">{new Date(log.timestamp).toLocaleTimeString()}</span>
                    <span class="log-message">{log.message}</span>
                  </div>
                {/each}
              </div>
            </div>
          {/if}

          <!-- 操作按钮 -->
          <div class="task-actions">
            {#if currentTask.status === 'running'}
              <button on:click={cancelImport} class="danger-button">取消导入</button>
            {:else}
              <button on:click={restart} class="primary-button">重新开始</button>
            {/if}
          </div>
        </div>
      {/if}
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
    margin-bottom: 20px;
  }

  h4 {
    color: #666;
    margin: 20px 0 10px 0;
    font-size: 16px;
  }

  /* 进度步骤条 */
  .progress-steps {
    display: flex;
    justify-content: space-between;
    margin: 30px 0;
    position: relative;
  }

  .progress-steps::before {
    content: '';
    position: absolute;
    top: 20px;
    left: 10%;
    right: 10%;
    height: 2px;
    background: #e0e0e0;
    z-index: 1;
  }

  .step {
    display: flex;
    flex-direction: column;
    align-items: center;
    position: relative;
    z-index: 2;
    flex: 1;
  }

  .step-number {
    width: 40px;
    height: 40px;
    border-radius: 50%;
    background: #e0e0e0;
    color: #666;
    display: flex;
    align-items: center;
    justify-content: center;
    font-weight: bold;
    margin-bottom: 8px;
    transition: all 0.3s ease;
  }

  .step.active .step-number {
    background: #007bff;
    color: white;
  }

  .step.completed .step-number {
    background: #28a745;
    color: white;
  }

  .step-title {
    font-size: 12px;
    color: #666;
    text-align: center;
    max-width: 80px;
  }

  .step.active .step-title {
    color: #007bff;
    font-weight: bold;
  }

  .step.completed .step-title {
    color: #28a745;
  }

  /* 步骤内容 */
  .step-content {
    background: white;
    border: 1px solid #ddd;
    border-radius: 8px;
    padding: 30px;
    margin: 20px 0;
    min-height: 400px;
  }

  /* 按钮样式 */
  .primary-button {
    background: #007bff;
    color: white;
    border: none;
    padding: 12px 24px;
    border-radius: 6px;
    cursor: pointer;
    font-size: 14px;
    font-weight: 500;
    transition: background-color 0.2s;
  }

  .primary-button:hover:not(:disabled) {
    background: #0056b3;
  }

  .primary-button:disabled {
    background: #6c757d;
    cursor: not-allowed;
  }

  .secondary-button {
    background: #6c757d;
    color: white;
    border: none;
    padding: 10px 20px;
    border-radius: 6px;
    cursor: pointer;
    font-size: 14px;
    margin-right: 10px;
  }

  .secondary-button:hover {
    background: #5a6268;
  }

  .danger-button {
    background: #dc3545;
    color: white;
    border: none;
    padding: 10px 20px;
    border-radius: 6px;
    cursor: pointer;
    font-size: 14px;
  }

  .danger-button:hover {
    background: #c82333;
  }

  /* 文件选择 */
  .file-selection {
    margin: 20px 0;
  }

  .selection-options {
    display: flex;
    flex-direction: column;
    gap: 15px;
    align-items: flex-start;
  }

  .option-divider {
    align-self: center;
    color: #6c757d;
    font-weight: 500;
  }

  .manual-input {
    width: 100%;
  }

  .manual-input label {
    display: block;
    margin-bottom: 5px;
    font-weight: 500;
    color: #555;
  }

  .path-input {
    width: 100%;
    padding: 10px 12px;
    border: 1px solid #ccc;
    border-radius: 4px;
    font-size: 14px;
    font-family: 'Courier New', monospace;
  }

  .path-input:focus {
    outline: none;
    border-color: #007bff;
    box-shadow: 0 0 0 2px rgba(0, 123, 255, 0.25);
  }

  .selected-path {
    margin-top: 10px;
    padding: 10px;
    background: #f8f9fa;
    border: 1px solid #dee2e6;
    border-radius: 4px;
    color: #495057;
    font-family: 'Courier New', monospace;
    word-break: break-all;
  }

  /* 步骤操作按钮 */
  .step-actions {
    margin-top: 30px;
    display: flex;
    gap: 10px;
  }

  /* 加载动画 */
  .loading {
    display: flex;
    flex-direction: column;
    align-items: center;
    padding: 40px 20px;
  }

  .spinner {
    width: 40px;
    height: 40px;
    border: 4px solid #f3f3f3;
    border-top: 4px solid #007bff;
    border-radius: 50%;
    animation: spin 1s linear infinite;
    margin-bottom: 20px;
  }

  @keyframes spin {
    0% { transform: rotate(0deg); }
    100% { transform: rotate(360deg); }
  }

  /* 分析结果摘要 */
  .analysis-summary {
    background: #f8f9fa;
    border: 1px solid #dee2e6;
    border-radius: 6px;
    padding: 20px;
    margin: 20px 0;
  }

  .table-list {
    margin-top: 15px;
  }

     .table-item {
     display: flex;
     justify-content: space-between;
     align-items: center;
     padding: 12px 0;
     border-bottom: 1px solid #e9ecef;
   }

   .table-item:last-child {
     border-bottom: none;
   }

   .table-item-main {
     flex: 1;
     display: flex;
     justify-content: space-between;
     align-items: center;
   }

   .table-source-file {
     font-size: 11px;
     color: #007bff;
     font-family: 'Courier New', monospace;
     background: #f8f9fa;
     padding: 4px 8px;
     border-radius: 3px;
     border: 1px solid #dee2e6;
     margin-left: 10px;
     white-space: nowrap;
   }

  .table-name {
    font-weight: 600;
    color: #007bff;
  }

  .table-info {
    font-size: 12px;
    color: #6c757d;
  }

  /* 数据库配置 */
  .database-config {
    margin: 20px 0;
  }

  .config-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 15px;
    margin: 15px 0;
  }

  .config-item {
    display: flex;
    flex-direction: column;
  }

  .config-item label {
    margin-bottom: 5px;
    font-weight: 500;
    color: #555;
  }

  .config-item input {
    padding: 8px 12px;
    border: 1px solid #ccc;
    border-radius: 4px;
    font-size: 14px;
  }

  /* 数据库列表 */
  .database-list {
    margin-top: 20px;
  }

  .database-options {
    margin: 15px 0;
  }

  .database-option {
    display: flex;
    align-items: center;
    padding: 12px;
    border: 1px solid #dee2e6;
    border-radius: 6px;
    margin-bottom: 8px;
    cursor: pointer;
    transition: background-color 0.2s;
  }

  .database-option:hover {
    background: #f8f9fa;
  }

  .database-option input[type="radio"] {
    margin-right: 12px;
  }

  .database-info {
    flex: 1;
  }

  .database-name {
    font-weight: 600;
    color: #333;
  }

  .database-details {
    font-size: 12px;
    color: #6c757d;
    margin-top: 2px;
  }

  /* 导入选项 */
  .import-options {
    background: #f8f9fa;
    border: 1px solid #dee2e6;
    border-radius: 6px;
    padding: 20px;
    margin: 20px 0;
  }

  .option-group {
    margin: 10px 0;
  }

  .option-group label {
    display: block;
    margin-bottom: 8px;
    font-weight: 500;
    color: #555;
  }

  .radio-group {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .radio-group label {
    display: flex;
    align-items: center;
    font-weight: normal;
    cursor: pointer;
  }

  .radio-group input[type="radio"] {
    margin-right: 8px;
  }

  /* 表映射 */
  .table-mapping {
    margin: 20px 0;
  }

  .table-actions {
    margin: 15px 0;
    display: flex;
    gap: 10px;
  }

  .mapping-list {
    border: 1px solid #dee2e6;
    border-radius: 6px;
    overflow: hidden;
  }

  .mapping-item {
    display: flex;
    align-items: center;
    padding: 15px;
    border-bottom: 1px solid #dee2e6;
    background: white;
    transition: background-color 0.2s;
  }

  .mapping-item:last-child {
    border-bottom: none;
  }

  .mapping-item.selected {
    background: #f8f9fa;
  }

  .mapping-checkbox {
    margin-right: 15px;
  }

  .mapping-source {
    flex: 2;
    margin-right: 15px;
  }

  .mapping-source .table-name {
    font-weight: 600;
    color: #333;
  }

     .mapping-source .table-details {
     font-size: 12px;
     color: #6c757d;
     margin-top: 2px;
   }

   .table-file {
     font-size: 11px;
     color: #007bff;
     margin-top: 3px;
     font-family: 'Courier New', monospace;
     background: #f8f9fa;
     padding: 2px 6px;
     border-radius: 3px;
     display: inline-block;
   }

  .mapping-arrow {
    margin: 0 15px;
    font-size: 18px;
    color: #007bff;
  }

  .mapping-target {
    flex: 2;
  }

  .mapping-target input {
    width: 100%;
    padding: 8px 12px;
    border: 1px solid #ccc;
    border-radius: 4px;
    font-size: 14px;
  }

  .mapping-target input:disabled {
    background: #f5f5f5;
    color: #6c757d;
  }

  /* 任务状态 */
  .task-status {
    background: white;
    border: 1px solid #ddd;
    border-radius: 8px;
    padding: 20px;
  }

  .task-header {
    margin-bottom: 20px;
  }

  .task-meta {
    display: flex;
    gap: 20px;
    font-size: 12px;
    color: #6c757d;
    margin-top: 5px;
  }

  .status {
    font-weight: bold;
  }

  /* 进度信息 */
  .progress-info {
    margin: 20px 0;
  }

  .progress-details {
    margin-bottom: 15px;
  }

  .progress-stage, .progress-message, .current-file, .file-progress {
    margin: 5px 0;
    font-size: 14px;
  }

  .progress-bar-container {
    position: relative;
    background: #e9ecef;
    border-radius: 4px;
    height: 20px;
    overflow: hidden;
  }

  .progress-bar {
    height: 100%;
    background: #007bff;
    transition: width 0.3s ease;
  }

  .progress-text {
    position: absolute;
    top: 50%;
    left: 50%;
    transform: translate(-50%, -50%);
    font-size: 12px;
    font-weight: bold;
    color: #333;
  }

  /* 任务日志 */
  .task-logs {
    margin: 20px 0;
  }

  .logs-container {
    max-height: 200px;
    overflow-y: auto;
    border: 1px solid #dee2e6;
    border-radius: 4px;
    padding: 10px;
    background: #f8f9fa;
  }

  .log-item {
    margin: 5px 0;
    font-size: 12px;
    display: flex;
    gap: 10px;
  }

  .log-time {
    color: #6c757d;
    min-width: 80px;
  }

  .log-message {
    flex: 1;
  }

  .log-info .log-message { color: #007bff; }
  .log-success .log-message { color: #28a745; }
  .log-error .log-message { color: #dc3545; }
  .log-warning .log-message { color: #ffc107; }

  .task-actions {
    margin-top: 20px;
    display: flex;
    gap: 10px;
  }

     code {
     background: #f8f9fa;
     padding: 2px 6px;
     border-radius: 3px;
     font-family: 'Courier New', monospace;
     color: #e83e8c;
   }
</style> 