import { useState } from 'react';
import { Navigate, Outlet, useLocation } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { useAuth } from '@/lib/auth-context';

export const SETUP_PATH = '/einrichten';
export const SIGN_IN_PATH = '/anmelden';

/** Sends every page to setup or sign-in until there is a session. */
export function AuthGate() {
  const { t } = useTranslation();
  const { auth, refresh } = useAuth();
  const { pathname } = useLocation();
  const [retrying, setRetrying] = useState(false);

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

  const { status } = auth;
  if (status.setupRequired) {
    return pathname === SETUP_PATH ? <Outlet /> : <Navigate to={SETUP_PATH} replace />;
  }
  if (!status.authenticated) {
    return pathname === SIGN_IN_PATH ? <Outlet /> : <Navigate to={SIGN_IN_PATH} replace />;
  }
  if (pathname === SETUP_PATH || pathname === SIGN_IN_PATH) {
    return <Navigate to="/" replace />;
  }
  return <Outlet />;
}
