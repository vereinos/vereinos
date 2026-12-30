# VereinOS – Architektur

Stand: 2026-12-02, abgeglichen mit Code und Doku.

Open-Source-Plattform für Vereine in Europa: ein schlanker, stabiler Kern und viele kleine Module, alle im selben Repository, jedes im Betrieb sauber getrennt. Vorbild ist Home Assistant OS (Supervisor + Add-ons), mit einem Unterschied: Die Module des **offiziellen Katalogs** sind **Teil des Projekts**. Module anderer Anbieter kann ein Verein zusätzlich selbst abonnieren (Katalog-Adresse und Schlüssel im Browser, Abruf etwa stündlich und beim Öffnen der Modulseite, gekennzeichnet als „Nicht von VereinOS“, [Kataloge Dritter](supervisor-schnittstelle.md#kataloge-dritter)); eine zentrale Freigabe von Anbietern gibt es bewusst nicht.

Dieses Dokument ist die Grundlage für alle Entwickler und für die Agenten der Softwarefabrik. Änderungen daran sind Architekturentscheidungen und gehen immer an einen Menschen.

## 1. Leitplanken (in dieser Reihenfolge)

1. **Stabilität** – ein Modul kann den Kern nie zum Absturz bringen, auch nicht beim Entfernen.
2. **Sicherheit** – geringste Rechte überall; Security by Design und by Default.
3. **Performance** – der Kern antwortet auch dann schnell, wenn ein Modul hängt.
4. **Ressourcen** – läuft auf einem kleinen VPS (2 vCPU, 4 GB RAM) mit Kern + 5 Modulen.
5. **Datensparsamkeit** – nur speichern, was ein Zweck braucht; jede Datenart hat Löschfrist.

Wenn zwei Ziele kollidieren, gewinnt das weiter oben stehende.

## 2. Systembild

```
 Browser / PWA (macOS, Windows, Linux, Android, iOS)
        │ HTTPS: Kern-Host und je Modul <id>-<zufall>.<kern-host>
 ┌──────▼─────────────────────────────────────────────────────────────────┐
 │ Debian-Host                                                            │
 │                                                                        │
 │  vos-core (Go, systemd, Benutzer vereinos)  ◀── vos CLI (HTTP-API)     │
 │   • Oberfläche (React, eingebettet), Kern-API, Kern-Dienste            │
 │   • Anmeldung (OIDC-Provider, Passkeys), Mitglieder, Rollen            │
 │   • Ingress-Proxy zu den Modul-Oberflächen, TLS optional (ACME)        │
 │   • KI-Gateway, MCP-Gateway, DSGVO-Werkzeuge, Prüfprotokoll            │
 │   • Kerndaten in SQLite unter /var/lib/vereinos                        │
 │     │ supervisor.sock              http.sock │    │ core.sock          │
 │     ▼                                        │    │ (Rückweg)          │
 │  vos-supervisor (Go, systemd)                │    │                    │
 │   einziger Zugriff auf Docker (rootless,     │    │                    │
 │   Dienst vos-docker): Module, ihre           │    │                    │
 │   Backups, Terminal-Container                │    │                    │
 │     │ docker compose                         │    │                    │
 │  ┌──▼── Projekt vos-<id>, eines je Modul ────▼────▲─────────────────┐  │
 │  │ Modul <id> (Go) ◀── Netz vos-mod-<id> ──▶ vos_relay (Sockets)    │  │
 │  │    │ Netz vos-db-<id>                                            │  │
 │  │    ▼                                                             │  │
 │  │ db (nur postgres) – oder bei sqlite: Volume vos-mod-<id>-data    │  │
 │  └──────────────────────────────────────────────────────────────────┘  │
 │   je Modul: Grenzen, read-only, rootless, kein Netz zum Kern           │
 └────────────────────────────────────────────────────────────────────────┘
```

- **vos-supervisor** – kleines Go-Binary als systemd-Dienst unter dem Benutzer `vereinos-supervisor`. Nur er spricht mit Docker, einem rootless Docker unter seinem Benutzer ([Supervisor](supervisor.md#betrieb-mit-rootless-docker-debian-13)). Er installiert, startet, aktualisiert und entfernt Module, sichert ihre Daten und startet die Container des Web-Terminals ([Terminal](terminal.md)). Beim Transport Test → Produktion spielt er die Modul-Updates als einen Auftrag ein und setzt ein Modul bei einem Fehler zurück (Abschnitt 8). Der Kern fragt und beauftragt ihn über den Unix-Socket `supervisor.sock` ([Schnittstelle für den Kern](supervisor-schnittstelle.md)). Kein Modul kann ihn erreichen.
- **vos-core** – Go-Binary mit eingebetteter Oberfläche. Es läuft als systemd-Dienst `vos-core` unter dem Benutzer `vereinos` direkt auf dem Host, nicht in einem Container und in keinem Docker-Netz ([Die Dienste](installation.md#die-dienste)). Mit Docker spricht es nie. Enthält nur, was jeder Verein braucht (Abschnitt 3). Die CLI `vos` nutzt dieselbe HTTP-API wie die Oberfläche ([CLI](cli.md)).
- **Ingress** – Jede Modul-Oberfläche hat eine eigene Subdomain `<id>-<zufall>.<kern-host>`, lokal etwa `imkerei-k7m2qx9a.localhost:8300`. Einen Pfad-Modus gibt es nicht. Der Kern reicht die Anfragen über den Unix-Socket `http.sock` an das Relay `vos_relay` weiter, das je Modul im selben Compose-Projekt läuft ([Ingress](ingress.md), [Relay](supervisor.md#relay)).
- **Rückweg** – Ein Modul mit `ingress` erreicht den Kern unter `http://core:8080`. Das Relay reicht die Verbindung an einen Unix-Socket `core.sock` des Kerns weiter, einen je Modul. Der Socket ist die Identität des Moduls. Erreichbar sind nur die Anmeldung (Token, UserInfo, JWKS, Discovery) und die Modul-APIs ([Rückweg](ingress.md#rückweg), [Den Kern erreichen](../sdk/kern-erreichen.md)). Den Socket legt der Kern nur an, wenn er den Supervisor-Socket kennt (`supervisor_socket`, im Paket voreingestellt; [Abgleich](ingress.md#rückweg)). Ein Netz zum Kern hat kein Modul.
- **TLS** – Mit `"tls": "acme"` lauscht der Kern selbst auf Port 80 und 443. Er holt für den Kern-Host und jeden Modul-Host ein eigenes Zertifikat bei Let's Encrypt (HTTP-01, kein Wildcard). Mit `"tls": "off"` steht ein eigener Proxy davor ([TLS](tls.md), [Zertifikate](ingress.md#zertifikate)).
- **Datenhaltung** – Kerndaten in **SQLite** (eine Datei unter `/var/lib/vereinos`, kein eigener Dienst; Treiber `modernc.org/sqlite` ohne cgo). Der Kern läuft so auch, wenn die Datenbank eines Moduls hängt oder aktualisiert wird. Moduldaten wählt das Manifest mit `database`: Bei `sqlite` liegen sie im Volume `vos-mod-<id>-data`; so ist es heute bei allen fünf Modulen. Bei `postgres` bekommt das Modul eine **eigene PostgreSQL-Instanz** als Dienst `db` in seinem Projekt `vos-<id>`, mit Netz und Volume `vos-db-<id>` ([PostgreSQL je Modul](supervisor.md#postgresql-je-modul)). Eine gemeinsame Instanz für alle Module gibt es nicht. Migrationen laufen nur vorwärts; der Rückweg ist das Backup vor jedem Transport.
- **Backups** – Die Module sichert der Supervisor, den Kern `vos-core backup`. Beide verschlüsseln mit age; die Identität zum Entschlüsseln bewahrt der Vorstand auf, nie auf dem Server (eine Ausnahme beim Zurückspielen im Browser, siehe Abschnitt 9). Mit dem Paket laufen beide jede Nacht über systemd-Timer, sobald der Backup-Schlüssel einmal eingerichtet ist; ohne ihn gilt ein Lauf als übersprungen ([Schlüssel einrichten](backup.md#einmalig-schlüssel-einrichten), [Zeitplan](backup.md#zeitplan)). Auf Wunsch kommt eine Kopie außer Haus per WebDAV dazu ([Backup](backup.md)).
- **Module** – eigene Container (ein Compose-Projekt je Modul) mit eigener Datenbank. Heute sind alle Module in Go geschrieben, ihre Oberflächen in React unter `modules/<id>/web`, im Ordner des Moduls. Sie gehören zum pnpm-Workspace in `web/` und nutzen von dort nur `@vereinos/ui` und `@vereinos/topbar` über den Paketnamen, nie Dateien des Kerns (`web/app`). Die Sprache ist frei, weil der Vertrag sprachneutral ist (Abschnitt 4).

## 3. Kern – nur das Notwendige

| Bereich | Inhalt |
| --- | --- |
| Verwaltungsoberfläche | grafisch im Browser **und** gleichwertig per CLI (`vos …`); beide nutzen dieselbe API. Die Verwaltung ist ein eigener Bereich unter `/verwaltung`, getrennt vom Bereich für alle Mitglieder ([Schreibtisch](schreibtisch.md)) |
| Mitglieder | Stammdaten, Status, Eintritt/Austritt, Gruppen; Felder erweiterbar durch Module (nur über Verträge) – geplant, ein Manifest-Feld dafür gibt es noch nicht |
| Zugang, Rollen, Rechte | OIDC-Provider für alle Module, Passkeys + TOTP mit Pflicht zum zweiten Faktor (siehe unten), optional Anmeldung über externe Anbieter, Rollen und Rechte **auch für Module** (Module melden ihre Rechte im Manifest an, vergeben werden sie im Kern) |
| Module | installieren, aktivieren, deaktivieren, entfernen (mit/ohne Daten), Zustand und Ressourcen sehen. **Keine Modul-Verwaltung im Kern** – jedes Modul bringt seine eigene Oberfläche mit |
| Updates/Upgrades | Kern und Module, vorher Backup, automatischer Rückfall bei Fehlstart. Images sind per Digest festgelegt (`image.json`); vertraut wird dem signierten `SHA256SUMS` des Pakets bzw. dem signierten Katalog ([Katalog](supervisor-schnittstelle.md#katalog), [Signierter Katalog](supervisor-schnittstelle.md#signierter-katalog)). Signaturen an den Images selbst (cosign) gibt es noch nicht |
| Test → Produktion | Transport eines „Stands“ (Versionen + Konfiguration) mit Freigabe und Rollback (Abschnitt 8) |
| Terminal | Web-Terminal (xterm) in eine BusyBox-Admin-Shell mit `vos`-CLI, in einem Wegwerf-Container, den der Supervisor startet ([Terminal](terminal.md)); nur Admins mit zweitem Faktor; jede Sitzung im Prüfprotokoll |
| DSGVO-Werkzeuge | Auskunft (Art. 15), Berichtigung (16), Löschung (17), Einschränkung (18), Datenübertragbarkeit (20), Verarbeitungsverzeichnis (30) – grafisch, über alle Module hinweg |
| Import/Export | KI-geführter Assistent für alle Daten (Abschnitt 6) |
| KI-Gateway + MCP | eine Stelle für alle KI-Aufrufe; MCP-Server, in den Module ihre Werkzeuge einhängen |
| Prüfprotokoll | wer hat wann was geändert (Admin-Aktionen, Rechte, Exporte, Terminal) |
| Kern-Dienste für Module | [Benachrichtigungen](benachrichtigungen.md) (auch Web-Push), [Postfach](postfach.md), [Kalender](kalender.md) (Termine sind kein eigenes Modul), [Schreibtisch](schreibtisch.md), [obere Leiste](../sdk/topbar.md) und [E-Mail](e-mail.md); Module nutzen sie über die Kern-API. Eine Backup-Schnittstelle für Module gibt es nicht: Der Supervisor sichert ihre Daten von außen ([Backup](backup.md)) |

**Zweiter Faktor ist Pflicht** (Entscheidung oerm, 2026-10-22):

- Jedes Konto braucht einen **Passkey oder TOTP**. TOTP funktioniert mit jeder Authenticator-App (Google/Microsoft Authenticator, Aegis, 2FAS …).
- Beim **Onboarding** weist ein Assistent darauf hin und führt durch die Einrichtung; „Später“ ist erlaubt.
- Ohne zweiten Faktor sind **höchstens 10 Anmeldungen** möglich. Danach wird die Einrichtung erzwungen, bevor es weitergeht. Ab der 6. Anmeldung zeigt die Oberfläche, wie viele noch bleiben.
- Das gilt **auch bei Anmeldung über externe Anbieter** (Google, Microsoft, Apple per OIDC): Sie ersetzen den eigenen zweiten Faktor in VereinOS nicht.
- Admins brauchen den zweiten Faktor sofort, ohne Schonfrist.
- Externe Anbieter sind optional und standardmäßig aus; der Admin schaltet sie je Verein frei (Datenübermittlung an den Anbieter, ggf. Drittland – Hinweis in der Datenschutzerklärung).

## 4. Modul-Vertrag

Ein Modul ist ein Ordner `modules/<id>/` mit `module.json` (Manifest), Container-Image und eigener Oberfläche. Das Manifest wird beim Bauen gegen `sdk/module.schema.json` geprüft. Das Beispiel ist ein gekürzter Auszug aus `modules/imkerei/module.json`; die Version ist ein Beispielwert.

```json
{
  "id": "imkerei",
  "version": "2026.10.0",
  "name": { "de": "Imkerei", "en": "Beekeeping" },
  "image": "ghcr.io/vereinos/vereinos-imkerei",
  "ingress": { "port": 8080, "path": "/" },
  "permissions": ["core.members.read", "core.helpers.read", "core.notifications.send"],
  "provides": { "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben"] },
  "database": "sqlite",
  "resources": { "memory_mb": 64, "cpu": 0.5 },
  "egress": false
}
```

Regeln:

- **Vertragsnummer.** `contract` (ganze Zahl ab 1, fehlt es, gilt 1) ist die kleinste Nummer des Modul-Vertrags, die ein Kern verstehen muss; der Kern kennt bis `manifest.MaxContract` (zurzeit 3; Vertrag 2 bringt `capabilities`, Vertrag 3 `provides.imports`). Jedes neue Manifest-Feld, Recht oder jeder neue Wert einer festen Liste hebt die Nummer, ein Kern-Release hebt `MaxContract` mit. Ein Manifest mit höherer Nummer lehnt `manifest.Parse` mit `ErrContractTooNew` ab, bevor es andere Felder prüft; Kataloge überspringen dann nur diesen Eintrag und zeigen „Braucht eine neuere Version von VereinOS“ ([Signierter Katalog](supervisor-schnittstelle.md#signierter-katalog)). Ein Manifest ohne `contract` (alle bis 2026.12.5) bleibt Vertrag 1: Installierte Module bleiben beim Update von 2026.12.5 auf 2026.12.6 lesbar und aktualisierbar, `contract` braucht keine Zustimmung. Kerne bis 2026.12.5 kennen das Feld nicht; Anbieter lassen es weg, solange sie solche Vereine beliefern ([Module anbieten](module-anbieten.md#manifest)). Für spätere Verträge sind diese Namen vorgemerkt (noch nicht gültig, nur damit niemand sie anders belegt):

  | Was | Vorgemerkter Name |
  |---|---|
  | Manifest-Feld | `connections` |
  | Zustimmungsart | `connections` |
  | Kern-Recht | `core.connections.manage` |
  | Rückweg | `/api/v1/module/connections/…` |
  | Arten einer Verbindung | `http`, `tcp`, später `s3` |
  | Anmeldearten | `none`, `basic`, `bearer`, `token`, `header` |

- **Fähigkeiten (Vertrag 2).** `capabilities` (Liste ohne Doppelte, Werte `offline` und `wasm`, nur mit `contract` ≥ 2) nennt, was ein Modul über die [Obergrenze](ingress.md#csp-der-modul-seiten) hinaus braucht: `offline` einen Service Worker, `wasm` `'wasm-unsafe-eval'`. Wirksam ist eine Fähigkeit nur, wenn das gespeicherte Manifest sie anfordert **und** die Verwaltung sie für den Herausgeber des Moduls erlaubt hat (`module_capability_grants`, Migration 0057). Für Manifeste mit Vertrag 1 der Module `beitraege`, `finanzen`, `imkerei` und `spenden` gilt `offline` als angefordert (`legacyOffline`); die Erlaubnis dafür erteilt der Kern einmal selbst, wenn das Modul aus dem Katalog des Projekts stammt ([Was ein Modul darf](modul-faehigkeiten.md)).

- **Namensraum.** Die ID `core` ist reserviert. Ein Modul stellt nur Rechte `<id>.…` bereit, jedes einmal. Der Namensraum `core.*` gehört dem Kern. Unter `provides.right_names` gibt es jedem Recht einen Namen in `de` und `en` für den Rollen-Editor ([Namen der Rechte](../sdk/pflicht-endpunkte.md#namen-der-rechte-optional)). Unter `provides.right_requires` verknüpft es eigene Rechte mit ihren Voraussetzungen („Stände pflegen“ braucht „Stände ansehen“); der Kern lehnt Rollen ab, denen dadurch neu ein Recht fehlt, verleiht aber nichts zusätzlich ([Voraussetzungen der Rechte](../sdk/pflicht-endpunkte.md#voraussetzungen-der-rechte-optional)).
- **Nur Kern-API.** Ein Modul sieht ausschließlich die Kern-API mit einem eigenen Token, eingeschränkt auf die im Manifest angefragten und vom Admin bestätigten Rechte. Kein Zugriff auf andere Module, andere Datenbanken, Docker oder den Host.
- **Anmeldung** immer über den Kern (OIDC). Module speichern keine Passwörter.
- **Eigene Daten** in eigener Datenbank: `sqlite` im Volume `vos-mod-<id>-data` oder eine eigene PostgreSQL-Instanz mit Volume `vos-db-<id>` (Abschnitt 2). Entfernen ohne Daten: Container weg, Volumes (bei `postgres` samt Zugangsdaten) bleiben. Entfernen mit Daten (`remove --purge`): zusätzlich die Volumes des Moduls und `secrets/<id>` ([Entfernen](supervisor.md#entfernen)) – andere Module und der Kern sind davon nie betroffen, weil es keine Fremdschlüssel über Modulgrenzen gibt.
- **Pflicht-Endpunkte:** `/vos/health`, `/vos/export?subject=<id>`, `/vos/erase?subject=<id>`, `/vos/records` (Beitrag zum [Verarbeitungsverzeichnis](datenschutz/verzeichnis.md)). Ohne sie wird ein Modul nicht ins Repository aufgenommen – nur so funktionieren Auskunft und Löschung systemweit. Ihre Antworten haben versionierte Formen (`sdk/contracts/vos-*.v1.json`, für das Verzeichnis empfohlen `vos-records.v2.json` mit Empfängerkategorien, Drittlandübermittlung und Maßnahmen des Moduls; [Formen der Antworten](../sdk/pflicht-endpunkte.md#formen-der-antworten)); `sdk/vosconform` prüft ein Modul dagegen. Wird ein Konto endgültig gelöscht, ruft der Kern `/vos/erase` bei allen Modulen selbst auf und wiederholt das, bis es gelingt ([Löschung über Kern und Module](datenschutz/loeschung.md)).
- **Import in Module (Vertrag 3):** Ein Modul kann unter `provides.imports` Listen mit Feldern, Recht und eindeutigem Merkmal anmelden. Der Kern liest die Datei, sucht Mitglieder und schickt dem Modul die Zeilen an `POST /vos/import/{kind}/check` und `/save`; das Modul prüft und legt alles oder nichts an, ändert aber nie einen vorhandenen Eintrag. Der Inhalt dieser Aufrufe ist über den Claim `vos_body_sha256` an das Aufruf-Token gebunden. Ein Modul mit einem Feld `type: member` nimmt an Löschung und Auskunft der Mitglieder teil. Für Einsätze und Daten gesuchter Personen gibt es keine Liste ([Vertrag](../sdk/pflicht-endpunkte.md#import-von-listen-optional)). Die Kennung eines Mitglieds bekommt das Modul dabei erst, wenn eine Person mit `core.modules.manage` für genau diese Liste zugestimmt hat, auch bei schon installierten Modulen; nur eine Funktion im Kern ruft diese Endpunkte ([Import in Module](import.md#import-in-module)). Die Oberfläche steht unter Verwaltung → Import.
- **Moduldaten im Export:** Ein Modul kann unter `provides.exports` Datenarten mit Spalten und Recht anmelden; der Export-Assistent holt sie dann seitenweise über den optionalen Endpunkt `/vos/club-export/{kind}` mit dem paarweisen Subject des exportierenden Kontos ([Export](export.md#moduldaten), [Vertrag](../sdk/pflicht-endpunkte.md#moduldaten-für-den-export-assistenten-optional)).
- **Werkzeuge für KI-Anwendungen:** Ein Modul kann unter `provides.tools` lesende Werkzeuge mit Recht, Kennzeichen `personal` und eingeschränktem Eingabe-Schema anmelden; das [MCP-Gateway](mcp.md#werkzeuge-der-module) bietet sie als `<id>__<name>` an, prüft Recht und Eingabe und ruft den optionalen Endpunkt `GET /vos/mcp-tool/{name}` mit Aufruf-Token und dem paarweisen Subject des Kontos auf ([Vertrag](../sdk/pflicht-endpunkte.md#werkzeuge-für-ki-anwendungen-optional)).
- **Einrichtungs-Assistent:** Ein Modul mit Pflicht-Einstellungen meldet unter `provides.setup` Pfad und Recht seines Assistenten und den Stand (`open`, `later`, `dismissed`, `done`, vereinsweit im Modul gespeichert) auf `GET /vos/setup` (`vos-setup.v1`, ohne Texte und URL); der Kern hält ihn in einem Cache (`modsetup`) und zeigt daraus eine Karte auf dem [Schreibtisch](schreibtisch.md#coremodsetup) und einen Knopf in der Modulübersicht, `web/ui` liefert die Hülle `SetupWizard` ([Vertrag](../sdk/pflicht-endpunkte.md#einrichtungs-assistent-optional)).
- **Menügruppen:** Module mit eigenen Subdomains, die zusammengehören, melden unter `provides.group` Seiten (Pfad, Beschriftung de/en, Symbol, Reihenfolge) unter einer Gruppe an, die der Kern festlegt (`core/internal/menugroup`, bisher nur „Finanzen“ mit Anker-Modul `finanzen`). `GET /api/v1/topbar` liefert sie additiv als `groups`, gefiltert nach Sichtbarkeit der Module; die Leiste zeigt eine Kachel statt der Einzelmodule und reicht die Seiten per Ereignis an `<vos-nav group>` weiter ([Leiste](../sdk/topbar.md), [Menü](../sdk/nav.md)). Keine Migration: Die Gruppe kommt aus dem gespeicherten Manifest.
- **Selbstbedienung („Für mich“):** Ein Modul meldet unter `provides.self_service` genau eine Seite für alle Mitglieder an (Pfad unter seiner Adresse, Name de/en). `GET /api/v1/topbar` liefert sie additiv als `selfService`, nur für ausgelieferte Module und nur für Konten mit Mitglied, die keine Gäste sind (`access.SelfServiceVisible`, eine Stelle, Fehler ergibt nichts); Leiste („Für mich“ im Raster) und Schreibtisch (Kachel `core.selfservice`) zeigen nur einen Link. Der Eintrag gewährt kein Recht: Die Seite prüft das Mitglied selbst ([Pflicht-Endpunkte](../sdk/pflicht-endpunkte.md#selbstbedienung-optional)). Keine Migration, keine neue Berechtigung; eine neue oder geänderte Seite ist beim Update zustimmungspflichtig (`provides`).
- **Buchungsvorschläge:** Ein Nebenbuch meldet unter `provides.ledger` Arten mit Kennzeichen `personal` und liefert auf `GET /vos/ledger` und `/vos/ledger/ids` einen Feed (`vos-ledger.v1`); ein Modul mit `core.ledger.read` (die Kasse) holt ihn über den Rückweg des Kerns ab, der prüft, weiterleitet und nichts speichert ([Vertrag](../sdk/pflicht-endpunkte.md#buchungsvorschläge-optional), [Abruf](../sdk/kern-erreichen.md#buchungsvorschläge)).
- **Vereinsname:** Jedes Modul mit Oberfläche liest über den Rückweg `GET /api/v1/module/club` den Namen des Vereins (`vos-club.v1`, nur `name`, leer, solange keiner gesetzt ist). Eine Berechtigung braucht es nicht, denn der Name ist ohnehin öffentlich (Anmeldeseite). Weitere Vereinsdaten (Anschrift, Farbe) gibt die Route nicht heraus. Ein Modul speichert den Namen nicht dauerhaft und kommt ohne ihn aus: Ein älterer Kern antwortet mit `404`, und das Modul zeigt dann keinen Namen ([Den Kern erreichen](../sdk/kern-erreichen.md#vereinsname)). Keine Migration.
- **Härtung:** rootless, read-only Root-Dateisystem, `no-new-privileges`, keine Capabilities, Speicher- und CPU-Grenzen, kein Internet außer bei `"egress": true` (dann sichtbar im Kern).
- **Ausfall:** Der Kern ruft Module nur mit Zeitlimit und Circuit-Breaker auf. Ein hängendes Modul erscheint als „gestört“, der Rest läuft weiter.

`sdk/` enthält neben Schema, Verträgen und Beschreibungen auch Go-Pakete, die Module importieren dürfen (ein eigenes Go-Modul `vereinos.org/vereinos/sdk` mit `sdk/go.mod` neben dem Wurzelmodul `vereinos.org/vereinos`; die Wurzel bindet es per `replace` auf `./sdk` ein, Anbieter außerhalb holen es mit `go get vereinos.org/vereinos/sdk@…` ohne die Abhängigkeiten des Kerns, Tags `sdk/v1.JJJJMM.N`). `sdk/vosauth` prüft Aufruf-Token, JWKS und ID-Token des Kerns und führt den Code-Flow der Anmeldung; `sdk/vosdatakey` leitet aus dem Datenschlüssel des Moduls je Zweck Schlüssel ab und verschlüsselt damit Felder (AES-256-GCM, HMAC, [Datenschlüssel](../sdk/datenschluessel.md#go-paket-sdkvosdatakey)); `sdk/vosconform` prüft die Antworten der Pflicht-Endpunkte; `sdk/vostable` liest Tabellen aus CSV, XLSX und ODS mit festen Grenzen und Schutz vor Zip-Bomben ([Import](import.md#datei)). So hat jedes Modul dieselbe, gegen die Testvektoren geprüfte Sicherheitslogik statt einer eigenen Kopie. Diese Pakete nutzen nur die Standardbibliothek und importieren oder lesen nichts aus der Wurzel, `core/` oder `modules/` (`packaging/sdkmodule_test.go`).

## 5. Datenaustausch zwischen Komponenten

Feste, kleine Verträge statt vieler Schnittstellen – und KI dort, wo sie Arbeit spart, ohne die Laufzeit unsicher zu machen:

- **Verträge** sind versionierte JSON-Schemas in `sdk/contracts/` (z. B. `notification.v1`, `calendar-event.v1`, `vos-ledger.v1`). Wenige, stabile Typen; Erweiterungen nur additiv.
- **Zwischen Modulen** gibt es nur Verträge, die der Kern weiterleitet und prüft, nie direkte Aufrufe. Der erste ist `vos-ledger.v1`: Die Kasse holt Buchungsvorschläge der Nebenbücher im Pull über den Kern; der Kern prüft Rechte beider Seiten, Größe, Zeit und Vertrag, zählt Abrufe im Prüfprotokoll und speichert nichts ([Konzept Finanzen](konzept-finanzen.md), 3.3).
- **Ereignisse** (`member.created`, `member.left`, …) sind geplant: Der Kern soll sie verteilen, Module sollen abonnieren, was sie im Manifest angemeldet haben. Einen Ereignisbus gibt es noch nicht; die Rechte `core.events.*` kennt bisher nur die Manifest-Prüfung ([Konzept Spenden](konzept-spenden.md), 3.2).
- **KI erzeugt Zuordnungen, die Laufzeit ist fest:** Will ein Modul Daten eines anderen nutzen oder kommt ein fremdes Format herein, schlägt die KI eine Zuordnung (Mapping) vor. Ein Mensch bestätigt sie, sie wird als Datei gespeichert und läuft danach deterministisch ohne KI. Gleiches Ergebnis bei gleicher Eingabe, prüfbar, auch ohne KI-Dienst lauffähig.

## 6. KI

- **KI-Gateway (`vos-ai`)** ist die einzige Stelle, die Modelle aufruft. Module und Kern fragen dort mit einer *Aufgabe* an (z. B. `import.mapping`, `dictation.structure`), nicht mit einem Modellnamen.
- **Ist-Stand:** Vorerst ist das Gateway ein Kern-Paket (`core/internal/ai`, nur Standardbibliothek), später ggf. ein eigener Container `vos-ai`. Ab Werk aus; die Administration richtet einen OpenAI-kompatiblen Anbieter unter *Verwaltung → Verein → KI* (Recht `core.ai.manage`) oder mit `vos-core ai set` ein. Erste Aufgabe ist `import.mapping`, Module haben noch keinen Zugang. Details: [KI-Gateway](datenschutz/ki.md).
- **Anbieter austauschbar:** lokal llama.cpp mit kleinen europäischen bzw. offenen Modellen (EuroLLM, Ministral 3B/8B), optional Mistral (EU) oder Anthropic mit Auftragsverarbeitungsvertrag. Pro Aufgabe einstellbar; ohne KI läuft alles, nur die Assistenten sind dann manuell.
- **Datensparsam:** Vor dem Versand werden Namen, E-Mail, Adressen und IBAN pseudonymisiert; Antworten werden zurückgemappt. Nichts wird ohne Bestätigung gespeichert.
- **Einsatz:** Import-/Export-Assistent (Spalten erkennen, Dubletten, Plausibilität), Einrichtungs- und Prozessassistenten, Diktat, Übersetzungsvorschläge, Zuordnungen (Abschnitt 5).
- **MCP:** Der Kern ist MCP-Server (OAuth über den Kern). Module melden Werkzeuge im Manifest an; der Kern prüft bei jedem Aufruf die Rechte des Benutzers.
- **Ist-Stand MCP (29a):** Kern-Paket `core/internal/mcp` mit dem offiziellen MCP Go SDK (zustandslos, JSON) unter `/mcp` und einem eigenen Autorisierungsserver (`/mcp/oauth`, Clients nur über CIMD mit SSRF-Schutz, PKCE und `resource`, Refresh-Token mit Rotation). Drei lesende Kern-Werkzeuge (`club_info`, `whoami`, `member_statistics`), Zustimmung auf `/verbinden`, Trennen unter *Sicherheit*. Recht `core.mcp.use` ab Werk bei niemandem, auch nicht bei `admin`. Details: [MCP-Gateway](mcp.md).
- **Ist-Stand MCP (29b):** Lesende Werkzeuge der Module aus `provides.tools` (Vertrag `vos-mcp-tool.v1`, `GET /vos/mcp-tool/{name}` mit Eingabe als base64url in der Query, damit das Aufruf-Token sie bindet). Der Kern listet sie je Konto (aktives Modul, Recht vorhanden), setzt `readOnlyHint` selbst, prüft die Eingabe vor dem Modulaufruf und die Antwort danach (8 s, 64 KiB); Prüfprotokoll mit Modul, ohne Inhalte. Neue Werkzeuge kommen ohne neue Zustimmung; Werkzeuge mit personenbezogenen Ergebnissen sind auf der Zustimmungsseite gekennzeichnet.
- **Ist-Stand MCP (29c):** Zwei weitere lesende Kern-Werkzeuge ohne eigenes Recht: `my_events` (Termine, die das Konto im Kalender sieht, höchstens 31 Tage und 100 Termine, ohne Text und Link; als personenbezogen gekennzeichnet, `personal_tools` in der Zustimmungsanfrage) und `my_unread` (nur Zahlen: ungelesene Benachrichtigungen, ungeöffnete Dokumente).
- **AI Act:** KI-Ausgaben sind in der Oberfläche als solche gekennzeichnet.

## 7. Bedienung

- **Material Design 3** als Prinzip: dynamische Farbe (Vereinsfarbe als Quelle), Typo-Skala, Formen und Bewegung als Design-Tokens auf Tailwind/shadcn. Gemeinsames Paket `web/ui` für die Oberflächen von Kern und Modulen (React unter `modules/<id>/web`).
- **Assistenten zuerst:** Fast jeder Prozess hat einen einführenden Assistenten. Jeder Assistent hat **„Später“** (merkt sich den Stand, erinnert auf der Startseite) und **„Jetzt nicht“** (kein Hinweis mehr; im Menü jederzeit wieder startbar).
- **Kurz zuerst:** Lange Beschreibungen (Einleitungen, Erklärtexte, Rechte-Listen auf Karten) zeigen zwei Zeilen und darunter „Mehr anzeigen“ (`ExpandableText` in `web/ui`); ob ein Text mehr als zwei Zeilen braucht, wird bei der tatsächlichen Breite gemessen. Was in zwei Zeilen passt, sowie Warnungen und Hinweise auf Folgen bleiben immer ganz stehen; auf Papier ist alles ausgeklappt.
- **Kurzhilfe an Knöpfen:** Ein Satz beim Darüberfahren (nach 400 ms) und sofort beim Ansteuern mit der Tastatur, was ein Knopf tut (`Tooltip` in `web/ui`, M3 „plain tooltip“; in `web/app` der Wrapper `Hint` mit Texten unter `hint.*`). Esc schließt sie, wo auch immer der Fokus liegt (in einem Dialog schließt das erste Esc nur die Kurzhilfe); ebenso Verlassen des Fokus und Klick. Die Maus kann auf sie hinüberfahren, und solange der Knopf den Tastaturfokus hat, bleibt sie offen (WCAG 1.4.13); offen ist immer nur eine. Sie liegt im Top-Layer (`popover`) und nimmt nie den Fokus. Welcher Knopf eine bekommt:
  1. Symbolknöpfe ohne sichtbaren Text: immer, `mode="label"` (zeigt das `aria-label`, für Screenreader verborgen). Ein eigener Text nur, wenn der Name die Wirkung nicht sagt.
  2. Knöpfe mit Folgen für andere, für Daten oder für Zugänge (Löschen, Entfernen, Entziehen, Sperren, Trennen, Widerrufen, Beenden, Einladen, Zurücksetzen, Aktualisieren, Senden an viele): ja, am Knopf, der die Sache auslöst. Der Bestätigungsknopf im Dialog bekommt keine, der Dialog erklärt die Folgen schon.
  3. Gesperrte Knöpfe (`aria-disabled`) mit Grund: dieselbe Begründung als Kurzhilfe (`mode="label"`, kein neuer Text), weil `aria-describedby` schon auf den sichtbaren Grund zeigt.
  4. Nein bei selbsterklärenden Knöpfen (Weiter, Zurück, Abbrechen, Speichern, Später, Jetzt nicht, Schließen mit Text, Kopieren, Herunterladen, Hinzufügen, Umbenennen, Filter zurücksetzen), bei Menüeinträgen und bei Links (außer den Symbol-Links der Seitenleiste ohne Beschriftung). Auch Kästchen und Eingabefelder bekommen keine: Was sie bewirken, steht sichtbar darunter (`aria-describedby`).
  5. Die Kurzhilfe ist nie die einzige Quelle einer Folge, denn Touch hat kein Hover: Folgenreiche Knöpfe haben einen Bestätigungsdialog oder sichtbaren Text, Symbolknöpfe ein `aria-label`. Einen Langdruck gibt es bewusst nicht. `title` an Knöpfen gibt es nicht mehr (Test `no-title-tooltip`).

  Textleitfaden: ein Satz (oder zwei kurze), höchstens 12 Wörter (der Test lässt 14 zu), mit Punkt am Ende; sagt, was **danach** gilt, statt den Knopftext zu wiederholen; bei Folgen ein zweiter Halbsatz, ob und wie es rückgängig geht; Du-Form und das Vokabular Funktion, Zugang, Person (nie Rolle, Konto, Admin); keine Fachwörter; de und en inhaltlich gleich, en nicht wörtlich übersetzt; Platzhalter nur, wenn nötig, und nie mit personenbezogenen Daten. Vor dem Einbau wird jeder Text gegen das Verhalten im Code geprüft.
- **Überall nutzbar:** PWA für macOS, Windows, Linux, Android, iOS, offline-fähig wo sinnvoll. Eine native App für einfache Admin-Aufgaben erst, wenn die PWA nachweislich nicht reicht.
- **Barrierefreiheit:** WCAG 2.2 AA (European Accessibility Act, EN 301 549).
- **Sprachen:** alle 24 EU-Amtssprachen (darunter Englisch) und Chinesisch (vereinfacht). Quelltexte auf Deutsch und Englisch; übersetzt wird über Codeberg Translate (Weblate). Format: i18next JSON v4, verschachtelt, eine Datei je Sprache in `web/app`, `modules/chat/web`, `modules/imkerei/web`, `modules/beitraege/web`, `modules/spenden/web`, `modules/finanzen/web` und `web/topbar` (jeweils `src/locales/<code>.json`), Platzhalter `{{x}}`; Die Go-Texte des Kerns liegen im selben Format in `core/internal/i18n/locales/<code>.json`, eingebettet in die Binärdatei; `i18n.T` setzt Platzhalter und fällt auf Englisch, dann Deutsch zurück (bisher Test-Mail und Auskunftsbericht). `scripts/i18ncheck` prüft alle acht Ordner in `./scripts/check`. Die Spracherkennung teilen sie sich (`web/ui/src/lib/languages.ts`), damit jede Oberfläche bei gleichen Browser-Sprachen dieselbe wählt. Fehlende Texte fallen auf Englisch zurück, zur Wahl stehen nur Sprachen ab 90 % Abdeckung (`CONTRIBUTING.md`, „Übersetzen“). Datums-, Zahlen- und Währungsformate über die Locale. Die gewählte Sprache speichert der Kern am Konto (`accounts.language`, `GET`/`PUT /api/v1/me/language`); die obere Leiste liefert sie als `account.language` aus und meldet sie mit dem Ereignis `vos-topbar-language`, damit Chat und Imkerei folgen; Module ohne Leiste bekommen sie bei der Anmeldung als OIDC-Angabe `locale`, und `vos account language` liest und setzt sie in der Kommandozeile. Reihenfolge in jeder Oberfläche: Konto, dann lokale Wahl, dann Browser. Die eingebaute Hilfe liegt als Markdown je Sprache in `docs/hilfe/<code>/` (Quelle `de` und `en`, weitere Sprachen über Weblate) und fällt je Seite auf Englisch, dann Deutsch zurück.

## 8. Installation und Betrieb

- **Debian 13** (amd64, arm64). Installation: `.deb` und `install.sh` aus dem GitHub-Release laden, Signatur von `SHA256SUMS` und Prüfsummen prüfen, `install.sh` starten, danach Einrichtungsassistent im Browser ([Installation](installation.md)); Updates genauso über ein geprüftes `.deb` ([Update](installation.md#update)) oder, freigegeben im Transport, automatisch mit Rückweg durch den kleinen root-Dienst `vos-upgrade` (ohne Netz; er installiert nur gegen das installierte `allowed_signers` signierte Pakete, [Automatisch mit Rückweg](installation.md#automatisch-mit-rückweg)). Ein eigenes apt-Repository gibt es noch nicht.
- **Betrieb:** Das Paket `vereinos` richtet die dauerhaft laufenden Dienste `vos-core` (Alias `vereinos.service`), `vos-supervisor` und `vos-docker` ein. Dazu kommen Einmal-Dienste: nächtliche Backups und die Kopie außer Haus über Timer, das Kern-Update (`vos-core-upgrade`), das Zurückspielen eines Kern-Backups (`vos-core-restore`) sowie das Einrichten von Backup-Schlüssel und Kopie außer Haus über Path-Units ([Die Dienste](installation.md#die-dienste)). `vos-docker` ist rootless Docker unter dem Benutzer `vereinos-supervisor`; keiner der Benutzer ist in der Gruppe `docker` ([Was das Paket einrichtet](installation.md#was-das-paket-einrichtet), [Betrieb mit rootless Docker](supervisor.md#betrieb-mit-rootless-docker-debian-13)). Neue Modul-Versionen kommen auch ohne neues Paket, über einen signierten Katalog ([Neue Modul-Versionen ohne neues Paket](installation.md#neue-modul-versionen-ohne-neues-paket)). Kataloge anderer Anbieter abonniert die Administration im Browser (*Verwaltung → Module → Anbieter*, mit Passkey, Prüfprotokoll und Mitteilung an alle, die Module verwalten); der Kern holt sie etwa stündlich und beim Öffnen der Modulseite über https und reicht sie an den Supervisor weiter, der die Signatur prüft. Damit kann auch ein übernommener Kern einen Anbieter hinzufügen; das ist bewusst in Kauf genommen ([Restrisiken Dritter](supervisor-schnittstelle.md#restrisiken-dritter)). Der Expertenweg über `/etc/vereinos/allowed_signers` bleibt.
- **Test und Produktion** als zwei getrennte Instanzen (eigene Daten, Zugänge, Adressen; Test rot markiert), auf einem oder zwei Servern.
- **Stand = Versionen + Konfiguration.** Ein Stand ist eine deklarative Datei (Kern-Version, Module mit Versionen, Einstellungen, Rollen). Änderungen werden im Test gemacht, dort geprüft und als Stand in die Produktion **transportiert**: Freigabe → Backup → Einspielen → Gesundheitsprüfung → bei Fehler automatischer Rollback. Vorbild ist der Transportweg von Stockkarte (`ops/transport`). Ist-Stand: Jeder Kern liefert seinen Stand als Datei (`GET /api/v1/stand`, `vos stand show`), `vos stand diff` vergleicht zwei davon offline, `vos stand plan` macht daraus offline einen geordneten Transportplan (Backup → Kern-Paket → Modul-Updates → Modul-Installationen → Prüfung) oder nennt die Hindernisse, etwa eine Rückstufung ([Stand](stand.md#transport-planen)). `vos stand apply` spielt die Modul-Updates und eigenen Rollen eines Plans ein ([Stand](stand.md#transport-anwenden)): Der Kern rechnet den Plan gegen seinen eigenen Stand, eine Person mit `core.transport.apply` gibt genau diesen Plan (`plan_id`) mit frischer Bestätigung im Browser frei, der Kern legt Rollen an und gleicht Name und Rechte an, ebenso Gruppen, Bindungen Rolle → Gruppe und auf Wunsch Abteilungen und Beitragsarten, abgeglichen über Schlüssel und mit bestätigter Reichweite (eine Transaktion, Regeln gegen Rechteausweitung und Guards, nie Zuweisungen, Personen oder eingebaute Rollen), der Supervisor arbeitet ihn als einen Auftrag ab (Backup aller Module → ein Update nach dem anderen mit Gesundheitsprüfung → beim ersten Fehler Abbruch, Rollback des Moduls), und `transport.apply`/`transport.finished` mit `verified` stehen im Prüfprotokoll. Braucht der Plan einen neueren Kern, löst `vos stand apply` das [Kern-Update](stand.md#kern-update) aus: Der Kern lädt die signierten Pakete ohne Rechte, `vos-upgrade` installiert und geht zurück, wenn der neue Kern nicht gesund wird (altes Paket und Kopie von `core.db`). Kern-Backup im Transport, neue Module und die Konfiguration folgen; die Oberfläche ist *Verwaltung → Transport*.
- **Rollback** setzt Programm und Konfiguration zurück; Daten über das Backup vor jedem Transport.
- **Zyklus** (Entscheidung des Maintainers vom 2026-12-10): Der Kern erscheint halbjährlich im April und Oktober, dazwischen nur Sicherheitsupdates der Stufen kritisch und hoch, Module unabhängig davon; Versionsschema, Support-Fenster und Stabilität der `sdk/`-Verträge in [Versionen, Zyklus und Sicherheitsupdates](versionen.md).
- Grafisch in der Verwaltungsoberfläche (*Verwaltung → Transport*) und gleichwertig per CLI: `vos stand show`, `vos stand diff`, `vos stand plan`, `vos stand apply` ([Stand](stand.md)). Eigene Befehle für Transport und Rollback gibt es nicht; den Rückfall erledigen Supervisor und `vos-upgrade` selbst.

## 9. Sicherheit und Recht

| Regelwerk | Umsetzung |
| --- | --- |
| DSGVO Art. 25 (Privacy by Design/Default) | Datensparsame Standardwerte, Löschfristen je Datenart, Pseudonymisierung vor KI, keine Tracker, Schriften selbst ausgeliefert |
| DSGVO Art. 12–22 | Betroffenenrechte als grafische Werkzeuge über alle Module (Abschnitt 3/4) |
| DSGVO Art. 30, 32 | Verarbeitungsverzeichnis aus den Modul-Beiträgen; TLS, Backups mit age verschlüsselt (Identität nie auf dem Server, [Backup](backup.md)), Prüfprotokoll |
| Cyber Resilience Act | SBOM je Release (CycloneDX), Images per Digest festgelegt, signiertes `SHA256SUMS` und signierter Katalog (`ssh-keygen -Y`, [Signieren](installation.md#signieren)); Signaturen an den Images (cosign) gibt es noch nicht, `SECURITY.md` mit Meldeweg, Sicherheitsupdates getrennt von Funktionsupdates |
| AI Act | KI-Ausgaben gekennzeichnet; keine automatisierten Entscheidungen über Personen ohne Menschen |
| European Accessibility Act | WCAG 2.2 AA |

Technisch: geringste Rechte, Container-Härtung (Abschnitt 4), Geheimnisse nur auf dem Server, zweiter Faktor für Admins, Abhängigkeiten minimal halten (Go: Standardbibliothek zuerst).

**Ausnahme: Backup-Identität beim Zurückspielen im Browser** (freigegeben vom Maintainer am 2026-12-10). Um ein Kern-Backup in der Verwaltung zurückzuspielen, fügt eine Person mit `core.modules.manage` und `core.accounts.manage` die age-Identität ein. Sie liegt dann kurz im Arbeitsspeicher von `vos-core`: nur für das Entschlüsseln und Prüfen der einen Sicherung, nie in einer Datei (auch nicht im Browser-Cache: `Cache-Control: no-store`), nie im Log (eigener Typ, der sich in Logs, `fmt` und JSON als `[redacted]` zeigt), danach verworfen. Die Identität erreicht weder `vos-upgrade` noch eine Datei: Der Kern legt den geprüften Klartext unter `<data_dir>/core-restore/<id>/staged/` ab (0700, nur `vereinos`), der root-Dienst `vos-core-restore` tauscht nur noch Dateien.
*Begründung:* Ohne diesen Weg bräuchte die Wiederherstellung eine Shell auf dem Server; die Zielgruppe (Vereinsvorstand) soll alles im Browser erledigen. Ein Kern-Backup enthält ohnehin dieselben Daten, die der laufende Kern schon im Klartext hat.
*Restrisiko:* Ein bereits übernommener Kern kann die Identität mitlesen, solange sie im Speicher liegt, und damit auch ältere Backups entschlüsseln, die außer Haus liegen. Wer einen Einbruch vermutet, spielt nicht im Browser zurück, sondern auf einem frischen Server per `vos-core backup restore` und erzeugt danach einen neuen Backup-Schlüssel ([Backup](backup.md)). Ein Speicherabbild (Swap, Absturzabbild) kann die Identität kurz enthalten; das gilt für jeden Prozess, der sie verarbeitet.

## 10. Schnittstellen

CSV, XLSX, JSON, vCard, iCalendar, SEPA-XML (pain.008 für Lastschriften), REST/OpenAPI, OIDC, Webhooks, MCP. Jede Schnittstelle liegt im Kern oder in einem eigenen Modul – nie quer zwischen Modulen.

## 11. Was wir übernehmen statt neu erfinden

| Projekt | Was wir lernen/übernehmen |
| --- | --- |
| [Home Assistant Supervisor](https://developers.home-assistant.io/docs/apps/configuration/) | Add-on-Manifest, Ingress, AppArmor, Supervisor als einziger Docker-Zugriff |
| [YunoHost](https://yunohost.org/packaging_apps) | Lebenszyklus install/remove/upgrade/backup/restore, `--purge` für Daten, Paket-Prüfung |
| [hitobito](https://github.com/hitobito/hitobito) | Gruppen-Hierarchien, Rollen je Gruppe, Plugin-Gedanke (Wagons) |
| [OpenJVerein](https://openjverein.github.io/) | Fachmodell Mitglieder, Beiträge, SEPA |
| [Cockpit](https://cockpit-project.org/) | Web-Terminal, Server-Verwaltung im Browser |
| [Sandstorm](https://sandstorm.io/) | Trennung je App über eigene Hosts, Zufallsteil im Hostnamen ([Ingress](ingress.md)) |
| Stockkarte (eigenes Projekt) | Transportweg, MCP mit OAuth, KI-Diktat, PWA, Wiki-Spiegelung, Modul Imkerei |

## 12. Repository

```
core/            Go: Kern (vos-core), Supervisor, CLI, vos-upgrade, Testkern   → cmd/, internal/
sdk/             Modul-Vertrag: module.schema.json, contracts/, Go-Pakete für Module (vosauth, vosdatakey, vosconform, vostable)
modules/<id>/    ein Ordner je Modul: Manifest, Go-Code, Dockerfile, Oberfläche (web/)
web/             Oberflächen (React) des Kerns (app), obere Leiste (topbar), gemeinsames UI-Paket (ui), Browserprüfung (e2e); pnpm-Workspace auch für modules/<id>/web
packaging/       Debian-Paket, systemd-Units, install.sh
scripts/         Prüfen, Release bauen und signieren, Browserprüfung
docs/            Architektur, Wiki-Quellen
factory/         KI-Softwarefabrik (siehe factory/README.md)
.claude/         gemeinsame Claude-Code-Konfiguration, Agenten, Skills
```

## 13. Fahrplan

1. **Fundament** – Repository, Fabrik, Go-Grundgerüst, Manifest-Prüfung ✔
2. **Kern 1** – Supervisor (Module starten/stoppen/entfernen), Anmeldung (OIDC, Passkeys), Mitglieder, Rollen/Rechte, Verwaltungsoberfläche, CLI ✔
3. **Kern 2** – Test/Prod-Transport mit Rollback, Backups, Updates, Web-Terminal, Prüfprotokoll (Stand: in Teilen; Backups, Updates mit Rückweg, Web-Terminal und Prüfprotokoll gibt es, beim Transport fehlen noch Teile, siehe [Stand](stand.md#später))
4. **Kern 3** – DSGVO-Werkzeuge, Import/Export-Assistent, KI-Gateway, MCP-Gateway, Sprachen (Stand: in Teilen; Auskunft, Löschung, Verarbeitungsverzeichnis, Import, Export, KI-Gateway, MCP-Gateway und Sprachen gibt es in einer ersten Fassung)
5. **Modul Imkerei** – Stockkarte als Modul: Anmeldung über den Kern, Mitglieder aus dem Kern, Pflicht-Endpunkte ✔
6. **Weitere Module** – Beiträge/SEPA, Termine, Kommunikation, Dokumente, … (Stand: Beiträge, Chat, Spenden und Finanzen gibt es als Module; Termine sind kein Modul, sondern der [Kalender](kalender.md) des Kerns)

Stand insgesamt: Der Kern und die Module Imkerei, Chat, Beiträge, Spenden und Finanzen laufen auf einem Testsystem; ein Einsatz in einem echten Verein ist noch nicht erprobt ([README](../README.md)).
