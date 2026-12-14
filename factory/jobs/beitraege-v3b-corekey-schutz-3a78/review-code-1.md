# Code-Review Runde 1
Prüfungen: ./scripts/check – grün; `go test -count=1 ./core/internal/auth/ ./core/cmd/vos-core/` (über scripts/go-run) – grün
## Befunde
1. [niedrig] core/cmd/vos-core/recover.go:~277 – Der Text „Run it as the owner of the database“ wurde zu „Run it as that user“. Die Änderung ist begründet (`checkOwner` gilt jetzt auch für `data_dir`). Bestehende Tests, die den alten Wortlaut prüfen, gibt es nicht (Tests grün). → Keine Änderung nötig.
2. [niedrig] core/cmd/vos-core/main.go (`missingKeyHint`) – Der Hinweis nennt den Abschnitt „core.key verloren oder ersetzt“, wie er in `docs/backup.md` steht. Die Spec sagte „core.key verloren“. Das ist eine korrekte, begründete Abweichung. → Keine Änderung nötig.

Geprüft ohne Beanstandung:
- Alle Akzeptanzkriterien 1–11 sind durch Code, Tests und Doku abgedeckt. Fail-safe bei einem `Lstat`-Fehler auf `core.db` ist umgesetzt. Der Schlüssel erscheint nur als Pfad. `createKey` teilt den Schreibweg (`O_EXCL`, `0600`, `Sync`) zwischen `LoadKey` und `CreateKey`. Die Race-Behandlung bei `ErrExist` bleibt erhalten.
- Exit-Codes: 2 beim Start ohne Schlüssel (`RestartPreventExitStatus=2` ist in `vos-core.service` gesetzt, keine Neustartschleife). `--new-core-key` meldet bei Sperre 1, bei falschem Benutzer 2 und bei vorhandenem Schlüssel 2.
- Erststart und Paket: Das einzige Aufrufziel von `LoadKey` ist `main`. Ohne `core.db` ändert sich nichts. Das Verzeichnis `packaging/maintscripts/postinst` ruft nur `vos-core config set` auf, das `core.db` nicht berührt, und startet den Dienst erst danach. `go run` verhält sich beim Erststart wie bisher. Der Builder meldet ein grünes `browsercheck --core` mit frischer Einrichtung.
- `docs/backup.md` enthält alle vier geforderten Teile (Datenverlust, Wiederherstellung a/b, Warnung, Schnappschüsse am Supervisor vorbei). `konfiguration.md`, `cli.md` und `sdk/datenschluessel.md` sind angepasst. Die zusätzliche Korrektur in `pruefprotokoll.md` ist sinnvoll.
- Einfachheit: keine neue Abhängigkeit, kein toter Code. Die Auslagerung von `loadCoreKey` und `checkOwner` ist sinnvoll, weil sie die Tests ermöglicht und doppelten Code vermeidet.

Urteil: OK
