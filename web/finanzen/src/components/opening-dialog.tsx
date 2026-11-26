import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Input } from '@vereinos/ui/components/input';
import { keys, useChange } from '@/api/hooks';
import { api } from '@/lib/api';
import { centsText, formatSigned } from '@/lib/money';
import { amountKeyboard, parseOpening } from '@/lib/setup';
import type { Account } from '@/types';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { HelpLink } from './page';
import { focusFirstError } from './yes-no';

/**
 * Sets the opening balance of an account on 1 January of year: the
 * balance of the statement or the count of 31 December. A bank account
 * may be below zero, a cash box not. When the year has entries on the
 * account the server keeps the old one (opening_locked), and the dialog
 * says so. The call goes out once; onDone gets the message.
 */
export function OpeningDialog({ account, year, onClose, onDone }: { account: Account; year: number; onClose: () => void; onDone: (message: string) => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const [amount, setAmount] = useState(account.opening_cents === null ? '' : centsText(account.opening_cents, lang));
  const [error, setError] = useState<string | undefined>();
  const sent = useRef(false);
  const box = useRef<HTMLDivElement>(null);
  const set = useChange((cents: number) => api.setOpening(account.id, year, cents), [keys.accounts, keys.overview]);
  const submit = () => {
    if (sent.current) return;
    const parsed = parseOpening(amount, account.kind);
    if ('error' in parsed) {
      setError(t(parsed.error));
      focusFirstError(box.current);
      return;
    }
    setError(undefined);
    sent.current = true;
    set.mutate(parsed.cents, {
      onSuccess: () => onDone(t('accounts.openingSaved', { code: account.code, year, amount: formatSigned(parsed.cents, lang) })),
      onError: () => {
        sent.current = false;
      },
    });
  };
  return (
    <FormDialog
      open
      title={t('accounts.form.openingTitle', { code: account.code, year })}
      submit={t('action.save')}
      busy={set.isPending}
      error={set.error}
      hold
      onSubmit={submit}
      onClose={onClose}
    >
      <div ref={box} className="flex flex-col gap-3">
        <p className="text-body-medium text-on-surface-variant">{t('accounts.form.openingText')}</p>
        <HelpLink href="/hilfe/finanzen-einrichten#anfangsbestand" label={t('accounts.form.openingHelp')} className="-ms-3 self-start" />
        <Field
          label={t('form.amount')}
          hint={account.kind === 'BANK' ? t('accounts.form.openingBankHint') : t('accounts.form.openingCashHint')}
          error={error}
        >
          <Input
            value={amount}
            {...amountKeyboard(account.kind)}
            autoComplete="off"
            onChange={(e) => {
              setAmount(e.target.value);
              setError(undefined);
            }}
          />
        </Field>
      </div>
    </FormDialog>
  );
}
