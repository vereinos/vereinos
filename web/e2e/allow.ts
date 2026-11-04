import type { Allowance } from './src/findings.ts';

export type { Allowance } from './src/findings.ts';

/**
 * Accepted findings: the only way to keep a finding out of the report.
 *
 * Only for findings that are real, proven by a run and already a follow-up
 * job in factory/backlog.md ("Bekannte Befunde" in docs/browserpruefung.md).
 * Never to make a red run green. Every entry is as narrow as possible (kind,
 * anchored detail, page, module: "core" for the core pages of --core),
 * names its reason and its follow-up job, and goes away with the fix.
 * src/allow.test.ts holds the list to exactly these
 * entries (none at the moment), so a new one is a deliberate change to that
 * test as well.
 * report.md still counts what was left out ("Ausgenommen").
 */
export const allow: Allowance[] = [];
