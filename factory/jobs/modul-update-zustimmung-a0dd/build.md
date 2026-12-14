## Runde 1
Status: FERTIG
Commits: c884e9e Bind module jobs to catalog version and manifest hash, add update
Geändert:
- `core/internal/supervisor/catalog.go`: `servedManifest`/`manifestSHA256`, `CatalogModule` mit `manifest_sha256`, `installed_version`, `update_available`, `consent`; `catalogModules` bekommt `noPull`, `updateOffer` liest die gespeicherte `module.json` wie `updateModule` (unlesbar → Log mit ID, `update_available=false`).
- `core/internal/supervisor/jobs.go`: `ActionUpdate`; `jobRequest.Version/ManifestSHA256` (Pflicht bei install/update, sonst verboten, auch bei transport/start/stop/backup); `boundEntry` → `404 not_in_catalog` bzw. synchron `409 catalog_differs` ohne Auftrag (Log: Modul, Aktion, Version, Hash); `updateJob` (lockInstalled mit refuseWhileUpdating → `updateModule`); `timeoutOf` gibt update `backupAllTimeout`; `GET /v1/catalog/{id}` schreibt die Manifest-Bytes jetzt von Hand (siehe Hinweise).
- `core/internal/supervisor/update.go`: `updateOptions.manifestSHA256`, zweite Prüfung unter der Sperre (`CodeCatalogDiffers`), geänderte Zustimmungsfelder jetzt mit `CodeConsentRequired` (CLI-Text unverändert).
- `core/internal/supervisor/transport.go`: transport lehnt `version`/`manifest_sha256` auf oberster Ebene ab (bleibt bei version je Update).
- `core/internal/modules/jobs.go`: `ActionUpdate`, `ErrCatalogDiffers`, `ManifestSHA256`, `JobRequest.Version/ManifestSHA256` (nur bei install/update gesendet), 409 `catalog_differs` → `ErrCatalogDiffers`, Katalogfelder streng geprüft (Hash-Format, `installed` ⇔ `installed_version`, `update_available` nur installiert, `consent` aus fester Liste, ohne Duplikate, leer ohne Installation); `CatalogManifest` liefert zusätzlich den Hash der empfangenen Bytes.
- `core/internal/modules/manage.go`, `handler.go`: `POST …/install` und neues `POST …/update` mit strengem Body `{"version","manifest_sha256"}` (`manage(true,…)`), `startJob` vergleicht Version+Hash aus `CatalogManifest` vor `Prepare`/`Register`/`StartJob`, `module.update_requested` mit `via`, `version`, `manifest_sha256`; Katalog reicht die vier Felder durch.
- Tests: `update_job_test.go` (neu: Akz. 1, 3, 4, Hash-only-Änderung, busy), Refusal-Tabelle in `jobs_test.go` (Akz. 2), `manage_test.go` (Akz. 5: `TestManageBindsToCatalog`, `TestManageUpdate`, Body-Fälle, Rechte über `manageRequests`), `jobs_test.go`/`provision_test.go` im Kern, vos-core-Fake serviert Manifest-Bytes unverändert; bestehende Socket-Tests binden Install per `served.bind`.
- `web/app/src/lib/modules.ts`: `installModule(id, version, manifestSha256)`, `CatalogModule` mit neuen Feldern, `'update'` in `JOB_ACTIONS`, `catalog_differs`/`consent_required` in `JOB_CODES`.
- `web/app/src/pages/admin-modules.tsx`, `components/module-dialogs.tsx`: Hinzufügen und „Einrichten“ senden Version und Hash des angezeigten Eintrags; nach `catalog_differs` wird der Katalog neu geladen und `modules.errors.catalog_differs` gezeigt; `DONE.update`.
- `locales/de.json`, `en.json`: `modules.errors.catalog_differs`, `modules.jobCodes.catalog_differs|consent_required`, `modules.job.update|updated|updateFailed`.
- Web-Tests: `admin-modules-manage.test.tsx` (Body von install/„Einrichten“, Neuladen nach `catalog_differs` in Dialog und Karte, `toJob` mit `update`, `toCatalog`-Prüfungen, Übersetzungen für update), `modules.test.ts` (installModule-Body), Fixture in `admin-modules.test.tsx` und `web/e2e/flows/core/module-aktionen.spec.ts`.
- `docs/supervisor.md`: Katalogfelder, Bindung, `update`-Body und -Ablauf, Timeout, Kern-Endpunkte `/install` (Body) und `/update`, Prüfprotokoll. `docs/installation.md` enthält keinen Install-Aufruf, unverändert.

Prüfungen: ./scripts/check – grün (Exit 0, `# skipped 0`). Der erste Lauf scheiterte einmal an `admin-terminal.test.tsx` („no intro“, Zeitproblem unter Last, von dieser Änderung nicht berührt); allein dreimal grün, zweiter Gesamtlauf grün.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Hash über die gelieferten Bytes, nicht wörtlich `entry.raw`:** `writeStatusJSON` mit `json.RawMessage` kompaktiert (und HTML-escaped) das Manifest; der Kern hätte also andere Bytes gesehen als gehasht. `GET /v1/catalog/{id}` schreibt deshalb `{"manifest":` + `bytes.TrimSpace(entry.raw)` + `}` von Hand, und `manifestSHA256` hasht genau diese Bytes (`servedManifest`). Der führende/abschließende Leerraum muss weg, weil ein JSON-Decoder (`RawMessage` im Kern) ihn nicht mitliefert. Damit gilt die Spec-Aussage „genau die Bytes, die GET /v1/catalog/{id} als manifest liefert“; Akz. 1 prüft das und dass das ausgelieferte Manifest byte-gleich dem Katalog ist.
- Der Kern prüft Version+Hash bei install **und** update immer (auch ohne Provisioner), nach dem `*_requested`-Eintrag wie bisher bei `not_in_catalog`; bei Abweichung kein `Prepare`, kein `StartJob`.
- „Einrichten“ ohne geladenen Katalog: wie bisher gar nicht angeboten (nur Hilfelink), das erfüllt „deaktiviert“. Nach `catalog_differs` bleibt der alte Eintrag bis zur Antwort sichtbar, damit der Fehlertext an der Karte stehen bleibt; ein erneuter Klick in dieser Zeit ergäbe nur wieder `409`.
- Supervisor-Test „Unterschieben nach create“: ohne Hook zwischen `create` und Arbeit wird `updateJob` direkt mit der alten Bindung nach dem Import aufgerufen (gleicher Code-Pfad wie die Arbeit des Auftrags).
- `TRANSPORT_CODES` enthält `catalog_differs`/`consent_required` jetzt doppelt (aus `JOB_CODES` und `TRANSPORT_ONLY_CODES`); harmlos, die Transportseite nimmt weiter ihre eigenen Texte.
- Fehlercode-Reihenfolge Supervisor-update: `invalid_request` für Fremdfelder vor `invalid_module`; install behält seine bisherige Reihenfolge, die Bindung wird davor geprüft.

## Runde 2
Status: FERTIG
Commits: b2ac72c Keep catalog list and focus on catalog_differs, audit install binding
Geändert:
- `web/app/src/components/module-dialogs.tsx`: Nach `catalog_differs` liest `install` den Katalog selbst neu (`reloadCatalog`), ohne `load` auf `loading` zu setzen; Liste und Knopf bleiben im DOM, der Knopf zeigt „Wird geprüft …“, alle Knöpfe sind `aria-disabled` und `inFlight` sperrt weitere Klicks, bis die Antwort da ist. Ist der Eintrag danach nicht mehr installierbar, bekommt die Fehlermeldung (`tabIndex=-1`) den Fokus. Die Fehlermeldung hat eine ID und beschreibt per `aria-describedby` den Knopf des Eintrags, der sie ausgelöst hat. Das Nachladen bricht ab, wenn der Dialog schließt. Der Zähler `attempt` ist weg.
- `web/app/src/pages/admin-modules.tsx`: `setUp` lädt nach `catalog_differs` den Katalog, bevor der Fehler an die Karte geht. So bleibt „Einrichten“ während des Nachladens `aria-disabled` und zeigt „Wird geprüft …“ (`Checking`, wie im Dialog). Schlägt das Nachladen fehl, bleibt der alte Eintrag stehen, und der Text sagt, dass man es noch einmal versuchen soll. Die Fehlermeldung ist per `aria-describedby` mit „Einrichten“ verknüpft. `catalogAttempt` ist entfallen.
- `web/app/src/pages/admin-modules-manage.test.tsx`: Der Dialogtest hält die neue Katalogantwort zurück. Er prüft, dass die Liste bleibt, kein Ladehinweis erscheint, der Knopf wartet, ein zweiter Klick nichts sendet und der Fokus vor und nach der Antwort auf dem Knopf liegt. Dazu prüft er `aria-describedby`. Neuer Test: Ist der Eintrag weg, liegt der Fokus auf der Fehlermeldung. Der Test für „Einrichten“ prüft analog die Wartezeit, dass kein Doppelversand passiert, und `aria-describedby`.
- `core/internal/supervisor/catalog.go`: `readCatalogEntry` lehnt eine `module.json` ab, die nicht genau ein JSON-Wert ist (`json.Valid`). Der Log-Grund lautet dann `not a single JSON value`.
- `core/internal/supervisor/catalog_test.go`: `TestReadCatalogEntryRefusesTrailingData` mit einer Tabelle für gültig, Leerraum dahinter, angehängtes `, "manifest": {…}`, zweiter Wert, Müll dahinter und kein JSON.
- `core/internal/modules/manage.go`: `module.install_requested` speichert jetzt `version` und `manifest_sha256` (neben `via` und `purge`).
- `core/internal/modules/manage_test.go`: Die Details von `install_requested` werden vollständig verglichen.
- `docs/datenschutz/pruefprotokoll.md`, `docs/supervisor.md`: Details von `install_requested` ergänzt. Bei den Katalogbedingungen steht jetzt „genau ein JSON-Wert“.

Prüfungen: ./scripts/check – grün (Exit 0, `# skipped 0`, Log in `.cache/check-r2.log`).

Review-Punkte:
- ui [hoch] Liste und Fokus bei `catalog_differs` im Dialog: behoben, mit Fokustest.
- ui [niedrig] `aria-describedby` zur Fehlermeldung: behoben für den Dialog und „Einrichten“ in der Modulübersicht.
- ux [niedrig] Knopf während des Nachladens gesperrt: behoben für den Dialog und „Einrichten“ (`aria-disabled`, „Wird geprüft …“, kein zweiter Auftrag).
- security [niedrig] Paket-Manifest mit Daten nach dem ersten JSON-Wert: behoben, mit Test.
- security [niedrig] `install_requested` mit `version`/`manifest_sha256`: behoben, Test und Doku angepasst.
- code [niedrig] 1 (Kommentar `catalogModules`): Das Review sah keinen Handlungsbedarf, deshalb unverändert.
- code [niedrig] 2: durch den ui-Punkt erledigt.
- ux [niedrig] 1 (Update-Texte in ii-c im echten Ablauf lesen): Merkposten für ii-c. Die Texte sind jetzt nicht erreichbar, deshalb unverändert.

Hinweise für Reviewer:
- Der Hinweis zu „Einrichten“ in Runde 1 („alter Eintrag bleibt bis zur Antwort sichtbar …, ein erneuter Klick ergäbe nur wieder 409“) gilt nicht mehr. Der Knopf wartet jetzt, bis der Katalog neu gelesen ist.
- Die Fehlermeldung erscheint im Dialog sofort und vor dem Nachladen in der Live-Region. Auf der Karte erscheint sie erst nach dem Nachladen, weil `SignInMissing` den Fehler erst nach dem Ende von `onSetUp` setzt. In beiden Fällen sagt der Text, dass die Angaben neu geladen sind.
- `json.Valid` lässt Leerraum nach dem Wert zu. `servedManifest` schneidet ihn wie bisher ab, der Hash bleibt deshalb gleich.

## Runde 3
Status: FERTIG
Commits: eb02636 Keep the "Set up" error and focus it when the button goes away
Geändert:
- `web/app/src/pages/admin-modules.tsx` (`SignInMissing`): Der Fehlerbereich `data-set-up-error` steht jetzt außerhalb des `onSetUp`-Zweigs und wird immer gerendert (leer per `empty:hidden` unsichtbar). Er hat `ref` und `tabIndex={-1}`. Ein Effekt legt den Fokus darauf, sobald ein Fehler da ist und „Einrichten“ fehlt (`onSetUp` undefiniert). Das passiert, wenn der Eintrag nach `catalog_differs` den Katalog verlassen hat oder `ingress` verloren hat. Der lokale Fehlerzustand bleibt erhalten, weil `SignInMissing` dabei eingehängt bleibt; nur der Zweig wechselt auf den Hilfelink.
- `web/app/src/pages/admin-modules-manage.test.tsx`: Neuer Test „keeps the error of "Set up" and moves the focus to it when the entry left the catalog meanwhile“, das Gegenstück zum Dialogtest. Ohne die Änderung schlägt er fehl, weil das Fehler-Div fehlt.

Prüfungen: ./scripts/check – grün (Exit 0, `# skipped 0`, Log in `.cache/check-r3.log`).

Review-Punkte:
- ui [mittel] Fehlermeldung und Fokus von „Einrichten“, wenn der Eintrag nach dem Nachladen verschwindet: behoben, mit Test.
- code, security: Urteil OK ohne Befunde, die eine Änderung verlangen.

Hinweise für Reviewer:
- Der Fokus springt nur, wenn ein Fehler gesetzt ist **und** „Einrichten“ fehlt. Solange der Knopf bleibt, bleibt der Fokus wie bisher auf ihm (Test „reads the catalog again …“ unverändert grün).
- Im Zweig mit Knopf steht der Fehler weiter direkt unter „Einrichten“; ohne Knopf steht er unter dem Hilfelink.
