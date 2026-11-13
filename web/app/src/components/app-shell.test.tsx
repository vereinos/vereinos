import { act } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { reloadPage } from '@/lib/reload';
import { flush, renderApp, stubApi } from '@/test/render';

vi.mock('@/lib/reload', () => ({ reloadPage: vi.fn() }));

function pageshow(persisted: boolean) {
  return act(async () => {
    window.dispatchEvent(new PageTransitionEvent('pageshow', { persisted }));
  });
}

describe('back/forward cache', () => {
  it('reloads a signed-in page the browser restores from its cache', async () => {
    vi.mocked(reloadPage).mockClear();
    stubApi();
    const app = await renderApp();
    await flush();
    expect(app.container.querySelector('main#main')).not.toBeNull();

    await pageshow(false);
    expect(reloadPage).not.toHaveBeenCalled();

    await pageshow(true);
    expect(reloadPage).toHaveBeenCalledTimes(1);

    act(() => app.root.unmount());
    await pageshow(true);
    expect(reloadPage).toHaveBeenCalledTimes(1);
  });
});

describe('skip link', () => {
  it('is the first link, goes to the main content and is 48 px high once focused', async () => {
    stubApi();
    const app = await renderApp();
    await flush();
    const skip = app.container.querySelector('a')!;
    expect(skip.textContent).toBe('Zum Inhalt springen');
    expect(skip.getAttribute('href')).toBe('#main');
    const classes = skip.className.split(' ');
    expect(classes).toEqual(expect.arrayContaining(['sr-only', 'focus:not-sr-only', 'focus:inline-flex', 'focus:min-h-12', 'focus:items-center']));
    // Padding outside the focus would win over sr-only and leave a box of 48 × 24 px.
    expect(classes.filter((c) => /^p[xy]?-/.test(c))).toEqual([]);
  });
});
