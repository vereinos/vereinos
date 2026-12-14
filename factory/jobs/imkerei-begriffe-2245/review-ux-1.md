# UX-Review Runde 1
## Befunde
Geprüft gegen spec.md: de.json/en.json (Werte), Druckseiten und CSV (`honeylabels.go`, `honeytrace.go`, `medicinerecord.go`, `salescsv.go`), `vos.go`, README, Datenschutz, export.md, Diff der Oberfläche. `terms.test.ts` ist grün.

Ergebnis: Die drei Begriffe sind eindeutig und konsistent.
- de: Kein alleinstehendes „Charge(n)“ mehr; jedes Vorkommen ist „Charge(n) des Mittels“ oder „Ch.-B.“ (enge Stellen: Verlauf, Zeilen, Tabellenkopf). Honig heißt „Honigcharge“ mit Feld „Losnummer“; Lagerposten „Los/Lose“.
- en: „batch“ steht nur als „honey batch“, „medicine batch“, „batch inspection“ oder als kurzes „Batch“ (Tabellenkopf, Verlaufszeilen); „lot“ nur für Lagerposten und im Feld „lot number“.
- Druck: Bestandsbuch „Ch.-B.“/„Batch“, Hinweistext „Charge des Mittels“; Rückverfolgung „Losnummer“/„Honigcharge“; Etikett „L <Losnummer>“; Verkaufs-CSV „Los“/„Lot“.
- Grep-Kriterium 6 auf README, Datenschutz, export.md und vos.go findet nur erlaubte Formen.
- Die Änderung am Bestandsdialog (`lotKey`) trennt Mittel („Ch.-B.“) und Fertigware („L“) auch im Verlauf. Das ist richtig und im Sinne der Spec.

1. [niedrig] `docs/konzept-imkerei-etappe3.md` – Das alte Konzeptpapier nennt Honig noch „Charge“ (z. B. „Abfüllung in eine Charge“). Es liegt außerhalb des Umfangs und ist ein historisches Papier → bei Gelegenheit angleichen oder mit einem Hinweis auf das Glossar versehen.
2. [niedrig] en „Batch {{lot}}“ (`hive history` Zeile 487, `inventory.detail.lot`) – In der kurzen Form fehlt „medicine“. Das ist nach Spec für enge Stellen erlaubt; der Zusammenhang (Behandlung/Medizin-Bestand) macht es verständlich → kein Handlungsbedarf, nur Hinweis.
3. [niedrig] de `inventory.*` – „Posten“ bezeichnet hier das Lagerartikel-Objekt, „Los“ den Teilposten. Das ist noch ein zweiter Gebrauch von „Posten“ (Artikel anlegen). Es ist nicht Teil der Spec; beim späteren Glossar in der Hilfe erklären.

Urteil: OK
