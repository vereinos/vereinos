import { useQueryClient } from '@tanstack/react-query';
import { CircleCheck, CircleX, Printer, TriangleAlert } from 'lucide-react';
import { type ReactNode, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { cn } from '@vereinos/ui/lib/utils';
import { keys, useAccounts, useCategories, useClosing, useMe, useYears } from '@/api/hooks';
import { StatusBanners } from '@/components/banners';
import { CarryCorrections, carryCovered, type NotedCorrection } from '@/components/carry-correction';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Field } from '@/components/field';
import { FormDialog } from '@/components/form-dialog';
import { Message } from '@/components/message';
import { ClubName, PrintedAt } from '@/components/print-head';
import { HelpLink, PageHeader } from '@/components/page';
import { ChangeError, Empty, ErrorView, Loading } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import { noticeKey, useApprovalNotice } from '@/lib/approval-notice';
import type { ErrorNames } from '@/lib/errors';
import { formatDay, formatTime } from '@/lib/format';
import { DECIDE_HELP, knownSourceNames } from '@/lib/inbox';
import { formatCents, formatSigned } from '@/lib/money';
import { useOnline } from '@/lib/online';
import { useReturnFocus } from '@/lib/return-focus';
import { usePermissions } from '@/lib/rights';
import { amountKeyboard, parseOpening } from '@/lib/setup';
import { type Account, type CheckItem, CLOSING_LOCKS, type Reopening, type YearChecklist, type YearClosing } from '@/types';

export const HELP = '/hilfe/finanzen-abschluss';
/** The longest reason of a request to reopen (store.MaxReopenReason). */
export const MAX_REASON = 140;

/** Codes after which the checklist on the screen is no longer the server's: it loads again. */
const RELOAD = ['checklist_changed', 'checklist_failed', 'category_missing', 'year_closed', 'closing_changed', 'reopening_closed', 'expired', 'reopening_pending', 'audited', 'next_year_closed'];

/**
 * The year /closing shows: the asked one if it is a fiscal year, else the
 * oldest open one that is over before thisYear (the one to close next),
 * else the youngest open, else the youngest; null without years.
 */
export function closingYear(years: readonly { year: number; state: string }[], asked: number | null, thisYear: number): number | null {
  if (asked !== null && years.some((y) => y.year === asked)) return asked;
  const open = years.filter((y) => y.state === 'OPEN').map((y) => y.year);
  const over = open.filter((y) => thisYear > y);
  if (over.length > 0) return Math.min(...over);
  if (open.length > 0) return Math.max(...open);
  return years.length > 0 ? Math.max(...years.map((y) => y.year)) : null;
}

/** A reason as the server counts it: trimmed, in characters; the i18n key of what is wrong, or null. */
export function reasonError(reason: string): string | null {
  const n = [...reason.trim()].length;
  if (n === 0) return 'closing.reopen.reasonMissing';
  if (n > MAX_REASON) return 'closing.reopen.reasonLong';
  return null;
}

/** "K1 · Girokonto" of an account ID, the ID itself for one the list does not know. */
function useAccountName(accounts: readonly Account[]) {
  const { t } = useTranslation();
  return (id: string) => {
    const a = accounts.find((x) => x.id === id);
    return a ? t('ledger.accountChip', { code: a.code, name: a.name }) : id;
  };
}

/**
 * The closing of a fiscal year (/closing?year=…, finanzen.lesen, closed to
 * a sub cash box): for an open year the checklist with what to do, the
 * preview, the bank balances and, with finanzen.abschliessen, "Jahr
 * abschließen"; for a closed one the proof of every closing to print and
 * the requests to reopen it. Only the server decides; the page hides what
 * it would refuse. The message of the last step lives here, above the
 * parts a reload of the checklist draws anew.
 */
export function ClosingPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  const [params, setParams] = useSearchParams();
  const years = useYears();
  const list = useMemo(() => years.data ?? [], [years.data]);
  const asked = /^\d{4}$/.test(params.get('year') ?? '') ? Number(params.get('year')) : null;
  const year = closingYear(list, asked, new Date().getFullYear());
  // The same query as YearView's: a closed year heads its printout with the name of the club.
  const closed = useClosing(year).data?.state === 'CLOSED';
  const [message, setMessage] = useState<string | null>(null);
  // The cash boxes a closing just corrected: "Kasse bald zählen" stays with the message.
  const [toCount, setToCount] = useState<string[]>([]);
  // A closing that waits for approval: the message links to it.
  const [toApprovals, setToApprovals] = useState(false);
  const onMessage = (m: string | null, count: string[] = [], approval = false) => {
    setMessage(m);
    setToCount(count);
    setToApprovals(approval);
  };

  const header = <PageHeader title={year === null ? t('closing.title') : t('closing.titleYear', { year })} help={`${HELP}#abschluss`} />;
  if (years.isPending) {
    return (
      <>
        {header}
        <Loading />
      </>
    );
  }
  if (years.isError) {
    return (
      <>
        {header}
        <ErrorView error={years.error} retry={() => void years.refetch()} />
      </>
    );
  }
  if (year === null) {
    return (
      <>
        {header}
        <Empty title={t('ledger.emptyTitle')} text={t('ledger.emptyText')}>
          {may.setup ? (
            <Button asChild>
              <Link to="/setup">{t('ledger.setUp')}</Link>
            </Button>
          ) : (
            <p className="text-body-medium text-on-surface-variant">{t('ledger.setUpOther')}</p>
          )}
        </Empty>
      </>
    );
  }
  return (
    <>
      {closed && <ClubName />}
      {header}
      <StatusBanners />
      <div className="flex flex-col gap-1.5 print:hidden">
        <label htmlFor="closing-year" className="text-label-large">
          {t('closing.year')}
        </label>
        <Select
          id="closing-year"
          className="max-w-40"
          value={String(year)}
          onChange={(e) => {
            onMessage(null);
            setParams(new URLSearchParams({ year: e.target.value }), { replace: true });
          }}
        >
          {[...list].reverse().map((y) => (
            <option key={y.year} value={y.year}>
              {y.year}
            </option>
          ))}
        </Select>
      </div>
      <div className="print:hidden">
        <Message text={message} waiting={toApprovals}>
          {toApprovals && (
            <Button asChild variant="outline">
              <Link to="/approvals">{t('closing.close.toApprovals')}</Link>
            </Button>
          )}
        </Message>
        {toCount.length > 0 && <CountSoon accounts={toCount} year={year} />}
      </div>
      <YearView key={year} year={year} onMessage={onMessage} />
    </>
  );
}

/** What a part of the page says after a step: the text and the cash boxes to count soon. */
type OnMessage = (m: string | null, count?: string[], approval?: boolean) => void;

/** "Kasse bald zählen" after a closing with a carry correction (R4-z): a hint, no duty. */
function CountSoon({ accounts, year }: { accounts: string[]; year: number }) {
  const { t } = useTranslation();
  const list = useAccounts(null);
  const name = useAccountName(list.data?.accounts ?? []);
  return (
    <Alert role="status" className="mt-3">
      <AlertDescription className="flex flex-col items-start gap-2">
        <span className="text-title-small">{t('closing.carry.countTitle')}</span>
        <span>{t('closing.carry.countText', { next: year + 1 })}</span>
        {accounts.map((id) => (
          <ToLink key={id} to={`/count?account=${encodeURIComponent(id)}`}>
            {t('closing.carry.countLink', { account: name(id) })}
          </ToLink>
        ))}
      </AlertDescription>
    </Alert>
  );
}

function YearView({ year, onMessage }: { year: number; onMessage: OnMessage }) {
  const closing = useClosing(year);
  const accounts = useAccounts(null);
  if (closing.isPending || accounts.isPending) return <Loading />;
  if (closing.isError) return <ErrorView error={closing.error} retry={() => void closing.refetch()} />;
  if (accounts.isError) return <ErrorView error={accounts.error} retry={() => void accounts.refetch()} />;
  const c = closing.data;
  const list = accounts.data.accounts;
  if (c.state === 'CLOSED') return <ClosedYear c={c} accounts={list} onMessage={onMessage} />;
  return <OpenYear c={c} accounts={list} onMessage={onMessage} />;
}

/** A heading with a help link beside it. */
function Section({ id, title, help, className, children }: { id: string; title: string; help?: ReactNode; className?: string; children: ReactNode }) {
  return (
    <section aria-labelledby={id} className={cn('flex flex-col gap-3', className)}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id={id} className="text-title-large">
          {title}
        </h2>
        {help}
      </div>
      {children}
    </section>
  );
}

/** Loads the checklist, the years and what a closing changes again. */
function useRefresh() {
  const qc = useQueryClient();
  return () =>
    Promise.all([keys.closing, keys.years, keys.accounts, keys.overview, keys.entries, keys.drafts, keys.counts].map((k) => qc.invalidateQueries({ queryKey: k })));
}

function OpenYear({ c, accounts, onMessage }: { c: YearChecklist; accounts: Account[]; onMessage: OnMessage }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const online = useOnline();
  const refresh = useRefresh();
  const name = useAccountName(accounts);
  const closed = (id: string) => accounts.some((a) => a.id === id && a.kind === 'CASH' && !a.active);
  const focus = useReturnFocus();
  const closeButton = useRef<HTMLButtonElement>(null);
  const bank = c.bank ?? [];
  const [amounts, setAmounts] = useState<Record<string, string>>({});
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [noted, setNoted] = useState<Record<string, NotedCorrection>>({});
  const categories = useCategories();
  // With four eyes the button asks for the closing; the server decides (202 also when it was switched on since).
  const fourEyes = useMe().data?.four_eyes === true;
  const notice = useApprovalNotice();
  const sending = useRef(false);
  const carry = c.carry ?? [];
  // A noted correction of an account no longer in a correctable conflict is not sent.
  const corrections = carry.filter((k) => k.conflict && k.correctable && noted[k.account_id]).map((k) => ({ account_id: k.account_id, ...noted[k.account_id]! }));
  const covered = carryCovered(carry, noted);
  const conflicts = carry.filter((k) => k.conflict);
  const allCorrectable = conflicts.length > 0 && conflicts.every((k) => k.correctable);
  const carryOpen = allCorrectable && !covered;

  const parsed = bank.map((b) => {
    const text = amounts[b.account_id] ?? '';
    if (text.trim() === '') return { b, cents: null, error: null };
    const p = parseOpening(text, 'BANK');
    return 'error' in p ? { b, cents: null, error: p.error } : { b, cents: p.cents, error: null };
  });
  const allOk = c.checks.every((it) => it.ok || (it.key === 'carry_possible' && covered));
  const onlyCarry = c.checks.every((it) => it.ok || it.key === 'carry_possible');
  const missing = parsed.some((p) => p.cents === null && p.error === null);
  const invalid = parsed.some((p) => p.error !== null);
  const bankOff = parsed.some((p) => p.cents !== null && p.cents !== p.b.closing_cents);
  const why = !allOk ? (onlyCarry && carryOpen ? 'closing.close.whyCarry' : 'closing.close.whyChecks') : missing ? 'closing.close.whyBank' : invalid ? 'closing.close.whyBankInvalid' : !online ? 'closing.close.whyOffline' : null;
  const locks = new Intl.ListFormat(lang, { type: 'conjunction' }).format((c.locks ?? CLOSING_LOCKS).map((l) => t(`closing.lock.${l}`, { defaultValue: l })));
  const names: ErrorNames = { check: (k) => t(`closing.check.${k}.title`, { defaultValue: k, year: c.year, next: c.year + 1 }), account: name };

  const ask = () => {
    if (why || !closeButton.current) return;
    focus.remember(closeButton.current);
    setError(null);
    setAsking(true);
  };
  const cancel = () => {
    setAsking(false);
    focus.restore();
  };
  const close = async () => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    setError(null);
    try {
      const result = await api.closeYear(c.year, {
        confirm: true,
        checklist_sha256: c.checklist_sha256,
        bank: parsed.map((p) => ({ account_id: p.b.account_id, statement_cents: p.cents ?? 0 })),
        ...(corrections.length > 0 ? { corrections } : {}),
      });
      if ('approval' in result) {
        // Four eyes: nothing is closed yet; the year stays open until another person confirms.
        onMessage(t('closing.close.requested', { year: c.year, notice: t(noticeKey(result.notified)) }), [], true);
        setAsking(false);
        focus.restore();
        await refresh();
        return;
      }
      // The page above keeps the message while this part gives way to the closed year.
      onMessage(
        t(corrections.length > 0 ? 'closing.close.doneCarry' : 'closing.close.done', { year: c.year, next: c.year + 1 }),
        corrections.map((k) => k.account_id),
      );
      setAsking(false);
      await refresh();
    } catch (e) {
      setError(e);
      setAsking(false);
      focus.restore();
      if (e instanceof ApiError && RELOAD.includes(e.code ?? '')) await refresh();
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col gap-6">
      <p className="text-body-large">{t('closing.stateOpen', { year: c.year })}</p>
      {(c.closings ?? []).length > 0 && <p className="text-body-medium text-on-surface-variant">{t('closing.reopenedNote')}</p>}

      <Section
        id="closing-checks"
        title={t('closing.checks.title')}
        help={<HelpLink href={`${HELP}#pruefliste`} label={t('closing.checks.help')} />}
      >
        <p className="text-body-medium text-on-surface-variant">{t('closing.checks.text')}</p>
        <ul className="flex flex-col gap-3">
          {c.checks.map((it) => (
            <CheckCard key={it.key} item={it} year={c.year} name={name} correctable={allCorrectable} c={c} closed={closed} setup={may.setup} />
          ))}
        </ul>
      </Section>

      <CarryCorrections
        year={c.year}
        carry={carry}
        categories={categories.data}
        categoriesFailed={categories.isError}
        noted={noted}
        mayClose={may.close}
        name={name}
        onNote={(account, n) => {
          setError(null);
          setNoted((all) => {
            const { [account]: _, ...rest } = all;
            return n ? { ...rest, [account]: n } : rest;
          });
        }}
      />

      <Section id="closing-preview" title={t('closing.preview.title')}>
        <p className="text-body-medium">{t('closing.preview.locks', { year: c.year, locks })}</p>
        <p className="text-body-medium">{t(c.next_year_created ? 'closing.preview.nextCreated' : 'closing.preview.nextExists', { next: c.year + 1 })}</p>
        <p className="text-body-medium">{t('closing.preview.carry', { next: c.year + 1 })}</p>
        {(c.carry ?? []).length === 0 ? (
          <p className="text-body-medium text-on-surface-variant">{t('closing.preview.carryNone')}</p>
        ) : (
          <ul className="grid gap-3 md:grid-cols-2">
            {(c.carry ?? []).map((k) => (
              <li
                key={k.account_id}
                className={cn('bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4', k.conflict && 'border-s-error border-s-8')}
              >
                <h3 className="text-title-medium break-words">{name(k.account_id)}</h3>
                <dl className="text-body-medium flex flex-col gap-1">
                  <Row
                    label={t('closing.preview.current')}
                    value={
                      k.current_cents === null ? (
                        t('closing.preview.unset')
                      ) : (
                        <>
                          <span className="whitespace-nowrap">{formatSigned(k.current_cents, lang)}</span>{' '}
                          {t('closing.preview.sourceNote', { source: t(`closing.preview.source.${k.current_source}`, { defaultValue: k.current_source ?? '' }) })}
                        </>
                      )
                    }
                  />
                  <Row label={t('closing.preview.carried')} value={formatSigned(k.carried_cents, lang)} amount strong />
                  <Row label={t('closing.preview.conflict')} value={t(k.conflict ? 'closing.preview.conflictYes' : 'closing.preview.conflictNo')} />
                </dl>
              </li>
            ))}
          </ul>
        )}
      </Section>

      <Section
        id="closing-bank"
        title={t('closing.bank.title')}
        help={<HelpLink href={`${HELP}#bankbestand`} label={t('closing.bank.help')} />}
      >
        {bank.length === 0 ? (
          <p className="text-body-medium text-on-surface-variant">{t('closing.bank.none')}</p>
        ) : (
          <>
            <p className="text-body-medium text-on-surface-variant">{t('closing.bank.text', { year: c.year })}</p>
            <ul className="grid gap-3 md:grid-cols-2">
              {parsed.map((p) => {
                const off = p.cents !== null && p.cents !== p.b.closing_cents;
                const note = p.error
                  ? t(p.error)
                  : off
                    ? t('closing.bank.mismatch', { diff: formatSigned(p.cents! - p.b.closing_cents, lang) })
                    : undefined;
                return (
                  <li key={p.b.account_id} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
                    <h3 className="text-title-medium break-words">{name(p.b.account_id)}</h3>
                    <Field
                      label={t('closing.bank.statement', { year: c.year })}
                      suffix={t('closing.bank.statementOf', { account: name(p.b.account_id) })}
                      hint={t('closing.bank.book', { amount: formatSigned(p.b.closing_cents, lang) })}
                      error={note}
                    >
                      <Input
                        value={amounts[p.b.account_id] ?? ''}
                        {...amountKeyboard('BANK')}
                        autoComplete="off"
                        onChange={(e) => {
                          setAmounts((a) => ({ ...a, [p.b.account_id]: e.target.value }));
                          setError(null);
                        }}
                      />
                    </Field>
                    {p.cents !== null && !off && (
                      <p className="text-body-small text-on-surface-variant inline-flex items-center gap-1">
                        <CircleCheck aria-hidden="true" className="size-4" />
                        {t('closing.bank.match')}
                      </p>
                    )}
                  </li>
                );
              })}
            </ul>
          </>
        )}
      </Section>

      {may.close && (
        <div className="flex flex-col items-start gap-2">
          <ChangeError error={error} names={names} context="closeYear">
            {error instanceof ApiError && error.code === 'checklist_failed' && error.keys?.includes('inbox_clear') && (
              <> {t('closing.check.inbox_clear.closeFailed', { year: c.year })}</>
            )}
          </ChangeError>
          {why && (
            <p id="closing-why" className="text-body-medium text-on-surface-variant">
              {t(why)}
            </p>
          )}
          {!why && bankOff && (
            <p id="closing-off" className="text-body-medium text-error">
              {t('closing.close.bankOff')}
            </p>
          )}
          <Button
            ref={closeButton}
            disabled={why !== null || busy}
            aria-describedby={why ? 'closing-why' : bankOff ? 'closing-off' : undefined}
            onClick={ask}
          >
            {t('closing.close.button', { year: c.year })}
          </Button>
        </div>
      )}
      <ReopenHistory list={c.reopenings ?? []} />

      <ConfirmDialog
        open={asking}
        title={t('closing.close.confirmTitle', { year: c.year })}
        text={t('closing.close.confirmText', { year: c.year })}
        confirm={t(fourEyes ? 'closing.close.request' : 'closing.close.confirm', { year: c.year })}
        busy={busy}
        hold
        onCancel={cancel}
        onConfirm={() => void close()}
      >
        <ul className="text-body-medium mb-6 flex list-disc flex-col gap-2 ps-5">
          <li>{t('closing.close.locks', { year: c.year, locks })}</li>
          <li>{t('closing.close.carry', { next: c.year + 1 })}</li>
          {corrections.map((k) => {
            const diff = carry.find((x) => x.account_id === k.account_id)?.difference_cents ?? 0;
            return (
              <li key={k.account_id}>
                {t(diff > 0 ? 'closing.close.carryIn' : 'closing.close.carryOut', {
                  account: name(k.account_id),
                  amount: formatCents(Math.abs(diff), lang),
                  next: c.year + 1,
                })}
              </li>
            );
          })}
          <li>{t('closing.close.correct', { year: c.year })}</li>
          <li>{t('closing.close.reopen')}</li>
          {fourEyes && <li>{t('closing.close.fourEyes', { notice })}</li>}
        </ul>
      </ConfirmDialog>
    </div>
  );
}

/** A point of the checklist: title, state as symbol and word, and when not met the accounts and what to do (a closed cash box: activate, count, close). */
function CheckCard({
  item,
  year,
  name,
  correctable,
  c,
  closed,
  setup,
}: {
  item: CheckItem;
  year: number;
  name: (id: string) => string;
  correctable: boolean;
  c: YearChecklist;
  closed: (id: string) => boolean;
  setup: boolean;
}) {
  const { t, i18n } = useTranslation();
  const [seen] = useState(() => formatTime(new Date().toISOString(), i18n.language));
  const accounts = item.accounts ?? [];
  const disturbed = c.disturbed_sources ?? [];
  const values = { year, prev: year - 1, next: year + 1, day: formatDay(`${year + 1}-01-01`, i18n.language) };
  const helpLink = <HelpLink href={`${HELP}#pruefliste`} label={t('closing.checks.whatToDo')} className="-ms-3 self-start" />;
  let remedy: ReactNode = null;
  switch (item.key) {
    case 'previous_closed':
      remedy = <ToLink to={`/closing?year=${year - 1}`}>{t('closing.check.previous_closed.action', values)}</ToLink>;
      break;
    case 'restore_confirmed':
      remedy = <ToLink to="/">{t('closing.check.restore_confirmed.action')}</ToLink>;
      break;
    case 'cash_counted': {
      // A closed box cannot be counted: it names the way back instead (F3a-v).
      const shut = accounts.filter((id) => closed(id));
      remedy = (
        <>
          {accounts
            .filter((id) => !closed(id))
            .map((id) => (
              <ToLink key={id} to={`/count?account=${encodeURIComponent(id)}`}>
                {t('closing.check.cash_counted.action', { account: name(id) })}
              </ToLink>
            ))}
          {shut.length > 0 && (
            <div data-closed-boxes="" className="flex flex-col items-start gap-1">
              {shut.map((id) => (
                <p key={id} className="text-body-medium break-words">
                  {t('closing.check.cash_counted.closed', { account: name(id), year })}
                </p>
              ))}
              {setup ? (
                <ToLink to="/accounts">{t('closing.check.cash_counted.toAccounts')}</ToLink>
              ) : (
                <p className="text-body-medium text-on-surface-variant">
                  {t('closing.check.cash_counted.closedWho')} {t('ledger.reverseClosedAsk')}
                </p>
              )}
            </div>
          )}
        </>
      );
      break;
    }
    case 'no_drafts':
      remedy =
        accounts.length > 0 ? (
          accounts.map((id) => (
            <ToLink key={id} to={`/?account=${encodeURIComponent(id)}&year=${year}`}>
              {t('closing.check.no_drafts.action', { account: name(id) })}
            </ToLink>
          ))
        ) : (
          <ToLink to="/">{t('closing.check.no_drafts.actionAll')}</ToLink>
        );
      break;
    case 'inbox_clear': {
      const open = c.inbox?.new ?? [];
      const conflicts = c.inbox?.conflicts ?? [];
      remedy = (
        <>
          {open.length > 0 && (
            <ToLink to={inboxLink(year, false)} wrap>
              {t('closing.check.inbox_clear.actionNew', { year, count: open.length })}
            </ToLink>
          )}
          {conflicts.length > 0 && (
            <ToLink to={inboxLink(year, true)} wrap>{t('closing.check.inbox_clear.actionConflicts', { year, count: conflicts.length })}</ToLink>
          )}
          <HelpLink href={`${DECIDE_HELP}#jahresabschluss`} label={t('closing.check.inbox_clear.help')} className="-ms-3 self-start" />
        </>
      );
      break;
    }
    case 'chain_complete':
    case 'counts_intact':
    case 'carry_possible':
      remedy = helpLink;
      break;
  }
  return (
    <li
      data-check={item.key}
      className={cn('bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border border-s-8 p-4', item.ok ? 'border-s-primary' : 'border-s-error')}
    >
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
        <h3 className="text-title-medium break-words">{t(`closing.check.${item.key}.title`, { ...values, defaultValue: item.key })}</h3>
        <span className={cn('text-label-large inline-flex items-center gap-2', !item.ok && 'text-error')}>
          {item.ok ? <CircleCheck aria-hidden="true" className="size-5" /> : <CircleX aria-hidden="true" className="size-5" />}
          {t(item.ok ? 'closing.checks.ok' : 'closing.checks.failed')}
        </span>
      </div>
      {item.key === 'inbox_clear' && disturbed.length > 0 && (
        <div data-inbox-disturbed="" className="flex flex-col items-start gap-2">
          <p className="text-body-medium inline-flex gap-2">
            <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
            <span className="min-w-0 break-words">
              {t('closing.check.inbox_clear.disturbed', { year, count: disturbed.length, sources: knownSourceNames(disturbed, i18n.language, t) })}
            </span>
          </p>
          <ToLink to="/inbox">{t('closing.check.inbox_clear.action')}</ToLink>
        </div>
      )}
      {!item.ok && (
        <>
          <p className="text-body-medium">{t(`closing.check.${item.key}.fail`, { ...values, count: item.key === 'inbox_clear' ? (item.ids ?? []).length : undefined, defaultValue: '' })}</p>
          {accounts.length > 0 && (
            <ul aria-label={t('closing.checks.accounts')} className="text-body-medium flex list-disc flex-col gap-1 ps-5">
              {accounts.map((id) => (
                <li key={id} className="break-words">
                  {name(id)}
                </li>
              ))}
            </ul>
          )}
          {item.key === 'inbox_clear' && <p className="text-body-medium text-on-surface-variant">{t('closing.check.inbox_clear.hint')}</p>}
          {item.key === 'carry_possible' && (
            <p className="text-body-medium text-on-surface-variant">{t(correctable ? 'closing.check.carry_possible.hintCorrectable' : 'closing.check.carry_possible.hint', values)}</p>
          )}
          {(item.key === 'chain_complete' || item.key === 'counts_intact') && (
            <>
              <p className="text-body-medium">{t('closing.checks.support')}</p>
              <p data-report="" className="bg-surface-container border-outline-variant text-body-medium rounded-small border p-3 break-words select-all">
                {t('closing.checks.report', { year, check: t(`closing.check.${item.key}.title`, values), at: seen })}
              </p>
            </>
          )}
          {remedy && <div className="flex flex-col items-start gap-1">{remedy}</div>}
        </>
      )}
    </li>
  );
}

/** The list of the ledger inbox with the open proposals of year, or with its open conflicts in any state. */
export function inboxLink(year: number, conflicts: boolean): string {
  return conflicts ? `/inbox?state=all&year=${year}&conflict=true` : `/inbox?year=${year}`;
}

/** With wrap a long label breaks into lines instead of running out of a narrow card. */
function ToLink({ to, wrap, children }: { to: string; wrap?: boolean; children: ReactNode }) {
  return (
    <Button asChild variant="outline" className={cn(wrap && 'max-w-full py-2 text-start whitespace-normal')}>
      <Link to={to}>{children}</Link>
    </Button>
  );
}

/** A label and its value, the value at the end; only an amount never breaks. */
function Row({ label, value, strong, mono, amount }: { label: string; value: ReactNode; strong?: boolean; mono?: boolean; amount?: boolean }) {
  return (
    <div className={cn('flex flex-wrap justify-between gap-x-3', strong && 'text-title-small')}>
      <dt className={strong ? undefined : 'text-on-surface-variant'}>{label}</dt>
      <dd className={cn('ms-auto min-w-0 text-end tabular-nums', mono ? 'font-mono break-all' : amount ? 'whitespace-nowrap' : 'break-words')}>{value}</dd>
    </div>
  );
}

function ClosedYear({ c, accounts, onMessage }: { c: YearChecklist; accounts: Account[]; onMessage: OnMessage }) {
  const { t } = useTranslation();
  const closings = c.closings ?? [];
  return (
    <div className="flex flex-col gap-6">
      <p className="text-body-large">{t('closing.stateClosed', { year: c.year })}</p>
      <PrintedAt />
      <Section
        id="closing-proof"
        title={t('closing.proof.title', { year: c.year })}
        help={<HelpLink href={`${HELP}#nachweis`} label={t('closing.proof.help')} />}
        className="closing-proof"
      >
        <div data-print-closing="" className="flex flex-col gap-3">
          {closings.map((cl, i) => (
            <ProofCard key={cl.id} closing={cl} n={i + 1} last={i === closings.length - 1} several={closings.length > 1} accounts={accounts} />
          ))}
          <p className="text-body-medium text-on-surface-variant">{t('closing.proof.explain')}</p>
          <SignLine />
        </div>
        <div className="flex flex-col items-stretch gap-2 medium:flex-row medium:items-center print:hidden">
          <Button onClick={() => window.print()}>
            <Printer aria-hidden="true" />
            {t('closing.proof.print')}
          </Button>
          <Button asChild variant="outline">
            <Link to={`/overview?year=${c.year}`}>{t('closing.proof.report')}</Link>
          </Button>
        </div>
      </Section>
      <AuditLink year={c.year} audited={c.reopen_blocked === 'audited'} />
      <Reopen c={c} onMessage={onMessage} />
    </div>
  );
}

/** The way to the audit of a closed year, with finanzen.pruefen only; an audited year asks for no note. */
function AuditLink({ year, audited }: { year: number; audited: boolean }) {
  const { t } = useTranslation();
  const may = usePermissions();
  if (!may.audit) return null;
  return (
    <Section id="closing-audit" title={t('closing.audit.title')} className="print:hidden">
      <p className="text-body-medium text-on-surface-variant">{t(audited ? 'closing.audit.textAudited' : 'closing.audit.text', { year })}</p>
      <div className="flex flex-col medium:items-start">
        <ToLink to={`/audit?year=${year}`}>{t('closing.audit.link')}</ToLink>
      </div>
    </Section>
  );
}

/** Room to sign the printout by hand, like .sign of the server printouts; no role, the club names it. */
function SignLine() {
  const { t } = useTranslation();
  return (
    <div data-print-sign="" className="mt-12 hidden gap-8 print:flex">
      {[t('closing.proof.signPlace'), t('closing.proof.sign')].map((label) => (
        <p key={label} className="text-body-medium min-w-0 flex-1 border-t border-current pt-1 break-words">
          {label}
        </p>
      ))}
    </div>
  );
}

function ProofCard({ closing: cl, n, last, several, accounts }: { closing: YearClosing; n: number; last: boolean; several: boolean; accounts: Account[] }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const name = useAccountName(accounts);
  const at = formatTime(cl.closed_at, lang);
  return (
    <article className="bg-surface-container-low border-outline-variant flex flex-col gap-3 rounded-medium border p-4">
      <h3 className="text-title-medium">{several ? t('closing.proof.nth', { n, at }) : t('closing.proof.one', { at })}</h3>
      {several && <p className="text-body-medium text-on-surface-variant">{t(last ? 'closing.proof.valid' : 'closing.proof.replaced')}</p>}
      <dl className="text-body-medium flex flex-col gap-1">
        <Row label={t('closing.proof.closedAt')} value={at} />
        <Row label={t('closing.proof.chainHead')} value={cl.chain_head} mono />
        <Row label={t('closing.proof.entries')} value={cl.entry_count.toLocaleString(lang)} />
        <Row label={t('closing.proof.counts')} value={cl.count_count.toLocaleString(lang)} />
        <Row label={t('closing.proof.countsHash')} value={cl.counts_sha256} mono />
      </dl>
      <h4 className="text-title-small">{t('closing.proof.balances', { year: cl.year })}</h4>
      <ul className="flex flex-col gap-2">
        {(cl.balances ?? []).map((b) => (
          <li key={b.account_id} className="border-outline-variant flex flex-col gap-1 border-t pt-2">
            <span className="text-body-large break-words">{name(b.account_id)}</span>
            <dl className="text-body-medium flex flex-col gap-1">
              <Row label={t('closing.proof.closing')} value={formatSigned(b.closing_cents, lang)} amount />
              {b.statement_cents !== undefined && b.statement_cents !== null && (
                <Row label={t('closing.proof.statement')} value={formatSigned(b.statement_cents, lang)} amount />
              )}
            </dl>
          </li>
        ))}
      </ul>
    </article>
  );
}

/** A call of the server whose answer the page does not need. */
type Call = { (): Promise<unknown> };

type Decision = { kind: 'withdraw' | 'confirm' | 'decline'; reopening: Reopening };

/** The requests to reopen a closed year: asking, the open one with what one may do, why none can be made, the earlier ones. */
function Reopen({ c, onMessage }: { c: YearChecklist; onMessage: OnMessage }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const refresh = useRefresh();
  const focus = useReturnFocus();
  const heading = useRef<HTMLHeadingElement>(null);
  const reasonInput = useRef<HTMLInputElement>(null);
  const list = c.reopenings ?? [];
  const pending = list.find((r) => r.state === 'PENDING') ?? null;
  const earlier = list.filter((r) => r !== pending);
  const lastClosing = (c.closings ?? []).at(-1) ?? null;
  const [asking, setAsking] = useState(false);
  const [reason, setReason] = useState('');
  const [reasonErr, setReasonErr] = useState<string | null>(null);
  // Counts the rejected attempts: each one moves the focus back to the
  // reason, after the dialog button has taken it with the click.
  const [rejected, setRejected] = useState(0);
  useEffect(() => {
    if (rejected > 0) reasonInput.current?.focus();
  }, [rejected]);
  const [decision, setDecision] = useState<Decision | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [pageError, setPageError] = useState<unknown>(null);
  const sending = useRef(false);
  const values = { year: c.year, next: c.year + 1 };

  // Once confirmed, the year is open and this part is gone: the page heading.
  const fallback = () => {
    const page: HTMLElement | null = document.querySelector('#main h1');
    return heading.current ?? page;
  };

  const run = async (call: Call, done: string, close: () => void) => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    setError(null);
    setPageError(null);
    try {
      await call();
      onMessage(done);
      close();
      // Only once the page is drawn anew does it show whether the button is
      // still there: withdrawn, declined or confirmed, it is gone.
      await refresh();
      focus.restore(fallback);
    } catch (e) {
      if (e instanceof ApiError && RELOAD.includes(e.code ?? '')) {
        // What the dialog showed is gone: it closes, the page says why and loads anew.
        close();
        setPageError(e);
        await refresh();
        focus.restore(fallback);
      } else setError(e);
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };

  const openAsk = (from: HTMLElement) => {
    focus.remember(from);
    onMessage(null);
    setReason('');
    setReasonErr(null);
    setError(null);
    setAsking(true);
  };
  const submitAsk = () => {
    const err = reasonError(reason);
    setReasonErr(err);
    if (err) {
      setRejected((n) => n + 1);
      return;
    }
    if (!lastClosing) return;
    void run(
      () => api.requestReopen(c.year, reason.trim(), lastClosing.id),
      t('closing.reopen.requested', { year: c.year }),
      () => setAsking(false),
    );
  };
  const decide = (kind: Decision['kind'], r: Reopening, from: HTMLElement) => {
    focus.remember(from);
    onMessage(null);
    setError(null);
    setDecision({ kind, reopening: r });
  };
  const sendDecision = () => {
    if (!decision) return;
    const r = decision.reopening;
    const call = decision.kind === 'confirm' ? () => api.confirmReopen(r.id) : () => api.cancelReopen(r.id);
    void run(call, t(`closing.reopen.${decision.kind}Done`, values), () => setDecision(null));
  };
  const cancelDialog = () => {
    setAsking(false);
    setDecision(null);
    setError(null);
    focus.restore(() => heading.current);
  };

  const blocked = c.reopen_blocked;
  const n = [...reason.trim()].length;
  return (
    <section aria-labelledby="closing-reopen" className="flex flex-col gap-3 print:hidden">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="closing-reopen" ref={heading} tabIndex={-1} className="text-title-large outline-none">
          {t('closing.reopen.title')}
        </h2>
        <HelpLink href={`${HELP}#wiederoeffnen`} label={t('closing.reopen.help')} />
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('closing.reopen.text')}</p>
      <ChangeError error={pageError} context="reopen" />
      {blocked && (
        <Alert role="status">
          <AlertDescription className="flex flex-col items-start gap-2">
            <span>{t(`closing.reopen.blocked.${blocked}`, { ...values, defaultValue: t('error.conflict') })}</span>
            {blocked === 'next_year_closed' && <ToLink to={`/closing?year=${c.year + 1}`}>{t('closing.reopen.toNext', values)}</ToLink>}
          </AlertDescription>
        </Alert>
      )}
      {pending && (
        <article aria-labelledby="closing-pending" className="bg-surface-container-low border-outline-variant flex flex-col gap-3 rounded-medium border p-4">
          <h3 id="closing-pending" className="text-title-medium">
            {t('closing.reopen.pendingTitle')}
          </h3>
          <ReopenFacts r={pending} lang={lang} />
          {pending.mine ? (
            <>
              <p className="text-body-medium text-on-surface-variant">{t('closing.reopen.mine')}</p>
              <Button variant="outline" className="self-start" onClick={(e) => decide('withdraw', pending, e.currentTarget)}>
                {t('closing.reopen.withdraw')}
              </Button>
            </>
          ) : may.close || may.confirm ? (
            <div className="flex flex-wrap gap-2">
              <Button onClick={(e) => decide('confirm', pending, e.currentTarget)}>{t('closing.reopen.confirm')}</Button>
              <Button variant="outline" onClick={(e) => decide('decline', pending, e.currentTarget)}>
                {t('closing.reopen.decline')}
              </Button>
            </div>
          ) : (
            <p className="text-body-medium text-on-surface-variant">{t('closing.reopen.othersDecide')}</p>
          )}
        </article>
      )}
      {blocked === null && may.close && lastClosing && (
        <Button variant="outline" className="self-start" onClick={(e) => openAsk(e.currentTarget)}>
          {t('closing.reopen.request')}
        </Button>
      )}
      {earlier.length > 0 && (
        <>
          <h3 className="text-title-medium">{t('closing.reopen.history')}</h3>
          <ul className="flex flex-col gap-2">
            {earlier.map((r) => (
              <li key={r.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-1 rounded-medium border p-3">
                <ReopenFacts r={r} lang={lang} />
              </li>
            ))}
          </ul>
        </>
      )}

      <FormDialog
        open={asking}
        title={t('closing.reopen.askTitle', values)}
        submit={t('closing.reopen.submit')}
        busy={busy}
        error={error}
        errorContext="reopen"
        hold
        onSubmit={submitAsk}
        onClose={cancelDialog}
      >
        <p className="text-body-medium text-on-surface-variant">{t('closing.reopen.askText', values)}</p>
        <Field label={t('closing.reopen.reason')} hint={t('closing.reopen.reasonHint')} error={reasonErr ? t(reasonErr, { max: MAX_REASON }) : undefined}>
          <Input
            ref={reasonInput}
            autoComplete="off"
            enterKeyHint="done"
            value={reason}
            onChange={(e) => {
              setReason(e.target.value);
              setReasonErr(null);
            }}
          />
        </Field>
        <p aria-live="polite" className={cn('text-body-small text-end tabular-nums', n > MAX_REASON ? 'text-error' : 'text-on-surface-variant')}>
          {t('closing.reopen.counter', { n, max: MAX_REASON })}
        </p>
      </FormDialog>
      <ConfirmDialog
        open={decision !== null}
        title={decision ? t(`closing.reopen.${decision.kind}Title`, values) : ''}
        text={decision ? t(`closing.reopen.${decision.kind}Text`, values) : ''}
        confirm={decision ? t(`closing.reopen.${decision.kind}Button`, values) : ''}
        tone={decision?.kind === 'confirm' ? 'destructive' : 'default'}
        busy={busy}
        hold
        onCancel={cancelDialog}
        onConfirm={sendDecision}
      >
        {decision?.kind === 'confirm' && (
          <ul className="text-body-medium mb-6 flex list-disc flex-col gap-2 ps-5">
            <li>{t('closing.reopen.confirmOpen', values)}</li>
            <li>{t('closing.reopen.confirmProof', values)}</li>
            <li>{t('closing.reopen.confirmCarry', values)}</li>
            <li>{t('closing.reopen.confirmAudit', values)}</li>
          </ul>
        )}
        {error !== null && decision !== null && (
          <div className="mb-4">
            <ChangeError error={error} context="reopen" />
          </div>
        )}
      </ConfirmDialog>
    </section>
  );
}

/** The reasons of the earlier requests of an open year, read only. */
function ReopenHistory({ list }: { list: Reopening[] }) {
  const { t, i18n } = useTranslation();
  if (list.length === 0) return null;
  return (
    <section aria-labelledby="closing-history" className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="closing-history" className="text-title-large">
          {t('closing.reopen.history')}
        </h2>
        <HelpLink href={`${HELP}#wiederoeffnen`} label={t('closing.reopen.help')} />
      </div>
      <ul className="flex flex-col gap-2">
        {list.map((r) => (
          <li key={r.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-1 rounded-medium border p-3">
            <ReopenFacts r={r} lang={i18n.language} />
          </li>
        ))}
      </ul>
    </section>
  );
}

/** State, reason and times of a request. */
function ReopenFacts({ r, lang }: { r: Reopening; lang: string }) {
  const { t } = useTranslation();
  return (
    <dl className="text-body-medium flex flex-col gap-1">
      <div className="flex flex-wrap justify-between gap-x-3">
        <dt className="text-on-surface-variant">{t('closing.reopen.state')}</dt>
        <dd className="ms-auto text-end">{t(`closing.reopen.stateName.${r.state}`, { defaultValue: r.state })}</dd>
      </div>
      <div className="flex flex-col gap-0.5">
        <dt className="text-on-surface-variant">{t('closing.reopen.reason')}</dt>
        <dd className="break-words">{r.reason}</dd>
      </div>
      <Row label={t('closing.reopen.requestedAt')} value={formatTime(r.requested_at, lang)} />
      {r.state === 'PENDING' ? (
        <Row label={t('closing.reopen.expiresAt')} value={formatTime(r.expires_at, lang)} />
      ) : (
        r.decided_at && <Row label={t('closing.reopen.decidedAt')} value={formatTime(r.decided_at, lang)} />
      )}
    </dl>
  );
}
