// @vitest-environment jsdom
import { act } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, describe, expect, it } from 'vitest';
import { Alert, AlertDescription, AlertTitle } from './alert';
import { Badge } from './badge';
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from './card';
import { Input } from './input';
import { Label } from './label';
import { Skeleton } from './skeleton';
import { Textarea } from './textarea';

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

describe('Card', () => {
  it('renders its slots on M3 surface roles', () => {
    const el = render(
      <Card className="p-8">
        <CardHeader>
          <CardTitle>t</CardTitle>
          <CardDescription>d</CardDescription>
        </CardHeader>
        <CardContent>c</CardContent>
        <CardFooter>f</CardFooter>
      </Card>,
    );
    const card = el.querySelector('[data-slot="card"]')!;
    expect(card.className).toContain('bg-surface-container-low');
    expect(card.className).toContain('p-8');
    for (const slot of ['card-header', 'card-title', 'card-description', 'card-content', 'card-footer']) {
      expect(el.querySelector(`[data-slot="${slot}"]`), slot).not.toBeNull();
    }
    expect(el.querySelector('[data-slot="card-description"]')!.className).toContain('text-on-surface-variant');
  });
});

describe('Input', () => {
  it('is an outlined field with a 48px target that passes its props on', () => {
    const el = render(<Input id="n" type="number" aria-invalid="true" className="w-20" />).querySelector('input')!;
    expect(el.id).toBe('n');
    expect(el.type).toBe('number');
    expect(el.className).toContain('min-h-12');
    expect(el.className).toContain('border-outline');
    expect(el.className).toContain('aria-invalid:border-error');
    expect(el.className).toContain('w-20');
    expect(el.className).not.toContain('w-full');
  });
});

describe('Textarea', () => {
  it('shares the outlined field style with Input', () => {
    const el = render(<Textarea rows={5} defaultValue="x" />).querySelector('textarea')!;
    expect(el.rows).toBe(5);
    expect(el.value).toBe('x');
    expect(el.className).toContain('border-outline');
    expect(el.className).toContain('min-h-24');
  });
});

describe('Label', () => {
  it('is a native label bound to its field, without inline styles', () => {
    const el = render(
      <>
        <Label htmlFor="f">Name</Label>
        <input id="f" />
      </>,
    );
    const label = el.querySelector('label')!;
    expect(label.htmlFor).toBe('f');
    expect(label.className).toContain('text-label-large');
    expect(document.querySelectorAll('style')).toHaveLength(0);
  });
});

describe('Badge', () => {
  it('uses container roles per variant', () => {
    const el = render(
      <>
        <Badge>a</Badge>
        <Badge variant="destructive">b</Badge>
        <Badge variant="outline">c</Badge>
      </>,
    );
    const [a, b, c] = [...el.querySelectorAll('span')];
    expect(a!.className).toContain('bg-primary-container');
    expect(b!.className).toContain('bg-error-container');
    expect(c!.className).toContain('border-outline');
  });
});

describe('Alert', () => {
  it('passes the role on and colours errors with error-container', () => {
    const el = render(
      <Alert role="alert" variant="destructive">
        <AlertTitle>t</AlertTitle>
        <AlertDescription>d</AlertDescription>
      </Alert>,
    ).querySelector('[role="alert"]')!;
    expect(el.className).toContain('bg-error-container');
    expect(el.querySelector('[data-slot="alert-title"]')!.textContent).toBe('t');
    expect(el.querySelector('[data-slot="alert-description"]')!.textContent).toBe('d');
  });
});

describe('Skeleton', () => {
  it('is hidden from assistive technology and respects reduced motion', () => {
    const el = render(<Skeleton className="h-6" />).querySelector('[data-slot="skeleton"]')!;
    expect(el.getAttribute('aria-hidden')).toBe('true');
    expect(el.className).toContain('motion-reduce:animate-none');
    expect(el.className).toContain('h-6');
  });
});
