import { act } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { DRAFT_KEY, readDraft } from '@/lib/person-wizard';
import { dept, deptId, writes, type Answer } from '@/test/departments';
import { groupId, manualGroup, ruleGroup, stubGroupsApi } from '@/test/groups';
import { PHONE, setDevice } from '@/test/media';
import { byText, renderMembersApp, requests, type } from '@/test/members';
import { click, flush, jsonResponse, unmountAll } from '@/test/render';
import { ADMIN, apiRole, apiTemplate, GROUPS } from '@/test/roles';

// The assistant "Person einrichten" (pages/person-wizard.tsx). The
// confirmation is a stand-in that counts how often it asks.
const h = vi.hoisted(() => ({ confirm: vi.fn(async () => {}) }));
vi.mock('@/components/reauth-dialog', async (importOriginal) => {
  const real = await importOriginal<typeof import('@/components/reauth-dialog')>();
  return {
    ...real,
    useReauth: () => ({ withReauth: <T,>(action: () => Promise<T>) => action(), confirm: h.confirm, dialog: null }),
  };
});

const FB = deptId(1);
const TENNIS = deptId(2);
const TREE = [dept(1, 'Fußball', null, ['Aktive']), dept(2, 'Tennis')];
const TRAINERS = groupId(1);
const ALL_FB = groupId(2);
const ZEUGWART = apiRole('zeugwart', 'Zeugwart', ['core.members.read']);
const CATALOG = [
  ...GROUPS,
  { module: 'finanzen', name: { de: 'Finanzen', en: 'Finance' }, rights: [{ id: 'finanzen.buchen', name: { de: 'Buchungen erfassen', en: 'Record entries' }, requires: [] }] },
];
const TEMPLATES = [
  apiTemplate('kassenwart', ['core.members.read', 'finanzen.buchen']),
  apiTemplate('abteilungsleitung', ['core.members.read', 'core.members.write'], { scoped: true }),
  apiTemplate('vorstand', ['core.roles.write'], { allowed: false, reason: 'escalation' }),
];
const LEADER = { admin: false, rights: [], scoped: { 'core.members.read': [FB], 'core.members.write': [FB] } };

interface Options {
  rights?: unknown;
  departments?: typeof TREE;
  fail?: (method: string, path: string, body: Record<string, unknown>) => Answer;
  fields?: string[];
  /** The answer of GET …/invites/mail; the club's mailbox is ready by default. */
  mail?: { available: boolean; reason: string | null };
  /** What every ExpandableText measures (jsdom has no layout). */
  measure?: (el: HTMLElement) => boolean;
}

async function open(path = '/verwaltung/personen/neu', { rights, departments = TREE, fail, fields = [], mail = { available: true, reason: null }, measure }: Options = {}) {
  h.confirm.mockClear();
  const stub = stubGroupsApi({
    groups: [manualGroup(1, 'Übungsleiter'), ruleGroup(2, 'Alle Fußballer', [{ department_id: FB, subtree: true, fee_type_id: null }])],
    roleIds: { [TRAINERS]: ['zeugwart'] },
    departments,
    rights,
    fail: (method, p, b) => {
      const failed = fail?.(method, p, b);
      if (failed) return failed;
      if (p === '/api/v1/members/fields' && method === 'GET') return jsonResponse({ fields, birth_date_allowed: true });
      if (p === '/api/v1/members/next-number') return jsonResponse({ number: '42' });
      if (p === '/api/v1/roles' && method === 'GET') return jsonResponse({ roles: [ADMIN, ZEUGWART] });
      if (p === '/api/v1/roles/rights') return jsonResponse({ groups: CATALOG });
      if (p === '/api/v1/role-templates' && method === 'GET') return jsonResponse({ templates: TEMPLATES });
      if (p === '/api/v1/accounts/invites/mail') return jsonResponse({ ...mail, address_from_scope: false });
      if (p.startsWith('/api/v1/role-templates/') && method === 'POST') return new Response(null, { status: 204 });
      if (p === '/api/v1/accounts/invites' && method === 'POST') {
        return jsonResponse(
          {
            id: 'inv-1',
            member_id: b.member_id,
            created_at: '2026-12-09T10:00:00Z',
            expires_at: '2026-12-16T10:00:00Z',
            roles: b.roles ?? [],
            link: 'https://verein.example.org/einladung#tok',
            qr: { size: 21, modules: '0'.repeat(441) },
          },
          201,
        );
      }
      return undefined;
    },
  });
  const app = await renderMembersApp({ path, measure });
  await flush();
  await flush();
  return { ...stub, app };
}

type App = Awaited<ReturnType<typeof open>>['app'];
const main = (app: App) => app.container.querySelector('main')!;
const heading = (app: App) => main(app).querySelector('h1')?.textContent;
const progress = (app: App) => main(app).querySelector('[data-wizard-progress]')?.textContent;
const field = <T extends Element = HTMLInputElement>(app: App, selector: string) => main(app).querySelector<T & HTMLElement>(selector)!;
const nextButton = (app: App) => field<HTMLButtonElement>(app, 'button[data-wizard-next]');

async function next(app: App) {
  await click(nextButton(app));
  await flush();
}

async function choose(select: HTMLSelectElement | null, value: string) {
  if (!select) throw new Error('select not found');
  await act(async () => {
    select.value = value;
    select.dispatchEvent(new Event('change', { bubbles: true }));
  });
}

async function fillWho(app: App, given = 'Anna', family = 'Muster') {
  await type(field(app, 'input[name="given_name"]'), given);
  await type(field(app, 'input[name="family_name"]'), family);
}

/** Through all five steps as a person with administration: Fußball, Übungsleiter, Kassenwart, link. */
async function walkThrough(app: App) {
  await fillWho(app);
  await next(app);
  await choose(field<HTMLSelectElement>(app, 'select[name="department_id"]'), FB);
  await click(field(app, `[data-group-card="${TRAINERS}"] input`));
  await next(app);
  await click(field(app, '[data-role-card="kassenwart"] input'));
  await next(app);
  await click(field(app, 'input[name="access"][value="link"]'));
  await next(app);
}

const writePaths = (mock: Parameters<typeof writes>[0]) => writes(mock).map((w) => w.split(' ').slice(0, 2).join(' '));

describe('the steps', () => {
  it('shows "Schritt 1 von 5", "Später" and "Jetzt nicht" on every step, and "Zurück" keeps the input', async () => {
    const { app, mock } = await open();
    expect(progress(app)).toBe('Schritt 1 von 5');
    expect(heading(app)).toBe('Wer?');
    expect(document.activeElement).toBe(main(app).querySelector('h1'));
    expect(main(app).querySelector('a[href="/hilfe/person-einrichten#wer"]')).not.toBeNull();
    expect(byText(main(app), 'a', 'Person schon da? In der Liste suchen').getAttribute('href')).toBe('/verwaltung/personen');

    await fillWho(app);
    const titles: string[] = [];
    for (let i = 0; i < 4; i++) {
      titles.push(`${progress(app)}: ${heading(app)}`);
      expect(byText(main(app), 'button', 'Später')).toBeTruthy();
      expect(byText(main(app), 'button', 'Jetzt nicht')).toBeTruthy();
      if (i === 3) await click(field(app, 'input[name="access"][value="none"]'));
      await next(app);
    }
    titles.push(`${progress(app)}: ${heading(app)}`);
    expect(titles).toEqual(['Schritt 1 von 5: Wer?', 'Schritt 2 von 5: Wohin?', 'Schritt 3 von 5: Welche Funktion?', 'Schritt 4 von 5: Zugang?', 'Schritt 5 von 5: Prüfen']);
    expect(byText(main(app), 'button', 'Später')).toBeTruthy();
    expect(byText(main(app), 'button', 'Jetzt nicht')).toBeTruthy();

    for (let i = 0; i < 4; i++) await click(byText(main(app), 'button', 'Zurück'));
    expect(heading(app)).toBe('Wer?');
    expect(field(app, 'input[name="given_name"]').value).toBe('Anna');
    expect(field(app, 'input[name="family_name"]').value).toBe('Muster');
    expect(writes(mock)).toEqual([]);
  });

  it('marks empty names as required, focuses the first and asks the core nothing', async () => {
    const { app, mock } = await open();
    await next(app);
    expect(heading(app)).toBe('Wer?');
    for (const name of ['given_name', 'family_name']) {
      const el = field(app, `input[name="${name}"]`);
      expect(el.getAttribute('aria-invalid'), name).toBe('true');
      expect(document.getElementById(el.getAttribute('aria-describedby')!)?.textContent).toBe('Bitte fülle dieses Feld aus.');
    }
    expect(document.activeElement).toBe(field(app, 'input[name="given_name"]'));
    expect(field(app, 'input[name="given_name"]').getAttribute('autocomplete')).toBe('off');
    expect(writes(mock)).toEqual([]);
  });

  it('starts with "Keine besondere Funktion" and no access; "Weiter" waits for a choice', async () => {
    const { app } = await open();
    await fillWho(app);
    await next(app);
    await next(app);
    expect(field(app, '[data-role-card=""] input').checked).toBe(true);
    expect([...main(app).querySelectorAll<HTMLInputElement>('[data-role-card] input')].filter((i) => i.checked)).toHaveLength(1);
    await next(app);
    expect(heading(app)).toBe('Zugang?');
    expect([...main(app).querySelectorAll<HTMLInputElement>('input[name="access"]')].some((i) => i.checked)).toBe(false);
    expect(nextButton(app).getAttribute('aria-disabled')).toBe('true');
    // The reason stands next to the button, and pressing it says so and goes to the choices.
    expect(document.getElementById(nextButton(app).getAttribute('aria-describedby')!)?.textContent).toBe('Wähle zuerst eine Möglichkeit, dann geht es weiter.');
    await next(app);
    expect(heading(app)).toBe('Zugang?');
    expect(main(app).querySelector('[role="alert"]')?.textContent).toBe('Bitte wähle, wie die Person Zugang bekommt.');
    expect(main(app).querySelector('[data-choose-hint]')).toBeNull();
    expect(main(app).textContent).toContain('Funktionen wirken erst mit Zugang.');
    // The club keeps no addresses: mail is off, with the reason, and the focus is on the first choice left.
    const mail = field(app, 'input[name="access"][value="mail"]');
    expect(mail.disabled).toBe(true);
    expect(document.getElementById(mail.getAttribute('aria-describedby')!)?.textContent).toContain('keine E-Mail-Adressen');
    expect(document.activeElement).toBe(field(app, 'input[name="access"][value="link"]'));
    expect(main(app).querySelector('[data-access-card="none"]')?.textContent).toContain('Noch keinen Zugang einrichten');
    await click(field(app, 'input[name="access"][value="link"]'));
    expect(nextButton(app).hasAttribute('aria-disabled')).toBe(false);
    expect(main(app).querySelector('[role="alert"]')?.textContent).toBe('');
    await next(app);
    expect(heading(app)).toBe('Prüfen');
    expect(main(app).querySelector('[data-wizard-money]')).toBeNull();
  });
});

describe('an invitation by mail for a new person', () => {
  async function toAccess(options: Options = {}) {
    const opened = await open(undefined, { fields: ['email'], ...options });
    await fillWho(opened.app);
    await next(opened.app);
    await next(opened.app);
    await next(opened.app);
    return opened;
  }

  it('asks for the address in the card, checks it and sends it with the member, never into the draft', async () => {
    const { app, mock } = await toAccess();
    expect(requests(mock).some((r) => r.endsWith('/api/v1/accounts/invites/mail'))).toBe(true);
    expect(main(app).querySelector('input[name="email"]')).toBeNull();
    await click(field(app, 'input[name="access"][value="mail"]'));
    const email = field(app, '[data-access-email] input[name="email"]');
    expect(email.getAttribute('autocomplete')).toBe('off');
    await next(app);
    expect(heading(app)).toBe('Zugang?');
    expect(email.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(email);
    await type(email, 'anna@');
    await next(app);
    expect(document.getElementById(email.getAttribute('aria-describedby')!)?.textContent).toBe('Bitte gib eine E-Mail-Adresse wie name@example.org ein.');
    await type(email, 'anna@example.org');
    await next(app);
    expect(heading(app)).toBe('Prüfen');
    expect(field(app, '[data-summary-row="access"]').textContent).toContain('Einladung per E-Mail an anna@example.org');

    await click(byText(main(app), 'button', 'Später'));
    await flush();
    expect(window.sessionStorage.getItem(DRAFT_KEY)).not.toContain('example.org');
    await click(byText(main(app), '[data-person-draft] a', 'Angefangene Einrichtung von Anna fortsetzen'));
    await flush();
    await flush();
    // The address is gone with "Später": setting up asks for it again in step 4.
    expect(heading(app)).toBe('Prüfen');
    await click(nextButton(app));
    await flush();
    expect(heading(app)).toBe('Zugang?');
    const again = field(app, '[data-access-email] input[name="email"]');
    expect(again.getAttribute('aria-invalid')).toBe('true');
    await type(again, 'anna@example.org');
    await next(app);
    await click(nextButton(app));
    await flush();
    await flush();
    expect(writePaths(mock)).toEqual(['POST /api/v1/members', 'POST /api/v1/accounts/invites']);
    const member = writes(mock)[0]!;
    expect(JSON.parse(member.slice(member.indexOf('{')))).toMatchObject({ email: 'anna@example.org' });
    const invite = writes(mock)[1]!;
    expect(JSON.parse(invite.slice(invite.indexOf('{')))).toMatchObject({ send_mail: true });
    expect(heading(app)).toBe('Anna Muster ist eingerichtet');
  });

  it('keeps the address out of the member without mail', async () => {
    const { app, mock } = await toAccess();
    await click(field(app, 'input[name="access"][value="mail"]'));
    await type(field(app, 'input[name="email"]'), 'anna@example.org');
    await click(field(app, 'input[name="access"][value="link"]'));
    await next(app);
    await click(nextButton(app));
    await flush();
    await flush();
    expect(writes(mock)[0]).not.toContain('example.org');
  });

  it('turns mail off with the reason while the mailbox of the club is not ready', async () => {
    const { app } = await toAccess({ mail: { available: false, reason: 'not_configured' } });
    const mail = field(app, 'input[name="access"][value="mail"]');
    expect(mail.disabled).toBe(true);
    expect(document.getElementById(mail.getAttribute('aria-describedby')!)?.textContent).toBe('Das Postfach des Vereins ist noch nicht eingerichtet.');
    expect(field(app, 'input[name="access"][value="link"]').disabled).toBe(false);
  });

  it('takes an address the core refuses back to step 4', async () => {
    const { app } = await toAccess({
      fail: (method, p) => (method === 'POST' && p === '/api/v1/members' ? jsonResponse({ error: 'invalid', fields: { email: 'invalid' } }, 400) : undefined),
    });
    await click(field(app, 'input[name="access"][value="mail"]'));
    await type(field(app, 'input[name="email"]'), 'anna@example.org');
    await next(app);
    await click(nextButton(app));
    await flush();
    expect(heading(app)).toBe('Zugang?');
    const email = field(app, 'input[name="email"]');
    expect(email.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(email);
  });
});

describe('step 2 and 3', () => {
  it('names the roles a group brings and offers only groups kept by hand', async () => {
    const { app } = await open();
    await fillWho(app);
    await next(app);
    expect([...main(app).querySelectorAll('[data-group-card]')].map((e) => e.getAttribute('data-group-card'))).toEqual([TRAINERS]);
    expect(field(app, `[data-group-card="${TRAINERS}"]`).textContent).toContain('Bringt mit: Zeugwart');
    expect(main(app).textContent).not.toContain('Alle Fußballer');
  });

  it('says when groups could not be loaded instead of "nothing there", and loads again', async () => {
    let broken = true;
    const { app } = await open(undefined, {
      departments: [],
      fail: (method, p) => (broken && method === 'GET' && p === '/api/v1/groups' ? jsonResponse({ error: 'internal' }, 500) : undefined),
    });
    await fillWho(app);
    await next(app);
    expect(field(app, '[data-load-failed]').textContent).toContain('ließen sich gerade nicht laden');
    expect(main(app).textContent).not.toContain('Du kannst gleich weitermachen.');
    broken = false;
    await click(byText(field(app, '[data-load-failed]'), 'button', 'Erneut versuchen'));
    await flush();
    await flush();
    expect(main(app).querySelector('[data-load-failed]')).toBeNull();
    expect(main(app).querySelector('[data-wizard-groups]')?.textContent).toContain('Gruppen mit Regel füllen sich von allein');
  });

  it('shows name, for whom and "Kann:" without right IDs; a card out of reach says why', async () => {
    const { app } = await open();
    await fillWho(app);
    await next(app);
    await next(app);
    const kasse = field(app, '[data-role-card="kassenwart"]');
    expect(kasse.textContent).toContain('Kassenwart');
    expect(kasse.textContent).toContain('Kasse, Beiträge und Spenden');
    expect(kasse.textContent).toContain('Kann:');
    expect(kasse.textContent).toContain('Buchungen erfassen');
    expect(main(app).querySelector('[data-wizard-roles]')?.textContent).not.toMatch(/core\.|finanzen\./);
    const vorstand = field(app, '[data-role-card="vorstand"] input');
    expect(vorstand.disabled).toBe(true);
    expect(document.getElementById(vorstand.getAttribute('aria-describedby')!)?.textContent).toContain('Dafür fehlen dir Rechte');
    // The club's own roles follow, administration last.
    const ids = [...main(app).querySelectorAll('[data-role-card]')].map((e) => e.getAttribute('data-role-card'));
    expect(ids).toEqual(['', 'kassenwart', 'abteilungsleitung', 'vorstand', 'zeugwart', 'admin']);
  });

  it('never folds the rights on a card: they are what ticking it gives', async () => {
    const { app } = await open(undefined, { measure: () => true });
    await fillWho(app);
    await next(app);
    await next(app);
    expect(main(app).querySelector('[data-wizard-roles]')).not.toBeNull();
    // The introduction of the step folds, the cards do not.
    expect(main(app).querySelectorAll('[data-role-card] [data-expandable], [data-role-card] button')).toHaveLength(0);
  });

  it('asks "Für welche Abteilung?" for Abteilungsleitung, prefilled from step 2', async () => {
    const { app } = await open();
    await fillWho(app);
    await next(app);
    await choose(field<HTMLSelectElement>(app, 'select[name="department_id"]'), TENNIS);
    await next(app);
    await click(field(app, '[data-role-card="abteilungsleitung"] input'));
    const select = field<HTMLSelectElement>(app, '[data-role-department="abteilungsleitung"] select');
    expect(select.value).toBe(TENNIS);
    expect(main(app).querySelector('[data-role-department] label')?.textContent).toBe('Für welche Abteilung? (Abteilungsleitung)');
    // "Keine besondere Funktion" is no longer chosen; choosing it again drops the others.
    expect(field(app, '[data-role-card=""] input').checked).toBe(false);
    await click(field(app, '[data-role-card=""] input'));
    expect(field(app, '[data-role-card="abteilungsleitung"] input').checked).toBe(false);
  });

  it('turns Abteilungsleitung off with the reason while the club has no departments', async () => {
    const { app } = await open(undefined, { departments: [] });
    await fillWho(app);
    await next(app);
    await next(app);
    const card = field(app, '[data-role-card="abteilungsleitung"] input');
    expect(card.disabled).toBe(true);
    expect(document.getElementById(card.getAttribute('aria-describedby')!)?.textContent).toBe(
      'Diese Funktion gilt für eine Abteilung, und der Verein hat noch keine.',
    );
  });

  it('on a phone shows "am Computer" instead of the cards and gives no role', async () => {
    setDevice(PHONE);
    const { app, mock } = await open();
    await fillWho(app);
    await next(app);
    await next(app);
    expect(main(app).querySelector('[data-roles-phone]')?.textContent).toContain('Funktionen bitte am Computer vergeben.');
    expect(main(app).querySelector('[data-role-card]')).toBeNull();
    await next(app);
    await click(field(app, 'input[name="access"][value="link"]'));
    await next(app);
    await click(nextButton(app));
    await flush();
    const invite = writes(mock).find((w) => w.startsWith('POST /api/v1/accounts/invites'));
    expect(invite).toBeDefined();
    expect(invite).not.toContain('roles');
  });

  it('on a phone "Trotzdem in der Desktop-Ansicht öffnen" in step 3 asks and stays on step 3', async () => {
    setDevice(PHONE);
    const { app } = await open();
    await fillWho(app);
    await next(app);
    await next(app);
    expect(progress(app)).toBe('Schritt 3 von 5');
    const button = byText(main(app), '[data-desktop-only-line] button', 'Trotzdem in der Desktop-Ansicht öffnen');
    expect(button.getAttribute('type')).toBe('button');
    await click(button);
    await flush();
    expect(progress(app)).toBe('Schritt 3 von 5');
    expect([...document.querySelectorAll('dialog')].find((d) => d.open)?.textContent).toContain('Trotzdem öffnen?');
  });
});

describe('step 3 when roles fail to load', () => {
  it('says that roles may be missing, keeps the cards and loads again on "Erneut versuchen"', async () => {
    let failures = 1;
    const { app } = await open(undefined, {
      fail: (method, p) => (method === 'GET' && p === '/api/v1/role-templates' && failures-- > 0 ? jsonResponse({ error: 'internal' }, 500) : undefined),
    });
    await fillWho(app);
    await next(app);
    await next(app);
    expect(heading(app)).toBe('Welche Funktion?');
    const note = main(app).querySelector('[data-roles-load-failed]')!;
    expect(note.getAttribute('role')).toBe('note');
    expect(note.textContent).toContain('Die Funktionen ließen sich gerade nicht laden. Deshalb fehlen hier vielleicht welche.');
    expect(main(app).querySelector('[data-role-card="kassenwart"]')).toBeNull();
    // What did load stays to choose.
    await click(field(app, '[data-role-card="zeugwart"] input'));
    expect(field(app, '[data-role-card="zeugwart"] input').checked).toBe(true);

    await click(byText(note as HTMLElement, 'button', 'Erneut versuchen'));
    await flush();
    await flush();
    expect(heading(app)).toBe('Welche Funktion?');
    expect(main(app).querySelector('[data-roles-load-failed]')).toBeNull();
    expect(main(app).querySelector('[data-role-card="kassenwart"]')).not.toBeNull();
    expect(field(app, '[data-role-card="zeugwart"] input').checked).toBe(true);
  });
});

describe('step 5 and saving', () => {
  it('shows what the person may then do, the money notice, and writes in order with one confirmation', async () => {
    const { app, mock } = await open();
    await walkThrough(app);
    expect(heading(app)).toBe('Prüfen');
    const rights = field(app, '[data-person-rights]');
    expect(rights.querySelector('h2')?.textContent).toBe('Anna Muster darf dann:');
    const sentences = [...rights.querySelectorAll('[data-right-sentence]')].map((e) => e.textContent);
    expect(sentences.some((s) => s?.includes('Buchungen erfassen') && s.includes('Funktion Kassenwart'))).toBe(true);
    expect(sentences.some((s) => s?.includes('Gruppe Übungsleiter'))).toBe(true);
    expect(rights.querySelector('[data-rights-not]')?.textContent).toContain('Nicht:');
    expect(main(app).querySelector('[data-wizard-money]')?.textContent).toContain('Geld des Vereins');
    expect(field(app, '[data-summary-row="roles"]').textContent).toContain('Kassenwart');
    expect(nextButton(app).textContent).toBe('Mit Passkey bestätigen und einrichten');
    expect(h.confirm).not.toHaveBeenCalled();

    await click(nextButton(app));
    await flush();
    await flush();
    expect(h.confirm).toHaveBeenCalledTimes(1);
    expect(writePaths(mock)).toEqual([
      'POST /api/v1/role-templates/kassenwart',
      'POST /api/v1/members',
      `POST /api/v1/groups/${TRAINERS}/members`,
      'POST /api/v1/accounts/invites',
    ]);
    const invite = writes(mock).at(-1)!;
    expect(JSON.parse(invite.slice(invite.indexOf('{')))).toMatchObject({ roles: [{ role: 'kassenwart' }] });
    expect(JSON.parse(writes(mock)[1]!.slice(writes(mock)[1]!.indexOf('{')))).toMatchObject({ department_id: FB, fee_type_id: deptId(101) });

    expect(heading(app)).toBe('Anna Muster ist eingerichtet');
    expect(document.title).not.toContain('Anna');
    expect(main(app).querySelector('[data-link-once]')?.textContent).toContain('Bitte kopiere den Link jetzt');
    expect(main(app).querySelector<HTMLInputElement>('input[readonly]')?.value).toBe('https://verein.example.org/einladung#tok');
    expect(byText(main(app), 'a', 'Zur Personenseite').getAttribute('href')).toMatch(/^\/verwaltung\/personen\/[0-9a-f-]{36}$/);
    expect(byText(main(app), 'button', 'Weitere Person einrichten')).toBeTruthy();
    expect(byText(main(app), 'a', 'Angaben ergänzen')).toBeTruthy();
    expect(window.sessionStorage.getItem(DRAFT_KEY)).toBeNull();
  });

  it('goes on when someone created the role of the template meanwhile', async () => {
    const fail = (method: string, p: string): Answer =>
      method === 'POST' && p === '/api/v1/role-templates/kassenwart' ? jsonResponse({ error: 'changed' }, 409) : undefined;
    const { app, mock } = await open(undefined, { fail });
    await walkThrough(app);
    await click(nextButton(app));
    await flush();
    await flush();
    expect(writePaths(mock).at(-1)).toBe('POST /api/v1/accounts/invites');
    expect(heading(app)).toBe('Anna Muster ist eingerichtet');
  });

  it('warns that a role without access is not saved, and then needs no confirmation', async () => {
    const { app, mock } = await open();
    await fillWho(app);
    await next(app);
    await next(app);
    await click(field(app, '[data-role-card="kassenwart"] input'));
    await next(app);
    await click(field(app, 'input[name="access"][value="none"]'));
    // Step 4 says it already, step 5 again with a way back.
    expect(main(app).querySelector('[data-access-roles-dropped]')?.textContent).toContain('Kassenwart vergibst du erst, wenn die Person einen Zugang hat');
    await next(app);
    const dropped = field(app, '[data-roles-dropped]');
    expect(dropped.textContent).toContain('auf ihrer Personenseite mit „Funktion vergeben“');
    await click(field(app, '[data-choose-access]'));
    expect(heading(app)).toBe('Zugang?');
    await next(app);
    expect(nextButton(app).textContent).toBe('Einrichten');
    await click(nextButton(app));
    await flush();
    expect(h.confirm).not.toHaveBeenCalled();
    expect(writePaths(mock)).toEqual(['POST /api/v1/members']);
    expect(heading(app)).toBe('Anna Muster ist eingerichtet');
  });

  it('lists a partial failure and retries only what is open, also after a reload', async () => {
    let groupFails = true;
    const fail = (method: string, p: string): Answer =>
      groupFails && method === 'POST' && p.startsWith('/api/v1/groups/') ? jsonResponse({ error: 'internal' }, 500) : undefined;
    const { app, mock } = await open(undefined, { fail });
    await walkThrough(app);
    await click(nextButton(app));
    await flush();

    const failure = field(app, '[data-wizard-failure]');
    // The whole list is the alert and has the focus.
    expect(failure.getAttribute('role')).toBe('alert');
    expect(document.activeElement).toBe(failure);
    expect(failure.querySelector('[data-task="member"]')?.getAttribute('data-task-state')).toBe('done');
    expect(failure.querySelector(`[data-task="group:${TRAINERS}"]`)?.getAttribute('data-task-state')).toBe('failed');
    expect(failure.querySelector(`[data-task="group:${TRAINERS}"]`)?.textContent).toContain('nicht geklappt');
    expect(failure.querySelector('[data-task="invite"]')?.getAttribute('data-task-state')).toBe('open');
    expect(readDraft()?.memberId).toMatch(/^[0-9a-f-]{36}$/);
    expect(byText(main(app), 'button', 'Ohne diesen Teil abschließen')).toBeTruthy();

    // A reload with the draft: the assistant comes back at step 5 and never creates the member again.
    unmountAll();
    const again = await renderMembersApp({ path: '/verwaltung/personen/neu' });
    await flush();
    await flush();
    expect(again.container.querySelector('main h1')?.textContent).toBe('Prüfen');
    expect(again.container.querySelector('[data-member-exists]')).toBeNull();
    groupFails = false;
    await click(again.container.querySelector('main button[data-wizard-next]'));
    await flush();
    await flush();
    expect(writePaths(mock).filter((w) => w === 'POST /api/v1/members')).toHaveLength(1);
    expect(writePaths(mock).filter((w) => w.startsWith('POST /api/v1/groups/'))).toHaveLength(2);
    expect(again.container.querySelector('main h1')?.textContent).toBe('Anna Muster ist eingerichtet');
  });

  it('"Erneut versuchen" in the same page skips the member', async () => {
    let groupFails = true;
    const { app, mock } = await open(undefined, {
      fail: (method, p) => (groupFails && method === 'POST' && p.startsWith('/api/v1/groups/') ? jsonResponse({ error: 'internal' }, 500) : undefined),
    });
    await walkThrough(app);
    await click(nextButton(app));
    await flush();
    expect(nextButton(app).textContent).toBe('Erneut versuchen');
    groupFails = false;
    await click(nextButton(app));
    await flush();
    await flush();
    expect(writePaths(mock).filter((w) => w === 'POST /api/v1/members')).toHaveLength(1);
    expect(writePaths(mock).filter((w) => w.startsWith('POST /api/v1/role-templates'))).toHaveLength(1);
    expect(h.confirm).toHaveBeenCalledTimes(1);
    expect(heading(app)).toBe('Anna Muster ist eingerichtet');
  });

  it('takes a field the core refuses back to its step', async () => {
    const { app } = await open(undefined, {
      fail: (method, p) => (method === 'POST' && p === '/api/v1/members' ? jsonResponse({ error: 'invalid', fields: { family_name: 'invalid_chars' } }, 400) : undefined),
    });
    await fillWho(app);
    await next(app);
    await next(app);
    await next(app);
    await click(field(app, 'input[name="access"][value="none"]'));
    await next(app);
    await click(nextButton(app));
    await flush();
    expect(heading(app)).toBe('Wer?');
    const family = field(app, 'input[name="family_name"]');
    expect(family.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(family);
    expect(field(app, 'input[name="given_name"]').value).toBe('Anna');
  });
  it('takes a refused department back to step 2', async () => {
    const { app } = await open(undefined, {
      fail: (method, p, b) =>
        method === 'POST' && p === '/api/v1/members' && b.department_id ? jsonResponse({ error: 'invalid', fields: { department_id: 'unknown' } }, 400) : undefined,
    });
    await fillWho(app);
    await next(app);
    await choose(field<HTMLSelectElement>(app, 'select[name="department_id"]'), TENNIS);
    await next(app);
    await next(app);
    await click(field(app, 'input[name="access"][value="none"]'));
    await next(app);
    await click(nextButton(app));
    await flush();
    expect(heading(app)).toBe('Wohin?');
    const select = field<HTMLSelectElement>(app, 'select[name="department_id"]');
    expect(document.getElementById(select.getAttribute('aria-describedby')!)?.textContent).toBe('Das gibt es nicht mehr. Lade die Seite neu.');
    expect(document.activeElement).toBe(select);
  });
});

describe('the draft', () => {
  it('"Später" keeps only names and ids in sessionStorage, and the list continues it', async () => {
    const { app } = await open();
    await fillWho(app);
    await next(app);
    await choose(field<HTMLSelectElement>(app, 'select[name="department_id"]'), FB);
    await click(byText(main(app), 'button', 'Später'));
    await flush();
    expect(app.current().pathname).toBe('/verwaltung/personen');
    expect(window.localStorage.length).toBe(0);
    const raw = window.sessionStorage.getItem(DRAFT_KEY)!;
    expect(JSON.parse(raw)).toMatchObject({ step: 1, givenName: 'Anna', familyName: 'Muster', departmentId: FB, memberId: null });
    expect(raw).not.toMatch(/birth|street|city|link|einladung/i);

    const resume = byText(main(app), '[data-person-draft] a', 'Angefangene Einrichtung von Anna fortsetzen');
    await click(resume);
    await flush();
    await flush();
    expect(heading(app)).toBe('Wohin?');
    expect(field<HTMLSelectElement>(app, 'select[name="department_id"]').value).toBe(FB);
  });

  it('"Verwerfen" on the list drops it', async () => {
    window.sessionStorage.setItem(DRAFT_KEY, JSON.stringify({ step: 1, givenName: 'Anna', familyName: 'M', joinedOn: '2026-12-09', number: '', departmentId: '', feeTypeId: '', groupIds: [], roles: [], access: null, memberId: null }));
    const { app } = await open('/verwaltung/personen');
    await click(byText(main(app), '[data-person-draft] button', 'Verwerfen'));
    expect(main(app).querySelector('[data-person-draft]')).toBeNull();
    expect(window.sessionStorage.getItem(DRAFT_KEY)).toBeNull();
  });

  it('"Jetzt nicht" drops it', async () => {
    const { app } = await open();
    await fillWho(app);
    await click(byText(main(app), 'button', 'Später'));
    await flush();
    await click(byText(main(app), '[data-person-draft] a', 'Angefangene Einrichtung von Anna fortsetzen'));
    await flush();
    await click(byText(main(app), 'button', 'Jetzt nicht'));
    await flush();
    expect(window.sessionStorage.getItem(DRAFT_KEY)).toBeNull();
    expect(main(app).querySelector('[data-person-draft]')).toBeNull();
  });

  it('a new start without the resume link does not take an old draft over', async () => {
    window.sessionStorage.setItem(DRAFT_KEY, JSON.stringify({ step: 2, givenName: 'Alt', familyName: 'A', joinedOn: '2026-12-09', number: '', departmentId: '', feeTypeId: '', groupIds: [], roles: [], access: null, memberId: null }));
    const { app } = await open();
    expect(heading(app)).toBe('Wer?');
    expect(field(app, 'input[name="given_name"]').value).toBe('');
  });
});

describe('entries and prefill', () => {
  it('takes ?abteilung= and ?gruppe= of a group kept by hand', async () => {
    const { app } = await open(`/verwaltung/personen/neu?abteilung=${FB}&gruppe=${TRAINERS}`);
    await fillWho(app);
    await next(app);
    expect(field<HTMLSelectElement>(app, 'select[name="department_id"]').value).toBe(FB);
    expect(field(app, `[data-group-card="${TRAINERS}"] input`).checked).toBe(true);
  });

  it('drops a rule group and an unknown department from the address', async () => {
    const { app } = await open(`/verwaltung/personen/neu?abteilung=${deptId(99)}&gruppe=${ALL_FB}`);
    await fillWho(app);
    await next(app);
    expect(field<HTMLSelectElement>(app, 'select[name="department_id"]').value).toBe('');
    await next(app);
    await next(app);
    await click(field(app, 'input[name="access"][value="none"]'));
    await next(app);
    expect(field(app, '[data-summary-row="groups"]').textContent).toContain('Keine');
  });

  it('suggests the next number when the club keeps numbers', async () => {
    const { app } = await open(undefined, { fields: ['member_number'] });
    expect(field(app, 'input[name="member_number"]').value).toBe('42');
  });
});

describe('within a scope', () => {
  it('skips roles and access with the reason, needs a department of the scope and asks nothing club-wide', async () => {
    const refused: string[] = [];
    const { app, mock } = await open(undefined, {
      rights: LEADER,
      fields: ['member_number'],
      fail: (method, p) => {
        if (/^\/api\/v1\/(groups|accounts|roles|role-templates)/.test(p) || p === '/api/v1/members/next-number') {
          refused.push(`${method} ${p}`);
          return jsonResponse({ error: 'forbidden' }, 403);
        }
        return undefined;
      },
    });
    expect(field(app, 'input[name="member_number"]').value).toBe('');
    await fillWho(app);
    await next(app);
    expect(main(app).querySelector('a[href="/hilfe/abteilungen#abteilungsleitung"]')).not.toBeNull();
    const select = field<HTMLSelectElement>(app, 'select[name="department_id"]');
    expect([...select.options].map((o) => o.textContent)).toEqual(['Abteilung wählen', 'Fußball']);
    // The only department of the scope is chosen already.
    expect(select.value).toBe(FB);
    await choose(select, '');
    await next(app);
    expect(heading(app)).toBe('Wohin?');
    expect(document.getElementById(select.getAttribute('aria-describedby')!)?.textContent).toBe('Wähle eine Abteilung.');
    expect(document.activeElement).toBe(select);
    await choose(select, FB);
    await next(app);
    expect(heading(app)).toBe('Prüfen');
    expect(progress(app)).toBe('Schritt 5 von 5');
    expect(main(app).querySelector('[data-step-skipped="roles"]')?.textContent).toContain('Administration oder Vorsitz');
    expect(field(app, '[data-summary-row="access"]').textContent).toContain('Administration oder Vorsitz');
    await click(nextButton(app));
    await flush();
    expect(h.confirm).not.toHaveBeenCalled();
    expect(writePaths(mock)).toEqual(['POST /api/v1/members']);
    expect(refused).toEqual([]);
    expect(requests(mock).some((r) => r.includes('next-number'))).toBe(false);
  });

  it('skips only the roles for someone who may invite but not give roles', async () => {
    const { app } = await open(undefined, { rights: { admin: false, rights: ['core.members.read', 'core.members.write', 'core.accounts.read', 'core.accounts.invite'] } });
    await fillWho(app);
    await next(app);
    await next(app);
    expect(heading(app)).toBe('Zugang?');
    expect(main(app).querySelector('[data-step-skipped="roles"]')?.textContent).toBe('Funktionen vergibt jemand mit Administration oder Vorsitz. Dieser Schritt entfällt.');
  });

  it('says when no department of the scope is there and loads again', async () => {
    let broken = true;
    const { app } = await open(undefined, {
      rights: LEADER,
      fail: (method, p) => (broken && method === 'GET' && p === '/api/v1/departments' ? jsonResponse({ error: 'internal' }, 500) : undefined),
    });
    await fillWho(app);
    await next(app);
    const note = field(app, '[data-load-failed]');
    expect(note.textContent).toContain('ließen sich gerade nicht laden');
    broken = false;
    await click(byText(note, 'button', 'Erneut versuchen'));
    await flush();
    await flush();
    expect(main(app).querySelector('[data-load-failed]')).toBeNull();
    expect(heading(app)).toBe('Wohin?');
    expect(field<HTMLSelectElement>(app, 'select[name="department_id"]').value).toBe(FB);
  });
});
