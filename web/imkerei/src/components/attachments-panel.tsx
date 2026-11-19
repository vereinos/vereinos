// The receipts (Belege) of a stock movement or a honey lot: a list to
// open, list, view, attach (photo on a phone, file everywhere) and delete.
// Loads only when opened and only with network; a protected receipt (the
// purchase of a veterinary medicine) shows a lock instead of "Delete",
// and before attaching one there the panel warns and asks.
import { Camera, FileUp, Lock, Paperclip, Trash2 } from 'lucide-react';
import { type ChangeEvent, useId, useRef, useState, useSyncExternalStore } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import {
  ACCEPTED_TYPES,
  type Attachment,
  type AttachmentTarget,
  attachmentUrl,
  isHeic,
  isImage,
  MAX_FILE_BYTES,
  MAX_FILE_NAME,
  RECORD_HOLD_YEARS,
  toJpeg,
  useAttachments,
  useDeleteAttachment,
  useUploadAttachment,
} from '@/api/attachments';
import { ApiError } from '@/lib/api';
import { formatDate, formatNumber } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { ConfirmDialog } from './confirm-dialog';
import { ErrorView, Loading } from './states';

/** The values of the texts about receipts: the years of the medicine record. */
const YEARS = { years: RECORD_HOLD_YEARS };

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
        <span className="text-body-medium text-on-surface-variant inline-flex min-w-0 items-center gap-1 break-words" title={t('attachments.protectedText', YEARS)}>
          <Lock aria-hidden="true" className="size-5 shrink-0" />
          {t('attachments.protected')}
        </span>
      ) : (
        <Button type="button" variant="ghost" aria-label={t('attachments.delete', { name: a.name })} onClick={() => onDelete(a)}>
          <Trash2 aria-hidden="true" />
          {t('attachments.deleteButton')}
        </Button>
      )}
    </li>
  );
}

function Body({ target, medicine }: { target: AttachmentTarget; medicine: boolean }) {
  const { t } = useTranslation();
  const list = useAttachments(target, true);
  const [progress, setProgress] = useState(0);
  const upload = useUploadAttachment(target, setProgress);
  const remove = useDeleteAttachment(target);
  const [deleting, setDeleting] = useState<Attachment | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  // status is what the live region says: preparing a photo, or attached.
  const [status, setStatus] = useState<'preparing' | 'done' | null>(null);
  // asking is a file at a medicine waiting for "Attach".
  const [asking, setAsking] = useState<File | null>(null);
  const touch = useTouch();
  const camera = useRef<HTMLInputElement>(null);
  const chooser = useRef<HTMLInputElement>(null);
  const progressId = useId();

  const start = (file: File) => {
    setProgress(0);
    upload.mutate(file, { onSuccess: () => setStatus('done'), onError: (err) => setProblem(attachmentErrorKey(err)) });
  };

  const send = async (e: ChangeEvent<HTMLInputElement>) => {
    const picked = e.target.files?.[0];
    e.target.value = '';
    if (!picked) return;
    setProblem(null);
    setStatus(null);
    remove.reset();
    let file: File | null = picked;
    const heic = isHeic(picked);
    if (heic || (isImage(picked) && picked.size > MAX_FILE_BYTES)) {
      setStatus('preparing');
      file = await toJpeg(picked);
      setStatus(null);
      if (!file) {
        setProblem(heic ? 'attachments.heic' : 'attachments.error.tooLarge');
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
    if (medicine) setAsking(file);
    else start(file);
  };

  const busy = upload.isPending || status === 'preparing';

  return (
    <div className="flex flex-col gap-2">
      {medicine && <p className="text-body-medium">{t('attachments.medicineHint', YEARS)}</p>}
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
      {list.data?.some((a) => a.protected) && <p className="text-body-small text-on-surface-variant">{t('attachments.protectedText', YEARS)}</p>}
      <p className="text-body-small text-on-surface-variant">{t('attachments.hint')}</p>
      <div className="flex flex-wrap gap-2">
        {touch && (
          <Button type="button" variant="outline" disabled={busy} onClick={() => camera.current?.click()}>
            <Camera aria-hidden="true" />
            {t('attachments.takePhoto')}
          </Button>
        )}
        <Button type="button" variant="outline" disabled={busy} onClick={() => chooser.current?.click()}>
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
      <p role="status" className="text-body-medium empty:hidden">
        {status === 'preparing' ? t('attachments.preparing') : status === 'done' ? t('attachments.done') : ''}
      </p>
      {(problem ?? (remove.error ? attachmentErrorKey(remove.error) : null)) && (
        <p role="alert" className="text-body-medium text-error">
          {t(problem ?? attachmentErrorKey(remove.error), YEARS)}
        </p>
      )}
      <ConfirmDialog
        open={asking !== null}
        title={t('attachments.attachTitle', { name: asking?.name ?? '' })}
        text={t('attachments.attachText')}
        confirm={t('attachments.attach')}
        tone="default"
        onCancel={() => setAsking(null)}
        onConfirm={() => {
          if (asking) start(asking);
          setAsking(null);
        }}
      />
      <ConfirmDialog
        open={deleting !== null}
        title={t('attachments.deleteTitle', { name: deleting?.name ?? '' })}
        text={t('attachments.deleteText')}
        confirm={t('action.delete')}
        busy={remove.isPending}
        onCancel={() => setDeleting(null)}
        onConfirm={() => {
          setProblem(null);
          setStatus(null);
          if (deleting) remove.mutate(deleting.id, { onSettled: () => setDeleting(null) });
        }}
      />
    </div>
  );
}

/**
 * The receipts of target as a list to open, with their number where the
 * caller knows it. medicine is the purchase or correction of a
 * veterinary medicine: its receipts cannot be deleted, so the panel warns
 * before and asks for each one. Without network the list stays closed and
 * says why; without the right to see receipts (403) the panel goes away.
 */
export function AttachmentsPanel({ target, count, medicine = false }: { target: AttachmentTarget; count?: number; medicine?: boolean }) {
  const { t } = useTranslation();
  const online = useOnline();
  const [open, setOpen] = useState(false);
  const list = useAttachments(target, open && online);
  if (list.error instanceof ApiError && list.error.status === 403) return null;
  const title = count ? t('attachments.titleCount', { count }) : t('attachments.title');
  if (!online) {
    return (
      <div className="flex flex-col gap-1">
        <span className="text-label-large text-on-surface-variant inline-flex items-center gap-2">
          <Paperclip aria-hidden="true" className="size-5" />
          {title}
        </span>
        <p className="text-body-small text-on-surface-variant">{t('attachments.offline')}</p>
      </div>
    );
  }
  return (
    <details open={open} onToggle={(e) => setOpen(e.currentTarget.open)} className="flex flex-col gap-2">
      <summary
        className={`${count === 0 ? 'text-on-surface-variant' : 'text-primary'} text-label-large focus-visible:outline-ring inline-flex min-h-12 cursor-pointer items-center gap-2 rounded-small focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-solid`}
      >
        <Paperclip aria-hidden="true" className="size-5" />
        {title}
      </summary>
      {open && <Body target={target} medicine={medicine} />}
    </details>
  );
}
