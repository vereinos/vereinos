import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { keys, useAccounts, useChange, useEntries } from '@/api/hooks';
import { api, ApiError } from '@/lib/api';
import { closeTarget } from '@/lib/festkasse';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import type { Account, Count } from '@/types';
import { ConfirmDialog } from './confirm-dialog';
import { HelpLink } from './page';
import { ChangeError } from './states';

/**
 * "Kasse schließen" after a count: asks where the counted balance goes
 * (the source of the last transfer in, else the first other active cash
 * box) and names what follows, then books it back on the day of the
 * count and deactivates the box in one call. onDone gets the message and
 * the account the balance went to. With countLink a refusal for want of
 * a fitting count links to the count page.
 */
export function CloseBoxDialog({
  account,
  count,
  countLink = false,
  onClose,
  onDone,
}: {
  account: Account;
  count: Count;
  countLink?: boolean;
  onClose: () => void;
  onDone: (message: string, targetId: string) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const id = useId();
  const accounts = useAccounts(null);
  const entries = useEntries(account.id, Number(count.counted_on.slice(0, 4)));
  const others = (accounts.data?.accounts ?? []).filter((a) => a.active && a.id !== account.id);
  const suggested = accounts.data && entries.data ? closeTarget(account, accounts.data.accounts, entries.data.pages.flatMap((p) => p.entries)) : null;
  const [chosen, setChosen] = useState<string | null>(null);
  const target = chosen ?? suggested ?? '';
  const targetAccount = others.find((a) => a.id === target);
  const sending = useRef(false);
  const close = useChange(
    (to: string) => api.closeCashBox(account.id, to, count.counted_on),
    [keys.accounts, keys.entries, keys.overview, keys.counts, keys.subCash],
  );
  const amount = formatCents(count.counted_cents, lang);
  const targetName = targetAccount ? t('ledger.accountChip', { code: targetAccount.code, name: targetAccount.name }) : '…';

  const confirm = async () => {
    if (sending.current || !targetAccount) return;
    sending.current = true;
    try {
      await close.mutateAsync(targetAccount.id);
      onDone(
        count.counted_cents > 0
          ? t('closeBox.closed', { code: account.code, amount, target: targetName })
          : t('closeBox.closedEmpty', { code: account.code }),
        targetAccount.id,
      );
    } catch {
      // The dialog shows close.error and stays open.
    } finally {
      sending.current = false;
    }
  };

  const loading = accounts.isPending || entries.isPending;
  const day = formatDay(count.counted_on, lang);
  const countEntry = count.entry;
  const recount = close.error instanceof ApiError && (close.error.code === 'not_counted' || close.error.code === 'count_stale');
  return (
    <ConfirmDialog
      open
      title={t('closeBox.title', { code: account.code })}
      text={count.counted_cents > 0 ? t('closeBox.text', { day, amount, target: targetName }) : t('closeBox.textEmpty')}
      confirm={t('closeBox.confirm')}
      busy={close.isPending || loading || !targetAccount}
      hold
      onCancel={onClose}
      onConfirm={() => void confirm()}
    >
      <div className="mb-4 flex flex-col gap-3">
        {countEntry && <p className="text-body-medium">{t('closeBox.entryBooked', { docNo: countEntry.doc_no })}</p>}
        {!loading && others.length === 0 ? (
          <p className="text-body-medium text-error">{t('closeBox.noTarget')}</p>
        ) : (
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${id}-target`} className="text-label-large">
              {t('closeBox.target')}
            </label>
            <Select id={`${id}-target`} value={target} disabled={loading || close.isPending} onChange={(e) => setChosen(e.target.value)}>
              {others.map((a) => (
                <option key={a.id} value={a.id}>
                  {t('ledger.accountChip', { code: a.code, name: a.name })}
                </option>
              ))}
            </Select>
          </div>
        )}
        <HelpLink href="/hilfe/finanzen-festkasse#schliessen" label={t('closeBox.help')} className="-ms-3 self-start" />
        <ChangeError error={close.error} context="close" />
        {countLink && recount && (
          <Button asChild variant="outline" className="self-start">
            <Link to={`/count?account=${encodeURIComponent(account.id)}`}>{t('closeBox.toCount')}</Link>
          </Button>
        )}
      </div>
    </ConfirmDialog>
  );
}
