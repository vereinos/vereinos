import { useQuery, useQueryClient } from '@tanstack/react-query';
import { BookmarkCheck, CircleAlert, CircleCheck, Clock, Info, LoaderCircle, TriangleAlert } from 'lucide-react';
import { type ReactNode, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { keys } from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Message } from '@/components/message';
import { HelpLink } from '@/components/page';
import { api, ApiError } from '@/lib/api';
import { errorKey } from '@/lib/errors';
import { formatDay, formatDayOf, formatTime } from '@/lib/format';
import { sourceName } from '@/lib/inbox';
import { formatCents } from '@/lib/money';
import { usePermissions } from '@/lib/rights';
import {
  type AuditReconciliation,
  type InboxState,
  RECONCILE_CASH_GROUPS,
  type ReconcileGroups,
  type ReconcileSource,
  type ReconcileVerdict,
  type RecordedReconciliation,
} from '@/types';

/** The help page of the reconciliation (docs/hilfe/<lang>/finanzen-abstimmung.md). */
export const RECONCILE_HELP = '/hilfe/finanzen-abstimmung';
/** The help page of recording its state (docs/hilfe/<lang>/finanzen-abstimmung-festhalten.md). */
export const RECORD_HELP = '/hilfe/finanzen-abstimmung-festhalten';

/** The query key of the recorded state of a year (F8-iv-b). */
export const recordedKey = (year: number) => ['reconciliation-recorded', year] as const;

/**
 * Why the state cannot be recorded (F8-iv-b), as the audit page knows it:
 * the year is open, a draft froze it, the year is audited, or the session
 * kept the books of the year; null when it can.
 */
export type RecordLock = 'open' | 'draft' | 'audited' | 'conflict' | null;

/** Codes of recording with a text of their own (reconciliation.record.error.<code>). */
export const RECORD_ERRORS = ['reconciliation_expired', 'draft_open', 'audited', 'year_open', 'auditor_is_bookkeeper', 'restore_unconfirmed'] as const;
/** Codes after which the audit page is no longer the server's: it loads again. */
const RECORD_RELOAD = ['draft_open', 'audited', 'year_open', 'auditor_is_bookkeeper'];

/** What a recorded state says of itself: until when it can be replaced, or why it no longer counts. */
export function recordedState(rec: Pick<RecordedReconciliation, 'closing_id'>, lock: RecordLock, closingId: string | null): 'open' | 'draft' | 'audited' | 'oldClosing' {
  if (closingId !== null && rec.closing_id !== closingId) return 'oldClosing';
  if (lock === 'draft' || lock === 'audited') return lock;
  return 'open';
}
/** The most items of a list (store.MaxAuditList). */
const MAX_LIST = 1000;

/** The query key: its own, so a reload of the audit page does not ask every source again. */
export const reconciliationKey = (year: number) => ['reconciliation', year] as const;

/**
 * How long the result of a year stays: coming back within it (a link into
 * the ledger inbox and back, another year and back) shows it with its time
 * and asks nobody; "Erneut abgleichen" asks on purpose.
 */
export const RECONCILE_KEEP_MS = 60_000;
/** The longest Retry-After the section waits for on its own. */
const MAX_WAIT_S = 30;

/** The seconds of a 429 the section waits out once on its own; null for any other error. */
function waitFor(error: unknown): number | null {
  return error instanceof ApiError && error.status === 429 && error.retryAfter !== undefined && error.retryAfter <= MAX_WAIT_S ? error.retryAfter : null;
}

/** The groups a source shows: those with entries, and the two deviations always, so that a 0 says "nothing missing". */
export function shownGroups(g: ReconcileGroups): (keyof ReconcileGroups)[] {
  const cash = RECONCILE_CASH_GROUPS.filter((k) => g[k].count > 0 || k === 'gone');
  return [...cash, ...(g.not_fetched.count > 0 ? (['not_fetched'] as const) : []), 'missing_in_cash'];
}

/**
 * What stands out at a source, the same rule as the verdict: clean (the
 * only one with a sign of success) when it answered completely and nothing
 * is open, not fetched, gone or missing.
 */
export type SourceFinding = 'clean' | 'deviation' | 'pending' | 'incomplete';

export function sourceFinding(s: Pick<ReconcileSource, 'state' | 'groups'>): SourceFinding {
  const g = s.groups;
  if (s.state !== 'complete' || g === null) return 'incomplete';
  if (g.gone.count > 0 || g.missing_in_cash.count > 0) return 'deviation';
  if (g.open.count > 0 || g.not_fetched.count > 0) return 'pending';
  return 'clean';
}

/**
 * Why sources keep the verdict from ok: some did not answer (failed), some
 * are disconnected in the ledger inbox and were not asked. The verdict
 * itself comes from the server; this only picks the words.
 */
export function notChecked(sources: Pick<ReconcileSource, 'state' | 'groups'>[]): { failed: boolean; disconnected: boolean } {
  return {
    failed: sources.some((s) => s.state !== 'disconnected' && sourceFinding(s) === 'incomplete'),
    disconnected: sources.some((s) => s.state === 'disconnected'),
  };
}

/** The list of the ledger inbox a group links to: the state filter, or null for the list of open ones; groups without a list are absent. */
const GROUP_LIST: Partial<Record<keyof ReconcileGroups, InboxState | null>> = {
  booked: 'BOOKED',
  matched: 'MATCHED',
  ignored_cutoff: 'IGNORED',
  ignored: 'IGNORED',
  open: null,
  superseded: 'SUPERSEDED',
};

/** The address of the proposals of module in year in state (null: the open ones). */
export function inboxListHref(module: string, year: number, state: InboxState | null): string {
  return `/inbox?source=${encodeURIComponent(module)}&year=${year}${state ? `&state=${state}` : ''}`;
}

const LINK = 'text-primary inline-flex min-h-12 items-center underline underline-offset-4';

/**
 * The reconciliation of the year with the sources of the ledger inbox
 * (F8-iv, #abstimmung of the audit page): asked on its own after the page,
 * live, up to 20 s; only with finanzen.lesen beside finanzen.pruefen. It
 * says "passen zusammen" only when every source answered completely and
 * nothing is open, not fetched, gone or missing.
 */
export function AuditReconciliationSection({ year, lock = null, closingId = null }: { year: number; lock?: RecordLock; closingId?: string | null }) {
  const { t } = useTranslation();
  const may = usePermissions();
  return (
    <section id="abstimmung" aria-labelledby="audit-reconciliation" data-reconciliation="" className="flex scroll-mt-20 flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-x-2">
        <h2 id="audit-reconciliation" className="text-title-large">
          {t('reconciliation.title')}
        </h2>
        <HelpLink href={`${RECONCILE_HELP}#abstimmung`} label={t('reconciliation.help')} className="-ms-3" />
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('reconciliation.intro', { year })}</p>
      {may.read ? <Body year={year} lock={lock} closingId={closingId} /> : <NeedRead />}
    </section>
  );
}

function NeedRead() {
  const { t } = useTranslation();
  return (
    <p data-reconcile-need-read="" className="text-body-medium inline-flex items-start gap-2">
      <Info aria-hidden="true" className="text-on-surface-variant mt-0.5 size-5 shrink-0" />
      <span className="min-w-0 break-words">{t('reconciliation.needRead')}</span>
    </p>
  );
}

function Body({ year, lock, closingId }: { year: number; lock: RecordLock; closingId: string | null }) {
  const { t, i18n } = useTranslation();
  const q = useQuery({
    queryKey: reconciliationKey(year),
    queryFn: () => api.auditReconciliation(year),
    gcTime: RECONCILE_KEEP_MS,
    staleTime: RECONCILE_KEEP_MS,
    // The rest after a reconciliation: once after Retry-After, as "gleich geht es weiter".
    retry: (failures, error) => failures === 0 && waitFor(error) !== null,
    retryDelay: (_, error) => (waitFor(error) ?? 0) * 1000,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
  const waiting = q.isFetching && q.failureCount > 0;
  const again = (
    <Button type="button" variant="ghost" className="-ms-3 self-start px-3" disabled={q.isFetching} onClick={() => void q.refetch()}>
      {t('reconciliation.again')}
    </Button>
  );
  const forbidden = q.isError && q.error instanceof ApiError && q.error.status === 403;
  const busy = q.isError && q.error instanceof ApiError && q.error.code === 'reconciliation_busy';
  if (forbidden && !q.isFetching) return <NeedRead />;
  const r = !q.isFetching && !q.isError ? q.data : undefined;
  return (
    <>
      {/* Always there, so that a screen reader hears the loading and then the result. */}
      <div role="status" aria-live="polite" data-reconcile-status="" className="flex flex-col gap-2">
        {q.isFetching ? (
          <p className="text-body-medium inline-flex items-start gap-2">
            <LoaderCircle aria-hidden="true" className="text-primary mt-0.5 size-5 shrink-0 animate-spin motion-reduce:animate-none" />
            <span className="min-w-0 break-words">{t(waiting ? 'reconciliation.waiting' : 'reconciliation.loading')}</span>
          </p>
        ) : (
          r && <Verdict r={r} />
        )}
      </div>
      <div aria-busy={q.isFetching} data-reconcile-result="" className="flex flex-col gap-3">
        {!q.isFetching && q.isError && (
          <div className="flex flex-col gap-1">
            {/* A rest is no failure: neutral, and said politely. */}
            <p role={busy ? 'status' : 'alert'} data-reconcile-error={busy ? 'busy' : 'failed'} className="text-body-medium inline-flex items-start gap-2">
              {busy ? (
                <Clock aria-hidden="true" className="text-on-surface-variant mt-0.5 size-5 shrink-0" />
              ) : (
                <CircleAlert aria-hidden="true" className="text-error mt-0.5 size-5 shrink-0" />
              )}
              <span className="min-w-0 break-words">{t(busy ? 'reconciliation.busy' : 'reconciliation.failed')}</span>
            </p>
            {again}
          </div>
        )}
        {r && (
          <>
            <div data-reconcile-note="" className="text-body-medium border-outline-variant rounded-medium flex items-start gap-2 border p-3">
              <Info aria-hidden="true" className="text-on-surface-variant mt-0.5 size-5 shrink-0" />
              <div className="flex min-w-0 flex-col gap-1 break-words">
                <p className="font-medium">{t('reconciliation.checkedAt', { time: formatTime(r.checked_at, i18n.language) })}</p>
                <p>{t('reconciliation.kept')}</p>
              </div>
            </div>
            {r.sources.length > 0 && (
              <ul className="gap-3 md:columns-2">
                {r.sources.map((s) => (
                  <SourceCard key={s.module} s={s} year={r.year} />
                ))}
              </ul>
            )}
            {again}
          </>
        )}
      </div>
      <RecordPart year={year} r={r} refreshing={q.isFetching} lock={lock} closingId={closingId} onAgain={() => void q.refetch()} />
    </>
  );
}

/**
 * Recording the result for the report of the audit (F8-iv-b). The words:
 * "Ergebnis" is what the page shows, "festgehaltener Stand" what the
 * report says. Shows the recorded state and until when it can be
 * replaced, and "Ergebnis festhalten" with a question; when the result on
 * the page is the recorded one, one sentence says so instead; when it is
 * newer, the button replaces the recorded state; when it cannot be
 * recorded, a sentence says why. The server takes the numbers it holds
 * for this account; the page sends only the time of the result it shows.
 */
function RecordPart({
  year,
  r,
  refreshing,
  lock,
  closingId,
  onAgain,
}: {
  year: number;
  r: AuditReconciliation | undefined;
  refreshing: boolean;
  lock: RecordLock;
  closingId: string | null;
  onAgain: () => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const qc = useQueryClient();
  const recorded = useQuery({ queryKey: recordedKey(year), queryFn: () => api.recordedReconciliation(year), refetchOnWindowFocus: false });
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<{ code: string; key: string } | null>(null);
  // Recorded here and now: the button is gone, the sentence takes the focus.
  const [recordedHere, setRecordedHere] = useState(false);
  const sending = useRef(false);
  const button = useRef<HTMLButtonElement>(null);
  const rec = recorded.data?.recorded ?? null;
  const state = rec ? recordedState(rec, lock, closingId) : null;
  // The result on the page is the one recorded: nothing to do but replace it later.
  const current = lock === null && state === 'open' && !!r && rec?.checked_at === r.checked_at;
  // A newer result than the recorded one, which still counts.
  const newer = lock === null && state === 'open' && !!r && !current;
  const record = async () => {
    if (!r || sending.current) return;
    sending.current = true;
    setBusy(true);
    setError(null);
    try {
      const answer = await api.recordReconciliation(year, r.checked_at);
      qc.setQueryData(recordedKey(year), answer);
      setRecordedHere(true);
    } catch (e) {
      const code = e instanceof ApiError ? (e.code ?? '') : '';
      const own = (RECORD_ERRORS as readonly string[]).includes(code);
      setError({ code: own ? code : 'failed', key: own ? `reconciliation.record.error.${code}` : errorKey(e) });
      if (RECORD_RELOAD.includes(code)) {
        void qc.invalidateQueries({ queryKey: keys.auditOf(year) });
        void qc.invalidateQueries({ queryKey: recordedKey(year) });
      }
    } finally {
      sending.current = false;
      setBusy(false);
      setAsking(false);
    }
  };
  // Two results of the same minute are told apart by their seconds.
  const sameMinute = !!r && !!rec && r.checked_at !== rec.checked_at && formatTime(r.checked_at, lang) === formatTime(rec.checked_at, lang);
  const time = r ? formatTime(r.checked_at, lang, sameMinute) : '';
  const recordedTime = rec ? formatTime(rec.checked_at, lang, sameMinute) : '';
  return (
    <div data-reconcile-record="" className="border-outline-variant flex flex-col gap-3 border-t pt-4">
      <div className="flex flex-wrap items-center justify-between gap-x-2">
        <h3 className="text-title-medium">{t('reconciliation.record.heading')}</h3>
        <HelpLink href={`${RECORD_HELP}#festhalten`} label={t('reconciliation.record.help')} className="-ms-3" />
      </div>
      {rec && state && !current && (
        <div data-recorded={state} className="text-body-medium border-outline-variant rounded-medium flex items-start gap-2 border p-3">
          <BookmarkCheck aria-hidden="true" className="text-primary mt-0.5 size-5 shrink-0" />
          <div className="flex min-w-0 flex-col gap-1 break-words">
            <p className="font-medium">{t('reconciliation.record.recorded', { time: recordedTime, verdict: t(`reconciliation.record.verdict.${recordedVerdict(rec)}`) })}</p>
            <p>{t('reconciliation.record.recordedAt', { time: formatTime(rec.recorded_at, lang) })}</p>
            {/* With a newer result on the page, the sentence below says what counts. */}
            {!newer && <p>{t(`reconciliation.record.state.${state}`)}</p>}
          </div>
        </div>
      )}
      {!rec && recorded.isSuccess && (
        <p data-recorded="none" className="text-body-medium text-on-surface-variant break-words">
          {t('reconciliation.record.none')}
        </p>
      )}
      {/* Always there, so that a screen reader hears that the result is recorded. */}
      <div data-recorded-current={current ? '' : undefined}>
        <Message text={current ? t('reconciliation.record.current', { time }) : null} focus={recordedHere} />
      </div>
      {lock !== null ? (
        <p data-record-locked={lock} className="text-body-medium inline-flex items-start gap-2">
          <Info aria-hidden="true" className="text-on-surface-variant mt-0.5 size-5 shrink-0" />
          <span className="min-w-0 break-words">{t(`reconciliation.record.locked.${lock}`)}</span>
        </p>
      ) : (
        r &&
        !current && (
          <div className="flex flex-col items-start gap-1">
            <p data-record-what={newer ? 'replace' : 'record'} className="text-body-medium break-words">
              {newer ? t('reconciliation.record.newer', { recorded: recordedTime, time }) : t('reconciliation.record.what', { time })}
            </p>
            <Button ref={button} type="button" variant="default" disabled={busy || refreshing} onClick={() => setAsking(true)}>
              {t(newer ? 'reconciliation.record.replaceButton' : 'reconciliation.record.button')}
            </Button>
          </div>
        )
      )}
      {error && (
        <div className="flex flex-col items-start gap-1">
          <p role="alert" data-record-error={error.code} className="text-body-medium text-error inline-flex items-start gap-2">
            <CircleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
            <span className="min-w-0 break-words">{t(error.key)}</span>
          </p>
          {error.code === 'reconciliation_expired' && (
            <Button
              type="button"
              variant="ghost"
              className="-ms-3 px-3"
              disabled={refreshing}
              onClick={() => {
                setError(null);
                onAgain();
              }}
            >
              {t('reconciliation.again')}
            </Button>
          )}
        </div>
      )}
      <ConfirmDialog
        open={asking}
        title={t(rec ? 'reconciliation.record.replaceTitle' : 'reconciliation.record.title', { year })}
        text={t('reconciliation.record.text', { time, year })}
        confirm={t(rec ? 'reconciliation.record.replaceConfirm' : 'reconciliation.record.confirm')}
        tone="default"
        busy={busy}
        hold
        onCancel={() => {
          setAsking(false);
          button.current?.focus();
        }}
        onConfirm={() => void record()}
      >
        <ul className="text-body-medium mb-4 flex list-disc flex-col gap-2 ps-5">
          <li>{t('reconciliation.record.server')}</li>
          <li>{rec ? t('reconciliation.record.replace', { recorded: recordedTime }) : t('reconciliation.record.first')}</li>
          <li>{t('reconciliation.record.until')}</li>
        </ul>
      </ConfirmDialog>
    </div>
  );
}

/** The words of a recorded verdict: incomplete only by disconnected sources says so. */
function recordedVerdict(rec: RecordedReconciliation): ReconcileVerdict | 'disconnected' {
  const { failed, disconnected } = notChecked(rec.sources);
  return rec.verdict === 'incomplete' && disconnected && !failed ? 'disconnected' : rec.verdict;
}

/** The tone of a verdict: only ok is all clear, deviations an error, the rest cannot tell or waits. */
function Verdict({ r }: { r: AuditReconciliation }) {
  const { t } = useTranslation();
  const v: ReconcileVerdict = r.verdict;
  const Icon = v === 'ok' ? CircleCheck : v === 'deviations' ? CircleAlert : v === 'incomplete' ? TriangleAlert : v === 'pending' ? Clock : Info;
  const { failed, disconnected } = notChecked(r.sources);
  const alsoIncomplete = v === 'deviations' && failed;
  // Only disconnected sources: say that, not that a source did not answer.
  const onlyDisconnected = v === 'incomplete' && disconnected && !failed;
  return (
    <p data-reconcile-verdict={v} className={cn('text-body-large inline-flex items-start gap-2', v === 'deviations' && 'text-error')}>
      <Icon aria-hidden="true" className={cn('mt-0.5 size-6 shrink-0', v === 'ok' ? 'text-primary' : v === 'deviations' ? 'text-error' : 'text-on-surface-variant')} />
      <span className="min-w-0 break-words">
        {onlyDisconnected ? t('reconciliation.onlyDisconnected') : t(`reconciliation.verdict.${v}`)}
        {alsoIncomplete && ` ${t('reconciliation.alsoIncomplete')}`}
        {/* Why a disconnected source keeps the verdict from "passt", and what helps. */}
        {disconnected && !onlyDisconnected && v !== 'no_sources' && ` ${t('reconciliation.disconnected')}`}
      </span>
    </p>
  );
}

/** A hint below the groups: what to do, and the entries. */
function Hint({ group, children }: { group: string; children: ReactNode }) {
  return (
    <div data-reconcile-hint={group} className="text-body-medium border-outline-variant flex flex-col gap-1 border-t pt-2">
      {children}
    </div>
  );
}

function Line({ icon, className, children, ...data }: { icon: ReactNode; className?: string; children: ReactNode } & Record<`data-${string}`, string>) {
  return (
    <p className={cn('text-body-medium inline-flex items-start gap-2', className)} {...data}>
      {icon}
      <span className="min-w-0 break-words">{children}</span>
    </p>
  );
}

const ICON = 'mt-0.5 size-5 shrink-0';

function FindingLine({ finding }: { finding: Exclude<SourceFinding, 'incomplete'> }) {
  const { t } = useTranslation();
  const icon =
    finding === 'clean' ? (
      <CircleCheck aria-hidden="true" data-icon="check" className={cn(ICON, 'text-primary')} />
    ) : finding === 'deviation' ? (
      <CircleAlert aria-hidden="true" data-icon="alert" className={cn(ICON, 'text-error')} />
    ) : (
      <Clock aria-hidden="true" data-icon="clock" className={cn(ICON, 'text-on-surface-variant')} />
    );
  return (
    <Line icon={icon} className={cn(finding === 'deviation' && 'text-error')} data-reconcile-finding={finding}>
      {t(`reconciliation.finding.${finding}`)}
    </Line>
  );
}

function SourceCard({ s, year }: { s: ReconcileSource; year: number }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const name = sourceName(s.name, s.module, lang);
  const finding = sourceFinding(s);
  const amount = (cents: number, dir: 'IN' | 'OUT') => `${dir === 'IN' ? '+' : '−'}${formatCents(cents, lang)}`;
  const kindName = (kind: string) => {
    const k = s.kinds?.find((x) => x.kind === kind);
    return k ? sourceName(k.name, kind, lang) : kind;
  };
  const g = s.groups;
  return (
    <li
      data-reconcile-source={s.module}
      className="bg-surface-container-low border-outline-variant rounded-medium mb-3 flex min-w-0 break-inside-avoid last:mb-0 flex-col gap-3 border p-4"
    >
      <h3 className="text-title-medium break-words">{name}</h3>
      {finding === 'incomplete' || g === null ? (
        <>
          <Line icon={<TriangleAlert aria-hidden="true" data-icon="warn" className={cn(ICON, 'text-on-surface-variant')} />} data-reconcile-state={s.state}>
            {t(`reconciliation.state.${s.state}`, { date: s.disconnected_at ? formatDayOf(s.disconnected_at, lang) : '' })}
          </Line>
          <p className="text-body-medium break-words" data-reconcile-todo="">
            {t('reconciliation.notChecked')}
            {s.state !== 'complete' && ` ${t(`reconciliation.todo.${s.state}`)}`}
          </p>
        </>
      ) : (
        <>
          <p className="text-body-medium text-on-surface-variant break-words" data-reconcile-state={s.state}>
            {t(`reconciliation.state.${s.state}`, { date: s.disconnected_at ? formatDayOf(s.disconnected_at, lang) : '' })}
          </p>
          <FindingLine finding={finding} />
        </>
      )}
      <p className="text-body-medium text-on-surface-variant break-words">{t('reconciliation.cutoff', { day: formatDay(s.cutoff_on, lang) })}</p>
      {finding !== 'incomplete' && g !== null && (
        <>
          <dl className="text-body-medium flex flex-col gap-2">
            {shownGroups(g).map((k) => {
              const v = g[k];
              const money = 'in_cents' in v ? [v.in_cents > 0 ? amount(v.in_cents, 'IN') : null, v.out_cents > 0 ? amount(v.out_cents, 'OUT') : null].filter(Boolean) : [];
              const warn = (k === 'gone' || k === 'missing_in_cash') && v.count > 0;
              const list = GROUP_LIST[k];
              return (
                <div key={k} data-group={k} className="flex flex-wrap items-start justify-between gap-x-3">
                  <dt className={cn('inline-flex min-w-0 items-start gap-1 break-words', warn ? 'text-error' : 'text-on-surface-variant')}>
                    {warn && <CircleAlert aria-hidden="true" className="mt-0.5 size-4 shrink-0" />}
                    <span>{t(`reconciliation.group.${k}`)}</span>
                  </dt>
                  <dd data-count="" className={cn('ms-auto text-end tabular-nums', warn && 'text-error')}>
                    <span>{v.count}</span>
                    {money.length > 0 && <span className="whitespace-nowrap"> · {money.join(' / ')}</span>}
                  </dd>
                  {v.count > 0 && (
                    <dd data-explain="" className="text-body-small text-on-surface-variant basis-full break-words">
                      {t(`reconciliation.explain.${k}`)}
                    </dd>
                  )}
                  {v.count > 0 && list !== undefined && (
                    <dd className="basis-full">
                      <Link to={inboxListHref(s.module, year, list)} className={LINK}>
                        {t(`reconciliation.link.${k}`, { name, year })}
                      </Link>
                    </dd>
                  )}
                  {v.count > 0 && k === 'not_fetched' && (
                    <dd className="basis-full">
                      <Link to={`/inbox#quelle-${encodeURIComponent(s.module)}`} className={LINK}>
                        {t('reconciliation.link.not_fetched', { name })}
                      </Link>
                    </dd>
                  )}
                </div>
              );
            })}
          </dl>
          {g.missing_in_cash.count > 0 && (
            <Hint group="missing_in_cash">
              <p>{t('reconciliation.hint.missing_in_cash')}</p>
              {s.missing_items.truncated && <p className="text-on-surface-variant">{t('reconciliation.truncated', { max: MAX_LIST, count: s.missing_items.count })}</p>}
              <ul className="flex flex-col gap-1">
                {(s.missing_items.items ?? []).map((m) => (
                  <li key={`${m.id}/${m.rev}`} className="text-body-small break-all">
                    {t('reconciliation.missingItem', { id: m.id, rev: m.rev })}
                  </li>
                ))}
              </ul>
            </Hint>
          )}
          {g.gone.count > 0 && (
            <Hint group="gone">
              <p>{t('reconciliation.hint.gone')}</p>
              {s.gone_items.truncated && <p className="text-on-surface-variant">{t('reconciliation.truncated', { max: MAX_LIST, count: s.gone_items.count })}</p>}
              <ul className="flex flex-col gap-1">
                {(s.gone_items.items ?? []).map((it) => (
                  <li key={it.n}>
                    <Link to={`/inbox/${it.n}`} className={LINK}>
                      {t('reconciliation.goneItem', {
                        day: formatDay(it.date, lang),
                        kind: kindName(it.kind),
                        amount: amount(it.amount_cents, it.direction),
                        state: t(`inbox.state.${it.state}`, { defaultValue: it.state }),
                      })}
                    </Link>
                  </li>
                ))}
              </ul>
            </Hint>
          )}
        </>
      )}
    </li>
  );
}
