## Runde 1
Status: FERTIG
Commits: 82a728b Transport: carry two config keys as manual config_set step · 68366cc Keep the visible text in the label of the copy button
Geändert:
- `core/internal/stand/config.go` (neu): Positivliste `TransportableConfig()` (Kopie, nicht veränderbar von außen), Grenzen als Konstanten `Min/MaxRetentionYears`, `Min/MaxInboxQuotaMB`, `ConfigValue(key, v)` (ganze Zahl ohne Vorzeichen/führende Null, max. 9 Ziffern, im Bereich).
- `core/internal/stand/plan.go`: Schritt `config_set` (nach core_update, nach Schlüssel sortiert, löst `backup` aus), `Step.Key`, `Blocker.Key`, Hindernis `invalid_config_value` (je Seite, auch bei fehlendem Wert), Hinweis `retention_shorter`; andere Schlüssel bleiben `config`.
- `core/internal/config/stand_test.go` (neu): Grenzen in `stand` = `maxRetentionYears`/`maxInboxQuotaMB`, Unter-/Obergrenzen per `config.Set` geprüft, Schlüssel sind kindInt.
- `core/internal/transport`: `RefusalConfig = "config_by_hand"` nach `core_update_required`, vor `install_by_hand`; `planID` hasht `Key`; JSON-Schritte und -Hindernisse mit `key`.
- `core/cmd/vos/stand.go`, `stand_apply.go`: Zeile `config_set: k a -> b, by hand…`, Befehle `sudo vos-core config set k b` / `sudo systemctl restart vos-core`, `warning:`-Zeile bei kürzerer Frist (unter dem Schritt; ohne Schritt als eigene Zeile), neuer Text für `config`, Blocker-Text; `apply` druckt die Befehle, Ablehnung `config_by_hand` mit „then run vos stand apply again“, Exit 3; `validStep`/`check` lassen nur Positivlisten-Schlüssel und geprüfte Zahlen in eine Befehlszeile.
- `core/cmd/vos-core/configcmd.go`: Neustart-Hinweis `sudo systemctl restart vos-core`; `stand_wiring_test.go`: Ablauf-Test (Plan → `vos-core config set` → neu geladener Stand → Plan leer, AK 4).
- Tests/Goldens: `stand-test.json` hat jetzt Frist 2 (Golden zeigt config_set mit Warnung), neue Fälle in `plan_test.go`, `stand_test.go` (u. a. `"2; rm -rf /"` → Hindernis, keine Befehlszeile), `stand_apply_test.go`, `transport_test.go`, `roles_test.go` (planID).
- Web: `lib/transport.ts` (`key`, `CONFIG_KEYS`, Prüfung von Schlüssel/Werten eines config_set in `toPlan`, `configStepsOf`, `configCommands`, neue Codes), neue Komponente `components/transport-config.tsx` (Abschnitt „Konfiguration (von Hand)“, Codeblock, „Befehle kopieren“ mit Live-Region, Warnung in `bg-error-container`), `admin-transport.tsx` (Abschnitt, Hilfe-Link bei `config_by_hand`, retention_shorter nicht doppelt unter Hinweisen), Texte de/en, vitest.
- `lib/domain.ts`: `RESTART_COMMAND` auf `vos-core` korrigiert und in transport.ts wiederverwendet (sonst zwei verschiedene Neustart-Befehle in der Oberfläche).
- e2e `flows/core/transport.spec.ts`: zusätzlicher Schritt mit config_by_hand-Plan (Abschnitt, Warnung, kein Weiter/Start, Hilfe-Link), `vos.check('Konfiguration von Hand')`.
- Doku: `docs/stand.md` (Schritte-, Hinweis-, Hindernis-, Ablehnungstabelle, Beispiel apply, präzisierter Satz zu Werten, Datenschutz, Später), `docs/hilfe/{de,en}/transport.md` (Abschnitt `#konfiguration`), `docs/mitglieder.md` (Punkt Transport unter Löschfrist), `docs/konfiguration.md`, `docs/cli.md`, `docs/hilfe/{de,en}/{konfiguration,module}.md` (Dienstname vos-core).
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“). ./scripts/browsercheck --core --flow core/transport – erster Lauf Exit 1 (axe label-content-name-mismatch am Kopierknopf), nach Fix 68366cc Exit 0, 4/4 grün (Hinweis „Ziele < 48 px (mobil) 3“, kein Befund).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Fehlt ein Positivlisten-Schlüssel auf einer Seite, gilt das wie in der Spec als ungültiger Wert (`invalid_config_value`), nicht als Hinweis.
- Ein blockierter Plan behält `retention_shorter` als Hinweis (Warnung ohne Schritt); CLI und Oberfläche zeigen ihn dann als eigene Zeile bzw. unter Hinweisen.
- `planID`-Format geändert (`\x00 + Key` angehängt): IDs ändern sich einmalig, sie sind flüchtig.
- Außerhalb des Umfangs noch `systemctl restart vereinos` in `docs/ingress.md`, `docs/installation.md` (auch `journalctl -u vereinos`-ähnliche Stellen), `docs/tls.md`, `docs/abnahme-debian-vm.md` – bewusst nicht angefasst (installation.md nahe am parallelen Paket-Job); als Folge sinnvoll.
- Bereiche der parallelen Jobs (Supervisor-Katalog, allowed_signers, packaging/debian) nicht berührt; keine Migration.

## Runde 2
Status: FERTIG
Commits: 6b535ad Put the core backup first when a transport shortens retention
Geändert:
- `core/cmd/vos/stand.go`: `configCommands(s, shorter)` setzt bei kürzerer `member_retention_years` `sudo -u vereinos vos-core backup create` als ersten Befehl (gilt für `vos stand plan` und `apply`); `warnRetention` → `retentionWarning(to)` mit zwei Zeilen (Folge; „back up the core first with <Befehl>“), bei `0` „erases all members who have left“; `configLine` trägt jetzt immer „; the core reads the file only at start“.
- `core/cmd/vos/stand_apply.go`: nutzt `configCommands(…, shorter)`/`retentionWarning`, damit die apply-Ausgabe dieselben Befehle und den Zusatz zeigt.
- `core/cmd/vos/stand_test.go`, `stand_apply_test.go`, `testdata/stand-plan.golden`: Backup vor `config set` in Plan- und apply-Ausgabe, neuer Fall Frist 0 (Plan und apply), apply mit längerer Frist ohne Backup-Befehl und ohne Warnung, blockierter Plan mit Backup-Hinweis.
- `web/app/src/lib/transport.ts`: `CORE_BACKUP_COMMAND`, `shortensRetention`, `configCommands(s, shorter)` mit Backup zuerst; doppelte Leerzeile entfernt.
- `web/app/src/components/transport-config.tsx`: Codeblock und kopierter Text mit Backup zuerst; Warnung nennt den Befehl, eigener Text `shorterZero` bei 0 Jahren.
- `web/app/src/pages/admin-transport.tsx`: Hinweis `retention_shorter` (blockierter Plan) bekommt den Befehl per `{{command}}`.
- `web/app/src/locales/{de,en}.json`: `transport.config.shorter` / `shorterZero` / `transport.note.retention_shorter` nennen das Kern-Backup und „erst wenn er ohne Fehler endet“.
- Tests: `lib/transport.test.ts` (Backup nur bei kürzerer Frist und nur beim Fristschlüssel), `pages/admin-transport.test.tsx` (Codeblock, kopierter Text, Warnung mit Befehl, neuer Fall 0 Jahre, Hinweis im blockierten Plan), e2e `flows/core/transport.spec.ts` (Codeblock mit Backup zuerst, Warnung mit Befehl).
- Doku: `docs/stand.md` (Beispiele plan/apply, Schritt-Tabelle `config_set`, Rückweg-Spalte „Kern-Backup des ersten Befehls dieses Schritts“, Hinweis-Tabelle, Oberflächen-Absatz, Datenschutz ohne falsches Versprechen), `docs/hilfe/{de,en}/transport.md#konfiguration` (Backup-Befehl als erster Befehl, warum das Transport-Backup nicht hilft, Frist 0), `docs/mitglieder.md` (Transport-Punkt).
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“). ./scripts/browsercheck --core --flow core/transport – Exit 0, 4/4 grün (Hinweis „Ziele < 48 px (mobil) 3“: Sprunglink und die zwei Hilfe-Links, nicht der Kopierknopf).
Review-Punkte:
- security [mittel] Kern-Backup fehlt: behoben. Gewählt `sudo -u vereinos vos-core backup create` statt `sudo systemctl start vos-core-backup`: beide existieren (Unit `packaging/systemd/vos-core-backup.service`, `User=vereinos`, `ExecStart=/usr/bin/vos-core backup create`), aber die Unit hat eine `ExecCondition` auf die Empfängerdatei und wird ohne Schlüssel nur übersprungen – `systemctl start` endet dann ohne Fehler, und die Administration würde ohne Backup weitermachen. Der direkte Befehl bricht ohne Schlüssel mit Fehler ab, entspricht `docs/backup.md` („von Hand“) und dem schon vorhandenen Offline-Plan (`cmdCoreBackup`). Er steht als erster Befehl in CLI (plan + apply), Codeblock, kopiertem Text und in der Warnung; Doku verspricht keinen Rückweg mehr über das Plan-`backup`.
- security [niedrig] Frist 0: behoben (CLI „erases all members who have left“, Oberfläche `shorterZero` de/en).
- ux [niedrig] apply-Zeile ohne Zusatz: behoben, `configLine` enthält „; the core reads the file only at start“ für plan und apply.
- ux/ui [niedrig] Touch-Ziel: geprüft, kein Änderungsbedarf. Der Kopierknopf ist der gemeinsame `Button` (`min-h-12`, 48 px) und steht nicht unter den Hinweisen des Browserchecks; die drei Ziele sind der Sprunglink „Zum Inhalt springen“ und die Fließtext-Hilfelinks (gemeinsame Komponente `HelpLink`, bestehendes Muster auf vielen Seiten) – das gehört nicht in diesen Job.
- code [niedrig] doppelte Leerzeile in `lib/transport.ts`: behoben.
Hinweise für Reviewer:
- Im Offline-Plan steht das Kern-Backup jetzt zweimal (Schritt 1 `backup` und erster Befehl des `config_set`); bewusst, damit jeder `config_set`-Schritt für sich vollständig ist und kopiert werden kann.
- Die Warnung der CLI ist zwei Zeilen, weil der Golden-Test Zeilen über 100 Zeichen ablehnt.
- Der Satz in `docs/stand.md`, dass `systemctl start vos-core-backup` ohne Schlüssel „still“ überspringt, folgt aus `ExecCondition` (Exit 1 → Unit übersprungen, nicht fehlgeschlagen).

## Runde 3
Status: FERTIG
Commits: 8dd0369 Chain config_set commands with && so they stop at the first error
Geändert:
- `core/cmd/vos/stand.go`: `configCommands` hängt an jede Zeile außer der letzten ` &&` an, also Kern-Backup (bei kürzerer Frist) `&&` `config set` `&&` Neustart; gilt für `vos stand plan` und `apply` (beide nutzen die Funktion); Kommentar nennt das Warum (Abbruch beim ersten Fehler, `sudo` liest keine eingefügte Zeile als Passwort).
- `web/app/src/lib/transport.ts`: `configCommands` verbindet mit `' &&\n'`; Codeblock und kopierter Text in `transport-config.tsx` nehmen dieselbe Funktion (dort keine Änderung nötig).
- `web/app/src/locales/{de,en}.json`: Einrückung von `shorterZero` korrigiert; `shorter`/`shorterZero` sagen jetzt „endet er mit Fehler, laufen die übrigen nicht“ / „if it fails, the others do not run“ statt der Aufforderung, die übrigen erst danach auszuführen (die Kette erledigt das).
- Tests: `stand_test.go`, `stand_apply_test.go`, `testdata/stand-plan.golden`, `lib/transport.test.ts`, `pages/admin-transport.test.tsx`, e2e `flows/core/transport.spec.ts` erwarten die Kette (auch ohne Backup: `config set … &&` / Neustart, z. B. `inbox_quota_mb` und längere Frist).
- Doku: `docs/stand.md` (Beispiele plan/apply mit `&&`, Tabelle `config_set` erklärt die Kette, Datenschutz-Absatz), `docs/hilfe/{de,en}/transport.md#konfiguration` (Beispiel mit `&&`, Satz zur Kette, Backup-Fehler stoppt die übrigen Befehle).
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“; Log `WT/.cache/check-r3.log`). ./scripts/browsercheck --core --flow core/transport – Exit 0, 4/4 grün (Hinweis „Ziele < 48 px (mobil) 3“ wie Runde 2; Bericht `.cache/browsercheck/20261112T110756Z`).
Review-Punkte:
- security-2 [mittel] Befehle nicht verkettet: behoben. Alle `config_set`-Befehle (immer, nicht nur bei kürzerer Frist) stehen als eine Kette mit `&&` am Zeilenende in Codeblock, kopiertem Text, `vos stand plan` und `vos stand apply`. Eine Zeile, die auf `&&` endet, setzt die Shell ohne `\` in der nächsten fort; eingefügt liest bash daher den ganzen Block als einen Befehl, bevor etwas läuft. Schlägt `vos-core backup create` fehl (etwa ohne `backup-recipients.txt`), laufen `config set` und Neustart nicht.
- kosmetisch: Einrückung `shorterZero` in de.json/en.json behoben.
Hinweise für Reviewer:
- Der Text der Warnung in der Oberfläche wurde mit angepasst, weil „erst wenn er ohne Fehler endet, die übrigen ausführen“ neben einer Kette, die genau das selbst tut, irreführend wäre; die CLI-Warnung („back up the core first with …“) bleibt.
- e2e prüft weiter `getByText('sudo vos-core config set member_retention_years 2')` als Teiltext; der genaue Codeblock mit `&&` wird im kopierten Text geprüft.
