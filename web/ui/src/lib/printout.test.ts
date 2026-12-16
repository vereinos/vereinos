// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { openPrintout, PopupBlockedError } from './printout';

type FakeWindow = { opener: unknown; closed: boolean; location: { href: string }; document: { readyState: string }; close: () => void };

let win: FakeWindow;
let urls: string[];
let revoked: string[];
let order: string[];

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'Date'] });
  urls = [];
  revoked = [];
  order = [];
  win = { opener: window, closed: false, location: { href: 'about:blank' }, document: { readyState: 'loading' }, close: vi.fn(() => void (win.closed = true)) };
  vi.stubGlobal(
    'open',
    vi.fn(() => {
      order.push('open');
      return win;
    }),
  );
  URL.createObjectURL = vi.fn(() => {
    const u = `blob:https://modul.example/${urls.length}`;
    urls.push(u);
    return u;
  });
  URL.revokeObjectURL = vi.fn((u: string) => void revoked.push(u));
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const page = (html = '<p>Seite</p>') => ({ blob: new Blob([html]), id: 'x-1' });

describe('openPrintout', () => {
  it('opens the window before load, without opener, and hands back what load gave', async () => {
    const got = await openPrintout(async () => {
      order.push('load');
      return page();
    });
    expect(order).toEqual(['open', 'load']);
    expect(window.open).toHaveBeenCalledWith('', '_blank');
    expect(win.opener).toBeNull();
    expect(win.location.href).toBe(urls[0]);
    expect(got.id).toBe('x-1');
  });

  it('revokes the blob URL once the page has loaded', async () => {
    await openPrintout(async () => page());
    await vi.advanceTimersByTimeAsync(300);
    expect(revoked).toEqual([]);
    win.document.readyState = 'complete';
    await vi.advanceTimersByTimeAsync(300);
    expect(revoked).toEqual([urls[0]]);
  });

  it('revokes the blob URL when the window is closed, or after 30 s at the latest', async () => {
    await openPrintout(async () => page());
    win.closed = true;
    await vi.advanceTimersByTimeAsync(300);
    expect(revoked).toEqual([urls[0]]);

    win = { ...win, closed: false, location: { href: 'about:blank' } };
    await openPrintout(async () => page());
    await vi.advanceTimersByTimeAsync(29_000);
    expect(revoked).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(2_000);
    expect(revoked).toEqual([urls[0], urls[1]]);
  });

  // A test that ends while the poll runs tears down its environment: the
  // global window is gone when the timer fires next (CI on 2026-12-16).
  it('the poll ends cleanly when the global window is gone meanwhile', async () => {
    await openPrintout(async () => page());
    vi.stubGlobal('window', undefined);
    win.document.readyState = 'complete';
    await vi.advanceTimersByTimeAsync(300);
    vi.unstubAllGlobals();
    expect(revoked).toEqual([urls[0]]);
    expect(vi.getTimerCount()).toBe(0);
  });

  it('a blocked pop-up ends it before load is called', async () => {
    vi.stubGlobal('open', vi.fn(() => null));
    const load = vi.fn(async () => page());
    await expect(openPrintout(load)).rejects.toBeInstanceOf(PopupBlockedError);
    expect(load).not.toHaveBeenCalled();
  });

  it('a failed load closes the window and passes the error on', async () => {
    const boom = new Error('boom');
    await expect(
      openPrintout(async () => {
        throw boom;
      }),
    ).rejects.toBe(boom);
    expect(win.close).toHaveBeenCalled();
    expect(urls).toEqual([]);
  });

  it('a window the user closed meanwhile is no error: the result stands, no URL is made', async () => {
    const got = await openPrintout(async () => {
      win.closed = true;
      return page();
    });
    expect(got.id).toBe('x-1');
    expect(urls).toEqual([]);
  });

  it('the page goes in as HTML in UTF-8', async () => {
    let made: Blob | undefined;
    URL.createObjectURL = vi.fn((b: Blob) => {
      made = b;
      return 'blob:x';
    });
    await openPrintout(async () => page('<p>Zweitschrift</p>'));
    expect(made!.type).toBe('text/html;charset=utf-8');
    expect(await made!.text()).toBe('<p>Zweitschrift</p>');
  });
});
