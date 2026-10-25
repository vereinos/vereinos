import { createContext, useContext, useEffect, useState, type ReactNode } from 'react';
import { useAuth } from './auth-context';
import { hasRight, ownGrants, type Grants } from './roles';

/**
 * The core rights of the signed-in account:
 * - loading: not known yet (also without a session);
 * - ready: the answer of GET /api/v1/me/rights;
 * - error: the request failed. Pages then load as usual and the API decides
 *   (a 403 shows "Forbidden" there); only the navigation stays small.
 */
export type GrantsState = { state: 'loading' } | { state: 'ready'; grants: Grants } | { state: 'error' };

const GrantsContext = createContext<GrantsState | null>(null);
const LOADING: GrantsState = { state: 'loading' };

/**
 * Loads the own rights again whenever the account changes: signing in,
 * signing out, another account. A session that may only set up a second
 * factor has no rights to ask for.
 */
export function GrantsProvider({ children }: { children: ReactNode }) {
  const { auth } = useAuth();
  const status = auth.state === 'ready' ? auth.status : undefined;
  const accountId =
    status?.authenticated && !status.account?.secondFactor?.enforced ? (status.account?.id ?? '') : undefined;
  const [loaded, setLoaded] = useState<{ account: string; state: GrantsState } | undefined>(undefined);

  useEffect(() => {
    if (accountId === undefined) return;
    const controller = new AbortController();
    ownGrants(controller.signal).then(
      (grants) => {
        if (!controller.signal.aborted) setLoaded({ account: accountId, state: { state: 'ready', grants } });
      },
      () => {
        if (!controller.signal.aborted) setLoaded({ account: accountId, state: { state: 'error' } });
      },
    );
    return () => controller.abort();
  }, [accountId]);

  // An answer for another account never counts, not even for one render.
  const value: GrantsState = loaded && loaded.account === accountId ? loaded.state : LOADING;
  return <GrantsContext value={value}>{children}</GrantsContext>;
}

export function useGrants(): GrantsState {
  const value = useContext(GrantsContext);
  if (!value) throw new Error('useGrants needs a GrantsProvider');
  return value;
}

/** Whether the loaded rights hold right; false while they are not known. */
export function grantsHave(state: GrantsState, right: string): boolean {
  return state.state === 'ready' && hasRight(state.grants, right);
}
