import { useCallback, useEffect, useId, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { KeyRound, Pencil, Plus, Trash2, UserMinus } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { AddPasskeyDialog } from '@/components/add-passkey-dialog';
import { DataExportPanel } from '@/components/data-export-panel';
import { GuestAppList, useGuestApps } from '@/components/guest-apps';
import { GuestLayout } from '@/components/guest-layout';
import { GuestPasskeyReminder, useGuestPasskeys } from '@/components/guest-passkey';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { SignOutButton } from '@/components/sign-out-button';
import { TextField } from '@/components/text-field';
import { wrapButtonClass } from '@/components/wrap-button';
import { OFFERED, type Language } from '@/i18n';
import { saveAccountLanguage } from '@/lib/account-language';
import { addPasskey, ApiError, needsReauth, removePasskey, type PasskeyInfo } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { guestErrorKey, leaveHost, listHosts, saveDisplayName, type Host } from '@/lib/guests';
import { useSettings } from '@/lib/settings-context';
import { ConfirmDialog, RenameDialog } from './security';

const cardClass = 'flex flex-col gap-4 rounded-large bg-surface-container-low p-4 medium:p-6';

type Hosts = { state: 'loading' } | { state: 'error' } | { state: 'ready'; hosts: Host[] };

type Open =
  | { kind: 'none' }
  | { kind: 'add' }
  | { kind: 'rename'; passkey: PasskeyInfo }
  | { kind: 'remove'; passkey: PasskeyInfo }
  | { kind: 'leave'; host: Host; last: boolean };

/**
 * "My guest access": what a guest can change itself – display name,
 * language, passkeys, its hosts – and its access report (Art. 15, 17, 21
 * GDPR without going through the club). Only endpoints of the guest
 * allowlist of the core (auth.GuestRoutes).
 */
export function GuestAccessPage() {
  const { t, i18n } = useTranslation();
  const { auth, refresh } = useAuth();
  const { settings, update } = useSettings();
  const me = auth.state === 'guest' ? auth.me : undefined;
  const { passkeys, reload: reloadPasskeys } = useGuestPasskeys();
  const apps = useGuestApps();
  const { withReauth, dialog: reauthDialog } = useReauth(false);
  const [hosts, setHosts] = useState<Hosts>({ state: 'loading' });
  const [name, setName] = useState(me?.displayName ?? '');
  const [nameError, setNameError] = useState('');
  const [open, setOpen] = useState<Open>({ kind: 'none' });
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [signOutError, setSignOutError] = useState('');
  const languageId = useId();

  const reloadHosts = useCallback(async () => {
    try {
      setHosts({ state: 'ready', hosts: await listHosts() });
    } catch {
      setHosts({ state: 'error' });
    }
  }, []);

  useEffect(() => {
    void reloadHosts();
  }, [reloadHosts]);

  const date = (iso: string) => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium' }).format(new Date(iso));
  const label = (p: PasskeyInfo) => p.name || t('auth.security.passkeys.unnamed', { date: date(p.createdAt) });

  /** Runs one change and reports it in the live regions of the page. */
  async function act(action: () => Promise<unknown>, done: string, report: (msg: string) => void = setError): Promise<boolean> {
    if (busy) return false;
    setBusy(true);
    setStatus('');
    setError('');
    report('');
    try {
      await action();
      setStatus(done);
      return true;
    } catch (err) {
      if (!(err instanceof ReauthCancelled)) report(t(needsReauth(err) ? 'guests.passkey.window' : guestErrorKey(err)));
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function submitName(e: FormEvent) {
    e.preventDefault();
    if (!name.trim()) {
      setNameError(t('auth.setup.nameErrors.required'));
      return;
    }
    setNameError('');
    if (busy) return;
    setBusy(true);
    setStatus('');
    setError('');
    try {
      const saved = await saveDisplayName(name.trim());
      setName(saved.displayName);
      setStatus(t('guestAccess.name.saved'));
      await refresh();
    } catch (err) {
      if (err instanceof ApiError && err.code === 'invalid') {
        const reason = err.fields.display_name ?? 'invalid_chars';
        setNameError(t(`auth.setup.nameErrors.${reason}`, t('auth.setup.nameErrors.invalid_chars')));
      } else {
        setError(t(guestErrorKey(err)));
      }
    } finally {
      setBusy(false);
    }
  }

  function chooseLanguage(language: Language) {
    update({ language });
    setStatus('');
    setError('');
    saveAccountLanguage(language).then(
      () => setStatus(t('guestAccess.language.saved')),
      () => setError(t('settings.language.saveFailed')),
    );
  }

  const list = passkeys.state === 'ready' ? passkeys.passkeys : [];
  const hostList = hosts.state === 'ready' ? hosts.hosts : [];

  return (
    <GuestLayout title={t('guestAccess.title')} docTitle={t('guestAccess.title')}>
      <p className="text-body-large text-on-surface-variant">{t('guestAccess.intro')}</p>
      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>

      {me && <GuestPasskeyReminder account={me.id} passkeys={passkeys} reload={reloadPasskeys} />}

      <section aria-labelledby="guest-apps-title" className={cardClass}>
        <h2 id="guest-apps-title" className="text-title-large">
          {t('guestAccess.apps.title')}
        </h2>
        {apps.state === 'loading' && (
          <p role="status" className="text-body-medium">
            {t('guestAccess.apps.loading')}
          </p>
        )}
        {apps.state === 'error' && <p className="text-body-medium">{t('guestAccess.apps.error')}</p>}
        {apps.state === 'ready' && apps.apps.length === 0 && <p className="text-body-medium">{t('guestAccess.apps.none')}</p>}
        {apps.state === 'ready' && apps.apps.length > 0 && <GuestAppList apps={apps.apps} account={me?.id ?? ''} labelledBy="guest-apps-title" />}
      </section>

      <section aria-labelledby="guest-name-title" className={cardClass}>
        <h2 id="guest-name-title" className="text-title-large">
          {t('guestAccess.name.title')}
        </h2>
        <form noValidate onSubmit={(e) => void submitName(e)} className="flex flex-col gap-3">
          <TextField
            label={t('guestAccess.name.label')}
            hint={t('guestAccess.name.hint')}
            error={nameError || undefined}
            name="display_name"
            autoComplete="nickname"
            maxLength={64}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <Button type="submit" variant="outline" className="self-start" aria-disabled={busy || undefined}>
            {t('guestAccess.name.save')}
          </Button>
        </form>
      </section>

      <section aria-labelledby={languageId} className={cardClass}>
        <h2 id={languageId} className="text-title-large">
          {t('settings.language.label')}
        </h2>
        <fieldset className="flex flex-col">
          <legend className="sr-only">{t('settings.language.label')}</legend>
          {OFFERED.map((language) => (
            <label
              key={language}
              lang={language}
              className="flex min-h-12 cursor-pointer items-center gap-3 rounded-small px-3 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring"
            >
              <input
                type="radio"
                name="guest-language"
                value={language}
                checked={settings.language === language}
                onChange={() => chooseLanguage(language)}
                className="size-5 accent-primary"
              />
              {t(`language.${language}`)}
            </label>
          ))}
        </fieldset>
      </section>

      <section aria-labelledby="guest-passkeys-title" className={cardClass}>
        <div className="flex items-center gap-3">
          <KeyRound aria-hidden="true" className="size-6 text-primary" />
          <h2 id="guest-passkeys-title" className="text-title-large">
            {t('guestAccess.passkeys.title')}
          </h2>
        </div>
        <p className="text-body-medium text-on-surface-variant">{t('guestAccess.passkeys.intro')}</p>
        {passkeys.state === 'loading' && (
          <p role="status" className="text-body-medium">
            {t('auth.security.loading')}
          </p>
        )}
        {passkeys.state === 'error' && (
          <div className="flex flex-col items-start gap-2">
            <p role="alert" className="text-body-medium text-error">
              {t('auth.security.loadError')}
            </p>
            <Button variant="outline" onClick={() => void reloadPasskeys()}>
              {t('auth.gate.retry')}
            </Button>
          </div>
        )}
        {passkeys.state === 'ready' && list.length === 0 && (
          <p className="text-body-medium">{t('guestAccess.passkeys.none')}</p>
        )}
        {list.length > 0 && (
          <ul className="flex flex-col divide-y divide-outline-variant">
            {list.map((p) => (
              <li key={p.id} className="flex flex-col gap-2 py-3">
                <p className="text-title-medium wrap-anywhere">{label(p)}</p>
                <p className="text-body-small text-on-surface-variant">{t('auth.security.passkeys.created', { date: date(p.createdAt) })}</p>
                <div className="flex flex-wrap gap-1">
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
        {passkeys.state === 'ready' &&
          (passkeys.canAdd ? (
            <Button className={`self-start ${wrapButtonClass}`} aria-disabled={busy || undefined} onClick={() => setOpen({ kind: 'add' })}>
              <Plus aria-hidden="true" />
              {t('guestAccess.passkeys.add')}
            </Button>
          ) : (
            <p className="text-body-medium text-on-surface-variant">{t('guestAccess.passkeys.windowClosed')}</p>
          ))}
      </section>

      <section aria-labelledby="guest-hosts-title" className={cardClass}>
        <h2 id="guest-hosts-title" className="text-title-large">
          {t('guestAccess.hosts.title')}
        </h2>
        <p className="text-body-medium text-on-surface-variant">{t('guestAccess.hosts.intro')}</p>
        {hosts.state === 'loading' && (
          <p role="status" className="text-body-medium">
            {t('guestStart.loading')}
          </p>
        )}
        {hosts.state === 'error' && (
          <div className="flex flex-col items-start gap-2">
            <p role="alert" className="text-body-medium text-error">
              {t('guestStart.error')}
            </p>
            <Button variant="outline" onClick={() => void reloadHosts()}>
              {t('auth.gate.retry')}
            </Button>
          </div>
        )}
        {hostList.length > 0 && (
          <ul className="flex flex-col divide-y divide-outline-variant">
            {hostList.map((h) => (
              <li key={h.id} className="flex flex-col gap-2 py-3 medium:flex-row medium:items-center medium:justify-between">
                <div className="flex min-w-0 flex-col gap-1">
                  <p className="text-title-medium wrap-anywhere">{h.name}</p>
                  <p className="text-body-small text-on-surface-variant">{t('guestAccess.hosts.since', { date: date(h.since) })}</p>
                </div>
                <Button
                  variant="ghost"
                  className="self-start medium:self-auto"
                  aria-label={t('guestAccess.hosts.leaveLabel', { name: h.name })}
                  onClick={() => setOpen({ kind: 'leave', host: h, last: hostList.length === 1 })}
                >
                  <UserMinus aria-hidden="true" />
                  {t('guestAccess.hosts.leave')}
                </Button>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section aria-labelledby="guest-data-title" className={cardClass}>
        <h2 id="guest-data-title" className="text-title-large">
          {t('dataExport.page.title')}
        </h2>
        <p className="text-body-medium">{t('dataExport.page.what')}</p>
        <DataExportPanel />
      </section>

      <div className="flex flex-col gap-2">
        <SignOutButton variant="outline" onError={setSignOutError} />
        <div aria-live="assertive" className="text-body-medium text-error empty:hidden">
          {signOutError}
        </div>
      </div>

      <AddPasskeyDialog
        open={open.kind === 'add'}
        onClose={() => setOpen({ kind: 'none' })}
        onAdd={(passkeyName, signal, report) =>
          act(() => withReauth(() => addPasskey(passkeyName, signal)), t('auth.security.passkeys.added'), report).then((ok) => {
            if (ok) {
              setOpen({ kind: 'none' });
              void reloadPasskeys();
            }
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
          void reloadPasskeys();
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
          void act(() => removePasskey(id), t('auth.security.passkeys.removed')).then(() => reloadPasskeys());
        }}
      />
      <ConfirmDialog
        open={open.kind === 'leave'}
        title={t('guestAccess.hosts.leaveTitle')}
        text={
          open.kind === 'leave'
            ? open.last
              ? t('guestAccess.hosts.leaveLast', { name: open.host.name })
              : t('guestAccess.hosts.leaveText', { name: open.host.name })
            : ''
        }
        confirm={t('guestAccess.hosts.leave')}
        onClose={() => setOpen({ kind: 'none' })}
        onConfirm={() => {
          if (open.kind !== 'leave') return;
          const { host, last } = open;
          setOpen({ kind: 'none' });
          void act(() => leaveHost(host.id), t('guestAccess.hosts.left')).then((ok) => {
            // The last host is gone: the core has locked the account and ended its sessions.
            if (ok && last) void refresh();
            else void reloadHosts();
          });
        }}
      />
      {reauthDialog}
    </GuestLayout>
  );
}
