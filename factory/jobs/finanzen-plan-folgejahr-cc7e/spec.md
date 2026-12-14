# Finanzen: Haushaltsplan für das Folgejahr vor der Eröffnung

## Ziel
Viele Vereine beschließen den Haushalt im Herbst des Vorjahres. Heute verweist `budgets.year` auf `fiscal_years`, deshalb lässt sich der Plan 2027 erst nach der Eröffnung von 2027 anlegen. Danach kann der Kassenwart den Plan für genau das Jahr nach dem letzten eröffneten Geschäftsjahr aufstellen und beschließen, ohne das Jahr zu eröffnen (Entscheidung des Maintainers vom 2026-11-30). Gebucht wird dort weiter erst nach der Eröffnung.

## Umfang
- **Migration `modules/finanzen/internal/store/migrations/0015_budget_next_year.sql`**: `budgets` und `budget_lines` neu aufbauen, ohne `REFERENCES fiscal_years` an `budgets.year`, sonst Spalte für Spalte wie in 0014 (CHECKs, `UNIQUE`, `STRICT`, `WITHOUT ROWID`). Ablauf in der Transaktion des Migrationslaufs (`foreign_keys` ist an): alle sieben Trigger aus 0014 löschen, `budgets_new` und `budget_lines_new` (verweist auf `budgets_new`) anlegen, alle Zeilen 1:1 kopieren (ids, Subs, `retain_until`, Zeitpunkte), zuerst `budget_lines`, dann `budgets` löschen, beide umbenennen (der Verweis von `budget_lines` folgt dem Umbenennen), die vier Indizes und sieben Trigger wortgleich neu anlegen. Neu ist der Trigger `budgets_year` (BEFORE INSERT): Er bricht ab, wenn `NEW.year` kein Geschäftsjahr ist und auch nicht `(SELECT max(year) FROM fiscal_years) + 1` (ohne Geschäftsjahr gibt es kein Folgejahr). `audit_log` und Hash-Kette bleiben unberührt, die Migration schreibt nichts ins Prüfprotokoll.
- **Store (`store/budgets.go`)**: neuer Helfer `budgetYear(ctx, q, year) (opened bool, err error)`. Ein Geschäftsjahr gibt `true` zurück, `max(year)+1` gibt `false` zurück, alles andere ergibt `ErrYearNotFound`. Kein Deckel über „aktuelles Jahr + 1“ hinaus, siehe Entscheidung 3. `Budgets` und `CreateBudget` nutzen den Helfer statt `yearState`, `Budgets` erhält das Feld `Opened bool` (`json:"opened"`). `copy_from` bleibt unverändert, weil das Vorjahr des Folgejahres das letzte eröffnete Jahr ist. `AdoptBudget` und `DiscardBudget` arbeiten über die id und bleiben unverändert.
- **API**: `GET` und `POST /api/years/{year}/budgets` gelten auch für das Folgejahr, die Antwort von `GET` enthält `opened`. `PUT /api/budgets/{id}/lines` bleibt unangetastet, dort arbeitet parallel der Job finanzen-plan-standschutz-d82e. Übersicht, `overview.csv/.html`, `soll-ist.csv`, `report` (Kassenbericht), Abschluss und Prüfung behalten `yearState` und antworten für das Folgejahr weiter `404 year_not_found`.
- **Späteres Eröffnen** (`OpenYear` oder der Abschluss, der das Folgejahr anlegt) prüft keine Pläne und ändert keinen. Danach ist der Plan ein gewöhnlicher Plan des Jahres (`opened: true`), Soll-Ist erscheint dann in der Übersicht. `max+1` rückt dann auf das nächste Jahr vor.
- **Oberfläche `web/finanzen/src/pages/budget.tsx`**: In der Jahr-Auswahl steht zusätzlich das Folgejahr `max(years)+1`, sobald es mindestens ein Geschäftsjahr gibt, als Option mit dem Text `budget.yearNotOpened` („{year} (noch nicht eröffnet)“). Ist dieses Jahr gewählt, erscheint ein Hinweis `budget.notOpenedNote` („{year} ist noch nicht eröffnet. Den Haushaltsplan kannst du schon aufstellen und beschließen. Buchungen, Übersicht und Soll und Ist gibt es erst nach der Eröffnung.“). `budgetYear()` akzeptiert ein `asked` gleich Folgejahr. Ohne `year`-Parameter bleibt die Vorauswahl wie bisher, das Folgejahr wird nie vorausgewählt. Die Planseite des Folgejahres verlinkt keine Übersicht, keinen Soll-Ist-Vergleich und keinen Kassenbericht des Folgejahres. Die Übersicht selbst listet weiter nur Geschäftsjahre. Texte in `locales` de und en, Typ `Budgets.opened` in `types.ts`.
- **Doku**: In `docs/finanzen-verfahren.md` Abschnitt 14 kommt ein Absatz „Folgejahr (entschieden am 2026-11-30)“ dazu: Regel, Trigger, 404 bei Übersicht und Bericht, Verhalten beim Eröffnen. `docs/datenschutz/finanzen.md`, Zeile `budgets`: „auch für das Folgejahr vor seiner Eröffnung, Frist ab Planjahr“. In `docs/hilfe/de|en/finanzen-haushalt.md` wird der Satz „Oben wählst du das Jahr …“ um das Folgejahr erweitert, höchstens ein Satz mehr, die Seite bleibt bei höchstens 60 Zeilen (notfalls einen anderen Satz kürzen).

## Nicht im Umfang
- Pläne für `max+2` und weiter, Pläne ohne jedes Geschäftsjahr, Buchen, Zählen oder Entwürfe im Folgejahr.
- Änderungen an `PUT /api/budgets/{id}/lines`, an Soll-Ist, Kassenbericht und Prüfseite.
- Hinweise beim Eröffnen des Jahres auf einen vorhandenen Plan (siehe Entscheidung 2).

## Akzeptanzkriterien
1. Migrationstest nach dem Muster von `carry_test.go` (Datenbank bis 0014 mit Entwurf und beschlossener Version samt Positionen): Nach 0015 sind alle Zeilen unverändert, `PRAGMA foreign_key_check` ist leer, `budget_lines` verweist auf `budgets(id)`, `budgets.year` hat keinen Fremdschlüssel mehr, und `sqlite_master` enthält die sieben alten Trigger, `budgets_year` und die vier Indizes.
2. Die Trigger aus 0014 wirken nach 0015 weiter (tabellengetrieben). Beschlossene Versionen und Positionen lassen sich nicht ändern, nicht vor Fristende löschen und nicht über `INSERT OR REPLACE` ersetzen. Ein leerer Entwurf lässt sich nicht beschließen.
3. Mit eröffneten Jahren 2025 und 2026 legt `POST /api/years/2027/budgets` einen Entwurf an (201). Für 2028, 2024 vor 2025 (kein Geschäftsjahr) und jedes Jahr in einer Datenbank ohne Geschäftsjahr antwortet die API `404 year_not_found`. Ein direktes `INSERT` für 2028 bricht am Trigger `budgets_year` ab.
4. Für 2027 lassen sich Positionen setzen, ein Beschluss eintragen (`adopted_on` ab 2026-01-01), ein Nachtrag anlegen und ein Entwurf verwerfen. `GET /api/years/2027/budgets` liefert `opened: false`, für 2026 kommt `opened: true`.
5. `copy_from` mit der gültigen Version von 2026 legt für 2027 Version 1 an (`CREATED_FROM_PREVIOUS`). Bestehende Fehlerfälle (`budget_exists`, `budget_changed`) verhalten sich wie bisher.
6. Für 2027 antworten Übersicht, `overview.csv`, `soll-ist.csv`, `report` und `closing` weiter mit `404 year_not_found`. Buchen in 2027 bleibt abgelehnt wie bisher.
7. Nach `OpenYear(2027)` bleibt der beschlossene Plan unverändert (id, Version, Beschluss), `opened` ist `true`, die Übersicht 2027 vergleicht mit ihm, und `POST /api/years/2028/budgets` ist erlaubt.
8. Die Pläne von 2027 nennt `/vos/export` wie jeden Plan, `/vos/erase` behandelt sie wie jeden Plan (Entwurf: `created_by_sub` geleert, beschlossen: behalten), `retain_until` ist der 31.12.2037. Der Fristlauf löscht sie vorher nicht (bestehende Tests grün, ein Fall mit Folgejahr dazu).
9. Oberfläche (vitest): Die Jahr-Auswahl zeigt bei den Jahren 2025 und 2026 zusätzlich „2027 (noch nicht eröffnet)“. Wird 2027 gewählt, erscheinen der Hinweis und „Haushaltsplan aufstellen“ bzw. „Aus Haushaltsplan 2026 übernehmen“, aber kein Link zu Übersicht oder Soll und Ist von 2027. Ohne Geschäftsjahr gibt es keine Option. Die Texte sind in de und en vorhanden (i18n-Test).
10. `./scripts/check` ist grün, und `./scripts/browsercheck` für die Planseite mit gewähltem Folgejahr ist grün (360 px und Desktop, hell und dunkel, axe).

## Sicherheit & Datenschutz
Die Rechte bleiben unverändert: lesen mit `finanzen.lesen`, aufstellen, beschließen und verwerfen mit `finanzen.abschliessen`, eine reine Teilkasse bekommt `403`. Es entstehen keine neuen personenbezogenen Daten. `created_by_sub` und `adopted_by_sub` wie bisher, Fundstelle ohne Namen, Planwerte und Fundstellen nie in Logs. Aufbewahrung wie bisher bis 31.12. des Planjahres + 10 Jahre, ein Entwurf bis zum Verwerfen. Zweck und Frist in `/vos/records` passen unverändert, weil sie sich auf das Planjahr beziehen. Das Prüfprotokoll (`BUDGET_CHANGED`) und die Hash-Kette bleiben unverändert. Der Trigger `budgets_year` hält die Regel als zweite Linie in der Datenbank fest.

## Bedienung
Es gibt keinen Assistenten. Die Planseite bekommt nur eine zusätzliche Option in der Jahr-Auswahl und einen Hinweis (Alert mit M3-Tokens, keine festen Farben). Alle Texte laufen über i18n (de und en).

## Entscheidungen für den Maintainer
1. **Kennzeichnung in der Jahr-Auswahl:** (A) „2027 (noch nicht eröffnet)“ in der Option plus Hinweis unter der Auswahl, (B) nur der Hinweis, (C) eigene Schaltfläche „Plan für 2027“ neben der Auswahl. **Empfehlung A**: Das ist ohne Öffnen der Liste erkennbar und braucht keinen Farbcode.
2. **Beeinflusst ein beschlossener Folgejahresplan das Eröffnen?** (A) nein, (B) Hinweis „Für 2027 ist ein Plan beschlossen“ im Eröffnungsdialog. **Empfehlung A**: Der Plan sperrt nichts (Abschnitt 14), so bleibt der Job klein.
3. **Deckel:** Soll das Folgejahr zusätzlich auf „heute + 1“ begrenzt werden (2028 erst ab 2027, falls 2027 schon im Dezember 2026 eröffnet wurde)? **Empfehlung: kein Deckel.** Das entspricht dem Wortlaut der Entscheidung vom 2026-11-30, und der Trigger kann die Regel ohne Zeitzonenrechnung vollständig prüfen.
4. **Folgejahr für reine Leser sichtbar?** **Empfehlung ja** (`finanzen.lesen`): Vorstand und Kassenprüfer sollen den beschlossenen Plan vor der Eröffnung sehen können.

## Vorbild
OpenJVerein und hitobito trennen die Planung von der Buchungsperiode. Wir übernehmen nur, dass der Plan an eine Jahreszahl gebunden ist und nicht an eine geöffnete Periode.

## Später
- Hinweis beim Eröffnen oder Abschließen auf einen vorhandenen Folgejahresplan (falls Entscheidung 2 auf B fällt).
- Link „Plan für {Jahr+1}“ aus der Übersicht des laufenden Jahres.
