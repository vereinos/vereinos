# Kern aufräumen: Abmelden ohne Rate-Limit, DenyAll, no-store für index.html, stabiler Setup-Test

## Ziel
Wer sich abmelden will, kann heute vom Anmelde-Rate-Limit (429) blockiert werden, weil `POST /logout` und `/logout-all` Token aus demselben Topf ziehen wie die Anmeldung. Nach dem Abmelden kann der Browser die alte Seite aus dem Cache/bfcache zeigen. Dazu kommen ein irreführender Paketkommentar in `access` und ein flackernder Test. Danach ist Abmelden immer möglich, die Oberfläche wird nach dem Abmelden neu geladen, und `./scripts/check` ist stabil.

## Umfang
1. **Rate-Limit** (`core/internal/auth/http.go`): Heute begrenzt `ServeHTTP` *jeden* POST unter `/api/v1/auth` (setup/*, login/*, logout, logout-all, passkeys/begin|finish, totp/begin|finish, reauth/*, recover/*). GET, PATCH und DELETE sind nicht begrenzt, also auch `GET /sessions` und `DELETE /sessions/{id}` nicht. Ausgenommen werden genau `POST /api/v1/auth/logout` und `POST /api/v1/auth/logout-all`: Sie beenden nur Sitzungen, sind ohne gültige Sitzung wirkungslos (401) und kosten nicht mehr als die schon unbegrenzten Aufrufe `GET /status` und `DELETE /sessions/{id}`. Die Ausnahme ist eine feste Liste exakter Pfade (`r.URL.Path`) und wird *vor* `limiter.allow` geprüft. Ausgenommene Aufrufe verbrauchen also auch kein Token. Ungereinigte Pfade (z. B. `//logout`) treffen nicht auf die Liste und bleiben begrenzt (fail closed). Prüfung von Herkunft (403) und Content-Type (415) gilt unverändert auch für logout. Alle anderen POSTs bleiben begrenzt: Anmeldung, Einrichtung, Wiederherstellung und reauth schützen vor Raten, passkeys/totp begin|finish vor teuren WebAuthn-Prüfungen. Den Doc-Kommentar von `NewHandler` und den Kommentar zu den Konstanten in `ratelimit.go` entsprechend anpassen.
2. **access** (`core/internal/access/access.go`): Der Paketkommentar ist veraltet („Until both are wired, vos-core uses DenyAll“), denn `vos-core` verdrahtet längst `roles.NewAuthorizer(auth, roles)`. Neu formulieren: Handler hängen nur von `Authorizer` ab, `auth.Service` ist der `Identifier`, `roles` macht daraus den `Authorizer`. **DenyAll bleibt**, weil es noch von `members/http_test.go` und `roles/http_test.go` genutzt wird. Diese Pakete gehören zu parallelen Jobs und werden hier nicht angefasst. Neuer Kommentar an DenyAll: ein sicherer Platzhalter-Authorizer (fail closed), etwa für Tests und Verdrahtungen ohne Rollen. `TestDenyAll` bleibt.
3. **webui** (`core/internal/webui/webui.go`): Heute gelten `assets/*` mit `public, max-age=31536000, immutable`, andere Dateien (robots.txt usw.) mit `no-cache`, `index.html` mit `no-cache` (direkt und als SPA-Fallback) und die Seite „nicht gebaut“ mit `no-store`. Neu: `index.html` bekommt `Cache-Control: no-store`, und zwar auf allen Wegen: `/`, `/index.html`, `/assets/../index.html` und jede SPA-Route. Assets und andere Dateien bleiben wie sie sind. Die Tabelle in `webui_test.go` wird angepasst.
4. **Flackernder Test**: Die Ursache liegt in `SetupFinish` (`passkey.go`). Anfrage A legt das Konto an und ruft danach `s.boot.consume()` auf. Anfrage B hat `hasAccount` schon vorher bestanden und findet dann bei `s.boot.usable` den Code als verbraucht vor. B antwortet deshalb mit `ErrInvalidCode` (401) statt mit `ErrSetupDone` (409). Behebung: Ist der Code nicht (mehr) nutzbar, prüft der Kern erneut `hasAccount`. Gibt es ein Konto, kommt `ErrSetupDone` (409), sonst wie bisher `ErrInvalidCode`. Das ist eindeutig, weil `consume` erst nach dem Commit des Kontos und nach erfolgreichem Hook läuft. Dasselbe Muster gilt in `SetupBegin` (ungültiger Code, aber Konto inzwischen vorhanden ergibt 409). Ein falscher Code zählt dort weiterhin als Fehlversuch. Der Test erwartet weiterhin genau `[200, 409]`. Die Oberfläche (`web/app/src/lib/auth.ts`) kennt `setup_done` schon und bleibt unverändert.

## Nicht im Umfang
- Keine Datenbankänderung, keine Migration, keine neue Abhängigkeit.
- Keine Änderungen in `core/internal/members` und `core/internal/roles` (parallele Jobs), also auch DenyAll dort nicht ersetzen.
- Keine Änderung an den Grenzwerten des Limiters und kein eigenes Limit für Abmelden.
- Keine Änderung an der Oberfläche (z. B. `pageshow`-Handler).

## Akzeptanzkriterien
1. Test: Der Limiter ist aktiv (`newRateLimiter`) und eine Adresse hat ihr Kontingent mit `POST /login/begin` bis 429 aufgebraucht. Von derselben Adresse geben `POST /logout` und in einer zweiten Sitzung `POST /logout-all` danach 200, `DELETE /sessions/{id}` gibt 200. `POST /login/begin` gibt weiterhin 429.
2. Test: Viele Abmeldeversuche ohne Sitzung (401) verbrauchen kein Token. Ein anschließendes `POST /login/begin` von derselben Adresse gibt 200.
3. Test: `POST /logout` mit fremdem `Origin` gibt weiterhin 403, ohne JSON-Content-Type weiterhin 415.
4. `TestRateLimitThroughHandler` und alle übrigen auth-Tests bleiben unverändert grün.
5. `webui_test.go`: `/`, `/index.html`, HEAD `/`, SPA-Routen und `/assets/../index.html` liefern `no-store`. `/assets/*` liefert `public, max-age=31536000, immutable`, `/robots.txt` liefert `no-cache`.
6. `./scripts/go-run go test -race -count=50 -run TestSetupConcurrentFinishCreatesOneAccount ./core/internal/auth` ist grün.
7. `grep -rn DenyAll core` zeigt nur `access.go`, `access_test.go` und die beiden unveränderten Tests in members/roles. Der Paketkommentar erwähnt nicht mehr, dass vos-core DenyAll verwendet.
8. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Anmelde-, Einrichtungs-, Wiederherstellungs- und reauth-Endpunkte bleiben begrenzt. Die Ausnahme ist eine kleine Liste exakter Pfade und kein Präfix. Ausgenommen werden nur Endpunkte, die Rechte entziehen und keine gewähren.
- Abmelden prüft weiterhin Herkunft und Content-Type (CSRF-Schutz). Der Limiter speichert Adressen weiterhin nur im Speicher.
- Mit `no-store` auf index.html darf der Browser die Shell nicht mehr cachen. Nach dem Abmelden zeigt „Zurück“ keine alte angemeldete Seite aus dem Cache. Die API-Antworten sind schon `no-store`.
- 409 statt 401 bei einer gleichzeitigen Ersteinrichtung verrät nichts Neues, denn `GET /status` zeigt `setup_required` ohnehin öffentlich.

## Später
- DenyAll entfernen oder in ein Testpaket verschieben, wenn die Jobs zu members und roles gemergt sind.
- Oberfläche: Nach `pageshow` mit `persisted` den Anmeldestatus neu prüfen (zusätzlicher Schutz gegen bfcache).
