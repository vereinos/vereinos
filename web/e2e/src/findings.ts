/** What the browser check reports (docs/browserpruefung.md). */
export type Kind = 'csp' | 'console' | 'pageerror' | 'http' | 'axe' | 'overflow' | 'step';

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
  /** axe results of impact moderate or minor: hints, not findings. */
  hints: Finding[];
  screenshots: string[];
  /** Content-Security-Policy of the first page of the module host. */
  csp?: string;
  /** The run is the self-test, whose findings are on purpose. */
  selftest: boolean;
}

export const FINDINGS = 'vos-findings';

/** The kinds the self-test page must yield, no more and no fewer. */
export const SELFTEST_KINDS: Kind[] = ['axe', 'console', 'csp', 'overflow'];

/** Removes ANSI colours and cuts a message to its first lines. */
export function plain(text: string, max = 300): string {
  // eslint-disable-next-line no-control-regex
  const s = text.replace(/\u001b\[[0-9;]*m/g, '').trim();
  return s.length > max ? `${s.slice(0, max - 1)}…` : s;
}
