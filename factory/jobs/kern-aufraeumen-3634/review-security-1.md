# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Rate-Limit-Ausnahme (`core/internal/auth/http.go`): feste Map mit genau zwei exakten Pfaden (`Prefix+"/logout"`, `Prefix+"/logout-all"`), kein Präfix-Vergleich. Geprüft wird vor `limiter.allow`, die Pfade verbrauchen also kein Token. Der Handler hängt ohne `StripPrefix` am Server (`server.WithAPI` → `mux.Handle(prefix+"/", h)`), daher stimmt `r.URL.Path` mit den Mux-Mustern überein. Prozentkodierte Varianten (`logou%74`) dekodieren zu demselben Abmelde-Endpunkt, Varianten wie `//logout` oder `/logout/` bleiben begrenzt (getestet). Ausgenommen sind nur Endpunkte, die Rechte entziehen. Anmeldung, Einrichtung, Wiederherstellung, reauth, passkeys/totp bleiben begrenzt.
- Kosten der unbegrenzten Abmeldung: Ohne Sitzung gibt es `decode` (höchstens 16 KiB per `MaxBytesReader`), Cookie-Hash, eine SELECT-Abfrage und 401, also nicht mehr als beim schon unbegrenzten `GET /status`. Schreibzugriffe (DELETE plus Audit-Eintrag) gibt es nur mit gültiger Sitzung, die danach weg ist. Damit lässt sich weder die Datenbank noch das Audit-Log fluten, ohne für jede Sitzung eine begrenzte Anmeldung zu durchlaufen.
- CSRF: Herkunftsprüfung (403) und JSON-Content-Type (415) laufen unverändert nach der Ausnahme, `session()` prüft die Herkunft zusätzlich. Abgedeckt durch `TestSignOutNotRateLimited`.
- Setup-Wettlauf (`passkey.go`, `unusableCode`): Ein falscher Code läuft weiter durch `boot.check` und zählt als Fehlversuch, die Sperre nach zu vielen Fehlversuchen bleibt. 409 statt 401 gibt es nur, wenn schon ein Konto existiert. Das zeigt `GET /status` ohnehin öffentlich (`setup_required`), es entsteht also kein Orakel für den Code. Datenbankfehler gehen über `h.internal` als generisches `internal` ohne Interna an den Client.
- webui: `index.html` bekommt auf allen Wegen `no-store` (direkt, Traversal, SPA-Fallback, HEAD). Assets und andere Dateien bleiben unverändert. Nach dem Abmelden zeigt der Browser so keine angemeldete Shell mehr aus dem Cache.
- access: Hier ändern sich nur Kommentare. `DenyAll` bleibt fail closed. `grep -rn DenyAll core` findet nur access.go, access_test.go und die Tests in members/roles. vos-core verwendet DenyAll nicht.
- Geheimnisse/DSGVO: Es kommen keine neuen Logs mit personenbezogenen Daten dazu. Der Limiter speichert Adressen weiter nur im Speicher. Im Test steht nur ein fester Platzhalter-Name.
- Lieferkette: keine neue Abhängigkeit, `go.mod`/`go.sum` unverändert.
- Tests: `go test` für auth, webui und access ist grün. `-count=50` für `TestSetupConcurrentFinishCreatesOneAccount`, `TestSetupLostRaceReportsDone` und `TestSignOut*` ist grün (ohne `-race`, weil im alpine-Image cgo fehlt).

Urteil: OK
