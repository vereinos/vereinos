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
 * entries, so a new one is a deliberate change to that test as well.
 * report.md still counts what was left out ("Ausgenommen").
 */
export const allow: Allowance[] = [
  {
    kind: 'console',
    detail:
      /^Failed to load resource: the server responded with a status of 404 \(Not Found\) \(\/api\/v1\/data-export(\/members\/[0-9a-f-]{36})?:0\)$/,
    page: /^\/(konto\/meine-daten|verwaltung\/mitglieder\/[0-9a-f-]{36})$/,
    module: 'core',
    reason:
      'GET /api/v1/data-export answers 404 while there is no access report, and Chromium logs every 4xx answer as a console error. The fix changes the API of the core (core/internal/dataexport), outside the job that brought the core pages into the browser check.',
    backlog: 'Backlog: Folgejob Datenauskunft ohne 404, solange keine Auskunft da ist',
  },
];
