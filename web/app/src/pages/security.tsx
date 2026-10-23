import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { KeyRound, Pencil, Plus, ShieldCheck, Smartphone, SquareTerminal, Trash2 } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { CLICodeDialog } from '@/components/cli-code-dialog';
import { Dialog } from '@/components/dialog';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { TextField } from '@/components/text-field';
import { TOTPDialog } from '@/components/totp-dialog';
import {
  addPasskey,
  ApiError,
  beginTOTP,
  createCLICode,
  errorKind,
  listPasskeys,
  removePasskey,
  removeTOTP,
  renamePasskey,
  type CLICode,
  type PasskeyInfo,
  type TOTPSetup,
} from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';

export const SECURITY_PATH = '/konto/sicherheit';

/** State a page passes along when it sends here after a recovery or an invitation. */
export interface SecurityState {
  recovered?: boolean;
  invited?: boolean;
}

type Load = { state: 'loading' } | { state: 'error' } | { state: 'ready'; passkeys: PasskeyInfo[] };

/** What a dialog on this page is about. */
type Open =
  | { kind: 'none' }
  | { kind: 'add' }
  | { kind: 'rename'; passkey: PasskeyInfo }
  | { kind: 'remove'; passkey: PasskeyInfo }
  | { kind: 'removeTotp' };

const cardClass = 'flex flex-col gap-4 rounded-large bg-surface-container-low p-4 medium:p-6';

/** Passkeys and authenticator app of the signed-in account. */
export function SecurityPage() {
  const { t, i18n } = useTranslation();
  const { auth, refresh } = useAuth();
  const location = useLocation();
  const navigate = useNavigate();
  const recovered = (location.state as SecurityState | null)?.recovered === true;
  // The welcome after an invitation shows once: kept here, dropped from the
  // history entry, so a reload does not repeat it.
  const [invited] = useState((location.state as SecurityState | null)?.invited === true);
  useEffect(() => {
    if ((location.state as SecurityState | null)?.invited) {
      navigate({ pathname: location.pathname, search: location.search }, { replace: true, state: null });
    }
  }, [location.state, location.pathname, location.search, navigate]);
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog: reauthDialog } = useReauth(totp);

  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [open, setOpen] = useState<Open>({ kind: 'none' });
  const [totpSetup, setTotpSetup] = useState<TOTPSetup | null>(null);
  const [cliCode, setCliCode] = useState<CLICode | null>(null);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const reload = useCallback(async () => {
    try {
      setLoad({ state: 'ready', passkeys: await listPasskeys() });
    } catch {
      setLoad({ state: 'error' });
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  const date = (iso: string) =>
    new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium' }).format(new Date(iso));
  const label = (p: PasskeyInfo) => p.name || t('auth.security.passkeys.unnamed', { date: date(p.createdAt) });

  /**
   * Runs a sensitive action and reports its outcome; errors go to report,
   * e.g. into the dialog that is still open.
   */
  async function act(action: () => Promise<void>, done: string, report: (msg: string) => void = setError): Promise<boolean> {
    if (busy) return false;
    setBusy(true);
    setError('');
    setStatus('');
    report('');
    try {
      await withReauth(action);
      setStatus(done);
      await Promise.all([reload(), refresh()]);
      return true;
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) report(t(`auth.error.${errorKind(err)}`));
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function startTotp() {
    if (busy) return;
    setBusy(true);
    setError('');
    setStatus('');
    try {
      setTotpSetup(await withReauth(beginTOTP));
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) setError(t(`auth.error.${errorKind(err)}`));
    } finally {
      setBusy(false);
    }
  }

  async function startCli() {
    if (busy) return;
    setBusy(true);
    setError('');
    setStatus('');
    try {
      setCliCode(await withReauth(createCLICode));
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) setError(t(`auth.error.${errorKind(err)}`));
    } finally {
      setBusy(false);
    }
  }

  const passkeys = load.state === 'ready' ? load.passkeys : [];
  const last = passkeys.length <= 1;

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('auth.security.title')}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t('auth.security.intro')}</p>
      </header>

      {recovered && (
        <p role="note" className="rounded-large bg-tertiary-container p-4 text-body-medium text-on-tertiary-container">
          {t('auth.security.recovered')}
        </p>
      )}
      {invited && (
        <div role="note" className="flex flex-col gap-1 rounded-large bg-tertiary-container p-4 text-on-tertiary-container">
          <p className="text-title-medium">{t('auth.security.invited.title')}</p>
          <p className="text-body-medium">{t('auth.security.invited.text')}</p>
        </div>
      )}

      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>

      <section aria-labelledby="passkeys-title" className={cardClass}>
        <div className="flex items-center gap-3">
          <KeyRound aria-hidden="true" className="size-6 text-primary" />
          <h2 id="passkeys-title" className="text-title-large">
            {t('auth.security.passkeys.title')}
          </h2>
        </div>
        <p className="text-body-medium text-on-surface-variant">{t('auth.security.passkeys.intro')}</p>

        {load.state === 'loading' && (
          <p role="status" className="text-body-medium">
            {t('auth.security.loading')}
          </p>
        )}
        {load.state === 'error' && (
          <div className="flex flex-col items-start gap-2">
            <p role="alert" className="text-body-medium text-error">
              {t('auth.security.loadError')}
            </p>
            <Button variant="outline" onClick={() => void reload()}>
              {t('auth.gate.retry')}
            </Button>
          </div>
        )}
        {load.state === 'ready' && (
          <ul className="flex flex-col divide-y divide-outline-variant">
            {passkeys.map((p) => (
              <li key={p.id} className="flex flex-col gap-2 py-3 medium:flex-row medium:items-center medium:justify-between">
                <div className="flex min-w-0 flex-col gap-1">
                  <p className="flex flex-wrap items-center gap-2 text-title-medium break-words">
                    {label(p)}
                    {p.synced && (
                      <span className="rounded-small bg-secondary-container px-2 text-label-medium text-on-secondary-container">
                        {t('auth.security.passkeys.synced')}
                      </span>
                    )}
                  </p>
                  <p className="text-body-small text-on-surface-variant">
                    {t('auth.security.passkeys.created', { date: date(p.createdAt) })}
                    {' · '}
                    {p.lastUsedAt
                      ? t('auth.security.passkeys.lastUsed', { date: date(p.lastUsedAt) })
                      : t('auth.security.passkeys.neverUsed')}
                  </p>
                </div>
                <div className="flex shrink-0 flex-wrap gap-1">
                  <Button
                    variant="ghost"
                    aria-label={t('auth.security.passkeys.renameLabel', { name: label(p) })}
                    onClick={() => setOpen({ kind: 'rename', passkey: p })}
                  >
                    <Pencil aria-hidden="true" />
                    {t('auth.security.passkeys.rename')}
                  </Button>
                  <Button
                    variant="ghost"
                    aria-label={t('auth.security.passkeys.removeLabel', { name: label(p) })}
                    aria-describedby={last ? 'last-passkey-reason' : undefined}
                    disabled={last}
                    onClick={() => setOpen({ kind: 'remove', passkey: p })}
                  >
                    <Trash2 aria-hidden="true" />
                    {t('auth.security.passkeys.remove')}
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        )}
        {load.state === 'ready' && last && (
          <p id="last-passkey-reason" className="text-body-small text-on-surface-variant">
            {t('auth.security.passkeys.lastReason')}
          </p>
        )}
        <p className="text-body-small text-on-surface-variant">{t('auth.security.passkeys.lostHint')}</p>
        <Button className="self-start" aria-disabled={busy || undefined} onClick={() => setOpen({ kind: 'add' })}>
          <Plus aria-hidden="true" />
          {t('auth.security.passkeys.add')}
        </Button>
      </section>

      <section aria-labelledby="totp-title" className={cardClass}>
        <div className="flex items-center gap-3">
          <Smartphone aria-hidden="true" className="size-6 text-primary" />
          <h2 id="totp-title" className="text-title-large">
            {t('auth.security.totp.cardTitle')}
          </h2>
        </div>
        <p className="text-body-medium text-on-surface-variant">{t('auth.security.totp.intro')}</p>
        {totp ? (
          <>
            <p className="flex items-center gap-2 text-body-large">
              <ShieldCheck aria-hidden="true" className="size-5 text-primary" />
              {t('auth.security.totp.active')}
            </p>
            <Button
              variant="outline"
              className="self-start"
              aria-disabled={busy || undefined}
              onClick={() => setOpen({ kind: 'removeTotp' })}
            >
              <Trash2 aria-hidden="true" />
              {t('auth.security.totp.remove')}
            </Button>
          </>
        ) : (
          <>
            <p className="text-body-large">{t('auth.security.totp.inactive')}</p>
            <Button className="self-start" aria-disabled={busy || undefined} onClick={() => void startTotp()}>
              {t('auth.security.totp.setUp')}
            </Button>
          </>
        )}
      </section>

      <section aria-labelledby="cli-title" className={cardClass}>
        <div className="flex items-center gap-3">
          <SquareTerminal aria-hidden="true" className="size-6 text-primary" />
          <h2 id="cli-title" className="text-title-large">
            {t('auth.security.cli.title')}
          </h2>
        </div>
        <p className="text-body-medium text-on-surface-variant">{t('auth.security.cli.intro')}</p>
        <Button className="self-start" aria-disabled={busy || undefined} onClick={() => void startCli()}>
          {t('auth.security.cli.create')}
        </Button>
      </section>

      <AddPasskeyDialog
        open={open.kind === 'add'}
        onClose={() => setOpen({ kind: 'none' })}
        onAdd={(name, signal, report) =>
          act(() => addPasskey(name, signal), t('auth.security.passkeys.added'), report).then((ok) => {
            if (ok) setOpen({ kind: 'none' });
            return ok;
          })
        }
      />
      <RenameDialog
        passkey={open.kind === 'rename' ? open.passkey : null}
        placeholder={open.kind === 'rename' ? t('auth.security.passkeys.unnamed', { date: date(open.passkey.createdAt) }) : ''}
        onClose={() => setOpen({ kind: 'none' })}
        onRenamed={() => {
          setOpen({ kind: 'none' });
          setStatus(t('auth.security.passkeys.renamed'));
          void reload();
        }}
      />
      <ConfirmDialog
        open={open.kind === 'remove'}
        title={t('auth.security.passkeys.removeTitle')}
        text={open.kind === 'remove' ? t('auth.security.passkeys.removeText', { name: label(open.passkey) }) : ''}
        confirm={t('auth.security.passkeys.remove')}
        onClose={() => setOpen({ kind: 'none' })}
        onConfirm={() => {
          if (open.kind !== 'remove') return;
          const id = open.passkey.id;
          setOpen({ kind: 'none' });
          void act(() => removePasskey(id), t('auth.security.passkeys.removed'));
        }}
      />
      <ConfirmDialog
        open={open.kind === 'removeTotp'}
        title={t('auth.security.totp.removeTitle')}
        text={t('auth.security.totp.removeText')}
        confirm={t('auth.security.totp.remove')}
        onClose={() => setOpen({ kind: 'none' })}
        onConfirm={() => {
          setOpen({ kind: 'none' });
          void act(removeTOTP, t('auth.security.totp.removed'));
        }}
      />
      <TOTPDialog
        setup={totpSetup}
        onClose={() => setTotpSetup(null)}
        onDone={() => {
          setTotpSetup(null);
          setStatus(t('auth.security.totp.added'));
          void refresh();
        }}
      />
      <CLICodeDialog code={cliCode} onClose={() => setCliCode(null)} />
      {reauthDialog}
    </div>
  );
}

function AddPasskeyDialog({
  open,
  onClose,
  onAdd,
}: {
  open: boolean;
  onClose: () => void;
  onAdd: (name: string, signal: AbortSignal, report: (msg: string) => void) => Promise<boolean>;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const prompt = useRef<AbortController | null>(null);

  function close() {
    prompt.current?.abort();
    setName('');
    setError('');
    onClose();
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    const controller = new AbortController();
    prompt.current = controller;
    setBusy(true);
    try {
      // Closing the dialog aborts the prompt; that needs no message.
      const report = (msg: string) => !controller.signal.aborted && setError(msg);
      if (await onAdd(name.trim(), controller.signal, report)) setName('');
    } finally {
      prompt.current = null;
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} title={t('auth.security.passkeys.addTitle')} onClose={close}>
      <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
        <p className="text-body-medium">{t('auth.security.passkeys.addIntro')}</p>
        <TextField
          label={t('auth.security.passkeys.nameLabel')}
          hint={t('auth.security.passkeys.nameHint')}
          name="name"
          maxLength={64}
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
          {error}
        </div>
        <p aria-live="polite" aria-atomic="true" className="text-body-medium text-on-surface-variant empty:hidden">
          {busy ? t('auth.followDevice') : ''}
        </p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="ghost" onClick={close}>
            {t('auth.cancel')}
          </Button>
          <Button type="submit" aria-disabled={busy || undefined}>
            <KeyRound aria-hidden="true" />
            {t('auth.security.passkeys.create')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

function RenameDialog({
  passkey,
  placeholder,
  onClose,
  onRenamed,
}: {
  passkey: PasskeyInfo | null;
  placeholder: string;
  onClose: () => void;
  onRenamed: () => void;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [forId, setForId] = useState('');

  // Start with the current name whenever another passkey is opened.
  if (passkey && passkey.id !== forId) {
    setForId(passkey.id);
    setName(passkey.name);
    setError('');
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!passkey || busy) return;
    setBusy(true);
    setError('');
    try {
      await renamePasskey(passkey.id, name.trim());
      setForId('');
      onRenamed();
    } catch (err) {
      if (err instanceof ApiError && err.code === 'invalid') {
        const reason = err.fields.name ?? 'invalid_chars';
        setError(t(`auth.security.passkeys.nameErrors.${reason}`, t('auth.security.passkeys.nameErrors.invalid_chars')));
      } else {
        setError(t(`auth.error.${errorKind(err)}`));
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog
      open={passkey !== null}
      title={t('auth.security.passkeys.renameTitle')}
      onClose={() => {
        setForId('');
        onClose();
      }}
    >
      <form noValidate onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
        <TextField
          label={t('auth.security.passkeys.nameLabel')}
          hint={t('auth.security.passkeys.nameHint')}
          error={error || undefined}
          name="name"
          maxLength={64}
          placeholder={placeholder}
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <div aria-live="assertive" aria-atomic="true" className="sr-only">
          {error}
        </div>
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            type="button"
            variant="ghost"
            onClick={() => {
              setForId('');
              onClose();
            }}
          >
            {t('auth.cancel')}
          </Button>
          <Button type="submit" aria-disabled={busy || undefined}>
            {t('auth.security.passkeys.save')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

function ConfirmDialog({
  open,
  title,
  text,
  confirm,
  onClose,
  onConfirm,
}: {
  open: boolean;
  title: string;
  text: string;
  confirm: string;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} title={title} onClose={onClose}>
      <p className="text-body-medium">{text}</p>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" onClick={onClose}>
          {t('auth.cancel')}
        </Button>
        <Button variant="destructive" onClick={onConfirm}>
          {confirm}
        </Button>
      </div>
    </Dialog>
  );
}
