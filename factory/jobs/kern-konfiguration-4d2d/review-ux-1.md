# UX-Review Runde 1

Betrachtete „Oberfläche“: Fehlermeldungen von `vos-core` beim Start (`core/cmd/vos-core/main.go`, `core/internal/config/config.go`) und `docs/konfiguration.md`. Zielgruppe: Vereins-Admins, die einen Debian-Server betreuen (keine Go-Entwickler, aber mit Kommandozeile/systemd vertraut).

Assistent-Kriterien („Später“/„Jetzt nicht“) sind hier nicht einschlägig: Es gibt keinen mehrstufigen interaktiven Prozess, sondern einen Start-Check, der entweder durchläuft oder mit einer vollständigen Fehlerliste abbricht (fail-closed, wie gefordert). Das ist für diesen Anwendungsfall die richtige Lösung – kein Nachfragen, kein Abbrechen mit nur einem Fehler.

## Befunde

1. [niedrig] `docs/konfiguration.md` – Die Seite erklärt Fehlermeldungen und Exit-Codes gut, sagt aber nicht, wo ein Debian-Admin die Meldung überhaupt sieht, wenn `vos-core` nicht interaktiv in einem Terminal, sondern als Dienst läuft (stderr landet dann z. B. im Journal). Da die systemd-Einbindung laut `docs/architektur.md` über `vos-supervisor` erfolgt und hier noch nicht Teil des Umfangs ist, ist das kein Fehler dieser Runde – aber eine Erinnerung für den Job, der den systemd-Betrieb liefert: dort unbedingt `journalctl -u …`-Hinweis ergänzen, sonst wirkt ein fehlgeschlagener Start für die Zielgruppe wie "startet einfach nicht, keine Erklärung".
2. [niedrig] Fehlermeldungen wie `addr: "8300" is not host:port (from VOS_ADDR)` benennen Schlüssel, Wert und Quelle vorbildlich (genau wie in Akzeptanzkriterium 10 wörtlich vorgegeben), enthalten aber kein Korrektur-Beispiel in der Zeile selbst. Wer die Meldung ohne die Doku vor sich hat (z. B. in einem Log-Ausschnitt), muss "host:port" erst nachschlagen. Keine Änderung nötig, da der Wortlaut durch die Spec festgelegt ist – als Anregung für eine spätere Iteration: Beispielwert ergänzen (z. B. „… (erwartet z. B. 127.0.0.1:8300)“).
3. [niedrig] Die Warnmeldung zu unbekannten `VOS_*`-Variablen (`"unknown VOS_ environment variables, not used by vos-core"`, Log-Feld `names`) ist nur auf Englisch und etwas technisch, während die restliche, für diese Zielgruppe sichtbare Doku durchgehend klares Deutsch verwendet. Passt zur Konvention „Logs auf Englisch“, wird aber in `docs/konfiguration.md` nirgends zitiert oder erklärt – ein Admin, der `VOS_ADRR` statt `VOS_ADDR` tippt, bekommt zwar einen (korrekten) Hinweis im Log, findet in der Doku aber keine Erklärung, wie diese Warnzeile aussieht.

Alle übrigen geprüften Punkte sind positiv: Alle Fehler werden gesammelt und auf einmal gemeldet (kein mehrfaches Trial-and-Error), die Meldung zur weltschreibbaren Datei nennt direkt die Behebung (`chmod o-w`), leere/fehlende Standarddatei ist explizit als unkritisch dokumentiert, die Tabelle in `docs/konfiguration.md` ist klar, mit Beispieldatei und Exit-Code-Tabelle, und der `go run`-Sonderfall (Exit-Code-Weiterleitung) ist nachvollziehbar erklärt, statt den Nutzer im Unklaren zu lassen.

Urteil: OK
