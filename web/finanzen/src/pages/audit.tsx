import { useQueryClient } from '@tanstack/react-query';
import { ChevronDown, CircleAlert, FileText, Printer } from 'lucide-react';
import { type FormEvent, type ReactNode, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { Textarea } from '@vereinos/ui/components/textarea';
import { openPrintout, PopupBlockedError } from '@vereinos/ui/lib/printout';
import { cn } from '@vereinos/ui/lib/utils';
import { keys, useAccounts, useAudit, useMe, useYears } from '@/api/hooks';
import { StatusBanners } from '@/components/banners';
import { Choice } from '@/components/choice';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Field } from '@/components/field';
import { Message } from '@/components/message';
import { HelpLink, PageHeader } from '@/components/page';
import { ChangeError, Empty, ErrorView, Loading, NoAccessPage } from '@/components/states';
import { api, ApiError, type FileAnswer } from '@/lib/api';
import { formatDay, formatTime } from '@/lib/format';
import { formatCents, formatSigned } from '@/lib/money';
import { useOnline } from '@/lib/online';
import { useReturnFocus } from '@/lib/return-focus';
import { usePermissions } from '@/lib/rights';
import { AuditReconciliationSection } from '@/pages/audit-reconciliation';
import type { Account, AuditDraft, AuditHint, AuditList, AuditNote, AuditPage as AuditData, AuditResult, AuditSignature, Discharge } from '@/types';

export const HELP = '/hilfe/finanzen-pruefung';
/** The help page of "Zur Durchsicht". */
export const HINTS_HELP = '/hilfe/finanzen-pruefhinweise';
/** The longest findings (store.MaxFindings). */
export const MAX_FINDINGS = 2000;
/** The longest name of a signature (store.MaxDisplayName). */
export const MAX_NAME = 80;
/** The most auditors (store.MaxAuditors). */
export const MAX_AUDITORS = 3;
/** The most items of a list of the audit page (store.MaxAuditList). */
export const MAX_LIST = 1000;

/** Codes after which the page on the screen is no longer the server's: the dialog closes and it loads again. */
const RELOAD = ['facts_changed', 'draft_open', 'draft_closed', 'audited', 'year_open', 'already_signed'];

/**
 * The year /audit shows: the asked one if it is a fiscal year, else the
 * youngest closed one, else the youngest; null without years.
 */
export function auditYear(years: readonly { year: number; state: string }[], asked: number | null): number | null {
  if (asked !== null && years.some((y) => y.year === asked)) return asked;
  const closed = years.filter((y) => y.state === 'CLOSED').map((y) => y.year);
  if (closed.length > 0) return Math.max(...closed);
  return years.length > 0 ? Math.max(...years.map((y) => y.year)) : null;
}

/** The day of a time in Europe/Berlin (YYYY-MM-DD), as the server counts the day of a closing. */
export function berlinDay(at: string): string {
  const parts = new Intl.DateTimeFormat('en', { timeZone: 'Europe/Berlin', year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(new Date(at));
  const part = (type: string) => parts.find((p) => p.type === type)?.value ?? '';
  return `${part('year')}-${part('month')}-${part('day')}`;
}

/** A text as the server counts it: trimmed, in characters. */
const length = (text: string) => [...text.trim()].length;

/** The form of a new draft as the person fills it in. */
export interface DraftForm {
  auditedOn: string;
  result: AuditResult | '';
  findings: string;
  discharge: Discharge | '';
  auditors: string;
}

export type DraftErrors = Partial<Record<keyof DraftForm, string>>;

/**
 * What is wrong with a new draft, as i18n keys: the day not before the
 * day of the closing (from) and not after today, findings 1–2000
 * characters with FINDINGS, 1–3 auditors.
 */
export function draftErrors(f: DraftForm, today: string, from: string): DraftErrors {
  const out: DraftErrors = {};
  if (!/^\d{4}-\d{2}-\d{2}$/.test(f.auditedOn)) out.auditedOn = 'audit.form.dayMissing';
  else if (f.auditedOn < from) out.auditedOn = 'audit.form.dayEarly';
  else if (f.auditedOn > today) out.auditedOn = 'audit.form.dayFuture';
  if (f.result === '') out.result = 'audit.form.resultMissing';
  if (f.result === 'FINDINGS') {
    const n = length(f.findings);
    if (n === 0) out.findings = 'audit.form.findingsMissing';
    else if (n > MAX_FINDINGS) out.findings = 'audit.form.findingsLong';
  }
  if (f.discharge === '') out.discharge = 'audit.form.dischargeMissing';
  if (!/^\d+$/.test(f.auditors.trim()) || Number(f.auditors) < 1 || Number(f.auditors) > MAX_AUDITORS) out.auditors = 'audit.form.auditorsRange';
  return out;
}

/** The i18n key of what is wrong with the name of a signature, or null. */
export function nameError(name: string): string | null {
  const n = length(name);
  if (n === 0) return 'audit.sign.nameMissing';
  if (n > MAX_NAME) return 'audit.sign.nameLong';
  return null;
}

/**
 * What the page says after the last step: a message, or a refusal in the
 * words of the UI. A message with focus takes the focus: the button of
 * the step is gone afterwards.
 */
type Notice = { text: string; focus?: boolean } | { error: unknown } | null;

/**
 * The audit of a fiscal year (/audit?year=…, finanzen.pruefen, closed to a
 * sub cash box): the facts of the year to go through, and for a closed
 * year the draft of the audit note with its sample and signatures, or
 * the note. Only the server decides; the page hides what it would refuse.
 * The notice of the last step lives here, above the part a reload draws
 * anew.
 */
export function AuditPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  const [params, setParams] = useSearchParams();
  const years = useYears();
  const list = useMemo(() => years.data ?? [], [years.data]);
  const asked = /^\d{4}$/.test(params.get('year') ?? '') ? Number(params.get('year')) : null;
  const year = auditYear(list, asked);
  const [notice, setNotice] = useState<Notice>(null);

  if (!may.audit) {
    return (
      <NoAccessPage text={t('audit.noRight')}>
        <Button asChild variant="outline">
          <Link to="/overview">{t('audit.toOverview')}</Link>
        </Button>
      </NoAccessPage>
    );
  }
  const header = <PageHeader title={year === null ? t('audit.title') : t('audit.titleYear', { year })} help={`${HELP}#pruefseite`} />;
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
        <Empty title={t('ledger.emptyTitle')} text={t('ledger.emptyText')} />
      </>
    );
  }
  const state = list.find((y) => y.year === year)?.state ?? 'OPEN';
  return (
    <>
      {header}
      <StatusBanners />
      <div className="flex flex-col gap-1.5">
        <label htmlFor="audit-year" className="text-label-large">
          {t('audit.year')}
        </label>
        <Select
          id="audit-year"
          className="max-w-40"
          value={String(year)}
          onChange={(e) => {
            setNotice(null);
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
      <Message text={notice && 'text' in notice ? notice.text : null} focus={!!notice && 'text' in notice && !!notice.focus} />
      {notice && 'error' in notice && <Refusal error={notice.error} />}
      <YearView key={year} year={year} closed={state === 'CLOSED'} onNotice={setNotice} />
    </>
  );
}

/** A refused step in the words of the UI; a blocked window says how to allow it. */
function Refusal({ error }: { error: unknown }) {
  const { t } = useTranslation();
  if (error instanceof PopupBlockedError) {
    return (
      <Alert role="alert" variant="destructive">
        <AlertDescription>{t('audit.popupBlocked')}</AlertDescription>
      </Alert>
    );
  }
  return <ChangeError error={error} context="audit" />;
}

/** Loads the audit page and what a draft or a note changes again. */
function useRefresh() {
  const qc = useQueryClient();
  return () => Promise.all([keys.audit, keys.years, keys.closing, keys.overview].map((k) => qc.invalidateQueries({ queryKey: k })));
}

/** A call of the server whose answer the page does not need, and one that gives a page to print. */
type Call = { (): Promise<unknown> };
type Load = { (): Promise<FileAnswer> };
type Close = (restore?: boolean) => void;

interface Steps {
  /** Runs a call with the send lock; done is the message, close ends the dialog (restore: the focus back to its trigger). */
  run(call: Call, done: string, close: Close): Promise<void>;
  /** Opens the page to print a load gives. */
  print(load: Load): Promise<void>;
  busy: boolean;
  /** The error of the open dialog: it stays open. */
  error: unknown;
  clearError: () => void;
}

/** The steps of the page: one call at a time; a code that makes the screen stale closes the dialog, says why above and loads anew. */
function useSteps(onNotice: (n: Notice) => void): Steps {
  const { t } = useTranslation();
  const refresh = useRefresh();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const sending = useRef(false);

  const run = async (call: Call, done: string, close: Close) => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    setError(null);
    onNotice(null);
    try {
      await call();
      // The button of the step is gone after the reload: the message takes the focus once the page is drawn anew.
      close(false);
      await refresh();
      onNotice({ text: done, focus: true });
    } catch (e) {
      if (e instanceof ApiError && RELOAD.includes(e.code ?? '')) {
        close();
        onNotice({ error: e });
        await refresh();
      } else {
        setError(e);
        // The page still offers what the server now refuses: the dialog keeps the text, the page above says it too and draws anew.
        if (e instanceof ApiError && e.code === 'auditor_is_bookkeeper') {
          onNotice({ error: e });
          await refresh();
        }
      }
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };
  // The window opens in the click, before the call (openPrintout).
  const print = async (load: Load) => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    onNotice(null);
    try {
      await openPrintout(load);
      onNotice({ text: t('audit.printed') });
    } catch (e) {
      onNotice({ error: e });
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };
  return { run, print, busy, error, clearError: () => setError(null) };
}

function YearView({ year, closed, onNotice }: { year: number; closed: boolean; onNotice: (n: Notice) => void }) {
  const { t } = useTranslation();
  const audit = useAudit(year);
  const accounts = useAccounts(null);
  const steps = useSteps(onNotice);
  if (audit.isPending || accounts.isPending) return <Loading />;
  if (audit.isError) return <ErrorView error={audit.error} retry={() => void audit.refetch()} />;
  if (accounts.isError) return <ErrorView error={accounts.error} retry={() => void accounts.refetch()} />;
  const a = audit.data;
  const name = (id: string) => accountName(accounts.data.accounts, id, t);
  const open = !closed || a.closing === null;
  return (
    <div className="flex flex-col gap-6">
      <p className="text-body-large">{t('audit.intro')}</p>
      <Steps />
      {a.me.conflict && !open && <Conflict year={year} />}
      {open ? (
        <>
          <Alert role="status">
            <AlertDescription className="flex flex-col items-start gap-2">
              <span>{t('audit.openYear', { year })}</span>
              <Button asChild variant="outline">
                <Link to={`/closing?year=${year}`}>{t('audit.toClosing', { year })}</Link>
              </Button>
            </AlertDescription>
          </Alert>
          {a.me.conflict && <Conflict year={year} short />}
        </>
      ) : a.audit ? (
        <NoteCard note={a.audit} steps={steps} />
      ) : a.draft ? (
        <DraftCard a={a} draft={a.draft} name={name} steps={steps} />
      ) : null}
      <Facts a={a} name={name} />
      <AuditReconciliationSection
        year={year}
        lock={open ? 'open' : a.audit ? 'audited' : a.draft ? 'draft' : a.me.conflict ? 'conflict' : null}
        closingId={a.closing?.id ?? null}
      />
      {!open && !a.audit && !a.draft && (a.me.conflict ? <p className="text-body-medium text-on-surface-variant">{t('audit.conflict.noDraft')}</p> : <CreateForm a={a} steps={steps} />)}
    </div>
  );
}

function accountName(accounts: readonly Account[], id: string, t: (key: string, values?: Record<string, unknown>) => string): string {
  const a = accounts.find((x) => x.id === id);
  return a ? t('ledger.accountChip', { code: a.code, name: a.name }) : id;
}

/** The order of the audit, as it really runs: the sample comes with the draft. */
function Steps() {
  const { t } = useTranslation();
  return (
    <section aria-labelledby="audit-steps" className="flex flex-col gap-1">
      <h2 id="audit-steps" className="text-title-medium">
        {t('audit.steps.title')}
      </h2>
      <ol className="text-body-medium flex list-decimal flex-col gap-1 ps-6">
        {(['one', 'two', 'three', 'four'] as const).map((k) => (
          <li key={k}>{t(`audit.steps.${k}`)}</li>
        ))}
      </ol>
    </section>
  );
}

/**
 * Why the session may not audit the year, what still works and who does
 * it; in an open year, where nobody audits yet, one line.
 */
function Conflict({ year, short }: { year: number; short?: boolean }) {
  const { t } = useTranslation();
  if (short) {
    return (
      <p data-conflict="" className="text-body-medium text-on-surface-variant flex flex-wrap items-center gap-x-1">
        <span>{t('audit.conflict.short', { year })}</span>
        <HelpLink href={`${HELP}#befangen`} label={t('audit.conflict.help')} className="-ms-3" />
      </p>
    );
  }
  return (
    <Alert role="status" data-conflict="">
      <CircleAlert aria-hidden="true" />
      <AlertDescription className="flex flex-col items-start gap-1">
        <span>{t('audit.conflict.text', { year })}</span>
        <HelpLink href={`${HELP}#befangen`} label={t('audit.conflict.help')} className="-ms-3" />
      </AlertDescription>
    </Alert>
  );
}

/** A label and its value, the value at the end; only an amount never breaks. */
function Row({ label, value, mono, amount }: { label: string; value: ReactNode; mono?: boolean; amount?: boolean }) {
  return (
    <div className="flex flex-wrap justify-between gap-x-3">
      <dt className="text-on-surface-variant">{label}</dt>
      <dd className={cn('ms-auto min-w-0 text-end tabular-nums', mono ? 'font-mono break-all' : amount ? 'whitespace-nowrap' : 'break-words')}>{value}</dd>
    </div>
  );
}

/** A label with a longer text below it (findings, a reason). */
function Block({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="flex flex-col gap-0.5">
      <dt className="text-on-surface-variant">{label}</dt>
      <dd className="break-words whitespace-pre-line">{value}</dd>
    </div>
  );
}

/**
 * A document number of the audit page: with finanzen.lesen a link into the
 * cash book of its account and year, else plain text (the server checks
 * the right there anyway).
 */
export function DocNo({ year, accountId, docNo, read }: { year: number; accountId: string; docNo: string; read: boolean }) {
  if (!read) return <span className="text-label-large inline-flex min-h-12 items-center break-all">{docNo}</span>;
  return (
    <Link
      to={`/?year=${year}&account=${encodeURIComponent(accountId)}`}
      className="text-primary text-label-large inline-flex min-h-12 items-center underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring"
    >
      {docNo}
    </Link>
  );
}

/** A warning in words, with its symbol: never only a colour. */
function Warning({ children }: { children: ReactNode }) {
  return (
    <p className="text-body-medium text-error inline-flex items-start gap-2">
      <CircleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
      <span className="min-w-0 break-words">{children}</span>
    </p>
  );
}

/**
 * A section of the facts, folded: its title with the number, a chevron
 * that turns when it is open, what its word means, its items or "Keine",
 * the hint when the list is cut. A warning says "Achtung" in the folded
 * title, drops a number 0 that would sound like all clear and starts open.
 */
function FactSection({ id, title, count, explain, warn, truncated, children }: { id: string; title: string; count: number; explain?: string; warn?: boolean; truncated?: boolean; children?: ReactNode }) {
  const { t } = useTranslation();
  const heading = warn ? t(count > 0 ? 'audit.facts.headingWarnCount' : 'audit.facts.headingWarn', { title, count }) : t('audit.facts.heading', { title, count });
  return (
    <details data-section={id} open={warn || undefined} className="bg-surface-container-low border-outline-variant group rounded-medium border">
      <summary className="flex min-h-12 cursor-pointer list-none items-center gap-3 rounded-medium p-4 focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring [&::-webkit-details-marker]:hidden">
        {warn && <CircleAlert aria-hidden="true" className="text-error size-5 shrink-0" />}
        <h3 className={cn('text-title-medium min-w-0 flex-1 break-words', warn && 'text-error')}>{heading}</h3>
        <ChevronDown aria-hidden="true" className="text-on-surface-variant size-6 shrink-0 transition-transform group-open:rotate-180 motion-reduce:transition-none" />
      </summary>
      <div className="text-body-medium border-outline-variant mx-4 flex flex-col gap-3 border-t pt-3 pb-4">
        {explain && <p className="text-on-surface-variant">{explain}</p>}
        {truncated && <p className="text-on-surface-variant">{t('audit.facts.truncated', { max: MAX_LIST, count })}</p>}
        {children ?? <p className="text-on-surface-variant">{t('audit.facts.none')}</p>}
      </div>
    </details>
  );
}

/** The items of a list as cards, or nothing (FactSection then says "Keine"). */
function Items<T>({ list, render }: { list: AuditList<T>; render: (item: T) => ReactNode }) {
  const items = list.items ?? [];
  if (items.length === 0) return null;
  return (
    <ul className="flex flex-col gap-2">
      {items.map((it, i) => (
        <li key={i} className="border-outline-variant flex flex-col gap-1 border-t pt-2">
          {render(it)}
        </li>
      ))}
    </ul>
  );
}

/**
 * Why an entry is "Zur Durchsicht", in one sentence. Never a warning: most
 * hits are harmless, so the section has no colour of an error.
 */
function hintReason(h: AuditHint, name: (id: string) => string, day: (d: string) => string, t: (key: string, values?: Record<string, unknown>) => string): string {
  if (h.rule === 'TRANSFER_BEFORE_COUNT') return t('audit.facts.hintTransfer', { to: name(h.to_account_id ?? ''), day: day(h.counted_on ?? '') });
  return t(`audit.facts.hintRule.${h.rule}`, { defaultValue: h.rule });
}

/** The facts of the year, read only (R13-a): ten folded sections, the carry corrections (F4a-iii) and the hints among them. */
function Facts({ a, name }: { a: AuditData; name: (id: string) => string }) {
  const { t, i18n } = useTranslation();
  const may = usePermissions();
  const lang = i18n.language;
  const day = (d: string) => formatDay(d, lang);
  const time = (at: string) => formatTime(at, lang);
  const gaps = a.chain.gaps ?? [];
  const carryDocs = new Set((a.carry_corrections ?? []).map((c) => c.doc_no));
  const broken = a.chain.broken_at !== null;
  const countsBroken = a.chain.counts_state === 'broken';
  const reopenings = a.reopenings.closed_at ?? [];
  const requests = a.reopenings.requests ?? [];
  const object = (c: { action: string; object_id: string }) => {
    if (c.object_id === 'settings') return t('audit.change.settings');
    const [id, year] = c.object_id.split(':');
    return year ? t('audit.change.opening', { account: name(id!), year }) : name(c.object_id);
  };
  const items = <T,>(list: AuditList<T>, render: (item: T) => ReactNode) => ((list.items ?? []).length > 0 ? <Items list={list} render={render} /> : undefined);

  return (
    <section aria-labelledby="audit-facts" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="audit-facts" className="text-title-large">
          {t('audit.facts.title', { year: a.year })}
        </h2>
        <HelpLink href={`${HELP}#pruefseite`} label={t('audit.facts.help')} />
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('audit.facts.text')}</p>

      <FactSection id="closing" title={t('audit.facts.closing')} count={a.closing ? 1 + a.reopenings.count : 0} warn={a.closing !== null && !a.closing.head_matches}>
        {a.closing ? (
          <>
            <dl className="flex flex-col gap-1">
              <Row label={t('audit.facts.closedAt')} value={time(a.closing.closed_at)} />
              <Row label={t('audit.facts.chainHead')} value={a.closing.chain_head} mono />
              <Row label={t('audit.facts.entries')} value={a.closing.entry_count.toLocaleString(lang)} />
              <Row label={t('audit.facts.counts')} value={a.closing.count_count.toLocaleString(lang)} />
              {(a.closing.carry_doc_nos ?? []).length > 0 && (
                <Row label={t('audit.facts.carryDocNos', { next: a.year + 1 })} value={(a.closing.carry_doc_nos ?? []).join(', ')} />
              )}
            </dl>
            <p className="text-on-surface-variant">{t('audit.facts.chainHeadExplain')}</p>
            {a.closing.head_matches ? <p>{t('audit.facts.headMatches')}</p> : <Warning>{t('audit.facts.headDiffers')}</Warning>}
          </>
        ) : undefined}
      </FactSection>

      <FactSection id="chain" title={t('audit.facts.chain')} count={gaps.length} explain={t('audit.facts.chainExplain')} warn={broken || countsBroken}>
        <>
          {broken ? <Warning>{t('audit.facts.chainBroken', { n: a.chain.broken_at })}</Warning> : <p>{t('audit.facts.chainIntact', { count: a.chain.count })}</p>}
          {countsBroken && <Warning>{t('audit.facts.countsBroken')}</Warning>}
          {gaps.length === 0 ? (
            <p className="text-on-surface-variant">{t('audit.facts.noGaps')}</p>
          ) : (
            <ul className="flex flex-col gap-2">
              {gaps.map((g) => (
                <li key={`${g.account_id}-${g.from}`} className="border-outline-variant flex flex-col gap-1 border-t pt-2">
                  <span className="break-words">{t(g.from === g.to ? 'audit.facts.gapOne' : 'audit.facts.gap', { account: name(g.account_id), from: g.from, to: g.to })}</span>
                  {g.after_restore ? <span className="text-on-surface-variant">{t('audit.facts.afterRestore')}</span> : <Warning>{t('audit.facts.gapWarning')}</Warning>}
                </li>
              ))}
            </ul>
          )}
        </>
      </FactSection>

      <FactSection id="reversals" title={t('audit.facts.reversals')} count={a.reversals.count} explain={t('audit.facts.reversalsExplain')} truncated={a.reversals.truncated}>
        {items(a.reversals, (r) => (
          <dl className="flex flex-col gap-1">
            <Row label={t('audit.facts.docNo')} value={r.doc_no} />
            <Row label={t('audit.facts.account')} value={name(r.account_id)} />
            <Row label={t('audit.facts.day')} value={day(r.booked_on)} />
            <Row label={t('audit.facts.amount')} value={formatSigned(r.amount_cents, lang)} amount />
            <Row label={t('audit.facts.reverses')} value={r.reverses_doc_no} />
            <Block label={t('audit.facts.reason')} value={r.reason} />
          </dl>
        ))}
      </FactSection>

      <FactSection id="differences" title={t('audit.facts.differences')} count={a.differences.count} explain={t('audit.facts.differencesExplain')} truncated={a.differences.truncated}>
        {items(a.differences, (d) => (
          <dl className="flex flex-col gap-1">
            <Row label={t('audit.facts.account')} value={name(d.account_id)} />
            <Row label={t('audit.facts.day')} value={day(d.counted_on)} />
            <Row label={t('audit.facts.difference')} value={formatSigned(d.diff_cents, lang)} amount />
            <Row label={t('audit.facts.differenceEntry')} value={d.entry_doc_no ?? t('audit.facts.noEntry')} />
            <Block label={t('audit.facts.reason')} value={d.reason ?? t('audit.facts.noReason')} />
          </dl>
        ))}
      </FactSection>

      <FactSection id="hints" title={t('audit.facts.hints')} count={a.hints.count} explain={t('audit.facts.hintsExplain')} truncated={a.hints.truncated}>
        <>
          {items(a.hints, (h) => (
            <dl className="flex flex-col gap-1">
              <Row label={t('audit.facts.docNo')} value={<DocNo year={a.year} accountId={h.account_id} docNo={h.doc_no} read={may.read} />} />
              <Row label={t('audit.facts.account')} value={name(h.account_id)} />
              <Row label={t('audit.facts.day')} value={day(h.booked_on)} />
              <Row label={t('audit.facts.amount')} value={formatSigned(h.amount_cents, lang)} amount />
              <Block label={t('audit.facts.hintWhy')} value={hintReason(h, name, day, t)} />
            </dl>
          )) ?? <p className="text-on-surface-variant">{t('audit.facts.hintsNone')}</p>}
          <HelpLink href={HINTS_HELP} label={t('audit.facts.hintsHelp')} className="-ms-3 self-start" />
        </>
      </FactSection>

      <FactSection id="carry" title={t('audit.facts.carry')} count={(a.carry_corrections ?? []).length} explain={t('audit.facts.carryExplain')}>
        {(a.carry_corrections ?? []).length > 0 ? (
          <ul className="flex flex-col gap-2">
            {(a.carry_corrections ?? []).map((c) => (
              <li key={c.doc_no} className="border-outline-variant flex flex-col gap-1 border-t pt-2">
                <dl className="flex flex-col gap-1">
                  <Row label={t('audit.facts.docNo')} value={c.doc_no} />
                  <Row label={t('audit.facts.account')} value={name(c.account_id)} />
                  <Row label={t('audit.facts.carryClosing')} value={String(c.closed_year)} />
                  <Row label={t('audit.facts.carryFrom')} value={formatSigned(c.from_cents, lang)} amount />
                  <Row label={t('audit.facts.carryTo')} value={formatSigned(c.to_cents, lang)} amount />
                  <Row label={t('audit.facts.amount')} value={formatSigned(c.amount_cents, lang)} amount />
                  <Block label={t('audit.facts.reason')} value={c.reason} />
                </dl>
              </li>
            ))}
          </ul>
        ) : undefined}
      </FactSection>

      <FactSection id="late" title={t('audit.facts.late')} count={a.late.count} explain={t('audit.facts.lateExplain')} truncated={a.late.truncated}>
        {items(a.late, (l) => (
          <>
          <dl className="flex flex-col gap-1">
            <Row label={t('audit.facts.docNo')} value={l.doc_no} />
            <Row label={t('audit.facts.account')} value={name(l.account_id)} />
            <Row label={t('audit.facts.bookedOn')} value={day(l.booked_on)} />
            <Row label={t('audit.facts.writtenOn')} value={t('audit.facts.writtenLater', { day: day(l.written_on), count: l.days })} />
          </dl>
          {carryDocs.has(l.doc_no) && <p className="text-on-surface-variant">{t('audit.facts.lateCarry')}</p>}
          {l.closing && <p className="text-on-surface-variant">{t('audit.facts.lateClosing')}</p>}
          </>
        ))}
      </FactSection>

      <FactSection id="reopenings" title={t('audit.facts.reopenings')} count={a.reopenings.count} explain={t('audit.facts.reopeningsExplain')}>
        {reopenings.length + requests.length > 0 ? (
          <>
            {reopenings.length > 0 && (
              <ul className="flex flex-col gap-1">
                {reopenings.map((at) => (
                  <li key={at}>{t('audit.facts.closedAgain', { at: time(at) })}</li>
                ))}
              </ul>
            )}
            {requests.map((r) => (
              <dl key={r.requested_at} className="border-outline-variant flex flex-col gap-1 border-t pt-2">
                <Row label={t('audit.facts.requestedAt')} value={time(r.requested_at)} />
                <Row label={t('audit.facts.confirmedAt')} value={time(r.confirmed_at)} />
                <Block label={t('audit.facts.reason')} value={r.reason} />
              </dl>
            ))}
          </>
        ) : undefined}
      </FactSection>

      <FactSection id="changes" title={t('audit.facts.changes')} count={a.changes.count} explain={t('audit.facts.changesExplain')} truncated={a.changes.truncated}>
        {items(a.changes, (c) => (
          <dl className="flex flex-col gap-1">
            <Row label={t('audit.facts.at')} value={time(c.at)} />
            <Row label={t('audit.facts.action')} value={t(`audit.action.${c.action}`, { defaultValue: c.action })} />
            <Row label={t('audit.facts.object')} value={object(c)} />
            <Row label={t('audit.facts.detail')} value={t(`audit.detail.${c.detail}`, { defaultValue: c.detail })} />
          </dl>
        ))}
      </FactSection>

      <FactSection id="imports" title={t('audit.facts.imports')} count={a.imports.count} explain={t('audit.facts.importsExplain')} truncated={a.imports.truncated}>
        {items(a.imports, (im) => (
          <dl className="flex flex-col gap-1">
            <Row label={t('audit.facts.account')} value={name(im.account_id)} />
            <Row label={t('audit.facts.importCount')} value={im.count.toLocaleString(lang)} />
            <Row label={t('audit.facts.importSum')} value={formatCents(im.sum_cents, lang)} amount />
          </dl>
        ))}
      </FactSection>
    </section>
  );
}

/** Result, findings and discharge of a draft or a note. */
function Outcome({ result, findings, discharge }: { result: AuditResult; findings: string | null; discharge: Discharge }) {
  const { t } = useTranslation();
  return (
    <>
      <Row label={t('audit.result')} value={t(`audit.resultName.${result}`, { defaultValue: result })} />
      {findings && <Block label={t('audit.findings')} value={findings} />}
      <Block label={t('audit.discharge')} value={t(`audit.dischargeName.${discharge}`, { defaultValue: discharge })} />
    </>
  );
}

/** The signatures: name, time and, in the note, the rights the report names. */
function Signatures({ list, rights }: { list: AuditSignature[]; rights?: boolean }) {
  const { t, i18n } = useTranslation();
  if (list.length === 0) return null;
  return (
    <ul className="flex flex-col gap-2">
      {list.map((s) => (
        <li key={s.signed_at + s.display_name} className="border-outline-variant flex flex-col gap-0.5 border-t pt-2">
          <span className="text-body-large break-words">{s.display_name}</span>
          <span className="text-on-surface-variant">{t('audit.signedAt', { at: formatTime(s.signed_at, i18n.language) })}</span>
          {rights && <span className="text-on-surface-variant break-words">{t('audit.heldRights', { rights: rightNames(s.held_rights ?? [], t, i18n.language) || t('audit.rightsNone') })}</span>}
        </li>
      ))}
    </ul>
  );
}

function rightNames(rights: readonly string[], t: (key: string, values?: Record<string, unknown>) => string, lang: string): string {
  return new Intl.ListFormat(lang, { type: 'conjunction' }).format(rights.map((r) => t(`audit.right.${r.replace(/^finanzen\./, '')}`, { defaultValue: r })));
}

/** The buttons of a card: full width on a phone, side by side from medium. */
function Actions({ children }: { children: ReactNode }) {
  return <div className="flex flex-col items-stretch gap-2 medium:flex-row medium:flex-wrap medium:items-center">{children}</div>;
}

function DraftCard({ a, draft, name, steps }: { a: AuditData; draft: AuditDraft; name: (id: string) => string; steps: Steps }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const online = useOnline();
  const focus = useReturnFocus();
  const heading = useRef<HTMLHeadingElement>(null);
  const [asking, setAsking] = useState<'sign' | 'discard' | null>(null);
  const [displayName, setDisplayName] = useState('');
  const [nameErr, setNameErr] = useState<string | null>(null);
  const nameField = useRef<HTMLInputElement>(null);
  const signatures = draft.signatures ?? [];
  const sample = draft.sample ?? [];
  const stale = a.facts_sha256 !== draft.snapshot_sha256;
  const last = signatures.length + 1 === draft.auditors_expected;
  const held = a.me.held_rights ?? [];
  const values = { year: draft.year, keep: formatDay(`${draft.year + 10}-12-31`, lang) };

  const ask = (kind: 'sign' | 'discard', from: HTMLElement) => {
    focus.remember(from);
    steps.clearError();
    setDisplayName('');
    setNameErr(null);
    setAsking(kind);
  };
  const close = (restore = true) => {
    setAsking(null);
    setDisplayName('');
    if (restore) focus.restore(() => heading.current);
  };
  const cancel = () => {
    steps.clearError();
    close();
  };
  const sign = () => {
    const err = nameError(displayName);
    setNameErr(err);
    if (err) {
      window.setTimeout(() => nameField.current?.focus(), 0);
      return;
    }
    void steps.run(() => api.signAuditDraft(draft.id, displayName.trim()), t(last ? 'audit.sign.doneLast' : 'audit.sign.done', values), close);
  };
  const discard = () => void steps.run(() => api.discardAuditDraft(draft.id), t('audit.discard.done'), close);
  const n = length(displayName);

  return (
    <article aria-labelledby="audit-draft" className="bg-surface-container-low border-outline-variant flex flex-col gap-4 rounded-medium border p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="audit-draft" ref={heading} tabIndex={-1} className="text-title-large outline-none">
          {t('audit.draft.title', { year: draft.year })}
        </h2>
        <HelpLink href={`${HELP}#entwurf`} label={t('audit.draft.help')} />
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('audit.draft.explain')}</p>
      <dl className="text-body-medium flex flex-col gap-1">
        <Row label={t('audit.createdAt')} value={formatTime(draft.created_at, lang)} />
        <Row label={t('audit.auditedOn')} value={formatDay(draft.audited_on, lang)} />
        <Outcome result={draft.result} findings={draft.findings} discharge={draft.discharge} />
      </dl>

      <section aria-labelledby="audit-signatures" className="text-body-medium flex flex-col gap-2">
        <h3 id="audit-signatures" className="text-title-medium">
          {t('audit.draft.signed', { n: signatures.length, m: draft.auditors_expected })}
        </h3>
        <Signatures list={signatures} />
      </section>

      <section aria-labelledby="audit-sample" className="text-body-medium flex flex-col gap-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 id="audit-sample" className="text-title-medium">
            {t('audit.sample.title', { count: sample.length })}
          </h3>
          <HelpLink href={`${HELP}#stichprobe`} label={t('audit.sample.help')} />
        </div>
        <p className="text-on-surface-variant">{t('audit.sample.explain')}</p>
        <ul className="flex flex-col gap-1">
          {sample.map((s) => (
            <li key={`${s.account_id}-${s.number}`} className="flex flex-wrap items-center gap-x-3">
              <DocNo year={draft.year} accountId={s.account_id} docNo={s.doc_no ?? String(s.number)} read={may.read} />
              <span className="min-w-0 break-words">{name(s.account_id)}</span>
            </li>
          ))}
        </ul>
      </section>

      {stale && (
        <Warning>
          <span id="audit-stale">{t('audit.draft.stale')}</span>
        </Warning>
      )}
      {a.me.conflict && <p className="text-body-medium text-on-surface-variant">{t('audit.conflict.noActions')}</p>}
      {a.me.signed && <p className="text-body-medium">{t('audit.draft.youSigned')}</p>}
      <Actions>
        {!a.me.conflict && !a.me.signed && (
          <Button disabled={stale || steps.busy || !online} aria-describedby={stale ? 'audit-stale' : undefined} onClick={(e) => ask('sign', e.currentTarget)}>
            {t('audit.sign.button')}
          </Button>
        )}
        {!a.me.conflict && (
          <Button variant="outline" disabled={steps.busy || !online} onClick={(e) => ask('discard', e.currentTarget)}>
            {t('audit.discard.button')}
          </Button>
        )}
        <Button variant="outline" disabled={steps.busy || !online} onClick={() => void steps.print(() => api.auditDraftReport(draft.id))}>
          <Printer aria-hidden="true" />
          {t('audit.draft.print')}
        </Button>
      </Actions>
      {!a.me.conflict && !a.me.signed && <HelpLink href={`${HELP}#unterschreiben`} label={t('audit.sign.help')} className="-ms-3 self-start" />}

      <ConfirmDialog
        open={asking === 'sign'}
        title={t('audit.sign.title', values)}
        text={t('audit.sign.text', values)}
        confirm={t('audit.sign.confirm')}
        tone="default"
        busy={steps.busy}
        hold
        onCancel={cancel}
        onConfirm={sign}
      >
        <ul className="text-body-medium mb-4 flex list-disc flex-col gap-2 ps-5">
          <li>{t('audit.sign.final')}</li>
          {last ? <li>{t('audit.sign.last', values)}</li> : <li>{t('audit.sign.more', { count: draft.auditors_expected - signatures.length - 1 })}</li>}
          <li>{t('audit.sign.handwritten')}</li>
          {held.length > 0 && <li>{t('audit.sign.rights', { rights: rightNames(held, t, lang) })}</li>}
        </ul>
        <div className="mb-4 flex flex-col gap-1">
          <Field label={t('audit.sign.name')} hint={t('audit.sign.nameHint', values)} error={nameErr ? t(nameErr, { max: MAX_NAME }) : undefined}>
            <Input
              ref={nameField}
              autoComplete="off"
              enterKeyHint="done"
              value={displayName}
              onChange={(e) => {
                setDisplayName(e.target.value);
                setNameErr(null);
              }}
            />
          </Field>
          <p aria-live="polite" className={cn('text-body-small text-end tabular-nums', n > MAX_NAME ? 'text-error' : 'text-on-surface-variant')}>
            {t('audit.counter', { n, max: MAX_NAME })}
          </p>
        </div>
        {steps.error !== null && asking === 'sign' && (
          <div className="mb-4">
            <ChangeError error={steps.error} context="audit" />
          </div>
        )}
      </ConfirmDialog>
      <ConfirmDialog
        open={asking === 'discard'}
        title={t('audit.discard.title', values)}
        text={t('audit.discard.text')}
        confirm={t('audit.discard.confirm')}
        busy={steps.busy}
        hold
        onCancel={cancel}
        onConfirm={discard}
      >
        <ul className="text-body-medium mb-6 flex list-disc flex-col gap-2 ps-5">
          <li>{t('audit.discard.signatures')}</li>
          <li>{t('audit.discard.again')}</li>
        </ul>
        {steps.error !== null && asking === 'discard' && (
          <div className="mb-4">
            <ChangeError error={steps.error} context="audit" />
          </div>
        )}
      </ConfirmDialog>
    </article>
  );
}

function NoteCard({ note, steps }: { note: AuditNote; steps: Steps }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const online = useOnline();
  return (
    <article aria-labelledby="audit-note" className="bg-surface-container-low border-outline-variant flex flex-col gap-4 rounded-medium border p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="audit-note" className="text-title-large">
          {t('audit.note.title', { year: note.year })}
        </h2>
        <HelpLink href={`${HELP}#bericht`} label={t('audit.note.help')} />
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('audit.note.explain', { year: note.year })}</p>
      <dl className="text-body-medium flex flex-col gap-1">
        <Row label={t('audit.auditedOn')} value={formatDay(note.audited_on, lang)} />
        <Outcome result={note.result} findings={note.findings} discharge={note.discharge} />
        <Row label={t('audit.facts.chainHead')} value={note.chain_head} mono />
      </dl>
      <section aria-labelledby="audit-auditors" className="text-body-medium flex flex-col gap-2">
        <h3 id="audit-auditors" className="text-title-medium">
          {t('audit.note.auditors')}
        </h3>
        <Signatures list={note.auditors ?? []} rights />
      </section>
      <Actions>
        <Button variant="outline" disabled={steps.busy || !online} onClick={() => void steps.print(() => api.auditReport(note.year))}>
          <FileText aria-hidden="true" />
          {t('audit.note.print')}
        </Button>
      </Actions>
    </article>
  );
}

/**
 * Moves the focus to the first field with an error once it is drawn; in a
 * group of options (Choice) to the chosen option, else the first.
 */
function focusFirstError(form: HTMLElement) {
  window.setTimeout(() => {
    const bad = form.querySelector<HTMLElement>('[aria-invalid="true"]');
    if (bad instanceof HTMLFieldSetElement) (bad.querySelector<HTMLElement>('input:checked') ?? bad.querySelector<HTMLElement>('input'))?.focus();
    else bad?.focus();
  }, 0);
}

function CreateForm({ a, steps }: { a: AuditData; steps: Steps }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const today = useMe().data?.today ?? '';
  const online = useOnline();
  const focus = useReturnFocus();
  const heading = useRef<HTMLHeadingElement>(null);
  const from = a.closing ? berlinDay(a.closing.closed_at) : '';
  const [form, setForm] = useState<DraftForm>({ auditedOn: today, result: '', findings: '', discharge: '', auditors: '2' });
  const [errors, setErrors] = useState<DraftErrors>({});
  const [asking, setAsking] = useState(false);
  const values = { year: a.year, keep: formatDay(`${a.year + 10}-12-31`, lang) };
  const set = (patch: Partial<DraftForm>) => {
    setForm((f) => ({ ...f, ...patch }));
    setErrors((e) => {
      const out = { ...e };
      for (const k of Object.keys(patch) as (keyof DraftForm)[]) delete out[k];
      return out;
    });
  };
  const err = (k: keyof DraftForm) => (errors[k] ? t(errors[k]!, { from: from ? formatDay(from, lang) : '', today: today ? formatDay(today, lang) : '', max: k === 'findings' ? MAX_FINDINGS : MAX_AUDITORS }) : undefined);

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const found = draftErrors(form, today, from);
    setErrors(found);
    if (Object.keys(found).length > 0) {
      focusFirstError(e.currentTarget);
      return;
    }
    const button = e.currentTarget.querySelector<HTMLElement>('button[type="submit"]');
    if (button) focus.remember(button);
    steps.clearError();
    setAsking(true);
  };
  const close = (restore = true) => {
    setAsking(false);
    if (restore) focus.restore(() => heading.current);
  };
  const create = () => {
    const body = {
      confirm: true as const,
      facts_sha256: a.facts_sha256,
      audited_on: form.auditedOn,
      result: form.result as AuditResult,
      discharge: form.discharge as Discharge,
      auditors_expected: Number(form.auditors),
      ...(form.result === 'FINDINGS' ? { findings: form.findings.trim() } : {}),
    };
    void steps.run(() => api.createAuditDraft(a.year, body), t('audit.create.done'), close);
  };
  const n = length(form.findings);

  return (
    <section aria-labelledby="audit-create" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="audit-create" ref={heading} tabIndex={-1} className="text-title-large outline-none">
          {t('audit.create.title')}
        </h2>
        <HelpLink href={`${HELP}#entwurf`} label={t('audit.draft.help')} />
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('audit.create.explain')}</p>
      <form noValidate onSubmit={submit} className="bg-surface-container-low border-outline-variant flex flex-col gap-4 rounded-medium border p-4">
        <Field label={t('audit.auditedOn')} hint={from ? t('audit.form.dayHint', { from: formatDay(from, lang) }) : undefined} error={err('auditedOn')}>
          <Input type="date" className="w-full max-w-56" min={from || undefined} max={today || undefined} value={form.auditedOn} onChange={(e) => set({ auditedOn: e.target.value })} />
        </Field>
        <Choice<AuditResult>
          legend={t('audit.result')}
          options={[
            { value: 'CLEAN', label: t('audit.resultChoice.CLEAN') },
            { value: 'FINDINGS', label: t('audit.resultChoice.FINDINGS') },
          ]}
          value={form.result}
          onChange={(v) => set({ result: v })}
          error={err('result')}
        />
        {form.result === 'FINDINGS' && (
          <div className="flex flex-col gap-1">
            <Field label={t('audit.findings')} hint={t('audit.form.findingsHint', values)} error={err('findings')}>
              <Textarea rows={6} autoComplete="off" value={form.findings} onChange={(e) => set({ findings: e.target.value })} />
            </Field>
            <p aria-live="polite" className={cn('text-body-small text-end tabular-nums', n > MAX_FINDINGS ? 'text-error' : 'text-on-surface-variant')}>
              {t('audit.counter', { n, max: MAX_FINDINGS })}
            </p>
          </div>
        )}
        <Choice<Discharge>
          legend={t('audit.discharge')}
          options={(['YES', 'NO', 'NONE'] as const).map((d) => ({ value: d, label: t(`audit.dischargeChoice.${d}`), hint: t(`audit.dischargeName.${d}`) }))}
          value={form.discharge}
          onChange={(v) => set({ discharge: v })}
          error={err('discharge')}
        />
        <Field label={t('audit.form.auditors')} hint={t('audit.form.auditorsHint')} error={err('auditors')}>
          <Input type="number" inputMode="numeric" className="max-w-24" min={1} max={MAX_AUDITORS} value={form.auditors} onChange={(e) => set({ auditors: e.target.value })} />
        </Field>
        <Actions>
          <Button type="submit" disabled={steps.busy || !online}>
            {t('audit.create.button')}
          </Button>
        </Actions>
      </form>
      <ConfirmDialog
        open={asking}
        title={t('audit.create.confirmTitle', values)}
        text={t('audit.create.confirmText')}
        confirm={t('audit.create.confirm')}
        tone="default"
        busy={steps.busy}
        hold
        onCancel={() => {
          steps.clearError();
          close();
        }}
        onConfirm={create}
      >
        <ul className="text-body-medium mb-6 flex list-disc flex-col gap-2 ps-5">
          <li>{t('audit.create.fixed')}</li>
          <li>{t('audit.create.kept')}</li>
        </ul>
        {steps.error !== null && asking && (
          <div className="mb-4">
            <ChangeError error={steps.error} context="audit" />
          </div>
        )}
      </ConfirmDialog>
    </section>
  );
}
