import { afterEach, describe, expect, it, vi } from 'vitest';
import { createLinkHandler, linkTarget } from './links';

const range = { start: { x: 1, y: 1 }, end: { x: 1, y: 1 } };

function activate(uri: string, answer = true) {
  const ask = vi.fn(() => answer);
  const open = vi.fn();
  createLinkHandler(ask, open).activate(new MouseEvent('click'), uri, range);
  return { ask, open };
}

describe('linkTarget', () => {
  it.each<[string, string | null]>([
    ['https://example.org/a?b=c', 'https://example.org/a?b=c'],
    ['http://example.org', 'http://example.org/'],
    ['HTTPS://EXAMPLE.ORG/', 'https://example.org/'],
    ['javascript:alert(1)', null],
    ['JavaScript:alert(1)', null],
    ['data:text/html,<script>alert(1)</script>', null],
    ['file:///etc/passwd', null],
    ['vbscript:msgbox', null],
    ['mailto:a@example.org', null],
    ['//example.org', null],
    ['not a url', null],
    ['', null],
  ])('%s', (uri, want) => {
    expect(linkTarget(uri)).toBe(want);
  });
});

describe('createLinkHandler', () => {
  afterEach(() => vi.restoreAllMocks());

  it('keeps non-http links out of xterm', () => {
    expect(createLinkHandler(() => true).allowNonHttpProtocols).toBe(false);
  });

  it.each(['javascript:alert(1)', 'data:text/html,x', 'file:///etc/passwd'])('never asks for or opens %s', (uri) => {
    const { ask, open } = activate(uri);
    expect(ask).not.toHaveBeenCalled();
    expect(open).not.toHaveBeenCalled();
  });

  it('opens an https link after a yes', () => {
    const { ask, open } = activate('https://example.org/x');
    expect(ask).toHaveBeenCalledWith('https://example.org/x');
    expect(open).toHaveBeenCalledWith('https://example.org/x');
  });

  it('does not open after a no', () => {
    const { open } = activate('https://example.org/x', false);
    expect(open).not.toHaveBeenCalled();
  });

  it('opens a new tab without opener and referrer by default', () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null);
    createLinkHandler(() => true).activate(new MouseEvent('click'), 'https://example.org/', range);
    expect(open).toHaveBeenCalledWith('https://example.org/', '_blank', 'noopener,noreferrer');
  });
});
