<script setup lang="ts">
import { ref, watch } from 'vue';
import { invoke } from '@tauri-apps/api/core';
import { messageOf, type PanelAppearance, type Preferences, type SettingsSnapshot } from './types';
import UpdatePreferences from './UpdatePreferences.vue';

const props = defineProps<{ settings: Preferences; apiKey: string; startupError: string }>();
const emit = defineEmits<{ saved: [snapshot: SettingsSnapshot, key: string]; back: []; previewAppearance: [appearance: PanelAppearance] }>();
const draft = ref<Preferences>({ ...props.settings });
const apiKeyText = ref(props.apiKey);
const error = ref('');
const saving = ref(false);

const themes = [
  { id: 'dark', label: '经典深色' },
  { id: 'mint', label: '薄荷绿' },
  { id: 'blue', label: '雾蓝' },
  { id: 'warm', label: '暖白' },
] as const;

watch([() => draft.value.panelTheme, () => draft.value.panelTransparency], ([panelTheme, panelTransparency]) => {
  emit('previewAppearance', { panelTheme, panelTransparency });
});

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
        <fieldset class="theme-picker">
          <legend>面板配色</legend>
          <div class="theme-options">
            <label v-for="theme in themes" :key="theme.id" class="theme-choice">
              <input v-model="draft.panelTheme" type="radio" name="panel-theme" :value="theme.id">
              <span class="theme-swatch" :data-panel-theme="theme.id" aria-hidden="true" />
              {{ theme.label }}
            </label>
          </div>
        </fieldset>
        <label class="transparency-setting" for="panel-transparency">
          <span>面板透明度</span>
          <output for="panel-transparency">{{ draft.panelTransparency }}%</output>
        </label>
        <input id="panel-transparency" v-model.number="draft.panelTransparency" type="range" min="0" max="55"
          :aria-valuetext="`${draft.panelTransparency}%`" aria-describedby="transparency-note">
        <p id="transparency-note" class="setting-note">拖动即时预览，0% 为不透明。</p>
      </div>
      <div class="setting-group">
        <label class="checkbox-setting">
          <input v-model="draft.launchAtLogin" type="checkbox" aria-describedby="startup-note">
          <span>开机启动</span>
        </label>
        <p id="startup-note" class="setting-note">登录 Windows 后在系统托盘运行。</p>
        <p v-if="startupError" class="feedback error" role="alert">{{ startupError }}</p>
      </div>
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
        <template v-if="draft.translationProvider === 'free'">
          <label>
            <span>MyMemory 联系邮箱（可选）</span>
            <input v-model="draft.myMemoryEmail" type="email" autocomplete="email" spellcheck="false" placeholder="填写能收信的邮箱" aria-describedby="mymemory-email-note">
          </label>
          <p id="mymemory-email-note" class="setting-note">识别中文、英文、日文和韩文。翻译时将文本和填写的邮箱发送给 MyMemory。留空每天 5,000 字符，填写有效邮箱后每天 50,000 字符。</p>
        </template>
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
      <UpdatePreferences v-model:automatic-updates="draft.automaticUpdates" />
      <p v-if="error" class="feedback error" role="alert">{{ error }}</p>
      <button class="primary-button" type="submit" :disabled="saving">{{ saving ? '保存中…' : '保存设置' }}</button>
    </form>
  </section>
</template>

