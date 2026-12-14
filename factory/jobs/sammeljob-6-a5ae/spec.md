# Sammeljob 6: Neu laden nach Kern-Update, Ausweg beim Schnappschuss, systemctl-Test, Doku teilen
## Ziel
Drei kleine Folgepunkte aus kern-update-oberflaeche-5626, rueckweg-schnappschuss-0668 und paket-procps-950a. Nach einem Kern-Update läuft im Tab kein altes JS-Bündel mehr weiter. Ein Modul, das bei einem dauerhaften Fehler mit einer Schnappschuss-Markierung hängen bleibt, hat einen klaren, getesteten Ausweg. Der Test der Maintainer-Skripte erkennt auch versteckte systemctl-Aufrufe. Zu lange Hilfe- und Doku-Seiten werden geteilt, damit die nächste Ergänzung Platz hat. Keine Kern-Migration, kein neuer Socket-Endpunkt, keine neue Abhängigkeit.

## Umfang
**A – Kern-Update in der Oberfläche** (`web/app/src/pages/admin-transport.tsx`, `web/app/src/lib/transport.ts`, `web/e2e/flows/core/kern-update.spec.ts`)
- `afterCore`: Lautet das Ergebnis `updated` und gelingt die Bestätigung (oder kommt 404), wird die Stand-Datei gespeichert (`storeTransport`, wie bisher). Dazu kommt ein einmaliges Merkzeichen in `sessionStorage` (eigener Schlüssel, z. B. `vos-transport-replan`, Wert `1`, ohne Inhalt). Danach folgt `window.location.reload()`. Bei `refused`, `rolled_back` und `rollback_failed` bleibt das bisherige Verhalten ohne Neuladen, denn dabei hat sich das Bündel nicht geändert.
- Beim Laden der Seite wird das Merkzeichen sofort gelöscht, auch wenn danach etwas scheitert. Läuft weder ein Kern-Update noch ein Transport und gibt es eine gespeicherte Datei, rechnet die Seite den Plan wie bei „Weiter mit …“ und zeigt Schritt 2. Scheitert der Plan, erscheint Schritt 1 mit dem Kasten „Weiter mit …“ und der Fehlermeldung.
- Annahme: Mehr braucht es nicht. Der Kern liefert `index.html` mit `no-cache`, und das neue Bündel hat neue Hash-Namen. Ein Versionsvergleich im Client entfällt.
- e2e: Die Abläufe laufen mit simulierter Uhr (`page.clock.install()` vor `goto`, dann `page.clock.fastForward`). Der Ablauf (a) zeigt, dass der Kern zu lange nicht antwortet: Nach 10 Minuten simulierter Zeit erscheint `transport.core.lost` mit „Erneut prüfen“. In den folgenden 30 s gibt es keine weitere Abfrage, ein Klick fragt sofort. Danach kommt `vos.check`. Der Ablauf (b) zeigt `refused`: die ruhige Karte „… nichts geändert“, keine Fehlerfarbe und „Verstanden“. Der Ablauf (c) zeigt `updated`: „Weiter zum Transport der Module“ lädt die Seite neu (`page.waitForEvent('load')`), danach steht der Plan derselben Datei da.
- Hilfe teilen: Die neue Seite `docs/hilfe/{de,en}/kern-update.md` heißt „Kern aktualisieren“ bzw. „Updating the core“ und hat die Abschnitte `#ablauf` und `#rueckweg`, mit dem Inhalt der bisherigen Abschnitte `kern-update` und `kern-rueckweg` aus `transport.md`. Dazu kommt ein Satz zum Neuladen. In `transport.md` bleibt ein kurzer Abschnitt `## Kern-Update {#kern-update}` (≤ 4 Zeilen) mit Link, `#kern-rueckweg` entfällt dort. `HELP_PAGES`, `required` und die Titelliste in `docs/hilfe/hilfe_test.go` werden ergänzt. `helpHref('transport','kern-update'|'kern-rueckweg')` in `transport-core-update.tsx` und `admin-transport.tsx` zeigt auf die neue Seite. Interne Links (`/hilfe/transport#kern-rueckweg`) und Tests werden angepasst.

**B – Ausweg beim Schnappschuss** (`core/internal/supervisor/update.go`, `snapshot.go`, `docs/`)
- Der neue Schalter `vos-supervisor update <id> --rollback --abandon-snapshot --yes` gilt nur mit `--rollback`. Fehlt `--yes`, endet der Befehl mit Exit 2 und einem Text zur Wirkung. Er gilt nur bei einer Markierung mit `snapshot == "volume"` und ohne `phase`. Gibt es keine Markierung, keinen Schnappschuss, ist die Phase `restore_pending` oder der Snapshot `database`, gibt es Exit 2 mit Grund. Bei postgres lautet der Grund: „fix the database first; backup restore needs it too“.
- Wirkung: Der Lauf geht genau wie `--rollback` vor (Stopp, `previous/`, `compose down`). Statt `restoreSnapshot` folgt er dem bestehenden Rückfall-Zweig, als wäre der Schnappschuss unbrauchbar. Er löscht den Schnappschuss nach bestem Bemühen, setzt die Phase `restore_pending` und gibt den Restore-Hinweis mit dem Backup von vor dem Update aus. Das Log bekommt eine Warnung mit Modul-ID und `abandoned`. Die Logik steckt in einem Parameter von `rollbackUpdate`, es gibt keinen zweiten Code-Pfad.
- Die Meldung beim vorübergehenden Fehler nennt zusätzlich: „if it keeps failing: … --rollback --abandon-snapshot --yes (needs the backup identity)“.
- 63-Byte-Prüfung: Am Code ändert sich nichts. Ein Kommentar an `checkSnapshotNames` erklärt, warum sie bleibt: Sie ist ein Sicherheitsnetz für den Fall, dass `dbName` später gelockert wird. Heute ist sie nur über `TestCheckSnapshotNames` erreichbar. Damit gilt der Punkt als erledigt.
- `docs/supervisor.md` (1105 Zeilen) wird geteilt. „Schnittstelle für den Kern“ samt Unterabschnitten (bis vor „Härtung“) kommt nach `docs/supervisor-schnittstelle.md`. „Terminal“ samt Unterabschnitten kommt nach `docs/terminal.md`. In `supervisor.md` bleiben die Überschriften `## Schnittstelle für den Kern` und `## Terminal` mit je einem Satz und Link, damit alte Anker treffen. Die Inhalte werden nur verschoben, nicht umgeschrieben. Alle Links auf verschobene Unterabschnitte (`grep -rn "supervisor.md#"` in `docs/`, `packaging/`, `core/`, `web/`, `README*`, `CONTRIBUTING.md`) werden angepasst. Der Ausweg kommt in den Absatz „Vorübergehender Fehler“, die Frist in `docs/datenschutz/backup.md`.

**C – Paket-Test und Modul-Hilfe** (`packaging/packaging_test.go`, `docs/hilfe/`)
- `systemctlCall` erkennt systemctl auch hinter `timeout` (mit Optionen wie `-k 5`, `--signal=KILL` und einer Dauer), `nohup`, `nice` (mit `-n N`), `setsid` und `sh|bash|dash -c` mit `'` oder `"` vor dem Befehl. Neue Tabellenzeilen kommen in `TestCallsSystemctl` und `forbiddenSystemctl`, positiv wie negativ, z. B. `echo "use timeout 5 systemctl …"` bleibt `false`. Annahme: Falsche Treffer sind besser als übersehene Aufrufe.
- `docs/hilfe/{de,en}/module.md` (je 60 Zeilen): Der Inhalt von „Supervisor verbinden“ (Prüfbefehle, Start von Hand) kommt auf die neue Seite `docs/hilfe/{de,en}/supervisor.md` mit dem Titel „Supervisor verbinden“ bzw. „Connecting the supervisor“ und den Abschnitten `#pruefen` und `#von-hand`. In `module.md#verbinden` bleiben höchstens 4 Zeilen mit Link. `HELP_PAGES`, `required` und die Titelliste werden ergänzt.

## Nicht im Umfang
- `--abandon-snapshot` für postgres und über Socket oder Oberfläche. Versions- oder Build-Vergleich im Client. Änderungen am Kern-Server oder an `vos-upgrade`.
- Inhaltliche Überarbeitung der verschobenen Doku-Abschnitte.

## Akzeptanzkriterien
1. Vitest: Nach `updated` und „Weiter“ wird `ackCoreUpdate` aufgerufen, dann `reload` (gemockt) genau einmal, und das Merkzeichen ist gesetzt. Bei `rolled_back` und `refused` wird nie neu geladen. Scheitert die Bestätigung (500), gibt es kein Neuladen, aber eine Meldung.
2. Vitest: Mit Merkzeichen und gespeicherter Datei zeigt der Start den Plan, und das Merkzeichen ist danach weg. Mit Merkzeichen, aber laufendem Kern-Update gilt das bisherige Verhalten.
3. e2e `kern-update.spec.ts`: Die Abläufe (a), (b) und (c) wie oben laufen mit `page.clock` und ohne echtes Warten von mehr als ein paar Sekunden. Der bestehende Ablauf `rolled_back` bleibt grün.
4. `/hilfe/kern-update#ablauf` und `#rueckweg` funktionieren auf de und en. `transport.md`, `module.md`, `kern-update.md` und `supervisor.md` (Hilfe) haben je höchstens 60 Zeilen. `hilfe_test.go` ist grün, die UI-Links zeigen auf die neuen Seiten.
5. Supervisor-Tests (Fake-Docker, sqlite) als Tabelle. Erstens: Ein vorübergehender Fehler, danach `--rollback --abandon-snapshot --yes` ergibt Phase `restore_pending`, kein `snapshot/`, Exit 0 und den Restore-Hinweis, und `backup restore` mit dem Vorher-Backup geht wieder. Zweitens: ohne `--yes` oder ohne `--rollback` Exit 2 ohne Änderung. Drittens: Exit 2 ohne Änderung bei postgres, ohne Markierung, bei `restore_pending` und bei einer Markierung ohne Schnappschuss.
6. Die Meldung beim vorübergehenden Fehler nennt den Ausweg (Test auf den Text). Log-Ausgaben enthalten nur ID, Versionen und Fehlertext (bestehender Log-Test).
7. `docs/supervisor.md` hat weniger als 600 Zeilen. Kein Link im Repository zeigt auf einen Anker, den es in `supervisor.md` nicht mehr gibt. Prüfung per grep im Build-Protokoll, die Liste kommt in `build.md`.
8. `TestCallsSystemctl`: `timeout 10 systemctl start foo`, `timeout -k 5 10s systemctl start foo`, `nohup systemctl start foo &`, `sh -c 'systemctl start foo'` und `bash -c "systemctl restart foo"` ergeben `true`. Echo- und Kommentarzeilen bleiben `false`. Die echten Maintainer-Skripte bestehen weiter.
9. `./scripts/check` ist grün. `./scripts/browsercheck --core` für `/verwaltung/transport` und `/hilfe/kern-update` meldet keine neuen Befunde.

## Sicherheit & Datenschutz
- Das Merkzeichen enthält keine Daten. Die Stand-Datei in `sessionStorage` bleibt wie bisher: nur dieser Tab, keine personenbezogenen Daten. Neu laden heißt nicht neu anmelden, die Sitzung bleibt per Cookie.
- `--abandon-snapshot` gibt es nur in der CLI, mit den Rechten des Supervisor-Nutzers. Über den Socket gibt es den Schalter nicht. Er löscht eine Klartext-Kopie personenbezogener Daten früher, die Löschfrist wird also kürzer. Danach braucht es die Backup-Identität. Das sagen Hilfe und Ausgabe vorher, und `--yes` ist Pflicht. Das verschlüsselte Vorher-Backup bleibt unberührt.
- Paket-Test: Er macht die Regeln strenger, also gibt es keine neue Angriffsfläche.

## Bedienung
Es gibt keinen neuen Assistentenschritt. „Später“ und „Jetzt nicht“ bleiben unverändert. Neue Texte, falls nötig (etwa eine Ansage „Seite wird neu geladen“), laufen über i18n auf de und en.

## Vorbild
Home Assistant lädt das Frontend nach einem Core-Update neu. Die simulierte Uhr übernehmen wir von Playwright (`page.clock`), so wie die Fake-Timer in den Vitest-Tests.

## Später
- `--abandon-snapshot` für postgres, wenn die Datenbank läuft, aber die Umbenennung dauerhaft scheitert. Ausweg über Socket oder Oberfläche.
- Vor dem Neuladen die Kern-Version mit dem Bündel vergleichen, z. B. über einen Build-Hash im HTML.
