## Runde 1
Status: FERTIG
Commits: b663565a finanzen: reserves over all years, after-audit mark and CSV (F6-iii) · d8ed61ce finanzen: links fit touch and print, drop failing E2E calls (F6-iii) · 9d4ac49d finanzen: year links of the reserve history 48 px wide (F6-iii)
(Basis: `git merge main` war „Bereits aktuell“ bei 4d120fce.)

Geändert:
- `modules/finanzen/internal/store/reserves.go`: `ReserveMove.AfterAudit` (`after_audit`) per `EXISTS` in `moveColumns` (gilt für Liste, Detail, Schreibantworten); `ReserveYearFigures` und `ReserveDetail.Years` lückenlos vom ersten bis zum letzten Bewegungsjahr, mit `checked`-Überlaufprüfung.
- `store/reserves_test.go`: `TestReserveAfterAudit` (Tabelle: ohne Vermerk, davor, danach, Gegeneintrag danach zur Bewegung davor, anderes Jahr; in Liste, Detail und Antwort von Record/Reverse), `TestReserveDetailYears` (drei Jahre mit Lücke, Auflösung, Gegeneintrag; Abgleich mit `YearReserves`; `years: []` ohne Bewegung).
- `printout/reserves.go`: Satz „Nach dem Prüfvermerk vom {TT.MM.JJJJ} wurden Bewegungen eingetragen.“ nach dem Satz „nicht Gegenstand der Kassenprüfung“; Tag = Tag von `audits.created_at` in Europe/Berlin.
- `printout/overview.go`: Abschnitt Rücklagen (`reservesOf` + `reportReservesHTML`) nach „Soll und Ist“ im Druck der Jahresübersicht.
- `printout/reservescsv.go` (neu): `ReservesCSV`/`ReservesCSVName` („ruecklagen-{year}.csv“), Format wie `OverviewCSV`; `printout/report.go`: `calc.add` mit Überlaufprüfung (Fehlertext jetzt „sum overflow“).
- `printout/*_test.go`, `testdata/overview_page.html`, `overview_budget.html` (vor der Änderung erzeugt: byte-gleich ohne Rücklage), `overview_reserves.html`; `report_reserves.html` unverändert (Bericht ohne späte Bewegung byte-gleich); `narrow_test.go` prüft die Jahresübersicht mit Rücklagen bei 360 px.
- `api/reserves.go`, `api/server.go`: Route `GET /api/years/{year}/reserves.csv` (`finanzen.lesen`, ohne `partial`); `api/reserves_test.go`: Rechte-Tabelle inkl. CSV und `404 year_not_found`, Logs/Prüfprotokoll beim Lesen (Detail, Liste, CSV, overview.html), `TestReservesCSVRoute` (Dateiname, keine Freitexte).
- `web/finanzen/src/pages/reserve.tsx` (neu): Verlaufsseite `/reserves/:id`, nur lesend; `components/reserve-moves.tsx` (neu; Bewegungen, Chip, Hinweise, `ScreenLink` aus `reserves.tsx` herausgelöst und geteilt), `components/reserve-figures.tsx` (neu; `Row`, `Figures`).
- `pages/reserves.tsx`: Name als Link auf `/reserves/{id}?year=…`, Knopf „Rücklagen als CSV“; `pages/overview.tsx`: Knopf „Rücklagen als CSV“ (über `useReserves`); `app.tsx` Route hinter `NotForSubCash`; `lib/nav.ts`: „Übersicht“ auch unter `/reserves/…` aktiv; `api/hooks.ts` `useReserve` (`gcTime: 0`), `lib/api.ts`, `types.ts`, `index.css` (Kommentar), `de.json`/`en.json`.
- Tests: `reserve.test.tsx` (neu), `reserves.test.tsx` (Import), `sub-cash.test.tsx` (`/reserves/res-1` gesperrt), `test/fake-server.ts` (Detail mit `years`, CSV, `after_audit`).
- E2E: `ruecklagen.spec.ts` (Verlauf öffnen, Jahr wechseln, CSV laden, Kennzeichen in Verlauf und Liste, Druck des Verlaufs, Jahresübersicht-Druck mit Abschnitt Rücklagen), `teilkasse-lesen.spec.ts` (Lea: Verlauf ohne Schreibknöpfe), `teilkasse.spec.ts` (Kai: `/reserves/:id` gesperrt).
- Doku: Hilfe de/en (`#verlauf`, `#nach-pruefung`, CSV/Druck/Rechte; je 60 Zeilen), `docs/hilfe/hilfe_test.go`, `docs/finanzen-verfahren.md` Abschnitt 15 + Änderungsverzeichnis, `modules/finanzen/README.md`, `module.json` → 2026.11.54.

Prüfungen: `./scripts/check` auf 9d4ac49d – grün („✓ all checks passed“, `# skipped 0`). `./scripts/browsercheck --module finanzen` auf 9d4ac49d – Exit 0, 92/92 grün (Bericht `.cache/browsercheck/20261201T081311Z/`). Zwei frühere Läufe waren rot und sind behoben: Name-Link sichtbar im Druck und < 48 px (jetzt `ScreenLink`: 48×48 px, auf Papier nur Text), Konsolen-403/404 durch absichtliche Fehlabrufe im E2E (entfernt; durch Go- und Vitest-Tests abgedeckt). Kein fremder Test an Zeitlimit gescheitert.

Fotos (relativ zu WT, Ordner `.cache/browsercheck/20261201T081311Z/screenshots/finanzen/ruecklagen/<projekt>/rucklagen/`):
- Verlaufsseite mobil hell/dunkel: `…/mobile-hell/rucklagen/07-rucklage-verlauf.png`, `…/mobile-dunkel/rucklagen/07-rucklage-verlauf.png`; Desktop: `…/desktop-hell/rucklagen/07-rucklage-verlauf.png`, `…/desktop-dunkel/rucklagen/07-rucklage-verlauf.png`
- Kennzeichen im Verlauf: `…/<projekt>/rucklagen/08-rucklage-verlauf-kennzeichen.png`; Druckansicht des Verlaufs: `09-rucklage-verlauf-druckansicht.png`
- Kennzeichen in der Liste: `…/<projekt>/rucklagen/10-rucklagen-kennzeichen.png` (z. B. `mobile-hell`)
- Druck der Jahresübersicht mit Rücklagen-Abschnitt: `11-arbeitsstand-mit-rucklagen.png`, `12-arbeitsstand-abschnitt-rucklagen.png`, Desktop-Druck `…/desktop-hell/rucklagen/13-arbeitsstand-mit-rucklagen-druck.png`

Review-Punkte: – (Runde 1)

Entscheidungen (nachträglich prüfen), wie in der Spec festgelegt und umgesetzt:
- Eigene Datei `reserves.csv` statt Erweiterung von `overview.csv`; `overview.csv` bleibt byte-gleich.
- Vermerk nach `recorded_at` (Zeitpunkt des Eintrags), nicht nach dem Beschlusstag.
- Vermerk als Feld `after_audit`, kein Hinweis-Code.
- Kassenbericht und Jahresübersicht nennen späte Bewegungen nur in einem Satz, ohne Einzelauflistung.
- Verlaufsseite nur zum Lesen; Schreiben bleibt in der Jahresliste.
- Wortlaut Kennzeichen: de „nach dem Prüfvermerk eingetragen“, en „recorded after the audit note“.
Eigene kleine Festlegungen (zum Nachprüfen):
- Datum im Satz „Prüfvermerk vom …“ = Tag von `audits.created_at` (Europe/Berlin), weil damit verglichen wird; nicht `audited_on`.
- Zeile „Summe“ der CSV hat in der Spalte „Bewegungen nach Prüfvermerk“ keinen Wert.
- Titel des Browser-Tabs auf der Verlaufsseite bleibt allgemein („Verlauf der Rücklage“), der Name (Freitext) steht nur in der Seite.
- Der Name-Link trägt `?year=` der Liste, damit „Rücklagen {Jahr}“ zum zuletzt gewählten Jahr zurückführt.

Hinweise für Reviewer:
- E2E-Kennzeichen: Die gemeinsame Test-Datenbank hat für das laufende Jahr keinen Prüfvermerk. Der Ablauf liest deshalb die echte Antwort mit `pageFetch` und liefert sie per `route.fulfill` mit `after_audit: true` an den Bewegungen dieser Rücklage aus (wie der bestehende Leer-Zustand); `route.fetch` wird nicht benutzt, keine Zeitlimits angehoben. Die echte Berechnung prüfen die Go-Tests.
- Teilkasse: E2E prüft nur, dass `/reserves/:id` ohne Abruf gesperrt ist; die `403` der neuen Routen prüft `TestReserveRights` (Abrufe aus dem Browser hätten Konsolen-Befunde erzeugt).
- `README.md`: die Zeile der Teilkassen-Rechtetabelle nannte die Rücklagen-Routen bisher nicht; ergänzt um `…/reserves`, `…/reserves.csv`, `/api/reserves…`, `/api/reserve-moves/…`.
- Konflikt-Stellen mit F8-ii (2026.11.53): Versionszeile oben in `README.md`, `module.json`, Änderungsverzeichnis (neue Zeile direkt nach 2026.11.52), eine Zeile in `api/server.go`.
- Chip am Handy: Hilfe-Icon (48 px) bricht unter den Chip um, siehe Foto 10.

## Runde 2
Status: FERTIG
Commits: 08647467 Merge branch 'main' into factory/finanzen-f6-iii-ruecklagen-jahre-b8c5 (ohne Konflikt; F8-ii war nicht dabei, Version bleibt 2026.11.54) · 3c540e12 finanzen: audit day in report, history help page, chip layout (F6-iii)

Geändert:
- `printout/reserves.go`: Satz „Nach dem Prüfvermerk vom …“ nennt jetzt `audited_on` (Prüftag, Datum auf dem Prüfvermerk); spät bleibt `recorded_at > audits.created_at`.
- `printout/reserves_test.go`, `testdata/overview_reserves.html`: Testfall mit Prüftag 10.03.2027 und Vermerk gespeichert 11.03.2027 00:30 (Berlin) → Satz nennt 10.03.2027.
- `store/reserves_test.go`: Zeile „gleicher Zeitpunkt“ (Bewegung bei stehender Uhr direkt nach dem Vermerk, `recorded_at == created_at`) → nicht `after_audit`.
- `docs/hilfe/{de,en}/finanzen-ruecklagen-verlauf.md` (neu, je 28 Zeilen): Abschnitte `#verlauf` (als Aufzählung) und `#nach-pruefung` (kein Fehler, Prüfung hat die Bewegung nicht gesehen, Eintragen zählt statt Beschlusstag mit Beispiel, was zu tun ist: Kassenprüfer informieren bzw. bei der nächsten Prüfung vorlegen; Datum im Satz = Prüftag).
- `docs/hilfe/{de,en}/finanzen-ruecklagen.md` (je 58 Zeilen): `#verlauf`/`#nach-pruefung` ausgelagert; Kassenbericht/CSV als Aufzählung, mit „Datei ist immer deutsch“ und „Zeile Summe bleibt in der Spalte leer“; Verweis auf die neue Seite.
- `docs/hilfe/hilfe_test.go`: Pflichtabschnitte und Titelliste um die neue Seite.
- `web/finanzen/src/lib/help.ts` `RESERVE_HISTORY_HELP`; `pages/reserve.tsx` (Kopf-Hilfe auf neue Seite, sichtbares Label „Stand 31.12.“ / „State on 31 December“ über dem großen Betrag der Jahreskarte, vorhandener i18n-Schlüssel `reserves.figures.closing`); `components/reserve-moves.tsx` (Chip `min-w-0 shrink` in `flex-nowrap`, Hilfe-Symbol `shrink-0` daneben, 48 px bleibt).
- `reserve.test.tsx`: Label der Jahreskarte, Hilfe-Links auf beiden Seiten, ≤ 60 Zeilen je Seite.
- E2E `ruecklagen.spec.ts`: Hilfe-Erwartungen auf neue Seite; vor Foto 08 `scrollIntoView({ block: 'center' })` auf das Kennzeichen (`scrollIntoViewIfNeeded` hatte das Kennzeichen am Handy nicht ins Bild gebracht).
- `docs/finanzen-verfahren.md` Abschnitt 15 (Prüftag, gleicher Zeitpunkt nicht spät), `modules/finanzen/README.md` (Hilfeseiten, Prüftag, Label).

Prüfungen: `./scripts/check` auf 3c540e12 – grün („✓ all checks passed“, `# skipped 0`). `./scripts/browsercheck --module finanzen` auf 3c540e12 – Exit 0, 92/92 grün (`.cache/browsercheck/20261201T083804Z/`). Kein fremder Test an Zeitlimit gescheitert.

Fotos (relativ zu WT, Ordner `.cache/browsercheck/20261201T083804Z/screenshots/finanzen/ruecklagen/<projekt>/rucklagen/`):
- 08 Verlauf mit Kennzeichen: `…/mobile-hell/rucklagen/08-rucklage-verlauf-kennzeichen.png`, `…/mobile-dunkel/…/08-…`, `…/desktop-hell/…/08-…`
- 10 Liste mit Kennzeichen: `…/mobile-hell/rucklagen/10-rucklagen-kennzeichen.png`, `…/mobile-dunkel/…/10-…`, `…/desktop-hell/…/10-…`

Review-Punkte:
- UX 1 (Datum im Satz): behoben nach Entscheidung des Orchestrators – Prüftag `audited_on`.
- UX 2 (Hilfe `#nach-pruefung`): behoben, eigene Seite `finanzen-ruecklagen-verlauf`.
- UX 3 / UI 1 / Code 4 (Hilfe-Symbol unter dem Chip): behoben, Symbol steht neben dem zweizeiligen Chip (Fotos 08/10).
- UX 4 (Label am Jahresstand): behoben.
- UX 7 (CSV deutsch, Summenzeile leer): behoben in `#drucken`.
- UX 8 / Code 3 (dichte Absätze): behoben, Aufzählungen und zweite Seite statt höherer Zeilengrenze.
- UI 3 (Foto 08 ohne Chip): behoben.
- Code 1 (gleicher Zeitpunkt): behoben.
- Code 2 (E2E per `route.fulfill`): unverändert, vom Review als vertretbar festgehalten.
- UX 6 (Foto mit dem Satz im Druck): nicht ergänzt; der Satz ist durch Golden-Tests abgedeckt, die gemeinsame E2E-Datenbank hat keinen Prüfvermerk im laufenden Jahr.

Entscheidungen zur Nachprüfung (Änderung gegenüber Runde 1):
- Datum im Satz „Nach dem Prüfvermerk vom …“ = `audited_on` (Prüftag, wie auf dem Prüfvermerk), entschieden vom Orchestrator; ob eine Bewegung spät ist, richtet sich weiter nach `recorded_at > audits.created_at` (strikt).
- Hilfe zum Verlauf und zum Kennzeichen auf eigener Seite `finanzen-ruecklagen-verlauf` (wie `imkerei-wanderung`), statt die Zeilengrenze anzuheben.

Offen für später:
- Pfeil/Unterstreichung am Namens-Link und an den Jahres-Links (UX 5, UI 2).
- en „move“ für „Bewegung“ (UX 9) – ggf. „entry“/„transaction“.
- Fachsprache „Frei (§ 62 Abs. 1 Nr. 3 AO)“ im Druck ohne Erklärung (UX 6).

Hinweise für Reviewer:
- Die Hilfe-Links von Verlaufsseite und Chip zeigen jetzt auf `/hilfe/finanzen-ruecklagen-verlauf#…`; `#drucken` bleibt auf `finanzen-ruecklagen`.
- Beispiel in der Hilfe: Beschluss 15.02., Vermerk gespeichert 20.02., eingetragen 01.03. → gekennzeichnet.

## Merge mit main
Status: FERTIG
Commits: 98d4efbc Merge branch 'main' into factory/finanzen-f6-iii-ruecklagen-jahre-b8c5
Konflikte (nur Versions- und Doku-Pflege, main brachte F8-ii 2026.11.53 mit Migration 0020):
- `modules/finanzen/module.json`: Version bleibt 2026.11.54.
- `docs/finanzen-verfahren.md`: Änderungsverzeichnis mit beiden Zeilen, 2026.11.53 (F8-ii) vor 2026.11.54 (F6-iii).
- `modules/finanzen/README.md`: Stand 2026.11.54 mit Abschnitten F6-iii, F8-ii, dann der bisherige Verlauf ab F8-i.
Ohne Textkonflikt geprüft: kein Test schreibt Version oder README-Stand fest; Routentabelle in `server.go` enthält Rücklagen- (F6-iii) und Eingangskorb-Routen (F8-ii) nebeneinander; `/vos/records`-Test (TestRecordsDocumented) grün. Fachlich nichts geändert.
Prüfungen auf dem committeten Stand: ./scripts/check – grün („✓ all checks passed“, `# skipped 0`); ./scripts/browsercheck --module finanzen – exit 0 (Bericht .cache/browsercheck/20261201T085229Z, Hinweise: axe ungeprüft 59).
