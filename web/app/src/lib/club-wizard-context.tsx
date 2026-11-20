import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { getWizard, RIGHT_CLUB_WRITE, type Wizard } from './club';
import { grantsHave, useGrants } from './grants-context';

interface ClubWizardContextValue {
  /**
   * The state of the setup wizard: undefined while loading, null without
   * core.club.write (403), signed out or offline.
   */
  wizard: Wizard | null | undefined;
  /** Takes what the core stored after a PUT, so menu and home page follow at once. */
  setWizard: (wizard: Wizard) => void;
}

const ClubWizardContext = createContext<ClubWizardContextValue | null>(null);

/**
 * Loads GET /api/v1/club/wizard once for the signed-in shell. The desk
 * ('Not now' of its card) and the start page of the administration (its
 * reminder) share the answer instead of asking the core each. Known
 * rights without core.club.write ask nothing: the core would answer 403.
 */
export function ClubWizardProvider({ children }: { children: ReactNode }) {
  const grants = useGrants();
  const known = grants.state !== 'loading';
  const ask = grants.state === 'error' || grantsHave(grants, RIGHT_CLUB_WRITE);
  const [loaded, setWizardState] = useState<Wizard | null | undefined>(undefined);
  const wizard = known && !ask ? null : loaded;
  // A PUT that answered before the first GET is newer than that GET.
  const stored = useRef(false);

  useEffect(() => {
    if (!known || !ask) return;
    const controller = new AbortController();
    getWizard(controller.signal).then(
      (w) => {
        if (!controller.signal.aborted && !stored.current) setWizardState(w);
      },
      () => {
        if (!controller.signal.aborted && !stored.current) setWizardState(null);
      },
    );
    return () => controller.abort();
  }, [known, ask]);

  const setWizard = useCallback((next: Wizard) => {
    stored.current = true;
    setWizardState(next);
  }, []);

  const value = useMemo(() => ({ wizard, setWizard }), [wizard, setWizard]);
  return <ClubWizardContext value={value}>{children}</ClubWizardContext>;
}

export function useClubWizard(): ClubWizardContextValue {
  const value = useContext(ClubWizardContext);
  if (!value) throw new Error('useClubWizard needs a ClubWizardProvider');
  return value;
}
