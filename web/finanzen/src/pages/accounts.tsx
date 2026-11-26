import { Plus } from 'lucide-react';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { useAccounts, useMe, useYears } from '@/api/hooks';
import { AccountDialog } from '@/components/account-dialog';
import { StatusBanners } from '@/components/banners';
import { Message } from '@/components/message';
import { OpeningDialog } from '@/components/opening-dialog';
import { PageHeader } from '@/components/page';
import { Empty, ErrorView, Loading } from '@/components/states';
import { formatSigned } from '@/lib/money';
import { useReturnFocus } from '@/lib/return-focus';
import { useWide } from '@/lib/wide';
import type { Account } from '@/types';
import { pickYear } from './ledger';

type Open = { kind: 'create' } | { kind: 'edit'; account: Account } | { kind: 'opening'; account: Account; year: number } | null;

/**
 * Konten und Anfangsbestände (/accounts?year=<jahr>, finanzen.einrichten):
 * every account with its opening balance of the year, as cards and from
 * 840 px as a table; "Konto anlegen", "Ändern" and "Anfangsbestand" open
 * their dialogs. The address holds only the year.
 */
export function AccountsPage() {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const wide = useWide();
  const today = useMe().data?.today ?? '';
  const [params, setParams] = useSearchParams();
  const years = useYears();
  const yearList = useMemo(() => (years.data ?? []).map((y) => y.year), [years.data]);
  const year = pickYear(yearList, params.get('year') ? Number(params.get('year')) : null, today);
  const accounts = useAccounts(year, !years.isPending);
  const [open, setOpen] = useState<Open>(null);
  const [message, setMessage] = useState<string | null>(null);
  const focus = useReturnFocus();

  const show = (o: Exclude<Open, null>, from: HTMLElement) => {
    focus.remember(from);
    setMessage(null);
    setOpen(o);
  };
  const close = () => {
    setOpen(null);
    focus.restore();
  };
  const done = (m: string) => {
    setOpen(null);
    setMessage(m);
    focus.restore();
  };

  const header = (
    <PageHeader
      title={t('accounts.title')}
      help="/hilfe/finanzen-einrichten#konten"
      actions={
        <Button onClick={(e) => show({ kind: 'create' }, e.currentTarget)}>
          <Plus aria-hidden="true" />
          {t('accounts.create')}
        </Button>
      }
    />
  );
  if (years.isPending || accounts.isPending) {
    return (
      <>
        {header}
        <Loading />
      </>
    );
  }
  if (years.isError || accounts.isError) {
    return (
      <>
        {header}
        <ErrorView error={years.error ?? accounts.error} retry={() => void (years.isError ? years.refetch() : accounts.refetch())} />
      </>
    );
  }
  const list = accounts.data.accounts;
  const opening = (a: Account) => {
    if (a.opening_cents === null) return t('accounts.openingUnset');
    const amount = formatSigned(a.opening_cents, lang);
    return a.opening_cents < 0 ? t('accounts.overdrawn', { amount }) : amount;
  };
  const details = (a: Account) =>
    [
      t(`accounts.kind.${a.kind}`),
      a.cash_mode && t(`accounts.cashMode.${a.cash_mode}`),
      a.iban_last4 && t('accounts.iban', { last4: a.iban_last4 }),
      a.default_area ? t('accounts.area', { area: t(`area.name.${a.default_area}`) }) : t('accounts.noArea'),
    ].filter(Boolean) as string[];
  const status = (a: Account) => <Badge variant={a.active ? 'secondary' : 'outline'}>{t(a.active ? 'accounts.active' : 'accounts.inactive')}</Badge>;
  const actions = (a: Account) => (
    <div className="flex flex-wrap gap-2">
      <Button variant="outline" aria-label={t('accounts.editLabel', { code: a.code })} onClick={(e) => show({ kind: 'edit', account: a }, e.currentTarget)}>
        {t('action.edit')}
      </Button>
      {year !== null && (
        <Button variant="outline" aria-label={t('accounts.openingLabel', { code: a.code, year })} onClick={(e) => show({ kind: 'opening', account: a, year }, e.currentTarget)}>
          {t('accounts.opening')}
        </Button>
      )}
    </div>
  );

  return (
    <>
      {header}
      <StatusBanners />
      <Message text={message} />
      {year === null ? (
        <Empty title={t('accounts.noYear')} text={t('accounts.noYearText')}>
          <Button asChild variant="outline">
            <Link to="/settings">{t('accounts.toYears')}</Link>
          </Button>
        </Empty>
      ) : (
        <div className="flex flex-col gap-1.5">
          <label htmlFor="accounts-year" className="text-label-large">
            {t('accounts.year')}
          </label>
          <Select
            id="accounts-year"
            className="max-w-40"
            value={String(year)}
            onChange={(e) => {
              setMessage(null);
              setParams(new URLSearchParams({ year: e.target.value }), { replace: true });
            }}
          >
            {[...yearList].reverse().map((y) => (
              <option key={y} value={y}>
                {y}
              </option>
            ))}
          </Select>
        </div>
      )}
      {list.length === 0 ? (
        <Empty title={t('accounts.empty')} text={t('accounts.emptyText')} />
      ) : wide ? (
        <div className="overflow-x-auto">
          <table className="text-body-medium w-full border-collapse">
            <thead>
              <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
                <th scope="col" className="p-2 text-start">{t('accounts.col.code')}</th>
                <th scope="col" className="p-2 text-start">{t('accounts.col.name')}</th>
                <th scope="col" className="p-2 text-start">{t('accounts.col.details')}</th>
                <th scope="col" className="p-2 text-start">{t('accounts.col.status')}</th>
                {year !== null && <th scope="col" className="p-2 text-end">{t('accounts.col.opening', { year })}</th>}
                <th scope="col" className="p-2 text-start"><span className="sr-only">{t('accounts.col.actions')}</span></th>
              </tr>
            </thead>
            <tbody>
              {list.map((a) => (
                <tr key={a.id} className="border-outline-variant border-b align-top">
                  <td className="p-2 whitespace-nowrap">{a.code}</td>
                  <td className="p-2 break-words">{a.name}</td>
                  <td className="p-2">{details(a).join(' · ')}</td>
                  <td className="p-2">{status(a)}</td>
                  {year !== null && <td className="p-2 text-end whitespace-nowrap tabular-nums">{opening(a)}</td>}
                  <td className="p-2">{actions(a)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <ul className="flex flex-col gap-3">
          {list.map((a) => (
            <li key={a.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
              <div className="flex flex-wrap items-baseline justify-between gap-2">
                <span className="text-title-medium break-words">{t('ledger.accountChip', { code: a.code, name: a.name })}</span>
                {status(a)}
              </div>
              <p className="text-body-medium text-on-surface-variant">{details(a).join(' · ')}</p>
              {year !== null && <p className="text-body-large tabular-nums">{t('accounts.openingLine', { year, amount: opening(a) })}</p>}
              {actions(a)}
            </li>
          ))}
        </ul>
      )}
      {open?.kind === 'create' && <AccountDialog onClose={close} onDone={done} />}
      {open?.kind === 'edit' && <AccountDialog account={open.account} onClose={close} onDone={done} />}
      {open?.kind === 'opening' && <OpeningDialog account={open.account} year={open.year} onClose={close} onDone={done} />}
    </>
  );
}
