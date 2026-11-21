import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react';
import { useAuth } from './auth-context';
import { hasRight, hasRightSomewhere, ownGrants, type Grants } from './roles';

/**
 * The core rights of the signed-in account:
 * - loading: not known yet (also without a session);
 * - ready: the answer of GET /api/v1/me/rights;
 * - error: the request failed. Pages then load as usual and the API decides
 *   (a 403 shows "Forbidden" there); the start page of the administration
 *   offers to try again.
 */
export type GrantsState = { state: 'loading' } | { state: 'ready'; grants: Grants } | { state: 'error' };

const GrantsContext = createContext<GrantsState | null>(null);
type Reload = (showLoading?: boolean) => void;
const ReloadContext = createContext<Reload | null>(null);
const LOADING: GrantsState = { state: 'loading' };

/**
 * Loads the own rights whenever the account changes (signing in, signing
 * out, another account) and again on reload(): when the window becomes
 * visible again, when Forbidden shows (also after a 403 of an API) and on
 * "try again". A session that may only set up a second factor has no
 * rights to ask for.
 *
 * A reload keeps what is known until the answer is there and when it
 * fails, so nothing flickers and no page is mounted anew; otherwise a
 * page answering 403 while the rights cannot be loaded would ask again
 * and again. Only reload(true), the explicit "try again", shows loading
 * after an error.
 */
export function GrantsProvider({ children }: { children: ReactNode }) {
  const { auth } = useAuth();
  const status = auth.state === 'ready' ? auth.status : undefined;
  const accountId =
    status?.authenticated && !status.account?.secondFactor?.enforced ? (status.account?.id ?? '') : undefined;
  const [loaded, setLoaded] = useState<{ account: string; state: GrantsState } | undefined>(undefined);
  const [generation, setGeneration] = useState(0);

  useEffect(() => {
    if (accountId === undefined) return;
    const controller = new AbortController();
    ownGrants(controller.signal).then(
      (grants) => {
        if (!controller.signal.aborted) setLoaded({ account: accountId, state: { state: 'ready', grants } });
      },
      () => {
        if (controller.signal.aborted) return;
        // Known rights or a known error stay as they are.
        setLoaded((prev) => (prev?.account === accountId ? prev : { account: accountId, state: { state: 'error' } }));
      },
    );
    return () => controller.abort();
  }, [accountId, generation]);

  const reload = useCallback((showLoading = false) => {
    if (showLoading) setLoaded((prev) => (prev?.state.state === 'error' ? undefined : prev));
    setGeneration((g) => g + 1);
  }, []);

  // Roles may change while the app is open: ask again on coming back to it.
  useEffect(() => {
    if (accountId === undefined) return;
    const onVisible = () => {
      if (document.visibilityState === 'visible') reload();
    };
    document.addEventListener('visibilitychange', onVisible);
    return () => document.removeEventListener('visibilitychange', onVisible);
  }, [accountId, reload]);

  // An answer for another account never counts, not even for one render.
  const value: GrantsState = loaded && loaded.account === accountId ? loaded.state : LOADING;
  return (
    <ReloadContext value={reload}>
      <GrantsContext value={value}>{children}</GrantsContext>
    </ReloadContext>
  );
}

export function useGrants(): GrantsState {
  const value = useContext(GrantsContext);
  if (!value) throw new Error('useGrants needs a GrantsProvider');
  return value;
}

/**
 * Asks GET /api/v1/me/rights again; showLoading turns an error back into
 * loading meanwhile. A no-op outside a GrantsProvider.
 */
export function useReloadGrants(): Reload {
  return useContext(ReloadContext) ?? noop;
}

function noop() {}

/** Whether the loaded rights hold right; false while they are not known. */
export function grantsHave(state: GrantsState, right: string): boolean {
  return state.state === 'ready' && hasRight(state.grants, right);
}

/** Whether the loaded rights hold right club-wide or for some departments; false while they are not known. */
export function grantsHaveSomewhere(state: GrantsState, right: string): boolean {
  return state.state === 'ready' && hasRightSomewhere(state.grants, right);
}
