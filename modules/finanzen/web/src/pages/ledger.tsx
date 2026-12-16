import { useQueries } from '@tanstack/react-query';
import { Eye, PenLine, Users } from 'lucide-react';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { Link, useLocation, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { cn } from '@vereinos/ui/lib/utils';
import { keys, useAccounts, useCategories, useCostCenters, useDrafts, useEntries, useMe, useOverview, usePendingApprovals, useYears } from '@/api/hooks';
import { StatusBanners } from '@/components/banners';
import { DraftList } from '@/components/draft-list';
import { EntryList } from '@/components/entry-list';
import { Message } from '@/components/message';
import { LedgerCloseBox } from '@/components/close-box';
import { InboxNotice } from '@/components/inbox-notice';
import { HelpLink, PageHeader } from '@/components/page';
import { LOCK_NOTE_ID, useRestoreLocked } from '@/components/restore-banner';
import { ReverseDialog } from '@/components/reverse-dialog';
import { Empty, ErrorView, Loading } from '@/components/states';
import { runningBalances } from '@/lib/balance';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import { usePermissions } from '@/lib/rights';
import { api } from '@/lib/api';
import { noticeKey } from '@/lib/approval-notice';
import type { SetupClosed } from '@/lib/setup';
import { ACTION_REVERSE, type Approval, type Entry, type ReverseResult } from '@/types';

/** The year to show: the one asked for if it is a fiscal year, else the year of today, else the newest. */
export function pickYear(years: readonly number[], asked: number | null, today: string): number | null {
  if (asked !== null && years.includes(asked)) return asked;
  const current = Number(today.slice(0, 4));
  if (years.includes(current)) return current;
  return years.length > 0 ? Math.max(...years) : null;
}

/** What the setup wizard left behind when it closed: the state and, after "Fertig", what is still missing. */
export function closedMessage(t: TFunction, lang: string, closed: SetupClosed): string {
  const missing = new Intl.ListFormat(lang, { type: 'conjunction' }).format(closed.missing.map((m) => t(`setup.closed.part.${m}`)));
  return t(closed.setup === 'done' && closed.missing.length > 0 ? 'setup.closed.doneMissing' : `setup.closed.${closed.setup}`, { missing });
}

/**
 * The entries of list whose reversal waits for approval: the object of an
 * open approval, and for a transfer the other half too (same
 * transfer_pair_id). An object missing from list is loaded on its own,
 * only while list holds a transfer it could be the half of.
 */
function useWaiting(list: readonly Entry[], approvals: readonly Approval[]): ReadonlySet<string> {
  // Only a reversal names an entry; switching off and closings name the settings or a year.
  const pending = approvals.filter((a) => a.action === ACTION_REVERSE);
  const byId = new Map(list.map((e) => [e.id, e]));
  const transfers = list.some((e) => e.transfer_pair_id !== null);
  const missing = transfers ? pending.map((a) => a.object_id).filter((id) => !byId.has(id)) : [];
  const loaded = useQueries({
    queries: missing.map((id) => ({ queryKey: keys.entry(id), queryFn: () => api.entry(id), gcTime: 0 })),
  });
  const pairs = new Set<string>();
  const out = new Set<string>();
  for (const a of pending) {
    out.add(a.object_id);
    const pair = byId.get(a.object_id)?.transfer_pair_id;
    if (pair) pairs.add(pair);
  }
  for (const q of loaded) if (q.data?.transfer_pair_id) pairs.add(q.data.transfer_pair_id);
  for (const e of list) if (e.transfer_pair_id && pairs.has(e.transfer_pair_id)) out.add(e.id);
  return out;
}

/**
 * The cash book (/): an account as chips and a year, the opening and the
 * closing balance (from the overview), the entries page by page with the
 * balance after each, on an account the session may book on the open
 * drafts of the account and "Stornieren" at every entry that can be
 * reversed, or a note where a half lies on a closed cash box. Reading club-wide with a sub cash box, the other accounts
 * say why they are read only, the own ones are marked, and without an
 * account in the address the first own one is shown. With the right to
 * see approvals (F4d) a line says how many wait, with a link to them, and
 * entries waiting are marked. The address holds only the account ID and
 * the year.
 */
export function LedgerPage() {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const me = useMe();
  const today = me.data?.today ?? '';
  // finanzen.lesen with a sub cash box: every account to read, the own ones to book.
  const mixed = may.read && may.scoped;
  const ownUnknown = mixed && me.data !== undefined && !me.data.sub_cash;
  const [params, setParams] = useSearchParams();
  const years = useYears();
  const yearList = useMemo(() => (years.data ?? []).map((y) => y.year), [years.data]);
  const askedYear = params.get('year') ? Number(params.get('year')) : null;
  const year = pickYear(yearList, askedYear, today);
  const accounts = useAccounts(year, year !== null);
  const active = (accounts.data?.accounts ?? []).filter((a) => a.active);
  const closedBoxes = useMemo(
    () => new Map((accounts.data?.accounts ?? []).filter((a) => a.kind === 'CASH' && !a.active).map((a) => [a.id, a])),
    [accounts.data],
  );
  const closedBox = (e: Entry) => closedBoxes.get(e.account_id) ?? (e.pair_account_id ? closedBoxes.get(e.pair_account_id) : undefined);
  const firstOwn = may.scoped ? active.find((a) => may.mayBook(a.id)) : undefined;
  const account = active.find((a) => a.id === params.get('account')) ?? firstOwn ?? active[0] ?? null;
  const entries = useEntries(account?.id ?? null, year);
  // Only for the closing balance: while it loads or fails, the line is
  // missing, nothing else. Closed to a sub cash box: never asked then.
  const overview = useOverview(account && may.read ? year : null);
  const categories = useCategories();
  const costCenters = useCostCenters();
  const drafts = useDrafts(may.book);
  const pending = usePendingApprovals(may.approvals);
  const pendingList = pending.data ?? [];
  const locked = useRestoreLocked();
  const [reversing, setReversing] = useState<Entry | null>(null);
  // A cash box just closed is gone from the chips: its message takes the focus.
  const [focusMessage, setFocusMessage] = useState(false);
  const location = useLocation();
  // After a reversal that waits for approval, the message links to it.
  const [toApprovals, setToApprovals] = useState(false);
  const [message, setMessage] = useState<string | null>(() => {
    const closed = location.state as (Partial<SetupClosed> & { importClosed?: string }) | null;
    if (closed?.importClosed === 'later' || closed?.importClosed === 'notNow') return t(`import.closed.${closed.importClosed}`);
    return closed?.setup && closed.missing ? closedMessage(t, lang, closed as SetupClosed) : null;
  });
  const catMap = useMemo(() => new Map((categories.data ?? []).map((c) => [c.id, c])), [categories.data]);
  const ccMap = useMemo(() => new Map((costCenters.data ?? []).map((c) => [c.id, c])), [costCenters.data]);

  const choose = (accountId: string | null, y: number | null) => {
    const next = new URLSearchParams();
    if (accountId) next.set('account', accountId);
    if (y !== null) next.set('year', String(y));
    setMessage(null);
    setToApprovals(false);
    setFocusMessage(false);
    setParams(next, { replace: true });
  };

  const own = account !== null && may.mayBook(account.id);
  // Only where some accounts are read only: there the own ones stand out.
  const markOwn = mixed && !ownUnknown;
  const ownBoxes = markOwn ? active.filter((a) => may.mayBook(a.id)) : [];
  const header = (
    <PageHeader
      title={t('ledger.title')}
      subtitle={may.subCash ? t('subCash.ledgerNote') : mixed ? t('subCash.mixedNote') : undefined}
      help={may.subCash ? '/hilfe/finanzen-teilkasse#kassenbuch' : mixed ? '/hilfe/finanzen-teilkasse#mit-lesen' : '/hilfe/finanzen#kassenbuch'}
      actions={
        own && (
          <>
            {account.kind === 'CASH' && account.cash_mode !== null && (
              <Button asChild variant="outline">
                <Link to={`/count?account=${encodeURIComponent(account.id)}`}>{t('ledger.count')}</Link>
              </Button>
            )}
            <Button asChild>
              <Link to={`/book?account=${encodeURIComponent(account.id)}`}>{t('ledger.book')}</Link>
            </Button>
          </>
        )
      }
    />
  );
  const list = entries.data?.pages.flatMap((p) => p.entries) ?? [];
  const waiting = useWaiting(list, pendingList);
  const waitingBanner = pendingList.length > 0 && (
    <Alert role="status" className="flex-col">
      <div className="flex items-start gap-3">
        <Users aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        <AlertDescription>{t('ledger.waiting', { count: pendingList.length })}</AlertDescription>
      </div>
      <Button asChild variant="outline" className="self-start">
        <Link to="/approvals">{t('ledger.toApprovals')}</Link>
      </Button>
    </Alert>
  );
  if (years.isPending || (year !== null && accounts.isPending)) {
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
  if (year === null || !account) {
    return (
      <>
        {header}
        <StatusBanners />
        <Message text={message} />
        <Empty title={t('ledger.emptyTitle')} text={t('ledger.emptyText')}>
          {may.setup ? (
            <Button asChild>
              <Link to="/setup">{t('ledger.setUp')}</Link>
            </Button>
          ) : (
            <p className="text-body-medium text-on-surface-variant">{t('ledger.setUpOther')}</p>
          )}
          <HelpLink href="/hilfe/finanzen#einrichten" label={t('ledger.emptyHelp')} className="-ms-3" />
        </Empty>
      </>
    );
  }
  const balances = runningBalances(account.opening_cents ?? 0, list);
  const closing = overview.data?.accounts.find((a) => a.id === account.id);
  const accountDrafts = (drafts.data ?? []).filter((d) => d.account_id === account.id);
  return (
    <>
      {header}
      <StatusBanners />
      <InboxNotice />
      {ownUnknown && (
        <Alert role="status" className="flex-col">
          <AlertDescription>{t('subCash.mixedUnavailable')}</AlertDescription>
          <Button variant="outline" onClick={() => void me.refetch()} disabled={me.isFetching} aria-busy={me.isFetching}>
            {me.isFetching ? t('subCash.retrying') : t('subCash.retry')}
          </Button>
        </Alert>
      )}
      {/* After a request the message links to the approvals: one line with that link is enough. */}
      {!(toApprovals && message) && waitingBanner}
      <Message text={message} focus={focusMessage}>
        {toApprovals && (
          <Button asChild variant="outline">
            <Link to="/approvals">{t('reverse.toApprovals')}</Link>
          </Button>
        )}
      </Message>
      <div className="flex flex-col gap-3">
        <div role="group" aria-labelledby="ledger-account" className="flex flex-col gap-2">
          <span id="ledger-account" className="text-label-large">
            {t('ledger.account')}
          </span>
          <div className="flex flex-wrap gap-2">
            {active.map((a) => {
              const mark = markOwn && may.mayBook(a.id);
              return (
                <button
                  key={a.id}
                  type="button"
                  aria-pressed={a.id === account.id}
                  onClick={() => choose(a.id, year)}
                  className={cn(
                    'text-label-large border-outline inline-flex min-h-12 items-center rounded-small border px-4 focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring',
                    a.id === account.id ? 'bg-secondary-container text-on-secondary-container border-transparent' : 'text-on-surface-variant',
                  )}
                >
                  {t('ledger.accountChip', { code: a.code, name: a.name })}
                  {mark && (
                    <>
                      <span className="sr-only">, </span>
                      <span className="text-label-medium ms-2 inline-flex items-center gap-1">
                        <PenLine aria-hidden="true" className="size-4" />
                        {t('subCash.ownMark')}
                      </span>
                    </>
                  )}
                </button>
              );
            })}
          </div>
        </div>
        <div className="flex flex-col gap-1.5">
          <label htmlFor="ledger-year" className="text-label-large">
            {t('ledger.year')}
          </label>
          <Select id="ledger-year" className="max-w-40" value={String(year)} onChange={(e) => choose(account.id, Number(e.target.value))}>
            {[...yearList].reverse().map((y) => (
              <option key={y} value={y}>
                {y}
              </option>
            ))}
          </Select>
        </div>
        {/* The import books on every account: finanzen.lesen and finanzen.buchen together, never a sub cash box, only into an open year. */}
        {may.read && may.bookAccounts === 'all' && years.data?.find((y) => y.year === year)?.state === 'OPEN' && (
          <Button asChild variant="outline" className="self-start whitespace-normal">
            <Link to={`/import?year=${year}`}>{t('import.entry')}</Link>
          </Button>
        )}
        <p className="text-body-large">
          {account.opening_cents === null
            ? t('ledger.openingUnset', { year })
            : t('ledger.opening', { year, amount: formatCents(account.opening_cents, lang) })}
        </p>
        {closing && overview.data && (
          <p className="text-body-large">
            {t('ledger.closing', { day: formatDay(overview.data.as_of, lang), amount: formatCents(closing.closing_cents, lang) })}
          </p>
        )}
      </div>
      {may.scoped && !ownUnknown && (
        <div role="status">
          {!own && (
            <Alert className="flex-col">
              <div className="flex items-start gap-3">
                <Eye aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
                <p className="text-body-medium">
                  <span>{t('subCash.readOnly')}</span>
                  <HelpLink href="/hilfe/finanzen-teilkasse#mit-lesen" label={t('subCash.readOnlyHelp')} iconOnly className="-my-3 align-middle" />
                </p>
              </div>
              {ownBoxes.length === 1 && (
                <Button variant="outline" className="self-start" onClick={() => choose(ownBoxes[0]!.id, year)}>
                  {t('subCash.toOwn')}
                </Button>
              )}
            </Alert>
          )}
        </div>
      )}
      {own && <DraftList drafts={accountDrafts} onMessage={setMessage} lockId={locked ? LOCK_NOTE_ID : undefined} />}
      <section aria-labelledby="entries-title" className="flex flex-col gap-3">
        <h2 id="entries-title" className="text-title-large">
          {t('ledger.entries')}
        </h2>
        {entries.isPending ? (
          <Loading />
        ) : entries.isError ? (
          <ErrorView error={entries.error} retry={() => void entries.refetch()} />
        ) : list.length === 0 ? (
          <Empty title={t('ledger.noEntries')} text={own ? t('ledger.noEntriesBook') : undefined} />
        ) : (
          <>
            <div id="balance-note" className="text-body-medium text-on-surface-variant flex flex-col gap-1">
              <p>{t('ledger.balanceNote')}</p>
              {account.opening_cents === null && <p>{t('ledger.balanceNoOpening')}</p>}
              <HelpLink href="/hilfe/finanzen-auswertung#bestand" label={t('ledger.balanceHelp')} className="-ms-3 self-start" />
            </div>
            <EntryList
              entries={list}
              balances={balances}
              balanceNoteId="balance-note"
              balanceHelp={<HelpLink href="/hilfe/finanzen-auswertung#bestand" label={t('ledger.balanceHelp')} iconOnly />}
              categories={catMap}
              costCenters={ccMap}
              onReverse={own ? setReversing : undefined}
              mayReverse={may.mayReverse}
              lockId={locked ? LOCK_NOTE_ID : undefined}
              waiting={waiting}
              closedBox={closedBox}
              fourEyes={me.data?.four_eyes === true}
              setup={may.setup}
            />
            {entries.hasNextPage && (
              <Button variant="outline" className="self-start" disabled={entries.isFetchingNextPage} onClick={() => void entries.fetchNextPage()}>
                {t('ledger.more')}
              </Button>
            )}
          </>
        )}
      </section>
      {may.cashBox && today && account.kind === 'CASH' && account.cash_mode !== null && active.length > 1 && (
        <LedgerCloseBox
          key={account.id}
          account={account}
          today={today}
          onDone={(m, target) => {
            // A request leaves the box open and its cash book where it is.
            if (target) choose(target, year);
            setToApprovals(target === null);
            setMessage(m);
            setFocusMessage(true);
          }}
        />
      )}
      {reversing && today && (
        <ReverseDialog
          entry={reversing}
          today={today}
          onClose={() => setReversing(null)}
          onDone={(result: ReverseResult) => {
            const original = reversing;
            setReversing(null);
            setFocusMessage(false);
            if (result.approval) {
              setToApprovals(true);
              setMessage(t('reverse.requested', { number: original.doc_no, notice: t(noticeKey(result.notified)) }));
            } else {
              setToApprovals(false);
              setMessage(t('reverse.done', { numbers: result.entries.map((r) => r.doc_no).join(', ') }));
            }
          }}
        />
      )}
    </>
  );
}
