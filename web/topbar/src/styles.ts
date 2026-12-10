import { FALLBACK_COLORS, FALLBACK_ROLES, type FallbackRole } from './fallback-colors';
import { BAR_HEIGHT, TARGET_SIZE } from './sizes';

/** An M3 colour role: the page's --md-sys-color-<role>, else the built-in fallback. */
const c = (role: FallbackRole) => `var(--md-sys-color-${role}, var(--vos-topbar-${role}))`;

function fallbacks(mode: 'light' | 'dark'): string {
  return FALLBACK_ROLES.map((r) => `--vos-topbar-${r}: ${FALLBACK_COLORS[mode][r]};`).join(' ');
}

export { BAR_HEIGHT, SHEET_BELOW, TARGET_SIZE } from './sizes';

export const STYLES = `
:host {
  ${fallbacks('light')}
  /* !important because a normal page rule always beats :host: resets like
     Tailwind's Preflight would otherwise move or squash the bar. The page
     pads its body for the rail of <vos-nav> (sdk/nav.md); the negative
     margin lets the bar still span the whole width above it. */
  display: block !important;
  position: sticky !important;
  top: 0 !important;
  z-index: 40 !important;
  height: ${BAR_HEIGHT}px !important;
  margin-left: calc(-1 * var(--vos-nav-inset-left, 0px)) !important;
  color: ${c('on-surface')};
  font-family: system-ui, -apple-system, 'Segoe UI', Roboto, 'Noto Sans', Ubuntu, Cantarell, 'Helvetica Neue', Arial, sans-serif;
  font-size: 1rem;
  line-height: 1.5rem;
}
@media (prefers-color-scheme: dark) {
  :host { ${fallbacks('dark')} }
}
:host([hidden]) { display: none !important; }
[hidden] { display: none !important; }
*, *::before, *::after { box-sizing: border-box; }
a { color: inherit; text-decoration: none; }
:focus-visible { outline: 3px solid ${c('primary')}; outline-offset: 2px; }

.bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
  height: ${BAR_HEIGHT}px;
  padding: 0 8px;
  background: ${c('surface-container')};
  color: ${c('on-surface')};
}
.start, .end { display: flex; align-items: center; gap: 4px; min-width: 0; }
.start { flex: 1 1 auto; }
.end { flex: 0 1 auto; }
.start > *, .end > * { flex: none; }
.start > .app-name, .end > .status { flex: 0 1 auto; }
.placeholder { display: inline-block; width: ${TARGET_SIZE}px; height: ${TARGET_SIZE}px; }
.app-name {
  min-width: 0;
  padding-inline-start: 8px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  font-size: 1.375rem;
  line-height: 1.75rem;
}

.icon-btn, .profile-btn, .tile, .menu-link, .sign-in, .reload {
  min-width: ${TARGET_SIZE}px;
  min-height: ${TARGET_SIZE}px;
}
.icon-btn, .profile-btn {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: ${TARGET_SIZE}px;
  height: ${TARGET_SIZE}px;
  padding: 0;
  border: 0;
  border-radius: 9999px;
  background: transparent;
  color: ${c('on-surface-variant')};
  cursor: pointer;
  font: inherit;
}
.icon-btn:hover, .profile-btn:hover, .tile:hover, .menu-link:hover, .sign-in:hover, .reload:hover {
  background: color-mix(in srgb, currentColor 8%, transparent);
}
.icon-btn[aria-expanded='true'] {
  background: ${c('secondary-container')};
  color: ${c('on-secondary-container')};
}
.icon { width: 24px; height: 24px; fill: currentColor; }
.badge {
  position: absolute;
  top: 6px;
  /* Anchored at the end: "99+" grows inwards and stays on the 48px button. */
  inset-inline-end: 2px;
  max-width: 44px;
  overflow: hidden;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  border-radius: 8px;
  background: ${c('error')};
  color: ${c('on-error')};
  font-size: 0.6875rem;
  line-height: 16px;
  font-weight: 500;
  text-align: center;
}
.avatar {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  border-radius: 9999px;
  background: ${c('primary-container')};
  color: ${c('on-primary-container')};
  font-size: 0.875rem;
  font-weight: 500;
}
/* Read out, not shown: the name of the profile button with initials. */
.vh {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}
.profile-btn[aria-expanded='true'] .avatar { outline: 2px solid ${c('primary')}; outline-offset: 2px; }
.status {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  color: ${c('on-surface-variant')};
  font-size: 0.875rem;
}
.status-text { min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.reload {
  flex: none;
  display: inline-flex;
  align-items: center;
  padding: 0 12px;
  border: 0;
  border-radius: 9999px;
  background: transparent;
  color: ${c('primary')};
  cursor: pointer;
  font: inherit;
  font-weight: 500;
}
.sign-in {
  display: inline-flex;
  align-items: center;
  padding: 0 16px;
  border-radius: 9999px;
  color: ${c('primary')};
  font-size: 0.875rem;
  font-weight: 500;
}

.panel {
  position: fixed;
  z-index: 41;
  top: ${BAR_HEIGHT}px;
  max-height: calc(100dvh - ${BAR_HEIGHT + 16}px);
  overflow-y: auto;
  padding: 16px;
  border-radius: 16px;
  background: ${c('surface-container-high')};
  color: ${c('on-surface')};
  box-shadow: 0 2px 6px 2px color-mix(in srgb, ${c('shadow')} 15%, transparent);
}
.apps { inset-inline-start: 8px; width: min(352px, calc(100vw - 16px)); }
.apps[data-layout='sheet'] {
  top: auto;
  bottom: 0;
  left: 0;
  right: 0;
  width: auto;
  max-height: 80dvh;
  border-radius: 28px 28px 0 0;
  padding-bottom: calc(16px + env(safe-area-inset-bottom, 0px));
}
.scrim {
  position: fixed;
  inset: 0;
  z-index: 40;
  background: color-mix(in srgb, ${c('scrim')} 32%, transparent);
}
.panel-title { margin: 0 0 8px; font-size: 1rem; line-height: 1.5rem; font-weight: 500; color: ${c('on-surface-variant')}; }
.section-title { margin-top: 16px; font-size: 0.875rem; line-height: 1.25rem; }
.tiles {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 4px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.tile {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  padding: 8px 4px;
  border-radius: 12px;
  text-align: center;
  font-size: 0.75rem;
  line-height: 1rem;
  overflow-wrap: anywhere;
}
.tile-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  border-radius: 12px;
  background: ${c('secondary-container')};
  color: ${c('on-secondary-container')};
  font-size: 1.125rem;
  font-weight: 500;
}
.tile[aria-current='page'] { background: ${c('secondary-container')}; color: ${c('on-secondary-container')}; font-weight: 700; }
.tile[aria-current='page'] .tile-icon { background: ${c('primary')}; color: ${c('on-primary')}; }
.empty { margin: 8px 0 0; color: ${c('on-surface-variant')}; font-size: 0.875rem; }

.profile { inset-inline-end: 8px; width: min(320px, calc(100vw - 16px)); padding: 8px; }
.profile-name { margin: 0; padding: 8px 12px; font-weight: 500; overflow-wrap: anywhere; }
.menu-link { display: flex; align-items: center; padding: 0 12px; border-radius: 8px; }
/* Paper needs no top bar: !important, because the display rule of :host
   above is !important too and page rules cannot reach into the shadow root. */
@media print {
  :host { display: none !important; }
}
`;
