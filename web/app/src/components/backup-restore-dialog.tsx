import { useEffect, useId, useRef, useState, type ChangeEvent, type FormEvent, type ReactNode } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { ArrowLeft, ArrowRight, Download, FileUp, History, Info, RefreshCw, ShieldCheck, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ApiError } from '@/lib/auth';
import {
  applyRestore,
  cancelRestore,
  daysSince,
  downloadRestoreLog,
  formatBytes,
  IDENTITY_MAX_BYTES,
  looksLikeIdentity,
  prepareRestore,
  readIdentityFile,
  RESTORE_STEPS,
  restoreCodeKey,
  restoreStepName,
  restoreStepOf,
  resultCodeKey,
  rollbackStep,
  uploadBackup,
  type PrepareSource,
  type RestorePreview,
  type RestoreResult,
  type RestoreStatus,
} from '@/lib/backup-restore';
import { IMPORT_PATH } from '@/lib/club-import';
import { ERASURES_PATH } from '@/lib/erasures';
import { helpHref } from '@/lib/help';
import { goTo } from '@/lib/reload';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { ReauthCancelled } from './reauth-dialog';
import { TextAreaField, TextField } from './text-field';
import { wrapButtonClass } from './wrap-button';
import { SIGN_IN_PATH } from './auth-gate';

type WithReauth = <T>(action: () => Promise<T>) => Promise<T>;

/** The steps a person moves through; the others follow from the state of the server. */
type Step = 'intro' | 'source' | 'identity' | 'preview';
type View = Step | 'upload' | 'checking' | 'progress' | 'result' | 'signIn';

const boxClass = 'flex flex-col gap-2 rounded-large bg-surface-container-low p-4';
const optionClass =
  'flex min-h-12 cursor-pointer items-start gap-3 rounded-small px-3 py-2 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring';
const fileClass =
  'min-h-12 max-w-full text-body-large file:mr-3 file:min-h-12 file:rounded-full file:border file:border-outline file:bg-transparent file:px-6 file:text-label-large file:text-primary';
const progressClass =
  'h-2 w-full appearance-none overflow-hidden rounded-full bg-surface-container-highest [&::-moz-progress-bar]:bg-primary [&::-webkit-progress-bar]:bg-surface-container-highest [&::-webkit-progress-value]:bg-primary';
const linkClass =
  'inline-flex min-h-12 items-center rounded-small underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/** Where a person starts again when the dialog opens on a session of the server. */
function stepOf(status: RestoreStatus): { step: Step; problem: string } {
  const s = status.session;
  switch (s?.state) {
    case 'uploaded':
      return { step: 'identity', problem: s.code };
    case 'ready':
      return { step: 'preview', problem: s.code };
    case 'failed':
      return { step: 'source', problem: s.code };
    default:
      return { step: 'intro', problem: '' };
  }
}

/**
 * The assistant "Restore backup" (docs/backup.md, "Im Browser"): what it
 * does → which backup (on the server or uploaded) → the identity, checked
 * on the server → the preview with a fresh confirmation → the progress
 * until the core is back, then the sign-in. The identity lives only in the
 * state of this component and in the one request that checks the backup.
 * "Later" (onClose) keeps a checked session on the server for up to 60
 * minutes; "Not now" discards it. status, down, lost and signIn come from
 * the page, which asks the server (useRestoreStatus); watchId is the
 * restore the page waits for, set by onApplied.
 */
export function BackupRestoreDialog({
  open,
  status,
  watchId,
  down,
  lost,
  signIn,
  onRefresh,
  onRetry,
  onApplied,
  onAck,
  onClose,
  confirm,
  withReauth,
}: {
  open: boolean;
  status: RestoreStatus;
  watchId: string | null;
  down: boolean;
  lost: boolean;
  signIn: boolean;
  onRefresh: () => Promise<void>;
  onRetry: () => void;
  onApplied: (id: string | null) => void;
  onAck: (id: string) => void;
  onClose: () => void;
  confirm: () => Promise<void>;
  withReauth: WithReauth;
}) {
  const { t, i18n } = useTranslation();
  const ids = { identityFile: useId(), uploadFile: useId(), uploadHint: useId(), sourceError: useId(), legend: useId() };
  const [step, setStep] = useState<Step>('intro');
  const [choice, setChoice] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const [from, setFrom] = useState<PrepareSource | null>(null);
  const [uploading, setUploading] = useState<{ done: number; total: number } | null>(null);
  const [identity, setIdentity] = useState('');
  const [identityError, setIdentityError] = useState('');
  const [clubName, setClubName] = useState('');
  const [clubError, setClubError] = useState('');
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  const upload = useRef<AbortController | null>(null);
  const checking = useRef(false);
  const sawRequested = useRef(false);
  const inFlight = useRef(false);

  const s = status.session;
  const result = watchId && status.result?.id === watchId ? status.result : null;
  const restoring = watchId !== null || status.run !== null || s?.state === 'requested' || s?.state === 'running';
  let view: View = step;
  if (signIn) view = 'signIn';
  else if (result) view = 'result';
  else if (restoring) view = 'progress';
  else if (uploading || s?.state === 'uploading') view = 'upload';
  else if (s?.state === 'preparing') view = 'checking';

  // Opening starts where the session of the server stands.
  useEffect(() => {
    if (!open) return;
    const at = stepOf(status);
    setStep(at.step);
    setProblem(at.problem);
    setFrom(s?.state === 'uploaded' ? { source: 'upload' } : s?.source === 'local' && s.name ? { source: 'local', name: s.name } : null);
    setChoice(s?.source === 'local' && s.name ? `local:${s.name}` : '');
    // Only when it opens; afterwards the effects below follow the server.
  }, [open]);

  // The check ended: on to the preview, or back with the reason.
  const sessionKey = `${s?.id ?? ''}:${s?.state ?? ''}:${s?.code ?? ''}`;
  useEffect(() => {
    if (s?.state === 'preparing') {
      checking.current = true;
      return;
    }
    if (!checking.current) return;
    checking.current = false;
    if (s?.state === 'ready') {
      setProblem('');
      setStep('preview');
    } else if (s?.state === 'uploaded') {
      setProblem(s.code);
      setStep('identity');
    } else {
      // A wrong identity for a backup of the server: the choice stays, the identity is asked again.
      const code = s?.code || 'not_found';
      setProblem(code);
      setStep(from?.source === 'local' && (code === 'no_identity_match' || code === 'invalid_identity') ? 'identity' : 'source');
    }
  }, [sessionKey]);

  // Nobody took the order (no vos-upgrade on this server): back to the preview.
  useEffect(() => {
    if (!watchId) return;
    if (s?.id === watchId && (s.state === 'requested' || s.state === 'running')) sawRequested.current = true;
    if (sawRequested.current && s?.id === watchId && s.state === 'ready' && s.code === 'not_taken') {
      sawRequested.current = false;
      onApplied(null);
      setProblem('not_taken');
      setStep('preview');
    }
  }, [sessionKey, watchId]);

  function reset() {
    upload.current?.abort();
    setStep('intro');
    setChoice('');
    setFile(null);
    setFrom(null);
    setUploading(null);
    setIdentity('');
    setIdentityError('');
    setClubName('');
    setClubError('');
    setProblem('');
  }

  /** "Later": the session stays on the server; the identity goes with the state. */
  function later() {
    if (view === 'upload' || inFlight.current) return;
    setIdentity('');
    onClose();
  }

  /** "Not now": the session and all its plain text on the server go. */
  async function discard() {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    try {
      if (s && s.state !== 'requested' && s.state !== 'running') await cancelRestore();
    } catch {
      // The server ends an idle session after 60 minutes anyway.
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
    reset();
    onClose();
    void onRefresh();
  }

  /** Back to the choice of the backup: a session of the server goes first. */
  async function toSource() {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    try {
      if (s && s.state !== 'failed') await cancelRestore();
      setProblem('');
      setIdentity('');
      setIdentityError('');
      setClubName('');
      setClubError('');
      setStep('source');
    } catch (err) {
      setProblem(errCode(err));
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
    await onRefresh();
  }

  async function next(e: FormEvent) {
    e.preventDefault();
    setProblem('');
    if (choice.startsWith('local:')) {
      setFrom({ source: 'local', name: choice.slice('local:'.length) });
      setStep('identity');
      return;
    }
    if (choice !== 'upload') {
      setProblem('noChoice');
      return;
    }
    if (!file) {
      setProblem('noFile');
      return;
    }
    if (status.upload_max > 0 && file.size > status.upload_max) {
      setProblem('too_large');
      return;
    }
    if (inFlight.current) return;
    inFlight.current = true;
    const controller = new AbortController();
    upload.current = controller;
    setUploading({ done: 0, total: file.size });
    try {
      await uploadBackup(file, (done, total) => setUploading({ done, total }), controller.signal);
      setFrom({ source: 'upload' });
      setStep('identity');
    } catch (err) {
      if (!controller.signal.aborted) setProblem(errCode(err));
    } finally {
      upload.current = null;
      inFlight.current = false;
      setUploading(null);
    }
    await onRefresh();
  }

  async function stopUpload() {
    upload.current?.abort();
    try {
      await cancelRestore();
    } catch {
      // Nothing arrived, or the server removes the rest itself.
    }
    await onRefresh();
  }

  async function readFile(e: ChangeEvent<HTMLInputElement>) {
    const f = e.target.files?.[0];
    // The file input keeps no copy of the identity.
    e.target.value = '';
    if (!f) return;
    try {
      setIdentity(await readIdentityFile(f));
      setIdentityError('');
    } catch {
      setIdentityError(t('backup.restore.identity.fileTooLarge'));
    }
  }

  async function check(e: FormEvent) {
    e.preventDefault();
    const text = identity.trim();
    if (!text) {
      setIdentityError(t('backup.restore.identity.empty'));
      return;
    }
    if (!looksLikeIdentity(text) || text.length > IDENTITY_MAX_BYTES) {
      setIdentityError(t('backup.restore.identity.notIdentity'));
      return;
    }
    if (!from || inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setIdentityError('');
    setProblem('');
    checking.current = true;
    try {
      await prepareRestore(from, text);
    } catch (err) {
      checking.current = false;
      setProblem(errCode(err));
    } finally {
      // Sent once; the page keeps no copy.
      setIdentity('');
      inFlight.current = false;
      setBusy(false);
    }
    await onRefresh();
  }

  async function apply(e: FormEvent) {
    e.preventDefault();
    const p = s?.preview;
    if (!s || !p || !p.can_sign_in || inFlight.current) return;
    if (p.club_name_required && !clubName.trim()) {
      setClubError(t('backup.restore.preview.clubName.empty'));
      return;
    }
    inFlight.current = true;
    setBusy(true);
    setProblem('');
    setClubError('');
    try {
      // Always a fresh confirmation, even within the window of an earlier one.
      await confirm();
      await withReauth(() => applyRestore(s.id, p.club_name_required ? clubName.trim() : undefined));
      sawRequested.current = false;
      onApplied(s.id);
    } catch (err) {
      if (err instanceof ReauthCancelled) return;
      const code = errCode(err);
      if (code === 'club_name_mismatch') setClubError(t('backup.restore.preview.clubName.wrong'));
      else setProblem(code);
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
    await onRefresh();
  }

  const date = (iso: string) => {
    const d = new Date(iso);
    return Number.isNaN(d.getTime()) ? iso : new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }).format(d);
  };
  const problemText = problem ? (problem === 'noChoice' || problem === 'noFile' ? t(`backup.restore.source.${problem}`) : t(restoreCodeKey(problem))) : '';
  const problemBox = (
    <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-restore-problem={problem || undefined}>
      {problemText}
    </div>
  );
  const notNow = (
    <Button type="button" variant="ghost" className={wrapButtonClass} onClick={() => void discard()} aria-disabled={busy || undefined} data-restore-not-now="">
      {t('backup.restore.notNow')}
    </Button>
  );
  const laterButton = (
    <Button type="button" variant="ghost" className={wrapButtonClass} onClick={later} aria-disabled={busy || undefined} data-restore-later="">
      {t('backup.restore.later')}
    </Button>
  );
  const buttons = (children: ReactNode) => <div className="flex flex-wrap justify-end gap-2">{children}</div>;

  return (
    <Dialog open={open} title={t(`backup.restore.title.${view}`)} onClose={view === 'progress' || view === 'result' ? onClose : later} step={view}>
      <div className="flex flex-col gap-4" data-restore-view={view}>
        {view === 'intro' && (
          <>
            <p className="text-body-medium">{t('backup.restore.intro.text')}</p>
            <ul className="flex list-disc flex-col gap-1 ps-5 text-body-medium">
              <li>{t('backup.restore.intro.point.replace')}</li>
              <li>{t('backup.restore.intro.point.signIn')}</li>
              <li>{t('backup.restore.intro.point.erasures')}</li>
              <li>{t('backup.restore.intro.point.modules')}</li>
              <li>{t('backup.restore.intro.point.rollback')}</li>
            </ul>
            <p className="text-body-medium" data-restore-import="">
              {t('backup.restore.intro.import')}{' '}
              <Link to={IMPORT_PATH} className={linkClass}>
                {t('backup.restore.intro.importLink')}
              </Link>
            </p>
            <HelpLink href={helpHref('backup')}>{t('backup.restore.help')}</HelpLink>
            {buttons(
              <>
                {notNow}
                {laterButton}
                <Button type="button" className={wrapButtonClass} onClick={() => setStep('source')}>
                  {t('backup.restore.next')}
                  <ArrowRight aria-hidden="true" />
                </Button>
              </>,
            )}
          </>
        )}

        {view === 'source' && (
          <form noValidate onSubmit={(e) => void next(e)} className="flex flex-col gap-4">
            <p className="text-body-medium">{t('backup.restore.source.text')}</p>
            <fieldset className="flex flex-col gap-1" aria-describedby={problem ? ids.sourceError : undefined}>
              <legend className="mb-1 text-title-small text-on-surface-variant">{t('backup.restore.source.local')}</legend>
              {status.backups.length === 0 && (
                <p className="px-3 text-body-medium text-on-surface-variant" data-restore-no-backups="">
                  {t('backup.restore.source.none')}
                </p>
              )}
              {status.backups.map((b) => (
                <label key={b.name} className={optionClass} data-restore-backup={b.name}>
                  <input
                    type="radio"
                    name="restore-source"
                    checked={choice === `local:${b.name}`}
                    onChange={() => setChoice(`local:${b.name}`)}
                    className="mt-1 size-5 shrink-0 accent-primary"
                  />
                  <span className="flex flex-col">
                    <span>{date(b.created_at)}</span>
                    <span className="text-body-small text-on-surface-variant">
                      {formatBytes(b.size, i18n.language)}
                      {b.checksum && ` · ${t('backup.restore.source.checksum')}`}
                    </span>
                  </span>
                </label>
              ))}
              <label className={cn(optionClass, 'mt-2')} data-restore-upload-option="">
                <input type="radio" name="restore-source" checked={choice === 'upload'} onChange={() => setChoice('upload')} className="mt-1 size-5 shrink-0 accent-primary" />
                <span>{t('backup.restore.source.upload')}</span>
              </label>
            </fieldset>
            {choice === 'upload' && (
              <div className="flex flex-col gap-2 ps-3">
                <label htmlFor={ids.uploadFile} className="text-title-small text-on-surface-variant">
                  {t('backup.restore.source.file')}
                </label>
                <input
                  id={ids.uploadFile}
                  type="file"
                  name="vos-restore-backup"
                  accept=".age"
                  onChange={(e) => {
                    setFile(e.target.files?.[0] ?? null);
                    setProblem('');
                  }}
                  aria-describedby={ids.uploadHint}
                  className={fileClass}
                  data-restore-file=""
                />
                <p id={ids.uploadHint} className="text-body-medium text-on-surface-variant">
                  {t('backup.restore.source.fileHint', { size: formatBytes(status.upload_max, i18n.language) })}
                </p>
              </div>
            )}
            <p className="text-body-medium text-on-surface-variant">{t('backup.restore.source.offsite')}</p>
            <div id={ids.sourceError}>{problemBox}</div>
            {buttons(
              <>
                {notNow}
                {laterButton}
                <Button type="button" variant="ghost" className={wrapButtonClass} onClick={() => setStep('intro')}>
                  <ArrowLeft aria-hidden="true" />
                  {t('backup.restore.back')}
                </Button>
                <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined} data-restore-next="">
                  {choice === 'upload' ? <FileUp aria-hidden="true" /> : null}
                  {t(choice === 'upload' ? 'backup.restore.source.send' : 'backup.restore.next')}
                  {choice === 'upload' ? null : <ArrowRight aria-hidden="true" />}
                </Button>
              </>,
            )}
          </form>
        )}

        {view === 'upload' && (
          <>
            <Bar
              done={uploading?.done ?? s?.progress.done ?? 0}
              total={uploading?.total ?? s?.progress.total ?? 0}
              text={(done, total) => t('backup.restore.upload.progress', { done, total })}
              label={t('backup.restore.upload.label')}
            />
            <p className="text-body-medium text-on-surface-variant">{t(uploading ? 'backup.restore.upload.keepOpen' : 'backup.restore.upload.elsewhere')}</p>
            {buttons(
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => void stopUpload()} data-restore-stop="">
                {t('backup.restore.cancel')}
              </Button>,
            )}
          </>
        )}

        {view === 'identity' && (
          <form noValidate onSubmit={(e) => void check(e)} className="flex flex-col gap-4">
            <p className="text-body-medium">{t('backup.restore.identity.text')}</p>
            <TextAreaField
              label={t('backup.restore.identity.label')}
              hint={t('backup.restore.identity.hint')}
              error={identityError || undefined}
              name="restore-identity"
              autoComplete="off"
              autoCapitalize="none"
              autoCorrect="off"
              spellCheck={false}
              rows={3}
              className="font-mono"
              value={identity}
              onChange={(e) => setIdentity(e.target.value)}
              data-restore-identity=""
            />
            <div className="flex flex-col gap-1">
              <label htmlFor={ids.identityFile} className="text-title-small text-on-surface-variant">
                {t('backup.restore.identity.file')}
              </label>
              <input id={ids.identityFile} type="file" accept=".txt,text/plain" onChange={(e) => void readFile(e)} className={fileClass} data-restore-identity-file="" />
            </div>
            {problemBox}
            {buttons(
              <>
                {notNow}
                {laterButton}
                <Button type="button" variant="ghost" className={wrapButtonClass} onClick={() => void toSource()} aria-disabled={busy || undefined}>
                  <ArrowLeft aria-hidden="true" />
                  {t('backup.restore.back')}
                </Button>
                <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined} data-restore-check="">
                  <ShieldCheck aria-hidden="true" />
                  {t('backup.restore.identity.check')}
                </Button>
              </>,
            )}
          </form>
        )}

        {view === 'checking' && (
          <>
            <p className="text-body-medium">{t('backup.restore.checking.text')}</p>
            <Bar
              done={s?.progress.done ?? 0}
              total={s?.progress.total ?? 0}
              text={(done, total) => t('backup.restore.checking.progress', { done, total })}
              label={t('backup.restore.checking.label')}
            />
            <p className="text-body-medium text-on-surface-variant">{t('backup.restore.checking.later')}</p>
            {buttons(
              <>
                {notNow}
                {laterButton}
              </>,
            )}
          </>
        )}

        {view === 'preview' && s?.preview && (
          <PreviewStep
            preview={s.preview}
            available={status.available}
            date={date}
            clubName={clubName}
            clubError={clubError}
            onClubName={(v) => {
              setClubName(v);
              setClubError('');
            }}
            onSubmit={(e) => void apply(e)}
            problem={problemBox}
            buttons={buttons(
              <>
                {notNow}
                {laterButton}
                <Button type="button" variant="ghost" className={wrapButtonClass} onClick={() => void toSource()} aria-disabled={busy || undefined}>
                  <ArrowLeft aria-hidden="true" />
                  {t('backup.restore.back')}
                </Button>
                <Button type="submit" className={wrapButtonClass} aria-disabled={busy || !s.preview.can_sign_in || undefined} data-restore-apply="">
                  <History aria-hidden="true" />
                  {t('backup.restore.preview.apply')}
                </Button>
              </>,
            )}
          />
        )}
        {view === 'preview' && !s?.preview && (
          <>
            {problem ? problemBox : <p className="text-body-medium text-error">{t('backup.restore.code.not_found')}</p>}
            {buttons(
              <Button type="button" className={wrapButtonClass} onClick={() => void toSource()}>
                <ArrowLeft aria-hidden="true" />
                {t('backup.restore.back')}
              </Button>,
            )}
          </>
        )}

        {view === 'progress' && (
          <>
            <RestoreProgress status={status} down={down} lost={lost} onRetry={onRetry} />
            {buttons(
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={onClose}>
                {t('backup.restore.close')}
              </Button>,
            )}
          </>
        )}

        {view === 'result' && result && (
          <RestoreResultCard
            result={result}
            onAck={() => {
              onAck(result.id);
              reset();
              onClose();
            }}
          />
        )}

        {view === 'signIn' && (
          <>
            <p role="status" className="text-body-large" data-restore-sign-in="">
              {t('backup.restore.progress.signIn')}
            </p>
            {buttons(
              <Button type="button" className={wrapButtonClass} onClick={() => goTo(SIGN_IN_PATH)}>
                {t('backup.restore.progress.toSignIn')}
              </Button>,
            )}
          </>
        )}
      </div>
    </Dialog>
  );
}

function errCode(err: unknown): string {
  if (!(err instanceof ApiError)) return 'other';
  if (err.status === 0 || err.code === 'network') return 'network';
  return err.code;
}

/** A bar with done of total bytes; total 0 shows no bar. */
function Bar({ done, total, text, label }: { done: number; total: number; text: (done: string, total: string) => string; label: string }) {
  const { i18n } = useTranslation();
  return (
    <div className="flex flex-col gap-2" data-restore-bar="">
      <p role="status" className="text-body-large">
        {text(formatBytes(done, i18n.language), formatBytes(total, i18n.language))}
      </p>
      {total > 0 && <progress className={progressClass} max={total} value={Math.min(done, total)} aria-label={label} />}
    </div>
  );
}

/**
 * "What happens": the date and age of the backup, the versions, the club
 * and the numbers, the warning that everything since is replaced, the
 * backup before, the own account and, for a backup of another
 * installation, the name of the club to type.
 */
function PreviewStep({
  preview: p,
  available,
  date,
  clubName,
  clubError,
  onClubName,
  onSubmit,
  problem,
  buttons,
}: {
  preview: RestorePreview;
  available: boolean;
  date: (iso: string) => string;
  clubName: string;
  clubError: string;
  onClubName: (v: string) => void;
  onSubmit: (e: FormEvent) => void;
  problem: ReactNode;
  buttons: ReactNode;
}) {
  const { t } = useTranslation();
  const days = daysSince(p.created_at, Date.now());
  const ago = days === 0 ? t('backup.restore.preview.today') : t('backup.restore.preview.daysAgo', { count: days });
  return (
    <form noValidate onSubmit={onSubmit} className="flex flex-col gap-4" data-restore-preview="">
      <dl className="grid grid-cols-1 gap-x-4 gap-y-1 text-body-medium medium:grid-cols-[auto_1fr]">
        <dt className="text-on-surface-variant">{t('backup.restore.preview.created')}</dt>
        <dd data-restore-created="">{t('backup.restore.preview.createdValue', { date: date(p.created_at), ago })}</dd>
        <dt className="text-on-surface-variant">{t('backup.restore.preview.versions')}</dt>
        <dd className="wrap-anywhere" data-restore-versions="">
          {t('backup.restore.preview.versionsValue', {
            backup: p.program_version,
            schema: p.schema_version,
            current: p.current_program_version,
            currentSchema: p.current_schema_version,
          })}
        </dd>
        {p.club_name && (
          <>
            <dt className="text-on-surface-variant">{t('backup.restore.preview.club')}</dt>
            <dd className="wrap-anywhere">{p.club_name}</dd>
          </>
        )}
        <dt className="text-on-surface-variant">{t('backup.restore.preview.contents')}</dt>
        <dd data-restore-counts="">
          {[
            t('backup.restore.preview.members', { count: p.members }),
            t('backup.restore.preview.accounts', { count: p.accounts }),
            t('backup.restore.preview.documents', { count: p.inbox_documents }),
          ].join(', ')}
        </dd>
      </dl>
      <div className="flex items-start gap-2 rounded-medium bg-error-container p-3 text-on-error-container" data-restore-warning="">
        <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        <div className="flex flex-col gap-1">
          <p className="text-body-medium font-medium">{t('backup.restore.preview.replace', { date: date(p.created_at) })}</p>
          <p className="text-body-medium">{t('backup.restore.preview.replaceText')}</p>
        </div>
      </div>
      <ul className="flex list-disc flex-col gap-1 ps-5 text-body-medium">
        <li data-restore-pre-backup={p.pre_backup}>{t(p.pre_backup === 'ok' ? 'backup.restore.preview.preBackupOk' : 'backup.restore.preview.preBackupOff')}</li>
        <li>{t('backup.restore.preview.rollback')}</li>
        {p.can_sign_in && <li data-restore-you={p.you_exist ? 'yes' : 'no'}>{t(p.you_exist ? 'backup.restore.preview.youExist' : 'backup.restore.preview.youMissing')}</li>}
        {!p.same_installation && <li data-restore-other="">{t('backup.restore.preview.otherInstallation')}</li>}
      </ul>
      {!p.can_sign_in && (
        <p className="flex items-start gap-2 text-body-medium text-error" data-restore-nobody="">
          <TriangleAlert aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
          <span>{t('backup.restore.code.nobody_can_sign_in')}</span>
        </p>
      )}
      {!available && (
        <p className="flex items-start gap-2 text-body-medium" data-restore-unavailable="">
          <Info aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-primary" />
          <span>{t('backup.restore.preview.unavailable')}</span>
        </p>
      )}
      {p.club_name_required && p.can_sign_in && (
        <TextField
          label={t('backup.restore.preview.clubName.label')}
          hint={t('backup.restore.preview.clubName.hint', { name: p.club_name })}
          error={clubError || undefined}
          name="restore-club-name"
          autoComplete="off"
          spellCheck={false}
          value={clubName}
          onChange={(e) => onClubName(e.target.value)}
          data-restore-club-name=""
        />
      )}
      {problem}
      {buttons}
    </form>
  );
}

/**
 * The progress of a restore: the order handed over, backup before,
 * stopping, replacing the data, starting and checking. down: the core does
 * not answer, as while it restarts; lost: for RESTORE_RESTART_MS.
 */
export function RestoreProgress({ status, down, lost, onRetry }: { status: RestoreStatus; down: boolean; lost: boolean; onRetry: () => void }) {
  const { t } = useTranslation();
  const title = useId();
  const last = useRef(-1);
  if (status.run) last.current = restoreStepOf(status.run);
  const at = last.current;
  const rollingBack = status.run?.phase === 'rolling_back';
  const skipBackup = status.pre_backup !== 'ok';
  const text = lost
    ? 'backup.restore.progress.lost'
    : down
      ? 'backup.restore.progress.restarting'
      : rollingBack
        ? 'backup.restore.progress.rollingBack'
        : status.run
          ? 'backup.restore.progress.running'
          : 'backup.restore.progress.waiting';
  return (
    <>
      <section className={boxClass} data-restore-progress={lost ? 'lost' : down ? 'restarting' : rollingBack ? 'rolling_back' : status.run ? 'running' : 'waiting'}>
        <p role="status" className={cn('text-body-large', lost && 'text-error')}>
          {t(text)}
        </p>
        {lost && (
          <>
            <code className="font-mono text-body-medium wrap-anywhere">sudo journalctl -u vos-core-restore</code>
            <div className="flex max-w-full flex-wrap gap-2">
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={onRetry}>
                <RefreshCw aria-hidden="true" />
                {t('backup.restore.progress.retry')}
              </Button>
            </div>
          </>
        )}
        <p className="text-body-small text-on-surface-variant">{t('backup.restore.progress.keepsRunning')}</p>
      </section>
      <section aria-labelledby={title} className="flex flex-col gap-2">
        <h3 id={title} className="text-title-small">
          {t('backup.restore.progress.listTitle')}
        </h3>
        <ol aria-labelledby={title} className="flex list-decimal flex-col gap-1 ps-6 text-body-large" data-restore-steps="">
          {RESTORE_STEPS.map((step, i) => {
            const state = step === 'pre_backup' && skipBackup ? 'skipped' : i < at ? 'done' : i === at ? 'current' : 'pending';
            return (
              <li key={step} data-step={step} data-state={state} aria-current={state === 'current' ? 'step' : undefined}>
                <span className={state === 'current' ? 'font-medium' : undefined}>{t(`backup.restore.steps.${step}`)}</span>
                {': '}
                <span className="text-on-surface-variant">{t(`backup.restore.stepState.${state}`)}</span>
              </li>
            );
          })}
        </ol>
      </section>
    </>
  );
}

const TONES = {
  ok: { card: 'bg-surface-container-low', text: '', border: '' },
  calm: { card: 'bg-tertiary-container text-on-tertiary-container', text: 'text-on-tertiary-container', border: 'border-on-tertiary-container hover:bg-on-tertiary-container/8' },
  error: { card: 'bg-error-container text-on-error-container', text: 'text-on-error-container', border: 'border-on-error-container hover:bg-on-error-container/8' },
} as const;

/**
 * The end of a restore: restored, refused (nothing changed), rolled back
 * or a failed rollback, with the reason, the erasures carried out again,
 * the log to unfold and download, and "Got it" (onAck).
 */
export function RestoreResultCard({ result, onAck, headingLevel = 3 }: { result: RestoreResult; onAck: () => void; headingLevel?: 2 | 3 }) {
  const { t } = useTranslation();
  const title = useId();
  const o = result.outcome;
  const tone = TONES[o === 'restored' ? 'ok' : o === 'refused' ? 'calm' : 'error'];
  const Icon = o === 'restored' ? ShieldCheck : o === 'refused' ? Info : TriangleAlert;
  const step = restoreStepName(result.step);
  const rbStep = rollbackStep(result.code);
  const Heading = headingLevel === 2 ? 'h2' : 'h3';
  return (
    <section aria-labelledby={title} className={cn('flex flex-col gap-3 rounded-large p-4', tone.card)} data-restore-result={o} data-code={result.code}>
      <Heading id={title} className="flex items-start gap-2 text-title-medium">
        <Icon aria-hidden="true" className={cn('mt-0.5 size-5 shrink-0', o === 'restored' && 'text-primary')} />
        <span>{t(`backup.restore.outcome.${o}.title`)}</span>
      </Heading>
      <p className="text-body-large">{t(`backup.restore.outcome.${o}.text`)}</p>
      {o !== 'restored' && result.code && (
        <p className="text-body-large" data-restore-reason="">
          {t('backup.restore.reason', { reason: t(resultCodeKey(result.code), { step: rbStep && t(`backup.restore.rollbackSteps.${rbStep}`) }) })}
          {step && ` ${t('backup.restore.atStep', { step: t(`backup.restore.steps.${step}`) })}`}
        </p>
      )}
      {result.replays >= 0 && (o === 'restored' || o === 'rolled_back') && (
        <div className="flex flex-col gap-1" data-restore-erasures="">
          <p className="text-body-medium">{result.replays > 0 ? t('backup.restore.replays', { count: result.replays }) : t('backup.restore.noReplays')}</p>
          {result.replays > 0 && (
            <p className="text-body-medium">
              <Link to={ERASURES_PATH} className={cn(linkClass, tone.text)}>
                {t('backup.restore.toErasures')}
              </Link>
            </p>
          )}
        </div>
      )}
      {result.log ? (
        <details className="flex flex-col gap-2" data-restore-log="">
          <summary className="min-h-12 cursor-pointer rounded-small py-3 text-label-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring">
            {t('backup.restore.log.show')}
          </summary>
          <pre
            // Focusable and named, so the log scrolls with the keyboard.
            tabIndex={0}
            role="region"
            aria-label={t('backup.restore.log.label')}
            className="mt-2 max-h-96 overflow-auto rounded-medium bg-surface p-3 font-mono text-body-small whitespace-pre text-on-surface"
          >
            {result.log}
          </pre>
        </details>
      ) : (
        o !== 'restored' && <p className="text-body-medium">{t('backup.restore.log.none')}</p>
      )}
      <HelpLink href={helpHref('backup')} className={tone.text || undefined}>
        {t('backup.restore.help')}
      </HelpLink>
      <div className="flex max-w-full flex-wrap gap-2">
        {result.log && (
          <Button type="button" variant="outline" className={cn(wrapButtonClass, tone.border, tone.text)} onClick={() => downloadRestoreLog(result.id, result.log)} data-restore-log-download="">
            <Download aria-hidden="true" />
            {t('backup.restore.log.download')}
          </Button>
        )}
        <Button type="button" className={wrapButtonClass} onClick={onAck} data-restore-ack="">
          {t('backup.restore.ack')}
        </Button>
      </div>
    </section>
  );
}
