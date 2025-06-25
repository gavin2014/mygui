<script>
import { ImportSQLFile } from '../../wailsjs/go/sqlviewer/SQLViewerService.js'
import { onMount } from 'svelte'

let host = ''
let port = '3306'
let user = ''
let password = ''
let targetDB = ''
let filePath = ''
let tableNames = ''
let importing = false
let errorMsg = ''
let successMsg = ''
let progressMsg = ''
let importResult = null

const STORAGE_KEY = 'sql_importer_info'

function reset() {
  errorMsg = ''
  successMsg = ''
  progressMsg = ''
  importResult = null
}

function saveToStorage() {
  const info = { host, port, user, password, targetDB, filePath, tableNames }
  localStorage.setItem(STORAGE_KEY, JSON.stringify(info))
}

function loadFromStorage() {
  const info = localStorage.getItem(STORAGE_KEY)
  if (info) {
    try {
      const obj = JSON.parse(info)
      host = obj.host || ''
      port = obj.port || '3306'
      user = obj.user || ''
      password = obj.password || ''
      targetDB = obj.targetDB || ''
      filePath = obj.filePath || ''
      tableNames = obj.tableNames || ''
    } catch {}
  }
}

onMount(() => {
  loadFromStorage()
  
  // 监听导入进度事件
  import('../../wailsjs/runtime/runtime.js').then(({ EventsOn }) => {
    EventsOn('importProgress', (data) => {
      progressMsg = data
    })
  })
})

async function handleImport() {
  if (!host || !port || !user || !password || !targetDB || !filePath) {
    errorMsg = '请填写完整的连接信息和文件路径'
    return
  }
  
  importing = true
  reset()
  
  // 处理表名列表
  let tableNameList = []
  if (tableNames.trim()) {
    tableNameList = tableNames.split(',').map(name => name.trim()).filter(name => name)
  }
  
  const req = { 
    host, 
    port, 
    user, 
    password, 
    targetDB, 
    filePath,
    tableNames: tableNameList
  }
  
  try {
    const res = await ImportSQLFile(JSON.stringify(req))
    let result = {}
    try { 
      result = JSON.parse(res) 
    } catch {}
    
    if (result.error) {
      errorMsg = result.error
    } else if (result.success) {
      importResult = result
      successMsg = '导入完成！'
      saveToStorage()
    } else {
      errorMsg = '导入失败'
    }
  } catch (e) {
    errorMsg = '导入失败: ' + e.message
  }
  
  importing = false
  progressMsg = ''
}
</script>

<div class="sql-importer">
  <h2>SQL文件导入</h2>
  
  <div class="form-container">
    <div class="form-section">
      <h3>数据库连接</h3>
      <div class="form-row">
        <div class="input-group">
          <input class="input" placeholder="localhost" bind:value={host}>
        </div>
        <div class="input-group">
          <input class="input" placeholder="3306" bind:value={port}>
        </div>
        <div class="input-group">
          <input class="input" placeholder="用户名" bind:value={user}>
        </div>
        <div class="input-group">
          <input type="password" class="input" placeholder="密码" bind:value={password}>
        </div>
      </div>
    </div>
    
    <div class="form-section">
      <h3>导入设置</h3>
      <div class="form-row">
        <div class="input-group">
          <input class="input" placeholder="目标数据库名" bind:value={targetDB}>
        </div>
        <div class="input-group">
          <input class="input" placeholder="./example.sql" bind:value={filePath}>
        </div>
      </div>
      <div class="form-row">
        <div class="input-group">
          <input class="input" placeholder="table1,table2,table3 (可选，留空导入所有)" bind:value={tableNames}>
        </div>
        <div class="input-group button-group">
          <button class="btn primary" on:click={handleImport} disabled={importing}>
            {importing ? '导入中...' : '开始导入'}
          </button>
        </div>
      </div>
    </div>
  </div>

  {#if errorMsg}
    <div class="error">{errorMsg}</div>
  {/if}

  {#if progressMsg}
    <div class="progress">{progressMsg}</div>
  {/if}

  {#if successMsg}
    <div class="success">{successMsg}</div>
  {/if}

  {#if importResult}
    <div class="result-container">
      <h3>导入结果</h3>
      <div class="result-stats">
        <div class="stat-item">
          <span class="stat-label">总行数:</span>
          <span class="stat-value">{importResult.totalLines}</span>
        </div>
        <div class="stat-item">
          <span class="stat-label">创建表:</span>
          <span class="stat-value">{importResult.createdTables?.length || 0}</span>
        </div>
        <div class="stat-item">
          <span class="stat-label">插入数据表:</span>
          <span class="stat-value">{importResult.insertedTables?.length || 0}</span>
        </div>
        <div class="stat-item">
          <span class="stat-label">跳过表:</span>
          <span class="stat-value">{importResult.skippedTables?.length || 0}</span>
        </div>
      </div>
      
      {#if importResult.createdTables?.length > 0}
        <div class="result-section">
          <h4>创建的表:</h4>
          <div class="table-list">
            {#each importResult.createdTables as table}
              <span class="table-tag created">{table}</span>
            {/each}
          </div>
        </div>
      {/if}
      
      {#if importResult.insertedTables?.length > 0}
        <div class="result-section">
          <h4>插入数据的表:</h4>
          <div class="table-list">
            {#each importResult.insertedTables as table}
              <span class="table-tag inserted">{table}</span>
            {/each}
          </div>
        </div>
      {/if}
      
      {#if importResult.skippedTables?.length > 0}
        <div class="result-section">
          <h4>跳过的表 (已存在):</h4>
          <div class="table-list">
            {#each importResult.skippedTables as table}
              <span class="table-tag skipped">{table}</span>
            {/each}
          </div>
        </div>
      {/if}
    </div>
  {/if}
</div>

<style>
.sql-importer {
  max-width: 800px;
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 16px;
  overflow-y: auto;
}

h2 {
  margin: 0;
  font-size: 18px;
  color: #333;
  text-align: center;
}

h3 {
  margin: 0 0 8px 0;
  font-size: 14px;
  color: #555;
  font-weight: 600;
}

h4 {
  margin: 0 0 8px 0;
  font-size: 13px;
  color: #666;
  font-weight: 500;
}

.form-container {
  background: white;
  border-radius: 8px;
  box-shadow: 0 2px 4px rgba(0,0,0,0.1);
}

.form-section {
  padding: 12px;
  border-bottom: 1px solid #eee;
}

.form-section:last-child {
  border-bottom: none;
}

.form-row {
  display: flex;
  gap: 12px;
  margin-bottom: 8px;
  align-items: center;
}

.form-row:last-child {
  margin-bottom: 0;
}

.input-group {
  flex: 1;
}

.input {
  padding: 8px 12px;
  border: 1px solid #ddd;
  border-radius: 4px;
  font-size: 14px;
  width: 100%;
  box-sizing: border-box;
}

.button-group {
  flex: 0 0 auto;
}

.btn.primary {
  background: #1976d2;
  color: white;
  border: none;
  padding: 8px 20px;
  border-radius: 4px;
  cursor: pointer;
  font-size: 14px;
  white-space: nowrap;
}

.btn.primary:disabled {
  background: #ccc;
  cursor: not-allowed;
}

.error {
  color: #d32f2f;
  padding: 8px 12px;
  background: #fdecea;
  border-radius: 4px;
  font-size: 14px;
}

.success {
  color: #2e7d32;
  padding: 8px 12px;
  background: #e8f5e8;
  border-radius: 4px;
  font-size: 14px;
}

.progress {
  color: #1976d2;
  padding: 8px 12px;
  background: #e3f2fd;
  border-radius: 4px;
  font-size: 14px;
  text-align: center;
}

.result-container {
  background: white;
  padding: 16px;
  border-radius: 8px;
  box-shadow: 0 2px 4px rgba(0,0,0,0.1);
}

.result-stats {
  display: flex;
  gap: 12px;
  margin-bottom: 16px;
  flex-wrap: wrap;
}

.stat-item {
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 8px 12px;
  background: #f5f5f5;
  border-radius: 4px;
  min-width: 70px;
}

.stat-label {
  font-size: 12px;
  color: #666;
  margin-bottom: 4px;
}

.stat-value {
  font-size: 16px;
  font-weight: 600;
  color: #333;
}

.result-section {
  margin-bottom: 12px;
}

.result-section:last-child {
  margin-bottom: 0;
}

.table-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.table-tag {
  padding: 4px 8px;
  border-radius: 3px;
  font-size: 12px;
  font-weight: 500;
}

.table-tag.created {
  background: #e8f5e8;
  color: #2e7d32;
}

.table-tag.inserted {
  background: #e3f2fd;
  color: #1976d2;
}

.table-tag.skipped {
  background: #fff3e0;
  color: #f57c00;
}
</style> 