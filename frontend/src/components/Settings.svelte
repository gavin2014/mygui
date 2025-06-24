<script>
  // 导入后端API
  import { onMount } from 'svelte'
  import {SaveSettings, GetSettings} from '../../wailsjs/go/setting/SettingsManager.js'

  // 初始化空对象，避免绑定时报错
  let commonSettings = {
    theme: 'light',
    autoStart: false
  }
  let translatorSettings = {
    apiEndpoint: '',
    apiKey: '',
    model: '',
    httpProxy: '',
    shortcutKey: 'alt+x',
    enableMiddleMouse: true
  }
  let sqlViewerSettings = {
    defaultPath: '',
    syntaxHighlight: true,
    wordWrap: false
  }

  function applyTheme(theme) {
    document.body.classList.toggle('dark', theme === 'dark')
  }

  onMount(async () => {
    const settings = await GetSettings()
    commonSettings = settings.Common
    translatorSettings = settings.Translator
    sqlViewerSettings = settings.SQLViewer
    applyTheme(commonSettings.theme)
  })





  async function handleSave() {
    const settings = {
      common: commonSettings,
      translator: translatorSettings,
      sqlViewer: sqlViewerSettings
    }
    await SaveSettings(settings)
    applyTheme(commonSettings.theme)
  }
</script>

<div class="tool-container settings">
  <!-- 通用设置 -->
  <section class="settings-section">
    <h2>通用设置</h2>
    <div class="setting-item">
      <label>主题</label>
      <select bind:value={commonSettings.theme}>
        <option value="light">浅色</option>
        <option value="dark">深色</option>
      </select>
    </div>
    <div class="setting-item">
      <label>开机自启</label>
      <input type="checkbox" bind:checked={commonSettings.autoStart}>
    </div>
  </section>

  <!-- 翻译设置 -->
  <section class="settings-section">
    <h2>翻译设置</h2>
    <div class="setting-item">
      <label>API地址</label>
      <input type="text" bind:value={translatorSettings.apiEndpoint}>
    </div>
    <div class="setting-item">
      <label>API密钥</label>
      <input type="password" bind:value={translatorSettings.apiKey}>
    </div>
    <div class="setting-item">
      <label>翻译模型</label>
      <input type="text" bind:value={translatorSettings.model}>
    </div>
    <div class="setting-item">
      <label>HTTP代理</label>
      <input type="text" bind:value={translatorSettings.httpProxy} placeholder="http://127.0.0.1:1080">
    </div>
    <div class="setting-item">
      <label>快捷键</label>
      <input type="text" bind:value={translatorSettings.shortcutKey}>
    </div>
    <div class="setting-item">
      <label>启用鼠标中键</label>
      <input type="checkbox" bind:checked={translatorSettings.enableMiddleMouse}>
    </div>
  </section>

  <!-- SQL查看器设置 -->
  <section class="settings-section">
    <h2>SQL查看器设置</h2>
    <div class="setting-item">
      <label>默认路径</label>
      <input type="text" bind:value={sqlViewerSettings.defaultPath}>
    </div>
    <div class="setting-item">
      <label>语法高亮</label>
      <input type="checkbox" bind:checked={sqlViewerSettings.syntaxHighlight}>
    </div>
    <div class="setting-item">
      <label>自动换行</label>
      <input type="checkbox" bind:checked={sqlViewerSettings.wordWrap}>
    </div>
  </section>

  <div class="settings-actions">
    <button class="btn primary" on:click={handleSave}>保存设置</button>
  </div>
</div>

<style>
  .settings {
    max-width: 600px;
  }

  .settings-section {
    margin-bottom: 24px;
    padding-bottom: 24px;
    border-bottom: 1px solid #eee;
  }

  .settings-section:last-child {
    border-bottom: none;
    padding-bottom: 0;
  }

  h2 {
    font-size: 18px;
    font-weight: 500;
    color: #2c3e50;
    margin: 0 0 16px 0;
  }

  .setting-item {
    display: flex;
    align-items: center;
    margin-bottom: 12px;
  }

  .setting-item label {
    width: 100px;
    font-size: 14px;
    color: #666;
  }

  .setting-item input[type="text"],
  .setting-item input[type="password"],
  .setting-item select {
    flex: 1;
    height: 32px;
    padding: 0 12px;
    border: 1px solid #d9d9d9;
    border-radius: 4px;
    font-size: 14px;
    color: #2c3e50;
    transition: all 0.2s ease;
  }

  .setting-item input[type="checkbox"] {
    width: 16px;
    height: 16px;
  }

  .settings-actions {
    margin-top: 24px;
    text-align: right;
  }
</style>
