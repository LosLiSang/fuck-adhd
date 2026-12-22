export interface MemoImageRef {
  alt: string;
  url: string;
  raw: string;
}

const IMAGE_LINE_RE = /!\[([^\]]*)\]\(([^)\s]+)\)/g;

/**
 * Splits a memo's Markdown content into clean text and extracted image references
 * so users can manage images visually without wrestling with raw Markdown syntax.
 */
export function splitMemoImages(content: string): {
  text: string;
  images: MemoImageRef[];
} {
  const images: MemoImageRef[] = [];
  const rawWithoutImgs = content.replace(IMAGE_LINE_RE, (full, alt, url) => {
    images.push({ alt: alt || '图片', url: String(url).trim(), raw: full });
    return '';
  });

  // Collapse extra blank lines left behind by removed image lines.
  const text = rawWithoutImgs
    .replace(/\r\n/g, '\n')
    .replace(/[ \t]+\n/g, '\n')
    .replace(/\n{3,}/g, '\n\n')
    .trim();

  return { text, images };
}

/**
 * Recombines body text and image references into clean Markdown memo content.
 */
export function composeMemoContent(
  text: string,
  images: Array<{ alt: string; url: string }>
): string {
  const cleanText = text.trim();
  const imgLines = images
    .filter((img) => img.url.trim() !== '')
    .map((img) => `![${(img.alt || '图片').replace(/[\[\]]/g, '')}](${img.url.trim()})`);

  if (cleanText && imgLines.length > 0) {
    return `${cleanText}\n\n${imgLines.join('\n')}`;
  }
  if (imgLines.length > 0) {
    return imgLines.join('\n');
  }
  return cleanText;
}

/**
 * Compresses large mobile photos (PNG/JPEG/WebP > 300KB) client-side before upload
 * to keep Tailscale/mobile uploads fast and well below the backend 10MB cap.
 * Animated GIFs and small images are returned unchanged.
 */
export async function compressImageForUpload(
  file: File,
  options: { maxEdge?: number; quality?: number; minBytes?: number } = {}
): Promise<File> {
  const maxEdge = options.maxEdge ?? 1600;
  const quality = options.quality ?? 0.82;
  const minBytes = options.minBytes ?? 300 * 1024;

  if (!file.type.startsWith('image/') || file.type === 'image/gif') {
    return file;
  }
  if (file.size <= minBytes) {
    return file;
  }

  try {
    const dataUrl = await new Promise<string>((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(String(reader.result));
      reader.onerror = () => reject(reader.error || new Error('read image failed'));
      reader.readAsDataURL(file);
    });

    const img = await new Promise<HTMLImageElement>((resolve, reject) => {
      const el = new Image();
      el.onload = () => resolve(el);
      el.onerror = () => reject(new Error('decode image failed'));
      el.src = dataUrl;
    });

    const origW = img.naturalWidth || img.width;
    const origH = img.naturalHeight || img.height;
    if (!origW || !origH) return file;

    const scale = Math.min(1, maxEdge / Math.max(origW, origH));
    const targetW = Math.max(1, Math.round(origW * scale));
    const targetH = Math.max(1, Math.round(origH * scale));

    const canvas = document.createElement('canvas');
    canvas.width = targetW;
    canvas.height = targetH;
    const ctx = canvas.getContext('2d');
    if (!ctx) return file;
    ctx.drawImage(img, 0, 0, targetW, targetH);

    // Preserve JPEG if source was JPEG; prefer WebP for PNG/WebP when smaller.
    const targetMime = file.type === 'image/jpeg' ? 'image/jpeg' : 'image/webp';
    const blob = await new Promise<Blob | null>((resolve) => {
      canvas.toBlob((b) => resolve(b), targetMime, quality);
    });

    if (!blob || blob.size >= file.size) {
      return file;
    }

    const ext = targetMime === 'image/webp' ? '.webp' : '.jpg';
    const baseName = file.name.replace(/\.[^.]+$/, '') || 'photo';
    return new File([blob], `${baseName}${ext}`, {
      type: targetMime,
      lastModified: Date.now(),
    });
  } catch {
    return file;
  }
}

/**
 * Formats byte sizes compactly for subtle UI hints.
 */
export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
