# UX-Review Runde 2
## Befunde
Alle Befunde aus Runde 1 sind behoben:
- Befehl nur bei `timeout` (Code geprüft: nur dort wird `sudo vos-core backup keygen` gezeigt); `failed` führt zu erneutem „Eintragen“, `keyExists` zu „Seite neu laden“.
- Timeout-Text in kurzen Sätzen mit klarer Handlung, „nur die neue Identität gilt“, Datei und Ausdruck vernichten, Hilfelink #schluessel.
- „Neu beginnen“ bei `invalid`.
- „Supervisor“ und „Journal“ in der Oberfläche ersetzt; Hilfelink #stand.
- „Später“ in jedem Schritt, Rückfrage beim Verwerfen, Server auf Blatt und Datei, Hilfetexte (Später/Jetzt nicht, nur dieser Browser, Handy) ergänzt.

Neue Punkte:
1. [niedrig] docs/hilfe/de/backup.md (Abschnitte „Schlüssel im Terminal“, „Stand prüfen“) – „Kern und Supervisor“ und „Journal“ stehen noch als Fachbegriffe in der Hilfe. → Bei Gelegenheit umschreiben („Kern und Modulverwaltung“, „Protokoll“); der Befehl `journalctl` darf bleiben.
2. [niedrig] backup.setup.error.timeout – „Seite neu laden“ schließt nur den Dialog und lädt den Stand neu (kein voller Reload); das Ergebnis ist gleich, der Text „lade die Seite neu“ ist verständlich. Kein Handlungsbedarf.

Urteil: OK
