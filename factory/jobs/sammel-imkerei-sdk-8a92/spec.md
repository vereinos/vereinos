# Sammeljob: SDK-Testpaket, CallGuard mit dynamischem Issuer, Leaflet-Wächter, Chat-Hinweiszeile
## Ziel
Drei Module haben heute je eine eigene Kopie derselben Testschlüssel, und Chat prüft Aufruf-Tokens noch selbst, weil `CallGuard` nur einen festen Issuer kennt. Außerdem merkt bisher kein Test, wenn ein Leaflet-Update die überschriebenen privaten Methoden ändert, und unter dem Chat-Eingabefeld können zwei Datei-Hinweise gleichzeitig stehen. Nach dem Job gibt es ein gemeinsames Testpaket, das nachweislich nicht in Programme gelangt, einen Guard für beide Module, einen Konformtest für die Token-Prüfung und die zwei kleinen Folgen sind erledigt. Keine Kern-Migration, keine neuen Features.

## Umfang
Geprüft am 2026-11-09: Keiner der Punkte ist erledigt. `map.test.tsx` lädt zwar das echte Leaflet, prüft die privaten Methoden aber nicht. `send()` mit `failed_files` hat nur einen Oberflächentest, keinen Store-Test.

1. **`sdk/vosauth/vosauthtest`** (neues Paket, keine `_test.go`-Datei, nur Standardbibliothek): `Key`, `NewKey`, `JWKS(keys...)`, `(Key) Sign`, `(Key) CallToken`, `(Key) IDHeader`, `IDClaims`. Die API übernimmt die von `modules/imkerei/internal/vostest`.
   - Wird verwendet von `sdk/vosauth/*_test.go` (`keys_test.go` entfällt), von den Imkerei-Tests (`internal/vostest` entfällt) und von `modules/chat/internal/fakecore`. Fakecore bleibt als Server-Attrappe bestehen und nutzt das Paket für Schlüssel und Signaturen.
   - In beiden `modules/*/Dockerfile.dockerignore` werden `sdk/vosauth/vosauthtest` und `modules/chat/internal/fakecore` (nur bei Chat) ausgeschlossen. Die Allowlist `!sdk/vosauth` schließt das Unterverzeichnis sonst mit ein.
   - Wächter-Test `sdk/vosauth/vosauthtest/guard_test.go`: Er ruft `go list -deps` für alle Produktionsprogramme auf (`core/cmd/vos-core`, `core/cmd/vos`, `modules/*/cmd/*`). Keines davon darf `…/sdk/vosauth/vosauthtest` oder `…/internal/fakecore` enthalten. Zusätzlich muss jede `modules/*/Dockerfile.dockerignore` die Zeile `sdk/vosauth/vosauthtest` enthalten. Ein Import-Test wie `sdk/vosauth/imports_test.go` stellt sicher, dass das Paket nur die Standardbibliothek nutzt.
2. **`CallGuard` mit dynamischem Issuer** (`sdk/vosauth/call.go`):
   - Neues Feld `IssuerFrom interface{ Get(context.Context) (string, error) }`, das `*Issuer` erfüllt. Es muss genau eines von `Issuer` und `IssuerFrom` gesetzt sein, sonst wird alles abgelehnt. Gibt `Get` einen Fehler zurück, folgt `Reject`.
   - Optionales Feld `Refused func(*http.Request)`, aufgerufen vor `Reject`. Darüber protokolliert Chat weiterhin nur den Pfad.
   - Chat `internal/vos.Handler` nutzt den Guard statt des eigenen `verify`. Verhalten und Logzeile bleiben gleich.
   - `TestCallGuard` wird tabellengetrieben erweitert: dynamisch gültig, Fehler bei `Get`, beide Felder gesetzt, keines gesetzt.
3. **Konformtest Token-Prüfung** (`sdk/vosconform/conformtest`):
   - Neues optionales Feld `Options.Raw func(method, target, authorization string) *http.Response`. Ist es gesetzt, prüft `Run` `GET /vos/health`, `/vos/records`, `/vos/export?subject=<Subject>` und `POST /vos/erase?subject=<Subject>` zweimal: ohne `Authorization` und mit `Bearer` und einem syntaktisch gültigen, aber falsch signierten Token.
   - Erwartet werden jeweils 401, `WWW-Authenticate: Bearer` und genau `vosauth.RejectBody` als Body. Danach hat der Export des Subjects weiterhin Daten, das abgelehnte Erase hat also nichts gelöscht.
   - Chat- und Imkerei-Tests setzen `Raw`.
4. **Imkerei Leaflet-Wächter**: neuer Test `web/imkerei/src/leaflet-private.test.ts`.
   - Prüft gegen das echte `leaflet`: `L.version === '1.9.4'`, `package.json` pinnt genau `1.9.4`, `L.GridLayer.prototype._removeTile` und `L.TileLayer.prototype._abortLoading` sind Funktionen.
   - Die Fehlermeldung verweist auf `cspTileLayer` in `components/map-surface.tsx`. Der Kommentar dort nennt den Test.
5. **Chat Hinweiszeile** (`web/chat/src/components/composer.tsx`): Unter dem Feld steht höchstens eine Datei-Zeile.
   - Gibt es gescheiterte Dateien, erscheint der Text `files.failed`/`files.failedRetry`, denn Senden ist dann ohnehin gesperrt. Sonst erscheint während des Hochladens `files.wait`. Den Fortschritt zeigen weiterhin die Chips.
   - `aria-describedby` verweist nur auf die sichtbare Zeile. Es gibt keine neuen i18n-Schlüssel.
6. **Chat Store-Test `send()`** (neu in `web/chat/src/files.test.tsx` oder eigener Datei, direkt am Store): Mit einer Datei im Status `error` liefert `send` `'failed_files'`, mit `queued`/`uploading` liefert es `'uploading'`. In beiden Fällen gibt es keinen `POST …/messages`, und Entwurf und Dateien bleiben erhalten.

## Nicht im Umfang
- Bildvorschau vor dem Senden, Drag & Drop, EXIF-Entfernung, Grenzen in der Verwaltung, Verschlüsselung im Ruhezustand (Chat)
- Abnahme mit echtem OSM-Host, Beobachtung der OSM-Kachel-Policy (bleibt Hinweis im Backlog)
- Umbau von Fakecore über Schlüssel und Signatur hinaus; Änderungen am Kern

## Akzeptanzkriterien
1. `./scripts/check` ist grün. `sdk/vosauth/keys_test.go` und `modules/imkerei/internal/vostest/` gibt es nicht mehr, und kein Code außer `vosauthtest` erzeugt selbst ES256-Testschlüssel oder JWKS.
2. Der Wächter-Test schlägt fehl, wenn man testweise `vosauthtest` aus `modules/chat/cmd/vos-chat/main.go` importiert oder die Zeile aus einer `Dockerfile.dockerignore` entfernt.
3. `go list -deps ./modules/chat/cmd/vos-chat ./modules/imkerei/cmd/...` enthält weder `vosauthtest` noch `fakecore`.
4. `TestCallGuard` deckt die Fälle fester Issuer, dynamischer Issuer, `Get`-Fehler, beide gesetzt und keiner gesetzt ab. Chat `vos_test.go` besteht unverändert: Ablehnung ergibt 401, und die Logzeile enthält nur den Pfad.
5. `conformtest.Run` mit `Raw` besteht für Chat und Imkerei. Ein Test in `conformtest_test.go` mit einem Modul, das ohne Token antwortet, schlägt erwartungsgemäß fehl.
6. Der Leaflet-Wächter wird rot, wenn in einem Test-Double `_abortLoading` fehlt oder die Version abweicht (am Test selbst gezeigt oder per manuellem Gegenversuch belegt).
7. Composer-Test: Eine Datei lädt und eine ist gescheitert. Dann gibt es genau ein `p` mit `data-failed` und kein Element `…-wait`, und `aria-describedby` enthält nur `…-failed`. Nach Entfernen der gescheiterten Datei erscheint `…-wait`.
8. Der Store-Test aus Umfang 6 ist grün.

## Sicherheit & Datenschutz
- Testschlüssel und Fakecore dürfen nie in ein Produktionsprogramm oder einen Image-Build-Kontext gelangen. Das sichern Kriterium 2 und 3.
- `CallGuard` bleibt standardmäßig geschlossen: Fehlende Schlüssel, ein fehlender oder unklarer Issuer oder ein `Get`-Fehler führen zur Ablehnung, bevor Daten berührt werden. `Refused` bekommt nur den Request. Protokolliert wird nie Token, Query oder Grund.
- Der Konformtest stellt sicher, dass `/vos/erase` ohne gültiges Token nichts löscht.
- Keine neuen personenbezogenen Daten, keine neuen Abhängigkeiten. Module importieren weiterhin nur `sdk/`.

## Bedienung
Nur Chat: eine statt zwei Hinweiszeilen, keine neuen Texte. Der Assistent ist nicht betroffen.

## Später
- Chat: Bildvorschau und Drag & Drop, EXIF im Browser entfernen, `VOS_CHAT_MAX_FILE_MB`/`VOS_CHAT_QUOTA_MB` in der Verwaltung, Dateien im Ruhezustand verschlüsseln
- Imkerei: Abnahme mit echtem OSM-Host (verständlicher Hostname im Hinweis), OSM-Kachel-Policy bei mehreren Vereinen beobachten
- Fakecore als allgemeine Kern-Attrappe nach `sdk/` heben, falls ein drittes Modul sie braucht
