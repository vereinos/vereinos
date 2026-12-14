## Runde 1
Status: FERTIG
Commits: 8cea2ea Bind module jobs to the publisher, install third parties via UI
Geändert:
- `core/internal/supervisor/jobs.go`: `jobRequest.Publisher`, Pflicht bei install/update (`validBinding`: `vereinos` oder `validPublisher`), bei allen anderen Aktionen 400 (über `bound()`, auch transport); `matches` vergleicht den Herausgeber → 409 `catalog_differs` mit Warn-Log `publisher=`; Sperre „install eines Dritten“ entfernt; Install setzt `installOptions.publisher` aus dem Eintrag; `servedEntry` liest state.json immer (bei Lesefehler nur VereinOS-Einträge).
- `core/internal/supervisor/catalog.go`: `servedOnSocket` = nicht installiert oder gleicher Herausgeber (Auswahl bleibt bei `mergePublishers`); Kommentare.
- `core/internal/supervisor/supervisor.go`: die zwei Herausgeber-Ablehnungen in `installFromManifest` tragen `publisher_differs` (CLI-Text/Exit-Code unverändert); Usage von `serve`.
- `core/internal/supervisor/codes.go`: Kommentar zu `publisher_differs`.
- Supervisor-Tests: `TestServeJobRefused` (fehlend/null/ungültig/`vereinos-x`/Pfad → 400, anderer Herausgeber → 409, publisher bei start/remove/backup/transport → 400), neuer `TestSocketInstallFromPublisher` (Akz. 2–4), neuer `TestRemoveWithBrokenState` (Akz. 5), `TestReadCatalogPublishers` angepasst (foo von acme jetzt über den Socket), Helfer `boundRequest`/`bind` senden `publisher`.
- `core/internal/modules/jobs.go`: `PublisherVereinOS`, eigene Kopie `validPublisher`, `CatalogModule.Publisher` (sonst Eintrag weg, Problem `publisher`), `JobRequest.Publisher`, `StartJob` sendet ihn bei install/update, `jobCodes` + `publisher_differs`.
- `core/internal/modules/manage.go`: `catalogJSON.publisher`; Body von install/update verlangt `publisher`; Audit-Details `publisher` bei install_requested/update_requested.
- Kern-Tests (`jobs_test`, `manage_test`, `provision_test`, `updates_test`, `cmd/vos-core/*`): Bodies und Fixtures mit publisher, neue Fälle für fehlenden/ungültigen Herausgeber, Durchreichen von `acme`, Audit-Details, Job-Code.
- `web/app/src/lib/modules.ts`: `isPublisher`, `CatalogModule.publisher`, `installModule(entry)`/`updateModule(entry, consent)` mit `publisher`, `JOB_CODES` + `publisher_differs`.
- `web/app/src/components/module-publisher.tsx` (neu): `PublisherInfo` (Herausgeber + Kennzeichen „Nicht von VereinOS“ mit Symbol, tertiary-container) und `ThirdPartyWarning` (error-container, Text + Symbol, nicht wegklickbar, Link auf Hilfe; kurz im Update-Dialog).
- `module-dialogs.tsx`, `module-update-dialog.tsx`, `pages/admin-modules.tsx`: Herausgeber in Katalogkarte, Update-Dialog und Karten installierter Module (aus dem Katalog-Eintrag); Warnung vor den Rechten; Ergebnis `publisher_differs` mit Hilfe-Link `#wechsel`.
- `help-link.tsx`: optionale `className` (Linkfarbe auf Containern); `lib/help.ts`: `module-anbieter`.
- `locales/de.json`, `en.json`: `modules.publisher.*`, `jobCodes.publisher_differs`, Einleitung „Modul hinzufügen“ (sagte „Diese Module gehören zu VereinOS“).
- vitest: `modules.test.ts`, `admin-modules-manage.test.tsx` (neuer Block „publisher of a module“), `admin-modules-update.test.tsx`.
- Browserabläufe `core/module-aktionen` (Karte mit acme, „Modul hinzufügen“ mit Warnhinweis, Hilfeseite) und `core/module-update` (acme-Update mit Kurzhinweis, `publisher_differs`).
- Doku: `docs/hilfe/{de,en}/module-anbieter.md` (neu, Abschnitte herausgeber/nicht-von-vereinos/vertrauen/wechsel), Verweis in `module.md` (im bestehenden Absatz, bleibt bei 60 Zeilen), `hilfe_test.go`; `docs/supervisor.md` (Feld `publisher`, Socket installiert Dritte, Restrisiko übernommener Kern an beiden Stellen, Satz „erst mit 20b-iii-b“ entfernt, Kern-Endpunkte/Audit), `docs/datenschutz/pruefprotokoll.md`, `docs/installation.md`, `docs/browserpruefung.md`.
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“; web mit `pnpm install` im Worktree). `./scripts/browsercheck --core --flow core/module-aktionen` grün (Exit 0, 4/4). `./scripts/browsercheck --core --flow core/module-update` grün (Exit 0, 4/4) nach einer Korrektur: Erster Lauf Exit 1, axe `target-size` am ⋮-Knopf der Imkerei-Karte in „Fehlgeschlagen consent_required“ (mobil) – die fixierte Leiste überdeckte ihn nach dem Scrollen (die zusätzliche Herausgeber-Zeile verschiebt die Karte); der Ablauf scrollt jetzt vor dem Check nach oben, wie in imkerei-bearbeiten-offline-ae6d. Hinweise (kein Befund): Hilfe-Links < 48 px mobil wie die bestehenden, axe-Kontrast „ungeprüft“ im Dialog.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Recht: unverändert `access.ModulesManage` (`core.modules.manage`) mit frischer Bestätigung.
- Der Kern prüft nur die Form von `publisher`; ob er zum Eintrag passt, prüft der Supervisor (er kennt die Herausgeber). Herausgebername nie als Pfad.
- `servedOnSocket` ist jetzt eine Absicherung hinter `mergePublishers`; bei unlesbarem state.json bietet `servedEntry` nur VereinOS-Einträge (wie `readCatalog`).
- Remove mit kaputtem state.json brauchte keine Codeänderung: `keepPublisher` scheitert vor `removeModuleDir`; der Test hält das fest.
- Im Installationsdialog stehen für Dritte Kennzeichen und Warnhinweis beide; die Karte installierter Module hat nur das Kennzeichen.
- Keine Migration, keine neue Abhängigkeit. `packaging/` und Update-/Rückweg-Code nicht angefasst.

## Runde 2
Status: FERTIG
Commits: b0cd9ec Treat unmarked kept data as vereinos when a third party installs; daf73ce Explain why the publisher mark is not an error colour
Geändert:
- `core/internal/supervisor/supervisor.go` (nur `installFromManifest` + zwei neue Helfer): Installation eines Dritten ohne `state.json` und ohne Markierung prüft nach dem Rootless-Check und vor dem Pull `hasUnmarkedData` (DB-Zugangsdaten in `secrets/<id>` oder Volume `vos-mod-<id>-data`/`vos-db-<id>` vorhanden) → `publisher_differs` „belongs to publisher vereinos … remove <id> --purge“ (`keptDataDiffers`, gleicher Text wie die bestehende Ablehnung). Sonst schreibt sie nach `checkOwnership` und vor dem Anlegen von Daten die Markierung des Dritten, damit ein gescheiterter Versuch (z. B. Postgres-Zugangsdaten schon angelegt) beim nächsten Versuch desselben Dritten nicht fälschlich als VereinOS-Daten gilt; Erfolg löscht sie wie bisher. Usage von `serve` an Satzgrenzen neu umbrochen.
- `core/internal/supervisor/publishers_test.go`: `TestUnmarkedKeptData` (Datenvolume / DB-Volume / Zugangsdaten → Exit 2, Text, kein Pull, keine Markierung; gescheiterter Versuch ohne Altdaten hinterlässt `acme`, nächster Versuch gelingt und löscht sie); `TestPublisherPatternCopies` (Kern-Regex in `core/internal/modules/jobs.go` und Web-Regex in `web/app/src/lib/modules.ts` müssen textgleich `publisherPattern` enthalten).
- `sshsig.go`, `core/internal/modules/jobs.go`, `web/app/src/lib/modules.ts`: Kommentar „Kopien gleich halten (TestPublisherPatternCopies)“.
- `web/app/src/pages/admin-modules.tsx`: Karte eines verwalteten Moduls zeigt bei geladenem Katalog ohne Eintrag „Herausgeber: steht nicht im Modulkatalog“ / „Publisher: not in the module catalog“ (`modules.publisher.unknown`); ohne geladenen Katalog wie bisher nichts. vitest-Fall dazu in `admin-modules-manage.test.tsx`.
- `web/app/src/components/module-publisher.tsx`: Kommentar, warum das Kennzeichen tertiary und die Warnung error ist (UX-Befund 2).
- `docs/supervisor.md`: Restrisiko-Absatz (Altdaten ohne Markierung zählen jetzt als `vereinos`, Markierung während der Installation eines Dritten), Schritt 3 der Installation, Dateiliste `secrets/<id>/publisher`.
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“, „✓ all checks passed“; Protokoll `WT/.cache/check-r2.log`).
Review-Punkte:
- security 1 (Altdaten ohne Markierung): behoben wie vorgeschlagen, mit Test. Die Hilfe `module-anbieter.md` (de/en) bleibt unverändert: Ihr Satz „bleiben an den bisherigen Herausgeber gebunden … Ohne diesen Schritt scheitert die Installation“ stimmt jetzt ohne Einschränkung.
- ux 1 (Karte ohne Katalogeintrag): neutraler Hinweis umgesetzt. Den Herausgeber aus dem installierten Zustand anzuzeigen ginge nur über eine neue Schnittstelle: Die Modulliste (`/v1/modules` des Supervisors bzw. Übersicht des Kerns) liefert keinen Herausgeber, und `GET /v1/catalog` hat für ein installiertes Modul nur Einträge seines eigenen Herausgebers – fehlt der, gibt es nichts zu zeigen. Daher nicht übernommen.
- ux 2 (zwei Signalfarben): als Absicht im Code kommentiert.
- code 1 (dreifache Regex): Kommentare an allen drei Stellen plus Konsistenztest `TestPublisherPatternCopies`.
- code 2 (Usage-Umbruch): behoben.
Hinweise für Reviewer:
- `hasUnmarkedData` fragt Docker (`ComposeProject` für die zwei Volume-Namen) erst nach dem Rootless-Check; ein Volume eines fremden Compose-Projekts zählt hier auch als Altdaten (`checkOwnership` hätte es ohnehin abgelehnt).
- Das Verzeichnis `secrets/<id>` allein zählt nicht als Altdaten, weil `installFromManifest` es bei postgres/Anmeldung schon vor der Prüfung anlegt; geprüft werden die Zugangsdaten-Dateien (`hasDBCredentials`).
- Eine früh geschriebene Markierung eines gescheiterten Dritten-Versuchs blockiert eine spätere VereinOS-Installation derselben ID mit `publisher_differs` bis `remove <id> --purge` (der funktioniert auch ohne Installation). Das ist gewollt: Der Container des Dritten kann schon Daten geschrieben haben. Vor `checkOwnership` und vor dem Pull wird nichts markiert.
- Nur Install-Pfad in `supervisor.go` angefasst; `update.go`, `backups.go`, `compose.go` unverändert (Parallel-Job rueckweg-schnappschuss-0668).
