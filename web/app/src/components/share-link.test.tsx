import type { ReactNode } from 'react';
import { I18nextProvider } from 'react-i18next';
import { act } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from '@/i18n';
import { render as renderNode } from '@/test/render';
import type { IssuedLink } from '@/lib/guests';
import { ShareLink } from './share-link';

const LINK = 'https://verein.example.org/gast#abc_DEF-123';
const issued: IssuedLink = { id: 'l1', label: 'Tom', link: LINK, expiresAt: '2026-11-26T09:30:00Z', qr: { size: 21, modules: '0'.repeat(441) } };

const render = (node: ReactNode, lang: 'de' | 'en' = 'de') =>
  renderNode(<I18nextProvider i18n={createI18n(lang)}>{node}</I18nextProvider>);

afterEach(() => vi.unstubAllGlobals());

function mailto(container: HTMLElement): URL {
  const a = [...container.querySelectorAll('a')].find((el) => el.getAttribute('href')?.startsWith('mailto:'));
  expect(a).toBeDefined();
  return new URL(a!.getAttribute('href')!);
}

describe('ShareLink by e-mail', () => {
  it('opens the mail program with subject, text and link but no recipient', async () => {
    const app = await render(<ShareLink link={issued} kind="invite" host="Erika & Co" club="TSV Muster?stadt" />);
    const a = [...app.container.querySelectorAll('a')].find((el) => el.textContent === 'Per E-Mail');
    expect(a).toBeDefined();
    const url = mailto(app.container);
    expect(url.protocol).toBe('mailto:');
    expect(url.pathname).toBe('');
    const href = a!.getAttribute('href')!;
    // Encoded: no raw space, ampersand or question mark in the values.
    expect(href).toMatch(/^mailto:\?subject=[^&?\s]+&body=[^&?\s]+$/);
    expect(url.searchParams.get('subject')).toBe('Einladung zum Mithelfen bei TSV Muster?stadt');
    const body = url.searchParams.get('body')!;
    expect(body).toContain('Erika & Co lädt dich ein, bei TSV Muster?stadt mitzuhelfen.');
    expect(body.endsWith(`\n\n${LINK}`)).toBe(true);
  });

  it('words the sign-in link without a club in English', async () => {
    const app = await render(<ShareLink link={issued} kind="signin" host="Erika" club="" />, 'en');
    const url = mailto(app.container);
    expect(url.searchParams.get('subject')).toBe('Your sign-in link');
    expect(url.searchParams.get('body')).toContain(LINK);
    expect(app.container.textContent).toContain('By e-mail');
  });

  it('asks nothing of the core', async () => {
    const fetchSpy = vi.fn();
    vi.stubGlobal('fetch', fetchSpy);
    const app = await render(<ShareLink link={issued} kind="invite" host="Erika" club="TSV" />);
    const a = [...app.container.querySelectorAll('a')].find((el) => el.getAttribute('href')?.startsWith('mailto:'))!;
    // jsdom does not navigate; the click must not reach the core either.
    a.addEventListener('click', (e) => e.preventDefault());
    await act(async () => a.click());
    expect(fetchSpy).not.toHaveBeenCalled();
  });
});
