// @vitest-environment jsdom
import { act, useLayoutEffect, useState } from 'react';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { createI18n } from '@/i18n';
import de from '@/locales/de.json';
import en from '@/locales/en.json';
import { capabilitiesToAsk, raisesContract, toModule, type Capability } from '@/lib/modules';
import { render } from '@/test/render';
import { CapabilityConsentDialog, CapabilityGraceHint, TooNewHint, useCapabilityConsent, type CapabilityQuestion } from './module-capabilities';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const BASE = { version: '2026.12.1', managed: true, installed_at: null, state: 'running', sign_in: false, disturbed: false, resources: null };

const wrap = (node: React.ReactNode, lang: 'de' | 'en' = 'de') => (
  <I18nextProvider i18n={createI18n(lang)}>
    <MemoryRouter>{node}</MemoryRouter>
  </I18nextProvider>
);

const click = (el: Element | null) => act(() => (el as HTMLElement).click());

describe('CapabilityConsentDialog', () => {
  const project: CapabilityQuestion = { module: 'Imkerei', publisher: 'vereinos', origin: 'project', capability: 'offline' };
  const foreign: CapabilityQuestion = { module: 'Kegelbahn', publisher: 'acme', origin: 'publisher', capability: 'wasm' };

  it('asks a module of the project without a tick, in the words of the spec', async () => {
    const onAllow = vi.fn();
    const r = await render(wrap(<CapabilityConsentDialog question={project} onAllow={onAllow} onDeny={() => {}} onCancel={() => {}} />));
    expect(r.text()).toContain('Offline-Betrieb für Imkerei erlauben?');
    expect(r.text()).toContain('Das Modul selbst stammt aus dem Katalog von VereinOS und ist vom Projekt signiert.');
    expect(r.container.querySelector('[data-capability-check]')).toBeNull();
    click(r.container.querySelector('[data-capability-allow]'));
    expect(onAllow).toHaveBeenCalledOnce();
  });

  it('lets "Allow" go for a foreign module only with the tick', async () => {
    const onAllow = vi.fn();
    const onDeny = vi.fn();
    const r = await render(wrap(<CapabilityConsentDialog question={foreign} onAllow={onAllow} onDeny={onDeny} onCancel={() => {}} />));
    expect(r.text()).toContain('Achtung: Kegelbahn will Programmteile ausführen, die VereinOS nicht prüfen kann');
    expect(r.text()).toContain('sondern von acme');
    expect(r.text()).toContain('Ich vertraue acme und weiß, dass VereinOS diese Programmteile nicht prüfen kann.');
    const allow = r.container.querySelector('[data-capability-allow]')!;
    expect(allow.getAttribute('aria-disabled')).toBe('true');
    click(allow);
    expect(onAllow).not.toHaveBeenCalled();

    click(r.container.querySelector('[data-capability-check]'));
    expect(allow.getAttribute('aria-disabled')).toBeNull();
    click(allow);
    expect(onAllow).toHaveBeenCalledOnce();

    click(r.container.querySelector('[data-capability-deny]'));
    expect(onDeny).toHaveBeenCalledOnce();
  });

  it('says it in English', async () => {
    const r = await render(wrap(<CapabilityConsentDialog question={{ ...foreign, capability: 'offline' }} onAllow={() => {}} onDeny={() => {}} onCancel={() => {}} />, 'en'));
    expect(r.text()).toContain('Warning: Kegelbahn wants to work offline without VereinOS being able to check it');
    expect(r.text()).toContain('I trust acme and I know VereinOS cannot check these pages.');
  });
});

describe('CapabilityConsentDialog for a module nobody can vouch for', () => {
  // The words the maintainer decided on: first sentence, advice, tick.
  const cases = [
    ['de', 'manual', 'offline', 'Kegelbahn wurde von Hand am Server installiert. VereinOS kann deshalb nicht prüfen, wer es gebaut hat.',
      'Erlaube das nur, wenn du weißt, woher das Modul kommt.', 'Ich weiß, woher Kegelbahn kommt, und weiß, dass VereinOS diese Seiten nicht prüfen kann.'],
    ['de', 'unknown', 'wasm', 'VereinOS kann nicht prüfen, woher diese Version von Kegelbahn stammt.',
      'Erlaube das nur, wenn du weißt, woher das Modul kommt.', 'Ich weiß, woher Kegelbahn kommt, und weiß, dass VereinOS diese Programmteile nicht prüfen kann.'],
    ['en', 'manual', 'wasm', 'Kegelbahn was installed by hand on the server. So VereinOS cannot check who built it.',
      'Only allow this if you know where the module comes from.', 'I know where Kegelbahn comes from and that VereinOS cannot check these program parts.'],
    ['en', 'unknown', 'offline', 'VereinOS cannot check where this version of Kegelbahn comes from.',
      'Only allow this if you know where the module comes from.', 'I know where Kegelbahn comes from and that VereinOS cannot check these pages.'],
  ] as const;

  it.each(cases)('%s, %s, %s', async (lang, origin, capability, first, advice, tick) => {
    const onAllow = vi.fn();
    const question: CapabilityQuestion = { module: 'Kegelbahn', publisher: 'vereinos', origin, capability };
    const r = await render(wrap(<CapabilityConsentDialog question={question} onAllow={onAllow} onDeny={() => {}} onCancel={() => {}} />, lang));
    // Three paragraphs: where from, what it could do, the advice.
    const paragraphs = [...r.container.querySelectorAll('[data-capability-text] p')].map((p) => p.textContent ?? '');
    expect(paragraphs).toHaveLength(3);
    expect(paragraphs[0]).toBe(first);
    expect(paragraphs[2]?.startsWith(advice)).toBe(true);
    expect(r.container.querySelector('[data-capability-consent] label')?.textContent).toBe(tick);
    // "vereinos" is only what the module calls itself: named nowhere.
    expect(r.text()).not.toContain('vereinos');
    expect(r.text()).not.toMatch(/Herausgeber vertrau|trust the publisher/);
    const allow = r.container.querySelector('[data-capability-allow]')!;
    click(allow);
    expect(onAllow).not.toHaveBeenCalled();
    click(r.container.querySelector('[data-capability-check]'));
    click(allow);
    expect(onAllow).toHaveBeenCalledOnce();
  });
});

describe('CapabilityConsentDialog when the module changes under it', () => {
  it('takes the tick back when the origin is another one', async () => {
    let change: (q: CapabilityQuestion) => void = () => {};
    function Changing() {
      const [q, setQ] = useState<CapabilityQuestion>({ module: 'Kegelbahn', publisher: 'vereinos', origin: 'unknown', capability: 'offline' });
      change = setQ;
      return <CapabilityConsentDialog question={q} onAllow={() => {}} onDeny={() => {}} onCancel={() => {}} />;
    }
    const r = await render(wrap(<Changing />));
    const check = () => r.container.querySelector<HTMLInputElement>('[data-capability-check]');
    click(check());
    expect(check()?.checked).toBe(true);
    act(() => change({ module: 'Kegelbahn', publisher: 'vereinos', origin: 'manual', capability: 'offline' }));
    expect(check()?.checked).toBe(false);
  });
});

describe('useCapabilityConsent', () => {
  function Asker({ caps, onDone }: { caps: Capability[]; onDone: (v: Capability[] | null) => void }) {
    const [ask, dialog] = useCapabilityConsent();
    const [, setN] = useState(0);
    return (
      <>
        <button type="button" data-ask="" onClick={() => void ask('Imkerei', 'vereinos', 'project', caps).then(onDone).finally(() => setN((n) => n + 1))}>
          ask
        </button>
        {dialog}
      </>
    );
  }

  it('asks one capability after the other and gives back the allowed ones', async () => {
    const onDone = vi.fn();
    const r = await render(wrap(<Asker caps={['offline', 'wasm']} onDone={onDone} />));
    click(r.container.querySelector('[data-ask]'));
    expect(r.container.querySelector('[data-capability-consent]')?.getAttribute('data-capability-consent')).toBe('offline');
    click(r.container.querySelector('[data-capability-deny]'));
    expect(r.container.querySelector('[data-capability-consent]')?.getAttribute('data-capability-consent')).toBe('wasm');
    await act(async () => (r.container.querySelector('[data-capability-allow]') as HTMLElement).click());
    expect(onDone).toHaveBeenCalledWith(['wasm']);
  });

  it('never shows the second warning with the tick of the first', async () => {
    // What each commit puts on the screen, before any effect of the dialog.
    const shown: string[] = [];
    function Watched() {
      const [ask, dialog] = useCapabilityConsent();
      useLayoutEffect(() => {
        const consent = document.querySelector('[data-capability-consent]');
        if (!consent) return;
        const checked = consent.querySelector<HTMLInputElement>('[data-capability-check]')?.checked;
        const allow = document.querySelector('[data-capability-allow]')?.getAttribute('aria-disabled') !== 'true';
        shown.push(`${consent.getAttribute('data-capability-consent')} checked=${checked} allow=${allow}`);
      });
      return (
        <>
          <button type="button" data-ask="" onClick={() => void ask('Kegelbahn', 'acme', 'publisher', ['offline', 'wasm'])} />
          {dialog}
        </>
      );
    }
    const r = await render(wrap(<Watched />));
    click(r.container.querySelector('[data-ask]'));
    click(r.container.querySelector('[data-capability-check]'));
    expect(r.container.querySelector<HTMLInputElement>('[data-capability-check]')?.checked).toBe(true);
    click(r.container.querySelector('[data-capability-allow]'));
    expect(shown).toEqual(['offline checked=false allow=false', 'wasm checked=false allow=false']);
  });

  it('asks nothing without capabilities', async () => {
    const onDone = vi.fn();
    const r = await render(wrap(<Asker caps={[]} onDone={onDone} />));
    await act(async () => (r.container.querySelector('[data-ask]') as HTMLElement).click());
    expect(r.container.querySelector('[data-capability-consent]')).toBeNull();
    expect(onDone).toHaveBeenCalledWith([]);
  });
});

describe('CapabilityGraceHint', () => {
  const imkerei = toModule({ ...BASE, id: 'imkerei', name: { de: 'Imkerei', en: 'Beekeeping' } });

  it('names the modules and the end of the grace period while it runs', async () => {
    const r = await render(wrap(<CapabilityGraceHint grace={{ until: '2027-01-02T10:00:00Z', expired: false, modules: ['imkerei'] }} modules={[imkerei]} />));
    expect(r.text()).toContain('VereinOS prüft gerade, woher Imkerei stammen.');
  });

  it('says per module that offline is off once it lapsed', async () => {
    const r = await render(wrap(<CapabilityGraceHint grace={{ until: '2027-01-02T10:00:00Z', expired: true, modules: ['imkerei'] }} modules={[imkerei]} />));
    expect(r.text()).toContain('Der Offline-Betrieb von Imkerei ist ausgeschaltet');
  });

  it('shows nothing without a grace period', async () => {
    const r = await render(wrap(<CapabilityGraceHint grace={null} modules={[imkerei]} />));
    expect(r.text()).toBe('');
  });
});

describe('capability helpers', () => {
  it('asks only what is not allowed yet', () => {
    expect(capabilitiesToAsk({ capabilities: ['offline', 'wasm'], capabilitiesGranted: ['offline'] })).toEqual(['wasm']);
  });

  it('warns only when an update raises the contract to 2', () => {
    const prev = (contract: number) => ({ contract }) as never;
    expect(raisesContract({ contract: 2, previous: prev(1) })).toBe(true);
    expect(raisesContract({ contract: 2, previous: prev(2) })).toBe(false);
    expect(raisesContract({ contract: 1, previous: prev(1) })).toBe(false);
    expect(raisesContract({ contract: 2, previous: null })).toBe(false);
    expect(raisesContract({ contract: 2, previous: prev(0) })).toBe(false);
  });

  it('reads capabilities of a module and drops unknown ones', () => {
    const m = toModule({
      ...BASE,
      id: 'imkerei',
      name: {},
      publisher: 'vereinos',
      origin: 'manual',
      capabilities: { requested: ['offline', 'teleport'], granted: ['offline'], effective: [] },
      offline_hint: 'lapsed',
    });
    expect(m.capabilities).toEqual({ requested: ['offline'], granted: ['offline'], effective: [] });
    expect(m.offlineHint).toBe('lapsed');
    expect(m.origin).toBe('manual');
    for (const origin of [undefined, 'other', true]) expect(toModule({ ...BASE, id: 'x', name: {}, origin }).origin).toBe('unknown');
    expect(toModule({ ...BASE, id: 'x', name: {}, offline_hint: 'other' }).offlineHint).toBe('');
  });
});

describe('texts of the emergency exit', () => {
  it('has the rollback texts of the spec in both languages', () => {
    expect(de.modules.rollback.completedIntro).toBe(
      'Mit dem Zurücksetzen verlässt du die neue Version. Das ist ein Notausgang, wenn mit der neuen Version etwas nicht stimmt, kein normaler Weg. Es geht bis eine Woche nach dem Update, auf Version {{version}}.',
    );
    expect(de.modules.rollback.dialog.loss).toBe(
      'Alle Einträge, die seit {{when}} in diesem Modul gemacht oder geändert wurden, gehen verloren. Das lässt sich nicht rückgängig machen.',
    );
    expect(de.modules.update.emergencyExit).toBe('Das Zurücksetzen eines Moduls ist ein Notausgang: Alle Einträge seit dem Update gehen dabei verloren.');
    expect(en.modules.rollback.completedIntro).toContain('emergency exit');
    expect(en.modules.rollback.dialog.loss).toContain('cannot be undone');
  });
});

describe('texts decided by the maintainer', () => {
  it('writes "catalogue" where the origin is not known', () => {
    expect(en.modules.publisher.unchecked).toBe('Not known (will be checked with the next update from the catalogue)');
  });

  it('says the WebAssembly warning once and names the next step by hand', () => {
    for (const text of [de.modules.capabilities.wasm.foreignText, en.modules.capabilities.wasm.foreignText]) {
      expect(text.split('{{module}}')).toHaveLength(2);
      expect(text).toContain('WebAssembly');
    }
    expect(de.modules.capabilities.notFromCatalog).toBe(
      'Offline-Betrieb ausgeschaltet, weil das Modul nicht aus dem Katalog von VereinOS stammt. Erlaube ihn nur, wenn du dem Herausgeber vertraust.',
    );
    expect(en.modules.capabilities.notFromCatalog).toBe(
      'Offline mode switched off because the module does not come from the VereinOS catalogue. Only allow it if you trust the publisher.',
    );
  });
});

describe('TooNewHint', () => {
  it('says it in plain words with the way to the core update', async () => {
    const r = await render(wrap(<TooNewHint />));
    expect(r.text()).toContain('Dieses Modul braucht eine neuere Version von VereinOS.');
    expect(r.container.querySelector('a[href="/hilfe/kern-update#einzelner-server"]')?.textContent).toContain('So aktualisierst du VereinOS');
  });
});
