import { useCallback, useEffect, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  CircleCheck,
  CircleHelp,
  CirclePause,
  ExternalLink,
  Hourglass,
  Info,
  RefreshCw,
  TriangleAlert,
  type LucideIcon,
} from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { wrapButtonClass } from '@/components/wrap-button';
import { helpHref } from '@/lib/help';
import { getModules, moduleName, type ModuleInfo, type ModuleOverview, type ModuleState } from '@/lib/modules';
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

/**
 * Verwaltung → Module: every module with version, state and its use of
 * memory and CPU against its limits, and a link to open it. Only reads;
 * the state comes from vos-supervisor through the core and is loaded on
 * opening and on "Refresh", never in intervals.
 */
export function AdminModulesPage() {
  const { t, i18n } = useTranslation();
  const onError = useApiError();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [busy, setBusy] = useState(true);
  const [attempt, setAttempt] = useState(0);
  const [forbidden, setForbidden] = useState(false);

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

  if (forbidden) return <Forbidden />;

  const lang = i18n.language;
  const time = (d: Date) => new Intl.DateTimeFormat(lang, { timeStyle: 'short' }).format(d);
  const modules =
    load.state === 'ready'
      ? [...load.data.modules].sort((a, b) => moduleName(a, lang).localeCompare(moduleName(b, lang), lang))
      : [];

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

          {modules.length === 0 ? (
            <div className="flex flex-col items-start gap-2 rounded-large bg-surface-container-low p-4" data-empty="">
              <p className="text-body-large">{t('modules.empty')}</p>
              <HelpLink href={helpHref('module', 'verbinden')}>{t('modules.emptyHelp')}</HelpLink>
            </div>
          ) : (
            <ul className="grid grid-cols-1 gap-3 medium:grid-cols-2">
              {modules.map((m) => (
                <li key={m.id} className="flex flex-col">
                  <ModuleCard module={m} supervisor={load.data.supervisor} />
                </li>
              ))}
            </ul>
          )}

          {modules.length > 0 && <HelpLink href={helpHref('module', 'zustaende')}>{t('modules.statesHelp')}</HelpLink>}
        </>
      )}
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
        {off && <HelpLink href={helpHref('module', 'verbinden')}>{t('modules.off.help')}</HelpLink>}
      </div>
    </section>
  );
}

function ModuleCard({ module: m, supervisor }: { module: ModuleInfo; supervisor: ModuleOverview['supervisor'] }) {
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
        <span
          className={cn('inline-flex items-center gap-1 rounded-small px-2 py-1 text-label-large', STATE_CLASSES[state])}
          data-state={state}
        >
          <Icon aria-hidden="true" className="size-4" />
          {t(`modules.states.${state}`)}
        </span>
      </div>
      {details.length > 0 && <p className="text-body-medium text-on-surface-variant">{details.join(' · ')}</p>}
      {m.disturbed && <p className="text-body-medium">{t('modules.disturbed')}</p>}

      {m.resources && <Usage resources={m.resources} />}

      {!m.managed && supervisor === 'ok' && (
        <p className="text-body-medium text-on-surface-variant">{t('modules.unmanaged')}</p>
      )}

      {!m.signIn && (
        <div className="flex flex-col gap-1" data-sign-in-missing="">
          <p className="text-body-medium">{t('modules.signInMissing')}</p>
          <HelpLink href={helpHref('module', 'anmeldung')}>{t('modules.signInHelp')}</HelpLink>
        </div>
      )}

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
