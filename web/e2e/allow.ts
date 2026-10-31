import type { Allowance } from './src/findings.ts';

export type { Allowance } from './src/findings.ts';

/**
 * Accepted findings: the only way to keep a finding out of the report.
 *
 * Only for findings that are real, proven by a run and already a follow-up
 * job in factory/backlog.md ("Bekannte Befunde" in docs/browserpruefung.md).
 * Never to make a red run green. Every entry is as narrow as possible (kind,
 * anchored detail, page), names its reason and its follow-up job, and goes
 * away with the fix. src/allow.test.ts holds the list to exactly these
 * entries, so a new one is a deliberate change to that test as well.
 * report.md still counts what was left out ("Ausgenommen").
 */
export const allow: Allowance[] = [
  {
    // web/topbar: the profile button shows the initials ("AI") but is named
    // "Profil von Anna Imkerin" (WCAG 2.5.3 Label in Name). On every page
    // with the top bar, so no page pattern.
    kind: 'axe',
    detail: /^label-content-name-mismatch \(serious\): [^–]+ – vos-topbar,\.profile-btn$/,
    reason: 'Leiste: Der zugängliche Name des Profilknopfs beginnt nicht mit seinem sichtbaren Text (Initialen).',
    backlog: 'Backlog: Folgejob Leiste: Name des Profilknopfs beginnt mit dem sichtbaren Text',
  },
  {
    // web/imkerei: after deleting an inspection the app lands on the hive
    // and fetches the deleted inspection once more (404).
    kind: 'console',
    detail:
      /^Failed to load resource: the server responded with a status of 404 \(Not Found\) \(\/api\/inspections\/[0-9a-f-]+:0\)$/,
    page: /^\/hives\/[0-9a-f-]+$/,
    reason: 'Imkerei: Nach dem Löschen einer Durchsicht lädt die App die gelöschte Durchsicht noch einmal (404).',
    backlog: 'Backlog: Folgejob Imkerei: kein Nachladen der gelöschten Durchsicht',
  },
];
