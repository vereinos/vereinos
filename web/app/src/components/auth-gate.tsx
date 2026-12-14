import { useEffect, useRef, useState } from 'react';
import { Navigate, Outlet, useLocation } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { useAuth } from '@/lib/auth-context';
import { BACKUP_PATH } from '@/lib/backup';
import { clearReturnToBackup, returnToBackupPending } from '@/lib/backup-restore';
import { CLUB_WIZARD_PATH } from '@/lib/club';
import { GUEST_START_PATH, isGuestPath } from '@/lib/guests';
import { ContinueToModule } from '@/components/continue-to-module';
import { continuePath } from '@/pages/sign-in';
import { SecondFactorRequiredPage } from '@/pages/second-factor-required';

export const SETUP_PATH = '/einrichten';
export const SIGN_IN_PATH = '/anmelden';

/**
 * Sends every page to setup or sign-in until there is a session. A guest
 * gets only the guest pages (/gast/…): no shell, no desk, no club
 * functions; the core allows it nothing else either.
 */
export function AuthGate() {
  const { t } = useTranslation();
  const { auth, refresh } = useAuth();
  const { pathname, search } = useLocation();
  const [retrying, setRetrying] = useState(false);
  // Set once the core asked for the first setup: the next session is the
  // account just created, which goes on to the club wizard.
  const setUpHere = useRef(false);
  // After a restore the sign-in leads back to the Backup page with its result;
  // the target is fixed, never from the URL. A `weiter` of a module goes first.
  const toBackup =
    auth.state === 'ready' &&
    auth.status.authenticated &&
    !auth.status.setupRequired &&
    pathname === SIGN_IN_PATH &&
    !new URLSearchParams(search).has('weiter') &&
    returnToBackupPending();
  useEffect(() => {
    if (toBackup) clearReturnToBackup();
  }, [toBackup]);

  if (auth.state === 'loading') {
    return (
      <div className="flex min-h-dvh items-center justify-center bg-background p-4 text-foreground">
        <p role="status" className="text-body-large">
          {t('auth.gate.loading')}
        </p>
      </div>
    );
  }
  if (auth.state === 'error') {
    return (
      <div className="flex min-h-dvh items-center justify-center bg-background p-4 text-foreground">
        <main id="main" className="flex max-w-lg flex-col items-start gap-4">
          <h1 className="text-headline-small">{t('auth.gate.errorTitle')}</h1>
          <p role="alert" className="text-body-large">
            {t('auth.gate.error')}
          </p>
          <Button
            disabled={retrying}
            onClick={() => {
              setRetrying(true);
              void refresh().finally(() => setRetrying(false));
            }}
          >
            {t('auth.gate.retry')}
          </Button>
        </main>
      </div>
    );
  }

  if (auth.state === 'guest') {
    return isGuestPath(pathname) ? <Outlet /> : <Navigate to={GUEST_START_PATH} replace />;
  }
  const { status } = auth;
  if (status.setupRequired) {
    setUpHere.current = true;
    return pathname === SETUP_PATH ? <Outlet /> : <Navigate to={SETUP_PATH} replace />;
  }
  if (!status.authenticated) {
    // The query stays, e.g. `weiter` for the sign-in of a module.
    return pathname === SIGN_IN_PATH ? <Outlet /> : <Navigate to={{ pathname: SIGN_IN_PATH, search }} replace />;
  }
  if (pathname === SETUP_PATH && setUpHere.current) {
    return <Navigate to={CLUB_WIZARD_PATH} replace />;
  }
  // The core allows nothing else until a passkey or authenticator app is set up.
  const enforced = status.account?.secondFactor?.enforced;
  if (pathname === SIGN_IN_PATH && !enforced) {
    // A module's sign-in arrives here with a session the core did not see:
    // the strict cookie is not sent on a navigation from another site.
    const next = continuePath(new URLSearchParams(search).get('weiter'));
    if (next) return <ContinueToModule to={next} />;
  }
  if (toBackup) {
    return <Navigate to={BACKUP_PATH} replace />;
  }
  if (pathname === SETUP_PATH || pathname === SIGN_IN_PATH || isGuestPath(pathname)) {
    return <Navigate to="/" replace />;
  }
  if (enforced) {
    return <SecondFactorRequiredPage />;
  }
  return <Outlet />;
}
