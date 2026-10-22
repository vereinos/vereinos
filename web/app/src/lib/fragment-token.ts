import { useEffect, useState } from 'react';
import { useLocation } from 'react-router';

/**
 * Takes the token from the fragment of a link (recovery, invitation) once
 * and removes it from the address, so it stays out of the history and of
 * bookmarks.
 */
export function useFragmentToken(): string {
  const location = useLocation();
  const [token] = useState(() => (location.hash || window.location.hash).replace(/^#/, ''));
  useEffect(() => {
    if (window.location.hash) {
      window.history.replaceState(window.history.state, '', window.location.pathname + window.location.search);
    }
  }, []);
  return token;
}
