import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { formatDay } from '@/lib/format';
import { INBOX_HELP, inboxApi, inboxKeys } from '@/lib/inbox';
import type { CutoffChange, InboxSource } from '@/types';
import { ConfirmDialog } from './confirm-dialog';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { InboxError } from './inbox-error';
import { HelpLink } from './page';

/** The lines of a change of the cutoff, as i18n keys with their count: what leaves the list, what comes back, what is settled; "nothing" without any. */
export function cutoffLines(c: CutoffChange): { key: string; count?: number }[] {
  const out: { key: string; count?: number }[] = [];
  if (c.ignored > 0) out.push({ key: 'inbox.cutoff.ignored', count: c.ignored });
  if (c.reopened > 0) out.push({ key: 'inbox.cutoff.reopened', count: c.reopened });
  if (c.superseded > 0) out.push({ key: 'inbox.cutoff.superseded', count: c.superseded });
  return out.length > 0 ? out : [{ key: 'inbox.cutoff.nothing' }];
}

/**
 * "Stichtag ändern" of a source whose cutoff is not fixed yet: a day in a
 * dialog, then a question naming what the change does (the server's
 * preview, nothing changed yet), then the change. onDone gets the result
 * for the page, ending with when the source is read anew; onError a refusal after the question (the sources load
 * anew, e.g. after source_booked).
 */
export function CutoffButton({
  src,
  name,
  disabled = false,
  onDone,
  onError,
}: {
  src: InboxSource;
  name: string;
  /** While a fetch runs. */
  disabled?: boolean;
  onDone: (text: string) => void;
  onError: (e: unknown) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const qc = useQueryClient();
  const [step, setStep] = useState<'closed' | 'day' | 'ask'>('closed');
  const [day, setDay] = useState(src.cutoff_on);
  const [need, setNeed] = useState<string | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [preview, setPreview] = useState<CutoffChange | null>(null);
  const [busy, setBusy] = useState(false);

  const ask = async () => {
    if (!day) return setNeed('inbox.cutoff.need');
    if (day === src.cutoff_on) return setNeed('inbox.cutoff.same');
    setBusy(true);
    setError(null);
    try {
      setPreview(await inboxApi.cutoff(src.module, day, true));
      setStep('ask');
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };
  const change = async () => {
    setBusy(true);
    try {
      const done = await inboxApi.cutoff(src.module, day, false);
      setStep('closed');
      const lines = cutoffLines(done).map((l) => t(`${l.key}Done`, { count: l.count }));
      onDone([t('inbox.cutoff.done', { name, day: formatDay(done.cutoff_on, lang) }), ...lines, t('inbox.cutoff.doneFetch', { name })].join(' '));
    } catch (e) {
      setStep('closed');
      onError(e);
    } finally {
      setBusy(false);
      await qc.invalidateQueries({ queryKey: inboxKeys.all });
    }
  };
  const help = <HelpLink href={`${INBOX_HELP}#stichtag`} iconOnly label={t('inbox.cutoff.help')} />;
  return (
    <>
      <Button
        variant="outline"
        disabled={disabled}
        aria-label={t('inbox.cutoff.openLabel', { name })}
        onClick={() => {
          setDay(src.cutoff_on);
          setNeed(null);
          setError(null);
          setStep('day');
        }}
      >
        {t('inbox.cutoff.open')}
      </Button>
      <FormDialog
        open={step === 'day'}
        title={t('inbox.cutoff.title', { name })}
        submit={t('inbox.cutoff.next')}
        busy={busy}
        hold
        error={null}
        onSubmit={() => void ask()}
        onClose={() => setStep('closed')}
        extra={help}
      >
        <p className="text-body-medium" data-inbox-cutoff-intro="">
          {t('inbox.cutoff.intro', { name })}
        </p>
        <Field label={t('inbox.cutoff.label')} hint={t('inbox.cutoff.current', { day: formatDay(src.cutoff_on, lang) })} error={need ? t(need) : undefined}>
          <Input
            type="date"
            value={day}
            onChange={(e) => {
              setDay(e.target.value);
              setNeed(null);
            }}
          />
        </Field>
        <p className="text-body-medium text-on-surface-variant">{t('inbox.cutoff.effect')}</p>
        <InboxError error={error} />
      </FormDialog>
      <ConfirmDialog
        open={step === 'ask'}
        title={t('inbox.cutoff.askTitle', { day: formatDay(day, lang) })}
        text={t('inbox.cutoff.askText', { name })}
        confirm={t('inbox.cutoff.confirm')}
        tone="default"
        busy={busy}
        hold
        onConfirm={() => void change()}
        onCancel={() => setStep('day')}
        extra={help}
      >
        <ul className="text-body-medium mb-4 flex list-disc flex-col gap-1 ps-5" data-inbox-cutoff-lines="">
          {preview && cutoffLines(preview).map((l) => <li key={l.key}>{t(l.key, { count: l.count })}</li>)}
        </ul>
        <p className="text-body-medium text-on-surface-variant mb-6">{t('inbox.cutoff.again', { name })}</p>
      </ConfirmDialog>
    </>
  );
}
