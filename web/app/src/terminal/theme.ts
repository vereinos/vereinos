import type { ITheme } from '@xterm/xterm';

/** Reads one Material 3 colour role from the custom properties of the root. */
function role(style: CSSStyleDeclaration, name: string): string | undefined {
  const v = style.getPropertyValue(`--md-sys-color-${name}`).trim();
  return v === '' ? undefined : v;
}

/**
 * The colours of the terminal from the Material 3 tokens that applyTheme()
 * sets on the root, so light and dark follow the app. The ANSI palette
 * stays the one of xterm.
 */
export function themeFromTokens(root: HTMLElement = document.documentElement): ITheme {
  const style = getComputedStyle(root);
  const background = role(style, 'surface-container');
  return {
    background,
    foreground: role(style, 'on-surface'),
    cursor: role(style, 'primary'),
    cursorAccent: background,
    selectionBackground: role(style, 'primary-container'),
    selectionForeground: role(style, 'on-primary-container'),
    selectionInactiveBackground: role(style, 'surface-container-highest'),
    scrollbarSliderBackground: role(style, 'outline-variant'),
    scrollbarSliderHoverBackground: role(style, 'outline'),
    scrollbarSliderActiveBackground: role(style, 'on-surface-variant'),
  };
}

/**
 * Calls onChange when the theme of the app changes: applyTheme() writes
 * the tokens into the style attribute of the root and toggles its class.
 */
export function watchTheme(onChange: () => void, root: HTMLElement = document.documentElement): () => void {
  const observer = new MutationObserver(onChange);
  observer.observe(root, { attributes: true, attributeFilter: ['style', 'class'] });
  return () => observer.disconnect();
}
