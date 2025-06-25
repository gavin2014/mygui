<script>
import { AnalyzeDatabase } from '../../wailsjs/go/sqlviewer/SQLViewerService.js'
import { onMount } from 'svelte'
let host = ''
let port = '3306'
let user = ''
let password = ''
let timeRange = '1month' // 默认1个月
let analyzing = false
let errorMsg = ''
let tables = []
let expanded = {}

const STORAGE_KEY = 'db_analyzer_info'
const RESULT_KEY = 'db_analyzer_result'

function reset() {
  tables = []
  errorMsg = ''
  expanded = {}
}

function saveToStorage() {
  const info = { host, port, user, password, timeRange }
  localStorage.setItem(STORAGE_KEY, JSON.stringify(info))
}

function saveResultToStorage() {
  localStorage.setItem(RESULT_KEY, JSON.stringify(tables))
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
      timeRange = obj.timeRange || '1month'
    } catch {}
  }
}

function loadResultFromStorage() {
  const result = localStorage.getItem(RESULT_KEY)
  if (result) {
    try {
      const arr = JSON.parse(result)
      if (Array.isArray(arr)) {
        tables = arr
      }
    } catch {}
  }
}

onMount(() => {
  loadFromStorage()
  loadResultFromStorage()
})

async function handleAnalyze() {
  if (!host || !port || !user || !password) {
    errorMsg = '请填写主机、端口、用户名和密码'
    return
  }
  analyzing = true
  reset()
  const req = { host, port, user, password, dbname: '', timeRange }
  try {
    const res = await AnalyzeDatabase(JSON.stringify(req))
    let arr = []
    try { arr = JSON.parse(res) } catch {}
    if (Array.isArray(arr)) {
      tables = arr
      saveToStorage()
      saveResultToStorage()
      if (arr.length === 0) {
        errorMsg = '未找到任何表'
      }
    } else if (typeof res === 'string' && res.includes('error')) {
      errorMsg = res
    } else {
      errorMsg = '分析失败'
    }
  } catch (e) {
    errorMsg = '连接或分析失败'
  }
  analyzing = false
}

function toggleExpand(name) {
  expanded[name] = !expanded[name]
  expanded = { ...expanded }
}
</script>

<div class="db-analyzer">
  <h2>数据库变更日志分析</h2>
  
  <div class="form-container">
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
      <div class="input-group">
        <select class="input" bind:value={timeRange}>
          <option value="7days">最近7天</option>
          <option value="1month">最近1个月</option>
          <option value="3months">最近3个月</option>
          <option value="all">全部</option>
        </select>
      </div>
      <div class="input-group button-group">
        <button class="btn primary" on:click={handleAnalyze} disabled={analyzing}>
          {analyzing ? '分析中...' : '分析'}
        </button>
      </div>
    </div>
  </div>

  {#if errorMsg}
    <div class="error">{errorMsg}</div>
  {/if}

  {#if analyzing}
    <div class="loading">正在分析数据库结构，请稍候...</div>
  {/if}

  {#if tables.length > 0}
    <div class="table-container">
      <table class="db-table">
        <thead>
          <tr>
            <th>表名</th>
            <th>注释</th>
            <th>创建时间</th>
            <th>记录数</th>
          </tr>
        </thead>
        <tbody>
          {#each tables as t}
            <tr>
              <td>
                <span class="expand-link" on:click={() => toggleExpand(t.name)}>
                  {expanded[t.name] ? '▼' : '▶'} {t.name}
                </span>
              </td>
              <td>{t.comment}</td>
              <td>{t.create_time}</td>
              <td>{t.record_count}</td>
            </tr>
            {#if expanded[t.name] && t.fields && t.fields.length > 0}
              <tr class="fields-row">
                <td colspan="4">
                  <div class="fields-block">
                    {#each t.fields as f}
                      <div class="field-item">
                        <span class="field-name">{f.name || ''}</span>
                        {#if f.comment}
                          <span class="field-comment">- {f.comment}</span>
                        {/if}
                      </div>
                    {/each}
                  </div>
                </td>
              </tr>
            {/if}
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</div>

<style>
.db-analyzer {
  height: 100%;
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 16px;
  margin: 0px;
}

h2 {
  margin: 0;
  font-size: 18px;
  color: #333;
  text-align: center;
}

.form-container {
  background: white;
  padding: 16px;
  border-radius: 8px;
  box-shadow: 0 2px 4px rgba(0,0,0,0.1);
}

.form-row {
  display: flex;
  gap: 12px;
  margin-bottom: 0px;
  align-items: center;
}

.input-group {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.input-group:nth-child(1) { flex: 2; } /* 主机 */
.input-group:nth-child(2) { flex: 0.8; } /* 端口 */
.input-group:nth-child(3) { flex: 1.2; } /* 用户名 */
.input-group:nth-child(4) { flex: 1; } /* 密码 */
.input-group:nth-child(5) { flex: 1.3; } /* 时间范围 */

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
  align-self: center;
}

.btn.primary {
  background: #1976d2;
  color: white;
  border: none;
  padding: 10px 32px;
  border-radius: 4px;
  cursor: pointer;
  font-size: 14px;
  white-space: nowrap;
  min-width: 80px;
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

.loading {
  color: #1976d2;
  padding: 8px 12px;
  background: #e3f2fd;
  border-radius: 4px;
  font-size: 14px;
  text-align: center;
}

.table-container {
  flex: 1;
  overflow: auto;
  background: white;
  border-radius: 8px;
  box-shadow: 0 2px 4px rgba(0,0,0,0.1);
}

.db-table {
  width: 100%;
  border-collapse: collapse;
  table-layout: fixed;
}

.db-table th {
  position: sticky;
  top: 0;
  background: #f5f5f5;
  z-index: 1;
  font-weight: 600;
}

.db-table th:nth-child(1) { width: 30%; } /* 表名 */
.db-table th:nth-child(2) { width: 40%; } /* 注释 */
.db-table th:nth-child(3) { width: 20%; } /* 创建时间 */
.db-table th:nth-child(4) { width: 10%; } /* 记录数 */

.db-table th, .db-table td {
  padding: 10px 8px;
  text-align: left;
  font-size: 13px;
  border-bottom: 1px solid #eee;
  word-wrap: break-word;
  overflow-wrap: break-word;
}

.db-table td:nth-child(3) { /* 创建时间 */
  font-size: 12px;
  color: #666;
}

.db-table td:nth-child(4) { /* 记录数 */
  text-align: right;
  font-weight: 500;
}

.expand-link {
  cursor: pointer;
  color: #1976d2;
  user-select: none;
  font-size: 13px;
}

.fields-block {
  margin-top: 8px;
  max-height: 200px;
  overflow: auto;
  padding: 12px;
  background: #fafafa;
  border-radius: 4px;
  line-height: 1.4;
}

.field-item {
  margin-bottom: 6px;
  font-size: 13px;
}

.field-item:last-child {
  margin-bottom: 0;
}

.field-name {
  font-weight: 600;
  color: #333;
}

.field-comment {
  font-size: 12px;
  color: #666;
  margin-left: 8px;
}

.fields-row {
  background: #f9f9f9;
}

.fields-row td {
  padding: 0;
  border-bottom: 2px solid #ddd;
}
</style> 