import { useQueryClient } from '@tanstack/react-query';
import { type FormEvent, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { openPrintout } from '@vereinos/ui/lib/printout';
import { keys } from '@/api/hooks';
import { api } from '@/lib/api';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import { useOnline } from '@/lib/online';
import type { Donation } from '@/types';
import { ConfirmDialog } from './confirm-dialog';
import { Modal } from './modal';
import { HelpLink } from './page';
import { PrintError } from './print-dialog';
import { focusFirstError } from './yes-no';

/** The donation a simplified proof is for, with the name the lists show. */
export interface ProofTarget {
  donation: Donation;
  name: string;
}

/**
 * Issues a simplified proof in two steps: (1) the preview in a new
 * window, (2) the box "preview checked", then the proof in a new window.
 * Both windows open before the call.
 */
export function ProofDialog({ target, onClose, onDone }: { target: ProofTarget | null; onClose: () => void; onDone: (message: string) => void }) {
  return target ? <ProofSteps key={target.donation.id} target={target} onClose={onClose} onDone={onDone} /> : null;
}

function ProofSteps({ target, onClose, onDone }: { target: ProofTarget; onClose: () => void; onDone: (message: string) => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const online = useOnline();
  const qc = useQueryClient();
  const id = useId();
  const heading = useRef<HTMLHeadingElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const [step, setStep] = useState<'preview' | 'issue'>('preview');
  const [checked, setChecked] = useState(false);
  const [boxMissing, setBoxMissing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);

  useEffect(() => {
    if (step === 'issue') heading.current?.focus();
  }, [step]);

  const preview = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      await openPrintout(() => api.previewProof(target.donation.id));
      setStep('issue');
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };

  const issue = async () => {
    if (busy) return;
    if (!checked) {
      setBoxMissing(true);
      focusFirstError(formRef.current);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await openPrintout(() => api.issueProof(target.donation.id));
      await Promise.all([qc.invalidateQueries({ queryKey: keys.donations }), qc.invalidateQueries({ queryKey: keys.proofs })]);
      onDone(t('proof.done'));
    } catch (e) {
      setError(e);
      setBusy(false);
    }
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (step === 'preview') void preview();
    else void issue();
  };

  return (
    <Modal open labelledBy={`${id}-title`} describedBy={`${id}-step`} onClose={onClose}>
      <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-4">
        <div className="flex flex-col gap-1">
          <h2 ref={heading} id={`${id}-title`} tabIndex={-1} data-autofocus="" className="text-headline-small outline-none">
            {t('proof.title')}
          </h2>
          <p id={`${id}-step`} className="text-body-medium text-on-surface-variant">
            {step === 'preview' ? t('proof.stepPreview') : t('proof.stepIssue')}
          </p>
        </div>
        <dl className="text-body-large grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1">
          <dt className="text-on-surface-variant">{t('issue.donor')}</dt>
          <dd className="break-words">{target.name}</dd>
          <dt className="text-on-surface-variant">{t('issue.what')}</dt>
          <dd>{t('issue.single', { date: formatDay(target.donation.received_on, lang), amount: formatCents(target.donation.amount_cents, lang) })}</dd>
        </dl>
        <p className="text-body-medium">{t('proof.explain')}</p>
        {step === 'preview' ? (
          <p className="text-body-medium text-on-surface-variant">{t('proof.previewText')}</p>
        ) : (
          <div className="flex flex-col gap-2">
            <p className="text-body-medium text-on-surface-variant">{t('proof.issueText')}</p>
            <label className="text-body-large flex min-h-12 items-start gap-3">
              <input
                type="checkbox"
                className="accent-primary mt-1 size-5 shrink-0"
                checked={checked}
                onChange={(e) => setChecked(e.target.checked)}
                aria-invalid={boxMissing && !checked ? true : undefined}
                aria-describedby={boxMissing && !checked ? `${id}-box-error` : undefined}
              />
              <span>{t('issue.checked')}</span>
            </label>
            {boxMissing && !checked && (
              <p id={`${id}-box-error`} className="text-body-small text-error ms-8">
                {t('issue.boxMissing')}
              </p>
            )}
          </div>
        )}
        <PrintError error={error} context="issue" />
        <HelpLink href="/hilfe/spenden-bestaetigungen#nachweis" className="-ms-3 self-start" />
        <div className="flex flex-wrap items-center justify-end gap-2">
          <Button type="button" variant="ghost" onClick={onClose}>
            {t('action.cancel')}
          </Button>
          {step === 'issue' && (
            <Button type="button" variant="outline" onClick={() => void preview()} disabled={busy || !online}>
              {t('issue.previewAgain')}
            </Button>
          )}
          <Button type="submit" disabled={busy || !online}>
            {step === 'preview' ? t('issue.preview') : t('issue.submit')}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

/** A proof to print again: its id and what it is, in words. */
export interface ReprintTarget {
  id: string;
  what: string;
}

/** Prints the duplicate of a simplified proof; never locked. The window opens in the click on "Drucken". */
export function ProofReprintDialog({ target, onClose, onDone }: { target: ReprintTarget | null; onClose: () => void; onDone: (message: string) => void }) {
  const { t } = useTranslation();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const close = () => {
    setBusy(false);
    setError(null);
    onClose();
  };
  const print = async () => {
    if (!target || busy) return;
    setBusy(true);
    setError(null);
    try {
      await openPrintout(() => api.printProof(target.id));
      setBusy(false);
      onDone(t('proof.reprintDone'));
    } catch (e) {
      setError(e);
      setBusy(false);
    }
  };
  return (
    <ConfirmDialog
      open={target !== null}
      title={t('proof.reprintTitle')}
      text={t('proof.reprintText', { what: target?.what ?? '' })}
      confirm={t('proof.reprintConfirm')}
      tone="default"
      busy={busy}
      onCancel={close}
      onConfirm={() => void print()}
    >
      {error !== null && (
        <div className="mb-4">
          <PrintError error={error} context="receipt" />
        </div>
      )}
      <HelpLink href="/hilfe/spenden-bestaetigungen#nachweis" className="-ms-3 mb-4" />
    </ConfirmDialog>
  );
}
