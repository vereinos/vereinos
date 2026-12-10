import { existsSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { expect, test } from '@playwright/test';
import { ADMIN, ADMIN_MEMBER, BACKUP_MARKERS, DEPARTMENTS, GROUPS, LEAD, LEAD_SESSION, MEMBER_DETAILS, MEMBER_FIELDS, MEMBERS, ROLE, SESSION, VIEWS, acceptInvite, api, authenticator, leadRole, pace, request, savePasskey } from '../../src/core.ts';
import { env } from '../../src/env.ts';
import { texts } from '../../src/i18n.ts';

// Set-up of the real core (project core-setup, which every core flow
// depends on; docs/browserpruefung.md, "Kern-Seiten"): the first start with
// the one-time code and a passkey of a virtual authenticator, then the test
// data through the HTTP API with the session of the administrator. Leaves
// the session and the passkey in /tmp of the runner. No checks here and
// no trace: the page holds the one-time code.
const t = texts('app');

test.use({ trace: 'off', screenshot: 'off', video: 'off' });

test('Kern einrichten', async ({ page, browser }) => {
  expect(env.setupCode, 'VOS_E2E_SETUP_CODE is missing (scripts/browsercheck --core)').not.toBe('');
  const admin = await authenticator(page);

  await page.goto('/');
  await expect(page).toHaveURL(/\/einrichten$/);
  await page.getByLabel(t('auth.setup.codeLabel')).fill(env.setupCode);
  await page.getByLabel(t('auth.setup.nameLabel')).fill(ADMIN);
  await pace(2);
  await page.getByRole('button', { name: t('auth.setup.submit') }).click();
  await expect
    .poll(async () => ((await request(page, 'GET', '/api/v1/auth/status')).body as { authenticated?: boolean }).authenticated, {
      timeout: 20_000,
    })
    .toBe(true);

  const members: { id: string }[] = [];
  for (const m of MEMBERS) members.push((await api(page, 'POST', '/api/v1/members', m)) as { id: string });
  // The administrator is a member as well, so it can invite helpers (flow gaeste).
  await api(page, 'POST', '/api/v1/members/self', ADMIN_MEMBER);
  await api(page, 'POST', '/api/v1/roles', ROLE);

  // Every optional member field on, with details of the first member; the
  // hint on the member list stays open (setting the fields would end it).
  await api(page, 'PUT', '/api/v1/members/fields', { fields: MEMBER_FIELDS });
  await api(page, 'PATCH', `/api/v1/members/${members[0]!.id}`, MEMBER_DETAILS);
  await api(page, 'PUT', '/api/v1/members/fields/wizard', { state: 'open' });

  // The departments, and the first member in the first of them.
  let membership: { department_id: string; fee_type_id: string } | undefined;
  for (const d of DEPARTMENTS) {
    const top = (await api(page, 'POST', '/api/v1/departments', { name: d.name, parent_id: null })) as { id: string };
    for (const f of d.fees) {
      const fee = (await api(page, 'POST', `/api/v1/departments/${top.id}/fee-types`, { name: f })) as { id: string };
      membership ??= { department_id: top.id, fee_type_id: fee.id };
    }
    for (const c of d.children) await api(page, 'POST', '/api/v1/departments', { name: c.name, parent_id: top.id });
  }
  await api(page, 'POST', `/api/v1/members/${members[0]!.id}/departments`, { ...membership, started_on: MEMBERS[0]!.joined_on });

  // The groups: one by hand with the first two members, one by rule over the first department.
  const manual = (await api(page, 'POST', '/api/v1/groups', { name: GROUPS.manual, kind: 'manual' })) as { id: string };
  for (const m of members.slice(0, 2)) await api(page, 'POST', `/api/v1/groups/${manual.id}/members`, { member_id: m.id });
  await api(page, 'POST', '/api/v1/groups', { name: GROUPS.rule, kind: 'rule', rule: [{ department_id: membership!.department_id, subtree: true }] });

  // An open erasure: a member with an account (invitation, accepted in a
  // context of its own) erased on request. scripts/browsercheck registered
  // a module route without a module before this run, so the erasure of the
  // account has a part at that module that cannot be done and stays open.
  const leaving = (await api(page, 'POST', '/api/v1/members', {
    given_name: 'Dora',
    family_name: 'Antrag',
    joined_on: '2020-05-04',
  })) as { id: string };
  const invite = (await api(page, 'POST', '/api/v1/accounts/invites', { member_id: leaving.id })) as { link: string };
  const other = await browser.newContext({ baseURL: env.coreURL });
  try {
    const p = await other.newPage();
    await p.goto('/');
    await acceptInvite(p, invite.link, 'Dora Antrag');
  } finally {
    await other.close();
  }
  await api(page, 'POST', `/api/v1/members/${encodeURIComponent(leaving.id)}/erase`);
  const protocol = (await api(page, 'GET', '/api/v1/erasures?limit=50')) as { open_total: number };
  expect(protocol.open_total, 'open erasures after the erasure on request').toBeGreaterThan(0);

  // The department leader (flow abteilungsleitung): an account for the
  // third member, signed in in a context of its own, and a role for one
  // department per project.
  for (const v of VIEWS) await api(page, 'POST', '/api/v1/roles', leadRole(v));
  const leadInvite = (await api(page, 'POST', '/api/v1/accounts/invites', { member_id: members[2]!.id })) as { link: string };
  const leadContext = await browser.newContext({ baseURL: env.coreURL });
  try {
    const p = await leadContext.newPage();
    await p.goto('/');
    await acceptInvite(p, leadInvite.link, LEAD);
    await leadContext.storageState({ path: LEAD_SESSION });
  } finally {
    await leadContext.close();
  }

  // The passkey for the flow anmelden, with the counter it has now.
  await savePasskey(admin, 'admin');

  await page.context().storageState({ path: SESSION });

  // The core backup of this state for the flow backup-wiederherstellen:
  // scripts/browsercheck makes it with the command of an operator once the
  // marker is there (docs/browserpruefung.md, "Kern-Seiten").
  if (env.restoreIdentity) {
    writeFileSync(path.join(env.out, BACKUP_MARKERS.ask), '');
    await expect
      .poll(() => existsSync(path.join(env.out, BACKUP_MARKERS.done)) || existsSync(path.join(env.out, BACKUP_MARKERS.failed)), { timeout: 60_000 })
      .toBe(true);
  }
});
