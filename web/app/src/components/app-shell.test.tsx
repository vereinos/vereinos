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
