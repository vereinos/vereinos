import { useQueryClient } from '@tanstack/react-query';
import { Info, Printer } from 'lucide-react';
import { type ReactNode, useId, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { cn } from '@vereinos/ui/lib/utils';
import { keys, useReserves, useYears } from '@/api/hooks';
import { StatusBanners } from '@/components/banners';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Message } from '@/components/message';
import { HelpLink, PageHeader } from '@/components/page';
import { ClubName, PrintedAt } from '@/components/print-head';
import { ReserveCreateDialog } from '@/components/reserve-create-dialog';
import { ReserveMoveDialog } from '@/components/reserve-move-dialog';
import { ReserveReverseDialog } from '@/components/reserve-reverse-dialog';
import { ChangeError, Empty, ErrorView, Loading } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import { formatDay } from '@/lib/format';
import { RESERVES_HELP } from '@/lib/help';
import { formatCents, formatSigned } from '@/lib/money';
import { byKind, hintKey, reserveYear } from '@/lib/reserves';
import { useReturnFocus } from '@/lib/return-focus';
import { usePermissions } from '@/lib/rights';
import type { ReserveFigures, ReserveInYear, ReserveKind, ReserveMove, ReserveMoveKind, ReserveYear } from '@/types';

const HELP = RESERVES_HELP;

// The moves are a table with fixed columns only from 1280 px; below, cards (360 px first).
const XL = '(min-width: 1280px)';
function subscribeXl(notify: () => void) {
  const m = window.matchMedia?.(XL);
  m?.addEventListener('change', notify);
  return () => m?.removeEventListener('change', notify);
}
function useXl(): boolean {
  return useSyncExternalStore(subscribeXl, () => window.matchMedia?.(XL).matches ?? false);
}

/** The sign a move adds with: an allocation +, a release −, a reversal the opposite of its original. */
export function signedCents(m: Pick<ReserveMove, 'kind' | 'amount_cents' | 'reverses_id'>): number {
  const s = (m.kind === 'RELEASE' ? -1 : 1) * (m.reverses_id ? -1 : 1);
  return s * m.amount_cents;
}

/** The day a move stands at: the decision, for a reversal the day it was recorded. */
const moveDay = (m: ReserveMove) => m.decided_on ?? m.recorded_at.slice(0, 10);

/**
 * The reserves of a fiscal year (/reserves?year=…, finanzen.lesen, closed
 * to a sub cash box): by kind with their figures and the moves of the
 * year, the hints of the server, the sums and the closing balances of
 * every account; with finanzen.abschliessen create, delete (without a
 * move), allocate, release and reverse. Every confirmed dialog saves at
 * once; only the server decides.
 */
export function ReservesPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  const [params, setParams] = useSearchParams();
  const years = useYears();
  const list = useMemo(() => years.data ?? [], [years.data]);
  const asked = /^\d{4}$/.test(params.get('year') ?? '') ? Number(params.get('year')) : null;
  const year = reserveYear(list, asked, new Date().getFullYear());
  const [message, setMessage] = useState<string | null>(null);

  const header = <PageHeader title={year === null ? t('reserves.title') : t('reserves.titleYear', { year })} help={HELP} />;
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
      <ClubName />
      {header}
      <StatusBanners />
      {/* The width on the box, not the field: the arrow of Select stands at the end of its wrapper. */}
      <div className="flex max-w-80 flex-col gap-1.5 print:hidden">
        <label htmlFor="reserves-year" className="text-label-large">
          {t('reserves.year')}
        </label>
        <Select
          id="reserves-year"
          value={String(year)}
          onChange={(e) => {
            setMessage(null);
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
      <p data-reserves-fixed="" className="bg-surface-container-low border-outline-variant text-body-medium rounded-medium border p-4 print:border-0 print:p-0">
        {t('reserves.fixed')}
      </p>
      <PrintedAt />
      <div className="print:hidden">
        <Message text={message} />
      </div>
      <YearReserves key={year} year={year} onMessage={setMessage} />
    </>
  );
}

/** A call of the server whose answer the page does not need. */
type Call = { (): Promise<unknown> };

/** What the page does: create a reserve, delete one, allocate to or release from one, reverse a move. */
type Action =
  | { kind: 'create' }
  | { kind: 'delete'; r: ReserveInYear }
  | { kind: 'move'; r: ReserveInYear; move: ReserveMoveKind }
  | { kind: 'reverse'; r: ReserveInYear; m: ReserveMove };

function YearReserves({ year, onMessage }: { year: number; onMessage: (m: string | null) => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const qc = useQueryClient();
  const reserves = useReserves(year);
  const focus = useReturnFocus();
  const [action, setAction] = useState<Action | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [pageError, setPageError] = useState<unknown>(null);
  const sending = useRef(false);

  // A move changes the states of later years too, and the cash report shows the reserves: every list and overview anew.
  const refresh = () => Promise.all([qc.invalidateQueries({ queryKey: keys.reserves }), qc.invalidateQueries({ queryKey: keys.overview })]);
  const heading = (): HTMLElement | null => document.querySelector('#main h1');
  const open = (from: HTMLElement, a: Action) => {
    focus.remember(from);
    setError(null);
    setAction(a);
  };
  const cancel = () => {
    setAction(null);
    setError(null);
    focus.restore(heading);
  };
  /**
   * Sends call once at a time. A 409 means the page no longer shows the
   * server's state: the dialog closes, the list loads anew and the error
   * stands on the page, so nothing is sent again unseen; any other error
   * stays in the dialog.
   */
  const send = async (call: Call, done: string) => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    setError(null);
    setPageError(null);
    onMessage(null);
    try {
      await call();
      onMessage(done);
      setAction(null);
      await refresh();
      focus.restore(heading);
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) {
        setPageError(e);
        setAction(null);
        await refresh();
        focus.restore(heading);
      } else {
        setError(e);
      }
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };

  if (reserves.isPending) return <Loading />;
  if (reserves.isError) return <ErrorView error={reserves.error} retry={() => void reserves.refetch()} />;
  const y = reserves.data;
  const create = (from: HTMLElement) => open(from, { kind: 'create' });
  const deleting = action?.kind === 'delete' ? action.r : undefined;

  return (
    <div data-print-reserves="" className="flex flex-col gap-6">
      <ChangeError error={pageError} context="reserve" />
      <YearHints y={y} />
      {may.close && y.reserves.length > 0 && (
        <div className="flex flex-col items-stretch gap-2 medium:flex-row medium:items-center print:hidden">
          <Button disabled={busy} onClick={(e) => create(e.currentTarget)}>
            {t('reserves.create.button')}
          </Button>
          <HelpLink href={`${HELP}#anlegen`} label={t('reserves.create.help')} className="-ms-3 self-start medium:self-center" />
        </div>
      )}
      {y.reserves.length === 0 ? (
        <Empty title={t('reserves.emptyTitle', { year })} text={t('reserves.emptyText')}>
          {may.close ? (
            <Button disabled={busy} onClick={(e) => create(e.currentTarget)}>
              {t('reserves.create.button')}
            </Button>
          ) : (
            <p className="text-body-medium text-on-surface-variant">{t('reserves.mayNot')}</p>
          )}
          <HelpLink href={`${HELP}#anlegen`} label={t('reserves.create.help')} className="-ms-3" />
        </Empty>
      ) : (
        byKind(y.reserves).map(({ kind, reserves: list }) => (
          <KindGroup key={kind} kind={kind}>
            {list.map((r) => (
              <ReserveCard
                key={r.id}
                r={r}
                year={year}
                busy={busy}
                onMove={(move, from) => open(from, { kind: 'move', r, move })}
                onDelete={(from) => open(from, { kind: 'delete', r })}
                onReverse={(m, from) => open(from, { kind: 'reverse', r, m })}
              />
            ))}
          </KindGroup>
        ))
      )}
      <section aria-labelledby="reserves-total" data-reserves-total="" className="bg-surface-container border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
        <h2 id="reserves-total" className="text-title-medium">
          {t('reserves.total', { year })}
        </h2>
        <Figures f={y.totals} />
        <dl className="text-body-medium border-outline-variant flex flex-col gap-1 border-t pt-2">
          <Row label={t('reserves.funds')} value={formatCents(y.funds_cents, lang)} amount />
        </dl>
      </section>
      <div className="flex flex-col items-stretch gap-2 medium:flex-row medium:items-center print:hidden">
        <Button variant="outline" onClick={() => window.print()}>
          <Printer aria-hidden="true" />
          {t('reserves.print')}
        </Button>
        <HelpLink href={`${HELP}#drucken`} label={t('reserves.printHelp')} className="-ms-3 self-start" />
      </div>

      {action?.kind === 'create' && (
        <ReserveCreateDialog
          busy={busy}
          error={error}
          onClose={cancel}
          onCreate={(input) => void send(() => api.createReserve(input), t('reserves.create.done', { name: input.name }))}
        />
      )}
      {action?.kind === 'move' && (
        <ReserveMoveDialog
          reserve={action.r}
          kind={action.move}
          year={year}
          busy={busy}
          error={error}
          onClose={cancel}
          onRecord={(input) =>
            void send(
              () => api.recordReserveMove(action.r.id, input),
              t(input.kind === 'RELEASE' ? 'reserves.move.releaseDone' : 'reserves.move.allocateDone', { name: action.r.name, amount: formatCents(input.amount_cents, lang) }),
            )
          }
        />
      )}
      {action?.kind === 'reverse' && (
        <ReserveReverseDialog
          what={t('reserves.reverse.what', moveValues(action.r, action.m, t, lang))}
          busy={busy}
          error={error}
          onClose={cancel}
          onReverse={(reason) => void send(() => api.reverseReserveMove(action.m.id, reason), t('reserves.reverse.done', { name: action.r.name }))}
        />
      )}
      <ConfirmDialog
        open={deleting !== undefined}
        title={t('reserves.delete.title')}
        text={deleting ? t('reserves.delete.text', { name: deleting.name }) : ''}
        confirm={t('reserves.delete.confirm')}
        busy={busy}
        hold
        onCancel={cancel}
        onConfirm={() => {
          if (deleting) void send(() => api.deleteReserve(deleting.id), t('reserves.delete.done', { name: deleting.name }));
        }}
      >
        {error !== null && deleting && (
          <div className="mb-4">
            <ChangeError error={error} context="reserve" />
          </div>
        )}
      </ConfirmDialog>
    </div>
  );
}

type T = ReturnType<typeof useTranslation>['t'];

/** What names a move in a sentence: reserve, kind, day and amount. */
function moveValues(r: ReserveInYear, m: ReserveMove, t: T, lang: string) {
  return { name: r.name, kind: t(`reserves.moveKind.${m.kind}`), day: formatDay(moveDay(m), lang), amount: formatCents(m.amount_cents, lang) };
}

/** The hints of the year as one notice above the list; they lock nothing. */
function YearHints({ y }: { y: ReserveYear }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  if (y.hints.length === 0) return null;
  const values = { year: y.year, reserves: formatCents(y.totals.closing_cents, lang), funds: formatCents(y.funds_cents, lang) };
  return (
    <Alert role="note" data-reserves-hints="" aria-label={t('reserves.hintsTitle')}>
      <Info aria-hidden="true" />
      <div className="flex min-w-0 flex-col items-start gap-2">
        <AlertDescription>
          <ul className="flex flex-col gap-2">
            {y.hints.map((code) => (
              <li key={code} data-hint={code} className="break-words">
                {t(hintKey(code), { ...values, code })}
              </li>
            ))}
          </ul>
        </AlertDescription>
        <HelpLink href={`${HELP}#hinweise`} label={t('reserves.hintsHelp')} className="-ms-3" />
      </div>
    </Alert>
  );
}

/** A hint at a reserve or a move, smaller than those of the year. */
function SmallHint({ code, values }: { code: string; values: Record<string, unknown> }) {
  const { t } = useTranslation();
  return (
    <p data-hint={code} className="text-body-small text-on-surface-variant flex items-start gap-2 break-words">
      <Info aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
      <span>
        <span className="sr-only">{t('reserves.hintLabel')} </span>
        {t(hintKey(code), { ...values, code })}
      </span>
    </p>
  );
}

function KindGroup({ kind, children }: { kind: ReserveKind; children: ReactNode }) {
  const { t } = useTranslation();
  const id = useId();
  return (
    <section aria-labelledby={id} data-kind={kind} className="flex flex-col gap-3">
      <h2 id={id} className="text-title-large">
        {t(`reserves.kindGroup.${kind}`)}
      </h2>
      <ul className="flex flex-col gap-3">{children}</ul>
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

function Figures({ f }: { f: ReserveFigures }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  return (
    <dl className="text-body-medium grid gap-x-8 gap-y-1 medium:grid-cols-2">
      <Row label={t('reserves.figures.opening')} value={formatCents(f.opening_cents, lang)} amount />
      <Row label={t('reserves.figures.allocated')} value={formatCents(f.allocated_cents, lang)} amount />
      <Row label={t('reserves.figures.released')} value={formatCents(f.released_cents, lang)} amount />
      <Row label={t('reserves.figures.closing')} value={formatCents(f.closing_cents, lang)} amount strong />
    </dl>
  );
}

function ReserveCard({
  r,
  year,
  busy,
  onMove,
  onDelete,
  onReverse,
}: {
  r: ReserveInYear;
  year: number;
  busy: boolean;
  onMove: (kind: ReserveMoveKind, from: HTMLElement) => void;
  onDelete: (from: HTMLElement) => void;
  onReverse: (m: ReserveMove, from: HTMLElement) => void;
}) {
  const { t } = useTranslation();
  const may = usePermissions();
  const id = useId();
  return (
    <li data-reserve={r.name} className="bg-surface-container-low border-outline-variant flex min-w-0 flex-col gap-3 rounded-medium border p-4 print:break-inside-avoid">
      <div className="flex flex-col gap-1">
        <h3 id={id} className="text-title-medium break-words">
          {r.name}
        </h3>
        {r.purpose && <p className="text-body-medium break-words whitespace-pre-line">{r.purpose}</p>}
        <dl className="text-body-medium max-w-xl">
          <Row label={t('reserves.planned')} value={r.planned_year ?? t('reserves.plannedNone')} />
        </dl>
        {r.hints.map((code) => (
          <SmallHint key={code} code={code} values={{}} />
        ))}
      </div>
      <Figures f={r} />
      {may.close && (
        <div className="flex flex-col items-stretch gap-2 medium:flex-row medium:flex-wrap print:hidden">
          <Button variant="outline" disabled={busy} aria-label={t('reserves.move.allocateLabel', { name: r.name })} onClick={(e) => onMove('ALLOCATE', e.currentTarget)}>
            {t('reserves.move.allocate')}
          </Button>
          {r.closing_cents > 0 && (
            <Button variant="outline" disabled={busy} aria-label={t('reserves.move.releaseLabel', { name: r.name })} onClick={(e) => onMove('RELEASE', e.currentTarget)}>
              {t('reserves.move.release')}
            </Button>
          )}
          {!r.has_moves && (
            <Button variant="outline" disabled={busy} aria-label={t('reserves.delete.label', { name: r.name })} onClick={(e) => onDelete(e.currentTarget)}>
              {t('reserves.delete.button')}
            </Button>
          )}
        </div>
      )}
      <Moves r={r} year={year} busy={busy} onReverse={onReverse} />
    </li>
  );
}

/** The moves of the year of a reserve: cards below 1280 px, a table with fixed columns from there. */
function Moves({ r, year, busy, onReverse }: { r: ReserveInYear; year: number; busy: boolean; onReverse: (m: ReserveMove, from: HTMLElement) => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const xl = useXl();
  const title = t('reserves.moves', { year });
  if (r.moves.length === 0) return <p className="text-body-medium text-on-surface-variant">{t('reserves.noMoves', { year })}</p>;
  const original = (m: ReserveMove) => r.moves.find((o) => o.id === m.reverses_id);
  const kindText = (m: ReserveMove) => (m.reverses_id ? t('reserves.moveKind.reversal', { kind: t(`reserves.moveKind.${m.kind}`) }) : t(`reserves.moveKind.${m.kind}`));
  const body = (m: ReserveMove) => (m.decided_body ? t(`budget.body.${m.decided_body}`, { defaultValue: m.decided_body }) : '–');
  const detail = (m: ReserveMove) => {
    if (!m.reverses_id) return m.decided_ref ?? '–';
    const o = original(m);
    return (
      <>
        <span className="block">{t('reserves.reason', { reason: m.reason ?? '' })}</span>
        {o && <span className="text-on-surface-variant block">{t('reserves.reverses', moveValues(r, o, t, lang))}</span>}
      </>
    );
  };
  const marks = (m: ReserveMove) => (
    <>
      {m.reversed_by && (
        <Badge variant="outline" data-reversed="" className="ms-2 align-middle">
          {t('reserves.reversed')}
        </Badge>
      )}
      {m.hints.map((code) => (
        <SmallHint key={code} code={code} values={{ last: m.year + 2 }} />
      ))}
    </>
  );
  const action = (m: ReserveMove) =>
    may.close &&
    !m.reverses_id &&
    !m.reversed_by && (
      <Button variant="outline" disabled={busy} className="print:hidden" aria-label={t('reserves.reverse.label', moveValues(r, m, t, lang))} onClick={(e) => onReverse(m, e.currentTarget)}>
        {t('reserves.reverse.button')}
      </Button>
    );
  if (xl) {
    return (
      <table className="text-body-medium w-full table-fixed border-collapse print:table-auto">
        <caption className="text-title-small text-start">{title}</caption>
        <colgroup>
          <col className="w-32 print:w-auto" />
          <col className="w-56 print:w-auto" />
          <col className="w-48 print:w-auto" />
          <col />
          <col className="w-40 print:w-auto" />
          {may.close && <col className="w-44 print:hidden" />}
        </colgroup>
        <thead>
          <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
            <th scope="col" className="p-2 text-start">
              {t('reserves.col.day')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('reserves.col.kind')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('reserves.col.body')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('reserves.col.ref')}
            </th>
            <th scope="col" className="p-2 text-end">
              {t('reserves.col.amount')}
            </th>
            {may.close && (
              <th scope="col" className="p-2 print:hidden">
                <span className="sr-only">{t('reserves.col.actions')}</span>
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {r.moves.map((m) => (
            <tr key={m.id} data-move={m.id} className="border-outline-variant border-b align-top">
              <td className="p-2 whitespace-nowrap">{formatDay(moveDay(m), lang)}</td>
              <td className="p-2 break-words">
                {kindText(m)}
                {marks(m)}
              </td>
              <td className="p-2 break-words">{body(m)}</td>
              <td className="p-2 break-words">{detail(m)}</td>
              <td className="p-2 text-end whitespace-nowrap tabular-nums">{formatSigned(signedCents(m), lang)}</td>
              {may.close && <td className="p-2 print:hidden">{action(m)}</td>}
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
        {r.moves.map((m) => (
          <li key={m.id} data-move={m.id} className="bg-surface border-outline-variant flex flex-col gap-2 rounded-medium border p-3">
            <div className="flex items-start justify-between gap-3">
              <div className="flex min-w-0 flex-col">
                <span className="text-body-large break-words">
                  {kindText(m)}
                  {marks(m)}
                </span>
                <span className="text-body-small text-on-surface-variant break-words">
                  {formatDay(moveDay(m), lang)}
                  {m.decided_body && ` · ${body(m)}`}
                </span>
              </div>
              <span className="text-body-large whitespace-nowrap tabular-nums">{formatSigned(signedCents(m), lang)}</span>
            </div>
            {(m.reverses_id || m.decided_ref) && <p className="text-body-medium break-words">{detail(m)}</p>}
            {action(m) && <div className="flex flex-wrap gap-2">{action(m)}</div>}
          </li>
        ))}
      </ul>
    </div>
  );
}
