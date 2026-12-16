import { describe, expect, it } from 'vitest';
import { linkify } from './linkify';

describe('linkify', () => {
  it.each([
    ['plain text', [{ kind: 'text', text: 'plain text' }]],
    [
      'see https://a.example/x.',
      [
        { kind: 'text', text: 'see ' },
        { kind: 'link', text: 'https://a.example/x', href: 'https://a.example/x' },
        { kind: 'text', text: '.' },
      ],
    ],
    [
      '(http://a.example/wiki/Foo_(bar))',
      [
        { kind: 'text', text: '(' },
        { kind: 'link', text: 'http://a.example/wiki/Foo_(bar)', href: 'http://a.example/wiki/Foo_(bar)' },
        { kind: 'text', text: ')' },
      ],
    ],
    ['javascript:alert(1)', [{ kind: 'text', text: 'javascript:alert(1)' }]],
    ['data:text/html,<b>x</b>', [{ kind: 'text', text: 'data:text/html,<b>x</b>' }]],
    ['ftp://a.example', [{ kind: 'text', text: 'ftp://a.example' }]],
    ['xhttps://a.example', [{ kind: 'text', text: 'xhttps://a.example' }]],
  ])('%s', (text, want) => {
    expect(linkify(text)).toEqual(want);
  });

  it('keeps all text', () => {
    const text = 'a https://a.example b http://b.example/?q=1&r=2 c';
    expect(
      linkify(text)
        .map((p) => p.text)
        .join(''),
    ).toBe(text);
  });
});
