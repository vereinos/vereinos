import { act, useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useReturnFocus } from './return-focus';

type Fallback = 'none' | 'own';

// The hook of the part last drawn, for a restore that comes after the part is gone.
let hook: ReturnType<typeof useReturnFocus>;

/**
 * A part of a page with its heading, a button that opens a dialog (gone
 * with the dialog when gone is set) and buttons for a later drawing.
 */
function Part({ fallback, gone, onDrop }: { fallback: Fallback; gone: boolean; onDrop: () => void }) {
  const focus = useReturnFocus();
  hook = focus;
  const own = useRef<HTMLHeadingElement>(null);
  const [open, setOpen] = useState(false);
  const [closed, setClosed] = useState(false);
  const [redrawn, setRedrawn] = useState(false);
  const back = fallback === 'own' ? () => own.current : undefined;
  return (
    <section>
      <h2 ref={own} tabIndex={-1}>
        Teil
      </h2>
      <p>Text zum Lesen</p>
      {!(gone && closed) && !redrawn && (
        <button
          type="button"
          onClick={(e) => {
            focus.remember(e.currentTarget);
            setOpen(true);
          }}
        >
          Öffnen
        </button>
      )}
      <button type="button" onClick={() => focus.restore(back)}>
        Nur zurück
      </button>
      <button type="button" onClick={() => setRedrawn(true)}>
        Neu zeichnen
      </button>
      <button type="button" onClick={onDrop}>
        Teil weg
      </button>
      {open && (
        <dialog open>
          <button
            type="button"
            onClick={() => {
              setOpen(false);
              setClosed(true);
              focus.restore(back);
            }}
          >
            Schließen
          </button>
        </dialog>
      )}
    </section>
  );
}

function Page(props: { fallback: Fallback; gone: boolean }) {
  const [shown, setShown] = useState(true);
  return (
    <main id="main" tabIndex={-1}>
      <h1 tabIndex={-1}>Seite</h1>
      {shown && <Part {...props} onDrop={() => setShown(false)} />}
    </main>
  );
}

const roots: (() => void)[] = [];
afterEach(() => {
  for (const unmount of roots.splice(0)) act(unmount);
  vi.useRealTimers();
});

// The clock stands in every test: no timer may be needed for the focus.
async function render(fallback: Fallback, gone = false) {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval'] });
  const container = document.createElement('div');
  document.body.append(container);
  const root = createRoot(container);
  roots.push(() => {
    root.unmount();
    container.remove();
  });
  await act(async () => root.render(<Page fallback={fallback} gone={gone} />));
  const press = async (text: string) => {
    const b = [...container.querySelectorAll('button')].find((e) => e.textContent === text);
    if (!b) throw new Error(`no button ${text}`);
    await act(async () => b.click());
    return b;
  };
  return { press };
}

// The text of the focused element; body holds all text, so a focus on body never passes for a heading.
const focused = () => (document.activeElement === document.body ? 'body' : document.activeElement?.textContent);

describe('useReturnFocus', () => {
  it.each([
    ['the button that opened the dialog', 'none', false, 'Öffnen'],
    ['the fallback when the button is gone', 'own', true, 'Teil'],
    ['the heading of the page when the button is gone and there is no fallback', 'none', true, 'Seite'],
  ] as const)('gives the focus to %s once the dialog is gone', async (_, fallback, gone, want) => {
    const { press } = await render(fallback, gone);
    await press('Öffnen');
    await press('Schließen');
    expect(document.querySelector('dialog')).toBeNull();
    expect(focused()).toBe(want);
  });

  it('restore alone, without another change of state, still gives the focus back', async () => {
    const { press } = await render('none');
    const opener = await press('Öffnen');
    await press('Schließen');
    await act(async () => opener.blur());
    expect(document.activeElement).toBe(document.body);
    await press('Nur zurück');
    expect(document.activeElement).toBe(opener);
  });

  it.each([
    ['its fallback', 'own', 'Teil'],
    ['the heading of the page', 'none', 'Seite'],
  ] as const)('a button that vanishes with a later drawing hands the focus to %s', async (_, fallback, want) => {
    const { press } = await render(fallback);
    await press('Öffnen');
    await press('Schließen');
    expect(focused()).toBe('Öffnen');
    await press('Neu zeichnen');
    expect(focused()).toBe(want);
  });

  it('a part that vanishes with the button hands the focus to the heading of the page', async () => {
    const { press } = await render('own');
    await press('Öffnen');
    await press('Schließen');
    expect(focused()).toBe('Öffnen');
    await press('Teil weg');
    expect(focused()).toBe('Seite');
  });

  it('once the focus moved on, a vanishing button takes nothing', async () => {
    const { press } = await render('own');
    await press('Öffnen');
    await press('Schließen');
    await act(async () => document.querySelector<HTMLElement>('h1')!.focus());
    await press('Neu zeichnen');
    expect(focused()).toBe('Seite');
    await act(async () => document.querySelector<HTMLElement>('h1')!.blur());
    await press('Nur zurück');
    expect(focused()).toBe('Teil');
  });

  it.each([
    ['its fallback is gone as well', 'own'],
    ['there is no fallback', 'none'],
  ] as const)('a restore after the part is gone gives a lost focus to the heading of the page (%s)', async (_, fallback) => {
    const { press } = await render(fallback);
    await press('Öffnen');
    const late = hook;
    await press('Teil weg');
    expect(document.activeElement).toBe(document.body);
    await act(async () => late.restore(fallback === 'own' ? () => null : undefined));
    expect(document.activeElement).toBe(document.querySelector('h1'));
  });

  it('a restore after the part is gone takes nothing from a focus that is elsewhere', async () => {
    const { press } = await render('none');
    await press('Öffnen');
    const late = hook;
    await press('Teil weg');
    const main = document.querySelector<HTMLElement>('#main')!;
    await act(async () => main.focus());
    await act(async () => late.restore());
    expect(document.activeElement).toBe(main);
  });

  it.each([
    [
      'a press on text',
      () => document.querySelector('p')!.dispatchEvent(new Event('pointerdown', { bubbles: true })),
    ],
    ['the focus on another element', () => document.querySelector<HTMLElement>('h2')!.focus()],
  ])('after %s and the focus lost, a button that vanishes later takes nothing', async (_, away) => {
    const { press } = await render('own');
    const opener = await press('Öffnen');
    await press('Schließen');
    expect(document.activeElement).toBe(opener);
    await act(async () => away());
    await act(async () => (document.activeElement as HTMLElement).blur());
    expect(document.activeElement).toBe(document.body);
    await press('Neu zeichnen');
    expect(document.activeElement).toBe(document.body);
  });

  it('a press on the button itself keeps the watch', async () => {
    const { press } = await render('own');
    const opener = await press('Öffnen');
    await press('Schließen');
    await act(async () => opener.dispatchEvent(new Event('pointerdown', { bubbles: true })));
    await press('Neu zeichnen');
    expect(focused()).toBe('Teil');
  });

  it('a part that is gone leaves no listener behind', async () => {
    const added = vi.spyOn(document, 'addEventListener');
    const removed = vi.spyOn(document, 'removeEventListener');
    const { press } = await render('own');
    await press('Öffnen');
    await press('Schließen');
    await press('Teil weg');
    const watch = (calls: unknown[][]) =>
      calls.filter(([type]) => type === 'focusin' || type === 'pointerdown').map(([type, fn]) => [type, fn]);
    expect(watch(added.mock.calls)).toHaveLength(2);
    expect(watch(removed.mock.calls)).toEqual(watch(added.mock.calls));
    added.mockRestore();
    removed.mockRestore();
  });
});
