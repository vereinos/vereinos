import { useCallback, useEffect, useState } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { CircleCheck, CloudOff, CloudUpload, Info, Lock, Pencil, RefreshCw, ShieldOff, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { BackupAllModules } from '@/components/backup-all-modules';
import { BackupRestoreSection } from '@/components/backup-restore-section';
import { BackupSetupDialog } from '@/components/backup-setup-dialog';
import { OffsiteOffDialog, OffsiteWizard } from '@/components/offsite-wizard';
import { useDesktopOnly } from '@/components/desktop-only';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { useAuth } from '@/lib/auth-context';
import {
  dismissOffsiteHint,
  dismissReminder,
  getBackupReport,
  OFFSITE_CODES,
  offsiteHintDismissed,
  offsiteView,
  RUN_CODES,
  type BackupOffsite,
  type BackupPart,
  type BackupReport,
} from '@/lib/backup';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import { RIGHT_MODULES_MANAGE } from '@/lib/modules';
import { RIGHT_ACCOUNTS_MANAGE } from '@/lib/roles';
import { useApiError } from '@/lib/use-api-error';

type Load = { state: 'loading' } | { state: 'error' } | { state: 'ready'; report: BackupReport };

/** Router state that opens the assistant at once (the card on the start page). */
export interface BackupLinkState {
  setup?: boolean;
}

/**
 * Administration → Backup (docs/backup.md): the state of the backups as a
 * card, one row per part (the core and each module with a database) with
 * the result of its last backup and its age, and a banner while backups
 * are off or too old, and the copy off-site. Who manages the modules sets up the backup key here
 * (BackupSetupDialog), on a computer only; reading is free on a phone. Who
 * also manages the accounts restores a core backup (BackupRestoreSection);
 * its result stands right under the heading until "Got it".
 */
export function AdminBackupPage() {
  const { t } = useTranslation();
  const { auth } = useAuth();
  const grants = useGrants();
  const handleError = useApiError();
  const location = useLocation();
  const navigate = useNavigate();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [busy, setBusy] = useState(false);
  const [setup, setSetup] = useState(false);
  const desktop = useDesktopOnly('backup');
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp, t('backup.setup.reauthDetail'));
  const offsiteReauth = useReauth(totp, t('backup.offsite.wizard.reauthDetail'));
  const modulesReauth = useReauth(totp);
  const [wizard, setWizard] = useState<'closed' | 'new' | 'change'>('closed');
  const [switchOff, setSwitchOff] = useState(false);
  const [hintHidden, setHintHidden] = useState(offsiteHintDismissed);
  // After "Later" in the assistant, until it opens again: the password was not kept.
  const [passwordNote, setPasswordNote] = useState(false);
  // The result of a restore nobody confirmed stands here, before everything else.
  const [resultSlot, setResultSlot] = useState<HTMLDivElement | null>(null);

  const refresh = useCallback(
    async (signal?: AbortSignal) => {
      setBusy(true);
      try {
        const report = await getBackupReport(signal);
        if (!signal?.aborted) setLoad({ state: 'ready', report });
      } catch (err) {
        if (signal?.aborted || handleError(err) === 'unauthenticated') return;
        setLoad({ state: 'error' });
      } finally {
        if (!signal?.aborted) setBusy(false);
      }
    },
    [handleError],
  );

  useEffect(() => {
    const controller = new AbortController();
    void refresh(controller.signal);
    return () => controller.abort();
  }, [refresh]);

  const report = load.state === 'ready' ? load.report : null;
  const canSetUp = grantsHave(grants, RIGHT_MODULES_MANAGE) && report?.key === 'missing';
  const wanted = (location.state as BackupLinkState | null)?.setup === true;

  // The card on the start page opens the assistant at once, once.
  useEffect(() => {
    if (!wanted || !canSetUp || desktop.blocked) return;
    setSetup(true);
    void navigate(location.pathname, { replace: true, state: null });
  }, [wanted, canSetUp, desktop.blocked, navigate, location.pathname]);

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading id="backup-title">{t('backup.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('backup.intro')}</p>
        <HelpLink href={helpHref('backup')}>{t('backup.help')}</HelpLink>
      </header>

      <div ref={setResultSlot} className="flex flex-col empty:hidden" data-restore-result-slot="" />

      {load.state === 'loading' && (
        <p role="status" className="text-body-large">
          {t('backup.loading')}
        </p>
      )}

      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-3 rounded-large bg-surface-container-low p-4">
          <p role="alert" className="text-body-large">
            {t('backup.error')}
          </p>
          <Button variant="outline" className={wrapButtonClass} onClick={() => void refresh()} aria-disabled={busy || undefined}>
            {t('backup.retry')}
          </Button>
        </div>
      )}

      {report && (
        <>
          {canSetUp && desktop.notice}
          <Banner report={report} canSetUp={canSetUp && !desktop.blocked} onSetUp={() => setSetup(true)} />
          <StatusCard report={report} />
          <PartsTable parts={report.parts} />
          <OffsiteSection
            offsite={report.offsite}
            canManage={grantsHave(grants, RIGHT_MODULES_MANAGE)}
            hintHidden={hintHidden}
            passwordNote={passwordNote}
            onSetUp={() => {
              setPasswordNote(false);
              setWizard('new');
            }}
            onChange={() => {
              setPasswordNote(false);
              setWizard('change');
            }}
            onSwitchOff={() => setSwitchOff(true)}
          />
          {grantsHave(grants, RIGHT_MODULES_MANAGE) && report.parts.some((p) => p.part !== 'core') && (
            <BackupAllModules blocked={desktop.blocked} withReauth={modulesReauth.withReauth} onDone={() => void refresh()} refreshKey={report} />
          )}
          {grantsHave(grants, RIGHT_MODULES_MANAGE) && grantsHave(grants, RIGHT_ACCOUNTS_MANAGE) && (
            // The notice at the top already speaks for the whole page while the key is missing.
            <BackupRestoreSection
              blocked={desktop.blocked}
              line={canSetUp ? null : desktop.line}
              totp={totp}
              resultSlot={resultSlot}
              onResultAck={() => document.getElementById('backup-title')?.focus()}
            />
          )}
          {grantsHave(grants, RIGHT_MODULES_MANAGE) && !grantsHave(grants, RIGHT_ACCOUNTS_MANAGE) && (
            <p className="text-body-medium text-on-surface-variant" data-restore-rights="">
              {t('backup.restore.rightsNote')}
            </p>
          )}
          <Button variant="outline" className={cn('self-start', wrapButtonClass)} onClick={() => void refresh()} aria-disabled={busy || undefined}>
            <RefreshCw aria-hidden="true" className={cn(busy && 'motion-safe:animate-spin')} />
            {t('backup.refresh')}
          </Button>
        </>
      )}

      <BackupSetupDialog
        open={setup}
        withReauth={withReauth}
        onLater={() => setSetup(false)}
        onNotNow={() => {
          dismissReminder();
          setSetup(false);
        }}
        onDone={() => {
          setSetup(false);
          void refresh();
        }}
      />
      {dialog}
      <OffsiteWizard
        open={wizard !== 'closed'}
        replace={wizard === 'change'}
        withReauth={offsiteReauth.withReauth}
        onLater={(hadPassword) => {
          setPasswordNote(hadPassword);
          setWizard('closed');
        }}
        onNotNow={() => {
          dismissOffsiteHint();
          setHintHidden(true);
          setWizard('closed');
        }}
        onDone={() => {
          setWizard('closed');
          void refresh();
        }}
      />
      <OffsiteOffDialog
        open={switchOff}
        withReauth={offsiteReauth.withReauth}
        onClose={() => setSwitchOff(false)}
        onDone={() => {
          setSwitchOff(false);
          void refresh();
        }}
      />
      {offsiteReauth.dialog}
      {modulesReauth.dialog}
    </div>
  );
}

/** The banner while backups are off or a part warns; null otherwise. */
function Banner({ report, canSetUp, onSetUp }: { report: BackupReport; canSetUp: boolean; onSetUp: () => void }) {
  const { t } = useTranslation();
  if (report.level !== 'off' && report.level !== 'warning') return null;
  const off = report.level === 'off';
  // Off with a file that exists but cannot be used: the server needs a look, not the assistant.
  const text = off ? (report.key === 'missing' ? 'backup.banner.offText' : `backup.banner.key.${report.key === 'unreadable' ? 'unreadable' : 'invalid'}`) : 'backup.banner.warningText';
  return (
    <section
      aria-labelledby="backup-banner-title"
      className="flex items-start gap-3 rounded-medium bg-error-container p-4 text-on-error-container"
      data-backup-banner={report.level}
    >
      <TriangleAlert aria-hidden="true" className="mt-0.5 size-6 shrink-0" />
      <div className="flex min-w-0 flex-col items-start gap-3">
        <h2 id="backup-banner-title" className="text-title-medium">
          {t(off ? 'backup.banner.offTitle' : 'backup.banner.warningTitle', { hours: 48 })}
        </h2>
        <p className="text-body-large">{t(text, { hours: 48 })}</p>
        {canSetUp && (
          <Button className={wrapButtonClass} onClick={onSetUp} aria-describedby="backup-banner-title" data-backup-setup="">
            {t('backup.setUp')}
          </Button>
        )}
      </div>
    </section>
  );
}

function StatusCard({ report }: { report: BackupReport }) {
  const { t } = useTranslation();
  const Icon = report.level === 'ok' ? CircleCheck : report.level === 'unknown' ? Info : report.level === 'off' ? ShieldOff : TriangleAlert;
  return (
    <section aria-labelledby="backup-status-title" className="flex flex-col gap-2 rounded-large bg-surface-container-low p-4" data-backup-level={report.level}>
      <h2 id="backup-status-title" className="flex items-start gap-2 text-title-large">
        <Icon aria-hidden="true" className={cn('mt-0.5 size-6 shrink-0', report.level === 'off' || report.level === 'warning' ? 'text-error' : 'text-primary')} />
        <span>{t(`backup.level.${report.level}`)}</span>
      </h2>
      <p className="text-body-large">{t(`backup.levelText.${report.level}`, { hours: 48 })}</p>
      {report.grace && report.level === 'ok' && <p className="text-body-medium text-on-surface-variant">{t('backup.grace', { hours: 48 })}</p>}
      {report.supervisor === 'off' && <p className="text-body-medium text-on-surface-variant">{t('backup.supervisorOff')}</p>}
    </section>
  );
}

/** One row per part: name, the result of the last backup and the age of the newest complete one. */
function PartsTable({ parts }: { parts: BackupPart[] }) {
  const { t, i18n } = useTranslation();
  const date = (iso: string) => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
  return (
    <section aria-labelledby="backup-parts-title" className="flex flex-col gap-3">
      <h2 id="backup-parts-title" className="text-title-large">
        {t('backup.parts.title')}
      </h2>
      <div className="overflow-x-auto">
        <table className="w-full border-collapse text-start text-body-medium">
          <thead>
            <tr className="border-b border-outline-variant text-label-large text-on-surface-variant">
              <th scope="col" className="py-2 pe-3 text-start">
                {t('backup.parts.part')}
              </th>
              <th scope="col" className="py-2 pe-3 text-start">
                {t('backup.parts.state')}
              </th>
              <th scope="col" className="py-2 text-start">
                {t('backup.parts.age')}
              </th>
            </tr>
          </thead>
          <tbody>
            {parts.map((p) => (
              <tr key={p.part} className="border-b border-outline-variant align-top" data-backup-part={p.part} data-warning={p.warning || undefined}>
                <th scope="row" className="py-2 pe-3 text-start font-normal wrap-anywhere">
                  {p.part === 'core' ? t('backup.parts.core') : p.part}
                </th>
                <td className="py-2 pe-3">
                  <span className={cn('flex items-start gap-1', p.warning && 'text-error')}>
                    {p.warning && <TriangleAlert aria-hidden="true" className="mt-0.5 size-4 shrink-0" />}
                    <span>{stateText(t, p)}</span>
                  </span>
                  {p.last_ok && <span className="block text-body-small text-on-surface-variant">{t('backup.parts.lastOk', { date: date(p.last_ok) })}</span>}
                </td>
                <td className="py-2">{ageText(t, p.age_hours)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {/* The reason of a plain failure is only in the log of the server. */}
      {parts.some((p) => p.result === 'failed' && ['failed', 'other'].includes(runCode(p.code))) && (
        <HelpLink href={helpHref('backup', 'stand')}>{t('backup.parts.reasonHelp')}</HelpLink>
      )}
    </section>
  );
}

/**
 * The copy of the backups off-site (docs/backup.md, "Kopie außer Haus"):
 * when it last worked, why it failed, the target, and for who manages the
 * modules the assistant to set it up, change or switch it off. With the
 * lock file on the server only a note about the lock.
 */
function OffsiteSection({
  offsite,
  canManage,
  hintHidden,
  passwordNote,
  onSetUp,
  onChange,
  onSwitchOff,
}: {
  offsite: BackupOffsite | undefined;
  canManage: boolean;
  hintHidden: boolean;
  passwordNote: boolean;
  onSetUp: () => void;
  onChange: () => void;
  onSwitchOff: () => void;
}) {
  const { t, i18n } = useTranslation();
  const view = offsiteView(offsite, Date.now());
  const date = (iso: string) => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
  const bad = view === 'failed' || view === 'stale';
  const Icon = view === 'off' ? CloudOff : bad ? TriangleAlert : view === 'unknown' ? Info : CloudUpload;
  const lastOk = offsite?.last_ok ?? null;
  const locked = offsite?.locked === true;
  // A core older than K3-ii has no wizard: it does not send "locked".
  const wizard = canManage && !locked && offsite?.locked !== undefined;
  const pending = offsite?.setup?.state === 'pending';
  const target = offsite?.target ?? null;
  return (
    <section
      aria-labelledby="backup-offsite-title"
      className={cn('flex flex-col items-start gap-2 rounded-large p-4', bad ? 'bg-error-container text-on-error-container' : 'bg-surface-container-low')}
      data-offsite={view}
    >
      <h2 id="backup-offsite-title" className="flex items-start gap-2 text-title-large">
        <Icon aria-hidden="true" className={cn('mt-0.5 size-6 shrink-0', !bad && 'text-primary')} />
        <span>{t('backup.offsite.title')}</span>
      </h2>
      {view === 'off' && <p className="text-body-large">{t(wizard ? (hintHidden ? 'backup.offsite.offShort' : 'backup.offsite.offWizard') : locked ? 'backup.offsite.offShort' : 'backup.offsite.off')}</p>}
      {view === 'unknown' && <p className="text-body-large">{t('backup.offsite.unknown')}</p>}
      {view === 'pending' && <p className="text-body-large">{t('backup.offsite.pending')}</p>}
      {view === 'failed' && (
        <p role="alert" className="text-body-large">
          {t('backup.offsite.failed', { reason: t(`backup.offsite.code.${offsiteCode(offsite?.code ?? '')}`) })}
        </p>
      )}
      {lastOk && (view === 'ok' || view === 'stale' || view === 'failed') && (
        <p className={view === 'ok' ? 'text-body-large' : 'text-body-medium'}>
          {t('backup.offsite.lastOk', { ago: agoText(t, Date.now() - Date.parse(lastOk)), date: date(lastOk) })}
        </p>
      )}
      {view === 'stale' && <p className="text-body-large">{t('backup.offsite.stale')}</p>}
      {bad && (
        <p className="text-body-medium">
          {t('backup.offsite.journal')} <code className="font-mono wrap-anywhere">sudo journalctl -u vos-backup-offsite</code>
        </p>
      )}
      {offsite?.configured && target && (
        <p className="text-body-medium wrap-anywhere" data-offsite-target="">
          {t('backup.offsite.target', { host: target.host, count: target.keep_days })}
        </p>
      )}
      <p role="status" className="text-body-medium empty:sr-only" data-offsite-password-note="">
        {passwordNote && !pending && t('backup.offsite.passwordNote')}
      </p>
      {pending && (
        <p role="status" className="text-body-medium">
          {t('backup.offsite.wizard.saving.waiting')}
        </p>
      )}
      {locked && (
        <p className="flex items-start gap-2 text-body-medium" data-offsite-locked="">
          <Lock aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
          <span>{t('backup.offsite.locked')}</span>
        </p>
      )}
      {wizard && !pending && (
        <div className="flex flex-wrap gap-2">
          {offsite?.configured ? (
            <>
              <Button variant="outline" className={wrapButtonClass} onClick={onChange} data-offsite-change="">
                <Pencil aria-hidden="true" />
                {t('backup.offsite.change')}
              </Button>
              <Button variant="outline" className={wrapButtonClass} onClick={onSwitchOff} data-offsite-off="">
                <CloudOff aria-hidden="true" />
                {t('backup.offsite.switchOff')}
              </Button>
            </>
          ) : (
            <Button variant={hintHidden ? 'outline' : 'default'} className={wrapButtonClass} onClick={onSetUp} data-offsite-setup="">
              <CloudUpload aria-hidden="true" />
              {t('backup.offsite.setUp')}
            </Button>
          )}
        </div>
      )}
      <HelpLink href={helpHref('backup-ausser-haus')}>{t(view === 'off' ? 'backup.offsite.setupHelp' : 'backup.offsite.help')}</HelpLink>
    </section>
  );
}

/** The code of a failed copy as the page names it; unknown codes are "failed". */
function offsiteCode(code: string): string {
  return (OFFSITE_CODES as readonly string[]).includes(code) ? code : 'failed';
}

type T = (key: string, options?: Record<string, unknown>) => string;

/** How long ago, from milliseconds. */
function agoText(t: T, ms: number): string {
  const hours = Math.max(0, Math.floor(ms / 3_600_000));
  if (hours < 1) return t('backup.offsite.ago.lessThanHour');
  if (hours < 48) return t('backup.offsite.ago.hours', { count: hours });
  return t('backup.offsite.ago.days', { count: Math.floor(hours / 24) });
}

function stateText(t: T, p: BackupPart): string {
  if (p.result === 'failed') {
    return t('backup.parts.failed', { reason: t(`backup.code.${runCode(p.code)}`) });
  }
  if (p.last_ok) return t('backup.parts.ok');
  return t('backup.parts.none');
}

/** The code of a failed run as the page names it; unknown codes are "other". */
function runCode(code: string): string {
  return (RUN_CODES as readonly string[]).includes(code) ? code : 'other';
}

function ageText(t: T, hours: number | null): string {
  if (hours === null) return '–';
  if (hours < 1) return t('backup.age.lessThanHour');
  if (hours < 48) return t('backup.age.hours', { count: hours });
  return t('backup.age.days', { count: Math.floor(hours / 24) });
}
