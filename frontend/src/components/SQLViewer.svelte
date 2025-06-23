<script>
  import {ViewSQLFile} from '../../wailsjs/go/sqlviewer/SQLViewerService.js'

  let sqlFilePath = ""
  let sqlContent = ""

  async function handleViewSQL() {
    sqlContent = await ViewSQLFile(sqlFilePath)
  }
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
  <textarea 
    class="textarea sql-content" 
    readonly 
    value={sqlContent}
    placeholder="SQL文件内容将显示在这里"
  ></textarea>
</div>