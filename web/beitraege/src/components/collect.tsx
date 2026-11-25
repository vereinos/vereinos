import { useQueryClient } from '@tanstack/react-query';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { PopupBlockedError } from '@vereinos/ui/lib/printout';
import { keys, useSettings } from '@/api/hooks';
import { api, ApiError } from '@/lib/api';
import { errorKey } from '@/lib/errors';
import { formatTime } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/rights';
import type { CollectionState, MandateStatus } from '@/types';
import { Modal } from './modal';
import { HelpLink } from './page';
import { ChangeError } from './states';

// What the pages of mandates and collections share: the way to the setup
// wizard, their messages, the badges of their states and the banner of a
// restore that is not confirmed yet.

/** The step of the wizard that resolves an error: 3 the creditor, 4 the prefix of the references. */
export function setupStepOf(error: unknown): 3 | 4 | null {
  if (!(error instanceof ApiError)) return null;
  if (error.code === 'creditor_missing') return 3;
  if (error.code === 'setup_missing') return 4;
  return null;
}

/**
 * The link to the step of the wizard, with beitraege.einrichten; else the
 * role to ask and the help on the setup. No names: the core has no way to
 * ask who holds a right.
 */
export function SetupLink({ step }: { step: 3 | 4 }) {
  const { t } = useTranslation();
  const may = usePermissions();
  if (!may.setup) {
    return (
      <span className="flex flex-col items-start">
        <span>{t('collect.askSetup')}</span>
        <HelpLink href="/hilfe/beitraege#einrichtung" />
      </span>
    );
  }
  return (
    <Link to={`/einrichten?step=${step}`} className="text-primary text-label-large inline-flex min-h-12 items-center underline-offset-4 hover:underline">
      {t(step === 3 ? 'collect.toCreditor' : 'collect.toPrefix')}
    </Link>
  );
}

/** What is missing for direct debits, from the settings: the creditor (step 3) or the prefix (step 4); null when both are there. */
export function SetupNotice({ need }: { need: 'creditor' | 'prefix' }) {
  const { t } = useTranslation();
  const settings = useSettings();
  if (!settings.data) return null;
  const missing = need === 'creditor' ? settings.data.creditor === null : settings.data.mandate_prefix === null;
  if (!missing) return null;
  return (
    <Alert role="status" className="flex-col">
      <AlertDescription>{t(need === 'creditor' ? 'error.creditorMissing' : 'error.setupMissing')}</AlertDescription>
      <SetupLink step={need === 'creditor' ? 3 : 4} />
    </Alert>
  );
}

/** The text of a failed step of the direct debit, with values such as the reference of iban_exists. */
export function collectErrorText(t: (key: string, values?: Record<string, unknown>) => string, error: unknown, context?: string): string {
  if (error instanceof PopupBlockedError) return t('error.popupBlocked');
  return t(errorKey(error, context ?? 'collect'), { reference: error instanceof ApiError ? error.reference : '' });
}

/**
 * A message of a page of the direct debit outside a dialog, in a live
 * region (role status): what worked, or why not, with the way to the
 * wizard when the creditor or the prefix is missing.
 */
export function PageMessage({ error, text, context }: { error?: unknown; text?: string; context?: string }) {
  const { t } = useTranslation();
  if (!error && !text) return null;
  const step = setupStepOf(error);
  return (
    <div role="status">
      <Alert variant={error ? 'destructive' : 'default'} className="flex-col">
        <AlertDescription>{error ? collectErrorText(t, error, context) : text}</AlertDescription>
        {step && <SetupLink step={step} />}
      </Alert>
    </div>
  );
}

/** The error of the last try inside a dialog (role alert, as ChangeError), with the way to the wizard. */
export function DialogError({ error, context }: { error: unknown; context?: string }) {
  const { t } = useTranslation();
  if (!error) return null;
  const step = setupStepOf(error);
  if (!(error instanceof ApiError) || (error.code !== 'iban_exists' && !step && !(error instanceof PopupBlockedError))) {
    return <ChangeError error={error} context={context ?? 'collect'} />;
  }
  return (
    <Alert role="alert" variant="destructive" className="flex-col">
      <AlertDescription>{collectErrorText(t, error, context)}</AlertDescription>
      {step && <SetupLink step={step} />}
    </Alert>
  );
}

export function MandateStatusBadge({ status }: { status: MandateStatus }) {
  const { t } = useTranslation();
  return <Badge variant={status === 'ACTIVE' ? 'default' : 'outline'}>{t(`mandates.status.${status}`)}</Badge>;
}

export function CollectionStateBadge({ state }: { state: CollectionState }) {
  const { t } = useTranslation();
  const variant = state === 'CREATED' ? 'default' : state === 'SUBMITTED' || state === 'BOOKED' ? 'secondary' : 'outline';
  return <Badge variant={variant}>{t(`collections.state.${state}`)}</Badge>;
}

/**
 * The banner of a restore not confirmed yet: collections wait until
 * someone with beitraege.einziehen confirms that the collections since
 * the restore were checked against the bank statement. The confirmation
 * sends restored_at exactly as the server gave it.
 */
export function RestoreBanner() {
  const { t, i18n } = useTranslation();
  const may = usePermissions();
  const settings = useSettings();
  const [open, setOpen] = useState(false);
  const restore = settings.data?.restore;
  if (!restore?.locked) return null;
  const at = restore.restored_at;
  return (
    <section aria-labelledby="restore-title" className="bg-error-container text-on-error-container flex flex-col items-start gap-2 rounded-medium p-4">
      <h2 id="restore-title" className="text-title-medium">
        {t('restore.title')}
      </h2>
      <p role="status" className="text-body-medium">
        {at ? t('restore.text', { at: formatTime(at, i18n.language) }) : t('restore.unreadable')}
      </p>
      {may.collect && at && (
        <Button variant="outline" onClick={() => setOpen(true)}>
          {t('restore.confirm')}
        </Button>
      )}
      <HelpLink href="/hilfe/beitraege-einzug#wiederherstellung" label={t('restore.help')} className="text-on-error-container -ms-3" />
      {open && at && <RestoreDialog restoredAt={at} onClose={() => setOpen(false)} />}
    </section>
  );
}

function RestoreDialog({ restoredAt, onClose }: { restoredAt: string; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const online = useOnline();
  const qc = useQueryClient();
  const id = useId();
  const [checked, setChecked] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const send = async () => {
    if (!checked || busy) return;
    setBusy(true);
    setError(null);
    try {
      await api.restoreAck(restoredAt);
      await Promise.all([qc.invalidateQueries({ queryKey: keys.settings }), qc.invalidateQueries({ queryKey: ['collection-preview'] })]);
      onClose();
    } catch (e) {
      setError(e);
      setBusy(false);
    }
  };
  return (
    <Modal open labelledBy={`${id}-title`} describedBy={`${id}-text`} onClose={onClose}>
      <div className="flex flex-col gap-4">
        <h2 id={`${id}-title`} className="text-headline-small">
          {t('restore.dialogTitle')}
        </h2>
        <p id={`${id}-text`} className="text-body-medium text-on-surface-variant">
          {t('restore.dialogText')}
        </p>
        <label className="text-body-large flex min-h-12 items-start gap-3">
          <input type="checkbox" className="accent-primary mt-1 size-5 shrink-0" checked={checked} onChange={(e) => setChecked(e.target.checked)} data-autofocus />
          <span>{t('restore.checked', { at: formatTime(restoredAt, i18n.language) })}</span>
        </label>
        <ChangeError error={error} context="collect" />
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="ghost" onClick={onClose}>
            {t('action.cancel')}
          </Button>
          <Button type="button" onClick={() => void send()} disabled={!checked || busy || !online}>
            {t('restore.send')}
          </Button>
        </div>
      </div>
    </Modal>
  );
}
