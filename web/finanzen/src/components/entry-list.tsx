import { ChevronDown } from 'lucide-react';
import { type ReactNode, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { HelpLink } from '@/components/page';
import { adds } from '@/lib/balance';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import { categoryName } from '@/lib/names';
import { useWide } from '@/lib/wide';
import type { Account, Category, CostCenter, Entry } from '@/types';

/** Whether an entry can be reversed: neither a reversal nor reversed already nor a carry correction (409 carry_correction). */
export function reversible(e: Entry): boolean {
  return e.reverses_id === null && e.reversed_by_id === null && !e.carry_correction;
}

/**
 * The cash book of an account: cards below 840 px, a table from there.
 * Each entry with its number, day, kind, amount, text, lines (area,
 * category, cost centre), the marks late, reversed, reversal of or
 * carry correction (with its reason), and its source; with balances (one per entry) the balance after it,
 * described by the note balanceNoteId names and with balanceHelp (a
 * small help link) at its heading and at each card. With onReverse every
 * reversible entry has "Stornieren" (off while lockId names the note that
 * says why); where mayReverse says no (a transfer with its other half on
 * a cash box the session does not keep), a short note with a help link
 * stands there instead. Where closedBox names a closed cash box of the
 * entry or of the other half of its transfer (409 cash_box_closed,
 * F3a-v), ClosedBoxNote says so in one line. An entry waiting names, an entry with an open
 * approval of its reversal (F4d), is marked so and has "Zur Freigabe"
 * instead of "Stornieren".
 */
export function EntryList({
  entries,
  categories,
  costCenters,
  balances,
  balanceNoteId,
  balanceHelp,
  onReverse,
  mayReverse,
  lockId,
  waiting,
  closedBox,
  fourEyes,
  setup,
}: {
  entries: readonly Entry[];
  balances?: readonly number[];
  balanceNoteId?: string;
  balanceHelp?: ReactNode;
  categories: ReadonlyMap<string, Category>;
  costCenters: ReadonlyMap<string, CostCenter>;
  onReverse?: (e: Entry) => void;
  mayReverse?: (e: Entry) => boolean;
  lockId?: string;
  waiting?: ReadonlySet<string>;
  closedBox?: (e: Entry) => Account | undefined;
  fourEyes?: boolean;
  setup?: boolean;
}) {
  const { t, i18n } = useTranslation();
  const wide = useWide();
  const lang = i18n.language;
  const balance = (i: number) => (balances?.[i] === undefined ? '' : formatCents(balances[i], lang));
  const byId = new Map(entries.map((e) => [e.id, e]));
  const amount = (e: Entry) => formatCents(adds(e.kind) ? e.amount_cents : -e.amount_cents, lang);
  const marks = (e: Entry) => {
    const original = e.reverses_id ? byId.get(e.reverses_id) : undefined;
    return (
      <div className="flex flex-wrap gap-1">
        {e.reverses_id && (
          <Badge variant="outline">{original ? t('ledger.mark.reversalOf', { number: original.doc_no }) : t('ledger.mark.reversal')}</Badge>
        )}
        {e.reversed_by_id && <Badge variant="destructive">{t('ledger.mark.reversed')}</Badge>}
        {waiting?.has(e.id) && <Badge variant="tertiary">{t('ledger.mark.pending')}</Badge>}
        {e.late && <Badge variant="tertiary">{t('ledger.mark.late')}</Badge>}
        {e.carry_correction && <Badge variant="tertiary">{t('ledger.mark.carry')}</Badge>}
        <Badge variant="secondary">{t(`ledger.source.${e.source}`)}</Badge>
      </div>
    );
  };
  const lines = (e: Entry) =>
    e.lines.length > 0 && (
      <ul className="text-body-small text-on-surface-variant flex flex-col gap-0.5">
        {e.lines.map((l) => {
          const c = categories.get(l.category_id);
          const cc = l.cost_center_id ? costCenters.get(l.cost_center_id) : undefined;
          const parts = [t(`area.name.${l.area}`), c ? categoryName(c, lang) : t('ledger.unknownCategory')];
          if (cc) parts.push(cc.name);
          if (e.lines.length > 1) parts.push(formatCents(l.amount_cents, lang));
          return <li key={l.line_no}>{parts.join(' · ')}</li>;
        })}
      </ul>
    );
  const carry = (e: Entry) =>
    e.carry_correction && (
      <p className="text-body-small text-on-surface-variant break-words">
        {t('ledger.carryReason', { year: e.carry_correction.closed_year, reason: e.carry_correction.reason })}
      </p>
    );
  const reverse = (e: Entry) => {
    if (!onReverse || !reversible(e)) return null;
    if (waiting?.has(e.id)) {
      return (
        <Button asChild variant="outline" className="self-start">
          <Link to="/approvals" aria-label={t('ledger.toApprovalLabel', { number: e.doc_no })}>
            {t('ledger.toApproval')}
          </Link>
        </Button>
      );
    }
    if (mayReverse && !mayReverse(e)) {
      return (
        <p className="text-body-medium text-on-surface-variant">
          <span>{t('ledger.reversePairForeign')}</span>{' '}
          <HelpLink
            href="/hilfe/finanzen-teilkasse#umbuchung"
            label={t('ledger.reversePairWhy')}
            ariaLabel={t('ledger.reversePairWhyLabel', { number: e.doc_no })}
            className="-my-3 px-1 align-middle"
          />
        </p>
      );
    }
    const closed = closedBox?.(e);
    if (closed) return <ClosedBoxNote entry={e} box={closed} fourEyes={fourEyes} setup={setup} />;
    return (
      <Button
        variant="outline"
        className="self-start"
        onClick={() => onReverse(e)}
        disabled={lockId !== undefined}
        aria-describedby={lockId}
        aria-label={t('ledger.reverseLabel', { number: e.doc_no })}
      >
        {t('ledger.reverse')}
      </Button>
    );
  };

  if (wide) {
    return (
      <div className="overflow-x-auto">
        <table className="text-body-medium w-full border-collapse" aria-describedby={balanceNoteId}>
          <thead>
            <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
              <th scope="col" className="p-2 text-start">{t('ledger.col.number')}</th>
              <th scope="col" className="p-2 text-start">{t('ledger.col.day')}</th>
              <th scope="col" className="p-2 text-start">{t('ledger.col.kind')}</th>
              <th scope="col" className="p-2 text-end">{t('ledger.col.amount')}</th>
              {balances && (
                <th scope="col" className="p-2 text-end">
                  <span className="inline-flex items-center justify-end gap-1 whitespace-nowrap">
                    <span>{t('ledger.col.balance')}</span>
                    {balanceHelp}
                  </span>
                </th>
              )}
              <th scope="col" className="p-2 text-start">{t('ledger.col.text')}</th>
              <th scope="col" className="p-2 text-start">{t('ledger.col.marks')}</th>
              {onReverse && <th scope="col" className="p-2 text-start"><span className="sr-only">{t('ledger.col.actions')}</span></th>}
            </tr>
          </thead>
          <tbody>
            {entries.map((e, i) => (
              <tr key={e.id} className="border-outline-variant border-b align-top">
                <td className="p-2 whitespace-nowrap tabular-nums">{e.doc_no}</td>
                <td className="p-2 whitespace-nowrap">{formatDay(e.booked_on, lang)}</td>
                <td className="p-2">{t(`ledger.kind.${e.kind}`)}</td>
                <td className="p-2 text-end whitespace-nowrap tabular-nums">{amount(e)}</td>
                {balances && <td className="p-2 text-end whitespace-nowrap tabular-nums">{balance(i)}</td>}
                <td className="p-2">
                  <div className="flex flex-col gap-1">
                    <span className="break-words">{e.text}</span>
                    {lines(e)}
                    {carry(e)}
                  </div>
                </td>
                <td className="p-2">{marks(e)}</td>
                {onReverse && <td className="p-2">{reverse(e)}</td>}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );
  }
  return (
    <ul className="flex flex-col gap-3" aria-describedby={balanceNoteId}>
      {entries.map((e, i) => (
        <li key={e.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <span className="text-title-medium tabular-nums">{e.doc_no}</span>
            <span className="text-title-medium tabular-nums">{amount(e)}</span>
          </div>
          <div className="text-body-medium text-on-surface-variant flex flex-wrap gap-x-3">
            <span>{formatDay(e.booked_on, lang)}</span>
            <span>{t(`ledger.kind.${e.kind}`)}</span>
          </div>
          <p className="text-body-large break-words">{e.text}</p>
          {lines(e)}
          {carry(e)}
          {balances && (
            <div className="text-body-medium flex flex-wrap items-center justify-between gap-x-3">
              <span className="text-on-surface-variant inline-flex items-center">
                <span>{t('ledger.col.balance')}</span>
                {balanceHelp}
              </span>
              <span className="tabular-nums whitespace-nowrap">{balance(i)}</span>
            </div>
          )}
          {marks(e)}
          {reverse(e)}
        </li>
      ))}
    </ul>
  );
}

/**
 * The note on an entry of a closed cash box (F3a-v): one line, and
 * "Warum? Wie weiter?" opens why, the next step (fourEyes: a second
 * person confirms the reactivation and the reversal), with setup a link
 * to the accounts or else whom to ask, and a help link.
 */
function ClosedBoxNote({ entry, box, fourEyes, setup }: { entry: Entry; box: Account; fourEyes?: boolean; setup?: boolean }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const panel = useId();
  return (
    <div data-closed-box="" className="text-body-medium flex flex-col items-start">
      <p className="break-words">{t('ledger.reverseClosed', { name: box.name })}</p>
      <Button
        variant="ghost"
        className="-ms-3 px-3 whitespace-normal"
        aria-expanded={open}
        aria-controls={panel}
        aria-label={t('ledger.reverseClosedWhyLabel', { number: entry.doc_no })}
        onClick={() => setOpen(!open)}
      >
        {t('ledger.reverseClosedWhy')}
        <ChevronDown aria-hidden="true" className={open ? 'rotate-180' : undefined} />
      </Button>
      <div id={panel} hidden={!open} className="flex flex-col items-start gap-1">
        <p className="text-on-surface-variant break-words">{t('ledger.reverseClosedReason')}</p>
        <p className="text-on-surface-variant break-words">
          {t(fourEyes ? 'ledger.reverseClosedNextFourEyes' : 'ledger.reverseClosedNext')}
          {!setup && ` ${t('ledger.reverseClosedAsk')}`}
        </p>
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          {setup && (
            <Button asChild variant="outline">
              <Link to="/accounts" aria-label={t('ledger.toAccountsLabel', { number: entry.doc_no })}>
                {t('ledger.toAccounts')}
              </Link>
            </Button>
          )}
          <HelpLink
            href="/hilfe/finanzen-festkasse#storno"
            label={t('ledger.reverseClosedHelp')}
            ariaLabel={t('ledger.reverseClosedHelpLabel', { number: entry.doc_no })}
            className="max-w-full py-2 text-start whitespace-normal"
          />
        </div>
      </div>
    </div>
  );
}
