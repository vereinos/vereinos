import { ArrowLeft, Download, Printer } from 'lucide-react';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useParams, useSearchParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useReserve } from '@/api/hooks';
import { Message } from '@/components/message';
import { HelpLink, PageHeader } from '@/components/page';
import { ClubName, PrintedAt } from '@/components/print-head';
import { Row } from '@/components/reserve-figures';
import { ReserveMoves, ScreenLink, SmallHint, useXl } from '@/components/reserve-moves';
import { ChangeError, Empty, ErrorView, Loading, statusOf } from '@/components/states';
import { api } from '@/lib/api';
import { saveFile } from '@/lib/files';
import { RESERVE_HISTORY_HELP, RESERVES_HELP } from '@/lib/help';
import { formatCents } from '@/lib/money';
import { reserveMovesCSVName } from '@/lib/reserves';
import type { ReserveDetail, ReserveYearFigures } from '@/types';

/**
 * One reserve over every year (/reserves/:id?year=…, finanzen.lesen,
 * closed to a sub cash box): kind, name, purpose, planned year and the
 * state after every move, the figures of every year from the first move
 * to the last and every move by year. Only reading: allocations,
 * releases and reversals stay in the list of a year, where year and
 * audit are clear; every move can be saved as CSV (F6-iv). The document
 * title stays generic, the name is free text.
 */
export function ReservePage() {
  const { t } = useTranslation();
  const { id = '' } = useParams();
  const [params] = useSearchParams();
  const asked = /^\d{4}$/.test(params.get('year') ?? '') ? Number(params.get('year')) : null;
  const reserve = useReserve(id);
  const header = <PageHeader title={t('reserve.title')} help={`${RESERVE_HISTORY_HELP}#verlauf`} />;
  if (reserve.isPending) {
    return (
      <>
        {header}
        <Loading />
      </>
    );
  }
  if (reserve.isError) {
    return (
      <>
        {header}
        {statusOf(reserve.error) === 404 ? (
          <Empty title={t('reserve.notFound')} text={t('reserve.notFoundText')}>
            <Button asChild variant="outline">
              <Link to={asked ? `/reserves?year=${asked}` : '/reserves'}>{t('reserves.title')}</Link>
            </Button>
          </Empty>
        ) : (
          <ErrorView error={reserve.error} retry={() => void reserve.refetch()} />
        )}
      </>
    );
  }
  const d = reserve.data;
  // Back to the year the list showed, else to the last year with a move.
  const back = asked ?? d.years.at(-1)?.year ?? null;
  return (
    <>
      <ClubName />
      {header}
      <Button asChild variant="outline" className="self-start print:hidden">
        <Link to={back === null ? '/reserves' : `/reserves?year=${back}`}>
          <ArrowLeft aria-hidden="true" />
          {back === null ? t('reserves.title') : t('reserves.titleYear', { year: back })}
        </Link>
      </Button>
      <PrintedAt />
      <div data-print-reserves="" className="flex flex-col gap-6">
        <Head d={d} />
        <History d={d} />
        <Moves d={d} />
        <Actions d={d} />
      </div>
    </>
  );
}

/** Print and, with a move, the CSV of every move (F6-iv); the file is saved right away, never kept in the browser. */
function Actions({ d }: { d: ReserveDetail }) {
  const { t } = useTranslation();
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<unknown>(null);
  const sending = useRef(false);
  const csv = async () => {
    if (sending.current) return;
    sending.current = true;
    setBusy(true);
    setError(null);
    setMessage(null);
    try {
      const name = reserveMovesCSVName(d.id);
      saveFile((await api.reserveMovesCSV(d.id)).blob, name);
      setMessage(t('overview.csvDone', { name }));
    } catch (e) {
      setError(e);
    } finally {
      sending.current = false;
      setBusy(false);
    }
  };
  return (
    <div className="flex flex-col gap-2 print:hidden">
      <div className="flex flex-col items-stretch gap-2 medium:flex-row medium:items-center">
        <Button variant="outline" onClick={() => window.print()}>
          <Printer aria-hidden="true" />
          {t('reserves.print')}
        </Button>
        {d.moves.length > 0 && (
          <Button variant="outline" disabled={busy} onClick={() => void csv()}>
            <Download aria-hidden="true" />
            {t('reserve.csv')}
          </Button>
        )}
        <HelpLink href={`${RESERVES_HELP}#drucken`} label={t('reserves.printHelp')} className="-ms-3 self-start" />
      </div>
      <Message text={message} />
      <ChangeError error={error} context="reserve" />
    </div>
  );
}

function Head({ d }: { d: ReserveDetail }) {
  const { t, i18n } = useTranslation();
  const id = useId();
  return (
    <section aria-labelledby={id} data-reserve-head="" className="bg-surface-container-low border-outline-variant flex min-w-0 flex-col gap-2 rounded-medium border p-4">
      <h2 id={id} className="text-title-large break-words">
        {d.name}
      </h2>
      <dl className="text-body-medium flex max-w-xl flex-col gap-1">
        <Row label={t('reserves.create.kind')} value={t(`reserves.kind.${d.kind}`)} />
        <Row label={t('reserve.purpose')} value={d.purpose ? <span className="whitespace-pre-line">{d.purpose}</span> : t('reserves.plannedNone')} />
        <Row label={t('reserves.planned')} value={d.planned_year ?? t('reserves.plannedNone')} />
        <Row label={t('reserve.balance')} value={formatCents(d.balance_cents, i18n.language)} amount strong />
      </dl>
      {d.hints.map((code) => (
        <SmallHint key={code} code={code} values={{}} />
      ))}
    </section>
  );
}

/** The figures of every year: a card per year below 1280 px with the state on December 31st large, a table from there. */
function History({ d }: { d: ReserveDetail }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const xl = useXl();
  const id = useId();
  const yearLink = (y: ReserveYearFigures) => (
    <ScreenLink to={`/reserves?year=${y.year}`} label={t('reserves.titleYear', { year: y.year })}>
      {y.year}
    </ScreenLink>
  );
  return (
    <section aria-labelledby={id} data-reserve-history="" className="flex flex-col gap-3">
      <h2 id={id} className="text-title-large">
        {t('reserve.history')}
      </h2>
      {d.years.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('reserve.noMoves')}</p>
      ) : xl ? (
        <table className="text-body-medium w-full border-collapse">
          <thead>
            <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
              <th scope="col" className="p-2 text-start">
                {t('reserves.year')}
              </th>
              {(['opening', 'allocated', 'released', 'closing'] as const).map((k) => (
                <th key={k} scope="col" className="p-2 text-end">
                  {t(`reserves.figures.${k}`)}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {d.years.map((y) => (
              <tr key={y.year} data-year={y.year} className="border-outline-variant border-b">
                <th scope="row" className="p-2 text-start font-normal">
                  {yearLink(y)}
                </th>
                <td className="p-2 text-end whitespace-nowrap tabular-nums">{formatCents(y.opening_cents, lang)}</td>
                <td className="p-2 text-end whitespace-nowrap tabular-nums">{formatCents(y.allocated_cents, lang)}</td>
                <td className="p-2 text-end whitespace-nowrap tabular-nums">{formatCents(y.released_cents, lang)}</td>
                <td className="text-title-small p-2 text-end whitespace-nowrap tabular-nums">{formatCents(y.closing_cents, lang)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : (
        <ul className="flex flex-col gap-3">
          {d.years.map((y) => (
            <li key={y.year} data-year={y.year} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
              <div className="flex flex-wrap items-baseline justify-between gap-x-3">
                <h3 className="text-title-medium">{yearLink(y)}</h3>
                <p data-closing="" className="flex flex-col items-end">
                  <span className="text-label-medium text-on-surface-variant">{t('reserves.figures.closing')}</span>
                  <span className="text-title-large tabular-nums whitespace-nowrap">{formatCents(y.closing_cents, lang)}</span>
                </p>
              </div>
              <dl className="text-body-medium flex flex-col gap-1">
                <Row label={t('reserves.figures.opening')} value={formatCents(y.opening_cents, lang)} amount />
                <Row label={t('reserves.figures.allocated')} value={formatCents(y.allocated_cents, lang)} amount />
                <Row label={t('reserves.figures.released')} value={formatCents(y.released_cents, lang)} amount />
              </dl>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

/** Every move, by year; a year without a move has none to show. */
function Moves({ d }: { d: ReserveDetail }) {
  const { t } = useTranslation();
  const id = useId();
  if (d.moves.length === 0) return null;
  const years = [...new Set(d.moves.map((m) => m.year))];
  return (
    <section aria-labelledby={id} data-reserve-moves="" className="flex flex-col gap-4">
      <h2 id={id} className="text-title-large">
        {t('reserve.moves')}
      </h2>
      {years.map((year) => (
        <div key={year} data-moves-year={year}>
          <ReserveMoves name={d.name} moves={d.moves.filter((m) => m.year === year)} title={t('reserves.moves', { year })} level={3} />
        </div>
      ))}
    </section>
  );
}
