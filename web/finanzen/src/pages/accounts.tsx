import { Plus, Store } from 'lucide-react';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { useAccounts, useMe, useRoles, useSubCash, useYears } from '@/api/hooks';
import { AccountDialog } from '@/components/account-dialog';
import { FestkasseDialog } from '@/components/festkasse-dialog';
import { type AccountAction, AccountList } from '@/components/account-list';
import { StatusBanners } from '@/components/banners';
import { Message } from '@/components/message';
import { OpeningDialog } from '@/components/opening-dialog';
import { SubCashDialog } from '@/components/sub-cash-dialog';
import { HelpLink, PageHeader } from '@/components/page';
import { Empty, ErrorView, Loading } from '@/components/states';
import { useReturnFocus } from '@/lib/return-focus';
import { usePermissions } from '@/lib/rights';
import type { Account } from '@/types';
import { pickYear } from './ledger';

type Open = { kind: 'create' } | { kind: 'fest' } | AccountAction | null;

/**
 * Konten und Anfangsbestände (/accounts?year=<jahr>, finanzen.einrichten):
 * every account with its opening balance of the year, as cards and from
 * 840 px as a table; "Konto anlegen", "Ändern" and "Anfangsbestand" open
 * their dialogs. Each account names the roles of its sub cash box (names
 * from GET /api/roles; without the core their IDs) and "Rollen zuordnen"
 * opens the dialog; if only GET /api/sub-cash fails, the accounts stay
 * usable and the line says so. With finanzen.buchen too, "Festkasse
 * öffnen" creates an open till with its change money; afterwards the
 * page offers to assign it a sub cash box. With four eyes on, a change
 * that waits for a second person (F4d-vi) leaves the list as it is and
 * the message links to "Freigaben". The address holds only the year.
 */
export function AccountsPage() {
  const { t } = useTranslation();
  const today = useMe().data?.today ?? '';
  const [params, setParams] = useSearchParams();
  const years = useYears();
  const yearList = useMemo(() => (years.data ?? []).map((y) => y.year), [years.data]);
  const year = pickYear(yearList, params.get('year') ? Number(params.get('year')) : null, today);
  const accounts = useAccounts(year, !years.isPending);
  const subCash = useSubCash(true);
  const roles = useRoles(true);
  const roleIds = useMemo(() => new Map((subCash.data ?? []).map((s) => [s.account_id, s.role_ids])), [subCash.data]);
  const roleNames = useMemo(() => new Map((roles.data ?? []).map((r) => [r.id, r.name])), [roles.data]);
  const subCashOf = (accountId: string) => roleIds.get(accountId) ?? [];
  const subCashNames = (accountId: string): string | null => {
    const ids = subCashOf(accountId);
    if (ids.length === 0) return null;
    // Without the core the IDs stand in; a role the core no longer knows says so.
    return ids.map((r) => roleNames.get(r) ?? (roles.isSuccess ? t('accounts.roleGone', { id: r }) : r)).join(', ');
  };
  const [open, setOpen] = useState<Open>(null);
  const [message, setMessage] = useState<string | null>(null);
  // After a request that waits for a second person, the message links to the approvals.
  const [toApprovals, setToApprovals] = useState(false);
  // The cash box just opened: the page offers its sub cash box until the next step.
  const [opened, setOpened] = useState<Account | null>(null);
  const may = usePermissions();
  const focus = useReturnFocus();

  const show = (o: Exclude<Open, null>, from: HTMLElement) => {
    focus.remember(from);
    setMessage(null);
    setToApprovals(false);
    setOpened(null);
    setOpen(o);
  };
  const close = () => {
    setOpen(null);
    focus.restore();
  };
  const done = (m: string, waiting = false) => {
    setOpen(null);
    setMessage(m);
    setToApprovals(waiting);
    focus.restore();
  };

  const header = (
    <PageHeader
      title={t('accounts.title')}
      help="/hilfe/finanzen-einrichten#konten"
      actions={
        <>
          {may.cashBox && (
            <Button variant="outline" onClick={(e) => show({ kind: 'fest' }, e.currentTarget)}>
              <Store aria-hidden="true" />
              {t('festkasse.open')}
            </Button>
          )}
          <Button onClick={(e) => show({ kind: 'create' }, e.currentTarget)}>
            <Plus aria-hidden="true" />
            {t('accounts.create')}
          </Button>
        </>
      }
    />
  );
  if (years.isPending || accounts.isPending || subCash.isPending) {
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
      {!may.cashBox && <p className="text-body-medium text-on-surface-variant">{t('festkasse.rightsNote')}</p>}
      <Message text={message} waiting={toApprovals}>
        {toApprovals && (
          <Button asChild variant="outline">
            <Link to="/approvals">{t('festkasse.toApprovals')}</Link>
          </Button>
        )}
      </Message>
      {opened && (
        <div className="flex flex-wrap items-center gap-2">
          <p className="text-body-medium">{t('festkasse.whoKeeps')}</p>
          <Button variant="outline" onClick={(e) => show({ kind: 'subCash', account: opened }, e.currentTarget)}>
            {t('festkasse.assign')}
          </Button>
        </div>
      )}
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
      <HelpLink href="/hilfe/finanzen-einrichten#teilkassen" label={t('accounts.subCashHelp')} className="-ms-3 self-start" />
      {subCash.isError && (
        <Alert role="alert" variant="destructive" className="flex-col">
          <AlertDescription>{t('accounts.subCashFailed')}</AlertDescription>
          <Button variant="outline" onClick={() => void subCash.refetch()} disabled={subCash.isFetching}>
            {t('action.retry')}
          </Button>
        </Alert>
      )}
      <AccountList
        accounts={list}
        year={year}
        onOpen={(a, from) => show(a, from)}
        subCash={(a) => subCashNames(a.id)}
        subCashUnknown={subCash.isError}
      />
      {open?.kind === 'create' && <AccountDialog onClose={close} onDone={done} />}
      {open?.kind === 'fest' && (
        <FestkasseDialog
          accounts={list}
          today={today}
          onClose={close}
          onDone={(m, account) => {
            done(m, account === null);
            setOpened(account);
          }}
        />
      )}
      {open?.kind === 'edit' && <AccountDialog account={open.account} onClose={close} onDone={done} />}
      {open?.kind === 'subCash' && <SubCashDialog account={open.account} assigned={subCashOf(open.account.id)} onClose={close} onDone={done} />}
      {open?.kind === 'opening' && <OpeningDialog account={open.account} year={open.year} onClose={close} onDone={done} />}
    </>
  );
}
