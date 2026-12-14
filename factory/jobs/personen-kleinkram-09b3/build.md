# Build: personen-kleinkram-09b3

## Runde 1
Commits: 965726bfe web: close small gaps of the person assistants

Geändert:
- `web/app/src/components/person-wizard/step-roles.tsx`: neue Props `loadFailed`/`onRetry`; Hinweis `role="note"` mit `data-roles-load-failed`, Stil wie `step-where.tsx`, Knopf „Erneut versuchen“ (`wrapButtonClass`). Die vorhandenen Karten bleiben wählbar (Spec 1).
- `web/app/src/pages/person-wizard.tsx`: `rolesFailed` in `Loaded`, Erneut versuchen erhöht `attempt`. Die Auswahl vor „Übernehmen“ (`beforeCopy`) liegt nur im Speicher; `onUndo` stellt sie wieder her. Jede Änderung in Schritt 2 oder 3 und jeder Schrittwechsel verwirft sie (Spec 1, 2e).
- `web/app/src/pages/person-change.tsx`: `rolesFailed`; vor dem Neuladen sichert `keepDraft()` den Entwurf, damit die Auswahl aus Schritt 2/3 erhalten bleibt (Spec 1).
- `web/app/src/components/person-wizard/copy-from-person.tsx`: `personCopy.noneAtAll` bei leerer Liste und leerer Suche (2c). Knopf „Zurücksetzen“ (`data-copy-undo`) neben `data-copy-applied`. Nach dem Klick ist die Statuszeile leer, und `personCopy.undone` wird in eigener `role="status"`-Zeile (`data-copy-undone`) angesagt (2e).
- `web/app/src/components/member-picker.tsx`: optionaler Prop `noneLeft` (2b).
- `web/app/src/components/department-lead-dialog.tsx`: `noneLeft` aus `departmentLead.noneLeft`. Die Vorlage wird nur bei `state: 'create'` angewandt, bei `extend`/`present` wird nur zugewiesen, ohne `createsRole` (3a). Folgt auf einen 409 der Vorlage ein 404 der Zuweisung, erscheint `departmentLead.error.roleChanged`, und die Vorlage wird neu geladen (3b). Nach jedem 409 der Vorlage folgt `onChanged()`, bei Erfolg wie bei Fehler (3c). `LeadPicker`-Block im Prettier-Stil.
- `web/app/src/lib/person-change.ts`: Die Aufgabe `invite` trägt jetzt `from`/`prior`. Der Schlüssel lautet `invite:<from>:<prior,…>` mit sortierten roleKeys, sodass `retryPlan` bei geändertem Zustand `null` liefert (4).
- `web/app/src/locales/{de,en}.json`: neue Schlüssel `personWizard.roles.loadFailed`, `personCopy.noneAtAll`, `personCopy.undo`, `personCopy.undone`, `departmentLead.noneLeft`, `departmentLead.error.roleChanged`. Geänderte Texte: `personCopy.applied`, `personCopy.reason.scopeMismatch`, `personWizard.rolesWithoutAccess`, `accounts.list.rolesOnPersonPage`.
- Tests: `person-wizard.test.tsx` und `person-change.test.tsx` (Ladefehler und Neuladen), `person-wizard-copy.test.tsx` (Zurücksetzen, Knopf weg nach einer Änderung, noneAtAll/none), `admin-departments-lead.test.tsx` (noneLeft, 409→204, 409→404, extend ohne POST), `person-change.test.ts` (retryPlan bei none→invited, bei geänderten Einladungsfunktionen und bei gleichem Stand), `accounts.test.tsx` (neuer Text).

Prüfungen:

| Prüfung | Ergebnis |
|---|---|
| `./scripts/check` | grün |
| browsercheck `--core --flow core/person-einrichten` | grün, alle 4 Projekte |
| browsercheck `--core --flow core/person-aendern` | grün, alle 4 Projekte |
| browsercheck `--core --flow core/abkuerzungen` | grün, alle 4 Projekte |
| browsercheck `--core --flow core/abteilungsleitung` | grün, alle 4 Projekte |
| browsercheck `--core --flow core/personen` | grün, alle 4 Projekte |

Die Browserchecks liefen nacheinander, jeweils erst wenn `docker ps` keinen anderen Lauf zeigte.

Review-Punkte: keine (Runde 1).

Hinweise für Reviewer:
- `factory/ideen.md`: Den Eintrag „Personen W2b … `changeTaskKey`“ habe ich bewusst **nicht** gestrichen, wie der Orchestrator angewiesen hat (nur er schreibt dort). Der Punkt ist mit Spec 4 erledigt und kann gestrichen werden.
- Nach „Zurücksetzen“ verschwindet der Knopf, dadurch geht der Fokus auf `body`. Die Ansage kommt über `role="status"`. Bitte im UI-Review prüfen, ob der Fokus gezielt gesetzt werden soll.
- In `person-change.tsx` legt „Erneut versuchen“ in Schritt 3 den Entwurf in sessionStorage ab, wie es der Link „Abteilung ändern“ schon tut. Sonst setzt das Neuladen die Auswahl zurück.
- Der Abteilungsleitungs-Dialog sperrt bei veralteter Seite (Vorlage `extend`/`present`) nicht mehr wegen `allowed=false` der Vorlage, denn die wird dann nicht angewandt. Die Zuweisung prüft der Kern.
- Die Hilfe `person-einrichten.md` zitiert die geänderten Sätze nicht wörtlich und bleibt deshalb unverändert.
- Übersetzungen außer de/en wurden nicht angepasst (Fallback, nicht im Umfang).

Status: FERTIG

## Runde 2
Commits: 3a1e7cd83 web: keep the focus after undoing a take-over, clearer texts

Geändert:
- `web/app/src/components/person-wizard/copy-from-person.tsx`: Nach „Übernahme rückgängig“ geht der Fokus auf die Statuszeile `data-copy-undone` (`tabIndex={-1}`, `focus:outline-hidden`). Neuer Prop `changes`: Jede Änderung von Hand in Schritt 2 oder 3 leert die Zeile „zurückgesetzt“.
- `web/app/src/pages/person-wizard.tsx`: zählt die Änderungen von Hand (`handChanges`) und reicht sie an `CopyFromPerson` weiter.
- `web/app/src/components/department-lead-dialog.tsx`: `tpl` heißt jetzt `creates && template.state === 'ready' ? template.template : null`.
- `web/app/src/locales/{de,en}.json`: `personCopy.undo` heißt jetzt „Übernahme rückgängig“ / „Undo taking over“. `personCopy.reason.scopeMismatch` nennt die andere Ebene (de und en). Das englische `personWizard.roles.loadFailed` endet auf „Some may be missing here.“
- `web/app/src/pages/person-wizard-copy.test.tsx`: Der Fokus liegt nach dem Rückgängig-Klick auf `data-copy-undone`, die Zeile wird bei der nächsten Änderung in Schritt 3 leer, neuer Knopftext.

Prüfungen:

| Prüfung | Ergebnis |
|---|---|
| `./scripts/check` | grün im zweiten Lauf. Der erste scheiterte an einem Timeout in `web/finanzen` `book.test.tsx` (15 s) bei Last 53; der Job ändert dort nichts. |
| browsercheck `--core --flow core/person-einrichten` | grün, alle 4 Projekte |
| browsercheck `--core --flow core/person-aendern` | grün, alle 4 Projekte, im zweiten Lauf. Der erste hatte einen Timeout (120 s) in mobile-dunkel unter hoher Last; Runde 2 ändert diesen Ablauf nicht. |

Review-Punkte:
- UI 1 (mittel, Fokus nach „Zurücksetzen“): behoben, mit Test.
- UI 2 (niedrig, Live-Regionen im ausgeblendeten Container): nicht übernommen, weil das Review selbst „nur beobachten“ sagt. Der Zustand ist derselbe wie beim bisherigen `empty:hidden`. Wird der Container immer gerendert, entsteht im Schritt eine zusätzliche Lücke durch `gap-6`.
- UI 3 / Orchestrator (2) (Zeile „zurückgesetzt“ veraltet): behoben, mit Test.
- UX 1 (Knopftext): behoben, „Übernahme rückgängig“ / „Undo taking over“. Die Vokabeltests in `./scripts/check` sind grün.
- UX 2 (Fokus): behoben (siehe UI 1).
- UX 3 (scopeMismatch nennt die Ebene): behoben.
- UX 4 (englisches loadFailed): behoben.
- UX 5 (Link ausblenden, wenn es keine andere Person gibt): nicht übernommen, denn der Assistent müsste dafür schon in Schritt 3 die Zugänge laden. Das ist eine zusätzliche Anfrage und kein kleiner Eingriff. Der Text `personCopy.noneAtAll` erklärt den Fall.
- UX 6 („Erneut versuchen“ im Anlege-Assistenten soll den Entwurf sichern): nicht nötig. Im Anlege-Assistenten liegt der Entwurf im React-Zustand (`draft`), und das Neuladen über `attempt` setzt nur `loaded` zurück. Schritt und Auswahl bleiben erhalten; der Test „step 3 when roles fail to load“ in `person-wizard.test.tsx` prüft das (Zeugwart bleibt gewählt, Schritt 3 bleibt). Im Wechsel-Assistenten ist das anders, weil sein Ladeeffekt den Entwurf neu aus `readChangeDraft` oder `current` aufbaut.
- Code 1 (tpl-Bedingung): vereinfacht.
- Code 2 (Fokus): behoben (siehe UI 1).
- Code 3 (`factory/ideen.md`): Den Eintrag zu `changeTaskKey` (W2b) streicht wie vereinbart der Orchestrator. Der Punkt ist mit Spec 4 erledigt.

Hinweise für Reviewer: Der Fokus geht auf eine Zeile mit `role="status"`. Screenreader können sie dadurch zweimal ansagen, einmal als Live-Region und einmal beim Fokus. Gewählt habe ich das, weil der Link `data-copy-open` in einer anderen Komponente liegt (`StepRoles`).

Status: FERTIG
