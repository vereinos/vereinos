/**
 * What the browser check reports (docs/browserpruefung.md). target is a
 * control smaller than 48 px, checked on the mobile projects only; idle
 * (a hint only) is a check that waited for network idle in vain.
 */
export type Kind = 'csp' | 'console' | 'pageerror' | 'http' | 'axe' | 'overflow' | 'step' | 'target' | 'idle';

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
   * results axe could not decide (incomplete, "needs review") and checks
   * that waited for network idle in vain (idle).
   */
  hints: Finding[];
  /** Findings left out by an entry of web/e2e/allow.ts (known findings). */
  allowed: Finding[];
  screenshots: string[];
  /**
   * Content-Security-Policy headers of the first page of the module host,
   * in their order: on a module page that of the module (or the default)
   * and the ceiling of the core.
   */
  csp?: string[];
  /** The run is the self-test, whose findings are on purpose. */
  selftest: boolean;
  /** Time the checks waited for animations before axe, in ms (capped per check, check.ts). */
  animation_ms?: number;
}

export const FINDINGS = 'vos-findings';

/** A check result of an axe node (any, all, none), as far as the reason needs it. */
interface AxeCheck {
  id: string;
  data?: unknown;
}

/**
 * Why axe could not decide a node (incomplete): the messageKey of the first
 * check that has one (bgOverlap, controlsWithinPopup, …), else the id of
 * the first check. Never the message itself, which may quote the page.
 */
export function axeReason(node: { any?: AxeCheck[]; all?: AxeCheck[]; none?: AxeCheck[] }): string {
  const checks = [...(node.any ?? []), ...(node.all ?? []), ...(node.none ?? [])];
  for (const c of checks) {
    const key = (c.data as { messageKey?: unknown } | null | undefined)?.messageKey;
    if (typeof key === 'string' && /^[A-Za-z0-9-]+$/.test(key)) return key;
  }
  return checks[0]?.id ?? 'unbekannt';
}

/** Marks the detail of an axe hint axe could not decide: "<rule> (ungeprüft, <reason>): …". */
const UNDECIDED = /^(\S+) \(ungeprüft(?:, ([^)]+))?\)/;

/** "color-contrast/bgOverlap" for an undecided axe hint, undefined for any other finding. */
export function undecided(f: { kind: Kind; detail: string }): string | undefined {
  if (f.kind !== 'axe') return undefined;
  const m = UNDECIDED.exec(f.detail);
  if (!m) return undefined;
  return m[2] ? `${m[1]}/${m[2]}` : m[1];
}

/** The kinds the self-test page must yield, no more and no fewer. */
export const SELFTEST_KINDS: Kind[] = ['axe', 'console', 'csp', 'overflow', 'target'];

/** The test of the self-test that fails on purpose (flows/selftest.spec.ts). */
export const SELFTEST_FAILING = 'Selbsttest: absichtlich gescheitert';

/** A test with test.fail (a known bug) that passed: the bug is fixed. */
export const KNOWN_FIXED = 'Bekannter Fehler ist behoben – test.fail entfernen';

/** End of the error a flow fails with when it only has findings (check.ts). */
export const FINDINGS_ERROR = 'Befund(e), siehe report.md';

/**
 * Removes terminal escape sequences (CSI such as colours, OSC such as
 * titles or links, and the short ESC forms) and every control character
 * but newline and tab, so a message from a page cannot steer the terminal
 * that shows report.md.
 */
export function strip(text: string): string {
  return (
    text
      // eslint-disable-next-line no-control-regex
      .replace(/\u001b\[[0-?]*[ -/]*[@-~]|\u001b\][^\u0007\u001b]*(?:\u0007|\u001b\\)?|\u001b[ -/]*[0-~]?/g, '')
      // eslint-disable-next-line no-control-regex
      .replace(/[\u0000-\u0008\u000b-\u001f\u007f-\u009f]/g, '')
  );
}

/**
 * strip, then cuts a message to max characters. Black out secrets before
 * (redact.ts, clean): a secret across the cut would keep its start.
 */
export function plain(text: string, max = 300): string {
  const s = strip(text).trim();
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
