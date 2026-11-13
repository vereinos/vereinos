import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter } from 'react-router';
import { describe, expect, it } from 'vitest';
import { createI18n } from '@/i18n';
import { action } from '@/test/fake-server';
import { ActionMeta } from './action-list';

describe('ActionMeta', () => {
  it('links to the inspection with a target of at least 48 px', async () => {
    const container = document.createElement('div');
    document.body.append(container);
    const root = createRoot(container);
    await act(async () =>
      root.render(
        <I18nextProvider i18n={createI18n('de')}>
          <MemoryRouter>
            <ActionMeta action={action({ type: 'FEEDING', inspectionId: 'i1' })} />
          </MemoryRouter>
        </I18nextProvider>,
      ),
    );
    const link = container.querySelector('a')!;
    expect(link.textContent).toBe('Zur Durchsicht');
    expect(link.getAttribute('href')).toBe('/inspections/i1');
    expect(link.className.split(' ')).toEqual(expect.arrayContaining(['inline-flex', 'min-h-12', 'items-center']));
    act(() => root.unmount());
    container.remove();
  });
});
