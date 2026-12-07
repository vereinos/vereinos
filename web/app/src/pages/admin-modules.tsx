import { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router';
import { CircleArrowUp, DatabaseBackup, Info, Play, RefreshCw, Square, Trash2, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ActionMenu, type MenuAction } from '@/components/action-menu';
import { useDesktopOnly } from '@/components/desktop-only';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { lockOf, ModuleCard, type HintProps } from '@/components/module-card';
import { availableModules, ModuleCatalog, type CatalogView } from '@/components/module-catalog';
import { BackToModules, ModuleCare, ModuleDetail, STARTABLE } from '@/components/module-detail';
import { ModuleActionDialog, RemoveModuleDialog, useManageErrorText, type ModuleQuestion } from '@/components/module-dialogs';
import { JobBar, JobOutcome } from '@/components/module-job-bar';
import { ModuleUpdateDialog } from '@/components/module-update-dialog';
import { ModuleUpdates, type UpdateOffer } from '@/components/module-updates';
import { RoleHintsDialog, RoleHintsOutcome, type RoleHintsResult } from '@/components/module-role-hints';
import { PageHeading } from '@/components/page-heading';
import { useReauth } from '@/components/reauth-dialog';
import { Tabs } from '@/components/tabs';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { BACKUP_PATH } from '@/lib/backup';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import {
  applyRoleHints,
  backupModule,
  dismissedUpdate,
  dismissUpdate,
  getCatalog,
  getJobs,
  getModules,
  installModule,
  needsAddressConsent,
  JOB_POLL_MS,
  moduleDetailPath,
  moduleName,
  MODULE_TABS,
  MODULES_PATH,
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
  type ModuleTab,
  type RoleHintChoice,
} from '@/lib/modules';
import { useApiError } from '@/lib/use-api-error';

type Load =
  | { state: 'loading' }
  | { state: 'error' }
  // failed: the last refresh did not work; the list is the one before.
  | { state: 'ready'; data: ModuleOverview; at: Date; failed: boolean };

/** A job this page follows, with the name to show for its module. */
type Tracked = { job: ModuleJob; name: Record<string, string> };

/** Suggested roles to take over once the job of jobId has succeeded. */
type PendingRoles = { jobId: string; module: string; name: Record<string, string>; choices: RoleHintChoice[] };

/** A question before a module action, with the module it is about. */
type Asking = { kind: 'stop' | 'backup'; module: ModuleInfo };

/** The error of the last action of a module, on its card or page. Cleared by the next action. */
type ActionError = { target: string; text: string };

/** The tab of ?tab=; an unknown or missing value is the first one. Changing it adds to the history. */
export function useModuleTab(): [ModuleTab, (tab: ModuleTab) => void] {
  const [params, setParams] = useSearchParams();
  const raw = params.get('tab');
  const tab = (MODULE_TABS as readonly string[]).includes(raw ?? '') ? (raw as ModuleTab) : MODULE_TABS[0];
  const select = useCallback((next: ModuleTab) => setParams({ tab: next }), [setParams]);
  return [tab, select];
}

/**
 * Verwaltung → Module, in three tabs: the installed modules as compact
 * cards, the catalog to add from and the updates on offer; a calm bar
 * above them while a job runs. MODULES_PATH/:id shows one module with
 * what it may do, its roles, its care and its technical details. The
 * state comes from the module management through the core and is loaded
 * on opening and on "Refresh". With core.modules.manage the page also
 * adds, sets up, starts, stops, backs up, updates and removes modules;
 * while such a job runs it asks for its state every two seconds and
 * loads the list again when it is done.
 */
export function AdminModulesPage() {
  const { t, i18n } = useTranslation();
  const { id: detailId } = useParams();
  const navigate = useNavigate();
  const [tab, selectTab] = useModuleTab();
  const onError = useApiError();
  const grants = useGrants();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog: reauthDialog } = useReauth(totp);
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [busy, setBusy] = useState(true);
  const [attempt, setAttempt] = useState(0);
  const [forbidden, setForbidden] = useState(false);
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
  const acting = useRef(false);
  const errorText = useManageErrorText();
  const progressRef = useRef<HTMLElement>(null);
  // Set when this page started the job: the focus moves to its progress.
  const focusProgress = useRef(false);
  // The manifests the core installs with; null until known.
  const [catalog, setCatalog] = useState<CatalogModule[] | null>(null);
  const [catalogFailed, setCatalogFailed] = useState(false);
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

  // Shows err with the module of target; nothing when the confirmation was cancelled.
  const fail = useCallback(
    (target: string, err: unknown) => {
      const text = errorText(err);
      setActionError(text ? { target, text } : null);
      return text !== '';
    },
    [errorText],
  );

  const mayManage = grantsHave(grants, RIGHT_MODULES_MANAGE);
  const supervisorOK = load.state === 'ready' && load.data.supervisor === 'ok';
  const canManage = mayManage && supervisorOK;
  // On a phone everything stays readable; changing waits for a computer.
  const desktop = useDesktopOnly('modules');
  const canAct = canManage && !desktop.blocked;
  const phone = canManage && desktop.blocked;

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

  // The catalog feeds the tabs "Add" and "Updates", "Set up" on the cards
  // and the name of a module whose install runs after a reload.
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
        if (!controller.signal.aborted) setCatalogFailed(true);
      },
    );
    return () => {
      controller.abort();
      // Asked again if the answer did not come (e.g. a second mount).
      if (!settled) catalogAsked.current = false;
    };
  }, [canManage]);

  // Reads the catalog again; on failure the page keeps what it has.
  const reloadCatalog = useCallback(async () => {
    try {
      const mods = await getCatalog();
      setCatalog(mods);
      setCatalogFailed(false);
      return mods;
    } catch {
      return null;
    }
  }, []);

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
          // Gone means the module management restarted; the list tells the rest.
          setRunning((prev) => {
            if (prev && job) setOutcome({ job, name: prev.name });
            return null;
          });
          setAttempt((n) => n + 1);
          // Adding and updating change what the catalog offers.
          if (job?.action === 'update' || job?.action === 'install' || job?.action === 'remove') void reloadCatalog();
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
  }, [runningID, reloadCatalog]);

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
          const mods = await reloadCatalog();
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
    [i18n.language, onError, reloadCatalog, withReauth],
  );

  useEffect(() => {
    if (!rolesDue) return;
    setRolesDue(null);
    void applyRoles(rolesDue);
  }, [rolesDue, applyRoles]);

  // Installing again restarts the module with a new sign-in; the core sets
  // up address and client with the job. It installs the catalog entry the
  // page knows; if the catalog has changed since, it is read again before
  // the card says so, and "Set up" waits until then, so a second click
  // does not send the old entry.
  const setUp = useCallback(
    async (m: ModuleInfo, entry: CatalogModule, addressConsent: boolean) => {
      try {
        const job = await withReauth(() => installModule(entry, addressConsent));
        setOutcome(null);
        setRunning({ job, name: m.name });
      } catch (err) {
        if (err instanceof ApiError && err.code === 'catalog_differs') await reloadCatalog();
        throw err;
      }
    },
    [reloadCatalog, withReauth],
  );

  // A started job: its bar takes the place and, after a dialog, the focus.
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

  // A failed job closes the question; its error shows with the module that
  // asked. A cancelled confirmation keeps the question open.
  const confirmAsked = useCallback(async () => {
    if (!asking) return;
    const target = asking;
    try {
      if (target.kind === 'stop') {
        track(await withReauth(() => stopModule(target.module.id)), target.module.name);
      } else {
        await backUp(target.module);
      }
    } catch (err) {
      if (!fail(target.module.id, err)) return;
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
        if (err instanceof ApiError && err.code === 'catalog_differs') await reloadCatalog();
        throw err;
      }
      rolesWith(job, m.id, m.name, roles);
      setUpdating(null);
      track(job, m.name);
    },
    [reloadCatalog, rolesWith, track, withReauth],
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

  // An action from a menu: one at a time, its error with the module.
  const act = useCallback(
    async (m: ModuleInfo, action: () => Promise<void> | void) => {
      if (acting.current) return;
      acting.current = true;
      setActionError(null);
      try {
        await action();
      } catch (err) {
        fail(m.id, err);
      } finally {
        acting.current = false;
      }
    },
    [fail],
  );

  if (forbidden) return <Forbidden />;

  const lang = i18n.language;
  const time = (d: Date) => new Intl.DateTimeFormat(lang, { timeStyle: 'short' }).format(d);
  const modules =
    load.state === 'ready'
      ? [...load.data.modules].sort((a, b) => moduleName(a, lang).localeCompare(moduleName(b, lang), lang))
      : [];
  const entryOf = (id: string) => catalog?.find((c) => c.id === id);
  // The name of a job's module: as installed, as started, as in the catalog, else its ID.
  const nameOf = (tracked: Tracked) => {
    const id = tracked.job.module;
    const known = modules.find((m) => m.id === id);
    const names = [known?.name, tracked.name, entryOf(id)?.name].find((n) => n && Object.keys(n).length > 0) ?? {};
    return moduleName({ id, name: names }, lang);
  };
  const question: ModuleQuestion | null = asking && { kind: asking.kind, name: moduleName(asking.module, lang) };
  const jobRunning = running !== null;

  const offers: UpdateOffer[] = canManage
    ? modules.flatMap((m) => {
        const entry = entryOf(m.id);
        if (!m.managed || !entry?.updateAvailable) return [];
        return [{ module: m, version: entry.version, putAside: dismissedUpdate(m.id) === entry.version }];
      })
    : [];
  const offerOf = (id: string) => offers.find((o) => o.module.id === id);
  const openUpdate = (m: ModuleInfo) => {
    setActionError(null);
    setUpdating(m);
  };

  const catalogView: CatalogView = !mayManage
    ? { state: 'none', reason: 'right' }
    : load.state === 'ready' && !supervisorOK
      ? { state: 'none', reason: 'supervisor' }
      : catalog
        ? { state: 'ready', modules: catalog }
        : catalogFailed
          ? { state: 'error' }
          : { state: 'loading' };

  // What card and page of module m say and offer beside the menu.
  const hintFor = (m: ModuleInfo): HintProps => {
    const entry = entryOf(m.id);
    const offer = offerOf(m.id);
    return {
      offer: offer && !offer.putAside ? offer.version : null,
      onUpdate: canAct && m.managed ? () => openUpdate(m) : undefined,
      updateLock: lockOf(m, jobRunning),
      noSurface: entry?.ingress === false,
      onSetUp:
        canAct && m.managed && !jobRunning && entry?.ingress === true
          ? (addressConsent) => setUp(m, entry, addressConsent)
          : undefined,
      askAddress: entry !== undefined && needsAddressConsent(entry),
      phoneNote: phone && m.managed ? t('modules.phone.change') : undefined,
    };
  };
  // Who publishes m: null when the catalog has no entry, undefined without the catalog.
  const publisherOf = (m: ModuleInfo) => {
    const entry = entryOf(m.id);
    return entry ? entry.publisher : catalog && m.managed ? null : undefined;
  };
  const askBackUp = (m: ModuleInfo) =>
    entryOf(m.id)?.database === 'sqlite' ? () => setAsking({ kind: 'backup', module: m }) : () => backUp(m);

  const menuFor = (m: ModuleInfo): MenuAction[] => {
    const items: MenuAction[] = [
      { label: t('modules.menuItems.details'), data: 'details', icon: <Info aria-hidden="true" className="size-5 shrink-0" />, onSelect: () => void navigate(moduleDetailPath(m.id)) },
    ];
    if (!canAct || !m.managed) return items;
    const lock = lockOf(m, jobRunning);
    const why = lock ? t(`modules.locked.${lock}`) : undefined;
    const jobWhy = jobRunning ? t('modules.locked.job') : undefined;
    const icon = 'size-5 shrink-0';
    // Without the catalog "Back up" stays; the core says if it cannot.
    if (entryOf(m.id)?.database !== '') {
      items.push({ label: t('modules.actions.backup'), data: 'backup', icon: <DatabaseBackup aria-hidden="true" className={icon} />, blocked: why, onSelect: () => void act(m, askBackUp(m)) });
    }
    if (STARTABLE.includes(m.state)) {
      items.push({ label: t('modules.actions.start'), data: 'start', icon: <Play aria-hidden="true" className={icon} />, blocked: why, onSelect: () => void act(m, () => start(m)) });
    } else {
      items.push({ label: t('modules.actions.stop'), data: 'stop', icon: <Square aria-hidden="true" className={icon} />, blocked: jobWhy, onSelect: () => void act(m, () => setAsking({ kind: 'stop', module: m })) });
    }
    const offer = offerOf(m.id);
    if (offer) {
      items.push({ label: t('modules.update.action', { version: offer.version }), data: 'update', icon: <CircleArrowUp aria-hidden="true" className={icon} />, blocked: why, onSelect: () => openUpdate(m) });
    }
    items.push({ label: t('modules.remove.action'), data: 'remove', icon: <Trash2 aria-hidden="true" className={icon} />, blocked: jobWhy, onSelect: () => void act(m, () => setRemoving(m)) });
    return items;
  };
  const jobOn = (m: ModuleInfo) => (running && (running.job.all || running.job.module === m.id) ? running.job : null);

  const status = (
    <>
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
    </>
  );

  const jobArea = load.state === 'ready' && (
    <>
      {load.failed && (
        <p role="alert" className="text-body-large" data-refresh-failed="">
          {t('modules.refreshError')}
        </p>
      )}
      <SupervisorBanner state={load.data.supervisor} />
      {canManage && desktop.line}
      {running && <JobBar ref={progressRef} job={running.job} name={nameOf(running)} />}
      {/* Always there while the list is, so the end of a job is announced where its bar was. */}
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
    </>
  );

  const refreshButton = load.state === 'ready' && (
    <>
      <Button
        variant="ghost"
        size="icon"
        onClick={refresh}
        aria-disabled={busy || undefined}
        aria-label={busy ? t('modules.refreshing') : t('modules.refreshAt', { time: time(load.at) })}
        title={busy ? t('modules.refreshing') : t('modules.refreshAt', { time: time(load.at) })}
        data-refresh=""
      >
        <RefreshCw aria-hidden="true" className={cn(busy && 'motion-safe:animate-spin')} />
      </Button>
      <p role="status" className="sr-only">
        {busy ? t('modules.refreshing') : t('modules.updated', { time: time(load.at) })}
      </p>
    </>
  );

  let body;
  if (detailId !== undefined) {
    const m = modules.find((x) => x.id === detailId);
    body = (
      <>
        <BackToModules />
        {load.state !== 'ready' && <PageHeading>{t('modules.title')}</PageHeading>}
        {status}
        {load.state === 'ready' && !m && (
          <section className="flex flex-col items-start gap-3" data-not-found="">
            <PageHeading>{t('modules.detail.notFound')}</PageHeading>
            <p className="text-body-large">{t('modules.detail.notFoundText')}</p>
            <Link to={MODULES_PATH} className="inline-flex min-h-12 items-center text-primary underline">
              {t('modules.detail.toList')}
            </Link>
          </section>
        )}
        {load.state === 'ready' && m && (
          <>
            {jobArea}
            <ModuleDetail
              module={m}
              entry={entryOf(m.id)}
              publisher={publisherOf(m)}
              job={jobOn(m)}
              heading={(name, id) => <PageHeading id={id}>{name}</PageHeading>}
              aside={refreshButton}
              care={
                canAct && m.managed ? (
                  <ModuleCare
                    module={m}
                    jobRunning={jobRunning}
                    canBackUp={entryOf(m.id)?.database !== ''}
                    error={actionError?.target === m.id ? actionError.text : ''}
                    onClick={() => setActionError(null)}
                    onFail={(err) => fail(m.id, err)}
                    onStart={() => start(m)}
                    onStop={() => setAsking({ kind: 'stop', module: m })}
                    onBackUp={askBackUp(m)}
                    onRemove={() => setRemoving(m)}
                  />
                ) : phone && m.managed ? (
                  <p className="text-body-medium text-on-surface-variant" data-phone-note="">
                    {t('modules.phone.change')}
                  </p>
                ) : null
              }
              {...hintFor(m)}
            />
          </>
        )}
      </>
    );
  } else {
    const addCount = catalogView.state === 'ready' ? availableModules(catalogView.modules, lang).length : null;
    const due = offers.filter((o) => !o.putAside).length;
    body = (
      <>
        <header className="flex items-start justify-between gap-2">
          <div className="flex min-w-0 flex-col gap-2">
            <PageHeading>{t('modules.title')}</PageHeading>
            <p className="text-body-large text-on-surface-variant">{t('modules.intro')}</p>
          </div>
          <div className="flex shrink-0 items-center">
            {refreshButton}
            {mayManage && (
              <ActionMenu
                label={t('modules.pageMenu')}
                data="page"
                actions={[
                  {
                    label: t('modules.backupAllLink'),
                    data: 'backup-all',
                    icon: <DatabaseBackup aria-hidden="true" className="size-5 shrink-0" />,
                    onSelect: () => void navigate(BACKUP_PATH),
                  },
                ]}
              />
            )}
          </div>
        </header>
        {status}
        {load.state === 'ready' && (
          <>
            {jobArea}
            <Tabs
              label={t('modules.tabs.label')}
              selected={tab}
              onSelect={selectTab}
              tabs={[
                { key: 'installed', label: t('modules.tabs.installed', { n: modules.length }) },
                { key: 'add', label: addCount === null ? t('modules.tabs.addPlain') : t('modules.tabs.add', { n: addCount }) },
                due > 0
                  ? { key: 'updates', label: t('modules.tabs.updatesDot', { n: due }), ariaLabel: t('modules.tabs.updatesCount', { n: due }) }
                  : { key: 'updates', label: t('modules.tabs.updates') },
              ]}
            >
              {tab === 'installed' &&
                (modules.length === 0 ? (
                  <div className="flex flex-col items-start gap-2 rounded-large bg-surface-container-low p-4" data-empty="">
                    <p className="text-body-large">{t('modules.empty')}</p>
                    {mayManage && (
                      <Button variant="outline" className={wrapButtonClass} onClick={() => selectTab('add')} data-to-add="">
                        {t('modules.toAdd')}
                      </Button>
                    )}
                    <HelpLink href={helpHref('supervisor', 'pruefen')}>{t('modules.emptyHelp')}</HelpLink>
                  </div>
                ) : (
                  <>
                    <ul className="grid grid-cols-1 items-start gap-3 medium:grid-cols-2">
                      {modules.map((m) => (
                        <li key={m.id} className="flex flex-col">
                          <ModuleCard
                            module={m}
                            publisher={publisherOf(m)}
                            job={jobOn(m)}
                            menu={menuFor(m)}
                            error={actionError?.target === m.id ? actionError.text : ''}
                            {...hintFor(m)}
                          />
                        </li>
                      ))}
                    </ul>
                    <HelpLink href={helpHref('module', 'zustaende')}>{t('modules.statesHelp')}</HelpLink>
                  </>
                ))}
              {tab === 'add' && (
                <ModuleCatalog
                  catalog={catalogView}
                  canAct={canAct}
                  phone={phone}
                  jobRunning={jobRunning}
                  onInstall={install}
                  onReload={reloadCatalog}
                />
              )}
              {tab === 'updates' &&
                (catalogView.state === 'ready' ? (
                  <ModuleUpdates offers={offers} canAct={canAct} phone={phone} jobRunning={jobRunning} onOpen={openUpdate} />
                ) : (
                  <ModuleCatalog catalog={catalogView} canAct={false} phone={false} jobRunning={false} onInstall={install} onReload={reloadCatalog} />
                ))}
            </Tabs>
          </>
        )}
      </>
    );
  }

  return (
    <div className="flex flex-col gap-6" data-catalog-state={catalogView.state}>
      {body}
      <RemoveModuleDialog
        module={removing}
        permissions={removing ? (entryOf(removing.id)?.previous?.permissions ?? entryOf(removing.id)?.permissions ?? []) : []}
        onClose={() => setRemoving(null)}
        onRemove={remove}
      />
      <ModuleActionDialog question={question} onClose={() => setAsking(null)} onConfirm={confirmAsked} />
      <ModuleUpdateDialog
        module={updating}
        backupKey={load.state === 'ready' ? load.data.backupKey : undefined}
        entry={updating ? entryOf(updating.id) : undefined}
        onLater={() => setUpdating(null)}
        onNotNow={() => {
          const entry = updating && entryOf(updating.id);
          if (entry) dismissUpdate(entry.id, entry.version);
          putAsideID.current = updating?.id ?? null;
          setDismissals((n) => n + 1);
          setUpdating(null);
        }}
        onUpdate={(entry, roles, addressConsent) => (updating ? update(updating, entry, roles, addressConsent) : Promise.resolve())}
        // The button that opened the dialog may have moved: on the updates tab into "Put aside", on a card into its menu.
        returnFocus={() => {
          const id = putAsideID.current;
          putAsideID.current = null;
          if (!id) return;
          const target =
            document.querySelector<HTMLElement>('[data-put-aside] > summary') ??
            document.querySelector<HTMLElement>(`article[data-module="${CSS.escape(id)}"] [data-menu]`);
          target?.focus();
        }}
      />
      <RoleHintsDialog
        open={rolesReview !== null && !desktop.blocked}
        name={rolesReview ? moduleName({ id: rolesReview.module, name: rolesReview.name }, lang) : ''}
        hints={(rolesReview && entryOf(rolesReview.module)?.roleHints) || []}
        onApply={(choices) => (rolesReview ? applyRoles({ ...rolesReview, choices }) : Promise.resolve())}
        onClose={() => setRolesReview(null)}
      />
      {reauthDialog}
    </div>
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
