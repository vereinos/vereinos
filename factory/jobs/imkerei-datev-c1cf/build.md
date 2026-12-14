## Runde 1
Status: FERTIG
Commits: 5338bad imkerei: DATEV booking batch (EXTF) of sales, 2026.11.18 (auf `git merge main`, Fast-Forward auf c16d860)

Geändert:
- `modules/imkerei/internal/datev/` (neu): `cp1252.go` eigene Windows-1252-Tabelle (ASCII, 0xA0–0xFF, 0x80–0x9F; Steuerzeichen, ungültiges UTF-8 und Fehlendes → `_`); `datev.go` Kopf (31 Felder), 125 Spaltenüberschriften, Schreiber (`;`, Text in `"` verdoppelt, leere Felder leer, Dezimalkomma, CRLF, kein BOM), Quellen als Kommentar bei den Konstanten; `sales.go` Verkäufe → Buchungen (je Verkauf und Satz, Storno `H` am Storno-Tag, `NONE` gezählt, andere Sätze → `RateError` mit Belegnummern, 0-€-Sätze ohne Buchung); Tests mit Golden-Datei `testdata/EXTF_Buchungsstapel_skr03.csv`.
- `internal/store/datev.go` (neu): `DatevSettings`/`PutDatevSettings`, Vorgaben je Rahmen, Rahmenwechsel setzt Konten zurück und nimmt `confirmed` zurück, Prüfungen (4 Ziffern, Erlöskonto ≠ Kasse/Bank, Berater 1001–9999999, Mandant 1–99999 → `SaleError` = 400).
- `internal/store/migrations/0019–0023_placeholder.sql` (`SELECT 1;`) und `0024_datev_settings.sql` (STRICT, CHECKs wie Spec).
- `internal/store/members.go`: Export `DatevSettings`, Erase-Liste um `datev_settings`.
- `internal/api/datev.go` (neu): `GET/PUT /api/sales/datev/settings`, `GET /api/sales/datev` (ein Kalenderjahr in `VOS_TIMEZONE`, `text/csv; charset=windows-1252`, Dateiname, `X-Imkerei-Skipped`, nosniff/CSP/no-store); `server.go` Routen vor `/api/sales/{id}`; `vos.go` `datevSettings` im Export und Verarbeitungsverzeichnis-Eintrag `datev_settings`.
- Tests: `api/datev_test.go` (Einstellungen, Datei, zwei Personen, 400er, Export/Erase/Records), `sales_test.go` (Rechte-Tabelle um die drei Routen), Golden-JSON von `/vos/export` (+`datevSettings`), `store_test.go`/`sales_test.go` (Migrationszahl 24), `mcptool_test.go` (Version).
- `module.json` 2026.11.18; `packaging/module-images.json` ohne imkerei (`pins_test.go` erwartet ihn nicht, unverändert).
- Oberfläche: `pages/sales/datev-settings.tsx` (neu, Abschnitt „DATEV“ in `settings.tsx`), `sale-list.tsx` (Link „DATEV-Export“ nur bei `commercial`, ohne Netz aus mit Grund, über Jahreswechsel Hinweis statt Link, Hinweis mit Anzahl der Verkäufe ohne Bezahlung im Zeitraum), `types/sales.ts`, `lib/api.ts`, `api/sales-hooks.ts`, `test/sales-server.ts`, `datev.test.tsx` (neu, 5 Tests); Locales de+en: nur neuer Block `sales.datev` (eine Einfügestelle je Datei).
- `web/e2e/flows/imkerei/verkauf.spec.ts`: gewerblich einschalten, Konten bestätigen, DATEV-Link und Datei (Status, Content-Type, Kopf) prüfen, zwei `vos.check`.
- `.gitattributes`: `modules/imkerei/internal/datev/testdata/*.csv -text` – sonst würde Git die CRLF der Golden-Datei in LF wandeln (wie bei `*.ics`).
- `modules/imkerei/README.md`: Abschnitt „DATEV-Export“ (Datei, Buchung, Storno, NONE, Sätze, Einstellungen, Kontentabelle mit Quellen, Format-Quellen), API-Tabelle, Bedienung, Datenarten.

Prüfungen:
- `./scripts/check` – rot, nur durch Zeitlimits unter Last: Die Maschine lief während des ganzen Baus mit Load 110–158 (parallele Fabrik-Jobs). Fünf volle Läufe; Go (gofmt, vet, alle Tests inkl. imkerei, fuzz), Signatur-Tests, Modul-Manifeste, i18n und shellcheck waren in jedem Lauf grün. Rot war jedes Mal nur `web` mit „Test timed out in 5000/15000ms“, in jedem Lauf in anderen, von diesem Job nicht berührten Dateien (Lauf 3: web/app domain-setup, admin-modules-manage; Lauf 4: imkerei batch.test.tsx i18n; Lauf 5: chat i18n/mute/search). `git diff main -- web/app web/ui web/topbar web/chat` ist leer.
- Dieselben Web-Tests einzeln, nacheinander mit `--maxWorkers=2`: typecheck grün; ui 72/72, topbar 158/158, chat 272/272, imkerei 2057/2057 (74 Dateien), app 2158/2158 (mit `--testTimeout=60000`; mit Standardlimit scheiterten unter Last 8 Tests von admin-groups, einzeln mit längerem Limit 13/13); e2e unit `# skipped 0`, `# cancelled 0`.
- `./scripts/browsercheck --flow imkerei/verkauf`: grün, Exit 0, 4/4 Projekte (360 px/Desktop, hell/dunkel, CSP, Konsole, axe; 14 axe-„ungeprüft“-Hinweise wie bisher). Der Ablauf deckt `/sales/list` mit DATEV-Link und die Einstellungen mit DATEV-Abschnitt ab.
- Bitte vor dem Merge `./scripts/check` auf einer ruhigen Maschine wiederholen.

Review-Punkte: – (Runde 1)

Belegt / Quellen (Format):
- DATEV-Entwicklerportal (developer.datev.de/datev/platform/en/dtvf, …/formate/header, …/schnittstellenvorgaben/dtvf) rendert nur mit JavaScript; WebFetch bekam leere Seiten. Deshalb an zwei offenen Umsetzungen geprüft:
  - Ruby-Gem `datev` (github.com/ledermann/datev): `booking_header.rb` EXTF/700/21/„Buchungsstapel“/**Formatversion 13**, `header.rb` **31 Kopffelder** mit Namen und Nummern, `booking.rb` **125 Spalten** (#1 Umsatz … #125 Abw. Skontokonto), `examples/EXTF_Buchungsstapel.csv` (31 Kopffelder, 125 Spalten, Überschriften ohne Anführungszeichen).
  - ERPNext version-13 `regional/germany/utils/datev/datev_constants.py` und `datev_csv.py`: derselbe 31-Felder-Kopf; Spaltennamen 1–120 so, wie DATEV sie schreibt („Beleginfo - Art 1“, „Generalumkehr (GU)“, „Datum Zuord. Steuerperiode“; ERPNext nutzt Formatversion 9 mit 120 Spalten).
  - Spalten 121–125 aus dem Gem; Nr. 121 heißt dort „Abrechnungsreferent“, ich schreibe „Abrechnungsreferenz“ (DATEV-Bezeichnung nach meiner Kenntnis; DATEV liest die Spalten nach Position, die Überschrift ist nicht maßgeblich). Nicht an der DATEV-Seite selbst belegt.
- Annahmen: Kopffeld 8 „Herkunft“ und 9 „Exportiert von“ leer (Gem-Beispiel füllt sie, Pflicht ist es laut Gem nicht; DATEV ersetzt Herkunft beim Import durch „SV“); Feld 27 SKR „03“/„04“ gesetzt (ERPNext tut das ebenso); Rechnungslegungszweck 0.

Belegt / Konten:
- SKR03 1000 Kasse, 1200 Bank, 8400 Erlöse 19 %: taxfix.de/ratgeber/unternehmen/skr-03 (per WebFetch gelesen). SKR04 1600/1800/4400: selbststaendigkeit.de/skr-04 (laut Spec bestätigt, nicht erneut gelesen).
- 8300 / 4300 „Erlöse 7 % USt“: NWB-Datenbank (Suchtreffer datenbank.nwb.de, beide Konten in Kontenrahmen-Tabellen); ecovis-kso.com (Umschlüsselung 2020 betraf 8300/4300 und 8400/4400). Keine Änderung 2026 gefunden.
- **0 % – Abweichung von der Spec:** Die Spec nennt 8195/4185. Laut Lexware-Hilfe „Änderungen des Kontenrahmens 2026“ (help.lexware.de/de-form/articles/590365, per WebFetch gelesen) gibt es ab 2026 das **neue Konto 8192 / 4184 „Steuerfreie Erlöse Kleinunternehmer nach § 19 Abs. 1 UStG“**; 8195/4185 heißt nun „… a. F.“ und gilt für Umsätze bis einschließlich 2025 (Auswahl nach Belegdatum). eurodata Update-Info 2.53 (Suchtreffer) nennt ebenso 8192 neu und 8195–8197 „a. F.“. Das Dokument „Kontenrahmenänderungen 2025/2026“ auf datev.de habe ich nicht im Volltext gesehen. Da es Verkäufe im Modul erst seit 2026 gibt (3e-i im November 2026), sind die Vorgaben **8192 (SKR03) / 4184 (SKR04)**; README und Kommentar nennen 8195/4185 als frühere Konten. Akzeptanzkriterium 5 erwartet 4185 – bitte im Review bestätigen oder auf 8195/4185 zurückdrehen (eine Zeile in `store/datev.go` plus Tests/Fake).

Hinweise für Reviewer:
- Rahmenwechsel: `PUT` mit anderem `chart` ignoriert gesendete Konten, setzt die Vorgaben und `confirmed=false`; die Oberfläche speichert beim Wechsel sofort (sonst sähe man alte Konten unter neuem Rahmen). Berater-/Mandantennummer: fehlend oder `null` = leer (PUT ersetzt), Konten fehlend = bleiben.
- „Hilfe-Text“: Es gibt keine Hilfeseite der Imkerei unter `docs/hilfe` (nur Kern-Seiten); erklärt wird in der Oberfläche (Einleitung des Abschnitts, Hinweis zum Rahmenwechsel, Vorgabe unter jedem Konto, Satz unter dem Link) und im README.
- Der Hinweis zu Verkäufen ohne Bezahlung auf `/sales/list` zählt die `NONE`-Belege der geladenen Liste (höchstens 1000); der Server zählt in `X-Imkerei-Skipped` alle. Stornos von Geschenken zählen mit (sie fehlen ebenfalls in der Datei).
- Zeitraum-Prüfung in `VOS_TIMEZONE`: `to=2026-12-31T23:30Z` ist in Berlin schon 2027 → 400 (getestet).
- Migrationen 0019–0023 sind Platzhalter `SELECT 1;` für parallele Jobs (W1–W6); beim Zusammenführen ersetzen deren Dateien die Platzhalter, `0024_datev_settings.sql` bleibt.
- `X-Imkerei-Skipped` wird nicht per CORS freigegeben (Download-Link, kein fetch der Oberfläche).

## Runde 2
Status: FERTIG
Commits: d5ff79c Merge branch 'main' into factory/imkerei-datev-c1cf (konfliktfrei; Platzhalter 0019–0023 bleiben, bis W1–W5 gemergt sind) · 817d937 imkerei: DATEV export asks before chart change, explains errors

Geändert:
- `web/imkerei/src/pages/sales/datev-settings.tsx`: Kontenrahmen-Wechsel über `ConfirmDialog` („Kontenrahmen auf SKR04 wechseln?“ – Konten werden auf die Vorgaben zurückgesetzt, Bestätigung entfällt, Berater-/Mandantennummer bleiben); bei ungespeicherten Kontoeingaben zusätzlich „gehen dabei verloren“; Abbrechen lässt Rahmen und Eingaben stehen. Hinweise zur Herkunft von Berater-/Mandantennummer.
- `web/imkerei/src/pages/sales/datev-export.tsx` (neu): Knopf „DATEV-Export“ lädt per fetch → Blob → Download (Dateiname aus `Content-Disposition`); Fehler als Satz (`400` mit `receipts` → Belegnummern und was zu tun ist; anderer `400` → Zeitraum; `0`/`403` → bestehende Verkaufs-Texte; sonst „später noch einmal“); nach dem Download „Die Datei ist heruntergeladen …“ und die Zahl der Verkäufe ohne Bezahlung aus `X-Imkerei-Skipped`; solange `confirmed=false` Hinweis mit Link „Konten in den Einstellungen prüfen“ (Download bleibt möglich). Ohne Netz deaktiviert mit Grund.
- `sale-list.tsx`: nutzt `DatevExport` (key = Zeitraum, neuer Zeitraum setzt Meldungen zurück); Zählung der Geschenke aus der geladenen Liste entfällt (behebt UI-2/UX-8, Grenze 1000).
- `settings.tsx`: Abschnitt „DATEV“ nur bei `commercial`.
- `lib/api.ts`: `requestFile` (GET einer Datei mit denselben Fehlern wie `request`, 401 → Anmeldung) und `saveFile`; `api/sales-hooks.ts`: `useDatevExport`.
- `locales/de.json`, `en.json` (`sales.datev`): Einleitung in einfachen Worten („Datei für dein Steuerbüro … frag dein Steuerbüro, ob sie passen“), „Automatikkonten“ und „Buchungsstapel“ aus den Oberflächentexten entfernt, Auswahlhilfe Kontenrahmen („Frag dort nach …; wenn das unklar ist: SKR03“), Dialog-, Hinweis- und Fehlertexte. Anrede „du“ wie im übrigen Modul (der Auftrag nannte „Ihr“ als Beispiel).
- `internal/api/datev.go`: `400` bei unbekanntem Steuersatz zusätzlich mit Liste `receipts` (für die Meldung der Oberfläche); Test prüft sie.
- Tests: `datev.test.tsx` (10 Tests: nur bei gewerblich, Download mit Dateiname/Inhalt/Zeitraum, Zähler aus Header, Hinweis ungeprüft mit Link, drei Fehlerfälle, ohne Netz, Abschnitt nur gewerblich + Hilfetexte, Wechsel mit Rückfrage/Abbrechen/ungespeicherte Eingaben/Bestätigen); Fake `test/sales-server.ts` liefert `GET /api/sales/datev`.
- `web/e2e/flows/imkerei/verkauf.spec.ts`: Download über den Knopf (`waitForEvent('download')`), Dateiname und Kopf der Datei, Meldung „heruntergeladen“; kein Ungeprüft-Hinweis nach Bestätigung.
- `modules/imkerei/README.md`: Bedienung (Rückfrage, Hinweis, fetch-Download, Fehler) und `receipts` in der 400-Antwort.

Spec-Abweichung (vom Code-Review akzeptiert): Akzeptanzkriterium 5 gilt mit **SKR04 1600/1800/4300/4400/4184** (SKR03 0 %: **8192**) statt 4185/8195 – Kontenrahmen 2026, 8195/4185 sind „a. F.“ für Umsätze bis 2025 (Belege siehe Runde 1).

Prüfungen:
- `./scripts/check` – **grün** (3. Lauf, Exit 0, „all checks passed“; Go, fuzz, Manifeste, i18n, shellcheck, typecheck, vitest ui 72 / topbar 158 / chat 272 / app 2191 / imkerei 2071, e2e unit 59, `# skipped 0`, `# fail 0`). Zwei frühere Läufe unter Load ~90–110 rot nur durch Last: `core/internal/dataexport` TestOnePerPersonAndExpiry (einzeln grün) bzw. 39 Zeitüberschreitungen in `web/app` admin-group/admin-modules(-update) (von diesem Job unberührt; mit `--testTimeout=60000` 2191/2191).
- `./scripts/browsercheck --flow imkerei/verkauf` – grün, Exit 0, 4/4 Projekte (360 px/Desktop, hell/dunkel, CSP, Konsole, axe; 12 axe-„ungeprüft“-Hinweise). Der Ablauf öffnet den Wechsel-Dialog nicht (nur Bestätigen der Konten); Dialog = vorhandener `ConfirmDialog`.

Review-Punkte:
- UX-1 [mittel] Rahmenwechsel ohne Rückfrage – behoben (Rückfrage statt „Rückgängig“: der Server setzt `confirmed` zurück und die Konten auf Vorgaben, ein Rückgängig müsste alte Konten und Bestätigung wiederherstellen; Rückfrage ist einfacher und vom Auftrag so verlangt). Ungespeicherte Eingaben: Dialog nennt den Verlust; Abbrechen behält sie; gültige Berater-/Mandantennummern werden mitgespeichert.
- UX-2 [mittel] Export bei ungeprüften Konten – behoben (Hinweis + Link zu den Einstellungen, Download nicht gesperrt).
- UX-3 [mittel] rohe Fehlerseite – behoben (fetch → Blob, Meldungen je Fehler, Belegnummern aus `receipts`).
- UX-4 [mittel] Fachjargon – behoben (Einleitung, Auswahlhilfe SKR03/SKR04, „Automatikkonten“/„Buchungsstapel“ aus den Oberflächentexten entfernt; „Kontenrahmen“ wird im Hinweis erklärt).
- UX-5 / UI-3 [niedrig] Abschnitt bei Hobby – behoben (nur bei gewerblich).
- UX-6 [niedrig] Herkunft Berater-/Mandantennummer – behoben (Hinweistexte).
- UX-8 / UI-2 [niedrig] Zähler aus der Liste (max. 1000) – behoben (Zahl aus `X-Imkerei-Skipped` nach dem Download).
- UI-1 [niedrig] Wechsel verwirft Eingaben – behoben (s. UX-1).
- UI-4 [niedrig] Fehler erst nach Speichern-Versuch – laut Review akzeptabel, unverändert.
- UX-7 [niedrig] Schnellwahl Vorjahr/dieses Jahr, Hinweis „keine Verkäufe im Zeitraum“ – nicht übernommen: neue Funktion (kein reiner Text), der Server meldet die Zahl der Buchungen nicht; Kandidat für das Backlog.
- UX-9 / Code-1 [niedrig] 0-%-Konto 8192/4184 – vom Code-Review akzeptiert, als Spec-Abweichung oben vermerkt.
- Code-2 [niedrig] Überschrift 121 – laut Review so lassen.

Hinweise für Reviewer:
- Der Export ist jetzt ein Knopf (kein Link mit `href`): Download per `requestFile` + `saveFile` (Blob-URL, sofort widerrufen). `X-Imkerei-Skipped` braucht kein CORS (gleicher Ursprung).
- `datevErrorText` übernimmt nie den Servertext, nur die Liste `receipts` (Belegnummern der eigenen Verkäufe).
- Der Hinweis „noch nicht geprüft“ erscheint erst, wenn die Einstellungen geladen sind (kein Flackern bei bestätigten Konten).

## Merge mit W1–W5
Status: FERTIG
Commits: 67a8ddd Merge branch 'main' into factory/imkerei-datev-c1cf
Konflikte und Auflösung:
- Migrationen: 0019–0023 von main (`0019_varroa`, `0020_offline_create`, `0021_tasks`, `0022_queens`, `0023_hive_moves`), die fünf Platzhalter gelöscht; `0024_datev_settings.sql` bleibt. `TestMigrations` erwartet 24, die übrigen Migrationstests prüfen weiter gegen `latest(t)`.
- `store/members.go`: `Export` hat `DatevSettings` neben `Queens`, `Tasks`, `TaskSettings`; `Export()` liest DATEV-Einstellungen und Königinnen nacheinander; `Erase` löscht `task_settings` (main) und `datev_settings` (Branch).
- `api/vos.go`: Export-JSON mit `datevSettings` und `tasks`/`taskSettings`/`queens`; Records `datev_settings`, `tasks`, `task_settings` alle erhalten.
- `api/vos_test.go`: Erwartung für unbekanntes Subject mit allen Feldern beider Seiten.
- `README.md`: Datenschutz-Tabelle mit `datev_settings`, `tasks`, `task_settings`.
- Golden-Dateien `testdata/vos-export*.json` per `go test ./modules/imkerei/internal/api/ -update` neu erzeugt.
- Automatisch und ohne Konflikt gemergt: `lib/api.ts`, Locales de/en (geprüft: keine doppelten Schlüssel), `.gitattributes`, `docs/datenschutz/imkerei.md`. Modulversion bleibt 2026.11.18 (beide Seiten gleich).
Prüfungen: ./scripts/check – grün (# skipped 0; vitest imkerei 2256, app 2238 ohne Timeouts, kein --testTimeout nötig); ./scripts/browsercheck --flow imkerei/verkauf – grün, 4/4.
Hinweise für Reviewer: Reihenfolge im Export-JSON ist `customers`, `datevSettings`, `tasks`, `taskSettings`, `queens`.
