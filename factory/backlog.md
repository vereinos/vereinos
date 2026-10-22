# Backlog

Offene Feature-Ideen, oben = als Nächstes. `/factory next` nimmt die erste Zeile `- [ ]`.
`[~]` = in Arbeit, `[x]` = gemergt. Eine Zeile = ein kleiner, vollständiger Job.

## Einrichtung (von Hand, nicht über die Fabrik)

- Codeberg-Token anlegen (repository + issue, Lesen/Schreiben) und als `CODEBERG_TOKEN` bereitstellen
- Codeberg: Labels (`kern`, `modul:imkerei`, `sicherheit`, `dsgvo`, `ux`, `needs-human`, `factory`), Meilensteine (Kern 1–3, Modul Imkerei), ein Issue je Backlog-Eintrag
- Codeberg-Wiki: erste Seite im Browser anlegen, danach `docs/wiki/` spiegeln
- CI auf Codeberg (Forgejo Actions oder Woodpecker) mit `./scripts/check`

## Kern 1 – Grundlagen

- [x] Kern: Konfiguration aus Datei und Umgebung (`/etc/vereinos/core.json`, `VOS_*`), mit Prüfung und klarer Fehlermeldung beim Start (job kern-konfiguration-4d2d) (#1)
- [x] Kern: Konfiguration absichern – Besitzer der Konfigurationsdatei prüfen, Hinweise zu externer Erreichbarkeit (Absicherung durch den Admin) (job kern-konfiguration-absichern-6b94)
- [x] Kern: SQLite-Speicher für Kerndaten mit vorwärts laufenden Migrationen und Test-Helfer (Entscheidung SQLite vs. PostgreSQL für den Kern in der Spec begründen) (job kern-speicher-791a) (#2)
- [ ] Kern: Mitglieder anlegen, ändern, auflisten, austreten lassen (API + Tests), nur Pflichtfelder plus Löschfrist nach Austritt (#3)
- [ ] Kern: Rollen und Rechte – Rollen mit Rechten, Rechte der Module aus den Manifesten, Prüfung je API-Aufruf (#4)
- [ ] Kern: Anmeldung mit Passkeys und TOTP für Admins, Sitzungen mit Ablauf und Widerruf (#5)
- [ ] Kern: OIDC-Provider für Module (Authorization Code + PKCE), ein Client je installiertem Modul (#6)
- [ ] Kern: Prüfprotokoll für Admin-Aktionen (wer, wann, was), nur anhängen, mit Aufbewahrungsfrist (#7)
- [ ] CLI: `vos members list|add|leave` und `vos roles …` über die Kern-API (#8)
- [~] Oberfläche: Grundgerüst `web/` (React, Tailwind, shadcn) mit Material-3-Design-Tokens aus der Vereinsfarbe, hell/dunkel, ins Go-Binary eingebettet (job web-grundgeruest-d2b6) (#9)
- [ ] Oberfläche: Einrichtungsassistent beim ersten Start (Verein, erster Admin, Sprache) mit „Später“/„Jetzt nicht“ (#10)
- [ ] Oberfläche: Mitgliederliste und Mitglied bearbeiten (#11)
- [ ] i18n: Übersetzungsdateien für Kern und Oberfläche, Quelle de + en, Platzhalter für alle 24 EU-Sprachen + zh, Anbindung an Codeberg Translate (#12)

## Kern 2 – Module und Betrieb

- [ ] Supervisor: Modul aus Manifest installieren und starten (Docker Compose je Modul, gehärtet: rootless, read-only, Limits, eigenes Netz) (#13)
- [ ] Supervisor: Modul stoppen und entfernen – wahlweise mit Daten (`--purge`: Datenbank, Rolle, Volumes) (#14)
- [ ] Kern: Ingress-Proxy zu Modul-Oberflächen mit Anmeldung des Kerns, Zeitlimit und Circuit-Breaker (#15)
- [ ] Oberfläche: Modulübersicht (installieren, entfernen, Zustand, Ressourcen) – ohne Modul-Einstellungen (#16)
- [ ] Supervisor: Backup und Wiederherstellung (Kern + Module), verschlüsselt
- [ ] Betrieb: „Stand“-Datei (Versionen + Konfiguration), `vos stand diff test prod`
- [ ] Betrieb: Transport Test → Produktion mit Freigabe, Backup vorher, Gesundheitsprüfung und automatischem Rollback
- [ ] Betrieb: Updates von Kern und Modulen mit signierten Images
- [ ] Oberfläche: Web-Terminal (xterm) in eine BusyBox-Admin-Shell, nur Admins mit zweitem Faktor, protokolliert
- [ ] Installation: Debian-Paket und Installationsskript für Debian 13, Test- und Produktionsinstanz

## Kern 3 – Daten, KI, Recht

- [ ] DSGVO: Auskunft (Art. 15) über Kern und alle Module via `/vos/export`, als ZIP mit lesbarem Bericht
- [ ] DSGVO: Löschung (Art. 17) über Kern und alle Module via `/vos/erase`, mit Protokoll; im Kern-Speicher nach jeder Löschung `wal_checkpoint(TRUNCATE)` erzwingen, `busy≠0` gilt als gescheiterte Löschung (siehe `core/internal/store/doc.go`)
- [ ] DSGVO: Verarbeitungsverzeichnis (Art. 30) aus Kern- und Modulbeiträgen
- [ ] KI-Gateway: Aufgaben statt Modelle, Anbieter lokal (llama.cpp) und Cloud austauschbar, Pseudonymisierung vor dem Versand
- [ ] Import-Assistent: CSV/XLSX hochladen, KI schlägt Spaltenzuordnung vor, Vorschau mit Fehlern, Mensch bestätigt
- [ ] Export-Assistent: alle Daten als CSV/JSON/XLSX, vCard für Kontakte
- [ ] MCP-Gateway: Kern als MCP-Server mit OAuth, Module melden Werkzeuge im Manifest an
- [ ] Sicherheit: SBOM (CycloneDX) und Signatur je Release (CRA), dazu Lizenzhinweise der Fremdteile (u. a. LICENSE-3RD-PARTY aus modernc.org/sqlite und modernc.org/libc) in den Release-Notices – vor dem ersten ausgelieferten Binary

## Modul Imkerei (aus Stockkarte)

- [ ] Imkerei: Stockkarte-Quellcode als Modul übernehmen (Herkunft und MIT-Lizenz vermerken), läuft eigenständig im Modul-Container
- [ ] Imkerei: Anmeldung über den OIDC-Provider des Kerns statt eigener Konten
- [ ] Imkerei: Halter und Helfer aus den Mitgliedern des Kerns
- [ ] Imkerei: Pflicht-Endpunkte `/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records`
- [ ] Imkerei: Oberfläche hinter dem Ingress (Pfad-Präfix) mit Design-Tokens aus `web/ui`
