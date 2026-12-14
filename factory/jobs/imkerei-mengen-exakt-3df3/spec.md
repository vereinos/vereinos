# Imkerei: Behandlungsmengen ohne Rundungsverlust

## Ziel
Eine Behandlungsmenge (z. B. 2,5 ml) darf beim Bearbeiten nie unbemerkt zur gerundeten Anzeige-Menge (3 ml) werden. Das Bestandsbuch nach Art. 108 VO (EU) 2019/6 muss die tatsächlich erfasste Menge behalten.

## Ursache (aus review-code-1 von imkerei-behandlungen-ui-d0e7)
Die API liefert die Menge einer Behandlung nur gerundet/umgerechnet (`ShownTreatmentQuantity` in `modules/imkerei/internal/store/treatments.go`). Ändert jemand nur Charge oder Dauer, sendet die Oberfläche (`web/imkerei/src/components/treatment-fields.tsx`, `treatmentDetails`) die gerundete Menge; `sameTreatment` erkennt keine Gleichheit, und die gerundete Menge wird gespeichert.

## Umfang
1. **API:** Bei Behandlungs-Aktionen zusätzlich zur Anzeige die exakte gespeicherte Menge und Einheit ausliefern (z. B. `quantityExact`/`unitExact` oder die Rohwerte – Feldnamen begründet wählen, Stockkarte-Kompatibilität der bestehenden Felder beibehalten). Alle Lese-Endpunkte, die Behandlungen liefern (Aktionen, Durchsicht-Detail, Runde falls relevant), und der Export bleiben konsistent.
2. **Oberfläche:** Der Behandlungs-Dialog/das Formular belegt Menge und Einheit mit den exakten Werten vor und sendet sie unverändert, wenn die Nutzerin die Menge nicht ändert. Anzeige in Listen darf weiter gerundet sein.
3. **Server-Schutz:** `sameTreatment`/Update so, dass eine unveränderte exakte Menge erkannt wird; prüfen, ob ein Echo der Anzeige-Menge weiterhin als „gleich“ gelten soll (Abwärtskompatibilität für Clients, die nur die Anzeige kennen) – begründet entscheiden.
4. **Offline-Kopien:** Falls `insp:`-Schnappschüsse Behandlungen enthalten, dort ebenfalls die exakte Menge verwenden.

## Akzeptanzkriterien
1. Go-Tabellentest: Behandlung mit 2,5 ml anlegen, per PATCH nur Charge ändern (mit den Werten, wie die API sie liefert) → gespeicherte Menge bleibt 2,5 ml; ebenso für `l`, `g`, `pcs` und eine Umrechnung (z. B. 1500 ml).
2. vitest: Dialog öffnen mit 2,5 ml, nur Charge ändern, speichern → gesendeter Body enthält 2,5 ml.
3. `./scripts/check` Exit 0; Browserprüfung `--flow imkerei/behandlungen` grün (dort ggf. wieder eine Kommazahl wie 2,5 ml verwenden).
4. README und `/vos/records` nur anpassen, falls Felder hinzukommen.
