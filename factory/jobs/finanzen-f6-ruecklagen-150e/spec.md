# Finanzen F6-i: Rücklagen-Liste § 62 AO (Backend)

## Ziel
Kassenwart und Vorstand müssen gegenüber Mitgliederversammlung, Kassenprüfern und Finanzamt zeigen, welche Rücklagen der Verein durch Beschluss gebildet und aufgelöst hat. Bisher steht das nur in Protokollen und Tabellen. Danach führt die Kasse eine Liste mit Art, Zweck, Zuführungen und Auflösungen samt Beschluss, zeigt den Stand je Jahr und druckt ihn im Kassenbericht. Rücklagen sind keine Buchungen: Bestände, Überschuss und Hash-Kette bleiben unberührt.

## Umfang
- **Migration 0016** `modules/finanzen/internal/store/migrations/0016_reserves.sql`, STRICT, Muster `0014_budgets.sql`:
  - `reserves`: `id`, `kind` (`PURPOSE` § 62 Abs. 1 Nr. 1, `REPLACEMENT` Nr. 2, `FREE` Nr. 3), `name` (1–80), `purpose` (0–500, Vorhaben/Gegenstand), `planned_year` (optional), `created_year`, `created_by_sub`, `created_at`, `retain_until`.
  - `reserve_moves`: `id`, `reserve_id`, `year` (Geschäftsjahr, für das zugeführt/aufgelöst wird), `kind` (`ALLOCATE`, `RELEASE`), `amount_cents` (1 bis 100.000.000.000), `decided_on`, `decided_body` (`MEMBERS_MEETING`, `BOARD`, `OTHER`), `decided_ref` (0–200, keine Namen), `reverses_id` (UNIQUE, optional), `reason` (1–200, nur bei Gegeneintrag), `recorded_by_sub`, `recorded_at`, `retain_until` = 31.12. von `year` + `retention.RecordYears`.
  - Trigger: Bewegungen unveränderlich; Reserve nach erster Bewegung unveränderlich (außer `created_by_sub` → NULL); `retain_until` der Reserve steigt nur (wird auf die späteste Bewegung angehoben); Löschen vor Fristende gesperrt; Gesamtsaldo je Reserve nie negativ (zweite Linie hinter Go); kein Gegeneintrag zu einem Gegeneintrag.
- **Store** `store/reserves.go`: anlegen, löschen (nur ohne Bewegung), Bewegung eintragen, Gegeneintrag (Storno-Muster: gleiche Art/Jahr/Betrag, zählt negativ, Pflicht-Grund), Liste je Jahr mit Stand 1.1., Zuführungen, Auflösungen, Stand 31.12. Go prüft, dass der Stand am Ende **jedes** Jahres ≥ 0 bleibt (auch nach Gegeneintrag einer Zuführung) → `409 reserve_negative`. Eintragen auch in abgeschlossenen/geprüften Jahren; gesperrt bei `409 restore_unconfirmed`.
- **Hinweise** (nur Codes, keine Sperre) in der Jahresliste: `timely_use_exempt` (Jahreseinnahmen ≤ Grenze R7 aus `internal/limits`, dieselbe Rechnung wie die Ampel F1d), `free_cap` (Jahr hat Zuführung an `FREE`: Höchstgrenze und Nachholung, Steuerberatung), `replacement_cap` (Zuführung an `REPLACEMENT`), `late_allocation` je Zuführung mit `decided_on` nach 31.12. von `year`+2 (§ 62 Abs. 2 AO), `no_plan` (`PURPOSE` ohne `planned_year`), `exceeds_funds` (Summe der Rücklagen 31.12. > Summe der Endbestände aller Konten).
- **API** `api/reserves.go`, Routentabelle in `server.go`:
  - `GET /api/years/{year}/reserves` (`finanzen.lesen`): Reserven mit Ständen, Bewegungen des Jahres, Hinweisen.
  - `GET /api/reserves/{id}` (`finanzen.lesen`): eine Reserve mit allen Bewegungen.
  - `POST /api/reserves`, `DELETE /api/reserves/{id}` (`finanzen.abschliessen`; `409 reserve_has_moves`).
  - `POST /api/reserves/{id}/moves` und `POST /api/reserve-moves/{id}/reverse` (`finanzen.abschliessen`, Pflicht `confirm: true`; `409 reserve_negative`, `409 move_reversed`).
- **Prüfprotokoll** `RESERVE_CHANGED` mit Kennung und `CREATED`, `DELETED`, `MOVE_RECORDED`, `MOVE_REVERSED` – ohne Beträge, Namen, Zweck, Fundstelle, Grund.
- **Kassenbericht** (`printout/report.go`, deutsch wie bisher): Abschnitt „Rücklagen (§ 62 AO)“ nach „Soll und Ist“: je Reserve Art, Name, Stand 1.1., Zuführungen, Auflösungen, Stand 31.12., Summe; Satz „Rücklagen sind Beschlüsse, keine Buchungen; sie ändern Bestände und Überschuss nicht.“; bei `exceeds_funds` ein Satz dazu; ohne Reserve fehlt der Abschnitt. Golden-Datei.
- **Fristlauf** (`purge.go`): Bewegungen nach `retain_until`, danach Reserven ohne Bewegung nach `retain_until`.
- `/vos/export`, `/vos/erase`, `/vos/records` (`api/vos.go`, `api/records.go`), `docs/datenschutz/finanzen.md`, `docs/finanzen-verfahren.md` neuer Abschnitt 15 „Rücklagen“ + Änderungsverzeichnis, README, Modulversion: nächste freie `2026.11.x` beim Merge.

## Nicht im Umfang
Oberfläche, Hilfeseite, i18n-Texte (F6-ii); Berechnung von Höchstgrenzen oder Nachholbeträgen; Rücklagen nach § 62 Abs. 1 Nr. 4 und Vermögenszuführungen § 62 Abs. 3/4; Buchungen oder Kontentrennung für Rücklagen; CSV; Mittelverwendungsrechnung.

## Akzeptanzkriterien
1. Migration 0016 läuft auf einer Datenbank mit 0001–0015; Tabellentests der Trigger: Ändern einer Bewegung, Ändern einer Reserve mit Bewegung, `INSERT OR REPLACE`, Löschen vor Fristende, negativer Gesamtsaldo, Gegeneintrag zum Gegeneintrag → jeweils abgelehnt.
2. `POST /api/reserves` prüft `kind`, Längen von `name`/`purpose`, `planned_year` (2000–2100) → `400 invalid`; `DELETE` mit Bewegung → `409 reserve_has_moves`, ohne → `204`.
3. `POST …/moves`: unbekanntes Jahr → `404`; `decided_on` außerhalb 1.1. von `year` bis heute (Europe/Berlin), Betrag außerhalb der Grenzen, unbekanntes Gremium, fehlendes `confirm` → abgelehnt; abgeschlossenes und geprüftes Jahr → `201`.
4. Auflösung über dem Stand am Ende des Jahres oder eines späteren Jahres → `409 reserve_negative`; ebenso ein Gegeneintrag zu einer Zuführung, der einen Jahresstand negativ machte.
5. Gegeneintrag verlangt `reason`, zählt negativ, zweiter Gegeneintrag → `409 move_reversed`.
6. `GET /api/years/{year}/reserves` liefert Stände 1.1./31.12. mit Überlaufprüfung und die Hinweis-Codes laut Umfang; Tabellentest je Code, auch „kein Code“.
7. Rechte-Tabellentest je Route: `lesen` liest, `abschliessen` schreibt, reine `teilkasse` → `403`, ohne Recht → `403`; `409 restore_unconfirmed` für alle schreibenden Routen.
8. Prüfprotokoll schreibt die vier Arten ohne Beträge/Texte; ein Test durchsucht Logs und `audit_log` nach Name, Zweck, Fundstelle, Grund, Betrag.
9. Kassenbericht mit und ohne Rücklagen (Golden-Dateien), Summenzeile, Satz bei `exceeds_funds`.
10. Test: Kettenkopf, `facts_sha256`, Abschlussnachweis und Prüfvermerk sind vor und nach Anlegen, Zuführen und Gegeneintrag gleich.
11. `/vos/export` nennt eigene Reserven und Bewegungen (Kennung, Jahr, Art; ohne Betrag, Texte); `/vos/erase` leert `created_by_sub` von Reserven ohne Bewegung, Bewegungen behalten `recorded_by_sub` (`retained` nennt `reserve_moves`); `/vos/records` hat den Eintrag `reserves`; Fristlauf löscht nach Ablauf (Test mit Uhr).
12. Verfahrensdoku Abschnitt 15, Datenschutz-Doku, README aktualisiert; `./scripts/check` grün.

## Sicherheit & Datenschutz
- Keine neuen Rechte. Lesen `finanzen.lesen`, Schreiben `finanzen.abschliessen` (Konzept Abschnitt 6). Teilkasse sieht nichts (Zahlen des ganzen Vereins).
- Datenart `reserves`/`reserve_moves`: Beträge und Beschlüsse des Vereins, Personenbezug nur `created_by_sub`, `recorded_by_sub` und ggf. Namen in Freitexten (Doku bittet: keine Namen). Zweck: Nachweis der Rücklagenbildung gegenüber MV, Kassenprüfern, Finanzamt; Art. 6 Abs. 1 lit. f (Vereinsdokumentation, keine Aufzeichnung nach § 147 AO). Frist: Bewegung bis 31.12. ihres Jahres + 10 Jahre; Reserve bis zur spätesten Frist ihrer Bewegungen, ohne Bewegung bis 31.12. des Anlagejahres + 10 oder bis zum Löschen.
- Freitexte, Beträge, Kennungen nie in Logs. Keine Kern-Pakete, keine neuen Kern-Berechtigungen.

## Bedienung
Keine Oberfläche in diesem Job. Fehler- und Hinweis-Codes sind stabil, damit F6-ii sie über i18n (de + en) übersetzt.

## Vorbild
Eigener Haushaltsplan F5-i: Beschluss mit Tag, Gremium, Fundstelle ohne Namen, Unveränderlichkeit per Trigger, `confirm`, Frist +10 Jahre. Storno-Muster aus F1b-i für Gegeneinträge.

## Festlegungen (nach Empfehlung)
- Bewegungen statt änderbarer Salden; Korrektur nur per Gegeneintrag mit Grund (nachvollziehbar wie Storno).
- Reserve nach erster Bewegung unveränderlich; Tippfehler vorher durch Löschen und neu Anlegen.
- Auch für abgeschlossene/geprüfte Jahre eintragbar (Bildung oft erst in der MV des Folgejahres; analog Haushalt, entschieden 2026-11-28).
- `decided_on` ab 1.1. des Bewegungsjahres; späte Bildung nur Hinweis.
- `planned_year` optional mit Hinweis `no_plan` statt Pflicht.
- Kassenbericht zeigt den Stand zum Druckzeitpunkt; kein eigener Vermerk „nach Prüfvermerk eingetragen“ (Später).
- Frist und Rechtsgrundlage wie Haushaltsplan.

## Entscheidungen für den Maintainer
R8 ist für `finanzen` noch nicht freigegeben (Freigaben „R8“ im Backlog betreffen `beitraege`/`spenden`).
- **R8-a Arten.** Optionen: (1) Nr. 1–3; (2) zusätzlich Nr. 4 und Vermögenszuführungen. Empfehlung (1): deckt Sport- und Kulturvereine ab. Bau kann beginnen; Nachrüsten heißt Tabellenumbau in SQLite (eine Migration, überschaubar).
- **R8-b Höchstgrenzen** (frei: ⅓ Überschuss VV + 10 % übrige zeitnah zu verwendende Mittel; Wiederbeschaffung: nach Abschreibung). Optionen: (1) nur Hinweis-Text; (2) zusätzlich „⅓ des Überschusses VV = x €“ aus der Jahresübersicht als Orientierung; (3) Grenze rechnen und sperren. Empfehlung (1): Das Modul rechnet keine Steuer, „übrige Mittel“ sind aus der EÜR nicht sicher ableitbar. Bau kann beginnen; (2) ist später ein zusätzliches Feld.
- **R8-c Nachholung** (nicht ausgeschöpfter Betrag in den zwei Folgejahren). Empfehlung: nur Hinweis im Text von `free_cap`, keine Rechnung. Bau kann beginnen.
- **R8-d Frist § 62 Abs. 2 AO** (Bildung bis Ende des zweiten Folgejahres). Empfehlung: Hinweis `late_allocation`, keine Sperre. Bau kann beginnen; Sperre wäre später eine Zeile Go.
- **R8-e** Unter der Grenze R7 (100.000 €) Hinweis „Rücklagen sind hier Vereinsplanung“. Empfehlung: ja. Wortlaut legt F6-ii fest.

## Später
- **F6-ii** (Backlog-Zeile): Finanzen F6-ii: Oberfläche Rücklagen – Seite `/reserves?year=…` aus der Übersicht, Liste mit Ständen und Hinweisen, Anlegen/Löschen, Zuführung/Auflösung mit Beschluss-Dialog und `confirm`, Gegeneintrag mit Grund, Druck, Hilfeseite `docs/hilfe/{de,en}/finanzen-ruecklagen.md` (≤ 60 Zeilen), i18n de + en, Browserprüfung – nach F6-i (≤ 12 AK).
- Rücklagen in Jahresübersicht-Druck und CSV; Vermerk für Bewegungen nach dem Prüfvermerk; Orientierungswert ⅓ VV (falls R8-b Option 2).
