// @vitest-environment jsdom
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SetupWizard, type SetupWizardProps } from './setup-wizard';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const labels = {
  step: (n: number, m: number) => `Schritt ${n} von ${m}`,
  back: 'Zurück',
  next: 'Weiter',
  finish: 'Fertig',
  later: 'Später',
  notNow: 'Jetzt nicht',
};

let container: HTMLElement;
let root: Root;
afterEach(() => {
  act(() => root.unmount());
  container.remove();
});

function props(over: Partial<SetupWizardProps> = {}): SetupWizardProps {
  return {
    title: 'Beiträge einrichten',
    step: 1,
    steps: 5,
    labels,
    children: <p>Inhalt</p>,
    hint: 'Unter Verwaltung → Module jederzeit fortsetzen.',
    onBack: vi.fn(),
    onNext: vi.fn(),
    onFinish: vi.fn(),
    onLater: vi.fn(),
    onNotNow: vi.fn(),
    ...over,
  };
}

function render(p: SetupWizardProps) {
  container = document.createElement('div');
  document.body.append(container);
  root = createRoot(container);
  act(() => root.render(<SetupWizard {...p} />));
}

const button = (action: string) => container.querySelector<HTMLButtonElement>(`[data-setup-action="${action}"]`);

describe('SetupWizard', () => {
  it('has no "Back" in the first step, but "Next", "Later" and "Not now"', () => {
    render(props());
    expect(button('back')).toBeNull();
    expect(button('next')?.textContent).toBe('Weiter');
    expect(button('finish')).toBeNull();
    expect(button('later')?.textContent).toBe('Später');
    expect(button('notNow')?.textContent).toBe('Jetzt nicht');
    expect(container.querySelector('h1')?.textContent).toBe('Beiträge einrichten');
    expect(container.textContent).toContain('Inhalt');
  });

  it('shows "Step 2 of 5" as text', () => {
    render(props({ step: 2 }));
    expect(container.querySelector('[data-setup-step]')?.textContent).toBe('Schritt 2 von 5');
    expect(button('back')?.textContent).toBe('Zurück');
  });

  it('shows "Finish" instead of "Next" in the last step', () => {
    render(props({ step: 5 }));
    expect(button('finish')?.textContent).toBe('Fertig');
    expect(button('next')).toBeNull();
  });

  it('calls exactly the callback of each button', () => {
    const p = props({ step: 2 });
    render(p);
    const calls = () => [p.onBack, p.onNext, p.onFinish, p.onLater, p.onNotNow].map((f) => (f as ReturnType<typeof vi.fn>).mock.calls.length);
    act(() => button('back')!.click());
    expect(calls()).toEqual([1, 0, 0, 0, 0]);
    act(() => button('next')!.click());
    expect(calls()).toEqual([1, 1, 0, 0, 0]);
    act(() => button('later')!.click());
    expect(calls()).toEqual([1, 1, 0, 1, 0]);
    act(() => button('notNow')!.click());
    expect(calls()).toEqual([1, 1, 0, 1, 1]);
    act(() => root.render(<SetupWizard {...p} step={5} />));
    act(() => button('finish')!.click());
    expect(calls()).toEqual([1, 1, 1, 1, 1]);
  });

  it('moves the focus to the title after a change of the step, not before', () => {
    const p = props();
    render(p);
    expect(document.activeElement).not.toBe(container.querySelector('h1'));
    act(() => root.render(<SetupWizard {...p} step={2} />));
    expect(document.activeElement).toBe(container.querySelector('h1'));
  });

  it('disables every button while busy', () => {
    render(props({ step: 2, busy: true }));
    const buttons = [...container.querySelectorAll('button')];
    expect(buttons).toHaveLength(4);
    expect(buttons.every((b) => b.disabled)).toBe(true);
  });

  it('disables only "Finish" with finishDisabled', () => {
    render(props({ step: 5, finishDisabled: true }));
    const disabled = [...container.querySelectorAll('button')].filter((b) => b.disabled).map((b) => b.dataset.setupAction);
    expect(disabled).toEqual(['finish']);
  });

  it('shows the hint where the wizard is found again', () => {
    render(props({ headingLevel: 'h2' }));
    expect(container.textContent).toContain('Verwaltung → Module');
    expect(container.querySelector('h2')?.textContent).toBe('Beiträge einrichten');
  });

  it('uses no fixed colours, only the M3 tokens', () => {
    render(props({ step: 2 }));
    const classes = [...container.querySelectorAll('*')].map((el) => el.getAttribute('class') ?? '').join(' ');
    expect(classes).toContain('text-on-surface-variant');
    expect(classes).not.toMatch(/\[#|\[rgb|\[hsl|\[oklch/);
    expect(classes).not.toMatch(
      /\b(?:bg|text|border|ring|outline)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|black|white)(?:-\d{2,3})?\b/,
    );
    expect(container.querySelectorAll('[style]')).toHaveLength(0);
  });
});
