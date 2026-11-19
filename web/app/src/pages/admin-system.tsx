import { useState } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { CircleCheck, CircleHelp, CircleX, RotateCw, TriangleAlert, type LucideIcon } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { wrapButtonClass } from '@/components/wrap-button';
import { DOMAIN_PATH } from '@/lib/domain';
import { helpHref } from '@/lib/help';
import { MODULES_PATH } from '@/lib/modules';
import {
  getHealth,
  readBackupHint,
  saveBackupHint,
  type BackupHint,
  type Check,
  type Health,
  type Level,
} from '@/lib/system';
import { useApiError } from '@/lib/use-api-error';
import { LoadError, useLoad } from './admin-inbox';

/** Symbol and colour of a level: never colour alone, always symbol and text too. */
const LEVEL_LOOK: Record<Level, { icon: LucideIcon; className: string }> = {
  ok: { icon: CircleCheck, className: 'text-primary' },
  warn: { icon: TriangleAlert, className: 'text-on-surface' },
  error: { icon: CircleX, className: 'text-error' },
  unknown: { icon: CircleHelp, className: 'text-on-surface-variant' },
};

/** Where a check leads to fix it: a page of the administration or a help page. */
function actionOf(c: Check): { to: string; help: boolean; label: string } | null {
  if (c.level === 'ok' && c.code !== 'tls_off') return null;
  switch (c.id) {
    case 'backup':
      return { to: helpHref('backup', 'schluessel'), help: true, label: 'system.action.backup' };
    case 'tls':
      return { to: DOMAIN_PATH, help: false, label: 'system.action.domain' };
    case 'modules':
      return c.code === 'supervisor_unreachable' || c.code === 'supervisor_off'
        ? { to: helpHref('supervisor'), help: true, label: 'system.action.supervisor' }
        : { to: MODULES_PATH, help: false, label: 'system.action.modules' };
    case 'disk':
      return { to: helpHref('system', 'speicher'), help: true, label: 'system.action.disk' };
    case 'core_update':
      return { to: helpHref('kern-update'), help: true, label: 'system.action.coreUpdate' };
  }
  return null;
}

/** The text of a code with its details; an unknown code shows as it is. */
export function useCodeText() {
  const { t } = useTranslation();
  return (code: string, detail: Record<string, string> = {}) =>
    t(`system.code.${code}`, { defaultValue: code, module: detail.module ?? '', days: detail.days ?? '', percent: detail.percent ?? '', version: detail.version ?? '' });
}

/**
 * The text of a code in the error list. Events carry no details, so codes
 * whose text needs one have their own text under system.event.<code>;
 * the others use system.code.<code>.
 */
export function useEventText() {
  const { t } = useTranslation();
  return (code: string) => t(`system.event.${code}`, { defaultValue: t(`system.code.${code}`, { defaultValue: code }) });
}

/**
 * Administration → System (/verwaltung/system): the overall state as a
 * traffic light, one row per check with symbol, text, since when and what
 * to do, and the error list since the last start of the core. "Check now"
 * asks the core to check again (at most once a minute). Without a backup a
 * hint offers "Later" (reminder on the start page) and "Not now".
 */
export function AdminSystemPage() {
  const { t, i18n } = useTranslation();
  const handleError = useApiError();
  const [health, reload, setHealth] = useLoad((signal) => getHealth(false, signal), []);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [note, setNote] = useState('');
  const [hint, setHint] = useState<BackupHint>(readBackupHint);
  const codeText = useCodeText();
  const eventText = useEventText();

  if (health.state === 'forbidden') return <Forbidden />;
  const time = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' });
  const value: Health | null = health.state === 'ready' ? health.value : null;

  async function refresh() {
    if (busy) return;
    const before = value?.checkedAt.getTime();
    setBusy(true);
    setError('');
    setNote(t('system.refreshing'));
    try {
      const next = await getHealth(true);
      setHealth(next);
      // Within a minute the core answers with the last report unchanged.
      setNote(t(next.checkedAt.getTime() === before ? 'system.refreshTooSoon' : 'system.refreshed'));
    } catch (err) {
      setNote('');
      handleError(err);
      setError(t('system.refreshError'));
    } finally {
      setBusy(false);
    }
  }

  function choose(v: BackupHint) {
    saveBackupHint(v);
    setHint(v);
  }

  const backupMissing = value?.checks.some((c) => c.id === 'backup' && c.code === 'backup_missing') ?? false;

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('system.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('system.intro')}</p>
        <HelpLink href={helpHref('system')}>{t('system.help')}</HelpLink>
      </header>

      {health.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('system.loading')}
        </p>
      )}
      {health.state === 'error' && <LoadError text={t('system.loadError')} onRetry={reload} />}

      {value && (
        <>
          <section aria-labelledby="system-status" className="flex flex-col items-start gap-3 rounded-medium bg-surface-container p-4" data-system-status={value.status}>
            <h2 id="system-status" className="flex items-start gap-2 text-title-large">
              <LevelIcon level={value.status} />
              <span>{t(`system.status.${value.status}`)}</span>
            </h2>
            <p className="text-body-medium text-on-surface-variant">{t('system.checkedAt', { time: time.format(value.checkedAt) })}</p>
            <Button variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} aria-busy={busy || undefined} onClick={() => void refresh()}>
              <RotateCw aria-hidden="true" />
              {t('system.refresh')}
            </Button>
            <p role="status" aria-atomic="true" className="text-body-medium empty:hidden" data-refresh-note="">
              {note}
            </p>
            <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
              {error}
            </div>
          </section>

          {backupMissing && hint === 'open' && (
            <section
              aria-labelledby="system-backup-hint"
              className="flex flex-col items-start gap-3 rounded-medium bg-secondary-container p-4 text-on-secondary-container"
              data-backup-hint=""
            >
              <h2 id="system-backup-hint" className="text-title-medium">
                {t('system.backupHint.title')}
              </h2>
              <p className="text-body-large">{t('system.backupHint.text')}</p>
              <div className="flex max-w-full flex-wrap gap-2">
                <Button asChild className={wrapButtonClass}>
                  <a href={helpHref('backup', 'schluessel')} target="_blank" rel="noopener noreferrer" aria-describedby="system-backup-hint">
                    {t('system.backupHint.open')}
                    <span className="sr-only">{` (${t('help.newTab')})`}</span>
                  </a>
                </Button>
                <Button variant="outline" className={wrapButtonClass} aria-describedby="system-backup-hint" onClick={() => choose('later')}>
                  {t('system.backupHint.later')}
                </Button>
                <Button variant="ghost" className={wrapButtonClass} aria-describedby="system-backup-hint" onClick={() => choose('dismissed')}>
                  {t('system.backupHint.notNow')}
                </Button>
              </div>
            </section>
          )}

          <section aria-labelledby="system-checks" className="flex flex-col gap-3">
            <h2 id="system-checks" className="text-title-large">
              {t('system.checks')}
            </h2>
            <ul className="flex flex-col gap-2">
              {value.checks.map((c) => (
                <li key={`${c.id}.${c.detail.module ?? ''}`}>
                  <CheckRow check={c} since={time.format(c.since)} text={codeText(c.code, c.detail)} />
                </li>
              ))}
            </ul>
          </section>

          <section aria-labelledby="system-events" className="flex flex-col gap-3">
            <h2 id="system-events" className="text-title-large">
              {t('system.events.title')}
            </h2>
            <p className="text-body-medium text-on-surface-variant">{t('system.events.intro')}</p>
            {value.events.length === 0 ? (
              <p className="text-body-large text-on-surface-variant">{t('system.events.none')}</p>
            ) : (
              <ul className="flex flex-col gap-2" data-system-events="">
                {value.events.map((e, i) => (
                  <li key={`${e.at.toISOString()}-${i}`} className="flex flex-col gap-1 rounded-small bg-surface-container-low p-3">
                    <span className="text-label-large text-on-surface-variant">
                      <time dateTime={e.at.toISOString()}>{time.format(e.at)}</time>
                      {' · '}
                      {t(`system.area.${e.area}`, { defaultValue: e.area })}
                    </span>
                    <span className="text-body-large">{eventText(e.code)}</span>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </>
      )}
    </div>
  );
}

function LevelIcon({ level }: { level: Level }) {
  const { icon: Icon, className } = LEVEL_LOOK[level];
  return <Icon aria-hidden="true" className={cn('mt-0.5 size-6 shrink-0', className)} />;
}

function CheckRow({ check, since, text }: { check: Check; since: string; text: string }) {
  const { t } = useTranslation();
  const action = actionOf(check);
  const name = t(`system.check.${check.id}`, { defaultValue: check.id });
  return (
    <div className="flex items-start gap-3 rounded-medium bg-surface-container p-4" data-check={check.id} data-level={check.level}>
      <LevelIcon level={check.level} />
      <div className="flex min-w-0 flex-col gap-1">
        <h3 className="text-title-medium wrap-anywhere">
          {check.detail.module ? t('system.checkModule', { name, module: check.detail.module }) : name}
          {' – '}
          <span className={LEVEL_LOOK[check.level].className}>{t(`system.level.${check.level}`)}</span>
        </h3>
        <p className="text-body-large">{text}</p>
        <p className="text-body-medium text-on-surface-variant">{t('system.since', { time: since })}</p>
        {action &&
          (action.help ? (
            <HelpLink href={action.to}>{t(action.label)}</HelpLink>
          ) : (
            <p className="text-body-medium">
              <Link
                to={action.to}
                className="inline-flex min-h-12 items-center rounded-small text-primary underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring"
              >
                {t(action.label)}
              </Link>
            </p>
          ))}
      </div>
    </div>
  );
}

/**
 * Reminder on the start page of the administration after "Later" on the
 * hint about the missing backup, while there is still none; "Not now"
 * hides it.
 */
export function SystemBackupReminder({ health }: { health: Health | null }) {
  const { t } = useTranslation();
  const [hint, setHint] = useState<BackupHint>(readBackupHint);
  const missing = health?.checks.some((c) => c.id === 'backup' && c.code === 'backup_missing') ?? false;
  if (!missing || hint !== 'later') return null;
  return (
    <section
      aria-labelledby="admin-backup-reminder"
      className="flex flex-col items-start gap-3 rounded-medium bg-secondary-container p-4 text-on-secondary-container"
      data-backup-reminder=""
    >
      <h2 id="admin-backup-reminder" className="text-title-medium">
        {t('system.backupHint.title')}
      </h2>
      <p className="text-body-large">{t('system.backupHint.text')}</p>
      <div className="flex max-w-full flex-wrap gap-2">
        <Button asChild className={wrapButtonClass}>
          <a href={helpHref('backup', 'schluessel')} target="_blank" rel="noopener noreferrer" aria-describedby="admin-backup-reminder">
            {t('system.backupHint.open')}
            <span className="sr-only">{` (${t('help.newTab')})`}</span>
          </a>
        </Button>
        <Button
          variant="ghost"
          className={wrapButtonClass}
          aria-describedby="admin-backup-reminder"
          onClick={() => {
            saveBackupHint('dismissed');
            setHint('dismissed');
          }}
        >
          {t('system.backupHint.notNow')}
        </Button>
      </div>
    </section>
  );
}
