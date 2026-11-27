/**
 * Declarations for :host inside @media print, read from the style sheet the
 * element actually uses in its shadow root (adopted or a <style> element).
 */
export function printHostRules(root: ShadowRoot): string[] {
  const sheets: CSSStyleSheet[] = [...(root.adoptedStyleSheets ?? [])];
  root.querySelectorAll('style').forEach((s) => s.sheet && sheets.push(s.sheet));
  const out: string[] = [];
  for (const sheet of sheets) {
    for (const rule of sheet.cssRules) {
      if (!(rule instanceof CSSMediaRule) || rule.media.mediaText !== 'print') continue;
      for (const inner of rule.cssRules) {
        if (inner instanceof CSSStyleRule && inner.selectorText === ':host') out.push(inner.style.cssText);
      }
    }
  }
  return out;
}
