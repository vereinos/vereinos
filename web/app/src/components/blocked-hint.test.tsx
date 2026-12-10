// @vitest-environment jsdom
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { describe, expect, it } from 'vitest';
import { BlockedHint } from './hint';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

describe('BlockedHint', () => {
  it('keeps the same button, and its focus, when the reason comes and goes', () => {
    const container = document.createElement('div');
    document.body.append(container);
    const root = createRoot(container);
    const render = (reason: string | null) =>
      act(() =>
        root.render(
          <BlockedHint reason={reason}>
            <button type="button" aria-disabled={reason !== null || undefined}>
              Sichern
            </button>
          </BlockedHint>,
        ),
      );

    render('Gerade läuft ein Vorgang.');
    const button = container.querySelector('button')!;
    expect(container.querySelector('[role="tooltip"]')?.textContent).toBe('Gerade läuft ein Vorgang.');
    act(() => button.focus());

    render(null);
    expect(container.querySelector('button')).toBe(button);
    expect(container.querySelector('[role="tooltip"]')).toBeNull();
    expect(document.activeElement).toBe(button);

    render('Gerade läuft ein Vorgang.');
    expect(container.querySelector('button')).toBe(button);
    expect(document.activeElement).toBe(button);

    act(() => root.unmount());
    container.remove();
  });
});
