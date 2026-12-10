import { useEffect, useId, useRef, useState, type ChangeEvent, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { Download, Truck } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ServerDetails } from '@/components/module-server-details';
import { useDesktopOnly } from '@/components/desktop-only';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { Hint } from '@/components/hint';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { TransportConfig } from '@/components/transport-config';
import { CoreUpdateProgress, CoreUpdateResult, CoreUpdateSection } from '@/components/transport-core-update';
import { TransportRoles } from '@/components/transport-roles';
import { allConfirmed, TransportStructure, type StructureChange } from '@/components/transport-structure';
import { wrapButtonClass } from '@/components/wrap-button';
import { ADMIN_PATH } from '@/lib/admin';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import {
  ackCoreUpdate,
  CORE_LOST_POLL_MS,
  CORE_REQUEST_ERRORS,
  CORE_RESTART_MS,
  CORE_STEPS,
  coreBusy,
  coreStepOf,
  coreUnseen,
  getCoreUpdate,
  requestCoreUpdate,
  type CoreStatus,
} from '@/lib/core-update';
import { RIGHT_SYSTEM_READ } from '@/lib/domain';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import { JOB_POLL_MS, MODULES_PATH } from '@/lib/modules';
import { RIGHT_ROLES_READ, rightShortKey } from '@/lib/roles';
import {
  applyTransport,
  BLOCKER_CODES,
  browserPage,
  CORE_BACKUP_COMMAND,
  configStepsOf,
  downloadOwnStand,
  forgetStored,
  getTransportJobs,
  loadStored,
  markReplan,
  MAX_ROLE_STEPS,
  MAX_STAND_SIZE,
  MAX_UPDATES,
  NOTE_CODES,
  parseStand,
  planTransport,
  RIGHT_GROUPS_READ,
  REFUSALS,
  refusalOf,
  roleStepsOf,
  sensitiveRightsOf,
  STRUCTURE_NOTE_CODES,
  structureStepsOf,
  STAND_ACCEPT,
  storeTransport,
  takeReplan,
  TRANSPORT_ONLY_CODES,
  updatesOf,
  type Plan,
  type PlanBlocker,
  type PlanStep,
  type StoredTransport,
  type TransportCode,
  type TransportJob,
  type TransportStep,
} from '@/lib/transport';
import { useApiError } from '@/lib/use-api-error';
import { Description } from '@/components/description';

const STEP_KEYS = ['file', 'plan', 'release', 'progress'] as const;
const STEPS = STEP_KEYS.length;
const STEP_HELP = [
  helpHref('transport', 'vorbereiten'),
  helpHref('transport', 'plan'),
  helpHref('transport', 'freigeben'),
  helpHref('transport', 'fortschritt'),
];

/** Errors of plan and apply that have a text of their own under transport.error. */
const ERRORS = [
  'busy',
  'supervisor_off',
  'supervisor_unavailable',
  'too_large',
  'invalid_stand',
  'roles_forbidden',
  'missing_requirement',
  'confirmation_required',
  'structure_conflict',
  'structure_invalid',
];

/** The rights an answer names, such as 403 forbidden or roles_forbidden with "rights"; [] if none. */
function rightsOf(err: ApiError): string[] {
  const rights = (err.body as { rights?: unknown } | undefined)?.rights;
  return Array.isArray(rights) ? rights.filter((r): r is string => typeof r === 'string') : [];
}

/** Whether the core answered 409 confirmation_required with the reach of the current plan: the plan changed. */
function reachChanged(err: unknown): boolean {
  if (!(err instanceof ApiError) || err.status !== 409 || err.code !== 'confirmation_required') return false;
  const reach = (err.body as { reach?: unknown } | undefined)?.reach;
  return typeof reach === 'object' && reach !== null;
}

/** The structure steps and the role steps with a reach of plan, as the list with the checkboxes shows them. */
function structureChanges(plan: Plan, text: string): StructureChange[] {
  const roleReach = plan.steps.filter((s) => s.kind === 'role_update' && s.reach !== null);
  return [...roleReach, ...structureStepsOf(plan)].map((s: PlanStep) => ({ ...s, sensitive: sensitiveRightsOf(s, text) }));
}

/** Refusals that are solved under Verwaltung → Module. */
const TO_MODULES = ['install_by_hand', 'unknown_right'];

function refusalText(t: TFunction, refusal: string): string {
  if (!(REFUSALS as readonly string[]).includes(refusal)) return t('transport.refusal.unknown');
  return t(`transport.refusal.${refusal}`, { max: refusal === 'too_many_roles' ? MAX_ROLE_STEPS : MAX_UPDATES });
}

const boxClass = 'flex flex-col gap-2 rounded-large bg-surface-container-low p-4';
const listClass = 'flex list-decimal flex-col gap-1 ps-6 text-body-large';
const linkClass =
  'rounded-small text-primary underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

interface ChosenFile {
  name: string;
  text: string;
}

type View = 'loading' | 'ready' | 'forbidden';

/** After a successful job: the plan once more against the new stand. */
type Verify = { state: 'none' } | { state: 'checking' } | { state: 'verified' } | { state: 'open'; plan: Plan } | { state: 'failed' };

/** The text of a job or step code: transport codes have their own, the others those of the module jobs. */
function codeText(t: TFunction, code: TransportCode): string {
  return (TRANSPORT_ONLY_CODES as readonly string[]).includes(code) ? t(`transport.codes.${code}`) : t(`modules.jobCodes.${code}`);
}

function stepLine(t: TFunction, s: { module: string; from: string; to: string }): string {
  const v = { module: s.module, from: s.from, to: s.to };
  return s.from ? t('transport.plan.update', v) : t('transport.plan.updateTo', v);
}

function blockerText(t: TFunction, b: PlanBlocker): string {
  if (!(BLOCKER_CODES as readonly string[]).includes(b.code)) return t('transport.blocker.unknown');
  const where = t(b.side === 'target' ? 'transport.blocker.inFile' : b.side === 'current' ? 'transport.blocker.here' : 'transport.blocker.somewhere');
  return t(`transport.blocker.${b.code}`, { subject: b.module || t('transport.blocker.core'), from: b.from, to: b.to, where, key: b.key });
}

/**
 * The transport wizard (/verwaltung/transport): 1. the stand of the other
 * installation as a file (and the own stand to download), 2. the plan of
 * the core with module updates and role steps, 3. the release with a
 * fresh confirmation, 4. the progress: roles adjusted, the job per module
 * and, after success, the plan once more: empty means verified. A running
 * transport opens at step 4. "Later" keeps file and step in
 * sessionStorage of this tab; "Not now" and the start forget them.
 * After an update of the core the page reloads (the new core brings a new
 * bundle) and plans the kept file at once.
 */
export function AdminTransportPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const onError = useApiError();
  const grants = useGrants();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const [view, setView] = useState<View>('loading');
  const [step, setStep] = useState(0);
  const [file, setFile] = useState<ChosenFile | null>(null);
  const [stored, setStored] = useState<StoredTransport | null>(null);
  const [fileError, setFileError] = useState('');
  const [plan, setPlan] = useState<Plan | null>(null);
  // Departments and fee types are planned only with this switch; kept with "Later".
  const [withDepartments, setWithDepartments] = useState(false);
  const withDepartmentsRef = useRef(false);
  withDepartmentsRef.current = withDepartments;
  // The confirm keys ticked for the current plan; every new plan clears them.
  const [checked, setChecked] = useState<ReadonlySet<string>>(new Set());
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const busyRef = useRef(false);
  const [job, setJob] = useState<TransportJob | null>(null);
  // The core applied the role steps of the release; rolesDone: and there was no job.
  const [rolesApplied, setRolesApplied] = useState(false);
  const [rolesDone, setRolesDone] = useState(false);
  const [gone, setGone] = useState(false);
  const [verify, setVerify] = useState<Verify>({ state: 'none' });
  const [announce, setAnnounce] = useState('');
  // The update of the core: its last state, whether step 4 shows it, since
  // when the core does not answer (it restarts) and whether that is too long.
  const [core, setCore] = useState<CoreStatus | null>(null);
  const [coreMode, setCoreMode] = useState(false);
  const [coreDown, setCoreDown] = useState<number | null>(null);
  const [coreLost, setCoreLost] = useState(false);
  const coreRef = useRef<CoreStatus | null>(null);
  coreRef.current = core;
  // Asks for the core update at once ("Check again"); set while it is polled.
  const corePollNow = useRef<(() => void) | null>(null);
  // The file for the check after the job; a ref, so the poll sees the current one.
  const fileRef = useRef<ChosenFile | null>(null);
  fileRef.current = file;
  const jobRef = useRef<TransportJob | null>(null);
  jobRef.current = job;
  const updates = plan ? updatesOf(plan) : [];
  const roleSteps = plan ? roleStepsOf(plan) : [];
  const structure = plan && file ? structureChanges(plan, file.text) : [];
  const confirmed = allConfirmed(structure, checked);
  const coreStep = plan?.steps.find((s) => s.kind === 'core_update');
  const { withReauth, dialog } = useReauth(
    totp,
    coreStep
      ? t('transport.core.confirmDetail', { from: coreStep.from, to: coreStep.to })
      : plan
        ? confirmDetail(t, updates.length, roleSteps.length, structureStepsOf(plan).length)
        : undefined,
  );
  const ids = { file: useId(), fileHint: useId(), fileError: useId(), own: useId(), steps: useId(), departments: useId(), departmentsHint: useId(), confirmFirst: useId() };
  const canDownload = grantsHave(grants, RIGHT_SYSTEM_READ) && grantsHave(grants, RIGHT_ROLES_READ) && grantsHave(grants, RIGHT_GROUPS_READ);
  // On a phone the file can be read and planned; starting waits for a computer.
  const desktop = useDesktopOnly('transport');

  // The mark of the reload after a core update, taken once per mount: in a
  // ref, as StrictMode runs the effect below twice in development.
  const replanRef = useRef<boolean | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    // Gone from sessionStorage at once, so a failing plan does not repeat with every reload.
    replanRef.current ??= takeReplan();
    const kept = loadStored();
    setStored(kept);
    // After the reload that followed a core update: the plan of the kept file.
    if (kept) setWithDepartments(kept.withDepartments);
    const planKept = async () => {
      if (!replanRef.current || !kept) return;
      const planned = await loadPlan(kept, kept.withDepartments);
      if (controller.signal.aborted) return;
      replanRef.current = false;
      if (!planned) return;
      setFile({ name: kept.name, text: kept.text });
      forgetStored();
      setStored(null);
      setStep(1);
    };
    // Without an answer about the core update the page works as before.
    const core = getCoreUpdate(controller.signal).catch(() => null);
    getTransportJobs(controller.signal).then(
      async (jobs) => {
        const c = await core;
        if (controller.signal.aborted) return;
        const newest = jobs[0];
        if (c && (coreBusy(c) || coreUnseen(c))) {
          // A running or unconfirmed update of the core comes first.
          if (kept) setFile({ name: kept.name, text: kept.text });
          setCore(c);
          setCoreMode(true);
          setStep(3);
        } else if (newest?.state === 'running') {
          if (kept) setFile({ name: kept.name, text: kept.text });
          setJob(newest);
          setStep(3);
        } else {
          setCore(c);
          await planKept();
          if (controller.signal.aborted) return;
        }
        setView('ready');
      },
      async (err: unknown) => {
        const c = await core;
        if (controller.signal.aborted) return;
        if (c && (coreBusy(c) || coreUnseen(c))) {
          // Without the supervisor the core may well update itself.
          if (kept) setFile({ name: kept.name, text: kept.text });
          setCore(c);
          setCoreMode(true);
          setStep(3);
          setView('ready');
          return;
        }
        setCore(c);
        // Without the supervisor the plan says what is missing.
        const problem = onError(err);
        if (problem === 'unauthenticated') return;
        if (problem !== 'forbidden') await planKept();
        if (controller.signal.aborted) return;
        setView(problem === 'forbidden' ? 'forbidden' : 'ready');
      },
    );
    return () => controller.abort();
  }, [onError]);

  const jobID = job?.state === 'running' ? job.id : undefined;
  useEffect(() => {
    if (!jobID) return;
    let inFlight = false;
    const controller = new AbortController();
    const timer = setInterval(() => {
      if (inFlight) return;
      inFlight = true;
      getTransportJobs(controller.signal).then(
        (jobs) => {
          inFlight = false;
          if (controller.signal.aborted) return;
          const next = jobs.find((j) => j.id === jobID);
          if (!next) {
            setGone(true);
            setJob((prev) => (prev ? { ...prev, state: 'failed', code: null } : prev));
            return;
          }
          const before = new Map(jobRef.current?.steps.map((s) => [s.module, s.state]));
          const changed = next.steps.filter((s) => s.state !== 'pending' && s.state !== before.get(s.module));
          if (changed.length > 0) {
            setAnnounce(changed.map((s) => t('transport.progress.change', { module: s.module, state: t(`transport.progress.state.${s.state}`) })).join(' '));
          }
          setJob(next);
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
  }, [jobID, t]);

  // After success the core plans the same file once more: empty means verified.
  const succeededID = job?.state === 'succeeded' ? job.id : rolesDone ? 'roles' : undefined;
  useEffect(() => {
    if (!succeededID) return;
    forgetStored();
    const chosen = fileRef.current;
    if (!chosen) {
      setAnnounce(t('transport.progress.doneNoFile'));
      return;
    }
    const controller = new AbortController();
    setVerify({ state: 'checking' });
    planTransport(chosen.text, { withDepartments: withDepartmentsRef.current }, controller.signal).then(
      (p) => {
        if (controller.signal.aborted) return;
        const verified = p.refusal === 'nothing_to_transport';
        setVerify(verified ? { state: 'verified' } : { state: 'open', plan: p });
        setAnnounce(t(verified ? 'transport.progress.verified' : 'transport.progress.notVerified'));
      },
      () => {
        if (controller.signal.aborted) return;
        setVerify({ state: 'failed' });
        setAnnounce(t('transport.progress.verifyFailed'));
      },
    );
    return () => controller.abort();
  }, [succeededID, t]);

  const failedJob = job?.state === 'failed' && !gone;
  useEffect(() => {
    if (failedJob) setAnnounce(t('transport.progress.failed'));
  }, [failedJob, t]);

  // While the core updates itself: ask again and again, also while it
  // restarts and does not answer; only after CORE_RESTART_MS is that an
  // error, and from then on the page asks every CORE_LOST_POLL_MS only.
  const corePolling = coreMode && coreBusy(core);
  useEffect(() => {
    if (!corePolling) return;
    let inFlight = false;
    let downSince: number | null = null;
    let lost = false;
    let asked = 0;
    const controller = new AbortController();
    const poll = (now: boolean) => {
      if (inFlight || (!now && lost && Date.now() - asked < CORE_LOST_POLL_MS)) return;
      inFlight = true;
      asked = Date.now();
      getCoreUpdate(controller.signal).then(
        (next) => {
          inFlight = false;
          if (controller.signal.aborted) return;
          downSince = null;
          lost = false;
          setCoreDown(null);
          setCoreLost(false);
          const prev = coreRef.current;
          if (prev && coreBusy(next) && coreStepOf(prev) !== coreStepOf(next)) {
            setAnnounce(t(`transport.core.steps.${CORE_STEPS[coreStepOf(next)]}`));
          }
          setCore(next);
        },
        (err: unknown) => {
          inFlight = false;
          if (controller.signal.aborted) return;
          if (err instanceof ApiError && err.status === 401) {
            onError(err);
            return;
          }
          // The core is down for the update: no error until it is too long.
          const now = Date.now();
          if (downSince === null) {
            downSince = now;
            setCoreDown(now);
            setAnnounce(t('transport.core.restarting'));
          } else if (now - downSince >= CORE_RESTART_MS && !lost) {
            lost = true;
            setCoreLost(true);
            setAnnounce(t('transport.core.lost'));
          }
        },
      );
    };
    corePollNow.current = () => poll(true);
    const timer = setInterval(() => poll(false), JOB_POLL_MS);
    return () => {
      corePollNow.current = null;
      clearInterval(timer);
      controller.abort();
    };
  }, [corePolling, onError, t]);

  const coreFinished = coreMode && core?.phase === 'finished' ? core.update?.outcome : undefined;
  useEffect(() => {
    if (coreFinished) setAnnounce(t(coreFinished === 'updated' ? 'transport.core.updatedTitle' : `transport.core.outcome.${coreFinished}.title`));
  }, [coreFinished, t]);

  function goToStep(next: number) {
    setMessage('');
    setStep(next);
  }

  /** Runs one action at a time; busy shows in the buttons. */
  async function run(action: () => Promise<void>) {
    if (busyRef.current) return;
    busyRef.current = true;
    setBusy(true);
    setMessage('');
    try {
      await action();
    } finally {
      busyRef.current = false;
      setBusy(false);
    }
  }

  /** The text for a failed request; '' when nothing is to be shown. */
  function errorText(err: unknown): string {
    if (err instanceof ReauthCancelled) return '';
    if (onError(err) === 'unauthenticated') return '';
    if (!(err instanceof ApiError)) return t('transport.error.generic');
    const rights = rightsOf(err);
    const names = rights.map((r) => t(rightShortKey(r) ?? r)).join(', ');
    // The plan shows the club structure: reading it needs core.groups.read.
    if (err.status === 403 && rights.includes(RIGHT_GROUPS_READ)) return t('transport.error.groupsRead', { right: names });
    if (err.code === 'roles_forbidden' && rights.length > 0) return t('transport.error.rolesForbiddenRights', { rights: names, count: rights.length });
    if (ERRORS.includes(err.code)) return t(`transport.error.${err.code}`);
    if ((CORE_REQUEST_ERRORS as readonly string[]).includes(err.code)) return t(`transport.core.error.${err.code}`);
    if ((REFUSALS as readonly string[]).includes(err.code)) return refusalText(t, err.code);
    if (err.status === 403) return t('transport.error.forbidden');
    return t('transport.error.generic');
  }

  /** The plan for chosen; a refused file shows at the field. Every new plan clears the checkboxes. */
  async function loadPlan(chosen: ChosenFile, departments = withDepartmentsRef.current): Promise<boolean> {
    try {
      const p = await planTransport(chosen.text, { withDepartments: departments });
      setPlan(p);
      setChecked(new Set());
      setFileError('');
      return true;
    } catch (err) {
      if (err instanceof ApiError && (err.code === 'invalid_stand' || err.code === 'too_large')) {
        setFileError(t(`transport.file.${err.code}`));
        setStep(0);
      } else {
        setMessage(errorText(err));
      }
      return false;
    }
  }

  async function chooseFile(e: ChangeEvent<HTMLInputElement>) {
    const f = e.target.files?.[0] ?? null;
    setPlan(null);
    setMessage('');
    setFile(null);
    setFileError('');
    if (!f) return;
    if (f.size > MAX_STAND_SIZE) {
      setFileError(t('transport.file.too_large'));
      return;
    }
    const text = await f.text();
    if (!parseStand(text)) {
      setFileError(t('transport.file.invalid_stand'));
      return;
    }
    setFile({ name: f.name, text });
  }

  /** Step 1 → 2 with chosen (the file of the field or the kept one). */
  const toPlan = (chosen: ChosenFile | null) =>
    run(async () => {
      if (!chosen) {
        if (!fileError) setFileError(t('transport.file.required'));
        return;
      }
      setFile(chosen);
      if (await loadPlan(chosen)) goToStep(1);
    });

  /** The switch for departments and fee types: plans the file once more with it. */
  const toggleDepartments = (on: boolean) =>
    run(async () => {
      setWithDepartments(on);
      withDepartmentsRef.current = on;
      if (file) await loadPlan(file, on);
    });

  function check(confirm: string, on: boolean) {
    setChecked((prev) => {
      const next = new Set(prev);
      if (on) next.add(confirm);
      else next.delete(confirm);
      return next;
    });
  }

  const start = () =>
    run(async () => {
      if (!file || !plan || !confirmed) return;
      try {
        const applied = await withReauth(() => applyTransport(file.text, plan, { withDepartments }));
        if (applied.jobError) {
          // The roles are in place; the new plan has only the module updates.
          const reason = errorText(new ApiError(0, applied.jobError));
          if (await loadPlan(file)) goToStep(1);
          setMessage(`${t('transport.release.rolesAppliedJobFailed')} ${reason}`);
          return;
        }
        forgetStored();
        setStored(null);
        setJob(applied.job);
        setRolesApplied(applied.rolesApplied);
        setRolesDone(applied.job === null);
        setGone(false);
        setVerify({ state: 'none' });
        setAnnounce(applied.rolesApplied ? t('transport.progress.rolesApplied') : '');
        goToStep(3);
      } catch (err) {
        if ((err instanceof ApiError && err.code === 'plan_changed') || reachChanged(err)) {
          // This installation changed since the plan, or a reach did: show the new plan, nothing ticked.
          if (await loadPlan(file)) {
            goToStep(1);
            setMessage(t('transport.release.planChanged'));
          }
          return;
        }
        setMessage(errorText(err));
      }
    });

  /** Releases the core update of the plan; step 4 follows it over the restart. */
  const startCore = () =>
    run(async () => {
      if (!file || !plan) return;
      try {
        const id = await withReauth(() => requestCoreUpdate(file.text, plan.planId));
        storeTransport({ name: file.name, text: file.text, step: 0, withDepartments });
        setCore((prev) => ({
          phase: 'downloading',
          step: '',
          available: true,
          noBackupRecipients: prev?.noBackupRecipients ?? false,
          source: prev?.source ?? '',
          log: '',
          update: { id, from: coreStep?.from ?? '', to: coreStep?.to ?? '', outcome: '', code: '', step: '', replays: -1, acknowledgedAt: '' },
        }));
        setCoreMode(true);
        setCoreDown(null);
        setCoreLost(false);
        setAnnounce(t('transport.core.steps.download'));
        goToStep(3);
      } catch (err) {
        if (err instanceof ApiError && err.code === 'plan_changed') {
          if (await loadPlan(file)) {
            goToStep(1);
            setMessage(t('transport.release.planChanged'));
          }
          return;
        }
        if (err instanceof ApiError && err.code === 'core_update_running') {
          // Someone else released it meanwhile: follow that one.
          const c = await getCoreUpdate().catch(() => null);
          if (c && coreBusy(c)) {
            setCore(c);
            setCoreMode(true);
            goToStep(3);
            return;
          }
          setMessage(t('transport.core.error.core_update_running'));
          return;
        }
        setMessage(errorText(err));
      }
    });

  /**
   * After the result of a core update: confirms it. After "updated" the
   * page reloads for the bundle of the new core and plans the kept file
   * then; otherwise it plans the file again here (the core update once
   * more); without the file back to step 1.
   */
  const afterCore = () =>
    run(async () => {
      const id = core?.update?.id;
      if (id) {
        try {
          await ackCoreUpdate(id);
        } catch (err) {
          // Not found means confirmed already; other errors keep the card.
          if (!(err instanceof ApiError && err.status === 404)) {
            setMessage(errorText(err));
            return;
          }
        }
      }
      if (core?.update?.outcome === 'updated') {
        if (file) storeTransport({ name: file.name, text: file.text, step: 0, withDepartments });
        markReplan();
        setAnnounce(t('transport.core.reloading'));
        browserPage.reload();
        return;
      }
      setCoreMode(false);
      setCore((prev) => (prev ? { ...prev, phase: '', update: null, log: '' } : prev));
      setJob(null);
      setRolesApplied(false);
      setRolesDone(false);
      setVerify({ state: 'none' });
      const chosen = file;
      if (chosen && (await loadPlan(chosen))) {
        forgetStored();
        setStored(null);
        goToStep(1);
        return;
      }
      setStored(loadStored());
      goToStep(0);
    });

  const download = () =>
    run(async () => {
      try {
        await downloadOwnStand();
      } catch (err) {
        const text = errorText(err);
        if (text) setMessage(err instanceof ApiError && err.code === 'supervisor_unavailable' ? t('transport.file.downloadUnavailable') : text);
      }
    });

  function later() {
    if (busyRef.current) return;
    if (file && !storeTransport({ name: file.name, text: file.text, step, withDepartments })) {
      setMessage(t('transport.error.storage'));
      return;
    }
    navigate(ADMIN_PATH);
  }

  function notNow() {
    if (busyRef.current) return;
    forgetStored();
    navigate(ADMIN_PATH);
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    if (step === 0) void toPlan(file);
    else if (step === 1 && plan && refusalOf(plan) === '') goToStep(2);
    else if (step === 2 && !desktop.blocked && confirmed) void start();
  }

  if (view === 'loading') {
    return (
      <p role="status" className="text-body-large">
        {t('transport.loading')}
      </p>
    );
  }
  if (view === 'forbidden') return <Forbidden />;

  const key = STEP_KEYS[step]!;
  const releasable = plan !== null && refusalOf(plan) === '';

  return (
    <>
      <form noValidate onSubmit={submit} className="flex max-w-3xl flex-col gap-6" data-transport-wizard="">
        <header className="flex flex-col gap-2">
          <p aria-live="polite" aria-atomic="true" className="text-label-large text-on-surface-variant">
            {t('transport.stepOf', { step: step + 1, total: STEPS })}
          </p>
          {/* A new heading per step takes the focus, so screen readers announce the step. */}
          <PageHeading key={key}>{t(`transport.${key}.title`)}</PageHeading>
          <p className="text-body-large text-on-surface-variant">{t(coreMode && key === 'progress' ? 'transport.core.intro' : introKey(key, rolesApplied, job !== null))}</p>
        </header>

        {desktop.notice}

        {step === 0 && (
          <>
            {stored && !file && (
              <section className={boxClass} data-transport-resume="">
                <p className="text-body-large wrap-anywhere">{t('transport.file.resumeText', { name: stored.name })}</p>
                <p className="text-body-medium text-on-surface-variant">{t('transport.file.resumeReplace')}</p>
                <div className="flex max-w-full flex-wrap gap-2">
                  <Button
                    type="button"
                    className={wrapButtonClass}
                    aria-disabled={busy || undefined}
                    onClick={() => void toPlan({ name: stored.name, text: stored.text })}
                  >
                    {t('transport.file.resume')}
                  </Button>
                </div>
              </section>
            )}
            <div className="flex flex-col gap-2">
              <label htmlFor={ids.file} className="text-title-small text-on-surface-variant">
                {t('transport.file.label')}
              </label>
              <input
                id={ids.file}
                type="file"
                name="vos-transport-file"
                accept={STAND_ACCEPT}
                onChange={(e) => void chooseFile(e)}
                aria-describedby={fileError ? `${ids.fileHint} ${ids.fileError}` : ids.fileHint}
                aria-invalid={fileError ? true : undefined}
                className="min-h-12 max-w-full text-body-large file:mr-3 file:min-h-12 file:rounded-full file:border file:border-outline file:bg-transparent file:px-6 file:text-label-large file:text-primary"
              />
              <p id={ids.fileHint} className="text-body-medium text-on-surface-variant">
                {t('transport.file.hint')}
              </p>
              {/* Always rendered: a live region inserted together with its text is often not announced. */}
              <p role="status" className="text-body-large wrap-anywhere empty:hidden" data-transport-file="">
                {file && !fileError ? t('transport.file.chosen', { name: file.name }) : ''}
              </p>
              {fileError && (
                <p id={ids.fileError} className="text-body-small text-error" data-transport-file-error="">
                  {fileError}
                </p>
              )}
            </div>
            {canDownload && (
              <section aria-labelledby={ids.own} className={boxClass} data-transport-own="">
                <h2 id={ids.own} className="text-title-medium">
                  {t('transport.file.ownTitle')}
                </h2>
                <p className="text-body-medium text-on-surface-variant">{t('transport.file.ownText')}</p>
                <div className="flex max-w-full flex-wrap gap-2">
                  <Button type="button" variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void download()}>
                    <Download aria-hidden="true" />
                    {t('transport.file.download')}
                  </Button>
                </div>
              </section>
            )}
          </>
        )}

        {step === 1 && file && (
          <div className="flex flex-col gap-1" data-transport-departments="">
            <label className="flex min-h-12 cursor-pointer items-center gap-3 text-body-large">
              <input
                id={ids.departments}
                type="checkbox"
                role="switch"
                name="vos-transport-departments"
                checked={withDepartments}
                aria-describedby={ids.departmentsHint}
                onChange={(e) => void toggleDepartments(e.target.checked)}
                className="size-5 shrink-0 accent-primary"
              />
              {t('transport.structure.withDepartments')}
            </label>
            <p id={ids.departmentsHint} className="text-body-medium text-on-surface-variant">
              {t('transport.structure.withDepartmentsHint')}
            </p>
          </div>
        )}

        {(step === 1 || step === 2) && plan && (
          <PlanDetails
            plan={plan}
            compact={step === 2}
            core={{ status: core, busy, onUpdate: desktop.blocked ? undefined : () => void startCore() }}
            structure={{ steps: structure, checked, onCheck: check }}
          />
        )}

        {step === 2 && !confirmed && (
          <p id={ids.confirmFirst} className="text-body-medium text-on-surface-variant" data-transport-confirm-first="">
            {t('transport.structure.confirmFirst')}
          </p>
        )}

        {step === 2 && (
          <p className="text-body-medium text-on-surface-variant" data-transport-runs-on="">
            {t(updates.length > 0 ? 'transport.release.runsOn' : 'transport.release.rolesAtOnce')}
          </p>
        )}

        {step === 3 && coreMode && core && coreBusy(core) && (
          <CoreUpdateProgress status={core} unreachable={coreDown !== null} lost={coreLost} onRetry={() => corePollNow.current?.()} />
        )}
        {step === 3 && coreMode && core?.update && core.phase === 'finished' && (
          <CoreUpdateResult update={core.update} log={core.log} busy={busy} onContinue={() => void afterCore()} onAck={() => void afterCore()} />
        )}

        {step === 3 && !coreMode && (job || rolesApplied) && (
          <Progress job={job} rolesApplied={rolesApplied} gone={gone} verify={verify} hasFile={file !== null} labelId={ids.steps} />
        )}

        {/* Only changes of state: the list itself is not read out on every poll. */}
        <p aria-live="polite" aria-atomic="true" className="sr-only" data-transport-announce="">
          {announce}
        </p>

        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-transport-message="">
          {message}
        </div>

        <HelpLink href={coreMode && step === 3 ? helpHref('kern-update', 'ablauf') : STEP_HELP[step]!}>{t('transport.help')}</HelpLink>

        {step === 3 ? (
          <div className="flex flex-col gap-3">
            <div className="flex max-w-full flex-wrap gap-2">
              <Link to={ADMIN_PATH} className={cn(buttonVariants(), wrapButtonClass)}>
                {t('transport.toAdmin')}
              </Link>
            </div>
            {job?.state === 'running' && <p className="text-body-small text-on-surface-variant">{t('transport.progress.keepsRunning')}</p>}
          </div>
        ) : (
          <div className="flex flex-col gap-3">
            <div className="flex max-w-full flex-wrap gap-2">
              {step > 0 && (
                <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => goToStep(step - 1)}>
                  {t('transport.back')}
                </Button>
              )}
              {step === 0 && (
                <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined}>
                  {t('transport.next')}
                </Button>
              )}
              {step === 1 && releasable && (
                <Button type="submit" className={wrapButtonClass}>
                  {t('transport.next')}
                </Button>
              )}
              {step === 2 && releasable && !desktop.blocked && (
                <Hint name="transport.start" blocked={!confirmed && t('transport.structure.confirmFirst')}>
                  <Button
                    type="submit"
                    className={cn(wrapButtonClass, !confirmed && 'opacity-38')}
                    aria-disabled={busy || !confirmed || undefined}
                    aria-describedby={confirmed ? undefined : ids.confirmFirst}
                  >
                    <Truck aria-hidden="true" />
                    {t('transport.release.start')}
                  </Button>
                </Hint>
              )}
            </div>
            <div className="flex max-w-full flex-wrap gap-2">
              <Button type="button" variant="ghost" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={later}>
                {t('transport.later')}
              </Button>
              <Button type="button" variant="ghost" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={notNow}>
                {t('transport.notNow')}
              </Button>
            </div>
            <p className="text-body-small text-on-surface-variant">{t('transport.skipHint')}</p>
          </div>
        )}
      </form>
      {dialog}
    </>
  );
}

/** The text of the reauth dialog: what the release does, with the number of structure steps. */
function confirmDetail(t: TFunction, updates: number, roles: number, structure: number): string {
  let text: string;
  if (updates === 0 && roles === 0) return t('transport.release.confirmDetailStructureOnly', { count: structure });
  if (roles === 0) text = t('transport.release.confirmDetail', { count: updates });
  else if (updates === 0) text = t('transport.release.confirmDetailRoles', { count: roles });
  else text = t('transport.release.confirmDetailBoth', { updates, roles });
  return structure > 0 ? `${text} ${t('transport.release.confirmDetailStructure', { count: structure })}` : text;
}

/**
 * What a plan does and why it cannot be released: the module updates with
 * the backup before them, the role steps with the rights that come and
 * go, the core update as a hint, the configuration by hand with its
 * commands, blockers and notes. compact (the release) shows only updates
 * and role steps.
 */
function PlanDetails({
  plan,
  compact = false,
  core: coreProps,
  structure,
}: {
  plan: Plan;
  compact?: boolean;
  /** The state of the core update and how to release it; without, the section has no button. */
  core?: { status: CoreStatus | null; busy: boolean; onUpdate?: () => void };
  /** The structure steps with their checkboxes; without, the checkboxes are off (the check after a transport). */
  structure?: { steps: readonly StructureChange[]; checked: ReadonlySet<string>; onCheck: (confirm: string, on: boolean) => void };
}) {
  const { t } = useTranslation();
  const ids = { updates: useId(), roles: useId(), structure: useId(), config: useId(), blockers: useId(), notes: useId() };
  const structureSteps = structure?.steps ?? structureStepsOf(plan).map((s) => ({ ...s, sensitive: [] }));
  const refusal = refusalOf(plan);
  const updates = updatesOf(plan);
  const roleSteps = roleStepsOf(plan);
  const configSteps = configStepsOf(plan);
  const core = plan.steps.find((s) => s.kind === 'core_update');
  const shorter = plan.notes.some((n) => n.code === 'retention_shorter');
  // With its step, the shorter retention is a warning in the configuration section.
  const notes = configSteps.length > 0 ? plan.notes.filter((n) => n.code !== 'retention_shorter') : plan.notes;

  return (
    <>
      {refusal === 'nothing_to_transport' && (
        <p role="status" className="text-body-large" data-transport-nothing="">
          {t('transport.plan.nothing')}
        </p>
      )}
      {refusal !== '' && refusal !== 'nothing_to_transport' && (
        <section className={boxClass} data-transport-refusal={refusal}>
          <p className="text-body-large">{refusalText(t, refusal)}</p>
          {TO_MODULES.includes(refusal) && (
            <p className="text-body-large">
              <Link to={MODULES_PATH} className={linkClass}>
                {t('transport.refusal.toModules')}
              </Link>
            </p>
          )}
          {refusal === 'config_by_hand' && <HelpLink href={helpHref('transport', 'konfiguration')}>{t('transport.config.help')}</HelpLink>}
          {refusal === 'confirmation_required' && <HelpLink href={helpHref('transport-struktur', 'reichweite')}>{t('transport.structure.help')}</HelpLink>}
        </section>
      )}
      {/* The core comes first: its package brings the module versions. */}
      {!compact && core && (
        <CoreUpdateSection
          from={core.from}
          to={core.to}
          status={coreProps?.status ?? null}
          busy={coreProps?.busy ?? false}
          // Only a plan the core refuses for the core update alone can release it.
          onUpdate={refusal === 'core_update_required' ? coreProps?.onUpdate : undefined}
        />
      )}
      {updates.length > 0 && (
        <section aria-labelledby={ids.updates} className="flex flex-col gap-2">
          <h2 id={ids.updates} className="text-title-medium">
            {t(compact ? 'transport.release.summary' : 'transport.plan.updatesTitle', { count: updates.length })}
          </h2>
          <ol aria-labelledby={ids.updates} className={listClass} data-transport-updates="">
            {updates.map((s) => (
              <li key={s.module} className="wrap-anywhere">
                {stepLine(t, s)}
              </li>
            ))}
          </ol>
          <p className="text-body-medium text-on-surface-variant">{t('transport.plan.backup')}</p>
        </section>
      )}
      {roleSteps.length > 0 && (
        <section aria-labelledby={ids.roles} className="flex flex-col gap-2">
          <h2 id={ids.roles} className="text-title-medium">
            {t('transport.plan.rolesTitle', { count: roleSteps.length })}
          </h2>
          <p className="text-body-medium text-on-surface-variant">{t('transport.plan.rolesIntro')}</p>
          <TransportRoles steps={roleSteps} labelledBy={ids.roles} />
        </section>
      )}
      {structureSteps.length > 0 && (
        <section aria-labelledby={ids.structure} className="flex flex-col gap-2" data-transport-structure-section="">
          <h2 id={ids.structure} className="text-title-medium">
            {t('transport.structure.title', { count: structureSteps.length })}
          </h2>
          <Description className="text-body-medium text-on-surface-variant">{t('transport.structure.intro')}</Description>
          <TransportStructure
            steps={structureSteps}
            checked={structure?.checked ?? new Set()}
            onCheck={structure?.onCheck ?? (() => undefined)}
            labelledBy={ids.structure}
            disabled={!structure}
          />
          <HelpLink href={helpHref('transport-struktur')}>{t('transport.structure.help')}</HelpLink>
        </section>
      )}
      {!compact && configSteps.length > 0 && (
        <section aria-labelledby={ids.config} className="flex flex-col gap-2">
          <h2 id={ids.config} className="text-title-medium">
            {t('transport.config.title')}
          </h2>
          <p className="text-body-medium text-on-surface-variant">{t('transport.config.intro')}</p>
          <TransportConfig steps={configSteps} shorter={shorter} labelledBy={ids.config} />
        </section>
      )}
      {!compact && plan.blockers.length > 0 && (
        <section aria-labelledby={ids.blockers} className="flex flex-col gap-2">
          <h2 id={ids.blockers} className="text-title-medium">
            {t('transport.plan.blockersTitle')}
          </h2>
          <ul aria-labelledby={ids.blockers} className="flex list-disc flex-col gap-1 ps-6 text-body-large" data-transport-blockers="">
            {plan.blockers.map((b, i) => (
              <li key={i} className="wrap-anywhere" data-code={b.code}>
                {blockerText(t, b)}
              </li>
            ))}
          </ul>
        </section>
      )}
      {!compact && notes.length > 0 && (
        <section aria-labelledby={ids.notes} className="flex flex-col gap-2">
          <h2 id={ids.notes} className="text-title-medium">
            {t('transport.plan.notesTitle')}
          </h2>
          <ul aria-labelledby={ids.notes} className="flex list-disc flex-col gap-1 ps-6 text-body-medium" data-transport-notes="">
            {notes.map((n) => (
              <li key={`${n.code} ${n.path}`} className="wrap-anywhere" data-code={n.code}>
                <code className="font-mono">{n.path}</code>: {t(`transport.note.${(NOTE_CODES as readonly string[]).includes(n.code) ? n.code : 'unknown'}`, { command: CORE_BACKUP_COMMAND })}
                {STRUCTURE_NOTE_CODES.includes(n.code) && (
                  <span className="block text-on-surface-variant" data-note-advice="">
                    {t(`transport.noteAdvice.${n.code}`)}
                  </span>
                )}
              </li>
            ))}
          </ul>
        </section>
      )}
    </>
  );
}

/** The intro of a step; the progress names the role step when there was one. */
function introKey(key: (typeof STEP_KEYS)[number], rolesApplied: boolean, hasJob: boolean): string {
  if (key !== 'progress' || !rolesApplied) return `transport.${key}.intro`;
  return hasJob ? 'transport.progress.introRoles' : 'transport.progress.introRolesOnly';
}

/**
 * The roles adjusted, the job per module, its result and, after success,
 * the check against the new stand. job is null for a plan of role steps
 * only.
 */
function Progress({
  job,
  rolesApplied,
  gone,
  verify,
  hasFile,
  labelId,
}: {
  job: TransportJob | null;
  rolesApplied: boolean;
  gone: boolean;
  verify: Verify;
  hasFile: boolean;
  labelId: string;
}) {
  const { t } = useTranslation();
  const state = job?.state ?? 'succeeded';
  const steps = job?.steps ?? [];
  return (
    <>
      <section className={boxClass} data-transport-result={gone ? 'gone' : state}>
        {gone ? (
          <p className="text-body-large">{t('transport.progress.gone')}</p>
        ) : state === 'running' ? (
          <p className="text-body-large">{t('transport.progress.running')}</p>
        ) : state === 'failed' ? (
          <>
            <p className="text-body-large">{t(rolesApplied ? 'transport.progress.failedRolesApplied' : 'transport.progress.failed')}</p>
            {job?.code && <p className="text-body-medium">{codeText(t, job.code)}</p>}
            {job?.code && <ServerDetails code={job.code} />}
            <HelpLink href={helpHref('transport', 'fehler')}>{t('transport.progress.failHelp')}</HelpLink>
          </>
        ) : !hasFile ? (
          <p className="text-body-large">{t('transport.progress.doneNoFile')}</p>
        ) : verify.state === 'verified' ? (
          <p className="text-body-large" data-transport-verified="">
            {t('transport.progress.verified')}
          </p>
        ) : verify.state === 'open' ? (
          <p className="text-body-large" data-transport-not-verified="">
            {t('transport.progress.notVerified')}
          </p>
        ) : verify.state === 'failed' ? (
          <p className="text-body-large">{t('transport.progress.verifyFailed')}</p>
        ) : (
          <p className="text-body-large">{t('transport.progress.verifying')}</p>
        )}
      </section>
      {(rolesApplied || steps.length > 0) && (
        <section aria-labelledby={labelId} className="flex flex-col gap-2">
          <h2 id={labelId} className="text-title-medium">
            {t('transport.progress.listTitle')}
          </h2>
          <ol aria-labelledby={labelId} className={listClass} data-transport-steps="">
            {rolesApplied && (
              <li className="wrap-anywhere" data-roles-applied="" data-state="succeeded">
                {t('transport.progress.rolesApplied')}
              </li>
            )}
            {steps.map((s) => (
              <StepItem key={s.module} step={s} />
            ))}
          </ol>
        </section>
      )}
      {verify.state === 'open' && <PlanDetails plan={verify.plan} />}
    </>
  );
}

function StepItem({ step }: { step: TransportStep }) {
  const { t } = useTranslation();
  return (
    <li className="wrap-anywhere" data-module={step.module} data-state={step.state}>
      <span>{stepLine(t, step)}</span>
      {': '}
      <span className={step.state === 'failed' ? 'text-error' : 'text-on-surface-variant'}>{t(`transport.progress.state.${step.state}`)}</span>
      {step.code && <span className="block text-body-medium">{codeText(t, step.code)}</span>}
      {step.code === 'restore_pending' && <HelpLink href={helpHref('module', 'starten-anhalten')}>{t('transport.progress.restoreHelp')}</HelpLink>}
    </li>
  );
}
