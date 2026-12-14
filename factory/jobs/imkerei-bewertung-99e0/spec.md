# Imkerei 1c-ii-b: Bewertung berechnen

## Ziel
Seit 1c-i speichert die Stockkarte eine Bewertung nur, wenn jemand sie von Hand einträgt. Eine Durchsicht ohne eingetragene Werte hat deshalb keine Bewertung, und Völker zeigen weder `hiveScore` noch Warnungen wie „keine Brut“ oder „Schwarmvorbereitung“. Danach rechnet das Modul die Bewertung wie Stockkarte aus den Beobachtungen: je Durchsicht, für das Volk (`hiveScore`) und in der Liste (`lastInspectionOverallScore`, `lastInspectionWarnings`). Von Hand gesetzte Werte haben Vorrang. JSON-Formen sind wie in Stockkarte, damit die Oberfläche in Etappe 2 passt.

## Umfang
Entscheidungen und Annahmen:
- **Ableiten statt speichern:** Berechnete Werte werden nie gespeichert, sie entstehen beim Lesen aus den Beobachtungen. Die vier Spalten `*_score` aus 0003 enthalten nur noch Werte, die jemand von Hand gesetzt hat (`score` der Eingabe). Es gibt keine neue Migration, `user_version` bleibt 5. Das Ergebnis entspricht Stockkartes `getStoredOrCalculatedScore`: Jeder der vier Werte ist der gespeicherte Wert, sonst der berechnete. `warnings` und `confidence` werden immer berechnet. Abweichung: Stockkarte speichert `scoreConfidence` 0, wenn ein `PATCH` nur `score` ändert. Hier gilt immer die berechnete Konfidenz.
- **Rechnung 1:1 aus `packages/shared-schemas/src/inspections/score-calculator.ts`:**
  - Funktionen `calculateWeightedScore`, `framePercentageToScore` und `booleanToNumber`.
  - Gewichte: Volk = Stärke 2, verdeckelte Brut 1, offene Brut 1. Futter = Honig 2, Pollen 1. Königin = `10 − min(queenCells,10)` 2, verdeckelte Brut 2, offene Brut 2, Schwarmzellen (ja = 0, nein = 10) 1, Nachschaffungszellen (ja = 0, nein = 10) 1, Königin gesehen (ja = 10, nein = 0) 1. Gesamt = Volk 2, Futter 1, Königin 1.
  - Rähmchenzahlen haben Vorrang, wenn `totalFrames > 0` und es Brut- bzw. Futterrähmchen gibt.
  - Warnungen in dieser Reihenfolge: `no_brood`, `swarm_preparation`, `supersedure`, mit genau den Bedingungen von `WARNING_CHECKS`.
  - `confidence` = Zahl der Teilwerte ungleich `null` geteilt durch 3, nicht gerundet.
  - Die vier Werte werden wie `roundToTwoDecimals` (`toFixed(2)`) gerundet. Halbwerte runden auf (`math.Round(v*100)/100`). Das Gesamt rechnet mit den ungerundeten Teilwerten.
  - `strength` wird wie in Stockkarte nicht auf 10 begrenzt.
- **Neues Paket `internal/score`:** reines Go ohne Abhängigkeiten.
  - `Metrics` enthält die 16 Felder von `observationSchema`, die die Rechnung braucht, je als Zeiger.
  - `Calculate(Metrics) Result` liefert die vier Werte, `Warnings []string` (nie `nil`) und `Confidence`.
  - `Effective(stored [4]*float64, m Metrics) Result` (ohne Import von `store`) legt gespeicherte Werte über die berechneten.
  - `api` wandelt `observationsJSON` bzw. `[]store.Observation` in `Metrics` um.
- **Durchsicht (`inspectionOut`):** Ist der Stand nicht `subjective`, enthält jede Antwort `score` (wie `mapInspectionsToDto`), bei jedem Status und auch ohne Beobachtungen; dann sind alle Werte `null`, `warnings:[]` und `confidence:0`. Ist der Stand `subjective`, fehlt `score` (wie bisher). Das ändert die Regel aus 1c-i („nur wenn gespeichert“). Maßgeblich ist die Art des Stands beim Lesen.
- **`PATCH` wie Stockkarte (`getScoreData`):** Enthält ein `PATCH` an einem nicht-`subjective` Stand `observations`, aber kein `score`, werden die gespeicherten Werte auf NULL gesetzt. Damit wirkt „auf berechnet zurücksetzen“ der Stockkarte-Oberfläche. Maßgeblich ist der Stand vor dem `PATCH`. Ein `PATCH` mit `score` speichert wie bisher. An einem `subjective` Stand bleiben gespeicherte Werte stehen.
- **Volk (`hiveOut`):** Grundlage ist die letzte `COMPLETED`-Durchsicht (wie `statsOf` aus 1c-i, `date DESC, id DESC`).
  - `hiveScore` ist in jeder Volk-Antwort ein Objekt `{overallScore,populationScore,storesScore,queenScore,warnings,confidence}`, auch in der Liste, weil die Daten dort ohnehin geladen sind. Ohne diese Durchsicht oder an einem `subjective` Stand sind alle Werte `null`, `warnings:[]` und `confidence:0` (Stockkartes Vorgabeobjekt).
  - `lastInspectionWarnings` sind die berechneten Warnungen, an `subjective` Ständen `[]`.
  - `lastInspectionOverallScore` ist der wirksame Gesamtwert, an `subjective` Ständen nur der gespeicherte Wert (wie 1c-i).
- **Keine N+1:** `statsOf`/`fillHives` lädt die gespeicherten Werte und die Beobachtungen aller letzten Durchsichten mit höchstens einer zusätzlichen Abfrage je Liste (`json_each` über die IDs). Die Zahl der Abfragen hängt nicht von der Zahl der Völker ab.
- **Dateien** unter `modules/imkerei/`:
  - Neu: `internal/score/score.go` und `score_test.go`.
  - Angepasst:
    - `internal/store/hives.go` (`InspectionStats` mit `Scores` und `Observations`)
    - `internal/api/inspections.go` (`scoreJSON` wird gemeinsam genutzt, Ausgabe, `PATCH`-Regel; ob das in `apply` oder im Store liegt, entscheidet der Bau)
    - `internal/api/hives.go`
    - Golden-Dateien in `internal/api/testdata/`
    - `README.md`: Abschnitt Bewertung, Volk-Felder und Records-Text „Bewertung (nur von Hand gesetzte Werte)“
  - `/vos/export` bleibt unverändert und enthält nur gespeicherte Werte, berechnete lassen sich ableiten. `module.json` bleibt unverändert.

## Nicht im Umfang
- Berichte und Verläufe (`reports.service`, Gesundheitsverlauf im Diagramm), Hinweise im KI-Assistenten (`context-builder`), Freigabelinks (`shares`)
- `alerts`, Sammel-Durchsicht und Schnellkontrolle (1c-ii-c)
- Vorschau-Endpunkt (Stockkarte rechnet die Vorschau im Browser)
- Oberfläche, `modules/chat`, `web/chat`, Kern-Code

## Akzeptanzkriterien
1. `./scripts/check` ist grün. `TestImports` gilt weiter, auch für `internal/score` (nur Standardbibliothek). `TestMigrations` bleibt bei `user_version` 5.
2. `score_test.go`, tabellengetrieben:
   - (a) Stärke 8, verdeckelt 6, offen 4, Honig 7, Pollen 5, Weiselzellen 0, Schwarm- und Nachschaffungszellen nein, Königin gesehen: Volk 6.5, Futter 6.33, Königin 7.78, Gesamt 6.78, `warnings:[]`, `confidence` 1.
   - (b) `totalFrames` 10, Eier 2, offen 2, verdeckelt 3, Honig 2, Pollen 1: Volk 7, Futter 3, Königin `null`, Gesamt 5.67, `confidence` 0.6666666666666666.
   - (c) `totalFrames` 10 und alle drei Bruträhmchen 0: `no_brood`, Volk 0, Gesamt 0, `confidence` 0.3333333333333333.
   - (d) Weiselzellen 3, Schwarm- und Nachschaffungszellen ja: Königin 3.5, `["swarm_preparation","supersedure"]`.
   - (e) Weiselzellen 0 mit Schwarmzellen ja: keine Warnung. Verdeckelt 0 und offen 0 ohne Rähmchen: `no_brood`. Verdeckelt 0 mit offen `null`: keine Warnung.
   - (f) Leere Beobachtungen: alles `null`, `[]`, 0.
   - (g) Rundung: 0.125 ergibt 0.13, 2.675 ergibt 2.67, 1.005 ergibt 1.
3. `Effective`: Ein gespeichertes `overallScore` 9 ergibt Gesamt 9. Die übrigen Werte, Warnungen und Konfidenz sind berechnet.
4. API (feste Uhr, nicht-`subjective` Stand):
   - `GET /api/inspections/{id}` liefert die berechnete Bewertung, auch für `SCHEDULED` und ohne Beobachtungen (dann alles `null`/`[]`/0).
   - `PATCH` mit `observations` ohne `score` entfernt einen gespeicherten Wert, die Antwort danach ist berechnet.
   - `PATCH` nur mit `score` behält die Beobachtungen und zeigt den gesetzten Wert.
5. `subjective` Stand: Die Durchsicht hat kein `score`, `hiveScore` ist das Vorgabeobjekt, `lastInspectionWarnings` ist `[]`. Ein gespeicherter Gesamtwert erscheint als `lastInspectionOverallScore`. Ein `PATCH` mit `observations` lässt ihn stehen.
6. Volk:
   - `GET /api/hives/{id}` liefert `hiveScore` und `lastInspectionWarnings` der letzten `COMPLETED`-Durchsicht.
   - Eine neuere `SCHEDULED`- oder `CANCELLED`-Durchsicht zählt nicht.
   - Ein Volk ohne Durchsicht hat das Vorgabeobjekt.
   - Die Liste liefert dieselben Werte je Volk.
7. Abfragen: Ein Test mit zählendem `querier` zeigt, dass `fillHives` für 1 und für 5 Völker gleich viele Abfragen macht.
8. Golden-Tests werden aktualisiert und geprüft: `inspection-get`, `inspection-list`, `hive-get`, `hive-get-boxes`, `hive-list`, `hive-create`, `hive-update` und `boxes-put` (`hiveScore`-Objekt). `vos-export*` bleibt unverändert.
9. `TestRoleMatrix` bleibt grün: Wer Durchsicht oder Volk lesen darf (auch VIEWER), sieht die Bewertung. Ein Fremder bekommt weiter `404`.
10. Der Log-Test wird erweitert: Nach Lesen und `PATCH` mit Beobachtungen stehen kein Bewertungswert, keine Warnung und kein Beobachtungswert im Log.

## Sicherheit & Datenschutz
- **Keine neuen Daten:** Es wird nichts zusätzlich gespeichert, die Bewertung ist aus vorhandenen Beobachtungen abgeleitet. Personenbezug besteht nur über die Halterin oder den Halter des Stands. Löschfristen und `/vos/erase` bleiben wie in 1c-i, weil nichts Abgeleitetes zurückbleibt.
- **Rechte:** unverändert. Zuerst gelten `imkerei.staende.lesen` und dann die Rolle über `accessCTE`. Die Bewertung ist Teil der Lesedaten von Durchsicht und Volk.
- **Logs und Modulgrenzen:** Weder Werte noch Warnungen kommen ins Log. Keine Kern-Importe, kein Netzzugriff, keine KI, keine neue Abhängigkeit.

## Bedienung
Keine neue Oberfläche (Etappe 2). Warnungen sind feste Codes (`no_brood`, `swarm_preparation`, `supersedure`). Die Texte dazu kommen in Etappe 2 über i18n, wie Stockkartes `hive:scoreWarnings.*`.

## Vorbild
Stockkarte:
- `packages/shared-schemas/src/inspections/score-calculator.ts` (Rechnung, Gewichte, Warnungen, Konfidenz, Rundung)
- `apps/backend/src/utils/score-utils.ts` (`getStoredOrCalculatedScore`, gespeichert vor berechnet)
- `inspections.service.ts` (`getScoreData`, `mapInspectionsToDto`)
- `hive.service.ts` (`hiveScore` mit Vorgabeobjekt, `lastInspectionWarnings`)
- `hiveScoreSchema` und `scoreSchema`

Übernommen werden Formeln und JSON-Formen. Anders als dort wird nichts Berechnetes gespeichert.

## Später
- [ ] Berichte: Bewertung je Volk und Stand im Verlauf (`reports.service`, `hive-score-trend-chart`, `health-score-chart`).
- [ ] Bewertung im Kontext des KI-Assistenten (Etappe 4, pseudonymisiert) und in Freigabelinks.
- [ ] `alerts` aus Warnungen, zum Beispiel Schwarmvorbereitung als Benachrichtigung über den Kern.
- [ ] 1c-ii-c: Sammel-Durchsicht und Schnellkontrolle nutzen dieselbe Rechnung.
