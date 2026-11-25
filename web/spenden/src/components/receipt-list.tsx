import { type ReactNode, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import { useWide } from '@/lib/wide';
import { MAX_PRINT, type Receipt } from '@/types';
import type { NamedDonor } from './donor-picker';
import { IssueDialog, type IssueTarget } from './issue-dialog';
import { PrintDialog } from './print-dialog';
import { RevokeDialog } from './revoke-dialog';

/** The steps on a receipt, given only with spenden.bestaetigen. lockId/revokeLockId: the note that says why they are off. */
export interface ReceiptActions {
  onPrint: (r: Receipt) => void;
  onRevoke: (r: Receipt) => void;
  onReplace: (r: Receipt) => void;
  /** Set while issuing is locked: the id of the note. */
  issueLockId?: string;
  /** Set while revoking is locked (restore): the id of the note. */
  revokeLockId?: string;
}

/** The choice of receipts to print together, at most MAX_PRINT. */
export interface Selection {
  ids: ReadonlySet<string>;
  toggle: (id: string) => void;
}

function StateBadge({ r }: { r: Receipt }) {
  const { t } = useTranslation();
  if (r.state === 'ISSUED') return <Badge variant="secondary">{t('receiptState.ISSUED')}</Badge>;
  return <Badge variant="destructive">{t(r.replaced_by ? 'receiptState.REPLACED' : 'receiptState.REVOKED')}</Badge>;
}

/**
 * Receipts by number: cards below 840 px, a table from there. Without
 * actions (only spenden.lesen) nothing but the list; revoked receipts
 * cannot be chosen to print.
 */
export function ReceiptList({
  receipts,
  donors,
  showDonor,
  actions,
  selection,
}: {
  receipts: readonly Receipt[];
  donors: ReadonlyMap<string, NamedDonor>;
  showDonor: boolean;
  actions?: ReceiptActions;
  selection?: Selection;
}) {
  const { t, i18n } = useTranslation();
  const wide = useWide();
  const lang = i18n.language;
  const name = (r: Receipt) => donors.get(r.donor_id)?.name ?? t('donors.member');
  const donor = (r: Receipt) => (
    <Link to={`/donor?id=${encodeURIComponent(r.donor_id)}`} className="text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline">
      {name(r)}
    </Link>
  );
  const full = selection !== undefined && selection.ids.size >= MAX_PRINT;
  const pick = (r: Receipt) =>
    selection && r.state === 'ISSUED' ? (
      <label className="inline-flex min-h-12 min-w-12 items-center justify-center">
        <input
          type="checkbox"
          className="accent-primary size-5"
          checked={selection.ids.has(r.id)}
          disabled={full && !selection.ids.has(r.id)}
          onChange={() => selection.toggle(r.id)}
          aria-label={t('receipts.pick', { number: r.number })}
        />
      </label>
    ) : null;
  const buttons = (r: Receipt): ReactNode => {
    if (!actions) return null;
    if (r.state === 'ISSUED') {
      return (
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" onClick={() => actions.onPrint(r)} aria-label={t('receipts.printLabel', { number: r.number })}>
            {t('receipts.print')}
          </Button>
          <Button
            variant="outline"
            onClick={() => actions.onRevoke(r)}
            disabled={actions.revokeLockId !== undefined}
            aria-describedby={actions.revokeLockId}
            aria-label={t('receipts.revokeLabel', { number: r.number })}
          >
            {t('receipts.revoke')}
          </Button>
        </div>
      );
    }
    if (r.replaced_by) return null;
    return (
      <Button
        variant="outline"
        onClick={() => actions.onReplace(r)}
        disabled={actions.issueLockId !== undefined || donors.get(r.donor_id)?.donor.blocked === true}
        aria-describedby={actions.issueLockId}
        aria-label={t('receipts.replaceLabel', { number: r.number })}
      >
        {t('receipts.replace')}
      </Button>
    );
  };

  if (wide) {
    return (
      <div className="overflow-x-auto">
        <table className="text-body-medium w-full border-collapse">
          <thead>
            <tr className="text-label-large text-on-surface-variant border-outline-variant border-b text-start">
              {selection && (
                <th scope="col" className="p-2 text-start">
                  <span className="sr-only">{t('receipts.col.pick')}</span>
                </th>
              )}
              <th scope="col" className="p-2 text-start">{t('receipts.col.number')}</th>
              <th scope="col" className="p-2 text-start">{t('receipts.col.kind')}</th>
              {showDonor && <th scope="col" className="p-2 text-start">{t('receipts.col.donor')}</th>}
              <th scope="col" className="p-2 text-start">{t('receipts.col.day')}</th>
              <th scope="col" className="p-2 text-end">{t('receipts.col.amount')}</th>
              <th scope="col" className="p-2 text-start">{t('receipts.col.state')}</th>
              <th scope="col" className="p-2 text-start">{t('receipts.col.source')}</th>
              {actions && (
                <th scope="col" className="p-2 text-start">
                  <span className="sr-only">{t('receipts.col.actions')}</span>
                </th>
              )}
            </tr>
          </thead>
          <tbody>
            {receipts.map((r) => (
              <tr key={r.id} className="border-outline-variant border-b">
                {selection && <td className="p-2">{pick(r)}</td>}
                <td className="p-2 whitespace-nowrap tabular-nums">{r.number}</td>
                <td className="p-2">{t(`receiptKind.${r.kind}`)}</td>
                {showDonor && <td className="p-2">{donor(r)}</td>}
                <td className="p-2 whitespace-nowrap">{formatDay(r.issued_on, lang)}</td>
                <td className="p-2 text-end whitespace-nowrap tabular-nums">{formatCents(r.total_cents, lang)}</td>
                <td className="p-2">
                  <StateBadge r={r} />
                </td>
                <td className="p-2">{t(`addressSource.${r.address_source}`)}</td>
                {actions && <td className="p-2">{buttons(r)}</td>}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );
  }
  return (
    <ul className="flex flex-col gap-3">
      {receipts.map((r) => (
        <li key={r.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="flex items-center gap-2">
              {pick(r)}
              <span className="text-title-medium tabular-nums">{r.number}</span>
            </span>
            <span className="text-title-medium tabular-nums">{formatCents(r.total_cents, lang)}</span>
          </div>
          {showDonor && <div className="text-body-large">{donor(r)}</div>}
          <div className="text-body-medium text-on-surface-variant flex flex-wrap gap-x-3">
            <span>{t(`receiptKind.${r.kind}`)}</span>
            <span>{formatDay(r.issued_on, lang)}</span>
            <span>{t(`addressSource.${r.address_source}`)}</span>
          </div>
          <StateBadge r={r} />
          {buttons(r)}
        </li>
      ))}
    </ul>
  );
}

/**
 * The dialogs of the steps on receipts and the actions that open them,
 * for a page that lists receipts. onMessage gets the result of a step.
 */
export function useReceiptDialogs(donors: ReadonlyMap<string, NamedDonor>, onMessage: (m: string) => void) {
  const [printing, setPrinting] = useState<readonly Receipt[] | null>(null);
  const [revoking, setRevoking] = useState<Receipt | null>(null);
  const [replacing, setReplacing] = useState<IssueTarget | null>(null);
  const open = {
    print: (rs: readonly Receipt[]) => setPrinting(rs),
    revoke: (r: Receipt) => setRevoking(r),
    replace: (r: Receipt) => {
      const d = donors.get(r.donor_id);
      if (d) setReplacing({ kind: 'replace', receipt: r, donor: d.donor, name: d.name });
    },
  };
  const dialogs = (
    <>
      <PrintDialog
        receipts={printing}
        onClose={() => setPrinting(null)}
        onDone={(m) => {
          setPrinting(null);
          onMessage(m);
        }}
      />
      <RevokeDialog receipt={revoking} onClose={() => setRevoking(null)} onDone={onMessage} />
      <IssueDialog
        target={replacing}
        onClose={() => setReplacing(null)}
        onDone={(m) => {
          setReplacing(null);
          onMessage(m);
        }}
      />
    </>
  );
  return { open, dialogs };
}
