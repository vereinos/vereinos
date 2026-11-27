import { FALLBACK_COLORS, FALLBACK_ROLES, type FallbackRole } from './fallback-colors';
import { BAR_HEIGHT, TARGET_SIZE } from './sizes';

/** An M3 colour role: the page's --md-sys-color-<role>, else the built-in fallback. */
const c = (role: FallbackRole) => `var(--md-sys-color-${role}, var(--vos-nav-${role}))`;

function fallbacks(mode: 'light' | 'dark'): string {
  return FALLBACK_ROLES.map((r) => `--vos-nav-${r}: ${FALLBACK_COLORS[mode][r]};`).join(' ');
}

/** Height of the navigation bar (compact window) without the safe area, M3. */
export const NAV_BAR_HEIGHT = 80;

/** Width of the navigation rail (from SHEET_BELOW on), M3. */
export const NAV_RAIL_WIDTH = 80;

/** Space the bar takes at the bottom of the page, the home indicator included. */
export const NAV_BAR_INSET = `calc(${NAV_BAR_HEIGHT}px + env(safe-area-inset-bottom, 0px))`;

// Below the top bar (z-index 40) and its panels (41): the rail starts under
// the bar, its grid covers the rail. Only the modal "More" sheet lies above
// everything, like the sheet of the top bar.
const Z_NAV = 30;
const Z_PANEL = 35;
const Z_SCRIM = 44;
const Z_SHEET = 45;

export const NAV_STYLES = `
:host {
  ${fallbacks('light')}
  /* !important because a normal page rule always beats :host. */
  display: block !important;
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

.nav {
  position: fixed;
  z-index: ${Z_NAV};
  display: flex;
  background: ${c('surface-container')};
  color: ${c('on-surface-variant')};
}
.nav[data-layout='bar'] {
  left: 0;
  right: 0;
  bottom: 0;
  height: ${NAV_BAR_INSET};
  padding-bottom: env(safe-area-inset-bottom, 0px);
}
.nav[data-layout='rail'] {
  top: ${BAR_HEIGHT}px;
  bottom: 0;
  left: 0;
  width: ${NAV_RAIL_WIDTH}px;
  padding: 12px 0;
  overflow-y: auto;
}
.items {
  display: flex;
  width: 100%;
  margin: 0;
  padding: 0;
  list-style: none;
}
.nav[data-layout='bar'] .items { flex-direction: row; height: ${NAV_BAR_HEIGHT}px; }
.nav[data-layout='rail'] .items { flex-direction: column; gap: 4px; }
.nav[data-layout='rail'] { flex-direction: column; }
/* The name of a menu group above the rail; the bar has no room for it. */
.group-title {
  flex: none;
  padding: 0 4px 8px;
  color: ${c('on-surface-variant')};
  font-size: 0.75rem;
  line-height: 1rem;
  font-weight: 500;
  text-align: center;
  overflow-wrap: anywhere;
  hyphens: auto;
}
.items > li { display: flex; min-width: 0; }
.nav[data-layout='bar'] .items > li { flex: 1 1 0; }

.item {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  min-width: ${TARGET_SIZE}px;
  min-height: ${TARGET_SIZE + 8}px;
  margin: 0;
  padding: 4px 2px;
  border: 0;
  border-radius: 12px;
  background: transparent;
  color: ${c('on-surface-variant')};
  cursor: pointer;
  font: inherit;
  font-size: 0.75rem;
  line-height: 1rem;
  font-weight: 500;
  text-align: center;
}
.nav[data-layout='bar'] .item { min-height: ${NAV_BAR_HEIGHT}px; padding: 12px 2px 16px; }
.indicator {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 56px;
  height: 32px;
  border-radius: 16px;
}
.nav[data-layout='bar'] .indicator { width: 64px; max-width: 100%; }
.item:hover .indicator { background: color-mix(in srgb, currentColor 8%, transparent); }
.item[aria-current='page'], .more[data-active='true'] { color: ${c('on-surface')}; font-weight: 700; }
.item[aria-current='page'] .indicator, .more[data-active='true'] .indicator {
  background: ${c('secondary-container')};
  color: ${c('on-secondary-container')};
}
.icon { width: 24px; height: 24px; fill: currentColor; }
.letter { font-size: 1rem; line-height: 1.5rem; font-weight: 500; }
.label { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.nav[data-layout='rail'] .label { white-space: normal; overflow-wrap: anywhere; hyphens: auto; }

.panel {
  position: fixed;
  z-index: ${Z_PANEL};
  top: ${BAR_HEIGHT + 8}px;
  left: ${NAV_RAIL_WIDTH + 8}px;
  width: min(320px, calc(100vw - ${NAV_RAIL_WIDTH + 16}px));
  max-height: calc(100dvh - ${BAR_HEIGHT + 16}px);
  overflow-y: auto;
  padding: 8px;
  border-radius: 16px;
  background: ${c('surface-container-high')};
  color: ${c('on-surface')};
  box-shadow: 0 2px 6px 2px color-mix(in srgb, ${c('shadow')} 15%, transparent);
}
.panel[data-layout='sheet'] {
  z-index: ${Z_SHEET};
  top: auto;
  bottom: 0;
  left: 0;
  right: 0;
  width: auto;
  max-height: 80dvh;
  padding: 16px 16px calc(16px + env(safe-area-inset-bottom, 0px));
  border-radius: 28px 28px 0 0;
}
.scrim {
  position: fixed;
  inset: 0;
  z-index: ${Z_SCRIM};
  background: color-mix(in srgb, ${c('scrim')} 32%, transparent);
}
.panel-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding-inline-start: 8px; }
.panel-title { margin: 0; font-size: 1rem; line-height: 1.5rem; font-weight: 500; color: ${c('on-surface-variant')}; }
.close {
  display: inline-flex;
  align-items: center;
  min-width: ${TARGET_SIZE}px;
  min-height: ${TARGET_SIZE}px;
  padding: 0 12px;
  border: 0;
  border-radius: 9999px;
  background: transparent;
  color: ${c('primary')};
  cursor: pointer;
  font: inherit;
  font-size: 0.875rem;
  font-weight: 500;
}
.close:hover, .row:hover { background: color-mix(in srgb, currentColor 8%, transparent); }
.rows { margin: 0; padding: 0; list-style: none; }
.row {
  display: flex;
  align-items: center;
  gap: 16px;
  min-height: ${TARGET_SIZE + 8}px;
  padding: 0 16px;
  border-radius: 28px;
  color: ${c('on-surface-variant')};
  font-size: 0.875rem;
  font-weight: 500;
  overflow-wrap: anywhere;
}
.row .indicator { width: 24px; height: 24px; background: transparent; }
.row[aria-current='page'] { background: ${c('secondary-container')}; color: ${c('on-secondary-container')}; font-weight: 700; }
/* Paper needs no navigation: !important, because the display rule of :host
   above is !important too and page rules cannot reach into the shadow root. */
@media print {
  :host { display: none !important; }
}
`;
