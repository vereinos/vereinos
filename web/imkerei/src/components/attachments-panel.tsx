// The receipts (Belege) of a stock movement or a honey lot: a list to
// open, list, view, attach (photo on a phone, file everywhere) and delete.
// Loads only when opened and only with network; a protected receipt (the
// purchase of a veterinary medicine) shows a lock instead of "Delete".
import { Camera, FileUp, Lock, Paperclip, Trash2 } from 'lucide-react';
import { type ChangeEvent, useId, useRef, useState, useSyncExternalStore } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import {
  ACCEPTED_TYPES,
  type Attachment,
  type AttachmentTarget,
  attachmentUrl,
  heicToJpeg,
  isHeic,
  MAX_FILE_BYTES,
  MAX_FILE_NAME,
  useAttachments,
  useDeleteAttachment,
  useUploadAttachment,
} from '@/api/attachments';
import { ApiError } from '@/lib/api';
import { formatDate, formatNumber } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { ConfirmDialog } from './confirm-dialog';
import { ErrorView, Loading } from './states';

const TOUCH = '(pointer: coarse)';

function subscribeTouch(notify: () => void) {
  const m = window.matchMedia?.(TOUCH);
  m?.addEventListener('change', notify);
  return () => m?.removeEventListener('change', notify);
}

/** Whether the device is worked by touch (a phone or tablet): only there the camera is offered. */
function useTouch(): boolean {
  return useSyncExternalStore(subscribeTouch, () => window.matchMedia?.(TOUCH).matches ?? false);
}

const TYPE_KEYS: Record<string, string> = {
  'application/pdf': 'pdf',
  'image/jpeg': 'jpeg',
  'image/png': 'png',
  'image/webp': 'webp',
};

/** The text for a failed upload or delete, by status and code of the answer. */
export function attachmentErrorKey(error: unknown): string {
  if (!(error instanceof ApiError)) return 'attachments.error.generic';
  const code = (error.body as { message?: unknown } | undefined)?.message;
  switch (error.status) {
    case 0:
      return 'attachments.error.network';
    case 400:
      return 'attachments.error.name';
    case 409:
      return code === 'attachment_protected' ? 'attachments.error.protected' : 'attachments.error.limit';
    case 413:
      return code === 'quota_exceeded' ? 'attachments.error.quota' : 'attachments.error.tooLarge';
    case 415:
      return 'attachments.error.type';
    case 429:
      return 'attachments.error.busy';
    case 507:
      return 'attachments.error.storage';
    default:
      return 'attachments.error.generic';
  }
}

function size(bytes: number, lang: string): string {
  if (bytes < 1_000_000) return `${formatNumber(Math.max(1, Math.round(bytes / 1000)), lang, 0)} kB`;
  return `${formatNumber(bytes / 1_000_000, lang, 1)} MB`;
}

function Line({ target, a, onDelete }: { target: AttachmentTarget; a: Attachment; onDelete: (a: Attachment) => void }) {
  const { t, i18n } = useTranslation();
  const typeKey = TYPE_KEYS[a.type];
  return (
    <li className="flex flex-wrap items-center justify-between gap-2 py-1">
      <span className="flex min-w-0 flex-col">
        <a
          href={attachmentUrl(target, a.id)}
          target="_blank"
          rel="noopener noreferrer"
          className="text-primary text-body-large inline-flex min-h-12 items-center break-all underline underline-offset-4"
        >
          {a.name}
        </a>
        <span className="text-body-medium text-on-surface-variant">
          {[typeKey ? t(`attachments.type.${typeKey}`) : a.type, size(a.size, i18n.language), formatDate(a.createdAt, i18n.language)].join(
            ' · ',
          )}
        </span>
      </span>
      {a.protected ? (
        <span className="text-body-medium text-on-surface-variant inline-flex items-center gap-1">
          <Lock aria-hidden="true" className="size-5" />
          {t('attachments.protected')}
        </span>
      ) : (
        <Button type="button" variant="ghost" size="icon" aria-label={t('attachments.delete', { name: a.name })} onClick={() => onDelete(a)}>
          <Trash2 aria-hidden="true" />
        </Button>
      )}
    </li>
  );
}

function Body({ target }: { target: AttachmentTarget }) {
  const { t } = useTranslation();
  const list = useAttachments(target, true);
  const [progress, setProgress] = useState(0);
  const upload = useUploadAttachment(target, setProgress);
  const remove = useDeleteAttachment(target);
  const [deleting, setDeleting] = useState<Attachment | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const touch = useTouch();
  const camera = useRef<HTMLInputElement>(null);
  const chooser = useRef<HTMLInputElement>(null);
  const progressId = useId();

  const send = async (e: ChangeEvent<HTMLInputElement>) => {
    const picked = e.target.files?.[0];
    e.target.value = '';
    if (!picked) return;
    setProblem(null);
    remove.reset();
    let file: File | null = picked;
    if (isHeic(picked)) {
      file = await heicToJpeg(picked);
      if (!file) {
        setProblem('attachments.heic');
        return;
      }
    }
    if (file.size > MAX_FILE_BYTES) {
      setProblem('attachments.error.tooLarge');
      return;
    }
    if (file.name.trim() === '' || [...file.name].length > MAX_FILE_NAME) {
      setProblem('attachments.error.name');
      return;
    }
    setProgress(0);
    upload.mutate(file, { onError: (err) => setProblem(attachmentErrorKey(err)) });
  };

  return (
    <div className="flex flex-col gap-2">
      {list.isPending ? (
        <Loading />
      ) : list.isError ? (
        <ErrorView error={list.error} retry={() => void list.refetch()} />
      ) : list.data.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('attachments.empty')}</p>
      ) : (
        <ul className="divide-outline-variant flex flex-col divide-y">
          {list.data.map((a) => (
            <Line key={a.id} target={target} a={a} onDelete={setDeleting} />
          ))}
        </ul>
      )}
      <p className="text-body-small text-on-surface-variant">{t('attachments.hint')}</p>
      <div className="flex flex-wrap gap-2">
        {touch && (
          <Button type="button" variant="outline" disabled={upload.isPending} onClick={() => camera.current?.click()}>
            <Camera aria-hidden="true" />
            {t('attachments.takePhoto')}
          </Button>
        )}
        <Button type="button" variant="outline" disabled={upload.isPending} onClick={() => chooser.current?.click()}>
          <FileUp aria-hidden="true" />
          {t('attachments.chooseFile')}
        </Button>
        {/* The real inputs; the buttons above open them. */}
        <input ref={camera} type="file" accept="image/*" capture="environment" hidden tabIndex={-1} onChange={send} data-testid="attachment-camera" />
        <input ref={chooser} type="file" accept={ACCEPTED_TYPES} hidden tabIndex={-1} onChange={send} data-testid="attachment-file" />
      </div>
      {upload.isPending && (
        <div className="flex flex-col gap-1">
          <span id={progressId} className="text-body-medium">
            {t('attachments.uploading')}
          </span>
          <progress aria-labelledby={progressId} max={100} value={Math.round(progress * 100)} className="accent-primary h-2 w-full" />
        </div>
      )}
      {(problem ?? (remove.error ? attachmentErrorKey(remove.error) : null)) && (
        <p role="alert" className="text-body-medium text-error">
          {t(problem ?? attachmentErrorKey(remove.error))}
        </p>
      )}
      <ConfirmDialog
        open={deleting !== null}
        title={t('attachments.deleteTitle', { name: deleting?.name ?? '' })}
        text={t('attachments.deleteText')}
        confirm={t('action.delete')}
        busy={remove.isPending}
        onCancel={() => setDeleting(null)}
        onConfirm={() => {
          setProblem(null);
          if (deleting) remove.mutate(deleting.id, { onSettled: () => setDeleting(null) });
        }}
      />
    </div>
  );
}

/**
 * The receipts of target as a list to open. Without network the list
 * stays closed and says why.
 */
export function AttachmentsPanel({ target }: { target: AttachmentTarget }) {
  const { t } = useTranslation();
  const online = useOnline();
  const [open, setOpen] = useState(false);
  if (!online) {
    return (
      <div className="flex flex-col gap-1">
        <span className="text-label-large text-on-surface-variant inline-flex items-center gap-2">
          <Paperclip aria-hidden="true" className="size-5" />
          {t('attachments.title')}
        </span>
        <p className="text-body-small text-on-surface-variant">{t('attachments.offline')}</p>
      </div>
    );
  }
  return (
    <details open={open} onToggle={(e) => setOpen(e.currentTarget.open)} className="flex flex-col gap-2">
      <summary className="text-primary text-label-large inline-flex min-h-12 cursor-pointer items-center gap-2">
        <Paperclip aria-hidden="true" className="size-5" />
        {t('attachments.title')}
      </summary>
      {open && <Body target={target} />}
    </details>
  );
}
