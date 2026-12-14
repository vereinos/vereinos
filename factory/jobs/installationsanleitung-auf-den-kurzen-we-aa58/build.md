## Runde 1
Status: FERTIG
Commits: 962d727c6 Lead the install guide with get.sh and release 2026.12.5
Geändert:
- `docs/installation.md` – „Ablauf für Laien“ mit dem kurzen Weg als Schritt 2 (ein Befehl, dann DNS mit Prüfung, dann Browser und Einmal-Code); Absatz „gilt für 2026.12.4“ und alle Kästen und Tabellenvermerke „nächstes Release / noch nicht in 2026.12.4“ entfernt, die Inhalte stehen im Präsens. Reihenfolge jetzt: Voraussetzungen → Kurzer Weg → Selbst prüfen (ausführlicher Weg) → Was `install.sh` tut. Kurzer Weg mit festem Befehl `…/v2026.12.5/get.sh | sh` plus Hinweis auf neuere Releases, „Was du siehst“ (erwartete Ausgabe), „Fragen im Terminal“ (vorher „Fragen statt Optionen“). Ausführlicher Weg: Block 1 Programme, Block 2 mit `v=2026.12.5`, ohne Domain-Zeile und ohne Domain-Wächter, Ende `sudo sh install.sh --deb $deb` (install.sh fragt selbst); Signatur gegen `allowed_signers` vom Tag und je Datei ihre Zeile in `SHA256SUMS` unverändert. „Signatur prüfen“ ist jetzt eine Unterüberschrift (`#signatur-prüfen`), auf die der get.sh-Abschnitt verweist. Fehlersuche: Zeile `port 80 is in use` (nur 2026.12.4) entfernt, Verweise auf den neuen Anker.
- `packaging/guide_test.go` – sucht den Block unter „## Selbst prüfen (ausführlicher Weg)“, erwartet `sudo sh install.sh --deb <deb>` und keinen Domain-Bezug im Block; neue Prüfung `checkShortWayFirst`: „Kurzer Weg“ steht vor dem ausführlichen Weg, und jeder get.sh-Befehl dort nennt dieselbe Version wie `v=` im Block.
- `README.md` – Installation mit dem einen Befehl (2026.12.5), Versionsangaben auf 2026.12.5, „Was ihr braucht“ spricht von einem Befehl in der Konsole statt Befehlsblock per SSH.
- `SECURITY.md` – Anker auf `#selbst-prüfen-ausführlicher-weg`; Sicherheitsupdates der Linie heißen ab `2026.12.6`.
- `docs/versionen.md` – gültig ab dem ersten veröffentlichten Release 2026.12.5; Sicherheitsupdates darauf `2026.12.6`, `2026.12.7` …
- `docs/konfiguration.md` (2 Stellen), `docs/stand.md` – Satz „bis 2026.12.4 war der Standard Codeberg“ entfernt (es gibt keine Installationen mit 2026.12.4).
Prüfungen: ./scripts/check – grün. `TestInstallGuide` zusätzlich einzeln mit `VOS_TEST_RELEASE_SIGN=1` auf dem Host: 18 Teilfälle (Install und Update × 9 Fälle) grün.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Prüfstärke des Tests: Alle neun Manipulationsfälle (geändertes Paket, alte signierte SHA256SUMS, fehlende Zeile, fremder Schlüssel, keine Signatur, keine SHA256SUMS, kein allowed_signers, vorhandener Ordner, Erfolgsfall) laufen weiter für Install- und Update-Block. Weggefallen sind nur die drei Fälle zum Domain-Wächter (Zeile fehlt, Platzhalter, `.example`), weil es den Wächter und die Domain-Zeile im Block nicht mehr gibt; stattdessen prüft der Test, dass der Block die Domain gar nicht berührt.
- `packaging/get.sh` unverändert: `VOS_VERSION=@VERSION@`, `scripts/release` (Z. 273–280) setzt die Version beim Bau und bricht ab, wenn sie fehlt. `dist/` und Release-Notizen nicht angefasst.
- Bewusst gelassen (historisch, für Maintainer): `CONTRIBUTING.md:220` und `docs/installation.md` (Modul-Images) „bei Codeberg (bis 2026.12.4)“ – dort lagen tatsächlich Images mit anderen Digests; `web/app/src/pages/admin-backup-restore.test.tsx` (Testdaten); alles unter `factory/` (Historie der Jobs, Backlog, Stand).
- Fester Befehl mit `v2026.12.5` im Kurzen Weg und im README: Nach dem nächsten Release müssen beide Stellen und `v=` mitgezogen werden; der Test erzwingt, dass Kurzer Weg und Block dieselbe Version nennen (README nicht).
- Die erwartete Ausgabe „Good "vereinos-release" signature for release@vereinos with ED25519 key SHA256:…“ ist die Meldung von `ssh-keygen -Y verify`; „signed by the release key …“ die von get.sh (Z. 204).

## Runde 2
Status: FERTIG
Commits: 4ee96cf1c Make the short install way readable for club boards
Geändert:
- `docs/installation.md` – Kopf: Fenster offen lassen (DNS-Einträge und Einmal-Code stehen dort), DNS beim Domain-Anbieter im Kundenbereich anlegen, einige Minuten Wartezeit, `verein.example` als Platzhalter für die eigene Domain erklärt. Voraussetzungen: drei Laien-Punkte (Server mit Debian 13 und 2 GB, eigene Domain, Zugang als root mit Erklärung von „root“). Technisches steht unter „### Technische Voraussetzungen“. „Ohne Domain“ ist als Weg zum Ausprobieren beschrieben, mit Link statt „siehe unten“. Kurzer Weg: ein Befehl als DER Befehl, `sudo: not found` mit einem Satz. „Was du siehst“ erklärt deutsche oder englische Meldungen, mit Übersetzung der englischen Zitate. Neu: der Satz „Fertig ist es, wenn …“ und „Wenn etwas nicht klappt“ (Nothing was changed ist kein Schaden, Meldung abschreiben, Fehlersuche, Befehl wiederholen, Kontakt). „### Fragen im Terminal“ ist jetzt eine eigene Unterüberschrift. Unter „### Für Technik-Interessierte“ stehen die gehärtete Fassung als Alternative, Optionen, Sprache, „Was get.sh tut“ und „#### Was der kurze Weg weniger schützt“ (vorher ein Kasten, jetzt eine Überschrift mit Anker für das README).
- `README.md` – „root“ und „DNS-Einträge“ in je einem Halbsatz erklärt. „ab Release 2026.12.5, dem ersten veröffentlichten“ steht nur noch einmal. Hinweis auf neuere Releases. Kurzer Befehl plus Link auf „Was der kurze Weg weniger schützt“ (Security-Befund 1).
Prüfungen: ./scripts/check – grün (inkl. „test release-sign“ auf dem Host); `TestInstallGuide` einzeln mit `VOS_TEST_RELEASE_SIGN=1` auf dem Host: 19× PASS (Elterntest + 18 Teilfälle). `guide_test.go` musste ich nicht ändern: Die Abschnittsnamen „## Kurzer Weg“ und „## Selbst prüfen (ausführlicher Weg)“ sind gleich geblieben. Die gehärtete Fassung steht weiter zwischen den beiden und wird von `checkShortWayFirst` mit geprüft.
Review-Punkte:
- UX 1 (Fertig-Satz, Technik-Unterabschnitt) – behoben.
- UX 2 (Sprache der Meldungen, Nothing was changed) – behoben. Dass Wiederholen gefahrlos ist, steht im Code: In get.sh legt `mktemp -d` je Lauf einen neuen Ordner an, `trap 'cd / && rm -rf "$tmp"' EXIT` und `trap 'exit 2' HUP INT TERM` räumen auf (Z. 181–183). install.sh sagt selbst „a second run changes nothing that is already set up“ (Z. 4). Bei einem Fehler in apt-get meldet es „Run the command again; what is set up already stays.“ (Z. 369). Den Hinweis auf `dpkg --configure -a` nach `dpkg was interrupted` habe ich ergänzt. Das ist Verhalten von Debian, nicht von VereinOS.
- UX 3 (Fenster offen, Platzhalter, Minuten) – behoben.
- UX 4 (Voraussetzungen) – behoben.
- UX 5 (ein Befehl) – behoben. Die gehärtete Fassung steht nur noch als Alternative im Technikteil.
- UX 6 (README root, DNS) – behoben.
- UX 7 (Release doppelt, Releases-Hinweis) – behoben.
- UX 8 (`sudo: not found`) – behoben.
- UX 9 („siehe unten“ ohne Anker) – behoben.
- UX 10 (Verbindungsabbruch) – behoben, nur so weit im Code belegt (siehe UX 2).
- Security 1 (README) – behoben mit Link auf „Was der kurze Weg weniger schützt“.
Hinweise für Reviewer:
- Neue Anker: `#fragen-im-terminal`, `#technische-voraussetzungen`, `#für-technik-interessierte`, `#was-der-kurze-weg-weniger-schützt`. Alle internen Verweise darauf habe ich angepasst.
- „Der Code gilt 60 Minuten“ stammt aus dem Abschnitt „Was install.sh tut“. Die Liste der technischen Voraussetzungen deckt sich mit den Prüfungen von install.sh.
