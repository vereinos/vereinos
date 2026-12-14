# Code-Review Runde 1
Prüfungen: ./scripts/check – grün; `docker run --rm golang:1 go test -race -count=1 ./modules/imkerei/...` (CGO_ENABLED=1) – grün

## Befunde
Keine Befunde mit hoch oder mittel. Zur Dokumentation, ohne Änderungsbedarf:

1. [niedrig] `modules/imkerei/internal/score/score.go:131-146` – `round` bildet `math.Abs(v)*100+0.5` in `math/big` (128 Bit) und schneidet dann ab, um `parseFloat(v.toFixed(2))` nachzubilden, weil `math.Round(v*100)/100` laut Build-Bericht bei 2.675 (267.5 in float64) auf 2.68 statt 2.67 rundet. Das ist eine begründete Abweichung von der in der Spec genannten Formel, aber deckungsgleich mit Kriterium 2g und dem Ziel „wie Stockkarte“; durch `TestRound` (inkl. 0.125, 2.675, 1.005, 999.995, negative Werte) und `TestImports` (bestätigt `math/big` als Standardbibliothek) belegt. Keine Änderung nötig.

## Prüfung gegen score-calculator.ts
- Gewichte, Rähmchen-Vorrang (separat für Volk/Futter geprüft statt des kombinierten `hasFrameData`, aber nachweislich deckungsgleich für alle Fälle, da beide Seiten unabhängig auf `totalFrames>0` und die eigenen Rähmchenfelder prüfen), Warnungsreihenfolge und -bedingungen (`no_brood`, `swarm_preparation`, `supersedure`, inklusive der Sonderfälle „Schwarmzellen ja, Weiselzellen 0“ und „verdeckelt 0, offen null“), Konfidenz (Anzahl nicht-`null` Teilwerte / 3, ungerundet) und Gesamt aus ungerundeten Teilwerten stimmen 1:1 mit der Vorlage überein (`score.go`, geprüft gegen `~/stockkarte/packages/shared-schemas/src/inspections/score-calculator.ts`).
- Alle Fälle (a)–(g) aus Kriterium 2 sind in `score_test.go` abgedeckt, plus sinnvolle Zusatzfälle (Rähmchen ohne Gesamt, Anteil über 10, Weiselzellen über 10, Stärke ungedeckelt, `Effective` teilt den Zeiger nicht mit `stored`).

## PATCH-Semantik und API
- `inspectionOut` liefert bei nicht-`subjective` Stand immer `score` (auch `SCHEDULED` ohne Beobachtungen), bei `subjective` keins – wie gefordert.
- `apply` setzt `dst.Scores = store.Scores{}` nur, wenn `observations` ohne `score` kommt und der Stand (vor dem PATCH, da `InspectionType` nie innerhalb von `apply` verändert wird) nicht `subjective` ist; ein `PATCH` mit `score` speichert wie bisher; beides zusammen funktioniert, weil der Observations-Block vor dem Score-Block ausgeführt wird und letzterer danach den neuen Wert setzt. Durch `score_test.go` (`TestInspectionScore`, `TestSubjectiveScore`) Schritt für Schritt belegt (berechnet → gespeichert → PATCH nur Beobachtungen setzt zurück → PATCH nur Score → beides zusammen → andere Felder lassen den Score unverändert).

## hiveScore ohne N+1
- `statsOf` lädt Datum/Scores/Stärke/Rähmchen der letzten zwei `COMPLETED`-Durchsichten mit einer Abfrage und die Beobachtungen der jeweils letzten mit genau einer weiteren (`json_each` über die IDs), unabhängig von der Zahl der Völker. `TestFillHivesQueries` zählt Abfragen über einen zählenden `querier` für 1 und 5 Völker (mit und ohne Zargen) und prüft zugleich die Werte je Volk – deckt Kriterium 7 ab.
- `hiveOut` liefert bei `subjective` das Vorgabeobjekt (auch mit vorhandener Durchsicht) und an nicht-`subjective` Ständen ohne `COMPLETED`-Durchsicht ebenfalls das Vorgabeobjekt; `lastInspectionOverallScore` zeigt an `subjective` Ständen den gespeicherten Wert weiter an. Liste und Einzelabruf nutzen dieselbe `fillHives`/`hiveOut`-Kette, decken sich also zwangsläufig (durch `TestHiveScore`, `TestSubjectiveScore` mit Liste und `includeBoxes` geprüft).

## Tests/Golden/Sonstiges
- Kriterien 1–10 sind jeweils durch mindestens einen Test oder Golden-Vergleich abgedeckt (Query-Zähler für 7, Rollen-Matrix/`TestScoreForReaders` für 9, erweiterter Log-Test für 10 mit konkreten Zahlenwerten 456.5/304.58/0.75/4.75 und allen drei Warncodes). Golden-Dateien (`inspection-get`, `inspection-list`, `hive-get`, `hive-get-boxes`, `hive-list`, `hive-update`, `boxes-put`) zeigen jetzt berechnete Werte, `hive-create` bleibt bewusst ohne `hiveScore` (Antwort nur `{id,status}`), `vos-export*` unverändert – wie im Build-Bericht begründet.
- Einfachheit: `internal/score` bleibt frei von Abhängigkeiten (nur `math`, `math/big`), keine toten Codepfade; `Scores.Any()` wurde konsequent entfernt, da nicht mehr gebraucht. `scoreJSON`/`scoreOut`/`effectiveScore`/`noScore` sind schlank und werden sowohl für Durchsicht als auch Volk wiederverwendet, keine Duplikation.
- Stabilität/Ressourcen: keine zusätzlichen Abfragen in Schleifen, `statsOf` schließt den ersten `rows`-Cursor vor der zweiten Abfrage (wichtig bei Transaktionen mit einer Verbindung), keine neuen Netz-/KI-Zugriffe, keine Logs mit Bewertungswerten.

Urteil: OK