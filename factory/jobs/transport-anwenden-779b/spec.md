# Transport 19b-i: Modul-Updates aus einem Plan freigeben und anwenden (API, Supervisor, CLI)

## Ziel
Mit `vos stand plan` sieht die Administration seit 19a, welche Modul-Updates die Produktion braucht, muss sie aber einzeln per `vos-supervisor update` auf dem Server ausführen. Danach gibt eine Person mit `core.transport.apply` den Plan frisch bestätigt frei. Der Supervisor arbeitet ihn als einen Auftrag ab: erst Backup, dann ein Update nach dem anderen mit Gesundheitsprüfung, beim ersten Fehler Abbruch mit Rollback des Moduls. Ergebnis und Freigabe stehen im Prüfprotokoll.

## Umfang
Annahmen: 19b-i wendet **nur `module_update`-Schritte** an. Ein Plan mit `core_update` wird abgelehnt (`core_update_required`), weil der Katalog mit dem Kern-Paket kommt: erst Kern per `.deb` von Hand aktualisieren, dann neu planen. Ein Plan mit `module_install` wird abgelehnt (`install_by_hand`), weil eine Installation Zustimmung zu Rechten und Anmeldedaten im Kern braucht (Verwaltung → Module). Das Backup vorher umfasst alle Module (`backup --all`), aber nicht den Kern, denn 19b ändert den Kern nicht (das Kern-Backup kommt mit 19c). **Keine DB-Änderung, Migration 0038 bleibt unbenutzt**: Das Recht ist eine Code-Konstante, Aufträge liegen wie bisher im Speicher, das Protokoll steht im bestehenden Prüfprotokoll.

- **Recht** `access.TransportApply = "core.transport.apply"` in `CoreRights` und `AdminRights`. Die Rolle admin hat es implizit wie `core.modules.manage`, nicht `Explicit`.
- **Supervisor** `core/internal/supervisor/jobs.go` (+ neue `transport.go`, Tests). Neue Auftragsart `transport` in `POST /v1/jobs` mit `{"action":"transport","updates":[{"module":"<id>","version":"YYYY.M.N"}]}`: 1–32 Einträge, IDs nach `manifest.ValidID`, Kalenderversionen, keine Dubletten, keine weiteren Felder. `maxJobBody` für diese Art 8 KiB. Ablauf in **einem** Auftrag, der wie bisher die anderen ausschließt (`busy`):
  1. Vorprüfung ohne Änderung: Jedes Modul ist installiert, ohne `update.json`/`restore_pending`. Der Katalog-Eintrag hat genau die verlangte Version und ist per Digest gepinnt, sonst `catalog_differs` bzw. `not_pinned`. Die Version ist neuer als die installierte. `consentChanges` ist leer, sonst `consent_required`.
  2. `createBackups(all)` mit Standardwerten. Schlägt das fehl, wird abgebrochen und nichts geändert.
  3. Je Eintrag in der Reihenfolge der Anfrage `updateModule` unter Modul-Sperre, mit `checkSettled` als Gesundheitsprüfung. Beim ersten Fehler: Das Modul rollt `updateModule` selbst zurück, ggf. bis `restore_pending`. Alle weiteren Schritte werden `skipped`, schon erledigte bleiben auf der neuen Version.
  - `Job` erhält `Steps []JobStep{Module, From, To, State(pending|running|succeeded|failed|skipped), Code}`, ohne Meldungstexte und Pfade. Das Zeitlimit ist `backupAllTimeout + n·jobTimeout`.
- **Kern** neues Paket `core/internal/transport` (+ Verdrahtung in `core/cmd/vos-core`, den eigenen Stand liefert dieselbe Funktion wie `GET /api/v1/stand`, injiziert):
  - `POST /api/v1/transport/plan`, Body ist eine Stand-Datei (≤ `stand.MaxSize`, `stand.Decode`), Recht `core.transport.apply`, ändert nichts. Die Antwort ist `stand.Plan(ziel, eigener Stand)` als JSON: `steps`, `blockers`, `notes`, `applicable`, `refusal` (`blocked|core_update_required|install_by_hand|nothing_to_transport|""`) und `plan_id` = SHA-256 über die kanonischen Schritte (Art, Modul, von, nach).
  - `POST /api/v1/transport/apply` mit `{"stand":{…},"plan_id":"…"}`, Recht `core.transport.apply`. Ein Browser braucht eine frische Sitzung (`reauth_required` wie `freshForWeb`). Der Kern rechnet den Plan neu: weicht `plan_id` ab → 409 `plan_changed`, `refusal` ≠ "" → 409 mit diesem Code. Sonst startet er den Supervisor-Auftrag (202 `{job}`). Ein Aufruf aus dem Web-Terminal startet nichts. Er öffnet eine Bestätigung im Browser (`terminal.Action` um Art `transport` mit der Schrittliste erweitert, max. 32). Beim Bestätigen wird der Plan erneut gerechnet und `plan_id` verglichen.
  - Stand des Auftrags über das bestehende `GET /api/v1/modules/jobs` (`modules.Client`/`wireJob` kennen `transport` und `steps`).
  - Ein Beobachter im Kern fragt den Auftrag ab, bis er endet (alle 5 s, höchstens bis zum Zeitlimit). Bei Erfolg rechnet er den Plan mit dem neuen eigenen Stand neu (`verify`: leer = bestanden).
- **Prüfprotokoll:** `transport.apply` beim Start (Akteur, `plan_id`, Schritte `id from→to`, Ziel-Kernversion, Weg `web|terminal`). `transport.finished` mit Zustand, Code und Schrittzuständen sowie `verified true|false`. Endet der Kern vorher, fehlt `transport.finished` (dokumentiert, das Supervisor-Log hat es).
- **CLI** `core/cmd/vos/stand.go`: `vos stand apply <ziel.json> [--url]` liest die Datei wie `plan` und zeigt den Plan des Kerns. Bei `refusal` endet er mit Exit 3 und nennt den Grund samt nächstem Schritt. Sonst sendet er `apply` mit `plan_id`, wartet auf die Bestätigung im Browser wie `runAction`, verfolgt den Auftrag und gibt eine Zeile je Schritt aus. Exit 0 = erfolgreich bzw. nichts zu tun, 1 = Auftrag fehlgeschlagen, 2 = Aufruf/Datei, 3 = abgelehnt, 130 = Strg-C (der Auftrag läuft weiter, das sagt die Ausgabe).
- **Bestätigungsdialog** im Web-Terminal (`web/app`, bestehender Dialog): Er zeigt bei Art `transport` die Liste „Modul X: von → nach“ und den Hinweis „vorher Backup aller Module“. Texte i18n de+en.
- **Kleinkram aus 19a** (`stepLines`, Golden, `docs/stand.md`): `core_update` wird eine kurze Kopfzeile `core_update: core A -> B, by hand (docs/installation.md#update)`, dazu drei kurze nummerierte Zeilen (laden, prüfen, installieren) und der Befehl wie bisher. `verify` gibt fertige Befehlszeilen mit festen Platzhaltern aus (`vos stand show --out NEW.json`, `vos stand plan TARGET.json NEW.json`, `vos-supervisor list`), nie Pfade aus dem Aufruf.
- **Doku:** `docs/stand.md` „Transport anwenden“ (Ablauf, Ablehnungen, Rückweg, Exit-Codes), `docs/cli.md`, `docs/supervisor.md` (Auftrag `transport`), `docs/architektur.md` Abschnitt 8 Ist-Stand. Das Recht kommt in die Liste der Rechte in der Doku.

## Nicht im Umfang
Oberfläche Verwaltung → System mit Assistent und Hilfe `docs/hilfe/{de,en}` (→ 19b-ii). Außerdem nicht: Kern-Update und Kern-Backup (19c), Installieren/Entfernen von Modulen per Transport, Rollen/Konfiguration (19d), Vier-Augen-Freigabe, Rollback bereits erfolgreicher Schritte, Abbrechen eines laufenden Auftrags, dauerhafte Auftragshistorie.

## Akzeptanzkriterien
1. Supervisor-Test (Fake-Docker): Bei zwei Updates, Vorprüfung ok, laufen Backup all → A → B. Beide Schritte sind `succeeded`, der Auftrag ist `succeeded`.
2. Scheitert die Gesundheitsprüfung von A: A ist auf der alten Version (oder `restore_pending` bei DB-Modul, Code im Schritt), B ist `skipped` und unverändert, der Auftrag ist `failed`.
3. Für jede Vorprüfung gibt es einen eigenen Testfall: nicht installiert, `update.json`, Katalogversion ≠ verlangt, nicht gepinnt, nicht neuer, Zustimmung nötig. Der Auftrag scheitert, ohne dass ein Backup oder Docker-Aufruf zur Änderung stattfindet.
4. Schlägt das Backup fehl, wird kein Modul geändert.
5. `POST /v1/jobs` lehnt ungültige `transport`-Anfragen mit 400 ab: leere Liste, 33 Einträge, Dublette, ungültige ID/Version, unbekanntes Feld. Läuft ein anderer Auftrag → 409 `busy`.
6. Kern-Handler: ohne Recht 403. Browser ohne frische Sitzung → `reauth_required`. Falsche `plan_id` → `plan_changed`. Ein Plan mit `core_update`, `module_install` oder Hindernis bzw. ein leerer Plan → 409 mit dem jeweiligen Code, kein Supervisor-Aufruf (tabellengetrieben).
7. Aus dem Web-Terminal startet `apply` keinen Auftrag, sondern eine Bestätigung. Ändert sich der eigene Stand vor der Bestätigung, liefert das Bestätigen `plan_changed`.
8. Das Prüfprotokoll enthält `transport.apply` und `transport.finished` mit `verified`. Ein Test prüft, dass die Details nur IDs, Kalenderversionen, Codes und `plan_id` enthalten.
9. CLI-Tests mit Testserver decken Exit 0/1/2/3 ab. Die Golden-Datei von `vos stand plan` zeigt die neuen kurzen `core_update`-/`verify`-Zeilen, kein Pfad aus dem Aufruf steht in einer Befehlszeile.
10. Der Bestätigungsdialog zeigt die Schrittliste (vitest), i18n de+en vollständig (`scripts/i18ncheck`).
11. `./scripts/check` ist grün. Von Hand auf der Test-VM: ein Modul-Update per `vos stand apply` im Web-Terminal bis `verified true`.

## Sicherheit & Datenschutz
Der Weg ist nur für `core.transport.apply` offen, mit frischer Bestätigung im Browser. Die Terminal-Sitzung wird nie frisch und bestätigt immer im Browser. Die Freigabe ist über `plan_id` an genau den gezeigten Plan gebunden. Der Kern rechnet immer selbst gegen seinen eigenen Stand, der Client liefert nur das Ziel. In den Supervisor gelangen nur geprüfte IDs und Kalenderversionen, Images nur per Katalog-Pin (Digest). Modulgrenzen bleiben: nur der Supervisor greift auf Docker zu, Module sehen nichts. Stand-Dateien und Protokolleinträge enthalten keine personenbezogenen Daten. Die Akteur-ID gehört zum normalen Prüfprotokoll und folgt dessen Löschfrist. Logs nennen Modul-ID, Version und Code, keine Konfigurationswerte. Die Backups sind wie bisher mit age verschlüsselt und haben die Standard-Aufbewahrung.

## Vorbild
Stockkarte `ops/transport` (Freigabe → Backup → Einspielen → Prüfung, Abbruch beim ersten Fehler); YunoHost `app upgrade` (Backup vor dem Upgrade, Rückweg je App); `terraform apply` mit gespeichertem Plan (Plan-ID statt Neuplanung ohne Zustimmung).

## Später
- 19b-ii: Oberfläche Verwaltung → System „Transport“. Ein Assistent führt durch Stand-Datei hochladen → Plan ansehen → frisch bestätigen → Fortschritt, mit „Später“/„Jetzt nicht“. Texte über i18n de+en, Hilfe `docs/hilfe/{de,en}/transport.md`, browsercheck.
- `module_install` im Transport mit Zustimmungsdialog für Rechte. Kern-Backup vor dem Transport (19c). Ein laufender Auftrag soll sich abbrechen lassen.
- 19c Kern-Update mit Rollback, 19d Rollen/Konfiguration über Positivliste. Mit #20b: signierter Online-Katalog unabhängig von der Paketversion.
