# Verarbeitungsverzeichnis: Backups (Kern und Module)

**Zweck:** Wiederherstellung der Daten nach Plattenschaden, Bedienfehler, Angriff oder missglücktem Update (Sicherheit der Verarbeitung, Art. 32 Abs. 1 lit. b und c DSGVO: Verfügbarkeit und rasche Wiederherstellung). Die Backups werden zu keinem anderen Zweck gelesen.

**Betroffene:** alle, deren Daten im Kern oder in einem Modul mit PostgreSQL liegen: Mitglieder, Kontoinhaber, Empfänger von Postfach-Dokumenten, Personen im Prüfprotokoll, Betroffene der Module.

**Datenarten:**

- *Kern-Backup* (`vereinos-core-<zeit>.tar.age`): eine vollständige Kopie von `core.db` (alle Datenarten der übrigen Verzeichnisse des Kerns, z. B. [Anmeldung](anmeldung.md), [Prüfprotokoll](pruefprotokoll.md), [Postfach](postfach.md)), der Schlüssel `core.key` und die PDFs des Postfachs, die die Datenbank nennt.
- *Modul-Backup* (`vereinos-module-<id>-<zeit>.tar.age`): der Abzug der PostgreSQL-Datenbank des Moduls (alle Datenarten aus dem Beitrag des Moduls zum Verarbeitungsverzeichnis). Zugangsdaten der Datenbank sind nicht enthalten.
- Je Backup außerdem `manifest.json` (Art, Zeitpunkt, Programm- und Schemaversion, Modul-ID und -Version, Image-Digests) und Prüfsummen. Keine personenbezogenen Daten darin.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. c DSGVO (Pflicht zu geeigneten technischen Maßnahmen, Art. 32) und lit. f (berechtigtes Interesse des Vereins, seine Unterlagen nicht zu verlieren); für die Daten selbst gilt die Rechtsgrundlage ihrer ursprünglichen Verarbeitung.

**Frist:** `--keep-days`, Standard **14 Tage** (wie bei Stockkarte). Nach jedem neuen Backup löscht der Befehl ältere derselben Art auf dem Server; die 3 neuesten bleiben immer, damit nach einer Pause nicht alle Backups fehlen (dann können sie älter als 14 Tage sein). Kopien außer Haus (Laptop, Cloud) löscht der Verein selbst nach derselben Frist; das gehört in seine Abläufe.

**Löschung (Art. 17):** Ein gelöschtes Mitglied bleibt in den Backups, bis diese mit der Frist wegfallen; ein einzelner Datensatz lässt sich aus einem verschlüsselten Backup nicht entfernen. Das ist zulässig, solange die Backups nur der Wiederherstellung dienen, gesichert sind und nach kurzer Frist gelöscht werden. **Nach einer Wiederherstellung** sind alle Löschungen seit dem Zeitpunkt des Backups rückgängig gemacht: Sie müssen erneut ausgeführt werden. `restore` weist darauf hin; welche es waren, zeigen die Einträge `member.erase` und `account.delete` im Prüfprotokoll des alten Stands. Ein automatisches Wiederholen folgt später.

**Empfänger:** keine. Die Backups liegen auf dem Server und, als Kopie, an einem vom Verein gewählten Ort außer Haus. Wer sie dort speichert (z. B. ein Cloud-Anbieter), sieht nur verschlüsselte Dateien; ein Vertrag zur Auftragsverarbeitung ist trotzdem zu prüfen.

**Schutz:**

- Verschlüsselt mit [age](https://age-encryption.org) an die öffentlichen Schlüssel in `/etc/vereinos/backup-recipients.txt`, standardmäßig hybrid gegen Quantenrechner (ML-KEM-768 mit X25519). Der geheime Schlüssel (Identität) liegt **nie auf dem Server** und nie im Backup, sondern im Passwortmanager und auf Papier beim Vorstand. Der Server kann seine eigenen Backups nicht lesen, auch ein Angreifer mit Root-Rechten nicht.
- `core.key` liegt im verschlüsselten Kern-Backup, damit ein Backup vollständig wiederherstellbar ist (Codes der Authenticator-Apps, Prüfprotokoll, Postfach). Die Trennung, die früher empfohlen war, übernimmt die Verschlüsselung mit der Identität außerhalb des Servers.
- Jeder Block ist authentisiert; Änderungen, abgeschnittene Dateien und falsche Prüfsummen erkennt `verify` und `restore` (Exit-Code 3).
- Zielordner `0700` und Dateien `0600`, je eigener Dienstbenutzer für Kern und Supervisor; keiner liest die Daten des anderen.
- **Klartext auf der Platte** gibt es nur kurz: der Schnappschuss der Datenbank in `<data_dir>/.backup-…/`, der Abzug des Moduls in `<supervisor-dir>/backup-tmp/`, beim Prüfen die Datenbankkopie in einem Temp-Ordner und beim Wiederherstellen des Kerns `<data_dir>/.restore-…/`, alle `0700`, im selben Schutz wie die Originaldaten, und nach jedem Lauf gelöscht (auch nach einem Fehler, nach Strg+C und nach `SIGTERM`). Reste eines harten Abbruchs (`SIGKILL`, Stromausfall) löscht der nächste Lauf derselben Art: `.backup-…` das nächste `vos-core backup create`, `.restore-…` das nächste `restore`, `backup-tmp/dump-*` das nächste `vos-supervisor backup create` oder `restore`. Nur die Datenbankkopie von `vos-core backup verify` im Temp-Ordner des Systems bleibt dann liegen, bis das System ihn leert (unter Debian 13 ist `/tmp` ein tmpfs: beim Neustart, sonst nach 10 Tagen). Ein Modul-Restore liest direkt aus dem entschlüsselten Strom.
- **`before-restore-<zeit>/`**: Bei einer Wiederherstellung des Kerns verschiebt `restore` den bisherigen Stand dorthin, statt ihn zu löschen. Der Ordner enthält personenbezogene Daten und muss nach der Kontrolle gelöscht werden; `restore` sagt das und nennt den Befehl.
- **Logs:** nur Art, Modul-ID, Dateiname, Größe, Dauer und Fehlerart; nie Inhalte, Pfade von Zugangsdaten oder Schlüssel. Meldungen von `pg_restore` (die Datensätze zitieren können) gibt der Supervisor nicht aus.
- **Prüfprotokoll:** `backup.create` und `backup.restore` (Akteur `system/cli`, Ziel `backup/<dateiname>`); Modul-Backups protokolliert der Supervisor nur in seinem Log, da er das Prüfprotokoll des Kerns nicht erreicht.
- Nur lokal auf dem Server per Kommandozeile; kein HTTP- oder Socket-Endpunkt.

**Technik:** Paket `core/internal/backup` (Format, Verschlüsselung, Prüfsummen, Rotation), Befehle `vos-core backup` (`core/cmd/vos-core/backup.go`) und `vos-supervisor backup` (`core/internal/supervisor/backup.go`). Bedienung: [Backup und Wiederherstellung](../backup.md).
