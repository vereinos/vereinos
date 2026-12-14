# Imkerei W6: Begriffe „Charge“ entwirren

## Ziel
Im Modul Imkerei steht „Charge“ heute für drei verschiedene Dinge: die Honigcharge, die Charge eines Tierarzneimittels und die Posten im Lager, die an anderen Stellen „Los“ heißen. Halterinnen und Halter verwechseln deshalb Honig, Bestandsbuch und Lager. Danach hat jedes Ding genau einen Namen, in Oberfläche, Druckseiten, Verzeichnis und Doku gleich.

## Umfang
Begriffe (verbindlich):

| Ding | de | en |
|---|---|---|
| Honig aus Ernten (`honey.*`, `harvest.*`) | Honigcharge (Plural Honigchargen), Feld „Losnummer“ | honey batch, field “lot number” |
| Tierarzneimittel (`actionForm.lot*`, Erwerb in `inventory.*`, Ablaufwarnungen in `overview.*`, `actionSummary.lot`) | Formulare/Sätze: „Charge des Mittels“; enge Stellen (Tabellenkopf, Zusammenfassung): „Ch.-B.“ | medicine batch; enge Stellen: “Batch” |
| Lagerposten Fertigware (`inventory.honeyLot*`, `honeyLots.*`, `sales.*`) | Los (Plural Lose), „Fertigware je Los“ | lot (lots) |

- **Locales:** `web/imkerei/src/locales/de.json` und `en.json`: nur die **Werte** bestehender Schlüssel ändern; keine Schlüssel umbenennen, hinzufügen oder löschen (W1–W5 ändern dieselben Dateien). Die übrigen 23 Sprachdateien sind leer (`{}`), daher dort nichts zu tun. Die Schlüssel `batch.*` und `round.*` (Stapeldurchsicht, en „batch inspection“) bleiben unberührt.
- **Druckseiten/CSV (Go, `modules/imkerei/internal/ui/`):** `honeylabels.go` und `honeytrace.go` (Hinweis „Unconfirmed“ → Honigcharge/honey batch), `medicinerecord.go` (Spalte und `ExpiryNote` → „Ch.-B.“/„Charge des Mittels“, en „Batch“/„medicine batch“), `salescsv.go` bleibt „Los“/„Lot“. Etikett bleibt bei „L <Losnummer>“ (R3).
- **Verzeichnis:** Texte `De`/`En` der Zwecke und Datenarten in `modules/imkerei/internal/api/vos.go` angleichen (nur Text, keine Felder).
- **Doku:** `modules/imkerei/README.md`, `docs/datenschutz/imkerei.md`, `docs/export.md` (Spalte `lot_number` beim Bestandsbuch → „Charge des Mittels“). `docs/konzept-imkerei-etappe3.md` bleibt als historisches Konzept unverändert.
- **Tests:** vitest- und Go-Tests, die alte Texte suchen (u. a. `quantities.test.tsx`, `treatment-lots.test.tsx`, `overview.test.tsx`, `honey.test.tsx`, `inventory*.test.tsx`, `helper-view.test.tsx`, `treatments.test.tsx`, `internal/ui/*_test.go`, `internal/api/attachments_test.go`), auf die neuen Texte umstellen. Neuer Test `web/imkerei/src/locales/terms.test.ts` (siehe AK 2).
- **Version:** `modules/imkerei/module.json` → `2026.11.18` (endgültig beim Merge); Eintrag `imkerei` aus `packaging/module-images.json` entfernen (wie Commit 3db5221).

## Nicht im Umfang
- Keine Änderung an API, JSON-Feldern (`lot`, `lotNumber`, `inLot`), Datenbank, Export-Spalten-Schlüsseln oder Routen.
- Keine Schlüssel-Umbenennung in Locales oder Go-Strukturen; keine Übersetzung der leeren Sprachdateien.
- Kein Umbau von Code-Bezeichnern oder Kommentaren (`lot` bleibt im Code).

## Akzeptanzkriterien
1. In `de.json` kommt das alleinstehende Wort „Charge“/„Chargen“ nur noch als „Charge(n) des Mittels“/„der Mittel“ vor; Honig heißt überall „Honigcharge(n)“, Lagerposten der Fertigware „Los“/„Lose“.
2. `terms.test.ts` prüft für de, dass jedes `\bChargen?\b` von „ des Mittels“ oder „ der Mittel“ gefolgt wird, und für en, dass jedes `\bbatch(es)?\b` als „honey batch“, „medicine batch“ oder „batch inspection(s)“ steht (Ausnahme: der kurze Tabellenkopf „Batch“). Der Test ist grün.
3. Die Schlüsselmengen von `de.json` und `en.json` sind gegenüber `main` unverändert (Diff zeigt nur geänderte Werte).
4. Das Etikett zeigt weiter „L <Losnummer>“; `honeylabels_test.go` belegt das unverändert.
5. Bestandsbuch (Druck und CSV) zeigt beim Mittel „Ch.-B.“ (de) bzw. „Batch“ (en); Rückverfolgung zeigt „Losnummer“ und im Hinweis „Honigcharge“/„honey batch“.
6. `grep -n 'Charge' modules/imkerei/README.md docs/datenschutz/imkerei.md docs/export.md modules/imkerei/internal/api/vos.go` findet nur „Honigcharge(n)“ oder „Charge(n) des Mittels/der Mittel“.
7. `modules/imkerei/module.json` hat Version `2026.11.18`, `packaging/module-images.json` enthält kein `imkerei`; `packaging/pins_test.go` ist grün.
8. `./scripts/check` ist grün; `./scripts/browsercheck` für imkerei ohne neue Befunde (Text-Längen bei 360 px).

## Sicherheit & Datenschutz
Nur Texte. Rechte, Datenarten, Fristen und Modulgrenzen bleiben gleich; die Verzeichnistexte in `vos.go` und `docs/datenschutz/imkerei.md` beschreiben dieselben Daten mit neuen Namen und müssen inhaltlich deckungsgleich bleiben.

## Bedienung
Keine neuen Oberflächen. Alle Texte bleiben über i18n; kurze Formen („Ch.-B.“) nur, wo der Platz eng ist, sonst die lange Form.

## Später
- Übersetzung der übrigen Sprachen mit diesem Glossar, sobald dort Schlüssel entstehen.
- Glossar der Imkerei-Begriffe in die Hilfe aufnehmen.
