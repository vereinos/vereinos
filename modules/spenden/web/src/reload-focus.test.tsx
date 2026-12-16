import { QueryClientProvider } from '@tanstack/react-query';
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter } from 'react-router';
import { expect, it } from 'vitest';
import { createQueryClient } from '@/api/hooks';
import { App } from '@/app';
import { createI18n } from '@/i18n';
import { FakeServer } from './test/fake-server';
import { until } from './test/helpers';

// A reload keeps history.state: the first location of the document has a
// key of its own, not "default" (as after a link of the app grid to the
// open page). That is still the first load: the heading does not take
// the focus, so the first Tab starts at the top of the page.
it('a reload does not move the focus to the heading', async () => {
  const server = new FakeServer();
  server.rights = [];
  server.mine = { donations: [], receipts: [] };
  const container = document.createElement('div');
  document.body.append(container);
  const root = createRoot(container);
  await act(async () =>
    root.render(
      <I18nextProvider i18n={createI18n('de')}>
        <QueryClientProvider client={createQueryClient({ retry: false })}>
          <MemoryRouter initialEntries={['/', '/mine']} initialIndex={1}>
            <App />
          </MemoryRouter>
        </QueryClientProvider>
      </I18nextProvider>,
    ),
  );
  await until(() => container.querySelector('h1')?.textContent === 'Meine Spenden');
  expect(document.activeElement).toBe(document.body);
  act(() => root.unmount());
});
