// Unit tests of the reporter (node:test, no browser): `pnpm --filter
// @vereinos/e2e unit`, run by scripts/check.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { Finding, Kind } from './findings.ts';
import { EXIT, MAX_LINES, markdown, sameKey, summarize, where, type Run } from './report.ts';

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
