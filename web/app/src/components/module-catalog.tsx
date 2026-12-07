import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { CircleCheck, Globe, Plus } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ApiError } from '@/lib/auth';
import { helpHref } from '@/lib/help';
import {
  ADDRESS_PERMISSION,
  hintName,
  moduleName,
  needsAddressConsent,
  openRoleHints,
  permissionLabelKey,
  PUBLISHER_VEREINOS,
  roleHintChoices,
  type CatalogModule,
  type RoleHintChoice,
} from '@/lib/modules';
import { Checking } from './checking';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { AddressConsentBox, AddressConsentWaiting } from './module-address-consent';
import { useModuleSummary } from './module-card';
import { useManageErrorText } from './module-dialogs';
import { GuestRightsSection } from './module-guest-rights';
import { LedgerSection } from './module-ledger';
import { PublisherInfo, ThirdPartyWarning } from './module-publisher';
import { RoleHintsSection, useRoleHintSelection } from './module-role-hints';
import { wrapButtonClass } from './wrap-button';

/** The catalog as the page knows it; "none" when the account or the server cannot read it. */
export type CatalogView =
  | { state: 'none'; reason: 'right' | 'supervisor' }
  | { state: 'loading' }
  | { state: 'error' }
  | { state: 'ready'; modules: CatalogModule[] };

/** The modules of the catalog not installed yet, by name. */
export function availableModules(modules: readonly CatalogModule[], lang: string): CatalogModule[] {
  return modules.filter((m) => !m.installed).sort((a, b) => moduleName(a, lang).localeCompare(moduleName(b, lang), lang));
}

/**
 * The tab "Add": the modules of the catalog that are not installed, each
 * as a card with name, short description, who publishes it, "Add" and the
 * details to fold out. "Add" opens the consent for this one module; it is
 * locked with a sentence while a job runs and on a phone.
 */
export function ModuleCatalog({
  catalog,
  canAct,
  phone,
  jobRunning,
  onInstall,
  onReload,
}: {
  catalog: CatalogView;
  /** The account may add modules here and now (right, supervisor, computer). */
  canAct: boolean;
  /** On a phone: "Add" waits for a computer. */
  phone: boolean;
  jobRunning: boolean;
  /** Starts the job (with the confirmation of the session); throws on failure. */
  onInstall: (m: CatalogModule, roles: RoleHintChoice[], addressConsent: boolean) => Promise<void>;
  /** Reads the catalog again; null when that failed. */
  onReload: () => Promise<CatalogModule[] | null>;
}) {
  const { t, i18n } = useTranslation();
  const lockId = useId();
  const [adding, setAdding] = useState<string | null>(null);
  const lang = i18n.language;

  if (catalog.state === 'none') {
    return (
      <p className="text-body-large text-on-surface-variant" data-catalog-none={catalog.reason}>
        {t(catalog.reason === 'right' ? 'modules.catalog.noRight' : 'modules.catalog.unavailable')}
      </p>
    );
  }
  if (catalog.state === 'loading') {
    return (
      <p role="status" className="text-body-large">
        {t('modules.catalog.loading')}
      </p>
    );
  }
  if (catalog.state === 'error') {
    return (
      <div className="flex flex-col items-start gap-3">
        <p role="alert" className="text-body-large">
          {t('modules.catalog.error')}
        </p>
        <Button variant="outline" className={wrapButtonClass} onClick={() => void onReload()}>
          {t('modules.retry')}
        </Button>
      </div>
    );
  }

  const available = availableModules(catalog.modules, lang);
  const entry = adding ? catalog.modules.find((c) => c.id === adding && !c.installed) : undefined;
  return (
    <>
      <p className="text-body-large text-on-surface-variant">{t('modules.catalog.intro')}</p>
      {available.length === 0 ? (
        <p className="text-body-large" data-catalog-empty="">
          {t('modules.catalog.empty')}
        </p>
      ) : (
        <ul className="grid grid-cols-1 items-start gap-3 medium:grid-cols-2">
          {available.map((m) => (
            <li key={m.id} className="flex flex-col">
              <CatalogCard
                module={m}
                action={
                  canAct ? (
                    <Button
                      className={cn('self-start', wrapButtonClass, jobRunning && 'opacity-38')}
                      aria-disabled={jobRunning || undefined}
                      aria-describedby={jobRunning ? lockId : undefined}
                      onClick={() => !jobRunning && setAdding(m.id)}
                      data-add={m.id}
                    >
                      <Plus aria-hidden="true" />
                      {t('modules.catalog.add')}
                    </Button>
                  ) : phone ? (
                    <p className="text-body-medium text-on-surface-variant" data-phone-note="">
                      {t('modules.phone.add')}
                    </p>
                  ) : null
                }
              />
            </li>
          ))}
        </ul>
      )}
      {canAct && jobRunning && available.length > 0 && (
        <p id={lockId} className="text-body-medium text-on-surface-variant" data-locked="job">
          {t('modules.catalog.locked')}
        </p>
      )}
      <HelpLink href={helpHref('module', 'installieren')}>{t('modules.catalog.help')}</HelpLink>
      <InstallDialog
        id={adding}
        entry={entry}
        onClose={() => setAdding(null)}
        onInstall={async (m, roles, consent) => {
          await onInstall(m, roles, consent);
          setAdding(null);
        }}
        onReload={onReload}
      />
    </>
  );
}

function CatalogCard({ module: m, action }: { module: CatalogModule; action: ReactNode }) {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const lang = i18n.language;
  const summary = useModuleSummary()(m.id);
  const cores = new Intl.NumberFormat(lang, { maximumFractionDigits: 2 }).format(m.cpu);
  const memory = new Intl.NumberFormat(lang, { maximumFractionDigits: 0 }).format(m.memoryMB);
  const roles = openRoleHints(m.roleHints);
  return (
    <article
      aria-labelledby={titleId}
      className="flex grow flex-col gap-3 rounded-medium bg-surface-container p-4 text-on-surface"
      data-catalog={m.id}
    >
      <h2 id={titleId} className="text-title-medium wrap-anywhere">
        {moduleName(m, lang)}
      </h2>
      {summary && (
        <p className="text-body-medium text-on-surface-variant wrap-anywhere" data-summary="">
          {summary}
        </p>
      )}
      {m.publisher === PUBLISHER_VEREINOS ? (
        <span
          className="inline-flex items-center gap-1 self-start rounded-small bg-secondary-container px-2 py-0.5 text-label-large text-on-secondary-container"
          data-publisher={m.publisher}
        >
          <CircleCheck aria-hidden="true" className="size-4 shrink-0" />
          {t('modules.catalog.fromVereinos')}
        </span>
      ) : (
        <PublisherInfo publisher={m.publisher} />
      )}
      {action}
      <details className="flex flex-col gap-2" data-catalog-details="">
        <summary className="min-h-12 cursor-pointer content-center text-label-large text-primary">
          {t('modules.catalog.details')}
        </summary>
        <div className="flex flex-col gap-3 pt-1">
          <ul className="flex flex-col gap-1 text-body-medium text-on-surface-variant">
            <li>{t('modules.version', { version: m.version })}</li>
            <li data-limits="">
              {t('modules.catalog.memory', { limit: memory })} · {t('modules.catalog.cpu', { count: m.cpu, cores })}
            </li>
            <li>{t(`modules.database.${m.database || 'none'}`)}</li>
            {m.egress && (
              <li className="flex items-center gap-1 text-on-surface" data-egress="">
                <Globe aria-hidden="true" className="size-4 shrink-0" />
                {t('modules.catalog.egress')}
              </li>
            )}
          </ul>
          <PermissionList permissions={m.permissions} />
          <GuestRightsSection rights={m.guestRights} names={m.guestRightNames} />
          <LedgerSection kinds={m.ledger} module={moduleName(m, lang)} />
          {roles.length > 0 && (
            <div className="flex flex-col gap-1" data-catalog-roles="">
              <p className="text-label-large text-on-surface-variant">{t('modules.roleHints.title')}</p>
              <ul className="list-disc ps-5 text-body-medium">
                {roles.map((h) => (
                  <li key={h.role}>{hintName(h.name, h.role, lang)}</li>
                ))}
              </ul>
            </div>
          )}
        </div>
      </details>
    </article>
  );
}

/** What a module may do in VereinOS, in everyday words; an unknown right as its code. */
export function PermissionList({
  permissions,
  without,
  label = true,
}: {
  permissions: readonly string[];
  without?: string;
  /** false below a heading that already says it (the page of a module). */
  label?: boolean;
}) {
  const { t } = useTranslation();
  if (permissions.length === 0) {
    return <p className="text-body-medium text-on-surface-variant">{t('modules.catalog.noPermissions')}</p>;
  }
  const shown = without ? permissions.filter((p) => p !== without) : permissions;
  return (
    <div className="flex flex-col gap-1">
      {label && <p className="text-label-large text-on-surface-variant">{t('modules.catalog.permissions')}</p>}
      <ul className="list-disc ps-5 text-body-medium empty:hidden" data-permissions="">
        {shown.map((p) => {
          const key = permissionLabelKey(p);
          return (
            <li key={p} className="wrap-anywhere">
              {key ? t(key) : <code>{p}</code>}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

/**
 * The consent before adding one module: who publishes it (with the warning
 * for a module not from VereinOS), what it may do, the tick for postal
 * addresses where it wants them, guests, booking suggestions and the
 * suggested roles. "Add" waits for the tick and then asks for the passkey.
 * If the catalog changed meanwhile it is read again and the dialog shows
 * the new entry with the error; an entry gone from the catalog leaves the
 * error with the focus.
 */
function InstallDialog({
  id,
  entry,
  onClose,
  onInstall,
  onReload,
}: {
  /** The module asked for; null closes the dialog. */
  id: string | null;
  /** Its entry as the catalog has it now; undefined when gone. */
  entry: CatalogModule | undefined;
  onClose: () => void;
  onInstall: (m: CatalogModule, roles: RoleHintChoice[], addressConsent: boolean) => Promise<void>;
  onReload: () => Promise<CatalogModule[] | null>;
}) {
  const { t, i18n } = useTranslation();
  const errorText = useManageErrorText();
  const [error, setError] = useState('');
  const [pending, setPending] = useState(false);
  const inFlight = useRef(false);
  const errorId = useId();
  const addressId = useId();
  const errorRef = useRef<HTMLDivElement>(null);
  // The title stays when the entry leaves the catalog while the dialog is open.
  const last = useRef<CatalogModule | undefined>(undefined);
  if (entry) last.current = entry;
  const shown = entry ?? last.current;
  const [selected, setSelected] = useRoleHintSelection(entry?.roleHints ?? []);
  const [addressConsent, setAddressConsent] = useState(false);

  useEffect(() => {
    setError('');
    setAddressConsent(false);
  }, [id]);

  const lang = i18n.language;
  const name = shown ? moduleName(shown, lang) : '';
  const askAddress = entry !== undefined && needsAddressConsent(entry);
  const waiting = askAddress && !addressConsent;

  async function install() {
    if (!entry || waiting || inFlight.current) return;
    inFlight.current = true;
    setPending(true);
    setError('');
    try {
      await onInstall(entry, roleHintChoices(entry.roleHints, selected), askAddress && addressConsent);
    } catch (err) {
      setError(errorText(err));
      // The entry shown is no longer the catalog's: read the current one
      // while the button waits, so nobody adds the old entry twice.
      if (err instanceof ApiError && err.code === 'catalog_differs') {
        const mods = await onReload();
        // Its button goes away with the entry: the focus goes to the error.
        if (!mods?.some((c) => c.id === entry.id && !c.installed)) errorRef.current?.focus();
      }
    } finally {
      inFlight.current = false;
      setPending(false);
    }
  }

  return (
    <Dialog open={id !== null} title={t('modules.catalog.dialogTitle', { name })} onClose={onClose}>
      <p className="text-body-medium">{t('modules.catalog.dialogIntro')}</p>
      {entry && (
        <div className="flex flex-col gap-3" data-install-consent={entry.id}>
          <PublisherInfo publisher={entry.publisher} />
          <ThirdPartyWarning publisher={entry.publisher} />
          <PermissionList permissions={entry.permissions} without={askAddress ? ADDRESS_PERMISSION : undefined} />
          {askAddress && <AddressConsentBox checked={addressConsent} onChange={setAddressConsent} />}
          <GuestRightsSection rights={entry.guestRights} names={entry.guestRightNames} />
          <LedgerSection kinds={entry.ledger} module={name} />
          <RoleHintsSection hints={entry.roleHints} selected={selected} onChange={setSelected} />
        </div>
      )}
      <HelpLink href={helpHref('module', 'installieren')}>{t('modules.catalog.help')}</HelpLink>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" onClick={onClose}>
          {t('auth.cancel')}
        </Button>
        {entry && (
          <Button
            className={cn(waiting && 'opacity-38')}
            aria-disabled={pending || waiting || undefined}
            aria-describedby={[waiting && addressId, error && errorId].filter(Boolean).join(' ') || undefined}
            onClick={() => void install()}
            data-install=""
          >
            {pending ? <Checking /> : t('modules.catalog.add')}
          </Button>
        )}
      </div>
      {waiting && <AddressConsentWaiting id={addressId} />}
      {/* Below the buttons; the focus stays on "Add". */}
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
