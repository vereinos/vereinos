import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { MemoryRouter } from 'react-router';
import { describe, expect, it } from 'vitest';
import { Breadcrumbs } from './page';

describe('Breadcrumbs', () => {
  it('gives short names a target of at least 48 × 48 px', async () => {
    const container = document.createElement('div');
    document.body.append(container);
    const root = createRoot(container);
    await act(async () =>
      root.render(
        <MemoryRouter>
          <Breadcrumbs items={[{ label: 'A', to: '/apiaries/a1' }, { label: 'V' }]} />
        </MemoryRouter>,
      ),
    );
    const link = container.querySelector('a')!;
    const current = container.querySelector('[aria-current="page"]')!;
    for (const el of [link, current]) {
      expect(el.className.split(' ')).toEqual(expect.arrayContaining(['inline-flex', 'min-h-12', 'min-w-12']));
    }
    act(() => root.unmount());
  });
});
