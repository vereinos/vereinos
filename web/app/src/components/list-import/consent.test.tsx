import { act, useState } from 'react';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter } from 'react-router';
import { describe, expect, it } from 'vitest';
import { createI18n } from '@/i18n';
import { AuthProvider } from '@/lib/auth-context';
import { toModule, type ModuleInfo } from '@/lib/modules';
import { calls, flush, jsonResponse, render, stubApi, unmountAll } from '@/test/render';
import { ImportConsents } from './consent';

const PATH = '/api/v1/modules/hunde/import-consents/dogs';

function module(origin: string, state: string, sha = 'a'): ModuleInfo {
  const name = (de: string) => ({ de, en: `${de} (en)` });
  return toModule({
    id: 'hunde', name: name('Rettungshunde'), version: '1', managed: true, installed_at: null, state: 'running', sign_in: true, disturbed: false, resources: null,
    publisher: origin === 'project' ? 'vereinos' : 'acme',
    origin,
    import_consents: [{
      kind: 'dogs', name: name('Hunde'), right: 'x', shown_sha256: sha.repeat(64), state, granted_at: '',
      fields: [{ key: 'c', name: name('Chip'), type: 'text' }, { key: 'b', name: name('Geboren'), type: 'date' }, { key: 'h', name: name('Halter'), type: 'member' }],
    }],
  });
}

const click = async (el: Element | null | undefined) => {
  if (!el) throw new Error('element not found');
  await act(async () => (el as HTMLElement).click());
  await flush();
};

async function show(m: ModuleInfo, { next = m, answer = () => new Response(null, { status: 204 }), lang = 'de' as 'de' | 'en', canAct = true, phone = false } = {}) {
  const sent: unknown[] = [];
  const mock = stubApi({
    routes: {
      [`PUT ${PATH}`]: (init) => {
        sent.push(JSON.parse(String(init?.body)));
        return answer();
      },
      [`DELETE ${PATH}`]: () => new Response(null, { status: 204 }),
    },
  });
  function Page() {
    const [shown, setShown] = useState(m);
    return <ImportConsents module={shown} canAct={canAct} phone={phone} run={(f) => f()} reload={() => setShown(next)} />;
  }
  const r = await render(
    <I18nextProvider i18n={createI18n(lang)}>
      <MemoryRouter>
        <AuthProvider>
          <Page />
        </AuthProvider>
      </MemoryRouter>
    </I18nextProvider>,
  );
  await flush();
  const q = (s: string) => r.container.querySelector(s);
  const ticked = () => (q('[data-import-consent-check]') as HTMLInputElement).checked;
  return { ...r, q, ticked, sent, mock, text: () => q('[data-import-consent-text]')?.textContent ?? '' };
}

describe('consent for a list with members', () => {
  it.each([
    ['project', '„Rettungshunde“ von VereinOS bekommt beim Einlesen'],
    ['publisher', '„Rettungshunde“ von acme bekommt beim Einlesen'],
    ['manual', '„Rettungshunde“ wurde von Hand am Server installiert. VereinOS kann nicht prüfen, woher es kommt. Es bekommt beim Einlesen'],
    ['unknown', 'VereinOS kann nicht prüfen, woher „Rettungshunde“ stammt. Es bekommt beim Einlesen'],
  ])('says for %s where the module comes from', async (origin, start) => {
    const p = await show(module(origin, 'missing'));
    await click(p.q('[data-import-consent-action="allow"]'));
    expect(p.text().startsWith(start)).toBe(true);
    expect(p.text()).toContain('für jedes Mitglied in deiner Tabelle eine Kennung, dazu diese Angaben: Chip und Geboren. Aus dem Feld Halter gehen weder Name noch Mitgliedsnummer an das Modul.');
    expect(p.text()).toContain('schon Eingelesenes bleibt im Modul.');
    const unproven = origin === 'manual' || origin === 'unknown';
    expect(p.text().includes('Erlaube das nur, wenn du weißt, woher das Modul kommt.')).toBe(unproven);
    if (unproven) expect(p.text()).not.toMatch(/acme| von VereinOS/);
  });

  it('says it in English', async () => {
    const p = await show(module('publisher', 'missing'), { lang: 'en' });
    await click(p.q('[data-import-consent-action="allow"]'));
    expect(p.text()).toContain('“Rettungshunde (en)” by acme receives an identifier for each member in your table, together with these details: Chip (en) and Geboren (en).');
  });

  it('sends nothing without the tick, then exactly what it showed', async () => {
    const p = await show(module('manual', 'missing'), { next: module('manual', 'given') });
    await click(p.q('[data-import-consent-action="allow"]'));
    expect(p.ticked()).toBe(false);
    await click(p.q('[data-import-consent-allow]'));
    expect(p.sent).toEqual([]);
    await click(p.q('[data-import-consent-check]'));
    await click(p.q('[data-import-consent-allow]'));
    expect(p.sent).toEqual([{ publisher: 'acme', origin: 'manual', shown_sha256: 'a'.repeat(64) }]);
    expect(p.q('dialog[open]')).toBeNull();
    expect(p.q('[data-import-consent-list]')?.getAttribute('data-import-consent-state')).toBe('given');
    expect(document.activeElement).toBe(p.q('[data-import-consent-done]'));
  });

  it('tells whoever may not allow it who has to', async () => {
    const p = await show(module('publisher', 'changed'), { canAct: false, phone: true });
    expect(p.q('[data-import-consent-list]')?.textContent).toContain('Deshalb muss eine Person, die bei euch Module verwaltet, sie noch einmal erlauben.');
    expect(p.container.textContent).not.toContain('lies den Text');
    expect(p.q('button')).toBeNull();
    expect(p.q('[data-import-consents-phone]')).toBeNull();
  });

  it('says on a phone that it works there, and names the list at the buttons', async () => {
    const p = await show(module('publisher', 'changed'), { phone: true });
    expect(p.q('[data-import-consents-phone]')?.textContent).toBe('Das geht auch am Handy.');
    for (const b of p.container.querySelectorAll('[data-import-consent-action]')) expect(document.getElementById(b.getAttribute('aria-describedby')!)?.textContent).toBe('Hunde');
    unmountAll();
    const desktop = await show(module('publisher', 'changed'));
    expect(desktop.q('[data-import-consents-phone]')).toBeNull();
  });

  it.each(['list_changed', 'origin_differs', 'publisher_differs'])('%s shows the new text and waits for a new tick', async (code) => {
    const p = await show(module('publisher', 'missing'), { next: module('manual', 'missing', 'b'), answer: () => jsonResponse({ error: code }, 409) });
    await click(p.q('[data-import-consent-action="allow"]'));
    await click(p.q('[data-import-consent-check]'));
    await click(p.q('[data-import-consent-allow]'));
    expect(p.sent).toHaveLength(1);
    expect(p.text()).toContain('wurde von Hand am Server installiert');
    expect(p.q('[data-import-consent-error]')?.textContent).toContain('Bitte lies den Text noch einmal.');
    expect(p.ticked()).toBe(false);
    await click(p.q('[data-import-consent-allow]'));
    expect(p.sent).toHaveLength(1);
    await click(p.q('[data-import-consent-check]'));
    await click(p.q('[data-import-consent-allow]'));
    expect(p.sent[1]).toEqual({ publisher: 'acme', origin: 'manual', shown_sha256: 'b'.repeat(64) });
  });

  it('503 says to try again later', async () => {
    const p = await show(module('publisher', 'missing'), { answer: () => jsonResponse({ error: 'supervisor_unavailable' }, 503) });
    await click(p.q('[data-import-consent-action="allow"]'));
    await click(p.q('[data-import-consent-check]'));
    await click(p.q('[data-import-consent-allow]'));
    expect(p.q('[data-import-consent-error]')?.textContent).toBe('VereinOS kann gerade nicht prüfen, woher das Modul kommt. Versuch es in ein paar Minuten noch einmal.');
  });

  it.each([
    ['missing', 'wenn du es schon erlaubt hast'],
    ['given', 'Erlaubt.'],
    ['changed', 'Die Liste hat sich geändert, bitte lies den Text noch einmal.'],
  ])('is withdrawn in the state %s', async (state, text) => {
    const p = await show(module('publisher', state));
    expect(p.q('[data-import-consent-list]')?.textContent).toContain(text);
    expect(p.q('[data-import-consent-action="allow"]') === null).toBe(state === 'given');
    await click(p.q('[data-import-consent-action="withdraw"]'));
    expect(p.q('dialog[open]')?.textContent).toContain('Was schon eingelesen ist, bleibt im Modul.');
    await click(p.q('[data-import-consent-withdraw]'));
    expect(calls(p.mock)).toContain(`DELETE ${PATH}`);
    expect(p.q('[data-import-consent-done]')?.textContent).toContain('zurückgenommen');
  });
});
