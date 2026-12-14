# Transport 19a: Plan aus zwei Ständen (`vos stand plan`)

## Ziel
Ein Verein mit Test- und Produktions-Installation sieht heute mit `vos stand diff` nur, *worin* sich beide unterscheiden, nicht, *was in welcher Reihenfolge zu tun ist* und ob das überhaupt geht (z. B. Rückstufung, gleicher Versionsstand mit anderem Image). `vos stand plan` macht aus dem Test-Stand (Ziel) und dem Produktions-Stand (Ist) offline einen geordneten Transportplan mit Vorher-Backup, Schritten, Hindernissen und Prüfung danach. Das ist der Trockenlauf und die Grundlage für das spätere Anwenden mit Freigabe (19b).

## Umfang
Begriff (Annahme, steht so in `docs/stand.md`): **Transport** heißt, die Produktion auf die Programm-Versionen der Test-Installation zu bringen: Kern-Paket und Module. Modul-Versionen kommen nur aus dem Katalog des installierten Pakets (Digest-Pin, #20a); gleiche Paketversion heißt gleicher Katalog. Konfiguration und Rollen werden in 19a **nicht** transportiert, nur als Hinweis aufgeführt (Instanz-Werte wie `public_url` müssen sich unterscheiden).

- `core/internal/stand/plan.go` (+ `plan_test.go`, tabellengetrieben): `func Plan(target, current Stand) Result` – reine Funktion, nur Standardbibliothek, keine weiteren Kern-Imports. `Result` enthält geordnete `Steps` (Art, Modul-ID, von/nach), `Blockers` (Grund-Code + ID) und `Notes` (Konfiguration/Rollen/überzählige Module). Eigener Versionsvergleich `YYYY.M.N` im Paket (der des Supervisors ist nicht importierbar).
- Reihenfolge der Schritte:
  1. `backup`: Vorher-Backup von Kern und allen Modulen – immer, sobald es mindestens einen weiteren Schritt gibt.
  2. `core_update`: Ziel-Kernversion > Ist → Paket `vereinos` auf die Zielversion bringen (bringt den Katalog mit). Muss vor den Modulen stehen.
  3. `module_update` je Modul in beiden Ständen mit höherer Zielversion, nach ID sortiert.
  4. `module_install` je Modul nur im Ziel, nach ID sortiert.
  5. `verify`: Stand der Produktion neu holen; `vos stand plan` muss „nothing to transport“ melden, `vos-supervisor list` alle Module `running`.
- Hindernisse (kein Plan, nur Gründe): Kern- oder Modulversion im Ziel älter (`downgrade`); gleiche Version, beide Digests nicht leer und verschieden (`digest_differs`); gleiche Kernversion, anderes `schema` (`schema_differs`); Version keine Kalenderversion, z. B. `dev+abc` (`not_a_release`); `modules: null` auf einer Seite (`modules_unknown`).
- Hinweise ohne Schritt: Module nur in der Produktion („wird nie automatisch entfernt“), Unterschiede in `config.*` und `roles.*` (Pfad wie bei `diff`, ohne Werte) mit „wird noch nicht transportiert“.
- CLI `core/cmd/vos/stand.go`: `vos stand plan <ziel.json> <ist.json>`, offline wie `diff` (ohne Anmeldung, ohne `--url`, gleiche Dateiprüfung über `stand.Decode`). Ausgabe englisch, Kopfzeile `<ziel> -> <ist>`, nummerierte Schritte je mit dem passenden Befehl aus `docs/backup.md`/`docs/supervisor.md` (`sudo -u vereinos vos-core backup create`, `sudo -u vereinos-supervisor vos-supervisor backup create --all`, `sudo apt install vereinos=<version>`, `sudo -u vereinos-supervisor vos-supervisor update <id>` bzw. `install --catalog-id <id>`), dann `blocked:`-Zeilen, dann `note:`-Zeilen. Exit-Codes: `0` nichts zu tun, `1` Plan mit Schritten, `2` falscher Aufruf/ungültige Datei, `3` Hindernisse (dann keine Schritte ausgeben).
- Doku: `docs/stand.md` Abschnitt „Transport planen“ (Begriff, Reihenfolge, Hindernisse, Rückweg je Schritt: Modul-Update rollt selbst zurück bzw. `restore_pending`, Kern über Kern-Backup), `docs/cli.md` Zeile + Exit-Code 3, `docs/architektur.md` Abschnitt 8 Ist-Stand ergänzen.

## Nicht im Umfang
Ausführen des Plans, Freigabe-Ablauf, Oberfläche, Supervisor-Aufträge, `apt` aus dem Kern, Transport von Konfiguration oder Rollen, Entfernen von Modulen, benannte Instanzen, Signaturprüfung von Stand-Dateien, Migration (keine nötig).

## Akzeptanzkriterien
1. Gleiche Stände → Ausgabe „nothing to transport“, Exit 0; nur Config-/Rollen-Unterschiede → Exit 0 mit `note:`-Zeilen.
2. Ziel mit neuerer Kernversion, einem neueren und einem neuen Modul → Schritte genau in der Reihenfolge backup, core_update, module_update, module_install, verify; Exit 1 (Test über `Plan` und über die CLI mit `testdata`).
3. Jedes der fünf Hindernisse hat einen eigenen Testfall; Ausgabe nennt Grund und ID, keine Schritte, Exit 3.
4. Modul nur in der Produktion → `note:`, kein Schritt, nie ein `remove`-Befehl in der Ausgabe.
5. Nur Modul-Updates ohne Kernänderung → kein `core_update`, aber `backup` und `verify`.
6. In jedem ausgegebenen Befehl stehen nur IDs, die `namePattern` erfüllen, und Versionen, die als `YYYY.M.N` geparst wurden; ein Test mit Steuerzeichen/Shell-Zeichen in Version oder Rollenname zeigt, dass sie nie roh in einer Befehlszeile landen (Version → `not_a_release`).
7. Ungültige Datei, falsche Argumentzahl → Exit 2 wie bei `diff`; `Plan` ist deterministisch (zweimal gleiche Ausgabe).
8. `./scripts/check` grün.

## Sicherheit & Datenschutz
Rein offline, liest nur zwei vom Nutzer gewählte Dateien (≤ 1 MiB, `stand.Decode`), ändert nichts, braucht keine Rechte. Stand-Dateien enthalten keine personenbezogenen Daten. Die Ausgabe ist zum Kopieren gedacht, darum gehen Werte aus fremden Dateien nur validiert (IDs, Kalenderversionen) in Befehle; alles andere läuft durch `escapeControls` und erscheint nicht in Befehlszeilen; Config-Werte gar nicht. Keine Logs.

## Vorbild
Stockkarte `ops/transport` (Reihenfolge Backup → Einspielen → Prüfung); YunoHost `app upgrade` (Backup vor jedem Schritt); `terraform plan` als Trockenlauf mit eigenem Exit-Code.

## Später
- 19b: Freigabe und Anwenden – `vos-supervisor transport apply <plan>` bzw. Supervisor-Auftrag `update` über `/v1/jobs`, Schritte nacheinander, Abbruch beim ersten Fehler, Gesundheitsprüfung, Prüfprotokoll; Oberfläche *Verwaltung → System* mit Assistent („Später“/„Jetzt nicht“).
- 19c: Kern-Update mit Rollback (Paket-Rückstufung + Kern-Backup), ggf. über einen root-Helfer.
- 19d: Transport ausgewählter Konfigurationsschlüssel (Positivliste „transportierbar“) und Rollen-Definitionen.
- Benannte Instanzen (`vos stand plan test prod`), Plan als JSON.
- Mit #20b: Module aus einem signierten Online-Katalog unabhängig von der Paketversion.

## Offene Fragen
Keine blockiert 19a; Empfehlungen gelten als Annahme, bis der Maintainer entscheidet.
1. **(blockiert 19b)** Gibt es bei der Zielgruppe wirklich zwei Installationen? Empfehlung: ja, optional; Transport bleibt Zusatz, Einzel-Installationen nutzen dieselben Bausteine als „Update mit Plan“.
2. **(blockiert 19b)** Wer gibt frei? Empfehlung: neues Recht `core.transport.apply` mit frischer Bestätigung wie `core.modules.manage`; kein Vier-Augen-Zwang.
3. **(blockiert 19d)** Was wird transportiert? Empfehlung: zuerst nur Versionen (19a–c), dann Rollen-Definitionen, Konfiguration nur über eine Positivliste ohne Instanz-Werte.
4. **(blockiert 19c, hängt an #20b)** Darf der Kern-Transport das Paket selbst aktualisieren (root nötig) oder bleibt `apt` ein manueller Schritt? Empfehlung: manuell bis #20b entschieden ist.
