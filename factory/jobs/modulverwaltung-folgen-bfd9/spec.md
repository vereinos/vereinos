# Modulverwaltung: Folgen und Meldung bei fehlendem Image

## Ziel
Bei der VM-Abnahme hieß es nach einem Install, der Vorstand solle die Internetverbindung prüfen. Tatsächlich gab es die Modul-Version nicht (`manifest unknown`). Wer Module verwaltet, bekommt jetzt die passende Meldung. Dazu kommen drei kleine Folgen aus den Reviews der Modulverwaltung: Die Auskunft nach Art. 15 findet das Ende eines Auftrags, ein geschlossener Tab lässt keinen Auftrag ohne Folgeeinträge zurück, und „Einrichten“ erscheint nur dort, wo der Knopf auch etwas bewirkt. Ein alter Fehlschlag kann die Anmeldung eines neueren Auftrags nicht mehr entfernen.

## Umfang
1. **Neuer Code `image_not_found`** (`core/internal/supervisor/codes.go`: Konstante `CodeImageNotFound`, in `JobCodes` aufnehmen; die Funktion `pullCode(err) string` liegt ebenfalls dort). Nur der Pull des **Modul-Images** in `supervisor.go` (`env.Docker.Pull`, ca. Zeile 361) nutzt `withCode(pullCode(err), err)`. `pullCode` liefert `image_not_found`, wenn die Fehlermeldung ohne Rücksicht auf Groß-/Kleinschreibung einen dieser Texte enthält: `manifest unknown`, `name unknown`, `not found: manifest`, `pull access denied`, `repository does not exist`. Sonst bleibt es bei `pull_failed`. Annahmen: Das bloße „not found“ zählt nicht, weil es zu unscharf ist. `ImageInspect` nach dem Pull, der `--no-pull`-Fall und der PostgreSQL-Pull bleiben `pull_failed`, denn dort geht es nicht um eine fehlende Modul-Version. Der Fehlertext geht wie bisher nur ins Log des Supervisors.
2. **Code im Kern und in der Oberfläche durchreichen:** `jobCodes` in `core/internal/modules/jobs.go` (nur diese eine Zeile ändern, `relay_port` gehört einem anderen Job), `JOB_CODES` in `web/app/src/lib/modules.ts`. Texte in den Locales (nur ergänzen), jeweils de und en: `modules.jobCodes.image_not_found` = „Diese Version des Moduls gibt es (noch) nicht zum Herunterladen. An der Internetverbindung des Servers liegt es nicht. Versuche es nach dem nächsten Update von VereinOS noch einmal.“ Der Text bei `pull_failed` bleibt. Die Codeliste in `docs/supervisor.md` wird ergänzt.
3. **Prüfprotokoll** (`core/internal/modules/manage.go`):
   - `recordEnd` schreibt `module.job_finished` mit dem Akteur `user/<requestedBy>` statt `system/modules`. Das Detail `requested_by` fällt weg, neu ist `reported_by: system`.
   - Für das Aufräumen nach einer fehlgeschlagenen Installation gilt dasselbe: `cleanUpFailedInstall` ruft `Provisioner.Unregister` mit dem Akteur `user/<requestedBy>` und den Details `job` und `reported_by: system` auf. Der Grund ist derselbe Art.-15-Befund. `systemActor` entfällt, falls danach niemand mehr ihn nutzt.
   - In `start` gilt ab dem Aufruf `sup.StartJob` `ctx := context.WithoutCancel(r.Context())` für `StartJob`, `job_started`, Register/Unregister und `pending`. Die 3-s-Grenze des Clients bleibt.
4. **Ältere offene Aufträge ablösen:** `pendingJob` bekommt das Feld `superseded`. Nimmt der Supervisor einen neuen Auftrag für Modul X an (`202`), setzt `start` bei allen älteren `pending`-Einträgen von X `superseded = true`, bevor der neue Auftrag hinzukommt. Bei einem abgelösten Eintrag schreibt `recordEnd` `job_finished` weiter, ruft aber `cleanUpFailedInstall` nicht auf. Begründung: Der Supervisor führt immer nur einen Auftrag aus. Ist ein neuer angenommen, ist der alte also schon beendet, und sein Aufräumen ist überholt.
5. **„Einrichten“ nur bei `ingress`** (`web/app/src/pages/admin-modules.tsx`): Mit `canManage` lädt die Seite den Katalog einmal (`getCatalog`). `onSetUp` gibt es nur, wenn der Katalogeintrag mit derselben ID `ingress: true` hat, denn genau dieses Manifest nutzt der Kern bei `install` (`CatalogManifest` → `Prepare`). Hat der Eintrag `ingress: false`, zeigt die Karte statt des Knopfs den Hilfe-Link `#anmeldung` (neuer Schlüssel `modules.signInHelp`, „Hilfe: Anmeldung einrichten“ / „Help: Set up sign-in“). Ohne das Recht, bei einem fehlgeschlagenen Katalog-Abruf oder ohne Eintrag erscheint der Link wie bisher (`#nach-dem-installieren`), ohne Fehlermeldung.
6. **Doku:** `docs/supervisor.md` (Abschnitt „Verwaltung im Kern“ und Teilzustände) und `docs/datenschutz/pruefprotokoll.md` (Akteur von `job_finished` und `oidc.client_remove`, Satz zur Auskunft) werden angepasst. In `docs/hilfe/{de,en}/module.md` kommt unter „Modul installieren“ ein Satz zu beiden Meldungen dazu, die Hilfe bleibt höchstens 60 Zeilen lang.

## Nicht im Umfang
- `supervisor.Host` unexportieren (das Supervisor-Paket ändert gerade ein paralleler Job), siehe „Später“.
- Relay, Ingress, Compose, Serve, Backchannel, Konten und Rollen, `core/cmd/vos-core/main.go`, modcall. Keine Migration.
- Weitere Fehlerklassen beim Pull, etwa Rate-Limit (`toomanyrequests`) oder eine volle Platte.
- Knopf „Einrichten“ bei `ingress`-Modulen, wenn `public_url` eine IP-Adresse ist (auch dort bewirkt er nichts).

## Akzeptanzkriterien
1. `pullCode` hat einen tabellengetriebenen Test (`codes_test.go` oder `jobs_test.go`). `Error response from daemon: manifest for x:1 not found: manifest unknown: manifest unknown`, `pull access denied for x, repository does not exist …`, `name unknown` und `MANIFEST UNKNOWN` ergeben `image_not_found`. `dial tcp: lookup ghcr.io: no such host`, `net/http: TLS handshake timeout`, `context deadline exceeded` und ein leerer Fehler ergeben `pull_failed`.
2. `TestServeJobCodesHideErrors` hat einen neuen Fall: `pullErr` mit „manifest unknown“ führt zum Auftrag `failed` mit Code `image_not_found`, und die Antwort am Socket enthält den Fehlertext nicht. Der bestehende Fall „pull“ bleibt `pull_failed`. Ein Test zeigt außerdem, dass ein fehlschlagender PostgreSQL-Pull mit „manifest unknown“ `pull_failed` bleibt.
3. `jobs_test.go` (Kern) nimmt einen Auftrag mit `image_not_found` an. Ein unbekannter Code wird wie bisher verworfen.
4. `TestManageRecordsJobEndOnce` und `TestModulesManageWiring`: `job_finished` hat den Akteur `user/<konto>`, das Detail `reported_by=system` und kein `requested_by`. Im Wiring-Test gegen das echte Prüfprotokoll liefert `ListBySubject(<konto>)` die Einträge `*_requested`, `job_started` und `job_finished`.
5. `TestManageFailedInstallCleansUp` und `TestModulesFailedInstallCleansUp`: `Unregister` bzw. `oidc.client_remove` laufen mit dem Akteur `user/<konto>` und den Details `job` und `reported_by=system`.
6. Neuer Test im Paket `modules`: Der Fake-Supervisor bricht in `StartJob` den Kontext der Anfrage ab und nimmt den Auftrag trotzdem an. Danach ist der Kontext in `StartJob` und in `Audit.Append` für `job_started` nicht abgebrochen, `job_started` ist geschrieben, und ein folgendes `GET …/jobs` schreibt `job_finished` genau einmal.
7. Neuer Test (Ablauf aus security-2 von aae2): Auftrag 1 (install, neues Secret) scheitert unbemerkt. Danach nimmt der Supervisor Auftrag 2 für dasselbe Modul an. `GET …/jobs` meldet Auftrag 1 als `failed`, es entsteht ein `job_finished` für Auftrag 1, aber kein `Unregister` (`fakeProvisioner.list()` ohne `unregister`). Ein Auftrag eines anderen Moduls löst den ersten nicht ab.
8. Vitest `admin-modules.test.tsx`: Ein Modul mit `sign_in: false`, das im Katalog `ingress: true` hat, zeigt „Einrichten“. Mit `ingress: false` gibt es keinen Knopf, aber den Link auf `#anmeldung`. Schlägt der Katalog-Abruf fehl (503), gibt es keinen Knopf, den Link auf `#nach-dem-installieren` und keine Fehlermeldung. Bestehende Einrichten-Tests bekommen einen Katalog-Mock.
9. Vitest `admin-modules-manage.test.tsx`: Die Liste der Codes enthält `image_not_found`, und kein i18n-Schlüssel fehlt (de und en). Ein fehlgeschlagener Auftrag mit `image_not_found` zeigt „… ließ sich nicht installieren. Diese Version des Moduls gibt es (noch) nicht …“ und nicht den Text zur Internetverbindung.
10. `./scripts/check` ist grün (gofmt, vet, Go-Tests, Manifeste, Typen und Tests der Oberfläche).

## Sicherheit & Datenschutz
- Personenbezug: Das Prüfprotokoll enthält nur die bisherige pseudonyme Konto-Kennung, jetzt als Akteur statt als Detail. Es kommen keine neuen Daten hinzu, die Aufbewahrung folgt dem Prüfprotokoll (1 Jahr). Fehlertexte von Docker bleiben im Log des Supervisors, über Socket, API und Oberfläche geht nur der Code.
- Wer etwas darf, bleibt unverändert: Katalog und „Einrichten“ brauchen `core.modules.manage`, der Auftrag eine frische Bestätigung. Der Katalog-Abruf liest nur.
- `WithoutCancel` hebt keine Grenze auf: Die 3-s-Grenze des Clients bleibt, und `*_requested` wird weiter vor dem Auftrag geschrieben (ohne Eintrag kein Auftrag).
- Restrisiko: `recordEnd` kann für Auftrag 1 gerade aufräumen, während Auftrag 2 startet (der Eintrag ist schon aus `pending` entnommen). Das Fenster ist kurz, der Fehler schließt und lässt sich mit „Einrichten“ beheben. Es wird in `docs/supervisor.md` vermerkt.

## Bedienung
Es gibt keinen neuen Assistenten. Neue Texte laufen über i18n (de und en). Die Fehlermeldung nutzt das bestehende `JobOutcome` (Symbol und Text, `aria-live`). Der Hilfe-Link ist ein `HelpLink` wie bisher. Ein Klick bewirkt immer etwas: Bei Modulen ohne Oberfläche gibt es den Knopf nicht mehr.

## Vorbild
OCI Distribution Spec, Fehlercodes `MANIFEST_UNKNOWN`, `NAME_UNKNOWN` und `DENIED`: Ein Fehler der Registry, dass es das Image nicht gibt, ist etwas anderes als ein Netzwerkfehler. Docker reicht diese Codes im Text weiter, deshalb ordnen wir sie nach Textteilen zu.

## Später
- `supervisor.Host` → `host` unexportieren (Review code-2 aus aae2), wenn der parallele Job im Supervisor-Paket gemergt ist.
- „Einrichten“ auch ausblenden, wenn `public_url` keinen Hostnamen hat (dann liefert `Prepare` nil). Dafür müsste der Kern melden, ob er einrichten kann.
- Eigene Codes für Rate-Limit der Registry und volle Platte beim Pull.
