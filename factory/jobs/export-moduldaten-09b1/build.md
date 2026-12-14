## Runde 1
Status: FERTIG
Commits: eaa516b clubexport: export module data through provides.exports
Geändert:
- `core/internal/manifest/manifest.go`, `exports_test.go`: `provides.exports` (`ExportKind`, `ExportColumn`, `ExportKeyPattern`, `Manifest.ExportKind`, `ColumnKeys`) mit Go-Prüfung (1–10 Arten, `kind` eindeutig, `right` ⊆ `provides.rights`, 1–40 Spalten mit eindeutigen Schlüsseln, Namen nur de/en mit 1–60 Zeichen, `preselected` ⊆ `columns`, mindestens eine, keine doppelt); Tests gegen Kern und Schema.
- `sdk/module.schema.json`: `provides.exports` für den Editor (was das Schema nicht kann, steht in der Beschreibung).
- `sdk/contracts/vos-club-export.v1.json`: neuer Vertrag; `vos-error.v1.json`: Code `invalid` ergänzt (für 400 bei unbekannter/doppelter Spalte).
- `sdk/vosconform/clubexport.go`(+Test): `ClubExport`, `MaxClubExportPage`, `ValidateClubExport(body, module, kind, columns)` (Größe, Schema, module/kind, Zellen je Zeile; Fehler ohne Werte).
- `sdk/vosconform/conformtest/clubexport.go`(+Test): optionaler Lauf `conformtest.ClubExport` (Seiten bis `next` null, `total`, kein Cursor doppelt, umgekehrte Spalten, eine Spalte, unbekanntes Subject, 400/404/405, mit `Raw` 401).
- `core/internal/modcall/clubexport.go`(+Test): `ClubExportPath`, `ClubExportTarget(kind, subject, columns, cursor)`, `MaxClubExportPage = 4 MiB`.
- `core/internal/clubexport/modules.go`(+`modules_test.go`): Modularten aus den Manifesten (`<modul>.<kind>`, Formate XLSX/CSV/JSON, Recht aus Manifest, `export.module`), Resolver, Seitenabruf mit Prüfung, Cursor-Schleife mit Grenzen (100 000 Zeilen, 200 Seiten, wiederholter Cursor), `moduleRow`, Blattname ≤ 31 Zeichen.
- `core/internal/clubexport/http.go`: Route `GET /{key}` und `/{key}/check` für Modularten (404 für Unbekanntes), `/kinds` mit Modularten aktiver Module nach den Kern-Arten (`module`, `name`, `column_names`, `personal`), Download: erste Seite → Prüfprotokoll → Streaming; 502 `module_unavailable` vor dem ersten Byte; Abbruch danach mit Grund im Log.
- `clubexport.go`, `write.go`, `wizard.go`, `desk.go`: Optionen `Modules`/`Caller`/`Subjects`, `Kind.Module`, Dispatch auf `moduleRows`, CSV lässt JSON-Zahlen ohne `'` (eine Zahl ist keine Formel), `WizardState.Validate(Resolver)`, Assistenten-Stand und Schreibtisch-Karte lösen über den Resolver auf (verschwundene Modulart ⇒ Stand gelöscht).
- `core/cmd/vos-core/clubexport_wiring.go`, `main.go`: `clubExportModules` (OIDC-Clients mit `provides.exports` + Ingress-Route = aktiv), `newModuleCaller` (eigener `modcall.Client` im `core`), Subjects = OIDC-Provider; Verdrahtungstest mit echtem Handler und Testmodul.
- `core/cmd/vos/export.go`, `main.go`(+Test): feste Liste `exportKinds` entfällt, Art aus `/kinds`; unbekannte Art nennt die verfügbaren (Exit 2).
- Doku: `docs/export.md` (Abschnitt Moduldaten, API, Prüfprotokoll, CLI, Technik, Später), `docs/datenschutz/export.md`, `docs/datenschutz/pruefprotokoll.md`, `docs/architektur.md` §4, `docs/cli.md`, `sdk/pflicht-endpunkte.md` (Vertrag, Fehler, Konformität).
Prüfungen: ./scripts/check – grün (inkl. web nach `pnpm install --frozen-lockfile`; Protokoll `.cache/check.log`)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Akzeptanzkriterien ↔ Tests: 1 `manifest/exports_test.go`; 2 `vosconform/clubexport_test.go`; 3 `TestModuleKindsList` + bestehende `TestKinds`; 4 `TestModuleDownloadRefusals` (Testmodul zählt Aufrufe = 0); 5 `TestModuleDownload` (3 Seiten, CSV/XLSX/JSON, Spalten, paarweises Subject, `modcall.Verify` + `vos_path` == RequestURI); 6 ebd. (`audited` 0 beim 1., 1 beim 2. Aufruf; Details ohne Subject/Werte); 7 `TestModuleUnavailable`, `TestModuleAbort` (Logs ohne Subject/Werte); 8 `TestModuleFormulas`; 9 `core/cmd/vos` `TestExportModuleKind` (Fake-Kern listet `imkerei.hives`); 10 `TestModuleWizard`; zusätzlich `TestClubExportModuleWiring` im echten Kern.
- „Circuit-Breaker von modcall“: `modcall` hat keinen (der Breaker sitzt im Ingress-Proxy, `ingress/breaker.go`). Es gelten Zeitlimit 30 s je Seite und die Seiten-/Zeilengrenzen; einen Breaker für Kern→Modul-Aufrufe habe ich nicht gebaut (wäre ein eigenes Thema für alle `/vos/*`-Aufrufe).
- Bei > 100 000 Zeilen bricht der Kern wie in der Spec erst beim Streamen ab, auch wenn `total` der ersten Seite das schon ankündigt.
- `vos-error.v1` bekam den Code `invalid` (additiv), weil die Spec `400 invalid` verlangt und der Fehlervertrag ihn bisher nicht kannte.
- Der Assistent (`GET/PUT /wizard`) verlangt weiter `core.members.read` oder `core.roles.read`; ein Konto nur mit Modulrecht kann per API/CLI exportieren, aber keinen Stand speichern – Oberfläche ist c-ii.
- Die Oberfläche (`web/app/src/lib/club-export.ts`) kennt nur die Kern-Arten und verwirft einen gespeicherten Stand mit Modulart; bewusst unverändert (c-ii).
- `clubimport` und der Mitglieder-Import sind unberührt; keine Migration.

## Runde 2 (Kleinkram)
Status: FERTIG
Commits: 0e4e870 clubexport: check module totals and extend write deadline
Geändert:
- `core/internal/clubexport/modules.go`: `checkFirst` (erste Seite ungültig bei `total > MaxModuleRows` ⇒ `too_many_rows`, `len(rows) > total` oder `next == null && len(rows) != total` ⇒ neuer Grund `wrong_total`); `moduleRows` bricht beim Streamen ab, sobald die Zeilen `total` der ersten Seite übersteigen (ersetzt die nun überflüssige Prüfung gegen `MaxModuleRows`, denn `total ≤ MaxModuleRows`), und ruft nach jeder weiteren Seite `req.onPage`.
- `core/internal/clubexport/http.go`: Prüfung der ersten Seite vor dem Prüfprotokoll (502 `module_unavailable`, kein Eintrag); `extendWrite` setzt per `http.ResponseController` die Write-Deadline nach der ersten und jeder weiteren Seite auf jetzt + `ModuleWriteStep` (30 s), höchstens `ModuleWriteMax` (10 min) nach Beginn; Handler-Felder `writeStep`/`writeMax` für Tests.
- `core/internal/clubexport/clubexport.go`: `Request.onPage`.
- `core/internal/clubexport/modules_test.go`: Testmodul kann `total` je Seite ersetzen und Antworten verzögern; `TestModuleUnavailable` um vier `total`-Fälle erweitert und prüft jetzt den Grund im Log; `TestModuleAbort` „mehr Zeilen als total der ersten Seite“ statt „über 100 000 Zeilen“ (die werden jetzt schon an der ersten Seite abgewiesen); neu `TestModuleWriteDeadline` mit echtem `httptest`-Server (Read-/WriteTimeout 300 ms, 6 Seiten à 100 ms): vollständig mit Verlängerung, abgebrochen mit Obergrenze 250 ms. Gegenprobe: ohne `SetWriteDeadline` schlägt der Fall „extended per page“ fehl.
- `core/internal/modcall/modcall.go`: zu lange Kommentarzeile umbrochen.
- `docs/export.md`: Prüfung von `total`, `count` als Obergrenze, neuer Absatz „Zeitlimits“ (30 s je Seite, **kein** Circuit-Breaker für Kern→Modul, Write-Frist je Seite +30 s bis 10 min).
- `docs/datenschutz/pruefprotokoll.md`, `sdk/pflicht-endpunkte.md`: `total`-Regeln und Obergrenze 10 min für Modulautoren.
- `docs/cli.md`: unbekannte und nicht erlaubte Art bekommen bewusst dieselbe Meldung.
Prüfungen: ./scripts/check – grün (Protokoll `.cache/check.log`)
Review-Punkte:
- Security 1 (`count` ungeprüft): behoben wie vorgeschlagen (erste Seite 502 ohne Eintrag, Abbruch beim Streamen über `total`).
- Security 2 / Spec-Abweichung Circuit-Breaker: in `docs/export.md` klargestellt (kein Breaker, 30 s je Seite); kein Backlog-Eintrag (laut Auftrag nicht angefasst).
- Security „Ressourcen“ (WriteTimeout 30 s beendet große Exporte): behoben per Write-Deadline je Seite, Obergrenze 10 min.
- Code 1 (Kommentarzeile `modcall.go`): behoben.
- Code 2 (eigener `modcall.Client`): nur zur Kenntnis, unverändert (Repo-Konvention).
- UX 1 (gleiche Meldung für unbekannt/nicht erlaubt): in `docs/cli.md` erklärt; Meldung selbst unverändert.
Hinweise für Reviewer:
- Ein Modul, dessen Daten sich zwischen den Seiten verkleinern, liefert weniger Zeilen als `total`; das bleibt erlaubt (nur „mehr als `total`“ bricht ab), `count` ist also Obergrenze, nicht exakt.
- `ReadTimeout` 30 s des Servers stört lange Downloads nicht (im Test mit 300 ms ReadTimeout geprüft); nur die Write-Deadline wird verlängert.
- Die Frist wird schon nach der ersten Seite verlängert, weil deren Abruf (bis 30 s) sonst die ganze Server-Frist aufbrauchen kann.
