// Copied from web/chat/src/lib/topbar.test.ts.
import { describe, expect, it } from 'vitest';
import { coreOrigin, loadTopbar } from './topbar';

describe('top bar script', () => {
  it.each([
    ['https://verein.example', 'https://verein.example'],
    ['https://verein.example/', 'https://verein.example'],
    ['http://localhost:8300', 'http://localhost:8300'],
    ['https://verein.example/vos', 'https://verein.example/vos'],
    ['javascript:alert(1)', null],
    ['//evil.example', null],
    ['/sdk', null],
    ['', null],
    ['data:text/javascript,1', null],
    ['https://user:pw@verein.example', null],
    ['https://verein.example/?x=1', null],
  ])('%s → %s', (input, want) => {
    expect(coreOrigin(input)).toBe(want);
  });

  it('adds the script once, from the core only', () => {
    expect(loadTopbar('javascript:alert(1)')).toBe(false);
    expect(document.head.querySelectorAll('script')).toHaveLength(0);
    expect(loadTopbar('https://verein.example')).toBe(true);
    expect(loadTopbar('https://verein.example')).toBe(true);
    const scripts = document.head.querySelectorAll('script');
    expect(scripts).toHaveLength(1);
    expect(scripts[0]?.getAttribute('src')).toBe('https://verein.example/sdk/topbar.v1.js');
  });
});
