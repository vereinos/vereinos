import type { ReactNode } from 'react';
import { I18nextProvider } from 'react-i18next';
import { describe, expect, it } from 'vitest';
import { createI18n } from '@/i18n';
import { render as renderNode } from '@/test/render';
import { HelpLink } from './help-link';

const render = (node: ReactNode) => renderNode(<I18nextProvider i18n={createI18n('de')}>{node}</I18nextProvider>);

describe('HelpLink', () => {
  it('is a link of at least 48 px that opens the help in a new tab', async () => {
    const app = await render(<HelpLink href="/hilfe/module#zustaende">Hilfe: Zustände</HelpLink>);
    const link = app.container.querySelector('a')!;
    const classes = link.className.split(' ');
    expect(classes).toEqual(expect.arrayContaining(['inline-flex', 'min-h-12', 'items-center', 'text-primary']));
    expect(link.getAttribute('href')).toBe('/hilfe/module#zustaende');
    expect(link.getAttribute('target')).toBe('_blank');
    expect(link.getAttribute('rel')).toBe('noopener noreferrer');
    expect(link.querySelector('svg')?.getAttribute('class')).toContain('shrink-0');
    expect(link.textContent).toBe('Hilfe: Zustände (öffnet in neuem Tab)');
  });

  it('keeps the colour given by className', async () => {
    const app = await render(
      <HelpLink href="/hilfe/module-anbieter#wechsel" className="text-on-error-container">
        Hilfe
      </HelpLink>,
    );
    const classes = app.container.querySelector('a')!.className.split(' ');
    expect(classes).toContain('text-on-error-container');
    expect(classes).not.toContain('text-primary');
    expect(classes).toContain('min-h-12');
  });
});
