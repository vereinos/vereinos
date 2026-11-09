import { describe, expect, it } from 'vitest';
import { snippetParts } from './snippet';

describe('snippetParts', () => {
  it.each([
    ['plain', 'nur Text', [{ text: 'nur Text', mark: false }]],
    [
      'two marks',
      'Wann ist der \uE000Arbeitseinsatz\uE001 am \uE000Sa\uE001mstag?',
      [
        { text: 'Wann ist der ', mark: false },
        { text: 'Arbeitseinsatz', mark: true },
        { text: ' am ', mark: false },
        { text: 'Sa', mark: true },
        { text: 'mstag?', mark: false },
      ],
    ],
    ['open mark', '…der \uE000Arbeit', [{ text: '…der ', mark: false }, { text: 'Arbeit', mark: true }]],
    ['stray end', 'a\uE001b', [{ text: 'a', mark: false }, { text: 'b', mark: false }]],
    ['empty', '', []],
    ['markup stays text', '\uE000<b>x</b>\uE001', [{ text: '<b>x</b>', mark: true }]],
  ])('%s', (_, input, want) => {
    expect(snippetParts(input)).toEqual(want);
  });
});
