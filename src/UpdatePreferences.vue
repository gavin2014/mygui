<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { Channel, invoke } from '@tauri-apps/api/core';
import { messageOf } from './types';

type UpdateCheck = { status: 'noRelease' | 'upToDate' } | { status: 'available'; version: string };
type UpdateProgress = { stage: 'downloading'; percent: number } | { stage: 'installing' };

const currentVersion = ref('');
const nextVersion = ref('');
const busy = ref(false);
const status = ref('');
const error = ref('');

onMounted(async () => {
  try {
    currentVersion.value = await invoke<string>('current_version');
  } catch (problem) {
    error.value = messageOf(problem);
  }
});

async function run(action: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  error.value = '';
  try {
    await action();
  } catch (problem) {
    status.value = '';
    error.value = messageOf(problem);
  } finally {
    busy.value = false;
  }
}

function check() {
  return run(async () => {
    nextVersion.value = '';
    status.value = '正在检查 GitHub Releases…';
    const result = await invoke<UpdateCheck>('check_for_update');
    if (result.status === 'available') {
      nextVersion.value = result.version;
      status.value = `发现新版本 v${result.version}，安装时会暂时退出随手台。`;
    } else {
      status.value = result.status === 'upToDate' ? '当前已是最新版本。' : 'GitHub Releases 暂无正式版本。';
    }
  });
}

function install() {
  return run(async () => {
    status.value = '正在准备下载…';
    const progress = new Channel<UpdateProgress>();
    progress.onmessage = (event) => {
      status.value = event.stage === 'downloading' ? `正在下载 ${event.percent}%` : '正在验证签名并启动安装…';
    };
    await invoke('install_update', { version: nextVersion.value, progress });
  });
}

</script>

<template>
  <div class="setting-group update-settings">
    <h2>版本更新 <span v-if="currentVersion" class="setting-note">v{{ currentVersion }}</span></h2>
    <div class="update-actions">
      <button class="text-button" :disabled="busy" @click="check">检查更新</button>
      <button v-if="nextVersion" class="primary-button" :disabled="busy" @click="install">下载并安装</button>
    </div>
    <p v-if="status" class="setting-note" role="status">{{ status }}</p>
    <p v-if="error" class="feedback error" role="alert">{{ error }}</p>
  </div>
</template>
