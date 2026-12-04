<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { invoke } from '@tauri-apps/api/core';
import { listen, type UnlistenFn } from '@tauri-apps/api/event';
import { drawAnnotation, type Annotation, type Point, type ShapeTool } from './captureAnnotations';
import { messageOf } from './types';

type CaptureInfo = { generation: number; width: number; height: number };
type Selection = Point & { width: number; height: number };
type Tool = 'select' | ShapeTool | 'text';
type TextEdit = Point & { text: string; width: number };

const surface = ref<HTMLDivElement>();
const preview = ref('');
const selection = ref<Selection>();
const pixels = ref<Selection>();
const message = ref('');
const toolbar = ref<HTMLDivElement>();
const toolbarPosition = ref<Point>({ x: 8, y: 8 });
const annotationLayer = ref<HTMLCanvasElement>();
const textInput = ref<HTMLInputElement>();
const selectionReady = ref(false);
const pending = ref(false);
const tool = ref<Tool>('select');
const annotations = ref<Annotation[]>([]);
const draft = ref<Annotation>();
const textEdit = ref<TextEdit>();
const tools = [
  { id: 'select', title: '选区' }, { id: 'rectangle', title: '矩形' },
  { id: 'arrow', title: '箭头' }, { id: 'text', title: '文字' },
] as const;
const selectionStyle = computed(() => {
  const region = selection.value;
  return region && { left: `${region.x}px`, top: `${region.y}px`, width: `${region.width}px`, height: `${region.height}px` };
});

let session: CaptureInfo | undefined;
let anchor: Point | undefined;
let pointerId: number | undefined;
let drawing: ShapeTool | undefined;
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
  selectionReady.value = false;
  message.value = '';
  tool.value = 'select';
  annotations.value = [];
  draft.value = undefined;
  textEdit.value = undefined;
  anchor = undefined;
  pointerId = undefined;
  drawing = undefined;
  pending.value = false;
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
  if (!session || pending.value) return;
  const generation = session.generation;
  reset();
  await invoke('cancel_capture', { generation, error });
}

function point(event: MouseEvent) {
  return {
    x: Math.min(innerWidth, Math.max(0, event.clientX)),
    y: Math.min(innerHeight, Math.max(0, event.clientY)),
  };
}

function inSelection(position: Point, region: Selection) {
  return position.x >= region.x && position.y >= region.y
    && position.x <= region.x + region.width && position.y <= region.y + region.height;
}

function relativePoint(position: Point, region: Selection): Point {
  return {
    x: Math.max(0, Math.min(region.width, position.x - region.x)),
    y: Math.max(0, Math.min(region.height, position.y - region.y)),
  };
}

function positionToolbar() {
  if (!selection.value || !toolbar.value) return;
  const { x, y, width, height } = selection.value;
  const { width: barWidth, height: barHeight } = toolbar.value.getBoundingClientRect();
  const below = y + height + 8;
  const above = y - barHeight - 8;
  toolbarPosition.value = {
    x: Math.max(8, Math.min(x + width - barWidth, innerWidth - barWidth - 8)),
    y: below + barHeight <= innerHeight - 8 ? below : Math.max(8, above >= 8 ? above : y + height - barHeight - 8),
  };
}

function startText(position: Point, region: Selection) {
  const x = Math.min(position.x, Math.max(0, region.width - 56));
  textEdit.value = {
    x,
    y: Math.min(position.y, Math.max(0, region.height - 28)),
    width: Math.min(230, region.width - x),
    text: '',
  };
  nextTick(() => textInput.value?.focus({ preventScroll: true }));
}

function commitText() {
  const edit = textEdit.value;
  textEdit.value = undefined;
  const text = edit?.text.trim();
  if (edit && text) annotations.value = [...annotations.value, { kind: 'text', at: edit, text }];
}

function placeText(event: MouseEvent) {
  const region = selection.value;
  if (tool.value !== 'text' || !selectionReady.value || !region || pending.value) return;
  const position = point(event);
  if (!inSelection(position, region)) return;
  commitText();
  startText(relativePoint(position, region), region);
}

function down(event: PointerEvent) {
  if (event.button !== 0 || !session || pending.value || pointerId !== undefined) return;
  const position = point(event);
  commitText();
  const region = selectionReady.value ? selection.value : undefined;
  if (region && inSelection(position, region)) {
    if (tool.value === 'select' || tool.value === 'text') return;
    drawing = tool.value;
    anchor = relativePoint(position, region);
  } else {
    if (region && tool.value !== 'select') return;
    selectionReady.value = false;
    annotations.value = [];
    anchor = position;
  }
  pointerId = event.pointerId;
  surface.value?.setPointerCapture(pointerId);
  surface.value?.focus({ preventScroll: true });
  message.value = '';
  updateDrag(event);
}

function updateDrag(event: PointerEvent) {
  if (!session || !anchor || event.pointerId !== pointerId) return;
  const end = point(event);
  if (drawing && selection.value) {
    draft.value = { kind: drawing, from: anchor, to: relativePoint(end, selection.value) };
    return;
  }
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
    if (lastMove) updateDrag(lastMove);
    lastMove = undefined;
  });
}

function up(event: PointerEvent) {
  if (event.pointerId !== pointerId || !session) return;
  cancelAnimationFrame(moveFrame);
  moveFrame = 0;
  lastMove = undefined;
  updateDrag(event);
  anchor = undefined;
  pointerId = undefined;
  if (drawing) {
    const mark = draft.value;
    if (mark && mark.kind !== 'text' && Math.hypot(mark.to.x - mark.from.x, mark.to.y - mark.from.y) >= 3) {
      annotations.value = [...annotations.value, mark];
    }
    drawing = undefined;
    draft.value = undefined;
    return;
  }
  const region = pixels.value;
  if (!region || region.width < 2 || region.height < 2) {
    selection.value = undefined;
    pixels.value = undefined;
    return;
  }
  selectionReady.value = true;
  nextTick(positionToolbar);
}

function drawMarks() {
  const canvas = annotationLayer.value;
  const region = selection.value;
  const ctx = canvas?.getContext('2d');
  if (!canvas || !region || !ctx) return;
  ctx.setTransform(canvas.width / region.width, 0, 0, canvas.height / region.height, 0, 0);
  ctx.clearRect(0, 0, region.width, region.height);
  for (const mark of annotations.value) drawAnnotation(ctx, mark);
  if (draft.value) drawAnnotation(ctx, draft.value);
}

watch([annotationLayer, annotations, draft], drawMarks, { flush: 'post' });

async function copySelection() {
  const region = pixels.value;
  if (!session || !selectionReady.value || !region || pointerId !== undefined || pending.value) return;
  const current = session;
  pending.value = true;
  message.value = '';
  commitText();
  try {
    const metadata = { generation: current.generation, selection: region };
    if (annotations.value.length) {
      await nextTick();
      if (session !== current) return;
      const canvas = annotationLayer.value;
      if (!canvas) throw new Error('无法生成截图标注。');
      drawMarks();
      const blob = await new Promise<Blob>((resolve, reject) => {
        canvas.toBlob((value) => value ? resolve(value) : reject(new Error('无法生成截图标注。')));
      });
      const marks = await blob.arrayBuffer();
      if (session !== current) return;
      await invoke('copy_capture', marks, { headers: { 'x-mygui-capture': JSON.stringify(metadata) } });
    } else {
      await invoke('copy_capture', metadata);
    }
    if (session === current) reset();
  } catch (error) {
    if (session === current) {
      message.value = messageOf(error);
      pending.value = false;
    }
  }
}

function abortDrag() {
  if (pointerId === undefined) return;
  cancelAnimationFrame(moveFrame);
  moveFrame = 0;
  lastMove = undefined;
  pointerId = undefined;
  anchor = undefined;
  if (drawing) draft.value = undefined;
  else {
    selection.value = undefined;
    pixels.value = undefined;
  }
  drawing = undefined;
}

function chooseTool(next: Tool) {
  commitText();
  tool.value = next;
  surface.value?.focus({ preventScroll: true });
}

function undo() {
  commitText();
  annotations.value = annotations.value.slice(0, -1);
  surface.value?.focus({ preventScroll: true });
}

function keydown(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229) return;
  if (textEdit.value && event.target === textInput.value && (event.key === 'Enter' || event.key === 'Escape')) {
    event.preventDefault();
    if (event.key === 'Enter') commitText();
    else textEdit.value = undefined;
    surface.value?.focus({ preventScroll: true });
  } else if (event.key === 'Escape') {
    event.preventDefault();
    void cancel();
  } else if (event.key === 'Enter' && event.target === surface.value) {
    event.preventDefault();
    if (!event.repeat) void copySelection();
  } else if (event.ctrlKey && event.key.toLowerCase() === 'z' && event.target !== textInput.value) {
    event.preventDefault();
    if (!pending.value && pointerId === undefined && annotations.value.length) undo();
  }
}

onMounted(async () => {
  unlisten = await listen<CaptureInfo>('capture-ready', ({ payload }) => { void load(payload); });
  const info = await invoke<CaptureInfo | null>('capture_info');
  if (info) void load(info);
});
onUnmounted(() => { unlisten?.(); reset(); });
</script>

<template>
  <div ref="surface" class="capture-surface" tabindex="0" aria-label="截图区域" @keydown="keydown"
    @contextmenu.prevent="cancel()" @click="placeText" @pointerdown="down" @pointermove="move" @pointerup="up"
    @pointercancel="abortDrag" @lostpointercapture="abortDrag">
    <img v-if="preview" :src="preview" class="capture-preview" alt="" draggable="false">
    <div v-if="selection" class="capture-selection" :style="selectionStyle">
      <canvas v-if="selectionReady && pixels && (annotations.length || draft)" ref="annotationLayer" class="capture-annotations" :width="pixels.width" :height="pixels.height" />
      <input v-if="textEdit" ref="textInput" v-model="textEdit.text" class="capture-text"
        :style="{ left: `${textEdit.x}px`, top: `${textEdit.y}px`, width: `${textEdit.width}px` }"
        aria-label="截图标注文字" maxlength="160" placeholder="输入文字" @pointerdown.stop @click.stop>
    </div>
    <div v-else class="capture-shade" />
    <div v-if="selectionReady" ref="toolbar" class="capture-toolbar" aria-label="截图工具"
      :style="{ left: `${toolbarPosition.x}px`, top: `${toolbarPosition.y}px` }" @pointerdown.stop @click.stop>
      <button v-for="item in tools" :key="item.id" :aria-pressed="tool === item.id" :disabled="pending" @click="chooseTool(item.id)">{{ item.title }}</button>
      <button :disabled="pending || !annotations.length" title="撤销（Ctrl+Z）" @click="undo">撤销</button>
      <button :disabled="pending" title="取消（Esc）" @click="cancel()">取消</button>
      <button class="capture-copy" :disabled="pending" title="复制（Enter）" @click="copySelection">复制 <kbd>↵</kbd></button>
    </div>
    <p class="capture-hint" role="status">{{ message || (pixels ? `${pixels.width} × ${pixels.height}` : '拖动选择截图区域 · Esc 取消') }}</p>
  </div>
</template>
