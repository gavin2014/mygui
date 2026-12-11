<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { invoke } from '@tauri-apps/api/core';
import { listen, type UnlistenFn } from '@tauri-apps/api/event';
import { decodeQrImage, generateQrCode, urlForQrCode } from './qrcode';
import { decryptAes, recommend, runLocal, tools, type Tool } from './tools';
import { messageOf, type OcrResult, type PanelAppearance, type Preferences, type SettingsSnapshot } from './types';

const PreferencesPage = defineAsyncComponent(() => import('./Preferences.vue'));
const input = ref('');
const source = ref<HTMLTextAreaElement>();
const filePicker = ref<HTMLInputElement>();
const image = ref<File>();
const imageUrl = ref('');
const result = ref('');
const resultImage = ref('');
const resultTool = ref<Action>();
const qrImageText = ref<string | null>(null);
const status = ref('');
const problem = ref('');
const running = ref(false);
const allTools = ref(false);
const showSettings = ref(false);
const selected = ref(0);
const apiKey = ref('');
const aes = ref(false);
const aesKey = ref('');
const aesIv = ref('');
const settings = ref<Preferences>({
  launchAtLogin: true,
  automaticUpdates: false,
  panelTheme: 'dark',
  panelTransparency: 24,
  panelShortcut: 'Alt+X', pinShortcut: 'F3', captureShortcut: 'Ctrl+Shift+A',
  translationProvider: 'free', myMemoryEmail: '', translationUrl: '', translationModel: '', translationTarget: '自动（中英互译）',
});
const previewAppearance = ref<PanelAppearance>();
const appearance = computed(() => previewAppearance.value ?? settings.value);
const panelOpacity = computed(() => (100 - appearance.value.panelTransparency) / 100);
const shortcutError = ref('');
const startupError = ref('');
const listeners: UnlistenFn[] = [];
let revision = 0;
const content = ref<HTMLElement>();
let observer: ResizeObserver | undefined;
let requestedHeight = 0;
let resizeFrame = 0;
let qrProbeGeneration = 0;

function fitWindow(force = false) {
  if (!content.value) return;
  if (force) requestedHeight = 0;
  if (resizeFrame) return;
  resizeFrame = requestAnimationFrame(() => {
    resizeFrame = 0;
    if (!content.value) return;
    const height = Math.ceil(content.value.getBoundingClientRect().height) + 2;
    if (height === requestedHeight) return;
    requestedHeight = height;
    void invoke('resize_panel', { height }).catch(() => { requestedHeight = 0; });
  });
}

function dragPanel(event: MouseEvent, resize = false) {
  if (event.button !== 0) return;
  if (!resize && (event.target as Element).closest('button, input, textarea, select, label, a, pre, p, h1, h2, output, img, [contenteditable]')) return;
  event.preventDefault();
  void invoke('drag_panel', { resize }).catch((error) => { problem.value = messageOf(error); });
}

async function startCapture() {
  try { await invoke('begin_capture'); }
  catch (error) { problem.value = messageOf(error); }
}

type AppMatch = { name: string; target: string; exact: boolean };
type LocationMatch = { name: string; path: string; directory: boolean };
type DesktopAction = Omit<Tool, 'id'> & { id: 'open-app' | 'open-path'; target: string; icon?: string };
type PowerAction = Omit<Tool, 'id'> & { id: 'power'; action: 'shutdown' | 'sleep' | 'lock'; names: string[] };
type Action = Tool | DesktopAction | PowerAction;
const powerActions: PowerAction[] = [
  { id: 'power', action: 'shutdown', names: ['关机', 'shutdown'], title: '关机', detail: '关闭这台电脑', glyph: '⏻' },
  { id: 'power', action: 'sleep', names: ['睡眠', 'sleep'], title: '睡眠', detail: '让这台电脑进入睡眠', glyph: '☾' },
  { id: 'power', action: 'lock', names: ['锁屏', '锁定', 'lock', 'lock screen'], title: '锁屏', detail: '锁定当前 Windows 会话', glyph: '🔒' },
];
const powerMatch = computed(() => {
  const text = input.value.trim().toLowerCase();
  return powerActions.find((command) => command.names.includes(text));
});
const appMatches = ref<AppMatch[]>([]);
const locationMatches = ref<LocationMatch[]>([]);
const panelGeneration = ref(0);
const catalogGeneration = ref(0);
const appIcons = ref(new Map<string, string>());
const locationMenu = ref<{ action: DesktopAction; trigger: HTMLElement; x: number; y: number }>();
const locationMenuButton = ref<HTMLButtonElement>();
let appSearch: Promise<void> | undefined;
let loadLocationMatches: (() => Promise<void>) | undefined;
let submitGeneration = 0;
const explorerNames = new Set(['资源管理器', '文件资源管理器', 'explorer', 'explorer.exe', 'file explorer']);
const isExplorerName = (text: string) => explorerNames.has(text.toLowerCase());
const isExplicitPath = (text: string) => /^(?:[a-z]:(?:[\\/]|$)|file:\/|%[\w()]+%(?:[\\/]|$)|~(?:[\\/]|$)|\.{1,2}[\\/]|[\\/])/i.test(text);
const isPath = (text: string) => text.length <= 4096 && !/[<>"|\u0000-\u001f]/.test(text)
  && (isExplicitPath(text) || (!text.includes(':') && /[\\/]/.test(text)));
const isFileName = (text: string) => text.length > 0 && text.length <= 260
  && text !== '.' && text !== '..' && !/[<>:"\\|?*/\u0000-\u001f]/.test(text);
const hasFileExtension = (text: string) => /\.(?=[\p{L}\d_-]*\p{L})[\p{L}\d_-]{1,16}$/u.test(text);
const desktopText = computed(() => input.value.trim().replace(/^(['"])(.*)\1$/, '$2'));
const lookupText = computed(() => image.value || showSettings.value || powerMatch.value || isExplorerName(desktopText.value) ? '' : desktopText.value);
const explorerAction: DesktopAction = { id: 'open-path', target: '', title: '打开资源管理器', detail: '此电脑', glyph: '▱' };

function appAction(app: AppMatch): DesktopAction {
  return {
    id: 'open-app', target: app.target, title: `打开 ${app.name}`, detail: '启动应用', glyph: '↗',
    icon: appIcons.value.get(app.target),
  };
}

function actionKey(action: Action) {
  return 'target' in action ? `${action.id}:${action.target}` : action.id;
}

const suggestions = computed<Action[]>(() => {
  const matching = recommend(input.value, Boolean(image.value), Boolean(qrImageText.value));
  if (image.value) return matching;
  const text = desktopText.value;
  const paths: DesktopAction[] = !text || isExplorerName(text) ? [explorerAction] : locationMatches.value.map((location) => ({
    id: 'open-path', target: location.path, title: `打开 ${location.name}`, detail: location.path,
    glyph: location.directory ? '▱' : '▤',
  }));
  const apps = appMatches.value.map(appAction);
  const hasExactApp = appMatches.value.some((app) => app.exact);
  const local = matching.filter((tool) => tool.id !== 'translate');
  const extra = allTools.value ? Object.values(tools).filter((tool) => tool.id !== 'ocr' && !matching.includes(tool)) : [];
  const desktop: Action[] = hasExactApp ? [...apps, ...paths, ...local]
    : isPath(text) ? [...paths, ...local, ...apps] : [...local, ...apps, ...paths];
  const actions = [
    ...desktop,
    ...matching.filter((tool) => tool.id === 'translate'),
  ];
  return powerMatch.value ? [powerMatch.value, ...actions, ...extra] : [...actions, ...extra];
});

function keepSelection(update: () => void) {
  const current = selected.value > 0 ? suggestions.value[selected.value] : undefined;
  update();
  if (current) selected.value = Math.max(0, suggestions.value.findIndex((action) => actionKey(action) === actionKey(current)));
}

watch([lookupText, panelGeneration, catalogGeneration], ([text], [previousText], onCleanup) => {
  if (text !== previousText) appMatches.value = [];
  if (!isFileName(text) || text.length > 120) return;
  let stale = false;
  const pending = invoke<AppMatch[]>('find_applications', { text }).then((matches) => {
    if (stale) return;
    keepSelection(() => { appMatches.value = matches; });
    const targets = matches.map((app) => app.target).filter((target) => !appIcons.value.has(target));
    if (!targets.length) return;
    void invoke<[string, string][]>('application_icons', { targets }).then((icons) => {
      if (stale) return;
      if (appIcons.value.size >= 128) appIcons.value.clear();
      for (const [target, icon] of icons) appIcons.value.set(target, icon);
    }).catch(() => {});
  }).catch(() => {}).finally(() => {
    if (appSearch === pending) appSearch = undefined;
  });
  appSearch = pending;
  onCleanup(() => {
    stale = true;
    if (appSearch === pending) appSearch = undefined;
  });
}, { flush: 'sync' });

watch(lookupText, (text, _, onCleanup) => {
  locationMatches.value = [];
  if (!isPath(text) && (!isFileName(text) || !/[\p{L}\d]/u.test(text))) return;
  let stale = false;
  let pending: Promise<void> | undefined;
  function load() {
    clearTimeout(timer);
    return pending ??= invoke<LocationMatch[]>('find_locations', { text }).then((matches) => {
      if (!stale) keepSelection(() => { locationMatches.value = matches; });
    }).catch(() => {}).finally(() => {
      if (loadLocationMatches === load) loadLocationMatches = undefined;
    });
  }
  const timer = setTimeout(load, 160);
  loadLocationMatches = load;
  onCleanup(() => {
    stale = true;
    clearTimeout(timer);
    if (loadLocationMatches === load) loadLocationMatches = undefined;
  });
}, { flush: 'sync' });

watch([input, image], () => {
  ++revision;
  selected.value = 0;
  result.value = '';
  resultImage.value = '';
  resultTool.value = undefined;
  status.value = '';
  problem.value = '';
  running.value = false;
  aes.value = false;
  aesKey.value = '';
  aesIv.value = '';
  locationMenu.value = undefined;
}, { flush: 'sync' });

function setImage(file?: File) {
  if (file && file.size > 24 * 1024 * 1024) {
    problem.value = 'OCR 支持不超过 24 MB 的图片。';
    return;
  }
  if (imageUrl.value) URL.revokeObjectURL(imageUrl.value);
  if (file) input.value = '';
  image.value = file;
  imageUrl.value = file ? URL.createObjectURL(file) : '';
  const probe = ++qrProbeGeneration;
  qrImageText.value = null;
  if (file) {
    void decodeQrImage(file).then((decoded) => {
      if (probe === qrProbeGeneration && image.value === file) qrImageText.value = decoded;
    }).catch(() => {});
  }
}

function paste(event: ClipboardEvent) {
  const pasted = [...(event.clipboardData?.items ?? [])].find((item) => item.type.startsWith('image/'))?.getAsFile();
  if (pasted) {
    event.preventDefault();
    setImage(pasted);
  }
}

function pickFile(event: Event) {
  const picker = event.target as HTMLInputElement;
  if (picker.files?.[0]) setImage(picker.files[0]);
  picker.value = '';
  focusInput();
}

function focusInput() {
  if (!showSettings.value) nextTick(() => source.value?.focus({ preventScroll: true }));
}

async function showLocationMenu(event: MouseEvent, action: Action) {
  if (!('target' in action) || !action.target) return;
  event.preventDefault();
  const trigger = event.currentTarget as HTMLElement;
  const rect = trigger.getBoundingClientRect();
  const menu = {
    action, trigger,
    x: event.clientX || rect.left + 10,
    y: event.clientY || rect.top + 8,
  };
  locationMenu.value = menu;
  await nextTick();
  const button = locationMenuButton.value;
  if (!button || locationMenu.value?.trigger !== trigger) return;
  locationMenu.value = {
    ...menu,
    x: Math.max(5, Math.min(menu.x, window.innerWidth - button.offsetWidth - 5)),
    y: Math.max(5, Math.min(menu.y, window.innerHeight - button.offsetHeight - 5)),
  };
  button.focus({ preventScroll: true });
}

function dismissLocationMenu(event: PointerEvent) {
  if (locationMenu.value && !(event.target as Element).closest('.location-menu')) locationMenu.value = undefined;
}

async function revealMenuLocation() {
  const action = locationMenu.value?.action;
  if (!action) return;
  locationMenu.value = undefined;
  problem.value = '';
  try {
    if (action.id === 'open-app') await invoke('reveal_application', { target: action.target });
    else await invoke('open_location', { path: action.target, reveal: true });
    await invoke('hide_panel');
  } catch (error) {
    problem.value = messageOf(error);
    focusInput();
  }
}

function moveSelection(direction: number) {
  const count = suggestions.value.length;
  if (!count) return;
  selected.value = (selected.value + direction + count) % count;
  nextTick(() => document.querySelector('.action.is-selected')?.scrollIntoView({ block: 'nearest' }));
}

async function run(tool?: Action, submittedAes = false) {
  if (!tool || running.value) return;
  status.value = '';
  problem.value = '';
  if (tool.id !== 'ocr' && tool.id !== 'qrdecode' && tool.id !== 'open-path' && !input.value.trim()) {
    problem.value = '请输入要处理的文本。';
    focusInput();
    return;
  }
  if (tool.id === 'aes' && !submittedAes) {
    aes.value = true;
    nextTick(() => document.querySelector<HTMLInputElement>('#aes-key')?.focus());
    return;
  }
  const current = ++revision;
  const text = input.value;
  const file = image.value;
  running.value = true;
  result.value = '';
  resultImage.value = '';
  resultTool.value = tool;
  try {
    let output: string;
    let detail = '';
    if (tool.id === 'power') {
      await invoke('run_power_action', { action: tool.action });
      if (revision === current) input.value = '';
      return;
    } else if (tool.id === 'open-app' || tool.id === 'open-path') {
      if (tool.id === 'open-app') await invoke('open_application', { target: tool.target });
      else await invoke('open_location', { path: tool.target, reveal: false });
      if (revision === current) await invoke('hide_panel');
      return;
    } else if (tool.id === 'ocr') {
      if (!file) throw new Error('先粘贴一张图片。');
      const recognized = await invoke<OcrResult>('run_ocr', await file.arrayBuffer());
      output = recognized.text;
      detail = recognized.lines ? `识别 ${recognized.lines} 行 · ${recognized.elapsed_ms} ms` : '没有识别到文字。';
    } else if (tool.id === 'qrcode') {
      resultImage.value = await generateQrCode(text);
      output = urlForQrCode(text) ?? text.trim();
      detail = '二维码已生成，可复制图片或继续处理链接。';
    } else if (tool.id === 'qrdecode') {
      if (!file) throw new Error('先粘贴一张包含二维码的图片。');
      const decoded = qrImageText.value ?? await decodeQrImage(file);
      if (!decoded) throw new Error('图片中没有识别到二维码。');
      qrImageText.value = decoded;
      output = decoded;
      detail = '二维码内容已在本机解析。';
    } else if (tool.id === 'translate') {
      output = await invoke<string>('translate', { text, apiKey: apiKey.value });
    } else if (tool.id === 'aes') {
      output = await decryptAes(text, aesKey.value, aesIv.value);
    } else {
      output = runLocal(tool.id, text);
    }
    if (revision !== current) return;
    result.value = output;
    status.value = detail || (!output ? '结果为空。' : '');
    if (tool.id === 'aes') {
      aes.value = false;
      aesKey.value = '';
      aesIv.value = '';
    }
  } catch (error) {
    if (revision === current) problem.value = messageOf(error);
  } finally {
    if (revision === current) running.value = false;
  }
}

async function copyResult() {
  try {
    if (resultImage.value) {
      await invoke('copy_image', { data: resultImage.value });
      status.value = '二维码图片已复制';
    } else {
      await invoke('copy_text', { text: result.value });
      status.value = '已复制';
    }
  } catch (error) { problem.value = messageOf(error); }
}

function reuseResult() {
  const text = result.value;
  setImage();
  input.value = text;
  focusInput();
}

function toggleTools() {
  allTools.value = !allTools.value;
  selected.value = 0;
  focusInput();
}

function updateSettings(snapshot: SettingsSnapshot, key?: string) {
  settings.value = snapshot.settings;
  shortcutError.value = snapshot.shortcutError ?? '';
  startupError.value = snapshot.startupError ?? '';
  if (key !== undefined) {
    apiKey.value = key;
    previewAppearance.value = undefined;
    showSettings.value = false;
    status.value = '已保存设置';
    focusInput();
  }
}

function back() {
  previewAppearance.value = undefined;
  showSettings.value = false;
  focusInput();
}

async function submitSelection() {
  const generation = ++submitGeneration;
  const current = revision;
  const first = suggestions.value[0]?.id;
  if (selected.value === 0 && (first === 'translate' || first === 'open-path' || isPath(desktopText.value))) {
    await appSearch;
    if (generation !== submitGeneration || current !== revision || showSettings.value) return;
    if (!appMatches.value.length && (isPath(desktopText.value) || hasFileExtension(desktopText.value))) {
      await loadLocationMatches?.();
    }
  }
  if (generation === submitGeneration && current === revision && !showSettings.value) {
    await run(suggestions.value[selected.value]);
  }
}

function keydown(event: KeyboardEvent) {
  if (event.defaultPrevented || event.isComposing || event.keyCode === 229) return;
  if (event.key === 'Escape') {
    event.preventDefault();
    ++submitGeneration;
    if (locationMenu.value) {
      const trigger = locationMenu.value.trigger;
      locationMenu.value = undefined;
      if (trigger.isConnected) trigger.focus({ preventScroll: true });
      else focusInput();
    } else if (showSettings.value) back();
    else if (aes.value) { aes.value = false; aesKey.value = ''; aesIv.value = ''; focusInput(); }
    else invoke('hide_panel');
    return;
  }
  if (locationMenu.value || showSettings.value || aes.value || (event.target !== source.value && (event.target as HTMLElement) !== document.body)) return;
  if (event.key === 'Enter' && !event.shiftKey && !event.ctrlKey && !event.altKey && !event.metaKey) {
    if (suggestions.value.length) { event.preventDefault(); if (!event.repeat) void submitSelection(); }
  }
  if ((event.key === 'ArrowDown' || event.key === 'ArrowUp') && !event.shiftKey && !event.ctrlKey && !event.metaKey
    && (event.altKey || !input.value.includes('\n'))) {
    if (suggestions.value.length) { event.preventDefault(); moveSelection(event.key === 'ArrowDown' ? 1 : -1); }
  }
}

onMounted(async () => {
  window.addEventListener('keydown', keydown);
  window.addEventListener('pointerdown', dismissLocationMenu);
  observer = new ResizeObserver(() => fitWindow());
  if (content.value) observer.observe(content.value);
  window.addEventListener('focus', focusInput);
  focusInput();
  try {
    listeners.push(await listen('panel-shown', () => {
      locationMenu.value = undefined;
      selected.value = 0;
      ++panelGeneration.value;
      focusInput();
      fitWindow(true);
    }));
    listeners.push(await listen('application-catalog-updated', () => { ++catalogGeneration.value; }));
    listeners.push(await listen<string>('capture-error', ({ payload }) => { problem.value = payload; }));
    listeners.push(await listen<string>('pin-error', ({ payload }) => { problem.value = payload; }));
    updateSettings(await invoke<SettingsSnapshot>('get_settings'));
  } catch (error) { problem.value = messageOf(error); }
});
onUnmounted(() => {
  observer?.disconnect();
  cancelAnimationFrame(resizeFrame);
  listeners.forEach((stop) => stop());
  window.removeEventListener('keydown', keydown);
  window.removeEventListener('pointerdown', dismissLocationMenu);
  window.removeEventListener('focus', focusInput);
  if (imageUrl.value) URL.revokeObjectURL(imageUrl.value);
});
</script>

<template>
  <div class="palette" :data-panel-theme="appearance.panelTheme" :style="{ '--panel-opacity': panelOpacity }"
    @mousedown="dragPanel($event)" @paste="!showSettings && paste($event)">
    <div class="palette-scroll" @scroll="locationMenu = undefined">
      <div ref="content" class="palette-content">
        <div class="panel-drag-strip" title="按住拖动面板" aria-hidden="true" />
        <PreferencesPage v-if="showSettings" :settings="settings" :api-key="apiKey" :startup-error="startupError"
          @preview-appearance="previewAppearance = $event" @saved="updateSettings" @back="back" />
        <main v-else class="palette-main">
          <div class="composer">
            <template v-if="image">
              <img class="image-preview" :src="imageUrl" alt="待识别图片">
              <button class="icon-button clear-input" title="移除图片" aria-label="移除图片" @click="setImage(); focusInput()">
                <span class="toolbar-icon icon-close" aria-hidden="true" />
              </button>
            </template>
            <div class="composer-row">
              <textarea ref="source" v-model="input" class="source" :class="{ 'image-key-target': image }" :aria-label="image ? '图片操作快捷键' : '输入内容'"
                placeholder="输入文本、应用名或路径，也可粘贴图片…" :readonly="Boolean(image)" rows="1" spellcheck="false" />
              <div v-if="!image" class="composer-tools">
                <button v-if="input" class="icon-button" title="清空输入" aria-label="清空输入" @click="input = ''; focusInput()">
                  <span class="toolbar-icon icon-close" aria-hidden="true" />
                </button>
                <button class="icon-button" title="选择本地图片" aria-label="选择图片" @click="filePicker?.click()">
                  <span class="toolbar-icon icon-picture" aria-hidden="true" />
                </button>
                <button class="icon-button" :title="`区域截图 · ${settings.captureShortcut}`" aria-label="区域截图" @click="startCapture">
                  <span class="toolbar-icon icon-capture" aria-hidden="true" />
                </button>
                <div class="composer-options">
                  <button class="icon-button" title="所有工具" aria-label="所有工具" :aria-pressed="allTools" @click="toggleTools">
                    <span class="toolbar-icon icon-more" aria-hidden="true" />
                  </button>
                  <button class="icon-button" title="设置" aria-label="设置" @click="showSettings = true">
                    <span class="toolbar-icon icon-settings" aria-hidden="true">&#xE713;</span>
                  </button>
                </div>
              </div>
            </div>
            <input ref="filePicker" type="file" accept="image/*" hidden @change="pickFile">
          </div>

          <div v-if="suggestions.length" class="action-list" aria-label="可用操作" @scroll="locationMenu = undefined">
            <button v-for="(tool, index) in suggestions" :key="actionKey(tool)" class="action" :class="{ 'is-selected': selected === index }"
              :disabled="running" :title="tool.id === 'open-path' ? tool.target : undefined"
              @contextmenu="showLocationMenu($event, tool)" @click="selected = index; run(tool)">
              <span class="action-icon" aria-hidden="true">
                <img v-if="'icon' in tool && tool.icon" :src="tool.icon" alt="" width="24" height="24">
                <template v-else>{{ tool.glyph }}</template>
              </span>
              <span class="action-label"><strong>{{ tool.title }}</strong><small>{{ tool.detail }}</small></span>
              <kbd v-if="selected === index">↵</kbd>
            </button>
          </div>

          <form v-if="aes" class="aes-form" @submit.prevent="run(tools.aes, true)">
            <p>输入由密文和末尾 16 字节认证标签拼接后生成的 Base64。</p>
            <label for="aes-key">十六进制密钥</label>
            <input id="aes-key" v-model="aesKey" type="password" autocomplete="off" required>
            <label for="aes-iv">十六进制 IV（12 字节）</label>
            <input id="aes-iv" v-model="aesIv" spellcheck="false" required>
            <button class="primary-button" :disabled="running">解密</button>
          </form>

          <p v-if="shortcutError" class="feedback error" role="status">{{ shortcutError }} <button class="text-button" @click="showSettings = true">修改快捷键</button></p>
          <p v-if="problem" class="feedback error" role="alert">{{ problem }} <button v-if="resultTool?.id === 'translate'" class="text-button" @click="showSettings = true">翻译设置</button></p>
          <p v-if="running" class="feedback" role="status">{{ resultTool?.id === 'ocr' ? '正在识别图片…' : '正在处理…' }}</p>
          <section v-if="result || resultImage" class="result" aria-label="结果">
            <div class="section-heading">
              <h2>{{ resultTool?.title }}结果</h2>
              <div class="result-actions">
                <button v-if="resultTool?.id === 'ocr' || resultTool?.id === 'qrdecode'" class="text-button" @click="reuseResult">用作输入</button>
                <button class="primary-button" @click="copyResult">{{ resultImage ? '复制图片' : '复制' }}</button>
              </div>
            </div>
            <div v-if="resultImage" class="qr-result">
              <img :src="resultImage" alt="生成的二维码">
            </div>
            <pre v-if="result" tabindex="0">{{ result }}</pre>
          </section>
          <p v-if="status" class="feedback" role="status">{{ status }}</p>
        </main>
      </div>
    </div>
    <button v-if="locationMenu" ref="locationMenuButton" type="button" class="location-menu"
      :style="{ left: `${locationMenu.x}px`, top: `${locationMenu.y}px` }" @click="revealMenuLocation">打开所在目录</button>
    <div class="panel-resize-grip" title="拖动调整面板大小" aria-hidden="true" @mousedown.stop="dragPanel($event, true)" />
  </div>
</template>



