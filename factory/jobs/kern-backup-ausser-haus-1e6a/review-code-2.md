# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Exit 0); `go test -count=1 ./core/internal/offsite/... ./core/internal/backupstatus/ ./docs/hilfe/` – grün.

Geprüft: Merge 8171371 (nur Dateien aus main, keine Konflikte in Job-Code erkennbar) und e9d14b3.

## Befunde
1. [niedrig] core/internal/offsite/push.go (Vorabvergleich) – Ein dauerhaft untergeschobener Name blockiert alle weiteren Uploads und die Rotation, bis jemand eingreift. → Gewollt (Fail-closed, laut Doku/Hilfe „Wenn es nicht klappt“ beschrieben); kein Handlungsbedarf.
2. [niedrig] core/internal/offsite/webdav.go statusCode – 412 wird für jede Operation zu `remote_conflict`. → Nur MOVE sendet Vorbedingungen, daher unkritisch.
3. [niedrig] Test „move never replaces“ und `TestRemoteConflict` laufen gegen den Fake; ob Nextcloud/Storage Box `Overwrite: F` mit 412 beantworten, bleibt VM-Abnahme (vom Builder benannt). → In der Abnahme prüfen.

Korrektheit: Vorabvergleich läuft vor dem ersten PUT und vor der Rotation; `.sha256` wird nur bei Fehlen hochgeladen (Wiederaufnahme nach Abbruch zwischen Archiv und Prüfsumme funktioniert); Zukunfts-Zeitstempel werden weder hochgeladen noch bei den 3 neuesten gezählt, bleiben liegen; verwaiste `.sha256` werden von der Rotation gelöscht und gezählt; Race zwischen Vergleich und MOVE fängt `Overwrite: F` ab. Tests prüfen Verhalten (nur PROPFIND, Zielinhalt bytegleich, Log-Anzahl). Code in `Codes` ergänzt, `hasKey` entfernt, kein toter Code gefunden.

Urteil: OK
