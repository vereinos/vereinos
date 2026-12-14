# Beiträge Kleinkram: Gläubigername vorbelegen
## Ziel
Wer Beiträge einrichtet, bekommt im Schritt „Gläubiger“ den Namen aus der Vereinsverwaltung vorbelegt bzw. einen Hinweis bei Abweichung (Stand 2026.11.19). Kommt die Antwort des Kerns spät, liest ein Screenreader den Hinweis nicht vor, und ein Name mit Steuer- oder Formatzeichen (etwa U+202E) erscheint ungefiltert im Hinweis. Danach verhält sich beitraege wie das gerade gemergte Spenden-Gegenstück (a6c81463), und die Hinweise am Namensfeld sind kürzer.

## Umfang
Prüfung der Backlog-Punkte am Code:
- **Hinweistexte kürzen** – offen (`setup.creditor.prefilled` 4 Sätze, `coreNameUnfit` 3 Sätze). Die Hilfe `docs/hilfe/{de,en}/beitraege.md` (Absatz „Name aus der Vereinsverwaltung“) enthält die ausführliche Fassung schon und bleibt inhaltlich, wie sie ist. Den Wortlaut legt der Maintainer fest (siehe „Entscheidungen“).
- **Layoutsprung bei später Antwort** – offen: In der Ansicht „gespeichert“ erscheint der Absatz zur Abweichung erst mit der Antwort, im Formular wechselt der Hinweis von `nameHint` zu `prefilled`. Ganz vermeiden ließe sich der Sprung nur mit reserviertem Platz, also einer Leerzeile bei jedem Verein ohne Abweichung. Deshalb wie bei spenden: Live-Region ab dem ersten Rendern, leer ohne Platz (`empty:sr-only`); die kürzeren Texte verkleinern den Sprung.
- **Browsercheck-Zustände** – gehört nicht in diesen Job (siehe unten).
- **Tests mit fester 70** – offen: `web/beitraege/src/coreclub.test.tsx` (Zeilen 11, 155, 179 f.) und `mandates.test.tsx:121`.

Aus spenden übernommen, weil es in beitraege genauso fehlt:
1. `modules/beitraege/internal/coredir/club.go`: `decodeClubName` gibt bei Steuer- oder Formatzeichen (`unicode.IsControl` oder `unicode.Cf`, dieselbe Regel wie `store.validText`) einen leeren Namen zurück. `ClubName` liefert dann `""`, und `GET /api/settings/core-club` antwortet `{"name":null,"fits":false}`. Es ist kein Fehler: keine Pause, keine Warnung. Tabellentests in `club_test.go` für U+202E, U+0007 und U+200B, ein Fall in `internal/api/coreclub_test.go`.
2. `web/beitraege/src/components/field.tsx`: Prop `liveHint` wie in spenden (`<p aria-live="polite">` ab dem ersten Rendern, `empty:sr-only`). Jeder Hinweis bekommt `break-words`. Das Namensfeld im `CreditorStep` nutzt `liveHint`.
3. `web/beitraege/src/pages/setup.tsx`, Ansicht „gespeichert“: Der Absatz `differsId` steht immer im DOM, als `aria-live="polite"` und `empty:sr-only`. Er wird mit dem Text gefüllt, wenn eine Abweichung da ist. Der Knopf „Namen übernehmen“ erscheint wie bisher nur bei `fits` und verweist mit `aria-describedby` auf ihn.
4. Tests nutzen `CREDITOR_NAME_MAX` statt `70`, auch in erwarteten Texten (Template-String).
5. `setup.creditor.prefilled` und `coreNameUnfit` (de + en) nach der Entscheidung des Maintainers. Bis dahin baut der Job die Empfehlung B.
6. `modules/beitraege/README.md` (Absatz `core-club`): Namen mit Steuer- oder Formatzeichen gelten als „kein Name“. `module.json`-Version auf die nächste Kalenderversion (Annahme `2026.11.20`).

## Nicht im Umfang
- Gleiche Schreibweise (`sameClubName`, z. B. „e.V.“ = „e. V.“) zählt in beitraege weiter als Abweichung: Im SEPA-Namen entscheidet die genaue Schreibweise, und „Namen übernehmen“ soll sie angleichen können.
- Keine Migration, keine neuen Rechte, keine Änderung an Vertrag, Kern oder `sdk/`, nichts außerhalb von `modules/beitraege` und `web/beitraege`.
- Die Bezeichnung „Vereinsverwaltung“ gegenüber „Vereinseinstellungen“ bleibt; dafür gibt es eine eigene Backlog-Zeile.

## Nicht in diesem Job
- Die Browserabläufe für die Zustände „vorbelegt“ und „Abweichung mit/ohne Knopf“ gelten für beitraege genauso. Laut `web/e2e/flows/beitraege/einrichtung.spec.ts` teilen sich alle Projekte eine Moduldatenbank, und `mandat`/`einzug` speichern über `ensureDebitSetup` zwischendurch einen Gläubiger. Ob Schritt 3 leer oder „gespeichert“ ist, hängt also von der Reihenfolge ab. Für „mit/ohne Knopf“ müsste außerdem der Kern-Name im Lauf gewechselt werden. Das braucht eine Änderung an `scripts/browsercheck` und gehört zur vorhandenen Backlog-Zeile „Browsercheck: Zustand „Vereinsname vorbelegt“ (spenden, beitraege)“. `einrichtung.spec.ts` bleibt unverändert.

## Akzeptanzkriterien
1. `go test ./modules/beitraege/...`: `decodeClubName` bzw. `ClubName` geben bei U+202E, U+0007 und U+200B `""` zurück, ohne Warnung im Log. `GET /api/settings/core-club` antwortet dann `200 {"name":null,"fits":false}`. Gültige Namen (auch „TSV <Muster> & Co“) bleiben unverändert.
2. vitest, Formular ohne gespeicherten Gläubiger, `core-club` per `holdOnly` zurückgehalten: Am Namensfeld steht schon vor der Antwort eine Region `aria-live="polite"` mit `break-words`. Nach der Antwort ist es dasselbe Element, es enthält `setup.creditor.prefilled`, und `aria-describedby` des Felds zeigt darauf.
3. vitest, gespeicherter Gläubiger, Antwort zurückgehalten: Der Absatz zur Abweichung ist vor der Antwort als leere polite-Region im DOM. Danach ist es dasselbe Element mit `coreNameDiffers` und `takeOverHint` (bei `fits`) bzw. `coreNameUnfit` (ohne `fits`, ohne Knopf). Der Knopf verweist mit `aria-describedby` darauf.
4. vitest: Bei gleichem Namen oder `name: null` bleibt die Region leer, und es gibt keinen Knopf. Die bisherigen Tests in `coreclub.test.tsx` und `setup.test.tsx` bleiben grün.
5. `grep -rnE "max: 70|70 Zeichen" web/beitraege/src --include=*.test.tsx` findet nichts. Die Tests nutzen `CREDITOR_NAME_MAX`.
6. `prefilled` und `coreNameUnfit` stehen in de und en im entschiedenen Wortlaut. Ein Test prüft je Sprache einen Kernsatz, z. B. dass der Hinweis „Weiter“ nennt. Die Schlüsselgleichheit de/en ist grün, und die Hilfe widerspricht den Texten nicht.
7. `./scripts/check` ist grün. `./scripts/browsercheck --module beitraege` zeigt keine neuen Befunde (axe, 360 px, hell/dunkel).

## Sicherheit & Datenschutz
Keine neuen Daten, Rechte oder Endpunkte. Der Vereinsname wird weiter weder gespeichert noch geloggt. Das Filtern von Steuer- und Formatzeichen verhindert, dass ein Name mit Bidi-Override oder unsichtbaren Zeichen im Hinweis oder im Formular landet. Der Kern lehnt solche Namen schon ab; das hier ist Verteidigung in der Tiefe. Modulgrenze: nur `sdk`-/HTTP-Weg zum Kern wie bisher.

## Bedienung
Der Assistent behält „Später“ und „Jetzt nicht“, und alle Texte laufen über i18n (de + en). Hinweise, die spät kommen, werden höflich vorgelesen, ohne den Fokus zu verschieben.

## Vorbild
Spenden-Gegenstück a6c81463 (`Field.liveHint`, `break-words`, `unsafeRune` in `decodeClubName`), übertragen auf beitraege.

## Entscheidungen für den Maintainer
Wortlaut von `setup.creditor.prefilled` und `setup.creditor.coreNameUnfit`. Beide wurden freigegeben, die Langfassung steht in der Hilfe.
- **A – lassen.** Kein Textwechsel; der Sprung bleibt so groß wie heute.
- **B – kürzen (Empfehlung):**
  - `prefilled` de: „Aus der Vereinsverwaltung übernommen. Gespeichert wird er mit „Weiter“, zusammen mit Anschrift, Gläubiger-ID und IBAN.“ – en: “Taken from the club settings. It is saved with “Next”, together with address, creditor identifier and IBAN.”
  - `coreNameUnfit` de: „Er passt so nicht in Lastschriftdateien: länger als {{max}} Zeichen (aus ä wird ae) oder mit Zeichen wie ★. Einen anderen Namen trägst du über „Ändern“ ein.“ – en: “It does not fit direct debit files as it is: longer than {{max}} characters (ä becomes ae) or with characters such as ★. Enter a different name with “Change”.”
- **C – noch kürzer, mit Verweis:** `prefilled` de „Aus der Vereinsverwaltung übernommen; gespeichert wird erst mit „Weiter“.“ / en “Taken from the club settings; saved only with “Next”.”; `coreNameUnfit` de „Er passt so nicht in Lastschriftdateien, siehe Hilfe. Einen anderen Namen trägst du über „Ändern“ ein.“ / en “It does not fit direct debit files as it is, see help. Enter a different name with “Change”.” Dabei geht verloren, dass ohne Anschrift, Gläubiger-ID und IBAN nichts gespeichert wird.

Ich empfehle B: Der Hinweis nennt das Wichtige (Speichern nur zusammen mit dem Rest; Grund für „passt nicht“), und die Hilfe ist oben im Assistenten verlinkt.

## Später
- Browsercheck-Zustände (siehe vorhandene Backlog-Zeile).
- `Field` mit `liveHint` als gemeinsame Komponente nach `web/ui` heben (spenden + beitraege).
