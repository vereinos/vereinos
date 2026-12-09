import type { ReactNode } from 'react';
import { act } from 'react';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { createI18n } from '@/i18n';
import type { IssuedInvite } from '@/lib/accounts';
import { render as renderNode } from '@/test/render';
import { InviteDialog, type InviteStep } from './invite-dialog';

const invite: IssuedInvite = {
  id: 'i1',
  memberId: 'm1',
  createdAt: '2026-11-19T09:00:00Z',
  expiresAt: '2026-11-26T09:00:00Z',
  roles: [],
  link: 'https://verein.example.org/einladung#tok',
  qr: { size: 21, modules: '0'.repeat(441) },
};

function render(
  state: InviteStep,
  opts: { lang?: 'de' | 'en'; canSetupMail?: boolean; onCreate?: (b: boolean) => void; busy?: boolean } = {},
) {
  const node: ReactNode = (
    <I18nextProvider i18n={createI18n(opts.lang ?? 'de')}>
      <MemoryRouter>
        <InviteDialog state={state} busy={opts.busy ?? false} canSetupMail={opts.canSetupMail ?? false} onCreate={opts.onCreate ?? (() => {})} onClose={() => {}} />
      </MemoryRouter>
    </I18nextProvider>
  );
  return renderNode(node);
}

const dialog = () => document.querySelector('dialog')!;
const linkShown = () => {
  const input = dialog().querySelector<HTMLInputElement>('input[readonly]');
  return input?.value === invite.link && dialog().querySelector('svg[role="img"], [aria-label*="QR"]') !== null;
};

describe('InviteDialog', () => {
  it('asks with the switch on by default and creates with or without mail', async () => {
    const onCreate = vi.fn();
    await render({ step: 'ask' }, { onCreate });
    const sw = dialog().querySelector<HTMLInputElement>('input[role="switch"]')!;
    expect(sw).not.toBeNull();
    expect(sw.checked).toBe(true);
    expect(dialog().textContent).toContain('Link per E-Mail senden');
    const create = () => [...dialog().querySelectorAll('button')].find((b) => /Erstellen|erstellen/.test(b.textContent ?? ''))!;
    expect(create().textContent).toContain('Erstellen und senden');
    await act(async () => create().click());
    expect(onCreate).toHaveBeenLastCalledWith(true);
    await act(async () => sw.click());
    expect(create().textContent).toContain('Link erstellen');
    await act(async () => create().click());
    expect(onCreate).toHaveBeenLastCalledWith(false);
  });

  it.each([
    { lang: 'de' as const, text: 'Die E-Mail-Adresse hat zuletzt eine Abteilungsleitung eingetragen. Du findest sie in den Angaben des Mitglieds. Prüfe sie, bevor du den Link schickst.' },
    { lang: 'en' as const, text: 'A department leader entered this email address last. You find it in the member’s details. Check it before you send the link.' },
  ])('asks to check an address a department leader set, with the switch off ($lang)', async ({ lang, text }) => {
    const onCreate = vi.fn();
    await render({ step: 'ask', addressFromScope: true }, { lang, onCreate });
    expect(dialog().querySelector('[data-address-from-scope]')?.textContent).toBe(text);
    const sw = dialog().querySelector<HTMLInputElement>('input[role="switch"]')!;
    expect(sw.checked).toBe(false);
    const create = [...dialog().querySelectorAll('button')].at(-1)!;
    await act(async () => create.click());
    expect(onCreate).toHaveBeenLastCalledWith(false);
  });

  it('keeps the switch on without the marking', async () => {
    await render({ step: 'ask', addressFromScope: false });
    expect(dialog().querySelector('[data-address-from-scope]')).toBeNull();
    expect(dialog().querySelector<HTMLInputElement>('input[role="switch"]')!.checked).toBe(true);
  });

  it('shows no switch once the link is there', async () => {
    await render({ step: 'issued', invite });
    expect(dialog().querySelector('input[role="switch"]')).toBeNull();
    expect(dialog().querySelector('[role="alert"], [role="status"]')).toBeNull();
    expect(linkShown()).toBe(true);
  });

  it('says the mail went out and still shows link and QR code', async () => {
    await render({ step: 'issued', invite: { ...invite, mail: 'sent' } });
    expect(dialog().querySelector('[role="status"]')!.textContent).toBe('Die Einladung ist per E-Mail an die hinterlegte Adresse gegangen.');
    expect(linkShown()).toBe(true);
  });

  it.each([
    ['timeout', 'Die E-Mail wurde nicht gesendet.'],
    ['rate_limited', 'Gerade gingen sehr viele Einladungen per E-Mail.'],
    ['no_address', 'oder das Feld E-Mail ist für den Verein ausgeschaltet'],
    ['password_missing', 'Passwort des Vereinspostfachs'],
    ['something_new', 'Die E-Mail wurde nicht gesendet.'],
  ])('names the reason of a failed mail (%s) and keeps the link', async (code, text) => {
    await render({ step: 'issued', invite: { ...invite, mail: code } });
    const alert = dialog().querySelector('[role="alert"]')!;
    expect(alert.textContent).toContain(text);
    expect(alert.textContent).toContain('Gib den Link unten selbst weiter.');
    expect(linkShown()).toBe(true);
  });

  it('names the server error and links to the mailbox only with core.club.write', async () => {
    await render({ step: 'issued', invite: { ...invite, mail: 'timeout' } }, { canSetupMail: true });
    expect(dialog().querySelector('[role="alert"]')!.textContent).toContain('Der Server hat nicht rechtzeitig geantwortet.');
    expect(dialog().querySelector('a[href="/verwaltung/verein/e-mail"]')?.textContent).toBe('Vereinspostfach prüfen');
  });

  it('keeps the server error from those who cannot fix it', async () => {
    await render({ step: 'issued', invite: { ...invite, mail: 'timeout' } });
    expect(dialog().querySelector('[role="alert"]')!.textContent).not.toContain('Server');
    expect(dialog().querySelector('a[href="/verwaltung/verein/e-mail"]')).toBeNull();
  });

  it('links to the mailbox setup only with core.club.write', async () => {
    await render({ step: 'issued', invite, reason: 'not_configured' }, { canSetupMail: false });
    expect(dialog().querySelector('[role="alert"]')!.textContent).toContain('Das Vereinspostfach ist nicht eingerichtet');
    expect(dialog().querySelector('a[href="/verwaltung/verein/e-mail"]')).toBeNull();
  });

  it('links to the mailbox setup with core.club.write', async () => {
    await render({ step: 'issued', invite, reason: 'not_configured' }, { canSetupMail: true });
    const a = dialog().querySelector('a[href="/verwaltung/verein/e-mail"]');
    expect(a?.textContent).toBe('Vereinspostfach einrichten');
  });

  it('names both causes of a missing address and links to the member', async () => {
    await render({ step: 'issued', invite, reason: 'no_address' });
    const alert = dialog().querySelector('[role="alert"]')!;
    expect(alert.textContent).toContain('keine E-Mail-Adresse eingetragen');
    expect(alert.textContent).toContain('Feld E-Mail ist für den Verein ausgeschaltet');
    expect(alert.querySelector('a[href="/verwaltung/personen/m1"]')?.textContent).toBe('Zum Mitglied');
  });

  it('says the password of the mailbox must be entered again', async () => {
    await render({ step: 'issued', invite, reason: 'password_missing' }, { canSetupMail: true });
    const alert = dialog().querySelector('[role="alert"]')!;
    expect(alert.textContent).toContain('Verwaltung → Verein → E-Mail neu eingegeben werden');
    expect(alert.querySelector('a[href="/verwaltung/verein/e-mail"]')).not.toBeNull();
  });

  it.each([
    [90, 'in etwa 2 Minuten ist es erneut möglich'],
    [20, 'in etwa 1 Minute ist es erneut möglich'],
  ])('says when mail is possible again after %i seconds', async (retryAfter, text) => {
    await render({ step: 'issued', invite: { ...invite, mail: 'rate_limited', retryAfter } });
    expect(dialog().querySelector('[role="alert"]')!.textContent).toContain(text);
  });

  it('says the invitation is created and sent while it waits', async () => {
    await render({ step: 'ask' }, { busy: true });
    expect(dialog().querySelector('[role="status"]')?.textContent).toBe('Einladung wird erstellt und gesendet …');
  });

  it('speaks English about waiting and the address', async () => {
    await render({ step: 'issued', invite: { ...invite, mail: 'rate_limited', retryAfter: 300 } }, { lang: 'en' });
    expect(dialog().textContent).toContain('possible again in about 5 minutes');
  });

  it('speaks English', async () => {
    await render({ step: 'issued', invite: { ...invite, mail: 'sent' } }, { lang: 'en' });
    expect(dialog().textContent).toContain('The invitation went by e-mail to the stored address.');
  });
});
