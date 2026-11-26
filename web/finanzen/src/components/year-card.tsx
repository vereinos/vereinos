import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { keys, useChange, useMe, useYears } from '@/api/hooks';
import { api } from '@/lib/api';
import { formatTime } from '@/lib/format';
import { useReturnFocus } from '@/lib/return-focus';
import { FIRST_YEAR, yearOf } from '@/lib/setup';
import { ConfirmDialog } from './confirm-dialog';
import { Field } from './field';
import { HelpLink } from './page';
import { ChangeError, ErrorView, Loading } from './states';
import { focusFirstError } from './yes-no';

/**
 * The fiscal years: the list, and opening the first (a year from 2000 to
 * this one) or the next (only up to next year), after a question, since
 * a year is never deleted. onDone gets the message of a year opened.
 * In the setup wizard (wizard) its intro and help stand above: the
 * heading is for screen readers only, and the next year is offered only
 * while no year is open. Outside the wizard each year leads to its
 * closing (/closing?year=…); the wizard is not left from here.
 */
export function YearCard({ onDone, wizard = false }: { onDone: (message: string) => void; wizard?: boolean }) {
  const { t, i18n } = useTranslation();
  const today = useMe().data?.today ?? '';
  const current = today ? yearOf(today) : new Date().getFullYear();
  const years = useYears();
  const [first, setFirst] = useState(String(current));
  const [firstError, setFirstError] = useState<string | undefined>();
  const [asking, setAsking] = useState<number | null>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const firstBox = useRef<HTMLDivElement>(null);
  const focus = useReturnFocus();
  const open = useChange((year: number) => api.openYear(year), [keys.years, keys.accounts]);

  const ask = (year: number, from: HTMLElement) => {
    focus.remember(from);
    open.reset();
    setAsking(year);
  };
  const askFirst = (from: HTMLElement) => {
    const y = /^\d{4}$/.test(first.trim()) ? Number(first.trim()) : NaN;
    if (!(y >= FIRST_YEAR && y <= current)) {
      setFirstError(t('settings.years.firstInvalid', { min: FIRST_YEAR, max: current }));
      focusFirstError(firstBox.current);
      return;
    }
    setFirstError(undefined);
    ask(y, from);
  };
  const cancel = () => {
    setAsking(null);
    open.reset();
    focus.restore(() => heading.current);
  };
  const confirm = () => {
    if (asking === null || open.isPending) return;
    const year = asking;
    open.mutate(year, {
      onSuccess: () => {
        setAsking(null);
        onDone(t('settings.years.opened', { year }));
        focus.restore(() => heading.current);
      },
    });
  };

  const list = years.data ?? [];
  const last = list.length > 0 ? Math.max(...list.map((y) => y.year)) : null;
  const next = last === null ? null : last + 1;
  const offerNext = !wizard || !list.some((y) => y.state === 'OPEN');
  return (
    <section aria-labelledby="years-title" className="flex flex-col gap-3">
      {wizard ? (
        <h2 id="years-title" ref={heading} tabIndex={-1} className="sr-only">
          {t('settings.years.title')}
        </h2>
      ) : (
        <>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 id="years-title" ref={heading} tabIndex={-1} className="text-title-large outline-none">
              {t('settings.years.title')}
            </h2>
            <HelpLink href="/hilfe/finanzen-einrichten#geschaeftsjahr" />
          </div>
          <p className="text-body-medium text-on-surface-variant">{t('settings.years.text')}</p>
        </>
      )}
      {years.isPending ? (
        <Loading />
      ) : years.isError ? (
        <ErrorView error={years.error} retry={() => void years.refetch()} />
      ) : (
        <>
          {list.length === 0 ? (
            <div ref={firstBox} className="flex flex-col items-start gap-3">
              <p className="text-body-large">{t('settings.years.none')}</p>
              <Field label={t('settings.years.first')} hint={t('settings.years.firstHint', { min: FIRST_YEAR, max: current })} error={firstError} className="w-full max-w-60">
                <Input inputMode="numeric" maxLength={4} autoComplete="off" value={first} onChange={(e) => setFirst(e.target.value)} />
              </Field>
              <Button onClick={(e) => askFirst(e.currentTarget)}>{t('settings.years.openFirst')}</Button>
            </div>
          ) : (
            <>
              <ul className="flex flex-col gap-2">
                {[...list].reverse().map((y) => (
                  <li key={y.year} className="bg-surface-container-low border-outline-variant flex flex-wrap items-baseline justify-between gap-2 rounded-medium border px-4 py-3">
                    <span className="text-title-medium tabular-nums">{y.year}</span>
                    <span className="text-body-medium text-on-surface-variant">
                      {t('settings.years.state', { state: t(`settings.years.stateName.${y.state}`, { defaultValue: y.state }), at: formatTime(y.opened_at, i18n.language) })}
                    </span>
                    {!wizard && (
                      <Link
                        to={`/closing?year=${y.year}`}
                        aria-label={t('settings.years.closingLabel', { year: y.year })}
                        className="text-primary text-label-large inline-flex min-h-12 items-center rounded-full px-3 underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring"
                      >
                        {t('settings.years.closing')}
                      </Link>
                    )}
                  </li>
                ))}
              </ul>
              {!offerNext ? null : next !== null && next <= current + 1 ? (
                <Button variant="outline" className="self-start" onClick={(e) => ask(next, e.currentTarget)}>
                  {t('settings.years.openNext', { year: next })}
                </Button>
              ) : (
                <p className="text-body-medium text-on-surface-variant">{t('settings.years.nextLater', { year: next, from: (next ?? 0) - 1 })}</p>
              )}
            </>
          )}
        </>
      )}
      <ConfirmDialog
        open={asking !== null}
        title={t('settings.years.confirmTitle', { year: asking })}
        text={t('settings.years.confirmText', { year: asking, next: (asking ?? 0) + 1 })}
        confirm={t('settings.years.confirm', { year: asking })}
        tone="default"
        busy={open.isPending}
        hold
        onCancel={cancel}
        onConfirm={confirm}
      >
        {open.error !== null && (
          <div className="mb-4">
            <ChangeError error={open.error} context="year" />
          </div>
        )}
      </ConfirmDialog>
    </section>
  );
}
