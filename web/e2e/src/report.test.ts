// Unit tests of the reporter (node:test, no browser): `pnpm --filter
// @vereinos/e2e unit`, run by scripts/check.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import type { Finding, Kind } from './findings.ts';
import { BLACKED_OUT, passkeySecrets, redact } from './redact.ts';
import { EXIT, MAX_LINES, flowTable, markdown, sameKey, summarize, where, type Run } from './report.ts';

const shot = 'screenshots/x/01-a.png';
const finding = (kind: Kind, detail = `${kind} detail`): Finding => ({ kind, page: '/', step: 'Schritt', detail, screenshot: shot });
const run = (flow: string, project: string, findings: Finding[] = [], status: Run['status'] = 'passed'): Run => ({
  flow,
  project,
  status: findings.length > 0 ? 'failed' : status,
  findings,
  hints: [],
  allowed: [],
  screenshots: [shot],
  csp: "default-src 'self'",
});
const selftestOK = run('selftest', 'selftest', ['axe', 'console', 'csp', 'overflow'].map((k) => finding(k as Kind)));
selftestOK.status = 'passed';

test('green flows and a working self-test give exit 0', () => {
  const r = summarize([run('imkerei/a', 'mobile-hell'), run('imkerei/a', 'desktop-hell')], selftestOK, 'flows', 12);
  assert.equal(r.result, 'ok');
  assert.equal(EXIT[r.result], 0);
  assert.equal(r.csp.module, "default-src 'self'");
  assert.equal(r.duration_s, 12);
});

test('a finding or a failed step gives exit 1', () => {
  assert.equal(summarize([run('imkerei/a', 'm', [finding('axe')])], selftestOK, 'flows', 1).result, 'findings');
  assert.equal(summarize([run('imkerei/a', 'm', [], 'failed')], selftestOK, 'flows', 1).result, 'findings');
});

test('a self-test that misses or adds a kind breaks the check: exit 2', () => {
  for (const kinds of [['axe', 'console', 'csp'], ['axe', 'console', 'csp', 'overflow', 'http']]) {
    const st = run('selftest', 'selftest', kinds.map((k) => finding(k as Kind)));
    st.status = 'passed';
    const r = summarize([run('imkerei/a', 'm')], st, 'flows', 1);
    assert.equal(r.result, 'setup_failed', kinds.join());
    assert.match(r.error ?? '', /Selbsttest/);
  }
  const noShot = run('selftest', 'selftest', ['axe', 'console', 'csp', 'overflow'].map((k) => ({ ...finding(k as Kind), screenshot: undefined })));
  noShot.status = 'passed';
  assert.equal(summarize([], noShot, 'selftest', 1).result, 'setup_failed');
  assert.equal(summarize([], undefined, 'flows', 1).result, 'setup_failed');
});

test('--selftest alone reports the four findings: exit 1', () => {
  const r = summarize([], selftestOK, 'selftest', 1);
  assert.equal(r.result, 'findings');
  const md = markdown(r);
  for (const k of ['axe', 'Konsole', 'CSP', 'Waagrechtes Scrollen']) assert.ok(md.includes(`**${k}**`), k);
});

test('no flow at all is a set-up failure', () => {
  assert.equal(summarize([], selftestOK, 'flows', 1).result, 'setup_failed');
});

test('report.md: findings first, at most 40 lines, one line per finding across runs', () => {
  const many = Array.from({ length: 100 }, (_, i) => finding('axe', `rule-${i} (serious)`));
  const runs = ['mobile-hell', 'mobile-dunkel', 'desktop-hell', 'desktop-dunkel'].map((p) => run('imkerei/a', p, many));
  const md = markdown(summarize(runs, selftestOK, 'flows', 1)).trimEnd().split('\n');
  assert.ok(md.length <= MAX_LINES, `${md.length} lines`);
  assert.equal(md[0], '# Browserprüfung imkerei: Befunde (Exit 1)');
  assert.equal(md[2], '## Befunde');
  assert.match(md[3] ?? '', /in 4 Läufen/);
  assert.ok(md.some((l) => /weitere, siehe report\.json/.test(l)));
  assert.ok(md.some((l) => l.startsWith('Dauer:')));
});

test('sameKey ignores record IDs', () => {
  const a = finding('console', '404 (/api/inspections/9fa7aa2a-59fc-4d6a-919d-90df5add143d:0)');
  const b = finding('console', '404 (/api/inspections/0b1c2d3e-0000-4d6a-919d-90df5add1430:0)');
  assert.equal(sameKey(a), sameKey(b));
  assert.notEqual(sameKey(a), sameKey(finding('http', a.detail)));
});

test('a run over its global time limit is a set-up failure: exit 2', () => {
  const r = summarize([run('imkerei/a', 'm')], selftestOK, 'flows', 600, 'timedout');
  assert.equal(r.result, 'setup_failed');
  assert.equal(EXIT[r.result], 2);
  assert.match(r.error ?? '', /Zeitlimit/);
});

test('report.md names the projects of a finding', () => {
  const all = new Set(['mobile-hell', 'mobile-dunkel', 'desktop-hell', 'desktop-dunkel']);
  assert.equal(where(all, all), 'alle 4 Projekte');
  assert.equal(where(new Set(['mobile-dunkel', 'desktop-dunkel']), all), 'desktop-dunkel, mobile-dunkel');
  const dark = finding('axe', 'color-contrast (serious): dunkel');
  const runs = [...all].map((p) => run('imkerei/a', p, p.endsWith('dunkel') ? [dark] : []));
  const md = markdown(summarize(runs, selftestOK, 'flows', 1));
  assert.match(md, /in 2 Läufen: desktop-dunkel, mobile-dunkel/);
});

test('report.md counts hints and known findings, but they do not fail the run', () => {
  const a = run('imkerei/a', 'mobile-hell');
  a.hints = [
    finding('axe', 'region (moderate): x'),
    finding('axe', 'color-contrast (ungeprüft): y'),
    finding('target', 'button „Menü“: 40 × 40 px (< 48 px)'),
  ];
  a.allowed = [finding('console', 'known 404')];
  const r = summarize([a], selftestOK, 'flows', 1);
  assert.equal(r.result, 'ok');
  const md = markdown(r);
  assert.match(md, /Hinweise, kein Fehler: axe moderate\/minor 1, axe ungeprüft 1, Ziele < 48 px \(mobil\) 1/);
  assert.match(md, /Ausgenommen: 1 bekannter Befund nach web\/e2e\/allow\.ts/);
});

test('without known findings report.md says nothing of them and report.json lists none', () => {
  const r = summarize([run('imkerei/a', 'mobile-hell'), run('imkerei/a', 'desktop-dunkel')], selftestOK, 'flows', 1);
  assert.doesNotMatch(markdown(r), /Ausgenommen/);
  const json = JSON.parse(JSON.stringify(r)) as { runs: { allowed: unknown[] }[] };
  assert.ok(json.runs.length > 0);
  for (const x of json.runs) assert.deepEqual(x.allowed, []);
});

const PROJECTS = ['desktop-dunkel', 'desktop-hell', 'mobile-dunkel', 'mobile-hell'];
const FLOWS = [
  'imkerei/am-stand',
  'imkerei/bestand',
  'imkerei/durchsicht',
  'imkerei/ernte',
  'imkerei/export',
  'imkerei/fuetterung',
  'imkerei/grundablauf',
  'imkerei/karte',
  'imkerei/koenigin',
  'imkerei/lageplan',
  'imkerei/loeschen',
  'imkerei/sammel-offline',
  'imkerei/schwarm',
  'imkerei/staende',
  'imkerei/varroa',
  'imkerei/voelker',
  'imkerei/volk-offline',
  'imkerei/wanderung',
  'imkerei/winter',
  'sdk/nav',
  'sdk/theme',
];
const matrix = (flows: string[], red?: { flow: string; project: string; findings: number }): Run[] =>
  flows.flatMap((f) =>
    PROJECTS.map((p) =>
      red && red.flow === f && red.project === p
        ? run(f, p, Array.from({ length: red.findings }, (_, i) => finding('axe', `rule-${i} (serious)`)))
        : run(f, p),
    ),
  );
const lines = (runs: Run[]) => markdown(summarize(runs, selftestOK, 'flows', 1)).trimEnd().split('\n');
const row = (md: string[], flow: string) => md.find((l) => l.startsWith(`| ${flow} |`));
const greenLine = (md: string[]) => md.find((l) => l.startsWith('Grün in allen Projekten'));
const named = (md: string[], flow: string) =>
  !!row(md, flow) || (greenLine(md) ?? '').split(': ')[1]?.split(', ').includes(flow) === true;

test('report.md: 21 green flows in 4 projects are all named, 84/84 green', () => {
  assert.equal(FLOWS.length, 21);
  const md = lines(matrix(FLOWS));
  assert.ok(md.length <= MAX_LINES, `${md.length} lines`);
  for (const f of FLOWS) assert.ok(named(md, f), f);
  assert.ok(md.includes(`| Ablauf | ${PROJECTS.join(' | ')} |`), 'header');
  assert.ok(md.some((l) => l.startsWith('| **Summe** 84/84 grün | 21/21 | 21/21 | 21/21 | 21/21 |')));
});

test('report.md: one red run with 50 findings keeps its row, the findings and all flows', () => {
  const md = lines(matrix(FLOWS, { flow: 'imkerei/volk-offline', project: 'mobile-dunkel', findings: 50 }));
  assert.ok(md.length <= MAX_LINES, `${md.length} lines`);
  assert.equal(row(md, 'imkerei/volk-offline'), '| imkerei/volk-offline | grün | grün | rot (50) | grün |');
  assert.ok(md.some((l) => l.startsWith('| **Summe** 83/84 grün | 21/21 | 21/21 | 20/21 | 21/21 |')));
  const start = md.indexOf('## Befunde');
  const end = md.indexOf('', start);
  assert.ok(start > 0 && end - start - 1 >= 5, `${end - start - 1} finding lines`);
  assert.ok(md.some((l) => /weitere, siehe report\.json/.test(l)));
  for (const f of FLOWS) assert.ok(named(md, f), f);
});

test('report.md: too many flows for the table put the green ones on one line', () => {
  const flows = Array.from({ length: 40 }, (_, i) => `imkerei/ablauf-${String(i).padStart(2, '0')}`);
  const md = lines(matrix(flows, { flow: 'imkerei/ablauf-07', project: 'desktop-hell', findings: 50 }));
  assert.ok(md.length <= MAX_LINES, `${md.length} lines`);
  assert.equal(row(md, 'imkerei/ablauf-07'), '| imkerei/ablauf-07 | grün | rot (50) | grün | grün |');
  assert.equal(row(md, 'imkerei/ablauf-00'), undefined);
  assert.equal(greenLine(md), `Grün in allen Projekten (39): ${flows.filter((f) => f !== 'imkerei/ablauf-07').join(', ')}`);
  assert.ok(md.some((l) => l.startsWith('| **Summe** 159/160 grün |')));
  const start = md.indexOf('## Befunde');
  assert.ok(md.indexOf('', start) - start - 1 >= 5);
  for (const f of flows) assert.ok(named(md, f), f);
});

test('flowTable: a flow that did not run in a project gets "–" and is not counted', () => {
  const runs = matrix(['imkerei/a', 'imkerei/b']).filter((x) => !(x.flow === 'imkerei/b' && x.project === 'mobile-hell'));
  const t = flowTable(runs);
  assert.deepEqual(
    t.rows.map((x) => [x.line, x.green]),
    [
      ['| imkerei/a | grün | grün | grün | grün |', true],
      ['| imkerei/b | grün | grün | grün | – |', false],
    ],
  );
  assert.equal(t.sum, '| **Summe** 7/7 grün | 2/2 | 2/2 | 2/2 | 1/1 |');
});

test('flowTable: flows sorted although runs are not, a failed step is red, no selftest', () => {
  const runs = [run('sdk/nav', 'mobile-hell'), selftestOK, run('imkerei/b', 'desktop-hell', [], 'failed'), run('imkerei/a', 'mobile-hell')];
  const t = flowTable(runs);
  assert.deepEqual(t.head, ['| Ablauf | desktop-hell | mobile-hell |', '| --- | --- | --- |']);
  assert.deepEqual(
    t.rows.map((x) => x.flow),
    ['imkerei/a', 'imkerei/b', 'sdk/nav'],
  );
  assert.equal(t.rows[1]?.line, '| imkerei/b | rot (0) | – |');
  assert.equal(t.sum, '| **Summe** 2/3 grün | 0/1 | 2/2 |');
});

test('report.md: few flows give the whole table and no summary line', () => {
  const md = lines(matrix(['imkerei/b', 'imkerei/a']));
  const at = md.indexOf(`| Ablauf | ${PROJECTS.join(' | ')} |`);
  assert.ok(at > 0);
  assert.deepEqual(md.slice(at + 2, at + 5), [
    '| imkerei/a | grün | grün | grün | grün |',
    '| imkerei/b | grün | grün | grün | grün |',
    '| **Summe** 8/8 grün | 2/2 | 2/2 | 2/2 | 2/2 |',
  ]);
  assert.equal(greenLine(md), undefined);
  assert.ok(!md.some((l) => l.includes('selftest')));
});

test('--core: green flows after a set-up give exit 0, without self-test', () => {
  const setup = run('core/setup', 'core-setup');
  const r = summarize([run('core/mitglieder', 'mobile-hell'), run('core/mitglieder', 'desktop-hell')], undefined, 'core', 3, 'passed', setup);
  assert.equal(r.result, 'ok');
  assert.equal(r.selftest, undefined);
  assert.equal(summarize([run('core/rollen', 'mobile-hell', [finding('csp')])], undefined, 'core', 1, 'passed', setup).result, 'findings');
});

test('--core: a failed or missing set-up is a set-up failure that names the set-up', () => {
  const failed = run('core/setup', 'core-setup', [{ ...finding('step', 'reauth: HTTP 401'), screenshot: undefined }]);
  for (const setup of [failed, undefined]) {
    const r = summarize([], undefined, 'core', 1, 'passed', setup);
    assert.equal(r.result, 'setup_failed');
    assert.equal(EXIT[r.result], 2);
    assert.match(r.error ?? '', /Einrichtung des Kerns/);
  }
  assert.match(summarize([], undefined, 'core', 1, 'passed', failed).error ?? '', /reauth: HTTP 401/);
});

test('--core: report.md names the core and its CSP', () => {
  const r = summarize([run('core/schreibtisch', 'mobile-hell')], undefined, 'core', 1, 'passed', run('core/setup', 'core-setup'));
  r.module = 'core';
  const md = markdown(r);
  assert.match(md, /^# Browserprüfung core: grün \(Exit 0\)/);
  assert.match(md, /CSP des Kerns/);
  assert.doesNotMatch(md, /CSP des Moduls/);
});

const CODE = 'ABCDE-FGHIJ-KLMNO-PQRST';
const KEY = 'MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQg+abc/def==';

test('redact blacks out the setup code with and without hyphens and the private key', () => {
  const text = `fill("${CODE}") code=ABCDEFGHIJKLMNOPQRST key ${KEY}`;
  const out = redact(text, [CODE, KEY]);
  assert.ok(!out.includes(CODE) && !out.includes('ABCDEFGHIJKLMNOPQRST') && !out.includes(KEY), out);
  assert.equal(out.split(BLACKED_OUT).length - 1, 3);
  // Nothing to black out, or a secret too short to be one: the text stays.
  assert.equal(redact('Mitglied anlegen', ['', 'ab']), 'Mitglied anlegen');
});

test('passkeySecrets reads the private keys the set-up left, base64 and URL-safe', () => {
  const dir = mkdtempSync(path.join(tmpdir(), 'vos-e2e-redact-'));
  try {
    writeFileSync(path.join(dir, 'passkey-mobile-hell.json'), JSON.stringify({ credentialId: 'x', privateKey: KEY }));
    writeFileSync(path.join(dir, 'session.json'), JSON.stringify({ cookies: [] }));
    const secrets = passkeySecrets(dir);
    assert.deepEqual(secrets, [KEY, 'MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQg-abc_def']);
    assert.deepEqual(passkeySecrets(path.join(dir, 'missing')), []);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('report.md and report.json carry no secret from a finding', () => {
  const leak = run('core/anmelden', 'mobile-hell', [finding('step', `locator.fill("${CODE}") failed; key ${KEY}`)]);
  const r = summarize([leak], undefined, 'core', 1, 'passed', run('core/setup', 'core-setup'));
  for (const text of [markdown(r), JSON.stringify(r)]) {
    const out = redact(text, [CODE, KEY]);
    assert.ok(out.includes(BLACKED_OUT));
    assert.ok(!out.includes(CODE) && !out.includes(KEY));
  }
});
