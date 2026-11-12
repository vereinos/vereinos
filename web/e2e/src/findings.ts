/**
 * What the browser check reports (docs/browserpruefung.md). target (a
 * control smaller than 48 px) is only ever a hint, never a finding.
 */
export type Kind = 'csp' | 'console' | 'pageerror' | 'http' | 'axe' | 'overflow' | 'step' | 'target';

export interface Finding {
  kind: Kind;
  /** Path of the page (with query) where it happened. */
  page: string;
  /** The check step it was seen in, as named in the flow. */
  step: string;
  detail: string;
  /** Screenshot of that step, relative to the output directory. */
  screenshot?: string;
}

/** What a run attaches for the reporter (attachment FINDINGS). */
export interface RunData {
  findings: Finding[];
  /**
   * Hints, not findings: axe results of impact moderate or minor, axe
   * results axe could not decide (incomplete, "needs review") and controls
   * smaller than 48 px on the mobile projects.
   */
  hints: Finding[];
  /** Findings left out by an entry of web/e2e/allow.ts (known findings). */
  allowed: Finding[];
  screenshots: string[];
  /** Content-Security-Policy of the first page of the module host. */
  csp?: string;
  /** The run is the self-test, whose findings are on purpose. */
  selftest: boolean;
}

export const FINDINGS = 'vos-findings';

/** The kinds the self-test page must yield, no more and no fewer. */
export const SELFTEST_KINDS: Kind[] = ['axe', 'console', 'csp', 'overflow'];

/** The test of the self-test that fails on purpose (flows/selftest.spec.ts). */
export const SELFTEST_FAILING = 'Selbsttest: absichtlich gescheitert';

/** End of the error a flow fails with when it only has findings (check.ts). */
export const FINDINGS_ERROR = 'Befund(e), siehe report.md';

/** Removes ANSI colours and cuts a message to its first lines. */
export function plain(text: string, max = 300): string {
  // eslint-disable-next-line no-control-regex
  const s = text.replace(/\u001b\[[0-9;]*m/g, '').trim();
  return s.length > max ? `${s.slice(0, max - 1)}…` : s;
}

/** An accepted finding (web/e2e/allow.ts). */
export interface Allowance {
  kind: Kind;
  /** Matches the detail of the finding; anchor it (^…$) to keep it narrow. */
  detail: RegExp;
  /** Only on pages whose path matches. */
  page?: RegExp;
  /** Only in runs of this module, "core" for the core pages (--core); unset: in every run. */
  module?: string;
  /** Why the finding is accepted for now. */
  reason: string;
  /** The follow-up job that fixes it and removes the entry: "Backlog: Folgejob <Titel>". */
  backlog: string;
}

/** The entry of list that accepts f, seen in a run of module, if any. */
export function allowance(
  list: readonly Allowance[],
  f: { kind: Kind; page: string; detail: string },
  module: string,
): Allowance | undefined {
  return list.find(
    (a) => a.kind === f.kind && a.detail.test(f.detail) && (!a.page || a.page.test(f.page)) && (!a.module || a.module === module),
  );
}
