# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (Modul entfernt) ist behoben. `modmail.Step` fragt vor jeder Mail `MaySend` (core/internal/modmail/worker.go:77-86). Fehlt das Recht, endet die Nachricht mit `failed`/`module_removed` über `finish`: Inhalt geleert, Prüfeintrag ohne Inhalte, Log nur mit Modul-ID. `MaySend` (core/cmd/vos-core/modmail_wiring.go) prüft dieselben Bedingungen wie der Back-Channel (core/internal/modmail/http.go:115): Client in `oidc_clients` vorhanden und `core.mail.send` im gespeicherten Manifest. `RemoveClient` löscht die Zeile, ein Update ohne das Recht greift sofort. Ein Lesefehler führt zu einem Fehler des Schritts und nicht zum Versand (fail closed). `MaySend` ist in `modmail.New` Pflicht. Tests im Paket und im Wiring sind vorhanden.
- Befund 2 aus Runde 1 (Hold) ist behoben. `HoldFor` hält nur bei `SendError.Server` (timeout, unreachable, 421, 4xx vor RCPT) und höchstens `MaxHold` = 5 min. Empfängerbezogene 4xx verzögern nur den Eintrag selbst. Ein Modul oder ein einzelnes volles Postfach kann den Kernversand und Pflichtmitteilungen also nicht mehr länger blockieren. `Retry` ergibt dieselbe Grenze wie bisher (`attempts+1 < MaxAttempts`).
- Abbruch beim Herunterfahren: Nach dem Datenende (`MaybeAccepted`) wird nicht wiederholt, das vermeidet Doppelversand bei Stopp. `take` setzt den Status vor dem Versand weiterhin auf `failed` und leert dabei den Inhalt. `retry` schreibt ihn nur bei Wiederholung zurück.
- Oberfläche Runde 2: kein `dangerouslySetInnerHTML`/`innerHTML`. Der Menüpfad kommt aus i18n-Schlüsseln, nicht aus Eingaben.
- Vertrag `mail-status.v1.json`: Der Code `module_removed` passt zum Muster `^[a-z_]{1,32}$`.
- Die Punkte aus Runde 1 sind unverändert: Back-Channel-Auth/IDOR, Eingabegrenzen, Header-Injection, Pseudonymauflösung, Rechte für Pflichtmitteilungen, Widerspruch, parametrisiertes SQL, Migration, DSGVO-Fristen und Auskunft, Fehlerantworten ohne Interna.
- Lieferkette: keine Änderungen an go.mod/go.sum oder an package.json/Lockfile.
- Tests `mail`, `modmail`, `broadcast`, `cmd/vos-core` sind grün.

Urteil: OK
