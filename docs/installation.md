# Installation auf Debian 13

VereinOS kommt als Debian-Paket `vereinos` (amd64, arm64) mit einem Installationsskript `install.sh`. Der Ablauf für Laien:

1. **Server bestellen:** ein VPS mit Debian 13, mindestens 2 GB Arbeitsspeicher, dazu eine eigene Domain.
2. **Einen Befehl eingeben:** in der Konsole des Servers den Befehl unter [Kurzer Weg](#kurzer-weg). Er lädt VereinOS, prüft Signatur und Prüfsummen und startet die Installation. Sie fragt nach der Internetadresse (Domain) und richtet alles ein. Lass das Fenster danach offen: Am Ende stehen dort die DNS-Einträge und der Einmal-Code.
3. **DNS eintragen:** Die zwei Einträge, die das Skript nennt, legst du beim Anbieter deiner Domain an (in dessen Kundenbereich, meist unter „DNS“). Das Skript prüft sie und sagt, ob sie stimmen. Neue Einträge brauchen oft einige Minuten; Enter prüft noch einmal.
4. **Browser:** `https://verein.example/einrichten` öffnen und den Einmal-Code aus dem Fenster eingeben. `verein.example` steht hier und auf der ganzen Seite für deine eigene Domain.

Wer jeden Download mit eigenen Befehlen prüfen will, nimmt statt Schritt 2 den [ausführlichen Weg](#selbst-prüfen-ausführlicher-weg). Er macht dasselbe, nur Schritt für Schritt.

Daten löscht das Paket nie, auch nicht beim Entfernen. Kein Dienst läuft als root. Backups laufen jede Nacht, sobald jemand einmal einen Backup-Schlüssel eingerichtet hat: im Browser (Verwaltung → Backup, „Backup einrichten“) oder mit `sudo vos-core backup keygen` (siehe [Backup](backup.md#zeitplan)).

## Voraussetzungen

- **Ein Server mit Debian 13** und mindestens 2 GB Arbeitsspeicher, am besten frisch bestellt, ohne andere Programme darauf.
- **Eine eigene Domain** (Internetadresse wie `verein.de`), bei der du zwei DNS-Einträge anlegen kannst. Zum Ausprobieren geht es auch ohne Domain; dann erreichst du VereinOS nur über einen Tunnel von deinem Rechner aus (siehe „Ohne Domain“ unter [Was `install.sh` tut](#was-installsh-tut)). Für den echten Betrieb braucht der Verein eine Domain, sie lässt sich auch später noch einrichten.
- **Zugang als Administrator:** „root“ ist der Hauptbenutzer des Servers, der alles darf. Du meldest dich als root an (in der Webkonsole des Anbieters oder per SSH) oder als Benutzer, der Befehle mit `sudo` als root ausführen darf.

### Technische Voraussetzungen

Ein frisch bestellter Debian-13-Server erfüllt sie in aller Regel; `install.sh` prüft sie selbst und sagt, was fehlt.

- Debian 13 (trixie), amd64 oder arm64, mit systemd als PID 1.
- cgroup v2 und unprivilegierte User-Namespaces (bei Debian 13 Standard), für rootless Docker. Manche Container-Server (OpenVZ, LXC) erlauben das nicht; dann eine virtuelle Maschine (KVM) bestellen.
- Ein vorhandener systemweiter Docker darf keine Container haben.
- Port 80 und 443: VereinOS holt sich die Zertifikate selbst und braucht die Ports dafür. Läuft dort schon Apache oder nginx, siehe [Hinter Apache oder nginx](#hinter-apache-oder-nginx).
- Die Programme `curl`, `ssh-keygen` (Paket `openssh-client`), `ss` (Paket `iproute2`) und `sudo`. Ein frisches, minimales Debian 13 hat sie nicht immer. Beim kurzen Weg installiert `get.sh` fehlende Prüfwerkzeuge selbst; beim ausführlichen Weg tut das der erste Block.

## Kurzer Weg

Du bist an der Konsole des Servers als root angemeldet (in der Webkonsole des VPS-Anbieters oder per SSH). Gib diesen einen Befehl ein und drück Enter:

```sh
curl -fsSL https://github.com/vereinos/vereinos/releases/download/v2026.12.5/get.sh | sh
```

`2026.12.5` ist die Version. Gibt es unter [Releases](https://github.com/vereinos/vereinos/releases) schon eine neuere, nimm deren Nummer.

Meldet der Server `curl: not found`, gib zuerst `apt-get update && apt-get install -y curl` ein und danach den Befehl noch einmal. Bist du nicht als root, sondern als normaler Benutzer angemeldet, lautet das Ende `| sudo sh`. Meldet der Server dann `sudo: not found`, melde dich als root an (in der Konsole des Anbieters oder mit `su -`) und nimm den Befehl ohne `sudo`.

**Was du siehst.** Die Meldungen erscheinen je nach Einstellung des Servers auf Deutsch oder auf Englisch; hier steht jeweils das Englische mit der deutschen Bedeutung.

- Zuerst Zeilen mit `→`: Der Befehl lädt die Dateien (`download`, „lade“) und prüft Signatur und Prüfsummen (`check signature and checksums`).
- Dann `signed by the release key SHA256:…` („signiert mit dem Release-Schlüssel“): Die Dateien sind echt. Danach startet die Installation.
- Die Installation stellt die [Fragen im Terminal](#fragen-im-terminal) und zeigt am Ende die nächsten Schritte: die DNS-Einträge, die Adresse `https://verein.example/einrichten` (mit deiner Domain) und den Einmal-Code.

**Fertig ist es, wenn am Ende die Adresse und der Einmal-Code stehen.** Lass das Fenster offen und mach im Browser weiter (Schritt 3 und 4 [oben](#installation-auf-debian-13)). Der Code gilt 60 Minuten.

**Wenn etwas nicht klappt.** Steht am Ende `Nothing was changed.` („Es wurde nichts geändert.“), hat eine Prüfung nicht gepasst und das Skript hat aufgehört, bevor es etwas am Server verändert hat; kaputt ist nichts. Die Zeile darüber sagt, was nicht gepasst hat. Schreib sie ab, schau in die [Fehlersuche](#fehlersuche) und gib den Befehl noch einmal ein, wenn die Ursache behoben ist. Das geht gefahrlos: `get.sh` lädt jedes Mal in einen neuen Ordner und räumt ihn am Ende weg, und `install.sh` lässt, was schon eingerichtet ist. Das gilt auch, wenn die Verbindung zum Server mitten in der Installation abbricht: neu anmelden und den Befehl noch einmal eingeben. Meldet er dann `dpkg was interrupted`, zuerst `dpkg --configure -a` eingeben. Kommst du nicht weiter, schreib an **kontakt@vereinos.org** (ohne Passwörter oder den Einmal-Code).

### Fragen im Terminal

Auch beim ausführlichen Weg. Ohne Optionen fragt `install.sh` im Terminal, nur was es braucht, und sagt bei jeder Frage, was Enter bedeutet:

- **Internetadresse (Domain):** „Unter welcher Internetadresse (Domain) soll VereinOS erreichbar sein, z. B. verein.example? Sie muss dir gehören (z. B. bei einem Domain-Anbieter gekauft). Leer lassen, wenn du erst testen willst:“. Gib nur den Namen ein, etwa `verein.de`. Ein vorangestelltes `https://` oder `http://` und ein `/` am Ende entfernt das Skript selbst. Bei `www.verein.example` fragt es nach, ob `verein.example` gemeint ist (Enter = ja), denn die Module laufen unter `*.<domain>`. Eine ungültige Eingabe erklärt es und fragt noch einmal, höchstens dreimal; danach geht es ohne Domain weiter.
- **Webserver auf Port 80/443:** nur mit Domain und nur, wenn dort schon ein Webserver läuft; Standard ist „nein“, siehe [Hinter Apache oder nginx](#hinter-apache-oder-nginx).
- **Vorhandenes Docker:** nur wenn auf dem Server schon ein Docker läuft: „Abschalten und weitermachen? [J/n]“ (Enter, j, ja, y, yes = ja; n, nein, no = Abbruch ohne Änderung). VereinOS bringt ein eigenes, abgesichertes Docker mit. Auf einem frischen Server kommt Docker erst mit dem Paket und wird gleich wieder abgeschaltet; dann fragt das Skript nicht.
- **DNS-Einträge:** Stimmen sie noch nicht, „Enter = noch einmal prüfen, w = weiter“. Neue Einträge brauchen beim Anbieter oft einige Minuten.

### Für Technik-Interessierte

**Gehärtete Fassung.** Der Befehl oben ist mit Absicht kurz, damit man ihn auch an einer Konsole ohne Einfügen (VNC im Browser des Anbieters) abtippen kann. Wer einfügen kann, kann stattdessen diese Fassung nehmen: Sie lädt nur über https mit TLS 1.2 oder neuer, auch wenn eine Weiterleitung auf `http://` zeigt.

```sh
curl -fsSL --proto '=https' --tlsv1.2 https://github.com/vereinos/vereinos/releases/download/v2026.12.5/get.sh | sh
```

**Optionen.** Die Fragen kommen über das Terminal (`/dev/tty`), nicht über die Pipe; deshalb klappen sie auch bei `curl … | sh`. Ohne Terminal (etwa aus einem Skript) fragt das Skript nichts und wartet nicht. Optionen gibt es weiterhin, angehängt mit `sh -s --`, z. B. `… | sh -s -- --domain verein.example -y`: `--domain` beantwortet die erste Frage, `-y` (`--yes`) überspringt die Frage nach der Domain und schaltet Docker ohne Rückfrage ab, `-p` (`--proxy`) richtet VereinOS ohne Rückfrage hinter Apache oder nginx ein (nur mit Domain; ohne Domain wirkt es nicht).

**Sprache:** Deutsch, wenn die erste gesetzte der Variablen `LC_ALL`, `LC_MESSAGES` und `LANG` mit `de` beginnt (etwa `LANG=de_DE.UTF-8`), sonst Englisch. Die Variablen wählen nur den Text, nie eine Adresse, Version oder einen Schlüssel.

**Was `get.sh` tut.** [`get.sh`](../packaging/get.sh) macht dieselben Prüfungen wie der Block unter [Selbst prüfen](#selbst-prüfen-ausführlicher-weg) und ändert bis dahin nichts am Server, außer der Nachinstallation fehlender Prüfwerkzeuge:

- prüft, dass es als root läuft, dass `sha256sum`, `dpkg` und `mktemp` da sind und die Architektur amd64 oder arm64 ist;
- installiert mit `apt-get`, was zum Prüfen fehlt: `openssh-client` (für `ssh-keygen`, OpenSSH 8.1 oder neuer), `curl` und `ca-certificates`. Das ist die einzige Änderung am Server vor der Signaturprüfung; auf einem minimalen Debian fehlt `ssh-keygen`;
- lädt in einen frischen, nur für root lesbaren Ordner `install.sh`, das Paket, `SHA256SUMS`, `SHA256SUMS.sig` und `allowed_signers` vom Git-Tag der Version, nur per https;
- prüft die Signatur und je Datei ihre Zeile in `SHA256SUMS` und zeigt den Fingerabdruck des Release-Schlüssels. `get.sh` gleicht ihn nicht selbst ab und `install.sh` startet ohne Pause; wer ihn vergleichen will, findet ihn unter [Signatur prüfen](#signatur-prüfen) (dort mit Hinweis auf widerrufene Schlüssel);
- startet erst dann `install.sh` (mit `--domain`, `--yes` und `--proxy`, falls angegeben; die Fragen stellt `install.sh`) und löscht den Ordner am Ende, auch nach einem Abbruch.

Die Version ist in `get.sh` fest eingebaut, ebenso die Adressen und woher der Schlüssel kommt; es gibt keine Option, sie zu ändern. Schlägt eine Prüfung fehl, endet `get.sh` mit Exit-Code 2 und „Nothing was changed.“ (bzw. „Nothing was changed apart from installing …“, wenn es vorher Werkzeuge nachinstalliert hat; auf Deutsch „Es wurde nichts geändert.“); sonst gibt es den Exit-Code von `install.sh` weiter. Wer mag, lädt `get.sh` erst herunter und prüft es wie im Block unter [Selbst prüfen](#selbst-prüfen-ausführlicher-weg) (`get.sh` steht in der signierten `SHA256SUMS`), bevor er es mit `sudo sh get.sh` startet.

#### Was der kurze Weg weniger schützt

Beim kurzen Weg läuft `get.sh` selbst ungeprüft. Seine Prüfungen schützen gegen kaputte und uneinheitliche Downloads, gegen ausgetauschte Release-Dateien aber nur, solange `get.sh` selbst echt ist. Vertraut wird damit TLS, GitHub und dem Konto des Maintainers: Wer Release-Dateien austauschen kann, kann auch `get.sh` austauschen. Außerdem installiert `get.sh` fehlende Werkzeuge per `apt-get` schon vor der Signaturprüfung (aus den Debian-Quellen des Servers, die `apt` selbst prüft). `get.sh` prüft nicht, ob der Release-Schlüssel inzwischen widerrufen ist ([`SECURITY.md`](../SECURITY.md#schlüsselwechsel-und-widerruf)): Es nimmt `allowed_signers` vom Tag der eingebauten Version, und ein alter Tag behält die Schlüssel von damals, auch einen später widerrufenen. Der ausführliche Weg unter [Selbst prüfen](#selbst-prüfen-ausführlicher-weg) prüft mit eigenen Befehlen und erlaubt den Abgleich des Fingerabdrucks und des Widerrufs über einen zweiten Weg; er bleibt der sicherere.

## Selbst prüfen (ausführlicher Weg)

Derselbe Ablauf wie beim kurzen Weg, nur mit eigenen Befehlen: Du siehst jede Prüfung, und `install.sh` liegt vor dem Start auf der Platte. Zwei Blöcke auf dem Server, nacheinander in derselben Sitzung.

Die Blöcke sind zum Einfügen gedacht, nicht zum Abtippen. Kann man in der Konsole des Anbieters (VNC, Webkonsole im Browser) nichts einfügen, verbindet man sich vom eigenen Rechner per SSH mit dem Server, dort geht Einfügen: in einem Terminal (Windows: PowerShell) zum Beispiel `ssh root@203.0.113.10`. Statt `203.0.113.10` die Adresse des Servers aus der Willkommens-Mail oder dem Kundenbereich des Anbieters nehmen.

Nur falls der Server root per SSH nicht hereinlässt (ein frisches Debian erlaubt das nur mit Schlüssel): den Benutzer nehmen, den der Anbieter nennt, oder zuerst in der Konsole des Anbieters einen Zugang anlegen wie unter „Ohne Domain“ (bei [Was `install.sh` tut](#was-installsh-tut)) beschrieben, für die Installation mit `adduser verein sudo` dazu; dann `ssh verein@203.0.113.10` und die Befehle mit `sudo` davor.

**1. Benötigte Programme installieren.** Der Server braucht für die Installation `curl`, `ssh-keygen`, `ss` und `sudo`; ein frisches, minimales Debian 13 hat sie nicht immer. Als root einfügen:

```sh
apt-get update && apt-get install -y curl ca-certificates openssh-client iproute2 sudo
```

Als normaler Benutzer mit `sudo` davor: `sudo apt-get update && sudo apt-get install -y …`.

**2. Laden, prüfen, installieren.** Danach in derselben Sitzung diesen Block einfügen, als root oder als normaler Benutzer mit `sudo`. Den Block am Stück einfügen, er läuft dann von selbst. `2026.12.5` in der ersten Zeile ist die Version; gibt es unter [Releases](https://github.com/vereinos/vereinos/releases) schon eine neuere, nimm deren Nummer.

Auf einem ARM-Server vorher `arch=arm64` eingeben und Enter. Im Zweifel zeigt `uname -m` es an: `aarch64` heißt ARM; bei `x86_64` nichts weiter eingeben.

```sh
v=2026.12.5
[ -n "${arch:-}" ] || arch=amd64   # ARM-Server: vorher arch=arm64 eingeben
(
set -e   # in den Klammern: beim ersten Fehler aufhören, die Shell bleibt offen
mkdir vereinos-$v   # frischer Ordner je Version; gibt es ihn schon, endet der Block hier
cd vereinos-$v
base=https://github.com/vereinos/vereinos/releases/download/v$v
deb=vereinos_${v}_${arch}.deb
curl -fLO $base/install.sh
curl -fLO $base/$deb
curl -fLO $base/SHA256SUMS
curl -fLO $base/SHA256SUMS.sig
# Die erlaubten Schlüssel aus dem Git-Repository am Tag, nicht aus dem Release:
curl -fL -o allowed_signers https://raw.githubusercontent.com/vereinos/vereinos/v$v/packaging/allowed_signers
# Erst die Signatur, dann je Datei ihre Zeile in SHA256SUMS, nur dann installieren:
ssh-keygen -Y verify -f allowed_signers -I release@vereinos -n vereinos-release -s SHA256SUMS.sig < SHA256SUMS
grep "  install.sh\$" SHA256SUMS | sha256sum -c -
grep "  $deb\$" SHA256SUMS | sha256sum -c -
sudo sh install.sh --deb $deb
)
```

**Was du siehst.** Erst den Fortschritt der Downloads, dann `Good "vereinos-release" signature for release@vereinos with ED25519 key SHA256:…` und zweimal eine Zeile mit `OK` (für `install.sh` und das Paket). Danach startet `install.sh` und stellt dieselben [Fragen im Terminal](#fragen-im-terminal) wie beim kurzen Weg, zuerst die nach der Internetadresse (Domain). Am Ende nennt es die DNS-Einträge, die Adresse der Einrichtung und den Einmal-Code.

Endet der Block mit `File exists`, liegt ein früherer Versuch noch da: `rm -r vereinos-2026.12.5` eingeben (mit der Version aus der ersten Zeile), dann den Block noch einmal einfügen.

**Nur installieren?** Dann reicht es, bis hierher zu lesen: Danach geht es im Browser weiter. Der Rest der Seite erklärt, warum der Block so genau prüft, und Einzelheiten.

In den Klammern bricht `set -e` beim ersten Fehler ab, und `install.sh` startet nur, wenn alle Downloads geklappt haben, die Signatur gültig ist (`Good "vereinos-release" signature for release@vereinos`) und `install.sh` und das Paket zu ihrer Prüfsumme passen (je eine Zeile `OK`). Scheitert ein Schritt, steht die Fehlermeldung darüber, und es wurde nichts installiert. `curl -f` speichert eine Fehlerseite (z. B. 404) nicht als Datei, sondern bricht ab. Die Klammern sorgen dafür, dass nur dieser Block endet, nicht die SSH-Sitzung.

Warum so genau:

- **Frischer Ordner:** Dateien eines früheren Versuchs oder der Vorversion können nicht mitgeprüft werden. Gibt es `vereinos-<version>` schon, endet der Block mit `File exists`; dann den Ordner löschen (`rm -r vereinos-<version>`) und den Block noch einmal einfügen.
- **Je Datei ihre Zeile:** `sha256sum -c -` bekommt genau die Zeile der Datei. Fehlt sie, scheitert es (`no properly formatted checksum lines found`, deutsch „keine korrekt formatierte Prüfsummenzeile“). Weil der Dateiname die Version enthält, gehört die Signatur damit sicher zu dieser Version: Eine alte, echt signierte `SHA256SUMS` nennt das neue Paket nicht. Ein `sha256sum -c --ignore-missing SHA256SUMS` würde eine fehlende Zeile dagegen still übergehen.

Der ausführliche Weg lädt bewusst nicht per Pipe (`curl … | sh`): So liegt das Skript vor dem Start auf der Platte, man kann es lesen, und Signatur und Prüfsumme sind vorher geprüft. `install.sh` prüft die Prüfsumme des Pakets noch einmal (`SHA256SUMS` muss daneben liegen), die Signatur aber nicht: Es kommt vom selben Server wie die Dateien, die es prüfen müsste.

### Signatur prüfen

`ssh-keygen` (OpenSSH 8.1 oder neuer, auf Debian 13 im Paket `openssh-client`) prüft, dass `SHA256SUMS` mit dem Release-Schlüssel signiert ist und seitdem nicht verändert wurde. Schlägt die Prüfung fehl, nichts installieren. Die Meldung nennt den Fingerabdruck des Schlüssels; er muss lauten (und darf in [`SECURITY.md`](../SECURITY.md#schlüsselwechsel-und-widerruf) nicht als widerrufen stehen):

```
SHA256:Y5a25cbBI8cWEgqUt4rG6qW1/uMIYf9FIVVLKOgzcxE
```

Meldet die Prüfung den Fingerabdruck des [Ersatzschlüssels](../SECURITY.md#ersatzschlüssel), gilt das nur, wenn die Release-Notizen und `SECURITY.md` den Wechsel nennen; sonst nichts installieren.

Derselbe Fingerabdruck steht in [`SECURITY.md`](../SECURITY.md#release-signatur) und als Kommentar in [`packaging/allowed_signers`](../packaging/allowed_signers).

> **Was Prüfsumme und Signatur schützen:** Die Prüfsumme erkennt kaputte oder abgebrochene Downloads. Die Signatur erkennt außerdem einen ausgetauschten Download: Wer nur die Release-Dateien ändern kann (Server, Spiegel, Zwischenstation), kann keine gültige Signatur erzeugen, denn der private Schlüssel liegt nur beim Maintainer. **Vertrauensanker** ist `allowed_signers` im Git-Repository (mit Historie und Review), nicht eine Datei neben dem Download. Ehrlich gesagt kommen beide hier von GitHub: Wer das Konto des Maintainers oder GitHub selbst übernimmt, könnte auch `allowed_signers` ändern. Dagegen hilft nur der Abgleich des Fingerabdrucks über einen zweiten Weg, etwa einen älteren Klon des Repositorys (`git log -p packaging/allowed_signers`) oder eine Nachfrage beim Maintainer. Ein geänderter Schlüssel kommt nur per Pull Request und wird in den Release-Notizen genannt.

## Was `install.sh` tut

Aufruf: `sudo sh install.sh --deb <datei> [--domain verein.example] [--proxy] [--yes]`

Ohne `--domain` und ohne `--yes` fragt das Skript im Terminal nach der Internetadresse (siehe [Fragen im Terminal](#fragen-im-terminal)); läuft schon eine Installation mit `https://`-Adresse, nimmt es diese ohne Frage.

**Zuerst nur prüfen.** Schlägt eine Prüfung fehl, endet das Skript mit Exit-Code 2 und der Meldung „Nothing was changed.“; am Server hat sich dann nichts geändert:

- läuft als root, `/etc/os-release` ist Debian 13, Architektur amd64 oder arm64 und passend zum Paket,
- `SHA256SUMS` liegt neben dem Paket, und die Prüfsumme stimmt,
- systemd ist PID 1, cgroup v2, unprivilegierte User-Namespaces erlaubt,
- die Domain ist ein Hostname (ohne `https://`, ohne Pfad, keine IP-Adresse) und `public_url` ist nicht schon auf eine andere Domain gesetzt,
- Port 80 und 443 (`ss`): frei, oder von `vos-core` aus einem früheren Lauf belegt, ist in Ordnung. Belegt sie ein anderes Programm, ist das ohne Domain nur ein Hinweis (der Kern lauscht dann nur auf `127.0.0.1:8300`). Mit Domain nennt das Skript das Programm (z. B. `nginx`, `apache2`) und bietet an, VereinOS dahinter einzurichten (siehe [Hinter Apache oder nginx](#hinter-apache-oder-nginx)); „n“ bricht ab, ohne Terminal und ohne `--proxy` auch. Die Meldung nennt den nächsten Schritt: einen frischen Server nehmen oder das Programm abschalten (`systemctl stop nginx`, dann `systemctl disable nginx`),
- der systemweite Docker-Daemon (`docker.service` aus dem Paket `docker.io`) hat keine Container. Hat er welche (unter `/var/lib/docker/containers` oder, bei laufendem Dienst, laut `docker ps -a`, also auch bei anderem `data-root`), bricht das Skript ab: VereinOS braucht einen eigenen Server. Läuft er, fragt es, ob es ihn abschalten darf (Enter = ja; `--yes` beantwortet die Frage; ohne Terminal ist `--yes` nötig, die Meldung sagt das: „hänge -y an“). Ist `docker.io` noch nicht installiert, fragt es nicht: Das Paket bringt es mit, und das Skript schaltet den systemweiten Dienst gleich danach ab.

Warnungen (ohne Abbruch) gibt es bei weniger als 2 GB Arbeitsspeicher und bei nicht synchronisierter Uhr (`timedatectl`): Passkeys und Zertifikate brauchen die richtige Zeit.

**Dann installieren:** `apt-get update` und `apt-get install ./<paket>` (holt Docker und die übrigen Abhängigkeiten aus Debian, mit `VOS_INSTALL_SH=1`, damit `postinst` weder zusätzlich auf den systemweiten Docker hinweist noch eigene „Next steps“ ausgibt: die nächsten Schritte zeigt nur das Skript), danach `systemctl disable --now docker.socket docker.service`. Mit Domain setzt es per `vos-core config set` erst `public_url https://<domain>`, dann `tls acme`, und startet `vos-core` neu; hinter Apache oder nginx stattdessen `public_url`, `tls off` und `trusted_proxies 127.0.0.1,::1`. Ist alles schon so gesetzt, startet es nichts neu.

**Am Ende zeigt es:**

- mit Domain die DNS-Einträge: `<domain>` und `*.<domain>` je öffentlicher Adresse der eigenen Netzwerkschnittstellen (A für IPv4, AAAA für IPv6). Steht keine öffentliche Adresse auf den Schnittstellen (NAT), nimmt man die Adresse aus dem Kundenmenü des Anbieters.
- mit Domain die Prüfung der Einträge: Das Skript fragt den Resolver des Servers (`getent`, kein externer Dienst) nach `<domain>` und nach einem Zufallsnamen darunter (für `*.<domain>`) und vergleicht die Antworten mit den eigenen öffentlichen Adressen. Je Name steht da „stimmt“, „fehlt noch“ oder „zeigt auf eine andere Adresse (…)“; ohne öffentliche Adresse auf den Schnittstellen nur, was der Name ergibt. Stimmt etwas nicht, fragt es mit Terminal „Enter = noch einmal prüfen, w = weiter“; ohne Terminal bleibt es bei der Meldung. Den genauen Abgleich macht später der Schritt „Domain“ der Einrichtung (siehe [TLS](tls.md#in-der-oberfläche)).
- die nächsten Schritte, nummeriert: mit Domain (1) die DNS-Einträge, nur wenn sie noch nicht stimmen, (2) hinter Apache oder nginx: Zertifikate besorgen, die vorbereitete Datei kopieren und den Webserver neu laden (die Befehle stehen da, die Datei selbst nur über `cat`, damit der Einmal-Code auf dem Bildschirm bleibt), (3) „Öffne im Browser: `https://<domain>/einrichten`“, (4) den Einmal-Code, (5) die Backups,
- ohne Domain die Empfehlung, zuerst eine Domain einzurichten (denselben Befehl noch einmal starten oder später in der Verwaltung unter Verein → Domain und Zertifikate), und zum Testen den SSH-Tunnel in einfachen Worten mit der ersten öffentlichen Adresse des Servers (siehe unten), danach Einmal-Code und Backups,
- den Einmal-Code aus dem Journal von `vos-core` (es wartet darauf höchstens 30 Sekunden). Der Code steht nur auf dem Terminal und im Journal, in keiner Datei; das Skript schreibt kein eigenes Protokoll. Er gilt 60 Minuten und einmal; nach Ablauf gibt ein `sudo systemctl restart vos-core` einen neuen, solange es noch keine Administration gibt.
- den Hinweis auf die Backups: später in Ruhe im Browser einrichten (Verwaltung → Backup, „Backup einrichten“); niemand muss einen langen Schlüssel von der Konsole abschreiben. Von Hand geht es weiter mit `sudo vos-core backup keygen` (siehe [Backup](backup.md#einmalig-schlüssel-einrichten)).

Ein zweiter Lauf ändert nichts, was schon eingerichtet ist, und fragt nicht noch einmal nach einer gesetzten Domain und dem Webserver. Ist VereinOS fertig eingerichtet und kommt keine neue Domain dazu, endet er kurz mit „Aktualisiert auf …“ oder „VereinOS … ist schon installiert“ (siehe [Update](#update)). Steht im Journal noch ein Einmal-Code, fragt das Skript mit `curl` den laufenden `vos-core` auf demselben Server, ob die Einrichtung schon fertig ist; einen verbrauchten Code zeigt es dann nicht mehr. Antwortet `vos-core` nicht, steht der Code da. Fehlt die Einrichtung noch oder ist die Domain neu, zeigt er die Angaben wie beim ersten Mal.

**Ohne `install.sh`** (`apt-get install ./<paket>` von Hand) gibt `postinst` bei der ersten Installation selbst kurze „Next steps“ aus (Domain, Einmal-Code, Backups). Läuft dann der systemweite Docker-Daemon (`docker.service` oder `docker.socket` aktiv), warnt `postinst` auf stderr. Er läuft als root und wird nicht gebraucht; abschalten mit `sudo systemctl disable --now docker.socket docker.service`, aber nur, wenn `/var/lib/docker/containers` leer ist. Das Paket selbst ändert am Docker-Dienst nichts.

**Ohne Domain** lauscht der Kern nur auf `127.0.0.1:8300`. Entweder das Skript später noch einmal starten und die Internetadresse angeben, oder die Einrichtung über einen SSH-Tunnel öffnen: auf dem eigenen Rechner (nicht auf dem Server) in einem Terminal (Windows: PowerShell) `ssh -L 8300:localhost:8300 root@<server>`, dann dort im Browser `http://localhost:8300/einrichten`. Ein frisches Debian lässt root über SSH nur mit Schlüssel herein; ohne Schlüssel legt man auf dem Server (Konsole des Anbieters) nur für den Test einen Benutzer an, `adduser verein`, mit einem langen Passwort (mindestens 16 Zeichen; der Server ist im Internet erreichbar), und nimmt `verein@<server>`. Nach dem Test das Konto wieder entfernen: `userdel -r verein`. Eine Domain lässt sich auch danach im Schritt „Domain“ der Einrichtung setzen. Ein Passkey (Anmeldung ohne Passwort, mit Fingerabdruck, Gesicht oder Sicherheitsschlüssel) gilt aber nur für die Adresse, unter der er angelegt wurde: Wer VereinOS dauerhaft nutzt, richtet besser zuerst die Domain ein.

**Lokaler Test in einer VM:** Hier empfiehlt sich vor der Einrichtung `sudo vos-core config set public_url http://verein.localhost:8300` und `sudo systemctl restart vos-core`, dann derselbe Tunnel und im Browser `http://verein.localhost:8300/einrichten`. Browser lösen `*.localhost` selbst auf den eigenen Rechner auf, der Tunnel nimmt den `Host`-Header mit. Die Module liegen dann unter `<adresse>.verein.localhost:8300` und gehören zur selben Site wie der Kern; ihre obere Leiste zeigt Konto und App-Raster (unter `http://localhost:8300` nur „Anmelden“, siehe [Site und Sitzungs-Cookie](konfiguration.md#site-und-sitzungs-cookie)). Ist Port 8300 auf dem eigenen Rechner belegt: `public_url` `http://verein.localhost:8301`, Tunnel `ssh -N -L 8301:localhost:8300 …`, Aufruf `http://verein.localhost:8301/einrichten`. Passkeys sind an den Hostnamen gebunden, die Adresse also vor dem ersten Passkey festlegen. Ein späterer Umstieg mit `install.sh --domain` ist auch von `http://<name>.localhost` aus möglich, braucht dann aber neue Passkeys.

Exit-Codes: `0` fertig, `1` ein Schritt ist fehlgeschlagen (`apt-get`, `systemctl`), `2` eine Prüfung ist fehlgeschlagen, eine Frage wurde mit „n“ beantwortet oder der Aufruf ist falsch, nichts wurde geändert.

### Hinter Apache oder nginx

**Für Fortgeschrittene.** Wer keinen Webserver betreibt, braucht diesen Abschnitt nicht; ein frischer Server ist einfacher. Läuft auf dem Server schon ein Webserver auf Port 80/443, kann VereinOS dahinter laufen (Reverse-Proxy): Der Webserver nimmt die Anfragen an, kümmert sich um die Zertifikate und reicht alles an den Kern auf `127.0.0.1:8300` weiter. Mit Domain fragt `install.sh`:

> Port 443 benutzt schon nginx. VereinOS kann hinter nginx laufen (Reverse-Proxy), aber das ist Arbeit für jemanden, der sich mit nginx auskennt: Du brauchst Zertifikate für verein.example und *.verein.example (Wildcard), kopierst eine vorbereitete Datei in die Konfiguration von nginx und lädst sie neu. Ohne diese Kenntnisse ist ein frischer Server einfacher. VereinOS hinter nginx einrichten? [j/N]

Enter oder „n“ („Jetzt nicht“) bricht ab, ohne etwas zu ändern (Exit-Code 2), und nennt den nächsten Schritt (frischer Server oder den Webserver abschalten). Ohne Terminal entscheidet `--proxy` (kurz `-p`, nur mit Domain); ohne die Option bricht das Skript mit einer Meldung ab, die das sagt. Bei „ja“:

- setzt es per `vos-core config set` `public_url https://<domain>`, `tls off` und `trusted_proxies 127.0.0.1,::1` (nur dieser Rechner, nie ein Netz, siehe [Reverse-Proxy](konfiguration.md#reverse-proxy)). `addr` bleibt `127.0.0.1:8300`, der Kern ist also nicht direkt im Netz erreichbar;
- schreibt es die Konfiguration für den Webserver nach `/etc/vereinos/webserver/nginx.conf` bzw. `apache.conf` (root, `0644`, nur mit der Domain; bei einem unbekannten Programm beide). Am Ende nennt es die Befehle zum Kopieren und Neuladen (z. B. `cp /etc/vereinos/webserver/nginx.conf /etc/nginx/sites-available/vereinos`) und `cat <datei>` zum Ansehen; die Datei selbst gibt es nicht aus, damit der Einmal-Code auf dem Bildschirm bleibt;
- ändert es am Webserver nichts: Es schreibt nichts in dessen Konfiguration und startet ihn nicht neu. Kopieren und Neuladen ist der nächste Schritt am Ende.

Die Zertifikate besorgt man selbst, bevor der Webserver neu lädt (sonst meldet `nginx -t` die fehlenden Dateien unter `/etc/letsencrypt/live/<domain>/`), etwa mit `certbot`. Die Module laufen unter `*.<domain>`: Dafür braucht es ein Wildcard-Zertifikat (bei Let's Encrypt nur über einen DNS-Eintrag, `certbot certonly --manual --preferred-challenges dns -d <domain> -d '*.<domain>'`) oder eines je Modul (siehe [Ingress, Zertifikate](ingress.md#zertifikate)). Beide Konfigurationen setzen HSTS (`Strict-Transport-Security: max-age=31536000`) wie der Kern selbst mit `tls acme`, damit Browser bei https bleiben. Ein zweiter Lauf mit derselben Konfiguration fragt nicht noch einmal.

**nginx** (`nginx.conf`, für `verein.example`; nach `/etc/nginx/sites-available/vereinos`, in `sites-enabled` verlinken, dann `nginx -t && systemctl reload nginx`):

```nginx
server {
    listen 80;
    listen [::]:80;
    server_name verein.example *.verein.example;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl;
    listen [::]:443 ssl;
    server_name verein.example *.verein.example;
    ssl_certificate     /etc/letsencrypt/live/verein.example/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/verein.example/privkey.pem;
    # As VereinOS itself with tls acme: browsers keep to https.
    add_header Strict-Transport-Security "max-age=31536000" always;
    # No limit here, VereinOS sets the limits: nginx passes the body on
    # while it comes in instead of storing it on disk first.
    client_max_body_size 0;

    location / {
        proxy_pass http://127.0.0.1:8300;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_http_version 1.1;
        proxy_request_buffering off;
        # Event streams (e.g. the chat) without delay.
        proxy_buffering off;
    }
}
```

**Apache** (`apache.conf`; vorher `a2enmod proxy proxy_http ssl rewrite headers`, nach `/etc/apache2/sites-available/vereinos.conf`, `a2ensite vereinos`, dann `apache2ctl configtest && systemctl reload apache2`):

```apache
<VirtualHost *:80>
    ServerName verein.example
    ServerAlias *.verein.example
    RewriteEngine On
    RewriteRule ^ https://%{HTTP_HOST}%{REQUEST_URI} [R=301,L]
</VirtualHost>

<VirtualHost *:443>
    ServerName verein.example
    ServerAlias *.verein.example
    SSLEngine on
    SSLCertificateFile    /etc/letsencrypt/live/verein.example/fullchain.pem
    SSLCertificateKeyFile /etc/letsencrypt/live/verein.example/privkey.pem
    # As VereinOS itself with tls acme: browsers keep to https.
    Header always set Strict-Transport-Security "max-age=31536000"
    # No limit here, VereinOS sets the limits (mod_proxy passes the body on).
    LimitRequestBody 0
    ProxyPreserveHost On
    ProxyPass        / http://127.0.0.1:8300/
    ProxyPassReverse / http://127.0.0.1:8300/
</VirtualHost>
```

`client_max_body_size 0` und `LimitRequestBody 0` heben die Grenze des Webservers auf; die Grenzen setzt der Kern. Das gilt nur, weil beide den Inhalt einer Anfrage beim Eintreffen weiterreichen: Apache tut das mit `mod_proxy_http` von selbst, nginx erst mit `proxy_request_buffering off` und `proxy_http_version 1.1` (ohne HTTP/1.1 zum Kern puffert nginx Uploads mit `Transfer-Encoding: chunked` trotzdem ganz). Ohne diese Zeile schriebe nginx jede Anfrage zuerst ganz auf die Platte (`/var/lib/nginx/body`), und eine einzige große Anfrage ohne Anmeldung könnte die Platte füllen, auf der auch die Daten von VereinOS liegen. Den `Host`-Header reichen beide unverändert weiter (`proxy_set_header Host $host`, `ProxyPreserveHost On`), sonst dreht sich der Browser im Kreis (siehe [Reverse-Proxy](konfiguration.md#reverse-proxy)).

## Was das Paket einrichtet

| Was | Wo |
| --- | --- |
| Programme | `/usr/bin/vos-core`, `/usr/bin/vos`, `/usr/bin/vos-supervisor`; `/usr/lib/vereinos/vos-upgrade` (0755, nicht im `PATH`) für das [Kern-Update mit Rückweg](#automatisch-mit-rückweg) |
| Abhängigkeiten (`Depends`) | aus Debian: `docker.io`, `docker-cli`, `docker-compose`, `rootlesskit`, `uidmap`, `slirp4netns`, `dbus-user-session` (rootless Docker), `busybox-static` (`/bin/busybox` für das [Terminal](supervisor.md#terminal)), `procps` (`/bin/kill` für `vos-docker.service`), dazu `systemd`, `init-system-helpers`, `ca-certificates` |
| Modulkatalog | `/usr/share/vereinos/catalog/<id>/module.json` (die Manifeste aus `modules/`) |
| Vertrauensanker | `/usr/share/vereinos/allowed_signers` (root, 0644): der Release-Schlüssel, gegen den der Supervisor einen [signierten Modul-Katalog](supervisor-schnittstelle.md#signierter-katalog) und `vos-upgrade` die Pakete eines [Kern-Updates](#automatisch-mit-rückweg) prüfen |
| Dienste | `vos-core.service` (Alias `vereinos.service`), `vos-supervisor.service`, `vos-docker.service` in `/usr/lib/systemd/system/` |
| Kern-Update | `vos-core-upgrade.path` (eingeschaltet) startet `vos-core-upgrade.service` (root, `oneshot`), ebenda |
| Backup-Schlüssel | `vos-backup-key.path` (eingeschaltet) startet `vos-backup-key.service` (root, `oneshot`), siehe [Backup](backup.md#einrichten-in-der-verwaltung) |
| Kopie außer Haus einrichten | `vos-backup-offsite-setup.path` (eingeschaltet) startet `vos-backup-offsite-setup.service` (root, `oneshot`), siehe [Backup](backup.md#einrichten-im-browser) |
| Backups | `vos-core-backup.service` mit `vos-core-backup.timer` (jede Nacht ab 3:00) und `vos-supervisor-backup.service` mit `vos-supervisor-backup.timer` (ab 3:30), ebenda; die Timer sind eingeschaltet, die Dienste laufen nur über sie oder von Hand |
| Benutzer | `vereinos` (Kern) und `vereinos-supervisor` (Supervisor und Docker), aus `/usr/lib/sysusers.d/vereinos.conf`; ohne Login-Shell, in keiner weiteren Gruppe, auch nicht in `docker` |
| Ordner | aus `/usr/lib/tmpfiles.d/vereinos.conf`: `/run/vereinos-supervisor` mit `ingress` und `terminal` (je 2750, `vereinos-supervisor:vereinos`), `/var/backups/vereinos` (0755 root), darin `core` (0700 `vereinos`) und `modules` (0700 `vereinos-supervisor`), `/var/lib/vos-core-upgrade` (0750 `root:vereinos`); von systemd: `/var/lib/vereinos`, `/var/lib/vereinos-supervisor`, `/var/cache/vereinos-supervisor` (je 0700) und `/var/lib/vereinos-docker` (0700, Docker selbst setzt 0710) |
| Konfiguration | `/etc/vereinos/core.json` (root, 0644), nur wenn sie fehlt, und dann nur mit `supervisor_socket` |
| Untergeordnete IDs | je 65536 in `/etc/subuid` und `/etc/subgid` für `vereinos-supervisor` (für rootless Docker), hinter dem höchsten belegten Bereich, nur wenn noch kein Eintrag da ist |

Das Paket setzt `public_url` und `tls` nicht: `"tls": "acme"` ohne Domain würde den Start des Kerns mit Exit-Code 2 verhindern. ACME schaltet `install.sh --domain` ein (oder die Administration von Hand, siehe [TLS](tls.md#einrichten)).

Docker kommt aus Debian (`docker.io`, `docker-cli`, `docker-compose`, `rootlesskit`), nicht aus dem Repository von Docker: Sicherheitsupdates kommen über Debian, es braucht keinen fremden APT-Schlüssel, und die Versionen reichen (Docker 26.1, Compose 2.26).

`busybox-static` liefert `/bin/busybox` für das [Terminal](supervisor.md#terminal): Der Supervisor kopiert das statische Programm unverändert in das Image `vos-terminal`. Updates kommen so über Debian; fehlt es, antwortet nur das Terminal mit `terminal_unavailable`.

### Die Dienste

- **`vos-core`** läuft als `vereinos`, Daten in `/var/lib/vereinos` (`StateDirectory`, 0700). Er hat nur das Sonderrecht `CAP_NET_BIND_SERVICE` (Ports unter 1024, für ACME auf 80/443), immer, auch ohne ACME: So muss nie ein Drop-in zur Einstellung `tls` passen. Schreiben darf er sonst nur nach `/var/backups/vereinos/core`. Exit-Code 2 (falsche Konfiguration) startet ihn nicht endlos neu. Die fertige Unit: [`packaging/systemd/vos-core.service`](../packaging/systemd/vos-core.service).
- **`vos-supervisor`** läuft als `vereinos-supervisor` ohne Capabilities, nur mit Unix-Sockets (`RestrictAddressFamilies=AF_UNIX`), und beantwortet über `/run/vereinos-supervisor/supervisor.sock` (0660, Gruppe `vereinos`) die Fragen des Kerns (siehe [Supervisor](supervisor.md#schnittstelle-für-den-kern)). Er braucht `vos-docker`.
- **`vos-docker`** ist rootless Docker als Systemdienst unter `vereinos-supervisor`, Socket `/run/vereinos-docker/docker.sock` in einem Ordner mit 0700: Der Kern kommt nicht an Docker, und `/run/docker.sock` des systemweiten Daemons nutzt niemand. Details in [Supervisor](supervisor.md#betrieb-mit-rootless-docker-debian-13).
- **`vos-core-backup`** (`Type=oneshot`) ruft als `vereinos` `vos-core backup create --keep-days ${VOS_BACKUP_KEEP_DAYS}` auf, ohne Docker, höchstens 1 Stunde. **`vos-supervisor-backup`** ruft als `vereinos-supervisor` `vos-supervisor backup create --all …` auf, mit demselben `DOCKER_HOST` wie `vos-supervisor`, höchstens 3 Stunden; es braucht einen laufenden `vos-docker` (`Requisite=`), startet ihn aber nie selbst. Fehlt `/etc/vereinos/backup-recipients.txt` oder ist sie leer, gilt ein Lauf als übersprungen, nicht als fehlgeschlagen, und das Journal sagt warum. Beide laufen ohne Netz (`PrivateNetwork=yes`, `IPAddressDeny=any`, nur `AF_UNIX`), ohne Capabilities, mit `PrivateUsers=yes`, und geben nach (`Nice=10`, `IOSchedulingClass=idle`, `CPUWeight=20`). Schreiben dürfen sie nur: der Kern-Lauf in `/var/lib/vereinos` und `/var/backups/vereinos/core`, der Supervisor-Lauf in `/var/lib/vereinos-supervisor`, `/var/cache/vereinos-supervisor` und `/var/backups/vereinos/modules`; fehlt einer dieser Ordner, scheitert der Lauf. Zeitplan, Aufbewahrung und Drop-ins: [Backup](backup.md#zeitplan).

- **`vos-core-upgrade`** (`Type=oneshot`, höchstens 3 Stunden) führt als root genau `/usr/lib/vereinos/vos-upgrade run` aus, gestartet von `vos-core-upgrade.path`, sobald der Kern `/var/lib/vereinos/core-update/request.json` anlegt oder `/var/lib/vos-core-upgrade/inflight` nach einem unterbrochenen Update noch da ist. Ohne Netz (`PrivateNetwork=yes`, `IPAddressDeny=any`, nur `AF_UNIX` für `systemctl`), mit `ProtectHome`, `PrivateTmp`, `ProtectKernelTunables`/`-Modules`/`-Logs`, `ProtectClock`, `ProtectHostname`, `RestrictRealtime`, `LockPersonality` und `SystemCallArchitectures=native`. `ProtectSystem=` geht nicht, weil `dpkg` nach `/usr` und `/etc` schreibt; `NoNewPrivileges=` und `RestrictSUIDSGID=` gehen nicht, weil Maintainer-Skripte und `runuser` sie brauchen. Ablauf: [Automatisch mit Rückweg](#automatisch-mit-rückweg).
- **`vos-core-restore`** (`Type=oneshot`, höchstens 1 Stunde) führt als root genau `/usr/lib/vereinos/vos-upgrade restore` aus, gestartet von `vos-core-restore.path`, sobald der Kern nach einer bestätigten Wiederherstellung `/var/lib/vereinos/core-restore/request.json` anlegt oder `/var/lib/vos-core-restore/inflight` nach einer Unterbrechung noch da ist. Er entschlüsselt nichts: Der Kern hat das Backup geprüft und den Klartext abgelegt. Der Dienst startet vorher `vos-core-backup`, hält `vos-core` an, lässt `vos-core backup restore-staged` als `vereinos` laufen (`runuser`), startet den Kern und geht zurück, wenn er nicht gesund wird. Scheitert auch der Rückweg, legt er `/var/lib/vos-core-restore/blocked` an: `vos-core` startet dann nicht mehr, bis jemand den Stand von Hand zurückgeholt und die Datei gelöscht hat ([Backup](backup.md), „Im Browser“). Ohne Netz, mit `ProtectSystem=strict` und `NoNewPrivileges=yes`, schreiben nur in `/var/lib/vereinos` und die gemeinsame Sperrdatei `/run/vos-core-upgrade.lock`, Capabilities nur `CAP_CHOWN`, `CAP_DAC_OVERRIDE`, `CAP_SETUID`, `CAP_SETGID`.
- **`vos-backup-key`** (`Type=oneshot`, höchstens 1 Minute) führt als root `vos-core backup install-recipient --request /var/lib/vereinos/backup-key/request.txt` aus, gestartet von `vos-backup-key.path`, sobald der Kern nach dem Assistenten „Backup einrichten“ einen öffentlichen Schlüssel ablegt. Ohne Netz, mit `ProtectSystem=strict`, schreiben nur in `/etc/vereinos` und den Anfrageordner, einzige Capability `CAP_DAC_OVERRIDE` (Anfrage im Ordner von `vereinos` lesen und löschen). Eine vorhandene Empfängerdatei ändert er nie: [Backup, Einrichten in der Verwaltung](backup.md#einrichten-in-der-verwaltung).
- **`vos-backup-offsite-setup`** (`Type=oneshot`, höchstens 1 Minute) führt als root `vos-core backup offsite install-request --request /run/vereinos/offsite-setup/request.json` aus, gestartet von `vos-backup-offsite-setup.path`, sobald der Kern nach dem Assistenten „Kopie außer Haus“ eine Anfrage in sein `RuntimeDirectory=` (`/run/vereinos`, tmpfs) legt. Ohne Netz, mit `ProtectSystem=strict`, schreiben nur in `/etc/vereinos`, den Anfrageordner und `/var/lib/vereinos-offsite`, einzige Capability `CAP_DAC_OVERRIDE`; das Ergebnis liegt in seinem `RuntimeDirectory=` `/run/vos-backup-offsite-setup` (`0755`, bleibt bis zum Neustart). Mit `/etc/vereinos/backup-offsite.lock` lehnt er jede Anfrage ab: [Backup, Einrichten im Browser](backup.md#einrichten-im-browser).

Bewertung mit `systemd-analyze security --offline=true` (Debian 13, systemd 257):

| Unit | Wert |
| --- | --- |
| `vos-core.service` | 1,5 OK |
| `vos-supervisor.service` | 1,1 OK |
| `vos-docker.service` | 9,2 UNSAFE |
| `vos-core-backup.service` | 0,2 SAFE |
| `vos-supervisor-backup.service` | 0,2 SAFE |
| `vos-core-upgrade.service` | 6,3 MEDIUM |
| `vos-core-restore.service` | 1,6 OK |

Der Wert von `vos-core-upgrade` ist erwartet hoch: Der Dienst muss als root Pakete einspielen. Dafür führt er nur ein Programm aus, ohne Netz, und installiert nur signierte Pakete. Der hohe Wert von `vos-docker` ist erwartet: rootless Docker muss Namespaces anlegen und die setuid-Programme `newuidmap`/`newgidmap` aufrufen, verträgt also kaum eine der Sperren. Der Daemon läuft trotzdem als `vereinos-supervisor`, nicht als root.

Nützliche Befehle:

```sh
systemctl status vereinos vos-supervisor vos-docker
sudo journalctl -u vos-core -f            # Meldungen des Kerns, auch der Einmal-Code
sudo systemctl restart vos-core           # nach einer Änderung an core.json
systemctl list-timers 'vos-*'             # nächstes und letztes Backup
```

## Update

**Der kurze Weg.** Melde dich auf dem Server als `root` an, so wie bei der Installation, und tippe diese Zeile. Für `<neue Version>` setzt du die Nummer ein, die auf der [Seite der Veröffentlichungen](https://github.com/vereinos/vereinos/releases) oben steht, zum Beispiel `2026.12.5`:

```sh
curl -fsSL https://github.com/vereinos/vereinos/releases/download/v<neue Version>/get.sh | sh
```

Das Skript prüft Signatur und Prüfsummen, sichert vorher (wenn Backups eingerichtet sind) und spielt die neue Version ein. Das dauert einige Minuten. Am Ende steht auf einem deutschen Server:

```
Aktualisiert auf <neue Version>.
Öffne VereinOS wie gewohnt im Browser: https://verein.example
```

Auf einem englischen Server steht dort `Updated to <neue Version>.` Ohne Domain fehlt die Adresse. War die Version schon da, heißt es „VereinOS … ist schon installiert.“ Steht dort „vos-core läuft nicht“, zeigt `sudo journalctl -u vos-core` den Grund. Prüfe zum Schluss im Browser unter **Verwaltung → Verein** die Version.

**Ausführlich.** Ist eine Version mit `/usr/lib/vereinos/vos-upgrade` installiert, aktualisiert sich der Server auf Wunsch selbst, mit automatischem Rückweg: [Automatisch mit Rückweg](#automatisch-mit-rückweg). Von Hand geht es so, wie bei der Installation, in einem frischen Ordner je Version und nur nach Signatur und Prüfsumme; statt `install.sh` spielt `apt-get` das Paket ein:

```sh
v=<neue version>
arch=amd64   # auf arm64-Servern: arm64
(
set -e
mkdir vereinos-$v
cd vereinos-$v
base=https://github.com/vereinos/vereinos/releases/download/v$v
deb=vereinos_${v}_${arch}.deb
curl -fLO $base/$deb
curl -fLO $base/SHA256SUMS
curl -fLO $base/SHA256SUMS.sig
curl -fL -o allowed_signers https://raw.githubusercontent.com/vereinos/vereinos/v$v/packaging/allowed_signers
ssh-keygen -Y verify -f allowed_signers -I release@vereinos -n vereinos-release -s SHA256SUMS.sig < SHA256SUMS
grep "  $deb\$" SHA256SUMS | sha256sum -c -
sudo apt-get install ./$deb
)
```

Die Zeile mit `grep` ist hier besonders wichtig: Ohne sie würde eine alte, echt signierte `SHA256SUMS` zusammen mit einem ausgetauschten neuen Paket durchgehen. Ein Test (`TestInstallGuide` in [`packaging/guide_test.go`](../packaging/guide_test.go)) führt beide Blöcke mit nachgestellten Downloads aus und prüft, dass in diesen Fällen nichts installiert wird.

Das Update startet `vos-core` und `vos-supervisor` neu (`try-restart`: nur was läuft). `vos-docker` und damit die Module laufen weiter, damit nicht jedes Update des Kerns alle Module anhält. `core.json` und alle Daten bleiben, wie sie sind; auch ein zweites `apt-get install` oder `dpkg-reconfigure vereinos` ändert sie nicht. Einen Dienst oder Timer, den die Administration abgeschaltet hat (`systemctl disable`), schaltet das Update nicht wieder ein; die eingeschalteten Backup-Timer startet es (falls sie nicht laufen).

Aktualisiert Debian Docker selbst (`docker.io`, `rootlesskit`), läuft `vos-docker` bis zum nächsten Neustart mit den alten Programmen weiter (`needrestart` zeigt das an). Dann `sudo systemctl restart vos-docker`; die Module starten danach von selbst wieder.

**Backup vor dem Update.** Bevor `apt-get` etwas austauscht, sichert das Paket (`preinst`) Kern und Module verschlüsselt, mit denselben Units wie das [nächtliche Backup](backup.md#zeitplan): erst `vos-core-backup`, dann `vos-supervisor-backup`. Sobald die erste Backup-Unit startet, zeigt die Ausgabe `vereinos: backing up before the update …`; je nach Datenmenge dauert das einige Minuten. Läuft gerade der nächtliche Lauf, wartet das Update auf ihn. Die Backups landen im üblichen Ziel und unterliegen der üblichen Rotation.

Scheitert ein Backup, bricht das Update ab: `apt-get` meldet einen Fehler, die alte Version bleibt installiert und läuft weiter, angehalten wurde nichts. Die Meldung nennt die Unit und `sudo journalctl -u <unit>`. Erst die Ursache beheben, dann das Update wiederholen. Nur wer bewusst ohne Backup aktualisieren will, setzt die Übersteuerung für genau diesen Aufruf:

```sh
sudo VOS_UPGRADE_WITHOUT_BACKUP=1 apt-get install ./$deb
```

Ohne Abbruch, aber mit Warnung (im Protokoll `/var/log/apt/term.log`) läuft das Update ohne Backup weiter, wenn

- noch kein Schlüssel eingerichtet ist (`/etc/vereinos/backup-recipients.txt` fehlt oder ist leer; einrichten im Browser unter Verwaltung → Backup oder im Einrichtungsassistenten, Schritt 5; für technisch Versierte mit `sudo vos-core backup keygen`),
- `VOS_UPGRADE_WITHOUT_BACKUP=1` gesetzt ist,
- systemd nicht läuft (chroot, Container),
- `/usr/sbin/policy-rc.d` den Start verbietet (Exit-Code 101, wie bei `deb-systemd-invoke`; dann nur diese Unit; startet so keine der beiden, warnt `preinst` zusätzlich „no backup unit was started“),
- `vos-docker` nicht läuft: Dann sichert es nur den Kern („modules not backed up: vos-docker is not running“).

Die Backup-Dienste startet `preinst` mit `systemctl start`, nicht mit `deb-systemd-invoke`: Sie sind statisch (ohne `[Install]`), und `deb-systemd-invoke` startet statische Units nicht.

**Härtung der Module nachziehen.** Die Module laufen beim Update weiter, mit den Container-Einstellungen ihrer letzten Installation bzw. ihres letzten Updates. Bringt die neue Version eine strengere [Härtung](supervisor.md#härtung) mit, weist das Update darauf hin. Übernehmen, wenn es passt (jedes geänderte Modul startet dabei kurz neu, die Daten bleiben):

```sh
sudo -u vereinos-supervisor vos-supervisor compose refresh --all
```

Ein Modul, das so nicht startet, behält seine alten Einstellungen (Exit-Code 1); ein angehaltenes bekommt die neuen bei seinem nächsten Start. Einzelheiten: [Supervisor, Härtung nachziehen](supervisor.md#härtung-nachziehen).

Automatisch geprüft sind `preinst` (mit nachgestelltem `systemctl`, `packaging/preinst_test.go`) und `compose refresh` (mit Docker im Integrationstest).

**Umleitung auf `public_url`.** Der Kern leitet Seiten der Oberfläche, die unter einer anderen Adresse als `public_url` geöffnet werden, auf `public_url` um (siehe [Konfiguration](konfiguration.md#umleitung-auf-die-öffentliche-adresse)). Wer einen Reverse-Proxy davor hat, prüft vor dem Update, dass er den `Host`-Header unverändert weitergibt (nginx: `proxy_set_header Host $host;`) oder in `trusted_proxies` steht. Sonst endet der Aufruf nach dem Update in einer Weiterleitungsschleife.

Die Module aktualisiert das Paket nicht selbst: Es bringt nur den neuen Katalog mit, auf Digests festgelegte Images inklusive. Ein Modul kommt danach mit `sudo -u vereinos-supervisor vos-supervisor update <id>` auf die neue Version, mit verschlüsseltem Backup vorher und Rückweg bei Fehlern ([Supervisor, Update](supervisor.md#update)).

### Automatisch mit Rückweg

Braucht ein [Transport](stand.md#kern-update) einen neueren Kern, gibt eine Person mit `core.transport.apply` das Kern-Update frei (`vos stand apply` mit frischem `vos login`). Der Kern lädt dann ohne besondere Rechte die Release-Dateien der Zielversion und der installierten Version von `release_url` nach `/var/lib/vereinos/core-update/<version>/` und legt `request.json` an. `vos-core-upgrade.path` startet daraufhin den root-Dienst `vos-core-upgrade.service` (`/usr/lib/vereinos/vos-upgrade run`). Er läuft unter einer Sperre (`flock` auf `/run/vos-core-upgrade.lock`), ruft Programme nur mit absolutem Pfad und fester Umgebung (`PATH`, `LANG=C`, `DEBIAN_FRONTEND=noninteractive`) und ohne Shell auf und nimmt vom Kern nur `id`, zwei streng geprüfte Versionen (`^20\d\d\.(1[0-2]|[1-9])\.(0|[1-9]\d{0,2})$`) und `arch` an:

1. `request.json` lesen (nur eine reguläre Datei bis 4 KiB, kein Link, JSON ohne unbekannte Felder) und sofort löschen; was keine solche Datei ist (auch ein Ordner), löscht der Dienst ebenso und lehnt ab (`bad_request`). `state.json` mit der Phase entsteht schon hier, **bevor** `request.json` verschwindet: So sieht der Kern immer eine der beiden Dateien und kann eine laufende Prüfung von einem verlorenen Auftrag unterscheiden (im Protokoll steht dann die Phase `checking`). Die Zielversion muss neuer sein, die Ausgangsversion die installierte (`dpkg-query`, Status `install ok installed`), `arch` die von `dpkg --print-architecture`.
2. Je Version `SHA256SUMS` (bis 64 KiB), `SHA256SUMS.sig` (bis 16 KiB) und das Paket (bis 256 MiB) in das root-eigene `work/<id>/` (`0700`) kopieren. **Vor** dem Kopieren prüft der Dienst den freien Platz aus den Größen der Dateien: in `/var/lib/vos-core-upgrade` für die Kopien, in `/var/lib/vereinos` zweimal `core.db` (Kopie, migrierte Datenbank) und zweimal das größere der beiden Pakete (zum Entpacken, das alte im Rückweg); liegen beide Ordner auf einem Dateisystem, muss alles zusammen passen. Jeden Ordner und jede Datei unterhalb von `/var/lib/vereinos` öffnet er ohne symbolische Links (`openat` mit `O_NOFOLLOW`). Geprüft wird **nur die Kopie**: die Signatur gegen das installierte `/usr/share/vereinos/allowed_signers` (Namensraum `vereinos-release`), genau eine Zeile `  vereinos_<version>_<arch>.deb`, der SHA-256 und mit `dpkg-deb -f` `Package`, `Version` und `Architecture`. Bis hier ändert sich nichts; jede Ablehnung hat einen Code (siehe [Kern-Update](stand.md#kern-update)).
3. `systemctl stop vos-core`, dann als `vereinos` `vos-core update snapshot` ([Kopie vor einem Kern-Update](backup.md#kopie-vor-einem-kern-update)). Erst jetzt entsteht `inflight`, und `state.json` merkt sich den SHA-256 der Kopie. Lässt sich eine der beiden Dateien nicht schreiben, bricht der Dienst ab, bevor sich etwas ändert (`refused`/`snapshot_failed`): Ohne `inflight` führte ein Neustart des Servers nicht zurück.
4. `apt-get install -y -o Acquire::Retries=0 -o Dpkg::Options::=--force-confold <work>/vereinos_<neu>_<arch>.deb`: Dabei läuft das [Backup vor dem Update](#update) durch `preinst`, und `postinst` startet den Supervisor neu. Fehlende neue Abhängigkeiten kann `apt` nicht laden (der Dienst hat kein Netz); der Download scheitert, bevor `dpkg` etwas ändert, und das endet als `install_failed`. (`--no-download` geht nicht: Damit sucht `apt` ein lokales Paket in seinem Archiv-Ordner und bricht ab.) Scheitert nur das Vorher-Backup (`preinst`), hat sich nichts geändert: Der alte Kern startet wieder, Ergebnis `refused`/`backup_failed`.
5. `systemctl start vos-core`. Gesund heißt: Innerhalb von 120 Sekunden ist die Unit `active` und `/var/lib/vereinos/core-update/started.json` nennt die neue Version (der Kern schreibt die Datei nach den Migrationen, sobald er lauscht), danach 30 Sekunden ohne Neustart (`NRestarts` unverändert). Dann löscht der Dienst Kopie, `work/<id>` und `inflight`: `updated`.
6. **Rückweg** bei einem Fehler ab Schritt 4 oder wenn `inflight` nach einem Neustart des Servers noch da ist (`interrupted`): `systemctl stop vos-core`, das alte Paket mit `apt-get install --allow-downgrades` und `VOS_UPGRADE_WITHOUT_BACKUP=1` (damit `preinst` nicht den kaputten Stand sichert oder den Rückweg abbricht), dann mit dem **alten** Programm `vos-core update restore-snapshot --sha256 <hash>`, `vos-core` starten und wie in Schritt 5 auf die alte Version warten: `rolled_back`. Scheitert ein Schritt des Rückwegs, bleibt `vos-core` gestoppt, die Kopie bleibt liegen (der Kern löscht sie nach 7 Tagen, siehe [Kopie vor einem Kern-Update](backup.md#kopie-vor-einem-kern-update)), und das Ergebnis `rollback_failed` nennt im Protokoll die Befehle für die Handarbeit.

Kein Maintainer-Skript stoppt oder startet `vos-core-upgrade.service` bei einem Update (nur `prerm remove` stoppt ihn): Das laufende, alte Programm führt das Update zu Ende und notfalls zurück.

**Ergebnis und Protokoll:** `/var/lib/vos-core-upgrade/result.json` (`0640 root:vereinos`) mit `id`, `from`, `to`, `outcome` (`updated`, `refused`, `rolled_back`, `rollback_failed`), `code`, `step`, Zeiten und `replays`; dazu `log/<id>.log` (`0640`, die letzten 10 bleiben) mit Zeit, Schritt, Programm, Exit-Code und der Ausgabe von `apt`/`dpkg`, höchstens 64 KiB, nur druckbares ASCII. Was der Kern ins Journal schreibt, steht dort nie, nur der Verweis `journalctl -u vos-core`. Der Kern übernimmt das Ergebnis in die Tabelle `core_updates` und zeigt es in `vos stand core-update status`; auf dem Server zeigt es `sudo /usr/lib/vereinos/vos-upgrade status`.

**Von Hand nach `rollback_failed`** (die Befehle stehen auch im Protokoll):

```sh
sudo /usr/lib/vereinos/vos-upgrade status          # Ergebnis und Pfad des Protokolls
sudo dpkg --configure -a                            # nur wenn dpkg einen unterbrochenen Lauf meldet
sudo VOS_UPGRADE_WITHOUT_BACKUP=1 apt-get install -y --allow-downgrades /var/lib/vos-core-upgrade/work/<id>/<alt>/vereinos_<alt>_<arch>.deb
sudo runuser -u vereinos -- vos-core update restore-snapshot --sha256 <hash>
sudo systemctl start vos-core
```

**Schlüsselwechsel:** `vos-upgrade` prüft gegen das **installierte** `allowed_signers`, also das des alten Pakets. Ein neuer Release-Schlüssel muss deshalb schon in einer Zeile des alten Pakets stehen, bevor ein mit ihm signiertes Release automatisch eingespielt werden kann: erst ein Release mit beiden Zeilen (signiert mit dem alten Schlüssel), dann Releases mit dem neuen. Wer das überspringt, aktualisiert einmal von Hand. Ein übernommener Kern kann so höchstens ein **neueres, signiertes** Release auslösen – genau das darf `core.transport.apply` ohnehin; ein Downgrade gibt es nur im Rückweg und nur auf die geprüfte vorherige Version.

Ein APT-Repository gibt es nicht: Es bräuchte eine eigene Signier-Infrastruktur, und `apt upgrade` würde am Rückweg vorbei aktualisieren. Ein Update, das `apt` von Hand eingespielt hat, rollt `vos-upgrade` nicht zurück.

### Neue Modul-Versionen ohne neues Paket

Zwischen zwei Paketen kann der Maintainer neue Modul-Versionen als signierten Katalog herausgeben: `vereinos-catalog.json` und `vereinos-catalog.json.sig`. Beide herunterladen, nebeneinander ablegen und einspielen:

```sh
sudo install -m 0644 vereinos-catalog.json vereinos-catalog.json.sig /tmp/
sudo -u vereinos-supervisor vos-supervisor catalog import /tmp/vereinos-catalog.json
sudo -u vereinos-supervisor vos-supervisor update <id>
```

Der Supervisor prüft die Signatur selbst gegen `/usr/share/vereinos/allowed_signers` aus dem Paket, ein eigenes `ssh-keygen -Y verify` braucht es nicht. Er lehnt einen Katalog ab, der nicht neuer ist als der schon eingespielte (Exit-Code 2). `catalog show` zeigt den eingespielten Stand. Wie der Supervisor Paket-Katalog und signierten Katalog zusammenführt: [Supervisor, Signierter Katalog](supervisor-schnittstelle.md#signierter-katalog).

**Erst den Kern, dann den Katalog.** Ein signierter Katalog passt zu jeder Kernversion ab der Untergrenze in `packaging/catalog-floor` (zurzeit 2026.11.14). Ein Modul, dessen neues Manifest einen neueren Kern braucht, lässt der Maintainer im signierten Katalog weg und nennt es im Release-Hinweis; auf einem älteren Kern kommt es dann erst nach dem Kern-Update, auch mit seinen Sicherheitskorrekturen. Neuere Kerne bekommen es schon vorher über ihren Paket-Katalog. Stand das Modul schon in einem früher eingespielten signierten Katalog, ersetzt der neue Katalog diesen ganz: Für das Modul gilt dann wieder der Eintrag des Paket-Katalogs. Eine schon installierte neuere Version bleibt installiert und läuft weiter (ein Update geht nie auf eine ältere Version zurück, den Rückbau nach einem Update ausgenommen), bekommt aber kein Update angeboten, bis der Kern aktualisiert ist (dann bringen dessen Paket-Katalog oder der nächste signierte Katalog das Modul wieder). Gab es das Modul bisher nur im signierten Katalog, nicht im Paket-Katalog der Installation, verschwindet es nach dem Import ganz aus dem Katalog: Es lässt sich nicht mehr neu installieren, eine schon installierte Version läuft aber weiter. Lehnt `catalog import` den Katalog trotzdem ab, weil ein Manifest ungültig ist (`invalid signed catalog: module <id>: invalid manifest; nothing was changed`, Exit-Code 2), läuft der Server auf einem Kern unter der Untergrenze: zuerst den Kern aktualisieren ([Update](#update) oder [Automatisch mit Rückweg](#automatisch-mit-rückweg)), dann den Katalog erneut einspielen. Kern-Updates kommen nie über den Modul-Katalog, sondern immer als signiertes Paket. Bis dahin ändert der abgelehnte Import nichts: Der zuvor eingespielte Katalog und der Paket-Katalog gelten weiter.

Module eines anderen Anbieters kommen über dessen eigenen signierten Katalog. In der Regel abonniert ihn die Administration im Browser unter **Verwaltung → Module → Anbieter** mit Kurzname, Katalog-Adresse (`https://`) und Schlüssel des Anbieters, bestätigt mit Passkey ([Hilfe: Anbieter hinzufügen](hilfe/de/module-anbieter.md#abonnieren)). Der Kern holt den Katalog dann sofort, danach etwa stündlich und beim Öffnen der Modulseite (dann höchstens alle 15 Minuten) über https und reicht ihn an den Supervisor weiter; dafür braucht der Server ausgehend Zugang zur Adresse des Anbieters, und der Anbieter sieht die IP-Adresse des Servers. Ohne Browser bleibt der Expertenweg: Schlüssel des Anbieters in `/etc/vereinos/allowed_signers` (root, `0644`; das Paket liefert die Datei nicht aus) und den Katalog ebenso mit `catalog import` einspielen; ein solcher Anbieter steht in der Oberfläche als „Auf dem Server eingetragen“. Seine Module installiert die Administration bewusst, in der Oberfläche unter **Verwaltung → Module → Hinzufügen** (mit dem Hinweis „Nicht von VereinOS“) oder mit `vos-supervisor install --catalog-id <id> --publisher <anbieter>`. Module von VereinOS kann kein Anbieter überschreiben. Dass auch ein übernommener Kern so einen Anbieter hinzufügen kann, ist bewusst in Kauf genommen. Ablauf, Vorrang, Widerruf und Restrisiken: [Supervisor, Kataloge Dritter](supervisor-schnittstelle.md#kataloge-dritter).

### Zurück auf 2026.12.6 nach dem Modul-Update

Mit dem Umsteige-Release kommen Beiträge, Vereinskasse, Imkerei und Spenden in Version 2026.12.1. Ihr Manifest hat Vertrag 2 ([Fähigkeiten](modul-faehigkeiten.md)); ein Kern 2026.12.6 kennt höchstens Vertrag 1 und überspringt ein solches Modul einzeln, es läuft dann nicht. Daraus folgt:

- **Module erst aktualisieren, wenn der Kern stabil läuft.** Das Ergebnis des Kern-Updates sagt es auch: „Aktualisiere die Module erst, wenn VereinOS … ein paar Tage stabil läuft. Ein Zurück ist bis dahin einfach.“ Solange die vier auf 2026.12.0 laufen, geht der Kern ohne Weiteres auf 2026.12.6 zurück; ihr Offline-Betrieb bleibt dabei, weil 2026.12.6 ihn nach der alten Namensliste erlaubt.
- **Reihenfolge, wenn die Module schon neu sind:** zuerst jedes der vier Module in der Modulansicht zurücksetzen (**Vorige Version** → **Auf 2026.12.0 zurücksetzen**), danach den Kern zurückbauen. Das Zurücksetzen eines Moduls ist ein **Notausgang**, kein normaler Weg: Es spielt die Daten des Moduls vom Beginn seines Updates zurück, **alle Einträge seit dem Modul-Update gehen verloren** ([Supervisor, Rückbau](supervisor.md#rückbau)). Es geht 7 Tage lang nach dem Modul-Update, danach nicht mehr. Eingaben, die im Browser auf ein Netz warten (Warteschlange der Imkerei), bleiben unberührt; sie gehen hinaus, sobald die Imkerei wieder läuft und das Gerät Internet hat, solange ihre 14 Tage nicht um sind.
- **Nur der Kern zurück (gegen die Reihenfolge):** Der Kern 2026.12.6 überspringt die vier mit der Meldung, dass sie eine neuere Version brauchen; sie stehen still, ihre Daten in ihren eigenen Datenbanken bleiben. Sie laufen wieder, sobald sie zurückgesetzt sind (innerhalb der 7 Tage, auf dem Server mit `sudo -u vereinos-supervisor vos-supervisor update <id> --rollback --yes`) oder der Kern erneut aktualisiert ist. Was die Oberfläche von 2026.12.6 in dieser Lage genau zeigt, hält die Abnahme fest ([Abnahme auf der Debian-VM](abnahme-debian-vm.md), Punkt 8b).
- **Was der Rückweg des Kerns mitnimmt:** Der Kern-Rückweg spielt `core.db` vom Beginn des Kern-Updates zurück; damit gehen auch die Erlaubnisse für Fähigkeiten und der Merker der Übernahme. Ein späteres erneutes Kern-Update übernimmt den Offline-Betrieb wieder von selbst.
- **Überspringen:** Ein Verein auf 2026.12.5 oder 2026.12.6 darf das Umsteige-Release auslassen und direkt auf das Schnittstellen-Release gehen ([Versionen](versionen.md)). Die Übernahme des Offline-Betriebs hängt nicht an einer Versionsnummer, sondern nur daran, dass sie noch nicht gelaufen ist; das Schnittstellen-Release führt sie deshalb genauso aus.

## Entfernen und purge

```sh
sudo apt-get remove vereinos    # stoppt und deaktiviert Dienste und Backup-Timer, alle Daten bleiben
sudo apt-get purge vereinos     # löscht ebenfalls keine Daten und nennt, was übrig ist
```

`purge` entfernt die Einträge des Pakets (Dienst-Verknüpfungen, die Zeitstempel der Backup-Timer in `/var/lib/systemd/timers/`), aber nie Daten: `/var/lib/vereinos`, `/var/lib/vereinos-supervisor`, `/var/lib/vereinos-docker`, `/var/lib/vereinos-offsite`, `/var/cache/vereinos-supervisor`, `/var/backups/vereinos`, `/etc/vereinos` (mit `core.json`, der `backup-recipients.txt` und der `backup-offsite.json`, die nur die Administration anlegt), die Benutzer und ihre Einträge in `/etc/subuid` und `/etc/subgid` bleiben. Die Ausgabe nennt die verbliebenen Ordner und die Befehle zum Löschen. Wer wirklich alles entfernen will, macht **erst ein Backup** und dann von Hand:

```sh
sudo rm -rf /var/lib/vereinos /var/lib/vereinos-supervisor /var/lib/vereinos-docker /var/lib/vereinos-offsite /var/cache/vereinos-supervisor /var/backups/vereinos /etc/vereinos
sudo userdel vereinos && sudo userdel vereinos-supervisor && sudo userdel vereinos-offsite   # entfernt auch die Einträge in /etc/subuid und /etc/subgid
```

Vorbild ist YunoHost: Daten gehen nur mit ausdrücklicher Löschung.

## Fehlersuche

| Meldung oder Zustand | Abhilfe |
| --- | --- |
| `this is debian 12; VereinOS needs Debian 13` | Server mit Debian 13 neu aufsetzen; ein Upgrade von Debian 12 geht auch, ist aber Sache der Administration. |
| `checksum of … does not match SHA256SUMS` | Download kaputt: alle Dateien neu laden. |
| `FAILED` oder `no properly formatted checksum lines found` bei `sha256sum -c -` | Nicht installieren. `FAILED`: Download kaputt oder ausgetauscht. Keine Zeile: `SHA256SUMS` nennt die Datei nicht, ist also nicht die dieser Version. Den Ordner `vereinos-<version>` löschen und den Block noch einmal ausführen; bleibt der Fehler, als Sicherheitslücke melden ([SECURITY.md](../SECURITY.md)). |
| `mkdir: cannot create directory 'vereinos-…': File exists` | Ein früherer Versuch liegt noch da: `rm -r vereinos-<version>`, dann den Block noch einmal. |
| `Signature verification failed` oder `Could not verify signature` bei `ssh-keygen -Y verify` | Nicht installieren. Erst alle Dateien und `allowed_signers` (vom Tag `v<version>`) neu laden; bleibt der Fehler, ist `SHA256SUMS` nicht vom Release-Schlüssel signiert: als Sicherheitslücke melden ([SECURITY.md](../SECURITY.md)). |
| `get.sh: not a release build of get.sh` | `get.sh` aus dem Repository statt aus einem Release: den Befehl unter [Kurzer Weg](#kurzer-weg) mit der Adresse des Release nehmen. |
| `get.sh: could not download …` | Version im Befehl falsch, GitHub nicht erreichbar oder das Release nennt die Datei nicht. Version prüfen und den Befehl noch einmal ausführen. |
| `get.sh: the signature of SHA256SUMS is not valid` oder `get.sh: … does not match its line in SHA256SUMS` | Nicht installieren, es wurde nichts geändert. Den Befehl noch einmal ausführen; bleibt der Fehler, als Sicherheitslücke melden ([SECURITY.md](../SECURITY.md)). |
| `get.sh: apt-get update failed` oder `get.sh: apt-get could not install …` | Der Server erreicht die Debian-Quellen nicht: Netzwerk und `/etc/apt/sources.list` (bzw. `/etc/apt/sources.list.d/`) prüfen, dann den Befehl noch einmal. |
| `get.sh: please run as root` | Als root anmelden (Konsole des Anbieters oder `su -`) und den Befehl noch einmal; als normaler Benutzer am Ende der Pipe `sudo sh` statt `sh`. |
| `ssh-keygen: unknown option -- Y` | OpenSSH ist älter als 8.1; auf einem Rechner mit neuerem OpenSSH prüfen (Debian 13 hat 10.0). |
| `ss is missing` | Das Werkzeug fehlt auf einem minimalen Debian: `apt-get install -y iproute2` (siehe [Selbst prüfen](#selbst-prüfen-ausführlicher-weg), Block 1), dann `install.sh` noch einmal. |
| `port 80 is used by … already` (bzw. 443) | Ein anderer Webserver läuft, meist Apache oder nginx. Entweder VereinOS dahinter einrichten (den Befehl in einer Konsole starten und die Frage mit „j“ beantworten, oder `-p` anhängen, siehe [Hinter Apache oder nginx](#hinter-apache-oder-nginx)), oder den Webserver abschalten: `sudo systemctl disable --now apache2` (oder `nginx`). |
| `Without keyboard input I cannot ask` | Das Skript läuft ohne Terminal und müsste fragen, ob es das vorhandene Docker abschalten darf: den Befehl in einer Konsole starten oder `-y` anhängen. |
| `the system-wide Docker daemon has containers` | Auf dem Server laufen schon Container. VereinOS braucht einen eigenen Server. |
| `user namespaces are off`, `cgroup v2` oder `systemd is not running as PID 1` | Das liegt am Server-Typ (die Meldung sagt es): Manche günstigen Container-Server (OpenVZ, LXC) erlauben das nicht. Beim Anbieter eine virtuelle Maschine (KVM) mit Debian 13 bestellen, keinen Container. |
| `vos-docker` startet nicht | `sudo journalctl -u vos-docker`. Fehlt der Eintrag in `/etc/subuid`, `sudo dpkg-reconfigure vereinos`. |
| `vos-supervisor` startet nicht | Er braucht `vos-docker`: erst den reparieren, dann `sudo systemctl restart vos-supervisor`. |
| `vereinos: warning: the system-wide Docker daemon …` | Beim `apt-get install` ohne `install.sh` läuft noch der Docker-Daemon von `docker.io` als root. Ist `/var/lib/docker/containers` leer: `sudo systemctl disable --now docker.socket docker.service`. |
| `backups are off: no recipients …` im Journal | Es gibt noch keinen Backup-Schlüssel: im Browser einrichten (Verwaltung → Backup, „Backup einrichten“, oder Einrichtungsassistent, Schritt 5); für technisch Versierte `sudo vos-core backup keygen` (siehe [Backup](backup.md#einmalig-schlüssel-einrichten)). |
| `vos-supervisor-backup` fehlgeschlagen | `sudo journalctl -u vos-supervisor-backup`: Die letzte Zeile nennt `failed: <ids>`, die Zeilen davor den Grund je Modul. Läuft `vos-docker` nicht, scheitert der Lauf sofort. |
| Kein Einmal-Code | `sudo journalctl -u vos-core`. Gibt es schon ein Administrationskonto, gibt es keinen Code; sonst `sudo systemctl restart vos-core` für einen neuen. |
| `vos-core` startet nicht, Exit-Code 2 | Konfiguration falsch, die Meldung nennt Schlüssel und Wert (siehe [Konfiguration](konfiguration.md#fehlermeldungen-und-exit-codes)). |
| Browser meldet „zu viele Weiterleitungen“ | Ein Reverse-Proxy schreibt den `Host`-Header um: `Host` unverändert weitergeben (nginx: `proxy_set_header Host $host;`) oder den Proxy in `trusted_proxies` eintragen (siehe [Reverse-Proxy](konfiguration.md#reverse-proxy)). |
| Welche Version läuft? | `vos-core --version` (ebenso `vos-supervisor --version`, `vos --version`). |
| `ERR_SSL_PROTOCOL_ERROR` („Diese Website kann keine sichere Verbindung bereitstellen“) oder eine Zertifikatswarnung auf der Adresse eines **neu hinzugefügten Moduls** | **Kein Fehler, nur Warten.** Jedes Modul bekommt eine eigene Adresse mit eigenem Zertifikat. VereinOS sieht neue Adressen nur alle paar Minuten und bestellt es dann bei Let's Encrypt; bis dahin ist die Seite bis zu **5 Minuten** nicht erreichbar (gemessen: 1 bis 5 Minuten). Im Fenster nach dem Hinzufügen sind „Öffnen“ und „Einstellungen jetzt vornehmen“ bis dahin gesperrt. Die Knöpfe „Öffnen“ in der Modulliste und im Anwendungsmenü sind es in 2026.12.6 noch nicht: nach dem Hinzufügen 5 Minuten warten, dann die Seite neu laden. Ändert sich nach 15 Minuten nichts, siehe die nächste Zeile. |
| Zertifikat kommt nicht | Siehe [TLS, Fehlersuche](tls.md#fehlersuche); meist DNS oder die Firewall beim Anbieter. |

## Test- und Produktionsinstanz

Eine Testinstanz ist vorerst ein eigener Server mit eigener Domain (z. B. `test.verein.example`) und einer ganz normalen Installation wie oben. Mehrere Instanzen auf einem Server (`vos-core@test`) kommen später: Mit ACME braucht jeder Kern Port 80 und 443 für sich, und einen gemeinsamen Eingang oder eine SNI-Weiterleitung gibt es noch nicht. Die rote Markierung der Testinstanz und der Transport Test → Produktion gehören zu #19.

## Release bauen (Maintainer)

Vorher bei ghcr.io anmelden, wie unter [Modul-Images veröffentlichen](#modul-images-veröffentlichen-maintainer) beschrieben.

```sh
./scripts/release <version>
./scripts/release --no-publish <version> # Probelauf: nichts wird veröffentlicht
```

Ein Sicherheitsupdate auf einer älteren Linie entsteht auf dem Branch `release/YYYY.M`, wie unter [Hotfix-Weg](versionen.md#hotfix-weg) beschrieben.

Braucht nur Docker mit buildx (und Git). Das Skript

- verlangt eine Version `YYYY.M.N` und einen sauberen Git-Stand (`git status` leer), sonst bricht es ab. Gibt es schon das Tag `v<version>`, muss es auf den aktuellen Commit zeigen; das Tag selbst setzt der Maintainer, die Paketversion ist `<version>` ohne `v`;
- baut die **Modul-Images** aller Module, deren `module.json` ein `image` hat, für `linux/amd64` und `linux/arm64` (siehe [Modul-Images](#modul-images)), veröffentlicht sie unter `<image>:<Modulversion>` und schreibt die Digests der Multi-Arch-Indizes mit [`packaging/write-pins`](../packaging/write-pins) als `module-images.json` ins Paket. Fehlt einem dieser Module der Digest, entsteht kein Release;
- baut aus `git archive HEAD` (nie aus ignorierten Dateien des Checkouts) die Oberfläche in `node:22` (`pnpm install --frozen-lockfile && pnpm build`) und bricht ab, wenn danach `core/internal/webui/static/index.html` fehlt;
- baut `vos-core`, `vos` und `vos-supervisor` für amd64 und arm64 in `golang:1.27` mit `CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags "-s -w -buildid= -X …/internal/version.Version=<version>"`;
- schreibt mit [`packaging/notices`](../packaging/notices) `LICENSE-3RD-PARTY`: die Lizenztexte aller Go-Module der drei Programme (für amd64 und arm64, aus `go list -deps`), der Go-Standardbibliothek und der npm-Pakete der Oberfläche (`pnpm list --prod` für `@vereinos/app` und `@vereinos/topbar`), sortiert und ohne Zeitstempel. Fehlt einem Fremdteil die Lizenzdatei und steht es nicht begründet in `packaging/notices/exceptions.txt`, bricht der Bau ab;
- packt je Architektur ein `.deb` mit [`packaging/build-deb`](../packaging/build-deb) in `debian:13` (`dpkg-deb --root-owner-group`, kein weiteres Werkzeug in der Lieferkette) und prüft beide mit `lintian` (Fehler und Warnungen brechen ab; begründete Ausnahmen in [`packaging/lintian-overrides`](../packaging/lintian-overrides));
- prüft die Units mit [`packaging/check-units`](../packaging/check-units) in `debian:13`: `systemd-analyze verify` ohne jede Meldung für alle sieben Units, und `systemd-analyze security` bewertet beide Backup-Dienste mindestens so gut wie `vos-core.service`;
- schreibt mit [`packaging/sbom`](../packaging/sbom) je Programm eine SBOM im Format CycloneDX 1.6 (JSON): `vos-core.cdx.json` (Go-Module beider Architekturen aus `go version -m` und die npm-Pakete der eingebauten Oberfläche), `vos.cdx.json` und `vos-supervisor.cdx.json` (Go; `vos-supervisor` dazu das Debian-Paket `busybox-static` als `pkg:deb/debian/busybox-static` ohne Version, denn es gilt die auf dem Server installierte, siehe [Terminal](supervisor.md#terminal)). Jede Komponente hat eine purl (`pkg:golang/…`, `pkg:npm/…`), Go-Module ihren `h1:`-Hash als Eigenschaft `go:h1`, npm-Pakete SHA-512 aus `web/pnpm-lock.yaml` und die Lizenz aus ihrer `package.json`; dazu die Go-Standardbibliothek (`pkg:golang/stdlib@…`). Zeit ist `SOURCE_DATE_EPOCH`, es gibt keine zufällige Seriennummer;
- legt alles in `dist/<version>/` ab: `vereinos_<version>_{amd64,arm64}.deb`, `install.sh`, `get.sh` (mit eingebauter Version: die Zeile `VOS_VERSION=@VERSION@` ersetzt `sed`, danach bricht der Bau ab, wenn nicht genau diese eine Zeile ersetzt ist oder `@VERSION@` übrig bleibt), `LICENSE-3RD-PARTY`, die drei `*.cdx.json`, `module-images.json`, `SHA256SUMS` (über Pakete, `install.sh`, `get.sh`, `LICENSE-3RD-PARTY`, `module-images.json`, SBOMs und `BUILDINFO`) und `BUILDINFO` (Commit, Versionen von Go, Node und pnpm, Digests der Bilder samt `Image-Buildkit`, `Module-Images: published` bzw. `unpublished` und je Modul `Image-Module-<id>: <image>:<Modulversion>@<digest>`, Prüfsummen von `web/pnpm-lock.yaml` und `go.sum`). Signiert wird danach getrennt (siehe [Signieren](#signieren)); `scripts/release` braucht keinen Schlüssel.

### Modul-Images

Der Supervisor installiert ein Katalog-Modul nur mit Pin (`image.json` im Paket, sonst `not_pinned`, siehe [Pin](supervisor-schnittstelle.md)). Deshalb baut `scripts/release` die Images selbst:

- je Modul mit `image` in `module.json`: `docker buildx build --platform linux/amd64,linux/arm64 -f modules/<id>/Dockerfile` aus `git archive HEAD`, mit `--build-arg VERSION=<Modulversion>` und `SOURCE_DATE_EPOCH`, ohne Provenance und SBOM-Attestierung (`--provenance=false --sbom=false`; die SBOM liegt im Image unter `/sbom.cdx.json`);
- mit einem eigenen buildx-Builder `vereinos-release` (Treiber `docker-container`), dessen BuildKit per Digest gepinnt ist (`BUILDKIT_IMAGE` im Skript). Das Skript legt ihn an, wenn er fehlt, und bricht ab, wenn ein vorhandener ein anderes BuildKit hat (dann `docker buildx rm vereinos-release`). Die Stufen `web` und `build` der Dockerfiles laufen mit `--platform=$BUILDPLATFORM` auf dem eigenen Rechner, Go übersetzt per `GOARCH=$TARGETARCH` für das Ziel: kein QEMU nötig;
- reproduzierbar: Exporter mit `oci-mediatypes=true,compression=gzip,force-compression=true,rewrite-timestamp=true`, alle Zeitstempel aus `SOURCE_DATE_EPOCH`, Go mit `-trimpath -buildid=`. Der lokale Bau läuft mit `--no-cache`, denn `rewrite-timestamp` setzt nur spätere Zeiten auf `SOURCE_DATE_EPOCH` zurück: Eine Schicht aus dem Cache eines Baus mit älterer Epoche behielte ihre früheren Zeiten und änderte den Digest. Zwei Läufe auf demselben Commit ergeben dieselben Digests;
- **eigene Epoche je Modul:** `SOURCE_DATE_EPOCH` eines Modul-Images ist nicht die Zeit von HEAD, sondern die des letzten Commits, der eine seiner **Bau-Eingaben** geändert hat (`git log -1 --format=%ct HEAD -- <pfade>`, höchstens die Zeit von HEAD). Die Bau-Eingaben stehen in `modules/<id>/Dockerfile.inputs`, ein Pfad je Zeile ab Wurzel des Repositorys: jede `COPY`-Quelle des Dockerfiles (also auch gemeinsame Teile wie `go.mod`, `sdk/vosauth`, `packaging/notices`, `web/ui/src`, `web/pnpm-lock.yaml`) und der Ordner des Moduls mit Dockerfile und `Dockerfile.dockerignore`; Zeilen mit `!<glob>` lassen weg, was `Dockerfile.dockerignore` aus dem Kontext hält (Tests, Testdaten). `packaging/epoch_test.go` prüft, dass jede `COPY`-Quelle abgedeckt ist, kein Eintrag überzählig ist und jedes `!` in `Dockerfile.dockerignore` steht. Ein Commit, der keine Bau-Eingabe eines Moduls ändert (etwa nur `docs/`, `core/` oder `factory/`), ändert dessen Digest nicht; das Release kann dann die schon veröffentlichte Modulversion wiederverwenden. Ändert ein Commit eine Bau-Eingabe, ändert sich der Digest, und die Modulversion muss steigen (siehe unten). `BUILDINFO` nennt die Epoche je Modul (`Source-Date-Epoch-Module-<id>`), Pakete, Programme und SBOMs behalten die von HEAD (`Source-Date-Epoch`). Ein flacher Clone (`--depth`) kennt die Geschichte nicht; das Skript bricht dort ab;
- veröffentlicht nach dem lokalen Bau: Gibt es `<image>:<Modulversion>` schon in der Registry (`docker buildx imagetools inspect`), muss der Digest gleich sein – dann kein neuer Push, der Pin bleibt. Bei anderem Digest bricht das Release **vor** dem Push ab: Ein veröffentlichter Tag wird nie verschoben, Vereine und Pakete sehen für eine Modulversion immer denselben Code. Das gilt je Registry: Beim Umzug zu 2026.12.5 haben dieselben Modulversionen bei Codeberg (bis 2026.12.4) und bei ghcr.io verschiedene Digests, maßgeblich ist immer der Pin im Paket. Dann die `version` in `modules/<id>/module.json` erhöhen – am besten schon im Commit, der die Bau-Eingabe ändert ([CONTRIBUTING.md](../CONTRIBUTING.md#modul-image-festlegen)). Nach dem Push vergleicht das Skript den Digest der Registry mit dem lokalen;
- **Anmeldung:** Der Maintainer meldet sich vorher selbst an ([Modul-Images veröffentlichen](#modul-images-veröffentlichen-maintainer)). Das Skript liest, setzt oder zeigt nie Zugangsdaten; scheitert die Abfrage oder der Push an der Anmeldung, nennt es `docker login ghcr.io`. Fehlt ein Tag oder das ganze Paket noch (`not found`, `manifest unknown`, `name unknown`), pusht es; jede andere Antwort, etwa `denied` oder `unauthorized`, bricht vor dem Push ab;
- schreibt die Pins nach `dist/<version>/module-images.json` und in die Pakete (`/usr/share/vereinos/catalog/<id>/image.json`). Für die Pakete des Release gilt immer die frisch erzeugte Datei; den Checkout ändert das Skript nicht. Weicht sie von `packaging/module-images.json` ab, sagt das Skript am Ende, sie per Pull Request zu übernehmen ([CONTRIBUTING.md](../CONTRIBUTING.md#modul-image-festlegen)), damit `scripts/catalog-sign` und spätere Pakete dieselben Pins haben.

**`--no-publish`** baut dieselben Images (gleiche Exporter-Optionen, also gleicher Digest) als OCI-Archiv in den Arbeitsordner und pusht nichts, ohne Anmeldung. Das Ergebnis liegt in `dist/<version>-unpublished/`, `BUILDINFO` hat `Module-Images: unpublished`, und das Skript schließt mit „NOT published – do not sign, do not distribute“: Die Pakete pinnen Images, die niemand ziehen kann. `scripts/release-sign` signiert nur Ordner, deren `BUILDINFO` die Zeile `Module-Images: published` hat (auch über `VOS_RELEASE_DIR`).

Veröffentlichen, Pakete öffentlich stellen und ohne Anmeldung prüfen: [Modul-Images veröffentlichen](#modul-images-veröffentlichen-maintainer). Danach installiert der Katalog auf der Debian-VM Imkerei ohne `not_pinned`. Ein zweiter Lauf bricht nicht ab (gleicher Digest); ein geänderter Build bei gleicher Modulversion bricht vor dem Push ab.

**Lizenzhinweise.** Wer das Paket oder ein Modul-Image weitergibt, verbreitet auch fremden Code (Go-Module wie `modernc.org/sqlite` mit den Texten von SQLite und musl, npm-Pakete wie React). Deren Lizenzen (MIT, BSD, Apache-2.0, ISC) verlangen, dass ihr Text mitgeht. Das Paket legt `LICENSE-3RD-PARTY` deshalb nach `/usr/share/doc/vereinos/LICENSE-3RD-PARTY` (`copyright` verweist darauf), jedes Modul-Image hat `/LICENSE`, `/NOTICE` und `/LICENSE-3RD-PARTY` für sein Programm und seine Oberfläche. Ansehen etwa mit `docker create <image>` und `docker cp <container>:/LICENSE-3RD-PARTY .`.

**SBOM.** Der Cyber Resilience Act verlangt eine Stückliste (SBOM) je Produkt. Das Release legt sie je Programm als `*.cdx.json` bei, jedes Modul-Image trägt seine unter `/sbom.cdx.json` (Programm und Oberfläche, gebaut in der Go-Stufe des Dockerfiles wie `/LICENSE-3RD-PARTY`; Version und Zeit über `--build-arg VERSION=… --build-arg SOURCE_DATE_EPOCH=…`, ohne sie `dev` und 1970). Im Image ist sie über dessen Digest mit abgesichert und bleibt beim Image, wohin es auch kopiert wird; herausholen wie oben mit `docker cp <container>:/sbom.cdx.json .`. Einen Abhängigkeitsgraphen gibt es noch nicht: Das Programm hängt flach von allen Komponenten ab, weil `go version -m` keinen Graphen kennt. Wie der Generator arbeitet: [CONTRIBUTING.md](../CONTRIBUTING.md#lizenzhinweise-der-fremdteile).

Alle Zeitstempel kommen aus `SOURCE_DATE_EPOCH` = Zeit des Commits (bei Modul-Images die des letzten Commits auf ihre Bau-Eingaben, siehe oben), die Bilder sind per Digest im Skript gepinnt (wie alle Images in Skripten und Dockerfiles, ein Test in `packaging/digest_test.go` wacht darüber). Zwei Läufe auf demselben Commit ergeben byte-gleiche Pakete, eine byte-gleiche `LICENSE-3RD-PARTY`, byte-gleiche SBOMs und dieselben Modul-Image-Digests; prüfen mit einem zweiten Lauf und `diff` der beiden `SHA256SUMS`. Neue Bilder (etwa für ein Go-Update) trägt man bewusst mit neuem Digest im Skript ein ([CONTRIBUTING.md](../CONTRIBUTING.md#images-per-digest)).

Das Paket bringt `allowed_signers` als `/usr/share/vereinos/allowed_signers` mit; dagegen prüft der Supervisor den [signierten Modul-Katalog](supervisor-schnittstelle.md#signierter-katalog), den der Maintainer mit `scripts/catalog-sign` signiert ([CONTRIBUTING.md](../CONTRIBUTING.md#katalog-signieren)). `scripts/release` lädt nichts hoch: Nach dem Signieren veröffentlicht der Maintainer die Dateien aus `dist/<version>/` als GitHub-Release zum Tag `v<version>`, genau unter den Adressen aus den Installationsschritten (`https://github.com/vereinos/vereinos/releases/download/v<version>/…`). Noch nicht enthalten: APT-Repository, signierte Modul-Images (cosign) samt Provenance-Attestierung und eine Prüfung des Pakets selbst gegen den installierten Schlüssel (das Paket-Update bleibt Handarbeit mit `ssh-keygen -Y verify` wie oben).

### Modul-Images veröffentlichen (Maintainer)

Die Modul-Images liegen öffentlich unter `ghcr.io/vereinos/vereinos-<id>`. Zum Ziehen braucht niemand ein Konto, Vereine brauchen also keinen Token. Nur zum Hochladen meldet sich der Maintainer an. Die Befehle laufen im Ordner des Repositorys.

**1. Token anlegen, erst am Tag des Release.** Im Browser `https://github.com/settings/tokens/new?scopes=write:packages` öffnen. Das ist ein Token (classic) mit dem Recht `write:packages`; `read:packages` ist darin enthalten.

GitHub setzt bei diesem Token den Bereich `repo` zwingend mit, er lässt sich nicht abwählen. Der Token darf damit auch Code ändern, und zwar in allen Repositories, auf die das Konto Zugriff hat. Deshalb gilt für ihn:

- Laufzeit nur einen Tag: unter *Expiration* „Custom“ wählen und den nächsten Tag eintragen.
- Erst am Tag des Release anlegen, nicht auf Vorrat.
- Nie in eine Datei schreiben und nie als Argument eines Befehls eingeben (er stünde sonst im Shell-Verlauf), nur bei der Frage `Password:` in Schritt 2.
- Nach dem Hochladen sofort abmelden und den Token löschen (Schritt 5 und 6).

Nutzt die Organisation Single Sign-On, beim Token auf *Configure SSO* klicken und ihn für `vereinos` freigeben.

Später ersetzt ein Workflow in GitHub Actions diesen Token: Er baut und lädt mit dem `GITHUB_TOKEN` des Workflows hoch, der nur kurz gilt und nur Paketrechte hat. Dann braucht es keinen persönlichen Token mehr.

**2. Anmelden.** `<github-name>` durch den eigenen GitHub-Benutzernamen ersetzen:

```sh
docker login ghcr.io -u <github-name>
```

Docker fragt `Password:`. Erst jetzt den Token einfügen und Enter drücken. Docker blendet die Eingabe aus, es erscheint also nichts. Den Token nie direkt in den Befehl schreiben (etwa mit `-p`): Dann stünde er im Shell-Verlauf. Erwartete Ausgabe:

```
WARNING! Your credentials are stored unencrypted in '/home/<name>/.docker/config.json'.
…
Login Succeeded
```

Die Warnung erscheint nur ohne Credential-Helper (siehe unten). Kommt statt `Login Succeeded` eine Fehlermeldung: Bei `Cannot connect to the Docker daemon` läuft Docker nicht, also Docker starten. Bei `unauthorized` ist der Token falsch kopiert oder abgelaufen, also neu kopieren oder einen neuen Token anlegen und den alten löschen.

Docker speichert den Token. Mit einem Credential-Helper (`pass`, `secretservice`, `osxkeychain`, `wincred`) liegt er im Schlüsselbund des Systems. Ohne Helper liegt er nur base64-kodiert, also praktisch im Klartext, in `~/.docker/config.json`. Deshalb nach dem Hochladen sofort abmelden und den Token löschen (Schritt 5 und 6).

**3. Images bauen und hochladen.**

`<version>` ist die Version des Release, etwa `2026.12.5`:

```sh
./scripts/release <version>
```

Der Lauf dauert je nach Rechner einige Minuten bis über eine halbe Stunde; das Fenster so lange offen lassen. Erwartete Ausgabe je Modul unter `→ module images`: eine Zeile `<id>: ghcr.io/vereinos/vereinos-<id>:<Modulversion> …` und, wenn das Image schon da ist, `already published with this digest`. Beim ersten Lauf gibt es Tag und Paket auf ghcr.io noch nicht; ghcr.io antwortet dann mit `not found` oder `manifest unknown`. Das ist normal: Das Skript wertet es nicht als Fehler und lädt das Image hoch. Davon sieht man normalerweise nichts.

Bricht das Skript mit `denied` oder `unauthorized` ab, darf der Token nicht schreiben: In der Liste der Tokens prüfen, ob `write:packages` gesetzt und der Token nicht abgelaufen ist, bei SSO ob er freigegeben ist. Sonst einen neuen Token anlegen, den alten in der Liste sofort löschen und Schritt 2 wiederholen.

**4. Pakete öffentlich stellen.** Ein neues Paket ist auf ghcr.io zuerst privat. Das ist einmal je Paket nötig, spätere Versionen bleiben öffentlich. Für jedes der fünf Module (`beitraege`, `chat`, `finanzen`, `imkerei`, `spenden`):

1. `https://github.com/orgs/vereinos/packages` öffnen. Ein Paket erscheint erst nach seinem ersten Push; sonst die Seite neu laden.
2. Das Paket `vereinos-<id>` öffnen, rechts *Package settings*.
3. Unten unter *Danger Zone* auf *Change visibility* klicken, *Public* wählen. GitHub verlangt zur Bestätigung den Paketnamen: `vereinos-<id>` eintippen und bestätigen. Ist *Public* ausgegraut, erlaubt die Organisation noch keine öffentlichen Pakete: unter `https://github.com/organizations/vereinos/settings/packages` öffentliche Pakete erlauben (das darf nur, wer die Organisation besitzt) und zurück zu diesem Schritt.
4. Auf der Seite des Pakets mit *Connect repository* das Repository `vereinos/vereinos` verknüpfen. Dann zeigt das Paket README und Lizenz des Projekts.

**5. Ohne Anmeldung prüfen.** Erst abmelden, damit die Prüfung wirklich zeigt, was ein Verein ohne Konto sieht:

```sh
docker logout ghcr.io
```

Erwartete Ausgabe:

```
Removing login credentials for ghcr.io
```

Dann alle fünf Module prüfen. Die Modulversion steht in `modules/<id>/module.json` im Feld `version`; die Schleife liest sie dort und vergleicht den Digest mit `dist/<version>/module-images.json`. In der ersten Zeile `2026.12.5` durch die Version des Release ersetzen:

```sh
release=2026.12.5   # anpassen: Version des Release
for id in beitraege chat finanzen imkerei spenden; do
  v=$(sed -n 's/^  "version": "\(.*\)",$/\1/p' "modules/$id/module.json")
  ref="ghcr.io/vereinos/vereinos-$id:$v"
  digest=$(docker buildx imagetools inspect --format '{{printf "%s" .Manifest.Digest}}' "$ref")
  platforms=$(docker buildx imagetools inspect "$ref" | grep -cE 'Platform: +linux/(amd64|arm64)$')
  if grep -qF "\"$id\": {\"version\": \"$v\", \"digest\": \"$digest\"}" "dist/$release/module-images.json" && [ "$platforms" = 2 ]; then
    echo "$id $v: ok"
  else
    echo "$id $v: PROBLEM (digest ${digest:-none}, $platforms platforms)"
  fi
done
```

Erwartete Ausgabe, mit den Modulversionen aus `module.json`:

```
beitraege 2026.12.0: ok
chat 2026.12.0: ok
finanzen 2026.12.0: ok
imkerei 2026.12.0: ok
spenden 2026.12.0: ok
```

Ist ein Paket noch privat, steht davor eine Fehlermeldung von Docker, etwa `ERROR: … unauthorized`, `denied` oder `not found`, und die Zeile lautet `PROBLEM (digest none, 0 platforms)`. Dann Schritt 4 für dieses Paket wiederholen. Ein anderer Digest als in `dist/` heißt: Das Image ist nicht das aus diesem Lauf; nicht signieren und den Lauf prüfen.

**6. Token löschen.** Gleich nach der Prüfung unter `https://github.com/settings/tokens` beim Token auf *Delete* klicken. Besteht der Verdacht, dass der Token in fremde Hände geraten ist (etwa weil er in einem Chat, einer Datei oder dem Shell-Verlauf steht), ihn sofort dort löschen; er gibt Schreibzugriff auf Code.

**7. Pins übernehmen.** Weicht `dist/<version>/module-images.json` von `packaging/module-images.json` ab, sagt das Skript es am Ende. Dann die neue Datei übernehmen (Beispiel für `2026.12.5`):

```sh
git switch -c release-pins-2026.12.5
cp dist/2026.12.5/module-images.json packaging/module-images.json
git add packaging/module-images.json
git commit -m "Pin module images of 2026.12.5"
```

Den Branch pushen und einen Pull Request öffnen. Er muss gemergt sein, bevor `scripts/catalog-sign` läuft ([CONTRIBUTING.md](../CONTRIBUTING.md#katalog-signieren)), sonst signiert der Katalog die alten Pins. Danach wie unter [Signieren](#signieren) weiter.

### Signieren

Nach `scripts/release` signiert der Maintainer `SHA256SUMS` auf seinem eigenen Rechner:

```sh
./scripts/release-sign <version>                         # Schlüssel ~/.ssh/vereinos-release
./scripts/release-sign <version> ~/.ssh/vereinos-release.pub   # Schlüssel im ssh-agent
```

Das Skript braucht OpenSSH 8.1 oder neuer und

- prüft, dass `dist/<version>/SHA256SUMS` da ist (sonst Exit-Code 2) und der öffentliche Schlüssel (`<schlüssel>.pub` bzw. die `.pub` selbst) in [`packaging/allowed_signers`](../packaging/allowed_signers) steht. Fehlt er, bricht es mit seinem Fingerabdruck und der fertigen Zeile ab; die kommt per Pull Request ins Repository, gemergt **vor** dem Tag `v<version>`, denn Nutzer laden `allowed_signers` vom Tag;
- signiert mit `ssh-keygen -Y sign -n vereinos-release` (die Passphrase fragt `ssh-keygen` selbst, das Skript liest den privaten Schlüssel nie) und schreibt `dist/<version>/SHA256SUMS.sig`;
- prüft die neue Signatur sofort mit `ssh-keygen -Y verify` gegen `allowed_signers` und löscht sie, wenn das scheitert.

Den [Modul-Katalog](../CONTRIBUTING.md#katalog-signieren) signiert `scripts/catalog-sign` mit demselben Schlüssel. Es braucht zusätzlich Docker und einen vollständigen Klon, keinen Teilklon (Partial Clone): Ein präparierter Teilklon holt fehlende Objekte nach und startet dabei einen Befehl aus seiner Konfiguration. Deshalb bricht das Skript ab (Exit-Code 1), sobald `extensions.partialclone`, `remote.<name>.promisor` oder `remote.<name>.partialclonefilter` gesetzt ist, unabhängig von der Git-Version. Das zusätzlich gesetzte `GIT_NO_LAZY_FETCH` wertet Git erst seit den Sicherheits-Releases vom 14.05.2024 aus (ab 2.39.4, 2.40.2, 2.41.1, 2.42.2, 2.43.4, 2.44.1 bzw. 2.45.1 oder mit Rückportierung der Distribution). Nur signieren, wenn keine Fabrik-Jobs laufen.

Das Skript signiert nur, wenn `BUILDINFO` die Zeile `Module-Images: published` enthält. Einen Ordner aus `scripts/release --no-publish` (`Module-Images: unpublished`), einen ohne `BUILDINFO` oder ohne diese Zeile signiert es nicht (Exit-Code 1). `SHA256SUMS` ändert sich dabei nicht, die Reproduzierbarkeit bleibt. Hochgeladen werden alle Dateien aus `dist/<version>/` und `SHA256SUMS.sig`.

Der Release-Schlüssel ist ein eigener Ed25519-Schlüssel mit Passphrase, nur für Releases (`ssh-keygen -t ed25519 -f ~/.ssh/vereinos-release -C "VereinOS release signing"`); der private Teil verlässt den Rechner des Maintainers nie. Der Namensraum `vereinos-release` sorgt dafür, dass eine Git- oder Login-Signatur mit demselben Schlüssel nicht als Release-Signatur durchgeht, und `allowed_signers` erlaubt den Schlüssel nur für diesen Namensraum und `vereinos-catalog` (den [signierten Modul-Katalog](supervisor-schnittstelle.md#signierter-katalog)). Aktueller Schlüssel: `SHA256:Y5a25cbBI8cWEgqUt4rG6qW1/uMIYf9FIVVLKOgzcxE`. Ein Schlüsselwechsel geht in zwei Releases, jeweils als Pull Request auf `allowed_signers` mit Hinweis in den Release-Notizen und in `SECURITY.md`: erst die neue Zeile dazu (dieses Release noch mit dem alten Schlüssel signiert), dann die alte Zeile raus. Denn das [automatische Kern-Update](#automatisch-mit-rückweg) prüft gegen das `allowed_signers` des installierten Pakets: Ein Release mit einem Schlüssel, der dort noch fehlt, lehnt es ab (`signature_invalid`). Ist ein Schlüssel kompromittiert, steht er in [`SECURITY.md`](../SECURITY.md#schlüsselwechsel-und-widerruf) als widerrufen, und die unterstützten Releases werden neu signiert, denn die `allowed_signers` alter Tags erlauben ihn weiter.

Seit 2026.12.6 steht ein [Ersatzschlüssel](../SECURITY.md#ersatzschlüssel) schon in `allowed_signers`. Geht der Release-Schlüssel verloren oder wird er gestohlen, signiert der Maintainer mit ihm; bei Installationen ab 2026.12.6 läuft das Update dann ohne Zwischenrelease. Das nächste Release entfernt die alte Zeile und nennt einen neuen Ersatzschlüssel.

## Abnahme

Automatisch prüft `scripts/release` bei jedem Bau beide Pakete mit `lintian` und die systemd-Units mit [`packaging/check-units`](../packaging/check-units); `./scripts/check` führt die Installations- und Update-Blöcke dieser Anleitung aus (`TestInstallGuide` in [`packaging/guide_test.go`](../packaging/guide_test.go)). Vor jedem Release läuft außerdem die Checkliste [Abnahme auf einer Debian-13-VM](abnahme-debian-vm.md); ihr Ergebnis steht in den Release-Notizen. Pflicht vor dem nächsten Release ist darin [Schritt 13, Herkunft der Module](abnahme-debian-vm.md#13-herkunft-der-module-prüfen-pflicht), mit echtem Supervisor und echtem Docker: Ohne diese Prüfung kein Release.
