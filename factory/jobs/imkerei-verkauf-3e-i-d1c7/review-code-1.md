# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Web-Teil übersprungen, der Job ändert die Oberfläche nicht)

Geprüft gegen spec.md und build.md. Die Platzhalter 0016/0017 sind laut Auftrag kein Befund.

## Befunde
1. [niedrig] modules/imkerei/internal/store/sales.go:CreateSale – `checkSale` (Datum 14 Tage zurück, Zukunft) läuft vor der `clientId`-Wiederholungsprüfung. Ein Offline-Gerät, das einen schon geschriebenen Verkauf nach mehr als 14 Tagen erneut sendet, bekommt `400` statt `200` mit demselben Verkauf. → In 3e-ii beachten oder die `clientId`-Prüfung vor die Datumsprüfung ziehen (Datum/Rest-Regeln nur für neue Verkäufe). Kein Blocker, die Spec nennt nur "gleicher Inhalt → 200".
2. [niedrig] store/sales.go:Sales – `GET /api/sales` und `/api/sales/csv` ohne `from`/`to` laden alle Verkäufe samt Positionen. Durch die Aufbewahrung (3/10 Jahre) und den Hobbymaßstab begrenzt, aber nicht hart. → Bei Bedarf in 3e-ii ein Limit oder Standardzeitraum.
3. [niedrig] store/sales.go:PurgeSales – Der Fristlauf löscht Positionen, dadurch setzt die FK `stock_movements.sale_line_id ... SET NULL` Bewegungen um. Funktioniert (Test `TestPurgeSales`), ist aber ein stilles Update auf `stock_movements`; kein Trigger dort, daher in Ordnung. Nur zur Kenntnis.

## Prüfung der Schwerpunkte
- Fristlogik: `retainUntil(year, commercial)` = 31.12. + 3 bzw. 10 Jahre, beim Schreiben festgelegt, nie neu berechnet. Storno: `max(retainUntil(Stornojahr, commercial jetzt), orig.RetainUntil)` (ISO-Datum, Stringvergleich korrekt). `TestSaleRetention` deckt 2029/2036, Umschalten in beide Richtungen und Storno nach Ausschalten ab.
- Trigger: UPDATE immer verboten, DELETE nur bei `retain_until < date('now')`. Fristlauf löscht zusätzlich nur, was vor `min(heute in VOS_TIMEZONE, date('now'))` abgelaufen ist, damit die Trigger nie aufgrund einer Uhrabweichung abbrechen. Stornos laufen nie vor dem Original ab; das Original darf vor dem Storno verschwinden (kein FK, `ReversesReceipt` dann nil). Konsistent.
- Verteilung auf Lose: `openLots` sortiert nach MHD (NULL zuletzt, dann Losnummer); eine `sale_line` je Los, Rest auf zuletzt verwendetem Los oder ohne Los mit `stockWarnings`. Bewegungen je Zeile mit `sale_line_id`; mehrfach gleicher Posten in einer Anfrage sieht den bereits gebuchten Bestand, weil in derselben Transaktion gebucht wird.
- Bestand/Storno: Storno bucht je Los positiv zurück, überspringt gelöschte Posten, kopiert Käufer-Kopie und Kundenverknüpfung. Zweites Storno und Storno eines Stornos ergeben `409` (Store-Prüfung plus Unique-Index).
- Belegnummern: MAX+1 in derselben `immediate`-Transaktion, Jahr aus dem Belegdatum in `VOS_TIMEZONE`, Obergrenze 99999 mit Fehler. Storno zählt in derselben Reihe.
- Summen: Überlaufprüfung bei Brutto und USt; Rundung half away from zero, auch negativ.
- Recht/Routen: alle neuen Routen über `apiRight(RightSales, …)`, nicht in `helperRoutes`; `PATCH`/`DELETE /api/sales/{id}` ergeben `405`; Storno über `apiWith` mit Origin-Prüfung. Manifest: Recht im Rollenvorschlag `imker`, nicht in `guest_rights`.
- Erase/Export/Records: Kunden, Verknüpfungen, Einstellung weg, Verkäufe bleiben (`retained: sales`); Records mit beiden Fristen.
- Datenschutz: Logs enthalten nur Anzahlen (Fristlauf), Log-Test `TestSalesLogs` vorhanden.
- Abweichungen von der Spec (`client_hash`, `sale_lines.unit`, Fristlauf stündlich statt täglich, Kalendertag-Prüfung beim Datum, zwei zusätzliche Records) sind in build.md begründet und sinnvoll.
- Tests: Zu jedem Akzeptanzkriterium 1–12 gibt es einen Test (Migration, Anonym/Nummern, FIFO-Tabelle, Validierung, Storno, Kunden/Fristen, Fristlauf, Trace, Rollen über alle Routen, CSV, Export/Erase/Conformance, Logs).
- Einfachheit/Konventionen: keine neue Abhängigkeit, kein toter Code festgestellt, Kommentare erklären das Warum, gofmt/vet grün.

Urteil: OK
