import { useQueryClient } from '@tanstack/react-query';
import { BadgeCheck, CircleCheck, Pencil, Printer } from 'lucide-react';
import { type ReactNode, useId, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { Skeleton } from '@vereinos/ui/components/skeleton';
import { cn } from '@vereinos/ui/lib/utils';
import { keys, useBudget, useBudgets, useCategories, useMe, useYears } from '@/api/hooks';
import { StatusBanners } from '@/components/banners';
import { Check } from '@/components/check';
import { Choice } from '@/components/choice';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Field } from '@/components/field';
import { FormDialog } from '@/components/form-dialog';
import { Message } from '@/components/message';
import { HelpLink, PageHeader } from '@/components/page';
import { ClubName, PrintedAt } from '@/components/print-head';
import { ChangeError, Empty, ErrorView, Loading } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import { formatDay, isDay } from '@/lib/format';
import { BUDGET_HELP } from '@/lib/help';
import { centsText, formatCents, formatSigned, withoutGrouping } from '@/lib/money';
import { categoryName } from '@/lib/names';
import { useReturnFocus } from '@/lib/return-focus';
import { usePermissions } from '@/lib/rights';
import { amountKeyboard, parseOpening } from '@/lib/setup';
import { useWide } from '@/lib/wide';
import {
  type Area,
  AREAS,
  type Budget,
  BUDGET_BODIES,
  type BudgetBody,
  type BudgetDetail,
  type BudgetLine,
  type BudgetLineInput,
  type Budgets,
  type Category,
  isArea,
} from '@/types';

const HELP = BUDGET_HELP;
/** The longest reference of a decision (store.MaxAdoptedRef). */
export const MAX_REF = 200;
/** The most versions of a year (store.MaxBudgetVersions). */
export const MAX_VERSIONS = 20;
/** The most lines of a version (store.MaxBudgetLines). */
export const MAX_LINES = 300;

const DIRS = ['IN', 'OUT'] as const;
type Dir = (typeof DIRS)[number];

/** The year after the last fiscal year, not opened yet, whose budget may be drawn up already; null without years. */
export function nextBudgetYear(years: readonly { year: number }[]): number | null {
  return years.length > 0 ? Math.max(...years.map((y) => y.year)) + 1 : null;
}

/**
 * The year /budget shows: the asked one if it is a fiscal year or the next
 * one, else this year if it is a fiscal year, else the youngest; never the
 * next year unasked; null without years.
 */
export function budgetYear(years: readonly { year: number }[], asked: number | null, thisYear: number): number | null {
  if (asked !== null && (years.some((y) => y.year === asked) || asked === nextBudgetYear(years))) return asked;
  if (years.some((y) => y.year === thisYear)) return thisYear;
  return years.length > 0 ? Math.max(...years.map((y) => y.year)) : null;
}

/**
 * The version the page shows: the asked number if there is one, else the
 * draft, else the valid one (current); null without versions.
 */
export function shownVersion(list: readonly Budget[], current: string | null, asked: number | null): Budget | null {
  return (asked !== null ? list.find((b) => b.version === asked) : undefined) ?? list.find((b) => b.state === 'DRAFT') ?? list.find((b) => b.id === current) ?? null;
}

/** What the line dialog holds, as typed. */
export interface LineForm {
  categoryId: string;
  area: Area | '';
  direction: Dir | '';
  amount: string;
}

export type LineErrors = Partial<Record<keyof LineForm, string>>;

/**
 * Checks a line as the server would, without sending: a category, an
 * area, a direction, an amount above 0 and no key (category, area,
 * direction) twice among others (the other lines); the amount may carry
 * the grouping of lang. The i18n keys of what is wrong; the line when all
 * is well.
 */
export function checkLine(f: LineForm, others: readonly BudgetLineInput[], lang: string): { errors: LineErrors } | { line: BudgetLineInput } {
  const errors: LineErrors = {};
  if (!f.categoryId) errors.categoryId = 'form.categoryMissing';
  if (!f.area) errors.area = 'form.areaMissing';
  if (!f.direction) errors.direction = 'budget.form.directionMissing';
  let cents = 0;
  const p = parseOpening(withoutGrouping(f.amount, lang), 'BANK');
  if ('error' in p) errors.amount = p.error === 'accounts.form.openingTooLarge' ? 'budget.form.amountTooLarge' : p.error;
  else if (p.cents <= 0) errors.amount = 'form.amountZero';
  else cents = p.cents;
  if (!errors.categoryId && !errors.area && !errors.direction && others.some((l) => l.category_id === f.categoryId && l.area === f.area && l.direction === f.direction)) {
    errors.categoryId = 'budget.form.duplicate';
  }
  if (Object.keys(errors).length > 0) return { errors };
  return { line: { category_id: f.categoryId, area: f.area as Area, direction: f.direction as Dir, amount_cents: cents } };
}

/** What the adopt dialog holds, as typed. */
export interface AdoptForm {
  day: string;
  body: BudgetBody | '';
  ref: string;
  confirmed: boolean;
}

export type AdoptErrors = Partial<Record<'day' | 'body' | 'ref', string>>;

/** Checks a decision as the server would: a day from January 1st of the year before year to today, a body, a reference of at most MAX_REF characters. */
export function adoptErrors(f: AdoptForm, year: number, today: string): AdoptErrors {
  const out: AdoptErrors = {};
  if (!isDay(f.day)) out.day = 'form.dayInvalid';
  else if (f.day < `${year - 1}-01-01`) out.day = 'budget.adopt.dayEarly';
  else if (today && f.day > today) out.day = 'form.dayFuture';
  if (!f.body) out.body = 'budget.adopt.bodyMissing';
  if ([...f.ref.trim()].length > MAX_REF) out.ref = 'budget.adopt.refLong';
  return out;
}

const asInput = (l: BudgetLine): BudgetLineInput => ({ category_id: l.category_id, area: l.area, direction: l.direction, amount_cents: l.amount_cents });

type LineKey = Pick<BudgetLine, 'category_id' | 'area' | 'direction'>;
const sameLine = (a: LineKey, b: LineKey) => a.category_id === b.category_id && a.area === b.area && a.direction === b.direction;

/**
 * The lines after a change of line (null: a new one) to next (null: removed),
 * on the lines loaded last. The line counts by its key (category, area,
 * direction), not by its place, so a reload while the dialog was open
 * cannot hit another line; one gone meanwhile stays gone on remove and
 * comes back on change, as the person saved it.
 */
export function changedLines(lines: readonly BudgetLine[], line: LineKey | null, next: BudgetLineInput | null): BudgetLineInput[] {
  const out = lines.map(asInput);
  const at = line ? out.findIndex((l) => sameLine(l, line)) : -1;
  if (next === null) return at < 0 ? out : out.filter((_, i) => i !== at);
  if (at < 0) return [...out, next];
  out[at] = next;
  return out;
}

/**
 * The budget of a fiscal year (/budget?year=…&version=…, finanzen.lesen,
 * closed to a sub cash box): its versions, the one chosen with its lines
 * by area to read and print, and with finanzen.abschliessen the draft to
 * fill line by line, adopt or discard, and a supplement after a decision.
 * Every confirmed dialog saves at once; only the server decides.
 */
export function BudgetPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  const [params, setParams] = useSearchParams();
  const years = useYears();
  const list = useMemo(() => years.data ?? [], [years.data]);
  const asked = /^\d{4}$/.test(params.get('year') ?? '') ? Number(params.get('year')) : null;
  const version = /^\d{1,2}$/.test(params.get('version') ?? '') ? Number(params.get('version')) : null;
  const year = budgetYear(list, asked, new Date().getFullYear());
  const [message, setMessage] = useState<string | null>(null);
  // A new version replaces the buttons that made it: its message takes the focus.
  const [focusMessage, setFocusMessage] = useState(false);
  const say = (m: string | null, focus = false) => {
    setMessage(m);
    setFocusMessage(focus);
  };

  const header = <PageHeader title={year === null ? t('budget.title') : t('budget.titleYear', { year })} help={`${HELP}#aufstellen`} />;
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
  const closed = list.find((y) => y.year === year)?.state === 'CLOSED';
  const next = nextBudgetYear(list);
  const choose = (v: number | null) => {
    const next = new URLSearchParams({ year: String(year) });
    if (v !== null) next.set('version', String(v));
    setParams(next, { replace: true });
  };
  return (
    <>
      <ClubName />
      {header}
      <StatusBanners />
      {/* The width on the box, not the field: the arrow of Select stands at the end of its wrapper. */}
      <div className="flex max-w-80 flex-col gap-1.5 print:hidden">
        <label htmlFor="budget-year" className="text-label-large">
          {t('budget.year')}
        </label>
        <Select
          id="budget-year"
          value={String(year)}
          onChange={(e) => {
            say(null);
            setParams(new URLSearchParams({ year: e.target.value }), { replace: true });
          }}
        >
          {next !== null && <option value={next}>{t('budget.yearNotOpened', { year: next })}</option>}
          {[...list].reverse().map((y) => (
            <option key={y.year} value={y.year}>
              {y.year}
            </option>
          ))}
        </Select>
      </div>
      <p className="text-body-medium text-on-surface-variant print:hidden">{t('budget.intro')}</p>
      {closed && (
        <Alert role="status" className="print:hidden">
          <AlertDescription>{t('budget.closedNote', { year })}</AlertDescription>
        </Alert>
      )}
      {year === next && (
        <Alert role="status" className="print:hidden">
          <AlertDescription>{t('budget.notOpenedNote', { year })}</AlertDescription>
        </Alert>
      )}
      <div className="print:hidden">
        <Message text={message} focus={focusMessage} />
      </div>
      <YearBudget key={year} year={year} hasPrev={list.some((y) => y.year === year - 1)} version={version} choose={choose} onMessage={say} />
    </>
  );
}

/**
 * Loads the versions and every version shown again, except a version just
 * discarded (gone): its query is still mounted until the list arrives and
 * would only answer 404.
 */
function useRefresh(gone: { current: string | null }) {
  const qc = useQueryClient();
  return async () => {
    const id = gone.current;
    gone.current = null;
    if (id) {
      qc.setQueriesData<Budgets>({ queryKey: ['budgets', 'year'] }, (old) => old && { ...old, budgets: old.budgets.filter((v) => v.id !== id) });
      qc.removeQueries({ queryKey: keys.budget(id), exact: true });
    }
    await qc.invalidateQueries({ queryKey: keys.budgets, predicate: (q) => id === null || q.queryKey[2] !== id });
  };
}

/** A call of the server whose answer the page does not need. */
type Call = { (): Promise<unknown> };
/**
 * Sends a call and says done once it worked, then runs after; false after
 * a 409, whose text depends on context (errorKey, "budget" by default).
 * focus moves the focus to the message of done.
 */
type Run = { (call: Call, done: string, opts?: { after?: () => void; context?: string; focus?: boolean }): Promise<boolean> };

/**
 * The valid version of the year before as the empty year offers to copy it
 * (F5-iv), only with finanzen.abschliessen and when that year is a fiscal
 * year: pending while it loads, null without one; an error counts as none.
 */
function usePrevious(year: number, enabled: boolean): { pending: true } | { pending: false; b: BudgetDetail | null } {
  const list = useBudgets(enabled ? year - 1 : null);
  const current = list.data?.current ?? null;
  const detail = useBudget(enabled ? current : null);
  if (!enabled || list.isError || (list.isSuccess && current === null) || detail.isError) return { pending: false, b: null };
  if (list.isPending || detail.isPending) return { pending: true };
  return { pending: false, b: detail.data };
}

function YearBudget({
  year,
  hasPrev,
  version,
  choose,
  onMessage,
}: {
  year: number;
  hasPrev: boolean;
  version: number | null;
  choose: (v: number | null) => void;
  onMessage: (m: string | null, focus?: boolean) => void;
}) {
  const { t } = useTranslation();
  const may = usePermissions();
  const budgets = useBudgets(year);
  const gone = useRef<string | null>(null);
  const refresh = useRefresh(gone);
  const [busy, setBusy] = useState(false);
  const [pageError, setPageError] = useState<unknown>(null);
  const [errorContext, setErrorContext] = useState('budget');
  const sending = useRef(false);
  const data = budgets.data;
  const shown = data ? shownVersion(data.budgets, data.current, version) : null;
  const detail = useBudget(shown?.id ?? null);
  const previous = usePrevious(year, may.close && hasPrev && data?.budgets.length === 0);
  const source = previous.pending ? null : previous.b;

  /**
   * Sends call once at a time. A 409 means the page no longer shows the
   * server's state: it loads anew and the error stands on the page, so
   * nothing is sent again unseen; the caller closes its dialog then (false).
   */
  const run: Run = async (call, done, { after, context = 'budget', focus = false } = {}) => {
    if (sending.current) return false;
    sending.current = true;
    setBusy(true);
    setPageError(null);
    setErrorContext(context);
    onMessage(null);
    try {
      await call();
      onMessage(done, focus);
      after?.();
      await refresh();
      return true;
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) {
        setPageError(e);
        await refresh();
        return false;
      }
      throw e;
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };

  if (budgets.isPending) return <Loading />;
  if (budgets.isError) return <ErrorView error={budgets.error} retry={() => void budgets.refetch()} />;
  const list = budgets.data.budgets;
  const draft = list.find((b) => b.state === 'DRAFT') ?? null;
  const adopted = list.some((b) => b.state === 'ADOPTED');
  const full = list.length >= MAX_VERSIONS;
  const create = () => {
    void run(
      () => api.createBudget(year),
      t(adopted ? 'budget.supplement.done' : 'budget.create.done', { year, n: (list.at(-1)?.version ?? 0) + 1 }),
      { after: () => choose(null), focus: true },
    ).catch((e: unknown) => setPageError(e));
  };
  const copy = (prev: BudgetDetail) => {
    void run(() => api.createBudget(year, prev.id), t('budget.copy.done', { prev: year - 1 }), { after: () => choose(null), context: 'budgetCopy', focus: true }).catch(
      (e: unknown) => setPageError(e),
    );
  };

  return (
    <div className="flex flex-col gap-6">
      <ChangeError error={pageError} context={errorContext} />
      {list.length === 0 ? (
        <Empty title={t('budget.emptyTitle', { year })} text={t('budget.emptyText')}>
          {!may.close ? null : previous.pending ? (
            <OfferPlaceholder />
          ) : source ? (
            <CopyOffer prev={source} busy={busy} onCopy={() => copy(source)} onEmpty={create} />
          ) : (
            <Button disabled={busy} onClick={create}>
              {t('budget.create.button')}
            </Button>
          )}
          {!may.close && <p className="text-body-medium text-on-surface-variant">{t('budget.mayNot')}</p>}
          <HelpLink href={`${HELP}#aufstellen`} label={t('budget.create.help')} className="-ms-3" />
        </Empty>
      ) : (
        <Versions list={list} current={budgets.data.current} shown={shown} year={year}>
          {may.close && !draft && adopted && !full && (
            <div className="flex flex-col items-start gap-1">
              <Button variant="outline" disabled={busy} onClick={create}>
                {t('budget.supplement.button')}
              </Button>
              <p className="text-body-medium text-on-surface-variant">{t('budget.supplement.text')}</p>
              <HelpLink href={`${HELP}#nachtrag`} label={t('budget.supplement.help')} className="-ms-3" />
            </div>
          )}
          {may.close && !draft && full && <p className="text-body-medium text-on-surface-variant">{t('budget.full', { max: MAX_VERSIONS })}</p>}
        </Versions>
      )}
      {shown &&
        (detail.isPending ? (
          <Loading />
        ) : detail.isError ? (
          <ErrorView error={detail.error} retry={() => void detail.refetch()} />
        ) : (
          <VersionView
            key={detail.data.id}
            b={detail.data}
            current={budgets.data.current === detail.data.id}
            busy={busy}
            run={run}
            onDiscarded={(id) => {
              gone.current = id;
              choose(null);
            }}
            onPageError={setPageError}
          />
        ))}
    </div>
  );
}

/** CopyOffer while the year before loads: its two buttons and the line between, so nothing jumps once it is there. */
function OfferPlaceholder() {
  const { t } = useTranslation();
  return (
    <div data-offer-placeholder="" className="flex w-full flex-col items-stretch gap-4 medium:items-start">
      <p role="status" className="sr-only">
        {t('state.loading')}
      </p>
      <div className="flex flex-col items-stretch gap-1 medium:items-start">
        <Skeleton className="h-12 w-full medium:w-72" />
        <Skeleton className="my-0.5 h-4 w-full medium:w-96" />
      </div>
      <Skeleton className="h-12 w-full medium:w-40" />
    </div>
  );
}

/**
 * The two ways to begin an empty year when the year before has a valid
 * version: its copy first, with what it holds, then an empty draft. On a
 * narrow screen the buttons stand one below the other.
 */
function CopyOffer({ prev, busy, onCopy, onEmpty }: { prev: BudgetDetail; busy: boolean; onCopy: () => void; onEmpty: () => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const id = useId();
  return (
    <div className="flex w-full flex-col items-stretch gap-4 medium:items-start">
      <div className="flex flex-col items-stretch gap-1 medium:items-start">
        <Button aria-describedby={id} disabled={busy} onClick={onCopy}>
          {t('budget.copy.button', { prev: prev.year })}
        </Button>
        <p id={id} className="text-body-medium text-on-surface-variant break-words">
          {t('budget.copy.summary', {
            v: prev.version,
            date: prev.adopted_on ? formatDay(prev.adopted_on, lang) : '',
            count: prev.lines.length,
            in: formatCents(prev.in_cents, lang),
            out: formatCents(prev.out_cents, lang),
          })}
        </p>
      </div>
      <Button variant="outline" disabled={busy} onClick={onEmpty}>
        {t('budget.copy.empty')}
      </Button>
    </div>
  );
}

/** The state of a version as word and sign: "Entwurf", "beschlossen", "gültig". */
function StateLabel({ b, current }: { b: Budget; current: boolean }) {
  const { t } = useTranslation();
  const state = b.state === 'DRAFT' ? 'draft' : current ? 'current' : 'adopted';
  const Icon = state === 'draft' ? Pencil : state === 'current' ? BadgeCheck : CircleCheck;
  return (
    <span data-state={state} className={cn('text-label-large inline-flex items-center gap-1.5', state === 'current' && 'text-primary')}>
      <Icon aria-hidden="true" className="size-4 shrink-0" />
      {t(`budget.state.${state}`)}
    </span>
  );
}

/** The decision of a version: day, body and reference. */
function Decision({ b }: { b: Budget }) {
  const { t, i18n } = useTranslation();
  if (b.state !== 'ADOPTED' || !b.adopted_on) return null;
  return (
    <>
      <Row label={t('budget.adoptedOn')} value={formatDay(b.adopted_on, i18n.language)} />
      {b.adopted_body && <Row label={t('budget.adoptedBody')} value={t(`budget.body.${b.adopted_body}`, { defaultValue: b.adopted_body })} />}
      {b.adopted_ref && <Row label={t('budget.adoptedRef')} value={b.adopted_ref} />}
    </>
  );
}

function Versions({ list, current, shown, year, children }: { list: Budget[]; current: string | null; shown: Budget | null; year: number; children: ReactNode }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  return (
    <section aria-labelledby="budget-versions" className="flex flex-col gap-3 print:hidden">
      <h2 id="budget-versions" className="text-title-large">
        {t('budget.versions')}
      </h2>
      <ul className="grid gap-3 md:grid-cols-2">
        {[...list].reverse().map((b) => {
          const chosen = b.id === shown?.id;
          return (
            <li
              key={b.id}
              data-version={b.version}
              className={cn('bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4', chosen && 'border-primary border-s-8')}
            >
              <div className="flex flex-wrap items-center justify-between gap-x-3">
                <Link
                  to={`/budget?year=${year}&version=${b.version}`}
                  replace
                  aria-current={chosen ? 'true' : undefined}
                  aria-label={t('budget.showVersion', { n: b.version })}
                  className="text-title-medium text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring"
                >
                  {t('budget.version', { n: b.version })}
                </Link>
                <StateLabel b={b} current={b.id === current} />
              </div>
              {chosen && <p className="text-label-large text-primary">{t('budget.shownMark')}</p>}
              <dl className="text-body-medium flex flex-col gap-1">
                <Decision b={b} />
                <Row label={t('budget.in')} value={formatCents(b.in_cents, lang)} amount />
                <Row label={t('budget.out')} value={formatCents(b.out_cents, lang)} amount />
                <Row label={t('budget.balance')} value={formatSigned(b.in_cents - b.out_cents, lang)} amount strong />
              </dl>
            </li>
          );
        })}
      </ul>
      {children}
    </section>
  );
}

/** A label and its value, the value at the end; an amount never breaks. */
function Row({ label, value, strong, amount }: { label: string; value: ReactNode; strong?: boolean; amount?: boolean }) {
  return (
    <div className={cn('flex flex-wrap justify-between gap-x-3', strong && 'text-title-small')}>
      <dt className={strong ? undefined : 'text-on-surface-variant'}>{label}</dt>
      <dd className={cn('ms-auto min-w-0 text-end tabular-nums', amount ? 'whitespace-nowrap' : 'break-words')}>{value}</dd>
    </div>
  );
}

/** What the page does with a line: add one, change or remove it. */
type LineAction = { kind: 'add' } | { kind: 'edit'; line: BudgetLine } | { kind: 'remove'; line: BudgetLine };

function VersionView({
  b,
  current,
  busy,
  run,
  onDiscarded,
  onPageError,
}: {
  b: BudgetDetail;
  current: boolean;
  busy: boolean;
  run: Run;
  onDiscarded: (id: string) => void;
  onPageError: (e: unknown) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const focus = useReturnFocus();
  const heading = useRef<HTMLHeadingElement>(null);
  const editable = may.close && b.state === 'DRAFT';
  const [action, setAction] = useState<LineAction | null>(null);
  const [adopting, setAdopting] = useState(false);
  const [discarding, setDiscarding] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const values = { year: b.year, n: b.version };
  const categories = useCategories();
  const inactive = useMemo(() => new Set((categories.data ?? []).filter((c) => !c.active).map((c) => c.id)), [categories.data]);

  const open = (from: HTMLElement, then: () => void) => {
    focus.remember(from);
    setError(null);
    then();
  };
  const closeAll = () => {
    setAction(null);
    setAdopting(false);
    setDiscarding(false);
    setError(null);
  };
  const cancel = () => {
    closeAll();
    focus.restore(() => heading.current);
  };
  // After a discard this part is gone: the heading of the page.
  const pageHeading = () => heading.current ?? document.querySelector('#main h1');
  /** Sends from a dialog: it closes once it worked or on a 409, the error of anything else stays in it. */
  const send = async (call: Call, done: string, after?: () => void, context?: string) => {
    setError(null);
    try {
      await run(call, done, { after, context });
      closeAll();
      focus.restore(pageHeading);
    } catch (e) {
      setError(e);
    }
  };
  /** seen is the lines_sha256 of the version lines were built from; a draft changed since is refused (409). */
  const save = (lines: BudgetLineInput[], seen: string, done: string) =>
    void send(() => api.putBudgetLines(b.id, lines, seen), done, undefined, 'budgetLines');

  const byArea = AREAS.map((area) => ({
    area,
    sum: b.areas.find((s) => s.area === area) ?? { area, in_cents: 0, out_cents: 0 },
    dirs: DIRS.map((dir) => ({
      dir,
      lines: b.lines
        .filter((l) => l.area === area && l.direction === dir)
        .sort((x, y) => x.key.localeCompare(y.key)),
    })).filter((d) => d.lines.length > 0),
  })).filter((a) => a.dirs.length > 0);

  const removing = action?.kind === 'remove' ? action.line : undefined;
  return (
    <section aria-labelledby="budget-shown" data-print-budget="" className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="budget-shown" ref={heading} tabIndex={-1} className="text-title-large outline-none">
          <span className="hidden print:inline">{t('budget.printTitle', values)}</span>
          <span className="print:hidden">{t('budget.version', values)}</span>
        </h2>
        <StateLabel b={b} current={current} />
      </div>
      <dl className="text-body-medium flex flex-col gap-1">
        <Row label={t('budget.stateLabel')} value={t(`budget.stateLong.${b.state === 'DRAFT' ? 'draft' : current ? 'current' : 'adopted'}`, values)} />
        <Decision b={b} />
      </dl>
      <PrintedAt />

      {editable && (
        <div className="flex flex-col items-stretch gap-2 medium:flex-row medium:flex-wrap medium:items-center print:hidden">
          <Button disabled={busy || b.lines.length >= MAX_LINES} onClick={(e) => open(e.currentTarget, () => setAction({ kind: 'add' }))}>
            {t('budget.line.add')}
          </Button>
          {b.lines.length > 0 && (
            <Button variant="outline" disabled={busy} onClick={(e) => open(e.currentTarget, () => setAdopting(true))}>
              {t('budget.adopt.button')}
            </Button>
          )}
          {b.lines.length > 0 && <HelpLink href={`${HELP}#beschluss`} label={t('budget.adopt.help')} className="-ms-3 self-start medium:self-center" />}
          <Button variant="outline" disabled={busy} onClick={(e) => open(e.currentTarget, () => setDiscarding(true))}>
            {t('budget.discard.button')}
          </Button>
        </div>
      )}
      {editable && b.lines.length >= MAX_LINES && <p className="text-body-medium text-on-surface-variant print:hidden">{t('budget.line.full', { max: MAX_LINES })}</p>}

      {byArea.length === 0 ? (
        <Empty title={t('budget.noLines')} text={editable ? t('budget.noLinesText') : undefined} />
      ) : (
        byArea.map(({ area, sum, dirs }) => (
          <AreaBlock key={area} area={area} sum={sum}>
            {dirs.map(({ dir, lines }) => (
              <LineList
                key={dir}
                area={area}
                dir={dir}
                lines={lines}
                inactive={inactive}
                editable={editable}
                busy={busy}
                onEdit={(line, from) => open(from, () => setAction({ kind: 'edit', line }))}
                onRemove={(line, from) => open(from, () => setAction({ kind: 'remove', line }))}
              />
            ))}
          </AreaBlock>
        ))
      )}
      <section aria-labelledby="budget-total" className="bg-surface-container border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
        <h3 id="budget-total" className="text-title-medium">
          {t('budget.total')}
        </h3>
        <dl className="text-body-medium flex flex-col gap-1">
          <Row label={t('budget.in')} value={formatCents(b.in_cents, lang)} amount />
          <Row label={t('budget.out')} value={formatCents(b.out_cents, lang)} amount />
          <Row label={t('budget.balance')} value={formatSigned(b.in_cents - b.out_cents, lang)} amount strong />
        </dl>
      </section>
      <div className="flex flex-col items-stretch gap-2 medium:flex-row medium:items-center print:hidden">
        <Button variant="outline" onClick={() => window.print()}>
          <Printer aria-hidden="true" />
          {t('budget.print')}
        </Button>
        <HelpLink href={`${HELP}#drucken`} label={t('budget.printHelp')} className="-ms-3 self-start" />
      </div>

      {editable && (action?.kind === 'add' || action?.kind === 'edit') && (
        <LineDialog
          b={b}
          editing={action.kind === 'edit' ? action.line : null}
          busy={busy}
          error={error}
          onClose={cancel}
          onSave={(lines, seen, done) => save(lines, seen, done)}
        />
      )}
      <ConfirmDialog
        open={removing !== undefined}
        title={t('budget.line.removeTitle')}
        text={removing ? t('budget.line.removeText', { name: categoryName(removing, lang), area: t(`area.name.${removing.area}`), amount: formatCents(removing.amount_cents, lang) }) : ''}
        confirm={t('budget.line.remove')}
        busy={busy}
        hold
        onCancel={cancel}
        onConfirm={() => {
          if (action?.kind !== 'remove') return;
          save(changedLines(b.lines, action.line, null), b.lines_sha256, t('budget.line.removed'));
        }}
      >
        {error !== null && action?.kind === 'remove' && (
          <div className="mb-4">
            <ChangeError error={error} context="budget" />
          </div>
        )}
      </ConfirmDialog>
      {editable && adopting && (
        <AdoptDialog
          b={b}
          busy={busy}
          error={error}
          onClose={cancel}
          onAdopt={(body) => void send(() => api.adoptBudget(b.id, body), t('budget.adopt.done', values))}
        />
      )}
      <ConfirmDialog
        open={discarding}
        title={t('budget.discard.title', values)}
        text={t('budget.discard.text', values)}
        confirm={t('budget.discard.confirm')}
        busy={busy}
        hold
        onCancel={cancel}
        onConfirm={() =>
          void send(
            () => api.discardBudget(b.id),
            t('budget.discard.done', values),
            () => {
              onPageError(null);
              onDiscarded(b.id);
            },
          )
        }
      >
        {error !== null && discarding && (
          <div className="mb-4">
            <ChangeError error={error} context="budget" />
          </div>
        )}
      </ConfirmDialog>
    </section>
  );
}

function AreaBlock({ area, sum, children }: { area: Area; sum: { in_cents: number; out_cents: number }; children: ReactNode }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const id = useId();
  return (
    <section aria-labelledby={id} data-area={area} className="flex flex-col gap-3">
      <h3 id={id} className="text-title-medium">
        {t(`area.name.${area}`)}
      </h3>
      {children}
      <dl className="text-body-medium border-outline-variant flex flex-col gap-1 border-t pt-2">
        <Row label={t('budget.areaIn')} value={formatCents(sum.in_cents, lang)} amount />
        <Row label={t('budget.areaOut')} value={formatCents(sum.out_cents, lang)} amount />
        <Row label={t('budget.areaBalance')} value={formatSigned(sum.in_cents - sum.out_cents, lang)} amount strong />
      </dl>
    </section>
  );
}

/** The lines of an area and direction: cards up to medium, a table from there. */
function LineList({
  area,
  dir,
  lines,
  inactive,
  editable,
  busy,
  onEdit,
  onRemove,
}: {
  area: Area;
  dir: Dir;
  lines: BudgetLine[];
  inactive: ReadonlySet<string>;
  editable: boolean;
  busy: boolean;
  onEdit: (line: BudgetLine, from: HTMLElement) => void;
  onRemove: (line: BudgetLine, from: HTMLElement) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const wide = useWide();
  const title = t(dir === 'IN' ? 'budget.in' : 'budget.out');
  const label = (l: BudgetLine) => ({ name: categoryName(l, lang), area: t(`area.name.${area}`), direction: t(`form.kindName.${dir}`) });
  // A category deactivated since: the line stays (a copy of the year before keeps it) and says so, to be found and removed.
  const mark = (l: BudgetLine) =>
    inactive.has(l.category_id) && (
      <Badge variant="outline" data-inactive="" className="ms-2 align-middle">
        {t('categories.mark.inactive')}
      </Badge>
    );
  const actions = (l: BudgetLine) =>
    editable && (
      <div className="flex flex-wrap gap-2 print:hidden">
        <Button variant="outline" disabled={busy} aria-label={t('budget.line.editLabel', label(l))} onClick={(e) => onEdit(l, e.currentTarget)}>
          {t('action.edit')}
        </Button>
        <Button variant="outline" disabled={busy} aria-label={t('budget.line.removeLabel', label(l))} onClick={(e) => onRemove(l, e.currentTarget)}>
          {t('budget.line.remove')}
        </Button>
      </div>
    );
  if (wide) {
    return (
      // Fixed shares, the same in both tables of an area, so the columns of income and expenses line up; on paper the browser lays out.
      // Below 1280 px the side columns are narrower and the buttons stack, so a long category name keeps room.
      <table className="text-body-medium w-full table-fixed border-collapse print:table-auto">
        <caption className="text-title-small text-start">{title}</caption>
        <colgroup>
          <col className="w-28 xl:w-1/5 print:w-auto" />
          <col />
          <col className="w-40 xl:w-44 print:w-auto" />
          {editable && <col className="w-40 xl:w-64 print:hidden" />}
        </colgroup>
        <thead>
          <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
            <th scope="col" className="p-2 text-start">
              {t('budget.col.key')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('budget.col.category')}
            </th>
            <th scope="col" className="p-2 text-end">
              {t('budget.col.amount')}
            </th>
            {editable && (
              <th scope="col" className="p-2 print:hidden">
                <span className="sr-only">{t('budget.col.actions')}</span>
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {lines.map((l) => (
            <tr key={`${l.category_id}-${l.area}-${l.direction}`} data-line={l.key} className="border-outline-variant border-b align-top">
              <td className="p-2 font-mono break-all">{l.key}</td>
              <td className="p-2 break-words">
                {categoryName(l, lang)}
                {mark(l)}
              </td>
              <td className="p-2 text-end whitespace-nowrap tabular-nums">{formatCents(l.amount_cents, lang)}</td>
              {editable && <td className="p-2 print:hidden">{actions(l)}</td>}
            </tr>
          ))}
        </tbody>
      </table>
    );
  }
  return (
    <div className="flex flex-col gap-2">
      <h4 className="text-title-small">{title}</h4>
      <ul className="flex flex-col gap-2">
        {lines.map((l) => (
          <li key={`${l.category_id}-${l.area}-${l.direction}`} data-line={l.key} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-3">
            <div className="flex items-start justify-between gap-3">
              <div className="flex min-w-0 flex-col">
                <span className="text-body-large break-words">
                  {categoryName(l, lang)}
                  {mark(l)}
                </span>
                <span className="text-body-small text-on-surface-variant font-mono break-all">{l.key}</span>
              </div>
              <span className="text-body-large whitespace-nowrap tabular-nums">{formatCents(l.amount_cents, lang)}</span>
            </div>
            {actions(l)}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** The categories a line may name: every active one and the inactive ones the version names already, by key. */
export function lineCategories(all: readonly Category[], lines: readonly Pick<BudgetLine, 'category_id'>[]): Category[] {
  return all.filter((c) => c.active || lines.some((l) => l.category_id === c.id)).sort((a, b) => a.key.localeCompare(b.key));
}

function LineDialog({
  b,
  editing,
  busy,
  error,
  onClose,
  onSave,
}: {
  b: BudgetDetail;
  editing: BudgetLine | null;
  busy: boolean;
  error: unknown;
  onClose: () => void;
  onSave: (lines: BudgetLineInput[], seen: string, done: string) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const categories = useCategories();
  const [form, setForm] = useState<LineForm>(() =>
    editing
      ? { categoryId: editing.category_id, area: editing.area, direction: editing.direction, amount: centsText(editing.amount_cents, lang) }
      : { categoryId: '', area: '', direction: '', amount: '' },
  );
  const [errors, setErrors] = useState<LineErrors>({});
  const options = lineCategories(categories.data ?? [], b.lines);
  const category = options.find((c) => c.id === form.categoryId);
  const set = (patch: Partial<LineForm>) => {
    setForm((f) => ({ ...f, ...patch }));
    setErrors((e) => {
      const next = { ...e };
      for (const k of Object.keys(patch) as (keyof LineForm)[]) delete next[k];
      if (patch.area !== undefined || patch.direction !== undefined) delete next.categoryId;
      return next;
    });
  };
  const pick = (id: string) => {
    const c = options.find((x) => x.id === id);
    if (!c) return set({ categoryId: '' });
    set({ categoryId: id, area: c.default_area, direction: c.direction === 'BOTH' ? '' : c.direction });
  };
  const submit = () => {
    const checked = checkLine(form, changedLines(b.lines, editing, null), lang);
    if ('errors' in checked) {
      setErrors(checked.errors);
      return;
    }
    onSave(changedLines(b.lines, editing, checked.line), b.lines_sha256, t(editing ? 'budget.line.changed' : 'budget.line.added', { name: category ? categoryName(category, lang) : '' }));
  };
  const err = (k: keyof LineForm) => (errors[k] ? t(errors[k]!) : undefined);
  return (
    <FormDialog
      open
      title={t(editing ? 'budget.line.editTitle' : 'budget.line.addTitle', { n: b.version })}
      submit={t('action.save')}
      busy={busy || categories.isPending}
      error={error ?? (categories.isError ? categories.error : null)}
      errorContext="budget"
      hold
      onSubmit={submit}
      onClose={onClose}
    >
      <Field label={t('form.category')} error={err('categoryId')}>
        <Select value={form.categoryId} onChange={(e) => pick(e.target.value)}>
          <option value="">{t('form.categoryChoose')}</option>
          {options.map((c) => (
            <option key={c.id} value={c.id}>
              {t(c.active ? 'budget.form.categoryOption' : 'budget.form.categoryInactive', { key: c.key, name: categoryName(c, lang) })}
            </option>
          ))}
        </Select>
      </Field>
      <Field label={t('budget.form.area')} hint={category ? t('budget.form.areaHint', { area: t(`area.name.${category.default_area}`) }) : undefined} error={err('area')}>
        <Select value={form.area} onChange={(e) => (isArea(e.target.value) ? set({ area: e.target.value }) : undefined)}>
          <option value="" disabled>
            {t('area.choose')}
          </option>
          {AREAS.map((a) => (
            <option key={a} value={a}>
              {t(`area.name.${a}`)}
            </option>
          ))}
        </Select>
      </Field>
      {category?.direction === 'BOTH' ? (
        <Choice
          legend={t('budget.form.direction')}
          inline
          value={form.direction}
          onChange={(d) => set({ direction: d })}
          options={DIRS.map((d) => ({ value: d, label: t(`form.kindName.${d}`) }))}
          error={err('direction')}
        />
      ) : (
        <p className="text-body-medium">
          {category ? t('budget.form.directionFixed', { direction: t(`form.kindName.${category.direction}`) }) : t('budget.form.directionLater')}
          {err('direction') && <span className="text-error block">{err('direction')}</span>}
        </p>
      )}
      <Field label={t('form.amount')} error={err('amount')}>
        <Input value={form.amount} {...amountKeyboard('CASH')} autoComplete="off" enterKeyHint="done" onChange={(e) => set({ amount: e.target.value })} />
      </Field>
    </FormDialog>
  );
}

function AdoptDialog({
  b,
  busy,
  error,
  onClose,
  onAdopt,
}: {
  b: BudgetDetail;
  busy: boolean;
  error: unknown;
  onClose: () => void;
  onAdopt: (body: { confirm: true; adopted_on: string; adopted_body: BudgetBody; adopted_ref?: string; lines_sha256: string }) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const today = useMe().data?.today ?? '';
  const [form, setForm] = useState<AdoptForm>({ day: today, body: '', ref: '', confirmed: false });
  // The lines as the dialog opened: the box confirms these sums and the decision names their hash,
  // so a reload meanwhile (window focus) cannot slip other lines under it; the server answers budget_changed.
  const [seen] = useState(() => ({ sha: b.lines_sha256, in: b.in_cents, out: b.out_cents }));
  const [errors, setErrors] = useState<AdoptErrors>({});
  const set = (patch: Partial<AdoptForm>) => {
    setForm((f) => ({ ...f, ...patch }));
    setErrors((e) => {
      const next = { ...e };
      for (const k of Object.keys(patch)) delete next[k as keyof AdoptErrors];
      return next;
    });
  };
  const min = `${b.year - 1}-01-01`;
  const submit = () => {
    if (!form.confirmed) return;
    const found = adoptErrors(form, b.year, today);
    setErrors(found);
    if (Object.keys(found).length > 0 || !form.body) return;
    const ref = form.ref.trim();
    onAdopt({ confirm: true, adopted_on: form.day, adopted_body: form.body, ...(ref ? { adopted_ref: ref } : {}), lines_sha256: seen.sha });
  };
  const err = (k: keyof AdoptErrors) => (errors[k] ? t(errors[k]!, { max: MAX_REF, min: formatDay(min, lang), today: today ? formatDay(today, lang) : '' }) : undefined);
  const n = [...form.ref.trim()].length;
  return (
    <FormDialog
      open
      title={t('budget.adopt.title', { year: b.year, n: b.version })}
      submit={t('budget.adopt.submit')}
      busy={busy}
      disabled={!form.confirmed}
      error={error}
      errorContext="budget"
      hold
      onSubmit={submit}
      onClose={onClose}
    >
      <p className="text-body-medium text-on-surface-variant">{t('budget.adopt.text')}</p>
      <Field label={t('budget.adopt.day')} error={err('day')}>
        <Input type="date" className="w-full max-w-56" min={min} max={today || undefined} value={form.day} onChange={(e) => set({ day: e.target.value })} />
      </Field>
      <Choice
        legend={t('budget.adopt.body')}
        value={form.body}
        onChange={(v) => set({ body: v })}
        options={BUDGET_BODIES.map((v) => ({ value: v, label: t(`budget.body.${v}`) }))}
        error={err('body')}
      />
      <Field label={t('budget.adopt.ref')} hint={t('budget.adopt.refHint', { max: MAX_REF })} error={err('ref')}>
        <Input autoComplete="off" value={form.ref} onChange={(e) => set({ ref: e.target.value })} />
      </Field>
      <p aria-live="polite" className={cn('text-body-small text-end tabular-nums', n > MAX_REF ? 'text-error' : 'text-on-surface-variant')}>
        {t('budget.adopt.counter', { n, max: MAX_REF })}
      </p>
      <Check
        label={t('budget.adopt.confirm', { in: formatCents(seen.in, lang), out: formatCents(seen.out, lang) })}
        checked={form.confirmed}
        onChange={(v) => set({ confirmed: v })}
      />
    </FormDialog>
  );
}
