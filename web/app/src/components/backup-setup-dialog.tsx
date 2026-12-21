import { useEffect, useRef, useState, type FormEvent } from 'react';
import { createPortal } from 'react-dom';
import { useTranslation } from 'react-i18next';
import { ArrowLeft, ArrowRight, Copy, Download, KeyRound, Printer, RefreshCw, RotateCcw, TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { ApiError } from '@/lib/auth';
import { useCopy } from '@/lib/clipboard';
import { helpHref } from '@/lib/help';
import {
  downloadIdentity,
  generateKeyPair,
  getBackupReport,
  INSTALL_POLL_MS,
  INSTALL_TIMEOUT_MS,
  installRecipient,
  keyTail,
  type KeyPair,
} from '@/lib/backup';
import { CopyStatus } from './copy-status';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { ReauthCancelled } from './reauth-dialog';
import { TextField } from './text-field';
import { wrapButtonClass } from './wrap-button';

type Step = 'intro' | 'key' | 'confirm' | 'install';

type WithReauth = <T>(action: () => Promise<T>) => Promise<T>;

/** What went wrong: the server already has a key, refused this one, did not take it in time, or anything else. */
type Problem = 'keyExists' | 'invalid' | 'timeout' | 'failed';

/** Where installing stands: not started, waiting for the server, done, or a problem. */
type Install = { state: 'idle' } | { state: 'waiting' } | { state: 'done' } | { state: 'error'; problem: Problem };

/**
 * The assistant "Set up backup" (docs/backup.md): what it is → a new key
 * pair, the identity to save and print → the last four characters typed
 * as proof it was kept → "Enter" with a fresh confirmation, then waiting
 * until the server took the public key. The identity lives only in the
 * state of this component: closing the dialog drops it, nothing is stored
 * in the browser, and nothing is sent before "Enter". "Later" is on every
 * step; while there is an identity whose last four characters were not
 * confirmed, it asks first: saving or printing alone may have failed
 * unnoticed, only the typed characters prove the identity was kept.
 * onLater closes it, onNotNow is "Not now" of the first step, onDone
 * tells that the key is in place or the state of the page is to be
 * loaded again.
 */
export function BackupSetupDialog({
  open,
  onLater,
  onNotNow,
  onDone,
  withReauth,
}: {
  open: boolean;
  onLater: () => void;
  onNotNow: () => void;
  onDone: () => void;
  withReauth: WithReauth;
}) {
  const { t, i18n } = useTranslation();
  const [step, setStep] = useState<Step>('intro');
  const [pair, setPair] = useState<KeyPair | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Problem | null>(null);
  const [kept, setKept] = useState(false);
  const [asking, setAsking] = useState(false);
  const [tail, setTail] = useState('');
  const [tailError, setTailError] = useState('');
  const [install, setInstall] = useState<Install>({ state: 'idle' });
  const copy = useCopy();
  const inFlight = useRef(false);
  const alive = useRef(true);

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  function reset() {
    setStep('intro');
    setPair(null);
    setError(null);
    setKept(false);
    setAsking(false);
    setTail('');
    setTailError('');
    setInstall({ state: 'idle' });
    copy.clear();
  }

  function later() {
    // While the server takes the key, the dialog stays: the person sees how it ends.
    if (install.state === 'waiting') return;
    if (pair && !kept && !asking) {
      setAsking(true);
      return;
    }
    const done = install.state === 'done';
    reset();
    if (done) onDone();
    else onLater();
  }

  /** Closes and lets the page load the state again: the server may have a key by now. */
  function reload() {
    reset();
    onDone();
  }

  /** A new key pair from the start; the old identity is of no use. */
  function restart() {
    reset();
    setStep('key');
  }

  async function generate() {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setError(null);
    try {
      setPair(await generateKeyPair());
    } catch (err) {
      setError(err instanceof ApiError && err.code === 'key_exists' ? 'keyExists' : 'failed');
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  function confirm(e: FormEvent) {
    e.preventDefault();
    if (!pair) return;
    if (tail.trim().toUpperCase() !== keyTail(pair.identity).toUpperCase()) {
      setTailError(t('backup.setup.confirm.wrong'));
      return;
    }
    setTailError('');
    setKept(true);
    setStep('install');
  }

  async function enter() {
    if (!pair || inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setInstall({ state: 'waiting' });
    try {
      await withReauth(() => installRecipient(pair.recipient));
    } catch (err) {
      inFlight.current = false;
      setBusy(false);
      if (err instanceof ReauthCancelled) {
        setInstall({ state: 'idle' });
        return;
      }
      const code = err instanceof ApiError ? err.code : '';
      setInstall({ state: 'error', problem: code === 'key_exists' ? 'keyExists' : code === 'invalid_recipient' ? 'invalid' : 'failed' });
      return;
    }
    const ok = await waitForKey();
    inFlight.current = false;
    if (!alive.current) return;
    setBusy(false);
    if (ok) {
      // The identity is no longer needed here: it is on paper and in the file.
      setPair(null);
      setInstall({ state: 'done' });
    } else {
      setInstall({ state: 'error', problem: 'timeout' });
    }
  }

  const laterButton = (
    <Button type="button" variant="ghost" className={wrapButtonClass} onClick={later} aria-disabled={busy || undefined} data-backup-later="">
      {t('backup.setup.later')}
    </Button>
  );
  const problem = install.state === 'error' ? install.problem : null;

  // Before the identity is gone: a question in place of the step, in the same dialog.
  if (asking) {
    return (
      <Dialog open={open} title={t('backup.setup.title.discard')} onClose={() => setAsking(false)} step="discard">
        <p className="text-body-medium">{t('backup.setup.discard.text')}</p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" className={wrapButtonClass} onClick={later} data-backup-discard="">
            {t('backup.setup.discard.close')}
          </Button>
          <Button className={wrapButtonClass} onClick={() => setAsking(false)}>
            <ArrowLeft aria-hidden="true" />
            {t('backup.setup.discard.back')}
          </Button>
        </div>
      </Dialog>
    );
  }

  return (
    <Dialog open={open} title={t(`backup.setup.title.${step}`)} onClose={later} step={step}>
      {step === 'intro' && (
        <>
          <p className="text-body-medium">{t('backup.setup.intro.text')}</p>
          <ul className="flex list-disc flex-col gap-1 ps-5 text-body-medium">
            <li>{t('backup.setup.intro.point.key')}</li>
            <li>{t('backup.setup.intro.point.places')}</li>
            <li>{t('backup.setup.intro.point.lost')}</li>
          </ul>
          <div className="flex flex-wrap justify-end gap-2">
            <Button
              variant="ghost"
              className={wrapButtonClass}
              onClick={() => {
                reset();
                onNotNow();
              }}
            >
              {t('backup.setup.notNow')}
            </Button>
            <Button variant="ghost" className={wrapButtonClass} onClick={later}>
              {t('backup.setup.later')}
            </Button>
            <Button className={wrapButtonClass} onClick={() => setStep('key')}>
              {t('backup.setup.next')}
              <ArrowRight aria-hidden="true" />
            </Button>
          </div>
        </>
      )}

      {step === 'key' && (
        <>
          {!pair ? (
            <>
              <p className="text-body-medium">{t('backup.setup.key.text')}</p>
              <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
                {error && t(`backup.setup.error.${error}`)}
              </div>
              <div className="flex flex-wrap justify-end gap-2">
                {laterButton}
                <Button variant="ghost" className={wrapButtonClass} onClick={() => setStep('intro')}>
                  <ArrowLeft aria-hidden="true" />
                  {t('backup.setup.back')}
                </Button>
                {error === 'keyExists' ? (
                  <Button className={wrapButtonClass} onClick={reload}>
                    <RefreshCw aria-hidden="true" />
                    {t('backup.setup.reload')}
                  </Button>
                ) : (
                  <Button className={wrapButtonClass} onClick={() => void generate()} aria-disabled={busy || undefined} data-backup-generate="">
                    <KeyRound aria-hidden="true" />
                    {t('backup.setup.key.generate')}
                  </Button>
                )}
              </div>
            </>
          ) : (
            <>
              <div className="flex items-start gap-2 rounded-medium bg-error-container p-3 text-on-error-container">
                <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
                <p className="text-body-medium" data-backup-warning="">
                  {t('backup.setup.key.warning')}
                </p>
              </div>
              <p className="text-body-medium">{t('backup.setup.key.keep')}</p>
              <p className="text-label-large text-on-surface-variant">{t('backup.setup.key.label')}</p>
              <code
                className="block rounded-small bg-surface-container-highest p-3 font-mono text-body-medium break-all text-on-surface select-all"
                data-backup-identity=""
              >
                {pair.identity}
              </code>
              <div className="flex flex-wrap gap-2">
                <Button
                  type="button"
                  variant="outline"
                  className={wrapButtonClass}
                  onClick={() => void copy.copy(pair.identity, t('backup.setup.key.copied'), t('backup.setup.key.copyFailed'))}
                  data-backup-copy=""
                >
                  <Copy aria-hidden="true" />
                  {t('backup.setup.key.copy')}
                </Button>
                <Button
                  variant="outline"
                  className={wrapButtonClass}
                  onClick={() => downloadIdentity(pair, window.location.host)}
                >
                  <Download aria-hidden="true" />
                  {t('backup.setup.key.save')}
                </Button>
                <Button
                  variant="outline"
                  className={wrapButtonClass}
                  onClick={() => window.print()}
                >
                  <Printer aria-hidden="true" />
                  {t('backup.setup.key.print')}
                </Button>
              </div>
              <CopyStatus copy={copy} />
              <p className="text-body-medium text-on-surface-variant" data-backup-key-next="">
                {t('backup.setup.key.next')}
              </p>
              <div className="flex flex-wrap justify-end gap-2">
                {laterButton}
                <Button className={wrapButtonClass} onClick={() => setStep('confirm')}>
                  {t('backup.setup.next')}
                  <ArrowRight aria-hidden="true" />
                </Button>
              </div>
              {createPortal(<PrintSheet pair={pair} language={i18n.language} server={window.location.host} />, document.body)}
            </>
          )}
        </>
      )}

      {step === 'confirm' && pair && (
        <form noValidate onSubmit={confirm} className="flex flex-col gap-4">
          <p className="text-body-medium">{t('backup.setup.confirm.text')}</p>
          <TextField
            label={t('backup.setup.confirm.label')}
            hint={t('backup.setup.confirm.hint')}
            error={tailError || undefined}
            name="key-tail"
            maxLength={4}
            autoComplete="off"
            autoCapitalize="characters"
            spellCheck={false}
            value={tail}
            onChange={(e) => setTail(e.target.value)}
          />
          <div className="flex flex-wrap justify-end gap-2">
            {laterButton}
            <Button type="button" variant="ghost" className={wrapButtonClass} onClick={() => setStep('key')}>
              <ArrowLeft aria-hidden="true" />
              {t('backup.setup.back')}
            </Button>
            <Button type="submit" className={wrapButtonClass}>
              {t('backup.setup.next')}
              <ArrowRight aria-hidden="true" />
            </Button>
          </div>
        </form>
      )}

      {step === 'install' && (
        <>
          {install.state !== 'done' && <p className="text-body-medium">{t('backup.setup.install.text')}</p>}
          <div role="status" aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden" data-backup-install={install.state}>
            {install.state === 'waiting' && t('backup.setup.install.waiting')}
            {install.state === 'done' && t('backup.setup.install.done')}
          </div>
          <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-backup-problem={problem ?? undefined}>
            {problem && t(`backup.setup.error.${problem}`)}
          </div>
          {problem === 'timeout' && (
            <>
              <p className="text-body-medium">{t('backup.setup.error.timeoutCommand')}</p>
              <code className="block font-mono text-body-medium wrap-anywhere">sudo vos-core backup keygen</code>
              <p className="text-body-medium">{t('backup.setup.error.timeoutNew')}</p>
              <HelpLink href={helpHref('backup', 'schluessel')}>{t('backup.setup.error.timeoutHelp')}</HelpLink>
            </>
          )}
          <div className="flex flex-wrap justify-end gap-2">
            {install.state === 'done' ? (
              <Button className={wrapButtonClass} onClick={later}>
                {t('backup.setup.finish')}
              </Button>
            ) : (
              <>
                {laterButton}
                {problem === 'invalid' ? (
                  <Button className={wrapButtonClass} onClick={restart}>
                    <RotateCcw aria-hidden="true" />
                    {t('backup.setup.restart')}
                  </Button>
                ) : problem === 'keyExists' || problem === 'timeout' ? (
                  <Button className={wrapButtonClass} onClick={reload}>
                    <RefreshCw aria-hidden="true" />
                    {t('backup.setup.reload')}
                  </Button>
                ) : (
                  <>
                    <Button
                      type="button"
                      variant="ghost"
                      className={wrapButtonClass}
                      onClick={() => setStep('confirm')}
                      aria-disabled={busy || undefined}
                    >
                      <ArrowLeft aria-hidden="true" />
                      {t('backup.setup.back')}
                    </Button>
                    <Button className={wrapButtonClass} onClick={() => void enter()} aria-disabled={busy || undefined} data-backup-enter="">
                      <KeyRound aria-hidden="true" />
                      {t('backup.setup.install.enter')}
                    </Button>
                  </>
                )}
              </>
            )}
          </div>
        </>
      )}
    </Dialog>
  );
}

/**
 * Asks for the state of the backups until the server has the key, at
 * most INSTALL_TIMEOUT_MS. A failed question counts as "not yet".
 */
async function waitForKey(): Promise<boolean> {
  const end = Date.now() + INSTALL_TIMEOUT_MS;
  while (Date.now() < end) {
    try {
      if ((await getBackupReport()).key === 'ok') return true;
    } catch {
      // The next question may work.
    }
    await new Promise((r) => setTimeout(r, INSTALL_POLL_MS));
  }
  return false;
}

/**
 * The print view: only the key line, its date, the server and a note. Hidden on the
 * screen; when printing, the rest of the page is (index.css).
 */
function PrintSheet({ pair, language, server }: { pair: KeyPair; language: string; server: string }) {
  const { t } = useTranslation();
  const created = new Date(pair.created);
  const date = Number.isNaN(created.getTime()) ? pair.created : new Intl.DateTimeFormat(language, { dateStyle: 'long', timeStyle: 'short' }).format(created);
  return (
    <div data-print-backup-key="" className="hidden">
      <h1 className="text-title-large">{t('backup.print.title')}</h1>
      <p className="text-body-large">{t('backup.print.created', { date })}</p>
      {server && <p className="text-body-large">{t('backup.print.server', { server })}</p>}
      <p className="font-mono text-body-large break-all">{pair.identity}</p>
      <p className="text-body-medium">{t('backup.print.note')}</p>
    </div>
  );
}
