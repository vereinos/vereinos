import { beforeAll, describe, expect, it } from 'vitest';
import { calls, click, flush, jsonResponse, renderApp, SIGNED_OUT, stubApi, warmUp } from '@/test/render';

const PATH = '/abmelden#TOKEN123';
beforeAll(() => warmUp('/abmelden'));

function setup(answer: () => Response = () => new Response(null, { status: 204 })) {
  const bodies: unknown[] = [];
  const mock = stubApi({
    status: SIGNED_OUT,
    routes: {
      'GET /api/v1/club': () => jsonResponse({ name: 'TSV Musterstadt', color: '#6750a4', guests_enabled: false }),
      'POST /api/v1/mail/unsubscribe': (init) => {
        bodies.push(JSON.parse(String(init?.body)));
        return answer();
      },
    },
  });
  return { mock, bodies };
}

const main = () => document.querySelector('main')!;
const button = () => [...main().querySelectorAll('button')].find((b) => b.textContent === 'Keine Rundmails mehr bekommen');
const changing = (mock: ReturnType<typeof stubApi>) => calls(mock).filter((c) => !c.startsWith('GET '));

describe('unsubscribe page', () => {
  it('records nothing until the button is pressed, without signing in', async () => {
    const { mock, bodies } = setup();
    await renderApp({ path: PATH });
    await flush();
    expect(main().querySelector('h1')?.textContent).toBe('Rundmails abbestellen');
    expect(main().textContent).toContain('Du bekommst keine Rundmails mehr von TSV Musterstadt, sobald du auf den Knopf drückst.');
    expect(changing(mock)).toEqual([]);
    // The token left the address bar.
    expect(window.location.hash).toBe('');
    await click(button() ?? null);
    await flush();
    expect(changing(mock)).toEqual(['POST /api/v1/mail/unsubscribe']);
    expect(bodies).toEqual([{ token: 'TOKEN123' }]);
    expect(main().querySelector('[data-done]')?.textContent).toContain('Du bekommst keine Rundmails mehr von TSV Musterstadt.');
    expect(main().querySelector('[data-done]')?.textContent).toContain('antworte auf eine Rundmail');
  });

  it('says so when there are too many attempts', async () => {
    setup(() => jsonResponse({ error: 'too_many_requests' }, 429));
    await renderApp({ path: PATH });
    await flush();
    await click(button() ?? null);
    await flush();
    expect(main().querySelector('[role="alert"]')?.textContent).toBe('Zu viele Versuche. Bitte warte eine Minute und versuche es erneut.');
  });

  it('a link without token offers nothing', async () => {
    const { mock } = setup();
    await renderApp({ path: '/abmelden' });
    await flush();
    expect(main().querySelector('[data-no-token]')).not.toBeNull();
    expect(button()).toBeUndefined();
    expect(changing(mock)).toEqual([]);
  });
});
