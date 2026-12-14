import { useEffect, useId, useRef, useState, type ChangeEvent, type FormEvent, type ReactNode, type Ref } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import { ArrowLeft, ArrowRight, FileUp, History, Info, Monitor, ShieldCheck, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { ApiError } from '@/lib/auth';
import {
  applyRestore,
  cancelRestore,
  daysSince,
  formatBytes,
  IDENTITY_MAX_BYTES,
  looksLikeIdentity,
  prepareRestore,
  readIdentityFile,
  restoreCodeKey,
  uploadBackup,
  versionVerdict,
  type PrepareSource,
  type RestorePreview,
  type RestoreStatus,
} from '@/lib/backup-restore';
import { IMPORT_PATH } from '@/lib/club-import';
import { helpHref } from '@/lib/help';
import { goTo } from '@/lib/reload';
import { SIGN_IN_PATH } from './auth-gate';
import { Bar, RestoreProgress, RestoreResultCard } from './backup-restore-result';
import { Dialog } from './dialog';
import { BlockedHint } from './hint';
import { HelpLink } from './help-link';
import { ReauthCancelled } from './reauth-dialog';
import { TextAreaField, TextField } from './text-field';
import { wrapButtonClass } from './wrap-button';

type WithReauth = <T>(action: () => Promise<T>) => Promise<T>;

/** The steps a person moves through; the others follow from the state of the server. */
type Step = 'intro' | 'source' | 'identity' | 'preview';
type View = Step | 'upload' | 'checking' | 'progress' | 'result' | 'signIn';

const optionClass =
  'flex min-h-12 cursor-pointer items-start gap-3 rounded-small px-3 py-2 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring';
const fileClass =
  'min-h-12 max-w-full text-body-large file:mr-3 file:min-h-12 file:rounded-full file:border file:border-outline file:bg-transparent file:px-6 file:text-label-large file:text-primary';
const linkClass =
  'inline-flex min-h-12 items-center rounded-small underline underline-offset-4 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring';

/** Codes whose text points to a help page with the way out. */
const HELP_FOR: Record<string, { href: string; label: string }> = {
  schema_too_new: { href: helpHref('kern-update'), label: 'backup.restore.code.schemaHelp' },
  other_installation: { href: helpHref('backup-wiederherstellen', 'probleme'), label: 'backup.restore.code.otherHelp' },
};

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
 * restore the page waits for, set by onApplied. blocked: on a phone, only
 * the progress and the result stay; the steps that change something say
 * they need a computer.
 */
export function BackupRestoreDialog({
  open,
  status,
  watchId,
  down,
  lost,
  signIn,
  blocked,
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
  blocked: boolean;
  onRefresh: () => Promise<void>;
  onRetry: () => void;
  onApplied: (id: string | null) => void;
  onAck: (id: string) => void;
  onClose: () => void;
  confirm: () => Promise<void>;
  withReauth: WithReauth;
}) {
  const { t, i18n } = useTranslation();
  const ids = { identityFile: useId(), uploadFile: useId(), uploadHint: useId(), sourceError: useId(), nobody: useId() };
  const [step, setStep] = useState<Step>('intro');
  const [choice, setChoice] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const [from, setFrom] = useState<PrepareSource | null>(null);
  const [uploading, setUploading] = useState<{ done: number; total: number } | null>(null);
  const [uploadNote, setUploadNote] = useState(false);
  const [identity, setIdentity] = useState('');
  const [identityError, setIdentityError] = useState('');
  const [clubName, setClubName] = useState('');
  const [clubError, setClubError] = useState('');
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  const upload = useRef<AbortController | null>(null);
  const stopButton = useRef<HTMLButtonElement>(null);
  const signInButton = useRef<HTMLButtonElement>(null);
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

  // After the step's heading (Dialog): nothing goes on without the sign-in.
  useEffect(() => {
    if (open && view === 'signIn') signInButton.current?.focus();
  }, [open, view]);

  // Leaving the page ends an upload nobody follows any more; the server then drops what came.
  useEffect(() => () => upload.current?.abort(), []);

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

  // The check ended: on to the preview, or back with the reason. Each
  // answer of the server is a new object: the same refusal twice in a
  // row (an upload stays "uploaded" with the same code) still shows.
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
      setProblem(s.code || 'other');
      setStep('identity');
    } else {
      // A wrong identity for a backup of the server: the choice stays, the identity is asked again.
      const code = s?.code || 'not_found';
      setProblem(code);
      setStep(from?.source === 'local' && (code === 'no_identity_match' || code === 'invalid_identity') ? 'identity' : 'source');
    }
  }, [status]);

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
  }, [status, watchId]);

  function reset() {
    upload.current?.abort();
    setStep('intro');
    setChoice('');
    setFile(null);
    setFrom(null);
    setUploading(null);
    setUploadNote(false);
    setIdentity('');
    setIdentityError('');
    setClubName('');
    setClubError('');
    setProblem('');
  }

  /** "Later": the session stays on the server; the identity goes with the state. */
  function later() {
    if (view === 'upload') {
      // Closing would end the upload: say so and offer the way out.
      setUploadNote(true);
      stopButton.current?.focus();
      return;
    }
    if (inFlight.current) return;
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
    setUploadNote(false);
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
      setUploadNote(false);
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
  const ago = (iso: string) => {
    const days = daysSince(iso, Date.now());
    return days === 0 ? t('backup.restore.preview.today') : t('backup.restore.preview.daysAgo', { count: days });
  };
  const problemText = problem ? (problem === 'noChoice' || problem === 'noFile' ? t(`backup.restore.source.${problem}`) : t(restoreCodeKey(problem))) : '';
  const help = HELP_FOR[problem];
  // Always in the DOM, so the text is announced when it comes; empty it takes no room.
  const problemBox = (
    <div className="flex flex-col gap-1 empty:sr-only">
      <p role="alert" className="text-body-medium text-error empty:sr-only" data-restore-problem={problem || undefined}>
        {problemText}
      </p>
      {help && <HelpLink href={help.href}>{t(help.label)}</HelpLink>}
    </div>
  );
  const sending = (
    <p role="status" className="sr-only" data-restore-busy="">
      {busy ? t('backup.restore.sending') : ''}
    </p>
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
  // On a phone the steps that change something wait for a computer.
  const phoneStop = blocked && (view === 'intro' || view === 'source' || view === 'identity' || view === 'preview' || view === 'upload' || view === 'checking');

  return (
    <Dialog open={open} title={t(`backup.restore.title.${view}`)} onClose={view === 'progress' || view === 'result' ? onClose : later} step={view}>
      <div className="flex flex-col gap-4" data-restore-view={view}>
        {phoneStop && (
          <>
            <p className="flex items-start gap-2 text-body-large" data-restore-desktop-only="">
              <Monitor aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-primary" />
              <span>{t('backup.restore.desktopOnly')}</span>
            </p>
            <HelpLink href={helpHref('am-computer')}>{t('desktopOnly.help')}</HelpLink>
            {buttons(laterButton)}
          </>
        )}

        {!phoneStop && view === 'intro' && (
          <>
            <p className="text-body-medium">{t('backup.restore.intro.text')}</p>
            <ul className="flex list-disc flex-col gap-1 ps-5 text-body-medium">
              <li>{t('backup.restore.intro.point.replace')}</li>
              <li>{t('backup.restore.intro.point.signIn')}</li>
              <li>{t('backup.restore.intro.point.modules')}</li>
              <li>{t('backup.restore.intro.point.rollback')}</li>
            </ul>
            <p className="text-body-medium" data-restore-import="">
              {t('backup.restore.intro.import')}{' '}
              <Link to={IMPORT_PATH} className={linkClass}>
                {t('backup.restore.intro.importLink')}
              </Link>
            </p>
            <HelpLink href={helpHref('backup-wiederherstellen')}>{t('backup.restore.help')}</HelpLink>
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

        {!phoneStop && view === 'source' && (
          <form noValidate onSubmit={(e) => void next(e)} className="flex flex-col gap-4">
            <p className="text-body-medium">{t('backup.restore.source.text')}</p>
            <fieldset className="flex flex-col gap-1" aria-describedby={problem ? ids.sourceError : undefined}>
              <legend className="mb-1 text-title-small text-on-surface-variant">{t('backup.restore.source.local')}</legend>
              {status.backups.length === 0 && (
                <p className="px-3 text-body-medium text-on-surface-variant" data-restore-no-backups="">
                  {t('backup.restore.source.none')}
                </p>
              )}
              {status.backups.map((b, i) => (
                <label key={b.name} className={optionClass} data-restore-backup={b.name}>
                  <input
                    type="radio"
                    name="restore-source"
                    checked={choice === `local:${b.name}`}
                    onChange={() => setChoice(`local:${b.name}`)}
                    className="mt-1 size-5 shrink-0 accent-primary"
                  />
                  <span className="flex flex-col">
                    <span>
                      {date(b.created_at)}
                      {i === 0 && <span className="ms-2 text-label-large text-primary">{t('backup.restore.source.newest')}</span>}
                    </span>
                    <span className="text-body-small text-on-surface-variant">
                      {ago(b.created_at)} · {formatBytes(b.size, i18n.language)}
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

        {!phoneStop && view === 'upload' && (
          <>
            <Bar
              done={uploading?.done ?? s?.progress.done ?? 0}
              total={uploading?.total ?? s?.progress.total ?? 0}
              text={(done, total) => t('backup.restore.upload.progress', { done, total })}
              percentText={(percent) => t('backup.restore.upload.percent', { percent })}
              label={t('backup.restore.upload.label')}
            />
            <p className="text-body-medium text-on-surface-variant">{t(uploading ? 'backup.restore.upload.keepOpen' : 'backup.restore.upload.elsewhere')}</p>
            <p role="status" className="text-body-medium empty:sr-only" data-restore-upload-note="">
              {uploadNote ? t('backup.restore.upload.closeNote') : ''}
            </p>
            {buttons(
              <Button ref={stopButton} type="button" variant="outline" className={wrapButtonClass} onClick={() => void stopUpload()} data-restore-stop="">
                {t('backup.restore.cancel')}
              </Button>,
            )}
          </>
        )}

        {!phoneStop && view === 'identity' && (
          <form noValidate onSubmit={(e) => void check(e)} className="flex flex-col gap-4">
            <p className="text-body-medium">{t('backup.restore.identity.what')}</p>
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
            <p className="text-body-medium text-on-surface-variant" data-restore-identity-lost="">
              {t('backup.restore.identity.lost')}
            </p>
            <HelpLink href={helpHref('backup-wiederherstellen', 'identitaet')}>{t('backup.restore.identity.help')}</HelpLink>
            {problemBox}
            {sending}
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

        {!phoneStop && view === 'checking' && (
          <>
            <p className="text-body-medium">{t('backup.restore.checking.text')}</p>
            <Bar
              done={s?.progress.done ?? 0}
              total={s?.progress.total ?? 0}
              text={(done, total) => t('backup.restore.checking.progress', { done, total })}
              percentText={(percent) => t('backup.restore.checking.percent', { percent })}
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

        {!phoneStop && view === 'preview' && s?.preview && (
          <PreviewStep
            preview={s.preview}
            available={status.available}
            date={date}
            ago={ago}
            nobodyId={ids.nobody}
            clubName={clubName}
            clubError={clubError}
            onClubName={(v) => {
              setClubName(v);
              setClubError('');
            }}
            onSubmit={(e) => void apply(e)}
            problem={
              <>
                {problemBox}
                {sending}
              </>
            }
            buttons={buttons(
              <>
                {notNow}
                {laterButton}
                <Button type="button" variant="ghost" className={wrapButtonClass} onClick={() => void toSource()} aria-disabled={busy || undefined}>
                  <ArrowLeft aria-hidden="true" />
                  {t('backup.restore.back')}
                </Button>
                <BlockedHint reason={!s.preview.can_sign_in && t('backup.restore.code.nobody_can_sign_in')}>
                  <Button
                    type="submit"
                    className={wrapButtonClass}
                    aria-disabled={busy || !s.preview.can_sign_in || undefined}
                    aria-describedby={s.preview.can_sign_in ? undefined : ids.nobody}
                    data-restore-apply=""
                  >
                    <History aria-hidden="true" />
                    {t('backup.restore.preview.apply')}
                  </Button>
                </BlockedHint>
              </>,
            )}
          />
        )}
        {!phoneStop && view === 'preview' && !s?.preview && (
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

        {view === 'signIn' && <SignInNote buttonRef={signInButton} />}
      </div>
    </Dialog>
  );
}

function errCode(err: unknown): string {
  if (!(err instanceof ApiError)) return 'other';
  if (err.status === 0 || err.code === 'network') return 'network';
  return err.code;
}

/**
 * "What happens": the date and age of the backup, the version in plain
 * words (the numbers on request), the club and the numbers, the warning
 * that everything since is replaced, a backup of another installation in
 * a box of its own, the backup before, the own account and, for another
 * installation, the name of the club to type.
 */
function PreviewStep({
  preview: p,
  available,
  date,
  ago,
  nobodyId,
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
  ago: (iso: string) => string;
  nobodyId: string;
  clubName: string;
  clubError: string;
  onClubName: (v: string) => void;
  onSubmit: (e: FormEvent) => void;
  problem: ReactNode;
  buttons: ReactNode;
}) {
  const { t, i18n } = useTranslation();
  const counts = [
    t('backup.restore.preview.members', { count: p.members }),
    t('backup.restore.preview.accounts', { count: p.accounts }),
    t('backup.restore.preview.documents', { count: p.inbox_documents }),
  ];
  return (
    <form noValidate onSubmit={onSubmit} className="flex flex-col gap-4" data-restore-preview="">
      <dl className="grid grid-cols-1 gap-x-4 gap-y-1 text-body-medium medium:grid-cols-[auto_1fr]">
        <dt className="text-on-surface-variant">{t('backup.restore.preview.created')}</dt>
        <dd data-restore-created="">{t('backup.restore.preview.createdValue', { date: date(p.created_at), ago: ago(p.created_at) })}</dd>
        <dt className="text-on-surface-variant">{t('backup.restore.preview.versions')}</dt>
        <dd className="flex flex-col gap-1">
          <span data-restore-version={versionVerdict(p)}>{t(`backup.restore.preview.version.${versionVerdict(p)}`)}</span>
          <details>
            <summary className="min-h-12 cursor-pointer rounded-small py-3 text-label-large focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-offset-2 focus-visible:outline-ring">
              {t('backup.restore.preview.versionDetails')}
            </summary>
            <span className="wrap-anywhere" data-restore-versions="">
              {t('backup.restore.preview.versionsValue', {
                backup: p.program_version,
                schema: p.schema_version,
                current: p.current_program_version,
                currentSchema: p.current_schema_version,
              })}
            </span>
          </details>
        </dd>
        {p.club_name && (
          <>
            <dt className="text-on-surface-variant">{t('backup.restore.preview.club')}</dt>
            <dd className="wrap-anywhere">{p.club_name}</dd>
          </>
        )}
        <dt className="text-on-surface-variant">{t('backup.restore.preview.contents')}</dt>
        <dd data-restore-counts="">{new Intl.ListFormat(i18n.language, { style: 'long', type: 'unit' }).format(counts)}</dd>
      </dl>
      <div className="flex items-start gap-2 rounded-medium bg-error-container p-3 text-on-error-container" data-restore-warning="">
        <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        <div className="flex flex-col gap-1">
          <p className="text-body-medium font-medium">{t('backup.restore.preview.replace', { date: date(p.created_at) })}</p>
          <p className="text-body-medium">{t('backup.restore.preview.replaceText')}</p>
        </div>
      </div>
      {!p.same_installation && (
        <div className="flex items-start gap-2 rounded-medium bg-error-container p-3 text-on-error-container" data-restore-other="">
          <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          <div className="flex flex-col gap-1">
            <p className="text-body-medium font-medium">{t('backup.restore.preview.other.title')}</p>
            <p className="text-body-medium">{t('backup.restore.preview.other.text')}</p>
          </div>
        </div>
      )}
      <ul className="flex list-disc flex-col gap-1 ps-5 text-body-medium">
        <li data-restore-pre-backup={p.pre_backup}>{t(p.pre_backup === 'ok' ? 'backup.restore.preview.preBackupOk' : 'backup.restore.preview.preBackupOff')}</li>
        <li>{t('backup.restore.preview.rollback')}</li>
        <li>{t('backup.restore.preview.passkeys')}</li>
        <li>{t('backup.restore.preview.erasures')}</li>
        {p.can_sign_in && <li data-restore-you={p.you_exist ? 'yes' : 'no'}>{t(p.you_exist ? 'backup.restore.preview.youExist' : 'backup.restore.preview.youMissing')}</li>}
      </ul>
      {!p.can_sign_in && (
        <p id={nobodyId} className="flex items-start gap-2 text-body-medium text-error" data-restore-nobody="">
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
 * The end of a restore that ended all sessions: it is done, the sign-in
 * comes next and leads back to the Backup page with the result. No "Later":
 * nothing goes on without the sign-in.
 */
export function SignInNote({ buttonRef }: { buttonRef?: Ref<HTMLButtonElement> }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-4" data-restore-sign-in="">
      <div role="status" className="flex flex-col gap-2">
        <p className="text-title-medium">{t('backup.restore.progress.signIn')}</p>
        <p className="text-body-large">{t('backup.restore.progress.signInNext')}</p>
      </div>
      <div className="flex flex-wrap gap-2">
        <Button ref={buttonRef} type="button" className={wrapButtonClass} onClick={() => goTo(SIGN_IN_PATH)} data-restore-to-sign-in="">
          {t('backup.restore.progress.toSignIn')}
        </Button>
      </div>
    </div>
  );
}
