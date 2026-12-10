import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { KeyRound, LogIn, Pencil, Plus, ShieldCheck, Smartphone, SquareTerminal, Trash2, Unlink } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { AddPasskeyDialog } from '@/components/add-passkey-dialog';
import { CLICodeDialog } from '@/components/cli-code-dialog';
import { Devices } from '@/components/devices';
import { Dialog } from '@/components/dialog';
import { ExternalButtons } from '@/components/external-buttons';
import { Hint } from '@/components/hint';
import { McpConnections } from '@/components/mcp-connections';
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
import {
  beginExternal,
  listIdentities,
  listProviders,
  unlinkIdentity,
  type Identity,
  type Provider,
} from '@/lib/external';
import { useCallbackError } from '@/lib/use-callback-error';
import { Description } from '@/components/description';

export const SECURITY_PATH = '/konto/sicherheit';

/** State a page passes along when it sends here after a recovery or an invitation. */
export interface SecurityState {
  recovered?: boolean;
  invited?: boolean;
}

type Load = { state: 'loading' } | { state: 'error' } | { state: 'ready'; passkeys: PasskeyInfo[] };

/** Providers that are switched on, and the account's links with providers. */
type External =
  | { state: 'loading' }
  | { state: 'error'; providers: Provider[] }
  | { state: 'ready'; providers: Provider[]; identities: Identity[] };

/** What a dialog on this page is about. */
type Open =
  | { kind: 'none' }
  | { kind: 'add' }
  | { kind: 'rename'; passkey: PasskeyInfo }
  | { kind: 'remove'; passkey: PasskeyInfo }
  | { kind: 'removeTotp' }
  | { kind: 'unlink'; identity: Identity };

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
  const [external, setExternal] = useState<External>({ state: 'loading' });
  useCallbackError(setError);

  const reload = useCallback(async () => {
    try {
      setLoad({ state: 'ready', passkeys: await listPasskeys() });
    } catch {
      setLoad({ state: 'error' });
    }
  }, []);

  const reloadExternal = useCallback(async () => {
    const [providers, identities] = await Promise.allSettled([listProviders(), listIdentities()]);
    // Without the list of providers the card still shows what is linked.
    const enabled = providers.status === 'fulfilled' ? providers.value : [];
    setExternal(
      identities.status === 'fulfilled'
        ? { state: 'ready', providers: enabled, identities: identities.value }
        : { state: 'error', providers: enabled },
    );
  }, []);

  useEffect(() => {
    void reload();
    void reloadExternal();
  }, [reload, reloadExternal]);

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
      await Promise.all([reload(), reloadExternal(), refresh()]);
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

  async function startLink(provider: Provider) {
    if (busy) return;
    setBusy(true);
    setError('');
    setStatus('');
    try {
      await withReauth(() => beginExternal({ provider: provider.id, purpose: 'link' }));
      // The browser is leaving for the provider; the page stays busy.
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) setError(t(`auth.error.${errorKind(err)}`));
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
  const identities = external.state === 'ready' ? external.identities : [];
  const unlinked =
    external.state === 'ready' ? external.providers.filter((p) => !identities.some((i) => i.provider === p.id)) : [];
  // Missing completely while no provider is switched on and nothing is linked.
  const showExternal = external.state !== 'loading' && (external.providers.length > 0 || identities.length > 0);

  return (
    <div className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <PageHeading>{t('auth.security.title')}</PageHeading>
        <Description className="text-body-large text-on-surface-variant">{t('auth.security.intro')}</Description>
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
        <Description className="text-body-medium text-on-surface-variant">{t('auth.security.passkeys.intro')}</Description>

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
                  <Hint name="security.removePasskey" blocked={last && t('auth.security.passkeys.lastReason')}>
                    <Button
                      variant="ghost"
                      className={cn(last && 'opacity-38')}
                      aria-label={t('auth.security.passkeys.removeLabel', { name: label(p) })}
                      aria-describedby={last ? 'last-passkey-reason' : undefined}
                      aria-disabled={last || undefined}
                      onClick={() => {
                        if (!last) setOpen({ kind: 'remove', passkey: p });
                      }}
                    >
                      <Trash2 aria-hidden="true" />
                      {t('auth.security.passkeys.remove')}
                    </Button>
                  </Hint>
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
        <Description className="text-body-medium text-on-surface-variant">{t('auth.security.totp.intro')}</Description>
        {totp ? (
          <>
            <p className="flex items-center gap-2 text-body-large">
              <ShieldCheck aria-hidden="true" className="size-5 text-primary" />
              {t('auth.security.totp.active')}
            </p>
            <Hint name="security.removeTotp">
              <Button
                variant="outline"
                className="self-start"
                aria-disabled={busy || undefined}
                onClick={() => setOpen({ kind: 'removeTotp' })}
              >
                <Trash2 aria-hidden="true" />
                {t('auth.security.totp.remove')}
              </Button>
            </Hint>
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

      {showExternal && (
        <section aria-labelledby="external-title" className={cardClass}>
          <div className="flex items-center gap-3">
            <LogIn aria-hidden="true" className="size-6 text-primary" />
            <h2 id="external-title" className="text-title-large">
              {t('auth.security.external.title')}
            </h2>
          </div>
          <Description className="text-body-medium text-on-surface-variant">{t('auth.security.external.intro')}</Description>
          {external.state === 'error' && (
            <div className="flex flex-col items-start gap-2">
              <p role="alert" className="text-body-medium text-error">
                {t('auth.security.external.loadError')}
              </p>
              <Button variant="outline" onClick={() => void reloadExternal()}>
                {t('auth.gate.retry')}
              </Button>
            </div>
          )}
          {identities.length > 0 && (
            <ul className="flex flex-col divide-y divide-outline-variant">
              {identities.map((i) => (
                <li
                  key={i.provider}
                  className="flex flex-col gap-2 py-3 medium:flex-row medium:items-center medium:justify-between"
                >
                  <div className="flex min-w-0 flex-col gap-1">
                    <p className="text-title-medium break-words">{i.name}</p>
                    <p className="text-body-small text-on-surface-variant">
                      {t('auth.security.external.linked', { date: date(i.createdAt) })}
                      {' · '}
                      {i.lastUsedAt
                        ? t('auth.security.passkeys.lastUsed', { date: date(i.lastUsedAt) })
                        : t('auth.security.passkeys.neverUsed')}
                    </p>
                  </div>
                  <Button
                    variant="ghost"
                    className="shrink-0 self-start medium:self-auto"
                    aria-label={t('auth.security.external.unlinkLabel', { name: i.name })}
                    aria-disabled={busy || undefined}
                    onClick={() => setOpen({ kind: 'unlink', identity: i })}
                  >
                    <Unlink aria-hidden="true" />
                    {t('auth.security.external.unlink')}
                  </Button>
                </li>
              ))}
            </ul>
          )}
          {external.state === 'ready' && identities.length === 0 && (
            <p className="text-body-large">{t('auth.security.external.none')}</p>
          )}
          <ExternalButtons
            providers={unlinked}
            label={(name) => t('auth.security.external.link', { name })}
            busy={busy}
            onPick={(p) => void startLink(p)}
          />
        </section>
      )}

      <Devices className={cardClass} />

      <section aria-labelledby="cli-title" className={cardClass}>
        <div className="flex items-center gap-3">
          <SquareTerminal aria-hidden="true" className="size-6 text-primary" />
          <h2 id="cli-title" className="text-title-large">
            {t('auth.security.cli.title')}
          </h2>
        </div>
        <Description className="text-body-medium text-on-surface-variant">{t('auth.security.cli.intro')}</Description>
        <Button className="self-start" aria-disabled={busy || undefined} onClick={() => void startCli()}>
          {t('auth.security.cli.create')}
        </Button>
      </section>

      <McpConnections className={cardClass} />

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
      <ConfirmDialog
        open={open.kind === 'unlink'}
        title={t('auth.security.external.unlinkTitle')}
        text={open.kind === 'unlink' ? t('auth.security.external.unlinkText', { name: open.identity.name }) : ''}
        confirm={t('auth.security.external.unlink')}
        onClose={() => setOpen({ kind: 'none' })}
        onConfirm={() => {
          if (open.kind !== 'unlink') return;
          const provider = open.identity.provider;
          setOpen({ kind: 'none' });
          void act(() => unlinkIdentity(provider), t('auth.security.external.unlinked'));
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

export function RenameDialog({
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

export function ConfirmDialog({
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
