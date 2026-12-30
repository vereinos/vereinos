# UX-Review Runde 1

Geprüft: Texte der Vorlage (Liste, Spalten, Recht, Zeilenfehler, Einträge in `records`), README der Vorlage, Doku, Hilfe von `scripts/gesamtlauf`. Die Kern-Oberfläche ändert sich nicht, „Später“ und „Jetzt nicht“ bleiben wie in Job 3. Namen und Texte sind verständlich, die Zeilenfehler sagen, was in der Tabelle zu tun ist. Geprüft am Code, nicht im Browser.

## Befunde
1. [niedrig] `templates/module/module.json`, Feld `borrower` – „Ausgeliehen von“ kann auch heißen „wer verliehen hat“. Die Listenbeschreibung sagt „an wen“, die Erklärung am Feld fängt das auf. → „Ausgeliehen an“ (en „Lent to“), passend dazu im Fehlertext in `loans.go`.
2. [niedrig] `templates/module/cmd/beispiel/loans.go`, Fehlertext zur Inventarnummer – Das häufigste Versehen dürfte ein Leerzeichen sein („INV 12“), es wird nicht genannt. → „… ohne Leerzeichen und Umlaute …“, en „no spaces“.
3. [niedrig] `loans.go`, ungültiges Datum – Deutsch nennt das Format („Tag.Monat.Jahr“), Englisch nicht. → Englisch ebenfalls mit Format.
4. [niedrig] `templates/module/README.md`, Schritt 3 – „löscht `loans.go`, `loans_test.go` und was `main.go` davon nutzt“ reicht nicht: `main_test.go` nutzt `openLoans` und `loansFile`, `module.json` hat noch `imports`, Recht und `contract: 3`, `records` den Eintrag `loans`. → Diese Stellen mit nennen.
5. [niedrig] `cmd/beispiel/main.go`, `records`, Löschfrist – „ruft der Kern /vos/erase auf“ landet im Verarbeitungsverzeichnis, das der Vorstand liest, und wird mit der Vorlage weiterkopiert. Der vorhandene Eintrag macht es schon so. → Bei Gelegenheit beide ohne Pfad formulieren: „Bis das Mitglied gelöscht wird; dann verschwindet der ganze Eintrag.“

## Zum Hinweis des Bauers (gesperrte Liste)
Kein Pflichteintrag fürs Backlog. Die Angabe „erst ‚Weiter‘ meldet die fehlende Zustimmung“ trifft so nicht zu: Laut `list-wizard.tsx` steht schon in Schritt 1 oben, über dem Dateifeld, der Kasten „Das fehlt noch“ mit dem Grund und entweder dem Knopf zum Zustimmen oder dem Satz, wer zustimmen kann und wo. „Weiter“ verweist nur noch einmal darauf („Es fehlt noch etwas … Mit ‚Später‘ erinnert dich der Schreibtisch“). Eine Datei wird dabei nicht gesendet. Das sichtbare Dateifeld ist höchstens eine kleine Unschönheit; wer will, kann es als [niedrig] notieren („Dateifeld und Vorlage bei gesperrter Liste unter dem Kasten zurücknehmen“; die Vorlage zum Herunterladen darf bleiben, damit man die Tabelle schon vorbereiten kann).

Urteil: OK
