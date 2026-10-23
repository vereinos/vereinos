import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { fetchStatus, signOut as apiSignOut, type AuthStatus } from './auth';
import { clearNotice } from './second-factor-notice';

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

  const refresh = useCallback(async () => {
    try {
      setAuth({ state: 'ready', status: await fetchStatus() });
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
    await apiSignOut(everywhere);
    clearNotice();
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
