<script>
  import {Translate} from '../../wailsjs/go/translator/TranslatorService.js'
  import { onMount } from "svelte";
  import { EventsOn } from '../../wailsjs/runtime/runtime.js'

  let translateText = ""
  let translateResult = ""

  async function handleTranslate() {
     if (translateText.trim() !== "") {
        translateResult = "正在翻译中...."
        if (translateText.length<500){
            translateResult = await Translate(translateText)
        }else{
            translateResult = "超过最大长度500"
        }
     }
  }
  onMount(() => {
    EventsOn("translate", async (text) => {
      translateText = text
      translateText = translateText  // 👈 这行会触发 Svelte 更新
      translateResult = ""
      await handleTranslate()
    });
  });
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
    rows="10"
    readonly
    value={translateResult}
    placeholder="翻译结果"
  ></textarea>
</div>
