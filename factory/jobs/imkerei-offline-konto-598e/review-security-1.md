# Security-Review Runde 1

Umfang: `git diff main...HEAD` in `.worktrees/imkerei-offline-konto-598e` (Commit d16666f) mit spec.md und build.md, dazu review-security-2 von imkerei-offline-dda3. `go test ./modules/imkerei/internal/api/` ist grün, `vitest run src/offline.test.tsx` ebenfalls (42 Tests).

## Befunde
Keine.

## Ohne Befund geprüft
- **Restfenster aus dda3/Befund 1 ist geschlossen:** Der Standard-Sender in `sync.ts` schickt das Konto, das der Tab gebunden hat. Er liest es je Eintrag neu (`const bound = account`) und sendet nichts, wenn es `null` ist. Der Fall: Tab 1 hat A gebunden, B meldet sich an, `visibilitychange` startet den Abgleich vor `/api/me`. Dann geht der Befehl mit `X-Imkerei-Account` = Hash(A) und dem Cookie von B hinaus. `apiWith` antwortet `412`, bevor der Handler läuft, und es entsteht keine Durchsicht. Der Eintrag bleibt `waiting`, `attempts` und `nextTryAt` bleiben unverändert, und der Lauf bricht ab. Diese Prüfung hängt nicht von Web Locks ab. Auch ohne Sperre, oder wenn `bindAccount` zwischen Prüfung und Senden leert, lehnt der Server ab.
- **dda3/Befund 2 ist behoben:** `useMe` ruft `accountUnbound()`, wenn `bindAccount` `false` liefert. `run()` bricht dann bei `bound === null` ab, auch bei `force`. Ein Test deckt das ab, und laut build.md scheitert er, wenn man den Aufruf entfernt.
- **Reihenfolge in `apiWith`:** zuerst 503 (nicht eingerichtet), dann Sitzung (401), dann Origin bei schreibenden Methoden (403), dann Konto (412), dann Recht (403), dann Content-Type (415) und `MaxBytesReader`. Das entspricht der Spec. Ohne Sitzung gibt die 412-Antwort nichts preis, weil der Hash erst nach der Sitzung verglichen wird. Ein fremder Origin kann die 412 nicht als Orakel nutzen, weil die Origin-Prüfung vorher läuft. Bei GET ohne Origin-Prüfung erfährt nur die eigene Sitzung, ob ein Hash passt, und ihr eigener Hash steht ohnehin in `/api/me`.
- **Header-Varianten:** Go normalisiert den Namen, deshalb ist die Schreibweise egal. Fehlt der Header (`Values` leer), ändert sich nichts. Ein leerer Wert, mehrere Header-Zeilen oder ein Wert mit Komma (dann ein einzelner Wert „a, b“) führen zu 412. Verglichen wird mit `subtle.ConstantTimeCompare` gegen `offlineAccount(sess.Sub)`. Das Subject selbst als Wert passt nicht, das ist getestet.
- **Normale Anfragen ohne Header:** `submit` setzt den Header nur, wenn `account` angegeben ist. Außer `sync.ts` übergibt keine Stelle `account`, das ergab eine Suche nach `ACCOUNT_HEADER`. Formulare und Online-Speichern laufen also wie bisher. Die Go-Tabelle prüft ohne Header `POST`/`PATCH /api/inspections`, `POST /api/quick-checks` und `GET /api/apiaries`. `request` fügt die Header nur hinzu, `Content-Type` und `Accept` bleiben erhalten.
- **Logs und Fehlermeldung:** `logged` schreibt nur Methode, Routenmuster, Status und Dauer. Die 412-Antwort enthält nur den festen Code `offline_account_mismatch`. Ein Test stellt sicher, dass weder der Hash noch das Subject im Log stehen. Im Client gibt es keine neuen `console.*`-Aufrufe.
- **CORS/CSRF:** Es bleibt bei Anfragen an denselben Ursprung (`credentials: 'same-origin'`), und `SameOrigin` ist unverändert. Ein eigener Header macht Anfragen von fremden Seiten nur schwerer, nicht leichter.
- **DSGVO:** Es gibt keine neue Datenart. Der Hash steht schon in IndexedDB und in `/api/me`, nie das `sub`. `/vos/records`, `/vos/export` und `/vos/erase` sind unverändert. Dass die Einträge von A beim späteren Binden von B gelöscht werden, ist bekannt und steht in der README unter „Restrisiko“. Für die Vertraulichkeit ist das unkritisch.
- **Modulgrenzen und Lieferkette:** Geändert sind nur `modules/imkerei` und `web/imkerei`. Neu ist nur `crypto/subtle` aus der Standardbibliothek, eine neue Abhängigkeit gibt es nicht.
- **Rechte:** Die Kontoprüfung kommt zur Rechteprüfung hinzu und ersetzt sie nicht. `sess.Has(right)` läuft unverändert danach.

Urteil: OK
