# Zustimmung zu geänderten Rechten beim Modul-Update, Abgleich im Kern (Module #20b-ii-b)

## Ziel
Seit 20b-ii-a bricht ein Update vor dem Pull mit `consent_required` ab, sobald die neue Version Rechte, `provides`, `egress`, `ingress` oder `image` ändert. Die Administration kann solche Updates heute gar nicht einspielen. Danach stimmt sie über die Kern-API genau der gezeigten Version und dem gezeigten `manifest_sha256` zu. Der Supervisor passt `compose.json` an, und der Kern übernimmt die neuen Rechte erst, nachdem das Update gelungen ist. Geänderte `database` und neu hinzukommende oder wegfallende Oberfläche bleiben abgelehnt.

## Umfang
- **Kern-API** `POST /api/v1/modules/{id}/update`: Der Body darf zusätzlich `"consent": [...]` enthalten. Erlaubt sind die Werte `image`, `ingress`, `permissions`, `provides` und `egress`, ohne Duplikate. Fehlt das Feld, ist das gleich `[]`. `database` ergibt synchron `409 update_unsupported`, ein unbekannter Wert ergibt `400 invalid_request`. Die Prüfung bleibt `manage(true, …)`, also `core.modules.manage` mit frischer Bestätigung. Annahme: Zustimmung und Auftrag sind **ein** Aufruf. Es gibt keine gespeicherte Zustimmung, die später ohne Bestätigung einen Auftrag auslöst.
- **Reihenfolge in `startJob` (update):**
  1. `module.update_requested` mit zusätzlichem Detail `consent` (sortiert, mit Komma getrennt).
  2. Bindung prüfen wie bisher (`CatalogManifest`, Version und Hash).
  3. Hat das Modul schon eine ausstehende Zeile: zuerst abgleichen (siehe unten). Bleibt sie danach stehen, kommt `409 busy`.
  4. Die Zeile wird gespeichert. Ist `consent` nicht leer, folgt der Eintrag `module.update_consented` (Details `via`, `version`, `manifest_sha256`, `changes`). Scheitert eines davon, kommt `500` und es gibt keinen Auftrag.
  5. `StartJob` mit `consent`. Bei einem Fehler wird die Zeile gelöscht. Danach wird `job_id` in der Zeile gesetzt.
- **Migration 0038** `module_update_consents`, **genutzt**:
  - Spalten: `module_id` (PK), `version`, `manifest_sha256`, `manifest` (die geprüften Bytes aus `CatalogManifest`), `changes`, `account_id`, `job_id`, `created_at`.
  - Jede vom Kern gestartete Aktualisierung bekommt eine Zeile, auch eine ohne Änderungen, die Zustimmung brauchen. So ziehen Version und Name im gespeicherten Client-Manifest mit.
- **Abgleich nach dem Update:** Es gibt eine Funktion `settleUpdate`. Sie läuft in `recordEnd` (Auftrag `update` mit passender `job_id`), beim Start des Kerns und bei `GET …/jobs`. Sie nutzt dafür jeweils `sup.Modules`/`sup.Jobs`.
  - Auftrag `succeeded` oder installierte Version == `version` der Zeile: `Provisioner.UpdateManifest(ctx, by=account_id, m)`. Danach wird die Zeile gelöscht. Scheitert das, bleibt die Zeile, es kommt ein Log mit Modul und Fehler, und beim nächsten Abgleich wird es erneut versucht.
  - Auftrag `failed` oder Zeile älter als 7 Tage: Die Zeile wird gelöscht, die Rechte bleiben unverändert, es gibt ein Log.
  - Rollback heißt also im Kern immer: nichts anwenden. Die Rechte werden erst **nach** dem Erfolg erweitert. Es gibt nie einen Zustand, in dem die alte Version schon die neuen Rechte hat.
- **Provisioner** (`core/internal/modules/handler.go`, `core/cmd/vos-core/modules_wiring.go`): neue Methode `UpdateManifest(ctx, by, m) error`.
  - Neue Funktion `oidc.SetManifestTx`: tauscht nur `manifest`. Secret-Hash und Redirect-URIs bleiben gleich. Sie prüft wie `SetClientTx`, also Validierung und `checkCountersFree`, und schreibt `oidc.client_set` mit denselben Details.
  - Danach `reload`. Ohne Client (Modul ohne Oberfläche) gibt es keinen Fehler. Der Upstream bleibt unverändert, `ingress.path` gilt über das Manifest.
- **Supervisor:**
  - `jobRequest.Consent []string`: nur bei `update` erlaubt, Werte aus fester Liste, sonst `400`. Der Wert geht in `updateOptions.consent`.
  - `updateModule` prüft unter der Sperre und vor dem Pull. Ändert sich `database` oder kommt `ingress` hinzu bzw. fällt weg, endet der Auftrag mit dem neuen Code `update_unsupported`. Ist die Menge `consentChanges` ≠ der Menge `consent`, endet er mit `consent_required`. Das gilt auch für Zustimmung zu etwas, das sich nicht ändert.
  - Der CLI-Befehl `update` übergibt nie `consent`. Er verhält sich also wie bisher.
  - `updatedCompose` setzt zusätzlich `Internal: !nm.Egress` am Netz `vos-mod-<id>` und den Weiterleitungsport des Relays auf `nm.Ingress.Port`. Die alte `compose.json` liegt wie bisher in `previous/`, ein Rollback stellt also auch Netz und Relay wieder her.
- **Kern-Client und Codes:** `JobRequest.Consent`, Code `update_unsupported` in Kern, Supervisor (`codes.go`) und `web/app/src/lib/modules.ts` (`JOB_CODES`) mit i18n-Text (de und en). Mehr Web gibt es in diesem Job nicht.
- **Doku:**
  - `docs/supervisor.md`: Update mit Zustimmung, Reihenfolge, Abgleich, abgelehnte Fälle.
  - `docs/datenschutz/pruefprotokoll.md`: `module.update_consented`, Detail `consent` bei `module.update_requested`.
  - Verzeichnis der Verarbeitungen bzw. Löschfristen: die Tabelle `module_update_consents`.

## Nicht im Umfang
- Oberfläche: Knopf „Aktualisieren“, Assistent mit Vergleich alt/neu, Hilfe (alles 20b-ii-c).
- Updates mit geänderter `database` oder mit hinzukommender bzw. wegfallender Oberfläche. Das bräuchte eine Datenmigration bzw. `Prepare`/neues Secret.
- Zustimmung im Terminal-Befehl `vos-supervisor update`.

## Akzeptanzkriterien
1. Supervisor-Tabellentest `updateModule` mit Fake-Docker:
   - Geänderte `permissions` mit `consent:["permissions"]` enden `succeeded`.
   - Ohne `consent`, mit zu wenig oder zu viel Zustimmung: `consent_required`, kein Pull.
   - Geänderte `database` sowie neue oder wegfallende `ingress` enden `update_unsupported` auch mit Zustimmung, ohne Pull.
2. Test `updatedCompose`: Wechselt `egress` von `false` auf `true`, kippt `internal` am Modulnetz. Ein geänderter `ingress.port` ändert das Ziel des Relays. Alles andere bleibt bytegleich (Golden-Vergleich der übrigen Felder). Schlägt `applyUpdate` fehl, steht danach wieder die alte `compose.json`.
3. Socket-Test: `consent` bei `install`/`start`, ein unbekannter Wert oder ein Duplikat geben `400`, ohne Auftrag.
4. Kern-Handler-Tests (Fake-Supervisor und Provisioner):
   - Ohne frische Bestätigung kommt 401/403, ohne Recht 403.
   - `consent:["database"]` gibt `409 update_unsupported` ohne `StartJob`.
   - Ein falscher Hash gibt `409 catalog_differs`, ohne Zeile und ohne `update_consented`.
   - Im Erfolgsfall ist die Reihenfolge der Einträge `update_requested` → `update_consented` → `job_started`. Die Zeile ist gespeichert, `UpdateManifest` ist noch **nicht** aufgerufen.
5. Abgleich:
   - Endet der Auftrag `succeeded`, wird `UpdateManifest` genau einmal mit dem gespeicherten Manifest aufgerufen, danach ist die Zeile weg.
   - Bei `failed` gibt es keinen Aufruf und die Zeile ist weg.
   - Scheitert `UpdateManifest`, bleibt die Zeile, und der nächste Abgleich holt es nach.
   - Neustart des Kerns (neuer Handler, gleiche DB) während des Auftrags: Der Abgleich beim Start bzw. bei `GET /jobs` wendet an, sobald die installierte Version passt.
   - Eine Zeile älter als 7 Tage wird gelöscht.
6. `oidc.SetManifestTx`-Test: Secret und Redirect-URIs bleiben, das Manifest ist neu, `oidc.client_set` ist geschrieben. Ein Zähler (`provides.counters`), den schon ein anderer Client hat, führt zum Fehler, und nichts wird geändert.
7. Ein zweites Update auf dasselbe Modul, während eine Zeile aussteht, die nicht abgeglichen werden kann, gibt `409 busy`.
8. `./scripts/check` ist grün, und die Migration 0038 läuft auf einer leeren DB und auf einer DB mit Stand 0037.

## Sicherheit & Datenschutz
- **Bindung:** Die Zustimmung gilt für (Modul, Version, `manifest_sha256`) und die Menge der Änderungen.
  - Der Kern speichert genau die geprüften Manifest-Bytes und wendet nur diese an.
  - Der Supervisor prüft unter der Sperre noch einmal Hash und Änderungsmenge.
  - Ein Katalog-Import dazwischen führt zu `catalog_differs`, nie zu einer anderen Version.
- **Rechte:** `core.modules.manage` mit frischer Bestätigung im selben Aufruf. Der Socket ist nur für den Kern erreichbar (SO_PEERCRED). Der Supervisor nimmt `consent` nur über den Socket an, nie über die CLI.
- **Reihenfolge:** Erst wenn das Update `succeeded` ist, bekommt das Modul im Kern die neuen Rechte. Bei Fehlschlag oder Rollback gilt das alte Manifest weiter. Werden Rechte entzogen, hat die neue Version bis zum Abgleich kurz noch die alten Rechte. Das sind höchstens die Rechte, die schon die vorige Version hatte, und das ist in `docs/supervisor.md` dokumentiert.
- **Personenbezug:**
  - `account_id` in `module_update_consents` ist personenbezogen. Zweck: Auslöser von `oidc.client_set` nach dem Update. Löschfrist: beim Abgleich, spätestens nach 7 Tagen.
  - Im Prüfprotokoll steht das Konto als Akteur (Art. 15). Die Details enthalten keine Personendaten.
  - Logs enthalten nur Modul, Version, Hash und Code.
- **Modulgrenzen:** nur `core/internal/{modules,oidc,store}`, `core/cmd/vos-core`, `core/internal/supervisor` und ein Code in `web/app`. Kein Modul ändert sich.

## Vorbild
YunoHost: Ein App-Upgrade übernimmt neue Berechtigungen erst nach erfolgreichem Upgrade-Skript, ein fehlgeschlagenes Upgrade lässt sie unverändert. Home Assistant Supervisor: Ändert ein Add-on-Update Rechte bzw. die Sicherheitsbewertung, wird das vor der Aktualisierung gezeigt. Die Rechte gelten nur für genau die gewählte Version.

## Später
- **20b-ii-c:** Knopf „Aktualisieren“ und Assistent mit Vergleich alt/neu, „Später“/„Jetzt nicht“, frischer Bestätigung und Fortschritt. Dazu eine Katalog-Angabe, welche Änderungen `update_unsupported` sind, damit die Oberfläche sie vorher erklärt.
- Vorprüfung von `SetManifestTx`, z. B. Zählerkonflikt, schon vor `StartJob`.
- Update mit neuer oder wegfallender Oberfläche (`Prepare`, neues Secret, `Unregister`) und mit geänderter `database`.
- Zustimmung im Terminal (Bestätigung je Aktion).
