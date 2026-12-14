# UX-Review Runde 2
Geprüft: Commit e9d14b3 gegen review-ux-1.md.

## Befunde
Alle mittleren Befunde aus Runde 1 sind behoben:
- Befund 1 (Fehlertexte): Jeder Code in `backup.offsite.code.*` (de/en) nennt jetzt den nächsten Schritt, auch der neue Code `remote_conflict` (kein Ersetzen, nichts übertragen, prüfen lassen, Hilfe verweist weiter). `remote_conflict` ist in `OFFSITE_CODES` ergänzt.
- Befund 2 (Hilfe): „Wenn es nicht klappt“ ordnet jeden Code einem Handgriff zu, „Abschalten“ nennt den Befehl und sagt, dass die Dateien auf dem Speicher bleiben; en-Seite hat dieselben Abschnitte.
- Befund 3 (Terminal): Hilfe und `backup.offsite.off` sagen, dass Einrichten vorerst nur im Terminal geht, verweisen an die technische Betreuung und nennen den geplanten Assistenten, ohne Termin.
- Befund 4/5 (Beispiele, Platzhalter): drei Beispiel-URLs (Nextcloud, Storage Box, NAS), Großbuchstaben-Platzhalter, Hinweis auf zwei Passwortabfragen und englische Ausgabe („the connection works“). Ordner vorher anlegen steht drin.
- Befund 7: `pending` und `stale` nennen keine falschen Zeitangaben mehr.

1. [niedrig] docs/hilfe/de/backup-ausser-haus.md – Die Handgriffe nennen `--replace` ohne den vollen Befehl; ein Laie muss ihn aus „Einrichten“ zusammensetzen. → Optional ein Satz: „Wiederhole den Einrichtungsbefehl mit `--replace`.“
2. [niedrig] `backup.offsite.code.failed` – „darunter“ ist von der Kartenposition abhängig. → Bei Gelegenheit neutral formulieren („unten auf dieser Seite“).

Urteil: OK
