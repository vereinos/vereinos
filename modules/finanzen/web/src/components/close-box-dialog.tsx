import { Users } from 'lucide-react';
import { type ReactNode, useId, useRef, useState } from 'react';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { useTranslation } from 'react-i18next';
import { Select } from '@vereinos/ui/components/select';
import { keys, useAccounts, useChange, useEntries, useMe } from '@/api/hooks';
import { api, ApiError } from '@/lib/api';
import { noticeKey, useApprovalNotice } from '@/lib/approval-notice';
import { closeIsLate, closeTarget, RECOUNT_CODES } from '@/lib/festkasse';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import type { Account, Count } from '@/types';
import { ConfirmDialog } from './confirm-dialog';
import { HelpLink } from './page';
import { ChangeError } from './states';

/** How a page lets the box be counted again: "link" to the count page, or a function that starts a new count on the page itself. */
export type Recount = 'link' | (() => void);

/**
 * "Kasse schließen" after a count: asks where the counted balance goes
 * (the source of the last transfer in, else the first other active cash
 * box) and names what follows, then books it back on the day of the
 * count and deactivates the box in one call. A day of the count before
 * today is named as such, and when the return will be a late entry, the
 * dialog says so. onDone gets the message and the account the balance
 * went to. A refusal whose way out is a new count offers recount. With
 * four eyes on it says a second person must confirm and asks for
 * "Schließen beantragen" (not destructive, the texts say what follows the
 * confirmation); an approval (202, also when the switch changed
 * after the dialog opened) gives onDone the waiting message and no
 * account: the box stays open until then.
 */
export function CloseBoxDialog({
  account,
  count,
  recount,
  onClose,
  onDone,
}: {
  account: Account;
  count: Count;
  recount: Recount;
  onClose: () => void;
  onDone: (message: string, targetId: string | null) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const id = useId();
  const me = useMe().data;
  const today = me?.today ?? '';
  const fourEyes = me?.four_eyes === true;
  const notice = useApprovalNotice();
  const earlier = today !== '' && count.counted_on < today;
  const late = earlier && closeIsLate(count.counted_on, today);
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
    [keys.accounts, keys.entries, keys.overview, keys.counts, keys.subCash, keys.approvals, keys.me],
  );
  const amount = formatCents(count.counted_cents, lang);
  const day = formatDay(count.counted_on, lang);
  // With four eyes the dialog only asks: what follows the confirmation, and no destructive button.
  const suffix = fourEyes ? 'Approval' : '';
  const targetName = targetAccount ? t('ledger.accountChip', { code: targetAccount.code, name: targetAccount.name }) : '…';

  const confirm = async () => {
    if (sending.current || !targetAccount) return;
    sending.current = true;
    try {
      const res = await close.mutateAsync(targetAccount.id);
      if (res.approval) {
        onDone(t('closeBox.requested', { code: account.code, notice: t(noticeKey(res.notified)) }), null);
        return;
      }
      onDone(
        count.counted_cents > 0
          ? t(earlier ? 'closeBox.closedEarlier' : 'closeBox.closed', { code: account.code, amount, target: targetName, day })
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
  const countEntry = count.entry;
  const again = close.error instanceof ApiError && RECOUNT_CODES.includes(close.error.code ?? '');
  return (
    <ConfirmDialog
      open
      title={t('closeBox.title', { code: account.code })}
      text={
        count.counted_cents > 0
          ? t(`${earlier ? 'closeBox.textEarlier' : 'closeBox.text'}${suffix}`, { day, amount, target: targetName })
          : t(`closeBox.textEmpty${suffix}`)
      }
      confirm={t(fourEyes ? 'closeBox.request' : 'closeBox.confirm')}
      tone={fourEyes ? 'default' : 'destructive'}
      busy={close.isPending || loading || !targetAccount}
      hold
      onCancel={onClose}
      onConfirm={() => void confirm()}
    >
      <div className="mb-4 flex flex-col gap-3">
        {fourEyes && (
          <Alert>
            <Users aria-hidden="true" />
            <AlertDescription>{t('closeBox.fourEyes', { notice })}</AlertDescription>
          </Alert>
        )}
        {late && count.counted_cents > 0 && <p className="text-body-medium">{t('closeBox.lateNote')}</p>}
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
        {again && <RecountAction account={account} recount={recount} />}
      </div>
    </ConfirmDialog>
  );
}

/** The way to count the box (again): a link to the count page, or a button that starts a new count on it. */
export function RecountAction({ account, recount }: { account: Account; recount: Recount }): ReactNode {
  const { t } = useTranslation();
  if (recount === 'link') {
    return (
      <Button asChild variant="outline" className="self-start">
        <Link to={`/count?account=${encodeURIComponent(account.id)}`}>{t('closeBox.toCount')}</Link>
      </Button>
    );
  }
  return (
    <Button variant="outline" className="self-start" onClick={recount}>
      {t('closeBox.countAgain')}
    </Button>
  );
}
