// The own varroa thresholds (W1), next to the treatment products under the
// stock: twelve months with the mite fall per day and the mites per 10 g
// of a sample. Until they are saved once, the page says "Vorgabe – bitte
// prüfen" once (in the card on top, else above the months); the card has
// "Später" (the hint stays on the overview) and "Jetzt nicht" (it goes
// there, only on this device).
import { RotateCcw } from 'lucide-react';
import { useEffect, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { useResetVarroaThresholds, useSaveVarroaThresholds, useVarroaThresholds } from '@/api/varroa-hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading, MutationError } from '@/components/states';
import { monthName } from '@/components/varroa-count';
import { formatNumber, numberText } from '@/lib/format';
import { dismissReview, parseThreshold } from '@/lib/varroa';
import type { VarroaThresholds } from '@/types/varroa';

type Row = { fall: string; sample: string };

const text = (v: number | null, lang: string) => (v === null ? '' : numberText(v, lang));
const rowsOf = (data: VarroaThresholds, lang: string): Row[] =>
  data.months.map((m) => ({ fall: text(m.fallPerDay, lang), sample: text(m.per10g, lang) }));

function DefaultOf({ value }: { value: number | null }) {
  const { t, i18n } = useTranslation();
  return (
    <span className="text-body-small text-on-surface-variant">
      {value === null ? t('varroa.thresholds.defaultNone') : t('varroa.thresholds.defaultValue', { value: formatNumber(value, i18n.language) })}
    </span>
  );
}

function Form({ data }: { data: VarroaThresholds }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const id = useId();
  const save = useSaveVarroaThresholds();
  const reset = useResetVarroaThresholds();
  const offline = useOfflineReason({ text: t('varroa.thresholds.offline') });
  const [rows, setRows] = useState<Row[]>(() => rowsOf(data, lang));
  const [tried, setTried] = useState(false);
  const [card, setCard] = useState(data.confirmedAt === null);
  const [resetting, setResetting] = useState(false);
  const [announcement, setAnnouncement] = useState('');
  useEffect(() => {
    setRows(rowsOf(data, lang));
    if (data.confirmedAt === null) setCard(true);
  }, [data, lang]);
  const parsed = rows.map((r) => ({ fall: parseThreshold(r.fall), sample: parseThreshold(r.sample) }));
  const valid = parsed.every((p) => p.fall !== undefined && p.sample !== undefined);
  const unconfirmed = data.confirmedAt === null;
  const set = (i: number, field: keyof Row, v: string) => setRows((rs) => rs.map((r, j) => (j === i ? { ...r, [field]: v } : r)));
  const submit = () => {
    setTried(true);
    if (!valid) return;
    save.mutate(
      parsed.map((p, i) => ({ month: i + 1, fallPerDay: p.fall ?? null, per10g: p.sample ?? null })),
      {
        onSuccess: () => {
          setTried(false);
          setCard(false);
          setAnnouncement(t('varroa.thresholds.saved'));
        },
      },
    );
  };
  return (
    <>
      {card && unconfirmed && (
        <Alert>
          <AlertTitle className="flex flex-wrap items-center gap-2">
            {t('varroa.thresholds.reviewTitle')}
            <Badge variant="tertiary">{t('varroa.thresholds.unconfirmed')}</Badge>
          </AlertTitle>
          <AlertDescription className="flex flex-col items-start gap-2">
            <p>{t('varroa.thresholds.reviewText')}</p>
            <p className="text-body-small">{t('varroa.thresholds.laterHint')}</p>
            <div className="flex flex-wrap gap-2">
              <Button type="button" variant="outline" onClick={() => setCard(false)}>
                {t('varroa.thresholds.later')}
              </Button>
              <Button
                type="button"
                variant="ghost"
                onClick={() => {
                  dismissReview();
                  setCard(false);
                }}
              >
                {t('varroa.thresholds.notNow')}
              </Button>
            </div>
          </AlertDescription>
        </Alert>
      )}
      {!card && unconfirmed && (
        <div>
          <Badge variant="tertiary">{t('varroa.thresholds.unconfirmed')}</Badge>
        </div>
      )}
      <p role="status" className="text-body-large empty:hidden">
        {announcement}
      </p>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <ul className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large" aria-label={t('varroa.thresholds.title')}>
          {data.months.map((m, i) => {
            const name = monthName(m.month, lang);
            const bad = (v: number | null | undefined) => tried && v === undefined;
            return (
              <li key={m.month} className="flex flex-col gap-2 px-4 py-3">
                <h2 className="text-title-medium">{name}</h2>
                <div className="grid grid-cols-1 gap-3 min-[420px]:grid-cols-2">
                  {(
                    [
                      ['fall', 'fallNamed', 'fall', m.defaultFallPerDay, parsed[i]!.fall],
                      ['sample', 'sampleNamed', 'sample', m.defaultPer10g, parsed[i]!.sample],
                    ] as const
                  ).map(([field, named, label, def, value]) => {
                    const inputId = `${id}-${m.month}-${field}`;
                    return (
                      <div key={field} className="flex min-w-0 flex-col gap-1">
                        <label htmlFor={inputId} className="text-body-medium">
                          {t(`varroa.thresholds.${label}`)}
                        </label>
                        <Input
                          id={inputId}
                          inputMode="decimal"
                          autoComplete="off"
                          aria-label={t(`varroa.thresholds.${named}`, { month: name })}
                          aria-invalid={bad(value) || undefined}
                          aria-describedby={bad(value) ? `${inputId}-error` : `${inputId}-default`}
                          value={rows[i]![field]}
                          onChange={(e) => set(i, field, e.target.value)}
                        />
                        <span id={`${inputId}-default`}>
                          <DefaultOf value={def} />
                        </span>
                        {bad(value) && (
                          <span id={`${inputId}-error`} className="text-body-small text-error">
                            {t('varroa.thresholds.invalid')}
                          </span>
                        )}
                      </div>
                    );
                  })}
                </div>
              </li>
            );
          })}
        </ul>
        <MutationError error={save.error ?? reset.error} saving />
        {offline.reason}
        <div className="flex flex-wrap gap-2">
          <Button type="submit" disabled={save.isPending || !offline.online} aria-describedby={offline.describedBy}>
            {t('varroa.thresholds.save')}
          </Button>
          <Button type="button" variant="outline" onClick={() => setResetting(true)} disabled={!offline.online} aria-describedby={offline.describedBy}>
            <RotateCcw aria-hidden="true" />
            {t('varroa.thresholds.reset')}
          </Button>
        </div>
      </form>
      <ConfirmDialog
        open={resetting}
        title={t('varroa.thresholds.resetTitle')}
        text={t('varroa.thresholds.resetText')}
        confirm={t('varroa.thresholds.reset')}
        busy={reset.isPending}
        onCancel={() => setResetting(false)}
        onConfirm={() =>
          reset.mutate(undefined, {
            onSuccess: () => {
              dismissReview(false);
              setAnnouncement(t('varroa.thresholds.resetDone'));
            },
            onSettled: () => setResetting(false),
          })
        }
      />
    </>
  );
}

export function VarroaThresholdsPage() {
  const { t } = useTranslation();
  const query = useVarroaThresholds();
  return (
    <>
      <PageHeader
        title={t('varroa.thresholds.title')}
        crumbs={[{ label: t('inventory.title'), to: '/inventory' }, { label: t('varroa.thresholds.title') }]}
        subtitle={<span className="text-body-medium text-on-surface-variant">{t('varroa.thresholds.subtitle')}</span>}
      />
      {query.isPending && <Loading />}
      {query.isError && <ErrorView error={query.error} retry={() => void query.refetch()} />}
      {query.isSuccess && <Form data={query.data} />}
    </>
  );
}
