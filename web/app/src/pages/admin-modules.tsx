import { useCallback, useEffect, useId, useRef, useState, type ReactNode, type Ref } from 'react';
import { useTranslation } from 'react-i18next';
import {
  CircleArrowUp,
  CircleCheck,
  CircleHelp,
  CirclePause,
  DatabaseBackup,
  ExternalLink,
  Hourglass,
  Info,
  KeyRound,
  Play,
  Plus,
  RefreshCw,
  Settings,
  Square,
  TriangleAlert,
  X,
  type LucideIcon,
} from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Checking } from '@/components/checking';
import { useDesktopOnly } from '@/components/desktop-only';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import {
  AddModuleDialog,
  ModuleActionDialog,
  ModuleMenu,
  RemoveModuleDialog,
  SetupNowLink,
  useManageErrorText,
  type ModuleQuestion,
} from '@/components/module-dialogs';
import { PublisherInfo } from '@/components/module-publisher';
import { ModuleUpdateDialog } from '@/components/module-update-dialog';
import { AddressConsentBox, AddressConsentWaiting } from '@/components/module-address-consent';
import { RoleHintsDialog, RoleHintsOutcome, type RoleHintsResult } from '@/components/module-role-hints';
import { PageHeading } from '@/components/page-heading';
import { useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import {
  applyRoleHints,
  backupAllModules,
  backupModule,
  dismissedUpdate,
  dismissUpdate,
  getCatalog,
  getJobs,
  getModules,
  installModule,
  needsAddressConsent,
  JOB_POLL_MS,
  moduleName,
  openRoleHints,
  removeModule,
  roleHintLanguage,
  RIGHT_MODULES_MANAGE,
  startModule,
  stopModule,
  updateModule,
  type CatalogModule,
  type ModuleInfo,
  type ModuleJob,
  type ModuleOverview,
  type ModuleSetup,
  type ModuleState,
  type RoleHintChoice,
} from '@/lib/modules';
import { useApiError } from '@/lib/use-api-error';

const MIB = 1024 * 1024;

type Load =
  | { state: 'loading' }
  | { state: 'error' }
  // failed: the last refresh did not work; the list is the one before.
  | { state: 'ready'; data: ModuleOverview; at: Date; failed: boolean };

const STATE_ICONS: Record<ModuleState, LucideIcon> = {
  running: CircleCheck,
  starting: Hourglass,
  stopped: CirclePause,
  failing: TriangleAlert,
  unknown: CircleHelp,
};

const STATE_CLASSES: Record<ModuleState, string> = {
  running: 'bg-secondary-container text-on-secondary-container',
  starting: 'bg-surface-container-highest text-on-surface',
  stopped: 'bg-surface-container-highest text-on-surface',
  failing: 'bg-error-container text-on-error-container',
  unknown: 'bg-surface-container-highest text-on-surface-variant',
};

/** A job this page follows, with the name to show for its module. */
type Tracked = { job: ModuleJob; name: Record<string, string> };

/** Suggested roles to take over once the job of jobId has succeeded. */
type PendingRoles = { jobId: string; module: string; name: Record<string, string>; choices: RoleHintChoice[] };

/** A question before a module action, with the module it is about. */
type Asking = { kind: 'stop' | 'backup'; module: ModuleInfo } | { kind: 'backupAll' };

/**
 * The error of the last module action, below the buttons it came from: a
 * module card, or "Back up all modules" (all). Cleared by the next click.
 */
type ActionError = { target: string | 'all'; text: string };

/** States in which a module offers "Start"; in the others it offers "Stop". */
const STARTABLE: readonly ModuleState[] = ['stopped', 'failing', 'unknown'];

/**
 * Verwaltung → Module: every module with version, state and its use of
 * memory and CPU against its limits, and a link to open it. The state
 * comes from vos-supervisor through the core and is loaded on opening and
 * on "Refresh". With core.modules.manage the page also installs modules of
 * the catalog, sets up the sign-in of an installed module again, starts,
 * stops, backs up, updates and removes modules; while such a job runs, it asks for
 * its state every two seconds and loads the list again when it is done, so
 * "Open" appears without a restart of the core.
 */
export function AdminModulesPage() {
  const { t, i18n } = useTranslation();
  const onError = useApiError();
  const grants = useGrants();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog: reauthDialog } = useReauth(totp);
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [busy, setBusy] = useState(true);
  const [attempt, setAttempt] = useState(0);
  const [forbidden, setForbidden] = useState(false);
  const [adding, setAdding] = useState(false);
  const [removing, setRemoving] = useState<ModuleInfo | null>(null);
  const [running, setRunning] = useState<Tracked | null>(null);
  const [outcome, setOutcome] = useState<Tracked | null>(null);
  const [asking, setAsking] = useState<Asking | null>(null);
  // The module whose update dialog is open.
  const [updating, setUpdating] = useState<ModuleInfo | null>(null);
  // Bumped by "Not now", which this browser keeps (dismissedUpdate).
  const [, setDismissals] = useState(0);
  const putAsideID = useRef<string | null>(null);
  const [actionError, setActionError] = useState<ActionError | null>(null);
  const errorText = useManageErrorText();
  const progressRef = useRef<HTMLElement>(null);
  // Set when this page started the job: the focus moves to its progress.
  const focusProgress = useRef(false);
  // The manifests the core installs with; null until known.
  const [catalog, setCatalog] = useState<CatalogModule[] | null>(null);
  const looked = useRef(false);
  const catalogAsked = useRef(false);
  // The roles chosen with the running install or update.
  const rolesAfter = useRef<PendingRoles | null>(null);
  // Its job succeeded: the roles are taken over now.
  const [rolesDue, setRolesDue] = useState<PendingRoles | null>(null);
  const [rolesResult, setRolesResult] = useState<RoleHintsResult | null>(null);
  // The roles changed meanwhile: the suggestions of this module once more.
  const [rolesReview, setRolesReview] = useState<{ module: string; name: Record<string, string> } | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    setBusy(true);
    getModules(controller.signal).then(
      (data) => {
        if (controller.signal.aborted) return;
        setLoad({ state: 'ready', data, at: new Date(), failed: false });
        setBusy(false);
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        setBusy(false);
        const problem = onError(err);
        if (problem === 'unauthenticated') return;
        if (problem === 'forbidden') {
          setForbidden(true);
          return;
        }
        setLoad((prev) => (prev.state === 'ready' ? { ...prev, failed: true } : { state: 'error' }));
      },
    );
    return () => controller.abort();
  }, [attempt, onError]);

  const refresh = useCallback(() => {
    setActionError(null);
    if (!busy) setAttempt((n) => n + 1);
  }, [busy]);

  // Shows err below the buttons of target; nothing when the confirmation was cancelled.
  const fail = useCallback(
    (target: ActionError['target'], err: unknown) => {
      const text = errorText(err);
      setActionError(text ? { target, text } : null);
      return text !== '';
    },
    [errorText],
  );

  const supervisorOK = load.state === 'ready' && load.data.supervisor === 'ok';
  const canManage = grantsHave(grants, RIGHT_MODULES_MANAGE) && supervisorOK;
  // On a phone the overview, the catalog and running jobs stay; the buttons go.
  const desktop = useDesktopOnly('modules');
  const canAct = canManage && !desktop.blocked;

  // A job that runs already (started before a reload, or elsewhere) shows too.
  useEffect(() => {
    if (!canManage || looked.current) return;
    looked.current = true;
    const controller = new AbortController();
    getJobs(controller.signal).then(
      (jobs) => {
        const newest = jobs[0];
        if (!controller.signal.aborted && newest?.state === 'running') {
          setRunning((prev) => prev ?? { job: newest, name: {} });
        }
      },
      () => undefined,
    );
    return () => controller.abort();
  }, [canManage]);

  // "Set up" helps only a module with its own surface (ingress); the core
  // takes the catalog's manifest for it. Without the catalog the card
  // keeps its help link, without an error.
  useEffect(() => {
    if (!canManage || catalogAsked.current) return;
    catalogAsked.current = true;
    let settled = false;
    const controller = new AbortController();
    getCatalog(controller.signal).then(
      (mods) => {
        settled = true;
        if (!controller.signal.aborted) setCatalog(mods);
      },
      () => {
        settled = true;
      },
    );
    return () => {
      controller.abort();
      // Asked again if the answer did not come (e.g. a second mount).
      if (!settled) catalogAsked.current = false;
    };
  }, [canManage]);

  // The installed manifest says whether the module sends mail; without the
  // catalog the dialog leaves the hint out.
  const removingEntry = removing ? catalog?.find((c) => c.id === removing.id) : undefined;

  const runningID = running?.job.id;
  useEffect(() => {
    if (!runningID) return;
    let inFlight = false;
    const controller = new AbortController();
    const timer = setInterval(() => {
      if (inFlight) return;
      inFlight = true;
      getJobs(controller.signal).then(
        (jobs) => {
          inFlight = false;
          if (controller.signal.aborted) return;
          const job = jobs.find((j) => j.id === runningID);
          if (job?.state === 'running') return;
          const due = rolesAfter.current;
          if (due && due.jobId === runningID) {
            rolesAfter.current = null;
            if (job?.state === 'succeeded') setRolesDue(due);
          }
          // Gone means the supervisor restarted; the list tells the rest.
          setRunning((prev) => {
            if (prev && job) setOutcome({ job, name: prev.name });
            return null;
          });
          setAttempt((n) => n + 1);
          // An update changes what the catalog offers the module.
          if (job?.action === 'update') void getCatalog().then(setCatalog, () => undefined);
        },
        () => {
          // A failed poll is tried again with the next tick.
          inFlight = false;
        },
      );
    }, JOB_POLL_MS);
    return () => {
      clearInterval(timer);
      controller.abort();
    };
  }, [runningID]);

  // Remembers the roles chosen with job, to take them over once it succeeded.
  const rolesWith = useCallback((job: ModuleJob, module: string, name: Record<string, string>, choices: RoleHintChoice[]) => {
    setRolesResult(null);
    rolesAfter.current = choices.length > 0 ? { jobId: job.id, module, name, choices } : null;
  }, []);

  const install = useCallback(
    async (m: CatalogModule, roles: RoleHintChoice[], addressConsent: boolean) => {
      const job = await withReauth(() => installModule(m, addressConsent));
      rolesWith(job, m.id, m.name, roles);
      setOutcome(null);
      setRunning({ job, name: m.name });
      setAdding(false);
    },
    [rolesWith, withReauth],
  );

  // Takes the chosen roles over. The module stays installed whatever
  // happens; a role that changed meanwhile shows the suggestions anew.
  const applyRoles = useCallback(
    async (due: Omit<PendingRoles, 'jobId'>) => {
      try {
        await withReauth(() => applyRoleHints(due.module, roleHintLanguage(i18n.language), due.choices));
        setRolesReview(null);
        setRolesResult({ kind: 'applied', count: due.choices.length });
      } catch (err) {
        if (err instanceof ApiError && err.code === 'changed') {
          const mods = await getCatalog().catch(() => null);
          if (mods) setCatalog(mods);
          const entry = mods?.find((c) => c.id === due.module);
          if (entry && openRoleHints(entry.roleHints).length > 0) {
            setRolesResult(null);
            setRolesReview({ module: due.module, name: due.name });
            return;
          }
        }
        if (onError(err) === 'unauthenticated') return;
        setRolesReview(null);
        setRolesResult({ kind: 'failed' });
      }
    },
    [i18n.language, onError, withReauth],
  );

  useEffect(() => {
    if (!rolesDue) return;
    setRolesDue(null);
    void applyRoles(rolesDue);
  }, [rolesDue, applyRoles]);

  // Installing again restarts the module with a new sign-in; the core sets
  // up address and client with the job. It installs the catalog entry the
  // page knows; if the catalog has changed since, it is read again before
  // the card says so (the error comes from useManageErrorText), and "Set
  // up" waits until then, so a second click does not send the old entry.
  const setUp = useCallback(
    async (m: ModuleInfo, entry: CatalogModule, addressConsent: boolean) => {
      try {
        const job = await withReauth(() => installModule(entry, addressConsent));
        setOutcome(null);
        setRunning({ job, name: m.name });
      } catch (err) {
        if (err instanceof ApiError && err.code === 'catalog_differs') {
          // Without an answer the card keeps the entry it has; the error says to try again.
          await getCatalog().then(setCatalog, () => undefined);
        }
        throw err;
      }
    },
    [withReauth],
  );

  // A started job: its progress takes the place and, after a dialog, the focus.
  const track = useCallback((job: ModuleJob, name: Record<string, string>) => {
    focusProgress.current = true;
    setOutcome(null);
    setRunning({ job, name });
  }, []);

  useEffect(() => {
    if (!running || !focusProgress.current) return;
    focusProgress.current = false;
    progressRef.current?.focus();
  }, [running]);

  const start = useCallback(
    async (m: ModuleInfo) => track(await withReauth(() => startModule(m.id)), m.name),
    [track, withReauth],
  );

  const backUp = useCallback(
    async (m: ModuleInfo) => track(await withReauth(() => backupModule(m.id)), m.name),
    [track, withReauth],
  );

  // A failed job closes the question; its error shows below the buttons that
  // asked, where the dialog gives the focus back. A cancelled confirmation
  // keeps the question open.
  const confirmAsked = useCallback(async () => {
    if (!asking) return;
    const target = asking;
    try {
      if (target.kind === 'backupAll') {
        track(await withReauth(backupAllModules), {});
      } else if (target.kind === 'stop') {
        track(await withReauth(() => stopModule(target.module.id)), target.module.name);
      } else {
        await backUp(target.module);
      }
    } catch (err) {
      if (!fail(target.kind === 'backupAll' ? 'all' : target.module.id, err)) return;
    }
    setAsking(null);
  }, [asking, backUp, fail, track, withReauth]);

  // The update the dialog showed, with exactly its consent. If the catalog
  // has changed since, it is read again before the dialog says so, and the
  // dialog then shows the new details.
  const update = useCallback(
    async (m: ModuleInfo, entry: CatalogModule, roles: RoleHintChoice[], addressConsent: boolean) => {
      let job: ModuleJob;
      try {
        job = await withReauth(() => updateModule(entry, entry.consent, addressConsent));
      } catch (err) {
        if (err instanceof ApiError && err.code === 'catalog_differs') {
          await getCatalog().then(setCatalog, () => undefined);
        }
        throw err;
      }
      rolesWith(job, m.id, m.name, roles);
      setUpdating(null);
      track(job, m.name);
    },
    [rolesWith, track, withReauth],
  );

  const remove = useCallback(
    async (purge: boolean, confirm: string) => {
      if (!removing) return;
      const target = removing;
      const job = await withReauth(() => removeModule(target.id, purge, confirm));
      setOutcome(null);
      setRunning({ job, name: target.name });
      setRemoving(null);
    },
    [removing, withReauth],
  );

  if (forbidden) return <Forbidden />;

  const lang = i18n.language;
  const time = (d: Date) => new Intl.DateTimeFormat(lang, { timeStyle: 'short' }).format(d);
  const modules =
    load.state === 'ready'
      ? [...load.data.modules].sort((a, b) => moduleName(a, lang).localeCompare(moduleName(b, lang), lang))
      : [];
  // The name of a job's module: as the page knows it, else its ID.
  const nameOf = (tracked: Tracked) => {
    const known = modules.find((m) => m.id === tracked.job.module);
    return moduleName({ id: tracked.job.module, name: known && Object.keys(known.name).length > 0 ? known.name : tracked.name }, lang);
  };
  const anyManaged = modules.some((m) => m.managed);
  const question: ModuleQuestion | null =
    asking === null
      ? null
      : asking.kind === 'backupAll'
        ? asking
        : { kind: asking.kind, name: moduleName(asking.module, lang) };

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('modules.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('modules.intro')}</p>
      </header>

      {load.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('modules.loading')}
        </p>
      )}

      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-3 rounded-large bg-surface-container-low p-4">
          <p role="alert" className="text-body-large">
            {t('modules.error')}
          </p>
          <Button variant="outline" className={wrapButtonClass} onClick={refresh} aria-disabled={busy || undefined}>
            {t('modules.retry')}
          </Button>
        </div>
      )}

      {load.state === 'ready' && (
        <>
          {canManage && desktop.notice}
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <Button
              variant="outline"
              className={wrapButtonClass}
              onClick={refresh}
              aria-disabled={busy || undefined}
              data-refresh=""
            >
              <RefreshCw aria-hidden="true" className={cn(busy && 'motion-safe:animate-spin')} />
              {t('modules.refresh')}
            </Button>
            <p role="status" className="text-body-medium text-on-surface-variant">
              {busy ? t('modules.refreshing') : t('modules.updated', { time: time(load.at) })}
            </p>
          </div>

          {load.failed && (
            <p role="alert" className="text-body-large" data-refresh-failed="">
              {t('modules.refreshError')}
            </p>
          )}

          <SupervisorBanner state={load.data.supervisor} />

          {canAct && (!running || anyManaged) && (
            <div className="flex flex-wrap items-center gap-2">
              {!running && (
                <Button
                  className={wrapButtonClass}
                  onClick={() => {
                    setActionError(null);
                    setAdding(true);
                  }}
                  data-add=""
                >
                  <Plus aria-hidden="true" />
                  {t('modules.add')}
                </Button>
              )}
              {anyManaged && (
                <BackupAllButton
                  locked={running !== null}
                  onClick={() => {
                    setActionError(null);
                    setAsking({ kind: 'backupAll' });
                  }}
                />
              )}
            </div>
          )}
          {canAct && anyManaged && (
            <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-action-error="all">
              {actionError?.target === 'all' && actionError.text}
            </div>
          )}

          {running && <JobProgress ref={progressRef} job={running.job} name={nameOf(running)} />}

          {/* Always there while the list is, so the end of a job is announced where its progress was. */}
          <div aria-live="polite" aria-atomic="true" className="empty:hidden">
            {outcome && (
              <JobOutcome
                job={outcome.job}
                name={nameOf(outcome)}
                setup={modules.find((m) => m.id === outcome.job.module)?.setup}
                onDismiss={() => setOutcome(null)}
              />
            )}
          </div>
          <div aria-live="polite" aria-atomic="true" className="empty:hidden">
            {rolesResult && <RoleHintsOutcome result={rolesResult} onDismiss={() => setRolesResult(null)} />}
          </div>

          {modules.length === 0 ? (
            <div className="flex flex-col items-start gap-2 rounded-large bg-surface-container-low p-4" data-empty="">
              <p className="text-body-large">{t('modules.empty')}</p>
              <HelpLink href={helpHref('supervisor', 'pruefen')}>{t('modules.emptyHelp')}</HelpLink>
            </div>
          ) : (
            <ul className="grid grid-cols-1 gap-3 medium:grid-cols-2">
              {modules.map((m) => {
                const entry = catalog?.find((c) => c.id === m.id);
                const ingress = entry?.ingress;
                const offer = canAct && m.managed && entry?.updateAvailable ? entry.version : null;
                const putAside = offer !== null && dismissedUpdate(m.id) === offer;
                const openUpdate = () => {
                  setActionError(null);
                  setUpdating(m);
                };
                return (
                  <li key={m.id} className="flex flex-col">
                    <ModuleCard
                      module={m}
                      supervisor={load.data.supervisor}
                      // null: the catalog is known but has no entry for the module.
                      publisher={entry ? entry.publisher : catalog && m.managed ? null : undefined}
                      noSurface={ingress === false}
                      onRemove={canAct && m.managed && !running ? () => setRemoving(m) : undefined}
                      // Put aside with "Not now": the update waits in the menu.
                      menuUpdate={putAside && !running && m.update === '' ? { version: offer, onClick: openUpdate } : undefined}
                      onSetUp={
                        canAct && m.managed && !running && entry?.ingress === true
                          ? (addressConsent) => setUp(m, entry, addressConsent)
                          : undefined
                      }
                      askAddress={entry !== undefined && needsAddressConsent(entry)}
                      actions={
                        canAct && m.managed ? (
                          <ModuleActions
                            module={m}
                            jobRunning={running !== null}
                            // Without the catalog "Back up" stays; the core says if it cannot.
                            canBackUp={entry?.database !== ''}
                            error={actionError?.target === m.id ? actionError.text : ''}
                            onClick={() => setActionError(null)}
                            onFail={(err) => fail(m.id, err)}
                            onStart={() => start(m)}
                            onStop={() => setAsking({ kind: 'stop', module: m })}
                            onBackUp={entry?.database === 'sqlite' ? () => setAsking({ kind: 'backup', module: m }) : () => backUp(m)}
                            updateVersion={putAside ? null : offer}
                            onUpdate={openUpdate}
                          />
                        ) : undefined
                      }
                    />
                  </li>
                );
              })}
            </ul>
          )}

          {modules.length > 0 && <HelpLink href={helpHref('module', 'zustaende')}>{t('modules.statesHelp')}</HelpLink>}
        </>
      )}


      <AddModuleDialog open={adding} onClose={() => setAdding(false)} onInstall={install} />
      <RemoveModuleDialog
        module={removing}
        permissions={removingEntry ? (removingEntry.previous?.permissions ?? removingEntry.permissions) : []}
        onClose={() => setRemoving(null)}
        onRemove={remove}
      />
      <ModuleActionDialog question={question} onClose={() => setAsking(null)} onConfirm={confirmAsked} />
      <ModuleUpdateDialog
        module={updating}
        backupKey={load.state === 'ready' ? load.data.backupKey : undefined}
        entry={updating ? catalog?.find((c) => c.id === updating.id) : undefined}
        onLater={() => setUpdating(null)}
        onNotNow={() => {
          const entry = updating && catalog?.find((c) => c.id === updating.id);
          if (entry) dismissUpdate(entry.id, entry.version);
          putAsideID.current = updating?.id ?? null;
          setDismissals((n) => n + 1);
          setUpdating(null);
        }}
        onUpdate={(entry, roles, addressConsent) =>
          updating ? update(updating, entry, roles, addressConsent) : Promise.resolve()
        }
        // The button left the card for its menu: the focus goes there.
        returnFocus={() => {
          const id = putAsideID.current;
          if (id) document.querySelector<HTMLElement>(`article[data-module="${CSS.escape(id)}"] [data-menu]`)?.focus();
        }}
      />
      <RoleHintsDialog
        open={rolesReview !== null && !desktop.blocked}
        name={rolesReview ? moduleName({ id: rolesReview.module, name: rolesReview.name }, lang) : ''}
        hints={(rolesReview && catalog?.find((c) => c.id === rolesReview.module)?.roleHints) || []}
        onApply={(choices) => (rolesReview ? applyRoles({ ...rolesReview, choices }) : Promise.resolve())}
        onClose={() => setRolesReview(null)}
      />
      {reauthDialog}
    </div>
  );
}

/** A running job: what happens, with an indeterminate progress bar. */
function JobProgress({ job, name, ref }: { job: ModuleJob; name: string; ref?: Ref<HTMLElement> }) {
  const { t } = useTranslation();
  const text = t(`modules.job.${job.all ? 'backupAll' : job.action}`, { name });
  return (
    <section
      ref={ref}
      tabIndex={-1}
      aria-label={text}
      className="flex flex-col gap-2 rounded-medium bg-surface-container-high p-4 text-on-surface focus:outline-hidden focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
      data-job={job.state}
    >
      <p className="text-title-medium">{text}</p>
      <div
        role="progressbar"
        aria-label={text}
        aria-valuetext={text}
        className="h-1 w-full overflow-hidden rounded-full bg-surface-container-highest"
      >
        <div className="h-full w-1/3 rounded-full bg-primary motion-safe:animate-pulse" />
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('modules.job.hint')}</p>
    </section>
  );
}

/** The text of a finished job by action, below modules.job. */
const DONE: Record<ModuleJob['action'], string> = {
  install: 'installed',
  remove: 'removed',
  start: 'started',
  stop: 'stopped',
  backup: 'backedUp',
  update: 'updated',
};

/** How a job ended, in everyday words; for a failure with icon and text. */
function JobOutcome({
  job,
  name,
  setup,
  onDismiss,
}: {
  job: ModuleJob;
  name: string;
  /** The setup wizard of the module, as the list read after the job. */
  setup?: ModuleSetup;
  onDismiss: () => void;
}) {
  const { t } = useTranslation();
  const failed = job.state === 'failed';
  let text: string;
  const key = job.all ? 'backupAll' : job.action;
  if (failed) {
    const reason = t(`modules.jobCodes.${job.code ?? 'failed'}`);
    text = t(`modules.job.${key}Failed`, { name, reason });
  } else if (job.action === 'remove' && job.purge) {
    text = t('modules.job.removedData', { name });
  } else {
    text = t(`modules.job.${DONE[job.action]}${job.all ? 'All' : ''}`, { name });
  }
  const Icon = failed ? TriangleAlert : CircleCheck;
  return (
    <section
      className={cn(
        'flex items-start gap-3 rounded-medium p-4',
        failed ? 'bg-error-container text-on-error-container' : 'bg-secondary-container text-on-secondary-container',
      )}
      data-outcome={job.state}
    >
      <Icon aria-hidden="true" className="mt-0.5 size-6 shrink-0" />
      <div className="flex min-w-0 grow flex-col items-start gap-2">
        <p className="text-body-large">{text}</p>
        {failed && (job.code === 'no_recipients' || job.code === 'recipients_unreadable') && (
          <HelpLink href={helpHref('backup', 'schluessel')}>{t('modules.actions.keyHelp')}</HelpLink>
        )}
        {!failed && job.action === 'install' && <SetupNowLink name={name} setup={setup} />}
        {failed && job.code === 'publisher_differs' && (
          <HelpLink href={helpHref('module-anbieter', 'wechsel')} className="text-on-error-container">
            {t('modules.publisher.switchHelp')}
          </HelpLink>
        )}
      </div>
      <Button variant="ghost" size="icon" aria-label={t('modules.job.dismiss')} onClick={onDismiss}>
        <X aria-hidden="true" />
      </Button>
    </section>
  );
}

function SupervisorBanner({ state }: { state: ModuleOverview['supervisor'] }) {
  const { t } = useTranslation();
  if (state === 'ok') return null;
  const off = state === 'off';
  const Icon = off ? Info : TriangleAlert;
  return (
    <section
      aria-labelledby="modules-banner-title"
      className="flex items-start gap-3 rounded-medium bg-surface-container-high p-4 text-on-surface"
      data-banner={state}
    >
      <Icon aria-hidden="true" className="mt-0.5 size-6 shrink-0 text-on-surface-variant" />
      <div className="flex min-w-0 flex-col gap-2">
        <h2 id="modules-banner-title" className="text-title-medium">
          {t(off ? 'modules.off.title' : 'modules.unavailable.title')}
        </h2>
        <p className="text-body-large">{t(off ? 'modules.off.text' : 'modules.unavailable.text')}</p>
        {off && <HelpLink href={helpHref('supervisor', 'pruefen')}>{t('modules.off.help')}</HelpLink>}
      </div>
    </section>
  );
}

function ModuleCard({
  module: m,
  supervisor,
  publisher,
  noSurface,
  onRemove,
  menuUpdate,
  onSetUp,
  askAddress = false,
  actions,
}: {
  module: ModuleInfo;
  supervisor: ModuleOverview['supervisor'];
  /** Who publishes the module, from its catalog entry; null when the catalog has none, undefined without the catalog. */
  publisher?: string | null;
  /** The catalog says the module has no surface of its own: "Set up" would do nothing. */
  noSurface: boolean;
  /** Set when the account may remove the module now. */
  onRemove?: () => void;
  /** An update put aside with "Not now", offered in the menu (only with onRemove). */
  menuUpdate?: { version: string; onClick: () => void };
  /** Set when the account may set up the sign-in of the module now; with the tick for addresses. */
  onSetUp?: (addressConsent: boolean) => Promise<void>;
  /** "Set up" installs a version that wants postal addresses without consent: it needs the tick. */
  askAddress?: boolean;
  /** Start, stop and back up; set when the account may manage the module. */
  actions?: ReactNode;
}) {
  const { t, i18n } = useTranslation();
  const titleId = useId();
  const lang = i18n.language;
  // A surface that keeps failing is "disturbed", whatever its container says.
  const state: ModuleState = m.disturbed ? 'failing' : m.state;
  const Icon = STATE_ICONS[state];
  const details = [
    m.version && t('modules.version', { version: m.version }),
    m.installedAt &&
      t('modules.since', { date: new Intl.DateTimeFormat(lang, { dateStyle: 'long' }).format(new Date(m.installedAt)) }),
  ].filter(Boolean);

  return (
    <article
      aria-labelledby={titleId}
      className="flex grow flex-col gap-3 rounded-medium bg-surface-container p-4 text-on-surface"
      data-module={m.id}
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <h2 id={titleId} className="text-title-medium wrap-anywhere">
          {moduleName(m, lang)}
        </h2>
        <div className="flex items-center gap-1">
          <span
            className={cn('inline-flex items-center gap-1 rounded-small px-2 py-1 text-label-large', STATE_CLASSES[state])}
            data-state={state}
          >
            <Icon aria-hidden="true" className="size-4" />
            {t(`modules.states.${state}`)}
          </span>
          {onRemove && <ModuleMenu name={moduleName(m, lang)} onRemove={onRemove} update={menuUpdate} />}
        </div>
      </div>
      {details.length > 0 && <p className="text-body-medium text-on-surface-variant">{details.join(' · ')}</p>}
      {publisher && <PublisherInfo publisher={publisher} />}
      {publisher === null && (
        <p className="text-body-medium text-on-surface-variant" data-publisher="">
          {t('modules.publisher.unknown')}
        </p>
      )}
      {m.disturbed && <p className="text-body-medium">{t('modules.disturbed')}</p>}

      {m.resources && <Usage resources={m.resources} />}

      {!m.managed && supervisor === 'ok' && (
        <p className="text-body-medium text-on-surface-variant">{t('modules.unmanaged')}</p>
      )}

      {!m.signIn && <SignInMissing titleId={titleId} noSurface={noSurface} onSetUp={onSetUp} askAddress={askAddress} />}

      {actions}

      {m.setup && <SetupEntry setup={m.setup} titleId={titleId} />}

      {m.url && (
        <Button asChild variant="outline" className={cn('self-start', wrapButtonClass)}>
          <a href={m.url} target="_blank" rel="noopener noreferrer" aria-describedby={titleId}>
            <ExternalLink aria-hidden="true" />
            {t('modules.open')}
            <span className="sr-only">{` (${t('help.newTab')})`}</span>
          </a>
        </Button>
      )}
    </article>
  );
}

/**
 * The setup wizard of a module (provides.setup): "Configure settings"
 * while it is open or after "Not now" (nothing was started), "Continue
 * settings" after "Later", a note once it is done, nothing while the state
 * is unknown. Without the right of the wizard there is no address, so no
 * button.
 */
function SetupEntry({ setup, titleId }: { setup: ModuleSetup; titleId: string }) {
  const { t } = useTranslation();
  if (setup.state === 'done') {
    return (
      <p className="flex items-center gap-1 text-body-medium text-on-surface-variant" data-setup="done">
        <CircleCheck aria-hidden="true" className="size-4" />
        {t('modules.setup.done')}
      </p>
    );
  }
  if (setup.state === 'unknown' || !setup.url) return null;
  const open = setup.state === 'open';
  return (
    <Button asChild variant={open ? 'default' : 'outline'} className={cn('self-start', wrapButtonClass)}>
      <a href={setup.url} aria-describedby={titleId} data-setup={setup.state}>
        <Settings aria-hidden="true" />
        {t(setup.state === 'later' ? 'modules.setup.resume' : 'modules.setup.start')}
      </a>
    </Button>
  );
}

/** "Back up all modules": locked with a reason while a job runs. */
function BackupAllButton({ locked, onClick }: { locked: boolean; onClick: () => void }) {
  const { t } = useTranslation();
  const reasonId = useId();
  return (
    <>
      <Button
        variant="outline"
        className={cn(wrapButtonClass, locked && 'opacity-38')}
        aria-disabled={locked || undefined}
        aria-describedby={locked ? reasonId : undefined}
        onClick={() => {
          if (!locked) onClick();
        }}
        data-backup-all=""
      >
        <DatabaseBackup aria-hidden="true" />
        {t('modules.actions.backupAll')}
      </Button>
      {locked && (
        <p id={reasonId} className="text-body-medium text-on-surface-variant" data-locked="job">
          {t('modules.locked.job')}
        </p>
      )}
    </>
  );
}

type Action = 'start' | 'stop' | 'backup';

/**
 * Start or stop by the state of the module, back up, and the update the
 * catalog offers. While a job runs every button is locked; amid an update
 * start, back up and update are, but the module can still be stopped.
 * Locked buttons stay focusable and say why.
 * Between a click and the answer the clicked button shows that it checks
 * and every button waits, without being dimmed.
 */
function ModuleActions({
  module: m,
  jobRunning,
  canBackUp,
  error,
  onClick,
  onFail,
  onStart,
  onStop,
  onBackUp,
  updateVersion,
  onUpdate,
}: {
  module: ModuleInfo;
  jobRunning: boolean;
  /** false when the module has no data of its own (catalog). */
  canBackUp: boolean;
  /** The error of the last action of this module, below the buttons. */
  error: string;
  /** Any click of a button that is not locked. */
  onClick: () => void;
  onFail: (err: unknown) => void;
  onStart: () => Promise<void>;
  onStop: () => void;
  /** Starts the backup, or asks first. */
  onBackUp: () => Promise<void> | void;
  /** The version the catalog offers as an update, unless put aside; null without one. */
  updateVersion: string | null;
  /** Opens the update dialog. */
  onUpdate: () => void;
}) {
  const { t, i18n } = useTranslation();
  const reasonId = useId();
  const [pending, setPending] = useState<Action | null>(null);

  const updateLock = m.update === '' ? null : m.update === 'restore_pending' ? 'restorePending' : 'updating';
  const reason = jobRunning ? 'job' : updateLock;
  // Start and back up wait for the update; stop waits only for a job.
  const startLocked = jobRunning || updateLock !== null;
  const stopLocked = jobRunning;
  const name = moduleName(m, i18n.language);

  async function run(kind: Action, action: () => Promise<void> | void, locked: boolean) {
    if (locked || pending) return;
    onClick();
    setPending(kind);
    try {
      await action();
    } catch (err) {
      onFail(err);
    } finally {
      setPending(null);
    }
  }

  const props = (kind: Action, locked: boolean, action: () => Promise<void> | void) => ({
    variant: 'outline' as const,
    className: cn(wrapButtonClass, locked && 'opacity-38'),
    'aria-disabled': locked || pending !== null || undefined,
    'aria-describedby': locked && reason ? reasonId : undefined,
    onClick: () => void run(kind, action, locked),
    'data-action': kind,
  });
  const startable = STARTABLE.includes(m.state);

  return (
    <div className="flex flex-col items-start gap-2" data-actions="">
      {updateVersion !== null && (
        <div className="flex flex-col items-start gap-2" data-update-offer={updateVersion}>
          <p className="flex items-center gap-2 text-body-medium">
            <CircleArrowUp aria-hidden="true" className="size-5 shrink-0 text-primary" />
            {t('modules.update.available', { version: updateVersion })}
          </p>
          <Button
            className={cn(wrapButtonClass, startLocked && 'opacity-38')}
            aria-disabled={startLocked || pending !== null || undefined}
            aria-describedby={startLocked && reason ? reasonId : undefined}
            onClick={() => {
              if (startLocked || pending) return;
              onClick();
              onUpdate();
            }}
            data-update=""
          >
            {t('modules.update.action', { version: updateVersion })}
          </Button>
        </div>
      )}
      <div role="group" aria-label={t('modules.actions.label', { name })} className="flex flex-wrap gap-2">
        {startable ? (
          <Button {...props('start', startLocked, onStart)}>
            {pending === 'start' ? (
              <Checking />
            ) : (
              <>
                <Play aria-hidden="true" />
                {t('modules.actions.start')}
              </>
            )}
          </Button>
        ) : (
          <Button {...props('stop', stopLocked, onStop)}>
            {pending === 'stop' ? (
              <Checking />
            ) : (
              <>
                <Square aria-hidden="true" />
                {t('modules.actions.stop')}
              </>
            )}
          </Button>
        )}
        {canBackUp && (
          <Button {...props('backup', startLocked, onBackUp)}>
            {pending === 'backup' ? (
              <Checking />
            ) : (
              <>
                <DatabaseBackup aria-hidden="true" />
                {t('modules.actions.backup')}
              </>
            )}
          </Button>
        )}
      </div>
      {reason && (
        <div className="flex flex-col items-start gap-1" data-locked={reason}>
          <p id={reasonId} className="text-body-medium text-on-surface-variant">
            {t(`modules.locked.${reason}`)}
          </p>
          {reason !== 'job' && (
            <HelpLink href={helpHref('module', 'starten-anhalten')}>{t('modules.actions.help')}</HelpLink>
          )}
        </div>
      )}
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-action-error="">
        {error}
      </div>
    </div>
  );
}

/**
 * A module the core has not set up for sign-in (installed elsewhere, or
 * storing it failed): with the right "Set up", which installs it again.
 * A module that wants postal addresses without consent (a move, the CLI)
 * shows the box with the tick, and "Set up" waits for it. A module
 * without a surface gets the help on setting up its sign-in.
 */
function SignInMissing({
  titleId,
  noSurface,
  onSetUp,
  askAddress,
}: {
  titleId: string;
  noSurface: boolean;
  onSetUp?: (addressConsent: boolean) => Promise<void>;
  askAddress: boolean;
}) {
  const { t } = useTranslation();
  const errorText = useManageErrorText();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  const errorId = useId();
  const errorRef = useRef<HTMLDivElement>(null);
  const canSetUp = onSetUp !== undefined;
  const [addressConsent, setAddressConsent] = useState(false);
  const waitingId = useId();
  const waiting = askAddress && !addressConsent;

  // Reading the catalog again can take "Set up" away (the entry left it or
  // lost its surface) before the error arrives; the error then takes the focus.
  useEffect(() => {
    if (error && !canSetUp) errorRef.current?.focus();
  }, [error, canSetUp]);

  async function setUp() {
    if (!onSetUp || pending || waiting) return;
    setPending(true);
    setError('');
    try {
      await onSetUp(askAddress && addressConsent);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setPending(false);
    }
  }

  return (
    <div className="flex flex-col items-start gap-2" data-sign-in-missing="">
      <p className="flex items-start gap-2 text-body-medium">
        <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-on-surface-variant" />
        <span>{t('modules.signInMissing')}</span>
      </p>
      {onSetUp ? (
        <>
          <p className="text-body-medium text-on-surface-variant">{t('modules.setUpHint')}</p>
          {askAddress && <AddressConsentBox checked={addressConsent} onChange={setAddressConsent} />}
          <Button
            variant="outline"
            className={cn(wrapButtonClass, waiting && 'opacity-38')}
            onClick={setUp}
            aria-disabled={pending || waiting || undefined}
            aria-describedby={[titleId, waiting && waitingId, error && errorId].filter(Boolean).join(' ')}
            data-set-up=""
          >
            {pending ? (
              <Checking />
            ) : (
              <>
                <KeyRound aria-hidden="true" />
                {t('modules.setUp')}
              </>
            )}
          </Button>
          {waiting && <AddressConsentWaiting id={waitingId} />}
        </>
      ) : noSurface ? (
        <HelpLink href={helpHref('module', 'anmeldung')}>{t('modules.signInHelp')}</HelpLink>
      ) : (
        <HelpLink href={helpHref('module', 'nach-dem-installieren')}>{t('modules.setUpHelp')}</HelpLink>
      )}
      <div
        ref={errorRef}
        id={errorId}
        tabIndex={-1}
        aria-live="assertive"
        aria-atomic="true"
        className="text-body-medium text-error empty:hidden"
        data-set-up-error=""
      >
        {error}
      </div>
    </div>
  );
}

function Usage({ resources: r }: { resources: NonNullable<ModuleInfo['resources']> }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const whole = new Intl.NumberFormat(lang, { maximumFractionDigits: 0 });
  const cores = new Intl.NumberFormat(lang, { maximumFractionDigits: 2 }).format(r.cpuLimit);

  const usedMB = r.memoryUsedBytes === null ? null : r.memoryUsedBytes / MIB;
  const memoryText =
    usedMB === null
      ? t('modules.memoryUnknown', { limit: whole.format(r.memoryLimitMB) })
      : t('modules.memory', { used: whole.format(usedMB), limit: whole.format(r.memoryLimitMB) });
  const share = usedMB !== null && r.memoryLimitMB > 0 ? Math.min(100, (usedMB / r.memoryLimitMB) * 100) : null;

  // Docker counts per core; shown as a share of what the module may use.
  const cpuShare = r.cpuPercent !== null && r.cpuLimit > 0 ? r.cpuPercent / r.cpuLimit / 100 : null;
  const cpuText =
    cpuShare === null
      ? t('modules.cpuUnknown', { count: r.cpuLimit, cores })
      : t('modules.cpu', {
          count: r.cpuLimit,
          cores,
          percent: new Intl.NumberFormat(lang, { style: 'percent', maximumFractionDigits: 0 }).format(cpuShare),
        });

  return (
    <dl className="flex flex-col gap-2">
      <div className="flex flex-col gap-1">
        <dt className="text-label-large text-on-surface-variant">{t('modules.memoryLabel')}</dt>
        <dd className="flex flex-col gap-1">
          <span className="text-body-medium" data-memory="">
            {memoryText}
          </span>
          <div
            role="progressbar"
            aria-label={t('modules.memoryLabel')}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={share === null ? undefined : Math.round(share)}
            aria-valuetext={memoryText}
            className="h-1 w-full overflow-hidden rounded-full bg-surface-container-highest"
          >
            {share !== null && (
              <div
                className={cn('h-full rounded-full', share >= 90 ? 'bg-error' : 'bg-primary')}
                style={{ width: `${share}%` }}
              />
            )}
          </div>
        </dd>
      </div>
      <div className="flex flex-col gap-1">
        <dt className="text-label-large text-on-surface-variant">{t('modules.cpuLabel')}</dt>
        <dd className="text-body-medium" data-cpu="">
          {cpuText}
        </dd>
      </div>
    </dl>
  );
}
