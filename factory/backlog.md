# Backlog

Offene Feature-Ideen, oben = als Nächstes. `/factory next` nimmt die erste Zeile `- [ ]`.
`[~]` = in Arbeit, `[x]` = gemergt. Eine Zeile = ein kleiner, vollständiger Job.

## Als Nächstes (Stand 2026-10-24)

Kern 1 steht bis TOTP (#36). Reihenfolge, mit dem Maintainer abgestimmt:

1. **Etappe 1 – Kern 1 abschließen:** #39, #40 und der Sammeljob sind gemergt (Migration 0007). #41 „weitere Konten einladen“ (Migration 0008) und #42 „Konten sperren/löschen“ (Migration 0009, mit gemerkten Rollen beim Sperren) sind gemergt. Oberfläche zum Sperren/Entsperren/Löschen und reauth für alle Rollen-Schreibaufrufe sind gemergt. Am 2026-10-23 dazu gemergt: vertrauenswürdige Reverse-Proxys, Regel für das letzte Admin-Konto (Variante A, Migration 0010) und CLI `vos login|members|roles` (#8). Danach gemergt: fehlgeschlagene Anmeldungen als Zähler im Prüfprotokoll und Einrichtungsassistent (#10, Migration 0011). Am Wochenende dazu gemergt: Prüfprotokoll fälschungssicher (HMAC-Kette, Migration 0012, `vos-core audit verify`) und OIDC-Provider für Module (#6, Migration 0013); `go test -race` läuft per Docker grün. Danach gemergt: externe Anmeldung (#38, allgemeiner OIDC-Client, Migration 0014) mit Pflicht zum zweiten Faktor (#37) samt Oberfläche. Etappe 1 ist damit abgeschlossen; offen bleibt nur i18n (#12, bewusst später).
2. **Etappe 2 – CI und Windows:** `.forgejo/workflows/check.yml` ist da; läuft auf Codeberg erst, wenn das Repo öffentlich ist (gehostete Runner nur für öffentliche Repos) oder ein eigener Runner eingetragen ist. Windows-11-Rechner ist eingerichtet (2026-10-23): Hürden waren fehlende PowerShell-Befehle (jetzt in `CONTRIBUTING.md`) und der SSH-Schlüssel mit Passphrase (Claude-Shell nutzt den laufenden ssh-agent). Offen: CI auf Codeberg (Repo öffentlich oder eigener Runner – Entscheidung Maintainer).
3. **Etappe 3 – Kern 2:** Supervisor (#13, #14), PostgreSQL je Modul und Ingress (#15, Subdomain je Modul) sind gemergt. Eindeutige Modul-Adresse (Migration 0016) und TLS per ACME (Migration 0017) sind gemergt. Als Nächstes: Einrichtungsschritt „Domain“, dann die Kern-Dienste (Leiste, Schreibtisch, Benachrichtigungen, Postfach, Kalender, Kacheln, Chat), erst danach Module wie die Imkerei.

Bewusst später: i18n (#12), KI-Gateway, Import/Export, DSGVO-Werkzeuge.

Entscheidungen 2026-10-23 (Maintainer): Docker Desktop wird auf dem Windows-PC installiert (für Supervisor, Imkerei und `go test -race` im Container). Repo bleibt vorerst privat, also noch keine CI auf Codeberg. OIDC für Module (#6): Modul erfährt pseudonyme Kennung je Modul, Anzeigename und die Modul-Rechte des Kontos; E-Mail nur, wenn das Manifest sie begründet anfordert. Externe Anmeldung (#38): zuerst ein allgemeiner OIDC-Client (Issuer-URL, Client-ID), Google und Microsoft als Voreinstellungen, Apple später.
Entscheidung 2026-10-24 (Maintainer): PostgreSQL läuft je Modul in einem eigenen Container (nicht eine gemeinsame Instanz wie bisher in docs/architektur.md) – architektur.md entsprechend anpassen (zweite Person nötig).
Entscheidung 2026-10-24 (Maintainer, revidiert): Ingress (#15) routet Module über eine eigene Subdomain je Modul (`<id>.<host>`, lokal `<id>.localhost`), nicht über einen Pfad – Modul-Code bleibt damit von Kern-Sitzung, Kern-Seiten und Browser-Speicher des Kerns getrennt. Ziel ist ein eigener Debian-Server (VPS) mit öffentlicher Domain; Wildcard-DNS empfohlen, aber kein Wildcard-Zertifikat nötig. Zertifikate soll der Kern selbst automatisch holen (ACME/Let's Encrypt je Host, HTTP-01) – eigener Job nach #15. Login-Gate (Forward-Auth) im Ingress kommt später.
Entscheidung 2026-10-24 (Maintainer, Einrichtung für Laien): Zielgruppe sind Nicht-ITler – Ablauf VPS bestellen, `apt install vos`, DNS anlegen, im Browser einloggen. Kein Wildcard-Zertifikat (kein DNS-01, keine Zugangsdaten zum DNS-Anbieter). Stattdessen zwei DNS-Einträge (`verein.example` und `*.verein.example` → IP des VPS), die der Einrichtungsassistent mit echter IP vorgibt und live prüft; Zertifikate holt der Kern danach allein. Jede Modul-Installation bekommt eine eigene, eindeutige Adresse `<id>-<zufall>.<host>` (stabil solange installiert, neu nach Entfernen und Neuinstallation), damit Browserdaten eines alten Moduls nie bei einem neuen landen; Module öffnet man über das Dashboard. Let's-Encrypt-Limits (Stand 2026-08: 50 Zertifikate/Domain/7 Tage, ARI-Erneuerungen ausgenommen, Fehlversuche je Name pausieren) werden durch Selbsttest vor jeder Bestellung und Backoff eingehalten.
Entscheidung 2026-10-24 (Maintainer, Konfigurator): Eine Website erzeugt keine individuellen Installationsskripte (auch nicht per KI), sondern nur eine individuelle Konfiguration als Daten; Skript bzw. Paket sind für alle gleich und signiert. Die Seite läuft rein im Browser, damit die Kosten nahe null bleiben.
Entscheidung 2026-10-24 (Maintainer, Kern-Dienste und Oberfläche): Querschnittsfunktionen sind Kern-Dienste, Module liefern nur über die Kern-API zu (Benachrichtigungen, Postfach, Kalender, Schreibtisch-Kacheln) und zeigen ihren eigenen Ausschnitt; die Kern-Dienste kommen vor weiteren Modulen (auch vor der Imkerei). Bedienung wie MS365/Proton: gemeinsame obere Leiste in Kern und jedem Modul (oben links Modul-Raster, rechts Glocke, Chat, Postfach, Profil; als Web Component im SDK, Pflicht für Module, Daten per Kern-API nur für registrierte Modul-Adressen) und ein „Schreibtisch“ als Startseite (Heute, Neu, Kacheln, offene Assistenten; Kacheln sind Daten, gezeichnet vom Kern, kein Modul-Code im Kern). Rechts- und Transaktionssicherheit zuerst: unveränderbare Ablage im Postfach (Hash-Kette), Zustellnachweis (zugestellt/Hinweis versandt/geöffnet), Idempotenz-Schlüssel und Outbox, damit nichts doppelt oder verloren geht; Doku mit Mustertext für die Satzung (elektronische Zustellung über das Portal). Kein eigener Mailserver und kein Inhaltsversand per E-Mail: Hinweise zuerst per Web-Push, zusätzlich optional E-Mail-Hinweis ohne Inhalt über ein vorhandenes Vereinspostfach (SMTP-Absender). Chat auf Matrix-Basis (schlanker Homeserver als Container, Anmeldung per VereinOS-OIDC, Räume für Rollen/Abteilungen automatisch, Element-Apps, Ende-zu-Ende-Verschlüsselung); keine Brücken zu Signal/WhatsApp (keine offiziellen Schnittstellen, Nutzungsbedingungen).

## Einrichtung (von Hand, nicht über die Fabrik)

- Codeberg-Token anlegen (repository + issue, Lesen/Schreiben) und als `CODEBERG_TOKEN` bereitstellen
- Codeberg: Labels (`kern`, `modul:imkerei`, `sicherheit`, `dsgvo`, `ux`, `needs-human`, `factory`), Meilensteine (Kern 1–3, Modul Imkerei), ein Issue je Backlog-Eintrag
- Codeberg-Wiki: erste Seite im Browser anlegen, danach `docs/wiki/` spiegeln
- CI auf Codeberg: Workflow `.forgejo/workflows/check.yml` liegt bereit; Repo öffentlich schalten und unter *Einstellungen → Einheiten* „Actions“ aktivieren

## Kern 1 – Grundlagen

- [x] Kern: Konfiguration aus Datei und Umgebung (`/etc/vereinos/core.json`, `VOS_*`), mit Prüfung und klarer Fehlermeldung beim Start (job kern-konfiguration-4d2d) (#1)
- [x] Kern: Konfiguration absichern – Besitzer der Konfigurationsdatei prüfen, Hinweise zu externer Erreichbarkeit (Absicherung durch den Admin) (job kern-konfiguration-absichern-6b94)
- [x] Kern: SQLite-Speicher für Kerndaten mit vorwärts laufenden Migrationen und Test-Helfer (Entscheidung SQLite vs. PostgreSQL für den Kern in der Spec begründen) (job kern-speicher-791a) (#2)
- [x] Kern: Mitglieder anlegen, ändern, auflisten, austreten lassen (API + Tests), nur Pflichtfelder plus Löschfrist nach Austritt (job kern-mitglieder-4769) (#3)
- [x] Kern: Rollen und Rechte – Rollen mit Rechten, Rechte der Module aus den Manifesten, Prüfung je API-Aufruf (job kern-rollen-0560) (#4)
- [x] Kern: Anmeldung mit Passkeys und TOTP für Admins, Sitzungen mit Ablauf und Widerruf (job kern-anmeldung-2a0b) (#5)
- [x] **Pflicht vor erstem Release:** Kern: TOTP als zweiter Faktor und Rückfall, Wiederherstellung ohne Passkey (`vos-core recover` mit lokalem Zugriff), weitere Passkeys je Konto verwalten (job kern-totp-30e5) (#36)
- [x] Kern: Anmeldung über externe Anbieter (OIDC: Google, Microsoft, Apple) – optional, standardmäßig aus, Admin schaltet je Verein frei; ersetzt den eigenen zweiten Faktor nicht (#38) (job kern-externe-anmeldung-77e4)
- [x] Kern: Pflicht zum zweiten Faktor zusammen mit #38 bauen – erst mit externen Anbietern gibt es Anmeldungen ohne eigenen Faktor (Entscheidung 2026-10-22): Hinweis im Onboarding (mit „Später“), höchstens 10 Anmeldungen ohne Passkey/TOTP, ab der 6. Hinweis, danach erzwungene Einrichtung; Admins sofort (siehe docs/architektur.md Abschnitt 3) (#37) (job kern-externe-anmeldung-77e4)
- [x] Oberfläche: externe Anmeldung und zweiter Faktor – Knöpfe „Mit … anmelden“ auf der Anmeldeseite, Einladung mit Anbieter annehmen, Verknüpfen/Lösen auf der Sicherheitsseite, Hinweis-Assistent zum zweiten Faktor mit „Später“/„Jetzt nicht“ (ab der 6. Anmeldung), erzwungene Einrichtung bei 403 second_factor_required, freundliche Texte je Fehlercode (Hinweise aus den UX-Reviews zu #38/#37); setzt #38/#37 voraus (job web-externe-anmeldung-1ade)
- [x] **Pflicht vor Einsatz mit Internetzugang:** Kern: vertrauenswürdige Reverse-Proxys (`trusted_proxies`, X-Forwarded-For nur von dort) für Rate-Limit und Protokoll – sonst teilen sich alle Clients hinter dem Proxy ein Limit (job kern-trusted-proxies-8ad8)
- [x] Kern: fehlgeschlagene Anmeldungen im Prüfprotokoll je Grund und Minute zusammenfassen (Zähler), damit anonyme Anfragen das Protokoll nicht fluten (job kern-login-fehler-zaehlen-8fd3)
- [x] Kern: Abmelden und Sitzungsverwaltung vom Anmelde-Rate-Limit ausnehmen; `access.DenyAll` und veralteten Paketkommentar in `core/internal/access/access.go` aufräumen; `Cache-Control: no-store` für index.html der Oberfläche (kein bfcache nach Abmeldung) (job kern-aufraeumen-3634)
- [x] Kern: flackernden Test `TestSetupConcurrentFinishCreatesOneAccount` beheben – zweite gleichzeitige Ersteinrichtung bekommt 401 statt 409 (harmlos, ein Konto entsteht; Statuscode und Test vereinheitlichen) (job kern-aufraeumen-3634)
- [x] **Pflicht vor weiteren Konten:** Kern: Mitglieder-Änderungen ins Prüfprotokoll (Akteur user/<id>, Ziel member/<id>) (#39) (job kern-mitglieder-audit-d957)
- [x] Kern: Rollen nur an existierende Konten vergeben; last_admin zählt nur echte Konten (#40) (job kern-rollen-konten-46e3)
- [x] Kern: weitere Konten einladen – Admin erzeugt Einladungslink (einmalig, mit Ablauf) für ein Mitglied, Annahme legt Konto mit Passkey an; Rollen danach über die Rollen-API; setzt #39 und #40 voraus (#41) (job kern-konten-einladen-e4cb)
- [x] **Pflicht vor Einsatz mit echten Mitgliedern:** Kern: Konten sperren und löschen – beim Austritt bzw. bei Löschung des Mitglieds verliert das Konto Anmeldung und Rollen (heute behält es beide, siehe docs/mitglieder.md); Admin kann Konten sperren/löschen (eigenes Recht, vorher `RemovePrincipal`, Prüfprotokoll) (#42) (job kern-konten-sperren-c9b6)
- [x] Oberfläche: Rollen verwalten – auf der Seite Konten Rollen je Konto anzeigen, vergeben und entziehen (bestehende Rollen-API, Fehler last_admin/unknown_account/403 verständlich), Übersicht der Rollen mit Rechten (#43) (job web-rollen-verwalten-094c)
- [x] Oberfläche: Konten sperren, entsperren und löschen auf /konten (API aus #42) – Rückfrage mit Fokus auf „Abbrechen“, beim Entsperren gemerkte Rollen vorausgewählt (nicht vergebbare deaktiviert mit Begründung), Texte je Fehlercode (self, last_admin, member_left, reauth_required), verständlicher Text bei Anmeldung eines gesperrten Kontos (Hinweise aus den UX-Reviews zu #42) (job web-konten-sperren-ff20)
- [x] Kern: letztes Admin-Konto eines Ausgetretenen – wird beim Austritt nicht gesperrt (sonst kein Admin mehr); nach Löschung des Mitglieds bleibt es aktiv ohne Mitglied. Entscheidung 2026-10-23 (Variante A): Konto bleibt aktiv, dauerhafter Hinweis für alle Admins auf der Startseite, bis ein zweites Admin-Konto existiert; Löschung des Mitglieds lässt das Konto ohne Mitglied bestehen und steht im Prüfprotokoll (nach #42) (job kern-letztes-admin-5262)
- [x] Kern: frische Bestätigung (reauth) für Rollen vergeben/entziehen – `PUT`/`DELETE /api/v1/roles/{id}/principals/{principal}` antworten `reauth_required` wie Einladungen; die Oberfläche aus #43 ist vorbereitet (nach #42) (job kern-rollen-reauth-167d)
- [x] Kern: OIDC-Provider für Module (Authorization Code + PKCE), ein Client je installiertem Modul (#6) (job kern-oidc-module-4195)
- [x] Kern: Prüfprotokoll für Admin-Aktionen (wer, wann, was), nur anhängen, mit Aufbewahrungsfrist (job kern-pruefprotokoll-736b) (#7)
- [x] Kern: Prüfprotokoll fälschungssicher machen – HMAC-Kette über die Einträge (Schlüssel außerhalb der Datenbank), Prüfbefehl `vos audit verify`; dazu Index auf `target_id` für Auskünfte (job kern-pruefprotokoll-hmac-b136)
- [x] CLI: `vos members list|add|leave` und `vos roles …` über die Kern-API (#8) (job cli-members-roles-703b)
- [x] Oberfläche: Grundgerüst `web/` (React, Tailwind, shadcn) mit Material-3-Design-Tokens aus der Vereinsfarbe, hell/dunkel, ins Go-Binary eingebettet (job web-grundgeruest-d2b6) (#9)
- [x] Oberfläche: Einrichtungsassistent beim ersten Start (Verein, erster Admin, Sprache) mit „Später“/„Jetzt nicht“ (#10) (job web-einrichtungsassistent-853d)
- [x] Oberfläche: Mitgliederliste und Mitglied bearbeiten (job web-mitgliederliste-84bd) (#11)
- [ ] i18n: Übersetzungsdateien für Kern und Oberfläche, Quelle de + en, Platzhalter für alle 24 EU-Sprachen + zh, Anbindung an Codeberg Translate (#12)

## Kern 2 – Module und Betrieb

- [x] Supervisor: Modul aus Manifest installieren und starten (Docker Compose je Modul, gehärtet: rootless, read-only, Limits, eigenes Netz) (#13) (job supervisor-installieren-fd76)
- [x] Supervisor: Modul stoppen und entfernen – wahlweise mit Daten (`--purge`: Datenbank, Rolle, Volumes) (#14) (job supervisor-entfernen-a2f3)
- [x] Supervisor: PostgreSQL je Modul – eigene Datenbank und Rolle je Modul mit `database: postgres` (Zugangsdaten nur für das Modul, Netz nur zum Modul), `remove --purge` löscht Datenbank und Rolle (purgeSteps aus #14); Voraussetzung für Imkerei (job supervisor-postgres-abec)
- [x] Kern: Ingress-Proxy zu Modul-Oberflächen mit Anmeldung des Kerns, Zeitlimit und Circuit-Breaker (#15) (job kern-ingress-6184)
- [x] Kern: eindeutige Adresse je Modul-Installation `<id>-<zufall>.<host>` – bei Installation erzeugt und gespeichert (Migration 0016), stabil solange installiert, neu nach Entfernen; Ingress, `Hosts`/`HostAllowed`, OIDC-Redirect-URIs und `ingress list` nutzen sie; vor dem TLS-Job (job kern-modul-adresse-ab30)
- [ ] Supervisor: `install` legt Modul-Adresse und OIDC-Client selbst an und gibt `VOS_MODULE_URL` ans Modul, `remove` löscht den Client (neue Adresse bei Neuinstallation); Hinweis `--redirect-uri /callback` statt `<url>`; Folgejob aus kern-modul-adresse-ab30
- [x] Kern: TLS mit automatischen Zertifikaten (ACME/Let's Encrypt, HTTP-01) für die Kern-Domain und jede installierte Modul-Subdomain – optional einschaltbar (Standard für VPS), Kern lauscht dann selbst auf 80/443, Zertifikate und Kontoschlüssel verschlüsselt im Datenordner, Erneuerung automatisch, nur für bekannte Hosts (kein On-Demand für beliebige Namen); Betrieb hinter eigenem Reverse-Proxy bleibt möglich; vor jeder Bestellung Selbsttest (DNS zeigt auf eigene IP, Port 80 von außen erreichbar), Backoff nach Fehlern, Status „Zertifikat ausstehend“ mit Grund, Tests nur gegen Let's-Encrypt-Staging; nach #15 und der eindeutigen Modul-Adresse (job kern-tls-acme-25a0)
- [ ] Oberfläche: Einrichtungsassistent Schritt „Domain“ – zeigt die zwei DNS-Einträge mit echter IP zum Abtippen, prüft sie live (grüner Haken bzw. Hinweis in Alltagssprache), kurze Anleitungen für gängige Anbieter (IONOS, Strato, Hetzner, netcup), schaltet danach TLS ein; ohne `*`-Eintrag läuft der Kern, Module mit Oberfläche zeigen den fehlenden Eintrag an; nach dem TLS-Job
- [ ] Kern: TLS-Folgen – ARI-Erneuerung, sobald x/crypto/acme sie kann (Go issue 60958); Problemtyp der CA bei `acme_failed` speichern und im Hinweis nennen; Benachrichtigung bei `paused` oder baldigem Ablauf (über Kern-Benachrichtigungen)
- [ ] Oberfläche: gemeinsame obere Leiste – Modul-Raster oben links (auf dem Handy als Fläche von unten), Glocke, Chat, Postfach, Profil; als Web Component im SDK für Module, Kern-API für Modulliste und Zähler (CORS nur für registrierte Modul-Adressen)
- [ ] Oberfläche: Schreibtisch als Startseite – Heute (Termine, fällige Aufgaben), Neu (Benachrichtigungen, Postfach), Kacheln, offene Assistenten; Kacheln ausblenden und sortieren
- [ ] Kern: Benachrichtigungen – Kern-API für Module (an Mitglied oder Rolle, Titel, Text, Link, Wichtigkeit, Idempotenz-Schlüssel), Glocke, Web-Push (PWA), optional E-Mail-Hinweis ohne Inhalt über vorhandenes Vereinspostfach (SMTP), Einstellungen je Modul und Art, Recht im Manifest
- [ ] Kern: Postfach mit Zustellnachweis – Module stellen Dokumente (PDF) zu, unveränderbare Ablage (Hash-Kette), Protokoll zugestellt/Hinweis versandt/geöffnet, Druckliste für Mitglieder ohne digitale Zustellung, Outbox und Idempotenz, Auskunft/Löschung unter Beachtung von Aufbewahrungspflichten; Doku mit Mustertext für die Satzung
- [ ] Kern: Kalender – Module melden Termine an, zentrale Ansicht und Ausschnitt je Modul, persönlicher iCal-Link je Mitglied (widerrufbar)
- [ ] Kern: Schreibtisch-Kacheln – Module liefern Kachel-Daten (Zahl, Liste, nächster Termin) über die Kern-API, der Kern zeichnet sie (Material 3)
- [ ] Kern: Chat auf Matrix-Basis – schlanker Homeserver als Container, Anmeldung per VereinOS-OIDC, Räume für Rollen und Abteilungen automatisch, Chat-Symbol in der Leiste, Hinweis auf Element-Apps; Auswahl des Homeservers in der Spec begründen
- [ ] Kern: Pflicht-Endpunkte der Module (`/vos/health`, `/vos/export`, `/vos/erase`) verlangen ein Token des Kerns – heute schützt sie nach außen nur die Pfadsperre im Ingress (Restrisiko Unicode-Varianten, Kodierungstiefe); Folgejob aus kern-ingress-6184
- [ ] Doku: `docs/architektur.md` an PostgreSQL-Container je Modul, Subdomain-Ingress mit eindeutiger Modul-Adresse und TLS per ACME auf 80/443 anpassen (braucht zweite Person)
- [ ] Oberfläche: Modulübersicht (installieren, entfernen, Zustand, Ressourcen) – ohne Modul-Einstellungen (#16)
- [ ] Supervisor: Backup und Wiederherstellung (Kern + Module), verschlüsselt (#17)
- [ ] Betrieb: „Stand“-Datei (Versionen + Konfiguration), `vos stand diff test prod` (#18)
- [ ] Betrieb: Transport Test → Produktion mit Freigabe, Backup vorher, Gesundheitsprüfung und automatischem Rollback (#19)
- [ ] Betrieb: Updates von Kern und Modulen mit signierten Images (#20)
- [ ] Oberfläche: Web-Terminal (xterm) in eine BusyBox-Admin-Shell, nur Admins mit zweitem Faktor, protokolliert (#21)
- [ ] Installation: Debian-Paket und Installationsskript für Debian 13, Test- und Produktionsinstanz; Release-Build baut vorher die Oberfläche (pnpm build), sonst enthält das Binary nur die Hinweisseite; erstes Release erst nach #36 (TOTP und Wiederherstellung) (#22)
- [ ] Installation: Konfigurator-Website – statische Seite nur im Browser (z. B. Codeberg Pages, kein Server, keine Speicherung): Vereinsname, Domain, Sprache, Module abfragen, die zwei DNS-Einträge anzeigen und von außen prüfen (Hinweis: DNS-over-HTTPS-Dienst sieht die Domain), am Ende genau ein Befehl zum Kopieren; das Installationsskript ist für alle gleich und signiert, individuell ist nur die Konfiguration als Daten (kein generierter Code, keine Passwörter oder Schlüssel), der Einrichtungsassistent übernimmt sie vorausgefüllt; KI-Chat höchstens später als Zusatz; nach #22 und dem Einrichtungsschritt „Domain“

## Kern 3 – Daten, KI, Recht

- [ ] DSGVO: Auskunft (Art. 15) über Kern und alle Module via `/vos/export`, als ZIP mit lesbarem Bericht (#23)
- [ ] DSGVO: Löschung (Art. 17) über Kern und alle Module via `/vos/erase`, mit Protokoll; im Kern-Speicher nach jeder Löschung `wal_checkpoint(TRUNCATE)` erzwingen, `busy≠0` gilt als gescheiterte Löschung (siehe `core/internal/store/doc.go`) (#24)
- [ ] DSGVO: Verarbeitungsverzeichnis (Art. 30) aus Kern- und Modulbeiträgen (#25)
- [ ] KI-Gateway: Aufgaben statt Modelle, Anbieter lokal (llama.cpp) und Cloud austauschbar, Pseudonymisierung vor dem Versand (#26)
- [ ] Import-Assistent: CSV/XLSX hochladen, KI schlägt Spaltenzuordnung vor, Vorschau mit Fehlern, Mensch bestätigt (#27)
- [ ] Export-Assistent: alle Daten als CSV/JSON/XLSX, vCard für Kontakte (#28)
- [ ] MCP-Gateway: Kern als MCP-Server mit OAuth, Module melden Werkzeuge im Manifest an; Pfad `/mcp` im SPA-Fallback von `core/internal/webui` reservieren (#29)
- [ ] Sicherheit: SBOM (CycloneDX) und Signatur je Release (CRA), dazu Lizenzhinweise der Fremdteile (u. a. LICENSE-3RD-PARTY aus modernc.org/sqlite und modernc.org/libc) in den Release-Notices – vor dem ersten ausgelieferten Binary (#30)

## Modul Imkerei (aus Stockkarte)

- [ ] Imkerei: Stockkarte-Quellcode als Modul übernehmen (Herkunft und MIT-Lizenz vermerken), läuft eigenständig im Modul-Container (#31)
- [ ] Imkerei: Anmeldung über den OIDC-Provider des Kerns statt eigener Konten (#32)
- [ ] Imkerei: Halter und Helfer aus den Mitgliedern des Kerns (#33)
- [ ] Imkerei: Pflicht-Endpunkte `/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records` (#34)
- [ ] Imkerei: Oberfläche hinter dem Ingress (Pfad-Präfix) mit Design-Tokens aus `web/ui` (#35)
