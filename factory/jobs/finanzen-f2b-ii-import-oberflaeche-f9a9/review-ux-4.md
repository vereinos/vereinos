# UX-Review Runde 4

Geprüft: nur Commit `affb3c8f` gegen review-ux-3.md Befund 1, abgeglichen mit `store/imports.go` (`importTx`, `importAccounts`, `importBalances`) und `store/counts.go` (`checkDayCounted`). Tests und Browsercheck nicht selbst ausgeführt.

## Stand Runde 3, Befund 1 (mittel, `day_counted` führt in Differenz)

Behoben.

- Keine Differenz: Der Bestand danach ist Anfangsbestand + schon Gebuchtes + Import. Eine übersprungene, nicht gezählte Zeile fehlt darin, steckt aber im Excel-Endbestand. "Einnahme abziehen, Ausgabe dazurechnen" hat das richtige Vorzeichen.
- Richtige Bestände: Das Nachbuchen von Hand bringt den Betrag wieder hinein. Gesperrt sind nur Tage vor einer Zählung (`counted_on > day`), "mit einem Tag ab der letzten Zählung" ist also buchbar.
- Zeile steckt in der Zählung: Sie bleibt übersprungen und im Endbestand, die Kasse hat den Betrag über die Zählung. Nichts wird doppelt gebucht.
- de und en sagen dasselbe, die Hilfe `#endbestand` nennt die Regel in beiden Sprachen.

## Befunde

Alle niedrig, als Folgezeile geeignet.

1. [niedrig] `import.code.day_counted`, Hilfe `#endbestand` – Bei einer Umbuchung trifft die übersprungene Zeile zwei Konten mit umgekehrtem Vorzeichen; "Einnahme/Ausgabe" sagt das nicht. Ein Fehler fällt als Differenz auf (beim Gegenkonto nur, wenn dort ein Endbestand eingetragen ist). → Ergänzen: "Bei einer Umbuchung gilt das für beide Konten."
2. [niedrig] `import.balances.check.skipped` – Nach dem Überspringen ist die Meldung `day_counted` nicht mehr zu sehen; die Prüfliste im Schritt Endbestände wiederholt die Regel nicht. → Dort ergänzen: "Steht eine davon in deinem Excel-Endbestand und ist noch nicht gebucht, nimm ihren Betrag heraus."
3. [niedrig] Hilfe `#endbestand`, neuer Absatz – Er sagt nicht, dass eine Zeile, die schon in einer Kassenzählung steckt, als gebucht gilt, und nennt das Nachbuchen von Hand nicht. → Einen Satz ergänzen.

Urteil: OK
