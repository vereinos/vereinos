## Runde 1
Status: FERTIG
Commits:
- 63e35d7f finanzen: table test of the small business light of the current year
- 6f15dea5 finanzen: printable year overview, balances in CSV (F1d-ii)

Geändert:
- `modules/finanzen/internal/limits/current_test.go` (neu): Tabellentest `small_business_current` (19.999,99 / 20.000,00 / 25.000,00 / 25.000,01 / 100.000,00 / 100.000,01 €, `small_business=false`, 2028); eigener Commit **vor** dem Umbau, dort schon grün (AK 7).
- `modules/finanzen/internal/limits/limits.go`: eigener `switch` für `small_business_current` (rot > laufende Grenze, gelb mit Grund > Vorjahresgrenze, sonst `state(basis, Vorjahresgrenze)`), Kommentar mit dem Warum; `limits_test.go` unverändert.
- `modules/finanzen/internal/api/overview.go`: `lightsOf(o)` für JSON und Druck; `getOverviewPage`; gemeinsame `writePage` für Bericht und Übersicht (CSP, `no-referrer`, Content-Type).
- `modules/finanzen/internal/api/server.go`: nur die eine Route `GET /api/years/{year}/overview.html` (`finanzen.lesen`).
- `modules/finanzen/internal/printout/overview.go` (neu): `OverviewPage(o, lights)`, `html/template`, Deutsch; **alle deutschen Ampel-Wörter und -Sätze an einer Stelle** (`lightNames`, `stateWords`, `reasonNotes`, `redNotes`, `yellowNote` oben in der Datei); `sharePercent` (abgerundet, ohne Überlauf); `chainState` (auch vom Bericht genutzt).
- `modules/finanzen/internal/printout/report.go`: Paket-/CSP-Kommentare auf beide Seiten erweitert, Kettentext über `chainState`.
- `modules/finanzen/internal/printout/report.css`: Klassen `.light`, `.light-<state>` (Farbpunkt nur als Zusatz); Style-Hash ändert sich für beide Seiten.
- `modules/finanzen/internal/printout/csv.go`: Spalten `Anfangsbestand;Endbestand`, nur in `Konto` gefüllt.
- Tests: `printout/overview_test.go` (neu: Seite, Ampel-Tabellentest, Wörter vollständig, `sharePercent`), `printout/printout_test.go` (CSV 9 Spalten, negativer Endbestand, fehlender Anfangsbestand), `api/overview_test.go` (Route in Rechte-/Fehler- und Log-Test, neuer `TestOverviewPageRoute`, CSV-Zeilen mit Beständen).
- `modules/finanzen/module.json`: Version `2026.11.7`.
- `modules/finanzen/README.md`: eine Zeile zur Route, CSV-Spalten ergänzt.
- `docs/finanzen-verfahren.md`: Absatz „Jahresübersicht zum Drucken“, CSV-Satz ergänzt, Zeile im Änderungsverzeichnis.

Prüfungen: `./scripts/check` – grün („all checks passed“). Hinweis: web-Teil übersprungen, weil im Worktree kein `node_modules` (web/ ist nicht berührt). Einziger Go-Skip im Modul ist der vorhandene opt-in `TestImage` (`VOS_FINANZEN_IMAGE_TEST=1`), schon vor diesem Job.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- AK 4: `TestOverviewPageRoute` rendert `printout.OverviewPage` mit den Daten des Store und den `lights` aus dem JSON und vergleicht byte-genau mit der Route.
- Rot bei `small_business_prior` ist in der Spec nicht ausformuliert; ich nehme dort den freigegebenen R6-Satz „Steuerberatung hinzuziehen“ (in `redNotes`, leicht zu ändern). Der Rot-Satz für `small_business_current` wartet noch auf Bestätigung des Maintainers; er steht ebenfalls nur in `redNotes`.
- `no_limits` nennt das Jahr der Übersicht („Für 2028 …“), weil `limits_year` bei grau `nil` ist.
- Anteil: `basis / (limit/100)`, bei negativer Grundlage nach unten gerundet (floor), leer bei `limit < 100` und bei grau/aus.
- Die Farbpunkte verschwinden im Druck durch die vorhandene Regel `* { background: transparent !important }`; der Zustand steht immer als Wort da (schwarz-weiß lesbar), wie gefordert.
- Kopf trägt zusätzlich das Kästchen „Arbeitsstand“ (Klasse `.draft`, wie „Entwurf“ im Bericht).
- Konflikt mit F2a-i: `server.go` +1 Zeile, `README.md` eine neue Zeile und eine geänderte (CSV-Spalten), `module.json` Version 2026.11.7 (F2a-i hat 2026.11.6) – beim Merge die höhere nehmen.
