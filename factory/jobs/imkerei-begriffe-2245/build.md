## Runde 1
Status: FERTIG
Commits: 6233201 imkerei: one name per thing for honey, medicine batches and lots
Geändert:
- `web/imkerei/src/locales/de.json`, `en.json` – nur Werte (54 Schlüssel): Honig → Honigcharge/honey batch, Tierarzneimittel → Charge des Mittels/medicine batch, eng „Ch.-B.“/„Batch“ (`actionSummary.lot`, `inventory.detail.lot`); Schlüsselmengen gegenüber main gleich (geprüft)
- `web/imkerei/src/pages/inventory/stock-history-dialog.tsx` – `inventory.detail.*` gilt für Fertigware und Mittel; Fertigware nimmt jetzt die vorhandenen Schlüssel `inventory.honeyLots.title/none/lot` („Lose von …“, „L <Nummer>“), sonst stünde dort „Ch.-B.“
- `web/imkerei/src/pages/inventory/stock-movement-dialog.tsx` – die Auswahl des Loses bei Fertigware heißt `honey.field.lotNumber` („Losnummer“), weil `inventory.movement.lot` jetzt „Charge des Mittels“ heißt
- `web/imkerei/src/locales/terms.test.ts` (neu) – AK 2 (de: jedes Charge(n) mit „des Mittels“/„der Mittel“; en: batch nur als honey/medicine batch, batch inspection(s), Ausnahme „Batch“/„Batch {{lot}}“)
- vitest-Tests auf neue Texte umgestellt; neuer Test in `honey.test.tsx`: Verlauf der Fertigware zeigt „Lose von“/„L …“, nie „Ch.-B.“/„Charge“
- `modules/imkerei/internal/ui/medicinerecord.go` (Spalte „Ch.-B.“/„Batch“, Hinweis „Charge des Mittels“/„medicine batch“), `honeylabels.go`, `honeytrace.go` (Hinweis „Honigcharge“/„honey batch“); `salescsv.go` bleibt „Los“/„Lot“; neuer `internal/ui/terms_test.go` (tabellengetrieben, AK 4/5)
- `internal/api/testdata/medicine-record-*` – Goldens neu geschrieben (nur Spaltenkopf und Hinweis)
- `modules/imkerei/internal/api/vos.go` – Verzeichnistexte De/En angeglichen, inhaltlich gleich
- `modules/imkerei/README.md`, `docs/datenschutz/imkerei.md`, `docs/export.md` – Begriffe; AK-6-grep findet nur Honigcharge(n) bzw. Charge(n) des Mittels/der Mittel
- `internal/api/attachments_test.go` – Testinhalt „Befund Honigcharge“
- `modules/imkerei/module.json` → 2026.11.18 (+ `mcptool_test.go`), `packaging/module-images.json` ohne imkerei
- `web/e2e/flows/imkerei/honig.spec.ts`, `lager.spec.ts` – Feld „Losnummer“ bei Fertigware, „Ch.-B. AB12“, Prüfpunkt-Namen
Prüfungen: ./scripts/check – grün (# skipped 0, imkerei 2051 Tests); ./scripts/browsercheck --flow honig / lager / verkauf – je Exit 0
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Zwei kleine Code-Änderungen in tsx (siehe oben) waren nötig, weil `inventory.movement.lot` und `inventory.detail.*` von Mittel und Fertigware geteilt werden und keine Schlüssel hinzukommen durften.
- README: Fettmarke „Chargen-Vorschlag“ heißt jetzt „Vorschlag der Chargen des Mittels“, Anker `#chargen-vorschlag` bleibt.
- Verzeichnis/Datenschutz für Helfer: „nur Nummer, Rest und Ablauf der offenen Chargen des Mittels“ statt „Charge, Rest und Ablauf der offenen Chargen“ – gleiche Daten.
- `factory/backlog.md` und `docs/konzept-imkerei-etappe3.md` unverändert.
