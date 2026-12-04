<script setup lang="ts">
import { nextTick, onMounted, ref } from 'vue';
import { invoke } from '@tauri-apps/api/core';
import { getCurrentWindow } from '@tauri-apps/api/window';

type Pin = { maxWidth: number; maxHeight: number } & (
  { kind: 'image'; url: string; width: number; height: number } | { kind: 'text'; text: string }
);
const pinWindow = getCurrentWindow();
const url = ref('');
const alt = ref('');
const alwaysOnTop = ref(true);
const menu = ref<HTMLElement>();
const menuPosition = ref<{ left: string; top: string }>();

function drawText(text: string, maxWidth: number, maxHeight: number) {
  const canvas = document.createElement('canvas');
  const context = canvas.getContext('2d')!;
  const font = '16px "Microsoft YaHei UI", "Segoe UI", sans-serif';
  const lineHeight = 26;
  const padding = 18;
  const wrapWidth = Math.min(640, maxWidth) - padding * 2;
  const maxLines = Math.max(1, Math.floor((maxHeight - padding * 2) / lineHeight));
  const segmenter = new Intl.Segmenter();
  context.font = font;
  const lines: string[] = [];
  for (const paragraph of text.replace(/\r\n?/g, '\n').replace(/\t/g, '    ').split('\n')) {
    let line = '';
    for (const { segment } of segmenter.segment(paragraph)) {
      if (line && context.measureText(line + segment).width > wrapWidth) {
        lines.push(line);
        line = '';
        if (lines.length > maxLines) break;
      }
      line += segment;
    }
    lines.push(line);
    if (lines.length > maxLines) break;
  }
  if (lines.length > maxLines) {
    lines.length = maxLines;
    let tail = lines[maxLines - 1];
    while (tail && context.measureText(tail + '…').width > wrapWidth) tail = tail.slice(0, -1);
    lines[maxLines - 1] = tail + '…';
  }
  const width = Math.min(maxWidth, Math.max(160, Math.ceil(Math.max(...lines.map((line) => context.measureText(line).width))) + padding * 2));
  const height = Math.min(maxHeight, lines.length * lineHeight + padding * 2);
  const density = Math.min(2, window.devicePixelRatio || 1);
  canvas.width = Math.round(width * density);
  canvas.height = Math.round(height * density);
  context.scale(density, density);
  context.fillStyle = '#10151d';
  context.fillRect(0, 0, width, height);
  context.font = font;
  context.fillStyle = '#eef4fa';
  context.textBaseline = 'top';
  lines.forEach((line, i) => context.fillText(line, padding, padding + i * lineHeight));
  return { url: canvas.toDataURL('image/png'), width, height };
}

async function openMenu(event: MouseEvent) {
  const { clientX, clientY } = event;
  menuPosition.value = { left: '10px', top: '10px' };
  await nextTick();
  if (!menu.value) return;
  const { width, height } = menu.value.getBoundingClientRect();
  menuPosition.value = {
    left: `${Math.max(10, Math.min(clientX, window.innerWidth - width - 10))}px`,
    top: `${Math.max(10, Math.min(clientY, window.innerHeight - height - 10))}px`,
  };
}

function movePin() {
  if (menuPosition.value) menuPosition.value = undefined;
  else void invoke('drag_pin', { resize: false }).catch(console.error);
}

function resizePin() {
  menuPosition.value = undefined;
  void invoke('drag_pin', { resize: true }).catch(console.error);
}

async function toggleAlwaysOnTop() {
  const next = !alwaysOnTop.value;
  menuPosition.value = undefined;
  await pinWindow.setAlwaysOnTop(next);
  alwaysOnTop.value = next;
}

onMounted(async () => {
  try {
    const pin = await invoke<Pin | null>('take_pin_content');
    if (!pin) throw new Error('找不到剪贴板内容。');
    const drawable = pin.kind === 'image' ? pin : drawText(pin.text, pin.maxWidth, pin.maxHeight);
    const pending = new Image();
    pending.src = drawable.url;
    await pending.decode();
    url.value = drawable.url;
    alt.value = pin.kind === 'text' ? pin.text : '剪贴板图片';
    await nextTick();
    await invoke('show_pin', { width: drawable.width, height: drawable.height });
  } catch (error) {
    console.error('贴图失败', error);
    await invoke('dismiss_pin');
  }
});
</script>

<template>
  <div class="pin-window" @mousedown.left="movePin" @contextmenu.prevent="openMenu">
    <img v-if="url" :src="url" :alt="alt" draggable="false">
    <div class="pin-resize" title="拖拽缩放" @mousedown.left.stop.prevent="resizePin" />
    <div v-if="menuPosition" ref="menu" class="pin-menu" :style="menuPosition" aria-label="贴图操作"
      @mousedown.stop @contextmenu.stop.prevent>
      <button :aria-pressed="alwaysOnTop" @click="toggleAlwaysOnTop">{{ alwaysOnTop ? '取消置顶' : '设为置顶' }}</button>
      <button @click="invoke('dismiss_pin')">关闭贴图</button>
    </div>
  </div>
</template>
