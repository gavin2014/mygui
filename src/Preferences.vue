<script setup lang="ts">
import { ref } from 'vue';
import { ElButton } from 'element-plus';
import 'element-plus/es/components/button/style/css';
import { invoke } from '@tauri-apps/api/core';
import { messageOf, type Preferences, type SettingsSnapshot } from './types';

const props = defineProps<{ settings: Preferences; apiKey: string }>();
const emit = defineEmits<{ saved: [snapshot: SettingsSnapshot, key: string]; back: [] }>();
const draft = ref<Preferences>({ ...props.settings });
const apiKeyText = ref(props.apiKey);
const error = ref('');
const saving = ref(false);

async function save() {
  if (saving.value) return;
  saving.value = true;
  error.value = '';
  try {
    const snapshot = await invoke<SettingsSnapshot>('save_settings', {
      settings: {
        ...draft.value, panelShortcut: draft.value.panelShortcut.trim(), pinShortcut: draft.value.pinShortcut.trim(),
        captureShortcut: draft.value.captureShortcut.trim(),
        translationUrl: draft.value.translationUrl.trim(), translationModel: draft.value.translationModel.trim(),
      },
    });
    emit('saved', snapshot, apiKeyText.value);
  } catch (problem) {
    error.value = messageOf(problem);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <section class="preferences" aria-label="设置">
    <div class="section-heading">
      <h1>设置</h1>
      <button class="text-button" @click="emit('back')">返回面板</button>
    </div>
    <form @submit.prevent="save">
      <div class="setting-group">
        <h2>全局快捷键</h2>
        <div class="fields-grid shortcuts-grid">
          <label>
            <span>呼出面板</span>
            <input v-model="draft.panelShortcut" placeholder="Alt+X" spellcheck="false" required>
          </label>
          <label>
            <span>钉住剪贴板</span>
            <input v-model="draft.pinShortcut" placeholder="F3" spellcheck="false" required>
          </label>
          <label>
            <span>区域截图</span>
            <input v-model="draft.captureShortcut" placeholder="Ctrl+Shift+A" spellcheck="false" required>
          </label>
        </div>
      </div>
      <div class="setting-group">
        <h2>翻译服务</h2>
        <div class="fields-grid">
          <label>
            <span>服务</span>
            <select v-model="draft.translationProvider">
              <option value="free">MyMemory（免费，无需密钥）</option>
              <option value="custom">自定义 OpenAI 兼容接口</option>
            </select>
          </label>
          <label>
            <span>目标语言</span>
            <select v-model="draft.translationTarget">
              <option v-for="language in ['自动（中英互译）', '简体中文', 'English', '日本語', '繁體中文', '한국어']" :key="language">{{ language }}</option>
            </select>
          </label>
        </div>
        <p v-if="draft.translationProvider === 'free'" class="setting-note">识别中文、英文、日文和韩文。执行翻译时会将文本发送给 MyMemory，免费服务有每日额度。</p>
        <template v-else>
          <label>
            <span>OpenAI 兼容 API 地址</span>
            <input v-model="draft.translationUrl" placeholder="https://example.com/v1" spellcheck="false" required>
          </label>
          <div class="fields-grid">
            <label>
              <span>模型</span>
              <input v-model="draft.translationModel" placeholder="填写模型 ID" spellcheck="false" required>
            </label>
            <label>
              <span>API 密钥（仅本次运行）</span>
              <input v-model="apiKeyText" type="password" autocomplete="off" placeholder="无鉴权服务可留空">
            </label>
          </div>
        </template>
      </div>
      <p v-if="error" class="feedback error" role="alert">{{ error }}</p>
      <el-button type="primary" native-type="submit" :loading="saving">保存设置</el-button>
    </form>
  </section>
</template>

