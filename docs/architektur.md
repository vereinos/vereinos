# VereinOS – Architektur

Open-Source-Plattform für Vereine in Europa: ein schlanker, stabiler Kern und viele kleine Module, alle im selben Repository, jedes im Betrieb sauber getrennt. Vorbild ist Home Assistant OS (Supervisor + Add-ons), mit einem Unterschied: Standard- und Community-Module sind **Teil des Projekts**, nicht über fremde Repositories nachgeladen.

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
        │ HTTPS
 ┌──────▼──────────────────────────────────────────────────────────┐
 │ Debian-Host                                                      │
 │                                                                  │
 │  vos-supervisor (Go, systemd)  ◀── vos CLI / Web-Terminal         │
 │   │ einziger Zugriff auf Docker, Backups, Transport, Updates     │
 │   ▼                                                              │
 │  ┌─────────────── Netz "vos-core" ───────────────────────────┐   │
 │  │ vos-core (Go)                                              │   │
 │  │  • Verwaltungsoberfläche (React, eingebettet)              │   │
 │  │  • Anmeldung (OIDC-Provider, Passkeys), Mitglieder, Rollen │   │
 │  │  • Ingress-Proxy zu Modul-Oberflächen                      │   │
 │  │  • Kern-API, Ereignisbus, MCP-Gateway, DSGVO-Werkzeuge     │   │
 │  │ vos-ai (KI-Gateway: llama.cpp lokal / EU-Cloud optional)   │   │
 │  │ postgres (eine Instanz, je Modul eigene DB + Rolle)        │   │
 │  └────────────────────────────────────────────────────────────┘   │
 │        ▲ nur Kern-API                                            │
 │  ┌─────┴──────┐ ┌────────────┐ ┌────────────┐                    │
 │  │ Modul      │ │ Modul      │ │ Modul      │  je eigenes Netz,   │
 │  │ imkerei    │ │ beitraege  │ │ termine    │  Ressourcenlimits,  │
 │  └────────────┘ └────────────┘ └────────────┘  read-only, rootless│
 └──────────────────────────────────────────────────────────────────┘
```

- **vos-supervisor** – kleines Go-Binary als systemd-Dienst. Nur er spricht mit Docker. Er installiert, startet, aktualisiert und entfernt Module, macht Backups und führt den Transport Test → Produktion samt Rollback aus. Kein Modul kann ihn erreichen.
- **vos-core** – Go-Binary mit eingebetteter Oberfläche. Enthält nur, was jeder Verein braucht (Abschnitt 3).
- **Datenhaltung** – Kerndaten in **SQLite** (eine Datei unter `/var/lib/vereinos`, kein eigener Dienst; Treiber `modernc.org/sqlite` ohne cgo). Der Kern läuft so auch, wenn PostgreSQL hängt oder aktualisiert wird. Moduldaten in **PostgreSQL** (eine Instanz, je Modul eigene Datenbank und Rolle). Migrationen laufen nur vorwärts; der Rückweg ist das Backup vor jedem Transport.
- **Module** – eigene Container mit eigener Datenbank. Sprache frei (Imkerei: TypeScript), weil der Vertrag sprachneutral ist (Abschnitt 4).

## 3. Kern – nur das Notwendige

| Bereich | Inhalt |
| --- | --- |
| Verwaltungsoberfläche | grafisch im Browser **und** gleichwertig per CLI (`vos …`); beide nutzen dieselbe API |
| Mitglieder | Stammdaten, Status, Eintritt/Austritt, Gruppen; Felder erweiterbar durch Module (nur über Verträge) |
| Zugang, Rollen, Rechte | OIDC-Provider für alle Module, Passkeys + TOTP mit Pflicht zum zweiten Faktor (siehe unten), optional Anmeldung über externe Anbieter, Rollen und Rechte **auch für Module** (Module melden ihre Rechte im Manifest an, vergeben werden sie im Kern) |
| Module | installieren, aktivieren, deaktivieren, entfernen (mit/ohne Daten), Zustand und Ressourcen sehen. **Keine Modul-Verwaltung im Kern** – jedes Modul bringt seine eigene Oberfläche mit |
| Updates/Upgrades | Kern und Module, signierte Images, vorher Backup, automatischer Rückfall bei Fehlstart |
| Test → Produktion | Transport eines „Stands“ (Versionen + Konfiguration) mit Freigabe und Rollback (Abschnitt 8) |
| Terminal | Web-Terminal (xterm) in eine BusyBox-Admin-Shell mit `vos`-CLI; nur Admins mit zweitem Faktor; jede Sitzung im Prüfprotokoll |
| DSGVO-Werkzeuge | Auskunft (Art. 15), Berichtigung (16), Löschung (17), Einschränkung (18), Datenübertragbarkeit (20), Verarbeitungsverzeichnis (30) – grafisch, über alle Module hinweg |
| Import/Export | KI-geführter Assistent für alle Daten (Abschnitt 6) |
| KI-Gateway + MCP | eine Stelle für alle KI-Aufrufe; MCP-Server, in den Module ihre Werkzeuge einhängen |
| Prüfprotokoll | wer hat wann was geändert (Admin-Aktionen, Rechte, Exporte, Terminal) |

**Zweiter Faktor ist Pflicht** (Entscheidung oerm, 2026-10-22):

- Jedes Konto braucht einen **Passkey oder TOTP**. TOTP funktioniert mit jeder Authenticator-App (Google/Microsoft Authenticator, Aegis, 2FAS …).
- Beim **Onboarding** weist ein Assistent darauf hin und führt durch die Einrichtung; „Später“ ist erlaubt.
- Ohne zweiten Faktor sind **höchstens 10 Anmeldungen** möglich. Danach wird die Einrichtung erzwungen, bevor es weitergeht. Ab der 6. Anmeldung zeigt die Oberfläche, wie viele noch bleiben.
- Das gilt **auch bei Anmeldung über externe Anbieter** (Google, Microsoft, Apple per OIDC): Sie ersetzen den eigenen zweiten Faktor in VereinOS nicht.
- Admins brauchen den zweiten Faktor sofort, ohne Schonfrist.
- Externe Anbieter sind optional und standardmäßig aus; der Admin schaltet sie je Verein frei (Datenübermittlung an den Anbieter, ggf. Drittland – Hinweis in der Datenschutzerklärung).

## 4. Modul-Vertrag

Ein Modul ist ein Ordner `modules/<id>/` mit `module.json` (Manifest), Container-Image und eigener Oberfläche. Das Manifest wird beim Bauen gegen `sdk/module.schema.json` geprüft.

```json
{
  "id": "imkerei",
  "version": "2026.10.0",
  "name": { "de": "Imkerei", "en": "Beekeeping" },
  "image": "codeberg.org/oerm/vereinos-imkerei",
  "ingress": { "port": 8080, "path": "/" },
  "permissions": ["core.members.read", "core.roles.read", "core.events.publish"],
  "provides": { "rights": ["imkerei.voelker.lesen", "imkerei.voelker.schreiben"] },
  "database": "postgres",
  "resources": { "memory_mb": 256, "cpu": 0.5 },
  "egress": false
}
```

Regeln:

- **Namensraum.** Die ID `core` ist reserviert. Ein Modul stellt nur Rechte `<id>.…` bereit, jedes einmal. Der Namensraum `core.*` gehört dem Kern. Unter `provides.right_names` gibt es jedem Recht einen Namen in `de` und `en` für den Rollen-Editor ([Namen der Rechte](../sdk/pflicht-endpunkte.md#namen-der-rechte-optional)). Unter `provides.right_requires` verknüpft es eigene Rechte mit ihren Voraussetzungen („Stände pflegen“ braucht „Stände ansehen“); der Kern lehnt Rollen ab, denen dadurch neu ein Recht fehlt, verleiht aber nichts zusätzlich ([Voraussetzungen der Rechte](../sdk/pflicht-endpunkte.md#voraussetzungen-der-rechte-optional)).
- **Nur Kern-API.** Ein Modul sieht ausschließlich die Kern-API mit einem eigenen Token, eingeschränkt auf die im Manifest angefragten und vom Admin bestätigten Rechte. Kein Zugriff auf andere Module, andere Datenbanken, Docker oder den Host.
- **Anmeldung** immer über den Kern (OIDC). Module speichern keine Passwörter.
- **Eigene Daten** in eigener Datenbank. Entfernen ohne Daten: Container weg, Datenbank bleibt. Entfernen mit Daten: zusätzlich `DROP DATABASE` + Rolle + Volumes – andere Module und der Kern sind davon nie betroffen, weil es keine Fremdschlüssel über Modulgrenzen gibt.
- **Pflicht-Endpunkte:** `/vos/health`, `/vos/export?subject=<id>`, `/vos/erase?subject=<id>`, `/vos/records` (Beitrag zum [Verarbeitungsverzeichnis](datenschutz/verzeichnis.md)). Ohne sie wird ein Modul nicht ins Repository aufgenommen – nur so funktionieren Auskunft und Löschung systemweit. Ihre Antworten haben versionierte Formen (`sdk/contracts/vos-*.v1.json`, für das Verzeichnis empfohlen `vos-records.v2.json` mit Empfängerkategorien, Drittlandübermittlung und Maßnahmen des Moduls; [Formen der Antworten](../sdk/pflicht-endpunkte.md#formen-der-antworten)); `sdk/vosconform` prüft ein Modul dagegen. Wird ein Konto endgültig gelöscht, ruft der Kern `/vos/erase` bei allen Modulen selbst auf und wiederholt das, bis es gelingt ([Löschung über Kern und Module](datenschutz/loeschung.md)).
- **Moduldaten im Export:** Ein Modul kann unter `provides.exports` Datenarten mit Spalten und Recht anmelden; der Export-Assistent holt sie dann seitenweise über den optionalen Endpunkt `/vos/club-export/{kind}` mit dem paarweisen Subject des exportierenden Kontos ([Export](export.md#moduldaten), [Vertrag](../sdk/pflicht-endpunkte.md#moduldaten-für-den-export-assistenten-optional)).
- **Werkzeuge für KI-Anwendungen:** Ein Modul kann unter `provides.tools` lesende Werkzeuge mit Recht, Kennzeichen `personal` und eingeschränktem Eingabe-Schema anmelden; das [MCP-Gateway](mcp.md#werkzeuge-der-module) bietet sie als `<id>__<name>` an, prüft Recht und Eingabe und ruft den optionalen Endpunkt `GET /vos/mcp-tool/{name}` mit Aufruf-Token und dem paarweisen Subject des Kontos auf ([Vertrag](../sdk/pflicht-endpunkte.md#werkzeuge-für-ki-anwendungen-optional)).
- **Einrichtungs-Assistent:** Ein Modul mit Pflicht-Einstellungen meldet unter `provides.setup` Pfad und Recht seines Assistenten und den Stand (`open`, `later`, `dismissed`, `done`, vereinsweit im Modul gespeichert) auf `GET /vos/setup` (`vos-setup.v1`, ohne Texte und URL); der Kern hält ihn in einem Cache (`modsetup`) und zeigt daraus eine Karte auf dem [Schreibtisch](schreibtisch.md#coremodsetup) und einen Knopf in der Modulübersicht, `web/ui` liefert die Hülle `SetupWizard` ([Vertrag](../sdk/pflicht-endpunkte.md#einrichtungs-assistent-optional)).
- **Menügruppen:** Module mit eigenen Subdomains, die zusammengehören, melden unter `provides.group` Seiten (Pfad, Beschriftung de/en, Symbol, Reihenfolge) unter einer Gruppe an, die der Kern festlegt (`core/internal/menugroup`, bisher nur „Finanzen“ mit Anker-Modul `finanzen`). `GET /api/v1/topbar` liefert sie additiv als `groups`, gefiltert nach Sichtbarkeit der Module; die Leiste zeigt eine Kachel statt der Einzelmodule und reicht die Seiten per Ereignis an `<vos-nav group>` weiter ([Leiste](../sdk/topbar.md), [Menü](../sdk/nav.md)). Keine Migration: Die Gruppe kommt aus dem gespeicherten Manifest.
- **Selbstbedienung („Für mich“):** Ein Modul meldet unter `provides.self_service` genau eine Seite für alle Mitglieder an (Pfad unter seiner Adresse, Name de/en). `GET /api/v1/topbar` liefert sie additiv als `selfService`, nur für ausgelieferte Module und nur für Konten mit Mitglied, die keine Gäste sind (`access.SelfServiceVisible`, eine Stelle, Fehler ergibt nichts); Leiste („Für mich“ im Raster) und Schreibtisch (Kachel `core.selfservice`) zeigen nur einen Link. Der Eintrag gewährt kein Recht: Die Seite prüft das Mitglied selbst ([Pflicht-Endpunkte](../sdk/pflicht-endpunkte.md#selbstbedienung-optional)). Keine Migration, keine neue Berechtigung; eine neue oder geänderte Seite ist beim Update zustimmungspflichtig (`provides`).
- **Buchungsvorschläge:** Ein Nebenbuch meldet unter `provides.ledger` Arten mit Kennzeichen `personal` und liefert auf `GET /vos/ledger` und `/vos/ledger/ids` einen Feed (`vos-ledger.v1`); ein Modul mit `core.ledger.read` (die Kasse) holt ihn über den Rückweg des Kerns ab, der prüft, weiterleitet und nichts speichert ([Vertrag](../sdk/pflicht-endpunkte.md#buchungsvorschläge-optional), [Abruf](../sdk/kern-erreichen.md#buchungsvorschläge)).
- **Vereinsname:** Jedes Modul mit Oberfläche liest über den Rückweg `GET /api/v1/module/club` den Namen des Vereins (`vos-club.v1`, nur `name`, leer, solange keiner gesetzt ist). Eine Berechtigung braucht es nicht, denn der Name ist ohnehin öffentlich (Anmeldeseite). Weitere Vereinsdaten (Anschrift, Farbe) gibt die Route nicht heraus. Ein Modul speichert den Namen nicht dauerhaft und kommt ohne ihn aus: Ein älterer Kern antwortet mit `404`, und das Modul zeigt dann keinen Namen ([Den Kern erreichen](../sdk/kern-erreichen.md#vereinsname)). Keine Migration.
- **Härtung:** rootless, read-only Root-Dateisystem, `no-new-privileges`, keine Capabilities, Speicher- und CPU-Grenzen, kein Internet außer bei `"egress": true` (dann sichtbar im Kern).
- **Ausfall:** Der Kern ruft Module nur mit Zeitlimit und Circuit-Breaker auf. Ein hängendes Modul erscheint als „gestört“, der Rest läuft weiter.

`sdk/` enthält neben Schema, Verträgen und Beschreibungen auch Go-Pakete, die Module importieren dürfen (es gibt nur ein Go-Modul, `codeberg.org/oerm/vereinos`). `sdk/vosauth` prüft Aufruf-Token, JWKS und ID-Token des Kerns und führt den Code-Flow der Anmeldung; `sdk/vosdatakey` leitet aus dem Datenschlüssel des Moduls je Zweck Schlüssel ab und verschlüsselt damit Felder (AES-256-GCM, HMAC, [Datenschlüssel](../sdk/datenschluessel.md#go-paket-sdkvosdatakey)); `sdk/vosconform` prüft die Antworten der Pflicht-Endpunkte. So hat jedes Modul dieselbe, gegen die Testvektoren geprüfte Sicherheitslogik statt einer eigenen Kopie. Diese Pakete nutzen nur die Standardbibliothek und importieren nichts aus `core/internal` oder `modules/`.

## 5. Datenaustausch zwischen Komponenten

Feste, kleine Verträge statt vieler Schnittstellen – und KI dort, wo sie Arbeit spart, ohne die Laufzeit unsicher zu machen:

- **Verträge** sind versionierte JSON-Schemas in `sdk/contracts/` (z. B. `member.v1`, `event.v1`). Wenige, stabile Typen; Erweiterungen nur additiv.
- **Zwischen Modulen** gibt es nur Verträge, die der Kern weiterleitet und prüft, nie direkte Aufrufe. Der erste ist `vos-ledger.v1`: Die Kasse holt Buchungsvorschläge der Nebenbücher im Pull über den Kern; der Kern prüft Rechte beider Seiten, Größe, Zeit und Vertrag, zählt Abrufe im Prüfprotokoll und speichert nichts ([Konzept Finanzen](konzept-finanzen.md), 3.3).
- **Ereignisse** (`member.created`, `member.left`, …) verteilt der Kern; Module abonnieren, was sie im Manifest angemeldet haben.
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

- **Material Design 3** als Prinzip: dynamische Farbe (Vereinsfarbe als Quelle), Typo-Skala, Formen und Bewegung als Design-Tokens auf Tailwind/shadcn. Gemeinsames Paket `web/ui` für Kern und TypeScript-Module.
- **Assistenten zuerst:** Fast jeder Prozess hat einen einführenden Assistenten. Jeder Assistent hat **„Später“** (merkt sich den Stand, erinnert auf der Startseite) und **„Jetzt nicht“** (kein Hinweis mehr; im Menü jederzeit wieder startbar).
- **Überall nutzbar:** PWA für macOS, Windows, Linux, Android, iOS, offline-fähig wo sinnvoll. Eine native App für einfache Admin-Aufgaben erst, wenn die PWA nachweislich nicht reicht.
- **Barrierefreiheit:** WCAG 2.2 AA (European Accessibility Act, EN 301 549).
- **Sprachen:** alle 24 EU-Amtssprachen (darunter Englisch) und Chinesisch (vereinfacht). Quelltexte auf Deutsch und Englisch; übersetzt wird über Codeberg Translate (Weblate). Format: i18next JSON v4, verschachtelt, eine Datei je Sprache in `web/app`, `web/chat`, `web/imkerei` und `web/topbar` (jeweils `src/locales/<code>.json`), Platzhalter `{{x}}`; Die Go-Texte des Kerns liegen im selben Format in `core/internal/i18n/locales/<code>.json`, eingebettet in die Binärdatei; `i18n.T` setzt Platzhalter und fällt auf Englisch, dann Deutsch zurück (bisher Test-Mail und Auskunftsbericht). `scripts/i18ncheck` prüft alle fünf Ordner in `./scripts/check`. Die Spracherkennung teilen sie sich (`web/ui/src/lib/languages.ts`), damit jede Oberfläche bei gleichen Browser-Sprachen dieselbe wählt. Fehlende Texte fallen auf Englisch zurück, zur Wahl stehen nur Sprachen ab 90 % Abdeckung (`CONTRIBUTING.md`, „Übersetzen“). Datums-, Zahlen- und Währungsformate über die Locale. Die gewählte Sprache speichert der Kern am Konto (`accounts.language`, `GET`/`PUT /api/v1/me/language`); die obere Leiste liefert sie als `account.language` aus und meldet sie mit dem Ereignis `vos-topbar-language`, damit Chat und Imkerei folgen; Module ohne Leiste bekommen sie bei der Anmeldung als OIDC-Angabe `locale`, und `vos account language` liest und setzt sie in der Kommandozeile. Reihenfolge in jeder Oberfläche: Konto, dann lokale Wahl, dann Browser. Die eingebaute Hilfe liegt als Markdown je Sprache in `docs/hilfe/<code>/` (Quelle `de` und `en`, weitere Sprachen über Weblate) und fällt je Seite auf Englisch, dann Deutsch zurück.

## 8. Installation und Betrieb

- **Debian 13** (amd64, arm64). Installation: `.deb` und `install.sh` aus dem Codeberg-Release laden, Signatur von `SHA256SUMS` und Prüfsummen prüfen, `install.sh` starten, danach Einrichtungsassistent im Browser ([Installation](installation.md)); Updates genauso über ein geprüftes `.deb` ([Update](installation.md#update)) oder, freigegeben im Transport, automatisch mit Rückweg durch den kleinen root-Dienst `vos-upgrade` (ohne Netz; er installiert nur gegen das installierte `allowed_signers` signierte Pakete, [Automatisch mit Rückweg](installation.md#automatisch-mit-rückweg)). Ein eigenes apt-Repository gibt es noch nicht.
- **Test und Produktion** als zwei getrennte Instanzen (eigene Daten, Zugänge, Adressen; Test rot markiert), auf einem oder zwei Servern.
- **Stand = Versionen + Konfiguration.** Ein Stand ist eine deklarative Datei (Kern-Version, Module mit Versionen, Einstellungen, Rollen). Änderungen werden im Test gemacht, dort geprüft und als Stand in die Produktion **transportiert**: Freigabe → Backup → Einspielen → Gesundheitsprüfung → bei Fehler automatischer Rollback. Vorbild ist der Transportweg von Stockkarte (`ops/transport`). Ist-Stand: Jeder Kern liefert seinen Stand als Datei (`GET /api/v1/stand`, `vos stand show`), `vos stand diff` vergleicht zwei davon offline, `vos stand plan` macht daraus offline einen geordneten Transportplan (Backup → Kern-Paket → Modul-Updates → Modul-Installationen → Prüfung) oder nennt die Hindernisse, etwa eine Rückstufung ([Stand](stand.md#transport-planen)). `vos stand apply` spielt die Modul-Updates und eigenen Rollen eines Plans ein ([Stand](stand.md#transport-anwenden)): Der Kern rechnet den Plan gegen seinen eigenen Stand, eine Person mit `core.transport.apply` gibt genau diesen Plan (`plan_id`) mit frischer Bestätigung im Browser frei, der Kern legt Rollen an und gleicht Name und Rechte an, ebenso Gruppen, Bindungen Rolle → Gruppe und auf Wunsch Abteilungen und Beitragsarten, abgeglichen über Schlüssel und mit bestätigter Reichweite (eine Transaktion, Regeln gegen Rechteausweitung und Guards, nie Zuweisungen, Personen oder eingebaute Rollen), der Supervisor arbeitet ihn als einen Auftrag ab (Backup aller Module → ein Update nach dem anderen mit Gesundheitsprüfung → beim ersten Fehler Abbruch, Rollback des Moduls), und `transport.apply`/`transport.finished` mit `verified` stehen im Prüfprotokoll. Braucht der Plan einen neueren Kern, löst `vos stand apply` das [Kern-Update](stand.md#kern-update) aus: Der Kern lädt die signierten Pakete ohne Rechte, `vos-upgrade` installiert und geht zurück, wenn der neue Kern nicht gesund wird (altes Paket und Kopie von `core.db`). Kern-Backup im Transport, neue Module und die Konfiguration folgen; die Oberfläche ist *Verwaltung → Transport*.
- **Rollback** setzt Programm und Konfiguration zurück; Daten über das Backup vor jedem Transport.
- Grafisch in der Verwaltungsoberfläche und gleichwertig per CLI: `vos stand diff test prod`, `vos transport`, `vos rollback`.

## 9. Sicherheit und Recht

| Regelwerk | Umsetzung |
| --- | --- |
| DSGVO Art. 25 (Privacy by Design/Default) | Datensparsame Standardwerte, Löschfristen je Datenart, Pseudonymisierung vor KI, keine Tracker, Schriften selbst ausgeliefert |
| DSGVO Art. 12–22 | Betroffenenrechte als grafische Werkzeuge über alle Module (Abschnitt 3/4) |
| DSGVO Art. 30, 32 | Verarbeitungsverzeichnis aus den Modul-Beiträgen; TLS, Verschlüsselung der Backups, Prüfprotokoll |
| Cyber Resilience Act | SBOM je Release (CycloneDX), signierte Images, `SECURITY.md` mit Meldeweg, Sicherheitsupdates getrennt von Funktionsupdates |
| AI Act | KI-Ausgaben gekennzeichnet; keine automatisierten Entscheidungen über Personen ohne Menschen |
| European Accessibility Act | WCAG 2.2 AA |

Technisch: geringste Rechte, Container-Härtung (Abschnitt 4), Geheimnisse nur auf dem Server, zweiter Faktor für Admins, Abhängigkeiten minimal halten (Go: Standardbibliothek zuerst).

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
| Stockkarte (eigenes Projekt) | Transportweg, MCP mit OAuth, KI-Diktat, PWA, Wiki-Spiegelung, Modul Imkerei |

## 12. Repository

```
core/            Go: Kern (vos-core), Supervisor, CLI   → cmd/, internal/
sdk/             Modul-Vertrag: module.schema.json, contracts/, Go-Pakete für Module (vosauth, vosdatakey, vosconform)
modules/<id>/    ein Ordner je Modul (Manifest, Code, Oberfläche)
web/             Verwaltungsoberfläche des Kerns, gemeinsames UI-Paket
docs/            Architektur, Wiki (wird ins Codeberg-Wiki gespiegelt)
factory/         KI-Softwarefabrik (siehe factory/README.md)
.claude/         gemeinsame Claude-Code-Konfiguration, Agenten, Skills
```

## 13. Fahrplan

1. **Fundament** – Repository, Fabrik, Go-Grundgerüst, Manifest-Prüfung ✔
2. **Kern 1** – Supervisor (Module starten/stoppen/entfernen), Anmeldung (OIDC, Passkeys), Mitglieder, Rollen/Rechte, Verwaltungsoberfläche, CLI
3. **Kern 2** – Test/Prod-Transport mit Rollback, Backups, Updates, Web-Terminal, Prüfprotokoll
4. **Kern 3** – DSGVO-Werkzeuge, Import/Export-Assistent, KI-Gateway, MCP-Gateway, Sprachen
5. **Modul Imkerei** – Stockkarte als Modul: Anmeldung über den Kern, Mitglieder aus dem Kern, Pflicht-Endpunkte
6. **Weitere Module** – Beiträge/SEPA, Termine, Kommunikation, Dokumente, …
