import { File as FileIcon, RotateCw, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { useStore } from '@/lib/context';
import type { PendingFile } from '@/lib/chat';
import { fileSize } from '@/lib/format';

/** Error codes with a text of their own; the rest says "did not work". */
const ERRORS = new Set([
  'file_too_large',
  'quota_exceeded',
  'storage_full',
  'network',
  'too_many_uploads',
  'not_signed_in',
]);

/**
 * The files picked for the next message: name, size, progress, remove,
 * and after an error another attempt may mend, try again.
 */
export function FileChips({ conversation, files }: { conversation: number; files: PendingFile[] }) {
  const { t, i18n } = useTranslation();
  const store = useStore();
  const me = store.getState().me;
  if (files.length === 0) return null;
  return (
    <>
      <ul aria-label={t('files.list')} className="flex flex-wrap gap-2 px-1">
        {files.map((f) => {
          const percent = f.size === 0 ? 100 : Math.floor((f.received / f.size) * 100);
          const code = f.error && (ERRORS.has(f.error) ? f.error : 'generic');
          return (
            <li
              key={f.key}
              className={cn(
                'flex max-w-full min-w-0 items-center gap-2 rounded-medium py-1 ps-3 pe-1',
                f.status === 'error'
                  ? 'bg-error-container text-on-error-container'
                  : 'bg-surface-container-high text-on-surface',
              )}
              data-chip={f.status}
            >
              <FileIcon aria-hidden="true" className="size-5 shrink-0" />
              <span className="flex min-w-0 flex-col gap-1">
                <span className="text-body-medium max-w-56 truncate">{f.name}</span>
                <span className={cn('text-body-small', f.status !== 'error' && 'text-on-surface-variant')}>
                  {fileSize(f.size, i18n.language)}
                  {f.status === 'queued' && <> · {t('files.queued')}</>}
                  {f.status === 'done' && <> · {t('files.done')}</>}
                </span>
                {f.status === 'uploading' && (
                  <span
                    role="progressbar"
                    aria-label={t('files.progress', { name: f.name })}
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-valuenow={percent}
                    className="bg-surface-container-highest block h-1 w-40 max-w-full overflow-hidden rounded-full"
                  >
                    <span className="bg-primary block h-full transition-[width]" style={{ width: `${percent}%` }} />
                  </span>
                )}
                {code && (
                  <span role="alert" className="text-body-small">
                    {t(`files.errors.${code}`, { max: fileSize(me?.files?.max_bytes ?? 0, i18n.language) })}
                  </span>
                )}
              </span>
              {f.status === 'error' && f.retry && (
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label={t('files.retry', { name: f.name })}
                  onClick={() => store.retryFile(conversation, f.key)}
                  data-retry
                >
                  <RotateCw aria-hidden="true" />
                </Button>
              )}
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t('files.remove', { name: f.name })}
                onClick={() => store.removeFile(conversation, f.key)}
              >
                <X aria-hidden="true" />
              </Button>
            </li>
          );
        })}
      </ul>
      {files.some((f) => f.image) && (
        <p className="text-body-small text-on-surface-variant px-1" data-exif>
          {t('files.exif')}
        </p>
      )}
    </>
  );
}
