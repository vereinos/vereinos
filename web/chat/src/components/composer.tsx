import { SendHorizontal } from 'lucide-react';
import { type FormEvent, type KeyboardEvent, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { length, MAX_MESSAGE } from '@/lib/api';
import { useStore } from '@/lib/context';
import { matches, TOUCH } from '@/lib/media';

/** From this length on the field shows a counter. */
export const COUNTER_FROM = 3800;

const ERRORS = new Set(['invalid_body', 'too_large', 'rate_limited', 'not_found', 'network', 'not_signed_in']);

/**
 * Text field and send button. On a desktop Enter sends and Shift+Enter
 * starts a new line; on touch screens only the button sends. A failed send
 * keeps the text.
 */
export function Composer({ conversation }: { conversation: number }) {
  const { t } = useTranslation();
  const store = useStore();
  const [text, setText] = useState(() => store.draft(conversation));
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const field = useRef<HTMLTextAreaElement>(null);
  const ids = useId();

  // Opening a conversation puts the cursor here.
  useEffect(() => {
    field.current?.focus();
  }, [conversation]);

  const count = length(text);
  const tooLong = count > MAX_MESSAGE;
  const empty = text.trim() === '';
  const touch = matches(TOUCH);

  const send = async () => {
    if (empty || tooLong || sending) return;
    const sent = text;
    setSending(true);
    setError(null);
    const code = await store.send(conversation, sent);
    setSending(false);
    if (code) {
      setError(ERRORS.has(code) ? code : 'generic');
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

  const described = [!touch && `${ids}-hint`, count >= COUNTER_FROM && `${ids}-counter`, error && `${ids}-error`]
    .filter(Boolean)
    .join(' ');

  return (
    <form onSubmit={onSubmit} className="border-outline-variant flex flex-col gap-1 border-t px-3 py-2">
      {error && (
        <p id={`${ids}-error`} role="alert" className="text-error text-body-medium px-1">
          {t(`errors.${error}`)}
        </p>
      )}
      <div className="flex items-end gap-2">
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
        <Button type="submit" size="icon" aria-label={t('composer.send')} disabled={empty || tooLong || sending}>
          <SendHorizontal aria-hidden="true" />
        </Button>
      </div>
      {!touch && (
        <p id={`${ids}-hint`} className="sr-only">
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
