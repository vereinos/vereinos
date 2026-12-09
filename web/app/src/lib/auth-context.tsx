import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { fetchStatus, signOut as apiSignOut, type AuthStatus } from './auth';
import { forgetDesktopViews } from './desktop-only';
import { fetchMe, type Me } from './guests';
import { clearPendingInstall } from './module-next-steps';
import { clearChangeDraft } from './person-change';
import { clearDraft as clearPersonDraft } from './person-wizard';
import { clearPublisherDraft } from './publishers';
import { clearLater, forgetAllDevices, forgetThisDevice } from './push';
import { clearNotice } from './second-factor-notice';
import { forgetStored as forgetTransport } from './transport';

/**
 * guest: a guest account is signed in. GET /status reports guests as signed
 * out (the core keeps them out of everything but its allowlist), so the
 * state comes from GET /me.
 */
export type AuthState =
  | { state: 'loading' }
  | { state: 'error' }
  | { state: 'ready'; status: AuthStatus }
  | { state: 'guest'; me: Me };

/**
 * Reads GET /status and, without a session, GET /me, which a guest's
 * session passes. If /me fails, the browser counts as signed out: the
 * core decides anyway, and a guest then just sees the sign-in page.
 */
async function load(): Promise<AuthState> {
  const status = await fetchStatus();
  if (status.authenticated || status.setupRequired) return { state: 'ready', status };
  try {
    const me = await fetchMe();
    if (me.kind === 'guest') return { state: 'guest', me };
  } catch {
    // 401 without a session; anything else counts the same.
  }
  return { state: 'ready', status };
}

interface AuthContextValue {
  auth: AuthState;
  /** Reads GET /status (and GET /me) again, e.g. after signing in. */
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
      const next = await load();
      // A new sign-in: "Later" in the push hint and in the transport is over,
      // and a draft of "Person einrichten" left by a session that ended
      // without signing out may be another account's.
      if (next.state === 'ready' && next.status.authenticated && !signedIn.current) {
        clearLater();
        forgetTransport();
        clearPersonDraft();
        clearChangeDraft();
      }
      setAuth(next);
    } catch {
      setAuth({ state: 'error' });
    }
  }, []);

  useEffect(() => {
    let active = true;
    load().then(
      (next) => active && setAuth(next),
      () => active && setAuth({ state: 'error' }),
    );
    return () => {
      active = false;
    };
  }, []);

  const signOut = useCallback(async (everywhere = false) => {
    // Even if signing out fails: the exceptions of this tab end here, and
    // no roles chosen with a running install are taken over for the next
    // account, and the next one does not resume this one's assistant.
    forgetDesktopViews();
    clearPersonDraft();
    clearChangeDraft();
    clearPendingInstall();
    clearPublisherDraft();
    // While the session still holds: this device gets no push any more;
    // signing out everywhere signs off every device of the account.
    if (everywhere) await forgetAllDevices();
    await forgetThisDevice();
    await apiSignOut(everywhere);
    clearNotice();
    forgetTransport();
    setAuth((prev) => ({
      state: 'ready',
      status: {
        setupRequired: false,
        authenticated: false,
        publicOrigin: prev.state === 'ready' ? prev.status.publicOrigin : undefined,
      },
    }));
  }, []);

  const value = useMemo(() => ({ auth, refresh, signOut }), [auth, refresh, signOut]);
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth needs an AuthProvider');
  return ctx;
}
