import { Paperclip, SendHorizontal } from 'lucide-react';
import { type ChangeEvent, type FormEvent, type KeyboardEvent, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { length, MAX_ATTACHMENTS, MAX_MESSAGE } from '@/lib/api';
import { useChat } from '@/lib/context';
import { matches, TOUCH } from '@/lib/media';
import { FileChips } from './file-chips';

/** From this length on the field shows a counter. */
export const COUNTER_FROM = 3800;

const ERRORS = new Set([
  'invalid_body',
  'too_large',
  'rate_limited',
  'not_found',
  'network',
  'not_signed_in',
  'too_many_files',
  'too_many_attachments',
  'invalid_attachments',
]);

/**
 * Text field, paper clip and send button. On a desktop Enter sends and
 * Shift+Enter starts a new line; on touch screens only the button sends.
 * Up to MAX_ATTACHMENTS files go along; sending waits until all are
 * uploaded, and a file that failed must be removed or tried again first,
 * so none is left out unnoticed. A failed send keeps text and files.
 */
/** focusOnOpen: false when the conversation opens at a message from the search, which gets the focus. */
export function Composer({ conversation, focusOnOpen = true }: { conversation: number; focusOnOpen?: boolean }) {
  const { t } = useTranslation();
  const [state, store] = useChat();
  const [text, setText] = useState(() => store.draft(conversation));
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<{ code: string; count?: number } | null>(null);
  const field = useRef<HTMLTextAreaElement>(null);
  const picker = useRef<HTMLInputElement>(null);
  const ids = useId();
  const files = state.uploads.get(conversation) ?? [];
  const uploading = files.some((f) => f.status === 'queued' || f.status === 'uploading');
  const ready = files.some((f) => f.status === 'done');
  const failed = files.filter((f) => f.status === 'error');
  // One line about the files at most: a failed one blocks sending anyway,
  // so it outranks the wait; the chips show the progress.
  const fileLine = failed.length > 0 ? 'failed' : uploading ? 'wait' : null;

  // Opening a conversation puts the cursor here.
  useEffect(() => {
    if (focusOnOpen) field.current?.focus();
  }, [conversation]);

  const count = length(text);
  const tooLong = count > MAX_MESSAGE;
  const empty = text.trim() === '' && !ready;
  const touch = matches(TOUCH);
  const blocked = empty || tooLong || sending || uploading || failed.length > 0;

  const send = async () => {
    if (blocked) return;
    const sent = text;
    setSending(true);
    setError(null);
    const code = await store.send(conversation, text.trim() === '' ? '' : sent);
    setSending(false);
    if (code) {
      setError({ code: ERRORS.has(code) ? code : 'generic' });
      return;
    }
    setText((cur) => (cur === sent ? '' : cur));
    field.current?.focus();
  };

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    void send();
  };

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key !== 'Enter' || e.shiftKey || e.nativeEvent.isComposing || matches(TOUCH)) return;
    e.preventDefault();
    void send();
  };

  const pick = (e: ChangeEvent<HTMLInputElement>) => {
    const picked = [...(e.target.files ?? [])];
    e.target.value = ''; // the same file can be picked again
    if (picked.length === 0) return;
    setError(store.attach(conversation, picked));
  };

  const described = [
    !touch && `${ids}-hint`,
    count >= COUNTER_FROM && `${ids}-counter`,
    error && `${ids}-error`,
    fileLine && `${ids}-${fileLine}`,
  ]
    .filter(Boolean)
    .join(' ');

  return (
    <form onSubmit={onSubmit} className="border-outline-variant flex flex-col gap-1 border-t px-3 py-2">
      {error && (
        <p id={`${ids}-error`} role="alert" className="text-error text-body-medium px-1">
          {t(`errors.${error.code}`, { max: MAX_ATTACHMENTS, count: error.count })}
        </p>
      )}
      <FileChips conversation={conversation} files={files} />
      <div className="flex items-end gap-1">
        <input ref={picker} type="file" multiple hidden onChange={pick} data-file-input />
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label={t('files.attach', { max: MAX_ATTACHMENTS })}
          disabled={files.length >= MAX_ATTACHMENTS}
          onClick={() => picker.current?.click()}
        >
          <Paperclip aria-hidden="true" />
        </Button>
        <label htmlFor={`${ids}-field`} className="sr-only">
          {t('composer.label')}
        </label>
        <textarea
          ref={field}
          id={`${ids}-field`}
          rows={1}
          value={text}
          placeholder={t('composer.placeholder')}
          aria-invalid={tooLong || undefined}
          aria-describedby={described || undefined}
          onChange={(e) => {
            setText(e.target.value);
            store.setDraft(conversation, e.target.value);
          }}
          onKeyDown={onKeyDown}
          className={cn(
            'bg-surface-container-highest text-on-surface text-body-large field-sizing-content max-h-48 min-h-12 flex-1 resize-none rounded-extra-large px-4 py-3 outline-none',
            'focus-visible:outline-2 focus-visible:outline-solid focus-visible:outline-ring',
            tooLong && 'outline-2 outline-solid outline-error',
          )}
        />
        <Button type="submit" size="icon" aria-label={t('composer.send')} disabled={blocked}>
          <SendHorizontal aria-hidden="true" />
        </Button>
      </div>
      {fileLine === 'wait' && (
        <p id={`${ids}-wait`} className="text-body-small text-on-surface-variant px-1">
          {t('files.wait')}
        </p>
      )}
      {fileLine === 'failed' && (
        <p id={`${ids}-failed`} className="text-body-small text-error px-1" data-failed>
          {t(failed.some((f) => f.retry) ? 'files.failedRetry' : 'files.failed', { count: failed.length })}
        </p>
      )}
      {!touch && (
        <p id={`${ids}-hint`} className="text-body-small text-on-surface-variant px-1" data-hint>
          {t('composer.hintDesktop')}
        </p>
      )}
      {count >= COUNTER_FROM && (
        <p
          id={`${ids}-counter`}
          aria-live="polite"
          className={cn('text-body-small px-1 text-end', tooLong ? 'text-error' : 'text-on-surface-variant')}
          data-counter
        >
          {t('composer.counter', { count, max: MAX_MESSAGE })}
          {tooLong && <> · {t('composer.tooLong', { max: MAX_MESSAGE })}</>}
        </p>
      )}
    </form>
  );
}
