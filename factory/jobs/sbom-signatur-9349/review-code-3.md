# Code-Review Runde 3
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); laut build.md Runde 3 grün, inkl. `TestInstallGuide` einzeln mit `-test.v` (18/18 Unterfälle PASS) und Gegenprobe (Revert auf `--ignore-missing` macht den Test rot).

## Befunde
Keine.

## Geprüft
- **Befund review-security-2 #1 behoben:** `docs/installation.md` nutzt für Installation und Update jetzt denselben Ablauf: frischer Ordner je Version (`mkdir vereinos-$v`, scheitert mit `File exists` bei Altbestand statt ihn mitzuprüfen), `( set -e … )`, `curl -f`, `ssh-keygen -Y verify`, danach je Datei `grep "  <datei>\$" SHA256SUMS | sha256sum -c -` statt `--ignore-missing`. Verifiziert, dass eine leere `grep`-Ausgabe an `sha256sum -c -` tatsächlich mit Exit 1 scheitert (`keine korrekt formatierte Prüfsummenzeile gefunden`), nicht nur mit leerer, erfolgreicher Prüfung – lokal nachvollzogen. Damit sind beide im Review genannten Angriffsfälle (a: alte signierte `SHA256SUMS` + ausgetauschtes Paket; b: liegengebliebene Dateien eines gescheiterten Versuchs) geschlossen: (a) durch die Pflichtzeile je Dateiname inkl. Version, (b) durch den frischen, bei Kollision verweigerten Ordner.
- **Test `packaging/guide_test.go` (neu):** Extrahiert beide `sh`-Blöcke direkt aus `docs/installation.md` (kein dupliziertes Skript, testet also exakt den Text, den Admins kopieren) und führt sie mit echtem `ssh-keygen`/`sha256sum`/`grep`, aber gestubbtem `curl`/`sudo` aus. Deckt alle relevanten Fälle ab: korrekte Installation/Update, geändertes Paket, Fall a (alte echte Signatur + neues Paket), fehlende Paketzeile, fremder Schlüssel, fehlende Signatur, fehlende `SHA256SUMS`, fehlende `allowed_signers`, Fall b (Ordner existiert schon mit Altbestand). Prüft pro Fall sowohl, dass bei Misserfolg nichts installiert wird, als auch bei Erfolg den genauen `sudo`-Aufruf, dass `allowed_signers` vom Git-Tag geladen wurde und dass das Paket im Versionsordner liegt. Die Shell bleibt in jedem Fall offen (`shell-still-open` am Ende), wie von der Doku versprochen.
- **Ressourcen/Stabilität:** `needTools` bricht in `scripts/check` auf dem Host hart ab, wenn ein Werkzeug fehlt (`VOS_TEST_RELEASE_SIGN=1`), überspringt sonst (z. B. im Go-Alpine-Image ohne `ssh-keygen`/`grep`) – kein Netzzugriff, nur Wegwerfschlüssel in `t.TempDir()`. Keine Schleifen mit Polling, keine unbegrenzten Ressourcen.
- **Einfachheit:** Keine neue Abhängigkeit (nur Standardbibliothek: `crypto/sha256`, `os/exec`, `regexp`, `slices`). `needTools` aus `signing_test.go` wiederverwendet statt dupliziert.
- **Private Schlüssel:** `~/.ssh/vereinos-release` wurde nicht gelesen, nur der öffentliche Schlüssel über `packaging/allowed_signers` referenziert.
- **Konventionen:** Englische Identifier/Kommentare im Go-Code, deutsche Doku; Tabellen-/datengetriebener Test passend zum Stil des Repos.

Urteil: OK
