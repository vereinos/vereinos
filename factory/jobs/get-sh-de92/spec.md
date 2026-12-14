# Installation mit einem Befehl: packaging/get.sh

## Ziel
Eine Vereinsleitung ohne IT-Kenntnisse soll VereinOS installieren können, indem sie **einen** Befehl in die Debian-Shell einfügt (`curl -fsSL …/v<version>/get.sh | sudo sh -s -- --domain verein.example`). `get.sh` macht dabei dieselben Prüfungen wie der lange Block in docs/installation.md und startet erst danach `install.sh`. Der lange Block bleibt als „sicherer Weg“, und die Doku sagt ehrlich, was der kurze Weg weniger schützt.

## Umfang
- **`packaging/get.sh`** (POSIX-sh, `set -eu`, Meldungen nur Englisch wie `install.sh`, Präfix `get.sh:`). Der ganze Ablauf steht in einer Funktion `main`, die erst in der letzten Zeile aufgerufen wird: Ein abgebrochener Download per Pipe führt nichts aus.
- **Version fest eingebaut:** Im Repository steht genau eine Zeile `VOS_VERSION=@VERSION@`. `scripts/release` ersetzt sie beim Bau (`sed`, danach Prüfung: genau eine Zeile ersetzt, kein `@VERSION@` mehr übrig, sonst Abbruch) und legt das Ergebnis als `dist/<v>/get.sh` (0755) ab. `get.sh` hat **keine** Option für eine andere Version, Adresse oder Schlüsseldatei. Ist `VOS_VERSION` keine Version `YYYY.M.N` (also die Vorlage aus dem Repository), endet es mit Exit 2 „not a release build of get.sh“.
- **`get.sh` steht in `SHA256SUMS`** (in der `sha256sum`-Zeile von `scripts/release`) und ist so über `SHA256SUMS.sig` signiert. `scripts/release-sign` bleibt unverändert. Wer mag, kann `get.sh` auch erst laden und wie im langen Block prüfen (Doku nennt das in einem Satz).
- **Ablauf von `get.sh`**, nichts ändert sich am System vor `install.sh`:
  1. Argumente: `--domain <d>` / `--domain=<d>`, `--yes` (wird an `install.sh` weitergegeben), `-h`. Unbekanntes → Exit 2.
  2. Prüfen: root (`id -u` = 0, sonst Hinweis auf `sudo`), Werkzeuge `curl`, `ssh-keygen` (mit `-Y`, Test wie in `release-sign`), `sha256sum`, `dpkg`, `mktemp`; Architektur `dpkg --print-architecture` ∈ {amd64, arm64}.
  3. Domain: ohne `--domain` und mit lesbarem `/dev/tty` Frage über `/dev/tty` („Domain (e.g. verein.example), empty = later“); leer = ohne Domain wie bei `install.sh`. Ohne `/dev/tty` weiter ohne Domain. Die genaue Prüfung macht `install.sh`; `get.sh` lehnt nur Werte mit Leerzeichen oder führendem `-` ab.
  4. Frischer Ordner `mktemp -d` (0700), per `trap` beim Ende immer gelöscht.
  5. Downloads mit `curl -fsSL --proto =https --tlsv1.2` von `https://codeberg.org/oerm/vereinos/releases/download/v$VOS_VERSION/`: `install.sh`, `vereinos_${v}_${arch}.deb`, `SHA256SUMS`, `SHA256SUMS.sig`; `allowed_signers` von `https://codeberg.org/oerm/vereinos/raw/tag/v$VOS_VERSION/packaging/allowed_signers`.
  6. `ssh-keygen -Y verify -f allowed_signers -I release@vereinos -n vereinos-release -s SHA256SUMS.sig < SHA256SUMS`, dann je Datei **ihre** Zeile (`grep "  <datei>$" SHA256SUMS | sha256sum -c -`) für `install.sh` und das Paket. Gibt den Fingerabdruck aus der Meldung von `ssh-keygen` aus.
  7. `sh install.sh --deb <paket> [--domain <d>] [--yes]`, mit stdin von `/dev/tty`, falls lesbar (sonst stdin `/dev/null`): Bei `curl | sh` ist stdin die Pipe, und die Docker-Frage von `install.sh` braucht ein Terminal. Exit-Code von `install.sh` wird durchgereicht.
  8. Danach, nur ohne Domain, eine Zeile: Domain später in der Verwaltung oder denselben Befehl mit `--domain` noch einmal (der `install.sh`-Hinweis nennt `install.sh`, dessen Datei dann weg ist).
- Exit-Codes wie `install.sh`: 2 Prüfung/Aufruf/Download/Signatur/Prüfsumme gescheitert („Nothing was changed.“), sonst der von `install.sh`.
- **`scripts/check`:** `packaging/get.sh` in die ShellCheck-Liste.
- **Tests** `packaging/getsh_test.go` (Go, tabellengetrieben, Muster wie `TestInstallGuide`): `get.sh` mit eingesetzter Version in ein Temp-Verzeichnis, `curlStub` aus `guide_test.go` liefert Dateien aus einem lokalen Beispiel-Release, Stubs für `id`, `dpkg`, ein Stub-`install.sh` protokolliert seine Argumente; echte Signatur mit einem im Test erzeugten Ed25519-Schlüssel (`needTools(ssh-keygen)`).
- **Doku:** docs/installation.md neuer Abschnitt „Kurzer Weg“ direkt nach „Voraussetzungen“ (Befehl mit `<version>`-Platzhalter, Satz „gibt es ab dem ersten Release, das `get.sh` enthält; bis dahin den Block unter Schritt für Schritt“), „Was der kurze Weg weniger schützt“ (siehe Sicherheit), Fehlersuche um `get.sh`-Meldungen ergänzen; „Release bauen“ nennt `get.sh` in `dist/` und `SHA256SUMS`. Der Satz „Bewusst nicht `curl … | sh`“ wird zu „Der lange Weg lädt bewusst nicht per Pipe …“.

## Nicht im Umfang
- README: bleibt beim Verweis auf docs/installation.md, **kein** Einzeiler, solange kein veröffentlichtes Tag `get.sh` enthält. Umstellung beim nächsten Kern-Release (2027-H1) als eigene Backlog-Zeile.
- Änderungen an `install.sh`, am Kern, an `scripts/release-sign`; kein Bau eines neuen Release in diesem Job.
- Updates per `get.sh` (bleibt „Update“ bzw. automatisch mit Rückweg); keine Hilfeseite (es gibt keine zur Installation).

## Akzeptanzkriterien
1. `shellcheck` und `sh -n` für `packaging/get.sh` laufen in `./scripts/check` grün.
2. Test „ok“: Stub-`install.sh` wird genau einmal mit `--deb vereinos_<v>_amd64.deb --domain verein.example` aufgerufen; mit `dpkg`-Stub `arm64` das arm64-Paket; der Temp-Ordner ist danach weg.
3. Kein Aufruf von `install.sh`, Exit 2 und „Nothing was changed.“ bei: Signatur mit fremdem Schlüssel, fehlender `SHA256SUMS.sig`, fehlendem `allowed_signers` (404), `SHA256SUMS` ohne Zeile für das Paket, verändertem Paket, verändertem `install.sh`, fehlendem Paket (404), nicht root, Architektur `i386`, unbekannter Option.
4. Die Vorlage aus dem Repository (`@VERSION@`) endet mit Exit 2 ohne einen einzigen `curl`-Aufruf.
5. Die erste Hälfte (Bytes) von `get.sh`, per `sh` ausgeführt, ruft weder `curl` noch `install.sh` auf.
6. Ohne `--domain` und ohne `/dev/tty` (Test mit `setsid`/ohne Terminal) läuft `install.sh` ohne `--domain`; `--yes` wird durchgereicht.
7. Ein Test liest `scripts/release` und prüft: `get.sh` wird mit Versionsersetzung nach `.dist/` installiert und steht in der `sha256sum`-Zeile; ein Test setzt mit demselben `sed`-Ausdruck die Version ein und findet danach kein `@VERSION@`.
8. `get.sh` enthält keine Adresse außer den beiden Codeberg-Präfixen und liest keine Umgebungsvariable für Adressen, Version oder Schlüssel (Test per Textsuche).
9. docs/installation.md: Abschnitt „Kurzer Weg“ mit Platzhalter und Hinweis „ab dem ersten Release mit `get.sh`“; README unverändert.

## Sicherheit & Datenschutz
- **Ehrlich festhalten (Doku):** Beim kurzen Weg läuft `get.sh` selbst ungeprüft; seine Prüfungen schützen gegen kaputte und uneinheitliche Downloads, gegen ausgetauschte Release-Dateien aber nur, solange `get.sh` selbst echt ist. Vertraut wird damit TLS, Codeberg und dem Konto des Maintainers – wer Release-Dateien austauschen kann, kann auch `get.sh` austauschen. Der lange Weg prüft mit eigenen Befehlen und erlaubt den Abgleich des Fingerabdrucks über einen zweiten Weg; er bleibt der sicherere.
- Version, Adressen und Schlüsselquelle sind fest eingebaut; `allowed_signers` immer vom Tag der eingebauten Version. Keine Geheimnisse, kein Protokoll, keine personenbezogenen Daten; die Domain wird nur an `install.sh` übergeben. Downloads nur per https, Temp-Ordner 0700 und wird gelöscht.

## Vorbild
Installer wie `get.docker.com`/rustup (Funktion am Ende gegen abgebrochene Pipes, Ein-Befehl-Aufruf); anders als dort prüft `get.sh` eine Signatur gegen den Schlüssel im Git-Tag und hat keine frei wählbare Version.

## Später
- README auf den Einzeiler umstellen, sobald das erste Release mit `get.sh` veröffentlicht ist (nächstes Kern-Release).
- Stabile Adresse ohne Version (`releases/latest/download/get.sh`), falls Codeberg sie verlässlich bietet.

## Nachtrag (während Runde 1, auf Hinweis des Koordinators)
Gemessen in `debian:13`: `sudo`, `curl`, `wget` und `ssh-keygen` fehlen, `sha256sum` und `dpkg` sind da. Darum:
- **Aufruf als root ohne sudo:** `curl … | sh -s -- --domain …` in Doku, Skript-Kopf und Meldungen; `| sudo sh -s -- …` nur für Nicht-root. Nicht root → Exit 2; Hinweis nennt `sudo` nur, wenn es installiert ist, sonst „als root anmelden / `su -`“.
- **Fehlende Werkzeuge nachinstallieren:** Nach Root-, Architektur- und Domain-Prüfung, falls `ssh-keygen` oder `curl` fehlen: `apt-get update` und `apt-get install -y openssh-client|curl … ca-certificates` (stdin `/dev/null`, `DEBIAN_FRONTEND=noninteractive`). Das ist die **einzige Änderung am System vor der Signaturprüfung**; Begründung: ohne `ssh-keygen` ist keine Signaturprüfung möglich, und die Pakete kommen aus den von `apt` selbst geprüften Debian-Quellen. Scheitert `apt-get` → Exit 2 mit klarer Meldung; spätere Exit-2-Meldungen sagen dann „Nothing was changed apart from installing …“.
- **Test:** `apt-get`-Stub; ohne `ssh-keygen` im PATH wird nachinstalliert und `install.sh` läuft; `apt-get install` scheitert → Exit 2, kein `install.sh`. Sonst wird `apt-get` nie aufgerufen.
- **Doku:** Kurzer Weg ohne `sudo`, Hinweis auf fehlendes `curl` (`apt-get install -y curl`); ehrliche Zeile zur Nachinstallation vor der Signaturprüfung; beim langen Block Hinweis: als root auf frischem Debian vorher `apt-get update && apt-get install -y curl openssh-client`, dort fehlt `sudo`.
