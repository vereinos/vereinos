// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Tooltip, TOOLTIP_HOVER_DELAY, TOOLTIP_LEAVE_DELAY } from './tooltip';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let container: HTMLElement;
let root: Root;
beforeEach(() => {
  vi.useFakeTimers();
  container = document.createElement('div');
  document.body.append(container);
  root = createRoot(container);
});
afterEach(() => {
  act(() => root.unmount());
  container.remove();
  vi.useRealTimers();
});

function render(node: React.ReactNode) {
  act(() => root.render(node));
}

const button = (name = 'Sperren') => [...container.querySelectorAll('button')].find((b) => b.textContent === name || b.getAttribute('aria-label') === name)!;
const tips = () => [...container.querySelectorAll<HTMLElement>('[role="tooltip"]')];
const tip = () => tips()[0]!;
const shown = () => tips().filter((t) => !t.hidden);

/** jsdom has no PointerEvent; React reads pointerType from the event. */
function pointer(el: Element, type: 'pointerover' | 'pointerout', pointerType = 'mouse', related: Element | null = null) {
  const e = new MouseEvent(type, { bubbles: true, relatedTarget: related });
  Object.defineProperty(e, 'pointerType', { value: pointerType });
  act(() => {
    el.dispatchEvent(e);
  });
}
const enter = (el: Element, pointerType = 'mouse') => pointer(el, 'pointerover', pointerType, document.body);
const leave = (el: Element, to: Element = document.body) => pointer(el, 'pointerout', 'mouse', to);

/** Focus as after Tab: jsdom, like a browser, shows no focus ring after a click. */
function keyboardFocus(el: HTMLElement) {
  act(() => {
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true }));
    el.focus();
  });
}

function wait(ms: number) {
  act(() => {
    vi.advanceTimersByTime(ms);
  });
}

describe('Tooltip', () => {
  it('opens at once on keyboard focus', () => {
    render(
      <Tooltip text="Beendet alle Anmeldungen.">
        <button type="button">Sperren</button>
      </Tooltip>,
    );
    expect(tip().hidden).toBe(true);
    keyboardFocus(button());
    expect(tip().hidden).toBe(false);
    expect(tip().textContent).toBe('Beendet alle Anmeldungen.');
  });

  it('opens after the pointer rests 400 ms, never on touch', () => {
    render(
      <Tooltip text="Beendet alle Anmeldungen.">
        <button type="button">Sperren</button>
      </Tooltip>,
    );
    enter(button(), 'touch');
    wait(TOOLTIP_HOVER_DELAY * 2);
    expect(tip().hidden).toBe(true);

    enter(button());
    wait(TOOLTIP_HOVER_DELAY - 1);
    expect(tip().hidden).toBe(true);
    wait(1);
    expect(tip().hidden).toBe(false);
  });

  it('does not open when the pointer leaves before the delay', () => {
    render(
      <Tooltip text="Beendet alle Anmeldungen.">
        <button type="button">Sperren</button>
      </Tooltip>,
    );
    enter(button());
    wait(TOOLTIP_HOVER_DELAY / 2);
    leave(button());
    wait(TOOLTIP_HOVER_DELAY);
    expect(tip().hidden).toBe(true);
  });

  it('closes on Escape, keeps the focus and keeps the first Escape from a dialog', () => {
    const outer = vi.fn();
    render(
      <div onKeyDown={(e) => outer(e.key)}>
        <Tooltip text="Beendet alle Anmeldungen.">
          <button type="button">Sperren</button>
        </Tooltip>
      </div>,
    );
    keyboardFocus(button());
    expect(tip().hidden).toBe(false);
    act(() => {
      button().dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    });
    expect(tip().hidden).toBe(true);
    expect(document.activeElement).toBe(button());
    expect(outer).not.toHaveBeenCalled();

    act(() => {
      button().dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    });
    expect(outer).toHaveBeenCalledWith('Escape');
  });

  it('lets an Escape right after the blur through, before the next render', () => {
    const outer = vi.fn();
    render(
      <div onKeyDown={(e) => outer(e.key)}>
        <Tooltip text="Beendet die Sitzung.">
          <button type="button">Beenden</button>
        </Tooltip>
        <textarea />
      </div>,
    );
    keyboardFocus(button('Beenden'));
    expect(tip().hidden).toBe(false);
    const field = container.querySelector('textarea')!;
    // One act: the blur closes the tooltip, the render comes only after the Escape.
    act(() => {
      field.focus();
      field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    });
    expect(outer).toHaveBeenCalledWith('Escape');
    expect(tip().hidden).toBe(true);
  });

  it('closes on Escape when the pointer opened it and the focus is elsewhere, before a dialog gets it', () => {
    const outer = vi.fn();
    render(
      <div onKeyDown={(e) => outer(e.key)}>
        <input aria-label="Feld" />
        <Tooltip text="Beendet alle Anmeldungen.">
          <button type="button">Sperren</button>
        </Tooltip>
      </div>,
    );
    const field = container.querySelector('input')!;
    act(() => field.focus());
    enter(button());
    wait(TOOLTIP_HOVER_DELAY);
    expect(tip().hidden).toBe(false);
    act(() => {
      field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    });
    expect(tip().hidden).toBe(true);
    expect(document.activeElement).toBe(field);
    expect(outer).not.toHaveBeenCalled();
    act(() => {
      field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    });
    expect(outer).toHaveBeenCalledWith('Escape');
  });

  it('stays open while the button has the keyboard focus, whatever the pointer does', () => {
    render(
      <Tooltip text="Beendet alle Anmeldungen.">
        <button type="button">Sperren</button>
      </Tooltip>,
    );
    keyboardFocus(button());
    enter(button());
    leave(button());
    wait(TOOLTIP_LEAVE_DELAY * 3);
    expect(tip().hidden).toBe(false);
  });

  it('shows nothing in label mode when the button has no name', () => {
    render(
      <Tooltip mode="label">
        <button type="button">⋮</button>
      </Tooltip>,
    );
    expect(tips()).toHaveLength(0);
    expect(container.querySelector('button')).not.toBeNull();
  });

  it('adds its id to an aria-describedby the button has', () => {
    render(
      <>
        <p id="reason">Grund</p>
        <Tooltip text="Beendet alle Anmeldungen.">
          <button type="button" aria-describedby="reason">
            Sperren
          </button>
        </Tooltip>
      </>,
    );
    const ids = button().getAttribute('aria-describedby')!.split(' ');
    expect(ids[0]).toBe('reason');
    expect(ids[1]).toBe(tip().id);
    expect(tip().getAttribute('aria-hidden')).toBeNull();
  });

  it('in label mode shows the aria-label, hidden from screen readers and without a reference', () => {
    render(
      <Tooltip mode="label">
        <button type="button" aria-label="Weitere Aktionen zu Gruppen">
          ⋮
        </button>
      </Tooltip>,
    );
    const b = button('Weitere Aktionen zu Gruppen');
    expect(b.hasAttribute('aria-describedby')).toBe(false);
    expect(tip().getAttribute('aria-hidden')).toBe('true');
    expect(tip().id).toBe('');
    expect(tip().textContent).toBe('Weitere Aktionen zu Gruppen');
  });

  it('stays open while the pointer is on it and closes 150 ms after leaving both', () => {
    render(
      <Tooltip text="Beendet alle Anmeldungen.">
        <button type="button">Sperren</button>
      </Tooltip>,
    );
    enter(button());
    wait(TOOLTIP_HOVER_DELAY);
    leave(button(), tip());
    pointer(tip(), 'pointerover', 'mouse', button());
    wait(TOOLTIP_LEAVE_DELAY * 3);
    expect(tip().hidden).toBe(false);

    leave(tip());
    wait(TOOLTIP_LEAVE_DELAY - 1);
    expect(tip().hidden).toBe(false);
    wait(1);
    expect(tip().hidden).toBe(true);
  });

  it('closes on a click and on blur', () => {
    const clicked = vi.fn();
    render(
      <Tooltip text="Beendet alle Anmeldungen.">
        <button type="button" onClick={clicked}>
          Sperren
        </button>
      </Tooltip>,
    );
    keyboardFocus(button());
    expect(tip().hidden).toBe(false);
    act(() => button().click());
    expect(clicked).toHaveBeenCalledOnce();
    expect(tip().hidden).toBe(true);

    act(() => button().blur());
    keyboardFocus(button());
    expect(tip().hidden).toBe(false);
    act(() => button().blur());
    expect(tip().hidden).toBe(true);
  });

  it('keeps only one open at a time', () => {
    render(
      <>
        <Tooltip text="Erste.">
          <button type="button">Eins</button>
        </Tooltip>
        <Tooltip text="Zweite.">
          <button type="button">Zwei</button>
        </Tooltip>
      </>,
    );
    keyboardFocus(button('Eins'));
    expect(shown().map((t) => t.textContent)).toEqual(['Erste.']);
    enter(button('Zwei'));
    wait(TOOLTIP_HOVER_DELAY);
    expect(shown().map((t) => t.textContent)).toEqual(['Zweite.']);
  });

  it('works on a button with aria-disabled and keeps its own handlers and ref', () => {
    const clicked = vi.fn();
    let el: HTMLButtonElement | null = null;
    render(
      <Tooltip text="Gesperrt.">
        <button type="button" aria-disabled="true" onClick={clicked} ref={(n) => void (el = n)}>
          Sperren
        </button>
      </Tooltip>,
    );
    expect(el).toBe(button());
    enter(button());
    wait(TOOLTIP_HOVER_DELAY);
    expect(tip().hidden).toBe(false);
    act(() => button().click());
    expect(clicked).toHaveBeenCalledOnce();
  });
});
