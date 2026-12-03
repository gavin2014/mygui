<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue';
import { invoke } from '@tauri-apps/api/core';
import { listen, type UnlistenFn } from '@tauri-apps/api/event';
import { messageOf } from './types';

type CaptureInfo = { generation: number; width: number; height: number };
type Point = { x: number; y: number };
type Selection = Point & { width: number; height: number };

const surface = ref<HTMLDivElement>();
const preview = ref('');
const selection = ref<Selection>();
const pixels = ref<Selection>();
const message = ref('');
let session: CaptureInfo | undefined;
let anchor: Point | undefined;
let pointerId: number | undefined;
let pending = false;
let unlisten: UnlistenFn | undefined;
let moveFrame = 0;
let lastMove: PointerEvent | undefined;

function reset() {
  cancelAnimationFrame(moveFrame);
  moveFrame = 0;
  lastMove = undefined;
  if (preview.value) URL.revokeObjectURL(preview.value);
  preview.value = '';
  session = undefined;
  selection.value = undefined;
  pixels.value = undefined;
  message.value = '';
  anchor = undefined;
  pointerId = undefined;
  pending = false;
}

async function load(info: CaptureInfo) {
  if (session?.generation === info.generation) return;
  reset();
  session = info;
  try {
    const bytes = await invoke<ArrayBuffer>('capture_preview', { generation: info.generation });
    if (session !== info) return;
    const url = URL.createObjectURL(new Blob([bytes], { type: 'image/png' }));
    preview.value = url;
    const image = new Image();
    image.src = url;
    await image.decode();
    if (session !== info) return;
    await invoke('show_capture', { generation: info.generation });
    if (session === info) surface.value?.focus({ preventScroll: true });
  } catch (error) {
    if (session === info) await cancel(`截图失败。${messageOf(error)}`);
  }
}

async function cancel(error?: string) {
  if (!session || pending) return;
  const generation = session.generation;
  reset();
  await invoke('cancel_capture', { generation, error });
}

function point(event: PointerEvent) {
  return {
    x: Math.min(innerWidth, Math.max(0, event.clientX)),
    y: Math.min(innerHeight, Math.max(0, event.clientY)),
  };
}

function down(event: PointerEvent) {
  if (event.button !== 0 || !session || pending || pointerId !== undefined) return;
  anchor = point(event);
  pointerId = event.pointerId;
  surface.value?.setPointerCapture(pointerId);
  message.value = '';
  move(event);
}

function updateSelection(event: PointerEvent) {
  if (!session || !anchor || event.pointerId !== pointerId) return;
  const end = point(event);
  const x = Math.min(anchor.x, end.x);
  const y = Math.min(anchor.y, end.y);
  const right = Math.max(anchor.x, end.x);
  const bottom = Math.max(anchor.y, end.y);
  selection.value = { x, y, width: right - x, height: bottom - y };
  const px = Math.floor(x * session.width / innerWidth);
  const py = Math.floor(y * session.height / innerHeight);
  pixels.value = { x: px, y: py, width: Math.ceil(right * session.width / innerWidth) - px,
    height: Math.ceil(bottom * session.height / innerHeight) - py };
}

function move(event: PointerEvent) {
  if (!anchor || event.pointerId !== pointerId) return;
  lastMove = event;
  if (moveFrame) return;
  moveFrame = requestAnimationFrame(() => {
    moveFrame = 0;
    if (lastMove) updateSelection(lastMove);
    lastMove = undefined;
  });
}

async function up(event: PointerEvent) {
  if (event.pointerId !== pointerId || !session) return;
  cancelAnimationFrame(moveFrame);
  moveFrame = 0;
  lastMove = undefined;
  updateSelection(event);
  anchor = undefined;
  pointerId = undefined;
  const region = pixels.value;
  if (!region || region.width < 2 || region.height < 2) {
    selection.value = undefined;
    pixels.value = undefined;
    return;
  }
  pending = true;
  const current = session;
  try {
    await invoke('copy_capture', { generation: current.generation, selection: region });
    if (session === current) reset();
  } catch (error) {
    if (session === current) {
      message.value = messageOf(error);
      pending = false;
    }
  }
}

function abortDrag() {
  if (pointerId === undefined) return;
  pointerId = undefined;
  anchor = undefined;
  selection.value = undefined;
  pixels.value = undefined;
}

onMounted(async () => {
  unlisten = await listen<CaptureInfo>('capture-ready', ({ payload }) => { void load(payload); });
  const info = await invoke<CaptureInfo | null>('capture_info');
  if (info) void load(info);
});
onUnmounted(() => { unlisten?.(); reset(); });
</script>

<template>
  <div ref="surface" class="capture-surface" tabindex="0" aria-label="截图区域" @keydown.esc.prevent="cancel()"
    @contextmenu.prevent="cancel()" @pointerdown="down" @pointermove="move" @pointerup="up"
    @pointercancel="abortDrag" @lostpointercapture="abortDrag">
    <img v-if="preview" :src="preview" class="capture-preview" alt="" draggable="false">
    <div v-if="selection" class="capture-selection" :style="{ left: `${selection.x}px`, top: `${selection.y}px`, width: `${selection.width}px`, height: `${selection.height}px` }" />
    <div v-else class="capture-shade" />
    <p class="capture-hint" role="status">{{ message || (pixels ? `${pixels.width} × ${pixels.height} · 松开复制` : '拖动选择截图区域 · Esc 取消') }}</p>
  </div>
</template>
