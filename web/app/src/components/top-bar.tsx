import { type RefObject, useEffect, useRef } from 'react';
// Registers <vos-topbar>: the same code the core serves to modules as
// /sdk/topbar.v1.js, built into the app instead of loaded a second way.
import { ADMIN_AREA, PROFILE_EVENT, type VosTopbar } from '@vereinos/topbar';

declare module 'react' {
  namespace JSX {
    interface IntrinsicElements {
      'vos-topbar': {
        ref?: RefObject<VosTopbar | null>;
        area?: string;
        'display-name'?: string;
        'profile-expanded'?: string;
        'profile-settings'?: string;
      };
    }
  }
}

/**
 * The shared top bar in the core. Its profile button opens the core's
 * settings menu (onProfile) instead of the small menu modules get. In the
 * administration (admin) it names the app "Verwaltung" and marks its tile.
 */
export function TopBar({
  barRef,
  admin = false,
  displayName,
  profileExpanded,
  onProfile,
}: {
  barRef: RefObject<VosTopbar | null>;
  admin?: boolean;
  displayName?: string;
  profileExpanded: boolean;
  onProfile: () => void;
}) {
  const handler = useRef(onProfile);
  useEffect(() => {
    handler.current = onProfile;
  }, [onProfile]);

  useEffect(() => {
    const bar = barRef.current;
    if (!bar) return;
    const listener = (e: Event) => {
      e.preventDefault();
      handler.current();
    };
    bar.addEventListener(PROFILE_EVENT, listener);
    return () => bar.removeEventListener(PROFILE_EVENT, listener);
  }, [barRef]);

  // No core attribute: the bar asks this origin, the core itself.
  // profile-settings: the button is named "Profile and settings", because
  // the settings live behind it now.
  return (
    <vos-topbar
      ref={barRef}
      area={admin ? ADMIN_AREA : undefined}
      display-name={displayName}
      profile-expanded={String(profileExpanded)}
      profile-settings=""
    />
  );
}
