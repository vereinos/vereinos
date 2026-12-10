// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ExpandableText, ExpandableTextMeasureProvider, type ExpandableTextMeasure } from './expandable-text';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const labels = { more: 'Mehr anzeigen', less: 'Weniger anzeigen' };
const fits: ExpandableTextMeasure = () => false;
const overflows: ExpandableTextMeasure = () => true;

let container: HTMLElement;
let root: Root;
beforeEach(() => {
  container = document.createElement('div');
  document.body.append(container);
  root = createRoot(container);
});
afterEach(() => {
  act(() => root.unmount());
  container.remove();
  vi.unstubAllGlobals();
});

function render(node: React.ReactNode) {
  act(() => root.render(node));
}

const content = () => container.querySelector<HTMLElement>('[data-expandable]')!;
const button = () => container.querySelector<HTMLButtonElement>('button');

describe('ExpandableText', () => {
  it('shows everything without a button when the text fits', () => {
    render(
      <ExpandableText labels={labels} measure={fits}>
        Kurz.
      </ExpandableText>,
    );
    expect(button()).toBeNull();
    expect(content().className).not.toContain('line-clamp-2');
    expect(content().getAttribute('data-expandable')).toBe('open');
  });

  it('fits by default: jsdom has no layout, so the default measurement sees 0/0', () => {
    render(<ExpandableText labels={labels}>Ein Text.</ExpandableText>);
    expect(button()).toBeNull();
  });

  it('measures the collapsed form', () => {
    const measure = vi.fn<ExpandableTextMeasure>((el) => el.classList.contains('line-clamp-2'));
    render(
      <ExpandableText labels={labels} measure={measure}>
        Lang.
      </ExpandableText>,
    );
    expect(measure).toHaveBeenCalled();
    expect(button()).not.toBeNull();
  });

  it('collapses an overflowing text and points the button at it', () => {
    render(
      <ExpandableText labels={labels} measure={overflows} className="text-body-medium">
        Ein langer Text.
      </ExpandableText>,
    );
    const b = button()!;
    expect(b.type).toBe('button');
    expect(b.textContent).toBe('Mehr anzeigen');
    expect(b.getAttribute('aria-expanded')).toBe('false');
    expect(b.getAttribute('aria-controls')).toBe(content().id);
    // Its description is the text it opens, so several buttons on a page differ.
    expect(b.getAttribute('aria-describedby')).toBe(content().id);
    expect(b.className).toContain('min-w-12');
    expect(content().id).not.toBe('');
    expect(content().className).toContain('line-clamp-2');
    expect(content().className).toContain('text-body-medium');
  });

  it('opens and closes on click; the button stays', () => {
    render(
      <ExpandableText labels={labels} measure={overflows}>
        Ein langer Text.
      </ExpandableText>,
    );
    act(() => button()!.click());
    expect(button()!.getAttribute('aria-expanded')).toBe('true');
    expect(button()!.textContent).toBe('Weniger anzeigen');
    expect(content().className).not.toContain('line-clamp-2');
    act(() => button()!.click());
    expect(button()!.getAttribute('aria-expanded')).toBe('false');
    expect(content().className).toContain('line-clamp-2');
  });

  it.each(['Enter', ' '])('toggles with the key %j', (key) => {
    render(
      <ExpandableText labels={labels} measure={overflows}>
        Ein langer Text.
      </ExpandableText>,
    );
    const down = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
    act(() => button()!.dispatchEvent(down));
    expect(down.defaultPrevented).toBe(true);
    expect(button()!.getAttribute('aria-expanded')).toBe('true');
    act(() => button()!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true })));
    expect(button()!.getAttribute('aria-expanded')).toBe('false');
  });

  it('leaves other keys alone', () => {
    render(
      <ExpandableText labels={labels} measure={overflows}>
        Ein langer Text.
      </ExpandableText>,
    );
    act(() => button()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'a', bubbles: true })));
    expect(button()!.getAttribute('aria-expanded')).toBe('false');
  });

  it('opens when something inside gets the focus', () => {
    render(
      <ExpandableText labels={labels} measure={overflows} mode="block" as="div">
        <ul>
          <li>Eins</li>
          <li>
            <a href="#x">Details</a>
          </li>
        </ul>
      </ExpandableText>,
    );
    expect(content().className).toContain('max-h-[2lh]');
    act(() => container.querySelector('a')!.focus());
    expect(button()!.getAttribute('aria-expanded')).toBe('true');
    expect(content().className).not.toContain('max-h-[2lh]');
  });

  it('does not tick the checkbox of a surrounding label', () => {
    render(
      <label>
        <input type="checkbox" />
        <ExpandableText labels={labels} measure={overflows} as="span">
          Ein langer Text.
        </ExpandableText>
      </label>,
    );
    const box = container.querySelector<HTMLInputElement>('input')!;
    act(() => button()!.click());
    expect(box.checked).toBe(false);
    expect(button()!.getAttribute('aria-expanded')).toBe('true');
  });

  it('prints everything and hides the button on paper', () => {
    render(
      <ExpandableText labels={labels} measure={overflows}>
        Ein langer Text.
      </ExpandableText>,
    );
    for (const c of ['print:line-clamp-none', 'print:max-h-none', 'print:overflow-visible']) {
      expect(content().className).toContain(c);
    }
    expect(button()!.className).toContain('print:hidden');
  });

  it('takes the measurement from the provider; the prop wins', () => {
    render(
      <ExpandableTextMeasureProvider value={overflows}>
        <ExpandableText labels={labels}>Aus dem Provider.</ExpandableText>
      </ExpandableTextMeasureProvider>,
    );
    expect(button()).not.toBeNull();
    render(
      <ExpandableTextMeasureProvider value={overflows}>
        <ExpandableText labels={labels} measure={fits}>
          Aus dem Provider.
        </ExpandableText>
      </ExpandableTextMeasureProvider>,
    );
    expect(button()).toBeNull();
  });

  it('measures again when the children change', () => {
    const measure = vi.fn<ExpandableTextMeasure>((el) => (el.textContent ?? '').length > 10);
    render(
      <ExpandableText labels={labels} measure={measure}>
        Kurz.
      </ExpandableText>,
    );
    expect(button()).toBeNull();
    render(
      <ExpandableText labels={labels} measure={measure}>
        Jetzt ist der Text lang.
      </ExpandableText>,
    );
    expect(button()).not.toBeNull();
  });

  it('measures again when the size changes', () => {
    const observers: { cb: ResizeObserverCallback; target?: Element; disconnected: boolean }[] = [];
    vi.stubGlobal(
      'ResizeObserver',
      class {
        entry: (typeof observers)[number];
        constructor(cb: ResizeObserverCallback) {
          this.entry = { cb, disconnected: false };
          observers.push(this.entry);
        }
        observe(target: Element) {
          this.entry.target = target;
        }
        unobserve() {}
        disconnect() {
          this.entry.disconnected = true;
        }
      },
    );
    let narrow = false;
    render(
      <ExpandableText labels={labels} measure={() => narrow}>
        Ein Text, der nur schmal umbricht.
      </ExpandableText>,
    );
    expect(button()).toBeNull();
    const live = observers.filter((o) => !o.disconnected);
    expect(live).toHaveLength(1);
    expect(live[0]!.target).toBe(content());
    const fire = () => act(() => live[0]!.cb([], {} as ResizeObserver));

    narrow = true;
    fire();
    expect(button()!.textContent).toBe('Mehr anzeigen');
    expect(content().className).toContain('line-clamp-2');

    narrow = false;
    fire();
    expect(button()).toBeNull();
    expect(content().className).not.toContain('line-clamp-2');
  });
});
