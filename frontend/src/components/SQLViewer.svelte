<script>
  import {ViewSQLFile, GetWhiteTbName, SetWhiteTbName} from '../../wailsjs/go/sqlviewer/SQLViewerService.js'
  import { onMount } from 'svelte'
  import { EventsOn } from '../../wailsjs/runtime/runtime.js'

  let sqlFilePath = ""
  let sqlContent = []
  let loadingText = ""
  let whiteTbText = ""

  async function handleViewSQL() {
    loadingText = "正在处理中..."
    sqlContent = []
    // 先提交排除表名
    const arr = whiteTbText.split(',').map(s => s.trim()).filter(Boolean)
    await SetWhiteTbName(JSON.stringify(arr))
    try {
      const res = await ViewSQLFile(sqlFilePath)
      let arr = []
      try {
        arr = JSON.parse(res)
      } catch (e) {
        loadingText = "数据解析失败"
        return
      }
      if (Array.isArray(arr)) {
        sqlContent = arr
        loadingText = ""
      } else {
        loadingText = "解析数据失败"
      }
    } catch (e) {
      loadingText = "读取失败"
    }
  }

  onMount(async () => {
    await loadWhiteTbList()
  })

  async function loadWhiteTbList() {
    try {
      const res = await GetWhiteTbName()
      let arr = []
      try { arr = JSON.parse(res) } catch {}
      if (Array.isArray(arr)) whiteTbText = arr.join(',')
    } catch {}
  }


  EventsOn("sqlProcessLog", async (text) => {
    loadingText = loadingText + "\n" + text
  });
</script>

<div class="tool-container">
  <div class="input-group">
    <input
      bind:value={sqlFilePath}
      class="input"
      type="text"
      placeholder="请输入SQL文件路径"
    />
    <button class="btn primary" on:click={handleViewSQL}>查看</button>
  </div>
  {#if loadingText}
    <pre class="sql-block"><code>{loadingText}</code></pre>
  {/if}
  {#if sqlContent.length > 0}
    <table class="sql-table">
      <thead>
        <tr>
          <th>表名</th>
          <th>表注释</th>
          <th>记录数</th>
          <th>字段注释</th>
        </tr>
      </thead>
      <tbody>
        {#each sqlContent as row}
          <tr>
            <td>{row.Name}</td>
            <td>{row.Comment}</td>
            <td>{row.RecordCount}</td>
            <td>{row.FieldNotes ? row.FieldNotes.join('，') : ''}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
</div>

<div class="white-tb-edit">
  <div class="white-tb-title">排除表名（逗号分隔）：</div>
  <textarea class="white-tb-textarea" rows="10" bind:value={whiteTbText}></textarea>
</div>

<style>
  .sql-block {
    white-space: pre-wrap; /* 保留 \n 和 \t */
    background-color: #f6f8fa;
    padding: 12px;
    border: 1px solid #ddd;
    border-radius: 4px;
    font-family: Consolas, Monaco, "Courier New", monospace;
    overflow-x: auto;
    min-height: 500px;
    text-align: left;
  }
  .sql-table {
    width: 100%;
    border-collapse: collapse;
    margin-top: 12px;
    background: #fff;
  }
  .sql-table th, .sql-table td {
    border: 1px solid #ddd;
    padding: 8px 6px;
    text-align: left;
    font-size: 15px;
  }
  .sql-table th {
    background: #f6f8fa;
    font-weight: bold;
  }
  .white-tb-edit {
    margin: 18px 0px;
    padding: 10px;
    background: #f8f9fb;
    border: 1px solid #e0e0e0;
    border-radius: 4px;
  }
  .white-tb-title {
    font-weight: bold;
    margin-bottom: 6px;
  }
  .white-tb-textarea {
    width: 100%;
    min-height: 40px;
    font-size: 15px;
    margin-bottom: 8px;
    padding: 6px;
    border-radius: 3px;
    border: 1px solid #ccc;
    resize: vertical;
  }
</style>
