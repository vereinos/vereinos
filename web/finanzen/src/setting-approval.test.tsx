import { beforeEach, describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import { FakeServer } from './test/fake-server';
import { button, click, controls, field, openDialog, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { status } from './test/setup-ui';
import { RIGHT_BOOK, RIGHT_CLOSE, RIGHT_CONFIRM, RIGHT_READ, RIGHT_SETUP, type SettingChangePayload, RIGHT_SUB_CASH } from './types';

// F4d-ix: four eyes for the role for notifications.

const SENT = de.settingChange.notice.sent;
const TELL = de.settingChange.notice.tell;
const TITLE = de.settingChange.card.title;
const ROLE = 'Funktion für Benachrichtigungen';

let server: FakeServer;
beforeEach(() => {
  server = new FakeServer();
  server.rights = [RIGHT_READ, RIGHT_SETUP];
  server.roles = [...server.roles, { id: 'jugendwart', name: 'Jugendwart' }];
  server.settings.notify_role = 'kassenwart';
  server.settings.four_eyes = true;
});

const puts = () => server.callsTo('PUT', '/api/settings').map((c) => c.body);
const hint = (root: ParentNode) => root.querySelector('[data-four-eyes-hint]');
/** The button of the settings form. */
const formButton = (root: HTMLElement) => root.querySelector<HTMLFormElement>('form[aria-labelledby="settings-title"]')!.querySelector<HTMLButtonElement>('button[type="submit"]')!;

async function openSettings() {
  const app = await renderApp({ path: '/settings' });
  await until(() => !!app.container.querySelector('#settings-title') && !app.text().includes('Wird geladen'));
  return app;
}

describe('Einstellungen with four eyes', () => {
  it('the note at the role, "Speichern und Funktion beantragen" only for another role, then the waiting message with its link', async () => {
    const app = await openSettings();
    const note = hint(app.container);
    expect(plain(note!.textContent!)).toBe(de.settingChange.hint);
    // Why a second person checks, and the right by its name in the help.
    expect(de.settingChange.hint).toContain('Diese Funktion bekommt die Nachrichten über Freigaben; deshalb prüft eine zweite Person die Änderung.');
    expect(de.settingChange.hint).toContain('„Kasse einrichten“');
    expect(en.settingChange.hint).toContain('“Set up the treasury”');
    const role = field(app.container, ROLE);
    expect(role.value).toBe('kassenwart');
    expect(formButton(app.container).textContent).toBe('Speichern');
    await type(role, 'jugendwart');
    expect(formButton(app.container).textContent).toBe(de.settingChange.request);
    // A request loses nothing: not red.
    expect(formButton(app.container).className).not.toContain('bg-destructive');
    await type(role, ' kassenwart ');
    expect(formButton(app.container).textContent).toBe('Speichern');
    await type(role, 'jugendwart');
    await submit(app.container, de.settingChange.request);
    await until(() => status(app.container).includes('Neue Funktion für Benachrichtigungen beantragt'));
    expect(status(app.container)).toContain(SENT);
    expect(status(app.container)).not.toContain(de.approvalNotice.sent);
    expect(status(app.container)).toContain('die anderen Einstellungen sind gespeichert');
    // The form stands far below the message: it takes the focus and so comes into view.
    expect(document.activeElement?.getAttribute('role')).toBe('status');
    expect((document.activeElement as HTMLElement).textContent).toContain('Neue Funktion für Benachrichtigungen beantragt');
    expect(button(app.container, de.settingChange.toApprovals).getAttribute('href')).toBe('/approvals');
    // The field shows the role in force again.
    await until(() => field(app.container, ROLE).value === 'kassenwart');
    expect(formButton(app.container).textContent).toBe('Speichern');
    expect(puts()).toEqual([{ small_business: true, notify_role: 'jugendwart' }]);
    expect(server.settings.notify_role).toBe('kassenwart');
    expect(server.approvals.map((a) => [a.action, a.object_id, a.payload, a.mine])).toEqual([
      ['SETTING_CHANGE', 'notify_role', { action: 'SETTING_CHANGE', field: 'notify_role', before: 'kassenwart', after: 'jugendwart' }, true],
    ]);
  });

  it('the default role, empty or named, is no change and saves at once', async () => {
    server.settings.notify_role = 'vorstand';
    const app = await openSettings();
    const role = field(app.container, ROLE);
    expect(role.value).toBe('');
    await type(role, 'vorstand');
    expect(formButton(app.container).textContent).toBe('Speichern');
    await submit(app.container, 'Speichern');
    await until(() => status(app.container).includes('Einstellungen gespeichert.'));
    expect(document.activeElement?.getAttribute('role')).not.toBe('status');
    expect(server.approvals).toEqual([]);
    expect(queryButton(app.container, de.settingChange.toApprovals)).toBeUndefined();
  });

  it('without a message to anyone the waiting message says to tell someone', async () => {
    server.notified = false;
    const app = await openSettings();
    await type(field(app.container, ROLE), '');
    await submit(app.container, de.settingChange.request);
    await until(() => status(app.container).includes(TELL));
    expect(TELL).toBe('Es geht keine Nachricht hinaus. Sag der zweiten Person Bescheid: Sie findet den Antrag unter „Freigaben“.');
    expect(status(app.container)).not.toContain(de.approvalNotice.tell);
    expect(server.approvals[0]!.payload).toEqual({ action: 'SETTING_CHANGE', field: 'notify_role', before: 'kassenwart', after: null });
  });

  it('without four eyes: no note, "Speichern" saves the role at once', async () => {
    server.settings.four_eyes = false;
    const app = await openSettings();
    expect(hint(app.container)).toBeNull();
    await type(field(app.container, ROLE), 'jugendwart');
    expect(formButton(app.container).textContent).toBe('Speichern');
    await submit(app.container, 'Speichern');
    await until(() => status(app.container).includes('Einstellungen gespeichert.'));
    expect(server.settings.notify_role).toBe('jugendwart');
  });

  it('says that a change of the role waits already, nothing saved', async () => {
    const app = await openSettings();
    server.addApproval({ action: 'SETTING_CHANGE', object_id: 'notify_role', payload: { action: 'SETTING_CHANGE', field: 'notify_role', before: 'kassenwart', after: 'vorstand' } });
    await type(field(app.container, ROLE), 'jugendwart');
    await submit(app.container, de.settingChange.request);
    await until(() => app.text().includes(de.error.code.approval_pending_settings));
    expect(server.approvals).toHaveLength(1);
  });
});

describe('the setup wizard with four eyes', () => {
  it('a requested role counts as done: the summary follows with the waiting message, its link and that one can go on', async () => {
    const app = await renderApp({ path: '/setup?step=4' });
    await until(() => app.container.querySelector('h1')?.textContent === 'Einstellungen');
    expect(hint(app.container)).toBeTruthy();
    await type(field(app.container, ROLE), 'jugendwart');
    await click(button(app.container, 'Weiter'));
    await until(() => app.container.querySelector('h1')?.textContent === 'Zusammenfassung');
    await until(() => status(app.container).includes('Neue Funktion für Benachrichtigungen beantragt'));
    // The message stands on the summary, beside its step, and stays when the progress is loaded anew.
    const summary = app.container.querySelector('[role="status"]')!;
    expect(summary.textContent).toContain(SENT);
    expect(summary.textContent).toContain(de.settingChange.setupGoOn);
    await until(() => server.callsTo('GET', '/api/setup').length >= 2);
    expect(app.container.querySelector('h1')?.textContent).toBe('Zusammenfassung');
    expect(status(app.container)).toContain('Neue Funktion für Benachrichtigungen beantragt');
    expect(app.text()).toContain(de.settingChange.setupGoOn);
    expect(button(app.container, de.accountChange.toApprovals).getAttribute('href')).toBe('/approvals');
    // No dead end: the wizard can be finished.
    expect(queryButton(app.container, 'Fertig')).toBeTruthy();
    expect(server.approvals.map((a) => a.action)).toEqual(['SETTING_CHANGE']);
  });
});

describe('approvals of the role for notifications', () => {
  function withRole(mine: boolean, p: Partial<SettingChangePayload> = {}) {
    return server.addApproval({
      action: 'SETTING_CHANGE',
      object_id: 'notify_role',
      payload: { action: 'SETTING_CHANGE', field: 'notify_role', before: 'kassenwart', after: 'jugendwart', ...p },
      mine,
    });
  }
  function card(root: ParentNode): HTMLElement {
    const c = [...root.querySelectorAll('li')].find((li) => li.querySelector('h3')?.textContent === TITLE);
    if (!c) throw new Error('no card');
    return c as HTMLElement;
  }
  async function openApprovals() {
    const app = await renderApp({ path: '/approvals' });
    await until(() => !!app.container.querySelector('#approvals-open') && app.text().includes(TITLE));
    return app;
  }

  it('the card shows old → new as role IDs, the default as such; the own one can be withdrawn', async () => {
    withRole(true, { before: null });
    const app = await openApprovals();
    const text = plain(card(app.container).textContent!);
    for (const want of [`${ROLE}vorstand (Standard) → jugendwart`, de.settingChange.card.what, 'Nachrichten über Freigaben gehen danach an diese Funktion', 'Von dir beantragt', SENT]) {
      expect(text).toContain(want);
    }
    expect(text).not.toContain('Jugendwart');
    expect(text).not.toContain(de.approvalNotice.sent);
    expect(queryButton(card(app.container), 'Bestätigen')).toBeUndefined();
    await click(button(card(app.container), `Zurückziehen: ${TITLE}`));
    await click(button(openDialog(), 'Zurückziehen'));
    await until(() => status(app.container).includes(de.settingChange.card.withdrawDone));
  });

  it.each<[string, string[], boolean]>([
    ['bestaetigen', [RIGHT_READ, RIGHT_CONFIRM], true],
    ['einrichten', [RIGHT_READ, RIGHT_SETUP], true],
    ['buchen alone', [RIGHT_READ, RIGHT_BOOK], false],
    ['abschliessen alone', [RIGHT_READ, RIGHT_CLOSE], false],
  ])('%s: the buttons follow mayDecide', async (_, rights, decide) => {
    withRole(false);
    server.rights = rights;
    const app = await renderApp({ path: '/approvals' });
    await until(() => !!app.container.querySelector('#approvals-open'));
    const c = [...app.container.querySelectorAll('li')].find((li) => li.querySelector('h3')?.textContent === TITLE);
    expect(!!c && controls(c).includes('Bestätigen')).toBe(decide);
  });

  it('a sub cash box never sees it', async () => {
    withRole(false);
    server.rights = [RIGHT_SUB_CASH];
    server.subCash = ['acc-cash'];
    const app = await renderApp({ path: '/approvals' });
    await until(() => !!app.container.querySelector('#approvals-open') && !app.text().includes('Wird geladen'));
    expect(app.text()).toContain(de.approvals.noneOpen);
    expect(app.text()).not.toContain(TITLE);
  });

  it('the dialog shows old → new again; confirmed, the role is in force', async () => {
    const a = withRole(false, { after: null });
    server.rights = [RIGHT_READ, RIGHT_CONFIRM];
    const app = await openApprovals();
    await click(button(card(app.container), `Bestätigen: ${TITLE}`));
    const dialog = openDialog();
    const text = plain(dialog.textContent!);
    expect(text).toContain(de.settingChange.card.confirmTitle);
    expect(text).toContain(`${ROLE}kassenwart → vorstand (Standard)`);
    expect(text).toContain('Prüfe, ob jemand diese Funktion hat, der die Nachrichten liest.');
    // The card said what is confirmed; the dialog does not say it twice.
    expect(text).not.toContain(de.settingChange.card.what);
    await click(button(dialog, de.settingChange.card.confirmButton));
    await until(() => status(app.container).includes(de.settingChange.card.confirmDone));
    expect(server.callsTo('POST', `/api/approvals/${a.id}/confirm`)[0]!.body).toEqual({ confirm: true, payload_sha256: a.payload_sha256 });
    expect(server.settings.notify_role).toBe('vorstand');
    expect(a.state).toBe('CONFIRMED');
  });

  it('a role set otherwise meanwhile: the approval stays open, the second person reads to decline', async () => {
    const a = withRole(false);
    server.rights = [RIGHT_READ, RIGHT_CONFIRM];
    server.settings.notify_role = 'vorstand';
    const app = await openApprovals();
    await click(button(card(app.container), `Bestätigen: ${TITLE}`));
    await click(button(openDialog(), de.settingChange.card.confirmButton));
    await until(() => app.text().includes(de.error.code.setting_changed_approvalSetting));
    expect(de.error.code.setting_changed_approvalSetting).toContain('Lehne den Antrag ab');
    expect(a.state).toBe('PENDING');
    expect(server.settings.notify_role).toBe('vorstand');
  });

  it('a role the club no longer has: the dialog says so, the approval stays open', async () => {
    const a = withRole(false);
    server.rights = [RIGHT_READ, RIGHT_CONFIRM];
    server.roles = server.roles.filter((r) => r.id !== 'jugendwart');
    const app = await openApprovals();
    await click(button(card(app.container), `Bestätigen: ${TITLE}`));
    await click(button(openDialog(), de.settingChange.card.confirmButton));
    await until(() => openDialog().textContent!.includes(de.error.code.unknown_role_approvalSetting));
    expect(a.state).toBe('PENDING');
    expect(server.settings.notify_role).toBe('kassenwart');
  });

  it('the own one without a message to anyone: tell the second person where the request stands', async () => {
    server.approvalNotice = false;
    withRole(true);
    const app = await openApprovals();
    const text = plain(card(app.container).textContent!);
    expect(text).toContain(TELL);
    expect(text).not.toContain(de.approvalNotice.tell);
    expect(text).toContain('„Kasse einrichten“');
  });

  it('the own sentences in English too', () => {
    expect(en.settingChange.notice.sent).toBe('The message goes to the current role.');
    expect(en.settingChange.notice.tell).toBe('No message goes out. Let the second person know: they find the request under “Approvals”.');
    expect(en.settingChange.card.mineText).toContain('“Set up the treasury”');
    expect(de.settingChange.card.mineText).toContain('„Kasse einrichten“');
    expect(de.settingChange.requested).toContain('„Kasse einrichten“');
  });

  it('the requesting person reads to withdraw and request again', async () => {
    expect(de.error.code.setting_changed_approvalSettingMine).toContain('Ziehe deinen Antrag zurück');
    expect(en.error.code.setting_changed_approvalSettingMine).toContain('Withdraw your request');
    expect(de.error.code.unknown_role_approvalSettingMine).toContain('Ziehe deinen Antrag zurück');
  });
});

describe('the switch of four eyes', () => {
  it('names who confirms the role for notifications', async () => {
    const app = await openSettings();
    const box = app.container.querySelector('section[aria-labelledby="four-eyes-title"]')!;
    expect(plain(box.textContent!)).toContain('Funktion für Benachrichtigungen:„Bestätigen“ oder „Einrichten“');
  });
});
