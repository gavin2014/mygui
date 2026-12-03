<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref } from 'vue';
import { invoke } from '@tauri-apps/api/core';
import { listen, type UnlistenFn } from '@tauri-apps/api/event';
import { getCurrentWindow } from '@tauri-apps/api/window';

type Pin = { generation: number; maxWidth: number; maxHeight: number } & (
  { kind: 'image'; url: string; width: number; height: number } | { kind: 'text'; text: string }
);
const url = ref('');
const alt = ref('');
const listeners: UnlistenFn[] = [];
let generation = 0;
const headerSize = 34;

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

async function receive(pin: Pin) {
  generation = pin.generation;
  const drawable = pin.kind === 'image' ? pin : drawText(pin.text, pin.maxWidth, pin.maxHeight - headerSize);
  const pending = new Image();
  pending.src = drawable.url;
  await pending.decode();
  if (generation !== pin.generation) return;
  url.value = drawable.url;
  alt.value = pin.kind === 'text' ? pin.text : '剪贴板图片';
  await nextTick();
  if (generation !== pin.generation) return;
  await invoke('show_pin', { generation, width: drawable.width, height: drawable.height + headerSize });
}

onMounted(async () => {
  const load = async () => {
    const pin = await invoke<Pin | null>('take_pin_content');
    if (pin) await receive(pin);
  };
  const refresh = () => { void load().catch((error) => console.error('贴图失败', error)); };
  listeners.push(await listen('pin-content', refresh));
  refresh();
});
onUnmounted(() => { generation = 0; listeners.forEach((stop) => stop()); });
</script>

<template>
  <div class="pin-window">
    <header class="pin-bar" @mousedown.self="getCurrentWindow().startDragging()">
      <span data-tauri-drag-region>贴图</span>
      <button class="icon-button" title="取消贴图（Esc）" aria-label="取消贴图" @click="invoke('dismiss_pin')">×</button>
    </header>
    <img v-if="url" :src="url" :alt="alt" draggable="false" @mousedown.left="getCurrentWindow().startDragging()">
  </div>
</template>
