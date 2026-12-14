# Kleinkram Backup K1–K3: Hilfe, Logs, Härtung, Oberfläche

## Ziel
Aus den Reviews von kern-backup-ab-werk, kern-systemzustand und kern-backup-außer-haus (K3-i, K3-ii) sind kleine Befunde offen geblieben: Fachbegriffe und englische Meldungen in der Hilfe, rohe Fehlertexte im Log, eine fehlende Netzsperre beim nächtlichen Upload, Passwortreste im tmpfs und ein paar Stellen in der Oberfläche. Nach diesem Job sind sie abgearbeitet. Wer einrichtet, liest verständliche Texte, und der Server ist ein Stück härter. Keine Migration, kein neues Verhalten für Module.

## Umfang
**K1 – Backup-Schlüssel**
- `docs/hilfe/de/backup.md` (en sinngemäß mit): statt „Kern und Supervisor“ steht „Kern und Modulverwaltung“, statt „Journal“ steht „Protokoll“. Der Befehl `journalctl` bleibt. Der Satz zur Rückfrage bei „Später“ wird an das neue Verhalten angepasst (nächster Punkt).
- `web/app/src/components/backup-setup-dialog.tsx`: Speichern und Drucken setzen `kept` nicht mehr. Als gesichert gilt die Identität erst, wenn die letzten 4 Zeichen bestätigt sind. Bis dahin fragt „Später“ nach. Der Kommentar oben im Bauteil wird angepasst.
- `core/internal/backupstatus/handler.go`: Das Audit kommt weiter vor dem Schreiben (nichts ohne Protokoll). Scheitert `writeRequest`, schreibt der Handler einen zweiten Audit-Eintrag `backup.key_request_failed` (nur `type`, kein Schlüssel). Ein Kommentar erklärt die Reihenfolge.

**K2 – Systemzustand**
- `core/internal/backupstatus/backupstatus.go`: Alle `"err", err` in Logs werden zu `"kind", errKind(err)`. Die Fehlerart übernehmen wir wie in `syshealth` (timeout, canceled, unreachable, permission, not_found, failed). Ist das ohne Kern-Import nicht möglich, bekommt backupstatus eine kleine eigene Hilfsfunktion. Pfade und Fehlertexte kommen nicht mehr ins Log.
- `core/cmd/vos-core/backup_wiring.go`, `syshealth_wiring.go`: `newBackupStatus` wird einmal gebaut, und Backup-API und syshealth teilen sich die eine `*backupstatus.Source`.
- `web/app/src/locales/{de,en}.json` `system.code.structure_conflict|structure_invalid|too_many_structure_steps`: ohne „Web-Terminal“ und „Vereinsstruktur“. Die Seite heißt dort so wie in der Navigation („Transport“), der Text nennt den nächsten Schritt.
- `web/ui`: genau ein neuer Farb-Token `warning` (CSS `--color-warning`, Tailwind `text-warning`), hell und dunkel aus einer festen Bernstein-Tonpalette in `theme.ts` abgeleitet. Mehr nicht, denn V2 und K5-ii-e ändern parallel in `web/ui`. `admin-system.tsx` nutzt ihn für die Stufe `warn`.
- `admin-system.tsx`: In beiden Statuszeilen (`role="status"` und `aria-live="assertive"`) wird `empty:hidden` zu `empty:sr-only`. Die Regionen bleiben damit im Barrierefreiheitsbaum.

**K3-ii – Kopie außer Haus, Assistent**
- `packaging/systemd/vos-backup-offsite.service`: `IPAddressDeny=localhost link-local multicast` plus `IPAddressAllow=127.0.0.53/32`, damit der DNS-Stub von systemd-resolved weiter erreichbar bleibt. Private Netze (NAS im Vereinsnetz) bleiben erlaubt. Dazu ein Test in `packaging/packaging_test.go` und eine Prüfung in `packaging/check-units`. Die Anzahl der Units bleibt 15.
- `core/internal/offsite/request.go`: neue Funktion `CleanStaleRequests(dir)`. Sie entfernt verwaiste `.request.json.*`: nur reguläre Dateien (Lstat, keine Symlinks), nur direkt in `dir`. Aufgerufen wird sie einmal beim Start des Kerns, beim Bauen des Offsite-Handlers. Zur Sicherheit entfernt auch `WriteRequest` solche Dateien, wenn sie älter als 60 s sind.
- `docs/hilfe/{de,en}/backup-ausser-haus.md`: Die englische Meldung wird nicht mehr zitiert, de sagt: „Der Befehl meldet am Ende auf Englisch, dass die Verbindung klappt.“ Bei `--replace` steht der volle Befehl (Einrichtungsbefehl mit `--replace`) als Codeblock.
- `offsite-wizard.tsx`: Nach „Später“ zeigt der Abschnitt einmal den Hinweis „Das Passwort musst du beim nächsten Mal neu eingeben“ (i18n). `<details>` der Aufbewahrung ist `open`, sobald `keepError` gesetzt ist. `data-offsite-target` bekommt `wrap-anywhere`.

**K3-i – Kopie außer Haus, Push**
- `backup.offsite.code.failed` (de/en) ohne „darunter“, etwa: „… den Befehl dafür findest du im Abschnitt Protokoll auf dieser Seite.“
- `core/internal/offsite/webdav.go`: neue Methode `Client.Get(ctx, name, max)`, liest höchstens `max` Bytes. `push.go`: Liegen Archiv und `.sha256` auf beiden Seiten mit gleicher Größe, vergleicht der Vorabvergleich auch den Inhalt der `.sha256` (GET, höchstens 1 KiB). Sind sie verschieden, endet der Lauf vor dem ersten PUT mit `remote_conflict`. `docs/backup.md` beschreibt das und die Grenze: Ein am Ziel verändertes Archiv mit unveränderter `.sha256` erkennt der Dienst nicht.

## Nicht im Umfang
K3-iii (SFTP) und K3-iv (S3). Archive am Ziel nachrechnen. Weitere Tokens in `web/ui`. Kurze `system.event.structure_*`-Texte. Eine CLI-Ausgabe auf Deutsch. `CheckPublicAddress` im Push.

## Akzeptanzkriterien
1. `docs/hilfe/de/backup.md` enthält weder „Supervisor“ noch „Journal“ (grep im Test oder in `./scripts/check`); `journalctl` steht weiter drin.
2. vitest: Nach Speichern bzw. Drucken ohne bestätigte 4 Zeichen fragt „Später“ nach; nach der Bestätigung nicht.
3. Go-Test: Scheitert `writeRequest`, gibt es die Antwort 500 und genau zwei Audit-Einträge (`backup.key_requested`, `backup.key_request_failed`); keiner davon enthält den Schlüssel.
4. Go-Test: backupstatus loggt bei einem Fehler mit Pfad im Text nur die Fehlerart, weder Pfad noch Fehlertext (Muster `TestLogsCarryNoErrorTexts`).
5. Go-Test oder Prüfung der Verdrahtung: `newBackupStatus` wird pro Kernstart genau einmal aufgerufen.
6. de und en der drei `system.code.structure_*`-Texte enthalten weder „Web-Terminal“ noch „Vereinsstruktur“; die i18n-Tests sind grün.
7. `theme.test.ts`: `warning` ist für alle Seeds in hell und dunkel gesetzt, mit Kontrast ≥ 3:1 zu `surface`. `admin-system.tsx` nutzt `text-warning` für `warn`, die Statuszeilen nutzen `empty:sr-only`.
8. `packaging_test.go` prüft `IPAddressDeny` und `IPAddressAllow` in `vos-backup-offsite.service`. `scripts/release` mit `check-units` (systemd-analyze verify/security) bleibt grün.
9. Go-Test: Verwaiste `.request.json.*` werden beim Start entfernt. Ein Symlink mit passendem Namen und fremde Dateien bleiben liegen, `request.json` selbst auch.
10. vitest: Nach „Später“ steht im Abschnitt der Passwort-Hinweis. Mit `keepError` ist die Aufbewahrung aufgeklappt. Das Ziel hat `wrap-anywhere`.
11. Go-Test `TestRemoteConflict` erweitert: Lokal ist die `.sha256` gleich groß, aber mit anderem Inhalt. Das Ergebnis ist `remote_conflict`, es gibt kein PUT, und das Ziel bleibt bytegleich. Ein normaler zweiter Lauf überträgt weiter nichts.
12. Die Hilfe de/en zitiert „the connection works“ nicht mehr und zeigt den vollen Befehl mit `--replace`. `backup.offsite.code.failed` enthält in de und en kein „darunter“ bzw. „below“. `./scripts/check` und `./scripts/browsercheck --core` sind grün.

## Sicherheit & Datenschutz
- Logs: nur Fehlerart, keine Pfade und keine Fehlertexte (CLAUDE.md, wie in syshealth).
- Netzsperre: Der Upload-Dienst erreicht Loopback, Link-Local und Multicast nicht mehr, auch nicht nach DNS-Rebinding. Freigegeben ist nur der resolved-Stub, auf dem kein HTTPS-Dienst lauscht.
- Das Passwort in verwaisten Anfragedateien bleibt höchstens bis zum nächsten Start des Kerns liegen. Gelöscht werden nur reguläre Dateien mit dem eigenen Präfix.
- Audit: Es entsteht kein Eintrag mehr, der eine Anfrage vortäuscht, die es nicht gibt. Schlüssel und Passwort kommen nie ins Audit.
- Der Vergleich der Prüfsummen liest vom Ziel nur `.sha256`, höchstens 1 KiB. Rechte und Modulgrenzen bleiben unverändert.

## Bedienung
Alle neuen und geänderten Texte stehen in `de.json` und `en.json`. Der Offsite-Assistent behält „Später“ und „Jetzt nicht“. Der Passwort-Hinweis erscheint nur nach „Später“ und hat kein eigenes Schließen.

## Später
K3-iii SFTP, K3-iv S3 (eigene Jobs). Kurze `system.event.structure_*`-Texte. `aria-live`-Hinweis „Test läuft“ im Assistenten.
