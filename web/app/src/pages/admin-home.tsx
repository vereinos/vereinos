import { useEffect, useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Info, ShieldCheck, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ADMIN_DESTINATIONS, ADMIN_TILES, type Destination } from '@/components/destinations';
import { useExportAccess } from '@/components/export-access';
import { useImportAccess } from '@/components/import-access';
import { allowedDestinations } from '@/components/navigation';
import { PageHeading } from '@/components/page-heading';
import { wrapButtonClass } from '@/components/wrap-button';
import { CLUB_WIZARD_PATH, RIGHT_CLUB_WRITE } from '@/lib/club';
import {
  DEPARTMENTS_WIZARD_PATH,
  getDepartmentsWizard,
  listDepartments,
  RIGHT_DEPARTMENTS_WRITE,
  saveDepartmentsWizard,
} from '@/lib/departments';
import { BACKUP_PATH, dismissReminder, getBackupReport, reminderDismissed } from '@/lib/backup';
import { getRestoreStatus, showResult, type RestoreResult } from '@/lib/backup-restore';
import { coreFailedUnseen, coreTone, getCoreUpdate, type CoreUpdate } from '@/lib/core-update';
import { useClubWizard } from '@/lib/club-wizard-context';
import { grantsHave, useGrants, useReloadGrants } from '@/lib/grants-context';
import { countPrintOpen, INBOX_ADMIN_PATH, RIGHT_INBOX_MANAGE } from '@/lib/inbox-admin';
import { RIGHT_MODULES_MANAGE } from '@/lib/modules';
import { RIGHT_ACCOUNTS_MANAGE } from '@/lib/roles';
import { RIGHT_TRANSPORT_APPLY, TRANSPORT_PATH } from '@/lib/transport';
import { RIGHT_SYSTEM_READ } from '@/lib/domain';
import { getHealth, SYSTEM_PATH, type Health } from '@/lib/system';

const restoreLinkClass =
  'inline-flex min-h-12 items-center gap-2 rounded-small text-body-large underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

export const adminTileClass =
  'flex min-h-24 items-start gap-4 rounded-medium bg-surface-container p-4 text-on-surface hover:bg-surface-container-high focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/**
 * Start page of the administration: one tile for each area the account
 * may use and, while the setup wizard is open or postponed, a reminder for
 * whoever may run it. The guard has already checked for an administration
 * right, unless the rights could not be loaded: then, and if no tile is
 * left, a message offers to load them again. A link at the end leads back
 * to the desk; the navigation keeps its five targets. The inbox tile tells
 * how many entries of the print list are open, or quietly that it could
 * not count them. A core update that did not bring the new core shows as
 * a card in the colour of an error until someone confirms it on the
 * transport page. While no backup key is set up, a card offers the
 * assistant "Set up backup" to whoever manages the modules, until "Not now"
 * hides it in this browser.
 */
export function AdminHomePage() {
  const { t } = useTranslation();
  const grants = useGrants();
  const reload = useReloadGrants();
  const { wizard } = useClubWizard();
  const access = { export: useExportAccess() === true, import: useImportAccess() === true };
  const areas = [
    ...allowedDestinations(ADMIN_DESTINATIONS, grants)
      .flatMap((d) => d.sections ?? [d])
      .filter((d) => d.hint),
    ...allowedDestinations(ADMIN_TILES, grants, access),
  ];
  const printOpen = usePrintOpen(grantsHave(grants, RIGHT_INBOX_MANAGE));
  const coreFailed = useCoreFailed(grantsHave(grants, RIGHT_TRANSPORT_APPLY));
  const remind =
    grantsHave(grants, RIGHT_CLUB_WRITE) && (wizard?.state === 'open' || wizard?.state === 'later');
  const structure = useStructureReminder(grantsHave(grants, RIGHT_DEPARTMENTS_WRITE));
  const health = useSystemHealth(grantsHave(grants, RIGHT_SYSTEM_READ));
  const backupReminder = useBackupReminder(grantsHave(grants, RIGHT_MODULES_MANAGE));
  const restore = useRestoreResult(grantsHave(grants, RIGHT_MODULES_MANAGE) && grantsHave(grants, RIGHT_ACCOUNTS_MANAGE));

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('admin.home.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('admin.home.intro')}</p>
      </header>

      {remind && (
        <section
          aria-labelledby="admin-wizard-title"
          className="flex flex-col items-start gap-3 rounded-medium bg-secondary-container p-4 text-on-secondary-container"
        >
          <h2 id="admin-wizard-title" className="text-title-medium">
            {t('admin.home.wizardTitle')}
          </h2>
          <p className="text-body-large">{t('admin.home.wizardText')}</p>
          <Button asChild className={wrapButtonClass}>
            <Link to={CLUB_WIZARD_PATH} aria-describedby="admin-wizard-title">
              {t('admin.home.wizardContinue')}
            </Link>
          </Button>
        </section>
      )}

      {backupReminder.show && (
        <section
          aria-labelledby="admin-backup-title"
          className="flex flex-col items-start gap-3 rounded-medium bg-error-container p-4 text-on-error-container"
          data-backup-reminder=""
        >
          <h2 id="admin-backup-title" className="flex items-start gap-2 text-title-medium">
            <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
            <span>{t('admin.home.backupTitle')}</span>
          </h2>
          <p className="text-body-large">{t('admin.home.backupText')}</p>
          <div className="flex max-w-full flex-wrap gap-2">
            <Button asChild className={wrapButtonClass}>
              <Link to={BACKUP_PATH} state={{ setup: true }} aria-describedby="admin-backup-title">
                {t('admin.home.backupStart')}
              </Link>
            </Button>
            <Button variant="ghost" className={wrapButtonClass} aria-describedby="admin-backup-title" onClick={backupReminder.dismiss}>
              {t('admin.home.backupNotNow')}
            </Button>
          </div>
        </section>
      )}

      {structure.show && (
        <section
          aria-labelledby="admin-structure-title"
          className="flex flex-col items-start gap-3 rounded-medium bg-secondary-container p-4 text-on-secondary-container"
          data-structure-reminder=""
        >
          <h2 id="admin-structure-title" className="text-title-medium">
            {t('admin.home.structureTitle')}
          </h2>
          <p className="text-body-large">{t('admin.home.structureText')}</p>
          <div className="flex max-w-full flex-wrap gap-2">
            <Button asChild className={wrapButtonClass}>
              <Link to={DEPARTMENTS_WIZARD_PATH} aria-describedby="admin-structure-title">
                {t('admin.home.structureStart')}
              </Link>
            </Button>
            <Button variant="ghost" className={wrapButtonClass} aria-describedby="admin-structure-title" onClick={structure.dismiss}>
              {t('admin.home.structureNotNow')}
            </Button>
          </div>
          {structure.failed && (
            <p role="alert" className="text-body-medium">
              {t('admin.home.structureFailed')}
            </p>
          )}
        </section>
      )}

      {restore && (
        <div
          className={cn(
            'flex rounded-medium px-4 py-1',
            restore.outcome === 'restored' ? 'bg-secondary-container text-on-secondary-container' : 'bg-error-container text-on-error-container',
          )}
          data-restore-pending={restore.outcome}
        >
          <Link to={BACKUP_PATH} className={restoreLinkClass}>
            {restore.outcome === 'restored' ? (
              <ShieldCheck aria-hidden="true" className="size-5 shrink-0" />
            ) : (
              <TriangleAlert aria-hidden="true" className="size-5 shrink-0" />
            )}
            <span>{t(restore.outcome === 'restored' ? 'admin.home.restoreDone' : 'admin.home.restoreFailed')}</span>
          </Link>
        </div>
      )}

      {coreFailed && (
        <section
          aria-labelledby="admin-core-update-title"
          className={cn(
            'flex flex-col items-start gap-3 rounded-medium p-4',
            coreTone(coreFailed.outcome) === 'calm' ? 'bg-tertiary-container text-on-tertiary-container' : 'bg-error-container text-on-error-container',
          )}
          data-core-update-notice={coreFailed.outcome}
        >
          <h2 id="admin-core-update-title" className="flex items-start gap-2 text-title-medium">
            {coreTone(coreFailed.outcome) === 'calm' ? (
              <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
            ) : (
              <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
            )}
            <span>{t(`transport.core.outcome.${coreFailed.outcome}.title`)}</span>
          </h2>
          <p className="text-body-large">{t('admin.home.coreUpdateText', { from: coreFailed.from, to: coreFailed.to })}</p>
          <Button asChild className={wrapButtonClass}>
            <Link to={TRANSPORT_PATH} aria-describedby="admin-core-update-title">
              {t('admin.home.coreUpdateShow')}
            </Link>
          </Button>
        </section>
      )}

      {grants.state === 'ready' && areas.length > 0 ? (
        <AreaTiles
          areas={areas}
          badges={{
            ...(typeof printOpen === 'number' && printOpen > 0 ? { [INBOX_ADMIN_PATH]: t('admin.home.printOpen', { count: printOpen }) } : {}),
            ...(health ? { [SYSTEM_PATH]: t(`system.status.${health.status}`) } : {}),
          }}
          notes={printOpen === 'error' ? { [INBOX_ADMIN_PATH]: t('admin.home.printOpenError') } : undefined}
        />
      ) : (
        <div className="flex flex-col items-start gap-3 rounded-large bg-surface-container-low p-4" data-rights-problem="">
          <p role="alert" className="text-body-large">
            {t(grants.state === 'error' ? 'admin.home.error' : 'admin.home.empty')}
          </p>
          <Button variant="outline" className={wrapButtonClass} onClick={() => reload(true)}>
            {t('admin.home.retry')}
          </Button>
        </div>
      )}

      <Button asChild variant="ghost" className={cn('self-start', wrapButtonClass)}>
        <Link to="/">{t('admin.home.toDesk')}</Link>
      </Button>
    </div>
  );
}

/**
 * The number of open entries of the print list, from the counts of the
 * documents (no names travel for a number); 0 without the right, "error" if
 * it cannot be read.
 */
function usePrintOpen(allowed: boolean): number | 'error' {
  const [open, setOpen] = useState<number | 'error'>(0);
  useEffect(() => {
    if (!allowed) return;
    const controller = new AbortController();
    countPrintOpen(controller.signal).then(
      (n) => !controller.signal.aborted && setOpen(n),
      () => !controller.signal.aborted && setOpen('error'),
    );
    return () => controller.abort();
  }, [allowed]);
  return allowed ? open : 0;
}

/**
 * Whether to offer the assistant "Set up departments": the club has no
 * department yet and nobody chose "Not now" or finished it. dismiss is
 * "Not now" of the card; failed tells it could not be stored.
 */
function useStructureReminder(allowed: boolean): { show: boolean; failed: boolean; dismiss: () => void } {
  const [show, setShow] = useState(false);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (!allowed) return;
    const controller = new AbortController();
    Promise.all([getDepartmentsWizard(controller.signal), listDepartments(controller.signal)]).then(
      ([state, list]) => !controller.signal.aborted && setShow((state === 'open' || state === 'later') && list.length === 0),
      // Quietly without the reminder: it is an offer, not a task.
      () => undefined,
    );
    return () => controller.abort();
  }, [allowed]);
  const dismiss = () => {
    setFailed(false);
    saveDepartmentsWizard('dismissed').then(
      () => setShow(false),
      () => setFailed(true),
    );
  };
  return { show: allowed && show, failed, dismiss };
}

/**
 * Whether to remind of the backup key: none is set up and "Not now" did
 * not hide the card in this browser. Quietly without a card when the state
 * cannot be read.
 */
function useBackupReminder(allowed: boolean): { show: boolean; dismiss: () => void } {
  const [off, setOff] = useState(false);
  const [dismissed, setDismissed] = useState(reminderDismissed);
  useEffect(() => {
    if (!allowed || dismissed) return;
    const controller = new AbortController();
    getBackupReport(controller.signal).then(
      (r) => !controller.signal.aborted && setOff(r.level === 'off'),
      () => undefined,
    );
    return () => controller.abort();
  }, [allowed, dismissed]);
  const dismiss = () => {
    dismissReminder();
    setDismissed(true);
  };
  return { show: allowed && !dismissed && off, dismiss };
}

/**
 * The last core update when it did not bring the new core and nobody
 * confirmed it yet; null without the right or when it cannot be read.
 */
function useCoreFailed(allowed: boolean): CoreUpdate | null {
  const [failed, setFailed] = useState<CoreUpdate | null>(null);
  useEffect(() => {
    if (!allowed) return;
    const controller = new AbortController();
    getCoreUpdate(controller.signal).then(
      (s) => !controller.signal.aborted && setFailed(coreFailedUnseen(s)),
      () => undefined,
    );
    return () => controller.abort();
  }, [allowed]);
  return allowed ? failed : null;
}

/**
 * The result of a core restore nobody confirmed with "Got it" on the
 * Backup page (showResult); null without both rights, when it cannot be
 * read, and for a refusal, which changed nothing.
 */
function useRestoreResult(allowed: boolean): RestoreResult | null {
  const [result, setResult] = useState<RestoreResult | null>(null);
  useEffect(() => {
    if (!allowed) return;
    const controller = new AbortController();
    getRestoreStatus(controller.signal).then(
      (s) => !controller.signal.aborted && setResult(showResult(s.result, Date.now()) && s.result.outcome !== 'refused' ? s.result : null),
      () => undefined,
    );
    return () => controller.abort();
  }, [allowed]);
  return allowed ? result : null;
}

/**
 * The last state of the server for the tile "System" (its overall state
 * as text); null without the right or when it cannot be read.
 */
function useSystemHealth(allowed: boolean): Health | null {
  const [health, setHealth] = useState<Health | null>(null);
  useEffect(() => {
    if (!allowed) return;
    const controller = new AbortController();
    getHealth(false, controller.signal).then(
      (h) => !controller.signal.aborted && setHealth(h),
      () => undefined,
    );
    return () => controller.abort();
  }, [allowed]);
  return allowed ? health : null;
}

/**
 * Links with symbol, name and a sentence; one column on phones, two from
 * 600px. badges adds a short note to the tile of a path, e.g. a count;
 * notes a quiet line, e.g. that the count is missing.
 */
export function AreaTiles({
  areas,
  badges,
  notes,
}: {
  areas: Destination[];
  badges?: Record<string, string>;
  notes?: Record<string, string>;
}) {
  const { t } = useTranslation();
  return (
    <ul className="grid grid-cols-1 gap-3 medium:grid-cols-2">
      {areas.map(({ to, label, icon: Icon, hint, linkState }) => (
        <li key={to} className="flex flex-col">
          <Link to={to} state={linkState} className={adminTileClass}>
            <Icon aria-hidden="true" className="mt-0.5 size-6 shrink-0 text-primary" />
            <span className="flex min-w-0 flex-col gap-1">
              <span className="text-title-medium wrap-anywhere">{t(label)}</span>
              {hint && <span className="text-body-medium text-on-surface-variant">{t(hint)}</span>}
              {badges?.[to] && (
                <span className="self-start rounded-small bg-secondary-container px-2 py-0.5 text-label-large text-on-secondary-container">
                  {badges[to]}
                </span>
              )}
              {notes?.[to] && <span className="text-body-small text-on-surface-variant">{notes[to]}</span>}
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
