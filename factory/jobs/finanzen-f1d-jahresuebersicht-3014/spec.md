# Finanzen F1d: Jahresübersicht mit Ampeln, Kassenbericht (Entwurf) und CSV

## Ziel
Der Kassenwart braucht zum Jahresende 2026 die Einnahmen-Überschuss-Rechnung je Bereich, Kategorie und Kostenstelle, Warnungen vor steuerlichen Grenzen und einen Kassenbericht für die Mitgliederversammlung. Bisher rechnet er das in Excel. Danach liefert `finanzen` diese Zahlen als API, als druckbares HTML (immer als „Entwurf“) und als CSV. Die Oberfläche baut F2b darauf.

## Umfang
- Nur Backend in `modules/finanzen`. Keine Migration, weil alles aus `entries`, `entry_lines`, `opening_balances`, `categories`, `cost_centers` und `settings` gerechnet wird. Modulversion `2026.11.5`.
- `internal/store/overview.go`: `Overview(ctx, year)` rechnet mit SQL `GROUP BY`. Die Summen sind `int64`-Cent mit Überlaufprüfung (`ErrOverflow`).
  - **Bestände je Konto:** Anfangsbestand (fehlt er, gilt 0 und `opening_missing: true`). Dazu `IN`/`TAKINGS`/`TRANSFER_IN` addieren und `OUT`/`TRANSFER_OUT` abziehen; das ergibt den Endbestand.
  - **EÜR:** zählt nur Positionen von `IN`, `TAKINGS` und `OUT`. Ein Storno (`reverses_id` gesetzt) **mindert die Seite des Originals**, also Einnahmen oder Ausgaben, auch über Jahresgrenzen hinweg. Es zählt im Jahr seines `booked_on`. Umbuchungen zählen nicht und erscheinen nur als Summe `transfers_cents`.
  - **Gruppierung:** je Bereich (immer alle vier, feste Reihenfolge `IDEELL, VV, ZB, WGB`), je (Bereich, Kategorie) und je Kostenstelle. Positionen ohne Kostenstelle stehen unter `null`. Dazu kommen Gesamtsummen.
  - **Kettenkopf:** kommt aus `VerifyChain` (Kopf, Anzahl, `broken_at`).
- `internal/limits` (neu): Grenzwerte als Konstanten je Jahr im Code (Tabelle unter Sicherheit, R6–R15) mit Rechtsgrundlage.
  - `Lights(year, sums, settings, prior)` liefert die Ampeln `wgb`, `sport_events`, `small_business_prior`, `small_business_current` und `timely_use`.
  - **Regeln:** grün unter 80 % der Grenze, gelb ab 80 % bis einschließlich Grenze, rot darüber.
  - `grey` mit Grund `no_limits`, wenn für das Jahr keine Konstante hinterlegt ist; `prior_year_missing`, wenn das Geschäftsjahr Y−1 fehlt.
  - `off`, wenn die Ampel nicht greift. Kleinunternehmer-Ampeln: wenn `small_business = false`. Sport-Ampel: wenn die Vorlage nicht `SPORT` ist und das Jahr keine Position einer `sport_event`-Kategorie hat.
- **Grundlagen der Ampeln:**
  - `wgb`: Einnahmen brutto im Bereich WGB.
  - `sport_events`: Einnahmen aus `sport_event`-Kategorien in allen Bereichen.
  - `small_business_prior`: Einnahmen aus `taxable_turnover`-Kategorien in Y−1 gegen die Vorjahresgrenze des Jahres Y.
  - `small_business_current`: dieselben Einnahmen in Y. Gelb schon über der Vorjahresgrenze (Hinweis „ab Folgejahr kein Kleinunternehmer“), rot über der Grenze für das laufende Jahr.
  - `timely_use`: alle Einnahmen der EÜR.
- `internal/printout` (neu, Muster `spenden/internal/printout`): Kassenbericht als `html/template`, immer auf Deutsch.
  - **Kopf:** sichtbar „Entwurf“, auch wenn das Jahr `CLOSED` ist, weil es in Etappe 1 noch keinen Prüfvermerk gibt; dazu Stand (Datum).
  - **Inhalt:** Bestände je Konto; Einnahmen und Ausgaben je Bereich und Kategorie; Überschuss; Vorjahresspalte, wenn Y−1 existiert; Kettenkopf mit Anzahl.
  - **Feste Sätze:** „Diese Übersicht ersetzt keine Steuererklärung und keine Steuerberatung.“ und die Hinweise zu R11 und R12.
  - **Nicht enthalten:** Einzelbuchungen, Buchungstexte, Personen.
- CSV-Export der Jahresübersicht.
  - **Format:** UTF-8 mit BOM, `;`, CRLF, Dezimalkomma, ohne Tausenderpunkt.
  - **Spalten:** `Abschnitt;Bereich;Schlüssel;Name;Einnahmen;Ausgaben;Überschuss`.
  - **Abschnitte:** `Konto`, `Bereich`, `Kategorie`, `Kostenstelle`, `Summe`.
  - **Formelschutz:** `csvText` wie `beitraege/internal/printout/lists.go`, kopiert, weil Module sich nicht importieren. Eine Textzelle, die nach führenden Leerzeichen mit `= + - @ Tab CR` beginnt, bekommt ein `'` vorangestellt.
- **Routen** (alle mit `finanzen.lesen`; Jahr 2000–9999, sonst `400 invalid`; unbekanntes Geschäftsjahr `404 year_not_found`):
  - `GET /api/years/{year}/overview` liefert JSON.
  - `GET /api/years/{year}/report` liefert HTML. CSP `default-src 'none'; style-src 'sha256-…'`, `no-store`, `nosniff`, `Referrer-Policy: no-referrer`.
  - `GET /api/years/{year}/overview.csv` liefert die CSV. Dateiname `jahresuebersicht-<year>.csv`, `attachment`, `no-store`, CSP `default-src 'none'`.
- **Dokumentation:**
  - `docs/finanzen-verfahren.md` bekommt einen Abschnitt „Jahresübersicht und Kassenbericht“ (Zuflussprinzip, Stornos, Umbuchungen, Ampeln, Entwurf).
  - `modules/finanzen/README.md` nennt die Routen.

### Schnittstelle für F2b
`GET /api/years/{year}/overview` antwortet mit `200`:
```json
{ "year": 2026, "state": "OPEN", "as_of": "2026-11-26",
  "chain": { "head": "<64 hex>", "count": 412, "broken_at": null },
  "accounts": [{ "id": "…", "code": "K1", "name": "…", "kind": "CASH", "opening_cents": 0, "opening_missing": true,
                 "in_cents": 0, "out_cents": 0, "closing_cents": 0 }],
  "areas": [{ "area": "IDEELL", "in_cents": 0, "out_cents": 0, "surplus_cents": 0 }],
  "categories": [{ "area": "WGB", "category_id": "…", "key": "theke", "name_de": "…", "name_en": null, "in_cents": 0, "out_cents": 0 }],
  "cost_centers": [{ "cost_center_id": null, "name": null, "in_cents": 0, "out_cents": 0 }],
  "totals": { "in_cents": 0, "out_cents": 0, "surplus_cents": 0 }, "transfers_cents": 0,
  "lights": [{ "key": "wgb", "state": "green|yellow|red|grey|off", "reason": null, "basis_cents": 0,
               "limit_cents": 5000000, "law": "§ 64 Abs. 3 AO", "limits_year": 2026 }],
  "notes": ["no_tax_advice", "no_depreciation", "vat_not_in_module"] }
```
Texte für `state`, `reason` und `notes` übersetzt F2b über i18n (Schlüssel `finanzen.overview.*`). Den Bericht öffnet die Oberfläche als `report` in einem neuen Tab oder als `blob:`-URL; CSP-Quellen wie in `spenden`.

## Nicht im Umfang
- Oberfläche (F2b). Druck der Jahresübersicht samt Kostenstellen und Ampeln.
- Teilkassen-Sperre: `finanzen.teilkasse` gibt es noch nicht; F3b muss diese Routen mit `403` sperren.
- Prüfvermerk und Abschlussstand im Bericht (F4a/F4b), Haushalt Soll-Ist (F5), Rücklagen (F6).
- Mittelverwendungsrechnung, USt, Abschreibungen, Kassenbericht auf Englisch, Stichtag innerhalb eines Jahres.

## Akzeptanzkriterien
1. Store-Tabellentest: Einnahme, Ausgabe, Aufteilung auf zwei Bereiche, Storno einer Einnahme, Storno einer Vorjahresbuchung, Umbuchung und Tageslosung (`TAKINGS`) ergeben die erwarteten Summen. Geprüft werden Bereich, Kategorie und Kostenstelle (inklusive `null`), Gesamt, `transfers_cents` sowie Anfangs- und Endbestand je Konto. `opening_missing` ist korrekt.
2. Route `overview`: `finanzen.lesen` gibt `200`, ohne Recht `403`, `year=1999` gibt `400`, ein unbekanntes Jahr `404 year_not_found`. Die Antwort hat genau die Felder der Schnittstelle, `areas` immer mit vier Einträgen in fester Reihenfolge.
3. Überlauf der Summen gibt einen Fehler und kein falsches Ergebnis (Test mit mehreren Höchstbeträgen).
4. `chain` zeigt den Kettenkopf aus `VerifyChain`. Bei manipulierter Kette ist `broken_at` gesetzt, und der Bericht zeigt „Kette unterbrochen“.
5. `limits`-Tabellentest: Jeder Wert der Konstantentabelle für 2025–2027 und jede Rechtsgrundlage stimmt. Für 2024 und 2028 ist der Zustand `grey`/`no_limits`.
6. WGB-Ampel für 2026: 39.999,99 € grün, 40.000,00 € gelb, 50.000,00 € gelb, 50.000,01 € rot. Ein Storno mindert die Grundlage; Umbuchungen und Ausgaben zählen nicht.
7. Sport-Ampel: Sie summiert `sport_event`-Kategorien über alle Bereiche. Sie ist `off` ohne Vorlage `SPORT` und ohne solche Positionen und aktiv, sobald eine solche Position existiert.
8. Kleinunternehmer-Ampeln:
   - `small_business=false` gibt beide `off`.
   - Fehlt Y−1, ist `small_business_prior` grau mit `prior_year_missing`.
   - Bei laufend 25.000,01 € ist `current` gelb, bei 100.000,01 € rot.
   - Nur `taxable_turnover`-Kategorien zählen.
9. `timely_use` nimmt alle EÜR-Einnahmen als Grundlage: 2026 sind 100.000 € gelb und 100.000,01 € rot; 2025 gilt die Grenze 45.000 €.
10. Bericht: Er enthält „Entwurf“, die festen Sätze (keine Steuerberatung, R11, R12), die Vorjahresspalte nur, wenn Y−1 existiert, und keine Buchungstexte oder Belegnummern. Ein Kategoriename `<script>` erscheint escaped. Die Header sind wie oben, und der Style-Hash passt zur CSP.
11. CSV: BOM, `;`, CRLF, Dezimalkomma. Die Namen `=1+1`, ` +A`, `-B`, `@C` und `\tD` beginnen in der Datei mit `'`. Die Header sind wie oben, und die Summenzeilen stimmen mit `overview` überein.
12. Logs der drei Routen enthalten keine Beträge, Namen oder Kettenköpfe (Test mit Log-Puffer). `module.json` hat Version `2026.11.5`, `./scripts/check` ist grün, und Verfahrensdokumentation und README sind ergänzt.

## Sicherheit & Datenschutz
- Nur lesend, kein neuer Datenbestand, keine neue Frist. Bericht und CSV enthalten keine Personen und keine Buchungstexte. Konto-, Kategorie- und Kostenstellennamen sind Vereinsdaten. Die Restore-Sperre gilt nicht (nur lesen).
- Ausgabe nur über `html/template`, CSP mit Hash, kein Skript, CSV mit Formelschutz. Logs nur Methode, Route, Status und Dauer.
- **Mensch-Prüfpunkte.** Diese Konstanten und Aussagen gibt der Maintainer vor dem Merge frei. Grundlage: Steueränderungsgesetz 2025 (StÄndG 2025, BGBl. I 2025 Nr. 363), Websuche vom 2026-11-26.

| R | Aussage im Code | 2025 | 2026 | 2027 |
|---|---|---|---|---|
| R6 | § 64 Abs. 3 S. 1 AO: Freigrenze WGB. Einnahmen einschließlich USt aus allen WGB, im Jahr des Zuflusses; Stornos mindern. Rot: „Steuerberatung hinzuziehen“ | 45.000 € | 50.000 € | 50.000 € [Annahme: unverändert] |
| R15 | § 67a Abs. 1 S. 1 AO: Zweckbetrieb sportlicher Veranstaltungen. Einnahmen einschließlich USt der `sport_event`-Kategorien; Speisen, Getränke und Werbung gehören nicht dazu (Vorlage). Rot: „wird wirtschaftlicher Geschäftsbetrieb, Option nach § 67a Abs. 2 AO prüfen“ | 45.000 € | 50.000 € | 50.000 € [Annahme] |
| R7 | § 55 Abs. 1 Nr. 5 S. 4 AO: Keine Pflicht zur zeitnahen Mittelverwendung bei jährlichen Einnahmen bis zur Grenze. Grundlage sind alle Einnahmen aller Bereiche (brutto) [Annahme: Einnahmenbegriff]. Rot: „Mittel bis Ende des zweiten Folgejahres verwenden“ | 45.000 € | 100.000 € | 100.000 € [Annahme] |
| R10 | § 19 Abs. 1 UStG: Gesamtumsatz Vorjahr bis zur Grenze, laufendes Jahr bis zur Grenze; das Überschreiten im laufenden Jahr wirkt sofort. Beiträge und Spenden sind kein Umsatz. Für Kleinunternehmer gilt brutto = netto. Umsatz sind nur `taxable_turnover`-Kategorien [Annahme: Vorlagen richtig markiert] | 25.000 / 100.000 € | 25.000 / 100.000 € | 25.000 / 100.000 € [Annahme] |
| R11 | Hinweis: „Umsatzsteuer rechnet das Modul nicht. Entfällt die Kleinunternehmerregelung, Steuerberatung hinzuziehen; Durchschnittssatz § 23a UStG (7 %) bei Vorjahresumsatz bis …“ | 45.000 € | 50.000 € | 50.000 € [Annahme] |
| R12 | Hinweis: „Anschaffungen zählen voll im Jahr der Zahlung; keine Abschreibungen, Forderungen oder Verbindlichkeiten. Abschreibung und geringwertige Wirtschaftsgüter im WGB klärt die Steuerberatung.“ | – | – | – |

- **[Annahme]** Gelb ab 80 % ist eine Wahl des Moduls, keine Rechtsvorschrift. Werte für 2027 sind eingetragen, weil bis 2026-11-26 keine Änderung beschlossen ist. Eine geplante Absenkung eines Freibetrags ab 2027 betrifft die Körperschaftsteuer, nicht diese Grenzen; ihr Status ist noch zu prüfen.
- **[Offen für R6]** Die Erleichterung bei der Sphärenzuordnung unter 50.000 € (§ 64 Abs. 3 S. 2 AO) ist in den Quellen widersprüchlich. Das ändert hier nichts, weil der Bereich Pflicht bleibt (E8).

## Vorbild
`spenden/internal/printout` für die Druckseiten (CSP mit Style-Hash, Deutsch, `no-store`) und `beitraege/internal/printout/lists.go` für die CSV (BOM, `csvText`). OpenJVerein trennt die Übersicht nach Buchungsart und Sphäre. Daraus übernehmen wir nur die Gliederung, keine Bilanz.

## Später
- **F1d-ii:** Druck der Jahresübersicht mit Kostenstellen, Ampeln und Kettenkopf.
- Kassenbericht ohne „Entwurf“ ab F4a/F4b; Englisch.
- Soll-Ist (F5), Rücklagen (F6), Sperre für Teilkassen (F3b).
- Neue Konstanten je Jahr per Folgekorrektur, jeweils vor dem 1.1.
