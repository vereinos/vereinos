import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Input } from '@vereinos/ui/components/input';
import { RESERVES_HELP } from '@/lib/help';
import { MAX_REASON, reasonError } from '@/lib/reserves';
import { Check } from './check';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { HelpLink } from './page';

/**
 * The reversal of a move (what names it): the same amount, counting
 * negative, final; a reason of 1–200 characters and the box are needed.
 */
export function ReserveReverseDialog({
  what,
  busy,
  error,
  onClose,
  onReverse,
}: {
  what: string;
  busy: boolean;
  error: unknown;
  onClose: () => void;
  onReverse: (reason: string) => void;
}) {
  const { t } = useTranslation();
  const [reason, setReason] = useState('');
  const [confirmed, setConfirmed] = useState(false);
  const [wrong, setWrong] = useState<string | null>(null);
  const submit = () => {
    if (!confirmed) return;
    const e = reasonError(reason);
    setWrong(e);
    if (!e) onReverse(reason.trim());
  };
  return (
    <FormDialog
      open
      title={t('reserves.reverse.title')}
      submit={t('reserves.reverse.submit')}
      busy={busy}
      disabled={!confirmed}
      error={error}
      errorContext="reserve"
      hold
      onSubmit={submit}
      onClose={onClose}
    >
      <p className="text-body-medium break-words">{what}</p>
      <p className="text-body-medium text-on-surface-variant">{t('reserves.reverse.text')}</p>
      <HelpLink href={`${RESERVES_HELP}#gegeneintrag`} label={t('reserves.reverse.help')} className="-ms-3 self-start" />
      <Field label={t('reserves.reverse.reason')} hint={t('reserves.reverse.reasonHint', { max: MAX_REASON })} error={wrong ? t(wrong, { max: MAX_REASON }) : undefined}>
        <Input
          autoComplete="off"
          value={reason}
          onChange={(e) => {
            setReason(e.target.value);
            setWrong(null);
          }}
        />
      </Field>
      <Check label={t('reserves.reverse.confirm')} checked={confirmed} onChange={setConfirmed} />
    </FormDialog>
  );
}
