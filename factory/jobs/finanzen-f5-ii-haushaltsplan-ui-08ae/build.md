## Runde 1
Status: FERTIG
Commits: b64e6749 finanzen: budget page with versions, decision, amendment, print
Geändert:
- `web/finanzen/src/pages/budget.tsx` (neu): Seite `/budget?year=&version=` mit Jahreswahl, Versionsliste (Zustand Wort + Zeichen: Entwurf/beschlossen/gültig), Ansicht je Bereich (Karten < 840 px, Tabelle ab `medium`), Summen aus `areas`/`in_cents`/`out_cents`, Dialoge Position/Beschluss/Verwerfen, Drucken; reine Regeln `budgetYear`, `shownVersion`, `checkLine`, `adoptErrors`, `lineCategories` exportiert und getestet.
- `web/finanzen/src/components/print-head.tsx` (neu): `ClubName` und `PrintedAt` aus `closing.tsx` herausgezogen, damit Abschlussnachweis und Haushaltsplan denselben Druckkopf nutzen.
- `web/finanzen/src/pages/closing.tsx`: nutzt die herausgezogenen Komponenten (keine Verhaltensänderung).
- `web/finanzen/src/pages/overview.tsx`: Link „Haushaltsplan {{year}}“ neben „Jahresabschluss“.
- `web/finanzen/src/app.tsx`, `lib/nav.ts`: Route hinter `NotForSubCash`, `/budget` in `also` von „Übersicht“.
- `web/finanzen/src/types.ts`, `lib/api.ts`, `api/hooks.ts`: `Budget`, `BudgetDetail`, `BudgetLine`, `Budgets`, `AdoptInput`; sechs API-Aufrufe; `useBudgets(year)`, `useBudget(id)` (`gcTime 0`, weil die Fundstelle Freitext ist).
- `web/finanzen/src/lib/errors.ts`: neue Codes `budget_changed`, `budget_draft_exists`, `too_many_versions`, `budget_adopted`, `budget_empty`, `direction_mismatch`; Kontext `budget` für `invalid`, `restore_unconfirmed`, `unknown_category`.
- `web/finanzen/src/lib/money.ts` (+Test): `withoutGrouping`, damit „1.234,50“ (de) bzw. „1,234.50“ (en) als 123450 ankommt – `parseEuro` kennt keine Tausenderpunkte.
- `web/finanzen/src/components/form-dialog.tsx`: Prop `disabled` (Speichern gesperrt bis zum Häkchen).
- `web/finanzen/src/locales/{de,en}.json`: `budget.*`, `overview.budget`, Fehlertexte.
- `web/finanzen/src/test/fake-server.ts`: die sechs Budget-Routen mit den Prüfungen des Servers, `addBudget`, `budgetOf`.
- `web/finanzen/src/budget.test.tsx` (neu, 27 Tests): AK 1–10; `sub-cash.test.tsx`: `/budget` in der Liste der für Teilkassen gesperrten Seiten, Budget-Routen in `closedCalls`.
- `web/e2e/flows/finanzen/haushalt.spec.ts` (neu) + Zeile in `docs/browserpruefung.md`.
- `docs/hilfe/{de,en}/finanzen-haushalt.md` (neu, Anker `aufstellen`, `beschluss`, `nachtrag`, `drucken`), Link aus `finanzen.md`, `docs/hilfe/hilfe_test.go` (Pflichtanker, Seitenliste).
- `modules/finanzen/module.json`, `README.md`: 2026.11.38, Seitenbeschreibung `/budget`; `docs/finanzen-verfahren.md` Abschnitt 14 „Oberfläche (F5-ii)“ und Zeile im Änderungsverzeichnis („keine Änderung an Daten oder Schnittstelle“).

Prüfungen (Verzeichnis `/home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-ii-haushaltsplan-ui-08ae`, Stand vor dem Commit b64e6749, danach nichts mehr geändert):
- `./scripts/check` – grün: „✓ all checks passed“, „# skipped 0“; Oberfläche finanzen „Tests 875 passed (875)“.
- `./scripts/browsercheck --module finanzen` – grün (Exit 0): 76/76 Abläufe grün inkl. `finanzen/haushalt` in allen vier Projekten, 167 Tests bestanden, Durchgang Vorjahr grün.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Entscheidungen des Maintainers vom 2026-11-28 umgesetzt: Seite unter „Übersicht“ + Link in der Jahresübersicht; Bezeichnungen „Haushaltsplan“/„Nachtrag anlegen“/„Entwurf, beschlossen, gültig“; jede Dialog-Bestätigung speichert sofort; 360 px Karten je Position nach Bereich; erste Version leer; Druck jeder Version.
- AK 10 nennt `test/print.ts`; das ist der Stub für `window.open`-Ausdrucke vom Server. Der Druck folgt (Entscheidung 6) dem Muster des Abschlussnachweises (`window.print()` + `print:hidden`), deshalb prüft `budget.test.tsx` die Druckansicht im DOM wie `closing.test.tsx` (Vereinsname, „Haushaltsplan 2026 – Version 1“, Beschluss, Positionen, Summen; jeder Knopf/Link in `main` liegt in `.print:hidden`).
- „Entfernen“ läuft über einen `ConfirmDialog` je Zeile (nicht im `FormDialog`), „Hinzufügen“/„Ändern“ über `FormDialog`; beide senden genau einen `PUT` mit der ganzen Liste.
- 409-Verhalten: `run` in `YearBudget` schließt bei jedem 409 den Dialog, zeigt den Fehler auf der Seite und lädt Liste und Versionen neu (Invalidierung von `['budgets']`); andere Fehler (400/422) bleiben im Dialog.
- E2E: alle vier Projekte teilen einen Plan je Jahr, deshalb Sperre `finanzen-budget` und je Projekt ein eigener Bereich (Slot → IDEELL/VV/ZB/WGB), damit Schlüssel nicht kollidieren; 4 × 2 Versionen bleiben unter 20.
- Ohne `year` zeigt die Seite das Kalenderjahr, wenn es ein Geschäftsjahr ist (gleich welcher Zustand), sonst das jüngste.

## Runde 2
Status: FERTIG
Commits: 19e9dd42 finanzen: budget decision keeps the lines it opened with, print rules
Geändert:
- `web/finanzen/src/pages/budget.tsx`: `AdoptDialog` hält beim Öffnen `lines_sha256`, `in_cents` und `out_cents` fest (`useState`-Initialisierer), zeigt diese Summen im Häkchen und sendet diesen Hash. `LineAction` hält die Zeile statt des Index. Neue reine Funktion `changedLines(lines, line, next)` ändert bzw. entfernt nach Schlüssel (Kategorie, Bereich, Richtung). Hilfe-Link `#beschluss` neben „Beschluss eintragen“. Satz unter „Nachtrag anlegen“. Gewählte Version in der Liste mit „Wird unten angezeigt“.
- `web/finanzen/src/index.css`: Die Druckregeln gelten mit `:is([data-print-closing], [data-print-budget])` (helles Farbschema, Canvas/CanvasText, Rand und Breite von `#main`). Für den Plan gelten außerdem `break-after: avoid` für h2/h3/h4/caption und `break-inside: avoid` für Karten, Tabellenzeilen, Summenblock je Bereich und Gesamtblock. Die Regeln des Abschlussnachweises sind unverändert.
- `web/finanzen/src/locales/{de,en}.json`: `budget.adopt.help`, `budget.supplement.text`, `budget.shownMark`. `error.code.budget_changed` nennt jetzt Gremium und Fundstelle.
- `web/finanzen/src/budget.test.tsx`: Tabelle für `changedLines` (6 Fälle). vitest „Beschluss nach Neuladen bei Fensterfokus“: `focusManager` wird umgeschaltet, Häkchen und alte Summen bleiben, gesendet wird der alte Hash, die Antwort ist 409 `budget_changed`, der Plan bleibt Entwurf. vitest „Ändern/Entfernen nach Neuladen“: Eine neu einsortierte Zeile verschiebt die Plätze, trotzdem wird die geöffnete Zeile geändert bzw. entfernt. Dazu Prüfungen für den Hilfe-Link, den Nachtrag-Satz und „Wird unten angezeigt“.
- `web/e2e/flows/finanzen/haushalt.spec.ts`: Druckansicht mit `emulateMedia({ media: 'print' })` in allen vier Projekten, also hell und dunkel. Geprüft: Vereinsname, Überschrift „Haushaltsplan Y – Version n“, Fundstelle, Druckdatum, kein sichtbarer Link, Knopf, Auswahl oder Eingabefeld, `color-scheme: light`, Body `rgb(255, 255, 255)`, Gesamtblock transparent, Schrift `rgb(0, 0, 0)`, kein waagrechter Überlauf. Danach ein Bildschirmfoto und zurück zur Bildschirmansicht.
- `docs/browserpruefung.md`: Zeile `finanzen/haushalt` um die Druckansicht ergänzt. Dazu der ausdrückliche Hinweis, dass ein frischer Server nötig ist (8 Versionen je Lauf, höchstens 20 je Jahr).

Prüfungen (Verzeichnis `/home/[geschwärzt]/vereinos/.worktrees/finanzen-f5-ii-haushaltsplan-ui-08ae`, Stand gleich Commit 19e9dd42):
- `./scripts/check` – grün: „✓ all checks passed“, „# skipped 0“. Oberfläche finanzen: „Tests 878 passed (878)“.
- `./scripts/browsercheck --module finanzen` – grün (Exit 0): 76/76 Abläufe grün, `finanzen/haushalt` in allen vier Projekten, 167 Tests bestanden, Durchgang Vorjahr grün. Ordner `.cache/browsercheck/20261128T211322Z`. Das Druckfoto `screenshots/finanzen/haushalt/desktop-dunkel/haushaltsplan/05-haushaltsplan-druckansicht.png` zeigt im dunklen Thema schwarz auf weiß.

Review-Punkte:
- Security 1 (mittel): behoben, Variante „festhalten“. Zurücksetzen des Häkchens war nicht nötig: Durch `key={detail.data.id}` bleibt der Dialog beim Neuladen bestehen, und der Wert aus dem `useState`-Initialisierer bleibt gleich. Der Server lehnt den alten Hash mit 409 ab, danach greift der vorhandene 409-Pfad (Neuladen, Hinweis auf der Seite).
- UI 1 (mittel): behoben, siehe `index.css`.
- UI 2 (mittel): behoben, siehe E2E.
- UI 3 (niedrig): behoben, „Wird unten angezeigt“ in Worten. `aria-current` war schon gesetzt.
- UI 4 (niedrig, Spaltenbreiten), UI 5 (niedrig, E2E mit langen Namen), UI 6 (niedrig, offline): liegen gelassen. Sie betreffen Layout bzw. Testumfang, nicht Text oder Doku. UI 6 gilt laut Review für alle Finanzen-Seiten.
- Code 1 (niedrig): behoben. Die Ursache war dieselbe wie bei Security 1 und führte wirklich zu falschen Schreibvorgängen: Nach dem Neuladen hätte „Entfernen“ eine andere Zeile gelöscht, „Ändern“ hätte eine andere Zeile überschrieben oder einen Doppelfehler gemeldet. Jetzt zählt die Zeile nach Schlüssel. Ist sie inzwischen weg, bleibt sie beim Entfernen weg, und beim Ändern kommt sie mit den gespeicherten Werten wieder. Beides entspricht dem, was die Person gewollt hat. Es braucht dafür keinen neuen Fehlertext.
- Code 2 (niedrig, kein Stand-Schutz für `PUT …/lines`): nicht übernommen, das Backend bleibt laut Auftrag unverändert. Vormerken für F5-iii.
- Code 3 (niedrig): behoben in `docs/browserpruefung.md`.
- UX 1–3 (niedrig): behoben (Hilfe-Link `#beschluss`, Satz zum Nachtrag, `budget_changed` mit Gremium und Fundstelle).
- UX 4 (`restore_unconfirmed_budget`) und UX 5 (`budget.mayNot`): nicht übernommen. Das sind optionale Textvorschläge außerhalb dieses Auftrags. Der Begriff in UX 5 passt laut Review zu den übrigen Seiten, die Formulierung in UX 4 zum Prüfungstext daneben.

Hinweise für Reviewer:
- Das Häkchen bestätigt jetzt die Summen beim Öffnen. Nach einem stillen Neuladen kann die Liste hinter dem Dialog andere Summen zeigen als das Häkchen. Das ist gewollt: Der Beschluss gilt genau für den bestätigten Stand, der Server lehnt alles andere ab.
- Der Fake-Server sortiert die Zeilen nach `category_id|area|direction`. Der Verschiebe-Test nutzt deshalb `cat-bar` im ideellen Bereich, der vor `cat-bar|WGB` und `cat-fee` einsortiert wird.
