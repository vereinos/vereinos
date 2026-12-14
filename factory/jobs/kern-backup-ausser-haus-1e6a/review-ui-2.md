# UI-Review Runde 2
Geprüft: Commit e9d14b3, nur Oberfläche (`admin-backup.tsx`, `lib/backup.ts`, `locales/{de,en}.json`, Test) gegen review-ui-1.md.

## Befunde
1. [erledigt] Befund 2 (role="alert"): `role="alert"` steht nur noch am Fehlertext (`view === 'failed'`, admin-backup.tsx:260); Zustände off/unknown/pending/stale/ok sind statisch ohne Rolle. Entschärft, kein Dauer-Alarm beim Laden.
2. [erledigt] Befund 3 (48 Stunden): `backup.offsite.stale` nennt keine Zahl mehr (de + en), der Parameter `hours` und der Import `MAX_AGE_HOURS` sind entfernt.
3. [erledigt] Befund 4 (Begriff): `system.check.backup_offsite` und `system.area.backup_offsite` heißen nun „Kopie außer Haus“ / „Off-site copy“, wie der Abschnitt. Keine Reste von „Backup außer Haus“ im Quelltext.
4. [niedrig] Neue Fehlertexte sind länger (z. B. `remote_conflict`, `quota`); sie stehen in einem Absatz ohne feste Breite und brechen in einspaltigem Fluss um, ebenso der Befehl (`wrap-anywhere`). Neuer Code `remote_conflict` ist in `OFFSITE_CODES`, de und en vorhanden, Test deckt ihn ab. Keine Folgen für Layout, Tokens, Kontrast oder Fokus; Texte kommen weiter über i18n. Nur vermerkt.
5. [niedrig] Der Text `failed` verweist auf „den Befehl darunter“; er steht tatsächlich direkt darunter (Absatz `journal`), passt. Nur vermerkt.

Keine neuen hohen oder mittleren Befunde.

Urteil: OK
