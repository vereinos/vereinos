import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { withLock } from '../../src/core.ts';
import { day } from '../../src/i18n.ts';
import { printWindow } from '../../src/printout.ts';
import { slot, status, t } from '../finanzen/steps.ts';
import { auditedYear, auditOf, INA, OLE, pastYears, show, signIn, signInAs } from './years.ts';

// The audit of a closed year in the pass "Vorjahr" (docs/browserpruefung.md):
// the set-up (setup.ts) closed the third year back and the year before
// last, and Ina and Ole signed the audit note of the third year back. Anna
// kept the books of every year and may not audit them (me.conflict).

/** The sections of the audit page, in the order of the page (nine since F4a-iii). */
const SECTIONS = ['closing', 'chain', 'reversals', 'differences', 'carry', 'late', 'reopenings', 'changes', 'imports'] as const;

/** One section of the facts of the audit page. */
function section(page: Page, id: string): Locator {
  return page.locator(`[data-section="${id}"]`);
}

/** The number in the folded title of a section ("Nachbuchungen (2)"). */
async function countOf(page: Page, id: string): Promise<number> {
  const text = (await section(page, id).locator('summary h3').textContent()) ?? '';
  return Number(/\((\d+)\)$/.exec(text)?.[1] ?? NaN);
}

/** The draft card of /audit. */
function draftCard(page: Page, year: number): Locator {
  return page.getByRole('article', { name: t('audit.draft.title', { year }) });
}

/** Ina on the audit page of year, the way the closing record leads there. */
async function inaAtAudit(page: Page, info: TestInfo, year: number): Promise<void> {
  await signInAs(page, info, INA);
  await page.goto(`/closing?year=${year}`);
  await page.getByRole('link', { name: t('closing.audit.link'), exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/audit\\?year=${year}$`));
  await expect(page.getByRole('heading', { level: 1, name: t('audit.titleYear', { year }) })).toBeVisible();
}

/** The form "Prüfentwurf anlegen" with FINDINGS and the given day and findings; leaves it unsent. */
async function fillDraft(page: Page, auditedOn: string, findings: string): Promise<void> {
  await page.getByLabel(t('audit.auditedOn'), { exact: true }).fill(auditedOn);
  await page.getByRole('radio', { name: t('audit.resultChoice.FINDINGS'), exact: true }).check();
  await page.getByLabel(t('audit.findings'), { exact: true }).fill(findings);
  await page.getByRole('radio', { name: t('audit.dischargeChoice.NO'), exact: true }).check();
}

// The year before last (Y-2) from the draft to its discarding, all under
// the lock of the year (finanzen-vorjahr-y2): a request to reopen and a
// draft never meet, and the year ends as it began, without draft and
// without note.
test('Prüfentwurf Y-2', async ({ page, vos }, info) => {
  test.setTimeout(300_000);
  const n = slot(info);
  await signIn(page);
  const { closed: year } = await pastYears(page);
  const values = { year };
  await withLock('finanzen-vorjahr-y2', async () => {
    // 1. Anna kept the books: she reads, no form.
    await page.goto(`/audit?year=${year}`);
    await expect(page.getByRole('heading', { level: 1, name: t('audit.titleYear', { year }) })).toBeVisible();
    const conflict = page.locator('[data-conflict]');
    await expect(conflict).toContainText(t('audit.conflict.text', { year }));
    await expect(page.getByText(t('audit.conflict.noDraft'), { exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: t('audit.create.button'), exact: true })).toHaveCount(0);
    await show(conflict);
    await vos.check(`Anna: Prüfung ${year} befangen, kein Formular`);

    // 2. Ina comes from the closing record; nine sections with their numbers.
    await inaAtAudit(page, info, year);
    await expect(page.locator('[data-conflict]')).toHaveCount(0);
    await expect(page.locator('[data-section]')).toHaveCount(SECTIONS.length);
    for (const id of SECTIONS) {
      await expect(section(page, id).locator('summary h3')).toHaveText(new RegExp(`^${t(`audit.facts.${id}`).replace(/[.]/g, '\\.')} \\(\\d+\\)$`));
      await expect(section(page, id)).not.toHaveAttribute('open', '');
    }
    expect(await countOf(page, 'carry')).toBe(0);
    expect(await countOf(page, 'late')).toBeGreaterThanOrEqual(1);
    await show(page.getByRole('heading', { level: 2, name: t('audit.facts.title', { year }) }));
    await vos.check(`Ina: Prüfseite ${year}, neun Abschnitte`);
    const carry = section(page, 'carry');
    await carry.locator('summary').click();
    await expect(carry).toHaveAttribute('open', '');
    await expect(carry.getByText(t('audit.facts.none'), { exact: true })).toBeVisible();
    await expect(carry.getByText(t('audit.facts.carryExplain'), { exact: true })).toBeVisible();
    await show(carry);
    await vos.check('Übertragskorrekturen aufgeklappt');
    await carry.locator('summary').click();
    await expect(carry).not.toHaveAttribute('open', '');

    // 3. The form: findings without text and a day in the future stay at their fields.
    const create = page.getByRole('button', { name: t('audit.create.button'), exact: true });
    const dayField = page.getByLabel(t('audit.auditedOn'), { exact: true });
    await expect(dayField).toHaveValue(day());
    await expect(page.getByLabel(t('audit.form.auditors'), { exact: true })).toHaveValue('2');
    await fillDraft(page, day(1), '');
    await create.click();
    const findings = page.getByLabel(t('audit.findings'), { exact: true });
    await expect(dayField).toHaveAttribute('aria-invalid', 'true');
    await expect(findings).toHaveAttribute('aria-invalid', 'true');
    await expect(page.getByText(t('audit.form.dayFuture', { today: '§' }).split('§')[0]!)).toBeVisible();
    await expect(page.getByText(t('audit.form.findingsMissing'), { exact: true })).toBeVisible();
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await show(dayField);
    await vos.check('Prüfentwurf, Feldfehler');

    // 4. Created with findings (no names) and two auditors; "Abbrechen" and
    // "Anlegen" are held while the server works. From here on a failed step
    // leaves no draft behind (cleanUp): the other projects and the short
    // tests below would else fail at the form and hide the cause.
    let release: () => void = () => {};
    const held = new Promise<void>((r) => (release = r));
    await cleanUp(page, info, year, async () => {
      const text = `Beleg fehlt, Probe ${n}`;
      await fillDraft(page, day(), text);
      await expect(dayField).not.toHaveAttribute('aria-invalid', 'true');
      await create.click();
      const ask = page.getByRole('dialog', { name: t('audit.create.confirmTitle', values) });
      await expect(ask).toBeVisible();
      await expect.poll(() => ask.evaluate((d) => d.contains(document.activeElement))).toBe(true);
      await expect(ask.getByText(t('audit.create.fixed'), { exact: true })).toBeVisible();
      await vos.check(`Prüfentwurf ${year} anlegen, Bestätigung`);
      await page.route(`**/api/years/${year}/audit/drafts`, async (route) => {
        await held;
        await route.continue();
      });
      await ask.getByRole('button', { name: t('audit.create.confirm'), exact: true }).click();
      await expect(ask.getByRole('button', { name: t('action.cancel'), exact: true })).toBeDisabled();
      await expect(ask.getByRole('button', { name: t('audit.create.confirm'), exact: true })).toBeDisabled();
      release();
      await expect(ask).toBeHidden();
      await page.unroute(`**/api/years/${year}/audit/drafts`);
      await expect(status(page, t('audit.create.done'))).toBeVisible();

      // 5. The draft card: result, findings, discharge, no signature, the sample with links into the cash book.
      const card = draftCard(page, year);
      await expect(card).toBeVisible();
      await expect(card).toContainText(t('audit.resultName.FINDINGS'));
      await expect(card).toContainText(text);
      await expect(card).toContainText(t('audit.dischargeName.NO'));
      await expect(card.getByRole('heading', { level: 3, name: t('audit.draft.signed', { n: 0, m: 2 }) })).toBeVisible();
      const sample = card.locator('section[aria-labelledby="audit-sample"]');
      const links = sample.getByRole('link').filter({ hasNotText: t('audit.sample.help') });
      expect(await links.count()).toBeGreaterThanOrEqual(1);
      const first = links.first();
      await expect(first).toHaveAttribute('href', new RegExp(`^/\\?year=${year}&account=[^&]+$`));
      await show(sample);
      await vos.check(`Prüfentwurf ${year}, Stichprobe`);
      const docNo = ((await first.textContent()) ?? '').trim();
      await first.click();
      await expect(page).toHaveURL(new RegExp(`/\\?year=${year}&account=`));
      await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
      await expect(page.getByText(docNo, { exact: true }).first()).toBeVisible();
      await page.goBack();
      await expect(card).toBeVisible();

      // 6. The draft on paper.
      const draftPrint = await printWindow(page, vos, () => card.getByRole('button', { name: t('audit.draft.print'), exact: true }).click(), 'Druckfenster Entwurf');
      expect(draftPrint).toContain('Entwurf');
      expect(draftPrint).toContain(`Bericht der Kassenprüfung für das Geschäftsjahr ${year}`);
      expect(draftPrint).toContain(text);
      expect(draftPrint).toContain('Die Kassenprüfung empfiehlt der Mitgliederversammlung die Entlastung des Vorstands nicht.');
      expect(draftPrint).toContain('Noch keine Unterschrift.');
      await expect(status(page, t('audit.printed'))).toBeVisible();

      // 7. Ina signs: a name is needed, one signature still missing, no rights to name.
      await card.getByRole('button', { name: t('audit.sign.button'), exact: true }).click();
      const sign = page.getByRole('dialog', { name: t('audit.sign.title', values) });
      await expect(sign).toBeVisible();
      await expect.poll(() => sign.evaluate((d) => d.contains(document.activeElement))).toBe(true);
      const name = sign.getByLabel(t('audit.sign.name'), { exact: true });
      await expect(name).toHaveValue('');
      await expect(sign.getByText(t('audit.sign.more_one', { count: 1 }), { exact: true })).toBeVisible();
      await expect(sign.getByText(t('audit.sign.last', values), { exact: true })).toHaveCount(0);
      await expect(sign.getByText(t('audit.sign.rights', { rights: '§' }).split('§')[0]!)).toHaveCount(0);
      await vos.check('Unterschreiben, noch eine fehlt');
      await sign.getByRole('button', { name: t('audit.sign.confirm'), exact: true }).click();
      await expect(name).toHaveAttribute('aria-invalid', 'true');
      await expect(sign.getByText(t('audit.sign.nameMissing'), { exact: true })).toBeVisible();
      await vos.check('Unterschreiben, Name fehlt');
      await name.fill(INA.name);
      await sign.getByRole('button', { name: t('audit.sign.confirm'), exact: true }).click();
      await expect(sign).toBeHidden();
      await expect(status(page, t('audit.sign.done', values))).toBeVisible();
      const signed = card.getByRole('region', { name: t('audit.draft.signed', { n: 1, m: 2 }) });
      await expect(signed).toBeVisible();
      await expect(signed.getByText(INA.name, { exact: true })).toBeVisible();
      await expect(signed).toContainText(t('audit.signedAt', { at: '' }).trim());
      await expect(card.getByText(t('audit.draft.youSigned'), { exact: true })).toBeVisible();
      await expect(card.getByRole('button', { name: t('audit.sign.button'), exact: true })).toHaveCount(0);
      await show(signed);
      await vos.check('Ina hat unterschrieben, 1 von 2');

      // 8. Anna sees the draft, may print it, neither sign nor discard.
      await signInAs(page, info);
      await page.goto(`/audit?year=${year}`);
      await expect(card).toBeVisible();
      await expect(card.getByText(t('audit.conflict.noActions'), { exact: true })).toBeVisible();
      await expect(card.getByRole('button', { name: t('audit.sign.button'), exact: true })).toHaveCount(0);
      await expect(card.getByRole('button', { name: t('audit.discard.button'), exact: true })).toHaveCount(0);
      await expect(card.getByRole('button', { name: t('audit.draft.print'), exact: true })).toBeVisible();
      await show(card.getByRole('button', { name: t('audit.draft.print'), exact: true }));
      await vos.check('Anna: Prüfentwurf ohne Unterschreiben und Verwerfen');

      // 9. Ole would give the last signature and confirms too: he cancels.
      await signInAs(page, info, OLE);
      await page.goto(`/audit?year=${year}`);
      const signButton = card.getByRole('button', { name: t('audit.sign.button'), exact: true });
      await signButton.click();
      await expect(sign).toBeVisible();
      await expect(sign.getByText(t('audit.sign.last', values), { exact: true })).toBeVisible();
      await expect(sign.getByText(t('audit.sign.rights', { rights: t('audit.right.bestaetigen') }), { exact: true })).toBeVisible();
      await vos.check('Ole: letzte Unterschrift, Bestätigen');
      await sign.getByRole('button', { name: t('action.cancel'), exact: true }).click();
      await expect(sign).toBeHidden();
      await expect(signButton).toBeFocused();
      const after = await auditOf(page, year);
      expect(after.audit).toBeNull();
      expect(after.draft?.signatures ?? []).toHaveLength(1);

      // 10. Ole discards: the form is back, with the message.
      await card.getByRole('button', { name: t('audit.discard.button'), exact: true }).click();
      const discard = page.getByRole('dialog', { name: t('audit.discard.title', values) });
      await expect(discard).toBeVisible();
      await expect(discard.getByText(t('audit.discard.signatures'), { exact: true })).toBeVisible();
      await vos.check('Prüfentwurf verwerfen, Bestätigung');
      await discard.getByRole('button', { name: t('audit.discard.confirm'), exact: true }).click();
      await expect(discard).toBeHidden();
      await expect(status(page, t('audit.discard.done'))).toBeVisible();
      await expect(card).toHaveCount(0);
      await expect(page.getByRole('heading', { level: 2, name: t('audit.create.title'), exact: true })).toBeVisible();
      await expect(page.getByRole('button', { name: t('audit.create.button'), exact: true })).toBeVisible();
      await show(page.getByRole('heading', { level: 2, name: t('audit.create.title'), exact: true }));
      await vos.check('Prüfentwurf verworfen, Formular wieder da');
      const end = await auditOf(page, year);
      expect(end.draft).toBeNull();
      expect(end.audit).toBeNull();
    }, async () => {
      release();
      await page.unrouteAll({ behavior: 'ignoreErrors' });
    });
  });
});

// The audited third year back (Y-3), only reading, as Anna: the note with
// both auditors, her conflict, the report on paper, and no way to reopen.
test('Prüfvermerk Y-3', async ({ page, vos }) => {
  test.setTimeout(120_000);
  await signIn(page);
  const year = await auditedYear(page);
  await page.goto(`/audit?year=${year}`);
  const note = page.getByRole('article', { name: t('audit.note.title', { year }) });
  await expect(note).toBeVisible();
  await expect(note).toContainText(t('audit.resultName.CLEAN'));
  await expect(note).toContainText(t('audit.dischargeName.YES'));
  await expect(note.getByText(t('audit.facts.chainHead'), { exact: true })).toBeVisible();
  const auditors = note.getByRole('region', { name: t('audit.note.auditors') });
  const ina = auditors.getByRole('listitem').filter({ hasText: INA.name });
  const ole = auditors.getByRole('listitem').filter({ hasText: OLE.name });
  await expect(ina).toContainText(t('audit.signedAt', { at: '' }).trim());
  await expect(ina).toContainText(t('audit.heldRights', { rights: t('audit.rightsNone') }));
  await expect(ole).toContainText(t('audit.signedAt', { at: '' }).trim());
  await expect(ole).toContainText(t('audit.heldRights', { rights: t('audit.right.bestaetigen') }));
  await expect(note.getByRole('button')).toHaveText([t('audit.note.print')]);
  await show(auditors);
  await vos.check(`Prüfvermerk ${year}`);

  const conflict = page.locator('[data-conflict]');
  await expect(conflict).toContainText(t('audit.conflict.text', { year }));
  await show(conflict);
  await vos.check(`Anna: Prüfvermerk ${year}, befangen`);

  const report = await printWindow(page, vos, () => note.getByRole('button', { name: t('audit.note.print'), exact: true }).click(), 'Druckfenster Prüfbericht');
  for (const sentence of [
    `Bericht der Kassenprüfung für das Geschäftsjahr ${year}`,
    `das Kassenbuch des Geschäftsjahres ${year} in VereinOS`,
    'Die Prüfung hat keine Beanstandungen ergeben.',
    'Die Kassenprüfung empfiehlt der Mitgliederversammlung die Entlastung des Vorstands.',
    `${INA.name}, bestätigt im eigenen Konto am`,
    `${OLE.name}, bestätigt im eigenen Konto am`,
    'Weitere Rechte im Modul beim Unterschreiben: keine.',
  ]) {
    expect(report).toContain(sentence);
  }
  expect(report).not.toContain('Entwurf');
  await expect(status(page, t('audit.printed'))).toBeVisible();

  await page.goto(`/closing?year=${year}`);
  await expect(page.getByText(t('closing.stateClosed', { year }), { exact: true })).toBeVisible();
  const blocked = page.getByText(t('closing.reopen.blocked.audited'), { exact: true });
  await expect(blocked).toBeVisible();
  await expect(page.getByRole('button', { name: t('closing.reopen.request'), exact: true })).toHaveCount(0);
  await show(blocked);
  await vos.check(`Wiederöffnen ${year} gesperrt, Prüfvermerk`);
});

// Short tests of single points; the known bugs are marked with knownBug
// only right before their one target expect, so a failing set-up (sign-in,
// a draft that does not come, a time-out) stays red and is never taken for
// the known bug (docs/browserpruefung.md, "Bekannte Fehler und test.fail").
// Those on the year before last take the lock and leave the year without
// draft, also when a step fails (cleanUp); Ina signs in before it. The
// focus does not depend on the colour scheme: the tests tagged @fokus run
// only in the light projects (grepInvert of the dark ones in
// playwright.config.ts), which keeps the time under the lock short.

const TICKET = 'bekannter Fehler, Finanzen F4c-iv';

/** From here on the test is the known bug what (in the projects where when holds): only the expect after this may fail. */
function knownBug(what: string, when = true): void {
  test.fail(when, `${TICKET}: ${what}`);
}

/** Runs the target check of a known bug without throwing: its error, or undefined when it held. */
async function attempt(check: () => Promise<unknown>): Promise<unknown> {
  try {
    await check();
    return undefined;
  } catch (err) {
    return err;
  }
}

/** Ends a known bug measured with attempt: marks it, then fails with the error of the target check (or passes: fixed). */
function knownBugWas(what: string, err: unknown): void {
  knownBug(what);
  if (err !== undefined) throw err;
}

/** Ina on the audit page of the year before last, before the lock; returns the year. */
async function inaAtYear(page: Page, info: TestInfo): Promise<number> {
  await signInAs(page, info, INA);
  const { closed: year } = await pastYears(page);
  await page.goto(`/audit?year=${year}`);
  await expect(page.getByRole('heading', { level: 1, name: t('audit.titleYear', { year }) })).toBeVisible();
  return year;
}

/** Under the lock: the page anew, with the form (no draft open). */
async function freshForm(page: Page): Promise<void> {
  await page.reload();
  await expect(page.getByRole('button', { name: t('audit.create.button'), exact: true })).toBeVisible();
}

/** Under the lock: Ina creates a draft (FINDINGS, two auditors) and gets its card. */
async function createDraft(page: Page, info: TestInfo, year: number): Promise<Locator> {
  await freshForm(page);
  await fillDraft(page, day(), `Fokus ${slot(info)}`);
  await page.getByRole('button', { name: t('audit.create.button'), exact: true }).click();
  const ask = page.getByRole('dialog', { name: t('audit.create.confirmTitle', { year }) });
  await ask.getByRole('button', { name: t('audit.create.confirm'), exact: true }).click();
  await expect(ask).toBeHidden();
  const card = draftCard(page, year);
  await expect(card).toBeVisible();
  return card;
}

/** Discards the open draft of year through the page as it is (an open dialog is closed first) and waits for the form. */
async function discardDraft(page: Page, year: number): Promise<void> {
  if ((await page.getByRole('dialog').count()) > 0) await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await draftCard(page, year).getByRole('button', { name: t('audit.discard.button'), exact: true }).click();
  const discard = page.getByRole('dialog', { name: t('audit.discard.title', { year }) });
  await discard.getByRole('button', { name: t('audit.discard.confirm'), exact: true }).click();
  await expect(page.getByRole('button', { name: t('audit.create.button'), exact: true })).toBeVisible();
}

/**
 * Under the lock: discards the draft of year if one is open, whatever the
 * test left behind. Through the page when it shows "Entwurf verwerfen",
 * else as Ina on the audit page anew.
 */
async function discardOpen(page: Page, info: TestInfo, year: number): Promise<void> {
  if ((await auditOf(page, year)).draft === null) return;
  const button = draftCard(page, year).getByRole('button', { name: t('audit.discard.button'), exact: true });
  if ((await button.count()) === 0) {
    await signInAs(page, info, INA);
    await page.goto(`/audit?year=${year}`);
  }
  await discardDraft(page, year);
  expect((await auditOf(page, year)).draft, `draft of ${year} after cleaning up`).toBeNull();
}

/**
 * Under the lock: runs body and then leaves year without draft (before,
 * if given, runs first, such as releasing a held route). A failing body
 * keeps its own error: a failing cleaning up after it is noted on the
 * test (annotation "Aufräumen gescheitert"), not thrown over it.
 */
async function cleanUp<T>(page: Page, info: TestInfo, year: number, body: () => Promise<T>, before?: () => Promise<void>): Promise<T> {
  const tidy = async () => {
    await before?.();
    await discardOpen(page, info, year);
  };
  let value: T;
  try {
    value = await body();
  } catch (err) {
    await tidy().catch((e: unknown) => info.annotations.push({ type: 'Aufräumen gescheitert', description: String(e) }));
    throw err;
  }
  await tidy();
  return value;
}

/** Whether the focus fell back to the body (lost) after a step. */
const focusLost = (page: Page) => page.evaluate(() => document.activeElement === null || document.activeElement === document.body);

const FOCUS = { tag: '@fokus' };

// "Prüfentwurf anlegen" with errors: the focus goes to the first field with an error.
test('Prüfentwurf: Fokus am ersten Feldfehler', FOCUS, async ({ page }, info) => {
  test.setTimeout(300_000);
  await inaAtYear(page, info);
  await withLock('finanzen-vorjahr-y2', async () => {
    await freshForm(page);
    await fillDraft(page, day(1), '');
    await page.getByRole('button', { name: t('audit.create.button'), exact: true }).click();
    const dayField = page.getByLabel(t('audit.auditedOn'), { exact: true });
    await expect(dayField).toHaveAttribute('aria-invalid', 'true');
    knownBug('nach „Prüfentwurf anlegen“ mit Fehlern steht der Fokus nicht am ersten Feld mit Fehler');
    await expect(dayField).toBeFocused({ timeout: 2_000 });
  });
});

// After "Anlegen" the form is gone: the focus must not fall back to the body.
test('Prüfentwurf: Fokus nach dem Anlegen', FOCUS, async ({ page }, info) => {
  test.setTimeout(300_000);
  const year = await inaAtYear(page, info);
  const err = await withLock('finanzen-vorjahr-y2', () =>
    cleanUp(page, info, year, async () => {
      await createDraft(page, info, year);
      return attempt(() => expect.poll(() => focusLost(page), { timeout: 2_000 }).toBe(false));
    }),
  );
  knownBugWas('nach „Anlegen und Stichprobe ziehen“ fällt der Fokus auf die Seite (body) zurück', err);
});

// "Verbindlich unterschreiben" without a name: the focus goes to the field.
test('Unterschreiben: Fokus am leeren Namen', FOCUS, async ({ page }, info) => {
  test.setTimeout(300_000);
  const year = await inaAtYear(page, info);
  const err = await withLock('finanzen-vorjahr-y2', () =>
    cleanUp(page, info, year, async () => {
      const card = await createDraft(page, info, year);
      await card.getByRole('button', { name: t('audit.sign.button'), exact: true }).click();
      const sign = page.getByRole('dialog', { name: t('audit.sign.title', { year }) });
      await sign.getByRole('button', { name: t('audit.sign.confirm'), exact: true }).click();
      const name = sign.getByLabel(t('audit.sign.name'), { exact: true });
      await expect(name).toHaveAttribute('aria-invalid', 'true');
      return attempt(() => expect(name).toBeFocused({ timeout: 2_000 }));
    }),
  );
  knownBugWas('„Verbindlich unterschreiben“ ohne Namen setzt den Fokus nicht ins Namensfeld', err);
});

// After her signature "Unterschreiben" is gone: the focus must not fall back to the body.
test('Unterschreiben: Fokus nach der Unterschrift', FOCUS, async ({ page }, info) => {
  test.setTimeout(300_000);
  const year = await inaAtYear(page, info);
  const err = await withLock('finanzen-vorjahr-y2', () =>
    cleanUp(page, info, year, async () => {
      const card = await createDraft(page, info, year);
      await card.getByRole('button', { name: t('audit.sign.button'), exact: true }).click();
      const sign = page.getByRole('dialog', { name: t('audit.sign.title', { year }) });
      await sign.getByLabel(t('audit.sign.name'), { exact: true }).fill(INA.name);
      await sign.getByRole('button', { name: t('audit.sign.confirm'), exact: true }).click();
      await expect(card.getByText(t('audit.draft.youSigned'), { exact: true })).toBeVisible();
      return attempt(() => expect.poll(() => focusLost(page), { timeout: 2_000 }).toBe(false));
    }),
  );
  knownBugWas('nach der Unterschrift (Knopf „Unterschreiben“ weg) fällt der Fokus auf die Seite (body) zurück', err);
});

// After "Entwurf verwerfen" the card is gone: the focus must not fall back to the body.
test('Verwerfen: Fokus danach', FOCUS, async ({ page }, info) => {
  test.setTimeout(300_000);
  const year = await inaAtYear(page, info);
  const err = await withLock('finanzen-vorjahr-y2', () =>
    cleanUp(page, info, year, async () => {
      await createDraft(page, info, year);
      await discardDraft(page, year);
      return attempt(() => expect.poll(() => focusLost(page), { timeout: 2_000 }).toBe(false));
    }),
  );
  knownBugWas('nach „Entwurf verwerfen“ fällt der Fokus auf die Seite (body) zurück', err);
});

/** The report of the audited year in its window, as Anna prints it. */
async function report(page: Page, vos: Parameters<typeof printWindow>[1], step: string, inspect?: (win: Page) => Promise<void>): Promise<string> {
  await signIn(page);
  const year = await auditedYear(page);
  await page.goto(`/audit?year=${year}`);
  const note = page.getByRole('article', { name: t('audit.note.title', { year }) });
  return printWindow(page, vos, () => note.getByRole('button', { name: t('audit.note.print'), exact: true }).click(), step, inspect);
}

// The report names the rights in German words, with umlaut ("bestätigen", not "bestaetigen").
test('Prüfbericht: Rechte in Worten', async ({ page, vos }) => {
  const text = await report(page, vos, 'Prüfbericht, Rechte');
  // Ole held a right when he signed: the report names one.
  expect(text).toMatch(/Weitere Rechte im Modul beim Unterschreiben: (?!keine\.)\S/);
  knownBug('der Prüfbericht nennt die Rechte als „bestaetigen“ (ohne Umlaut, wie der Schlüssel)');
  expect(text).toContain('Weitere Rechte im Modul beim Unterschreiben: bestätigen.');
});

// One entry is "1 Buchung", not "1 Buchungen".
test('Prüfbericht: eine Buchung', async ({ page, vos }) => {
  const text = await report(page, vos, 'Prüfbericht, Zahl der Buchungen');
  // The audited year has exactly one entry (setup.ts): the report counts it.
  expect(text).toMatch(/\b1 Buchung/);
  knownBug('der Prüfbericht schreibt „1 Buchungen“ statt „1 Buchung“');
  expect(text).not.toMatch(/\b1 Buchungen\b/);
});

// At 360 px the report fits the window: the chain head breaks.
test('Prüfbericht ohne Überlauf', async ({ page, vos }, info) => {
  let size = { scroll: 0, width: 0 };
  await report(page, vos, 'Prüfbericht, Breite', async (win) => {
    size = await win.evaluate(() => ({ scroll: document.documentElement.scrollWidth, width: document.documentElement.clientWidth }));
  });
  expect(size.width).toBeGreaterThan(0);
  knownBug('der Prüfbericht ist bei 360 px breiter als das Fenster (Kettenkopf bricht nicht um)', !!info.project.use.hasTouch);
  expect(size.scroll, `scrollWidth ${size.scroll} px > ${size.width} px`).toBeLessThanOrEqual(size.width);
});

// The closing record of an audited year no longer asks the auditors to enter their note.
test('Abschluss Y-3: Kassenprüfung ohne Aufforderung', async ({ page }) => {
  await signIn(page);
  const year = await auditedYear(page);
  await page.goto(`/closing?year=${year}`);
  await expect(page.getByText(t('closing.reopen.blocked.audited'), { exact: true })).toBeVisible();
  knownBug('der Abschluss eines geprüften Jahres sagt weiter „… tragen dort ihren Prüfvermerk ein“');
  await expect(page.getByText(t('closing.audit.text', { year }), { exact: true })).toHaveCount(0, { timeout: 2_000 });
});
