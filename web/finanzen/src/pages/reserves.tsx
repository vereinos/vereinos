import { useQueryClient } from '@tanstack/react-query';
import { Download, Info, Printer } from 'lucide-react';
import { type ReactNode, useId, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { keys, useReserves, useYears } from '@/api/hooks';
import { StatusBanners } from '@/components/banners';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Message } from '@/components/message';
import { HelpLink, PageHeader } from '@/components/page';
import { ClubName, PrintedAt } from '@/components/print-head';
import { ReserveCreateDialog } from '@/components/reserve-create-dialog';
import { Figures, Row } from '@/components/reserve-figures';
import { ReserveMoveDialog } from '@/components/reserve-move-dialog';
import { moveValues, ReserveMoves, SmallHint } from '@/components/reserve-moves';
import { ReserveReverseDialog } from '@/components/reserve-reverse-dialog';
import { ChangeError, Empty, ErrorView, Loading } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import { saveFile } from '@/lib/files';
import { RESERVES_HELP } from '@/lib/help';
import { formatCents } from '@/lib/money';
import { byKind, hintKey, reserveYear } from '@/lib/reserves';
import { useReturnFocus } from '@/lib/return-focus';
import { usePermissions } from '@/lib/rights';
import type { ReserveInYear, ReserveKind, ReserveMove, ReserveMoveKind, ReserveYear } from '@/types';

const HELP = RESERVES_HELP;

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
  // Only a reserve with a move is a row of the CSV (printout.ReservesCSV).
  const hasMoves = y.reserves.some((r) => r.has_moves);
  const csv = async () => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    setPageError(null);
    onMessage(null);
    try {
      const name = `ruecklagen-${year}.csv`;
      saveFile((await api.reservesCSV(year)).blob, name);
      onMessage(t('overview.csvDone', { name }));
    } catch (e) {
      setPageError(e);
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };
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
        {hasMoves && (
          <Button variant="outline" disabled={busy} onClick={() => void csv()}>
            <Download aria-hidden="true" />
            {t('reserves.csv')}
          </Button>
        )}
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
          what={t('reserves.reverse.what', moveValues(action.r.name, action.m, t, lang))}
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
          <Link to={`/reserves/${encodeURIComponent(r.id)}?year=${year}`} className="text-primary underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring print:text-inherit print:no-underline">
            {r.name}
          </Link>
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
      {r.moves.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('reserves.noMoves', { year })}</p>
      ) : (
        <ReserveMoves name={r.name} moves={r.moves} title={t('reserves.moves', { year })} busy={busy} onReverse={may.close ? onReverse : undefined} />
      )}
    </li>
  );
}
