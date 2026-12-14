# Security-Review Runde 3
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 2 (Ermäßigungen je Mitglied fehlten) ist an allen vier Stellen behoben. Hilfe de und en (Zeile 58), README (Zeile 132, mit `GET /api/member-reductions`) und Datenschutz-Doku (Zeile 55, Empfänger-Absatz) nennen jetzt Art, Zeitraum und Datum der Nachweisprüfung, ausdrücklich nie den Nachweis selbst. Hilfe und Datenschutz-Doku weisen darauf hin, dass schon die Art einer Ermäßigung auf die soziale Lage oder die Gesundheit schließen lassen kann. Die Datenschutz-Doku nennt dazu Art. 9 DSGVO. Das README nennt den Namen der Ermäßigung („Sozialtarif“), aber nicht den Rückschluss. Für die technische Beschreibung reicht das, die Texte für Verwaltung und Verantwortliche enthalten den Hinweis.
- Die Aussage „nie der Nachweis“ stimmt mit dem Code überein. `store.MemberReduction` (`store/data.go:46-53`) hat nur `id`, `member`, `reduction_id`, `valid_from`, `valid_to` und `proof_checked_on`. `listMemberReductions` (`api/handlers.go:305`) gibt genau diese Felder aus. Einen Nachweis speichert das Modul nicht.
- Die Routentabelle in build.md habe ich Zeile für Zeile mit `routes()` (`api/server.go:201-262`) verglichen. Es gibt genau 22 Routen mit `RightRead`, und die Tabelle führt alle 22 ohne Abweichung. Stichproben der gelieferten Felder:
  - `Mandate` gibt die IBAN verdeckt aus (`maskIBAN`).
  - `CollectionItem` gibt nur `••••`+last4 aus, dazu den Rückgabegrund.
  - `Prenotice` enthält Betrag und Fälligkeit.
  - `ChargeDetail` liefert Zahlungen mit Notiz und `created_by_sub`.
  
  Alles davon ist in den vier Texten unter „Zahlungen“, „Mandate … verdeckter IBAN“, „Vorabankündigungen“ und „Einzugsläufe mit Posten und Rückgabe-Grund“ abgedeckt. Ohne Personenbezug sind `me`, `fee-types`, `fee-rates` und `reductions`. Die Texte nennen jetzt alles Personenbezogene, was die 22 Routen liefern.
- `TestRolesDocumented` gleicht die `RightRead`-Routen in beide Richtungen ab. Eine neue lesende Route ohne Eintrag in `readRoutes` schlägt fehl, ebenso ein Eintrag ohne passende Route. Die Ermäßigungen sind in allen vier Dateien Pflichtaussage, auch der Hinweis auf soziale Lage und Gesundheit (Hilfe de/en, Datenschutz-Doku). Der Lauf `go test -run 'TestRolesDocumented|TestManifestRoleHints'` ist grün. Beide Hilfeseiten haben 60 Zeilen.
- Laut Entscheidung des Maintainers vom 2026-11-30 bleiben Kassenprüfer und Vorstand bei `beitraege.lesen`. Die Texte beschreiben das ehrlich. Das ist kein Befund.
- Commit 818e169f ändert nur die vier Texte und den Test. Code, Routen, Rechte, Manifest, Logs, Datenarten, Export und Löschung bleiben unverändert.
Urteil: OK
