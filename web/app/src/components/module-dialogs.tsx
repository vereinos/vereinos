import { useCallback, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Info, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ApiError } from '@/lib/auth';
import { helpHref } from '@/lib/help';
import { moduleName, type ModuleSetup } from '@/lib/modules';
import { useApiError } from '@/lib/use-api-error';
import { Checking } from './checking';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { BlockedHint } from './hint';
import { ReauthCancelled } from './reauth-dialog';
import { TextField } from './text-field';
import { wrapButtonClass } from './wrap-button';

/** Error codes of the module API that have a text of their own. */
const MANAGE_ERRORS = [
  'busy',
  'not_in_catalog',
  'catalog_differs',
  'supervisor_off',
  'supervisor_unavailable',
  'confirm_mismatch',
  'not_newer',
  'not_installed',
  'update_unsupported',
  'consent_required',
  'no_rollback',
  'rollback_differs',
  'origin_differs',
  'publisher_differs',
];

/**
 * The text for a failed job request, "" when the person
 * cancelled the confirmation. A 401 reads the session again.
 */
export function useManageErrorText(): (err: unknown) => string {
  const { t } = useTranslation();
  const onError = useApiError();
  return useCallback(
    (err: unknown) => {
      if (err instanceof ReauthCancelled) return '';
      if (err instanceof ApiError && MANAGE_ERRORS.includes(err.code)) return t(`modules.errors.${err.code}`);
      return onError(err) === 'forbidden' ? t('modules.errors.forbidden') : t('modules.errors.generic');
    },
    [t, onError],
  );
}

/**
 * "Remove": keep the data (preselected) or delete it irrevocably; the
 * latter only after typing the module ID exactly.
 */
export function RemoveModuleDialog({
  module: m,
  permissions = [],
  onClose,
  onRemove,
}: {
  module: { id: string; name: Record<string, string> } | null;
  /** The core permissions of the installed module, as far as known; core.mail.send adds the hint on waiting mails. */
  permissions?: readonly string[];
  onClose: () => void;
  onRemove: (purge: boolean, confirm: string) => Promise<void>;
}) {
  const { t, i18n } = useTranslation();
  const errorText = useManageErrorText();
  const [purge, setPurge] = useState(false);
  const [confirm, setConfirm] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const inFlight = useRef(false);
  const ids = { keep: useId(), warning: useId(), error: useId() };

  const id = m?.id ?? '';
  useEffect(() => {
    setPurge(false);
    setConfirm('');
    setError('');
  }, [id]);

  const name = m ? moduleName(m, i18n.language) : '';
  const ready = !purge || confirm === id;

  async function submit() {
    if (!ready || inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setError('');
    try {
      await onRemove(purge, purge ? confirm : '');
    } catch (err) {
      setError(errorText(err));
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  const option =
    'flex min-h-12 cursor-pointer items-start gap-3 rounded-small px-3 py-2 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring';

  return (
    <Dialog open={m !== null} title={t('modules.remove.title', { name })} onClose={onClose}>
      <p className="text-body-medium">{t('modules.remove.intro')}</p>
      {permissions.includes('core.mail.send') && (
        <p className="flex items-start gap-2 text-body-medium text-on-surface-variant" data-remove-mail="">
          <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          {t('modules.remove.mail')}
        </p>
      )}
      <fieldset className="flex flex-col gap-1">
        <legend className="mb-1 text-title-small text-on-surface-variant">{t('modules.remove.dataLegend')}</legend>
        <label className={option}>
          <input
            type="radio"
            name="vos-module-data"
            checked={!purge}
            onChange={() => setPurge(false)}
            aria-describedby={ids.keep}
            className="mt-1 size-5 shrink-0 accent-primary"
            data-keep=""
          />
          <span className="flex flex-col">
            {t('modules.remove.keep')}
            <span id={ids.keep} className="text-body-medium text-on-surface-variant">
              {t('modules.remove.keepHint')}
            </span>
          </span>
        </label>
        <label className={option}>
          <input
            type="radio"
            name="vos-module-data"
            checked={purge}
            onChange={() => setPurge(true)}
            className="mt-1 size-5 shrink-0 accent-primary"
            data-purge=""
          />
          {t('modules.remove.purge')}
        </label>
      </fieldset>
      {purge && (
        <div
          className="flex flex-col gap-3 rounded-medium bg-error-container p-4 text-on-error-container"
          data-purge-warning=""
        >
          <p id={ids.warning} className="flex items-start gap-2 text-body-medium">
            <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
            {t('modules.remove.purgeWarning', { name })}
          </p>
          <TextField
            label={t('modules.remove.confirmLabel', { id })}
            name="confirm"
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            aria-describedby={ids.warning}
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
          />
        </div>
      )}
      <HelpLink href={helpHref('module', 'entfernen')}>{t('modules.remove.help')}</HelpLink>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" onClick={onClose}>
          {t('auth.cancel')}
        </Button>
        {/* aria-disabled instead of disabled: the button stays reachable and says why it waits. */}
        <Button
          variant="destructive"
          className={cn(!ready && 'opacity-38')}
          aria-disabled={!ready || busy || undefined}
          aria-describedby={error ? ids.error : undefined}
          onClick={() => void submit()}
          data-remove-submit=""
        >
          {busy ? <Checking /> : t(purge ? 'modules.remove.submitPurge' : 'modules.remove.submit')}
        </Button>
      </div>
      {/* Below the buttons, as on the module cards; the focus stays on "Remove". */}
      <div
        id={ids.error}
        tabIndex={-1}
        aria-live="assertive"
        aria-atomic="true"
        className="text-body-medium text-error empty:hidden"
        data-remove-error=""
      >
        {error}
      </div>
    </Dialog>
  );
}

/** What a module action asks before it runs; name is the module's name. */
export type ModuleQuestion = { kind: 'stop' | 'backup'; name: string } | { kind: 'backupAll' };

/**
 * Asks before stopping a module, backing up one that pauses for it
 * (SQLite) or backing up all modules: says what members notice. onConfirm
 * starts the job and does not throw: the page shows its progress, or closes
 * the dialog and shows the error below the button that asked.
 */
export function ModuleActionDialog({
  question: q,
  onClose,
  onConfirm,
}: {
  question: ModuleQuestion | null;
  onClose: () => void;
  onConfirm: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const [busy, setBusy] = useState(false);
  const inFlight = useRef(false);

  const kind = q?.kind ?? '';
  const name = q && q.kind !== 'backupAll' ? q.name : '';

  async function submit() {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    try {
      await onConfirm();
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  const key = `modules.${kind || 'stop'}Dialog`;
  return (
    <Dialog open={q !== null} title={t(`${key}.title`, { name })} onClose={onClose}>
      <p className="text-body-medium" data-question={kind}>
        {t(`${key}.text`, { name })}
      </p>
      <HelpLink href={helpHref('module', 'starten-anhalten')}>{t('modules.actions.help')}</HelpLink>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" onClick={onClose}>
          {t('auth.cancel')}
        </Button>
        <Button aria-disabled={busy || undefined} onClick={() => void submit()} data-action-submit="">
          {busy ? <Checking /> : t(`${key}.confirm`)}
        </Button>
      </div>
    </Dialog>
  );
}

/**
 * After a module was added: "Configure settings now" for a module with a
 * setup wizard (provides.setup), only for an account with its right (the
 * core then gives its address) and while it is not done. Right after the
 * install the core often has no answer yet (unknown), so the text does not
 * claim settings are missing and says the wizard may need a few seconds,
 * with wait (tls "acme": the page waits for its certificate) up to 5
 * minutes. With blockedBy the page cannot be reached yet: the button
 * stays focusable but leads nowhere, described by the visible note id.
 */
export function SetupNowLink({
  name,
  setup,
  wait = false,
  blockedBy,
}: {
  name: string;
  setup?: ModuleSetup;
  wait?: boolean;
  blockedBy?: { id: string; reason: string };
}) {
  const { t } = useTranslation();
  if (!setup?.url || setup.state === 'done') return null;
  const offered = wait ? 'modules.setup.offeredWait' : 'modules.setup.offered';
  return (
    <div className="flex flex-col items-start gap-2" data-setup-now="">
      <p className="text-body-large">{t(setup.state === 'unknown' ? offered : 'modules.setup.needed', { name })}</p>
      {blockedBy ? (
        <BlockedHint reason={blockedBy.reason}>
          <Button className={cn(wrapButtonClass, 'cursor-not-allowed opacity-38')} aria-disabled="true" aria-describedby={blockedBy.id} data-blocked="">
            {t('modules.setup.now')}
          </Button>
        </BlockedHint>
      ) : (
        <Button asChild className={wrapButtonClass}>
          <a href={setup.url}>{t('modules.setup.now')}</a>
        </Button>
      )}
    </div>
  );
}
