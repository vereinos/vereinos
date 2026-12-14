# Paket: procps-Abhängigkeit, strengerer systemctl-Test, kürzere Modul-Hilfe

## Ziel
Drei niedrige Befunde aus `backup-timer-paket-e715` (Reviews code-1 und security-1) zum Debian-Paket (#22) sind noch offen: `vos-docker.service` ruft `/bin/kill`, das Paket hängt aber nicht von `procps` ab; der Test, der den lintian-Override `maintainer-script-calls-systemctl` absichert, übersieht `$(systemctl …)`, Backticks und `/bin/systemctl`; die Hilfeseite `module.md` steht genau auf der 60-Zeilen-Grenze. Danach ist von #22 nur noch die Abnahme auf einer echten Debian-13-VM offen (Backlog-Zeile „Abnahme auf einer echten Debian-13-VM“, Akzeptanzkriterium 11 aus `debian-paket-ad94`), und die muss ein Mensch machen.

## Umfang
1. **`packaging/build-deb`**: `procps` in `depends` aufnehmen, mit kurzem Kommentar (wie bei `busybox-static`): `/bin/kill` für `ExecReload` von `vos-docker.service`. Annahme: Unter Debian 13 kommt `/bin/kill` aus `procps`, das nicht `Essential` ist.
2. **`packaging/packaging_test.go`**:
   - Neuer Test: Jedes absolute Programm, das eine Unit unter `packaging/systemd/` in `Exec*=` aufruft (Präfixe `+-@!:` entfernt), steht in einer Zuordnungstabelle Programm → Debian-Paket im Test, und das Paket steht in `depends` von `build-deb`. Heute betrifft das `/bin/sh` (essenziell, `dash`; ohne Eintrag in Depends zulässig) und `/bin/kill` → `procps`. Später hinzukommende Programme ohne Eintrag lassen den Test fehlschlagen. Programme hinter `/bin/sh -c '…'` muss der Test nicht auflösen.
   - `systemctlCall` so erweitern, dass er auch `$(systemctl`, `` `systemctl `` und Pfade wie `/bin/systemctl`, `/usr/bin/systemctl`, `/sbin/…`, `/usr/sbin/…` erkennt (etwa `(^|[;&|!(\x60]|\bif|\bthen)\s*(/usr)?(/s?bin/)?systemctl\s`). Die zwei erlaubten Aufrufe (`systemctl --system daemon-reload`, `systemctl -q is-active docker.service docker.socket`) bleiben die einzigen.
   - Den Ausdruck in einem tabellengetriebenen Test gegen Beispielzeilen prüfen: Treffer bei `x=$(systemctl is-enabled foo)`, `` x=`systemctl start foo` ``, `/bin/systemctl start foo`, `/usr/bin/systemctl stop foo`, `if systemctl …`; kein Treffer bei `echo "… see: systemctl status …"` innerhalb einer Zeichenkette nach `echo` und bei Kommentaren. Annahme: Aufrufe in Hilfetexten (Heredoc/`echo`) bleiben wie heute erlaubt, weil sie nicht ausgeführt werden; die bestehenden Zeilen in `postinst` (34, 39, 71, 77, 92) dürfen nicht melden.
3. **`docs/hilfe/de/module.md` und `docs/hilfe/en/module.md`**: auf höchstens 55 Zeilen kürzen (Puffer zur Grenze 60 in `docs/hilfe/hilfe_test.go`). Kandidaten: die doppelte Erklärung in „Anmeldung einrichten“ (verweist ohnehin auf „Nach dem Installieren“), Wiederholungen in „Supervisor verbinden“. Alle Abschnitts-IDs bleiben (`verbinden`, `zustaende`, `verbrauch`, `installieren`, `nach-dem-installieren`, `anmeldung`, `starten-anhalten`, `aktualisieren`, `entfernen`); die Oberfläche verlinkt sie. Inhalt fachlich gleich, de und en im Gleichschritt.
4. **`docs/installation.md`**: In der Tabelle „Abhängigkeiten (`Depends`)“ `procps` (`/bin/kill` für `vos-docker.service`) ergänzen.
5. **`factory/backlog.md`** nicht anfassen (pflegt die Fabrik beim Merge).

## Nicht im Umfang
- Die Abnahme auf einer echten Debian-13-VM (`install.sh` von Anfang bis Ende, Modul aus dem Katalog, Backup): bleibt als Backlog-Zeile für einen Menschen.
- Änderungen an Units, Maintainer-Skripten, `install.sh`, `lintian-overrides`, `check-units`, `scripts/release` (das `procps` im Prüf-Container von `scripts/release` bleibt; `check-units` braucht es für `systemd-analyze`).
- `packaging/allowed_signers` und alles zu Signaturen/Katalogen Dritter (Job `kataloge-dritter-3c67`), Transport-Konfiguration (Job `transport-konfig-handschritt-f190`).
- Kern-Migrationen, Go-Code außerhalb von `packaging/*_test.go`.

## Akzeptanzkriterien
1. `packaging/build-deb` erzeugt ein Paket, dessen `DEBIAN/control` in `Depends` `procps` enthält (bestehender Paket-Test oder `dpkg-deb --field <deb> Depends` nach `./scripts/release` zeigt es).
2. Der neue Unit-Programm-Test ist grün; entfernt man `procps` testweise aus `depends`, schlägt er mit Hinweis auf `/bin/kill` und `vos-docker.service` fehl.
3. Der Tabellentest für `systemctlCall` deckt alle Beispielzeilen aus Umfang 2 ab und ist grün; `TestMaintainerScriptsSystemctl` bleibt mit den heutigen Skripten grün.
4. Fügt man testweise `state=$(systemctl is-enabled vos-core)` oder `/bin/systemctl start vos-core` in `postinst` ein, schlägt `TestMaintainerScriptsSystemctl` fehl.
5. `wc -l docs/hilfe/{de,en}/module.md` zeigt je höchstens 55; `go test ./docs/hilfe/...` (inkl. Übersetzungs- und Abschnittsprüfung) ist grün; alle neun Abschnitts-IDs existieren weiter in beiden Sprachen.
6. `docs/installation.md` nennt `procps` in der Depends-Tabelle; `TestNoDevelopmentFlags`, `guide_test.go` und übrige Paket-Tests bleiben grün.
7. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Der strengere Ausdruck schließt die Lücke, durch die ein späterer `systemctl`-Aufruf am paketweiten lintian-Override vorbei käme (Policy: Units nur über `deb-systemd-helper`/`deb-systemd-invoke`, respektiert `policy-rc.d`).
- `procps` ist ein Debian-Hauptpaket aus derselben Quelle wie die übrigen Abhängigkeiten; keine neue Go-Abhängigkeit, keine neuen Rechte, keine personenbezogenen Daten.

## Vorbild
Debian-Policy/lintian (`maintainer-script-calls-systemctl`, `Depends` für alle zur Laufzeit aufgerufenen Programme außerhalb von `Essential: yes`).

## Später
- Abnahme auf echter Debian-13-VM (Mensch), Ergebnis in `docs/installation.md`; schließt #22.
