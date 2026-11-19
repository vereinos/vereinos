// Receipts (Belege) at a stock movement or a honey lot: the metadata
// through the usual fetch, the upload as multipart/form-data through
// XMLHttpRequest, the only browser API that reports upload progress. Only
// with network; nothing is kept on the device.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ApiError, request } from '@/lib/api';
import { signIn } from '@/lib/session';

/** A receipt as GET …/attachments lists it. */
export interface Attachment {
  id: string;
  name: string;
  /** Sniffed by the server from the content: application/pdf, image/jpeg, image/png or image/webp. */
  type: string;
  size: number;
  /** A receipt of a purchase of a veterinary medicine: kept like the medicine record, not deletable. */
  protected: boolean;
  createdAt: string;
}

export type AttachmentKind = 'movement' | 'lot';

export interface AttachmentTarget {
  kind: AttachmentKind;
  id: string;
}

/** What the server takes: the file chooser offers these (HEIC to convert first). */
export const ACCEPTED_TYPES = 'application/pdf,image/jpeg,image/png,image/webp,image/heic,image/heif,.heic,.heif';

/** The limits of the server (modules/imkerei/internal/api/attachments.go). */
export const MAX_FILE_BYTES = 10_000_000;
export const MAX_FILE_NAME = 200;
/** How many years the medicine record and its receipts are kept (HoldYears in modules/imkerei/internal/store/holds.go). */
export const RECORD_HOLD_YEARS = 5;

const id = encodeURIComponent;

export function attachmentsPath(t: AttachmentTarget): string {
  return t.kind === 'movement' ? `/api/inventory/movements/${id(t.id)}/attachments` : `/api/honey/lots/${id(t.id)}/attachments`;
}

/** Where the file itself is: opened in a new tab (images inline, PDF as a download). */
export function attachmentUrl(t: AttachmentTarget, attachmentId: string): string {
  return `${attachmentsPath(t)}/${id(attachmentId)}`;
}

const key = (t: AttachmentTarget) => ['attachments', t.kind, t.id] as const;

/** After a change the list and, for a movement, the history with its numbers of receipts. */
function refresh(qc: ReturnType<typeof useQueryClient>, t: AttachmentTarget) {
  void qc.invalidateQueries({ queryKey: key(t) });
  if (t.kind === 'movement') void qc.invalidateQueries({ queryKey: ['inventory', 'movements'] });
}

/** The receipts of target, loaded only while enabled (the list is open and there is network). */
export function useAttachments(t: AttachmentTarget, enabled: boolean) {
  return useQuery({ queryKey: key(t), queryFn: () => request<Attachment[]>('GET', attachmentsPath(t)), enabled });
}

export function useDeleteAttachment(t: AttachmentTarget) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (attachmentId: string) => request<void>('DELETE', attachmentUrl(t, attachmentId)),
    onSettled: () => refresh(qc, t),
  });
}

/**
 * Sends file as the part "file"; onProgress gets 0 to 1. Fails with
 * ApiError like request: 0 without an answer, else the status and the
 * JSON body; a 401 starts the sign-in.
 */
export function uploadAttachment(t: AttachmentTarget, file: File, onProgress: (share: number) => void): Promise<Attachment> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('POST', attachmentsPath(t));
    xhr.withCredentials = true;
    xhr.setRequestHeader('Accept', 'application/json');
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable && e.total > 0) onProgress(e.loaded / e.total);
    };
    xhr.onerror = () => reject(new ApiError(0));
    xhr.onabort = () => reject(new ApiError(0));
    xhr.onload = () => {
      let body: unknown;
      try {
        body = JSON.parse(xhr.responseText);
      } catch {
        body = undefined;
      }
      if (xhr.status === 401) signIn();
      if (xhr.status === 201) resolve(body as Attachment);
      else reject(new ApiError(xhr.status, body));
    };
    const form = new FormData();
    form.append('file', file, file.name);
    xhr.send(form);
  });
}

export function useUploadAttachment(t: AttachmentTarget, onProgress: (share: number) => void) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (file: File) => uploadAttachment(t, file, onProgress),
    onSettled: () => refresh(qc, t),
  });
}

const HEIC = /\.(heic|heif)$/i;

/** Whether file is HEIC/HEIF (iPhone photos), which the server refuses. */
export function isHeic(file: File): boolean {
  return file.type === 'image/heic' || file.type === 'image/heif' || HEIC.test(file.name);
}

/** Whether file is a photo the server takes as it is; one over MAX_FILE_BYTES is made smaller first. */
export function isImage(file: File): boolean {
  return file.type === 'image/jpeg' || file.type === 'image/png' || file.type === 'image/webp';
}

/** The longest side a photo that is too large gets first; each further try takes three quarters of it. */
const FIRST_SIDE = 4000;
const TRIES = 5;

/**
 * Turns a photo into a JPEG of at most maxBytes in the browser: a HEIC
 * (Safari can decode it, others mostly not) or one too large to send. It
 * keeps the size where that fits, else it scales down step by step.
 * null where that fails. The JPEG has no metadata left, the server would
 * strip it anyway.
 */
export async function toJpeg(file: File, maxBytes = MAX_FILE_BYTES): Promise<File | null> {
  try {
    const bitmap = await createImageBitmap(file);
    try {
      const canvas = document.createElement('canvas');
      const ctx = canvas.getContext('2d');
      if (!ctx) return null;
      let scale = 1;
      for (let i = 0; i < TRIES; i++) {
        canvas.width = Math.max(1, Math.round(bitmap.width * scale));
        canvas.height = Math.max(1, Math.round(bitmap.height * scale));
        ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
        const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/jpeg', 0.85));
        if (!blob) return null;
        if (blob.size <= maxBytes) {
          return new File([blob], file.name.replace(/\.[^.]*$/, '') + '.jpg', { type: 'image/jpeg' });
        }
        scale = i === 0 ? Math.min(0.75, FIRST_SIDE / Math.max(bitmap.width, bitmap.height)) : scale * 0.75;
      }
      return null;
    } finally {
      bitmap.close();
    }
  } catch {
    return null;
  }
}
