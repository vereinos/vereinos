# Betrieb #20c: Automatischer Rückweg mit Daten über lokale Schnappschüsse
## Ziel
Scheitert heute das Update eines Moduls mit Datenbank, bleibt es aus (`restore_pending`). Die Administration muss dann das verschlüsselte Backup mit ihrer Identität von Hand einspielen. Nach diesem Job legt der Supervisor vor dem Update einen lokalen Schnappschuss der Daten an und stellt bei einem Fehler alte Version und alte Daten ohne Identität wieder her. Das Modul läuft danach wieder. Dazu kommen zwei Härtungen aus signierte-updates-aa56: Ein Update bringt die aktuelle Container-Härtung auch in ältere `compose.json`, und `backupVolume` kann ein Modul bei ausstehendem Restore nicht mehr starten.

## Umfang
Alles in `core/internal/supervisor` und `docs/`. Kern, Web, Socket-Vertrag und Fehlercodes bleiben unverändert. Keine Migration, 0039 bleibt frei.
- **Ablauf von `updateModule`:** verschlüsseltes Vorher-Backup (bleibt Pflicht, wie heute) → **Schnappschuss** → `previous/` → `update.json` mit den neuen Feldern `snapshot` (`"volume"`, `"database"` oder `""`) und `snapshot_sha256` (nur bei volume) → neue Version.
- **sqlite:** `backupVolume` hält die gefilterte Klartext-Kopie (`volume-*` in `backup-tmp/`), die heute nach dem Verschlüsseln gelöscht wird, auf Wunsch zurück. Ein zweites `docker cp` gibt es nicht. Die Kopie wird per `rename` zu `modules/<id>/snapshot/volume.tar` (Ordner `0700`, Datei `0600`, gleiches Dateisystem). Der SHA-256 kommt in die Markierung.
- **postgres:** Nur der Dienst des Moduls wird gestoppt (`db` läuft weiter), mit derselben Stopp-Markierung wie bei sqlite, damit `restartLeftStopped` ihn nach einem Abbruch wieder startet. Danach `pg_terminate_backend` für die Datenbank, `DROP DATABASE IF EXISTS "<name>_preupdate"`, `CREATE DATABASE "<name>_preupdate" TEMPLATE "<name>" OWNER "<name>"` und `REVOKE CONNECT … FROM PUBLIC`. Ist der Name länger als 63 Byte, endet der Lauf mit Exit 2, bevor sich etwas ändert.
- **Fehler beim Schnappschuss:** Der Lauf endet „nothing was changed“. Die Teilkopie wird gelöscht, das Modul läuft in der alten Version wieder (`restartIfLeftStopped`).
- **`rollbackUpdate` mit Schnappschuss:** Wie heute `compose stop` und die Dateien aus `previous/` zurück. `compose down` lässt die Volumes stehen. Danach werden die Daten zurückgeholt:
  - sqlite: SHA-256 der Datei prüfen. Dann den Ablauf von `replaceVolume` nutzen (Volume entfernen, `createContainer`, `copyIntoVolume`, das wieder `filterVolume` anwendet), nur mit einer Klartext-Quelle statt einer age-Datei.
  - postgres: `db` starten. Dann `<name>` → `<name>_failed` und `<name>_preupdate` → `<name>` umbenennen und `<name>_failed` löschen. Bei jedem Schritt wird erst nachgesehen, welche Datenbanken schon existieren, damit `update <id> --rollback` nach einem Abbruch an jeder Stelle weiterkommt.
  - Danach `startModule`, Schnappschuss löschen, Markierung löschen. Ausgabe: `Module <id> rolled back to <alt> with its data from before the update; it is running.` Exit 1, wie jedes gescheiterte Update.
- **Rückfall:** Fehlt der Schnappschuss, ist er beschädigt (Prüfsumme) oder scheitert das Zurückholen, gilt der heutige Weg: Phase `restore_pending` mit Hinweis auf das verschlüsselte Backup. Dasselbe gilt für Markierungen älterer Supervisor-Versionen, die kein Feld `snapshot` haben.
- **Erfolg:** `state.json` schreiben, Schnappschuss löschen (sqlite-Datei bzw. `DROP DATABASE … _preupdate`), dann die Markierung löschen. Scheitert das Löschen des Schnappschusses, gibt es eine Warnung im Log, und das Aufräumen unten erledigt ihn.
- **Aufräumen verwaister Schnappschüsse** (Schnappschuss ohne Markierung): beim Start von `serve` (sqlite-Dateien), zu Beginn von `update`, `backup create` (auch `--all`, nächtlich) und `remove` des Moduls. Bei postgres gilt das, wenn `db` läuft. `remove --purge` löscht `snapshot/` mit dem Modulordner.
- **Härtung bei Update:** `updatedCompose` erzeugt die Datei mit `Compose(nm, ref, db, ing)`. `DBFiles` und `Ingress` liest eine neue Funktion `composeInputs(raw)` aus der alten `compose.json` (Secret-Datei, Relay-Port bzw. Socket, Anmeldung, URLs). Gelingt das nicht, wird die Datei wie heute abgeleitet, mit Warnung im Log (`hardening_not_refreshed`) und einer Zeile in der Ausgabe. Das Update wird dann nicht blockiert.
- **Schalter in `backupVolume`:** Statt `restart bool` gibt es drei Modi: nach der Kopie starten (nächtlich), gestoppt lassen (Update, Restore), nie starten. `restoreVolume` nutzt „nie starten“, wenn `mk != nil` ist. Dann startet auch der Fehlerweg nichts und hinterlässt keine Stopp-Markierung, die `serve` später auswerten würde.
- **Doku:** In `docs/supervisor.md` werden die Abschnitte „Update“, „Backup“, „Zustandsordner“ (`snapshot/`) und „Härtung“ (gilt ab dem nächsten Update) angepasst. `docs/backup.md` bekommt den Schnappschuss, `docs/datenschutz/backup.md` Datenart, Ort und Frist.

## Nicht im Umfang
- Vorher-Backup im `preinst` des `.deb` (Teil d, eigener Job, siehe Später).
- Neue Härtung für Module, die nie aktualisiert werden (siehe Später).
- `allowed_signers` im Paket: ist schon erledigt durch signierter-katalog-5643 (`packaging/build-deb` Zeile 50 nach `/usr/share/vereinos/allowed_signers`, Test in `packaging_test.go`). Kein Auftrag hier.
- Rückweg des Kerns selbst (#19c), Änderungen an Kern, Oberfläche und Socket. Den Bereich von kataloge-dritter-oberflaeche-2ffb (publisher in `core/internal/modules`, `web/`) nicht anfassen.

## Akzeptanzkriterien
1. Fake-Docker, sqlite: Die Reihenfolge ist Pull, verschlüsseltes Backup, `snapshot/volume.tar` (`0600`), `previous/`, Markierung mit `snapshot:"volume"` und Prüfsumme, `compose up`. Es gibt genau ein `docker cp` aus dem Volume.
2. Fake-Docker, postgres: Vor `compose up` laufen `CREATE DATABASE "<name>_preupdate" TEMPLATE …` und `REVOKE CONNECT`, und der Dienst des Moduls ist gestoppt. Ein Name über 63 Byte gibt Exit 2 ohne Änderung.
3. Die neue Version startet nicht. sqlite: Volume ersetzt, alte Version läuft, Markierung und Schnappschuss sind weg, Exit 1, die Ausgabe nennt „with its data from before the update“. postgres: Umbenennen in der beschriebenen Reihenfolge, sonst ebenso.
4. Mit beschädigtem `volume.tar` (Prüfsumme) oder fehlendem Schnappschuss endet der Rückweg in `restore_pending` mit dem heutigen Hinweis. Eine Markierung ohne Feld `snapshot` verhält sich genau wie heute.
5. Abbruch-Tests (Tabelle): nach dem Schnappschuss vor der Markierung, nach `<name>` → `<name>_failed` und nach dem Löschen des Volumes. Danach führt `update --rollback` bzw. das Aufräumen in einen sauberen Zustand: alte Version mit alten Daten, oder unverändert ohne verwaisten Schnappschuss.
6. Erfolg: kein `snapshot/` und keine Datenbank `_preupdate` bleibt übrig. Ein verwaister Schnappschuss wird von `serve`-Start, `backup create --all`, `update` und `remove` gelöscht.
7. Fehlerfall beim Schnappschuss (Schreibfehler, `CREATE DATABASE` scheitert): „nothing was changed“, das Modul läuft in der alten Version, keine Teilkopie bleibt liegen.
8. `TestUpdatedCompose`: Eine alte `compose.json` ohne ein heutiges Härtungsfeld (z. B. `pids_limit`, `security_opt`) ergibt nach dem Update eine Datei, die byte-gleich mit `Compose()` ist. Eine nicht lesbare Eingabe fällt mit Warnung auf die heutige Ableitung zurück.
9. `restoreVolume` bei `restore_pending` mit Fehler im Sicherheits-Backup (Fake: `copyVolume` scheitert) und einem von Hand gestarteten Container: Es wird kein `start` aufgerufen, und es bleibt keine Stopp-Markierung.
10. Logs und Fehlermeldungen enthalten weder Namen aus dem Volume noch Zeilen aus Datenbanken (Test auf die Log-Ausgabe wie bei den bestehenden Backup-Tests).
11. Integrationstest mit echtem Docker (Build-Tag `integration`), sqlite und postgres: Version 2 schreibt Daten und startet dann nicht. Nach dem Rückweg läuft Version 1 mit genau den Daten von vorher.
12. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- **Datenart:** Der Schnappschuss ist eine vollständige Klartext-Kopie der Moduldaten mit personenbezogenen Daten. **Ort:** `/var/lib/vereinos-supervisor/modules/<id>/snapshot/` (Eigentümer `vereinos-supervisor`, `0700`/`0600`) bzw. eine Datenbank im Volume des Moduls, für die `CONNECT` widerrufen ist. Damit liegt er auf demselben Datenträger und mit derselben Vertrauensgrenze wie die Live-Daten, die dort ebenfalls unverschlüsselt liegen. Er wird nie ins Backup-Ziel kopiert, nie über den Socket ausgeliefert und nie exportiert.
- **Löschfrist:** Gelöscht wird sofort nach erfolgreichem Update oder Rückweg. Verwaiste Schnappschüsse verschwinden spätestens beim nächsten nächtlichen Backup-Lauf (≤ 24 h) oder beim Start von `serve`. Ein unterbrochenes Update hält ihn, bis `update --rollback` läuft; `list` zeigt dann `updating`.
- **Löschersuchen:** Solange die Markierung steht, ist das Modul aus, es kann also kein Löschersuchen an ihm vorbeilaufen. Nach einem Rückweg fehlt alles, was die neue Version geschrieben hat. Das steht so auch in der Ausgabe: „changes made by version X are lost“.
- **Integrität:** sqlite wird über SHA-256 in `update.json` (`0600`) geprüft und beim Zurückschreiben erneut mit `filterVolume` behandelt, so dass außerhalb von `/data` nichts landet. Logs enthalten nur ID, Versionen, Art, Größe und Dauer.
- **Modulgrenzen:** Der Supervisor liest keine Inhalte. Er kopiert Dateien und führt `CREATE`, `RENAME` und `DROP` auf Datenbankebene aus.
- **Restrisiko:** Für die Dauer des Updates braucht es doppelten Speicher. Ist kein Platz frei, scheitert der Lauf, ohne etwas zu ändern.

## Vorbild
YunoHost `app upgrade`: Bei einem Fehler wird automatisch auf den Stand vor dem Upgrade zurückgesetzt. Home Assistant: Vor einem Add-on-Update wird ein Teil-Backup gemacht, und bei einem Fehler gibt es einen Restore. Wir übernehmen den automatischen Rückweg, machen ihn aber über einen lokalen Schnappschuss, weil die Identität für das verschlüsselte Backup nie auf dem Server liegt.

## Später
- **#20d (nächster Job):** Vorher-Backup im `preinst` bei `upgrade`. Er startet `vos-core-backup.service` und `vos-supervisor-backup.service` synchron, so dass die gehärteten Units wiederverwendet werden. Scheitert das, wird das Paket-Update abgebrochen, mit einer Übersteuerung per Umgebungsvariable. Ohne Empfänger gibt es nur eine Warnung. Dazu kommt die Härtung ohne Update: `vos-supervisor compose refresh <id>|--all`, ausgelöst nach einem Paket-Update und mit Hinweis auf die kurze Downtime.
- **Danach bleibt von #20 nur Menschenarbeit:** Digests der veröffentlichten Images in `packaging/module-images.json` eintragen, einen echten Katalog mit `scripts/catalog-sign` signieren, und die offenen Handprüfungen auf der Test-VM erledigen (20b-i, 20b-ii-b, 20b-ii-c, 20b-iii-a sowie Rückweg mit Daten aus diesem Job). Daneben bleibt 20b-iii-b (kataloge-dritter-oberflaeche-2ffb, läuft).
