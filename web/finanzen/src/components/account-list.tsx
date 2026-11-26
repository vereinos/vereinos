import { useTranslation } from 'react-i18next';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { formatSigned } from '@/lib/money';
import { useWide } from '@/lib/wide';
import type { Account } from '@/types';
import { Empty } from './states';

/** What a control of the list opens: the dialog to change an account, to set its opening balance in year or to assign its roles. */
export type AccountAction = { kind: 'edit'; account: Account } | { kind: 'opening'; account: Account; year: number } | { kind: 'subCash'; account: Account };

/**
 * The accounts with their opening balance in year (none without a year),
 * as cards and from 840 px as a table; "Ändern" and "Anfangsbestand"
 * call onOpen. An account booked in the year (opening_locked) gets a note
 * instead of "Anfangsbestand": the server would keep the old balance;
 * one carried by the closing of the year before (opening_carried) says so.
 * Shared by the page /accounts and the setup wizard. With subCash (only
 * the page) each account names the roles of its sub cash box and offers
 * "Rollen zuordnen"; with subCashUnknown (GET /api/sub-cash failed) it
 * says "nicht geladen" and offers nothing, since a save would replace
 * roles nobody saw.
 */
export function AccountList({
  accounts,
  year,
  onOpen,
  subCash,
  subCashUnknown = false,
}: {
  accounts: Account[];
  year: number | null;
  onOpen: (action: AccountAction, from: HTMLElement) => void;
  /** The names of the roles that keep an account as a sub cash box; null for none. */
  subCash?: (a: Account) => string | null;
  subCashUnknown?: boolean;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const wide = useWide();
  if (accounts.length === 0) return <Empty title={t('accounts.empty')} text={t('accounts.emptyText')} />;

  const opening = (a: Account) => {
    if (a.opening_cents === null) return t('accounts.openingUnset');
    const amount = formatSigned(a.opening_cents, lang);
    return a.opening_cents < 0 ? t('accounts.overdrawn', { amount }) : amount;
  };
  const details = (a: Account) =>
    [
      t(`accounts.kind.${a.kind}`),
      a.cash_mode && t(`accounts.cashMode.${a.cash_mode}`),
      a.iban_last4 && t('accounts.iban', { last4: a.iban_last4 }),
      a.default_area ? t('accounts.area', { area: t(`area.name.${a.default_area}`) }) : t('accounts.noArea'),
    ].filter(Boolean) as string[];
  const subCashLine = (roles: string | null) =>
    subCashUnknown ? t('accounts.subCashUnknown') : roles === null ? t('accounts.subCashNone') : t('accounts.subCash', { roles });
  const subCashCell = (roles: string | null) => (subCashUnknown ? t('accounts.subCashUnknownCell') : (roles ?? t('accounts.subCashNoRoles')));
  const status = (a: Account) => <Badge variant={a.active ? 'secondary' : 'outline'}>{t(a.active ? 'accounts.active' : 'accounts.inactive')}</Badge>;
  const actions = (a: Account, oneLine: boolean) => (
    <div className={oneLine ? 'flex flex-nowrap items-center gap-2' : 'flex flex-wrap items-center gap-2'}>
      <Button variant="outline" aria-label={t('accounts.editLabel', { code: a.code })} onClick={(e) => onOpen({ kind: 'edit', account: a }, e.currentTarget)}>
        {t('action.edit')}
      </Button>
      {year !== null &&
        (a.opening_carried ? (
          <span className="text-body-medium text-on-surface-variant">
            <span aria-hidden="true">{t('accounts.openingCarried', { prev: year - 1 })}</span>
            <span className="sr-only">{t('accounts.openingCarriedLabel', { code: a.code, year, prev: year - 1 })}</span>
          </span>
        ) : a.opening_locked ? (
          <span className="text-body-medium text-on-surface-variant">
            <span aria-hidden="true">{t('accounts.openingLocked')}</span>
            <span className="sr-only">{t('accounts.openingLockedLabel', { code: a.code, year })}</span>
          </span>
        ) : (
          <Button
            variant="outline"
            aria-label={t('accounts.openingLabel', { code: a.code, year })}
            onClick={(e) => onOpen({ kind: 'opening', account: a, year }, e.currentTarget)}
          >
            {t('accounts.opening')}
          </Button>
        ))}
      {subCash && !subCashUnknown && (
        <Button
          variant="outline"
          aria-label={t('accounts.subCashAssignLabel', { code: a.code })}
          onClick={(e) => onOpen({ kind: 'subCash', account: a }, e.currentTarget)}
        >
          {t('accounts.subCashAssign')}
        </Button>
      )}
    </div>
  );

  if (wide) {
    return (
      <div className="overflow-x-auto">
        <table className="text-body-medium w-full border-collapse">
          <thead>
            <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
              <th scope="col" className="p-2 text-start">{t('accounts.col.code')}</th>
              <th scope="col" className="p-2 text-start">{t('accounts.col.name')}</th>
              <th scope="col" className="p-2 text-start">{t('accounts.col.details')}</th>
              <th scope="col" className="p-2 text-start">{t('accounts.col.status')}</th>
              {subCash && <th scope="col" className="p-2 text-start">{t('accounts.col.subCash')}</th>}
              {year !== null && <th scope="col" className="p-2 text-end">{t('accounts.col.opening', { year })}</th>}
              <th scope="col" className="p-2 text-start"><span className="sr-only">{t('accounts.col.actions')}</span></th>
            </tr>
          </thead>
          <tbody>
            {accounts.map((a) => (
              <tr key={a.id} className="border-outline-variant border-b align-top">
                <td className="p-2 whitespace-nowrap">{a.code}</td>
                <td className="p-2 break-words">{a.name}</td>
                <td className="p-2">{details(a).join(' · ')}</td>
                <td className="p-2">{status(a)}</td>
                {subCash && <td className="p-2 break-words">{subCashCell(subCash(a))}</td>}
                {year !== null && <td className="p-2 text-end whitespace-nowrap tabular-nums">{opening(a)}</td>}
                <td className="p-2 whitespace-nowrap" data-account-actions="">
                  {actions(a, true)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );
  }
  return (
    <ul className="flex flex-col gap-3">
      {accounts.map((a) => (
        <li key={a.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <span className="text-title-medium break-words">{t('ledger.accountChip', { code: a.code, name: a.name })}</span>
            {status(a)}
          </div>
          <p className="text-body-medium text-on-surface-variant">{details(a).join(' · ')}</p>
          {subCash && <p className="text-body-medium break-words">{subCashLine(subCash(a))}</p>}
          {year !== null && <p className="text-body-large tabular-nums">{t('accounts.openingLine', { year, amount: opening(a) })}</p>}
          {actions(a, false)}
        </li>
      ))}
    </ul>
  );
}
