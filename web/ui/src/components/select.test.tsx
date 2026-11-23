// @vitest-environment jsdom
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Select } from './select';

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

// Colours only from the M3 roles of tokens.css: no palette colour, no
// arbitrary value, no image.
const RAW = /(^|\s)(bg|text|border|fill|stroke|outline)-(\[|#|white|black|(slate|gray|zinc|red|blue|green)-)/;

describe('Select', () => {
  it('renders its options and passes onChange on', () => {
    const onChange = vi.fn((e: React.ChangeEvent<HTMLSelectElement>) => e.target.value);
    const el = render(
      <Select id="s" name="kind" value="a" onChange={onChange}>
        <option value="a">A</option>
        <option value="b">B</option>
      </Select>,
    );
    const select = el.querySelector('select')!;
    expect(select.id).toBe('s');
    expect(select.name).toBe('kind');
    expect([...select.options].map((o) => o.textContent)).toEqual(['A', 'B']);
    act(() => {
      select.value = 'b';
      select.dispatchEvent(new Event('change', { bubbles: true }));
    });
    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange.mock.results[0]?.value).toBe('b');
  });

  it('is an outlined field of 48px with error and disabled states', () => {
    const el = render(
      <Select aria-invalid="true" disabled defaultValue="a">
        <option value="a">A</option>
      </Select>,
    );
    const select = el.querySelector('select')!;
    expect(select.getAttribute('aria-invalid')).toBe('true');
    expect(select.disabled).toBe(true);
    expect(select.className).toContain('min-h-12');
    expect(select.className).toContain('border-outline');
    expect(select.className).toContain('aria-invalid:border-error');
    expect(select.className).toContain('disabled:opacity-38');
    // The arrow dims with the field, by a token class on itself.
    expect(select.className.split(' ')).toContain('peer');
    const arrow = el.querySelector('svg')!.getAttribute('class') ?? '';
    expect(arrow).toContain('peer-disabled:opacity-38');
    expect(arrow).not.toMatch(RAW);
  });

  it('uses token classes only, also for the arrow', () => {
    const el = render(
      <Select className="w-40" defaultValue="a">
        <option value="a">A</option>
      </Select>,
    );
    const classes = [...el.querySelectorAll('[class]')].map((n) => n.getAttribute('class') ?? '');
    for (const c of classes) expect(c).not.toMatch(RAW);
    const svg = el.querySelector('svg')!;
    expect(svg.getAttribute('aria-hidden')).toBe('true');
    expect(svg.getAttribute('class')).toContain('fill-current');
    expect(svg.getAttribute('class')).toContain('text-on-surface-variant');
    expect(el.querySelector('select')!.className).toContain('w-40');
    expect(el.innerHTML).not.toMatch(/url\(|#[0-9a-f]{3,6}\b/i);
  });
});
