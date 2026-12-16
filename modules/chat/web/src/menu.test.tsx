import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Menu } from '@/components/menu';
import { key } from './test/helpers';

let unmount: (() => void) | null = null;
afterEach(() => {
  unmount?.();
  unmount = null;
});

async function renderMenu({ open = true } = {}) {
  const selected = vi.fn();
  const container = document.createElement('div');
  document.body.append(container);
  const root = createRoot(container);
  await act(async () =>
    root.render(
      <Menu
        label="Optionen"
        items={['Eins', 'Zwei', 'Drei'].map((label) => ({ label, onSelect: () => selected(label) }))}
      />,
    ),
  );
  unmount = () => act(() => root.unmount());
  const toggle = container.querySelector('button[aria-haspopup="menu"]') as HTMLButtonElement;
  if (open) await act(async () => toggle.click());
  const items = [...container.querySelectorAll<HTMLButtonElement>('[role="menuitem"]')];
  return { container, toggle, items, selected };
}

const focused = () => document.activeElement?.textContent;

describe('menu keys', () => {
  it('↓ moves on and wraps, ↑ from the first goes to the last, Home and End', async () => {
    const { items } = await renderMenu();
    expect(items).toHaveLength(3);
    expect(focused()).toBe('Eins');
    expect(items.map((i) => i.tabIndex)).toEqual([0, -1, -1]);
    await key(document.activeElement, 'ArrowDown');
    expect(focused()).toBe('Zwei');
    expect(items.map((i) => i.tabIndex)).toEqual([-1, 0, -1]);
    await key(document.activeElement, 'ArrowDown');
    expect(focused()).toBe('Drei');
    await key(document.activeElement, 'ArrowDown');
    expect(focused()).toBe('Eins');
    await key(document.activeElement, 'ArrowUp');
    expect(focused()).toBe('Drei');
    await key(document.activeElement, 'Home');
    expect(focused()).toBe('Eins');
    await key(document.activeElement, 'End');
    expect(focused()).toBe('Drei');
    expect(items.map((i) => i.tabIndex)).toEqual([-1, -1, 0]);
  });

  it.each([
    ['ArrowDown', 'Eins'],
    ['ArrowUp', 'Drei'],
  ])('%s on the closed button opens the menu at %s', async (k, entry) => {
    const { container, toggle } = await renderMenu({ open: false });
    toggle.focus();
    expect(container.querySelector('[role="menu"]')).toBeNull();
    await key(toggle, k);
    expect(container.querySelector('[role="menu"]')).not.toBeNull();
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(focused()).toBe(entry);
  });

  it('other keys on the closed button leave the menu closed', async () => {
    const { container, toggle } = await renderMenu({ open: false });
    toggle.focus();
    await key(toggle, 'Home');
    expect(container.querySelector('[role="menu"]')).toBeNull();
    expect(document.activeElement).toBe(toggle);
  });

  it('Escape closes and gives the focus back to the button', async () => {
    const { container, toggle } = await renderMenu();
    await key(document.activeElement, 'ArrowDown');
    await key(document.activeElement, 'Escape');
    expect(container.querySelector('[role="menu"]')).toBeNull();
    expect(document.activeElement).toBe(toggle);
    // Opened again, it starts at the first entry.
    await act(async () => toggle.click());
    expect(focused()).toBe('Eins');
  });

  it('Tab closes the menu', async () => {
    const { container } = await renderMenu();
    await key(document.activeElement, 'Tab');
    expect(container.querySelector('[role="menu"]')).toBeNull();
  });

  it('clicking an entry selects it', async () => {
    const { items, selected } = await renderMenu();
    await key(document.activeElement, 'End');
    await act(async () => items[2]?.click());
    expect(selected).toHaveBeenCalledWith('Drei');
  });
});
