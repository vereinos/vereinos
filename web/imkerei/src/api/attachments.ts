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

const id = encodeURIComponent;

export function attachmentsPath(t: AttachmentTarget): string {
  return t.kind === 'movement' ? `/api/inventory/movements/${id(t.id)}/attachments` : `/api/honey/lots/${id(t.id)}/attachments`;
}

/** Where the file itself is: opened in a new tab (images inline, PDF as a download). */
export function attachmentUrl(t: AttachmentTarget, attachmentId: string): string {
  return `${attachmentsPath(t)}/${id(attachmentId)}`;
}

const key = (t: AttachmentTarget) => ['attachments', t.kind, t.id] as const;

/** The receipts of target, loaded only while enabled (the list is open and there is network). */
export function useAttachments(t: AttachmentTarget, enabled: boolean) {
  return useQuery({ queryKey: key(t), queryFn: () => request<Attachment[]>('GET', attachmentsPath(t)), enabled });
}

export function useDeleteAttachment(t: AttachmentTarget) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (attachmentId: string) => request<void>('DELETE', attachmentUrl(t, attachmentId)),
    onSettled: () => qc.invalidateQueries({ queryKey: key(t) }),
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
    onSettled: () => qc.invalidateQueries({ queryKey: key(t) }),
  });
}

const HEIC = /\.(heic|heif)$/i;

/** Whether file is HEIC/HEIF (iPhone photos), which the server refuses. */
export function isHeic(file: File): boolean {
  return file.type === 'image/heic' || file.type === 'image/heif' || HEIC.test(file.name);
}

/**
 * Turns a HEIC photo into a JPEG in the browser (Safari can decode HEIC,
 * others mostly not); null where that fails. The JPEG has no metadata
 * left, the server would strip it anyway.
 */
export async function heicToJpeg(file: File): Promise<File | null> {
  try {
    const bitmap = await createImageBitmap(file);
    const canvas = document.createElement('canvas');
    canvas.width = bitmap.width;
    canvas.height = bitmap.height;
    const ctx = canvas.getContext('2d');
    if (!ctx) return null;
    ctx.drawImage(bitmap, 0, 0);
    bitmap.close();
    const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/jpeg', 0.9));
    if (!blob) return null;
    return new File([blob], file.name.replace(HEIC, '') + '.jpg', { type: 'image/jpeg' });
  } catch {
    return null;
  }
}
