import { applyEdits, format, parseTree, type ParseError } from 'jsonc-parser';
import { calculate, looksLikeCalculation } from './calculator';
import { urlForQrCode } from './qrcode';

type ToolId =
  | 'json' | 'time' | 'base64' | 'url' | 'hex' | 'translate' | 'aes'
  | 'ocr' | 'calculate' | 'qrcode' | 'qrdecode';
export type Tool = { id: ToolId; title: string; detail: string; glyph: string };

export const tools: Record<ToolId, Tool> = {
  qrcode: { id: 'qrcode', title: '生成二维码', detail: '把网址生成可扫描的二维码', glyph: '▦' },
  qrdecode: { id: 'qrdecode', title: '解析二维码', detail: '识别图片中的二维码内容', glyph: '⌗' },
  json: { id: 'json', title: '格式化 JSON', detail: '校验并缩进 JSON', glyph: '{ }' },
  time: { id: 'time', title: '时间戳转日期', detail: '显示本地时间和 UTC', glyph: '◷' },
  base64: { id: 'base64', title: '解码 Base64', detail: '支持标准和 URL 安全格式', glyph: '64' },
  url: { id: 'url', title: '解码 URL', detail: '还原百分号编码', glyph: '%' },
  hex: { id: 'hex', title: '解码十六进制', detail: '将十六进制字节转成文本', glyph: '0x' },
  calculate: { id: 'calculate', title: '计算器', detail: '计算四则运算和括号算式', glyph: '=' },
  translate: { id: 'translate', title: '翻译', detail: '使用设置中的翻译服务', glyph: '译' },
  aes: { id: 'aes', title: 'AES-GCM 解密', detail: '使用已知密钥和 IV', glyph: '◇' },
  ocr: { id: 'ocr', title: '提取图片文字', detail: 'PP-OCRv6 Tiny · 本机识别', glyph: '▤' },
};

function validJson(text: string) {
  const errors: ParseError[] = [];
  const tree = parseTree(text, errors, { disallowComments: true });
  return tree && errors.length === 0 ? tree : undefined;
}

function decodeBase64(text: string) {
  const code = text.replace(/\s/g, '').replace(/-/g, '+').replace(/_/g, '/');
  if (!/^[\w+/]+={0,2}$/.test(code) || /_/.test(code)) throw new Error('输入包含无效的 Base64 字符。');
  return Uint8Array.from(atob(code), (char) => char.charCodeAt(0));
}

function decodeHex(text: string) {
  const code = text.trim().replace(/0x/gi, '').replace(/[\s:]/g, '');
  if (!/^(?:[\da-f]{2})+$/i.test(code)) throw new Error('请输入成对的十六进制字符。');
  return Uint8Array.from(code.match(/../g) ?? [], (pair) => parseInt(pair, 16));
}

function utf8(bytes: Uint8Array) {
  try {
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes);
  } catch {
    throw new Error(`结果是 ${bytes.length} 字节的二进制数据。\n\n${Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join(' ')}`);
  }
}

function decodeText(bytes: Uint8Array) {
  try {
    return utf8(bytes);
  } catch (error) {
    if (error instanceof Error) return error.message;
    throw error;
  }
}

function timestamp(text: string) {
  if (!/^-?\d{10}(?:\d{3})?$/.test(text)) throw new Error('请输入 10 位秒级或 13 位毫秒级 Unix 时间戳。');
  return new Date(Number(text) * (text.replace('-', '').length === 10 ? 1_000 : 1));
}

function looksLikeText(decode: () => Uint8Array) {
  try {
    const decoded = new TextDecoder('utf-8', { fatal: true }).decode(decode());
    return decoded.trim().length > 0 && !/[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f-\u009f]/.test(decoded);
  } catch {
    return false;
  }
}

export function recommend(input: string, hasImage = false, hasQrImage = false): Tool[] {
  if (hasImage) return hasQrImage ? [tools.qrdecode, tools.ocr] : [tools.ocr, tools.qrdecode];
  const text = input.trim();
  if (!text) return [];
  const recommended: Tool[] = [];
  // Limit candidate checks while typing. Every action is still available under all tools.
  const sample = text.slice(0, 32_768);
  if (urlForQrCode(text)) recommended.push(tools.qrcode);
  if (/^[{[]/.test(sample) && (sample !== text || validJson(sample))) recommended.push(tools.json);
  if (/^-?\d{10}(?:\d{3})?$/.test(text)) recommended.push(tools.time);
  if (looksLikeCalculation(text)) recommended.push(tools.calculate);
  if (/%[\da-f]{2}/i.test(sample)) recommended.push(tools.url);
  if (/^(?:0x[\da-f\s:]+|[\da-f\s:]{4,})$/i.test(sample)
      && (sample.startsWith('0x') || looksLikeText(() => decodeHex(sample)))) recommended.push(tools.hex);
  if (sample.length >= 4 && /^[A-Za-z\d+/=_\-\s]+$/.test(sample)
      && (/=+$/.test(sample) || looksLikeText(() => decodeBase64(sample)))) recommended.push(tools.base64);
  recommended.push(tools.translate);
  return recommended;
}

export function runLocal(id: ToolId, input: string): string {
  const text = input.trim();
  switch (id) {
    case 'json':
      if (!validJson(text)) throw new Error('JSON 格式无效，请检查引号、括号或尾随逗号。');
      return applyEdits(text, format(text, undefined, { tabSize: 2, insertSpaces: true, eol: '\n' }));
    case 'time': {
      const date = timestamp(text);
      const local = new Intl.DateTimeFormat('zh-CN', {
        dateStyle: 'medium', timeStyle: 'long', hour12: false,
      }).format(date);
      return `${local}\n${date.toISOString()} (UTC)`;
    }
    case 'calculate': return calculate(text);
    case 'base64': return decodeText(decodeBase64(text));
    case 'url': return decodeURIComponent(text);
    case 'hex': return decodeText(decodeHex(text));
    default: throw new Error('请选择一个本地文本工具。');
  }
}

export async function decryptAes(input: string, key: string, iv: string) {
  const keyBytes = decodeHex(key);
  const ivBytes = decodeHex(iv);
  if (![16, 24, 32].includes(keyBytes.length)) throw new Error('密钥长度须为 16、24 或 32 字节。');
  if (ivBytes.length !== 12) throw new Error('IV 长度须为 12 字节。');
  const cryptoKey = await crypto.subtle.importKey('raw', keyBytes, 'AES-GCM', false, ['decrypt']);
  let plaintext: ArrayBuffer;
  try {
    plaintext = await crypto.subtle.decrypt({ name: 'AES-GCM', iv: ivBytes }, cryptoKey, decodeBase64(input));
  } catch {
    throw new Error('解密失败，请检查密钥、IV 和包含 16 字节认证标签的 Base64 密文。');
  }
  return decodeText(new Uint8Array(plaintext));
}
