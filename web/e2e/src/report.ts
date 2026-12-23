import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import type { FullConfig, FullResult, Reporter, Suite, TestCase, TestError, TestResult } from '@playwright/test/reporter';
import { flowOf, viewOf } from './flow.ts';
import { env, type Mode } from './env.ts';
import { FINDINGS, FINDINGS_ERROR, KNOWN_FIXED, SELFTEST_FAILING, SELFTEST_KINDS, plain, undecided, type Finding, type RunData } from './findings.ts';
import { clean, redact, runSecrets } from './redact.ts';
import { SHOT_FOLDERS, folderMap } from './shots.ts';

/**
 * Status of a test or a run, as Playwright reports it; timedOut counts as
 * failed. A run takes the worst status of its tests.
 */
export type Status = 'passed' | 'failed' | 'interrupted' | 'skipped';

const RANK: Record<Status, number> = { passed: 0, skipped: 1, interrupted: 2, failed: 3 };

/** The status of a run for the status Playwright gave a test. */
export function statusOf(s: TestResult['status']): Status {
  return s === 'timedOut' ? 'failed' : s;
}

/** One test of a run. */
export interface TestOutcome {
  title: string;
  status: Status;
  /** The error of Playwright, shortened. */
  error?: string;
  /** A known bug (test.fail) that failed as expected: the reason given to test.fail. */
  known?: string;
}

/** One flow in one project: all tests of its file there. */
export interface Run {
  flow: string;
  project: string;
  status: Status;
  tests: TestOutcome[];
  findings: Finding[];
  hints: Finding[];
  /** Known findings left out by web/e2e/allow.ts. */
  allowed: Finding[];
  screenshots: string[];
  /** Trace of the first red test, relative to the output directory. */
  trace?: string;
  csp?: string[];
  /** Time the checks waited for animations before axe, in ms. */
  animation_ms?: number;
}

/** One test in one project as the reporter saw it, the input of mergeRuns. */
export interface TestRun {
  flow: string;
  project: string;
  title: string;
  /** Status of the last attempt. */
  status: TestResult['status'];
  /** What the test attached (attachment FINDINGS), if it got that far. */
  data?: RunData;
  error?: string;
  /** Trace file of Playwright. */
  trace?: string;
  /** The reason of test.fail, for a test expected to fail (a known bug). */
  fail?: string;
  /** How many expect calls ran (steps of category expect); unknown if left out. */
  expects?: number;
}

/** The error of a test that passed without running a single expect: it checked nothing. */
export const NO_EXPECT = 'Test bestanden ohne ein einziges expect – er prüft nichts (frühes return?)';

/** A step of a test as far as countExpects needs it (TestStep of Playwright). */
export interface StepLike {
  category: string;
  steps: readonly StepLike[];
}

/** The expect calls among steps and their sub-steps. */
export function countExpects(steps: readonly StepLike[]): number {
  return steps.reduce((n, s) => n + (s.category === 'expect' ? 1 : 0) + countExpects(s.steps), 0);
}

/** Same finding in two tests of a flow: one, but every failed step stays. */
function findingKey(f: Finding): string {
  return f.kind === 'step' ? `step|${f.step}|${f.detail}` : `${f.kind}|${f.detail}`;
}

function addUnique(list: Finding[], more: Finding[] | undefined): void {
  for (const f of more ?? []) {
    if (!list.some((x) => findingKey(x) === findingKey(f))) list.push(f);
  }
}

/**
 * Merges the tests into one run per flow and project (pure, for the tests).
 * A run is only passed if all its tests passed; findings, hints, known
 * findings and screenshots of all tests are merged; trace is the one of the
 * first red test (tests in the order given). A failed test without a step
 * finding gets one from its error, so a red run never has 0 findings.
 */
export function mergeRuns(tests: TestRun[]): Run[] {
  const runs = new Map<string, Run>();
  for (const t of tests) {
    const key = `${t.flow}\n${t.project}`;
    let r = runs.get(key);
    if (!r) {
      r = { flow: t.flow, project: t.project, status: 'passed', tests: [], findings: [], hints: [], allowed: [], screenshots: [] };
      runs.set(key, r);
    }
    const findings = [...(t.data?.findings ?? [])];
    // A known bug that failed as Playwright expects (a timeout is not that)
    // keeps the run green; one that passed is fixed and the run turns red.
    const known = t.fail !== undefined && t.status === 'failed';
    const fixed = t.fail !== undefined && t.status === 'passed';
    // A green test that ran no expect is silent green, never a pass.
    const empty = !fixed && t.status === 'passed' && t.expects === 0;
    const status = fixed || empty ? 'failed' : statusOf(t.status);
    const error = fixed ? `${KNOWN_FIXED} (${t.fail})` : empty ? NO_EXPECT : t.error ? plain(t.error) : undefined;
    if (known && !KNOWN_REASON.test(t.fail ?? '')) {
      findings.push({ kind: 'step', page: '', step: t.title, detail: `test.fail ohne Ticket: „${t.fail}“, erwartet „bekannter Fehler, <Ticket>: <was>“.` });
    }
    const outcome: TestOutcome = { title: t.title, status, ...(error ? { error } : {}), ...(known ? { known: t.fail } : {}) };
    r.tests.push(outcome);
    if (!known && RANK[status] > RANK[r.status]) r.status = status;
    const onlyFindings = !!error?.includes(FINDINGS_ERROR) && findings.length > 0;
    if (!known && status === 'failed' && !onlyFindings && !findings.some((f) => f.kind === 'step')) {
      findings.push({ kind: 'step', page: '', step: t.title, detail: error ?? t.status });
    }
    addUnique(r.findings, findings);
    addUnique(r.hints, t.data?.hints);
    addUnique(r.allowed, t.data?.allowed);
    for (const shot of t.data?.screenshots ?? []) if (!r.screenshots.includes(shot)) r.screenshots.push(shot);
    if (!r.csp?.length && t.data?.csp?.length) r.csp = t.data.csp;
    if (t.data?.animation_ms) r.animation_ms = (r.animation_ms ?? 0) + t.data.animation_ms;
    if (!r.trace && t.trace && (status === 'failed' || status === 'interrupted')) r.trace = t.trace;
  }
  return [...runs.values()].sort((a, b) => a.flow.localeCompare(b.flow) || a.project.localeCompare(b.project));
}

type Result = 'ok' | 'findings' | 'setup_failed';

/** Exit code of scripts/browsercheck for a result. */
export const EXIT: Record<Result, number> = { ok: 0, findings: 1, setup_failed: 2 };

/** At most this many lines in report.md (docs/browserpruefung.md). */
export const MAX_LINES = 40;

const KIND_TEXT: Record<string, string> = {
  csp: 'CSP',
  console: 'Konsole',
  pageerror: 'Skriptfehler',
  http: 'HTTP',
  axe: 'axe',
  overflow: 'Waagrechtes Scrollen',
  step: 'Schritt',
  target: 'Ziel < 48 px',
  idle: 'networkidle',
};

/** Limit of the whole Playwright run (playwright.config.ts globalTimeout). */
export const GLOBAL_TIMEOUT_S = 1200;

/** One pass of a check with two (the treasury and its pass "Vorjahr"). */
export interface Part {
  name: string;
  result: Result;
  duration_s: number;
  error?: string;
  /** Its own report, relative to the output directory; empty without one. */
  report: string;
}

export interface Report {
  result: Result;
  duration_s: number;
  module: string;
  error?: string;
  /**
   * Content-Security-Policy headers of the module page (that of the module
   * or the default, then the ceiling of the core), or of the core with --core.
   */
  csp: { module?: string[] };
  selftest?: { ok: boolean; expected: string[]; found: string[]; failed_test_detected: boolean; tests: TestOutcome[]; findings: Finding[] };
  runs: Run[];
  /** Mode vorjahr: the set-up its flows depend on. */
  setup?: Run;
  /** The report of both passes: each of them. */
  parts?: Part[];
  /** Known bugs (test.fail) that failed as expected; they keep exit 0. */
  known?: KnownBug[];
}

/** test.fail(…, KNOWN_REASON): "bekannter Fehler, <ticket>: <what>". */
export const KNOWN_REASON = /^bekannter Fehler, ([^:]+): (.+)$/;

/** One known bug: a test with test.fail that failed as expected, in the projects named. */
export interface KnownBug {
  flow: string;
  title: string;
  ticket: string;
  what: string;
  projects: string[];
  /** The error of the test, shortened: that it failed where the bug is. */
  error?: string;
}

/** The known bugs of runs, one per test, with the projects it failed in (pure, for the tests). */
export function knownBugs(runs: Run[]): KnownBug[] {
  const bugs = new Map<string, KnownBug>();
  for (const r of runs) {
    for (const x of r.tests) {
      if (x.known === undefined) continue;
      const key = `${r.flow}\n${x.title}`;
      const bug = bugs.get(key);
      if (bug) {
        if (!bug.projects.includes(r.project)) bug.projects.push(r.project);
        continue;
      }
      const m = KNOWN_REASON.exec(x.known);
      bugs.set(key, {
        flow: r.flow,
        title: x.title,
        ticket: m?.[1] ?? '',
        what: m?.[2] ?? x.known,
        projects: [r.project],
        ...(x.error ? { error: plain(x.error, 160) } : {}),
      });
    }
  }
  return [...bugs.values()];
}

/** The test file of the set-up of the core pages (project core-setup). */
export const CORE_SETUP = 'core/setup';

/** The flows of the second pass of the treasury (mode vorjahr), below flows/. */
export const VORJAHR = 'finanzen-vorjahr';
/** Its set-up (flows/finanzen-vorjahr/setup.ts) and the project of the set-up. */
export const VORJAHR_SETUP = `${VORJAHR}/setup`;
export const VORJAHR_PROJECT = `${VORJAHR}-setup`;

/** What went wrong outside the runs of the flows. */
export interface Outside {
  /** Errors outside of tests (Reporter.onError), shortened. */
  errors?: string[];
  /** Tests Playwright announced (onBegin) that never ended. */
  notRun?: number;
}

const ABORTED = 'Prüfung abgebrochen, nicht alle Abläufe liefen.';

function tests(n: number): string {
  return n === 1 ? '1 Test' : `${n} Tests`;
}

/**
 * Decides the result from the runs (pure, for the tests of the runner).
 * status is the status of the whole Playwright run. With --core (mode
 * core) there is no self-test (its page belongs to the test core), but the
 * set-up of the core, which every flow depends on.
 */
export function summarize(
  runs: Run[],
  selftest: Run | undefined,
  mode: Mode,
  duration: number,
  status: FullResult['status'] = 'passed',
  setup?: Run,
  outside: Outside = {},
): Report {
  const report: Report = { result: 'ok', duration_s: duration, module: env.module, csp: {}, runs };
  const fail = (error: string): Report => {
    report.result = 'setup_failed';
    report.error = error;
    return report;
  };
  if (status === 'timedout') {
    return fail(`Die Prüfung hat ihr Zeitlimit von ${GLOBAL_TIMEOUT_S} s überschritten und wurde abgebrochen. Nicht alle Abläufe liefen.`);
  }
  if (status === 'interrupted') return fail(`Playwright wurde unterbrochen. ${ABORTED}`);
  if (mode === 'core' && (!setup || setup.status !== 'passed')) {
    const why = setup?.findings.map((f) => f.detail).join(' ') || 'lief nicht';
    return fail(`Die Einrichtung des Kerns (flows/core/setup.ts) ist gescheitert: ${plain(why, 240)}`);
  }
  const errors = outside.errors ?? [];
  if (errors.length > 0) return fail(`Fehler außerhalb der Tests: ${plain(errors.join(' · '), 240)} ${ABORTED}`);
  const vorjahr = mode === 'vorjahr';
  if (vorjahr && setup) report.setup = setup;
  const beside = [...(selftest ? [selftest] : []), ...(vorjahr && setup ? [setup] : [])];
  const interrupted = [...runs, ...beside].flatMap((r) => r.tests).filter((t) => t.status === 'interrupted');
  if (interrupted.length > 0) return fail(`${tests(interrupted.length)} abgebrochen. ${ABORTED}`);
  // A set-up that failed is a finding of the module (it builds the years
  // through the surface); the flows after it did not run.
  if (vorjahr && !setup) return fail(`Der Aufbau des Vorjahrs (flows/${VORJAHR_SETUP}.ts) lief nicht.`);
  if (vorjahr && setup && (setup.status !== 'passed' || setup.findings.length > 0)) {
    const why = setup.findings.map((f) => f.detail).join(' ') || setup.status;
    report.result = 'findings';
    report.error = `Der Aufbau des Vorjahrs (flows/${VORJAHR_SETUP}.ts) ist gescheitert, die Abläufe danach liefen nicht: ${plain(why, 240)}`;
    report.csp.module = [setup, ...runs].map((r) => r.csp).find((c) => !!c?.length);
    return report;
  }
  if ((outside.notRun ?? 0) > 0) return fail(`${tests(outside.notRun ?? 0)} gemeldet, aber nie beendet. ${ABORTED}`);
  if (mode === 'core' || vorjahr) return flowsResult(report, runs);
  if (!selftest) return fail('Der Selbsttest lief nicht.');
  // The step finding of the test that fails on purpose is not one of the kinds.
  const kinds = selftest.findings.filter((f) => f.kind !== 'step');
  const found = [...new Set(kinds.map((f) => f.kind))].sort();
  const expected = [...SELFTEST_KINDS].sort();
  const kindsOK = found.join() === expected.join() && kinds.every((f) => !!f.screenshot);
  const others = selftest.tests.filter((t) => t.title !== SELFTEST_FAILING);
  const othersOK = others.length > 0 && others.every((t) => t.status === 'passed');
  const detected =
    selftest.status === 'failed' && selftest.tests.filter((t) => t.title === SELFTEST_FAILING && t.status === 'failed' && !t.known).length === 1;
  const ok = kindsOK && othersOK && detected;
  report.selftest = { ok, expected, found, failed_test_detected: detected, tests: selftest.tests, findings: selftest.findings };
  if (!kindsOK) {
    return fail(`Selbsttest: erwartet ${expected.join(', ')}, gefunden ${found.join(', ') || 'nichts'}. Die Prüfung selbst ist kaputt.`);
  }
  if (!othersOK) {
    const red = others.filter((t) => t.status !== 'passed').map((t) => `„${t.title}“`);
    return fail(`Selbsttest: ${red.join(', ') || 'kein Test'} nicht bestanden. Die Prüfung selbst ist kaputt.`);
  }
  if (!detected) return fail('Selbsttest: gescheiterter Test nicht erkannt. Die Prüfung selbst ist kaputt.');
  if (mode === 'selftest') {
    report.result = 'findings';
    return report;
  }
  return flowsResult(report, runs);
}

/** The result of the flows that ran. */
function flowsResult(report: Report, runs: Run[]): Report {
  if (runs.length === 0) {
    report.result = 'setup_failed';
    report.error = env.flow ? `Kein Ablauf „${env.flow}“ für ${env.module}.` : `Keine Abläufe für ${env.module}.`;
    return report;
  }
  report.csp.module = runs.map((r) => r.csp).find((c) => !!c?.length);
  const known = knownBugs(runs);
  if (known.length > 0) report.known = known;
  // A skipped test is a test that checked nothing: no flow skips on purpose.
  if (runs.some((r) => r.status !== 'passed' || r.findings.length > 0)) report.result = 'findings';
  return report;
}

/** In which projects a finding came up: "alle 4 Projekte" or their names. */
export function where(projects: Set<string>, all: Set<string>): string {
  if (all.size > 1 && projects.size === all.size) return `alle ${all.size} Projekte`;
  return [...projects].sort().join(', ');
}

function line(f: Finding, who: string, runs: number, projects: string): string {
  const more = runs > 1 ? ` (in ${runs} Läufen: ${projects})` : '';
  const at = [who + more, f.page || undefined, f.step].filter(Boolean).join(' · ');
  const shot = f.screenshot ? ` → ${f.screenshot}` : '';
  return `- **${KIND_TEXT[f.kind] ?? f.kind}** ${at}: ${plain(f.detail, 160).replace(/\s+/g, ' ')}${shot}`;
}

/** The same finding in other runs: IDs of records differ from run to run. */
export function sameKey(f: Finding): string {
  return `${f.kind}|${f.detail.replace(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/g, ':id')}`;
}

/** How many different findings (record IDs aside) are in list. */
function unique(list: Finding[]): number {
  return new Set(list.map(sameKey)).size;
}

/** One flow of the table in report.md. */
export interface FlowRow {
  flow: string;
  line: string;
  /** Green in every project that ran any flow. */
  green: boolean;
}

/** Flow × project table of report.md (pure, for the tests). */
export interface FlowTable {
  /** Header and separator line. */
  head: string[];
  /** One row per flow, sorted by flow. */
  rows: FlowRow[];
  sum: string;
}

/**
 * Builds the table: one row per flow, one column per project (both sorted),
 * cells "grün", "rot (n)" (n findings), "abgebrochen", "übersprungen" or "–"
 * when the flow did not run in that project.
 */
export function flowTable(runs: Run[]): FlowTable {
  const flows = runs.filter((x) => x.flow !== 'selftest');
  const projects = [...new Set(flows.map((x) => x.project))].sort((a, b) => a.localeCompare(b));
  const names = [...new Set(flows.map((x) => x.flow))].sort((a, b) => a.localeCompare(b));
  const byKey = new Map(flows.map((x) => [`${x.flow}\n${x.project}`, x]));
  const isGreen = (x: Run) => x.status === 'passed' && x.findings.length === 0;
  const greenIn = new Map(projects.map((p) => [p, 0]));
  const ranIn = new Map(projects.map((p) => [p, 0]));
  const rows = names.map((flow): FlowRow => {
    let green = true;
    const cells = projects.map((p) => {
      const x = byKey.get(`${flow}\n${p}`);
      if (!x) {
        green = false;
        return '–';
      }
      ranIn.set(p, (ranIn.get(p) ?? 0) + 1);
      if (isGreen(x)) {
        greenIn.set(p, (greenIn.get(p) ?? 0) + 1);
        return 'grün';
      }
      green = false;
      if (x.status === 'failed' || x.findings.length > 0) return `rot (${x.findings.length})`;
      return x.status === 'interrupted' ? 'abgebrochen' : 'übersprungen';
    });
    return { flow, line: `| ${flow} | ${cells.join(' | ')} |`, green };
  });
  const g = projects.reduce((n, p) => n + (greenIn.get(p) ?? 0), 0);
  const t = projects.reduce((n, p) => n + (ranIn.get(p) ?? 0), 0);
  const perProject = projects.map((p) => `${greenIn.get(p)}/${ranIn.get(p)}`);
  return {
    head: [`| Ablauf | ${projects.join(' | ')} |`, `| ${['---', ...projects.map(() => '---')].join(' | ')} |`],
    rows,
    sum: `| **Summe** ${g}/${t} grün | ${perProject.join(' | ')} |`,
  };
}

/** At most this many idle hints by flow, project and step in report.md. */
const MAX_IDLE_LINES = 3;

/** Findings keep at least this many lines (with "… und N weitere") next to the table. */
const MIN_FINDING_LINES = 5;

/**
 * "Tests: 3 bestanden, bekannte Fehler: 1, 1 gescheitert": tests by status,
 * zeros left out but "bestanden"; a known bug that failed as expected is
 * not "gescheitert".
 */
export function testLine(all: TestOutcome[]): string {
  const n = (s: Status) => all.filter((t) => t.status === s && t.known === undefined).length;
  const parts = [`${n('passed')} bestanden`];
  const known = all.filter((t) => t.known !== undefined).length;
  if (known > 0) parts.push(`bekannte Fehler: ${known}`);
  for (const [s, word] of [
    ['failed', 'gescheitert'],
    ['interrupted', 'abgebrochen'],
    ['skipped', 'übersprungen'],
  ] as const) {
    if (n(s) > 0) parts.push(`${n(s)} ${word}`);
  }
  return `Tests: ${parts.join(', ')}`;
}

const RESULT_TEXT: Record<Result, string> = {
  ok: 'grün (Exit 0)',
  findings: 'Befunde (Exit 1)',
  setup_failed: 'Aufbau gescheitert (Exit 2)',
};

/** "Abläufe grün (Exit 0, 120 s) · Vorjahr Befunde (Exit 1, 90 s, vorjahr/report.md)". */
export function partsLine(parts: readonly Part[]): string {
  const one = (p: Part) => `${p.name} ${RESULT_TEXT[p.result].replace(')', `, ${p.duration_s} s${p.report ? `, ${p.report}` : ''})`)}`;
  return `Durchgänge: ${parts.map(one).join(' · ')}`;
}

/** report.md: German, findings first, at most MAX_LINES lines; folder is the output directory as the caller named it. */
export function markdown(r: Report, folder = env.outHost): string {
  const top = [`# Browserprüfung ${r.module}: ${RESULT_TEXT[r.result]}`, ''];
  if (r.error) top.push(`**${r.error}**`, '');

  const tail: string[] = [''];
  const flows = r.runs.filter((x) => x.flow !== 'selftest');
  const setup = r.setup ? [r.setup] : [];
  // With --selftest alone the line counts the tests of the self-test.
  tail.push(testLine(flows.length === 0 && setup.length === 0 && r.selftest ? r.selftest.tests : [...setup, ...flows].flatMap((x) => x.tests)));
  if (r.parts && r.parts.length > 0) tail.push(partsLine(r.parts));
  if (r.setup) {
    const green = r.setup.status === 'passed' && r.setup.findings.length === 0;
    tail.push(`Aufbau Vorjahr (${r.setup.flow}, Projekt ${r.setup.project}): ${green ? 'grün' : `rot (${r.setup.findings.length})`}.`);
  }
  if (r.selftest) {
    const missed = r.selftest.failed_test_detected ? '' : '; gescheiterter Test nicht erkannt';
    tail.push(
      r.selftest.ok
        ? `Selbsttest: erkannt ${r.selftest.found.join(', ')} und der absichtlich gescheiterte Test.`
        : `Selbsttest: kaputt, erwartet ${r.selftest.expected.join(', ')}, gefunden ${r.selftest.found.join(', ') || 'nichts'}${missed}.`,
    );
  }
  if (r.module === 'core') tail.push('Selbsttest: läuft nur ohne --core (seine Prüfseite gehört zum Testkern).');
  tail.push(...knownLines(r.known ?? [], new Set(flows.map((x) => x.project))));
  if (r.csp.module?.length) tail.push(`CSP ${r.module === 'core' ? 'des Kerns' : 'des Moduls'}: ${r.csp.module.map((c) => `\`${c}\``).join(' + ')}`);
  const known = unique(flows.flatMap((x) => x.allowed));
  if (known > 0) {
    const what = known === 1 ? '1 bekannter Befund' : `${known} bekannte Befunde`;
    tail.push(`Ausgenommen: ${what} nach web/e2e/allow.ts (Folgejobs, docs/browserpruefung.md „Bekannte Befunde“).`);
  }
  const hints = flows.flatMap((x) => x.hints);
  const count = (p: (f: Finding) => boolean) => unique(hints.filter(p));
  // Every check that waited in vain cost the full time: counted per run, not as one.
  const idle = flows.flatMap((x) => x.hints.filter((f) => f.kind === 'idle').map((f) => `${x.flow} · ${x.project} · ${f.step}`));
  const kinds = [
    ['axe moderate/minor', count((f) => f.kind === 'axe' && undecided(f) === undefined)],
    ['axe ungeprüft', count((f) => undecided(f) !== undefined)],
    ['networkidle', idle.length],
  ].filter(([, n]) => (n as number) > 0);
  if (kinds.length > 0) {
    tail.push(`Hinweise, kein Fehler: ${kinds.map(([k, n]) => `${k} ${n}`).join(', ')}; siehe hints in report.json.`);
  }
  const reasons = new Map<string, Finding[]>();
  for (const f of hints) {
    const r = undecided(f);
    if (r) reasons.set(r, [...(reasons.get(r) ?? []), f]);
  }
  if (reasons.size > 0) {
    const byReason = [...reasons].map(([r, list]) => [r, unique(list)] as const).sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
    tail.push(`axe ungeprüft je Grund: ${byReason.map(([r, n]) => `${r} ${n}`).join(', ')} (docs/browserpruefung.md „axe ungeprüft“).`);
  }
  const waited = flows.reduce((n, x) => n + (x.animation_ms ?? 0), 0);
  if (waited > 0) tail.push(`Warten auf Animationen vor axe: ${Math.round(waited / 100) / 10} s in allen Läufen.`);
  if (idle.length > 0) {
    const more = idle.length > MAX_IDLE_LINES ? `, … und ${idle.length - MAX_IDLE_LINES} weitere` : '';
    tail.push(`networkidle nicht erreicht: ${idle.slice(0, MAX_IDLE_LINES).map((s) => plain(s, 120)).join('; ')}${more}.`);
  }
  const traces = [...new Set(flows.filter((x) => x.trace).map((x) => x.trace?.replace(/traces\/.*$/, 'traces/…/trace.zip')))];
  if (traces.length > 0) tail.push(`Traces der roten Läufe: ${traces.join(', ')}, ansehen unter https://trace.playwright.dev.`);
  if (folder) tail.push(`Ordner: ${folder} (Pfade oben relativ dazu)`);
  tail.push(`Dauer: ${r.duration_s} s`);

  // The same finding in several runs is one line, with the first of them.
  const groups = new Map<string, { f: Finding; who: string; runs: number; projects: Set<string> }>();
  const source =
    r.result === 'findings' && flows.length === 0 && r.selftest
      ? [{ who: 'selftest', project: 'selftest', list: r.selftest.findings }]
      : [];
  for (const x of [...setup, ...flows]) source.push({ who: `${x.flow} · ${x.project}`, project: x.project, list: x.findings });
  const projects = new Set(flows.map((x) => x.project));
  for (const { who, project, list } of source) {
    for (const f of list) {
      const g = groups.get(sameKey(f));
      if (g) {
        g.runs++;
        g.projects.add(project);
      } else groups.set(sameKey(f), { f, who, runs: 1, projects: new Set([project]) });
    }
  }
  const all = [...groups.values()].map((g) => line(g.f, g.who, g.runs, where(g.projects, projects)));
  const findings = (room: number): string[] => {
    if (all.length === 0) return [];
    const shown = all.length > room ? all.slice(0, room - 1) : all;
    const more = shown.length < all.length ? [`- … und ${all.length - shown.length} weitere, siehe report.json`] : [];
    return ['## Befunde', ...shown, ...more];
  };

  // If the whole table does not fit next to the findings, the flows green in
  // every project shrink to one line below it, so every flow that ran is
  // still named. Only if even the other rows do not fit, the last of them
  // give way to a line with their number (all of them are in report.json).
  const table: string[] = [];
  if (flows.length > 0) {
    const t = flowTable(flows);
    const full = ['', ...t.head, ...t.rows.map((x) => x.line), t.sum];
    const green = t.rows.filter((x) => x.green).map((x) => x.flow);
    const other = t.rows.filter((x) => !x.green).map((x) => x.line);
    const compact = (rows: string[]): string[] => {
      const c = ['', ...t.head, ...rows, t.sum];
      const more = other.length - rows.length;
      if (more > 0) c.push('', `… und ${more} weitere nicht grüne Abläufe, siehe report.json`);
      if (green.length > 0) c.push('', `Grün in allen Projekten (${green.length}): ${green.join(', ')}`);
      return c;
    };
    const size = (lines: string[]) => join(top, findings(MIN_FINDING_LINES), lines, tail).length;
    if (size(full) <= MAX_LINES) table.push(...full);
    else {
      const over = size(compact(other)) - MAX_LINES;
      table.push(...compact(over > 0 ? other.slice(0, Math.max(0, other.length - over - 2)) : other));
    }
  }
  // Lines left for the findings: measure the report with only their heading
  // in place, so join() collapses blank lines exactly as in the final report.
  // Any off-by-one is caught by the slice below.
  const headingOnly = ['## Befunde'];
  const room = Math.max(MAX_LINES - join(top, headingOnly, table, tail).length, MIN_FINDING_LINES);
  return join(top, findings(room), table, tail).slice(0, MAX_LINES).join('\n') + '\n';
}

/** At most this many known bugs by name in report.md; all of them are in report.json. */
const MAX_KNOWN_LINES = 6;

/** The section of the known bugs in report.md: green, but never silent. */
function knownLines(known: KnownBug[], projects: Set<string>): string[] {
  if (known.length === 0) return [];
  const lines = known.map((k) => `- ${k.flow} „${k.title}“ (${where(new Set(k.projects), projects)}): ${k.ticket}, ${k.what}`);
  const shown = lines.length > MAX_KNOWN_LINES ? [...lines.slice(0, MAX_KNOWN_LINES - 1), `- … und ${lines.length - MAX_KNOWN_LINES + 1} weitere, siehe known in report.json`] : lines;
  return ['', `## Bekannte Fehler (${known.length}, test.fail, Exit bleibt 0; behoben → test.fail entfernen)`, ...shown, ''];
}

/** The worse of two results (by exit code). */
function worse(a: Result, b: Result): Result {
  return EXIT[a] >= EXIT[b] ? a : b;
}

/**
 * The report of both passes of the treasury (pure, for the tests): the
 * runs of the first pass (undefined when only the second ran) and of the
 * second, whose files lie in dir below the output directory of the first
 * (paths of screenshots and traces are moved there). The result is the
 * worse of both; parts names each with its own.
 */
export function combine(first: Report | undefined, second: Report, dir: string, duration: number): Report {
  const at = (p: string) => path.posix.join(dir, p);
  const moveFinding = (f: Finding): Finding => (f.screenshot ? { ...f, screenshot: at(f.screenshot) } : f);
  const move = (r: Run): Run => ({
    ...r,
    findings: r.findings.map(moveFinding),
    hints: r.hints.map(moveFinding),
    allowed: r.allowed.map(moveFinding),
    screenshots: r.screenshots.map(at),
    ...(r.trace ? { trace: at(r.trace) } : {}),
  });
  const part = (name: string, r: Report, report: string): Part => ({
    name,
    result: r.result,
    duration_s: r.duration_s,
    ...(r.error ? { error: r.error } : {}),
    report,
  });
  const errors = [first?.error && `Abläufe: ${first.error}`, second.error && `Vorjahr: ${second.error}`].filter(Boolean);
  const runs = [...(first?.runs ?? []), ...second.runs.map(move)];
  const known = knownBugs(runs);
  return {
    result: first ? worse(first.result, second.result) : second.result,
    duration_s: duration,
    module: second.module,
    ...(errors.length > 0 ? { error: errors.join(' ') } : {}),
    csp: first?.csp.module?.length ? first.csp : second.csp,
    ...(first?.selftest ? { selftest: first.selftest } : {}),
    runs,
    ...(second.setup ? { setup: move(second.setup) } : {}),
    ...(known.length > 0 ? { known } : {}),
    parts: [...(first ? [part('Abläufe', first, '')] : []), part('Vorjahr', second, at('report.md'))],
  };
}

/** The report of the first pass at file, or one that says it could not be read. */
export function readFirst(file: string): Report {
  try {
    return JSON.parse(readFileSync(file, 'utf8')) as Report;
  } catch {
    return { result: 'setup_failed', duration_s: 0, module: env.module, error: 'Der Bericht des ersten Durchgangs ließ sich nicht lesen.', csp: {}, runs: [] };
  }
}

/** The parts of report.md in order, without two blank lines in a row. */
function join(...parts: string[][]): string[] {
  return parts.flat().filter((l, i, a) => l !== '' || a[i - 1] !== '');
}

/** The key of a test in a project; the last attempt of a test counts. */
function testKey(test: TestCase): string {
  return `${test.parent.project()?.name ?? ''}\n${test.id}`;
}

/** Writes report.json and report.md to the output directory. */
export default class VosReporter implements Reporter {
  /** Index of each announced test, in the order of the test files. */
  private announced = new Map<string, number>();
  private tests = new Map<string, TestRun>();
  private errors: string[] = [];

  onBegin(_config: FullConfig, suite: Suite): void {
    suite.allTests().forEach((t, i) => this.announced.set(testKey(t), i));
    // The tests read their screenshot folder from here (src/check.ts): only
    // the reporter sees all tests of a file, in the order of the file.
    const files = suite.suites.flatMap((project) => project.suites.map((file) => file.allTests()));
    mkdirSync(env.out, { recursive: true });
    writeFileSync(path.join(env.out, SHOT_FOLDERS), JSON.stringify(folderMap(files)));
  }

  onError(error: TestError): void {
    this.errors.push(clean(error.message ?? error.value ?? 'unbekannter Fehler', runSecrets(), 240));
  }

  onTestEnd(test: TestCase, result: TestResult): void {
    const att = result.attachments.find((a) => a.name === FINDINGS);
    const trace = result.attachments.find((a) => a.name === 'trace' && a.path);
    // Black out before anything cuts a text: a cut secret is no longer found.
    const secrets = runSecrets();
    const message = result.error?.message ?? result.error?.value;
    this.tests.set(testKey(test), {
      flow: flowOf(test.location.file),
      project: viewOf(test.parent.project()?.name ?? ''),
      title: test.title,
      status: result.status,
      data: att?.body ? (JSON.parse(redact(att.body.toString('utf8'), secrets)) as RunData) : undefined,
      error: message === undefined ? undefined : clean(message, secrets),
      trace: trace?.path,
      expects: countExpects(result.steps),
      ...(test.expectedStatus === 'failed' ? { fail: redact(result.annotations.find((a) => a.type === 'fail')?.description ?? '', secrets) } : {}),
    });
  }

  onEnd(result: FullResult): void {
    const duration = Math.max(0, Math.round(Date.now() / 1000 - env.partStarted));
    const at = (k: string) => this.announced.get(k) ?? Number.MAX_SAFE_INTEGER;
    const ended = [...this.tests.keys()].sort((a, b) => at(a) - at(b));
    const notRun = [...this.announced.keys()].filter((k) => !this.tests.has(k)).length;
    const merged = mergeRuns(ended.map((k) => this.tests.get(k) as TestRun));
    mkdirSync(env.out, { recursive: true });
    for (const run of merged) {
      if (!run.trace) continue;
      const rel = path.posix.join('traces', run.flow, run.project, 'trace.zip');
      mkdirSync(path.join(env.out, path.dirname(rel)), { recursive: true });
      copyFileSync(run.trace, path.join(env.out, rel));
      run.trace = rel;
    }
    const selftest = merged.find((r) => r.flow === 'selftest');
    const setup = merged.find((r) => r.flow === CORE_SETUP || r.flow === VORJAHR_SETUP);
    const runs = merged.filter((r) => r !== selftest && r !== setup);
    const report = summarize(runs, selftest, env.mode, duration, result.status, setup, { errors: this.errors, notRun });
    const firstTrace = runs.find((r) => r.trace)?.trace;
    if (firstTrace) copyFileSync(path.join(env.out, firstTrace), path.join(env.out, 'trace.zip'));
    const secrets = runSecrets();
    writeFileSync(path.join(env.out, 'report.json'), redact(JSON.stringify(report, null, 2) + '\n', secrets));
    writeFileSync(path.join(env.out, 'report.md'), redact(markdown(report), secrets));
    writeFileSync(path.join(env.out, 'exit-code'), `${EXIT[report.result]}\n`);
    if (env.mode !== 'vorjahr' || !env.top) return;
    // The report of both passes, where the caller looks first.
    const total = Math.max(0, Math.round(Date.now() / 1000 - env.started));
    const both = combine(env.first ? readFirst(env.first) : undefined, report, path.posix.relative(env.top, env.out), total);
    writeFileSync(path.join(env.top, 'report.json'), redact(JSON.stringify(both, null, 2) + '\n', secrets));
    writeFileSync(path.join(env.top, 'report.md'), redact(markdown(both, env.topHost), secrets));
    writeFileSync(path.join(env.top, 'exit-code'), `${EXIT[both.result]}\n`);
  }

  printsToStdio(): boolean {
    return false;
  }
}
