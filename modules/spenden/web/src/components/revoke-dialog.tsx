import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Textarea } from '@vereinos/ui/components/textarea';
import { keys, useChange } from '@/api/hooks';
import { api } from '@/lib/api';
import { validText } from '@/lib/limits';
import { MAX_REVOKE_REASON, type Receipt } from '@/types';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { HelpLink } from './page';
import { focusFirstError } from './yes-no';

/**
 * Revokes a receipt with a reason (1–200 characters) and a box. The reason
 * is only sent, never shown again; the mutation leaves the cache at once
 * (forget). After it the message asks to reclaim the original.
 */
export function RevokeDialog({ receipt, onClose, onDone }: { receipt: Receipt | null; onClose: () => void; onDone: (message: string) => void }) {
  const { t } = useTranslation();
  const id = useId();
  const formRef = useRef<HTMLDivElement>(null);
  const [reason, setReason] = useState('');
  const [box, setBox] = useState(false);
  const [problems, setProblems] = useState<{ reason?: boolean; box?: boolean }>({});
  const sent = useRef(false);
  const revoke = useChange((v: { id: string; reason: string }) => api.revokeReceipt(v.id, v.reason), [keys.receipts, keys.donations], { forget: true });
  const close = () => {
    setReason('');
    setBox(false);
    setProblems({});
    sent.current = false;
    revoke.reset();
    onClose();
  };
  const submit = () => {
    if (!receipt || sent.current) return;
    const p = { reason: !validText(reason, MAX_REVOKE_REASON), box: !box };
    setProblems(p);
    if (p.reason || p.box) {
      focusFirstError(formRef.current);
      return;
    }
    sent.current = true;
    revoke.mutate(
      { id: receipt.id, reason: reason.trim() },
      {
        onSuccess: (r) => {
          const hints = r.hints.map((h) => t(`hint.${h}`));
          close();
          onDone([t('revoke.done', { number: receipt.number }), ...hints].join(' '));
        },
        onError: () => {
          sent.current = false;
        },
      },
    );
  };
  const length = [...reason.trim()].length;
  return (
    <FormDialog
      open={receipt !== null}
      title={t('revoke.title', { number: receipt?.number ?? '' })}
      submit={t('revoke.submit')}
      busy={revoke.isPending}
      error={revoke.error}
      errorContext="receipt"
      onSubmit={submit}
      onClose={close}
    >
      {receipt && (
        <div ref={formRef} className="flex flex-col gap-3">
          <p className="text-body-medium text-on-surface-variant">{t('revoke.text')}</p>
          <Field
            label={t('revoke.reason')}
            hint={t('revoke.reasonHint', { count: length, max: MAX_REVOKE_REASON })}
            error={problems.reason ? t('revoke.reasonInvalid', { max: MAX_REVOKE_REASON }) : undefined}
          >
            <Textarea
              rows={3}
              value={reason}
              maxLength={MAX_REVOKE_REASON}
              onChange={(e) => {
                setReason(e.target.value);
                setProblems((p) => ({ ...p, reason: false }));
              }}
            />
          </Field>
          <div className="flex flex-col gap-1">
            <label className="text-body-large flex min-h-12 items-start gap-3">
              <input
                type="checkbox"
                className="accent-primary mt-1 size-5 shrink-0"
                checked={box}
                onChange={(e) => {
                  setBox(e.target.checked);
                  setProblems((p) => ({ ...p, box: false }));
                }}
                aria-invalid={problems.box ? true : undefined}
                aria-describedby={problems.box ? `${id}-box` : undefined}
              />
              <span>{t('revoke.box', { number: receipt.number })}</span>
            </label>
            {problems.box && (
              <p id={`${id}-box`} className="text-body-small text-error ms-8">
                {t('issue.boxMissing')}
              </p>
            )}
          </div>
          <HelpLink href="/hilfe/spenden-bestaetigungen#widerruf" className="-ms-3 self-start" />
        </div>
      )}
    </FormDialog>
  );
}
