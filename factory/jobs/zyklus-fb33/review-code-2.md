# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (web übersprungen, keine node_modules)
## Befunde
1. [niedrig] docs/versionen.md:96 und SECURITY.md – Der Hotfix-Weg nennt nur Codeberg-Push/Release als Veröffentlichung; ein Hinweis auf die Meldung an die Meldenden ist nicht nötig, kein Widerspruch. → keine Änderung.

Geprüft ohne Beanstandung:
- Anker: `#support-fenster`, `#module`, `#später`, `#hotfix-weg`, `#stabilität-der-sdk-verträge` existieren als Überschriften in versionen.md. `installation.md#neue-modul-versionen-ohne-neues-paket` (Zeile 248) und `#release-bauen-maintainer` sind vorhanden. `abnahme-debian-vm.md` existiert.
- Konsistenz versionen.md und SECURITY.md: Vorige Linie 3 Monate, nur kritisch und hoch, nur Kern-Paket; Übergangslinie 2026.12 mit gleicher Frist; Modul-Absatz inhaltlich gleich; Fristen 72 h und 7 Tage gleich; „Sicherheitsupdates des Kerns getrennt“ widerspricht dem Modul-Absatz nicht.
- Hotfix-Weg: Sperrfrist (Schritt 1) steht vor allen Veröffentlichungsschritten, „zuerst auf main“ ist entfernt, Backlog-Eintrag erst nach Veröffentlichung.
Urteil: OK
