<script>
  import './styles/common.css'
  import Translator from './components/Translator.svelte'
  import SQLViewer from './components/SQLViewer.svelte'
  import Settings from './components/Settings.svelte'
  import TodoList from './components/TodoList.svelte'
  import DatabaseAnalyzer from './components/DatabaseAnalyzer.svelte'
  import SQLImporter from './components/SQLImporter.svelte'
  import GitLabAnalyzer from './components/GitLabAnalyzer.svelte'
  import DataIntegrator from './components/DataIntegrator.svelte'
  import { EventsOn,WindowSetDarkTheme } from '../wailsjs/runtime/runtime.js'
  import { GetSettings } from '../wailsjs/go/setting/SettingsManager.js'
  import { onMount } from 'svelte'

  // 工具配置
  const tools = [
    { id: 'translate', name: '翻译工具', icon: '🌐', component: Translator },
    { id: 'sqlviewer', name: 'SQL查看器', icon: '📄', component: SQLViewer },
    { id: 'dbanalyzer', name: '数据库分析', icon: '🛢️', component: DatabaseAnalyzer },
    { id: 'sqlimport', name: 'SQL导入', icon: '📥', component: SQLImporter },
    { id: 'dataintegrator', name: '数据汇聚', icon: '🔄', component: DataIntegrator },
    { id: 'gitlabanalyzer', name: 'GitLab分析', icon: '🔍', component: GitLabAnalyzer },
    { id: 'todo', name: '待办事项', icon: '📝', component: TodoList },
    { id: 'settings', name: '设置', icon: '⚙️', component: Settings }
  ]

  let currentTool = tools[0].id

  function switchTool(toolId) {
    currentTool = toolId
  }

  function applyTheme(theme) {
    if (theme === 'dark') {
      WindowSetDarkTheme()
    }
  }

  onMount(async () => {
    const settings = await GetSettings()
    applyTheme(settings.Common.theme)
  })
  EventsOn("translate", async (text) => {
      switchTool("translate")
      console.log(text)
  });
</script>

<main>
  <div class="app-container">
    <nav class="sidebar">
      {#each tools as tool}
        <button
          class="nav-btn"
          class:active={currentTool === tool.id}
          on:click={() => switchTool(tool.id)}
        >
          <span class="icon">{tool.icon}</span>
          <span class="text">{tool.name}</span>
        </button>
      {/each}
    </nav>

    <div class="content">
      {#each tools as tool}
        {#if currentTool === tool.id}
          <svelte:component this={tool.component} />
        {/if}
      {/each}
    </div>
  </div>
</main>

<style>
  :global(body) {
    margin: 0;
    padding: 0;
    background-color: #f0f2f5;
    color: #2c3e50;
    font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Oxygen, Ubuntu, Cantarell, 'Open Sans', 'Helvetica Neue', sans-serif;
    height: 100vh;
    overflow: hidden; /* 防止body滚动 */
  }

  .app-container {
    display: flex;
    height: 100vh; /* 固定整个容器高度 */
  }

  .sidebar {
    width: 200px;
    background: white;
    padding: 20px 0;
    box-shadow: 2px 0 8px rgba(0, 0, 0, 0.05);
    display: flex;
    flex-direction: column;
    gap: 8px;
    height: 100vh; /* 固定侧边栏高度 */
    overflow-y: auto; /* 侧边栏独立滚动 */
    flex-shrink: 0; /* 防止侧边栏被压缩 */
  }

  .nav-btn {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 20px;
    border: none;
    background: none;
    color: #666;
    font-size: 14px;
    cursor: pointer;
    transition: all 0.2s ease;
    width: 100%;
    text-align: left;
    flex-shrink: 0; /* 防止按钮被压缩 */
  }

  .nav-btn:hover {
    background-color: #f5f7fa;
    color: #1890ff;
  }

  .nav-btn.active {
    background-color: #e6f7ff;
    color: #1890ff;
    border-right: 3px solid #1890ff;
  }

  .icon {
    font-size: 18px;
  }

  .content {
    flex: 1;
    padding: 24px;
    background-color: #f0f2f5;
    height: 100vh; /* 固定内容区域高度 */
    overflow-y: auto; /* 内容区域独立滚动 */
    box-sizing: border-box; /* 包含padding在高度计算中 */
  }
</style>
