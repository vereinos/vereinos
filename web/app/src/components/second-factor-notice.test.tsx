import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { NOTICE_KEY } from '@/lib/second-factor-notice';
import { calls, click, flush, jsonResponse, renderApp, SIGNED_IN, SIGNED_OUT, stubApi } from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';

function factorless(loginsLeft: number, notice = true, enforced = false) {
  return {
    ...SIGNED_IN,
    account: { ...SIGNED_IN.account, factors: { passkeys: 0, totp: false } },
    second_factor: { required: true, enforced, logins_left: loginsLeft, notice },
  };
}

function openDialog(): HTMLDialogElement | undefined {
  return [...document.querySelectorAll('dialog')].filter((d) => d.open).pop();
}

function button(root: ParentNode, text: string) {
  const b = [...root.querySelectorAll('button')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b;
}

function reminder(root: ParentNode) {
  return root.querySelector('section[aria-labelledby="home-second-factor-title"]');
}

async function home(status: unknown) {
  stubApi({ status });
  const app = await renderApp();
  await flush();
  return app;
}

function stored() {
  const raw = window.localStorage.getItem(NOTICE_KEY);
  return raw ? (JSON.parse(raw) as unknown) : null;
}

describe('second factor notice', () => {
  it('appears after the sign-in with the logins left and focuses its title', async () => {
    await home(factorless(3));
    const dialog = openDialog();
    expect(dialog).toBeDefined();
    const title = dialog!.querySelector('h2');
    expect(title?.textContent).toBe('Schütze deinen Zugang');
    expect(dialog!.getAttribute('aria-labelledby')).toBe(title?.id);
    expect(document.activeElement).toBe(title);
    expect(dialog!.textContent).toContain('Noch 3 Anmeldungen ohne zweiten Faktor');
    expect(dialog!.textContent).toContain('„Profil und Einstellungen → Sicherheit“ oben rechts');
    expect(dialog!.textContent).toContain('bis zur nächsten Anmeldung');
    for (const text of ['Passkey einrichten', 'Authenticator-App einrichten', 'Später', 'Jetzt nicht']) {
      expect(button(dialog!, text).tabIndex).toBe(0);
    }
    expect(dialog!.textContent).toContain('Ein zweiter Faktor ist ein zusätzlicher Schutz');
    expect(dialog!.textContent).toContain('eine App auf dem Handy, die wechselnde Codes');
    expect(dialog!.textContent).toContain('Wir empfehlen den Passkey');
  });

  it('comes back when a setup is cancelled', async () => {
    stubApi({ status: factorless(3) });
    stubWebAuthn();
    await renderApp();
    await flush();
    await click(button(openDialog()!, 'Passkey einrichten'));
    const add = openDialog()!;
    expect(add.querySelector('h2')?.textContent).toBe('Passkey hinzufügen');
    await act(async () => {
      add.dispatchEvent(new Event('cancel', { cancelable: true }));
    });
    expect(openDialog()?.querySelector('h2')?.textContent).toBe('Schütze deinen Zugang');
    expect(stored()).toBeNull();
  });

  it('uses the singular for the last but one sign-in', async () => {
    await home(factorless(1));
    expect(openDialog()?.textContent).toContain('Noch 1 Anmeldung ohne zweiten Faktor');
  });

  it('"Later" keeps a card on the home page until logins_left changes', async () => {
    const first = await home(factorless(3));
    await click(button(openDialog()!, 'Später'));
    expect(openDialog()).toBeUndefined();
    expect(stored()).toEqual({ account: 'acc-1', loginsLeft: 3, choice: 'later' });
    const card = reminder(first.container);
    expect(card?.textContent).toContain('Noch 3 Anmeldungen');

    // The card opens the notice again.
    await click(button(card!, 'Jetzt einrichten'));
    expect(openDialog()?.querySelector('h2')?.textContent).toBe('Schütze deinen Zugang');
    await click(button(openDialog()!, 'Später'));
    act(() => first.root.unmount());

    // Same sign-in (page reloaded): no notice, the card stays.
    const again = await home(factorless(3));
    expect(openDialog()).toBeUndefined();
    expect(reminder(again.container)).not.toBeNull();
    act(() => again.root.unmount());

    // Next sign-in: the notice comes back.
    const next = await home(factorless(2));
    expect(openDialog()?.textContent).toContain('Noch 2 Anmeldungen');
    expect(reminder(next.container)).toBeNull();
  });

  it('"Not now" closes it without a card, until logins_left changes', async () => {
    const first = await home(factorless(3));
    await click(button(openDialog()!, 'Jetzt nicht'));
    expect(openDialog()).toBeUndefined();
    expect(reminder(first.container)).toBeNull();
    expect(stored()).toEqual({ account: 'acc-1', loginsLeft: 3, choice: 'notNow' });
    act(() => first.root.unmount());

    const again = await home(factorless(3));
    expect(openDialog()).toBeUndefined();
    expect(reminder(again.container)).toBeNull();
    act(() => again.root.unmount());

    await home(factorless(2));
    expect(openDialog()).toBeDefined();
  });

  it('Escape counts as "Later"', async () => {
    const app = await home(factorless(3));
    await act(async () => {
      openDialog()!.dispatchEvent(new Event('cancel', { cancelable: true }));
    });
    expect(openDialog()).toBeUndefined();
    expect(reminder(app.container)).not.toBeNull();
  });

  it('does not appear without notice, for another account or when enforced', async () => {
    const quiet = await home(factorless(8, false));
    expect(openDialog()).toBeUndefined();
    expect(reminder(quiet.container)).toBeNull();
    act(() => quiet.root.unmount());

    window.localStorage.setItem(NOTICE_KEY, JSON.stringify({ account: 'other', loginsLeft: 3, choice: 'notNow' }));
    const other = await home(factorless(3));
    expect(openDialog()).toBeDefined();
    act(() => other.root.unmount());

    await home({ ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } });
    expect(openDialog()).toBeUndefined();
  });

  it('sets up a passkey from the notice and is gone afterwards', async () => {
    let status: unknown = factorless(3);
    const mock = stubApi({
      routes: {
        'GET /api/v1/auth/status': () => jsonResponse(status),
        'POST /api/v1/auth/passkeys/begin': () => jsonResponse({ ceremony: 'p1', options: { challenge: 'x' } }),
        'POST /api/v1/auth/passkeys/finish': () => {
          status = { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } };
          return jsonResponse({});
        },
      },
    });
    const webauthn = stubWebAuthn();
    const app = await renderApp();
    await flush();
    await click(button(openDialog()!, 'Passkey einrichten'));
    const add = openDialog()!;
    expect(add.querySelector('h2')?.textContent).toBe('Passkey hinzufügen');
    expect(document.activeElement).toBe(add.querySelector('h2'));
    await act(async () => {
      add.querySelector('form')!.requestSubmit();
    });
    await flush();
    expect(webauthn.create).toHaveBeenCalled();
    expect(calls(mock)).toContain('POST /api/v1/auth/passkeys/finish');
    expect(openDialog()).toBeUndefined();
    expect(reminder(app.container)).toBeNull();
  });

  it('asks to sign in again when the setup is no longer confirmed', async () => {
    stubApi({
      status: factorless(3),
      routes: { 'POST /api/v1/auth/totp/begin': () => jsonResponse({ error: 'reauth_required' }, 403) },
    });
    await renderApp();
    await flush();
    const dialog = openDialog()!;
    await click(button(dialog, 'Authenticator-App einrichten'));
    await flush();
    expect(openDialog()).toBe(dialog);
    expect(dialog.querySelector('[aria-live="assertive"]')?.textContent).toBe(
      'Bitte melde dich ab und erneut an, dann kannst du weitermachen.',
    );
    expect(button(dialog, 'Abmelden')).toBeDefined();
  });

  it('closes the passkey dialog and offers to sign out when the confirmation ran out', async () => {
    let status: unknown = factorless(3);
    const mock = stubApi({
      routes: {
        'GET /api/v1/auth/status': () => jsonResponse(status),
        'POST /api/v1/auth/passkeys/begin': () => jsonResponse({ error: 'reauth_required' }, 403),
        'POST /api/v1/auth/logout': () => {
          status = SIGNED_OUT;
          return jsonResponse({});
        },
      },
    });
    stubWebAuthn();
    const app = await renderApp();
    await flush();
    await click(button(openDialog()!, 'Passkey einrichten'));
    await act(async () => {
      openDialog()!.querySelector('form')!.requestSubmit();
    });
    await flush();
    const dialog = openDialog()!;
    expect(dialog.querySelector('h2')?.textContent).toBe('Schütze deinen Zugang');
    expect(dialog.querySelector('[aria-live="assertive"]')?.textContent).toContain('Bitte melde dich ab');
    await click(button(dialog, 'Abmelden'));
    await flush();
    expect(calls(mock)).toContain('POST /api/v1/auth/logout');
    expect(app.container.textContent).toContain('Mit Passkey anmelden');
  });
});
