# Kern: Sammeljob vor dem Release

## Ziel
Vor dem Release wird aus dem Kleinkram von Kern, SDK und Deployment nur behoben, was falsche Zahlen oder Aussagen, Sicherheit/Datenschutz oder Bedienblockaden betrifft (Regel des Maintainers vom 2026-12-02). Am Code treffen noch drei Sicherheitspunkte zu. Erstens kann `scripts/catalog-sign` beim Signieren einen fremden Befehl ausführen, wenn ein Repository präpariert ist. Zweitens verrät der Idempotenz-Schlüssel der Benachrichtigungen einem Modul mit einem zweiten Konto, ob ein `subject` erreichbar ist. Drittens fehlt der Gegentest, der belegt, dass ein präpariertes PostgreSQL-Archiv beim Wiederherstellen keine Superuser-Rechte bekommt. Danach sind diese Lücken geschlossen oder durch Tests abgesichert. Falsche Zahlen und Bedienblockaden fanden sich in den Quellen nicht mehr.

## Umfang
Gesichtet: die Kern-, SDK- und Deployment-Zeilen in `factory/ideen.md` sowie die offenen Zeilen unter „Kern 1/2/3“ und „VM-Test“ in `factory/backlog.md`, geprüft am Worktree (Stand `main` 26661e79).

| Punkt | Kat. | Beleg | im Job? |
|---|---|---|---|
| Deployment (Katalog-Job): `GIT_NO_LAZY_FETCH`, `fresh_git` lässt `GIT_EXEC_PATH`/`GIT_SSH_COMMAND` stehen | b | `scripts/catalog-sign:255`: `rev-parse` läuft in `$root` mit dessen Konfiguration. `:271-278` (`fresh_git`): Der lokale `fetch` aus `$root` startet `upload-pack` dort. Bei einem Partial Clone holt Git fehlende Objekte nach (Lazy Fetch) und führt dabei `remote.origin.uploadpack` aus. Kein `GIT_NO_LAZY_FETCH`, `GIT_EXEC_PATH` bleibt gesetzt | **ja** |
| Deployment: Sandbox-Flags der docker-Aufrufe per Test festhalten | b | `catalog-sign:314` (`--network none --read-only --cap-drop ALL …`). `catalogsign_test.go:416` hat zwar ein Fake-`docker`, prüft die Flags aber nicht | **ja** (nur Test) |
| Benachrichtigungen: Idempotenz verrät aktive Konten (Backlog Kern 2) | b | `core/internal/notify/notify.go:398-448`: Der Schlüssel gilt je `(source, key)`. Ohne Empfänger wird er wieder gelöscht. Ein zweiter Aufruf mit demselben Schlüssel an das eigene Konto zeigt deshalb, ob der erste jemanden erreicht hat | **ja** |
| Backup: Gegentest `RESET ROLE`/Superuser-Abfrage (Backlog Kern 2) | b | `core/internal/supervisor/backup.go:697-706`: Die Grenze ist die Anmeldung als Modulrolle. `integration_postgres_test.go` prüft nur einen Abzug, an dem `pg_restore` scheitert, nicht diesen Angriff | **ja** (nur Test) |
| Sitzungs-Cookies `__Host-` unter http://*.localhost (VM-Test) | b | Betrifft nur Entwicklung ohne TLS (`modules/*/internal/session/session.go`, `chat/internal/login/login.go:71-80`). Mit https tragen alle Module das Präfix. Außerdem geht es um Modulcode, nicht um den Kern | nein |
| Modulverwaltung: zwei gleichzeitige Aufträge für ein Modul | Stabilität | `modules/manage.go:705` (`supersede` erst nach `StartJob`). Enges Zeitfenster, nur zwei Admins zugleich. Folge: „Einrichten“ noch einmal nötig | nein |
| K-F3 Nil-Prüfung `catalogLedger` | – | `modules/jobs.go:187`: `Personal` wird vorher in `manifest.ValidLedgerKinds` (`ledger.go:89`) geprüft | nein (kein Fehler) |
| 4-i `DeleteFeeType` mit falscher ID; Web-Transport 403 ohne `groups.read`; `address_refused` „Ziel ändern“; 3b-ii `parseConfirm` | – | `departments.go:877-888` prüft die richtige ID. `admin-transport.tsx:463` hat einen eigenen Text. In `de.json:4611` steht kein „Ziel ändern“ mehr. `parseConfirm` gibt es nicht mehr | nein (erledigt) |
| KI: NFC beim Pseudonymisieren | b | `ai/pseudo/pseudo.go:41-55`. Bekannte Namen kommen nur aus dem Tabellenkopf (`clubimport/suggest.go:74`), Zeilen gehen als Muster. Behebung bräuchte `x/text` | nein (Später) |
| DSGVO-Grenze: Purge melden, Löschungen nach Modul-Restore nachholen | b | Braucht neue Schnittstelle oder neuen CLI-Befehl, ist also Feature | nein (Später) |
| Docker-Desktop-Relay `Host`-Header; Terminal-Socket umask | b | Nur Entwicklung bzw. ausdrücklich kein Befund. Abnahme braucht den Windows-PC | nein |
| epoch_test-Härtung, Browsercheck-Reporter `test.fail`, `ReadTx` nur lesend, Katalog-fsync, `confirm_reach` 200/64, Vereinsname U+2028, Meldung bei scheiternder Prüfsumme, übrige K-S1/K-F1/K-F3/K-A/Druck/X1a/S5-i-Kern-Zeilen | Werkzeug/Kosmetik | Repo-interne Prüfwerkzeuge, Robustheit ohne Fehlerbild, Texte | nein |

Gebaut wird:
- **`scripts/catalog-sign`**: Der `rev-parse` in `$root` (Zeile 255) und `fresh_git` setzen `GIT_NO_LAZY_FETCH=1`. Es wird exportiert, damit es auch für das `upload-pack` in `$root` gilt. `fresh_git` entfernt zusätzlich `GIT_EXEC_PATH`, `GIT_SSH_COMMAND`, `GIT_SSH`, `GIT_PROXY_COMMAND` und `GIT_ASKPASS`. Git ≥ 2.45 wertet `GIT_NO_LAZY_FETCH` aus. Diese Mindestversion für das Signieren kommt in `CONTRIBUTING.md` und in `docs/installation.md#signieren`, mit dem Halbsatz „nur signieren, wenn keine Fabrik-Jobs laufen“.
- **Benachrichtigungen** (`core/internal/notify/notify.go`): Ein Schlüssel gilt künftig je `(source, key, Empfänger)`. In der Spalte `notification_keys.key` steht dann hex-SHA-256 über `key` und den Empfänger (Art und Wert von `to`, mit eindeutigem Trenner), also 64 Zeichen. Das passt in die bestehende CHECK-Grenze. Annahme: Das ist **keine Vertragsbrechung**. Antwort, Felder und die 7 Tage bleiben gleich, und alle Aufrufer nutzen je Schlüssel genau einen Empfänger (`finanzen/daily`, `approvalnotice`, `inbox/fetch`, `spenden/daily`, Kern-Aufrufer). `sdk/notifications.md:52`, `docs/benachrichtigungen.md:48-50` und `docs/datenschutz/benachrichtigungen.md:13` werden präzisiert. Alte Rohschlüssel verfallen nach höchstens 7 Tagen; ein Wiederholungsaufruf über das Update hinweg kann einmal doppelt zustellen. **Keine Migration** (die nächste Nummer wäre 0054).
- **Backup-Gegentest** (`integration_postgres_test.go`, Docker nötig, mit `-short` übersprungen): Ein Modul-Archiv, dessen Abzug beim Wiederherstellen `RESET ROLE` und danach `CREATE ROLE` ausführt. Der Weg ist frei, etwa eine gleich lange Ersetzung im TOC eines Custom-Format-Abzugs. Die Kern-Version stellt der Release ein, Modulversionen ändern sich nicht.

## Nicht im Umfang
Alle Zeilen mit „nein“. Außerdem nicht: die allgemeine Prüfung „Treffer = Fehltreffer“ für alle Modul-Endpunkte, der Test „Wiederholung bei fehlender Postfach-PDF“, Änderungen an Modulen, neue Rechte, neue Abhängigkeiten, Änderungen an `scripts/release`.

## Akzeptanzkriterien
1. Go-Test in `catalogsign_test.go`: Ein `git`-Wrapper im `PATH` protokolliert die Umgebung jedes Aufrufs. Bei jedem Aufruf ist `GIT_NO_LAZY_FETCH=1` gesetzt, auch beim ersten `rev-parse` in `$root`. Unter `fresh_git` fehlen `GIT_EXEC_PATH` und `GIT_SSH_COMMAND`, obwohl der Test sie setzt.
2. Go-Test (Git ≥ 2.45, sonst übersprungen): `$root` ist ein Partial Clone (`extensions.partialclone`, Promisor-Remote). `remote.origin.uploadpack` zeigt auf ein Skript, das eine Markerdatei schreibt. Der Lauf schreibt sie nicht und endet mit der bekannten Meldung oder ohne Signatur.
3. Go-Test: Das Fake-`docker` protokolliert die Argumente. Der Probe-Aufruf enthält `--network none`, `--read-only`, `--cap-drop ALL` und `--security-opt no-new-privileges`.
4. `CONTRIBUTING.md` und `docs/installation.md` nennen Git ≥ 2.45 fürs Signieren und den Satz zu laufenden Fabrik-Jobs. Die bestehenden `TestCatalogSign`-Fälle bleiben grün.
5. Go-Test (`notify`): Modul A sendet mit Schlüssel K an ein unerreichbares `subject` und danach mit K an ein erreichbares Konto. Das Konto bekommt die Benachrichtigung. Dasselbe gilt, wenn der erste Aufruf jemanden erreicht hat. Das Ergebnis des zweiten Aufrufs hängt also nicht vom ersten ab.
6. Go-Test: Derselbe Aufruf (gleicher Empfänger, gleicher K) innerhalb von 7 Tagen legt nichts an. Ein Aufruf ohne Empfänger wird nicht gemerkt, eine spätere Wiederholung stellt zu. `Purge` löscht nach `KeyTTL`. Die bestehenden Idempotenz-Tests sind angepasst und grün.
7. Go-Test: In `notification_keys` steht weder der Rohschlüssel noch ein `subject`, eine Konto- oder Rollen-ID im Klartext (Spalte = 64 Hex-Zeichen). Das Log bleibt unverändert (nur Quelle, Art, Anzahl).
8. `sdk/notifications.md`, `docs/benachrichtigungen.md` und `docs/datenschutz/benachrichtigungen.md` beschreiben die Idempotenz je Empfänger und den Hash mit 7 Tagen Frist. `go test ./sdk/...` (Vertrags- und Konformitätstests) ist grün.
9. Integrationstest: Das präparierte Archiv endet bei `backup restore --yes` mit Exit-Code 1. Die Rolle aus `CREATE ROLE` gibt es danach nicht, die Daten des Moduls sind unverändert, `<name>_restore` ist gelöscht, `backup-tmp/` ist leer, und das Modul läuft.
10. `docs/supervisor.md` (Absatz zu den Integrationstests) nennt den Gegentest. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
Keine neuen Rechte, Routen oder Datenarten. Der Hash in `notification_keys` ist ein Pseudonym aus Schlüssel und Empfänger mit derselben Frist von 7 Tagen und tauchte bisher nicht in der Auskunft auf; das bleibt so (ohne Konto-ID nicht zuordenbar). Wo die Doku „kein Bezug zu Empfängern“ sagt, wird sie ehrlich angepasst. `catalog-sign` läuft weiter nur mit dem Schlüssel des Maintainers. Die Änderung schränkt die Umgebung nur weiter ein. Modulgrenze unverändert.

## Später
- Allgemeine Prüfung „Treffer = Fehltreffer“ für alle Modul-Endpunkte (aus derselben Backlog-Zeile).
- KI-Pseudonymisierung mit Unicode-Normalisierung (NFC) ohne neue Abhängigkeit.
- Purge an den Kern melden und Löschungen nach einem Modul-Restore nachholen (DSGVO-Grenze).
- Sitzungs-Cookies unter http://*.localhost zentral im SDK. Race zweier Aufträge für ein Modul.
