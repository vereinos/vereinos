import { copyFileSync, mkdirSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import type { FullResult, Reporter, TestCase, TestResult } from '@playwright/test/reporter';
import { CORE_DIR } from './core.ts';
import { flowOf } from './flow.ts';
import { env, type Mode } from './env.ts';
import { FINDINGS, SELFTEST_KINDS, plain, type Finding, type RunData } from './findings.ts';
import { passkeySecrets, redact } from './redact.ts';

/** One flow in one project. */
export interface Run {
  flow: string;
  project: string;
  status: 'passed' | 'failed';
  findings: Finding[];
  hints: Finding[];
  /** Known findings left out by web/e2e/allow.ts. */
  allowed: Finding[];
  screenshots: string[];
  trace?: string;
  csp?: string;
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
};

/** Limit of the whole Playwright run (playwright.config.ts globalTimeout). */
export const GLOBAL_TIMEOUT_S = 600;

export interface Report {
  result: Result;
  duration_s: number;
  module: string;
  error?: string;
  /** Content-Security-Policy of the module, or of the core with --core. */
  csp: { module?: string };
  selftest?: { ok: boolean; expected: string[]; found: string[]; findings: Finding[] };
  runs: Run[];
}

/** The test file of the set-up of the core pages (project core-setup). */
export const CORE_SETUP = 'core/setup';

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
): Report {
  const report: Report = { result: 'ok', duration_s: duration, module: env.module, csp: {}, runs };
  if (status === 'timedout') {
    report.result = 'setup_failed';
    report.error = `Die Prüfung hat ihr Zeitlimit von ${GLOBAL_TIMEOUT_S} s überschritten und wurde abgebrochen. Nicht alle Abläufe liefen.`;
    return report;
  }
  if (mode === 'core') {
    if (!setup || setup.status !== 'passed') {
      const why = setup?.findings.map((f) => f.detail).join(' ') || 'lief nicht';
      report.result = 'setup_failed';
      report.error = `Die Einrichtung des Kerns (flows/core/setup.ts) ist gescheitert: ${plain(why, 240)}`;
      return report;
    }
    return flowsResult(report, runs);
  }
  if (!selftest) {
    report.result = 'setup_failed';
    report.error = 'Der Selbsttest lief nicht.';
    return report;
  }
  const found = [...new Set(selftest.findings.map((f) => f.kind))].sort();
  const expected = [...SELFTEST_KINDS].sort();
  const ok =
    found.join() === expected.join() && selftest.findings.every((f) => !!f.screenshot) && selftest.status === 'passed';
  report.selftest = { ok, expected, found, findings: selftest.findings };
  if (!ok) {
    report.result = 'setup_failed';
    report.error = `Selbsttest: erwartet ${expected.join(', ')}, gefunden ${found.join(', ') || 'nichts'}. Die Prüfung selbst ist kaputt.`;
    return report;
  }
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
  report.csp.module = runs.map((r) => r.csp).find(Boolean);
  if (runs.some((r) => r.status === 'failed' || r.findings.length > 0)) report.result = 'findings';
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
 * cells "grün", "rot (n)" or "–" when the flow did not run in that project.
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
      return `rot (${x.findings.length})`;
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

/** Findings keep at least this many lines (with "… und N weitere") next to the table. */
const MIN_FINDING_LINES = 5;

/** report.md: German, findings first, at most MAX_LINES lines. */
export function markdown(r: Report): string {
  const head: Record<Result, string> = {
    ok: 'grün (Exit 0)',
    findings: 'Befunde (Exit 1)',
    setup_failed: 'Aufbau gescheitert (Exit 2)',
  };
  const top = [`# Browserprüfung ${r.module}: ${head[r.result]}`, ''];
  if (r.error) top.push(`**${r.error}**`, '');

  const tail: string[] = [''];
  const flows = r.runs.filter((x) => x.flow !== 'selftest');
  if (r.selftest) {
    tail.push(
      r.selftest.ok
        ? `Selbsttest: erkannt ${r.selftest.found.join(', ')}.`
        : `Selbsttest: kaputt, erwartet ${r.selftest.expected.join(', ')}, gefunden ${r.selftest.found.join(', ') || 'nichts'}.`,
    );
  }
  if (r.module === 'core') tail.push('Selbsttest: läuft nur ohne --core (seine Prüfseite gehört zum Testkern).');
  if (r.csp.module) tail.push(`CSP ${r.module === 'core' ? 'des Kerns' : 'des Moduls'}: \`${r.csp.module}\``);
  const known = unique(flows.flatMap((x) => x.allowed));
  if (known > 0) {
    const what = known === 1 ? '1 bekannter Befund' : `${known} bekannte Befunde`;
    tail.push(`Ausgenommen: ${what} nach web/e2e/allow.ts (Folgejobs, docs/browserpruefung.md „Bekannte Befunde“).`);
  }
  const hints = flows.flatMap((x) => x.hints);
  const count = (p: (f: Finding) => boolean) => unique(hints.filter(p));
  const kinds = [
    ['axe moderate/minor', count((f) => f.kind === 'axe' && !f.detail.includes('(ungeprüft)'))],
    ['axe ungeprüft', count((f) => f.kind === 'axe' && f.detail.includes('(ungeprüft)'))],
    [`Ziele < 48 px (mobil)`, count((f) => f.kind === 'target')],
  ].filter(([, n]) => (n as number) > 0);
  if (kinds.length > 0) {
    tail.push(`Hinweise, kein Fehler: ${kinds.map(([k, n]) => `${k} ${n}`).join(', ')}; siehe hints in report.json.`);
  }
  const traces = flows.filter((x) => x.trace).length;
  if (traces > 0) tail.push(`Traces der roten Läufe: traces/…/trace.zip, ansehen unter https://trace.playwright.dev.`);
  if (env.outHost) tail.push(`Ordner: ${env.outHost} (Pfade oben relativ dazu)`);
  tail.push(`Dauer: ${r.duration_s} s`);

  // The same finding in several runs is one line, with the first of them.
  const groups = new Map<string, { f: Finding; who: string; runs: number; projects: Set<string> }>();
  const source =
    r.result === 'findings' && flows.length === 0 && r.selftest
      ? [{ who: 'selftest', project: 'selftest', list: r.selftest.findings }]
      : [];
  for (const x of flows) source.push({ who: `${x.flow} · ${x.project}`, project: x.project, list: x.findings });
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

  // Rows with a red or missing cell come before the green ones; if the whole
  // table does not fit next to the findings, the flows green in every project
  // shrink to one line below it, so every flow that ran is still named.
  const table: string[] = [];
  if (flows.length > 0) {
    const t = flowTable(flows);
    const full = ['', ...t.head, ...t.rows.map((x) => x.line), t.sum];
    const green = t.rows.filter((x) => x.green).map((x) => x.flow);
    const compact = ['', ...t.head, ...t.rows.filter((x) => !x.green).map((x) => x.line), t.sum];
    if (green.length > 0) compact.push('', `Grün in allen Projekten (${green.length}): ${green.join(', ')}`);
    const needed = join(top, findings(MIN_FINDING_LINES), full, tail).length;
    table.push(...(needed <= MAX_LINES ? full : compact));
  }
  // Lines left for the findings: measure the report with only their heading
  // in place, so join() collapses blank lines exactly as in the final report.
  // Any off-by-one is caught by the slice below.
  const headingOnly = ['## Befunde'];
  const room = Math.max(MAX_LINES - join(top, headingOnly, table, tail).length, MIN_FINDING_LINES);
  return join(top, findings(room), table, tail).slice(0, MAX_LINES).join('\n') + '\n';
}

/** The parts of report.md in order, without two blank lines in a row. */
function join(...parts: string[][]): string[] {
  return parts.flat().filter((l, i, a) => l !== '' || a[i - 1] !== '');
}

/**
 * The secrets of this run, blacked out of everything the reporter writes:
 * the one-time code of the core and the private keys of the passkeys the
 * set-up left in /tmp of the runner.
 */
export function runSecrets(): string[] {
  return [env.setupCode, ...passkeySecrets(CORE_DIR)].filter(Boolean);
}

/** Writes report.json and report.md to the output directory. */
export default class VosReporter implements Reporter {
  private runs: Run[] = [];
  private selftest: Run | undefined;
  private setup: Run | undefined;

  onTestEnd(test: TestCase, result: TestResult): void {
    const flow = flowOf(test.location.file);
    const project = test.parent.project()?.name ?? '';
    const att = result.attachments.find((a) => a.name === FINDINGS);
    let data: RunData | undefined;
    if (att?.body) data = JSON.parse(att.body.toString('utf8')) as RunData;
    const run: Run = {
      flow,
      project,
      status: result.status === 'passed' ? 'passed' : 'failed',
      findings: data?.findings ?? [],
      hints: data?.hints ?? [],
      allowed: data?.allowed ?? [],
      screenshots: data?.screenshots ?? [],
      csp: data?.csp,
    };
    if (!data && result.status !== 'passed') {
      run.findings.push({ kind: 'step', page: '', step: test.title, detail: plain(result.error?.message ?? result.status) });
    }
    const trace = result.attachments.find((a) => a.name === 'trace' && a.path);
    if (trace?.path && run.status === 'failed') {
      const rel = path.posix.join('traces', flow, project, 'trace.zip');
      mkdirSync(path.join(env.out, path.dirname(rel)), { recursive: true });
      copyFileSync(trace.path, path.join(env.out, rel));
      run.trace = rel;
    }
    // The last attempt counts (retries are off, but stay safe).
    if (data?.selftest || flow === 'selftest') {
      this.selftest = run;
    } else if (flow === CORE_SETUP) {
      this.setup = run;
    } else if (result.status === 'skipped' && env.mode === 'core' && this.setup?.status !== 'passed') {
      // A flow skipped after the set-up failed: the report names the set-up.
    } else {
      this.runs = this.runs.filter((r) => !(r.flow === flow && r.project === project));
      this.runs.push(run);
    }
  }

  onEnd(result: FullResult): void {
    const duration = Math.max(0, Math.round(Date.now() / 1000 - env.started));
    this.runs.sort((a, b) => a.flow.localeCompare(b.flow) || a.project.localeCompare(b.project));
    const report = summarize(this.runs, this.selftest, env.mode, duration, result.status, this.setup);
    const firstTrace = this.runs.find((r) => r.trace)?.trace;
    if (firstTrace) copyFileSync(path.join(env.out, firstTrace), path.join(env.out, 'trace.zip'));
    mkdirSync(env.out, { recursive: true });
    const secrets = runSecrets();
    writeFileSync(path.join(env.out, 'report.json'), redact(JSON.stringify(report, null, 2) + '\n', secrets));
    writeFileSync(path.join(env.out, 'report.md'), redact(markdown(report), secrets));
    writeFileSync(path.join(env.out, 'exit-code'), `${EXIT[report.result]}\n`);
  }

  printsToStdio(): boolean {
    return false;
  }
}
