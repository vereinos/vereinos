# Transport #19d-ii: Konfiguration als Handschritt

## Ziel
Wer auf der Test-Installation die Aufbewahrungsfrist der Mitglieder oder das Postfach-Kontingent einstellt, sieht im Transport heute nur den Hinweis „config differs“ und muss den Befehl selbst zusammensuchen. Danach zeigt der Plan für genau diese Schlüssel einen Schritt `config_set` mit dem fertigen Befehl und dem Neustart. Eine kürzere Frist ist deutlich als Warnung markiert, weil der Kern nach dem Neustart sofort löscht. Alle anderen Schlüssel sind Instanz-Werte und bleiben Hinweis (Entscheidung Maintainer 2026-11-11). Danach ist von #19 nur noch 19c offen.

## Umfang
- `core/internal/stand/plan.go`: Positivliste `TransportableConfig` mit `member_retention_years` (0–10) und `inbox_quota_mb` (1–1048576). Neue Schrittart `config_set`; `Step` bekommt `Key`, `From`/`To` tragen alten und neuen Wert als Dezimalzahl ohne führende Null. Reihenfolge: backup, core_update, **config_set** (nach Schlüssel), module_update, module_install, role_create, role_update, verify. Ein `config_set` löst wie Kern- und Modul-Schritte das `backup` aus, denn eine kürzere Frist löscht endgültig. Ein abweichender Wert ergibt `config_set` nur, wenn der Schlüssel auf der Liste steht und beide Werte gültige Zahlen im Bereich sind. Sonst gibt es das neue Hindernis `invalid_config_value` mit `Key` und `Side` (`Blocker` bekommt `Key`). Andere Schlüssel (auch `log_level`) bleiben `NoteConfig`. Ist `member_retention_years` im Ziel kleiner, kommt der neue Hinweis `retention_shorter` (Pfad `config.member_retention_years`, ohne Wert).
- Annahme zu den Grenzen: Sie liegen als Konstanten in `stand`. Ein Test in `core/internal/config` vergleicht sie mit `maxRetentionYears`/`maxInboxQuotaMB` und den Untergrenzen, damit beide nicht auseinanderlaufen. `stand` importiert `config` nicht.
- `vos stand plan` (offline, `core/cmd/vos/stand.go`). Beispiel:
  `3. config_set: member_retention_years 3 -> 2, by hand; the core reads the file only at start`
  `   sudo vos-core config set member_retention_years 2`
  `   sudo systemctl restart vos-core`
  Bei `retention_shorter` folgt die Zeile `warning: after the restart the core at once erases members whose shorter period has ended`. Neuer Text für `NoteConfig`: „instance value; not transported“. In Befehlszeilen stehen nur Schlüssel von der Positivliste und geprüfte Zahlen.
- `core/internal/transport`: `planID` deckt `Key` mit ab. Neue Ablehnung `config_by_hand` (Konstante `RefusalConfig`), geprüft direkt nach `core_update_required`, vor `install_by_hand`. `apply` antwortet dann mit `409`, wie bei den anderen Ablehnungen. Die JSON-Schritte bekommen `key`. Der Kern schreibt `/etc/vereinos/core.json` nie selbst (`ProtectSystem=strict`, lesen nur beim Start).
- `vos stand apply`: Bei `config_by_hand` gibt es die Befehle der Schritte, „then run vos stand apply again“ und Exit-Code 3.
- `core/cmd/vos-core/configcmd.go`: Der Neustart-Hinweis nennt `vos-core` statt `vereinos`, denn die Unit im Paket heißt `vos-core.service`. Die Doku-Stellen in `docs/konfiguration.md` und `docs/cli.md` passen wir an.
- Oberfläche `web/app/src/pages/admin-transport.tsx`: Abschnitt „Konfiguration (von Hand)“ im Schritt Plan. Er zeigt je Schritt Schlüssel, alt → neu und die beiden Befehle als kopierbaren Codeblock. `retention_shorter` erscheint als Warnung in Warnfarbe aus den Tokens. Die Ablehnung `config_by_hand` hat kein Weiter und einen Link auf die Hilfe. Neue Texte unter `transport.*` in de und en.
- Doku: `docs/stand.md` mit Tabelle der Schritte, Hinweise, Hindernisse, Ablehnungen und Datenschutz. Der Satz „Werte der Konfiguration erscheinen nie“ wird präzisiert: Werte erscheinen nur von der Positivliste und nur als Zahl. Dazu `docs/hilfe/{de,en}/transport.md` und Abschnitt Transport in `docs/mitglieder.md`. Keine Migration.

## Nicht im Umfang
Der Kern schreibt keine Konfiguration und startet sich nicht selbst neu. Keine weiteren Schlüssel und kein `log_level`. Keine Umgebungsvariablen (`VOS_*` überschreiben die Datei; das meldet `config set` schon selbst). Nicht im Umfang sind außerdem das Kern-Update (19c), der Supervisor-Katalog und `allowed_signers` (Job `kataloge-dritter-3c67`) sowie `packaging/debian` (Job `paket-procps-950a`).

## Akzeptanzkriterien
1. `stand.Plan` (tabellengetriebene Tests):
   - Andere `member_retention_years` oder `inbox_quota_mb` ergeben `config_set` mit `Key`, `From` und `To` in der genannten Reihenfolge, davor `backup`.
   - Ein anderes `log_level` oder `public_url` ergibt nur `config`.
   - Ein Wert `"abc"`, `"011"`, `"11"` oder `"0"` (Kontingent) ergibt `invalid_config_value`.
   - Eine kürzere Frist ergibt zusätzlich `retention_shorter`, eine längere nicht.
2. `planID` ändert sich, wenn sich nur `Key` oder nur ein Wert ändert (Test).
3. `transport.Compute`: Ein Plan mit `config_set` und Modul- oder Rollen-Schritten hat `refusal: config_by_hand`. Mit zusätzlichem `core_update` heißt die Ablehnung `core_update_required`. `POST /apply` ändert dann nichts und antwortet `409 config_by_hand` (Test).
4. Ablauf: Auf die Ausgabe von `vos stand plan` folgen `sudo vos-core config set …` und ein Neustart. Danach ist der neue Plan leer (Test über `config.Set` und einen neu berechneten Stand).
5. `vos stand plan`/`apply` geben die Befehlszeilen wie oben aus. Ein Ziel-Stand mit Wert `"2; rm -rf /"` ergibt keine Befehlszeile, sondern das Hindernis (Test).
6. Ein Test in `core/internal/config` stellt sicher, dass die Grenzen in `stand` gleich denen in `config` sind.
7. Oberfläche (vitest und `./scripts/browsercheck`): Der Abschnitt „Konfiguration (von Hand)“ und die Warnung bei kürzerer Frist sind bei 360 px und im Dunkelmodus lesbar, ohne axe-Befund, alle Texte über i18n (de/en). Bei `config_by_hand` gibt es kein „Transport starten“.
8. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Der Kern bekommt keine neuen Schreibrechte; `ProtectSystem=strict` und die Unit bleiben unverändert. Die Änderung macht ein Mensch mit `sudo`. Darum lehnt der Kern ab, statt halb anzuwenden.
- Befehlszeilen enthalten nur feste Schlüssel aus der Positivliste und geparste Zahlen im Bereich; Werte aus Dateien landen nie ungeprüft in einem Befehl.
- Personenbezogene Daten: Plan und Stand enthalten nur Schlüssel und zwei Zahlen. Die kürzere Frist ist eine Löschfrist im Sinne von Art. 5 (1) e DSGVO. Die Warnung macht das endgültige Löschen beim Start sichtbar (`docs/mitglieder.md`); das `backup` vorher erlaubt den Rückweg. Keine Werte in Logs.
- Modulgrenzen: Kein Modul ist beteiligt.

## Bedienung
Bestehender Assistent mit „Später“ und „Jetzt nicht“. Bei `config_by_hand` steht im Schritt Plan der Text „Diese Einstellungen ändert die Administration auf dem Server; danach den Transport erneut planen.“ Dazu kommen die Befehle und der Hilfe-Link. Die Warnung bei kürzerer Frist lautet sinngemäß: „Die kürzere Frist löscht beim Neustart sofort alle Mitglieder, deren Frist dann abgelaufen ist. Vorher sichern.“

## Vorbild
YunoHost `yunohost settings set` und Home Assistant „Restart required“: eine Änderung als Befehl mit sichtbarem Neustart. Terraform: destruktive Folgen im Plan hervorgehoben.

## Später
- Weitere Schlüssel ohne Geheimnisse und Instanzbezug nach eigener Entscheidung.
- Anwenden durch einen privilegierten Helfer (etwa mit 19c, Kern-Update mit Rückweg).
