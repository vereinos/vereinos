import { copyFileSync, mkdirSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import type { FullResult, Reporter, TestCase, TestResult } from '@playwright/test/reporter';
import { flowOf } from './flow.ts';
import { env } from './env.ts';
import { FINDINGS, SELFTEST_KINDS, plain, type Finding, type RunData } from './findings.ts';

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
  csp: { module?: string };
  selftest?: { ok: boolean; expected: string[]; found: string[]; findings: Finding[] };
  runs: Run[];
}

/**
 * Decides the result from the runs (pure, for the tests of the runner).
 * status is the status of the whole Playwright run.
 */
export function summarize(
  runs: Run[],
  selftest: Run | undefined,
  mode: 'selftest' | 'flows',
  duration: number,
  status: FullResult['status'] = 'passed',
): Report {
  const report: Report = { result: 'ok', duration_s: duration, module: env.module, csp: {}, runs };
  if (status === 'timedout') {
    report.result = 'setup_failed';
    report.error = `Die Prüfung hat ihr Zeitlimit von ${GLOBAL_TIMEOUT_S} s überschritten und wurde abgebrochen. Nicht alle Abläufe liefen.`;
    return report;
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
  if (flows.length > 0) {
    tail.push('| Ablauf | Projekt | Status | Befunde |', '| --- | --- | --- | --- |');
    for (const x of flows.slice(0, 12)) {
      tail.push(`| ${x.flow} | ${x.project} | ${x.status === 'passed' ? 'grün' : 'rot'} | ${x.findings.length} |`);
    }
    tail.push('');
  }
  if (r.selftest) {
    tail.push(
      r.selftest.ok
        ? `Selbsttest: erkannt ${r.selftest.found.join(', ')}.`
        : `Selbsttest: kaputt, erwartet ${r.selftest.expected.join(', ')}, gefunden ${r.selftest.found.join(', ') || 'nichts'}.`,
    );
  }
  if (r.csp.module) tail.push(`CSP des Moduls: \`${r.csp.module}\``);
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
  const body: string[] = [];
  if (all.length > 0) {
    body.push('## Befunde');
    const room = MAX_LINES - top.length - tail.length - 2;
    const shown = all.length > room ? all.slice(0, room - 1) : all;
    body.push(...shown);
    if (shown.length < all.length) body.push(`- … und ${all.length - shown.length} weitere, siehe report.json`);
  }
  const lines = [...top, ...body, ...tail].filter((l, i, a) => l !== '' || a[i - 1] !== '');
  return lines.slice(0, MAX_LINES).join('\n') + '\n';
}

/** Writes report.json and report.md to the output directory. */
export default class VosReporter implements Reporter {
  private runs: Run[] = [];
  private selftest: Run | undefined;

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
    } else {
      this.runs = this.runs.filter((r) => !(r.flow === flow && r.project === project));
      this.runs.push(run);
    }
  }

  onEnd(result: FullResult): void {
    const duration = Math.max(0, Math.round(Date.now() / 1000 - env.started));
    this.runs.sort((a, b) => a.flow.localeCompare(b.flow) || a.project.localeCompare(b.project));
    const report = summarize(this.runs, this.selftest, env.mode as 'selftest' | 'flows', duration, result.status);
    const firstTrace = this.runs.find((r) => r.trace)?.trace;
    if (firstTrace) copyFileSync(path.join(env.out, firstTrace), path.join(env.out, 'trace.zip'));
    mkdirSync(env.out, { recursive: true });
    writeFileSync(path.join(env.out, 'report.json'), JSON.stringify(report, null, 2) + '\n');
    writeFileSync(path.join(env.out, 'report.md'), markdown(report));
    writeFileSync(path.join(env.out, 'exit-code'), `${EXIT[report.result]}\n`);
  }

  printsToStdio(): boolean {
    return false;
  }
}
