# Security-Review Runde 1
## Befunde
1. [niedrig] web/app/src/locales/de.json:1110, 1137 – Die Hilfetexte nennen weiter `verein.example.de` als Beispiel-Subdomain. `example.de` ist nicht nach RFC 2606/6761 reserviert, sondern eine registrierte Domain eines Dritten. Damit ist das Ziel der Spec („Beispiele verweisen nur auf reservierte Domains“) nicht ganz erreicht. Akzeptanzkriterium 6 erfasst den Fall nicht (en.json nutzt bereits `club.example.org`). → Durch `verein.example.org` ersetzen (Z. 1137: „heißen die Namen „verein“ und „*.verein““ bleibt dann richtig). Alternativ als Folgezeile aufnehmen.
2. [niedrig] Hinweis außerhalb des Diffs: Die gestrichenen Abnahmeprotokolle mit Hardware-Angaben (Commit 1e58bf05 u. a.) stehen weiter in der Git-Historie. In 388 Commits steht außerdem ein Klarname im Autorenfeld, in den übrigen nur `oerm` (E-Mail überall `oerm@noreply.codeberg.org`). Mit dem öffentlichen Repository wird beides sichtbar. → Kein Umschreiben der Historie nötig, solange der Maintainer das bewusst so will; die Entscheidung vor dem Öffnen einmal festhalten.

Vermerk SECURITY.md: Die Änderung betrifft nur einen Link (`docs/supervisor.md#signierter-katalog` → `docs/supervisor-schnittstelle.md#signierter-katalog`). Der Anker existiert (`## Signierter Katalog`, Z. 148). Inhalt, Meldeweg, Fingerabdruck und Widerrufsregeln sind unverändert. Laut CONTRIBUTING braucht jede Änderung an SECURITY.md trotzdem die Freigabe einer zweiten Person. Das muss vor dem Merge geschehen und ersetzt dieses Review nicht.

## Ohne Befund geprüft
- Persönliche Angaben in geänderten Texten: Hardware-Angaben (CPU, Hypervisor, Kernel), Datumsprotokolle und Job-IDs sind aus installation.md und abnahme-debian-vm.md entfernt. Neu hinzugekommen ist nur „der Maintainer“ als Rolle. Im Diff stehen kein Name, keine private E-Mail und keine lokalen Pfade. Der Commit-Autor ist `oerm <oerm@noreply.codeberg.org>`.
- Beispiel-Domains: Alle neuen Werte sind reserviert (`example.org`, `verein.example`, `myclub.example`). Akzeptanz-grep 6 findet nichts.
- Mail-Tests: Der Header-Injection-Fall (`x\r\nBcc: …`) prüft weiter auf 400 bzw. `CodeInvalidChars`. „sender too long“ hat jetzt 262 > 254 Zeichen und meldet weiter `CodeTooLong`. Der Autorisierungsfall (Mitglied → 403) ist unverändert. `go test` für mail, packaging (TestInstallGuide) und TestMailThroughHandler läuft grün.
- desk.ts: Eine Variable wurde nur umbenannt, das Verhalten bleibt gleich.
- Release-Weg in installation.md: Er beschreibt korrekt, dass `scripts/release` nichts hochlädt und erst nach dem Signieren unter den Download-URLs der Anleitung veröffentlicht wird. Die Signaturprüfung mit `ssh-keygen -Y verify` bleibt in den Installationsschritten.
- Neuer VM-Schritt 10: Die Empfängerdatei wird auf `0666` gesetzt und danach ausdrücklich zurückgesetzt. `VOS_UPGRADE_WITHOUT_BACKUP=1` steht nur in der Testcheckliste.
- CONTRIBUTING: Sicherheitslücken laufen über SECURITY.md statt über Issues/PRs, die Lizenz ist EUPL-1.2. Alle sechs verlinkten Anker existieren weiter.
- Lieferkette: keine neuen Abhängigkeiten. Zugriff, Modulgrenzen, DSGVO und Härtung: Es gibt keine Code- oder Rechteänderung.
Urteil: OK
