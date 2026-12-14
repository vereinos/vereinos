# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Eingaben: `id` ist vor der Doppel-Prüfung durch `entry_re` auf `[a-z][a-z0-9-]*` begrenzt; das `case`-Muster ist gequotet, keine Glob- oder Shell-Injection. Durch das Leerzeichen hinter der ID passt es nur auf ganze IDs (in sh geprüft: `a` gegen `ab`/`ca` kein Treffer, als erste oder spätere Zeile Treffer).
- Abbruch vor dem Signieren: Die Prüfung liegt in der Einleseschleife (scripts/catalog-sign:223–226), vor dem Probelauf, vor dem Signieren und vor dem Schreiben. `die` gibt Exit 1, die Trap räumt `$work` auf, `<output>` bleibt unberührt.
- Wirkung: Die Änderung macht den Katalog sicherer. Vorher konnte ein doppelter Pin zu doppelten Katalogeinträgen führen, `grep "^$id "` lieferte zwei Zeilen, und die Zählung stimmte nicht. Jetzt wird das als Eingabefehler abgelehnt. Andere Prüfungen bleiben unverändert (Version, unveröffentlicht, Floor, allowed_signers).
- Test: Signiert wird nur mit Wegwerf-Schlüsseln aus `ssh-keygen` in `t.TempDir()` (catalogsign_test.go:178–194). Kein echter Schlüssel, keine Geheimnisse. Der neue Tabellenfall erwartet Exit 1 mit „imkerei is pinned twice“. Der Subtest „floor tag“ ist strenger geworden: Jeder Pin muss genau einmal entweder signiert oder ausgelassen sein, jede Auslassung muss „needs a core newer than“ lauten, und Einträge plus Auslassungen ergeben die Zahl der Pins.
- Die Lockerung im Test (keine feste Liste ausgelassener Module) lässt keine Lücke offen: spenden muss weiterhin ausgelassen werden, und „refused by the core“ führt zum Abbruch.
- Lieferkette: Es kommt nur `slices` aus der Standardbibliothek dazu, keine neue Abhängigkeit.
- DSGVO, Zugriff, Modulgrenzen, Härtung: nicht betroffen, weil nur das Release-Skript und sein Test geändert wurden.
- Lokal (golang:1-alpine ohne ssh-keygen) wird TestCatalogSign übersprungen. Laut build.md lief es unter ./scripts/check grün.
Urteil: OK
