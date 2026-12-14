## Runde 1
Status: FERTIG
Commits: 215ced4 dataexport: remaining core data and a limit per person
Geändert:
- `core/internal/inbox/export.go` (+Test): `(*Service).ExportOf(ctx, memberID, accountID)` liest alle Zustellungen ohne `MaxList`, mit Schritten (Details nur `way`/`reason`/`by`), Einwilligung mit Ereignissen und Assistenten-Wahl (nur mit Konto); `OpenForExport(ctx, deliveryID)` nutzt `openVerified` und schreibt nichts (kein `opened_at`, kein Ereignis, kein Audit).
- `core/internal/{notify,push,calendar,desk,tiles,counters}/export.go` (+Tests): reine Lesefunktionen `ExportOf(ctx, st, accountID)`; push nur Host des Endpunkts plus Anzahl `push_queue`; calendar nur `audience='account'` der eigenen ID, Feed nur `created_at`; tiles/counters auch abgelaufene, noch nicht bereinigte Zeilen.
- `core/internal/dataexport/sections.go` (neu): `Section{Name, AccountOnly, Collect}`, `SectionFile{ID, Ext, Name, Size, Open}`, `Counted`-Interface (Anzahlen im Bericht), Prüfung der Namen (`[a-z]+`, nicht `person`/`records`, eindeutig) und Datei-IDs (UUID), Sammeln mit eigenem Status je Bereich, Dateien nur vollständig (gepuffert, Größe exakt).
- `core/internal/dataexport/export.go`: `Options.Sections`; Grenze 3 Starts/24 h je Auftragsschlüssel (gleitend, im Speicher, `failed` und fehlgeschlagener Audit-Eintrag zählen nicht, Sweep räumt auf), `ErrRateLimited`/`*RateLimitError{RetryAfter}`.
- `core/internal/dataexport/collect.go`: Bereiche nach `core/records.json` sammeln; Teil `core` = schlechtester Bereichsstatus; Manifest-Teile `core/<bereich>` mit Dateien.
- `core/internal/dataexport/http.go`: `429 rate_limited` mit `Retry-After` (aufgerundete Sekunden, mind. 1).
- `core/internal/dataexport/report.go`, `records.go`: Abschnitt je Bereich (Status, Anzahl, Pfad, Verarbeitungen, PDF-Liste Titel→Pfad), Übersichtszeilen je Bereich, Abschnitt E-Mail „kein Versandprotokoll“; neue Records (Postfach ×3, Benachrichtigungen ×2, Push ×2, Kalender ×2, Schreibtisch/Kacheln ×2, Zähler, E-Mail) in `vos-records.v1`.
- `core/cmd/vos-core/dataexport_wiring.go`, `main.go`: Bereiche bauen, `inbox.Service` durchreichen; `core/desk.json` = Schreibtisch + Kacheln; PDF-Name = Titel de/en, sonst Dateiname. Wiring-Test um Postfach/PDF/Konto-Bereiche erweitert.
- `web/app/src/components/data-export-panel.tsx`, `lib/data-export.ts`, `locales/{de,en}.json` (nur ergänzt), `pages/my-data.test.tsx`: Text bei `429` mit Uhrzeit aus `retryAfter` (ohne Header: „später“), Kern-Teil in der Problemliste als „Kern: …“ statt leerem Modulnamen.
- `docs/datenschutz/auskunft.md` (Hinweis Teil a weg, Bereiche, ZIP-Tabelle, Grenze, 429, PDFs ohne `inbox.document_read`), `benachrichtigungen.md`, `kalender.md` (Satz ersetzt), `postfach.md`, `push.md`, `kacheln.md`, `zaehler.md`, `e-mail.md`, `docs/schreibtisch.md` (Verweis auf die Auskunft).
Prüfungen: ./scripts/check – grün. `go test -race -count=1 ./core/internal/dataexport/...` im Image golang:1 mit CGO_ENABLED=1 – grün (dazu inbox-Exporttests mit -race grün). Vitest my-data 14/14.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Akzeptanz 3 nennt „sieben neue Einträge“, der Umfang listet sechs JSON-Einträge (`inbox`, `notifications`, `push`, `calendar`, `desk`, `counters`) plus PDFs; E-Mail hat ausdrücklich keine Datei. Umgesetzt sind die sechs aus der Liste; der Test prüft alle sechs plus PDFs.
- `SectionFile` hat zusätzlich `Ext` (".pdf"), damit `dataexport` keine Dateiart fest kennt; `Section` zusätzlich `AccountOnly`, damit „ohne Konto entfallen“ in `dataexport` selbst greift und testbar ist. Postfach ohne Mitglied: `Collect` liefert `nil` → kein Eintrag.
- Gelöschte Aufträge zählen zur Grenze (sonst Umgehung per DELETE); nur `failed` wird zurückgenommen. Reihenfolge der Prüfungen in `Start`: `409 exists` vor `429` vor `503`.
- Fehler eines Bereichs werden mit `section=<name>` und dem Fehlertext geloggt; die Fehler der Lesefunktionen enthalten keine IDs/Titel (Test `TestNothingPersonalInLogsFromSections`). Ein beschädigtes PDF loggt `openVerified` wie bisher mit der Dokument-ID (laut postfach.md erlaubt).
- Report-Texte der Bereiche stehen in der Go-Tabelle de/en (`section.*`, `sstatus.*`, `count.*`); ein Test prüft, dass kein Schlüssel ohne Text erscheint.
- Browserprüfung nicht ausgeführt (laut Spec nicht im Umfang, Testkern zeigt keine Kern-Seiten).

## Runde 2
Status: FERTIG
Commits: a957440 dataexport: clarify report base-data row, docs and wait text
Geändert:
- `docs/datenschutz/auskunft.md` – Statustabelle in zwei Tabellen (Module / Bereiche des Kerns) getrennt, plus Satz, warum die Grunddaten keinen eigenen Status haben und wie sich der API-Teil `core` dazu verhält.
- `core/internal/dataexport/report.go` – Übersichtszeile und Überschrift des Grunddatenteils heißen jetzt „Kern: Grunddaten (Konto, Mitgliedschaft, Prüfprotokoll)“ / „Core: basic data (account, membership, audit log)“, passend zu „Kern: Postfach“ usw.
- `core/internal/dataexport/sections_test.go` – prüft die neue Zeile samt „vollständig“/„complete“ in beiden Berichten (in einem Lauf, in dem der API-Teil `core` `files_incomplete` ist).
- `core/cmd/vos-core/dataexport_wiring.go` – Kommentar, warum die Postfach-Section nicht `AccountOnly` ist und stattdessen die MemberID prüft.
- `web/app/src/locales/{de,en}.json` – `dataExport.error.rateLimitedLater` sagt jetzt, dass es eine Wartezeit und kein Fehler ist und wann es wieder geht (24 Stunden nach der ersten der drei Anforderungen).
Prüfungen: ./scripts/check – grün
Review-Punkte:
- UX 2 (Statustabelle gemischt): behoben.
- UX 1 (Fallback-Text 429 ohne Retry-After): behoben (de+en).
- Code 1 („Kern“ doppeldeutig im Bericht): behoben über Umbenennung der Zeile.
- Code 2 (Postfach ohne AccountOnly): behoben über Kommentar.
- UI 1 und UI 2: reine Hinweise ohne Änderungsbedarf, nicht umgesetzt.
Hinweise für Reviewer: Kein Verhalten geändert, nur Texte, Kommentar, Doku und eine zusätzliche Test-Erwartung.
