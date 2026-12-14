# Security-Review Runde 3
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 2 (chunked): Im nginx-Snippet (install.sh:447-448) und in der Doku (docs/installation.md:210-211) steht `proxy_http_version 1.1;` jetzt im selben `location /` wie `proxy_request_buffering off;`. Damit ist die Bedingung aus der nginx-Doku erfüllt, und nginx reicht auch Bodies mit `Transfer-Encoding: chunked` beim Eintreffen an den Kern weiter, statt sie nach `/var/lib/nginx/body` zu schreiben. Der Kern bricht dann an seiner eigenen Grenze ab, `client_max_body_size 0` ist dadurch unkritisch. Mit HTTP/1.1 schickt nginx ohne eigenes `Connection`-Header weiter `Connection: close`. Das ist unschädlich, auch für Event-Streams (`proxy_buffering off` bleibt). Der Satz in Z. 244 nennt beide Direktiven und den chunked-Fall richtig. Der Test prüft die beiden Zeilen direkt hintereinander.
- Befund 2 aus Runde 2 (Testkonto): Skript (install.sh:615-620) und Doku (Z. 162) verlangen ein langes Passwort (mindestens 16 Zeichen), nennen den Internet-Bezug und raten zum Entfernen nach dem Test. `userdel -r verein` entfernt wie `deluser --remove-home` auch den Heimordner. `adduser` gibt dem Konto keine sudo-Gruppe, und der Einmal-Code bleibt für `verein` unlesbar. Doku und Skript nennen denselben Befehl.
- Befund 3 aus Runde 2 (Aussagen zu 2026.12.4): Ich habe `git show v2026.12.4:packaging/install.sh` gegengelesen. Z. 107 meldet `port $port is in use`, also 80 oder 443, und das steht jetzt so im Kasten und in der Fehlersuche. DNS-Einträge werden in 2026.12.4 nur ausgegeben (Z. 194-203). Ablaufpunkt 3 kennzeichnet die Prüfung als Teil des nächsten Release.
- Neuer Block 2 in docs/installation.md:
  - Bei unverändertem Platzhalter bricht `case $domain in DEINE-DOMAIN.TLD) … exit 2` als erste Zeile nach `set -e` in der Subshell ab, also vor `mkdir`, Downloads und `install.sh`. Der Test in guide_test.go führt diesen Fall aus.
  - Leere Domain (`domain=`): `--domain ""` ergibt in 2026.12.4 `domain=""` (Z. 49), danach greift `[ -n "$domain" ]` nirgends (Z. 111, 172, 194). Das ist der dokumentierte Lauf ohne Domain mit dem Hinweis auf den Tunnel. `[ $# -ge 2 ]` ist auch mit leerem Argument erfüllt.
  - Injektion: `"$domain"` ist gequotet und wird von der eigenen Shell vor `sudo` als ein einziges Argument übergeben. Ein Wert mit Leerzeichen, `;`, `$(…)` oder führendem `-` erreicht `install.sh` als ein Wort und scheitert dort an der Hostname-Regex (Z. 114) mit `fail`, bevor irgendetwas geändert wird. `case $domain in` ohne Anführungszeichen ist in `case` keine Wortaufteilung und deshalb unkritisch. Die Variable setzt die Person auf ihrem eigenen Server selbst, es gibt also keine Grenze zu einem Angreifer. Eine fehlerhafte Zuweisung wie `domain=a b` würde höchstens den eigenen Befehl `b` ausführen und ist kein Angriffsweg.
  - `v=2026.12.4` ist fest gesetzt, das Paar aus Signatur und Prüfsumme bleibt unverändert, und `install.sh` startet weiter nur nach bestandener Prüfung.
- Der Hinweis „per SSH vom eigenen Rechner einfügen“ ist nur Text und rät nicht zu unsicheren Optionen.
- Lieferkette: keine neuen Abhängigkeiten. `./scripts/go-run go test ./packaging` ist grün.

Urteil: OK
