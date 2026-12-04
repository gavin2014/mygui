<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { convertFileSrc, invoke } from '@tauri-apps/api/core';
import { listen, type UnlistenFn } from '@tauri-apps/api/event';
import { drawAnnotation, type Annotation, type Point, type ShapeAnnotation, type ShapeTool } from './captureAnnotations';
import { messageOf } from './types';

type CaptureInfo = { generation: number; width: number; height: number };
type Selection = Point & { width: number; height: number };
type Tool = 'select' | ShapeTool | 'text';
type TextEdit = Point & { text: string; width: number };
type Drag = { id: number; anchor: Point; shape?: ShapeTool };

const surface = ref<HTMLDivElement>();
const preview = ref('');
const previewElement = ref<HTMLImageElement>();
const selection = ref<Selection>();
const pixels = ref<Selection>();
const message = ref('');
const toolbar = ref<HTMLDivElement>();
const toolbarPosition = ref<Point>({ x: 8, y: 8 });
const annotationLayer = ref<HTMLCanvasElement>();
const draftLayer = ref<HTMLCanvasElement>();
const feedbackGeneration = ref<number>();
const textInput = ref<HTMLInputElement>();
const selectionReady = ref(false);
const pending = ref(false);
const tool = ref<Tool>('select');
const annotations = ref<Annotation[]>([]);
const draft = ref<ShapeAnnotation>();
const textEdit = ref<TextEdit>();
const tools = [
  { id: 'select', title: '选区' }, { id: 'rectangle', title: '矩形' },
  { id: 'arrow', title: '箭头' }, { id: 'text', title: '文字' },
] as const;
const selectionStyle = computed(() => {
  const region = selection.value;
  return region && { left: `${region.x}px`, top: `${region.y}px`, width: `${region.width}px`, height: `${region.height}px` };
});
const shadeStyle = computed(() => {
  const region = selection.value;
  return region && {
    '--selection-top': `${region.y}px`,
    '--selection-left': `${region.x}px`,
    '--selection-right': `${region.x + region.width}px`,
    '--selection-bottom': `${region.y + region.height}px`,
  };
});

let session: CaptureInfo | undefined;
let drag: Drag | undefined;
const listeners: UnlistenFn[] = [];
let lifecycleTimer: number | undefined;
let disposed = false;
let moveFrame = 0;
let lastMove: PointerEvent | undefined;

function stopMove() {
  cancelAnimationFrame(moveFrame);
  moveFrame = 0;
  lastMove = undefined;
}

function reset() {
  stopMove();
  clearTimeout(lifecycleTimer);
  preview.value = '';
  feedbackGeneration.value = undefined;
  session = undefined;
  selection.value = undefined;
  pixels.value = undefined;
  selectionReady.value = false;
  message.value = '';
  tool.value = 'select';
  annotations.value = [];
  draft.value = undefined;
  textEdit.value = undefined;
  drag = undefined;
  pending.value = false;
}

async function load(info: CaptureInfo) {
  if (session?.generation === info.generation) return;
  reset();
  session = info;
  try {
    preview.value = convertFileSrc(`${info.generation}.bmp`, 'capture-preview');
    await nextTick();
    if (session !== info) return;
    if (!previewElement.value) throw new Error('无法读取截图预览。');
    await previewElement.value.decode();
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
  if (event.detail > 1 || tool.value !== 'text' || !selectionReady.value || !region || pending.value) return;
  const position = point(event);
  if (!inSelection(position, region)) return;
  commitText();
  startText(relativePoint(position, region), region);
}

function doubleClick(event: MouseEvent) {
  if (event.target === textInput.value && textEdit.value?.text) return;
  if (!selection.value || !inSelection(point(event), selection.value)) return;
  void copySelection();
}

function down(event: PointerEvent) {
  if (event.button !== 0 || !session || pending.value || drag) return;
  const position = point(event);
  commitText();
  const region = selectionReady.value ? selection.value : undefined;
  if (region && inSelection(position, region)) {
    if (tool.value === 'select' || tool.value === 'text') return;
    drag = { id: event.pointerId, anchor: relativePoint(position, region), shape: tool.value };
  } else {
    if (region && tool.value !== 'select') return;
    selectionReady.value = false;
    annotations.value = [];
    drag = { id: event.pointerId, anchor: position };
  }
  surface.value?.setPointerCapture(drag.id);
  surface.value?.focus({ preventScroll: true });
  message.value = '';
  updateDrag(event);
}

function updateDrag(event: PointerEvent) {
  if (!session || !drag || event.pointerId !== drag.id) return;
  const { anchor, shape } = drag;
  const end = point(event);
  if (shape && selection.value) {
    draft.value = { kind: shape, from: anchor, to: relativePoint(end, selection.value) };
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
  if (event.pointerId !== drag?.id) return;
  lastMove = event;
  if (moveFrame) return;
  moveFrame = requestAnimationFrame(() => {
    moveFrame = 0;
    if (lastMove) updateDrag(lastMove);
    lastMove = undefined;
  });
}

function up(event: PointerEvent) {
  if (!drag || event.pointerId !== drag.id) return;
  stopMove();
  updateDrag(event);
  const { shape } = drag;
  drag = undefined;
  if (shape) {
    const mark = draft.value;
    if (mark && Math.hypot(mark.to.x - mark.from.x, mark.to.y - mark.from.y) >= 3) {
      annotations.value = [...annotations.value, mark];
    }
    draft.value = undefined;
    return;
  }
  const region = pixels.value;
  if (!region || region.width < 2 || region.height < 2 || !selection.value?.width || !selection.value.height) {
    selection.value = undefined;
    pixels.value = undefined;
    return;
  }
  selectionReady.value = true;
  nextTick(positionToolbar);
}

function drawMarks(canvas: HTMLCanvasElement, region: Selection, marks: Annotation[]) {
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('无法生成截图标注。');
  ctx.setTransform(canvas.width / region.width, 0, 0, canvas.height / region.height, 0, 0);
  ctx.clearRect(0, 0, region.width, region.height);
  for (const mark of marks) drawAnnotation(ctx, mark);
}

watch([annotationLayer, annotations], () => {
  if (annotationLayer.value && selection.value) drawMarks(annotationLayer.value, selection.value, annotations.value);
}, { flush: 'post' });
watch([draftLayer, draft], () => {
  if (draftLayer.value && selection.value && draft.value) drawMarks(draftLayer.value, selection.value, [draft.value]);
}, { flush: 'post' });

async function copySelection() {
  const region = pixels.value;
  const displayRegion = selection.value;
  if (!session || !selectionReady.value || !region || !displayRegion || drag || pending.value) return;
  const current = session;
  pending.value = true;
  message.value = '';
  commitText();
  try {
    const metadata = { generation: current.generation, selection: region };
    if (annotations.value.length) {
      const canvas = document.createElement('canvas');
      canvas.width = region.width;
      canvas.height = region.height;
      drawMarks(canvas, displayRegion, annotations.value);
      const blob = await new Promise<Blob>((resolve, reject) => {
        canvas.toBlob((value) => value ? resolve(value) : reject(new Error('无法生成截图标注。')));
      });
      const marks = await blob.arrayBuffer();
      if (session !== current) return;
      await invoke('copy_capture', marks, { headers: { 'x-mygui-capture': JSON.stringify(metadata) } });
    } else {
      await invoke('copy_capture', metadata);
    }
  } catch (error) {
    if (session === current) {
      message.value = messageOf(error);
      pending.value = false;
    }
    return;
  }
  if (session !== current) return;
  reset();
  const generation = current.generation;
  feedbackGeneration.value = generation;
  await nextTick();
  if (feedbackGeneration.value !== generation) return;
  try {
    await invoke('show_capture_feedback', { generation });
    if (feedbackGeneration.value === generation) {
      lifecycleTimer = window.setTimeout(() => {
        void invoke('hide_capture_feedback', { generation });
      }, 1200);
    }
  } catch {
    await invoke('cancel_capture', { generation });
  }
}

function abortDrag(event: PointerEvent) {
  if (!drag || event.pointerId !== drag.id) return;
  stopMove();
  if (drag.shape) draft.value = undefined;
  else {
    selection.value = undefined;
    pixels.value = undefined;
  }
  drag = undefined;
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
    if (!pending.value && !drag && annotations.value.length) undo();
  }
}

onMounted(async () => {
  let eventReceived = false;
  const subscriptions = await Promise.all([
    listen<CaptureInfo>('capture-ready', ({ payload }) => {
      eventReceived = true;
      void load(payload);
    }),
    listen<number>('capture-parked', ({ payload: generation }) => {
      eventReceived = true;
      if ((session?.generation ?? feedbackGeneration.value ?? generation) !== generation) return;
      reset();
      lifecycleTimer = window.setTimeout(() => {
        void invoke('retire_capture', { generation });
      }, 30_000);
    }),
  ]);
  if (disposed) {
    for (const unlisten of subscriptions) unlisten();
    return;
  }
  listeners.push(...subscriptions);
  if (eventReceived) return;
  const info = await invoke<CaptureInfo | null>('capture_info');
  if (info && !disposed && !eventReceived) void load(info);
});
onUnmounted(() => {
  disposed = true;
  for (const unlisten of listeners) unlisten();
  reset();
});
</script>

<template>
  <p v-if="feedbackGeneration !== undefined" class="capture-feedback" role="status">已复制到剪贴板</p>
  <div v-else ref="surface" class="capture-surface" tabindex="0" aria-label="截图区域" @keydown="keydown"
    @contextmenu.prevent="cancel()" @click="placeText" @dblclick="doubleClick" @pointerdown="down" @pointermove="move" @pointerup="up"
    @pointercancel="abortDrag" @lostpointercapture="abortDrag">
    <img v-if="preview" ref="previewElement" :src="preview" class="capture-preview" alt="" draggable="false">
    <div class="capture-mask" :style="shadeStyle" aria-hidden="true">
      <div /><div /><div /><div />
    </div>
    <div v-if="selection" class="capture-selection" :style="selectionStyle">
      <canvas v-if="selectionReady && annotations.length" ref="annotationLayer" class="capture-annotations" :width="Math.ceil(selection.width)" :height="Math.ceil(selection.height)" />
      <canvas v-if="selectionReady && draft" ref="draftLayer" class="capture-annotations" :width="Math.ceil(selection.width)" :height="Math.ceil(selection.height)" />
      <input v-if="textEdit" ref="textInput" v-model="textEdit.text" class="capture-text"
        :style="{ left: `${textEdit.x}px`, top: `${textEdit.y}px`, width: `${textEdit.width}px` }"
        aria-label="截图标注文字" maxlength="160" placeholder="输入文字" @pointerdown.stop @click.stop>
    </div>
    <div v-if="selectionReady" ref="toolbar" class="capture-toolbar" aria-label="截图工具"
      :style="{ left: `${toolbarPosition.x}px`, top: `${toolbarPosition.y}px` }" @pointerdown.stop @click.stop @dblclick.stop>
      <button v-for="item in tools" :key="item.id" :aria-pressed="tool === item.id" :disabled="pending" @click="chooseTool(item.id)">{{ item.title }}</button>
      <button :disabled="pending || !annotations.length" title="撤销（Ctrl+Z）" @click="undo">撤销</button>
      <button :disabled="pending" title="取消（Esc）" @click="cancel()">取消</button>
      <button class="capture-copy" :disabled="pending" title="复制（双击选区或 Enter）" @click="copySelection">复制 <kbd>↵</kbd></button>
    </div>
    <p class="capture-hint" role="status">{{ message || (pixels ? `${pixels.width} × ${pixels.height}` : '拖动选择截图区域 · Esc 取消') }}</p>
  </div>
</template>
