import { useQueryClient } from '@tanstack/react-query';
import { type FormEvent, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { keys, useMe, useSettings } from '@/api/hooks';
import { api } from '@/lib/api';
import { formatTime } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/rights';
import { Field } from './field';
import { Message } from './message';
import { Modal } from './modal';
import { HelpLink } from './page';
import { ChangeError } from './states';
import { focusFirstError } from './yes-no';

/** The year of a time (RFC 3339) in Europe/Berlin, as the server counts the years of the numbers. */
export function berlinYear(at: string): number {
  return Number(new Intl.DateTimeFormat('en-CA', { year: 'numeric', timeZone: 'Europe/Berlin' }).format(new Date(at)));
}

/** The years to confirm: from the year of the restore marker (Europe/Berlin) to the year of today. */
export function restoreYears(restoredAt: string, today: string): number[] {
  const from = berlinYear(restoredAt);
  const to = Number(today.slice(0, 4));
  const out: number[] = [];
  for (let y = from; y <= to; y++) out.push(y);
  return out;
}

/**
 * After a restore from a backup (restore_pending): a banner on every page;
 * the dialog opens only once today is known, so it always has its years.
 * With spenden.bestaetigen it opens the dialog to enter the highest number
 * on paper per year; until then issuing and revoking are locked, printing
 * is not.
 */
export function RestoreBanner() {
  const { t, i18n } = useTranslation();
  const may = usePermissions();
  const settings = useSettings();
  const [open, setOpen] = useState(false);
  const [done, setDone] = useState(false);
  const today = useMe().data?.today;
  const s = settings.data;
  if (!s?.restore_pending) return done ? <Message text={t('restore.done')} /> : null;
  const at = s.restored_at;
  return (
    <section aria-labelledby="restore-title" className="bg-error-container text-on-error-container flex flex-col items-start gap-2 rounded-medium p-4">
      <h2 id="restore-title" className="text-title-medium">
        {t('restore.title')}
      </h2>
      <p role="status" className="text-body-medium">
        {at ? t('restore.text', { at: formatTime(at, i18n.language) }) : t('restore.unreadable')}
      </p>
      {may.confirm ? (
        at &&
        today && (
          <Button variant="outline" onClick={() => setOpen(true)}>
            {t('restore.confirm')}
          </Button>
        )
      ) : (
        <p className="text-body-medium">{t('restore.askConfirm')}</p>
      )}
      <HelpLink href="/hilfe/spenden-bestaetigungen#wiederherstellung" label={t('restore.help')} className="text-on-error-container -ms-3" />
      {open && at && today && (
        <RestoreDialog
          restoredAt={at}
          today={today}
          nextNumbers={s.next_numbers}
          onClose={() => setOpen(false)}
          onDone={() => {
            setOpen(false);
            setDone(true);
          }}
        />
      )}
    </section>
  );
}

function RestoreDialog({
  restoredAt,
  today,
  nextNumbers,
  onClose,
  onDone,
}: {
  restoredAt: string;
  today: string;
  nextNumbers: Record<string, number>;
  onClose: () => void;
  onDone: () => void;
}) {
  const { t } = useTranslation();
  const online = useOnline();
  const qc = useQueryClient();
  const id = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const years = restoreYears(restoredAt, today);
  const least = (y: number) => Math.max(0, (nextNumbers[String(y)] ?? 1) - 1);
  // Empty at first: the number has to come from the paper, not from a guess of the UI.
  const [values, setValues] = useState<Record<number, string>>({});
  const [problems, setProblems] = useState<Record<number, boolean>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const valid = (y: number) => /^\d{1,6}$/.test((values[y] ?? '').trim()) && Number(values[y]) >= least(y) && Number(values[y]) < 999_999;
  const send = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    const bad = Object.fromEntries(years.filter((y) => !valid(y)).map((y) => [y, true]));
    setProblems(bad);
    if (Object.keys(bad).length > 0) {
      focusFirstError(formRef.current);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await api.restoreAck(restoredAt, Object.fromEntries(years.map((y) => [String(y), Number(values[y]) + 1])));
      await Promise.all([qc.invalidateQueries({ queryKey: keys.settings }), qc.invalidateQueries({ queryKey: keys.receipts })]);
      onDone();
    } catch (err) {
      setError(err);
      setBusy(false);
    }
  };
  return (
    <Modal open labelledBy={`${id}-title`} describedBy={`${id}-text`} onClose={onClose}>
      <form ref={formRef} noValidate onSubmit={(e) => void send(e)} className="flex flex-col gap-4">
        <h2 id={`${id}-title`} className="text-headline-small">
          {t('restore.dialogTitle')}
        </h2>
        <p id={`${id}-text`} className="text-body-medium text-on-surface-variant">
          {t('restore.dialogText')}
        </p>
        <fieldset className="flex flex-col gap-3">
          <legend className="text-label-large mb-1">{t('restore.highest')}</legend>
          {years.map((y) => (
            <Field
              key={y}
              label={t('restore.field', { year: y })}
              hint={t('restore.fieldHint', { least: least(y) })}
              error={problems[y] ? t('restore.fieldInvalid', { least: least(y) }) : undefined}
            >
              <Input
                inputMode="numeric"
                value={values[y] ?? ''}
                onChange={(e) => {
                  setValues({ ...values, [y]: e.target.value });
                  setProblems({ ...problems, [y]: false });
                }}
                className="max-w-32"
                autoComplete="off"
                required
              />
            </Field>
          ))}
        </fieldset>
        <ChangeError error={error} />
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="ghost" onClick={onClose}>
            {t('action.cancel')}
          </Button>
          <Button type="submit" disabled={busy || !online}>
            {t('restore.send')}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
