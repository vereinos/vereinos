# Security-Review Runde 3
## Befunde
Keine.

## Ohne Befund geprüft
- review-security-2 #1 (Update ungeschützt) behoben: Das Update läuft jetzt wie die Installation in `( set -e … )`, in einem frischen Ordner `mkdir vereinos-$v` (ohne `-p`, ein vorhandener Ordner beendet den Block), alle `curl` mit `-f`, dann `ssh-keygen -Y verify` und `grep "  $deb\$" SHA256SUMS | sha256sum -c -` vor `sudo apt-get install ./$deb`. `--ignore-missing` ist aus beiden Nutzerpfaden entfernt.
- Fall a (alte, echt signierte `SHA256SUMS` plus ausgetauschtes neues Paket): Die verlangte Zeile enthält Version und Architektur im Dateinamen. Fehlt sie, bekommt `sha256sum -c -` eine leere Eingabe und endet mit Exit 1 („keine korrekt formatierte Prüfsummenzeile“, lokal nachgeprüft). In der Pipeline zählt unter `set -e` der Exit von `sha256sum`, also endet der Block vor `apt-get`. Damit ist auch das Unterschieben eines alten Pakets unter neuem Namen abgedeckt (Hash passt nicht).
- Fall b (Altbestand bei gescheitertem Download): Der frische Ordner verhindert, dass alte `SHA256SUMS`/`.sig` oder ein altes Paket mitgeprüft werden. Die Doku sagt beim Fehler `File exists`, dass der Ordner zu löschen ist, und zwar mit Versionsangabe, nicht mit Platzhalter-Globbing.
- Installation: zusätzlich je eine Zeile für `install.sh` und das Paket, `install.sh` verlangt die Paketzeile weiterhin selbst. `allowed_signers` kommt weiter vom Git-Tag `raw/tag/v$v`.
- `grep`-Muster: Der Punkt im Dateinamen ist ein Regex-Joker und das Muster ist nach links nicht verankert. Für einen Missbrauch müsste `SHA256SUMS` passende Zeilen enthalten, und die Datei ist vorher signaturgeprüft. Daraus ergibt sich kein konkreter Fehlerfall.
- `packaging/guide_test.go` (`TestInstallGuide`): Der Test liest beide `sh`-Blöcke direkt aus `docs/installation.md`, die Prüfung bleibt also an die Anleitung gebunden. `curl`/`sudo` sind Stubs vorn in `PATH`, `sudo` protokolliert nur. Es gibt nur Wegwerf-Schlüssel in `t.TempDir()`, `HOME` ist temporär, `SSH_AUTH_SOCK` leer, kein Netz und kein Zugriff auf `~/.ssh`. Die Fälle decken beide Review-Fälle ab, außerdem fehlende Zeile, fremden Schlüssel, fehlende `.sig`/`SHA256SUMS`/`allowed_signers`. In jedem Fall muss die Shell offen bleiben. Lokal mit dem vorhandenen Testbinary (`.cache/packaging.test`, `VOS_TEST_RELEASE_SIGN=1`, `^(TestReleaseSign|TestInstallGuide)$`) ausgeführt: PASS.
- `scripts/check`: Der Host-Schritt führt beide Tests aus. Er nutzt weiter kein neues Image und kein Netz.
- `signing_test.go`: Die Werkzeugprüfung steckt jetzt in `needTools` und verhält sich wie vorher, mit Fehler statt Skip bei `VOS_TEST_RELEASE_SIGN`.
- `docs/abnahme-debian-vm.md` mit `--ignore-missing` ist kein Nutzerpfad, dort verlangt `install.sh` die Paketzeile. Das passt.
- Lieferkette: keine neue Abhängigkeit (nur Standardbibliothek). DSGVO: keine personenbezogenen Daten berührt. Den privaten Release-Schlüssel habe ich nicht gelesen.

Urteil: OK
