import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Globe, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { helpHref } from '@/lib/help';
import {
  ADDRESS_PERMISSION,
  browserOriginChanges,
  ledgerChanges,
  moduleName,
  needsAddressConsent,
  newGuestRights,
  permissionLabelKey,
  raisesContract,
  roleHintChoices,
  type BackupKeyState,
  type CatalogModule,
  type RoleHintChoice,
} from '@/lib/modules';
import { Checking } from './checking';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { BlockedHint } from './hint';
import { IdDetails, IdList } from './id-details';
import { AddressConsentBox, AddressConsentWaiting } from './module-address-consent';
import { OriginList } from './module-browser-origins';
import { useManageErrorText } from './module-dialogs';
import { GuestRightList } from './module-guest-rights';
import { LedgerKindList } from './module-ledger';
import { PublisherInfo, ThirdPartyWarning } from './module-publisher';
import { ServerDetails } from './module-server-details';
import { RoleHintsSection, useRoleHintSelection } from './module-role-hints';
import { wrapButtonClass } from './wrap-button';

/** The text for the person who runs the server, by state of the key file. */
const BACKUP_KEY_SERVER: Record<Exclude<BackupKeyState, 'ok'>, string> = {
  missing: 'no_recipients',
  unreadable: 'recipients_unreadable',
  invalid: 'backupKey_invalid',
};

/**
 * "Update to …": who publishes the module, what the catalog version
 * changes compared to the installed one, in everyday words, and the fresh
 * confirmation. An update
 * no update can do (another database, a surface that comes or goes) is
 * explained instead, without a button to start it; "Not now" still puts
 * that version aside. The roles the version suggests can be chosen below
 * the changes; the page takes them over once the update succeeded. A
 * version that wants to read postal addresses, which the module may not
 * yet, has a box with a tick of its own; "Update" waits for it.
 * onUpdate starts the job
 * (with the confirmation of the session) and throws on failure; the dialog
 * then shows the error below its buttons. A cancelled confirmation keeps
 * the dialog open without an error. If the key file of the backups is not
 * usable, a module with data of its own gets a hint first; the button
 * stays, the supervisor decides.
 */
export function ModuleUpdateDialog({
  module: m,
  entry,
  onLater,
  onNotNow,
  onUpdate,
  returnFocus,
  backupKey,
}: {
  /** The module to update; null closes the dialog. */
  module: { id: string; name: Record<string, string> } | null;
  /** Its catalog entry as the page knows it now; undefined if the catalog no longer has it. */
  entry: CatalogModule | undefined;
  /** Closes the dialog; the hint on the card stays. */
  onLater: () => void;
  /** Closes the dialog and puts this version aside on this device. */
  onNotNow: () => void;
  onUpdate: (entry: CatalogModule, roles: RoleHintChoice[], addressConsent: boolean) => Promise<void>;
  /** Where the focus goes after "Not now", whose button leaves the card. */
  returnFocus?: () => void;
  /** State of the key file of the backups from the overview; undefined if unknown. */
  backupKey?: BackupKeyState;
}) {
  const { t, i18n } = useTranslation();
  const errorText = useManageErrorText();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notNow, setNotNow] = useState(false);
  const [addressConsent, setAddressConsent] = useState(false);
  const inFlight = useRef(false);
  const errorRef = useRef<HTMLDivElement>(null);
  const errorId = useId();
  const addressId = useId();

  const id = m?.id ?? '';
  useEffect(() => {
    setError('');
    setNotNow(false);
    setAddressConsent(false);
  }, [id]);

  useEffect(() => {
    if (error) errorRef.current?.focus();
  }, [error]);

  const name = m ? moduleName(m, i18n.language) : '';
  const offered = entry?.updateAvailable === true ? entry : undefined;
  const unsupported = offered?.unsupported ?? [];
  const hints = offered?.roleHints ?? [];
  const [selected, setSelected] = useRoleHintSelection(hints);
  const askAddress = offered !== undefined && unsupported.length === 0 && needsAddressConsent(offered);
  const waiting = askAddress && !addressConsent;

  async function submit() {
    if (!offered || unsupported.length > 0 || waiting || inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setError('');
    try {
      await onUpdate(offered, roleHintChoices(hints, selected), askAddress && addressConsent);
    } catch (err) {
      setError(errorText(err));
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  return (
    <Dialog
      open={m !== null}
      title={t('modules.update.title', { name })}
      onClose={onLater}
      returnFocus={notNow ? returnFocus : undefined}
    >
      {offered ? (
        <>
          <p className="text-title-medium" data-versions="">
            {t('modules.update.versions', { from: offered.previous?.version ?? offered.installedVersion, to: offered.version })}
          </p>
          <PublisherInfo publisher={offered.publisher} />
          <ThirdPartyWarning publisher={offered.publisher} short />
          <p className="text-body-medium">{t('modules.update.restart', { name })}</p>
          {offered.database !== '' && backupKey && backupKey !== 'ok' && unsupported.length === 0 && (
            <section
              role="note"
              className="flex flex-col items-start gap-2 rounded-medium bg-error-container p-4 text-on-error-container"
              data-backup-key={backupKey}
            >
              <p className="flex items-start gap-2 text-body-medium">
                <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
                {t(`modules.update.backupKey.${backupKey}`)}
              </p>
              <ServerDetails code={BACKUP_KEY_SERVER[backupKey]} />
              <HelpLink href={helpHref('backup', 'schluessel')} className="text-on-error-container">
                {t('modules.actions.keyHelp')}
              </HelpLink>
            </section>
          )}
          {unsupported.length > 0 ? (
            <section
              className="flex flex-col gap-2 rounded-medium bg-error-container p-4 text-on-error-container"
              data-unsupported=""
            >
              <h3 className="flex items-start gap-2 text-title-small">
                <TriangleAlert aria-hidden="true" className="size-5 shrink-0" />
                {t('modules.update.unsupportedTitle')}
              </h3>
              <ul className="flex flex-col gap-1 text-body-medium">
                {unsupported.map((u) => (
                  <li key={u} data-unsupported-kind={u}>
                    {t(`modules.update.unsupported.${u}`)}
                  </li>
                ))}
              </ul>
              <p className="text-body-medium">{t('modules.update.unsupportedKeep')}</p>
            </section>
          ) : (
            <>
              <Changes entry={offered} hide={askAddress ? ADDRESS_PERMISSION : undefined} />
              {raisesContract(offered) && (
                <section
                  className="flex min-w-0 flex-col gap-2 rounded-medium bg-tertiary-container p-3 text-on-tertiary-container"
                  data-contract-warning=""
                >
                  <p className="flex items-start gap-2 text-body-medium wrap-anywhere">
                    <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
                    <span>{t('modules.update.noWayBack')}</span>
                  </p>
                  <p className="pl-7 text-body-medium wrap-anywhere" data-emergency-exit="">
                    {t('modules.update.emergencyExit')}
                  </p>
                  <HelpLink href={helpHref('module', 'vorige-version')} className="-mt-2 pl-7 text-on-tertiary-container">
                    {t('modules.rollback.help')}
                  </HelpLink>
                </section>
              )}
              {askAddress && <AddressConsentBox checked={addressConsent} onChange={setAddressConsent} isNew={!offered.previous?.permissions.includes(ADDRESS_PERMISSION)} />}
              <RoleHintsSection hints={hints} selected={selected} onChange={setSelected} />
            </>
          )}
        </>
      ) : (
        <p className="text-body-medium" data-update-gone="">
          {t('modules.update.gone')}
        </p>
      )}
      <HelpLink href={helpHref('module', 'aktualisieren')}>{t('modules.update.help')}</HelpLink>
      <div className="flex flex-wrap justify-end gap-2">
        {offered && unsupported.length === 0 && (
          <Button variant="ghost" className={wrapButtonClass} onClick={onLater} data-later="">
            {t('modules.update.later')}
          </Button>
        )}
        {offered && (
          <Button
            variant="ghost"
            className={wrapButtonClass}
            onClick={() => {
              setNotNow(true);
              onNotNow();
            }}
            data-not-now=""
          >
            {t('modules.update.notNow')}
          </Button>
        )}
        {offered && unsupported.length === 0 ? (
          <BlockedHint reason={waiting && t('modules.addDialog.addressConsentNeeded')}>
            <Button
              className={cn(wrapButtonClass, waiting && 'opacity-38')}
              aria-disabled={busy || waiting || undefined}
              aria-describedby={[waiting && addressId, error && errorId].filter(Boolean).join(' ') || undefined}
              onClick={() => void submit()}
              data-update-submit=""
            >
              {busy ? (
                <Checking />
              ) : (
                t(offered.consent.length > 0 ? 'modules.update.submitConsent' : 'modules.update.submit')
              )}
            </Button>
          </BlockedHint>
        ) : (
          <Button variant="ghost" className={wrapButtonClass} onClick={onLater} data-close="">
            {t('modules.update.close')}
          </Button>
        )}
      </div>
      {waiting && (
        <div className="flex justify-end">
          <AddressConsentWaiting id={addressId} />
        </div>
      )}
      <div
        ref={errorRef}
        id={errorId}
        tabIndex={-1}
        aria-live="assertive"
        aria-atomic="true"
        className="text-body-medium text-error empty:hidden focus:outline-hidden"
        data-update-error=""
      >
        {error}
      </div>
    </Dialog>
  );
}

/**
 * What the update changes that needs consent, one entry per kind. hide is
 * a permission a box of its own explains.
 */
function Changes({ entry: e, hide }: { entry: CatalogModule; hide?: string }) {
  const { t, i18n } = useTranslation();
  const before = e.previous;
  if (e.consent.length === 0 || !before) {
    return (
      <p className="text-body-medium" data-changes="none">
        {t('modules.update.nothing')}
      </p>
    );
  }
  const gains = e.permissions.filter((p) => !before.permissions.includes(p) && p !== hide);
  const losses = before.permissions.filter((p) => !e.permissions.includes(p));
  const items: { kind: string; node: ReactNode }[] = [];
  for (const kind of e.consent) {
    switch (kind) {
      case 'permissions':
        // Only the permission of the box: it says it there.
        if (gains.length === 0 && losses.length === 0) break;
        items.push({
          kind,
          node: (
            <div className="flex flex-col gap-2">
              {gains.length > 0 && <Permissions label={t('modules.update.gains')} list={gains} data="gains" />}
              {losses.length > 0 && <Permissions label={t('modules.update.loses')} list={losses} data="losses" />}
            </div>
          ),
        });
        break;
      case 'egress':
        items.push({
          kind,
          node: (
            <span className="flex items-start gap-2">
              <Globe aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
              {t(e.egress ? 'modules.update.egressOn' : 'modules.update.egressOff')}
            </span>
          ),
        });
        break;
      case 'browser_origins': {
        const { added, removed } = browserOriginChanges(e);
        items.push({
          kind,
          node: (
            <div className="flex flex-col gap-2">
              {added.length > 0 && <OriginList label={t('modules.update.originsAdded')} list={added} data="added" note />}
              {removed.length > 0 && <OriginList label={t('modules.update.originsRemoved')} list={removed} data="removed" />}
            </div>
          ),
        });
        break;
      }
      case 'ingress':
        items.push({
          kind,
          node:
            before.ingressPath !== e.ingressPath ? (
              <span>
                {t('modules.update.ingressPath')} <code className="wrap-anywhere">{before.ingressPath}</code> →{' '}
                <code className="wrap-anywhere">{e.ingressPath}</code>
              </span>
            ) : (
              t('modules.update.ingressInternal')
            ),
        });
        break;
      case 'provides': {
        const guests = newGuestRights(e);
        const ledger = ledgerChanges(e);
        items.push({
          kind,
          node:
            guests.length > 0 || ledger.length > 0 ? (
              <div className="flex flex-col gap-2">
                {t('modules.update.provides')}
                {guests.length > 0 && (
                  <div className="flex flex-col gap-1">
                    <p className="text-label-large">{t('modules.update.guestRights')}</p>
                    <p>{t('modules.guestRights.intro')}</p>
                    <GuestRightList rights={guests} names={e.guestRightNames} data="new" />
                  </div>
                )}
                {ledger.length > 0 && (
                  <div className="flex flex-col gap-1" data-ledger-changes="">
                    <p className="text-label-large">{t('modules.update.ledger')}</p>
                    <p>{t('modules.ledger.intro', { module: moduleName(e, i18n.language) })}</p>
                    <LedgerKindList kinds={ledger} data="new" />
                  </div>
                )}
              </div>
            ) : (
              t('modules.update.provides')
            ),
        });
        break;
      }
      case 'image':
        items.push({
          kind,
          node: (
            <span className="flex flex-col gap-1">
              {t('modules.update.image')}
              <span>
                <code className="wrap-anywhere">{before.image}</code> → <code className="wrap-anywhere">{e.image}</code>
              </span>
            </span>
          ),
        });
        break;
    }
  }
  // The box below says the only change.
  if (items.length === 0) return null;
  return (
    <section className="flex flex-col gap-2" data-changes="">
      <h3 className="text-title-small text-on-surface-variant">{t('modules.update.changes')}</h3>
      <ul className="flex flex-col gap-3 text-body-medium">
        {items.map((i) => (
          <li key={i.kind} data-change={i.kind}>
            {i.node}
          </li>
        ))}
      </ul>
    </section>
  );
}

function Permissions({ label, list, data }: { label: string; list: string[]; data: string }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-1">
      <p className="text-label-large">{label}</p>
      <ul className="list-disc ps-5" data-permissions={data}>
        {list.map((p) => {
          const key = permissionLabelKey(p);
          return <li key={p} className="wrap-anywhere">{key ? t(key) : t('modules.wizard.otherRight')}</li>;
        })}
      </ul>
      {list.length > 0 && (
        <IdDetails data-permission-ids={data}>
          <IdList ids={list} />
        </IdDetails>
      )}
    </div>
  );
}
