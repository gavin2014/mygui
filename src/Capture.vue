<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue';
import { convertFileSrc, invoke } from '@tauri-apps/api/core';
import { listen, type UnlistenFn } from '@tauri-apps/api/event';
import { drawAnnotation, type Annotation, type Point, type ShapeAnnotation, type ShapeTool } from './captureAnnotations';
import { messageOf } from './types';

type CaptureInfo = { generation: number; width: number; height: number };
type Selection = Point & { width: number; height: number };
type Tool = 'select' | ShapeTool | 'text';
type TextEdit = Point & { text: string; width: number };
const edges = ['n', 's', 'e', 'w', 'nw', 'ne', 'sw', 'se'] as const;
type Edge = typeof edges[number];
type Drag = { id: number; anchor: Point } & (
  | { kind: 'create'; previous?: Selection }
  | { kind: 'move'; start: Selection }
  | { kind: 'resize'; start: Selection; edge: Edge }
  | { kind: 'shape'; tool: ShapeTool }
);

const surface = ref<HTMLDivElement>();
const preview = ref('');
const previewElement = ref<HTMLImageElement>();
const pixels = shallowRef<Selection>();
const session = shallowRef<CaptureInfo>();
const drag = shallowRef<Drag>();
const viewport = shallowRef({ width: innerWidth, height: innerHeight });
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
const draft = shallowRef<ShapeAnnotation>();
const textEdit = ref<TextEdit>();
const tools = [
  { id: 'select', title: '移动选区' }, { id: 'rectangle', title: '矩形' },
  { id: 'arrow', title: '箭头' }, { id: 'text', title: '文字' },
] as const;
const displayScale = computed(() => ({
  x: viewport.value.width / (session.value?.width || viewport.value.width || 1),
  y: viewport.value.height / (session.value?.height || viewport.value.height || 1),
}));
const selection = computed(() => pixels.value && toDisplay(pixels.value));
const adjusting = computed(() => drag.value && drag.value.kind !== 'shape' ? drag.value.kind : undefined);
const toolbarVisible = computed(() => selectionReady.value && !adjusting.value);
const marksRegion = computed(() => drag.value?.kind === 'resize' ? toDisplay(drag.value.start) : selection.value);
const marksStyle = computed(() => {
  const region = marksRegion.value;
  const current = selection.value;
  if (!region || !current) return;
  return {
    width: `${region.width}px`, height: `${region.height}px`,
    transform: drag.value?.kind === 'resize'
      ? `translate(${region.x - current.x}px, ${region.y - current.y}px)`
      : undefined,
  };
});
const selectionStyle = computed(() => {
  const region = selection.value;
  return region && {
    transform: `translate(${region.x}px, ${region.y}px)`,
    width: `${region.width}px`, height: `${region.height}px`,
  };
});
const dimensionsStyle = computed(() => {
  if (!selection.value) return;
  const { x, y } = selection.value;
  const left = clamp(x, 6, Math.max(6, viewport.value.width - 116));
  const toolbarAbove = toolbarVisible.value && toolbarPosition.value.y < y;
  const top = y >= 34 && !toolbarAbove ? y - 30 : y + 8;
  return { transform: `translate(${left}px, ${top}px)` };
});

const listeners: UnlistenFn[] = [];
let lifecycleTimer: number | undefined;
let disposed = false;
let moveFrame = 0;
let lastMove: PointerEvent | undefined;
let lastDraft: ShapeAnnotation | undefined;

function stopMove() {
  cancelAnimationFrame(moveFrame);
  moveFrame = 0;
  lastMove = undefined;
}

function reset() {
  stopMove();
  endDrag();
  clearTimeout(lifecycleTimer);
  preview.value = '';
  feedbackGeneration.value = undefined;
  session.value = undefined;
  pixels.value = undefined;
  selectionReady.value = false;
  message.value = '';
  tool.value = 'select';
  annotations.value = [];
  draft.value = undefined;
  lastDraft = undefined;
  textEdit.value = undefined;
  pending.value = false;
}

async function load(info: CaptureInfo) {
  if (session.value?.generation === info.generation) return;
  reset();
  session.value = info;
  try {
    preview.value = convertFileSrc(`${info.generation}.bmp`, 'capture-preview');
    await nextTick();
    if (session.value !== info) return;
    if (!previewElement.value) throw new Error('无法读取截图预览。');
    await previewElement.value.decode();
    if (session.value !== info) return;
    await invoke('show_capture', { generation: info.generation });
    if (session.value === info) {
      resizeViewport();
      surface.value?.focus({ preventScroll: true });
    }
  } catch (error) {
    if (session.value === info) await cancel(`截图失败。${messageOf(error)}`);
  }
}

async function cancel(error?: string) {
  if (!session.value || pending.value) return;
  const generation = session.value.generation;
  reset();
  await invoke('cancel_capture', { generation, error });
}

function clamp(value: number, min: number, max: number) {
  return Math.max(min, Math.min(max, value));
}

function resizeViewport() {
  if (viewport.value.width === innerWidth && viewport.value.height === innerHeight) return;
  viewport.value = { width: innerWidth, height: innerHeight };
}

function toDisplay(region: Selection): Selection {
  const { x, y } = displayScale.value;
  return { x: region.x * x, y: region.y * y, width: region.width * x, height: region.height * y };
}

function pixelPoint(position: Point, info: CaptureInfo): Point {
  const { x, y } = displayScale.value;
  return {
    x: position.x >= viewport.value.width - 1 ? info.width : clamp(Math.round(position.x / x), 0, info.width),
    y: position.y >= viewport.value.height - 1 ? info.height : clamp(Math.round(position.y / y), 0, info.height),
  };
}

function point(event: MouseEvent): Point {
  return {
    x: clamp(event.clientX, 0, viewport.value.width),
    y: clamp(event.clientY, 0, viewport.value.height),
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
  if (!toolbarVisible.value || !selection.value || !toolbar.value) return;
  const { x, y, width, height } = selection.value;
  const { offsetWidth: barWidth, offsetHeight: barHeight } = toolbar.value;
  const below = y + height + 10;
  const above = y - barHeight - 10;
  const maxY = Math.max(8, viewport.value.height - barHeight - 8);
  toolbarPosition.value = {
    x: clamp(x + width - barWidth, 8, Math.max(8, viewport.value.width - barWidth - 8)),
    y: below <= maxY ? below : clamp(above >= 8 ? above : y + height - barHeight - 12, 8, maxY),
  };
}

watch([toolbar, toolbarVisible, viewport], positionToolbar, { flush: 'post' });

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
  if (!(event.target instanceof HTMLElement) || !event.target.classList.contains('capture-content')) return;
  const position = point(event);
  if (!inSelection(position, region)) return;
  commitText();
  startText(relativePoint(position, region), region);
}

function doubleClick(event: MouseEvent) {
  if (event.target === textInput.value && textEdit.value?.text) return;
  if (event.target instanceof HTMLElement && event.target.dataset.edge) return;
  if (!selection.value || !inSelection(point(event), selection.value)) return;
  void copySelection();
}

function down(event: PointerEvent) {
  const info = session.value;
  if (event.button !== 0 || !info || pending.value || drag.value || !surface.value) return;
  const position = point(event);
  const anchor = pixelPoint(position, info);
  const start = selectionReady.value ? pixels.value : undefined;
  const region = selection.value;
  const edge = event.target instanceof HTMLElement ? event.target.dataset.edge as Edge | undefined : undefined;
  const id = event.pointerId;
  commitText();
  if (start && edge) {
    drag.value = { id, kind: 'resize', anchor, start, edge };
  } else if (start && region && inSelection(position, region)) {
    if (tool.value === 'text') return;
    drag.value = tool.value === 'select'
      ? { id, kind: 'move', anchor, start }
      : { id, kind: 'shape', anchor: relativePoint(position, region), tool: tool.value };
  } else {
    if (start && tool.value !== 'select') return;
    drag.value = { id, kind: 'create', anchor, previous: start };
    selectionReady.value = false;
    pixels.value = { ...anchor, width: 0, height: 0 };
  }
  surface.value.setPointerCapture(id);
  surface.value.focus({ preventScroll: true });
  message.value = '';
}

function updateDrag(position: Point) {
  const info = session.value;
  const active = drag.value;
  if (!info || !active) return;
  const { anchor } = active;
  if (active.kind === 'shape') {
    if (selection.value) {
      draft.value = { kind: active.tool, from: anchor, to: relativePoint(position, selection.value) };
    }
    return;
  }
  const end = pixelPoint(position, info);
  const dx = end.x - anchor.x;
  const dy = end.y - anchor.y;
  let region: Selection;
  if (active.kind === 'create') {
    region = { x: Math.min(anchor.x, end.x), y: Math.min(anchor.y, end.y), width: Math.abs(dx), height: Math.abs(dy) };
  } else if (active.kind === 'move') {
    const { start } = active;
    region = { ...start, x: clamp(start.x + dx, 0, info.width - start.width), y: clamp(start.y + dy, 0, info.height - start.height) };
  } else {
    const { start, edge } = active;
    const right = start.x + start.width;
    const bottom = start.y + start.height;
    const x = edge.includes('w') ? clamp(dx && end.x === 0 ? 0 : start.x + dx, 0, right - 2) : start.x;
    const y = edge.includes('n') ? clamp(dy && end.y === 0 ? 0 : start.y + dy, 0, bottom - 2) : start.y;
    const farX = edge.includes('e') ? clamp(dx && end.x === info.width ? end.x : right + dx, x + 2, info.width) : right;
    const farY = edge.includes('s') ? clamp(dy && end.y === info.height ? end.y : bottom + dy, y + 2, info.height) : bottom;
    region = { x, y, width: farX - x, height: farY - y };
  }
  const current = pixels.value;
  if (!current || current.x !== region.x || current.y !== region.y || current.width !== region.width || current.height !== region.height) {
    pixels.value = region;
  }
}

function move(event: PointerEvent) {
  if (event.pointerId !== drag.value?.id) return;
  lastMove = event;
  if (moveFrame) return;
  moveFrame = requestAnimationFrame(() => {
    moveFrame = 0;
    if (lastMove) updateDrag(point(lastMove));
    lastMove = undefined;
  });
}

function endDrag() {
  const active = drag.value;
  drag.value = undefined;
  if (active && surface.value?.hasPointerCapture(active.id)) surface.value.releasePointerCapture(active.id);
}

function up(event: PointerEvent) {
  const active = drag.value;
  if (!active || event.pointerId !== active.id) return;
  stopMove();
  updateDrag(point(event));
  endDrag();
  if (active.kind === 'shape') {
    const mark = draft.value;
    if (mark && Math.hypot(mark.to.x - mark.from.x, mark.to.y - mark.from.y) >= 3) {
      annotations.value = [...annotations.value, mark];
    }
    draft.value = undefined;
    return;
  }
  const region = pixels.value;
  if (active.kind === 'create') {
    annotations.value = [];
    if (region && region.width >= 2 && region.height >= 2) {
      selectionReady.value = true;
    } else {
      pixels.value = undefined;
    }
  } else if (active.kind === 'resize' && region && annotations.value.length) {
    const { x, y } = displayScale.value;
    const dx = (active.start.x - region.x) * x;
    const dy = (active.start.y - region.y) * y;
    if (dx || dy) {
      const shift = (position: Point) => ({ x: position.x + dx, y: position.y + dy });
      annotations.value = annotations.value.map((mark) => mark.kind === 'text'
        ? { ...mark, at: shift(mark.at) }
        : { ...mark, from: shift(mark.from), to: shift(mark.to) });
    }
  }
}

function markContext(canvas: HTMLCanvasElement, region: Selection) {
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('无法生成截图标注。');
  ctx.setTransform(canvas.width / region.width, 0, 0, canvas.height / region.height, 0, 0);
  return ctx;
}

function drawMarks(canvas: HTMLCanvasElement, region: Selection, marks: Annotation[]) {
  const ctx = markContext(canvas, region);
  ctx.clearRect(0, 0, region.width, region.height);
  for (const mark of marks) drawAnnotation(ctx, mark);
}

watch([annotationLayer, annotations, () => marksRegion.value?.width, () => marksRegion.value?.height], () => {
  if (annotationLayer.value && marksRegion.value) drawMarks(annotationLayer.value, marksRegion.value, annotations.value);
}, { flush: 'post' });
watch([draftLayer, draft], () => {
  if (!draftLayer.value || !selection.value || !draft.value) {
    lastDraft = undefined;
    return;
  }
  const ctx = markContext(draftLayer.value, selection.value);
  if (lastDraft) {
    const { from, to } = lastDraft;
    // Include the arrowhead and the stroke in the area erased for the previous frame.
    ctx.clearRect(Math.min(from.x, to.x) - 10, Math.min(from.y, to.y) - 10,
      Math.abs(to.x - from.x) + 20, Math.abs(to.y - from.y) + 20);
  }
  drawAnnotation(ctx, draft.value);
  lastDraft = draft.value;
}, { flush: 'post' });

async function copySelection() {
  const region = pixels.value;
  const displayRegion = selection.value;
  const current = session.value;
  if (!current || !selectionReady.value || !region || !displayRegion || drag.value || pending.value) return;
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
      if (session.value !== current) return;
      await invoke('copy_capture', marks, { headers: { 'x-mygui-capture': JSON.stringify(metadata) } });
    } else {
      await invoke('copy_capture', metadata);
    }
  } catch (error) {
    if (session.value === current) {
      message.value = messageOf(error);
      pending.value = false;
    }
    return;
  }
  if (session.value !== current) return;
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
  const active = drag.value;
  if (!active || event.pointerId !== active.id) return;
  stopMove();
  endDrag();
  if (active.kind === 'shape') draft.value = undefined;
  else if (active.kind === 'create') {
    pixels.value = active.previous;
    selectionReady.value = !!active.previous;
  } else {
    pixels.value = active.start;
  }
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
    if (!pending.value && !drag.value && annotations.value.length) undo();
  }
}

onMounted(async () => {
  window.addEventListener('resize', resizeViewport);
  let eventReceived = false;
  const subscriptions = await Promise.all([
    listen<CaptureInfo>('capture-ready', ({ payload }) => {
      eventReceived = true;
      void load(payload);
    }),
    listen<number>('capture-parked', ({ payload: generation }) => {
      eventReceived = true;
      if ((session.value?.generation ?? feedbackGeneration.value ?? generation) !== generation) return;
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
  window.removeEventListener('resize', resizeViewport);
  for (const unlisten of listeners) unlisten();
  reset();
});
</script>

<template>
  <p v-if="feedbackGeneration !== undefined" class="capture-feedback" role="status">已复制到剪贴板</p>
  <div v-else ref="surface" class="capture-surface" :data-tool="tool" :data-adjusting="adjusting"
    :data-resize="drag?.kind === 'resize' ? drag.edge : undefined" tabindex="0" aria-label="截图区域" @keydown="keydown"
    @contextmenu.prevent="cancel()" @click="placeText" @dblclick="doubleClick" @pointerdown="down" @pointermove="move" @pointerup="up"
    @pointercancel="abortDrag" @lostpointercapture="abortDrag">
    <img v-if="preview" ref="previewElement" :src="preview" class="capture-preview" alt="" draggable="false">
    <div v-if="!selection" class="capture-shade" aria-hidden="true" />
    <div v-else class="capture-selection" :class="{ 'is-ready': selectionReady }" :style="selectionStyle">
      <div class="capture-content">
        <canvas v-if="selectionReady && annotations.length && marksRegion" ref="annotationLayer" class="capture-annotations"
          :style="marksStyle" :width="Math.ceil(marksRegion.width)" :height="Math.ceil(marksRegion.height)" />
        <canvas v-if="draft" ref="draftLayer" class="capture-annotations capture-draft"
          :width="Math.ceil(selection.width)" :height="Math.ceil(selection.height)" />
        <input v-if="textEdit" ref="textInput" v-model="textEdit.text" class="capture-text"
          :style="{ left: `${textEdit.x}px`, top: `${textEdit.y}px`, width: `${textEdit.width}px` }"
          aria-label="截图标注文字" maxlength="160" placeholder="输入文字" @pointerdown.stop @click.stop>
      </div>
      <template v-if="selectionReady">
        <span v-for="edge in edges" :key="edge" :data-edge="edge" class="capture-handle" aria-hidden="true" />
      </template>
    </div>
    <span v-if="pixels?.width && pixels.height" class="capture-dimensions" :style="dimensionsStyle">{{ pixels.width }} × {{ pixels.height }}</span>
    <div v-if="selectionReady" ref="toolbar" class="capture-toolbar" :class="{ 'is-hidden': !toolbarVisible }" role="group" aria-label="截图工具"
      :style="{ transform: `translate(${toolbarPosition.x}px, ${toolbarPosition.y}px)` }" @pointerdown.stop @click.stop @dblclick.stop>
      <button v-for="item in tools" :key="item.id" type="button" :title="item.title" :aria-label="item.title"
        :aria-pressed="tool === item.id" :disabled="pending" @click="chooseTool(item.id)">
        <span class="capture-icon" :class="`capture-icon-${item.id}`" aria-hidden="true" />
      </button>
      <span class="capture-divider" aria-hidden="true" />
      <button type="button" :disabled="pending || !annotations.length" aria-label="撤销" title="撤销（Ctrl+Z）" @click="undo">
        <span class="capture-icon capture-icon-undo" aria-hidden="true" />
      </button>
      <button type="button" :disabled="pending" aria-label="取消" title="取消（Esc）" @click="cancel()">
        <span class="capture-icon capture-icon-cancel" aria-hidden="true" />
      </button>
      <button type="button" class="capture-copy" :disabled="pending" title="复制（双击选区或 Enter）" @click="copySelection">
        <span class="capture-icon capture-icon-copy" aria-hidden="true" />复制
      </button>
    </div>
    <p v-if="message || !pixels" class="capture-hint" role="status">{{ message || '拖动选择截图区域 · Esc 取消' }}</p>
  </div>
</template>
