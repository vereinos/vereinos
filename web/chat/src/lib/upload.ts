import { api, ApiError, type Attachment } from './api';

/**
 * Uploads in pieces, after tus: the core's ingress takes at most 10 MiB
 * and 30 s per request, so a file goes up in pieces of chunk_bytes, each
 * with the offset it starts at. A 409 tells how much the server has; the
 * upload goes on from there.
 */

/** Longest side of the preview image the browser makes. */
export const THUMB_SIDE = 480;
/** Largest preview image the server takes. */
export const MAX_THUMB = 256 << 10;
/** Attempts for one piece (conflicts, rate limits, lost connections). */
export const ATTEMPTS = 5;
/** Pause before the next attempt after 429 or a lost connection. */
export const RETRY_DELAY = 1000;

export interface UploadOptions {
  /** Called with the server's upload ID as soon as it exists. */
  onCreated?: (id: number) => void;
  /** Called with the bytes the server has. */
  onProgress?: (received: number) => void;
  signal?: AbortSignal;
}

const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

function aborted(signal?: AbortSignal) {
  if (signal?.aborted) throw new ApiError(0, 'aborted');
}

/**
 * Uploads file into a conversation and returns the attachment, with a
 * preview image for pictures if the browser can make one. Errors are
 * ApiError: file_too_large (413), quota_exceeded or storage_full (507),
 * network, aborted and whatever else the server says.
 */
export async function uploadFile(conversation: number, file: File, options: UploadOptions = {}): Promise<Attachment> {
  const { signal } = options;
  aborted(signal);
  const { id, chunk_bytes: chunk } = await api.createUpload(conversation, file.name, file.size);
  options.onCreated?.(id);
  let offset = 0;
  let failures = 0;
  for (;;) {
    aborted(signal);
    try {
      const r = await api.putPiece(id, offset, file.slice(offset, Math.min(offset + chunk, file.size)), signal);
      failures = 0;
      if ('attachment' in r) {
        options.onProgress?.(file.size);
        return r.attachment.image ? withThumbnail(r.attachment, file) : r.attachment;
      }
      offset = r.received;
      options.onProgress?.(offset);
    } catch (e) {
      aborted(signal);
      if (!(e instanceof ApiError) || ++failures >= ATTEMPTS) throw e;
      if (e.status === 409 && e.received !== undefined) {
        offset = e.received;
        options.onProgress?.(offset);
      } else if (e.status === 429 || e.status === 0 || e.code === 'upload_interrupted') {
        await sleep(RETRY_DELAY * failures);
      } else {
        throw e;
      }
    }
  }
}

async function withThumbnail(attachment: Attachment, file: File): Promise<Attachment> {
  const thumb = await makeThumbnail(file);
  if (!thumb) return attachment;
  // One more attempt after a rate limit or a lost connection.
  for (let attempt = 1; ; attempt++) {
    try {
      await api.putThumbnail(attachment.id, thumb.blob);
      return { ...attachment, thumbnail: true, thumbnail_width: thumb.width, thumbnail_height: thumb.height };
    } catch (e) {
      const passing = e instanceof ApiError && (e.status === 429 || e.status === 0);
      if (!passing || attempt >= 2) return attachment; // without a preview the message shows a file card
      await sleep(RETRY_DELAY);
    }
  }
}

function toBlob(canvas: HTMLCanvasElement, type: string): Promise<Blob | null> {
  return new Promise((resolve) => canvas.toBlob(resolve, type, 0.8));
}

/** A preview image with its size in pixels. */
export interface Thumbnail {
  blob: Blob;
  width: number;
  height: number;
}

/**
 * Scales an image to THUMB_SIDE on its longest side (WebP, or JPEG where
 * the browser cannot write WebP). null if the browser cannot do it.
 */
export async function makeThumbnail(file: Blob): Promise<Thumbnail | null> {
  if (typeof createImageBitmap !== 'function') return null;
  try {
    const bitmap = await createImageBitmap(file);
    const scale = Math.min(1, THUMB_SIDE / Math.max(bitmap.width, bitmap.height));
    const canvas = document.createElement('canvas');
    canvas.width = Math.max(1, Math.round(bitmap.width * scale));
    canvas.height = Math.max(1, Math.round(bitmap.height * scale));
    const ctx = canvas.getContext('2d');
    if (!ctx) return null;
    ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
    bitmap.close();
    let blob = await toBlob(canvas, 'image/webp');
    if (blob?.type !== 'image/webp') blob = await toBlob(canvas, 'image/jpeg');
    return blob && blob.size <= MAX_THUMB ? { blob, width: canvas.width, height: canvas.height } : null;
  } catch {
    return null;
  }
}
