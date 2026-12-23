// Unit tests of the reporter (node:test, no browser): `pnpm --filter
// @vereinos/e2e unit`, run by scripts/check.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { FINDINGS_ERROR, SELFTEST_FAILING, axeReason, plain, strip, undecided, type Finding, type Kind, type RunData } from './findings.ts';
import { AFTER, viewOf } from './flow.ts';
import { BLACKED_OUT, clean, identityKeys, passkeySecrets, redact } from './redact.ts';
import {
  EXIT,
  MAX_LINES,
  NO_EXPECT,
  VORJAHR_PROJECT,
  VORJAHR_SETUP,
  combine,
  countExpects,
  flowTable,
  markdown,
  mergeRuns,
  partsLine,
  sameKey,
  summarize,
  where,
  type Run,
  type StepLike,
  type TestOutcome,
  type TestRun,
} from './report.ts';

const shot = 'screenshots/x/desktop-hell/ablauf/01-a.png';
const finding = (kind: Kind, detail = `${kind} detail`): Finding => ({ kind, page: '/', step: 'Schritt', detail, screenshot: shot });
const run = (flow: string, project: string, findings: Finding[] = [], status: Run['status'] = 'passed'): Run => ({
  flow,
  project,
  status: findings.length > 0 ? 'failed' : status,
  tests: [{ title: 'Ablauf', status: findings.length > 0 ? 'failed' : status }],
  findings,
  hints: [],
  allowed: [],
  screenshots: [shot],
  csp: ["default-src 'self'", "default-src 'self'; frame-ancestors 'none'"],
});
const SELFTEST_TESTS: TestOutcome[] = [
  { title: 'Selbsttest', status: 'passed' },
  { title: SELFTEST_FAILING, status: 'failed', error: 'expect(received).toBe(expected)' },
  { title: 'Selbsttest: danach grün', status: 'passed' },
];
/** The merged self-test: the five kinds, the failed step of the test that fails on purpose. */
const selftestRun = (kinds: string[], tests: TestOutcome[] = SELFTEST_TESTS): Run => {
  const st = run('selftest', 'selftest', kinds.map((k) => finding(k as Kind)));
  st.findings.push({ ...finding('step', 'expect(received).toBe(expected)'), step: 'nach „Prüfseite“' });
  st.tests = tests;
  st.status = tests.some((t) => t.status === 'failed') ? 'failed' : 'passed';
  return st;
};
const selftestOK = selftestRun(['axe', 'console', 'csp', 'overflow', 'target']);

test('green flows and a working self-test give exit 0', () => {
  const r = summarize([run('imkerei/a', 'mobile-hell'), run('imkerei/a', 'desktop-hell')], selftestOK, 'flows', 12);
  assert.equal(r.result, 'ok');
  assert.equal(EXIT[r.result], 0);
  assert.deepEqual(r.csp.module, ["default-src 'self'", "default-src 'self'; frame-ancestors 'none'"]);
  assert.match(markdown(r), /CSP des Moduls: `default-src 'self'` \+ `default-src 'self'; frame-ancestors 'none'`/);
  assert.equal(r.duration_s, 12);
});

test('a finding or a failed step gives exit 1', () => {
  assert.equal(summarize([run('imkerei/a', 'm', [finding('axe')])], selftestOK, 'flows', 1).result, 'findings');
  assert.equal(summarize([run('imkerei/a', 'm', [], 'failed')], selftestOK, 'flows', 1).result, 'findings');
});

test('a self-test that misses or adds a kind breaks the check: exit 2', () => {
  for (const kinds of [
    ['axe', 'console', 'csp', 'overflow'],
    ['axe', 'console', 'csp', 'overflow', 'target', 'http'],
  ]) {
    const st = selftestRun(kinds);
    const r = summarize([run('imkerei/a', 'm')], st, 'flows', 1);
    assert.equal(r.result, 'setup_failed', kinds.join());
    assert.match(r.error ?? '', /Selbsttest/);
  }
  const noShot = selftestRun(['axe', 'console', 'csp', 'overflow', 'target']);
  noShot.findings = noShot.findings.map((f) => ({ ...f, screenshot: undefined }));
  assert.equal(summarize([], noShot, 'selftest', 1).result, 'setup_failed');
  assert.equal(summarize([], undefined, 'flows', 1).result, 'setup_failed');
});

test('--selftest alone reports the five findings: exit 1', () => {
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
  ];
  a.allowed = [finding('console', 'known 404')];
  const r = summarize([a], selftestOK, 'flows', 1);
  assert.equal(r.result, 'ok');
  const md = markdown(r);
  assert.match(md, /Hinweise, kein Fehler: axe moderate\/minor 1, axe ungeprüft 1;/);
  assert.match(md, /Ausgenommen: 1 bekannter Befund nach web\/e2e\/allow\.ts/);
});

test('axeReason names the messageKey of a check, else its id, never the message', () => {
  assert.equal(axeReason({ any: [{ id: 'color-contrast', data: { fgColor: '#000', messageKey: 'bgOverlap' } }] }), 'bgOverlap');
  assert.equal(axeReason({ all: [{ id: 'aria-valid-attr-value', data: { messageKey: 'controlsWithinPopup', needsReview: 'aria-controls="x"' } }] }), 'controlsWithinPopup');
  assert.equal(axeReason({ any: [{ id: 'label-content-name-mismatch', data: null }] }), 'label-content-name-mismatch');
  assert.equal(axeReason({ any: [{ id: 'x', data: { messageKey: 'Anna Kasse <b>' } }] }), 'x');
  assert.equal(axeReason({}), 'unbekannt');
});

test('report.md counts undecided axe hints by reason', () => {
  const a = run('core/a', 'mobile-hell');
  a.hints = [
    finding('axe', 'color-contrast (ungeprüft, bgOverlap): Kontrast – .a'),
    finding('axe', 'color-contrast (ungeprüft, bgOverlap): Kontrast – .b'),
    finding('axe', 'color-contrast (ungeprüft, pseudoContent): Kontrast – .c'),
    finding('axe', 'region (moderate): x'),
  ];
  a.animation_ms = 1500;
  const b = run('core/b', 'desktop-hell');
  b.hints = [finding('axe', 'color-contrast (ungeprüft, bgOverlap): Kontrast – .a')];
  b.animation_ms = 250;
  assert.equal(undecided(a.hints[0]!), 'color-contrast/bgOverlap');
  assert.equal(undecided(finding('axe', 'color-contrast (ungeprüft): y')), 'color-contrast');
  assert.equal(undecided(a.hints[3]!), undefined);
  const md = markdown(summarize([a, b], selftestOK, 'flows', 1));
  assert.match(md, /Hinweise, kein Fehler: axe moderate\/minor 1, axe ungeprüft 3;/);
  assert.match(md, /axe ungeprüft je Grund: color-contrast\/bgOverlap 2, color-contrast\/pseudoContent 1 \(/);
  assert.match(md, /Warten auf Animationen vor axe: 1\.8 s in allen Läufen\./);
});

test('mergeRuns adds up the animation wait of the tests of a run', () => {
  const t = (title: string, ms: number): TestRun => ({
    flow: 'core/a',
    project: 'desktop-hell',
    title,
    status: 'passed',
    data: { findings: [], hints: [], allowed: [], screenshots: [], selftest: false, animation_ms: ms },
  });
  assert.equal(mergeRuns([t('x', 300), t('y', 200)])[0]?.animation_ms, 500);
});

test('an idle hint names flow, project and step in report.md, but does not fail the run', () => {
  const a = run('imkerei/lager', 'desktop-hell');
  a.hints = [{ ...finding('idle', 'Netzwerk nach 20 s nicht ruhig; offen: GET /api/attachments/x'), step: 'Beleg am Erwerb' }];
  const r = summarize([a, run('imkerei/lager', 'mobile-hell')], selftestOK, 'flows', 1);
  assert.equal(r.result, 'ok');
  assert.equal(EXIT[r.result], 0);
  const md = markdown(r);
  assert.match(md, /^# Browserprüfung .*: grün \(Exit 0\)$/m);
  assert.match(md, /Hinweise, kein Fehler: networkidle 1;/);
  assert.match(md, /^networkidle nicht erreicht: imkerei\/lager · desktop-hell · Beleg am Erwerb\.$/m);
  assert.match(md, /\| imkerei\/lager \| grün \| grün \|/);
  assert.doesNotMatch(md, /## Befunde/);
});

test('report.md names at most three idle hints and counts each run', () => {
  const runs = ['a', 'b', 'c', 'd'].map((x) => {
    const r = run(`spenden/${x}`, 'desktop-hell');
    r.hints = [{ ...finding('idle', 'Netzwerk nach 20 s nicht ruhig; offen: POST /api/donations'), step: `Schritt ${x}` }];
    return r;
  });
  const r = summarize(runs, selftestOK, 'flows', 1);
  assert.equal(r.result, 'ok');
  const md = markdown(r);
  assert.match(md, /Hinweise, kein Fehler: networkidle 4;/);
  assert.match(
    md,
    /^networkidle nicht erreicht: spenden\/a · desktop-hell · Schritt a; spenden\/b · desktop-hell · Schritt b; spenden\/c · desktop-hell · Schritt c, … und 1 weitere\.$/m,
  );
});

test('a control under 48 px is a finding, not a hint', () => {
  const small = finding('target', 'button „Menü“: 40 × 40 px (< 48 px)');
  const r = summarize([run('imkerei/a', 'mobile-hell', [small])], selftestOK, 'flows', 1);
  assert.equal(r.result, 'findings');
  assert.equal(EXIT[r.result], 1);
  const md = markdown(r);
  assert.match(md, /^- \*\*Ziel < 48 px\*\* imkerei\/a · mobile-hell · \/ · Schritt: button „Menü“: 40 × 40 px/m);
  assert.doesNotMatch(md, /Hinweise, kein Fehler/);
  assert.doesNotMatch(md, /Ziele < 48 px/);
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
  const failed = mergeRuns([{ flow: 'imkerei/b', project: 'desktop-hell', title: 'b', status: 'failed', error: 'Timeout' }])[0] as Run;
  const runs = [run('sdk/nav', 'mobile-hell'), selftestOK, failed, run('imkerei/a', 'mobile-hell')];
  const t = flowTable(runs);
  assert.deepEqual(t.head, ['| Ablauf | desktop-hell | mobile-hell |', '| --- | --- | --- |']);
  assert.deepEqual(
    t.rows.map((x) => x.flow),
    ['imkerei/a', 'imkerei/b', 'sdk/nav'],
  );
  assert.equal(t.rows[1]?.line, '| imkerei/b | rot (1) | – |');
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

// Tests of one flow, as the reporter sees them in onTestEnd.
const data = (findings: Finding[] = []): RunData => ({ findings, hints: [], allowed: [], screenshots: [shot], selftest: false });
const testRun = (title: string, status: TestRun['status'], more: Partial<TestRun> = {}): TestRun => ({
  flow: 'core/module-update',
  project: 'mobile-hell',
  title,
  status,
  data: data(),
  ...more,
});
const coreSetup = run('core/setup', 'core-setup');
const flowsOf = (tests: TestRun[]) => summarize(mergeRuns(tests), selftestOK, 'flows', 1);

test('a failed test is not hidden by a green test of the same flow that ends later, nor earlier', () => {
  const failed = testRun('erst rot', 'failed', {
    error: 'expect(received).toBe(expected)',
    data: data([{ kind: 'step', page: '/', step: 'nach „Start“', detail: 'expect(received).toBe(expected)' }]),
  });
  const passed = testRun('dann grün', 'passed');
  for (const order of [
    [failed, passed],
    [passed, failed],
  ]) {
    const runs = mergeRuns(order);
    assert.equal(runs.length, 1);
    assert.equal(runs[0]?.status, 'failed');
    assert.equal(runs[0]?.tests.length, 2);
    const r = summarize(runs, undefined, 'core', 1, 'passed', coreSetup);
    assert.equal(r.result, 'findings');
    assert.equal(EXIT[r.result], 1);
    const t = flowTable(runs);
    assert.equal(t.rows[0]?.line, '| core/module-update | rot (1) |');
    assert.equal(t.sum, '| **Summe** 0/1 grün | 0/1 |');
  }
});

const A_SHOT = 'screenshots/core/module-update/mobile-hell/a/01-a.png';
const B_SHOT = 'screenshots/core/module-update/mobile-hell/b/01-b.png';

test('mergeRuns merges findings, hints and screenshots, the trace of the first red test, the last attempt counts', () => {
  const a = testRun('a', 'passed', { data: { ...data([finding('axe')]), hints: [finding('target')], screenshots: [A_SHOT], csp: ['x', 'y'] } });
  const b = testRun('b', 'failed', { error: 'boom', trace: '/tmp/b.zip', data: { ...data([finding('axe'), finding('console')]), screenshots: [B_SHOT] } });
  const c = testRun('c', 'timedOut', { error: 'Test timeout', trace: '/tmp/c.zip' });
  const [r] = mergeRuns([a, b, c]);
  assert.deepEqual(
    r?.findings.map((f) => f.kind),
    ['axe', 'console', 'step', 'step'],
  );
  assert.deepEqual(r?.screenshots, [A_SHOT, B_SHOT, shot]);
  assert.equal(r?.hints.length, 1);
  assert.equal(r?.trace, '/tmp/b.zip');
  assert.deepEqual(r?.csp, ['x', 'y']);
  assert.deepEqual(
    r?.tests.map((t) => t.status),
    ['passed', 'failed', 'failed'],
  );
});

test('a timed-out test counts as failed, a failed test without step finding gets one from its error', () => {
  const runs = mergeRuns([testRun('hängt', 'timedOut', { data: undefined, error: 'Test timeout of 120000ms exceeded.' })]);
  assert.equal(runs[0]?.status, 'failed');
  assert.deepEqual(runs[0]?.findings, [{ kind: 'step', page: '', step: 'hängt', detail: 'Test timeout of 120000ms exceeded.' }]);
  assert.equal(EXIT[flowsOf([testRun('hängt', 'timedOut', { data: undefined })]).result], 1);
  // An error after the data was attached: the findings are there, but no step.
  const late = mergeRuns([testRun('spät', 'failed', { data: data([finding('axe')]), error: 'afterEach: kaputt' })]);
  assert.deepEqual(
    late[0]?.findings.map((f) => f.kind),
    ['axe', 'step'],
  );
  // The findings themselves failed the test: no extra step finding.
  const own = mergeRuns([testRun('befund', 'failed', { data: data([finding('axe')]), error: `1 ${FINDINGS_ERROR}` })]);
  assert.deepEqual(
    own[0]?.findings.map((f) => f.kind),
    ['axe'],
  );
});

test('a skipped test is exit 1 with the cell "übersprungen", in flows and in --core after a green set-up', () => {
  const tests = [testRun('a', 'passed'), testRun('b', 'skipped', { data: undefined })];
  const runs = mergeRuns(tests);
  assert.equal(runs[0]?.status, 'skipped');
  assert.equal(flowTable(runs).rows[0]?.line, '| core/module-update | übersprungen |');
  assert.equal(EXIT[flowsOf(tests).result], 1);
  assert.equal(EXIT[summarize(runs, undefined, 'core', 1, 'passed', coreSetup).result], 1);
  assert.match(markdown(flowsOf(tests)), /^Tests: 1 bestanden, 1 übersprungen$/m);
});

test('--core: skipped flows after a failed set-up stay exit 2 and name the set-up', () => {
  const failedSetup = mergeRuns([{ flow: 'core/setup', project: 'core-setup', title: 'Einrichtung', status: 'failed', error: 'reauth: HTTP 401' }])[0];
  const runs = mergeRuns([testRun('a', 'skipped', { data: undefined })]);
  const r = summarize(runs, undefined, 'core', 1, 'passed', failedSetup);
  assert.equal(EXIT[r.result], 2);
  assert.match(r.error ?? '', /Einrichtung des Kerns .*reauth: HTTP 401/);
});

test('an interrupted test, an interrupted run, a test that never ended and an error outside tests give exit 2', () => {
  const green = mergeRuns([testRun('a', 'passed')]);
  const cases: [string, Run[], Parameters<typeof summarize>[4], Parameters<typeof summarize>[6], RegExp][] = [
    ['interrupted test', mergeRuns([testRun('a', 'interrupted', { data: undefined })]), 'passed', {}, /1 Test abgebrochen\. Prüfung abgebrochen/],
    ['interrupted run', green, 'interrupted', {}, /Playwright wurde unterbrochen\. Prüfung abgebrochen, nicht alle Abläufe liefen/],
    ['never ended', green, 'passed', { notRun: 3 }, /3 Tests gemeldet, aber nie beendet\. Prüfung abgebrochen/],
    ['onError', green, 'failed', { errors: ['SyntaxError: Unexpected token in flows/x.spec.ts'] }, /Fehler außerhalb der Tests: SyntaxError: Unexpected token/],
  ];
  for (const [what, runs, status, outside, message] of cases) {
    const r = summarize(runs, selftestOK, 'flows', 1, status, undefined, outside);
    assert.equal(EXIT[r.result], 2, what);
    const md = markdown(r);
    assert.match(md, /Exit 2/, what);
    assert.match(md, message, what);
  }
  assert.equal(flowTable(mergeRuns([testRun('a', 'interrupted')])).rows[0]?.line, '| core/module-update | abgebrochen |');
});

test('report.md counts the tests: "Tests: … bestanden, … gescheitert …"', () => {
  const tests = [
    testRun('a', 'passed'),
    testRun('b', 'passed'),
    testRun('c', 'failed', { error: 'x' }),
    testRun('d', 'timedOut', { error: 'y' }),
    testRun('e', 'skipped'),
    { ...testRun('a', 'passed'), project: 'desktop-hell' },
  ];
  const md = markdown(flowsOf(tests));
  assert.match(md, /^Tests: 3 bestanden, 2 gescheitert, 1 übersprungen$/m);
  assert.match(markdown(flowsOf([testRun('a', 'passed')])), /^Tests: 1 bestanden$/m);
});

test('report.md stays at 40 lines for 100 flows × 4 projects with mixed status, and keeps the test line', () => {
  const statuses: TestRun['status'][] = ['passed', 'failed', 'timedOut', 'skipped', 'passed'];
  const tests: TestRun[] = [];
  for (let i = 0; i < 100; i++) {
    for (const [j, p] of PROJECTS.entries()) {
      const status = statuses[(i + j) % statuses.length] as TestRun['status'];
      tests.push({ ...testRun('t', status, { error: status === 'passed' ? undefined : `fehler ${i}` }), flow: `imkerei/f-${i}`, project: p });
    }
  }
  const r = flowsOf(tests);
  assert.equal(EXIT[r.result], 1);
  const md = markdown(r).trimEnd().split('\n');
  assert.ok(md.length <= MAX_LINES, `${md.length} lines`);
  assert.ok(md.includes('Tests: 160 bestanden, 160 gescheitert, 80 übersprungen'), md.join('\n'));
  assert.ok(md.some((l) => l.startsWith('| **Summe** ')));
  assert.ok(md.some((l) => /^… und \d+ weitere nicht grüne Abläufe, siehe report\.json$/.test(l)));
  assert.ok(md.some((l) => l.startsWith('Dauer:')));
});

test('a self-test whose failed test is missing or passed breaks the check: exit 2', () => {
  const kinds = ['axe', 'console', 'csp', 'overflow', 'target'];
  const missing = selftestRun(kinds, SELFTEST_TESTS.filter((t) => t.title !== SELFTEST_FAILING));
  const passed = selftestRun(
    kinds,
    SELFTEST_TESTS.map((t) => ({ title: t.title, status: 'passed' as const })),
  );
  for (const st of [missing, passed]) {
    const r = summarize([run('imkerei/a', 'm')], st, 'flows', 1);
    assert.equal(EXIT[r.result], 2);
    assert.equal(r.error, 'Selbsttest: gescheiterter Test nicht erkannt. Die Prüfung selbst ist kaputt.');
    assert.equal(r.selftest?.failed_test_detected, false);
    assert.match(markdown(r), /Selbsttest: gescheiterter Test nicht erkannt/);
  }
  const ok = summarize([run('imkerei/a', 'm')], selftestOK, 'flows', 1);
  assert.equal(ok.result, 'ok');
  assert.equal(ok.selftest?.failed_test_detected, true);
  assert.match(markdown(ok), /Selbsttest: erkannt axe, console, csp, overflow, target und der absichtlich gescheiterte Test\./);
  // The flows count, not the self-test with its failed test.
  assert.match(markdown(ok), /^Tests: 1 bestanden$/m);
  // The main test of the self-test must pass.
  const broken = selftestRun(kinds, [{ title: 'Selbsttest', status: 'failed' }, ...SELFTEST_TESTS.slice(1)]);
  assert.match(summarize([run('imkerei/a', 'm')], broken, 'flows', 1).error ?? '', /„Selbsttest“ nicht bestanden/);
});

test('--selftest alone names the failed test and counts the tests of the self-test', () => {
  const md = markdown(summarize([], selftestOK, 'selftest', 1));
  assert.match(md, /Befunde \(Exit 1\)/);
  assert.match(md, /\*\*Schritt\*\* selftest/);
  assert.match(md, /^Tests: 2 bestanden, 1 gescheitert$/m);
});

test('the error of a test in report.json is shortened and blacked out like a finding', () => {
  const runs = mergeRuns([testRun('a', 'failed', { data: undefined, error: `fill("${CODE}") ${'x'.repeat(500)}` })]);
  assert.ok((runs[0]?.tests[0]?.error ?? '').length <= 300);
  const out = redact(JSON.stringify(summarize(runs, undefined, 'core', 1, 'passed', coreSetup)), [CODE]);
  assert.ok(!out.includes(CODE));
});

test('clean blacks out a secret across the cut before it cuts', () => {
  const cases = [
    { name: 'setup code across 300', text: `${'x'.repeat(285)}fill("${CODE}")`, max: 300, start: CODE.slice(0, 5) },
    { name: 'setup code without hyphens across 240', text: `${'x'.repeat(230)}${CODE.replace(/-/g, '')}`, max: 240, start: 'ABCDE' },
    { name: 'passkey key across 160', text: `${'x'.repeat(150)}${KEY}`, max: 160, start: KEY.slice(0, 8) },
  ];
  for (const c of cases) {
    // Cutting first leaves the start of the secret, which redact no longer finds.
    assert.ok(redact(plain(c.text, c.max), [CODE, KEY]).includes(c.start), c.name);
    const out = clean(c.text, [CODE, KEY], c.max);
    assert.ok(!out.includes(c.start), `${c.name}: ${out}`);
    assert.ok(out.length <= c.max, c.name);
  }
  // In report.md, too: the detail of a finding is cut at 160 there.
  const r = summarize([run('core/anmelden', 'mobile-hell', [finding('step', clean(`${'y'.repeat(150)}${KEY}`, [KEY]))])], undefined, 'core', 1, 'passed', run('core/setup', 'core-setup'));
  assert.ok(!markdown(r).includes(KEY.slice(0, 8)));
});

test('strip removes escape sequences and control characters but newline and tab', () => {
  const cases = [
    { name: 'colour', in: '\u001b[31mrot\u001b[0m', out: 'rot' },
    { name: 'clear screen and cursor', in: 'a\u001b[2J\u001b[1;1Hb\u001b[?25l', out: 'ab' },
    { name: 'OSC title with BEL', in: 'a\u001b]0;Titel\u0007b', out: 'ab' },
    { name: 'OSC link with ST', in: '\u001b]8;;https://x.test\u001b\\Link\u001b]8;;\u001b\\', out: 'Link' },
    { name: 'short ESC forms', in: 'a\u001bc\u001b(Bb', out: 'ab' },
    { name: 'bell, backspace, CR, DEL, C1 CSI', in: 'a\u0007\b\r\u007f\u009b31mb', out: 'a31mb' },
    { name: 'newline and tab stay', in: 'a\n\tb', out: 'a\n\tb' },
  ];
  for (const c of cases) assert.equal(strip(c.in), c.out, c.name);
  assert.equal(plain('\u001b]0;x\u0007 ok '), 'ok');
});

const vorjahrSetup = () => run(VORJAHR_SETUP, VORJAHR_PROJECT);
const vorjahrRuns = () => [run('finanzen-vorjahr/abschluss', 'mobile-hell'), run('finanzen-vorjahr/abschluss', 'desktop-hell')];

test('vorjahr: green flows after a green set-up give exit 0, without self-test, the set-up named', () => {
  const r = summarize(vorjahrRuns(), undefined, 'vorjahr', 40, 'passed', vorjahrSetup());
  assert.equal(r.result, 'ok');
  assert.equal(r.selftest, undefined);
  assert.equal(r.setup?.flow, VORJAHR_SETUP);
  const md = markdown(r);
  assert.match(md, /Aufbau Vorjahr \(finanzen-vorjahr\/setup, Projekt finanzen-vorjahr-setup\): grün\./);
  assert.match(md, /^Tests: 3 bestanden$/m);
  assert.doesNotMatch(md, /Selbsttest/);
});

test('vorjahr: a failed set-up is a finding (exit 1) that names the set-up and lists its step', () => {
  const failed = run(VORJAHR_SETUP, VORJAHR_PROJECT, [{ ...finding('step', 'Jahr 2024 abschließen: 409'), page: '/closing?year=2024' }]);
  const r = summarize([], undefined, 'vorjahr', 1, 'failed', failed, { notRun: 8 });
  assert.equal(r.result, 'findings');
  assert.equal(EXIT[r.result], 1);
  assert.match(r.error ?? '', /Aufbau des Vorjahrs .* gescheitert.*409/);
  const md = markdown(r);
  assert.match(md, /- \*\*Schritt\*\* finanzen-vorjahr\/setup · finanzen-vorjahr-setup/);
  assert.match(md, /Aufbau Vorjahr .*: rot \(1\)\./);
  assert.match(md, /^Tests: 0 bestanden, 1 gescheitert$/m);
});

test('vorjahr: a set-up that did not run or was cut short is a set-up failure', () => {
  assert.equal(summarize(vorjahrRuns(), undefined, 'vorjahr', 1).result, 'setup_failed');
  const cut = vorjahrSetup();
  cut.status = 'interrupted';
  cut.tests = [{ title: 'Vorjahr aufbauen', status: 'interrupted' }];
  assert.equal(summarize([], undefined, 'vorjahr', 1, 'passed', cut).result, 'setup_failed');
});

test('combine: the worse result of both passes, the runs of both, the paths of the second below its folder', () => {
  const first = summarize([run('finanzen/abschluss', 'mobile-hell')], selftestOK, 'flows', 120);
  const red = run('finanzen-vorjahr/abschluss', 'desktop-hell', [finding('step', 'absichtlich gescheitert')]);
  red.trace = 'traces/finanzen-vorjahr/abschluss/desktop-hell/trace.zip';
  const second = summarize([red], undefined, 'vorjahr', 50, 'passed', vorjahrSetup());
  const both = combine(first, second, 'vorjahr', 180);
  assert.equal(both.result, 'findings');
  assert.equal(EXIT[both.result], 1);
  assert.equal(both.duration_s, 180);
  assert.equal(both.selftest?.ok, true);
  assert.deepEqual(both.runs.map((r) => r.flow), ['finanzen/abschluss', 'finanzen-vorjahr/abschluss']);
  assert.equal(both.runs[0]?.screenshots[0], shot);
  assert.equal(both.runs[1]?.screenshots[0], `vorjahr/${shot}`);
  assert.equal(both.runs[1]?.findings[0]?.screenshot, `vorjahr/${shot}`);
  assert.equal(both.runs[1]?.trace, 'vorjahr/traces/finanzen-vorjahr/abschluss/desktop-hell/trace.zip');
  assert.equal(both.setup?.screenshots[0], `vorjahr/${shot}`);
  assert.deepEqual(
    both.parts?.map((p) => [p.name, p.result, p.duration_s, p.report]),
    [
      ['Abläufe', 'ok', 120, ''],
      ['Vorjahr', 'findings', 50, 'vorjahr/report.md'],
    ],
  );
  const md = markdown(both, '.cache/browsercheck/x');
  assert.match(md, /^# Browserprüfung imkerei: Befunde \(Exit 1\)/);
  assert.match(md, /\| finanzen-vorjahr\/abschluss \|/);
  assert.match(md, /\| finanzen\/abschluss \|/);
  assert.match(md, /→ vorjahr\/screenshots\//);
  assert.match(md, /^Durchgänge: Abläufe grün \(Exit 0, 120 s\) · Vorjahr Befunde \(Exit 1, 50 s, vorjahr\/report\.md\)$/m);
  assert.match(md, /^Tests: 2 bestanden, 1 gescheitert$/m);
  assert.match(md, /^Ordner: \.cache\/browsercheck\/x /m);
  assert.ok(md.trimEnd().split('\n').length <= MAX_LINES);
});

test('combine: a set-up failure of either pass wins, errors name their pass', () => {
  const first = summarize([], selftestOK, 'flows', 1, 'timedout');
  const second = summarize(vorjahrRuns(), undefined, 'vorjahr', 1, 'passed', vorjahrSetup());
  const both = combine(first, second, 'vorjahr', 2);
  assert.equal(both.result, 'setup_failed');
  assert.match(both.error ?? '', /^Abläufe: Die Prüfung hat ihr Zeitlimit/);
  assert.equal(combine(second, first, 'vorjahr', 2).result, 'setup_failed');
  assert.match(combine(undefined, first, 'vorjahr', 2).error ?? '', /^Vorjahr: /);
});

test('combine: only the second pass ran', () => {
  const second = summarize(vorjahrRuns(), undefined, 'vorjahr', 30, 'passed', vorjahrSetup());
  const both = combine(undefined, second, 'vorjahr', 35);
  assert.equal(both.result, 'ok');
  assert.equal(both.selftest, undefined);
  assert.deepEqual(both.parts?.map((p) => p.name), ['Vorjahr']);
  assert.equal(partsLine(both.parts ?? []), 'Durchgänge: Vorjahr grün (Exit 0, 30 s, vorjahr/report.md)');
});

const BUG = 'bekannter Fehler, Finanzen F4c-iii: Druckansicht zeigt Leiste und Menü';
const bugRun = (project: string, status: TestRun['status'], more: Partial<TestRun> = {}): TestRun => ({
  flow: 'finanzen-vorjahr/abschluss',
  project,
  title: 'Druckansicht ohne Leiste und Menü',
  status,
  fail: BUG,
  error: 'expect(locator).toBeHidden() failed',
  ...more,
});

test('a known bug that fails as expected keeps exit 0 but is named: test line, section, known in report.json', () => {
  const tests = [testRun('a', 'passed', { flow: 'finanzen-vorjahr/abschluss' }), bugRun('desktop-hell', 'failed'), bugRun('desktop-dunkel', 'failed')];
  const runs = mergeRuns(tests);
  assert.deepEqual(runs.map((r) => [r.project, r.status, r.findings.length]), [['desktop-dunkel', 'passed', 0], ['desktop-hell', 'passed', 0], ['mobile-hell', 'passed', 0]]);
  const r = summarize(runs, undefined, 'vorjahr', 1, 'passed', vorjahrSetup());
  assert.equal(EXIT[r.result], 0);
  assert.deepEqual(r.known, [
    {
      flow: 'finanzen-vorjahr/abschluss',
      title: 'Druckansicht ohne Leiste und Menü',
      ticket: 'Finanzen F4c-iii',
      what: 'Druckansicht zeigt Leiste und Menü',
      projects: ['desktop-dunkel', 'desktop-hell'],
      error: 'expect(locator).toBeHidden() failed',
    },
  ]);
  const md = markdown(r);
  assert.match(md, /^Tests: 2 bestanden, bekannte Fehler: 2$/m);
  assert.match(md, /^## Bekannte Fehler \(1, test\.fail, Exit bleibt 0; behoben → test\.fail entfernen\)$/m);
  assert.match(md, /^- finanzen-vorjahr\/abschluss „Druckansicht ohne Leiste und Menü“ \(desktop-dunkel, desktop-hell\): Finanzen F4c-iii, Druckansicht zeigt Leiste und Menü$/m);
  assert.equal(flowTable(runs).rows[0]?.green, true);
});

test('a known bug that passed is fixed: exit 1, "test.fail entfernen"', () => {
  const runs = mergeRuns([bugRun('mobile-hell', 'passed', { error: undefined })]);
  assert.equal(runs[0]?.status, 'failed');
  assert.deepEqual(runs[0]?.findings.map((f) => f.detail), [`Bekannter Fehler ist behoben – test.fail entfernen (${BUG})`]);
  const r = summarize(runs, undefined, 'vorjahr', 1, 'passed', vorjahrSetup());
  assert.equal(EXIT[r.result], 1);
  assert.equal(r.known, undefined);
  assert.match(markdown(r), /Bekannter Fehler ist behoben – test\.fail entfernen/);
  assert.match(markdown(r), /^Tests: 1 bestanden, 1 gescheitert$/m);
});

test('a known bug does not hide other trouble: a timeout, findings, a skipped test, test.fail without ticket', () => {
  // Playwright counts a timeout of a test.fail test as unexpected, so do we.
  assert.equal(EXIT[flowsOf([bugRun('mobile-hell', 'timedOut', { error: 'Test timeout of 30000ms exceeded.' })]).result], 1);
  // Findings of vos.check stay findings in a test expected to fail.
  const axe = flowsOf([bugRun('mobile-hell', 'failed', { data: data([finding('axe')]) })]);
  assert.equal(EXIT[axe.result], 1);
  assert.equal(axe.known?.length, 1);
  // A skipped test is still exit 1 beside a known bug (test.fixme is no way around it).
  const skipped = flowsOf([bugRun('mobile-hell', 'failed'), testRun('b', 'skipped', { flow: 'finanzen-vorjahr/abschluss', data: undefined })]);
  assert.equal(EXIT[skipped.result], 1);
  assert.match(markdown(skipped), /^Tests: 0 bestanden, bekannte Fehler: 1, 1 übersprungen$/m);
  const bare = flowsOf([bugRun('mobile-hell', 'failed', { fail: 'kaputt' })]);
  assert.equal(EXIT[bare.result], 1);
  assert.match(bare.runs[0]?.findings[0]?.detail ?? '', /^test\.fail ohne Ticket: „kaputt“/);
});

test('the self-test: its failing test must fail for real, not as a known bug', () => {
  const tests = SELFTEST_TESTS.map((t) => (t.title === SELFTEST_FAILING ? { ...t, known: BUG } : t));
  const st = selftestRun(['axe', 'console', 'csp', 'overflow', 'target'], tests);
  const r = summarize([run('imkerei/a', 'mobile-hell')], st, 'flows', 1);
  assert.equal(r.result, 'setup_failed');
  assert.equal(r.selftest?.failed_test_detected, false);
  // A known bug in the flows leaves the self-test alone.
  const ok = summarize(mergeRuns([bugRun('mobile-hell', 'failed')]), selftestOK, 'flows', 1);
  assert.equal(EXIT[ok.result], 0);
  assert.equal(ok.selftest?.ok, true);
});

test('combine names the known bugs of both passes, report.md the traces of each pass where they are', () => {
  const first = summarize([run('finanzen/abschluss', 'mobile-hell')], selftestOK, 'flows', 120);
  const second = summarize(mergeRuns([bugRun('desktop-hell', 'failed')]), undefined, 'vorjahr', 50, 'passed', vorjahrSetup());
  const both = combine(first, second, 'vorjahr', 180);
  assert.equal(EXIT[both.result], 0);
  assert.deepEqual(both.known?.map((k) => k.projects), [['desktop-hell']]);
  assert.match(markdown(both), /^Tests: 2 bestanden, bekannte Fehler: 1$/m);

  const red = run('finanzen-vorjahr/abschluss', 'desktop-hell', [finding('step')]);
  red.trace = 'traces/finanzen-vorjahr/abschluss/desktop-hell/trace.zip';
  const redFirst = run('finanzen/abschluss', 'mobile-hell', [finding('step')]);
  redFirst.trace = 'traces/finanzen/abschluss/mobile-hell/trace.zip';
  const md = markdown(combine(summarize([redFirst], selftestOK, 'flows', 1), summarize([red], undefined, 'vorjahr', 1, 'passed', vorjahrSetup()), 'vorjahr', 2));
  assert.match(md, /^Traces der roten Läufe: traces\/…\/trace\.zip, vorjahr\/traces\/…\/trace\.zip, ansehen unter https:\/\/trace\.playwright\.dev\.$/m);
});

test('countExpects counts the expect steps, nested ones too', () => {
  const step = (category: string, steps: StepLike[] = []): StepLike => ({ category, steps });
  assert.equal(countExpects([]), 0);
  assert.equal(countExpects([step('pw:api'), step('test.step', [step('expect'), step('pw:api')]), step('expect')]), 2);
});

test('a green test that ran no expect is silent green: failed, exit 1, with its own step finding', () => {
  const empty = flowsOf([testRun('a', 'passed', { expects: 0 })]);
  assert.equal(EXIT[empty.result], 1);
  assert.deepEqual(empty.runs[0]?.findings.map((f) => f.detail), [NO_EXPECT]);
  assert.match(markdown(empty), /^Tests: 0 bestanden, 1 gescheitert$/m);
  // One expect is enough; without the count (older data) nothing changes.
  assert.equal(EXIT[flowsOf([testRun('a', 'passed', { expects: 1 })]).result], 0);
  assert.equal(EXIT[flowsOf([testRun('a', 'passed')]).result], 0);
  // A fixed known bug stays "fixed", a skipped test "skipped".
  const fixed = mergeRuns([bugRun('mobile-hell', 'passed', { error: undefined, expects: 0 })]);
  assert.match(fixed[0]?.findings[0]?.detail ?? '', /test\.fail entfernen/);
  assert.equal(mergeRuns([testRun('a', 'skipped', { expects: 0 })])[0]?.status, 'skipped');
});

test('identityKeys takes the secret keys of keygen, not its comments', () => {
  const out = '# created: 2026-12-10T09:00:00Z\n# public key: age1pq1abc\nAGE-SECRET-KEY-PQ-1ABCDEFGH\r\n';
  assert.deepEqual(identityKeys(out), ['AGE-SECRET-KEY-PQ-1ABCDEFGH']);
  assert.ok(!redact(`filled ${out}`, identityKeys(out)).includes('AGE-SECRET-KEY-PQ-1ABCDEFGH'));
  assert.deepEqual(identityKeys(''), []);
});

test('viewOf: the projects of the last core flow count as their view', () => {
  assert.equal(viewOf(`mobile-hell${AFTER}`), 'mobile-hell');
  assert.equal(viewOf('desktop-dunkel'), 'desktop-dunkel');
});
