# Modulübersicht, Teil 1: Zustand und Ressourcen sehen (Supervisor-Schnittstelle, Kern-API, Oberfläche)

## Ziel
Admins sehen heute nur per `vos-supervisor list` im Terminal, welche Module laufen, und Ressourcen gar nicht. Danach zeigt die Verwaltung unter `/verwaltung/module` jedes Modul mit Version, Zustand (läuft, angehalten, gestört …), Speicher- und CPU-Verbrauch gegen seine Grenzen und einem Link zum Öffnen. Dafür entsteht der Weg Kern → Supervisor, auf dem Teil 2 (installieren, entfernen) aufsetzt.

## Umfang
Annahmen: Teil 1 liest nur. Recht ist das vorhandene `core.system.read` (Zustand des Systems, ändert nichts, wie Domain/Zertifikate); `core.modules.manage` kommt erst mit Teil 2. Keine Migration (falls doch nötig: 0027), kein Prüfprotokoll-Eintrag (nur Lesen), keine neue Abhängigkeit. Der Kern spricht nie mit Docker und importiert `core/internal/supervisor` nicht; der Supervisor importiert weiter keine Kern-Pakete (`imports_test.go` bleibt grün).

**Supervisor (`core/internal/supervisor`, `core/cmd/vos-supervisor`)**
- Neuer Befehl `vos-supervisor serve --socket <pfad> [--socket-group <gruppe>] [--dir <dir>]`: HTTP/1.1 **nur über einen Unix-Socket**, nie TCP. Einziger Endpunkt `GET /v1/modules`; alles andere 404 bzw. 405. Server mit `ReadHeaderTimeout` 5 s, `WriteTimeout` 15 s, kleinen `MaxHeaderBytes`; SIGTERM beendet sauber und löscht den Socket.
- Socket: Elternordner muss dem eigenen Benutzer gehören und darf für andere nicht schreibbar sein (Prüfung wie beim Zustandsordner); eine liegengebliebene Socket-Datei wird nur ersetzt, wenn sie ein Socket ist. Rechte `0660`, mit `--socket-group` per `os/user` + `chown` der Gruppe des Kerns zugeordnet (Fehler → Exit 2). Unter Windows nur Pfadprüfung (AF_UNIX geht ab Windows 10).
- Antwort je installiertem Modul (`state.json`): `id`, `name` (aus der gespeicherten `module.json`), `version`, `digest`, `installed_at`, `database`, `state` und `db_state` wie `list` (Container-Zustand, Health), `resources`: `memory_limit_mb`, `cpu_limit` (aus der gespeicherten `compose.json`, Modul + `db` addiert), `memory_used_bytes`, `cpu_percent` (bei Fehler `null`).
- Neue Docker-Methode `Stats(ctx, names)`: `docker stats --no-stream --format '{{json .}}' -- <container…>` ohne Shell, Zeitlimit 10 s, tabellengetriebene Parser-Tests für `MemUsage`/`CPUPerc` (`1.5MiB / 256MiB`, `0.00%`, `--`).
- `list` und `serve` nutzen dieselbe Sammelfunktion. `serve` hält das Ergebnis 10 s vor und fragt Docker nie parallel (Mutex); die Sperrdatei wird nicht genommen (nur Lesen, wie `list`).

**Kern**
- Konfigurationsschlüssel `supervisor_socket` (Datei, `VOS_SUPERVISOR_SOCKET`, `vos-core config set`), Standard leer = „nicht verbunden“; Prüfung: absoluter Pfad.
- Paket `core/internal/modules`: Client (eigener `http.Transport` mit Unix-Dial, Gesamtzeitlimit 3 s, Antwort höchstens 256 KiB; jede ID gegen `manifest.ValidID`, Zahlen ≥ 0, Zustände aus fester Liste; Unpassendes wird verworfen und geloggt ohne Inhalt).
- `GET /api/v1/modules` mit `core.system.read`. Antwort `{ "supervisor": "ok"|"off"|"unavailable", "modules": [...] }`. Je Modul zusätzlich aus dem Kern: `sign_in` (OIDC-Client vorhanden), `url` (Modul-Adresse, nur wenn der Ingress das Modul gerade bedient), `disturbed` (Circuit-Breaker offen; neue Lesemethode am `ingress.Proxy`). Module, die nur im Kern registriert sind, erscheinen mit `managed: false`. Zustand normiert: `running`, `starting`, `stopped`, `failing`, `unknown`. Ein langsamer oder fehlender Supervisor führt nie zu 5xx, nur zu `"unavailable"`.

**Oberfläche (`web/app`)**
- Seite `/verwaltung/module`, Kachel in `ADMIN_TILES` (Navigation hat schon fünf Ziele), `RequireRight anyOf=[core.system.read]`, `lib/modules.ts` mit Typen und Abruf.
- Je Modul eine Karte: Name (Sprache der Oberfläche, Rückfall `en`), Version, Zustands-Chip (Text + Symbol, nicht nur Farbe), „seit <Datum>“ über die Locale, Speicher als Fortschrittsbalken „120 MB von 384 MB“, CPU „3 % von 1 Kern“, Knopf „Öffnen“ (nur mit `url`, neuer Tab), Hinweis „Anmeldung noch nicht eingerichtet“ mit Hilfe-Link bei `sign_in: false`.
- Banner bei `off` („Supervisor nicht verbunden“ + Hilfe) und `unavailable` („Zustand gerade nicht abrufbar“), Leerzustand, Knopf „Aktualisieren“. Material-3-Tokens aus `web/ui`, alle Texte in `de.json`/`en.json`.
- Hilfeseite `docs/hilfe/{de,en}/module.md` (Supervisor verbinden, Zustände erklärt); Doku in `docs/supervisor.md` (Abschnitt „Schnittstelle für den Kern“) und `docs/konfiguration.md`.

## Nicht im Umfang
Installieren, Entfernen, Starten, Anhalten über API oder Oberfläche; Modulkatalog; Modul-Einstellungen; Aufruf von `/vos/health` (Token-Logik gehört kern-modul-endpunkte-token-076c, `core/internal/modcall` wird nicht angefasst); Plattenverbrauch der Volumes; systemd-Unit; `vos modules list`.

## Akzeptanzkriterien
1. `vos-supervisor serve` mit Fake-Docker: `GET /v1/modules` liefert installierte Module mit Zustand und Ressourcen; `POST`, andere Pfade und `..` in Pfaden ergeben 405/404 (Test über echten Socket in kurzem `os.MkdirTemp`-Ordner, Pfadlänge macOS).
2. Socket hat Rechte `0660`; Elternordner mit Schreibrecht für andere oder Symlink → Exit 2; ein normaler Datei-Platzhalter am Socket-Pfad wird nicht gelöscht → Exit 2.
3. Zwei Abrufe innerhalb von 10 s rufen `ComposePS`/`Stats` nur einmal auf; parallele Abrufe lösen höchstens einen Docker-Lauf aus.
4. `Stats`-Parser: Tabellentest mit KiB/MiB/GiB, `%`, `--` und kaputten Zeilen (→ `null`, kein Absturz).
5. Kern: ohne `supervisor_socket` → `200 {"supervisor":"off"}` mit den im Kern registrierten Modulen (`managed:false`); Socket ohne Antwort → nach ≤ 3 s `"unavailable"`; übergroße oder ungültige Antwort → `"unavailable"`, kein Panic.
6. Ohne `core.system.read` → 403; ohne Sitzung → 401 (Handler-Tests).
7. Zusammenführung: Modul mit OIDC-Client und Ingress bekommt `url` und `sign_in:true`; offener Breaker → `disturbed:true`.
8. Oberfläche (vitest): Karte zeigt Zustand, Balken, „Öffnen“ nur mit `url`; Banner für `off`/`unavailable`; ohne Recht „Dafür fehlt dir die Berechtigung“; kein fester Farbwert (`no-fixed-colors.test.ts`), i18n-Test grün, Hilfe-Links zeigen auf vorhandene Überschriften.
9. Manuell: `vos-supervisor install` eines Testmoduls, `serve`, Kern mit `VOS_SUPERVISOR_SOCKET`, Seite zeigt „läuft“ und Verbrauch; nach `vos-supervisor stop` und „Aktualisieren“ (nach ≤ 10 s) „angehalten“.
10. `./scripts/check` grün.

## Sicherheit & Datenschutz
- Kein TCP-Port: Erreichbar ist der Supervisor nur für Prozesse mit Zugriff auf die Socket-Datei (Supervisor-Benutzer und Gruppe des Kerns). Module erreichen ihn nicht: Der Socket liegt außerhalb jedes Compose-Mounts, Container haben kein Host-Netz. Die Schnittstelle ändert nichts; ein übernommener Kern kann darüber nur Zustand und Verbrauch lesen.
- Der Kern behandelt Antworten des Supervisors als nicht vertrauenswürdig (Größe, Zeit, Werte geprüft); der Supervisor gibt keine Logs, Umgebungsvariablen, Pfade der Zugangsdaten oder Compose-Inhalte heraus.
- Keine personenbezogenen Daten (Modul-IDs, Versionen, Zahlen); in Logs nur Modul-ID und Fehlerart. Nichts wird gespeichert, also keine Löschfrist.
- Rechte prüft der Server; die Kachel folgt nur `core.system.read`.

## Bedienung
Reine Übersicht, kein Assistent. Zustände in Alltagssprache („läuft“, „startet“, „angehalten“, „gestört“, „unbekannt“), Zahlen und Datum über die Locale, WCAG 2.2 AA (Balken mit `aria-valuenow`/Text). Alle Texte über i18n (de + en).

## Vorbild
Home Assistant: Der Supervisor hat eine eigene API, Home Assistant Core fragt sie statt Docker; Felder nach `/addons/<slug>/stats` (`cpu_percent`, `memory_usage`, `memory_limit`). YunoHost für Teil 2 (Lebenszyklus, `--purge`, Protokoll je Vorgang).

## Später
- **Teil 2 – installieren und entfernen:** Katalog = mit dem Paket ausgelieferte Manifeste (`/usr/share/vereinos/modules/*/module.json`, `--catalog`), nur der Supervisor liest sie, der Kern nennt nur eine ID (nie Manifest oder Image); `core.modules.manage` mit frischer Bestätigung; asynchron (`202` + Vorgangs-ID, Status abfragen, ein Vorgang zugleich über die vorhandene Sperrdatei); Entfernen mit Daten nur nach Eintippen der Modul-ID, Standard „ohne Daten“; Prüfprotokoll; zusätzlich Peer-Prüfung `SO_PEERCRED`.
- **Teil 3:** Installation legt Modul-Adresse und OIDC-Client an und Ingress/Rechte-Katalog laden ohne Neustart nach (Backlog-Zeile „Supervisor: install legt Modul-Adresse …“).
- Starten/Anhalten in der Oberfläche, Plattenverbrauch je Modul, `vos modules list`, systemd-Unit mit Socket (#22), Gesundheit über `/vos/health` nach dem Token-Job.
