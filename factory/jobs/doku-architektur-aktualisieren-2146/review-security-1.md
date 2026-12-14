# Security-Review Runde 1
## Befunde
1. [niedrig] docs/architektur.md:76 (§2 „Backups“) – „Mit dem Paket laufen beide jede Nacht über systemd-Timer“ sagt nicht, dass die Läufe ohne eingerichteten Schlüssel (`/etc/vereinos/backup-recipients.txt`) nur als „übersprungen“ gelten (installation.md „Die Dienste“, backup.md:12). Wer nur das Architekturdokument liest, könnte nach der Installation von nächtlichen Backups ausgehen, die es noch gar nicht gibt. → Halbsatz ergänzen, etwa „sobald der Schlüssel einmal eingerichtet ist ([Backup](backup.md#einrichten-in-der-verwaltung))“. Nicht blockierend.

## Ohne Befund geprüft
- Isolation/Rückweg (§2): `http://core:8080` → Relay → `core.sock` je Modul, Socket als Identität, nur Anmeldung und Modul-APIs, „kein Netz zum Kern“ und „Module ohne ingress“ (implizit „ein Modul mit `ingress`“) stimmen mit docs/ingress.md#rückweg, sdk/kern-erreichen.md und supervisor.md „Härtung“ (Zeile 188) überein. Die Client-Anmeldung mit `client_id`/`client_secret` widerspricht dem nicht, und §4 „eigener Token“ bleibt stimmig.
- Härtung im Schaubild („Grenzen, read-only, rootless“): read_only, cap_drop ALL, no-new-privileges, Benutzer 65532, rootless Docker belegt (supervisor.md:173–196, 440–452).
- rootless Docker/Gruppen (§8 „Betrieb“): „keiner der Benutzer ist in der Gruppe `docker`“ entspricht installation.md „Benutzer“; Kern spricht nie mit Docker (installation.md „vos-docker“).
- Signaturen (§3, §9 CRA): Digest-Pin über `image.json`, Vertrauen über signiertes `SHA256SUMS` bzw. signierten Katalog (`ssh-keygen -Y`), cosign ausdrücklich „gibt es noch nicht“, genau wie in supervisor-schnittstelle.md:107/146 und installation.md#signieren. Die frühere Formulierung „signierte Images“ ist das Zuviel-Versprechen, und die neue Fassung entfernt es.
- TLS (§2): ACME auf 80/443, HTTP-01, Zertifikat je Host, kein Wildcard, sonst `tls off` hinter Proxy, deckungsgleich mit tls.md:3/37/208.
- Backups (§2, §9): age, Identität beim Vorstand und nie auf dem Server, WebDAV-Kopie, Supervisor für Module bzw. `vos-core backup` für den Kern, wie backup.md:5–12. Kein Hinweis, der den Schlüssel auf den Server legt.
- Datenhaltung/Löschung (§2, §4): sqlite-Volume bzw. eigene PostgreSQL-Instanz mit internem Netz `vos-db-<id>`; `remove --purge` löscht Volumes und `secrets/<id>`; „ohne Daten bleiben Zugangsdaten“ korrekt benannt.
- KI (§2 Kasten „KI-Gateway“): Kern-Paket `core/internal/ai` vorhanden, §6 Ist-Stand und Pseudonymisierung unverändert, also kein neues Versprechen.
- Ereignisbus/`core.events.*`: als „geplant, gibt es noch nicht“ gekennzeichnet; Mitgliedsfelder durch Module ebenfalls als „geplant“ markiert.
- Manifest-Beispiel §4: Felder `id`, `name`, `image`, `ingress`, `permissions` (`core.members.read`, `core.helpers.read`, `core.notifications.send`), `database: sqlite`, `resources` (64 MB, 0.5), `egress: false` stimmen wörtlich mit modules/imkerei/module.json überein. `imkerei.staende.lesen/schreiben` sind echte Rechte (gekürzte Liste). Keine Geheimnisse.
- Öffentlichkeit: keine echten Hostnamen oder IP-Adressen, keine Pfade der Entwicklungsmaschine, kein Schlüsselmaterial und keine Fingerabdrücke. Das Beispiel `imkerei-k7m2qx9a.localhost:8300` steht schon in ingress.md. Neue Personennamen oder E-Mail-Adressen gibt es nicht („oerm“ und `codeberg.org/oerm/…` standen schon vorher drin und sind öffentlich).
- Angriffsfläche: keine offenen Lücken beschrieben. Die Pfade unter `/run/vereinos-supervisor` und die Allowlist stehen bereits in der öffentlichen Fach-Doku und bringen keinen zusätzlichen Vorteil.
- supervisor.md:274: nur der Verweissatz geändert, ohne Sicherheitswirkung.
- Lieferkette: keine neuen Abhängigkeiten (nur Doku).
Urteil: OK
