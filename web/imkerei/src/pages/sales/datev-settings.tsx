// "DATEV" in the settings: chart of accounts, the five accounts and the
// numbers of the tax office for the DATEV export. The accounts are preset
// from the chart and marked "bitte prüfen" until the keeper saves them as
// checked. A new chart is saved after asking: the module puts all
// accounts back to its defaults. Only with network.
import { type FormEvent, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { useDatevSettings, usePutDatevSettings } from '@/api/sales-hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Field, selectClass } from '@/components/field';
import { useOfflineReason } from '@/components/offline-reason';
import { ErrorView, Loading } from '@/components/states';
import { DATEV_ACCOUNTS, DATEV_ADVISOR, DATEV_CHARTS, DATEV_CLIENT, type DatevAccount, type DatevAccounts, type DatevChart, type DatevSettings } from '@/types';
import { fieldError } from '../honey/honey-parts';
import { SalesErrorText } from './sales-parts';

const ACCOUNT = /^\d{4}$/;

/** A number of the header: '' is none, null is wrong. */
function parseNumber(text: string, bounds: { min: number; max: number }): number | undefined | null {
  const v = text.trim();
  if (v === '') return undefined;
  if (!/^\d+$/.test(v)) return null;
  const n = Number(v);
  return n >= bounds.min && n <= bounds.max ? n : null;
}

type Errors = Partial<Record<DatevAccount | 'advisor' | 'client', string>>;

function check(accounts: DatevAccounts, advisor: string, client: string): Errors {
  const errors: Errors = {};
  for (const a of DATEV_ACCOUNTS) if (!ACCOUNT.test(accounts[a].trim())) errors[a] = 'sales.datev.accountInvalid';
  for (const a of ['revenue0', 'revenue7', 'revenue19'] as const) {
    const v = accounts[a].trim();
    if (!errors[a] && (v === accounts.cash.trim() || v === accounts.bank.trim())) errors[a] = 'sales.datev.sameAccount';
  }
  if (parseNumber(advisor, DATEV_ADVISOR) === null) errors.advisor = 'sales.datev.advisorInvalid';
  if (parseNumber(client, DATEV_CLIENT) === null) errors.client = 'sales.datev.clientInvalid';
  return errors;
}

type Put = ReturnType<typeof usePutDatevSettings>;

function DatevForm({ settings, put }: { settings: DatevSettings; put: Put }) {
  const { t } = useTranslation();
  const id = useId();
  const offline = useOfflineReason({ text: t('sales.offlineOnly') });
  const [accounts, setAccounts] = useState<DatevAccounts>(settings.accounts);
  const [advisor, setAdvisor] = useState(settings.advisorNumber?.toString() ?? '');
  const [client, setClient] = useState(settings.clientNumber?.toString() ?? '');
  const [tried, setTried] = useState(false);
  // The chart picked but not yet confirmed.
  const [nextChart, setNextChart] = useState<DatevChart | null>(null);
  const dirty = DATEV_ACCOUNTS.some((a) => accounts[a].trim() !== settings.accounts[a]);
  const errors = check(accounts, advisor, client);
  const disabled = !offline.online || put.isPending;

  /** The numbers as typed when they are right, else as saved. */
  const numbers = () => {
    const a = parseNumber(advisor, DATEV_ADVISOR);
    const c = parseNumber(client, DATEV_CLIENT);
    return { advisorNumber: a === null ? settings.advisorNumber : (a ?? null), clientNumber: c === null ? settings.clientNumber : (c ?? null) };
  };

  const changeChart = (chart: DatevChart) => {
    setNextChart(null);
    put.mutate({ chart, ...numbers(), confirmed: false });
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setTried(true);
    if (Object.keys(errors).length > 0) return;
    const trimmed = Object.fromEntries(DATEV_ACCOUNTS.map((a) => [a, accounts[a].trim()])) as DatevAccounts;
    put.mutate({ chart: settings.chart, accounts: trimmed, ...numbers(), confirmed: true });
  };

  return (
    <form className="flex flex-col gap-4" noValidate onSubmit={submit} aria-labelledby={`${id}-title`}>
      <h2 id={`${id}-title`} className="text-title-large">
        {t('sales.datev.title')}
      </h2>
      <p className="text-body-medium text-on-surface-variant">{t('sales.datev.intro')}</p>
      {settings.confirmed ? (
        <p className="text-body-medium">{t('sales.datev.confirmed')}</p>
      ) : (
        <Alert role="note">
          <AlertDescription>{t('sales.datev.unconfirmed')}</AlertDescription>
        </Alert>
      )}
      <Field label={t('sales.datev.chart')} hint={t('sales.datev.chartHint')} className="medium:max-w-xs">
        <select className={selectClass()} value={settings.chart} disabled={disabled} onChange={(e) => setNextChart(e.target.value as DatevChart)}>
          {DATEV_CHARTS.map((c) => (
            <option key={c} value={c}>
              {c}
            </option>
          ))}
        </select>
      </Field>
      <div className="grid grid-cols-1 gap-3 medium:grid-cols-2">
        {DATEV_ACCOUNTS.map((a) => (
          <Field key={a} label={t(`sales.datev.${a}`)} hint={t('sales.datev.default', { account: settings.defaults[a] })} error={fieldError(tried && errors[a])}>
            <Input
              inputMode="numeric"
              autoComplete="off"
              maxLength={4}
              value={accounts[a]}
              onChange={(e) => setAccounts({ ...accounts, [a]: e.target.value })}
            />
          </Field>
        ))}
        <Field label={t('sales.datev.advisor')} hint={t('sales.datev.advisorHint')} error={fieldError(tried && errors.advisor)}>
          <Input inputMode="numeric" autoComplete="off" maxLength={7} value={advisor} onChange={(e) => setAdvisor(e.target.value)} />
        </Field>
        <Field label={t('sales.datev.client')} hint={t('sales.datev.clientHint')} error={fieldError(tried && errors.client)}>
          <Input inputMode="numeric" autoComplete="off" maxLength={5} value={client} onChange={(e) => setClient(e.target.value)} />
        </Field>
      </div>
      <Button type="submit" className="w-full medium:w-auto medium:self-start" disabled={disabled} aria-describedby={offline.describedBy}>
        {t('sales.datev.save')}
      </Button>
      {offline.reason}
      <ConfirmDialog
        open={nextChart !== null}
        title={t('sales.datev.chartTitle', { chart: nextChart ?? '' })}
        text={t('sales.datev.chartText', { chart: nextChart ?? '' })}
        confirm={t('sales.datev.chartConfirm')}
        busy={put.isPending}
        offlineText={t('sales.offlineOnly')}
        onCancel={() => setNextChart(null)}
        onConfirm={() => nextChart && changeChart(nextChart)}
      >
        {dirty && <p className="text-body-medium mb-6">{t('sales.datev.chartUnsaved')}</p>}
      </ConfirmDialog>
    </form>
  );
}

/** The section of the settings page. */
export function DatevSection() {
  const { t } = useTranslation();
  const settings = useDatevSettings();
  // Here, not in the form: the form starts afresh with each saved answer.
  const put = usePutDatevSettings();
  if (settings.isPending) return <Loading />;
  if (settings.isError) return <ErrorView error={settings.error} retry={() => void settings.refetch()} />;
  const d = settings.data;
  return (
    <section className="flex flex-col gap-3">
      {/* A saved answer gives the form fresh values: the chart may have reset the accounts. */}
      <DatevForm key={`${d.chart}|${d.updatedAt ?? ''}`} settings={d} put={put} />
      <p role="status" className="text-body-medium empty:hidden">
        {put.isSuccess ? (put.variables.confirmed ? t('sales.datev.saved') : t('sales.datev.chartChanged', { chart: put.data.chart })) : ''}
      </p>
      <SalesErrorText error={put.error} />
    </section>
  );
}
