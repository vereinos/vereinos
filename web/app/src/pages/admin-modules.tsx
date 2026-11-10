import { useCallback, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  CircleCheck,
  CircleHelp,
  CirclePause,
  ExternalLink,
  Hourglass,
  Info,
  KeyRound,
  Plus,
  RefreshCw,
  TriangleAlert,
  X,
  type LucideIcon,
} from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { AddModuleDialog, ModuleMenu, RemoveModuleDialog, useManageErrorText } from '@/components/module-dialogs';
import { PageHeading } from '@/components/page-heading';
import { useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { useAuth } from '@/lib/auth-context';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import {
  getCatalog,
  getJobs,
  getModules,
  installModule,
  JOB_POLL_MS,
  moduleName,
  removeModule,
  RIGHT_MODULES_MANAGE,
  type CatalogModule,
  type ModuleInfo,
  type ModuleJob,
  type ModuleOverview,
  type ModuleState,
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

/**
 * Verwaltung → Module: every module with version, state and its use of
 * memory and CPU against its limits, and a link to open it. The state
 * comes from vos-supervisor through the core and is loaded on opening and
 * on "Refresh". With core.modules.manage the page also installs modules of
 * the catalog, sets up the sign-in of an installed module again and
 * removes modules; while such a job runs, it asks for its state every two
 * seconds and loads the list again when it is done, so "Open" appears
 * without a restart of the core.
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
  // The manifests the core installs with; null until known.
  const [catalog, setCatalog] = useState<CatalogModule[] | null>(null);
  const looked = useRef(false);
  const catalogAsked = useRef(false);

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
    if (!busy) setAttempt((n) => n + 1);
  }, [busy]);

  const supervisorOK = load.state === 'ready' && load.data.supervisor === 'ok';
  const canManage = grantsHave(grants, RIGHT_MODULES_MANAGE) && supervisorOK;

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
          // Gone means the supervisor restarted; the list tells the rest.
          setRunning((prev) => {
            if (prev && job) setOutcome({ job, name: prev.name });
            return null;
          });
          setAttempt((n) => n + 1);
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

  const install = useCallback(
    async (m: CatalogModule) => {
      const job = await withReauth(() => installModule(m.id));
      setOutcome(null);
      setRunning({ job, name: m.name });
      setAdding(false);
    },
    [withReauth],
  );

  // Installing again in the same version restarts the module with a new
  // sign-in; the core sets up address and client with the job.
  const setUp = useCallback(
    async (m: ModuleInfo) => {
      const job = await withReauth(() => installModule(m.id));
      setOutcome(null);
      setRunning({ job, name: m.name });
    },
    [withReauth],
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

          {canManage && !running && (
            <Button className={cn('self-start', wrapButtonClass)} onClick={() => setAdding(true)} data-add="">
              <Plus aria-hidden="true" />
              {t('modules.add')}
            </Button>
          )}

          {running && <JobProgress job={running.job} name={nameOf(running)} />}

          {/* Always there while the list is, so the end of a job is announced where its progress was. */}
          <div aria-live="polite" aria-atomic="true" className="empty:hidden">
            {outcome && <JobOutcome job={outcome.job} name={nameOf(outcome)} onDismiss={() => setOutcome(null)} />}
          </div>

          {modules.length === 0 ? (
            <div className="flex flex-col items-start gap-2 rounded-large bg-surface-container-low p-4" data-empty="">
              <p className="text-body-large">{t('modules.empty')}</p>
              <HelpLink href={helpHref('module', 'verbinden')}>{t('modules.emptyHelp')}</HelpLink>
            </div>
          ) : (
            <ul className="grid grid-cols-1 gap-3 medium:grid-cols-2">
              {modules.map((m) => {
                const ingress = catalog?.find((c) => c.id === m.id)?.ingress;
                return (
                  <li key={m.id} className="flex flex-col">
                    <ModuleCard
                      module={m}
                      supervisor={load.data.supervisor}
                      noSurface={ingress === false}
                      onRemove={canManage && m.managed && !running ? () => setRemoving(m) : undefined}
                      onSetUp={canManage && m.managed && !running && ingress === true ? () => setUp(m) : undefined}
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
      <RemoveModuleDialog module={removing} onClose={() => setRemoving(null)} onRemove={remove} />
      {reauthDialog}
    </div>
  );
}

/** A running job: what happens, with an indeterminate progress bar. */
function JobProgress({ job, name }: { job: ModuleJob; name: string }) {
  const { t } = useTranslation();
  const text = t(`modules.job.${job.all ? 'backupAll' : job.action}`, { name });
  return (
    <section className="flex flex-col gap-2 rounded-medium bg-surface-container-high p-4 text-on-surface" data-job={job.state}>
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
};

/** How a job ended, in everyday words; for a failure with icon and text. */
function JobOutcome({ job, name, onDismiss }: { job: ModuleJob; name: string; onDismiss: () => void }) {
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
      <p className="min-w-0 grow text-body-large">{text}</p>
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
        {off && <HelpLink href={helpHref('module', 'verbinden')}>{t('modules.off.help')}</HelpLink>}
      </div>
    </section>
  );
}

function ModuleCard({
  module: m,
  supervisor,
  noSurface,
  onRemove,
  onSetUp,
}: {
  module: ModuleInfo;
  supervisor: ModuleOverview['supervisor'];
  /** The catalog says the module has no surface of its own: "Set up" would do nothing. */
  noSurface: boolean;
  /** Set when the account may remove the module now. */
  onRemove?: () => void;
  /** Set when the account may set up the sign-in of the module now. */
  onSetUp?: () => Promise<void>;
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
          {onRemove && <ModuleMenu name={moduleName(m, lang)} onRemove={onRemove} />}
        </div>
      </div>
      {details.length > 0 && <p className="text-body-medium text-on-surface-variant">{details.join(' · ')}</p>}
      {m.disturbed && <p className="text-body-medium">{t('modules.disturbed')}</p>}

      {m.resources && <Usage resources={m.resources} />}

      {!m.managed && supervisor === 'ok' && (
        <p className="text-body-medium text-on-surface-variant">{t('modules.unmanaged')}</p>
      )}

      {!m.signIn && <SignInMissing titleId={titleId} noSurface={noSurface} onSetUp={onSetUp} />}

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
 * A module the core has not set up for sign-in (installed elsewhere, or
 * storing it failed): with the right "Set up", which installs it again.
 * A module without a surface gets the help on setting up its sign-in.
 */
function SignInMissing({
  titleId,
  noSurface,
  onSetUp,
}: {
  titleId: string;
  noSurface: boolean;
  onSetUp?: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const errorText = useManageErrorText();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');

  async function setUp() {
    if (!onSetUp || pending) return;
    setPending(true);
    setError('');
    try {
      await onSetUp();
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
          <Button
            variant="outline"
            className={wrapButtonClass}
            onClick={setUp}
            aria-disabled={pending || undefined}
            aria-describedby={titleId}
            data-set-up=""
          >
            <KeyRound aria-hidden="true" />
            {t('modules.setUp')}
          </Button>
          <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-set-up-error="">
            {error}
          </div>
        </>
      ) : noSurface ? (
        <HelpLink href={helpHref('module', 'anmeldung')}>{t('modules.signInHelp')}</HelpLink>
      ) : (
        <HelpLink href={helpHref('module', 'nach-dem-installieren')}>{t('modules.setUpHelp')}</HelpLink>
      )}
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
