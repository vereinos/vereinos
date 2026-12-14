## Runde 1
Status: FERTIG
Commits: 5ff34063 docs: bring architektur.md in line with code and docs
Geändert:
- `docs/architektur.md` – Zeilen 1–16 der Spec-Tabelle eingearbeitet, Stand-Zeile unter dem Titel, Schaubild §2 neu; Überschriften `## 1.`–`## 13.` wortgleich (per `diff` gegen `main` geprüft).
- `docs/supervisor.md` – der eine Satz in „PostgreSQL je Modul“ (früher Zeile 274): Architektur „sah früher … vor und beschreibt heute diesen Weg“ statt „die Anpassung folgt“.
Prüfungen: ./scripts/check auf dem committeten Stand 5ff34063 – grün („✓ all checks passed“, `# pass 80`, `# fail 0`, `# skipped 0`). Ein erster Lauf hatte den Web-Teil übersprungen, weil im Worktree `web/node_modules` fehlte. Nach `pnpm install --frozen-lockfile` lief er vollständig. Keine wackligen Tests aufgetreten.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `git diff --stat main` zeigt zusätzlich `factory/backlog.md`, weil `main` seit dem Abzweig zwei Backlog-Commits weiter ist (52c73396). Der Branch selbst ändert nur die zwei Doku-Dateien: `git diff --stat main...HEAD`.
- Links: Alle relativen Links und Anker in `architektur.md` per Skript gegen vorhandene Dateien/Überschriften geprüft; `#4-modul-vertrag`, `#6-ki`, `#13-fahrplan` bestehen. `git grep -n "architektur.md" -- . ':!factory'` verweist sonst nur auf „Abschnitt N“ – Nummern unverändert.
- AK1-grep (`vos-ai \(|eine Instanz|Netz "vos-core"|vos rollback|vos transport|Imkerei: TypeScript|alle fünf Ordner`) findet nichts mehr.
- Schaubild: 75 Zeichen breit (jede Zeile per Python gezählt), Box-Zeichen wie vorher.
- Über die Tabelle hinaus geändert, weil sonst falsch: das Manifest-Beispiel in §4 (Imkerei hatte `postgres`, `core.events.publish`, alte Rechte-Namen; jetzt ein gekürzter Auszug des echten `modules/imkerei/module.json`). Siehe Zeile „§4 Beispiel“.
- Nicht angefasst, obwohl nicht in der Tabelle geprüft: §4 „Nur Kern-API … mit einem eigenen Token“, §6 (Anker `#6-ki`, Ist-Stand stimmt), §8 „Rollback setzt Programm und Konfiguration zurück“.

### Änderungen zur Durchsicht

| Stelle (Abschnitt) | alt (Kurzzitat) | neu (Kurzzitat) | Beleg (Datei:Zeile) |
| --- | --- | --- | --- |
| Kopf | – | „Stand: 2026-12-02, abgeglichen mit Code und Doku.“ | Spec „Umfang“ |
| §2 Bild (Spec 1, 2, 4, 6) | „Netz "vos-core"“, „vos-ai (KI-Gateway …)“, „postgres (eine Instanz …)“, „vos CLI / Web-Terminal → Supervisor“, Modul „termine“, „Ereignisbus“ | Kern als systemd-Dienst (Benutzer vereinos) auf dem Host; `supervisor.sock` zum Supervisor; `http.sock`/`core.sock` je Modul zum Relay; Projekt `vos-<id>` mit Modul, `vos_relay`, `db` nur bei postgres bzw. Volume `vos-mod-<id>-data`; „kein Netz zum Kern“; `vos` → HTTP-API | docs/installation.md:127–129; docs/supervisor.md:173–190, 200–204, 270–272, 298–300; docs/supervisor-schnittstelle.md:5–13; docs/cli.md:3 |
| §2 vos-supervisor (Spec 6, 7) | „macht Backups und führt den Transport … samt Rollback aus“ | Benutzer `vereinos-supervisor`, rootless Docker, sichert Moduldaten, startet Terminal-Container, spielt Modul-Updates im Transport ein und setzt ein Modul bei Fehler zurück, Auftrag über `supervisor.sock` | docs/supervisor.md:440–452; docs/terminal.md:5; docs/architektur.md §8 (Transport-Text, unverändert); docs/supervisor-schnittstelle.md:5 |
| §2 vos-core (Spec 1, 6) | „Go-Binary mit eingebetteter Oberfläche.“ | „systemd-Dienst `vos-core` unter `vereinos` direkt auf dem Host, nicht in einem Container und in keinem Docker-Netz … `vos` nutzt dieselbe HTTP-API“ | docs/installation.md:109, 127; docs/cli.md:3 |
| §2 Ingress (neu, Spec 2, 3) | – | Subdomain `<id>-<zufall>.<kern-host>`, lokal `imkerei-k7m2qx9a.localhost:8300`, kein Pfad-Modus; Kern → `http.sock` des Relays `vos_relay` je Modul | docs/ingress.md:3, 8, 112; docs/supervisor.md:202 |
| §2 Rückweg (neu, Spec 2) | Pfeil „nur Kern-API“ | `http://core:8080` → `core.sock` je Modul; Socket ist die Identität; nur Anmeldung und Modul-APIs; kein Netz zum Kern | docs/ingress.md:20–24; docs/supervisor.md:187, 204; Vorschlag factory/jobs/modul-rueckweg-kern-a5a9/build.md:43 |
| §2 TLS (neu, Spec 3) | – | `"tls": "acme"`: Kern lauscht auf 80/443, eigenes Zertifikat je Host, HTTP-01, kein Wildcard; sonst `"tls": "off"` hinter Proxy | docs/tls.md:3, 37, 208; docs/ingress.md:102–105 |
| §2 Datenhaltung (Spec 4) | „Moduldaten in **PostgreSQL** (eine Instanz, je Modul eigene Datenbank und Rolle)“; „wenn PostgreSQL hängt“ | `sqlite` → Volume `vos-mod-<id>-data` (alle fünf Module); `postgres` → eigene Instanz `db` im Projekt `vos-<id>`, Netz/Volume `vos-db-<id>`; „keine gemeinsame Instanz“; „wenn die Datenbank eines Moduls hängt“ | docs/supervisor.md:186, 272, 298–300, 368–381; modules/*/module.json (`"database": "sqlite"`, z. B. modules/imkerei/module.json:110) |
| §2 Backups (neu, Spec 7) | (im Supervisor-Punkt „macht Backups“) | Module: Supervisor, Kern: `vos-core backup`; age; Identität beim Vorstand, nie auf dem Server; nächtliche Timer; Kopie außer Haus per WebDAV | docs/backup.md:5–6, 10, 12; docs/installation.md:113 |
| §2 Module (Spec 5) | „Sprache frei (Imkerei: TypeScript)“ | „Heute sind alle Module in Go …, Oberflächen in React unter `web/<id>`. Die Sprache ist frei …“ | modules/*/cmd/*/main.go; `ls web` (app, beitraege, chat, finanzen, imkerei, spenden, topbar, ui) |
| §3 Verwaltungsoberfläche (Spec 9) | „beide nutzen dieselbe API“ | + „Verwaltung ist ein eigener Bereich unter `/verwaltung`“ | docs/schreibtisch.md:3 |
| §3 Mitglieder (Frage b) | „Felder erweiterbar durch Module (nur über Verträge)“ | + „– geplant, ein Manifest-Feld dafür gibt es noch nicht“ | sdk/module.schema.json (kein Feld für Mitgliedsfelder) |
| §3 Updates/Upgrades (Spec 8) | „signierte Images“ | Digest-Pin (`image.json`), Vertrauen über signiertes `SHA256SUMS` bzw. signierten Katalog; cosign „gibt es noch nicht“ | docs/supervisor-schnittstelle.md:107, 146; docs/supervisor.md:5 |
| §3 Terminal (Spec 6) | „Web-Terminal (xterm) … mit `vos`-CLI;“ | + „in einem Wegwerf-Container, den der Supervisor startet“ | docs/terminal.md:5 |
| §3 Kern-Dienste (neu, Spec 9) | – | Zeile „Kern-Dienste für Module“: Benachrichtigungen (Web-Push), Postfach, Kalender (Termine kein Modul), Schreibtisch, obere Leiste, E-Mail; dazu Backup | docs/benachrichtigungen.md:11; docs/postfach.md:3; docs/kalender.md:3; docs/schreibtisch.md:3; sdk/topbar.md; docs/e-mail.md:3; core/internal/calendar |
| §4 Beispiel (über Tabelle hinaus) | `"core.roles.read", "core.events.publish"`, `imkerei.voelker.*`, `"database": "postgres"`, `memory_mb: 256` | `"core.helpers.read", "core.notifications.send"`, `imkerei.staende.*`, `"database": "sqlite"`, `memory_mb: 64` | modules/imkerei/module.json:7, 9, 110–111 |
| §4 Eigene Daten (Spec 4) | „Datenbank bleibt … `DROP DATABASE` + Rolle + Volumes“ | sqlite-Volume oder eigene PostgreSQL-Instanz; ohne Daten bleiben Volumes (bei postgres samt Zugangsdaten); `remove --purge` löscht Volumes und `secrets/<id>` | docs/supervisor.md:144, 340–341 |
| §5 Verträge (Spec 10) | „z. B. `member.v1`, `event.v1`“ | „z. B. `notification.v1`, `calendar-event.v1`, `vos-ledger.v1`“ | `ls sdk/contracts/` |
| §5 Ereignisse (Spec 10, Frage c) | „verteilt der Kern; Module abonnieren …“ | „sind geplant … Einen Ereignisbus gibt es noch nicht; `core.events.*` kennt bisher nur die Manifest-Prüfung“ | docs/konzept-spenden.md:52; core/internal/manifest/manifest.go:23–24 |
| §7 `web/ui` (Spec 5) | „für Kern und TypeScript-Module“ | „für die Oberflächen von Kern und Modulen (React unter `web/<id>`)“ | `ls web` |
| §7 i18n (Spec 11) | „`web/app`, `web/chat`, `web/imkerei` und `web/topbar`“, „alle fünf Ordner“ | + `web/beitraege`, `web/spenden`, `web/finanzen`; „alle acht Ordner“ | scripts/check:39 |
| §8 Betrieb (neu, Spec 12) | – | Paket `vereinos`, Dienste `vos-core` (Alias `vereinos.service`), `vos-supervisor`, `vos-docker` (rootless unter `vereinos-supervisor`), keiner in Gruppe `docker`; neue Modul-Versionen über signierten Katalog | docs/installation.md:109, 114, 248–258; docs/supervisor.md:442, 448 |
| §8 CLI (Spec 13) | „`vos stand diff test prod`, `vos transport`, `vos rollback`“ | „`vos stand show`, `diff`, `plan`, `apply` … Eigene Befehle für Transport und Rollback gibt es nicht; den Rückfall erledigen Supervisor und `vos-upgrade`“ | core/cmd/vos/main.go:196; docs/stand.md:99–150, 254, 380, 433 |
| §9 Art. 30/32 (Spec 7) | „Verschlüsselung der Backups“ | „Backups mit age verschlüsselt (Identität nie auf dem Server)“ | docs/backup.md:10, 476 |
| §9 CRA (Spec 8) | „signierte Images“ | Digest-Pin, signiertes `SHA256SUMS`, signierter Katalog (`ssh-keygen -Y`); cosign „gibt es noch nicht“ | docs/installation.md:352–365; docs/supervisor-schnittstelle.md:107 |
| §11 (Spec 16) | – | Zeile Sandstorm: Trennung je App über eigene Hosts, Zufallsteil im Hostnamen | docs/ingress.md:3 |
| §12 Repository (Spec 14) | „Kern (vos-core), Supervisor, CLI“, „Manifest, Code, Oberfläche“, „Verwaltungsoberfläche des Kerns“ | + `vos-upgrade`, Testkern; „Manifest, Go-Code, Dockerfile“; web mit app/topbar/Module/ui; neue Zeilen `packaging/`, `scripts/` | `ls core/cmd` (vos, vos-core, vos-supervisor, vos-testcore, vos-upgrade); `ls modules/*`; `ls web packaging scripts`; CLAUDE.md „Aufbau“ |
| §13 Kern 1, Imkerei (Spec 15) | ohne Häkchen | ✔ | README.md:5; core/internal/{supervisor,oidc,auth,members,roles}; core/cmd/vos; modules/imkerei |
| §13 Kern 2, Kern 3 (Spec 15) | ohne Stand | „(Stand: in Teilen; …)“ mit dem, was es gibt; Transport-Lücken mit Link | docs/stand.md:431–437; docs/backup.md; docs/terminal.md; docs/datenschutz/{auskunft,loeschung,verzeichnis,ki,mcp}.md; docs/import.md; docs/export.md |
| §13 Weitere Module (Spec 15) | „Termine …“ | „(Stand: Beiträge, Chat, Spenden und Finanzen gibt es als Module; Termine sind … der Kalender des Kerns)“ + Satz „Stand insgesamt“ aus der README | README.md:5; docs/kalender.md:3 |
| §2 Backups (Runde 2, Review Code 2 / Security 1) | „Mit dem Paket laufen beide jede Nacht über systemd-Timer, auf Wunsch mit …“ | „… sobald der Backup-Schlüssel einmal eingerichtet ist; ohne ihn gilt ein Lauf als übersprungen“ + Links `backup.md#einmalig-schlüssel-einrichten`, `#zeitplan` | docs/backup.md:12, 14, 165; docs/installation.md:130 |
| §2 Rückweg (Runde 2, Review Code 4) | – | „Den Socket legt der Kern nur an, wenn er den Supervisor-Socket kennt (`supervisor_socket`, im Paket voreingestellt …)“ | docs/ingress.md:28; packaging/maintscripts/postinst:45; docs/installation.md:116 |
| §3 Kern-Dienste (Runde 2, Review Code Frage) | „Dazu das Backup von Kern und Modulen“ | „Eine Backup-Schnittstelle für Module gibt es nicht: Der Supervisor sichert ihre Daten von außen“ | docs/backup.md:5–6; sdk/module.schema.json (kein Backup-Recht) |
| §4 Beispiel (Runde 2, Review Code 1) | ohne Hinweis | „gekürzter Auszug aus `modules/imkerei/module.json`; die Version ist ein Beispielwert“ | modules/imkerei/module.json:3 (`2026.11.20`) |
| §8 Betrieb (Runde 2, Review Code 3) | „richtet drei Dienste ein“ | „richtet die dauerhaft laufenden Dienste … ein. Dazu kommen Einmal-Dienste: nächtliche Backups und die Kopie außer Haus über Timer, das Kern-Update (`vos-core-upgrade`) sowie das Einrichten von Backup-Schlüssel und Kopie außer Haus über Path-Units“ | docs/installation.md:109–113, 125–136; docs/backup.md:155–161; `ls packaging/systemd` |
| supervisor.md „PostgreSQL je Modul“ (Runde 2, Review Code 5) | „(zuerst Imkerei)“ | gestrichen; „Heute nutzt keines der mitgelieferten Module diesen Weg; alle haben `database: "sqlite"`.“ | modules/*/module.json |
| supervisor.md „PostgreSQL je Modul“ | „sieht noch eine gemeinsame Instanz … vor; die Anpassung dort folgt als eigener Schritt“ | „sah früher eine gemeinsame Instanz … vor und beschreibt heute diesen Weg“ | docs/architektur.md §2 (neu) |

Abweichungen Code ↔ Spec: keine gefunden. Kleinigkeiten: Die Spec nennt `core/cmd/vos/main.go:197`, die Befehlsliste steht in Zeile 196. `core/cmd` enthält neben `vos-upgrade` auch `vos-testcore` (Testkern für `scripts/browsercheck`); er steht deshalb mit in §12.

### Entscheidungen des Maintainers (2026-12-02)

- **(a) §1 Ressourcen:** Leitplanke „Ressourcen“ bleibt unverändert, E4 wird nicht ergänzt.
- **(b) §3 „Felder erweiterbar durch Module“:** bleibt, als „geplant“ gekennzeichnet.
- **(c) Ereignisbus:** bleibt in §5 als „geplant“ gekennzeichnet.
- **(d) §13 Fahrplan:** nicht neu geschnitten, nur mit nachgetragenem Stand.
- **(e) Modul-Host:** bleibt wie im Code, `<id>-<zufall>.<kern-host>`.
- **Sandstorm (§11):** der Halbsatz bleibt.

## Runde 2
Status: FERTIG
Commits: 33b26d20 docs: precise backup, services and postgres wording in architecture
Geändert:
- `docs/architektur.md` – §2 Backups (Timer erst mit Schlüssel), §2 Rückweg (`supervisor_socket`), §3 Kern-Dienste (kein Backup-Dienst für Module), §4 Beispiel als Auszug gekennzeichnet, §8 Dienste ohne Zahl; Überschriften `## 1.`–`## 13.` wortgleich (per `diff` gegen `main` geprüft).
- `docs/supervisor.md` – „(zuerst Imkerei)“ gestrichen, Satz zum Ist-Stand ergänzt.
Prüfungen: ./scripts/check auf dem committeten Stand 33b26d20 – grün („✓ all checks passed“, `# pass 80`, `# fail 0`, `# skipped 0`). Keine wackligen Tests aufgetreten, keine Wiederholung nötig.
Review-Punkte:
- Code 1 (§4 Auszug/Version): behoben. Hinweis „gekürzter Auszug … die Version ist ein Beispielwert“, `2026.10.0` bleibt. Begründung: Die echte Version (`2026.11.20`) ändert sich mit jedem Imkerei-Release und wäre danach sofort wieder falsch; der Hinweis veraltet nicht.
- Code 2 / Security 1 (§2 Backups): behoben. Link auf `backup.md#einmalig-schlüssel-einrichten` statt `#einrichten-in-der-verwaltung`, weil der übergeordnete Abschnitt beide Wege (Verwaltung und Terminal) abdeckt; dazu `#zeitplan`, wo „übersprungen“ steht.
- Code 3 (§8 „drei Dienste“): behoben, ohne Zahl. Dauerdienste namentlich, Einmal-Dienste nach Art (Timer: Backups, Kopie außer Haus; Path-Units: Kern-Update, Backup-Schlüssel, Kopie außer Haus einrichten), Link auf „Die Dienste“.
- Code 4 (§2 Rückweg): behoben. Relevant, weil §2 sonst einen Rückweg zusichert, der ohne `supervisor_socket` nicht entsteht; richtig laut ingress.md „Abgleich“, und das Paket setzt den Wert in der ersten `core.json` (postinst:45, installation.md:116). Deshalb der Zusatz „im Paket voreingestellt“, damit es nicht nach Handarbeit klingt.
- Code 5 (supervisor.md „zuerst Imkerei“): behoben.
- Code Frage Zeile 74 (Backup als Kern-Dienst): behoben, umformuliert.
- Fragen (a)–(e) und Sandstorm: vom Maintainer entschieden, nichts geändert (siehe „Entscheidungen des Maintainers“).
Hinweise für Reviewer:
- Diff des Branches weiter nur `docs/architektur.md` und `docs/supervisor.md` (`git diff --stat main...HEAD`).
- Anker `backup.md#einmalig-schlüssel-einrichten` folgt der Überschrift „Einmalig: Schlüssel einrichten“ (backup.md:14).
