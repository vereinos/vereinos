# Datenbankfehler „disk I/O error (6410)“ im Kern beheben

## Ziel
Ohne beschreibbaren Ordner für Zwischendateien scheitern im Kern vereinzelt Schreibvorgänge mit HTTP 500; das macht den Browsercheck unzuverlässig. Danach legt SQLite seine Zwischendateien neben die Datenbank, wo der Kern immer schreiben darf. Der Arbeitsspeicher bleibt dabei auch bei großen Datenbanken klein.

## Ursache (bei der Spezifikation nachgestellt)
- Eine Anweisung, die mitten im Lauf abbrechen kann (Trigger mit `RAISE(ABORT)`, mehrere Zeilen), führt in einer Transaktion ein Anweisungsjournal. Ab etwa 64 KB will SQLite es auf die Platte schreiben. Fehlen `SQLITE_TMPDIR`, `TMPDIR`, `/var/tmp`, `/usr/tmp`, `/tmp` und ein beschreibbares Arbeitsverzeichnis, kommt 6410. SQLite rollt die Transaktion zurück.
- **Prüfprotokoll:** 7 Läufe mit je 3000 `audit.Append` und zufälligen IDs, Container `--read-only` ohne `/tmp`: 0 bis 11 Fehler je Lauf, 6 von 7 Läufen rot. Naheliegende Erklärung (nicht einzeln belegt): Selten teilen sich in mehreren Indizes zugleich Seiten, dann wird das Journal groß genug.
- **Sicher rot:** ein `UPDATE` über alle Zeilen einer 1-MB-Tabelle in `Store.Tx`: 3 von 3 Läufen 6410. Mit `SQLITE_TMPDIR` im Datenordner grün.

## Messung und Entscheidung
Datenbank 476 MB, je ein eigener Prozess, höchster Speicherbedarf (VmHWM):

| Vorgang | Zwischendatei neben der DB | `temp_store(MEMORY)` |
|---|---|---|
| `VACUUM INTO` (Backup, Update-Kopie) | 18 MB | 18 MB |
| `integrity_check` | 15 MB | 15 MB |
| Sortieren der ganzen Tabelle | 24 MB | 570 MB |
| Index anlegen | 19 MB | 565 MB |
| Tabelle neu aufbauen (wie in einer Migration) | 17 MB | 1033 MB |
| `UPDATE` aller Zeilen | 14 MB | 1026 MB |

Mit einer Grenze von 256 MB läuft der Neuaufbau mit Zwischendatei durch; mit `temp_store(MEMORY)` wird der Prozess beendet (Exit 137).

**Entscheidung: Zwischendateien neben die Datenbank, kein `temp_store(MEMORY)`.** Das weicht bewusst von der Kurz-Spec ab („im Arbeitsspeicher, wie beim Chat“): Auf Servern mit 1–2 GB könnte der Kern sonst bei einer Migration abstürzen. `VACUUM INTO` selbst wäre in beiden Fällen unkritisch.

## Umfang
- `core/internal/store`: Vor dem ersten Öffnen einer Datenbank setzt das Paket einmal je Prozess `SQLITE_TMPDIR` auf den absoluten Ordner dieser Datenbank. Es gilt für `Open`, `OpenMigrations`, `OpenExisting` und `OpenReadOnly`. Ein schon gesetztes `SQLITE_TMPDIR` bleibt unverändert.
- Der Weg ist erprobt: `os.Setenv` vor dem ersten Öffnen wirkt (linux/amd64). Der Treiber liest die Umgebung nur einmal, deshalb nicht je Verbindung setzen. Kein `PRAGMA temp_store_directory` (veraltet, globaler Zustand).
- Ist der Ordner später weg oder nicht beschreibbar, sucht SQLite selbst weiter wie bisher. Kein eigener Rückfall.
- Kommentar am Code und Absatz in `doc.go`: warum die Datei und nicht der Speicher.
- **Regressionstest** in Go, zwei Fälle: (a) großes `UPDATE` in `Store.Tx`, (b) viele `audit.Append` mit festem Startwert, der ohne Fix nachweislich rot ist. Er läuft nur, wenn eine Umgebungsvariable den beschreibbaren Datenordner nennt, und prüft zuerst, dass kein anderer Ordner für Zwischendateien da ist (sonst Fehler, kein stilles Grün).
- **Aufruf dazu:** ein kleines Skript baut das Testprogramm und startet es mit `docker run --read-only` ohne `/tmp`, nicht als root, Arbeitsverzeichnis `/`. `scripts/check` ruft es auf; ohne Docker meldet es sichtbar „übersprungen“.
- Normale Unit-Tests: Variable wird gesetzt, vorhandener Wert bleibt.
- Doku: je ein kurzer Absatz in `docs/backup.md` (Zwischendateien, Speicherbedarf) und `docs/browserpruefung.md` (Kern läuft absichtlich ohne `/tmp`).

## Nicht im Umfang
- Datenbankmigration, neue Rechte, Daten oder Abhängigkeiten, `.claude/`, systemd-Units.
- `/tmp` für den Kern in `scripts/browsercheck`; Wiederholen fehlgeschlagener Schreibvorgänge.
- Module, auch `temp_store(MEMORY)` im Chat.

## Akzeptanzkriterien
1. Der Regressionstest ist auf dem Stand vor dem Fix rot mit „disk I/O error (6410)“, in beiden Fällen und in 3 von 3 Läufen. Die Ausgabe steht in `build.md`.
2. Derselbe, unveränderte Test ist mit dem Fix in 3 von 3 Läufen grün.
3. Unit-Test: Ein vorhandenes `SQLITE_TMPDIR` wird nicht überschrieben; ohne Vorgabe zeigt es auf den Ordner der zuerst geöffneten Datenbank.
4. Unit-Test: `PRAGMA temp_store` ist auf jeder Verbindung des Pools nicht MEMORY (2).
5. Speicher nachgemessen mit dem fertigen Code, Datenbank ab 400 MB, Grenze 256 MB: `vos-core backup create` und ein Tabellen-Neuaufbau laufen durch, VmHWM jeweils unter 100 MB. Werte in `build.md`; die Messung kommt nicht in `scripts/check`.
6. Nach Test und Backup liegen keine `etilqs_*`-Dateien im Datenordner.
7. `./scripts/check` ist grün. `./scripts/browsercheck --core` ist in drei Läufen nacheinander grün, ohne „6410“ in `core.log`; der Kern startet dort weiter mit `--read-only` ohne `/tmp`.
8. `git diff` zeigt nichts unter `.claude/`, `modules/`, `packaging/systemd/`, `migrations/` und keine Änderung an `go.mod`/`go.sum`.

## Sicherheit & Datenschutz
- Keine neuen Rechte, Datenarten oder Löschfristen; Modulgrenzen unberührt.
- Zwischendateien können kurz personenbezogene Inhalte enthalten. Das ist heute schon so (auf Servern im privaten `/tmp` bzw. `/var/tmp` des Dienstes). Neu ist nur der Ort: der Datenordner (`0700`) mit denselben Inhalten in `core.db`. SQLite löscht den Dateinamen unter Unix gleich nach dem Öffnen; die Blöcke werden wie bisher nicht überschrieben.
- Backups nehmen nur benannte Dateien auf, Zwischendateien gelangen nicht hinein.
- Der Datenordner braucht bei großen Umbauten kurz zusätzlichen Platz, höchstens in der Größenordnung der Datenbank.

## Später
- `temp_store(MEMORY)` im Chat mit großer Datenbank messen und gegebenenfalls ebenso umstellen.
- Prüfen, ob andere Module ohne `/tmp` oder mit ihrem kleinen `/tmp` (16 MB) an dieselbe Grenze stoßen.
