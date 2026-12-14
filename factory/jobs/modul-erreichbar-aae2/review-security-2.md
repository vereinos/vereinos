# Security-Review Runde 2
## Befunde
1. [niedrig] core/internal/modules/manage.go:233-241 (dazu :390-391) – Ein veralteter Eintrag in `pending` mit `rekeyed: true` löscht den Client eines späteren Auftrags. Seit Runde 2 ruft `cleanUpFailedInstall` bei `rekeyed` `Unregister` auf, ohne vorher irgendetwas zu prüfen. `Unregister` (modules_wiring.go:146) löscht dabei den Client der Modul-ID, ganz gleich, welches Secret er hat. Ein konkreter Ablauf:
   - Auftrag 1 (Install oder „Einrichten“) scheitert, und niemand ruft danach `GET …/jobs` auf (Tab geschlossen, zweites Konto, API).
   - Eine noch offene Seite oder ein anderes Konto startet Auftrag 2 für dasselbe Modul. `Register` speichert dabei Secret S2.
   - Der nächste Abruf von `GET …/jobs` (die Oberfläche fragt ab, während Auftrag 2 läuft) meldet Auftrag 1 als `failed`. Daraufhin entfernt der Kern Client, Upstream und Adresse, die zu Auftrag 2 gehören.
   - Auftrag 2 läuft mit S2 durch, aber die Karte zeigt „Anmeldung nicht eingerichtet“.

   Dabei entsteht kein Zugriff: Der Fehler schließt, ist protokolliert (`oidc.client_remove`, `system/modules`) und lässt sich mit „Einrichten“ beheben. Deshalb nur „niedrig“. In Runde 1 gab es dasselbe Fenster schon, wenn das Modul beim Abruf noch nicht in `Modules` stand. → Abhilfe: In `start` nach erfolgreichem `Register` (oder schon bei jedem neuen Auftrag) für alle älteren `pending`-Einträge desselben Moduls das Aufräumen abschalten, z. B. per Feld `superseded` oder indem `rekeyed=false` gesetzt wird und die `Modules`-Prüfung entfällt. Alternativ prüft `cleanUpFailedInstall`, ob es zu dem Modul einen neueren Auftrag dieses Kerns gibt. Dazu einen Test: Auftrag 1 scheitert unbemerkt, Auftrag 2 wird gestartet, `GET …/jobs`. Danach muss der Client von Auftrag 2 noch da sein.

## Ohne Befund geprüft
- **Host-Prüfung `fromCore` (serve.go:224, :276-280):**
  - Die Prüfung läuft nach der Peer-Prüfung und vor jedem Routing. Sie gilt damit für alle Pfade und Methoden, auch für `GET /v1/modules`, `/v1/catalog/{id}` und 404-Pfade.
  - Sie schließt in jedem Grenzfall:
    - Der Vergleich `r.Host == "supervisor"` ist exakt. `Supervisor`, `SUPERVISOR`, `supervisor:80` und `supervisor.` ergeben `403`.
    - Fehlt der Host (HTTP/1.0 ohne Host), ist `r.Host` leer, also ebenfalls `403`. HTTP/1.1 ohne Host lehnt `net/http` schon mit `400` ab.
    - Bei der absoluten Form nimmt `net/http` den Host aus der URI, das ändert nichts am exakten Vergleich. Der Transport des Ingress sendet ohnehin nur die Pfadform. Bei Unix-Upstreams ist `URL.Host` dort `localhost`.
    - Der Server spricht kein h2c.
  - Die Header-Prüfung ist unabhängig vom Host belastbar:
    - `rewrite` (proxy.go:479-500) löscht alle `X-Forwarded-*`, `Forwarded` und `X-Real-Ip` und setzt `X-Forwarded-Proto` und `X-Forwarded-Host` danach immer.
    - Ein Besucher kann sie nicht über `Connection: X-Forwarded-Proto` entfernen lassen, denn `ReverseProxy` entfernt Hop-by-Hop-Header vor `Rewrite`.
    - Als `Host` setzt der Ingress den kleingeschriebenen Host des Besuchers, der zu einer Route passen muss. Modul-Hosts haben die Form `<id>-<8>.<issuer-host>`, sind also nie `supervisor`.
    - `Forwarded` nach RFC 7239 muss nicht eigens geprüft werden, weil der Ingress es nie weitergibt und die beiden X-Header immer setzt.
    - Die Prüfung erkennt die Header schon am Vorhandensein, auch leer. Das ist getestet.
  - Was der Kern sonst über den Modul-Socket schickt, nutzt feste Pfade unter `/vos/…`. Beim Supervisor ergäbe das nur `404`, nie einen Auftrag.
  - Die Log-Zeile bei Ablehnung nennt weder Host noch Header, enthält also keine personenbezogenen Daten.
  - Andere Aufrufer des Sockets im Repo nutzen alle `http://supervisor/…`: `modules/client.go`, `modules/jobs.go`, die Doku (`supervisor.md`, `installation.md`) und die Paketskripte (nur `config set`).
  - `TestServeRefusesIngressRequests` prüft: kein Auftrag, kein Docker-Aufruf.
- **Aufräumen nach neuem Secret:**
  - `rekeyed` wird nur gesetzt, wenn `Register` gelungen ist. Bei `sign_in_failed`, ohne Sign-in und beim gescheiterten `Register` bleibt das alte Verhalten.
  - Nach einem gescheiterten Auftrag gibt es keinen Client mehr, dessen Secret dem Modul fehlen könnte. Der Zustand ist geschlossen und in der Übersicht als `managed`, `sign_in: false`, ohne `url` sichtbar, „Einrichten“ legt neu an.
  - Ein Restsecret in `secrets/<id>/oidc_client_secret` ist ohne Client wertlos und wird bei `remove` gelöscht.
  - Das Prüfprotokoll stimmt: `oidc.client_remove` mit Akteur `system/modules` sowie `job` und `requested_by`, genau einmal, weil `pending.take` den Eintrag entnimmt. Kein Eintrag enthält das Secret.
- **Log-Hinweis:** `vos-core oidc-client remove <id>` steht nur noch beim CLI-Befehl `remove` (stdout und slog) und nur nach erfolgreichem `removeModule`. `serve` schreibt ihn nicht mehr, das ist getestet. Die Zeile enthält keine Geheimnisse und keine personenbezogenen Daten.
- **Doku:** Sie beschreibt Host-Prüfung, Teilzustand und curl-Beispiele zutreffend. Das TOCTOU-Restrisiko aus Runde 1 ist in `supervisor.md` benannt. Mit der Host- und Header-Prüfung kann es keinen Auftrag mehr auslösen.
- **Lieferkette:** Es gibt keine neue Abhängigkeit.
- **Tests:** `go test -short -count=1` für `supervisor`, `modules`, `ingress` und `cmd/vos-core` ist grün (golang:1-alpine). Der Worktree ist unverändert.

Urteil: OK
