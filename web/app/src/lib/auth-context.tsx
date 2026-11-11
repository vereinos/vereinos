import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { fetchStatus, signOut as apiSignOut, type AuthStatus } from './auth';
import { clearLater, forgetAllDevices, forgetThisDevice } from './push';
import { clearNotice } from './second-factor-notice';
import { forgetStored as forgetTransport } from './transport';

export type AuthState =
  | { state: 'loading' }
  | { state: 'error' }
  | { state: 'ready'; status: AuthStatus };

interface AuthContextValue {
  auth: AuthState;
  /** Reads GET /status again, e.g. after signing in. */
  refresh: () => Promise<void>;
  /** Ends this session (or all sessions); the guard then shows the sign-in page. */
  signOut: (everywhere?: boolean) => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [auth, setAuth] = useState<AuthState>({ state: 'loading' });

  const signedIn = useRef(false);
  signedIn.current = auth.state === 'ready' && auth.status.authenticated;

  const refresh = useCallback(async () => {
    try {
      const status = await fetchStatus();
      // A new sign-in: "Later" in the push hint and in the transport is over.
      if (status.authenticated && !signedIn.current) {
        clearLater();
        forgetTransport();
      }
      setAuth({ state: 'ready', status });
    } catch {
      setAuth({ state: 'error' });
    }
  }, []);

  useEffect(() => {
    let active = true;
    fetchStatus().then(
      (status) => active && setAuth({ state: 'ready', status }),
      () => active && setAuth({ state: 'error' }),
    );
    return () => {
      active = false;
    };
  }, []);

  const signOut = useCallback(async (everywhere = false) => {
    // While the session still holds: this device gets no push any more;
    // signing out everywhere signs off every device of the account.
    if (everywhere) await forgetAllDevices();
    await forgetThisDevice();
    await apiSignOut(everywhere);
    clearNotice();
    forgetTransport();
    setAuth({ state: 'ready', status: { setupRequired: false, authenticated: false } });
  }, []);

  const value = useMemo(() => ({ auth, refresh, signOut }), [auth, refresh, signOut]);
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth needs an AuthProvider');
  return ctx;
}
