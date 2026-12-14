# Finanzen F5-i: Haushaltsplan mit Versionen und Beschluss (Backend)

## Ziel
Der Kassenwart stellt heute den Haushaltsplan in Excel auf, der Beschluss steht nur im Protokoll. Danach führt die Vereinskasse je Geschäftsjahr einen Plan mit Planwerten je Kategorie und Bereich. Sie kennt Entwurf und Beschluss (Datum, Gremium), eine beschlossene Version ist unveränderlich, Änderungen werden als neue Version (Nachtrag) angelegt. Das ist die Grundlage für Soll-Ist in Übersicht und Kassenbericht (Folgejob).

## Umfang
- **Migration `modules/finanzen/internal/store/migrations/0014_budgets.sql`** (STRICT, wie 0009/0013):
  - `budgets`: `id`, `year` → `fiscal_years`, `version` (1…20, `UNIQUE(year, version)`), `state` (`DRAFT`|`ADOPTED`), `adopted_on?`, `adopted_body?` (`MEMBERS_MEETING`|`BOARD`|`OTHER`), `adopted_ref?` (≤ 200, Fundstelle z. B. „TOP 5, Protokoll MV“), `created_by_sub?`, `adopted_by_sub?`, `created_at`, `adopted_at?`, `retain_until`. Teilindex: höchstens ein `DRAFT` je Jahr.
  - `budget_lines`: `budget_id`, `category_id` → `categories`, `area` (`IDEELL`|`VV`|`ZB`|`WGB`), `direction` (`IN`|`OUT`), `amount_cents` (1 … 100.000.000.000), PK `(budget_id, category_id, area, direction)`.
  - Trigger: Zustand nur `DRAFT → ADOPTED` (mit allen Beschlussfeldern), `ADOPTED` unveränderlich, Positionen eines beschlossenen Plans nicht einfügen/ändern/löschen, `DELETE` nur für `DRAFT` oder nach `retain_until`.
- **Store** `internal/store/budgets.go` und **Routen** in `internal/api/budgets.go`, eingetragen in die Routentabelle `server.go` (alle ohne `partial`, also für eine reine Teilkasse `403`):
  - `GET /api/years/{year}/budgets` (`finanzen.lesen`): Versionen mit `id`, `version`, `state`, Beschlussfeldern, `in_cents`/`out_cents` gesamt, `lines_sha256` sowie `current` (Kennung der höchsten beschlossenen Version oder `null`).
  - `GET /api/budgets/{id}` (`finanzen.lesen`): dazu die Positionen (mit `key`, `name_de`, `name_en` der Kategorie) und Summen je Bereich und Richtung. Summen in `int64` mit Überlaufprüfung (`500 internal`).
  - `POST /api/years/{year}/budgets` (`finanzen.abschliessen`): legt einen Entwurf mit `version = MAX+1` an, dabei werden die Positionen der höchsten beschlossenen Version kopiert (ohne beschlossene Version ist der Entwurf leer). Antwort `201`.
  - `PUT /api/budgets/{id}/lines` (`finanzen.abschliessen`) `{"lines":[{category_id, area, direction, amount_cents}]}`: ersetzt alle Positionen des Entwurfs (höchstens 300). Antwort mit dem neuen `lines_sha256`.
  - `POST /api/budgets/{id}/adopt` (`finanzen.abschliessen`) `{"adopted_on", "adopted_body", "adopted_ref"?, "lines_sha256", "confirm": true}`: trägt den Beschluss ein. Eingetragen wird genau der gezeigte Stand, sonst `409 budget_changed`.
  - `DELETE /api/budgets/{id}` (`finanzen.abschliessen`): verwirft einen Entwurf (`204`).
- **Annahmen:**
  - Ein Plan gehört zu einem eröffneten Geschäftsjahr (`404 year_not_found`). Das Folgejahr lässt sich ohnehin schon heute eröffnen.
  - Gültig ist die höchste beschlossene Version, ältere bleiben sichtbar.
  - `adopted_on` liegt zwischen dem 1.1. des Vorjahrs und heute (Europe/Berlin).
  - Die Richtung muss zur Kategorie passen (`IN`/`OUT`, bei `BOTH` beides). Inaktive Kategorien sind erlaubt, damit Kopien alter Versionen gelingen.
  - `lines_sha256` ist der SHA-256 der kanonisch sortierten Positionen.
  - Der Plan sperrt nichts: Buchungen und Abschluss bleiben unberührt.
- **Fehlercodes:**
  - Für den Entwurf: `409 year_closed`, `409 budget_draft_exists`, `409 too_many_versions`, `409 budget_adopted` (Ändern oder Verwerfen einer beschlossenen Version).
  - Für den Beschluss: `409 budget_empty`, `409 restore_unconfirmed`.
  - Allgemein: `400 invalid`, `422 unknown_category`, `422 direction_mismatch`, `404 not_found`.
- **Prüfprotokoll:** `BUDGET_CHANGED` mit Objekt = Plan-Kennung und `CREATED`, `LINES_SET`, `ADOPTED` oder `DISCARDED`, ohne Beträge und Texte.
- **Pflicht-Endpunkte und Fristlauf:** `/vos/export` nennt die Pläne des Kontos (`id`, `year`, `version`, `state`). `/vos/erase` leert `created_by_sub` in Entwürfen, beschlossene Pläne bleiben (`retained: ["budgets"]`). `/vos/records` bekommt die neue Datenart „Haushaltsplan“. `PurgeRecords` löscht nach `retain_until`.
- **Doku:**
  - `modules/finanzen/README.md`: Abschnitt „Haushaltsplan (F5-i)“, Routentabelle der Teilkassen, Rechte, Fristen, Prüfprotokoll.
  - `docs/finanzen-verfahren.md`: neuer Abschnitt 14 „Haushaltsplan“ und Eintrag im Änderungsverzeichnis.
  - `docs/datenschutz/finanzen.md`.
- **Version** `2026.11.37` in `module.json`. Das Manifest ändert sich sonst nicht, der Rechtename „… und Haushalt beschließen“ besteht schon.

## Nicht im Umfang
Oberfläche, Soll-Ist-Rechnung, Soll-Ist in der Jahresübersicht, im CSV und im Kassenbericht, Planwerte je Kostenstelle, Warnung beim Buchen über Plan, Vier-Augen-Freigabe des Beschlusses (F4d), Rücklagen (F6), Hilfeseite, i18n.

## Akzeptanzkriterien
1. Migration 0014 läuft auf einer Datenbank mit Stand 0013. Store-Tests direkt per SQL zeigen, dass die Trigger Folgendes ablehnen: Änderung eines `ADOPTED`-Plans, Änderung oder Löschen seiner Positionen, `ADOPTED → DRAFT`, Löschen vor `retain_until`, einen zweiten `DRAFT` im selben Jahr.
2. `POST /api/years/{y}/budgets` legt Version 1 leer an. Nach einem Beschluss legt es Version 2 als Kopie der Positionen von Version 1 an. Tabellentest für die Fehler `404 year_not_found`, `409 year_closed`, `409 budget_draft_exists` und `409 too_many_versions` (21. Version).
3. `PUT …/lines` prüft jede Position: unbekannte Kategorie `422 unknown_category`, falsche Richtung `422 direction_mismatch`, Bereich, Betrag ≤ 0 oder zu groß, doppelter Schlüssel und mehr als 300 Positionen ergeben `400 invalid`. Auf einen beschlossenen Plan antwortet es `409 budget_adopted`. Ein gültiger Aufruf ersetzt alle Positionen und liefert ein neues `lines_sha256`.
4. `POST …/adopt` setzt `ADOPTED` mit `adopted_on`, `adopted_body`, `adopted_ref` und `adopted_by_sub`. Tabellentest: ohne `confirm` `400`, abweichendes `lines_sha256` `409 budget_changed`, keine Position `409 budget_empty`, `adopted_on` in der Zukunft oder vor dem 1.1. des Vorjahrs `400 invalid`, abgeschlossenes Jahr `409 year_closed`, ausstehende Wiederherstellung `409 restore_unconfirmed`, zweiter Beschluss derselben Version `409 budget_adopted`.
5. `DELETE /api/budgets/{id}` löscht einen Entwurf mit Positionen (`204`), auf einen beschlossenen Plan antwortet es `409 budget_adopted`, auf eine unbekannte Kennung `404 not_found`.
6. Die beiden `GET`-Routen liefern die Felder aus „Umfang“. `current` zeigt nach zwei Beschlüssen auf Version 2. Die Summen je Bereich und Richtung stimmen im Test mit der Summe der Positionen überein.
7. Rechte als Tabellentest über alle sechs Routen:
   - Ohne Sitzung `401`, ohne Recht `403`.
   - Mit `finanzen.lesen` und `finanzen.pruefen` geht nur Lesen, Schreiben antwortet `403`.
   - Mit `finanzen.abschliessen` geht alles.
   - Eine reine Teilkasse bekommt auf allen Routen `403`, ohne dass das Modul das Rollenverzeichnis fragt.
   - `finanzen.lesen` mit `finanzen.teilkasse` liest, schreibt nicht.
   - Der bestehende Test „jede Route steht in der Tabelle“ bleibt grün.
8. Jede Änderung schreibt genau eine Zeile `BUDGET_CHANGED` mit passendem `detail`. Ein Test prüft, dass weder `audit_log` noch das Log der Anfragen Beträge, `adopted_ref` oder Kategorienamen enthält.
9. `/vos/export` nennt die Pläne, die das Konto angelegt oder beschlossen hat. `/vos/erase` leert `created_by_sub` nur in Entwürfen und meldet `budgets` als `retained`. `/vos/records` enthält „Haushaltsplan“ mit Zweck, Rechtsgrundlage und Frist aus `internal/retention`. `sdk/vosconform` ist grün.
10. Der Fristlauf löscht Pläne samt Positionen am Tag nach `retain_until` (31.12. des Planjahres + `RecordYears`), vorher nicht. Test mit fester Uhr.
11. README, Verfahrensdokumentation Abschnitt 14 und `docs/datenschutz/finanzen.md` beschreiben Routen, Regeln, Rechte und Frist. Die Modulversion ist `2026.11.37`. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- **Rechte:** Die Routentabelle bleibt fail-closed. Lesen braucht `finanzen.lesen`, Entwurf, Beschluss und Verwerfen brauchen `finanzen.abschliessen` (Konzept 6). Eine reine Teilkasse sieht nichts vom Plan (Ganzjahreszahlen wie die Jahresübersicht).
- **Personenbezogene Daten:**
  - `created_by_sub` und `adopted_by_sub` sind pseudonyme Konten.
  - `adopted_ref` ist Freitext: ohne Steuer- und Formatzeichen, mit dem Doku-Hinweis „keine Namen“. Er kann trotzdem Namen enthalten und steht deshalb nicht im Log.
- **Zweck:** Nachweis des Haushaltsbeschlusses gegenüber der Mitgliederversammlung und den Kassenprüfern (lit. f, Vereinsdokumentation, nicht § 147 AO).
- **Frist:**
  - Beschlossene Versionen gelten bis 31.12. des Planjahres + 10 Jahre (wie Abschluss, E4).
  - Entwürfe bis zum Verwerfen, spätestens zur selben Frist.
- **Unveränderlichkeit:** in Go und als Trigger (zweite Linie). Der Beschluss bindet den gezeigten Inhalt über `lines_sha256`.
- **Modulgrenzen:** Kein neuer Kernzugriff und keine neue Berechtigung, Kategorien kommen aus der eigenen Datenbank. Logs enthalten nur Methode, Route, Status und Dauer.

## Vorbild
OpenJVerein „Wirtschaftsplan“: Soll je Buchungsart, Ist aus den Buchungen, Vergleich daneben. Wir übernehmen die Gliederung nach Buchungsart (bei uns Kategorie und Bereich). Neu bei uns sind Versionen mit unveränderlichem Beschluss nach dem Muster unseres Jahresabschlusses.

## Mensch-Prüfpunkte
1. **Wer stellt auf und trägt den Beschluss ein?**
   - Empfohlen: beides mit `finanzen.abschliessen` (Kassenwart), kein neues Recht.
   - Alternative A: Entwurf mit `finanzen.einrichten`, Beschluss mit `finanzen.abschliessen`.
   - Alternative B: neues Recht `finanzen.haushalt`. Das ändert das Manifest und braucht Zustimmung beim Update.
2. **Beschlussgremium.**
   - Empfohlen: Auswahl „Mitgliederversammlung“ / „Vorstand“ / „anderes Gremium“ plus freie Fundstelle (≤ 200).
   - Alternative A: nur Freitext ≤ 200, wie `adopted_by` im Konzept.
   - Alternative B: nur „Mitgliederversammlung“.
3. **Änderung nach Beschluss (Nachtragshaushalt).**
   - Empfohlen: neue Version als Kopie mit eigenem Beschluss. Gültig ist die höchste beschlossene Version, ältere bleiben sichtbar.
   - Alternative A: ein Beschluss je Jahr, danach keine Änderung mehr.
   - Alternative B: Nachtrag nur als Differenz zur beschlossenen Version.
4. **Gliederung der Planwerte.**
   - Empfohlen: je Kategorie und Bereich (Bereich Pflicht, vorbelegt aus der Kategorie). Das passt zur Jahresübersicht und zur Pflichtzuordnung (E8).
   - Alternative A: nur je Bereich, Einnahmen und Ausgaben (8 Zahlen).
   - Alternative B: wie empfohlen, zusätzlich optional je Kostenstelle (Abteilungshaushalte).
5. **Vorzeichen.**
   - Empfohlen: Beträge immer positiv mit Richtung Einnahme/Ausgabe (wie Kategorien). Die Abweichung zeigt der Folgejob als „Ist − Soll“ je Richtung.
   - Alternative: eine Zahl mit Vorzeichen, Ausgaben negativ.
6. **Abgeschlossenes Jahr.**
   - Empfohlen: kein neuer Entwurf und kein Beschluss mehr (`409 year_closed`).
   - Alternative: Beschluss nachträglich eintragbar, als Nachweis, wenn der Eintrag vergessen wurde.
7. **Reine Teilkasse.**
   - Empfohlen: sieht den Haushalt nicht.
   - Alternative: sieht nur den beschlossenen Plan, ohne Ist.
8. **Aufbewahrung.**
   - Empfohlen: 31.12. Planjahr + 10 Jahre für alle Versionen.
   - Alternative A: 10 Jahre taggenau ab Beschluss.
   - Alternative B: kürzer (z. B. 5 Jahre), weil keine AO-Pflicht besteht.

## Später
- [ ] Finanzen F5-ii: Oberfläche Haushaltsplan – Seite je Jahr mit Versionen, Entwurf bearbeiten (Kategorie/Bereich/Richtung/Betrag, Kopie der letzten Version), Beschluss eintragen mit Bestätigung, Verwerfen, Hilfe `finanzen-haushalt`, i18n de/en, Browserprüfung 360 px/Desktop; Wortlaute als Mensch-Prüfpunkt – nach F5-i (≤ 12 AK)
- [ ] Finanzen F5-iii: Soll-Ist – `overview` additiv um `budget` (gültige Version, Soll/Ist/Abweichung je Kategorie und Bereich, ungeplante Ist-Zeilen), Spalten im Kassenbericht und CSV, Hinweis „kein beschlossener Haushalt“, Anzeige in der Jahresübersicht der Oberfläche; Golden-Dateien – nach F5-i, F5-ii (≤ 12 AK)
