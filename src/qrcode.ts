import jsQR from 'jsqr';
import QRCode from 'qrcode';

const MAX_SCAN_EDGE = 2048;
const MAX_URL_LENGTH = 4096;

export function urlForQrCode(input: string): string | undefined {
  const text = input.trim();
  if (!text || text.length > MAX_URL_LENGTH || /\s/.test(text)) return;
  let candidate = text;
  if (!/^[a-z][a-z\d+.-]*:\/\//i.test(candidate)) {
    const looksLikeHost = /^(?:localhost|(?:\d{1,3}\.){3}\d{1,3}|(?:[\p{L}\d-]+\.)+[\p{L}]{2,})(?::\d+)?(?:[/?#]\S*)?$/iu;
    if (!looksLikeHost.test(candidate)) return;
    candidate = `https://${candidate}`;
  }
  try {
    const url = new URL(candidate);
    if ((url.protocol !== 'http:' && url.protocol !== 'https:') || !url.hostname) return;
    return url.href;
  } catch {
    return;
  }
}

export function generateQrCode(input: string): Promise<string> {
  const text = urlForQrCode(input) ?? input.trim();
  if (!text) return Promise.reject(new Error('请输入要生成二维码的内容。'));
  return QRCode.toDataURL(text, {
    errorCorrectionLevel: 'M',
    margin: 2,
    width: 768,
    color: { dark: '#111827', light: '#ffffff' },
  });
}

export async function decodeQrImage(file: Blob): Promise<string | null> {
  const bitmap = await createImageBitmap(file);
  try {
    const scale = Math.min(1, MAX_SCAN_EDGE / Math.max(bitmap.width, bitmap.height));
    const width = Math.max(1, Math.round(bitmap.width * scale));
    const height = Math.max(1, Math.round(bitmap.height * scale));
    const canvas = document.createElement('canvas');
    canvas.width = width;
    canvas.height = height;
    const context = canvas.getContext('2d', { willReadFrequently: true });
    if (!context) throw new Error('无法读取图片。');
    context.imageSmoothingEnabled = false;
    context.drawImage(bitmap, 0, 0, width, height);
    const pixels = context.getImageData(0, 0, width, height);
    return jsQR(pixels.data, width, height, { inversionAttempts: 'attemptBoth' })?.data ?? null;
  } finally {
    bitmap.close();
  }
}
