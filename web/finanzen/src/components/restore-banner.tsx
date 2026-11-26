import { useQueryClient } from '@tanstack/react-query';
import { type FormEvent, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { keys, useRestore } from '@/api/hooks';
import { api } from '@/lib/api';
import { formatTime } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/rights';
import { useWide } from '@/lib/wide';
import type { NextNumber } from '@/types';
import { Message } from './message';
import { Modal } from './modal';
import { HelpLink } from './page';
import { ChangeError } from './states';

/** The highest next number the server takes. */
export const MAX_NEXT = 999_999;

/** The id of the note that says why booking is locked; buttons it locks point at it. */
export const LOCK_NOTE_ID = 'restore-lock';

/** Whether booking, reversing and booking from a draft are locked by a restore not yet confirmed. */
export function useRestoreLocked(): boolean {
  return useRestore().data?.locked === true;
}

/**
 * After a restore from a backup: a banner on every page, booking is
 * locked. With finanzen.abschliessen it opens the dialog that confirms
 * the next numbers per account and year; without, it says who may.
 */
export function RestoreBanner() {
  const { t, i18n } = useTranslation();
  const may = usePermissions();
  const restore = useRestore();
  const [open, setOpen] = useState(false);
  const [done, setDone] = useState(false);
  const r = restore.data;
  if (!r?.locked) return done ? <Message text={t('restore.done')} /> : null;
  const at = r.restored_at;
  return (
    <section aria-labelledby="restore-title" className="bg-error-container text-on-error-container flex flex-col items-start gap-2 rounded-medium p-4">
      <h2 id="restore-title" className="text-title-medium">
        {t('restore.title')}
      </h2>
      <p id={LOCK_NOTE_ID} role="status" className="text-body-medium">
        {at ? t('restore.text', { at: formatTime(at, i18n.language) }) : t('restore.unreadable')}
      </p>
      {may.close ? (
        at && (
          <Button variant="outline" onClick={() => setOpen(true)}>
            {t('restore.confirm')}
          </Button>
        )
      ) : (
        <p className="text-body-medium">{t('restore.askClose')}</p>
      )}
      <HelpLink href="/hilfe/finanzen#wiederherstellung" label={t('restore.help')} className="text-on-error-container -ms-3" />
      {open && at && (
        <RestoreDialog
          restoredAt={at}
          numbers={r.next_numbers}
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

function RestoreDialog({ restoredAt, numbers, onClose, onDone }: { restoredAt: string; numbers: NextNumber[]; onClose: () => void; onDone: () => void }) {
  const { t } = useTranslation();
  const online = useOnline();
  const wide = useWide();
  const qc = useQueryClient();
  const id = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const rowKey = (n: NextNumber) => `${n.account_id}/${n.year}`;
  const [values, setValues] = useState<Record<string, string>>(() => Object.fromEntries(numbers.map((n) => [rowKey(n), String(n.next)])));
  const [problems, setProblems] = useState<Record<string, boolean>>({});
  const [checked, setChecked] = useState(false);
  const [missingCheck, setMissingCheck] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const valid = (n: NextNumber) => {
    const v = (values[rowKey(n)] ?? '').trim();
    return /^\d{1,6}$/.test(v) && Number(v) >= n.next && Number(v) <= MAX_NEXT;
  };
  const send = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    const bad = Object.fromEntries(numbers.filter((n) => !valid(n)).map((n) => [rowKey(n), true]));
    setProblems(bad);
    setMissingCheck(!checked);
    if (Object.keys(bad).length > 0 || !checked) {
      window.setTimeout(() => (formRef.current?.querySelector('[aria-invalid="true"]') as HTMLElement | null)?.focus(), 0);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const answer = await api.ackRestore(
        restoredAt,
        numbers.map((n) => ({ account_id: n.account_id, year: n.year, next: Number(values[rowKey(n)]) })),
      );
      qc.setQueryData(keys.restore, answer);
      await qc.invalidateQueries({ queryKey: keys.settings });
      onDone();
    } catch (err) {
      setError(err);
      setBusy(false);
    }
  };
  // The field of a pair: in the table its label is only for screen readers, on a card it shows.
  const field = (n: NextNumber, inTable: boolean) => {
    const k = rowKey(n);
    const inputId = `${id}-${k}`;
    return (
      <div className="flex flex-col gap-1">
        <label htmlFor={inputId} className={inTable ? 'sr-only' : 'text-label-large'}>
          {t('restore.field', { code: n.code, year: n.year })}
        </label>
        <Input
          id={inputId}
          inputMode="numeric"
          autoComplete="off"
          className={inTable ? 'w-24' : 'w-full'}
          value={values[k] ?? ''}
          aria-invalid={problems[k] ? true : undefined}
          aria-describedby={problems[k] ? `${inputId}-error` : undefined}
          onChange={(e) => {
            setValues({ ...values, [k]: e.target.value });
            setProblems({ ...problems, [k]: false });
          }}
        />
        {problems[k] && (
          <p id={`${inputId}-error`} className="text-body-small text-error">
            {t('restore.fieldInvalid', { least: n.next, most: MAX_NEXT })}
          </p>
        )}
      </div>
    );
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
        {wide ? (
          <table className="text-body-medium w-full border-collapse">
            <thead>
              <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
                <th scope="col" className="p-1 text-start">{t('restore.col.account')}</th>
                <th scope="col" className="p-1 text-start">{t('restore.col.year')}</th>
                <th scope="col" className="p-1 text-end">{t('restore.col.suggested')}</th>
                <th scope="col" className="p-1 text-start">{t('restore.col.next')}</th>
              </tr>
            </thead>
            <tbody>
              {numbers.map((n) => (
                <tr key={rowKey(n)} className="border-outline-variant border-b align-top">
                  <td className="p-1 pt-4">{n.code}</td>
                  <td className="p-1 pt-4 tabular-nums">{n.year}</td>
                  <td className="p-1 pt-4 text-end tabular-nums">{n.next}</td>
                  <td className="p-1">{field(n, true)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <ul className="flex flex-col gap-2">
            {numbers.map((n) => (
              <li key={rowKey(n)} className="border-outline-variant flex flex-col gap-2 rounded-medium border p-3">
                <dl className="text-body-medium grid grid-cols-[auto_1fr] gap-x-3 gap-y-1">
                  <dt className="text-on-surface-variant">{t('restore.col.account')}</dt>
                  <dd className="break-words">{n.code}</dd>
                  <dt className="text-on-surface-variant">{t('restore.col.year')}</dt>
                  <dd className="tabular-nums">{n.year}</dd>
                  <dt className="text-on-surface-variant">{t('restore.col.suggested')}</dt>
                  <dd className="tabular-nums">{n.next}</dd>
                </dl>
                {field(n, false)}
              </li>
            ))}
          </ul>
        )}
        <div className="flex flex-col gap-1">
          <label className="text-body-large flex min-h-12 items-start gap-3">
            <input
              type="checkbox"
              className="accent-primary mt-1 size-5 shrink-0"
              checked={checked}
              aria-invalid={missingCheck ? true : undefined}
              aria-describedby={missingCheck ? `${id}-check-error` : undefined}
              onChange={(e) => {
                setChecked(e.target.checked);
                setMissingCheck(false);
              }}
            />
            <span>{t('restore.check')}</span>
          </label>
          {missingCheck && (
            <p id={`${id}-check-error`} className="text-body-small text-error">
              {t('restore.checkMissing')}
            </p>
          )}
        </div>
        <ChangeError error={error} context="restore" />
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
