import { Download, FileText, Printer } from 'lucide-react';
import { type ReactNode, useId, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { openPrintout, PopupBlockedError } from '@vereinos/ui/lib/printout';
import { cn } from '@vereinos/ui/lib/utils';
import { useMe, useOverview, useReserves, useYears } from '@/api/hooks';
import { StatusBanners } from '@/components/banners';
import { CARRY_HELP } from '@/components/carry-correction';
import { Message } from '@/components/message';
import { InboxNotice } from '@/components/inbox-notice';
import { HelpLink, PageHeader } from '@/components/page';
import { ChangeError, Empty, ErrorView, Loading } from '@/components/states';
import { api, type FileAnswer, type YearJob } from '@/lib/api';
import { saveFile } from '@/lib/files';
import { formatDay } from '@/lib/format';
import { BUDGET_HELP } from '@/lib/help';
import { formatCents, formatSigned } from '@/lib/money';
import { categoryName } from '@/lib/names';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/rights';
import { sharePercent } from '@/lib/share';
import { AREAS, type Area, type BudgetComparison, type BudgetFigures, type CostCenterSum, type Light, type LightState, OVERVIEW_NOTES, type Overview } from '@/types';
import { pickYear } from './ledger';

const HELP = '/hilfe/finanzen-auswertung';

/** The colour of a light from the M3 tokens; the word always stands beside it. */
const LIGHT_COLOUR: Record<LightState, { dot: string; edge: string }> = {
  red: { dot: 'bg-error', edge: 'border-s-error' },
  yellow: { dot: 'bg-warning', edge: 'border-s-warning' },
  green: { dot: 'bg-primary', edge: 'border-s-primary' },
  grey: { dot: 'bg-outline', edge: 'border-s-outline' },
  off: { dot: 'bg-outline', edge: 'border-s-outline' },
};

/** The cost centres with the lines without one last, else in the order of the server. */
function costCentersLast(list: readonly CostCenterSum[]): CostCenterSum[] {
  return [...list.filter((c) => c.name !== null), ...list.filter((c) => c.name === null)];
}

/**
 * The overview of a fiscal year (/overview?year=…, finanzen.lesen): state
 * and chain, the lights to the tax limits, the four areas with their
 * categories, the cost centres, the accounts and the notes; the cash
 * report and the working state to print, the CSV to download (with an
 * adopted budget also Soll und Ist as CSV, with a reserve with a move
 * also the reserves as CSV). Only
 * reading; no entries, no booking texts.
 */
export function OverviewPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  const today = useMe().data?.today ?? '';
  const online = useOnline();
  const [params, setParams] = useSearchParams();
  const years = useYears();
  const yearList = useMemo(() => (years.data ?? []).map((y) => y.year), [years.data]);
  const askedYear = params.get('year') ? Number(params.get('year')) : null;
  const year = pickYear(yearList, askedYear, today);
  const overview = useOverview(year);
  // Only for the CSV of the reserves: it shows when a reserve of the year has a move (F6-iii).
  const reserves = useReserves(year);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<unknown>(null);
  const [message, setMessage] = useState<string | null>(null);

  const run = async (job: YearJob<string>) => {
    if (busy || year === null) return;
    setBusy(true);
    setFailure(null);
    setMessage(null);
    try {
      setMessage(await job(year));
    } catch (e) {
      setFailure(e);
    } finally {
      setBusy(false);
    }
  };
  // The window opens in the click, before the call (openPrintout).
  const print = (load: YearJob<FileAnswer>) =>
    run(async (y) => {
      await openPrintout(() => load(y));
      return t('overview.printed');
    });
  const csv = (load: YearJob<FileAnswer>, file: (y: number) => string) =>
    run(async (y) => {
      const name = file(y);
      saveFile((await load(y)).blob, name);
      return t('overview.csvDone', { name });
    });

  const header = <PageHeader title={t('overview.title')} help={`${HELP}#uebersicht`} />;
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
        <StatusBanners />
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
  const offline = !online;
  const broken = overview.data?.chain.broken_at != null;
  // Only for the year shown: while another year loads, the data is still the old one.
  const audited = overview.data?.year === year && overview.data.audit != null;
  return (
    <>
      {header}
      <StatusBanners />
      <InboxNotice />
      <div className="flex flex-col gap-1.5">
        <label htmlFor="overview-year" className="text-label-large">
          {t('overview.year')}
        </label>
        <Select
          id="overview-year"
          className="max-w-40"
          value={String(year)}
          onChange={(e) => {
            setMessage(null);
            setFailure(null);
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
      <div className="flex flex-col gap-3">
        <Action
          icon={<FileText aria-hidden="true" />}
          label={audited ? t('overview.reportAudited') : t('overview.report')}
          hint={audited ? t('overview.reportAuditedHint') : t('overview.reportHint')}
          id="overview-report-hint"
          disabled={busy || offline}
          onClick={() => void print(api.report)}
        >
          {broken && <p className="text-body-medium text-error">{t('overview.reportBroken')}</p>}
        </Action>
        <Action icon={<Printer aria-hidden="true" />} label={t('overview.print')} hint={t('overview.printHint')} id="overview-print-hint" disabled={busy || offline} onClick={() => void print(api.overviewPage)} />
        <Action icon={<Download aria-hidden="true" />} label={t('overview.csv')} hint={t('overview.csvHint')} id="overview-csv-hint" disabled={busy || offline} onClick={() => void csv(api.overviewCSV, (y) => `finanzen-${y}.csv`)} />
        {overview.data?.budget && overview.data.year === year && (
          <Action
            icon={<Download aria-hidden="true" />}
            label={t('overview.budgetCsv')}
            hint={t('overview.budgetCsvHint')}
            id="overview-budget-csv-hint"
            disabled={busy || offline}
            onClick={() => void csv(api.budgetCSV, (y) => `finanzen-soll-ist-${y}.csv`)}
          />
        )}
        {reserves.data?.year === year && reserves.data.reserves.some((r) => r.has_moves) && (
          <Action
            icon={<Download aria-hidden="true" />}
            label={t('overview.reservesCsv')}
            hint={t('overview.reservesCsvHint')}
            id="overview-reserves-csv-hint"
            disabled={busy || offline}
            onClick={() => void csv(api.reservesCSV, (y) => `ruecklagen-${y}.csv`)}
          />
        )}
        <HelpLink href={`${HELP}#bericht`} label={t('overview.reportHelp')} className="-ms-3 self-start" />
        <Button asChild variant="outline" className="self-start">
          <Link to={`/closing?year=${year}`} aria-label={t('overview.closingLabel', { year })}>
            {t('overview.closing')}
          </Link>
        </Button>
        <Button asChild variant="outline" className="self-start">
          <Link to={`/budget?year=${year}`}>{t('overview.budget', { year })}</Link>
        </Button>
        <Button asChild variant="outline" className="self-start">
          <Link to={`/reserves?year=${year}`}>{t('overview.reserves', { year })}</Link>
        </Button>
        {may.audit && (
          <Button asChild variant="outline" className="self-start">
            <Link to={`/audit?year=${year}`}>{t('overview.audit', { year })}</Link>
          </Button>
        )}
      </div>
      <Message text={message} />
      {failure instanceof PopupBlockedError ? (
        <Alert role="alert" variant="destructive">
          <AlertDescription>{t('overview.popupBlocked')}</AlertDescription>
        </Alert>
      ) : (
        <ChangeError error={failure} />
      )}
      {overview.isPending ? (
        <Loading />
      ) : overview.isError ? (
        <ErrorView error={overview.error} retry={() => void overview.refetch()} />
      ) : (
        <OverviewBody o={overview.data} />
      )}
    </>
  );
}

function OverviewBody({ o }: { o: Overview }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const money = (cents: number) => formatCents(cents, lang);
  const areaOf = (area: string) => o.areas.find((a) => a.area === area) ?? { area, in_cents: 0, out_cents: 0, surplus_cents: 0 };
  const notes = o.notes.filter((n) => (OVERVIEW_NOTES as readonly string[]).includes(n));
  return (
    <div className="flex flex-col gap-6">
      <section aria-labelledby="overview-state" className="flex flex-col gap-2">
        <h2 id="overview-state" className="sr-only">
          {t('overview.stateTitle')}
        </h2>
        <p className="text-body-large">
          {t('overview.stateLine', { year: o.year, state: t(`overview.yearState.${o.state === 'CLOSED' ? 'CLOSED' : 'OPEN'}`), day: formatDay(o.as_of, lang) })}
        </p>
        {o.chain.broken_at !== null ? (
          <Alert role="alert" variant="destructive">
            <div className="flex flex-col gap-1">
              <AlertTitle>{t('overview.chainBroken', { n: o.chain.broken_at })}</AlertTitle>
              <AlertDescription>{t('overview.chainBrokenAction')}</AlertDescription>
            </div>
          </Alert>
        ) : (
          <p className="text-body-medium text-on-surface-variant">{t('overview.chainIntact', { count: o.chain.count })}</p>
        )}
        <HelpLink href={`${HELP}#uebersicht`} label={t('overview.chainHelp')} className="-ms-3 self-start" />
      </section>

      <Section id="overview-lights" title={t('overview.lights.title')} help={`${HELP}#ampeln`}>
        <ul className="grid gap-3 md:grid-cols-2">
          {o.lights.map((l) => (
            <LightCard key={l.key} light={l} year={o.year} />
          ))}
        </ul>
      </Section>

      <Section id="overview-areas" title={t('overview.areas.title')}>
        <ul className="grid gap-3 md:grid-cols-2">
          {AREAS.map((area) => {
            const a = areaOf(area);
            const cats = o.categories.filter((c) => c.area === area);
            return (
              <li key={area} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
                <h3 className="text-title-medium">{t(`area.name.${area}`)}</h3>
                <Sums inCents={a.in_cents} outCents={a.out_cents} surplus={a.surplus_cents} />
                {cats.length > 0 ? (
                  <details className="group">
                    <summary className="text-label-large text-primary min-h-12 cursor-pointer content-center rounded-small focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring">
                      {t('overview.areas.categories', { count: cats.length })}
                    </summary>
                    <ul className="flex flex-col gap-3 pt-2">
                      {cats.map((c) => (
                        <li key={c.category_id} className="border-outline-variant flex flex-col gap-1 border-t pt-2">
                          <span className="text-body-large break-words">{categoryName(c, lang)}</span>
                          <Sums inCents={c.in_cents} outCents={c.out_cents} />
                        </li>
                      ))}
                    </ul>
                  </details>
                ) : (
                  <p className="text-body-medium text-on-surface-variant">{t('overview.noEntries')}</p>
                )}
              </li>
            );
          })}
        </ul>
        <div className="bg-surface-container border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
          <h3 className="text-title-medium">{t('overview.areas.total')}</h3>
          <Sums inCents={o.totals.in_cents} outCents={o.totals.out_cents} surplus={o.totals.surplus_cents} />
        </div>
        <p className="text-body-medium">{t('overview.areas.transfers', { amount: money(o.transfers_cents) })}</p>
        {!o.budget && (
          <div data-budget-none="" className="bg-surface-container border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
            <p className="text-body-medium">
              {t('overview.plan.none', { year: o.year })} {t('overview.plan.noneWhy')}
            </p>
            <Button asChild variant="outline" className="self-start">
              <Link to={`/budget?year=${o.year}`}>{t('overview.plan.noneLink', { year: o.year })}</Link>
            </Button>
            <HelpLink href={`${BUDGET_HELP}#soll-ist`} label={t('overview.plan.help')} className="-ms-3 self-start" />
          </div>
        )}
      </Section>

      {o.budget && <BudgetSection year={o.year} asOf={o.as_of} b={o.budget} />}

      <Section id="overview-cost-centers" title={t('overview.costCenters.title')}>
        {o.cost_centers.length === 0 ? (
          <p className="text-body-medium text-on-surface-variant">{t('overview.noEntries')}</p>
        ) : (
          <ul className="grid gap-3 md:grid-cols-2">
            {costCentersLast(o.cost_centers).map((c) => (
              <li key={c.cost_center_id ?? '-'} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
                <h3 className="text-title-medium break-words">{c.name ?? t('overview.costCenters.none')}</h3>
                <Sums inCents={c.in_cents} outCents={c.out_cents} />
              </li>
            ))}
          </ul>
        )}
      </Section>

      <Section id="overview-accounts" title={t('overview.accounts.title')}>
        <ul className="grid gap-3 md:grid-cols-2">
          {o.accounts.map((a) => (
            <li key={a.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
              <h3 className="text-title-medium break-words">{t('ledger.accountChip', { code: a.code, name: a.name })}</h3>
              <dl className="text-body-medium flex flex-col gap-1">
                <Row label={t('overview.accounts.opening')} value={money(a.opening_cents)} />
                <Row label={t('overview.sums.in')} value={money(a.in_cents)} />
                <Row label={t('overview.sums.out')} value={money(a.out_cents)} />
                <Row label={t('overview.accounts.closing')} value={money(a.closing_cents)} strong />
              </dl>
              {a.opening_missing && <p className="text-body-medium text-on-surface-variant">{t('overview.accounts.openingMissing', { year: o.year })}</p>}
            </li>
          ))}
        </ul>
        {(o.carry_corrections ?? []).length > 0 && (
          <div data-carry-note="" className="bg-surface-container border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
            <p className="text-body-medium">{t('overview.carry.note')}</p>
            <ul className="text-body-medium flex flex-col gap-1">
              {(o.carry_corrections ?? []).map((c) => {
                const a = o.accounts.find((x) => x.id === c.account_id);
                return (
                  <li key={c.entry_id} className="break-words">
                    {t('overview.carry.item', {
                      account: a ? t('ledger.accountChip', { code: a.code, name: a.name }) : c.account_id,
                      docNo: c.doc_no,
                      amount: formatSigned(c.amount_cents, lang),
                    })}
                  </li>
                );
              })}
            </ul>
            <HelpLink href={CARRY_HELP} label={t('overview.carry.help')} className="-ms-3 self-start" />
          </div>
        )}
      </Section>

      {notes.length > 0 && (
        <Section id="overview-notes" title={t('overview.notes.title')}>
          <ul className="text-body-medium flex list-disc flex-col gap-1 ps-5">
            {notes.map((n) => (
              <li key={n}>{t(`overview.notes.${n}`)}</li>
            ))}
          </ul>
        </Section>
      )}
    </div>
  );
}

/** A button with one line in plain words below it what it gives. */
function Action({
  icon,
  label,
  hint,
  id,
  disabled,
  onClick,
  children,
}: {
  icon: ReactNode;
  label: string;
  hint: string;
  id: string;
  disabled: boolean;
  onClick: () => void;
  children?: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-1">
      <Button variant="outline" className="self-start" disabled={disabled} onClick={onClick} aria-describedby={id}>
        {icon}
        {label}
      </Button>
      <div id={id} className="flex flex-col gap-1">
        <p className="text-body-medium text-on-surface-variant">{hint}</p>
        {children}
      </div>
    </div>
  );
}

function Section({ id, title, help, children }: { id: string; title: string; help?: string; children: ReactNode }) {
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id={id} className="text-title-large">
          {title}
        </h2>
        {help && <HelpLink href={help} />}
      </div>
      {children}
    </section>
  );
}

/** A label and its value, the value at the end (right in German and English); amounts never break, text values (wrap) may. */
function Row({ label, value, strong, wrap }: { label: string; value: ReactNode; strong?: boolean; wrap?: boolean }) {
  return (
    <div className={cn('flex flex-wrap justify-between gap-x-3', strong && 'text-title-small')}>
      <dt className={strong ? undefined : 'text-on-surface-variant'}>{label}</dt>
      <dd className={cn('ms-auto text-end tabular-nums', !wrap && 'whitespace-nowrap')}>{value}</dd>
    </div>
  );
}

/** Income, expense and surplus (income less expense unless given). */
function Sums({ inCents, outCents, surplus }: { inCents: number; outCents: number; surplus?: number }) {
  const { t, i18n } = useTranslation();
  const money = (cents: number) => formatCents(cents, i18n.language);
  return (
    <dl className="text-body-medium flex flex-col gap-1">
      <Row label={t('overview.sums.in')} value={money(inCents)} />
      <Row label={t('overview.sums.out')} value={money(outCents)} />
      <Row label={t('overview.sums.surplus')} value={money(surplus ?? inCents - outCents)} strong />
    </dl>
  );
}

/**
 * Soll und Ist (F5-iii): the adopted budget against the actual figures,
 * a card per area with its categories and sums, then the year. Cards and
 * lines below each other, no table, so nothing scrolls sideways at 360 px.
 */
function BudgetSection({ year, asOf, b }: { year: number; asOf: string; b: BudgetComparison }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  return (
    <Section id="overview-budget" title={t('overview.plan.title', { year })} help={`${BUDGET_HELP}#soll-ist`}>
      <p className="text-body-large">
        {t('overview.plan.yearly', { day: formatDay(asOf, lang) })}
      </p>
      <p className="text-body-medium">
        {t('overview.plan.head', { version: b.version, day: formatDay(b.adopted_on, lang), body: t(`budget.body.${b.adopted_body}`, { defaultValue: b.adopted_body }) })} {t('overview.plan.latest')}
      </p>
      <Button asChild variant="outline" className="self-start">
        <Link to={`/budget?year=${year}`}>{t('overview.plan.show', { year })}</Link>
      </Button>
      <ul className="grid gap-3 md:grid-cols-2">
        {AREAS.map((area) => {
          const lines = b.lines.filter((l) => l.area === area);
          const sums = b.areas.find((a) => a.area === area);
          return (
            <li key={area} className="bg-surface-container-low border-outline-variant flex min-w-0 flex-col gap-3 rounded-medium border p-4">
              <h3 className="text-title-medium">{t(`area.name.${area}`)}</h3>
              {lines.length > 0 ? (
                <ul className="flex flex-col gap-3">
                  {lines.map((l) => (
                    <li key={l.category_id} className="border-outline-variant flex flex-col gap-2 border-t pt-2">
                      <h4 className="text-body-large break-words">{categoryName(l, lang)}</h4>
                      {(l.planned_in || l.in_cents !== 0) && (
                        <Compare kind="in" planned={l.planned_in_cents} actual={l.in_cents} diff={l.diff_in_cents} notPlanned={!l.planned_in} />
                      )}
                      {(l.planned_out || l.out_cents !== 0) && (
                        <Compare kind="out" planned={l.planned_out_cents} actual={l.out_cents} diff={l.diff_out_cents} notPlanned={!l.planned_out} />
                      )}
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="text-body-medium text-on-surface-variant">{t('overview.plan.empty')}</p>
              )}
              {/* An area without lines has all its sums at 0: the sentence says enough. */}
              {sums && lines.length > 0 && <FigureSums title={t('overview.plan.areaSum', { area: t(`area.name.${area}`) })} f={sums} area={area} />}
            </li>
          );
        })}
      </ul>
      <div className="bg-surface-container border-outline-variant flex flex-col gap-3 rounded-medium border p-4">
        <FigureSums title={t('overview.plan.total')} f={b.totals} heading />
      </div>
    </Section>
  );
}

/** Income, expense and surplus of an area (area) or the year (heading: as h3), each with planned, actual and actual − planned. */
function FigureSums({ title, f, area, heading }: { title: string; f: BudgetFigures; area?: Area; heading?: boolean }) {
  return (
    <div data-budget-sums={area ?? 'total'} className={cn('flex flex-col gap-2', area && 'border-outline-variant border-t pt-3')}>
      {heading ? <h3 className="text-title-medium">{title}</h3> : <h4 className="text-title-small">{title}</h4>}
      <Compare kind="in" planned={f.planned_in_cents} actual={f.in_cents} diff={f.diff_in_cents} />
      <Compare kind="out" planned={f.planned_out_cents} actual={f.out_cents} diff={f.diff_out_cents} />
      <Compare kind="surplus" planned={f.planned_surplus_cents} actual={f.surplus_cents} diff={f.diff_surplus_cents} />
    </div>
  );
}

/** The direction of a comparison: income, expense or the surplus of both. */
export type CompareKind = 'in' | 'out' | 'surplus';

const COMPARE_LABEL: Record<CompareKind, string> = { in: 'overview.sums.in', out: 'overview.sums.out', surplus: 'overview.sums.surplus' };

/**
 * Planned, actual and actual − planned of one direction, below each other
 * and read with the direction (aria-labelledby); the difference with sign
 * and word, never colour alone. Amounts never break between number and €.
 */
function Compare({ kind, planned, actual, diff, notPlanned }: { kind: CompareKind; planned: number; actual: number; diff: number; notPlanned?: boolean }) {
  const { t, i18n } = useTranslation();
  const id = useId();
  const money = (cents: number) => formatCents(cents, i18n.language);
  return (
    <div data-budget-compare="" className="flex flex-col gap-1">
      <p id={id} className="text-label-large">
        {t(COMPARE_LABEL[kind])}
      </p>
      <dl aria-labelledby={id} className="text-body-medium flex flex-col gap-1">
        <Row label={t('overview.plan.planned')} value={notPlanned ? <NotPlanned amount={money(planned)} /> : money(planned)} wrap={notPlanned} />
        <Row label={t('overview.plan.actual')} value={money(actual)} />
        <Row label={t('overview.plan.diff')} value={<DiffValue cents={diff} kind={kind} />} wrap />
      </dl>
    </div>
  );
}

/** "0,00 €, nicht geplant": the amount kept whole, the words around it from the translation. */
function NotPlanned({ amount }: { amount: string }) {
  const { t } = useTranslation();
  const text = t('overview.plan.notPlanned', { amount });
  const at = text.indexOf(amount);
  if (at < 0) return <>{text}</>;
  return (
    <>
      {text.slice(0, at)}
      <span className="whitespace-nowrap">{amount}</span>
      {text.slice(at + amount.length)}
    </>
  );
}

/**
 * actual − planned with sign and a word that names the direction:
 * "+12,00 € mehr eingenommen als geplant", "−12,00 € weniger ausgegeben
 * als geplant", "+5,00 € Überschuss höher als geplant" or "0,00 € wie geplant".
 */
export function diffText(cents: number, kind: CompareKind, lang: string, t: (key: string) => string): { amount: string; word: string } {
  const abs = formatCents(Math.abs(cents), lang);
  if (cents > 0) return { amount: `+${abs}`, word: t(`overview.plan.more.${kind}`) };
  if (cents < 0) return { amount: `\u2212${abs}`, word: t(`overview.plan.less.${kind}`) };
  return { amount: abs, word: t('overview.plan.equal') };
}

function DiffValue({ cents, kind }: { cents: number; kind: CompareKind }) {
  const { t, i18n } = useTranslation();
  const d = diffText(cents, kind, i18n.language, t);
  return (
    <>
      <span className="whitespace-nowrap">{d.amount}</span> {d.word}
    </>
  );
}

/**
 * The notes of a light, as the page to print words them: the reason
 * (no_limits with the year), the red sentence of the light, and for a
 * yellow one without reason the sentence that 80 % is the choice of the
 * module.
 */
export function lightNotes(l: Light, year: number, t: (key: string, values?: Record<string, unknown>) => string): string[] {
  const out: string[] = [];
  if (l.reason) out.push(t(`overview.light.reason.${l.reason}`, { year }));
  if (l.state === 'red') out.push(t(`overview.light.red.${l.key}`));
  if (l.state === 'yellow' && !l.reason) out.push(t('overview.light.yellow'));
  return out;
}

function LightCard({ light: l, year }: { light: Light; year: number }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const colour = LIGHT_COLOUR[l.state] ?? LIGHT_COLOUR.grey;
  const limited = l.state !== 'grey' && l.state !== 'off' && l.limit_cents !== null;
  const share = limited ? sharePercent(l.basis_cents, l.limit_cents!) : null;
  return (
    <li className={cn('bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border border-s-8 p-4', colour.edge)}>
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
        <h3 className="text-title-medium break-words">{t(`overview.light.name.${l.key}`)}</h3>
        <span className="text-label-large inline-flex items-center gap-2">
          <span aria-hidden="true" className={cn('inline-block size-3 rounded-full', colour.dot)} />
          {t(`overview.light.state.${l.state}`)}
        </span>
      </div>
      <dl className="text-body-medium flex flex-col gap-1">
        <Row label={t(`overview.lights.basisOf.${l.key}`)} value={formatCents(l.basis_cents, lang)} />
        {limited && <Row label={t('overview.lights.limit')} value={formatCents(l.limit_cents!, lang)} />}
        {share !== null && <Row label={t('overview.lights.share')} value={t('overview.lights.shareValue', { share: new Intl.NumberFormat(lang).format(share) })} />}
        <Row label={t('overview.lights.law')} value={l.law} wrap />
        {l.limits_year !== null && <Row label={t('overview.lights.limitsYear')} value={String(l.limits_year)} />}
      </dl>
      {lightNotes(l, year, t).map((note) => (
        <p key={note} className="text-body-medium">
          {note}
        </p>
      ))}
    </li>
  );
}
