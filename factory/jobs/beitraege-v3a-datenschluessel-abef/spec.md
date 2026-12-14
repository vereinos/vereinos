# Beiträge V3a: Modul-Datenschlüssel aus dem Kern und Restore-Markierung

## Ziel
Module wie Beiträge müssen IBANs verschlüsseln, aber nicht mit einem Schlüssel aus ihrem eigenen Volume (E1). Danach leitet der Kern je Modul einen festen Datenschlüssel aus `core.key` ab, der Supervisor legt ihn als `/run/secrets/data_key` ab. Außerdem erfährt das Modul über `/run/secrets/restored_at`, dass seine Daten aus einem Backup oder dem Update-Schnappschuss zurückgespielt wurden (Grundlage der Einzugssperre in B3a).

## Umfang
- **Manifest (opt-in):** neues Feld `"data_key": true` in `sdk/module.schema.json` und `manifest.Manifest` (`DataKey bool`). Nur solche Module bekommen Datenschlüssel und Markierung (Datensparsamkeit, keine Änderung an bestehenden Compose-Dateien). Kein Einwilligungspunkt beim Update.
- **Ableitung im Kern:** `core/internal/oidc/keys.go` bekommt `ModuleDataKey(coreKey []byte, moduleID string) ([]byte, error)` über das vorhandene `deriveKey`, Info `"vereinos module data v1" + "\x00" + moduleID`, 32 Byte. Label ist unveränderlich (Kommentar wie bei `pairwiseInfo`). Ungültige Modul-ID → Fehler.
- **Kern → Supervisor:** `modules.JobRequest` bekommt `DataKey []byte`; `StartJob` sendet `data_key` (base64url ohne Padding, 43 Zeichen) bei `install` **und** `update`, wenn das Manifest es verlangt. Gesetzt in `core/cmd/vos-core/modules_wiring.go`, wo heute `SignIn` entsteht. Der Kern speichert den Schlüssel nicht und loggt ihn nie.
- **Supervisor:** `jobRequest.DataKey *string`, geprüft mit `^[A-Za-z0-9_-]{43}$`, nur bei `install`/`update` erlaubt (sonst `400` wie die übrigen Feldregeln in `jobs.go`/`transport.go`). Schreibt `secrets/<id>/data_key` (Rohbytes, 0644 wie `db_password`, Verzeichnis 0700). Liegt schon eine Datei mit **anderem** Inhalt da, bricht der Job ab mit Code `data_key_changed` (kein stilles Überschreiben; Behandlung des Falls ist V3b). Gleicher Inhalt → nicht neu schreiben.
- **Compose:** `data_key` und `restored_at` als Compose-Secrets (Datei aus `secrets/<id>/`), im Dienst als `/run/secrets/data_key` bzw. `/run/secrets/restored_at`, zusätzlich `VOS_DATA_KEY_FILE` und `VOS_RESTORED_AT_FILE`. `composeInputs` liest beides beim Update wieder ein (wie Sign-in).
- **Restore-Markierung:** `secrets/<id>/restored_at` wird bei Installation leer angelegt, falls nicht vorhanden. Inhalt danach: eine Zeile RFC 3339 UTC = **Datenzeit**. Geschrieben bei `vos-supervisor backup restore` (Postgres und SQLite; Datenzeit = `Manifest.CreatedAt` des Backups) und beim Zurückspielen des Update-Schnappschusses in `restoreSnapshot` (Datenzeit = `updateMarker.StartedAt`). Geschrieben, solange das Modul gestoppt ist und **bevor** es wieder startet, in-place (gleiche Inode), damit der Bind-Mount den neuen Inhalt sieht; Annahme für Module: leer = nie zurückgespielt, unlesbar = „jetzt zurückgespielt“ (fail-safe), dokumentiert.
- **Entfernen:** `data_key` wird mit `removeSignInSecret`-Logik bei jedem Entfernen gelöscht (deterministisch, bei Neuinstallation gleich). `restored_at` bleibt ohne `--purge` stehen (wie die Publisher-Markierung), mit `--purge` weg (`secretFiles`/`removeSecretsDir`).
- **Doku:** neu `sdk/datenschluessel.md` (Vertrag für Module: Dateien, Format, leer/unlesbar, nicht im Backup, VM-Schnappschüsse am Supervisor vorbei werden nicht erkannt, kein Schutz gegen übernommenen Server); Verweis in `sdk/pflicht-endpunkte.md` oder Modul-Doku-Index.
- **Migration 0049:** wird nicht gebraucht (nichts im Kern gespeichert) – zurückgeben.

## Nicht im Umfang
- Kein stiller neuer `core.key`, `--new-core-key`, `docs/backup.md`-Verlustbeschreibung (V3b).
- Rotation von `core.key`, `/vos/rekey` (später, eigener Kern-Job).
- `settings.key_check`, `restore_ack`, Sperren im Modul (B2a, B3a). Pseudonyme (V1).
- Datenschlüssel bei Installation ohne Kern (`vos-supervisor install --manifest`): siehe AK 7.
- Transport Test→Prod: Prod-Kern sendet seinen eigenen Schlüssel; keine Sonderbehandlung.

## Akzeptanzkriterien
1. `ModuleDataKey`: tabellengetriebener Test mit festem Testvektor (Golden-Wert für festen `core.key` und `beitraege`), verschiedene IDs → verschiedene Schlüssel, falsche Kernschlüssel-Länge und ungültige ID → Fehler; Ergebnis ≠ Pairwise- und Signatur-Schlüssel.
2. Schema/Manifest: `"data_key": true` validiert (`vos module validate`), Nicht-Boolean wird abgelehnt; `./scripts/check` grün.
3. `StartJob` sendet `data_key` bei Install und Update eines Moduls mit `data_key: true`, sonst nie (Test mit Test-Supervisor-Server); der Wert ist `ModuleDataKey(core.key, id)`.
4. Supervisor lehnt `data_key` mit falschem Muster oder bei anderen Aktionen (`remove`, `backup`, `transport`) mit `400` ab (Tabellentest in `jobs_test.go`).
5. Install schreibt `secrets/<id>/data_key` (32 Byte, Modus 0644, Verzeichnis 0700) und ein leeres `restored_at`; `compose.json` enthält beide Secrets und `VOS_DATA_KEY_FILE`/`VOS_RESTORED_AT_FILE`; ein Modul ohne `data_key` bleibt unverändert (Golden-Test in `compose_test.go`).
6. Remove → Install mit gleichem `core.key` ergibt denselben Schlüssel; Update mit abweichendem Schlüssel bricht vor jeder Änderung mit `data_key_changed` ab, Datei unverändert.
7. Install/Update eines `data_key`-Moduls ohne Schlüssel (CLI ohne Kern): Install bricht mit verständlicher Meldung ab („über den Kern installieren“); Update per CLI behält die vorhandene Datei aus `compose.json`.
8. `backup restore` (SQLite und Postgres, Integrations- oder Fake-Docker-Test) schreibt die Backup-Zeit nach `restored_at`, bevor das Modul startet; Inode bleibt gleich.
9. Rollback mit Zurückspielen des Update-Schnappschusses (Volume und Datenbank) schreibt `StartedAt` der Update-Markierung nach `restored_at`; Rollback ohne Daten und abgebrochener Restore schreiben nichts.
10. Weder Modul-Backup noch Update-Schnappschuss enthalten `data_key` oder `restored_at` (Test über die Einträge des Archivs bzw. `snapshot/volume.tar`); der Supervisor-Code öffnet nirgends `core.key` (Test/grep in `imports_test.go`-Art).
11. Remove ohne `--purge` löscht `data_key`, behält `restored_at`; `--purge` löscht beide und `secrets/<id>`.
12. Kein Log und keine Fehlermeldung enthält den Schlüssel (Test fängt slog-Ausgabe und Job-Fehler bei Install/Update/`data_key_changed` ab).

## Sicherheit & Datenschutz
- Schlüssel hängt nur an `core.key` und Modul-ID; jedes Modul bekommt nur seinen eigenen. Der Supervisor sieht nur den abgeleiteten Schlüssel, nie `core.key`.
- Der Schlüssel liegt außerhalb des Modul-Volumes, also nicht im Modul-Backup und nicht im Update-Schnappschuss; wer ein Modul-Backup stiehlt, kann IBANs nicht lesen. Wiederherstellung braucht das Kern-Backup mit `core.key`.
- Kein Schutz gegen einen übernommenen Server – so in `sdk/datenschluessel.md`.
- Keine personenbezogenen Daten; `restored_at` ist nur ein Zeitpunkt. Keine Löschfrist nötig; Löschung beim Entfernen wie oben.
- Modulgrenze: Module lesen nur die beiden Dateien; kein neuer Kern-Endpunkt.

## Vorbild
systemd-Credentials (`LoadCredential`) und Docker-Secrets: Geheimnis als Datei, nur lesbar für den Dienst, getrennt von den Daten. HKDF-Ableitung je Mandant wie die vorhandenen paarweisen `sub` in `oidc/keys.go`.

## Später
V3b (`--new-core-key`, `docs/backup.md`), Rotation von `core.key` mit `/vos/rekey`, Markierung auch für Module ohne `data_key`, falls weitere Module sie brauchen.
