# Kern: kleine Folgen aus stand-datei, ingress-uploads-sse und chat-gruppen-rollen

## Ziel
Drei kleine Befunde aus Reviews: Die Hilfe von `vos` ist ungleichmäßig umbrochen, und `vos stand show` sagt bei 403 nicht, welche Rechte fehlen. Abgewiesene Anfragen am Ingress können das Journal fluten und dadurch andere Logs verdrängen. `memberdir` und `roledir` enthalten denselben kopierten Auth-/ETag-Code. Danach ist die Hilfe einheitlich, die Fehlermeldung hilft beim Beheben, das Log bleibt unter Last lesbar und der Code liegt nur noch an einer Stelle.

## Umfang
**Teil 1 – CLI (`core/cmd/vos`)**
- `usage` in `main.go`: Die Zeile aus dem Review (`(vereinos/session.json) … need a`) ist schon umbrochen. Heute hat nur noch `vos members add --given-name …` mehr als 80 Zeichen (81). Diese Zeile so umbrechen wie die übrigen Einträge mit Fortsetzungszeile (vgl. `vos import members`). Neuer Test: Keine Zeile von `usage` ist länger als 80 Zeichen.
- 403 bei `vos stand show`: `describe()` kann das **nicht allgemein**. Der Kern antwortet bei 403 nur mit `{"error":"forbidden"}` und nennt das fehlende Recht nicht. Der Kern soll das auch nicht anfangen, denn das würde jeden 403-Handler ändern. Deshalb wie bei `errLeaveForbidden` in `members.go`: `standShow` übersetzt `isAPIError(err, 403, "forbidden")` in einen eigenen Fehler `errStandForbidden`, etwa „not allowed: vos stand show needs the rights core.system.read and core.roles.read; ask an administrator for the missing one“. `reauth_required`/`forbidden_origin` und alle anderen Befehle behalten ihre Meldung aus `describe()`.
- `docs/cli.md` und `docs/stand.md`: kurz ergänzen, dass die 403-Meldung von `vos stand show` die beiden Rechte nennt.

**Teil 2 – Ingress (`core/internal/ingress`)**
- Gedrosseltes Warn-Log für Abweisungen in `proxy.go` (heute Zeile ~389 `active_limit`, ~711 `stream_limit`). Je `module` und Grund ein kleiner Zähler (z. B. Typ `refusalLog` mit `last atomic.Int64` als Unix-Nanosekunden und `count atomic.Int64`), zwei Felder am `module`.
- Regel: Jede Abweisung erhöht den Zähler. Liegt die letzte Zeile mindestens 10 s zurück (oder gab es noch keine), gewinnt genau ein Aufrufer per CompareAndSwap auf `last`. Er schreibt die Zeile mit `refused=<n>`, also allen Abweisungen seit der letzten Zeile einschließlich der aktuellen, und setzt den Zähler um n zurück (`Add(-n)`, damit gleichzeitige Abweisungen nicht verloren gehen).
- Meldung und Felder bleiben: `ingress: request to a module refused`, `module`, `reason`, `status`, dazu neu `refused`. Die erste Abweisung wird sofort geloggt (`refused=1`).
- Uhr injizierbar (`now func() time.Time` am Proxy oder `module`, in Produktion `time.Now`), damit Tests keine 10 s schlafen.
- Annahme: Wird ein Modul neu aufgebaut (neuer `module`), beginnt die Drosselung von vorn. Das ist so gewollt. Abweisungen, die nach der letzten Zeile noch gezählt, aber nie ausgegeben wurden, gehen verloren. Kein Timer und keine Goroutine.
- `docs/ingress.md`: In der Tabelle und unter „Zeitlimits und Störungen“ ergänzen, dass höchstens eine Zeile je Modul und Grund alle 10 s erscheint, mit `refused=<n>`.

**Teil 3 – Gemeinsamer Code für Modul-Verzeichnisse**
- Neues internes Paket `core/internal/moduledir` mit:
  - `Clients`-Interface (bisher in beiden Paketen gleich). `memberdir.Clients`/`roledir.Clients` werden Typ-Aliase darauf, damit `core/cmd/vos-core/*_wiring.go` unverändert bleibt.
  - `Authorize(w, r, clients, log, name string, perm string) (oidc.Client, bool)`: Pfad-unabhängige Schritte von `ServeHTTP`, nämlich Rückkanal-Prüfung (404), Methode (405 mit `Allow`), Basic-Auth/`VerifyClient` (401 mit `WWW-Authenticate` bzw. 500), Recht (403) und Query (400). Bei `false` ist die Antwort geschrieben. `name` (`memberdir`/`roledir`) steht vorn in den Log-Meldungen, damit sie Wort für Wort gleich bleiben.
  - `WriteJSON(w, r, body) int`: ETag (SHA-256, 16 Byte, base64url), `Cache-Control: private, no-cache`, `If-None-Match` (304), `Content-Type`/`Content-Length`, HEAD ohne Body. Gibt den Status für das Debug-Log des Aufrufers zurück.
  - `WriteError`, `noneMatch` und `clientForLog` ziehen ebenfalls hierher um.
- Die Pfadprüfung (`r.URL.Path != Path` → 404), `Cache-Control: no-store` am Anfang, `list()` und das Debug-Log `served` mit eigenen Feldern bleiben in den beiden Paketen.
- Tests für `noneMatch`/`clientForLog` ziehen mit um. Die bestehenden Handler-Tests in `memberdir_test.go`/`roledir_test.go` bleiben unverändert und grün.

## Nicht im Umfang
- Fehlende Rechte allgemein in 403-Antworten des Kerns oder in `describe()` nennen.
- Lange Go-Codezeilen in `main.go` (z. B. `var commands`, Zeile 104). Es geht nur um den Hilfetext.
- Andere Warn-Logs drosseln (Breaker, `request to a module failed`).
- Alles in `modules/chat`, `web/chat`, `core/cmd/vos-testcore` (paralleler Job). Keine Migration, keine neue Abhängigkeit.

## Akzeptanzkriterien
1. Test in `core/cmd/vos`: Jede Zeile von `usage` hat höchstens 80 Zeichen (in Runen gezählt). Die bestehenden Tests zur Hilfe sind grün.
2. Test: `vos stand show` gegen einen Testserver, der `403 {"error":"forbidden"}` liefert, endet mit Exit 1. Auf stderr stehen `core.system.read` und `core.roles.read`.
3. Test: Bei `403 reauth_required` läuft `vos stand show` weiter über den bestehenden Reauth-Pfad. Ein 403 bei einem anderen Befehl (z. B. `vos roles list`) zeigt weiter die bisherige allgemeine Meldung.
4. Test in `ingress` mit fester Uhr: 1000 Abweisungen `active_limit` für ein Modul innerhalb von 10 s ergeben genau eine Warn-Zeile mit `refused=1`. Nach dem Vorstellen der Uhr um 10 s ergibt die nächste Abweisung eine Zeile mit `refused=1000`.
5. Test: `active_limit` und `stream_limit` sowie zwei verschiedene Module werden getrennt gedrosselt, jede Kombination bekommt ihre erste Zeile sofort.
6. Test mit `-race`: Gleichzeitige Abweisungen aus vielen Goroutinen verlieren keine Zählung. Die Summe aller `refused`-Werte plus der Reststand des Zählers ergibt die Zahl der Abweisungen.
7. `TestActiveLimits` und die Stream-Tests bleiben grün. 503-Antwort, `Retry-After` und Breaker-Neutralität sind unverändert.
8. `memberdir.go` und `roledir.go` enthalten kein eigenes `noneMatch`, `clientForLog`, `writeError` und keine eigene Auth-/ETag-Logik mehr. `grep -n "sha256\|BasicCredentials" core/internal/memberdir core/internal/roledir` findet nichts.
9. `memberdir_test.go`, `roledir_test.go` und `core/cmd/vos-core/*dir_wiring_test.go` laufen unverändert grün. Statuscodes, Header, Bodys und Log-Meldungen sind gleich wie vorher.
10. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Teil 1: Die Meldung nennt nur Rechte, die schon in der öffentlichen Hilfe und Doku stehen. Der Kern gibt nichts Neues preis.
- Teil 2: Die Drosselung beseitigt die Log-Flut (journald-Ratenlimit verwirft sonst alle Kern-Logs). Ins Log kommt nur eine Zahl dazu, keine Pfade, Adressen oder Cookies. Der Speicher ist fest: zwei Zähler je Modul, keine Map je Client.
- Teil 3: Reiner Umbau. Die Reihenfolge Rückkanal → Methode → Client → Recht → Query bleibt erhalten (404 vor 401, damit Fremde den Endpunkt nicht sehen). Logs nennen weiter nie Subjekt, Name, Konto- oder Rollen-ID. `moduledir` ist Kern-intern und für Module nicht importierbar.

## Später
- Fehlende Rechte maschinenlesbar in 403-Antworten des Kerns (z. B. `"needs": [...]`), wenn mehrere Befehle das brauchen. Dann wird `errStandForbidden` durch eine allgemeine Lösung in `describe()` ersetzt.
- Dieselbe Drosselung für `request to a module failed` und weitere Pfade, die Fremde auslösen können.
