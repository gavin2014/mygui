<script>
  import {Translate} from '../../wailsjs/go/translator/TranslatorService.js'

  let translateText = ""
  let translateResult = ""
  let targetLang = ""

  async function handleTranslate() {
    translateResult = await Translate(translateText, targetLang)
  }
</script>

<div class="tool-container">
  <textarea 
    bind:value={translateText} 
    class="textarea" 
    placeholder="请输入要翻译的文本"
  ></textarea>
  <div class="controls">
    <select bind:value={targetLang}>
      <option value="">自动检测</option>
      <option value="en">English</option>
      <option value="zh">中文</option>
    </select>
    <button class="btn primary" on:click={handleTranslate}>翻译</button>
  </div>
  <textarea 
    class="textarea result" 
    readonly 
    value={translateResult}
    placeholder="翻译结果"
  ></textarea>
</div>