import { Plus } from 'lucide-react';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { useAccounts, useMe, useYears } from '@/api/hooks';
import { AccountDialog } from '@/components/account-dialog';
import { type AccountAction, AccountList } from '@/components/account-list';
import { StatusBanners } from '@/components/banners';
import { Message } from '@/components/message';
import { OpeningDialog } from '@/components/opening-dialog';
import { PageHeader } from '@/components/page';
import { Empty, ErrorView, Loading } from '@/components/states';
import { useReturnFocus } from '@/lib/return-focus';
import { pickYear } from './ledger';

type Open = { kind: 'create' } | AccountAction | null;

/**
 * Konten und Anfangsbestände (/accounts?year=<jahr>, finanzen.einrichten):
 * every account with its opening balance of the year, as cards and from
 * 840 px as a table; "Konto anlegen", "Ändern" and "Anfangsbestand" open
 * their dialogs. The address holds only the year.
 */
export function AccountsPage() {
  const { t } = useTranslation();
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
      <AccountList accounts={list} year={year} onOpen={(a, from) => show(a, from)} />
      {open?.kind === 'create' && <AccountDialog onClose={close} onDone={done} />}
      {open?.kind === 'edit' && <AccountDialog account={open.account} onClose={close} onDone={done} />}
      {open?.kind === 'opening' && <OpeningDialog account={open.account} year={open.year} onClose={close} onDone={done} />}
    </>
  );
}
