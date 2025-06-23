<script>
  import {Translate} from '../../wailsjs/go/translator/TranslatorService.js'

  let translateText = ""
  let translateResult = ""

  async function handleTranslate() {
    translateResult = await Translate(translateText, "")
  }
</script>

<div class="tool-container">
  <textarea 
    bind:value={translateText} 
    class="textarea" 
    placeholder="请输入要翻译的文本"
  ></textarea>
  <div class="controls">
    <button class="btn primary" on:click={handleTranslate}>翻译</button>
  </div>
  <textarea 
    class="textarea result" 
    readonly 
    value={translateResult}
    placeholder="翻译结果"
  ></textarea>
</div>