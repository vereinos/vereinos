import { useCallback, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { CircleArrowUp, EllipsisVertical, Globe, Info, Trash2, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ApiError } from '@/lib/auth';
import { helpHref } from '@/lib/help';
import {
  ADDRESS_PERMISSION,
  getCatalog,
  moduleName,
  needsAddressConsent,
  permissionLabelKey,
  roleHintChoices,
  type CatalogModule,
  type ModuleSetup,
  type RoleHintChoice,
} from '@/lib/modules';
import { useApiError } from '@/lib/use-api-error';
import { Checking } from './checking';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { AddressConsentBox, AddressConsentWaiting } from './module-address-consent';
import { GuestRightsSection } from './module-guest-rights';
import { LedgerSection } from './module-ledger';
import { PublisherInfo, ThirdPartyWarning } from './module-publisher';
import { RoleHintsSection, useRoleHintSelection } from './module-role-hints';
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

type CatalogLoad = { state: 'loading' } | { state: 'error' } | { state: 'ready'; modules: CatalogModule[] };

/**
 * "Add module": the modules of the catalog that are not installed, with
 * who publishes each, what each needs, the roles it suggests, and
 * "Install". A module not from VereinOS has a warning above its rights.
 * A module that wants to read postal addresses has a box with a tick of
 * its own below them; "Install" waits for it. onInstall starts the job
 * (with the confirmation dialog) with the suggested roles chosen and the
 * tick; the page then shows its progress and takes the roles over once
 * the module is installed.
 */
export function AddModuleDialog({
  open,
  onClose,
  onInstall,
}: {
  open: boolean;
  onClose: () => void;
  onInstall: (m: CatalogModule, roles: RoleHintChoice[], addressConsent: boolean) => Promise<void>;
}) {
  const { t, i18n } = useTranslation();
  const errorText = useManageErrorText();
  const [load, setLoad] = useState<CatalogLoad>({ state: 'loading' });
  const [pending, setPending] = useState<string | null>(null);
  const [error, setError] = useState('');
  // The entry whose install failed: its button is described by the error.
  const [errorFor, setErrorFor] = useState<string | null>(null);
  const errorId = useId();
  const errorRef = useRef<HTMLDivElement>(null);
  const inFlight = useRef(false);
  // Aborts a reading of the catalog after catalog_differs when the dialog closes.
  const reload = useRef<AbortController | null>(null);

  useEffect(() => {
    if (!open) return;
    setError('');
    setErrorFor(null);
    const controller = new AbortController();
    setLoad({ state: 'loading' });
    getCatalog(controller.signal).then(
      (modules) => !controller.signal.aborted && setLoad({ state: 'ready', modules }),
      () => !controller.signal.aborted && setLoad({ state: 'error' }),
    );
    return () => {
      controller.abort();
      reload.current?.abort();
    };
  }, [open]);

  async function install(m: CatalogModule, roles: RoleHintChoice[], addressConsent: boolean) {
    if (inFlight.current) return;
    inFlight.current = true;
    setPending(m.id);
    setError('');
    setErrorFor(null);
    try {
      await onInstall(m, roles, addressConsent);
    } catch (err) {
      setError(errorText(err));
      setErrorFor(m.id);
      // The entry shown is no longer the catalog's: read the current one
      // while the list stays and its buttons wait, so nobody installs the
      // old entry twice and the focus stays on the button.
      if (err instanceof ApiError && err.code === 'catalog_differs') await reloadCatalog(m.id);
    } finally {
      inFlight.current = false;
      setPending(null);
    }
  }

  async function reloadCatalog(id: string) {
    const controller = new AbortController();
    reload.current = controller;
    let modules: CatalogModule[];
    try {
      modules = await getCatalog(controller.signal);
    } catch {
      if (!controller.signal.aborted) setLoad({ state: 'error' });
      return;
    }
    if (controller.signal.aborted) return;
    setLoad({ state: 'ready', modules });
    // Its button goes away with the entry: the focus goes to the error.
    if (!modules.some((c) => c.id === id && !c.installed)) errorRef.current?.focus();
  }

  const lang = i18n.language;
  const available =
    load.state === 'ready'
      ? load.modules
          .filter((m) => !m.installed)
          .sort((a, b) => moduleName(a, lang).localeCompare(moduleName(b, lang), lang))
      : [];

  return (
    <Dialog open={open} title={t('modules.addDialog.title')} onClose={onClose}>
      <p className="text-body-medium">{t('modules.addDialog.intro')}</p>
      {load.state === 'loading' && (
        <p role="status" className="text-body-medium">
          {t('modules.addDialog.loading')}
        </p>
      )}
      {load.state === 'error' && (
        <p role="alert" className="text-body-medium">
          {t('modules.addDialog.error')}
        </p>
      )}
      {load.state === 'ready' && available.length === 0 && (
        <p className="text-body-medium" data-catalog-empty="">
          {t('modules.addDialog.empty')}
        </p>
      )}
      {available.length > 0 && (
        <ul className="flex flex-col gap-3">
          {available.map((m) => (
            <li key={m.id}>
              <CatalogEntry
                module={m}
                busy={pending !== null}
                checking={pending === m.id}
                errorId={errorFor === m.id ? errorId : undefined}
                onInstall={(roles, addressConsent) => void install(m, roles, addressConsent)}
              />
            </li>
          ))}
        </ul>
      )}
      <HelpLink href={helpHref('module', 'installieren')}>{t('modules.addDialog.help')}</HelpLink>
      <div className="flex justify-end">
        <Button variant="ghost" onClick={onClose}>
          {t('auth.cancel')}
        </Button>
      </div>
      {/* Below the buttons, as on the module cards. */}
      <div
        ref={errorRef}
        id={errorId}
        tabIndex={-1}
        aria-live="assertive"
        aria-atomic="true"
        className="text-body-medium text-error empty:hidden"
        data-install-error=""
      >
        {error}
      </div>
    </Dialog>
  );
}

function CatalogEntry({
  module: m,
  busy,
  checking,
  errorId,
  onInstall,
}: {
  module: CatalogModule;
  busy: boolean;
  checking: boolean;
  /** The element with the error of this entry's last install. */
  errorId?: string;
  onInstall: (roles: RoleHintChoice[], addressConsent: boolean) => void;
}) {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const addressId = useId();
  const [selected, setSelected] = useRoleHintSelection(m.roleHints);
  const askAddress = needsAddressConsent(m);
  const [addressConsent, setAddressConsent] = useState(false);
  // The box shows the text of this permission instead of the list.
  const permissions = askAddress ? m.permissions.filter((p) => p !== ADDRESS_PERMISSION) : m.permissions;
  const waiting = askAddress && !addressConsent;
  const lang = i18n.language;
  const cores = new Intl.NumberFormat(lang, { maximumFractionDigits: 2 }).format(m.cpu);
  const memory = new Intl.NumberFormat(lang, { maximumFractionDigits: 0 }).format(m.memoryMB);
  return (
    <article
      aria-labelledby={titleId}
      className="flex flex-col gap-2 rounded-medium bg-surface-container-highest p-4"
      data-catalog={m.id}
    >
      <h3 id={titleId} className="text-title-medium wrap-anywhere">
        {moduleName(m, lang)}
      </h3>
      <PublisherInfo publisher={m.publisher} />
      <ThirdPartyWarning publisher={m.publisher} />
      <ul className="flex flex-col gap-1 text-body-medium text-on-surface-variant">
        <li>{t('modules.version', { version: m.version })}</li>
        <li data-limits="">
          {t('modules.addDialog.memory', { limit: memory })} · {t('modules.addDialog.cpu', { count: m.cpu, cores })}
        </li>
        <li>{t(`modules.addDialog.database.${m.database || 'none'}`)}</li>
        {m.egress && (
          <li className="flex items-center gap-1 text-on-surface" data-egress="">
            <Globe aria-hidden="true" className="size-4 shrink-0" />
            {t('modules.addDialog.egress')}
          </li>
        )}
      </ul>
      {m.permissions.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('modules.addDialog.noPermissions')}</p>
      ) : (
        <div className="flex flex-col gap-1">
          <p className="text-label-large text-on-surface-variant">{t('modules.addDialog.permissions')}</p>
          <ul className="list-disc ps-5 text-body-medium empty:hidden" data-permissions="">
            {permissions.map((p) => {
              const key = permissionLabelKey(p);
              return <li key={p} className="wrap-anywhere">{key ? t(key) : <code>{p}</code>}</li>;
            })}
          </ul>
        </div>
      )}
      {askAddress && <AddressConsentBox checked={addressConsent} onChange={setAddressConsent} />}
      <GuestRightsSection rights={m.guestRights} names={m.guestRightNames} />
      <LedgerSection kinds={m.ledger} module={moduleName(m, lang)} />
      <RoleHintsSection hints={m.roleHints} selected={selected} onChange={setSelected} />
      <Button
        className={cn('self-start', ((busy && !checking) || waiting) && 'opacity-38')}
        aria-disabled={busy || waiting || undefined}
        aria-describedby={[titleId, waiting && addressId, errorId].filter(Boolean).join(' ')}
        onClick={() => !waiting && onInstall(roleHintChoices(m.roleHints, selected), askAddress && addressConsent)}
        data-install=""
      >
        {checking ? <Checking /> : t('modules.addDialog.install')}
      </Button>
      {waiting && <AddressConsentWaiting id={addressId} />}
    </article>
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

const menuItemClass =
  'flex min-h-12 w-full items-center gap-3 px-3 text-start text-body-large hover:bg-on-surface/8 focus-visible:bg-on-surface/12 focus-visible:outline-3 focus-visible:outline-solid focus-visible:-outline-offset-3 focus-visible:outline-ring';

/** The menu of a module card: "Remove", and an update put aside with "Not now". */
export function ModuleMenu({
  name,
  onRemove,
  update,
}: {
  name: string;
  onRemove: () => void;
  update?: { version: string; onClick: () => void };
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const wrap = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const first = useRef<HTMLButtonElement>(null);
  const menuId = useId();

  useEffect(() => {
    if (!open) return;
    first.current?.focus();
    const outside = (e: PointerEvent) => {
      if (!wrap.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('pointerdown', outside);
    return () => document.removeEventListener('pointerdown', outside);
  }, [open]);

  function close() {
    // The button keeps the focus, so a dialog opened from the menu returns it there.
    button.current?.focus();
    setOpen(false);
  }

  return (
    <div
      ref={wrap}
      className="relative"
      onKeyDown={(e) => {
        if (e.key === 'Escape' && open) {
          e.stopPropagation();
          close();
        } else if (open && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
          // Arrow keys move between the items of the menu, around the ends.
          e.preventDefault();
          const items = [...(wrap.current?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])];
          const i = items.indexOf(document.activeElement as HTMLElement);
          const step = e.key === 'ArrowDown' ? 1 : -1;
          items[(i + step + items.length) % items.length]?.focus();
        }
      }}
      onBlur={(e) => {
        if (open && !wrap.current?.contains(e.relatedTarget as Node | null)) setOpen(false);
      }}
    >
      <Button
        ref={button}
        variant="ghost"
        size="icon"
        aria-label={t('modules.menu', { name })}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => setOpen((o) => !o)}
        data-menu=""
      >
        <EllipsisVertical aria-hidden="true" />
      </Button>
      {open && (
        <div
          id={menuId}
          role="menu"
          aria-label={t('modules.menu', { name })}
          className="absolute end-0 top-full z-10 mt-1 min-w-48 rounded-extra-small bg-surface-container py-2 text-on-surface shadow-md shadow-shadow/30"
        >
          {update && (
            <button
              ref={first}
              type="button"
              role="menuitem"
              className={menuItemClass}
              onClick={() => {
                close();
                update.onClick();
              }}
              data-menu-update=""
            >
              <CircleArrowUp aria-hidden="true" className="size-5 shrink-0" />
              {t('modules.update.action', { version: update.version })}
            </button>
          )}
          <button
            ref={update ? undefined : first}
            type="button"
            role="menuitem"
            className={menuItemClass}
            onClick={() => {
              close();
              onRemove();
            }}
            data-remove=""
          >
            <Trash2 aria-hidden="true" className="size-5 shrink-0" />
            {t('modules.remove.action')}
          </button>
        </div>
      )}
    </div>
  );
}

/**
 * After a module was added: "Configure settings now" for a module with a
 * setup wizard (provides.setup), only for an account with its right (the
 * core then gives its address) and while it is not done. Right after the
 * install the core often has no answer yet (unknown), so the text does not
 * claim settings are missing and says the wizard may need a few seconds.
 */
export function SetupNowLink({ name, setup }: { name: string; setup?: ModuleSetup }) {
  const { t } = useTranslation();
  if (!setup?.url || setup.state === 'done') return null;
  return (
    <div className="flex flex-col items-start gap-2" data-setup-now="">
      <p className="text-body-large">
        {t(setup.state === 'unknown' ? 'modules.setup.offered' : 'modules.setup.needed', { name })}
      </p>
      <Button asChild className={wrapButtonClass}>
        <a href={setup.url}>{t('modules.setup.now')}</a>
      </Button>
    </div>
  );
}
