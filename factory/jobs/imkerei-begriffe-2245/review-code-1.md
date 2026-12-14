# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] web/imkerei/src/locales/terms.test.ts – Der de-Test prüft per `^Chargen? (des Mittels|der Mittel)` ab dem Fund, das entspricht AK 2. Der „Batch“-Sonderfall (`Batch {{lot}}`) ist eng gefasst und nachvollziehbar. → keine Änderung nötig.
2. [niedrig] stock-history-dialog.tsx / stock-movement-dialog.tsx – Die beiden tsx-Abweichungen sind begründet: Die Schlüssel werden von Mittel und Fertigware geteilt, neue Schlüssel waren verboten. Sie sind klein, verwenden vorhandene Schlüssel, und `honey.test.tsx` belegt das Verhalten. → akzeptiert.

Geprüft ohne Beanstandung: Schlüsselmengen von de/en gleich wie main (AK 3); in de.json kein alleinstehendes „Charge“, in en.json kein „batch“ außer honey/medicine batch, batch inspection und der kurzen Form „Batch“ (AK 1, 2); Go-Texte für Bestandsbuch, Rückverfolgung und Etikett wie gefordert, `salescsv` unverändert, Etikett „L <Losnummer>“ unberührt (AK 4, 5); AK-6-grep ohne fremde Treffer; vos.go nur Texte, inhaltlich deckungsgleich; module.json 2026.11.18, `imkerei` aus module-images.json entfernt (AK 7); keine API-, Feld- oder Schlüsseländerungen.
Offen, nicht prüfbar im Review: `./scripts/browsercheck` für 360 px (laut build.md Flows honig/lager/verkauf Exit 0).

Urteil: OK
