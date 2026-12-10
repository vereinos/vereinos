import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { LogOut, MonitorSmartphone } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { errorKind, listSessions, revokeSession, type SessionInfo } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { helpHref } from '@/lib/help';
import { Dialog } from './dialog';
import { HelpLink } from './help-link';
import { Hint } from './hint';

type Load = { state: 'loading' } | { state: 'error' } | { state: 'ready'; sessions: SessionInfo[] };

/** What the confirmation is about: this device or every device. */
type Confirm = { kind: 'none' } | { kind: 'this' } | { kind: 'everywhere' };

/**
 * "Devices" on the security page: where the account is signed in, with
 * "Sign out" per device and "Sign out everywhere". Signing out this device
 * or everywhere asks first and ends at the sign-in page.
 */
export function Devices({ className }: { className: string }) {
  const { t, i18n } = useTranslation();
  const { signOut } = useAuth();
  const [load, setLoad] = useState<Load>({ state: 'loading' });
  const [confirm, setConfirm] = useState<Confirm>({ kind: 'none' });
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');

  const reload = useCallback(async () => {
    try {
      setLoad({ state: 'ready', sessions: await listSessions() });
    } catch {
      setLoad({ state: 'error' });
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  const dateTime = (iso: string) =>
    new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso));
  const date = (iso: string) => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium' }).format(new Date(iso));
  const name = (s: SessionInfo) => s.deviceName || t('auth.security.devices.unknown');

  async function run(action: () => Promise<void>, done?: string) {
    if (busy) return;
    setBusy(true);
    setError('');
    setStatus('');
    try {
      await action();
      if (done) {
        setStatus(done);
        await reload();
      }
    } catch (err) {
      setError(t(`auth.error.${errorKind(err)}`));
      await reload();
    } finally {
      setBusy(false);
    }
  }

  function signOutDevice(s: SessionInfo) {
    if (s.current) {
      setConfirm({ kind: 'this' });
      return;
    }
    void run(() => revokeSession(s.id), t('auth.security.devices.signedOut'));
  }

  function confirmed() {
    const everywhere = confirm.kind === 'everywhere';
    setConfirm({ kind: 'none' });
    // The app shows the sign-in page once the session is gone.
    void run(() => signOut(everywhere));
  }

  const sessions = load.state === 'ready' ? load.sessions : [];

  return (
    <section aria-labelledby="devices-title" className={className}>
      <div className="flex items-center gap-3">
        <MonitorSmartphone aria-hidden="true" className="size-6 text-primary" />
        <h2 id="devices-title" className="text-title-large">
          {t('auth.security.devices.title')}
        </h2>
      </div>
      <p className="text-body-medium text-on-surface-variant">{t('auth.security.devices.intro')}</p>
      <div aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
        {status}
      </div>
      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden">
        {error}
      </div>
      {load.state === 'loading' && (
        <p role="status" className="text-body-medium">
          {t('auth.security.devices.loading')}
        </p>
      )}
      {load.state === 'error' && (
        <div className="flex flex-col items-start gap-2">
          <p role="alert" className="text-body-medium text-error">
            {t('auth.security.devices.loadError')}
          </p>
          <Button variant="outline" onClick={() => void reload()}>
            {t('auth.gate.retry')}
          </Button>
        </div>
      )}
      {load.state === 'ready' && sessions.length === 0 && (
        <p className="text-body-medium text-on-surface-variant">{t('auth.security.devices.empty')}</p>
      )}
      {sessions.length > 0 && (
        <ul className="flex flex-col divide-y divide-outline-variant">
          {sessions.map((s) => (
            <li key={s.id} className="flex flex-col gap-2 py-3 medium:flex-row medium:items-center medium:justify-between">
              <div className="flex min-w-0 flex-col gap-1">
                <p className="flex flex-wrap items-center gap-2 text-title-medium break-words">
                  {name(s)}
                  {s.current && (
                    <span className="rounded-small bg-secondary-container px-2 text-label-medium text-on-secondary-container">
                      {t('auth.security.devices.thisDevice')}
                    </span>
                  )}
                  {s.remember && (
                    <span className="rounded-small bg-tertiary-container px-2 text-label-medium text-on-tertiary-container">
                      {t('auth.security.devices.stays')}
                    </span>
                  )}
                </p>
                <p className="text-body-small text-on-surface-variant">
                  {t('auth.security.devices.lastUsed', { date: dateTime(s.lastSeenAt) })}
                  {' · '}
                  {t('auth.security.devices.until', { date: date(s.expiresAt) })}
                </p>
              </div>
              <Hint name="security.signOutDevice">
                <Button
                  variant="ghost"
                  className="shrink-0 self-start medium:self-auto"
                  aria-label={t('auth.security.devices.signOutLabel', {
                    name: s.current ? `${name(s)} (${t('auth.security.devices.thisDevice')})` : name(s),
                  })}
                  aria-disabled={busy || undefined}
                  onClick={() => signOutDevice(s)}
                >
                  <LogOut aria-hidden="true" />
                  {t('auth.security.devices.signOut')}
                </Button>
              </Hint>
            </li>
          ))}
        </ul>
      )}
      <div className="flex flex-col items-start gap-2">
        <Hint name="security.signOutEverywhere">
          <Button variant="outline" aria-disabled={busy || undefined} onClick={() => setConfirm({ kind: 'everywhere' })}>
            <LogOut aria-hidden="true" />
            {t('auth.security.devices.signOutEverywhere')}
          </Button>
        </Hint>
        <HelpLink href={helpHref('angemeldet-bleiben', 'geraete')}>{t('auth.security.devices.help')}</HelpLink>
      </div>
      <Dialog
        open={confirm.kind !== 'none'}
        role="alertdialog"
        title={t(confirm.kind === 'this' ? 'auth.security.devices.thisTitle' : 'auth.security.devices.everywhereTitle')}
        onClose={() => setConfirm({ kind: 'none' })}
      >
        <p className="text-body-medium">
          {t(confirm.kind === 'this' ? 'auth.security.devices.thisText' : 'auth.security.devices.everywhereText')}
        </p>
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" onClick={() => setConfirm({ kind: 'none' })}>
            {t('auth.cancel')}
          </Button>
          <Button variant="destructive" onClick={confirmed}>
            {t(confirm.kind === 'this' ? 'auth.security.devices.signOut' : 'auth.security.devices.signOutEverywhere')}
          </Button>
        </div>
      </Dialog>
    </section>
  );
}
