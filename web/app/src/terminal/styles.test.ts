import { afterEach, describe, expect, it } from 'vitest';
import { Terminal } from '@xterm/xterm';
import { installStyleShim } from './styles';

const settle = () => new Promise((resolve) => setTimeout(resolve, 20));
const sheetsText = () =>
  document.adoptedStyleSheets.map((s) => [...s.cssRules].map((r) => r.cssText).join('\n')).join('\n');

afterEach(() => {
  document.adoptedStyleSheets = [];
});

describe('installStyleShim', () => {
  it('keeps the <style> elements of xterm out of the document and carries them into adopted sheets', async () => {
    const host = document.createElement('div');
    document.body.append(host);
    const remove = installStyleShim(host);
    const term = new Terminal({ theme: { foreground: '#123456' } });
    term.open(host);
    await settle();

    expect(document.querySelectorAll('style')).toHaveLength(0);
    // Viewport (scrollbar) and DomRenderer (dimensions, theme).
    expect(document.adoptedStyleSheets).toHaveLength(3);
    expect(sheetsText()).toContain('xterm-dom-renderer-owner');
    expect(sheetsText()).toContain('rgb(18, 52, 86)');

    // A new theme changes the text of the element; the sheet follows.
    term.options.theme = { foreground: '#654321' };
    await settle();
    expect(sheetsText()).toContain('rgb(101, 67, 33)');
    expect(sheetsText()).not.toContain('rgb(18, 52, 86)');

    term.dispose();
    remove();
    expect(document.adoptedStyleSheets).toHaveLength(0);
    expect(document.querySelectorAll('style')).toHaveLength(0);
  });

  it('leaves everything outside the terminal and every other element alone', () => {
    const host = document.createElement('div');
    document.body.append(host);
    const remove = installStyleShim(host);
    try {
      const outside = document.createElement('style');
      document.head.appendChild(outside);
      expect(outside.isConnected).toBe(true);
      const div = document.createElement('div');
      host.appendChild(div);
      expect(div.parentNode).toBe(host);
      expect(document.adoptedStyleSheets).toHaveLength(0);
      outside.remove();
    } finally {
      remove();
    }
  });

  it('restores createElement and appendChild', () => {
    const appendChild = Node.prototype.appendChild;
    const host = document.createElement('div');
    const remove = installStyleShim(host);
    expect(Object.hasOwn(document, 'createElement')).toBe(true);
    remove();
    expect(Object.hasOwn(document, 'createElement')).toBe(false);
    expect(Node.prototype.appendChild).toBe(appendChild);
    const style = document.createElement('style');
    host.appendChild(style);
    expect(style.parentNode).toBe(host);
  });
});
