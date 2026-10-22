// @vitest-environment jsdom
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, describe, expect, it } from 'vitest';
import { Button } from './button';

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let container: HTMLElement;
afterEach(() => container?.remove());

function render(node: React.ReactNode) {
  container = document.createElement('div');
  document.body.append(container);
  const root = createRoot(container);
  act(() => root.render(node));
  return container;
}

describe('Button', () => {
  it('renders a button with the default variant and a 48px target', () => {
    const el = render(<Button>ok</Button>).querySelector('button')!;
    expect(el.className).toContain('bg-primary');
    expect(el.className).toContain('min-h-12');
  });

  it('lets later classes win via cn', () => {
    const el = render(<Button className="px-2">ok</Button>).querySelector('button')!;
    expect(el.className).toContain('px-2');
    expect(el.className).not.toContain('px-6');
  });

  it('renders its child when asChild is set', () => {
    const el = render(
      <Button asChild variant="link">
        <a href="/x">x</a>
      </Button>,
    );
    expect(el.querySelector('button')).toBeNull();
    expect(el.querySelector('a')!.className).toContain('text-primary');
  });
});
