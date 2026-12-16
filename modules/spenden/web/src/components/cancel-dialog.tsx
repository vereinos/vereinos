import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { keys, useChange } from '@/api/hooks';
import { api } from '@/lib/api';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import { CANCEL_REASONS, type CancelReason, type Donation } from '@/types';
import { FormDialog } from './form-dialog';
import { focusFirstError } from './yes-no';

/**
 * Cancels a donation with a reason, which must be chosen. The request goes
 * out once: the button is off while it runs, and a second submit is
 * ignored.
 */
export function CancelDialog({ donation, onClose, onDone }: { donation: Donation | null; onClose: () => void; onDone: (message: string) => void }) {
  const { t, i18n } = useTranslation();
  const id = useId();
  const [reason, setReason] = useState<CancelReason | null>(null);
  const [missing, setMissing] = useState(false);
  const sent = useRef(false);
  const formRef = useRef<HTMLDivElement>(null);
  const cancel = useChange((v: { id: string; reason: CancelReason }) => api.cancelDonation(v.id, v.reason), [keys.donations, keys.donors]);
  const close = () => {
    setReason(null);
    setMissing(false);
    sent.current = false;
    cancel.reset();
    onClose();
  };
  const submit = () => {
    if (!donation || sent.current) return;
    if (!reason) {
      setMissing(true);
      focusFirstError(formRef.current);
      return;
    }
    sent.current = true;
    cancel.mutate(
      { id: donation.id, reason },
      {
        onSuccess: () => {
          close();
          onDone(t('donations.cancelled'));
        },
        onError: () => {
          sent.current = false;
        },
      },
    );
  };
  const lang = i18n.language;
  return (
    <FormDialog
      open={donation !== null}
      title={t('donations.cancelTitle')}
      submit={t('donations.cancelSubmit')}
      busy={cancel.isPending}
      error={cancel.error}
      onSubmit={submit}
      onClose={close}
    >
      {donation && (
        <div ref={formRef} className="flex flex-col gap-3">
          <p className="text-body-medium text-on-surface-variant">
            {t('donations.cancelText', { date: formatDay(donation.received_on, lang), amount: formatCents(donation.amount_cents, lang) })}
          </p>
          <fieldset
            className="flex flex-col gap-1"
            aria-invalid={missing ? true : undefined}
            aria-describedby={missing ? `${id}-error` : undefined}
          >
            <legend className="text-label-large mb-1">{t('donations.cancelReason')}</legend>
            {CANCEL_REASONS.map((r) => (
              <label key={r} className="text-body-large flex min-h-12 items-center gap-3">
                <input
                  type="radio"
                  name={`${id}-reason`}
                  className="accent-primary size-5"
                  checked={reason === r}
                  onChange={() => {
                    setReason(r);
                    setMissing(false);
                  }}
                />
                {t(`cancelReason.${r}`)}
              </label>
            ))}
            {missing && (
              <p id={`${id}-error`} className="text-body-small text-error">
                {t('donations.cancelReasonMissing')}
              </p>
            )}
          </fieldset>
        </div>
      )}
    </FormDialog>
  );
}
