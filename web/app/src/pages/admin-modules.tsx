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
import { Hint } from '@/components/hint';
import { lockOf, ModuleCard, type HintProps } from '@/components/module-card';
import { availableModules, ModuleCatalog, type CatalogView } from '@/components/module-catalog';
import { BackToModules, ModuleCare, ModuleDetail, STARTABLE } from '@/components/module-detail';
import { ModuleActionDialog, RemoveModuleDialog, useManageErrorText, type ModuleQuestion } from '@/components/module-dialogs';
import { JobBar, JobOutcome, type RollbackOutcome } from '@/components/module-job-bar';
import { hasPrevious, ModulePrevious, RollbackDialog } from '@/components/module-rollback';
import { ModuleInstallFinish, NextStepsDialog, NextStepsList, type RolesTaken } from '@/components/module-install-finish';
import { ModuleInstallWizard } from '@/components/module-install-wizard';
import { activeOrigin, ModuleOriginFilter, originsOf } from '@/components/module-origin-filter';
import { ModuleUpdateDialog } from '@/components/module-update-dialog';
import { ModuleUpdates, type UpdateOffer } from '@/components/module-updates';
import { RoleHintsDialog, RoleHintsOutcome } from '@/components/module-role-hints';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { CapabilityGraceHint, ModuleCapabilities, useCapabilityConsent } from '@/components/module-capabilities';
import { ImportConsents } from '@/components/list-import/consent';
import { ModulePublishers } from '@/components/module-publishers';
import { useCatalogRefresh } from '@/components/use-catalog-refresh';
import { Tabs } from '@/components/tabs';
import { wrapButtonClass } from '@/components/wrap-button';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { BACKUP_PATH } from '@/lib/backup';
import { RIGHT_SYSTEM_READ } from '@/lib/domain';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import {
  clearNextSteps,
  clearPendingInstall,
  nextSteps,
  nextStepsModules,
  onlyOpenLeft,
  readNextSteps,
  readPendingInstall,
  stepsDone,
  updateNextSteps,
  writeNextSteps,
  writePendingInstall,
  type PendingInstall,
} from '@/lib/module-next-steps';
import {
  applyRoleHints,
  backupModule,
  dismissedUpdate,
  dismissUpdate,
  getCatalog,
  getJobs,
  getModules,
  hintName,
  installModule,
  isPublisher,
  needsAddressConsent,
  JOB_POLL_MS,
  moduleDetailPath,
  moduleName,
  capabilitiesToAsk,
  deleteCapability,
  PUBLISHER_VEREINOS,
  setCapability,
  MODULE_TABS,
  MODULES_PATH,
  openRoleHints,
  removeModule,
  rollbackModule,
  roleHintChoices,
  roleHintLanguage,
  RIGHT_MODULES_MANAGE,
  startModule,
  stopModule,
  tooNewUpdates,
  updateModule,
  type CatalogModule,
  type TooNewModule,
  type ModuleInfo,
  type ModuleJob,
  type ModuleOverview,
  type ModuleRollback,
  type ModuleTab,
  type RoleHintChoice,
} from '@/lib/modules';
import { principalsOf, RIGHT_ROLES_READ, roleGroups } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';

type Load =
  | { state: 'loading' }
  | { state: 'error' }
  // failed: the last refresh did not work; the list is the one before.
  | { state: 'ready'; data: ModuleOverview; at: Date; failed: boolean };

/**
 * A job this page follows, with the name to show for its module; added:
 * it adds a module that was not there (not "Set up"), so its success
 * ends with the finish and its next steps. rollback: what the page
 * showed of a way back it started, for the text of its success.
 */
type Tracked = { job: ModuleJob; name: Record<string, string>; added?: boolean; rollback?: RollbackOutcome };

/** The assistant for adding module id; jobId once it started its job. round counts "Try again". */
type Wizard = { id: string; jobId: string | null; round: number };

/** Whether an outcome is the success of adding a module, which the finish shows. */
const addedOK = (o: Tracked | null): boolean => !!o?.added && o.job.action === 'install' && o.job.state === 'succeeded';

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
 * The origin of ?from=, a publisher's short name or null. Whether a tab
 * offers it is for the page to check. Choosing one keeps the tab and adds
 * to the history like a tab; null removes from.
 */
export function useModuleOrigin(): [string | null, (from: string | null) => void] {
  const [params, setParams] = useSearchParams();
  const raw = params.get('from');
  const from = isPublisher(raw) ? raw : null;
  const [tab] = useModuleTab();
  const select = useCallback((next: string | null) => setParams(next === null ? { tab } : { tab, from: next }), [setParams, tab]);
  return [from, select];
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
  const [asked, selectTab] = useModuleTab();
  const [askedOrigin, selectOrigin] = useModuleOrigin();
  const onError = useApiError();
  const grants = useGrants();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  // An install remembered across a reload belongs to the account that started it.
  const accountRef = useRef<string | undefined>(undefined);
  accountRef.current = auth.state === 'ready' ? auth.status.account?.id : undefined;
  const { withReauth, dialog: reauthDialog } = useReauth(totp);
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [busy, setBusy] = useState(true);
  const [attempt, setAttempt] = useState(0);
  const [forbidden, setForbidden] = useState(false);
  const [removing, setRemoving] = useState<ModuleInfo | null>(null);
  const [rollingBack, setRollingBack] = useState<{ module: ModuleInfo; rollback: ModuleRollback } | null>(null);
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
  const [tooNew, setTooNew] = useState<TooNewModule[]>([]);
  // The page of a module added now waits for its certificate (tls "acme").
  const [addressWait, setAddressWait] = useState(false);
  const looked = useRef(false);
  const catalogAsked = useRef(false);
  // The roles chosen with the running install or update.
  const rolesAfter = useRef<PendingRoles | null>(null);
  // Its job succeeded: the roles are taken over now.
  const [rolesDue, setRolesDue] = useState<PendingRoles | null>(null);
  const [rolesTaken, setRolesTaken] = useState<{ module: string; result: RolesTaken } | null>(null);
  // Roles chosen before a reload (sessionStorage), due once the catalog names them.
  const [restoredDue, setRestoredDue] = useState<PendingInstall | null>(null);
  const [wizard, setWizard] = useState<Wizard | null>(null);
  // The module just added: on top of "Installed" and highlighted until the page is loaded again.
  const [fresh, setFresh] = useState<string | null>(null);
  // The module whose next steps are open again from its card.
  const [stepsOpen, setStepsOpen] = useState<string | null>(null);
  // Bumped whenever the next steps kept in this browser change.
  const [, setStepsVersion] = useState(0);
  const bumpSteps = useCallback(() => setStepsVersion((n) => n + 1), []);
  // Who holds the roles taken over with a module: only whether anyone does.
  const [holders, setHolders] = useState<Record<string, boolean>>({});
  const modulesRef = useRef<ModuleInfo[]>([]);
  const focusCard = useRef<string | null>(null);

  // Module id has just been added: its next steps are kept ("Later" until
  // the person says otherwise) and its card comes first.
  const addedNow = useCallback(
    (id: string) => {
      writeNextSteps(id, { state: 'later', roles: [], opened: false });
      setFresh(id);
      bumpSteps();
    },
    [bumpSteps],
  );
  // The roles changed meanwhile: the suggestions of this module once more.
  const [rolesReview, setRolesReview] = useState<{ module: string; name: Record<string, string> } | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    setBusy(true);
    getModules(controller.signal).then(
      (data) => {
        if (controller.signal.aborted) return;
        modulesRef.current = data.modules;
        // Next steps of a module that is gone go with it.
        if (data.supervisor === 'ok') {
          for (const id of nextStepsModules()) if (!data.modules.some((m) => m.id === id)) clearNextSteps(id);
        }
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
  // The publishers are for those who manage modules only.
  const tab: ModuleTab = asked === 'publishers' && !mayManage ? 'installed' : asked;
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
        if (controller.signal.aborted) return;
        const newest = jobs[0];
        // An install this browser started before a reload: its roles are still due.
        const pending = readPendingInstall(accountRef.current);
        if (newest?.state === 'running') {
          const added =
            pending?.jobId === newest.id || (newest.action === 'install' && !modulesRef.current.some((m) => m.id === newest.module));
          setRunning((prev) => prev ?? { job: newest, name: {}, added });
        }
        if (pending && !(newest?.state === 'running' && newest.id === pending.jobId)) {
          // It ended while the page was closed.
          clearPendingInstall();
          const ended = jobs.find((j) => j.id === pending.jobId);
          if (ended && ended.state !== 'running') {
            setOutcome({ job: ended, name: {}, added: true });
            if (ended.state === 'succeeded') {
              addedNow(ended.module);
              if (pending.choices.length > 0) setRestoredDue(pending);
            }
          }
        }
      },
      () => undefined,
    );
    return () => controller.abort();
  }, [canManage, addedNow]);

  // The catalog feeds the tabs "Add" and "Updates", "Set up" on the cards
  // and the name of a module whose install runs after a reload.
  useEffect(() => {
    if (!canManage || catalogAsked.current) return;
    catalogAsked.current = true;
    let settled = false;
    const controller = new AbortController();
    getCatalog(controller.signal).then(
      (c) => {
        settled = true;
        if (!controller.signal.aborted) {
          setCatalog(c.modules);
          setTooNew(c.tooNew);
          setAddressWait(c.addressWait);
        }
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
      const c = await getCatalog();
      setCatalog(c.modules);
      setTooNew(c.tooNew);
      setAddressWait(c.addressWait);
      setCatalogFailed(false);
      return c.modules;
    } catch {
      return null;
    }
  }, []);

  // Opening the page fetches the catalogs that are due; what came shows in
  // the tabs, and the tab "Publishers" reads its list again (publishersRound).
  // Fetches that ended "pending" are followed here, so a change of tab
  // does not end the waiting.
  const [publishersRound, setPublishersRound] = useState(0);
  const onCatalogChanged = useCallback(() => {
    void reloadCatalog();
    setPublishersRound((n) => n + 1);
  }, [reloadCatalog]);
  const pendingFetches = useCatalogRefresh(canManage, onCatalogChanged);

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
          const pending = readPendingInstall(accountRef.current);
          if (pending?.jobId === runningID) clearPendingInstall();
          if (due && due.jobId === runningID) {
            rolesAfter.current = null;
            if (job?.state === 'succeeded') {
              setRolesTaken({ module: due.module, result: { kind: 'pending' } });
              setRolesDue(due);
            }
          } else if (pending?.jobId === runningID && job?.state === 'succeeded' && pending.choices.length > 0) {
            setRolesTaken({ module: pending.module, result: { kind: 'pending' } });
            setRestoredDue(pending);
          }
          // Gone means the module management restarted; the list tells the rest.
          setRunning((prev) => {
            if (prev && job) {
              setOutcome({ ...prev, job });
              if (prev.added && job.action === 'install' && job.state === 'succeeded') addedNow(job.module);
            }
            return null;
          });
          setAttempt((n) => n + 1);
          // Adding and updating change what the catalog offers.
          if (job?.action === 'update' || job?.action === 'rollback' || job?.action === 'install' || job?.action === 'remove') void reloadCatalog();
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
  }, [runningID, reloadCatalog, addedNow]);

  // Remembers the roles chosen with job, to take them over once it succeeded.
  const rolesWith = useCallback((job: ModuleJob, module: string, name: Record<string, string>, choices: RoleHintChoice[]) => {
    setRolesTaken(null);
    rolesAfter.current = choices.length > 0 ? { jobId: job.id, module, name, choices } : null;
  }, []);

  // Asks for each capability of entry not allowed yet; a cancelled question starts nothing.
  const [askCapabilities, capabilityDialog] = useCapabilityConsent();
  const capabilitiesFor = useCallback(
    async (entry: CatalogModule) => {
      const allowed = await askCapabilities(moduleName(entry, i18n.language), entry.publisher, entry.publisher === PUBLISHER_VEREINOS ? 'project' : 'publisher', capabilitiesToAsk(entry));
      if (allowed === null) throw new ReauthCancelled();
      return allowed;
    },
    [askCapabilities, i18n.language],
  );

  const install = useCallback(
    async (m: CatalogModule, roles: RoleHintChoice[], addressConsent: boolean) => {
      const capabilities = await capabilitiesFor(m);
      const job = await withReauth(() => installModule(m, addressConsent, capabilities));
      rolesWith(job, m.id, m.name, roles);
      // Only IDs and the rights an extended role had: after a reload the roles are taken from the catalog again.
      if (accountRef.current) {
        writePendingInstall({
          account: accountRef.current,
          jobId: job.id,
          module: m.id,
          choices: roles.map((r) => r.role),
          fromRights: Object.fromEntries(roles.flatMap((r) => (r.from_rights ? [[r.role, r.from_rights]] : []))),
        });
      }
      setOutcome(null);
      setRunning({ job, name: m.name, added: true });
      setWizard((w) => (w && w.id === m.id ? { ...w, jobId: job.id } : w));
    },
    [capabilitiesFor, rolesWith, withReauth],
  );

  // Takes the chosen roles over. The module stays installed whatever
  // happens; a role that changed meanwhile shows the suggestions anew.
  const applyRoles = useCallback(
    async (due: Omit<PendingRoles, 'jobId'>) => {
      setRolesTaken({ module: due.module, result: { kind: 'pending' } });
      try {
        await withReauth(() => applyRoleHints(due.module, roleHintLanguage(i18n.language), due.choices));
        setRolesReview(null);
        const extended = due.choices.filter((c) => c.from_name !== undefined).length;
        setRolesTaken({ module: due.module, result: { kind: 'applied', created: due.choices.length - extended, extended } });
        // Only an added module has next steps; an update leaves them alone.
        updateNextSteps(due.module, { roles: due.choices.map((c) => c.role) });
        bumpSteps();
      } catch (err) {
        if (err instanceof ApiError && err.code === 'changed') {
          const mods = await reloadCatalog();
          const entry = mods?.find((c) => c.id === due.module);
          if (entry && openRoleHints(entry.roleHints).length > 0) {
            setRolesTaken(null);
            setRolesReview({ module: due.module, name: due.name });
            return;
          }
        }
        if (onError(err) === 'unauthenticated') {
          setRolesTaken(null);
          return;
        }
        setRolesReview(null);
        setRolesTaken({ module: due.module, result: { kind: 'failed' } });
      }
    },
    [bumpSteps, i18n.language, onError, reloadCatalog, withReauth],
  );

  useEffect(() => {
    if (!rolesDue) return;
    setRolesDue(null);
    void applyRoles(rolesDue);
  }, [rolesDue, applyRoles]);

  // The roles chosen before a reload, as the catalog describes them now.
  useEffect(() => {
    if (!restoredDue || !catalog) return;
    setRestoredDue(null);
    const entry = catalog.find((c) => c.id === restoredDue.module);
    // An extended role compares with the rights it had when chosen, so a change since then still shows.
    const choices = (entry ? roleHintChoices(entry.roleHints, restoredDue.choices) : []).map((c) => {
      const from = restoredDue.fromRights[c.role];
      return c.from_rights && from ? { ...c, from_rights: from } : c;
    });
    if (!entry || choices.length === 0) {
      setRolesTaken(null);
      return;
    }
    setRolesDue({ jobId: restoredDue.jobId, module: entry.id, name: entry.name, choices });
  }, [restoredDue, catalog]);

  // Installing again restarts the module with a new sign-in; the core sets
  // up address and client with the job. It installs the catalog entry the
  // page knows; if the catalog has changed since, it is read again before
  // the card says so, and "Set up" waits until then, so a second click
  // does not send the old entry.
  const setUp = useCallback(
    async (m: ModuleInfo, entry: CatalogModule, addressConsent: boolean) => {
      try {
        const capabilities = await capabilitiesFor(entry);
        const job = await withReauth(() => installModule(entry, addressConsent, capabilities));
        setOutcome(null);
        setRunning({ job, name: m.name });
      } catch (err) {
        if (err instanceof ApiError && err.code === 'catalog_differs') await reloadCatalog();
        throw err;
      }
    },
    [capabilitiesFor, reloadCatalog, withReauth],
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
        const capabilities = await capabilitiesFor(entry);
        job = await withReauth(() => updateModule(entry, entry.consent, addressConsent, capabilities));
      } catch (err) {
        if (err instanceof ApiError && err.code === 'catalog_differs') await reloadCatalog();
        throw err;
      }
      rolesWith(job, m.id, m.name, roles);
      setUpdating(null);
      track(job, m.name);
    },
    [capabilitiesFor, reloadCatalog, rolesWith, track, withReauth],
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

  // A way back the core no longer has as shown: the list is read again, the error stays in the dialog.
  const rollBack = useCallback(async () => {
    if (!rollingBack) return;
    const { module: m, rollback } = rollingBack;
    let job: ModuleJob;
    try {
      job = await withReauth(() => rollbackModule(m.id, rollback.version));
    } catch (err) {
      if (err instanceof ApiError && ['no_rollback', 'rollback_differs', 'not_installed'].includes(err.code)) setAttempt((n) => n + 1);
      throw err;
    }
    focusProgress.current = true;
    setOutcome(null);
    setRunning({ job, name: m.name, rollback: { version: rollback.version, withData: rollback.withData } });
    setRollingBack(null);
  }, [rollingBack, withReauth]);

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

  const canReadRoles = grantsHave(grants, RIGHT_ROLES_READ);
  const listed = load.state === 'ready' ? load.data.modules : [];
  // The roles taken over with modules whose next steps this browser keeps.
  const watched = [
    ...new Set(
      nextStepsModules()
        .filter((id) => listed.some((m) => m.id === id))
        .flatMap((id) => readNextSteps(id)?.roles ?? []),
    ),
  ]
    .sort()
    .join(',');
  const loadedAt = load.state === 'ready' ? load.at.getTime() : 0;

  // Whether anyone holds them, as a person or through a group; again with
  // each load of the list and when the window gets the focus back.
  useEffect(() => {
    if (!canReadRoles || watched === '') return;
    const controller = new AbortController();
    const roles = watched.split(',');
    const check = () => {
      void Promise.all(
        roles.map((r) =>
          Promise.all([principalsOf(r, controller.signal), roleGroups(r, controller.signal)]).then(
            ([people, groups]) => [r, people.length > 0 || groups.length > 0] as const,
            () => [r, false] as const,
          ),
        ),
      ).then((pairs) => {
        if (!controller.signal.aborted) setHolders((prev) => ({ ...prev, ...Object.fromEntries(pairs) }));
      });
    };
    check();
    window.addEventListener('focus', check);
    return () => {
      controller.abort();
      window.removeEventListener('focus', check);
    };
  }, [canReadRoles, watched, loadedAt]);

  // The module whose finish is on screen (assistant, section, dialog): its steps stay while it is.
  const wizardJob =
    wizard?.jobId != null
      ? running?.job.id === wizard.jobId
        ? running.job
        : outcome?.job.id === wizard.jobId
          ? outcome.job
          : null
      : null;
  const wizardID = wizard !== null && (wizard.jobId === null || wizardJob !== null) ? wizard.id : null;
  const wizardOpen = wizardID !== null;
  const finishShown = wizardID !== null && wizardJob?.state === 'succeeded' ? wizardID : outcome && addedOK(outcome) ? outcome.job.module : stepsOpen;

  // Steps all done: the entry goes, and with it the hint on the card.
  useEffect(() => {
    if (load.state !== 'ready') return;
    let changed = false;
    for (const id of nextStepsModules()) {
      const m = load.data.modules.find((x) => x.id === id);
      const entry = readNextSteps(id);
      if (!m || !entry || id === finishShown) continue;
      // Roles still being taken over would come as a step.
      if ((rolesTaken?.module === id && rolesTaken.result.kind === 'pending') || rolesDue?.module === id || restoredDue?.module === id) continue;
      const steps = nextSteps(m, entry, canReadRoles ? holders : null);
      // A hint put off with "Later" also goes once only "Open" is left: the card shows nothing for it.
      if (steps.every((st) => st.done === true) || (entry.state === 'later' && onlyOpenLeft(steps))) {
        clearNextSteps(id);
        changed = true;
      }
    }
    if (changed) bumpSteps();
  });

  // After the finish the focus goes to the card of the new module.
  useEffect(() => {
    const id = focusCard.current;
    if (!id) return;
    const link = document.querySelector<HTMLElement>(`article[data-module="${CSS.escape(id)}"] [data-detail-link]`);
    if (link || !listed.some((m) => m.id === id)) focusCard.current = null;
    link?.focus();
  });

  if (forbidden) return <Forbidden />;

  const lang = i18n.language;
  const time = (d: Date) => new Intl.DateTimeFormat(lang, { timeStyle: 'short' }).format(d);
  // By name; the module just added first.
  const modules = [...listed].sort(
    (a, b) => Number(b.id === fresh) - Number(a.id === fresh) || moduleName(a, lang).localeCompare(moduleName(b, lang), lang),
  );
  const entryOf = (id: string) => catalog?.find((c) => c.id === id);
  // As for the finish: the page of a module without ingress waits for nothing.
  const addressWaitOf = (id: string) => addressWait && entryOf(id)?.ingress !== false;
  const domainAllowed = grantsHave(grants, RIGHT_SYSTEM_READ);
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
        ? { state: 'ready', modules: catalog, tooNew }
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
  // Who publishes m: null when the catalog has no entry or m was installed
  // by hand (the entry with its ID is then not where it comes from), and
  // when nothing shows that m is the VereinOS module of its entry;
  // undefined without the catalog.
  const publisherOf = (m: ModuleInfo) => {
    if (m.origin === 'manual') return null;
    const entry = entryOf(m.id);
    if (entry?.publisher === PUBLISHER_VEREINOS && m.origin === 'unknown') return null;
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
  // The name of role of module id, as its catalog entry suggests it; else the ID.
  const roleNameOf = (id: string) => (role: string) => {
    const h = entryOf(id)?.roleHints.find((x) => x.role === role);
    return h ? h.roleName || hintName(h.name, h.role, lang) : role;
  };
  const roleHolders = canReadRoles ? holders : null;
  const markOpened = (id: string) => {
    updateNextSteps(id, { opened: true });
    bumpSteps();
  };
  // Closes the finish of module id ("Later", "Not now"): the card on top of "Installed" gets the focus.
  const closeFinish = (id: string, state: 'later' | 'dismissed') => {
    updateNextSteps(id, { state });
    bumpSteps();
    setWizard(null);
    setOutcome((o) => (o?.job.module === id ? null : o));
    setRolesTaken((r) => (r?.module === id && r.result.kind !== 'pending' ? null : r));
    if (detailId === undefined) {
      if (tab !== 'installed') selectTab('installed');
      focusCard.current = id;
    }
  };
  const finishFor = (id: string, name: string, level: 2 | 3) => (
    <ModuleInstallFinish
      id={id}
      addressWait={addressWaitOf(id)}
      domainAllowed={domainAllowed}
      name={name}
      module={modules.find((m) => m.id === id)}
      roles={rolesTaken?.module === id ? rolesTaken.result : null}
      entry={readNextSteps(id) ?? { roles: [], opened: false }}
      holders={roleHolders}
      roleName={roleNameOf(id)}
      onOpened={() => markOpened(id)}
      onLater={() => closeFinish(id, 'later')}
      onNotNow={() => closeFinish(id, 'dismissed')}
      level={level}
    />
  );
  // The list of next steps of m; null without an entry or with all of them done.
  const stepsListOf = (m: ModuleInfo) => {
    const entry = readNextSteps(m.id);
    if (!entry) return null;
    const steps = nextSteps(m, entry, roleHolders);
    if (steps.length === 0 || steps.every((st) => st.done === true)) return null;
    return (
      <NextStepsList
        module={m}
        name={moduleName(m, lang)}
        entry={entry}
        holders={roleHolders}
        roleName={roleNameOf(m.id)}
        onOpened={() => markOpened(m.id)}
      />
    );
  };
  // "Next steps (k of m done)" on the card, after "Later".
  const stepsHintOf = (m: ModuleInfo) => {
    const entry = readNextSteps(m.id);
    if (entry?.state !== 'later') return undefined;
    const steps = nextSteps(m, entry, roleHolders);
    // "Open" alone is what the card's own button does: no list for it.
    if (onlyOpenLeft(steps)) return undefined;
    const { done, total } = stepsDone(steps);
    return total > 0 ? { done, total, onOpen: () => setStepsOpen(m.id) } : undefined;
  };
  const openWizard = (id: string) => {
    setActionError(null);
    setOutcome((o) => (o?.job.module === id ? null : o));
    setWizard((w) => ({ id, jobId: null, round: (w?.round ?? 0) + 1 }));
  };
  // "Try again" after adding failed: the assistant for the same module, while the catalog still offers it.
  const retryOf = (o: Tracked) => {
    const entry = entryOf(o.job.module);
    return o.added && o.job.action === 'install' && o.job.state === 'failed' && canAct && !jobRunning && entry && !entry.installed
      ? () => openWizard(o.job.module)
      : undefined;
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
        {outcome &&
          (addedOK(outcome) ? (
            // In the assistant while that is open.
            !(wizardOpen && wizard?.jobId === outcome.job.id) && (
              <div className="rounded-medium bg-surface-container-high p-4 text-on-surface" data-finish-section="">
                {finishFor(outcome.job.module, nameOf(outcome), 2)}
              </div>
            )
          ) : (
            <JobOutcome
              job={outcome.job}
              name={nameOf(outcome)}
              setup={modules.find((m) => m.id === outcome.job.module)?.setup}
              onDismiss={() => setOutcome(null)}
              onRetry={retryOf(outcome)}
              rollback={outcome.rollback}
            />
          ))}
      </div>
      <div aria-live="polite" aria-atomic="true" className="empty:hidden">
        {rolesTaken && rolesTaken.result.kind !== 'pending' && rolesTaken.module !== finishShown && (
          <RoleHintsOutcome
            result={
              rolesTaken.result.kind === 'applied'
                ? { kind: 'applied', count: rolesTaken.result.created + rolesTaken.result.extended }
                : { kind: 'failed' }
            }
            onDismiss={() => setRolesTaken(null)}
          />
        )}
      </div>
    </>
  );

  const refreshButton = load.state === 'ready' && (
    <>
      <Hint name="modules.refresh" values={{ time: time(load.at) }}>
        <Button
          variant="ghost"
          size="icon"
          onClick={refresh}
          aria-disabled={busy || undefined}
          aria-label={busy ? t('modules.refreshing') : t('modules.refreshButton')}
          data-refresh=""
        >
          <RefreshCw aria-hidden="true" className={cn(busy && 'motion-safe:animate-spin')} />
        </Button>
      </Hint>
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
              stepsList={stepsListOf(m)}
              addressWait={addressWaitOf(m.id)}
              domainAllowed={domainAllowed}
              capabilities={
                m.capabilities.requested.length > 0 || m.offlineHint !== '' ? (
                  <ModuleCapabilities
                    module={m}
                    grace={load.data.capabilityGrace}
                    canAct={canAct && m.managed && m.publisher !== ''}
                    onAllow={async (c) => {
                      try {
                        await withReauth(() => setCapability(m.id, c, m.publisher, m.origin));
                      } catch (err) {
                        // The dialog stays open and shows the text for what is true now.
                        if (err instanceof ApiError && (err.code === 'origin_differs' || err.code === 'publisher_differs')) refresh();
                        throw err;
                      }
                      refresh();
                    }}
                    onSwitchOff={async (c) => {
                      await withReauth(() => deleteCapability(m.id, c));
                      refresh();
                    }}
                  />
                ) : null
              }
              importConsents={
                m.importConsents.length > 0 ? (
                  // Also on a phone, unlike other changes: taking a consent back must not wait.
                  <ImportConsents module={m} canAct={mayManage} phone={phone} run={withReauth} reload={refresh} />
                ) : null
              }
              previous={
                canAct && m.managed && hasPrevious(m) ? (
                  <ModulePrevious
                    module={m}
                    jobRunning={jobRunning}
                    onRollback={(rollback) => {
                      setActionError(null);
                      setRollingBack({ module: m, rollback });
                    }}
                  />
                ) : null
              }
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
    // A module whose origin is not known shows under "All" only.
    const installedOrigins = originsOf(modules.map(publisherOf));
    const installedOrigin = activeOrigin(askedOrigin, installedOrigins);
    const installedShown = installedOrigin === null ? modules : modules.filter((m) => publisherOf(m) === installedOrigin);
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
            <CapabilityGraceHint grace={load.data.capabilityGrace} modules={modules} />
            <Tabs
              label={t('modules.tabs.label')}
              selected={tab}
              onSelect={selectTab}
              tabs={[
                { key: 'installed', label: t('modules.tabs.installed', { n: modules.length }) },
                { key: 'add', label: addCount === null ? t('modules.tabs.addPlain') : t('modules.tabs.add', { n: addCount }) },
                due > 0
                  ? {
                      key: 'updates',
                      label: (
                        // The space keeps the visible text part of the accessible name (axe label-content-name-mismatch).
                        <span>
                          {t('modules.tabs.updates')}{' '}
                          <span
                            aria-hidden="true"
                            className="inline-flex min-h-4 min-w-4 items-center justify-center rounded-full bg-error px-1 align-middle text-label-small text-on-error"
                            data-updates-badge=""
                          >
                            {due}
                          </span>
                        </span>
                      ),
                      ariaLabel: t('modules.tabs.updatesCount', { n: due }),
                    }
                  : { key: 'updates', label: t('modules.tabs.updates') },
                ...(mayManage ? [{ key: 'publishers' as const, label: t('modules.tabs.publishers') }] : []),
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
                    <ModuleOriginFilter
                      origins={installedOrigins}
                      selected={installedOrigin}
                      onSelect={selectOrigin}
                      shown={installedShown.length}
                      total={modules.length}
                    />
                    <ul className="grid grid-cols-1 items-start gap-3 medium:grid-cols-2">
                      {installedShown.map((m) => (
                        <li key={m.id} className="flex flex-col">
                          <ModuleCard
                            module={m}
                            publisher={publisherOf(m)}
                            job={jobOn(m)}
                            menu={menuFor(m)}
                            error={actionError?.target === m.id ? actionError.text : ''}
                            fresh={m.id === fresh}
                            addressWait={addressWaitOf(m.id)}
                            domainAllowed={domainAllowed}
                            {...hintFor(m)}
                            onTakeBack={
                              canAct && m.managed && m.rollback?.kind === 'interrupted'
                                ? () => void navigate(moduleDetailPath(m.id))
                                : undefined
                            }
                            nextSteps={stepsHintOf(m)}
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
                  installed={modules}
                  canAct={canAct}
                  phone={phone}
                  jobRunning={jobRunning}
                  onAdd={openWizard}
                  onReload={reloadCatalog}
                  origin={askedOrigin}
                  onOrigin={selectOrigin}
                />
              )}
              {tab === 'updates' &&
                (catalogView.state === 'ready' ? (
                  <ModuleUpdates offers={offers} waiting={tooNewUpdates(modules, tooNew)} canAct={canAct} phone={phone} jobRunning={jobRunning} onOpen={openUpdate} />
                ) : (
                  <ModuleCatalog catalog={catalogView} canAct={false} phone={false} jobRunning={false} onAdd={openWizard} onReload={reloadCatalog} />
                ))}
              {tab === 'publishers' && (
                <ModulePublishers
                  canAct={canAct}
                  phone={phone}
                  withReauth={withReauth}
                  onShowAdd={() => selectTab('add')}
                  onCatalogChanged={reloadCatalog}
                  onPending={pendingFetches.watch}
                  settled={pendingFetches.outcomes}
                  round={publishersRound}
                  onRemoveModule={(id) => {
                    const m = modules.find((x) => x.id === id);
                    if (m) setRemoving(m);
                  }}
                />
              )}
            </Tabs>
          </>
        )}
      </>
    );
  }

  return (
    <div className="flex flex-col gap-6" data-catalog-state={catalogView.state}>
      {body}
      {capabilityDialog}
      <RemoveModuleDialog
        module={removing}
        permissions={removing ? (entryOf(removing.id)?.previous?.permissions ?? entryOf(removing.id)?.permissions ?? []) : []}
        onClose={() => setRemoving(null)}
        onRemove={remove}
      />
      <RollbackDialog
        module={rollingBack?.module ?? null}
        rollback={rollingBack?.rollback ?? null}
        onClose={() => setRollingBack(null)}
        onConfirm={rollBack}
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
      <ModuleInstallWizard
        id={wizardID}
        round={wizard?.round ?? 0}
        entry={wizard ? catalog?.find((c) => c.id === wizard.id && !c.installed) : undefined}
        addressWait={addressWait}
        job={wizardJob}
        finish={wizard && wizardJob?.state === 'succeeded' ? finishFor(wizard.id, nameOf({ job: wizardJob, name: {} }), 3) : null}
        onClose={() => {
          if (wizard && wizardJob?.state === 'succeeded') closeFinish(wizard.id, 'later');
          else setWizard(null);
        }}
        onInstall={install}
        onReload={reloadCatalog}
        onRetry={wizardJob ? retryOf({ job: wizardJob, name: {}, added: true }) : undefined}
      />
      <RoleHintsDialog
        open={rolesReview !== null && !desktop.blocked}
        name={rolesReview ? moduleName({ id: rolesReview.module, name: rolesReview.name }, lang) : ''}
        hints={(rolesReview && entryOf(rolesReview.module)?.roleHints) || []}
        onApply={(choices) => (rolesReview ? applyRoles({ ...rolesReview, choices }) : Promise.resolve())}
        onClose={() => setRolesReview(null)}
      />
      <NextStepsDialog
        open={stepsOpen !== null && modules.some((m) => m.id === stepsOpen)}
        name={stepsOpen ? moduleName(modules.find((m) => m.id === stepsOpen) ?? { id: stepsOpen, name: {} }, lang) : ''}
        onLater={() => setStepsOpen(null)}
        onNotNow={() => {
          if (stepsOpen) {
            updateNextSteps(stepsOpen, { state: 'dismissed' });
            // Its button on the card goes away: the focus goes to the card.
            focusCard.current = stepsOpen;
          }
          bumpSteps();
          setStepsOpen(null);
        }}
      >
        {(() => {
          const m = stepsOpen ? modules.find((x) => x.id === stepsOpen) : undefined;
          const entry = m && readNextSteps(m.id);
          return m && entry ? (
            <NextStepsList
              module={m}
              name={moduleName(m, lang)}
              entry={entry}
              holders={roleHolders}
              roleName={roleNameOf(m.id)}
              onOpened={() => markOpened(m.id)}
            />
          ) : null;
        })()}
      </NextStepsDialog>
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
