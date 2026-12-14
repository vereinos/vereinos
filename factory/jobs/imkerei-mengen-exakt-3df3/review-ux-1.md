# UX-Review Runde 1

## Befunde

1. [niedrig] Liste zeigt „3 ml“ für gespeicherte 2,5 ml (`web/imkerei/src/components/treatment-fields.tsx`, `modules/imkerei/internal/store/treatments.go: ShownTreatmentQuantity`) – Eine Imkerin, die 2,5 ml eingetragen hat, sieht in der Liste „3 ml“ und könnte denken, sie habe sich vertippt oder die Menge sei falsch gespeichert. Laut Spec ausdrücklich erlaubt (Stockkarte-Kompatibilität) und im Dialog wird beim Öffnen wieder korrekt 2,5 angezeigt, das mildert das Problem. → Folgeschritt (wie im build.md schon vermerkt): Listenzeile mit `title`-Attribut/Tooltip „genau 2,5 ml“ ergänzen, damit die exakte Menge auf Wunsch sichtbar ist, ohne die kompakte Rundung aufzugeben.

2. [niedrig] Mengenfeld im Dialog zeigt vorbelegte Werte mit Punkt statt Komma (`treatmentDefaults`: `dose: String(quantity)`, z. B. „2.5“ statt „2,5“) – Für deutschsprachige, ältere oder seltene Nutzerinnen ist das Komma die gewohnte Schreibweise; ein Punkt kann kurz irritieren („Hat sich die Menge verändert?“). Das Feld selbst akzeptiert weiterhin Komma-Eingabe (`inputMode="decimal"`, `decimal()` ersetzt Komma durch Punkt), nur die Vorbelegung ist nicht lokalisiert. Dieses Muster ist konsistent mit allen anderen Mengenfeldern im Modul (`action-form.tsx`, `feed-types.tsx`, `apiary-form.tsx`, `treatment-products.tsx`) und damit kein neues, durch diesen Job eingeführtes Problem, sondern ein bestehendes, bereits im build.md als Folgeschritt vermerktes Verhalten. → Folgeschritt (modulweit, nicht Teil dieses Jobs): Vorbelegung über eine lokalisierte Zahlendarstellung (z. B. Komma für `de`) statt `String(number)` erzeugen.

Beide Punkte sind bewusste, begründete Abgrenzungen laut `build.md` (Spec erlaubt gerundete Listenanzeige; Komma-Vorbelegung ist ein bestehendes, modulweites Muster außerhalb des Auftragsumfangs) und blockieren den eigentlichen Zweck des Jobs nicht: Der Dialog zeigt beim Öffnen und nach reinen Chargen-/Dauer-Änderungen weiterhin zuverlässig die exakte Menge (2,5, nicht 3), und das Bestandsbuch bleibt exakt. Keine Fundstellen zu hoch/mittel.

Übrige geprüfte Punkte ohne Befund:
- Texte (Fehlermeldungen, Labels) laufen über i18n-Schlüssel (`t('actionForm.treatment.amount')` usw.), keine neuen Klartexte im Code.
- Kein Assistent/„Später“/„Jetzt nicht“ betroffen – dieser Job ändert keinen Assistenten-Fluss.
- Kein neuer CLI-Text.
- Zustände (leer, lädt, Fehler, ohne Rechte, ohne KI) unverändert; die Änderung betrifft nur Vorbelegung und Übertragung von Menge/Einheit in einem bestehenden Dialog, keine neuen Zustände.

Urteil: OK
