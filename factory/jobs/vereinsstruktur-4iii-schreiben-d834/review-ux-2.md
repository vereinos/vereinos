# UX-Review Runde 2
Geprüft: Commit 3ca77499 (members.go, client.go, main.go, cli.md, rollen.md, mitglieder.md) gegen review-ux-1.md.

## Befunde
1. [behoben] `vos members add --department/--fee-type` – vorhanden, in Hilfe und cli.md beschrieben, `--fee-type` ohne `--department` = Exit 2, 400 `department_id = required` wird zu einem Satz mit dem nächsten Schritt („add --department <id> (see vos departments list)“). Doku in rollen.md Schritt 3 passt dazu.
2. [behoben] Bares 403 – der Text nennt jetzt Recht fehlt, weitere Abteilung außerhalb und Konto und verweist auf jemanden mit dem Recht für den ganzen Verein, ohne Grund zu verraten. Die Entscheidung, den Kern nicht zu ändern, ist datenschutzrechtlich richtig und in rollen.md erklärt. Die Tabelle „Meldungen und was zu tun ist“ deckt alle Fälle ab, die Meldungstexte stimmen mit der CLI überein.
3. [behoben] `-` in `departments list` – in Hilfe und cli.md erklärt.
4. [behoben] Alltagssprache – „Kurz gesagt“ in rollen.md und Einleitungssatz in mitglieder.md stehen vorn; Pflichten (a)–(c) nur noch im technischen Absatz.
5. [behoben] Teilnummern in den geänderten Abschnitten entfernt; Schritt 3 sagt „in der Oberfläche noch nicht, nur über API/Kommandozeile“.
6. [niedrig] `core/cmd/vos/client.go` (`bareForbidden`) – der Text ist lang (zwei Sätze, Semikolons) und sagt „ask an administrator“ und danach „someone with the right for the whole club“. → Bei Gelegenheit kürzen, z. B. „not allowed: this needs a role for the whole club (the member may belong to another department or have an account)“. Nicht blockierend.
7. [niedrig] docs/rollen.md Tabelle – Die Meldungen stehen englisch, wie `vos` sie ausgibt; die Spalte „Was tun“ ist deutsch. Das ist stimmig, aber ein Satz „vos gibt englisch aus“ würde Lesern helfen. Nicht blockierend.

Positiv: Begriffe in CLI, Hilfe und Doku stimmen überein; die Fehlermeldung bei fehlender Abteilung nennt den Befehl zum Nachschlagen; der Datenschutz bei 403 bleibt gewahrt.

Urteil: OK
