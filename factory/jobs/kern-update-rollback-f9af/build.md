## Runde 1
Status: FERTIG (Teil i; Teil ii, die Oberfläche, folgt als eigener Job)
Commits:
- 29b5c23 sshsig: move SSH signature checks into their own package
- c6a8daf vos-upgrade: root service that updates the core and rolls back
- 17c723d core: request core updates and take their result over
- a5f46f2 package: vos-core-upgrade units and vos-upgrade
- 7c3fd50 docs: core update with automatic rollback
- aa83af6 vos-upgrade: fixes from the acceptance in a systemd container

Geändert:
- `core/internal/sshsig/` (neu, + `sshsigtest/`, `testdata/`): Prüfung der SSH-Signatur aus `supervisor/sshsig.go` herausgelöst (exportiert `ParseAllowedSigners`, `Verify`, `ErrSignature`, Grenzen); Fixtures und OpenSSH-Rundlauf ziehen mit um.
- `core/internal/supervisor/` (`publisher_signers.go`, `signedcatalog.go`, Tests, `imports_test.go`): nutzt `sshsig`, Herausgeber-Regeln bleiben im Supervisor; `sshsig` ist als erlaubter Import eingetragen.
- `core/internal/updateproto/` (neu): feste Pfade, Dateiformate (`request.json`, `started.json`, `state.json`, `result.json`, `snapshot.json`), Codes, Versions-Regex, `SumOf` – gemeinsam für Kern und `vos-upgrade`, nur Standardbibliothek.
- `core/cmd/vos-upgrade/` (neu): `run`/`status`; Schritte 1–6 der Spec, Rückweg, `interrupted`, Protokoll (64 KiB, druckbares ASCII, 10 bleiben), Fakes für alle Programme in den Tests.
- `core/internal/coreupdate/` (neu, + `coreupdatetest/`): Download ohne Rechte über https mit Grenzen, Vorab-Prüfung der Signatur, `request.json` atomar, Phase/Status, Übernahme von `result.json` (einmal `core_update.finished`), Ack, `started.json`, Löschen von `before-rollback-*` nach 7 Tagen.
- `core/internal/store/migrations/0039_core_updates.sql`: Tabelle `core_updates` wie in der Spec, ohne personenbezogene Daten.
- `core/internal/transport/` (`core_update.go`, `transport.go`): `POST/GET /api/v1/transport/core-update`, `POST …/ack` mit `access.TransportApply`.
- `core/internal/config/`: neuer Schlüssel `release_url` (`VOS_RELEASE_URL`, nur https ohne Benutzer/Query/Fragment, Standard Codeberg); `core/cmd/vos-core/stand_wiring.go` nimmt ihn als URL-Schlüssel in den Stand.
- `core/cmd/vos-core/` (`update.go`, `coreupdate_wiring.go`, `main.go`, `backup.go`): `vos-core update snapshot|restore-snapshot`, `started.json` nach offenem Listener, Übernahme beim Start, Purge-Job; `queueReplays`/`moveAside` verallgemeinert (Ziel bzw. Präfix).
- `core/cmd/vos/` (`core_update.go`, `stand_apply.go`, `stand.go`): `vos stand apply` fragt bei `core_update` nach, löst aus, wartet über den Neustart (bis 10 min ohne Antwort), `--log`; `vos stand core-update status [--log]`; Exit-Codes 0/1/2.
- `core/internal/records/records.go`: neuer Eintrag `core_update_snapshots` (Löschfrist 7 Tage).
- `packaging/`: Units `vos-core-upgrade.path`/`.service`, `build-deb` (`/usr/lib/vereinos/vos-upgrade` 0755), `tmpfiles.conf` (`/var/lib/vos-core-upgrade` 0750 root:vereinos), `postinst` (Path-Unit einschalten/starten), `prerm` (beide Units nur bei `remove`), `postrm`, `check-units` (9 Units, Sandbox der Service-Unit), Tests; `scripts/release` baut `vos-upgrade` mit; `scripts/check` führt den OpenSSH-Test jetzt im Paket `sshsig` aus.
- Doku: `docs/stand.md#kern-update`, `docs/installation.md#automatisch-mit-rückweg` (inkl. Schlüsselwechsel und Abnahme), `docs/backup.md#kopie-vor-einem-kern-update`, `docs/konfiguration.md` (`release_url`, ausgehende Verbindungen), `docs/cli.md`, `docs/datenschutz/verzeichnis.md`, `docs/datenschutz/pruefprotokoll.md`, `docs/architektur.md`.

Prüfungen:
- `./scripts/check` – grün (Exit 0, nichts übersprungen; vorher `pnpm install --frozen-lockfile --prefer-offline`).
- `./scripts/release 2026.11.90` – grün: lintian ohne Fehler/Warnungen, `check-units`: `systemd-analyze verify` ohne Meldung für alle 9 Units, security 0,2 (Backups), 6,3 MEDIUM für `vos-core-upgrade.service` (root, ohne ProtectSystem, Sandbox vollständig). Danach `dist/` wieder gelöscht.
- Abnahme im Container (`debian:13`, systemd als PID 1, privilegiert) mit vier selbst gebauten, mit eigenem Wegwerf-Schlüssel signierten Test-Releases und Test-`allowed_signers`: Update 80→81 `updated` (mit Vorher-Backup durch preinst); 81→82 (Kern endet mit Exit 1) `rolled_back`/`core_failed`, alte Version läuft mit den alten Daten, `before-rollback-*` angelegt, Prüfprotokoll intakt; 81→83 mit Neustart des Containers während der Gesundheitsprüfung `rolled_back`/`interrupted`. Der Kern übernimmt jedes Ergebnis. Ergebnisse in `docs/installation.md` unter „Abnahme“. Container und Image danach entfernt; Skripte liegen in `.cache/accept/`.

Review-Punkte: – (Runde 1)

Abweichungen von der Spec (begründet):
- `POST /api/v1/transport/core-update` nimmt `{"stand": …, "plan_id": …}` wie `apply`, nicht nur `{plan_id}`: Ohne das Ziel kann der Kern den Plan nicht neu berechnen („Das Ziel kommt aus dem Schritt core_update des neu berechneten Plans“). Ein Plan ohne `core_update` gibt `409 no_core_update`, ein blockierter `409 blocked`.
- `apt-get install` **ohne** `--no-download`: Die Abnahme zeigte, dass apt mit `--no-download` ein lokales `.deb` nicht installiert („E: Internal Error, Pathname to install is not absolute“). Der Dienst hat kein Netz (`PrivateNetwork=yes`), fehlende neue Abhängigkeiten scheitern also beim Laden, bevor dpkg etwas ändert (`install_failed`); dazu `-o Acquire::Retries=0`.
- `state.json` entsteht schon in Schritt 1 (Phase `checking`), nicht erst in Schritt 3; `inflight` wie verlangt erst nach der Kopie. Grund: Der Kern muss eine laufende Prüfung von einem verlorenen Auftrag unterscheiden (Reihenfolge Download → `request.json` → `state.json` → `result.json`, jede Datei entsteht, bevor die vorige verschwindet). Ein Auftrag ohne jede Spur endet im Kern als `refused`/`interrupted` mit Schritt `download` (Kern-Neustart während des Downloads, `vos-upgrade` vor der ersten Änderung abgebrochen, `state.json` eines früheren Boots oder älter als 3 h 10 min).
- Zusätzliche Codes: `snapshot_failed` (Kopie gescheitert, nichts geändert), `rollback_stop` neben `rollback_install|restore|start`. Bei `rollback_failed` steht in `step` der Schritt des ursprünglichen Fehlers.
- `vos-core update snapshot|restore-snapshot` haben ein optionales `--id`, damit `erasure.replay_queued` und `core_update.rolled_back` das Ziel `core_update/<id>` tragen.
- Vor jedem `systemctl start vos-core` läuft `systemctl reset-failed vos-core` (sonst hält das Start-Limit den alten Kern nach einem gescheiterten neuen fest – in der Abnahme gefunden).
- `StateDirectory=` wie verlangt; systemd übergibt das Verzeichnis aber bei jedem Start root:root (in der Abnahme gefunden). `vos-upgrade` gibt Verzeichnis, `result.json`, `state.json`, `inflight` und `log/` zuerst die Gruppe `vereinos` zurück; `tmpfiles.conf` legt es 0750 root:vereinos an. Kein `Group=vereinos` in der Unit (dpkg/apt würden Dateien mit dieser Gruppe anlegen).
- Ein Kern mit `data_dir` ≠ `/var/lib/vereinos` bekommt `503 updater_missing` (die Path-Unit beobachtet den festen Pfad).
- Im Web-Terminal ist die Sitzung nie frisch: `vos stand apply` meldet dann, dass das Kern-Update ein `vos login` auf dem eigenen Rechner (oder später die Oberfläche) braucht. Eine Bestätigung im Browser für Kern-Updates gehört zu Teil ii.
- Lehnt die Person die Nachfrage ab oder fehlt `vos-upgrade`, endet `vos stand apply` wie bisher mit Exit-Code 3 (Plan abgelehnt); 0/1/2 gelten für ein ausgelöstes Update.

Hinweise für Reviewer:
- Sicherheit `vos-upgrade` (`core/cmd/vos-upgrade/run.go`, `sys_linux.go`): alles unterhalb von `/var/lib/vereinos` wird komponentenweise mit `openat(O_NOFOLLOW)` geöffnet bzw. mit `unlinkat` gelöscht; geprüft und installiert werden nur die Kopien in `work/<id>` (0700 root). Programme nur mit absolutem Pfad, Umgebung fest (`baseEnv`), keine Shell. Vom Kern kommen nur `id`, `from`, `to`, `arch`, jeweils per Regex geprüft.
- Rückweg (`rollback`): installiert das alte Paket nur, wenn nicht schon `from` sauber installiert ist (z. B. bei `install_failed` ohne Änderung), dann immer `restore-snapshot`. Bei `rollback_failed` wird `inflight` entfernt, sonst würde die Path-Unit den Dienst endlos neu starten; Kopie und `work/<id>` bleiben für die Handarbeit.
- `backup_failed` erkennt `vos-upgrade` an unverändertem dpkg-Stand plus Ausgabe von preinst bzw. dpkg („pre-installation script“).
- Kern-Status (`coreupdate.Status`): Reihenfolge der Leseschritte ist wichtig; `vos-core.service` sieht `/proc/sys` nicht (`ProcSubset=pid`), daher zählt dort nur das Alter von `state.json`.
- Das Protokoll eines Updates entsteht erst am Ende; nach einem Neustart des Servers enthält es nur den Rückweg.
- Teil ii (Oberfläche, Kachel, Hilfe `docs/hilfe/*/transport.md#kern-update`, i18n) ist nicht enthalten; die Oberfläche zeigt `core_update_required` weiter nur als Hinweis.

## Runde 2
Status: FERTIG (Teil i)
Commits:
- c4bbdc2 vos-upgrade: delete leftover snapshots, check space before copying

Geändert:
- `core/cmd/vos-upgrade/run.go`: `dropLeftovers()` entfernt ohne `inflight` und ohne brauchbaren Auftrag `state.json` und `update-snapshot/` (außer das letzte `result.json` sagt `rollback_failed` – dann braucht die Handarbeit die Kopie); scheitert das Schreiben von `inflight`, bricht das Update ab wie bei einem `setPhase`-Fehler (Kopie weg, alter Kern startet, `refused`/`snapshot_failed`); `checkSpace()` läuft jetzt **vor** dem Kopieren aus den Größen der Quelldateien (fstat über `openBelow`, je Datei höchstens ihr Limit): StateDir für die Kopien, `data_dir` für 2× `core.db` + 2× das größere der beiden Pakete (neues oder Rückweg-Paket), bei gleichem Dateisystem (Gerät aus `stat`) alles zusammen; `byHand()` nennt die Löschfrist der Kopie; `removeSnapshot` geht über `removeBelow`.
- `core/cmd/vos-upgrade/sys_linux.go`: `removeBelow` entfernt bei `EISDIR` den Eintrag samt Inhalt über `os.OpenRoot(base).RemoveAll` (kein Ausbruch aus `data_dir`, auch nicht über Links darin), damit ein Ordner `request.json` die Path-Unit nicht in `trigger-limit-hit` treibt; `freeSpace` liefert zusätzlich das Gerät.
- `core/cmd/vos-upgrade/sys_other.go`: Stand-ins an die neuen Signaturen angepasst.
- `core/cmd/vos-upgrade/run_test.go`: neue Fälle `request is a directory`, `no space for the copies` (StateDir auf eigenem Dateisystem), `no space for all on one file system`; der Fake prüft bei jedem `freeSpace`-Aufruf, dass noch nichts kopiert ist; `TestInflightFailed`; `TestNothingToDo` mit liegen gebliebener Kopie; `TestRollbackFailed` prüft die Frist im Protokoll und dass ein späterer Lauf ohne Auftrag die Kopie für die Handarbeit stehen lässt.
- `core/internal/coreupdate/coreupdate.go`: `PurgeSnapshot` löscht `update-snapshot/`, wenn kein `request.json`, `state.json` und `inflight` da ist (jeder andere Fehler als „fehlt“ zählt als „läuft“) und `snapshot.json.created_at` (sonst Änderungszeit des Ordners) älter als 7 Tage ist; Kommentar im leeren `case err != nil` von `record`.
- `core/internal/coreupdate/coreupdate_test.go`: `TestPurgeSnapshot` (tabellengetrieben: älter/genau 7 Tage/jünger/ohne `snapshot.json`, je mit `request.json`, `state.json`, `inflight`; ohne Kopie).
- `core/cmd/vos-core/coreupdate_wiring.go`: Purge-Job ruft beide Bereinigungen auf.
- `core/internal/updateproto/updateproto.go`: `SnapshotDays = 7`.
- `core/internal/records/records.go`: Löschfrist von `core_update_snapshots` nennt die liegen gebliebene Kopie und ihre Löschung nach 7 Tagen (de + en).
- `docs/backup.md`, `docs/datenschutz/verzeichnis.md`: wann `vos-upgrade` die Kopie löscht, wann der Kern (7 Tage, nur ohne laufendes Update), Hinweis auf Art. 17 bis dahin.
- `docs/installation.md`: Schritt 1 erklärt die Reihenfolge `state.json` vor dem Löschen von `request.json` und den Ordner-Fall; Schritt 2 die Platzprüfung vor dem Kopieren (auch Rückweg-Paket); Schritt 3 den Abbruch ohne `inflight`; Schritt 6 die Frist der Kopie; Abnahme ergänzt.

Prüfungen:
- `./scripts/check` – grün (Exit 0, nichts übersprungen), auch nach dem Commit erneut.
- Container-Abnahme erneut (`debian:13`, systemd als PID 1, privilegiert; Test-`vos-core` 80/81 und `vos-upgrade` aus diesem Stand neu gebaut): 80→81 `updated` (Vorher-Backup durch preinst, Kopie/`work/<id>`/`inflight` weg); 81→82 `rolled_back`/`core_failed`, 81 läuft, `before-rollback-*` da, `vos-core audit verify` intakt, Kern übernimmt das Ergebnis; 81→83 mit Neustart des Containers in Phase `health` → `rolled_back`/`interrupted` (Schritt `health`), 81 läuft. Zusätzlich: nicht leerer Ordner `request.json` (als `vereinos` angelegt) → ein Lauf, `refused`/`bad_request`, Ordner weg, Path-Unit `active`, `NRestarts=0`; liegen gebliebenes `update-snapshot/` ohne Auftrag → ein Lauf von `vos-upgrade` löscht es. Container und Image entfernt, `.cache/accept/rel` gelöscht.

Review-Punkte:
- security [mittel] Löschfrist der Kopie: behoben – `vos-upgrade` räumt beim Start ohne `inflight`/Auftrag auf (außer nach `rollback_failed`), der Kern löscht nach 7 Tagen, Frist in Verzeichnis, `docs/backup.md`, `byHand()`; Tests auf beiden Seiten.
- security [niedrig] `inflight` nicht schreibbar: behoben – Abbruch mit `snapshot_failed`, Test `TestInflightFailed`.
- security [niedrig] Platz vor dem Kopieren, auf dem StateDir: behoben – Prüfung vor dem Kopieren mit `statfs` auf StateDir und `data_dir`, Tests (inkl. Reihenfolge).
- security [niedrig] `request.json` als Ordner: behoben – `os.OpenRoot(...).RemoveAll` bei `EISDIR`, Testfall und Abnahme im Container. Der Zusatz „gelingt das nicht, nur einmal protokollieren“ ist nicht eigens umgesetzt: Mit `Root.RemoveAll` bleibt kein Weg, den der Kern-Benutzer verhindern könnte (er besitzt `core-update/`, root löscht darin alles).
- code [niedrig] 1 Kommentar in `record`: behoben.
- code [niedrig] 2 `checkSpace` und Rückweg-Paket: behoben – zählt das größere der beiden Pakete, Kommentar erklärt die Rechnung.
- code [niedrig] 3 Reihenfolge `state.json` in `docs/installation.md`: behoben (Schritt 1).
- ux [niedrig] Exit-Code 2 bei `stand apply`: unverändert, laut Review von der Spec so verlangt und an beiden Stellen dokumentiert.

Hinweise für Reviewer:
- `dropLeftovers` läuft auch beim ungültigen Auftrag (vor `finish`), damit ein späteres `result.json` (`refused`) nicht über die Ausnahme `rollback_failed` entscheidet, bevor aufgeräumt wurde. Ein ungültiger Auftrag nach `rollback_failed` lässt die Kopie stehen; ein danach erneut leerer Lauf würde sie löschen (das Ergebnis heißt dann `refused`) – spätestens nach 7 Tagen tut es der Kern ohnehin.
- `PurgeSnapshot` wartet auch, wenn `StateDir` nicht lesbar ist (Fehler ≠ „fehlt“), und kann nicht mit einem Update kollidieren: Die Kopie entsteht nur bei gestopptem Kern, der Purge-Job läuft im Kern.
- `checkSpace` deckelt jede Größe auf ihr Limit, damit eine zu große Datei weiter als `bad_request` (beim Kopieren) und nicht als `no_space` abgelehnt wird.

## Runde 3
Status: FERTIG (Teil i)
Commits:
- 078eab5 vos-upgrade: copy no more than the space check counted

Geändert:
- `core/cmd/vos-upgrade/run.go`: `checkSpace` merkt sich die gezählte Größe je Datei (`job.sizes`, Schlüssel `<version>/<name>`, je höchstens ihr Limit); `copyRelease` übergibt sie an `copyBelow` als Limit statt `f.limit` – eine seit der Prüfung gewachsene Datei endet als `bad_request`. Die drei gleichen Abbrüche zwischen Kopie und `apt-get` (Kopie gescheitert, Phase nicht schreibbar, `inflight` nicht schreibbar) rufen jetzt `abortBeforeInstall()`. Kommentar über `checkSpace` sagt, dass die Größen auf ihr Limit gedeckelt sind und `copyRelease` nicht mehr kopiert als gezählt.
- `core/cmd/vos-upgrade/run_test.go`: Fake-Hook `afterSpace`; neuer Fall `package grew after the space check` in `TestRefusals` (Paket wächst nach `freeSpace` um 4 Byte → `refused`/`bad_request`, nichts geändert). Gegenprobe: mit dem alten Limit `f.limit` scheitert der Fall (`checksum_mismatch`).

Prüfungen: `./scripts/check` – grün (Exit 0, nichts übersprungen); Protokoll in `.cache/check-r3.log` des Worktrees.

Review-Punkte:
- security [niedrig] TOCTOU der Platzprüfung: behoben – gezählte Größe ist das Limit der Kopie, Test.
- code [niedrig] 1 drei gleiche Abbruch-Blöcke: behoben – `abortBeforeInstall()`.
- code [niedrig] 2 Kommentar über `checkSpace`: behoben.

Hinweise für Reviewer:
- Fehlt eine Datei bei der Prüfung (Größe 0) und taucht vor dem Kopieren auf, endet das als `bad_request` (Limit 0); fehlt sie weiter, wie bisher `files_missing`. Eine geschrumpfte Datei wird normal kopiert und fällt ggf. bei Signatur/Prüfsumme durch.
